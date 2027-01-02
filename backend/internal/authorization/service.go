package authorization

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// Inviter finds a person by email, or registers them and sends an invitation. Identity implements it.
type Inviter interface {
	Invite(ctx context.Context, q *dbgen.Queries, tenantID uuid.UUID, email, displayName string) (uuid.UUID, error)
}

// Service manages members and their roles.
type Service struct {
	db     *database.DB
	people Inviter
}

func NewService(db *database.DB, people Inviter) *Service { return &Service{db: db, people: people} }

type principalKey struct{}

func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// FromContext returns the principal, or one that may do nothing when nobody is signed in.
func FromContext(ctx context.Context) *Principal {
	if p, ok := ctx.Value(principalKey{}).(*Principal); ok {
		return p
	}
	return &Principal{Context: ContextNone}
}

// Ref returns nil for the zero ID, which is how the database stores "not applicable".
func Ref(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

func deref(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.Nil
	}
	return *id
}

// LoadGrants fills in what the principal may do in their active context.
func LoadGrants(ctx context.Context, q *dbgen.Queries, p *Principal) error {
	rows, err := q.ListGrants(ctx, dbgen.ListGrantsParams{UserID: p.UserID, TenantID: Ref(p.TenantID), SocietyID: Ref(p.SocietyID)})
	if err != nil {
		return err
	}
	for _, r := range rows {
		p.Grants = append(p.Grants, Grant{
			Role: r.RoleCode, RequiresMFA: r.RequiresMfa, Permission: r.Permission,
			Read: r.IsRead, InheritsToClub: r.InheritsToClub, WhenSuspended: r.WhenSuspended, InPlan: r.InPlan,
			Access: r.Access, Scope: r.ScopeType,
			TenantID: deref(r.TenantID), SocietyID: deref(r.SocietyID), ScopeID: deref(r.ScopeID),
		})
	}
	// Few people are denied anything, so most requests need no second question. Without a grant there is nothing to deny.
	if p.TenantID == uuid.Nil || len(rows) == 0 || !rows[0].HasDenies {
		return nil
	}
	denies, err := q.ListDenies(ctx, dbgen.ListDeniesParams{UserID: p.UserID, TenantID: p.TenantID, SocietyID: Ref(p.SocietyID)})
	for _, d := range denies {
		p.Denied = append(p.Denied, d.Permission)
	}
	return err
}

type Role struct {
	ID               uuid.UUID       `json:"id"`
	Code             string          `json:"code"`
	Name             string          `json:"name"`
	Description      string          `json:"description"`
	AssignableScopes []string        `json:"assignable_scopes"`
	RequiresMFA      bool            `json:"requires_mfa"`
	Permissions      json.RawMessage `json:"permissions"`
	// Own is set for a role that the society made itself. Holders counts those who have such a role.
	Own     bool  `json:"own"`
	Holders int64 `json:"holders"`
	Version int32 `json:"version"`
}

func (s *Service) Roles(ctx context.Context, p *Principal) (roles []Role, err error) {
	if err := p.Require(RoleView, p.Here()); err != nil {
		return nil, err
	}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		rows, err := q.ListRoles(ctx, Ref(p.SocietyID))
		for _, r := range rows {
			roles = append(roles, Role{
				ID: r.ID, Own: r.SocietyID != nil, Holders: r.Holders, Version: r.Version, Code: r.Code, Name: r.Name, Description: r.Description,
				AssignableScopes: r.AssignableScopes, RequiresMFA: r.RequiresMfa, Permissions: r.Permissions,
			})
		}
		return err
	})
	return roles, err
}

type Permission struct {
	Code           string `json:"code"`
	Description    string `json:"description"`
	Read           bool   `json:"read"`
	InheritsToClub bool   `json:"inherits_to_club"`
	// MayGive says whether the reader can put it into a role of their own.
	MayGive bool `json:"may_give"`
}

func (s *Service) PermissionRegistry(ctx context.Context, p *Principal) (list []Permission, err error) {
	if err := p.Require(RoleView, p.Here()); err != nil {
		return nil, err
	}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		rows, err := q.ListPermissions(ctx)
		for _, r := range rows {
			list = append(list, Permission{r.Code, r.Description, r.IsRead, r.InheritsToClub, p.Holds(RoleManage, p.Here()) && p.MayPutInRole(r.Code)})
		}
		return err
	})
	return list, err
}

type Member struct {
	ID          uuid.UUID `json:"id"`
	UserID      uuid.UUID `json:"user_id"`
	DisplayName string    `json:"display_name"`
	Email       *string   `json:"email"`
	// Pending members have been invited but have not set a password.
	Pending bool `json:"pending"`
	// FromCompany marks someone whom the management company sent. They leave when it does.
	FromCompany bool `json:"from_company"`
	// AddedByCompany marks someone whom those people added. They stay when the company leaves.
	AddedByCompany bool      `json:"added_by_company"`
	CreatedAt      time.Time `json:"created_at"`
}

func (s *Service) Members(ctx context.Context, p *Principal, c httpx.Cursor) (page httpx.PageOf[Member], err error) {
	if err := p.Require(MembershipView, p.Here()); err != nil {
		return page, err
	}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		rows, err := q.ListMemberships(ctx, dbgen.ListMembershipsParams{
			TenantID:  p.TenantID,
			SocietyID: Ref(p.SocietyID), BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
		})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListMembershipsRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
			func(r dbgen.ListMembershipsRow) Member {
				return Member{r.ID, r.UserID, r.DisplayName, r.PrimaryEmail, r.UserStatus == "pending", r.FromCompany, r.AddedByCompany, r.CreatedAt}
			})
		return err
	})
	return page, err
}

type NewMember struct {
	Email       string   `json:"email"`
	DisplayName string   `json:"display_name"`
	Roles       []string `json:"roles"`
	// GateID is where a role that belongs to one gate counts.
	GateID *uuid.UUID `json:"gate_id"`
	// DepartmentID is the team for which a maintenance role counts. A role that can also count for all
	// teams does so without one.
	DepartmentID *uuid.UUID `json:"department_id"`
	// ClubID is where a role in a club counts.
	ClubID *uuid.UUID `json:"club_id"`
}

type Created struct {
	ID uuid.UUID `json:"id"`
}

// AddMember invites someone to the place the principal is working in, optionally with roles.
func (s *Service) AddMember(ctx context.Context, p *Principal, in NewMember, idempotencyKey string) (Created, error) {
	if err := p.Require(MembershipManage, p.Here()); err != nil {
		return Created{}, err
	}
	if len(in.Roles) > 0 {
		if err := p.Require(RoleAssign, p.Here()); err != nil {
			return Created{}, err
		}
	}
	var v validate.Validator
	v.Email("email", in.Email)
	v.Text("display_name", in.DisplayName, 120)
	v.Check(len(in.Roles) <= 10, "roles", "Choose at most 10 roles.")
	if err := v.Err(); err != nil {
		return Created{}, err
	}

	var out Created
	// People exist outside any one tenant, so finding one by email needs a system transaction.
	err := s.db.SystemTx(ctx, func(q *dbgen.Queries) (err error) {
		out, err = idempotency.Do(ctx, q, idempotency.Request{
			Key: idempotencyKey, Operation: "iam.membership.create",
			TenantID: &p.TenantID, ActorID: p.UserID, Input: []any{p.SocietyID, in},
		},
			func() (Created, error) {
				return s.AddMemberTx(ctx, q, p.UserID, p.TenantID, p.SocietyID, in)
			})
		return err
	})
	return out, err
}

// AddMemberTx adds a member without checking the actor's permission; callers check it themselves. It
// needs a system transaction.
func (s *Service) AddMemberTx(ctx context.Context, q *dbgen.Queries, actor, tenantID, societyID uuid.UUID, in NewMember) (Created, error) {
	userID, err := s.people.Invite(ctx, q, tenantID, in.Email, in.DisplayName)
	if err != nil {
		return Created{}, err
	}
	m, err := q.InsertMembershipIfNew(ctx, dbgen.InsertMembershipIfNewParams{
		UserID: userID, TenantID: tenantID,
		SocietyID: Ref(societyID), CreatedBy: &actor,
	})
	if database.IsNoRows(err) {
		return Created{}, apperr.Conflict("ALREADY_A_MEMBER", "This person is already a member.")
	}
	if err != nil {
		return Created{}, err
	}
	if err := audit.Record(ctx, q, audit.Event{
		TenantID: &tenantID, SocietyID: Ref(societyID), ActorID: &actor,
		Action: "iam.membership.create", ResourceType: "membership", ResourceID: &m.ID, Outcome: audit.Success,
		Metadata: map[string]any{"user_id": userID},
	}); err != nil {
		return Created{}, err
	}
	for _, role := range in.Roles {
		if _, err := assign(ctx, q, actor, tenantID, societyID, NewAssignment{UserID: userID, Role: role, GateID: in.GateID, DepartmentID: in.DepartmentID, ClubID: in.ClubID}); err != nil {
			return Created{}, err
		}
	}
	return Created{ID: m.ID}, nil
}

// Register finds or invites the person with an email address and returns their login.
type Register func(email, displayName string) (uuid.UUID, error)

// RegisterLogin runs fn for a module that connects its own record with a login. Logins exist outside any
// one tenant, so fn gets a transaction that sees all of them and must check that its record belongs to
// the principal's tenant. It lives here to keep such transactions out of business modules.
func (s *Service) RegisterLogin(ctx context.Context, p *Principal, fn func(*dbgen.Queries, Register) error) error {
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		return fn(q, func(email, displayName string) (uuid.UUID, error) {
			return s.people.Invite(ctx, q, p.TenantID, email, displayName)
		})
	})
}

// RemoveMember ends a membership and every role that depended on it. Access stops on the person's next
// request.
func (s *Service) RemoveMember(ctx context.Context, p *Principal, id uuid.UUID) error {
	// Someone who leaves a company also leaves the societies of others that it runs.
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		m, err := q.GetMembership(ctx, id)
		if database.IsNoRows(err) || err == nil && (m.TenantID != p.TenantID || deref(m.SocietyID) != p.SocietyID) {
			return apperr.NotFound("member")
		}
		if err != nil {
			return err
		}
		if err := p.Require(MembershipManage, Resource{ID: m.ID, TenantID: m.TenantID, SocietyID: deref(m.SocietyID)}); err != nil {
			return err
		}
		if m.UserID == p.UserID {
			return apperr.Conflict("OWN_MEMBERSHIP", "You cannot remove yourself. Ask another administrator.")
		}
		n, err := q.EndMembership(ctx, id)
		if err != nil || n == 0 {
			return err
		}
		revoked, err := q.RevokeUncoveredAssignments(ctx, dbgen.RevokeUncoveredAssignmentsParams{
			RevokedBy: &p.UserID,
			UserID:    m.UserID, TenantID: &m.TenantID,
		})
		if err != nil {
			return err
		}
		if err := recordEnd(ctx, q, p, m.ID, m.TenantID, m.SocietyID, map[string]any{"user_id": m.UserID, "roles_revoked": revoked}); err != nil || m.SocietyID != nil {
			return err
		}
		elsewhere, err := q.EndStaffSentOut(ctx, dbgen.EndStaffSentOutParams{ManagerTenantID: m.TenantID, UserID: m.UserID})
		if err != nil {
			return err
		}
		for _, sent := range elsewhere {
			revoked, err := q.RevokeUncoveredAssignments(ctx, dbgen.RevokeUncoveredAssignmentsParams{RevokedBy: &p.UserID, UserID: m.UserID, TenantID: &sent.TenantID})
			if err != nil {
				return err
			}
			if err := recordEnd(ctx, q, p, sent.ID, sent.TenantID, sent.SocietyID, map[string]any{"user_id": m.UserID, "roles_revoked": revoked, "reason": "left the company"}); err != nil {
				return err
			}
		}
		return nil
	})
}

func recordEnd(ctx context.Context, q *dbgen.Queries, p *Principal, id, tenantID uuid.UUID, societyID *uuid.UUID, facts map[string]any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: &tenantID, SocietyID: societyID, ActorID: &p.UserID,
		Action: "iam.membership.end", ResourceType: "membership", ResourceID: &id, Outcome: audit.Success, Metadata: facts,
	})
}

type Assignment struct {
	ID          uuid.UUID `json:"id"`
	UserID      uuid.UUID `json:"user_id"`
	DisplayName string    `json:"display_name"`
	Role        string    `json:"role"`
	RoleName    string    `json:"role_name"`
	Scope       string    `json:"scope"`
	// GateName is null for a role that counts everywhere here.
	GateName       *string    `json:"gate_name"`
	DepartmentName *string    `json:"department_name"`
	ClubName       *string    `json:"club_name"`
	ValidFrom      time.Time  `json:"valid_from"`
	ValidUntil     *time.Time `json:"valid_until"`
}

func (s *Service) Assignments(ctx context.Context, p *Principal, c httpx.Cursor) (page httpx.PageOf[Assignment], err error) {
	if err := p.Require(RoleView, p.Here()); err != nil {
		return page, err
	}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		rows, err := q.ListAssignments(ctx, dbgen.ListAssignmentsParams{
			TenantID:  &p.TenantID,
			SocietyID: Ref(p.SocietyID), BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
		})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListAssignmentsRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
			func(r dbgen.ListAssignmentsRow) Assignment {
				return Assignment{r.ID, r.UserID, r.DisplayName, r.RoleCode, r.RoleName, r.ScopeType, r.GateName, r.DepartmentName, r.ClubName, r.ValidFrom, r.ValidUntil}
			})
		return err
	})
	return page, err
}

type NewAssignment struct {
	UserID       uuid.UUID  `json:"user_id"`
	Role         string     `json:"role"`
	GateID       *uuid.UUID `json:"gate_id"`
	DepartmentID *uuid.UUID `json:"department_id"`
	ClubID       *uuid.UUID `json:"club_id"`
	ValidUntil   *time.Time `json:"valid_until"`
}

// Assign gives a member a role at the place the principal is working in.
func (s *Service) Assign(ctx context.Context, p *Principal, in NewAssignment) (out Created, err error) {
	if err := p.Require(RoleAssign, p.Here()); err != nil {
		return out, err
	}
	var v validate.Validator
	v.Check(in.UserID != uuid.Nil, "user_id", "Choose a member.")
	v.Text("role", in.Role, 60)
	v.Check(in.ValidUntil == nil || in.ValidUntil.After(time.Now()), "valid_until", "Choose a time in the future.")
	if err := v.Err(); err != nil {
		return out, err
	}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) (err error) {
		out, err = assign(ctx, q, p.UserID, p.TenantID, p.SocietyID, in)
		return err
	})
	return out, err
}

// AssignTx gives a role without checking the actor's permission; callers check it themselves.
func (s *Service) AssignTx(ctx context.Context, q *dbgen.Queries, actor, tenantID, societyID uuid.UUID, in NewAssignment) (Created, error) {
	return assign(ctx, q, actor, tenantID, societyID, in)
}

func assign(ctx context.Context, q *dbgen.Queries, actor, tenantID, societyID uuid.UUID, in NewAssignment) (Created, error) {
	if in.UserID == actor {
		return Created{}, apperr.New(http.StatusForbidden, "SELF_ASSIGNMENT",
			"You cannot give yourself a role. Ask another administrator.")
	}
	scope := ScopeSociety
	if societyID == uuid.Nil {
		scope = ScopeTenant
	}
	role, err := q.GetRoleByCode(ctx, dbgen.GetRoleByCodeParams{Code: in.Role, SocietyID: Ref(societyID)})
	if err != nil && !database.IsNoRows(err) {
		return Created{}, err
	}
	// Some roles count for one gate, team or club. A role for teams may also count for the whole society.
	var within *uuid.UUID
	for _, place := range []struct {
		scope   string
		id      *uuid.UUID
		field   string
		message string
		exists  func(id uuid.UUID) (bool, error)
	}{
		{ScopeGate, in.GateID, "gate_id", "Choose the gate where this person works.", func(id uuid.UUID) (bool, error) {
			return q.IsGateOf(ctx, dbgen.IsGateOfParams{ID: id, SocietyID: societyID})
		}},
		{ScopeDepartment, in.DepartmentID, "department_id", "Choose the team of this person.", func(id uuid.UUID) (bool, error) {
			return q.IsDepartmentOf(ctx, dbgen.IsDepartmentOfParams{ID: id, SocietyID: societyID})
		}},
		{ScopeClub, in.ClubID, "club_id", "Choose the club where this person works.", func(id uuid.UUID) (bool, error) {
			return q.IsClubOf(ctx, dbgen.IsClubOfParams{ID: id, SocietyID: societyID})
		}},
	} {
		if scope != ScopeSociety || !slices.Contains(role.AssignableScopes, place.scope) ||
			place.id == nil && slices.Contains(role.AssignableScopes, ScopeSociety) {
			continue
		}
		here := false
		if place.id != nil {
			if here, err = place.exists(*place.id); err != nil {
				return Created{}, err
			}
		}
		if !here {
			return Created{}, apperr.Invalid(apperr.Detail{Field: place.field, Message: place.message})
		}
		scope, within = place.scope, place.id
	}
	if !slices.Contains(role.AssignableScopes, scope) {
		return Created{}, apperr.Invalid(apperr.Detail{Field: "role", Message: "This role cannot be given here: " + in.Role + "."})
	}
	member, err := q.HasCoveringMembership(ctx, dbgen.HasCoveringMembershipParams{UserID: in.UserID, TenantID: tenantID, SocietyID: Ref(societyID)})
	if err != nil {
		return Created{}, err
	}
	if !member {
		return Created{}, apperr.Invalid(apperr.Detail{Field: "user_id", Message: "This person is not a member here."})
	}
	id, err := q.InsertAssignmentIfNew(ctx, dbgen.InsertAssignmentIfNewParams{
		UserID: in.UserID, RoleID: role.ID,
		ScopeType: scope, TenantID: &tenantID, SocietyID: Ref(societyID), ScopeID: within, ValidUntil: in.ValidUntil, GrantedBy: &actor,
	})
	if database.IsNoRows(err) {
		return Created{}, apperr.Conflict("ALREADY_ASSIGNED", "This person already has this role.")
	}
	if err != nil {
		return Created{}, err
	}
	return Created{ID: id}, audit.Record(ctx, q, audit.Event{
		TenantID: &tenantID, SocietyID: Ref(societyID),
		ActorID: &actor, Action: "iam.role.assign", ResourceType: "role_assignment", ResourceID: &id,
		Outcome:  audit.Success,
		Metadata: map[string]any{"user_id": in.UserID, "role": in.Role, "scope": scope, "scope_id": within, "valid_until": in.ValidUntil},
	})
}

// Unassign takes a role away.
func (s *Service) Unassign(ctx context.Context, p *Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		a, err := q.GetAssignment(ctx, id)
		if database.IsNoRows(err) || err == nil && deref(a.SocietyID) != p.SocietyID {
			return apperr.NotFound("role assignment")
		}
		if err != nil {
			return err
		}
		if err := p.Require(RoleAssign, Resource{ID: a.ID, TenantID: deref(a.TenantID), SocietyID: deref(a.SocietyID)}); err != nil {
			return err
		}
		if a.UserID == p.UserID {
			return apperr.Conflict("OWN_ROLE", "You cannot remove your own role. Ask another administrator.")
		}
		n, err := q.RevokeAssignment(ctx, dbgen.RevokeAssignmentParams{RevokedBy: &p.UserID, ID: id})
		if err != nil || n == 0 {
			return err
		}
		return audit.Record(ctx, q, audit.Event{
			TenantID: a.TenantID, SocietyID: a.SocietyID, ActorID: &p.UserID,
			Action: "iam.role.revoke", ResourceType: "role_assignment", ResourceID: &a.ID, Outcome: audit.Success,
			Metadata: map[string]any{"user_id": a.UserID, "role": a.RoleCode},
		})
	})
}

// AuditTrail lists events of the place the principal is working in.
func (s *Service) AuditTrail(ctx context.Context, p *Principal, c httpx.Cursor) (page httpx.PageOf[audit.Entry], err error) {
	if p.Context == ContextPlatform {
		if err := p.Require(PlatformAuditView, Resource{}); err != nil {
			return page, err
		}
		err = s.db.SystemTx(ctx, func(q *dbgen.Queries) (err error) {
			page, err = audit.List(ctx, q, nil, nil, c)
			return err
		})
		return page, err
	}
	if err := p.Require(AuditEventView, p.Here()); err != nil {
		return page, err
	}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) (err error) {
		page, err = audit.List(ctx, q, &p.TenantID, Ref(p.SocietyID), c)
		return err
	})
	return page, err
}

// GrantPlatformRole makes someone platform staff. It is offered only by the command line, because no
// one signed in to a customer account may create platform staff.
func (s *Service) GrantPlatformRole(ctx context.Context, q *dbgen.Queries, email, displayName, roleCode string) (uuid.UUID, error) {
	var v validate.Validator
	v.Email("email", email)
	v.Text("name", displayName, 120)
	if err := v.Err(); err != nil {
		return uuid.Nil, err
	}
	role, err := q.GetRoleByCode(ctx, dbgen.GetRoleByCodeParams{Code: roleCode})
	if database.IsNoRows(err) || err == nil && !slices.Contains(role.AssignableScopes, ScopePlatform) {
		return uuid.Nil, apperr.Invalid(apperr.Detail{Field: "role", Message: "This is not a platform role."})
	}
	if err != nil {
		return uuid.Nil, err
	}
	userID, err := s.people.Invite(ctx, q, uuid.Nil, email, displayName)
	if err != nil {
		return uuid.Nil, err
	}
	id, err := q.InsertAssignmentIfNew(ctx, dbgen.InsertAssignmentIfNewParams{UserID: userID, RoleID: role.ID, ScopeType: ScopePlatform})
	if database.IsNoRows(err) {
		return userID, nil
	}
	if err != nil {
		return uuid.Nil, err
	}
	return userID, audit.Record(ctx, q, audit.Event{
		Action: "iam.role.assign", ResourceType: "role_assignment",
		ResourceID: &id, Outcome: audit.Success, Metadata: map[string]any{"user_id": userID, "role": roleCode, "via": "command line"},
	})
}
