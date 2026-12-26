package subscription

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/mail"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
)

const (
	eventDay    = "subscription.day"
	eventLetter = "subscription.letter"
)

// What customers are told, each thing once.
const (
	letterTrialEnding = "trial_ending"
	letterPlanNeeded  = "plan_needed"
	letterInvoice     = "invoice"
	letterDueSoon     = "due_soon"
	letterOverdue     = "overdue"
	letterSuspending  = "suspending"
	letterSuspended   = "suspended"
	letterResumed     = "resumed"
)

const (
	perSweep = 500

	dueSoonDays    = 3
	suspendingDays = 5
)

// letter is an email to one person, as an event. The text is written when it is sent.
type letter struct {
	Kind       string     `json:"kind"`
	CustomerID uuid.UUID  `json:"customer_id"`
	InvoiceID  *uuid.UUID `json:"invoice_id,omitempty"`
	// Until is the last day of the trial, or on which everything works.
	Until string `json:"until,omitempty"`
}

// Handlers returns the background jobs of this package. They work for the platform, so they see every account.
func Handlers(sender mail.Sender, publicURL *url.URL) map[string]outbox.Handler {
	return map[string]outbox.Handler{
		eventDay: {System: true, Run: func(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
			a, err := open(ctx, q, e.AggregateID, nil)
			if err != nil || a.of.TenantStatus == "closed" {
				return err
			}
			return a.catchUp(ctx, q)
		}},
		eventLetter: {System: true, Run: func(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
			return send(ctx, q, sender, publicURL, e)
		}},
	}
}

// NewDays queues the daily work of each account where a new day has begun. One account that fails does not
// stop the others.
func NewDays(ctx context.Context, q *dbgen.Queries) error {
	accounts, err := q.ListUncheckedSubscriptions(ctx, perSweep)
	if err != nil {
		return err
	}
	for _, id := range accounts {
		if err := q.MarkSubscriptionChecked(ctx, id); err != nil {
			return err
		}
		if err := outbox.Add(ctx, q, outbox.Event{TenantID: &id, Type: eventDay, AggregateType: "tenant", AggregateID: id}); err != nil {
			return err
		}
	}
	return nil
}

// tell sends whatever the customer has to know today and was not told yet.
func (a *account) tell(ctx context.Context, q *dbgen.Queries, before string) error {
	day := func(t time.Time) string { return t.Format(time.DateOnly) }
	switch a.Status {
	case trial:
		// Someone without units has nothing to lose yet.
		units, err := q.HasUnits(ctx, a.TenantID)
		if err != nil {
			return err
		}
		if left := daysBetween(a.today, a.TrialEndsOn.Time); units && a.NextPlanID == nil && left >= 0 && left <= 7 {
			step := "/7"
			if left <= 1 {
				step = "/1"
			}
			if err := a.tellChooser(ctx, q, letterTrialEnding, day(a.TrialEndsOn.Time)+step, a.TrialEndsOn.Time); err != nil {
				return err
			}
		}
	case grace, suspended:
		if a.PlanID == nil {
			if err := a.tellChooser(ctx, q, letterPlanNeeded, day(a.TrialEndsOn.Time), a.GraceEndsOn.Time); err != nil {
				return err
			}
		}
	}

	bills, err := q.ListOpenSubscriptionInvoices(ctx, a.TenantID)
	if err != nil {
		return err
	}
	for _, b := range bills {
		kind := ""
		switch left := daysBetween(a.today, b.DueOn.Time); {
		case left < 0:
			kind = letterOverdue
		case left <= dueSoonDays:
			kind = letterDueSoon
		}
		if kind != "" {
			if err := a.tellPayer(ctx, q, kind, b.Number, &b.ID); err != nil {
				return err
			}
		}
	}

	switch {
	case a.Status == grace && daysBetween(a.today, a.GraceEndsOn.Time) <= suspendingDays:
		return a.tellBoth(ctx, q, letterSuspending, day(a.GraceEndsOn.Time), a.GraceEndsOn.Time)
	case a.Status == suspended:
		return a.tellBoth(ctx, q, letterSuspended, day(a.SuspendedOn.Time), time.Time{})
	case before == suspended:
		return a.tellBoth(ctx, q, letterResumed, day(a.today), time.Time{})
	}
	return nil
}

// first reports whether the customer was not told yet, and remembers it.
func (a *account) first(ctx context.Context, q *dbgen.Queries, kind, about string) (bool, error) {
	n, err := q.AddSubscriptionNotice(ctx, dbgen.AddSubscriptionNoticeParams{TenantID: a.TenantID, Kind: kind, About: about})
	return n == 1, err
}

func (a *account) write(ctx context.Context, q *dbgen.Queries, to uuid.UUID, l letter) error {
	l.CustomerID = a.TenantID
	people, err := q.ListAccountPeople(ctx, dbgen.ListAccountPeopleParams{Permission: authorization.SubscriptionManage, TenantID: &to})
	if err != nil {
		return err
	}
	for _, person := range people {
		if err := outbox.Add(ctx, q, outbox.Event{TenantID: &to, Type: eventLetter, AggregateType: "user", AggregateID: person.ID, Payload: l}); err != nil {
			return err
		}
	}
	return nil
}

func (a *account) tellPayer(ctx context.Context, q *dbgen.Queries, kind, about string, invoice *uuid.UUID) error {
	if first, err := a.first(ctx, q, kind, about); err != nil || !first {
		return err
	}
	return a.write(ctx, q, a.payer(), letter{Kind: kind, InvoiceID: invoice})
}

// tellChooser writes to whoever chooses the plan, which is the reseller if there is one.
func (a *account) tellChooser(ctx context.Context, q *dbgen.Queries, kind, about string, until time.Time) error {
	if first, err := a.first(ctx, q, kind, about); err != nil || !first {
		return err
	}
	return a.write(ctx, q, a.payer(), letter{Kind: kind, Until: until.Format(time.DateOnly)})
}

func (a *account) tellBoth(ctx context.Context, q *dbgen.Queries, kind, about string, until time.Time) error {
	if first, err := a.first(ctx, q, kind, about); err != nil || !first {
		return err
	}
	l := letter{Kind: kind}
	if !until.IsZero() {
		l.Until = until.Format(time.DateOnly)
	}
	if err := a.write(ctx, q, a.TenantID, l); err != nil || a.payer() == a.TenantID {
		return err
	}
	return a.write(ctx, q, a.payer(), l)
}

func send(ctx context.Context, q *dbgen.Queries, sender mail.Sender, publicURL *url.URL, e dbgen.IntegrationsOutboxEvent) error {
	var l letter
	if err := json.Unmarshal(e.Payload, &l); err != nil {
		return err
	}
	user, err := q.GetUser(ctx, e.AggregateID)
	if err != nil {
		return err
	}
	if user.PrimaryEmail == nil || user.Status == "suspended" || user.Status == "deleted" {
		return nil
	}
	customer, err := q.GetTenant(ctx, l.CustomerID)
	if err != nil {
		return err
	}
	var bill *dbgen.PlatformSubscriptionBill
	if l.InvoiceID != nil {
		found, err := q.GetSubscriptionInvoice(ctx, *l.InvoiceID)
		if err != nil {
			return err
		}
		// Nobody is reminded of what they have paid in the meantime.
		if found.CancelledAt != nil || found.OpenMinor == 0 && l.Kind != letterInvoice {
			return nil
		}
		bill = &found
	}
	subject, body := words(l, customer.Name, bill)
	link := publicURL.JoinPath("plan")
	if bill != nil {
		link = publicURL.JoinPath("plan", "invoices", bill.ID.String())
	}
	return sender.Send(ctx, mail.Message{To: *user.PrimaryEmail, Subject: subject, Text: fmt.Sprintf(
		"Hello %s,\n\n%s\n\n%s\n", user.DisplayName, body, link)})
}

func inWords(t time.Time) string { return t.Format("2 January 2006") }

func money(minor int64, currency string) string {
	return strings.TrimSpace(currency) + " " + accounting.Decimal(minor, accounting.Decimals(currency))
}

func words(l letter, customer string, bill *dbgen.PlatformSubscriptionBill) (subject, body string) {
	until := ""
	if t, err := time.Parse(time.DateOnly, l.Until); err == nil {
		until = inWords(t)
	}
	switch l.Kind {
	case letterTrialEnding:
		return "The trial of " + customer + " ends on " + until,
			"Your trial of CommunityOS ends on " + until + ". Choose a plan to go on after that. You can choose now; it starts, and costs something, only after the trial."
	case letterPlanNeeded:
		return "Choose a plan for " + customer,
			"The trial of CommunityOS is over and no plan was chosen. Everything goes on working until " + until + ". After that, records can be read but not changed. Nothing is deleted, and the gate goes on working."
	case letterInvoice:
		body = fmt.Sprintf("Invoice %s for %s is %s, for the time from %s to %s.", bill.Number, customer, money(bill.TotalMinor, bill.Currency), inWords(bill.CoversFrom.Time), inWords(bill.CoversUntil.Time))
		if bill.OpenMinor == 0 {
			return "Invoice " + bill.Number + " is already paid", body + " It is paid from money that you sent before."
		}
		return "Invoice " + bill.Number + " from " + bill.SellerName,
			body + fmt.Sprintf(" Please transfer %s by %s and give %s as the reference.\n\n%s", money(bill.OpenMinor, bill.Currency), inWords(bill.DueOn.Time), bill.Number, bill.HowToPay)
	case letterDueSoon:
		return "Invoice " + bill.Number + " is due on " + inWords(bill.DueOn.Time),
			fmt.Sprintf("%s for %s is still to be paid, with %s as the reference. If you have sent it already, there is nothing to do.\n\n%s", money(bill.OpenMinor, bill.Currency), customer, bill.Number, bill.HowToPay)
	case letterOverdue:
		return "Invoice " + bill.Number + " is late",
			fmt.Sprintf("%s for %s had to be paid by %s. We have not received it yet. Please transfer it with %s as the reference.\n\n%s", money(bill.OpenMinor, bill.Currency), customer, inWords(bill.DueOn.Time), bill.Number, bill.HowToPay)
	case letterSuspending:
		return customer + " can only be read after " + until,
			"Everything works until " + until + ". After that, records can be read but not changed, until the account is in order again. Nothing is deleted, and the gate goes on working."
	case letterSuspended:
		return customer + " can only be read now",
			"The time to put the account in order is over, so records can be read but not changed. Nothing was deleted, and the gate goes on working. Everything works again as soon as the account is in order."
	default:
		return customer + " works again", "Thank you. The account is in order, and everything works again."
	}
}
