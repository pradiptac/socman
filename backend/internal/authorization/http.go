package authorization

import (
	"net/http"

	"github.com/pradiptac/socman/backend/internal/platform/httpx"
)

func (s *Service) Routes() []httpx.Route {
	return []httpx.Route{
		{Method: "GET", Path: "/iam/roles", Access: httpx.Permitted, Permission: RoleView, Handler: s.getRoles},
		{Method: "POST", Path: "/iam/roles", Access: httpx.Permitted, Permission: RoleManage, Handler: s.postRole},
		{Method: "PATCH", Path: "/iam/roles/{roleId}", Access: httpx.Permitted, Permission: RoleManage, Handler: s.patchRole},
		{Method: "POST", Path: "/iam/roles/{roleId}/retire", Access: httpx.Permitted, Permission: RoleManage, Handler: s.retireRole},
		{Method: "GET", Path: "/iam/permissions", Access: httpx.Permitted, Permission: RoleView, Handler: s.getPermissions},
		{Method: "GET", Path: "/iam/memberships", Access: httpx.Permitted, Permission: MembershipView, Handler: s.getMembers},
		{Method: "POST", Path: "/iam/memberships", Access: httpx.Permitted, Permission: MembershipManage, Handler: s.postMember},
		{Method: "DELETE", Path: "/iam/memberships/{membershipId}", Access: httpx.Permitted, Permission: MembershipManage, Handler: s.deleteMember},
		{Method: "GET", Path: "/iam/role-assignments", Access: httpx.Permitted, Permission: RoleView, Handler: s.getAssignments},
		{Method: "POST", Path: "/iam/role-assignments", Access: httpx.Permitted, Permission: RoleAssign, Handler: s.postAssignment},
		{Method: "DELETE", Path: "/iam/role-assignments/{assignmentId}", Access: httpx.Permitted, Permission: RoleAssign, Handler: s.deleteAssignment},
		{Method: "GET", Path: "/audit/events", Access: httpx.Permitted, Permission: AuditEventView, Handler: s.getAudit},
		{Method: "GET", Path: "/platform/audit/events", Access: httpx.Permitted, Permission: PlatformAuditView, Handler: s.getAudit},
	}
}

func (s *Service) getRoles(w http.ResponseWriter, r *http.Request) error {
	roles, err := s.Roles(r.Context(), FromContext(r.Context()))
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusOK, roles)
}

func (s *Service) getPermissions(w http.ResponseWriter, r *http.Request) error {
	list, err := s.PermissionRegistry(r.Context(), FromContext(r.Context()))
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusOK, list)
}

func (s *Service) getMembers(w http.ResponseWriter, r *http.Request) error {
	c, err := httpx.ParseCursor(r)
	if err != nil {
		return err
	}
	page, err := s.Members(r.Context(), FromContext(r.Context()), c)
	if err != nil {
		return err
	}
	return httpx.Page(w, r, page)
}

func (s *Service) postMember(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[NewMember](w, r)
	if err != nil {
		return err
	}
	out, err := s.AddMember(r.Context(), FromContext(r.Context()), in, r.Header.Get("Idempotency-Key"))
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusCreated, out)
}

func (s *Service) deleteMember(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "membershipId", "member")
	if err != nil {
		return err
	}
	if err := s.RemoveMember(r.Context(), FromContext(r.Context()), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) getAssignments(w http.ResponseWriter, r *http.Request) error {
	c, err := httpx.ParseCursor(r)
	if err != nil {
		return err
	}
	page, err := s.Assignments(r.Context(), FromContext(r.Context()), c)
	if err != nil {
		return err
	}
	return httpx.Page(w, r, page)
}

func (s *Service) postAssignment(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[NewAssignment](w, r)
	if err != nil {
		return err
	}
	out, err := s.Assign(r.Context(), FromContext(r.Context()), in)
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusCreated, out)
}

func (s *Service) deleteAssignment(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "assignmentId", "role assignment")
	if err != nil {
		return err
	}
	if err := s.Unassign(r.Context(), FromContext(r.Context()), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) getAudit(w http.ResponseWriter, r *http.Request) error {
	c, err := httpx.ParseCursor(r)
	if err != nil {
		return err
	}
	page, err := s.AuditTrail(r.Context(), FromContext(r.Context()), c)
	if err != nil {
		return err
	}
	return httpx.Page(w, r, page)
}
