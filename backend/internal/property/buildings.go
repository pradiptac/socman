// Package property keeps the register of buildings, floors and units, and who owned and lived in each
// unit from when to when. See ADR-0008.
package property

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

const maxBatch = 500

type Service struct {
	db    *database.DB
	files document.Store
	shelf document.Shelf
}

func NewService(db *database.DB, files document.Store) *Service {
	return &Service{db, files, document.NewShelf(db, files)}
}

type Building struct {
	ID        uuid.UUID `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	UnitCount int64     `json:"unit_count"`
	Version   int32     `json:"version"`
}

func (s *Service) Buildings(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (list []Building, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.UnitView, tenancy.At(society)); err != nil {
			return err
		}
		rows, err := q.ListBuildings(ctx, societyID)
		list = httpx.Convert(rows, func(r dbgen.ListBuildingsRow) Building {
			return Building{r.ID, r.Code, r.Name, r.UnitCount, r.Version}
		})
		return err
	})
	return list, err
}

type NewBuilding struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

func (in NewBuilding) check() error {
	var v validate.Validator
	v.Text("code", in.Code, 20)
	v.Text("name", in.Name, 120)
	return v.Err()
}

func (s *Service) CreateBuilding(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewBuilding) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.UnitManage, tenancy.At(society)); err != nil {
			return err
		}
		if err := in.check(); err != nil {
			return err
		}
		b, err := q.CreateBuilding(ctx, dbgen.CreateBuildingParams{
			TenantID: p.TenantID, SocietyID: societyID, Code: strings.TrimSpace(in.Code), Name: strings.TrimSpace(in.Name),
		})
		if err != nil {
			return explain(err)
		}
		id = b.ID
		return recordBuilding(ctx, q, p, "property.building.create", b, nil)
	})
	return id, err
}

type BuildingChange struct {
	NewBuilding
	Version int32 `json:"version"`
}

func (s *Service) UpdateBuilding(ctx context.Context, p *authorization.Principal, id uuid.UUID, in BuildingChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		before, err := loadBuilding(ctx, q, p, id, authorization.UnitManage)
		if err != nil {
			return err
		}
		if err := in.check(); err != nil {
			return err
		}
		after, err := q.UpdateBuilding(ctx, dbgen.UpdateBuildingParams{
			Code: strings.TrimSpace(in.Code), Name: strings.TrimSpace(in.Name), ID: id, Version: in.Version,
		})
		if database.IsNoRows(err) {
			return apperr.StaleVersion()
		}
		if err != nil {
			return explain(err)
		}
		return recordBuilding(ctx, q, p, "property.building.update", after,
			audit.Changes("code", before.Code, after.Code, "name", before.Name, after.Name))
	})
}

type Floor struct {
	ID        uuid.UUID `json:"id"`
	Number    int32     `json:"number"`
	Name      *string   `json:"name"`
	UnitCount int64     `json:"unit_count"`
	Version   int32     `json:"version"`
}

// Floors lists the floors of a building. Adding a unit on a floor creates it.
func (s *Service) Floors(ctx context.Context, p *authorization.Principal, buildingID uuid.UUID) (list []Floor, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := loadBuilding(ctx, q, p, buildingID, authorization.UnitView); err != nil {
			return err
		}
		rows, err := q.ListFloors(ctx, buildingID)
		list = httpx.Convert(rows, func(r dbgen.ListFloorsRow) Floor {
			return Floor{r.ID, r.FloorNumber, r.Name, r.UnitCount, r.Version}
		})
		return err
	})
	return list, err
}

type FloorChange struct {
	Name    *string `json:"name"`
	Version int32   `json:"version"`
}

func (s *Service) UpdateFloor(ctx context.Context, p *authorization.Principal, id uuid.UUID, in FloorChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		f, err := q.GetFloor(ctx, id)
		if database.IsNoRows(err) || err == nil && p.SocietyID != uuid.Nil && p.SocietyID != f.SocietyID {
			return apperr.NotFound("floor")
		}
		if err != nil {
			return err
		}
		if err := p.Require(authorization.UnitManage, authorization.Resource{ID: f.ID, TenantID: f.TenantID, SocietyID: f.SocietyID, BuildingID: f.BuildingID}); err != nil {
			return err
		}
		in.Name = validate.Clean(in.Name)
		var v validate.Validator
		v.Optional("name", in.Name, 60)
		if err := v.Err(); err != nil {
			return err
		}
		if _, err := q.UpdateFloor(ctx, dbgen.UpdateFloorParams{Name: in.Name, ID: id, Version: in.Version}); database.IsNoRows(err) {
			return apperr.StaleVersion()
		} else if err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{
			TenantID: &f.TenantID, SocietyID: &f.SocietyID, ActorID: &p.UserID, Action: "property.floor.update",
			ResourceType: "floor", ResourceID: &f.ID, Outcome: audit.Success,
			Metadata: map[string]any{"target": floorLabel(f.FloorNumber), "name": in.Name},
		})
	})
}

func loadBuilding(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.PropertyBuilding, error) {
	b, err := q.GetBuilding(ctx, id)
	if database.IsNoRows(err) || err == nil && p.SocietyID != uuid.Nil && p.SocietyID != b.SocietyID {
		return b, apperr.NotFound("building")
	}
	if err != nil {
		return b, err
	}
	return b, p.Require(permission, authorization.Resource{ID: b.ID, TenantID: b.TenantID, SocietyID: b.SocietyID, BuildingID: b.ID})
}

func recordBuilding(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action string, b dbgen.PropertyBuilding, meta map[string]any) error {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["target"] = b.Name
	return audit.Record(ctx, q, audit.Event{
		TenantID: &b.TenantID, SocietyID: &b.SocietyID, ActorID: &p.UserID, Action: action,
		ResourceType: "building", ResourceID: &b.ID, Outcome: audit.Success, Metadata: meta,
	})
}

// explain turns a rule that the database enforces into words for the person who broke it.
func explain(err error) error {
	used := func(field, message string) error {
		return apperr.Invalid(apperr.Detail{Field: field, Message: message})
	}
	switch database.Violated(err) {
	case "buildings_society_id_code_key":
		return used("code", "Another building already uses this code.")
	case "units_society_id_code_key":
		return used("code", "Another unit already uses this number.")
	case "ownerships_no_overlap":
		return apperr.Conflict("ALREADY_AN_OWNER", "This person already owns the unit during that time.")
	case "occupancies_no_overlap":
		return apperr.Conflict("ALREADY_OCCUPIED", "The unit is already occupied during that time. End the earlier occupancy first.")
	case "household_members_no_overlap":
		return apperr.Conflict("ALREADY_IN_HOUSEHOLD", "This person already belongs to the household during that time.")
	case "household_one_primary":
		return apperr.Conflict("ALREADY_HAS_PRIMARY", "The household already has a main contact during that time.")
	case "ownerships_tenant_id_society_id_resident_id_fkey", "household_members_tenant_id_society_id_resident_id_fkey":
		return used("resident_id", "Choose someone from this society's register.")
	default:
		return err
	}
}

func floorLabel(n int32) string {
	if n == 0 {
		return "Ground floor"
	}
	return fmt.Sprintf("Floor %d", n)
}

// current reports whether a period covers the day.
func current(from, until, day pgtype.Date) bool {
	return !from.Time.After(day.Time) && (!until.Valid || until.Time.After(day.Time))
}

// checkEnd decides whether a period may end on the given day. Someone who already left stays gone, and
// an agreed end can move forward but not back, because that would be a new period.
func checkEnd(from, until, end, today pgtype.Date) error {
	if until.Valid && !until.Time.After(today.Time) {
		return apperr.Conflict("ALREADY_ENDED", "This ended on "+until.Time.Format(time.DateOnly)+" and cannot be changed.")
	}
	var v validate.Validator
	v.Date("valid_until", end)
	v.Check(!end.Valid || !end.Time.Before(from.Time), "valid_until", "Choose a date on or after "+from.Time.Format(time.DateOnly)+".")
	v.Check(!end.Valid || !until.Valid || !end.Time.After(until.Time), "valid_until", "Choose a date on or before "+until.Time.Format(time.DateOnly)+".")
	return v.Err()
}
