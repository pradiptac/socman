package club

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

const maxDates = 100

type EventFacts struct {
	Kind        string  `json:"kind"`
	Title       string  `json:"title"`
	Description *string `json:"description"`
	LedBy       *string `json:"led_by"`
	// Place is written out, unless ResourceID names a court or room, which is then taken for these times.
	Place      *string    `json:"place"`
	ResourceID *uuid.UUID `json:"resource_id"`
	Capacity   int16      `json:"capacity"`
	// The price is for each member, each time.
	PriceMinor    int64 `json:"price_minor"`
	GuestFeeMinor int64 `json:"guest_fee_minor"`
	MaxGuests     int16 `json:"max_guests"`
}

type EventItem struct {
	ID uuid.UUID `json:"id"`
	EventFacts
	Status string `json:"status"`
	// The next date, and how many places are left then.
	NextAt   *time.Time `json:"next_at"`
	NextFree *int32     `json:"next_free"`
}

func facts(e dbgen.ClubEvent, facility, resource *string) EventFacts {
	place := e.Place
	if resource != nil {
		place = ptr(what(nil, facility, resource))
	}
	return EventFacts{e.Kind, e.Title, e.Description, e.LedBy, place, e.ResourceID, e.Capacity, e.PriceMinor, e.GuestFeeMinor, e.MaxGuests}
}

func (s *Service) getEvents(rec endpoint.Record) httpx.HandlerFunc {
	return asked(rec, func(r *http.Request, p *authorization.Principal, id uuid.UUID) (out []EventItem, err error) {
		ctx := r.Context()
		err = s.within(ctx, p, id, authorization.ClubView, func(q *dbgen.Queries, _ dbgen.ClubClub) error {
			rows, err := q.ListClubEvents(ctx, dbgen.ListClubEventsParams{ClubID: id, Past: r.URL.Query().Get("past") == "true"})
			out = httpx.Convert(rows, func(e dbgen.ListClubEventsRow) EventItem {
				x := EventItem{ID: e.ClubEvent.ID, EventFacts: facts(e.ClubEvent, e.FacilityName, e.ResourceName), Status: e.ClubEvent.Status}
				if e.HasNext {
					x.NextAt, x.NextFree = &e.NextAt, &e.NextFree
				}
				return x
			})
			return err
		})
		return out, err
	})
}

// Date is one time at which an event or class takes place.
type Date struct {
	ID       uuid.UUID `json:"id"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
	Capacity int16     `json:"capacity"`
	Free     int16     `json:"free"`
	Waiting  int64     `json:"waiting"`
	// Arrived is how many people came.
	Arrived int64   `json:"arrived"`
	Status  string  `json:"status"`
	Reason  *string `json:"reason"`
}

type Event struct {
	ID       uuid.UUID `json:"id"`
	ClubID   uuid.UUID `json:"club_id"`
	ClubName string    `json:"club_name"`
	Currency string    `json:"currency"`
	EventFacts
	Status  string   `json:"status"`
	Dates   []Date   `json:"dates"`
	Version int32    `json:"version"`
	Can     []string `json:"can"`
}

func loadEvent(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetClubEventRow, dbgen.ClubClub, error) {
	e, err := q.GetClubEvent(ctx, id)
	if err := accounting.Found(err, "event"); err != nil {
		return e, dbgen.ClubClub{}, err
	}
	c, err := reach(ctx, q, p, e.ClubEvent.ClubID, permission, authorization.ClubView, "event")
	return e, c, err
}

func (s *Service) Event(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Event, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		e, c, err := loadEvent(ctx, q, p, id, authorization.ClubView)
		if err != nil {
			return err
		}
		society, err := q.GetSociety(ctx, c.SocietyID)
		if err != nil {
			return err
		}
		out = Event{
			ID: id, ClubID: c.ID, ClubName: c.Name, Currency: society.Currency, EventFacts: facts(e.ClubEvent, e.FacilityName, e.ResourceName),
			Status: e.ClubEvent.Status, Version: e.ClubEvent.Version, Can: can(p, c),
		}
		rows, err := q.ListSessionsOfEvent(ctx, &id)
		out.Dates = httpx.Convert(rows, func(x dbgen.ListSessionsOfEventRow) Date {
			return Date{x.ID, x.StartsAt, x.EndsAt, x.Capacity, x.Capacity - x.Taken, x.Waiting, x.Arrived, x.Status, x.Reason}
		})
		return err
	})
	return out, err
}

// Dates are one time, and the same time in the weeks after it.
type Dates struct {
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
	Weeks    int       `json:"weeks"`
}

type NewEvent struct {
	EventFacts
	Dates
}

func (in *EventFacts) check(v *validate.Validator) {
	in.Title = strings.TrimSpace(in.Title)
	in.Description, in.LedBy, in.Place = validate.Clean(in.Description), validate.Clean(in.LedBy), validate.Clean(in.Place)
	v.OneOf("kind", in.Kind, "event", "class")
	v.Text("title", in.Title, 120)
	v.Optional("description", in.Description, 2000)
	v.Optional("led_by", in.LedBy, 120)
	v.Optional("place", in.Place, 120)
	v.Check(in.Capacity >= 1 && in.Capacity <= 5000, "capacity", "Enter a number from 1 to 5000.")
	amount(v, "price_minor", in.PriceMinor)
	amount(v, "guest_fee_minor", in.GuestFeeMinor)
	v.Check(in.MaxGuests >= 0 && in.MaxGuests <= 100, "max_guests", "Enter a number from 0 to 100.")
}

func (in Dates) check(v *validate.Validator) {
	v.Check(in.StartsAt.After(time.Now()) && in.StartsAt.Before(time.Now().AddDate(2, 0, 0)), "starts_at", "Choose a time that is still to come.")
	v.Check(in.EndsAt.After(in.StartsAt), "ends_at", "This has to be after the start.")
	v.Check(in.EndsAt.Sub(in.StartsAt) <= 7*24*time.Hour, "ends_at", "This is too long.")
	v.Check(in.Weeks >= 1 && in.Weeks <= 52, "weeks", "Enter a number from 1 to 52.")
}

// plan adds the dates of an event. A court or room is taken for them, so nothing may be booked there yet.
func plan(ctx context.Context, q *dbgen.Queries, c dbgen.ClubClub, e dbgen.ClubEvent, in Dates) error {
	_, loc, err := zone(ctx, q, c)
	if err != nil {
		return err
	}
	if e.ResourceID != nil {
		r, err := q.LockResource(ctx, dbgen.LockResourceParams{ID: *e.ResourceID, ClubID: c.ID})
		if database.IsNoRows(err) {
			return accounting.Field("resource_id", "Choose a place from the list.")
		}
		if err != nil {
			return err
		}
		if e.Capacity > r.Capacity {
			return accounting.Field("capacity", fmt.Sprintf("%s is for at most %d.", what(nil, &r.FacilityName, &r.Name), r.Capacity))
		}
	}
	for week := range in.Weeks {
		// The clock shows the same time every week.
		from, until := in.StartsAt.In(loc).AddDate(0, 0, 7*week), in.EndsAt.In(loc).AddDate(0, 0, 7*week)
		_, err := q.AddSession(ctx, dbgen.AddSessionParams{
			TenantID: c.TenantID, SocietyID: c.SocietyID, ClubID: c.ID, ResourceID: e.ResourceID, EventID: &e.ID,
			StartsAt: from, EndsAt: until, Capacity: e.Capacity,
		})
		if database.Violated(err) == "sessions_do_not_overlap" {
			return apperr.Conflict("TIME_TAKEN", fmt.Sprintf("Something is already booked there on %s. Choose another time or place.", from.Format("2 January, 15:04")))
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) AddEvent(ctx context.Context, p *authorization.Principal, clubID uuid.UUID, in NewEvent, key string) (id uuid.UUID, err error) {
	err = s.within(ctx, p, clubID, authorization.ClubManage, func(q *dbgen.Queries, c dbgen.ClubClub) error {
		id, err = accounting.Once(ctx, q, p, "club.event.create", key, []any{clubID, in}, func() (uuid.UUID, error) {
			if err := running(c); err != nil {
				return uuid.Nil, err
			}
			var v validate.Validator
			in.EventFacts.check(&v)
			in.Dates.check(&v)
			if err := v.Err(); err != nil {
				return uuid.Nil, err
			}
			if in.ResourceID != nil {
				if _, err := q.LockResource(ctx, dbgen.LockResourceParams{ID: *in.ResourceID, ClubID: c.ID}); database.IsNoRows(err) {
					return uuid.Nil, accounting.Field("resource_id", "Choose a place from the list.")
				} else if err != nil {
					return uuid.Nil, err
				}
				in.Place = nil
			}
			e, err := q.CreateClubEvent(ctx, dbgen.CreateClubEventParams{
				TenantID: c.TenantID, SocietyID: c.SocietyID, ClubID: c.ID, Kind: in.Kind, Title: in.Title, Description: in.Description,
				LedBy: in.LedBy, Place: in.Place, ResourceID: in.ResourceID, Capacity: in.Capacity, PriceMinor: in.PriceMinor,
				GuestFeeMinor: in.GuestFeeMinor, MaxGuests: in.MaxGuests, CreatedBy: p.UserID,
			})
			if err != nil {
				return uuid.Nil, err
			}
			if err := plan(ctx, q, c, e, in.Dates); err != nil {
				return uuid.Nil, err
			}
			return e.ID, record(ctx, q, p.UserID, c, "event.create", "club_event", e.ID, e.Title, map[string]any{"starts_at": in.StartsAt, "weeks": in.Weeks})
		})
		return err
	})
	return id, err
}

type EventChange struct {
	Title       string  `json:"title"`
	Description *string `json:"description"`
	LedBy       *string `json:"led_by"`
	Place       *string `json:"place"`
	Version     int32   `json:"version"`
}

// UpdateEvent changes what is said about an event. Its price and places stay, because people booked them.
func (s *Service) UpdateEvent(ctx context.Context, p *authorization.Principal, id uuid.UUID, in EventChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, c, err := loadEvent(ctx, q, p, id, authorization.ClubManage)
		if err != nil {
			return err
		}
		as := facts(r.ClubEvent, nil, nil)
		as.Title, as.Description, as.LedBy, as.Place = in.Title, in.Description, in.LedBy, in.Place
		var v validate.Validator
		as.check(&v)
		if err := v.Err(); err != nil {
			return err
		}
		if as.ResourceID != nil {
			as.Place = nil
		}
		if err := accounting.One(q.UpdateClubEvent(ctx, dbgen.UpdateClubEventParams{
			Title: as.Title, Description: as.Description, LedBy: as.LedBy, Place: as.Place, ID: id, Version: in.Version,
		})); err != nil {
			return err
		}
		return record(ctx, q, p.UserID, c, "event.update", "club_event", id, as.Title, nil)
	})
}

func (s *Service) AddDates(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Dates) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, c, err := loadEvent(ctx, q, p, id, authorization.ClubManage)
		if err != nil {
			return err
		}
		if r.ClubEvent.Status != active {
			return apperr.Conflict("CANCELLED", "The club has cancelled this.")
		}
		var v validate.Validator
		in.check(&v)
		if err := v.Err(); err != nil {
			return err
		}
		there, err := q.ListSessionsOfEvent(ctx, &id)
		if err != nil {
			return err
		}
		if len(there)+in.Weeks > maxDates {
			return accounting.Field("weeks", fmt.Sprintf("An event can have at most %d dates.", maxDates))
		}
		if err := plan(ctx, q, c, r.ClubEvent, in); err != nil {
			return err
		}
		return record(ctx, q, p.UserID, c, "event.add_dates", "club_event", id, r.ClubEvent.Title, map[string]any{"starts_at": in.StartsAt, "weeks": in.Weeks})
	})
}

// CancelEvent cancels every date that is still to come. Everyone gets everything back.
func (s *Service) CancelEvent(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, c, err := loadEvent(ctx, q, p, id, authorization.ClubManage)
		if err != nil {
			return err
		}
		if err := in.Check(); err != nil {
			return err
		}
		n, err := q.CancelClubEvent(ctx, id)
		if err := moved(n, err, "This was already cancelled."); err != nil {
			return err
		}
		dates, err := q.ListFutureSessions(ctx, dbgen.ListFutureSessionsParams{EventID: &id})
		if err != nil {
			return err
		}
		bookings, err := s.cancelSessions(ctx, q, p, c, dates, in.Reason)
		if err != nil {
			return err
		}
		return record(ctx, q, p.UserID, c, "event.cancel", "club_event", id, r.ClubEvent.Title, map[string]any{"reason": in.Reason, "cancelled_bookings": bookings})
	})
}

// CancelDate cancels one date of an event or class.
func (s *Service) CancelDate(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		x, err := q.GetSession(ctx, id)
		if err == nil && x.EventID == nil {
			err = apperr.NotFound("date")
		}
		if err := accounting.Found(err, "date"); err != nil {
			return err
		}
		r, c, err := loadEvent(ctx, q, p, *x.EventID, authorization.ClubManage)
		if err != nil {
			return err
		}
		if err := in.Check(); err != nil {
			return err
		}
		if x, err = q.LockSession(ctx, id); err != nil {
			return err
		}
		if x.Status != open || !x.EndsAt.After(time.Now()) {
			return apperr.Conflict("INVALID_TRANSITION", "This date has passed or was cancelled.")
		}
		bookings, err := s.cancelSessions(ctx, q, p, c, []uuid.UUID{id}, in.Reason)
		if err != nil {
			return err
		}
		return record(ctx, q, p.UserID, c, "event.cancel_date", "club_event", r.ClubEvent.ID, r.ClubEvent.Title, map[string]any{
			"starts_at": x.StartsAt, "reason": in.Reason, "cancelled_bookings": bookings,
		})
	})
}
