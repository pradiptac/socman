package amenity

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

const maxTogether = 200

// HomeLeaves names the bookings of a home that the office gives back because its household moves out.
type HomeLeaves struct {
	BookingIDs []uuid.UUID `json:"booking_ids"`
	Reason     *string     `json:"reason"`
}

// CancelTogether cancels several bookings of one home without a charge: all of them or none. It does not count towards
// a pause. The home also leaves the waiting lists of these places. Nothing is cancelled by itself, because the next household can be of the same family.
func (s *Service) CancelTogether(ctx context.Context, p *authorization.Principal, unitID uuid.UUID, in HomeLeaves) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		u, err := q.GetUnit(ctx, unitID)
		if database.IsNoRows(err) {
			return apperr.NotFound("unit")
		}
		if err != nil {
			return err
		}
		society, err := q.GetSociety(ctx, u.SocietyID)
		if err != nil {
			return err
		}
		if err := hide(p, p.Require(authorization.PlaceBookingApprove, tenancy.At(society)), authorization.PlaceBookingView, tenancy.At(society), "unit"); err != nil {
			return err
		}
		if err := notPayer(ctx, q, p, unitID); err != nil {
			return err
		}
		in.Reason = validate.Clean(in.Reason)
		var v validate.Validator
		v.Text("reason", value(in.Reason), maxReason)
		v.Check(len(in.BookingIDs) > 0 && len(in.BookingIDs) <= maxTogether, "booking_ids", "Choose at least one booking.")
		if err := v.Err(); err != nil {
			return err
		}
		rows, err := q.ListHomeBookings(ctx, dbgen.ListHomeBookingsParams{UnitID: unitID, Ids: in.BookingIDs})
		if err != nil {
			return err
		}
		asked := map[uuid.UUID]bool{}
		for _, id := range in.BookingIDs {
			asked[id] = true
		}
		if len(rows) != len(asked) {
			return apperr.NotFound("booking")
		}
		var places []uuid.UUID
		for _, b := range rows {
			if len(places) == 0 || places[len(places)-1] != b.PlaceID {
				if _, err := q.LockPlace(ctx, b.PlaceID); err != nil {
					return err
				}
				places = append(places, b.PlaceID)
			}
			if b.Status != booked && b.Status != requested || !time.Now().Before(b.StartsAt) {
				return errOver
			}
			if err := cancelOne(ctx, q, p, society, b.ID, ptr(int64(0)), in.Reason); err != nil {
				return err
			}
		}
		for _, id := range places {
			// Otherwise the home that leaves could be the first to whom its own time is offered.
			if err := q.LeaveWaitingOf(ctx, dbgen.LeaveWaitingOfParams{PlaceID: id, UnitID: unitID}); err != nil {
				return err
			}
			if err := offerFree(ctx, q, id); err != nil {
				return err
			}
		}
		return nil
	})
}
