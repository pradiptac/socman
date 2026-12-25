package property

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

var relationships = []string{"primary", "spouse", "child", "parent", "relative", "flatmate", "employee", "other"}

type Occupancy struct {
	ID            uuid.UUID   `json:"id"`
	OccupancyType string      `json:"occupancy_type"`
	ValidFrom     pgtype.Date `json:"valid_from"`
	ValidUntil    pgtype.Date `json:"valid_until"`
	// Members is null for an owner who does not live here.
	Members []HouseholdMember `json:"members"`
}

type HouseholdMember struct {
	ID uuid.UUID `json:"id"`
	Person
	HasLogin     bool        `json:"has_login"`
	Relationship string      `json:"relationship"`
	ValidFrom    pgtype.Date `json:"valid_from"`
	ValidUntil   pgtype.Date `json:"valid_until"`
	userID       *uuid.UUID
}

// Occupancies is the whole history of a unit, for those who may read it.
func (s *Service) Occupancies(ctx context.Context, p *authorization.Principal, unitID uuid.UUID) (list []Occupancy, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		_, at, err := loadUnit(ctx, q, p, unitID, authorization.UnitView)
		if err != nil {
			return err
		}
		if !seesHistory(p, at) {
			return apperr.Forbidden(authorization.UnitView)
		}
		list, err = listOccupancies(ctx, q, p, at)
		return err
	})
	return list, err
}

func listOccupancies(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, at authorization.Resource) ([]Occupancy, error) {
	rows, err := q.ListOccupancies(ctx, at.UnitID)
	if err != nil {
		return nil, err
	}
	people, err := q.ListUnitHousehold(ctx, at.UnitID)
	if err != nil {
		return nil, err
	}
	contacts := p.Holds(authorization.ResidentView, at)
	return httpx.Convert(rows, func(r dbgen.PropertyOccupancy) Occupancy {
		oc := Occupancy{ID: r.ID, OccupancyType: r.OccupancyType, ValidFrom: r.ValidFrom, ValidUntil: r.ValidUntil, Members: []HouseholdMember{}}
		for _, h := range people {
			if h.OccupancyID != r.ID {
				continue
			}
			m := HouseholdMember{
				ID: h.ID, Person: Person{ResidentID: h.ResidentID, DisplayName: h.DisplayName}, HasLogin: h.UserID != nil,
				Relationship: h.Relationship, ValidFrom: h.ValidFrom, ValidUntil: h.ValidUntil, userID: h.UserID,
			}
			if contacts {
				m.Email, m.Phone = h.Email, h.Phone
			}
			oc.Members = append(oc.Members, m)
		}
		return oc
	}), nil
}

type NewMember struct {
	ResidentID   uuid.UUID `json:"resident_id"`
	Relationship string    `json:"relationship"`
}

func (in NewMember) check(v *validate.Validator, prefix string) {
	v.Check(in.ResidentID != uuid.Nil, prefix+"resident_id", "Choose a person.")
	v.OneOf(prefix+"relationship", in.Relationship, relationships...)
}

type NewOccupancy struct {
	OccupancyType string      `json:"occupancy_type"`
	ValidFrom     pgtype.Date `json:"valid_from"`
	ValidUntil    pgtype.Date `json:"valid_until"`
	Members       []NewMember `json:"members"`
}

// MoveIn records who uses a unit from a day on.
func (s *Service) MoveIn(ctx context.Context, p *authorization.Principal, unitID uuid.UUID, in NewOccupancy) (id uuid.UUID, err error) {
	err = s.changeUnit(ctx, p, unitID, func(q *dbgen.Queries, u dbgen.GetUnitRow) error {
		var v validate.Validator
		v.OneOf("occupancy_type", in.OccupancyType, "owner_occupied", "rented", "commercial")
		v.Period("valid_from", in.ValidFrom, "valid_until", in.ValidUntil)
		v.Check(len(in.Members) <= 30, "members", "Add at most 30 people at once.")
		primaries, seen := 0, map[uuid.UUID]bool{}
		for _, m := range in.Members {
			m.check(&v, "members.")
			v.Check(!seen[m.ResidentID], "members", "The same person is in the list twice.")
			seen[m.ResidentID] = true
			if m.Relationship == "primary" {
				primaries++
			}
		}
		v.Check(primaries == 1, "members", "Choose exactly one main contact.")
		v.Check(u.Status == "active", "occupancy_type", "This unit is retired. Make it active first.")
		if err := v.Err(); err != nil {
			return err
		}
		oc, err := q.CreateOccupancy(ctx, dbgen.CreateOccupancyParams{
			TenantID: u.TenantID, SocietyID: u.SocietyID, UnitID: unitID, OccupancyType: in.OccupancyType,
			ValidFrom: in.ValidFrom, ValidUntil: in.ValidUntil, CreatedBy: p.UserID,
		})
		if err != nil {
			return explain(err)
		}
		id = oc.ID
		for _, m := range in.Members {
			if _, err := addMember(ctx, q, p, oc, m, in.ValidFrom, in.ValidUntil); err != nil {
				return err
			}
		}
		return recordAt(ctx, q, p, "property.occupancy.create", "occupancy", id, u.SocietyID, u.Code,
			map[string]any{"type": in.OccupancyType, "from": day(in.ValidFrom), "until": day(in.ValidUntil), "people": len(in.Members)})
	})
	return id, err
}

func addMember(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, oc dbgen.PropertyOccupancy, m NewMember, from, until pgtype.Date) (uuid.UUID, error) {
	id, err := q.CreateHouseholdMember(ctx, dbgen.CreateHouseholdMemberParams{
		TenantID: oc.TenantID, SocietyID: oc.SocietyID, OccupancyID: oc.ID, ResidentID: m.ResidentID,
		Relationship: m.Relationship, ValidFrom: from, ValidUntil: until, CreatedBy: p.UserID,
	})
	return id, explain(err)
}

// MoveOut ends an occupancy for everyone in it. Their access to the app ends with that day.
func (s *Service) MoveOut(ctx context.Context, p *authorization.Principal, id uuid.UUID, in End) error {
	return s.changeOccupancy(ctx, p, id, func(q *dbgen.Queries, oc dbgen.GetOccupancyRow, today pgtype.Date) error {
		if err := checkEnd(oc.ValidFrom, oc.ValidUntil, in.ValidUntil, today); err != nil {
			return err
		}
		if _, err := q.EndOccupancy(ctx, dbgen.EndOccupancyParams{ValidUntil: in.ValidUntil, ID: id, Today: today}); err != nil {
			return err
		}
		people, err := q.EndOccupancyMembers(ctx, dbgen.EndOccupancyMembersParams{ValidUntil: in.ValidUntil, OccupancyID: id})
		if err != nil {
			return err
		}
		return recordAt(ctx, q, p, "property.occupancy.end", "occupancy", id, oc.SocietyID, oc.UnitCode,
			map[string]any{"until": day(in.ValidUntil), "people": people})
	})
}

type JoiningMember struct {
	NewMember
	ValidFrom  pgtype.Date `json:"valid_from"`
	ValidUntil pgtype.Date `json:"valid_until"`
}

func (s *Service) AddHouseholdMember(ctx context.Context, p *authorization.Principal, occupancyID uuid.UUID, in JoiningMember) (id uuid.UUID, err error) {
	err = s.changeOccupancy(ctx, p, occupancyID, func(q *dbgen.Queries, oc dbgen.GetOccupancyRow, today pgtype.Date) error {
		if oc.ValidUntil.Valid && !oc.ValidUntil.Time.After(today.Time) {
			return apperr.Conflict("ALREADY_ENDED", "This household has moved out.")
		}
		if !in.ValidUntil.Valid {
			in.ValidUntil = oc.ValidUntil
		}
		var v validate.Validator
		in.check(&v, "")
		v.Period("valid_from", in.ValidFrom, "valid_until", in.ValidUntil)
		v.Check(!in.ValidFrom.Valid || !in.ValidFrom.Time.Before(oc.ValidFrom.Time), "valid_from", "The household moved in on "+day(oc.ValidFrom)+". Choose that day or a later one.")
		v.Check(!oc.ValidUntil.Valid || !in.ValidUntil.Valid || !in.ValidUntil.Time.After(oc.ValidUntil.Time), "valid_until", "The household moves out on "+day(oc.ValidUntil)+". Choose that day or an earlier one.")
		if err := v.Err(); err != nil {
			return err
		}
		id, err = addMember(ctx, q, p, dbgen.PropertyOccupancy{ID: oc.ID, TenantID: oc.TenantID, SocietyID: oc.SocietyID}, in.NewMember, in.ValidFrom, in.ValidUntil)
		if err != nil {
			return err
		}
		return recordAt(ctx, q, p, "property.household.join", "household_member", id, oc.SocietyID, oc.UnitCode,
			map[string]any{"resident_id": in.ResidentID, "from": day(in.ValidFrom), "until": day(in.ValidUntil)})
	})
	return id, err
}

func (s *Service) EndHouseholdMember(ctx context.Context, p *authorization.Principal, id uuid.UUID, in End) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		m, err := q.GetHouseholdMember(ctx, id)
		if database.IsNoRows(err) || err == nil && p.SocietyID != uuid.Nil && p.SocietyID != m.SocietyID {
			return apperr.NotFound("household member")
		}
		if err != nil {
			return err
		}
		if err := p.Require(authorization.UnitManage, authorization.Resource{ID: m.ID, TenantID: m.TenantID, SocietyID: m.SocietyID, BuildingID: m.BuildingID, UnitID: m.UnitID}); err != nil {
			return err
		}
		if _, err := q.LockUnit(ctx, m.UnitID); err != nil {
			return err
		}
		if m, err = q.GetHouseholdMember(ctx, id); err != nil {
			return err
		}
		today, err := q.SocietyToday(ctx, m.SocietyID)
		if err != nil {
			return err
		}
		if err := checkEnd(m.ValidFrom, m.ValidUntil, in.ValidUntil, today); err != nil {
			return err
		}
		if _, err := q.EndHouseholdMember(ctx, dbgen.EndHouseholdMemberParams{ValidUntil: in.ValidUntil, ID: id, Today: today}); err != nil {
			return err
		}
		return recordAt(ctx, q, p, "property.household.leave", "household_member", id, m.SocietyID, m.UnitCode,
			map[string]any{"resident_id": m.ResidentID, "until": day(in.ValidUntil)})
	})
}

func (s *Service) changeOccupancy(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, dbgen.GetOccupancyRow, pgtype.Date) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		oc, err := q.GetOccupancy(ctx, id)
		if database.IsNoRows(err) || err == nil && p.SocietyID != uuid.Nil && p.SocietyID != oc.SocietyID {
			return apperr.NotFound("occupancy")
		}
		if err != nil {
			return err
		}
		if err := p.Require(authorization.UnitManage, authorization.Resource{ID: oc.ID, TenantID: oc.TenantID, SocietyID: oc.SocietyID, BuildingID: oc.BuildingID, UnitID: oc.UnitID}); err != nil {
			return err
		}
		if _, err := q.LockUnit(ctx, oc.UnitID); err != nil {
			return err
		}
		// Read again, because someone else may have changed it while this waited.
		if oc, err = q.GetOccupancy(ctx, id); err != nil {
			return err
		}
		today, err := q.SocietyToday(ctx, oc.SocietyID)
		if err != nil {
			return err
		}
		return fn(q, oc, today)
	})
}
