package security

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

const gateActive = "active"

type Gate struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Status  string    `json:"status"`
	Version int32     `json:"version"`
	// BuildingID is set for a desk at the door of a building. Visitors came through a gate before.
	BuildingID   *uuid.UUID `json:"building_id"`
	BuildingName *string    `json:"building_name"`
	// VisitorsAsk is true when a code hangs at the gate with which visitors ask a home by themselves.
	VisitorsAsk bool `json:"visitors_ask"`
}

func gate(g dbgen.ListGatesRow) Gate {
	return Gate{g.ID, g.Name, g.Status, g.Version, g.BuildingID, g.BuildingName, g.AskHash != nil}
}

func (s *Service) Gates(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []Gate, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := inSociety(ctx, q, p, societyID, authorization.GateView); err != nil {
			return err
		}
		rows, err := q.ListGates(ctx, societyID)
		out = httpx.Convert(rows, gate)
		return err
	})
	return out, err
}

type NewGate struct {
	Name       string     `json:"name"`
	BuildingID *uuid.UUID `json:"building_id"`
}

// inBuilding checks the building of a desk.
func inBuilding(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID, id *uuid.UUID) error {
	if id == nil {
		return nil
	}
	b, err := q.GetBuilding(ctx, *id)
	if database.IsNoRows(err) || err == nil && b.SocietyID != societyID {
		return apperr.Invalid(apperr.Detail{Field: "building_id", Message: "Choose a building of this society."})
	}
	return err
}

func errGateName() error {
	return apperr.Invalid(apperr.Detail{Field: "name", Message: "Another gate already has this name."})
}

func (s *Service) AddGate(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewGate) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := inSociety(ctx, q, p, societyID, authorization.GateManage)
		if err != nil {
			return err
		}
		in.Name = strings.TrimSpace(in.Name)
		var v validate.Validator
		v.Text("name", in.Name, 60)
		if err := v.Err(); err != nil {
			return err
		}
		if err := inBuilding(ctx, q, societyID, in.BuildingID); err != nil {
			return err
		}
		id, err = q.CreateGate(ctx, dbgen.CreateGateParams{TenantID: society.TenantID, SocietyID: societyID, Name: in.Name, BuildingID: in.BuildingID})
		if database.Violated(err) == "gates_one_per_name" {
			return errGateName()
		}
		if err != nil {
			return err
		}
		return record(ctx, q, p, "security.gate.create", "gate", societyID, id, map[string]any{"name": in.Name})
	})
	return id, err
}

type GateChange struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Version int32  `json:"version"`
	// BuildingID makes it the desk of a building. Without one it is an ordinary gate.
	BuildingID *uuid.UUID `json:"building_id"`
}

func (s *Service) UpdateGate(ctx context.Context, p *authorization.Principal, id uuid.UUID, in GateChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		g, err := loadGate(ctx, q, p, id, authorization.GateManage)
		if err != nil {
			return err
		}
		in.Name = strings.TrimSpace(in.Name)
		var v validate.Validator
		v.Text("name", in.Name, 60)
		v.OneOf("status", in.Status, gateActive, "closed")
		if err := v.Err(); err != nil {
			return err
		}
		if err := inBuilding(ctx, q, g.SocietyID, in.BuildingID); err != nil {
			return err
		}
		if in.Status != gateActive || deref(in.BuildingID) != deref(g.BuildingID) {
			// Shifts start under the same lock.
			if _, err := q.LockGate(ctx, id); err != nil {
				return err
			}
			if n, err := q.CountOpenShifts(ctx, id); err != nil {
				return err
			} else if n > 0 {
				return apperr.Conflict("ON_SHIFT", "Someone is on shift at this gate. End the shift first.")
			}
		}
		n, err := q.UpdateGate(ctx, dbgen.UpdateGateParams{Name: in.Name, Status: in.Status, BuildingID: in.BuildingID, ID: id, Version: in.Version})
		if database.Violated(err) == "gates_one_per_name" {
			return errGateName()
		}
		if err != nil {
			return err
		}
		if n == 0 {
			return apperr.StaleVersion()
		}
		return record(ctx, q, p, "security.gate.update", "gate", g.SocietyID, id, map[string]any{"name": in.Name, "status": in.Status})
	})
}

func atGate(g dbgen.SecurityGate) authorization.Resource {
	return authorization.Resource{ID: g.ID, TenantID: g.TenantID, SocietyID: g.SocietyID, GateID: g.ID}
}

// loadGate hides a gate from guards who work at another one.
func loadGate(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.SecurityGate, error) {
	g, err := q.GetGate(ctx, id)
	if database.IsNoRows(err) || err == nil && outside(p, g.TenantID, g.SocietyID) {
		return g, apperr.NotFound("gate")
	}
	if err != nil {
		return g, err
	}
	return g, hide(p, p.Require(permission, atGate(g)), authorization.GateView, atGate(g), "gate")
}

// OnDuty is for work at a gate that belongs to another package: its guard has to be on shift there.
func OnDuty(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.SecurityGate, error) {
	g, _, err := onDuty(ctx, q, p, id, permission)
	return g, err
}

// onDuty is loadGate for work at the gate, which needs a shift there. That keeps every entry tied to
// someone who was in charge of the gate at the time.
func onDuty(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.SecurityGate, dbgen.GetOpenShiftRow, error) {
	g, err := loadGate(ctx, q, p, id, permission)
	if err != nil {
		return g, dbgen.GetOpenShiftRow{}, err
	}
	sh, err := q.GetOpenShift(ctx, dbgen.GetOpenShiftParams{SocietyID: g.SocietyID, UserID: p.UserID})
	if database.IsNoRows(err) || err == nil && sh.GateID != id {
		return g, sh, apperr.Conflict("NO_SHIFT", "Start your shift at this gate first.")
	}
	return g, sh, err
}

type Handover struct {
	Note *string   `json:"note"`
	By   string    `json:"by"`
	At   time.Time `json:"at"`
}

type OpenShift struct {
	ID        uuid.UUID `json:"id"`
	GateID    uuid.UUID `json:"gate_id"`
	GateName  string    `json:"gate_name"`
	StartedAt time.Time `json:"started_at"`
	// BuildingID is set at the desk of a building.
	BuildingID *uuid.UUID `json:"building_id"`
	// Handover is what the guard before them left, or null at a new gate.
	Handover *Handover `json:"handover"`
}

// MyShift is where someone works now, or could.
type MyShift struct {
	Shift *OpenShift `json:"shift"`
	Gates []Gate     `json:"gates"`
}

func (s *Service) MyShift(ctx context.Context, p *authorization.Principal) (out MyShift, err error) {
	if p.SocietyID == uuid.Nil {
		return out, apperr.Conflict("NO_SOCIETY", "Choose a society first.")
	}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		rows, err := q.ListGates(ctx, p.SocietyID)
		if err != nil {
			return err
		}
		out.Gates = []Gate{}
		for _, g := range rows {
			if g.Status == gateActive && p.Holds(authorization.EntryRecord, atGate(dbgen.SecurityGate{ID: g.ID, TenantID: g.TenantID, SocietyID: g.SocietyID})) {
				out.Gates = append(out.Gates, gate(g))
			}
		}
		sh, err := q.GetOpenShift(ctx, dbgen.GetOpenShiftParams{SocietyID: p.SocietyID, UserID: p.UserID})
		if database.IsNoRows(err) {
			return nil
		}
		if err != nil {
			return err
		}
		out.Shift = &OpenShift{ID: sh.ID, GateID: sh.GateID, GateName: sh.GateName, StartedAt: sh.StartedAt, BuildingID: sh.BuildingID}
		last, err := q.LastHandover(ctx, sh.GateID)
		if database.IsNoRows(err) {
			return nil
		}
		if err == nil {
			out.Shift.Handover = &Handover{last.HandoverNote, last.DisplayName, *last.EndedAt}
		}
		return err
	})
	return out, err
}

func (s *Service) StartShift(ctx context.Context, p *authorization.Principal, gateID uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		g, err := loadGate(ctx, q, p, gateID, authorization.EntryRecord)
		if err != nil {
			return err
		}
		if g, err = q.LockGate(ctx, gateID); err != nil {
			return err
		}
		if g.Status != gateActive {
			return apperr.Conflict("GATE_CLOSED", "This gate is closed.")
		}
		sh, err := q.StartShift(ctx, dbgen.StartShiftParams{TenantID: g.TenantID, SocietyID: g.SocietyID, GateID: g.ID, UserID: p.UserID})
		if database.Violated(err) == "shifts_one_open" {
			return apperr.Conflict("ON_SHIFT", "You are already on shift. End that shift first.")
		}
		if err != nil {
			return err
		}
		return record(ctx, q, p, "security.shift.start", "shift", g.SocietyID, sh.ID, map[string]any{"gate_id": g.ID})
	})
}

type ShiftEnd struct {
	HandoverNote *string `json:"handover_note"`
}

func (s *Service) EndMyShift(ctx context.Context, p *authorization.Principal, in ShiftEnd) error {
	if p.SocietyID == uuid.Nil {
		return apperr.Conflict("NO_SOCIETY", "Choose a society first.")
	}
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		in.HandoverNote = validate.Clean(in.HandoverNote)
		var v validate.Validator
		v.Optional("handover_note", in.HandoverNote, 1000)
		if err := v.Err(); err != nil {
			return err
		}
		sh, err := q.GetOpenShift(ctx, dbgen.GetOpenShiftParams{SocietyID: p.SocietyID, UserID: p.UserID})
		if database.IsNoRows(err) {
			return apperr.Conflict("NO_SHIFT", "You are not on shift.")
		}
		if err != nil {
			return err
		}
		return endShift(ctx, q, p, sh.ID, sh.SocietyID, in.HandoverNote)
	})
}

// EndShift ends a shift that someone else forgot to end.
func (s *Service) EndShift(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		sh, err := q.GetShift(ctx, id)
		if database.IsNoRows(err) || err == nil && outside(p, sh.TenantID, sh.SocietyID) {
			return apperr.NotFound("shift")
		}
		if err != nil {
			return err
		}
		at := authorization.Resource{ID: id, TenantID: sh.TenantID, SocietyID: sh.SocietyID, GateID: sh.GateID}
		if err := p.Require(authorization.ShiftManage, at); err != nil {
			return hide(p, err, authorization.ShiftView, at, "shift")
		}
		return endShift(ctx, q, p, id, sh.SocietyID, nil)
	})
}

func endShift(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id, societyID uuid.UUID, note *string) error {
	n, err := q.EndShift(ctx, dbgen.EndShiftParams{EndedBy: &p.UserID, HandoverNote: note, ID: id})
	if err != nil || n == 0 {
		return err
	}
	sh, err := q.GetShift(ctx, id)
	if err != nil {
		return err
	}
	// A round does not outlast the shift.
	open, err := q.GetOpenPatrolRound(ctx, dbgen.GetOpenPatrolRoundParams{SocietyID: societyID, GuardID: sh.UserID})
	if err == nil {
		err = finishRound(ctx, q, p, open, nil)
	}
	if err != nil && !database.IsNoRows(err) {
		return err
	}
	return record(ctx, q, p, "security.shift.end", "shift", societyID, id, map[string]any{})
}

type Shift struct {
	ID           uuid.UUID  `json:"id"`
	GateName     string     `json:"gate_name"`
	GuardName    string     `json:"guard_name"`
	StartedAt    time.Time  `json:"started_at"`
	EndedAt      *time.Time `json:"ended_at"`
	HandoverNote *string    `json:"handover_note"`
}

func (s *Service) Shifts(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[Shift], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := inSociety(ctx, q, p, societyID, authorization.ShiftView); err != nil {
			return err
		}
		rows, err := q.ListShifts(ctx, dbgen.ListShiftsParams{SocietyID: societyID, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListShiftsRow) (time.Time, uuid.UUID) { return r.StartedAt, r.ID },
			func(r dbgen.ListShiftsRow) Shift {
				return Shift{r.ID, r.GateName, r.DisplayName, r.StartedAt, r.EndedAt, r.HandoverNote}
			})
		return err
	})
	return page, err
}

// GateUnit is what a guard sees of the people who live here: their names and their unit, nothing else.
type GateUnit struct {
	ID           uuid.UUID `json:"id"`
	Code         string    `json:"code"`
	BuildingName string    `json:"building_name"`
	HostNames    string    `json:"host_names"`
}

func (s *Service) getGateUnits(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "gateId", "gate")
	if err != nil {
		return err
	}
	out, err := s.GateUnits(r.Context(), authorization.FromContext(r.Context()), id, r.URL.Query().Get("search"))
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusOK, out)
}

// GateUnits finds at most 20 units by a part of their number or of a name. There is no way to list all.
func (s *Service) GateUnits(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, search string) (out []GateUnit, err error) {
	out = []GateUnit{}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		g, _, err := onDuty(ctx, q, p, gateID, authorization.EntryRecord)
		if search = strings.TrimSpace(search); err != nil || search == "" {
			return err
		}
		rows, err := q.FindGateUnits(ctx, dbgen.FindGateUnitsParams{SocietyID: g.SocietyID, Search: search})
		out = httpx.Convert(rows, func(u dbgen.FindGateUnitsRow) GateUnit {
			return GateUnit{u.ID, u.Code, u.BuildingName, u.HostNames}
		})
		return err
	})
	return out, err
}
