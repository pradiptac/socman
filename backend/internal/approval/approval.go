// Package approval keeps the requests that wait for someone's decision. It knows who asked, who may
// decide and what was decided. The module that asked applies the outcome to its own record, in the same
// transaction. See ADR-0010.
package approval

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
)

// Kinds of subject.
const (
	Ownership   = "ownership"
	Resolution  = "resolution"
	MoveRequest = "move_request"
	BillingRun  = "billing_run"
	Correction  = "correction"
)

// What becomes of a request.
const (
	Pending   = "pending"
	Approved  = "approved"
	Rejected  = "rejected"
	Withdrawn = "withdrawn"
)

// deciding lists every permission that decides some request.
var deciding = []string{
	authorization.OwnershipVerify, authorization.ResolutionApprove, authorization.MoveRequestDecide,
	authorization.InvoiceApprove, authorization.CorrectionApprove,
}

// Subject is what a decision is about.
type Subject struct {
	Kind                    string
	ID, TenantID, SocietyID uuid.UUID
	// ClubID is set for something that people of a club decide, with ClubAccountingManage there.
	ClubID *uuid.UUID
	// Summary names it in the list of waiting requests. It must not hold a resident's name.
	Summary string
	// Permission is what the person who decides needs.
	Permission string
	// SelfDecision lets the person who asks also decide.
	SelfDecision bool
	// Path is where the web client shows the subject.
	Path string
}

// Open asks for a decision and tells those who can take it. Only one request about a subject can be open.
func Open(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, s Subject) error {
	id, err := q.OpenApproval(ctx, dbgen.OpenApprovalParams{
		TenantID: s.TenantID, SocietyID: s.SocietyID, ClubID: s.ClubID, SubjectType: s.Kind, SubjectID: s.ID,
		Summary: s.Summary, Permission: s.Permission, SelfDecisionAllowed: s.SelfDecision, RequestedBy: p.UserID,
	})
	if err != nil {
		return err
	}
	for _, days := range []int{RemindAfter, EscalateAfter} {
		if err := outbox.Add(ctx, q, outbox.Event{
			TenantID: &s.TenantID, Type: eventWaiting, AggregateType: notification.SubjectApproval, AggregateID: id,
			Payload: waiting{days, s.Path}, NotBefore: time.Now().AddDate(0, 0, days),
		}); err != nil {
			return err
		}
	}
	return notification.Announce(ctx, q, s.TenantID, notification.Announcement{
		SocietyID: s.SocietyID, Topic: notification.Approvals, Title: "Waiting for your decision: " + s.Summary, Path: s.Path,
		SubjectType: notification.SubjectApproval, SubjectID: id, Permission: s.Permission, AccountWide: true, ClubID: s.ClubID, Except: p.UserID,
	})
}

// Days after which a request without a decision is brought up again: first with those who can decide, then
// with the administrators of the society. Nothing is ever decided by waiting.
const (
	RemindAfter   = 2
	EscalateAfter = 5
)

const eventWaiting = "approval.waiting"

type waiting struct {
	Days int    `json:"days"`
	Path string `json:"path"`
}

// Handlers returns the background jobs of this package.
func Handlers() map[string]outbox.Handler {
	return map[string]outbox.Handler{eventWaiting: {Run: remind}}
}

func remind(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	var w waiting
	if err := json.Unmarshal(e.Payload, &w); err != nil {
		return err
	}
	a, err := q.GetApproval(ctx, e.AggregateID)
	if err != nil || a.Status != Pending {
		return err
	}
	out := notification.Announcement{
		SocietyID: a.SocietyID, Topic: notification.Approvals, Path: w.Path, SubjectType: notification.SubjectApproval, SubjectID: a.ID,
		Title: "Still waiting for your decision: " + a.Summary, Permission: a.Permission, AccountWide: true, ClubID: a.ClubID,
	}
	if w.Days >= EscalateAfter {
		out.Title = fmt.Sprintf("Nobody has decided this for %d days: %s", w.Days, a.Summary)
	}
	// The administrators of the society have no say in the accounts of a club.
	if w.Days >= EscalateAfter && a.ClubID == nil {
		out.Permission, out.AccountWide = authorization.ApprovalOversee, false
	} else if !a.SelfDecisionAllowed {
		out.Except = a.RequestedBy
	}
	return notification.Announce(ctx, q, a.TenantID, out)
}

// Close records the outcome of the open request and reports whether the person who asked also decided. It
// tells the person who asked, unless they know. The caller has checked the permission.
func Close(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, s Subject, outcome string, reason *string) (own bool, err error) {
	kind, id := s.Kind, s.ID
	a, err := q.LockOpenApproval(ctx, dbgen.LockOpenApprovalParams{SubjectType: kind, SubjectID: id})
	if database.IsNoRows(err) {
		return false, apperr.Conflict("NOT_WAITING", "This is not waiting for a decision.")
	}
	if err != nil {
		return false, err
	}
	own = a.RequestedBy == p.UserID
	if own && outcome != Withdrawn && !a.SelfDecisionAllowed {
		return own, apperr.New(http.StatusForbidden, "SELF_APPROVAL", "Someone else has to decide this, because you asked for it.")
	}
	if err := q.CloseApproval(ctx, dbgen.CloseApprovalParams{Status: outcome, DecidedBy: &p.UserID, Reason: reason, ID: a.ID}); err != nil || own {
		return own, err
	}
	verdict := map[string]string{Approved: "Approved: ", Rejected: "Not approved: ", Withdrawn: "Withdrawn: "}[outcome]
	return own, notification.Announce(ctx, q, a.TenantID, notification.Announcement{
		SocietyID: a.SocietyID, Topic: notification.Requests, Title: verdict + a.Summary, Path: s.Path,
		SubjectType: kind, SubjectID: id, UserID: &a.RequestedBy,
	})
}

// Decision is one entry in the history of a subject.
type Decision struct {
	Status         string     `json:"status"`
	RequestedBy    string     `json:"requested_by"`
	RequestedByYou bool       `json:"requested_by_you"`
	RequestedAt    time.Time  `json:"requested_at"`
	DecidedBy      string     `json:"decided_by"`
	DecidedAt      *time.Time `json:"decided_at"`
	Reason         *string    `json:"reason"`
}

// History lists the requests about a subject, newest first.
func History(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, kind string, id uuid.UUID) ([]Decision, error) {
	rows, err := q.ListApprovalsOfSubject(ctx, dbgen.ListApprovalsOfSubjectParams{SubjectType: kind, SubjectID: id})
	return httpx.Convert(rows, func(r dbgen.ListApprovalsOfSubjectRow) Decision {
		return Decision{r.Status, r.RequestedByName, r.RequestedBy == p.UserID, r.RequestedAt, r.DecidedByName, r.DecidedAt, r.Reason}
	}), err
}

type Service struct{ db *database.DB }

func NewService(db *database.DB) *Service { return &Service{db: db} }

// Waiting is a request that the reader may decide, or could if they had not made it.
type Waiting struct {
	ID          uuid.UUID  `json:"id"`
	Kind        string     `json:"kind"`
	SubjectID   uuid.UUID  `json:"subject_id"`
	UnitID      *uuid.UUID `json:"unit_id"`
	Summary     string     `json:"summary"`
	RequestedBy string     `json:"requested_by"`
	RequestedAt time.Time  `json:"requested_at"`
	// CanDecide is false for a request that someone else has to decide.
	CanDecide bool `json:"can_decide"`
}

func (s *Service) Routes() []httpx.Route {
	return []httpx.Route{{Method: "GET", Path: "/approvals", Access: httpx.SignedIn, Handler: s.getWaiting}}
}

func (s *Service) getWaiting(w http.ResponseWriter, r *http.Request) error {
	c, err := httpx.ParseCursor(r)
	if err != nil {
		return err
	}
	page, err := s.Waiting(r.Context(), authorization.FromContext(r.Context()), c)
	if err != nil {
		return err
	}
	return httpx.Page(w, r, page)
}

// Waiting lists the open requests in the active society that are the principal's to decide.
func (s *Service) Waiting(ctx context.Context, p *authorization.Principal, c httpx.Cursor) (page httpx.PageOf[Waiting], err error) {
	page.Items = []Waiting{}
	var mine []string
	for _, permission := range deciding {
		if p.SocietyID != uuid.Nil && p.Holds(permission, p.Here()) {
			mine = append(mine, permission)
		}
	}
	clubs := p.Clubs(authorization.ClubAccountingManage)
	if len(mine) == 0 && len(clubs) == 0 {
		return page, nil
	}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		rows, err := q.ListOpenApprovals(ctx, dbgen.ListOpenApprovalsParams{
			SocietyID: p.SocietyID, Permissions: mine, Clubs: clubs, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
		})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListOpenApprovalsRow) (time.Time, uuid.UUID) { return r.RequestedAt, r.ID },
			func(r dbgen.ListOpenApprovalsRow) Waiting {
				return Waiting{
					r.ID, r.SubjectType, r.SubjectID, r.UnitID, r.Summary, r.RequestedByName, r.RequestedAt,
					r.SelfDecisionAllowed || r.RequestedBy != p.UserID,
				}
			})
		return err
	})
	return page, err
}
