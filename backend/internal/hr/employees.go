package hr

import (
	"context"
	"net/url"
	"slices"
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
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

type EmployeeListItem struct {
	ID             uuid.UUID   `json:"id"`
	Number         int32       `json:"number"`
	Name           string      `json:"name"`
	JobTitle       string      `json:"job_title"`
	Kind           string      `json:"kind"`
	JoinedOn       pgtype.Date `json:"joined_on"`
	LeftOn         pgtype.Date `json:"left_on"`
	Phone          *string     `json:"phone"`
	DepartmentName *string     `json:"department_name"`
	SupervisorName *string     `json:"supervisor_name"`
	HasLogin       bool        `json:"has_login"`
}

func (s *Service) Employees(ctx context.Context, p *authorization.Principal, at Place, query url.Values) (out []EmployeeListItem, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		leader, err := inPlace(ctx, q, p, at, authorization.EmployeeView)
		if err != nil {
			return err
		}
		today, err := accounting.Today(ctx, q, at.SocietyID)
		if err != nil {
			return err
		}
		rows, err := q.ListEmployees(ctx, dbgen.ListEmployeesParams{
			SocietyID: at.SocietyID, ClubID: at.ClubID, Supervisor: leader, Today: today, Former: query.Get("former") == "true",
			Search: strings.TrimSpace(query.Get("search")),
		})
		out = httpx.Convert(rows, func(r dbgen.ListEmployeesRow) EmployeeListItem { return EmployeeListItem(r) })
		return err
	})
	return out, err
}

type EmployeeInput struct {
	Name         string     `json:"name"`
	Email        *string    `json:"email"`
	Phone        *string    `json:"phone"`
	JobTitle     string     `json:"job_title"`
	Kind         string     `json:"kind"`
	DepartmentID *uuid.UUID `json:"department_id"`
	// SupervisorID is the employee who approves their leave.
	SupervisorID *uuid.UUID `json:"supervisor_id"`
	// DaysOff are the weekdays on which they do not work. 0 is Sunday.
	DaysOff  []int16     `json:"days_off"`
	JoinedOn pgtype.Date `json:"joined_on"`
}

func (in *EmployeeInput) check(ctx context.Context, q *dbgen.Queries, at Place, self uuid.UUID) error {
	in.Name, in.JobTitle = strings.TrimSpace(in.Name), strings.TrimSpace(in.JobTitle)
	in.Email, in.Phone = validate.Clean(in.Email), validate.Clean(in.Phone)
	var v validate.Validator
	v.Text("name", in.Name, 120)
	v.Text("job_title", in.JobTitle, 80)
	if in.Email != nil {
		v.Email("email", *in.Email)
	}
	v.Optional("phone", in.Phone, 30)
	v.OneOf("kind", in.Kind, "full_time", "part_time", "contract")
	v.Date("joined_on", in.JoinedOn)
	slices.Sort(in.DaysOff)
	in.DaysOff = slices.Compact(in.DaysOff)
	v.Check(len(in.DaysOff) < 7 && !slices.ContainsFunc(in.DaysOff, func(d int16) bool { return d < 0 || d > 6 }), "days_off", "Choose at most six days of the week.")
	if in.DaysOff == nil {
		in.DaysOff = []int16{}
	}
	if err := v.Err(); err != nil {
		return err
	}
	if in.DepartmentID != nil {
		d, err := q.GetDepartment(ctx, *in.DepartmentID)
		if database.IsNoRows(err) || err == nil && (d.SocietyID != at.SocietyID || deref(d.ClubID) != deref(at.ClubID)) {
			return accounting.Field("department_id", "Choose a department from the list.")
		}
		if err != nil {
			return err
		}
	}
	// Whoever leads somebody is led by somebody else, and so on. The chain must not lead back.
	for next, first := in.SupervisorID, true; next != nil; first = false {
		if *next == self {
			return accounting.Field("supervisor_id", "This person reports to the employee, so it cannot be the other way round as well.")
		}
		r, err := q.GetEmployee(ctx, *next)
		if database.IsNoRows(err) || err == nil && first &&
			(r.HrEmployee.SocietyID != at.SocietyID || deref(r.HrEmployee.ClubID) != deref(at.ClubID) || r.HrEmployee.LeftOn.Valid) {
			return accounting.Field("supervisor_id", "Choose someone who works here.")
		}
		if err != nil {
			return err
		}
		next = r.HrEmployee.SupervisorID
	}
	return nil
}

type NewEmployee struct {
	ClubID *uuid.UUID `json:"club_id"`
	EmployeeInput
	// MonthlyMinor is what they earn in a month. Only those who set pay can give it.
	MonthlyMinor *int64 `json:"monthly_minor"`
}

func (s *Service) AddEmployee(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewEmployee, key string) (id uuid.UUID, err error) {
	at := Place{societyID, in.ClubID}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if err := all(ctx, q, p, at, authorization.EmployeeManage); err != nil {
			return err
		}
		if in.MonthlyMinor != nil {
			if err := all(ctx, q, p, at, authorization.PayrollManage); err != nil {
				return err
			}
		}
		id, err = accounting.Once(ctx, q, p, "hr.employee.create", key, in, func() (uuid.UUID, error) {
			if err := in.check(ctx, q, at, uuid.Nil); err != nil {
				return uuid.Nil, err
			}
			// One after another, so that each gets a number of their own.
			if _, err := q.LockSociety(ctx, societyID); err != nil {
				return uuid.Nil, err
			}
			e, err := q.CreateEmployee(ctx, dbgen.CreateEmployeeParams{
				TenantID: p.TenantID, SocietyID: societyID, ClubID: in.ClubID, Name: in.Name, Email: in.Email, Phone: in.Phone, JobTitle: in.JobTitle,
				Kind: in.Kind, DepartmentID: in.DepartmentID, SupervisorID: in.SupervisorID, DaysOff: in.DaysOff, JoinedOn: in.JoinedOn, CreatedBy: p.UserID,
			})
			if err != nil {
				return uuid.Nil, err
			}
			if in.MonthlyMinor != nil {
				if _, err := addPayRate(ctx, q, p, e, PayRateInput{in.JoinedOn, *in.MonthlyMinor}); err != nil {
					return uuid.Nil, err
				}
			}
			return e.ID, record(ctx, q, p, e, "hr.employee.create", map[string]any{"job_title": e.JobTitle})
		})
		return err
	})
	return id, err
}

type Document struct {
	ID        uuid.UUID   `json:"id"`
	Kind      string      `json:"kind"`
	Title     string      `json:"title"`
	ExpiresOn pgtype.Date `json:"expires_on"`
	FileName  *string     `json:"file_name"`
}

type Employee struct {
	ID     uuid.UUID `json:"id"`
	Number int32     `json:"number"`
	EmployeeInput
	ClubID         *uuid.UUID  `json:"club_id"`
	ClubName       *string     `json:"club_name"`
	Currency       string      `json:"currency"`
	DepartmentName *string     `json:"department_name"`
	SupervisorName *string     `json:"supervisor_name"`
	LeftOn         pgtype.Date `json:"left_on"`
	LeftReason     *string     `json:"left_reason"`
	// Login is "none", "invited" or "active".
	Login string `json:"login"`
	IsYou bool   `json:"is_you"`
	// Documents is null for readers who may not see them.
	Documents []Document `json:"documents"`
	// Can lists what the reader may do with this record.
	Can     []string `json:"can"`
	Version int32    `json:"version"`
}

func (s *Service) Employee(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Employee, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := load(ctx, q, p, id, authorization.EmployeeView, false)
		if err != nil {
			return err
		}
		e := r.HrEmployee
		society, err := q.GetSociety(ctx, e.SocietyID)
		if err != nil {
			return err
		}
		out = Employee{
			ID: e.ID, Number: e.Number, EmployeeInput: EmployeeInput{e.Name, e.Email, e.Phone, e.JobTitle, e.Kind, e.DepartmentID, e.SupervisorID, e.DaysOff, e.JoinedOn},
			ClubID: e.ClubID, ClubName: r.ClubName, Currency: society.Currency, DepartmentName: r.DepartmentName, SupervisorName: r.SupervisorName,
			LeftOn: e.LeftOn, Login: "none", IsYou: e.UserID != nil && *e.UserID == p.UserID, Can: []string{}, Version: e.Version,
		}
		switch status := deref(r.LoginStatus); {
		case e.UserID == nil:
		case status == "pending":
			out.Login = "invited"
		default:
			out.Login = "active"
		}
		at := resource(r)
		for _, permission := range forAll {
			if p.Holds(permission, at) {
				out.Can = append(out.Can, permission)
			}
		}
		if !slices.Contains(out.Can, authorization.EmployeeManage) {
			return nil
		}
		out.LeftReason = e.LeftReason
		documents, err := q.ListEmployeeDocuments(ctx, id)
		out.Documents = httpx.Convert(documents, func(d dbgen.ListEmployeeDocumentsRow) Document { return Document(d) })
		return err
	})
	return out, err
}

type EmployeeUpdate struct {
	EmployeeInput
	Version int32 `json:"version"`
}

func (s *Service) UpdateEmployee(ctx context.Context, p *authorization.Principal, id uuid.UUID, in EmployeeUpdate) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := load(ctx, q, p, id, authorization.EmployeeManage, true)
		if err != nil {
			return err
		}
		e := r.HrEmployee
		if err := in.check(ctx, q, Place{e.SocietyID, e.ClubID}, id); err != nil {
			return err
		}
		if e.LeftOn.Valid && in.JoinedOn.Time.After(e.LeftOn.Time) {
			return accounting.Field("joined_on", "This is after their last day.")
		}
		if deref(in.SupervisorID) != deref(e.SupervisorID) {
			// Whoever leads a person decides about their leave.
			if err := notOwn(p, e); err != nil {
				return err
			}
		}
		if err := accounting.One(q.UpdateEmployee(ctx, dbgen.UpdateEmployeeParams{
			Name: in.Name, Email: in.Email, Phone: in.Phone, JobTitle: in.JobTitle, Kind: in.Kind, DepartmentID: in.DepartmentID, SupervisorID: in.SupervisorID,
			DaysOff: in.DaysOff, JoinedOn: in.JoinedOn, ID: id, Version: in.Version,
		})); err != nil {
			return err
		}
		return record(ctx, q, p, e, "hr.employee.update", map[string]any{"job_title": in.JobTitle})
	})
}

// Invite gives an employee a login, or connects the one they have. What it shows them ends with their last day.
func (s *Service) Invite(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.logins.RegisterLogin(ctx, p, func(q *dbgen.Queries, register authorization.Register) error {
		r, err := load(ctx, q, p, id, authorization.EmployeeManage, true)
		if err != nil {
			return err
		}
		e := r.HrEmployee
		switch {
		case e.LeftOn.Valid:
			return apperr.Conflict("NOT_POSSIBLE", "This person is leaving or has left, so they cannot be invited.")
		case e.Email == nil:
			return apperr.Conflict("NO_EMAIL", "Add an email address first. The invitation goes there.")
		case e.UserID != nil && deref(r.LoginStatus) != "pending":
			return apperr.Conflict("ALREADY_HAS_LOGIN", "This person already has a login.")
		}
		userID, err := register(*e.Email, e.Name)
		if err != nil {
			return err
		}
		if err := q.SetEmployeeLogin(ctx, dbgen.SetEmployeeLoginParams{UserID: &userID, ID: id}); database.IsUniqueViolation(err) {
			return apperr.Conflict("LOGIN_IN_USE", "Another employee already uses the login with this email address.")
		} else if err != nil {
			return err
		}
		return record(ctx, q, p, e, "hr.employee.invite", map[string]any{"user_id": userID})
	})
}

type PayRate struct {
	ID           uuid.UUID   `json:"id"`
	FromOn       pgtype.Date `json:"from_on"`
	MonthlyMinor int64       `json:"monthly_minor"`
	CreatedAt    time.Time   `json:"created_at"`
	CreatedBy    *string     `json:"created_by"`
}

func (s *Service) PayRates(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out []PayRate, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := load(ctx, q, p, id, authorization.PayrollView, false); err != nil {
			return err
		}
		rows, err := q.ListPayRates(ctx, id)
		out = httpx.Convert(rows, func(r dbgen.ListPayRatesRow) PayRate {
			return PayRate{r.ID, r.FromOn, r.MonthlyMinor, r.CreatedAt, r.CreatedByName}
		})
		return err
	})
	return out, err
}

type PayRateInput struct {
	FromOn       pgtype.Date `json:"from_on"`
	MonthlyMinor int64       `json:"monthly_minor"`
}

func (s *Service) AddPayRate(ctx context.Context, p *authorization.Principal, id uuid.UUID, in PayRateInput) (rate uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := load(ctx, q, p, id, authorization.PayrollManage, true)
		if err != nil {
			return err
		}
		if err := notOwn(p, r.HrEmployee); err != nil {
			return err
		}
		rate, err = addPayRate(ctx, q, p, r.HrEmployee, in)
		return err
	})
	return rate, err
}

func addPayRate(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, e dbgen.HrEmployee, in PayRateInput) (uuid.UUID, error) {
	var v validate.Validator
	v.Date("from_on", in.FromOn)
	v.Check(!in.FromOn.Valid || !in.FromOn.Time.Before(e.JoinedOn.Time), "from_on", "Choose a day on which they already work here.")
	v.Check(in.MonthlyMinor >= 0 && in.MonthlyMinor <= accounting.MaxAmount, "monthly_minor", "Enter an amount of zero or more.")
	if err := v.Err(); err != nil {
		return uuid.Nil, err
	}
	id, err := q.AddPayRate(ctx, dbgen.AddPayRateParams{
		TenantID: e.TenantID, SocietyID: e.SocietyID, EmployeeID: e.ID, FromOn: in.FromOn, MonthlyMinor: in.MonthlyMinor, CreatedBy: p.UserID,
	})
	if err != nil {
		return uuid.Nil, err
	}
	// More people read the audit trail than may see what somebody earns, so it says only that the pay changed.
	return id, record(ctx, q, p, e, "hr.employee.set_pay", map[string]any{"from_on": in.FromOn})
}

type NewDocument struct {
	Kind      string      `json:"kind"`
	Title     string      `json:"title"`
	ExpiresOn pgtype.Date `json:"expires_on"`
}

// AddDocument notes a paper of an employee. Its file follows.
func (s *Service) AddDocument(ctx context.Context, p *authorization.Principal, employeeID uuid.UUID, in NewDocument) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := load(ctx, q, p, employeeID, authorization.EmployeeManage, false)
		if err != nil {
			return err
		}
		e := r.HrEmployee
		in.Title = strings.TrimSpace(in.Title)
		var v validate.Validator
		v.Text("title", in.Title, 160)
		v.OneOf("kind", in.Kind, "contract", "identity", "police_check", "licence", "certificate", "other")
		if in.ExpiresOn.Valid {
			v.Date("expires_on", in.ExpiresOn)
		}
		if err := v.Err(); err != nil {
			return err
		}
		if id, err = q.AddEmployeeDocument(ctx, dbgen.AddEmployeeDocumentParams{
			TenantID: e.TenantID, SocietyID: e.SocietyID, EmployeeID: e.ID, Kind: in.Kind, Title: in.Title, ExpiresOn: in.ExpiresOn, AddedBy: p.UserID,
		}); err != nil {
			return err
		}
		if err := watchDocument(ctx, q, e, id, in.ExpiresOn); err != nil {
			return err
		}
		return record(ctx, q, p, e, "hr.employee.add_document", map[string]any{"document_id": id, "document_kind": in.Kind})
	})
	return id, err
}

func loadDocument(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (dbgen.HrEmployeeDocument, dbgen.HrEmployee, error) {
	d, err := q.GetEmployeeDocument(ctx, id)
	if err == nil && d.RemovedAt != nil {
		err = apperr.NotFound("document")
	}
	if err != nil {
		return d, dbgen.HrEmployee{}, accounting.Found(err, "document")
	}
	r, err := q.GetEmployee(ctx, d.EmployeeID)
	if err == nil {
		err = allow(p, r, authorization.EmployeeManage, "document")
	}
	return d, r.HrEmployee, err
}

func (s *Service) RemoveDocument(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		_, e, err := loadDocument(ctx, q, p, id)
		if err != nil {
			return err
		}
		if err := accounting.One(q.RemoveEmployeeDocument(ctx, id)); err != nil {
			return err
		}
		return record(ctx, q, p, e, "hr.employee.remove_document", map[string]any{"document_id": id})
	})
}

func (s *Service) attachDocument(rec endpoint.Record) httpx.HandlerFunc {
	return s.files.Attach(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (uuid.UUID, error) {
		d, e, err := loadDocument(ctx, q, p, id)
		if err == nil && d.FileID != nil {
			err = apperr.Conflict("FILE_EXISTS", "This document already has its file.")
		}
		return e.SocietyID, err
	}, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id, fileID uuid.UUID) error {
		_, e, err := loadDocument(ctx, q, p, id)
		if err != nil {
			return err
		}
		if err := q.SetEmployeeDocumentFile(ctx, dbgen.SetEmployeeDocumentFileParams{FileID: &fileID, ID: id}); err != nil {
			return err
		}
		return record(ctx, q, p, e, "hr.employee.add_file", map[string]any{"document_id": id, "file_id": fileID})
	})
}

// fetchDocument notes who opened a paper, because it may show somebody's identity.
func (s *Service) fetchDocument(rec endpoint.Record) httpx.HandlerFunc {
	return s.files.Fetch(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (*uuid.UUID, error) {
		d, e, err := loadDocument(ctx, q, p, id)
		if err != nil || d.FileID == nil {
			return nil, err
		}
		return d.FileID, record(ctx, q, p, e, "hr.employee.open_document", map[string]any{"document_id": id})
	})
}
