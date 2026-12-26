package hr

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

type Shift struct {
	ID           uuid.UUID `json:"id"`
	EmployeeID   uuid.UUID `json:"employee_id"`
	StartsAt     time.Time `json:"starts_at"`
	EndsAt       time.Time `json:"ends_at"`
	Place        *string   `json:"place"`
	EmployeeName string    `json:"employee_name"`
	JobTitle     string    `json:"job_title"`
}

const maxDays = 62

// period reads the days from the address, which default to a week from today.
func period(query url.Values, loc *time.Location, from, until pgtype.Date) (pgtype.Date, pgtype.Date, time.Time, time.Time, error) {
	var err error
	if text := query.Get("from"); text != "" {
		if from, err = dayOf(text); err != nil {
			return from, until, time.Time{}, time.Time{}, err
		}
	}
	if text := query.Get("until"); text != "" {
		if until, err = dayOf(text); err != nil {
			return from, until, time.Time{}, time.Time{}, err
		}
	}
	if until.Time.Before(from.Time) || until.Time.After(from.Time.AddDate(0, 0, maxDays)) {
		return from, until, time.Time{}, time.Time{}, apperr.BadRequest("Choose at most 62 days, the first one first.")
	}
	return from, until, startOf(from, loc), startOf(accounting.Day(until.Time.AddDate(0, 0, 1)), loc), nil
}

func startOf(day pgtype.Date, loc *time.Location) time.Time {
	y, m, d := day.Time.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, loc)
}

func (s *Service) Shifts(ctx context.Context, p *authorization.Principal, at Place, query url.Values) (out []Shift, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		leader, err := inPlace(ctx, q, p, at, authorization.EmployeeView)
		if err != nil {
			return err
		}
		loc, err := zone(ctx, q, at.SocietyID)
		if err != nil {
			return err
		}
		today := accounting.Day(time.Now().In(loc))
		_, _, from, until, err := period(query, loc, today, accounting.Day(today.Time.AddDate(0, 0, 6)))
		if err != nil {
			return err
		}
		out, err = shifts(ctx, q, dbgen.ListShiftsBetweenParams{SocietyID: at.SocietyID, ClubID: at.ClubID, Supervisor: leader, FromTime: from, UntilTime: until})
		return err
	})
	return out, err
}

func shifts(ctx context.Context, q *dbgen.Queries, in dbgen.ListShiftsBetweenParams) ([]Shift, error) {
	rows, err := q.ListShiftsBetween(ctx, in)
	return httpx.Convert(rows, func(r dbgen.ListShiftsBetweenRow) Shift { return Shift(r) }), err
}

type NewShifts struct {
	ClubID      *uuid.UUID    `json:"club_id"`
	EmployeeIDs []uuid.UUID   `json:"employee_ids"`
	Days        []pgtype.Date `json:"days"`
	// Starts and Ends are times such as 22:00. A shift that ends before it starts goes into the next day.
	Starts string  `json:"starts"`
	Ends   string  `json:"ends"`
	Place  *string `json:"place"`
}

type Planned struct {
	Shifts int `json:"shifts"`
}

const maxShifts = 300

func clock(v *validate.Validator, field, text string) time.Duration {
	t, err := time.Parse("15:04", text)
	v.Check(err == nil, field, "Enter a time such as 08:30.")
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute
}

// AddShifts plans the same hours for several people on several days. Either all are planned or none.
func (s *Service) AddShifts(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewShifts) (out Planned, err error) {
	at := Place{societyID, in.ClubID}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if err := all(ctx, q, p, at, authorization.RosterManage); err != nil {
			return err
		}
		loc, err := zone(ctx, q, societyID)
		if err != nil {
			return err
		}
		today := accounting.Day(time.Now().In(loc))
		in.Place = validate.Clean(in.Place)
		var v validate.Validator
		v.Check(len(in.EmployeeIDs) > 0, "employee_ids", "Choose who works.")
		v.Check(len(in.Days) > 0, "days", "Choose at least one day.")
		v.Check(len(in.Days)*len(in.EmployeeIDs) <= maxShifts, "days", "Plan at most 300 shifts at once.")
		starts, ends := clock(&v, "starts", in.Starts), clock(&v, "ends", in.Ends)
		v.Optional("place", in.Place, 80)
		for _, day := range in.Days {
			v.Date("days", day)
			v.Check(!day.Valid || !day.Time.Before(today.Time) && day.Time.Before(today.Time.AddDate(1, 0, 0)), "days", "Choose days from today to a year from now.")
		}
		if err := v.Err(); err != nil {
			return err
		}
		if ends <= starts {
			ends += 24 * time.Hour
		}
		for _, id := range in.EmployeeIDs {
			r, err := q.GetEmployee(ctx, id)
			e := r.HrEmployee
			if database.IsNoRows(err) || err == nil && (e.SocietyID != societyID || deref(e.ClubID) != deref(in.ClubID)) {
				return accounting.Field("employee_ids", "Choose people from the list.")
			}
			if err != nil {
				return err
			}
			for _, day := range in.Days {
				if day.Time.Before(e.JoinedOn.Time) || e.LeftOn.Valid && day.Time.After(e.LeftOn.Time) {
					return accounting.Field("days", fmt.Sprintf("%s does not work here on %s.", e.Name, dayName(day)))
				}
				if away, err := q.IsOnLeave(ctx, dbgen.IsOnLeaveParams{EmployeeID: id, Day: day}); err != nil {
					return err
				} else if away {
					return accounting.Field("days", fmt.Sprintf("%s is on leave on %s.", e.Name, dayName(day)))
				}
				y, m, d := day.Time.Date()
				hour := func(t time.Duration) time.Time {
					return time.Date(y, m, d, int(t.Hours()), int(t.Minutes())%60, 0, 0, loc) // Not by adding, because of summer time.
				}
				if _, err := q.AddStaffShift(ctx, dbgen.AddStaffShiftParams{
					TenantID: p.TenantID, SocietyID: societyID, EmployeeID: id, StartsAt: hour(starts), EndsAt: hour(ends), Place: in.Place, CreatedBy: p.UserID,
				}); database.Violated(err) == "shifts_do_not_overlap" {
					return accounting.Field("days", fmt.Sprintf("%s already has a shift at that time on %s.", e.Name, dayName(day)))
				} else if err != nil {
					return err
				}
				out.Shifts++
			}
			if err := tellEmployee(ctx, q, e, p.UserID, "New shifts were planned for you"); err != nil {
				return err
			}
			if err := record(ctx, q, p, e, "hr.shift.create", map[string]any{"shifts": len(in.Days), "from": in.Days[0]}); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

func (s *Service) CancelShift(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		h, err := q.GetStaffShift(ctx, id)
		if err != nil {
			return accounting.Found(err, "shift")
		}
		r, err := q.GetEmployee(ctx, h.EmployeeID)
		if err != nil {
			return err
		}
		if err := allow(p, r, authorization.RosterManage, "shift"); err != nil {
			return err
		}
		if h.EndsAt.Before(time.Now()) {
			return apperr.Conflict("NOT_POSSIBLE", "This shift is over.")
		}
		loc, err := zone(ctx, q, h.SocietyID)
		if err != nil {
			return err
		}
		n, err := q.CancelStaffShift(ctx, id)
		if err != nil || n == 0 {
			return err // Cancelled already.
		}
		if err := tellEmployee(ctx, q, r.HrEmployee, p.UserID, "Your shift on "+h.StartsAt.In(loc).Format("2 January, 15:04")+" was cancelled"); err != nil {
			return err
		}
		return record(ctx, q, p, r.HrEmployee, "hr.shift.cancel", map[string]any{"shift_id": id, "starts_at": h.StartsAt})
	})
}

// DayEntry is how a day goes for one person.
type DayEntry struct {
	EmployeeID uuid.UUID  `json:"employee_id"`
	Name       string     `json:"name"`
	JobTitle   string     `json:"job_title"`
	FirstIn    *time.Time `json:"first_in"`
	LastOut    *time.Time `json:"last_out"`
	Minutes    int32      `json:"minutes"`
	// Unfinished means that they are still here, or forgot to check out.
	Unfinished bool    `json:"unfinished"`
	OnLeave    bool    `json:"on_leave"`
	DayOff     bool    `json:"day_off"`
	Shifts     []Shift `json:"shifts"`
}

func (s *Service) Day(ctx context.Context, p *authorization.Principal, at Place, query url.Values) (out []DayEntry, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		leader, err := inPlace(ctx, q, p, at, authorization.AttendanceRecord)
		if err != nil {
			return err
		}
		loc, err := zone(ctx, q, at.SocietyID)
		if err != nil {
			return err
		}
		day := accounting.Day(time.Now().In(loc))
		if text := query.Get("day"); text != "" {
			if day, err = dayOf(text); err != nil {
				return err
			}
		}
		rows, err := q.ListAttendanceOn(ctx, dbgen.ListAttendanceOnParams{Day: day, SocietyID: at.SocietyID, ClubID: at.ClubID, Supervisor: leader})
		if err != nil {
			return err
		}
		from, until := startOf(day, loc), startOf(accounting.Day(day.Time.AddDate(0, 0, 1)), loc)
		planned, err := shifts(ctx, q, dbgen.ListShiftsBetweenParams{SocietyID: at.SocietyID, ClubID: at.ClubID, Supervisor: leader, FromTime: from, UntilTime: until})
		if err != nil {
			return err
		}
		of := map[uuid.UUID][]Shift{}
		for _, h := range planned {
			if !h.StartsAt.Before(from) { // A night belongs to the day on which it begins.
				of[h.EmployeeID] = append(of[h.EmployeeID], h)
			}
		}
		out = httpx.Convert(rows, func(r dbgen.ListAttendanceOnRow) DayEntry {
			return DayEntry{r.EmployeeID, r.Name, r.JobTitle, r.FirstIn, r.LastOut, r.Minutes, r.Unfinished, r.OnLeave, r.DayOff, append([]Shift{}, of[r.EmployeeID]...)}
		})
		return nil
	})
	return out, err
}
