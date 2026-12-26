// Package recovery lets people back in who cannot help themselves: they lost their second step, or their account
// has no administrator any more. It takes two of our staff, and the customer hears about it. See ADR-0033.
package recovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/identity"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/mail"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

const (
	twoStep       = "two_step"
	administrator = "administrator"

	requested = "requested"
	approved  = "approved"
	declined  = "declined"

	eventLetter = "recovery.letter"

	// Wait is how long the administrators that an account still has can answer before a new one is named.
	Wait = 72 * time.Hour
)

type Service struct {
	db      *database.DB
	people  *identity.Service
	members *authorization.Service
}

func NewService(db *database.DB, people *identity.Service, members *authorization.Service) *Service {
	return &Service{db, people, members}
}

var request = endpoint.Record{Param: "recoveryId", What: "request"}

func (s *Service) Routes() []httpx.Route {
	route := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.Permitted, Permission: permission, Handler: h}
	}
	view, ask, decide := authorization.RecoveryView, authorization.RecoveryRequest, authorization.RecoveryApprove
	return []httpx.Route{
		route("GET", "/platform/recoveries", view, s.getAll),
		route("POST", "/platform/recoveries", ask, endpoint.MineCreate(s.Ask)),
		route("POST", "/platform/recoveries/{recoveryId}/approve", decide, endpoint.Do(request, s.Approve)),
		route("POST", "/platform/recoveries/{recoveryId}/decline", decide, endpoint.Do(request, s.Decline)),
		route("POST", "/platform/recoveries/{recoveryId}/withdraw", ask, endpoint.Do(request, s.Withdraw)),
	}
}

func (s *Service) getAll(w http.ResponseWriter, r *http.Request) error {
	c, err := httpx.ParseCursor(r)
	if err != nil {
		return err
	}
	page, err := s.All(r.Context(), authorization.FromContext(r.Context()), c)
	if err != nil {
		return err
	}
	return httpx.Page(w, r, page)
}

// Recovery is a request to let somebody back in, and what came of it.
type Recovery struct {
	ID              uuid.UUID  `json:"id"`
	Kind            string     `json:"kind"`
	PersonName      string     `json:"person_name"`
	PersonEmail     string     `json:"person_email"`
	TenantName      string     `json:"tenant_name"`
	Reason          string     `json:"reason"`
	IdentityCheck   string     `json:"identity_check"`
	RequestedByName string     `json:"requested_by_name"`
	Mine            bool       `json:"mine"`
	RequestedAt     time.Time  `json:"requested_at"`
	Status          string     `json:"status"`
	DecidedByName   *string    `json:"decided_by_name"`
	DecidedAt       *time.Time `json:"decided_at"`
	// WaitsUntil is set while the administrators that the account still has can answer.
	WaitsUntil *time.Time `json:"waits_until"`
}

func (s *Service) All(ctx context.Context, p *authorization.Principal, c httpx.Cursor) (page httpx.PageOf[Recovery], err error) {
	if err := p.Require(authorization.RecoveryView, authorization.Resource{}); err != nil {
		return page, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		rows, err := q.ListRecoveries(ctx, dbgen.ListRecoveriesParams{BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		if err != nil {
			return err
		}
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListRecoveriesRow) (time.Time, uuid.UUID) {
				return r.PlatformAccountRecovery.RequestedAt, r.PlatformAccountRecovery.ID
			},
			func(r dbgen.ListRecoveriesRow) Recovery {
				a := r.PlatformAccountRecovery
				status := a.Status
				if r.Stale {
					status = "over"
				}
				return Recovery{
					a.ID, a.Kind, r.PersonName, r.PersonEmail, r.TenantName, a.Reason, a.IdentityCheck, r.RequestedByName, a.RequestedBy == p.UserID,
					a.RequestedAt, status, r.DecidedByName, a.DecidedAt, nil,
				}
			})
		// Few wait at the same time.
		for i, r := range page.Items {
			if r.Status != requested {
				continue
			}
			for _, row := range rows {
				if row.PlatformAccountRecovery.ID != r.ID {
					continue
				}
				now, err := look(ctx, q, row.PlatformAccountRecovery)
				if err != nil {
					return err
				}
				page.Items[i].WaitsUntil = now.waitsUntil
				if now.back {
					page.Items[i].Status = "not_needed"
				}
			}
		}
		return nil
	})
	return page, err
}

// standing is what has happened since somebody asked.
type standing struct {
	// back says that the person, or an administrator of the account, was here with their second step. Then
	// nothing is lost, and perhaps somebody pretended to be them.
	back       bool
	waitsUntil *time.Time
}

func look(ctx context.Context, q *dbgen.Queries, r dbgen.PlatformAccountRecovery) (out standing, err error) {
	var people []uuid.UUID
	if r.Kind == twoStep {
		people = []uuid.UUID{*r.UserID}
	} else {
		admins, err := administrators(ctx, q, *r.TenantID)
		if err != nil {
			return out, err
		}
		for _, a := range admins {
			people = append(people, a.ID)
		}
		if until := r.RequestedAt.Add(Wait); len(people) > 0 && time.Now().Before(until) {
			out.waitsUntil = &until
		}
	}
	if len(people) == 0 {
		return out, nil
	}
	out.back, err = q.SeenWithSecondStep(ctx, dbgen.SeenWithSecondStepParams{UserIds: people, Since: r.RequestedAt})
	return out, err
}

// administrators are those who have ever signed in. An invitation that nobody accepted is nobody.
func administrators(ctx context.Context, q *dbgen.Queries, tenantID uuid.UUID) (out []dbgen.ListAccountPeopleRow, err error) {
	all, err := q.ListAccountPeople(ctx, dbgen.ListAccountPeopleParams{Permission: authorization.SupportAccessDecide, TenantID: &tenantID})
	for _, a := range all {
		if a.Status == "active" {
			out = append(out, a)
		}
	}
	return out, err
}

// Request names a person by their email address, or an account and its new administrator.
type Request struct {
	Kind          string     `json:"kind"`
	Email         string     `json:"email"`
	Name          string     `json:"name"`
	TenantID      *uuid.UUID `json:"tenant_id"`
	Reason        string     `json:"reason"`
	IdentityCheck string     `json:"identity_check"`
}

// Ask is the first of two people. They have checked who it is, and say how.
func (s *Service) Ask(ctx context.Context, p *authorization.Principal, in Request) (id uuid.UUID, err error) {
	if err := p.Require(authorization.RecoveryRequest, authorization.Resource{}); err != nil {
		return id, err
	}
	in.Email, in.Name = strings.TrimSpace(in.Email), strings.TrimSpace(in.Name)
	in.Reason, in.IdentityCheck = strings.TrimSpace(in.Reason), strings.TrimSpace(in.IdentityCheck)
	var v validate.Validator
	v.OneOf("kind", in.Kind, twoStep, administrator)
	v.Email("email", in.Email)
	v.Text("reason", in.Reason, 500)
	v.Text("identity_check", in.IdentityCheck, 500)
	v.Check((in.Kind == administrator) == (in.TenantID != nil), "tenant_id", "Choose the customer account.")
	if in.Kind == administrator {
		v.Text("name", in.Name, 120)
	}
	v.Check(!strings.EqualFold(in.Email, p.Email), "email", "Somebody else has to ask for you.")
	if err := v.Err(); err != nil {
		return id, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		if in.Kind == twoStep {
			id, err = s.askForPerson(ctx, q, p, in)
		} else {
			id, err = s.askForAccount(ctx, q, p, in)
		}
		if database.IsUniqueViolation(err) {
			return apperr.Conflict("ALREADY_ASKED", "Somebody has already asked. The request still waits for a colleague.")
		}
		if err != nil {
			return err
		}
		if err := record(ctx, q, p, "recovery.ask", in.TenantID, id, map[string]any{"kind": in.Kind, "reason": in.Reason}); err != nil {
			return err
		}
		colleagues, err := q.ListPlatformPeople(ctx, authorization.RecoveryApprove)
		if err != nil {
			return err
		}
		for _, c := range colleagues {
			if c.ID != p.UserID {
				if err := write(ctx, q, id, c.ID, "decide"); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return id, err
}

func (s *Service) askForPerson(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, in Request) (id uuid.UUID, err error) {
	person, err := q.GetUserByEmail(ctx, in.Email)
	if database.IsNoRows(err) || err == nil && person.Status != "active" {
		return id, apperr.Invalid(apperr.Detail{Field: "email", Message: "Nobody signs in with this address."})
	}
	if err != nil {
		return id, err
	}
	factor, err := q.GetMFAFactor(ctx, person.ID)
	if database.IsNoRows(err) || err == nil && factor.ConfirmedAt == nil {
		return id, apperr.Conflict("NO_TWO_STEP", "This person has not set up two-step verification. A new password is enough: “Forgot password” on the sign-in page.")
	}
	if err != nil {
		return id, err
	}
	if err := q.DropStaleRecoveries(ctx, dbgen.DropStaleRecoveriesParams{UserID: &person.ID}); err != nil {
		return id, err
	}
	id, err = q.AddRecovery(ctx, dbgen.AddRecoveryParams{Kind: twoStep, UserID: &person.ID, Reason: in.Reason, IdentityCheck: in.IdentityCheck, RequestedBy: p.UserID})
	if err != nil {
		return id, err
	}
	return id, write(ctx, q, id, person.ID, requested)
}

func (s *Service) askForAccount(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, in Request) (id uuid.UUID, err error) {
	account, err := q.GetTenant(ctx, *in.TenantID)
	if database.IsNoRows(err) || err == nil && account.Status == "closed" {
		return id, apperr.NotFound("customer account")
	}
	if err != nil {
		return id, err
	}
	admins, err := administrators(ctx, q, account.ID)
	if err != nil {
		return id, err
	}
	for _, a := range admins {
		if strings.EqualFold(a.Email, in.Email) {
			return id, apperr.Conflict("ALREADY_ADMINISTRATOR", "This person is an administrator of the account already.")
		}
	}
	if err := q.DropStaleRecoveries(ctx, dbgen.DropStaleRecoveriesParams{TenantID: &account.ID}); err != nil {
		return id, err
	}
	id, err = q.AddRecovery(ctx, dbgen.AddRecoveryParams{
		Kind: administrator, TenantID: &account.ID, AdminEmail: &in.Email, AdminName: &in.Name, Reason: in.Reason, IdentityCheck: in.IdentityCheck, RequestedBy: p.UserID,
	})
	if err != nil {
		return id, err
	}
	for _, a := range admins {
		if err := write(ctx, q, id, a.ID, requested); err != nil {
			return id, err
		}
	}
	return id, nil
}

// open loads a request that still waits for an answer.
func open(ctx context.Context, q *dbgen.Queries, id uuid.UUID) (dbgen.PlatformAccountRecovery, error) {
	r, err := q.LockRecovery(ctx, id)
	if database.IsNoRows(err) {
		return r.PlatformAccountRecovery, apperr.NotFound("request")
	}
	if err == nil && (r.Stale || r.PlatformAccountRecovery.Status != requested) {
		err = apperr.Conflict("INVALID_TRANSITION", "This request no longer waits for an answer.")
	}
	return r.PlatformAccountRecovery, err
}

// Approve is the second of two people. It lets the person in at once.
func (s *Service) Approve(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.decide(ctx, p, id, approved, func(q *dbgen.Queries, r dbgen.PlatformAccountRecovery) error {
		now, err := look(ctx, q, r)
		if err != nil {
			return err
		}
		if now.back {
			return apperr.Conflict("NOT_NEEDED", "They signed in with two-step verification after this was asked. Turn it down, and find out who asked.")
		}
		if now.waitsUntil != nil {
			return apperr.Conflict("TOO_EARLY", "The account still has an administrator, who has three days to answer.")
		}
		if r.Kind == twoStep {
			if err := s.people.LetBackIn(ctx, q, *r.UserID); err != nil {
				return err
			}
			accounts, err := q.ListAccountsOfPerson(ctx, *r.UserID)
			if err != nil {
				return err
			}
			for _, account := range accounts {
				if err := record(ctx, q, p, "recovery.two_step", &account, id, map[string]any{"user_id": *r.UserID}); err != nil {
					return err
				}
			}
			return write(ctx, q, id, *r.UserID, approved)
		}
		before, err := administrators(ctx, q, *r.TenantID)
		if err != nil {
			return err
		}
		if err := s.name(ctx, q, p, r); err != nil {
			return err
		}
		for _, a := range before {
			if err := write(ctx, q, id, a.ID, approved); err != nil {
				return err
			}
		}
		return nil
	})
}

// name makes somebody administrator, who may belong to the account in another role already.
func (s *Service) name(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, r dbgen.PlatformAccountRecovery) error {
	role := "tenant_admin"
	_, err := s.members.AddMemberTx(ctx, q, p.UserID, *r.TenantID, uuid.Nil, authorization.NewMember{Email: *r.AdminEmail, DisplayName: *r.AdminName, Roles: []string{role}})
	var known *apperr.Error
	if !errors.As(err, &known) || known.Code != "ALREADY_A_MEMBER" {
		if err != nil {
			return err
		}
	} else {
		u, err := q.GetUserByEmail(ctx, *r.AdminEmail)
		if err != nil {
			return err
		}
		if _, err := s.members.AssignTx(ctx, q, p.UserID, *r.TenantID, uuid.Nil, authorization.NewAssignment{UserID: u.ID, Role: role}); err != nil {
			return err
		}
	}
	u, err := q.GetUserByEmail(ctx, *r.AdminEmail)
	if err != nil {
		return err
	}
	// Someone new gets the invitation. Someone who signs in already has to hear it from us.
	if u.Status != "active" {
		return nil
	}
	return write(ctx, q, r.ID, u.ID, "named")
}

func (s *Service) Decline(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.decide(ctx, p, id, declined, func(*dbgen.Queries, dbgen.PlatformAccountRecovery) error { return nil })
}

func (s *Service) decide(ctx context.Context, p *authorization.Principal, id uuid.UUID, status string, then func(*dbgen.Queries, dbgen.PlatformAccountRecovery) error) error {
	if err := p.Require(authorization.RecoveryApprove, authorization.Resource{}); err != nil {
		return err
	}
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		r, err := open(ctx, q, id)
		if err != nil {
			return err
		}
		if r.RequestedBy == p.UserID {
			return apperr.Conflict("OWN_REQUEST", "A colleague has to decide about your request.")
		}
		if r.UserID != nil && *r.UserID == p.UserID || r.AdminEmail != nil && strings.EqualFold(*r.AdminEmail, p.Email) {
			return apperr.Conflict("ABOUT_YOU", "Somebody else has to decide, because this is about you.")
		}
		if err := q.DecideRecovery(ctx, dbgen.DecideRecoveryParams{Status: status, DecidedBy: p.UserID, ID: id}); err != nil {
			return err
		}
		if err := then(q, r); err != nil {
			return err
		}
		return record(ctx, q, p, "recovery."+map[string]string{approved: "approve", declined: "decline"}[status], r.TenantID, id, map[string]any{"kind": r.Kind})
	})
}

// Withdraw is for whoever asked.
func (s *Service) Withdraw(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	if err := p.Require(authorization.RecoveryRequest, authorization.Resource{}); err != nil {
		return err
	}
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		r, err := open(ctx, q, id)
		if err != nil {
			return err
		}
		if r.RequestedBy != p.UserID {
			return apperr.NotFound("request")
		}
		if err := q.WithdrawRecovery(ctx, id); err != nil {
			return err
		}
		return record(ctx, q, p, "recovery.withdraw", r.TenantID, id, nil)
	})
}

// record writes to the trail of the customer if it is about an account, and to ours otherwise.
func record(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action string, tenantID *uuid.UUID, id uuid.UUID, meta map[string]any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: tenantID, ActorID: &p.UserID, Action: action, ResourceType: "account_recovery", ResourceID: &id, Outcome: audit.Success, Metadata: meta,
	})
}

type letter struct {
	Kind   string    `json:"kind"`
	UserID uuid.UUID `json:"user_id"`
}

func write(ctx context.Context, q *dbgen.Queries, id, to uuid.UUID, kind string) error {
	return outbox.Add(ctx, q, outbox.Event{Type: eventLetter, AggregateType: "account_recovery", AggregateID: id, Payload: letter{kind, to}})
}

// Handlers returns the background jobs of this package.
func Handlers(sender mail.Sender, publicURL *url.URL) map[string]outbox.Handler {
	return map[string]outbox.Handler{eventLetter: {System: true, Run: func(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
		return send(ctx, q, sender, publicURL, e)
	}}}
}

func send(ctx context.Context, q *dbgen.Queries, sender mail.Sender, publicURL *url.URL, e dbgen.IntegrationsOutboxEvent) error {
	var l letter
	if err := json.Unmarshal(e.Payload, &l); err != nil {
		return err
	}
	user, err := q.GetUser(ctx, l.UserID)
	if err != nil {
		return err
	}
	row, err := q.LockRecovery(ctx, e.AggregateID)
	if err != nil {
		return err
	}
	r := row.PlatformAccountRecovery
	if user.PrimaryEmail == nil || user.Status != "active" {
		return nil
	}
	account := ""
	if r.TenantID != nil {
		t, err := q.GetTenant(ctx, *r.TenantID)
		if err != nil {
			return err
		}
		account = t.Name
	}
	subject, text, link := words(l.Kind, r, account)
	if subject == "" {
		return nil
	}
	return sender.Send(ctx, mail.Message{To: *user.PrimaryEmail, Subject: subject, Text: fmt.Sprintf("Hello %s,\n\n%s\n\n%s\n", user.DisplayName, text, publicURL.JoinPath(link))})
}

func words(kind string, r dbgen.PlatformAccountRecovery, account string) (subject, text, link string) {
	about := r.Kind == twoStep
	switch {
	case kind == "decide" && r.Status == requested:
		return "A request to let somebody back in waits for you",
			"A colleague asked to let somebody back in and wrote down how they checked who it is. Read it with care, and ask if you are not sure. You decide as the second person.", "recovery"
	case kind == requested && r.Status == requested && about:
		return "Somebody asked to remove your two-step verification",
			"Somebody told CommunityOS support that you lost your phone and your recovery codes. Two of our staff are checking this.\n\n" +
				"If it was not you, sign in as usual now. That stops the request. Then choose a new password.", "login"
	case kind == requested && r.Status == requested:
		return "Somebody asked for a new administrator of " + account,
			fmt.Sprintf("Somebody told CommunityOS support that %s needs a new administrator, because nobody who is one now can be reached. The new one would be %s.\n\n"+
				"If this is wrong, sign in within three days. That stops the request.", account, *r.AdminName), "login"
	case kind == approved && about:
		return "Your two-step verification was removed",
			"Two of our staff checked your request and removed your two-step verification. Your password no longer works either, and you were signed out everywhere. " +
				"Another email holds a link to choose a new password. It works for an hour. If it is too late, use “Forgot password”. Then set up two-step verification again.\n\n" +
				"If you did not ask for this, tell us at once and look after your mailbox first.", "forgot-password"
	case kind == approved:
		return account + " has a new administrator",
			fmt.Sprintf("Two of our staff made %s an administrator of %s, because nobody answered for three days. You are still an administrator too.", *r.AdminName, account), "login"
	case kind == "named":
		return "You are now an administrator of " + account, "You can invite people, choose the plan and give roles. Sign in as usual.", "login"
	}
	return "", "", ""
}
