package organization

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

const departmentActive = "active"

// Department is a team. Its members are the people who have a role there.
type Department struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Status  string    `json:"status"`
	Version int32     `json:"version"`
	// ClubID is set for a team of a club.
	ClubID  *uuid.UUID         `json:"club_id"`
	Members []DepartmentMember `json:"members"`
}

type DepartmentMember struct {
	UserID      uuid.UUID `json:"user_id"`
	DisplayName string    `json:"display_name"`
	RoleName    string    `json:"role_name"`
}

func (s *Service) Departments(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []Department, err error) {
	err = s.inside(ctx, p, societyID, authorization.DepartmentView, func(q *dbgen.Queries, _ authorization.Resource) error {
		rows, err := q.ListDepartments(ctx, societyID)
		if err != nil {
			return err
		}
		people, err := q.ListTeamMembers(ctx, &societyID)
		members := map[uuid.UUID][]DepartmentMember{}
		for _, m := range people {
			members[m.DepartmentID] = append(members[m.DepartmentID], DepartmentMember{m.UserID, m.DisplayName, m.RoleName})
		}
		out = httpx.Convert(rows, func(d dbgen.OrganizationDepartment) Department {
			return Department{d.ID, d.Name, d.Status, d.Version, d.ClubID, append([]DepartmentMember{}, members[d.ID]...)}
		})
		return err
	})
	return out, err
}

type NewDepartment struct {
	Name   string     `json:"name"`
	ClubID *uuid.UUID `json:"club_id"`
}

func errDepartmentName() error {
	return apperr.Invalid(apperr.Detail{Field: "name", Message: "Another team already has this name."})
}

func (s *Service) AddDepartment(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewDepartment) (id uuid.UUID, err error) {
	err = s.inSociety(ctx, p, societyID, authorization.DepartmentManage, func(q *dbgen.Queries, at authorization.Resource) error {
		in.Name = strings.TrimSpace(in.Name)
		var v validate.Validator
		v.Text("name", in.Name, 60)
		if err := v.Err(); err != nil {
			return err
		}
		if in.ClubID != nil {
			if c, err := q.GetClub(ctx, *in.ClubID); database.IsNoRows(err) || err == nil && c.SocietyID != societyID {
				return apperr.Invalid(apperr.Detail{Field: "club_id", Message: "Choose a club from the list."})
			} else if err != nil {
				return err
			}
		}
		id, err = q.CreateDepartment(ctx, dbgen.CreateDepartmentParams{TenantID: at.TenantID, SocietyID: societyID, ClubID: in.ClubID, Name: in.Name})
		if database.Violated(err) == "departments_one_per_name" {
			return errDepartmentName()
		}
		if err != nil {
			return err
		}
		return record(ctx, q, p, "society.department.create", "department", id, societyID, in.Name, nil)
	})
	return id, err
}

type DepartmentChange struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Version int32  `json:"version"`
}

func (s *Service) UpdateDepartment(ctx context.Context, p *authorization.Principal, id uuid.UUID, in DepartmentChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		d, err := q.GetDepartment(ctx, id)
		if err := reach(err, p, authorization.DepartmentManage, "team", id, d.TenantID, d.SocietyID); err != nil {
			return err
		}
		in.Name = strings.TrimSpace(in.Name)
		var v validate.Validator
		v.Text("name", in.Name, 60)
		v.OneOf("status", in.Status, departmentActive, "closed")
		if err := v.Err(); err != nil {
			return err
		}
		if in.Status != departmentActive {
			if needed, err := q.DepartmentIsNeeded(ctx, id); err != nil {
				return err
			} else if needed {
				return apperr.Conflict("TEAM_NEEDED", "Kinds of requests or unfinished work still go to this team. Give them to another team first.")
			}
		}
		n, err := q.UpdateDepartment(ctx, dbgen.UpdateDepartmentParams{Name: in.Name, Status: in.Status, ID: id, Version: in.Version})
		if database.Violated(err) == "departments_one_per_name" {
			return errDepartmentName()
		}
		if err := one(n, err, apperr.StaleVersion()); err != nil {
			return err
		}
		return record(ctx, q, p, "society.department.update", "department", id, d.SocietyID, in.Name, map[string]any{"status": in.Status})
	})
}
