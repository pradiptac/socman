package tenancy

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
)

var (
	account = endpoint.Record{Param: "tenantId", What: "customer account"}
	society = endpoint.Record{Param: "societyId", What: "society"}
	company = endpoint.Record{Param: "organizationId", What: "company"}
	link    = endpoint.Record{Param: "managementLinkId", What: "management agreement"}
)

func (s *Service) Routes() []httpx.Route {
	view, manage, suspend := authorization.PlatformTenantView, authorization.PlatformTenantManage, authorization.PlatformTenantSuspend
	return append(s.setupRoutes(), []httpx.Route{
		{Method: "GET", Path: "/platform/tenants", Access: httpx.Permitted, Permission: view, Handler: s.getTenants},
		{Method: "POST", Path: "/platform/tenants", Access: httpx.Permitted, Permission: manage, Handler: s.postTenant},
		{Method: "GET", Path: "/platform/tenants/{tenantId}", Access: httpx.Permitted, Permission: view, Handler: endpoint.Get(account, s.Tenant)},
		{Method: "PATCH", Path: "/platform/tenants/{tenantId}", Access: httpx.Permitted, Permission: manage, Handler: endpoint.Change(account, s.UpdateTenant)},
		{Method: "POST", Path: "/platform/tenants/{tenantId}/suspend", Access: httpx.Permitted, Permission: suspend, Handler: endpoint.Change(account, s.Suspend)},
		{Method: "POST", Path: "/platform/tenants/{tenantId}/activate", Access: httpx.Permitted, Permission: suspend, Handler: endpoint.Get(account, s.Activate)},
		{Method: "GET", Path: "/tenants/{tenantId}", Access: httpx.Permitted, Permission: authorization.TenantSocietyView, Handler: endpoint.Get(account, s.Account)},
		{Method: "GET", Path: "/tenants/{tenantId}/societies", Access: httpx.Permitted, Permission: authorization.TenantSocietyView, Handler: endpoint.Page(account, s.Societies)},
		{Method: "POST", Path: "/tenants/{tenantId}/societies", Access: httpx.Permitted, Permission: authorization.TenantSocietyCreate, Handler: s.postSociety},
		{Method: "GET", Path: "/societies/{societyId}", Access: httpx.Permitted, Permission: authorization.SocietySettingsView, Handler: endpoint.Get(society, s.Society)},
		{Method: "PATCH", Path: "/societies/{societyId}", Access: httpx.Permitted, Permission: authorization.SocietySettingsManage, Handler: endpoint.Change(society, s.UpdateSociety)},
		{Method: "GET", Path: "/tenants/{tenantId}/organizations", Access: httpx.Permitted, Permission: authorization.TenantSocietyView, Handler: endpoint.Get(account, s.Organizations)},
		{Method: "POST", Path: "/tenants/{tenantId}/organizations", Access: httpx.Permitted, Permission: authorization.OrganizationManage, Handler: endpoint.Create(account, s.CreateOrganization)},
		{Method: "PATCH", Path: "/organizations/{organizationId}", Access: httpx.Permitted, Permission: authorization.OrganizationManage, Handler: endpoint.Act(company, s.UpdateOrganization)},
		{Method: "PUT", Path: "/societies/{societyId}/organization", Access: httpx.Permitted, Permission: authorization.OrganizationManage, Handler: endpoint.Act(society, s.PlaceSociety)},
		{Method: "GET", Path: "/societies/{societyId}/management-links", Access: httpx.Permitted, Permission: authorization.SocietySettingsView, Handler: endpoint.Get(society, s.SocietyLinks)},
		{Method: "POST", Path: "/societies/{societyId}/management-links", Access: httpx.Permitted, Permission: authorization.SocietyManagement, Handler: endpoint.Create(society, s.OfferLink)},
		{Method: "POST", Path: "/management-links/{managementLinkId}/end", Access: httpx.Permitted, Permission: authorization.SocietyManagement, Handler: endpoint.Act(link, s.EndLink)},
		{Method: "GET", Path: "/tenants/{tenantId}/management-links", Access: httpx.Permitted, Permission: authorization.TenantSocietyView, Handler: endpoint.Get(account, s.CompanyLinks)},
		{Method: "POST", Path: "/management-links/{managementLinkId}/accept", Access: httpx.Permitted, Permission: authorization.ManagementManage, Handler: endpoint.Do(link, s.AcceptLink)},
		{Method: "POST", Path: "/management-links/{managementLinkId}/decline", Access: httpx.Permitted, Permission: authorization.ManagementManage, Handler: endpoint.Act(link, s.LeaveLink)},
		{Method: "POST", Path: "/management-links/{managementLinkId}/staff", Access: httpx.Permitted, Permission: authorization.ManagementManage, Handler: endpoint.Create(link, s.SendStaff)},
		{Method: "DELETE", Path: "/management-links/{managementLinkId}/staff/{userId}", Access: httpx.Permitted, Permission: authorization.ManagementManage, Handler: s.deleteStaff},
	}...)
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

func (s *Service) postSociety(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[NewSociety](w, r)
	if err != nil {
		return err
	}
	id, err := httpx.PathID(r, account.Param, account.What)
	if err != nil {
		return err
	}
	out, err := s.CreateSociety(r.Context(), authorization.FromContext(r.Context()), id, in, r.Header.Get("Idempotency-Key"))
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusCreated, out)
}

func (s *Service) deleteStaff(w http.ResponseWriter, r *http.Request) error {
	user, err := httpx.PathID(r, "userId", "person")
	if err != nil {
		return err
	}
	return endpoint.Do(link, func(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
		return s.RecallStaff(ctx, p, id, user)
	})(w, r)
}
