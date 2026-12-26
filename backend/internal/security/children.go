package security

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// maxChildren is per unit.
const maxChildren = 10

// ChildAlert is a child of the household whose parents want to hear when it leaves alone.
type ChildAlert struct {
	ID        uuid.UUID `json:"id"`
	ChildName string    `json:"child_name"`
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	// Exits are those of the last seven days.
	Exits []ChildExit `json:"exits"`
}

type ChildExit struct {
	GateName string    `json:"gate_name"`
	LeftAt   time.Time `json:"left_at"`
}

// ChildAlerts is for the household alone. No role in the office or at the gate gets this list.
func (s *Service) ChildAlerts(ctx context.Context, p *authorization.Principal, unitID uuid.UUID) (out []ChildAlert, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, _, err := forUnit(ctx, q, p, unitID, authorization.ChildAlertOwn); err != nil {
			return err
		}
		rows, err := q.ListChildAlerts(ctx, unitID)
		if err != nil {
			return err
		}
		ids := make([]uuid.UUID, len(rows))
		for i, r := range rows {
			ids[i] = r.ID
		}
		exits, err := q.ListChildExits(ctx, ids)
		out = httpx.Convert(rows, func(r dbgen.ListChildAlertsRow) ChildAlert {
			one := ChildAlert{r.ID, r.ChildName, r.CreatedByName, r.CreatedAt, []ChildExit{}}
			for _, x := range exits {
				if x.ChildAlertID == r.ID {
					one.Exits = append(one.Exits, ChildExit{x.GateName, x.LeftAt})
				}
			}
			return one
		})
		return err
	})
	return out, err
}

type NewChildAlert struct {
	ChildName string `json:"child_name"`
	// IsParent is what the person confirms: that they are a parent or guardian of the child.
	IsParent bool `json:"is_parent"`
}

func (s *Service) AddChildAlert(ctx context.Context, p *authorization.Principal, unitID uuid.UUID, in NewChildAlert) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		u, people, err := forUnit(ctx, q, p, unitID, authorization.ChildAlertOwn)
		if err != nil {
			return err
		}
		in.ChildName = strings.TrimSpace(in.ChildName)
		var v validate.Validator
		v.Text("child_name", in.ChildName, 60)
		v.Check(in.IsParent, "is_parent", "Only a parent or guardian can turn this on.")
		if err := v.Err(); err != nil {
			return err
		}
		if there, err := q.ListChildAlerts(ctx, unitID); err != nil {
			return err
		} else if len(there) >= maxChildren {
			return apperr.Conflict("TOO_MANY", "Ten children are the most for one unit.")
		}
		id, err = q.AddChildAlert(ctx, dbgen.AddChildAlertParams{TenantID: u.TenantID, SocietyID: u.SocietyID, UnitID: u.ID, HouseholdSince: people.since(), ChildName: in.ChildName, CreatedBy: p.UserID})
		if database.Violated(err) == "child_alerts_one_per_name" {
			return apperr.Invalid(apperr.Detail{Field: "child_name", Message: "This name is there already."})
		}
		if err != nil {
			return err
		}
		return record(ctx, q, p, "security.child_alert.create", "child_alert", u.SocietyID, id, map[string]any{"unit_id": u.ID})
	})
	return id, err
}

func (s *Service) EndChildAlert(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		a, err := q.GetChildAlert(ctx, id)
		if database.IsNoRows(err) || err == nil && (outside(p, a.TenantID, a.SocietyID) || !a.HouseholdHere) {
			return apperr.NotFound("entry")
		}
		if err != nil {
			return err
		}
		people, err := hosts(ctx, q, a.UnitID)
		if err != nil {
			return err
		}
		at := authorization.Resource{ID: id, TenantID: a.TenantID, SocietyID: a.SocietyID, UnitID: a.UnitID, Owners: people.logins()}
		if !p.Holds(authorization.ChildAlertOwn, at) {
			return apperr.NotFound("entry")
		}
		if err := q.EndChildAlert(ctx, id); err != nil {
			return err
		}
		return record(ctx, q, p, "security.child_alert.end", "child_alert", a.SocietyID, id, map[string]any{})
	})
}

// GateChild is all that a guard sees: the names of one unit, after they asked the child where it lives.
type GateChild struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

func (s *Service) getChildren(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "gateId", "gate")
	if err != nil {
		return err
	}
	unit, err := uuid.Parse(r.URL.Query().Get("unit_id"))
	if err != nil {
		return apperr.BadRequest("unit_id is not valid.")
	}
	out, err := s.GateChildren(r.Context(), authorization.FromContext(r.Context()), id, unit)
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusOK, out)
}

func (s *Service) GateChildren(ctx context.Context, p *authorization.Principal, gateID, unitID uuid.UUID) (out []GateChild, err error) {
	err = s.atAGate(ctx, p, gateID, authorization.ExitRecord, func(q *dbgen.Queries, g dbgen.SecurityGate) error {
		if _, err := s.unitOf(ctx, q, g, unitID); err != nil {
			return err
		}
		rows, err := q.ListChildAlerts(ctx, unitID)
		out = httpx.Convert(rows, func(r dbgen.ListChildAlertsRow) GateChild { return GateChild{r.ID, r.ChildName} })
		return err
	})
	return out, err
}

type ChildLeaving struct {
	ChildAlertID uuid.UUID `json:"child_alert_id"`
}

// ChildLeaves tells the household. The guard does not hold the child, and nothing here waits for an answer.
func (s *Service) ChildLeaves(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, in ChildLeaving) error {
	return s.atAGate(ctx, p, gateID, authorization.ExitRecord, func(q *dbgen.Queries, g dbgen.SecurityGate) error {
		a, err := q.GetChildAlert(ctx, in.ChildAlertID)
		if database.IsNoRows(err) || err == nil && (a.SocietyID != g.SocietyID || !a.HouseholdHere) {
			return apperr.Invalid(apperr.Detail{Field: "child_alert_id", Message: "Choose a child from the list."})
		}
		if err != nil {
			return err
		}
		x, err := q.AddChildExit(ctx, dbgen.AddChildExitParams{TenantID: g.TenantID, SocietyID: g.SocietyID, ChildAlertID: a.ID, GateID: g.ID, RecordedBy: p.UserID})
		if err != nil {
			return err
		}
		people, err := hosts(ctx, q, a.UnitID)
		if err != nil {
			return err
		}
		// The name stays in the app: this may travel by SMS and stand on a locked phone.
		if err := tell(ctx, q, notification.Announcement{
			SocietyID: g.SocietyID, Title: "A child of your household has left alone through " + g.Name, Path: "/safety",
			SubjectType: "child_exit", SubjectID: x.ID, Urgent: true,
		}, g.TenantID, people.logins()); err != nil {
			return err
		}
		return record(ctx, q, p, "security.child_alert.left", "child_alert", g.SocietyID, a.ID, map[string]any{"gate_id": g.ID})
	})
}
