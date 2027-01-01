package maintenance

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
)

// States of a request.
const (
	open      = "open"
	assigned  = "assigned"
	started   = "started"
	done      = "done"
	closed    = "closed"
	cancelled = "cancelled"
)

// What can be done with a request.
const (
	toChange   = "change"
	toAssign   = "assign"
	toStart    = "start"
	toComplete = "complete"
	toClose    = "close"
	toReopen   = "reopen"
	toCancel   = "cancel"
	toComment  = "comment"
	toNote     = "note"
	toAddTask  = "add_task"
	toCheck    = "check"
	toLog      = "log"
)

const (
	// CloseAfter is how long finished work waits for someone to confirm it.
	CloseAfter = 3 * 24 * time.Hour
	// ReopenWithin is how long a closed request can be taken up again.
	ReopenWithin = 7 * 24 * time.Hour
)

// step says who may do something with a request and in which states. The states a request can take and the
// ways between them are all here, and the reader's own copy of a request lists what they may do.
type step struct {
	name string
	// One of these is enough.
	permissions []string
	from        []string
	refusal     string
}

var steps = []step{
	{toAssign, []string{authorization.TicketAssign}, []string{open, assigned, started}, "This work is finished, so nobody else can be given it."},
	{toChange, []string{authorization.TicketAssign}, []string{open, assigned, started}, "This work is finished, so it can no longer be changed."},
	{toStart, []string{authorization.TicketWork}, []string{assigned}, "Choose who does the work before it starts. Work that has started cannot start again."},
	{toComplete, []string{authorization.TicketWork}, []string{started}, "Only work that has started can be finished."},
	{toClose, []string{authorization.TicketClose}, []string{done}, "This can be confirmed once the work is done."},
	{toReopen, []string{authorization.TicketClose}, []string{done, closed}, "This is still being worked on."},
	{toCancel, []string{authorization.TicketCreate, authorization.TicketAssign}, []string{open, assigned, started}, "This work is finished, so it can no longer be cancelled."},
	{toComment, []string{authorization.TicketCreate, authorization.TicketWork, authorization.TicketAssign}, []string{open, assigned, started, done}, "This request is closed. Reopen it to write more."},
	{toNote, []string{authorization.TicketWork, authorization.TicketAssign}, []string{open, assigned, started, done}, "This request is closed. Reopen it to write more."},
	{toAddTask, []string{authorization.TicketWork, authorization.TicketAssign}, []string{open, assigned, started}, "This work is finished."},
	{toCheck, []string{authorization.TicketWork}, []string{started}, "Start the work first."},
	{toLog, []string{authorization.TicketWork}, []string{started, done}, "Time and parts can be recorded once the work has started, until it is closed."},
}

// ticket is a request as one person sees it.
type ticket struct {
	dbgen.MaintenanceTicketDetail
	at     authorization.Resource
	owners []uuid.UUID
	// own is set for the household or resident who asked, and staff for those who see it for their work.
	own, staff bool
}

// load reads a request that the principal may see. With lock, nobody else can change it meanwhile.
func load(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, lock bool) (*ticket, error) {
	if lock {
		if _, err := q.LockTicket(ctx, id); err != nil {
			return nil, found(err, p, "request", uuid.Nil, uuid.Nil)
		}
	}
	row, err := q.GetTicket(ctx, id)
	if err := found(err, p, "request", row.TenantID, row.SocietyID); err != nil {
		return nil, err
	}
	owners, err := q.ListTicketOwners(ctx, id)
	if err != nil {
		return nil, err
	}
	t := &ticket{MaintenanceTicketDetail: row, owners: owners, own: slices.Contains(owners, p.UserID)}
	t.at = authorization.Resource{ID: row.ID, TenantID: row.TenantID, SocietyID: row.SocietyID}
	if row.DepartmentID != nil {
		t.at.DepartmentID = *row.DepartmentID
	}
	if row.AssigneeID != nil {
		t.at.Assignees = []uuid.UUID{*row.AssigneeID}
	}
	t.staff = p.Holds(authorization.TicketView, t.at)
	t.at.Owners = owners
	return t, hide(p, p.Require(authorization.TicketView, t.at), authorization.TicketView, t.at, "request")
}

// may returns nil if the principal may take a step now, or why not.
func (t *ticket) may(p *authorization.Principal, name string) error {
	s := steps[slices.IndexFunc(steps, func(s step) bool { return s.name == name })]
	if !slices.ContainsFunc(s.permissions, func(permission string) bool { return p.Holds(permission, t.at) }) {
		return p.Require(s.permissions[0], t.at)
	}
	if !slices.Contains(s.from, t.Status) {
		return apperr.Conflict("NOT_NOW", s.refusal)
	}
	switch {
	case name == toClose && t.ForResident && !t.own:
		return apperr.Conflict("RESIDENT_CONFIRMS", "The resident says whether it is solved. Without an answer it closes by itself after 3 days.")
	case name == toClose && !t.ForResident && t.AssigneeID != nil && *t.AssigneeID == p.UserID:
		return apperr.Conflict("OWN_WORK", "Someone else has to confirm your work. Without an answer it closes by itself after 3 days.")
	case name == toReopen && t.EndedAt != nil && time.Since(*t.EndedAt) > ReopenWithin:
		return apperr.Conflict("TOO_LATE", "This was closed more than 7 days ago. Send a new request.")
	case name == toCancel && t.Status == started && !p.Holds(authorization.TicketAssign, t.at):
		return apperr.Conflict("NOT_NOW", "The work has already started. Write a comment instead.")
	}
	return nil
}

// actions lists the steps that the principal may take now.
func (t *ticket) actions(p *authorization.Principal) []string {
	out := []string{}
	for _, s := range steps {
		if t.may(p, s.name) == nil {
			out = append(out, s.name)
		}
	}
	return out
}

func (t *ticket) save(ctx context.Context, q *dbgen.Queries) error {
	return q.SaveTicket(ctx, dbgen.SaveTicketParams{
		ID: t.ID, CategoryID: t.CategoryID, SubcategoryID: t.SubcategoryID, DepartmentID: t.DepartmentID, Priority: t.Priority, AssetID: t.AssetID, Status: t.Status,
		AssigneeID: t.AssigneeID, CountsFrom: t.CountsFrom, ReplyDueAt: t.ReplyDueAt, RepliedAt: t.RepliedAt, ResolveDueAt: t.ResolveDueAt,
		DoneAt: t.DoneAt, EndedAt: t.EndedAt, Rating: t.Rating,
	})
}

// answered notes the first reply, which is the first thing a member of staff does about it.
func (t *ticket) answered() {
	if t.RepliedAt == nil {
		now := time.Now()
		t.RepliedAt = &now
	}
}
