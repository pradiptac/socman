// Package amenity lets residents book the hall, the guest room and other places of their society, without a club.
// What a booking costs goes on the next bill of the unit. See ADR-0052 and ADR-0053.
package amenity

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

type Service struct{ db *database.DB }

func NewService(db *database.DB) *Service { return &Service{db} }

func (s *Service) Routes() []httpx.Route {
	society := endpoint.Record{Param: "societyId", What: "society"}
	place := endpoint.Record{Param: "placeId", What: "place"}
	closure := endpoint.Record{Param: "placeClosureId", What: "closed time"}
	group := endpoint.Record{Param: "placeGroupId", What: "group"}
	wait := endpoint.Record{Param: "placeWaitingId", What: "entry"}
	booking := endpoint.Record{Param: "placeBookingId", What: "booking"}
	pause := endpoint.Record{Param: "placePauseId", What: "pause"}
	gate := endpoint.Record{Param: "gateId", What: "gate"}
	route := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.Permitted, Permission: permission, Handler: h}
	}
	see, manage := authorization.PlaceView, authorization.PlaceManage
	unit := endpoint.Record{Param: "unitId", What: "unit"}
	view, book, approve := authorization.PlaceBookingView, authorization.PlaceBookingCreate, authorization.PlaceBookingApprove
	return []httpx.Route{
		route("GET", "/societies/{societyId}/place-settings", manage, endpoint.Get(society, s.Settings)),
		route("PUT", "/societies/{societyId}/place-settings", manage, endpoint.Act(society, s.SetSettings)),
		route("GET", "/societies/{societyId}/places", see, endpoint.Get(society, s.Places)),
		route("POST", "/societies/{societyId}/places", manage, endpoint.Create(society, s.AddPlace)),
		route("PATCH", "/places/{placeId}", manage, endpoint.Act(place, s.UpdatePlace)),
		route("POST", "/societies/{societyId}/place-groups", manage, endpoint.Create(society, s.AddGroup)),
		route("PATCH", "/place-groups/{placeGroupId}", manage, endpoint.Act(group, s.UpdateGroup)),
		route("DELETE", "/place-groups/{placeGroupId}", manage, endpoint.Do(group, s.RemoveGroup)),
		route("GET", "/places/{placeId}/availability", see, s.getAvailability(place)),
		route("POST", "/places/{placeId}/closures", manage, endpoint.Create(place, s.AddClosure)),
		route("POST", "/places/{placeId}/holidays", manage, endpoint.Act(place, s.AddHolidays)),
		route("DELETE", "/place-closures/{placeClosureId}", manage, endpoint.Do(closure, s.RemoveClosure)),

		route("GET", "/societies/{societyId}/place-waiting", view, endpoint.Get(society, s.Waiting)),
		route("POST", "/places/{placeId}/waiting", book, endpoint.Create(place, s.Wait)),
		route("DELETE", "/place-waiting/{placeWaitingId}", book, endpoint.Do(wait, s.StopWaiting)),

		route("GET", "/societies/{societyId}/place-bookings", view, s.getBookings(society)),
		route("POST", "/places/{placeId}/bookings", book, endpoint.CreateOnce(place, s.Book)),
		route("GET", "/place-bookings/{placeBookingId}", view, endpoint.Get(booking, s.Booking)),
		route("POST", "/units/{unitId}/place-bookings/cancel", approve, endpoint.Act(unit, s.CancelTogether)),
		route("POST", "/place-bookings/{placeBookingId}/approve", approve, endpoint.Do(booking, s.Approve)),
		route("POST", "/place-bookings/{placeBookingId}/decline", approve, endpoint.Act(booking, s.Decline)),
		route("POST", "/place-bookings/{placeBookingId}/attendance", approve, endpoint.Act(booking, s.MarkAttendance)),
		route("GET", "/societies/{societyId}/place-pauses", view, endpoint.Get(society, s.Pauses)),
		route("POST", "/place-pauses/{placePauseId}/lift", approve, endpoint.Act(pause, s.LiftPause)),
		route("GET", "/gates/{gateId}/place-bookings", authorization.PlaceCheckIn, endpoint.Get(gate, s.ExpectedAtGate)),
		route("POST", "/gates/{gateId}/place-attendance", authorization.PlaceCheckIn, endpoint.Act(gate, s.MarkAtGate)),
		// Residents and the office may do this by different permissions, which the service checks.
		route("POST", "/place-bookings/{placeBookingId}/cancel", view, endpoint.Act(booking, s.Cancel)),
	}
}

// inSociety runs fn once the principal may do something with all places of a society.
func (s *Service) inSociety(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.PlatformSociety) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, id)
		if err != nil {
			return err
		}
		if err := p.Require(permission, tenancy.At(society)); err != nil {
			return err
		}
		return fn(q, society)
	})
}

func at(tenantID, societyID uuid.UUID, owners ...uuid.UUID) authorization.Resource {
	return authorization.Resource{TenantID: tenantID, SocietyID: societyID, Owners: owners}
}

// hide turns a refusal into "not found" for someone who may not even see the record.
func hide(p *authorization.Principal, err error, view string, r authorization.Resource, what string) error {
	if errors.Is(err, apperr.Forbidden("")) && !p.Holds(view, r) {
		return apperr.NotFound(what)
	}
	return err
}

func loadPlace(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.AmenityPlace, dbgen.PlatformSociety, error) {
	x, err := q.GetPlace(ctx, id)
	if err := accounting.Found(err, "place"); err != nil {
		return x, dbgen.PlatformSociety{}, err
	}
	society, err := tenancy.LoadSociety(ctx, q, p, x.SocietyID)
	if err != nil {
		return x, society, apperr.NotFound("place")
	}
	r := tenancy.At(society)
	return x, society, hide(p, p.Require(permission, r), authorization.PlaceView, r, "place")
}

// inPlace runs fn once the principal may use the permission for a place.
func (s *Service) inPlace(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.PlatformSociety, dbgen.AmenityPlace) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		x, society, err := loadPlace(ctx, q, p, id, permission)
		if err != nil {
			return err
		}
		return fn(q, society, x)
	})
}

func record(ctx context.Context, q *dbgen.Queries, by *uuid.UUID, tenantID, societyID uuid.UUID, action, kind string, id uuid.UUID, target string, meta map[string]any) error {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["target"] = target
	return audit.Record(ctx, q, audit.Event{
		TenantID: &tenantID, SocietyID: &societyID, ActorID: by, Action: "amenity." + action,
		ResourceType: kind, ResourceID: &id, Outcome: audit.Success, Metadata: meta,
	})
}

func dayAt(t time.Time, loc *time.Location) pgtype.Date { return accounting.Day(t.In(loc)) }

// midnight is the start of a day at the society, or of one so many days later.
func midnight(day pgtype.Date, plus int, loc *time.Location) time.Time {
	y, m, d := day.Time.Date()
	return time.Date(y, m, d+plus, 0, 0, 0, 0, loc)
}

func amount(v *validate.Validator, field string, minor int64) {
	v.Check(minor >= 0 && minor <= accounting.MaxAmount/1000, field, "Enter an amount of zero or more.")
}

func within[T int16 | int32](v *validate.Validator, field string, n, from, until T, message string) {
	v.Check(n >= from && n <= until, field, message)
}

func ptr[T any](v T) *T { return &v }

// Settings hold for all places of a society.
type Settings struct {
	BlockLateDues  bool  `json:"block_late_dues"`
	BlockAfterDays int16 `json:"block_after_days"`
	PauseRule
	Version int32 `json:"version"`
	// Income lists what the price of a place can count as. It is empty without a book.
	Income []Income `json:"income"`
	// Holidays are those of the helpdesk that are still to come, to close a place on the same days.
	Holidays []Holiday `json:"holidays"`
}

type Holiday struct {
	Day  pgtype.Date `json:"day"`
	Name string      `json:"name"`
}

type Income struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

func loadSettings(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID) (Settings, error) {
	r, err := q.GetPlaceSettings(ctx, societyID)
	if database.IsNoRows(err) {
		return Settings{BlockAfterDays: 15, PauseRule: PauseRule{false, 3, 60, 14}, Income: []Income{}, Holidays: []Holiday{}}, nil
	}
	return Settings{r.BlockLateDues, r.BlockAfterDays, PauseRule{r.PauseSince != nil, r.PauseAfter, r.PauseWithinDays, r.PauseDays}, r.Version, []Income{}, []Holiday{}}, err
}

func (s *Service) Settings(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out Settings, err error) {
	err = s.inSociety(ctx, p, societyID, authorization.PlaceManage, func(q *dbgen.Queries, society dbgen.PlatformSociety) error {
		if out, err = loadSettings(ctx, q, societyID); err != nil {
			return err
		}
		rows, err := q.ListPlaceIncome(ctx, societyID)
		out.Income = httpx.Convert(rows, func(r dbgen.ListPlaceIncomeRow) Income { return Income{r.ID, r.Name} })
		if err != nil {
			return err
		}
		loc, err := time.LoadLocation(society.Timezone)
		if err != nil {
			return err
		}
		days, err := q.ListHolidays(ctx, societyID)
		for _, h := range days {
			if !h.Day.Time.Before(dayAt(time.Now(), loc).Time) {
				out.Holidays = append(out.Holidays, Holiday(h))
			}
		}
		return err
	})
	return out, err
}

type SettingsChange struct {
	BlockLateDues  bool  `json:"block_late_dues"`
	BlockAfterDays int16 `json:"block_after_days"`
	PauseRule
	Version int32 `json:"version"`
}

func (s *Service) SetSettings(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in SettingsChange) error {
	return s.inSociety(ctx, p, societyID, authorization.PlaceManage, func(q *dbgen.Queries, society dbgen.PlatformSociety) error {
		var v validate.Validator
		within(&v, "block_after_days", in.BlockAfterDays, 0, 365, "Enter a number from 0 to 365.")
		in.check(&v)
		if err := v.Err(); err != nil {
			return err
		}
		if err := accounting.One(q.SavePlaceSettings(ctx, dbgen.SavePlaceSettingsParams{
			TenantID: society.TenantID, SocietyID: societyID, BlockLateDues: in.BlockLateDues, BlockAfterDays: in.BlockAfterDays,
			PauseOn: in.PauseOn, PauseAfter: in.PauseAfter, PauseWithinDays: in.PauseWithinDays, PauseDays: in.PauseDays, Version: in.Version,
		})); err != nil {
			return err
		}
		return record(ctx, q, &p.UserID, society.TenantID, societyID, "settings.update", "society", societyID, society.Name,
			map[string]any{
				"block_late_dues": in.BlockLateDues, "block_after_days": in.BlockAfterDays, "pause_on": in.PauseOn,
				"pause_after": in.PauseAfter, "pause_within_days": in.PauseWithinDays, "pause_days": in.PauseDays,
			})
	})
}
