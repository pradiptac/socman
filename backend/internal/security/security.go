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
	"github.com/pradiptac/socman/backend/internal/security/gatecode"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

type Service struct {
	db     *database.DB
	box    *secure.Box
	signer *secure.Signer
	// sms says whether a company for SMS is connected.
	sms bool
	// codes finds the gate of a visitor who asks by themselves.
	codes gatecode.Service
}

func NewService(db *database.DB, box *secure.Box, signer *secure.Signer, sms bool) *Service {
	return &Service{db: db, box: box, signer: signer, sms: sms, codes: gatecode.New(db)}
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
	payment := endpoint.Record{Param: "helperPaymentId", What: "payment"}
	entry := endpoint.Record{Param: "blocklistEntryId", What: "entry"}
	parcel := endpoint.Record{Param: "parcelId", What: "parcel"}
	incident := endpoint.Record{Param: "incidentId", What: "incident"}
	device := endpoint.Record{Param: "deviceId", What: "device"}
	card := endpoint.Record{Param: "cardId", What: "card"}
	emergency := endpoint.Record{Param: "emergencyId", What: "alarm"}
	child := endpoint.Record{Param: "childAlertId", What: "entry"}
	material := endpoint.Record{Param: "materialPassId", What: "pass"}
	patrol := endpoint.Record{Param: "patrolRouteId", What: "patrol"}
	point := endpoint.Record{Param: "patrolPointId", What: "point"}
	round := endpoint.Record{Param: "patrolRoundId", What: "round"}
	work := endpoint.Record{Param: "workId", What: "work"}
	route := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.Permitted, Permission: permission, Handler: h}
	}
	return []httpx.Route{
		route("GET", "/societies/{societyId}/gates", authorization.GateView, endpoint.Get(society, s.Gates)),
		route("POST", "/societies/{societyId}/gates", authorization.GateManage, endpoint.Create(society, s.AddGate)),
		route("PATCH", "/gates/{gateId}", authorization.GateManage, endpoint.Act(gate, s.UpdateGate)),

		route("POST", "/gates/{gateId}/ask-code", authorization.GateManage, endpoint.Get(gate, s.RenewAskCode)),
		route("DELETE", "/gates/{gateId}/ask-code", authorization.GateManage, endpoint.Do(gate, s.RemoveAskCode)),
		{Method: "POST", Path: "/gate-asks/look", Access: httpx.Public, Handler: s.postAskLook},
		{Method: "POST", Path: "/gate-asks", Access: httpx.Public, Handler: s.postAsk},
		{Method: "POST", Path: "/day-codes/look", Access: httpx.Public, Handler: s.postDayCode},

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

		route("POST", "/gates/{gateId}/society-visits", authorization.EntryRecord, endpoint.CreateOnce(gate, s.EnterForSociety)),
		route("POST", "/gates/{gateId}/tower-checks", authorization.EntryRecord, endpoint.Change(gate, s.CheckAtTower)),
		route("POST", "/gates/{gateId}/vehicle-checks", authorization.EntryRecord, endpoint.Change(gate, s.CheckVehicle)),
		route("GET", "/gates/{gateId}/visitor-parking", authorization.ParkingView, endpoint.Get(gate, s.VisitorParking)),
		route("POST", "/gates/{gateId}/visitor-parking", authorization.EntryRecord, endpoint.Act(gate, s.Park)),
		route("GET", "/gates/{gateId}/children", authorization.ExitRecord, s.getChildren),
		route("POST", "/gates/{gateId}/child-exits", authorization.ExitRecord, endpoint.Act(gate, s.ChildLeaves)),

		route("GET", "/societies/{societyId}/safety-settings", authorization.SafetyView, endpoint.Get(society, s.Settings)),
		route("PUT", "/societies/{societyId}/safety-settings", authorization.SafetyManage, endpoint.Act(society, s.SetSettings)),
		route("GET", "/societies/{societyId}/emergencies", authorization.EmergencyView, s.getEmergencies),
		route("POST", "/societies/{societyId}/emergencies", authorization.EmergencyRaise, endpoint.Create(society, s.RaiseEmergency)),
		route("GET", "/emergencies/{emergencyId}", authorization.EmergencyView, endpoint.Get(emergency, s.Emergency)),
		route("POST", "/emergencies/{emergencyId}/coming", authorization.EmergencyAnswer, endpoint.Do(emergency, s.ComeToEmergency)),
		route("POST", "/emergencies/{emergencyId}/notes", authorization.EmergencyRaise, endpoint.Act(emergency, s.NoteEmergency)),
		route("POST", "/emergencies/{emergencyId}/mistake", authorization.EmergencyRaise, endpoint.Do(emergency, s.MistakenEmergency)),
		route("POST", "/emergencies/{emergencyId}/close", authorization.EmergencyAnswer, endpoint.Act(emergency, s.CloseEmergency)),

		route("GET", "/units/{unitId}/child-alerts", authorization.ChildAlertOwn, endpoint.Get(unit, s.ChildAlerts)),
		route("POST", "/units/{unitId}/child-alerts", authorization.ChildAlertOwn, endpoint.Create(unit, s.AddChildAlert)),
		route("DELETE", "/child-alerts/{childAlertId}", authorization.ChildAlertOwn, endpoint.Do(child, s.EndChildAlert)),

		route("GET", "/societies/{societyId}/material-passes", authorization.MaterialView, endpoint.Page(society, s.MaterialPasses)),
		route("POST", "/societies/{societyId}/material-passes", authorization.MaterialApprove, endpoint.CreateOnce(society, s.CreateMaterialPass)),
		route("GET", "/material-passes/{materialPassId}", authorization.MaterialView, endpoint.Get(material, s.MaterialPass)),
		route("POST", "/material-passes/{materialPassId}/approve", authorization.MaterialApprove, endpoint.Do(material, s.ApproveMaterial)),
		route("POST", "/material-passes/{materialPassId}/deny", authorization.MaterialApprove, endpoint.Do(material, s.DenyMaterial)),
		route("POST", "/material-passes/{materialPassId}/cancel", authorization.MaterialApprove, endpoint.Do(material, s.CancelMaterial)),
		route("GET", "/gates/{gateId}/material-passes", authorization.MaterialRecord, endpoint.Get(gate, s.MaterialAtGate)),
		route("POST", "/gates/{gateId}/material-passes", authorization.MaterialRecord, endpoint.CreateOnce(gate, s.AskAboutMaterial)),
		route("POST", "/gates/{gateId}/material-exits", authorization.MaterialRecord, endpoint.Act(gate, s.MaterialLeaves)),
		route("POST", "/gates/{gateId}/material-returns", authorization.MaterialRecord, endpoint.Act(gate, s.MaterialReturns)),

		route("GET", "/societies/{societyId}/patrol-routes", authorization.PatrolView, endpoint.Get(society, s.PatrolRoutes)),
		route("POST", "/societies/{societyId}/patrol-routes", authorization.PatrolManage, endpoint.Create(society, s.AddPatrolRoute)),
		route("GET", "/patrol-routes/{patrolRouteId}", authorization.PatrolView, endpoint.Get(patrol, s.PatrolRoute)),
		route("PATCH", "/patrol-routes/{patrolRouteId}", authorization.PatrolManage, endpoint.Act(patrol, s.UpdatePatrolRoute)),
		route("POST", "/patrol-routes/{patrolRouteId}/points", authorization.PatrolManage, endpoint.Make(patrol, s.AddPatrolPoint)),
		route("POST", "/patrol-points/{patrolPointId}/code", authorization.PatrolManage, endpoint.Get(point, s.RenewPatrolCode)),
		route("DELETE", "/patrol-points/{patrolPointId}", authorization.PatrolManage, endpoint.Do(point, s.RemovePatrolPoint)),
		route("GET", "/societies/{societyId}/patrol-rounds", authorization.PatrolView, endpoint.Page(society, s.PatrolRounds)),
		route("GET", "/societies/{societyId}/patrol-misses", authorization.PatrolView, endpoint.Get(society, s.PatrolMisses)),
		route("GET", "/patrol-rounds/{patrolRoundId}", authorization.PatrolView, endpoint.Get(round, s.PatrolRound)),
		route("GET", "/gates/{gateId}/patrols", authorization.PatrolWalk, endpoint.Get(gate, s.GatePatrols)),
		route("POST", "/gates/{gateId}/patrols", authorization.PatrolWalk, endpoint.Create(gate, s.StartPatrol)),
		route("POST", "/gates/{gateId}/patrol-scans", authorization.PatrolWalk, endpoint.Change(gate, s.ScanPoint)),
		route("POST", "/gates/{gateId}/patrol-end", authorization.PatrolWalk, endpoint.Act(gate, s.EndPatrol)),

		route("GET", "/societies/{societyId}/visitor-passes", authorization.PassView, endpoint.Page(society, s.Passes)),
		route("POST", "/units/{unitId}/visitor-passes", authorization.PassCreate, endpoint.Make(unit, s.CreatePass)),
		route("GET", "/visitor-passes/{passId}", authorization.PassView, endpoint.Get(pass, s.Pass)),
		route("POST", "/visitor-passes/{passId}/code", authorization.PassCreate, endpoint.Get(pass, s.RenewPassCode)),
		route("POST", "/visitor-passes/{passId}/revoke", authorization.PassCreate, endpoint.Do(pass, s.RevokePass)),

		route("GET", "/societies/{societyId}/works", authorization.RenovationView, s.getWorks(society)),
		route("POST", "/units/{unitId}/works", authorization.RenovationAsk, endpoint.CreateOnce(unit, s.AskForWork)),
		route("GET", "/works/{workId}", authorization.RenovationView, endpoint.Get(work, s.Work)),
		route("PUT", "/works/{workId}/workers", authorization.RenovationAsk, endpoint.Act(work, s.SetWorkers)),
		route("POST", "/works/{workId}/withdraw", authorization.RenovationAsk, endpoint.Do(work, s.WithdrawWork)),
		route("POST", "/works/{workId}/end", authorization.RenovationAsk, endpoint.Do(work, s.EndWork)),
		route("POST", "/works/{workId}/approve", authorization.RenovationManage, endpoint.Act(work, s.ApproveWork)),
		route("POST", "/works/{workId}/decline", authorization.RenovationManage, endpoint.Act(work, s.DeclineWork)),
		route("POST", "/works/{workId}/stop", authorization.RenovationManage, endpoint.Act(work, s.StopWork)),
		route("PUT", "/works/{workId}/last-day", authorization.RenovationManage, endpoint.Act(work, s.SetWorkLastDay)),
		route("GET", "/societies/{societyId}/work-hours", authorization.RenovationView, endpoint.Get(society, s.WorkHours)),
		route("PUT", "/societies/{societyId}/work-hours", authorization.RenovationManage, endpoint.Act(society, s.SetWorkHours)),
		route("GET", "/gates/{gateId}/works", authorization.EntryRecord, endpoint.Get(gate, s.WorksAtGate)),

		route("GET", "/societies/{societyId}/visits", authorization.PassView, s.getVisits),
		route("GET", "/visits/{visitId}", authorization.PassView, endpoint.Get(visit, s.Visit)),
		route("POST", "/visits/{visitId}/approve", authorization.PassApprove, endpoint.Act(visit, s.ApproveVisit)),
		route("POST", "/visits/{visitId}/deny", authorization.PassApprove, endpoint.Act(visit, s.DenyVisit)),
		route("POST", "/visits/{visitId}/overnight", authorization.PassApprove, endpoint.Do(visit, s.StayOvernight)),

		route("GET", "/societies/{societyId}/gate-events", authorization.GateEventView, s.getEvents),
		route("POST", "/gate-events/{eventId}/review", authorization.OverrideReview, endpoint.Act(event, s.ReviewEvent)),

		route("GET", "/societies/{societyId}/helpers", authorization.HelperView, endpoint.Page(society, s.Helpers)),
		route("POST", "/units/{unitId}/helpers", authorization.HelperManage, endpoint.Make(unit, s.AddHelper)),
		route("GET", "/helpers/{helperId}", authorization.HelperView, endpoint.Get(helper, s.Helper)),
		route("POST", "/helpers/{helperId}/code", authorization.HelperManage, endpoint.Get(helper, s.RenewHelperCode)),
		route("POST", "/helpers/{helperId}/block", authorization.BlocklistManage, endpoint.Act(helper, s.BlockHelper)),
		route("POST", "/helpers/{helperId}/unblock", authorization.BlocklistManage, endpoint.Do(helper, s.UnblockHelper)),
		route("GET", "/societies/{societyId}/helper-search", authorization.HelperSearch, s.findHelpers(society)),
		route("PUT", "/helpers/{helperId}/rating", authorization.HelperRate, endpoint.Act(helper, s.RateHelper)),
		route("PUT", "/helpers/{helperId}/listing", authorization.HelperList, endpoint.Act(helper, s.ListHelper)),
		route("DELETE", "/helpers/{helperId}/listing", authorization.HelperList, endpoint.Do(helper, s.UnlistHelper)),
		route("POST", "/helper-engagements/{engagementId}/end", authorization.HelperManage, endpoint.Do(engagement, s.EndEngagement)),
		route("GET", "/societies/{societyId}/earlier-helpers", authorization.HelperManage, endpoint.Get(society, s.EarlierWork)),
		route("GET", "/helper-engagements/{engagementId}/pay", authorization.HelperManage, s.getPay(engagement)),
		route("PUT", "/helper-engagements/{engagementId}/wage", authorization.HelperManage, endpoint.Act(engagement, s.SetWage)),
		route("PUT", "/helper-engagements/{engagementId}/pay-day", authorization.HelperManage, endpoint.Act(engagement, s.SetPayDay)),
		route("PUT", "/helper-engagements/{engagementId}/pay-change", authorization.HelperManage, endpoint.Act(engagement, s.SetPayChange)),
		route("POST", "/helper-engagements/{engagementId}/payments", authorization.HelperManage, endpoint.Create(engagement, s.AddPayment)),
		route("DELETE", "/helper-payments/{helperPaymentId}", authorization.HelperManage, endpoint.Do(payment, s.RemovePayment)),

		route("GET", "/societies/{societyId}/blocklist", authorization.BlocklistManage, endpoint.Get(society, s.Blocklist)),
		route("POST", "/societies/{societyId}/blocklist", authorization.BlocklistManage, endpoint.Create(society, s.AddToBlocklist)),
		route("DELETE", "/blocklist/{blocklistEntryId}", authorization.BlocklistManage, endpoint.Do(entry, s.RemoveFromBlocklist)),

		route("GET", "/societies/{societyId}/parcels", authorization.ParcelView, endpoint.Page(society, s.Parcels)),
		route("GET", "/gates/{gateId}/parcels", authorization.ParcelView, endpoint.Page(gate, s.GateParcels)),
		route("POST", "/gates/{gateId}/parcels", authorization.ParcelRecord, endpoint.CreateOnce(gate, s.ReceiveParcel)),
		route("POST", "/parcels/{parcelId}/code", authorization.ParcelClaim, endpoint.Get(parcel, s.MakeParcelCode)),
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
