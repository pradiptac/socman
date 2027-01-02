package organization

import (
	"context"
	"net/url"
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
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

type MeetingListItem struct {
	ID            uuid.UUID `json:"id"`
	Kind          string    `json:"kind"`
	CommitteeName *string   `json:"committee_name"`
	Title         string    `json:"title"`
	StartsAt      time.Time `json:"starts_at"`
	Venue         *string   `json:"venue"`
	Status        string    `json:"status"`
	HasMinutes    bool      `json:"has_minutes"`
}

// Meetings lists meetings by date, latest first. Only the committee side sees committee meetings.
func (s *Service) Meetings(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[MeetingListItem], err error) {
	err = s.inSociety(ctx, p, societyID, authorization.CommitteeView, func(q *dbgen.Queries, at authorization.Resource) error {
		rows, err := q.ListMeetings(ctx, dbgen.ListMeetingsParams{
			SocietyID: societyID, ClosedToo: p.Holds(authorization.CommitteeParticipate, at),
			BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
		})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListMeetingsRow) (time.Time, uuid.UUID) { return r.StartsAt, r.ID },
			func(r dbgen.ListMeetingsRow) MeetingListItem {
				return MeetingListItem{r.ID, r.Kind, r.CommitteeName, r.Title, r.StartsAt, r.Venue, r.Status, r.HasMinutes}
			})
		return err
	})
	return page, err
}

type Minutes struct {
	Revision   int32     `json:"revision"`
	Body       string    `json:"body"`
	RecordedAt time.Time `json:"recorded_at"`
	RecordedBy string    `json:"recorded_by"`
}

type Meeting struct {
	ID            uuid.UUID  `json:"id"`
	Kind          string     `json:"kind"`
	CommitteeID   *uuid.UUID `json:"committee_id"`
	CommitteeName *string    `json:"committee_name"`
	Title         string     `json:"title"`
	StartsAt      time.Time  `json:"starts_at"`
	Venue         *string    `json:"venue"`
	// VideoURL is where people join by video. The meeting takes place in another program.
	VideoURL     *string  `json:"video_url"`
	Status       string   `json:"status"`
	CancelReason *string  `json:"cancel_reason"`
	Version      int32    `json:"version"`
	Agenda       []string `json:"agenda"`
	// Minutes holds every revision, newest first.
	Minutes []Minutes `json:"minutes"`
}

func (s *Service) Meeting(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Meeting, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		m, err := loadMeeting(ctx, q, p, id, authorization.CommitteeView)
		if err != nil {
			return err
		}
		agenda, err := q.ListAgenda(ctx, id)
		if err != nil {
			return err
		}
		minutes, err := q.ListMinutes(ctx, id)
		out = Meeting{
			m.ID, m.Kind, m.CommitteeID, m.CommitteeName, m.Title, m.StartsAt, m.Venue, m.VideoUrl, m.Status, m.CancelReason, m.Version, agenda,
			httpx.Convert(minutes, func(r dbgen.ListMinutesRow) Minutes {
				return Minutes{r.Revision, r.Body, r.RecordedAt, r.RecordedByName}
			}),
		}
		return err
	})
	return out, err
}

type MeetingDetails struct {
	Title    string    `json:"title"`
	StartsAt time.Time `json:"starts_at"`
	Venue    *string   `json:"venue"`
	VideoURL *string   `json:"video_url"`
	Agenda   []string  `json:"agenda"`
}

func (in *MeetingDetails) check(v *validate.Validator) {
	in.Title, in.Venue, in.VideoURL = strings.TrimSpace(in.Title), validate.Clean(in.Venue), validate.Clean(in.VideoURL)
	v.Text("title", in.Title, maxTitle)
	v.Check(in.StartsAt.Year() >= 1900 && in.StartsAt.Year() <= 2200, "starts_at", "Choose a date and time.")
	v.Optional("venue", in.Venue, 200)
	if in.VideoURL != nil {
		link, err := url.Parse(*in.VideoURL)
		v.Check(err == nil && link.Scheme == "https" && link.Host != "" && link.User == nil && !strings.ContainsAny(*in.VideoURL, " \t\n") && len(*in.VideoURL) <= 500,
			"video_url", "Copy the whole link of the video meeting. It begins with https://.")
		if err == nil && link.Scheme == "https" {
			*in.VideoURL = "https" + (*in.VideoURL)[len("https"):]
		}
	}
	v.Check(len(in.Agenda) <= 50, "agenda", "List at most 50 items.")
	for i, item := range in.Agenda {
		in.Agenda[i] = strings.TrimSpace(item)
		v.Text("agenda", in.Agenda[i], maxTitle)
	}
}

type NewMeeting struct {
	Kind        string     `json:"kind"`
	CommitteeID *uuid.UUID `json:"committee_id"`
	MeetingDetails
}

func (s *Service) CreateMeeting(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewMeeting, key string) (uuid.UUID, error) {
	return s.create(ctx, p, societyID, authorization.CommitteeManage, "society.meeting.create", key, in, func(q *dbgen.Queries) (uuid.UUID, error) {
		var v validate.Validator
		v.OneOf("kind", in.Kind, "committee", "general", "special_general")
		v.Check((in.Kind == "committee") == (in.CommitteeID != nil), "committee_id", "Choose a committee for a committee meeting, and none for any other.")
		in.check(&v)
		if err := v.Err(); err != nil {
			return uuid.Nil, err
		}
		id, err := q.CreateMeeting(ctx, dbgen.CreateMeetingParams{
			TenantID: p.TenantID, SocietyID: societyID, CommitteeID: in.CommitteeID, Kind: in.Kind,
			Title: in.Title, StartsAt: in.StartsAt, Venue: in.Venue, VideoUrl: in.VideoURL, CreatedBy: p.UserID,
		})
		if database.Violated(err) == "meetings_tenant_id_society_id_committee_id_fkey" {
			return id, apperr.Invalid(apperr.Detail{Field: "committee_id", Message: "Choose a committee of this society."})
		}
		if err != nil {
			return id, err
		}
		if err := q.AddAgenda(ctx, dbgen.AddAgendaParams{TenantID: p.TenantID, SocietyID: societyID, MeetingID: id, Titles: in.Agenda}); err != nil {
			return id, err
		}
		if err := announceMeeting(ctx, q, p, "Meeting planned", dbgen.OrganizationMeeting{
			ID: id, TenantID: p.TenantID, SocietyID: societyID, Kind: in.Kind, Title: in.Title, StartsAt: in.StartsAt,
		}); err != nil {
			return id, err
		}
		return id, record(ctx, q, p, "society.meeting.create", "meeting", id, societyID, in.Title, map[string]any{"kind": in.Kind, "starts_at": in.StartsAt})
	})
}

type MeetingChange struct {
	MeetingDetails
	Version int32 `json:"version"`
}

// UpdateMeeting changes a meeting that has yet to take place.
func (s *Service) UpdateMeeting(ctx context.Context, p *authorization.Principal, id uuid.UUID, in MeetingChange) error {
	return s.changeMeeting(ctx, p, id, func(q *dbgen.Queries, m dbgen.OrganizationMeeting) error {
		var v validate.Validator
		in.check(&v)
		if err := v.Err(); err != nil {
			return err
		}
		if m.Status != "scheduled" {
			return errMeetingClosed
		}
		n, err := q.UpdateMeeting(ctx, dbgen.UpdateMeetingParams{Title: in.Title, StartsAt: in.StartsAt, Venue: in.Venue, VideoUrl: in.VideoURL, ID: id, Version: in.Version})
		if err := one(n, err, apperr.StaleVersion()); err != nil {
			return err
		}
		before, err := q.ListAgenda(ctx, id)
		if err != nil {
			return err
		}
		if err := q.ClearAgenda(ctx, id); err != nil {
			return err
		}
		if err := q.AddAgenda(ctx, dbgen.AddAgendaParams{TenantID: m.TenantID, SocietyID: m.SocietyID, MeetingID: id, Titles: in.Agenda}); err != nil {
			return err
		}
		meta := audit.Changes("title", m.Title, in.Title, "starts_at", m.StartsAt.UTC().Format(time.RFC3339), in.StartsAt.UTC().Format(time.RFC3339))
		if !slices.Equal(before, in.Agenda) {
			meta["agenda"] = map[string]any{"from": before, "to": in.Agenda}
		}
		if !in.StartsAt.Equal(m.StartsAt) || text(in.Venue) != text(m.Venue) || text(in.VideoURL) != text(m.VideoUrl) {
			moved := m
			moved.Title, moved.StartsAt = in.Title, in.StartsAt
			if err := announceMeeting(ctx, q, p, "Meeting moved", moved); err != nil {
				return err
			}
		}
		return record(ctx, q, p, "society.meeting.update", "meeting", id, m.SocietyID, in.Title, meta)
	})
}

func (s *Service) CancelMeeting(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Reason) error {
	return s.changeMeeting(ctx, p, id, func(q *dbgen.Queries, m dbgen.OrganizationMeeting) error {
		if err := in.check(); err != nil {
			return err
		}
		n, err := q.CancelMeeting(ctx, dbgen.CancelMeetingParams{Reason: strings.TrimSpace(in.Reason), ID: id})
		if err := one(n, err, errMeetingClosed); err != nil {
			return err
		}
		if err := announceMeeting(ctx, q, p, "Meeting cancelled", m); err != nil {
			return err
		}
		return record(ctx, q, p, "society.meeting.cancel", "meeting", id, m.SocietyID, m.Title, map[string]any{"reason": in.Reason})
	})
}

type NewMinutes struct {
	Body string `json:"body"`
}

// RecordMinutes adds a revision of the minutes. The first one also marks the meeting as held.
func (s *Service) RecordMinutes(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewMinutes) error {
	return s.changeMeeting(ctx, p, id, func(q *dbgen.Queries, m dbgen.OrganizationMeeting) error {
		var v validate.Validator
		v.Text("body", in.Body, maxBody)
		if err := v.Err(); err != nil {
			return err
		}
		if m.Status == "cancelled" {
			return apperr.Conflict("CANCELLED", "This meeting was cancelled, so it has no minutes.")
		}
		if m.StartsAt.After(time.Now()) {
			return apperr.Conflict("NOT_STARTED", "This meeting has not started yet.")
		}
		if err := q.MarkMeetingHeld(ctx, id); err != nil {
			return err
		}
		revision, err := q.AddMinutes(ctx, dbgen.AddMinutesParams{TenantID: m.TenantID, SocietyID: m.SocietyID, MeetingID: id, Body: strings.TrimSpace(in.Body), RecordedBy: p.UserID})
		if err != nil {
			return err
		}
		return record(ctx, q, p, "society.meeting.record_minutes", "meeting", id, m.SocietyID, m.Title, map[string]any{"revision": revision})
	})
}

// announceMeeting tells everyone who can see the meeting, unless it is already over.
func announceMeeting(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, what string, m dbgen.OrganizationMeeting) error {
	if m.StartsAt.Before(time.Now()) {
		return nil
	}
	society, err := q.GetSociety(ctx, m.SocietyID)
	if err != nil {
		return err
	}
	zone, err := time.LoadLocation(society.Timezone)
	if err != nil {
		return err
	}
	audience := authorization.CommitteeView
	if m.Kind == "committee" {
		audience = authorization.CommitteeParticipate
	}
	return notification.Announce(ctx, q, m.TenantID, notification.Announcement{
		SocietyID: m.SocietyID, Topic: notification.Meetings, Path: "/meetings/" + m.ID.String(),
		Title:       what + ": " + m.Title + ", " + m.StartsAt.In(zone).Format("2 January 2006 at 15:04"),
		SubjectType: "meeting", SubjectID: m.ID, Permission: audience, Except: p.UserID,
	})
}

func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

var errMeetingClosed = apperr.Conflict("MEETING_CLOSED", "This meeting was held or cancelled, so it cannot change.")

func (s *Service) changeMeeting(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, dbgen.OrganizationMeeting) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := loadMeeting(ctx, q, p, id, authorization.CommitteeManage); err != nil {
			return err
		}
		m, err := q.LockMeeting(ctx, id)
		if err != nil {
			return err
		}
		return fn(q, m)
	})
}

func loadMeeting(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetMeetingRow, error) {
	m, err := q.GetMeeting(ctx, id)
	if err := reach(err, p, permission, "meeting", m.ID, m.TenantID, m.SocietyID); err != nil {
		return m, err
	}
	if m.Kind == "committee" && !p.Holds(authorization.CommitteeParticipate, authorization.Resource{ID: m.ID, TenantID: m.TenantID, SocietyID: m.SocietyID}) {
		return m, apperr.NotFound("meeting")
	}
	return m, nil
}
