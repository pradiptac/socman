package reporting

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"slices"
	"time"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/club"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/language"
)

// Kinds of columns.
const (
	text    = "text"
	count   = "count"
	money   = "money"   // In minor units.
	date    = "date"    // As 2026-04-01.
	month   = "month"   // The first day of it.
	minutes = "minutes" // Shown as hours.
	tenths  = "tenths"  // Shown with one digit after the point.
)

type Column struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// word is a cell with a word of ours, such as "Cash". It is translated. A text that somebody wrote is not.
type word string

// Table is a report without its looks. A cell is a text, a whole number, or null for nothing.
type Table struct {
	Columns []Column `json:"columns"`
	Rows    [][]any  `json:"rows"`
	// Totals has a cell for each column, or is null when there is nothing to add up.
	Totals []any `json:"totals"`
}

// table fills in the rows, and adds up the columns whose places are given.
func table[T any](columns []Column, rows []T, cells func(T) []any, sums ...int) Table {
	out := Table{Columns: columns, Rows: make([][]any, len(rows))}
	if len(sums) > 0 && len(rows) > 0 {
		out.Totals = make([]any, len(columns))
		out.Totals[0] = word("Total")
		for _, i := range sums {
			out.Totals[i] = int64(0)
		}
	}
	for i, r := range rows {
		out.Rows[i] = cells(r)
		for _, at := range sums {
			if n, ok := out.Rows[i][at].(int64); ok {
				out.Totals[at] = out.Totals[at].(int64) + n
			}
		}
	}
	return out
}

// in puts what is ours into a language.
func (t Table) in(code string) Table {
	t.Columns = slices.Clone(t.Columns)
	for i := range t.Columns {
		t.Columns[i].Name = language.Say(code, t.Columns[i].Name)
	}
	for _, row := range append(slices.Clone(t.Rows), t.Totals) {
		for i, cell := range row {
			if w, ok := cell.(word); ok {
				row[i] = language.Say(code, string(w))
			}
		}
	}
	return t
}

func maybe(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func onDay(d time.Time) string { return d.Format(time.DateOnly) }

func dues(ctx context.Context, q *dbgen.Queries, at place, d Days) (Table, error) {
	rows, err := q.ReportDues(ctx, dbgen.ReportDuesParams{Today: accounting.Day(d.Until), BookID: at.book.ID, SocietyID: at.society.ID})
	return table([]Column{
		{"Unit", text},
		{"Owners", text},
		{"Not due yet", money},
		{"1 to 30 days late", money},
		{"31 to 60 days late", money},
		{"61 to 90 days late", money},
		{"Over 90 days late", money},
		{"Owes in all", money},
		{"Paid ahead", money},
	}, rows, func(r dbgen.ReportDuesRow) []any {
		return []any{
			r.Code, maybe(r.Owners), r.NotDueMinor, r.MonthMinor, r.TwoMonthsMinor, r.ThreeMonthsMinor, r.OlderMinor,
			r.NotDueMinor + r.MonthMinor + r.TwoMonthsMinor + r.ThreeMonthsMinor + r.OlderMinor, r.CreditMinor,
		}
	}, 2, 3, 4, 5, 6, 7, 8), err
}

func collection(ctx context.Context, q *dbgen.Queries, at place, d Days) (Table, error) {
	rows, err := q.ReportCollection(ctx, dbgen.ReportCollectionParams{FromDay: accounting.Day(d.From), UntilDay: accounting.Day(d.Until), BookID: at.book.ID})
	return table([]Column{
		{"Month", month},
		{"Bills", count},
		{"Billed", money},
		{"Payments", count},
		{"Came in", money},
		{"Bank transfer", money},
		{"UPI", money},
		{"Cheque", money},
		{"Cash", money},
		{"Other", money},
	}, rows, func(r dbgen.ReportCollectionRow) []any {
		return []any{
			onDay(r.Month.Time), r.Bills, r.BilledMinor, r.Payments, r.BankMinor + r.UpiMinor + r.ChequeMinor + r.CashMinor + r.OtherMinor,
			r.BankMinor, r.UpiMinor, r.ChequeMinor, r.CashMinor, r.OtherMinor,
		}
	}, 1, 2, 3, 4, 5, 6, 7, 8, 9), err
}

func expenses(ctx context.Context, q *dbgen.Queries, at place, d Days) (Table, error) {
	rows, err := q.AccountTotals(ctx, dbgen.AccountTotalsParams{FromDay: accounting.Day(d.From), UntilDay: accounting.Day(d.Until), BookID: at.book.ID})
	rows = slices.DeleteFunc(rows, func(r dbgen.AccountTotalsRow) bool {
		return r.Type != accounting.Expense || r.DebitMinor == r.CreditMinor
	})
	return table([]Column{{"Account", text}, {"Name", text}, {"Spent", money}}, rows,
		func(r dbgen.AccountTotalsRow) []any { return []any{r.Code, r.Name, r.DebitMinor - r.CreditMinor} }, 2), err
}

func budget(ctx context.Context, q *dbgen.Queries, at place, d Days) (Table, error) {
	years, err := q.ListFiscalYears(ctx, at.book.ID)
	if err != nil {
		return Table{}, err
	}
	var rows []dbgen.ListBudgetRow
	if i := slices.IndexFunc(years, func(y dbgen.FinanceFiscalYear) bool {
		return !d.Until.Before(y.StartsOn.Time) && !d.Until.After(y.EndsOn.Time)
	}); i >= 0 {
		if rows, err = q.ListBudget(ctx, years[i].ID); err != nil {
			return Table{}, err
		}
	}
	rows = slices.DeleteFunc(rows, func(r dbgen.ListBudgetRow) bool {
		return r.BudgetMinor == nil && r.SpentMinor == 0 && r.PromisedMinor == 0
	})
	return table([]Column{{"Account", text}, {"Name", text}, {"Budget", money}, {"Spent", money}, {"Ordered", money}, {"Left", money}}, rows,
		func(r dbgen.ListBudgetRow) []any {
			if r.BudgetMinor == nil {
				return []any{r.Code, r.Name, nil, r.SpentMinor, r.PromisedMinor, nil}
			}
			return []any{r.Code, r.Name, *r.BudgetMinor, r.SpentMinor, r.PromisedMinor, *r.BudgetMinor - r.SpentMinor - r.PromisedMinor}
		}, 2, 3, 4, 5), nil
}

var methods = map[string]string{"transfer": "Bank transfer", "upi": "UPI", "cheque": "Cheque", "cash": "Cash", "other": "Other"}

func taxOnBills(ctx context.Context, q *dbgen.Queries, at place, d Days) (Table, error) {
	rows, err := q.ReportTaxOnBills(ctx, dbgen.ReportTaxOnBillsParams{BookID: at.book.ID, FromDay: accounting.Day(d.From), UntilDay: accounting.Day(d.Until)})
	return table([]Column{{"Month", month}, {"Tax", text}, {"Bills", count}, {"Added", money}, {"Taken off again", money}, {"Left", money}}, rows,
		func(r dbgen.ReportTaxOnBillsRow) []any {
			return []any{onDay(r.Month.Time), r.Tax, r.Bills, r.AddedMinor, r.TakenOffMinor, r.AddedMinor - r.TakenOffMinor}
		}, 3, 4, 5), err
}

func withheldTax(ctx context.Context, q *dbgen.Queries, at place, d Days) (Table, error) {
	rows, err := q.ReportWithheldTax(ctx, dbgen.ReportWithheldTaxParams{BookID: at.book.ID, FromDay: accounting.Day(d.From), UntilDay: accounting.Day(d.Until)})
	return table([]Column{{"Paid on", date}, {"Vendor", text}, {"Tax number", text}, {"Their bill", text}, {"Tax", text}, {"Paid in all", money}, {"Withheld", money}}, rows,
		func(r dbgen.ReportWithheldTaxRow) []any {
			var number any
			if r.TaxNumber != nil {
				number = *r.TaxNumber
			}
			return []any{onDay(r.PaidOn.Time), r.Vendor, number, r.VendorNumber, r.Tax, r.AmountMinor, r.WithheldMinor}
		}, 5, 6), err
}

func vendorPayments(ctx context.Context, q *dbgen.Queries, at place, d Days) (Table, error) {
	rows, err := q.ReportVendorPayments(ctx, dbgen.ReportVendorPaymentsParams{BookID: at.book.ID, FromDay: accounting.Day(d.From), UntilDay: accounting.Day(d.Until)})
	return table([]Column{
		{"Paid on", date}, {"Vendor", text}, {"Their bill", text}, {"What for", text}, {"Account", text}, {"How", text}, {"Reference", text}, {"Amount", money},
	}, rows, func(r dbgen.ReportVendorPaymentsRow) []any {
		out := []any{onDay(r.PaidOn.Time), r.Vendor, r.VendorNumber, r.Description, r.Account, word(methods[r.Method]), nil, r.AmountMinor}
		if r.Reference != nil {
			out[6] = *r.Reference
		}
		return out
	}, 7), err
}

func visitors(ctx context.Context, q *dbgen.Queries, at place, d Days) (Table, error) {
	rows, err := q.ReportVisitors(ctx, dbgen.ReportVisitorsParams{FromDay: accounting.Day(d.From), UntilDay: accounting.Day(d.Until), SocietyID: at.society.ID, Timezone: at.society.Timezone})
	return table([]Column{
		{"Day", date},
		{"Guests", count},
		{"Deliveries", count},
		{"Services", count},
		{"Helpers", count},
		{"Others", count},
		{"People in all", count},
		{"Turned away", count},
		{"Let in without an answer", count},
	}, rows, func(r dbgen.ReportVisitorsRow) []any {
		return []any{onDay(r.Day.Time), r.Guests, r.Deliveries, r.Services, r.Helpers, r.Others, r.People, r.Refused, r.WithoutAnswer}
	}, 1, 2, 3, 4, 5, 6, 7, 8), err
}

// requests tells how the requests to maintenance went, by team, kind or building.
func requests(by, column, without string) func(context.Context, *dbgen.Queries, place, Days) (Table, error) {
	return func(ctx context.Context, q *dbgen.Queries, at place, d Days) (Table, error) {
		return requestsBy(ctx, q, at, d, by, column, without)
	}
}

func requestsBy(ctx context.Context, q *dbgen.Queries, at place, d Days, by, column, without string) (Table, error) {
	rows, err := q.ReportDeadlines(ctx, dbgen.ReportDeadlinesParams{
		ByWhat: by, SocietyID: at.society.ID, FromDay: accounting.Day(d.From), UntilDay: accounting.Day(d.Until),
	})
	return table([]Column{
		{column, text},
		{"Requests", count},
		{"Answered in time", count},
		{"Answered late", count},
		{"Done in time", count},
		{"Done late", count},
		{"Still open", count},
		{"Open and late", count},
		{"Hours until done, on average", minutes},
		{"Rating out of 5", tenths},
	}, rows, func(r dbgen.ReportDeadlinesRow) []any {
		out := []any{r.Name, r.Requests, r.AnsweredInTime, r.AnsweredLate, r.DoneInTime, r.DoneLate, r.StillOpen, r.OpenLate, nil, nil}
		if r.Name == "" {
			out[0] = word(without)
		}
		if r.MinutesToSolve > 0 {
			out[8] = r.MinutesToSolve
		}
		if r.RatingTenths > 0 {
			out[9] = r.RatingTenths
		}
		return out
	}, 1, 2, 3, 4, 5, 6, 7), err
}

func attendance(ctx context.Context, q *dbgen.Queries, at place, d Days) (Table, error) {
	rows, err := q.ReportAttendance(ctx, dbgen.ReportAttendanceParams{
		FromDay: accounting.Day(d.From), UntilDay: accounting.Day(d.Until), SocietyID: at.society.ID, ClubID: at.clubID,
	})
	return table([]Column{
		{"Name", text}, {"Job", text}, {"Days here", count}, {"Hours", minutes}, {"Days without a check-out", count}, {"Days of leave", tenths},
	}, rows, func(r dbgen.ReportAttendanceRow) []any {
		return []any{r.Name, r.JobTitle, r.Days, r.Minutes, r.Unfinished, r.LeaveTenths}
	}, 2, 3, 4, 5), err
}

func clubUse(ctx context.Context, q *dbgen.Queries, at place, d Days) (Table, error) {
	rows, err := club.FacilitiesUsed(ctx, q, *at.clubID, accounting.Day(d.From), accounting.Day(d.Until), at.loc)
	return table([]Column{
		{"Facility", text}, {"Bookings", count}, {"Cancelled", count}, {"Nobody came", count}, {"Places booked", count}, {"Places offered", count},
	}, rows, func(r club.FacilityUse) []any {
		return []any{r.Name, r.Bookings, r.Cancelled, r.Missed, r.Taken, r.Offered}
	}, 1, 2, 3, 4, 5), err
}

// file writes the table as spreadsheets read it.
func (t Table) file(currency string) ([]byte, error) {
	digits := accounting.Decimals(currency)
	line := func(cells []any) []string {
		out := make([]string, len(cells))
		for i, cell := range cells {
			switch v := cell.(type) {
			case string:
				out[i] = accounting.Cell(v)
			case int64:
				switch t.Columns[i].Kind {
				case money:
					out[i] = accounting.Decimal(v, digits)
				case minutes:
					out[i] = accounting.Decimal(v*100/60, 2)
				case tenths:
					out[i] = accounting.Decimal(v, 1)
				default:
					out[i] = fmt.Sprint(v)
				}
			}
		}
		return out
	}
	lines := [][]string{{}}
	for _, c := range t.Columns {
		name := c.Name
		if c.Kind == money {
			name += " (" + currency + ")"
		}
		lines[0] = append(lines[0], name)
	}
	for _, r := range t.Rows {
		lines = append(lines, line(r))
	}
	if t.Totals != nil {
		lines = append(lines, line(t.Totals))
	}
	// Excel takes the letters for those of the computer without this mark.
	buf := bytes.NewBufferString("\uFEFF")
	err := csv.NewWriter(buf).WriteAll(lines)
	return buf.Bytes(), err
}

func placeUse(ctx context.Context, q *dbgen.Queries, at place, d Days) (Table, error) {
	rows, err := q.ReportPlaceUse(ctx, dbgen.ReportPlaceUseParams{FromDay: accounting.Day(d.From), UntilDay: accounting.Day(d.Until), SocietyID: at.society.ID})
	return table([]Column{
		{"Place", text}, {"Booked", count}, {"Cancelled", count}, {"Not accepted", count}, {"Hours", minutes}, {"Price of these bookings", money},
	}, rows, func(r dbgen.ReportPlaceUseRow) []any {
		return []any{r.Name, r.Booked, r.Cancelled, r.Declined, r.Minutes, r.ChargedMinor}
	}, 1, 2, 3, 4, 5), err
}
