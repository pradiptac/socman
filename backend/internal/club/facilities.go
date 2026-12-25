package club

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

const restaurant = "restaurant"

var facilityKinds = []string{"sport", "pool", "gym", "room", restaurant, "other"}

// Resource is what is booked: a court, a table, or a whole pool.
type Resource struct {
	// ID is null for a new one.
	ID       *uuid.UUID `json:"id"`
	Name     string     `json:"name"`
	Capacity int16      `json:"capacity"`
	Status   string     `json:"status"`
}

// Hours are one stretch in which a facility is open, in minutes after midnight. Weekday 0 is Sunday.
type Hours struct {
	Weekday int16 `json:"weekday"`
	Opens   int16 `json:"opens"`
	Closes  int16 `json:"closes"`
}

type Closure struct {
	ID       uuid.UUID `json:"id"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
	Reason   string    `json:"reason"`
}

// FacilityRules are what a club decides about one facility.
type FacilityRules struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	SlotMinutes int16   `json:"slot_minutes"`
	// Whole is true where one booking takes the whole court or table.
	Whole         bool   `json:"whole"`
	PriceMinor    int64  `json:"price_minor"`
	GuestFeeMinor int64  `json:"guest_fee_minor"`
	MaxGuests     int16  `json:"max_guests"`
	BookAheadDays int16  `json:"book_ahead_days"`
	MaxOpen       *int16 `json:"max_open"`
}

type Facility struct {
	ID   uuid.UUID `json:"id"`
	Kind string    `json:"kind"`
	FacilityRules
	Status    string     `json:"status"`
	Resources []Resource `json:"resources"`
	Hours     []Hours    `json:"hours"`
	Closures  []Closure  `json:"closures"`
	Version   int32      `json:"version"`
}

func (s *Service) Facilities(ctx context.Context, p *authorization.Principal, clubID uuid.UUID) (out []Facility, err error) {
	err = s.within(ctx, p, clubID, authorization.ClubView, func(q *dbgen.Queries, _ dbgen.ClubClub) error {
		rows, err := q.ListFacilities(ctx, clubID)
		if err != nil {
			return err
		}
		resources, err := q.ListResourcesOfClub(ctx, clubID)
		if err != nil {
			return err
		}
		hours, err := q.ListHoursOfClub(ctx, clubID)
		if err != nil {
			return err
		}
		closures, err := q.ListClosuresOfClub(ctx, dbgen.ListClosuresOfClubParams{ClubID: clubID, FromTime: time.Now(), UntilTime: farAhead()})
		out = httpx.Convert(rows, func(f dbgen.ClubFacility) Facility {
			x := Facility{
				ID: f.ID, Kind: f.Kind, Status: f.Status, Version: f.Version, Resources: []Resource{}, Hours: []Hours{}, Closures: []Closure{},
				FacilityRules: FacilityRules{f.Name, f.Description, f.SlotMinutes, f.Whole, f.PriceMinor, f.GuestFeeMinor, f.MaxGuests, f.BookAheadDays, f.MaxOpen},
			}
			for _, r := range resources {
				if r.FacilityID == f.ID {
					x.Resources = append(x.Resources, Resource{&r.ID, r.Name, r.Capacity, r.Status})
				}
			}
			for _, h := range hours {
				if h.FacilityID == f.ID {
					x.Hours = append(x.Hours, Hours{h.Weekday, h.Opens, h.Closes})
				}
			}
			for _, c := range closures {
				if c.FacilityID == f.ID {
					x.Closures = append(x.Closures, Closure{c.ID, c.StartsAt, c.EndsAt, c.Reason})
				}
			}
			return x
		})
		return err
	})
	return out, err
}

type NewFacility struct {
	Kind string `json:"kind"`
	FacilityRules
	Resources []Resource `json:"resources"`
	Hours     []Hours    `json:"hours"`
}

func (in *NewFacility) check() error {
	in.Name, in.Description = strings.TrimSpace(in.Name), validate.Clean(in.Description)
	var v validate.Validator
	v.Text("name", in.Name, 80)
	v.Optional("description", in.Description, 1000)
	v.OneOf("kind", in.Kind, facilityKinds...)
	v.Check(in.SlotMinutes >= 15 && in.SlotMinutes <= 1440, "slot_minutes", "Enter a number from 15 to 1440.")
	amount(&v, "price_minor", in.PriceMinor)
	amount(&v, "guest_fee_minor", in.GuestFeeMinor)
	v.Check(in.MaxGuests >= 0 && in.MaxGuests <= 100, "max_guests", "Enter a number from 0 to 100.")
	v.Check(in.BookAheadDays >= 0 && in.BookAheadDays <= 365, "book_ahead_days", "Enter a number from 0 to 365.")
	v.Check(in.MaxOpen == nil || *in.MaxOpen >= 1 && *in.MaxOpen <= 100, "max_open", "Enter a number from 1 to 100, or leave it empty.")
	v.Check(len(in.Resources) > 0 && len(in.Resources) <= 200, "resources", "Add at least one thing that can be booked.")
	names := map[string]bool{}
	for i := range in.Resources {
		r := &in.Resources[i]
		r.Name = strings.TrimSpace(r.Name)
		v.Text("resources", r.Name, 60)
		v.Check(r.Capacity >= 1 && r.Capacity <= 5000, "resources", "Say for how many people each is, from 1 to 5000.")
		v.Check(r.Status == active || r.Status == shut, "resources", "Each is either open or closed.")
		v.Check(!names[strings.ToLower(r.Name)], "resources", "Give each a name of its own.")
		names[strings.ToLower(r.Name)] = true
	}
	v.Check(len(in.Hours) <= 50, "hours", "These are too many opening hours.")
	slices.SortFunc(in.Hours, func(a, b Hours) int { return (int(a.Weekday)-int(b.Weekday))*1440 + int(a.Opens) - int(b.Opens) })
	for i, h := range in.Hours {
		v.Check(h.Weekday >= 0 && h.Weekday <= 6 && h.Opens >= 0 && h.Closes <= 1440 && h.Opens < h.Closes, "hours", "Each day has to open before it closes.")
		v.Check(i == 0 || in.Hours[i-1].Weekday != h.Weekday || in.Hours[i-1].Closes <= h.Opens, "hours", "The opening hours of a day overlap.")
	}
	return v.Err()
}

func explainFacility(err error) error {
	switch database.Violated(err) {
	case "facilities_one_per_name":
		return accounting.Field("name", "Another facility has this name.")
	case "resources_one_per_name":
		return accounting.Field("resources", "Give each a name of its own.")
	}
	return err
}

func (s *Service) AddFacility(ctx context.Context, p *authorization.Principal, clubID uuid.UUID, in NewFacility) (id uuid.UUID, err error) {
	err = s.within(ctx, p, clubID, authorization.ClubManage, func(q *dbgen.Queries, c dbgen.ClubClub) error {
		if err := in.check(); err != nil {
			return err
		}
		f, err := q.CreateFacility(ctx, dbgen.CreateFacilityParams{
			TenantID: c.TenantID, SocietyID: c.SocietyID, ClubID: c.ID, Name: in.Name, Kind: in.Kind, Description: in.Description,
			SlotMinutes: in.SlotMinutes, Whole: in.Whole, PriceMinor: in.PriceMinor, GuestFeeMinor: in.GuestFeeMinor,
			MaxGuests: in.MaxGuests, BookAheadDays: in.BookAheadDays, MaxOpen: in.MaxOpen,
		})
		if err != nil {
			return explainFacility(err)
		}
		id = f.ID
		for _, r := range in.Resources {
			if _, err := q.CreateResource(ctx, dbgen.CreateResourceParams{Name: r.Name, Capacity: r.Capacity, FacilityID: id}); err != nil {
				return explainFacility(err)
			}
		}
		if err := setHours(ctx, q, id, in.Hours); err != nil {
			return err
		}
		return record(ctx, q, p.UserID, c, "facility.create", "club_facility", id, in.Name, map[string]any{"price_minor": in.PriceMinor})
	})
	return id, err
}

func setHours(ctx context.Context, q *dbgen.Queries, id uuid.UUID, hours []Hours) error {
	if err := q.ClearHours(ctx, id); err != nil {
		return err
	}
	for _, h := range hours {
		if err := q.AddHours(ctx, dbgen.AddHoursParams{Weekday: h.Weekday, Opens: h.Opens, Closes: h.Closes, FacilityID: id}); err != nil {
			return err
		}
	}
	return nil
}

func loadFacility(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.ClubFacility, dbgen.ClubClub, error) {
	f, err := q.GetFacility(ctx, id)
	if err := accounting.Found(err, "facility"); err != nil {
		return f, dbgen.ClubClub{}, err
	}
	c, err := reach(ctx, q, p, f.ClubID, permission, authorization.ClubView, "facility")
	return f, c, err
}

// inFacility runs fn once the principal may use the permission in the club of the facility.
func (s *Service) inFacility(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.ClubClub, dbgen.ClubFacility) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		f, c, err := loadFacility(ctx, q, p, id, permission)
		if err != nil {
			return err
		}
		return fn(q, c, f)
	})
}

type FacilityChange struct {
	FacilityRules
	Status    string     `json:"status"`
	Resources []Resource `json:"resources"`
	Hours     []Hours    `json:"hours"`
	Version   int32      `json:"version"`
}

// UpdateFacility counts for bookings from now on. What is booked stays as it is, so nothing that somebody
// has booked can be closed.
func (s *Service) UpdateFacility(ctx context.Context, p *authorization.Principal, id uuid.UUID, in FacilityChange) error {
	return s.inFacility(ctx, p, id, authorization.ClubManage, func(q *dbgen.Queries, c dbgen.ClubClub, f dbgen.ClubFacility) error {
		as := NewFacility{f.Kind, in.FacilityRules, in.Resources, in.Hours}
		if err := as.check(); err != nil {
			return err
		}
		if in.Status != active && in.Status != shut {
			return accounting.Field("status", "Choose one of: active, closed.")
		}
		// Nobody books while this changes.
		if _, err := q.LockResources(ctx, dbgen.LockResourcesParams{FacilityID: id}); err != nil {
			return err
		}
		if err := accounting.One(q.UpdateFacility(ctx, dbgen.UpdateFacilityParams{
			Name: as.Name, Description: as.Description, SlotMinutes: as.SlotMinutes, Whole: as.Whole, PriceMinor: as.PriceMinor,
			GuestFeeMinor: as.GuestFeeMinor, MaxGuests: as.MaxGuests, BookAheadDays: as.BookAheadDays, MaxOpen: as.MaxOpen,
			Status: in.Status, ID: id, Version: in.Version,
		})); err != nil {
			return explainFacility(err)
		}
		have, err := q.ListResources(ctx, id)
		if err != nil {
			return err
		}
		for _, r := range have {
			i := slices.IndexFunc(as.Resources, func(x Resource) bool { return x.ID != nil && *x.ID == r.ID })
			if i < 0 {
				return accounting.Field("resources", r.Name+" is missing. Close it instead of leaving it out.")
			}
			x := as.Resources[i]
			if r.Status == active && (x.Status != active || in.Status != active) {
				booked, err := q.ResourceIsBooked(ctx, &r.ID)
				if err != nil {
					return err
				}
				if booked {
					return apperr.Conflict("STILL_BOOKED", r.Name+" is booked. Close it for those times first, which cancels the bookings.")
				}
			}
			if x.Name == r.Name && x.Capacity == r.Capacity && x.Status == r.Status {
				continue
			}
			if err := accounting.One(q.UpdateResource(ctx, dbgen.UpdateResourceParams{Name: x.Name, Capacity: x.Capacity, Status: x.Status, ID: r.ID, FacilityID: id})); err != nil {
				return explainFacility(err)
			}
		}
		for _, x := range as.Resources {
			if x.ID != nil {
				if !slices.ContainsFunc(have, func(r dbgen.ClubResource) bool { return r.ID == *x.ID }) {
					return accounting.Field("resources", x.Name+" does not belong to this facility.")
				}
				continue
			}
			if _, err := q.CreateResource(ctx, dbgen.CreateResourceParams{Name: x.Name, Capacity: x.Capacity, FacilityID: id}); err != nil {
				return explainFacility(err)
			}
		}
		if err := setHours(ctx, q, id, as.Hours); err != nil {
			return err
		}
		return record(ctx, q, p.UserID, c, "facility.update", "club_facility", id, as.Name, map[string]any{"price_minor": as.PriceMinor, "status": in.Status})
	})
}

// States of a slot, for someone who wants to book it.
const (
	slotFree   = "free"
	slotFull   = "full"
	slotPast   = "past"
	slotClosed = "closed"
)

// Slot is one time of one court or table.
type Slot struct {
	ResourceID   uuid.UUID `json:"resource_id"`
	ResourceName string    `json:"resource_name"`
	StartsAt     time.Time `json:"starts_at"`
	EndsAt       time.Time `json:"ends_at"`
	Capacity     int16     `json:"capacity"`
	Free         int16     `json:"free"`
	// Waiting is how many bookings wait for a place.
	Waiting int64  `json:"waiting"`
	State   string `json:"state"`
	// Why it is closed, or the event that takes place.
	Note *string `json:"note"`
}

type Availability struct {
	Day pgtype.Date `json:"day"`
	// LastDay is how far ahead members can book.
	LastDay pgtype.Date `json:"last_day"`
	Slots   []Slot      `json:"slots"`
}

func (s *Service) getAvailability(rec endpoint.Record) httpx.HandlerFunc {
	return asked(rec, func(r *http.Request, p *authorization.Principal, id uuid.UUID) (out Availability, err error) {
		ctx := r.Context()
		err = s.inFacility(ctx, p, id, authorization.ClubView, func(q *dbgen.Queries, c dbgen.ClubClub, f dbgen.ClubFacility) error {
			_, loc, err := zone(ctx, q, c)
			if err != nil {
				return err
			}
			today := dayAt(time.Now(), loc)
			out.LastDay = accounting.Day(today.Time.AddDate(0, 0, int(f.BookAheadDays)))
			if out.Day, err = day(r, "day", today); err != nil {
				return err
			}
			out.Slots, err = availability(ctx, q, f, out.Day, loc)
			return err
		})
		return out, err
	})
}

func availability(ctx context.Context, q *dbgen.Queries, f dbgen.ClubFacility, on pgtype.Date, loc *time.Location) ([]Slot, error) {
	out := []Slot{}
	hours, err := q.ListHours(ctx, f.ID)
	if err != nil {
		return out, err
	}
	resources, err := q.ListResources(ctx, f.ID)
	if err != nil {
		return out, err
	}
	y, m, d := on.Time.Date()
	from, until := time.Date(y, m, d, 0, 0, 0, 0, loc), time.Date(y, m, d+1, 0, 0, 0, 0, loc)
	sessions, err := q.ListSessionsBetween(ctx, dbgen.ListSessionsBetweenParams{FacilityID: f.ID, FromTime: from, UntilTime: until})
	if err != nil {
		return out, err
	}
	closures, err := q.ListClosures(ctx, dbgen.ListClosuresParams{FacilityID: f.ID, After: from})
	if err != nil {
		return out, err
	}
	now := time.Now()
	for _, x := range slotsOf(on, loc, hours, f.SlotMinutes) {
		shutBy := closed(x, closures)
		for _, r := range resources {
			if r.Status != active {
				continue
			}
			as := Slot{ResourceID: r.ID, ResourceName: r.Name, StartsAt: x.start, EndsAt: x.end, Capacity: r.Capacity, Free: r.Capacity, State: slotFree}
			for _, taken := range sessions {
				if *taken.ResourceID != r.ID || !x.overlaps(taken.StartsAt, taken.EndsAt) {
					continue
				}
				as.Free = 0
				// Before the length of the slots changed, other times could be booked.
				if taken.EventID == nil && taken.StartsAt.Equal(x.start) && taken.EndsAt.Equal(x.end) {
					as.Free, as.Capacity, as.Waiting = taken.Capacity-taken.Taken, taken.Capacity, taken.Waiting
					if f.Whole && taken.Taken > 0 {
						as.Free = 0
					}
				}
				as.Note = taken.EventTitle
			}
			switch {
			case shutBy != nil:
				as.State, as.Free, as.Note = slotClosed, 0, &shutBy.Reason
			case f.Status != active:
				as.State, as.Free = slotClosed, 0
			case !x.start.After(now):
				as.State = slotPast
			case as.Free <= 0:
				as.State = slotFull
			}
			out = append(out, as)
		}
	}
	return out, nil
}

type NewClosure struct {
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
	Reason   string    `json:"reason"`
	// CancelBookings has to be true when something is booked in that time.
	CancelBookings bool `json:"cancel_bookings"`
}

// AddClosure closes a facility for some time. Whoever booked then gets everything back.
func (s *Service) AddClosure(ctx context.Context, p *authorization.Principal, facilityID uuid.UUID, in NewClosure) (id uuid.UUID, err error) {
	err = s.inFacility(ctx, p, facilityID, authorization.ClubManage, func(q *dbgen.Queries, c dbgen.ClubClub, f dbgen.ClubFacility) error {
		in.Reason = strings.TrimSpace(in.Reason)
		var v validate.Validator
		v.Text("reason", in.Reason, 200)
		v.Check(in.EndsAt.After(in.StartsAt), "ends_at", "This has to be after the start.")
		v.Check(in.EndsAt.After(time.Now()) && in.EndsAt.Before(farAhead()), "ends_at", "Choose a time that is still to come.")
		if err := v.Err(); err != nil {
			return err
		}
		if _, err := q.LockResources(ctx, dbgen.LockResourcesParams{FacilityID: facilityID}); err != nil {
			return err
		}
		sessions, err := q.ListFutureSessions(ctx, dbgen.ListFutureSessionsParams{FromTime: &in.StartsAt, UntilTime: &in.EndsAt, FacilityID: &facilityID})
		if err != nil {
			return err
		}
		n, err := s.cancelSessions(ctx, q, p, c, sessions, in.Reason)
		if err != nil {
			return err
		}
		if n > 0 && !in.CancelBookings {
			return apperr.Conflict("BOOKED_TIMES", fmt.Sprintf("Bookings in this time: %d. Confirm that they are cancelled.", n))
		}
		id, err = q.AddClosure(ctx, dbgen.AddClosureParams{StartsAt: in.StartsAt, EndsAt: in.EndsAt, Reason: in.Reason, CreatedBy: p.UserID, FacilityID: facilityID})
		if err != nil {
			return err
		}
		return record(ctx, q, p.UserID, c, "facility.close", "club_facility", facilityID, f.Name, map[string]any{
			"from": in.StartsAt, "until": in.EndsAt, "reason": in.Reason, "cancelled_bookings": n,
		})
	})
	return id, err
}

func (s *Service) RemoveClosure(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		x, err := q.GetClosure(ctx, id)
		if err := accounting.Found(err, "closed time"); err != nil {
			return err
		}
		f, c, err := loadFacility(ctx, q, p, x.FacilityID, authorization.ClubManage)
		if err != nil {
			return err
		}
		if err := q.RemoveClosure(ctx, id); err != nil {
			return err
		}
		return record(ctx, q, p.UserID, c, "facility.reopen", "club_facility", f.ID, f.Name, nil)
	})
}
