package finance

import (
	"context"
	"fmt"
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
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// desk moves money between what units owe and what they have paid ahead. All of a payment first counts as paid
// ahead. What it pays of a bill then moves over in an entry of its own, so that every step can be undone by its
// mirror image.
type desk struct {
	book         dbgen.FinanceBook
	dues, credit uuid.UUID
	by           uuid.UUID
}

func openDesk(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, by uuid.UUID) (d desk, err error) {
	d.book, d.by = b, by
	if d.dues, err = q.AccountFor(ctx, dbgen.AccountForParams{BookID: b.ID, Purpose: ptr(accounting.Dues)}); err != nil {
		return d, err
	}
	d.credit, err = q.AccountFor(ctx, dbgen.AccountForParams{BookID: b.ID, Purpose: ptr(accounting.Credit)})
	return d, err
}

func latest(days ...pgtype.Date) pgtype.Date {
	return slices.MaxFunc(days, func(a, b pgtype.Date) int { return a.Time.Compare(b.Time) })
}

// settle uses what a unit has paid ahead for what it owes: the oldest payment for the bills named first, if
// any, and then for the oldest bill. The entry counts from the day on which all of it was there. Money for one purpose
// goes first, and only to that part of a bill. See ADR-0076.
func (d desk) settle(ctx context.Context, q *dbgen.Queries, unitID uuid.UUID, unitCode string, on pgtype.Date, first ...uuid.UUID) error {
	bills, err := q.ListOpenInvoices(ctx, dbgen.ListOpenInvoicesParams{BookID: d.book.ID, UnitID: unitID})
	if err != nil || len(bills) == 0 {
		return err
	}
	slices.SortStableFunc(bills, func(a, b dbgen.FinanceInvoice) int { return rank(first, a.ID) - rank(first, b.ID) })
	payments, err := q.ListUsablePayments(ctx, dbgen.ListUsablePaymentsParams{BookID: d.book.ID, UnitID: unitID})
	if err != nil {
		return err
	}
	ids := make([]uuid.UUID, len(bills))
	for i, x := range bills {
		ids[i] = x.ID
	}
	room, err := purposeRoom(ctx, q, ids, payments)
	if err != nil {
		return err
	}
	slices.SortStableFunc(payments, func(a, b dbgen.FinancePayment) int { return general(a) - general(b) })
	for _, pay := range payments {
		left := pay.AmountMinor - pay.AllocatedMinor - pay.RefundedMinor
		for i := range bills {
			inv := &bills[i]
			part := min(left, inv.OpenMinor)
			if pay.PurposeAccountID != nil {
				part = min(part, room[forPurpose{inv.ID, *pay.PurposeAccountID}])
				room[forPurpose{inv.ID, *pay.PurposeAccountID}] -= part
			}
			if part <= 0 {
				continue
			}
			if err := d.move(ctx, q, pay.ID, inv.ID, unitID, part, latest(on, pay.ReceivedOn, inv.IssueOn),
				fmt.Sprintf("Payment %d used for bill %s of %s", pay.Number, *inv.Label, unitCode)); err != nil {
				return err
			}
			left -= part
			inv.OpenMinor -= part
		}
	}
	return nil
}

// forPurpose is the part of a bill that belongs to one account.
type forPurpose struct{ invoice, account uuid.UUID }

func general(p dbgen.FinancePayment) int {
	if p.PurposeAccountID == nil {
		return 1
	}
	return 0
}

// purposeRoom is how much more of each bill money for one purpose may pay. It is empty when no payment has a purpose.
func purposeRoom(ctx context.Context, q *dbgen.Queries, invoices []uuid.UUID, payments []dbgen.FinancePayment) (map[forPurpose]int64, error) {
	if !slices.ContainsFunc(payments, func(p dbgen.FinancePayment) bool { return p.PurposeAccountID != nil }) {
		return nil, nil
	}
	rows, err := q.ListPurposeShares(ctx, invoices)
	room := map[forPurpose]int64{}
	for _, r := range rows {
		room[forPurpose{r.InvoiceID, r.AccountID}] = max(0, r.ShareMinor-r.UsedMinor)
	}
	return room, err
}

func rank(first []uuid.UUID, id uuid.UUID) int {
	if i := slices.Index(first, id); i >= 0 {
		return i
	}
	return len(first)
}

// move uses part of a payment for a bill, or takes it back when the part is below zero.
func (d desk) move(ctx context.Context, q *dbgen.Queries, paymentID, invoiceID, unitID uuid.UUID, part int64, on pgtype.Date, narration string) error {
	lines := []accounting.Line{accounting.Debit(d.credit, part).For(unitID), accounting.CreditTo(d.dues, part).For(unitID)}
	if part < 0 {
		lines = []accounting.Line{accounting.Debit(d.dues, -part).For(unitID), accounting.CreditTo(d.credit, -part).For(unitID)}
	}
	entry, err := accounting.Post(ctx, q, d.book, accounting.Entry{
		On: on, Source: accounting.FromSettlement, SourceID: paymentID, Narration: narration, Lines: lines, By: d.by,
	})
	if err != nil {
		return err
	}
	return q.AddAllocation(ctx, dbgen.AddAllocationParams{
		TenantID: d.book.TenantID, SocietyID: d.book.SocietyID, BookID: d.book.ID, PaymentID: paymentID, InvoiceID: invoiceID, JournalID: entry, AmountMinor: part,
	})
}

// release takes back everything that a payment or a bill has to do with others.
func (d desk) release(ctx context.Context, q *dbgen.Queries, which dbgen.ListAllocationsParams, unitID uuid.UUID, unitCode string, on pgtype.Date) error {
	rows, err := q.ListAllocations(ctx, which)
	for _, a := range rows {
		if err := d.move(ctx, q, a.PaymentID, a.InvoiceID, unitID, -a.AmountMinor, on,
			fmt.Sprintf("Payment %d no longer used for bill %s of %s", a.PaymentNumber, a.InvoiceLabel, unitCode)); err != nil {
			return err
		}
	}
	return err
}

type PaymentListItem struct {
	ID          uuid.UUID   `json:"id"`
	Number      int32       `json:"number"`
	UnitID      uuid.UUID   `json:"unit_id"`
	UnitCode    string      `json:"unit_code"`
	Payer       string      `json:"payer"`
	Method      string      `json:"method"`
	Reference   *string     `json:"reference"`
	ReceivedOn  pgtype.Date `json:"received_on"`
	AmountMinor int64       `json:"amount_minor"`
	// LeftMinor counts for the next bills, or can be paid back.
	LeftMinor     int64  `json:"left_minor"`
	RefundedMinor int64  `json:"refunded_minor"`
	Status        string `json:"status"`
	// Purpose is the only thing that it pays for, such as maintenance. Null counts for every bill.
	Purpose *string `json:"purpose"`
}

func paymentItem(p dbgen.FinancePayment, unit string, purpose *string) PaymentListItem {
	left := p.AmountMinor - p.AllocatedMinor - p.RefundedMinor
	if p.Status != "received" {
		left = 0
	}
	return PaymentListItem{p.ID, p.Number, p.UnitID, unit, p.Payer, p.Method, p.Reference, p.ReceivedOn, p.AmountMinor, left, p.RefundedMinor, p.Status, purpose}
}

func (s *Service) getPayments(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		p := authorization.FromContext(r.Context())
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
		ctx := r.Context()
		var page httpx.PageOf[PaymentListItem]
		if err := s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
			b, err := readable(ctx, q, p, id)
			if err != nil {
				return err
			}
			rows, err := q.ListPayments(ctx, dbgen.ListPaymentsParams{
				BookID: id, UnitID: unit, Search: strings.TrimSpace(r.URL.Query().Get("search")), OnlyFor: onlyOwn(r, p, accounting.At(b)),
				BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
			})
			page = httpx.NewPage(rows, c,
				func(r dbgen.ListPaymentsRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
				func(r dbgen.ListPaymentsRow) PaymentListItem {
					return paymentItem(dbgen.FinancePayment{
						ID: r.ID, Number: r.Number, UnitID: r.UnitID, Payer: r.Payer, Method: r.Method, Reference: r.Reference, ReceivedOn: r.ReceivedOn,
						AmountMinor: r.AmountMinor, AllocatedMinor: r.AllocatedMinor, RefundedMinor: r.RefundedMinor, Status: r.Status,
					}, r.UnitCode, r.Purpose)
				})
			return err
		}); err != nil {
			return err
		}
		return httpx.Page(w, r, page)
	}
}

type NewPayment struct {
	UnitID         uuid.UUID   `json:"unit_id"`
	Payer          string      `json:"payer"`
	MoneyAccountID uuid.UUID   `json:"money_account_id"`
	Method         string      `json:"method"`
	Reference      *string     `json:"reference"`
	ReceivedOn     pgtype.Date `json:"received_on"`
	AmountMinor    int64       `json:"amount_minor"`
	Note           *string     `json:"note"`
	// InvoiceID is a bill that the payer named. It is paid before older ones.
	InvoiceID *uuid.UUID `json:"invoice_id"`
	// PurposeAccountID keeps it for one thing, such as a year of maintenance. It is the account that those lines of the
	// bills go to.
	PurposeAccountID *uuid.UUID `json:"purpose_account_id"`
}

// RecordPayment enters money that came in, and uses it for what the unit owes.
func (s *Service) RecordPayment(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in NewPayment, key string) (id uuid.UUID, err error) {
	err = accounting.ChangeBook(ctx, s.db, p, bookID, authorization.PaymentRecord, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		id, err = accounting.Once(ctx, q, p, "finance.payment.record", key, in, func() (uuid.UUID, error) { return record(ctx, q, p, b, in) })
		return err
	})
	return id, err
}

func record(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, in NewPayment) (uuid.UUID, error) {
	today, err := accounting.Today(ctx, q, b.SocietyID)
	if err != nil {
		return uuid.Nil, err
	}
	in.Payer, in.Note = strings.TrimSpace(in.Payer), validate.Clean(in.Note)
	var v validate.Validator
	v.Text("payer", in.Payer, 120)
	v.Optional("note", in.Note, 500)
	in.Reference = accounting.MoneyMoved(&v, in.Method, in.Reference, in.AmountMinor)
	accounting.NotInFuture(&v, "received_on", in.ReceivedOn, today)
	v.Check(in.InvoiceID == nil || in.PurposeAccountID == nil, "purpose_account_id", "Choose a bill or a purpose, not both.")
	if err := v.Err(); err != nil {
		return uuid.Nil, err
	}
	if in.PurposeAccountID != nil {
		if err := postable(ctx, q, b.ID, *in.PurposeAccountID, "purpose_account_id", accounting.Income, accounting.Equity, accounting.Liability); err != nil {
			return uuid.Nil, err
		}
	}
	unit, err := q.GetUnit(ctx, in.UnitID)
	if database.IsNoRows(err) || err == nil && unit.SocietyID != b.SocietyID {
		return uuid.Nil, accounting.Field("unit_id", "Choose a unit of this society.")
	}
	if err != nil {
		return uuid.Nil, err
	}
	money, err := accounting.UsableMoney(ctx, q, b.ID, in.MoneyAccountID)
	if err != nil {
		return uuid.Nil, err
	}
	var first []uuid.UUID
	if in.InvoiceID != nil {
		inv, err := q.GetInvoice(ctx, *in.InvoiceID)
		if err != nil && !database.IsNoRows(err) {
			return uuid.Nil, err
		}
		if f := inv.FinanceInvoice; err != nil || f.BookID != b.ID || f.UnitID != in.UnitID || f.Status != published || f.OpenMinor == 0 {
			return uuid.Nil, accounting.Field("invoice_id", "Choose an open bill of this unit.")
		}
		first = []uuid.UUID{*in.InvoiceID}
	}
	number, err := accounting.Number(ctx, q, b, "payment", 1)
	if err != nil {
		return uuid.Nil, err
	}
	pay, err := q.CreatePayment(ctx, dbgen.CreatePaymentParams{
		TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, Number: number, UnitID: in.UnitID, Payer: in.Payer, MoneyAccountID: in.MoneyAccountID,
		Method: in.Method, Reference: in.Reference, ReceivedOn: in.ReceivedOn, AmountMinor: in.AmountMinor, Note: in.Note, CreatedBy: p.UserID,
		PurposeAccountID: in.PurposeAccountID,
	})
	if database.Violated(err) == "payments_one_per_reference" {
		return uuid.Nil, accounting.Field("reference", "A payment with this reference is already recorded for this unit.")
	}
	if err != nil {
		return uuid.Nil, err
	}
	d, err := openDesk(ctx, q, b, p.UserID)
	if err != nil {
		return uuid.Nil, err
	}
	if _, err := accounting.Post(ctx, q, b, accounting.Entry{
		On: in.ReceivedOn, Source: accounting.FromPayment, SourceID: pay.ID, By: p.UserID,
		Narration: fmt.Sprintf("Payment %d from %s", number, unit.Code),
		Lines:     []accounting.Line{accounting.Debit(money, in.AmountMinor), accounting.CreditTo(d.credit, in.AmountMinor).For(in.UnitID)},
	}); err != nil {
		return uuid.Nil, err
	}
	if err := d.settle(ctx, q, in.UnitID, unit.Code, in.ReceivedOn, first...); err != nil {
		return uuid.Nil, err
	}
	if err := tellOwners(ctx, q, b, in.UnitID, notification.Announcement{
		Title: "Your payment for " + unit.Code + " has arrived", Path: "/payments/" + pay.ID.String(), SubjectType: "payment", SubjectID: pay.ID,
	}); err != nil {
		return uuid.Nil, err
	}
	if err := proposeWithoutLateFee(ctx, q, p, b, pay); err != nil {
		return uuid.Nil, err
	}
	return pay.ID, accounting.Record(ctx, q, p, b, "finance.payment.record", "payment", pay.ID, fmt.Sprintf("Payment %d from %s", number, unit.Code),
		map[string]any{"amount_minor": in.AmountMinor, "method": in.Method, "received_on": in.ReceivedOn})
}

// FreePayment lets money that was kept for one purpose count for every bill from now on. What it paid stays as it is.
func (s *Service) FreePayment(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := q.GetPayment(ctx, id)
		if err := accounting.Found(err, "payment"); err != nil {
			return err
		}
		b, err := accounting.Lock(ctx, q, p, r.FinancePayment.BookID, authorization.PaymentRecord, "payment")
		if err != nil {
			return err
		}
		n, err := q.FreePurpose(ctx, id)
		if err := moved(n, err, "This payment is not kept for one purpose."); err != nil {
			return err
		}
		today, err := accounting.Today(ctx, q, b.SocietyID)
		if err != nil {
			return err
		}
		d, err := openDesk(ctx, q, b, p.UserID)
		if err != nil {
			return err
		}
		pay := r.FinancePayment
		if err := d.settle(ctx, q, pay.UnitID, r.UnitCode, today); err != nil {
			return err
		}
		if err := tellOwners(ctx, q, b, pay.UnitID, notification.Announcement{
			Title: "Money paid ahead for " + r.UnitCode + " now counts for all bills", Path: "/payments/" + id.String(), SubjectType: "payment", SubjectID: id,
		}); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.payment.free", "payment", id, fmt.Sprintf("Payment %d from %s", pay.Number, r.UnitCode), map[string]any{"purpose": deref(r.Purpose)})
	})
}

// Payment is also its receipt.
type Payment struct {
	PaymentListItem
	BookID      uuid.UUID         `json:"book_id"`
	Currency    string            `json:"currency"`
	Issuer      accounting.Issuer `json:"issuer"`
	Logo        string            `json:"logo"`
	Allocations []Allocated       `json:"allocations"`
	// The rest is for the office.
	MoneyAccount *string    `json:"money_account"`
	Note         *string    `json:"note"`
	RecordedBy   *string    `json:"recorded_by"`
	EntryID      *uuid.UUID `json:"entry_id"`
	CorrectionID *uuid.UUID `json:"correction_id"`
}

// Allocated is what one payment pays of one bill.
type Allocated struct {
	PaymentID     uuid.UUID   `json:"payment_id"`
	PaymentNumber int32       `json:"payment_number"`
	ReceivedOn    pgtype.Date `json:"received_on"`
	Method        string      `json:"method"`
	InvoiceID     uuid.UUID   `json:"invoice_id"`
	InvoiceNumber int32       `json:"invoice_number"`
	InvoiceLabel  string      `json:"invoice_label"`
	InvoiceTitle  string      `json:"invoice_title"`
	AmountMinor   int64       `json:"amount_minor"`
}

func allocated(ctx context.Context, q *dbgen.Queries, which dbgen.ListAllocationsParams) ([]Allocated, error) {
	rows, err := q.ListAllocations(ctx, which)
	return httpx.Convert(rows, func(a dbgen.ListAllocationsRow) Allocated {
		return Allocated{a.PaymentID, a.PaymentNumber, a.ReceivedOn, a.Method, a.InvoiceID, a.InvoiceNumber, a.InvoiceLabel, a.RunTitle, a.AmountMinor}
	}), err
}

func (s *Service) Payment(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Payment, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := q.GetPayment(ctx, id)
		if err := accounting.Found(err, "payment"); err != nil {
			return err
		}
		b, err := mayRead(ctx, q, p, r.FinancePayment.BookID, r.Readers, "payment")
		if err != nil {
			return err
		}
		out = Payment{PaymentListItem: paymentItem(r.FinancePayment, r.UnitCode, r.Purpose), BookID: b.ID, Currency: b.Currency}
		out.Logo = logoOf(b)
		if out.Issuer, err = accounting.IssuerOf(ctx, q, b); err != nil {
			return err
		}
		if out.Allocations, err = allocated(ctx, q, dbgen.ListAllocationsParams{PaymentID: &id}); err != nil {
			return err
		}
		if p.Holds(authorization.InvoiceView, accounting.At(b)) {
			out.MoneyAccount, out.Note, out.RecordedBy = &r.MoneyAccountName, r.FinancePayment.Note, &r.CreatedByName
			if out.EntryID, out.CorrectionID, err = office(ctx, q, accounting.FromPayment, id); err != nil {
				return err
			}
		}
		return notification.Seen(ctx, q, p.UserID, "payment", id)
	})
	return out, err
}

// office finds what only the office needs: the entry in the books, and a correction that waits for a decision.
func office(ctx context.Context, q *dbgen.Queries, source string, id uuid.UUID) (entry, correction *uuid.UUID, err error) {
	found, err := q.JournalOfSource(ctx, dbgen.JournalOfSourceParams{SourceType: source, SourceID: &id})
	if err == nil {
		entry = &found
	} else if !database.IsNoRows(err) {
		return nil, nil, err
	}
	pending, err := q.OpenCorrectionOf(ctx, &id)
	if database.IsNoRows(err) {
		return entry, nil, nil
	}
	return entry, &pending, err
}
