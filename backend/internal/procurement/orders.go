package procurement

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/approval"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/maintenance"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

type OrderListItem struct {
	ID         uuid.UUID   `json:"id"`
	Number     int32       `json:"number"`
	Title      string      `json:"title"`
	VendorName string      `json:"vendor_name"`
	TotalMinor int64       `json:"total_minor"`
	DeliverBy  pgtype.Date `json:"deliver_by"`
	Status     string      `json:"status"`
	CreatedAt  time.Time   `json:"created_at"`
}

func (s *Service) getOrders(rec endpoint.Record) httpx.HandlerFunc {
	return paged(rec, func(ctx context.Context, p *authorization.Principal, id uuid.UUID, r *http.Request, c httpx.Cursor) (page httpx.PageOf[OrderListItem], err error) {
		d := deed{may: authorization.OrderView, view: authorization.OrderView, owners: []uuid.UUID{p.UserID}}
		err = s.inBook(ctx, p, id, d, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
			rows, err := q.ListPurchaseOrders(ctx, dbgen.ListPurchaseOrdersParams{
				BookID: id, RequestedBy: mineOnly(p, b, authorization.OrderView), OpenOnly: r.URL.Query().Get("open") == "true",
				BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
			})
			page = httpx.NewPage(rows, c,
				func(r dbgen.ListPurchaseOrdersRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
				func(r dbgen.ListPurchaseOrdersRow) OrderListItem { return OrderListItem(r) })
			return err
		})
		return page, err
	})
}

type NewOrder struct {
	VendorID  uuid.UUID   `json:"vendor_id"`
	AccountID uuid.UUID   `json:"account_id"`
	DeliverBy pgtype.Date `json:"deliver_by"`
	Terms     *string     `json:"terms"`
	// Items and OtherMinor are the prices when nobody was asked for a quotation. Otherwise those of the
	// quotation count.
	Items      []QuotedPrice `json:"items"`
	OtherMinor int64         `json:"other_minor"`
	// FewQuotationsReason says why there are fewer than needed, and ChoiceReason why it is not the cheapest.
	FewQuotationsReason *string    `json:"few_quotations_reason"`
	ChoiceReason        *string    `json:"choice_reason"`
	ResolutionID        *uuid.UUID `json:"resolution_id"`
}

func orderPath(id uuid.UUID) string { return "/purchasing/orders/" + id.String() }

func orderName(o dbgen.ProcurementPurchaseOrder, title string) string {
	return fmt.Sprintf("Order %d: %s", o.Number, title)
}

// ordering is the approval of an order. Whoever needs the thing and people who work for the vendor have no part
// in it, and whoever prepared it cannot approve it either.
func ordering(ctx context.Context, q *dbgen.Queries, o dbgen.ProcurementPurchaseOrder, title string, requestedBy uuid.UUID) (chain, error) {
	barred, err := q.VendorLogins(ctx, o.VendorID)
	return chain{
		kind: approval.Order, id: o.ID, summary: orderName(o, title), path: orderPath(o.ID), first: authorization.OrderApprove, needed: o.ApprovalsNeeded,
		barred: append(barred, requestedBy),
	}, err
}

// AddOrder prepares an order for approval. It is the price in it that people approve, not an estimate.
func (s *Service) AddOrder(ctx context.Context, p *authorization.Principal, requisitionID uuid.UUID, in NewOrder, key string) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		row, b, err := loadRequisition(ctx, q, p, requisitionID, authorization.OrderManage, true)
		if err != nil {
			return err
		}
		id, err = accounting.Once(ctx, q, p, "procurement.order.create", key, in, func() (uuid.UUID, error) {
			return addOrder(ctx, q, p, b, row.ProcurementPurchaseRequisition, in)
		})
		return err
	})
	return id, err
}

func addOrder(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, r dbgen.ProcurementPurchaseRequisition, in NewOrder) (id uuid.UUID, err error) {
	in.Terms, in.FewQuotationsReason, in.ChoiceReason = validate.Clean(in.Terms), validate.Clean(in.FewQuotationsReason), validate.Clean(in.ChoiceReason)
	if err := buyable(ctx, q, r); err != nil {
		return id, err
	}
	today, err := accounting.Today(ctx, q, b.SocietyID)
	if err != nil {
		return id, err
	}
	var v validate.Validator
	v.Date("deliver_by", in.DeliverBy)
	v.Check(!in.DeliverBy.Valid || !in.DeliverBy.Time.Before(today.Time), "deliver_by", "Choose a day that has not passed.")
	v.Optional("terms", in.Terms, 2000)
	v.Optional("few_quotations_reason", in.FewQuotationsReason, 500)
	v.Optional("choice_reason", in.ChoiceReason, 500)
	if err := v.Err(); err != nil {
		return id, err
	}
	vendor, err := chosenVendor(ctx, q, b, in.VendorID)
	if err != nil {
		return id, err
	}
	if err := spendingAccount(ctx, q, b, in.AccountID); err != nil {
		return id, err
	}
	items, err := q.ListRequisitionItems(ctx, r.ID)
	if err != nil {
		return id, err
	}

	quoted := 0
	var quotationID *uuid.UUID
	comparison, err := compare(ctx, q, r.ID)
	if err != nil {
		return id, err
	}
	if comparison != nil {
		if !comparison.Opened {
			return id, apperr.Conflict("QUOTATIONS_OPEN", "Vendors can still send quotations. Wait until the time is over, or close it now.")
		}
		var chosen *Quotation
		cheapest := int64(-1)
		for _, i := range comparison.Vendors {
			if i.Quotation == nil {
				continue
			}
			quoted++
			if cheapest < 0 || i.Quotation.TotalMinor < cheapest {
				cheapest = i.Quotation.TotalMinor
			}
			if i.VendorID == in.VendorID {
				chosen = i.Quotation
			}
		}
		switch {
		case quoted > 0 && chosen == nil:
			return id, accounting.Field("vendor_id", "This vendor sent no quotation.")
		case chosen != nil && chosen.ValidUntil.Valid && chosen.ValidUntil.Time.Before(today.Time):
			return id, accounting.Field("vendor_id", "This quotation was valid until "+dayName(chosen.ValidUntil)+". Ask for a new one.")
		case chosen != nil && chosen.TotalMinor > cheapest && in.ChoiceReason == nil:
			return id, accounting.Field("choice_reason", "This is not the cheapest quotation. Write down why you choose it.")
		}
		if chosen != nil {
			quotationID, in.OtherMinor, in.Items = &chosen.ID, chosen.OtherMinor, nil
			for _, price := range chosen.Items {
				in.Items = append(in.Items, price.QuotedPrice)
			}
		}
	}
	amounts, total := priced(items, in.Items, in.OtherMinor, &v)
	if err := v.Err(); err != nil {
		return id, err
	}
	rules, err := q.PurchasingRules(ctx, b.ID)
	if err != nil {
		return id, err
	}
	if total > rules.QuotationsAboveMinor && quoted < int(rules.QuotationsNeeded) && in.FewQuotationsReason == nil {
		return id, accounting.Field("few_quotations_reason", fmt.Sprintf("An amount this high needs %d quotations, and there are %d. Write down why.", rules.QuotationsNeeded, quoted))
	}
	needed, err := approvalsFor(ctx, q, b, total, in.ResolutionID)
	if err != nil {
		return id, err
	}
	number, err := accounting.Number(ctx, q, b, "purchase_order", 1)
	if err != nil {
		return id, err
	}
	o, err := q.CreatePurchaseOrder(ctx, dbgen.CreatePurchaseOrderParams{
		TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, Number: number, RequisitionID: r.ID, VendorID: in.VendorID, QuotationID: quotationID,
		AccountID: in.AccountID, OtherMinor: in.OtherMinor, TotalMinor: total, DeliverBy: in.DeliverBy, Terms: in.Terms,
		FewQuotationsReason: in.FewQuotationsReason, ChoiceReason: in.ChoiceReason, ResolutionID: in.ResolutionID, ApprovalsNeeded: needed, CreatedBy: p.UserID,
	})
	if err != nil {
		return id, err
	}
	for i, item := range items {
		if err := q.AddPurchaseOrderItem(ctx, dbgen.AddPurchaseOrderItemParams{
			TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, OrderID: o.ID, Position: item.Position, Description: item.Description, Unit: item.Unit,
			Quantity: item.Quantity, UnitPriceMinor: priceOf(in.Items, item.ID), AmountMinor: amounts[i], PartID: item.PartID,
		}); err != nil {
			return id, err
		}
	}
	steps, err := ordering(ctx, q, o, r.Title, r.CreatedBy)
	if err != nil {
		return id, err
	}
	if err := steps.open(ctx, q, p, b); err != nil {
		return id, err
	}
	return o.ID, accounting.Record(ctx, q, p, b, "procurement.order.create", "purchase_order", o.ID, orderName(o, r.Title), map[string]any{
		"vendor": vendor.Name, "total_minor": total, "approvals_needed": needed, "quotations": quoted,
	})
}

type OrderItem struct {
	ID             uuid.UUID  `json:"id"`
	Description    string     `json:"description"`
	Unit           string     `json:"unit"`
	Quantity       float64    `json:"quantity"`
	UnitPriceMinor int64      `json:"unit_price_minor"`
	AmountMinor    int64      `json:"amount_minor"`
	Received       float64    `json:"received"`
	PartID         *uuid.UUID `json:"part_id"`
}

type ReceivedItem struct {
	OrderItemID uuid.UUID `json:"order_item_id"`
	Quantity    float64   `json:"quantity"`
}

type Receipt struct {
	ID         uuid.UUID      `json:"id"`
	ReceivedOn pgtype.Date    `json:"received_on"`
	Note       *string        `json:"note"`
	ReceivedBy *string        `json:"received_by"`
	Items      []ReceivedItem `json:"items"`
}

type Order struct {
	ID                  uuid.UUID   `json:"id"`
	BookID              uuid.UUID   `json:"book_id"`
	Currency            string      `json:"currency"`
	Number              int32       `json:"number"`
	Title               string      `json:"title"`
	RequisitionID       uuid.UUID   `json:"requisition_id"`
	RequisitionNumber   int32       `json:"requisition_number"`
	VendorID            uuid.UUID   `json:"vendor_id"`
	VendorName          string      `json:"vendor_name"`
	AccountID           uuid.UUID   `json:"account_id"`
	AccountName         string      `json:"account_name"`
	Items               []OrderItem `json:"items"`
	OtherMinor          int64       `json:"other_minor"`
	TotalMinor          int64       `json:"total_minor"`
	BilledMinor         int64       `json:"billed_minor"`
	DeliverBy           pgtype.Date `json:"deliver_by"`
	Terms               *string     `json:"terms"`
	FewQuotationsReason *string     `json:"few_quotations_reason"`
	ChoiceReason        *string     `json:"choice_reason"`
	Resolution          *string     `json:"resolution"`
	Status              string      `json:"status"`
	Reason              *string     `json:"reason"`
	CreatedBy           *string     `json:"created_by"`
	CreatedAt           time.Time   `json:"created_at"`
	ApprovedAt          *time.Time  `json:"approved_at"`
	ConfirmedAt         *time.Time  `json:"confirmed_at"`
	ReceivedAt          *time.Time  `json:"received_at"`
	Rating              *int16      `json:"rating"`
	RatingNote          *string     `json:"rating_note"`
	Receipts            []Receipt   `json:"receipts"`
	Budget              *Budget     `json:"budget"`
	Approval            Approval    `json:"approval"`
	Can                 []string    `json:"can"`
}

func loadOrder(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string, lock bool) (r dbgen.GetPurchaseOrderRow, b dbgen.FinanceBook, err error) {
	if r, err = q.GetPurchaseOrder(ctx, id); accounting.Found(err, "order") != nil {
		return r, b, accounting.Found(err, "order")
	}
	d := deed{may: permission, view: authorization.OrderView, what: "order", lock: lock, owners: []uuid.UUID{r.RequestedBy}}
	if permission == authorization.PortalView || permission == authorization.PortalUse {
		d.view = authorization.PortalView
		if d.owners, err = q.VendorLogins(ctx, r.ProcurementPurchaseOrder.VendorID); err != nil {
			return r, b, err
		}
		// A vendor learns of an order when it is placed.
		if r.ProcurementPurchaseOrder.ApprovedAt == nil {
			return r, b, apperr.NotFound("order")
		}
	}
	if b, err = enter(ctx, q, p, r.ProcurementPurchaseOrder.BookID, d); err != nil || !lock {
		return r, b, err
	}
	r, err = q.GetPurchaseOrder(ctx, id)
	return r, b, err
}

func orderItems(ctx context.Context, q *dbgen.Queries, id uuid.UUID) ([]OrderItem, error) {
	rows, err := q.ListPurchaseOrderItems(ctx, id)
	return httpx.Convert(rows, func(i dbgen.ProcurementPurchaseOrderItem) OrderItem {
		return OrderItem{i.ID, i.Description, i.Unit, i.Quantity, i.UnitPriceMinor, i.AmountMinor, i.Received, i.PartID}
	}), err
}

func (s *Service) Order(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Order, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadOrder(ctx, q, p, id, authorization.OrderView, false)
		if err != nil {
			return err
		}
		o := r.ProcurementPurchaseOrder
		items, err := orderItems(ctx, q, id)
		if err != nil {
			return err
		}
		receipts, err := q.ListGoodsReceipts(ctx, id)
		if err != nil {
			return err
		}
		out = Order{
			ID: o.ID, BookID: b.ID, Currency: b.Currency, Number: o.Number, Title: r.Title, RequisitionID: o.RequisitionID, RequisitionNumber: r.RequisitionNumber,
			VendorID: o.VendorID, VendorName: r.VendorName, AccountID: o.AccountID, AccountName: r.AccountName, Items: items, OtherMinor: o.OtherMinor,
			TotalMinor: o.TotalMinor, BilledMinor: r.BilledMinor, DeliverBy: o.DeliverBy, Terms: o.Terms, FewQuotationsReason: o.FewQuotationsReason,
			ChoiceReason: o.ChoiceReason, Resolution: resolutionOf(r.ResolutionNumber, r.ResolutionTitle), Status: o.Status, Reason: o.Reason,
			CreatedBy: r.CreatedByName, CreatedAt: o.CreatedAt, ApprovedAt: o.ApprovedAt, ConfirmedAt: o.ConfirmedAt, ReceivedAt: o.ReceivedAt,
			Rating: o.Rating, RatingNote: o.RatingNote, Receipts: []Receipt{}, Can: can(p, b),
		}
		for _, g := range receipts {
			one := Receipt{g.ID, g.ReceivedOn, g.Note, g.ReceivedByName, []ReceivedItem{}}
			if err := json.Unmarshal(g.Items, &one.Items); err != nil {
				return err
			}
			out.Receipts = append(out.Receipts, one)
		}
		steps, err := ordering(ctx, q, o, r.Title, r.RequestedBy)
		if err != nil {
			return err
		}
		if out.Approval, err = steps.state(ctx, q, p, b, o.Status == waiting); err != nil {
			return err
		}
		if p.Holds(authorization.OrderView, accounting.At(b)) {
			out.Budget, err = budget(ctx, q, b, o.AccountID, o.TotalMinor, &o.ID)
		}
		return err
	})
	return out, err
}

func (s *Service) changeOrder(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.FinanceBook, dbgen.GetPurchaseOrderRow, chain) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadOrder(ctx, q, p, id, permission, true)
		if err != nil {
			return err
		}
		steps, err := ordering(ctx, q, r.ProcurementPurchaseOrder, r.Title, r.RequestedBy)
		if err != nil {
			return err
		}
		return fn(q, b, r, steps)
	})
}

func moveOrder(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, r dbgen.GetPurchaseOrderRow, action, status string, reason *string, meta map[string]any) error {
	o := r.ProcurementPurchaseOrder
	n, err := q.MovePurchaseOrder(ctx, dbgen.MovePurchaseOrderParams{Status: status, Reason: reason, ID: o.ID, FromStatus: o.Status})
	if err := moved(n, err, "This order has changed. Load the page again."); err != nil {
		return err
	}
	return accounting.Record(ctx, q, p, b, "procurement.order."+action, "purchase_order", o.ID, orderName(o, r.Title), meta)
}

// ApproveOrder takes the step that is waiting. After the last one the order is placed with the vendor.
func (s *Service) ApproveOrder(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeOrder(ctx, p, id, authorization.OrderView, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetPurchaseOrderRow, steps chain) error {
		o := r.ProcurementPurchaseOrder
		done, err := steps.approve(ctx, q, p, b)
		if err != nil {
			return err
		}
		if !done {
			return accounting.Record(ctx, q, p, b, "procurement.order.first_approval", "purchase_order", id, orderName(o, r.Title), nil)
		}
		if _, err := chosenVendor(ctx, q, b, o.VendorID); err != nil {
			return apperr.Conflict("VENDOR_NOT_APPROVED", "The vendor is not approved, or was blocked.")
		}
		if err := tellVendor(ctx, q, b, o.VendorID, p.UserID, forVendor("New order "+fmt.Sprint(o.Number)+": "+r.Title, "/vendor/orders/"+id.String(), "purchase_order", id)); err != nil {
			return err
		}
		if err := tellPerson(ctx, q, b, r.RequestedBy, p.UserID, notification.Announcement{
			Title: "Ordered: " + r.Title, Path: requestPath(o.RequisitionID), SubjectType: "purchase_order", SubjectID: id,
		}); err != nil {
			return err
		}
		if err := watchDelivery(ctx, q, b, o); err != nil {
			return err
		}
		return moveOrder(ctx, q, p, b, r, "approve", approved, nil, map[string]any{"total_minor": o.TotalMinor})
	})
}

func (s *Service) DeclineOrder(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.changeOrder(ctx, p, id, authorization.OrderView, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetPurchaseOrderRow, steps chain) error {
		if err := in.Check(); err != nil {
			return err
		}
		if err := steps.decline(ctx, q, p, b, in.Reason); err != nil {
			return err
		}
		return moveOrder(ctx, q, p, b, r, "decline", declined, &in.Reason, nil)
	})
}

func (s *Service) WithdrawOrder(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeOrder(ctx, p, id, authorization.OrderManage, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetPurchaseOrderRow, steps chain) error {
		if err := steps.withdraw(ctx, q, p, b); err != nil {
			return err
		}
		return moveOrder(ctx, q, p, b, r, "withdraw", withdrawn, nil, nil)
	})
}

// CancelOrder gives up what has not arrived. An order of which something has arrived is complete with that.
func (s *Service) CancelOrder(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.changeOrder(ctx, p, id, authorization.OrderManage, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetPurchaseOrderRow, _ chain) error {
		if err := in.Check(); err != nil {
			return err
		}
		o := r.ProcurementPurchaseOrder
		if o.Status != approved {
			return apperr.Conflict("INVALID_TRANSITION", "Only an order that was placed can be cancelled.")
		}
		items, err := orderItems(ctx, q, id)
		if err != nil {
			return err
		}
		status, title := cancelled, "Order %d was cancelled"
		if slices.ContainsFunc(items, func(i OrderItem) bool { return i.Received > 0 }) {
			status, title = received, "The rest of order %d is not needed"
		} else if r.BilledMinor > 0 {
			return apperr.Conflict("ORDER_BILLED", "There is a bill for this order. Decline or cancel the bill first.")
		}
		if err := tellVendor(ctx, q, b, o.VendorID, p.UserID, forVendor(fmt.Sprintf(title, o.Number), "/vendor/orders/"+id.String(), "purchase_order", id)); err != nil {
			return err
		}
		return moveOrder(ctx, q, p, b, r, "cancel", status, &in.Reason, map[string]any{"reason": in.Reason})
	})
}

type NewReceipt struct {
	ReceivedOn pgtype.Date    `json:"received_on"`
	Note       *string        `json:"note"`
	Items      []ReceivedItem `json:"items"`
}

// Receive notes what was delivered. Things from the store go into it at once.
func (s *Service) Receive(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewReceipt, key string) (receipt uuid.UUID, err error) {
	err = s.changeOrder(ctx, p, id, authorization.ReceiptRecord, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetPurchaseOrderRow, _ chain) error {
		receipt, err = accounting.Once(ctx, q, p, "procurement.order.receive", key, in, func() (uuid.UUID, error) { return receive(ctx, q, p, b, r, in) })
		return err
	})
	return receipt, err
}

func receive(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, r dbgen.GetPurchaseOrderRow, in NewReceipt) (id uuid.UUID, err error) {
	o := r.ProcurementPurchaseOrder
	if o.Status != approved {
		return id, apperr.Conflict("INVALID_TRANSITION", "Nothing is expected for this order.")
	}
	today, err := accounting.Today(ctx, q, b.SocietyID)
	if err != nil {
		return id, err
	}
	in.Note = validate.Clean(in.Note)
	var v validate.Validator
	accounting.NotInFuture(&v, "received_on", in.ReceivedOn, today)
	v.Optional("note", in.Note, 1000)
	v.Check(len(in.Items) > 0 && len(in.Items) <= maxItems, "items", "Enter how much of what has arrived.")
	for i, item := range in.Items {
		checkQuantity(&v, fmt.Sprintf("items.%d.quantity", i), item.Quantity)
	}
	if err := v.Err(); err != nil {
		return id, err
	}
	if id, err = q.CreateGoodsReceipt(ctx, dbgen.CreateGoodsReceiptParams{
		TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, OrderID: o.ID, ReceivedOn: in.ReceivedOn, Note: in.Note, ReceivedBy: p.UserID,
	}); err != nil {
		return id, err
	}
	for i, item := range in.Items {
		line, err := q.ReceiveOrderItem(ctx, dbgen.ReceiveOrderItemParams{Quantity: item.Quantity, ID: item.OrderItemID, OrderID: o.ID})
		switch {
		case database.IsNoRows(err):
			return id, accounting.Field(fmt.Sprintf("items.%d.order_item_id", i), "This is not part of the order.")
		case database.Violated(err) == "purchase_order_items_not_overreceived":
			return id, accounting.Field(fmt.Sprintf("items.%d.quantity", i), "This is more than was ordered. Send the rest back, or order it.")
		case err != nil:
			return id, err
		}
		if err := q.AddGoodsReceiptItem(ctx, dbgen.AddGoodsReceiptItemParams{
			TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, OrderID: o.ID, ReceiptID: id, OrderItemID: line.ID, Quantity: item.Quantity,
		}); database.IsUniqueViolation(err) {
			return id, accounting.Field(fmt.Sprintf("items.%d.order_item_id", i), "Enter this once.")
		} else if err != nil {
			return id, err
		}
		if line.PartID != nil {
			if err := maintenance.Deliver(ctx, q, p, *line.PartID, id, item.Quantity); err != nil {
				return id, err
			}
		}
	}
	complete, err := q.OrderIsComplete(ctx, o.ID)
	if err != nil {
		return id, err
	}
	title := "Something has arrived: " + r.Title
	if complete {
		title = "Everything has arrived: " + r.Title
	}
	if err := tellPerson(ctx, q, b, r.RequestedBy, p.UserID, notification.Announcement{
		Title: title, Path: requestPath(o.RequisitionID), SubjectType: "purchase_order", SubjectID: o.ID,
	}); err != nil {
		return id, err
	}
	meta := map[string]any{"complete": complete, "received_on": in.ReceivedOn}
	if complete {
		return id, moveOrder(ctx, q, p, b, r, "receive", received, nil, meta)
	}
	return id, accounting.Record(ctx, q, p, b, "procurement.order.receive", "purchase_order", o.ID, orderName(o, r.Title), meta)
}

type Rating struct {
	Rating int16   `json:"rating"`
	Note   *string `json:"note"`
}

func (s *Service) Rate(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Rating) error {
	return s.changeOrder(ctx, p, id, authorization.ReceiptRecord, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetPurchaseOrderRow, _ chain) error {
		in.Note = validate.Clean(in.Note)
		var v validate.Validator
		v.Check(in.Rating >= 1 && in.Rating <= 5, "rating", "Choose from 1 to 5.")
		v.Optional("note", in.Note, 500)
		if err := v.Err(); err != nil {
			return err
		}
		n, err := q.RatePurchaseOrder(ctx, dbgen.RatePurchaseOrderParams{Rating: &in.Rating, RatingNote: in.Note, ID: id})
		if err := moved(n, err, "You can rate an order once everything has arrived."); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "procurement.order.rate", "purchase_order", id, orderName(r.ProcurementPurchaseOrder, r.Title), map[string]any{"rating": in.Rating})
	})
}

// receivedValue is what the things that have arrived come to. Other costs count with the first of them.
func receivedValue(o dbgen.ProcurementPurchaseOrder, items []OrderItem) (total int64) {
	for _, i := range items {
		if i.Received >= i.Quantity {
			total += i.AmountMinor
		} else {
			total += amount(i.Received, i.UnitPriceMinor)
		}
	}
	if total > 0 || slices.ContainsFunc(items, func(i OrderItem) bool { return i.Received > 0 }) {
		total += o.OtherMinor
	}
	return total
}
