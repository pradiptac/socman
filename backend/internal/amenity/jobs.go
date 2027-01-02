package amenity

import (
	"context"
	"time"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
)

const (
	eventBegins = "amenity.begins"
	// eventEnded is also sent by finance, for a deposit that is entered after the booking.
	eventEnded = "amenity.ended"
	// eventOfferEnds is when a time that was offered to somebody in the waiting list goes to the next.
	eventOfferEnds = "amenity.offer_ends"
	eventLookAgain = "amenity.look_again"
)

// Handlers returns the background jobs of this package.
func Handlers() map[string]outbox.Handler {
	return map[string]outbox.Handler{eventBegins: {Run: declineUndecided}, eventEnded: {Run: afterwards}, eventOfferEnds: {Run: endOffer}, eventLookAgain: {Run: lookAgain}}
}

// watch queues what happens when a booking begins and ends.
func watch(ctx context.Context, q *dbgen.Queries, b dbgen.AmenityBooking) error {
	add := func(kind string, at time.Time) error {
		return outbox.Add(ctx, q, outbox.Event{
			TenantID: &b.TenantID, Type: kind, AggregateType: "place_booking", AggregateID: b.ID, Payload: struct{}{}, NotBefore: at,
		})
	}
	if b.Status == requested {
		if err := add(eventBegins, b.StartsAt); err != nil {
			return err
		}
	}
	return add(eventEnded, b.EndsAt)
}

func declineUndecided(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	r, err := q.GetPlaceBooking(ctx, e.AggregateID)
	if database.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := q.LockPlace(ctx, r.AmenityBooking.PlaceID); err != nil {
		return err
	}
	b, err := q.LockPlaceBooking(ctx, e.AggregateID)
	if err != nil || b.Status != requested {
		return err
	}
	r.AmenityBooking = b
	society, err := q.GetSociety(ctx, b.SocietyID)
	if err != nil {
		return err
	}
	loc, err := time.LoadLocation(society.Timezone)
	if err != nil {
		return err
	}
	return decline(ctx, q, r, loc, nil, nil)
}

// afterwards reminds the office of a deposit that it still holds once a booking is over.
func afterwards(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	r, err := q.GetPlaceBooking(ctx, e.AggregateID)
	if database.IsNoRows(err) {
		return nil
	}
	if err != nil || r.AmenityBooking.Status != booked {
		return err
	}
	return remindDeposit(ctx, q, r)
}

// remindDeposit asks for a decision about a deposit, if one is held for the booking.
func remindDeposit(ctx context.Context, q *dbgen.Queries, r dbgen.GetPlaceBookingRow) error {
	if r.HeldMinor == nil || *r.HeldMinor == 0 {
		return nil
	}
	b := r.AmenityBooking
	return notification.Announce(ctx, q, b.TenantID, notification.Announcement{
		SocietyID: b.SocietyID, Topic: notification.Bills, Permission: authorization.PaymentRecord, AccountWide: true,
		Title: "Pay back or keep the deposit of " + r.UnitCode + " for " + r.AmenityPlace.Name,
		Path:  "/deposits/" + r.DepositID.String(), SubjectType: "deposit", SubjectID: *r.DepositID,
	})
}
