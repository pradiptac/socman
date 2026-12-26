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

type Review struct {
	Note string    `json:"note"`
	By   string    `json:"by"`
	At   time.Time `json:"at"`
}

type Event struct {
	ID          uuid.UUID  `json:"id"`
	Kind        string     `json:"kind"`
	Reason      *string    `json:"reason"`
	Flag        *string    `json:"flag"`
	OccurredAt  time.Time  `json:"occurred_at"`
	ReceivedAt  time.Time  `json:"received_at"`
	VisitID     *uuid.UUID `json:"visit_id"`
	VisitorName *string    `json:"visitor_name"`
	UnitCode    *string    `json:"unit_code"`
	GateName    *string    `json:"gate_name"`
	ActorName   string     `json:"actor_name"`
	// DeviceName and DeviceTime are set for what a device recorded without a connection.
	DeviceName *string    `json:"device_name"`
	DeviceTime *time.Time `json:"device_time"`
	Review     *Review    `json:"review"`
}

func (s *Service) getEvents(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "societyId", "society")
	if err != nil {
		return err
	}
	c, err := httpx.ParseCursor(r)
	if err != nil {
		return err
	}
	page, err := s.Events(r.Context(), authorization.FromContext(r.Context()), id, r.URL.Query().Get("to_review") == "true", c)
	if err != nil {
		return err
	}
	return httpx.Page(w, r, page)
}

// Events is the log of all gates, newest first, or only what waits for a supervisor's review.
func (s *Service) Events(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, toReview bool, c httpx.Cursor) (page httpx.PageOf[Event], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := inSociety(ctx, q, p, societyID, authorization.GateEventView); err != nil {
			return err
		}
		rows, err := q.ListGateEvents(ctx, dbgen.ListGateEventsParams{SocietyID: societyID, ToReview: toReview, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListGateEventsRow) (time.Time, uuid.UUID) { return r.OccurredAt, r.ID },
			func(r dbgen.ListGateEventsRow) Event {
				e := Event{
					r.ID, r.Kind, r.Reason, r.Flag, r.OccurredAt, r.ReceivedAt, r.VisitID, r.VisitorName, r.UnitCode, r.GateName,
					r.ActorName, r.DeviceName, r.DeviceTime, nil,
				}
				if r.ReviewNote != nil {
					e.Review = &Review{*r.ReviewNote, *r.ReviewedByName, *r.ReviewedAt}
				}
				return e
			})
		return err
	})
	return page, err
}

type NewReview struct {
	Note string `json:"note"`
}

// ReviewEvent records that a supervisor looked at an exception, and what they found. The event itself
// never changes.
func (s *Service) ReviewEvent(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewReview) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		e, err := q.GetGateEvent(ctx, id)
		if database.IsNoRows(err) || err == nil && outside(p, e.TenantID, e.SocietyID) {
			return apperr.NotFound("event")
		}
		if err != nil {
			return err
		}
		at := authorization.Resource{ID: id, TenantID: e.TenantID, SocietyID: e.SocietyID}
		if e.GateID != nil {
			at.GateID = *e.GateID
		}
		if err := p.Require(authorization.OverrideReview, at); err != nil {
			return hide(p, err, authorization.GateEventView, at, "event")
		}
		in.Note = strings.TrimSpace(in.Note)
		var v validate.Validator
		v.Text("note", in.Note, 1000)
		if err := v.Err(); err != nil {
			return err
		}
		switch {
		case e.Flag == nil:
			return apperr.Conflict("NOTHING_TO_REVIEW", "This event needs no review.")
		case e.ActorID != nil && *e.ActorID == p.UserID:
			return apperr.Conflict("OWN_EVENT", "You did this yourself. Someone else has to review it.")
		}
		n, err := q.ReviewGateEvent(ctx, dbgen.ReviewGateEventParams{EventID: id, TenantID: e.TenantID, SocietyID: e.SocietyID, Note: in.Note, ReviewedBy: p.UserID})
		if err != nil {
			return err
		}
		if n == 0 {
			return apperr.Conflict("ALREADY_REVIEWED", "Someone has already reviewed this.")
		}
		return record(ctx, q, p, "security.override.review", "gate_event", e.SocietyID, id, map[string]any{"flag": *e.Flag})
	})
}
