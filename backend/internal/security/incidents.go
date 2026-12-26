package security

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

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

type IncidentListItem struct {
	ID         uuid.UUID `json:"id"`
	Category   string    `json:"category"`
	Title      string    `json:"title"`
	Urgent     bool      `json:"urgent"`
	Status     string    `json:"status"`
	GateName   *string   `json:"gate_name"`
	ReportedBy string    `json:"reported_by"`
	CreatedAt  time.Time `json:"created_at"`
}

// Incidents lists reports, newest first. Guards and residents get their own.
func (s *Service) Incidents(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[IncidentListItem], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		var onlyFor *uuid.UUID
		if !p.Holds(authorization.IncidentView, tenancy.At(society)) {
			// A guard's role counts at one gate, and their own reports are theirs wherever they made them.
			if err := p.RequireSomewhere(authorization.IncidentView); err != nil {
				return err
			}
			onlyFor = &p.UserID
		}
		rows, err := q.ListIncidents(ctx, dbgen.ListIncidentsParams{SocietyID: societyID, OnlyFor: onlyFor, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListIncidentsRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
			func(r dbgen.ListIncidentsRow) IncidentListItem {
				return IncidentListItem{r.ID, r.Category, r.Title, r.Urgent, r.Status, r.GateName, r.ReportedByName, r.CreatedAt}
			})
		return err
	})
	return page, err
}

type NewIncident struct {
	// GateID is where it happened, if it was at a gate. A guard has to give theirs.
	GateID      *uuid.UUID `json:"gate_id"`
	Category    string     `json:"category"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Urgent      bool       `json:"urgent"`
}

func (s *Service) ReportIncident(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewIncident, key string) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		at := tenancy.At(society)
		at.Owners = []uuid.UUID{p.UserID}
		if in.GateID != nil {
			g, err := q.GetGate(ctx, *in.GateID)
			if database.IsNoRows(err) || err == nil && g.SocietyID != societyID {
				return apperr.Invalid(apperr.Detail{Field: "gate_id", Message: "Choose a gate of this society."})
			}
			if err != nil {
				return err
			}
			at.GateID = g.ID
		}
		if err := p.Require(authorization.IncidentCreate, at); err != nil {
			return err
		}
		in.Title, in.Description = strings.TrimSpace(in.Title), strings.TrimSpace(in.Description)
		var v validate.Validator
		v.OneOf("category", in.Category, "intrusion", "theft", "damage", "safety", "dispute", "other")
		v.Text("title", in.Title, 120)
		v.Text("description", in.Description, 4000)
		if err := v.Err(); err != nil {
			return err
		}
		id, err = idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: "security.incident.create", TenantID: &p.TenantID, ActorID: p.UserID, Input: []any{societyID, in}},
			func() (uuid.UUID, error) {
				id, err := q.CreateIncident(ctx, dbgen.CreateIncidentParams{
					TenantID: society.TenantID, SocietyID: societyID, GateID: in.GateID, Category: in.Category,
					Title: in.Title, Description: in.Description, Urgent: in.Urgent, ReportedBy: p.UserID,
				})
				if err != nil {
					return id, err
				}
				if in.Urgent {
					if err := notification.Announce(ctx, q, society.TenantID, notification.Announcement{
						SocietyID: societyID, Topic: notification.Gate, Title: "An urgent incident was reported", Path: "/incidents/" + id.String(),
						SubjectType: "incident", SubjectID: id, Permission: authorization.IncidentManage, Except: p.UserID, AlwaysEmail: true,
					}); err != nil {
						return id, err
					}
				}
				return id, record(ctx, q, p, "security.incident.create", "incident", societyID, id, map[string]any{"category": in.Category, "urgent": in.Urgent})
			})
		return err
	})
	return id, err
}

type IncidentUpdate struct {
	ID        uuid.UUID `json:"id"`
	Status    string    `json:"status"`
	Note      string    `json:"note"`
	By        string    `json:"by"`
	CreatedAt time.Time `json:"created_at"`
}

type Incident struct {
	IncidentListItem
	Description string           `json:"description"`
	Updates     []IncidentUpdate `json:"updates"`
	CanUpdate   bool             `json:"can_update"`
	// Seen says which cameras saw something. Cameras are those that can be added, for whoever may do that.
	Seen    []CameraNote `json:"seen"`
	Cameras []Camera     `json:"cameras"`
}

func loadIncident(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetIncidentRow, authorization.Resource, error) {
	r, err := q.GetIncident(ctx, id)
	if database.IsNoRows(err) || err == nil && outside(p, r.TenantID, r.SocietyID) {
		return r, authorization.Resource{}, apperr.NotFound("incident")
	}
	if err != nil {
		return r, authorization.Resource{}, err
	}
	at := authorization.Resource{ID: r.ID, TenantID: r.TenantID, SocietyID: r.SocietyID, Owners: []uuid.UUID{r.ReportedBy}}
	if r.GateID != nil {
		at.GateID = *r.GateID
	}
	return r, at, hide(p, p.Require(permission, at), authorization.IncidentView, at, "incident")
}

func (s *Service) Incident(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Incident, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, at, err := loadIncident(ctx, q, p, id, authorization.IncidentView)
		if err != nil {
			return err
		}
		updates, err := q.ListIncidentUpdates(ctx, id)
		if err != nil {
			return err
		}
		out = Incident{
			IncidentListItem: IncidentListItem{r.ID, r.Category, r.Title, r.Urgent, r.Status, r.GateName, r.ReportedByName, r.CreatedAt},
			Description:      r.Description, CanUpdate: p.Holds(authorization.IncidentManage, at),
			Updates: httpx.Convert(updates, func(u dbgen.ListIncidentUpdatesRow) IncidentUpdate {
				return IncidentUpdate{u.ID, u.Status, u.Note, u.DisplayName, u.CreatedAt}
			}),
		}
		seen, err := q.ListIncidentCameras(ctx, id)
		if err != nil {
			return err
		}
		out.Seen = httpx.Convert(seen, func(c dbgen.ListIncidentCamerasRow) CameraNote {
			return CameraNote{c.ID, c.CameraName, c.SeenAt, c.Note, c.AddedBy}
		})
		out.Cameras = []Camera{}
		if out.CanUpdate {
			cameras, err := q.ListCameras(ctx, r.SocietyID)
			if err != nil {
				return err
			}
			out.Cameras = httpx.Convert(cameras, func(c dbgen.ListCamerasRow) Camera { return Camera(c) })
		}
		return notification.Seen(ctx, q, p.UserID, "incident", id)
	})
	return out, err
}

type NewIncidentUpdate struct {
	Status string `json:"status"`
	Note   string `json:"note"`
}

// UpdateIncident adds a note, and closes or reopens the incident. Earlier notes stay.
func (s *Service) UpdateIncident(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewIncidentUpdate) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, _, err := loadIncident(ctx, q, p, id, authorization.IncidentManage)
		if err != nil {
			return err
		}
		in.Note = strings.TrimSpace(in.Note)
		var v validate.Validator
		v.OneOf("status", in.Status, "open", "closed")
		v.Text("note", in.Note, 2000)
		if err := v.Err(); err != nil {
			return err
		}
		if err := q.SetIncidentStatus(ctx, dbgen.SetIncidentStatusParams{Status: in.Status, ID: id}); err != nil {
			return err
		}
		if _, err := q.AddIncidentUpdate(ctx, dbgen.AddIncidentUpdateParams{TenantID: r.TenantID, SocietyID: r.SocietyID, IncidentID: id, Status: in.Status, Note: in.Note, CreatedBy: p.UserID}); err != nil {
			return err
		}
		title := "There is news about an incident you reported"
		if err := tell(ctx, q, notification.Announcement{
			SocietyID: r.SocietyID, Title: title, Path: "/incidents/" + id.String(), SubjectType: "incident", SubjectID: id, Except: p.UserID,
		}, r.TenantID, []uuid.UUID{r.ReportedBy}); err != nil {
			return err
		}
		return record(ctx, q, p, "security.incident.update", "incident", r.SocietyID, id, map[string]any{"status": in.Status})
	})
}

type Camera struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// CameraNote says where to look for pictures. The pictures themselves stay with the camera system.
type CameraNote struct {
	ID         uuid.UUID `json:"id"`
	CameraName string    `json:"camera_name"`
	SeenAt     time.Time `json:"seen_at"`
	Note       *string   `json:"note"`
	AddedBy    string    `json:"added_by"`
}

type NewCameraNote struct {
	CameraID uuid.UUID `json:"camera_id"`
	SeenAt   time.Time `json:"seen_at"`
	Note     *string   `json:"note"`
}

func (s *Service) NoteCamera(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewCameraNote) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, _, err := loadIncident(ctx, q, p, id, authorization.IncidentManage)
		if err != nil {
			return err
		}
		cameras, err := q.ListCameras(ctx, r.SocietyID)
		if err != nil {
			return err
		}
		in.Note = validate.Clean(in.Note)
		var v validate.Validator
		v.Check(slices.ContainsFunc(cameras, func(c dbgen.ListCamerasRow) bool { return c.ID == in.CameraID }), "camera_id", "Choose a camera.")
		v.Check(!in.SeenAt.IsZero() && !in.SeenAt.After(time.Now()), "seen_at", "Choose a time that has passed.")
		v.Optional("note", in.Note, 300)
		if err := v.Err(); err != nil {
			return err
		}
		note, err := q.AddIncidentCamera(ctx, dbgen.AddIncidentCameraParams{
			TenantID: r.TenantID, SocietyID: r.SocietyID, IncidentID: id, CameraID: in.CameraID, SeenAt: in.SeenAt, Note: in.Note, CreatedBy: p.UserID,
		})
		if err != nil {
			return err
		}
		return record(ctx, q, p, "security.incident.note_camera", "incident", r.SocietyID, id, map[string]any{"note_id": note, "camera_id": in.CameraID, "seen_at": in.SeenAt})
	})
}
