package authorization

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

const maxOwnRoles = 50

// NewRole is a role that a society puts together itself. See ADR-0044.
type NewRole struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
}

// MayPutInRole reports whether the principal can give a permission away in a role of their own. They must
// hold it themselves for the whole society. What decides about access stays with the fixed roles.
func (p *Principal) MayPutInRole(permission string) bool {
	switch area, _, _ := strings.Cut(permission, "."); area {
	case "platform", "tenant":
		return false
	case "society":
		if permission == SocietyManagement { // It lets a whole company in.
			return false
		}
	case "iam":
		if permission != RoleView && permission != MembershipView {
			return false
		}
	}
	return p.SocietyID != uuid.Nil && p.Holds(permission, p.Here())
}

// check looks at the wording, and at the rights that the role does not have yet.
func (in *NewRole) check(ctx context.Context, q *dbgen.Queries, p *Principal, id uuid.UUID, has []string) (added []string, err error) {
	in.Name, in.Description = strings.Join(strings.Fields(in.Name), " "), strings.TrimSpace(in.Description)
	slices.Sort(in.Permissions)
	in.Permissions = slices.Compact(in.Permissions)
	var v validate.Validator
	v.Text("name", in.Name, 60)
	v.Check(len(in.Description) <= 500, "description", "This is too long.")
	v.Check(len(in.Permissions) > 0, "permissions", "Choose what this role may do.")
	for _, code := range in.Permissions {
		if slices.Contains(has, code) {
			continue
		}
		added = append(added, code)
		v.Check(p.MayPutInRole(code), "permissions", "You can only give rights that you have yourself.")
	}
	roles, err := q.ListRoles(ctx, Ref(p.SocietyID))
	if err != nil {
		return nil, err
	}
	for _, r := range roles {
		v.Check(r.ID == id || !strings.EqualFold(r.Name, in.Name), "name", "There is a role with this name already.")
	}
	return added, v.Err()
}

func (s *Service) CreateRole(ctx context.Context, p *Principal, in NewRole, key string) (out Created, err error) {
	if p.SocietyID == uuid.Nil {
		return out, apperr.Conflict("NOT_IN_A_SOCIETY", "Open a society first. Own roles belong to one society.")
	}
	if err := p.Require(RoleManage, p.Here()); err != nil {
		return out, err
	}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) (err error) {
		out, err = idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: "iam.role.create", TenantID: &p.TenantID, ActorID: p.UserID, Input: []any{p.SocietyID, in}},
			func() (Created, error) {
				added, err := in.check(ctx, q, p, uuid.Nil, nil)
				if err != nil {
					return Created{}, err
				}
				if n, err := q.CountOwnRoles(ctx, Ref(p.SocietyID)); err != nil {
					return Created{}, err
				} else if n >= maxOwnRoles {
					return Created{}, apperr.Conflict("TOO_MANY_ROLES", "There are 50 own roles already. Retire one that nobody needs.")
				}
				id, err := q.CreateOwnRole(ctx, dbgen.CreateOwnRoleParams{
					Code: "own_" + strings.ReplaceAll(uuid.NewString(), "-", ""), Name: in.Name, Description: in.Description,
					TenantID: &p.TenantID, SocietyID: &p.SocietyID, CreatedBy: &p.UserID,
				})
				if err != nil {
					return Created{}, sameName(err)
				}
				mfa, err := setRights(ctx, q, id, added, nil)
				if err != nil {
					return Created{}, err
				}
				return Created{ID: id}, recordRole(ctx, q, p, "iam.role.create", id, map[string]any{"target": in.Name, "permissions": in.Permissions, "requires_mfa": mfa})
			})
		return err
	})
	return out, err
}

func sameName(err error) error {
	if database.Violated(err) == "roles_one_per_name" {
		return apperr.Invalid(apperr.Detail{Field: "name", Message: "There is a role with this name already."})
	}
	return err
}

func setRights(ctx context.Context, q *dbgen.Queries, id uuid.UUID, added, removed []string) (mfa bool, err error) {
	if n, err := q.AddRolePermissions(ctx, dbgen.AddRolePermissionsParams{RoleID: id, Codes: added}); err != nil {
		return false, err
	} else if int(n) != len(added) {
		return false, apperr.Invalid(apperr.Detail{Field: "permissions", Message: "You can only give rights that you have yourself."})
	}
	if err := q.RemoveRolePermissions(ctx, dbgen.RemoveRolePermissionsParams{RoleID: id, Codes: removed}); err != nil {
		return false, err
	}
	return q.SetOwnRoleMFA(ctx, id)
}

func recordRole(ctx context.Context, q *dbgen.Queries, p *Principal, action string, id uuid.UUID, metadata map[string]any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: &p.TenantID, SocietyID: &p.SocietyID, ActorID: &p.UserID, Action: action,
		ResourceType: "role", ResourceID: &id, Outcome: audit.Success, Metadata: metadata,
	})
}

// changeRole runs fn on a role that the society made itself.
func (s *Service) changeRole(ctx context.Context, p *Principal, id uuid.UUID, fn func(*dbgen.Queries, dbgen.IamRole) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := q.LockOwnRole(ctx, id)
		if database.IsNoRows(err) || err == nil && deref(r.SocietyID) != p.SocietyID {
			return apperr.NotFound("role")
		}
		if err != nil {
			return err
		}
		if err := p.Require(RoleManage, Resource{ID: id, TenantID: deref(r.TenantID), SocietyID: deref(r.SocietyID)}); err != nil {
			return err
		}
		return fn(q, r)
	})
}

type RoleChange struct {
	NewRole
	Version int32 `json:"version"`
}

// UpdateRole changes what a role may do, for everyone who has it, from their next request on. Rights that
// it has already may stay although the principal does not hold them.
func (s *Service) UpdateRole(ctx context.Context, p *Principal, id uuid.UUID, in RoleChange) error {
	return s.changeRole(ctx, p, id, func(q *dbgen.Queries, r dbgen.IamRole) error {
		has, err := q.ListRolePermissions(ctx, id)
		if err != nil {
			return err
		}
		added, err := in.check(ctx, q, p, id, has)
		if err != nil {
			return err
		}
		n, err := q.UpdateOwnRole(ctx, dbgen.UpdateOwnRoleParams{Name: in.Name, Description: in.Description, ID: id, Version: in.Version})
		if err != nil {
			return sameName(err)
		}
		if n == 0 {
			return apperr.StaleVersion()
		}
		removed := slices.DeleteFunc(has, func(code string) bool { return slices.Contains(in.Permissions, code) })
		mfa, err := setRights(ctx, q, id, added, removed)
		if err != nil {
			return err
		}
		return recordRole(ctx, q, p, "iam.role.update", id, map[string]any{
			"target": in.Name, "name_before": r.Name, "added": added, "removed": removed, "requires_mfa": mfa,
		})
	})
}

// RetireRole takes the role away from everyone who has it. It cannot be given again.
func (s *Service) RetireRole(ctx context.Context, p *Principal, id uuid.UUID) error {
	return s.changeRole(ctx, p, id, func(q *dbgen.Queries, r dbgen.IamRole) error {
		if err := q.RetireOwnRole(ctx, id); err != nil {
			return err
		}
		lost, err := q.RevokeRole(ctx, dbgen.RevokeRoleParams{RevokedBy: &p.UserID, RoleID: id})
		if err != nil {
			return err
		}
		for _, a := range lost {
			if err := audit.Record(ctx, q, audit.Event{
				TenantID: &p.TenantID, SocietyID: &p.SocietyID, ActorID: &p.UserID,
				Action: "iam.role.revoke", ResourceType: "role_assignment", ResourceID: &a.ID, Outcome: audit.Success,
				Metadata: map[string]any{"user_id": a.UserID, "role": r.Code, "target": r.Name},
			}); err != nil {
				return err
			}
		}
		return recordRole(ctx, q, p, "iam.role.retire", id, map[string]any{"target": r.Name, "holders": len(lost)})
	})
}

func (s *Service) postRole(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[NewRole](w, r)
	if err != nil {
		return err
	}
	out, err := s.CreateRole(r.Context(), FromContext(r.Context()), in, r.Header.Get("Idempotency-Key"))
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusCreated, out)
}

func (s *Service) patchRole(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "roleId", "role")
	if err != nil {
		return err
	}
	in, err := httpx.Decode[RoleChange](w, r)
	if err != nil {
		return err
	}
	if err := s.UpdateRole(r.Context(), FromContext(r.Context()), id, in); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) retireRole(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "roleId", "role")
	if err != nil {
		return err
	}
	if err := s.RetireRole(r.Context(), FromContext(r.Context()), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
