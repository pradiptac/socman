package property

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

type UnitListItem struct {
	ID           uuid.UUID `json:"id"`
	Code         string    `json:"code"`
	UnitType     string    `json:"unit_type"`
	Status       string    `json:"status"`
	BuildingID   uuid.UUID `json:"building_id"`
	BuildingName string    `json:"building_name"`
	FloorNumber  *int32    `json:"floor_number"`
	// OwnerNames lists today's owners, separated by commas.
	OwnerNames string `json:"owner_names"`
	// Occupancy is how the unit is used today, or "vacant".
	Occupancy string `json:"occupancy"`
}

type UnitFilter struct {
	BuildingID *uuid.UUID
	Search     string
}

// Units lists the units of a society in the order of their numbers. A resident gets their own.
func (s *Service) Units(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, f UnitFilter, c httpx.NameCursor) (page httpx.PageOf[UnitListItem], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		here := tenancy.At(society)
		var onlyFor *uuid.UUID
		if err := p.Require(authorization.UnitView, here); err != nil {
			here.Owners = []uuid.UUID{p.UserID}
			if err := p.Require(authorization.UnitView, here); err != nil {
				return err
			}
			onlyFor = &p.UserID
		}
		today, err := q.SocietyToday(ctx, societyID)
		if err != nil {
			return err
		}
		rows, err := q.ListUnits(ctx, dbgen.ListUnitsParams{
			Today: today, SocietyID: societyID, AfterCode: c.AfterName, BuildingID: f.BuildingID, Search: f.Search,
			OnlyFor: onlyFor, RowLimit: c.Fetch(),
		})
		page = httpx.NewNamePage(rows, c,
			func(r dbgen.ListUnitsRow) (string, uuid.UUID) { return r.Code, r.ID },
			func(r dbgen.ListUnitsRow) UnitListItem {
				return UnitListItem{r.ID, r.Code, r.UnitType, r.Status, r.BuildingID, r.BuildingName, r.FloorNumber, r.OwnerNames, r.OccupancyType}
			})
		return err
	})
	return page, err
}

type NewUnit struct {
	Code        string   `json:"code"`
	FloorNumber *int32   `json:"floor_number"`
	UnitType    string   `json:"unit_type"`
	AreaSqM     *float64 `json:"area_sq_m"`
}

func (in NewUnit) check(v *validate.Validator, prefix string) {
	v.Text(prefix+"code", in.Code, 30)
	v.OneOf(prefix+"unit_type", in.UnitType, "apartment", "house", "shop", "office", "other")
	v.Check(in.FloorNumber == nil || *in.FloorNumber >= -10 && *in.FloorNumber <= 200, prefix+"floor_number", "Choose a floor from -10 to 200.")
	v.Check(in.AreaSqM == nil || *in.AreaSqM >= 0.01 && *in.AreaSqM <= 1e6, prefix+"area_sq_m", "Enter an area between 0.01 and 1,000,000.")
}

type NewUnits struct {
	Units []NewUnit `json:"units"`
}

type Added struct {
	Count int `json:"count"`
}

// AddUnits adds one unit or a whole building's worth. Either all of them are added or none.
func (s *Service) AddUnits(ctx context.Context, p *authorization.Principal, buildingID uuid.UUID, in NewUnits) (Added, error) {
	err := s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		b, err := loadBuilding(ctx, q, p, buildingID, authorization.UnitManage)
		if err != nil {
			return err
		}
		var v validate.Validator
		v.Check(len(in.Units) > 0 && len(in.Units) <= maxBatch, "units", fmt.Sprintf("Add between 1 and %d units at a time.", maxBatch))
		if err := v.Err(); err != nil {
			return err
		}
		seen := map[string]bool{}
		for i, u := range in.Units {
			prefix := fmt.Sprintf("units.%d.", i)
			u.check(&v, prefix)
			code := strings.TrimSpace(u.Code)
			v.Check(!seen[code], prefix+"code", "The number "+code+" is in the list twice.")
			seen[code] = true
		}
		if err := v.Err(); err != nil {
			return err
		}
		floors := map[int32]*uuid.UUID{}
		for i, u := range in.Units {
			var floor *uuid.UUID
			if u.FloorNumber != nil {
				if floors[*u.FloorNumber] == nil {
					if floors[*u.FloorNumber], err = ensureFloor(ctx, q, b, u.FloorNumber); err != nil {
						return err
					}
				}
				floor = floors[*u.FloorNumber]
			}
			code := strings.TrimSpace(u.Code)
			if _, err := q.CreateUnit(ctx, dbgen.CreateUnitParams{
				TenantID: b.TenantID, SocietyID: b.SocietyID, BuildingID: b.ID, FloorID: floor,
				Code: code, UnitType: u.UnitType, AreaSqM: u.AreaSqM,
			}); database.IsUniqueViolation(err) {
				return apperr.Invalid(apperr.Detail{Field: fmt.Sprintf("units.%d.code", i), Message: "The number " + code + " is already used in this society."})
			} else if err != nil {
				return err
			}
		}
		return recordBuilding(ctx, q, p, "property.unit.create", b, map[string]any{
			"count": len(in.Units), "first": in.Units[0].Code, "last": in.Units[len(in.Units)-1].Code,
		})
	})
	return Added{Count: len(in.Units)}, err
}

func ensureFloor(ctx context.Context, q *dbgen.Queries, b dbgen.PropertyBuilding, number *int32) (*uuid.UUID, error) {
	if number == nil {
		return nil, nil
	}
	id, err := q.EnsureFloor(ctx, dbgen.EnsureFloorParams{TenantID: b.TenantID, SocietyID: b.SocietyID, BuildingID: b.ID, FloorNumber: *number})
	return &id, err
}

type UnitChange struct {
	NewUnit
	Status  string `json:"status"`
	Version int32  `json:"version"`
}

func (s *Service) UpdateUnit(ctx context.Context, p *authorization.Principal, id uuid.UUID, in UnitChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		before, _, err := loadUnit(ctx, q, p, id, authorization.UnitManage)
		if err != nil {
			return err
		}
		var v validate.Validator
		in.check(&v, "")
		v.OneOf("status", in.Status, "active", "retired")
		if err := v.Err(); err != nil {
			return err
		}
		if in.Status == "retired" && before.Status != "retired" {
			if _, err := q.LockUnit(ctx, id); err != nil {
				return err
			}
			today, err := q.SocietyToday(ctx, before.SocietyID)
			if err != nil {
				return err
			}
			inUse, err := q.UnitIsInUse(ctx, dbgen.UnitIsInUseParams{UnitID: id, Today: today})
			if err != nil {
				return err
			}
			if inUse {
				return apperr.Conflict("UNIT_IN_USE", "Someone lives in or uses this unit. End the occupancy before you retire the unit.")
			}
		}
		floor, err := ensureFloor(ctx, q, dbgen.PropertyBuilding{TenantID: before.TenantID, SocietyID: before.SocietyID, ID: before.BuildingID}, in.FloorNumber)
		if err != nil {
			return err
		}
		code := strings.TrimSpace(in.Code)
		if _, err := q.UpdateUnit(ctx, dbgen.UpdateUnitParams{
			FloorID: floor, Code: code, UnitType: in.UnitType, AreaSqM: in.AreaSqM, Status: in.Status, ID: id, Version: in.Version,
		}); database.IsNoRows(err) {
			return apperr.StaleVersion()
		} else if err != nil {
			return explain(err)
		}
		return recordUnit(ctx, q, p, "property.unit.update", before, audit.Changes(
			"code", before.Code, code, "unit_type", before.UnitType, in.UnitType, "status", before.Status, in.Status,
			"floor_number", show(before.FloorNumber), show(in.FloorNumber), "area_sq_m", show(before.AreaSqM), show(in.AreaSqM)))
	})
}

// Person is someone with a part in a unit. Contact details appear only for those who may read them.
type Person struct {
	ResidentID  uuid.UUID `json:"resident_id"`
	DisplayName string    `json:"display_name"`
	Email       *string   `json:"email"`
	Phone       *string   `json:"phone"`
}

type Unit struct {
	ID           uuid.UUID `json:"id"`
	SocietyID    uuid.UUID `json:"society_id"`
	BuildingID   uuid.UUID `json:"building_id"`
	BuildingName string    `json:"building_name"`
	FloorNumber  *int32    `json:"floor_number"`
	FloorName    *string   `json:"floor_name"`
	Code         string    `json:"code"`
	UnitType     string    `json:"unit_type"`
	AreaSqM      *float64  `json:"area_sq_m"`
	Status       string    `json:"status"`
	Version      int32     `json:"version"`
	// HistoryVisible is true for those who may read past owners and occupants.
	HistoryVisible bool        `json:"history_visible"`
	Ownerships     []Ownership `json:"ownerships"`
	Occupancy      *Occupancy  `json:"occupancy"`
}

// Unit shows a unit with today's owners and occupants. A resident sees who owns it, and the household
// only if they belong to it: an owner who let the unit does not see who lives with the tenant.
func (s *Service) Unit(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Unit, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		u, at, err := loadUnit(ctx, q, p, id, authorization.UnitView)
		if err != nil {
			return err
		}
		out = Unit{
			ID: u.ID, SocietyID: u.SocietyID, BuildingID: u.BuildingID, BuildingName: u.BuildingName, FloorNumber: u.FloorNumber,
			FloorName: u.FloorName, Code: u.Code, UnitType: u.UnitType, AreaSqM: u.AreaSqM, Status: u.Status, Version: u.Version,
			HistoryVisible: seesHistory(p, at), Ownerships: []Ownership{},
		}
		today, err := q.SocietyToday(ctx, u.SocietyID)
		if err != nil {
			return err
		}
		owners, err := listOwnerships(ctx, q, p, at)
		if err != nil {
			return err
		}
		for _, o := range owners {
			if o.VerificationStatus != "rejected" && current(o.ValidFrom, o.ValidUntil, today) {
				out.Ownerships = append(out.Ownerships, o)
			}
		}
		occupancies, err := listOccupancies(ctx, q, p, at)
		if err != nil {
			return err
		}
		for _, oc := range occupancies {
			if !current(oc.ValidFrom, oc.ValidUntil, today) {
				continue
			}
			belongs := out.HistoryVisible
			members := []HouseholdMember{}
			for _, m := range oc.Members {
				if current(m.ValidFrom, m.ValidUntil, today) {
					members = append(members, m)
					belongs = belongs || m.userID != nil && *m.userID == p.UserID
				}
			}
			oc.Members = members
			if !belongs {
				oc.Members = nil
			}
			out.Occupancy = &oc
		}
		return nil
	})
	return out, err
}

// loadUnit reads a unit and checks the permission on it. The resource that it returns names the logins
// that may see the unit today, so that "own" access works.
func loadUnit(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetUnitRow, authorization.Resource, error) {
	u, err := q.GetUnit(ctx, id)
	if database.IsNoRows(err) || err == nil && p.SocietyID != uuid.Nil && p.SocietyID != u.SocietyID {
		return u, authorization.Resource{}, apperr.NotFound("unit")
	}
	if err != nil {
		return u, authorization.Resource{}, err
	}
	at := authorization.Resource{ID: u.ID, TenantID: u.TenantID, SocietyID: u.SocietyID, BuildingID: u.BuildingID, UnitID: u.ID}
	logins, err := q.ListUnitLogins(ctx, id)
	if err != nil {
		return u, at, err
	}
	for _, l := range logins {
		if l.UserID != nil {
			at.Owners = append(at.Owners, *l.UserID)
		}
	}
	if err := p.Require(permission, at); err != nil {
		if permission == authorization.UnitView && errors.Is(err, apperr.Forbidden("")) {
			// Someone else's unit is outside a resident's view, so its existence stays hidden.
			return u, at, apperr.NotFound("unit")
		}
		return u, at, err
	}
	return u, at, nil
}

// seesHistory is true for those who see the unit because of their work and not because it is theirs.
func seesHistory(p *authorization.Principal, at authorization.Resource) bool {
	at.Owners = nil
	return p.Holds(authorization.UnitView, at)
}

func recordUnit(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action string, u dbgen.GetUnitRow, meta map[string]any) error {
	return recordAt(ctx, q, p, action, "unit", u.ID, u.SocietyID, u.Code, meta)
}

func recordAt(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action, kind string, id, societyID uuid.UUID, unitCode string, meta map[string]any) error {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["target"] = unitCode
	return audit.Record(ctx, q, audit.Event{
		TenantID: &p.TenantID, SocietyID: &societyID, ActorID: &p.UserID, Action: action,
		ResourceType: kind, ResourceID: &id, Outcome: audit.Success, Metadata: meta,
	})
}

func day(d pgtype.Date) string {
	if !d.Valid {
		return ""
	}
	return d.Time.Format("2006-01-02")
}

func show[T int32 | float64](n *T) string {
	if n == nil {
		return ""
	}
	return fmt.Sprint(*n)
}
