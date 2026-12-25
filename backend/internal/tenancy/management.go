package tenancy

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// A management link lets a company from another account work in a society. The society's records stay in
// its own account. The company names the staff who go there, and they become ordinary members with
// ordinary roles, so every check that protects the society applies to them. See ADR-0011.
//
// The two sides belong to different tenants, so this file uses system transactions throughout. Every
// function checks which side the principal is on before it does anything else.

type Link struct {
	ID          uuid.UUID  `json:"id"`
	SocietyID   uuid.UUID  `json:"society_id"`
	SocietyName string     `json:"society_name"`
	AccountName string     `json:"account_name"`
	CompanyName string     `json:"company_name"`
	Status      string     `json:"status"`
	OfferedAt   time.Time  `json:"offered_at"`
	AcceptedAt  *time.Time `json:"accepted_at"`
	EndedAt     *time.Time `json:"ended_at"`
	EndReason   *string    `json:"end_reason"`
	Staff       []Staff    `json:"staff"`
}

type Staff struct {
	UserID      uuid.UUID `json:"user_id"`
	DisplayName string    `json:"display_name"`
	RoleNames   string    `json:"role_names"`
}

// SocietyLinks lists the companies that were let into a society, for the society.
func (s *Service) SocietyLinks(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (list []Link, err error) {
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		if _, err := ownSociety(ctx, q, p, societyID, authorization.SocietySettingsView); err != nil {
			return err
		}
		list, err = listLinks(ctx, q, dbgen.ListManagementLinksParams{SocietyID: &societyID})
		return err
	})
	return list, err
}

// CompanyLinks lists the societies of other accounts that a company was let into, for the company.
func (s *Service) CompanyLinks(ctx context.Context, p *authorization.Principal, tenantID uuid.UUID) (list []Link, err error) {
	if err := tenantHere(p, tenantID); err != nil {
		return nil, err
	}
	if err := p.Require(authorization.TenantSocietyView, p.Here()); err != nil {
		return nil, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		list, err = listLinks(ctx, q, dbgen.ListManagementLinksParams{ManagerTenantID: &tenantID})
		return err
	})
	return list, err
}

func listLinks(ctx context.Context, q *dbgen.Queries, which dbgen.ListManagementLinksParams) ([]Link, error) {
	rows, err := q.ListManagementLinks(ctx, which)
	if err != nil {
		return nil, err
	}
	ids := httpx.Convert(rows, func(r dbgen.ListManagementLinksRow) uuid.UUID { return r.ID })
	people, err := q.ListLinkStaff(ctx, ids)
	return httpx.Convert(rows, func(r dbgen.ListManagementLinksRow) Link {
		l := Link{r.ID, r.SocietyID, r.SocietyName, r.TenantName, r.ManagerName, r.Status, r.OfferedAt, r.AcceptedAt, r.EndedAt, r.EndReason, []Staff{}}
		for _, m := range people {
			if *m.ManagementLinkID == r.ID {
				l.Staff = append(l.Staff, Staff{m.UserID, m.DisplayName, m.RoleNames})
			}
		}
		return l
	}), err
}

type Offer struct {
	CompanyCode string `json:"company_code"`
}

// OfferLink invites a company, named by the code of its account. It gets no access until it accepts.
func (s *Service) OfferLink(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in Offer) (id uuid.UUID, err error) {
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		society, err := ownSociety(ctx, q, p, societyID, authorization.SocietyManagement)
		if err != nil {
			return err
		}
		company, err := q.FindManagementCompany(ctx, strings.ToLower(strings.TrimSpace(in.CompanyCode)))
		if database.IsNoRows(err) || err == nil && company.ID == p.TenantID {
			return apperr.Invalid(apperr.Detail{Field: "company_code", Message: "No other management company uses this code. Ask the company for it."})
		}
		if err != nil {
			return err
		}
		id, err = q.CreateManagementLink(ctx, dbgen.CreateManagementLinkParams{TenantID: p.TenantID, SocietyID: societyID, ManagerTenantID: company.ID, OfferedBy: p.UserID})
		if database.IsNoRows(err) {
			return apperr.Conflict("ALREADY_MANAGED", "A company already has access or was asked. End that first.")
		}
		if err != nil {
			return err
		}
		return recordSociety(ctx, q, p, "society.management.offer", society, map[string]any{"company": company.Name})
	})
	return id, err
}

// EndLink takes the access back, for the society. It needs nobody's agreement and works at once.
func (s *Service) EndLink(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Reason) error {
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		l, err := q.GetManagementLink(ctx, id)
		if database.IsNoRows(err) || err == nil && (l.TenantID != p.TenantID || p.SocietyID != uuid.Nil && p.SocietyID != l.SocietyID) {
			return apperr.NotFound(link.What)
		}
		if err != nil {
			return err
		}
		if err := p.Require(authorization.SocietyManagement, authorization.Resource{ID: id, TenantID: l.TenantID, SocietyID: l.SocietyID}); err != nil {
			return err
		}
		return endLink(ctx, q, p, l, in)
	})
}

// LeaveLink declines an offer or gives a society back, for the company.
func (s *Service) LeaveLink(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Reason) error {
	return s.asCompany(ctx, p, id, func(q *dbgen.Queries, l dbgen.GetManagementLinkRow) error {
		return endLink(ctx, q, p, l, in)
	})
}

func endLink(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, l dbgen.GetManagementLinkRow, in Reason) error {
	var v validate.Validator
	v.Text("reason", in.Reason, 500)
	if err := v.Err(); err != nil {
		return err
	}
	n, err := q.EndManagementLink(ctx, dbgen.EndManagementLinkParams{EndedBy: p.UserID, Reason: strings.TrimSpace(in.Reason), ID: l.ID})
	if err != nil {
		return err
	}
	if n == 0 {
		return apperr.Conflict("ALREADY_ENDED", "This has already ended.")
	}
	people, err := recall(ctx, q, p, l, nil)
	if err != nil {
		return err
	}
	return recordLink(ctx, q, p, "society.management.end", l, map[string]any{"reason": in.Reason, "from": l.Status, "people": people})
}

// recall ends the memberships that exist because of the link, and the roles that depended on them.
func recall(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, l dbgen.GetManagementLinkRow, only *uuid.UUID) (int, error) {
	users, err := q.EndLinkedMemberships(ctx, dbgen.EndLinkedMembershipsParams{ManagementLinkID: &l.ID, UserID: only})
	if err != nil {
		return 0, err
	}
	for _, u := range users {
		if _, err := q.RevokeUncoveredAssignments(ctx, dbgen.RevokeUncoveredAssignmentsParams{RevokedBy: &p.UserID, UserID: u, TenantID: &l.TenantID}); err != nil {
			return 0, err
		}
	}
	return len(users), nil
}

func (s *Service) AcceptLink(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.asCompany(ctx, p, id, func(q *dbgen.Queries, l dbgen.GetManagementLinkRow) error {
		n, err := q.AcceptManagementLink(ctx, dbgen.AcceptManagementLinkParams{AcceptedBy: p.UserID, ID: id})
		if err != nil {
			return err
		}
		if n == 0 {
			return apperr.Conflict("NOT_OFFERED", "This is no longer waiting for an answer.")
		}
		return recordLink(ctx, q, p, "society.management.accept", l, nil)
	})
}

type Assignment struct {
	UserID uuid.UUID `json:"user_id"`
	Role   string    `json:"role"`
}

// SendStaff gives one of the company's own people a role in the society.
func (s *Service) SendStaff(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Assignment) (out uuid.UUID, err error) {
	err = s.asCompany(ctx, p, id, func(q *dbgen.Queries, l dbgen.GetManagementLinkRow) error {
		if l.Status != "active" {
			return apperr.Conflict("NOT_ACTIVE", "Accept the offer first.")
		}
		works, err := q.HasCoveringMembership(ctx, dbgen.HasCoveringMembershipParams{UserID: in.UserID, TenantID: p.TenantID})
		if err != nil {
			return err
		}
		if !works {
			return apperr.Invalid(apperr.Detail{Field: "user_id", Message: "Choose someone who works for your company."})
		}
		out, err = q.InsertLinkedMembershipIfNew(ctx, dbgen.InsertLinkedMembershipIfNewParams{
			UserID: in.UserID, TenantID: l.TenantID, SocietyID: l.SocietyID, CreatedBy: &p.UserID, ManagementLinkID: &l.ID,
		})
		if database.IsNoRows(err) {
			return apperr.Conflict("ALREADY_A_MEMBER", "This person already works in the society. The society can change their roles.")
		}
		if err != nil {
			return err
		}
		if _, err := s.members.AssignTx(ctx, q, p.UserID, l.TenantID, l.SocietyID, authorization.NewAssignment{UserID: in.UserID, Role: in.Role}); err != nil {
			return err
		}
		return recordLink(ctx, q, p, "society.management.send_staff", l, map[string]any{"user_id": in.UserID, "role": in.Role})
	})
	return out, err
}

func (s *Service) RecallStaff(ctx context.Context, p *authorization.Principal, id, userID uuid.UUID) error {
	return s.asCompany(ctx, p, id, func(q *dbgen.Queries, l dbgen.GetManagementLinkRow) error {
		n, err := recall(ctx, q, p, l, &userID)
		if err != nil {
			return err
		}
		if n == 0 {
			return apperr.NotFound("person")
		}
		return recordLink(ctx, q, p, "society.management.recall_staff", l, map[string]any{"user_id": userID})
	})
}

// asCompany runs fn for someone who manages the company's side of a link.
func (s *Service) asCompany(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, dbgen.GetManagementLinkRow) error) error {
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		l, err := q.GetManagementLink(ctx, id)
		if database.IsNoRows(err) || err == nil && (l.ManagerTenantID != p.TenantID || p.SocietyID != uuid.Nil) {
			return apperr.NotFound(link.What)
		}
		if err != nil {
			return err
		}
		if err := p.Require(authorization.ManagementManage, authorization.Resource{ID: id, TenantID: p.TenantID}); err != nil {
			return err
		}
		if _, err := q.LockManagementLink(ctx, id); err != nil {
			return err
		}
		// Read again, because the society may have ended it while this waited.
		if l, err = q.GetManagementLink(ctx, id); err != nil {
			return err
		}
		return fn(q, l)
	})
}

// ownSociety loads a society of the principal's own tenant inside a system transaction.
func ownSociety(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.PlatformSociety, error) {
	r, err := LoadSociety(ctx, q, p, id)
	if err == nil && r.TenantID != p.TenantID {
		err = apperr.NotFound("society")
	}
	if err != nil {
		return r, err
	}
	return r, p.Require(permission, At(r))
}

// recordLink writes to the trail of both accounts, so that each side can see what the other did.
func recordLink(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action string, l dbgen.GetManagementLinkRow, meta map[string]any) error {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["target"], meta["company"] = l.SocietyName, l.ManagerName
	e := audit.Event{ActorID: &p.UserID, Action: action, ResourceType: "management_link", ResourceID: &l.ID, Outcome: audit.Success, Metadata: meta}
	e.TenantID, e.SocietyID = &l.TenantID, &l.SocietyID
	if err := audit.Record(ctx, q, e); err != nil {
		return err
	}
	e.TenantID, e.SocietyID = &l.ManagerTenantID, nil
	return audit.Record(ctx, q, e)
}
