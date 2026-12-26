// Package security runs the gates of a society: guards on shift, visitors and the passes that residents
// give them, household help, parcels and incidents. See ADR-0014, and ADR-0015 for work without a
// connection.
package security

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

type Service struct {
	db     *database.DB
	box    *secure.Box
	signer *secure.Signer
}

func NewService(db *database.DB, box *secure.Box, signer *secure.Signer) *Service {
	return &Service{db: db, box: box, signer: signer}
}

func (s *Service) Routes() []httpx.Route {
	society := endpoint.Record{Param: "societyId", What: "society"}
	gate := endpoint.Record{Param: "gateId", What: "gate"}
	shift := endpoint.Record{Param: "shiftId", What: "shift"}
	unit := endpoint.Record{Param: "unitId", What: "unit"}
	pass := endpoint.Record{Param: "passId", What: "pass"}
	visit := endpoint.Record{Param: "visitId", What: "visit"}
	event := endpoint.Record{Param: "eventId", What: "event"}
	helper := endpoint.Record{Param: "helperId", What: "person"}
	engagement := endpoint.Record{Param: "engagementId", What: "entry"}
	entry := endpoint.Record{Param: "blocklistEntryId", What: "entry"}
	parcel := endpoint.Record{Param: "parcelId", What: "parcel"}
	incident := endpoint.Record{Param: "incidentId", What: "incident"}
	device := endpoint.Record{Param: "deviceId", What: "device"}
	card := endpoint.Record{Param: "cardId", What: "card"}
	route := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.Permitted, Permission: permission, Handler: h}
	}
	return []httpx.Route{
		route("GET", "/societies/{societyId}/gates", authorization.GateView, endpoint.Get(society, s.Gates)),
		route("POST", "/societies/{societyId}/gates", authorization.GateManage, endpoint.Create(society, s.AddGate)),
		route("PATCH", "/gates/{gateId}", authorization.GateManage, endpoint.Act(gate, s.UpdateGate)),

		route("GET", "/me/shift", authorization.EntryRecord, endpoint.Mine(s.MyShift)),
		route("POST", "/gates/{gateId}/shifts", authorization.EntryRecord, endpoint.Do(gate, s.StartShift)),
		route("POST", "/me/shift/end", authorization.EntryRecord, endpoint.MineAct(s.EndMyShift)),
		route("GET", "/societies/{societyId}/shifts", authorization.ShiftView, endpoint.Page(society, s.Shifts)),
		route("POST", "/shifts/{shiftId}/end", authorization.ShiftManage, endpoint.Do(shift, s.EndShift)),

		route("GET", "/gates/{gateId}/desk", authorization.GateEventView, endpoint.Get(gate, s.Desk)),
		route("GET", "/gates/{gateId}/units", authorization.EntryRecord, s.getGateUnits),
		route("POST", "/gates/{gateId}/checks", authorization.EntryRecord, endpoint.Change(gate, s.Check)),
		route("POST", "/gates/{gateId}/walk-ins", authorization.EntryRecord, endpoint.CreateOnce(gate, s.AskHousehold)),
		route("POST", "/gates/{gateId}/calls", authorization.EntryRecord, endpoint.Change(gate, s.CallHousehold)),
		route("POST", "/gates/{gateId}/entries", authorization.EntryRecord, endpoint.CreateOnce(gate, s.Enter)),
		route("POST", "/gates/{gateId}/overrides", authorization.EntryRecord, endpoint.CreateOnce(gate, s.Override)),
		route("POST", "/gates/{gateId}/exits", authorization.ExitRecord, endpoint.Act(gate, s.Leave)),
		route("POST", "/gates/{gateId}/refusals", authorization.EntryRecord, endpoint.Act(gate, s.TurnAway)),

		route("GET", "/societies/{societyId}/visitor-passes", authorization.PassView, endpoint.Page(society, s.Passes)),
		route("POST", "/units/{unitId}/visitor-passes", authorization.PassCreate, endpoint.Make(unit, s.CreatePass)),
		route("GET", "/visitor-passes/{passId}", authorization.PassView, endpoint.Get(pass, s.Pass)),
		route("POST", "/visitor-passes/{passId}/code", authorization.PassCreate, endpoint.Get(pass, s.RenewPassCode)),
		route("POST", "/visitor-passes/{passId}/revoke", authorization.PassCreate, endpoint.Do(pass, s.RevokePass)),

		route("GET", "/societies/{societyId}/visits", authorization.PassView, s.getVisits),
		route("GET", "/visits/{visitId}", authorization.PassView, endpoint.Get(visit, s.Visit)),
		route("POST", "/visits/{visitId}/approve", authorization.PassApprove, endpoint.Act(visit, s.ApproveVisit)),
		route("POST", "/visits/{visitId}/deny", authorization.PassApprove, endpoint.Act(visit, s.DenyVisit)),

		route("GET", "/societies/{societyId}/gate-events", authorization.GateEventView, s.getEvents),
		route("POST", "/gate-events/{eventId}/review", authorization.OverrideReview, endpoint.Act(event, s.ReviewEvent)),

		route("GET", "/societies/{societyId}/helpers", authorization.HelperView, endpoint.Page(society, s.Helpers)),
		route("POST", "/units/{unitId}/helpers", authorization.HelperManage, endpoint.Make(unit, s.AddHelper)),
		route("GET", "/helpers/{helperId}", authorization.HelperView, endpoint.Get(helper, s.Helper)),
		route("POST", "/helpers/{helperId}/code", authorization.HelperManage, endpoint.Get(helper, s.RenewHelperCode)),
		route("POST", "/helpers/{helperId}/block", authorization.BlocklistManage, endpoint.Act(helper, s.BlockHelper)),
		route("POST", "/helpers/{helperId}/unblock", authorization.BlocklistManage, endpoint.Do(helper, s.UnblockHelper)),
		route("POST", "/helper-engagements/{engagementId}/end", authorization.HelperManage, endpoint.Do(engagement, s.EndEngagement)),

		route("GET", "/societies/{societyId}/blocklist", authorization.BlocklistManage, endpoint.Get(society, s.Blocklist)),
		route("POST", "/societies/{societyId}/blocklist", authorization.BlocklistManage, endpoint.Create(society, s.AddToBlocklist)),
		route("DELETE", "/blocklist/{blocklistEntryId}", authorization.BlocklistManage, endpoint.Do(entry, s.RemoveFromBlocklist)),

		route("GET", "/societies/{societyId}/parcels", authorization.ParcelView, endpoint.Page(society, s.Parcels)),
		route("GET", "/gates/{gateId}/parcels", authorization.ParcelView, endpoint.Page(gate, s.GateParcels)),
		route("POST", "/gates/{gateId}/parcels", authorization.ParcelRecord, endpoint.CreateOnce(gate, s.ReceiveParcel)),
		route("POST", "/parcels/{parcelId}/hand-over", authorization.ParcelRecord, endpoint.Act(parcel, s.HandOverParcel)),
		route("POST", "/parcels/{parcelId}/return", authorization.ParcelRecord, endpoint.Act(parcel, s.ReturnParcel)),

		route("GET", "/societies/{societyId}/incidents", authorization.IncidentView, endpoint.Page(society, s.Incidents)),
		route("POST", "/societies/{societyId}/incidents", authorization.IncidentCreate, endpoint.CreateOnce(society, s.ReportIncident)),
		route("GET", "/incidents/{incidentId}", authorization.IncidentView, endpoint.Get(incident, s.Incident)),
		route("POST", "/incidents/{incidentId}/updates", authorization.IncidentManage, endpoint.Act(incident, s.UpdateIncident)),
		route("POST", "/incidents/{incidentId}/cameras", authorization.IncidentManage, endpoint.Act(incident, s.NoteCamera)),

		route("GET", "/societies/{societyId}/access-cards", authorization.CardView, endpoint.Page(society, s.Cards)),
		route("GET", "/units/{unitId}/access-cards", authorization.CardView, endpoint.Get(unit, s.CardsOfUnit)),
		route("POST", "/units/{unitId}/access-cards", authorization.CardManage, endpoint.Create(unit, s.IssueCard)),
		route("POST", "/access-cards/{cardId}/block", authorization.CardBlock, endpoint.Act(card, s.BlockCard)),

		route("GET", "/societies/{societyId}/gate-devices", authorization.DeviceManage, endpoint.Get(society, s.Devices)),
		route("POST", "/gates/{gateId}/devices", authorization.DeviceManage, endpoint.Make(gate, s.RegisterDevice)),
		route("DELETE", "/gate-devices/{deviceId}", authorization.DeviceManage, endpoint.Do(device, s.RevokeDevice)),
		route("POST", "/gate-devices/{deviceId}/bundle", authorization.EntryRecord, endpoint.Change(device, s.Bundle)),
		route("POST", "/gate-devices/{deviceId}/sync", authorization.EntryRecord, endpoint.Change(device, s.Sync)),
	}
}

// inSociety checks a permission across the society.
func inSociety(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.PlatformSociety, error) {
	society, err := tenancy.LoadSociety(ctx, q, p, id)
	if err != nil {
		return society, err
	}
	return society, p.Require(permission, tenancy.At(society))
}

// ownOrAll is for a list that some see whole and others only as far as it is theirs. It returns the login
// to limit the list to, or nil.
func ownOrAll(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, societyID uuid.UUID, permission string) (*uuid.UUID, error) {
	society, err := tenancy.LoadSociety(ctx, q, p, societyID)
	if err != nil {
		return nil, err
	}
	here := tenancy.At(society)
	if p.Holds(permission, here) {
		return nil, nil
	}
	here.Owners = []uuid.UUID{p.UserID}
	return &p.UserID, p.Require(permission, here)
}

// outside tells whether a record lies in another tenant or society than the one the principal works in.
func outside(p *authorization.Principal, tenantID, societyID uuid.UUID) bool {
	return tenantID != p.TenantID || p.SocietyID != uuid.Nil && p.SocietyID != societyID
}

// hide turns a refusal into "not found" for someone who may not even see the record.
func hide(p *authorization.Principal, err error, view string, at authorization.Resource, what string) error {
	if errors.Is(err, apperr.Forbidden("")) && !p.Holds(view, at) {
		return apperr.NotFound(what)
	}
	return err
}

// household is who answers for a unit today.
type household []dbgen.ListHostsRow

func hosts(ctx context.Context, q *dbgen.Queries, unitID uuid.UUID) (household, error) {
	return q.ListHosts(ctx, []uuid.UUID{unitID})
}

func (h household) logins() []uuid.UUID {
	out := []uuid.UUID{}
	for _, person := range h {
		if person.UserID != nil {
			out = append(out, *person.UserID)
		}
	}
	return out
}

func (h household) names() string {
	names := make([]string, len(h))
	for i, person := range h {
		names[i] = person.DisplayName
	}
	return strings.Join(names, ", ")
}

func (h household) canCall() bool {
	return slices.ContainsFunc(h, func(r dbgen.ListHostsRow) bool { return r.CanCall })
}

func (h household) since() pgtype.Date {
	if len(h) == 0 {
		return pgtype.Date{}
	}
	return h[0].Since
}

// forUnit loads a unit and checks a permission that its household has over its own things.
func forUnit(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetUnitRow, household, error) {
	missing := apperr.NotFound("unit")
	u, err := q.GetUnit(ctx, id)
	if database.IsNoRows(err) || err == nil && outside(p, u.TenantID, u.SocietyID) {
		return u, nil, missing
	}
	if err != nil {
		return u, nil, err
	}
	people, err := hosts(ctx, q, id)
	if err != nil {
		return u, nil, err
	}
	at := authorization.Resource{ID: u.ID, TenantID: u.TenantID, SocietyID: u.SocietyID, BuildingID: u.BuildingID, UnitID: u.ID, Owners: people.logins()}
	if err := p.Require(permission, at); err != nil {
		return u, nil, hide(p, err, authorization.UnitView, at, "unit")
	}
	if len(people) == 0 {
		return u, nil, apperr.Conflict("NOBODY_THERE", "Nobody is recorded as living in this unit or owning it.")
	}
	return u, people, nil
}

// contact encrypts a phone number and makes the hash that is compared with the blocklist.
func (s *Service) contact(societyID uuid.UUID, phone *string) (sealed, hash []byte) {
	if phone == nil {
		return nil, nil
	}
	return s.box.Seal([]byte(*phone), societyID[:]), s.box.Fingerprint("phone", societyID.String()+digits(*phone))
}

func (s *Service) open(societyID uuid.UUID, sealed []byte) (*string, error) {
	if sealed == nil {
		return nil, nil
	}
	b, err := s.box.Open(sealed, societyID[:])
	if err != nil {
		return nil, err
	}
	phone := string(b)
	return &phone, nil
}

// digits gives a phone number one spelling, however its country code or leading zero was written.
func digits(phone string) string {
	d := strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, phone)
	return d[max(0, len(d)-10):]
}

// particulars are what someone enters about a visitor, with a phone number and a vehicle if they have any.
type particulars struct {
	Phone        *string `json:"phone"`
	Registration *string `json:"registration"`
}

func (in *particulars) check(v *validate.Validator) {
	in.Phone = validate.Clean(in.Phone)
	v.Optional("phone", in.Phone, 30)
	v.Check(in.Phone == nil || len(digits(*in.Phone)) >= 6, "phone", "Enter a phone number.")
	in.Registration = plate(in.Registration)
	v.Optional("registration", in.Registration, 20)
}

func plate(registration *string) *string {
	if registration == nil {
		return nil
	}
	spelt := validate.Plate(*registration)
	return validate.Clean(&spelt)
}

func party(v *validate.Validator, size *int32) {
	if *size == 0 {
		*size = 1
	}
	v.Check(*size >= 1 && *size <= 50, "party_size", "Enter a number from 1 to 50.")
}

// clock returns the moment and the timezone in which a society's passes are read.
func clock(society dbgen.PlatformSociety) (time.Time, *time.Location, error) {
	loc, err := time.LoadLocation(society.Timezone)
	return time.Now(), loc, err
}

// tell announces something to people one by one.
func tell(ctx context.Context, q *dbgen.Queries, a notification.Announcement, tenantID uuid.UUID, people []uuid.UUID) error {
	a.Topic = notification.Gate
	for _, id := range people {
		if id == a.Except {
			continue
		}
		a.UserID = &id
		if err := notification.Announce(ctx, q, tenantID, a); err != nil {
			return err
		}
	}
	return nil
}

func deref(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.Nil
	}
	return *id
}

func record(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action, kind string, societyID, id uuid.UUID, meta map[string]any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: &p.TenantID, SocietyID: &societyID, ActorID: &p.UserID, Action: action,
		ResourceType: kind, ResourceID: &id, Outcome: audit.Success, Metadata: meta,
	})
}
