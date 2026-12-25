package property

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/approval"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

type Ownership struct {
	ID uuid.UUID `json:"id"`
	Person
	Kind             string      `json:"kind"`
	HasLogin         bool        `json:"has_login"`
	ShareBasisPoints *int32      `json:"share_basis_points"`
	ValidFrom        pgtype.Date `json:"valid_from"`
	ValidUntil       pgtype.Date `json:"valid_until"`
	// VerificationStatus is pending, verified or rejected. A rejected entry never counted.
	VerificationStatus string  `json:"verification_status"`
	RejectedReason     *string `json:"rejected_reason"`
	ProofFileName      *string `json:"proof_file_name"`
}

// Ownerships is the whole history of a unit, for those who may read it.
func (s *Service) Ownerships(ctx context.Context, p *authorization.Principal, unitID uuid.UUID) (list []Ownership, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		_, at, err := loadUnit(ctx, q, p, unitID, authorization.UnitView)
		if err != nil {
			return err
		}
		if !seesHistory(p, at) {
			return apperr.Forbidden(authorization.UnitView)
		}
		list, err = listOwnerships(ctx, q, p, at)
		return err
	})
	return list, err
}

func listOwnerships(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, at authorization.Resource) ([]Ownership, error) {
	contacts := p.Holds(authorization.ResidentView, at)
	inside := seesHistory(p, at)
	rows, err := q.ListOwnerships(ctx, at.UnitID)
	return httpx.Convert(rows, func(r dbgen.ListOwnershipsRow) Ownership {
		o := Ownership{
			ID: r.ID, Person: Person{ResidentID: r.ResidentID, DisplayName: r.DisplayName}, Kind: r.Kind, HasLogin: r.HasLogin,
			ShareBasisPoints: r.ShareBasisPoints, ValidFrom: r.ValidFrom, ValidUntil: r.ValidUntil, VerificationStatus: r.VerificationStatus,
		}
		if contacts {
			o.Email, o.Phone = r.Email, r.Phone
		}
		if inside {
			o.ProofFileName = r.ProofFileName
			if r.VerificationStatus == "rejected" {
				o.RejectedReason = r.DecisionReason
			}
		}
		return o
	}), err
}

// Share is one owner's part in a unit.
type Share struct {
	ResidentID       uuid.UUID `json:"resident_id"`
	ShareBasisPoints *int32    `json:"share_basis_points"`
}

func (in Share) check(v *validate.Validator, prefix string) {
	v.Check(in.ResidentID != uuid.Nil, prefix+"resident_id", "Choose a person.")
	v.Check(in.ShareBasisPoints == nil || *in.ShareBasisPoints >= 1 && *in.ShareBasisPoints <= 10000,
		prefix+"share_basis_points", "Enter a share from 0.01 to 100 percent.")
}

type NewOwnership struct {
	Share
	ValidFrom  pgtype.Date `json:"valid_from"`
	ValidUntil pgtype.Date `json:"valid_until"`
}

// AddOwnership records one more owner, now or in the past. It counts from the start and gives access to
// the app once it is verified.
func (s *Service) AddOwnership(ctx context.Context, p *authorization.Principal, unitID uuid.UUID, in NewOwnership) (id uuid.UUID, err error) {
	err = s.changeUnit(ctx, p, unitID, func(q *dbgen.Queries, u dbgen.GetUnitRow) error {
		var v validate.Validator
		in.check(&v, "")
		v.Period("valid_from", in.ValidFrom, "valid_until", in.ValidUntil)
		if err := v.Err(); err != nil {
			return err
		}
		if id, err = addOwner(ctx, q, p, u, in); err != nil {
			return err
		}
		if err := checkShares(ctx, q, unitID, "share_basis_points"); err != nil {
			return err
		}
		return recordAt(ctx, q, p, "property.ownership.create", "ownership", id, u.SocietyID, u.Code,
			map[string]any{"resident_id": in.ResidentID, "from": day(in.ValidFrom), "until": day(in.ValidUntil), "share_basis_points": in.ShareBasisPoints})
	})
	return id, err
}

type Transfer struct {
	On     pgtype.Date `json:"on"`
	Owners []Share     `json:"owners"`
}

type TransferResult struct {
	Ended int `json:"ended"`
	Added int `json:"added"`
}

// TransferUnit ends every ownership on a day and starts the new ones on it. The earlier rows stay.
func (s *Service) TransferUnit(ctx context.Context, p *authorization.Principal, unitID uuid.UUID, in Transfer) (out TransferResult, err error) {
	err = s.changeUnit(ctx, p, unitID, func(q *dbgen.Queries, u dbgen.GetUnitRow) error {
		var v validate.Validator
		v.Date("on", in.On)
		v.Check(len(in.Owners) > 0 && len(in.Owners) <= 20, "owners", "Name between 1 and 20 new owners.")
		seen := map[uuid.UUID]bool{}
		for _, o := range in.Owners {
			o.check(&v, "owners.")
			v.Check(!seen[o.ResidentID], "owners", "The same person is in the list twice.")
			seen[o.ResidentID] = true
		}
		if err := v.Err(); err != nil {
			return err
		}
		later, err := q.CountLaterOwnerships(ctx, dbgen.CountLaterOwnershipsParams{UnitID: unitID, After: in.On})
		if err != nil {
			return err
		}
		if later > 0 {
			return apperr.Conflict("LATER_OWNERSHIP", "Another ownership of this unit starts after that day. Choose a later day, or reject the other entry first.")
		}
		ended, err := q.EndUnitOwnerships(ctx, dbgen.EndUnitOwnershipsParams{ValidUntil: in.On, UnitID: unitID})
		if err != nil {
			return err
		}
		added := make([]uuid.UUID, 0, len(in.Owners))
		for _, o := range in.Owners {
			id, err := addOwner(ctx, q, p, u, NewOwnership{Share: o, ValidFrom: in.On})
			if err != nil {
				return err
			}
			added = append(added, id)
		}
		if err := checkShares(ctx, q, unitID, "owners"); err != nil {
			return err
		}
		out = TransferResult{Ended: len(ended), Added: len(added)}
		return recordUnit(ctx, q, p, "property.unit.transfer", u, map[string]any{"on": day(in.On), "ended": ended, "added": added})
	})
	return out, err
}

func addOwner(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, u dbgen.GetUnitRow, in NewOwnership) (uuid.UUID, error) {
	id, err := q.CreateOwnership(ctx, dbgen.CreateOwnershipParams{
		TenantID: u.TenantID, SocietyID: u.SocietyID, UnitID: u.ID, ResidentID: in.ResidentID,
		ShareBasisPoints: in.ShareBasisPoints, ValidFrom: in.ValidFrom, ValidUntil: in.ValidUntil, CreatedBy: p.UserID,
	})
	if err != nil {
		return id, explain(err)
	}
	return id, approval.Open(ctx, q, p, verification(id, u.TenantID, u.SocietyID, u.ID, u.Code))
}

// verification asks for a check of the proof. A society with a single administrator could never finish
// it if someone else had to decide, so the same person may, and the audit trail says so.
func verification(id, tenantID, societyID, unitID uuid.UUID, unitCode string) approval.Subject {
	return approval.Subject{
		Kind: approval.Ownership, ID: id, TenantID: tenantID, SocietyID: societyID, Summary: "Ownership of " + unitCode,
		Permission: authorization.OwnershipVerify, SelfDecision: true, Path: "/units/" + unitID.String(),
	}
}

func checkShares(ctx context.Context, q *dbgen.Queries, unitID uuid.UUID, field string) error {
	over, err := q.UnitIsOverowned(ctx, unitID)
	if err == nil && over {
		err = apperr.Invalid(apperr.Detail{Field: field, Message: "Together the owners would hold more than 100 percent."})
	}
	return err
}

type End struct {
	ValidUntil pgtype.Date `json:"valid_until"`
}

func (s *Service) EndOwnership(ctx context.Context, p *authorization.Principal, id uuid.UUID, in End) error {
	return s.changeOwnership(ctx, p, id, authorization.UnitManage, func(q *dbgen.Queries, o dbgen.GetOwnershipRow) error {
		if o.VerificationStatus == "rejected" {
			return apperr.Conflict("REJECTED", "This entry was rejected, so there is nothing to end.")
		}
		today, err := q.SocietyToday(ctx, o.SocietyID)
		if err != nil {
			return err
		}
		if err := checkEnd(o.ValidFrom, o.ValidUntil, in.ValidUntil, today); err != nil {
			return err
		}
		if _, err := q.EndOwnership(ctx, dbgen.EndOwnershipParams{ValidUntil: in.ValidUntil, ID: id, Today: today}); err != nil {
			return err
		}
		return recordOwnership(ctx, q, p, "property.ownership.end", o, map[string]any{"until": day(in.ValidUntil)})
	})
}

func (s *Service) VerifyOwnership(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeOwnership(ctx, p, id, authorization.OwnershipVerify, func(q *dbgen.Queries, o dbgen.GetOwnershipRow) error {
		own, err := approval.Close(ctx, q, p, verification(id, o.TenantID, o.SocietyID, o.UnitID, o.UnitCode), approval.Approved, nil)
		if err != nil {
			return err
		}
		if err := setVerification(ctx, q, id, "verified", "pending"); err != nil {
			return err
		}
		return recordOwnership(ctx, q, p, "property.ownership.verify", o, map[string]any{"recorded_by_same_person": own, "proof": o.ProofFileID != nil})
	})
}

type Reason struct {
	Reason string `json:"reason"`
}

// RejectOwnership strikes out an entry that is wrong. It stays readable with the reason.
func (s *Service) RejectOwnership(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Reason) error {
	return s.changeOwnership(ctx, p, id, authorization.OwnershipVerify, func(q *dbgen.Queries, o dbgen.GetOwnershipRow) error {
		var v validate.Validator
		v.Text("reason", in.Reason, 500)
		if err := v.Err(); err != nil {
			return err
		}
		subject := verification(id, o.TenantID, o.SocietyID, o.UnitID, o.UnitCode)
		if o.VerificationStatus == "verified" {
			// The first decision stands in the history; this is a second one.
			if err := approval.Open(ctx, q, p, subject); err != nil {
				return err
			}
		}
		if _, err := approval.Close(ctx, q, p, subject, approval.Rejected, &in.Reason); err != nil {
			return err
		}
		if err := setVerification(ctx, q, id, "rejected", "pending", "verified"); err != nil {
			return err
		}
		return recordOwnership(ctx, q, p, "property.ownership.reject", o, map[string]any{"from": o.VerificationStatus})
	})
}

func setVerification(ctx context.Context, q *dbgen.Queries, id uuid.UUID, status string, from ...string) error {
	n, err := q.SetOwnershipVerification(ctx, dbgen.SetOwnershipVerificationParams{Status: status, ID: id, FromStatuses: from})
	if err == nil && n == 0 {
		err = apperr.Conflict("NOT_WAITING", "This is not waiting for a decision.")
	}
	return err
}

// AttachProof stores the document that shows the ownership. It can be replaced until the decision.
func (s *Service) AttachProof(ctx context.Context, p *authorization.Principal, id uuid.UUID, up document.Upload) error {
	check := func(o dbgen.GetOwnershipRow) error {
		if o.VerificationStatus != "pending" {
			return apperr.Conflict("ALREADY_DECIDED", "This ownership was already decided, so its proof cannot change.")
		}
		return nil
	}
	var societyID uuid.UUID
	if err := s.changeOwnership(ctx, p, id, authorization.UnitManage, func(_ *dbgen.Queries, o dbgen.GetOwnershipRow) error {
		societyID = o.SocietyID
		return check(o)
	}); err != nil {
		return err
	}
	// The upload may take a while, so no transaction is open during it.
	row, err := up.Save(ctx, s.files, p, societyID)
	if err != nil {
		return err
	}
	return s.changeOwnership(ctx, p, id, authorization.UnitManage, func(q *dbgen.Queries, o dbgen.GetOwnershipRow) error {
		if err := check(o); err != nil {
			return err
		}
		if _, err := q.CreateFile(ctx, row); err != nil {
			return err
		}
		if err := q.SetOwnershipProof(ctx, dbgen.SetOwnershipProofParams{ProofFileID: &row.ID, ID: id}); err != nil {
			return err
		}
		return recordOwnership(ctx, q, p, "property.ownership.attach_proof", o, map[string]any{"file_id": row.ID, "replaced": o.ProofFileID})
	})
}

// Proof makes a short-lived link to the document. Every one is audited, because it may show identity papers.
func (s *Service) Proof(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out document.Download, err error) {
	err = s.changeOwnership(ctx, p, id, authorization.OwnershipVerify, func(q *dbgen.Queries, o dbgen.GetOwnershipRow) error {
		if o.ProofFileID == nil {
			return apperr.NotFound("document")
		}
		f, err := q.GetFile(ctx, *o.ProofFileID)
		if err != nil {
			return err
		}
		if out, err = document.Open(ctx, s.files, f); err != nil {
			return err
		}
		return recordOwnership(ctx, q, p, "property.ownership.open_proof", o, map[string]any{"file_id": f.ID})
	})
	return out, err
}

// changeUnit runs fn for someone who manages the unit. Changes to one unit wait for each other.
func (s *Service) changeUnit(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, dbgen.GetUnitRow) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		u, _, err := loadUnit(ctx, q, p, id, authorization.UnitManage)
		if err != nil {
			return err
		}
		if _, err := q.LockUnit(ctx, id); err != nil {
			return err
		}
		return fn(q, u)
	})
}

func (s *Service) changeOwnership(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.GetOwnershipRow) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		o, err := q.GetOwnership(ctx, id)
		if database.IsNoRows(err) || err == nil && p.SocietyID != uuid.Nil && p.SocietyID != o.SocietyID {
			return apperr.NotFound("ownership")
		}
		if err != nil {
			return err
		}
		if err := p.Require(permission, authorization.Resource{ID: o.ID, TenantID: o.TenantID, SocietyID: o.SocietyID, BuildingID: o.BuildingID, UnitID: o.UnitID}); err != nil {
			return err
		}
		if _, err := q.LockUnit(ctx, o.UnitID); err != nil {
			return err
		}
		// Read again, because someone else may have changed it while this waited.
		if o, err = q.GetOwnership(ctx, id); err != nil {
			return err
		}
		return fn(q, o)
	})
}

func recordOwnership(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action string, o dbgen.GetOwnershipRow, meta map[string]any) error {
	meta["resident_id"] = o.ResidentID
	return recordAt(ctx, q, p, action, "ownership", o.ID, o.SocietyID, o.UnitCode, meta)
}
