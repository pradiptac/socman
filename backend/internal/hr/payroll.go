package hr

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/approval"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/language"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

type PayrollListItem struct {
	ID         uuid.UUID   `json:"id"`
	Month      pgtype.Date `json:"month"`
	Status     string      `json:"status"`
	ApprovedAt *time.Time  `json:"approved_at"`
	People     int64       `json:"people"`
	TotalMinor int64       `json:"total_minor"`
}

// seesPay checks that somebody may read the monthly pay: what each person gets, or only the total that they
// approve.
func seesPay(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, at Place) (each bool, err error) {
	err = all(ctx, q, p, at, authorization.PayrollView)
	if err == nil {
		return true, nil
	}
	if all(ctx, q, p, at, authorization.PayrollApprove) == nil {
		return false, nil
	}
	return false, err
}

func (s *Service) PayrollRuns(ctx context.Context, p *authorization.Principal, at Place, _ url.Values) (out []PayrollListItem, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := seesPay(ctx, q, p, at); err != nil {
			return err
		}
		rows, err := q.ListPayrollRuns(ctx, dbgen.ListPayrollRunsParams{SocietyID: at.SocietyID, ClubID: at.ClubID})
		out = httpx.Convert(rows, func(r dbgen.ListPayrollRunsRow) PayrollListItem { return PayrollListItem(r) })
		return err
	})
	return out, err
}

type NewPayrollRun struct {
	ClubID *uuid.UUID `json:"club_id"`
	// Month is any day in it.
	Month pgtype.Date `json:"month"`
}

// AddPayrollRun writes a line for everyone who worked in a month, with what they earn and the facts about
// their days. What is added or taken off is up to people: no rule of law is applied.
func (s *Service) AddPayrollRun(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewPayrollRun, key string) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if err := all(ctx, q, p, Place{societyID, in.ClubID}, authorization.PayrollManage); err != nil {
			return err
		}
		id, err = accounting.Once(ctx, q, p, "hr.payroll.create", key, in, func() (id uuid.UUID, err error) {
			today, err := accounting.Today(ctx, q, societyID)
			if err != nil {
				return id, err
			}
			var v validate.Validator
			v.Date("month", in.Month)
			v.Check(!in.Month.Valid || in.Month.Time.Before(today.Time.AddDate(0, 0, 1)), "month", "Choose this month or an earlier one.")
			if err := v.Err(); err != nil {
				return id, err
			}
			in.Month = accounting.Day(in.Month.Time.AddDate(0, 0, 1-in.Month.Time.Day()))
			r, err := q.CreatePayrollRun(ctx, dbgen.CreatePayrollRunParams{TenantID: p.TenantID, SocietyID: societyID, ClubID: in.ClubID, Month: in.Month, CreatedBy: p.UserID})
			if database.IsUniqueViolation(err) {
				return id, accounting.Field("month", "There is already a payroll for this month.")
			}
			if err != nil {
				return id, err
			}
			people, err := q.FillPayrollRun(ctx, r.ID)
			if err != nil {
				return id, err
			}
			if people == 0 {
				return id, accounting.Field("month", "Nobody worked here in this month.")
			}
			return r.ID, recordRun(ctx, q, p, r, "create", map[string]any{"people": people})
		})
		return err
	})
	return id, err
}

func monthName(d pgtype.Date) string { return d.Time.Format("January 2006") }

func recordRun(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, r dbgen.HrPayrollRun, action string, meta map[string]any) error {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["target"] = "Payroll " + monthName(r.Month)
	return recordEvent(ctx, q, r.TenantID, r.SocietyID, &p.UserID, "hr.payroll."+action, "payroll_run", r.ID, meta)
}

type PayrollRecord struct {
	ID         uuid.UUID `json:"id"`
	EmployeeID uuid.UUID `json:"employee_id"`
	Number     int32     `json:"number"`
	Name       string    `json:"name"`
	Pay
}

// Pay is what a person gets for a month, and why.
type Pay struct {
	JobTitle      string  `json:"job_title"`
	DaysExpected  int16   `json:"days_expected"`
	DaysPresent   int16   `json:"days_present"`
	PaidLeave     float64 `json:"paid_leave"`
	UnpaidLeave   float64 `json:"unpaid_leave"`
	MonthlyMinor  int64   `json:"monthly_minor"`
	AddedMinor    int64   `json:"added_minor"`
	AddedNote     *string `json:"added_note"`
	DeductedMinor int64   `json:"deducted_minor"`
	DeductedNote  *string `json:"deducted_note"`
	PayMinor      int64   `json:"pay_minor"`
}

func payOf(r dbgen.HrPayrollRecord) Pay {
	return Pay{r.JobTitle, r.DaysExpected, r.DaysPresent, r.PaidLeave, r.UnpaidLeave, r.MonthlyMinor, r.AddedMinor, r.AddedNote, r.DeductedMinor, r.DeductedNote, r.PayMinor}
}

type PayrollRun struct {
	ID            uuid.UUID           `json:"id"`
	ClubID        *uuid.UUID          `json:"club_id"`
	ClubName      *string             `json:"club_name"`
	Currency      string              `json:"currency"`
	Month         pgtype.Date         `json:"month"`
	Status        string              `json:"status"`
	CreatedBy     *string             `json:"created_by"`
	ApprovedBy    *string             `json:"approved_by"`
	ApprovedAt    *time.Time          `json:"approved_at"`
	People        int64               `json:"people"`
	MonthlyMinor  int64               `json:"monthly_minor"`
	AddedMinor    int64               `json:"added_minor"`
	DeductedMinor int64               `json:"deducted_minor"`
	PayMinor      int64               `json:"pay_minor"`
	Records       []PayrollRecord     `json:"records"`
	Decisions     []approval.Decision `json:"decisions"`
	CanDecide     bool                `json:"can_decide"`
	// Can lists what the reader may do. Records is null for whoever only approves the total.
	Can     []string `json:"can"`
	InBooks InBooks  `json:"in_books"`
}

func (s *Service) PayrollRun(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out PayrollRun, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		row, err := q.GetPayrollRun(ctx, id)
		if err != nil {
			return accounting.Found(err, "payroll")
		}
		r := row.HrPayrollRun
		at := Place{r.SocietyID, r.ClubID}
		each, err := seesPay(ctx, q, p, at)
		if err != nil {
			return hide(err)
		}
		society, err := q.GetSociety(ctx, r.SocietyID)
		if err != nil {
			return err
		}
		t, err := q.PayrollTotals(ctx, id)
		if err != nil {
			return err
		}
		out = PayrollRun{
			ID: r.ID, ClubID: r.ClubID, ClubName: row.ClubName, Currency: society.Currency, Month: r.Month, Status: r.Status, CreatedBy: row.CreatedByName,
			ApprovedBy: row.ApprovedByName, ApprovedAt: r.ApprovedAt, People: t.People, MonthlyMinor: t.MonthlyMinor, AddedMinor: t.AddedMinor,
			DeductedMinor: t.DeductedMinor, PayMinor: t.PayMinor, Can: []string{},
		}
		for _, permission := range []string{authorization.PayrollView, authorization.PayrollManage, authorization.PayrollApprove} {
			if p.Holds(permission, at.resource(p)) {
				out.Can = append(out.Can, permission)
			}
		}
		if out.InBooks, err = inBooks(ctx, q, p, r, t.PayMinor); err != nil {
			return err
		}
		if out.Decisions, err = approval.History(ctx, q, p, approval.Payroll, id); err != nil {
			return err
		}
		if r.Status == waiting {
			a, err := approval.Current(ctx, q, approval.Payroll, id)
			if err != nil {
				return err
			}
			out.CanDecide = p.Holds(authorization.PayrollApprove, at.resource(p)) && approval.MayDecide(p, a.RequestedBy, a.SelfDecisionAllowed, a.Barred)
		}
		if !each {
			return nil
		}
		rows, err := q.ListPayrollRecords(ctx, id)
		out.Records = httpx.Convert(rows, func(r dbgen.ListPayrollRecordsRow) PayrollRecord {
			return PayrollRecord{r.HrPayrollRecord.ID, r.HrPayrollRecord.EmployeeID, r.Number, r.Name, payOf(r.HrPayrollRecord)}
		})
		return err
	})
	return out, err
}

// hide keeps people who may not see a payroll from learning that there is one.
func hide(err error) error {
	if apperr.Refused(err) && errors.Is(err, apperr.Forbidden("")) {
		return apperr.NotFound("payroll")
	}
	return err
}

// changeRun runs fn on a month that is locked.
func (s *Service) changeRun(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.HrPayrollRun) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := q.LockPayrollRun(ctx, id)
		if err != nil {
			return accounting.Found(err, "payroll")
		}
		at := Place{r.SocietyID, r.ClubID}
		if err := all(ctx, q, p, at, permission); err != nil {
			if _, sees := seesPay(ctx, q, p, at); sees != nil {
				err = hide(err)
			}
			return err
		}
		return fn(q, r)
	})
}

func subject(r dbgen.HrPayrollRun) approval.Subject {
	return approval.Subject{
		Kind: approval.Payroll, ID: r.ID, TenantID: r.TenantID, SocietyID: r.SocietyID, ClubID: r.ClubID, Summary: "Payroll for " + monthName(r.Month),
		Permission: authorization.PayrollApprove, Path: "/staff/payroll/" + r.ID.String(), Barred: []uuid.UUID{r.CreatedBy},
	}
}

func move(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, r dbgen.HrPayrollRun, action, status string, meta map[string]any, from ...string) error {
	in := dbgen.MovePayrollRunParams{Status: status, ID: r.ID, FromStatus: from[0]}
	if status == approved {
		in.ApprovedBy = &p.UserID
	}
	n, err := q.MovePayrollRun(ctx, in)
	if err != nil {
		return err
	}
	if n == 0 {
		return apperr.Conflict("INVALID_TRANSITION", "This payroll has changed. Load the page again.")
	}
	return recordRun(ctx, q, p, r, action, meta)
}

// SubmitPayroll closes the lines and asks somebody else to approve the total.
func (s *Service) SubmitPayroll(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeRun(ctx, p, id, authorization.PayrollManage, func(q *dbgen.Queries, r dbgen.HrPayrollRun) error {
		if err := move(ctx, q, p, r, "submit", waiting, nil, draft); err != nil {
			return err
		}
		return approval.Open(ctx, q, p, subject(r))
	})
}

func (s *Service) WithdrawPayroll(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeRun(ctx, p, id, authorization.PayrollManage, func(q *dbgen.Queries, r dbgen.HrPayrollRun) error {
		if _, err := approval.Close(ctx, q, p, subject(r), approval.Withdrawn, nil); err != nil {
			return err
		}
		return move(ctx, q, p, r, "withdraw", draft, nil, waiting)
	})
}

// DiscardPayroll gives up a draft, so that the month can be started again with the days as they are now.
func (s *Service) DiscardPayroll(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeRun(ctx, p, id, authorization.PayrollManage, func(q *dbgen.Queries, r dbgen.HrPayrollRun) error {
		return move(ctx, q, p, r, "discard", discarded, nil, draft)
	})
}

func (s *Service) ApprovePayroll(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeRun(ctx, p, id, authorization.PayrollApprove, func(q *dbgen.Queries, r dbgen.HrPayrollRun) error {
		if _, err := approval.Close(ctx, q, p, subject(r), approval.Approved, nil); err != nil {
			return err
		}
		t, err := q.PayrollTotals(ctx, id)
		if err != nil {
			return err
		}
		society, err := q.GetSociety(ctx, r.SocietyID)
		if err != nil {
			return err
		}
		if err := move(ctx, q, p, r, "approve", approved, map[string]any{"people": t.People, "pay_minor": t.PayMinor, "currency": society.Currency}, waiting); err != nil {
			return err
		}
		if err := afterApproval(ctx, q, r, t.PayMinor, p.UserID); err != nil {
			return err
		}
		rows, err := q.ListPayrollPeople(ctx, id)
		if err != nil {
			return err
		}
		for _, login := range rows {
			e := dbgen.HrEmployee{ID: r.ID, TenantID: r.TenantID, SocietyID: r.SocietyID}
			if err := tellPersonAt(ctx, q, e, login, "You can see your pay for "+monthName(r.Month), "/my-work"); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeclinePayroll sends the month back to whoever prepared it.
func (s *Service) DeclinePayroll(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.changeRun(ctx, p, id, authorization.PayrollApprove, func(q *dbgen.Queries, r dbgen.HrPayrollRun) error {
		if err := in.Check(); err != nil {
			return err
		}
		if _, err := approval.Close(ctx, q, p, subject(r), approval.Rejected, &in.Reason); err != nil {
			return err
		}
		return move(ctx, q, p, r, "decline", draft, map[string]any{"reason": in.Reason}, waiting)
	})
}

type PayChange struct {
	AddedMinor    int64   `json:"added_minor"`
	AddedNote     *string `json:"added_note"`
	DeductedMinor int64   `json:"deducted_minor"`
	DeductedNote  *string `json:"deducted_note"`
}

// SetPay enters what is added to the pay of a person and what is taken off, each with its reason.
func (s *Service) SetPay(ctx context.Context, p *authorization.Principal, id uuid.UUID, in PayChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		const what = "payroll record"
		row, err := q.GetPayrollRecord(ctx, id)
		if err != nil {
			return accounting.Found(err, what)
		}
		line := row.HrPayrollRecord
		r, err := q.LockPayrollRun(ctx, line.RunID)
		if err != nil {
			return err
		}
		if err := all(ctx, q, p, Place{r.SocietyID, r.ClubID}, authorization.PayrollManage); err != nil {
			return hide(err)
		}
		if err := notOwn(p, dbgen.HrEmployee{UserID: row.UserID}); err != nil {
			return err
		}
		if r.Status != draft {
			return apperr.Conflict("INVALID_TRANSITION", "This payroll is waiting for approval or was approved, so it no longer changes.")
		}
		in.AddedNote, in.DeductedNote = validate.Clean(in.AddedNote), validate.Clean(in.DeductedNote)
		var v validate.Validator
		v.Check(in.AddedMinor >= 0 && in.AddedMinor <= accounting.MaxAmount, "added_minor", "Enter an amount of zero or more.")
		v.Check(in.DeductedMinor >= 0 && in.DeductedMinor <= line.MonthlyMinor+max(in.AddedMinor, 0), "deducted_minor", "This is more than the pay.")
		v.Check(in.AddedMinor == 0 || in.AddedNote != nil, "added_note", "Write down what this is for.")
		v.Check(in.DeductedMinor == 0 || in.DeductedNote != nil, "deducted_note", "Write down what this is for.")
		v.Optional("added_note", in.AddedNote, 200)
		v.Optional("deducted_note", in.DeductedNote, 200)
		if err := v.Err(); err != nil {
			return err
		}
		if err := q.SetPayrollRecord(ctx, dbgen.SetPayrollRecordParams{
			AddedMinor: in.AddedMinor, AddedNote: in.AddedNote, DeductedMinor: in.DeductedMinor, DeductedNote: in.DeductedNote, ID: id,
		}); err != nil {
			return err
		}
		// Who changed whose line. The amounts are in the payroll, for those who may see them.
		return recordRun(ctx, q, p, r, "change", map[string]any{"employee_id": line.EmployeeID})
	})
}

// exportPayroll sends an approved month as a table for the accountant.
func (s *Service) exportPayroll(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		table, month, err := s.ExportPayroll(r.Context(), authorization.FromContext(r.Context()), id)
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="payroll-%s.csv"`, month.Time.Format("2006-01")))
		_, _ = w.Write(table) //nolint:gosec // A download, and no page. If the client is gone, there is no one left to tell.
		return nil
	}
}

func (s *Service) ExportPayroll(ctx context.Context, p *authorization.Principal, id uuid.UUID) (table []byte, month pgtype.Date, err error) {
	err = s.changeRun(ctx, p, id, authorization.PayrollView, func(q *dbgen.Queries, r dbgen.HrPayrollRun) error {
		if r.Status != approved {
			return apperr.Conflict("NOT_APPROVED", "The file is ready once the payroll is approved.")
		}
		month = r.Month
		society, err := q.GetSociety(ctx, r.SocietyID)
		if err != nil {
			return err
		}
		rows, err := q.ListPayrollRecords(ctx, id)
		if err != nil {
			return err
		}
		digits := accounting.Decimals(society.Currency)
		out := [][]string{{
			"Month", "Number", "Name", "Job", "Days expected", "Days present", "Paid leave", "Unpaid leave", "Monthly pay", "Added", "Added for", "Taken off", "Taken off for", "To pay", "Currency",
		}}
		// The browser fetches this file by itself, so nothing says the language of the screen.
		in := language.Pick(p.Language, p.SocietyLanguage)
		for i, head := range out[0] {
			out[0][i] = language.Say(in, head)
		}
		for _, row := range rows {
			l := row.HrPayrollRecord
			out = append(out, []string{
				month.Time.Format("2006-01"), fmt.Sprint(row.Number), accounting.Cell(row.Name), accounting.Cell(l.JobTitle), fmt.Sprint(l.DaysExpected), fmt.Sprint(l.DaysPresent),
				number(l.PaidLeave), number(l.UnpaidLeave), accounting.Decimal(l.MonthlyMinor, digits), accounting.Decimal(l.AddedMinor, digits), accounting.Cell(deref(l.AddedNote)),
				accounting.Decimal(l.DeductedMinor, digits), accounting.Cell(deref(l.DeductedNote)), accounting.Decimal(l.PayMinor, digits), society.Currency,
			})
		}
		// Excel takes the letters for those of the computer without this mark.
		buf := bytes.NewBufferString("\uFEFF")
		if err := csv.NewWriter(buf).WriteAll(out); err != nil {
			return err
		}
		table = buf.Bytes()
		return recordRun(ctx, q, p, r, "export", map[string]any{"people": len(rows)})
	})
	return table, month, err
}
