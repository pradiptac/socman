package intake

import (
	"fmt"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/finance"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/sheet"
)

// maxPayments are fewer than the rows of other files, because every payment is posted and used for bills on its own,
// and the book is locked meanwhile.
const maxPayments = 1000

var (
	paymentColumns = []column{
		{name: "Unit", also: []string{"Flat", "Unit number", "Flat number", "Flat no"}, required: true},
		{name: "Amount", also: []string{"Paid", "Amount paid", "Received"}, required: true},
		{name: "Date", also: []string{"Paid on", "Received on", "Payment date"}, required: true},
		{name: "Method", also: []string{"Mode", "Payment mode", "How"}},
		{name: "Reference", also: []string{"Reference number", "UTR", "UTR number", "Cheque number", "Transaction ID"}},
		{name: "Payer", also: []string{"Paid by", "Name"}},
	}
	paymentMethods = []string{"transfer", "upi", "cheque", "cash", "other"}
	sameMethods    = map[string]string{
		"bank transfer": "transfer", "neft": "transfer", "imps": "transfer", "rtgs": "transfer", "online": "transfer", "check": "cheque", "cheque/dd": "cheque",
	}
	// The columns that the checks of a payment speak of.
	columnOf = map[string]string{"amount_minor": "Amount", "received_on": "Date", "method": "Method", "reference": "Reference", "payer": "Payer", "unit_id": "Unit"}
)

// postPayments brings in many payments to one bank account or cash box. Each one counts at once, like a typed one.
func (s *Service) postPayments(w http.ResponseWriter, r *http.Request) error {
	bookID, err := httpx.PathID(r, "bookId", "book")
	if err != nil {
		return err
	}
	account, err := uuid.Parse(r.URL.Query().Get("money_account_id"))
	if err != nil {
		return accounting.Field("money_account_id", "Choose a bank account or cash box from the list.")
	}
	ctx, p := r.Context(), authorization.FromContext(r.Context())
	inBook := func(fn func(*dbgen.Queries, dbgen.FinanceBook) error) error {
		return accounting.InBook(ctx, s.db, p, bookID, authorization.PaymentRecord, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
			if b.ClubID != nil {
				return apperr.NotFound("book")
			}
			if _, err := accounting.UsableMoney(ctx, q, bookID, account); err != nil {
				return err
			}
			return fn(q, b)
		})
	}
	if err := inBook(func(*dbgen.Queries, dbgen.FinanceBook) error { return nil }); err != nil {
		return err
	}
	_, table, err := receive(w, r, paymentColumns, maxRows)
	if err != nil {
		return err
	}
	if table.Rows > maxPayments {
		return sheet.Unreadable(fmt.Sprintf("This file has %d rows. Split it into files of at most %d.", table.Rows, maxPayments))
	}
	var list []finance.NewPayment
	var at []int // The row of each.
	if err := inBook(func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		today, err := accounting.Today(ctx, q, b.SocietyID)
		if err != nil {
			return err
		}
		known, err := unitsByCode(ctx, q, b.SocietyID, today)
		if err != nil {
			return err
		}
		owners := map[uuid.UUID]string{}
		units, err := q.ListUnitsToBill(ctx, dbgen.ListUnitsToBillParams{Day: today, SocietyID: b.SocietyID})
		if err != nil {
			return err
		}
		for _, u := range units {
			owners[u.ID] = u.Names
		}
		for _, r := range table.rows {
			before := table.ProblemCount
			in := finance.NewPayment{MoneyAccountID: account, Method: table.choice(r, "Method", paymentMethods, sameMethods), Reference: table.optional(r, "Reference", 80)}
			u, _ := table.unit(r, known)
			in.UnitID = u.ID
			amount, given := table.number(r, "Amount")
			if !given && r.cells["Amount"] == "" || given && amount <= 0 {
				table.wrong(r.number, "Amount", "Write how much was paid, above zero.")
			}
			in.AmountMinor = amount
			in.ReceivedOn = table.day(r, "Date", today.Time)
			if in.Payer = table.text(r, "Payer", 120, false); in.Payer == "" {
				if in.Payer = shortNames(owners[u.ID]); in.Payer == "" {
					in.Payer = u.Code
				}
			}
			if table.ProblemCount == before {
				list, at = append(list, in), append(at, r.number)
				table.Brings.TotalMinor += amount
			}
		}
		return nil
	}); err != nil {
		return err
	}
	save := !checkOnly(r) && table.ProblemCount == 0
	if len(list) > 0 {
		wrong, err := s.bills.RecordPayments(ctx, p, bookID, list, save, r.Header.Get("Idempotency-Key"))
		if err != nil {
			return err
		}
		for i := range list {
			mistake := wrong[i]
			if mistake == nil {
				continue
			}
			if len(mistake.Details) == 0 {
				table.wrong(at[i], "", mistake.Message)
			}
			for _, d := range mistake.Details {
				table.wrong(at[i], columnOf[d.Field], d.Message)
			}
		}
		slices.SortStableFunc(table.Problems, func(a, b Problem) int { return a.Row - b.Row })
	}
	table.Brings.Payments = len(list)
	table.Saved = save && table.ProblemCount == 0
	return httpx.OK(w, r, http.StatusOK, table.Report)
}

// shortNames cuts the names of many owners to what a payment can hold.
func shortNames(names string) string {
	if r := []rune(names); len(r) > 120 {
		return string(r[:119]) + "…"
	}
	return names
}
