// Package identity signs people in and keeps their sessions. See ADR-0005.
package identity

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/breached"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/language"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/reqctx"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// suspended is the state of an account, a society or a subscription in which nothing can be changed.
const suspended = "suspended"

const (
	accessTTL    = 10 * time.Minute
	refreshTTL   = 7 * 24 * time.Hour  // Ends a session nobody uses.
	sessionTTL   = 30 * 24 * time.Hour // Ends every session.
	refreshGrace = 10 * time.Second    // Two tabs refreshing together are not a theft.

	resetTTL        = time.Hour
	invitationTTL   = 72 * time.Hour
	invitationsADay = 5

	minPassword = 12
	maxPassword = 128
)

// Event types.
const (
	EventInvited         = "identity.user_invited"
	EventResetRequested  = "identity.password_reset_requested"
	EventPasswordChanged = "identity.password_changed"
	EventSecondStepAdded = "identity.second_step_added"
)

var (
	errBadLogin = apperr.New(401, "INVALID_CREDENTIALS", "The email or password is not correct.")
	errBadLink  = apperr.New(410, "LINK_EXPIRED", "This link has expired or was already used. Request a new one.")
	errBadCode  = apperr.New(422, "INVALID_CODE", "This code is not correct. Try the newest one.")
	// errRefreshRace tells the client to repeat its request with the cookies another tab just received.
	errRefreshRace = apperr.Conflict("REFRESH_RACE", "The session was just refreshed. Try again.")
)

type Service struct {
	db        *database.DB
	hasher    *secure.Hasher
	box       *secure.Box
	publicURL *url.URL

	// Leaks knows stolen passwords. Without it they are not found.
	Leaks *breached.Checker
}

func NewService(db *database.DB, hasher *secure.Hasher, box *secure.Box, publicURL *url.URL) *Service {
	return &Service{db: db, hasher: hasher, box: box, publicURL: publicURL}
}

// Tokens go to the client in cookies. Only their hashes are stored.
type Tokens struct{ Access, Refresh string }

// Login checks a password and opens a session. The session may still need a second step.
func (s *Service) Login(ctx context.Context, email, password string) (Tokens, *authorization.Principal, error) {
	var v validate.Validator
	v.Email("email", email)
	v.Check(password != "" && len(password) <= 4*maxPassword, "password", "Enter your password.")
	if err := v.Err(); err != nil {
		return Tokens{}, nil, err
	}
	release, err := s.throttle(ctx, loginLimits(ctx, email))
	if err != nil {
		return Tokens{}, nil, err
	}

	var user dbgen.IdentityUser
	var hash string
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) (err error) {
		if user, err = q.GetUserByEmail(ctx, email); err != nil {
			return err
		}
		hash, err = q.GetPasswordHash(ctx, user.ID)
		return err
	})
	if err != nil && !database.IsNoRows(err) {
		return Tokens{}, nil, err
	}
	// An unknown account takes the same time as a wrong password.
	ok, err := s.hasher.Verify(ctx, password, hash)
	if err != nil {
		return Tokens{}, nil, err
	}
	if !ok || user.Status != "active" {
		return Tokens{}, nil, errors.Join(errBadLogin,
			s.securityEvent(ctx, authorization.Ref(user.ID), "login", audit.Failure))
	}

	var tokens Tokens
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		// The password may have been changed while this one was checked. That change ended all sessions, so none may follow.
		same, err := q.IsPasswordStill(ctx, dbgen.IsPasswordStillParams{UserID: user.ID, PasswordHash: hash})
		if err != nil {
			return err
		}
		if !same {
			return errBadLogin
		}
		if err := release(ctx, q); err != nil {
			return err
		}
		tokens, err = s.openSession(ctx, q, user.ID)
		if err != nil {
			return err
		}
		return audit.RecordSecurity(ctx, q, &user.ID, "login", audit.Success, nil)
	})
	if err != nil {
		return Tokens{}, nil, err
	}
	p, err := s.Authenticate(ctx, tokens.Access)
	return tokens, p, err
}

func (s *Service) openSession(ctx context.Context, q *dbgen.Queries, userID uuid.UUID) (Tokens, error) {
	var t Tokens
	access, accessHash := secure.NewToken()
	refresh, refreshHash := secure.NewToken()
	_, ip, ua := reqctx.From(ctx).Columns()
	id, err := q.CreateSession(ctx, dbgen.CreateSessionParams{
		UserID: userID, AccessTokenHash: accessHash,
		AccessTtl: accessTTL, SessionTtl: sessionTTL, IpAddress: ip, UserAgent: ua,
	})
	if err != nil {
		return t, err
	}
	if err := q.CreateRefreshToken(ctx, dbgen.CreateRefreshTokenParams{TokenHash: refreshHash, IdleTtl: refreshTTL, SessionID: id}); err != nil {
		return t, err
	}
	// With a single place to work in there is nothing to choose.
	contexts, err := q.ListUserContexts(ctx, userID)
	if err != nil {
		return t, err
	}
	if len(contexts) == 1 {
		c := contexts[0]
		if err := q.SetSessionContext(ctx, dbgen.SetSessionContextParams{Kind: c.Kind, TenantID: c.TenantID, SocietyID: c.SocietyID, ID: id}); err != nil {
			return t, err
		}
	}
	return Tokens{Access: access, Refresh: refresh}, nil
}

// rotate replaces both tokens of a session.
func (s *Service) rotate(ctx context.Context, q *dbgen.Queries, sessionID uuid.UUID) (Tokens, error) {
	access, accessHash := secure.NewToken()
	refresh, refreshHash := secure.NewToken()
	if err := q.RetireRefreshTokens(ctx, sessionID); err != nil {
		return Tokens{}, err
	}
	if err := q.CreateRefreshToken(ctx, dbgen.CreateRefreshTokenParams{TokenHash: refreshHash, IdleTtl: refreshTTL, SessionID: sessionID}); err != nil {
		return Tokens{}, err
	}
	err := q.SetSessionAccessToken(ctx, dbgen.SetSessionAccessTokenParams{AccessTokenHash: accessHash, AccessTtl: accessTTL, ID: sessionID})
	return Tokens{Access: access, Refresh: refresh}, err
}

// Authenticate resolves an access token to the user, their active context and what they may do there.
// It reads the database every time, so revocation and role changes take effect on the next request.
func (s *Service) Authenticate(ctx context.Context, accessToken string) (*authorization.Principal, error) {
	if accessToken == "" {
		return nil, apperr.Unauthenticated()
	}
	var p *authorization.Principal
	err := s.db.SystemLookupTx(ctx, func(q *dbgen.Queries) error {
		row, err := q.GetLiveSession(ctx, secure.HashToken(accessToken))
		if database.IsNoRows(err) {
			return apperr.Unauthenticated()
		}
		if err != nil {
			return err
		}
		p = &authorization.Principal{
			SessionID: row.ID, SessionEnds: row.ExpiresAt, UserID: row.UserID, DisplayName: row.DisplayName,
			Language: row.Language, SocietyLanguage: row.SocietyLanguage,
			MFAEnrolled: row.MfaEnrolled, MFAVerifiedAt: row.MfaVerifiedAt, Context: authorization.ContextNone,
		}
		if row.PrimaryEmail != nil {
			p.Email = *row.PrimaryEmail
		}
		if row.SeenLongAgo {
			if err := q.TouchSession(ctx, row.ID); err != nil {
				return err
			}
		}
		if p.MFAPending() || !row.ContextValid {
			return nil
		}
		p.Context = row.ActiveContext
		p.TenantName, p.SocietyName, p.Currency, p.SocietyLogo = row.TenantName, row.SocietyName, row.Currency, row.LogoFileID
		if row.ActiveTenantID != nil {
			p.TenantID = *row.ActiveTenantID
		}
		if row.ActiveSocietyID != nil {
			p.SocietyID = *row.ActiveSocietyID
		}
		p.ReadOnly = row.TenantStatus == suspended || row.SocietyStatus == suspended || row.SubscriptionStatus == suspended
		if row.SupportID != nil {
			p.SupportID, p.SupportUntil = *row.SupportID, row.SupportUntil
		}
		return authorization.LoadGrants(ctx, q, p)
	})
	return p, err
}

// Refresh trades a refresh token for new tokens. A token works once; using it again later means it was
// copied, so the whole session ends.
func (s *Service) Refresh(ctx context.Context, refreshToken string) (Tokens, error) {
	if refreshToken == "" {
		return Tokens{}, apperr.Unauthenticated()
	}
	hash := secure.HashToken(refreshToken)
	var tokens Tokens
	// refused is kept apart from the transaction's error, because revoking the session must commit.
	var refused error
	err := s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		row, err := q.LockRefreshToken(ctx, hash)
		if database.IsNoRows(err) || err == nil && !row.Live {
			refused = apperr.Unauthenticated()
			return nil
		}
		if err != nil {
			return err
		}
		claimed, err := q.ClaimRefreshToken(ctx, hash)
		if err != nil {
			return err
		}
		if claimed == 1 {
			tokens, err = s.rotate(ctx, q, row.SessionID)
			return err
		}
		recent, err := q.RefreshTokenJustUsed(ctx, dbgen.RefreshTokenJustUsedParams{Grace: refreshGrace, TokenHash: hash})
		if err != nil {
			return err
		}
		if recent {
			refused = errRefreshRace
			return nil
		}
		refused = apperr.Unauthenticated()
		if _, err := q.RevokeSession(ctx, dbgen.RevokeSessionParams{Reason: "refresh_token_reused", ID: row.SessionID, UserID: row.UserID}); err != nil {
			return err
		}
		return audit.RecordSecurity(ctx, q, &row.UserID, "refresh_token_reused", audit.Denied,
			map[string]any{"session_id": row.SessionID})
	})
	if err != nil {
		return Tokens{}, err
	}
	return tokens, refused
}

// Logout ends the session that either token belongs to. It succeeds even if there is none.
func (s *Service) Logout(ctx context.Context, t Tokens) error {
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		var session, user uuid.UUID
		if row, err := q.GetLiveSession(ctx, secure.HashToken(t.Access)); err == nil {
			session, user = row.ID, row.UserID
		} else if !database.IsNoRows(err) {
			return err
		} else if row, err := q.LockRefreshToken(ctx, secure.HashToken(t.Refresh)); err == nil {
			session, user = row.SessionID, row.UserID
		} else if database.IsNoRows(err) {
			return nil
		} else {
			return err
		}
		if _, err := q.RevokeSession(ctx, dbgen.RevokeSessionParams{Reason: "logout", ID: session, UserID: user}); err != nil {
			return err
		}
		return audit.RecordSecurity(ctx, q, &user, "logout", audit.Success, nil)
	})
}

type Session struct {
	ID         uuid.UUID `json:"id"`
	Current    bool      `json:"current"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	IPAddress  *string   `json:"ip_address"`
	UserAgent  *string   `json:"user_agent"`
}

func (s *Service) Sessions(ctx context.Context, p *authorization.Principal) ([]Session, error) {
	out := []Session{}
	err := s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		rows, err := q.ListLiveSessions(ctx, p.UserID)
		for _, r := range rows {
			item := Session{
				ID: r.ID, Current: r.ID == p.SessionID, CreatedAt: r.CreatedAt,
				LastSeenAt: r.LastSeenAt, ExpiresAt: r.ExpiresAt, UserAgent: r.UserAgent,
			}
			if r.IpAddress != nil {
				ip := r.IpAddress.String()
				item.IPAddress = &ip
			}
			out = append(out, item)
		}
		return err
	})
	return out, err
}

// RevokeSession signs the user out on one of their own devices.
func (s *Service) RevokeSession(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		n, err := q.RevokeSession(ctx, dbgen.RevokeSessionParams{Reason: "revoked_by_user", ID: id, UserID: p.UserID})
		if err != nil {
			return err
		}
		if n == 0 {
			return apperr.NotFound("session")
		}
		return audit.RecordSecurity(ctx, q, &p.UserID, "session_revoked", audit.Success, map[string]any{"session_id": id})
	})
}

// Context is a place the user can work in.
type Context struct {
	Kind        string     `json:"kind"`
	TenantID    *uuid.UUID `json:"tenant_id"`
	TenantName  string     `json:"tenant_name"`
	SocietyID   *uuid.UUID `json:"society_id"`
	SocietyName string     `json:"society_name"`
}

func (s *Service) Contexts(ctx context.Context, p *authorization.Principal) ([]Context, error) {
	out := []Context{}
	err := s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		rows, err := q.ListUserContexts(ctx, p.UserID)
		for _, r := range rows {
			out = append(out, Context{r.Kind, r.TenantID, r.TenantName, r.SocietyID, r.SocietyName})
		}
		return err
	})
	return out, err
}

// SwitchContext moves the session to another place. The request only names it: the database decides
// whether the user belongs there.
func (s *Service) SwitchContext(ctx context.Context, p *authorization.Principal, kind string, tenantID, societyID *uuid.UUID) error {
	same := func(a, b *uuid.UUID) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		rows, err := q.ListUserContexts(ctx, p.UserID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			if r.Kind != kind || !same(r.TenantID, tenantID) || !same(r.SocietyID, societyID) {
				continue
			}
			if err := q.SetSessionContext(ctx, dbgen.SetSessionContextParams{Kind: r.Kind, TenantID: r.TenantID, SocietyID: r.SocietyID, ID: p.SessionID}); err != nil {
				return err
			}
			return audit.RecordSecurity(ctx, q, &p.UserID, "context_switched", audit.Success,
				map[string]any{"kind": r.Kind, "tenant_id": r.TenantID, "society_id": r.SocietyID})
		}
		return apperr.NotFound("workspace")
	})
}

// SetLanguage keeps the language that a person wants for the screens and messages. Nil follows the society.
func (s *Service) SetLanguage(ctx context.Context, p *authorization.Principal, code *string) error {
	var v validate.Validator
	v.Check(code == nil || language.Known(*code), "language", "Choose one of the languages.")
	if err := v.Err(); err != nil {
		return err
	}
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		if err := q.SetUserLanguage(ctx, dbgen.SetUserLanguageParams{Language: code, ID: p.UserID}); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{
			TenantID: authorization.Ref(p.TenantID), SocietyID: authorization.Ref(p.SocietyID), ActorID: &p.UserID, Action: "identity.language.set",
			ResourceType: "user", ResourceID: &p.UserID, Outcome: audit.Success, Metadata: map[string]any{"language": code},
		})
	})
}

// Invite finds a person by email or registers them, and emails anyone who has yet to set a password.
func (s *Service) Invite(ctx context.Context, q *dbgen.Queries, tenantID uuid.UUID, email, displayName string) (uuid.UUID, error) {
	user, err := q.InsertUserIfNew(ctx, dbgen.InsertUserIfNewParams{DisplayName: strings.TrimSpace(displayName), Email: email})
	if database.IsNoRows(err) {
		user, err = q.GetUserByEmail(ctx, email)
	}
	if err != nil {
		return uuid.Nil, err
	}
	if user.Status != "pending" {
		return user.ID, nil
	}
	// An invitation can be repeated, but nobody's mailbox is to be filled.
	tries, err := q.CountAuthAttempt(ctx, dbgen.CountAuthAttemptParams{Key: "invite:" + user.ID.String(), TimeWindow: 24 * time.Hour})
	if err != nil {
		return uuid.Nil, err
	}
	if tries.Attempts > invitationsADay {
		return uuid.Nil, apperr.Conflict("INVITED_TOO_OFTEN", "This person was invited several times today. Try again tomorrow, or ask them to look among unwanted emails.")
	}
	return user.ID, outbox.Add(ctx, q, outbox.Event{
		TenantID: authorization.Ref(tenantID), Type: EventInvited,
		AggregateType: "user", AggregateID: user.ID,
	})
}

// ForgotPassword always succeeds and always does the same work, so it reveals nothing about who has an
// account.
func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	var v validate.Validator
	v.Email("email", email)
	if err := v.Err(); err != nil {
		return err
	}
	if _, err := s.throttle(ctx, resetLimits(ctx, email)); err != nil {
		return err
	}
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		id := uuid.New() // The worker ignores an ID that belongs to nobody.
		user, err := q.GetUserByEmail(ctx, email)
		if err == nil {
			id = user.ID
		} else if !database.IsNoRows(err) {
			return err
		}
		return outbox.Add(ctx, q, outbox.Event{Type: EventResetRequested, AggregateType: "user", AggregateID: id})
	})
}

// SetPassword uses the one-time link from an invitation or reset email. It ends every session the user
// has, and leaves two-step verification in place.
func (s *Service) SetPassword(ctx context.Context, link, password string) error {
	if _, err := s.throttle(ctx, linkLimits(ctx)); err != nil {
		return err
	}
	if err := checkPassword(password); err != nil {
		return err
	}
	// Working out a hash is expensive. Nobody without a link may make us do it.
	if err := s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		good, err := q.IsPasswordLinkGood(ctx, secure.HashToken(link))
		if err == nil && !good {
			err = errBadLink
		}
		return err
	}); err != nil {
		return err
	}
	if s.Leaks.Leaked(ctx, password) {
		return badPassword("This password was stolen from another website and is on a public list. Choose a different one.")
	}
	hash, err := s.hasher.Hash(ctx, password)
	if err != nil {
		return err
	}
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		userID, err := q.ClaimPasswordLink(ctx, secure.HashToken(link))
		if database.IsNoRows(err) {
			return errBadLink
		}
		if err != nil {
			return err
		}
		user, err := q.GetUser(ctx, userID)
		if err != nil {
			return err
		}
		email := ""
		if user.PrimaryEmail != nil {
			email = *user.PrimaryEmail
		}
		if guessable(password, user.DisplayName, email) {
			return badPassword("This password is easy to guess, because it is mostly your name or ours. A few unrelated words work well.")
		}
		if user.Status == "active" {
			if err := outbox.Add(ctx, q, outbox.Event{Type: EventPasswordChanged, AggregateType: "user", AggregateID: userID}); err != nil {
				return err
			}
		}
		return errors.Join(
			q.SetPassword(ctx, dbgen.SetPasswordParams{UserID: userID, PasswordHash: hash}),
			q.ActivateUser(ctx, userID),
			q.VoidPasswordLinks(ctx, userID),
			q.RevokeOtherSessions(ctx, dbgen.RevokeOtherSessionsParams{Reason: "password_changed", UserID: userID}),
			audit.RecordSecurity(ctx, q, &userID, "password_set", audit.Success, nil),
		)
	})
}

// LetBackIn removes the second step of somebody who lost it. Whoever asked for this may have been deceived, so the
// password goes too: only the owner of the mailbox gets in, with a new password, and sets up a new second step.
func (s *Service) LetBackIn(ctx context.Context, q *dbgen.Queries, userID uuid.UUID) error {
	return errors.Join(
		q.ClearSecondStep(ctx, userID),
		q.SetPassword(ctx, dbgen.SetPasswordParams{UserID: userID, PasswordHash: ""}), // Matches no password.
		q.VoidPasswordLinks(ctx, userID),
		q.RevokeOtherSessions(ctx, dbgen.RevokeOtherSessionsParams{Reason: "two_step_removed", UserID: userID}),
		audit.RecordSecurity(ctx, q, &userID, "two_step_removed", audit.Success, nil),
		outbox.Add(ctx, q, outbox.Event{Type: EventResetRequested, AggregateType: "user", AggregateID: userID}),
	)
}

func (s *Service) securityEvent(ctx context.Context, userID *uuid.UUID, eventType, outcome string) error {
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		return audit.RecordSecurity(ctx, q, userID, eventType, outcome, nil)
	})
}
