// Package club runs clubs inside a society: plans, memberships, facilities, bookings, events and the
// restaurant. A club is a place of its own, with its own staff and its own books. See ADR-0020.
package club

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// States that several records share.
const (
	active    = "active"
	shut      = "closed"
	cancelled = "cancelled"
	open      = "open"
)

type Service struct {
	db  *database.DB
	box *secure.Box
}

func NewService(db *database.DB, box *secure.Box) *Service { return &Service{db: db, box: box} }

func (s *Service) Routes() []httpx.Route {
	society := endpoint.Record{Param: "societyId", What: "society"}
	club := endpoint.Record{Param: "clubId", What: "club"}
	plan := endpoint.Record{Param: "clubPlanId", What: "plan"}
	membership := endpoint.Record{Param: "clubMembershipId", What: "membership"}
	person := endpoint.Record{Param: "clubPersonId", What: "member"}
	facility := endpoint.Record{Param: "facilityId", What: "facility"}
	closure := endpoint.Record{Param: "facilityClosureId", What: "closed time"}
	event := endpoint.Record{Param: "clubEventId", What: "event"}
	session := endpoint.Record{Param: "clubSessionId", What: "date"}
	booking := endpoint.Record{Param: "bookingId", What: "booking"}
	item := endpoint.Record{Param: "menuItemId", What: "dish"}
	order := endpoint.Record{Param: "orderId", What: "order"}
	bill := endpoint.Record{Param: "clubBillId", What: "bill"}
	entry := endpoint.Record{Param: "clubBillEntryId", What: "payment"}
	route := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.Permitted, Permission: permission, Handler: h}
	}
	see, manage, book := authorization.ClubView, authorization.ClubManage, authorization.BookingCreate
	members, office := authorization.ClubMembershipView, authorization.ClubMembershipManage
	bills, orders := authorization.ClubBillView, authorization.ClubOrderManage
	return []httpx.Route{
		route("GET", "/societies/{societyId}/clubs", see, endpoint.Get(society, s.Clubs)),
		route("POST", "/societies/{societyId}/clubs", authorization.ClubCreate, endpoint.Create(society, s.AddClub)),
		route("POST", "/societies/{societyId}/club-check", authorization.ClubMembershipCheck, endpoint.Change(society, s.Check)),
		route("GET", "/clubs/{clubId}", see, endpoint.Get(club, s.Club)),
		route("PATCH", "/clubs/{clubId}", manage, endpoint.Act(club, s.UpdateClub)),
		route("GET", "/clubs/{clubId}/plans", see, endpoint.Get(club, s.Plans)),
		route("POST", "/clubs/{clubId}/plans", manage, endpoint.Create(club, s.AddPlan)),
		route("PATCH", "/club-plans/{clubPlanId}", manage, endpoint.Act(plan, s.UpdatePlan)),
		route("GET", "/clubs/{clubId}/report", members, s.getReport(club)),
		route("GET", "/clubs/{clubId}/tills", authorization.ClubPaymentRecord, endpoint.Get(club, s.Tills)),

		route("GET", "/clubs/{clubId}/household", authorization.ClubMembershipApply, endpoint.Get(club, s.Household)),
		route("POST", "/clubs/{clubId}/applications", authorization.ClubMembershipApply, endpoint.CreateOnce(club, s.Apply)),
		route("GET", "/clubs/{clubId}/residents", office, s.getResidents(club)),
		route("GET", "/clubs/{clubId}/memberships", members, s.getMemberships(club)),
		route("POST", "/clubs/{clubId}/memberships", office, endpoint.CreateOnce(club, s.AddMembership)),
		route("GET", "/club-memberships/{clubMembershipId}", members, endpoint.Get(membership, s.Membership)),
		route("POST", "/club-memberships/{clubMembershipId}/approve", office, endpoint.Act(membership, s.Approve)),
		route("POST", "/club-memberships/{clubMembershipId}/decline", office, endpoint.Act(membership, s.Decline)),
		route("POST", "/club-memberships/{clubMembershipId}/withdraw", authorization.ClubMembershipApply, endpoint.Do(membership, s.Withdraw)),
		// Members renew their own, and the office any. Reading it is what both can do; the service checks the rest.
		route("POST", "/club-memberships/{clubMembershipId}/renew", members, endpoint.Act(membership, s.Renew)),
		route("PUT", "/club-memberships/{clubMembershipId}/people", members, endpoint.Act(membership, s.SetPeople)),
		route("POST", "/club-memberships/{clubMembershipId}/suspend", office, endpoint.Act(membership, s.Suspend)),
		route("POST", "/club-memberships/{clubMembershipId}/resume", office, endpoint.Do(membership, s.Resume)),
		route("POST", "/club-memberships/{clubMembershipId}/end", office, endpoint.Act(membership, s.End)),
		route("POST", "/club-memberships/{clubMembershipId}/lenient", authorization.BookingApprove, endpoint.Act(membership, s.BeLenient)),
		route("GET", "/club-people/{clubPersonId}/card", members, endpoint.Get(person, s.Card)),
		route("POST", "/club-people/{clubPersonId}/card", members, endpoint.Do(person, s.ReplaceCard)),

		route("GET", "/clubs/{clubId}/facilities", see, endpoint.Get(club, s.Facilities)),
		route("POST", "/clubs/{clubId}/facilities", manage, endpoint.Create(club, s.AddFacility)),
		route("PUT", "/facilities/{facilityId}", manage, endpoint.Act(facility, s.UpdateFacility)),
		route("GET", "/facilities/{facilityId}/availability", see, s.getAvailability(facility)),
		route("POST", "/facilities/{facilityId}/closures", manage, endpoint.Create(facility, s.AddClosure)),
		route("POST", "/facility-closures/{facilityClosureId}/remove", manage, endpoint.Do(closure, s.RemoveClosure)),

		route("GET", "/clubs/{clubId}/events", see, s.getEvents(club)),
		route("POST", "/clubs/{clubId}/events", manage, endpoint.CreateOnce(club, s.AddEvent)),
		route("GET", "/club-events/{clubEventId}", see, endpoint.Get(event, s.Event)),
		route("PATCH", "/club-events/{clubEventId}", manage, endpoint.Act(event, s.UpdateEvent)),
		route("POST", "/club-events/{clubEventId}/sessions", manage, endpoint.Act(event, s.AddDates)),
		route("POST", "/club-events/{clubEventId}/cancel", manage, endpoint.Act(event, s.CancelEvent)),
		route("POST", "/club-sessions/{clubSessionId}/cancel", manage, endpoint.Act(session, s.CancelDate)),

		route("GET", "/clubs/{clubId}/bookings", authorization.BookingView, s.getBookings(club)),
		route("POST", "/clubs/{clubId}/bookings", book, endpoint.CreateOnce(club, s.Book)),
		route("GET", "/bookings/{bookingId}", authorization.BookingView, endpoint.Get(booking, s.Booking)),
		route("POST", "/bookings/{bookingId}/take-place", book, endpoint.Do(booking, s.TakePlace)),
		route("POST", "/bookings/{bookingId}/cancel", book, endpoint.Act(booking, s.CancelBooking)),
		route("POST", "/bookings/{bookingId}/check-in", authorization.BookingCheckin, endpoint.Act(booking, s.CheckIn)),

		route("GET", "/facilities/{facilityId}/menu", see, endpoint.Get(facility, s.Menu)),
		route("POST", "/facilities/{facilityId}/menu", manage, endpoint.Create(facility, s.AddMenuItem)),
		route("PATCH", "/menu-items/{menuItemId}", manage, endpoint.Act(item, s.UpdateMenuItem)),
		route("GET", "/clubs/{clubId}/orders", orders, s.getOrders(club)),
		route("POST", "/facilities/{facilityId}/orders", orders, endpoint.CreateOnce(facility, s.AddOrder)),
		route("GET", "/orders/{orderId}", orders, endpoint.Get(order, s.Order)),
		route("PUT", "/orders/{orderId}", orders, endpoint.Act(order, s.UpdateOrder)),
		route("POST", "/orders/{orderId}/bill", orders, endpoint.Act(order, s.BillOrder)),
		route("POST", "/orders/{orderId}/cancel", orders, endpoint.Act(order, s.CancelOrder)),

		route("GET", "/clubs/{clubId}/bills", bills, s.getBills(club)),
		route("GET", "/club-bills/{clubBillId}", bills, endpoint.Get(bill, s.Bill)),
		route("POST", "/club-bills/{clubBillId}/payments", authorization.ClubPaymentRecord, endpoint.CreateOnce(bill, s.TakePayment)),
		route("POST", "/club-bills/{clubBillId}/refunds", authorization.ClubPaymentRecord, endpoint.CreateOnce(bill, s.PayBack)),
		route("POST", "/club-bills/{clubBillId}/credits", authorization.ClubAccountingManage, endpoint.CreateOnce(bill, s.TakeOff)),
		route("POST", "/club-bill-entries/{clubBillEntryId}/undo", authorization.ClubAccountingManage, endpoint.Act(entry, s.Undo)),
	}
}

// at is a record of a club, with the logins that may use it as their own.
func at(c dbgen.ClubClub, owners ...uuid.UUID) authorization.Resource {
	return authorization.Resource{ID: c.ID, TenantID: c.TenantID, SocietyID: c.SocietyID, ClubID: c.ID, Owners: owners}
}

// reach loads the club of a record and checks the permission there. Read is the permission that shows the
// record: whoever lacks it is told that the record does not exist.
func reach(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, clubID uuid.UUID, permission, read, what string, owners ...uuid.UUID) (dbgen.ClubClub, error) {
	c, err := q.GetClub(ctx, clubID)
	if database.IsNoRows(err) || err == nil && p.SocietyID != uuid.Nil && p.SocietyID != c.SocietyID {
		return c, apperr.NotFound(what)
	}
	if err != nil {
		return c, err
	}
	if err = p.Require(permission, at(c, owners...)); errors.Is(err, apperr.Forbidden("")) && !p.Holds(read, at(c, owners...)) {
		return c, apperr.NotFound(what)
	}
	return c, err
}

// within runs fn once the principal may use the permission in the club.
func (s *Service) within(ctx context.Context, p *authorization.Principal, clubID uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.ClubClub) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		c, err := reach(ctx, q, p, clubID, permission, authorization.ClubView, "club")
		if err != nil {
			return err
		}
		return fn(q, c)
	})
}

func running(c dbgen.ClubClub) error {
	if c.Status != active {
		return apperr.Conflict("CLUB_CLOSED", "This club is closed.")
	}
	return nil
}

// record writes the audit event of a change in a club. Target names the record in words.
func record(ctx context.Context, q *dbgen.Queries, by uuid.UUID, c dbgen.ClubClub, action, kind string, id uuid.UUID, target string, meta map[string]any) error {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["target"], meta["club"] = target, c.Name
	return audit.Record(ctx, q, audit.Event{
		TenantID: &c.TenantID, SocietyID: &c.SocietyID, ActorID: authorization.Ref(by), Action: "club." + action,
		ResourceType: kind, ResourceID: &id, Outcome: audit.Success, Metadata: meta,
	})
}

func moved(n int64, err error, message string) error {
	if err == nil && n == 0 {
		return apperr.Conflict("INVALID_TRANSITION", message)
	}
	return err
}

func ptr[T any](v T) *T { return &v }

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func zone(ctx context.Context, q *dbgen.Queries, c dbgen.ClubClub) (dbgen.PlatformSociety, *time.Location, error) {
	society, err := q.GetSociety(ctx, c.SocietyID)
	if err != nil {
		return society, nil, err
	}
	loc, err := time.LoadLocation(society.Timezone)
	return society, loc, err
}

// Rules are what a club decides about its members and bookings.
type Rules struct {
	AcceptsOutsiders   bool  `json:"accepts_outsiders"`
	DueDays            int16 `json:"due_days"`
	BlockAfterDays     int16 `json:"block_after_days"`
	FullRefundHours    int16 `json:"full_refund_hours"`
	PartRefundHours    int16 `json:"part_refund_hours"`
	PartRefundPercent  int16 `json:"part_refund_percent"`
	WaitlistUntilHours int16 `json:"waitlist_until_hours"`
}

// Mine is how a login belongs to a club.
type Mine struct {
	ID        uuid.UUID   `json:"id"`
	PersonID  uuid.UUID   `json:"person_id"`
	IsMain    bool        `json:"is_main"`
	Name      string      `json:"name"`
	Number    *int32      `json:"number"`
	PlanName  string      `json:"plan_name"`
	State     string      `json:"state"`
	LastDay   pgtype.Date `json:"last_day"`
	Blocked   bool        `json:"blocked"`
	OpenMinor int64       `json:"open_minor"`
}

type ListItem struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	Status      string    `json:"status"`
	// Membership is that of the reader, if they have or asked for one.
	Membership *Mine `json:"membership"`
	// Can lists what the reader may do for everyone in the club, which decides what the web client shows.
	Can      []string `json:"can"`
	Currency string   `json:"currency"`
}

type Club struct {
	ListItem
	Contact *string `json:"contact"`
	Rules
	Version int32 `json:"version"`
}

var clubPermissions = []string{
	authorization.ClubManage, authorization.ClubMembershipView, authorization.ClubMembershipManage, authorization.ClubMembershipCheck,
	authorization.BookingView, authorization.BookingCreate, authorization.BookingApprove, authorization.BookingCheckin,
	authorization.ClubBillView, authorization.ClubPaymentRecord, authorization.ClubOrderManage,
	authorization.ClubAccountingView, authorization.ClubAccountingManage,
	authorization.PartView, authorization.PartManage,
}

func can(p *authorization.Principal, c dbgen.ClubClub) []string {
	return slices.DeleteFunc(slices.Clone(clubPermissions), func(permission string) bool { return !p.Holds(permission, at(c)) })
}

func mine(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, societyID uuid.UUID) (map[uuid.UUID]*Mine, error) {
	rows, err := q.ListMyClubMemberships(ctx, dbgen.ListMyClubMembershipsParams{SocietyID: societyID, UserID: p.UserID})
	out := map[uuid.UUID]*Mine{}
	for _, m := range rows {
		out[m.ClubID] = &Mine{m.ID, m.PersonID, m.IsMain, m.Name, m.Number, m.PlanName, m.State, m.LastDay, m.Blocked, m.OpenMinor}
	}
	return out, err
}

// Clubs lists the clubs of a society. Someone who only works in one of them sees that one.
func (s *Service) Clubs(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []ListItem, err error) {
	out = []ListItem{}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		rows, err := q.ListClubs(ctx, societyID)
		if err != nil {
			return err
		}
		own, err := mine(ctx, q, p, societyID)
		for _, c := range rows {
			if p.Holds(authorization.ClubView, at(c)) {
				out = append(out, ListItem{c.ID, c.Name, c.Description, c.Status, own[c.ID], can(p, c), society.Currency})
			}
		}
		return err
	})
	return out, err
}

func (s *Service) Club(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Club, err error) {
	err = s.within(ctx, p, id, authorization.ClubView, func(q *dbgen.Queries, c dbgen.ClubClub) error {
		society, err := q.GetSociety(ctx, c.SocietyID)
		if err != nil {
			return err
		}
		own, err := mine(ctx, q, p, c.SocietyID)
		out = Club{
			ListItem: ListItem{c.ID, c.Name, c.Description, c.Status, own[c.ID], can(p, c), society.Currency},
			Contact:  c.Contact, Version: c.Version,
			Rules: Rules{
				c.AcceptsOutsiders, c.DueDays, c.BlockAfterDays, c.FullRefundHours, c.PartRefundHours, c.PartRefundPercent, c.WaitlistUntilHours,
			},
		}
		return err
	})
	return out, err
}

type NewClub struct {
	Name             string  `json:"name"`
	Description      *string `json:"description"`
	Contact          *string `json:"contact"`
	AcceptsOutsiders bool    `json:"accepts_outsiders"`
}

func (in *NewClub) check(v *validate.Validator) {
	in.Name = strings.TrimSpace(in.Name)
	in.Description, in.Contact = validate.Clean(in.Description), validate.Clean(in.Contact)
	v.Text("name", in.Name, 80)
	v.Optional("description", in.Description, 1000)
	v.Optional("contact", in.Contact, 200)
}

func explainClub(err error) error {
	if database.Violated(err) == "clubs_one_per_name" {
		return accounting.Field("name", "Another club has this name.")
	}
	return err
}

func (s *Service) AddClub(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewClub) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.ClubCreate, tenancy.At(society)); err != nil {
			return err
		}
		var v validate.Validator
		in.check(&v)
		if err := v.Err(); err != nil {
			return err
		}
		c, err := q.CreateClub(ctx, dbgen.CreateClubParams{
			TenantID: p.TenantID, SocietyID: societyID, Name: in.Name, Description: in.Description, Contact: in.Contact,
			AcceptsOutsiders: in.AcceptsOutsiders, CreatedBy: p.UserID,
		})
		if err != nil {
			return explainClub(err)
		}
		id = c.ID
		return record(ctx, q, p.UserID, c, "club.create", "club", id, c.Name, nil)
	})
	return id, err
}

type Change struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Contact     *string `json:"contact"`
	Status      string  `json:"status"`
	Rules
	Version int32 `json:"version"`
}

// UpdateClub sets the rules for what happens from now on. Bookings keep the rules they were made with.
func (s *Service) UpdateClub(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Change) error {
	return s.within(ctx, p, id, authorization.ClubManage, func(q *dbgen.Queries, c dbgen.ClubClub) error {
		as := NewClub{in.Name, in.Description, in.Contact, in.AcceptsOutsiders}
		var v validate.Validator
		as.check(&v)
		between := func(field string, n, low, high int16, message string) { v.Check(n >= low && n <= high, field, message) }
		v.OneOf("status", in.Status, active, shut)
		between("due_days", in.DueDays, 0, 90, "Enter a number from 0 to 90.")
		between("block_after_days", in.BlockAfterDays, 0, 365, "Enter a number from 0 to 365.")
		between("full_refund_hours", in.FullRefundHours, 0, 720, "Enter a number from 0 to 720.")
		between("part_refund_hours", in.PartRefundHours, 0, in.FullRefundHours, "This cannot be earlier than the time until which everything is paid back.")
		between("part_refund_percent", in.PartRefundPercent, 0, 100, "Enter a number from 0 to 100.")
		between("waitlist_until_hours", in.WaitlistUntilHours, 0, 168, "Enter a number from 0 to 168.")
		if err := v.Err(); err != nil {
			return err
		}
		if in.Status == shut && c.Status == active {
			ahead, err := q.ListBookingsBetween(ctx, dbgen.ListBookingsBetweenParams{ClubID: id, FromTime: time.Now(), UntilTime: farAhead()})
			if err != nil {
				return err
			}
			if len(ahead) > 0 {
				return apperr.Conflict("STILL_BOOKED", "Members have bookings ahead. Close the facilities for those times and cancel the events first.")
			}
		}
		if err := accounting.One(q.UpdateClub(ctx, dbgen.UpdateClubParams{
			Name: as.Name, Description: as.Description, Contact: as.Contact, Status: in.Status, AcceptsOutsiders: in.AcceptsOutsiders,
			DueDays: in.DueDays, BlockAfterDays: in.BlockAfterDays, FullRefundHours: in.FullRefundHours, PartRefundHours: in.PartRefundHours,
			PartRefundPercent: in.PartRefundPercent, WaitlistUntilHours: in.WaitlistUntilHours, ID: id, Version: in.Version,
		})); err != nil {
			return explainClub(err)
		}
		return record(ctx, q, p.UserID, c, "club.update", "club", id, as.Name, map[string]any{
			"status": in.Status, "accepts_outsiders": in.AcceptsOutsiders, "due_days": in.DueDays, "block_after_days": in.BlockAfterDays,
			"full_refund_hours": in.FullRefundHours, "part_refund_hours": in.PartRefundHours, "part_refund_percent": in.PartRefundPercent,
			"waitlist_until_hours": in.WaitlistUntilHours,
		})
	})
}

func farAhead() time.Time { return time.Now().AddDate(10, 0, 0) }

type Plan struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	Kind        string    `json:"kind"`
	Period      string    `json:"period"`
	PriceMinor  int64     `json:"price_minor"`
	MaxPeople   int16     `json:"max_people"`
	Status      string    `json:"status"`
	Version     int32     `json:"version"`
}

func (s *Service) Plans(ctx context.Context, p *authorization.Principal, clubID uuid.UUID) (out []Plan, err error) {
	err = s.within(ctx, p, clubID, authorization.ClubView, func(q *dbgen.Queries, _ dbgen.ClubClub) error {
		rows, err := q.ListClubPlans(ctx, clubID)
		out = httpx.Convert(rows, func(x dbgen.ClubPlan) Plan {
			return Plan{x.ID, x.Name, x.Description, x.Kind, x.Period, x.PriceMinor, x.MaxPeople, x.Status, x.Version}
		})
		return err
	})
	return out, err
}

type NewPlan struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Kind        string  `json:"kind"`
	Period      string  `json:"period"`
	PriceMinor  int64   `json:"price_minor"`
	MaxPeople   int16   `json:"max_people"`
}

const (
	individual = "individual"
	corporate  = "corporate"
)

func (in *NewPlan) check(v *validate.Validator) {
	in.Name, in.Description = strings.TrimSpace(in.Name), validate.Clean(in.Description)
	v.Text("name", in.Name, 80)
	v.Optional("description", in.Description, 500)
	v.OneOf("kind", in.Kind, individual, "family", corporate)
	v.OneOf("period", in.Period, "month", "quarter", "year")
	amount(v, "price_minor", in.PriceMinor)
	if in.Kind == individual {
		in.MaxPeople = 1
		return
	}
	v.Check(in.MaxPeople >= 2 && in.MaxPeople <= 500, "max_people", "Enter a number from 2 to 500.")
}

func amount(v *validate.Validator, field string, minor int64) {
	v.Check(minor >= 0 && minor <= accounting.MaxAmount/1000, field, "Enter an amount of zero or more.")
}

func explainPlan(err error) error {
	if database.Violated(err) == "plans_one_per_name" {
		return accounting.Field("name", "Another plan has this name.")
	}
	return err
}

func (s *Service) AddPlan(ctx context.Context, p *authorization.Principal, clubID uuid.UUID, in NewPlan) (id uuid.UUID, err error) {
	err = s.within(ctx, p, clubID, authorization.ClubManage, func(q *dbgen.Queries, c dbgen.ClubClub) error {
		var v validate.Validator
		in.check(&v)
		if err := v.Err(); err != nil {
			return err
		}
		id, err = q.CreateClubPlan(ctx, dbgen.CreateClubPlanParams{
			TenantID: c.TenantID, SocietyID: c.SocietyID, ClubID: c.ID, Name: in.Name, Description: in.Description, Kind: in.Kind,
			Period: in.Period, PriceMinor: in.PriceMinor, MaxPeople: in.MaxPeople,
		})
		if err != nil {
			return explainPlan(err)
		}
		return record(ctx, q, p.UserID, c, "plan.create", "club_plan", id, in.Name, map[string]any{"price_minor": in.PriceMinor, "period": in.Period})
	})
	return id, err
}

type PlanChange struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	PriceMinor  int64   `json:"price_minor"`
	MaxPeople   int16   `json:"max_people"`
	Status      string  `json:"status"`
	Version     int32   `json:"version"`
}

// UpdatePlan counts for memberships that begin or are renewed from now on.
func (s *Service) UpdatePlan(ctx context.Context, p *authorization.Principal, id uuid.UUID, in PlanChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		plan, err := q.GetClubPlan(ctx, id)
		if err := accounting.Found(err, "plan"); err != nil {
			return err
		}
		c, err := reach(ctx, q, p, plan.ClubID, authorization.ClubManage, authorization.ClubView, "plan")
		if err != nil {
			return err
		}
		as := NewPlan{in.Name, in.Description, plan.Kind, plan.Period, in.PriceMinor, in.MaxPeople}
		var v validate.Validator
		as.check(&v)
		v.OneOf("status", in.Status, active, shut)
		if err := v.Err(); err != nil {
			return err
		}
		if err := accounting.One(q.UpdateClubPlan(ctx, dbgen.UpdateClubPlanParams{
			Name: as.Name, Description: as.Description, PriceMinor: as.PriceMinor, MaxPeople: as.MaxPeople, Status: in.Status, ID: id, Version: in.Version,
		})); err != nil {
			return explainPlan(err)
		}
		return record(ctx, q, p.UserID, c, "plan.update", "club_plan", id, as.Name, map[string]any{"price_minor": as.PriceMinor, "status": in.Status})
	})
}

// optionalID reads an ID from the address that may be left out.
func optionalID(r *http.Request, name string) (*uuid.UUID, error) {
	text := r.URL.Query().Get(name)
	if text == "" {
		return nil, nil //nolint:nilnil // Nothing was asked for.
	}
	id, err := uuid.Parse(text)
	if err != nil {
		return nil, apperr.BadRequest("This " + name + " is not valid.")
	}
	return &id, nil
}

// day reads a date from the address, or takes the one given.
func day(r *http.Request, name string, otherwise pgtype.Date) (pgtype.Date, error) {
	text := r.URL.Query().Get(name)
	if text == "" {
		return otherwise, nil
	}
	t, err := time.Parse(time.DateOnly, text)
	if err != nil {
		return otherwise, apperr.BadRequest("This " + name + " is not a date.")
	}
	return accounting.Day(t), nil
}

// asked is endpoint.Get for lists that the address narrows down.
func asked[T any](rec endpoint.Record, fn func(*http.Request, *authorization.Principal, uuid.UUID) (T, error)) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		out, err := fn(r, authorization.FromContext(r.Context()), id)
		if err != nil {
			return err
		}
		return httpx.OK(w, r, http.StatusOK, out)
	}
}

// paged is asked for lists that come in pages.
func paged[T any](rec endpoint.Record, fn func(*http.Request, *authorization.Principal, uuid.UUID, httpx.Cursor) (httpx.PageOf[T], error)) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		c, err := httpx.ParseCursor(r)
		if err != nil {
			return err
		}
		page, err := fn(r, authorization.FromContext(r.Context()), id, c)
		if err != nil {
			return err
		}
		return httpx.Page(w, r, page)
	}
}

// whose returns the membership that a list is limited to: the one that was asked for, or that of a reader
// who may see no others or asks for their own. Someone without a membership gets an empty list.
func whose(ctx context.Context, q *dbgen.Queries, r *http.Request, p *authorization.Principal, c dbgen.ClubClub, permission string, wanted *uuid.UUID) (*uuid.UUID, error) {
	if r.URL.Query().Get("mine") != "true" && p.Holds(permission, at(c)) {
		return wanted, nil
	}
	if err := p.Require(permission, at(c, p.UserID)); err != nil {
		return nil, err
	}
	own, err := mine(ctx, q, p, c.SocietyID)
	if m := own[c.ID]; m != nil {
		return &m.ID, err
	}
	return &uuid.Nil, err
}
