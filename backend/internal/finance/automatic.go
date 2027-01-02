package finance

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/property"
)

// The application prepares bills on the day that a society chose, and when a household moves. They are drafts:
// a person looks at them, and a second one approves them, as always.
const eventAutoBill = "finance.auto_bill"

type autoBill struct {
	Month pgtype.Date `json:"month"`
}

// PrepareDue queues the bills of the month for every society whose day has come.
func PrepareDue(ctx context.Context, q *dbgen.Queries) error {
	books, err := q.ListBooksToBill(ctx)
	if err != nil {
		return err
	}
	for _, b := range books {
		if err := q.MarkAutoBilled(ctx, dbgen.MarkAutoBilledParams{Month: b.Month, ID: b.ID}); err != nil {
			return err
		}
		if err := outbox.Add(ctx, q, outbox.Event{TenantID: &b.TenantID, Type: eventAutoBill, AggregateType: "book", AggregateID: b.ID, Payload: autoBill{b.Month}}); err != nil {
			return err
		}
	}
	return nil
}

func prepareMonth(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	var due autoBill
	if err := json.Unmarshal(e.Payload, &due); err != nil {
		return err
	}
	b, err := q.LockBook(ctx, e.AggregateID)
	if err != nil || b.AutoBillBy == nil {
		return err
	}
	if err := prepareOthers(ctx, q, b, due.Month, *b.AutoBillBy); err != nil {
		return err
	}
	there, err := q.MonthHasRun(ctx, dbgen.MonthHasRunParams{BookID: b.ID, Month: due.Month})
	if err != nil || there {
		return err
	}
	today, err := accounting.Today(ctx, q, b.SocietyID)
	if err != nil {
		return err
	}
	in := NewRun{Month: due.Month, IssueOn: today}
	id, err := prepareAlone(ctx, q, b, in, *b.AutoBillBy, nil)
	month := due.Month.Time.Format("January 2006")
	if errors.Is(err, errNothing) {
		return tellBillers(ctx, q, b, "No bills were prepared for "+month+", because no charge applies", "/billing", "book", b.ID)
	}
	if err != nil {
		return err
	}
	return tellBillers(ctx, q, b, "The bills for "+month+" are prepared. Check them and send them for approval", "/billing/"+id.String(), "billing_run", id)
}

var errNothing = errors.New("no unit has anything to pay")

// prepareAlone writes a draft in the name of the person who switched this on.
func prepareAlone(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, in NewRun, by uuid.UUID, because *move) (uuid.UUID, error) {
	if err := in.check(ctx, q, b); err != nil {
		return uuid.Nil, err
	}
	if in.Month.Valid {
		all, err := charges(ctx, q, b.ID)
		if err != nil {
			return uuid.Nil, err
		}
		any := false
		for _, c := range all {
			any = any || c.counts(in.Month.Time)
		}
		if waiting, err := q.ListBookingsToBill(ctx, &b.ID); err != nil {
			return uuid.Nil, err
		} else if !any && len(waiting) == 0 {
			return uuid.Nil, errNothing
		}
	}
	return startRun(ctx, q, &authorization.Principal{UserID: by, TenantID: b.TenantID, SocietyID: b.SocietyID}, b, in, because)
}

func tellBillers(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, title, path, kind string, id uuid.UUID) error {
	return notification.Announce(ctx, q, b.TenantID, notification.Announcement{
		SocietyID: b.SocietyID, Topic: notification.Bills, Title: title, Path: path, SubjectType: kind, SubjectID: id,
		Permission: authorization.InvoiceCreate, AccountWide: true,
	})
}

// longAgo is when a move is too old to charge for. A society that starts keeping its books here should not
// get bills for everyone who moved before.
const longAgo = 60 * 24 * time.Hour

// chargeForMove prepares the bill of a household that moved in or out.
func chargeForMove(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	var m property.Moved
	if err := json.Unmarshal(e.Payload, &m); err != nil {
		return err
	}
	books, err := q.ListBooks(ctx, dbgen.ListBooksParams{SocietyID: m.SocietyID})
	if err != nil || len(books) == 0 {
		return err
	}
	b, err := q.LockBook(ctx, books[0].FinanceBook.ID)
	if err != nil {
		return err
	}
	amount, title := b.MoveInMinor, "Moving in"
	if m.Kind == property.MovedOut {
		amount, title = b.MoveOutMinor, "Moving out"
	}
	if amount == nil || b.MoveAccountID == nil || time.Since(m.On.Time) > longAgo {
		return nil
	}
	unit, err := q.GetUnit(ctx, m.UnitID)
	if err != nil || unit.Status != "active" {
		return err
	}
	there, err := q.MoveHasRun(ctx, dbgen.MoveHasRunParams{OccupancyID: e.AggregateID, Moved: m.Kind})
	if err != nil || there {
		return err
	}
	today, err := accounting.Today(ctx, q, b.SocietyID)
	if err != nil {
		return err
	}
	id, err := prepareAlone(ctx, q, b, NewRun{
		Title: title + ": " + m.UnitCode, IssueOn: today,
		Extra: []Extra{{Description: title, AccountID: *b.MoveAccountID, Units: []UnitAmount{{UnitID: m.UnitID, AmountMinor: *amount}}}},
	}, m.By, &move{e.AggregateID, m.Kind})
	var refused *apperr.Error
	if errors.As(err, &refused) { // Such as an income account that was closed.
		return tellBillers(ctx, q, b, "No bill could be prepared for the move of "+m.UnitCode+". Check the settings of the bills", "/book-settings", "book", b.ID)
	}
	if err != nil {
		return err
	}
	return tellBillers(ctx, q, b, "The charge for the move of "+m.UnitCode+" is prepared. Check it and send it for approval", "/billing/"+id.String(), "billing_run", id)
}
