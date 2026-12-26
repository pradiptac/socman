package hr

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/database"
)

// Machine is an attendance machine at a door. It recognises people itself, by whatever it uses for that, and
// tells us no more than a staff number and a time.
type Machine struct{ ID, TenantID, SocietyID uuid.UUID }

// again is how soon a second entry of the same person counts as the same one.
const again = 2 * time.Minute

// Clocked is what came of an entry of a machine. Reason is empty when it was recorded.
type Clocked struct {
	EmployeeID *uuid.UUID
	Reason     string
}

// ClockIn records when somebody came or went. Many machines do not know which of the two it was: then it is the
// opposite of the last time. Kind is "in", "out" or empty.
func ClockIn(ctx context.Context, q *dbgen.Queries, m Machine, number int32, kind string, at time.Time) (Clocked, error) {
	e, err := q.FindEmployeeByNumber(ctx, dbgen.FindEmployeeByNumberParams{SocietyID: m.SocietyID, Number: number})
	if database.IsNoRows(err) {
		return Clocked{Reason: "unknown"}, nil
	}
	if err != nil {
		return Clocked{}, err
	}
	result := func(reason string) (Clocked, error) { return Clocked{&e.ID, reason}, nil }
	loc, err := zone(ctx, q, e.SocietyID)
	if err != nil {
		return Clocked{}, err
	}
	at = at.Truncate(time.Second)
	day := accounting.Day(at.In(loc))
	switch {
	case time.Since(at) > lateEntry*24*time.Hour:
		return result("too_old")
	// A night shift may end on the day after the last one.
	case day.Time.Before(e.JoinedOn.Time) || e.LeftOn.Valid && day.Time.After(e.LeftOn.Time.AddDate(0, 0, 1)):
		return result("not_working")
	}
	last, err := q.LastAttendance(ctx, dbgen.LastAttendanceParams{EmployeeID: e.ID, Until: at})
	known := err == nil
	if err != nil && !database.IsNoRows(err) {
		return Clocked{}, err
	}
	if known && at.Sub(last.HappenedAt) < again && (kind == "" || kind == last.Kind) {
		return result("twice")
	}
	if kind == "" {
		kind = in
		if known && last.Kind == in && at.Sub(last.HappenedAt) <= longestShift {
			kind = out
		}
	}
	id, err := q.AddAttendance(ctx, dbgen.AddAttendanceParams{
		TenantID: e.TenantID, SocietyID: e.SocietyID, EmployeeID: e.ID, Kind: kind, HappenedAt: at, Source: fromMachine, DeviceID: &m.ID,
	})
	if err != nil {
		return Clocked{}, err
	}
	return Clocked{EmployeeID: &e.ID}, recordEvent(ctx, q, e.TenantID, e.SocietyID, nil, "hr.attendance.record", "employee", e.ID, map[string]any{
		"event_id": id, "kind": kind, "happened_at": at, "source": fromMachine, "device_id": m.ID, "employee_number": e.Number,
	})
}
