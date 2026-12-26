package integration

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/hr"
	"github.com/pradiptac/socman/backend/internal/integration/adapter"
	"github.com/pradiptac/socman/backend/internal/integration/deviceauth"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/security"
)

// tooLate is how old a reading at a gate may be. Whoever showed a card earlier has long talked to the guard.
const tooLate = 30 * time.Second

// take records an event once and does what follows from it, in one transaction. An event that is known gets
// the answer that it got before. off is how far the clock of the device is behind ours.
func (s *Service) take(ctx context.Context, d deviceauth.Device, e DeviceEvent, off time.Duration) (answer string, err error) {
	err = s.db.TenantTx(ctx, d.TenantID, func(q *dbgen.Queries) error {
		row, err := lock(ctx, q, d)
		if err != nil {
			return err
		}
		known, err := q.GetStoredDeviceEvent(ctx, dbgen.GetStoredDeviceEventParams{DeviceID: d.ID, EventID: e.ID})
		if err == nil {
			answer = answerTo(known.Outcome)
			return nil
		}
		if !database.IsNoRows(err) {
			return err
		}
		at := e.At.Add(off)
		if now := time.Now(); at.After(now) {
			at = now
		}
		out := dbgen.AddDeviceEventParams{TenantID: d.TenantID, SocietyID: d.SocietyID, DeviceID: d.ID, EventID: e.ID, HappenedAt: at}
		if err := s.judge(ctx, q, row, e, at, &out); err != nil {
			return err
		}
		id, err := q.AddDeviceEvent(ctx, out)
		if err != nil {
			return err
		}
		answer = answerTo(out.Outcome)
		if row.OpensID == nil || answer != welcome && answer != goodbye {
			return nil
		}
		_, err = q.AddDeviceCommand(ctx, dbgen.AddDeviceCommandParams{
			TenantID: d.TenantID, SocietyID: d.SocietyID, DeviceID: *row.OpensID, Action: "open", EventID: &id, ExpiresAt: time.Now().Add(commandLife),
		})
		return err
	})
	return answer, err
}

func answerTo(outcome string) string {
	switch outcome {
	case security.LetIn, security.LetThrough:
		return welcome
	case security.LetOut:
		return goodbye
	case security.AskGuard:
		return seeGuard
	case "refused":
		return refused
	}
	return recorded
}

// judge lets the adapter read an event, and asks the package that it is about what to make of it.
func (s *Service) judge(ctx context.Context, q *dbgen.Queries, d dbgen.IntegrationsDevice, e DeviceEvent, at time.Time, out *dbgen.AddDeviceEventParams) error {
	maker, ok := s.makes[d.Make]
	if !ok {
		return fmt.Errorf("no adapter for devices of the make %q", d.Make)
	}
	reading, err := maker.Read(d.Kind, e.Data)
	if err != nil || !maker.Capabilities(d.Kind).CanRead(reading.Kind) || strings.ContainsFunc(reading.Value+reading.Note, unicode.IsControl) {
		// Recorded, because sending it again would not help.
		out.Kind, out.Outcome = "unreadable", "refused"
		return nil
	}
	out.Kind = reading.Kind
	if reading.Kind == adapter.Measured {
		out.Outcome, out.Note = security.Recorded, ptr(reading.Note)
		if reading.Alarm {
			out.Reason = ptr("alarm")
		}
		return nil
	}
	if reading.Kind == adapter.ClockIn {
		clocked, err := hr.ClockIn(ctx, q, hr.Machine{ID: d.ID, TenantID: d.TenantID, SocietyID: d.SocietyID}, reading.StaffNumber, reading.Direction, at)
		if err != nil {
			return err
		}
		out.EmployeeID, out.Reason, out.Outcome = clocked.EmployeeID, ptr(clocked.Reason), security.Recorded
		switch clocked.Reason {
		case "":
		case "twice":
			out.Outcome = security.Ignored
		case "unknown":
			// So that somebody can correct the number in the machine.
			out.Outcome, out.Note = "refused", ptr(strconv.Itoa(int(reading.StaffNumber)))
		default:
			out.Outcome = "refused"
		}
		return nil
	}

	if time.Since(at) > tooLate {
		out.Outcome, out.Reason = security.AskGuard, ptr("too_late")
		return nil
	}
	reader := security.Reader{ID: d.ID, TenantID: d.TenantID, SocietyID: d.SocietyID, GateID: deref(d.GateID), Direction: deref(d.Direction)}
	read := map[string]func(context.Context, *dbgen.Queries, security.Reader, string) (security.Seen, error){
		adapter.Code: s.gates.ReadCode, adapter.Card: s.gates.ReadCard, adapter.Plate: s.gates.ReadPlate,
	}[reading.Kind]
	seen, err := read(ctx, q, reader, reading.Value)
	if err != nil {
		return err
	}
	out.Outcome, out.Reason = seen.Outcome, ptr(seen.Reason)
	out.VisitID, out.CardID, out.VehicleID, out.PassID = seen.VisitID, seen.CardID, seen.VehicleID, seen.PassID
	return nil
}

// Event is what a device noticed and what came of it.
type Event struct {
	ID      uuid.UUID `json:"id"`
	Kind    string    `json:"kind"`
	Outcome string    `json:"outcome"`
	Reason  *string   `json:"reason"`
	// About names the person, or the vehicle by its registration.
	About *string `json:"about"`
	Unit  *string `json:"unit"`
	Note  *string `json:"note"`
	// HappenedAt is when the device noticed it, and ReceivedAt when it could tell us.
	HappenedAt time.Time `json:"happened_at"`
	ReceivedAt time.Time `json:"received_at"`
}

func first(texts ...*string) *string {
	i := slices.IndexFunc(texts, func(t *string) bool { return t != nil })
	if i < 0 {
		return nil
	}
	return texts[i]
}

func (s *Service) Events(ctx context.Context, p *authorization.Principal, id uuid.UUID, c httpx.Cursor) (page httpx.PageOf[Event], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := load(ctx, q, p, id, authorization.ConnectedView); err != nil {
			return err
		}
		rows, err := q.ListDeviceEvents(ctx, dbgen.ListDeviceEventsParams{DeviceID: id, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c, func(r dbgen.ListDeviceEventsRow) (time.Time, uuid.UUID) { return r.ReceivedAt, r.ID },
			func(r dbgen.ListDeviceEventsRow) Event {
				return Event{
					r.ID, r.Kind, r.Outcome, r.Reason, first(r.VisitorName, r.CardHolder, r.Registration, expected(r.ExpectedName, r.ExpectedRegistration), r.EmployeeName),
					first(r.VisitUnit, r.CardUnit, r.VehicleUnit, r.ExpectedUnit), r.Note, r.HappenedAt, r.ReceivedAt,
				}
			})
		return err
	})
	return page, err
}

func expected(name, registration *string) *string {
	if name == nil || registration == nil {
		return name
	}
	both := *name + ", " + *registration
	return &both
}

// AtGate is what a guard on shift sees of the devices around them.
type AtGate struct {
	Barriers []Barrier `json:"barriers"`
	// Seen is what the readers and cameras noticed in the last minutes.
	Seen []GateSight `json:"seen"`
}

type Barrier struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Status string    `json:"status"`
	Fault  *string   `json:"fault"`
	// Last is the last time that somebody or a reader wanted it open.
	Last *Opening `json:"last"`
}

type Opening struct {
	ID      uuid.UUID `json:"id"`
	AskedAt time.Time `json:"asked_at"`
	// Status is "waiting", "done", "failed", or "no_answer" when the time is over.
	Status string  `json:"status"`
	Reason *string `json:"reason"`
}

type GateSight struct {
	ID         uuid.UUID `json:"id"`
	DeviceName string    `json:"device_name"`
	Kind       string    `json:"kind"`
	Outcome    string    `json:"outcome"`
	Reason     *string   `json:"reason"`
	About      *string   `json:"about"`
	Unit       *string   `json:"unit"`
	At         time.Time `json:"at"`
}

// justNow is how far back the guard sees what readers noticed. It is about whoever stands there.
const justNow = 10 * time.Minute

func (s *Service) AtGate(ctx context.Context, p *authorization.Principal, gateID uuid.UUID) (out AtGate, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := security.OnDuty(ctx, q, p, gateID, authorization.GateEventView); err != nil {
			return err
		}
		barriers, err := q.ListBarriers(ctx, gateID)
		if err != nil {
			return err
		}
		out.Barriers = httpx.Convert(barriers, func(r dbgen.ListBarriersRow) Barrier {
			d := r.IntegrationsDevice
			b := Barrier{d.ID, d.Name, status(d), d.Fault, nil}
			if r.CommandID != nil {
				b.Last = &Opening{*r.CommandID, *r.AskedAt, came(r.Outcome, *r.ExpiresAt), r.Reason}
			}
			return b
		})
		rows, err := q.ListRecentGateEvents(ctx, dbgen.ListRecentGateEventsParams{GateID: gateID, Since: time.Now().Add(-justNow)})
		out.Seen = httpx.Convert(rows, func(r dbgen.ListRecentGateEventsRow) GateSight {
			return GateSight{
				r.ID, r.DeviceName, r.Kind, r.Outcome, r.Reason, first(r.VisitorName, r.CardHolder, r.Registration, expected(r.ExpectedName, r.ExpectedRegistration)),
				first(r.VisitUnit, r.CardUnit, r.VehicleUnit, r.ExpectedUnit), r.ReceivedAt,
			}
		})
		return err
	})
	return out, err
}

func came(outcome *string, expires time.Time) string {
	switch {
	case outcome != nil:
		return *outcome
	case time.Now().Before(expires):
		return "waiting"
	}
	return "no_answer"
}
