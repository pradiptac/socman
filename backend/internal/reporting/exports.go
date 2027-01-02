package reporting

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
	"github.com/pradiptac/socman/backend/internal/platform/language"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

const (
	eventExport  = "reporting.export"
	eventMonthly = "reporting.monthly"

	csvType = "text/csv; charset=utf-8"
	// keepExports is how long a file stays. Whoever needs it longer has saved it, or asks again.
	keepExports = 7 * 24 * time.Hour
	monthlyHour = 8
)

type NewExport struct {
	Report string     `json:"report"`
	ClubID *uuid.UUID `json:"club_id"`
	From   string     `json:"from"`
	Until  string     `json:"until"`
}

// Export has a report written into a file. The worker does it, and asks for the permission once more.
func (s *Service) Export(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewExport, key string) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, at, err := open(ctx, q, p, societyID, in.Report, in.ClubID, true)
		if err != nil {
			return err
		}
		d, err := r.days(at, in.From, in.Until)
		if err != nil {
			return err
		}
		id, err = idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: eventExport, TenantID: &p.TenantID, ActorID: p.UserID, Input: []any{societyID, in}},
			func() (uuid.UUID, error) {
				id, err := q.CreateExport(ctx, dbgen.CreateExportParams{
					TenantID: p.TenantID, SocietyID: societyID, Report: r.key, ClubID: in.ClubID,
					FromDay: accounting.Day(d.From), UntilDay: accounting.Day(d.Until), RequestedBy: p.UserID,
				})
				if err != nil {
					return id, err
				}
				if err := outbox.Add(ctx, q, outbox.Event{TenantID: &p.TenantID, Type: eventExport, AggregateType: "report_export", AggregateID: id}); err != nil {
					return id, err
				}
				return id, record(ctx, q, p, "reporting.export.request", societyID, "report_export", &id, map[string]any{
					"target": r.name, "place": at.name, "from": onDay(d.From), "until": onDay(d.Until),
				})
			})
		return err
	})
	return id, err
}

// ExportItem is a file that the reader asked for. Nobody else sees it.
type ExportItem struct {
	ID     uuid.UUID   `json:"id"`
	Report string      `json:"report"`
	Name   string      `json:"name"`
	ClubID *uuid.UUID  `json:"club_id"`
	From   pgtype.Date `json:"from"`
	Until  pgtype.Date `json:"until"`
	// Status is waiting, ready, failed, or refused when the person lost the permission meanwhile.
	Status    string     `json:"status"`
	Lines     *int32     `json:"lines"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt *time.Time `json:"expires_at"`
}

type Exports struct {
	Items []ExportItem `json:"items"`
}

func (s *Service) Exports(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out Exports, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := tenancy.LoadSociety(ctx, q, p, societyID); err != nil {
			return err
		}
		rows, err := q.ListExports(ctx, dbgen.ListExportsParams{SocietyID: societyID, RequestedBy: p.UserID})
		out.Items = httpx.Convert(rows, func(r dbgen.ListExportsRow) ExportItem {
			x := r.ReportingExport
			kind, _ := find(x.Report)
			item := ExportItem{x.ID, x.Report, kind.name, x.ClubID, x.FromDay, x.UntilDay, x.Status, x.LineCount, x.CreatedAt, x.ExpiresAt}
			if x.Status == "waiting" && r.GivenUp {
				item.Status = "failed"
			}
			return item
		})
		return err
	})
	return out, err
}

// Download makes a link for the person who asked for the file, as long as they may still have the report.
func (s *Service) Download(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out document.Download, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		x, err := q.GetExport(ctx, id)
		if database.IsNoRows(err) || err == nil && (x.RequestedBy != p.UserID || x.SocietyID != p.SocietyID) {
			return apperr.NotFound("file")
		}
		if err != nil {
			return err
		}
		r, _, err := open(ctx, q, p, x.SocietyID, x.Report, x.ClubID, true)
		if err != nil {
			return err
		}
		switch {
		case x.Status == "waiting":
			return apperr.Conflict("NOT_READY", "This file is not ready yet.")
		case x.Status != "ready" || x.ExpiresAt.Before(time.Now()):
			return apperr.Conflict("EXPIRED", "This file is no longer kept. Make it again.")
		}
		if out.URL, err = s.files.Link(ctx, *x.StorageKey, *x.FileName, csvType); err != nil {
			return err
		}
		out.FileName, out.ExpiresAt = *x.FileName, time.Now().Add(document.LinkLifetime).UTC().Truncate(time.Second)
		return record(ctx, q, p, "reporting.export.download", x.SocietyID, "report_export", &x.ID, map[string]any{"target": r.name, "lines": x.LineCount})
	})
	return out, err
}

type Subscription struct {
	Report  string     `json:"report"`
	ClubID  *uuid.UUID `json:"club_id"`
	Monthly bool       `json:"monthly"`
}

// Subscribe starts or stops a message on the first of each month that says where the report is.
func (s *Service) Subscribe(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in Subscription) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, at, err := open(ctx, q, p, societyID, in.Report, in.ClubID, false)
		if err != nil {
			return err
		}
		action := "reporting.subscription.start"
		if in.Monthly {
			id, err := q.Subscribe(ctx, dbgen.SubscribeParams{TenantID: p.TenantID, SocietyID: societyID, UserID: p.UserID, Report: r.key, ClubID: in.ClubID})
			if database.IsNoRows(err) {
				return nil
			}
			if err != nil {
				return err
			}
			if err := nextMonth(ctx, q, p.TenantID, id, at.loc); err != nil {
				return err
			}
		} else {
			action = "reporting.subscription.stop"
			n, err := q.Unsubscribe(ctx, dbgen.UnsubscribeParams{SocietyID: societyID, UserID: p.UserID, Report: r.key, ClubID: in.ClubID})
			if err != nil || n == 0 {
				return err
			}
		}
		return record(ctx, q, p, action, societyID, "report", nil, map[string]any{"target": r.name, "place": at.name})
	})
}

// nextMonth queues the next message. Its handler queues the one after that, as long as the person wants them.
func nextMonth(ctx context.Context, q *dbgen.Queries, tenantID, id uuid.UUID, loc *time.Location) error {
	y, m, _ := time.Now().In(loc).Date()
	return outbox.Add(ctx, q, outbox.Event{
		TenantID: &tenantID, Type: eventMonthly, AggregateType: "report_subscription", AggregateID: id, NotBefore: time.Date(y, m+1, 1, monthlyHour, 0, 0, 0, loc),
	})
}

// Handlers returns the background jobs of this package. They see every tenant, because the people of a
// management company belong to another account than the society.
func Handlers(files document.Store) map[string]outbox.Handler {
	return map[string]outbox.Handler{
		eventExport: {System: true, Run: func(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
			return write(ctx, q, files, e.AggregateID)
		}},
		eventMonthly: {System: true, Run: remind},
	}
}

// person is who a job works for, with what they may do now. They passed the second step of signing in when
// they asked for it. Someone who no longer belongs here may do nothing.
func person(ctx context.Context, q *dbgen.Queries, userID, tenantID, societyID uuid.UUID) (*authorization.Principal, error) {
	now := time.Now()
	p := &authorization.Principal{
		UserID: userID, TenantID: tenantID, SocietyID: societyID, Context: authorization.ContextSociety, MFAEnrolled: true, MFAVerifiedAt: &now,
	}
	here, err := q.BelongsHere(ctx, dbgen.BelongsHereParams{UserID: userID, SocietyID: societyID})
	if err != nil || !here {
		return p, err
	}
	return p, authorization.LoadGrants(ctx, q, p)
}

// lost reports whether the person may no longer have the report, rather than that something went wrong.
func lost(err error) bool {
	return errors.Is(err, apperr.Forbidden("")) || errors.Is(err, apperr.NotFound("")) || errors.Is(err, apperr.MFARequired(""))
}

func write(ctx context.Context, q *dbgen.Queries, files document.Store, id uuid.UUID) error {
	x, err := q.GetExport(ctx, id)
	if err != nil || x.Status != "waiting" {
		return err
	}
	p, err := person(ctx, q, x.RequestedBy, x.TenantID, x.SocietyID)
	if err != nil {
		return err
	}
	r, at, err := open(ctx, q, p, x.SocietyID, x.Report, x.ClubID, true)
	if lost(err) {
		return q.FinishExport(ctx, dbgen.FinishExportParams{Status: "refused", ID: id})
	}
	if err != nil {
		return err
	}
	t, err := r.run(ctx, q, at, Days{x.FromDay.Time, x.UntilDay.Time})
	if err != nil {
		return err
	}
	in, err := q.LanguageOfExport(ctx, id)
	if err != nil {
		return err
	}
	body, err := t.in(language.Pick(in.Own, in.Society)).file(at.currency)
	if err != nil {
		return err
	}
	key := x.TenantID.String() + "/" + x.SocietyID.String() + "/exports/" + id.String()
	if err := files.Put(ctx, key, csvType, body); err != nil {
		return err
	}
	name := strings.ReplaceAll(r.key, "_", "-") + "-" + onDay(x.UntilDay.Time) + ".csv"
	if r.period == forSpan {
		name = strings.ReplaceAll(r.key, "_", "-") + "-" + onDay(x.FromDay.Time) + "-" + onDay(x.UntilDay.Time) + ".csv"
	}
	lines, expires := int32(len(t.Rows)), time.Now().Add(keepExports) //nolint:gosec // Far fewer rows than that.
	return q.FinishExport(ctx, dbgen.FinishExportParams{Status: "ready", FileName: &name, StorageKey: &key, LineCount: &lines, ExpiresAt: &expires, ID: id})
}

// remind tells a person that the report about last month is there. The message holds nothing of the report.
func remind(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	x, err := q.GetSubscription(ctx, e.AggregateID)
	if database.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	p, err := person(ctx, q, x.UserID, x.TenantID, x.SocietyID)
	if err != nil {
		return err
	}
	r, at, err := open(ctx, q, p, x.SocietyID, x.Report, x.ClubID, false)
	if lost(err) {
		_, err := q.Unsubscribe(ctx, dbgen.UnsubscribeParams{SocietyID: x.SocietyID, UserID: x.UserID, Report: x.Report, ClubID: x.ClubID})
		return err
	}
	if err != nil {
		return err
	}
	ask := url.Values{}
	if x.ClubID != nil {
		ask.Set("club_id", x.ClubID.String())
	}
	y, m, _ := time.Now().In(at.loc).Date()
	last := time.Date(y, m, 0, 0, 0, 0, 0, time.UTC)
	if r.period != forNow {
		ask.Set("until", onDay(last))
	}
	if r.period == forSpan {
		ask.Set("from", onDay(last.AddDate(0, 0, 1-last.Day())))
	}
	path := "/reports/" + r.key
	if len(ask) > 0 {
		path += "?" + ask.Encode()
	}
	title := "Your monthly report is there: " + r.name
	if x.ClubID != nil {
		title += ", " + at.name
	}
	if err := notification.Announce(ctx, q, x.TenantID, notification.Announcement{
		SocietyID: x.SocietyID, Topic: notification.Reports, Title: title, Path: path, SubjectType: "report_subscription", SubjectID: x.ID, UserID: &x.UserID,
	}); err != nil {
		return err
	}
	return nextMonth(ctx, q, x.TenantID, x.ID, at.loc)
}

// RemoveExpired deletes the files whose time is up. The record that they existed stays.
func RemoveExpired(ctx context.Context, q *dbgen.Queries, files document.Store) error {
	rows, err := q.LockExpiredExports(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if err := files.Remove(ctx, *r.StorageKey); err != nil {
			return err
		}
		if err := q.RemoveExport(ctx, r.ID); err != nil {
			return err
		}
	}
	return nil
}
