package procurement

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
)

// Events that this package keeps for later. Each looks again whether there is still something to say.
const (
	eventContract   = "procurement.contract_ends"
	eventDocument   = "procurement.document_expires"
	eventQuotations = "procurement.quotations_due"
	eventDelivery   = "procurement.delivery_due"
	eventPayment    = "procurement.payment_due"

	remindHour = 9
	// documentDays is how long before the end of a licence or an insurance somebody hears of it.
	documentDays = 30
)

// Handlers returns the background jobs of this package.
func Handlers() map[string]outbox.Handler {
	return map[string]outbox.Handler{
		eventContract: {Part: "purchasing", Run: remindContract}, eventDocument: {Part: "purchasing", Run: remindDocument}, eventQuotations: {Part: "purchasing", Run: openQuotations},
		eventDelivery: {Part: "purchasing", Run: remindDelivery}, eventPayment: {Part: "purchasing", Run: remindPayment},
	}
}

// remindOn queues an event for some days after a date, in the morning. If that has passed, it comes at once.
func remindOn(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, event, kind string, id uuid.UUID, day pgtype.Date, days int) error {
	loc, err := zone(ctx, q, b)
	if err != nil {
		return err
	}
	y, m, d := day.Time.Date()
	return outbox.Add(ctx, q, outbox.Event{
		TenantID: &b.TenantID, Type: event, AggregateType: kind, AggregateID: id, NotBefore: time.Date(y, m, d+days, remindHour, 0, 0, 0, loc),
	})
}

// watchContract sees to it that somebody hears of the end of a contract in time to renew it, and when it is over.
func watchContract(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, c dbgen.ProcurementContract) error {
	for _, days := range []int{-int(c.ReminderDays), 1} {
		if err := remindOn(ctx, q, b, eventContract, "contract", c.ID, c.EndsOn, days); err != nil {
			return err
		}
	}
	return nil
}

func watchDocument(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, id uuid.UUID, expires pgtype.Date) error {
	if !expires.Valid {
		return nil
	}
	return remindOn(ctx, q, b, eventDocument, "vendor_document", id, expires, -documentDays)
}

func watchDelivery(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, o dbgen.ProcurementPurchaseOrder) error {
	return remindOn(ctx, q, b, eventDelivery, "purchase_order", o.ID, o.DeliverBy, 1)
}

func watchPayment(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, i dbgen.ProcurementVendorInvoice) error {
	return remindOn(ctx, q, b, eventPayment, "vendor_bill", i.ID, i.DueOn, -3)
}

func remindContract(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	r, err := q.GetVendorContract(ctx, e.AggregateID)
	if err != nil {
		return err
	}
	c := r.ProcurementContract
	if c.Status != approved || r.RenewedByID != nil {
		return nil
	}
	b, err := q.GetBook(ctx, c.BookID)
	if err != nil {
		return err
	}
	today, err := accounting.Today(ctx, q, b.SocietyID)
	if err != nil {
		return err
	}
	title := fmt.Sprintf("The contract with %s ends on %s", r.VendorName, dayName(c.EndsOn))
	if today.Time.After(c.EndsOn.Time) {
		title = fmt.Sprintf("The contract with %s is over since %s", r.VendorName, dayName(c.EndsOn))
	}
	return tell(ctx, q, b, authorization.VendorContractEdit, uuid.Nil, notification.Announcement{
		Title: title + ": " + c.Title, Path: contractPath(c.ID), SubjectType: "contract", SubjectID: c.ID,
	})
}

func remindDocument(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	d, err := q.GetVendorDocument(ctx, e.AggregateID)
	if err != nil || d.RemovedAt != nil {
		return err
	}
	r, err := q.GetVendor(ctx, d.VendorID)
	if err != nil {
		return err
	}
	v := r.ProcurementVendor
	if v.Status != approved && v.Status != fresh {
		return nil
	}
	b, err := q.GetBook(ctx, d.BookID)
	if err != nil {
		return err
	}
	title := fmt.Sprintf("%s is valid until %s", d.Title, dayName(d.ExpiresOn))
	if err := tellVendor(ctx, q, b, v.ID, uuid.Nil, forVendor(title, "/vendor", "vendor", v.ID)); err != nil {
		return err
	}
	return tell(ctx, q, b, authorization.VendorManage, uuid.Nil, notification.Announcement{Title: v.Name + ": " + title, Path: vendorPath(v.ID), SubjectType: "vendor", SubjectID: v.ID})
}

// openQuotations tells those who buy that the time for quotations is over.
func openQuotations(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	n, err := q.MoveQuotationRequest(ctx, dbgen.MoveQuotationRequestParams{Status: closed, ID: e.AggregateID})
	if err != nil || n == 0 {
		return err
	}
	asked, err := q.GetQuotationRequest(ctx, e.AggregateID)
	if err != nil {
		return err
	}
	r, err := q.GetRequisition(ctx, asked.RequisitionID)
	if err != nil {
		return err
	}
	b, err := q.GetBook(ctx, asked.BookID)
	if err != nil {
		return err
	}
	return tell(ctx, q, b, authorization.OrderManage, uuid.Nil, notification.Announcement{
		Title: "You can compare the quotations now: " + r.ProcurementPurchaseRequisition.Title, Path: requestPath(asked.RequisitionID),
		SubjectType: "requisition", SubjectID: asked.RequisitionID,
	})
}

func remindDelivery(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	r, err := q.GetPurchaseOrder(ctx, e.AggregateID)
	if err != nil {
		return err
	}
	o := r.ProcurementPurchaseOrder
	if o.Status != approved {
		return nil
	}
	b, err := q.GetBook(ctx, o.BookID)
	if err != nil {
		return err
	}
	if err := tellVendor(ctx, q, b, o.VendorID, uuid.Nil, forVendor(fmt.Sprintf("Order %d is late. When will you deliver it?", o.Number), "/vendor/orders/"+o.ID.String(), "purchase_order", o.ID)); err != nil {
		return err
	}
	return tell(ctx, q, b, authorization.OrderManage, uuid.Nil, notification.Announcement{
		Title: r.VendorName + " is late with " + r.Title, Path: orderPath(o.ID), SubjectType: "purchase_order", SubjectID: o.ID,
	})
}

func remindPayment(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	r, err := q.GetVendorBill(ctx, e.AggregateID)
	if err != nil {
		return err
	}
	i := r.ProcurementVendorInvoice
	if i.Status != approved || i.PaidMinor >= i.TotalMinor {
		return nil
	}
	b, err := q.GetBook(ctx, i.BookID)
	if err != nil {
		return err
	}
	return tell(ctx, q, b, authorization.VendorBillPay, uuid.Nil, notification.Announcement{
		Title: fmt.Sprintf("Pay %s until %s", billName(i, r.VendorName), dayName(i.DueOn)), Path: billPath(i.ID), SubjectType: "vendor_bill", SubjectID: i.ID,
	})
}
