package security

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/mail"
	"github.com/pradiptac/socman/backend/internal/platform/message"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// usualLongStay is after how many hours a visitor counts as staying too long, until the society says otherwise.
const usualLongStay = 4

// EmergencyNumber is whom people call. The platform calls nobody.
type EmergencyNumber struct {
	Name  string `json:"name"`
	Phone string `json:"phone"`
}

// usualNumbers are shown until a society enters its own: an empty list helps nobody.
func usualNumbers(jurisdiction string) []EmergencyNumber {
	if jurisdiction == "IN" || strings.HasPrefix(jurisdiction, "IN-") {
		return []EmergencyNumber{{"Police, fire and ambulance", "112"}}
	}
	return []EmergencyNumber{}
}

// Settings are what a society decides about safety and its gates.
type Settings struct {
	// LongStayHours is null when nobody is told of visitors who stay long.
	LongStayHours *int16            `json:"long_stay_hours"`
	Numbers       []EmergencyNumber `json:"numbers"`
}

func (s *Service) Settings(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out Settings, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if !p.Holds(authorization.SafetyView, tenancy.At(society)) {
			// Guards have their role at one gate, and need the numbers just as much.
			if err := p.RequireSomewhere(authorization.SafetyView); err != nil {
				return err
			}
		}
		out, err = settings(ctx, q, society)
		return err
	})
	return out, err
}

func settings(ctx context.Context, q *dbgen.Queries, society dbgen.PlatformSociety) (out Settings, err error) {
	hours := int16(usualLongStay)
	out.LongStayHours = &hours
	if row, err := q.GetSafetySettings(ctx, society.ID); err == nil {
		out.LongStayHours = row.LongStayHours
	} else if !database.IsNoRows(err) {
		return out, err
	}
	rows, err := q.ListEmergencyNumbers(ctx, society.ID)
	out.Numbers = httpx.Convert(rows, func(n dbgen.ListEmergencyNumbersRow) EmergencyNumber { return EmergencyNumber(n) })
	if len(rows) == 0 {
		out.Numbers = usualNumbers(society.JurisdictionCode)
	}
	return out, err
}

func (s *Service) SetSettings(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in Settings) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := inSociety(ctx, q, p, societyID, authorization.SafetyManage)
		if err != nil {
			return err
		}
		var v validate.Validator
		v.Check(in.LongStayHours == nil || *in.LongStayHours >= 1 && *in.LongStayHours <= 72, "long_stay_hours", "Enter from 1 to 72 hours.")
		v.Check(len(in.Numbers) <= 10, "numbers", "Ten numbers are enough.")
		for i := range in.Numbers {
			n := &in.Numbers[i]
			n.Name, n.Phone = strings.TrimSpace(n.Name), strings.TrimSpace(n.Phone)
			v.Text("numbers", n.Name, 60)
			v.Text("numbers", n.Phone, 30)
			v.Check(len(digits(n.Phone)) >= 3, "numbers", "Enter a phone number.")
		}
		if err := v.Err(); err != nil {
			return err
		}
		if err := q.SetSafetySettings(ctx, dbgen.SetSafetySettingsParams{SocietyID: societyID, TenantID: society.TenantID, LongStayHours: in.LongStayHours, UpdatedBy: p.UserID}); err != nil {
			return err
		}
		if err := q.ClearEmergencyNumbers(ctx, societyID); err != nil {
			return err
		}
		for i, n := range in.Numbers {
			if err := q.AddEmergencyNumber(ctx, dbgen.AddEmergencyNumberParams{
				TenantID: society.TenantID, SocietyID: societyID, Position: int16(i + 1), Name: n.Name, Phone: n.Phone, //nolint:gosec // At most ten.
			}); err != nil {
				return err
			}
		}
		return record(ctx, q, p, "security.settings.update", "society", societyID, societyID, map[string]any{"long_stay_hours": in.LongStayHours, "numbers": len(in.Numbers)})
	})
}

type EmergencyListItem struct {
	ID           uuid.UUID  `json:"id"`
	Kind         string     `json:"kind"`
	UnitCode     *string    `json:"unit_code"`
	BuildingName *string    `json:"building_name"`
	Place        *string    `json:"place"`
	RaisedBy     string     `json:"raised_by"`
	RaisedAt     time.Time  `json:"raised_at"`
	ComingBy     *string    `json:"coming_by"`
	ComingAt     *time.Time `json:"coming_at"`
	ClosedAt     *time.Time `json:"closed_at"`
}

func listEmergencies(ctx context.Context, q *dbgen.Queries, in dbgen.ListEmergenciesParams, c httpx.Cursor) (httpx.PageOf[EmergencyListItem], error) {
	in.BeforeAt, in.BeforeID, in.RowLimit = c.BeforeAt, c.BeforeID, c.Fetch()
	rows, err := q.ListEmergencies(ctx, in)
	return httpx.NewPage(rows, c,
		func(r dbgen.ListEmergenciesRow) (time.Time, uuid.UUID) { return r.RaisedAt, r.ID },
		func(r dbgen.ListEmergenciesRow) EmergencyListItem {
			return EmergencyListItem{r.ID, r.Kind, r.UnitCode, r.BuildingName, r.Place, r.RaisedByName, r.RaisedAt, r.ComingByName, r.ComingAt, r.ClosedAt}
		}), err
}

func (s *Service) getEmergencies(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "societyId", "society")
	if err != nil {
		return err
	}
	c, err := httpx.ParseCursor(r)
	if err != nil {
		return err
	}
	page, err := s.Emergencies(r.Context(), authorization.FromContext(r.Context()), id, r.URL.Query().Get("open") == "true", c)
	if err != nil {
		return err
	}
	return httpx.Page(w, r, page)
}

// Emergencies lists alarms, newest first. Whoever is not in charge gets their own. That goes for the rest of the
// household too: somebody may need help because of a person they live with.
func (s *Service) Emergencies(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, onlyOpen bool, c httpx.Cursor) (page httpx.PageOf[EmergencyListItem], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		at, err := onDutyIn(ctx, q, p, tenancy.At(society))
		if err != nil {
			return err
		}
		var onlyFor *uuid.UUID
		if !p.Holds(authorization.EmergencyView, at) {
			if err := p.RequireSomewhere(authorization.EmergencyView); err != nil {
				return err
			}
			onlyFor = &p.UserID
		}
		page, err = listEmergencies(ctx, q, dbgen.ListEmergenciesParams{SocietyID: societyID, OnlyFor: onlyFor, OnlyOpen: onlyOpen}, c)
		return err
	})
	return page, err
}

// onDutyIn adds the gate at which the caller is on shift now. An alarm concerns every guard on duty, at whichever
// gate, and none who has gone home.
func onDutyIn(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, at authorization.Resource) (authorization.Resource, error) {
	sh, err := q.GetOpenShift(ctx, dbgen.GetOpenShiftParams{SocietyID: at.SocietyID, UserID: p.UserID})
	if database.IsNoRows(err) {
		return at, nil
	}
	at.GateID = sh.GateID
	return at, err
}

type NewEmergency struct {
	Kind   string     `json:"kind"`
	UnitID *uuid.UUID `json:"unit_id"`
	// Place says where help has to go, if that is not a unit.
	Place *string `json:"place"`
}

// samePress is how long the same alarm of the same person counts as one, for whoever presses twice in a panic.
const samePress = time.Minute

// RaiseEmergency tells the guards on duty, the supervisors and the emergency contacts of whoever raises it. A new
// alarm takes the place of one that is still open, perhaps because a guard forgot to end it: it must be heard.
func (s *Service) RaiseEmergency(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewEmergency) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		at, err := onDutyIn(ctx, q, p, tenancy.At(society))
		if err != nil {
			return err
		}
		at.Owners = []uuid.UUID{p.UserID}
		if err := p.Require(authorization.EmergencyRaise, at); err != nil {
			return err
		}
		in.Place = validate.Clean(in.Place)
		var v validate.Validator
		v.OneOf("kind", in.Kind, "medical", "fire", "lift", "threat", "other")
		v.Optional("place", in.Place, 200)
		v.Check(in.UnitID != nil || in.Place != nil, "place", "Say where help has to go.")
		if err := v.Err(); err != nil {
			return err
		}
		row := dbgen.RaiseEmergencyParams{TenantID: society.TenantID, SocietyID: societyID, Kind: in.Kind, UnitID: in.UnitID, Place: in.Place, RaisedBy: p.UserID}
		where := deref2(in.Place)
		if in.UnitID != nil {
			u, err := q.GetUnit(ctx, *in.UnitID)
			if database.IsNoRows(err) || err == nil && u.SocietyID != societyID {
				return apperr.Invalid(apperr.Detail{Field: "unit_id", Message: "Choose a unit of this society."})
			}
			if err != nil {
				return err
			}
			people, err := hosts(ctx, q, u.ID)
			if err != nil {
				return err
			}
			row.HouseholdSince, where = people.since(), u.Code
		}
		mine := dbgen.GetOpenEmergencyOfParams{SocietyID: societyID, RaisedBy: p.UserID}
		before, err := q.GetOpenEmergencyOf(ctx, mine)
		if err != nil && !database.IsNoRows(err) {
			return err
		}
		if err == nil {
			if before.ComingAt == nil && time.Since(before.RaisedAt) < samePress && before.Kind == in.Kind && same(before.UnitID, in.UnitID) && same(before.Place, in.Place) {
				id = before.ID
				return nil
			}
			note := "The same person has raised a new alarm."
			if err := q.CloseEmergency(ctx, dbgen.CloseEmergencyParams{ClosedBy: p.UserID, ClosingNote: note, ID: before.ID}); err != nil {
				return err
			}
			if err := updateEmergency(ctx, q, p, societyID, before.ID, "closed", &note); err != nil {
				return err
			}
		}
		id, err = q.RaiseEmergency(ctx, row)
		if database.IsNoRows(err) {
			// The second press of two at the same moment.
			first, err := q.GetOpenEmergencyOf(ctx, mine)
			id = first.ID
			return err
		}
		if err != nil {
			return err
		}
		if err := updateEmergency(ctx, q, p, societyID, id, "raised", nil); err != nil {
			return err
		}
		if err := s.tellContacts(ctx, q, p, society, id); err != nil {
			return err
		}
		return spreadAlarm(ctx, q, p, society, id, emergencyWords[in.Kind]+": "+where)
	})
	return id, err
}

func same[T comparable](a, b *T) bool {
	return a == b || a != nil && b != nil && *a == *b
}

func deref2(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

var emergencyWords = map[string]string{
	"medical": "Alarm, medical help needed", "fire": "Alarm, fire", "lift": "Alarm, somebody is stuck in a lift",
	"threat": "Alarm, somebody is threatened", "other": "Alarm, help needed",
}

func spreadAlarm(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, society dbgen.PlatformSociety, id uuid.UUID, title string) error {
	a := notification.Announcement{
		SocietyID: society.ID, Topic: notification.Gate, Title: title, Path: "/emergencies/" + id.String(),
		SubjectType: notification.SubjectEmergency, SubjectID: id, Urgent: true, AlwaysEmail: true, Except: p.UserID,
	}
	guards, err := q.ListGuardsOnDuty(ctx, society.ID)
	if err != nil {
		return err
	}
	if err := tell(ctx, q, a, society.TenantID, guards); err != nil {
		return err
	}
	// The office only hears it if there is no supervisor.
	a.Permission, a.OrElse = authorization.EmergencyAnswer, authorization.EmergencyView
	return notification.Announce(ctx, q, society.TenantID, a)
}

func updateEmergency(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, societyID, id uuid.UUID, kind string, note *string) error {
	if err := q.AddEmergencyUpdate(ctx, dbgen.AddEmergencyUpdateParams{TenantID: p.TenantID, SocietyID: societyID, EmergencyID: id, Kind: kind, Note: note, CreatedBy: p.UserID}); err != nil {
		return err
	}
	return record(ctx, q, p, "security.emergency."+kind, "emergency", societyID, id, map[string]any{})
}

// eventContact sends one SMS to an emergency contact.
const eventContact = "security.emergency_contact"

// tellContacts queues an SMS to those contacts of whoever raised the alarm who agreed to one.
func (s *Service) tellContacts(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, society dbgen.PlatformSociety, id uuid.UUID) error {
	if !s.sms {
		return nil
	}
	if on, err := q.GetChannelSettings(ctx, society.ID); database.IsNoRows(err) || err == nil && !on.Sms {
		return nil
	} else if err != nil {
		return err
	}
	contacts, err := q.ListContactsInEmergency(ctx, dbgen.ListContactsInEmergencyParams{SocietyID: society.ID, RaisedBy: p.UserID})
	if err != nil {
		return err
	}
	for _, c := range contacts {
		if !c.TellBySms {
			continue
		}
		m, err := q.AddEmergencyMessage(ctx, dbgen.AddEmergencyMessageParams{TenantID: society.TenantID, SocietyID: society.ID, EmergencyID: id, ContactID: &c.ID, Name: c.Name})
		if err != nil {
			return err
		}
		if err := outbox.Add(ctx, q, outbox.Event{TenantID: &society.TenantID, Type: eventContact, AggregateType: "emergency_message", AggregateID: m, Payload: struct{}{}}); err != nil {
			return err
		}
	}
	return nil
}

// Handlers returns the background jobs of this package. sms is nil without a provider.
func Handlers(sms message.Sender) map[string]outbox.Handler {
	return map[string]outbox.Handler{eventContact: {Run: func(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
		m, err := q.GetEmergencyMessage(ctx, e.AggregateID)
		if err != nil || m.Status != "waiting" {
			return err
		}
		finish := func(status string) error {
			return q.FinishEmergencyMessage(ctx, dbgen.FinishEmergencyMessageParams{Status: status, ID: m.ID})
		}
		// Whoever pressed by mistake does not want their family to hear of it when the queue was slow.
		if sms == nil || !m.SmsOn || !m.Open || m.Phone == nil {
			return finish("failed")
		}
		// What kind of help is needed is for the person to tell.
		err = sms.Send(ctx, message.Message{
			Key: m.ID.String(), To: *m.Phone,
			Text: m.SocietyName + ": " + m.RaisedByName + " has raised an alarm and named you as their emergency contact. Please call them.",
		})
		if errors.Is(err, mail.ErrRefused) {
			return finish("failed")
		}
		if err != nil {
			return err
		}
		return finish("sent")
	}}}
}

type EmergencyUpdate struct {
	ID   uuid.UUID `json:"id"`
	Kind string    `json:"kind"`
	Note *string   `json:"note"`
	By   string    `json:"by"`
	At   time.Time `json:"at"`
}

// EmergencyContact is somebody to call about the person who needs help.
type EmergencyContact struct {
	Name         string  `json:"name"`
	Relationship *string `json:"relationship"`
	Phone        string  `json:"phone"`
	ResidentName string  `json:"resident_name"`
}

type EmergencyMessage struct {
	Name string `json:"name"`
	// Status is waiting, sent or failed.
	Status string `json:"status"`
}

type Emergency struct {
	EmergencyListItem
	ClosingNote *string           `json:"closing_note"`
	Updates     []EmergencyUpdate `json:"updates"`
	Numbers     []EmergencyNumber `json:"numbers"`
	// Contacts are null until the caller has said that they are coming.
	Contacts []EmergencyContact `json:"contacts"`
	Messages []EmergencyMessage `json:"messages"`
	Mine     bool               `json:"mine"`
	// CanAnswer means that the caller may say that they are coming, and end the alarm.
	CanAnswer bool `json:"can_answer"`
	// Coming means that the caller said so.
	Coming bool `json:"coming"`
}

func loadEmergency(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetEmergencyRow, authorization.Resource, error) {
	r, err := q.GetEmergency(ctx, id)
	if database.IsNoRows(err) || err == nil && outside(p, r.TenantID, r.SocietyID) {
		return r, authorization.Resource{}, apperr.NotFound("alarm")
	}
	if err != nil {
		return r, authorization.Resource{}, err
	}
	at, err := onDutyIn(ctx, q, p, authorization.Resource{ID: id, TenantID: r.TenantID, SocietyID: r.SocietyID, Owners: []uuid.UUID{r.RaisedBy}})
	if err != nil {
		return r, at, err
	}
	return r, at, hide(p, p.Require(permission, at), authorization.EmergencyView, at, "alarm")
}

func (s *Service) Emergency(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Emergency, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, at, err := loadEmergency(ctx, q, p, id, authorization.EmergencyView)
		if err != nil {
			return err
		}
		society, err := q.GetSociety(ctx, r.SocietyID)
		if err != nil {
			return err
		}
		set, err := settings(ctx, q, society)
		if err != nil {
			return err
		}
		updates, err := q.ListEmergencyUpdates(ctx, id)
		if err != nil {
			return err
		}
		messages, err := q.ListEmergencyMessages(ctx, id)
		if err != nil {
			return err
		}
		out = Emergency{
			EmergencyListItem: EmergencyListItem{r.ID, r.Kind, r.UnitCode, r.BuildingName, r.Place, r.RaisedByName, r.RaisedAt, r.ComingByName, r.ComingAt, r.ClosedAt},
			ClosingNote:       r.ClosingNote, Numbers: set.Numbers, Mine: r.RaisedBy == p.UserID,
			CanAnswer: r.ClosedAt == nil && p.Holds(authorization.EmergencyAnswer, at),
			Updates: httpx.Convert(updates, func(u dbgen.ListEmergencyUpdatesRow) EmergencyUpdate {
				return EmergencyUpdate{u.ID, u.Kind, u.Note, u.DisplayName, u.CreatedAt}
			}),
			Messages: httpx.Convert(messages, func(m dbgen.ListEmergencyMessagesRow) EmergencyMessage { return EmergencyMessage(m) }),
		}
		out.Coming = slices.ContainsFunc(updates, func(u dbgen.ListEmergencyUpdatesRow) bool { return u.Kind == "coming" && u.CreatedBy == p.UserID })
		if err := notification.Seen(ctx, q, p.UserID, notification.SubjectEmergency, id); err != nil {
			return err
		}
		// Phone numbers of relatives are for whoever helps, and only while there is something to help with. That they
		// are coming is in the audit trail, so it also tells who saw the numbers.
		if !out.CanAnswer || !out.Coming {
			return nil
		}
		contacts, err := q.ListContactsInEmergency(ctx, dbgen.ListContactsInEmergencyParams{SocietyID: r.SocietyID, RaisedBy: r.RaisedBy, UnitID: r.UnitID})
		if err != nil {
			return err
		}
		out.Contacts = httpx.Convert(contacts, func(c dbgen.ListContactsInEmergencyRow) EmergencyContact {
			return EmergencyContact{c.Name, c.Relationship, c.Phone, c.ResidentName}
		})
		return nil
	})
	return out, err
}

// changeEmergency locks an alarm that is still open.
func (s *Service) changeEmergency(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.SecurityEmergency) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, _, err := loadEmergency(ctx, q, p, id, permission); err != nil {
			return err
		}
		e, err := q.LockEmergency(ctx, id)
		if err != nil {
			return err
		}
		if e.ClosedAt != nil {
			return apperr.Conflict("EMERGENCY_CLOSED", "This alarm has ended.")
		}
		return fn(q, e)
	})
}

// ComeToEmergency says that somebody is on the way, so that whoever waits knows it.
func (s *Service) ComeToEmergency(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeEmergency(ctx, p, id, authorization.EmergencyAnswer, func(q *dbgen.Queries, e dbgen.SecurityEmergency) error {
		if err := q.EmergencyComing(ctx, dbgen.EmergencyComingParams{ComingBy: p.UserID, ID: id}); err != nil {
			return err
		}
		if err := updateEmergency(ctx, q, p, e.SocietyID, id, "coming", nil); err != nil {
			return err
		}
		if e.ComingAt != nil {
			return nil
		}
		return tell(ctx, q, notification.Announcement{
			SocietyID: e.SocietyID, Title: p.DisplayName + " is on the way to you", Path: "/emergencies/" + id.String(),
			SubjectType: notification.SubjectEmergency, SubjectID: id, Except: p.UserID,
		}, e.TenantID, []uuid.UUID{e.RaisedBy})
	})
}

type EmergencyNote struct {
	Note string `json:"note"`
}

func (in *EmergencyNote) check() error {
	in.Note = strings.TrimSpace(in.Note)
	var v validate.Validator
	v.Text("note", in.Note, 1000)
	return v.Err()
}

func (s *Service) NoteEmergency(ctx context.Context, p *authorization.Principal, id uuid.UUID, in EmergencyNote) error {
	return s.changeEmergency(ctx, p, id, authorization.EmergencyRaise, func(q *dbgen.Queries, e dbgen.SecurityEmergency) error {
		if err := in.check(); err != nil {
			return err
		}
		return updateEmergency(ctx, q, p, e.SocietyID, id, "note", &in.Note)
	})
}

// MistakenEmergency is for whoever raised it. The alarm stays open until a guard has looked: a person can be made to
// say this.
func (s *Service) MistakenEmergency(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeEmergency(ctx, p, id, authorization.EmergencyRaise, func(q *dbgen.Queries, e dbgen.SecurityEmergency) error {
		if e.RaisedBy != p.UserID {
			return apperr.Conflict("NOT_YOURS", "Only the person who raised the alarm can say this.")
		}
		return updateEmergency(ctx, q, p, e.SocietyID, id, "mistake", nil)
	})
}

func (s *Service) CloseEmergency(ctx context.Context, p *authorization.Principal, id uuid.UUID, in EmergencyNote) error {
	return s.changeEmergency(ctx, p, id, authorization.EmergencyAnswer, func(q *dbgen.Queries, e dbgen.SecurityEmergency) error {
		if err := in.check(); err != nil {
			return err
		}
		if err := q.CloseEmergency(ctx, dbgen.CloseEmergencyParams{ClosedBy: p.UserID, ClosingNote: in.Note, ID: id}); err != nil {
			return err
		}
		return updateEmergency(ctx, q, p, e.SocietyID, id, "closed", &in.Note)
	})
}
