package finance

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
)

// What is bought counts as spent when its bill comes. At the end of each month the value of what is in the store goes
// into the books, and the difference to the month before shows how much was used or is still there. A society switches
// this on together with its accountant. See ADR-0079.
const eventStore = "finance.value_store"

// StoreValue is what the books and the store say about each other.
type StoreValue struct {
	On bool `json:"on"`
	// Month is the month that ended last, and ValueMinor what was in the store at its end.
	Month      pgtype.Date `json:"month"`
	ValueMinor int64       `json:"value_minor"`
	// WithoutPrice counts the parts that are there and have no price. They count as nothing.
	WithoutPrice int64 `json:"without_price"`
	// BookMinor is the value in the books at the end of that month.
	BookMinor int64 `json:"book_minor"`
	// EntryID is the entry that waits to be posted.
	EntryID *uuid.UUID `json:"entry_id"`
}

func storeValue(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook) (out StoreValue, err error) {
	today, err := accounting.Today(ctx, q, b.SocietyID)
	if err != nil {
		return out, err
	}
	first := today.Time.AddDate(0, 0, 1-today.Time.Day())
	out.On, out.Month = b.StoreBy != nil, accounting.Day(first.AddDate(0, -1, 0))
	until, purpose := accounting.Day(first.AddDate(0, 0, -1)), accounting.Store
	v, err := q.ValueOfStore(ctx, dbgen.ValueOfStoreParams{BookID: b.ID, Until: until})
	if err != nil {
		return out, err
	}
	out.ValueMinor, out.WithoutPrice = v.ValueMinor, v.WithoutPrice
	if out.BookMinor, err = q.BalanceOfPurpose(ctx, dbgen.BalanceOfPurposeParams{BookID: b.ID, Purpose: &purpose, Until: until}); err != nil {
		return out, err
	}
	rows, err := q.StandingEntries(ctx, dbgen.StandingEntriesParams{SourceID: b.ID, Kinds: []string{accounting.FromStore}})
	for _, r := range rows {
		if r.Status == "draft" {
			out.EntryID = &r.ID
		}
	}
	return out, err
}

func (s *Service) StoreValue(ctx context.Context, p *authorization.Principal, bookID uuid.UUID) (out StoreValue, err error) {
	err = accounting.InBook(ctx, s.db, p, bookID, authorization.JournalView, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		out, err = storeValue(ctx, q, b)
		return err
	})
	return out, err
}

type StoreSwitch struct {
	On bool `json:"on"`
}

// SwitchStore starts or stops it. The value that is in the books stays there when it stops.
func (s *Service) SwitchStore(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in StoreSwitch) error {
	return accounting.ChangeBook(ctx, s.db, p, bookID, authorization.BookManage, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		if in.On == (b.StoreBy != nil) {
			return nil
		}
		row := dbgen.SetStoreInBooksParams{ID: b.ID}
		if in.On {
			now, err := storeValue(ctx, q, b)
			if err != nil {
				return err
			}
			// It begins with the month that runs now.
			row.StoreBy, row.StoreMonth = &p.UserID, now.Month
		}
		if err := q.SetStoreInBooks(ctx, row); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.store.switch", "book", b.ID, b.Name, map[string]any{"on": in.On})
	})
}

var errStoreSame = apperr.Conflict("NOTHING_CHANGED", "The books already have this value.")

// enterStore proposes the entry that brings the books to the value of the store.
func enterStore(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, by uuid.UUID) (uuid.UUID, error) {
	now, err := storeValue(ctx, q, b)
	if err != nil {
		return uuid.Nil, err
	}
	if now.EntryID != nil {
		return uuid.Nil, apperr.Conflict("ALREADY_WAITING", "An entry for the store is already waiting to be posted.")
	}
	more := now.ValueMinor - now.BookMinor
	if more == 0 {
		return uuid.Nil, errStoreSame
	}
	asset, err := accounting.AccountOf(ctx, q, b, accounting.Store)
	if err != nil {
		return uuid.Nil, err
	}
	cost, err := accounting.AccountOf(ctx, q, b, accounting.StoreUsed)
	if err != nil {
		return uuid.Nil, err
	}
	lines := []accounting.Line{accounting.Debit(asset, more), accounting.CreditTo(cost, more)}
	if more < 0 {
		lines = []accounting.Line{accounting.Debit(cost, -more), accounting.CreditTo(asset, -more)}
	}
	return accounting.Propose(ctx, q, b, accounting.Entry{
		On: accounting.Day(now.Month.Time.AddDate(0, 1, -1)), Source: accounting.FromStore, SourceID: b.ID,
		Narration: "Parts in the store at the end of " + now.Month.Time.Format("January 2006"), By: by, Lines: lines,
	})
}

// EnterStore does it at once for the month that ended last, such as after prices were corrected.
func (s *Service) EnterStore(ctx context.Context, p *authorization.Principal, bookID uuid.UUID) error {
	return accounting.ChangeBook(ctx, s.db, p, bookID, authorization.JournalCreate, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		if b.StoreBy == nil {
			return apperr.Conflict("SWITCHED_OFF", "Switch on first that the value of the store goes into the books.")
		}
		id, err := enterStore(ctx, q, b, p.UserID)
		if err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.store.enter", "journal", id, b.Name, nil)
	})
}

// ValueDue queues every store whose month has ended.
func ValueDue(ctx context.Context, q *dbgen.Queries) error {
	books, err := q.ListBooksToValue(ctx)
	if err != nil {
		return err
	}
	for _, b := range books {
		if err := q.MarkStoreValued(ctx, dbgen.MarkStoreValuedParams{Month: b.Month, ID: b.ID}); err != nil {
			return err
		}
		if err := outbox.Add(ctx, q, outbox.Event{TenantID: &b.TenantID, Type: eventStore, AggregateType: "book", AggregateID: b.ID, Payload: struct{}{}}); err != nil {
			return err
		}
	}
	return nil
}

// valueStore works a month out. When nothing changed, or the month is closed or an older entry still waits, the next
// month makes up for it, because each entry brings the books to what is there.
func valueStore(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	b, err := q.LockBook(ctx, e.AggregateID)
	if err != nil || b.StoreBy == nil {
		return err
	}
	_, err = enterStore(ctx, q, b, *b.StoreBy)
	var refused *apperr.Error
	if errors.As(err, &refused) {
		return nil
	}
	return err
}
