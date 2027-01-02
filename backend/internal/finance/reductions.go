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

// proposeWithoutLateFee asks to take late fees off that a payment would have prevented if it had been entered when it
// arrived. That is only so when nothing was overdue any more with it. All else is for a person to judge. See ADR-0066.
func proposeWithoutLateFee(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, pay dbgen.FinancePayment) error {
	fees, err := q.ListLateFeesSince(ctx, dbgen.ListLateFeesSinceParams{
		BookID: b.ID, UnitID: pay.UnitID, ReceivedOn: pay.ReceivedOn, PaymentID: pay.ID, GraceDays: int32(b.LateFeeGraceDays),
	})
	for _, f := range fees {
		if f.OverdueMinor > 0 || f.WithoutMinor == 0 {
			continue
		}
		if _, err := request(ctx, q, p, b, NewCorrection{
			Kind: creditNote, SubjectID: f.InvoiceID, Lines: []LineReduction{{f.LineID, f.FeeMinor}}, promptedBy: &pay.ID,
			Reason: fmt.Sprintf("Payment %d arrived on %s, before this bill, and was entered later. With it nothing was overdue.", pay.Number, pay.ReceivedOn.Time.Format("2 January 2006")),
		}); err != nil {
			return err
		}
	}
	return err
}

// withoutLateFee finds a unit whose bill would go out with a late fee that a payment entered since then has made wrong.
// Empty is none.
func withoutLateFee(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, run uuid.UUID) (string, error) {
	since, err := q.ListPaymentsSinceRun(ctx, run)
	if err != nil {
		return "", err
	}
	for _, pay := range since {
		fees, err := q.ListLateFeesSince(ctx, dbgen.ListLateFeesSinceParams{
			BookID: b.ID, UnitID: pay.UnitID, ReceivedOn: pay.ReceivedOn, PaymentID: pay.ID, GraceDays: int32(b.LateFeeGraceDays), RunID: &run,
		})
		if err != nil {
			return "", err
		}
		for _, f := range fees {
			if f.OverdueMinor == 0 && f.WithoutMinor > 0 {
				return pay.UnitCode, nil
			}
		}
	}
	return "", nil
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

// makeRoom takes back what payments paid of a bill beyond the part that is left after something was taken off it.
func (d desk) makeRoom(ctx context.Context, q *dbgen.Queries, inv dbgen.FinanceInvoice, unitCode string, beyond int64, on pgtype.Date) error {
	paid, err := q.ListAllocations(ctx, dbgen.ListAllocationsParams{InvoiceID: &inv.ID})
	if err != nil {
		return err
	}
	// Money for one purpose cannot pay more than what is left of that, so it goes back first, and as much as that takes.
	shares, err := q.ListPurposeShares(ctx, []uuid.UUID{inv.ID})
	if err != nil {
		return err
	}
	over := map[uuid.UUID]int64{}
	for _, x := range shares {
		over[x.AccountID] = x.UsedMinor - x.ShareMinor
	}
	takeBack := func(a *dbgen.ListAllocationsRow, part int64) error {
		a.AmountMinor -= part
		beyond -= part
		return d.move(ctx, q, a.PaymentID, inv.ID, inv.UnitID, -part, on, fmt.Sprintf("Payment %d no longer used for bill %s of %s", a.PaymentNumber, a.InvoiceLabel, unitCode))
	}
	for i := len(paid) - 1; i >= 0; i-- { // The latest payment first.
		a := &paid[i]
		if a.PurposeAccountID == nil {
			continue
		}
		if part := min(over[*a.PurposeAccountID], a.AmountMinor); part > 0 {
			over[*a.PurposeAccountID] -= part
			if err := takeBack(a, part); err != nil {
				return err
			}
		}
	}
	// Then money that can pay something else, and only at the end more of what is meant for one purpose.
	for _, purpose := range []bool{false, true} {
		for i := len(paid) - 1; i >= 0; i-- {
			if part := min(beyond, paid[i].AmountMinor); part > 0 && (paid[i].PurposeAccountID != nil) == purpose {
				if err := takeBack(&paid[i], part); err != nil {
					return err
				}
			}
		}
	}
	return nil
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
	if err := d.makeRoom(ctx, q, inv, r.UnitCode, c.AmountMinor-inv.OpenMinor, on); err != nil {
		return err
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
	what := map[string]string{creditNote: "Credit note for bill %s of %s: %s", discount: "Discount on bill %s of %s: %s"}[c.Kind]
	if err := d.post(ctx, q, c, on, fmt.Sprintf(what, *inv.Label, r.UnitCode, c.Reason), nil, entry); err != nil {
		return err
	}
	if err := q.ReduceInvoice(ctx, dbgen.ReduceInvoiceParams{AmountMinor: c.AmountMinor, LateFeeMinor: lateFees, ID: inv.ID}); err != nil {
		return err
	}
	if err := d.settle(ctx, q, inv.UnitID, r.UnitCode, on); err != nil {
		return err
	}
	return tellOwners(ctx, q, d.book, inv.UnitID, notification.Announcement{
		Title: fmt.Sprintf("Bill %s for %s is lower now", *inv.Label, r.UnitCode), Path: "/bills/" + inv.ID.String(), SubjectType: "invoice", SubjectID: inv.ID,
	})
}
