package finance

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/approval"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// What was posted never changes. A correction posts the opposite of it, or pays money back, once someone else
// than the person who asked has approved it.
const (
	undoInvoice = "invoice"
	undoPayment = "payment"
	refund      = "refund"
	undoExpense = "expense"
	undoJournal = "journal"
)

type CorrectionListItem struct {
	ID     uuid.UUID `json:"id"`
	Number int32     `json:"number"`
	// Kind says what is undone, or that it is a refund.
	Kind          string    `json:"kind"`
	SubjectNumber int32     `json:"subject_number"`
	UnitCode      *string   `json:"unit_code"`
	AmountMinor   int64     `json:"amount_minor"`
	Reason        string    `json:"reason"`
	Status        string    `json:"status"`
	RequestedBy   string    `json:"requested_by"`
	RequestedAt   time.Time `json:"requested_at"`
}

func (s *Service) Corrections(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[CorrectionListItem], err error) {
	err = accounting.InBook(ctx, s.db, p, bookID, authorization.CorrectionView, func(q *dbgen.Queries, _ dbgen.FinanceBook) error {
		rows, err := q.ListCorrections(ctx, dbgen.ListCorrectionsParams{BookID: bookID, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListCorrectionsRow) (time.Time, uuid.UUID) { return r.RequestedAt, r.ID },
			func(r dbgen.ListCorrectionsRow) CorrectionListItem {
				return CorrectionListItem{r.ID, r.Number, r.Kind, r.SubjectNumber, r.UnitCode, r.AmountMinor, r.Reason, r.Status, r.RequestedByName, r.RequestedAt}
			})
		return err
	})
	return page, err
}

type Correction struct {
	CorrectionListItem
	BookID   uuid.UUID `json:"book_id"`
	Currency string    `json:"currency"`
	// SubjectID is the bill, payment, expense or entry it is about.
	SubjectID uuid.UUID `json:"subject_id"`
	// How a refund is paid.
	MoneyAccount *string             `json:"money_account"`
	Method       *string             `json:"method"`
	Reference    *string             `json:"reference"`
	EntryID      *uuid.UUID          `json:"entry_id"`
	EntryNumber  *int32              `json:"entry_number"`
	Decisions    []approval.Decision `json:"decisions"`
}

func subjectOf(c dbgen.FinanceCorrection) uuid.UUID {
	for _, id := range []*uuid.UUID{c.InvoiceID, c.PaymentID, c.ExpenseID, c.JournalID} {
		if id != nil {
			return *id
		}
	}
	return uuid.Nil
}

func (s *Service) Correction(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Correction, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := q.GetCorrection(ctx, id)
		if err := accounting.Found(err, "correction"); err != nil {
			return err
		}
		c := r.FinanceCorrection
		b, err := accounting.Load(ctx, q, p, c.BookID, authorization.CorrectionView, "correction")
		if err != nil {
			return err
		}
		out = Correction{
			CorrectionListItem: CorrectionListItem{c.ID, c.Number, c.Kind, r.SubjectNumber, r.UnitCode, c.AmountMinor, c.Reason, c.Status, r.RequestedByName, c.RequestedAt},
			BookID:             b.ID, Currency: b.Currency, SubjectID: subjectOf(c), MoneyAccount: r.MoneyAccountName, Method: c.Method, Reference: c.Reference, EntryID: r.EntryID, EntryNumber: r.EntryNumber,
		}
		out.Decisions, err = approval.History(ctx, q, p, approval.Correction, id)
		return err
	})
	return out, err
}

// NewCorrection asks to undo something as a whole, or to pay back part of a payment that no bill used.
type NewCorrection struct {
	Kind      string    `json:"kind"`
	SubjectID uuid.UUID `json:"subject_id"`
	Reason    string    `json:"reason"`
	// The rest is for a refund.
	AmountMinor    int64      `json:"amount_minor"`
	MoneyAccountID *uuid.UUID `json:"money_account_id"`
	Method         *string    `json:"method"`
	Reference      *string    `json:"reference"`
}

func (in *NewCorrection) check() error {
	in.Reason = strings.TrimSpace(in.Reason)
	var v validate.Validator
	v.OneOf("kind", in.Kind, undoInvoice, undoPayment, refund, undoExpense, undoJournal)
	v.Text("reason", in.Reason, 500)
	if in.Kind == refund {
		v.Check(in.MoneyAccountID != nil, "money_account_id", "Choose where the money comes from.")
		method := ""
		if in.Method != nil {
			method = *in.Method
		}
		in.Reference = accounting.MoneyMoved(&v, method, in.Reference, in.AmountMinor)
	} else {
		in.AmountMinor, in.MoneyAccountID, in.Method, in.Reference = 0, nil, nil, nil
	}
	return v.Err()
}

func (s *Service) RequestCorrection(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in NewCorrection, key string) (id uuid.UUID, err error) {
	err = accounting.ChangeBook(ctx, s.db, p, bookID, authorization.CorrectionRequest, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		id, err = accounting.Once(ctx, q, p, "finance.correction.request", key, in, func() (uuid.UUID, error) { return request(ctx, q, p, b, in) })
		return err
	})
	return id, err
}

var errNotCorrectable = apperr.Conflict("NOT_POSSIBLE", "This was already corrected, or is not final yet.")

func request(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, in NewCorrection) (uuid.UUID, error) {
	if err := in.check(); err != nil {
		return uuid.Nil, err
	}
	row := dbgen.CreateCorrectionParams{
		TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, Kind: in.Kind, AmountMinor: in.AmountMinor, MoneyAccountID: in.MoneyAccountID,
		Method: in.Method, Reference: in.Reference, Reason: in.Reason, RequestedBy: p.UserID,
	}
	belongs := func(err error, bookID uuid.UUID, what string) error {
		if err == nil && bookID != b.ID {
			return apperr.NotFound(what)
		}
		return accounting.Found(err, what)
	}
	possible := false
	switch in.Kind {
	case undoInvoice:
		r, err := q.GetInvoice(ctx, in.SubjectID)
		if err := belongs(err, r.FinanceInvoice.BookID, "bill"); err != nil {
			return uuid.Nil, err
		}
		row.InvoiceID, row.AmountMinor = &in.SubjectID, r.FinanceInvoice.TotalMinor
		possible = r.FinanceInvoice.Status == published
	case undoPayment, refund:
		r, err := q.GetPayment(ctx, in.SubjectID)
		if err := belongs(err, r.FinancePayment.BookID, "payment"); err != nil {
			return uuid.Nil, err
		}
		row.PaymentID = &in.SubjectID
		possible = r.FinancePayment.Status == "received"
		if in.Kind == undoPayment {
			if r.FinancePayment.RefundedMinor > 0 {
				return uuid.Nil, apperr.Conflict("REFUNDED", "Part of this payment was paid back, so it cannot be undone.")
			}
			row.AmountMinor = r.FinancePayment.AmountMinor
			break
		}
		if in.AmountMinor > paymentItem(r.FinancePayment, "").LeftMinor {
			return uuid.Nil, accounting.Field("amount_minor", "This is more than what is left of the payment.")
		}
		if _, err := accounting.UsableMoney(ctx, q, b.ID, *in.MoneyAccountID); err != nil {
			return uuid.Nil, err
		}
	case undoExpense:
		r, err := q.GetExpense(ctx, in.SubjectID)
		if err := belongs(err, r.FinanceExpense.BookID, "expense"); err != nil {
			return uuid.Nil, err
		}
		row.ExpenseID, row.AmountMinor = &in.SubjectID, r.FinanceExpense.AmountMinor
		possible = r.FinanceExpense.Status == "paid"
	case undoJournal:
		r, err := q.GetJournal(ctx, in.SubjectID)
		if err := belongs(err, r.FinanceJournal.BookID, "entry"); err != nil {
			return uuid.Nil, err
		}
		if r.FinanceJournal.SourceType != "manual" {
			return uuid.Nil, apperr.Conflict("NOT_MANUAL", "This entry came from a bill, payment or expense. Correct that instead.")
		}
		lines, err := q.ListJournalLines(ctx, in.SubjectID)
		if err != nil {
			return uuid.Nil, err
		}
		for _, l := range lines {
			row.AmountMinor += l.DebitMinor
		}
		row.JournalID = &in.SubjectID
		possible = r.FinanceJournal.Status == "posted" && r.ReversedByID == nil
	}
	if !possible {
		return uuid.Nil, errNotCorrectable
	}
	number, err := accounting.Number(ctx, q, b, "correction", 1)
	if err != nil {
		return uuid.Nil, err
	}
	row.Number = number
	id, err := q.CreateCorrection(ctx, row)
	if database.Violated(err) == "corrections_one_open" {
		return uuid.Nil, apperr.Conflict("ALREADY_ASKED", "A correction of this is already waiting for a decision.")
	}
	if err != nil {
		return uuid.Nil, err
	}
	c, err := q.GetCorrection(ctx, id)
	if err != nil {
		return uuid.Nil, err
	}
	if err := approval.Open(ctx, q, p, deciding(c)); err != nil {
		return uuid.Nil, err
	}
	return id, accounting.Record(ctx, q, p, b, "finance.correction.request", "correction", id, nameOf(c), map[string]any{"reason": in.Reason, "amount_minor": row.AmountMinor})
}

// nameOf says what a correction does, such as "Undo payment 12".
func nameOf(c dbgen.GetCorrectionRow) string {
	what := map[string]string{
		undoInvoice: "Cancel bill %d", undoPayment: "Undo payment %d", refund: "Refund from payment %d", undoExpense: "Undo expense %d", undoJournal: "Undo entry %d",
	}[c.FinanceCorrection.Kind]
	return fmt.Sprintf(what, c.SubjectNumber)
}

func deciding(c dbgen.GetCorrectionRow) approval.Subject {
	f, permission := c.FinanceCorrection, authorization.CorrectionApprove
	if c.ClubID != nil {
		permission = accounting.InClub(permission)
	}
	return approval.Subject{
		Kind: approval.Correction, ID: f.ID, TenantID: f.TenantID, SocietyID: f.SocietyID, ClubID: c.ClubID, Summary: nameOf(c),
		Permission: permission, Path: "/corrections/" + f.ID.String(),
	}
}

// decide closes a correction that waits, and then runs fn in the same transaction.
func (s *Service) decide(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission, outcome string, why *accounting.Reason, fn func(*dbgen.Queries, desk, dbgen.GetCorrectionRow, pgtype.Date) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		c, err := q.GetCorrection(ctx, id)
		if err := accounting.Found(err, "correction"); err != nil {
			return err
		}
		b, err := accounting.Lock(ctx, q, p, c.FinanceCorrection.BookID, permission, "correction")
		if err != nil {
			return err
		}
		var reason *string
		if why != nil {
			if err := why.Check(); err != nil {
				return err
			}
			reason = &why.Reason
		}
		if _, err := approval.Close(ctx, q, p, deciding(c), outcome, reason); err != nil {
			return err
		}
		n, err := q.CloseCorrection(ctx, dbgen.CloseCorrectionParams{Status: outcome, DecidedBy: &p.UserID, ID: id})
		if err := moved(n, err, "This correction was already decided."); err != nil {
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
		if err := fn(q, d, c, today); err != nil {
			return err
		}
		action := map[string]string{approval.Approved: "approve", approval.Rejected: "reject", approval.Withdrawn: "withdraw"}[outcome]
		meta := map[string]any{"amount_minor": c.FinanceCorrection.AmountMinor}
		if reason != nil {
			meta["reason"] = *reason
		}
		return accounting.Record(ctx, q, p, b, "finance.correction."+action, "correction", id, nameOf(c), meta)
	})
}

// useAgain lets a payment count for bills again after nobody wanted to pay it back.
func useAgain(ctx context.Context) func(*dbgen.Queries, desk, dbgen.GetCorrectionRow, pgtype.Date) error {
	return func(q *dbgen.Queries, d desk, c dbgen.GetCorrectionRow, today pgtype.Date) error {
		if c.FinanceCorrection.PaymentID == nil {
			return nil
		}
		pay, err := q.GetPayment(ctx, *c.FinanceCorrection.PaymentID)
		if err != nil {
			return err
		}
		return d.settle(ctx, q, pay.FinancePayment.UnitID, pay.UnitCode, today)
	}
}

func (s *Service) RejectCorrection(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.decide(ctx, p, id, authorization.CorrectionApprove, approval.Rejected, &in, useAgain(ctx))
}

func (s *Service) WithdrawCorrection(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.decide(ctx, p, id, authorization.CorrectionRequest, approval.Withdrawn, nil, useAgain(ctx))
}

func (s *Service) ApproveCorrection(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.decide(ctx, p, id, authorization.CorrectionApprove, approval.Approved, nil,
		func(q *dbgen.Queries, d desk, c dbgen.GetCorrectionRow, today pgtype.Date) error {
			switch f := c.FinanceCorrection; f.Kind {
			case undoInvoice:
				return d.cancelInvoice(ctx, q, f, today)
			case undoPayment:
				return d.undoPayment(ctx, q, f, today)
			case refund:
				return d.refund(ctx, q, f, today)
			case undoExpense:
				if _, err := q.ReverseExpense(ctx, *f.ExpenseID); err != nil {
					return err
				}
				return d.reverse(ctx, q, f, accounting.FromExpense, *f.ExpenseID, today, fmt.Sprintf("Expense %d undone: %s", c.SubjectNumber, f.Reason))
			default:
				return d.post(ctx, q, f, today, fmt.Sprintf("Entry %d undone: %s", c.SubjectNumber, f.Reason), f.JournalID, nil)
			}
		})
}

// post writes the entry of a correction.
func (d desk) post(ctx context.Context, q *dbgen.Queries, c dbgen.FinanceCorrection, on pgtype.Date, narration string, reverses *uuid.UUID, lines []accounting.Line) error {
	_, err := accounting.Post(ctx, q, d.book, accounting.Entry{
		On: on, Source: accounting.FromCorrection, SourceID: c.ID, Narration: narration, Reverses: reverses, Lines: lines, By: d.by,
	})
	return err
}

// reverse posts the opposite of the entry that a bill, payment or expense made.
func (d desk) reverse(ctx context.Context, q *dbgen.Queries, c dbgen.FinanceCorrection, source string, id uuid.UUID, on pgtype.Date, narration string) error {
	entry, err := q.JournalOfSource(ctx, dbgen.JournalOfSourceParams{SourceType: source, SourceID: &id})
	if err != nil {
		return err
	}
	return d.post(ctx, q, c, on, narration, &entry, nil)
}

// cancelInvoice takes a bill back. What was paid on it counts for other bills, or stays as credit.
func (d desk) cancelInvoice(ctx context.Context, q *dbgen.Queries, c dbgen.FinanceCorrection, today pgtype.Date) error {
	r, err := q.GetInvoice(ctx, *c.InvoiceID)
	if err != nil {
		return err
	}
	inv := r.FinanceInvoice
	on := latest(today, inv.IssueOn)
	if err := d.release(ctx, q, dbgen.ListAllocationsParams{InvoiceID: &inv.ID}, inv.UnitID, r.UnitCode, on); err != nil {
		return err
	}
	if err := d.reverse(ctx, q, c, accounting.FromInvoice, inv.ID, on, fmt.Sprintf("Bill %d for %s cancelled: %s", *inv.Number, r.UnitCode, c.Reason)); err != nil {
		return err
	}
	n, err := q.CancelInvoice(ctx, inv.ID)
	if err := moved(n, err, errNotCorrectable.Message); err != nil {
		return err
	}
	if err := d.settle(ctx, q, inv.UnitID, r.UnitCode, on); err != nil {
		return err
	}
	return tellOwners(ctx, q, d.book, inv.UnitID, notification.Announcement{
		Title: fmt.Sprintf("Bill %d for %s was cancelled", *inv.Number, r.UnitCode), Path: "/bills/" + inv.ID.String(), SubjectType: "invoice", SubjectID: inv.ID,
	})
}

// undoPayment is for a cheque that bounced or a mistake. The bills it paid are open again.
func (d desk) undoPayment(ctx context.Context, q *dbgen.Queries, c dbgen.FinanceCorrection, today pgtype.Date) error {
	r, err := q.GetPayment(ctx, *c.PaymentID)
	if err != nil {
		return err
	}
	pay := r.FinancePayment
	if err := d.release(ctx, q, dbgen.ListAllocationsParams{PaymentID: &pay.ID}, pay.UnitID, r.UnitCode, today); err != nil {
		return err
	}
	if err := d.reverse(ctx, q, c, accounting.FromPayment, pay.ID, today, fmt.Sprintf("Payment %d from %s undone: %s", pay.Number, r.UnitCode, c.Reason)); err != nil {
		return err
	}
	n, err := q.ReversePayment(ctx, pay.ID)
	if err := moved(n, err, errNotCorrectable.Message); err != nil {
		return err
	}
	if err := d.settle(ctx, q, pay.UnitID, r.UnitCode, today); err != nil {
		return err
	}
	return tellOwners(ctx, q, d.book, pay.UnitID, notification.Announcement{
		Title: fmt.Sprintf("Payment %d for %s no longer counts", pay.Number, r.UnitCode), Path: "/payments/" + pay.ID.String(), SubjectType: "payment", SubjectID: pay.ID,
	})
}

func (d desk) refund(ctx context.Context, q *dbgen.Queries, c dbgen.FinanceCorrection, today pgtype.Date) error {
	r, err := q.GetPayment(ctx, *c.PaymentID)
	if err != nil {
		return err
	}
	pay := r.FinancePayment
	money, err := accounting.UsableMoney(ctx, q, d.book.ID, *c.MoneyAccountID)
	if err != nil {
		return err
	}
	if err := q.RefundPayment(ctx, dbgen.RefundPaymentParams{AmountMinor: c.AmountMinor, ID: pay.ID}); err != nil {
		if database.Violated(err) == "payments_not_overused" {
			return apperr.Conflict("NOT_POSSIBLE", "This is more than what is left of the payment.")
		}
		return err
	}
	if err := d.post(ctx, q, c, today, fmt.Sprintf("Refund from payment %d to %s: %s", pay.Number, r.UnitCode, c.Reason), nil, []accounting.Line{
		accounting.Debit(d.credit, c.AmountMinor).For(pay.UnitID), accounting.CreditTo(money, c.AmountMinor),
	}); err != nil {
		return err
	}
	if err := d.settle(ctx, q, pay.UnitID, r.UnitCode, today); err != nil {
		return err
	}
	return tellOwners(ctx, q, d.book, pay.UnitID, notification.Announcement{
		Title: "There is a refund for " + r.UnitCode, Path: "/payments/" + pay.ID.String(), SubjectType: "payment", SubjectID: pay.ID,
	})
}
