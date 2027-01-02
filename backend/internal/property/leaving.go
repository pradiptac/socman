package property

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
)

// Leaving is what is still open when a household leaves a unit. It only informs: the application stops nobody from
// moving out, because whether a society may is a question of law. See ADR-0067.
type Leaving struct {
	// Currency is null as long as the society keeps no books here. The amounts are then zero.
	Currency     *string `json:"currency"`
	DueMinor     int64   `json:"due_minor"`
	OverdueMinor int64   `json:"overdue_minor"`
	// CreditMinor was paid ahead.
	CreditMinor int64          `json:"credit_minor"`
	Deposits    []DepositHeld  `json:"deposits"`
	Bookings    []BookingAhead `json:"bookings"`
}

type DepositHeld struct {
	ID        uuid.UUID `json:"id"`
	Number    int32     `json:"number"`
	Purpose   string    `json:"purpose"`
	HeldMinor int64     `json:"held_minor"`
}

type BookingAhead struct {
	ID        uuid.UUID `json:"id"`
	PlaceName string    `json:"place_name"`
	StartsAt  time.Time `json:"starts_at"`
	Status    string    `json:"status"`
	// Billed ones are paid for on a bill, which has to be lowered instead.
	Billed bool `json:"billed"`
}

// Leaving is for those who record who lives where. They see totals here, and not the bills or the book.
func (s *Service) Leaving(ctx context.Context, p *authorization.Principal, unitID uuid.UUID) (out Leaving, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		u, _, err := loadUnit(ctx, q, p, unitID, authorization.UnitManage)
		if err != nil {
			return err
		}
		today, err := q.SocietyToday(ctx, u.SocietyID)
		if err != nil {
			return err
		}
		money, err := q.GetLeaving(ctx, dbgen.GetLeavingParams{UnitID: unitID, Today: today, SocietyID: u.SocietyID})
		if err == nil {
			out.Currency, out.DueMinor, out.OverdueMinor, out.CreditMinor = &money.Currency, money.DueMinor, money.OverdueMinor, money.CreditMinor
		} else if !database.IsNoRows(err) {
			return err
		}
		deposits, err := q.ListDepositsHeld(ctx, unitID)
		if err != nil {
			return err
		}
		out.Deposits = httpx.Convert(deposits, func(d dbgen.ListDepositsHeldRow) DepositHeld { return DepositHeld(d) })
		bookings, err := q.ListBookingsAhead(ctx, unitID)
		out.Bookings = httpx.Convert(bookings, func(b dbgen.ListBookingsAheadRow) BookingAhead { return BookingAhead(b) })
		return err
	})
	return out, err
}
