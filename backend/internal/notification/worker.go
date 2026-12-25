package notification

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/mail"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
)

// Handlers returns the background jobs of this package. They see every tenant, because the people of a
// management company belong to another account than the society.
func Handlers(sender mail.Sender, publicURL *url.URL) map[string]outbox.Handler {
	return map[string]outbox.Handler{
		EventAnnounced: {System: true, Run: spread},
		EventEmail: {System: true, Run: func(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
			return send(ctx, q, sender, publicURL, e.AggregateID)
		}},
	}
}

// spread puts an announcement into every inbox it is for, and queues one email each. Emails are events of
// their own, so that one bad address does not hold up or repeat the others.
func spread(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	var a Announcement
	if err := json.Unmarshal(e.Payload, &a); err != nil {
		return err
	}
	if matters, err := q.StillMatters(ctx, dbgen.StillMattersParams{SubjectType: a.SubjectType, SubjectID: a.SubjectID}); err != nil || !matters {
		return err
	}
	var people []uuid.UUID
	if a.UserID != nil {
		people = []uuid.UUID{*a.UserID}
	} else {
		audience := dbgen.ListAudienceParams{
			TenantID: *e.TenantID, SocietyID: &a.SocietyID, AccountWide: a.AccountWide, Permission: a.Permission, DepartmentID: a.DepartmentID, ClubID: a.ClubID,
		}
		var err error
		if people, err = q.ListAudience(ctx, audience); err == nil && a.DepartmentID != nil && len(people) == 0 {
			audience.DepartmentID = nil
			people, err = q.ListAudience(ctx, audience)
		}
		if err != nil {
			return err
		}
	}
	people = slices.DeleteFunc(people, func(id uuid.UUID) bool { return id == a.Except })
	return q.Notify(ctx, dbgen.NotifyParams{
		TenantID: e.TenantID, SocietyID: a.SocietyID, EventID: e.ID, Topic: a.Topic, Title: a.Title, Path: a.Path,
		SubjectType: a.SubjectType, SubjectID: a.SubjectID, AlwaysEmail: a.AlwaysEmail, UserIds: people, EmailEventType: EventEmail,
	})
}

// send looks again whether the person still belongs here and wants the email: a retry may come days later.
func send(ctx context.Context, q *dbgen.Queries, sender mail.Sender, publicURL *url.URL, id uuid.UUID) error {
	d, err := q.GetDelivery(ctx, id)
	if err != nil || d.Status != "waiting" {
		return err
	}
	if !d.Wanted || d.PrimaryEmail == nil {
		return q.FinishDelivery(ctx, dbgen.FinishDeliveryParams{Status: "skipped", ID: id})
	}
	if err := sender.Send(ctx, compose(d, publicURL)); err != nil {
		return err
	}
	return q.FinishDelivery(ctx, dbgen.FinishDeliveryParams{Status: "sent", ID: id})
}

// compose says that there is something to read and where. What it is about stays behind the sign-in: a
// mailbox is outside our control and outlasts the person's time in the society.
func compose(d dbgen.GetDeliveryRow, publicURL *url.URL) mail.Message {
	link := func(path string) string {
		u := publicURL.JoinPath(path)
		// The person may be working in another society when they follow the link.
		u.RawQuery = url.Values{"society": {d.SocietyID.String()}}.Encode()
		return u.String()
	}
	text := "Hello " + d.DisplayName + ",\n\n" + d.Title + "\n\nRead more in CommunityOS:\n" + link(d.Path) + "\n\n"
	switch {
	case d.Topic == Notices && d.AlwaysEmail:
		text += "This notice asks you to confirm that you have read it. Such notices are always sent by email.\n"
	case d.Topic != Requests:
		text += "You can turn off these emails here:\n" + link("/emails") + "\n"
	}
	return mail.Message{To: *d.PrimaryEmail, Subject: d.SocietyName + ": " + d.Title, Text: text}
}
