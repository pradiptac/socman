// Package tenancy manages customer accounts and their societies.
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
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
	"github.com/pradiptac/socman/backend/internal/platform/language"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

type Service struct {
	db      *database.DB
	members *authorization.Service
}

func NewService(db *database.DB, members *authorization.Service) *Service {
	return &Service{db: db, members: members}
}

type Tenant struct {
	ID              uuid.UUID `json:"id"`
	Code            string    `json:"code"`
	Name            string    `json:"name"`
	Type            string    `json:"tenant_type"`
	Status          string    `json:"status"`
	StatusReason    *string   `json:"status_reason"`
	Timezone        string    `json:"timezone"`
	DefaultCurrency string    `json:"default_currency"`
	Version         int32     `json:"version"`
	CreatedAt       time.Time `json:"created_at"`
}

func toTenant(t dbgen.PlatformTenant) Tenant {
	return Tenant{t.ID, t.Code, t.Name, t.TenantType, t.Status, t.StatusReason, t.Timezone, t.DefaultCurrency, t.Version, t.CreatedAt}
}

type TenantListItem struct {
	Tenant
	SocietyCount int64 `json:"society_count"`
	// Subscription is the state of what they pay for.
	Subscription string  `json:"subscription_status"`
	PlanName     *string `json:"plan_name"`
}

func (s *Service) Tenants(ctx context.Context, p *authorization.Principal, c httpx.Cursor) (page httpx.PageOf[TenantListItem], err error) {
	if err := p.Require(authorization.PlatformTenantView, authorization.Resource{}); err != nil {
		return page, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		rows, err := q.ListTenants(ctx, dbgen.ListTenantsParams{BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListTenantsRow) (time.Time, uuid.UUID) {
				return r.PlatformTenant.CreatedAt, r.PlatformTenant.ID
			},
			func(r dbgen.ListTenantsRow) TenantListItem {
				return TenantListItem{toTenant(r.PlatformTenant), r.SocietyCount, r.SubscriptionStatus, r.PlanName}
			})
		return err
	})
	return page, err
}

func (s *Service) Tenant(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Tenant, err error) {
	if err := p.Require(authorization.PlatformTenantView, authorization.Resource{}); err != nil {
		return out, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		t, err := q.GetTenant(ctx, id)
		if database.IsNoRows(err) {
			return apperr.NotFound("customer account")
		}
		out = toTenant(t)
		return err
	})
	return out, err
}

// Account is what the people of a customer account see of it.
type Account struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	// Code is what a society enters to let the account manage it.
	Code      string `json:"code"`
	MayManage bool   `json:"may_manage_others"`
}

func (s *Service) Account(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Account, err error) {
	if err := tenantHere(p, id); err != nil {
		return out, err
	}
	if err := p.Require(authorization.TenantSocietyView, p.Here()); err != nil {
		return out, err
	}
	err = s.db.TenantTx(ctx, id, func(q *dbgen.Queries) error {
		t, err := q.GetTenant(ctx, id)
		out = Account{t.ID, t.Name, t.Code, t.TenantType != "direct_customer"}
		return err
	})
	return out, err
}

type NewTenant struct {
	Code            string `json:"code"`
	Name            string `json:"name"`
	Type            string `json:"tenant_type"`
	Timezone        string `json:"timezone"`
	DefaultCurrency string `json:"default_currency"`
	// The first administrator, who receives an invitation. Without one nobody could enter the account.
	AdminEmail string `json:"admin_email"`
	AdminName  string `json:"admin_name"`
}

// CreateTenant onboards a customer in one transaction: the account, its first administrator and the
// invitation.
func (s *Service) CreateTenant(ctx context.Context, p *authorization.Principal, in NewTenant, idempotencyKey string) (out Tenant, err error) {
	if err := p.Require(authorization.PlatformTenantManage, authorization.Resource{}); err != nil {
		return out, err
	}
	var v validate.Validator
	v.Code("code", in.Code)
	v.Text("name", in.Name, 200)
	v.OneOf("tenant_type", in.Type, "direct_customer", "reseller", "management_company")
	v.Timezone("timezone", in.Timezone)
	v.Currency("default_currency", in.DefaultCurrency)
	v.Email("admin_email", in.AdminEmail)
	v.Text("admin_name", in.AdminName, 120)
	v.Check(!strings.EqualFold(in.AdminEmail, p.Email), "admin_email", "Choose someone other than yourself.")
	if err := v.Err(); err != nil {
		return out, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) (err error) {
		out, err = idempotency.Do(ctx, q, idempotency.Request{Key: idempotencyKey, Operation: "platform.tenant.create", ActorID: p.UserID, Input: in},
			func() (Tenant, error) {
				t, err := q.CreateTenant(ctx, dbgen.CreateTenantParams{
					Code: in.Code, Name: strings.TrimSpace(in.Name),
					TenantType: in.Type, Timezone: in.Timezone, DefaultCurrency: in.DefaultCurrency,
				})
				if database.IsUniqueViolation(err) {
					return Tenant{}, apperr.Invalid(apperr.Detail{Field: "code", Message: "This code is already used."})
				}
				if err != nil {
					return Tenant{}, err
				}
				if _, err := s.members.AddMemberTx(ctx, q, p.UserID, t.ID, uuid.Nil, authorization.NewMember{
					Email: in.AdminEmail, DisplayName: in.AdminName, Roles: []string{"tenant_admin"},
				}); err != nil {
					return Tenant{}, err
				}
				return toTenant(t), s.recordPlatform(ctx, q, p, "platform.tenant.create", t.ID, map[string]any{"code": t.Code})
			})
		return err
	})
	return out, err
}

type TenantChange struct {
	Name     string `json:"name"`
	Timezone string `json:"timezone"`
	Version  int32  `json:"version"`
}

func (s *Service) UpdateTenant(ctx context.Context, p *authorization.Principal, id uuid.UUID, in TenantChange) (out Tenant, err error) {
	if err := p.Require(authorization.PlatformTenantManage, authorization.Resource{}); err != nil {
		return out, err
	}
	var v validate.Validator
	v.Text("name", in.Name, 200)
	v.Timezone("timezone", in.Timezone)
	if err := v.Err(); err != nil {
		return out, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		before, err := q.GetTenant(ctx, id)
		if database.IsNoRows(err) {
			return apperr.NotFound("customer account")
		}
		if err != nil {
			return err
		}
		t, err := q.UpdateTenant(ctx, dbgen.UpdateTenantParams{Name: strings.TrimSpace(in.Name), Timezone: in.Timezone, ID: id, Version: in.Version})
		if database.IsNoRows(err) {
			return apperr.StaleVersion()
		}
		if err != nil {
			return err
		}
		out = toTenant(t)
		return s.recordPlatform(ctx, q, p, "platform.tenant.update", id, audit.Changes(
			"name", before.Name, t.Name, "timezone", before.Timezone, t.Timezone))
	})
	return out, err
}

type Reason struct {
	Reason string `json:"reason"`
}

// Suspend stops changes in the account and keeps its records readable.
func (s *Service) Suspend(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Reason) (Tenant, error) {
	var v validate.Validator
	v.Text("reason", in.Reason, 500)
	if err := v.Err(); err != nil {
		return Tenant{}, err
	}
	return s.setStatus(ctx, p, id, "suspended", &in.Reason, "provisioning", "active")
}

func (s *Service) Activate(ctx context.Context, p *authorization.Principal, id uuid.UUID) (Tenant, error) {
	return s.setStatus(ctx, p, id, "active", nil, "provisioning", "suspended")
}

func (s *Service) setStatus(ctx context.Context, p *authorization.Principal, id uuid.UUID, status string, reason *string, from ...string) (out Tenant, err error) {
	if err := p.Require(authorization.PlatformTenantSuspend, authorization.Resource{}); err != nil {
		return out, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		before, err := q.GetTenant(ctx, id)
		if database.IsNoRows(err) {
			return apperr.NotFound("customer account")
		}
		if err != nil {
			return err
		}
		t, err := q.SetTenantStatus(ctx, dbgen.SetTenantStatusParams{Status: status, Reason: reason, ID: id, FromStatuses: from})
		if database.IsNoRows(err) {
			return apperr.Conflict("INVALID_TRANSITION", "This account is "+before.Status+" and cannot become "+status+".")
		}
		if err != nil {
			return err
		}
		out = toTenant(t)
		return s.recordPlatform(ctx, q, p, "platform.tenant.status", id, map[string]any{"from": before.Status, "to": status, "reason": reason})
	})
	return out, err
}

func (s *Service) recordPlatform(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action string, tenantID uuid.UUID, meta map[string]any) error {
	return audit.Record(ctx, q, audit.Event{
		ActorID: &p.UserID, Action: action, ResourceType: "tenant",
		ResourceID: &tenantID, Outcome: audit.Success, Metadata: meta,
	})
}

type Society struct {
	ID       uuid.UUID `json:"id"`
	TenantID uuid.UUID `json:"tenant_id"`
	// The company in the same account that runs it, if any.
	OrganizationID     *uuid.UUID `json:"organization_id"`
	Code               string     `json:"code"`
	Name               string     `json:"name"`
	RegisteredName     *string    `json:"registered_name"`
	RegistrationNumber *string    `json:"registration_number"`
	JurisdictionCode   string     `json:"jurisdiction_code"`
	Timezone           string     `json:"timezone"`
	Currency           string     `json:"currency"`
	// Language is what people see who chose none.
	Language  string    `json:"language"`
	Status    string    `json:"status"`
	Version   int32     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
}

func toSociety(r dbgen.PlatformSociety) Society {
	return Society{
		r.ID, r.TenantID, r.OrganizationID, r.Code, r.Name, r.RegisteredName, r.RegistrationNumber, r.JurisdictionCode,
		r.Timezone, r.Currency, r.Language, r.Status, r.Version, r.CreatedAt,
	}
}

// tenantHere rejects a tenant ID from the path that is not the one the session works in.
func tenantHere(p *authorization.Principal, id uuid.UUID) error {
	if id != p.TenantID {
		return apperr.NotFound("customer account")
	}
	return nil
}

func (s *Service) Societies(ctx context.Context, p *authorization.Principal, tenantID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[Society], err error) {
	if err := tenantHere(p, tenantID); err != nil {
		return page, err
	}
	if err := p.Require(authorization.TenantSocietyView, authorization.Resource{TenantID: tenantID, SocietyID: p.SocietyID}); err != nil {
		return page, err
	}
	err = s.db.TenantTx(ctx, tenantID, func(q *dbgen.Queries) error {
		rows, err := q.ListSocieties(ctx, dbgen.ListSocietiesParams{TenantID: tenantID, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c,
			func(r dbgen.PlatformSociety) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID }, toSociety)
		return err
	})
	return page, err
}

type NewSociety struct {
	Code             string `json:"code"`
	Name             string `json:"name"`
	JurisdictionCode string `json:"jurisdiction_code"`
	Timezone         string `json:"timezone"`
	Currency         string `json:"currency"`
}

func (s *Service) CreateSociety(ctx context.Context, p *authorization.Principal, tenantID uuid.UUID, in NewSociety, idempotencyKey string) (out Society, err error) {
	if err := tenantHere(p, tenantID); err != nil {
		return out, err
	}
	if err := p.Require(authorization.TenantSocietyCreate, p.Here()); err != nil {
		return out, err
	}
	var v validate.Validator
	v.Code("code", in.Code)
	v.Text("name", in.Name, 200)
	v.Jurisdiction("jurisdiction_code", in.JurisdictionCode)
	v.Timezone("timezone", in.Timezone)
	v.Currency("currency", in.Currency)
	if err := v.Err(); err != nil {
		return out, err
	}
	err = s.db.TenantTx(ctx, tenantID, func(q *dbgen.Queries) (err error) {
		out, err = idempotency.Do(ctx, q, idempotency.Request{
			Key: idempotencyKey, Operation: "tenant.society.create",
			TenantID: &tenantID, ActorID: p.UserID, Input: in,
		},
			func() (Society, error) {
				r, err := q.CreateSociety(ctx, dbgen.CreateSocietyParams{
					TenantID: tenantID, Code: in.Code,
					Name: strings.TrimSpace(in.Name), JurisdictionCode: in.JurisdictionCode, Timezone: in.Timezone, Currency: in.Currency,
				})
				if database.IsUniqueViolation(err) {
					return Society{}, apperr.Invalid(apperr.Detail{Field: "code", Message: "This code is already used."})
				}
				if err != nil {
					return Society{}, err
				}
				return toSociety(r), recordSociety(ctx, q, p, "tenant.society.create", r, map[string]any{"code": r.Code})
			})
		return err
	})
	return out, err
}

func (s *Service) Society(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Society, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := LoadSociety(ctx, q, p, id)
		if err != nil {
			return err
		}
		out = toSociety(r)
		return p.Require(authorization.SocietySettingsView, At(r))
	})
	return out, err
}

type SocietyChange struct {
	Name               string  `json:"name"`
	RegisteredName     *string `json:"registered_name"`
	RegistrationNumber *string `json:"registration_number"`
	Timezone           string  `json:"timezone"`
	// Language stays as it is when it is left out.
	Language string `json:"language"`
	Version  int32  `json:"version"`
}

func (s *Service) UpdateSociety(ctx context.Context, p *authorization.Principal, id uuid.UUID, in SocietyChange) (out Society, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		before, err := LoadSociety(ctx, q, p, id)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.SocietySettingsManage, At(before)); err != nil {
			return err
		}
		var v validate.Validator
		v.Text("name", in.Name, 200)
		v.Timezone("timezone", in.Timezone)
		if in.Language == "" {
			in.Language = before.Language
		}
		v.Check(language.Known(in.Language), "language", "Choose one of the languages.")
		v.Check(len(text(in.RegisteredName)) <= 300, "registered_name", "This is too long.")
		v.Check(len(text(in.RegistrationNumber)) <= 100, "registration_number", "This is too long.")
		if err := v.Err(); err != nil {
			return err
		}
		r, err := q.UpdateSociety(ctx, dbgen.UpdateSocietyParams{
			Name: strings.TrimSpace(in.Name), RegisteredName: in.RegisteredName,
			RegistrationNumber: in.RegistrationNumber, Timezone: in.Timezone, Language: in.Language, ID: id, Version: in.Version,
		})
		if database.IsNoRows(err) {
			return apperr.StaleVersion()
		}
		if err != nil {
			return err
		}
		out = toSociety(r)
		return recordSociety(ctx, q, p, "society.settings.update", r, audit.Changes(
			"name", before.Name, r.Name, "timezone", before.Timezone, r.Timezone, "language", before.Language, r.Language,
			"registered_name", text(before.RegisteredName), text(r.RegisteredName),
			"registration_number", text(before.RegistrationNumber), text(r.RegistrationNumber)))
	})
	return out, err
}

// LoadSociety reads a society that the principal's session reaches. The caller checks the permission.
func LoadSociety(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (dbgen.PlatformSociety, error) {
	r, err := q.GetSociety(ctx, id)
	if database.IsNoRows(err) || err == nil && p.SocietyID != uuid.Nil && p.SocietyID != id {
		return r, apperr.NotFound("society")
	}
	return r, err
}

// At is the society as a place where things are.
func At(r dbgen.PlatformSociety) authorization.Resource {
	return authorization.Resource{ID: r.ID, TenantID: r.TenantID, SocietyID: r.ID}
}

func recordSociety(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action string, r dbgen.PlatformSociety, meta map[string]any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: &r.TenantID, SocietyID: &r.ID, ActorID: &p.UserID, Action: action,
		ResourceType: "society", ResourceID: &r.ID, Outcome: audit.Success, Metadata: meta,
	})
}

func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
