package organization

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/approval"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// A resolution moves draft, in_review, approved, published. A rejection returns it to draft. It can be
// withdrawn until it is approved. Everyone sees it once it is published, and only the committee side before.

type ResolutionListItem struct {
	ID          uuid.UUID  `json:"id"`
	Number      *int32     `json:"number"`
	Title       string     `json:"title"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	ApprovedAt  *time.Time `json:"approved_at"`
	PublishedAt *time.Time `json:"published_at"`
}

func (s *Service) Resolutions(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[ResolutionListItem], err error) {
	err = s.inSociety(ctx, p, societyID, authorization.CommitteeView, func(q *dbgen.Queries, at authorization.Resource) error {
		rows, err := q.ListResolutions(ctx, dbgen.ListResolutionsParams{
			SocietyID: societyID, DraftsToo: p.Holds(authorization.CommitteeParticipate, at),
			BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
		})
		page = httpx.NewPage(rows, c,
			func(r dbgen.OrganizationResolution) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
			func(r dbgen.OrganizationResolution) ResolutionListItem {
				return ResolutionListItem{r.ID, r.Number, r.Title, r.Status, r.CreatedAt, r.ApprovedAt, r.PublishedAt}
			})
		return err
	})
	return page, err
}

type Resolution struct {
	ID           uuid.UUID  `json:"id"`
	Number       *int32     `json:"number"`
	MeetingID    *uuid.UUID `json:"meeting_id"`
	MeetingTitle *string    `json:"meeting_title"`
	Title        string     `json:"title"`
	Body         string     `json:"body"`
	Status       string     `json:"status"`
	Version      int32      `json:"version"`
	CreatedAt    time.Time  `json:"created_at"`
	ApprovedAt   *time.Time `json:"approved_at"`
	PublishedAt  *time.Time `json:"published_at"`
	// Decisions is empty for those who may only read what was published.
	Decisions []approval.Decision `json:"decisions"`
}

func (s *Service) Resolution(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Resolution, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, inside, err := loadResolution(ctx, q, p, id, authorization.CommitteeView)
		if err != nil {
			return err
		}
		out = Resolution{
			ID: r.ID, Number: r.Number, Title: r.Title, Body: r.Body, Status: r.Status, Version: r.Version,
			CreatedAt: r.CreatedAt, ApprovedAt: r.ApprovedAt, PublishedAt: r.PublishedAt, Decisions: []approval.Decision{},
		}
		if !inside {
			return nil
		}
		out.MeetingID, out.MeetingTitle = r.MeetingID, r.MeetingTitle
		out.Decisions, err = approval.History(ctx, q, p, approval.Resolution, id)
		return err
	})
	return out, err
}

type NewResolution struct {
	MeetingID *uuid.UUID `json:"meeting_id"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
}

func (in *NewResolution) check() error {
	in.Title, in.Body = strings.TrimSpace(in.Title), strings.TrimSpace(in.Body)
	var v validate.Validator
	v.Text("title", in.Title, maxTitle)
	v.Text("body", in.Body, maxBody)
	return v.Err()
}

func (s *Service) CreateResolution(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewResolution, key string) (uuid.UUID, error) {
	return s.create(ctx, p, societyID, authorization.CommitteeManage, "society.resolution.create", key, in, func(q *dbgen.Queries) (uuid.UUID, error) {
		if err := in.check(); err != nil {
			return uuid.Nil, err
		}
		id, err := q.CreateResolution(ctx, dbgen.CreateResolutionParams{
			TenantID: p.TenantID, SocietyID: societyID, MeetingID: in.MeetingID, Title: in.Title, Body: in.Body, CreatedBy: p.UserID,
		})
		if err != nil {
			return id, explainResolution(err)
		}
		return id, record(ctx, q, p, "society.resolution.create", "resolution", id, societyID, in.Title, nil)
	})
}

type ResolutionChange struct {
	NewResolution
	Version int32 `json:"version"`
}

func (s *Service) UpdateResolution(ctx context.Context, p *authorization.Principal, id uuid.UUID, in ResolutionChange) error {
	return s.changeResolution(ctx, p, id, authorization.CommitteeManage, func(q *dbgen.Queries, r dbgen.GetResolutionRow) error {
		if err := in.check(); err != nil {
			return err
		}
		if r.Status != "draft" {
			return errNotDraft
		}
		n, err := q.UpdateResolution(ctx, dbgen.UpdateResolutionParams{MeetingID: in.MeetingID, Title: in.Title, Body: in.Body, ID: id, Version: in.Version})
		if err := one(n, explainResolution(err), apperr.StaleVersion()); err != nil {
			return err
		}
		return record(ctx, q, p, "society.resolution.update", "resolution", id, r.SocietyID, in.Title, nil)
	})
}

// SubmitResolution asks for approval. The wording is final from here on, unless the answer is no.
func (s *Service) SubmitResolution(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeResolution(ctx, p, id, authorization.CommitteeManage, func(q *dbgen.Queries, r dbgen.GetResolutionRow) error {
		if err := move(ctx, q, r, "in_review", "draft"); err != nil {
			return err
		}
		if err := approval.Open(ctx, q, p, adoption(r)); err != nil {
			return err
		}
		return record(ctx, q, p, "society.resolution.submit", "resolution", id, r.SocietyID, r.Title, nil)
	})
}

// ApproveResolution gives the resolution its number. The person who submitted it cannot approve it.
func (s *Service) ApproveResolution(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeResolution(ctx, p, id, authorization.ResolutionApprove, func(q *dbgen.Queries, r dbgen.GetResolutionRow) error {
		if _, err := approval.Close(ctx, q, p, adoption(r), approval.Approved, nil); err != nil {
			return err
		}
		if _, err := q.LockSociety(ctx, r.SocietyID); err != nil {
			return err
		}
		number, err := q.ApproveResolution(ctx, id)
		if err != nil {
			return err
		}
		return record(ctx, q, p, "society.resolution.approve", "resolution", id, r.SocietyID, r.Title, map[string]any{"number": number})
	})
}

func (s *Service) RejectResolution(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Reason) error {
	return s.changeResolution(ctx, p, id, authorization.ResolutionApprove, func(q *dbgen.Queries, r dbgen.GetResolutionRow) error {
		if err := in.check(); err != nil {
			return err
		}
		if _, err := approval.Close(ctx, q, p, adoption(r), approval.Rejected, &in.Reason); err != nil {
			return err
		}
		if err := move(ctx, q, r, "draft", "in_review"); err != nil {
			return err
		}
		return record(ctx, q, p, "society.resolution.reject", "resolution", id, r.SocietyID, r.Title, map[string]any{"reason": in.Reason})
	})
}

func (s *Service) PublishResolution(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeResolution(ctx, p, id, authorization.CommitteeManage, func(q *dbgen.Queries, r dbgen.GetResolutionRow) error {
		if err := move(ctx, q, r, "published", "approved"); err != nil {
			return err
		}
		return record(ctx, q, p, "society.resolution.publish", "resolution", id, r.SocietyID, r.Title, map[string]any{"number": r.Number})
	})
}

func (s *Service) WithdrawResolution(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeResolution(ctx, p, id, authorization.CommitteeManage, func(q *dbgen.Queries, r dbgen.GetResolutionRow) error {
		if err := move(ctx, q, r, "withdrawn", "draft", "in_review"); err != nil {
			return err
		}
		if r.Status == "in_review" {
			if _, err := approval.Close(ctx, q, p, adoption(r), approval.Withdrawn, nil); err != nil {
				return err
			}
		}
		return record(ctx, q, p, "society.resolution.withdraw", "resolution", id, r.SocietyID, r.Title, map[string]any{"from": r.Status})
	})
}

// adoption asks for a resolution's approval, which someone else than the person who submits it has to give.
func adoption(r dbgen.GetResolutionRow) approval.Subject {
	return approval.Subject{
		Kind: approval.Resolution, ID: r.ID, TenantID: r.TenantID, SocietyID: r.SocietyID, Summary: r.Title,
		Permission: authorization.ResolutionApprove, Path: "/resolutions/" + r.ID.String(),
	}
}

func move(ctx context.Context, q *dbgen.Queries, r dbgen.GetResolutionRow, to string, from ...string) error {
	n, err := q.MoveResolution(ctx, dbgen.MoveResolutionParams{ToStatus: to, ID: r.ID, FromStatuses: from})
	return one(n, err, apperr.Conflict("INVALID_TRANSITION", "This resolution has moved on. Reload it to see where it stands."))
}

// changeResolution checks the permission and runs fn. Each step changes the row only from the status it
// expects, so two people acting at once cannot both succeed.
func (s *Service) changeResolution(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.GetResolutionRow) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, _, err := loadResolution(ctx, q, p, id, permission)
		if err != nil {
			return err
		}
		return fn(q, r)
	})
}

// loadResolution also reports whether the reader belongs to the committee side.
func loadResolution(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetResolutionRow, bool, error) {
	r, err := q.GetResolution(ctx, id)
	if err := reach(err, p, permission, "resolution", r.ID, r.TenantID, r.SocietyID); err != nil {
		return r, false, err
	}
	inside := p.Holds(authorization.CommitteeParticipate, authorization.Resource{ID: r.ID, TenantID: r.TenantID, SocietyID: r.SocietyID})
	if !inside && r.Status != "published" {
		return r, false, apperr.NotFound("resolution")
	}
	return r, inside, nil
}

func explainResolution(err error) error {
	if database.Violated(err) == "resolutions_tenant_id_society_id_meeting_id_fkey" {
		return apperr.Invalid(apperr.Detail{Field: "meeting_id", Message: "Choose a meeting of this society."})
	}
	return err
}
