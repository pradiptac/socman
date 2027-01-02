package finance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/approval"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// A payer owes the society money but owns no home: a shop in the building, or a company with a mobile tower on
// the roof. Their bills are in the books of the society, apart from the dues of homes. See ADR-0068.

type PayerListItem struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Kind   string    `json:"kind"`
	Status string    `json:"status"`
	// MonthlyMinor is what they pay for this month, before tax.
	MonthlyMinor int64 `json:"monthly_minor"`
	OpenMinor    int64 `json:"open_minor"`
	OverdueMinor int64 `json:"overdue_minor"`
}

func (s *Service) Payers(ctx context.Context, p *authorization.Principal, bookID uuid.UUID) (out []PayerListItem, err error) {
	err = accounting.InBook(ctx, s.db, p, bookID, authorization.InvoiceView, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		today, err := accounting.Today(ctx, q, b.SocietyID)
		if err != nil {
			return err
		}
		rows, err := q.ListPayers(ctx, dbgen.ListPayersParams{Today: today, BookID: bookID})
		out = httpx.Convert(rows, func(r dbgen.ListPayersRow) PayerListItem { return PayerListItem(r) })
		return err
	})
	return out, err
}

// mostBills is how many bills one decision can send out. The query that reads them has the same limit.
const mostBills = 500

type NewPayer struct {
	Name string `json:"name"`
	// Kind is one of: shop, tower, advert, other.
	Kind    string  `json:"kind"`
	Contact *string `json:"contact"`
	Phone   *string `json:"phone"`
	Email   *string `json:"email"`
	// Address and TaxNumber stand on the bills.
	Address   *string `json:"address"`
	TaxNumber *string `json:"tax_number"`
	Note      *string `json:"note"`
}

func (in *NewPayer) check() error {
	in.Name = strings.TrimSpace(in.Name)
	var v validate.Validator
	v.Text("name", in.Name, 120)
	v.OneOf("kind", in.Kind, "shop", "tower", "advert", "other")
	for _, f := range []struct {
		name  string
		value **string
		limit int
	}{{"contact", &in.Contact, 120}, {"phone", &in.Phone, 30}, {"email", &in.Email, 254}, {"address", &in.Address, 300}, {"tax_number", &in.TaxNumber, 40}, {"note", &in.Note, 500}} {
		*f.value = validate.Clean(*f.value)
		v.Optional(f.name, *f.value, f.limit)
	}
	if in.Email != nil {
		v.Email("email", *in.Email)
	}
	return v.Err()
}

func explainPayer(err error) error {
	if database.Violated(err) == "payers_one_per_name" {
		return accounting.Field("name", "Somebody else in this list has this name.")
	}
	return err
}

func (s *Service) AddPayer(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in NewPayer, key string) (id uuid.UUID, err error) {
	err = accounting.ChangeBook(ctx, s.db, p, bookID, authorization.InvoiceCreate, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		id, err = accounting.Once(ctx, q, p, "finance.payer.create", key, in, func() (uuid.UUID, error) {
			if err := in.check(); err != nil {
				return uuid.Nil, err
			}
			id, err := q.CreatePayer(ctx, dbgen.CreatePayerParams{
				TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, Name: in.Name, Kind: in.Kind, Contact: in.Contact, Phone: in.Phone, Email: in.Email,
				Address: in.Address, TaxNumber: in.TaxNumber, Note: in.Note,
			})
			if err != nil {
				return id, explainPayer(err)
			}
			return id, accounting.Record(ctx, q, p, b, "finance.payer.create", "payer", id, in.Name, map[string]any{"kind": in.Kind})
		})
		return err
	})
	return id, err
}

type Payer struct {
	ID uuid.UUID `json:"id"`
	NewPayer
	BookID   uuid.UUID       `json:"book_id"`
	Currency string          `json:"currency"`
	Status   string          `json:"status"`
	Version  int32           `json:"version"`
	Dues     []PayerDue      `json:"dues"`
	Bills    []PayerBillItem `json:"bills"`
	// Link lets the payer see their bills. Null when none works.
	Link *PayerLink `json:"link"`
}

// PayerDue is what somebody pays every month.
type PayerDue struct {
	ID uuid.UUID `json:"id"`
	NewPayerDue
	AccountName string `json:"account_name"`
	// BilledUntil is the last month that has a bill for it.
	BilledUntil pgtype.Date `json:"billed_until"`
}

type NewPayerDue struct {
	Name        string      `json:"name"`
	AccountID   uuid.UUID   `json:"account_id"`
	AmountMinor int64       `json:"amount_minor"`
	TaxIDs      []uuid.UUID `json:"tax_ids"`
	FirstMonth  pgtype.Date `json:"first_month"`
	LastMonth   pgtype.Date `json:"last_month"`
}

type PayerBillItem struct {
	ID      uuid.UUID `json:"id"`
	PayerID uuid.UUID `json:"payer_id"`
	// Label is the number as people see it. Null until somebody approved the bill.
	Label      *string     `json:"label"`
	BillTo     string      `json:"bill_to"`
	IssueOn    pgtype.Date `json:"issue_on"`
	DueOn      pgtype.Date `json:"due_on"`
	TotalMinor int64       `json:"total_minor"`
	// CreditedMinor is what was taken off after the bill was sent.
	CreditedMinor int64 `json:"credited_minor"`
	PaidMinor     int64 `json:"paid_minor"`
	OpenMinor     int64 `json:"open_minor"`
	// Status is one of: draft, published, cancelled.
	Status string `json:"status"`
	Title  string `json:"title"`
}

func payerBillItem(r dbgen.ListPayerBillsRow) PayerBillItem {
	return PayerBillItem{r.ID, r.PayerID, r.Label, r.BillTo, r.IssueOn, r.DueOn, r.TotalMinor, r.CreditedMinor, r.PaidMinor, r.OpenMinor, r.Status, r.Title}
}

func loadPayer(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.FinancePayer, dbgen.FinanceBook, error) {
	r, err := q.GetPayer(ctx, id)
	if err := accounting.Found(err, "payer"); err != nil {
		return r, dbgen.FinanceBook{}, err
	}
	b, err := accounting.Load(ctx, q, p, r.BookID, permission, "payer")
	return r, b, err
}

func (s *Service) Payer(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Payer, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadPayer(ctx, q, p, id, authorization.InvoiceView)
		if err != nil {
			return err
		}
		out = Payer{
			ID: r.ID, NewPayer: NewPayer{r.Name, r.Kind, r.Contact, r.Phone, r.Email, r.Address, r.TaxNumber, r.Note},
			BookID: b.ID, Currency: b.Currency, Status: r.Status, Version: r.Version,
		}
		dues, err := q.ListPayerDues(ctx, id)
		if err != nil {
			return err
		}
		out.Dues = httpx.Convert(dues, func(r dbgen.ListPayerDuesRow) PayerDue {
			d := r.FinancePayerDue
			return PayerDue{d.ID, NewPayerDue{d.Name, d.AccountID, d.AmountMinor, d.TaxIds, d.FirstMonth, d.LastMonth}, r.AccountName, r.BilledUntil}
		})
		bills, err := q.ListPayerBills(ctx, dbgen.ListPayerBillsParams{PayerID: &id})
		if err != nil {
			return err
		}
		out.Bills = httpx.Convert(bills, payerBillItem)
		out.Link, err = linkOf(ctx, q, id)
		return err
	})
	return out, err
}

type PayerChange struct {
	NewPayer
	// Status is active or closed. Somebody who is closed gets no more bills.
	Status  string `json:"status"`
	Version int32  `json:"version"`
}

// UpdatePayer leaves the bills that were written before as they are.
func (s *Service) UpdatePayer(ctx context.Context, p *authorization.Principal, id uuid.UUID, in PayerChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		_, b, err := loadPayer(ctx, q, p, id, authorization.InvoiceCreate)
		if err != nil {
			return err
		}
		if in.Status != "active" && in.Status != "closed" {
			return accounting.Field("status", "Choose one of: active, closed.")
		}
		if err := in.check(); err != nil {
			return err
		}
		n, err := q.UpdatePayer(ctx, dbgen.UpdatePayerParams{
			Name: in.Name, Kind: in.Kind, Contact: in.Contact, Phone: in.Phone, Email: in.Email, Address: in.Address, TaxNumber: in.TaxNumber, Note: in.Note,
			Status: in.Status, ID: id, Version: in.Version,
		})
		if err := accounting.One(n, explainPayer(err)); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.payer.update", "payer", id, in.Name, map[string]any{"kind": in.Kind, "status": in.Status})
	})
}

// goesTo checks where the money of a line is counted, and its taxes. Name is the field of the line.
func goesTo(ctx context.Context, q *dbgen.Queries, bookID, account uuid.UUID, taxIDs []uuid.UUID, rates taxes, name string) error {
	for _, id := range taxIDs {
		if t, known := rates[id]; !known || t.Status != "active" || t.Kind != taxAdded {
			return accounting.Field(name+"tax_ids", "Choose taxes from the list.")
		}
	}
	return postable(ctx, q, bookID, account, name+"account_id", accounting.Income, accounting.Equity, accounting.Liability)
}

func ratesOf(ctx context.Context, q *dbgen.Queries, bookID uuid.UUID) (taxes, error) {
	rows, err := q.ListTaxes(ctx, bookID)
	out := taxes{}
	for _, t := range rows {
		out[t.ID] = t
	}
	return out, err
}

func (s *Service) AddPayerDue(ctx context.Context, p *authorization.Principal, payerID uuid.UUID, in NewPayerDue) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadPayer(ctx, q, p, payerID, authorization.InvoiceCreate)
		if err != nil {
			return err
		}
		if in.TaxIDs = distinct(in.TaxIDs); in.TaxIDs == nil {
			in.TaxIDs = []uuid.UUID{}
		}
		in.Name = strings.TrimSpace(in.Name)
		var v validate.Validator
		v.Text("name", in.Name, 120)
		v.Check(in.AmountMinor > 0 && in.AmountMinor <= accounting.MaxAmount, "amount_minor", "Enter more than zero.")
		firstDay(&v, "first_month", in.FirstMonth)
		if in.LastMonth.Valid {
			firstDay(&v, "last_month", in.LastMonth)
			v.Check(!in.LastMonth.Time.Before(in.FirstMonth.Time), "last_month", "Choose a month that is not before the first.")
		}
		if err := v.Err(); err != nil {
			return err
		}
		rates, err := ratesOf(ctx, q, b.ID)
		if err != nil {
			return err
		}
		if err := goesTo(ctx, q, b.ID, in.AccountID, in.TaxIDs, rates, ""); err != nil {
			return err
		}
		if id, err = q.CreatePayerDue(ctx, dbgen.CreatePayerDueParams{
			TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, PayerID: payerID, Name: in.Name, AccountID: in.AccountID, AmountMinor: in.AmountMinor,
			TaxIds: in.TaxIDs, FirstMonth: in.FirstMonth, LastMonth: in.LastMonth,
		}); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.payer_due.create", "payer_due", id, r.Name+": "+in.Name, map[string]any{
			"amount_minor": in.AmountMinor, "first_month": in.FirstMonth, "last_month": in.LastMonth,
		})
	})
	return id, err
}

func (s *Service) withDue(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, dbgen.FinanceBook, dbgen.GetPayerDueRow) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		d, err := q.GetPayerDue(ctx, id)
		if err := accounting.Found(err, "monthly amount"); err != nil {
			return err
		}
		b, err := accounting.Lock(ctx, q, p, d.FinancePayerDue.BookID, authorization.InvoiceCreate, "monthly amount")
		if err != nil {
			return err
		}
		if d, err = q.GetPayerDue(ctx, id); err != nil {
			return err
		}
		return fn(q, b, d)
	})
}

type PayerDueEnd struct {
	LastMonth pgtype.Date `json:"last_month"`
}

func (s *Service) EndPayerDue(ctx context.Context, p *authorization.Principal, id uuid.UUID, in PayerDueEnd) error {
	return s.withDue(ctx, p, id, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetPayerDueRow) error {
		d := r.FinancePayerDue
		var v validate.Validator
		firstDay(&v, "last_month", in.LastMonth)
		v.Check(!in.LastMonth.Time.Before(d.FirstMonth.Time), "last_month", "Choose a month that is not before the first.")
		v.Check(!r.BilledUntil.Valid || !in.LastMonth.Time.Before(r.BilledUntil.Time), "last_month", "There are bills for this up to "+r.BilledUntil.Time.Format("January 2006")+".")
		if err := v.Err(); err != nil {
			return err
		}
		if err := q.EndPayerDue(ctx, dbgen.EndPayerDueParams{LastMonth: in.LastMonth, ID: id}); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.payer_due.end", "payer_due", id, r.PayerName+": "+d.Name, map[string]any{"last_month": in.LastMonth})
	})
}

// RemovePayerDue takes away one that was entered by mistake.
func (s *Service) RemovePayerDue(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.withDue(ctx, p, id, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetPayerDueRow) error {
		if r.BilledUntil.Valid {
			return apperr.Conflict("IN_USE", "There are bills for this, so it cannot be removed. Choose its last month instead.")
		}
		remove := q.DeletePayerDue
		if r.Used { // By bills that were discarded or cancelled, and still name it.
			remove = q.HidePayerDue
		}
		if err := remove(ctx, id); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.payer_due.delete", "payer_due", id, r.PayerName+": "+r.FinancePayerDue.Name, map[string]any{"amount_minor": r.FinancePayerDue.AmountMinor})
	})
}

type PayerRunItem struct {
	ID uuid.UUID `json:"id"`
	// Month is null for a bill that is not for a month.
	Month      pgtype.Date `json:"month"`
	Title      string      `json:"title"`
	Status     string      `json:"status"`
	Bills      int64       `json:"bills"`
	TotalMinor int64       `json:"total_minor"`
	OpenMinor  int64       `json:"open_minor"`
	CreatedAt  time.Time   `json:"created_at"`
}

func (s *Service) PayerRuns(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[PayerRunItem], err error) {
	err = accounting.InBook(ctx, s.db, p, bookID, authorization.InvoiceView, func(q *dbgen.Queries, _ dbgen.FinanceBook) error {
		rows, err := q.ListPayerRuns(ctx, dbgen.ListPayerRunsParams{BookID: bookID, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListPayerRunsRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
			func(r dbgen.ListPayerRunsRow) PayerRunItem {
				return PayerRunItem{r.ID, r.Month, r.Title, r.Status, r.Bills, r.TotalMinor, r.OpenMinor, r.CreatedAt}
			})
		return err
	})
	return page, err
}

// NewPayerRun writes the bills of a month from what each payer owes, or one bill with the lines given.
type NewPayerRun struct {
	Month   pgtype.Date `json:"month"`
	PayerID *uuid.UUID  `json:"payer_id"`
	Title   string      `json:"title"`
	IssueOn pgtype.Date `json:"issue_on"`
	// DueOn follows from the book's rules when it is left out.
	DueOn pgtype.Date `json:"due_on"`
	Lines []PayerLine `json:"lines"`
}

type PayerLine struct {
	Description string      `json:"description"`
	AccountID   uuid.UUID   `json:"account_id"`
	AmountMinor int64       `json:"amount_minor"`
	TaxIDs      []uuid.UUID `json:"tax_ids"`
	dueID       *uuid.UUID
}

// payerBill is a bill about to be written.
type payerBill struct {
	payer              uuid.UUID
	billTo             string
	address, taxNumber *string
	lines              []PayerLine
	rows               []payerBillRow
	total              int64
}

type payerBillRow struct {
	Position    int        `json:"position"`
	DueID       *uuid.UUID `json:"due_id"`
	TaxID       *uuid.UUID `json:"tax_id"`
	AccountID   uuid.UUID  `json:"account_id"`
	Description string     `json:"description"`
	AmountMinor int64      `json:"amount_minor"`
}

func (in *NewPayerRun) check(today pgtype.Date, b dbgen.FinanceBook) error {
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
		v.Check(in.PayerID == nil && len(in.Lines) == 0, "lines", "The bills of a month follow from the monthly amounts.")
		in.Title = in.Month.Time.Format("January 2006")
		return v.Err()
	}
	v.Check(in.PayerID != nil, "payer_id", "Choose who gets the bill.")
	v.Text("title", in.Title, 80)
	v.Check(len(in.Lines) >= 1 && len(in.Lines) <= 20, "lines", "Say what the bill is for.")
	for i := range in.Lines {
		l, name := &in.Lines[i], fmt.Sprintf("lines.%d.", i)
		l.Description, l.TaxIDs = strings.TrimSpace(l.Description), distinct(l.TaxIDs)
		v.Text(name+"description", l.Description, 200)
		v.Check(l.AmountMinor > 0 && l.AmountMinor <= accounting.MaxAmount, name+"amount_minor", "Enter more than zero.")
	}
	return v.Err()
}

func (s *Service) PreparePayerRun(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in NewPayerRun, key string) (id uuid.UUID, err error) {
	err = accounting.ChangeBook(ctx, s.db, p, bookID, authorization.InvoiceCreate, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		id, err = accounting.Once(ctx, q, p, "finance.payer_run.prepare", key, in, func() (uuid.UUID, error) { return preparePayerRun(ctx, q, p, b, in) })
		return err
	})
	return id, err
}

var errNobodyOwes = apperr.Conflict("NOTHING_DUE", "Nothing is due for this month that has no bill yet.")

// preparePayerRun writes the bills and asks a second person for their approval.
func preparePayerRun(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, in NewPayerRun) (uuid.UUID, error) {
	today, err := accounting.Today(ctx, q, b.SocietyID)
	if err != nil {
		return uuid.Nil, err
	}
	if err := in.check(today, b); err != nil {
		return uuid.Nil, err
	}
	rates, err := ratesOf(ctx, q, b.ID)
	if err != nil {
		return uuid.Nil, err
	}
	var bills []payerBill
	if in.Month.Valid {
		due, err := q.ListPayerDuesToBill(ctx, dbgen.ListPayerDuesToBillParams{BookID: b.ID, Month: in.Month})
		if err != nil {
			return uuid.Nil, err
		}
		for _, d := range due {
			var closed *apperr.Error
			if err := postable(ctx, q, b.ID, d.AccountID, "month"); err != nil && !errors.As(err, &closed) {
				return uuid.Nil, err
			} else if err != nil {
				return uuid.Nil, accounting.Field("month", "The account that “"+d.Name+"” of "+d.PayerName+" is counted in was closed. End that amount and enter it with another account.")
			}
			if len(bills) == 0 || bills[len(bills)-1].payer != d.PayerID {
				bills = append(bills, payerBill{payer: d.PayerID, billTo: d.PayerName, address: d.Address, taxNumber: d.TaxNumber})
			}
			last := &bills[len(bills)-1]
			last.lines = append(last.lines, PayerLine{d.Name, d.AccountID, d.AmountMinor, d.TaxIds, &d.ID})
		}
		if len(bills) == 0 {
			return uuid.Nil, errNobodyOwes
		}
		if len(bills) > mostBills {
			return uuid.Nil, accounting.Field("month", fmt.Sprintf("One set holds at most %d bills.", mostBills))
		}
	} else {
		r, err := q.GetPayer(ctx, *in.PayerID)
		if err != nil && !database.IsNoRows(err) {
			return uuid.Nil, err
		}
		if err != nil || r.BookID != b.ID || r.Status != "active" {
			return uuid.Nil, accounting.Field("payer_id", "Choose somebody from the list.")
		}
		for i, l := range in.Lines {
			if err := goesTo(ctx, q, b.ID, l.AccountID, l.TaxIDs, rates, fmt.Sprintf("lines.%d.", i)); err != nil {
				return uuid.Nil, err
			}
		}
		bills = []payerBill{{payer: r.ID, billTo: r.Name, address: r.Address, taxNumber: r.TaxNumber, lines: in.Lines}}
	}
	sum := int64(0)
	for i := range bills {
		if err := bills[i].add(rates); err != nil {
			return uuid.Nil, err
		}
		sum += bills[i].total
	}
	run, err := q.CreatePayerRun(ctx, dbgen.CreatePayerRunParams{TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, Month: in.Month, Title: in.Title, CreatedBy: p.UserID})
	if err != nil {
		return uuid.Nil, err
	}
	for _, x := range bills {
		if err := x.write(ctx, q, b, run.ID, in); err != nil {
			return uuid.Nil, err
		}
	}
	if err := approval.Open(ctx, q, p, decidingPayers(run)); err != nil {
		return uuid.Nil, err
	}
	return run.ID, accounting.Record(ctx, q, p, b, "finance.payer_run.prepare", "payer_run", run.ID, run.Title, map[string]any{"bills": len(bills), "total_minor": sum})
}

// add works out the taxes and the total.
func (x *payerBill) add(rates taxes) error {
	taxed := taxing{rates: rates}
	for _, l := range x.lines {
		x.rows = append(x.rows, payerBillRow{DueID: l.dueID, AccountID: l.AccountID, Description: l.Description, AmountMinor: l.AmountMinor})
		taxed.add(l.AmountMinor, l.TaxIDs)
	}
	added, beyond := taxed.lines()
	for _, t := range added {
		x.rows = append(x.rows, payerBillRow{TaxID: t.TaxID, AccountID: t.AccountID, Description: t.Description, AmountMinor: t.AmountMinor})
	}
	for i := range x.rows {
		x.rows[i].Position = i + 1
		x.total += x.rows[i].AmountMinor
	}
	if len(beyond) > 0 || x.total > accounting.MaxAmount {
		return accounting.Field("lines", "The bill for "+x.billTo+" comes to more than an amount may be.")
	}
	return nil
}

func (x *payerBill) write(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, runID uuid.UUID, in NewPayerRun) error {
	id, err := q.CreatePayerBill(ctx, dbgen.CreatePayerBillParams{
		TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, RunID: runID, PayerID: x.payer, BillTo: x.billTo, Address: x.address, TaxNumber: x.taxNumber,
		IssueOn: in.IssueOn, DueOn: in.DueOn, TotalMinor: x.total,
	})
	if err != nil {
		return err
	}
	raw, err := json.Marshal(x.rows)
	if err != nil {
		return err
	}
	return q.AddPayerBillLines(ctx, dbgen.AddPayerBillLinesParams{Lines: raw, BillID: id})
}

// prepareOthers writes the bills of a month in the name of the person who switched this on.
func prepareOthers(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, month pgtype.Date, by uuid.UUID) error {
	today, err := accounting.Today(ctx, q, b.SocietyID)
	if err != nil {
		return err
	}
	p := &authorization.Principal{UserID: by, TenantID: b.TenantID, SocietyID: b.SocietyID}
	_, err = preparePayerRun(ctx, q, p, b, NewPayerRun{Month: month, IssueOn: today})
	var refused *apperr.Error
	if errors.As(err, &refused) {
		if errors.Is(err, errNobodyOwes) {
			return nil
		}
		// Such as an account that was closed. Nothing was written before it was noticed.
		return tellBillers(ctx, q, b, "The bills for shops and others could not be prepared for "+month.Time.Format("January 2006"), "/payers", "book", b.ID)
	}
	return err
}

func decidingPayers(r dbgen.FinancePayerRun) approval.Subject {
	return approval.Subject{
		Kind: approval.PayerRun, ID: r.ID, TenantID: r.TenantID, SocietyID: r.SocietyID, Summary: "Bills for shops and others: " + r.Title,
		Permission: authorization.InvoiceApprove, Path: "/payers/bills/" + r.ID.String(),
	}
}

type PayerRun struct {
	ID        uuid.UUID           `json:"id"`
	BookID    uuid.UUID           `json:"book_id"`
	Currency  string              `json:"currency"`
	Month     pgtype.Date         `json:"month"`
	Title     string              `json:"title"`
	Status    string              `json:"status"`
	CreatedBy string              `json:"created_by"`
	CreatedAt time.Time           `json:"created_at"`
	Bills     []PayerBillItem     `json:"bills"`
	Decisions []approval.Decision `json:"decisions"`
}

func loadPayerRun(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetPayerRunRow, dbgen.FinanceBook, error) {
	r, err := q.GetPayerRun(ctx, id)
	if err := accounting.Found(err, "set of bills"); err != nil {
		return r, dbgen.FinanceBook{}, err
	}
	b, err := accounting.Load(ctx, q, p, r.FinancePayerRun.BookID, permission, "set of bills")
	return r, b, err
}

func (s *Service) PayerRun(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out PayerRun, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		row, b, err := loadPayerRun(ctx, q, p, id, authorization.InvoiceView)
		if err != nil {
			return err
		}
		r := row.FinancePayerRun
		out = PayerRun{ID: r.ID, BookID: b.ID, Currency: b.Currency, Month: r.Month, Title: r.Title, Status: r.Status, CreatedBy: row.CreatedByName, CreatedAt: r.CreatedAt}
		bills, err := q.ListPayerBills(ctx, dbgen.ListPayerBillsParams{RunID: &id})
		if err != nil {
			return err
		}
		out.Bills = httpx.Convert(bills, payerBillItem)
		out.Decisions, err = approval.History(ctx, q, p, approval.PayerRun, id)
		return err
	})
	return out, err
}

func (s *Service) decidePayerRun(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission, outcome string, reason *string, fn func(*dbgen.Queries, dbgen.FinanceBook, dbgen.FinancePayerRun) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		row, b, err := loadPayerRun(ctx, q, p, id, permission)
		if err != nil {
			return err
		}
		r := row.FinancePayerRun
		if _, err := q.LockBook(ctx, b.ID); err != nil {
			return err
		}
		if _, err := approval.Close(ctx, q, p, decidingPayers(r), outcome, reason); err != nil {
			return err
		}
		move := dbgen.MovePayerRunParams{ToStatus: discarded, ID: id}
		if outcome == approval.Approved {
			move.ToStatus, move.PublishedBy = published, &p.UserID
		}
		n, err := q.MovePayerRun(ctx, move)
		if err := moved(n, err, errMovedOn.Message); err != nil {
			return err
		}
		if err := fn(q, b, r); err != nil {
			return err
		}
		meta := map[string]any{}
		if reason != nil {
			meta["reason"] = *reason
		}
		action := map[string]string{approval.Approved: "approve", approval.Rejected: "reject", approval.Withdrawn: "withdraw"}[outcome]
		return accounting.Record(ctx, q, p, b, "finance.payer_run."+action, "payer_run", id, r.Title, meta)
	})
}

func discardBills(ctx context.Context) func(*dbgen.Queries, dbgen.FinanceBook, dbgen.FinancePayerRun) error {
	return func(q *dbgen.Queries, _ dbgen.FinanceBook, r dbgen.FinancePayerRun) error {
		return q.DiscardPayerBills(ctx, r.ID)
	}
}

func (s *Service) RejectPayerRun(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	if err := in.Check(); err != nil {
		return err
	}
	return s.decidePayerRun(ctx, p, id, authorization.InvoiceApprove, approval.Rejected, &in.Reason, discardBills(ctx))
}

func (s *Service) WithdrawPayerRun(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.decidePayerRun(ctx, p, id, authorization.InvoiceCreate, approval.Withdrawn, nil, discardBills(ctx))
}

func owedByOthers(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook) (uuid.UUID, error) {
	return q.AccountFor(ctx, dbgen.AccountForParams{BookID: b.ID, Purpose: ptr(accounting.Payers)})
}

// ApprovePayerRun gives each bill its number and posts it.
func (s *Service) ApprovePayerRun(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.decidePayerRun(ctx, p, id, authorization.InvoiceApprove, approval.Approved, nil, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.FinancePayerRun) error {
		bills, err := q.ListPayerBills(ctx, dbgen.ListPayerBillsParams{RunID: &id})
		if err != nil {
			return err
		}
		owed, err := owedByOthers(ctx, q, b)
		if err != nil {
			return err
		}
		last, err := accounting.Number(ctx, q, b, "payer_bill", len(bills))
		if err != nil {
			return err
		}
		for i, x := range bills {
			number := last - int32(len(bills)-1-i) //nolint:gosec // At most 500 bills.
			if err := q.PublishPayerBill(ctx, dbgen.PublishPayerBillParams{Number: &number, ID: x.ID}); err != nil {
				return err
			}
			rows, err := q.ListPayerBillLines(ctx, x.ID)
			if err != nil {
				return err
			}
			lines := []accounting.Line{accounting.Debit(owed, x.TotalMinor)}
			for _, l := range rows {
				lines = append(lines, accounting.CreditTo(l.AccountID, l.AmountMinor))
			}
			if _, err := accounting.Post(ctx, q, b, accounting.Entry{
				On: x.IssueOn, Source: accounting.FromPayerBill, SourceID: x.ID, By: p.UserID,
				Narration: fmt.Sprintf("Bill N%d for %s: %s", number, x.BillTo, r.Title), Lines: lines,
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

// PayerBill is a bill with what was paid on it, ready to print.
type PayerBill struct {
	PayerBillItem
	BookID    uuid.UUID         `json:"book_id"`
	RunID     uuid.UUID         `json:"run_id"`
	Month     pgtype.Date       `json:"month"`
	Currency  string            `json:"currency"`
	Issuer    accounting.Issuer `json:"issuer"`
	Logo      string            `json:"logo"`
	Address   *string           `json:"address"`
	TaxNumber *string           `json:"tax_number"`
	Lines     []PayerBillLine   `json:"lines"`
	Payments  []PayerPayment    `json:"payments"`
	// Reductions are what took something off it since it was sent.
	Reductions []PayerReduction `json:"reductions"`
	EntryID    *uuid.UUID       `json:"entry_id"`
	// CorrectionID is a request to cancel or lower it that nobody has decided yet.
	CorrectionID *uuid.UUID `json:"correction_id"`
}

type PayerBillLine struct {
	ID            uuid.UUID `json:"id"`
	Description   string    `json:"description"`
	AccountName   string    `json:"account_name"`
	AmountMinor   int64     `json:"amount_minor"`
	CreditedMinor int64     `json:"credited_minor"`
	IsTax         bool      `json:"is_tax"`
}

type PayerReduction struct {
	ID          uuid.UUID `json:"id"`
	Number      int32     `json:"number"`
	AmountMinor int64     `json:"amount_minor"`
	Reason      string    `json:"reason"`
	DecidedAt   time.Time `json:"decided_at"`
}

type PayerPayment struct {
	ID          uuid.UUID   `json:"id"`
	Number      int32       `json:"number"`
	ReceivedOn  pgtype.Date `json:"received_on"`
	Method      string      `json:"method"`
	Reference   *string     `json:"reference"`
	AmountMinor int64       `json:"amount_minor"`
	// Status is received, or reversed for one that no longer counts.
	Status       string     `json:"status"`
	MoneyAccount string     `json:"money_account"`
	CorrectionID *uuid.UUID `json:"correction_id"`
}

func (s *Service) PayerBill(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out PayerBill, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := q.GetPayerBill(ctx, id)
		if err := accounting.Found(err, "bill"); err != nil {
			return err
		}
		x := r.FinancePayerBill
		b, err := accounting.Load(ctx, q, p, x.BookID, authorization.InvoiceView, "bill")
		if err != nil {
			return err
		}
		out = PayerBill{
			PayerBillItem: PayerBillItem{x.ID, x.PayerID, x.Label, x.BillTo, x.IssueOn, x.DueOn, x.TotalMinor, x.CreditedMinor, x.PaidMinor, x.OpenMinor, x.Status, r.Title},
			BookID:        b.ID, RunID: x.RunID, Month: r.Month, Currency: b.Currency, Address: x.Address, TaxNumber: x.TaxNumber,
		}
		out.Logo = logoOf(b)
		if out.Issuer, err = accounting.IssuerOf(ctx, q, b); err != nil {
			return err
		}
		lines, err := q.ListPayerBillLines(ctx, id)
		if err != nil {
			return err
		}
		out.Lines = httpx.Convert(lines, func(l dbgen.ListPayerBillLinesRow) PayerBillLine {
			return PayerBillLine{l.ID, l.Description, l.AccountName, l.AmountMinor, l.CreditedMinor, l.TaxID != nil}
		})
		lowered, err := q.ListPayerReductions(ctx, &id)
		if err != nil {
			return err
		}
		out.Reductions = httpx.Convert(lowered, func(r dbgen.ListPayerReductionsRow) PayerReduction { return PayerReduction(r) })
		paid, err := q.ListPayerPayments(ctx, id)
		if err != nil {
			return err
		}
		out.Payments = httpx.Convert(paid, func(r dbgen.ListPayerPaymentsRow) PayerPayment { return PayerPayment(r) })
		out.EntryID, out.CorrectionID, err = office(ctx, q, accounting.FromPayerBill, id)
		return err
	})
	return out, err
}

type NewPayerPayment struct {
	MoneyAccountID uuid.UUID   `json:"money_account_id"`
	Method         string      `json:"method"`
	Reference      *string     `json:"reference"`
	ReceivedOn     pgtype.Date `json:"received_on"`
	AmountMinor    int64       `json:"amount_minor"`
}

// RecordPayerPayment enters money for one bill, and never more than is open on it.
func (s *Service) RecordPayerPayment(ctx context.Context, p *authorization.Principal, billID uuid.UUID, in NewPayerPayment, key string) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := q.GetPayerBill(ctx, billID)
		if err := accounting.Found(err, "bill"); err != nil {
			return err
		}
		b, err := accounting.Lock(ctx, q, p, r.FinancePayerBill.BookID, authorization.PaymentRecord, "bill")
		if err != nil {
			return err
		}
		id, err = accounting.Once(ctx, q, p, "finance.payer_payment.record:"+billID.String(), key, in, func() (uuid.UUID, error) { return payBill(ctx, q, p, b, billID, in) })
		return err
	})
	return id, err
}

func payBill(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, billID uuid.UUID, in NewPayerPayment) (uuid.UUID, error) {
	today, err := accounting.Today(ctx, q, b.SocietyID)
	if err != nil {
		return uuid.Nil, err
	}
	var v validate.Validator
	in.Reference = accounting.MoneyMoved(&v, in.Method, in.Reference, in.AmountMinor)
	accounting.NotInFuture(&v, "received_on", in.ReceivedOn, today)
	if err := v.Err(); err != nil {
		return uuid.Nil, err
	}
	r, err := q.GetPayerBill(ctx, billID)
	if err != nil {
		return uuid.Nil, err
	}
	x := r.FinancePayerBill
	if x.Status != published {
		return uuid.Nil, apperr.Conflict("INVALID_TRANSITION", "Only a bill that was approved and not cancelled can be paid.")
	}
	if in.AmountMinor > x.OpenMinor {
		return uuid.Nil, accounting.Field("amount_minor", "This is more than what is open on the bill.")
	}
	money, err := accounting.UsableMoney(ctx, q, b.ID, in.MoneyAccountID)
	if err != nil {
		return uuid.Nil, err
	}
	owed, err := owedByOthers(ctx, q, b)
	if err != nil {
		return uuid.Nil, err
	}
	number, err := accounting.Number(ctx, q, b, "payer_payment", 1)
	if err != nil {
		return uuid.Nil, err
	}
	id, err := q.CreatePayerPayment(ctx, dbgen.CreatePayerPaymentParams{
		TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, BillID: billID, Number: number, MoneyAccountID: in.MoneyAccountID, Method: in.Method,
		Reference: in.Reference, ReceivedOn: in.ReceivedOn, AmountMinor: in.AmountMinor, CreatedBy: p.UserID,
	})
	if err != nil {
		return uuid.Nil, err
	}
	n, err := q.PayPayerBill(ctx, dbgen.PayPayerBillParams{AmountMinor: in.AmountMinor, ID: billID})
	if err := moved(n, err, errMovedOn.Message); err != nil {
		return uuid.Nil, err
	}
	name := fmt.Sprintf("Payment N%d from %s for bill %s", number, x.BillTo, deref(x.Label))
	if _, err := accounting.Post(ctx, q, b, accounting.Entry{
		On: in.ReceivedOn, Source: accounting.FromPayerPayment, SourceID: id, By: p.UserID, Narration: name,
		Lines: []accounting.Line{accounting.Debit(money, in.AmountMinor), accounting.CreditTo(owed, in.AmountMinor)},
	}); err != nil {
		return uuid.Nil, err
	}
	return id, accounting.Record(ctx, q, p, b, "finance.payer_payment.record", "payer_payment", id, name,
		map[string]any{"amount_minor": in.AmountMinor, "method": in.Method, "received_on": in.ReceivedOn})
}

var errBillPaid = apperr.Conflict("BILL_PAID", "Something was paid on this bill. Undo the payment first, then cancel the bill.")

var errBillReduced = apperr.Conflict("REDUCED", "Something was already taken off this bill, so it cannot be cancelled. Take off the rest as well.")

// reduciblePayer checks that no line loses more than is left of it, and that the bill does not fall below what was paid.
func reduciblePayer(ctx context.Context, q *dbgen.Queries, x dbgen.FinancePayerBill, in NewCorrection) error {
	lines, err := q.ListPayerBillLines(ctx, x.ID)
	if err != nil {
		return err
	}
	left := map[uuid.UUID]int64{}
	for _, l := range lines {
		left[l.ID] = l.AmountMinor - l.CreditedMinor
	}
	for _, l := range in.Lines {
		if rest, ok := left[l.LineID]; !ok {
			return accounting.Field("lines", "Choose lines of this bill.")
		} else if l.AmountMinor > rest {
			return accounting.Field("lines", "This is more than what is left of a line.")
		}
	}
	if in.AmountMinor > x.OpenMinor {
		return accounting.Field("lines", "This is more than what is still open on the bill. If too much was paid, undo the payment first.")
	}
	return nil
}

// reducePayerBill takes something off a bill. Each part comes off the account in which it was counted.
func (d desk) reducePayerBill(ctx context.Context, q *dbgen.Queries, c dbgen.FinanceCorrection, today pgtype.Date) error {
	r, err := q.GetPayerBill(ctx, *c.PayerBillID)
	if err != nil {
		return err
	}
	x := r.FinancePayerBill
	n, err := q.ReducePayerBill(ctx, dbgen.ReducePayerBillParams{AmountMinor: c.AmountMinor, ID: x.ID})
	if err := moved(n, err, "Something was paid on this bill meanwhile, and less than this is still open. Turn it down."); err != nil {
		return err
	}
	lines, err := q.ListPayerCorrectionLines(ctx, c.ID)
	if err != nil {
		return err
	}
	owed, err := owedByOthers(ctx, q, d.book)
	if err != nil {
		return err
	}
	entry := make([]accounting.Line, 0, len(lines)+1)
	for _, l := range lines {
		entry = append(entry, accounting.Debit(l.AccountID, l.AmountMinor))
	}
	entry = append(entry, accounting.CreditTo(owed, c.AmountMinor))
	return d.post(ctx, q, c, latest(today, x.IssueOn), fmt.Sprintf("Bill %s for %s lowered: %s", deref(x.Label), x.BillTo, c.Reason), nil, entry)
}

func (d desk) cancelPayerBill(ctx context.Context, q *dbgen.Queries, c dbgen.FinanceCorrection, today pgtype.Date) error {
	r, err := q.GetPayerBill(ctx, *c.PayerBillID)
	if err != nil {
		return err
	}
	x := r.FinancePayerBill
	if x.PaidMinor > 0 { // Since somebody asked to cancel it.
		return errBillPaid
	}
	if x.CreditedMinor > 0 {
		return errBillReduced
	}
	if err := d.reverse(ctx, q, c, accounting.FromPayerBill, x.ID, latest(today, x.IssueOn), fmt.Sprintf("Bill %s for %s cancelled: %s", deref(x.Label), x.BillTo, c.Reason)); err != nil {
		return err
	}
	n, err := q.CancelPayerBill(ctx, x.ID)
	return moved(n, err, errNotCorrectable.Message)
}

func (d desk) undoPayerPayment(ctx context.Context, q *dbgen.Queries, c dbgen.FinanceCorrection, today pgtype.Date) error {
	r, err := q.GetPayerPayment(ctx, *c.PayerPaymentID)
	if err != nil {
		return err
	}
	x := r.FinancePayerPayment
	if err := d.reverse(ctx, q, c, accounting.FromPayerPayment, x.ID, latest(today, x.ReceivedOn), fmt.Sprintf("Payment N%d from %s undone: %s", x.Number, r.BillTo, c.Reason)); err != nil {
		return err
	}
	n, err := q.ReversePayerPayment(ctx, x.ID)
	if err := moved(n, err, errNotCorrectable.Message); err != nil {
		return err
	}
	n, err = q.PayPayerBill(ctx, dbgen.PayPayerBillParams{AmountMinor: -x.AmountMinor, ID: x.BillID})
	return moved(n, err, errNotCorrectable.Message)
}
