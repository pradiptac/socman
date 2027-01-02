// Package support lets our own staff look into a society, after its account has agreed, for some hours, and
// without changing anything. The server records each thing they open. See ADR-0031.
package support

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/mail"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

const (
	requested = "requested"
	approved  = "approved"
	declined  = "declined"

	// MaxHours is the longest that a customer can agree to at once.
	MaxHours = 24

	eventLetter = "support.letter"
)

type Service struct {
	db    *database.DB
	store document.Store
	shelf document.Shelf
}

func NewService(db *database.DB, files document.Store) *Service {
	return &Service{db, files, document.NewShelf(db, files)}
}

var (
	account = endpoint.Record{Param: "tenantId", What: "customer account"}
	access  = endpoint.Record{Param: "accessId", What: "request"}
)

func (s *Service) Routes() []httpx.Route {
	route := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.Permitted, Permission: permission, Handler: h}
	}
	view, ask := authorization.SupportView, authorization.SupportRequest
	ours, decide := authorization.SupportAccessView, authorization.SupportAccessDecide
	return append(s.problemRoutes(), []httpx.Route{
		route("GET", "/platform/support-access", view, s.getAll),
		route("GET", "/platform/support-access/{accessId}/looks", view, endpoint.Get(access, s.Looks)),
		route("GET", "/platform/tenants/{tenantId}/societies", ask, endpoint.Get(account, s.Societies)),
		route("POST", "/platform/tenants/{tenantId}/support-access", ask, endpoint.Create(account, s.Ask)),
		route("POST", "/platform/support-access/{accessId}/end", ask, endpoint.Do(access, s.Leave)),

		route("GET", "/tenants/{tenantId}/support-access", ours, endpoint.Page(account, s.Ours)),
		route("GET", "/support-access/{accessId}/looks", ours, endpoint.Get(access, s.OurLooks)),
		route("POST", "/support-access/{accessId}/approve", decide, endpoint.Do(access, s.Approve)),
		route("POST", "/support-access/{accessId}/decline", decide, endpoint.Do(access, s.Decline)),
		route("POST", "/support-access/{accessId}/end", decide, endpoint.Do(access, s.End)),
	}...)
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

// Access is a request to look into a society, and what came of it.
type Access struct {
	ID              uuid.UUID  `json:"id"`
	TenantID        uuid.UUID  `json:"tenant_id"`
	TenantName      string     `json:"tenant_name"`
	SocietyID       uuid.UUID  `json:"society_id"`
	SocietyName     string     `json:"society_name"`
	RequestedByName string     `json:"requested_by_name"`
	Mine            bool       `json:"mine"`
	Reason          string     `json:"reason"`
	Hours           int16      `json:"hours"`
	RequestedAt     time.Time  `json:"requested_at"`
	Status          string     `json:"status"`
	DecidedByName   *string    `json:"decided_by_name"`
	DecidedAt       *time.Time `json:"decided_at"`
	ExpiresAt       *time.Time `json:"expires_at"`
	EndedAt         *time.Time `json:"ended_at"`
	Looks           int64      `json:"looks"`
}

func (s *Service) list(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, tenantID *uuid.UUID, c httpx.Cursor) (httpx.PageOf[Access], error) {
	rows, err := q.ListSupportAccess(ctx, dbgen.ListSupportAccessParams{TenantID: tenantID, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
	return httpx.NewPage(rows, c,
		func(r dbgen.ListSupportAccessRow) (time.Time, uuid.UUID) {
			return r.PlatformSupportAccess.RequestedAt, r.PlatformSupportAccess.ID
		},
		func(r dbgen.ListSupportAccessRow) Access {
			a := r.PlatformSupportAccess
			status := a.Status
			if r.Over {
				// Nobody has to end it: the time was up.
				status = "over"
			}
			return Access{
				a.ID, a.TenantID, r.TenantName, a.SocietyID, r.SocietyName, r.RequestedByName, a.RequestedBy == p.UserID, a.Reason, a.Hours, a.RequestedAt,
				status, r.DecidedByName, a.DecidedAt, a.ExpiresAt, a.EndedAt, r.Looks,
			}
		}), err
}

func (s *Service) All(ctx context.Context, p *authorization.Principal, c httpx.Cursor) (page httpx.PageOf[Access], err error) {
	if err := p.Require(authorization.SupportView, authorization.Resource{}); err != nil {
		return page, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) (err error) {
		page, err = s.list(ctx, q, p, nil, c)
		return err
	})
	return page, err
}

func (s *Service) Ours(ctx context.Context, p *authorization.Principal, tenantID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[Access], err error) {
	if tenantID != p.TenantID {
		return page, apperr.NotFound("customer account")
	}
	if err := p.Require(authorization.SupportAccessView, p.Here()); err != nil {
		return page, err
	}
	err = s.db.TenantTx(ctx, tenantID, func(q *dbgen.Queries) (err error) {
		page, err = s.list(ctx, q, p, &tenantID, c)
		return err
	})
	return page, err
}

// Look is something that was opened.
type Look struct {
	At   time.Time `json:"at"`
	What string    `json:"what"`
}

func looks(ctx context.Context, q *dbgen.Queries, id uuid.UUID) ([]Look, error) {
	rows, err := q.ListSupportLooks(ctx, &id)
	return httpx.Convert(rows, func(r dbgen.ListSupportLooksRow) Look { return Look{r.OccurredAt, r.What} }), err
}

func (s *Service) Looks(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out []Look, err error) {
	if err := p.Require(authorization.SupportView, authorization.Resource{}); err != nil {
		return nil, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		if _, err := load(ctx, q, id); err != nil {
			return err
		}
		out, err = looks(ctx, q, id)
		return err
	})
	return out, err
}

func (s *Service) OurLooks(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out []Look, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		a, err := load(ctx, q, id)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.SupportAccessView, at(p, a)); err != nil {
			return err
		}
		out, err = looks(ctx, q, id)
		return err
	})
	return out, err
}

func load(ctx context.Context, q *dbgen.Queries, id uuid.UUID) (dbgen.LockSupportAccessRow, error) {
	a, err := q.LockSupportAccess(ctx, id)
	if database.IsNoRows(err) {
		return a, apperr.NotFound("request")
	}
	return a, err
}

// at is where the request sits. The account decides, also when somebody works in one of its societies.
func at(p *authorization.Principal, a dbgen.LockSupportAccessRow) authorization.Resource {
	return authorization.Resource{ID: a.PlatformSupportAccess.ID, TenantID: a.PlatformSupportAccess.TenantID, SocietyID: p.SocietyID}
}

// Place is a society that somebody can ask to look into.
type Place struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

func (s *Service) Societies(ctx context.Context, p *authorization.Principal, tenantID uuid.UUID) (out []Place, err error) {
	if err := p.Require(authorization.SupportRequest, authorization.Resource{}); err != nil {
		return nil, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		rows, err := q.ListSocietyNames(ctx, tenantID)
		out = httpx.Convert(rows, func(r dbgen.ListSocietyNamesRow) Place { return Place(r) })
		return err
	})
	return out, err
}

type Request struct {
	SocietyID uuid.UUID `json:"society_id"`
	Reason    string    `json:"reason"`
	Hours     int16     `json:"hours"`
}

// Ask sends the request to the administrators of the account. Nothing is open until one of them agrees.
func (s *Service) Ask(ctx context.Context, p *authorization.Principal, tenantID uuid.UUID, in Request) (id uuid.UUID, err error) {
	if err := p.Require(authorization.SupportRequest, authorization.Resource{}); err != nil {
		return id, err
	}
	var v validate.Validator
	v.Text("reason", in.Reason, 500)
	v.Check(in.Hours >= 1 && in.Hours <= MaxHours, "hours", "Enter 1 to 24 hours.")
	if err := v.Err(); err != nil {
		return id, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		society, err := q.GetSociety(ctx, in.SocietyID)
		if database.IsNoRows(err) || err == nil && (society.TenantID != tenantID || society.Status == "archived") {
			return apperr.NotFound("society")
		}
		if err != nil {
			return err
		}
		// Otherwise what they do there as a resident or a member would count as support.
		belongs, err := q.BelongsHere(ctx, dbgen.BelongsHereParams{UserID: p.UserID, SocietyID: in.SocietyID})
		if err != nil {
			return err
		}
		if belongs {
			return apperr.Conflict("ALREADY_IN", "You can already open this society.")
		}
		deciders, err := q.ListAccountPeople(ctx, dbgen.ListAccountPeopleParams{Permission: authorization.SupportAccessDecide, TenantID: &tenantID})
		if err != nil {
			return err
		}
		if len(deciders) == 0 {
			return apperr.Conflict("NOBODY_DECIDES", "This account has no administrator who could agree.")
		}
		id, err = q.AddSupportAccess(ctx, dbgen.AddSupportAccessParams{
			TenantID: tenantID, SocietyID: in.SocietyID, RequestedBy: p.UserID, Reason: strings.TrimSpace(in.Reason), Hours: in.Hours,
		})
		if database.IsUniqueViolation(err) {
			return apperr.Conflict("ALREADY_ASKED", "You have already asked. The request still waits for an answer.")
		}
		if err != nil {
			return err
		}
		if err := record(ctx, q, p, "support.ask", tenantID, in.SocietyID, id, map[string]any{"hours": in.Hours, "reason": strings.TrimSpace(in.Reason)}); err != nil {
			return err
		}
		for _, d := range deciders {
			if d.ID == p.UserID {
				continue
			}
			if err := write(ctx, q, tenantID, d.ID, id, requested); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

func (s *Service) Approve(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.decide(ctx, p, id, approved)
}

func (s *Service) Decline(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.decide(ctx, p, id, declined)
}

func (s *Service) decide(ctx context.Context, p *authorization.Principal, id uuid.UUID, status string) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := load(ctx, q, id)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.SupportAccessDecide, at(p, r)); err != nil {
			return err
		}
		a := r.PlatformSupportAccess
		if a.RequestedBy == p.UserID {
			return apperr.Conflict("OWN_REQUEST", "Somebody else has to decide about your request.")
		}
		if a.Status != requested || r.Stale {
			return apperr.Conflict("INVALID_TRANSITION", "This request no longer waits for an answer.")
		}
		if err := q.DecideSupportAccess(ctx, dbgen.DecideSupportAccessParams{Status: status, DecidedBy: p.UserID, ID: id}); err != nil {
			return err
		}
		if err := record(ctx, q, p, "support."+map[string]string{approved: "approve", declined: "decline"}[status], a.TenantID, a.SocietyID, id, map[string]any{"hours": a.Hours}); err != nil {
			return err
		}
		return write(ctx, q, a.TenantID, a.RequestedBy, id, status)
	})
}

// End stops a look before its time. Nobody can get back in without a new request.
func (s *Service) End(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := load(ctx, q, id)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.SupportAccessDecide, at(p, r)); err != nil {
			return err
		}
		return finish(ctx, q, p, r)
	})
}

// Leave is for whoever asked: they are done, or no longer need it.
func (s *Service) Leave(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	if err := p.Require(authorization.SupportRequest, authorization.Resource{}); err != nil {
		return err
	}
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		r, err := load(ctx, q, id)
		if err != nil {
			return err
		}
		a := r.PlatformSupportAccess
		if a.RequestedBy != p.UserID {
			return apperr.NotFound("request")
		}
		if a.Status == requested {
			if err := q.WithdrawSupportAccess(ctx, id); err != nil {
				return err
			}
			return record(ctx, q, p, "support.withdraw", a.TenantID, a.SocietyID, id, nil)
		}
		return finish(ctx, q, p, r)
	})
}

func finish(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, r dbgen.LockSupportAccessRow) error {
	a := r.PlatformSupportAccess
	if a.Status != approved || r.Over {
		return apperr.Conflict("INVALID_TRANSITION", "This is already over.")
	}
	if err := q.EndSupportAccess(ctx, dbgen.EndSupportAccessParams{EndedBy: p.UserID, ID: a.ID}); err != nil {
		return err
	}
	return record(ctx, q, p, "support.end", a.TenantID, a.SocietyID, a.ID, nil)
}

// record writes to the trail of the customer, whose matter this is.
func record(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action string, tenantID, societyID, id uuid.UUID, meta map[string]any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: &tenantID, SocietyID: &societyID, ActorID: &p.UserID, Action: action, ResourceType: "support_access", ResourceID: &id, Outcome: audit.Success, Metadata: meta,
	})
}

type letter struct {
	Kind   string    `json:"kind"`
	UserID uuid.UUID `json:"user_id"`
}

func write(ctx context.Context, q *dbgen.Queries, tenantID, to, id uuid.UUID, kind string) error {
	return outbox.Add(ctx, q, outbox.Event{TenantID: &tenantID, Type: eventLetter, AggregateType: "support_access", AggregateID: id, Payload: letter{kind, to}})
}

// Handlers returns the background jobs of this package. Whoever asked is not in the account of the customer.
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
	r, err := load(ctx, q, e.AggregateID)
	if err != nil {
		return err
	}
	a := r.PlatformSupportAccess
	if user.PrimaryEmail == nil || user.Status == "suspended" || user.Status == "deleted" || a.Status != l.Kind {
		return nil
	}
	society, err := q.GetSociety(ctx, a.SocietyID)
	if err != nil {
		return err
	}
	who, err := q.GetUser(ctx, a.RequestedBy)
	if err != nil {
		return err
	}
	subject, text, link := "", "", publicURL.JoinPath("support-access")
	switch l.Kind {
	case requested:
		subject = "CommunityOS support asks to look into " + society.Name
		text = fmt.Sprintf("%s from CommunityOS support asks to look into %s for %s. The reason:\n\n%s\n\nThey can only look, not change anything, and you see what they opened. "+
			"Nothing is open until you or another administrator agrees. If you did not expect this, decline it.", who.DisplayName, society.Name, hours(a.Hours), a.Reason)
	case approved:
		subject = "You can look into " + society.Name
		text = fmt.Sprintf("The customer agreed. You can look into %s for %s. Everything you open is recorded.", society.Name, hours(a.Hours))
		link = publicURL.JoinPath("support")
	case declined:
		subject = "You cannot look into " + society.Name
		text = "The customer declined your request to look into " + society.Name + "."
		link = publicURL.JoinPath("support")
	}
	return sender.Send(ctx, mail.Message{To: *user.PrimaryEmail, Subject: subject, Text: fmt.Sprintf("Hello %s,\n\n%s\n\n%s\n", user.DisplayName, text, link)})
}

func hours(n int16) string {
	if n == 1 {
		return "1 hour"
	}
	return fmt.Sprintf("%d hours", n)
}
