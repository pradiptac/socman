// Package hr keeps the records of staff: who works here, when they come and go, their leave and what they are
// paid. A club has its own staff. It calculates nothing that a law prescribes. See ADR-0024.
package hr

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
)

type Service struct {
	db     *database.DB
	files  document.Shelf
	logins *authorization.Service
}

func NewService(db *database.DB, store document.Store, logins *authorization.Service) *Service {
	return &Service{db, document.NewShelf(db, store), logins}
}

func (s *Service) Routes() []httpx.Route {
	society := endpoint.Record{Param: "societyId", What: "society"}
	person := endpoint.Record{Param: "employeeId", What: "employee"}
	doc := endpoint.Record{Param: "documentId", What: "document"}
	shift := endpoint.Record{Param: "shiftId", What: "shift"}
	event := endpoint.Record{Param: "eventId", What: "entry"}
	kind := endpoint.Record{Param: "leaveTypeId", What: "kind of leave"}
	leave := endpoint.Record{Param: "leaveRequestId", What: "leave request"}
	run := endpoint.Record{Param: "payrollRunId", What: "payroll"}
	record := endpoint.Record{Param: "payrollRecordId", What: "payroll record"}
	route := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.Permitted, Permission: permission, Handler: h}
	}
	// Those who prepare the pay and those who approve its total both read a month, and each sees their part.
	either := func(method, path string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.SignedIn, Handler: h}
	}
	const view, manage, roster = authorization.EmployeeView, authorization.EmployeeManage, authorization.RosterManage
	const attendance, decide = authorization.AttendanceRecord, authorization.LeaveApprove
	const pay, approvePay = authorization.PayrollManage, authorization.PayrollApprove
	return []httpx.Route{
		either("GET", "/societies/{societyId}/workplaces", endpoint.Get(society, s.Workplaces)),
		route("GET", "/societies/{societyId}/staff-summary", authorization.StaffSummaryView, atPlace(society, s.Summary)),

		route("GET", "/societies/{societyId}/employees", view, atPlace(society, s.Employees)),
		route("POST", "/societies/{societyId}/employees", manage, endpoint.CreateOnce(society, s.AddEmployee)),
		route("GET", "/employees/{employeeId}", view, endpoint.Get(person, s.Employee)),
		route("PATCH", "/employees/{employeeId}", manage, endpoint.Act(person, s.UpdateEmployee)),
		route("POST", "/employees/{employeeId}/end", manage, endpoint.Act(person, s.EndEmployment)),
		route("POST", "/employees/{employeeId}/invite", manage, endpoint.Do(person, s.Invite)),
		route("GET", "/employees/{employeeId}/pay-rates", authorization.PayrollView, endpoint.Get(person, s.PayRates)),
		route("POST", "/employees/{employeeId}/pay-rates", pay, endpoint.Create(person, s.AddPayRate)),
		route("POST", "/employees/{employeeId}/documents", manage, endpoint.Create(person, s.AddDocument)),
		route("POST", "/employee-documents/{documentId}/file", manage, s.attachDocument(doc)),
		route("GET", "/employee-documents/{documentId}/file", manage, s.fetchDocument(doc)),
		route("DELETE", "/employee-documents/{documentId}", manage, endpoint.Do(doc, s.RemoveDocument)),

		route("GET", "/societies/{societyId}/staff-shifts", view, atPlace(society, s.Shifts)),
		route("POST", "/societies/{societyId}/staff-shifts", roster, endpoint.Make(society, s.AddShifts)),
		route("POST", "/staff-shifts/{shiftId}/cancel", roster, endpoint.Do(shift, s.CancelShift)),

		route("GET", "/societies/{societyId}/staff-attendance", attendance, atPlace(society, s.Day)),
		route("GET", "/employees/{employeeId}/attendance-events", view, getPeriod(person, s.Attendance)),
		route("POST", "/employees/{employeeId}/attendance-events", attendance, endpoint.Create(person, s.EnterAttendance)),
		route("POST", "/attendance-events/{eventId}/cancel", attendance, endpoint.Act(event, s.CancelAttendance)),

		route("GET", "/societies/{societyId}/leave-types", manage, atPlace(society, s.LeaveTypes)),
		route("POST", "/societies/{societyId}/leave-types", manage, endpoint.Create(society, s.AddLeaveType)),
		route("PATCH", "/leave-types/{leaveTypeId}", manage, endpoint.Act(kind, s.UpdateLeaveType)),
		route("GET", "/societies/{societyId}/leave-requests", decide, s.getLeaveRequests(society)),
		route("GET", "/employees/{employeeId}/leave", view, endpoint.Get(person, s.Leave)),
		route("POST", "/employees/{employeeId}/leave-requests", decide, endpoint.CreateOnce(person, s.EnterLeave)),
		route("POST", "/leave-requests/{leaveRequestId}/approve", decide, endpoint.Do(leave, s.ApproveLeave)),
		route("POST", "/leave-requests/{leaveRequestId}/decline", decide, endpoint.Act(leave, s.DeclineLeave)),
		route("POST", "/leave-requests/{leaveRequestId}/cancel", decide, endpoint.Act(leave, s.CancelLeave)),
		route("POST", "/leave-requests/{leaveRequestId}/withdraw", authorization.WorkUse, endpoint.Do(leave, s.WithdrawLeave)),

		either("GET", "/societies/{societyId}/payroll-runs", atPlace(society, s.PayrollRuns)),
		route("POST", "/societies/{societyId}/payroll-runs", pay, endpoint.CreateOnce(society, s.AddPayrollRun)),
		either("GET", "/payroll-runs/{payrollRunId}", endpoint.Get(run, s.PayrollRun)),
		route("POST", "/payroll-runs/{payrollRunId}/submit", pay, endpoint.Do(run, s.SubmitPayroll)),
		route("POST", "/payroll-runs/{payrollRunId}/withdraw", pay, endpoint.Do(run, s.WithdrawPayroll)),
		route("POST", "/payroll-runs/{payrollRunId}/discard", pay, endpoint.Do(run, s.DiscardPayroll)),
		route("POST", "/payroll-runs/{payrollRunId}/approve", approvePay, endpoint.Do(run, s.ApprovePayroll)),
		route("POST", "/payroll-runs/{payrollRunId}/decline", approvePay, endpoint.Act(run, s.DeclinePayroll)),
		either("POST", "/payroll-runs/{payrollRunId}/entry", endpoint.Do(run, s.EnterPayroll)),
		either("POST", "/payroll-runs/{payrollRunId}/pay-out", endpoint.Act(run, s.PayOutPayroll)),
		route("GET", "/payroll-runs/{payrollRunId}/export", authorization.PayrollView, s.exportPayroll(run)),
		route("PUT", "/payroll-records/{payrollRecordId}", pay, endpoint.Act(record, s.SetPay)),

		// What people see and do for themselves.
		route("GET", "/my-work", authorization.WorkView, endpoint.Mine(s.MyWork)),
		route("POST", "/my-work/{employeeId}/attendance-events", authorization.WorkUse, endpoint.Create(person, s.CheckInOrOut)),
		route("POST", "/my-work/{employeeId}/leave-requests", authorization.WorkUse, endpoint.CreateOnce(person, s.AskForLeave)),
	}
}

// Place is the society itself or one of its clubs. Each has its own staff.
type Place struct {
	SocietyID uuid.UUID
	ClubID    *uuid.UUID
}

func (at Place) resource(p *authorization.Principal) authorization.Resource {
	return authorization.Resource{TenantID: p.TenantID, SocietyID: at.SocietyID, ClubID: deref(at.ClubID)}
}

// atPlace reads the club from the address and sends the rest of the query along.
func atPlace[T any](rec endpoint.Record, fn func(context.Context, *authorization.Principal, Place, url.Values) (T, error)) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		at, err := placeOf(r, rec)
		if err != nil {
			return err
		}
		out, err := fn(r.Context(), authorization.FromContext(r.Context()), at, r.URL.Query())
		if err != nil {
			return err
		}
		return httpx.OK(w, r, http.StatusOK, out)
	}
}

func placeOf(r *http.Request, rec endpoint.Record) (at Place, err error) {
	if at.SocietyID, err = httpx.PathID(r, rec.Param, rec.What); err != nil {
		return at, err
	}
	if text := r.URL.Query().Get("club_id"); text != "" {
		id, err := uuid.Parse(text)
		if err != nil {
			return at, apperr.NotFound("club")
		}
		at.ClubID = &id
	}
	return at, nil
}

// inPlace checks a permission in a place. Someone who holds it only for the people they lead gets their own
// login back, to look for those.
func inPlace(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, at Place, permission string) (leader *uuid.UUID, err error) {
	if at.SocietyID != p.SocietyID {
		return nil, apperr.NotFound("society")
	}
	if at.ClubID != nil {
		c, err := q.GetClub(ctx, *at.ClubID)
		if database.IsNoRows(err) || err == nil && c.SocietyID != at.SocietyID {
			return nil, apperr.NotFound("club")
		}
		if err != nil {
			return nil, err
		}
	}
	here := at.resource(p)
	if err = p.Require(permission, here); err == nil {
		return nil, nil //nolint:nilnil // Everyone there.
	}
	here.Assignees = []uuid.UUID{p.UserID}
	if p.Holds(permission, here) {
		return &p.UserID, nil
	}
	if at.ClubID != nil && errors.Is(err, apperr.Forbidden("")) {
		err = apperr.NotFound("club")
	}
	return nil, err
}

// all is inPlace for what somebody who only leads a few people may not do.
func all(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, at Place, permission string) error {
	leader, err := inPlace(ctx, q, p, at, permission)
	if err == nil && leader != nil {
		err = apperr.Forbidden(permission)
	}
	return err
}

// resource places an employee: their record is their own, and that of whoever leads them.
func resource(r dbgen.GetEmployeeRow) authorization.Resource {
	e := r.HrEmployee
	out := authorization.Resource{ID: e.ID, TenantID: e.TenantID, SocietyID: e.SocietyID, ClubID: deref(e.ClubID)}
	if e.UserID != nil {
		out.Owners = []uuid.UUID{*e.UserID}
	}
	if r.SupervisorLogin != nil {
		out.Assignees = []uuid.UUID{*r.SupervisorLogin}
	}
	return out
}

// load finds an employee and checks the permission. With lock, their changes happen one after another.
func load(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string, lock bool) (r dbgen.GetEmployeeRow, err error) {
	if lock {
		if _, err := q.LockEmployee(ctx, id); err != nil {
			return r, accounting.Found(err, "employee")
		}
	}
	if r, err = q.GetEmployee(ctx, id); err != nil {
		return r, accounting.Found(err, "employee")
	}
	return r, allow(p, r, permission, "employee")
}

// allow checks a permission on the record of an employee, or on something that belongs to it.
func allow(p *authorization.Principal, r dbgen.GetEmployeeRow, permission, what string) error {
	at := resource(r)
	err := p.Require(permission, at)
	if err != nil && errors.Is(err, apperr.Forbidden("")) && !p.Holds(authorization.EmployeeView, at) && !p.Holds(authorization.WorkView, at) {
		return apperr.NotFound(what)
	}
	return err
}

// notOwn keeps people from deciding about themselves.
func notOwn(p *authorization.Principal, e dbgen.HrEmployee) error {
	if e.UserID != nil && *e.UserID == p.UserID {
		return apperr.New(http.StatusForbidden, "OWN_RECORD", "Someone else has to do this, because it is about you.")
	}
	return nil
}

// record writes the audit event of a change. Nobody is named in the trail: a number stands for the person.
func recordEvent(ctx context.Context, q *dbgen.Queries, tenantID, societyID uuid.UUID, by *uuid.UUID, action, kind string, id uuid.UUID, meta map[string]any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: &tenantID, SocietyID: &societyID, ActorID: by, Action: action, ResourceType: kind, ResourceID: &id, Outcome: audit.Success, Metadata: meta,
	})
}

func record(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, e dbgen.HrEmployee, action string, meta map[string]any) error {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["employee_number"] = e.Number
	return recordEvent(ctx, q, e.TenantID, e.SocietyID, &p.UserID, action, "employee", e.ID, meta)
}

// tellEmployee addresses a person about their work, if they have a login and did not do it themselves.
func tellEmployee(ctx context.Context, q *dbgen.Queries, e dbgen.HrEmployee, except uuid.UUID, title string) error {
	if e.UserID == nil || *e.UserID == except {
		return nil
	}
	return notification.Announce(ctx, q, e.TenantID, notification.Announcement{
		SocietyID: e.SocietyID, Topic: notification.Staff, UserID: e.UserID, Title: title, Path: "/my-work", SubjectType: "employee", SubjectID: e.ID,
	})
}

// tellOffice addresses those who hold a permission for all staff of the place.
func tellOffice(ctx context.Context, q *dbgen.Queries, e dbgen.HrEmployee, permission string, except uuid.UUID, title, path string) error {
	return notification.Announce(ctx, q, e.TenantID, notification.Announcement{
		SocietyID: e.SocietyID, Topic: notification.Staff, Permission: permission, ClubID: e.ClubID, AccountWide: e.ClubID == nil, Except: except,
		Title: title, Path: path, SubjectType: "employee", SubjectID: e.ID,
	})
}

func staffPath(id uuid.UUID) string { return "/staff/people/" + id.String() }

func zone(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID) (*time.Location, error) {
	society, err := q.GetSociety(ctx, societyID)
	if err != nil {
		return nil, err
	}
	return time.LoadLocation(society.Timezone)
}

func dayOf(text string) (d pgtype.Date, err error) {
	if err := d.Scan(text); err != nil || !d.Valid {
		return d, apperr.BadRequest("This is not a day: use a date such as 2026-04-30.")
	}
	return d, nil
}

func dayName(d pgtype.Date) string { return d.Time.Format("2 January 2006") }

func deref[T any](v *T) (out T) {
	if v != nil {
		out = *v
	}
	return out
}

// Workplace is a place whose staff the reader has something to do with.
type Workplace struct {
	// ClubID is null for the society itself.
	ClubID   *uuid.UUID `json:"club_id"`
	Name     string     `json:"name"`
	Currency string     `json:"currency"`
	// Leads is true when the reader is the supervisor of somebody there.
	Leads bool `json:"leads"`
	// Can lists what the reader may do for all staff there.
	Can []string `json:"can"`
}

var forAll = []string{
	authorization.EmployeeView, authorization.EmployeeManage, authorization.RosterManage, authorization.AttendanceRecord, authorization.LeaveApprove,
	authorization.PayrollView, authorization.PayrollManage, authorization.PayrollApprove, authorization.StaffSummaryView,
}

func (s *Service) Workplaces(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []Workplace, err error) {
	if societyID != p.SocietyID || p.SocietyID == uuid.Nil {
		return nil, apperr.NotFound("society")
	}
	out = []Workplace{}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := q.GetSociety(ctx, societyID)
		if err != nil {
			return err
		}
		clubs, err := q.ListClubs(ctx, societyID)
		if err != nil {
			return err
		}
		led, err := q.ListSupervisedPlaces(ctx, dbgen.ListSupervisedPlacesParams{UserID: &p.UserID, SocietyID: societyID})
		if err != nil {
			return err
		}
		add := func(clubID *uuid.UUID, name string) {
			w := Workplace{ClubID: clubID, Name: name, Currency: society.Currency, Can: []string{}}
			for _, permission := range forAll {
				if p.Holds(permission, Place{societyID, clubID}.resource(p)) {
					w.Can = append(w.Can, permission)
				}
			}
			for _, place := range led {
				w.Leads = w.Leads || deref(place) == deref(clubID)
			}
			if w.Leads || len(w.Can) > 0 {
				out = append(out, w)
			}
		}
		add(nil, society.Name)
		for _, c := range clubs {
			if c.Status == active {
				add(&c.ID, c.Name)
			}
		}
		return nil
	})
	return out, err
}

const (
	active    = "active"
	draft     = "draft"
	waiting   = "waiting"
	approved  = "approved"
	declined  = "declined"
	withdrawn = "withdrawn"
	cancelled = "cancelled"
	discarded = "discarded"
)

// Summary counts the staff without naming anybody.
type Summary struct {
	People       int64 `json:"people"`
	Present      int64 `json:"present"`
	OnLeave      int64 `json:"on_leave"`
	LeaveWaiting int64 `json:"leave_waiting"`
}

func (s *Service) Summary(ctx context.Context, p *authorization.Principal, at Place, _ url.Values) (out Summary, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if err := all(ctx, q, p, at, authorization.StaffSummaryView); err != nil {
			return err
		}
		today, err := accounting.Today(ctx, q, at.SocietyID)
		if err != nil {
			return err
		}
		r, err := q.CountStaff(ctx, dbgen.CountStaffParams{Day: today, SocietyID: at.SocietyID, ClubID: at.ClubID})
		out = Summary{r.People, r.Present, r.OnLeave, r.LeaveWaiting}
		return err
	})
	return out, err
}

// tellPersonAt addresses one login about an employee whom they lead.
func tellPersonAt(ctx context.Context, q *dbgen.Queries, e dbgen.HrEmployee, person uuid.UUID, title, path string) error {
	return notification.Announce(ctx, q, e.TenantID, notification.Announcement{
		SocietyID: e.SocietyID, Topic: notification.Staff, UserID: &person, Title: title, Path: path, SubjectType: "employee", SubjectID: e.ID,
	})
}
