package property

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

type ParkingPlace struct {
	ID          uuid.UUID `json:"id"`
	Label       string    `json:"label"`
	ForVisitors bool      `json:"for_visitors"`
	// UnitID is null for a place for visitors, and for one that no unit has.
	UnitID   *uuid.UUID `json:"unit_id"`
	UnitCode *string    `json:"unit_code"`
	Status   string     `json:"status"`
	Version  int32      `json:"version"`
}

func (s *Service) getParkingPlaces(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "societyId", "society")
	if err != nil {
		return err
	}
	c, err := httpx.ParseNameCursor(r)
	if err != nil {
		return err
	}
	page, err := s.ParkingPlaces(r.Context(), authorization.FromContext(r.Context()), id, r.URL.Query().Get("search"), c)
	if err != nil {
		return err
	}
	return httpx.Page(w, r, page)
}

// ParkingPlaces lists the places of the society. A resident gets those of their units.
func (s *Service) ParkingPlaces(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, search string, c httpx.NameCursor) (page httpx.PageOf[ParkingPlace], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		here := tenancy.At(society)
		var onlyFor *uuid.UUID
		if !p.Holds(authorization.ParkingView, here) {
			here.Owners = []uuid.UUID{p.UserID}
			if err := p.Require(authorization.ParkingView, here); err != nil {
				return err
			}
			onlyFor = &p.UserID
		}
		rows, err := q.ListParkingPlaces(ctx, dbgen.ListParkingPlacesParams{
			SocietyID: societyID, OnlyFor: onlyFor, Search: strings.TrimSpace(search), AfterLabel: c.AfterName, AfterID: c.AfterID, RowLimit: c.Fetch(),
		})
		page = httpx.NewNamePage(rows, c,
			func(r dbgen.ListParkingPlacesRow) (string, uuid.UUID) { return r.Label, r.ID },
			func(r dbgen.ListParkingPlacesRow) ParkingPlace {
				return ParkingPlace{r.ID, r.Label, r.ForVisitors, r.UnitID, r.UnitCode, r.Status, r.Version}
			})
		return err
	})
	return page, err
}

type NewParkingPlaces struct {
	Labels      []string `json:"labels"`
	ForVisitors bool     `json:"for_visitors"`
}

type AddedPlaces struct {
	Added int `json:"added"`
}

// AddParkingPlaces adds many at once, because a garage has many. Either all are added or none.
func (s *Service) AddParkingPlaces(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewParkingPlaces) (out AddedPlaces, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.ParkingManage, tenancy.At(society)); err != nil {
			return err
		}
		for i, l := range in.Labels {
			in.Labels[i] = strings.TrimSpace(l)
		}
		in.Labels = slices.DeleteFunc(in.Labels, func(l string) bool { return l == "" })
		var v validate.Validator
		v.Check(len(in.Labels) > 0, "labels", "Enter at least one place.")
		v.Check(len(in.Labels) <= maxBatch, "labels", "Add at most 500 places at a time.")
		for _, l := range in.Labels {
			v.Check(len(l) <= 30, "labels", "A name can have at most 30 characters.")
		}
		if err := v.Err(); err != nil {
			return err
		}
		for _, l := range in.Labels {
			id, err := q.AddParkingPlace(ctx, dbgen.AddParkingPlaceParams{TenantID: society.TenantID, SocietyID: societyID, Label: l, ForVisitors: in.ForVisitors, CreatedBy: p.UserID})
			if err != nil {
				return explainPlace(err, "labels", l)
			}
			if err := recordPlace(ctx, q, p, "property.parking.create", societyID, id, map[string]any{"label": l, "for_visitors": in.ForVisitors}); err != nil {
				return err
			}
		}
		out.Added = len(in.Labels)
		return nil
	})
	return out, err
}

func explainPlace(err error, field, label string) error {
	if database.Violated(err) == "parking_places_one_per_label" {
		return apperr.Invalid(apperr.Detail{Field: field, Message: "There is a place " + label + " already."})
	}
	return err
}

type ParkingPlaceChange struct {
	Label       string     `json:"label"`
	ForVisitors bool       `json:"for_visitors"`
	UnitID      *uuid.UUID `json:"unit_id"`
	Status      string     `json:"status"`
	Version     int32      `json:"version"`
}

func (s *Service) UpdateParkingPlace(ctx context.Context, p *authorization.Principal, id uuid.UUID, in ParkingPlaceChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		missing := apperr.NotFound("parking place")
		pk, err := q.GetParkingPlace(ctx, id)
		if database.IsNoRows(err) || err == nil && (pk.TenantID != p.TenantID || p.SocietyID != uuid.Nil && p.SocietyID != pk.SocietyID) {
			return missing
		}
		if err != nil {
			return err
		}
		at := authorization.Resource{ID: id, TenantID: pk.TenantID, SocietyID: pk.SocietyID}
		if err := p.Require(authorization.ParkingManage, at); err != nil {
			if !p.Holds(authorization.ParkingView, at) {
				return missing
			}
			return err
		}
		in.Label = strings.TrimSpace(in.Label)
		var v validate.Validator
		v.Text("label", in.Label, 30)
		v.OneOf("status", in.Status, "active", "closed")
		v.Check(!in.ForVisitors || in.UnitID == nil, "unit_id", "A place for visitors belongs to no unit.")
		if err := v.Err(); err != nil {
			return err
		}
		if in.UnitID != nil {
			u, err := q.GetUnit(ctx, *in.UnitID)
			if database.IsNoRows(err) || err == nil && u.SocietyID != pk.SocietyID {
				return apperr.Invalid(apperr.Detail{Field: "unit_id", Message: "Choose a unit of this society."})
			}
			if err != nil {
				return err
			}
		}
		if pk.ForVisitors && (!in.ForVisitors || in.Status != "active") {
			if taken, err := q.ParkingPlaceTaken(ctx, id); err != nil {
				return err
			} else if taken {
				return apperr.Conflict("PLACE_TAKEN", "A visitor stands there now. Wait until they have left.")
			}
		}
		n, err := q.UpdateParkingPlace(ctx, dbgen.UpdateParkingPlaceParams{Label: in.Label, ForVisitors: in.ForVisitors, UnitID: in.UnitID, Status: in.Status, ID: id, Version: in.Version})
		if err != nil {
			return explainPlace(err, "label", in.Label)
		}
		if n == 0 {
			return apperr.StaleVersion()
		}
		return recordPlace(ctx, q, p, "property.parking.update", pk.SocietyID, id, map[string]any{"label": in.Label, "for_visitors": in.ForVisitors, "unit_id": in.UnitID, "status": in.Status})
	})
}

func recordPlace(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action string, societyID, id uuid.UUID, meta map[string]any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: &p.TenantID, SocietyID: &societyID, ActorID: &p.UserID, Action: action,
		ResourceType: "parking_place", ResourceID: &id, Outcome: audit.Success, Metadata: meta,
	})
}
