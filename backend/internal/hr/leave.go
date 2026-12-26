package hr

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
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
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

type LeaveTypeInput struct {
	Name string `json:"name"`
	// DaysPerYear is for each calendar year. Null is as many as they need.
	DaysPerYear *float64 `json:"days_per_year"`
	// Paid only sorts the days for the monthly pay. Nothing is taken off on its own.
	Paid bool `json:"paid"`
}

func (in *LeaveTypeInput) check() error {
	in.Name = strings.TrimSpace(in.Name)
	var v validate.Validator
	v.Text("name", in.Name, 60)
	if d := in.DaysPerYear; d != nil {
		v.Check(*d >= 0 && *d <= 366 && *d*2 == math.Trunc(*d*2), "days_per_year", "Enter whole or half days, at most 366.")
	}
	return v.Err()
}

type LeaveType struct {
	ID uuid.UUID `json:"id"`
	LeaveTypeInput
	Status  string `json:"status"`
	Version int32  `json:"version"`
}

func (s *Service) LeaveTypes(ctx context.Context, p *authorization.Principal, at Place, _ url.Values) (out []LeaveType, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if err := all(ctx, q, p, at, authorization.EmployeeManage); err != nil {
			return err
		}
		rows, err := q.ListLeaveTypes(ctx, dbgen.ListLeaveTypesParams{SocietyID: at.SocietyID, ClubID: at.ClubID})
		out = httpx.Convert(rows, func(t dbgen.HrLeaveType) LeaveType {
			return LeaveType{t.ID, LeaveTypeInput{t.Name, t.DaysPerYear, t.Paid}, t.Status, t.Version}
		})
		return err
	})
	return out, err
}

type NewLeaveType struct {
	ClubID *uuid.UUID `json:"club_id"`
	LeaveTypeInput
}

func (s *Service) AddLeaveType(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewLeaveType) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if err := all(ctx, q, p, Place{societyID, in.ClubID}, authorization.EmployeeManage); err != nil {
			return err
		}
		if err := in.check(); err != nil {
			return err
		}
		id, err = q.CreateLeaveType(ctx, dbgen.CreateLeaveTypeParams{TenantID: p.TenantID, SocietyID: societyID, ClubID: in.ClubID, Name: in.Name, DaysPerYear: in.DaysPerYear, Paid: in.Paid})
		if database.IsUniqueViolation(err) {
			return accounting.Field("name", "There is already a kind of leave with this name.")
		}
		if err != nil {
			return err
		}
		return recordEvent(ctx, q, p.TenantID, societyID, &p.UserID, "hr.leave_type.create", "leave_type", id, map[string]any{"target": in.Name})
	})
	return id, err
}

type LeaveTypeUpdate struct {
	LeaveTypeInput
	Status  string `json:"status"`
	Version int32  `json:"version"`
}

func (s *Service) UpdateLeaveType(ctx context.Context, p *authorization.Principal, id uuid.UUID, in LeaveTypeUpdate) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		const what = "kind of leave"
		t, err := q.GetLeaveType(ctx, id)
		if err != nil {
			return accounting.Found(err, what)
		}
		if err := all(ctx, q, p, Place{t.SocietyID, t.ClubID}, authorization.EmployeeManage); err != nil {
			if apperr.Refused(err) {
				err = apperr.NotFound(what)
			}
			return err
		}
		if err := in.check(); err != nil {
			return err
		}
		var v validate.Validator
		v.OneOf("status", in.Status, active, "closed")
		if err := v.Err(); err != nil {
			return err
		}
		n, err := q.UpdateLeaveType(ctx, dbgen.UpdateLeaveTypeParams{Name: in.Name, DaysPerYear: in.DaysPerYear, Paid: in.Paid, Status: in.Status, ID: id, Version: in.Version})
		if database.IsUniqueViolation(err) {
			return accounting.Field("name", "There is already a kind of leave with this name.")
		}
		if err := accounting.One(n, err); err != nil {
			return err
		}
		return recordEvent(ctx, q, t.TenantID, t.SocietyID, &p.UserID, "hr.leave_type.update", "leave_type", id, map[string]any{"target": in.Name, "status": in.Status})
	})
}

type LeaveBalance struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	DaysPerYear *float64  `json:"days_per_year"`
	Paid        bool      `json:"paid"`
	Taken       float64   `json:"taken"`
	Waiting     float64   `json:"waiting"`
}

type LeaveRequest struct {
	ID           uuid.UUID   `json:"id"`
	EmployeeID   uuid.UUID   `json:"employee_id"`
	EmployeeName string      `json:"employee_name"`
	TypeName     string      `json:"type_name"`
	Paid         bool        `json:"paid"`
	FirstDay     pgtype.Date `json:"first_day"`
	LastDay      pgtype.Date `json:"last_day"`
	HalfDay      bool        `json:"half_day"`
	Days         float64     `json:"days"`
	Note         *string     `json:"note"`
	Status       string      `json:"status"`
	DecisionNote *string     `json:"decision_note"`
	DecidedBy    *string     `json:"decided_by"`
	CreatedAt    time.Time   `json:"created_at"`
	// IsYou keeps the reader from deciding about their own leave.
	IsYou bool `json:"is_you"`
}

func leaveOf(p *authorization.Principal, r dbgen.ListLeaveRequestsRow) LeaveRequest {
	return LeaveRequest{
		r.ID, r.EmployeeID, r.EmployeeName, r.TypeName, r.Paid, r.FirstDay, r.LastDay, r.HalfDay, r.Days, r.Note, r.Status, r.DecisionNote, r.DecidedByName,
		r.CreatedAt, r.UserID != nil && *r.UserID == p.UserID,
	}
}

func (s *Service) getLeaveRequests(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		at, err := placeOf(r, rec)
		if err != nil {
			return err
		}
		c, err := httpx.ParseCursor(r)
		if err != nil {
			return err
		}
		ctx, p := r.Context(), authorization.FromContext(r.Context())
		var page httpx.PageOf[LeaveRequest]
		if err := s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
			leader, err := inPlace(ctx, q, p, at, authorization.LeaveApprove)
			if err != nil {
				return err
			}
			rows, err := q.ListLeaveRequests(ctx, dbgen.ListLeaveRequestsParams{
				SocietyID: at.SocietyID, ClubID: at.ClubID, Supervisor: leader, WaitingOnly: r.URL.Query().Get("waiting") == "true",
				BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
			})
			page = httpx.NewPage(rows, c,
				func(r dbgen.ListLeaveRequestsRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
				func(r dbgen.ListLeaveRequestsRow) LeaveRequest { return leaveOf(p, r) })
			return err
		}); err != nil {
			return err
		}
		return httpx.Page(w, r, page)
	}
}

// Leave is what a person may take this year and what they asked for lately.
type Leave struct {
	Year     int            `json:"year"`
	Balances []LeaveBalance `json:"balances"`
	Requests []LeaveRequest `json:"requests"`
}

func (s *Service) Leave(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Leave, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := load(ctx, q, p, id, authorization.EmployeeView, false)
		if err != nil {
			return err
		}
		out, err = leaveFor(ctx, q, p, r.HrEmployee)
		return err
	})
	return out, err
}

func leaveFor(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, e dbgen.HrEmployee) (out Leave, err error) {
	today, err := accounting.Today(ctx, q, e.SocietyID)
	if err != nil {
		return out, err
	}
	out.Year = today.Time.Year()
	if out.Balances, err = balances(ctx, q, e.ID, out.Year); err != nil {
		return out, err
	}
	rows, err := q.ListLeaveRequests(ctx, dbgen.ListLeaveRequestsParams{SocietyID: e.SocietyID, ClubID: e.ClubID, EmployeeID: &e.ID, BeforeAt: time.Now().Add(time.Hour), RowLimit: 50})
	out.Requests = httpx.Convert(rows, func(r dbgen.ListLeaveRequestsRow) LeaveRequest { return leaveOf(p, r) })
	return out, err
}

func balances(ctx context.Context, q *dbgen.Queries, id uuid.UUID, year int) ([]LeaveBalance, error) {
	rows, err := q.ListLeaveBalances(ctx, dbgen.ListLeaveBalancesParams{EmployeeID: id, Year: int32(year)}) //nolint:gosec // A year.
	return httpx.Convert(rows, func(r dbgen.ListLeaveBalancesRow) LeaveBalance { return LeaveBalance(r) }), err
}

type NewLeave struct {
	LeaveTypeID uuid.UUID   `json:"leave_type_id"`
	FirstDay    pgtype.Date `json:"first_day"`
	LastDay     pgtype.Date `json:"last_day"`
	HalfDay     bool        `json:"half_day"`
	Note        *string     `json:"note"`
}

func (s *Service) AskForLeave(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewLeave, key string) (leave uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		e, err := own(ctx, q, p, id)
		if err != nil {
			return err
		}
		leave, err = accounting.Once(ctx, q, p, "hr.leave.request", key, in, func() (uuid.UUID, error) { return ask(ctx, q, p, e, in) })
		return err
	})
	return leave, err
}

// EnterLeave is for people without a login, who ask their supervisor. Someone still has to approve it.
func (s *Service) EnterLeave(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewLeave, key string) (leave uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := load(ctx, q, p, id, authorization.LeaveApprove, true)
		if err != nil {
			return err
		}
		if err := notOwn(p, r.HrEmployee); err != nil {
			return err
		}
		leave, err = accounting.Once(ctx, q, p, "hr.leave.enter", key, in, func() (uuid.UUID, error) { return ask(ctx, q, p, r.HrEmployee, in) })
		return err
	})
	return leave, err
}

// workingDays counts the days between two that are not days off.
func workingDays(first, last time.Time, off []int16) (n int) {
	for day := first; !day.After(last); day = day.AddDate(0, 0, 1) {
		if !slices.Contains(off, int16(day.Weekday())) { //nolint:gosec // 0 to 6.
			n++
		}
	}
	return n
}

// ask runs with the lock on the employee, so that two requests cannot use the same days.
func ask(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, e dbgen.HrEmployee, in NewLeave) (id uuid.UUID, err error) {
	in.Note = validate.Clean(in.Note)
	if in.HalfDay {
		in.LastDay = in.FirstDay
	}
	today, err := accounting.Today(ctx, q, e.SocietyID)
	if err != nil {
		return id, err
	}
	var v validate.Validator
	v.Date("first_day", in.FirstDay)
	v.Date("last_day", in.LastDay)
	v.Optional("note", in.Note, 500)
	if err := v.Err(); err != nil {
		return id, err
	}
	first, last := in.FirstDay.Time, in.LastDay.Time
	v.Check(!last.Before(first), "last_day", "Choose a day that is not before the first one.")
	v.Check(first.Year() == last.Year(), "last_day", "Ask for each calendar year on its own.")
	v.Check(!first.Before(today.Time.AddDate(0, 0, -lateEntry)), "first_day", "This is more than 62 days ago.")
	v.Check(!last.After(today.Time.AddDate(1, 0, 0)), "last_day", "Choose days within a year.")
	v.Check(!first.Before(e.JoinedOn.Time) && (!e.LeftOn.Valid || !last.After(e.LeftOn.Time)), "first_day", "The days have to be within the time of the employment.")
	if err := v.Err(); err != nil {
		return id, err
	}
	days := float64(workingDays(first, last, e.DaysOff))
	if days == 0 {
		return id, accounting.Field("first_day", "These are days off anyway.")
	}
	if in.HalfDay {
		days = 0.5
	}
	all, err := balances(ctx, q, e.ID, first.Year())
	if err != nil {
		return id, err
	}
	at := slices.IndexFunc(all, func(b LeaveBalance) bool { return b.ID == in.LeaveTypeID })
	if at < 0 {
		return id, accounting.Field("leave_type_id", "Choose a kind of leave from the list.")
	}
	if b := all[at]; b.DaysPerYear != nil && b.Taken+b.Waiting+days > *b.DaysPerYear {
		return id, accounting.Field("last_day", fmt.Sprintf("This takes %s days, and %s are left of this kind in %d.", number(days), number(max(*b.DaysPerYear-b.Taken-b.Waiting, 0)), first.Year()))
	}
	id, err = q.CreateLeaveRequest(ctx, dbgen.CreateLeaveRequestParams{
		TenantID: e.TenantID, SocietyID: e.SocietyID, EmployeeID: e.ID, LeaveTypeID: in.LeaveTypeID, FirstDay: in.FirstDay, LastDay: in.LastDay,
		HalfDay: in.HalfDay, Days: days, Note: in.Note, CreatedBy: p.UserID,
	})
	if database.Violated(err) == "leave_requests_do_not_overlap" {
		return id, accounting.Field("first_day", "There is already a request for some of these days.")
	}
	if err != nil {
		return id, err
	}
	if err := tellDecider(ctx, q, e, p.UserID, e.Name+" asks for leave from "+dayName(in.FirstDay)); err != nil {
		return id, err
	}
	if err := outbox.Add(ctx, q, outbox.Event{
		TenantID: &e.TenantID, Type: eventLeave, AggregateType: "leave_request", AggregateID: id, NotBefore: time.Now().AddDate(0, 0, leaveDays),
	}); err != nil {
		return id, err
	}
	return id, record(ctx, q, p, e, "hr.leave.request", map[string]any{"leave_request_id": id, "first_day": in.FirstDay, "last_day": in.LastDay, "days": days})
}

func number(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }

const leavePath = "/staff/leave"

// tellDecider addresses the supervisor of a person, or the office if they have none who can sign in.
func tellDecider(ctx context.Context, q *dbgen.Queries, e dbgen.HrEmployee, except uuid.UUID, title string) error {
	r, err := q.GetEmployee(ctx, e.ID)
	if err != nil {
		return err
	}
	if r.SupervisorLogin == nil || *r.SupervisorLogin == except {
		return tellOffice(ctx, q, e, authorization.LeaveApprove, except, title, leavePath)
	}
	return tellPersonAt(ctx, q, e, *r.SupervisorLogin, title, leavePath)
}

// remindLeave tells the office of a request that the supervisor has not decided.
func remindLeave(ctx context.Context, q *dbgen.Queries, event dbgen.IntegrationsOutboxEvent) error {
	l, err := q.GetLeaveRequest(ctx, event.AggregateID)
	if err != nil || l.HrLeaveRequest.Status != waiting {
		return err
	}
	r, err := q.GetEmployee(ctx, l.HrLeaveRequest.EmployeeID)
	if err != nil {
		return err
	}
	e := r.HrEmployee
	return tellOffice(ctx, q, e, authorization.LeaveApprove, deref(e.UserID), "Nobody has decided yet about the leave of "+e.Name+" from "+dayName(l.HrLeaveRequest.FirstDay), leavePath)
}

// decideLeave moves a request on. Nobody decides about their own, except to take it back.
func (s *Service) decideLeave(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission, status string, note *string, from string) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		const what = "leave request"
		l, err := q.GetLeaveRequest(ctx, id)
		if err != nil {
			return accounting.Found(err, what)
		}
		request := l.HrLeaveRequest
		if _, err := q.LockEmployee(ctx, request.EmployeeID); err != nil {
			return err
		}
		r, err := q.GetEmployee(ctx, request.EmployeeID)
		if err != nil {
			return err
		}
		if err := allow(p, r, permission, what); err != nil {
			return err
		}
		if err := accounting.CheckReason(note); err != nil {
			return err
		}
		e := r.HrEmployee
		if status != withdrawn {
			if err := notOwn(p, e); err != nil {
				return err
			}
		}
		n, err := q.DecideLeaveRequest(ctx, dbgen.DecideLeaveRequestParams{Status: status, DecidedBy: &p.UserID, DecisionNote: note, ID: id, FromStatus: from})
		if err != nil {
			return err
		}
		if n == 0 {
			return apperr.Conflict("INVALID_TRANSITION", "This request has changed. Load the page again.")
		}
		days := dayName(request.FirstDay)
		title := map[string]string{
			approved: "Your leave from " + days + " was approved", declined: "Your leave from " + days + " was not approved", cancelled: "Your leave from " + days + " was cancelled",
		}[status]
		if title != "" {
			if err := tellEmployee(ctx, q, e, p.UserID, title); err != nil {
				return err
			}
		}
		action := map[string]string{approved: "approve", declined: "decline", cancelled: "cancel", withdrawn: "withdraw"}[status]
		return record(ctx, q, p, e, "hr.leave."+action, map[string]any{"leave_request_id": id, "first_day": request.FirstDay, "last_day": request.LastDay})
	})
}

func (s *Service) ApproveLeave(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.decideLeave(ctx, p, id, authorization.LeaveApprove, approved, nil, waiting)
}

func (s *Service) DeclineLeave(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.decideLeave(ctx, p, id, authorization.LeaveApprove, declined, &in.Reason, waiting)
}

// CancelLeave takes back leave that was approved, for example when plans change.
func (s *Service) CancelLeave(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.decideLeave(ctx, p, id, authorization.LeaveApprove, cancelled, &in.Reason, approved)
}

func (s *Service) WithdrawLeave(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.decideLeave(ctx, p, id, authorization.WorkUse, withdrawn, nil, waiting)
}
