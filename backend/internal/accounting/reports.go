package accounting

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/text/currency"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/language"
)

// Every report is worked out from the posted entries. None keeps a total of its own that could disagree.

// Span is the time a report is about. Both days are included. Without a first day it is about everything until
// the last.
type Span struct {
	From, Until pgtype.Date
	// wrong is what is wrong with the days that were asked for.
	wrong error
}

// check reports a mistake in the days. It comes after the check of the permission, so that a mistake says
// nothing about a book out of reach.
func (s Span) check(needsFrom bool) error {
	if s.wrong == nil && needsFrom && !s.From.Valid {
		return apperr.BadRequest("from is required.")
	}
	return s.wrong
}

func span(r *http.Request) (s Span) {
	s.wrong = s.read(r)
	return s
}

func (s *Span) read(r *http.Request) error {
	for name, to := range map[string]*pgtype.Date{"from": &s.From, "until": &s.Until} {
		text := r.URL.Query().Get(name)
		if text == "" {
			continue
		}
		day, err := time.Parse(time.DateOnly, text)
		if err != nil || day.Year() < 1900 || day.Year() > 2200 {
			return apperr.BadRequest(name + " must be a date, such as 2026-04-01.")
		}
		*to = Day(day)
	}
	if !s.Until.Valid {
		return apperr.BadRequest("until is required.")
	}
	if s.From.Valid && s.From.Time.After(s.Until.Time) {
		return apperr.BadRequest("from must not be after until.")
	}
	return nil
}

func overTime[T any](rec endpoint.Record, fn func(context.Context, *authorization.Principal, uuid.UUID, Span) (T, error)) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		out, err := fn(r.Context(), authorization.FromContext(r.Context()), id, span(r))
		if err != nil {
			return err
		}
		return httpx.OK(w, r, http.StatusOK, out)
	}
}

func totals(ctx context.Context, q *dbgen.Queries, bookID uuid.UUID, days Span) ([]dbgen.AccountTotalsRow, error) {
	if err := days.check(false); err != nil {
		return nil, err
	}
	if !days.From.Valid {
		days.From = Day(time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC))
	}
	return q.AccountTotals(ctx, dbgen.AccountTotalsParams{FromDay: days.From, UntilDay: days.Until, BookID: bookID})
}

// TrialBalance lists what every account held and what moved. Both sides are equal, or something is wrong.
type TrialBalance struct {
	Accounts    []TrialBalanceLine `json:"accounts"`
	DebitMinor  int64              `json:"debit_minor"`
	CreditMinor int64              `json:"credit_minor"`
}

type TrialBalanceLine struct {
	ID   uuid.UUID `json:"id"`
	Code string    `json:"code"`
	Name string    `json:"name"`
	Type string    `json:"type"`
	// BeforeMinor and AfterMinor are above zero for more debits than credits.
	BeforeMinor int64 `json:"before_minor"`
	DebitMinor  int64 `json:"debit_minor"`
	CreditMinor int64 `json:"credit_minor"`
	AfterMinor  int64 `json:"after_minor"`
}

func (s *Service) TrialBalance(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, days Span) (out TrialBalance, err error) {
	out.Accounts = []TrialBalanceLine{}
	err = InBook(ctx, s.db, p, bookID, authorization.ReportView, func(q *dbgen.Queries, _ dbgen.FinanceBook) error {
		rows, err := totals(ctx, q, bookID, days)
		for _, r := range rows {
			if r.BeforeMinor == 0 && r.DebitMinor == 0 && r.CreditMinor == 0 {
				continue
			}
			out.Accounts = append(out.Accounts, TrialBalanceLine{
				r.ID, r.Code, r.Name, r.Type, r.BeforeMinor, r.DebitMinor, r.CreditMinor, r.BeforeMinor + r.DebitMinor - r.CreditMinor,
			})
			out.DebitMinor += r.DebitMinor
			out.CreditMinor += r.CreditMinor
		}
		return err
	})
	return out, err
}

// Amount is what one account adds to a report.
type Amount struct {
	ID          uuid.UUID `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	AmountMinor int64     `json:"amount_minor"`
}

// Group is a part of a report with its total.
type Group struct {
	Accounts   []Amount `json:"accounts"`
	TotalMinor int64    `json:"total_minor"`
}

func (g *Group) add(r dbgen.AccountTotalsRow, minor int64) {
	if minor != 0 {
		g.Accounts = append(g.Accounts, Amount{r.ID, r.Code, r.Name, minor})
		g.TotalMinor += minor
	}
}

// ProfitAndLoss compares income with expenses. The rest is the surplus, below zero for a shortfall.
type ProfitAndLoss struct {
	Income       Group `json:"income"`
	Expenses     Group `json:"expenses"`
	SurplusMinor int64 `json:"surplus_minor"`
}

func (s *Service) ProfitAndLoss(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, days Span) (out ProfitAndLoss, err error) {
	out.Income.Accounts, out.Expenses.Accounts = []Amount{}, []Amount{}
	err = InBook(ctx, s.db, p, bookID, authorization.ReportView, func(q *dbgen.Queries, _ dbgen.FinanceBook) error {
		rows, err := totals(ctx, q, bookID, days)
		for _, r := range rows {
			switch r.Type {
			case Income:
				out.Income.add(r, r.CreditMinor-r.DebitMinor)
			case Expense:
				out.Expenses.add(r, r.DebitMinor-r.CreditMinor)
			}
		}
		out.SurplusMinor = out.Income.TotalMinor - out.Expenses.TotalMinor
		return err
	})
	return out, err
}

// BalanceSheet says what the society has, what it owes, and what is its own at the end of a day. The books
// need no closing entry at the end of a year: the surplus is worked out from income and expenses.
type BalanceSheet struct {
	Assets      Group `json:"assets"`
	Liabilities Group `json:"liabilities"`
	// Equity includes neither surplus.
	Equity             Group `json:"equity"`
	EarlierSurplus     int64 `json:"earlier_surplus_minor"`
	SurplusOfYear      int64 `json:"surplus_of_year_minor"`
	AssetsMinor        int64 `json:"assets_minor"`
	OwedAndEquityMinor int64 `json:"owed_and_equity_minor"`
}

func (s *Service) BalanceSheet(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, days Span) (out BalanceSheet, err error) {
	out.Assets.Accounts, out.Liabilities.Accounts, out.Equity.Accounts = []Amount{}, []Amount{}, []Amount{}
	err = InBook(ctx, s.db, p, bookID, authorization.ReportView, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		if err := days.check(false); err != nil {
			return err
		}
		until := days.Until.Time
		start := time.Date(until.Year(), time.Month(b.FirstMonth), 1, 0, 0, 0, 0, time.UTC)
		if start.After(until) {
			start = start.AddDate(-1, 0, 0)
		}
		rows, err := totals(ctx, q, bookID, Span{From: Day(start), Until: days.Until})
		for _, r := range rows {
			held := r.BeforeMinor + r.DebitMinor - r.CreditMinor
			switch r.Type {
			case Asset:
				out.Assets.add(r, held)
			case Liability:
				out.Liabilities.add(r, -held)
			case Equity:
				out.Equity.add(r, -held)
			default:
				out.EarlierSurplus -= r.BeforeMinor
				out.SurplusOfYear += r.CreditMinor - r.DebitMinor
			}
		}
		out.AssetsMinor = out.Assets.TotalMinor
		out.OwedAndEquityMinor = out.Liabilities.TotalMinor + out.Equity.TotalMinor + out.EarlierSurplus + out.SurplusOfYear
		return err
	})
	return out, err
}

// maxLedger keeps an answer to a size that a browser can show.
const maxLedger = 5000

// Ledger is everything that happened on an account in some time.
type Ledger struct {
	Account     Account      `json:"account"`
	BeforeMinor int64        `json:"before_minor"`
	AfterMinor  int64        `json:"after_minor"`
	Lines       []LedgerLine `json:"lines"`
}

type LedgerLine struct {
	JournalID    uuid.UUID   `json:"journal_id"`
	Number       int32       `json:"number"`
	PostedOn     pgtype.Date `json:"posted_on"`
	Narration    string      `json:"narration"`
	Note         *string     `json:"note"`
	UnitCode     *string     `json:"unit_code"`
	DebitMinor   int64       `json:"debit_minor"`
	CreditMinor  int64       `json:"credit_minor"`
	BalanceMinor int64       `json:"balance_minor"`
}

func (s *Service) Ledger(ctx context.Context, p *authorization.Principal, id uuid.UUID, days Span) (out Ledger, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		a, err := q.GetAccount(ctx, id)
		if err := Found(err, "account"); err != nil {
			return err
		}
		if _, err := Load(ctx, q, p, a.BookID, authorization.ReportView, "account"); err != nil {
			return err
		}
		if err := days.check(true); err != nil {
			return err
		}
		if out.BeforeMinor, err = q.BalanceBefore(ctx, dbgen.BalanceBeforeParams{AccountID: id, Day: days.From}); err != nil {
			return err
		}
		rows, err := q.AccountLedger(ctx, dbgen.AccountLedgerParams{AccountID: id, FromDay: days.From, UntilDay: days.Until, RowLimit: maxLedger + 1})
		if err != nil {
			return err
		}
		if len(rows) > maxLedger {
			return apperr.BadRequest("There is too much to show. Choose a shorter time.")
		}
		out.AfterMinor = out.BeforeMinor
		out.Lines = httpx.Convert(rows, func(r dbgen.AccountLedgerRow) LedgerLine {
			out.AfterMinor += r.DebitMinor - r.CreditMinor
			return LedgerLine{r.JournalID, r.Number, r.PostedOn, r.Narration, r.Note, r.UnitCode, r.DebitMinor, r.CreditMinor, out.AfterMinor}
		})
		out.Account = Account{a.ID, a.Code, a.Name, a.Type, a.Purpose, a.Status, out.AfterMinor, a.Version}
		return nil
	})
	return out, err
}

// export sends every posted line of some time as a table for an auditor or a spreadsheet.
func (s *Service) export(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		days := span(r)
		table, err := s.Export(r.Context(), authorization.FromContext(r.Context()), id, days)
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="entries-%s-%s.csv"`,
			days.From.Time.Format(time.DateOnly), days.Until.Time.Format(time.DateOnly)))
		_, _ = w.Write(table) //nolint:gosec // A download, and no page. If the client is gone, there is no one left to tell.
		return nil
	}
}

func (s *Service) Export(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, days Span) (table []byte, err error) {
	err = InBook(ctx, s.db, p, bookID, authorization.ReportExport, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		if err := days.check(true); err != nil {
			return err
		}
		rows, err := q.ExportLedger(ctx, dbgen.ExportLedgerParams{BookID: bookID, FromDay: days.From, UntilDay: days.Until})
		if err != nil {
			return err
		}
		out := [][]string{{"Date", "Entry", "Account number", "Account", "Debit", "Credit", "Currency", "Unit", "What for", "Note", "Came from"}}
		// The browser fetches this file by itself, so nothing says the language of the screen.
		in := language.Pick(p.Language, p.SocietyLanguage)
		for i, head := range out[0] {
			out[0][i] = language.Say(in, head)
		}
		digits := Decimals(b.Currency)
		for _, r := range rows {
			out = append(out, []string{
				r.PostedOn.Time.Format(time.DateOnly), fmt.Sprint(r.Number), r.AccountCode, Cell(r.AccountName),
				Decimal(r.DebitMinor, digits), Decimal(r.CreditMinor, digits), b.Currency,
				Cell(deref(r.UnitCode)), Cell(r.Narration), Cell(deref(r.Note)), language.Say(in, sources[r.SourceType]),
			})
		}
		// Excel takes the letters for those of the computer without this mark.
		buf := bytes.NewBufferString("\uFEFF")
		if err := csv.NewWriter(buf).WriteAll(out); err != nil {
			return err
		}
		table = buf.Bytes()
		return Record(ctx, q, p, b, "finance.report.export", "book", b.ID, b.Name, map[string]any{"from": days.From, "until": days.Until, "lines": len(rows)})
	})
	return table, err
}

// sources say in words where an entry came from.
var sources = map[string]string{
	"manual": "Written by hand", "invoice": "Bill", "payment": "Payment", "settlement": "Payment used for a bill", "expense": "Expense", "correction": "Correction",
	"club_bill": "Bill of the club", "club_entry": "Payment at the club", "vendor_bill": "Bill of a vendor", "vendor_bill_cancelled": "Cancelled bill of a vendor",
	"vendor_payment": "Payment to a vendor", "deposit": "Deposit", "payer_bill": "Bill to a non-member", "payer_payment": "Payment of a non-member",
	"fixed_deposit": "Fixed deposit", "payroll": "Pay of staff", "payroll_payment": "Payment to staff", "store": "Spare parts",
}

// Decimals is how many digits a currency has after the point.
func Decimals(code string) int {
	unit, err := currency.ParseISO(code)
	if err != nil {
		return 2
	}
	digits, _ := currency.Standard.Rounding(unit)
	return digits
}

// Decimal writes an amount without ever turning it into a float.
func Decimal(minor int64, digits int) string {
	if digits == 0 {
		return fmt.Sprint(minor)
	}
	if minor < 0 {
		return "-" + Decimal(-minor, digits)
	}
	text := fmt.Sprintf("%0*d", digits+1, minor)
	return text[:len(text)-digits] + "." + text[len(text)-digits:]
}

// Cell keeps a spreadsheet from taking a text that someone entered for a formula.
func Cell(text string) string {
	if text != "" && strings.ContainsRune("=+-@\t\r", rune(text[0])) {
		return "'" + text
	}
	return text
}
