// Package procurement buys things: vendors, contracts, requests, quotations, orders, deliveries and the bills of
// vendors. Everything belongs to a book, so a club buys for itself. See ADR-0022 and ADR-0023.
package procurement

import (
	"context"
	"errors"
	"math"
	"math/big"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

type Service struct {
	db     *database.DB
	files  document.Shelf
	box    *secure.Box
	logins *authorization.Service
}

func NewService(db *database.DB, store document.Store, box *secure.Box, logins *authorization.Service) *Service {
	return &Service{db, document.NewShelf(db, store), box, logins}
}

func (s *Service) Routes() []httpx.Route {
	society := endpoint.Record{Param: "societyId", What: "society"}
	book := endpoint.Record{Param: "bookId", What: "book"}
	vendor := endpoint.Record{Param: "vendorId", What: "vendor"}
	contact := endpoint.Record{Param: "contactId", What: "contact"}
	doc := endpoint.Record{Param: "documentId", What: "document"}
	bank := endpoint.Record{Param: "bankDetailsId", What: "bank details"}
	contract := endpoint.Record{Param: "contractId", What: "contract"}
	requisition := endpoint.Record{Param: "requisitionId", What: "request"}
	asked := endpoint.Record{Param: "quotationRequestId", What: "request for quotations"}
	quotation := endpoint.Record{Param: "quotationId", What: "quotation"}
	order := endpoint.Record{Param: "orderId", What: "order"}
	bill := endpoint.Record{Param: "billId", What: "bill"}
	payment := endpoint.Record{Param: "paymentId", What: "payment"}
	invitation := endpoint.Record{Param: "invitationId", What: "request for a quotation"}
	route := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.Permitted, Permission: permission, Handler: h}
	}
	const view, manage, approve = authorization.VendorView, authorization.VendorManage, authorization.VendorApprove
	const buy, seeOrder = authorization.OrderManage, authorization.OrderView
	const seePortal, portal = authorization.PortalView, authorization.PortalUse
	return []httpx.Route{
		route("GET", "/societies/{societyId}/purchasing", authorization.RequisitionView, endpoint.Get(society, s.Places)),
		route("GET", "/books/{bookId}/purchasing-options", authorization.RequisitionView, endpoint.Get(book, s.Options)),
		route("PUT", "/books/{bookId}/purchasing-rules", authorization.PurchasingManage, endpoint.Act(book, s.SetRules)),

		route("GET", "/books/{bookId}/vendors", view, s.getVendors(book)),
		route("POST", "/books/{bookId}/vendors", manage, endpoint.Create(book, s.AddVendor)),
		route("GET", "/books/{bookId}/vendor-balances", view, s.getBalances(book)),
		route("GET", "/vendors/{vendorId}", view, endpoint.Get(vendor, s.Vendor)),
		route("PATCH", "/vendors/{vendorId}", manage, endpoint.Act(vendor, s.UpdateVendor)),
		route("POST", "/vendors/{vendorId}/approve", approve, endpoint.Do(vendor, s.ApproveVendor)),
		route("POST", "/vendors/{vendorId}/decline", approve, endpoint.Act(vendor, s.DeclineVendor)),
		route("POST", "/vendors/{vendorId}/block", manage, endpoint.Act(vendor, s.BlockVendor)),
		route("POST", "/vendors/{vendorId}/unblock", approve, endpoint.Do(vendor, s.UnblockVendor)),
		route("POST", "/vendors/{vendorId}/contacts", manage, endpoint.Create(vendor, s.AddContact)),
		route("POST", "/vendor-contacts/{contactId}/invite", manage, endpoint.Do(contact, s.InviteContact)),
		route("DELETE", "/vendor-contacts/{contactId}", manage, endpoint.Do(contact, s.RemoveContact)),
		route("POST", "/vendors/{vendorId}/documents", manage, endpoint.Create(vendor, s.AddDocument(manage))),
		route("POST", "/vendor-documents/{documentId}/file", manage, s.attachDocument(doc, manage)),
		route("GET", "/vendor-documents/{documentId}/file", view, s.fetchDocument(doc, view)),
		route("DELETE", "/vendor-documents/{documentId}", manage, endpoint.Do(doc, s.RemoveDocument)),
		route("POST", "/vendors/{vendorId}/bank-details", manage, endpoint.Create(vendor, s.AddBankDetails(manage))),
		route("POST", "/vendor-bank-details/{bankDetailsId}/proof", manage, s.attachProof(bank, manage)),
		route("GET", "/vendor-bank-details/{bankDetailsId}/proof", approve, s.fetchProof(bank)),
		route("POST", "/vendor-bank-details/{bankDetailsId}/approve", approve, endpoint.Act(bank, s.ApproveBankDetails)),
		route("POST", "/vendor-bank-details/{bankDetailsId}/decline", approve, endpoint.Act(bank, s.DeclineBankDetails)),
		route("POST", "/vendor-bank-details/{bankDetailsId}/withdraw", manage, endpoint.Do(bank, s.WithdrawBankDetails)),

		route("GET", "/books/{bookId}/vendor-contracts", authorization.VendorContractView, endpoint.Get(book, s.Contracts)),
		route("POST", "/books/{bookId}/vendor-contracts", authorization.VendorContractEdit, endpoint.CreateOnce(book, s.AddContract)),
		route("GET", "/vendor-contracts/{contractId}", authorization.VendorContractView, endpoint.Get(contract, s.Contract)),
		route("POST", "/vendor-contracts/{contractId}/approve", authorization.VendorContractView, endpoint.Do(contract, s.ApproveContract)),
		route("POST", "/vendor-contracts/{contractId}/decline", authorization.VendorContractView, endpoint.Act(contract, s.DeclineContract)),
		route("POST", "/vendor-contracts/{contractId}/withdraw", authorization.VendorContractEdit, endpoint.Do(contract, s.WithdrawContract)),
		route("POST", "/vendor-contracts/{contractId}/end", authorization.VendorContractEdit, endpoint.Act(contract, s.EndContract)),
		route("POST", "/vendor-contracts/{contractId}/file", authorization.VendorContractEdit, s.attachContract(contract)),
		route("GET", "/vendor-contracts/{contractId}/file", authorization.VendorContractView, s.fetchContract(contract, authorization.VendorContractView)),

		route("GET", "/books/{bookId}/purchase-requisitions", authorization.RequisitionView, s.getRequisitions(book)),
		route("POST", "/books/{bookId}/purchase-requisitions", authorization.RequisitionCreate, endpoint.CreateOnce(book, s.AddRequisition)),
		route("GET", "/purchase-requisitions/{requisitionId}", authorization.RequisitionView, endpoint.Get(requisition, s.Requisition)),
		route("POST", "/purchase-requisitions/{requisitionId}/approve", authorization.RequisitionDecide, endpoint.Do(requisition, s.AcceptRequisition)),
		route("POST", "/purchase-requisitions/{requisitionId}/decline", authorization.RequisitionDecide, endpoint.Act(requisition, s.DeclineRequisition)),
		route("POST", "/purchase-requisitions/{requisitionId}/withdraw", authorization.RequisitionCreate, endpoint.Do(requisition, s.WithdrawRequisition)),
		route("POST", "/purchase-requisitions/{requisitionId}/quotation-requests", buy, endpoint.Create(requisition, s.AskForQuotations)),
		route("POST", "/quotation-requests/{quotationRequestId}/invitations", buy, endpoint.Act(asked, s.InviteMore)),
		route("POST", "/quotation-requests/{quotationRequestId}/close", buy, endpoint.Do(asked, s.CloseQuotations)),
		route("POST", "/quotation-requests/{quotationRequestId}/cancel", buy, endpoint.Do(asked, s.CancelQuotations)),
		route("POST", "/quotation-requests/{quotationRequestId}/quotations", buy, endpoint.Create(asked, s.EnterQuotation)),
		route("POST", "/quotations/{quotationId}/file", buy, s.attachQuotation(quotation, buy)),
		route("GET", "/quotations/{quotationId}/file", authorization.RequisitionView, s.fetchQuotation(quotation)),

		route("POST", "/purchase-requisitions/{requisitionId}/orders", buy, endpoint.CreateOnce(requisition, s.AddOrder)),
		route("GET", "/books/{bookId}/purchase-orders", seeOrder, s.getOrders(book)),
		route("GET", "/purchase-orders/{orderId}", seeOrder, endpoint.Get(order, s.Order)),
		route("POST", "/purchase-orders/{orderId}/approve", seeOrder, endpoint.Do(order, s.ApproveOrder)),
		route("POST", "/purchase-orders/{orderId}/decline", seeOrder, endpoint.Act(order, s.DeclineOrder)),
		route("POST", "/purchase-orders/{orderId}/withdraw", buy, endpoint.Do(order, s.WithdrawOrder)),
		route("POST", "/purchase-orders/{orderId}/cancel", buy, endpoint.Act(order, s.CancelOrder)),
		route("POST", "/purchase-orders/{orderId}/receipts", authorization.ReceiptRecord, endpoint.CreateOnce(order, s.Receive)),
		route("POST", "/purchase-orders/{orderId}/rating", authorization.ReceiptRecord, endpoint.Act(order, s.Rate)),

		route("GET", "/books/{bookId}/vendor-bills", view, s.getBills(book)),
		route("POST", "/books/{bookId}/vendor-bills", authorization.VendorBillRecord, endpoint.CreateOnce(book, s.AddBill)),
		route("GET", "/vendor-bills/{billId}", view, endpoint.Get(bill, s.Bill)),
		route("POST", "/vendor-bills/{billId}/file", authorization.VendorBillRecord, s.attachBill(bill, authorization.VendorBillRecord)),
		route("GET", "/vendor-bills/{billId}/file", view, s.fetchBill(bill, view)),
		route("POST", "/vendor-bills/{billId}/approve", view, endpoint.Act(bill, s.ApproveBill)),
		route("POST", "/vendor-bills/{billId}/decline", view, endpoint.Act(bill, s.DeclineBill)),
		route("POST", "/vendor-bills/{billId}/withdraw", authorization.VendorBillRecord, endpoint.Do(bill, s.WithdrawBill)),
		route("POST", "/vendor-bills/{billId}/cancel", authorization.VendorBillApprove, endpoint.Act(bill, s.CancelBill)),
		route("POST", "/vendor-bills/{billId}/payments", authorization.VendorBillPay, endpoint.CreateOnce(bill, s.Pay)),
		route("POST", "/vendor-payments/{paymentId}/undo", authorization.VendorBillPay, endpoint.Act(payment, s.UndoPayment)),

		// What a vendor sees of itself.
		route("GET", "/vendor-portal", seePortal, endpoint.Mine(s.Portal)),
		route("GET", "/vendor-portal/vendors/{vendorId}", seePortal, endpoint.Get(vendor, s.PortalVendor)),
		route("POST", "/vendor-portal/vendors/{vendorId}/documents", portal, endpoint.Create(vendor, s.AddDocument(portal))),
		route("POST", "/vendor-portal/documents/{documentId}/file", portal, s.attachDocument(doc, portal)),
		route("GET", "/vendor-portal/documents/{documentId}/file", seePortal, s.fetchDocument(doc, seePortal)),
		route("POST", "/vendor-portal/vendors/{vendorId}/bank-details", portal, endpoint.Create(vendor, s.AddBankDetails(portal))),
		route("POST", "/vendor-portal/bank-details/{bankDetailsId}/proof", portal, s.attachProof(bank, portal)),
		route("GET", "/vendor-portal/quotation-requests/{invitationId}", seePortal, endpoint.Get(invitation, s.Invitation)),
		route("PUT", "/vendor-portal/quotation-requests/{invitationId}/quotation", portal, endpoint.Change(invitation, s.Quote)),
		route("POST", "/vendor-portal/quotation-requests/{invitationId}/decline", portal, endpoint.Do(invitation, s.DeclineToQuote)),
		route("POST", "/vendor-portal/quotations/{quotationId}/file", portal, s.attachQuotation(quotation, portal)),
		route("GET", "/vendor-portal/orders/{orderId}", seePortal, endpoint.Get(order, s.PortalOrder)),
		route("POST", "/vendor-portal/orders/{orderId}/confirm", portal, endpoint.Do(order, s.ConfirmOrder)),
		route("GET", "/vendor-portal/contracts/{contractId}/file", seePortal, s.fetchContract(contract, seePortal)),
		route("POST", "/vendor-portal/vendors/{vendorId}/bills", portal, endpoint.CreateOnce(vendor, s.SendBill)),
		route("POST", "/vendor-portal/bills/{billId}/file", portal, s.attachBill(bill, portal)),
		route("GET", "/vendor-portal/bills/{billId}/file", seePortal, s.fetchBill(bill, seePortal)),
	}
}

// States that several kinds of record share.
const (
	waiting   = "waiting"
	approved  = "approved"
	declined  = "declined"
	withdrawn = "withdrawn"
	cancelled = "cancelled"
	ended     = "ended"
	received  = "received"
	blocked   = "blocked"
	fresh     = "new"
	active    = "active"
	open      = "open"
	closed    = "closed"
	requested = "requested"
	accepted  = "accepted"
	replaced  = "replaced"
)

// deed is what somebody wants to do with a record. View is what lets them know that the record exists; someone
// without it is told that there is none.
type deed struct {
	may, view, what string
	// lock makes changes to a book happen one after another.
	lock bool
	// owners are the logins that the record belongs to.
	owners []uuid.UUID
}

// enter reads the book that a record belongs to and checks the permission there.
func enter(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, bookID uuid.UUID, d deed) (dbgen.FinanceBook, error) {
	read := q.GetBook
	if d.lock {
		read = q.LockBook
	}
	b, err := read(ctx, bookID)
	if database.IsNoRows(err) || err == nil && p.SocietyID != uuid.Nil && p.SocietyID != b.SocietyID {
		return b, apperr.NotFound(d.what)
	}
	if err != nil {
		return b, err
	}
	at := accounting.At(b)
	at.Owners = d.owners
	if err = p.Require(d.may, at); errors.Is(err, apperr.Forbidden("")) && !p.Holds(d.view, at) {
		return b, apperr.NotFound(d.what)
	}
	return b, err
}

// inBook runs fn once the principal may use the permission in the book.
func (s *Service) inBook(ctx context.Context, p *authorization.Principal, id uuid.UUID, d deed, fn func(*dbgen.Queries, dbgen.FinanceBook) error) error {
	d.what = "book"
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		b, err := enter(ctx, q, p, id, d)
		if err != nil {
			return err
		}
		return fn(q, b)
	})
}

// moved reports a step that the record has already taken or can no longer take.
func moved(n int64, err error, message string) error {
	if err == nil && n == 0 {
		return apperr.Conflict("INVALID_TRANSITION", message)
	}
	return err
}

func ptr[T any](v T) *T { return &v }

func deref[T any](v *T) (out T) {
	if v != nil {
		out = *v
	}
	return out
}

// amount is a quantity times a price. Quantities have three digits after the point, so nothing is lost.
func amount(quantity float64, unitPrice int64) int64 {
	thousandths := big.NewInt(int64(math.Round(quantity * 1000)))
	whole := thousandths.Mul(thousandths, big.NewInt(unitPrice))
	whole.Add(whole, big.NewInt(500)).Quo(whole, big.NewInt(1000))
	if !whole.IsInt64() {
		return math.MaxInt64
	}
	return whole.Int64()
}

const maxQuantity = 1_000_000

func checkMoney(v *validate.Validator, field string, minor int64) {
	v.Check(minor >= 0, field, "Enter zero or more.")
	v.Check(minor <= accounting.MaxAmount, field, "This is too much.")
}

// sum adds amounts and stops at what is too much for any purchase.
func sum(amounts ...int64) (total int64) {
	for _, a := range amounts {
		if a > accounting.MaxAmount || total > accounting.MaxAmount {
			return accounting.MaxAmount + 1
		}
		total += a
	}
	return total
}

// tell addresses those who hold a permission where the book belongs.
func tell(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, permission string, except uuid.UUID, a notification.Announcement) error {
	a.SocietyID, a.Topic, a.Permission, a.ClubID, a.AccountWide, a.Except = b.SocietyID, notification.Purchasing, permission, b.ClubID, b.ClubID == nil, except
	return notification.Announce(ctx, q, b.TenantID, a)
}

func tellPerson(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, person, except uuid.UUID, a notification.Announcement) error {
	if person == except {
		return nil
	}
	a.SocietyID, a.Topic, a.UserID = b.SocietyID, notification.Purchasing, &person
	return notification.Announce(ctx, q, b.TenantID, a)
}

// tellVendor addresses everyone who has a login for the vendor. The title begins with who is buying.
func tellVendor(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, vendorID, except uuid.UUID, a notification.Announcement) error {
	logins, err := q.VendorLogins(ctx, vendorID)
	if err != nil || len(logins) == 0 {
		return err
	}
	name, err := q.NameOfBook(ctx, b.ID)
	if err != nil {
		return err
	}
	a.Title = name + ": " + a.Title
	for _, login := range logins {
		if err := tellPerson(ctx, q, b, login, except, a); err != nil {
			return err
		}
	}
	return nil
}

// Rules are the limits that a society or club sets for itself.
type Rules struct {
	// Up to OneApprovalMinor one person approves, up to TwoApprovalsMinor two do, and above that it takes a
	// resolution as well.
	OneApprovalMinor     int64 `json:"one_approval_minor"`
	TwoApprovalsMinor    int64 `json:"two_approvals_minor"`
	QuotationsAboveMinor int64 `json:"quotations_above_minor"`
	QuotationsNeeded     int16 `json:"quotations_needed"`
	Version              int32 `json:"version"`
}

func rulesOf(r dbgen.ProcurementRule) Rules {
	return Rules{r.OneApprovalMinor, r.TwoApprovalsMinor, r.QuotationsAboveMinor, r.QuotationsNeeded, r.Version}
}

func (s *Service) SetRules(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in Rules) error {
	return s.inBook(ctx, p, bookID, deed{may: authorization.PurchasingManage, view: authorization.RequisitionView, lock: true}, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		var v validate.Validator
		checkMoney(&v, "one_approval_minor", in.OneApprovalMinor)
		checkMoney(&v, "two_approvals_minor", in.TwoApprovalsMinor)
		checkMoney(&v, "quotations_above_minor", in.QuotationsAboveMinor)
		v.Check(in.TwoApprovalsMinor >= in.OneApprovalMinor, "two_approvals_minor", "This cannot be less than the limit for one approval.")
		v.Check(in.QuotationsNeeded >= 2 && in.QuotationsNeeded <= 10, "quotations_needed", "Choose a number from 2 to 10.")
		if err := v.Err(); err != nil {
			return err
		}
		old, err := q.PurchasingRules(ctx, bookID)
		if err != nil {
			return err
		}
		if old.Version != in.Version {
			return apperr.StaleVersion()
		}
		if _, err := q.SetPurchasingRules(ctx, dbgen.SetPurchasingRulesParams{
			BookID: b.ID, TenantID: b.TenantID, SocietyID: b.SocietyID, OneApprovalMinor: in.OneApprovalMinor, TwoApprovalsMinor: in.TwoApprovalsMinor,
			QuotationsAboveMinor: in.QuotationsAboveMinor, QuotationsNeeded: in.QuotationsNeeded, Version: in.Version,
		}); database.IsNoRows(err) {
			return apperr.StaleVersion()
		} else if err != nil {
			return err
		}
		// Whoever prepares orders may also hold this permission, so those who approve hear of it.
		for _, permission := range []string{authorization.OrderApprove, authorization.OrderConfirm} {
			if err := tell(ctx, q, b, permission, p.UserID, notification.Announcement{
				Title: "The limits for approving purchases were changed", Path: "/purchasing/settings", SubjectType: "book", SubjectID: b.ID,
			}); err != nil {
				return err
			}
		}
		return accounting.Record(ctx, q, p, b, "procurement.settings.update", "book", b.ID, b.Name, map[string]any{
			"one_approval_minor": in.OneApprovalMinor, "two_approvals_minor": in.TwoApprovalsMinor, "quotations_above_minor": in.QuotationsAboveMinor,
			"quotations_needed": in.QuotationsNeeded, "one_approval_before_minor": old.OneApprovalMinor, "two_approvals_before_minor": old.TwoApprovalsMinor,
			"quotations_above_before_minor": old.QuotationsAboveMinor, "quotations_needed_before": old.QuotationsNeeded,
		})
	})
}

// Place is where somebody can buy: the society, or one of its clubs.
type Place struct {
	BookID   uuid.UUID  `json:"book_id"`
	ClubID   *uuid.UUID `json:"club_id"`
	Name     string     `json:"name"`
	Currency string     `json:"currency"`
	Rules    Rules      `json:"rules"`
	// Can lists what the reader may do there.
	Can []string `json:"can"`
}

// here lists what a reader can hold in a place, for records of their own too.
var here = []string{
	authorization.VendorView, authorization.VendorManage, authorization.VendorApprove, authorization.VendorContractView, authorization.VendorContractEdit,
	authorization.RequisitionView, authorization.RequisitionCreate, authorization.RequisitionDecide, authorization.OrderView, authorization.OrderManage,
	authorization.OrderApprove, authorization.OrderConfirm, authorization.ReceiptRecord, authorization.VendorBillRecord, authorization.VendorBillApprove,
	authorization.VendorBillPay, authorization.PurchasingManage,
}

func can(p *authorization.Principal, b dbgen.FinanceBook) []string {
	at, out := accounting.At(b), []string{}
	at.Owners = []uuid.UUID{p.UserID}
	for _, permission := range here {
		if p.Holds(permission, at) {
			out = append(out, permission)
		}
	}
	return out
}

func (s *Service) Places(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []Place, err error) {
	if societyID != p.SocietyID {
		return nil, apperr.NotFound("society")
	}
	out = []Place{}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		rows, err := q.ListPurchasingBooks(ctx, societyID)
		for _, r := range rows {
			b := dbgen.FinanceBook{ID: r.ID, TenantID: r.TenantID, SocietyID: r.SocietyID, ClubID: r.ClubID}
			if mine := can(p, b); len(mine) > 0 {
				out = append(out, Place{r.ID, r.ClubID, r.Name, r.Currency, rulesOf(r.ProcurementRule), mine})
			}
		}
		return err
	})
	return out, err
}

type Choice struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type PartChoice struct {
	Choice
	Unit   string  `json:"unit"`
	OnHand float64 `json:"on_hand"`
}

// Options is what forms about buying offer to choose from.
type Options struct {
	Accounts    []Choice     `json:"accounts"`
	Parts       []PartChoice `json:"parts"`
	Vendors     []Choice     `json:"vendors"`
	Resolutions []Choice     `json:"resolutions"`
}

func (s *Service) Options(ctx context.Context, p *authorization.Principal, bookID uuid.UUID) (out Options, err error) {
	out = Options{Vendors: []Choice{}, Resolutions: []Choice{}, Parts: []PartChoice{}}
	view := deed{may: authorization.RequisitionView, view: authorization.RequisitionView, owners: []uuid.UUID{p.UserID}}
	err = s.inBook(ctx, p, bookID, view, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		accounts, err := q.ListSpendingAccounts(ctx, bookID)
		if err != nil {
			return err
		}
		out.Accounts = httpx.Convert(accounts, func(a dbgen.ListSpendingAccountsRow) Choice { return Choice{a.ID, a.Code + " " + a.Name} })
		parts, err := q.ListSpareParts(ctx, dbgen.ListSparePartsParams{SocietyID: b.SocietyID, ClubID: b.ClubID})
		if err != nil {
			return err
		}
		for _, part := range parts {
			if part.Status == active {
				out.Parts = append(out.Parts, PartChoice{Choice{part.ID, part.Name}, part.Unit, part.OnHand})
			}
		}
		if p.Holds(authorization.VendorView, accounting.At(b)) {
			vendors, err := q.ListVendorChoices(ctx, bookID)
			if err != nil {
				return err
			}
			out.Vendors = httpx.Convert(vendors, func(v dbgen.ListVendorChoicesRow) Choice { return Choice{v.ID, v.Name} })
			passed, err := q.ListPassedResolutions(ctx, b.SocietyID)
			if err != nil {
				return err
			}
			out.Resolutions = httpx.Convert(passed, func(r dbgen.ListPassedResolutionsRow) Choice { return Choice{r.ID, resolutionName(r.Number, r.Title)} })
		}
		return nil
	})
	return out, err
}

// Budget is how an account stands in the current financial year.
type Budget struct {
	Year string `json:"year"`
	// BudgetMinor is null when nobody set a budget for the account.
	BudgetMinor   *int64 `json:"budget_minor"`
	SpentMinor    int64  `json:"spent_minor"`
	PromisedMinor int64  `json:"promised_minor"`
	// OverMinor is by how much this purchase goes over the budget.
	OverMinor int64 `json:"over_minor"`
}

// budget compares an amount with what is left of the budget. An order that is approved counts already, so it is
// left out of what is promised.
func budget(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, accountID uuid.UUID, minor int64, order *uuid.UUID) (*Budget, error) {
	today, err := accounting.Today(ctx, q, b.SocietyID)
	if err != nil {
		return nil, err
	}
	r, err := q.BudgetOf(ctx, dbgen.BudgetOfParams{AccountID: accountID, ExceptOrder: order, BookID: b.ID, Day: today})
	if database.IsNoRows(err) {
		return nil, nil //nolint:nilnil // A book without a year for today has no budget to compare with.
	}
	if err != nil {
		return nil, err
	}
	out := &Budget{r.YearName, r.BudgetMinor, r.SpentMinor, r.PromisedMinor, 0}
	if r.BudgetMinor != nil {
		out.OverMinor = max(r.SpentMinor+r.PromisedMinor+minor-*r.BudgetMinor, 0)
	}
	return out, nil
}

// zone is the time zone of the society.
func zone(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook) (*time.Location, error) {
	society, err := q.GetSociety(ctx, b.SocietyID)
	if err != nil {
		return nil, err
	}
	return time.LoadLocation(society.Timezone)
}

func dayName(d pgtype.Date) string { return d.Time.Format("2 January 2006") }
