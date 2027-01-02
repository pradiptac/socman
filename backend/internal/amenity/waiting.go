package amenity

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// Somebody who wants a time that is taken can wait for it. When it becomes free, the first in line gets it offered,
// and nobody else can book it until they have, or until the offer ends. See ADR-0069.

const (
	waits   = "waiting"
	offered = "offered"
	left    = "left"
	passed  = "passed"

	// holdOffer is how long the first in line has to book.
	holdOffer = 12 * time.Hour
	// mostWaiting is how many times a home can wait for at once.
	mostWaiting = 10
)

type WaitingItem struct {
	ID        uuid.UUID `json:"id"`
	PlaceID   uuid.UUID `json:"place_id"`
	PlaceName string    `json:"place_name"`
	UnitID    uuid.UUID `json:"unit_id"`
	UnitCode  string    `json:"unit_code"`
	StartsAt  time.Time `json:"starts_at"`
	EndsAt    time.Time `json:"ends_at"`
	// Status is waiting, or offered while the time is kept for this home.
	Status       string     `json:"status"`
	OfferedUntil *time.Time `json:"offered_until"`
	// Ahead is how many asked earlier for some of this time.
	Ahead int64 `json:"ahead"`
}

// Waiting lists what the reader's home waits for, or everything for those who look after the places.
func (s *Service) Waiting(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []WaitingItem, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if err := p.RequireSomewhere(authorization.PlaceBookingView); err != nil {
			return err
		}
		in := dbgen.ListPlaceWaitingParams{SocietyID: societyID}
		if !p.Holds(authorization.PlaceBookingView, tenancy.At(society)) {
			in.OnlyFor = &p.UserID
		}
		rows, err := q.ListPlaceWaiting(ctx, in)
		out = httpx.Convert(rows, func(r dbgen.ListPlaceWaitingRow) WaitingItem {
			w := WaitingItem{r.ID, r.PlaceID, r.PlaceName, r.UnitID, r.UnitCode, r.StartsAt, r.EndsAt, r.Status, nil, r.Ahead}
			if r.Status == offered {
				w.OfferedUntil = r.OfferedUntil
			}
			return w
		})
		return err
	})
	return out, err
}

type NewWaiting struct {
	UnitID   uuid.UUID `json:"unit_id"`
	StartsAt time.Time `json:"starts_at"`
	Slots    int       `json:"slots"`
}

// Wait puts a home in the line for a time that is taken.
func (s *Service) Wait(ctx context.Context, p *authorization.Principal, placeID uuid.UUID, in NewWaiting) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		x, society, err := loadPlace(ctx, q, p, placeID, authorization.PlaceView)
		if err != nil {
			return err
		}
		who, err := bookerOf(ctx, q, p, society, in.UnitID)
		if err != nil {
			return err
		}
		if x, err = q.LockPlace(ctx, placeID); err != nil {
			return err
		}
		if x.Status != active {
			return apperr.Conflict("PLACE_CLOSED", "This can no longer be booked.")
		}
		// Whoever lived there before does not stand in the way.
		if n, err := q.LeaveWaitingOfOthers(ctx, dbgen.LeaveWaitingOfOthersParams{PlaceID: placeID, UnitID: in.UnitID}); err != nil {
			return err
		} else if n > 0 {
			if err := offerFree(ctx, q, placeID); err != nil {
				return err
			}
		}
		now := time.Now()
		d, err := detailsOf(ctx, q, x, society.Timezone, now)
		if err != nil {
			return err
		}
		var v validate.Validator
		v.Check(in.Slots >= 1 && in.Slots <= int(x.MaxSlots), "slots", fmt.Sprintf("Choose at most %d in a row.", x.MaxSlots))
		if err := v.Err(); err != nil {
			return err
		}
		if err := d.outOfReach(in.StartsAt, 0, who.own, now); err != nil {
			return err
		}
		slots := inARow(in.StartsAt, in.Slots, d.loc, d.hours, x.SlotMinutes)
		if slots == nil {
			return accounting.Field("starts_at", "Choose a time from the list.")
		}
		start, end := slots[0].start, slots[len(slots)-1].end
		if closed(start, end, d.closures) != nil {
			return apperr.Conflict("TIME_CLOSED", "It is closed at this time, so there is nothing to wait for.")
		}
		if free, err := d.isFree(ctx, q, start, end, in.UnitID); err != nil {
			return err
		} else if free {
			return apperr.Conflict("TIME_FREE", "This time is free. Book it now.")
		}
		if has, err := q.HasPlaceBooking(ctx, dbgen.HasPlaceBookingParams{PlaceID: placeID, UnitID: in.UnitID, FromTime: start, UntilTime: end}); err != nil {
			return err
		} else if has {
			return apperr.Conflict("BOOKED_BY_YOU", "Your home has booked in this time already.")
		}
		if err := mayHave(ctx, q, d, in.UnitID, who.since, start, now); err != nil {
			return err
		}
		if n, err := q.CountWaitingOf(ctx, in.UnitID); err != nil {
			return err
		} else if n >= mostWaiting {
			return apperr.Conflict("TOO_MANY_WAITING", fmt.Sprintf("Your home waits for %d times already. Give one of them up first.", mostWaiting))
		}
		w, err := q.AddWaiting(ctx, dbgen.AddWaitingParams{
			TenantID: x.TenantID, SocietyID: x.SocietyID, PlaceID: placeID, UnitID: in.UnitID, HouseholdSince: who.since, StartsAt: start, EndsAt: end, CreatedBy: p.UserID,
		})
		if database.Violated(err) == "waiting_once" {
			return apperr.Conflict("WAITING_ALREADY", "Your home waits for this time already.")
		}
		if err != nil {
			return err
		}
		id = w.ID
		return record(ctx, q, &p.UserID, x.TenantID, x.SocietyID, "waiting.join", "place_waiting", id, title(x.Name, who.unit.Code, start, d.loc), map[string]any{"for_others": !who.own})
	})
	return id, err
}

// mayHave tells whether the rules let a home have a time: no late bills, no pause, and not more than it may book in a month.
func mayHave(ctx context.Context, q *dbgen.Queries, d details, unitID uuid.UUID, since pgtype.Date, start, now time.Time) error {
	if err := notLate(ctx, q, d.SocietyID, unitID, dayAt(now, d.loc)); err != nil {
		return err
	}
	if err := notPaused(ctx, q, unitID, since, d.loc); err != nil {
		return err
	}
	return d.withinLimit(ctx, q, unitID, start)
}

// heldFor counts the offers in some time that others than these homes have. Like a booking, each keeps one spot.
func (d details) heldFor(start, end time.Time, but []uuid.UUID) (n int) {
	for _, h := range d.held {
		if !slices.Contains(but, h.UnitID) && start.Before(h.EndsAt.Add(d.gap())) && end.Add(d.gap()).After(h.StartsAt) {
			n++
		}
	}
	return n
}

func (d details) isFree(ctx context.Context, q *dbgen.Queries, start, end time.Time, unitID uuid.UUID) (bool, error) {
	taken, err := q.ListTakenSpots(ctx, dbgen.ListTakenSpotsParams{PlaceID: d.ID, FromTime: start, UntilTime: end.Add(d.gap())})
	return len(taken)+d.heldFor(start, end, []uuid.UUID{unitID}) < int(d.BookingsAtOnce), err
}

// StopWaiting also turns an offer down. The time then goes to the next in line.
func (s *Service) StopWaiting(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		w, err := q.GetWaiting(ctx, id)
		if err := accounting.Found(err, "entry"); err != nil {
			return err
		}
		r := at(w.TenantID, w.SocietyID, w.Owners...)
		if p.SocietyID != uuid.Nil && p.SocietyID != w.SocietyID {
			return apperr.NotFound("entry")
		}
		if err := p.Require(authorization.PlaceBookingCreate, r); err != nil {
			return hide(p, err, authorization.PlaceBookingView, r, "entry")
		}
		x, err := q.LockPlace(ctx, w.PlaceID)
		if err != nil {
			return err
		}
		society, err := q.GetSociety(ctx, w.SocietyID)
		if err != nil {
			return err
		}
		loc, err := time.LoadLocation(society.Timezone)
		if err != nil {
			return err
		}
		if n, err := q.MoveWaiting(ctx, dbgen.MoveWaitingParams{ToStatus: left, ID: id}); err != nil {
			return err
		} else if n == 0 {
			return apperr.Conflict("INVALID_TRANSITION", "Your home no longer waits for this.")
		}
		if err := offerFree(ctx, q, w.PlaceID); err != nil {
			return err
		}
		return record(ctx, q, &p.UserID, w.TenantID, w.SocietyID, "waiting.leave", "place_waiting", id, title(x.Name, w.UnitCode, w.StartsAt, loc), nil)
	})
}

// LookAgain has the places looked at where somebody waits. A time can become one that a home may book without anything
// happening at the place: a late bill was paid, or the day is no longer too far ahead.
func LookAgain(ctx context.Context, q *dbgen.Queries) error {
	return q.QueueWaitingPlaces(ctx, eventLookAgain)
}

func lookAgain(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	if _, err := q.LockPlace(ctx, e.AggregateID); err != nil {
		return err
	}
	return offerFree(ctx, q, e.AggregateID)
}

func endOffer(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	w, err := q.GetWaiting(ctx, e.AggregateID)
	if database.IsNoRows(err) {
		return nil
	}
	if err != nil || w.Status != offered {
		return err
	}
	if _, err := q.LockPlace(ctx, w.PlaceID); err != nil {
		return err
	}
	return offerFree(ctx, q, w.PlaceID)
}

// offerFree ends offers that nobody used, and offers what is free to whoever waited longest for it. The caller holds the
// row of the place. It is called after everything that can make a time free.
func offerFree(ctx context.Context, q *dbgen.Queries, placeID uuid.UUID) error {
	line, err := q.ListWaitingAt(ctx, placeID)
	if err != nil || len(line) == 0 {
		return err
	}
	x, err := q.GetPlace(ctx, placeID)
	if err != nil {
		return err
	}
	society, err := q.GetSociety(ctx, x.SocietyID)
	if err != nil {
		return err
	}
	now := time.Now()
	d, err := detailsOf(ctx, q, x, society.Timezone, now)
	if err != nil {
		return err
	}
	for _, w := range line {
		over := w.Status == offered && !w.OfferedUntil.After(now)
		shut := !d.canBook(w, now)
		if over || w.Status == offered && shut {
			d.held = slices.DeleteFunc(d.held, func(h dbgen.ListHeldTimesRow) bool { return h.UnitID == w.UnitID && h.StartsAt.Equal(w.StartsAt) })
		}
		switch {
		case over:
			if err := d.end(ctx, q, w); err != nil {
				return err
			}
			continue
		case w.Status == offered && shut: // It waits on, in case this changes again.
			if _, err := q.MoveWaiting(ctx, dbgen.MoveWaitingParams{ToStatus: waits, ID: w.ID}); err != nil {
				return err
			}
			continue
		case w.Status == offered || shut:
			continue
		}
		free, err := d.isFree(ctx, q, w.StartsAt, w.EndsAt, w.UnitID)
		if err != nil {
			return err
		}
		if !free {
			continue
		}
		made, err := d.offer(ctx, q, w, now)
		if err != nil {
			return err
		}
		if made {
			d.held = append(d.held, dbgen.ListHeldTimesRow{UnitID: w.UnitID, StartsAt: w.StartsAt, EndsAt: w.EndsAt})
		}
	}
	return nil
}

// canBook tells whether the home itself could book the time if it were free: the place is open then, and it is not too far ahead.
func (d details) canBook(w dbgen.AmenityWaiting, now time.Time) bool {
	if d.Status != active || closed(w.StartsAt, w.EndsAt, d.closures) != nil || d.outOfReach(w.StartsAt, 0, true, now) != nil {
		return false
	}
	for n := 1; n <= int(d.MaxSlots); n++ {
		if slots := inARow(w.StartsAt, n, d.loc, d.hours, d.SlotMinutes); slots == nil {
			return false
		} else if slots[n-1].end.Equal(w.EndsAt) {
			return true
		}
	}
	return false
}

func (d details) end(ctx context.Context, q *dbgen.Queries, w dbgen.AmenityWaiting) error {
	if _, err := q.MoveWaiting(ctx, dbgen.MoveWaitingParams{ToStatus: passed, OfferedUntil: w.OfferedUntil, ID: w.ID}); err != nil {
		return err
	}
	r, err := q.GetWaiting(ctx, w.ID)
	if err != nil {
		return err
	}
	return d.tellWaiting(ctx, q, r, fmt.Sprintf("Nobody of your home booked in time, so this goes to the next: %s on %s", d.Name, when(w.StartsAt, d.loc)))
}

// offer keeps a time for a home and tells its people. It skips a home that may not book now, which keeps its place in the line.
func (d details) offer(ctx context.Context, q *dbgen.Queries, w dbgen.AmenityWaiting, now time.Time) (bool, error) {
	r, err := q.GetWaiting(ctx, w.ID)
	if err != nil {
		return false, err
	}
	people, err := q.ListHosts(ctx, []uuid.UUID{w.UnitID})
	if err != nil {
		return false, err
	}
	if !slices.ContainsFunc(people, func(h dbgen.ListHostsRow) bool { return h.Since == w.HouseholdSince }) { // They moved out.
		_, err := q.MoveWaiting(ctx, dbgen.MoveWaitingParams{ToStatus: left, ID: w.ID})
		return false, err
	}
	var refused *apperr.Error
	if err := mayHave(ctx, q, d, w.UnitID, w.HouseholdSince, w.StartsAt, now); errors.As(err, &refused) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	until := now.Add(holdOffer)
	if w.StartsAt.Before(until) {
		until = w.StartsAt
	}
	if _, err := q.MoveWaiting(ctx, dbgen.MoveWaitingParams{ToStatus: offered, OfferedUntil: &until, ID: w.ID}); err != nil {
		return false, err
	}
	if err := outbox.Add(ctx, q, outbox.Event{
		TenantID: &w.TenantID, Type: eventOfferEnds, AggregateType: "place_waiting", AggregateID: w.ID, Payload: struct{}{}, NotBefore: until,
	}); err != nil {
		return false, err
	}
	return true, d.tellWaiting(ctx, q, r, fmt.Sprintf("Free now: %s on %s. It is kept for your home until %s", d.Name, when(w.StartsAt, d.loc), when(until, d.loc)))
}

func (d details) tellWaiting(ctx context.Context, q *dbgen.Queries, w dbgen.GetWaitingRow, title string) error {
	for _, id := range w.Owners {
		if err := notification.Announce(ctx, q, w.TenantID, notification.Announcement{
			SocietyID: w.SocietyID, Topic: notification.Requests, UserID: &id, Title: title, SubjectType: "place_waiting", SubjectID: w.ID,
			Path: "/places/" + w.PlaceID.String() + "?day=" + w.StartsAt.In(d.loc).Format(time.DateOnly),
		}); err != nil {
			return err
		}
	}
	return nil
}
