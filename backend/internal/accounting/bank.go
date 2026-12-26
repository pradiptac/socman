package accounting

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// ReconciliationListItem is one comparison of the books with a bank statement.
type ReconciliationListItem struct {
	ID           uuid.UUID   `json:"id"`
	EndsOn       pgtype.Date `json:"ends_on"`
	ClosingMinor int64       `json:"closing_minor"`
	Status       string      `json:"status"`
	FinishedBy   *string     `json:"finished_by"`
	FinishedAt   *time.Time  `json:"finished_at"`
}

func (s *Service) withMoney(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.FinanceBook, dbgen.GetMoneyAccountRow) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		m, err := q.GetMoneyAccount(ctx, id)
		if err := Found(err, "bank account"); err != nil {
			return err
		}
		b, err := Load(ctx, q, p, m.FinanceMoneyAccount.BookID, permission, "bank account")
		if err != nil {
			return err
		}
		return fn(q, b, m)
	})
}

func (s *Service) Reconciliations(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out []ReconciliationListItem, err error) {
	err = s.withMoney(ctx, p, id, authorization.ReportView, func(q *dbgen.Queries, _ dbgen.FinanceBook, _ dbgen.GetMoneyAccountRow) error {
		rows, err := q.ListReconciliations(ctx, id)
		out = httpx.Convert(rows, func(r dbgen.ListReconciliationsRow) ReconciliationListItem {
			return ReconciliationListItem{r.ID, r.EndsOn, r.ClosingMinor, r.Status, r.FinishedByName, r.FinishedAt}
		})
		return err
	})
	return out, err
}

type NewReconciliation struct {
	// EndsOn is the last day of the statement, and ClosingMinor its balance at the end of that day.
	EndsOn       pgtype.Date `json:"ends_on"`
	ClosingMinor int64       `json:"closing_minor"`
}

func (s *Service) StartReconciliation(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewReconciliation) (out uuid.UUID, err error) {
	err = s.withMoney(ctx, p, id, authorization.BankReconcile, func(q *dbgen.Queries, b dbgen.FinanceBook, m dbgen.GetMoneyAccountRow) error {
		if _, err := q.LockBook(ctx, b.ID); err != nil {
			return err
		}
		today, err := Today(ctx, q, b.SocietyID)
		if err != nil {
			return err
		}
		last, err := q.LastReconciledOn(ctx, id)
		if err != nil {
			return err
		}
		var v validate.Validator
		v.Date("ends_on", in.EndsOn)
		v.Check(!in.EndsOn.Time.After(today.Time), "ends_on", "Choose a day that is not in the future.")
		v.Check(!last.Valid || in.EndsOn.Time.After(last.Time), "ends_on", "Choose a day after the last statement, which ended on "+last.Time.Format("2 January 2006")+".")
		v.Check(in.ClosingMinor >= -MaxAmount && in.ClosingMinor <= MaxAmount, "closing_minor", "This is too much.")
		if err := v.Err(); err != nil {
			return err
		}
		out, err = q.CreateReconciliation(ctx, dbgen.CreateReconciliationParams{
			TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, MoneyAccountID: id, EndsOn: in.EndsOn, ClosingMinor: in.ClosingMinor, CreatedBy: p.UserID,
		})
		if database.Violated(err) == "reconciliations_one_open" {
			return apperr.Conflict("ALREADY_OPEN", "Someone is already comparing this account. Finish or discard that first.")
		}
		if err != nil {
			return err
		}
		if _, err := q.AddBankFoundLines(ctx, dbgen.AddBankFoundLinesParams{ReconciliationID: out, MoneyAccountID: id, EndsOn: in.EndsOn}); err != nil {
			return err
		}
		return Record(ctx, q, p, b, "finance.reconciliation.start", "reconciliation", out, m.Name, map[string]any{"ends_on": in.EndsOn, "closing_minor": in.ClosingMinor})
	})
	return out, err
}

// Reconciliation is finished once the entries found on the statement explain its balance.
type Reconciliation struct {
	ReconciliationListItem
	MoneyAccountID uuid.UUID `json:"money_account_id"`
	Name           string    `json:"name"`
	// OpeningMinor is where the last statement ended, and FoundMinor the sum of what was found on this one.
	OpeningMinor int64 `json:"opening_minor"`
	FoundMinor   int64 `json:"found_minor"`
	// DifferenceMinor is what the statement says beyond that.
	DifferenceMinor int64      `json:"difference_minor"`
	BookMinor       int64      `json:"book_minor"`
	Lines           []BankLine `json:"lines"`
}

// BankLine is an entry on the account. Those that were not found are on their way, or missing at the bank.
type BankLine struct {
	ID        uuid.UUID   `json:"id"`
	JournalID uuid.UUID   `json:"journal_id"`
	Number    int32       `json:"number"`
	PostedOn  pgtype.Date `json:"posted_on"`
	Narration string      `json:"narration"`
	// AmountMinor is above zero for money that came in.
	AmountMinor int64 `json:"amount_minor"`
	Found       bool  `json:"found"`
}

func (s *Service) Reconciliation(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Reconciliation, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := q.GetReconciliation(ctx, id)
		if err := Found(err, "comparison"); err != nil {
			return err
		}
		if _, err := Load(ctx, q, p, r.BookID, authorization.ReportView, "comparison"); err != nil {
			return err
		}
		out = Reconciliation{
			ReconciliationListItem: ReconciliationListItem{r.ID, r.EndsOn, r.ClosingMinor, r.Status, r.FinishedByName, r.FinishedAt},
			MoneyAccountID:         r.MoneyAccountID, Name: r.AccountName,
		}
		if out.OpeningMinor, err = q.ReconciledBefore(ctx, dbgen.ReconciledBeforeParams{MoneyAccountID: r.MoneyAccountID, EndsOn: r.EndsOn}); err != nil {
			return err
		}
		if out.BookMinor, err = q.BalanceBefore(ctx, dbgen.BalanceBeforeParams{AccountID: r.AccountID, Day: Day(r.EndsOn.Time.AddDate(0, 0, 1))}); err != nil {
			return err
		}
		rows, err := q.ListReconciliationLines(ctx, dbgen.ListReconciliationLinesParams{ReconciliationID: id, AccountID: r.AccountID, EndsOn: r.EndsOn})
		out.Lines = httpx.Convert(rows, func(l dbgen.ListReconciliationLinesRow) BankLine {
			if l.Found {
				out.FoundMinor += l.ChangeMinor
			}
			return BankLine{l.ID, l.JournalID, l.Number, l.PostedOn, l.Narration, l.ChangeMinor, l.Found}
		})
		out.DifferenceMinor = out.ClosingMinor - out.OpeningMinor - out.FoundMinor
		return err
	})
	return out, err
}

// changeReconciliation runs fn for a comparison that is still open.
func (s *Service) changeReconciliation(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, dbgen.FinanceBook, dbgen.GetReconciliationRow) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := q.GetReconciliation(ctx, id)
		if err := Found(err, "comparison"); err != nil {
			return err
		}
		b, err := Lock(ctx, q, p, r.BookID, authorization.BankReconcile, "comparison")
		if err != nil {
			return err
		}
		if r, err = q.GetReconciliation(ctx, id); err != nil {
			return err
		}
		if r.Status != "open" {
			return apperr.Conflict("INVALID_TRANSITION", "This comparison is over.")
		}
		return fn(q, b, r)
	})
}

type Marks struct {
	LineIDs []uuid.UUID `json:"line_ids"`
	Found   bool        `json:"found"`
}

// MarkLines notes which entries are on the statement. It leaves no audit event of its own: finishing does.
func (s *Service) MarkLines(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Marks) error {
	return s.changeReconciliation(ctx, p, id, func(q *dbgen.Queries, _ dbgen.FinanceBook, r dbgen.GetReconciliationRow) error {
		if len(in.LineIDs) == 0 || len(in.LineIDs) > maxLedger {
			return Field("line_ids", "Choose at least one entry.")
		}
		if !in.Found {
			return q.RemoveReconciledLines(ctx, dbgen.RemoveReconciledLinesParams{ReconciliationID: id, LineIds: in.LineIDs})
		}
		_, err := q.AddReconciledLines(ctx, dbgen.AddReconciledLinesParams{ReconciliationID: id, LineIds: in.LineIDs, AccountID: r.AccountID, EndsOn: r.EndsOn})
		return err
	})
}

func (s *Service) FinishReconciliation(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeReconciliation(ctx, p, id, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetReconciliationRow) error {
		before, err := q.ReconciledBefore(ctx, dbgen.ReconciledBeforeParams{MoneyAccountID: r.MoneyAccountID, EndsOn: r.EndsOn})
		if err != nil {
			return err
		}
		found, err := q.ReconciledSum(ctx, id)
		if err != nil {
			return err
		}
		if before+found != r.ClosingMinor {
			return apperr.Conflict("DIFFERENCE", "The entries you found do not explain the balance on the statement yet.")
		}
		if _, err := q.FinishReconciliation(ctx, dbgen.FinishReconciliationParams{FinishedBy: &p.UserID, ID: id}); err != nil {
			return err
		}
		return Record(ctx, q, p, b, "finance.reconciliation.finish", "reconciliation", id, r.AccountName, map[string]any{"ends_on": r.EndsOn, "closing_minor": r.ClosingMinor})
	})
}

func (s *Service) DiscardReconciliation(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeReconciliation(ctx, p, id, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetReconciliationRow) error {
		if err := q.RemoveReconciledLines(ctx, dbgen.RemoveReconciledLinesParams{ReconciliationID: id, Everything: true, LineIds: []uuid.UUID{}}); err != nil {
			return err
		}
		if _, err := q.DiscardReconciliation(ctx, id); err != nil {
			return err
		}
		return Record(ctx, q, p, b, "finance.reconciliation.discard", "reconciliation", id, r.AccountName, map[string]any{"ends_on": r.EndsOn})
	})
}
