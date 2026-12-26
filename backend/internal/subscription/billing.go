package subscription

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// charge sends an invoice for what the units of today cost beyond what other invoices for the period already
// ask for. With nothing to ask for there is no invoice.
func (a *account) charge(ctx context.Context, q *dbgen.Queries, kind string, s span, replaces *dbgen.PlatformSubscriptionInvoice) error {
	priceID, term, periodStarts := a.PriceID, a.Term, a.PeriodStartsOn
	if replaces != nil {
		priceID, term, periodStarts = &replaces.PriceID, &replaces.Term, replaces.PeriodStartsOn
	}
	agreed, err := q.GetPrice(ctx, *priceID)
	if err != nil {
		return err
	}
	plan, _, err := findPlan(ctx, q, agreed.PlanID)
	if err != nil {
		return err
	}
	// The first count of the day is the one that counts, so every invoice of a day agrees with it.
	if err := q.CountUsage(ctx, dbgen.CountUsageParams{TenantID: a.TenantID, Day: date(a.today)}); err != nil {
		return err
	}
	societies, err := q.ListBillable(ctx, dbgen.ListBillableParams{CustomerID: a.TenantID, Day: date(a.today), PeriodStartsOn: periodStarts})
	if err != nil {
		return err
	}
	each := price{agreed.UnitMinor, agreed.MinimumMinor}
	societies = slices.DeleteFunc(societies, func(r dbgen.ListBillableRow) bool { return each.monthly(r.Units) <= r.BilledMinor })
	if len(societies) == 0 {
		return nil
	}

	payer, payerName := a.payer(), a.of.TenantName
	if a.of.ResellerName != nil {
		payerName = *a.of.ResellerName
	}
	number, err := q.TakeInvoiceNumber(ctx)
	if err != nil {
		return err
	}
	in := dbgen.AddSubscriptionInvoiceParams{
		TenantID: payer, CustomerID: a.TenantID, Number: number, Kind: kind, Currency: agreed.Currency, PayerName: payerName, CustomerName: a.of.TenantName,
		PlanName: plan, SellerName: *a.settings.SellerName, SellerAddress: *a.settings.SellerAddress, HowToPay: *a.settings.HowToPay,
		PriceID: agreed.ID, Term: *term, PeriodStartsOn: periodStarts, CoversFrom: date(s.from), CoversUntil: date(s.until),
		Months: int16(s.months), Days: int16(s.days), //nolint:gosec // Within a year.
		IssuedOn: date(a.today), DueOn: date(a.today.AddDate(0, 0, int(a.settings.PayWithinDays))),
	}
	if replaces != nil {
		in.ReplacesID = &replaces.ID
	}
	id, err := q.AddSubscriptionInvoice(ctx, in)
	if err != nil {
		return err
	}
	for _, r := range societies {
		month := each.monthly(r.Units) - r.BilledMinor
		if err := q.AddSubscriptionInvoiceLine(ctx, dbgen.AddSubscriptionInvoiceLineParams{
			InvoiceID: id, TenantID: payer, CustomerID: a.TenantID, SocietyID: r.SocietyID, SocietyName: r.SocietyName, CountedOn: date(a.today), Units: r.Units,
			UnitMinor: each.unit, MinimumMinor: each.minimum, BilledMinor: r.BilledMinor, MonthlyMinor: month,
			Months: int16(s.months), Days: int16(s.days), OfDays: int16(s.ofDays), AmountMinor: s.amount(month), //nolint:gosec // Within a year.
		}); err != nil {
			return err
		}
	}
	if err := audit.Record(ctx, q, audit.Event{
		TenantID: &payer, ActorID: a.by, Action: "subscription.invoice", ResourceType: "tenant", ResourceID: &a.TenantID, Outcome: audit.Success,
		Metadata: map[string]any{"number": number, "invoice_id": id},
	}); err != nil {
		return err
	}
	if _, err := settle(ctx, q, payer, agreed.Currency); err != nil {
		return err
	}
	return a.tellPayer(ctx, q, letterInvoice, number, &id)
}

// settle uses money that is left over for open invoices, the oldest first. It answers whose invoices these
// were. The caller holds the lock on the payer.
func settle(ctx context.Context, q *dbgen.Queries, payer uuid.UUID, currency string) (customers []uuid.UUID, err error) {
	credits, err := q.ListCredits(ctx, dbgen.ListCreditsParams{PayerID: payer, Currency: currency})
	if err != nil || len(credits) == 0 {
		return nil, err
	}
	bills, err := q.ListUnpaidByPayer(ctx, dbgen.ListUnpaidByPayerParams{PayerID: payer, Currency: currency})
	if err != nil {
		return nil, err
	}
	for _, b := range bills {
		for i := range credits {
			use := min(b.OpenMinor, credits[i].LeftMinor)
			if use <= 0 {
				continue
			}
			if err := q.AddSubscriptionAllocation(ctx, dbgen.AddSubscriptionAllocationParams{
				TenantID: payer, CustomerID: b.CustomerID, PaymentID: credits[i].ID, InvoiceID: b.ID, AmountMinor: use,
			}); err != nil {
				return nil, err
			}
			b.OpenMinor -= use
			credits[i].LeftMinor -= use
			if !slices.Contains(customers, b.CustomerID) {
				customers = append(customers, b.CustomerID)
			}
		}
	}
	return customers, nil
}

// catchUpAll works out the state of each customer whose invoices have changed.
func catchUpAll(ctx context.Context, q *dbgen.Queries, customers []uuid.UUID, by uuid.UUID) error {
	slices.SortFunc(customers, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	for _, id := range slices.Compact(customers) {
		a, err := open(ctx, q, id, &by)
		if err != nil {
			return err
		}
		if err := a.catchUp(ctx, q); err != nil {
			return err
		}
	}
	return nil
}

// Invoice is one of our invoices in a list.
type Invoice struct {
	ID           uuid.UUID   `json:"id"`
	Number       string      `json:"number"`
	PayerName    string      `json:"payer_name"`
	CustomerID   uuid.UUID   `json:"customer_id"`
	CustomerName string      `json:"customer_name"`
	Kind         string      `json:"kind"`
	PlanName     string      `json:"plan_name"`
	Term         string      `json:"term"`
	Currency     string      `json:"currency"`
	CoversFrom   pgtype.Date `json:"covers_from"`
	CoversUntil  pgtype.Date `json:"covers_until"`
	IssuedOn     pgtype.Date `json:"issued_on"`
	DueOn        pgtype.Date `json:"due_on"`
	TotalMinor   int64       `json:"total_minor"`
	PaidMinor    int64       `json:"paid_minor"`
	OpenMinor    int64       `json:"open_minor"`
	Cancelled    bool        `json:"cancelled"`
}

func toInvoice(b dbgen.PlatformSubscriptionBill) Invoice {
	return Invoice{
		b.ID, b.Number, b.PayerName, b.CustomerID, b.CustomerName, b.Kind, b.PlanName, b.Term, b.Currency, b.CoversFrom, b.CoversUntil,
		b.IssuedOn, b.DueOn, b.TotalMinor, b.PaidMinor, b.OpenMinor, b.CancelledAt != nil,
	}
}

// InvoiceLine is what one society costs.
type InvoiceLine struct {
	SocietyName  string      `json:"society_name"`
	CountedOn    pgtype.Date `json:"counted_on"`
	Units        int32       `json:"units"`
	UnitMinor    int64       `json:"unit_minor"`
	MinimumMinor int64       `json:"minimum_minor"`
	// BilledMinor is what other invoices already ask for each month.
	BilledMinor  int64 `json:"billed_minor"`
	MonthlyMinor int64 `json:"monthly_minor"`
	Months       int16 `json:"months"`
	Days         int16 `json:"days"`
	OfDays       int16 `json:"of_days"`
	AmountMinor  int64 `json:"amount_minor"`
}

type InvoicePayment struct {
	ReceivedOn  pgtype.Date `json:"received_on"`
	Reference   string      `json:"reference"`
	AmountMinor int64       `json:"amount_minor"`
}

type InvoiceDetail struct {
	Invoice
	SellerName    string           `json:"seller_name"`
	SellerAddress string           `json:"seller_address"`
	HowToPay      string           `json:"how_to_pay"`
	CancelReason  *string          `json:"cancel_reason"`
	Replaced      bool             `json:"replaced"`
	Lines         []InvoiceLine    `json:"lines"`
	Payments      []InvoicePayment `json:"payments"`
}

func invoiceDetail(ctx context.Context, q *dbgen.Queries, b dbgen.PlatformSubscriptionBill) (InvoiceDetail, error) {
	out := InvoiceDetail{Invoice: toInvoice(b), SellerName: b.SellerName, SellerAddress: b.SellerAddress, HowToPay: b.HowToPay, CancelReason: b.CancelReason, Replaced: b.Replaced}
	lines, err := q.ListSubscriptionInvoiceLines(ctx, b.ID)
	if err != nil {
		return out, err
	}
	out.Lines = httpx.Convert(lines, func(l dbgen.PlatformSubscriptionInvoiceLine) InvoiceLine {
		return InvoiceLine{l.SocietyName, l.CountedOn, l.Units, l.UnitMinor, l.MinimumMinor, l.BilledMinor, l.MonthlyMinor, l.Months, l.Days, l.OfDays, l.AmountMinor}
	})
	payments, err := q.ListSubscriptionInvoicePayments(ctx, b.ID)
	out.Payments = httpx.Convert(payments, func(r dbgen.ListSubscriptionInvoicePaymentsRow) InvoicePayment {
		return InvoicePayment{r.ReceivedOn, r.Reference, r.AmountMinor}
	})
	return out, err
}

func listInvoices(ctx context.Context, q *dbgen.Queries, payer, customer *uuid.UUID, onlyOpen bool, c httpx.Cursor) (httpx.PageOf[Invoice], error) {
	rows, err := q.ListSubscriptionInvoices(ctx, dbgen.ListSubscriptionInvoicesParams{
		PayerID: payer, CustomerID: customer, OnlyOpen: onlyOpen, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
	})
	return httpx.NewPage(rows, c, func(b dbgen.PlatformSubscriptionBill) (time.Time, uuid.UUID) { return b.CreatedAt, b.ID }, toInvoice), err
}

// AllInvoices lists invoices to every customer, or for one.
func (s *Service) AllInvoices(ctx context.Context, p *authorization.Principal, customer *uuid.UUID, onlyOpen bool, c httpx.Cursor) (page httpx.PageOf[Invoice], err error) {
	if err := p.Require(authorization.BillingView, authorization.Resource{}); err != nil {
		return page, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) (err error) {
		page, err = listInvoices(ctx, q, nil, customer, onlyOpen, c)
		return err
	})
	return page, err
}

// OurInvoices lists what an account was asked to pay.
func (s *Service) OurInvoices(ctx context.Context, p *authorization.Principal, tenantID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[Invoice], err error) {
	if err := mayIn(p, tenantID, authorization.SubscriptionView); err != nil {
		return page, err
	}
	err = s.db.TenantTx(ctx, tenantID, func(q *dbgen.Queries) (err error) {
		page, err = listInvoices(ctx, q, &tenantID, nil, false, c)
		return err
	})
	return page, err
}

func (s *Service) AnyInvoice(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out InvoiceDetail, err error) {
	if err := p.Require(authorization.BillingView, authorization.Resource{}); err != nil {
		return out, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		b, err := q.GetSubscriptionInvoice(ctx, id)
		if err != nil {
			return missing(err, "invoice")
		}
		out, err = invoiceDetail(ctx, q, b)
		return err
	})
	return out, err
}

func (s *Service) OurInvoice(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out InvoiceDetail, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		b, err := q.GetSubscriptionInvoice(ctx, id)
		if err != nil {
			return missing(err, "invoice")
		}
		if err := p.Require(authorization.SubscriptionView, authorization.Resource{ID: id, TenantID: b.TenantID, SocietyID: p.SocietyID}); err != nil {
			return err
		}
		out, err = invoiceDetail(ctx, q, b)
		return err
	})
	return out, err
}

type InvoiceCancel struct {
	Reason string `json:"reason"`
	// Replace sends a new one for the same time with the units of today. Otherwise the customer is let off.
	Replace bool `json:"replace"`
}

func (s *Service) CancelInvoice(ctx context.Context, p *authorization.Principal, id uuid.UUID, in InvoiceCancel) error {
	if err := p.Require(authorization.BillingManage, authorization.Resource{}); err != nil {
		return err
	}
	var v validate.Validator
	v.Text("reason", in.Reason, 500)
	if err := v.Err(); err != nil {
		return err
	}
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		found, err := q.GetSubscriptionInvoice(ctx, id)
		if err != nil {
			return missing(err, "invoice")
		}
		if err := q.LockPayer(ctx, found.TenantID); err != nil {
			return err
		}
		inv, err := q.LockSubscriptionInvoice(ctx, id)
		if err != nil {
			return err
		}
		if inv.CancelledAt != nil {
			return apperr.Conflict("INVALID_TRANSITION", "This invoice is already cancelled.")
		}
		if err := q.CancelSubscriptionInvoice(ctx, dbgen.CancelSubscriptionInvoiceParams{CancelledBy: p.UserID, Reason: strings.TrimSpace(in.Reason), Replaced: in.Replace, ID: id}); err != nil {
			return err
		}
		a, err := open(ctx, q, inv.CustomerID, &p.UserID)
		if err != nil {
			return err
		}
		if in.Replace {
			lines, err := q.ListSubscriptionInvoiceLines(ctx, id)
			if err != nil {
				return err
			}
			if err := a.charge(ctx, q, inv.Kind, span{
				from: inv.CoversFrom.Time, until: inv.CoversUntil.Time, months: int(inv.Months), days: int(inv.Days), ofDays: int(lines[0].OfDays),
			}, &inv); err != nil {
				return err
			}
		}
		if err := recordPlatform(ctx, q, p, "platform.invoice.cancel", inv.CustomerID, map[string]any{
			"number": inv.Number, "reason": strings.TrimSpace(in.Reason), "replaced": in.Replace,
		}); err != nil {
			return err
		}
		// What was paid for it now pays for others.
		customers, err := settle(ctx, q, inv.TenantID, inv.Currency)
		if err != nil {
			return err
		}
		return catchUpAll(ctx, q, append(customers, inv.CustomerID), p.UserID)
	})
}

// Payment is a transfer that arrived.
type Payment struct {
	ID            uuid.UUID   `json:"id"`
	AmountMinor   int64       `json:"amount_minor"`
	Currency      string      `json:"currency"`
	ReceivedOn    pgtype.Date `json:"received_on"`
	Reference     string      `json:"reference"`
	LeftMinor     int64       `json:"left_minor"`
	CreatedByName string      `json:"created_by_name"`
	CreatedAt     time.Time   `json:"created_at"`
	CancelReason  *string     `json:"cancel_reason"`
}

func (s *Service) Payments(ctx context.Context, p *authorization.Principal, tenantID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[Payment], err error) {
	if err := p.Require(authorization.BillingView, authorization.Resource{}); err != nil {
		return page, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		rows, err := q.ListSubscriptionPayments(ctx, dbgen.ListSubscriptionPaymentsParams{PayerID: tenantID, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListSubscriptionPaymentsRow) (time.Time, uuid.UUID) {
				return r.PlatformSubscriptionCredit.CreatedAt, r.PlatformSubscriptionCredit.ID
			},
			func(r dbgen.ListSubscriptionPaymentsRow) Payment {
				x := r.PlatformSubscriptionCredit
				return Payment{x.ID, x.AmountMinor, x.Currency, x.ReceivedOn, x.Reference, x.LeftMinor, r.CreatedByName, x.CreatedAt, x.CancelReason}
			})
		return err
	})
	return page, err
}

type NewPayment struct {
	AmountMinor int64       `json:"amount_minor"`
	ReceivedOn  pgtype.Date `json:"received_on"`
	Reference   string      `json:"reference"`
}

// RecordPayment enters a transfer. It pays the oldest invoices first; what is left waits for the next one.
func (s *Service) RecordPayment(ctx context.Context, p *authorization.Principal, tenantID uuid.UUID, in NewPayment, key string) (id uuid.UUID, err error) {
	if err := p.Require(authorization.BillingManage, authorization.Resource{}); err != nil {
		return id, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) (err error) {
		t, err := q.GetTenant(ctx, tenantID)
		if err != nil {
			return missing(err, "customer account")
		}
		today, err := todayIn(t.Timezone)
		if err != nil {
			return err
		}
		var v validate.Validator
		v.Check(in.AmountMinor > 0, "amount_minor", "Enter more than zero.")
		v.Check(in.AmountMinor <= 1e13, "amount_minor", "This is too much.")
		v.Date("received_on", in.ReceivedOn)
		v.Check(!in.ReceivedOn.Time.After(today), "received_on", "Choose a day that is not in the future.")
		v.Text("reference", in.Reference, 80)
		if err := v.Err(); err != nil {
			return err
		}
		id, err = idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: "platform.payment.record", TenantID: &tenantID, ActorID: p.UserID, Input: in},
			func() (uuid.UUID, error) {
				if err := q.LockPayer(ctx, tenantID); err != nil {
					return uuid.Nil, err
				}
				id, err := q.AddSubscriptionPayment(ctx, dbgen.AddSubscriptionPaymentParams{
					TenantID: tenantID, Currency: t.DefaultCurrency, AmountMinor: in.AmountMinor, ReceivedOn: in.ReceivedOn, Reference: strings.TrimSpace(in.Reference), CreatedBy: p.UserID,
				})
				if database.IsUniqueViolation(err) {
					return id, apperr.Conflict("ALREADY_ENTERED", "A transfer with this amount, day and reference is already entered.")
				}
				if err != nil {
					return id, err
				}
				if err := recordPlatform(ctx, q, p, "platform.payment.record", tenantID, map[string]any{"payment_id": id, "amount_minor": in.AmountMinor}); err != nil {
					return id, err
				}
				customers, err := settle(ctx, q, tenantID, t.DefaultCurrency)
				if err != nil {
					return id, err
				}
				return id, catchUpAll(ctx, q, customers, p.UserID)
			})
		return err
	})
	return id, err
}

type Reason struct {
	Reason string `json:"reason"`
}

// CancelPayment takes back an entry that was wrong. What it paid is open again.
func (s *Service) CancelPayment(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Reason) error {
	if err := p.Require(authorization.BillingManage, authorization.Resource{}); err != nil {
		return err
	}
	var v validate.Validator
	v.Text("reason", in.Reason, 500)
	if err := v.Err(); err != nil {
		return err
	}
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		pay, err := q.LockSubscriptionPayment(ctx, id)
		if err != nil {
			return missing(err, "payment")
		}
		if pay.CancelledAt != nil {
			return apperr.Conflict("INVALID_TRANSITION", "This payment is already cancelled.")
		}
		if err := q.LockPayer(ctx, pay.TenantID); err != nil {
			return err
		}
		paid, err := q.ListCustomersPaidBy(ctx, id)
		if err != nil {
			return err
		}
		if err := q.CancelSubscriptionPayment(ctx, dbgen.CancelSubscriptionPaymentParams{CancelledBy: p.UserID, Reason: strings.TrimSpace(in.Reason), ID: id}); err != nil {
			return err
		}
		if err := recordPlatform(ctx, q, p, "platform.payment.cancel", pay.TenantID, map[string]any{"payment_id": id, "reason": strings.TrimSpace(in.Reason)}); err != nil {
			return err
		}
		more, err := settle(ctx, q, pay.TenantID, pay.Currency)
		if err != nil {
			return err
		}
		return catchUpAll(ctx, q, append(paid, more...), p.UserID)
	})
}

func recordPlatform(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action string, tenantID uuid.UUID, meta map[string]any) error {
	return audit.Record(ctx, q, audit.Event{
		ActorID: &p.UserID, Action: action, ResourceType: "tenant", ResourceID: &tenantID, Outcome: audit.Success, Metadata: meta,
	})
}

func missing(err error, what string) error {
	if database.IsNoRows(err) {
		return apperr.NotFound(what)
	}
	return err
}

// mayIn checks a permission in the account in whose name somebody works.
func mayIn(p *authorization.Principal, tenantID uuid.UUID, permission string) error {
	if tenantID != p.TenantID {
		return apperr.NotFound("customer account")
	}
	return p.Require(permission, p.Here())
}
