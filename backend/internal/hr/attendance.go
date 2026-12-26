package hr

import (
	"context"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// How an entry came about.
const (
	in, out        = "in", "out"
	fromSelf       = "self"
	fromSupervisor = "supervisor"
	fromMachine    = "device"

	// longestShift is after how long somebody who did not check out counts as having forgotten it.
	longestShift = 16 * time.Hour
	// lateEntry is how many days back a supervisor can still enter something.
	lateEntry = 62
)

type AttendanceEvent struct {
	ID         uuid.UUID `json:"id"`
	Kind       string    `json:"kind"`
	HappenedAt time.Time `json:"happened_at"`
	// Source is "self", "supervisor" or "device".
	Source          string    `json:"source"`
	Note            *string   `json:"note"`
	CreatedAt       time.Time `json:"created_at"`
	RecordedBy      *string   `json:"recorded_by"`
	CancelledReason *string   `json:"cancelled_reason"`
	CancelledBy     *string   `json:"cancelled_by"`
}

type WorkDay struct {
	Day        pgtype.Date `json:"day"`
	FirstIn    time.Time   `json:"first_in"`
	LastOut    *time.Time  `json:"last_out"`
	Minutes    int32       `json:"minutes"`
	Unfinished bool        `json:"unfinished"`
}

type Attendance struct {
	Days   []WorkDay         `json:"days"`
	Events []AttendanceEvent `json:"events"`
}

func getPeriod[T any](rec endpoint.Record, fn func(context.Context, *authorization.Principal, uuid.UUID, url.Values) (T, error)) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		return endpoint.Get(rec, func(ctx context.Context, p *authorization.Principal, id uuid.UUID) (T, error) {
			return fn(ctx, p, id, r.URL.Query())
		})(w, r)
	}
}

func (s *Service) Attendance(ctx context.Context, p *authorization.Principal, id uuid.UUID, query url.Values) (a Attendance, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := load(ctx, q, p, id, authorization.EmployeeView, false)
		if err != nil {
			return err
		}
		loc, err := zone(ctx, q, r.HrEmployee.SocietyID)
		if err != nil {
			return err
		}
		today := accounting.Day(time.Now().In(loc))
		firstDay, lastDay, from, until, err := period(query, loc, accounting.Day(today.Time.AddDate(0, 0, -30)), today)
		if err != nil {
			return err
		}
		if a.Days, err = workDays(ctx, q, id, firstDay, lastDay); err != nil {
			return err
		}
		rows, err := q.ListAttendanceOf(ctx, dbgen.ListAttendanceOfParams{EmployeeID: id, FromTime: from, UntilTime: until})
		a.Events = httpx.Convert(rows, func(r dbgen.ListAttendanceOfRow) AttendanceEvent {
			return AttendanceEvent{r.ID, r.Kind, r.HappenedAt, r.Source, r.Note, r.CreatedAt, r.RecordedByName, r.CancelledReason, r.CancelledByName}
		})
		return err
	})
	return a, err
}

func workDays(ctx context.Context, q *dbgen.Queries, id uuid.UUID, from, until pgtype.Date) ([]WorkDay, error) {
	rows, err := q.ListAttendanceDays(ctx, dbgen.ListAttendanceDaysParams{EmployeeID: id, FromDay: from, UntilDay: until})
	return httpx.Convert(rows, func(r dbgen.ListAttendanceDaysRow) WorkDay { return WorkDay(r) }), err
}

type NewAttendance struct {
	Kind       string    `json:"kind"`
	HappenedAt time.Time `json:"happened_at"`
	Note       string    `json:"note"`
}

// EnterAttendance is for somebody who could not check in. The entry shows who made it and why.
func (s *Service) EnterAttendance(ctx context.Context, p *authorization.Principal, id uuid.UUID, input NewAttendance) (event uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := load(ctx, q, p, id, authorization.AttendanceRecord, true)
		if err != nil {
			return err
		}
		e := r.HrEmployee
		if err := notOwn(p, e); err != nil {
			return err
		}
		loc, err := zone(ctx, q, e.SocietyID)
		if err != nil {
			return err
		}
		note := validate.Clean(&input.Note)
		now, day := time.Now(), accounting.Day(input.HappenedAt.In(loc))
		var v validate.Validator
		v.OneOf("kind", input.Kind, in, out)
		v.Text("note", deref(note), 300)
		v.Check(!input.HappenedAt.After(now), "happened_at", "Choose a time that has passed.")
		v.Check(input.HappenedAt.After(now.AddDate(0, 0, -lateEntry)), "happened_at", "This is more than 62 days ago.")
		// A night shift may end on the day after the last one.
		v.Check(!day.Time.Before(e.JoinedOn.Time) && (!e.LeftOn.Valid || !day.Time.After(e.LeftOn.Time.AddDate(0, 0, 1))), "happened_at", "They did not work here then.")
		if err := v.Err(); err != nil {
			return err
		}
		event, err = enter(ctx, q, p, e, dbgen.AddAttendanceParams{Kind: input.Kind, HappenedAt: input.HappenedAt, Source: fromSupervisor, Note: note})
		return err
	})
	return event, err
}

func enter(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, e dbgen.HrEmployee, a dbgen.AddAttendanceParams) (uuid.UUID, error) {
	a.TenantID, a.SocietyID, a.EmployeeID, a.RecordedBy = e.TenantID, e.SocietyID, e.ID, &p.UserID
	a.HappenedAt = a.HappenedAt.Truncate(time.Second)
	id, err := q.AddAttendance(ctx, a)
	if database.IsUniqueViolation(err) {
		return id, apperr.Conflict("ENTERED_ALREADY", "This time is entered already.")
	}
	if err != nil {
		return id, err
	}
	return id, record(ctx, q, p, e, "hr.attendance.record", map[string]any{"event_id": id, "kind": a.Kind, "happened_at": a.HappenedAt, "source": a.Source})
}

type Arrival struct {
	Kind string `json:"kind"`
}

// CheckInOrOut is for people themselves. The time is ours, so nobody can enter another.
func (s *Service) CheckInOrOut(ctx context.Context, p *authorization.Principal, id uuid.UUID, input Arrival) (event uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		e, err := own(ctx, q, p, id)
		if err != nil {
			return err
		}
		var v validate.Validator
		v.OneOf("kind", input.Kind, in, out)
		if err := v.Err(); err != nil {
			return err
		}
		since, err := here(ctx, q, id)
		if err != nil {
			return err
		}
		if input.Kind == in && since != nil {
			return apperr.Conflict("CHECKED_IN", "You are checked in already.")
		}
		if input.Kind == out && since == nil {
			return apperr.Conflict("NOT_CHECKED_IN", "You are not checked in. If you forgot it, ask your supervisor to enter the time.")
		}
		event, err = enter(ctx, q, p, e, dbgen.AddAttendanceParams{Kind: input.Kind, HappenedAt: time.Now(), Source: fromSelf})
		return err
	})
	return event, err
}

// here says since when somebody is at work, or nil.
func here(ctx context.Context, q *dbgen.Queries, id uuid.UUID) (*time.Time, error) {
	last, err := q.LastAttendance(ctx, dbgen.LastAttendanceParams{EmployeeID: id, Until: time.Now()})
	if database.IsNoRows(err) || err == nil && (last.Kind != in || time.Since(last.HappenedAt) > longestShift) {
		return nil, nil //nolint:nilnil // They are not.
	}
	return &last.HappenedAt, err
}

// own finds the reader's own employment.
func own(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (dbgen.HrEmployee, error) {
	r, err := load(ctx, q, p, id, authorization.WorkUse, true)
	e := r.HrEmployee
	if err != nil {
		return e, err
	}
	today, err := accounting.Today(ctx, q, e.SocietyID)
	if err == nil && (e.JoinedOn.Time.After(today.Time) || e.LeftOn.Valid && e.LeftOn.Time.Before(today.Time)) {
		err = apperr.Conflict("NOT_WORKING", "You do not work here today.")
	}
	return e, err
}

// CancelAttendance crosses out a wrong entry. It stays visible, with the reason.
func (s *Service) CancelAttendance(ctx context.Context, p *authorization.Principal, id uuid.UUID, reason accounting.Reason) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		a, err := q.GetAttendance(ctx, id)
		if err != nil {
			return accounting.Found(err, "entry")
		}
		r, err := q.GetEmployee(ctx, a.EmployeeID)
		if err != nil {
			return err
		}
		if err := allow(p, r, authorization.AttendanceRecord, "entry"); err != nil {
			return err
		}
		if err := notOwn(p, r.HrEmployee); err != nil {
			return err
		}
		if err := reason.Check(); err != nil {
			return err
		}
		n, err := q.CancelAttendance(ctx, dbgen.CancelAttendanceParams{EventID: id, TenantID: a.TenantID, SocietyID: a.SocietyID, Reason: reason.Reason, CancelledBy: p.UserID})
		if err != nil {
			return err
		}
		if n == 0 {
			return apperr.Conflict("NOT_POSSIBLE", "This entry is crossed out already.")
		}
		return record(ctx, q, p, r.HrEmployee, "hr.attendance.cancel", map[string]any{"event_id": id, "kind": a.Kind, "happened_at": a.HappenedAt, "reason": reason.Reason})
	})
}
