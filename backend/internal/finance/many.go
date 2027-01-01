package finance

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
)

// errUndo takes back what a check wrote.
var errUndo = errors.New("only checked")

type reference struct {
	unit         uuid.UUID
	method, text string
}

type sameDay struct {
	unit   uuid.UUID
	day    string
	amount int64
	method string
}

// RecordPayments records many payments in one go, or none. Each goes through what a typed one goes through. Wrong has
// what stands in the way, by the place in the list. Without save, it only looks. Nobody hears of it then.
func (s *Service) RecordPayments(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, list []NewPayment, save bool, key string) (wrong map[int]*apperr.Error, err error) {
	wrong = map[int]*apperr.Error{}
	err = accounting.ChangeBook(ctx, s.db, p, bookID, authorization.PaymentRecord, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		if b.ClubID != nil { // A club has payments of members, not of units.
			return apperr.NotFound("book")
		}
		work := func() (uuid.UUID, error) {
			if err := twice(ctx, q, b, list, wrong); err != nil {
				return uuid.Nil, err
			}
			for i, in := range list {
				if wrong[i] != nil {
					continue
				}
				// These are mistakes of the row. The database has refused nothing, so the next row can be looked at. Its
				// own check of the month would end the transaction, so that is asked first.
				var mistake *apperr.Error
				if in.ReceivedOn.Valid {
					if err := accounting.OpenOn(ctx, q, b.ID, in.ReceivedOn); errors.As(err, &mistake) {
						wrong[i] = mistake
						continue
					} else if err != nil {
						return uuid.Nil, err
					}
				}
				if _, err := record(ctx, q, p, b, in); errors.As(err, &mistake) {
					wrong[i] = mistake
				} else if err != nil {
					return uuid.Nil, err
				}
			}
			if !save || len(wrong) > 0 {
				return uuid.Nil, errUndo
			}
			return b.ID, accounting.Record(ctx, q, p, b, "finance.payment.upload", "book", b.ID, b.Name, map[string]any{"payments": len(list)})
		}
		if !save {
			_, err := work()
			return err
		}
		_, err := accounting.Once(ctx, q, p, "finance.payment.upload", key, list, work)
		return err
	})
	if errors.Is(err, errUndo) {
		err = nil
	}
	return wrong, err
}

// twice finds payments that are recorded already, or stand in the list two times. The database would stop at the first.
func twice(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, list []NewPayment, wrong map[int]*apperr.Error) error {
	var texts []string
	var days []pgtype.Date
	for _, in := range list {
		if in.Reference != nil {
			texts = append(texts, strings.ToLower(strings.TrimSpace(*in.Reference)))
		} else if in.ReceivedOn.Valid {
			days = append(days, in.ReceivedOn)
		}
	}
	known := map[reference]bool{}
	if len(texts) > 0 {
		rows, err := q.ListKnownReferences(ctx, dbgen.ListKnownReferencesParams{MoneyAccountID: list[0].MoneyAccountID, References: texts})
		if err != nil {
			return err
		}
		for _, r := range rows {
			known[reference{r.UnitID, r.Method, r.Reference}] = true
		}
	}
	like := map[sameDay]bool{}
	if len(days) > 0 {
		rows, err := q.ListPaymentsLike(ctx, dbgen.ListPaymentsLikeParams{BookID: b.ID, Days: days})
		if err != nil {
			return err
		}
		for _, r := range rows {
			like[sameDay{r.UnitID, r.ReceivedOn.Time.Format(time.DateOnly), r.AmountMinor, r.Method}] = true
		}
	}
	for i, in := range list {
		if in.Reference != nil {
			r := reference{in.UnitID, in.Method, strings.ToLower(strings.TrimSpace(*in.Reference))}
			if known[r] {
				wrong[i] = apperr.Invalid(apperr.Detail{Field: "reference", Message: "A payment with this reference is already recorded for this unit."})
			}
			known[r] = true
			continue
		}
		d := sameDay{in.UnitID, in.ReceivedOn.Time.Format(time.DateOnly), in.AmountMinor, in.Method}
		if like[d] {
			wrong[i] = apperr.Invalid(apperr.Detail{
				Field: "unit_id", Message: "The same amount of this unit on the same day is there already. Delete this row. If it is another payment, enter it by hand.",
			})
		}
		like[d] = true
	}
	return nil
}
