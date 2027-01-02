package intake

import (
	"cmp"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/finance"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/sheet"
)

var billColumns = []column{
	{name: "Unit", also: []string{"Flat", "Unit number", "Flat number", "Flat no"}, required: true},
	{name: "For", also: []string{"Charge", "Description", "Particulars", "Head", "Account"}, required: true},
	{name: "Amount", also: []string{"To pay", "Due"}, required: true},
}

// dateOf reads an optional date from the query.
func dateOf(r *http.Request, name string) (pgtype.Date, error) {
	day := r.URL.Query().Get(name)
	if day == "" {
		return pgtype.Date{}, nil
	}
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return pgtype.Date{}, apperr.Invalid(apperr.Detail{Field: name, Message: "Choose a date."})
	}
	return accounting.Day(t), nil
}

// postBills brings in the bills of a month that were made in another program, with one row for each line of a bill. They wait
// for a second person like all others. See ADR-0076.
func (s *Service) postBills(w http.ResponseWriter, r *http.Request) error {
	bookID, err := httpx.PathID(r, "bookId", "book")
	if err != nil {
		return err
	}
	month, err1 := dateOf(r, "month")
	issueOn, err2 := dateOf(r, "issue_on")
	dueOn, err3 := dateOf(r, "due_on")
	if err := cmp.Or(err1, err2, err3); err != nil {
		return err
	}
	if !month.Valid {
		return accounting.Field("month", "Choose a month.")
	}
	ctx, p := r.Context(), authorization.FromContext(r.Context())
	inBook := func(fn func(*dbgen.Queries, dbgen.FinanceBook) error) error {
		return accounting.InBook(ctx, s.db, p, bookID, authorization.InvoiceCreate, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
			if b.ClubID != nil { // A club sends no bills to units.
				return apperr.NotFound("book")
			}
			return fn(q, b)
		})
	}
	if err := inBook(func(*dbgen.Queries, dbgen.FinanceBook) error { return nil }); err != nil {
		return err
	}
	_, table, err := receive(w, r, billColumns, maxBillRows)
	if err != nil {
		return err
	}
	var lines []finance.FileLine
	units := map[uuid.UUID]bool{}
	if err := inBook(func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		today, err := accounting.Today(ctx, q, b.SocietyID)
		if err != nil {
			return err
		}
		if !issueOn.Valid {
			issueOn = today
		}
		known, err := unitsByCode(ctx, q, b.SocietyID, issueOn)
		if err != nil {
			return err
		}
		inUse := map[uuid.UUID]bool{}
		toBill, err := q.ListUnitsToBill(ctx, dbgen.ListUnitsToBillParams{Day: issueOn, SocietyID: b.SocietyID})
		if err != nil {
			return err
		}
		for _, u := range toBill {
			inUse[u.ID] = true
		}
		rows, err := q.ListBillLineNames(ctx, dbgen.ListBillLineNamesParams{BookID: bookID, Month: month})
		if err != nil {
			return err
		}
		// A charge goes before an account of the same name. Two charges of one name for different accounts would be a guess.
		billable, unclear := map[string]dbgen.ListBillLineNamesRow{}, map[string]bool{}
		for _, x := range rows {
			name := same(x.Name)
			first, there := billable[name]
			switch {
			case !there:
				billable[name] = x
			case x.Charge && first.AccountID != x.AccountID:
				unclear[name] = true
			}
		}
		type line struct {
			unit uuid.UUID
			name string
		}
		seen, lateFees := map[line]int{}, map[uuid.UUID]int{}
		for _, r := range table.rows {
			before := table.ProblemCount
			u, ok := table.unit(r, known)
			if ok && !inUse[u.ID] {
				table.wrong(r.number, "Unit", u.Code+" is not in use, so it gets no bill.")
			}
			name := table.text(r, "For", 200, true)
			what, found := billable[same(name)]
			switch {
			case name == "":
			case !found:
				table.wrong(r.number, "For", "“"+sheet.Short(name)+"” is no charge and no account. Write its name as it stands under billing or accounts.")
			case unclear[same(name)]:
				table.wrong(r.number, "For", "Several charges are called “"+sheet.Short(name)+"”. Write the name of the account instead.")
			}
			amount, given := table.number(r, "Amount")
			switch {
			case !given && r.cells["Amount"] == "":
				table.wrong(r.number, "Amount", "Fill this in, or delete the row.")
			case given && amount <= 0:
				table.wrong(r.number, "Amount", "Write an amount above zero. To take something off, lower the amount that it belongs to.")
			case amount > accounting.MaxAmount:
				table.wrong(r.number, "Amount", "This number is too large.")
			}
			if table.ProblemCount > before {
				continue
			}
			key := line{u.ID, same(name)}
			if first, twice := seen[key]; twice {
				table.wrong(r.number, "For", fmt.Sprintf("Row %d has this for %s too. Write it once.", first, u.Code))
				continue
			}
			lateFee := what.Purpose != nil && *what.Purpose == accounting.LateFee
			if first, twice := lateFees[u.ID]; lateFee && twice {
				table.wrong(r.number, "For", fmt.Sprintf("Row %d has a late fee for %s too. Write them as one.", first, u.Code))
				continue
			} else if lateFee {
				lateFees[u.ID] = r.number
			}
			seen[key], units[u.ID] = r.number, true
			lines = append(lines, finance.FileLine{
				UnitID: u.ID, AccountID: what.AccountID, Description: name, AmountMinor: amount, LateFee: lateFee,
			})
			table.Brings.TotalMinor += amount
		}
		return nil
	}); err != nil {
		return err
	}
	if len(lines) == 0 && table.ProblemCount == 0 {
		return sheet.Unreadable("This file has no bills.")
	}
	table.Brings.Bills = len(units)
	if table.ProblemCount == 0 {
		save := !checkOnly(r)
		id, err := s.bills.PrepareFromFile(ctx, p, bookID, finance.NewRun{Month: month, IssueOn: issueOn, DueOn: dueOn}, lines, save, r.Header.Get("Idempotency-Key"))
		if err != nil {
			return err
		}
		if save {
			table.Saved, table.RunID = true, &id
		}
	}
	return httpx.OK(w, r, http.StatusOK, table.Report)
}
