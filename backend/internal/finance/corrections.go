package finance

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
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
	// These take something off a bill: because it was wrong, or because the society lets it go.
	creditNote = "credit_note"
	discount   = "discount"
	// These end a deposit, in part or as a whole.
	undoDeposit   = "deposit"
	returnDeposit = "deposit_return"
	keepDeposit   = "deposit_keep"
	// The bills and payments of those who own no home.
	undoPayerBill    = "payer_bill"
	undoPayerPayment = "payer_payment"
	// This takes something off such a bill. A second person always decides.
	lowerPayerBill = "payer_credit"
)

func reduces(kind string) bool {
	return kind == creditNote || kind == discount || kind == lowerPayerBill
}

type CorrectionListItem struct {
	ID     uuid.UUID `json:"id"`
	Number int32     `json:"number"`
	// Kind says what is undone, or that it is a refund.
	Kind          string `json:"kind"`
	SubjectNumber int32  `json:"subject_number"`
	// SubjectLabel is the number as people see it, with what stands before it on a bill.
	SubjectLabel string  `json:"subject_label"`
	UnitCode     *string `json:"unit_code"`
	// Payer is who it is about when that is not a home.
	Payer       *string   `json:"payer"`
	AmountMinor int64     `json:"amount_minor"`
	Reason      string    `json:"reason"`
	Status      string    `json:"status"`
	RequestedBy string    `json:"requested_by"`
	RequestedAt time.Time `json:"requested_at"`
}

func (s *Service) Corrections(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[CorrectionListItem], err error) {
	err = accounting.InBook(ctx, s.db, p, bookID, authorization.CorrectionView, func(q *dbgen.Queries, _ dbgen.FinanceBook) error {
		rows, err := q.ListCorrections(ctx, dbgen.ListCorrectionsParams{BookID: bookID, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListCorrectionsRow) (time.Time, uuid.UUID) { return r.RequestedAt, r.ID },
			func(r dbgen.ListCorrectionsRow) CorrectionListItem {
				return CorrectionListItem{r.ID, r.Number, r.Kind, r.SubjectNumber, labelOf(r.BillLabel, r.SubjectNumber), r.UnitCode, r.PayerName, r.AmountMinor, r.Reason, r.Status, r.RequestedByName, r.RequestedAt}
			})
		return err
	})
	return page, err
}

type Correction struct {
	CorrectionListItem
	BookID   uuid.UUID `json:"book_id"`
	Currency string    `json:"currency"`
	// SubjectID is the bill, payment, expense, entry or deposit it is about.
	SubjectID uuid.UUID `json:"subject_id"`
	// How money is paid back.
	MoneyAccount *string `json:"money_account"`
	Method       *string `json:"method"`
	Reference    *string `json:"reference"`
	// Account is what a deposit becomes that the society keeps.
	Account *string `json:"account"`
	// Lines are what is taken off a bill, and WithinLimit says that this needed nobody else.
	Lines       []CorrectionLine    `json:"lines"`
	WithinLimit bool                `json:"within_limit"`
	EntryID     *uuid.UUID          `json:"entry_id"`
	EntryNumber *int32              `json:"entry_number"`
	Decisions   []approval.Decision `json:"decisions"`
}

type CorrectionLine struct {
	Description string `json:"description"`
	AmountMinor int64  `json:"amount_minor"`
}

func labelOf(bill *string, number int32) string {
	if bill != nil {
		return *bill
	}
	return strconv.Itoa(int(number))
}

func subjectOf(c dbgen.FinanceCorrection) uuid.UUID {
	for _, id := range []*uuid.UUID{c.InvoiceID, c.PaymentID, c.ExpenseID, c.JournalID, c.DepositID, c.PayerBillID, c.PayerPaymentID} {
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
			CorrectionListItem: CorrectionListItem{c.ID, c.Number, c.Kind, r.SubjectNumber, labelOf(r.BillLabel, r.SubjectNumber), r.UnitCode, r.PayerName, c.AmountMinor, c.Reason, c.Status, r.RequestedByName, c.RequestedAt},
			BookID:             b.ID, Currency: b.Currency, SubjectID: subjectOf(c), MoneyAccount: r.MoneyAccountName, Method: c.Method, Reference: c.Reference, EntryID: r.EntryID, EntryNumber: r.EntryNumber,
			Account: r.AccountName, WithinLimit: c.WithinLimit,
		}
		lines, err := q.ListCorrectionLines(ctx, id)
		if err != nil {
			return err
		}
		out.Lines = httpx.Convert(lines, func(l dbgen.ListCorrectionLinesRow) CorrectionLine {
			return CorrectionLine{l.Description, l.AmountMinor}
		})
		if c.Kind == lowerPayerBill {
			lines, err := q.ListPayerCorrectionLines(ctx, id)
			if err != nil {
				return err
			}
			out.Lines = httpx.Convert(lines, func(l dbgen.ListPayerCorrectionLinesRow) CorrectionLine {
				return CorrectionLine{l.Description, l.AmountMinor}
			})
		}
		out.Decisions, err = approval.History(ctx, q, p, approval.Correction, id)
		return err
	})
	return out, err
}

// NewCorrection asks to undo something as a whole, to take something off a bill, or to pay money back.
type NewCorrection struct {
	Kind      string    `json:"kind"`
	SubjectID uuid.UUID `json:"subject_id"`
	Reason    string    `json:"reason"`
	// Lines are for a credit note or a discount: how much comes off which lines of the bill.
	Lines []LineReduction `json:"lines"`
	// AmountMinor is for a refund, and for a deposit that is paid back or kept.
	AmountMinor int64 `json:"amount_minor"`
	// How the money is paid back.
	MoneyAccountID *uuid.UUID `json:"money_account_id"`
	Method         *string    `json:"method"`
	Reference      *string    `json:"reference"`
	// AccountID is the income that a deposit becomes which the society keeps.
	AccountID *uuid.UUID `json:"account_id"`
	// promptedBy is the payment for which the application proposes this itself. A second person decides, however small it is.
	promptedBy *uuid.UUID
}

type LineReduction struct {
	LineID      uuid.UUID `json:"line_id"`
	AmountMinor int64     `json:"amount_minor"`
}

func (in *NewCorrection) check() error {
	in.Reason = strings.TrimSpace(in.Reason)
	var v validate.Validator
	v.OneOf("kind", in.Kind, undoInvoice, undoPayment, refund, undoExpense, undoJournal, creditNote, discount, undoDeposit, returnDeposit, keepDeposit, undoPayerBill, undoPayerPayment, lowerPayerBill)
	v.Text("reason", in.Reason, 500)
	if !reduces(in.Kind) {
		in.Lines = nil
	}
	if in.Kind != keepDeposit {
		in.AccountID = nil
	}
	switch in.Kind {
	case refund, returnDeposit:
		v.Check(in.MoneyAccountID != nil, "money_account_id", "Choose where the money comes from.")
		method := ""
		if in.Method != nil {
			method = *in.Method
		}
		in.Reference = accounting.MoneyMoved(&v, method, in.Reference, in.AmountMinor)
	case creditNote, discount, lowerPayerBill:
		in.AmountMinor, in.MoneyAccountID, in.Method, in.Reference = 0, nil, nil, nil
		v.Check(len(in.Lines) > 0 && len(in.Lines) <= 200, "lines", "Say what to take off.")
		seen := map[uuid.UUID]bool{}
		for _, l := range in.Lines {
			v.Check(l.AmountMinor > 0 && l.AmountMinor <= accounting.MaxAmount, "lines", "Enter amounts above zero.")
			v.Check(!seen[l.LineID], "lines", "Enter each line only once.")
			seen[l.LineID] = true
			in.AmountMinor += min(max(l.AmountMinor, 0), accounting.MaxAmount)
		}
	case keepDeposit:
		in.MoneyAccountID, in.Method, in.Reference = nil, nil, nil
		v.Check(in.AccountID != nil, "account_id", "Choose which income this becomes.")
		v.Check(in.AmountMinor > 0, "amount_minor", "Enter more than zero.")
		v.Check(in.AmountMinor <= accounting.MaxAmount, "amount_minor", "This is too much.")
	default:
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
		TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, Kind: in.Kind, AmountMinor: in.AmountMinor, MoneyAccountID: in.MoneyAccountID, AccountID: in.AccountID,
		Method: in.Method, Reference: in.Reference, Reason: in.Reason, RequestedBy: p.UserID, PromptedBy: in.promptedBy,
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
		if r.FinanceInvoice.CreditedMinor > 0 {
			return uuid.Nil, apperr.Conflict("REDUCED", "Something was already taken off this bill, so it cannot be cancelled. Take off the rest with a credit note.")
		}
		possible = r.FinanceInvoice.Status == published
	case creditNote, discount:
		r, err := q.GetInvoice(ctx, in.SubjectID)
		if err := belongs(err, r.FinanceInvoice.BookID, "bill"); err != nil {
			return uuid.Nil, err
		}
		row.InvoiceID = &in.SubjectID
		if possible = r.FinanceInvoice.Status == published; possible {
			if err := reducible(ctx, q, in); err != nil {
				return uuid.Nil, err
			}
		}
		// Many small steps on one bill count together, so that they do not get around the limit.
		row.WithinLimit = in.promptedBy == nil && r.FinanceInvoice.CreditedMinor+in.AmountMinor <= b.OwnEntryLimitMinor
	case undoDeposit, returnDeposit, keepDeposit:
		r, err := q.GetDeposit(ctx, in.SubjectID)
		if err := belongs(err, r.FinanceDeposit.BookID, "deposit"); err != nil {
			return uuid.Nil, err
		}
		row.DepositID = &in.SubjectID
		if possible, err = endsDeposit(ctx, q, b, r.FinanceDeposit, in, &row); err != nil {
			return uuid.Nil, err
		}
	case undoPayerBill:
		r, err := q.GetPayerBill(ctx, in.SubjectID)
		if err := belongs(err, r.FinancePayerBill.BookID, "bill"); err != nil {
			return uuid.Nil, err
		}
		if r.FinancePayerBill.PaidMinor > 0 {
			return uuid.Nil, errBillPaid
		}
		if r.FinancePayerBill.CreditedMinor > 0 {
			return uuid.Nil, errBillReduced
		}
		row.PayerBillID, row.AmountMinor = &in.SubjectID, r.FinancePayerBill.TotalMinor
		possible = r.FinancePayerBill.Status == published
	case lowerPayerBill:
		r, err := q.GetPayerBill(ctx, in.SubjectID)
		if err := belongs(err, r.FinancePayerBill.BookID, "bill"); err != nil {
			return uuid.Nil, err
		}
		row.PayerBillID = &in.SubjectID
		if possible = r.FinancePayerBill.Status == published; possible {
			if err := reduciblePayer(ctx, q, r.FinancePayerBill, in); err != nil {
				return uuid.Nil, err
			}
		}
	case undoPayerPayment:
		r, err := q.GetPayerPayment(ctx, in.SubjectID)
		if err := belongs(err, r.FinancePayerPayment.BookID, "payment"); err != nil {
			return uuid.Nil, err
		}
		row.PayerPaymentID, row.AmountMinor = &in.SubjectID, r.FinancePayerPayment.AmountMinor
		possible = r.FinancePayerPayment.Status == "received"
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
		if in.AmountMinor > paymentItem(r.FinancePayment, "", nil).LeftMinor {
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
		if r.FinanceJournal.SourceType == accounting.FromFixedDeposit {
			if err := restsOnNothing(ctx, q, in.SubjectID); err != nil {
				return uuid.Nil, err
			}
		} else if r.FinanceJournal.SourceType == accounting.FromPayroll {
			paid, err := q.StandingEntries(ctx, dbgen.StandingEntriesParams{SourceID: *r.FinanceJournal.SourceID, Kinds: []string{accounting.FromPayrollPayment}})
			if err != nil {
				return uuid.Nil, err
			}
			if len(paid) > 0 {
				return uuid.Nil, apperr.Conflict("HAS_ENTRIES", "This pay was paid out. Undo that entry first.")
			}
		} else if r.FinanceJournal.SourceType == accounting.FromStore {
			return uuid.Nil, apperr.Conflict("NOT_MANUAL", "Correct the price of the parts, and then choose “Make the entry now” in the settings of the accounts. That brings the books to the right value.")
		} else if !accounting.Undoable(r.FinanceJournal.SourceType) {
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
	if len(in.Lines) > 0 {
		raw, err := json.Marshal(in.Lines)
		if err != nil {
			return uuid.Nil, err
		}
		n := int64(0)
		if in.Kind == lowerPayerBill {
			n, err = q.AddPayerCorrectionLines(ctx, dbgen.AddPayerCorrectionLinesParams{Lines: raw, CorrectionID: id})
		} else {
			n, err = q.AddCorrectionLines(ctx, dbgen.AddCorrectionLinesParams{Lines: raw, CorrectionID: id})
		}
		if err != nil {
			return uuid.Nil, err
		}
		if int(n) != len(in.Lines) {
			return uuid.Nil, accounting.Field("lines", "Choose lines of this bill.")
		}
	}
	c, err := q.GetCorrection(ctx, id)
	if err != nil {
		return uuid.Nil, err
	}
	if row.WithinLimit {
		return id, reduceNow(ctx, q, p, b, c)
	}
	if err := approval.Open(ctx, q, p, deciding(c)); err != nil {
		return uuid.Nil, err
	}
	return id, accounting.Record(ctx, q, p, b, "finance.correction.request", "correction", id, nameOf(c), map[string]any{"reason": in.Reason, "amount_minor": row.AmountMinor})
}

// nameOf says what a correction does, such as "Undo payment 12".
func nameOf(c dbgen.GetCorrectionRow) string {
	what := map[string]string{
		undoInvoice: "Cancel bill %s", undoPayment: "Undo payment %s", refund: "Refund from payment %s", undoExpense: "Undo expense %s", undoJournal: "Undo entry %s",
		creditNote: "Credit note for bill %s", discount: "Discount on bill %s",
		undoDeposit: "Undo deposit %s", returnDeposit: "Pay back deposit %s", keepDeposit: "Keep deposit %s",
		undoPayerBill: "Cancel bill %s", undoPayerPayment: "Undo payment %s of others", lowerPayerBill: "Lower bill %s",
	}[c.FinanceCorrection.Kind]
	return fmt.Sprintf(what, labelOf(c.BillLabel, c.SubjectNumber))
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
		if prompt := c.FinanceCorrection.PromptedBy; prompt != nil && outcome == approval.Approved {
			if pay, err := q.GetPayment(ctx, *prompt); err != nil {
				return err
			} else if pay.FinancePayment.Status != "received" || pay.FinancePayment.RefundedMinor > 0 {
				return apperr.Conflict("NOT_POSSIBLE", "The payment behind this no longer counts in full. Turn it down.")
			}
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
			case creditNote, discount:
				return d.reduce(ctx, q, f, today)
			case undoDeposit, returnDeposit, keepDeposit:
				return d.endDeposit(ctx, q, f, today)
			case undoPayerBill:
				return d.cancelPayerBill(ctx, q, f, today)
			case lowerPayerBill:
				return d.reducePayerBill(ctx, q, f, today)
			case undoPayerPayment:
				return d.undoPayerPayment(ctx, q, f, today)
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
				if err := restsOnNothing(ctx, q, *f.JournalID); err != nil {
					return err
				}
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
	if err := d.reverse(ctx, q, c, accounting.FromInvoice, inv.ID, on, fmt.Sprintf("Bill %s for %s cancelled: %s", *inv.Label, r.UnitCode, c.Reason)); err != nil {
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
		Title: fmt.Sprintf("Bill %s for %s was cancelled", *inv.Label, r.UnitCode), Path: "/bills/" + inv.ID.String(), SubjectType: "invoice", SubjectID: inv.ID,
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
	if _, err := q.UndoPaymentClaim(ctx, dbgen.UndoPaymentClaimParams{Reason: &c.Reason, DecidedBy: &d.by, PaymentID: &pay.ID}); err != nil {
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
