package security

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// Places that a pass for things can be in, besides those it shares with visits.
const (
	materialGone = "left"
	materialBack = "back"
)

// MaterialPass lets things leave: those of a unit, or those of the society.
type MaterialPass struct {
	ID uuid.UUID `json:"id"`
	// UnitCode is null for things of the society.
	UnitCode     *string     `json:"unit_code"`
	Items        string      `json:"items"`
	CarrierName  string      `json:"carrier_name"`
	Registration *string     `json:"registration"`
	LeavesOn     pgtype.Date `json:"leaves_on"`
	BackBy       pgtype.Date `json:"back_by"`
	// Status is waiting, approved, denied, cancelled, left, back, or over for one whose day has passed.
	Status    string     `json:"status"`
	CreatedAt time.Time  `json:"created_at"`
	LeftAt    *time.Time `json:"left_at"`
	BackAt    *time.Time `json:"back_at"`
	// Late means that the things should have been back.
	Late bool `json:"late"`
}

func materialPass(m dbgen.ListMaterialPassesRow, today pgtype.Date) MaterialPass {
	word := m.Status
	if (word == waiting || word == approved) && m.LeavesOn.Time.Before(today.Time) {
		word = "over"
	}
	return MaterialPass{
		m.ID, m.UnitCode, m.Items, m.CarrierName, m.Registration, m.LeavesOn, m.BackBy, word, m.CreatedAt, m.LeftAt, m.BackAt,
		word == materialGone && m.BackBy.Valid && m.BackBy.Time.Before(today.Time),
	}
}

func (s *Service) MaterialPasses(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[MaterialPass], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		onlyFor, err := ownOrAll(ctx, q, p, societyID, authorization.MaterialView)
		if err != nil {
			return err
		}
		today, err := q.SocietyToday(ctx, societyID)
		if err != nil {
			return err
		}
		rows, err := q.ListMaterialPasses(ctx, dbgen.ListMaterialPassesParams{SocietyID: societyID, OnlyFor: onlyFor, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListMaterialPassesRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
			func(r dbgen.ListMaterialPassesRow) MaterialPass { return materialPass(r, today) })
		return err
	})
	return page, err
}

type MaterialPassDetail struct {
	MaterialPass
	CreatedBy      string  `json:"created_by"`
	DecidedBy      *string `json:"decided_by"`
	ExitGateName   *string `json:"exit_gate_name"`
	ReturnGateName *string `json:"return_gate_name"`
	CanDecide      bool    `json:"can_decide"`
	CanCancel      bool    `json:"can_cancel"`
}

// loadMaterial knows whose the things are: a household decides about its own and nobody else does, and the office
// decides about those of the society.
func loadMaterial(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (r dbgen.GetMaterialPassRow, decides bool, err error) {
	r, err = q.GetMaterialPass(ctx, id)
	if database.IsNoRows(err) || err == nil && outside(p, r.TenantID, r.SocietyID) {
		return r, false, apperr.NotFound("pass")
	}
	if err != nil {
		return r, false, err
	}
	at := authorization.Resource{ID: id, TenantID: r.TenantID, SocietyID: r.SocietyID}
	if r.UnitID != nil && r.HouseholdHere {
		people, err := hosts(ctx, q, *r.UnitID)
		if err != nil {
			return r, false, err
		}
		at.UnitID, at.Owners = *r.UnitID, people.logins()
	}
	if at, err = onDutyIn(ctx, q, p, at); err != nil {
		return r, false, err
	}
	decides = p.Holds(authorization.MaterialApprove, at) && (r.UnitID == nil || slices.Contains(at.Owners, p.UserID))
	return r, decides, hide(p, p.Require(authorization.MaterialView, at), authorization.MaterialView, at, "pass")
}

func (s *Service) MaterialPass(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out MaterialPassDetail, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, decides, err := loadMaterial(ctx, q, p, id)
		if err != nil {
			return err
		}
		today, err := q.SocietyToday(ctx, r.SocietyID)
		if err != nil {
			return err
		}
		out = MaterialPassDetail{
			MaterialPass: materialPass(dbgen.ListMaterialPassesRow{
				ID: r.ID, Items: r.Items, CarrierName: r.CarrierName, Registration: r.Registration, LeavesOn: r.LeavesOn, BackBy: r.BackBy,
				Status: r.Status, CreatedAt: r.CreatedAt, LeftAt: r.LeftAt, BackAt: r.BackAt, UnitCode: r.UnitCode,
			}, today),
			CreatedBy: r.CreatedByName, DecidedBy: r.DecidedByName, ExitGateName: r.ExitGateName, ReturnGateName: r.ReturnGateName,
		}
		out.CanDecide = decides && out.Status == waiting
		out.CanCancel = decides && out.Status == approved
		return notification.Seen(ctx, q, p.UserID, notification.SubjectMaterial, id)
	})
	return out, err
}

type NewMaterialPass struct {
	// UnitID is null for things of the society.
	UnitID       *uuid.UUID  `json:"unit_id"`
	Items        string      `json:"items"`
	CarrierName  string      `json:"carrier_name"`
	Registration *string     `json:"registration"`
	LeavesOn     pgtype.Date `json:"leaves_on"`
	BackBy       pgtype.Date `json:"back_by"`
}

func (in *NewMaterialPass) check(today pgtype.Date) error {
	in.Items, in.CarrierName, in.Registration = strings.TrimSpace(in.Items), strings.TrimSpace(in.CarrierName), plate(in.Registration)
	var v validate.Validator
	v.Text("items", in.Items, 1000)
	v.Text("carrier_name", in.CarrierName, 120)
	v.Optional("registration", in.Registration, 20)
	v.Date("leaves_on", in.LeavesOn)
	if err := v.Err(); err != nil {
		return err
	}
	v.Check(!in.LeavesOn.Time.Before(today.Time), "leaves_on", "Choose today or a later day.")
	v.Check(in.LeavesOn.Time.Before(today.Time.AddDate(0, 0, 31)), "leaves_on", "Choose a day in the next 30 days.")
	if in.BackBy.Valid {
		v.Date("back_by", in.BackBy)
		v.Check(!in.BackBy.Time.Before(in.LeavesOn.Time), "back_by", "Choose a day that is not before they leave.")
	}
	return v.Err()
}

// CreateMaterialPass is for whoever decides about the things, so it is approved at once.
func (s *Service) CreateMaterialPass(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewMaterialPass, key string) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		row := dbgen.CreateMaterialPassParams{TenantID: society.TenantID, SocietyID: societyID, UnitID: in.UnitID, Status: approved, CreatedBy: p.UserID, DecidedBy: &p.UserID}
		if in.UnitID == nil {
			if err := p.Require(authorization.MaterialApprove, tenancy.At(society)); err != nil {
				return err
			}
		} else {
			u, people, err := forUnit(ctx, q, p, *in.UnitID, authorization.MaterialApprove)
			if err != nil {
				return err
			}
			if u.SocietyID != societyID {
				return apperr.NotFound("unit")
			}
			if !slices.Contains(people.logins(), p.UserID) {
				return apperr.Conflict("NOT_YOURS", "Only the household can let its own things leave.")
			}
			row.HouseholdSince = people.since()
		}
		id, err = createMaterial(ctx, q, p, row, in, key, func(uuid.UUID) error { return nil })
		return err
	})
	return id, err
}

func createMaterial(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, row dbgen.CreateMaterialPassParams, in NewMaterialPass, key string, then func(uuid.UUID) error) (uuid.UUID, error) {
	today, err := q.SocietyToday(ctx, row.SocietyID)
	if err != nil {
		return uuid.Nil, err
	}
	if err := in.check(today); err != nil {
		return uuid.Nil, err
	}
	row.Items, row.CarrierName, row.Registration, row.LeavesOn, row.BackBy = in.Items, in.CarrierName, in.Registration, in.LeavesOn, in.BackBy
	return idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: "security.material.create", TenantID: &p.TenantID, ActorID: p.UserID, Input: []any{row.SocietyID, in}},
		func() (uuid.UUID, error) {
			id, err := q.CreateMaterialPass(ctx, row)
			if err == nil {
				err = then(id)
			}
			if err != nil {
				return id, err
			}
			return id, record(ctx, q, p, "security.material.create", "material_pass", row.SocietyID, id, map[string]any{"unit_id": row.UnitID, "status": row.Status, "gate_id": row.AskedGateID})
		})
}

func (s *Service) ApproveMaterial(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.decideMaterial(ctx, p, id, waiting, approved)
}

func (s *Service) DenyMaterial(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.decideMaterial(ctx, p, id, waiting, denied)
}

func (s *Service) CancelMaterial(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.decideMaterial(ctx, p, id, approved, "cancelled")
}

func (s *Service) decideMaterial(ctx context.Context, p *authorization.Principal, id uuid.UUID, from, to string) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, decides, err := loadMaterial(ctx, q, p, id)
		if err != nil {
			return err
		}
		if !decides {
			return apperr.Forbidden(authorization.MaterialApprove)
		}
		m, err := q.LockMaterialPass(ctx, id)
		if err != nil {
			return err
		}
		if m.Status != from {
			return errClosed
		}
		if from == waiting {
			err = q.DecideMaterialPass(ctx, dbgen.DecideMaterialPassParams{Status: to, DecidedBy: p.UserID, ID: id})
		} else {
			err = q.CancelMaterialPass(ctx, id)
		}
		if err != nil {
			return err
		}
		return record(ctx, q, p, "security.material."+to, "material_pass", r.SocietyID, id, map[string]any{})
	})
}

// MaterialAtGate lists what may leave today, what waits for an answer, and what has to come back.
func (s *Service) MaterialAtGate(ctx context.Context, p *authorization.Principal, gateID uuid.UUID) (out []MaterialPass, err error) {
	err = s.atTheGate(ctx, p, gateID, authorization.MaterialRecord, func(q *dbgen.Queries, g dbgen.SecurityGate) error {
		today, err := q.SocietyToday(ctx, g.SocietyID)
		if err != nil {
			return err
		}
		rows, err := q.ListMaterialAtGate(ctx, dbgen.ListMaterialAtGateParams{SocietyID: g.SocietyID, Today: today})
		out = httpx.Convert(rows, func(r dbgen.ListMaterialAtGateRow) MaterialPass {
			return materialPass(dbgen.ListMaterialPassesRow(r), today)
		})
		return err
	})
	return out, err
}

type MaterialQuestion struct {
	UnitID       *uuid.UUID `json:"unit_id"`
	Items        string     `json:"items"`
	CarrierName  string     `json:"carrier_name"`
	Registration *string    `json:"registration"`
}

// AskAboutMaterial is for things that somebody wants to take out without a pass. The household is asked about its
// own, and the office about those of the society.
func (s *Service) AskAboutMaterial(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, in MaterialQuestion, key string) (id uuid.UUID, err error) {
	err = s.atAGate(ctx, p, gateID, authorization.MaterialRecord, func(q *dbgen.Queries, g dbgen.SecurityGate) error {
		row := dbgen.CreateMaterialPassParams{TenantID: g.TenantID, SocietyID: g.SocietyID, UnitID: in.UnitID, Status: waiting, CreatedBy: p.UserID, AskedGateID: &g.ID}
		a := notification.Announcement{
			SocietyID: g.SocietyID, Topic: notification.Gate, Title: "Somebody wants to take things of the society out at the gate",
			SubjectType: notification.SubjectMaterial, Urgent: true, Except: p.UserID, Permission: authorization.MaterialApprove,
		}
		var people household
		if in.UnitID != nil {
			var err error
			if people, err = s.unitOf(ctx, q, g, *in.UnitID); err != nil {
				return err
			}
			if len(people) == 0 {
				return apperr.Conflict("NOBODY_THERE", "Nobody is recorded for this unit, so there is no one to ask.")
			}
			row.HouseholdSince, a.Title, a.Permission = people.since(), "Somebody wants to take your things out at the gate", ""
		}
		today, err := q.SocietyToday(ctx, g.SocietyID)
		if err != nil {
			return err
		}
		id, err = createMaterial(ctx, q, p, row, NewMaterialPass{in.UnitID, in.Items, in.CarrierName, in.Registration, today, pgtype.Date{}}, key, func(id uuid.UUID) error {
			a.SubjectID, a.Path = id, "/material/"+id.String()
			if in.UnitID != nil {
				return tell(ctx, q, a, g.TenantID, people.logins())
			}
			return notification.Announce(ctx, q, g.TenantID, a)
		})
		return err
	})
	return id, err
}

type MaterialRef struct {
	MaterialPassID uuid.UUID `json:"material_pass_id"`
}

// moveMaterial locks a pass of the gate's society.
func (s *Service) moveMaterial(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, in MaterialRef, word string, fn func(*dbgen.Queries, dbgen.SecurityGate, dbgen.SecurityMaterialPass) error) error {
	return s.atAGate(ctx, p, gateID, authorization.MaterialRecord, func(q *dbgen.Queries, g dbgen.SecurityGate) error {
		m, err := q.LockMaterialPass(ctx, in.MaterialPassID)
		if database.IsNoRows(err) || err == nil && m.SocietyID != g.SocietyID {
			return apperr.Invalid(apperr.Detail{Field: "material_pass_id", Message: "Choose a pass from the list."})
		}
		if err != nil {
			return err
		}
		if err := fn(q, g, m); err != nil {
			return err
		}
		return record(ctx, q, p, "security.material."+word, "material_pass", g.SocietyID, m.ID, map[string]any{"gate_id": g.ID})
	})
}

func (s *Service) MaterialLeaves(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, in MaterialRef) error {
	return s.moveMaterial(ctx, p, gateID, in, materialGone, func(q *dbgen.Queries, g dbgen.SecurityGate, m dbgen.SecurityMaterialPass) error {
		r, err := q.GetMaterialPass(ctx, m.ID)
		if err != nil {
			return err
		}
		today, err := q.SocietyToday(ctx, g.SocietyID)
		if err != nil {
			return err
		}
		switch {
		case m.Status == waiting:
			return apperr.Conflict("STILL_WAITING", "Nobody has said yes yet.")
		case m.Status == denied:
			return apperr.Conflict("MATERIAL_DENIED", "The answer was no. These things stay here.")
		case m.Status != approved || !r.HouseholdHere:
			return errClosed
		case !m.LeavesOn.Time.Equal(today.Time):
			return apperr.Conflict("PASS_NOT_NOW", "This pass is for "+m.LeavesOn.Time.Format("2 January")+".")
		}
		if err := q.MaterialLeaves(ctx, dbgen.MaterialLeavesParams{GateID: g.ID, LeftBy: p.UserID, ID: m.ID}); err != nil || m.UnitID == nil {
			return err
		}
		people, err := hosts(ctx, q, *m.UnitID)
		if err != nil {
			return err
		}
		return tell(ctx, q, notification.Announcement{
			SocietyID: g.SocietyID, Title: "Your things have left through " + g.Name, Path: "/material/" + m.ID.String(),
			SubjectType: "material_pass", SubjectID: m.ID, Except: p.UserID,
		}, g.TenantID, people.logins())
	})
}

func (s *Service) MaterialReturns(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, in MaterialRef) error {
	return s.moveMaterial(ctx, p, gateID, in, materialBack, func(q *dbgen.Queries, g dbgen.SecurityGate, m dbgen.SecurityMaterialPass) error {
		if m.Status != materialGone {
			return errClosed
		}
		return q.MaterialIsBack(ctx, dbgen.MaterialIsBackParams{GateID: g.ID, NotedBy: p.UserID, ID: m.ID})
	})
}
