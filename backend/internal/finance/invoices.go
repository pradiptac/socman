package finance

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// Dues are what units owe the society now.
type Dues struct {
	// BookID is null as long as the society keeps no books here.
	BookID         *uuid.UUID    `json:"book_id"`
	Currency       string        `json:"currency"`
	PaymentDetails *string       `json:"payment_details"`
	DueMinor       int64         `json:"due_minor"`
	OverdueMinor   int64         `json:"overdue_minor"`
	CreditMinor    int64         `json:"credit_minor"`
	Units          []UnitBalance `json:"units"`
}

type UnitBalance struct {
	UnitID       uuid.UUID `json:"unit_id"`
	UnitCode     string    `json:"unit_code"`
	DueMinor     int64     `json:"due_minor"`
	OverdueMinor int64     `json:"overdue_minor"`
	// CreditMinor is paid ahead.
	CreditMinor int64 `json:"credit_minor"`
	// OldestDueOn is when the oldest unpaid bill was or is due.
	OldestDueOn pgtype.Date `json:"oldest_due_on"`
}

func (s *Service) getDues(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		ctx, p := r.Context(), authorization.FromContext(r.Context())
		id, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		unit, err := optionalID(r, "unit_id")
		if err != nil {
			return err
		}
		out := Dues{Units: []UnitBalance{}}
		if err := s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
			society, err := tenancy.LoadSociety(ctx, q, p, id)
			if err != nil {
				return err
			}
			out.Currency = society.Currency
			books, err := q.ListBooks(ctx, dbgen.ListBooksParams{SocietyID: id})
			if err != nil || len(books) == 0 {
				return err
			}
			b := books[0].FinanceBook
			today, err := accounting.Today(ctx, q, id)
			if err != nil {
				return err
			}
			out.BookID, out.Currency, out.PaymentDetails = &b.ID, b.Currency, b.PaymentDetails
			rows, err := q.ListUnitBalances(ctx, dbgen.ListUnitBalancesParams{
				Today: today, BookID: b.ID, SocietyID: id, UnitID: unit, OnlyFor: onlyOwn(r, p, accounting.At(b)),
			})
			for _, u := range rows {
				out.Units = append(out.Units, UnitBalance{u.ID, u.Code, u.DueMinor, u.OverdueMinor, u.CreditMinor, u.OldestDueOn})
				out.DueMinor += u.DueMinor
				out.OverdueMinor += u.OverdueMinor
				out.CreditMinor += u.CreditMinor
			}
			return err
		}); err != nil {
			return err
		}
		return httpx.OK(w, r, http.StatusOK, out)
	}
}

type InvoiceListItem struct {
	ID       uuid.UUID `json:"id"`
	Number   *int32    `json:"number"`
	UnitID   uuid.UUID `json:"unit_id"`
	UnitCode string    `json:"unit_code"`
	// Title is the month, or what an extra bill is for.
	Title      string      `json:"title"`
	BillTo     *string     `json:"bill_to"`
	IssueOn    pgtype.Date `json:"issue_on"`
	DueOn      pgtype.Date `json:"due_on"`
	TotalMinor int64       `json:"total_minor"`
	PaidMinor  int64       `json:"paid_minor"`
	Status     string      `json:"status"`
	Overdue    bool        `json:"overdue"`
}

func invoiceItem(i dbgen.FinanceInvoice, unit, title string, today pgtype.Date) InvoiceListItem {
	overdue := i.Status == published && i.PaidMinor < i.TotalMinor && i.DueOn.Time.Before(today.Time)
	return InvoiceListItem{i.ID, i.Number, i.UnitID, unit, title, i.BillTo, i.IssueOn, i.DueOn, i.TotalMinor, i.PaidMinor, i.Status, overdue}
}

func (s *Service) getInvoices(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		ctx, p := r.Context(), authorization.FromContext(r.Context())
		id, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		c, err := httpx.ParseCursor(r)
		if err != nil {
			return err
		}
		unit, err := optionalID(r, "unit_id")
		if err != nil {
			return err
		}
		state := r.URL.Query().Get("state")
		if !slices.Contains([]string{"", "open", "overdue", "paid", "cancelled"}, state) {
			return apperr.BadRequest("state must be open, overdue, paid or cancelled.")
		}
		var page httpx.PageOf[InvoiceListItem]
		if err := s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
			b, err := readable(ctx, q, p, id)
			if err != nil {
				return err
			}
			today, err := accounting.Today(ctx, q, b.SocietyID)
			if err != nil {
				return err
			}
			rows, err := q.ListInvoices(ctx, dbgen.ListInvoicesParams{
				BookID: id, UnitID: unit, State: state, Today: today, Search: strings.TrimSpace(r.URL.Query().Get("search")),
				OnlyFor: onlyOwn(r, p, accounting.At(b)), BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
			})
			page = httpx.NewPage(rows, c,
				func(r dbgen.ListInvoicesRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
				func(r dbgen.ListInvoicesRow) InvoiceListItem {
					return invoiceItem(dbgen.FinanceInvoice{
						ID: r.ID, Number: r.Number, UnitID: r.UnitID, BillTo: r.BillTo, IssueOn: r.IssueOn, DueOn: r.DueOn,
						TotalMinor: r.TotalMinor, PaidMinor: r.PaidMinor, Status: r.Status,
					}, r.UnitCode, r.RunTitle, today)
				})
			return err
		}); err != nil {
			return err
		}
		return httpx.Page(w, r, page)
	}
}

type Invoice struct {
	InvoiceListItem
	BookID         uuid.UUID         `json:"book_id"`
	Currency       string            `json:"currency"`
	Issuer         accounting.Issuer `json:"issuer"`
	PaymentDetails *string           `json:"payment_details"`
	Lines          []InvoiceLine     `json:"lines"`
	Payments       []Allocated       `json:"payments"`
	// The rest is for the office.
	RunID        *uuid.UUID `json:"run_id"`
	EntryID      *uuid.UUID `json:"entry_id"`
	CorrectionID *uuid.UUID `json:"correction_id"`
}

type InvoiceLine struct {
	Kind        string `json:"kind"`
	Description string `json:"description"`
	AmountMinor int64  `json:"amount_minor"`
}

func (s *Service) Invoice(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Invoice, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := q.GetInvoice(ctx, id)
		if err := accounting.Found(err, "bill"); err != nil {
			return err
		}
		b, err := mayRead(ctx, q, p, r.FinanceInvoice.BookID, r.Readers, "bill")
		if err != nil {
			return err
		}
		today, err := accounting.Today(ctx, q, b.SocietyID)
		if err != nil {
			return err
		}
		out = Invoice{InvoiceListItem: invoiceItem(r.FinanceInvoice, r.UnitCode, r.RunTitle, today), BookID: b.ID, Currency: b.Currency, PaymentDetails: b.PaymentDetails}
		if out.Issuer, err = accounting.IssuerOf(ctx, q, b); err != nil {
			return err
		}
		lines, err := q.ListInvoiceLines(ctx, id)
		if err != nil {
			return err
		}
		out.Lines = httpx.Convert(lines, func(l dbgen.FinanceInvoiceLine) InvoiceLine { return InvoiceLine{l.Kind, l.Description, l.AmountMinor} })
		if out.Payments, err = allocated(ctx, q, dbgen.ListAllocationsParams{InvoiceID: &id}); err != nil {
			return err
		}
		if p.Holds(authorization.InvoiceView, accounting.At(b)) {
			out.RunID = &r.FinanceInvoice.RunID
			if out.EntryID, out.CorrectionID, err = office(ctx, q, accounting.FromInvoice, id); err != nil {
				return err
			}
		}
		return notification.Seen(ctx, q, p.UserID, "invoice", id)
	})
	return out, err
}
