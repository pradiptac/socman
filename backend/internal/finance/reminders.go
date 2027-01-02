package finance

import (
	"context"
	"encoding/json"
	"time"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/property"
)

const eventBills = "finance.bills"

// What owners hear about their bills, and when.
const (
	billsNew     = "new"
	billsDueSoon = "due_soon"
	billsOverdue = "overdue"
	// Long overdue is urgent, so it also goes out by SMS or WhatsApp to those who agreed.
	billsLongOverdue = "long_overdue"

	remindBefore = 3  // days
	remindLast   = 30 // days
	remindHour   = 9
)

type billsEvent struct {
	Kind string `json:"kind"`
}

// Handlers returns the background jobs of this package.
func Handlers() map[string]outbox.Handler {
	return map[string]outbox.Handler{
		eventBills:          {Part: "accounts", Run: tellAboutBills},
		eventFixedDeposit:   {Part: "accounts", Run: remindOfFixedDeposit},
		eventStore:          {Part: "accounts", Run: valueStore},
		eventAutoBill:       {Part: "accounts", Run: prepareMonth},
		property.EventMoved: {Part: "accounts", Run: chargeForMove},
	}
}

// scheduleReminders tells the owners at once, and those who have not paid shortly before the bills are due,
// on the day after, and once more after a month.
func scheduleReminders(ctx context.Context, q *dbgen.Queries, r dbgen.FinanceBillingRun) error {
	society, err := q.GetSociety(ctx, r.SocietyID)
	if err != nil {
		return err
	}
	loc, err := time.LoadLocation(society.Timezone)
	if err != nil {
		return err
	}
	at := func(days int) time.Time {
		y, m, d := r.DueOn.Time.Date()
		return time.Date(y, m, d+days, remindHour, 0, 0, 0, loc)
	}
	for kind, when := range map[string]time.Time{billsNew: {}, billsDueSoon: at(-remindBefore), billsOverdue: at(1), billsLongOverdue: at(remindLast)} {
		if kind != billsNew && when.Before(time.Now()) {
			continue
		}
		if err := outbox.Add(ctx, q, outbox.Event{
			TenantID: &r.TenantID, Type: eventBills, AggregateType: "billing_run", AggregateID: r.ID, Payload: billsEvent{kind}, NotBefore: when,
		}); err != nil {
			return err
		}
	}
	return nil
}

func tellAboutBills(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	var what billsEvent
	if err := json.Unmarshal(e.Payload, &what); err != nil {
		return err
	}
	row, err := q.GetBillingRun(ctx, e.AggregateID)
	if err != nil {
		return err
	}
	r := row.FinanceBillingRun
	readers, err := q.ListBillReaders(ctx, dbgen.ListBillReadersParams{RunID: r.ID, UnpaidOnly: what.Kind != billsNew})
	if err != nil {
		return err
	}
	kind := map[string]string{
		billsNew: notification.KindBillNew, billsDueSoon: notification.KindBillDueSoon,
		billsOverdue: notification.KindBillOverdue, billsLongOverdue: notification.KindBillLongOverdue,
	}[what.Kind]
	for _, x := range readers {
		if err := notification.Announce(ctx, q, r.TenantID, notification.Announcement{
			SocietyID: r.SocietyID, Topic: notification.Bills, Kind: kind, Urgent: what.Kind == billsLongOverdue,
			Values: map[string]string{
				notification.PlaceUnit: x.UnitCode, notification.PlaceTitle: r.Title, notification.PlaceDueDate: r.DueOn.Time.Format("2 January"),
			},
			Path: "/bills/" + x.InvoiceID.String(), SubjectType: "invoice", SubjectID: x.InvoiceID, UserID: &x.UserID,
		}); err != nil {
			return err
		}
	}
	return nil
}
