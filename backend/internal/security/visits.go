package security

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

const (
	// answerTime is how long a household has before the guard may decide.
	answerTime = 5 * time.Minute
	// patience is how long someone can wait at a gate before the visit is forgotten. The database function
	// communications.still_matters repeats it.
	patience = 2 * time.Hour
)

// Kinds of visit.
const (
	byPass     = "pass"
	walkIn     = "walk_in"
	byHelper   = "helper"
	byOverride = "override"
	// forSociety is for those who visit nobody's home: a water tanker, or somebody for the office.
	forSociety = "society"
	// byScan is for a visitor who scanned the code at a gate and asked the home by themselves.
	byScan = "scan"
)

// Places that a visit can be in.
const (
	waiting    = "waiting"
	approved   = "approved"
	denied     = "denied"
	turnedAway = "turned_away"
	inside     = "inside"
	left       = "left"
)

// Kinds of gate event. Those that a visit goes through share its words.
const (
	asked   = "asked"
	entered = "entered"
	refused = "refused"
	checked = "checked"
)

// Flags of a gate event that a supervisor has to look at.
const (
	flagEmergency = "emergency"
	flagNoAnswer  = "no_answer"
)

// refusal is an attempt to come in that failed. The attempt itself is worth recording, although nothing
// else of the request is kept.
type refusal struct {
	// word says why: unknown, used, cancelled, closed, inside, blocked or no_work.
	word string
	err  *apperr.Error
}

func (r *refusal) Error() string { return r.err.Error() }
func (r *refusal) Unwrap() error { return r.err }

// guessing limits how many codes that belong to nobody a person can try in a while.
const (
	guesses     = 20
	guessWindow = 15 * time.Minute
)

// atTheGate runs work that needs a shift at the gate, and records an attempt that was refused.
func (s *Service) atTheGate(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.SecurityGate) error) error {
	var g dbgen.SecurityGate
	err := s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) (err error) {
		if g, _, err = onDuty(ctx, q, p, gateID, permission); err != nil {
			return err
		}
		return fn(q, g)
	})
	var r *refusal
	if !errors.As(err, &r) {
		return err
	}
	if err := s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		id, err := q.AddGateEvent(ctx, dbgen.AddGateEventParams{
			TenantID: g.TenantID, SocietyID: g.SocietyID, GateID: &g.ID, Kind: refused, ActorID: &p.UserID, Reason: &r.word,
		})
		if err != nil {
			return err
		}
		return record(ctx, q, p, "visitor.entry.refuse", "gate_event", g.SocietyID, id, map[string]any{"gate_id": g.ID, "why": r.word})
	}); err != nil {
		return err
	}
	return r.err
}

// atAGate is atTheGate for what only happens at the edge of the society. A desk in a building lets nobody in or
// out: whoever stands there came through a gate.
func (s *Service) atAGate(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.SecurityGate) error) error {
	return s.atTheGate(ctx, p, gateID, permission, func(q *dbgen.Queries, g dbgen.SecurityGate) error {
		if g.BuildingID != nil {
			return apperr.Conflict("TOWER_DESK", "This is the desk of a building. Visitors come in and leave at a gate.")
		}
		return fn(q, g)
	})
}

// Shown is what someone shows or says at the gate: the token of a QR code, or six digits.
type Shown struct {
	Token *string `json:"token"`
	Code  *string `json:"code"`
	// PassID is for renovation work that is allowed today: the guard finds it in a list, and the workers show nothing.
	PassID *uuid.UUID `json:"pass_id"`
}

func (in Shown) given() bool { return in.Token != nil || in.Code != nil || in.PassID != nil }

// admission is what a code stands for.
type admission struct {
	credential uuid.UUID
	pass       *dbgen.GetPassRow
	// people are those on a pass for a group, also those who were taken off it.
	people []dbgen.ListPassPeopleRow
	helper *dbgen.SecurityHelper
	// units are the ones that a helper works for.
	units []dbgen.ListEngagementsRow
	// visit is the open one of someone who already came in with it.
	visit *dbgen.FindOpenVisitRow
}

// recognise finds what a code stands for, and locks it so that two gates decide one after another.
func (s *Service) recognise(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, g dbgen.SecurityGate, in Shown) (admission, error) {
	if in.PassID != nil {
		ps, err := q.GetPass(ctx, *in.PassID)
		if database.IsNoRows(err) || err == nil && (ps.SocietyID != g.SocietyID || ps.WorkID == nil) {
			return admission{}, apperr.NotFound("work")
		}
		if err != nil {
			return admission{}, err
		}
		return describe(ctx, q, dbgen.SecurityCredential{PassID: in.PassID})
	}
	n, err := q.CountUnknownCodes(ctx, dbgen.CountUnknownCodesParams{ActorID: &p.UserID, Since: time.Now().Add(-guessWindow)})
	if err != nil {
		return admission{}, err
	}
	if n >= guesses {
		return admission{}, apperr.TooManyAttempts()
	}
	find := dbgen.FindCredentialParams{SocietyID: g.SocietyID}
	if in.Token != nil {
		find.TokenHash = secure.HashToken(strings.TrimSpace(*in.Token))
	} else {
		find.CodeHash = s.codeHash(g.SocietyID, strings.TrimSpace(*in.Code))
	}
	if find.Today, err = q.SocietyToday(ctx, g.SocietyID); err != nil {
		return admission{}, err
	}
	c, err := q.FindCredential(ctx, find)
	if database.IsNoRows(err) {
		return admission{}, &refusal{"unknown", apperr.Conflict("CODE_UNKNOWN", "This code is not known here. It may have been replaced by a new one.")}
	}
	if err != nil {
		return admission{}, err
	}
	a, err := describe(ctx, q, c.SecurityCredential)
	// Somebody who came yesterday can leave with the code of yesterday.
	if err == nil && c.Old && a.visit == nil {
		err = &refusal{"old", apperr.Conflict("CODE_OLD", "This code was for another day. The visitor opens their link again to see the one of today.")}
	}
	return a, err
}

func describe(ctx context.Context, q *dbgen.Queries, c dbgen.SecurityCredential) (a admission, err error) {
	a.credential = c.ID
	if c.PassID != nil {
		if _, err := q.LockPass(ctx, *c.PassID); err != nil {
			return a, err
		}
		pass, err := q.GetPass(ctx, *c.PassID)
		if err != nil {
			return a, err
		}
		a.pass = &pass
		if a.people, err = q.ListPassPeople(ctx, pass.ID); err != nil {
			return a, err
		}
	} else {
		helper, err := q.LockHelper(ctx, *c.HelperID)
		if err != nil {
			return a, err
		}
		a.helper = &helper
		if a.units, err = q.ListEngagements(ctx, []uuid.UUID{helper.ID}); err != nil {
			return a, err
		}
	}
	open, err := q.FindOpenVisit(ctx, dbgen.FindOpenVisitParams{PassID: c.PassID, HelperID: c.HelperID})
	if database.IsNoRows(err) {
		return a, nil
	}
	a.visit = &open
	return a, err
}

// refuse says why someone may not come in now, or nil.
func (a admission) refuse(ctx context.Context, q *dbgen.Queries, society dbgen.PlatformSociety, registration *string) error {
	now, loc, err := clock(society)
	if err != nil {
		return err
	}
	check := dbgen.IsBlockedParams{SocietyID: society.ID, Registration: registration}
	if a.pass != nil {
		check.PhoneHash = a.pass.PhoneHash
	} else {
		check.PhoneHash = a.helper.PhoneHash
	}
	blocked, err := q.IsBlocked(ctx, check)
	if err != nil {
		return err
	}
	switch {
	case blocked || a.helper != nil && a.helper.BlockedAt != nil:
		return &refusal{"blocked", errBlocked()}
	case a.visit != nil && !a.group():
		return &refusal{"inside", apperr.Conflict("ALREADY_INSIDE", "Someone came in with this code at "+a.visit.EnteredAt.In(loc).Format("15:04")+" and has not left. Record the exit first.")}
	case a.helper != nil && len(a.units) == 0:
		return &refusal{"no_work", apperr.Conflict("NO_WORK", "This person does not work for anyone here now.")}
	case a.helper != nil:
		return nil
	case a.pass.RevokedAt != nil || !a.pass.HouseholdHere:
		return &refusal{"cancelled", apperr.Conflict("PASS_CANCELLED", "This pass was cancelled.")}
	case a.pass.SingleUse && a.pass.Used:
		return &refusal{"used", apperr.Conflict("PASS_USED", "This pass was for one visit and has been used.")}
	case !scheduleOf(*a.pass).openAt(now, loc):
		return &refusal{"closed", apperr.Conflict("PASS_NOT_NOW", "This pass is not valid now. It is for "+scheduleOf(*a.pass).words()+".")}
	}
	return nil
}

func (s schedule) words() string {
	day := func(t time.Time) string { return t.Format("2 January") }
	minute := func(m int16) string { return time.Date(2000, 1, 1, 0, int(m), 0, 0, time.UTC).Format("15:04") }
	out := day(s.first.Time)
	if !s.last.Time.Equal(s.first.Time) {
		out += " to " + day(s.last.Time)
	}
	if len(s.weekdays) > 0 {
		names := make([]string, len(s.weekdays))
		for i, d := range s.weekdays {
			names[i] = time.Weekday(d % 7).String()
		}
		out += " on " + strings.Join(names, ", ")
	}
	return out + ", " + minute(s.from) + " to " + minute(s.until)
}

// Checked tells the guard whom a code belongs to. Nothing has been recorded yet.
type Checked struct {
	Kind         string  `json:"kind"`
	Name         string  `json:"name"`
	Purpose      string  `json:"purpose"`
	PartySize    int32   `json:"party_size"`
	Registration *string `json:"registration"`
	// People are the names on a pass for a group, and null for any other.
	People []Expected `json:"people"`
	// Refused says why nobody else of a group comes in now, while some are inside and can leave.
	Refused *string `json:"refused"`
	// Units and HostNames say where the person is going.
	Units     string `json:"units"`
	HostNames string `json:"host_names"`
	// InsideVisitID is set for someone who is inside, so that the guard records the exit.
	InsideVisitID *uuid.UUID `json:"inside_visit_id"`
	InsideSince   *time.Time `json:"inside_since"`
}

func (s *Service) Check(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, in Shown) (out Checked, err error) {
	err = s.atAGate(ctx, p, gateID, authorization.EntryRecord, func(q *dbgen.Queries, g dbgen.SecurityGate) error {
		var v validate.Validator
		v.Check(in.given(), "code", "Scan or enter a code.")
		if err := v.Err(); err != nil {
			return err
		}
		a, err := s.recognise(ctx, q, p, g, in)
		if err != nil {
			return err
		}
		var units []uuid.UUID
		if a.pass != nil {
			out = Checked{Kind: byPass, Name: a.pass.VisitorName, Purpose: a.pass.Purpose, PartySize: a.pass.PartySize, Registration: a.pass.Registration, Units: a.pass.UnitCode}
			units = []uuid.UUID{a.pass.UnitID}
		} else {
			out = Checked{Kind: byHelper, Name: a.helper.Name, Purpose: byHelper, PartySize: 1, Units: codes(a.units)}
			for _, e := range a.units {
				units = append(units, e.UnitID)
			}
		}
		if a.visit != nil {
			out.InsideVisitID, out.InsideSince = &a.visit.ID, a.visit.EnteredAt
		}
		if a.group() {
			out.People = a.expected()
		}
		if a.visit == nil || a.group() {
			society, err := q.GetSociety(ctx, g.SocietyID)
			if err != nil {
				return err
			}
			err = a.refuse(ctx, q, society, out.Registration)
			var no *refusal
			if a.visit != nil && errors.As(err, &no) {
				out.Refused, err = &no.err.Message, nil
			}
			if err != nil {
				return err
			}
		}
		people, err := q.ListHosts(ctx, units)
		out.HostNames = household(people).names()
		return err
	})
	if err != nil {
		return Checked{}, err
	}
	return out, nil
}

func codes(units []dbgen.ListEngagementsRow) string {
	out := make([]string, len(units))
	for i, u := range units {
		out[i] = u.UnitCode
	}
	return strings.Join(out, ", ")
}

type NewWalkIn struct {
	UnitID      uuid.UUID `json:"unit_id"`
	VisitorName string    `json:"visitor_name"`
	Purpose     string    `json:"purpose"`
	PartySize   int32     `json:"party_size"`
	particulars
}

// AskHousehold registers someone who came without a pass, and asks the household whether to let them in.
func (s *Service) AskHousehold(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, in NewWalkIn, key string) (id uuid.UUID, err error) {
	err = s.atAGate(ctx, p, gateID, authorization.EntryRecord, func(q *dbgen.Queries, g dbgen.SecurityGate) error {
		in.VisitorName = strings.TrimSpace(in.VisitorName)
		var v validate.Validator
		v.Text("visitor_name", in.VisitorName, 120)
		v.OneOf("purpose", in.Purpose, "guest", "delivery", "service", "other")
		party(&v, &in.PartySize)
		in.check(&v)
		v.Check(in.UnitID != uuid.Nil, "unit_id", "Choose a unit.")
		if err := v.Err(); err != nil {
			return err
		}
		id, err = idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: "security.visit.ask", TenantID: &p.TenantID, ActorID: p.UserID, Input: []any{gateID, in}},
			func() (uuid.UUID, error) { return s.ask(ctx, q, p, g, in) })
		return err
	})
	return id, err
}

func (s *Service) ask(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, g dbgen.SecurityGate, in NewWalkIn) (uuid.UUID, error) {
	people, err := s.unitOf(ctx, q, g, in.UnitID)
	if err != nil {
		return uuid.Nil, err
	}
	if len(people) == 0 {
		return uuid.Nil, apperr.Conflict("NOBODY_THERE", "Nobody is recorded for this unit, so there is no one to ask.")
	}
	sealed, hash := s.contact(g.SocietyID, in.Phone)
	if blocked, err := q.IsBlocked(ctx, dbgen.IsBlockedParams{SocietyID: g.SocietyID, PhoneHash: hash, Registration: in.Registration}); err != nil {
		return uuid.Nil, err
	} else if blocked {
		return uuid.Nil, &refusal{"blocked", errBlocked()}
	}
	until := time.Now().Add(answerTime)
	id, err := q.CreateVisit(ctx, dbgen.CreateVisitParams{
		TenantID: g.TenantID, SocietyID: g.SocietyID, Kind: walkIn, UnitID: &in.UnitID, HouseholdSince: people.since(),
		VisitorName: in.VisitorName, Purpose: in.Purpose, PartySize: in.PartySize, Registration: in.Registration,
		PhoneSealed: sealed, PhoneHash: hash, Status: waiting, AnswerBy: &until, CreatedBy: &p.UserID,
	})
	if err != nil {
		return id, err
	}
	if err := happened(ctx, q, by(p), g, id, asked, nil, nil); err != nil {
		return id, err
	}
	return id, tell(ctx, q, notification.Announcement{
		SocietyID: g.SocietyID, Title: "Someone is waiting for you at the gate", Path: "/visits/" + id.String(),
		SubjectType: notification.SubjectWaiting, SubjectID: id, Urgent: true, Except: p.UserID,
	}, g.TenantID, people.logins())
}

// unitOf returns who answers for a unit of the gate's society.
func (s *Service) unitOf(ctx context.Context, q *dbgen.Queries, g dbgen.SecurityGate, unitID uuid.UUID) (household, error) {
	u, err := q.GetUnit(ctx, unitID)
	if database.IsNoRows(err) || err == nil && u.SocietyID != g.SocietyID {
		return nil, apperr.Invalid(apperr.Detail{Field: "unit_id", Message: "Choose a unit of this society."})
	}
	if err != nil {
		return nil, err
	}
	return hosts(ctx, q, unitID)
}

// author is who records something: a person, or a reader that recognised somebody by itself.
type author struct{ person, reader *uuid.UUID }

func by(p *authorization.Principal) author { return author{person: &p.UserID} }

// happened adds to the log of the gates, and to the audit trail with it.
func happened(ctx context.Context, q *dbgen.Queries, who author, g dbgen.SecurityGate, visitID uuid.UUID, kind string, reason, flag *string) error {
	row := dbgen.AddGateEventParams{
		TenantID: g.TenantID, SocietyID: g.SocietyID, VisitID: &visitID, Kind: kind, ActorID: who.person, ReaderID: who.reader, Reason: reason, Flag: flag,
	}
	if g.ID != uuid.Nil {
		row.GateID = &g.ID
	}
	if _, err := q.AddGateEvent(ctx, row); err != nil {
		return err
	}
	meta := map[string]any{"gate_id": row.GateID}
	if flag != nil {
		meta["flag"] = *flag
	}
	if who.reader != nil {
		meta["reader_id"] = *who.reader
	}
	return audit.Record(ctx, q, audit.Event{
		TenantID: &g.TenantID, SocietyID: &g.SocietyID, ActorID: who.person, Action: "visitor.visit." + kind,
		ResourceType: "visit", ResourceID: &visitID, Outcome: audit.Success, Metadata: meta,
	})
}

// lockVisit reads a visit of the gate's society that is not over yet, and keeps others from deciding on it.
func lockVisit(ctx context.Context, q *dbgen.Queries, g dbgen.SecurityGate, id uuid.UUID) (dbgen.SecurityVisit, error) {
	if err := q.LockPassOfVisit(ctx, id); err != nil {
		return dbgen.SecurityVisit{}, err
	}
	v, err := q.LockVisit(ctx, id)
	if database.IsNoRows(err) || err == nil && (v.TenantID != g.TenantID || v.SocietyID != g.SocietyID) {
		return v, apperr.Invalid(apperr.Detail{Field: "visit_id", Message: "Choose a visitor from the list."})
	}
	return v, err
}

func lapsed(v dbgen.SecurityVisit) bool {
	return v.Status != inside && v.Status != left && time.Since(v.CreatedAt) > patience
}

var (
	errLapsed = apperr.Conflict("VISIT_LAPSED", "This was too long ago. Register the visitor again.")
	errClosed = apperr.Conflict("VISIT_CLOSED", "This was already dealt with. Reload to see how.")
)

type Call struct {
	Name  string `json:"name"`
	Phone string `json:"phone"`
}

type VisitRef struct {
	VisitID uuid.UUID `json:"visit_id"`
}

// CallHousehold gives the number of someone who agreed to be phoned by the gate, while a visitor waits for
// their answer. The app passes it on to the phone without showing it.
func (s *Service) CallHousehold(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, in VisitRef) (out Call, err error) {
	err = s.atTheGate(ctx, p, gateID, authorization.EntryRecord, func(q *dbgen.Queries, g dbgen.SecurityGate) error {
		v, err := lockVisit(ctx, q, g, in.VisitID)
		if err != nil {
			return err
		}
		if v.Status != waiting || lapsed(v) {
			return errClosed
		}
		host, err := q.GetHostPhone(ctx, *v.UnitID)
		if database.IsNoRows(err) {
			return apperr.Conflict("NO_CALLS", "Nobody in this household has agreed to be phoned by the gate.")
		}
		if err != nil {
			return err
		}
		out = Call{host.DisplayName, host.Phone}
		return record(ctx, q, p, "visitor.visit.call", "visit", g.SocietyID, v.ID, map[string]any{"resident_id": host.ResidentID})
	})
	return out, err
}

// Arrival is someone who comes in: with a code, or as a visitor whom the household was asked about.
type Arrival struct {
	Shown
	VisitID *uuid.UUID `json:"visit_id"`
	// PartySize and Registration replace what the pass says, if they differ.
	PartySize    *int32  `json:"party_size"`
	Registration *string `json:"registration"`
	// People are those of a group who came.
	People []uuid.UUID `json:"people"`
	// Reason is needed when the guard decides because the household did not answer.
	Reason *string `json:"reason"`
}

func (s *Service) Enter(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, in Arrival, key string) (id uuid.UUID, err error) {
	err = s.atAGate(ctx, p, gateID, authorization.EntryRecord, func(q *dbgen.Queries, g dbgen.SecurityGate) error {
		in.Reason, in.Registration = validate.Clean(in.Reason), plate(in.Registration)
		var v validate.Validator
		v.Check(in.given() != (in.VisitID != nil), "code", "Scan or enter a code, or choose a visitor.")
		v.Optional("reason", in.Reason, 500)
		v.Optional("registration", in.Registration, 20)
		if in.PartySize != nil {
			party(&v, in.PartySize)
		}
		if err := v.Err(); err != nil {
			return err
		}
		// The code itself stays out of what is stored about the request.
		input := in
		input.Shown = Shown{}
		id, err = idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: "security.visit.enter", TenantID: &p.TenantID, ActorID: p.UserID, Input: []any{gateID, input}},
			func() (uuid.UUID, error) {
				if in.VisitID != nil {
					return *in.VisitID, s.enterAsked(ctx, q, p, g, in)
				}
				return s.enterWithCode(ctx, q, p, g, in)
			})
		return err
	})
	return id, err
}

func (s *Service) enterWithCode(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, g dbgen.SecurityGate, in Arrival) (uuid.UUID, error) {
	a, err := s.recognise(ctx, q, p, g, in.Shown)
	if err != nil {
		return uuid.Nil, err
	}
	society, err := q.GetSociety(ctx, g.SocietyID)
	if err != nil {
		return uuid.Nil, err
	}
	row := a.visitRow(g, by(p), time.Now())
	if in.Registration != nil {
		row.Registration = in.Registration
	}
	switch {
	case a.group():
		if err := a.choose(in.People, stateExpected, "Choose who of the names has come."); err != nil {
			return uuid.Nil, err
		}
		row.PartySize = int32(len(in.People)) //nolint:gosec // At most fifty.
	case len(in.People) > 0:
		return uuid.Nil, apperr.Invalid(apperr.Detail{Field: "people", Message: "There are no names on this pass."})
	case in.PartySize != nil:
		if *in.PartySize > row.PartySize {
			return uuid.Nil, apperr.Invalid(apperr.Detail{Field: "party_size", Message: "More people than the pass is for. Ask the household about the others."})
		}
		row.PartySize = *in.PartySize
	}
	if err := a.refuse(ctx, q, society, row.Registration); err != nil {
		return uuid.Nil, err
	}
	id, err := a.comeIn(ctx, q, by(p), g, row)
	if err != nil || !a.group() {
		return id, err
	}
	return id, q.AddVisitPeople(ctx, dbgen.AddVisitPeopleParams{VisitID: id, People: in.People})
}

// comeIn records the visit of someone who may come in, and tells whoever invited them.
func (a admission) comeIn(ctx context.Context, q *dbgen.Queries, who author, g dbgen.SecurityGate, row dbgen.CreateVisitParams) (uuid.UUID, error) {
	id, err := q.CreateVisit(ctx, row)
	if err != nil {
		return id, err
	}
	if err := happened(ctx, q, who, g, id, entered, nil, nil); err != nil {
		return id, err
	}
	// Helpers come every day, and so do workers. Their household looks at the list of days instead.
	if a.pass == nil || a.pass.WorkID != nil {
		return id, nil
	}
	people, err := hosts(ctx, q, a.pass.UnitID)
	if err != nil {
		return id, err
	}
	return id, tell(ctx, q, notification.Announcement{
		SocietyID: g.SocietyID, Title: "Your visitor has come in", Path: "/visits/" + id.String(),
		SubjectType: "visit", SubjectID: id, Except: deref(who.person),
	}, g.TenantID, slices.DeleteFunc(people.logins(), func(u uuid.UUID) bool { return u != a.pass.CreatedBy }))
}

// visitRow is the visit of someone who comes in with a code.
func (a admission) visitRow(g dbgen.SecurityGate, who author, at time.Time) dbgen.CreateVisitParams {
	row := dbgen.CreateVisitParams{
		TenantID: g.TenantID, SocietyID: g.SocietyID, Status: inside, EnteredAt: &at, EntryGateID: &g.ID, CreatedBy: who.person, ReaderID: who.reader,
	}
	if ps := a.pass; ps != nil {
		row.Kind, row.PassID, row.UnitID, row.HouseholdSince = byPass, &ps.ID, &ps.UnitID, ps.HouseholdSince
		row.VisitorName, row.Purpose, row.PartySize, row.Registration = ps.VisitorName, ps.Purpose, ps.PartySize, ps.Registration
		row.PhoneSealed, row.PhoneHash, row.Overnight = ps.PhoneSealed, ps.PhoneHash, ps.Overnight
	} else {
		row.Kind, row.HelperID, row.VisitorName, row.Purpose, row.PartySize = byHelper, &a.helper.ID, a.helper.Name, byHelper, 1
	}
	return row
}

// enterAsked lets in a visitor whom the household was asked about. Nobody gets in by waiting: without an
// answer it takes a guard who decides it and says why.
func (s *Service) enterAsked(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, g dbgen.SecurityGate, in Arrival) error {
	v, err := lockVisit(ctx, q, g, *in.VisitID)
	if err != nil {
		return err
	}
	var reason, flag *string
	switch {
	case lapsed(v):
		return errLapsed
	case v.Status == denied:
		return apperr.Conflict("VISIT_DENIED", "The household said no.")
	case v.Status == waiting && v.Kind == byScan: // Nobody but the visitor has said who this is.
		return apperr.Conflict("NOT_AGREED", "The home has not agreed yet. Call them, or register the visitor yourself.")
	case v.Status == waiting && time.Now().Before(*v.AnswerBy):
		return apperr.Conflict("STILL_WAITING", "The household still has time to answer. You can decide five minutes after you asked.")
	case v.Status == waiting && in.Reason == nil:
		return apperr.Invalid(apperr.Detail{Field: "reason", Message: "Say why you let this visitor in without an answer."})
	case v.Status == waiting:
		word := flagNoAnswer
		reason, flag = in.Reason, &word
	case v.Status != approved:
		return errClosed
	}
	row := dbgen.EnterVisitParams{GateID: g.ID, Registration: v.Registration, PartySize: v.PartySize, ID: v.ID}
	if in.Registration != nil {
		row.Registration = in.Registration
	}
	if in.PartySize != nil {
		if *in.PartySize > row.PartySize {
			return apperr.Invalid(apperr.Detail{Field: "party_size", Message: "More people than the household was asked about."})
		}
		row.PartySize = *in.PartySize
	}
	if blocked, err := q.IsBlocked(ctx, dbgen.IsBlockedParams{SocietyID: g.SocietyID, PhoneHash: v.PhoneHash, Registration: row.Registration}); err != nil {
		return err
	} else if blocked {
		return &refusal{"blocked", errBlocked()}
	}
	if err := q.EnterVisit(ctx, row); err != nil {
		return err
	}
	if err := happened(ctx, q, by(p), g, v.ID, entered, reason, flag); err != nil || flag == nil {
		return err
	}
	people, err := hosts(ctx, q, *v.UnitID)
	if err != nil {
		return err
	}
	return tell(ctx, q, notification.Announcement{
		SocietyID: g.SocietyID, Title: "The gate let in a visitor for you, because nobody answered", Path: "/visits/" + v.ID.String(),
		SubjectType: "visit", SubjectID: v.ID, Except: p.UserID,
	}, g.TenantID, people.logins())
}

type NewOverride struct {
	VisitorName  string     `json:"visitor_name"`
	PartySize    int32      `json:"party_size"`
	Registration *string    `json:"registration"`
	UnitID       *uuid.UUID `json:"unit_id"`
	Reason       string     `json:"reason"`
}

func (in *NewOverride) check() error {
	in.VisitorName, in.Reason, in.Registration = strings.TrimSpace(in.VisitorName), strings.TrimSpace(in.Reason), plate(in.Registration)
	var v validate.Validator
	v.Text("visitor_name", in.VisitorName, 120)
	v.Text("reason", in.Reason, 500)
	v.Optional("registration", in.Registration, 20)
	party(&v, &in.PartySize)
	return v.Err()
}

// Override lets someone in at once, such as an ambulance. It passes over every check, so the supervisors
// hear of it and have to look at it.
func (s *Service) Override(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, in NewOverride, key string) (id uuid.UUID, err error) {
	err = s.atAGate(ctx, p, gateID, authorization.EntryRecord, func(q *dbgen.Queries, g dbgen.SecurityGate) error {
		if err := in.check(); err != nil {
			return err
		}
		id, err = idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: "security.visit.override", TenantID: &p.TenantID, ActorID: p.UserID, Input: []any{gateID, in}},
			func() (uuid.UUID, error) {
				now := time.Now()
				row, err := s.overrideRow(ctx, q, g, p.UserID, in, now)
				if err != nil {
					return uuid.Nil, err
				}
				id, err := q.CreateVisit(ctx, row)
				if err != nil {
					return id, err
				}
				flag := flagEmergency
				if err := happened(ctx, q, by(p), g, id, entered, &in.Reason, &flag); err != nil {
					return id, err
				}
				return id, tellReviewers(ctx, q, p, g, "A guard let someone in without a pass", "visit", id)
			})
		return err
	})
	return id, err
}

func (s *Service) overrideRow(ctx context.Context, q *dbgen.Queries, g dbgen.SecurityGate, guard uuid.UUID, in NewOverride, at time.Time) (dbgen.CreateVisitParams, error) {
	row := dbgen.CreateVisitParams{
		TenantID: g.TenantID, SocietyID: g.SocietyID, Kind: byOverride, UnitID: in.UnitID, VisitorName: in.VisitorName, Purpose: flagEmergency,
		PartySize: in.PartySize, Registration: in.Registration, Status: inside, EnteredAt: &at, EntryGateID: &g.ID, CreatedBy: &guard,
	}
	if in.UnitID != nil {
		people, err := s.unitOf(ctx, q, g, *in.UnitID)
		if err != nil {
			return row, err
		}
		row.HouseholdSince = people.since()
	}
	return row, nil
}

func tellReviewers(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, g dbgen.SecurityGate, title, kind string, id uuid.UUID) error {
	return notification.Announce(ctx, q, g.TenantID, notification.Announcement{
		SocietyID: g.SocietyID, Topic: notification.Gate, Title: title, Path: "/gate-log",
		SubjectType: kind, SubjectID: id, Permission: authorization.OverrideReview, Except: p.UserID,
	})
}

type Departure struct {
	Shown
	VisitID *uuid.UUID `json:"visit_id"`
	// People are those of a group who leave. Without them, everybody does.
	People []uuid.UUID `json:"people"`
}

// Leave records an exit, at whichever gate the person came in. A pass that has ended meanwhile does not
// keep anyone inside.
func (s *Service) Leave(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, in Departure) error {
	return s.atAGate(ctx, p, gateID, authorization.ExitRecord, func(q *dbgen.Queries, g dbgen.SecurityGate) error {
		var check validate.Validator
		check.Check(in.given() != (in.VisitID != nil), "code", "Scan or enter a code, or choose a visitor.")
		if err := check.Err(); err != nil {
			return err
		}
		if in.VisitID == nil {
			a, err := s.recognise(ctx, q, p, g, in.Shown)
			if err != nil {
				return err
			}
			if a.visit == nil {
				return apperr.Conflict("NOT_INSIDE", "Nobody came in with this code, or they have already left.")
			}
			// Without names, a group came in before anybody could tick them, and leaves together.
			if all := a.inside(); a.group() && len(in.People)+len(all) > 0 {
				if len(in.People) == 0 {
					in.People = all
				}
				return a.someLeave(ctx, q, p, g, in.People)
			}
			in.VisitID = &a.visit.ID
		}
		v, err := lockVisit(ctx, q, g, *in.VisitID)
		if err != nil {
			return err
		}
		if v.Status != inside {
			return errClosed
		}
		if len(in.People) > 0 {
			if v.PassID == nil {
				return apperr.Invalid(apperr.Detail{Field: "people", Message: "There are no names on this pass."})
			}
			a, err := describe(ctx, q, dbgen.SecurityCredential{PassID: v.PassID})
			if err != nil {
				return err
			}
			return a.someLeave(ctx, q, p, g, in.People)
		}
		if _, err := q.LeaveVisit(ctx, dbgen.LeaveVisitParams{LeftAt: time.Now(), GateID: g.ID, ID: v.ID}); err != nil {
			return err
		}
		return happened(ctx, q, by(p), g, v.ID, left, nil, nil)
	})
}

type Refusal struct {
	VisitID uuid.UUID `json:"visit_id"`
	Reason  *string   `json:"reason"`
}

// TurnAway closes the visit of someone who does not come in.
func (s *Service) TurnAway(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, in Refusal) error {
	return s.atAGate(ctx, p, gateID, authorization.EntryRecord, func(q *dbgen.Queries, g dbgen.SecurityGate) error {
		in.Reason = validate.Clean(in.Reason)
		var check validate.Validator
		check.Optional("reason", in.Reason, 500)
		if err := check.Err(); err != nil {
			return err
		}
		v, err := lockVisit(ctx, q, g, in.VisitID)
		if err != nil {
			return err
		}
		if v.Status != waiting && v.Status != approved && v.Status != denied {
			return errClosed
		}
		if err := q.TurnAwayVisit(ctx, v.ID); err != nil {
			return err
		}
		return happened(ctx, q, by(p), g, v.ID, turnedAway, in.Reason, nil)
	})
}

type DeskVisit struct {
	ID            uuid.UUID  `json:"id"`
	Kind          string     `json:"kind"`
	VisitorName   string     `json:"visitor_name"`
	Purpose       string     `json:"purpose"`
	PartySize     int32      `json:"party_size"`
	Registration  *string    `json:"registration"`
	Status        string     `json:"status"`
	Units         string     `json:"units"`
	HostNames     string     `json:"host_names"`
	AskedAt       time.Time  `json:"asked_at"`
	AnswerBy      *time.Time `json:"answer_by"`
	EnteredAt     *time.Time `json:"entered_at"`
	EntryGateName *string    `json:"entry_gate_name"`
	// CanCall means that someone in the household agreed to be phoned by the gate.
	CanCall bool `json:"can_call"`
	// TooLong marks someone who is inside for longer than the society allows.
	TooLong bool    `json:"too_long"`
	Parking *string `json:"parking"`
	// Here is for the desk of a building: this visitor is on the way to it.
	Here bool `json:"here"`
	// People are the names of a group that is inside, or null.
	People []VisitPerson `json:"people"`
}

// Desk is what a guard on shift works with: who waits and who is inside.
type Desk struct {
	// Now lets the app count down without trusting the clock of the device.
	Now    time.Time   `json:"now"`
	Visits []DeskVisit `json:"visits"`
}

func (s *Service) Desk(ctx context.Context, p *authorization.Principal, gateID uuid.UUID) (out Desk, err error) {
	err = s.atTheGate(ctx, p, gateID, authorization.GateEventView, func(q *dbgen.Queries, g dbgen.SecurityGate) error {
		out.Now = time.Now()
		rows, err := q.ListDeskVisits(ctx, dbgen.ListDeskVisitsParams{SocietyID: g.SocietyID, Since: out.Now.Add(-patience)})
		if err != nil {
			return err
		}
		var units, helpers, groups []uuid.UUID
		for _, r := range rows {
			if r.Kind == byPass && r.Status == inside {
				groups = append(groups, r.ID)
			}
			if r.UnitID != nil && r.Status != inside {
				units = append(units, *r.UnitID)
			}
			if r.HelperID != nil {
				helpers = append(helpers, *r.HelperID)
			}
		}
		people, err := q.ListHosts(ctx, units)
		if err != nil {
			return err
		}
		engagements, err := q.ListEngagements(ctx, helpers)
		if err != nil {
			return err
		}
		names, err := peopleOfVisits(ctx, q, groups)
		if err != nil {
			return err
		}
		out.Visits = httpx.Convert(rows, func(r dbgen.ListDeskVisitsRow) DeskVisit {
			v := DeskVisit{
				r.ID, r.Kind, r.VisitorName, r.Purpose, r.PartySize, r.Registration, r.Status, "", "",
				r.CreatedAt, r.AnswerBy, r.EnteredAt, r.EntryGateName, false, r.TooLong, r.ParkingLabel, g.BuildingID != nil && deref(r.BuildingID) == *g.BuildingID, names[r.ID],
			}
			switch {
			case r.UnitCode != nil:
				there := household(slices.DeleteFunc(slices.Clone(people), func(h dbgen.ListHostsRow) bool { return h.UnitID != *r.UnitID }))
				v.Units, v.HostNames, v.CanCall = *r.UnitCode, there.names(), r.Status == waiting && there.canCall()
			case r.HelperID != nil:
				v.Units = codes(slices.DeleteFunc(slices.Clone(engagements), func(e dbgen.ListEngagementsRow) bool { return e.HelperID != *r.HelperID }))
			}
			return v
		})
		return nil
	})
	return out, err
}

type VisitListItem struct {
	ID            uuid.UUID  `json:"id"`
	Kind          string     `json:"kind"`
	VisitorName   string     `json:"visitor_name"`
	Purpose       string     `json:"purpose"`
	PartySize     int32      `json:"party_size"`
	Registration  *string    `json:"registration"`
	Status        string     `json:"status"`
	UnitCode      *string    `json:"unit_code"`
	CreatedAt     time.Time  `json:"created_at"`
	AnswerBy      *time.Time `json:"answer_by"`
	EnteredAt     *time.Time `json:"entered_at"`
	EntryGateName *string    `json:"entry_gate_name"`
	LeftAt        *time.Time `json:"left_at"`
	ExitGateName  *string    `json:"exit_gate_name"`
	TooLong       bool       `json:"too_long"`
}

// Which limits a list of visits to those who wait for an answer now, or who are inside for too long.
type Which struct{ Waiting, TooLong bool }

func (s *Service) getVisits(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "societyId", "society")
	if err != nil {
		return err
	}
	c, err := httpx.ParseCursor(r)
	if err != nil {
		return err
	}
	page, err := s.Visits(r.Context(), authorization.FromContext(r.Context()), id, Which{r.URL.Query().Get("waiting") == "true", r.URL.Query().Get("too_long") == "true"}, c)
	if err != nil {
		return err
	}
	return httpx.Page(w, r, page)
}

func visits(ctx context.Context, q *dbgen.Queries, onlyFor *uuid.UUID, which dbgen.ListVisitsParams) (rows []dbgen.ListVisitsRow, err error) {
	if onlyFor == nil {
		return q.ListVisits(ctx, which)
	}
	own, err := q.ListHouseholdVisits(ctx, dbgen.ListHouseholdVisitsParams{
		UserID: *onlyFor, SocietyID: which.SocietyID, Waiting: which.Waiting, TooLong: which.TooLong, Since: which.Since,
		BeforeAt: which.BeforeAt, BeforeID: which.BeforeID, RowLimit: which.RowLimit,
	})
	for _, r := range own {
		rows = append(rows, dbgen.ListVisitsRow(r))
	}
	return rows, err
}

// Visits lists who came, newest first, or only who waits for an answer now. A resident gets the visitors
// of their household.
func (s *Service) Visits(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, which Which, c httpx.Cursor) (page httpx.PageOf[VisitListItem], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		onlyFor, err := ownOrAll(ctx, q, p, societyID, authorization.PassView)
		if err != nil {
			return err
		}
		rows, err := visits(ctx, q, onlyFor, dbgen.ListVisitsParams{
			SocietyID: societyID, Waiting: which.Waiting, TooLong: which.TooLong, Since: time.Now().Add(-patience),
			BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
		})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListVisitsRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
			func(r dbgen.ListVisitsRow) VisitListItem {
				return VisitListItem{
					r.ID, r.Kind, r.VisitorName, r.Purpose, r.PartySize, r.Registration, status(r.Status, r.CreatedAt), r.UnitCode, r.CreatedAt,
					r.AnswerBy, r.EnteredAt, r.EntryGateName, r.LeftAt, r.ExitGateName, r.TooLong,
				}
			})
		return err
	})
	return page, err
}

// status calls a visit lapsed that nobody dealt with.
func status(s string, at time.Time) string {
	if (s == waiting || s == approved || s == denied) && time.Since(at) > patience {
		return "lapsed"
	}
	return s
}

type VisitEvent struct {
	ID         uuid.UUID `json:"id"`
	Kind       string    `json:"kind"`
	Reason     *string   `json:"reason"`
	Flag       *string   `json:"flag"`
	OccurredAt time.Time `json:"occurred_at"`
	// Offline events were recorded without a connection: the server had confirmed nothing.
	Offline   bool    `json:"offline"`
	GateName  *string `json:"gate_name"`
	ActorName string  `json:"actor_name"`
}

type Visit struct {
	VisitListItem
	// Phone is null for someone who may not see it.
	Phone     *string      `json:"phone"`
	CanAnswer bool         `json:"can_answer"`
	Events    []VisitEvent `json:"events"`
	// AnswerNeedsReason is set for someone who would answer for a household that is not their own.
	AnswerNeedsReason bool `json:"answer_needs_reason"`
	// Overnight visitors never count as staying too long. CanStay means that the caller may say so.
	Overnight bool    `json:"overnight"`
	CanStay   bool    `json:"can_stay"`
	Parking   *string `json:"parking"`
	// People are the names of a group, or null.
	People []VisitPerson `json:"people"`
}

func loadVisit(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetVisitRow, authorization.Resource, error) {
	r, err := q.GetVisit(ctx, id)
	if database.IsNoRows(err) || err == nil && outside(p, r.TenantID, r.SocietyID) {
		return r, authorization.Resource{}, apperr.NotFound("visit")
	}
	if err != nil {
		return r, authorization.Resource{}, err
	}
	at := authorization.Resource{ID: r.ID, TenantID: r.TenantID, SocietyID: r.SocietyID}
	if r.UnitID != nil && r.HouseholdHere {
		people, err := hosts(ctx, q, *r.UnitID)
		if err != nil {
			return r, at, err
		}
		at.UnitID, at.Owners = *r.UnitID, people.logins()
	}
	return r, at, hide(p, p.Require(permission, at), authorization.PassView, at, "visit")
}

func (s *Service) Visit(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Visit, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, at, err := loadVisit(ctx, q, p, id, authorization.PassView)
		if err != nil {
			return err
		}
		events, err := q.ListVisitEvents(ctx, id)
		if err != nil {
			return err
		}
		own := slices.Contains(at.Owners, p.UserID)
		names, err := peopleOfVisits(ctx, q, []uuid.UUID{id})
		if err != nil {
			return err
		}
		out = Visit{
			VisitListItem: VisitListItem{
				r.ID, r.Kind, r.VisitorName, r.Purpose, r.PartySize, r.Registration, status(r.Status, r.CreatedAt), r.UnitCode, r.CreatedAt,
				r.AnswerBy, r.EnteredAt, r.EntryGateName, r.LeftAt, r.ExitGateName, r.LongStayToldAt != nil && !r.Overnight,
			},
			Overnight: r.Overnight, Parking: r.ParkingLabel, People: names[id],
			AnswerNeedsReason: !own,
			Events: httpx.Convert(events, func(e dbgen.ListVisitEventsRow) VisitEvent {
				return VisitEvent{e.ID, e.Kind, e.Reason, e.Flag, e.OccurredAt, e.DeviceID != nil, e.GateName, e.ActorName}
			}),
		}
		out.CanAnswer = out.Status == waiting && p.Holds(authorization.PassApprove, at)
		out.CanStay = r.UnitID != nil && !r.Overnight && (out.Status == approved || out.Status == inside) && p.Holds(authorization.PassApprove, at)
		if p.Holds(authorization.ContactView, at) {
			out.Phone, err = s.open(r.SocietyID, r.PhoneSealed)
		}
		if err != nil {
			return err
		}
		return errors.Join(notification.Seen(ctx, q, p.UserID, notification.SubjectWaiting, id), notification.Seen(ctx, q, p.UserID, "visit", id))
	})
	return out, err
}

type Answer struct {
	Reason *string `json:"reason"`
}

func (s *Service) ApproveVisit(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Answer) error {
	return s.answer(ctx, p, id, approved, in)
}

func (s *Service) DenyVisit(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Answer) error {
	return s.answer(ctx, p, id, denied, in)
}

// answer is for the household. A supervisor can answer in its place, and then has to say why.
func (s *Service) answer(ctx context.Context, p *authorization.Principal, id uuid.UUID, word string, in Answer) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, at, err := loadVisit(ctx, q, p, id, authorization.PassApprove)
		if err != nil {
			return err
		}
		in.Reason = validate.Clean(in.Reason)
		var check validate.Validator
		check.Optional("reason", in.Reason, 500)
		check.Check(in.Reason != nil || slices.Contains(at.Owners, p.UserID), "reason", "Say why you answer in place of the household.")
		if err := check.Err(); err != nil {
			return err
		}
		v, err := q.LockVisit(ctx, id)
		if err != nil {
			return err
		}
		if v.Status != waiting {
			return errClosed
		}
		if lapsed(v) {
			return errLapsed
		}
		if err := q.AnswerVisit(ctx, dbgen.AnswerVisitParams{Status: word, AnsweredBy: p.UserID, ID: id}); err != nil {
			return err
		}
		return happened(ctx, q, by(p), dbgen.SecurityGate{TenantID: r.TenantID, SocietyID: r.SocietyID}, id, word, in.Reason, nil)
	})
}
