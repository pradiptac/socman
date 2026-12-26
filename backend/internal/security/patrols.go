package security

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// maxPoints is per patrol.
const maxPoints = 50

type PatrolRouteItem struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	DueMinutes []int16   `json:"due_minutes"`
	Status     string    `json:"status"`
	PointCount int64     `json:"point_count"`
	Version    int32     `json:"version"`
}

func patrolRouteItem(r dbgen.ListPatrolRoutesRow) PatrolRouteItem {
	return PatrolRouteItem{r.ID, r.Name, r.DueMinutes, r.Status, r.PointCount, r.Version}
}

func (s *Service) PatrolRoutes(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []PatrolRouteItem, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := inSociety(ctx, q, p, societyID, authorization.PatrolView); err != nil {
			return err
		}
		rows, err := q.ListPatrolRoutes(ctx, dbgen.ListPatrolRoutesParams{SocietyID: societyID, ClosedToo: true})
		out = httpx.Convert(rows, patrolRouteItem)
		return err
	})
	return out, err
}

type NewPatrolRoute struct {
	Name string `json:"name"`
	// DueMinutes are the times of day at which a round is due, in minutes after midnight.
	DueMinutes []int16 `json:"due_minutes"`
}

func (in *NewPatrolRoute) check(v *validate.Validator) {
	in.Name = strings.TrimSpace(in.Name)
	v.Text("name", in.Name, 60)
	slices.Sort(in.DueMinutes)
	in.DueMinutes = slices.Compact(in.DueMinutes)
	if in.DueMinutes == nil {
		in.DueMinutes = []int16{}
	}
	v.Check(len(in.DueMinutes) <= 24, "due_minutes", "Choose at most 24 times.")
	v.Check(!slices.ContainsFunc(in.DueMinutes, func(m int16) bool { return m < 0 || m >= 24*60 }), "due_minutes", "Choose a time.")
}

func errRouteName(err error) error {
	if database.Violated(err) == "patrol_routes_one_per_name" {
		return apperr.Invalid(apperr.Detail{Field: "name", Message: "Another patrol already has this name."})
	}
	return err
}

func (s *Service) AddPatrolRoute(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewPatrolRoute) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := inSociety(ctx, q, p, societyID, authorization.PatrolManage)
		if err != nil {
			return err
		}
		var v validate.Validator
		in.check(&v)
		if err := v.Err(); err != nil {
			return err
		}
		if id, err = q.AddPatrolRoute(ctx, dbgen.AddPatrolRouteParams{TenantID: society.TenantID, SocietyID: societyID, Name: in.Name, DueMinutes: in.DueMinutes, CreatedBy: p.UserID}); err != nil {
			return errRouteName(err)
		}
		return record(ctx, q, p, "security.patrol_route.create", "patrol_route", societyID, id, map[string]any{"name": in.Name})
	})
	return id, err
}

func loadRoute(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.SecurityPatrolRoute, error) {
	r, err := q.GetPatrolRoute(ctx, id)
	if database.IsNoRows(err) || err == nil && outside(p, r.TenantID, r.SocietyID) {
		return r, apperr.NotFound("patrol")
	}
	if err != nil {
		return r, err
	}
	at := authorization.Resource{ID: id, TenantID: r.TenantID, SocietyID: r.SocietyID}
	return r, hide(p, p.Require(permission, at), authorization.PatrolView, at, "patrol")
}

type PatrolPoint struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type PatrolRoute struct {
	PatrolRouteItem
	Points []PatrolPoint `json:"points"`
}

func (s *Service) PatrolRoute(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out PatrolRoute, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := loadRoute(ctx, q, p, id, authorization.PatrolView)
		if err != nil {
			return err
		}
		points, err := q.ListPatrolPoints(ctx, id)
		out.PatrolRouteItem = PatrolRouteItem{r.ID, r.Name, r.DueMinutes, r.Status, int64(len(points)), r.Version}
		out.Points = httpx.Convert(points, func(pt dbgen.SecurityPatrolPoint) PatrolPoint { return PatrolPoint{pt.ID, pt.Name} })
		return err
	})
	return out, err
}

type PatrolRouteChange struct {
	NewPatrolRoute
	Status  string `json:"status"`
	Version int32  `json:"version"`
}

func (s *Service) UpdatePatrolRoute(ctx context.Context, p *authorization.Principal, id uuid.UUID, in PatrolRouteChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := loadRoute(ctx, q, p, id, authorization.PatrolManage)
		if err != nil {
			return err
		}
		var v validate.Validator
		in.check(&v)
		v.OneOf("status", in.Status, "active", "closed")
		if err := v.Err(); err != nil {
			return err
		}
		n, err := q.UpdatePatrolRoute(ctx, dbgen.UpdatePatrolRouteParams{Name: in.Name, DueMinutes: in.DueMinutes, Status: in.Status, ID: id, Version: in.Version})
		if err != nil {
			return errRouteName(err)
		}
		if n == 0 {
			return apperr.StaleVersion()
		}
		return record(ctx, q, p, "security.patrol_route.update", "patrol_route", r.SocietyID, id, map[string]any{"name": in.Name, "status": in.Status})
	})
}

type NewPatrolPoint struct {
	Name string `json:"name"`
}

// PatrolCode is what the printed QR code of a point holds. It is only told once.
type PatrolCode struct {
	ID    uuid.UUID `json:"id"`
	Token string    `json:"token"`
}

func (s *Service) AddPatrolPoint(ctx context.Context, p *authorization.Principal, routeID uuid.UUID, in NewPatrolPoint) (out PatrolCode, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := loadRoute(ctx, q, p, routeID, authorization.PatrolManage)
		if err != nil {
			return err
		}
		in.Name = strings.TrimSpace(in.Name)
		var v validate.Validator
		v.Text("name", in.Name, 60)
		if err := v.Err(); err != nil {
			return err
		}
		if _, err := q.LockPatrolRoute(ctx, routeID); err != nil {
			return err
		}
		if there, err := q.ListPatrolPoints(ctx, routeID); err != nil {
			return err
		} else if len(there) >= maxPoints {
			return apperr.Conflict("TOO_MANY", fmt.Sprintf("A patrol can have at most %d points.", maxPoints))
		}
		token, hash := secure.NewToken()
		out.Token = token
		if out.ID, err = q.AddPatrolPoint(ctx, dbgen.AddPatrolPointParams{TenantID: r.TenantID, SocietyID: r.SocietyID, RouteID: routeID, Name: in.Name, TokenHash: hash}); err != nil {
			return err
		}
		return record(ctx, q, p, "security.patrol_point.create", "patrol_point", r.SocietyID, out.ID, map[string]any{"route_id": routeID, "name": in.Name})
	})
	return out, err
}

func (s *Service) changePoint(ctx context.Context, p *authorization.Principal, id uuid.UUID, action string, fn func(*dbgen.Queries) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		pt, err := q.GetPatrolPoint(ctx, id)
		if database.IsNoRows(err) || err == nil && outside(p, pt.TenantID, pt.SocietyID) {
			return apperr.NotFound("point")
		}
		if err != nil {
			return err
		}
		at := authorization.Resource{ID: id, TenantID: pt.TenantID, SocietyID: pt.SocietyID}
		if err := p.Require(authorization.PatrolManage, at); err != nil {
			return hide(p, err, authorization.PatrolView, at, "point")
		}
		if err := fn(q); err != nil {
			return err
		}
		return record(ctx, q, p, action, "patrol_point", pt.SocietyID, id, map[string]any{"route_id": pt.RouteID})
	})
}

// RenewPatrolCode is for a code that was lost or copied. The printed one stops working.
func (s *Service) RenewPatrolCode(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out PatrolCode, err error) {
	err = s.changePoint(ctx, p, id, "security.patrol_point.renew_code", func(q *dbgen.Queries) error {
		token, hash := secure.NewToken()
		out = PatrolCode{id, token}
		return q.SetPatrolPointCode(ctx, dbgen.SetPatrolPointCodeParams{TokenHash: hash, ID: id})
	})
	if err != nil {
		return PatrolCode{}, err
	}
	return out, nil
}

func (s *Service) RemovePatrolPoint(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changePoint(ctx, p, id, "security.patrol_point.remove", func(q *dbgen.Queries) error { return q.RemovePatrolPoint(ctx, id) })
}

type PatrolRoundItem struct {
	ID        uuid.UUID  `json:"id"`
	RouteName string     `json:"route_name"`
	GuardName string     `json:"guard_name"`
	StartedAt time.Time  `json:"started_at"`
	EndedAt   *time.Time `json:"ended_at"`
	// Points is null while the round goes on.
	Points  *int16  `json:"points"`
	Scanned int64   `json:"scanned"`
	Note    *string `json:"note"`
}

func (s *Service) PatrolRounds(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[PatrolRoundItem], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := inSociety(ctx, q, p, societyID, authorization.PatrolView); err != nil {
			return err
		}
		rows, err := q.ListPatrolRounds(ctx, dbgen.ListPatrolRoundsParams{SocietyID: societyID, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListPatrolRoundsRow) (time.Time, uuid.UUID) { return r.StartedAt, r.ID },
			func(r dbgen.ListPatrolRoundsRow) PatrolRoundItem {
				return PatrolRoundItem{r.ID, r.RouteName, r.GuardName, r.StartedAt, r.EndedAt, r.Points, r.Scanned, r.Note}
			})
		return err
	})
	return page, err
}

// PatrolMiss is a round that was due and that nobody began.
type PatrolMiss struct {
	ID        uuid.UUID `json:"id"`
	RouteName string    `json:"route_name"`
	DueAt     time.Time `json:"due_at"`
}

// PatrolMisses are those of the last 14 days.
func (s *Service) PatrolMisses(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []PatrolMiss, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := inSociety(ctx, q, p, societyID, authorization.PatrolView); err != nil {
			return err
		}
		rows, err := q.ListPatrolMisses(ctx, societyID)
		out = httpx.Convert(rows, func(m dbgen.ListPatrolMissesRow) PatrolMiss { return PatrolMiss{m.ID, m.RouteName, m.DueAt} })
		return err
	})
	return out, err
}

type RoundPoint struct {
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"`
	ScannedAt *time.Time `json:"scanned_at"`
}

type PatrolRound struct {
	ID        uuid.UUID    `json:"id"`
	RouteName string       `json:"route_name"`
	GuardName string       `json:"guard_name"`
	GateName  string       `json:"gate_name"`
	StartedAt time.Time    `json:"started_at"`
	EndedAt   *time.Time   `json:"ended_at"`
	Note      *string      `json:"note"`
	Points    []RoundPoint `json:"points"`
}

func roundOf(ctx context.Context, q *dbgen.Queries, r dbgen.GetPatrolRoundRow) (PatrolRound, error) {
	points, err := q.ListRoundPoints(ctx, dbgen.ListRoundPointsParams{RoundID: r.ID, RouteID: r.RouteID})
	return PatrolRound{
		r.ID, r.RouteName, r.GuardName, r.GateName, r.StartedAt, r.EndedAt, r.Note,
		httpx.Convert(points, func(pt dbgen.ListRoundPointsRow) RoundPoint { return RoundPoint(pt) }),
	}, err
}

func (s *Service) PatrolRound(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out PatrolRound, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := q.GetPatrolRound(ctx, id)
		if database.IsNoRows(err) || err == nil && outside(p, r.TenantID, r.SocietyID) {
			return apperr.NotFound("round")
		}
		if err != nil {
			return err
		}
		if err := p.Require(authorization.PatrolView, authorization.Resource{ID: id, TenantID: r.TenantID, SocietyID: r.SocietyID}); err != nil {
			return apperr.NotFound("round")
		}
		out, err = roundOf(ctx, q, r)
		return err
	})
	return out, err
}

// GatePatrols is what a guard on shift can walk, and the round they are on.
type GatePatrols struct {
	Routes []PatrolRouteItem `json:"routes"`
	Round  *PatrolRound      `json:"round"`
}

func (s *Service) GatePatrols(ctx context.Context, p *authorization.Principal, gateID uuid.UUID) (out GatePatrols, err error) {
	err = s.atTheGate(ctx, p, gateID, authorization.PatrolWalk, func(q *dbgen.Queries, g dbgen.SecurityGate) error {
		rows, err := q.ListPatrolRoutes(ctx, dbgen.ListPatrolRoutesParams{SocietyID: g.SocietyID})
		if err != nil {
			return err
		}
		rows = slices.DeleteFunc(rows, func(r dbgen.ListPatrolRoutesRow) bool { return r.PointCount == 0 })
		out.Routes = httpx.Convert(rows, patrolRouteItem)
		r, err := myRound(ctx, q, p, g)
		if err != nil || r == nil {
			return err
		}
		round, err := roundOf(ctx, q, *r)
		out.Round = &round
		return err
	})
	return out, err
}

// myRound is the open one of the caller, or nil.
func myRound(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, g dbgen.SecurityGate) (*dbgen.GetPatrolRoundRow, error) {
	id, err := q.GetOpenPatrolRound(ctx, dbgen.GetOpenPatrolRoundParams{SocietyID: g.SocietyID, GuardID: p.UserID})
	if database.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r, err := q.GetPatrolRound(ctx, id)
	return &r, err
}

type PatrolStart struct {
	PatrolRouteID uuid.UUID `json:"patrol_route_id"`
}

func (s *Service) StartPatrol(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, in PatrolStart) (id uuid.UUID, err error) {
	err = s.atTheGate(ctx, p, gateID, authorization.PatrolWalk, func(q *dbgen.Queries, g dbgen.SecurityGate) error {
		r, err := q.GetPatrolRoute(ctx, in.PatrolRouteID)
		if err != nil && !database.IsNoRows(err) {
			return err
		}
		if err != nil || r.SocietyID != g.SocietyID || r.Status != "active" {
			return apperr.Invalid(apperr.Detail{Field: "patrol_route_id", Message: "Choose a patrol from the list."})
		}
		id, err = q.StartPatrolRound(ctx, dbgen.StartPatrolRoundParams{TenantID: g.TenantID, SocietyID: g.SocietyID, RouteID: r.ID, GateID: g.ID, GuardID: p.UserID})
		if database.Violated(err) == "patrol_rounds_one_open" {
			return apperr.Conflict("ON_PATROL", "You are on a round already. End it first.")
		}
		if err != nil {
			return err
		}
		return record(ctx, q, p, "security.patrol.start", "patrol_round", g.SocietyID, id, map[string]any{"route_id": r.ID, "gate_id": g.ID})
	})
	return id, err
}

type PatrolScan struct {
	Token string `json:"token"`
}

var errNoRound = apperr.Conflict("NO_PATROL", "Start a patrol first.")

// ScanPoint records that the guard stood at a point, at the time of the server. It keeps no location.
func (s *Service) ScanPoint(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, in PatrolScan) (out PatrolRound, err error) {
	err = s.atTheGate(ctx, p, gateID, authorization.PatrolWalk, func(q *dbgen.Queries, g dbgen.SecurityGate) error {
		r, err := myRound(ctx, q, p, g)
		if err != nil {
			return err
		}
		if r == nil {
			return errNoRound
		}
		pt, err := q.FindPatrolPoint(ctx, dbgen.FindPatrolPointParams{TokenHash: secure.HashToken(strings.TrimSpace(in.Token)), SocietyID: g.SocietyID})
		if database.IsNoRows(err) {
			return apperr.Conflict("POINT_UNKNOWN", "This is not the code of a point here. It may have been replaced by a new one.")
		}
		if err != nil {
			return err
		}
		if pt.RouteID != r.RouteID {
			return apperr.Conflict("OTHER_PATROL", "This point belongs to another patrol.")
		}
		if _, err := q.LockPatrolRound(ctx, r.ID); err != nil {
			return err
		}
		n, err := q.ScanPatrolPoint(ctx, dbgen.ScanPatrolPointParams{RoundID: r.ID, PointID: pt.ID, TenantID: g.TenantID, SocietyID: g.SocietyID})
		if err != nil {
			return err
		}
		if n > 0 {
			if err := record(ctx, q, p, "security.patrol.scan", "patrol_round", g.SocietyID, r.ID, map[string]any{"point_id": pt.ID}); err != nil {
				return err
			}
		}
		out, err = roundOf(ctx, q, *r)
		return err
	})
	return out, err
}

type PatrolEnd struct {
	Note *string `json:"note"`
}

func (s *Service) EndPatrol(ctx context.Context, p *authorization.Principal, gateID uuid.UUID, in PatrolEnd) error {
	return s.atTheGate(ctx, p, gateID, authorization.PatrolWalk, func(q *dbgen.Queries, g dbgen.SecurityGate) error {
		in.Note = validate.Clean(in.Note)
		var v validate.Validator
		v.Optional("note", in.Note, 1000)
		if err := v.Err(); err != nil {
			return err
		}
		r, err := myRound(ctx, q, p, g)
		if err != nil {
			return err
		}
		if r == nil {
			return errNoRound
		}
		return finishRound(ctx, q, p, r.ID, in.Note)
	})
}

// finishRound ends a round and tells the supervisors when points are missing.
func finishRound(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, note *string) error {
	open, err := q.LockPatrolRound(ctx, id)
	if err != nil || open.EndedAt != nil {
		return err
	}
	r, err := q.EndPatrolRound(ctx, dbgen.EndPatrolRoundParams{Note: note, ID: id})
	if err != nil {
		return err
	}
	points := int64(*r.Points)
	if r.Scanned < points {
		if err := notification.Announce(ctx, q, r.TenantID, notification.Announcement{
			SocietyID: r.SocietyID, Topic: notification.Gate, Title: fmt.Sprintf("A patrol ended with %d of %d points", r.Scanned, points), Path: "/patrols",
			SubjectType: "patrol_round", SubjectID: id, Permission: authorization.PatrolManage, Except: p.UserID,
		}); err != nil {
			return err
		}
	}
	return record(ctx, q, p, "security.patrol.end", "patrol_round", r.SocietyID, id, map[string]any{"scanned": r.Scanned, "points": points})
}

func tellMissedRounds(ctx context.Context, q *dbgen.Queries) error {
	missed, err := q.FindMissedRounds(ctx)
	if err != nil {
		return err
	}
	for _, m := range missed {
		r, err := q.GetPatrolRoute(ctx, m.RouteID)
		if err != nil {
			return err
		}
		if err := notification.Announce(ctx, q, m.TenantID, notification.Announcement{
			SocietyID: m.SocietyID, Topic: notification.Gate, Title: "Nobody has walked the patrol " + r.Name, Path: "/patrols",
			SubjectType: "patrol_route", SubjectID: r.ID, Permission: authorization.PatrolManage,
		}); err != nil {
			return err
		}
		if err := audit.Record(ctx, q, audit.Event{
			TenantID: &m.TenantID, SocietyID: &m.SocietyID, Action: "security.patrol.missed", ResourceType: "patrol_route", ResourceID: &r.ID,
			Outcome: audit.Success, Metadata: map[string]any{"due_at": m.DueAt},
		}); err != nil {
			return err
		}
	}
	return nil
}
