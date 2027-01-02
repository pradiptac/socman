package maintenance

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// take runs one step on a request under its lock.
func (s *Service) take(ctx context.Context, p *authorization.Principal, id uuid.UUID, step string, fn func(*dbgen.Queries, *ticket) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		t, err := load(ctx, q, p, id, true)
		if err != nil {
			return err
		}
		if err := t.may(p, step); err != nil {
			return err
		}
		return fn(q, t)
	})
}

// TicketChange leaves alone what it does not mention.
type TicketChange struct {
	// A new kind takes the detail off, unless SubcategoryID names one of the new kind.
	CategoryID    *uuid.UUID `json:"category_id"`
	SubcategoryID *uuid.UUID `json:"subcategory_id"`
	Priority      *string    `json:"priority"`
	AssetID       *uuid.UUID `json:"asset_id"`
}

// ChangeTicket sorts a request: another kind may take it to another team, and another priority sets new
// deadlines, which still count from when it was asked.
func (s *Service) ChangeTicket(ctx context.Context, p *authorization.Principal, id uuid.UUID, in TicketChange) error {
	return s.take(ctx, p, id, toChange, func(q *dbgen.Queries, t *ticket) (err error) {
		meta := map[string]any{}
		moved := false
		if in.CategoryID != nil && *in.CategoryID != t.CategoryID {
			c, err := q.GetTicketCategory(ctx, *in.CategoryID)
			if found(err, p, "", c.TenantID, c.SocietyID) != nil || c.SocietyID != t.SocietyID || c.Status != active {
				return field("category_id", "Choose what it is about.")
			}
			if moved = !same(c.DepartmentID, t.DepartmentID); moved {
				t.DepartmentID, t.AssigneeID, t.Status = c.DepartmentID, nil, open
			}
			t.CategoryID, t.SubcategoryID, meta["category_id"] = c.ID, nil, c.ID
			if err := t.note(ctx, q, &p.UserID, "moved", nil, &c.Name); err != nil {
				return err
			}
		}
		if in.SubcategoryID != nil && !same(in.SubcategoryID, t.SubcategoryID) {
			name, err := usableSubcategory(ctx, q, t.CategoryID, *in.SubcategoryID)
			if err != nil {
				return err
			}
			t.SubcategoryID, meta["subcategory_id"] = in.SubcategoryID, *in.SubcategoryID
			if err := t.note(ctx, q, &p.UserID, "moved", nil, &name); err != nil {
				return err
			}
		}
		if in.AssetID != nil && !same(in.AssetID, t.AssetID) {
			if err := usableAsset(ctx, q, t.SocietyID, *in.AssetID); err != nil {
				return err
			}
			a, err := q.GetAsset(ctx, *in.AssetID)
			if err != nil {
				return err
			}
			t.AssetID, meta["asset_id"] = in.AssetID, a.ID
			if err := t.note(ctx, q, &p.UserID, "asset", nil, &a.Name); err != nil {
				return err
			}
		}
		reschedule := false
		if in.Priority != nil && *in.Priority != t.Priority {
			var v validate.Validator
			v.OneOf("priority", *in.Priority, normal, urgent, emergency)
			if err := v.Err(); err != nil {
				return err
			}
			if t.Kind == kindPlanned {
				return field("priority", "Planned work has the deadline of its plan.")
			}
			t.Priority, meta["priority"], reschedule = *in.Priority, *in.Priority, true
			if err := t.setDeadlines(ctx, q, p); err != nil {
				return err
			}
			if err := t.note(ctx, q, &p.UserID, "priority", nil, in.Priority); err != nil {
				return err
			}
		}
		if len(meta) == 0 {
			return nil
		}
		if err := t.save(ctx, q); err != nil {
			return err
		}
		if reschedule {
			if err := t.schedule(ctx, q); err != nil {
				return err
			}
		}
		given := false
		if moved {
			if given, err = t.giveOutAgain(ctx, q); err != nil {
				return err
			}
		}
		if moved && !given {
			if err := t.tellTeam(ctx, q, p.UserID, "Your team has a new "+t.name()); err != nil {
				return err
			}
		}
		return t.record(ctx, q, p, "maintenance.ticket.change", meta)
	})
}

func same(a, b *uuid.UUID) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

// setDeadlines works them out from when the request counts.
func (t *ticket) setDeadlines(ctx context.Context, q *dbgen.Queries, p *authorization.Principal) error {
	society, err := tenancy.LoadSociety(ctx, q, p, t.SocietyID)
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
	reply, resolve := settings.deadlines(c, t.Priority, t.CountsFrom)
	t.ReplyDueAt, t.ResolveDueAt = &reply, resolve
	return nil
}

type Worker struct {
	ID          uuid.UUID `json:"id"`
	DisplayName string    `json:"display_name"`
}

// Workers lists who can be given a request: the people of its team and those who work for all teams.
func (s *Service) Workers(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out []Worker, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		t, err := load(ctx, q, p, id, false)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.TicketAssign, t.at); err != nil {
			return err
		}
		rows, err := workers(ctx, q, t.SocietyID, t.DepartmentID)
		out = httpx.Convert(rows, func(r dbgen.ListWorkersRow) Worker { return Worker(r) })
		return err
	})
	return out, err
}

func workers(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID, departmentID *uuid.UUID) ([]dbgen.ListWorkersRow, error) {
	return q.ListWorkers(ctx, dbgen.ListWorkersParams{SocietyID: &societyID, DepartmentID: departmentID})
}

func canWork(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID, departmentID *uuid.UUID, person uuid.UUID) (bool, error) {
	rows, err := workers(ctx, q, societyID, departmentID)
	return slices.ContainsFunc(rows, func(r dbgen.ListWorkersRow) bool { return r.ID == person }), err
}

// giveOut hands an open request to whoever of the team has the least open work. That is no reply to the resident:
// the deadline for one counts on until somebody starts or writes. It reports false when nobody can take it.
func (t *ticket) giveOut(ctx context.Context, q *dbgen.Queries, auto bool) (bool, error) {
	if !auto || t.AssigneeID != nil || t.Status != open {
		return false, nil
	}
	who, err := q.PickWorker(ctx, dbgen.PickWorkerParams{SocietyID: t.SocietyID, DepartmentID: t.DepartmentID, CategoryID: t.CategoryID})
	if database.IsNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	t.AssigneeID, t.Status = &who, assigned
	if err := t.save(ctx, q); err != nil {
		return false, err
	}
	if err := t.note(ctx, q, nil, assigned, nil, nil); err != nil {
		return false, err
	}
	return true, t.tellWorker(ctx, q, uuid.Nil, "You have new work: "+t.name())
}

func (t *ticket) giveOutAgain(ctx context.Context, q *dbgen.Queries) (bool, error) {
	settings, err := loadSettings(ctx, q, t.SocietyID)
	if err != nil {
		return false, err
	}
	return t.giveOut(ctx, q, settings.AutoAssign)
}

type TicketAssignment struct {
	UserID uuid.UUID `json:"user_id"`
}

func (s *Service) Assign(ctx context.Context, p *authorization.Principal, id uuid.UUID, in TicketAssignment) error {
	return s.take(ctx, p, id, toAssign, func(q *dbgen.Queries, t *ticket) error {
		if t.AssigneeID != nil && *t.AssigneeID == in.UserID {
			return nil
		}
		if ok, err := canWork(ctx, q, t.SocietyID, t.DepartmentID, in.UserID); err != nil {
			return err
		} else if !ok {
			return field("user_id", "Choose someone from the team.")
		}
		before := t.AssigneeID
		t.AssigneeID, t.Status = &in.UserID, assigned
		t.answered()
		if err := t.save(ctx, q); err != nil {
			return err
		}
		if err := t.note(ctx, q, &p.UserID, assigned, nil, nil); err != nil {
			return err
		}
		if err := t.tellWorker(ctx, q, p.UserID, "You have new work: "+t.name()); err != nil {
			return err
		}
		if err := t.tellOwners(ctx, q, p.UserID, "Someone will take care of your "+t.name()); err != nil {
			return err
		}
		return t.record(ctx, q, p, "maintenance.ticket.assign", map[string]any{"user_id": in.UserID, "from_user_id": before})
	})
}

func (s *Service) Start(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.take(ctx, p, id, toStart, func(q *dbgen.Queries, t *ticket) error {
		t.Status = started
		t.answered()
		if err := t.save(ctx, q); err != nil {
			return err
		}
		if err := t.note(ctx, q, &p.UserID, started, nil, nil); err != nil {
			return err
		}
		return t.record(ctx, q, p, "maintenance.ticket.start", nil)
	})
}

type TicketText struct {
	Text string `json:"text"`
}

func (in *TicketText) check() error {
	in.Text = strings.TrimSpace(in.Text)
	var v validate.Validator
	v.Text("text", in.Text, maxText)
	return v.Err()
}

// Complete says what was done. The whole checklist has to be gone through first.
func (s *Service) Complete(ctx context.Context, p *authorization.Principal, id uuid.UUID, in TicketText) error {
	return s.take(ctx, p, id, toComplete, func(q *dbgen.Queries, t *ticket) error {
		if err := in.check(); err != nil {
			return err
		}
		tasks, err := q.CountTicketTasks(ctx, id)
		if err != nil {
			return err
		}
		if tasks.Unchecked > 0 {
			return apperr.Conflict("CHECKLIST_OPEN", "Go through the whole checklist first.")
		}
		now := time.Now().Truncate(time.Second)
		t.Status, t.DoneAt = done, &now
		if err := t.save(ctx, q); err != nil {
			return err
		}
		if err := t.note(ctx, q, &p.UserID, done, &in.Text, nil); err != nil {
			return err
		}
		if err := t.scheduleClosing(ctx, q); err != nil {
			return err
		}
		if t.ForResident {
			err = t.tellOwners(ctx, q, p.UserID, "Your "+t.name()+" is done. Is it solved?")
		} else {
			err = t.tellTeam(ctx, q, p.UserID, t.name()+" is done and waits to be confirmed")
		}
		if err != nil {
			return err
		}
		if tasks.Problems > 0 {
			if err := t.tellTeam(ctx, q, p.UserID, t.name()+" found something wrong"); err != nil {
				return err
			}
		}
		return t.record(ctx, q, p, "maintenance.ticket.complete", map[string]any{"problems": tasks.Problems})
	})
}

type TicketConfirmation struct {
	Rating *int16  `json:"rating"`
	Text   *string `json:"text"`
}

// Close confirms that it is solved: the resident who asked, or for other work someone who did not do it.
func (s *Service) Close(ctx context.Context, p *authorization.Principal, id uuid.UUID, in TicketConfirmation) error {
	return s.take(ctx, p, id, toClose, func(q *dbgen.Queries, t *ticket) error {
		in.Text = validate.Clean(in.Text)
		var v validate.Validator
		v.Optional("text", in.Text, maxText)
		v.Check(in.Rating == nil || *in.Rating >= 1 && *in.Rating <= 5, "rating", "Choose from 1 to 5.")
		if err := v.Err(); err != nil {
			return err
		}
		t.end(closed)
		t.Rating = in.Rating
		if err := t.save(ctx, q); err != nil {
			return err
		}
		if err := t.note(ctx, q, &p.UserID, closed, in.Text, nil); err != nil {
			return err
		}
		return t.record(ctx, q, p, "maintenance.ticket.close", map[string]any{"rating": in.Rating})
	})
}

func (t *ticket) end(status string) {
	now := time.Now().Truncate(time.Second)
	t.Status, t.EndedAt = status, &now
}

// Reopen takes up work that did not solve it. It goes back to whoever did it, with a new deadline.
func (s *Service) Reopen(ctx context.Context, p *authorization.Principal, id uuid.UUID, in TicketText) error {
	return s.take(ctx, p, id, toReopen, func(q *dbgen.Queries, t *ticket) error {
		if err := in.check(); err != nil {
			return err
		}
		t.Status = open
		if t.AssigneeID != nil {
			if ok, err := canWork(ctx, q, t.SocietyID, t.DepartmentID, *t.AssigneeID); err != nil {
				return err
			} else if ok {
				t.Status = assigned
			} else {
				t.AssigneeID = nil
			}
		}
		t.CountsFrom = time.Now().Truncate(time.Second)
		t.DoneAt, t.EndedAt, t.Rating = nil, nil, nil
		if err := t.setDeadlines(ctx, q, p); err != nil {
			return err
		}
		t.ReplyDueAt = nil
		if err := t.save(ctx, q); err != nil {
			return err
		}
		if err := t.note(ctx, q, &p.UserID, "reopened", &in.Text, nil); err != nil {
			return err
		}
		if err := t.schedule(ctx, q); err != nil {
			return err
		}
		if t.AssigneeID == nil {
			if _, err := t.giveOutAgain(ctx, q); err != nil {
				return err
			}
		}
		title := t.name() + " is not solved yet"
		if err := t.tellTeam(ctx, q, p.UserID, title); err != nil {
			return err
		}
		if t.AssigneeID != nil {
			if err := t.tellWorker(ctx, q, p.UserID, title); err != nil {
				return err
			}
		}
		return t.record(ctx, q, p, "maintenance.ticket.reopen", nil)
	})
}

// Cancel ends a request without work: the resident no longer needs it, or it is not for maintenance.
func (s *Service) Cancel(ctx context.Context, p *authorization.Principal, id uuid.UUID, in TicketText) error {
	return s.take(ctx, p, id, toCancel, func(q *dbgen.Queries, t *ticket) error {
		if err := in.check(); err != nil {
			return err
		}
		t.end(cancelled)
		if err := t.save(ctx, q); err != nil {
			return err
		}
		if err := t.note(ctx, q, &p.UserID, cancelled, &in.Text, nil); err != nil {
			return err
		}
		if t.AssigneeID != nil {
			if err := t.tellWorker(ctx, q, p.UserID, t.name()+" was cancelled"); err != nil {
				return err
			}
		}
		if err := t.tellOwners(ctx, q, p.UserID, "Your "+t.name()+" was cancelled"); err != nil {
			return err
		}
		return t.record(ctx, q, p, "maintenance.ticket.cancel", nil)
	})
}

type TicketComment struct {
	Text string `json:"text"`
	// Internal keeps it from the resident.
	Internal bool `json:"internal"`
}

func (s *Service) Comment(ctx context.Context, p *authorization.Principal, id uuid.UUID, in TicketComment) error {
	step, kind := toComment, "comment"
	if in.Internal {
		step, kind = toNote, "note"
	}
	return s.take(ctx, p, id, step, func(q *dbgen.Queries, t *ticket) error {
		text := TicketText{in.Text}
		if err := text.check(); err != nil {
			return err
		}
		if err := t.note(ctx, q, &p.UserID, kind, &text.Text, nil); err != nil {
			return err
		}
		title := "There is a new comment on " + t.name()
		if !t.own && !in.Internal && t.RepliedAt == nil {
			t.answered()
			if err := t.save(ctx, q); err != nil {
				return err
			}
		}
		if !in.Internal {
			if err := t.tellOwners(ctx, q, p.UserID, title); err != nil {
				return err
			}
		}
		if err := t.tellWorker(ctx, q, p.UserID, title); err != nil {
			return err
		}
		return t.record(ctx, q, p, "maintenance.ticket.comment", map[string]any{"internal": in.Internal})
	})
}

type NewTask struct {
	Title string `json:"title"`
}

func (s *Service) AddTask(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewTask) (task uuid.UUID, err error) {
	err = s.take(ctx, p, id, toAddTask, func(q *dbgen.Queries, t *ticket) error {
		in.Title = strings.TrimSpace(in.Title)
		var v validate.Validator
		v.Text("title", in.Title, 200)
		if err := v.Err(); err != nil {
			return err
		}
		tasks, err := q.ListTicketTasks(ctx, id)
		if err != nil {
			return err
		}
		if len(tasks) >= maxTasks {
			return apperr.Conflict("TOO_MANY", "A checklist has at most 50 steps.")
		}
		if task, err = q.AddTicketTask(ctx, dbgen.AddTicketTaskParams{TenantID: t.TenantID, SocietyID: t.SocietyID, TicketID: id, Title: in.Title}); err != nil {
			return err
		}
		return t.record(ctx, q, p, "maintenance.ticket.add_task", map[string]any{"task_id": task})
	})
	return task, err
}

type TaskResult struct {
	Result string  `json:"result"`
	Note   *string `json:"note"`
}

func (s *Service) CheckTask(ctx context.Context, p *authorization.Principal, id uuid.UUID, in TaskResult) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		task, err := q.GetTicketTask(ctx, id)
		if err := found(err, p, "step", task.TenantID, task.SocietyID); err != nil {
			return err
		}
		t, err := load(ctx, q, p, task.TicketID, true)
		if err != nil {
			return err
		}
		if err := t.may(p, toCheck); err != nil {
			return err
		}
		in.Note = validate.Clean(in.Note)
		var v validate.Validator
		v.OneOf("result", in.Result, "ok", "problem", "not_applicable")
		v.Optional("note", in.Note, 1000)
		v.Check(in.Result != "problem" || in.Note != nil, "note", "Describe the problem.")
		if err := v.Err(); err != nil {
			return err
		}
		if err := q.CheckTicketTask(ctx, dbgen.CheckTicketTaskParams{Result: &in.Result, Note: in.Note, CheckedBy: &p.UserID, ID: id}); err != nil {
			return err
		}
		return t.record(ctx, q, p, "maintenance.ticket.check_task", map[string]any{"task_id": id, "result": in.Result, "before": task.Result})
	})
}

type NewWorkLog struct {
	Minutes int16   `json:"minutes"`
	Note    *string `json:"note"`
}

func (s *Service) LogWork(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewWorkLog, key string) (log uuid.UUID, err error) {
	err = s.take(ctx, p, id, toLog, func(q *dbgen.Queries, t *ticket) error {
		in.Note = validate.Clean(in.Note)
		var v validate.Validator
		v.Check(in.Minutes >= 1 && in.Minutes <= 1440, "minutes", "Enter a time from 1 minute to 24 hours.")
		v.Optional("note", in.Note, 1000)
		if err := v.Err(); err != nil {
			return err
		}
		log, err = once(ctx, q, p, "maintenance.ticket.log_work", key, []any{id, in}, func() (uuid.UUID, error) {
			made, err := q.AddWorkLog(ctx, dbgen.AddWorkLogParams{TenantID: t.TenantID, SocietyID: t.SocietyID, TicketID: id, UserID: p.UserID, Minutes: in.Minutes, Note: in.Note})
			if err != nil {
				return made, err
			}
			return made, t.record(ctx, q, p, "maintenance.ticket.log_work", map[string]any{"minutes": in.Minutes})
		})
		return err
	})
	return log, err
}
