package hr

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// Approved pay goes into the books as a total: first as owed to the staff, then as paid out. Each is an entry that
// waits for a second person. Nothing that a law prescribes is worked out. See ADR-0078.

// InBooks says what the accounts know about the pay of a month.
type InBooks struct {
	// BookID is null as long as no books are kept here.
	BookID *uuid.UUID `json:"book_id"`
	// Owed is the entry that the pay is owed, and Paid that it was paid out.
	Owed *PayEntry `json:"owed"`
	Paid *PayEntry `json:"paid"`
	// CanEnter and CanPayOut say which entry the reader can ask for now.
	CanEnter  bool `json:"can_enter"`
	CanPayOut bool `json:"can_pay_out"`
	// CanView is set for those who can open the entries.
	CanView bool `json:"can_view"`
}

type PayEntry struct {
	ID       uuid.UUID   `json:"id"`
	Number   *int32      `json:"number"`
	PostedOn pgtype.Date `json:"posted_on"`
	Status   string      `json:"status"`
}

const posted = "posted"

// bookOf finds the book that the pay of a place belongs to. There is none before it was opened.
func bookOf(ctx context.Context, q *dbgen.Queries, r dbgen.HrPayrollRun) (*dbgen.FinanceBook, error) {
	rows, err := q.ListBooks(ctx, dbgen.ListBooksParams{SocietyID: r.SocietyID, ClubID: r.ClubID})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0].FinanceBook, nil
}

func inBooks(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, r dbgen.HrPayrollRun, payMinor int64) (out InBooks, err error) {
	b, err := bookOf(ctx, q, r)
	if err != nil || b == nil {
		return out, err
	}
	out.BookID = &b.ID
	rows, err := q.StandingEntries(ctx, dbgen.StandingEntriesParams{SourceID: r.ID, Kinds: []string{accounting.FromPayroll, accounting.FromPayrollPayment}})
	for _, x := range rows {
		e := &PayEntry{x.ID, x.Number, x.PostedOn, x.Status}
		if x.SourceType == accounting.FromPayroll {
			out.Owed = e
		} else {
			out.Paid = e
		}
	}
	may := accounting.May(p, *b, authorization.JournalCreate) && r.Status == approved && payMinor > 0
	out.CanView = accounting.May(p, *b, authorization.JournalView)
	out.CanEnter = may && out.Owed == nil
	out.CanPayOut = may && out.Owed != nil && out.Owed.Status == posted && out.Paid == nil
	return out, err
}

// enterPay proposes the entry for an approved month on its last day, or today when that day is still to come or its
// month is closed. It returns false when the books take nothing on that day either.
func enterPay(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.HrPayrollRun, payMinor int64, by uuid.UUID) (bool, error) {
	today, err := accounting.Today(ctx, q, r.SocietyID)
	if err != nil {
		return false, err
	}
	day := accounting.Day(r.Month.Time.AddDate(0, 1, -1))
	for _, on := range []pgtype.Date{day, today} {
		if on.Time.After(today.Time) {
			continue
		}
		open, err := q.DayIsOpen(ctx, dbgen.DayIsOpenParams{BookID: b.ID, Day: on})
		if err != nil {
			return false, err
		}
		if !open {
			continue
		}
		cost, owed, err := payAccounts(ctx, q, b)
		if err != nil {
			return false, err
		}
		_, err = accounting.Propose(ctx, q, b, accounting.Entry{
			On: on, Source: accounting.FromPayroll, SourceID: r.ID, Narration: "Pay of staff for " + monthName(r.Month), By: by,
			Lines: []accounting.Line{accounting.Debit(cost, payMinor), accounting.CreditTo(owed, payMinor)},
		})
		return err == nil, err
	}
	return false, nil
}

func payAccounts(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook) (cost, owed uuid.UUID, err error) {
	if cost, err = accounting.AccountOf(ctx, q, b, accounting.StaffPay); err != nil {
		return cost, owed, err
	}
	owed, err = accounting.AccountOf(ctx, q, b, accounting.PayOwed)
	return cost, owed, err
}

// afterApproval puts the month into the books. Where there are none, or their month is closed, the approval stands and
// the page of the month offers to do it later.
func afterApproval(ctx context.Context, q *dbgen.Queries, r dbgen.HrPayrollRun, payMinor int64, by uuid.UUID) error {
	b, err := bookOf(ctx, q, r)
	if err != nil || b == nil || payMinor == 0 {
		return err
	}
	locked, err := q.LockBook(ctx, b.ID)
	if err != nil {
		return err
	}
	_, err = enterPay(ctx, q, locked, r, payMinor, by)
	return err
}

// withBook runs fn on an approved month for somebody who writes entries in its book. Both are locked.
func (s *Service) withBook(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, dbgen.FinanceBook, dbgen.HrPayrollRun, InBooks, int64) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := q.LockPayrollRun(ctx, id)
		if err != nil {
			return accounting.Found(err, "payroll")
		}
		if _, err := seesPay(ctx, q, p, Place{r.SocietyID, r.ClubID}); err != nil {
			return hide(err)
		}
		b, err := bookOf(ctx, q, r)
		if err != nil {
			return err
		}
		if b == nil {
			return apperr.Conflict("NO_BOOKS", "No books are kept here yet.")
		}
		locked, err := accounting.Lock(ctx, q, p, b.ID, authorization.JournalCreate, "payroll")
		if err != nil {
			return err
		}
		if r.Status != approved {
			return apperr.Conflict("NOT_APPROVED", "The pay goes into the books once it is approved.")
		}
		t, err := q.PayrollTotals(ctx, id)
		if err != nil {
			return err
		}
		now, err := inBooks(ctx, q, p, r, t.PayMinor)
		if err != nil {
			return err
		}
		return fn(q, locked, r, now, t.PayMinor)
	})
}

// EnterPayroll is for a month that is not in the books, such as one from before they were opened, or whose entry was
// discarded or undone.
func (s *Service) EnterPayroll(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.withBook(ctx, p, id, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.HrPayrollRun, now InBooks, payMinor int64) error {
		if !now.CanEnter {
			return apperr.Conflict("ALREADY_ENTERED", "There is nothing to enter: this pay is in the books, or it is zero.")
		}
		done, err := enterPay(ctx, q, b, r, payMinor, p.UserID)
		if err != nil {
			return err
		}
		if !done {
			return apperr.Conflict("PERIOD_CLOSED", "The books take no entry for this month or for today. Open the month or add the year first.")
		}
		return recordRun(ctx, q, p, r, "enter", nil)
	})
}

type PayOut struct {
	PaidOn         pgtype.Date `json:"paid_on"`
	MoneyAccountID uuid.UUID   `json:"money_account_id"`
}

// PayOutPayroll proposes the entry that the staff got their money. The application pays nobody.
func (s *Service) PayOutPayroll(ctx context.Context, p *authorization.Principal, id uuid.UUID, in PayOut) error {
	return s.withBook(ctx, p, id, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.HrPayrollRun, now InBooks, payMinor int64) error {
		if !now.CanPayOut {
			return apperr.Conflict("NOT_OWED", "First somebody has to post the entry of what is owed. After that it is paid out once.")
		}
		if _, err := q.OpenCorrectionOf(ctx, &now.Owed.ID); err == nil {
			return apperr.Conflict("BEING_CORRECTED", "Somebody asked to undo the entry of what is owed. That has to be decided first.")
		} else if !database.IsNoRows(err) {
			return err
		}
		today, err := accounting.Today(ctx, q, r.SocietyID)
		if err != nil {
			return err
		}
		var v validate.Validator
		v.Date("paid_on", in.PaidOn)
		v.Check(!in.PaidOn.Time.After(today.Time), "paid_on", "Choose today or an earlier day.")
		if err := v.Err(); err != nil {
			return err
		}
		money, err := accounting.UsableMoney(ctx, q, b.ID, in.MoneyAccountID)
		if err != nil {
			return err
		}
		_, owed, err := payAccounts(ctx, q, b)
		if err != nil {
			return err
		}
		if _, err := accounting.Propose(ctx, q, b, accounting.Entry{
			On: in.PaidOn, Source: accounting.FromPayrollPayment, SourceID: id, Narration: "Pay of staff for " + monthName(r.Month) + ", paid out", By: p.UserID,
			Lines: []accounting.Line{accounting.Debit(owed, payMinor), accounting.CreditTo(money, payMinor)},
		}); err != nil {
			return err
		}
		return recordRun(ctx, q, p, r, "pay_out", map[string]any{"pay_minor": payMinor, "currency": b.Currency})
	})
}
