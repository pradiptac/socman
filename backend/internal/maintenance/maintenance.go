// Package maintenance takes requests from residents and staff to the right team and follows them until they
// are solved. It also keeps the equipment of a society, the regular work on it, contracts and spare parts.
// See ADR-0016.
package maintenance

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

type Service struct {
	db    *database.DB
	files document.Store
}

func NewService(db *database.DB, files document.Store) *Service {
	return &Service{db: db, files: files}
}

func (s *Service) Routes() []httpx.Route {
	society := endpoint.Record{Param: "societyId", What: "society"}
	club := endpoint.Record{Param: "clubId", What: "club"}
	category := endpoint.Record{Param: "categoryId", What: "kind of request"}
	subcategory := endpoint.Record{Param: "subcategoryId", What: "detail"}
	request := endpoint.Record{Param: "ticketId", What: "request"}
	task := endpoint.Record{Param: "taskId", What: "step"}
	asset := endpoint.Record{Param: "assetId", What: "equipment"}
	file := endpoint.Record{Param: "assetDocumentId", What: "document"}
	plan := endpoint.Record{Param: "planId", What: "plan"}
	contract := endpoint.Record{Param: "contractId", What: "contract"}
	part := endpoint.Record{Param: "partId", What: "part"}
	route := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.Permitted, Permission: permission, Handler: h}
	}
	view, assign, work, end := authorization.TicketView, authorization.TicketAssign, authorization.TicketWork, authorization.TicketClose
	see, manage, setUp := authorization.AssetView, authorization.AssetManage, authorization.MaintenanceManage
	return []httpx.Route{
		route("GET", "/societies/{societyId}/maintenance-settings", setUp, endpoint.Get(society, s.Settings)),
		route("PUT", "/societies/{societyId}/maintenance-settings", setUp, endpoint.Act(society, s.SetSettings)),
		route("GET", "/societies/{societyId}/maintenance-skills", setUp, endpoint.Get(society, s.Skills)),
		route("PUT", "/societies/{societyId}/maintenance-skills", setUp, endpoint.Act(society, s.SetSkills)),
		route("GET", "/societies/{societyId}/ticket-categories", authorization.CategoryView, endpoint.Get(society, s.Categories)),
		route("POST", "/societies/{societyId}/ticket-categories", setUp, endpoint.Create(society, s.AddCategory)),
		route("PATCH", "/ticket-categories/{categoryId}", setUp, endpoint.Act(category, s.UpdateCategory)),
		route("POST", "/ticket-categories/{categoryId}/subcategories", setUp, endpoint.Create(category, s.AddSubcategory)),
		route("PATCH", "/ticket-subcategories/{subcategoryId}", setUp, endpoint.Act(subcategory, s.UpdateSubcategory)),

		route("GET", "/societies/{societyId}/tickets", view, s.getTickets),
		route("POST", "/societies/{societyId}/tickets", authorization.TicketCreate, endpoint.CreateOnce(society, s.CreateTicket)),
		route("GET", "/societies/{societyId}/work", view, endpoint.Get(society, s.Work)),
		route("GET", "/tickets/{ticketId}", view, endpoint.Get(request, s.Ticket)),
		route("PATCH", "/tickets/{ticketId}", assign, endpoint.Act(request, s.ChangeTicket)),
		route("GET", "/tickets/{ticketId}/workers", assign, endpoint.Get(request, s.Workers)),
		route("POST", "/tickets/{ticketId}/assign", assign, endpoint.Act(request, s.Assign)),
		route("POST", "/tickets/{ticketId}/start", work, endpoint.Do(request, s.Start)),
		route("POST", "/tickets/{ticketId}/complete", work, endpoint.Act(request, s.Complete)),
		route("POST", "/tickets/{ticketId}/close", end, endpoint.Act(request, s.Close)),
		route("POST", "/tickets/{ticketId}/reopen", end, endpoint.Act(request, s.Reopen)),
		// Residents and staff may do these by different permissions, which the service checks.
		route("POST", "/tickets/{ticketId}/cancel", view, endpoint.Act(request, s.Cancel)),
		route("POST", "/tickets/{ticketId}/comments", view, endpoint.Act(request, s.Comment)),
		route("GET", "/tickets/{ticketId}/photos", view, endpoint.Get(request, s.Photos)),
		route("POST", "/tickets/{ticketId}/photos", view, upload(request, s.AddPhoto)),
		route("POST", "/tickets/{ticketId}/tasks", work, endpoint.Create(request, s.AddTask)),
		route("PATCH", "/ticket-tasks/{taskId}", work, endpoint.Act(task, s.CheckTask)),
		route("POST", "/tickets/{ticketId}/work-logs", work, endpoint.CreateOnce(request, s.LogWork)),
		route("POST", "/tickets/{ticketId}/parts", work, endpoint.CreateOnce(request, s.UsePart)),

		route("GET", "/societies/{societyId}/assets", see, s.getAssets),
		route("POST", "/societies/{societyId}/assets", manage, endpoint.Create(society, s.AddAsset)),
		route("GET", "/assets/{assetId}", see, endpoint.Get(asset, s.Asset)),
		route("PATCH", "/assets/{assetId}", manage, endpoint.Act(asset, s.UpdateAsset)),
		route("POST", "/assets/{assetId}/retire", manage, endpoint.Act(asset, s.RetireAsset)),
		route("GET", "/assets/{assetId}/tickets", see, endpoint.Page(asset, s.AssetTickets)),
		route("POST", "/assets/{assetId}/readings", authorization.ReadingRecord, endpoint.CreateOnce(asset, s.AddReading)),
		route("POST", "/assets/{assetId}/documents", manage, upload(asset, s.AddDocument)),
		route("GET", "/asset-documents/{assetDocumentId}", see, endpoint.Get(file, s.OpenDocument)),

		route("GET", "/societies/{societyId}/maintenance-plans", see, endpoint.Get(society, s.Plans)),
		route("POST", "/societies/{societyId}/maintenance-plans", authorization.PlanManage, endpoint.CreateOnce(society, s.AddPlan)),
		route("PATCH", "/maintenance-plans/{planId}", authorization.PlanManage, endpoint.Act(plan, s.UpdatePlan)),
		route("GET", "/societies/{societyId}/service-contracts", authorization.ContractManage, endpoint.Get(society, s.Contracts)),
		route("POST", "/societies/{societyId}/service-contracts", authorization.ContractManage, endpoint.CreateOnce(society, s.AddContract)),
		route("PATCH", "/service-contracts/{contractId}", authorization.ContractManage, endpoint.Act(contract, s.UpdateContract)),

		route("GET", "/societies/{societyId}/spare-parts", authorization.PartView, endpoint.Get(society, s.Parts)),
		route("POST", "/societies/{societyId}/spare-parts", authorization.PartManage, endpoint.Create(society, s.AddPart)),
		route("GET", "/clubs/{clubId}/spare-parts", authorization.PartView, endpoint.Get(club, s.ClubParts)),
		route("POST", "/clubs/{clubId}/spare-parts", authorization.PartManage, endpoint.Create(club, s.AddClubPart)),
		route("PATCH", "/spare-parts/{partId}", authorization.PartManage, endpoint.Act(part, s.UpdatePart)),
		route("GET", "/spare-parts/{partId}/movements", authorization.PartView, endpoint.Page(part, s.Movements)),
		route("POST", "/spare-parts/{partId}/movements", authorization.PartManage, endpoint.CreateOnce(part, s.MovePart)),
	}
}

// inSociety runs fn for a list or a new record of a society, once the principal may do it there.
func (s *Service) inSociety(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string,
	fn func(*dbgen.Queries, dbgen.PlatformSociety, authorization.Resource) error,
) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, id)
		if err != nil {
			return err
		}
		if err := p.Require(permission, tenancy.At(society)); err != nil {
			return err
		}
		return fn(q, society, tenancy.At(society))
	})
}

// inside is inSociety for lists that belong to no team, which everyone who works anywhere in the society
// may read.
func (s *Service) inside(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := tenancy.LoadSociety(ctx, q, p, id); err != nil {
			return err
		}
		if err := p.RequireSomewhere(permission); err != nil {
			return err
		}
		return fn(q)
	})
}

// once runs fn for a new record that a repeated request must not create twice.
func once(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, operation, key string, input any, fn func() (uuid.UUID, error)) (uuid.UUID, error) {
	return idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: operation, TenantID: &p.TenantID, ActorID: p.UserID, Input: input}, fn)
}

func found(err error, p *authorization.Principal, what string, tenantID, societyID uuid.UUID) error {
	if database.IsNoRows(err) || err == nil && (tenantID != p.TenantID || p.SocietyID != uuid.Nil && p.SocietyID != societyID) {
		return apperr.NotFound(what)
	}
	return err
}

// reach checks that a loaded record of the whole society exists, lies in the session's society, and may
// be used.
func reach(err error, p *authorization.Principal, permission, what string, id, tenantID, societyID uuid.UUID) error {
	if err := found(err, p, what, tenantID, societyID); err != nil {
		return err
	}
	return p.Require(permission, authorization.Resource{ID: id, TenantID: tenantID, SocietyID: societyID})
}

// hide turns a refusal into "not found" for someone who may not even see the record.
func hide(p *authorization.Principal, err error, view string, at authorization.Resource, what string) error {
	if errors.Is(err, apperr.Forbidden("")) && !p.Holds(view, at) {
		return apperr.NotFound(what)
	}
	return err
}

// one reports a change that someone else overtook.
func one(n int64, err error) error {
	if err == nil && n == 0 {
		return apperr.StaleVersion()
	}
	return err
}

// field reports a mistake in a single field.
func field(name, message string) error {
	return apperr.Invalid(apperr.Detail{Field: name, Message: message})
}

func record(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action, kind string, societyID, id uuid.UUID, meta map[string]any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: &p.TenantID, SocietyID: &societyID, ActorID: &p.UserID, Action: action,
		ResourceType: kind, ResourceID: &id, Outcome: audit.Success, Metadata: meta,
	})
}
