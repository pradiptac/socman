package procurement

import (
	"context"
	"fmt"
	"strings"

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

type ContractListItem struct {
	ID          uuid.UUID   `json:"id"`
	Number      int32       `json:"number"`
	Title       string      `json:"title"`
	StartsOn    pgtype.Date `json:"starts_on"`
	EndsOn      pgtype.Date `json:"ends_on"`
	ValueMinor  int64       `json:"value_minor"`
	Status      string      `json:"status"`
	EndedOn     pgtype.Date `json:"ended_on"`
	VendorName  string      `json:"vendor_name"`
	VendorID    uuid.UUID   `json:"vendor_id"`
	Renewed     bool        `json:"renewed"`
	BilledMinor int64       `json:"billed_minor"`
}

func contracts(ctx context.Context, q *dbgen.Queries, in dbgen.ListVendorContractsParams) ([]ContractListItem, error) {
	rows, err := q.ListVendorContracts(ctx, in)
	return httpx.Convert(rows, func(r dbgen.ListVendorContractsRow) ContractListItem { return ContractListItem(r) }), err
}

func (s *Service) Contracts(ctx context.Context, p *authorization.Principal, bookID uuid.UUID) (out []ContractListItem, err error) {
	err = s.inBook(ctx, p, bookID, deed{may: authorization.VendorContractView, view: authorization.VendorContractView}, func(q *dbgen.Queries, _ dbgen.FinanceBook) (err error) {
		out, err = contracts(ctx, q, dbgen.ListVendorContractsParams{BookID: bookID})
		return err
	})
	return out, err
}

type NewContract struct {
	VendorID uuid.UUID   `json:"vendor_id"`
	Title    string      `json:"title"`
	Terms    *string     `json:"terms"`
	StartsOn pgtype.Date `json:"starts_on"`
	EndsOn   pgtype.Date `json:"ends_on"`
	// ValueMinor is what it may cost in all. Bills under the contract cannot go above it.
	ValueMinor   int64      `json:"value_minor"`
	AccountID    uuid.UUID  `json:"account_id"`
	ReminderDays int16      `json:"reminder_days"`
	RenewsID     *uuid.UUID `json:"renews_id"`
	ResolutionID *uuid.UUID `json:"resolution_id"`
}

func contractPath(id uuid.UUID) string { return "/purchasing/contracts/" + id.String() }

func contractName(c dbgen.ProcurementContract) string {
	return fmt.Sprintf("Contract %d: %s", c.Number, c.Title)
}

// signing is the approval of a contract. People who work for the vendor have no part in it.
func signing(ctx context.Context, q *dbgen.Queries, c dbgen.ProcurementContract) (chain, error) {
	barred, err := q.VendorLogins(ctx, c.VendorID)
	return chain{
		kind: approval.Contract, id: c.ID, summary: contractName(c), path: contractPath(c.ID), first: authorization.OrderApprove, needed: c.ApprovalsNeeded, barred: barred,
	}, err
}

// chosenVendor checks that a vendor chosen in a form belongs to the book and was approved.
func chosenVendor(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, id uuid.UUID) (dbgen.ProcurementVendor, error) {
	r, err := q.GetVendor(ctx, id)
	if err != nil && !database.IsNoRows(err) {
		return r.ProcurementVendor, err
	}
	if err != nil || r.ProcurementVendor.BookID != b.ID || r.ProcurementVendor.Status != approved {
		return r.ProcurementVendor, accounting.Field("vendor_id", "Choose a vendor that was approved.")
	}
	return r.ProcurementVendor, nil
}

// spendingAccount checks what something is bought for.
func spendingAccount(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, id uuid.UUID) error {
	a, err := accounting.Usable(ctx, q, b.ID, id, "account_id", "expense", "asset")
	if err == nil && a.Purpose != nil {
		err = accounting.Field("account_id", "Choose an account from the list.")
	}
	return err
}

func (s *Service) AddContract(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in NewContract, key string) (id uuid.UUID, err error) {
	err = s.inBook(ctx, p, bookID, deed{may: authorization.VendorContractEdit, view: authorization.VendorContractView, lock: true}, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		id, err = accounting.Once(ctx, q, p, "procurement.contract.create", key, in, func() (uuid.UUID, error) { return addContract(ctx, q, p, b, in) })
		return err
	})
	return id, err
}

func addContract(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, in NewContract) (id uuid.UUID, err error) {
	in.Title, in.Terms = strings.TrimSpace(in.Title), validate.Clean(in.Terms)
	var v validate.Validator
	v.Text("title", in.Title, 160)
	v.Optional("terms", in.Terms, 5000)
	v.Date("starts_on", in.StartsOn)
	v.Date("ends_on", in.EndsOn)
	v.Check(!in.StartsOn.Valid || !in.EndsOn.Valid || !in.EndsOn.Time.Before(in.StartsOn.Time), "ends_on", "Choose a day that is not before the start.")
	v.Check(in.ValueMinor > 0, "value_minor", "Enter more than zero.")
	checkMoney(&v, "value_minor", in.ValueMinor)
	v.Check(in.ReminderDays >= 1 && in.ReminderDays <= 365, "reminder_days", "Choose from 1 to 365 days.")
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
	if in.RenewsID != nil {
		old, err := q.GetVendorContract(ctx, *in.RenewsID)
		if database.IsNoRows(err) || err == nil && (old.ProcurementContract.BookID != b.ID || old.ProcurementContract.VendorID != in.VendorID) {
			return id, accounting.Field("renews_id", "Choose a contract with the same vendor.")
		}
		if err != nil {
			return id, err
		}
		if old.ProcurementContract.Status != approved && old.ProcurementContract.Status != ended || old.RenewedByID != nil {
			return id, apperr.Conflict("NOT_POSSIBLE", "This contract cannot be renewed, or was renewed already.")
		}
	}
	needed, err := approvalsFor(ctx, q, b, in.ValueMinor, in.ResolutionID)
	if err != nil {
		return id, err
	}
	number, err := accounting.Number(ctx, q, b, "contract", 1)
	if err != nil {
		return id, err
	}
	c, err := q.CreateVendorContract(ctx, dbgen.CreateVendorContractParams{
		TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, VendorID: in.VendorID, Number: number, Title: in.Title, Terms: in.Terms,
		StartsOn: in.StartsOn, EndsOn: in.EndsOn, ValueMinor: in.ValueMinor, AccountID: in.AccountID, ReminderDays: in.ReminderDays,
		RenewsID: in.RenewsID, ResolutionID: in.ResolutionID, ApprovalsNeeded: needed, CreatedBy: p.UserID,
	})
	if err != nil {
		return id, err
	}
	steps, err := signing(ctx, q, c)
	if err != nil {
		return id, err
	}
	if err := steps.open(ctx, q, p, b); err != nil {
		return id, err
	}
	return c.ID, accounting.Record(ctx, q, p, b, "procurement.contract.create", "contract", c.ID, contractName(c), map[string]any{
		"vendor": vendor.Name, "value_minor": in.ValueMinor, "approvals_needed": needed,
	})
}

type Contract struct {
	ID           uuid.UUID   `json:"id"`
	BookID       uuid.UUID   `json:"book_id"`
	Currency     string      `json:"currency"`
	Number       int32       `json:"number"`
	Title        string      `json:"title"`
	Terms        *string     `json:"terms"`
	VendorID     uuid.UUID   `json:"vendor_id"`
	VendorName   string      `json:"vendor_name"`
	StartsOn     pgtype.Date `json:"starts_on"`
	EndsOn       pgtype.Date `json:"ends_on"`
	ValueMinor   int64       `json:"value_minor"`
	BilledMinor  int64       `json:"billed_minor"`
	AccountID    uuid.UUID   `json:"account_id"`
	AccountName  string      `json:"account_name"`
	ReminderDays int16       `json:"reminder_days"`
	RenewsID     *uuid.UUID  `json:"renews_id"`
	RenewsNumber *int32      `json:"renews_number"`
	RenewedByID  *uuid.UUID  `json:"renewed_by_id"`
	Resolution   *string     `json:"resolution"`
	FileName     *string     `json:"file_name"`
	Status       string      `json:"status"`
	EndedOn      pgtype.Date `json:"ended_on"`
	Reason       *string     `json:"reason"`
	CreatedBy    *string     `json:"created_by"`
	Budget       *Budget     `json:"budget"`
	Approval     Approval    `json:"approval"`
	Can          []string    `json:"can"`
}

func loadContract(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string, lock bool) (r dbgen.GetVendorContractRow, b dbgen.FinanceBook, err error) {
	if r, err = q.GetVendorContract(ctx, id); accounting.Found(err, "contract") != nil {
		return r, b, accounting.Found(err, "contract")
	}
	d := deed{may: permission, view: authorization.VendorContractView, what: "contract", lock: lock}
	if permission == authorization.PortalView {
		d.view = permission
		if d.owners, err = q.VendorLogins(ctx, r.ProcurementContract.VendorID); err != nil {
			return r, b, err
		}
		if s := r.ProcurementContract.Status; s != approved && s != ended {
			return r, b, apperr.NotFound("contract")
		}
	}
	if b, err = enter(ctx, q, p, r.ProcurementContract.BookID, d); err != nil || !lock {
		return r, b, err
	}
	r, err = q.GetVendorContract(ctx, id)
	return r, b, err
}

func (s *Service) Contract(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Contract, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadContract(ctx, q, p, id, authorization.VendorContractView, false)
		if err != nil {
			return err
		}
		c := r.ProcurementContract
		out = Contract{
			c.ID, b.ID, b.Currency, c.Number, c.Title, c.Terms, c.VendorID, r.VendorName, c.StartsOn, c.EndsOn, c.ValueMinor, r.BilledMinor,
			c.AccountID, r.AccountName, c.ReminderDays, c.RenewsID, r.RenewsNumber, r.RenewedByID, resolutionOf(r.ResolutionNumber, r.ResolutionTitle),
			r.FileName, c.Status, c.EndedOn, c.Reason, r.CreatedByName, nil,
			Approval{},
			can(p, b),
		}
		steps, err := signing(ctx, q, c)
		if err != nil {
			return err
		}
		if out.Approval, err = steps.state(ctx, q, p, b, c.Status == waiting); err != nil {
			return err
		}
		out.Budget, err = budget(ctx, q, b, c.AccountID, c.ValueMinor, nil)
		return err
	})
	return out, err
}

// changeContract runs fn on a contract that is locked.
func (s *Service) changeContract(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.FinanceBook, dbgen.GetVendorContractRow, chain) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadContract(ctx, q, p, id, permission, true)
		if err != nil {
			return err
		}
		steps, err := signing(ctx, q, r.ProcurementContract)
		if err != nil {
			return err
		}
		return fn(q, b, r, steps)
	})
}

func moveContract(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, c dbgen.ProcurementContract, action string, to dbgen.MoveVendorContractParams, meta map[string]any) error {
	to.ID, to.FromStatus = c.ID, c.Status
	n, err := q.MoveVendorContract(ctx, to)
	if err := moved(n, err, "This contract has changed. Load the page again."); err != nil {
		return err
	}
	return accounting.Record(ctx, q, p, b, "procurement.contract."+action, "contract", c.ID, contractName(c), meta)
}

func (s *Service) ApproveContract(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeContract(ctx, p, id, authorization.VendorContractView, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetVendorContractRow, steps chain) error {
		c := r.ProcurementContract
		done, err := steps.approve(ctx, q, p, b)
		if err != nil {
			return err
		}
		if !done {
			return accounting.Record(ctx, q, p, b, "procurement.contract.first_approval", "contract", c.ID, contractName(c), nil)
		}
		if _, err := chosenVendor(ctx, q, b, c.VendorID); err != nil {
			return apperr.Conflict("VENDOR_NOT_APPROVED", "The vendor is not approved, or was blocked.")
		}
		if err := watchContract(ctx, q, b, c); err != nil {
			return err
		}
		if err := tellVendor(ctx, q, b, c.VendorID, p.UserID, forVendor("The contract was approved: "+c.Title, "/vendor", "contract", c.ID)); err != nil {
			return err
		}
		return moveContract(ctx, q, p, b, c, "approve", dbgen.MoveVendorContractParams{Status: approved}, map[string]any{"value_minor": c.ValueMinor})
	})
}

func (s *Service) DeclineContract(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.changeContract(ctx, p, id, authorization.VendorContractView, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetVendorContractRow, steps chain) error {
		if err := in.Check(); err != nil {
			return err
		}
		if err := steps.decline(ctx, q, p, b, in.Reason); err != nil {
			return err
		}
		return moveContract(ctx, q, p, b, r.ProcurementContract, "decline", dbgen.MoveVendorContractParams{Status: declined, Reason: &in.Reason}, nil)
	})
}

func (s *Service) WithdrawContract(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeContract(ctx, p, id, authorization.VendorContractEdit, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetVendorContractRow, steps chain) error {
		if err := steps.withdraw(ctx, q, p, b); err != nil {
			return err
		}
		return moveContract(ctx, q, p, b, r.ProcurementContract, "withdraw", dbgen.MoveVendorContractParams{Status: withdrawn}, nil)
	})
}

type ContractEnd struct {
	EndedOn pgtype.Date `json:"ended_on"`
	Reason  string      `json:"reason"`
}

// EndContract ends a contract before its time. Work done until then can still be billed.
func (s *Service) EndContract(ctx context.Context, p *authorization.Principal, id uuid.UUID, in ContractEnd) error {
	return s.changeContract(ctx, p, id, authorization.VendorContractEdit, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetVendorContractRow, _ chain) error {
		c := r.ProcurementContract
		in.Reason = strings.TrimSpace(in.Reason)
		var v validate.Validator
		v.Text("reason", in.Reason, 500)
		v.Date("ended_on", in.EndedOn)
		v.Check(!in.EndedOn.Valid || !in.EndedOn.Time.Before(c.StartsOn.Time) && !in.EndedOn.Time.After(c.EndsOn.Time), "ended_on", "Choose a day within the contract.")
		if err := v.Err(); err != nil {
			return err
		}
		if c.Status != approved {
			return apperr.Conflict("INVALID_TRANSITION", "Only a contract that was approved can be ended.")
		}
		return moveContract(ctx, q, p, b, c, "end", dbgen.MoveVendorContractParams{Status: ended, EndedOn: in.EndedOn, Reason: &in.Reason}, map[string]any{"reason": in.Reason, "ended_on": in.EndedOn})
	})
}

func (s *Service) attachContract(rec endpoint.Record) httpx.HandlerFunc {
	return s.files.Attach(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (uuid.UUID, error) {
		r, b, err := loadContract(ctx, q, p, id, authorization.VendorContractEdit, true)
		if err == nil && r.ProcurementContract.FileID != nil {
			err = apperr.Conflict("FILE_EXISTS", "This contract already has its file.")
		}
		return b.SocietyID, err
	}, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id, fileID uuid.UUID) error {
		r, b, err := loadContract(ctx, q, p, id, authorization.VendorContractEdit, true)
		if err != nil {
			return err
		}
		if err := q.SetVendorContractFile(ctx, dbgen.SetVendorContractFileParams{FileID: &fileID, ID: id}); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "procurement.contract.add_file", "contract", id, contractName(r.ProcurementContract), map[string]any{"file_id": fileID})
	})
}

func (s *Service) fetchContract(rec endpoint.Record, permission string) httpx.HandlerFunc {
	return s.files.Fetch(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (*uuid.UUID, error) {
		r, _, err := loadContract(ctx, q, p, id, permission, false)
		return r.ProcurementContract.FileID, err
	})
}
