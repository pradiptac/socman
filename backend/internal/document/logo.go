package document

import (
	"context"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// The logo of a society, which stands on its screens, letters and bills. See ADR-0091.

var society = endpoint.Record{Param: "societyId", What: "society"}

func logoRoutes(shelf Shelf) []httpx.Route {
	manage := authorization.SocietySettingsManage
	return []httpx.Route{
		// Everybody who is signed in to the society sees it above every screen.
		{Method: "GET", Path: "/societies/{societyId}/logo", Access: httpx.SignedIn, Handler: shelf.Fetch(society, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (*uuid.UUID, error) {
			r, err := tenancy.LoadSociety(ctx, q, p, id)
			return r.LogoFileID, err
		})},
		{Method: "PUT", Path: "/societies/{societyId}/logo", Access: httpx.Permitted, Permission: manage, Handler: shelf.AttachPhoto(society,
			func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (uuid.UUID, error) {
				_, err := manageable(ctx, q, p, id)
				return id, err
			}, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id, fileID uuid.UUID) error {
				return setLogo(ctx, q, p, id, &fileID)
			})},
		{Method: "DELETE", Path: "/societies/{societyId}/logo", Access: httpx.Permitted, Permission: manage, Handler: endpoint.Do(society, func(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
			return shelf.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
				r, err := manageable(ctx, q, p, id)
				if err == nil && r.LogoFileID == nil {
					err = apperr.NotFound("logo")
				}
				if err != nil {
					return err
				}
				return setLogo(ctx, q, p, id, nil)
			})
		})},
	}
}

func manageable(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (dbgen.PlatformSociety, error) {
	r, err := tenancy.LoadSociety(ctx, q, p, id)
	if err != nil {
		return r, err
	}
	return r, p.Require(authorization.SocietySettingsManage, tenancy.At(r))
}

func setLogo(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, fileID *uuid.UUID) error {
	r, err := manageable(ctx, q, p, id)
	if err != nil {
		return err
	}
	if err := q.SetSocietyLogo(ctx, dbgen.SetSocietyLogoParams{FileID: fileID, ID: id}); err != nil {
		return err
	}
	action := "society.settings.set_logo"
	if fileID == nil {
		action = "society.settings.remove_logo"
	}
	return audit.Record(ctx, q, audit.Event{
		TenantID: &r.TenantID, SocietyID: &id, ActorID: &p.UserID, Action: action, ResourceType: "society", ResourceID: &id, Outcome: audit.Success,
		Metadata: map[string]any{"target": r.Name},
	})
}
