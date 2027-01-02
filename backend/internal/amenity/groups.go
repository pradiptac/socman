package amenity

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// Group is a set of places that are alike, such as two tennis courts.
type Group struct {
	ID uuid.UUID `json:"id"`
	NewGroup
	Version int32 `json:"version"`
}

type NewGroup struct {
	Name string `json:"name"`
	// MaxPerMonth is how often a home can book them in a month, all counted together.
	MaxPerMonth int16 `json:"max_per_month"`
}

func (in *NewGroup) check() error {
	in.Name = strings.TrimSpace(in.Name)
	var v validate.Validator
	v.Text("name", in.Name, 80)
	within(&v, "max_per_month", in.MaxPerMonth, 1, 100, "Enter a number from 1 to 100.")
	return v.Err()
}

func explainGroup(err error) error {
	if database.Violated(err) == "place_groups_one_per_name" {
		return accounting.Field("name", "Another group has this name.")
	}
	return err
}

func (s *Service) AddGroup(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewGroup) (id uuid.UUID, err error) {
	err = s.inSociety(ctx, p, societyID, authorization.PlaceManage, func(q *dbgen.Queries, society dbgen.PlatformSociety) error {
		if err := in.check(); err != nil {
			return err
		}
		if id, err = q.CreatePlaceGroup(ctx, dbgen.CreatePlaceGroupParams{TenantID: society.TenantID, SocietyID: societyID, Name: in.Name, MaxPerMonth: in.MaxPerMonth}); err != nil {
			return explainGroup(err)
		}
		return record(ctx, q, &p.UserID, society.TenantID, societyID, "group.create", "place_group", id, in.Name, map[string]any{"max_per_month": in.MaxPerMonth})
	})
	return id, err
}

func (s *Service) inGroup(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, dbgen.AmenityPlaceGroup) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		g, err := q.GetPlaceGroup(ctx, id)
		if err := accounting.Found(err, "group"); err != nil {
			return err
		}
		society, err := tenancy.LoadSociety(ctx, q, p, g.SocietyID)
		if err != nil {
			return apperr.NotFound("group")
		}
		r := tenancy.At(society)
		if err := p.Require(authorization.PlaceManage, r); err != nil {
			return hide(p, err, authorization.PlaceView, r, "group")
		}
		return fn(q, g)
	})
}

type GroupChange struct {
	NewGroup
	Version int32 `json:"version"`
}

func (s *Service) UpdateGroup(ctx context.Context, p *authorization.Principal, id uuid.UUID, in GroupChange) error {
	return s.inGroup(ctx, p, id, func(q *dbgen.Queries, g dbgen.AmenityPlaceGroup) error {
		if err := in.check(); err != nil {
			return err
		}
		// Whoever books locks the place first and then the group.
		places, err := q.LockPlacesOfGroup(ctx, id)
		if err != nil {
			return err
		}
		n, err := q.UpdatePlaceGroup(ctx, dbgen.UpdatePlaceGroupParams{Name: in.Name, MaxPerMonth: in.MaxPerMonth, ID: id, Version: in.Version})
		if err := accounting.One(n, explainGroup(err)); err != nil {
			return err
		}
		if err := offerAt(ctx, q, places); err != nil {
			return err
		}
		return record(ctx, q, &p.UserID, g.TenantID, g.SocietyID, "group.update", "place_group", id, in.Name, map[string]any{"max_per_month": in.MaxPerMonth})
	})
}

// offerAt is for when a home may have more than before.
func offerAt(ctx context.Context, q *dbgen.Queries, places []uuid.UUID) error {
	for _, id := range places {
		if err := offerFree(ctx, q, id); err != nil {
			return err
		}
	}
	return nil
}

// RemoveGroup leaves its places, which then only have a limit of their own.
func (s *Service) RemoveGroup(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.inGroup(ctx, p, id, func(q *dbgen.Queries, g dbgen.AmenityPlaceGroup) error {
		places, err := q.LockPlacesOfGroup(ctx, id)
		if err != nil {
			return err
		}
		if err := q.LeavePlaceGroup(ctx, id); err != nil {
			return err
		}
		if err := q.DeletePlaceGroup(ctx, id); err != nil {
			return err
		}
		if err := offerAt(ctx, q, places); err != nil {
			return err
		}
		return record(ctx, q, &p.UserID, g.TenantID, g.SocietyID, "group.delete", "place_group", id, g.Name, nil)
	})
}

// group checks that the group of a place is one of the same society.
func (in *Rules) group(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID) error {
	if in.GroupID == nil {
		return nil
	}
	g, err := q.GetPlaceGroup(ctx, *in.GroupID)
	if database.IsNoRows(err) || err == nil && g.SocietyID != societyID {
		return accounting.Field("group_id", "Choose a group from the list.")
	}
	return err
}

type NewHolidays struct {
	Days []Holiday `json:"days"`
	// CancelBookings has to be true when something is booked on these days.
	CancelBookings bool `json:"cancel_bookings"`
}

// AddHolidays closes a place for whole days. Days for which it is closed in the same way are left as they are.
func (s *Service) AddHolidays(ctx context.Context, p *authorization.Principal, placeID uuid.UUID, in NewHolidays) error {
	return s.inPlace(ctx, p, placeID, authorization.PlaceManage, func(q *dbgen.Queries, society dbgen.PlatformSociety, x dbgen.AmenityPlace) error {
		loc, err := time.LoadLocation(society.Timezone)
		if err != nil {
			return err
		}
		today := dayAt(time.Now(), loc)
		var v validate.Validator
		v.Check(len(in.Days) > 0 && len(in.Days) <= 100, "days", "Enter from 1 to 100 days.")
		seen := map[time.Time]bool{}
		for i := range in.Days {
			h := &in.Days[i]
			h.Name = strings.TrimSpace(h.Name)
			v.Date("days", h.Day)
			v.Text("days", h.Name, 80)
			v.Check(!h.Day.Time.Before(today.Time) && h.Day.Time.Before(today.Time.AddDate(3, 0, 0)), "days", "Choose days that are still to come.")
			v.Check(!seen[h.Day.Time], "days", "Enter each day once.")
			seen[h.Day.Time] = true
		}
		if err := v.Err(); err != nil {
			return err
		}
		if _, err := q.LockPlace(ctx, placeID); err != nil {
			return err
		}
		d, err := detailsOf(ctx, q, x, society.Timezone, time.Now())
		if err != nil {
			return err
		}
		type day struct {
			NewClosure
			bookings []uuid.UUID
		}
		var days []day
		booked := 0
		for _, h := range in.Days {
			c := day{NewClosure: NewClosure{StartsAt: midnight(h.Day, 0, loc), EndsAt: midnight(h.Day, 1, loc), Reason: h.Name}}
			if slices.ContainsFunc(d.closures, func(o dbgen.AmenityClosure) bool { return o.StartsAt.Equal(c.StartsAt) && o.EndsAt.Equal(c.EndsAt) }) {
				continue
			}
			if c.bookings, err = q.ListPlaceBookingsBetween(ctx, dbgen.ListPlaceBookingsBetweenParams{PlaceID: placeID, FromTime: c.StartsAt, UntilTime: c.EndsAt}); err != nil {
				return err
			}
			booked += len(c.bookings)
			days = append(days, c)
		}
		if booked > 0 && !in.CancelBookings {
			return apperr.Conflict("BOOKED_TIMES", fmt.Sprintf("Bookings in this time: %d. Confirm that they are cancelled.", booked))
		}
		for _, c := range days {
			if _, err := closeFor(ctx, q, p, society, placeID, c.NewClosure, c.bookings); err != nil {
				return err
			}
		}
		if err := offerFree(ctx, q, placeID); err != nil {
			return err
		}
		return record(ctx, q, &p.UserID, society.TenantID, society.ID, "place.holidays", "place", placeID, x.Name, map[string]any{"days": in.Days, "added": len(days), "cancelled_bookings": booked})
	})
}
