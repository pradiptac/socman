package amenity

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/security"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// At places that are checked, a guard or the office marks who came. A home that often cancels late or stays away cannot
// book for some days, if the society wants that. See ADR-0073.

const (
	came       = "came"
	stayedAway = "stayed_away"

	// comesEarly is how long before its time a home can be marked as there.
	comesEarly = time.Hour
	// markWithin is how long after a booking the office can still say who came.
	markWithin = 7 * 24 * time.Hour
)

// PauseRule is when a home cannot book for some days: after so many times within so many days.
type PauseRule struct {
	PauseOn         bool  `json:"pause_on"`
	PauseAfter      int16 `json:"pause_after"`
	PauseWithinDays int16 `json:"pause_within_days"`
	PauseDays       int16 `json:"pause_days"`
}

func (r PauseRule) check(v *validate.Validator) {
	within(v, "pause_after", r.PauseAfter, 2, 20, "Enter a number from 2 to 20.")
	within(v, "pause_within_days", r.PauseWithinDays, 7, 365, "Enter a number from 7 to 365.")
	within(v, "pause_days", r.PauseDays, 1, 90, "Enter a number from 1 to 90.")
}

// Misses is how often a home cancelled late or stayed away so far, and how often is too often.
type Misses struct {
	SoFar      int64 `json:"so_far"`
	PauseAfter int16 `json:"pause_after"`
	PauseDays  int16 `json:"pause_days"`
}

// missesOf returns nothing when the society does not pause homes.
func missesOf(ctx context.Context, q *dbgen.Queries, societyID, unitID uuid.UUID, since pgtype.Date) (*Misses, error) {
	r, err := q.GetPlaceSettings(ctx, societyID)
	if database.IsNoRows(err) || err == nil && r.PauseSince == nil {
		return nil, nil //nolint:nilnil // The rule is off.
	}
	if err != nil {
		return nil, err
	}
	now := time.Now()
	from := now.AddDate(0, 0, -int(r.PauseWithinDays))
	if r.PauseSince.After(from) {
		from = *r.PauseSince
	}
	// The clock of the database may be a little ahead.
	n, err := q.CountMisses(ctx, dbgen.CountMissesParams{UnitID: unitID, HouseholdSince: since, FromTime: from, UntilTime: now.Add(time.Minute)})
	return &Misses{n, r.PauseAfter, r.PauseDays}, err
}

// pauseOften begins a pause once a home has missed too often.
func pauseOften(ctx context.Context, q *dbgen.Queries, society dbgen.PlatformSociety, b dbgen.AmenityBooking) error {
	if err := q.OneMissAtATime(ctx, b.UnitID); err != nil {
		return err
	}
	m, err := missesOf(ctx, q, b.SocietyID, b.UnitID, b.HouseholdSince)
	if err != nil || m == nil || m.SoFar < int64(m.PauseAfter) {
		return err
	}
	loc, err := time.LoadLocation(society.Timezone)
	if err != nil {
		return err
	}
	// Whole days, so that what we tell the home is right to the minute.
	pause, err := q.AddPause(ctx, dbgen.AddPauseParams{
		TenantID: b.TenantID, SocietyID: b.SocietyID, UnitID: b.UnitID, HouseholdSince: b.HouseholdSince, Times: m.PauseAfter,
		EndsAt: midnight(dayAt(time.Now(), loc), int(m.PauseDays)+1, loc),
	})
	if err != nil {
		return err
	}
	r, err := q.GetPause(ctx, pause.ID)
	if err != nil {
		return err
	}
	if err := tell(ctx, q, b, r.Owners, uuid.Nil, fmt.Sprintf("Your home cannot book until %s, because bookings were often cancelled late or not used", lastDay(pause.EndsAt, loc))); err != nil {
		return err
	}
	return record(ctx, q, nil, b.TenantID, b.SocietyID, "pause.begin", "place_pause", pause.ID, r.UnitCode, map[string]any{"times": m.SoFar, "days": m.PauseDays})
}

// lastDay is the last day of a pause, which ends at midnight.
func lastDay(end time.Time, loc *time.Location) string {
	return end.In(loc).AddDate(0, 0, -1).Format("2 January")
}

func notPaused(ctx context.Context, q *dbgen.Queries, unitID uuid.UUID, since pgtype.Date, loc *time.Location) error {
	pause, err := q.CurrentPause(ctx, dbgen.CurrentPauseParams{UnitID: unitID, HouseholdSince: since})
	if database.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return apperr.Conflict("BOOKING_PAUSED", fmt.Sprintf("Your home cannot book until %s, because bookings were often cancelled late or not used. The office can help.", lastDay(pause.EndsAt, loc)))
}

type Attendance struct {
	Came bool `json:"came"`
}

// markable is what can be said about a booking now.
func markable(b dbgen.AmenityBooking, now time.Time) []string {
	var out []string
	if b.Status != booked || now.After(b.EndsAt.Add(markWithin)) {
		return nil
	}
	if !now.Before(b.StartsAt.Add(-comesEarly)) && (b.Came == nil || !*b.Came) {
		out = append(out, "mark_came")
	}
	if !now.Before(b.StartsAt) && (b.Came == nil || *b.Came) {
		out = append(out, "mark_stayed_away")
	}
	return out
}

// MarkAttendance is for the office. It can also correct what a guard marked.
func (s *Service) MarkAttendance(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Attendance) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := loadBooking(ctx, q, p, id, authorization.PlaceBookingApprove)
		if err != nil {
			return err
		}
		return mark(ctx, q, p, r, in.Came)
	})
}

func mark(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, r dbgen.GetPlaceBookingRow, here bool) error {
	if slices.Contains(r.Owners, p.UserID) {
		return errOwn
	}
	if !r.AmenityPlace.CheckIn {
		return apperr.Conflict("NOT_CHECKED", "Nobody marks who comes to this place.")
	}
	b, err := q.LockPlaceBooking(ctx, r.AmenityBooking.ID)
	if err != nil {
		return err
	}
	if b.Came != nil && *b.Came == here {
		return nil
	}
	now := time.Now()
	want, kind := "mark_stayed_away", stayedAway
	if here {
		want, kind = "mark_came", came
	}
	if !slices.Contains(markable(b, now), want) {
		switch {
		case b.Status != booked:
			return apperr.Conflict("INVALID_TRANSITION", "This booking does not count any more.")
		case now.Before(b.StartsAt):
			return apperr.Conflict("TOO_EARLY", "It is too early to say this.")
		default:
			return apperr.Conflict("TIME_OVER", "This was too long ago to change.")
		}
	}
	society, err := q.GetSociety(ctx, b.SocietyID)
	if err != nil {
		return err
	}
	loc, err := time.LoadLocation(society.Timezone)
	if err != nil {
		return err
	}
	if err := q.MarkAttendance(ctx, dbgen.MarkAttendanceParams{Came: here, ByUser: p.UserID, ID: b.ID}); err != nil {
		return err
	}
	if err := happened(ctx, q, b, kind, nil, nil, &p.UserID); err != nil {
		return err
	}
	if err := record(ctx, q, &p.UserID, b.TenantID, b.SocietyID, "booking."+kind, "place_booking", b.ID, title(r.AmenityPlace.Name, r.UnitCode, b.StartsAt, loc), nil); err != nil {
		return err
	}
	if !here {
		// They hear of it, so that they can object.
		if err := tell(ctx, q, b, r.Owners, uuid.Nil, fmt.Sprintf("Marked as not used: %s on %s", r.AmenityPlace.Name, when(b.StartsAt, loc))); err != nil {
			return err
		}
		return pauseOften(ctx, q, society, b)
	}
	if b.MissedAt == nil {
		return nil
	}
	return endWrongPause(ctx, q, p, society, b)
}

// endWrongPause ends a pause that would not have begun without the booking that was marked wrongly.
func endWrongPause(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, society dbgen.PlatformSociety, b dbgen.AmenityBooking) error {
	if err := q.OneMissAtATime(ctx, b.UnitID); err != nil {
		return err
	}
	pause, err := q.CurrentPause(ctx, dbgen.CurrentPauseParams{UnitID: b.UnitID, HouseholdSince: b.HouseholdSince})
	if database.IsNoRows(err) || err == nil && pause.StartsAt.Before(*b.MissedAt) {
		return nil
	}
	if err != nil {
		return err
	}
	rules, err := q.GetPlaceSettings(ctx, society.ID)
	if err != nil {
		return err
	}
	if rules.PauseSince != nil {
		from := pause.StartsAt.AddDate(0, 0, -int(rules.PauseWithinDays))
		if rules.PauseSince.After(from) {
			from = *rules.PauseSince
		}
		n, err := q.CountMisses(ctx, dbgen.CountMissesParams{UnitID: b.UnitID, HouseholdSince: b.HouseholdSince, FromTime: from, UntilTime: pause.StartsAt})
		if err != nil || n >= int64(pause.Times) {
			return err
		}
	}
	return lift(ctx, q, &p.UserID, pause.ID, nil, nil)
}

func lift(ctx context.Context, q *dbgen.Queries, actor *uuid.UUID, id uuid.UUID, by *uuid.UUID, reason *string) error {
	r, err := q.GetPause(ctx, id)
	if err != nil {
		return err
	}
	n, err := q.LiftPause(ctx, dbgen.LiftPauseParams{LiftedBy: by, Reason: reason, ID: id})
	if err == nil && n == 0 {
		err = apperr.Conflict("INVALID_TRANSITION", "This home can book again already.")
	}
	if err != nil {
		return err
	}
	if err := tellAbout(ctx, q, r.TenantID, r.SocietyID, "/places", "place_pause", id, r.Owners, "Your home can book shared places again"); err != nil {
		return err
	}
	return record(ctx, q, actor, r.TenantID, r.SocietyID, "pause.lift", "place_pause", id, r.UnitCode, nil)
}

type Pause struct {
	ID       uuid.UUID `json:"id"`
	UnitID   uuid.UUID `json:"unit_id"`
	UnitCode string    `json:"unit_code"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
	// Times is how often the home cancelled late or stayed away before.
	Times int16 `json:"times"`
}

// Pauses lists the homes that cannot book now: all of them for the office, and the own ones for everybody else.
func (s *Service) Pauses(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []Pause, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if err := p.RequireSomewhere(authorization.PlaceBookingView); err != nil {
			return err
		}
		in := dbgen.ListPausesParams{SocietyID: societyID}
		if !p.Holds(authorization.PlaceBookingView, tenancy.At(society)) {
			in.OnlyFor = &p.UserID
		}
		rows, err := q.ListPauses(ctx, in)
		out = httpx.Convert(rows, func(r dbgen.ListPausesRow) Pause { return Pause(r) })
		return err
	})
	return out, err
}

// LiftPause lets a home book again before its time.
func (s *Service) LiftPause(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Reason) error {
	in.Reason = validate.Clean(in.Reason)
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := q.GetPause(ctx, id)
		if err := accounting.Found(err, "pause"); err != nil {
			return err
		}
		x := at(r.TenantID, r.SocietyID, r.Owners...)
		if p.SocietyID != uuid.Nil && p.SocietyID != r.SocietyID {
			return apperr.NotFound("pause")
		}
		if err := hide(p, p.Require(authorization.PlaceBookingApprove, at(r.TenantID, r.SocietyID)), authorization.PlaceBookingView, x, "pause"); err != nil {
			return err
		}
		if slices.Contains(r.Owners, p.UserID) {
			return errOwn
		}
		var v validate.Validator
		v.Text("reason", value(in.Reason), maxReason)
		if err := v.Err(); err != nil {
			return err
		}
		return lift(ctx, q, &p.UserID, id, &p.UserID, in.Reason)
	})
}

// Expected is a home that comes to a place today. A guard sees nothing else of a booking.
type Expected struct {
	ID        uuid.UUID `json:"id"`
	PlaceName string    `json:"place_name"`
	UnitCode  string    `json:"unit_code"`
	StartsAt  time.Time `json:"starts_at"`
	EndsAt    time.Time `json:"ends_at"`
	People    int16     `json:"people"`
	Came      *bool     `json:"came"`
}

// today is from when until when a guard looks after bookings: this day, and what began before and still goes on.
func today(society dbgen.PlatformSociety) (from, until time.Time, err error) {
	loc, err := time.LoadLocation(society.Timezone)
	if err != nil {
		return from, until, err
	}
	day := dayAt(time.Now(), loc)
	return midnight(day, 0, loc), midnight(day, 1, loc), nil
}

// ExpectedAtGate lists who comes to the checked places today.
func (s *Service) ExpectedAtGate(ctx context.Context, p *authorization.Principal, gateID uuid.UUID) (out []Expected, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		g, err := security.OnDuty(ctx, q, p, gateID, authorization.PlaceCheckIn)
		if err != nil {
			return err
		}
		society, err := q.GetSociety(ctx, g.SocietyID)
		if err != nil {
			return err
		}
		from, until, err := today(society)
		if err != nil {
			return err
		}
		rows, err := q.ListExpectedAtPlaces(ctx, dbgen.ListExpectedAtPlacesParams{SocietyID: g.SocietyID, FromTime: from, UntilTime: until})
		out = httpx.Convert(rows, func(r dbgen.ListExpectedAtPlacesRow) Expected { return Expected(r) })
		return err
	})
	return out, err
}

type GateAttendance struct {
	BookingID uuid.UUID `json:"booking_id"`
	Attendance
}

// MarkAtGate is for the guard on shift, and only for bookings of today.
func (s *Service) MarkAtGate(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, in GateAttendance) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		g, err := security.OnDuty(ctx, q, p, gateID, authorization.PlaceCheckIn)
		if err != nil {
			return err
		}
		r, err := q.GetPlaceBooking(ctx, in.BookingID)
		if err := accounting.Found(err, "booking"); err != nil {
			return err
		}
		society, err := q.GetSociety(ctx, g.SocietyID)
		if err != nil {
			return err
		}
		from, until, err := today(society)
		if err != nil {
			return err
		}
		b := r.AmenityBooking
		if b.SocietyID != g.SocietyID || !r.AmenityPlace.CheckIn || b.Status != booked || !b.EndsAt.After(from) || !b.StartsAt.Before(until) {
			return apperr.NotFound("booking")
		}
		return mark(ctx, q, p, r, in.Came)
	})
}
