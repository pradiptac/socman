package maintenance

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
)

// WorkerSkills are the kinds of work that somebody knows. See ADR-0070.
type WorkerSkills struct {
	UserID      uuid.UUID   `json:"user_id"`
	Name        string      `json:"name"`
	CategoryIDs []uuid.UUID `json:"category_ids"`
}

func (s *Service) Skills(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []WorkerSkills, err error) {
	err = s.inSociety(ctx, p, societyID, authorization.MaintenanceManage, func(q *dbgen.Queries, _ dbgen.PlatformSociety, _ authorization.Resource) error {
		rows, err := q.ListSkilledWorkers(ctx, societyID)
		out = httpx.Convert(rows, func(r dbgen.ListSkilledWorkersRow) WorkerSkills {
			return WorkerSkills{r.ID, r.DisplayName, r.Categories}
		})
		return err
	})
	return out, err
}

type SkillsChange struct {
	UserID      uuid.UUID   `json:"user_id"`
	CategoryIDs []uuid.UUID `json:"category_ids"`
}

// SetSkills replaces what one person knows. It counts for requests that are given out from now on.
func (s *Service) SetSkills(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in SkillsChange) error {
	return s.inSociety(ctx, p, societyID, authorization.MaintenanceManage, func(q *dbgen.Queries, _ dbgen.PlatformSociety, at authorization.Resource) error {
		people, err := q.ListSkilledWorkers(ctx, societyID)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(people, func(r dbgen.ListSkilledWorkersRow) bool { return r.ID == in.UserID }) {
			return apperr.Invalid(apperr.Detail{Field: "user_id", Message: "Choose somebody from the list."})
		}
		categories, err := q.ListTicketCategories(ctx, societyID)
		if err != nil {
			return err
		}
		if err := q.ClearSkills(ctx, dbgen.ClearSkillsParams{SocietyID: societyID, UserID: in.UserID}); err != nil {
			return err
		}
		slices.SortFunc(in.CategoryIDs, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
		for _, id := range slices.Compact(in.CategoryIDs) {
			if !slices.ContainsFunc(categories, func(c dbgen.ListTicketCategoriesRow) bool { return c.ID == id }) {
				return apperr.Invalid(apperr.Detail{Field: "category_ids", Message: "Choose kinds of work from the list."})
			}
			if err := q.AddSkill(ctx, dbgen.AddSkillParams{UserID: in.UserID, CategoryID: id, TenantID: at.TenantID, SocietyID: societyID}); err != nil {
				return err
			}
		}
		return record(ctx, q, p, "maintenance.skills.update", "user", societyID, in.UserID, map[string]any{"category_ids": in.CategoryIDs})
	})
}
