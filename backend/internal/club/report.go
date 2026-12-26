package club

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
)

type StateCount struct {
	State string `json:"state"`
	Count int64  `json:"count"`
}

type FacilityUse struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Bookings  int64     `json:"bookings"`
	Cancelled int64     `json:"cancelled"`
	// Missed is how many bookings nobody came to.
	Missed int64 `json:"missed"`
	// Taken of Offered places were booked. A court counts as all its places when it is booked as a whole.
	Taken   int64 `json:"taken"`
	Offered int64 `json:"offered"`
}

type EventUse struct {
	ID        uuid.UUID `json:"id"`
	Title     string    `json:"title"`
	Kind      string    `json:"kind"`
	Times     int64     `json:"times"`
	Offered   int64     `json:"offered"`
	Taken     int64     `json:"taken"`
	Cancelled int64     `json:"cancelled"`
	Arrived   int64     `json:"arrived"`
}

type Income struct {
	Kind        string `json:"kind"`
	AmountMinor int64  `json:"amount_minor"`
}

type Report struct {
	From        pgtype.Date   `json:"from"`
	Until       pgtype.Date   `json:"until"`
	Currency    string        `json:"currency"`
	Memberships []StateCount  `json:"memberships"`
	Late        int64         `json:"late"`
	Facilities  []FacilityUse `json:"facilities"`
	Events      []EventUse    `json:"events"`
	// Income is null for someone who may not see the accounts of the club.
	Income []Income `json:"income"`
}

func (s *Service) getReport(rec endpoint.Record) httpx.HandlerFunc {
	return asked(rec, func(r *http.Request, p *authorization.Principal, id uuid.UUID) (out Report, err error) {
		ctx := r.Context()
		err = s.within(ctx, p, id, authorization.ClubMembershipView, func(q *dbgen.Queries, c dbgen.ClubClub) error {
			if err := p.Require(authorization.BookingView, at(c)); err != nil {
				return err
			}
			society, loc, err := zone(ctx, q, c)
			if err != nil {
				return err
			}
			today := dayAt(time.Now(), loc)
			if out.From, err = day(r, "from", accounting.Day(today.Time.AddDate(0, 0, 1-today.Time.Day()))); err != nil {
				return err
			}
			if out.Until, err = day(r, "until", today); err != nil {
				return err
			}
			if out.Until.Time.Before(out.From.Time) || out.Until.Time.After(out.From.Time.AddDate(1, 0, 0)) {
				return apperr.BadRequest("Choose at most one year, with the first day first.")
			}
			out.Currency = society.Currency
			y, m, d := out.From.Time.Date()
			from := time.Date(y, m, d, 0, 0, 0, 0, loc)
			y, m, d = out.Until.Time.Date()
			until := time.Date(y, m, d+1, 0, 0, 0, 0, loc)

			states, err := q.ClubMemberCounts(ctx, id)
			if err != nil {
				return err
			}
			out.Memberships = httpx.Convert(states, func(x dbgen.ClubMemberCountsRow) StateCount {
				out.Late += x.Late
				return StateCount{x.State, x.Memberships}
			})
			if out.Facilities, err = FacilitiesUsed(ctx, q, id, out.From, out.Until, loc); err != nil {
				return err
			}
			events, err := q.ClubEventUse(ctx, dbgen.ClubEventUseParams{ClubID: id, FromTime: from, UntilTime: until})
			if err != nil {
				return err
			}
			out.Events = httpx.Convert(events, func(e dbgen.ClubEventUseRow) EventUse {
				return EventUse{e.ID, e.Title, e.Kind, e.Times, e.Offered, e.Taken, e.Cancelled, e.Arrived}
			})
			if !p.Holds(authorization.ClubAccountingView, at(c)) {
				return nil
			}
			income, err := q.ClubIncome(ctx, dbgen.ClubIncomeParams{ClubID: id, FromDay: out.From, UntilDay: out.Until})
			out.Income = httpx.Convert(income, func(x dbgen.ClubIncomeRow) Income { return Income{x.Kind, x.AmountMinor} })
			return err
		})
		return out, err
	})
}

// FacilitiesUsed compares what was booked with what could have been, given the opening hours of today.
func FacilitiesUsed(ctx context.Context, q *dbgen.Queries, clubID uuid.UUID, first, last pgtype.Date, loc *time.Location) ([]FacilityUse, error) {
	y, m, d := first.Time.Date()
	from := time.Date(y, m, d, 0, 0, 0, 0, loc)
	y, m, d = last.Time.Date()
	until := time.Date(y, m, d+1, 0, 0, 0, 0, loc)
	rows, err := q.ListFacilities(ctx, clubID)
	if err != nil {
		return nil, err
	}
	used, err := q.ClubFacilityUse(ctx, dbgen.ClubFacilityUseParams{ClubID: clubID, FromTime: from, UntilTime: until})
	if err != nil {
		return nil, err
	}
	resources, err := q.ListResourcesOfClub(ctx, clubID)
	if err != nil {
		return nil, err
	}
	hours, err := q.ListHoursOfClub(ctx, clubID)
	if err != nil {
		return nil, err
	}
	closures, err := q.ListClosuresOfClub(ctx, dbgen.ListClosuresOfClubParams{ClubID: clubID, FromTime: from, UntilTime: until})
	if err != nil {
		return nil, err
	}
	out := make([]FacilityUse, len(rows))
	for i, f := range rows {
		out[i] = FacilityUse{ID: f.ID, Name: f.Name}
		for _, u := range used {
			if u.ID == f.ID {
				out[i] = FacilityUse{f.ID, f.Name, u.Bookings, u.Cancelled, u.Missed, u.Places, 0}
			}
		}
		var capacity int64
		for _, x := range resources {
			if x.FacilityID == f.ID && x.Status == active {
				capacity += int64(x.Capacity)
			}
		}
		open := only(hours, func(h dbgen.ClubHour) bool { return h.FacilityID == f.ID })
		shut := only(closures, func(c dbgen.ClubClosure) bool { return c.FacilityID == f.ID })
		for on := first; !on.Time.After(last.Time); on.Time = on.Time.AddDate(0, 0, 1) {
			for _, x := range slotsOf(on, loc, open, f.SlotMinutes) {
				if closed(x, shut) == nil {
					out[i].Offered += capacity
				}
			}
		}
	}
	return out, nil
}

func only[T any](list []T, keep func(T) bool) []T {
	var out []T
	for _, x := range list {
		if keep(x) {
			out = append(out, x)
		}
	}
	return out
}
