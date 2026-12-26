package security

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

type NewSocietyVisit struct {
	VisitorName string `json:"visitor_name"`
	Purpose     string `json:"purpose"`
	PartySize   int32  `json:"party_size"`
	particulars
}

// EnterForSociety is for those who come to the society itself, such as a water tanker or somebody for the office.
// There is no household to ask, so the guard decides. The list of whom the society does not let in still counts.
func (s *Service) EnterForSociety(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, in NewSocietyVisit, key string) (id uuid.UUID, err error) {
	err = s.atAGate(ctx, p, gateID, authorization.EntryRecord, func(q *dbgen.Queries, g dbgen.SecurityGate) error {
		in.VisitorName = strings.TrimSpace(in.VisitorName)
		var v validate.Validator
		v.Text("visitor_name", in.VisitorName, 120)
		v.OneOf("purpose", in.Purpose, "water", "waste", "school_bus", "office", "delivery", "service", "other")
		party(&v, &in.PartySize)
		in.check(&v)
		if err := v.Err(); err != nil {
			return err
		}
		id, err = idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: "security.visit.society", TenantID: &p.TenantID, ActorID: p.UserID, Input: []any{gateID, in}},
			func() (uuid.UUID, error) {
				sealed, hash := s.contact(g.SocietyID, in.Phone)
				if blocked, err := q.IsBlocked(ctx, dbgen.IsBlockedParams{SocietyID: g.SocietyID, PhoneHash: hash, Registration: in.Registration}); err != nil {
					return uuid.Nil, err
				} else if blocked {
					return uuid.Nil, &refusal{"blocked", errBlocked()}
				}
				now := time.Now()
				id, err := q.CreateVisit(ctx, dbgen.CreateVisitParams{
					TenantID: g.TenantID, SocietyID: g.SocietyID, Kind: forSociety, VisitorName: in.VisitorName, Purpose: in.Purpose, PartySize: in.PartySize,
					Registration: in.Registration, PhoneSealed: sealed, PhoneHash: hash, Status: inside, EnteredAt: &now, EntryGateID: &g.ID, CreatedBy: &p.UserID,
				})
				if err != nil {
					return id, err
				}
				return id, happened(ctx, q, by(p), g, id, entered, nil, nil)
			})
		return err
	})
	return id, err
}

// StayOvernight is for the household: this visitor stays, so nobody has to ask.
func (s *Service) StayOvernight(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, _, err := loadVisit(ctx, q, p, id, authorization.PassApprove)
		if err != nil {
			return err
		}
		n, err := q.StayOvernight(ctx, id)
		if err != nil {
			return err
		}
		if n == 0 {
			return errClosed
		}
		return record(ctx, q, p, "visitor.visit.overnight", "visit", r.SocietyID, id, map[string]any{})
	})
}

// TowerVisitor is whom the desk of a building has in front of it.
type TowerVisitor struct {
	VisitID     uuid.UUID `json:"visit_id"`
	VisitorName string    `json:"visitor_name"`
	Units       string    `json:"units"`
	PartySize   int32     `json:"party_size"`
	EnteredAt   time.Time `json:"entered_at"`
	// Here is false for someone who said at the gate that they go to another building.
	Here bool `json:"here"`
}

// CheckAtTower is the second check, at the desk of a building. It records that the visitor came by, and changes
// nothing about their being inside.
func (s *Service) CheckAtTower(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, in Departure) (out TowerVisitor, err error) {
	err = s.atTheGate(ctx, p, gateID, authorization.EntryRecord, func(q *dbgen.Queries, g dbgen.SecurityGate) error {
		if g.BuildingID == nil {
			return apperr.Conflict("NOT_A_DESK", "This is a gate, not the desk of a building.")
		}
		var check validate.Validator
		check.Check(in.given() != (in.VisitID != nil), "code", "Scan or enter a code, or choose a visitor.")
		if err := check.Err(); err != nil {
			return err
		}
		notIn := apperr.Conflict("NOT_INSIDE", "This person did not come in at a gate, or has left. Send them to the gate.")
		if in.VisitID == nil {
			a, err := s.recognise(ctx, q, p, g, in.Shown)
			if err != nil {
				return err
			}
			if a.visit == nil {
				return notIn
			}
			in.VisitID = &a.visit.ID
		}
		v, err := lockVisit(ctx, q, g, *in.VisitID)
		if err != nil {
			return err
		}
		if v.Status != inside {
			return notIn
		}
		out = TowerVisitor{VisitID: v.ID, VisitorName: v.VisitorName, PartySize: v.PartySize, EnteredAt: *v.EnteredAt}
		var there []uuid.UUID
		switch {
		case v.UnitID != nil:
			there = []uuid.UUID{*v.UnitID}
		case v.HelperID != nil:
			units, err := q.ListEngagements(ctx, []uuid.UUID{*v.HelperID})
			if err != nil {
				return err
			}
			for _, e := range units {
				there = append(there, e.UnitID)
			}
		}
		names := make([]string, len(there))
		for i, id := range there {
			u, err := q.GetUnit(ctx, id)
			if err != nil {
				return err
			}
			names[i], out.Here = u.Code, out.Here || u.BuildingID == *g.BuildingID
		}
		out.Units = strings.Join(names, ", ")
		return happened(ctx, q, by(p), g, v.ID, checked, nil, nil)
	})
	if err != nil {
		return TowerVisitor{}, err
	}
	return out, nil
}

type ParkingSpot struct {
	ID    uuid.UUID `json:"id"`
	Label string    `json:"label"`
	// Visitor is null while the place is free.
	Visitor *ParkedVisitor `json:"visitor"`
}

type ParkedVisitor struct {
	VisitID      uuid.UUID `json:"visit_id"`
	Name         string    `json:"name"`
	Registration *string   `json:"registration"`
	Since        time.Time `json:"since"`
}

// VisitorParking shows a guard which places for visitors are free.
func (s *Service) VisitorParking(ctx context.Context, p *authorization.Principal, gateID uuid.UUID) (out []ParkingSpot, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		g, _, err := onDuty(ctx, q, p, gateID, authorization.ParkingView)
		if err != nil {
			return err
		}
		rows, err := q.ListVisitorParking(ctx, g.SocietyID)
		out = httpx.Convert(rows, func(r dbgen.ListVisitorParkingRow) ParkingSpot {
			one := ParkingSpot{ID: r.ID, Label: r.Label}
			if r.VisitID != nil {
				one.Visitor = &ParkedVisitor{*r.VisitID, *r.VisitorName, r.Registration, *r.EnteredAt}
			}
			return one
		})
		return err
	})
	return out, err
}

type Parking struct {
	VisitID uuid.UUID `json:"visit_id"`
	// ParkingPlaceID is null to free the place before the visitor leaves.
	ParkingPlaceID *uuid.UUID `json:"parking_place_id"`
}

func (s *Service) Park(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, in Parking) error {
	return s.atAGate(ctx, p, gateID, authorization.EntryRecord, func(q *dbgen.Queries, g dbgen.SecurityGate) error {
		v, err := lockVisit(ctx, q, g, in.VisitID)
		if err != nil {
			return err
		}
		if in.ParkingPlaceID != nil {
			place, err := q.GetParkingPlace(ctx, *in.ParkingPlaceID)
			if err != nil && !database.IsNoRows(err) {
				return err
			}
			if err != nil || place.SocietyID != g.SocietyID || !place.ForVisitors || place.Status != "active" {
				return apperr.Invalid(apperr.Detail{Field: "parking_place_id", Message: "Choose a place for visitors."})
			}
		}
		n, err := q.SetVisitParking(ctx, dbgen.SetVisitParkingParams{ParkingPlaceID: in.ParkingPlaceID, ID: v.ID})
		if database.Violated(err) == "visits_one_per_place" {
			return apperr.Conflict("PLACE_TAKEN", "Somebody else stands there. Choose another place.")
		}
		if err != nil {
			return err
		}
		if n == 0 {
			return apperr.Conflict("NOT_INSIDE", "This visitor is not inside.")
		}
		return record(ctx, q, p, "visitor.visit.park", "visit", g.SocietyID, v.ID, map[string]any{"parking_place_id": in.ParkingPlaceID})
	})
}

type VehicleCheck struct {
	Registration string `json:"registration"`
}

// VehicleFound is what a guard may know about a vehicle: whom to ask to move it. Both parts are null for a vehicle
// that nobody registered.
type VehicleFound struct {
	Registration string `json:"registration"`
	// Blocked means that the society does not let it in.
	Blocked bool             `json:"blocked"`
	Unit    *VehicleOfUnit   `json:"unit"`
	Visitor *VehicleOfVisits `json:"visitor"`
}

type VehicleOfUnit struct {
	Kind         string  `json:"kind"`
	Description  *string `json:"description"`
	UnitCode     string  `json:"unit_code"`
	BuildingName string  `json:"building_name"`
	HostNames    string  `json:"host_names"`
	// Parking are the places of the unit.
	Parking string `json:"parking"`
}

type VehicleOfVisits struct {
	VisitID   uuid.UUID `json:"visit_id"`
	Name      string    `json:"name"`
	UnitCode  *string   `json:"unit_code"`
	EnteredAt time.Time `json:"entered_at"`
	Parking   *string   `json:"parking"`
}

// CheckVehicle needs the whole plate: there is no way to look through the vehicles of the society. Every look is
// recorded.
func (s *Service) CheckVehicle(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, in VehicleCheck) (out VehicleFound, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		g, _, err := onDuty(ctx, q, p, gateID, authorization.EntryRecord)
		if err != nil {
			return err
		}
		spelt := plate(&in.Registration)
		var v validate.Validator
		v.Check(spelt != nil && len(*spelt) <= 20, "registration", "Enter the number of the vehicle.")
		if err := v.Err(); err != nil {
			return err
		}
		out.Registration = *spelt
		if out.Blocked, err = q.IsBlocked(ctx, dbgen.IsBlockedParams{SocietyID: g.SocietyID, Registration: spelt}); err != nil {
			return err
		}
		ours, err := q.FindPlateOfUnit(ctx, dbgen.FindPlateOfUnitParams{SocietyID: g.SocietyID, Registration: *spelt})
		if err == nil {
			out.Unit = &VehicleOfUnit{ours.Kind, ours.Description, ours.UnitCode, ours.BuildingName, ours.HostNames, ours.Parking}
		} else if !database.IsNoRows(err) {
			return err
		}
		theirs, err := q.FindPlateInside(ctx, dbgen.FindPlateInsideParams{SocietyID: g.SocietyID, Registration: *spelt})
		if err == nil {
			out.Visitor = &VehicleOfVisits{theirs.ID, theirs.VisitorName, theirs.UnitCode, theirs.EnteredAt, theirs.ParkingLabel}
		} else if !database.IsNoRows(err) {
			return err
		}
		return record(ctx, q, p, "visitor.vehicle.check", "gate", g.SocietyID, g.ID, map[string]any{"registration": *spelt, "found": out.Unit != nil || out.Visitor != nil})
	})
	return out, err
}

// Watch looks for visitors who stay too long and for patrols that nobody walked. The worker runs it every minute,
// across all customers.
func Watch(ctx context.Context, q *dbgen.Queries) error {
	visits, err := q.MarkLongStays(ctx, usualLongStay)
	if err != nil {
		return err
	}
	for _, v := range visits {
		a := notification.Announcement{SocietyID: v.SocietyID, SubjectType: "visit", SubjectID: v.ID}
		var people []uuid.UUID
		if v.UnitID != nil {
			there, err := hosts(ctx, q, *v.UnitID)
			if err != nil {
				return err
			}
			if there.since() == v.HouseholdSince {
				people = there.logins()
			}
			a.Title, a.Path = "Your visitor is still recorded as inside. Are they staying the night?", "/visits/"+v.ID.String()
		}
		// The guards see it on their screen as well. Those who came to the society itself concern only them.
		if len(people) == 0 {
			if people, err = q.ListGuardsOnDuty(ctx, v.SocietyID); err != nil {
				return err
			}
			a.Title, a.Path = "A visitor has been inside for a long time", "/gate"
		}
		if err := tell(ctx, q, a, v.TenantID, people); err != nil {
			return err
		}
	}
	return tellMissedRounds(ctx, q)
}
