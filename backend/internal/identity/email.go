package identity

import (
	"context"
	"fmt"
	"time"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/mail"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
)

// Handlers returns the background jobs of this package.
func (s *Service) Handlers(sender mail.Sender) map[string]outbox.Handler {
	h := outbox.Handler{System: true, Run: func(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
		return s.sendPasswordLink(ctx, q, sender, e)
	}}
	return map[string]outbox.Handler{EventInvited: h, EventResetRequested: h}
}

// sendPasswordLink creates the link here rather than when the event was written, so that the secret is
// never stored in the outbox or in Redis.
func (s *Service) sendPasswordLink(ctx context.Context, q *dbgen.Queries, sender mail.Sender, e dbgen.IntegrationsOutboxEvent) error {
	user, err := q.GetUser(ctx, e.AggregateID)
	if database.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if user.PrimaryEmail == nil {
		return nil
	}

	// Someone who never accepted their invitation gets a new one, whichever way they asked.
	var purpose, subject, intro, lifetime string
	var ttl time.Duration
	switch user.Status {
	case "pending":
		purpose, ttl, lifetime = "invitation", invitationTTL, "3 days"
		subject = "Set up your CommunityOS account"
		intro = "You have been added to CommunityOS. Choose a password to get started:"
	case "active":
		if e.EventType == EventInvited {
			return nil
		}
		purpose, ttl, lifetime = "reset", resetTTL, "1 hour"
		subject = "Reset your CommunityOS password"
		intro = "Choose a new password for your CommunityOS account:"
	default:
		return nil
	}

	token, hash := secure.NewToken()
	if err := q.CreatePasswordLink(ctx, dbgen.CreatePasswordLinkParams{UserID: user.ID, Purpose: purpose, TokenHash: hash, Ttl: ttl}); err != nil {
		return err
	}
	link := s.publicURL.JoinPath("set-password")
	link.Fragment = "token=" + token // A fragment stays out of server logs and Referer headers.
	return sender.Send(ctx, mail.Message{To: *user.PrimaryEmail, Subject: subject, Text: fmt.Sprintf(
		"Hello %s,\n\n%s\n\n%s\n\nThe link works once and expires in %s. If you did not expect this email, you can ignore it.\n",
		user.DisplayName, intro, link, lifetime)})
}
