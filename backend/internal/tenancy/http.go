package tenancy

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
)

func (s *Service) Routes() []httpx.Route {
	view, manage, suspend := authorization.PlatformTenantView, authorization.PlatformTenantManage, authorization.PlatformTenantSuspend
	return []httpx.Route{
		{Method: "GET", Path: "/platform/tenants", Access: httpx.Permitted, Permission: view, Handler: s.getTenants},
		{Method: "POST", Path: "/platform/tenants", Access: httpx.Permitted, Permission: manage, Handler: s.postTenant},
		{Method: "GET", Path: "/platform/tenants/{tenantId}", Access: httpx.Permitted, Permission: view, Handler: s.getTenant},
		{Method: "PATCH", Path: "/platform/tenants/{tenantId}", Access: httpx.Permitted, Permission: manage, Handler: s.patchTenant},
		{Method: "POST", Path: "/platform/tenants/{tenantId}/suspend", Access: httpx.Permitted, Permission: suspend, Handler: s.postSuspend},
		{Method: "POST", Path: "/platform/tenants/{tenantId}/activate", Access: httpx.Permitted, Permission: suspend, Handler: s.postActivate},
		{Method: "GET", Path: "/tenants/{tenantId}/societies", Access: httpx.Permitted, Permission: authorization.TenantSocietyView, Handler: s.getSocieties},
		{Method: "POST", Path: "/tenants/{tenantId}/societies", Access: httpx.Permitted, Permission: authorization.TenantSocietyCreate, Handler: s.postSociety},
		{Method: "GET", Path: "/societies/{societyId}", Access: httpx.Permitted, Permission: authorization.SocietySettingsView, Handler: s.getSociety},
		{Method: "PATCH", Path: "/societies/{societyId}", Access: httpx.Permitted, Permission: authorization.SocietySettingsManage, Handler: s.patchSociety},
	}
}

// respond answers with what fn returns for the record named in the path.
func respond[T any](w http.ResponseWriter, r *http.Request, param, what string, status int,
	fn func(context.Context, *authorization.Principal, uuid.UUID) (T, error),
) error {
	id, err := httpx.PathID(r, param, what)
	if err != nil {
		return err
	}
	out, err := fn(r.Context(), authorization.FromContext(r.Context()), id)
	if err != nil {
		return err
	}
	return httpx.OK(w, r, status, out)
}

func (s *Service) getTenants(w http.ResponseWriter, r *http.Request) error {
	c, err := httpx.ParseCursor(r)
	if err != nil {
		return err
	}
	page, err := s.Tenants(r.Context(), authorization.FromContext(r.Context()), c)
	if err != nil {
		return err
	}
	return httpx.Page(w, r, page)
}

func (s *Service) postTenant(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[NewTenant](w, r)
	if err != nil {
		return err
	}
	out, err := s.CreateTenant(r.Context(), authorization.FromContext(r.Context()), in, r.Header.Get("Idempotency-Key"))
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusCreated, out)
}

func (s *Service) getTenant(w http.ResponseWriter, r *http.Request) error {
	return respond(w, r, "tenantId", "customer account", http.StatusOK, s.Tenant)
}

func (s *Service) patchTenant(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[TenantChange](w, r)
	if err != nil {
		return err
	}
	return respond(w, r, "tenantId", "customer account", http.StatusOK,
		func(ctx context.Context, p *authorization.Principal, id uuid.UUID) (Tenant, error) {
			return s.UpdateTenant(ctx, p, id, in)
		})
}

func (s *Service) postSuspend(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[struct {
		Reason string `json:"reason"`
	}](w, r)
	if err != nil {
		return err
	}
	return respond(w, r, "tenantId", "customer account", http.StatusOK,
		func(ctx context.Context, p *authorization.Principal, id uuid.UUID) (Tenant, error) {
			return s.Suspend(ctx, p, id, in.Reason)
		})
}

func (s *Service) postActivate(w http.ResponseWriter, r *http.Request) error {
	return respond(w, r, "tenantId", "customer account", http.StatusOK, s.Activate)
}

func (s *Service) getSocieties(w http.ResponseWriter, r *http.Request) error {
	c, err := httpx.ParseCursor(r)
	if err != nil {
		return err
	}
	id, err := httpx.PathID(r, "tenantId", "customer account")
	if err != nil {
		return err
	}
	page, err := s.Societies(r.Context(), authorization.FromContext(r.Context()), id, c)
	if err != nil {
		return err
	}
	return httpx.Page(w, r, page)
}

func (s *Service) postSociety(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[NewSociety](w, r)
	if err != nil {
		return err
	}
	return respond(w, r, "tenantId", "customer account", http.StatusCreated,
		func(ctx context.Context, p *authorization.Principal, id uuid.UUID) (Society, error) {
			return s.CreateSociety(ctx, p, id, in, r.Header.Get("Idempotency-Key"))
		})
}

func (s *Service) getSociety(w http.ResponseWriter, r *http.Request) error {
	return respond(w, r, "societyId", "society", http.StatusOK, s.Society)
}

func (s *Service) patchSociety(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[SocietyChange](w, r)
	if err != nil {
		return err
	}
	return respond(w, r, "societyId", "society", http.StatusOK,
		func(ctx context.Context, p *authorization.Principal, id uuid.UUID) (Society, error) {
			return s.UpdateSociety(ctx, p, id, in)
		})
}
