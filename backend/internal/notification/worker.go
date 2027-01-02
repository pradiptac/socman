package notification

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/language"
	"github.com/pradiptac/socman/backend/internal/platform/mail"
	"github.com/pradiptac/socman/backend/internal/platform/message"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/push"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
)

// Channels are the ways out of the installation. SMS and WhatsApp are nil without a provider.
type Channels struct {
	Mail          mail.Sender
	Push          push.Sender
	SMS, WhatsApp message.Sender
	Box           *secure.Box
	PublicURL     *url.URL
}

func (c Channels) phone(channel string) message.Sender {
	if channel == SMS {
		return c.SMS
	}
	return c.WhatsApp
}

// Handlers returns the background jobs of this package. They see every tenant, because the people of a
// management company belong to another account than the society.
func Handlers(c Channels) map[string]outbox.Handler {
	return map[string]outbox.Handler{
		EventAnnounced: {System: true, Run: spread},
		EventDelivery: {System: true, Run: func(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
			return deliver(ctx, q, c, e.AggregateID)
		}},
		EventPhoneCode: {System: true, Run: func(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
			return sendCode(ctx, q, c, e)
		}},
	}
}

// spread puts an announcement into every inbox it is for, and queues it for each channel. Each of these is an
// event of its own, so that one bad address does not hold up or repeat the others.
func spread(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	var a Announcement
	if err := json.Unmarshal(e.Payload, &a); err != nil {
		return err
	}
	if matters, err := q.StillMatters(ctx, dbgen.StillMattersParams{SubjectType: a.SubjectType, SubjectID: a.SubjectID}); err != nil || !matters {
		return err
	}
	var people []uuid.UUID
	switch {
	case a.UserID != nil:
		people = []uuid.UUID{*a.UserID}
	case a.PollID != nil:
		var err error
		if people, err = q.ListPollVoters(ctx, dbgen.ListPollVotersParams{PollID: *a.PollID, Missing: a.Missing}); err != nil {
			return err
		}
	case a.Owners:
		var err error
		if people, err = q.ListOwnerLogins(ctx, a.SocietyID); err != nil {
			return err
		}
	default:
		audience := dbgen.ListAudienceParams{
			TenantID: *e.TenantID, SocietyID: &a.SocietyID, AccountWide: a.AccountWide, Permission: a.Permission, DepartmentID: a.DepartmentID, ClubID: a.ClubID,
		}
		var err error
		if people, err = q.ListAudience(ctx, audience); err == nil && a.DepartmentID != nil && len(people) == 0 {
			audience.DepartmentID = nil
			people, err = q.ListAudience(ctx, audience)
		}
		if err == nil && a.OrElse != "" && len(people) == 0 {
			audience.Permission = a.OrElse
			people, err = q.ListAudience(ctx, audience)
		}
		if err != nil {
			return err
		}
	}
	if a.SubjectType == SubjectNotice {
		var err error
		if people, err = q.KeepNoticePeople(ctx, dbgen.KeepNoticePeopleParams{People: people, NoticeID: a.SubjectID}); err != nil {
			return err
		}
	}
	people = slices.DeleteFunc(people, func(id uuid.UUID) bool { return id == a.Except })
	title, body, err := words(ctx, q, a)
	if err != nil {
		return err
	}
	return q.Notify(ctx, dbgen.NotifyParams{
		TenantID: e.TenantID, SocietyID: a.SocietyID, EventID: e.ID, Topic: a.Topic, Title: title, Body: body, Path: a.Path,
		SubjectType: a.SubjectType, SubjectID: a.SubjectID, AlwaysEmail: a.AlwaysEmail, Urgent: a.Urgent, UserIds: people, DeliveryEventType: EventDelivery,
	})
}

// deliver looks again whether the person still belongs here and wants the message: a retry may come days
// later. An error means that it is worth trying again.
func deliver(ctx context.Context, q *dbgen.Queries, c Channels, id uuid.UUID) error {
	d, err := q.GetDelivery(ctx, id)
	if err != nil || d.Status != "waiting" {
		return err
	}
	finish := func(status string, reason *string) error {
		return q.FinishDelivery(ctx, dbgen.FinishDeliveryParams{Status: status, Reason: reason, ID: id})
	}
	if !d.Wanted {
		return finish("skipped", nil)
	}
	switch d.Channel {
	case Email:
		if d.PrimaryEmail == nil {
			return finish("skipped", nil)
		}
		err = c.Mail.Send(ctx, compose(d, c.PublicURL))
	case Push:
		var shown bool
		if shown, err = show(ctx, q, c.Push, d); err == nil && !shown {
			return finish("skipped", nil)
		}
	default:
		sender := c.phone(d.Channel)
		if sender == nil {
			reason := "not_connected"
			return finish("failed", &reason)
		}
		number, openErr := c.Box.Open(d.NumberSealed, phoneOwner(d.SocietyID, d.UserID))
		if openErr != nil {
			return openErr
		}
		// In English for everyone: providers send only wordings that were registered with them.
		err = sender.Send(ctx, message.Message{Key: d.ID.String(), To: string(number), Text: d.SocietyName + ": " + d.Title + " " + link(c.PublicURL, d, d.Path)})
	}
	if errors.Is(err, mail.ErrRefused) {
		reason := "refused"
		return finish("failed", &reason)
	}
	if err != nil {
		return err
	}
	return finish("sent", nil)
}

// show sends to every device of the person, and is content when one of them took it. It reports false when
// none is left.
func show(ctx context.Context, q *dbgen.Queries, sender push.Sender, d dbgen.GetDeliveryRow) (bool, error) {
	devices, err := q.ListLivePushDevices(ctx, d.UserID)
	if err != nil {
		return false, err
	}
	var failed error
	shown := false
	for _, x := range devices {
		err := sender.Send(ctx, push.Device{Service: x.Service, Endpoint: x.Endpoint, P256dh: x.P256dh, Auth: x.Auth}, push.Message{
			Tag: d.NotificationID.String(), Title: d.SocietyName, Text: language.Say(d.Language, d.Title), Path: inSociety(d, d.Path), Urgent: d.Urgent,
		})
		switch {
		case err == nil:
			shown = true
		case errors.Is(err, push.ErrGone):
			if err := q.DropPushDevice(ctx, x.ID); err != nil {
				return false, err
			}
		default:
			failed = err
		}
	}
	if shown {
		return true, nil
	}
	return false, failed
}

// link leads to the web client. The person may be working in another society when they follow it.
func link(publicURL *url.URL, d dbgen.GetDeliveryRow, path string) string {
	return strings.TrimSuffix(publicURL.String(), "/") + inSociety(d, path)
}

func inSociety(d dbgen.GetDeliveryRow, path string) string {
	mark := "?"
	if strings.Contains(path, "?") {
		mark = "&"
	}
	return path + mark + "society=" + d.SocietyID.String()
}

// compose says that there is something to read and where. What it is about stays behind the sign-in: a
// mailbox is outside our control and outlasts the person's time in the society.
func compose(d dbgen.GetDeliveryRow, publicURL *url.URL) mail.Message {
	say := func(english string) string { return language.Say(d.Language, english) }
	title := say(d.Title)
	text := say("Hello "+d.DisplayName+",") + "\n\n" + title + "\n\n"
	if d.Body != nil {
		text += *d.Body + "\n\n"
	}
	text += say("Read more in CommunityOS:") + "\n" + link(publicURL, d, d.Path) + "\n\n"
	switch {
	case d.Topic == Notices && d.Urgent:
		text += say("This notice is urgent. Such notices are always sent by email.") + "\n"
	case d.Topic == Notices && d.AlwaysEmail:
		text += say("This notice asks you to confirm that you have read it. Such notices are always sent by email.") + "\n"
	case d.Topic == Reports:
		text += say("You asked for this message each month. You can stop it on the page of the report.") + "\n"
	case d.Topic != Requests:
		text += say("You can turn off these emails here:") + "\n" + link(publicURL, d, "/emails") + "\n"
	}
	return mail.Message{To: *d.PrimaryEmail, Subject: d.SocietyName + ": " + title, Text: text}
}
