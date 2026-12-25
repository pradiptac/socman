package resident

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

type Vehicle struct {
	ID           uuid.UUID `json:"id"`
	Kind         string    `json:"kind"`
	Registration *string   `json:"registration"`
	Description  *string   `json:"description"`
	ResidentID   uuid.UUID `json:"resident_id"`
	ResidentName string    `json:"resident_name"`
	UnitID       uuid.UUID `json:"unit_id"`
	UnitCode     string    `json:"unit_code"`
	CreatedAt    time.Time `json:"created_at"`
	// CanRemove is false for the vehicle of someone else in the household.
	CanRemove bool `json:"can_remove"`
}

func (s *Service) getVehicles(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "societyId", "society")
	if err != nil {
		return err
	}
	c, err := httpx.ParseCursor(r)
	if err != nil {
		return err
	}
	var unit *uuid.UUID
	if u := r.URL.Query().Get("unit_id"); u != "" {
		parsed, err := uuid.Parse(u)
		if err != nil {
			return apperr.BadRequest("unit_id is not valid.")
		}
		unit = &parsed
	}
	page, err := s.Vehicles(r.Context(), authorization.FromContext(r.Context()), id, unit, r.URL.Query().Get("search"), c)
	if err != nil {
		return err
	}
	return httpx.Page(w, r, page)
}

// Vehicles lists the vehicles of people who own or live in a unit today, newest first. Residents get their
// own and those of their household. The search looks for a part of the plate, or for a whole unit number.
func (s *Service) Vehicles(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, unit *uuid.UUID, search string, c httpx.Cursor) (page httpx.PageOf[Vehicle], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		here := tenancy.At(society)
		manages := p.Holds(authorization.VehicleManage, here)
		var onlyFor *uuid.UUID
		if !p.Holds(authorization.VehicleView, here) {
			here.Owners = []uuid.UUID{p.UserID}
			if err := p.Require(authorization.VehicleView, here); err != nil {
				return err
			}
			onlyFor = &p.UserID
		}
		rows, err := q.ListVehicles(ctx, dbgen.ListVehiclesParams{
			SocietyID: societyID, UnitID: unit, Search: strings.TrimSpace(search), Plate: plate(search), OnlyFor: onlyFor, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
		})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListVehiclesRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
			func(r dbgen.ListVehiclesRow) Vehicle {
				own := r.UserID != nil && *r.UserID == p.UserID
				return Vehicle{r.ID, r.Kind, r.Registration, r.Description, r.ResidentID, r.DisplayName, r.UnitID, r.UnitCode, r.CreatedAt, manages || own}
			})
		return err
	})
	return page, err
}

type NewVehicle struct {
	ResidentID   uuid.UUID `json:"resident_id"`
	UnitID       uuid.UUID `json:"unit_id"`
	Kind         string    `json:"kind"`
	Registration *string   `json:"registration"`
	Description  *string   `json:"description"`
}

// AddVehicle registers a vehicle for someone who owns or lives in the unit.
func (s *Service) AddVehicle(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewVehicle) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := tenancy.LoadSociety(ctx, q, p, societyID); err != nil {
			return err
		}
		r, err := load(ctx, q, p, in.ResidentID, authorization.VehicleManage)
		if err != nil {
			return err
		}
		if in.Registration = validate.Clean(in.Registration); in.Registration != nil {
			*in.Registration = plate(*in.Registration)
		}
		in.Description = validate.Clean(in.Description)
		linked, err := q.IsLinkedToUnit(ctx, dbgen.IsLinkedToUnitParams{ResidentID: in.ResidentID, UnitID: in.UnitID})
		if err != nil {
			return err
		}
		var v validate.Validator
		v.OneOf("kind", in.Kind, "car", "motorcycle", "bicycle", "other")
		v.Check(in.Registration != nil && *in.Registration != "" || in.Registration == nil && in.Kind != "car" && in.Kind != "motorcycle",
			"registration", "Enter the registration number.")
		v.Optional("registration", in.Registration, 20)
		v.Optional("description", in.Description, 100)
		v.Check(linked && r.SocietyID == societyID, "unit_id", "Choose a unit that this person owns or lives in now.")
		if err := v.Err(); err != nil {
			return err
		}
		if in.Registration != nil {
			if err := q.ReleasePlate(ctx, dbgen.ReleasePlateParams{SocietyID: societyID, Registration: *in.Registration}); err != nil {
				return err
			}
		}
		id, err = q.CreateVehicle(ctx, dbgen.CreateVehicleParams{
			TenantID: r.TenantID, SocietyID: societyID, ResidentID: in.ResidentID, UnitID: in.UnitID,
			Kind: in.Kind, Registration: in.Registration, Description: in.Description, CreatedBy: p.UserID,
		})
		if database.Violated(err) == "vehicles_one_per_plate" {
			return apperr.Invalid(apperr.Detail{Field: "registration", Message: "This number is already registered here. If it is yours, ask the office."})
		}
		if err != nil {
			return err
		}
		return record(ctx, q, p, "resident.vehicle.create", societyID, in.ResidentID, map[string]any{"vehicle_id": id, "kind": in.Kind})
	})
	return id, err
}

func (s *Service) RemoveVehicle(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		missing := apperr.NotFound("vehicle")
		v, err := q.GetVehicle(ctx, id)
		if database.IsNoRows(err) {
			return missing
		}
		if err != nil {
			return err
		}
		if _, err := load(ctx, q, p, v.ResidentID, authorization.VehicleManage); errors.Is(err, missing) {
			return missing
		} else if err != nil {
			return err
		}
		if _, err := q.RemoveVehicle(ctx, id); err != nil {
			return err
		}
		return record(ctx, q, p, "resident.vehicle.remove", v.SocietyID, v.ResidentID, map[string]any{"vehicle_id": id, "kind": v.Kind})
	})
}

// plate gives a registration number one spelling: capital letters and digits.
func plate(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToUpper(r)
		}
		return -1
	}, s)
}
