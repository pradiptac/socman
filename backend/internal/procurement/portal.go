package procurement

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
)

// PortalVendor is one of the vendors that the reader works for.
type PortalVendor struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Status string    `json:"status"`
	// Buyer is the society or club that buys from them.
	Buyer    string `json:"buyer"`
	Currency string `json:"currency"`
}

func (s *Service) Portal(ctx context.Context, p *authorization.Principal) (out []PortalVendor, err error) {
	if p.SocietyID == uuid.Nil {
		return []PortalVendor{}, nil
	}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		rows, err := q.ListPortalVendors(ctx, dbgen.ListPortalVendorsParams{UserID: &p.UserID, SocietyID: p.SocietyID})
		out = httpx.Convert(rows, func(r dbgen.ListPortalVendorsRow) PortalVendor {
			return PortalVendor{r.ID, r.Name, r.Status, r.Buyer, r.Currency}
		})
		return err
	})
	return out, err
}

type PortalInvitation struct {
	ID       uuid.UUID `json:"id"`
	Number   int32     `json:"number"`
	Title    string    `json:"title"`
	ClosesAt time.Time `json:"closes_at"`
	// Open means that a quotation can still be sent or changed.
	Open       bool       `json:"open"`
	Declined   bool       `json:"declined"`
	TotalMinor *int64     `json:"total_minor"`
	QuotedAt   *time.Time `json:"quoted_at"`
	Won        bool       `json:"won"`
}

// PortalDetails is all that a vendor sees of itself.
type PortalDetails struct {
	PortalVendor
	Contacts    []Contact          `json:"contacts"`
	Documents   []Document         `json:"documents"`
	BankDetails []BankDetails      `json:"bank_details"`
	Quotations  []PortalInvitation `json:"quotations"`
	Orders      []OrderListItem    `json:"orders"`
	Contracts   []ContractListItem `json:"contracts"`
	Bills       []BillListItem     `json:"bills"`
}

func (s *Service) PortalVendor(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out PortalDetails, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadVendor(ctx, q, p, id, authorization.PortalView, false)
		if err != nil {
			return err
		}
		v := r.ProcurementVendor
		buyer, err := q.NameOfBook(ctx, b.ID)
		if err != nil {
			return err
		}
		out.PortalVendor = PortalVendor{v.ID, v.Name, v.Status, buyer, b.Currency}
		var bank []dbgen.ListVendorBankDetailsRow
		if out.Contacts, out.Documents, bank, err = papers(ctx, q, id); err != nil {
			return err
		}
		out.BankDetails = httpx.Convert(bank, func(d dbgen.ListVendorBankDetailsRow) BankDetails {
			return BankDetails{d.ID, d.Holder, d.BankName, d.BankCode, d.Ending, d.Status, d.HasProof, d.CreatedAt, nil, false}
		})
		invited, err := q.ListInvitationsOfVendor(ctx, id)
		if err != nil {
			return err
		}
		out.Quotations = httpx.Convert(invited, func(i dbgen.ListInvitationsOfVendorRow) PortalInvitation {
			isOpen := i.Status == open && time.Now().Before(i.ClosesAt)
			return PortalInvitation{i.ID, i.Number, i.Title, i.ClosesAt, isOpen, i.DeclinedAt != nil, i.TotalMinor, i.QuotedAt, i.Won}
		})
		const many = 100
		latest := httpx.Cursor{BeforeAt: time.Now().Add(time.Hour), Limit: many}
		orders, err := q.ListPurchaseOrders(ctx, dbgen.ListPurchaseOrdersParams{BookID: b.ID, VendorID: &id, PlacedOnly: true, BeforeAt: latest.BeforeAt, RowLimit: many})
		if err != nil {
			return err
		}
		out.Orders = httpx.Convert(orders, func(r dbgen.ListPurchaseOrdersRow) OrderListItem { return OrderListItem(r) })
		if out.Contracts, err = contracts(ctx, q, dbgen.ListVendorContractsParams{BookID: b.ID, VendorID: &id, ApprovedOnly: true}); err != nil {
			return err
		}
		page, err := bills(ctx, q, dbgen.ListVendorBillsParams{BookID: b.ID, VendorID: &id, BeforeAt: latest.BeforeAt, RowLimit: many}, latest)
		out.Bills = page.Items
		return err
	})
	return out, err
}

// PortalItem is something that a vendor is asked to quote for. What we expect to pay is not told.
type PortalItem struct {
	ID          uuid.UUID `json:"id"`
	Description string    `json:"description"`
	Unit        string    `json:"unit"`
	Quantity    float64   `json:"quantity"`
}

type InvitationDetails struct {
	ID        uuid.UUID    `json:"id"`
	VendorID  uuid.UUID    `json:"vendor_id"`
	Buyer     string       `json:"buyer"`
	Currency  string       `json:"currency"`
	Number    int32        `json:"number"`
	Title     string       `json:"title"`
	Note      *string      `json:"note"`
	NeededBy  pgtype.Date  `json:"needed_by"`
	ClosesAt  time.Time    `json:"closes_at"`
	Open      bool         `json:"open"`
	Declined  bool         `json:"declined"`
	Items     []PortalItem `json:"items"`
	Quotation *Quotation   `json:"quotation"`
}

func loadInvitation(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string, lock bool) (r dbgen.GetInvitationRow, b dbgen.FinanceBook, err error) {
	const what = "request for a quotation"
	if r, err = q.GetInvitation(ctx, id); accounting.Found(err, what) != nil {
		return r, b, accounting.Found(err, what)
	}
	if _, b, err = loadVendor(ctx, q, p, r.ProcurementQuotationInvitation.VendorID, permission, lock); err != nil {
		return r, b, err
	}
	if lock {
		r, err = q.GetInvitation(ctx, id)
	}
	return r, b, err
}

func (s *Service) Invitation(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out InvitationDetails, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadInvitation(ctx, q, p, id, authorization.PortalView, false)
		if err != nil {
			return err
		}
		asked := r.ProcurementQuotationRequest
		items, err := q.ListRequisitionItems(ctx, asked.RequisitionID)
		if err != nil {
			return err
		}
		buyer, err := q.NameOfBook(ctx, b.ID)
		if err != nil {
			return err
		}
		out = InvitationDetails{
			id, r.ProcurementQuotationInvitation.VendorID, buyer, b.Currency, r.Number, r.Title, asked.Note, r.NeededBy, asked.ClosesAt,
			asked.Status == open && !opened(asked), r.ProcurementQuotationInvitation.DeclinedAt != nil,
			httpx.Convert(items, func(i dbgen.ProcurementRequisitionItem) PortalItem {
				return PortalItem{i.ID, i.Description, i.Unit, i.Quantity}
			}), nil,
		}
		if r.QuotationID == nil {
			return nil
		}
		t, err := q.GetQuotation(ctx, *r.QuotationID)
		if err != nil {
			return err
		}
		prices, err := pricesOf(ctx, q, t.ID)
		out.Quotation = &Quotation{t.ID, t.OtherMinor, t.TotalMinor, t.DeliveryDays, t.ValidUntil, t.Terms, t.ByVendor, t.FileID != nil, prices[t.ID], t.UpdatedAt}
		return err
	})
	return out, err
}

// Quote sends a quotation or changes it. Until the time is over nobody else sees the prices.
func (s *Service) Quote(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewQuotation) (out authorization.Created, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadInvitation(ctx, q, p, id, authorization.PortalUse, true)
		if err != nil {
			return err
		}
		asked, invitation := r.ProcurementQuotationRequest, r.ProcurementQuotationInvitation
		if err := stillOpen(asked); err != nil {
			return err
		}
		if out.ID, err = saveQuotation(ctx, q, p, b, asked, invitation.VendorID, in, true); err != nil {
			return err
		}
		if _, err := q.DeclineToQuote(ctx, dbgen.DeclineToQuoteParams{Declined: false, ID: id}); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "procurement.quotations.quote", "requisition", asked.RequisitionID, r.Title, map[string]any{"vendor_id": invitation.VendorID})
	})
	return out, err
}

func (s *Service) DeclineToQuote(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadInvitation(ctx, q, p, id, authorization.PortalUse, true)
		if err != nil {
			return err
		}
		if err := stillOpen(r.ProcurementQuotationRequest); err != nil {
			return err
		}
		if r.QuotationID != nil {
			return apperr.Conflict("ALREADY_QUOTED", "You have sent a quotation. Change it, or call them to take it back.")
		}
		if _, err := q.DeclineToQuote(ctx, dbgen.DeclineToQuoteParams{Declined: true, ID: id}); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "procurement.quotations.no_quote", "requisition", r.ProcurementQuotationRequest.RequisitionID, r.Title,
			map[string]any{"vendor_id": r.ProcurementQuotationInvitation.VendorID})
	})
}

type PortalOrder struct {
	ID          uuid.UUID   `json:"id"`
	VendorID    uuid.UUID   `json:"vendor_id"`
	Buyer       string      `json:"buyer"`
	Currency    string      `json:"currency"`
	Number      int32       `json:"number"`
	Title       string      `json:"title"`
	Items       []OrderItem `json:"items"`
	OtherMinor  int64       `json:"other_minor"`
	TotalMinor  int64       `json:"total_minor"`
	DeliverBy   pgtype.Date `json:"deliver_by"`
	Terms       *string     `json:"terms"`
	Status      string      `json:"status"`
	ApprovedAt  *time.Time  `json:"approved_at"`
	ConfirmedAt *time.Time  `json:"confirmed_at"`
}

func (s *Service) PortalOrder(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out PortalOrder, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadOrder(ctx, q, p, id, authorization.PortalView, false)
		if err != nil {
			return err
		}
		o := r.ProcurementPurchaseOrder
		items, err := orderItems(ctx, q, id)
		if err != nil {
			return err
		}
		for i := range items {
			items[i].PartID = nil // The store is none of their business.
		}
		buyer, err := q.NameOfBook(ctx, b.ID)
		out = PortalOrder{
			id, o.VendorID, buyer, b.Currency, o.Number, r.Title, items, o.OtherMinor, o.TotalMinor, o.DeliverBy, o.Terms, o.Status, o.ApprovedAt, o.ConfirmedAt,
		}
		return err
	})
	return out, err
}

// ConfirmOrder is the vendor's word that they will deliver.
func (s *Service) ConfirmOrder(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeOrder(ctx, p, id, authorization.PortalUse, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetPurchaseOrderRow, _ chain) error {
		o := r.ProcurementPurchaseOrder
		n, err := q.ConfirmPurchaseOrder(ctx, id)
		if err := moved(n, err, "This order is confirmed already, or was cancelled."); err != nil {
			return err
		}
		if err := tellPerson(ctx, q, b, o.CreatedBy, p.UserID, notification.Announcement{
			Title: r.VendorName + " confirmed order " + orderName(o, r.Title)[len("Order "):], Path: orderPath(id), SubjectType: "purchase_order", SubjectID: id,
		}); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "procurement.order.confirm", "purchase_order", id, orderName(o, r.Title), nil)
	})
}
