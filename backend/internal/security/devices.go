package security

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

const (
	// bundleLife is how long a device can work after it last had a connection.
	bundleLife = 4 * time.Hour
	// drift is how far the clock of a device may be off before a supervisor hears of it.
	drift = 2 * time.Minute
	// largestSync is far more than one gate sees in a shift without a connection.
	largestSync = 500
)

type Device struct {
	ID           uuid.UUID  `json:"id"`
	Name         string     `json:"name"`
	GateID       uuid.UUID  `json:"gate_id"`
	GateName     string     `json:"gate_name"`
	RegisteredBy string     `json:"registered_by"`
	RegisteredAt time.Time  `json:"registered_at"`
	LastSeenAt   *time.Time `json:"last_seen_at"`
}

func (s *Service) Devices(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []Device, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := inSociety(ctx, q, p, societyID, authorization.DeviceManage); err != nil {
			return err
		}
		rows, err := q.ListDevices(ctx, societyID)
		out = httpx.Convert(rows, func(d dbgen.ListDevicesRow) Device {
			return Device{d.ID, d.Name, d.GateID, d.GateName, d.RegisteredByName, d.RegisteredAt, d.LastSeenAt}
		})
		return err
	})
	return out, err
}

type NewDevice struct {
	Name string `json:"name"`
	// PublicKey is the P-256 key that the device made, in the raw format. The private one stays there.
	PublicKey []byte `json:"public_key"`
}

type RegisteredDevice struct {
	ID uuid.UUID `json:"id"`
	// ServerKey lets the device check that what it stored came from here.
	ServerKey []byte `json:"server_key"`
}

// RegisterDevice trusts the device that a supervisor is working on.
func (s *Service) RegisterDevice(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, in NewDevice) (out RegisteredDevice, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		g, err := loadGate(ctx, q, p, gateID, authorization.DeviceManage)
		if err != nil {
			return err
		}
		if g.BuildingID != nil {
			return apperr.Conflict("TOWER_DESK", "Only a gate can work without a connection, not the desk of a building.")
		}
		in.Name = strings.TrimSpace(in.Name)
		var v validate.Validator
		v.Text("name", in.Name, 60)
		v.Check(secure.CheckPublicKey(in.PublicKey) == nil, "public_key", "This is not a key.")
		if err := v.Err(); err != nil {
			return err
		}
		if out.ServerKey, err = s.signer.PublicKey(); err != nil {
			return err
		}
		if out.ID, err = q.RegisterDevice(ctx, dbgen.RegisterDeviceParams{TenantID: g.TenantID, SocietyID: g.SocietyID, GateID: g.ID, Name: in.Name, PublicKey: in.PublicKey, RegisteredBy: p.UserID}); err != nil {
			return err
		}
		return record(ctx, q, p, "security.device.register", "device", g.SocietyID, out.ID, map[string]any{"gate_id": g.ID, "name": in.Name})
	})
	return out, err
}

func (s *Service) RevokeDevice(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		d, err := loadDevice(ctx, q, p, id, authorization.DeviceManage)
		if err != nil {
			return err
		}
		if err := q.RevokeDevice(ctx, dbgen.RevokeDeviceParams{RevokedBy: p.UserID, ID: id}); err != nil {
			return err
		}
		return record(ctx, q, p, "security.device.revoke", "device", d.SocietyID, id, map[string]any{"name": d.Name})
	})
}

func loadDevice(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.SecurityDevice, error) {
	d, err := q.GetDevice(ctx, id)
	if database.IsNoRows(err) || err == nil && (outside(p, d.TenantID, d.SocietyID) || d.RevokedAt != nil) {
		return d, apperr.NotFound("device")
	}
	if err != nil {
		return d, err
	}
	at := authorization.Resource{ID: id, TenantID: d.TenantID, SocietyID: d.SocietyID, GateID: d.GateID}
	return d, hide(p, p.Require(permission, at), authorization.GateView, at, "device")
}

// Signed is JSON as text, so that the signature covers the very bytes that travelled.
type Signed struct {
	Payload   string `json:"payload"`
	Signature []byte `json:"signature"`
}

// fromDevice checks that a request came from a registered device that nobody has withdrawn, and locks it.
func fromDevice(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, in Signed, payload any) (dbgen.SecurityDevice, error) {
	if _, err := loadDevice(ctx, q, p, id, authorization.EntryRecord); err != nil {
		return dbgen.SecurityDevice{}, err
	}
	d, err := q.LockDevice(ctx, id)
	if err != nil {
		return d, err
	}
	if d.RevokedAt != nil {
		return d, apperr.NotFound("device")
	}
	if secure.VerifySignature(d.PublicKey, []byte(in.Payload), in.Signature) != nil {
		return d, apperr.Conflict("BAD_SIGNATURE", "This did not come from the registered device.")
	}
	if err := json.Unmarshal([]byte(in.Payload), payload); err != nil {
		return d, apperr.BadRequest("The payload is not valid JSON for this endpoint.")
	}
	return d, q.SeeDevice(ctx, id)
}

// BundleRequest is the payload that a device signs to get a bundle.
type BundleRequest struct {
	DeviceID uuid.UUID `json:"device_id"`
	SentAt   time.Time `json:"sent_at"`
}

// OfflinePass is what a device needs to recognise a QR code. The six digits are left out: there are so few
// of them that a thief could find them all by trying.
type OfflinePass struct {
	CredentialID uuid.UUID `json:"credential_id"`
	// TokenHash is the SHA-256 of the token in base64.
	TokenHash    string        `json:"token_hash"`
	Kind         string        `json:"kind"`
	Name         string        `json:"name"`
	Purpose      string        `json:"purpose"`
	PartySize    int32         `json:"party_size"`
	Registration *string       `json:"registration"`
	Units        string        `json:"units"`
	HostNames    string        `json:"host_names"`
	SingleUse    bool          `json:"single_use"`
	Open         []OfflineSpan `json:"open"`
	// People are those of a group who can come in now. It is null for a pass without names.
	People []OfflinePerson `json:"people"`
}

type OfflinePerson struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type OfflineSpan struct {
	From  time.Time `json:"from"`
	Until time.Time `json:"until"`
}

// OfflineVisit is someone who is inside, so that the device can record that they leave.
type OfflineVisit struct {
	VisitID uuid.UUID `json:"visit_id"`
	// TokenHash is null for someone who came in without a code.
	TokenHash    *string    `json:"token_hash"`
	CredentialID *uuid.UUID `json:"credential_id"`
	// OldHashes are codes of earlier days. They still count to leave.
	OldHashes    []string  `json:"old_hashes"`
	Name         string    `json:"name"`
	Units        string    `json:"units"`
	PartySize    int32     `json:"party_size"`
	Registration *string   `json:"registration"`
	EnteredAt    time.Time `json:"entered_at"`
	// People are those of a group who are inside. It is null for everybody else.
	People []OfflinePerson `json:"people"`
}

// OfflineBundle is the payload that the server signs: what one guard needs at one gate for a few hours.
type OfflineBundle struct {
	DeviceID  uuid.UUID      `json:"device_id"`
	ShiftID   uuid.UUID      `json:"shift_id"`
	GateName  string         `json:"gate_name"`
	GuardName string         `json:"guard_name"`
	IssuedAt  time.Time      `json:"issued_at"`
	ExpiresAt time.Time      `json:"expires_at"`
	Passes    []OfflinePass  `json:"passes"`
	Inside    []OfflineVisit `json:"inside"`
}

// Bundle gives a registered device what it needs to go on without a connection.
func (s *Service) Bundle(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Signed) (out Signed, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		var ask BundleRequest
		d, err := fromDevice(ctx, q, p, id, in, &ask)
		if err != nil {
			return err
		}
		if off := time.Since(ask.SentAt); ask.DeviceID != id || off.Abs() > drift {
			return apperr.Conflict("WRONG_CLOCK", "The clock of this device is wrong. Set it right before you work without a connection.")
		}
		g, sh, err := onDuty(ctx, q, p, d.GateID, authorization.EntryRecord)
		if err != nil {
			return err
		}
		issued, err := q.IssueBundle(ctx, dbgen.IssueBundleParams{TenantID: d.TenantID, SocietyID: d.SocietyID, DeviceID: id, ShiftID: sh.ID, ExpiresAt: time.Now().Add(bundleLife)})
		if err != nil {
			return err
		}
		bundle := OfflineBundle{DeviceID: id, ShiftID: sh.ID, GateName: g.Name, GuardName: p.DisplayName, IssuedAt: issued.IssuedAt, ExpiresAt: issued.ExpiresAt}
		if bundle.Passes, err = s.offlinePasses(ctx, q, d.SocietyID, issued.IssuedAt, issued.ExpiresAt); err != nil {
			return err
		}
		if bundle.Inside, err = offlineVisits(ctx, q, d.SocietyID); err != nil {
			return err
		}
		body, err := json.Marshal(bundle)
		if err != nil {
			return err
		}
		out.Payload = string(body)
		if out.Signature, err = s.signer.Sign(body); err != nil {
			return err
		}
		// The device asks again every few minutes. That it began to is what matters.
		if !issued.IssuedAt.Equal(issued.FirstIssuedAt) {
			return nil
		}
		return record(ctx, q, p, "security.device.bundle", "device", d.SocietyID, id, map[string]any{"shift_id": sh.ID, "passes": len(bundle.Passes)})
	})
	return out, err
}

func (s *Service) offlinePasses(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID, from, until time.Time) ([]OfflinePass, error) {
	society, err := q.GetSociety(ctx, societyID)
	if err != nil {
		return nil, err
	}
	loc, err := time.LoadLocation(society.Timezone)
	if err != nil {
		return nil, err
	}
	today, err := q.SocietyToday(ctx, societyID)
	if err != nil {
		return nil, err
	}
	first, last := today, today
	first.Time, last.Time = first.Time.AddDate(0, 0, -1), last.Time.AddDate(0, 0, 1)
	passes, err := q.ListBundlePasses(ctx, dbgen.ListBundlePassesParams{SocietyID: societyID, FirstDay: first, LastDay: last})
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(passes))
	for i, r := range passes {
		ids[i] = r.ID
	}
	rows, err := q.ListPeopleOfPasses(ctx, ids)
	if err != nil {
		return nil, err
	}
	people, once := map[uuid.UUID][]OfflinePerson{}, map[uuid.UUID]bool{}
	for _, r := range passes {
		if once[r.ID] = r.SingleUse; r.WorkID != nil {
			people[r.ID] = []OfflinePerson{}
		}
	}
	for _, r := range rows {
		if people[r.PassID] == nil {
			people[r.PassID] = []OfflinePerson{}
		}
		if !r.Inside && (!r.Came || !once[r.PassID]) {
			people[r.PassID] = append(people[r.PassID], OfflinePerson{r.ID, r.Name})
		}
	}
	var daily []dbgen.SecurityCredential
	for _, r := range passes {
		if r.DailyCode {
			daily = append(daily, dbgen.SecurityCredential{ID: r.CredentialID, TenantID: r.TenantID, SocietyID: r.SocietyID})
		}
	}
	days := daysOf(from, until, loc)
	codes, err := s.dayCodes(ctx, q, daily, days, today)
	if err != nil {
		return nil, err
	}
	out := []OfflinePass{}
	for _, r := range passes {
		one := OfflinePass{
			CredentialID: r.CredentialID, TokenHash: base64.StdEncoding.EncodeToString(r.TokenHash), Kind: byPass, Name: r.VisitorName, Purpose: r.Purpose,
			PartySize: r.PartySize, Registration: r.Registration, Units: r.UnitCode, HostNames: r.HostNames, SingleUse: r.SingleUse, People: people[r.ID],
		}
		when := schedule{r.FirstDay, r.LastDay, r.Weekdays, r.FromMinute, r.UntilMinute}
		if !r.DailyCode {
			if one.openIn(when, from, until, loc) {
				out = append(out, one)
			}
			continue
		}
		// The code of each day opens the gate only on that day.
		for _, day := range days {
			one.TokenHash = base64.StdEncoding.EncodeToString(codes[dayOf{r.CredentialID, day}].TokenHash)
			start := time.Date(day.Time.Year(), day.Time.Month(), day.Time.Day(), 0, 0, 0, 0, loc)
			if one.openIn(when, later(from, start), earlier(until, start.AddDate(0, 0, 1)), loc) {
				out = append(out, one)
			}
		}
	}
	helpers, err := q.ListBundleHelpers(ctx, societyID)
	for _, r := range helpers {
		out = append(out, OfflinePass{
			CredentialID: r.CredentialID, TokenHash: base64.StdEncoding.EncodeToString(r.TokenHash), Kind: byHelper, Name: r.Name, Purpose: byHelper,
			PartySize: 1, Units: r.Units, Open: []OfflineSpan{{from, until}},
		})
	}
	return out, err
}

// openIn fills in when a pass opens the gate in some time. It is false when it never does.
func (o *OfflinePass) openIn(when schedule, from, until time.Time, loc *time.Location) bool {
	o.Open = nil
	for _, x := range when.spans(from, until, loc) {
		o.Open = append(o.Open, OfflineSpan{x.from, x.until})
	}
	return len(o.Open) > 0
}

func offlineVisits(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID) ([]OfflineVisit, error) {
	today, err := q.SocietyToday(ctx, societyID)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListInside(ctx, dbgen.ListInsideParams{SocietyID: societyID, Today: today})
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	names, err := peopleOfVisits(ctx, q, ids)
	return httpx.Convert(rows, func(r dbgen.ListInsideRow) OfflineVisit {
		var token *string
		if r.TokenHash != nil {
			text := base64.StdEncoding.EncodeToString(r.TokenHash)
			token = &text
		}
		return OfflineVisit{r.ID, token, r.CredentialID, httpx.Convert(r.OldHashes, base64.StdEncoding.EncodeToString), r.VisitorName, r.UnitCode, r.PartySize, r.Registration, r.EnteredAt, stillInside(names[r.ID])}
	}), err
}

func stillInside(people []VisitPerson) (out []OfflinePerson) {
	for _, x := range people {
		if x.LeftAt == nil {
			out = append(out, OfflinePerson{x.ID, x.Name})
		}
	}
	return out
}

// OfflineEvent is one thing that a guard recorded without a connection.
type OfflineEvent struct {
	ID uuid.UUID `json:"id"`
	// Kind is entered or left.
	Kind string `json:"kind"`
	// At is the time on the clock of the device.
	At time.Time `json:"at"`
	// CredentialID is what the person showed. Without it, someone was let in for a reason.
	CredentialID *uuid.UUID `json:"credential_id"`
	// People are those of a group who came or left. Everybody leaves without them.
	People []uuid.UUID `json:"people"`
	NewOverride
	// VisitID or EntryEventID say who left: someone who was inside before, or came in without a connection.
	VisitID      *uuid.UUID `json:"visit_id"`
	EntryEventID *uuid.UUID `json:"entry_event_id"`
}

// OfflineEvents is the payload that a device signs to send what it recorded.
type OfflineEvents struct {
	DeviceID uuid.UUID      `json:"device_id"`
	ShiftID  uuid.UUID      `json:"shift_id"`
	SentAt   time.Time      `json:"sent_at"`
	Events   []OfflineEvent `json:"events"`
}

type SyncedEvent struct {
	ID uuid.UUID `json:"id"`
	// Flag says why a supervisor will look at it, or is null.
	Flag *string `json:"flag"`
}

type Synced struct {
	Events []SyncedEvent `json:"events"`
}

// Sync takes over what a device recorded without a connection. What happened has happened, so nothing is
// refused for being against the rules: it is recorded with a flag, and a supervisor looks at it. An event
// that was sent before changes nothing.
func (s *Service) Sync(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Signed) (out Synced, err error) {
	out.Events = []SyncedEvent{}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		var batch OfflineEvents
		d, err := fromDevice(ctx, q, p, id, in, &batch)
		if err != nil {
			return err
		}
		if batch.DeviceID != id {
			return apperr.Conflict("BAD_SIGNATURE", "This did not come from the registered device.")
		}
		bundle, err := q.GetBundle(ctx, dbgen.GetBundleParams{DeviceID: id, ShiftID: batch.ShiftID})
		if database.IsNoRows(err) {
			return apperr.Conflict("NO_BUNDLE", "This device was not given anything to work with for that shift.")
		}
		if err != nil {
			return err
		}
		if len(batch.Events) > largestSync {
			return apperr.BadRequest("Send at most 500 events at once.")
		}
		society, err := q.GetSociety(ctx, d.SocietyID)
		if err != nil {
			return err
		}
		job := sync{s: s, q: q, device: d, gate: dbgen.SecurityGate{ID: d.GateID, TenantID: d.TenantID, SocietyID: d.SocietyID}, bundle: bundle, society: society, off: time.Since(batch.SentAt), sender: p.UserID}
		added, flagged := 0, 0
		for i := range batch.Events {
			flag, isNew, err := job.take(ctx, &batch.Events[i])
			if err != nil {
				return err
			}
			if isNew {
				added++
				if flag != nil {
					flagged++
				}
			}
			out.Events = append(out.Events, SyncedEvent{batch.Events[i].ID, flag})
		}
		if added == 0 {
			return nil
		}
		if flagged > 0 {
			if err := tellReviewers(ctx, q, p, job.gate, "Something recorded at a gate without a connection needs a look", "device", id); err != nil {
				return err
			}
		}
		return record(ctx, q, p, "security.device.sync", "device", d.SocietyID, id, map[string]any{"shift_id": batch.ShiftID, "events": added, "to_review": flagged})
	})
	if err != nil {
		return Synced{}, err
	}
	return out, nil
}

// sync takes over the events of one device and shift.
type sync struct {
	s       *Service
	q       *dbgen.Queries
	device  dbgen.SecurityDevice
	gate    dbgen.SecurityGate
	bundle  dbgen.GetBundleRow
	society dbgen.PlatformSociety
	// off is how far the clock of the device is behind.
	off time.Duration
	// sender is who sends it, often the next guard.
	sender uuid.UUID
}

// take records one event unless it is known, and returns its flag.
func (j sync) take(ctx context.Context, e *OfflineEvent) (flag *string, isNew bool, err error) {
	known, err := j.q.GetDeviceEvent(ctx, dbgen.GetDeviceEventParams{DeviceID: j.device.ID, DeviceEventID: e.ID})
	if err == nil {
		return known.Flag, false, nil
	}
	if !database.IsNoRows(err) {
		return nil, false, err
	}
	if e.ID == uuid.Nil || e.At.IsZero() {
		return nil, false, apperr.BadRequest("Every event needs an ID and a time.")
	}
	at := e.At
	if j.off.Abs() > drift {
		at = at.Add(j.off)
	}
	if now := time.Now(); at.After(now) {
		at = now
	}
	row := dbgen.AddGateEventParams{
		TenantID: j.device.TenantID, SocietyID: j.device.SocietyID, GateID: &j.device.GateID, Kind: e.Kind, ActorID: &j.bundle.UserID,
		OccurredAt: &at, DeviceID: &j.device.ID, DeviceEventID: &e.ID, DeviceTime: &e.At,
	}
	switch {
	case e.Kind == left:
		row.VisitID, flag, err = j.leave(ctx, *e, at)
	case e.Kind == entered && e.CredentialID != nil:
		row.VisitID, flag, err = j.enter(ctx, *e, at)
	case e.Kind == entered:
		if err := e.check(); err != nil {
			return nil, false, err
		}
		row.Reason = &e.Reason
		row.VisitID, flag, err = j.override(ctx, *e, at)
	default:
		return nil, false, apperr.BadRequest("An event is entered or left.")
	}
	if err != nil {
		return nil, false, err
	}
	if flag == nil {
		flag = j.doubt(at)
	}
	row.Flag = flag
	_, err = j.q.AddGateEvent(ctx, row)
	return flag, true, err
}

func flagged(word string) *string { return &word }

// doubt questions when an event was, or who says so, rather than what happened.
func (j sync) doubt(at time.Time) *string {
	switch {
	case at.Before(j.bundle.FirstIssuedAt.Add(-drift)), at.After(j.bundle.ExpiresAt.Add(drift)), j.bundle.EndedAt != nil && at.After(j.bundle.EndedAt.Add(drift)):
		return flagged("offline_expired")
	case j.off.Abs() > drift:
		return flagged("offline_clock")
	case j.sender != j.bundle.UserID:
		return flagged("offline_other")
	default:
		return nil
	}
}

func (j sync) enter(ctx context.Context, e OfflineEvent, at time.Time) (*uuid.UUID, *string, error) {
	c, err := j.q.GetCredential(ctx, *e.CredentialID)
	if database.IsNoRows(err) || err == nil && c.SocietyID != j.device.SocietyID {
		return nil, flagged("offline_unknown"), nil
	}
	if err != nil {
		return nil, nil, err
	}
	a, err := describe(ctx, j.q, c)
	if err != nil {
		return nil, nil, err
	}
	flag, err := j.judge(ctx, a, c, at)
	if err != nil {
		return nil, nil, err
	}
	row := a.visitRow(j.gate, author{person: &j.bundle.UserID}, at)
	if registration := plate(e.Registration); registration != nil && len(*registration) <= 20 {
		row.Registration = registration
	}
	if e.PartySize >= 1 && e.PartySize <= row.PartySize {
		row.PartySize = e.PartySize
	}
	came, flag := j.ofGroup(a, e.People, flag)
	if len(e.People) > 0 && len(came) == 0 {
		// Each of them is inside already, or is not on this pass.
		if flag == nil {
			flag = flagged("offline_unknown")
		}
		return nil, flag, nil
	}
	if a.group() && len(came) == 0 && flag == nil {
		flag = flagged("offline_unknown")
	}
	if len(came) > 0 {
		row.PartySize = int32(len(came)) //nolint:gosec // At most fifty.
	}
	id, err := j.q.CreateVisit(ctx, row)
	if err == nil && len(came) > 0 {
		err = j.q.AddVisitPeople(ctx, dbgen.AddVisitPeopleParams{VisitID: id, People: came})
	}
	return &id, flag, err
}

// ofGroup takes the names that a guard ticked without a connection. Who is inside already cannot come in again, so that name is left out.
func (j sync) ofGroup(a admission, ticked []uuid.UUID, flag *string) ([]uuid.UUID, *string) {
	var came []uuid.UUID
	for _, x := range a.people {
		if !slices.Contains(ticked, x.ID) {
			continue
		}
		if flag == nil && x.Removed {
			flag = flagged("offline_revoked")
		}
		if flag == nil && (x.Inside || x.Came && a.pass.SingleUse) {
			flag = flagged("offline_used")
		}
		if !x.Inside {
			came = append(came, x.ID)
		}
	}
	return came, flag
}

// judge compares an entry with what the server knew at that time.
func (j sync) judge(ctx context.Context, a admission, c dbgen.SecurityCredential, at time.Time) (*string, error) {
	before := func(t *time.Time) bool { return t != nil && !t.After(at) }
	var phone []byte
	var registration *string
	if a.pass != nil {
		phone, registration = a.pass.PhoneHash, a.pass.Registration
	} else {
		phone = a.helper.PhoneHash
	}
	blocked, err := j.q.IsBlocked(ctx, dbgen.IsBlockedParams{SocietyID: j.device.SocietyID, PhoneHash: phone, Registration: registration})
	if err != nil {
		return nil, err
	}
	loc, err := time.LoadLocation(j.society.Timezone)
	if err != nil {
		return nil, err
	}
	switch {
	case blocked || a.helper != nil && before(a.helper.BlockedAt):
		return flagged("offline_blocked"), nil
	case before(c.ReplacedAt), a.helper != nil && len(a.units) == 0, a.pass != nil && (before(a.pass.RevokedAt) || !a.pass.HouseholdHere):
		return flagged("offline_revoked"), nil
	case a.visit != nil && !a.group(), a.pass != nil && a.pass.SingleUse && a.pass.Used:
		return flagged("offline_used"), nil
	case a.pass != nil && !scheduleOf(*a.pass).openAt(at, loc):
		return flagged("offline_closed"), nil
	}
	return nil, nil
}

func (j sync) override(ctx context.Context, e OfflineEvent, at time.Time) (*uuid.UUID, *string, error) {
	in := e.NewOverride
	in.UnitID = nil
	row, err := j.s.overrideRow(ctx, j.q, j.gate, j.bundle.UserID, in, at)
	if err != nil {
		return nil, nil, err
	}
	id, err := j.q.CreateVisit(ctx, row)
	return &id, flagged(flagEmergency), err
}

func (j sync) leave(ctx context.Context, e OfflineEvent, at time.Time) (*uuid.UUID, *string, error) {
	id := e.VisitID
	if e.EntryEventID != nil {
		entry, err := j.q.GetDeviceEvent(ctx, dbgen.GetDeviceEventParams{DeviceID: j.device.ID, DeviceEventID: *e.EntryEventID})
		if err != nil && !database.IsNoRows(err) {
			return nil, nil, err
		}
		id = entry.VisitID
	}
	if id == nil {
		return nil, flagged("offline_unknown"), nil
	}
	if err := j.q.LockPassOfVisit(ctx, *id); err != nil {
		return nil, nil, err
	}
	v, err := j.q.LockVisit(ctx, *id)
	if database.IsNoRows(err) || err == nil && (v.SocietyID != j.device.SocietyID || v.EnteredAt == nil) {
		return nil, flagged("offline_unknown"), nil
	}
	if err != nil {
		return nil, nil, err
	}
	if len(e.People) > 0 && v.PassID != nil {
		gone, err := j.q.LetPeopleLeave(ctx, dbgen.LetPeopleLeaveParams{LeftAt: at, PassID: *v.PassID, VisitID: &v.ID, People: e.People})
		if err != nil {
			return nil, nil, err
		}
		if len(gone) == 0 {
			return &v.ID, flagged("offline_used"), nil
		}
		if more, err := j.q.SomebodyStillInside(ctx, v.ID); err != nil || more {
			return &v.ID, nil, err
		}
	}
	n, err := j.q.LeaveVisit(ctx, dbgen.LeaveVisitParams{LeftAt: at, GateID: j.device.GateID, ID: v.ID})
	if n == 0 {
		return &v.ID, flagged("offline_used"), err
	}
	return &v.ID, nil, err
}
