package hr

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
)

type Payslip struct {
	Month pgtype.Date `json:"month"`
	Pay
}

// Employment is all that people see of their own work in one place.
type Employment struct {
	EmployeeID uuid.UUID `json:"employee_id"`
	// ClubName is null for work at the society itself.
	ClubName       *string     `json:"club_name"`
	Currency       string      `json:"currency"`
	JobTitle       string      `json:"job_title"`
	SupervisorName *string     `json:"supervisor_name"`
	JoinedOn       pgtype.Date `json:"joined_on"`
	LeftOn         pgtype.Date `json:"left_on"`
	DaysOff        []int16     `json:"days_off"`
	// HereSince is null for somebody who is not checked in.
	HereSince *time.Time `json:"here_since"`
	Shifts    []Shift    `json:"shifts"`
	Days      []WorkDay  `json:"days"`
	Leave     Leave      `json:"leave"`
	Payslips  []Payslip  `json:"payslips"`
}

func (s *Service) MyWork(ctx context.Context, p *authorization.Principal) (all []Employment, err error) {
	all = []Employment{}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		rows, err := q.ListEmploymentsOf(ctx, dbgen.ListEmploymentsOfParams{UserID: &p.UserID, SocietyID: p.SocietyID})
		if err != nil {
			return err
		}
		for _, row := range rows {
			one, err := employment(ctx, q, p, row)
			if err != nil {
				return err
			}
			all = append(all, one)
		}
		return nil
	})
	return all, err
}

func employment(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, row dbgen.ListEmploymentsOfRow) (out Employment, err error) {
	e := row.HrEmployee
	r, err := load(ctx, q, p, e.ID, authorization.WorkView, false)
	if err != nil {
		return out, err
	}
	out = Employment{
		EmployeeID: e.ID, ClubName: row.ClubName, Currency: row.Currency, JobTitle: e.JobTitle, SupervisorName: r.SupervisorName,
		JoinedOn: e.JoinedOn, LeftOn: e.LeftOn, DaysOff: e.DaysOff,
	}
	if out.HereSince, err = here(ctx, q, e.ID); err != nil {
		return out, err
	}
	now := time.Now()
	if out.Shifts, err = shifts(ctx, q, dbgen.ListShiftsBetweenParams{
		SocietyID: e.SocietyID, ClubID: e.ClubID, EmployeeID: &e.ID, FromTime: now, UntilTime: now.AddDate(0, 0, 28),
	}); err != nil {
		return out, err
	}
	today, err := accounting.Today(ctx, q, e.SocietyID)
	if err != nil {
		return out, err
	}
	if out.Days, err = workDays(ctx, q, e.ID, accounting.Day(today.Time.AddDate(0, 0, -30)), today); err != nil {
		return out, err
	}
	if out.Leave, err = leaveFor(ctx, q, p, e); err != nil {
		return out, err
	}
	paid, err := q.ListPayslips(ctx, e.ID)
	out.Payslips = httpx.Convert(paid, func(r dbgen.ListPayslipsRow) Payslip { return Payslip{r.Month, payOf(r.HrPayrollRecord)} })
	return out, err
}
