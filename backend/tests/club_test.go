package tests

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// lounge is a society with one club that has opened its books, with a bank account, two plans, two tennis
// courts for four and a pool for ten. Asha and Ravi are current members; Ned lives here and is not one.
type lounge struct {
	*env
	tenant, society, club, book uuid.UUID
	solo, family                uuid.UUID // Plans.
	tennis, pool                uuid.UUID
	courts                      []uuid.UUID
	bank                        uuid.UUID
	manager, desk, keeper       *client // Manager, receptionist and accountant of the club.
	asha, ravi, ned             *client
	ashaPerson, raviPerson      person
	ashaHome, raviHome, nedHome uuid.UUID // As residents.
	ashaMember, raviMember      uuid.UUID // Memberships.
	ashaMe, raviMe              uuid.UUID // As people of the club.
	loc                         *time.Location
	today                       time.Time
	admin                       *client // Of the society.
}

func (h *lounge) clubPerson(name, role string, club uuid.UUID) (person, *client) {
	h.t.Helper()
	p := h.person(name)
	h.join(p, h.tenant, &h.society)
	h.role(p, role, "club", &h.tenant, &h.society, &club)
	return p, h.signIn(p)
}

// openClub makes a club through the API, with its book and a bank account.
func (h *lounge) openClub(name string, keeper func(uuid.UUID) *client) (club, book, bank uuid.UUID, c *client) {
	h.t.Helper()
	club = data[created](h.admin.do("POST", "/societies/"+h.society.String()+"/clubs", object{"name": name}).want(201)).ID
	c = keeper(club)
	first := time.Date(h.today.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	book = data[created](c.do("POST", "/clubs/"+club.String()+"/books", object{"year_starts_on": iso(first)}).want(201)).ID
	bank = data[created](c.do("POST", "/books/"+book.String()+"/money-accounts", object{"name": name + " bank", "kind": "bank"}).want(201)).ID
	return club, book, bank, c
}

func newLounge(t *testing.T) *lounge {
	t.Helper()
	e := newEnv(t)
	h := &lounge{env: e, tenant: e.tenant("acme")}
	h.society = e.society(h.tenant, "lake")
	loc, err := time.LoadLocation("Asia/Kolkata")
	must(t, err)
	h.loc = loc
	y, m, d := time.Now().In(loc).Date()
	h.today = time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	treasurer := e.signIn(e.societyPerson("tara", h.tenant, h.society, "treasurer"))
	treasurer.do("POST", "/societies/"+h.society.String()+"/books", object{
		"legal_entity": object{"name": "Lake Owners Association"}, "year_starts_on": iso(time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC)),
	}).want(201)
	h.admin = e.signIn(e.societyPerson("sam", h.tenant, h.society, "society_admin"))
	h.club, h.book, h.bank, h.keeper = h.openClub("Lake Club", func(club uuid.UUID) *client {
		_, c := h.clubPerson("kiran", "club_accountant", club)
		return c
	})
	_, h.manager = h.clubPerson("mira", "club_manager", h.club)
	_, h.desk = h.clubPerson("dev", "club_receptionist", h.club)

	plan := func(name, kind string, minor, people int) uuid.UUID {
		return data[created](h.manager.do("POST", h.in("plans"), object{"name": name, "kind": kind, "period": "month", "price_minor": minor, "max_people": people}).want(201)).ID
	}
	h.solo, h.family = plan("Single", "individual", 100000, 1), plan("Family", "family", 180000, 4)
	h.tennis = h.facility("Tennis", object{"whole": true, "price_minor": 20000, "guest_fee_minor": 5000, "max_guests": 2, "max_open": 3},
		object{"id": nil, "name": "Court 1", "capacity": 4, "status": "active"}, object{"id": nil, "name": "Court 2", "capacity": 4, "status": "active"})
	h.pool = h.facility("Pool", object{"kind": "pool", "whole": false}, object{"id": nil, "name": "Pool", "capacity": 10, "status": "active"})
	for _, f := range data[[]facilityView](h.manager.do("GET", h.in("facilities"), nil).want(200)) {
		if f.ID == h.tennis {
			h.courts = []uuid.UUID{f.Resources[0].ID, f.Resources[1].ID}
		}
	}
	lives := func(name, code string) (person, uuid.UUID, *client) {
		p := e.person(name)
		r := e.resident(h.tenant, h.society, strings.ToUpper(name[:1])+name[1:], &p)
		e.lives(h.tenant, h.society, e.unit(h.tenant, h.society, code), r, p)
		return p, r, e.signIn(p)
	}
	h.ashaPerson, h.ashaHome, h.asha = lives("asha", "A-101")
	h.raviPerson, h.raviHome, h.ravi = lives("ravi", "A-102")
	_, h.nedHome, h.ned = lives("ned", "A-103")
	h.ashaMember, h.ashaMe = h.member(h.ashaHome, h.solo)
	h.raviMember, h.raviMe = h.member(h.raviHome, h.solo)
	t.Cleanup(h.agrees)
	return h
}

type facilityView struct {
	ID        uuid.UUID
	Name      string
	Version   int
	Resources []struct {
		ID       uuid.UUID
		Name     string
		Capacity int
		Status   string
	}
	Closures []struct{ ID uuid.UUID }
}

func (h *lounge) in(what string) string { return "/clubs/" + h.club.String() + "/" + what }

func rulesOf(name string, resources []object, more ...object) object {
	hours := []object{}
	for day := range 7 {
		hours = append(hours, object{"weekday": day, "opens": 6 * 60, "closes": 22 * 60})
	}
	return with(object{
		"kind": "sport", "name": name, "slot_minutes": 60, "whole": true, "price_minor": 0, "guest_fee_minor": 0, "max_guests": 0, "book_ahead_days": 30,
		"resources": resources, "hours": hours,
	}, more...)
}

func (h *lounge) facility(name string, more object, resources ...object) uuid.UUID {
	h.t.Helper()
	return data[created](h.manager.do("POST", h.in("facilities"), rulesOf(name, resources, more)).want(201)).ID
}

// member makes a resident a member from today, and returns the membership and the person.
func (h *lounge) member(resident, plan uuid.UUID) (membership, person uuid.UUID) {
	h.t.Helper()
	membership = data[created](h.manager.do("POST", h.in("memberships"), object{"plan_id": plan, "people": []object{{"resident_id": resident, "name": ""}}}).want(201)).ID
	return membership, scalar[uuid.UUID](h.env, `SELECT id FROM club.people WHERE membership_id = $1 AND is_main`, membership)
}

// at is an hour of a day, counted from today, at the club.
func (h *lounge) at(day, hour int) time.Time {
	return time.Date(h.today.Year(), h.today.Month(), h.today.Day()+day, hour, 0, 0, 0, h.loc)
}

func slotOf(facility uuid.UUID, at time.Time, person uuid.UUID, more ...object) object {
	return with(object{"facility_id": facility, "starts_at": at, "person_ids": []uuid.UUID{person}}, more...)
}

func (h *lounge) book1(c *client, body object) uuid.UUID {
	h.t.Helper()
	return data[created](c.do("POST", h.in("bookings"), body).want(201)).ID
}

func (h *lounge) moveSession(booking uuid.UUID, start time.Time) {
	h.t.Helper()
	h.exec(`UPDATE club.sessions SET starts_at = $2, ends_at = $2::timestamptz + interval '1 hour' WHERE id = (SELECT session_id FROM club.bookings WHERE id = $1)`, booking, start)
}

type clubBooking struct {
	Status        string
	What          string
	PriceMinor    int        `json:"price_minor"`
	OpenMinor     int        `json:"open_minor"`
	BillID        *uuid.UUID `json:"bill_id"`
	RefundPercent int        `json:"refund_percent"`
	SessionID     uuid.UUID  `json:"session_id"`
	PlaceFree     bool       `json:"place_free"`
	Cancellable   bool
	People        int
	Arrived       int
	History       []struct{ Kind string }
}

func (h *lounge) show(c *client, id uuid.UUID) clubBooking {
	h.t.Helper()
	return data[clubBooking](c.do("GET", "/bookings/"+id.String(), nil).want(200))
}

func do(what string, id uuid.UUID, step string) string {
	return "/" + what + "/" + id.String() + "/" + step
}

type clubBill struct {
	ID            uuid.UUID
	Kind          string
	TotalMinor    int    `json:"total_minor"`
	OpenMinor     int    `json:"open_minor"`
	OwedBackMinor int    `json:"owed_back_minor"`
	DueOn         string `json:"due_on"`
	BillTo        string `json:"bill_to"`
	Entries       []struct {
		ID     uuid.UUID
		Kind   string
		Undone bool
	}
}

func (h *lounge) bill(c *client, id uuid.UUID) clubBill {
	h.t.Helper()
	return data[clubBill](c.do("GET", "/club-bills/"+id.String(), nil).want(200))
}

func (h *lounge) paid(minor int) object {
	return object{"happened_on": iso(h.today), "amount_minor": minor, "method": "cash", "money_account_id": h.bank}
}

// agrees checks what must hold after every test: places against bookings, bills against their entries, and
// the book of the club against its bills.
func (h *lounge) agrees() {
	if h.t.Failed() {
		return
	}
	for what, sql := range map[string]string{
		"sessions whose places differ from their bookings": `SELECT count(*) FROM club.sessions s WHERE taken <>
			(SELECT COALESCE(sum(places), 0) FROM club.bookings b WHERE b.session_id = s.id AND b.status IN ('booked', 'arrived'))`,
		"bills whose lines do not add up": `SELECT count(*) FROM club.bills b WHERE total_minor <> (SELECT sum(amount_minor) FROM club.bill_lines WHERE bill_id = b.id)`,
		"clubs whose dues differ from their bills": `SELECT count(*) FROM finance.books b WHERE club_id IS NOT NULL AND (
			(SELECT COALESCE(sum(l.change_minor), 0) FROM finance.ledger l JOIN finance.accounts a ON a.id = l.account_id WHERE a.book_id = b.id AND a.purpose = 'dues')
				<> (SELECT COALESCE(sum(open_minor), 0) FROM club.bills x WHERE x.book_id = b.id)
			OR (SELECT COALESCE(-sum(l.change_minor), 0) FROM finance.ledger l JOIN finance.accounts a ON a.id = l.account_id WHERE a.book_id = b.id AND a.purpose = 'credit')
				<> (SELECT COALESCE(sum(owed_back_minor), 0) FROM club.bills x WHERE x.book_id = b.id)
			OR (SELECT COALESCE(-sum(l.change_minor), 0) FROM finance.ledger l JOIN finance.accounts a ON a.id = l.account_id WHERE a.book_id = b.id AND a.purpose IN ('membership', 'booking', 'event', 'restaurant'))
				<> (SELECT COALESCE(sum(total_minor - credited_minor), 0) FROM club.bills x WHERE x.book_id = b.id))`,
		"entries of members in the society's book": `SELECT count(*) FROM finance.journals j JOIN finance.books b ON b.id = j.book_id WHERE b.club_id IS NULL AND j.source_type IN ('club_bill', 'club_entry')`,
		"missing bill numbers":                     `SELECT COALESCE(sum(gap), 0) FROM (SELECT max(number) - count(*) AS gap FROM club.bills GROUP BY book_id) x`,
	} {
		var n int
		if err := h.owner.QueryRow(context.Background(), sql).Scan(&n); err != nil || n != 0 {
			h.t.Errorf("%s: %d (%v)", what, n, err)
		}
	}
}

// together sends requests at the same moment and counts the answers.
func together(n int, send func(int) response) map[int]int {
	var wg sync.WaitGroup
	got := make([]int, n)
	begin := make(chan struct{})
	for i := range n {
		wg.Go(func() {
			<-begin
			got[i] = send(i).status
		})
	}
	close(begin)
	wg.Wait()
	out := map[int]int{}
	for _, status := range got {
		out[status]++
	}
	return out
}

// TestLastPlaces lets many members go for the same places at once. Nobody gets one that is not there.
func TestLastPlaces(t *testing.T) {
	t.Parallel()
	h := newLounge(t)
	const rivals = 16
	type rival struct {
		membership, person uuid.UUID
	}
	members := make([]rival, rivals)
	for i := range members {
		name := fmt.Sprintf("Rival %d", i)
		r := h.resident(h.tenant, h.society, name, nil)
		h.lives(h.tenant, h.society, h.unit(h.tenant, h.society, fmt.Sprintf("B-%d", i)), r, h.ashaPerson)
		members[i].membership, members[i].person = h.member(r, h.solo)
	}
	desks := make([]*client, rivals)
	for i := range desks {
		desks[i] = h.desk.copy()
	}
	try := func(body func(rival) object) map[int]int {
		return together(rivals, func(i int) response {
			return desks[i].do("POST", h.in("bookings"), with(body(members[i]), object{"membership_id": members[i].membership}))
		})
	}
	taken := func(at time.Time, facility uuid.UUID) (sessions, places int) {
		must(t, h.owner.QueryRow(t.Context(), `SELECT count(*), COALESCE(sum(taken), 0) FROM club.sessions s JOIN club.resources r ON r.id = s.resource_id
			WHERE r.facility_id = $1 AND s.starts_at = $2`, facility, at).Scan(&sessions, &places))
		return sessions, places
	}

	// One court, wanted by everyone, when no session exists yet.
	got := try(func(r rival) object {
		return slotOf(h.tennis, h.at(2, 10), r.person, object{"resource_id": h.courts[0]})
	})
	if got[201] != 1 || got[409] != rivals-1 {
		t.Errorf("one court: %v", got)
	}
	// Any court: there are two.
	if got = try(func(r rival) object { return slotOf(h.tennis, h.at(2, 11), r.person) }); got[201] != 2 || got[409] != rivals-2 {
		t.Errorf("two courts: %v", got)
	}
	// A pool for ten.
	if got = try(func(r rival) object { return slotOf(h.pool, h.at(2, 10), r.person) }); got[201] != 10 || got[409] != rivals-10 {
		t.Errorf("the pool: %v", got)
	}
	if sessions, places := taken(h.at(2, 10), h.pool); sessions != 1 || places != 10 {
		t.Errorf("the pool has %d sessions with %d places taken", sessions, places)
	}
	// An event with three places, and a waiting list for the others.
	event := data[created](h.manager.do("POST", h.in("events"), newEvent(h.at(3, 18), object{"capacity": 3})).want(201)).ID
	date := h.event(h.manager, event).Dates[0].ID
	if got = try(func(r rival) object {
		return object{"session_id": date, "person_ids": []uuid.UUID{r.person}, "wait": true}
	}); got[201] != rivals {
		t.Errorf("the event: %v", got)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM club.bookings WHERE session_id = $1 AND status = 'booked'`, date); n != 3 {
		t.Errorf("%d people have a place at an event for three", n)
	}
	// All three give their place back at once, so three others move up, in the order in which they came.
	first := h.bookingsOf(date, "booked")
	next := h.bookingsOf(date, "waiting")[:3]
	if got := together(3, func(i int) response { return desks[i].do("POST", do("bookings", first[i], "cancel"), object{}) }); got[204] != 3 {
		t.Errorf("three cancel: %v", got)
	}
	if now := h.bookingsOf(date, "booked"); !slices.Equal(now, next) {
		t.Errorf("%v moved up, want %v", now, next)
	}
	// Cancelling and booking the same places at the same time.
	pool := h.bookingsAt(h.pool, h.at(2, 10))
	got = together(rivals, func(i int) response {
		if i < 8 {
			return desks[i].do("POST", do("bookings", pool[i], "cancel"), object{})
		}
		body := slotOf(h.pool, h.at(2, 10), members[i].person, object{"membership_id": members[i].membership})
		return desks[i].do("POST", h.in("bookings"), body)
	})
	if got[204] != 8 || got[204]+got[201]+got[409] != rivals {
		t.Errorf("cancelling and booking at once: %v", got)
	}
	// Beneath the application the database refuses too.
	if _, err := h.owner.Exec(t.Context(), `UPDATE club.sessions SET taken = capacity + 1 WHERE id = $1`, date); err == nil {
		t.Error("the database lets a session be overbooked")
	}
	if _, err := h.owner.Exec(t.Context(), `INSERT INTO club.sessions (tenant_id, society_id, club_id, resource_id, starts_at, ends_at, capacity)
		VALUES ($1, $2, $3, $4, $5, $6, 4)`, h.tenant, h.society, h.club, h.courts[0], h.at(2, 10).Add(30*time.Minute), h.at(2, 12)); err == nil {
		t.Error("the database lets two sessions overlap on one court")
	}
}

func (h *lounge) bookingsOf(session uuid.UUID, status string) []uuid.UUID {
	h.t.Helper()
	return scalar[[]uuid.UUID](h.env, `SELECT COALESCE(array_agg(id ORDER BY created_at), '{}') FROM club.bookings WHERE session_id = $1 AND status = $2`, session, status)
}

func (h *lounge) bookingsAt(facility uuid.UUID, at time.Time) []uuid.UUID {
	h.t.Helper()
	return h.bookingsOf(scalar[uuid.UUID](h.env, `SELECT s.id FROM club.sessions s JOIN club.resources r ON r.id = s.resource_id WHERE r.facility_id = $1 AND s.starts_at = $2 AND s.status = 'open'`, facility, at), "booked")
}

func newEvent(at time.Time, more ...object) object {
	return with(object{
		"kind": "event", "title": "Quiz night", "capacity": 20, "price_minor": 0, "guest_fee_minor": 0, "max_guests": 0,
		"starts_at": at, "ends_at": at.Add(2 * time.Hour), "weeks": 1,
	}, more...)
}

type eventView struct {
	Status  string
	Version int
	Dates   []struct {
		ID       uuid.UUID
		StartsAt time.Time `json:"starts_at"`
		Status   string
		Free     int
		Waiting  int
	}
}

func (h *lounge) event(c *client, id uuid.UUID) eventView {
	h.t.Helper()
	return data[eventView](c.do("GET", "/club-events/"+id.String(), nil).want(200))
}

// TestBookingRules goes through what a facility allows, and what a booking costs.
func TestBookingRules(t *testing.T) {
	t.Parallel()
	h := newLounge(t)
	bookings := h.in("bookings")

	first := h.book1(h.asha, slotOf(h.tennis, h.at(2, 10), h.ashaMe, object{"guests": []string{"Meera", "Tom"}}))
	b := h.show(h.asha, first)
	if b.PriceMinor != 30000 || b.OpenMinor != 30000 || b.People != 3 || b.RefundPercent != 100 || b.Status != "booked" {
		t.Errorf("a court for a member and two guests: %+v", b)
	}
	if bill := h.bill(h.asha, *b.BillID); bill.DueOn != iso(h.today.AddDate(0, 0, 2)) || bill.Kind != "booking" {
		t.Errorf("its bill: %+v", bill)
	}
	h.asha.do("POST", bookings, slotOf(h.tennis, h.at(2, 10), h.ashaMe)).wantCode(409, "ALREADY_BOOKED")
	h.asha.do("POST", bookings, slotOf(h.tennis, h.at(2, 12), h.ashaMe, object{"guests": []string{"A", "B", "C"}})).want(422)
	h.asha.do("POST", bookings, slotOf(h.tennis, h.at(2, 12).Add(time.Minute), h.ashaMe)).want(422)
	h.asha.do("POST", bookings, slotOf(h.tennis, h.at(2, 27), h.ashaMe)).want(422)
	h.asha.do("POST", bookings, slotOf(h.tennis, h.at(-1, 12), h.ashaMe)).want(409)
	h.asha.do("POST", bookings, slotOf(h.tennis, h.at(2, 12), h.raviMe)).want(422)
	h.asha.do("POST", bookings, slotOf(h.pool, h.at(2, 12), h.ashaMe, object{"guests": []string{"Meera"}})).want(422)
	h.asha.do("POST", bookings, object{"facility_id": h.pool, "starts_at": h.at(2, 12), "person_ids": []uuid.UUID{}}).want(422)
	h.asha.do("POST", bookings, slotOf(uuid.New(), h.at(2, 12), h.ashaMe)).want(404)
	h.ned.do("POST", bookings, slotOf(h.pool, h.at(2, 12), h.ashaMe)).wantCode(409, "NOT_A_MEMBER")
	// The membership covers a month, so nothing after it can be booked, however far ahead the facility allows.
	h.exec(`UPDATE club.facilities SET book_ahead_days = 60 WHERE id = $1`, h.pool)
	h.asha.do("POST", bookings, slotOf(h.pool, h.at(40, 10), h.ashaMe)).wantCode(409, "NOT_COVERED")
	h.exec(`UPDATE club.facilities SET book_ahead_days = 3 WHERE id = $1`, h.pool)
	h.asha.do("POST", bookings, slotOf(h.pool, h.at(4, 10), h.ashaMe)).wantCode(409, "TOO_EARLY")
	h.book1(h.desk, slotOf(h.pool, h.at(4, 10), h.ashaMe, object{"membership_id": h.ashaMember})) // The desk may.
	// A member who names another membership books for their own all the same.
	h.asha.do("POST", bookings, slotOf(h.pool, h.at(1, 10), h.raviMe, object{"membership_id": h.raviMember})).want(422)

	// The limit on open bookings.
	h.book1(h.asha, slotOf(h.tennis, h.at(3, 10), h.ashaMe))
	h.book1(h.asha, slotOf(h.tennis, h.at(3, 11), h.ashaMe))
	h.asha.do("POST", bookings, slotOf(h.tennis, h.at(3, 12), h.ashaMe)).wantCode(409, "TOO_MANY")

	// The same key books once.
	h.ravi.header.Set("Idempotency-Key", "k")
	body := slotOf(h.pool, h.at(1, 9), h.raviMe)
	if a, b := h.book1(h.ravi, body), h.book1(h.ravi, body); a != b {
		t.Error("a repeated request booked twice")
	}
	h.ravi.header.Del("Idempotency-Key")

	// What others booked is nobody's business.
	h.ravi.do("GET", "/bookings/"+first.String(), nil).want(404)
	h.ravi.do("POST", do("bookings", first, "cancel"), object{}).want(404)
	h.ravi.do("GET", "/club-bills/"+b.BillID.String(), nil).want(404)
	if got := data[[]struct {
		MembershipID uuid.UUID `json:"membership_id"`
	}](h.ravi.do("GET", bookings+"?membership_id="+h.ashaMember.String(), nil).want(200)); len(got) != 1 || got[0].MembershipID != h.raviMember {
		t.Errorf("Ravi sees %v", got)
	}
	if got := len(ids(h.desk.do("GET", bookings, nil).want(200))); got != 5 {
		t.Errorf("the desk sees %d bookings", got)
	}

	// What the plan of the day shows.
	type slotView struct {
		StartsAt   time.Time `json:"starts_at"`
		ResourceID uuid.UUID `json:"resource_id"`
		State      string
		Free       int
	}
	look := func(facility uuid.UUID, day int) map[string]int {
		out := map[string]int{}
		for _, s := range data[struct{ Slots []slotView }](h.asha.do("GET", do("facilities", facility, "availability?day="+iso(h.today.AddDate(0, 0, day))), nil).want(200)).Slots {
			out[s.State]++
		}
		return out
	}
	if got := look(h.tennis, 2); got["free"] != 31 || got["full"] != 1 {
		t.Errorf("tennis in two days: %v", got)
	}

	// Closing takes the bookings with it, but only when that is what the club wants.
	closing := object{"starts_at": h.at(2, 9), "ends_at": h.at(2, 11), "reason": "New nets"}
	h.manager.do("POST", do("facilities", h.tennis, "closures"), closing).wantCode(409, "BOOKED_TIMES")
	h.asha.do("POST", do("facilities", h.tennis, "closures"), closing).want(403)
	closing["cancel_bookings"] = true
	shut := data[created](h.manager.do("POST", do("facilities", h.tennis, "closures"), closing).want(201)).ID
	if b := h.show(h.asha, first); b.Status != "cancelled" || h.bill(h.asha, *b.BillID).OpenMinor != 0 {
		t.Errorf("after closing: %+v", b)
	}
	if got := look(h.tennis, 2); got["closed"] != 4 || got["free"] != 28 {
		t.Errorf("tennis with closed hours: %v", got)
	}
	h.ravi.do("POST", bookings, slotOf(h.tennis, h.at(2, 10), h.raviMe)).wantCode(409, "CLOSED")
	h.manager.do("POST", do("facility-closures", shut, "remove"), nil).want(204)
	h.book1(h.ravi, slotOf(h.tennis, h.at(2, 10), h.raviMe, object{"resource_id": h.courts[0]}))

	// A court with bookings cannot be closed for good, and nothing can be left out.
	var tennis facilityView
	for _, f := range data[[]facilityView](h.manager.do("GET", h.in("facilities"), nil).want(200)) {
		if f.ID == h.tennis {
			tennis = f
		}
	}
	courts := func(status string) []object {
		return []object{{"id": h.courts[0], "name": "Court 1", "capacity": 4, "status": status}, {"id": h.courts[1], "name": "Centre court", "capacity": 4, "status": "active"}}
	}
	change := rulesOf("Tennis", courts("closed"), object{"status": "active", "version": tennis.Version})
	delete(change, "kind")
	h.manager.do("PUT", "/facilities/"+h.tennis.String(), change).wantCode(409, "STILL_BOOKED")
	change["resources"] = courts("active")[:1]
	h.manager.do("PUT", "/facilities/"+h.tennis.String(), change).want(422)
	change["resources"] = courts("active")
	h.desk.do("PUT", "/facilities/"+h.tennis.String(), change).want(403)
	h.manager.do("PUT", "/facilities/"+h.tennis.String(), change).want(204)
	h.manager.do("PUT", "/facilities/"+h.tennis.String(), change).want(409)
}

// TestCancelling checks the refund for the time of cancelling, for members and for the club.
func TestCancelling(t *testing.T) {
	t.Parallel()
	h := newLounge(t)
	for i, tc := range []struct {
		before  time.Duration
		percent int
	}{{25 * time.Hour, 100}, {23 * time.Hour, 50}, {5 * time.Hour, 50}, {3 * time.Hour, 0}} {
		id := h.book1(h.asha, slotOf(h.tennis, h.at(5, 8+i), h.ashaMe))
		h.moveSession(id, time.Now().Add(tc.before))
		b := h.show(h.asha, id)
		if b.RefundPercent != tc.percent {
			t.Errorf("%s before: %d percent, want %d", tc.before, b.RefundPercent, tc.percent)
		}
		h.asha.do("POST", do("bookings", id, "cancel"), object{"refund_percent": 100, "reason": "Please"}).want(map[bool]int{true: 204, false: 403}[tc.percent == 100])
		if tc.percent != 100 {
			h.asha.do("POST", do("bookings", id, "cancel"), object{}).want(204)
		}
		if got := h.bill(h.asha, *b.BillID); got.OpenMinor != 20000-200*tc.percent {
			t.Errorf("%s before: %d are still open", tc.before, got.OpenMinor)
		}
		h.asha.do("POST", do("bookings", id, "cancel"), object{}).want(409)
	}

	// Paid already, so the club owes it. The desk pays it back, and cannot pay back more.
	id := h.book1(h.ravi, slotOf(h.tennis, h.at(6, 8), h.raviMe))
	bill := *h.show(h.ravi, id).BillID
	pay := do("club-bills", bill, "payments")
	h.desk.do("POST", pay, h.paid(20001)).want(422)
	h.ravi.do("POST", pay, h.paid(100)).want(403)
	h.desk.do("POST", pay, h.paid(20000)).want(201)
	h.moveSession(id, time.Now().Add(10*time.Hour))
	h.ravi.do("POST", do("bookings", id, "cancel"), object{}).want(204)
	if b := h.bill(h.ravi, bill); b.OwedBackMinor != 10000 || b.OpenMinor != 0 {
		t.Errorf("after half of it was taken off: %+v", b)
	}
	refunds := do("club-bills", bill, "refunds")
	h.desk.do("POST", refunds, h.paid(10001)).want(422)
	h.desk.do("POST", refunds, h.paid(10000)).want(201)
	b := h.bill(h.desk, bill)
	if b.OwedBackMinor != 0 || len(b.Entries) != 3 {
		t.Errorf("after paying back: %+v", b)
	}
	// The payment cannot vanish while money went back on it.
	entry := func(kind string) uuid.UUID {
		return scalar[uuid.UUID](h.env, `SELECT id FROM club.bill_entries WHERE bill_id = $1 AND kind = $2`, bill, kind)
	}
	undo := func(kind string) string { return do("club-bill-entries", entry(kind), "undo") }
	h.desk.do("POST", undo("payment"), object{"reason": "Wrong bill"}).want(403)
	h.desk.do("POST", do("club-bills", bill, "credits"), object{"amount_minor": 1, "reason": "A favour"}).want(403)
	h.keeper.do("POST", undo("payment"), object{"reason": "Wrong bill"}).wantCode(409, "REFUNDED")
	h.keeper.do("POST", undo("refund"), object{"reason": "Not handed over"}).want(204)
	h.keeper.do("POST", undo("refund"), object{"reason": "Again"}).wantCode(409, "ALREADY_UNDONE")
	h.keeper.do("POST", undo("payment"), object{"reason": "Wrong bill"}).want(204)
	if b := h.bill(h.desk, bill); b.OpenMinor != 10000 || b.OwedBackMinor != 0 {
		t.Errorf("after undoing both: %+v", b)
	}

	// Somebody who never came pays, unless the manager says otherwise.
	id = h.book1(h.ravi, slotOf(h.tennis, h.at(7, 8), h.raviMe))
	missed := *h.show(h.ravi, id).BillID
	h.moveSession(id, time.Now().Add(-3*time.Hour))
	if got := h.show(h.ravi, id); got.Status != "missed" || got.Cancellable {
		t.Errorf("a booking nobody came to: %+v", got)
	}
	h.ravi.do("POST", do("bookings", id, "cancel"), object{}).wantCode(409, "TOO_LATE")
	h.desk.do("POST", do("bookings", id, "cancel"), object{"refund_percent": 100, "reason": "Ill"}).want(403)
	h.manager.do("POST", do("bookings", id, "cancel"), object{"refund_percent": 100}).want(422)
	h.manager.do("POST", do("bookings", id, "cancel"), object{"refund_percent": 100, "reason": "Ill"}).want(204)
	if b := h.bill(h.ravi, missed); b.OpenMinor != 0 {
		t.Errorf("after the manager waived it: %+v", b)
	}

	// Bookings keep the rules they were made with.
	id = h.book1(h.ravi, slotOf(h.tennis, h.at(8, 8), h.raviMe))
	rules := object{
		"name": "Lake Club", "status": "active", "accepts_outsiders": false, "due_days": 7, "block_after_days": 15,
		"full_refund_hours": 500, "part_refund_hours": 400, "part_refund_percent": 10, "waitlist_until_hours": 2, "version": 1,
	}
	h.desk.do("PATCH", "/clubs/"+h.club.String(), rules).want(403)
	h.manager.do("PATCH", "/clubs/"+h.club.String(), with(rules, object{"part_refund_hours": 501})).want(422)
	h.manager.do("PATCH", "/clubs/"+h.club.String(), rules).want(204)
	if got := h.show(h.ravi, id).RefundPercent; got != 100 {
		t.Errorf("a booking from before the change: %d percent", got)
	}
	if got := h.show(h.ravi, h.book1(h.ravi, slotOf(h.tennis, h.at(8, 9), h.raviMe))).RefundPercent; got != 0 {
		t.Errorf("a booking from after the change: %d percent", got)
	}
}

// TestWaitingList checks who gets a place that becomes free, and until when.
func TestWaitingList(t *testing.T) {
	t.Parallel()
	h := newLounge(t)
	nedMember, nedMe := h.member(h.nedHome, h.solo)
	court := object{"resource_id": h.courts[0]}
	ashas := h.book1(h.asha, slotOf(h.tennis, h.at(2, 10), h.ashaMe, court))
	h.ravi.do("POST", h.in("bookings"), slotOf(h.tennis, h.at(2, 10), h.raviMe, court)).wantCode(409, "NO_PLACE")
	ravis := h.book1(h.ravi, slotOf(h.tennis, h.at(2, 10), h.raviMe, court, object{"wait": true}))
	neds := h.book1(h.ned, slotOf(h.tennis, h.at(2, 10), nedMe, court, object{"wait": true}))
	if b := h.show(h.ravi, ravis); b.Status != "waiting" || b.BillID != nil {
		t.Errorf("waiting: %+v", b)
	}
	h.ravi.do("POST", do("bookings", ravis, "take-place"), nil).wantCode(409, "NO_PLACE")

	// Ravi is suspended when the court becomes free, so Ned gets it.
	h.manager.do("POST", do("club-memberships", h.raviMember, "suspend"), object{"reason": "Broke the net"}).want(204)
	h.asha.do("POST", do("bookings", ashas, "cancel"), object{}).want(204)
	got := h.show(h.ned, neds)
	if got.Status != "booked" || got.BillID == nil || got.History[len(got.History)-1].Kind != "moved_up" && got.History[0].Kind != "moved_up" {
		t.Errorf("Ned: %+v", got)
	}
	if b := h.show(h.ravi, ravis); b.Status != "waiting" {
		t.Errorf("Ravi, suspended: %+v", b)
	}
	h.work()
	if !strings.Contains(strings.Join(h.told(h.ned), "\n"), "You got a place: Tennis, Court 1") {
		t.Errorf("Ned was told %v", h.told(h.ned))
	}
	h.manager.do("POST", do("club-memberships", h.raviMember, "resume"), nil).want(204)

	// Shortly before the start nobody is moved up. Whoever comes first takes the place.
	h.moveSession(neds, time.Now().Add(90*time.Minute))
	h.ned.do("POST", do("bookings", neds, "cancel"), object{}).want(204)
	if b := h.show(h.ravi, ravis); b.Status != "waiting" || !b.PlaceFree {
		t.Errorf("Ravi shortly before: %+v", b)
	}
	h.work()
	if !strings.Contains(strings.Join(h.told(h.ravi), "\n"), "A place is free") {
		t.Errorf("Ravi was told %v", h.told(h.ravi))
	}
	h.ravi.do("POST", do("bookings", ravis, "take-place"), nil).want(204)
	b := h.show(h.ravi, ravis)
	if b.Status != "booked" || b.OpenMinor != 20000 || b.RefundPercent != 100 {
		t.Errorf("Ravi took it: %+v", b) // A place that came at short notice can be given back for free.
	}
	h.exec(`UPDATE club.bookings SET moved_up_at = now() - interval '2 hours' WHERE id = $1`, ravis)
	if b := h.show(h.ravi, ravis); b.RefundPercent != 0 {
		t.Errorf("two hours later: %+v", b)
	}

	// Ending a membership gives its places to others, and pays everything back.
	mine := h.book1(h.ned, slotOf(h.tennis, h.at(4, 10), nedMe, court))
	after := h.book1(h.asha, slotOf(h.tennis, h.at(4, 10), h.ashaMe, court, object{"wait": true}))
	h.manager.do("POST", do("club-memberships", nedMember, "end"), object{"reason": "Moved away"}).want(204)
	if a, b := h.show(h.asha, after), h.show(h.desk, mine); a.Status != "booked" || b.Status != "cancelled" || h.bill(h.desk, *b.BillID).OpenMinor != 0 {
		t.Errorf("after Ned left: %+v, %+v", a, b)
	}
	// Ned still sees what they owe for the time as a member, and can ask again.
	if m := h.membership(h.ned, nedMember); m.State != "ended" || m.OpenMinor != 100000 {
		t.Errorf("Ned's old membership: %+v", m)
	}
	h.ned.do("POST", h.in("applications"), object{"plan_id": h.solo}).want(201)
}

// told lists the titles of what someone was told.
func (h *lounge) told(c *client) []string {
	h.t.Helper()
	var out []string
	for _, n := range data[[]struct{ Title string }](c.do("GET", "/notifications", nil).want(200)) {
		out = append(out, n.Title)
	}
	return out
}

type membershipView struct {
	State     string
	Number    *int
	Blocked   bool
	Renewable bool
	OpenMinor int `json:"open_minor"`
	Version   int
	Mine      bool
	Can       []string
	People    []struct {
		ID   uuid.UUID
		Name string
	}
	Terms []struct {
		StartsOn string     `json:"starts_on"`
		EndsOn   string     `json:"ends_on"`
		BillID   *uuid.UUID `json:"bill_id"`
	}
	History []struct{ Kind string }
}

func (h *lounge) membership(c *client, id uuid.UUID) membershipView {
	h.t.Helper()
	return data[membershipView](c.do("GET", "/club-memberships/"+id.String(), nil).want(200))
}

// TestMemberships follows a family from the request to the renewal.
func TestMemberships(t *testing.T) {
	t.Parallel()
	h := newLounge(t)
	unit := scalar[uuid.UUID](h.env, `SELECT unit_id FROM property.occupancies o JOIN property.household_members m ON m.occupancy_id = o.id WHERE m.resident_id = $1`, h.nedHome)
	occupancy := scalar[uuid.UUID](h.env, `SELECT id FROM property.occupancies WHERE unit_id = $1`, unit)
	tia := h.resident(h.tenant, h.society, "Tia", nil)
	h.exec(`INSERT INTO property.household_members (tenant_id, society_id, occupancy_id, resident_id, relationship, valid_from, created_by)
		SELECT tenant_id, society_id, id, $2, 'child', '2020-01-01', created_by FROM property.occupancies WHERE id = $1`, occupancy, tia)

	home := data[[]struct {
		ID   uuid.UUID
		Name string
		You  bool
	}](h.ned.do("GET", h.in("household"), nil).want(200))
	if len(home) != 2 || !home[0].You || home[1].ID != tia {
		t.Fatalf("Ned's household: %+v", home)
	}
	apply := h.in("applications")
	h.ned.do("POST", apply, object{"plan_id": h.solo, "resident_ids": []uuid.UUID{tia}}).want(422)
	h.ned.do("POST", apply, object{"plan_id": h.family, "resident_ids": []uuid.UUID{h.ashaHome}}).want(422)
	id := data[created](h.ned.do("POST", apply, object{"plan_id": h.family, "resident_ids": []uuid.UUID{tia}, "note": "We swim"}).want(201)).ID
	h.ned.do("POST", apply, object{"plan_id": h.solo}).wantCode(409, "ALREADY_A_MEMBER")
	h.work()
	if !slices.Contains(h.told(h.manager), "Ned wants to join Lake Club") {
		t.Errorf("the manager was told %v", h.told(h.manager))
	}
	if m := h.membership(h.ned, id); m.State != "applied" || m.Number != nil || len(m.People) != 2 || len(m.Can) != 0 || !m.Mine {
		t.Errorf("a request: %+v", m)
	}
	nedMe := scalar[uuid.UUID](h.env, `SELECT id FROM club.people WHERE membership_id = $1 AND is_main`, id)
	h.ned.do("POST", h.in("bookings"), slotOf(h.pool, h.at(1, 10), nedMe)).wantCode(409, "NOT_COVERED")
	h.ned.do("POST", do("club-memberships", id, "approve"), object{}).want(403)
	h.asha.do("POST", do("club-memberships", id, "approve"), object{}).want(403)
	h.desk.do("POST", do("club-memberships", id, "approve"), object{}).want(403)
	h.manager.do("POST", do("club-memberships", id, "approve"), object{}).want(204)
	h.manager.do("POST", do("club-memberships", id, "approve"), object{}).want(409)
	h.manager.do("POST", do("club-memberships", id, "decline"), object{"reason": "x"}).want(409)
	m := h.membership(h.ned, id)
	if m.State != "current" || m.Number == nil || *m.Number != 3 || m.OpenMinor != 180000 || m.Renewable || len(m.Terms) != 1 || m.Terms[0].StartsOn != iso(h.today) {
		t.Errorf("a new membership: %+v", m)
	}
	h.ned.do("POST", do("club-memberships", id, "renew"), object{}).wantCode(409, "TOO_EARLY")
	h.book1(h.ned, slotOf(h.pool, h.at(1, 10), nedMe))

	// The main member changes who shares it, with people of the household only.
	people := "/club-memberships/" + id.String() + "/people"
	h.ned.do("PUT", people, object{"people": []object{{"resident_id": h.ashaHome}}, "version": m.Version}).want(422)
	h.ned.do("PUT", people, object{"people": []object{{"name": "A friend"}}, "version": m.Version}).want(422)
	h.ned.do("PUT", people, object{"people": []object{}, "version": m.Version}).want(204)
	h.ned.do("PUT", people, object{"people": []object{}, "version": m.Version}).want(409)
	h.ned.do("PUT", people, object{"people": []object{{"resident_id": tia}}, "version": m.Version + 1}).want(204)
	if got := h.membership(h.desk, id).People; len(got) != 2 || got[1].Name != "Tia" {
		t.Errorf("its people: %+v", got)
	}

	// The term is nearly over. Renewing goes on where it ends.
	h.exec(`UPDATE club.terms SET starts_on = starts_on - 20, ends_on = ends_on - 20 WHERE membership_id = $1`, id)
	ends := h.membership(h.ned, id).Terms[0].EndsOn
	h.ned.do("POST", do("club-memberships", id, "renew"), object{"plan_id": h.solo}).want(422)
	h.asha.do("POST", do("club-memberships", id, "renew"), object{}).want(404)
	h.ned.do("POST", do("club-memberships", id, "renew"), object{}).want(204)
	h.ned.do("POST", do("club-memberships", id, "renew"), object{}).wantCode(409, "TOO_EARLY")
	m = h.membership(h.ned, id)
	next, _ := time.Parse(time.DateOnly, ends)
	if len(m.Terms) != 2 || !slices.ContainsFunc(m.Terms, func(x struct {
		StartsOn string     `json:"starts_on"`
		EndsOn   string     `json:"ends_on"`
		BillID   *uuid.UUID `json:"bill_id"`
	},
	) bool {
		return x.StartsOn == iso(next.AddDate(0, 0, 1))
	}) || m.OpenMinor != 360000 {
		t.Errorf("after renewing: %+v", m)
	}

	// Outsiders only where the club wants them.
	outsider := object{"plan_id": h.solo, "people": []object{{"name": "Olga", "email": "olga@example.com"}}}
	h.manager.do("POST", h.in("memberships"), outsider).want(422)
	h.exec(`UPDATE club.clubs SET accepts_outsiders = true WHERE id = $1`, h.club)
	h.manager.do("POST", h.in("memberships"), outsider).want(201)
	h.manager.do("POST", h.in("memberships"), object{"plan_id": h.solo, "people": []object{{"resident_id": h.ashaHome, "name": ""}}}).wantCode(409, "ALREADY_A_MEMBER")
}

// TestWhoGetsIn checks that a membership stops counting when it is over, suspended or unpaid.
func TestWhoGetsIn(t *testing.T) {
	t.Parallel()
	h := newLounge(t)
	h.work()
	check := "/societies/" + h.society.String() + "/club-check"
	card := func(c *client, person uuid.UUID) string {
		t.Helper()
		return data[struct{ Code string }](c.do("GET", do("club-people", person, "card"), nil).want(200)).Code
	}
	type checked struct {
		State    string
		Name     string
		Blocked  bool
		Bookings []struct{ ID uuid.UUID }
	}
	read := func(c *client, code string) checked {
		t.Helper()
		return data[checked](c.do("POST", check, object{"code": code}).want(200))
	}
	code := card(h.asha, h.ashaMe)
	h.ravi.do("GET", do("club-people", h.ashaMe, "card"), nil).want(404)
	if got := read(h.desk, code); got.State != "current" || got.Name != "Asha" || got.Blocked {
		t.Errorf("Asha's card: %+v", got)
	}
	guard := h.societyPerson("gita", h.tenant, h.society)
	gate := scalar[uuid.UUID](h.env, `INSERT INTO security.gates (tenant_id, society_id, name) VALUES ($1, $2, 'Main gate') RETURNING id`, h.tenant, h.society)
	h.role(guard, "gate_guard", "gate", &h.tenant, &h.society, &gate)
	g := h.signIn(guard)
	if got := read(g, code); got.State != "current" || len(got.Bookings) != 0 {
		t.Errorf("at the gate: %+v", got)
	}
	h.asha.do("POST", check, object{"code": code}).want(403)
	h.desk.do("POST", check, object{"code": code[:len(code)-1] + "0"}).want(map[bool]int{true: 200, false: 404}[strings.HasSuffix(code, "0")])
	h.desk.do("POST", check, object{"code": "club.x.1.y"}).wantCode(404, "CARD_UNKNOWN")
	// A new card makes the old one worthless.
	h.asha.do("POST", do("club-people", h.ashaMe, "card"), nil).want(204)
	h.desk.do("POST", check, object{"code": code}).wantCode(404, "CARD_UNKNOWN")
	code = card(h.asha, h.ashaMe)

	// Checking in, on the day itself. The session is moved to now, whatever the time of day is.
	id := h.book1(h.asha, slotOf(h.tennis, h.at(1, 10), h.ashaMe, object{"guests": []string{"Meera"}, "resource_id": h.courts[0]}))
	h.desk.do("POST", do("bookings", id, "check-in"), object{"positions": []int{1}}).wantCode(409, "TOO_EARLY")
	h.moveSession(id, time.Now().Add(-time.Second))
	h.asha.do("POST", do("bookings", id, "check-in"), object{}).want(403)
	if got := read(h.desk, code); len(got.Bookings) != 1 || got.Bookings[0].ID != id {
		t.Errorf("today's bookings: %+v", got)
	}
	h.desk.do("POST", do("bookings", id, "check-in"), object{"positions": []int{1}}).want(204)
	h.desk.do("POST", do("bookings", id, "check-in"), object{}).want(204)
	if b := h.show(h.asha, id); b.Status != "arrived" || b.Arrived != 2 {
		t.Errorf("after they came: %+v", b)
	}

	suspend := func(m uuid.UUID, step string, body any) {
		t.Helper()
		h.manager.do("POST", do("club-memberships", m, step), body).want(204)
	}
	ravis := h.book1(h.ravi, slotOf(h.tennis, h.at(1, 12), h.raviMe, object{"resource_id": h.courts[1]}))
	suspend(h.raviMember, "suspend", object{"reason": "Broke the net"})
	h.moveSession(ravis, time.Now().Add(-time.Second))
	h.desk.do("POST", do("bookings", ravis, "check-in"), object{}).wantCode(409, "NOT_COVERED")
	h.ravi.do("POST", h.in("bookings"), slotOf(h.pool, h.at(1, 10), h.raviMe)).wantCode(409, "NOT_COVERED")
	if got := read(h.desk, card(h.ravi, h.raviMe)); got.State != "suspended" {
		t.Errorf("Ravi's card: %+v", got)
	}
	suspend(h.raviMember, "resume", nil)
	h.desk.do("POST", do("bookings", ravis, "check-in"), object{}).want(204)

	// Two weeks after the bill was due the member can no longer book, until the club makes an exception.
	late := func(m uuid.UUID, days int) {
		t.Helper()
		h.exec(`ALTER TABLE club.bills DISABLE TRIGGER keep_record`)
		h.exec(`UPDATE club.bills SET issued_on = $2::date - 1, due_on = $2 WHERE membership_id = $1 AND kind = 'membership'`, m, h.today.AddDate(0, 0, -days))
		h.exec(`ALTER TABLE club.bills ENABLE TRIGGER keep_record`)
	}
	late(h.ashaMember, 14)
	free := h.book1(h.asha, slotOf(h.pool, h.at(1, 10), h.ashaMe))
	late(h.ashaMember, 15)
	h.asha.do("POST", h.in("bookings"), slotOf(h.pool, h.at(1, 11), h.ashaMe)).wantCode(409, "BILL_LATE")
	h.desk.do("POST", h.in("bookings"), slotOf(h.pool, h.at(1, 11), h.ashaMe, object{"membership_id": h.ashaMember})).wantCode(409, "BILL_LATE")
	if m := h.membership(h.asha, h.ashaMember); !m.Blocked || m.State != "current" || h.show(h.asha, free).Status != "booked" {
		t.Errorf("a member with a late bill: %+v", m)
	}
	lenient := object{"until": iso(h.today.AddDate(0, 0, 5)), "reason": "Pays on Friday"}
	h.desk.do("POST", do("club-memberships", h.ashaMember, "lenient"), lenient).want(403)
	h.manager.do("POST", do("club-memberships", h.ashaMember, "lenient"), lenient).want(204)
	h.book1(h.asha, slotOf(h.pool, h.at(1, 11), h.ashaMe))
	h.exec(`UPDATE club.memberships SET lenient_until = $2 WHERE id = $1`, h.ashaMember, h.today.AddDate(0, 0, -1))
	h.asha.do("POST", h.in("bookings"), slotOf(h.pool, h.at(1, 12), h.ashaMe)).wantCode(409, "BILL_LATE")
	bill := scalar[uuid.UUID](h.env, `SELECT id FROM club.bills WHERE membership_id = $1 AND kind = 'membership'`, h.ashaMember)
	h.desk.do("POST", do("club-bills", bill, "payments"), with(h.paid(100000), object{"happened_on": iso(h.today)})).want(201)
	h.book1(h.asha, slotOf(h.pool, h.at(1, 12), h.ashaMe))

	// The term is over since yesterday.
	h.exec(`UPDATE club.terms SET starts_on = $2::date - 30, ends_on = $2 WHERE membership_id = $1`, h.ashaMember, h.today.AddDate(0, 0, -1))
	if got := read(h.desk, code); got.State != "expired" {
		t.Errorf("an expired card: %+v", got)
	}
	h.asha.do("POST", h.in("bookings"), slotOf(h.pool, h.at(1, 13), h.ashaMe)).wantCode(409, "NOT_COVERED")
	m := h.membership(h.asha, h.ashaMember)
	if m.State != "expired" || !m.Renewable {
		t.Errorf("an expired membership: %+v", m)
	}
	h.asha.do("POST", do("club-memberships", h.ashaMember, "renew"), object{}).want(204)
	if m := h.membership(h.asha, h.ashaMember); m.State != "current" || !slices.ContainsFunc(m.Terms, func(x struct {
		StartsOn string     `json:"starts_on"`
		EndsOn   string     `json:"ends_on"`
		BillID   *uuid.UUID `json:"bill_id"`
	},
	) bool {
		return x.StartsOn == iso(h.today)
	}) {
		t.Errorf("renewed after a gap: %+v", m)
	}
}

// TestClubReminders brings the reminders forward and checks that each still has a point.
func TestClubReminders(t *testing.T) {
	t.Parallel()
	h := newLounge(t)
	h.work()
	due := func() []string {
		t.Helper()
		h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE processed_at IS NULL AND event_type IN ('club.term', 'club.bill')`)
		h.work()
		return h.told(h.asha)
	}
	// Nothing is late yet, and the terms run for a month; the texts say so on the right days only.
	h.exec(`ALTER TABLE club.bills DISABLE TRIGGER keep_record`)
	h.exec(`UPDATE club.bills SET issued_on = $1::date - 31, due_on = $1::date - 30`, h.today)
	h.exec(`ALTER TABLE club.bills ENABLE TRIGGER keep_record`)
	bill := scalar[uuid.UUID](h.env, `SELECT id FROM club.bills WHERE membership_id = $1`, h.raviMember)
	h.desk.do("POST", do("club-bills", bill, "payments"), h.paid(100000)).want(201)
	told := strings.Join(due(), "\n")
	for _, want := range []string{"Your bill from Lake Club is late", "You cannot book at Lake Club until you pay", "Your membership of Lake Club ends on", "Your membership of Lake Club is over"} {
		if !strings.Contains(told, want) {
			t.Errorf("Asha was not told %q:\n%s", want, told)
		}
	}
	for _, x := range h.told(h.ravi) {
		if strings.Contains(x, "bill") {
			t.Errorf("Ravi, who paid, was told %q", x)
		}
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM integrations.outbox_events WHERE event_type LIKE 'club.%' AND last_error IS NOT NULL`); n != 0 {
		t.Errorf("%d reminders failed", n)
	}
}

// TestClubEvents plans a weekly class, takes a court for it, and cancels it.
func TestClubEvents(t *testing.T) {
	t.Parallel()
	h := newLounge(t)
	h.book1(h.ravi, slotOf(h.tennis, h.at(9, 18), h.raviMe, object{"resource_id": h.courts[0]}))
	class := newEvent(h.at(2, 18), object{"kind": "class", "title": "Coaching", "capacity": 4, "price_minor": 30000, "resource_id": h.courts[0], "weeks": 2})
	h.manager.do("POST", h.in("events"), class).wantCode(409, "TIME_TAKEN") // Ravi plays there a week later.
	h.manager.do("POST", h.in("events"), with(class, object{"capacity": 5, "weeks": 1})).want(422)
	h.desk.do("POST", h.in("events"), class).want(403)
	id := data[created](h.manager.do("POST", h.in("events"), with(class, object{"weeks": 1})).want(201)).ID
	h.manager.do("POST", do("club-events", id, "sessions"), object{"starts_at": h.at(16, 18), "ends_at": h.at(16, 20), "weeks": 2}).want(204)
	h.manager.do("POST", do("club-events", id, "sessions"), object{"starts_at": h.at(-1, 18), "ends_at": h.at(16, 20), "weeks": 1}).want(422)
	e := h.event(h.asha, id)
	if len(e.Dates) != 3 || !e.Dates[2].StartsAt.Equal(h.at(23, 18)) || e.Dates[0].Free != 4 {
		t.Fatalf("the class: %+v", e)
	}
	h.asha.do("POST", h.in("bookings"), slotOf(h.tennis, h.at(2, 18), h.ashaMe, object{"resource_id": h.courts[0]})).wantCode(409, "NO_PLACE")
	first := h.book1(h.asha, object{"session_id": e.Dates[0].ID, "person_ids": []uuid.UUID{h.ashaMe}})
	second := h.book1(h.asha, object{"session_id": e.Dates[1].ID, "person_ids": []uuid.UUID{h.ashaMe}})
	if b := h.show(h.asha, first); b.What != "Coaching" || b.PriceMinor != 30000 || h.bill(h.asha, *b.BillID).Kind != "event" {
		t.Errorf("a place in the class: %+v", b)
	}
	h.asha.do("POST", do("club-sessions", e.Dates[0].ID, "cancel"), object{"reason": "x"}).want(403)
	h.manager.do("POST", do("club-sessions", e.Dates[0].ID, "cancel"), object{"reason": "Rain"}).want(204)
	h.manager.do("POST", do("club-sessions", e.Dates[0].ID, "cancel"), object{"reason": "Rain"}).want(409)
	if a, b := h.show(h.asha, first), h.show(h.asha, second); a.Status != "cancelled" || b.Status != "booked" {
		t.Errorf("after one date was cancelled: %+v, %+v", a, b)
	}
	h.manager.do("PATCH", "/club-events/"+id.String(), object{"title": "Coaching with Uma", "led_by": "Uma", "version": e.Version}).want(204)
	h.manager.do("POST", do("club-events", id, "cancel"), object{"reason": "Uma is ill"}).want(204)
	h.manager.do("POST", do("club-events", id, "cancel"), object{"reason": "Uma is ill"}).want(409)
	b := h.show(h.asha, second)
	if b.Status != "cancelled" || h.bill(h.asha, *b.BillID).OpenMinor != 0 || h.event(h.asha, id).Status != "cancelled" {
		t.Errorf("after the class was cancelled: %+v", b)
	}
	h.work()
	if !strings.Contains(strings.Join(h.told(h.asha), "\n"), "Your booking was cancelled: Coaching") {
		t.Errorf("Asha was told %v", h.told(h.asha))
	}
	h.asha.do("POST", h.in("bookings"), object{"session_id": e.Dates[2].ID, "person_ids": []uuid.UUID{h.ashaMe}}).wantCode(409, "CANCELLED")
	// The court is free again.
	h.book1(h.asha, slotOf(h.tennis, h.at(2, 18), h.ashaMe, object{"resource_id": h.courts[0]}))
}

// TestRestaurant takes orders for a member and for someone who pays at once.
func TestRestaurant(t *testing.T) {
	t.Parallel()
	h := newLounge(t)
	_, waiter := h.clubPerson("wes", "club_restaurant", h.club)
	place := h.facility("Terrace", object{"kind": "restaurant"}, object{"id": nil, "name": "Table 1", "capacity": 2, "status": "active"}, object{"id": nil, "name": "Table 2", "capacity": 6, "status": "active"})
	menu := do("facilities", place, "menu")
	dish := func(name string, minor int) uuid.UUID {
		return data[created](h.manager.do("POST", menu, object{"section": "Mains", "name": name, "price_minor": minor}).want(201)).ID
	}
	thali, soup := dish("Thali", 25000), dish("Soup", 12000)
	h.manager.do("POST", menu, object{"section": "Mains", "name": "thali", "price_minor": 1}).want(422)
	h.manager.do("POST", do("facilities", h.pool, "menu"), object{"section": "Mains", "name": "Fish", "price_minor": 1}).want(404)
	waiter.do("POST", menu, object{"section": "Mains", "name": "Cake", "price_minor": 1}).want(403)
	if got := ids(h.asha.do("GET", menu, nil).want(200)); len(got) != 2 {
		t.Errorf("the menu: %v", got)
	}
	// Three people get the table for six, two the small one.
	h.exec(`UPDATE club.facilities SET max_guests = 5 WHERE id = $1`, place)
	if b := h.show(h.asha, h.book1(h.asha, slotOf(place, h.at(1, 20), h.ashaMe, object{"guests": []string{"A", "B"}}))); b.What != "Terrace, Table 2" || b.BillID != nil {
		t.Errorf("a table for three: %+v", b)
	}
	if b := h.show(h.ravi, h.book1(h.ravi, slotOf(place, h.at(1, 20), h.raviMe))); b.What != "Terrace, Table 1" {
		t.Errorf("a table for one: %+v", b)
	}

	orders := do("facilities", place, "orders")
	item := func(id uuid.UUID, n int) object { return object{"menu_item_id": id, "quantity": n} }
	h.asha.do("POST", orders, object{"items": []object{item(thali, 1)}}).want(403)
	waiter.do("POST", orders, object{"items": []object{}}).want(422)
	waiter.do("POST", orders, object{"items": []object{item(thali, 1), item(thali, 1)}}).want(422)
	id := data[created](waiter.do("POST", orders, object{"membership_id": h.ashaMember, "items": []object{item(thali, 2)}}).want(201)).ID
	// The price goes up and the soup sells out. What was ordered keeps its price.
	h.manager.do("PATCH", "/menu-items/"+thali.String(), object{"section": "Mains", "name": "Thali", "price_minor": 30000, "status": "active", "version": 1}).want(204)
	h.manager.do("PATCH", "/menu-items/"+soup.String(), object{"section": "Mains", "name": "Soup", "price_minor": 12000, "status": "sold_out", "version": 1}).want(204)
	change := object{"membership_id": h.ashaMember, "items": []object{item(thali, 3)}, "version": 1}
	waiter.do("PUT", "/orders/"+id.String(), with(change, object{"items": []object{item(soup, 1)}})).want(422)
	waiter.do("PUT", "/orders/"+id.String(), change).want(204)
	waiter.do("POST", do("orders", id, "bill"), object{"version": 1}).want(409)
	type orderView struct {
		Status     string
		TotalMinor int        `json:"total_minor"`
		BillID     *uuid.UUID `json:"bill_id"`
	}
	waiter.do("POST", do("orders", id, "bill"), object{"version": 2}).want(204)
	o := data[orderView](waiter.do("GET", "/orders/"+id.String(), nil).want(200))
	if o.Status != "billed" || o.TotalMinor != 75000 {
		t.Fatalf("the order: %+v", o)
	}
	if b := h.bill(h.asha, *o.BillID); b.Kind != "restaurant" || b.OpenMinor != 75000 || b.DueOn != iso(h.today.AddDate(0, 0, 7)) {
		t.Errorf("its bill: %+v", b)
	}
	waiter.do("POST", do("orders", id, "cancel"), object{"reason": "x"}).want(409)
	h.asha.do("GET", "/orders/"+id.String(), nil).want(403)

	guest := data[created](waiter.do("POST", orders, object{"customer_name": "Room party", "items": []object{item(thali, 1)}}).want(201)).ID
	waiter.do("POST", do("orders", guest, "bill"), object{"version": 1}).want(204)
	o = data[orderView](waiter.do("GET", "/orders/"+guest.String(), nil).want(200))
	if b := h.bill(waiter, *o.BillID); b.BillTo != "Room party" || b.DueOn != iso(h.today) {
		t.Errorf("a guest's bill: %+v", b)
	}
	waiter.do("POST", do("club-bills", *o.BillID, "payments"), h.paid(30000)).want(201)
	gone := data[created](waiter.do("POST", orders, object{"items": []object{item(thali, 1)}}).want(201)).ID
	waiter.do("POST", do("orders", gone, "cancel"), object{"reason": "They left"}).want(204)
	if got := ids(waiter.do("GET", h.in("orders?open=true"), nil).want(200)); len(got) != 0 {
		t.Errorf("open orders: %v", got)
	}
}

// TestClubsAreApart has two clubs in one society. Neither its people nor its money reach the other club
// or the society, and the society's own people do not reach the money of a club.
func TestClubsAreApart(t *testing.T) {
	t.Parallel()
	h := newLounge(t)
	palm, palmBook, _, palmKeeper := h.openClub("Palm Club", func(club uuid.UUID) *client {
		_, c := h.clubPerson("pia", "club_accountant", club)
		return c
	})
	_, palmManager := h.clubPerson("max", "club_manager", palm)
	treasurer := h.signIn(h.societyPerson("tom", h.tenant, h.society, "treasurer"))
	bill := scalar[uuid.UUID](h.env, `SELECT id FROM club.bills WHERE membership_id = $1`, h.ashaMember)
	booking := h.book1(h.asha, slotOf(h.tennis, h.at(1, 10), h.ashaMe))
	societyBook := scalar[uuid.UUID](h.env, `SELECT id FROM finance.books WHERE club_id IS NULL`)

	// The other club's people.
	for _, path := range []string{
		"/clubs/" + h.club.String(), h.in("memberships"), h.in("bookings"), h.in("bills"), h.in("report"), h.in("books"), h.in("tills"), "/club-memberships/" + h.ashaMember.String(),
		"/bookings/" + booking.String(), "/club-bills/" + bill.String(), "/books/" + h.book.String() + "/accounts",
	} {
		for name, c := range map[string]*client{"manager": palmManager, "accountant": palmKeeper} {
			if got := c.do("GET", path, nil); got.status != 404 && got.status != 403 {
				t.Errorf("the other club's %s reads %s: %d", name, path, got.status)
			}
		}
	}
	if got := ids(palmManager.do("GET", "/societies/"+h.society.String()+"/clubs", nil).want(200)); !slices.Equal(got, []uuid.UUID{palm}) {
		t.Errorf("the other manager sees %v", got)
	}
	palmManager.do("PATCH", "/clubs/"+h.club.String(), object{}).want(404)
	palmManager.do("POST", do("bookings", booking, "cancel"), object{}).want(404)
	palmKeeper.do("POST", do("club-bills", bill, "credits"), object{"amount_minor": 1, "reason": "x"}).want(404)
	palmKeeper.do("GET", "/books/"+palmBook.String()+"/trial-balance?until="+iso(h.today), nil).want(200)

	// People of a club in the society's administration.
	for name, c := range map[string]*client{"manager": h.manager, "accountant": h.keeper, "receptionist": h.desk} {
		for _, path := range []string{
			"/societies/" + h.society.String() + "/books", "/books/" + societyBook.String() + "/accounts", "/books/" + societyBook.String() + "/trial-balance?until=" + iso(h.today),
			"/societies/" + h.society.String() + "/residents", "/iam/role-assignments", "/audit/events",
		} {
			if got := c.do("GET", path, nil); got.status != 404 && got.status != 403 {
				t.Errorf("the %s of a club reads %s: %d: %s", name, path, got.status, got.body)
			}
		}
	}
	// The manager sees the accounts of their own club, and the receptionist does not.
	h.manager.do("GET", "/books/"+h.book.String()+"/trial-balance?until="+iso(h.today), nil).want(200)
	h.desk.do("GET", h.in("books"), nil).want(403)
	h.desk.do("GET", "/books/"+h.book.String()+"/trial-balance?until="+iso(h.today), nil).want(403)

	// The society's own people and the money of the club.
	for name, c := range map[string]*client{"treasurer": treasurer, "administrator": h.admin} {
		for _, path := range []string{h.in("books"), h.in("bills"), "/club-bills/" + bill.String(), "/books/" + h.book.String() + "/accounts", "/books/" + h.book.String() + "/ledger"} {
			if got := c.do("GET", path, nil); got.status != 404 && got.status != 403 {
				t.Errorf("the %s reads %s: %d", name, path, got.status)
			}
		}
	}

	// The reports of each book. The society has none of the club's income.
	total := func(c *client, book uuid.UUID) int {
		return data[struct {
			DebitMinor int `json:"debit_minor"`
		}](c.do("GET", "/books/"+book.String()+"/trial-balance?until="+iso(h.today), nil).want(200)).DebitMinor
	}
	if a, b, c := total(h.keeper, h.book), total(palmKeeper, palmBook), total(treasurer, societyBook); a != 220000 || b != 0 || c != 0 {
		t.Errorf("the books hold %d, %d and %d", a, b, c)
	}

	// The report of the club: income only for those who may see the accounts.
	type report struct {
		Memberships []struct {
			State string
			Count int
		}
		Facilities []struct {
			Name     string
			Bookings int
			Offered  int
		}
		Income []struct {
			Kind        string
			AmountMinor int `json:"amount_minor"`
		}
	}
	r := data[report](h.desk.do("GET", h.in("report?until="+iso(h.today.AddDate(0, 0, 1))), nil).want(200))
	if r.Income != nil || len(r.Facilities) != 2 || r.Facilities[1].Bookings != 1 && r.Facilities[0].Bookings != 1 || r.Memberships[0].Count != 2 {
		t.Errorf("the receptionist's report: %+v", r)
	}
	h.asha.do("GET", h.in("report"), nil).want(403)
	h.manager.do("GET", h.in("report?from=2020-01-01"), nil).want(400)
	r = data[report](h.keeper.do("GET", h.in("report"), nil).want(200))
	if len(r.Income) == 0 {
		t.Errorf("the accountant's report: %+v", r)
	}
	sum := 0
	for _, x := range r.Income {
		sum += x.AmountMinor
	}
	if sum != 220000 {
		t.Errorf("the income is %d", sum)
	}

	// The accountant records what the club spent.
	accounts := data[[]struct {
		ID   uuid.UUID
		Code string
		Type string
	}](h.keeper.do("GET", "/books/"+h.book.String()+"/accounts", nil).want(200))
	i := slices.IndexFunc(accounts, func(a struct {
		ID   uuid.UUID
		Code string
		Type string
	},
	) bool {
		return a.Type == "expense"
	})
	h.keeper.do("POST", "/books/"+h.book.String()+"/expenses", object{
		"paid_on": iso(h.today), "payee": "Nets Ltd", "description": "Nets", "account_id": accounts[i].ID, "money_account_id": h.bank, "method": "transfer", "amount_minor": 5000,
	}).want(201)
	h.keeper.do("POST", "/books/"+societyBook.String()+"/expenses", object{}).want(404)
}
