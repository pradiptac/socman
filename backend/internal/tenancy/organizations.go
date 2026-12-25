package tenancy

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// Organization is a company inside an account that runs some of its societies. A reseller has several.
type Organization struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	Status       string    `json:"status"`
	SocietyCount int64     `json:"society_count"`
	Version      int32     `json:"version"`
}

func (s *Service) Organizations(ctx context.Context, p *authorization.Principal, tenantID uuid.UUID) (list []Organization, err error) {
	if err := tenantHere(p, tenantID); err != nil {
		return nil, err
	}
	if err := p.Require(authorization.TenantSocietyView, p.Here()); err != nil {
		return nil, err
	}
	err = s.db.TenantTx(ctx, tenantID, func(q *dbgen.Queries) error {
		rows, err := q.ListOrganizations(ctx, tenantID)
		list = httpx.Convert(rows, func(r dbgen.ListOrganizationsRow) Organization {
			return Organization{r.ID, r.Name, r.Status, r.SocietyCount, r.Version}
		})
		return err
	})
	return list, err
}

type NewOrganization struct {
	Name string `json:"name"`
}

func (s *Service) CreateOrganization(ctx context.Context, p *authorization.Principal, tenantID uuid.UUID, in NewOrganization) (id uuid.UUID, err error) {
	if err := tenantHere(p, tenantID); err != nil {
		return id, err
	}
	if err := p.Require(authorization.OrganizationManage, p.Here()); err != nil {
		return id, err
	}
	var v validate.Validator
	v.Text("name", in.Name, 200)
	if err := v.Err(); err != nil {
		return id, err
	}
	err = s.db.TenantTx(ctx, tenantID, func(q *dbgen.Queries) error {
		o, err := q.CreateOrganization(ctx, dbgen.CreateOrganizationParams{TenantID: tenantID, Name: strings.TrimSpace(in.Name)})
		if err != nil {
			return explainOrganization(err)
		}
		id = o.ID
		return recordOrganization(ctx, q, p, "tenant.organization.create", o, map[string]any{})
	})
	return id, err
}

type OrganizationChange struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Version int32  `json:"version"`
}

func (s *Service) UpdateOrganization(ctx context.Context, p *authorization.Principal, id uuid.UUID, in OrganizationChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		before, err := q.GetOrganization(ctx, id)
		if database.IsNoRows(err) {
			return apperr.NotFound("company")
		}
		if err != nil {
			return err
		}
		if err := p.Require(authorization.OrganizationManage, authorization.Resource{ID: id, TenantID: before.TenantID}); err != nil {
			return err
		}
		var v validate.Validator
		v.Text("name", in.Name, 200)
		v.OneOf("status", in.Status, "active", "archived")
		if err := v.Err(); err != nil {
			return err
		}
		after, err := q.UpdateOrganization(ctx, dbgen.UpdateOrganizationParams{Name: strings.TrimSpace(in.Name), Status: in.Status, ID: id, Version: in.Version})
		if database.IsNoRows(err) {
			return apperr.StaleVersion()
		}
		if err != nil {
			return explainOrganization(err)
		}
		return recordOrganization(ctx, q, p, "tenant.organization.update", after, audit.Changes("name", before.Name, after.Name, "status", before.Status, after.Status))
	})
}

type Placement struct {
	// OrganizationID is null for a society that the account runs itself.
	OrganizationID *uuid.UUID `json:"organization_id"`
	Version        int32      `json:"version"`
}

// PlaceSociety says which company of the account runs a society.
func (s *Service) PlaceSociety(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Placement) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		before, err := LoadSociety(ctx, q, p, id)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.OrganizationManage, At(before)); err != nil {
			return err
		}
		name := ""
		if in.OrganizationID != nil {
			o, err := q.GetOrganization(ctx, *in.OrganizationID)
			if database.IsNoRows(err) || err == nil && o.Status != "active" {
				return apperr.Invalid(apperr.Detail{Field: "organization_id", Message: "Choose an active company of this account."})
			}
			if err != nil {
				return err
			}
			name = o.Name
		}
		r, err := q.SetSocietyOrganization(ctx, dbgen.SetSocietyOrganizationParams{OrganizationID: in.OrganizationID, ID: id, Version: in.Version})
		if database.IsNoRows(err) {
			return apperr.StaleVersion()
		}
		if err != nil {
			return err
		}
		return recordSociety(ctx, q, p, "tenant.society.place", r, map[string]any{"organization": name})
	})
}

func explainOrganization(err error) error {
	if database.IsUniqueViolation(err) {
		return apperr.Invalid(apperr.Detail{Field: "name", Message: "Another company already has this name."})
	}
	return err
}

func recordOrganization(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action string, o dbgen.PlatformOrganization, meta map[string]any) error {
	meta["target"] = o.Name
	return audit.Record(ctx, q, audit.Event{
		TenantID: &o.TenantID, ActorID: &p.UserID, Action: action,
		ResourceType: "organization", ResourceID: &o.ID, Outcome: audit.Success, Metadata: meta,
	})
}
