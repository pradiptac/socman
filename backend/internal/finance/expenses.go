package finance

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/approval"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// An expense above the limit of the book waits until a second person approves it. Until then, and after a
// rejection, it is a request and no part of the books. See ADR-0046.
const (
	expenseWaiting   = "waiting"
	expensePaid      = "paid"
	expenseRejected  = "rejected"
	expenseWithdrawn = "withdrawn"
)

type ExpenseListItem struct {
	ID          uuid.UUID   `json:"id"`
	Number      int32       `json:"number"`
	PaidOn      pgtype.Date `json:"paid_on"`
	Payee       string      `json:"payee"`
	Description string      `json:"description"`
	AccountName string      `json:"account_name"`
	AmountMinor int64       `json:"amount_minor"`
	HasReceipt  bool        `json:"has_receipt"`
	Status      string      `json:"status"`
}

func (s *Service) getExpenses(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		c, err := httpx.ParseCursor(r)
		if err != nil {
			return err
		}
		page, err := s.Expenses(r.Context(), authorization.FromContext(r.Context()), id, strings.TrimSpace(r.URL.Query().Get("search")), c)
		if err != nil {
			return err
		}
		return httpx.Page(w, r, page)
	}
}

func (s *Service) Expenses(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, search string, c httpx.Cursor) (page httpx.PageOf[ExpenseListItem], err error) {
	err = accounting.InBook(ctx, s.db, p, bookID, authorization.ReportView, func(q *dbgen.Queries, _ dbgen.FinanceBook) error {
		rows, err := q.ListExpenses(ctx, dbgen.ListExpensesParams{BookID: bookID, Search: search, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListExpensesRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
			func(r dbgen.ListExpensesRow) ExpenseListItem {
				return ExpenseListItem{r.ID, r.Number, r.PaidOn, r.Payee, r.Description, r.AccountName, r.AmountMinor, r.FileID != nil, r.Status}
			})
		return err
	})
	return page, err
}

type NewExpense struct {
	PaidOn      pgtype.Date `json:"paid_on"`
	Payee       string      `json:"payee"`
	Description string      `json:"description"`
	// AccountID is what the money was spent on: an expense, something the society now has, or a debt it paid.
	AccountID      uuid.UUID `json:"account_id"`
	MoneyAccountID uuid.UUID `json:"money_account_id"`
	Method         string    `json:"method"`
	Reference      *string   `json:"reference"`
	AmountMinor    int64     `json:"amount_minor"`
}

func (s *Service) RecordExpense(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in NewExpense, key string) (id uuid.UUID, err error) {
	err = accounting.ChangeBook(ctx, s.db, p, bookID, authorization.ExpenseRecord, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		id, err = accounting.Once(ctx, q, p, "finance.expense.record", key, in, func() (uuid.UUID, error) { return spend(ctx, q, p, b, in) })
		return err
	})
	return id, err
}

func spend(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, in NewExpense) (uuid.UUID, error) {
	today, err := accounting.Today(ctx, q, b.SocietyID)
	if err != nil {
		return uuid.Nil, err
	}
	in.Payee, in.Description = strings.TrimSpace(in.Payee), strings.TrimSpace(in.Description)
	var v validate.Validator
	v.Text("payee", in.Payee, 120)
	v.Text("description", in.Description, 300)
	in.Reference = accounting.MoneyMoved(&v, in.Method, in.Reference, in.AmountMinor)
	accounting.NotInFuture(&v, "paid_on", in.PaidOn, today)
	if err := v.Err(); err != nil {
		return uuid.Nil, err
	}
	if err := postable(ctx, q, b.ID, in.AccountID, "account_id", accounting.Expense, accounting.Asset, accounting.Liability); err != nil {
		return uuid.Nil, err
	}
	money, err := accounting.UsableMoney(ctx, q, b.ID, in.MoneyAccountID)
	if err != nil {
		return uuid.Nil, err
	}
	number, err := accounting.Number(ctx, q, b, "expense", 1)
	if err != nil {
		return uuid.Nil, err
	}
	status := expensePaid
	if in.AmountMinor > b.OwnEntryLimitMinor {
		status = expenseWaiting
	}
	e, err := q.CreateExpense(ctx, dbgen.CreateExpenseParams{
		TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, Number: number, PaidOn: in.PaidOn, Payee: in.Payee, Description: in.Description,
		AccountID: in.AccountID, MoneyAccountID: in.MoneyAccountID, Method: in.Method, Reference: in.Reference, AmountMinor: in.AmountMinor, Status: status, CreatedBy: p.UserID,
	})
	if err != nil {
		return uuid.Nil, err
	}
	if status == expenseWaiting {
		// Nobody waits for something that could never be posted.
		if err := accounting.OpenOn(ctx, q, b.ID, in.PaidOn); err != nil {
			return uuid.Nil, err
		}
		if err := approval.Open(ctx, q, p, spending(b, e)); err != nil {
			return uuid.Nil, err
		}
	} else if err := postExpense(ctx, q, b, e, money, p.UserID); err != nil {
		return uuid.Nil, err
	}
	return e.ID, accounting.Record(ctx, q, p, b, "finance.expense.record", "expense", e.ID, fmt.Sprintf("Expense %d to %s", number, in.Payee),
		map[string]any{"amount_minor": in.AmountMinor, "paid_on": in.PaidOn, "method": in.Method, "status": status})
}

func postExpense(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, e dbgen.FinanceExpense, money, by uuid.UUID) error {
	_, err := accounting.Post(ctx, q, b, accounting.Entry{
		On: e.PaidOn, Source: accounting.FromExpense, SourceID: e.ID, Narration: fmt.Sprintf("Expense %d to %s: %s", e.Number, e.Payee, e.Description), By: by,
		Lines: []accounting.Line{accounting.Debit(e.AccountID, e.AmountMinor), accounting.CreditTo(money, e.AmountMinor)},
	})
	return err
}

func spending(b dbgen.FinanceBook, e dbgen.FinanceExpense) approval.Subject {
	permission := authorization.CorrectionApprove
	if b.ClubID != nil {
		permission = accounting.InClub(permission)
	}
	return approval.Subject{
		Kind: approval.Expense, ID: e.ID, TenantID: e.TenantID, SocietyID: e.SocietyID, ClubID: b.ClubID, Summary: fmt.Sprintf("Expense %d: %s", e.Number, e.Description),
		Permission: permission, Path: "/expenses/" + e.ID.String(),
	}
}

// decideExpense ends the wait of an expense.
func (s *Service) decideExpense(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission, outcome string, why *accounting.Reason) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		_, b, err := loadExpense(ctx, q, p, id, permission)
		if err != nil {
			return err
		}
		if _, err := q.LockBook(ctx, b.ID); err != nil {
			return err
		}
		r, err := q.GetExpense(ctx, id)
		if err != nil {
			return err
		}
		e, meta := r.FinanceExpense, map[string]any{"amount_minor": r.FinanceExpense.AmountMinor}
		var reason *string
		if why != nil {
			if err := why.Check(); err != nil {
				return err
			}
			reason, meta["reason"] = &why.Reason, why.Reason
		}
		if _, err := approval.Close(ctx, q, p, spending(b, e), outcome, reason); err != nil {
			return err
		}
		status := map[string]string{approval.Approved: expensePaid, approval.Rejected: expenseRejected, approval.Withdrawn: expenseWithdrawn}[outcome]
		n, err := q.DecideExpense(ctx, dbgen.DecideExpenseParams{Status: status, ID: id})
		if err := moved(n, err, "This expense was already decided."); err != nil {
			return err
		}
		if status == expensePaid {
			money, err := accounting.UsableMoney(ctx, q, b.ID, e.MoneyAccountID)
			if err != nil {
				return err
			}
			if err := postExpense(ctx, q, b, e, money, p.UserID); err != nil {
				return err
			}
		}
		action := map[string]string{approval.Approved: "approve", approval.Rejected: "reject", approval.Withdrawn: "withdraw"}[outcome]
		return accounting.Record(ctx, q, p, b, "finance.expense."+action, "expense", id, fmt.Sprintf("Expense %d to %s", e.Number, e.Payee), meta)
	})
}

func (s *Service) ApproveExpense(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.decideExpense(ctx, p, id, authorization.CorrectionApprove, approval.Approved, nil)
}

func (s *Service) RejectExpense(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.decideExpense(ctx, p, id, authorization.CorrectionApprove, approval.Rejected, &in)
}

func (s *Service) WithdrawExpense(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.decideExpense(ctx, p, id, authorization.ExpenseRecord, approval.Withdrawn, nil)
}

type Expense struct {
	ExpenseListItem
	BookID       uuid.UUID  `json:"book_id"`
	Currency     string     `json:"currency"`
	Method       string     `json:"method"`
	Reference    *string    `json:"reference"`
	MoneyAccount string     `json:"money_account"`
	RecordedBy   string     `json:"recorded_by"`
	FileName     *string    `json:"file_name"`
	EntryID      *uuid.UUID `json:"entry_id"`
	CorrectionID *uuid.UUID `json:"correction_id"`
	// Decisions are about an expense above the limit.
	Decisions []approval.Decision `json:"decisions"`
}

func loadExpense(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetExpenseRow, dbgen.FinanceBook, error) {
	r, err := q.GetExpense(ctx, id)
	if err := accounting.Found(err, "expense"); err != nil {
		return r, dbgen.FinanceBook{}, err
	}
	b, err := accounting.Load(ctx, q, p, r.FinanceExpense.BookID, permission, "expense")
	return r, b, err
}

func (s *Service) Expense(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Expense, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadExpense(ctx, q, p, id, authorization.ReportView)
		if err != nil {
			return err
		}
		e := r.FinanceExpense
		out = Expense{
			ExpenseListItem: ExpenseListItem{e.ID, e.Number, e.PaidOn, e.Payee, e.Description, r.AccountName, e.AmountMinor, e.FileID != nil, e.Status},
			BookID:          b.ID, Currency: b.Currency, Method: e.Method, Reference: e.Reference, MoneyAccount: r.MoneyAccountName, RecordedBy: r.CreatedByName, FileName: r.FileName,
		}
		if out.EntryID, out.CorrectionID, err = office(ctx, q, accounting.FromExpense, id); err != nil {
			return err
		}
		out.Decisions, err = approval.History(ctx, q, p, approval.Expense, id)
		return err
	})
	return out, err
}

func (s *Service) putReceipt(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		file, err := document.Receive(w, r)
		if err != nil {
			return err
		}
		if err := s.AddReceipt(r.Context(), authorization.FromContext(r.Context()), id, file); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
}

// AddReceipt keeps the bill or receipt of an expense. It can be added once, so that nobody swaps it later.
func (s *Service) AddReceipt(ctx context.Context, p *authorization.Principal, id uuid.UUID, up document.Upload) error {
	var societyID uuid.UUID
	check := func(q *dbgen.Queries) (dbgen.GetExpenseRow, dbgen.FinanceBook, error) {
		r, b, err := loadExpense(ctx, q, p, id, authorization.ExpenseRecord)
		if err == nil && r.FinanceExpense.FileID != nil {
			err = apperr.Conflict("RECEIPT_EXISTS", "This expense already has a receipt.")
		}
		societyID = b.SocietyID
		return r, b, err
	}
	if err := s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		_, _, err := check(q)
		return err
	}); err != nil {
		return err
	}
	// The upload may take a while, so no transaction is open during it.
	row, err := up.Save(ctx, s.files, p, societyID)
	if err != nil {
		return err
	}
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadExpense(ctx, q, p, id, authorization.ExpenseRecord)
		if err != nil {
			return err
		}
		if _, err := q.LockBook(ctx, b.ID); err != nil {
			return err
		}
		if r, b, err = check(q); err != nil {
			return err
		}
		if _, err := q.CreateFile(ctx, row); err != nil {
			return err
		}
		if err := q.SetExpenseFile(ctx, dbgen.SetExpenseFileParams{FileID: &row.ID, ID: id}); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.expense.add_receipt", "expense", id, fmt.Sprintf("Expense %d to %s", r.FinanceExpense.Number, r.FinanceExpense.Payee), map[string]any{"file_id": row.ID})
	})
}

func (s *Service) Receipt(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out document.Download, err error) {
	var file dbgen.DocumentsFile
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, _, err := loadExpense(ctx, q, p, id, authorization.ReportView)
		if err != nil {
			return err
		}
		if r.FinanceExpense.FileID == nil {
			return apperr.NotFound("receipt")
		}
		file, err = q.GetFile(ctx, *r.FinanceExpense.FileID)
		return err
	})
	if err != nil {
		return out, err
	}
	return document.Open(ctx, s.files, file)
}
