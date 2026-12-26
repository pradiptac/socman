package procurement

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/approval"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
)

// chain is a promise to pay somebody, which takes one or two people to approve, one after the other. What each
// needed is written down with the record, so that later changes of the limits do not touch it. See ADR-0022.
type chain struct {
	kind          string
	id            uuid.UUID
	summary, path string
	// first is what the person who takes the first step needs.
	first  string
	needed int16
	// barred are people who may take no step, because they gain from it or asked for it.
	barred []uuid.UUID
}

func (c chain) subject(b dbgen.FinanceBook) approval.Subject {
	return approval.Subject{
		Kind: c.kind, ID: c.id, TenantID: b.TenantID, SocietyID: b.SocietyID, ClubID: b.ClubID, Summary: c.summary, Path: c.path, Permission: c.first, Barred: c.barred,
	}
}

func (c chain) open(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook) error {
	return approval.Open(ctx, q, p, c.subject(b))
}

// approve takes the step that is waiting and reports whether it was the last one.
func (c chain) approve(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook) (bool, error) {
	step, err := c.step(ctx, q, p, b)
	if err != nil {
		return false, err
	}
	s := c.subject(b)
	last := c.needed < 2 || step.Permission == authorization.OrderConfirm
	s.Quiet = !last
	if _, err := approval.Close(ctx, q, p, s, approval.Approved, nil); err != nil || last {
		return last, err
	}
	s.Permission, s.By, s.Barred = authorization.OrderConfirm, step.RequestedBy, append(step.Barred, p.UserID)
	return false, approval.Open(ctx, q, p, s)
}

func (c chain) decline(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, reason string) error {
	if _, err := c.step(ctx, q, p, b); err != nil {
		return err
	}
	_, err := approval.Close(ctx, q, p, c.subject(b), approval.Rejected, &reason)
	return err
}

func (c chain) withdraw(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook) error {
	_, err := approval.Close(ctx, q, p, c.subject(b), approval.Withdrawn, nil)
	return err
}

// step is the request that is waiting, once the principal has what it asks for.
func (c chain) step(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook) (dbgen.OrganizationApprovalRequest, error) {
	a, err := approval.Current(ctx, q, c.kind, c.id)
	if err != nil {
		return a, err
	}
	return a, p.Require(a.Permission, accounting.At(b))
}

// Approval says how far the approval of something is.
type Approval struct {
	Needed    int16               `json:"needed"`
	Decisions []approval.Decision `json:"decisions"`
	// CanDecide tells the reader that the next step is theirs.
	CanDecide bool `json:"can_decide"`
}

func (c chain) state(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, isWaiting bool) (out Approval, err error) {
	out.Needed = c.needed
	if out.Decisions, err = approval.History(ctx, q, p, c.kind, c.id); err != nil || !isWaiting {
		return out, err
	}
	a, err := approval.Current(ctx, q, c.kind, c.id)
	out.CanDecide = err == nil && approval.MayDecide(p, a.RequestedBy, a.SelfDecisionAllowed, a.Barred) && p.Holds(a.Permission, accounting.At(b))
	return out, err
}

// approvalsFor says how many people have to approve an amount. Above the second limit a resolution has to be
// named as well.
func approvalsFor(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, minor int64, resolution *uuid.UUID) (int16, error) {
	rules, err := q.PurchasingRules(ctx, b.ID)
	if err != nil {
		return 0, err
	}
	if resolution != nil {
		r, err := q.GetResolution(ctx, *resolution)
		if database.IsNoRows(err) || err == nil && (r.SocietyID != b.SocietyID || r.Status != approved && r.Status != "published") {
			return 0, accounting.Field("resolution_id", "Choose a resolution that was passed.")
		}
		if err != nil {
			return 0, err
		}
	}
	switch {
	case minor > rules.TwoApprovalsMinor && resolution == nil:
		return 0, accounting.Field("resolution_id", "An amount this high needs a resolution. Choose the one that allows it.")
	case minor > rules.OneApprovalMinor:
		return 2, nil
	}
	return 1, nil
}

func resolutionName(number int32, title string) string { return fmt.Sprintf("%d. %s", number, title) }

func resolutionOf(number *int32, title *string) *string {
	if number == nil || title == nil {
		return nil
	}
	return ptr(resolutionName(*number, *title))
}

// notWaiting explains a decision about something that is decided already.
func notWaiting(status string) error {
	if status == waiting {
		return nil
	}
	return apperr.Conflict("NOT_WAITING", "This is not waiting for a decision.")
}
