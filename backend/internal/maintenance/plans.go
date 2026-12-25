package maintenance

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// Plan is work that comes back: a service, an inspection, a round of cleaning. On each of its days it
// makes planned work with its checklist.
type Plan struct {
	ID           uuid.UUID   `json:"id"`
	Title        string      `json:"title"`
	Instructions *string     `json:"instructions"`
	CategoryID   uuid.UUID   `json:"category_id"`
	CategoryName string      `json:"category_name"`
	AssetID      *uuid.UUID  `json:"asset_id"`
	AssetName    *string     `json:"asset_name"`
	Place        *string     `json:"place"`
	AssigneeID   *uuid.UUID  `json:"assignee_id"`
	AssigneeName *string     `json:"assignee_name"`
	Checklist    []string    `json:"checklist"`
	Every        int16       `json:"every"`
	Unit         string      `json:"unit"`
	FirstOn      pgtype.Date `json:"first_on"`
	NextOn       pgtype.Date `json:"next_on"`
	DaysToFinish int16       `json:"days_to_finish"`
	Status       string      `json:"status"`
	Version      int32       `json:"version"`
}

func plans(ctx context.Context, q *dbgen.Queries, arg dbgen.ListPlansParams) ([]Plan, error) {
	rows, err := q.ListPlans(ctx, arg)
	return httpx.Convert(rows, func(r dbgen.ListPlansRow) Plan {
		return Plan{
			r.ID, r.Title, r.Instructions, r.CategoryID, r.CategoryName, r.AssetID, r.AssetName, r.Place, r.AssigneeID, r.AssigneeName,
			r.Checklist, r.Every, r.Unit, r.FirstOn, r.NextOn, r.DaysToFinish, r.Status, r.Version,
		}
	}), err
}

func (s *Service) Plans(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []Plan, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if err := p.RequireSomewhere(authorization.AssetView); err != nil {
			return err
		}
		out, err = plans(ctx, q, dbgen.ListPlansParams{
			SocietyID: societyID, Everything: p.Holds(authorization.AssetView, tenancy.At(society)), Departments: p.Departments(authorization.AssetView),
		})
		return err
	})
	return out, err
}

type NewPlan struct {
	Title        string     `json:"title"`
	Instructions *string    `json:"instructions"`
	CategoryID   uuid.UUID  `json:"category_id"`
	AssetID      *uuid.UUID `json:"asset_id"`
	Place        *string    `json:"place"`
	// AssigneeID gets the work at once. Otherwise the team decides each time.
	AssigneeID *uuid.UUID `json:"assignee_id"`
	Checklist  []string   `json:"checklist"`
	// Every so many days, weeks or months, counted from FirstOn.
	Every        int16       `json:"every"`
	Unit         string      `json:"unit"`
	FirstOn      pgtype.Date `json:"first_on"`
	DaysToFinish int16       `json:"days_to_finish"`
}

func (in *NewPlan) check(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID) error {
	in.Title = strings.TrimSpace(in.Title)
	in.Instructions, in.Place = validate.Clean(in.Instructions), validate.Clean(in.Place)
	var v validate.Validator
	v.Text("title", in.Title, 120)
	v.Optional("instructions", in.Instructions, maxText)
	v.Optional("place", in.Place, 120)
	v.Check(in.AssetID != nil || in.Place != nil, "place", "Say where it is, or choose the equipment.")
	in.Checklist = checklist(&v, in.Checklist)
	v.OneOf("unit", in.Unit, "day", "week", "month")
	v.Check(in.Every >= 1 && in.Every <= 365, "every", "Enter a number from 1 to 365.")
	v.Date("first_on", in.FirstOn)
	v.Check(in.DaysToFinish >= 1 && in.DaysToFinish <= 90, "days_to_finish", "Enter a number from 1 to 90.")
	if err := v.Err(); err != nil {
		return err
	}
	if err := usableCategory(ctx, q, societyID, in.CategoryID); err != nil {
		return err
	}
	if in.AssetID != nil {
		if err := usableAsset(ctx, q, societyID, *in.AssetID); err != nil {
			return err
		}
	}
	if in.AssigneeID == nil {
		return nil
	}
	c, err := q.GetTicketCategory(ctx, in.CategoryID)
	if err != nil {
		return err
	}
	ok, err := canWork(ctx, q, societyID, c.DepartmentID, *in.AssigneeID)
	if err == nil && !ok {
		err = field("assignee_id", "Choose someone from the team.")
	}
	return err
}

func (in *NewPlan) series() recurrence { return recurrence{in.FirstOn.Time, int(in.Every), in.Unit} }

// today is the date at the society.
func today(society dbgen.PlatformSociety) (time.Time, *time.Location, error) {
	loc, err := time.LoadLocation(society.Timezone)
	return date(time.Now().In(loc)).Time, loc, err
}

// AddPlan starts with the first day of the series that is not over yet.
func (s *Service) AddPlan(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewPlan, key string) (id uuid.UUID, err error) {
	err = s.inSociety(ctx, p, societyID, authorization.PlanManage, func(q *dbgen.Queries, society dbgen.PlatformSociety, at authorization.Resource) error {
		if err := in.check(ctx, q, societyID); err != nil {
			return err
		}
		now, loc, err := today(society)
		if err != nil {
			return err
		}
		id, err = once(ctx, q, p, "maintenance.plan.create", key, []any{societyID, in}, func() (uuid.UUID, error) {
			next := in.series().from(now)
			made, err := q.CreatePlan(ctx, dbgen.CreatePlanParams{
				TenantID: at.TenantID, SocietyID: societyID, Title: in.Title, Instructions: in.Instructions, CategoryID: in.CategoryID, AssetID: in.AssetID,
				Place: in.Place, AssigneeID: in.AssigneeID, Checklist: in.Checklist, Every: in.Every, Unit: in.Unit, FirstOn: in.FirstOn,
				NextOn: date(next), DaysToFinish: in.DaysToFinish,
			})
			if err != nil {
				return made, err
			}
			if err := schedulePlan(ctx, q, at.TenantID, made, next, loc); err != nil {
				return made, err
			}
			return made, record(ctx, q, p, "maintenance.plan.create", "maintenance_plan", societyID, made, map[string]any{"target": in.Title})
		})
		return err
	})
	return id, err
}

type PlanChange struct {
	NewPlan
	Status  string `json:"status"`
	Version int32  `json:"version"`
}

// UpdatePlan applies from the next time on. A day on which the plan already ran does not come again.
func (s *Service) UpdatePlan(ctx context.Context, p *authorization.Principal, id uuid.UUID, in PlanChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		plan, err := q.LockPlan(ctx, id)
		if err := reach(err, p, authorization.PlanManage, "plan", id, plan.TenantID, plan.SocietyID); err != nil {
			return err
		}
		var v validate.Validator
		v.OneOf("status", in.Status, active, "paused")
		if err := v.Err(); err != nil {
			return err
		}
		if err := in.check(ctx, q, plan.SocietyID); err != nil {
			return err
		}
		society, err := q.GetSociety(ctx, plan.SocietyID)
		if err != nil {
			return err
		}
		from, loc, err := today(society)
		if err != nil {
			return err
		}
		if last, err := q.LastPlanRun(ctx, id); err != nil {
			return err
		} else if last.Valid && !last.Time.Before(from) {
			from = last.Time.AddDate(0, 0, 1)
		}
		next := in.series().from(from)
		n, err := q.UpdatePlan(ctx, dbgen.UpdatePlanParams{
			Title: in.Title, Instructions: in.Instructions, CategoryID: in.CategoryID, AssetID: in.AssetID, Place: in.Place, AssigneeID: in.AssigneeID,
			Checklist: in.Checklist, Every: in.Every, Unit: in.Unit, FirstOn: in.FirstOn, NextOn: date(next), DaysToFinish: in.DaysToFinish,
			Status: in.Status, ID: id, Version: in.Version,
		})
		if err := one(n, err); err != nil {
			return err
		}
		if in.Status == active {
			if err := schedulePlan(ctx, q, plan.TenantID, id, next, loc); err != nil {
				return err
			}
		}
		return record(ctx, q, p, "maintenance.plan.update", "maintenance_plan", plan.SocietyID, id, map[string]any{"target": in.Title, "status": in.Status})
	})
}

// morning is when planned work appears.
const morning = 6 * 60

func atMorning(day time.Time, loc *time.Location) time.Time {
	return calendar{loc: loc}.at(day, morning)
}

func schedulePlan(ctx context.Context, q *dbgen.Queries, tenantID, id uuid.UUID, next time.Time, loc *time.Location) error {
	return outbox.Add(ctx, q, outbox.Event{
		TenantID: &tenantID, Type: eventPlanDue, AggregateType: "maintenance_plan", AggregateID: id,
		Payload: planDue{date(next)}, NotBefore: atMorning(next, loc),
	})
}
