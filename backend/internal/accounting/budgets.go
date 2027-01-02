package accounting

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// BudgetLine is what may be spent on an account in a year, what was, and what orders have promised already.
type BudgetLine struct {
	AccountID uuid.UUID `json:"account_id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	// BudgetMinor is null for an account without a budget.
	BudgetMinor   *int64 `json:"budget_minor"`
	SpentMinor    int64  `json:"spent_minor"`
	PromisedMinor int64  `json:"promised_minor"`
}

type Budget struct {
	YearID uuid.UUID    `json:"year_id"`
	Year   string       `json:"year"`
	Lines  []BudgetLine `json:"lines"`
}

// yearOf finds a financial year of a book: the one asked for, or the one that today is in, or the latest.
func yearOf(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, id uuid.UUID) (year dbgen.FinanceFiscalYear, err error) {
	years, err := q.ListFiscalYears(ctx, b.ID)
	if err != nil {
		return year, err
	}
	today, err := Today(ctx, q, b.SocietyID)
	if err != nil {
		return year, err
	}
	at := slices.IndexFunc(years, func(y dbgen.FinanceFiscalYear) bool {
		if id != uuid.Nil {
			return y.ID == id
		}
		return !today.Time.Before(y.StartsOn.Time) && !today.Time.After(y.EndsOn.Time)
	})
	if at < 0 && id == uuid.Nil && len(years) > 0 {
		return slices.MaxFunc(years, func(a, b dbgen.FinanceFiscalYear) int { return a.StartsOn.Time.Compare(b.StartsOn.Time) }), nil
	}
	if at < 0 {
		return year, apperr.NotFound("year")
	}
	return years[at], nil
}

func yearAsked(r *http.Request) (year uuid.UUID, err error) {
	if text := r.URL.Query().Get("year_id"); text != "" {
		if year, err = uuid.Parse(text); err != nil {
			err = apperr.NotFound("year")
		}
	}
	return year, err
}

func (s *Service) getBudget(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		year, err := yearAsked(r)
		if err != nil {
			return err
		}
		return endpoint.Get(rec, func(ctx context.Context, p *authorization.Principal, id uuid.UUID) (Budget, error) {
			return s.Budget(ctx, p, id, year)
		})(w, r)
	}
}

func (s *Service) Budget(ctx context.Context, p *authorization.Principal, bookID, yearID uuid.UUID) (out Budget, err error) {
	err = InBook(ctx, s.db, p, bookID, authorization.ReportView, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		y, err := yearOf(ctx, q, b, yearID)
		if err != nil {
			return err
		}
		rows, err := q.ListBudget(ctx, y.ID)
		out = Budget{y.ID, y.Name, httpx.Convert(rows, func(r dbgen.ListBudgetRow) BudgetLine { return BudgetLine(r) })}
		return err
	})
	return out, err
}

type BudgetAmount struct {
	AccountID uuid.UUID `json:"account_id"`
	// AmountMinor is null to take the budget of the account away.
	AmountMinor *int64 `json:"amount_minor"`
}

type BudgetChange struct {
	YearID uuid.UUID      `json:"year_id"`
	Lines  []BudgetAmount `json:"lines"`
}

// yearChanges tells whether the budget of a year may still change.
func yearChanges(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, y dbgen.FinanceFiscalYear) error {
	today, err := Today(ctx, q, b.SocietyID)
	if err == nil && y.EndsOn.Time.Before(today.Time.Add(-366*24*time.Hour)) {
		err = apperr.Conflict("YEAR_OVER", "This year is long over, so its budget no longer changes.")
	}
	return err
}

// SetBudget changes the budget of some accounts. It stops nobody from spending; purchases that go over it show
// a warning to those who approve them.
func (s *Service) SetBudget(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in BudgetChange) error {
	return ChangeBook(ctx, s.db, p, bookID, authorization.BudgetManage, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		y, err := yearOf(ctx, q, b, in.YearID)
		if err != nil {
			return err
		}
		if err := yearChanges(ctx, q, b, y); err != nil {
			return err
		}
		before, err := q.ListBudget(ctx, y.ID)
		if err != nil {
			return err
		}
		fixed, err := fixedMonths(ctx, q, y.ID)
		if err != nil {
			return err
		}
		var v validate.Validator
		v.Check(len(in.Lines) > 0, "lines", "Change at least one amount.")
		changes := []map[string]any{}
		for _, line := range in.Lines {
			at := slices.IndexFunc(before, func(r dbgen.ListBudgetRow) bool { return r.AccountID == line.AccountID })
			if at < 0 {
				return Field("lines", "Choose expense accounts of this book.")
			}
			v.Check(line.AmountMinor == nil || *line.AmountMinor >= 0 && *line.AmountMinor <= MaxAmount, "lines", "Enter amounts of zero or more.")
			if line.AmountMinor != nil && len(spread(*line.AmountMinor, monthsOf(y), fixed[line.AccountID])) == 0 {
				return Field("lines", "The months you set by hand for "+before[at].Name+" do not fit this amount. Change them first.")
			}
			changes = append(changes, map[string]any{"account": before[at].Code, "before_minor": before[at].BudgetMinor, "after_minor": line.AmountMinor})
		}
		if err := v.Err(); err != nil {
			return err
		}
		for _, line := range in.Lines {
			if line.AmountMinor == nil {
				err = q.ClearBudget(ctx, dbgen.ClearBudgetParams{FiscalYearID: y.ID, AccountID: line.AccountID})
			} else {
				err = q.SetBudget(ctx, dbgen.SetBudgetParams{
					TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, FiscalYearID: y.ID, AccountID: line.AccountID, AmountMinor: *line.AmountMinor, UpdatedBy: p.UserID,
				})
			}
			if err != nil {
				return err
			}
		}
		return Record(ctx, q, p, b, "finance.budget.update", "book", b.ID, b.Name, map[string]any{"year": y.Name, "changes": changes, "currency": b.Currency})
	})
}
