package security

import (
	"context"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/pradiptac/socman/backend/internal/tenancy"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

const (
	// enoughRatings is how many homes have to rate a helper before others see the average.
	enoughRatings = 3
	mostFound     = 200
)

// Rateable is a home of the reader for which a helper works or has worked.
type Rateable struct {
	UnitID   uuid.UUID `json:"unit_id"`
	UnitCode string    `json:"unit_code"`
	// Stars is null until this home has rated the helper.
	Stars *int16 `json:"stars"`
}

type FoundHelper struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind"`
	FreeTimes *string   `json:"free_times"`
	// Phone is null unless the helper agreed that it is shown.
	Phone *string `json:"phone"`
	// Listed is false for someone who has not agreed to be found, or not within the last year. Then only the gate, the
	// office and the homes that they work for see this entry.
	Listed bool `json:"listed"`
	// Homes is how many homes they work for today. It is null for someone who is not listed.
	Homes *int64 `json:"homes"`
	// Stars is the average, and null with fewer than three ratings.
	Stars   *float64   `json:"stars"`
	Ratings *int64     `json:"ratings"`
	Yours   []Rateable `json:"yours"`
	// HasPhone tells whoever records the agreement whether there is a number to show.
	HasPhone bool `json:"has_phone"`
}

type FoundHelpers struct {
	Items []FoundHelper `json:"items"`
	More  bool          `json:"more"`
	// CanList says whether the reader may record that a helper agrees.
	CanList bool `json:"can_list"`
}

func (s *Service) findHelpers(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		kind := r.URL.Query().Get("kind")
		if kind != "" {
			var v validate.Validator
			v.OneOf("kind", kind, helperKinds...)
			if err := v.Err(); err != nil {
				return err
			}
		}
		out, err := s.FindHelpers(r.Context(), authorization.FromContext(r.Context()), id, kind, strings.TrimSpace(r.URL.Query().Get("search")))
		if err != nil {
			return err
		}
		return httpx.OK(w, r, http.StatusOK, out)
	}
}

// FindHelpers lists helpers who agreed to be found, and those who work or worked for a home of the reader.
func (s *Service) FindHelpers(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, kind, search string) (out FoundHelpers, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		here, err := s.mayWithHelpers(ctx, q, p, tenancy.At(society), authorization.HelperSearch)
		if err != nil {
			return err
		}
		out.CanList = p.Holds(authorization.HelperList, here)
		rows, err := q.FindHelpers(ctx, dbgen.FindHelpersParams{
			SocietyID: societyID, Kind: kind, Search: search, Everyone: p.HoldsToRead(authorization.HelperList, here), UserID: p.UserID, RowLimit: mostFound + 1,
		})
		if err != nil {
			return err
		}
		out.More = len(rows) > mostFound
		rows = rows[:min(len(rows), mostFound)]
		ids := make([]uuid.UUID, len(rows))
		for i, r := range rows {
			ids[i] = r.ID
		}
		homes, err := q.ListRateableHomes(ctx, dbgen.ListRateableHomesParams{UserID: p.UserID, HelperIds: ids})
		if err != nil {
			return err
		}
		out.Items = make([]FoundHelper, len(rows))
		for i, r := range rows {
			x := FoundHelper{ID: r.ID, Name: r.Name, Kind: r.Kind, Listed: r.Listed, Yours: []Rateable{}, HasPhone: out.CanList && r.HasPhone}
			if r.Listed {
				x.FreeTimes, x.Homes = r.FreeTimes, &r.Homes
				if r.ShowsPhone {
					if x.Phone, err = s.open(r.SocietyID, r.PhoneSealed); err != nil {
						return err
					}
				}
				if r.Ratings >= enoughRatings {
					x.Stars, x.Ratings = roughly(r.Stars, r.Ratings)
				}
			}
			for _, h := range homes {
				if h.HelperID == r.ID {
					x.Yours = append(x.Yours, Rateable{h.UnitID, h.UnitCode, h.Stars})
				}
			}
			out.Items[i] = x
		}
		return nil
	})
	return out, err
}

// mayWithHelpers asks for a permission. A guard has it only at the gate where they are on shift now.
func (*Service) mayWithHelpers(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, at authorization.Resource, permission string) (authorization.Resource, error) {
	at, err := onDutyIn(ctx, q, p, at)
	if err != nil {
		return at, err
	}
	err = p.Require(permission, at)
	if err != nil && at.GateID == uuid.Nil && p.HoldsAtAGate(permission) {
		return at, apperr.Conflict("NO_SHIFT", "Start your shift first.")
	}
	return at, err
}

// roughly gives half stars and a round number of homes. From the exact ones somebody could work out what the last home gave.
func roughly(stars float64, ratings int64) (*float64, *int64) {
	stars = math.Round(stars*2) / 2
	least := int64(enoughRatings)
	for _, n := range []int64{5, 10, 20, 50, 100} {
		if ratings >= n {
			least = n
		}
	}
	return &stars, &least
}

type NewRating struct {
	UnitID uuid.UUID `json:"unit_id"`
	Stars  int16     `json:"stars"`
}

// RateHelper keeps one number of stars for each household. A later one takes its place.
func (s *Service) RateHelper(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewRating) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		h, err := q.GetHelper(ctx, id)
		if database.IsNoRows(err) || err == nil && outside(p, h.TenantID, h.SocietyID) {
			return apperr.NotFound("person")
		}
		if err != nil {
			return err
		}
		if err := p.Require(authorization.HelperRate, authorization.Resource{ID: id, TenantID: h.TenantID, SocietyID: h.SocietyID}); err != nil {
			return err
		}
		var v validate.Validator
		v.Check(in.Stars >= 1 && in.Stars <= 5, "stars", "Choose from one to five stars.")
		if err := v.Err(); err != nil {
			return err
		}
		homes, err := q.ListRateableHomes(ctx, dbgen.ListRateableHomesParams{UserID: p.UserID, HelperIds: []uuid.UUID{id}})
		if err != nil {
			return err
		}
		for _, home := range homes {
			if home.UnitID != in.UnitID {
				continue
			}
			if err := q.RateHelper(ctx, dbgen.RateHelperParams{
				TenantID: h.TenantID, SocietyID: h.SocietyID, HelperID: id, UnitID: in.UnitID, HouseholdSince: home.HouseholdSince, UserID: p.UserID, Stars: in.Stars,
			}); err != nil {
				return err
			}
			return record(ctx, q, p, "security.helper.rate", "helper", h.SocietyID, id, map[string]any{"unit_id": in.UnitID})
		}
		if !listed(h) {
			if _, _, err := loadHelper(ctx, q, p, id, authorization.HelperView); err != nil {
				return err
			}
		}
		return apperr.Conflict("NEVER_WORKED_HERE", "Only a home that this person has worked for can rate them.")
	})
}

// listed says whether everyone can find a helper. It is the same as in the query FindHelpers.
func listed(h dbgen.SecurityHelper) bool {
	return h.BlockedAt == nil && h.ListedAt != nil && h.ListedAt.After(time.Now().AddDate(-1, 0, 0))
}

type Listing struct {
	FreeTimes  *string `json:"free_times"`
	ShowsPhone bool    `json:"shows_phone"`
}

// ListHelper records that a helper agreed to be found by all homes. They are asked at the gate or in the office.
func (s *Service) ListHelper(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Listing) error {
	in.FreeTimes = validate.Clean(in.FreeTimes)
	return s.listing(ctx, p, id, "security.helper.list", map[string]any{"shows_phone": in.ShowsPhone}, func(q *dbgen.Queries, h dbgen.SecurityHelper) error {
		var v validate.Validator
		v.Optional("free_times", in.FreeTimes, 200)
		v.Check(!in.ShowsPhone || h.PhoneSealed != nil, "shows_phone", "We have no phone number of this person.")
		if err := v.Err(); err != nil {
			return err
		}
		if h.BlockedAt != nil {
			return errBlocked()
		}
		return q.ListHelper(ctx, dbgen.ListHelperParams{ListedBy: p.UserID, ShowsPhone: in.ShowsPhone, FreeTimes: in.FreeTimes, ID: id})
	})
}

func (s *Service) UnlistHelper(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.listing(ctx, p, id, "security.helper.unlist", map[string]any{}, func(q *dbgen.Queries, _ dbgen.SecurityHelper) error {
		return q.UnlistHelper(ctx, id)
	})
}

func (s *Service) listing(ctx context.Context, p *authorization.Principal, id uuid.UUID, action string, meta map[string]any, fn func(*dbgen.Queries, dbgen.SecurityHelper) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		h, err := q.LockHelper(ctx, id)
		if database.IsNoRows(err) || err == nil && outside(p, h.TenantID, h.SocietyID) {
			return apperr.NotFound("person")
		}
		if err != nil {
			return err
		}
		if _, err := s.mayWithHelpers(ctx, q, p, authorization.Resource{ID: id, TenantID: h.TenantID, SocietyID: h.SocietyID}, authorization.HelperList); err != nil {
			return err
		}
		if err := fn(q, h); err != nil {
			return err
		}
		return record(ctx, q, p, action, "helper", h.SocietyID, id, meta)
	})
}
