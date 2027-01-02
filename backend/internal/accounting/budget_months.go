package accounting

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// The budget of a year is split evenly over its months, apart from those that the society set by hand. Only
// those are stored. See ADR-0068.

// MonthlyBudget is the plan of a year month by month, next to what was spent.
type MonthlyBudget struct {
	YearID uuid.UUID     `json:"year_id"`
	Year   string        `json:"year"`
	Months []pgtype.Date `json:"months"`
	Lines  []MonthlyLine `json:"lines"`
}

type MonthlyLine struct {
	AccountID   uuid.UUID `json:"account_id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	BudgetMinor *int64    `json:"budget_minor"`
	// Months has one entry for each month of the year, in order.
	Months []BudgetMonth `json:"months"`
}

type BudgetMonth struct {
	// PlannedMinor is null for an account without a budget.
	PlannedMinor *int64 `json:"planned_minor"`
	SpentMinor   int64  `json:"spent_minor"`
	// ByHand is true for a month that somebody set.
	ByHand bool `json:"by_hand"`
}

func monthsOf(y dbgen.FinanceFiscalYear) (out []time.Time) {
	for m := y.StartsOn.Time; !m.After(y.EndsOn.Time); m = m.AddDate(0, 1, 0) {
		out = append(out, m)
	}
	return out
}

// fixedMonths are the months set by hand, by account.
func fixedMonths(ctx context.Context, q *dbgen.Queries, yearID uuid.UUID) (map[uuid.UUID]map[time.Time]int64, error) {
	rows, err := q.ListBudgetMonths(ctx, yearID)
	out := map[uuid.UUID]map[time.Time]int64{}
	for _, r := range rows {
		if out[r.AccountID] == nil {
			out[r.AccountID] = map[time.Time]int64{}
		}
		out[r.AccountID][r.Month.Time] = r.AmountMinor
	}
	return out, err
}

// spread splits a year over its months: those set by hand keep their amount, and the rest is shared so evenly that
// no two of the others differ by more than the smallest coin. It returns nothing when the amounts cannot fit.
func spread(year int64, months []time.Time, fixed map[time.Time]int64) []int64 {
	rest, open := year, int64(0)
	for _, m := range months {
		if amount, ok := fixed[m]; ok {
			rest -= amount
		} else {
			open++
		}
	}
	if rest < 0 || open == 0 && rest != 0 {
		return nil
	}
	out := make([]int64, len(months))
	nth := int64(0)
	for i, m := range months {
		if amount, ok := fixed[m]; ok {
			out[i] = amount
			continue
		}
		out[i] = rest / open
		if extra := rest % open; (nth+1)*extra/open > nth*extra/open { // One coin more here and there, over the whole year.
			out[i]++
		}
		nth++
	}
	return out
}

func (s *Service) getMonthlyBudget(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		year, err := yearAsked(r)
		if err != nil {
			return err
		}
		return endpoint.Get(rec, func(ctx context.Context, p *authorization.Principal, id uuid.UUID) (MonthlyBudget, error) {
			return s.MonthlyBudget(ctx, p, id, year)
		})(w, r)
	}
}

func (s *Service) MonthlyBudget(ctx context.Context, p *authorization.Principal, bookID, yearID uuid.UUID) (out MonthlyBudget, err error) {
	err = InBook(ctx, s.db, p, bookID, authorization.ReportView, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		y, err := yearOf(ctx, q, b, yearID)
		if err != nil {
			return err
		}
		rows, err := q.ListBudget(ctx, y.ID)
		if err != nil {
			return err
		}
		fixed, err := fixedMonths(ctx, q, y.ID)
		if err != nil {
			return err
		}
		spentRows, err := q.ListSpentByMonth(ctx, y.ID)
		if err != nil {
			return err
		}
		type at struct {
			account uuid.UUID
			month   time.Time
		}
		spent := map[at]int64{}
		for _, r := range spentRows {
			spent[at{r.AccountID, r.Month.Time}] = r.SpentMinor
		}
		months := monthsOf(y)
		out = MonthlyBudget{YearID: y.ID, Year: y.Name, Months: httpx.Convert(months, Day), Lines: httpx.Convert(rows, func(r dbgen.ListBudgetRow) MonthlyLine {
			line := MonthlyLine{r.AccountID, r.Code, r.Name, r.BudgetMinor, make([]BudgetMonth, len(months))}
			var plan []int64
			if r.BudgetMinor != nil {
				plan = spread(*r.BudgetMinor, months, fixed[r.AccountID])
			}
			for i, m := range months {
				x := &line.Months[i]
				x.SpentMinor = spent[at{r.AccountID, m}]
				_, x.ByHand = fixed[r.AccountID][m]
				if plan != nil {
					x.PlannedMinor = &plan[i]
				}
			}
			return line
		})}
		return nil
	})
	return out, err
}

type MonthAmount struct {
	Month pgtype.Date `json:"month"`
	// AmountMinor is null to let the month have its even share again.
	AmountMinor *int64 `json:"amount_minor"`
}

type MonthlyChange struct {
	YearID    uuid.UUID     `json:"year_id"`
	AccountID uuid.UUID     `json:"account_id"`
	Months    []MonthAmount `json:"months"`
}

// SetMonthlyBudget changes some months of one account. The budget of the year stays as it is.
func (s *Service) SetMonthlyBudget(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in MonthlyChange) error {
	return ChangeBook(ctx, s.db, p, bookID, authorization.BudgetManage, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		y, err := yearOf(ctx, q, b, in.YearID)
		if err != nil {
			return err
		}
		if err := yearChanges(ctx, q, b, y); err != nil {
			return err
		}
		rows, err := q.ListBudget(ctx, y.ID)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(rows, func(r dbgen.ListBudgetRow) bool { return r.AccountID == in.AccountID })
		if i < 0 || rows[i].BudgetMinor == nil {
			return Field("account_id", "Enter a budget for the year first.")
		}
		all, err := fixedMonths(ctx, q, y.ID)
		if err != nil {
			return err
		}
		fixed, months := all[in.AccountID], monthsOf(y)
		if fixed == nil {
			fixed = map[time.Time]int64{}
		}
		var v validate.Validator
		v.Check(len(in.Months) > 0 && len(in.Months) <= len(months), "months", "Change at least one month.")
		for _, m := range in.Months {
			v.Check(m.Month.Valid && slices.ContainsFunc(months, m.Month.Time.Equal), "months", "Choose months of this year.")
			v.Check(m.AmountMinor == nil || *m.AmountMinor >= 0 && *m.AmountMinor <= MaxAmount, "months", "Enter amounts of zero or more.")
			if m.AmountMinor == nil {
				delete(fixed, m.Month.Time)
			} else {
				fixed[m.Month.Time] = *m.AmountMinor
			}
		}
		if err := v.Err(); err != nil {
			return err
		}
		if spread(*rows[i].BudgetMinor, months, fixed) == nil {
			if len(fixed) == len(months) {
				return Field("months", "The twelve months have to add up to the budget of the year. Leave one empty to let it take the rest.")
			}
			return Field("months", "These months are more than the budget of the year.")
		}
		if err := q.ClearBudgetMonths(ctx, dbgen.ClearBudgetMonthsParams{FiscalYearID: y.ID, AccountID: in.AccountID}); err != nil {
			return err
		}
		for m, amount := range fixed {
			if err := q.SetBudgetMonth(ctx, dbgen.SetBudgetMonthParams{
				FiscalYearID: y.ID, AccountID: in.AccountID, Month: Day(m), TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, AmountMinor: amount,
			}); err != nil {
				return err
			}
		}
		return Record(ctx, q, p, b, "finance.budget.months", "book", b.ID, b.Name, map[string]any{
			"year": y.Name, "account": rows[i].Code, "changes": in.Months, "currency": b.Currency,
		})
	})
}
