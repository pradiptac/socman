package maintenance

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
)

// These events wait for their time. By then the record may have moved on, so each names what it was
// scheduled for, and its handler does nothing when that no longer holds. See ADR-0017.
const (
	eventDeadline       = "maintenance.deadline"
	eventAutoClose      = "maintenance.autoclose"
	eventPlanDue        = "maintenance.plan_due"
	eventContractEnding = "maintenance.contract_ending"
)

type deadline struct {
	Kind  string    `json:"kind"`
	DueAt time.Time `json:"due_at"`
}

type autoClose struct {
	DoneAt time.Time `json:"done_at"`
}

type planDue struct {
	NextOn pgtype.Date `json:"next_on"`
}

type contractEnding struct {
	EndsOn pgtype.Date `json:"ends_on"`
}

// Handlers returns the background jobs of this package.
func Handlers() map[string]outbox.Handler {
	return map[string]outbox.Handler{
		eventDeadline: {Part: "maintenance", Run: watchDeadline}, eventAutoClose: {Part: "maintenance", Run: closeUnanswered},
		eventPlanDue: {Part: "maintenance", Run: runPlan}, eventContractEnding: {Part: "maintenance", Run: tellEnding},
	}
}

func (t *ticket) add(ctx context.Context, q *dbgen.Queries, kind string, payload any, at time.Time) error {
	return outbox.Add(ctx, q, outbox.Event{
		TenantID: &t.TenantID, Type: kind, AggregateType: "ticket", AggregateID: t.ID, Payload: payload, NotBefore: at,
	})
}

// schedule watches the deadlines: once when three quarters of the time are over, and once when they pass.
func (t *ticket) schedule(ctx context.Context, q *dbgen.Queries) error {
	watch := func(kind string, due time.Time) error {
		soon := t.CountsFrom.Add(due.Sub(t.CountsFrom) * 3 / 4)
		if err := t.add(ctx, q, eventDeadline, deadline{kind + "_soon", due}, soon); err != nil {
			return err
		}
		return t.add(ctx, q, eventDeadline, deadline{kind + "_missed", due}, due)
	}
	if t.ReplyDueAt != nil && t.RepliedAt == nil {
		if err := watch("reply", *t.ReplyDueAt); err != nil {
			return err
		}
	}
	return watch("resolve", t.ResolveDueAt)
}

func (t *ticket) scheduleClosing(ctx context.Context, q *dbgen.Queries) error {
	return t.add(ctx, q, eventAutoClose, autoClose{*t.DoneAt}, t.DoneAt.Add(CloseAfter))
}

// lockForJob reads a ticket for a background job, which has no principal.
func lockForJob(ctx context.Context, q *dbgen.Queries, id uuid.UUID) (*ticket, error) {
	if _, err := q.LockTicket(ctx, id); err != nil {
		return nil, err
	}
	t := &ticket{}
	var err error
	if t.MaintenanceTicketDetail, err = q.GetTicket(ctx, id); err != nil {
		return nil, err
	}
	t.owners, err = q.ListTicketOwners(ctx, id)
	return t, err
}

// watchDeadline tells more people the longer something stays late: first whoever has the work, then the team,
// the maintenance manager, and at last the committee. See ADR-0054.
func watchDeadline(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	var d deadline
	if err := json.Unmarshal(e.Payload, &d); err != nil {
		return err
	}
	t, err := lockForJob(ctx, q, e.AggregateID)
	if err != nil {
		return err
	}
	about, level, _ := strings.Cut(d.Kind, "_")
	due := &t.ResolveDueAt
	title := map[string]string{
		"soon": t.name() + " is due soon", "missed": t.name() + " is overdue", "manager": t.name() + " is still overdue",
		"committee": t.name() + " has been overdue for too long",
	}[level]
	if about == "reply" {
		due = t.ReplyDueAt
		title = map[string]string{
			"soon": t.name() + " needs a first reply soon", "missed": "Nobody has replied to " + t.name() + " in time",
			"manager": "Still nobody has replied to " + t.name(),
		}[level]
		if t.RepliedAt != nil {
			return nil
		}
	}
	if due == nil || !due.Equal(d.DueAt) || !slices.Contains([]string{open, assigned, started}, t.Status) || level == "soon" && time.Now().After(*due) {
		return nil
	}
	n, err := q.AddSLAEvent(ctx, dbgen.AddSLAEventParams{TenantID: t.TenantID, SocietyID: t.SocietyID, TicketID: t.ID, Kind: d.Kind, DueAt: d.DueAt})
	if err != nil || n == 0 {
		return err
	}
	switch level {
	case "soon":
		return t.tellWorker(ctx, q, uuid.Nil, title)
	case "missed":
		if err := t.tellTeam(ctx, q, uuid.Nil, title); err != nil {
			return err
		}
		return t.escalate(ctx, q, about+"_manager", d.DueAt, func(p Policy) Target { return p.Manager })
	case "manager":
		// Without a team the manager has heard of it already.
		if t.DepartmentID != nil {
			if err := t.tell(ctx, q, notification.Announcement{Permission: authorization.TicketAssign}, title); err != nil {
				return err
			}
		}
		if about == "reply" {
			return nil
		}
		return t.escalate(ctx, q, "resolve_committee", d.DueAt, func(p Policy) Target { return p.Committee })
	default:
		return t.tell(ctx, q, notification.Announcement{Permission: authorization.TicketOversee}, title)
	}
}

// escalate schedules the next level. Its time counts from the deadline that was missed.
func (t *ticket) escalate(ctx context.Context, q *dbgen.Queries, kind string, due time.Time, after func(Policy) Target) error {
	society, err := q.GetSociety(ctx, t.SocietyID)
	if err != nil {
		return err
	}
	settings, err := loadSettings(ctx, q, t.SocietyID)
	if err != nil {
		return err
	}
	c, err := settings.calendar(society.Timezone)
	if err != nil {
		return err
	}
	policy := settings.policy(t.Priority)
	return t.add(ctx, q, eventDeadline, deadline{kind, due}, c.after(due, after(policy), policy.AroundTheClock))
}

func closeUnanswered(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	var a autoClose
	if err := json.Unmarshal(e.Payload, &a); err != nil {
		return err
	}
	t, err := lockForJob(ctx, q, e.AggregateID)
	if err != nil {
		return err
	}
	if t.Status != done || !t.DoneAt.Equal(a.DoneAt) {
		return nil
	}
	t.end(closed)
	if err := t.save(ctx, q); err != nil {
		return err
	}
	if err := t.note(ctx, q, nil, closed, nil, nil); err != nil {
		return err
	}
	if t.ForResident {
		if err := t.tellOwners(ctx, q, uuid.Nil, "Your "+t.name()+" was closed. You can reopen it for 7 days"); err != nil {
			return err
		}
	}
	return audit.Record(ctx, q, audit.Event{
		TenantID: &t.TenantID, SocietyID: &t.SocietyID, Action: "maintenance.ticket.close", ResourceType: "ticket", ResourceID: &t.ID,
		Outcome: audit.Success, Metadata: map[string]any{"target": fmt.Sprintf("No. %d", t.Number), "unanswered": true},
	})
}

// runPlan makes the planned work of a day and schedules the next. While the work from the time before is
// unfinished it makes no more, but keeps a record that the day was left out.
func runPlan(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	var d planDue
	if err := json.Unmarshal(e.Payload, &d); err != nil {
		return err
	}
	plan, err := q.LockPlan(ctx, e.AggregateID)
	if err != nil || plan.Status != active || !plan.NextOn.Time.Equal(d.NextOn.Time) {
		return err
	}
	society, err := q.GetSociety(ctx, plan.SocietyID)
	if err != nil {
		return err
	}
	now, loc, err := today(society)
	if err != nil {
		return err
	}
	unfinished, err := q.PlanHasOpenTicket(ctx, &plan.ID)
	if err != nil {
		return err
	}
	run := dbgen.AddPlanRunParams{TenantID: plan.TenantID, SocietyID: plan.SocietyID, PlanID: plan.ID, PlannedFor: plan.NextOn}
	after := plan.NextOn.Time
	if now.After(after) {
		after = now
	}
	if !unfinished {
		t, err := planned(ctx, q, society, plan, after)
		if err != nil {
			return err
		}
		run.TicketID = &t.ID
	}
	if err := q.AddPlanRun(ctx, run); err != nil {
		return err
	}
	next := recurrence{plan.FirstOn.Time, int(plan.Every), plan.Unit}.from(after.AddDate(0, 0, 1))
	if err := q.MovePlan(ctx, dbgen.MovePlanParams{NextOn: date(next), ID: plan.ID}); err != nil {
		return err
	}
	return schedulePlan(ctx, q, plan.TenantID, plan.ID, next, loc)
}

func planned(ctx context.Context, q *dbgen.Queries, society dbgen.PlatformSociety, plan dbgen.MaintenancePlan, day time.Time) (*ticket, error) {
	category, err := q.GetTicketCategory(ctx, plan.CategoryID)
	if err != nil {
		return nil, err
	}
	settings, err := loadSettings(ctx, q, society.ID)
	if err != nil {
		return nil, err
	}
	c, err := settings.calendar(society.Timezone)
	if err != nil {
		return nil, err
	}
	row := dbgen.CreateTicketParams{
		TenantID: plan.TenantID, SocietyID: plan.SocietyID, Kind: kindPlanned, CategoryID: plan.CategoryID, DepartmentID: category.DepartmentID,
		Priority: normal, Title: plan.Title, Description: plan.Instructions, Place: plan.Place, AssetID: plan.AssetID, PlanID: &plan.ID, Status: open,
		CountsFrom: time.Now().Truncate(time.Second), ResolveDueAt: c.finish(c.at(day, 0), plan.DaysToFinish),
	}
	if plan.AssigneeID != nil {
		ok, err := canWork(ctx, q, plan.SocietyID, category.DepartmentID, *plan.AssigneeID)
		if err != nil {
			return nil, err
		}
		if ok {
			row.AssigneeID, row.Status = plan.AssigneeID, assigned
		}
	}
	t, err := insert(ctx, q, row, plan.Checklist)
	if err != nil {
		return nil, err
	}
	if t.AssigneeID != nil {
		if err := t.note(ctx, q, nil, assigned, nil, nil); err != nil {
			return nil, err
		}
	}
	return t, t.tellWorker(ctx, q, uuid.Nil, "There is new work: "+t.name())
}

func tellEnding(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	var d contractEnding
	if err := json.Unmarshal(e.Payload, &d); err != nil {
		return err
	}
	c, err := q.GetContract(ctx, e.AggregateID)
	if err != nil || !c.EndsOn.Time.Equal(d.EndsOn.Time) {
		return err
	}
	what := "contract"
	if c.Kind == "warranty" {
		what = "warranty"
	}
	return notification.Announce(ctx, q, c.TenantID, notification.Announcement{
		SocietyID: c.SocietyID, Topic: notification.Maintenance, Path: "/contracts", SubjectType: "service_contract", SubjectID: c.ID,
		Title: fmt.Sprintf("The %s with %s ends on %s", what, c.Provider, c.EndsOn.Time.Format("2 January 2006")), Permission: authorization.ContractManage,
	})
}
