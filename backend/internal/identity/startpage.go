package identity

import (
	"context"
	"regexp"
	"slices"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// StartPage is how somebody arranged their first screen in one society. The web knows what the parts are and shows only
// those that the person may open, so an entry here gives access to nothing.
type StartPage struct {
	// Parts are in the order that the person wants. What is missing comes after them.
	Parts  []string `json:"parts"`
	Hidden []string `json:"hidden"`
}

var partName = regexp.MustCompile(`^[a-z][a-z_]{0,39}$`)

func (s *Service) StartPage(ctx context.Context, p *authorization.Principal) (out StartPage, err error) {
	out = StartPage{[]string{}, []string{}}
	if p.SocietyID == uuid.Nil {
		return out, nil
	}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		row, err := q.GetStartPage(ctx, dbgen.GetStartPageParams{UserID: p.UserID, SocietyID: p.SocietyID})
		if database.IsNoRows(err) {
			return nil
		}
		out = StartPage(row)
		return err
	})
	return out, err
}

func (s *Service) SetStartPage(ctx context.Context, p *authorization.Principal, in StartPage) error {
	if p.SocietyID == uuid.Nil {
		return apperr.Conflict("NO_SOCIETY", "Choose a society first.")
	}
	var v validate.Validator
	for field, list := range map[string][]string{"parts": in.Parts, "hidden": in.Hidden} {
		v.Check(list != nil && len(list) <= 30, field, "Choose at most 30 parts.")
		for i, name := range list {
			v.Check(partName.MatchString(name) && !slices.Contains(list[:i], name), field, "Choose parts from the list, each once.")
		}
	}
	if err := v.Err(); err != nil {
		return err
	}
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if err := q.SaveStartPage(ctx, dbgen.SaveStartPageParams{UserID: p.UserID, SocietyID: p.SocietyID, TenantID: p.TenantID, Parts: in.Parts, Hidden: in.Hidden}); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{
			TenantID: &p.TenantID, SocietyID: &p.SocietyID, ActorID: &p.UserID, Action: "identity.start_page.set",
			ResourceType: "user", ResourceID: &p.UserID, Outcome: audit.Success, Metadata: map[string]any{"parts": in.Parts, "hidden": in.Hidden},
		})
	})
}
