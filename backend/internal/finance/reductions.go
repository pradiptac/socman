package finance

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/approval"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
)

// reducible checks that no line of a bill loses more than is left of it.
func reducible(ctx context.Context, q *dbgen.Queries, in NewCorrection) error {
	lines, err := q.ListInvoiceLines(ctx, in.SubjectID)
	if err != nil {
		return err
	}
	left := map[uuid.UUID]int64{}
	for _, l := range lines {
		left[l.ID] = l.AmountMinor - l.CreditedMinor
	}
	for _, l := range in.Lines {
		if rest, ok := left[l.LineID]; !ok {
			return accounting.Field("lines", "Choose lines of this bill.")
		} else if l.AmountMinor > rest {
			return accounting.Field("lines", "This is more than what is left of a line.")
		}
	}
	return nil
}

// reduceNow lets a small reduction take effect without a second person. See ADR-0046.
func reduceNow(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, c dbgen.GetCorrectionRow) error {
	f := c.FinanceCorrection
	if _, err := q.CloseCorrection(ctx, dbgen.CloseCorrectionParams{Status: approval.Approved, DecidedBy: &p.UserID, ID: f.ID}); err != nil {
		return err
	}
	today, err := accounting.Today(ctx, q, b.SocietyID)
	if err != nil {
		return err
	}
	d, err := openDesk(ctx, q, b, p.UserID)
	if err != nil {
		return err
	}
	if err := d.reduce(ctx, q, f, today); err != nil {
		return err
	}
	return accounting.Record(ctx, q, p, b, "finance.bill.reduce", "correction", f.ID, nameOf(c), map[string]any{"reason": f.Reason, "amount_minor": f.AmountMinor, "within_limit": true})
}

// reduce takes something off a bill. What was paid beyond the rest counts for other bills, or stays as credit.
func (d desk) reduce(ctx context.Context, q *dbgen.Queries, c dbgen.FinanceCorrection, today pgtype.Date) error {
	r, err := q.GetInvoice(ctx, *c.InvoiceID)
	if err != nil {
		return err
	}
	inv := r.FinanceInvoice
	if inv.Status != published || c.AmountMinor > inv.TotalMinor-inv.CreditedMinor {
		return errNotCorrectable
	}
	on := latest(today, inv.IssueOn)
	if beyond := c.AmountMinor - inv.OpenMinor; beyond > 0 {
		paid, err := q.ListAllocations(ctx, dbgen.ListAllocationsParams{InvoiceID: &inv.ID})
		if err != nil {
			return err
		}
		for i := len(paid) - 1; i >= 0 && beyond > 0; i-- { // The latest payment first.
			a := paid[i]
			part := min(beyond, a.AmountMinor)
			if err := d.move(ctx, q, a.PaymentID, inv.ID, inv.UnitID, -part, on,
				fmt.Sprintf("Payment %d no longer used for bill %d of %s", a.PaymentNumber, a.InvoiceNumber, r.UnitCode)); err != nil {
				return err
			}
			beyond -= part
		}
	}
	lines, err := q.ListCorrectionLines(ctx, c.ID)
	if err != nil {
		return err
	}
	entry, lateFees := make([]accounting.Line, 0, len(lines)+1), int64(0)
	for _, l := range lines {
		entry = append(entry, accounting.Debit(l.AccountID, l.AmountMinor))
		if l.Kind == lineLateFee {
			lateFees += l.AmountMinor
		}
	}
	entry = append(entry, accounting.CreditTo(d.dues, c.AmountMinor).For(inv.UnitID))
	what := map[string]string{creditNote: "Credit note for bill %d of %s: %s", discount: "Discount on bill %d of %s: %s"}[c.Kind]
	if err := d.post(ctx, q, c, on, fmt.Sprintf(what, *inv.Number, r.UnitCode, c.Reason), nil, entry); err != nil {
		return err
	}
	if err := q.ReduceInvoice(ctx, dbgen.ReduceInvoiceParams{AmountMinor: c.AmountMinor, LateFeeMinor: lateFees, ID: inv.ID}); err != nil {
		return err
	}
	if err := d.settle(ctx, q, inv.UnitID, r.UnitCode, on); err != nil {
		return err
	}
	return tellOwners(ctx, q, d.book, inv.UnitID, notification.Announcement{
		Title: fmt.Sprintf("Bill %d for %s is lower now", *inv.Number, r.UnitCode), Path: "/bills/" + inv.ID.String(), SubjectType: "invoice", SubjectID: inv.ID,
	})
}
