package hr

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

const (
	eventLeft     = "hr.left"
	eventDocument = "hr.document_expires"
	eventLeave    = "hr.leave_waits"

	remindHour   = 9
	documentDays = 30
	// leaveDays is how long a leave request may wait before the office hears of it.
	leaveDays = 2
)

// Handlers returns the background jobs of this package.
func Handlers() map[string]outbox.Handler {
	return map[string]outbox.Handler{
		// Sessions belong to a person and not to a tenant.
		eventLeft: {System: true, Run: afterLeaving}, eventDocument: {Part: "staff", Run: remindDocument}, eventLeave: {Part: "staff", Run: remindLeave},
	}
}

type left struct {
	LastDay pgtype.Date `json:"last_day"`
	By      uuid.UUID   `json:"by"`
	// Everything also ends offices such as treasurer. Only someone who manages roles can order that.
	Everything bool `json:"everything"`
}

type Leaving struct {
	// LeftOn is the last day. Null takes back a leaving that has not come yet.
	LeftOn pgtype.Date `json:"left_on"`
	Reason *string     `json:"reason"`
}

// EndEmployment sets the last day of an employee. The day after it their access ends.
func (s *Service) EndEmployment(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Leaving) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := load(ctx, q, p, id, authorization.EmployeeManage, true)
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
		today := accounting.Day(time.Now().In(loc))
		if e.LeftOn.Valid && e.LeftOn.Time.Before(today.Time) {
			return apperr.Conflict("ALREADY_LEFT", "This person has left. If they come back, add them again.")
		}
		in.Reason = validate.Clean(in.Reason)
		if !in.LeftOn.Valid {
			if !e.LeftOn.Valid {
				return accounting.Field("left_on", "Choose the last day.")
			}
			if err := q.SetEmploymentEnd(ctx, dbgen.SetEmploymentEndParams{ID: id}); err != nil {
				return err
			}
			return record(ctx, q, p, e, "hr.employee.stay", nil)
		}
		var v validate.Validator
		v.Date("left_on", in.LeftOn)
		v.Check(!in.LeftOn.Time.Before(e.JoinedOn.Time), "left_on", "This is before their first day.")
		v.Check(!in.LeftOn.Time.After(today.Time.AddDate(1, 0, 0)), "left_on", "Choose a day within a year.")
		v.Text("reason", deref(in.Reason), 500)
		if err := v.Err(); err != nil {
			return err
		}
		if err := q.SetEmploymentEnd(ctx, dbgen.SetEmploymentEndParams{LeftOn: in.LeftOn, LeftReason: in.Reason, ID: id}); err != nil {
			return err
		}
		y, m, d := in.LeftOn.Time.Date()
		if err := outbox.Add(ctx, q, outbox.Event{
			TenantID: &e.TenantID, Type: eventLeft, AggregateType: "employee", AggregateID: id, NotBefore: time.Date(y, m, d+1, 0, 0, 0, 0, loc),
			Payload: left{in.LeftOn, p.UserID, p.Holds(authorization.MembershipManage, p.Here())},
		}); err != nil {
			return err
		}
		return record(ctx, q, p, e, "hr.employee.end", map[string]any{"last_day": in.LeftOn})
	})
}

// offices are roles that people are elected or appointed to. They do not follow from working here, so they stay
// until an administrator ends them.
var offices = []string{"society_admin", "president", "secretary", "treasurer", "committee_member", "internal_auditor"}

// afterLeaving takes away what came with the work: roles, sessions, shifts and leave.
func afterLeaving(ctx context.Context, q *dbgen.Queries, event dbgen.IntegrationsOutboxEvent) error {
	var in left
	if err := json.Unmarshal(event.Payload, &in); err != nil {
		return err
	}
	e, err := q.LockEmployee(ctx, event.AggregateID)
	if err != nil {
		return err
	}
	if !e.LeftOn.Valid || !e.LeftOn.Time.Equal(in.LastDay.Time) {
		return nil // They stay, or another day was set.
	}
	loc, err := zone(ctx, q, e.SocietyID)
	if err != nil {
		return err
	}
	y, m, d := e.LeftOn.Time.Date()
	if _, err := q.CancelStaffShiftsFrom(ctx, dbgen.CancelStaffShiftsFromParams{EmployeeID: e.ID, FromTime: time.Date(y, m, d+1, 0, 0, 0, 0, loc)}); err != nil {
		return err
	}
	if _, err := q.CancelLeaveOnLeaving(ctx, dbgen.CancelLeaveOnLeavingParams{EmployeeID: e.ID, LastDay: e.LeftOn}); err != nil {
		return err
	}
	if e.UserID == nil {
		return nil
	}
	roles, err := q.RevokeStaffAssignments(ctx, dbgen.RevokeStaffAssignmentsParams{
		RevokedBy: &in.By, UserID: *e.UserID, SocietyID: &e.SocietyID, ClubID: e.ClubID, Everything: in.Everything, Kept: offices,
	})
	if err != nil {
		return err
	}
	if _, err := q.EndStaffMembership(ctx, dbgen.EndStaffMembershipParams{UserID: *e.UserID, SocietyID: &e.SocietyID}); err != nil {
		return err
	}
	if err := q.RevokeOtherSessions(ctx, dbgen.RevokeOtherSessionsParams{Reason: "employment_ended", UserID: *e.UserID}); err != nil {
		return err
	}
	kept, err := q.CountStaffAssignments(ctx, dbgen.CountStaffAssignmentsParams{UserID: *e.UserID, SocietyID: &e.SocietyID})
	if err != nil {
		return err
	}
	if kept > 0 {
		if err := notification.Announce(ctx, q, e.TenantID, notification.Announcement{
			SocietyID: e.SocietyID, Topic: notification.Staff, Permission: authorization.RoleAssign, AccountWide: true, Except: in.By,
			Title: e.Name + " has left, but still has other roles. Check whether they should keep them.", Path: "/people", SubjectType: "employee", SubjectID: e.ID,
		}); err != nil {
			return err
		}
	}
	work, err := q.CountWorkOf(ctx, dbgen.CountWorkOfParams{SocietyID: e.SocietyID, UserID: e.UserID})
	if err != nil {
		return err
	}
	if work > 0 && e.ClubID == nil {
		if err := notification.Announce(ctx, q, e.TenantID, notification.Announcement{
			SocietyID: e.SocietyID, Topic: notification.Maintenance, Permission: authorization.TicketAssign, AccountWide: true,
			Title: fmt.Sprintf("%s has left. Give their %d open maintenance requests to someone else.", e.Name, work), Path: "/maintenance", SubjectType: "employee", SubjectID: e.ID,
		}); err != nil {
			return err
		}
	}
	return recordEvent(ctx, q, e.TenantID, e.SocietyID, &in.By, "hr.employee.access_ended", "employee", e.ID, map[string]any{
		"employee_number": e.Number, "user_id": *e.UserID, "roles_revoked": strings.Join(roles, ", "), "roles_kept": kept,
	})
}

func watchDocument(ctx context.Context, q *dbgen.Queries, e dbgen.HrEmployee, id uuid.UUID, expires pgtype.Date) error {
	if !expires.Valid {
		return nil
	}
	loc, err := zone(ctx, q, e.SocietyID)
	if err != nil {
		return err
	}
	y, m, d := expires.Time.Date()
	return outbox.Add(ctx, q, outbox.Event{
		TenantID: &e.TenantID, Type: eventDocument, AggregateType: "employee_document", AggregateID: id, NotBefore: time.Date(y, m, d-documentDays, remindHour, 0, 0, 0, loc),
	})
}

func remindDocument(ctx context.Context, q *dbgen.Queries, event dbgen.IntegrationsOutboxEvent) error {
	d, err := q.GetEmployeeDocument(ctx, event.AggregateID)
	if err != nil || d.RemovedAt != nil {
		return err
	}
	r, err := q.GetEmployee(ctx, d.EmployeeID)
	if err != nil || r.HrEmployee.LeftOn.Valid {
		return err
	}
	e := r.HrEmployee
	return tellOffice(ctx, q, e, authorization.EmployeeManage, uuid.Nil, fmt.Sprintf("%s: %s is valid until %s", e.Name, d.Title, dayName(d.ExpiresOn)), staffPath(e.ID))
}
