package finance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/approval"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// A run is a set of bills. It moves from draft to in_review to published. A rejection returns it to draft, and
// it can be discarded until it is published. Nobody but the office sees its bills before that.
const (
	draft     = "draft"
	inReview  = "in_review"
	published = "published"
	discarded = "discarded"
	// A bill alone can also be cancelled.
	cancelled = "cancelled"
)

type RunListItem struct {
	ID uuid.UUID `json:"id"`
	// Month is null for extra bills.
	Month      pgtype.Date `json:"month"`
	Title      string      `json:"title"`
	IssueOn    pgtype.Date `json:"issue_on"`
	DueOn      pgtype.Date `json:"due_on"`
	Status     string      `json:"status"`
	Bills      int64       `json:"bills"`
	TotalMinor int64       `json:"total_minor"`
	PaidMinor  int64       `json:"paid_minor"`
	// CreditedMinor was taken off after the bills went out.
	CreditedMinor int64     `json:"credited_minor"`
	CreatedAt     time.Time `json:"created_at"`
}

func (s *Service) Runs(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[RunListItem], err error) {
	err = accounting.InBook(ctx, s.db, p, bookID, authorization.InvoiceView, func(q *dbgen.Queries, _ dbgen.FinanceBook) error {
		rows, err := q.ListBillingRuns(ctx, dbgen.ListBillingRunsParams{BookID: bookID, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListBillingRunsRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
			func(r dbgen.ListBillingRunsRow) RunListItem {
				return RunListItem{r.ID, r.Month, r.Title, r.IssueOn, r.DueOn, r.Status, r.Bills, r.TotalMinor, r.PaidMinor, r.CreditedMinor, r.CreatedAt}
			})
		return err
	})
	return page, err
}

type Run struct {
	RunListItem
	Currency    string              `json:"currency"`
	Problems    []Problem           `json:"problems"`
	CreatedBy   string              `json:"created_by"`
	PublishedAt *time.Time          `json:"published_at"`
	Decisions   []approval.Decision `json:"decisions"`
	// FromFile is true for a month whose bills were made in another program.
	FromFile bool `json:"from_file"`
}

func loadRun(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetBillingRunRow, dbgen.FinanceBook, error) {
	r, err := q.GetBillingRun(ctx, id)
	if err := accounting.Found(err, "set of bills"); err != nil {
		return r, dbgen.FinanceBook{}, err
	}
	b, err := accounting.Load(ctx, q, p, r.FinanceBillingRun.BookID, permission, "set of bills")
	return r, b, err
}

func (s *Service) Run(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Run, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		row, b, err := loadRun(ctx, q, p, id, authorization.InvoiceView)
		if err != nil {
			return err
		}
		r := row.FinanceBillingRun
		out = Run{
			RunListItem: RunListItem{r.ID, r.Month, r.Title, r.IssueOn, r.DueOn, r.Status, row.Bills, row.TotalMinor, row.PaidMinor, row.CreditedMinor, r.CreatedAt},
			Currency:    b.Currency, CreatedBy: row.CreatedByName, PublishedAt: r.PublishedAt, FromFile: r.FromFile,
		}
		if err := json.Unmarshal(r.Problems, &out.Problems); err != nil {
			return err
		}
		out.Decisions, err = approval.History(ctx, q, p, approval.BillingRun, id)
		return err
	})
	return out, err
}

type RunInvoice struct {
	ID           uuid.UUID `json:"id"`
	Number       *int32    `json:"number"`
	Label        *string   `json:"label"`
	UnitCode     string    `json:"unit_code"`
	BillTo       *string   `json:"bill_to"`
	TotalMinor   int64     `json:"total_minor"`
	LateFeeMinor int64     `json:"late_fee_minor"`
	PaidMinor    int64     `json:"paid_minor"`
	// CreditedMinor was taken off after the bill went out.
	CreditedMinor int64  `json:"credited_minor"`
	Status        string `json:"status"`
}

func (s *Service) getRunInvoices(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		c, err := httpx.ParseNameCursor(r)
		if err != nil {
			return err
		}
		page, err := s.RunInvoices(r.Context(), authorization.FromContext(r.Context()), id, c)
		if err != nil {
			return err
		}
		return httpx.Page(w, r, page)
	}
}

func (s *Service) RunInvoices(ctx context.Context, p *authorization.Principal, id uuid.UUID, c httpx.NameCursor) (page httpx.PageOf[RunInvoice], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, _, err := loadRun(ctx, q, p, id, authorization.InvoiceView); err != nil {
			return err
		}
		rows, err := q.ListInvoicesOfRun(ctx, dbgen.ListInvoicesOfRunParams{RunID: id, AfterCode: c.AfterName, RowLimit: c.Fetch()})
		page = httpx.NewNamePage(rows, c,
			func(r dbgen.ListInvoicesOfRunRow) (string, uuid.UUID) { return r.UnitCode, r.ID },
			func(r dbgen.ListInvoicesOfRunRow) RunInvoice {
				return RunInvoice{r.ID, r.Number, r.Label, r.UnitCode, r.BillTo, r.TotalMinor, r.LateFeeMinor, r.PaidMinor, r.CreditedMinor, r.Status}
			})
		return err
	})
	return page, err
}

// NewRun prepares the bills of a month, worked out from the charges, or extra bills with the lines given.
type NewRun struct {
	Month   pgtype.Date `json:"month"`
	Title   string      `json:"title"`
	IssueOn pgtype.Date `json:"issue_on"`
	// DueOn follows from the book's rules when it is left out.
	DueOn pgtype.Date `json:"due_on"`
	Extra []Extra     `json:"extra"`
	// file has the lines of a month whose bills were made in another program. See ADR-0076.
	file []FileLine
}

// Extra is one line on the bills of some units.
type Extra struct {
	Description string       `json:"description"`
	AccountID   uuid.UUID    `json:"account_id"`
	Units       []UnitAmount `json:"units"`
}

func (in *NewRun) check(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook) error {
	today, err := accounting.Today(ctx, q, b.SocietyID)
	if err != nil {
		return err
	}
	in.Title = strings.TrimSpace(in.Title)
	var v validate.Validator
	v.Date("issue_on", in.IssueOn)
	v.Check(!in.IssueOn.Time.After(today.Time.AddDate(0, 0, 31)), "issue_on", "Choose a day in the next month at the latest.")
	if in.IssueOn.Valid && !in.DueOn.Valid {
		in.DueOn = accounting.Day(in.IssueOn.Time.AddDate(0, 0, int(b.DueDays)))
	}
	v.Check(!in.DueOn.Time.Before(in.IssueOn.Time), "due_on", "Choose a day that is not before the date of the bills.")
	v.Check(!in.DueOn.Time.After(in.IssueOn.Time.AddDate(1, 0, 0)), "due_on", "Choose a day within a year.")
	if in.Month.Valid {
		firstDay(&v, "month", in.Month)
		v.Check(len(in.Extra) == 0, "extra", "Extra bills belong to no month.")
		in.Title = in.Month.Time.Format("January 2006")
		return v.Err()
	}
	v.Text("title", in.Title, 80)
	v.Check(len(in.Extra) >= 1 && len(in.Extra) <= 20, "extra", "Say what the bills are for.")
	for i := range in.Extra {
		x, name := &in.Extra[i], fmt.Sprintf("extra.%d", i)
		x.Description = strings.TrimSpace(x.Description)
		v.Text(name+".description", x.Description, 200)
		v.Check(len(x.Units) >= 1 && len(x.Units) <= 5000, name+".units", "Choose at least one unit.")
		seen := map[uuid.UUID]bool{}
		for _, u := range x.Units {
			v.Check(u.AmountMinor > 0 && u.AmountMinor <= accounting.MaxAmount, name+".units", "Enter amounts above zero.")
			v.Check(!seen[u.UnitID], name+".units", "Enter each unit only once.")
			seen[u.UnitID] = true
		}
	}
	if err := v.Err(); err != nil {
		return err
	}
	for i, x := range in.Extra {
		if err := postable(ctx, q, b.ID, x.AccountID, fmt.Sprintf("extra.%d.account_id", i), accounting.Income, accounting.Equity, accounting.Liability); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) PrepareRun(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in NewRun, key string) (id uuid.UUID, err error) {
	err = accounting.ChangeBook(ctx, s.db, p, bookID, authorization.InvoiceCreate, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		id, err = accounting.Once(ctx, q, p, "finance.billing.prepare", key, in, func() (uuid.UUID, error) {
			if err := in.check(ctx, q, b); err != nil {
				return uuid.Nil, err
			}
			return startRun(ctx, q, p, b, in, nil)
		})
		return err
	})
	return id, err
}

// FileLine is one line of a bill that was made in another program.
type FileLine struct {
	UnitID      uuid.UUID
	AccountID   uuid.UUID
	Description string
	AmountMinor int64
	LateFee     bool
}

// PrepareFromFile writes the bills of a month as they stand in a file. They go to a second person like all others. Without
// save it only looks whether that would work.
func (s *Service) PrepareFromFile(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in NewRun, lines []FileLine, save bool, key string) (id uuid.UUID, err error) {
	in.file = lines
	err = accounting.ChangeBook(ctx, s.db, p, bookID, authorization.InvoiceCreate, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		work := func() (uuid.UUID, error) {
			if err := in.check(ctx, q, b); err != nil {
				return uuid.Nil, err
			}
			return startRun(ctx, q, p, b, in, nil)
		}
		if !save {
			if _, err := work(); err != nil {
				return err
			}
			return errUndo
		}
		id, err = accounting.Once(ctx, q, p, "finance.billing.upload", key, []any{in, lines}, work)
		return err
	})
	if errors.Is(err, errUndo) {
		err = nil
	}
	return id, err
}

// move is why a household gets a bill of its own.
type move struct {
	occupancy uuid.UUID
	kind      string
}

// startRun writes the bills as a draft, for someone at the office or for the application itself.
func startRun(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, in NewRun, because *move) (uuid.UUID, error) {
	row := dbgen.CreateBillingRunParams{
		TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, Month: in.Month, Title: in.Title, IssueOn: in.IssueOn, DueOn: in.DueOn, CreatedBy: p.UserID,
		FromFile: in.file != nil,
	}
	if because != nil {
		row.OccupancyID, row.Moved = &because.occupancy, &because.kind
	}
	r, err := q.CreateBillingRun(ctx, row)
	if database.Violated(err) == "billing_runs_one_per_month" {
		return uuid.Nil, accounting.Field("month", "There are bills for this month already.")
	}
	if err != nil {
		return uuid.Nil, err
	}
	if err := prepare(ctx, q, b, r, in); err != nil {
		return uuid.Nil, err
	}
	return r.ID, accounting.Record(ctx, q, p, b, "finance.billing.prepare", "billing_run", r.ID, r.Title, nil)
}

// prepare works out the bills of a run and what someone should look at.
func prepare(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.FinanceBillingRun, in NewRun) error {
	units, err := q.ListUnitsToBill(ctx, dbgen.ListUnitsToBillParams{Day: r.IssueOn, SocietyID: b.SocietyID})
	if err != nil {
		return err
	}
	lines, problems := map[uuid.UUID][]invoiceLine{}, []Problem{}
	if r.FromFile {
		known := map[uuid.UUID]bool{}
		for _, u := range units {
			known[u.ID] = true
		}
		for _, l := range in.file {
			if !known[l.UnitID] {
				return accounting.Field("unit", "Choose units of this society that are in use.")
			}
			kind := lineExtra
			if l.LateFee {
				kind = lineLateFee
			}
			lines[l.UnitID] = append(lines[l.UnitID], invoiceLine{Kind: kind, AccountID: l.AccountID, Description: l.Description, AmountMinor: l.AmountMinor})
		}
	} else if r.Month.Valid {
		if problems, err = monthly(ctx, q, b, r, units, lines); err != nil {
			return err
		}
	} else {
		known := map[uuid.UUID]bool{}
		for _, u := range units {
			known[u.ID] = true
		}
		for i, x := range in.Extra {
			for _, u := range x.Units {
				if !known[u.UnitID] {
					return accounting.Field(fmt.Sprintf("extra.%d.units", i), "Choose units of this society that are in use.")
				}
				lines[u.UnitID] = append(lines[u.UnitID], invoiceLine{Kind: lineExtra, AccountID: x.AccountID, Description: x.Description, AmountMinor: u.AmountMinor})
			}
		}
	}
	for _, u := range units {
		if len(lines[u.ID]) == 0 {
			continue
		}
		row := dbgen.CreateInvoiceParams{RunID: r.ID, UnitID: u.ID, ResidentID: u.ResidentID}
		if u.Names == "" {
			problems = append(problems, Problem{UnitID: u.ID, UnitCode: u.Code, Kind: noOwner})
		} else {
			row.BillTo = &u.Names
		}
		for i := range lines[u.ID] {
			l := &lines[u.ID][i]
			l.Position = i + 1
			row.TotalMinor += l.AmountMinor
			if l.Kind == lineLateFee {
				row.LateFeeMinor += l.AmountMinor
			}
		}
		id, err := q.CreateInvoice(ctx, row)
		if err != nil {
			return err
		}
		raw, err := json.Marshal(lines[u.ID])
		if err != nil {
			return err
		}
		if err := q.AddInvoiceLines(ctx, dbgen.AddInvoiceLinesParams{Lines: raw, InvoiceID: id}); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(problems)
	if err != nil {
		return err
	}
	return q.SetBillingProblems(ctx, dbgen.SetBillingProblemsParams{Problems: raw, ID: r.ID})
}

// monthly fills in the lines that follow from the charges and the late fee.
func monthly(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.FinanceBillingRun, units []dbgen.ListUnitsToBillRow, lines map[uuid.UUID][]invoiceLine) ([]Problem, error) {
	all, err := charges(ctx, q, b.ID)
	if err != nil {
		return nil, err
	}
	due := slices.DeleteFunc(all, func(c Charge) bool { return !c.counts(r.Month.Time) })
	// By account, so that the lines of every bill have the same order.
	slices.SortStableFunc(due, func(x, y Charge) int { return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)) })
	taxRows, err := q.ListTaxes(ctx, b.ID)
	if err != nil {
		return nil, err
	}
	rates := taxes{}
	for _, t := range taxRows {
		rates[t.ID] = t
	}
	overdue := map[uuid.UUID]int64{}
	if b.LateFeeKind != accounting.NoLateFee {
		rows, err := q.ListOverdueByUnit(ctx, dbgen.ListOverdueByUnitParams{
			BookID: b.ID, Before: accounting.Day(r.IssueOn.Time.AddDate(0, 0, -int(b.LateFeeGraceDays))),
		})
		if err != nil {
			return nil, err
		}
		for _, o := range rows {
			overdue[o.UnitID] = o.OverdueMinor
		}
	}
	account, err := q.AccountFor(ctx, dbgen.AccountForParams{BookID: b.ID, Purpose: ptr(accounting.LateFee)})
	if err != nil {
		return nil, err
	}
	counted := meters{}
	for _, c := range due {
		if c.MeterID != nil && counted[*c.MeterID] == nil {
			if counted[*c.MeterID], err = used(ctx, q, *c.MeterID, r.IssueOn); err != nil {
				return nil, err
			}
		}
	}
	booked, loc, err := bookingsToBill(ctx, q, b)
	if err != nil {
		return nil, err
	}
	problems := []Problem{}
	for _, u := range units {
		found, wrong := bill(u, due, rates, counted)
		for _, x := range booked[u.ID] {
			found = append(found, invoiceLine{Kind: lineBooking, AccountID: *x.AccountID, Description: bookingLine(x, loc), AmountMinor: x.ChargeMinor, BookingID: &x.BookingID})
		}
		if fee := lateFee(b, overdue[u.ID]); fee > 0 {
			found = append(found, invoiceLine{Kind: lineLateFee, AccountID: account, Description: "Late fee", AmountMinor: fee})
		}
		if len(found) == 0 && len(wrong) == 0 {
			wrong = append(wrong, Problem{UnitID: u.ID, UnitCode: u.Code, Kind: noCharge})
		}
		lines[u.ID] = found
		problems = append(problems, wrong...)
	}
	return problems, nil
}

// bookingsToBill lists the bookings of shared places that are on no bill yet, by unit. See ADR-0053.
func bookingsToBill(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook) (map[uuid.UUID][]dbgen.AmenityCharge, *time.Location, error) {
	society, err := q.GetSociety(ctx, b.SocietyID)
	if err != nil {
		return nil, nil, err
	}
	loc, err := time.LoadLocation(society.Timezone)
	if err != nil {
		return nil, nil, err
	}
	if err := q.LockBookingsToBill(ctx, &b.ID); err != nil {
		return nil, nil, err
	}
	rows, err := q.ListBookingsToBill(ctx, &b.ID)
	out := map[uuid.UUID][]dbgen.AmenityCharge{}
	for _, x := range rows {
		out[x.UnitID] = append(out[x.UnitID], x)
	}
	return out, loc, err
}

func bookingLine(x dbgen.AmenityCharge, loc *time.Location) string {
	text := x.Place + ", " + x.StartsAt.In(loc).Format("2 January 2006, 15:04")
	if x.Cancelled {
		text += " (cancelled late)"
	}
	return text
}

func ptr[T any](v T) *T { return &v }

func deref[T any](v *T) (out T) {
	if v != nil {
		out = *v
	}
	return out
}

// changeRun runs fn for a run whose status is one of those given.
func (s *Service) changeRun(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, from []string, fn func(*dbgen.Queries, dbgen.FinanceBook, dbgen.GetBillingRunRow) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadRun(ctx, q, p, id, permission)
		if err != nil {
			return err
		}
		if _, err := q.LockBook(ctx, b.ID); err != nil {
			return err
		}
		if r, err = q.GetBillingRun(ctx, id); err != nil {
			return err
		}
		if !slices.Contains(from, r.FinanceBillingRun.Status) {
			return errMovedOn
		}
		return fn(q, b, r)
	})
}

// PrepareAgain works out the bills of a month anew, after someone corrected a charge or the register.
func (s *Service) PrepareAgain(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeRun(ctx, p, id, authorization.InvoiceCreate, []string{draft}, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetBillingRunRow) error {
		if !r.FinanceBillingRun.Month.Valid {
			return apperr.Conflict("NOT_MONTHLY", "Discard these bills and write them again.")
		}
		if r.FinanceBillingRun.FromFile {
			return apperr.Conflict("FROM_FILE", "These bills came from a file. Discard them and bring in the corrected file.")
		}
		if err := clearRun(ctx, q, id); err != nil {
			return err
		}
		if err := prepare(ctx, q, b, r.FinanceBillingRun, NewRun{}); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.billing.prepare", "billing_run", id, r.FinanceBillingRun.Title, nil)
	})
}

func clearRun(ctx context.Context, q *dbgen.Queries, id uuid.UUID) error {
	if err := q.DeleteRunLines(ctx, id); err != nil {
		return err
	}
	return q.DeleteRunInvoices(ctx, id)
}

func sending(r dbgen.FinanceBillingRun) approval.Subject {
	return approval.Subject{
		Kind: approval.BillingRun, ID: r.ID, TenantID: r.TenantID, SocietyID: r.SocietyID, Summary: "Bills: " + r.Title,
		Permission: authorization.InvoiceApprove, Path: "/billing/" + r.ID.String(),
	}
}

func moveRun(ctx context.Context, q *dbgen.Queries, r dbgen.FinanceBillingRun, to string, by *uuid.UUID) error {
	n, err := q.MoveBillingRun(ctx, dbgen.MoveBillingRunParams{ToStatus: to, PublishedBy: by, ID: r.ID, FromStatuses: []string{r.Status}})
	return moved(n, err, errMovedOn.Message)
}

// SubmitRun asks for the approval that the bills need before anyone gets them.
func (s *Service) SubmitRun(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeRun(ctx, p, id, authorization.InvoiceCreate, []string{draft}, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetBillingRunRow) error {
		if r.Bills == 0 {
			return apperr.Conflict("NO_BILLS", "There are no bills to send. Add a charge for this month and prepare them again.")
		}
		if err := moveRun(ctx, q, r.FinanceBillingRun, inReview, nil); err != nil {
			return err
		}
		if err := approval.Open(ctx, q, p, sending(r.FinanceBillingRun)); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.billing.submit", "billing_run", id, r.FinanceBillingRun.Title, map[string]any{"bills": r.Bills, "total_minor": r.TotalMinor})
	})
}

func (s *Service) RejectRun(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.changeRun(ctx, p, id, authorization.InvoiceApprove, []string{inReview}, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetBillingRunRow) error {
		if err := in.Check(); err != nil {
			return err
		}
		if _, err := approval.Close(ctx, q, p, sending(r.FinanceBillingRun), approval.Rejected, &in.Reason); err != nil {
			return err
		}
		if err := moveRun(ctx, q, r.FinanceBillingRun, draft, nil); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.billing.reject", "billing_run", id, r.FinanceBillingRun.Title, map[string]any{"reason": in.Reason})
	})
}

func (s *Service) DiscardRun(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeRun(ctx, p, id, authorization.InvoiceCreate, []string{draft, inReview}, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetBillingRunRow) error {
		if r.FinanceBillingRun.Status == inReview {
			if _, err := approval.Close(ctx, q, p, sending(r.FinanceBillingRun), approval.Withdrawn, nil); err != nil {
				return err
			}
		}
		if err := clearRun(ctx, q, id); err != nil {
			return err
		}
		if err := moveRun(ctx, q, r.FinanceBillingRun, discarded, nil); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.billing.discard", "billing_run", id, r.FinanceBillingRun.Title, nil)
	})
}

// ApproveRun sends the bills: each gets its number, is posted, and takes what the unit has paid ahead. The
// person who asked for approval cannot give it.
func (s *Service) ApproveRun(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeRun(ctx, p, id, authorization.InvoiceApprove, []string{inReview}, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetBillingRunRow) error {
		run := r.FinanceBillingRun
		if unit, err := withoutLateFee(ctx, q, b, id); err != nil {
			return err
		} else if unit != "" {
			return apperr.Conflict("PAID_IN_TIME", "The bill for "+unit+" has a late fee, but a payment entered since then had arrived in time. Discard these bills and prepare them again.")
		}
		if _, err := approval.Close(ctx, q, p, sending(run), approval.Approved, nil); err != nil {
			return err
		}
		bills, err := q.ListInvoicesToPublish(ctx, id)
		if err != nil {
			return err
		}
		rows, err := q.ListInvoiceLinesOfRun(ctx, id)
		if err != nil {
			return err
		}
		income := map[uuid.UUID][]accounting.Line{}
		for _, l := range rows {
			income[l.InvoiceID] = append(income[l.InvoiceID], accounting.CreditTo(l.AccountID, l.AmountMinor))
		}
		desk, err := openDesk(ctx, q, b, p.UserID)
		if err != nil {
			return err
		}
		last, err := accounting.Number(ctx, q, b, "invoice", len(bills))
		if err != nil {
			return err
		}
		for i, inv := range bills {
			number := last - int32(len(bills)-1-i) //nolint:gosec // Fewer bills than units.
			if err := q.PublishInvoice(ctx, dbgen.PublishInvoiceParams{Number: &number, Prefix: b.BillPrefix, ID: inv.ID}); err != nil {
				return err
			}
			if _, err := accounting.Post(ctx, q, b, accounting.Entry{
				On: inv.IssueOn, Source: accounting.FromInvoice, SourceID: inv.ID, By: p.UserID,
				Narration: fmt.Sprintf("Bill %s%d for %s: %s", b.BillPrefix, number, inv.UnitCode, run.Title),
				Lines:     append([]accounting.Line{accounting.Debit(desk.dues, inv.TotalMinor).For(inv.UnitID)}, income[inv.ID]...),
			}); err != nil {
				return err
			}
			if err := desk.settle(ctx, q, inv.UnitID, inv.UnitCode, inv.IssueOn); err != nil {
				return err
			}
		}
		if err := moveRun(ctx, q, run, published, &p.UserID); err != nil {
			return err
		}
		if err := scheduleReminders(ctx, q, run); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.billing.publish", "billing_run", id, run.Title, map[string]any{"bills": len(bills), "total_minor": r.TotalMinor})
	})
}
