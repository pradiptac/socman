package security

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
)

// Reader is a device at a gate that recognises people by itself. This package knows nothing about makes or
// how such a device is connected.
type Reader struct {
	ID, TenantID, SocietyID, GateID uuid.UUID
	// Direction is "in", "out" or "both".
	Direction string
}

// What came of something that was shown to a reader. Everything but the first three leaves the barrier shut.
const (
	LetIn      = "let_in"
	LetOut     = "let_out"
	LetThrough = "let_through"
	// AskGuard means that a person has to decide. A reader never sends anybody away.
	AskGuard = "ask_guard"
	Recorded = "recorded"
	Ignored  = "ignored"
)

// twice is how soon the same code or card is taken for the same movement of the hand.
const twice = 20 * time.Second

// Seen is what a reader made of someone, for the log of devices.
type Seen struct {
	Outcome string
	// Reason says why the guard has to look: a word, as in refusal.
	Reason                             string
	VisitID, CardID, VehicleID, PassID *uuid.UUID
}

// Opens reports whether the barrier may open.
func (s Seen) Opens() bool {
	return s.Outcome == LetIn || s.Outcome == LetOut || s.Outcome == LetThrough
}

func ask(reason string) Seen { return Seen{Outcome: AskGuard, Reason: reason} }

// ReadCode is for someone who shows a QR code to a reader. The rules are those by which a guard lets them in
// or out, and what is recorded is the same.
func (s *Service) ReadCode(ctx context.Context, q *dbgen.Queries, r Reader, token string) (Seen, error) {
	g, shut, err := gateOf(ctx, q, r)
	if err != nil || shut {
		return ask("gate_closed"), err
	}
	who := author{reader: &r.ID}
	refuse := func(word string) (Seen, error) {
		_, err := q.AddGateEvent(ctx, dbgen.AddGateEventParams{TenantID: g.TenantID, SocietyID: g.SocietyID, GateID: &g.ID, Kind: refused, ReaderID: &r.ID, Reason: &word})
		return ask(word), err
	}
	today, err := q.SocietyToday(ctx, r.SocietyID)
	if err != nil {
		return Seen{}, err
	}
	found, err := q.FindCredential(ctx, dbgen.FindCredentialParams{SocietyID: r.SocietyID, TokenHash: secure.HashToken(strings.TrimSpace(token)), Today: today})
	if database.IsNoRows(err) {
		return refuse("unknown")
	}
	if err != nil {
		return Seen{}, err
	}
	c := found.SecurityCredential
	a, err := describe(ctx, q, c)
	if err != nil {
		return Seen{}, err
	}
	if found.Old && a.visit == nil {
		return refuse("old")
	}
	if again, err := q.JustLetThrough(ctx, dbgen.JustLetThroughParams{DeviceID: r.ID, Since: time.Now().Add(-twice), PassID: c.PassID, HelperID: c.HelperID}); err != nil || again {
		return Seen{Outcome: Ignored, Reason: "twice"}, err
	}
	// Somebody has to look who of the names it is.
	if a.group() {
		return ask("group"), nil
	}
	if g.BuildingID != nil {
		if a.visit == nil {
			return ask("not_inside"), nil
		}
		return Seen{Outcome: LetThrough, VisitID: &a.visit.ID}, happened(ctx, q, who, g, a.visit.ID, checked, nil, nil)
	}
	if r.Direction == "out" || r.Direction == "both" && a.visit != nil {
		if a.visit == nil {
			return ask("not_inside"), nil
		}
		if _, err := q.LeaveVisit(ctx, dbgen.LeaveVisitParams{LeftAt: time.Now(), GateID: g.ID, ID: a.visit.ID}); err != nil {
			return Seen{}, err
		}
		return Seen{Outcome: LetOut, VisitID: &a.visit.ID}, happened(ctx, q, who, g, a.visit.ID, left, nil, nil)
	}
	society, err := q.GetSociety(ctx, g.SocietyID)
	if err != nil {
		return Seen{}, err
	}
	row := a.visitRow(g, who, time.Now())
	var no *refusal
	if err := a.refuse(ctx, q, society, row.Registration); errors.As(err, &no) {
		return refuse(no.word)
	} else if err != nil {
		return Seen{}, err
	}
	id, err := a.comeIn(ctx, q, who, g, row)
	return Seen{Outcome: LetIn, VisitID: &id}, err
}

// ReadCard is for a card of a resident. Residents come and go without a visit. That the card was used stays
// in the log of the device, for as long as visits do.
func (s *Service) ReadCard(ctx context.Context, q *dbgen.Queries, r Reader, number string) (Seen, error) {
	if _, shut, err := gateOf(ctx, q, r); err != nil || shut {
		return ask("gate_closed"), err
	}
	c, err := q.FindCard(ctx, dbgen.FindCardParams{SocietyID: r.SocietyID, NumberHash: s.cardHash(r.SocietyID, number)})
	if database.IsNoRows(err) {
		return ask("unknown"), nil
	}
	if err != nil {
		return Seen{}, err
	}
	seen := Seen{Outcome: AskGuard, CardID: &c.ID}
	if c.BlockedAt != nil {
		seen.Reason = "blocked"
		return seen, nil
	}
	valid, err := q.CardIsValid(ctx, c.ID)
	if err != nil {
		return seen, err
	}
	if !valid {
		seen.Reason = "left"
		return seen, nil
	}
	again, err := q.JustLetThrough(ctx, dbgen.JustLetThroughParams{DeviceID: r.ID, Since: time.Now().Add(-twice), CardID: &c.ID})
	if err != nil {
		return seen, err
	}
	switch {
	case again:
		seen.Outcome, seen.Reason = Ignored, "twice"
	case r.Direction == "in":
		seen.Outcome = LetIn
	case r.Direction == "out":
		seen.Outcome = LetOut
	default:
		seen.Outcome = LetThrough
	}
	return seen, nil
}

// ReadPlate tells the guard about a vehicle of a resident or of an expected visitor. It opens nothing: a
// plate is easy to copy. Nothing at all is kept of any other vehicle.
func (s *Service) ReadPlate(ctx context.Context, q *dbgen.Queries, r Reader, registration string) (Seen, error) {
	nobody := Seen{Outcome: Ignored, Reason: "unknown"}
	spelt := plate(&registration)
	if spelt == nil {
		return nobody, nil
	}
	id, err := q.FindVehicleByPlate(ctx, dbgen.FindVehicleByPlateParams{SocietyID: r.SocietyID, Registration: *spelt})
	if err == nil {
		return Seen{Outcome: Recorded, VehicleID: &id}, nil
	}
	if !database.IsNoRows(err) {
		return nobody, err
	}
	society, err := q.GetSociety(ctx, r.SocietyID)
	if err != nil {
		return nobody, err
	}
	now, loc, err := clock(society)
	if err != nil {
		return nobody, err
	}
	// Hours can reach into the day after the last one.
	today := now.In(loc)
	day := func(t time.Time) pgtype.Date {
		return pgtype.Date{Time: time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), Valid: true}
	}
	passes, err := q.ListPassesByPlate(ctx, dbgen.ListPassesByPlateParams{SocietyID: r.SocietyID, Registration: *spelt, FirstDay: day(today.AddDate(0, 0, -1)), LastDay: day(today)})
	if err != nil {
		return nobody, err
	}
	for _, ps := range passes {
		if (schedule{ps.FirstDay, ps.LastDay, ps.Weekdays, ps.FromMinute, ps.UntilMinute}).openAt(now, loc) {
			return Seen{Outcome: Recorded, PassID: &ps.ID}, nil
		}
	}
	return nobody, nil
}

func gateOf(ctx context.Context, q *dbgen.Queries, r Reader) (g dbgen.SecurityGate, shut bool, err error) {
	g, err = q.GetGate(ctx, r.GateID)
	return g, err == nil && g.Status != "active", err
}
