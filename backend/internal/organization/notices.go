package organization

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
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

type NoticeListItem struct {
	ID                   uuid.UUID   `json:"id"`
	Category             string      `json:"category"`
	Title                string      `json:"title"`
	NeedsAcknowledgement bool        `json:"needs_acknowledgement"`
	Urgent               bool        `json:"urgent"`
	Status               string      `json:"status"`
	ExpiresOn            pgtype.Date `json:"expires_on"`
	CreatedAt            time.Time   `json:"created_at"`
	PublishedAt          *time.Time  `json:"published_at"`
	ReadAt               *time.Time  `json:"read_at"`
	AcknowledgedAt       *time.Time  `json:"acknowledged_at"`
	// Audience is everyone, owners or tenants.
	Audience string `json:"audience"`
	// PlaceNames are the first buildings and units it is for. None means the whole society.
	PlaceNames []string `json:"place_names"`
	// GroupName is set for a notice to a group.
	GroupName string `json:"group_name"`
}

// Notices lists what the reader should see: current notices, and for those who write or publish them
// also drafts, expired and withdrawn ones.
func (s *Service) Notices(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[NoticeListItem], err error) {
	err = s.inside(ctx, p, societyID, authorization.NoticeView, func(q *dbgen.Queries, at authorization.Resource) error {
		today, err := q.SocietyToday(ctx, societyID)
		if err != nil {
			return err
		}
		drafts := handlesNotices(p, at)
		rows, err := q.ListNotices(ctx, dbgen.ListNoticesParams{
			UserID: p.UserID, SocietyID: societyID, DraftsToo: drafts, Today: today,
			BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
		})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListNoticesRow) (time.Time, uuid.UUID) {
				if r.PublishedAt != nil {
					return *r.PublishedAt, r.ID
				}
				return r.CreatedAt, r.ID
			},
			func(r dbgen.ListNoticesRow) NoticeListItem {
				if !drafts {
					r.PlaceNames = []string{}
				}
				return NoticeListItem{r.ID, r.Category, r.Title, r.NeedsAcknowledgement, r.Urgent, r.Status, r.ExpiresOn, r.CreatedAt, r.PublishedAt, r.ReadAt, r.AcknowledgedAt, r.Audience, r.PlaceNames, r.GroupName}
			})
		return err
	})
	return page, err
}

type Notice struct {
	NoticeListItem
	Body            string  `json:"body"`
	Version         int32   `json:"version"`
	PublishedBy     string  `json:"published_by"`
	WithdrawnReason *string `json:"withdrawn_reason"`
	// Reads counts people. It is null for those who only read notices.
	Reads *NoticeReads `json:"reads"`
	// Deliveries says how sending it is getting on, for the same people.
	Deliveries []notification.Progress `json:"deliveries"`
	// Places and Reaches are for the same people. Reaches counts those with a login whom a notice to some
	// is for today, and is null for a notice to everyone.
	Places  []NoticePlace `json:"places"`
	Reaches *int64        `json:"reaches"`
	// ByNeighbour is true if a resident who looks after a group wrote it, and not the reader. Then the reader can
	// report it, and block whoever wrote it. Reported is true while the office has not looked at their report.
	ByNeighbour bool `json:"by_neighbour"`
	Reported    bool `json:"reported"`
}

// NoticePlace is a building or a unit.
type NoticePlace struct {
	BuildingID *uuid.UUID `json:"building_id"`
	UnitID     *uuid.UUID `json:"unit_id"`
	Name       string     `json:"name"`
}

type NoticeReads struct {
	Read         int64 `json:"read"`
	Acknowledged int64 `json:"acknowledged"`
}

func (s *Service) Notice(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Notice, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		n, inside, err := loadNotice(ctx, q, p, id, authorization.NoticeView)
		if err != nil {
			return err
		}
		out = Notice{
			NoticeListItem: NoticeListItem{n.ID, n.Category, n.Title, n.NeedsAcknowledgement, n.Urgent, n.Status, n.ExpiresOn, n.CreatedAt, n.PublishedAt, n.ReadAt, n.AcknowledgedAt, n.Audience, []string{}, n.GroupName},
			Body:           n.Body, Version: n.Version, PublishedBy: n.PublishedByName, WithdrawnReason: n.WithdrawnReason,
			ByNeighbour: n.ByLead && n.CreatedBy != p.UserID,
		}
		if out.ByNeighbour {
			if out.Reported, err = q.HasReported(ctx, dbgen.HasReportedParams{UserID: p.UserID, NoticeID: &id}); err != nil {
				return err
			}
		}
		if inside {
			if err := out.addressed(ctx, q, n.ForAll); err != nil {
				return err
			}
			out.Reads = &NoticeReads{n.ReadCount, n.AcknowledgedCount}
			if out.Deliveries, err = notification.ProgressAbout(ctx, q, notification.SubjectNotice, id); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

func (n *Notice) addressed(ctx context.Context, q *dbgen.Queries, forAll bool) error {
	rows, err := q.ListNoticePlaces(ctx, n.ID)
	if err != nil {
		return err
	}
	n.Places = httpx.Convert(rows, func(r dbgen.ListNoticePlacesRow) NoticePlace { return NoticePlace(r) })
	for _, w := range n.Places {
		n.PlaceNames = append(n.PlaceNames, w.Name)
	}
	if forAll {
		return nil
	}
	count, err := q.CountNoticePeople(ctx, n.ID)
	n.Reaches = &count
	return err
}

const maxPlaces = 500

type NewNotice struct {
	Category             string `json:"category"`
	Title                string `json:"title"`
	Body                 string `json:"body"`
	NeedsAcknowledgement bool   `json:"needs_acknowledgement"`
	// Urgent is for emergencies. It reaches everyone by email, and by SMS or WhatsApp those who agreed.
	Urgent    bool        `json:"urgent"`
	ExpiresOn pgtype.Date `json:"expires_on"`
	// Audience is everyone, owners or tenants. Buildings and units narrow it further.
	Audience    string      `json:"audience"`
	BuildingIDs []uuid.UUID `json:"building_ids"`
	UnitIDs     []uuid.UUID `json:"unit_ids"`
}

// address says whom a draft is for.
func (in *NewNotice) address(ctx context.Context, q *dbgen.Queries, id uuid.UUID) error {
	if err := q.ClearNoticePlaces(ctx, id); err != nil {
		return err
	}
	n, err := q.AddNoticePlaces(ctx, dbgen.AddNoticePlacesParams{NoticeID: id, BuildingIds: in.BuildingIDs, UnitIds: in.UnitIDs})
	if err == nil && int(n) != len(in.BuildingIDs)+len(in.UnitIDs) {
		err = apperr.Invalid(apperr.Detail{Field: "unit_ids", Message: "Choose buildings and units of this society that are in use."})
	}
	return err
}

func (in *NewNotice) check() error {
	in.Title, in.Body = strings.TrimSpace(in.Title), strings.TrimSpace(in.Body)
	if in.Audience == "" {
		in.Audience = "everyone"
	}
	for _, ids := range []*[]uuid.UUID{&in.BuildingIDs, &in.UnitIDs} {
		slices.SortFunc(*ids, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
		*ids = append([]uuid.UUID{}, slices.Compact(*ids)...)
	}
	var v validate.Validator
	v.OneOf("category", in.Category, "general", "maintenance", "meeting", "safety", "event")
	v.Text("title", in.Title, maxTitle)
	v.Text("body", in.Body, maxBody)
	v.OneOf("audience", in.Audience, "everyone", "owners", "tenants")
	v.Check(len(in.BuildingIDs)+len(in.UnitIDs) <= maxPlaces, "unit_ids", "Choose at most 500 buildings and units.")
	if in.ExpiresOn.Valid {
		v.Date("expires_on", in.ExpiresOn)
	}
	return v.Err()
}

func (s *Service) CreateNotice(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewNotice, key string) (uuid.UUID, error) {
	return s.create(ctx, p, societyID, authorization.NoticeCreate, "society.notice.create", key, in, func(q *dbgen.Queries) (uuid.UUID, error) {
		if err := in.check(); err != nil {
			return uuid.Nil, err
		}
		id, err := q.CreateNotice(ctx, dbgen.CreateNoticeParams{
			TenantID: p.TenantID, SocietyID: societyID, Category: in.Category, Title: in.Title, Body: in.Body,
			NeedsAcknowledgement: in.NeedsAcknowledgement, Urgent: in.Urgent, Audience: in.Audience, ExpiresOn: in.ExpiresOn, CreatedBy: p.UserID,
		})
		if err != nil {
			return id, err
		}
		if err := in.address(ctx, q, id); err != nil {
			return id, err
		}
		return id, record(ctx, q, p, "society.notice.create", "notice", id, societyID, in.Title, in.whom())
	})
}

func (in *NewNotice) whom() map[string]any {
	return map[string]any{"audience": in.Audience, "buildings": len(in.BuildingIDs), "units": len(in.UnitIDs)}
}

type NoticeChange struct {
	NewNotice
	Version int32 `json:"version"`
}

func (s *Service) UpdateNotice(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NoticeChange) error {
	return s.changeNotice(ctx, p, id, authorization.NoticeCreate, func(q *dbgen.Queries, n dbgen.GetNoticeRow) error {
		if err := in.check(); err != nil {
			return err
		}
		if n.Status != "draft" {
			return errNotDraft
		}
		changed, err := q.UpdateNotice(ctx, dbgen.UpdateNoticeParams{
			Category: in.Category, Title: in.Title, Body: in.Body, NeedsAcknowledgement: in.NeedsAcknowledgement,
			Urgent: in.Urgent, Audience: in.Audience, ExpiresOn: in.ExpiresOn, ID: id, Version: in.Version,
		})
		if err := one(changed, err, apperr.StaleVersion()); err != nil {
			return err
		}
		if err := in.address(ctx, q, id); err != nil {
			return err
		}
		return record(ctx, q, p, "society.notice.update", "notice", id, n.SocietyID, in.Title, in.whom())
	})
}

// PublishNotice shows the notice to those whom it is for. Its wording is final from here on.
func (s *Service) PublishNotice(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeNotice(ctx, p, id, authorization.NoticePublish, func(q *dbgen.Queries, n dbgen.GetNoticeRow) error {
		today, err := q.SocietyToday(ctx, n.SocietyID)
		if err != nil {
			return err
		}
		if n.ExpiresOn.Valid && n.ExpiresOn.Time.Before(today.Time) {
			return apperr.Conflict("EXPIRED", "The last day of this notice has passed. Change it before you publish.")
		}
		if !n.ForAll {
			if count, err := q.CountNoticePeople(ctx, id); err != nil {
				return err
			} else if count == 0 {
				return apperr.Conflict("NOBODY_TO_REACH", "Nobody with a login is among those whom this notice is for. Change whom it is for, or invite them first.")
			}
		}
		changed, err := q.PublishNotice(ctx, dbgen.PublishNoticeParams{PublishedBy: p.UserID, ID: id})
		if err := one(changed, err, errNotDraft); err != nil {
			return err
		}
		kind := notification.KindNotice
		if n.Urgent {
			kind = notification.KindUrgentNotice
		}
		if err := notification.Announce(ctx, q, n.TenantID, notification.Announcement{
			SocietyID: n.SocietyID, Topic: notification.Notices, Kind: kind, Values: map[string]string{notification.PlaceTitle: n.Title}, Path: "/notices/" + id.String(),
			SubjectType: notification.SubjectNotice, SubjectID: id, AlwaysEmail: n.NeedsAcknowledgement || n.Urgent, Urgent: n.Urgent,
			Permission: authorization.NoticeView, Except: p.UserID,
		}); err != nil {
			return err
		}
		return record(ctx, q, p, "society.notice.publish", "notice", id, n.SocietyID, n.Title, map[string]any{"urgent": n.Urgent, "audience": n.Audience})
	})
}

func (s *Service) WithdrawNotice(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Reason) error {
	return s.changeNotice(ctx, p, id, authorization.NoticePublish, func(q *dbgen.Queries, n dbgen.GetNoticeRow) error {
		return withdraw(ctx, q, p, n, in)
	})
}

func withdraw(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, n dbgen.GetNoticeRow, in Reason) error {
	if err := in.check(); err != nil {
		return err
	}
	changed, err := q.WithdrawNotice(ctx, dbgen.WithdrawNoticeParams{Reason: strings.TrimSpace(in.Reason), ID: n.ID})
	if err := one(changed, err, apperr.Conflict("ALREADY_WITHDRAWN", "This notice was already withdrawn.")); err != nil {
		return err
	}
	return record(ctx, q, p, "society.notice.withdraw", "notice", n.ID, n.SocietyID, n.Title, map[string]any{"reason": in.Reason, "from": n.Status})
}

// RetryNotice sends the messages again that could not be delivered.
func (s *Service) RetryNotice(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeNotice(ctx, p, id, authorization.NoticePublish, func(q *dbgen.Queries, n dbgen.GetNoticeRow) error {
		count, err := notification.Retry(ctx, q, n.SocietyID, notification.SubjectNotice, id)
		if err := one(count, err, apperr.Conflict("NOTHING_FAILED", "No message about this notice has failed.")); err != nil {
			return err
		}
		return record(ctx, q, p, "society.notice.retry", "notice", id, n.SocietyID, n.Title, map[string]any{"count": count})
	})
}

type Reading struct {
	Acknowledge bool `json:"acknowledge"`
}

// ReadNotice remembers that the reader opened a notice, or acknowledged it. The first time counts.
func (s *Service) ReadNotice(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Reading) error {
	return s.changeNotice(ctx, p, id, authorization.NoticeView, func(q *dbgen.Queries, n dbgen.GetNoticeRow) error {
		if n.Status != "published" {
			return apperr.Conflict("NOT_PUBLISHED", "This notice is not published.")
		}
		if err := q.ReadNotice(ctx, dbgen.ReadNoticeParams{
			TenantID: n.TenantID, SocietyID: n.SocietyID, NoticeID: id, UserID: p.UserID,
			Acknowledge: in.Acknowledge && n.NeedsAcknowledgement,
		}); err != nil {
			return err
		}
		return notification.Seen(ctx, q, p.UserID, notification.SubjectNotice, id)
	})
}

func (s *Service) changeNotice(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.GetNoticeRow) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		n, _, err := loadNotice(ctx, q, p, id, permission)
		if err != nil {
			return err
		}
		return fn(q, n)
	})
}

// loadNotice also reports whether the reader handles notices, and hides unpublished ones from others.
// An expired notice stays readable for someone who has its address.
func loadNotice(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetNoticeRow, bool, error) {
	n, err := q.GetNotice(ctx, dbgen.GetNoticeParams{UserID: &p.UserID, ID: id})
	if permission == authorization.NoticeView {
		// A notice to everyone is also for those whose role counts for one team.
		if err = found(err, p, "notice", n.SocietyID); err == nil {
			err = p.RequireSomewhere(permission)
		}
	} else {
		err = reach(err, p, permission, "notice", n.ID, n.TenantID, n.SocietyID)
	}
	if err != nil {
		return n, false, err
	}
	inside := handlesNotices(p, authorization.Resource{ID: n.ID, TenantID: n.TenantID, SocietyID: n.SocietyID})
	if !inside && (n.Blocked || n.Status != "published" || !n.ForAll && !n.ForReader) {
		return n, false, apperr.NotFound("notice")
	}
	return n, inside, nil
}

func handlesNotices(p *authorization.Principal, at authorization.Resource) bool {
	return p.Holds(authorization.NoticeCreate, at) || p.Holds(authorization.NoticePublish, at)
}
