// Package resident keeps the register of people and organisations that a society deals with: owners,
// occupants and committee members, whether or not they have a login. See ADR-0008.
package resident

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

type Service struct {
	db     *database.DB
	logins *authorization.Service
}

func NewService(db *database.DB, logins *authorization.Service) *Service {
	return &Service{db: db, logins: logins}
}

func (s *Service) Routes() []httpx.Route {
	society := endpoint.Record{Param: "societyId", What: "society"}
	resident := endpoint.Record{Param: "residentId", What: "person"}
	view, manage := authorization.ResidentView, authorization.ResidentManage
	return []httpx.Route{
		{Method: "GET", Path: "/societies/{societyId}/residents", Access: httpx.Permitted, Permission: view, Handler: s.getResidents},
		{Method: "POST", Path: "/societies/{societyId}/residents", Access: httpx.Permitted, Permission: manage, Handler: endpoint.CreateOnce(society, s.Create)},
		{Method: "GET", Path: "/residents/{residentId}", Access: httpx.Permitted, Permission: view, Handler: endpoint.Get(resident, s.Resident)},
		{Method: "PATCH", Path: "/residents/{residentId}", Access: httpx.Permitted, Permission: manage, Handler: endpoint.Act(resident, s.Update)},
		{Method: "POST", Path: "/residents/{residentId}/invitation", Access: httpx.Permitted, Permission: manage, Handler: endpoint.Do(resident, s.Invite)},
		{Method: "DELETE", Path: "/residents/{residentId}/login", Access: httpx.Permitted, Permission: manage, Handler: endpoint.Do(resident, s.DetachLogin)},
	}
}

type ListItem struct {
	ID          uuid.UUID `json:"id"`
	Kind        string    `json:"kind"`
	DisplayName string    `json:"display_name"`
	Email       *string   `json:"email"`
	Phone       *string   `json:"phone"`
	HasLogin    bool      `json:"has_login"`
	// CurrentUnits lists the units they own or live in today, separated by commas.
	CurrentUnits string `json:"current_units"`
}

func (s *Service) getResidents(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "societyId", "society")
	if err != nil {
		return err
	}
	c, err := httpx.ParseNameCursor(r)
	if err != nil {
		return err
	}
	page, err := s.List(r.Context(), authorization.FromContext(r.Context()), id, strings.TrimSpace(r.URL.Query().Get("search")), c)
	if err != nil {
		return err
	}
	return httpx.Page(w, r, page)
}

// List returns the register in the order of names. The search looks at names and email addresses.
func (s *Service) List(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, search string, c httpx.NameCursor) (page httpx.PageOf[ListItem], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if err := inSociety(ctx, q, p, societyID, authorization.ResidentView); err != nil {
			return err
		}
		today, err := q.SocietyToday(ctx, societyID)
		if err != nil {
			return err
		}
		rows, err := q.ListResidents(ctx, dbgen.ListResidentsParams{
			Today: today, SocietyID: societyID, AfterName: c.AfterName, AfterID: c.AfterID, Search: search, RowLimit: c.Fetch(),
		})
		page = httpx.NewNamePage(rows, c,
			func(r dbgen.ListResidentsRow) (string, uuid.UUID) { return r.DisplayName, r.ID },
			func(r dbgen.ListResidentsRow) ListItem {
				return ListItem{r.ID, r.Kind, r.DisplayName, r.Email, r.Phone, r.HasLogin, r.CurrentUnits}
			})
		return err
	})
	return page, err
}

// Link is one connection between a person and a unit, now or in the past.
type Link struct {
	// Relation is "owner" or the place in the household.
	Relation           string      `json:"relation"`
	UnitID             uuid.UUID   `json:"unit_id"`
	UnitCode           string      `json:"unit_code"`
	BuildingName       string      `json:"building_name"`
	ValidFrom          pgtype.Date `json:"valid_from"`
	ValidUntil         pgtype.Date `json:"valid_until"`
	VerificationStatus string      `json:"verification_status"`
	Current            bool        `json:"current"`
}

type Resident struct {
	ID          uuid.UUID `json:"id"`
	Kind        string    `json:"kind"`
	DisplayName string    `json:"display_name"`
	Email       *string   `json:"email"`
	Phone       *string   `json:"phone"`
	// Login is none, invited or active.
	Login     string    `json:"login"`
	Version   int32     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	Units     []Link    `json:"units"`
}

func (s *Service) Resident(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Resident, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := load(ctx, q, p, id, authorization.ResidentView)
		if err != nil {
			return err
		}
		today, err := q.SocietyToday(ctx, r.SocietyID)
		if err != nil {
			return err
		}
		rows, err := q.ListResidentUnits(ctx, id)
		login := map[string]string{"": "none", "pending": "invited"}[r.LoginStatus]
		if login == "" {
			login = "active"
		}
		out = Resident{
			r.ID, r.Kind, r.DisplayName, r.Email, r.Phone, login, r.Version, r.CreatedAt,
			httpx.Convert(rows, func(l dbgen.ListResidentUnitsRow) Link {
				current := l.VerificationStatus != "rejected" && !l.ValidFrom.Time.After(today.Time) && (!l.ValidUntil.Valid || l.ValidUntil.Time.After(today.Time))
				return Link{l.Relation, l.UnitID, l.UnitCode, l.BuildingName, l.ValidFrom, l.ValidUntil, l.VerificationStatus, current}
			}),
		}
		return err
	})
	return out, err
}

type Details struct {
	DisplayName string  `json:"display_name"`
	Email       *string `json:"email"`
	Phone       *string `json:"phone"`
}

func (in *Details) check(v *validate.Validator) {
	in.DisplayName, in.Email, in.Phone = strings.TrimSpace(in.DisplayName), validate.Clean(in.Email), validate.Clean(in.Phone)
	v.Text("display_name", in.DisplayName, 120)
	if in.Email != nil {
		v.Email("email", *in.Email)
	}
	v.Optional("phone", in.Phone, 30)
}

type NewResident struct {
	Kind string `json:"kind"`
	Details
}

func (s *Service) Create(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewResident, key string) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if err := inSociety(ctx, q, p, societyID, authorization.ResidentManage); err != nil {
			return err
		}
		var v validate.Validator
		v.OneOf("kind", in.Kind, "person", "organisation")
		in.check(&v)
		if err := v.Err(); err != nil {
			return err
		}
		id, err = idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: "resident.create", TenantID: &p.TenantID, ActorID: p.UserID, Input: []any{societyID, in}},
			func() (uuid.UUID, error) {
				r, err := q.CreateResident(ctx, dbgen.CreateResidentParams{
					TenantID: p.TenantID, SocietyID: societyID, Kind: in.Kind, DisplayName: in.DisplayName,
					Email: in.Email, Phone: in.Phone, CreatedBy: &p.UserID,
				})
				if err != nil {
					return uuid.Nil, err
				}
				return r.ID, record(ctx, q, p, "resident.create", r.SocietyID, r.ID, map[string]any{"kind": in.Kind})
			})
		return err
	})
	return id, err
}

type Change struct {
	Details
	Version int32 `json:"version"`
}

func (s *Service) Update(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Change) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		before, err := load(ctx, q, p, id, authorization.ResidentManage)
		if err != nil {
			return err
		}
		var v validate.Validator
		in.check(&v)
		if err := v.Err(); err != nil {
			return err
		}
		if _, err := q.UpdateResident(ctx, dbgen.UpdateResidentParams{DisplayName: in.DisplayName, Email: in.Email, Phone: in.Phone, ID: id, Version: in.Version}); database.IsNoRows(err) {
			return apperr.StaleVersion()
		} else if err != nil {
			return err
		}
		// Only which fields changed: the trail is permanent and these are personal details.
		fields := []string{}
		for name := range audit.Changes("display_name", before.DisplayName, in.DisplayName, "email", text(before.Email), text(in.Email), "phone", text(before.Phone), text(in.Phone)) {
			fields = append(fields, name)
		}
		return record(ctx, q, p, "resident.update", before.SocietyID, id, map[string]any{"fields": fields})
	})
}

// Invite gives a person a login, or connects the one they have with the same email address. What they
// can see follows from the units they own or live in, day by day.
func (s *Service) Invite(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.logins.RegisterLogin(ctx, p, func(q *dbgen.Queries, register authorization.Register) error {
		r, err := load(ctx, q, p, id, authorization.ResidentManage)
		if err != nil {
			return err
		}
		if _, err := q.LockResident(ctx, id); err != nil {
			return err
		}
		if r, err = q.GetResident(ctx, id); err != nil {
			return err
		}
		switch {
		case r.Kind != "person":
			return apperr.Conflict("NOT_A_PERSON", "Only a person can have a login. Add the person who acts for this organisation.")
		case r.Email == nil:
			return apperr.Conflict("NO_EMAIL", "Add an email address first. The invitation goes there.")
		case r.UserID != nil && r.LoginStatus != "pending":
			return apperr.Conflict("ALREADY_HAS_LOGIN", "This person already has a login.")
		}
		userID, err := register(*r.Email, r.DisplayName)
		if err != nil {
			return err
		}
		if err := q.SetResidentLogin(ctx, dbgen.SetResidentLoginParams{UserID: &userID, ID: id}); database.IsUniqueViolation(err) {
			return apperr.Conflict("LOGIN_IN_USE", "Someone else in this register already uses the login with this email address.")
		} else if err != nil {
			return err
		}
		return record(ctx, q, p, "resident.invite", r.SocietyID, id, map[string]any{"user_id": userID})
	})
}

// DetachLogin stops a person's access as a resident at once. The login itself stays, for other places.
func (s *Service) DetachLogin(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := load(ctx, q, p, id, authorization.ResidentManage)
		if err != nil {
			return err
		}
		if r.UserID == nil {
			return nil
		}
		// Recorded first, while the person is still visible from this account.
		if err := record(ctx, q, p, "resident.detach_login", r.SocietyID, id, map[string]any{"user_id": r.UserID}); err != nil {
			return err
		}
		return q.SetResidentLogin(ctx, dbgen.SetResidentLoginParams{ID: id})
	})
}

func inSociety(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) error {
	society, err := tenancy.LoadSociety(ctx, q, p, id)
	if err != nil {
		return err
	}
	return p.Require(permission, tenancy.At(society))
}

func load(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetResidentRow, error) {
	r, err := q.GetResident(ctx, id)
	if database.IsNoRows(err) || err == nil && (r.TenantID != p.TenantID || p.SocietyID != uuid.Nil && p.SocietyID != r.SocietyID) {
		return r, apperr.NotFound("person")
	}
	if err != nil {
		return r, err
	}
	at := authorization.Resource{ID: r.ID, TenantID: r.TenantID, SocietyID: r.SocietyID}
	if r.UserID != nil {
		at.Owners = []uuid.UUID{*r.UserID}
	}
	return r, p.Require(permission, at)
}

func record(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action string, societyID, id uuid.UUID, meta map[string]any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: &p.TenantID, SocietyID: &societyID, ActorID: &p.UserID, Action: action,
		ResourceType: "resident", ResourceID: &id, Outcome: audit.Success, Metadata: meta,
	})
}

func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
