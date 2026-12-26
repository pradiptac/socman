package procurement

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// QuotedPrice is what a vendor asks for one of the things.
type QuotedPrice struct {
	RequisitionItemID uuid.UUID `json:"requisition_item_id"`
	UnitPriceMinor    int64     `json:"unit_price_minor"`
}

// PricedItem is a QuotedPrice with what it comes to.
type PricedItem struct {
	QuotedPrice
	AmountMinor int64 `json:"amount_minor"`
}

type Quotation struct {
	ID           uuid.UUID    `json:"id"`
	OtherMinor   int64        `json:"other_minor"`
	TotalMinor   int64        `json:"total_minor"`
	DeliveryDays *int16       `json:"delivery_days"`
	ValidUntil   pgtype.Date  `json:"valid_until"`
	Terms        *string      `json:"terms"`
	ByVendor     bool         `json:"by_vendor"`
	HasFile      bool         `json:"has_file"`
	Items        []PricedItem `json:"items"`
	UpdatedAt    time.Time    `json:"updated_at"`
}

type Invited struct {
	VendorID   uuid.UUID `json:"vendor_id"`
	VendorName string    `json:"vendor_name"`
	HasLogin   bool      `json:"has_login"`
	Declined   bool      `json:"declined"`
	Quoted     bool      `json:"quoted"`
	// QuotationID is there for a quotation that somebody here entered, so that its paper can be added.
	QuotationID *uuid.UUID `json:"quotation_id"`
	// Quotation is null until all of them are opened.
	Quotation *Quotation `json:"quotation"`
}

// Comparison sets the quotations for a request side by side.
type Comparison struct {
	ID       uuid.UUID `json:"id"`
	Note     *string   `json:"note"`
	ClosesAt time.Time `json:"closes_at"`
	// Opened means that no more quotations are taken and everyone who compares them sees the prices.
	Opened  bool      `json:"opened"`
	Vendors []Invited `json:"vendors"`
}

// opened reports whether the prices may be seen: the time is over, or somebody closed it earlier.
func opened(r dbgen.ProcurementQuotationRequest) bool {
	return r.Status == closed || r.Status == open && !time.Now().Before(r.ClosesAt)
}

func pricesOf(ctx context.Context, q *dbgen.Queries, ids ...uuid.UUID) (map[uuid.UUID][]PricedItem, error) {
	rows, err := q.ListQuotationItems(ctx, ids)
	out := map[uuid.UUID][]PricedItem{}
	for _, r := range rows {
		out[r.QuotationID] = append(out[r.QuotationID], PricedItem{QuotedPrice{r.RequisitionItemID, r.UnitPriceMinor}, r.AmountMinor})
	}
	return out, err
}

func compare(ctx context.Context, q *dbgen.Queries, requisitionID uuid.UUID) (*Comparison, error) {
	r, err := q.QuotationRequestOf(ctx, requisitionID)
	if database.IsNoRows(err) {
		return nil, nil //nolint:nilnil // Nobody was asked for a quotation.
	}
	if err != nil {
		return nil, err
	}
	rows, err := q.ListInvitations(ctx, r.ID)
	if err != nil {
		return nil, err
	}
	out := &Comparison{r.ID, r.Note, r.ClosesAt, opened(r), []Invited{}}
	ids := []uuid.UUID{}
	for _, i := range rows {
		if i.QuotationID != nil {
			ids = append(ids, *i.QuotationID)
		}
	}
	prices, err := pricesOf(ctx, q, ids...)
	if err != nil {
		return nil, err
	}
	for _, i := range rows {
		v := Invited{VendorID: i.VendorID, VendorName: i.VendorName, HasLogin: i.HasLogin, Declined: i.DeclinedAt != nil, Quoted: i.QuotationID != nil}
		if i.QuotationID != nil && (out.Opened || !*i.ByVendor) {
			v.QuotationID = i.QuotationID
		}
		if i.QuotationID != nil && out.Opened {
			v.Quotation = &Quotation{
				*i.QuotationID, *i.OtherMinor, *i.TotalMinor, i.DeliveryDays, i.ValidUntil, i.Terms, *i.ByVendor, i.FileID != nil, prices[*i.QuotationID], *i.UpdatedAt,
			}
		}
		out.Vendors = append(out.Vendors, v)
	}
	return out, nil
}

type NewQuotationRequest struct {
	Note      *string     `json:"note"`
	ClosesAt  time.Time   `json:"closes_at"`
	VendorIDs []uuid.UUID `json:"vendor_ids"`
}

const maxInvited = 20

// AskForQuotations asks several vendors for a price at once. All have until the same time.
func (s *Service) AskForQuotations(ctx context.Context, p *authorization.Principal, requisitionID uuid.UUID, in NewQuotationRequest) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		row, b, err := loadRequisition(ctx, q, p, requisitionID, authorization.OrderManage, true)
		if err != nil {
			return err
		}
		r := row.ProcurementPurchaseRequisition
		in.Note = validate.Clean(in.Note)
		var v validate.Validator
		v.Optional("note", in.Note, 2000)
		v.Check(in.ClosesAt.After(time.Now()), "closes_at", "Choose a time in the future.")
		v.Check(in.ClosesAt.Before(time.Now().AddDate(0, 0, 91)), "closes_at", "Choose a time within 90 days.")
		if err := v.Err(); err != nil {
			return err
		}
		if err := buyable(ctx, q, r); err != nil {
			return err
		}
		asked, err := q.CreateQuotationRequest(ctx, dbgen.CreateQuotationRequestParams{
			TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, RequisitionID: requisitionID, Note: in.Note, ClosesAt: in.ClosesAt, CreatedBy: p.UserID,
		})
		if database.IsUniqueViolation(err) {
			return apperr.Conflict("QUOTATIONS_EXIST", "Vendors were asked for this already.")
		}
		if err != nil {
			return err
		}
		id = asked.ID
		if err := invite(ctx, q, p, b, asked, r, in.VendorIDs); err != nil {
			return err
		}
		if err := outbox.Add(ctx, q, outbox.Event{
			TenantID: &b.TenantID, Type: eventQuotations, AggregateType: "quotation_request", AggregateID: id, NotBefore: in.ClosesAt,
		}); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "procurement.quotations.ask", "requisition", r.ID, requestName(r), map[string]any{"vendors": len(in.VendorIDs), "closes_at": in.ClosesAt})
	})
	return id, err
}

// buyable refuses to go on with a request that was not taken on, or that has an order.
func buyable(ctx context.Context, q *dbgen.Queries, r dbgen.ProcurementPurchaseRequisition) error {
	if r.Status != accepted {
		return apperr.Conflict("NOT_ACCEPTED", "Nobody has taken this request on yet, or it was given up.")
	}
	return noOrder(ctx, q, r.ID)
}

func invite(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, asked dbgen.ProcurementQuotationRequest, r dbgen.ProcurementPurchaseRequisition, vendors []uuid.UUID) error {
	if len(vendors) == 0 || len(vendors) > maxInvited {
		return accounting.Field("vendor_ids", "Choose from 1 to 20 vendors.")
	}
	loc, err := zone(ctx, q, b)
	if err != nil {
		return err
	}
	for _, vendorID := range vendors {
		if _, err := chosenVendor(ctx, q, b, vendorID); err != nil {
			return err
		}
		id, err := q.InviteToQuote(ctx, dbgen.InviteToQuoteParams{TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, RequestID: asked.ID, VendorID: vendorID})
		if database.IsNoRows(err) {
			continue // Asked already.
		}
		if err != nil {
			return err
		}
		title := fmt.Sprintf("Please quote for %s until %s", r.Title, asked.ClosesAt.In(loc).Format("2 January, 15:04"))
		if err := tellVendor(ctx, q, b, vendorID, p.UserID, forVendor(title, "/vendor/quotations/"+id.String(), "quotation_request", asked.ID)); err != nil {
			return err
		}
	}
	return nil
}

// changeAsked runs fn on a request for quotations that is locked with its book.
func (s *Service) changeAsked(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, dbgen.FinanceBook, dbgen.ProcurementQuotationRequest, dbgen.ProcurementPurchaseRequisition) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		asked, err := q.GetQuotationRequest(ctx, id)
		if err := accounting.Found(err, "request for quotations"); err != nil {
			return err
		}
		row, b, err := loadRequisition(ctx, q, p, asked.RequisitionID, authorization.OrderManage, true)
		if err != nil {
			return err
		}
		if asked, err = q.GetQuotationRequest(ctx, id); err != nil {
			return err
		}
		return fn(q, b, asked, row.ProcurementPurchaseRequisition)
	})
}

type MoreVendors struct {
	VendorIDs []uuid.UUID `json:"vendor_ids"`
}

func (s *Service) InviteMore(ctx context.Context, p *authorization.Principal, id uuid.UUID, in MoreVendors) error {
	return s.changeAsked(ctx, p, id, func(q *dbgen.Queries, b dbgen.FinanceBook, asked dbgen.ProcurementQuotationRequest, r dbgen.ProcurementPurchaseRequisition) error {
		if err := stillOpen(asked); err != nil {
			return err
		}
		before, err := q.ListInvitations(ctx, id)
		if err != nil {
			return err
		}
		if len(before)+len(in.VendorIDs) > maxInvited {
			return accounting.Field("vendor_ids", "At most 20 vendors can be asked.")
		}
		if err := invite(ctx, q, p, b, asked, r, in.VendorIDs); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "procurement.quotations.invite", "requisition", r.ID, requestName(r), map[string]any{"vendors": len(in.VendorIDs)})
	})
}

func stillOpen(asked dbgen.ProcurementQuotationRequest) error {
	if asked.Status != open || opened(asked) {
		return apperr.Conflict("QUOTATIONS_CLOSED", "The time for quotations is over.")
	}
	return nil
}

func (s *Service) endAsking(ctx context.Context, p *authorization.Principal, id uuid.UUID, status, action string) error {
	return s.changeAsked(ctx, p, id, func(q *dbgen.Queries, b dbgen.FinanceBook, _ dbgen.ProcurementQuotationRequest, r dbgen.ProcurementPurchaseRequisition) error {
		n, err := q.MoveQuotationRequest(ctx, dbgen.MoveQuotationRequestParams{Status: status, ID: id})
		if err := moved(n, err, "The time for quotations is over."); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "procurement.quotations."+action, "requisition", r.ID, requestName(r), nil)
	})
}

// CloseQuotations opens the quotations before the time is over. Nobody can send one after that.
func (s *Service) CloseQuotations(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.endAsking(ctx, p, id, closed, "close")
}

func (s *Service) CancelQuotations(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.endAsking(ctx, p, id, cancelled, "cancel")
}

type NewQuotation struct {
	Items []QuotedPrice `json:"items"`
	// OtherMinor is for delivery, taxes and whatever else the prices do not include.
	OtherMinor   int64       `json:"other_minor"`
	DeliveryDays *int16      `json:"delivery_days"`
	ValidUntil   pgtype.Date `json:"valid_until"`
	Terms        *string     `json:"terms"`
}

// priced matches prices with the things of a request. Every thing needs exactly one.
func priced(items []dbgen.ProcurementRequisitionItem, prices []QuotedPrice, other int64, v *validate.Validator) (amounts []int64, total int64) {
	amounts = make([]int64, len(items))
	total = other
	checkMoney(v, "other_minor", other)
	v.Check(len(prices) == len(items), "items", "Enter a price for everything that was asked for.")
	for i, item := range items {
		at := slices.IndexFunc(prices, func(price QuotedPrice) bool { return price.RequisitionItemID == item.ID })
		if at < 0 {
			v.Check(len(prices) != len(items), "items", "Enter a price for everything that was asked for.")
			continue
		}
		checkMoney(v, fmt.Sprintf("items.%d.unit_price_minor", at), prices[at].UnitPriceMinor)
		amounts[i] = amount(item.Quantity, prices[at].UnitPriceMinor)
		total = sum(total, amounts[i])
	}
	v.Check(total > 0, "items", "The total is zero.")
	v.Check(total <= accounting.MaxAmount, "items", "This is too much in all.")
	return amounts, total
}

func priceOf(prices []QuotedPrice, item uuid.UUID) int64 {
	for _, price := range prices {
		if price.RequisitionItemID == item {
			return price.UnitPriceMinor
		}
	}
	return 0
}

func saveQuotation(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, asked dbgen.ProcurementQuotationRequest, vendorID uuid.UUID, in NewQuotation, byVendor bool) (uuid.UUID, error) {
	in.Terms = validate.Clean(in.Terms)
	items, err := q.ListRequisitionItems(ctx, asked.RequisitionID)
	if err != nil {
		return uuid.Nil, err
	}
	today, err := accounting.Today(ctx, q, b.SocietyID)
	if err != nil {
		return uuid.Nil, err
	}
	var v validate.Validator
	v.Optional("terms", in.Terms, 2000)
	v.Check(in.DeliveryDays == nil || *in.DeliveryDays >= 0 && *in.DeliveryDays <= 730, "delivery_days", "Enter from 0 to 730 days.")
	if in.ValidUntil.Valid {
		v.Date("valid_until", in.ValidUntil)
		v.Check(!in.ValidUntil.Time.Before(today.Time), "valid_until", "Choose a day that has not passed.")
	}
	amounts, total := priced(items, in.Items, in.OtherMinor, &v)
	if err := v.Err(); err != nil {
		return uuid.Nil, err
	}
	t, err := q.SaveQuotation(ctx, dbgen.SaveQuotationParams{
		TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, RequestID: asked.ID, VendorID: vendorID, OtherMinor: in.OtherMinor, TotalMinor: total,
		DeliveryDays: in.DeliveryDays, ValidUntil: in.ValidUntil, Terms: in.Terms, ByVendor: byVendor, CreatedBy: p.UserID,
	})
	if err != nil {
		return uuid.Nil, err
	}
	if err := q.ClearQuotationItems(ctx, t.ID); err != nil {
		return uuid.Nil, err
	}
	for i, item := range items {
		if err := q.AddQuotationItem(ctx, dbgen.AddQuotationItemParams{
			TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, QuotationID: t.ID, RequisitionItemID: item.ID,
			UnitPriceMinor: priceOf(in.Items, item.ID), AmountMinor: amounts[i],
		}); err != nil {
			return uuid.Nil, err
		}
	}
	return t.ID, nil
}

type EnteredQuotation struct {
	VendorID uuid.UUID `json:"vendor_id"`
	NewQuotation
}

// EnterQuotation takes down a quotation that came on paper or by email. One that the vendor sent here itself
// cannot be replaced by it.
func (s *Service) EnterQuotation(ctx context.Context, p *authorization.Principal, id uuid.UUID, in EnteredQuotation) (quotation uuid.UUID, err error) {
	err = s.changeAsked(ctx, p, id, func(q *dbgen.Queries, b dbgen.FinanceBook, asked dbgen.ProcurementQuotationRequest, r dbgen.ProcurementPurchaseRequisition) error {
		if err := stillOpen(asked); err != nil {
			return err
		}
		vendor, err := chosenVendor(ctx, q, b, in.VendorID)
		if err != nil {
			return err
		}
		rows, err := q.ListInvitations(ctx, id)
		if err != nil {
			return err
		}
		at := slices.IndexFunc(rows, func(i dbgen.ListInvitationsRow) bool { return i.VendorID == in.VendorID })
		if at < 0 {
			return accounting.Field("vendor_id", "This vendor was not asked for a quotation.")
		}
		if deref(rows[at].ByVendor) {
			return apperr.Conflict("VENDOR_QUOTED", "This vendor has sent a quotation here itself.")
		}
		if quotation, err = saveQuotation(ctx, q, p, b, asked, in.VendorID, in.NewQuotation, false); err != nil {
			return err
		}
		if _, err := q.DeclineToQuote(ctx, dbgen.DeclineToQuoteParams{Declined: false, ID: rows[at].ID}); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "procurement.quotations.enter", "requisition", r.ID, requestName(r), map[string]any{"vendor": vendor.Name})
	})
	return quotation, err
}

// loadQuotation reads a quotation for people here, or for the vendor that sent it.
func loadQuotation(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string, lock bool) (t dbgen.ProcurementQuotation, asked dbgen.ProcurementQuotationRequest, b dbgen.FinanceBook, err error) {
	if t, err = q.GetQuotation(ctx, id); accounting.Found(err, "quotation") != nil {
		return t, asked, b, accounting.Found(err, "quotation")
	}
	if asked, err = q.GetQuotationRequest(ctx, t.RequestID); err != nil {
		return t, asked, b, err
	}
	if permission == authorization.PortalUse {
		_, b, err = loadVendor(ctx, q, p, t.VendorID, permission, lock)
	} else {
		b, err = enter(ctx, q, p, t.BookID, deed{may: permission, view: authorization.RequisitionView, what: "quotation", lock: lock})
	}
	return t, asked, b, err
}

func (s *Service) attachQuotation(rec endpoint.Record, permission string) httpx.HandlerFunc {
	return s.files.Attach(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (uuid.UUID, error) {
		t, asked, b, err := loadQuotation(ctx, q, p, id, permission, true)
		if err == nil {
			err = stillOpen(asked)
		}
		if err == nil && t.ByVendor != (permission == authorization.PortalUse) {
			err = apperr.Conflict("VENDOR_QUOTED", "Only whoever entered this quotation can add its file.")
		}
		return b.SocietyID, err
	}, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id, fileID uuid.UUID) error {
		t, asked, b, err := loadQuotation(ctx, q, p, id, permission, true)
		if err != nil {
			return err
		}
		if err := q.SetQuotationFile(ctx, dbgen.SetQuotationFileParams{FileID: &fileID, ID: id}); err != nil {
			return err
		}
		r, err := q.GetRequisition(ctx, asked.RequisitionID)
		if err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "procurement.quotations.add_file", "requisition", asked.RequisitionID, requestName(r.ProcurementPurchaseRequisition),
			map[string]any{"vendor_id": t.VendorID, "file_id": fileID})
	})
}

// The paper shows the price, so it stays closed as long as the price does.
func (s *Service) fetchQuotation(rec endpoint.Record) httpx.HandlerFunc {
	return s.files.Fetch(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (*uuid.UUID, error) {
		t, asked, _, err := loadQuotation(ctx, q, p, id, authorization.RequisitionView, false)
		if err == nil && !opened(asked) {
			err = apperr.Conflict("QUOTATIONS_OPEN", "Quotations are opened together, when the time for them is over.")
		}
		return t.FileID, err
	})
}
