package procurement

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/approval"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

type BillListItem struct {
	ID           uuid.UUID   `json:"id"`
	VendorNumber string      `json:"vendor_number"`
	Description  string      `json:"description"`
	VendorName   string      `json:"vendor_name"`
	BilledOn     pgtype.Date `json:"billed_on"`
	DueOn        pgtype.Date `json:"due_on"`
	TotalMinor   int64       `json:"total_minor"`
	PaidMinor    int64       `json:"paid_minor"`
	Status       string      `json:"status"`
	CreatedAt    time.Time   `json:"created_at"`
}

// idFrom reads an ID that narrows a list.
func idFrom(r *http.Request, name string) (*uuid.UUID, error) {
	text := r.URL.Query().Get(name)
	if text == "" {
		return nil, nil //nolint:nilnil // The list is not narrowed.
	}
	id, err := uuid.Parse(text)
	if err != nil {
		return nil, apperr.BadRequest("This is not an ID: " + name + ".")
	}
	return &id, nil
}

func (s *Service) getBills(rec endpoint.Record) httpx.HandlerFunc {
	return paged(rec, func(ctx context.Context, p *authorization.Principal, id uuid.UUID, r *http.Request, c httpx.Cursor) (page httpx.PageOf[BillListItem], err error) {
		in := dbgen.ListVendorBillsParams{BookID: id, OpenOnly: r.URL.Query().Get("open") == "true", BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()}
		for name, to := range map[string]**uuid.UUID{"vendor_id": &in.VendorID, "order_id": &in.OrderID, "contract_id": &in.ContractID} {
			if *to, err = idFrom(r, name); err != nil {
				return page, err
			}
		}
		err = s.inBook(ctx, p, id, deed{may: authorization.VendorView, view: authorization.VendorView}, func(q *dbgen.Queries, _ dbgen.FinanceBook) error {
			page, err = bills(ctx, q, in, c)
			return err
		})
		return page, err
	})
}

func bills(ctx context.Context, q *dbgen.Queries, in dbgen.ListVendorBillsParams, c httpx.Cursor) (httpx.PageOf[BillListItem], error) {
	rows, err := q.ListVendorBills(ctx, in)
	return httpx.NewPage(rows, c,
		func(r dbgen.ListVendorBillsRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
		func(r dbgen.ListVendorBillsRow) BillListItem { return BillListItem(r) }), err
}

type NewBill struct {
	VendorID   uuid.UUID  `json:"vendor_id"`
	OrderID    *uuid.UUID `json:"order_id"`
	ContractID *uuid.UUID `json:"contract_id"`
	// VendorNumber is the number that the vendor gave it.
	VendorNumber string      `json:"vendor_number"`
	Description  string      `json:"description"`
	BilledOn     pgtype.Date `json:"billed_on"`
	DueOn        pgtype.Date `json:"due_on"`
	// AccountID is only for a bill without an order or contract, which bring their own.
	AccountID    *uuid.UUID `json:"account_id"`
	TotalMinor   int64      `json:"total_minor"`
	ResolutionID *uuid.UUID `json:"resolution_id"`
}

func billPath(id uuid.UUID) string { return "/purchasing/bills/" + id.String() }

func billName(i dbgen.ProcurementVendorInvoice, vendor string) string {
	return fmt.Sprintf("Bill %s of %s", i.VendorNumber, vendor)
}

// billing is the approval of a bill. With an order or a contract the spending was approved before, so one person
// is enough. Without, the bill takes as many people as an order would.
func billing(ctx context.Context, q *dbgen.Queries, i dbgen.ProcurementVendorInvoice, vendor string) (chain, error) {
	barred, err := q.VendorLogins(ctx, i.VendorID)
	return chain{
		kind: approval.VendorBill, id: i.ID, summary: billName(i, vendor), path: billPath(i.ID), first: authorization.VendorBillApprove, needed: i.ApprovalsNeeded, barred: barred,
	}, err
}

func (s *Service) AddBill(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in NewBill, key string) (id uuid.UUID, err error) {
	err = s.inBook(ctx, p, bookID, deed{may: authorization.VendorBillRecord, view: authorization.VendorView, lock: true}, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		id, err = accounting.Once(ctx, q, p, "procurement.bill.create", key, in, func() (uuid.UUID, error) { return addBill(ctx, q, p, b, in, false) })
		return err
	})
	return id, err
}

// SendBill is AddBill for the vendor itself, who can only bill for an order or a contract.
func (s *Service) SendBill(ctx context.Context, p *authorization.Principal, vendorID uuid.UUID, in NewBill, key string) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		_, b, err := loadVendor(ctx, q, p, vendorID, authorization.PortalUse, true)
		if err != nil {
			return err
		}
		in.VendorID, in.AccountID, in.ResolutionID = vendorID, nil, nil
		if in.OrderID == nil && in.ContractID == nil {
			return accounting.Field("order_id", "Choose the order or contract that this bill is for.")
		}
		id, err = accounting.Once(ctx, q, p, "procurement.bill.send", key, in, func() (uuid.UUID, error) { return addBill(ctx, q, p, b, in, true) })
		return err
	})
	return id, err
}

func addBill(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, in NewBill, byVendor bool) (id uuid.UUID, err error) {
	today, err := accounting.Today(ctx, q, b.SocietyID)
	if err != nil {
		return id, err
	}
	in.VendorNumber, in.Description = strings.TrimSpace(in.VendorNumber), strings.TrimSpace(in.Description)
	var v validate.Validator
	v.Text("vendor_number", in.VendorNumber, 40)
	v.Text("description", in.Description, 200)
	accounting.NotInFuture(&v, "billed_on", in.BilledOn, today)
	v.Date("due_on", in.DueOn)
	v.Check(!in.BilledOn.Valid || !in.DueOn.Valid || !in.DueOn.Time.Before(in.BilledOn.Time), "due_on", "Choose a day that is not before the date of the bill.")
	v.Check(in.TotalMinor > 0, "total_minor", "Enter more than zero.")
	checkMoney(&v, "total_minor", in.TotalMinor)
	v.Check(in.OrderID == nil || in.ContractID == nil, "contract_id", "Choose an order or a contract, not both.")
	if err := v.Err(); err != nil {
		return id, err
	}
	vendor, err := chosenVendor(ctx, q, b, in.VendorID)
	if err != nil {
		return id, err
	}
	row := dbgen.CreateVendorBillParams{
		TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, VendorID: in.VendorID, OrderID: in.OrderID, ContractID: in.ContractID,
		VendorNumber: in.VendorNumber, Description: in.Description, BilledOn: in.BilledOn, DueOn: in.DueOn, TotalMinor: in.TotalMinor,
		ByVendor: byVendor, ApprovalsNeeded: 1, CreatedBy: p.UserID,
	}
	switch {
	case in.OrderID != nil || in.ContractID != nil:
		limit := int64(0)
		if row.AccountID, limit, err = billedFor(ctx, q, in); err != nil {
			return id, err
		}
		before, err := q.BilledElsewhere(ctx, dbgen.BilledElsewhereParams{OrderID: in.OrderID, ContractID: in.ContractID, Statuses: []string{waiting, approved}})
		if err != nil {
			return id, err
		}
		if before+in.TotalMinor > limit {
			return id, accounting.Field("total_minor", "Together with the other bills this is more than was agreed.")
		}
	case in.AccountID == nil:
		return id, accounting.Field("account_id", "Choose what this is for.")
	default:
		if err := spendingAccount(ctx, q, b, *in.AccountID); err != nil {
			return id, err
		}
		row.AccountID, row.ResolutionID = *in.AccountID, in.ResolutionID
		if row.ApprovalsNeeded, err = approvalsFor(ctx, q, b, in.TotalMinor, in.ResolutionID); err != nil {
			return id, err
		}
	}
	i, err := q.CreateVendorBill(ctx, row)
	if database.IsUniqueViolation(err) {
		return id, accounting.Field("vendor_number", "There is already a bill with this number from this vendor.")
	}
	if err != nil {
		return id, err
	}
	steps, err := billing(ctx, q, i, vendor.Name)
	if err != nil {
		return id, err
	}
	if err := steps.open(ctx, q, p, b); err != nil {
		return id, err
	}
	return i.ID, accounting.Record(ctx, q, p, b, "procurement.bill.create", "vendor_bill", i.ID, billName(i, vendor.Name), map[string]any{
		"total_minor": in.TotalMinor, "by_vendor": byVendor, "approvals_needed": row.ApprovalsNeeded,
	})
}

// billedFor finds the order or contract of a bill, its account, and how much it allows.
func billedFor(ctx context.Context, q *dbgen.Queries, in NewBill) (account uuid.UUID, limit int64, err error) {
	if in.OrderID != nil {
		o, err := q.GetPurchaseOrder(ctx, *in.OrderID)
		if database.IsNoRows(err) || err == nil && (o.ProcurementPurchaseOrder.VendorID != in.VendorID ||
			o.ProcurementPurchaseOrder.Status != approved && o.ProcurementPurchaseOrder.Status != received) {
			return account, 0, accounting.Field("order_id", "Choose an order that was placed with this vendor.")
		}
		return o.ProcurementPurchaseOrder.AccountID, o.ProcurementPurchaseOrder.TotalMinor, err
	}
	c, err := q.GetVendorContract(ctx, *in.ContractID)
	if database.IsNoRows(err) || err == nil && (c.ProcurementContract.VendorID != in.VendorID ||
		c.ProcurementContract.Status != approved && c.ProcurementContract.Status != ended) {
		return account, 0, accounting.Field("contract_id", "Choose a contract with this vendor.")
	}
	return c.ProcurementContract.AccountID, c.ProcurementContract.ValueMinor, err
}

type Payment struct {
	ID          uuid.UUID   `json:"id"`
	Kind        string      `json:"kind"`
	PaidOn      pgtype.Date `json:"paid_on"`
	AmountMinor int64       `json:"amount_minor"`
	// WithheldMinor is the part that went to the tax office.
	WithheldMinor int64   `json:"withheld_minor"`
	Method        string  `json:"method"`
	Reference     *string `json:"reference"`
	Reason        *string `json:"reason"`
	MoneyAccount  string  `json:"money_account"`
	// BankEnding is the end of the account number that a transfer went to.
	BankEnding *string `json:"bank_ending"`
	RecordedBy *string `json:"recorded_by"`
	Undone     bool    `json:"undone"`
	// ByYou keeps the reader from undoing their own entry.
	ByYou bool `json:"by_you"`
}

type Bill struct {
	ID             uuid.UUID   `json:"id"`
	BookID         uuid.UUID   `json:"book_id"`
	Currency       string      `json:"currency"`
	VendorID       uuid.UUID   `json:"vendor_id"`
	VendorName     string      `json:"vendor_name"`
	VendorNumber   string      `json:"vendor_number"`
	Description    string      `json:"description"`
	OrderID        *uuid.UUID  `json:"order_id"`
	OrderNumber    *int32      `json:"order_number"`
	ContractID     *uuid.UUID  `json:"contract_id"`
	ContractNumber *int32      `json:"contract_number"`
	BilledOn       pgtype.Date `json:"billed_on"`
	DueOn          pgtype.Date `json:"due_on"`
	AccountName    string      `json:"account_name"`
	TotalMinor     int64       `json:"total_minor"`
	PaidMinor      int64       `json:"paid_minor"`
	FileName       *string     `json:"file_name"`
	ByVendor       bool        `json:"by_vendor"`
	Resolution     *string     `json:"resolution"`
	// MismatchMinor is by how much the bills go above what has arrived. Approving it then needs a reason.
	MismatchMinor  int64       `json:"mismatch_minor"`
	MismatchReason *string     `json:"mismatch_reason"`
	Status         string      `json:"status"`
	Reason         *string     `json:"reason"`
	CreatedBy      *string     `json:"created_by"`
	CreatedByYou   bool        `json:"created_by_you"`
	Payments       []Payment   `json:"payments"`
	BankDetails    *BankTarget `json:"bank_details"`
	// BankWaiting means that new bank details wait for approval, so nothing is paid.
	BankWaiting bool       `json:"bank_waiting"`
	EntryID     *uuid.UUID `json:"entry_id"`
	Budget      *Budget    `json:"budget"`
	Approval    Approval   `json:"approval"`
	Can         []string   `json:"can"`
}

// BankTarget is where a transfer to the vendor goes.
type BankTarget struct {
	Holder   string `json:"holder"`
	BankName string `json:"bank_name"`
	BankCode string `json:"bank_code"`
	Ending   string `json:"ending"`
}

func loadBill(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string, lock bool) (r dbgen.GetVendorBillRow, b dbgen.FinanceBook, err error) {
	if r, err = q.GetVendorBill(ctx, id); accounting.Found(err, "bill") != nil {
		return r, b, accounting.Found(err, "bill")
	}
	d := deed{may: permission, view: authorization.VendorView, what: "bill", lock: lock}
	if permission == authorization.PortalView || permission == authorization.PortalUse {
		d.view = authorization.PortalView
		if d.owners, err = q.VendorLogins(ctx, r.ProcurementVendorInvoice.VendorID); err != nil {
			return r, b, err
		}
	}
	if b, err = enter(ctx, q, p, r.ProcurementVendorInvoice.BookID, d); err != nil || !lock {
		return r, b, err
	}
	r, err = q.GetVendorBill(ctx, id)
	return r, b, err
}

// mismatch is by how much the bills for an order go above what has arrived.
func mismatch(ctx context.Context, q *dbgen.Queries, i dbgen.ProcurementVendorInvoice) (int64, error) {
	if i.OrderID == nil {
		return 0, nil
	}
	o, err := q.GetPurchaseOrder(ctx, *i.OrderID)
	if err != nil {
		return 0, err
	}
	items, err := orderItems(ctx, q, *i.OrderID)
	if err != nil {
		return 0, err
	}
	before, err := q.BilledElsewhere(ctx, dbgen.BilledElsewhereParams{ExceptID: i.ID, OrderID: i.OrderID, Statuses: []string{approved}})
	return max(before+i.TotalMinor-receivedValue(o.ProcurementPurchaseOrder, items), 0), err
}

// bankOf reads where a vendor is paid, and whether that is about to change.
func bankOf(ctx context.Context, q *dbgen.Queries, vendorID uuid.UUID) (now *dbgen.ProcurementVendorBankDetail, changing bool, err error) {
	d, err := q.BankDetailsOfVendor(ctx, dbgen.BankDetailsOfVendorParams{VendorID: vendorID, Status: approved})
	if err == nil {
		now = &d
	} else if !database.IsNoRows(err) {
		return nil, false, err
	}
	_, err = q.BankDetailsOfVendor(ctx, dbgen.BankDetailsOfVendorParams{VendorID: vendorID, Status: waiting})
	if database.IsNoRows(err) {
		return now, false, nil
	}
	return now, err == nil, err
}

func (s *Service) Bill(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Bill, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadBill(ctx, q, p, id, authorization.VendorView, false)
		if err != nil {
			return err
		}
		i := r.ProcurementVendorInvoice
		payments, err := q.ListVendorPayments(ctx, id)
		if err != nil {
			return err
		}
		out = Bill{
			ID: i.ID, BookID: b.ID, Currency: b.Currency, VendorID: i.VendorID, VendorName: r.VendorName, VendorNumber: i.VendorNumber, Description: i.Description,
			OrderID: i.OrderID, OrderNumber: r.OrderNumber, ContractID: i.ContractID, ContractNumber: r.ContractNumber, BilledOn: i.BilledOn, DueOn: i.DueOn,
			AccountName: r.AccountName, TotalMinor: i.TotalMinor, PaidMinor: i.PaidMinor, FileName: r.FileName, ByVendor: i.ByVendor,
			Resolution: resolutionOf(r.ResolutionNumber, r.ResolutionTitle), MismatchReason: i.MismatchReason, Status: i.Status, Reason: i.Reason,
			CreatedBy: r.CreatedByName, CreatedByYou: i.CreatedBy == p.UserID, Can: can(p, b),
			Payments: httpx.Convert(payments, func(y dbgen.ListVendorPaymentsRow) Payment {
				return Payment{y.ID, y.Kind, y.PaidOn, y.AmountMinor, y.WithheldMinor, y.Method, y.Reference, y.Reason, y.MoneyAccountName, y.BankEnding, y.CreatedByName, y.Undone, y.CreatedBy == p.UserID}
			}),
		}
		steps, err := billing(ctx, q, i, r.VendorName)
		if err != nil {
			return err
		}
		if out.Approval, err = steps.state(ctx, q, p, b, i.Status == waiting); err != nil {
			return err
		}
		if i.Status == waiting {
			if out.MismatchMinor, err = mismatch(ctx, q, i); err != nil {
				return err
			}
			if i.OrderID == nil {
				if out.Budget, err = budget(ctx, q, b, i.AccountID, i.TotalMinor, nil); err != nil {
					return err
				}
			}
		}
		entry, err := q.JournalOfSource(ctx, dbgen.JournalOfSourceParams{SourceType: accounting.FromVendorBill, SourceID: &id})
		if err == nil {
			out.EntryID = &entry
		} else if !database.IsNoRows(err) {
			return err
		}
		if i.Status == approved && i.PaidMinor < i.TotalMinor {
			var d *dbgen.ProcurementVendorBankDetail
			if d, out.BankWaiting, err = bankOf(ctx, q, i.VendorID); err != nil {
				return err
			}
			if d != nil {
				out.BankDetails = &BankTarget{d.Holder, d.BankName, d.BankCode, d.Ending}
			}
		}
		return nil
	})
	return out, err
}

func (s *Service) changeBill(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.FinanceBook, dbgen.GetVendorBillRow) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadBill(ctx, q, p, id, permission, true)
		if err != nil {
			return err
		}
		return fn(q, b, r)
	})
}

func moveBill(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, r dbgen.GetVendorBillRow, action, status string, reason, mismatchReason *string, meta map[string]any) error {
	i := r.ProcurementVendorInvoice
	n, err := q.MoveVendorBill(ctx, dbgen.MoveVendorBillParams{Status: status, Reason: reason, MismatchReason: mismatchReason, ID: i.ID, FromStatus: i.Status})
	if err := moved(n, err, "This bill has changed. Load the page again."); err != nil {
		return err
	}
	return accounting.Record(ctx, q, p, b, "procurement.bill."+action, "vendor_bill", i.ID, billName(i, r.VendorName), meta)
}

type BillApproval struct {
	MismatchReason *string `json:"mismatch_reason"`
}

// ApproveBill puts the bill into the books after the last step. It compares it with the order and with what has
// arrived.
func (s *Service) ApproveBill(ctx context.Context, p *authorization.Principal, id uuid.UUID, in BillApproval) error {
	return s.changeBill(ctx, p, id, authorization.VendorView, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetVendorBillRow) error {
		i := r.ProcurementVendorInvoice
		steps, err := billing(ctx, q, i, r.VendorName)
		if err != nil {
			return err
		}
		done, err := steps.approve(ctx, q, p, b)
		if err != nil {
			return err
		}
		if i.FileID == nil {
			return apperr.Conflict("NO_FILE", "Add the bill itself first, as a photo or a PDF.")
		}
		if !done {
			return accounting.Record(ctx, q, p, b, "procurement.bill.first_approval", "vendor_bill", id, billName(i, r.VendorName), nil)
		}
		if _, err := chosenVendor(ctx, q, b, i.VendorID); err != nil {
			return apperr.Conflict("VENDOR_NOT_APPROVED", "The vendor is not approved, or was blocked.")
		}
		in.MismatchReason = validate.Clean(in.MismatchReason)
		more, err := mismatch(ctx, q, i)
		if err != nil {
			return err
		}
		if more == 0 {
			in.MismatchReason = nil
		} else if in.MismatchReason == nil {
			return accounting.Field("mismatch_reason", "The bill is higher than what has arrived. Write down why you approve it.")
		}
		var v validate.Validator
		v.Optional("mismatch_reason", in.MismatchReason, 500)
		if err := v.Err(); err != nil {
			return err
		}
		owed, err := q.AccountFor(ctx, dbgen.AccountForParams{BookID: b.ID, Purpose: ptr(accounting.Vendors)})
		if err != nil {
			return err
		}
		// A bill from a month that is closed counts in the month in which it was approved.
		day := i.BilledOn
		if isOpen, err := q.DayIsOpen(ctx, dbgen.DayIsOpenParams{BookID: b.ID, Day: day}); err != nil {
			return err
		} else if !isOpen {
			if day, err = accounting.Today(ctx, q, b.SocietyID); err != nil {
				return err
			}
		}
		if _, err := accounting.Post(ctx, q, b, accounting.Entry{
			On: day, Source: accounting.FromVendorBill, SourceID: id, Narration: billName(i, r.VendorName) + ": " + i.Description, By: p.UserID,
			Lines: []accounting.Line{accounting.Debit(i.AccountID, i.TotalMinor), accounting.CreditTo(owed, i.TotalMinor)},
		}); err != nil {
			return err
		}
		if err := tellVendor(ctx, q, b, i.VendorID, p.UserID, forVendor("Your bill "+i.VendorNumber+" was approved", "/vendor", "vendor_bill", id)); err != nil {
			return err
		}
		if err := watchPayment(ctx, q, b, i); err != nil {
			return err
		}
		return moveBill(ctx, q, p, b, r, "approve", approved, nil, in.MismatchReason, map[string]any{"total_minor": i.TotalMinor, "above_received_minor": more})
	})
}

func (s *Service) DeclineBill(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.changeBill(ctx, p, id, authorization.VendorView, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetVendorBillRow) error {
		if err := in.Check(); err != nil {
			return err
		}
		i := r.ProcurementVendorInvoice
		steps, err := billing(ctx, q, i, r.VendorName)
		if err != nil {
			return err
		}
		if err := steps.decline(ctx, q, p, b, in.Reason); err != nil {
			return err
		}
		if err := tellVendor(ctx, q, b, i.VendorID, p.UserID, forVendor("Your bill "+i.VendorNumber+" was not approved", "/vendor", "vendor_bill", id)); err != nil {
			return err
		}
		return moveBill(ctx, q, p, b, r, "decline", declined, &in.Reason, nil, nil)
	})
}

func (s *Service) WithdrawBill(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeBill(ctx, p, id, authorization.VendorBillRecord, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetVendorBillRow) error {
		steps, err := billing(ctx, q, r.ProcurementVendorInvoice, r.VendorName)
		if err != nil {
			return err
		}
		if err := steps.withdraw(ctx, q, p, b); err != nil {
			return err
		}
		return moveBill(ctx, q, p, b, r, "withdraw", withdrawn, nil, nil, nil)
	})
}

// CancelBill takes an approved bill out of the books again with a second entry. Nothing may be paid on it.
func (s *Service) CancelBill(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.changeBill(ctx, p, id, authorization.VendorBillApprove, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetVendorBillRow) error {
		if err := in.Check(); err != nil {
			return err
		}
		i := r.ProcurementVendorInvoice
		switch {
		case i.Status != approved:
			return apperr.Conflict("INVALID_TRANSITION", "Only a bill that was approved can be cancelled.")
		case i.PaidMinor > 0:
			return apperr.Conflict("BILL_PAID", "Something was paid on this bill. Undo the payment first.")
		case i.CreatedBy == p.UserID:
			return apperr.New(http.StatusForbidden, "SELF_APPROVAL", "Someone else has to cancel this bill, because you entered it.")
		}
		entry, err := q.JournalOfSource(ctx, dbgen.JournalOfSourceParams{SourceType: accounting.FromVendorBill, SourceID: &id})
		if err != nil {
			return err
		}
		if err := reverse(ctx, q, p, b, accounting.FromVendorBillCancelled, id, entry, billName(i, r.VendorName)+" cancelled"); err != nil {
			return err
		}
		return moveBill(ctx, q, p, b, r, "cancel", cancelled, &in.Reason, nil, map[string]any{"total_minor": i.TotalMinor, "reason": in.Reason})
	})
}

func reverse(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, source string, id, entry uuid.UUID, narration string) error {
	today, err := accounting.Today(ctx, q, b.SocietyID)
	if err != nil {
		return err
	}
	_, err = accounting.Post(ctx, q, b, accounting.Entry{On: today, Source: source, SourceID: id, Narration: narration, Reverses: &entry, By: p.UserID})
	return err
}

type NewPayment struct {
	PaidOn         pgtype.Date `json:"paid_on"`
	AmountMinor    int64       `json:"amount_minor"`
	Method         string      `json:"method"`
	Reference      *string     `json:"reference"`
	MoneyAccountID uuid.UUID   `json:"money_account_id"`
	// WithheldMinor is the part of the amount that goes to the tax office and not to the vendor. Which tax and
	// how much is up to the society and its adviser.
	WithheldMinor int64      `json:"withheld_minor"`
	WithheldTaxID *uuid.UUID `json:"withheld_tax_id"`
}

// Pay notes that money went to the vendor. Nothing is paid while the bank details are being changed.
func (s *Service) Pay(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewPayment, key string) (payment uuid.UUID, err error) {
	err = s.changeBill(ctx, p, id, authorization.VendorBillPay, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetVendorBillRow) error {
		payment, err = accounting.Once(ctx, q, p, "procurement.bill.pay", key, in, func() (uuid.UUID, error) { return pay(ctx, q, p, b, r, in) })
		return err
	})
	return payment, err
}

func pay(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, r dbgen.GetVendorBillRow, in NewPayment) (id uuid.UUID, err error) {
	i := r.ProcurementVendorInvoice
	if i.Status != approved {
		return id, apperr.Conflict("NOT_APPROVED", "Only a bill that was approved can be paid.")
	}
	today, err := accounting.Today(ctx, q, b.SocietyID)
	if err != nil {
		return id, err
	}
	var v validate.Validator
	in.Reference = accounting.MoneyMoved(&v, in.Method, in.Reference, in.AmountMinor)
	accounting.NotInFuture(&v, "paid_on", in.PaidOn, today)
	v.Check(in.AmountMinor <= i.TotalMinor-i.PaidMinor, "amount_minor", "This is more than is still owed.")
	v.Check(in.WithheldMinor >= 0 && in.WithheldMinor < max(in.AmountMinor, 1), "withheld_minor", "Enter less than the amount.")
	v.Check((in.WithheldMinor > 0) == (in.WithheldTaxID != nil), "withheld_tax_id", "Choose the tax and enter how much is withheld.")
	if err := v.Err(); err != nil {
		return id, err
	}
	var taxAccount uuid.UUID
	if in.WithheldTaxID != nil {
		t, err := q.GetTax(ctx, *in.WithheldTaxID)
		if err != nil && !database.IsNoRows(err) {
			return id, err
		}
		if err != nil || t.BookID != b.ID || t.Kind != "withheld" || t.Status != "active" {
			return id, accounting.Field("withheld_tax_id", "Choose a tax from the list.")
		}
		taxAccount = t.AccountID
	}
	money, err := accounting.UsableMoney(ctx, q, b.ID, in.MoneyAccountID)
	if err != nil {
		return id, err
	}
	bank, changing, err := bankOf(ctx, q, i.VendorID)
	if err != nil {
		return id, err
	}
	if changing {
		return id, apperr.Conflict("BANK_DETAILS_WAITING", "New bank details of this vendor wait for approval. Nothing is paid until somebody has decided about them.")
	}
	row := dbgen.AddVendorPaymentParams{
		TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, InvoiceID: i.ID, Kind: "payment", PaidOn: in.PaidOn, AmountMinor: in.AmountMinor,
		Method: in.Method, Reference: in.Reference, MoneyAccountID: in.MoneyAccountID, CreatedBy: p.UserID,
		WithheldMinor: in.WithheldMinor, WithheldTaxID: in.WithheldTaxID,
	}
	if in.Method == "transfer" {
		if bank == nil {
			return id, apperr.Conflict("NO_BANK_DETAILS", "This vendor has no approved bank details. Add them first, or pay in another way.")
		}
		row.BankDetailsID = &bank.ID
	}
	if id, err = q.AddVendorPayment(ctx, row); err != nil {
		return id, err
	}
	owed, err := q.AccountFor(ctx, dbgen.AccountForParams{BookID: b.ID, Purpose: ptr(accounting.Vendors)})
	if err != nil {
		return id, err
	}
	lines := []accounting.Line{accounting.Debit(owed, in.AmountMinor), accounting.CreditTo(money, in.AmountMinor-in.WithheldMinor)}
	if in.WithheldMinor > 0 {
		lines = append(lines, accounting.CreditTo(taxAccount, in.WithheldMinor))
	}
	if _, err := accounting.Post(ctx, q, b, accounting.Entry{
		On: in.PaidOn, Source: accounting.FromVendorPayment, SourceID: id, Narration: "Paid: " + billName(i, r.VendorName), By: p.UserID,
		Lines: lines,
	}); err != nil {
		return id, err
	}
	if err := tellVendor(ctx, q, b, i.VendorID, p.UserID, forVendor("Your bill "+i.VendorNumber+" was paid", "/vendor", "vendor_bill", i.ID)); err != nil {
		return id, err
	}
	return id, accounting.Record(ctx, q, p, b, "procurement.bill.pay", "vendor_bill", i.ID, billName(i, r.VendorName), map[string]any{
		"amount_minor": in.AmountMinor, "method": in.Method, "paid_on": in.PaidOn, "withheld_minor": in.WithheldMinor,
	})
}

// UndoPayment takes back a payment that was entered by mistake or came back. It takes somebody else than the
// person who entered it.
func (s *Service) UndoPayment(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		y, err := q.GetVendorPayment(ctx, id)
		if err := accounting.Found(err, "payment"); err != nil {
			return err
		}
		r, b, err := loadBill(ctx, q, p, y.InvoiceID, authorization.VendorBillPay, true)
		if err != nil {
			return err
		}
		if err := in.Check(); err != nil {
			return err
		}
		switch {
		case y.Kind != "payment":
			return apperr.Conflict("NOT_POSSIBLE", "Only a payment can be undone.")
		case y.CreatedBy == p.UserID:
			return apperr.New(http.StatusForbidden, "SELF_APPROVAL", "Someone else has to undo this payment, because you entered it.")
		}
		today, err := accounting.Today(ctx, q, b.SocietyID)
		if err != nil {
			return err
		}
		undo, err := q.AddVendorPayment(ctx, dbgen.AddVendorPaymentParams{
			TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, InvoiceID: y.InvoiceID, Kind: "undo", PaidOn: today, AmountMinor: y.AmountMinor,
			Method: y.Method, Reference: y.Reference, MoneyAccountID: y.MoneyAccountID, BankDetailsID: y.BankDetailsID, UndoesID: &id, Reason: &in.Reason, CreatedBy: p.UserID,
			WithheldMinor: y.WithheldMinor, WithheldTaxID: y.WithheldTaxID,
		})
		if database.IsUniqueViolation(err) {
			return apperr.Conflict("NOT_POSSIBLE", "This payment was undone already.")
		}
		if err != nil {
			return err
		}
		entry, err := q.JournalOfSource(ctx, dbgen.JournalOfSourceParams{SourceType: accounting.FromVendorPayment, SourceID: &id})
		if err != nil {
			return err
		}
		i := r.ProcurementVendorInvoice
		if err := reverse(ctx, q, p, b, accounting.FromVendorPayment, undo, entry, "Payment undone: "+billName(i, r.VendorName)); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "procurement.bill.undo_payment", "vendor_bill", i.ID, billName(i, r.VendorName), map[string]any{"amount_minor": y.AmountMinor, "reason": in.Reason})
	})
}

func (s *Service) attachBill(rec endpoint.Record, permission string) httpx.HandlerFunc {
	return s.files.Attach(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (uuid.UUID, error) {
		r, b, err := loadBill(ctx, q, p, id, permission, true)
		if err == nil && (r.ProcurementVendorInvoice.FileID != nil || r.ProcurementVendorInvoice.Status != waiting) {
			err = apperr.Conflict("FILE_EXISTS", "This bill has its file, or is decided already.")
		}
		return b.SocietyID, err
	}, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id, fileID uuid.UUID) error {
		r, b, err := loadBill(ctx, q, p, id, permission, true)
		if err != nil {
			return err
		}
		if err := q.SetVendorBillFile(ctx, dbgen.SetVendorBillFileParams{FileID: &fileID, ID: id}); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "procurement.bill.add_file", "vendor_bill", id, billName(r.ProcurementVendorInvoice, r.VendorName), map[string]any{"file_id": fileID})
	})
}

func (s *Service) fetchBill(rec endpoint.Record, permission string) httpx.HandlerFunc {
	return s.files.Fetch(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (*uuid.UUID, error) {
		r, _, err := loadBill(ctx, q, p, id, permission, false)
		return r.ProcurementVendorInvoice.FileID, err
	})
}
