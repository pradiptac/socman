package organization

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// What becomes of a task, and what its history calls it. See ADR-0090.
const (
	taskOpen     = "open"
	taskDone     = "done"
	taskDropped  = "dropped"
	taskNote     = "note"
	taskReopened = "reopened"
	taskMoved    = "moved"

	// subjectTask is for messages that no longer matter once the task is closed.
	subjectTask       = "task"
	subjectClosedTask = "closed_task"

	eventTaskDue = "organization.task_due"
	remindTaskAt = 9 // o'clock
)

// remindTask is when somebody hears of a task, in days after the day it is due.
var remindTask = []int{-1, 1}

type TaskListItem struct {
	ID           uuid.UUID   `json:"id"`
	Title        string      `json:"title"`
	DueOn        pgtype.Date `json:"due_on"`
	Status       string      `json:"status"`
	AssigneeID   uuid.UUID   `json:"assignee_id"`
	AssigneeName string      `json:"assignee_name"`
	ClosedAt     *time.Time  `json:"closed_at"`
	CreatedAt    time.Time   `json:"created_at"`
}

// TaskList also says what day it is for the society, so that everybody agrees what is late.
type TaskList struct {
	Today pgtype.Date    `json:"today"`
	Tasks []TaskListItem `json:"tasks"`
}

func tasks(ctx context.Context, q *dbgen.Queries, in dbgen.ListTasksParams) (out TaskList, err error) {
	if out.Today, err = q.SocietyToday(ctx, in.SocietyID); err != nil {
		return out, err
	}
	rows, err := q.ListTasks(ctx, in)
	out.Tasks = httpx.Convert(rows, func(r dbgen.ListTasksRow) TaskListItem { return TaskListItem(r) })
	return out, err
}

// Tasks lists everything that is open, what is due first in front.
func (s *Service) Tasks(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out TaskList, err error) {
	err = s.inSociety(ctx, p, societyID, authorization.TaskView, func(q *dbgen.Queries, _ authorization.Resource) error {
		out, err = tasks(ctx, q, dbgen.ListTasksParams{SocietyID: societyID})
		return err
	})
	return out, err
}

func (s *Service) ClosedTasks(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[TaskListItem], err error) {
	err = s.inSociety(ctx, p, societyID, authorization.TaskView, func(q *dbgen.Queries, _ authorization.Resource) error {
		rows, err := q.ListClosedTasks(ctx, dbgen.ListClosedTasksParams{SocietyID: societyID, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListClosedTasksRow) (time.Time, uuid.UUID) { return r.ClosedAt, r.ID },
			func(r dbgen.ListClosedTasksRow) TaskListItem {
				return TaskListItem{r.ID, r.Title, r.DueOn, r.Status, r.AssigneeID, r.AssigneeName, &r.ClosedAt, r.CreatedAt}
			})
		return err
	})
	return page, err
}

// MeetingTasks are what came out of a meeting, done or not.
func (s *Service) MeetingTasks(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out TaskList, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		m, err := loadMeeting(ctx, q, p, id, authorization.CommitteeView)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.TaskView, authorization.Resource{ID: id, TenantID: m.TenantID, SocietyID: m.SocietyID}); err != nil {
			return err
		}
		out, err = tasks(ctx, q, dbgen.ListTasksParams{SocietyID: m.SocietyID, MeetingID: &id})
		return err
	})
	return out, err
}

func (s *Service) ResolutionTasks(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out TaskList, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, _, err := loadResolution(ctx, q, p, id, authorization.CommitteeView)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.TaskView, authorization.Resource{ID: id, TenantID: r.TenantID, SocietyID: r.SocietyID}); err != nil {
			return err
		}
		out, err = tasks(ctx, q, dbgen.ListTasksParams{SocietyID: r.SocietyID, ResolutionID: &id})
		return err
	})
	return out, err
}

type TaskPerson struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// TaskPeople are those who can see tasks, and so can have one.
func (s *Service) TaskPeople(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []TaskPerson, err error) {
	err = s.inSociety(ctx, p, societyID, authorization.TaskManage, func(q *dbgen.Queries, at authorization.Resource) error {
		rows, err := q.ListTaskPeople(ctx, dbgen.ListTaskPeopleParams{SocietyID: &societyID, TenantID: at.TenantID})
		out = httpx.Convert(rows, func(r dbgen.ListTaskPeopleRow) TaskPerson { return TaskPerson{r.ID, r.DisplayName} })
		return err
	})
	return out, err
}

type TaskEvent struct {
	ID        uuid.UUID `json:"id"`
	Kind      string    `json:"kind"`
	Words     *string   `json:"words"`
	CreatedAt time.Time `json:"created_at"`
	CreatedBy string    `json:"created_by"`
}

// TaskSource is the meeting or resolution in which a task was decided. It has no title for somebody who may not read it.
type TaskSource struct {
	Kind  string     `json:"kind"`
	ID    *uuid.UUID `json:"id"`
	Title *string    `json:"title"`
}

type Task struct {
	TaskListItem
	Details   *string     `json:"details"`
	CreatedBy string      `json:"created_by"`
	ClosedBy  *string     `json:"closed_by"`
	Source    *TaskSource `json:"source"`
	Version   int32       `json:"version"`
	Today     pgtype.Date `json:"today"`
	History   []TaskEvent `json:"history"`
	CanManage bool        `json:"can_manage"`
	// CanFinish is also for the person who has the task.
	CanFinish bool `json:"can_finish"`
}

func loadTask(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetTaskRow, bool, error) {
	r, err := q.GetTask(ctx, id)
	t := r.OrganizationTask
	if err := reach(err, p, permission, "task", t.ID, t.TenantID, t.SocietyID); err != nil {
		return r, false, err
	}
	return r, p.Holds(authorization.TaskManage, authorization.Resource{ID: t.ID, TenantID: t.TenantID, SocietyID: t.SocietyID}), nil
}

func (s *Service) Task(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Task, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, manages, err := loadTask(ctx, q, p, id, authorization.TaskView)
		if err != nil {
			return err
		}
		t := r.OrganizationTask
		today, err := q.SocietyToday(ctx, t.SocietyID)
		if err != nil {
			return err
		}
		notes, err := q.ListTaskNotes(ctx, id)
		if err != nil {
			return err
		}
		out = Task{
			TaskListItem: TaskListItem{t.ID, t.Title, t.DueOn, t.Status, t.AssigneeID, r.AssigneeName, t.ClosedAt, t.CreatedAt},
			Details:      t.Details, CreatedBy: r.CreatedByName, ClosedBy: r.ClosedByName, Version: t.Version, Today: today,
			History: httpx.Convert(notes, func(n dbgen.ListTaskNotesRow) TaskEvent {
				return TaskEvent{n.ID, n.Kind, n.Words, n.CreatedAt, n.CreatedByName}
			}),
			CanManage: manages, CanFinish: t.Status == taskOpen && (manages || t.AssigneeID == p.UserID),
		}
		switch {
		case t.MeetingID != nil:
			out.Source = &TaskSource{Kind: "meeting"}
			if _, err := loadMeeting(ctx, q, p, *t.MeetingID, authorization.CommitteeView); err == nil {
				out.Source.ID, out.Source.Title = t.MeetingID, r.MeetingTitle
			} else if !refusedOrMissing(err) {
				return err
			}
		case t.ResolutionID != nil:
			out.Source = &TaskSource{Kind: "resolution"}
			if _, _, err := loadResolution(ctx, q, p, *t.ResolutionID, authorization.CommitteeView); err == nil {
				out.Source.ID, out.Source.Title = t.ResolutionID, r.ResolutionTitle
			} else if !refusedOrMissing(err) {
				return err
			}
		}
		return notification.Seen(ctx, q, p.UserID, subjectTask, id)
	})
	return out, err
}

type TaskDetails struct {
	Title      string      `json:"title"`
	Details    *string     `json:"details"`
	AssigneeID uuid.UUID   `json:"assignee_id"`
	DueOn      pgtype.Date `json:"due_on"`
}

// check looks at the words, and that the person can see tasks. Somebody who has the task already keeps it.
func (in *TaskDetails) check(ctx context.Context, q *dbgen.Queries, tenantID, societyID uuid.UUID, before *uuid.UUID) error {
	in.Title, in.Details = strings.TrimSpace(in.Title), validate.Clean(in.Details)
	var v validate.Validator
	v.Text("title", in.Title, maxTitle)
	v.Optional("details", in.Details, 4000)
	v.Date("due_on", in.DueOn)
	if before == nil || *before != in.AssigneeID {
		people, err := q.ListTaskPeople(ctx, dbgen.ListTaskPeopleParams{SocietyID: &societyID, TenantID: tenantID})
		if err != nil {
			return err
		}
		v.Check(slices.ContainsFunc(people, func(r dbgen.ListTaskPeopleRow) bool { return r.ID == in.AssigneeID }), "assignee_id", "Choose somebody of the office or the committee.")
	}
	return v.Err()
}

type NewTask struct {
	TaskDetails
	MeetingID    *uuid.UUID `json:"meeting_id"`
	ResolutionID *uuid.UUID `json:"resolution_id"`
}

// AddTask gives somebody a task, by itself or out of a meeting or resolution that the giver can read.
func (s *Service) AddTask(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewTask, key string) (uuid.UUID, error) {
	return s.create(ctx, p, societyID, authorization.TaskManage, "society.task.create", key, in, func(q *dbgen.Queries) (uuid.UUID, error) {
		if err := in.check(ctx, q, p.TenantID, societyID, nil); err != nil {
			return uuid.Nil, err
		}
		if in.MeetingID != nil && in.ResolutionID != nil {
			return uuid.Nil, apperr.Invalid(apperr.Detail{Field: "resolution_id", Message: "Choose a meeting or a resolution, not both."})
		}
		if in.MeetingID != nil {
			if m, err := loadMeeting(ctx, q, p, *in.MeetingID, authorization.CommitteeView); err != nil || m.SocietyID != societyID {
				return uuid.Nil, notThere(err, "meeting_id", "Choose a meeting of this society.")
			}
		}
		if in.ResolutionID != nil {
			if r, _, err := loadResolution(ctx, q, p, *in.ResolutionID, authorization.CommitteeView); err != nil || r.SocietyID != societyID {
				return uuid.Nil, notThere(err, "resolution_id", "Choose a resolution of this society.")
			}
		}
		id, err := q.AddTask(ctx, dbgen.AddTaskParams{
			TenantID: p.TenantID, SocietyID: societyID, Title: in.Title, Details: in.Details, AssigneeID: in.AssigneeID, DueOn: in.DueOn,
			MeetingID: in.MeetingID, ResolutionID: in.ResolutionID, CreatedBy: p.UserID,
		})
		if err != nil {
			return id, err
		}
		t := dbgen.OrganizationTask{ID: id, TenantID: p.TenantID, SocietyID: societyID, Title: in.Title, AssigneeID: in.AssigneeID, DueOn: in.DueOn}
		if err := given(ctx, q, p, t); err != nil {
			return id, err
		}
		return id, record(ctx, q, p, "society.task.create", subjectTask, id, societyID, in.Title, map[string]any{"assignee_id": in.AssigneeID, "due_on": in.DueOn})
	})
}

func refusedOrMissing(err error) bool {
	var e *apperr.Error
	return errors.As(err, &e) && (e.Status == http.StatusForbidden || e.Status == http.StatusNotFound)
}

// notThere turns a record that is missing or closed to the reader into a remark about the field.
func notThere(err error, field, message string) error {
	if err != nil && !refusedOrMissing(err) {
		return err
	}
	return apperr.Invalid(apperr.Detail{Field: field, Message: message})
}

// tellAboutTask writes to somebody who still sees tasks. Whoever has left the office hears nothing more of them.
func tellAboutTask(ctx context.Context, q *dbgen.Queries, t dbgen.OrganizationTask, to, except uuid.UUID, subject, title string) error {
	people, err := q.ListTaskPeople(ctx, dbgen.ListTaskPeopleParams{SocietyID: &t.SocietyID, TenantID: t.TenantID})
	if err != nil || !slices.ContainsFunc(people, func(x dbgen.ListTaskPeopleRow) bool { return x.ID == to }) {
		return err
	}
	return notification.Announce(ctx, q, t.TenantID, notification.Announcement{
		SocietyID: t.SocietyID, Topic: notification.Approvals, Title: title, Path: "/tasks/" + t.ID.String(), SubjectType: subject, SubjectID: t.ID, UserID: &to, Except: except,
	})
}

func spokenDay(d pgtype.Date) string { return d.Time.Format("2 January 2006") }

// given tells the person, and plans the reminders.
func given(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, t dbgen.OrganizationTask) error {
	if err := tellAboutTask(ctx, q, t, t.AssigneeID, p.UserID, subjectTask, "You have a task until "+spokenDay(t.DueOn)+": "+t.Title); err != nil {
		return err
	}
	return remindOfTask(ctx, q, t)
}

type taskReminder struct {
	DueOn string `json:"due_on"`
	After int    `json:"after"`
	// Moves is how often the day had been changed by then.
	Moves int64 `json:"moves"`
}

func remindOfTask(ctx context.Context, q *dbgen.Queries, t dbgen.OrganizationTask) error {
	society, err := q.GetSociety(ctx, t.SocietyID)
	if err != nil {
		return err
	}
	zone, err := time.LoadLocation(society.Timezone)
	if err != nil {
		return err
	}
	moves, err := q.CountTaskMoves(ctx, t.ID)
	if err != nil {
		return err
	}
	y, m, d := t.DueOn.Time.Date()
	for _, after := range remindTask {
		at := time.Date(y, m, d+after, remindTaskAt, 0, 0, 0, zone)
		if at.Before(time.Now()) {
			continue
		}
		if err := outbox.Add(ctx, q, outbox.Event{
			TenantID: &t.TenantID, Type: eventTaskDue, AggregateType: subjectTask, AggregateID: t.ID,
			Payload: taskReminder{t.DueOn.Time.Format(time.DateOnly), after, moves}, NotBefore: at,
		}); err != nil {
			return err
		}
	}
	return nil
}

// Handlers returns the background jobs of this package.
func Handlers() map[string]outbox.Handler {
	return map[string]outbox.Handler{eventTaskDue: {Run: taskDue}}
}

// taskDue reminds of a task that is still open and due on the same day. Whoever gave it hears when it is late.
func taskDue(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	var in taskReminder
	if err := json.Unmarshal(e.Payload, &in); err != nil {
		return err
	}
	r, err := q.GetTask(ctx, e.AggregateID)
	if err != nil {
		return err
	}
	t := r.OrganizationTask
	if t.Status != taskOpen || t.DueOn.Time.Format(time.DateOnly) != in.DueOn {
		return nil
	}
	if moves, err := q.CountTaskMoves(ctx, t.ID); err != nil || moves != in.Moves {
		return err
	}
	if in.After < 0 {
		return tellAboutTask(ctx, q, t, t.AssigneeID, uuid.Nil, subjectTask, "Your task is due tomorrow: "+t.Title)
	}
	if err := tellAboutTask(ctx, q, t, t.AssigneeID, uuid.Nil, subjectTask, "Your task is late: "+t.Title); err != nil || t.CreatedBy == t.AssigneeID {
		return err
	}
	return tellAboutTask(ctx, q, t, t.CreatedBy, uuid.Nil, subjectTask, "A task is late, given to "+r.AssigneeName+": "+t.Title)
}

// changeTask locks the task, and runs fn with it.
func (s *Service) changeTask(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.OrganizationTask, bool) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		_, manages, err := loadTask(ctx, q, p, id, permission)
		if err != nil {
			return err
		}
		t, err := q.LockTask(ctx, id)
		if err != nil {
			return err
		}
		return fn(q, t, manages)
	})
}

var errTaskClosed = apperr.Conflict("INVALID_TRANSITION", "This task is closed already, or open again. Look at it once more.")

type TaskChange struct {
	TaskDetails
	Version int32 `json:"version"`
}

func (s *Service) UpdateTask(ctx context.Context, p *authorization.Principal, id uuid.UUID, in TaskChange) error {
	return s.changeTask(ctx, p, id, authorization.TaskManage, func(q *dbgen.Queries, t dbgen.OrganizationTask, _ bool) error {
		if err := in.check(ctx, q, t.TenantID, t.SocietyID, &t.AssigneeID); err != nil {
			return err
		}
		if t.Status != taskOpen {
			return errTaskClosed
		}
		if t.Version != in.Version {
			return apperr.StaleVersion()
		}
		if err := q.UpdateTask(ctx, dbgen.UpdateTaskParams{Title: in.Title, Details: in.Details, AssigneeID: in.AssigneeID, DueOn: in.DueOn, ID: id}); err != nil {
			return err
		}
		after := t
		after.Title, after.AssigneeID, after.DueOn = in.Title, in.AssigneeID, in.DueOn
		moved := !t.DueOn.Time.Equal(in.DueOn.Time)
		if t.AssigneeID != in.AssigneeID {
			if err := tellAboutTask(ctx, q, after, in.AssigneeID, p.UserID, subjectTask, "You have a task until "+spokenDay(in.DueOn)+": "+in.Title); err != nil {
				return err
			}
		} else if moved {
			if err := tellAboutTask(ctx, q, after, in.AssigneeID, p.UserID, subjectTask, "Your task is now due on "+spokenDay(in.DueOn)+": "+in.Title); err != nil {
				return err
			}
		}
		if moved {
			words := t.DueOn.Time.Format(time.DateOnly) + " " + in.DueOn.Time.Format(time.DateOnly)
			if err := noteTask(ctx, q, p, t, taskMoved, &words); err != nil {
				return err
			}
			if err := remindOfTask(ctx, q, after); err != nil {
				return err
			}
		}
		return record(ctx, q, p, "society.task.update", subjectTask, id, t.SocietyID, in.Title, audit.Changes(
			"title", t.Title, in.Title, "due_on", t.DueOn.Time.Format(time.DateOnly), in.DueOn.Time.Format(time.DateOnly), "assignee_id", t.AssigneeID.String(), in.AssigneeID.String()))
	})
}

func noteTask(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, t dbgen.OrganizationTask, kind string, words *string) error {
	return q.AddTaskNote(ctx, dbgen.AddTaskNoteParams{TenantID: t.TenantID, SocietyID: t.SocietyID, TaskID: t.ID, Kind: kind, Words: words, CreatedBy: p.UserID})
}

type TaskWords struct {
	Words *string `json:"words"`
}

func (in *TaskWords) check(needed bool) error {
	in.Words = validate.Clean(in.Words)
	var v validate.Validator
	v.Check(!needed || in.Words != nil, "words", "Write something.")
	v.Optional("words", in.Words, 2000)
	return v.Err()
}

var errNotYourTask = refused("This task belongs to somebody else.")

// AddTaskNote is for the person who has the task and for those who manage tasks. The other side hears of it.
func (s *Service) AddTaskNote(ctx context.Context, p *authorization.Principal, id uuid.UUID, in TaskWords) error {
	return s.changeTask(ctx, p, id, authorization.TaskView, func(q *dbgen.Queries, t dbgen.OrganizationTask, manages bool) error {
		if err := in.check(true); err != nil {
			return err
		}
		if !manages && t.AssigneeID != p.UserID {
			return errNotYourTask
		}
		if err := noteTask(ctx, q, p, t, taskNote, in.Words); err != nil {
			return err
		}
		other := t.AssigneeID
		if p.UserID == t.AssigneeID {
			other = t.CreatedBy
		}
		if err := tellAboutTask(ctx, q, t, other, p.UserID, subjectTask, "Somebody wrote about a task: "+t.Title); err != nil {
			return err
		}
		return record(ctx, q, p, "society.task.note", subjectTask, id, t.SocietyID, t.Title, nil)
	})
}

// TaskDone is for the person who has the task and for those who manage tasks.
func (s *Service) TaskDone(ctx context.Context, p *authorization.Principal, id uuid.UUID, in TaskWords) error {
	return s.closeTask(ctx, p, id, authorization.TaskView, taskDone, in, "A task is done: ")
}

// DropTask is for a task that nobody needs any more.
func (s *Service) DropTask(ctx context.Context, p *authorization.Principal, id uuid.UUID, in TaskWords) error {
	return s.closeTask(ctx, p, id, authorization.TaskManage, taskDropped, in, "A task is no longer needed: ")
}

func (s *Service) closeTask(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission, status string, in TaskWords, title string) error {
	if err := in.check(false); err != nil {
		return err
	}
	return s.changeTask(ctx, p, id, permission, func(q *dbgen.Queries, t dbgen.OrganizationTask, manages bool) error {
		if !manages && t.AssigneeID != p.UserID {
			return errNotYourTask
		}
		if t.Status != taskOpen {
			return errTaskClosed
		}
		if err := q.CloseTask(ctx, dbgen.CloseTaskParams{Status: status, ClosedBy: p.UserID, ID: id}); err != nil {
			return err
		}
		if err := noteTask(ctx, q, p, t, status, in.Words); err != nil {
			return err
		}
		for _, to := range slices.Compact([]uuid.UUID{t.AssigneeID, t.CreatedBy}) {
			if err := tellAboutTask(ctx, q, t, to, p.UserID, subjectClosedTask, title+t.Title); err != nil {
				return err
			}
		}
		return record(ctx, q, p, "society.task."+status, subjectTask, id, t.SocietyID, t.Title, nil)
	})
}

func (s *Service) ReopenTask(ctx context.Context, p *authorization.Principal, id uuid.UUID, in TaskWords) error {
	if err := in.check(false); err != nil {
		return err
	}
	return s.changeTask(ctx, p, id, authorization.TaskManage, func(q *dbgen.Queries, t dbgen.OrganizationTask, _ bool) error {
		if t.Status == taskOpen {
			return errTaskClosed
		}
		if err := q.ReopenTask(ctx, id); err != nil {
			return err
		}
		if err := noteTask(ctx, q, p, t, taskReopened, in.Words); err != nil {
			return err
		}
		if err := tellAboutTask(ctx, q, t, t.AssigneeID, p.UserID, subjectTask, "A task is open again: "+t.Title); err != nil {
			return err
		}
		return record(ctx, q, p, "society.task.reopen", subjectTask, id, t.SocietyID, t.Title, nil)
	})
}
