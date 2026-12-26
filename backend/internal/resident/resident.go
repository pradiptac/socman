// Package resident keeps the register of people and organisations that a society deals with: owners,
// occupants and committee members, whether or not they have a login. See ADR-0008.
package resident

import (
	"context"
	"errors"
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
	contact := endpoint.Record{Param: "emergencyContactId", What: "emergency contact"}
	vehicle := endpoint.Record{Param: "vehicleId", What: "vehicle"}
	route := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.Permitted, Permission: permission, Handler: h}
	}
	view, manage := authorization.ResidentView, authorization.ResidentManage
	return []httpx.Route{
		route("GET", "/societies/{societyId}/residents", view, s.getResidents),
		route("POST", "/societies/{societyId}/residents", manage, endpoint.CreateOnce(society, s.Create)),
		route("GET", "/residents/{residentId}", view, endpoint.Get(resident, s.Resident)),
		route("PATCH", "/residents/{residentId}", manage, endpoint.Act(resident, s.Update)),
		route("POST", "/residents/{residentId}/invitation", manage, endpoint.Do(resident, s.Invite)),
		route("POST", "/societies/{societyId}/residents/invitations", manage, s.postInvitations),
		route("DELETE", "/residents/{residentId}/login", manage, endpoint.Do(resident, s.DetachLogin)),
		route("POST", "/residents/{residentId}/identity-checks", authorization.IdentityVerify, endpoint.Create(resident, s.CheckIdentity)),

		route("GET", "/me/resident", authorization.SelfView, endpoint.Mine(s.Self)),
		route("PATCH", "/me/resident", authorization.SelfManage, endpoint.MineAct(s.UpdateSelf)),
		route("PUT", "/me/resident/sharing", authorization.SelfManage, endpoint.MineAct(s.SetSharing)),
		route("GET", "/societies/{societyId}/directory", authorization.DirectoryView, s.getDirectory),

		route("GET", "/residents/{residentId}/emergency-contacts", authorization.EmergencyContactView, endpoint.Get(resident, s.EmergencyContacts)),
		route("POST", "/residents/{residentId}/emergency-contacts", authorization.EmergencyContactManage, endpoint.Create(resident, s.AddEmergencyContact)),
		route("PATCH", "/emergency-contacts/{emergencyContactId}", authorization.EmergencyContactManage, endpoint.Act(contact, s.UpdateEmergencyContact)),
		route("DELETE", "/emergency-contacts/{emergencyContactId}", authorization.EmergencyContactManage, endpoint.Do(contact, s.DeleteEmergencyContact)),

		route("GET", "/societies/{societyId}/vehicles", authorization.VehicleView, s.getVehicles),
		route("POST", "/societies/{societyId}/vehicles", authorization.VehicleManage, endpoint.Create(society, s.AddVehicle)),
		route("DELETE", "/vehicles/{vehicleId}", authorization.VehicleManage, endpoint.Do(vehicle, s.RemoveVehicle)),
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
	// IdentityCheck is the latest time that someone saw an identity document, or null.
	IdentityCheck *IdentityCheck `json:"identity_check"`
}

func (s *Service) Resident(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Resident, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := load(ctx, q, p, id, authorization.ResidentView)
		if err != nil {
			return err
		}
		units, err := listUnits(ctx, q, r.SocietyID, id)
		if err != nil {
			return err
		}
		check, err := latestCheck(ctx, q, id)
		login := map[string]string{"": "none", "pending": "invited"}[r.LoginStatus]
		if login == "" {
			login = "active"
		}
		out = Resident{r.ID, r.Kind, r.DisplayName, r.Email, r.Phone, login, r.Version, r.CreatedAt, units, check}
		return err
	})
	return out, err
}

func listUnits(ctx context.Context, q *dbgen.Queries, societyID, id uuid.UUID) ([]Link, error) {
	today, err := q.SocietyToday(ctx, societyID)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListResidentUnits(ctx, id)
	return httpx.Convert(rows, func(l dbgen.ListResidentUnitsRow) Link {
		current := l.VerificationStatus != "rejected" && !l.ValidFrom.Time.After(today.Time) && (!l.ValidUntil.Valid || l.ValidUntil.Time.After(today.Time))
		return Link{l.Relation, l.UnitID, l.UnitCode, l.BuildingName, l.ValidFrom, l.ValidUntil, l.VerificationStatus, current}
	}), err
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
			func() (uuid.UUID, error) { return Add(ctx, q, p, societyID, in) })
		return err
	})
	return id, err
}

// Add puts someone on the register, for a module that has checked the details and the permission.
func Add(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, societyID uuid.UUID, in NewResident) (uuid.UUID, error) {
	r, err := q.CreateResident(ctx, dbgen.CreateResidentParams{
		TenantID: p.TenantID, SocietyID: societyID, Kind: in.Kind, DisplayName: in.DisplayName,
		Email: in.Email, Phone: in.Phone, CreatedBy: &p.UserID,
	})
	if err != nil {
		return uuid.Nil, err
	}
	return r.ID, record(ctx, q, p, "resident.create", r.SocietyID, r.ID, map[string]any{"kind": in.Kind})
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

// Invited says how far the invitations of a society have come.
type Invited struct {
	Invited int           `json:"invited"`
	Skipped []SkippedOver `json:"skipped"`
	// Next asks for the next portion. It is null when everyone had their turn.
	Next *uuid.UUID `json:"next"`
}

// InviteFrom asks for the portion after a person. Leave it out to begin.
type InviteFrom struct {
	After uuid.UUID `json:"after"`
}

type SkippedOver struct {
	ResidentID uuid.UUID `json:"resident_id"`
	Name       string    `json:"name"`
	Reason     string    `json:"reason"`
}

// invitePortion is how many people one request invites, so that it ends in good time.
const invitePortion = 50

func (s *Service) postInvitations(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "societyId", "society")
	if err != nil {
		return err
	}
	in, err := httpx.Decode[InviteFrom](w, r)
	if err != nil {
		return err
	}
	out, err := s.InviteAll(r.Context(), authorization.FromContext(r.Context()), id, in.After)
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusOK, out)
}

// InviteAll invites everyone who has an email address and no login, a portion at a time.
func (s *Service) InviteAll(ctx context.Context, p *authorization.Principal, societyID, after uuid.UUID) (Invited, error) {
	out := Invited{Skipped: []SkippedOver{}}
	var people []dbgen.ListPeopleToInviteRow
	if err := s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.ResidentManage, tenancy.At(society)); err != nil {
			return err
		}
		people, err = q.ListPeopleToInvite(ctx, dbgen.ListPeopleToInviteParams{SocietyID: societyID, After: after, RowLimit: invitePortion})
		return err
	}); err != nil {
		return out, err
	}
	for _, r := range people {
		err := s.Invite(ctx, p, r.ID)
		var refused *apperr.Error
		switch {
		case err == nil:
			out.Invited++
		case errors.As(err, &refused) && refused.Status < 500:
			out.Skipped = append(out.Skipped, SkippedOver{r.ID, r.DisplayName, refused.Message})
		default:
			return out, err
		}
	}
	if len(people) == invitePortion {
		out.Next = &people[len(people)-1].ID
	}
	return out, nil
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
		// They can no longer change what neighbours see, so nothing is shown.
		if err := q.WithdrawConsentsExcept(ctx, dbgen.WithdrawConsentsExceptParams{ResidentID: id, Purposes: []string{}}); err != nil {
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

// load reads a record and checks the permission on it. Someone who cannot see the register does not learn
// whether another person is on it.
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
	if err := p.Require(permission, at); err != nil {
		if errors.Is(err, apperr.Forbidden("")) && !p.Holds(authorization.ResidentView, at) {
			return r, apperr.NotFound("person")
		}
		return r, err
	}
	return r, nil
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
