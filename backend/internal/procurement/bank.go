package procurement

import (
	"context"
	"regexp"
	"strings"

	"github.com/google/uuid"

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

var accountNumber = regexp.MustCompile(`^[0-9A-Z]{6,34}$`)

// spelled gives an account number one spelling.
func spelled(number string) string {
	return strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(number))
}

type NewBankDetails struct {
	Holder        string `json:"holder"`
	BankName      string `json:"bank_name"`
	BankCode      string `json:"bank_code"`
	AccountNumber string `json:"account_number"`
}

func paying(b dbgen.FinanceBook, vendor dbgen.ProcurementVendor, id uuid.UUID, barred []uuid.UUID) approval.Subject {
	return approval.Subject{
		Kind: approval.VendorBank, ID: id, TenantID: b.TenantID, SocietyID: b.SocietyID, ClubID: b.ClubID, Summary: "Bank details of " + vendor.Name,
		Permission: authorization.VendorApprove, Path: vendorPath(vendor.ID), Barred: barred,
	}
}

// AddBankDetails proposes where a vendor is paid from now on. Until somebody else has approved it, the vendor is
// not paid at all: changed bank details are how money is most often stolen.
func (s *Service) AddBankDetails(permission string) func(context.Context, *authorization.Principal, uuid.UUID, NewBankDetails) (uuid.UUID, error) {
	return func(ctx context.Context, p *authorization.Principal, vendorID uuid.UUID, in NewBankDetails) (uuid.UUID, error) {
		id := uuid.New()
		return id, s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
			r, b, err := loadVendor(ctx, q, p, vendorID, permission, true)
			if err != nil {
				return err
			}
			vendor := r.ProcurementVendor
			in.Holder, in.BankName, in.BankCode = strings.TrimSpace(in.Holder), strings.TrimSpace(in.BankName), strings.ToUpper(strings.TrimSpace(in.BankCode))
			number := spelled(in.AccountNumber)
			var v validate.Validator
			v.Text("holder", in.Holder, 160)
			v.Text("bank_name", in.BankName, 120)
			v.Text("bank_code", in.BankCode, 20)
			v.Check(accountNumber.MatchString(number), "account_number", "Enter the account number with 6 to 34 digits or letters.")
			if err := v.Err(); err != nil {
				return err
			}
			if vendor.Status == declined || vendor.Status == blocked {
				return apperr.Conflict("NOT_POSSIBLE", "This vendor is declined or blocked.")
			}
			_, err = q.AddVendorBankDetails(ctx, dbgen.AddVendorBankDetailsParams{
				ID: id, TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, VendorID: vendorID, Holder: in.Holder, BankName: in.BankName, BankCode: in.BankCode,
				AccountSealed: s.box.Seal([]byte(number), id[:]), Ending: number[len(number)-4:], CreatedBy: p.UserID,
			})
			if database.IsUniqueViolation(err) {
				return apperr.Conflict("BANK_DETAILS_WAITING", "Other bank details are waiting for approval already. Withdraw them first.")
			}
			if err != nil {
				return err
			}
			if err := approval.Open(ctx, q, p, paying(b, vendor, id, r.Owners)); err != nil {
				return err
			}
			// The vendor hears of every change, so that one they did not ask for is noticed.
			if err := tellVendor(ctx, q, b, vendorID, p.UserID, forVendor("New bank details were entered for you. Tell them if that is wrong", "/vendor", "vendor", vendorID)); err != nil {
				return err
			}
			return accounting.Record(ctx, q, p, b, "procurement.vendor.add_bank_details", "vendor", vendorID, vendor.Name, map[string]any{"ending": number[len(number)-4:]})
		})
	}
}

func loadBank(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string, lock bool) (d dbgen.ProcurementVendorBankDetail, v dbgen.GetVendorRow, b dbgen.FinanceBook, err error) {
	if d, err = q.GetVendorBankDetails(ctx, id); accounting.Found(err, "bank details") != nil {
		return d, v, b, accounting.Found(err, "bank details")
	}
	if v, b, err = loadVendor(ctx, q, p, d.VendorID, permission, lock); err != nil || !lock {
		return d, v, b, err
	}
	d, err = q.GetVendorBankDetails(ctx, id)
	return d, v, b, err
}

func (s *Service) attachProof(rec endpoint.Record, permission string) httpx.HandlerFunc {
	return s.files.Attach(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (uuid.UUID, error) {
		d, _, b, err := loadBank(ctx, q, p, id, permission, true)
		if err == nil && (d.Status != waiting || d.ProofFileID != nil) {
			err = apperr.Conflict("FILE_EXISTS", "These bank details have their proof, or are decided already.")
		}
		return b.SocietyID, err
	}, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id, fileID uuid.UUID) error {
		_, v, b, err := loadBank(ctx, q, p, id, permission, true)
		if err != nil {
			return err
		}
		if err := q.SetVendorBankProof(ctx, dbgen.SetVendorBankProofParams{ProofFileID: &fileID, ID: id}); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "procurement.vendor.add_bank_proof", "vendor", v.ProcurementVendor.ID, v.ProcurementVendor.Name, map[string]any{"file_id": fileID})
	})
}

// The proof shows the whole account number, so looking at it is recorded.
func (s *Service) fetchProof(rec endpoint.Record) httpx.HandlerFunc {
	return s.files.Fetch(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (*uuid.UUID, error) {
		d, v, b, err := loadBank(ctx, q, p, id, authorization.VendorApprove, false)
		if err != nil || d.ProofFileID == nil {
			return nil, err
		}
		return d.ProofFileID, accounting.Record(ctx, q, p, b, "procurement.vendor.view_bank_proof", "vendor", v.ProcurementVendor.ID, v.ProcurementVendor.Name, nil)
	})
}

type AccountCheck struct {
	AccountNumber string `json:"account_number"`
}

func (s *Service) decideBank(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission, outcome, status string, reason *string, check func(dbgen.ProcurementVendorBankDetail) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		d, v, b, err := loadBank(ctx, q, p, id, permission, true)
		if err != nil {
			return err
		}
		if err := accounting.CheckReason(reason); err != nil {
			return err
		}
		if err := notWaiting(d.Status); err != nil {
			return err
		}
		vendor := v.ProcurementVendor
		// Those who may not decide are told so before they are told whether the number was right.
		if _, err := approval.Close(ctx, q, p, paying(b, vendor, id, v.Owners), outcome, reason); err != nil {
			return err
		}
		if check != nil {
			if err := check(d); err != nil {
				return err
			}
			if err := q.ReplaceVendorBankDetails(ctx, vendor.ID); err != nil {
				return err
			}
		}
		n, err := q.MoveVendorBankDetails(ctx, dbgen.MoveVendorBankDetailsParams{Status: status, ID: id, FromStatus: waiting})
		if err := moved(n, err, "This is not waiting for a decision."); err != nil {
			return err
		}
		if status == approved {
			if err := tellVendor(ctx, q, b, vendor.ID, p.UserID, forVendor("You will be paid to the account ending in "+d.Ending, "/vendor", "vendor", vendor.ID)); err != nil {
				return err
			}
		}
		action := map[string]string{approved: "approve", declined: "decline", withdrawn: "withdraw"}[status]
		return accounting.Record(ctx, q, p, b, "procurement.vendor."+action+"_bank_details", "vendor", vendor.ID, vendor.Name, map[string]any{"ending": d.Ending})
	})
}

// ApproveBankDetails needs the account number once more, read from the proof. So two people have typed it.
func (s *Service) ApproveBankDetails(ctx context.Context, p *authorization.Principal, id uuid.UUID, in AccountCheck) error {
	return s.decideBank(ctx, p, id, authorization.VendorApprove, approval.Approved, approved, nil, func(d dbgen.ProcurementVendorBankDetail) error {
		if d.ProofFileID == nil {
			return apperr.Conflict("NO_PROOF", "Add a proof first, such as a cancelled cheque or a letter from the bank.")
		}
		number, err := s.box.Open(d.AccountSealed, d.ID[:])
		if err != nil {
			return err
		}
		if string(number) != spelled(in.AccountNumber) {
			return accounting.Field("account_number", "This is not the number that was entered. Compare it with the proof, and decline if they differ.")
		}
		return nil
	})
}

func (s *Service) DeclineBankDetails(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.decideBank(ctx, p, id, authorization.VendorApprove, approval.Rejected, declined, &in.Reason, nil)
}

func (s *Service) WithdrawBankDetails(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.decideBank(ctx, p, id, authorization.VendorManage, approval.Withdrawn, withdrawn, nil, nil)
}
