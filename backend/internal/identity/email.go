package identity

import (
	"context"
	"strings"
	"time"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/language"
	"github.com/pradiptac/socman/backend/internal/platform/mail"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
)

// Handlers returns the background jobs of this package.
func (s *Service) Handlers(sender mail.Sender) map[string]outbox.Handler {
	h := outbox.Handler{System: true, Run: func(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
		return s.sendPasswordLink(ctx, q, sender, e)
	}}
	tell := outbox.Handler{System: true, Run: func(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
		return s.tellOwner(ctx, q, sender, e)
	}}
	bye := outbox.Handler{System: true, Run: func(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
		return s.sayGoodbye(ctx, q, sender, e)
	}}
	return map[string]outbox.Handler{EventAccountDeleted: bye, EventInvited: h, EventResetRequested: h, EventPasswordChanged: tell, EventSecondStepAdded: tell}
}

// tellOwner makes sure that nobody takes over a login without its owner hearing about it.
func (s *Service) tellOwner(ctx context.Context, q *dbgen.Queries, sender mail.Sender, e dbgen.IntegrationsOutboxEvent) error {
	user, err := q.GetUser(ctx, e.AggregateID)
	if database.IsNoRows(err) || err == nil && (user.PrimaryEmail == nil || user.Status != "active") {
		return nil
	}
	if err != nil {
		return err
	}
	subject, what := "Your CommunityOS password was changed", "The password of your CommunityOS account was just changed."
	if e.EventType == EventSecondStepAdded {
		subject, what = "Two-step verification was set up", "An authenticator app was just set up for your CommunityOS account. Other devices were signed out."
	}
	return write(ctx, q, sender, user, subject, what, "Was it you? Then there is nothing to do.",
		"If not, somebody knows your password. Choose a new one at once with “Forgot password” on "+s.publicURL.JoinPath("login").String()+", and call the office of your society or your administrator.")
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
	return write(ctx, q, sender, user, subject, intro, link.String(),
		"The link works once and expires in "+lifetime+". If you did not expect this email, you can ignore it.")
}

// write sends an email in the language of its reader.
func write(ctx context.Context, q *dbgen.Queries, sender mail.Sender, user dbgen.IdentityUser, subject string, paragraphs ...string) error {
	code, err := q.GetUserLanguage(ctx, user.ID)
	if err != nil {
		return err
	}
	text := []string{language.Say(code, "Hello "+user.DisplayName+",")}
	for _, p := range paragraphs {
		text = append(text, language.Say(code, p))
	}
	return sender.Send(ctx, mail.Message{To: *user.PrimaryEmail, Subject: language.Say(code, subject), Text: strings.Join(text, "\n\n") + "\n"})
}
