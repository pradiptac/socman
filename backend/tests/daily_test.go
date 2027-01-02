package tests

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// What came with phase 23 for every day: places that belong together, the waiting list, who knows which work, and
// visitors who ask by themselves.

func TestPlacesWithOneLimit(t *testing.T) {
	t.Parallel()
	h := newManor(t)
	h.rita.do("POST", h.in("place-groups"), object{"name": "Courts", "max_per_month": 2}).want(403)
	group := data[created](h.office.do("POST", h.in("place-groups"), object{"name": "Courts", "max_per_month": 2}).want(201)).ID
	h.office.do("POST", h.in("place-groups"), object{"name": "courts", "max_per_month": 2}).want(422)
	h.place(object{"name": "x", "group_id": nil})
	h.office.do("POST", h.in("places"), h.rules(object{"name": "y", "group_id": uuid.New()})).want(422)
	one, two := h.place(object{"name": "Court 1", "group_id": group}), h.place(object{"name": "Court 2", "group_id": group})

	// The first of a month, so that all of them are in the same one.
	day := 1
	for h.at(day, 10).Month() != h.at(day+2, 10).Month() {
		day++
	}
	h.book(h.rita, one, h.wish(h.a2, h.at(day, 10)))
	second := h.book(h.rita, two, h.wish(h.a2, h.at(day, 12)))
	third := h.wish(h.a2, h.at(day+1, 10))
	if s := h.rita.do("POST", "/places/"+one.String()+"/bookings", third).status; s != 409 && s != 422 {
		t.Errorf("a third booking of the two courts: %d", s)
	}
	h.book(h.omana, one, h.wish(h.a1, h.at(day+1, 14))) // Each home has its own count.
	h.book(h.rita, h.hall, h.wish(h.a2, h.at(day+1, 10)))
	h.rita.do("POST", step(second, "cancel"), object{"keep_minor": h.show(h.rita, second).CancelCosts}).want(204)
	if s := h.rita.do("POST", "/places/"+two.String()+"/bookings", third).status; s != 201 {
		t.Errorf("after one was cancelled: %d", s)
	}
	// Two requests at once for two courts go through the same count.
	h.office.do("PATCH", "/place-groups/"+group.String(), object{"name": "Courts", "max_per_month": 3, "version": 1}).want(204)
	wish := func(place uuid.UUID) func() response {
		return func() response {
			return h.rita.do("POST", "/places/"+place.String()+"/bookings", h.wish(h.a2, h.at(day+2, 18)))
		}
	}
	if got := atOnce(wish(one), wish(two)); got[201] != 1 {
		t.Errorf("two at once over the limit: %v", got)
	}
	h.office.do("DELETE", "/place-groups/"+group.String(), nil).want(204)
	h.book(h.rita, one, h.wish(h.a2, h.at(day+2, 20)))
}

func TestHolidaysOfOnePlace(t *testing.T) {
	t.Parallel()
	h := newManor(t)
	other := h.place(object{"name": "Court"})
	h.book(h.rita, h.hall, h.wish(h.a2, h.at(5, 10)))
	path := "/places/" + h.hall.String() + "/holidays"
	days := func(n int, more ...object) object {
		return with(object{"days": []object{{"day": iso(h.today.AddDate(0, 0, n)), "name": "Diwali"}}}, more...)
	}
	h.rita.do("POST", path, days(4)).want(403)
	h.office.do("POST", path, days(-1)).want(422)
	h.office.do("POST", path, days(4)).want(204)
	h.office.do("POST", path, days(4)).want(204) // The same again changes nothing.
	if n := scalar[int](h.env, `SELECT count(*) FROM amenity.closures`); n != 1 {
		t.Errorf("%d closures", n)
	}
	if state, _, _ := h.slot(h.rita, h.hall, h.at(4, 10)); state != "closed" {
		t.Errorf("on the holiday it is %s", state)
	}
	if state, _, _ := h.slot(h.rita, other, h.at(4, 10)); state != "free" {
		t.Errorf("the other place is %s", state)
	}
	h.office.do("POST", path, days(5)).wantCode(409, "BOOKED_TIMES")
	h.office.do("POST", path, days(5, object{"cancel_bookings": true})).want(204)
	if !h.told(h.ritaPerson, "cancelled") {
		t.Error("nobody told the home that its booking is gone")
	}
}

type waitingItem struct {
	ID     uuid.UUID
	Status string
	Ahead  int
}

func (h *manor) waiting(c *client) []waitingItem {
	h.t.Helper()
	return data[[]waitingItem](c.do("GET", h.in("place-waiting"), nil).want(200))
}

func TestWaitingForATime(t *testing.T) {
	t.Parallel()
	h := newManor(t)
	leela, a3 := h.person("leela"), h.unit(h.tenant, h.society, "A-103")
	h.lives(h.tenant, h.society, a3, h.resident(h.tenant, h.society, "Leela", &leela), leela)
	third := h.signIn(leela)
	start := h.at(5, 10)
	path := "/places/" + h.hall.String() + "/waiting"
	wait := func(c *client, unit uuid.UUID) response {
		return c.do("POST", path, object{"unit_id": unit, "starts_at": start, "slots": 1})
	}
	wait(h.rita, h.a2).wantCode(409, "TIME_FREE")
	booked := h.book(h.omana, h.hall, h.wish(h.a1, start))
	wait(h.omana, h.a1).wantCode(409, "BOOKED_BY_YOU")
	wait(h.rita, h.a1).want(422)
	first := data[created](wait(h.rita, h.a2).want(201)).ID
	wait(h.rita, h.a2).wantCode(409, "WAITING_ALREADY")
	wait(third, a3).want(201)
	if got := h.waiting(third); len(got) != 1 || got[0].Ahead != 1 {
		t.Errorf("the second in line sees %+v", got)
	}
	if got := h.waiting(h.office); len(got) != 2 {
		t.Errorf("the office sees %+v", got)
	}
	third.do("DELETE", "/place-waiting/"+first.String(), nil).want(404)

	h.omana.do("POST", step(booked, "cancel"), object{"keep_minor": 0}).want(204)
	if !h.told(h.ritaPerson, "Free now: Party hall") || h.told(leela, "Free now") {
		t.Fatal("the first in line was not told, or the second was")
	}
	if got := h.waiting(h.rita); got[0].Status != "offered" {
		t.Errorf("the offer: %+v", got)
	}
	// It is kept for the first.
	if s := third.do("POST", "/places/"+h.hall.String()+"/bookings", h.wish(a3, start)).status; s != 409 {
		t.Errorf("somebody else can book what is kept: %d", s)
	}
	if state, _, _ := h.slot(third, h.hall, start); state == "free" {
		t.Error("what is kept looks free to others")
	}
	if state, _, _ := h.slot(h.rita, h.hall, start); state != "free" {
		t.Errorf("the one it is kept for sees %s", state)
	}
	// Nobody books, so it goes to the next.
	h.exec(`UPDATE amenity.waiting SET offered_until = now() - interval '1 minute' WHERE id = $1`, first)
	h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE aggregate_id = $1 AND processed_at IS NULL`, first)
	if !h.told(h.ritaPerson, "Nobody of your home booked in time") || !h.told(leela, "Free now: Party hall") {
		t.Fatal("after the offer ended")
	}
	h.book(third, h.hall, h.wish(a3, start))
	if got := h.waiting(third); len(got) != 0 {
		t.Errorf("whoever booked still waits: %+v", got)
	}
	if got := h.waiting(h.office); len(got) != 0 {
		t.Errorf("the line: %+v", got)
	}

	// Whoever turns an offer down gives it to the next. Whoever has moved out is passed over.
	again := data[created](wait(h.rita, h.a2).want(201)).ID
	wait(h.omana, h.a1).want(201)
	h.office.do("POST", "/places/"+h.hall.String()+"/closures", object{"starts_at": h.at(5, 0), "ends_at": h.at(6, 0), "reason": "Painting", "cancel_bookings": true}).want(201)
	if h.waiting(h.rita)[0].Status != "waiting" {
		t.Error("a closed time was offered")
	}
	h.office.do("DELETE", "/place-closures/"+scalar[uuid.UUID](h.env, `SELECT id FROM amenity.closures`).String(), nil).want(204)
	if h.waiting(h.rita)[0].Status != "offered" {
		t.Error("after the painting nobody got the time")
	}
	h.rita.do("DELETE", "/place-waiting/"+again.String(), nil).want(204)
	if got := h.waiting(h.omana); len(got) != 1 || got[0].Status != "offered" {
		t.Errorf("after the first turned it down: %+v", got)
	}

	// A time that a home cannot book is not offered. When the rule changes, the hourly look finds it.
	h.exec(`UPDATE amenity.places SET book_ahead_days = 2 WHERE id = $1`, h.hall)
	look := func() string {
		t.Helper()
		must(t, h.db.SystemTx(t.Context(), func(q queries) error { return h.jobs.Sweep(t.Context(), q) }))
		h.work()
		return h.waiting(h.omana)[0].Status
	}
	if got := look(); got != "waiting" {
		t.Errorf("too far ahead, and still %s", got)
	}
	h.exec(`UPDATE amenity.places SET book_ahead_days = 30 WHERE id = $1`, h.hall)
	if got := look(); got != "offered" {
		t.Errorf("within reach again, and still %s", got)
	}
	// Whoever lived there before does not stand in the way.
	h.exec(`UPDATE amenity.waiting SET household_since = '2001-01-01' WHERE unit_id = $1 AND status = 'offered'`, h.a1)
	wait(h.omana, h.a1).wantCode(409, "TIME_FREE")
}

func TestRequestsGoToWhoKnowsTheWork(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	h.autoAssign(true)
	skills := func(c *client, who uuid.UUID, what ...uuid.UUID) response {
		if what == nil {
			what = []uuid.UUID{}
		}
		return c.do("PUT", h.in("maintenance-skills"), object{"user_id": who, "category_ids": what})
	}
	skills(h.tom, h.tomPerson.ID, h.water).want(403)
	skills(h.manager, h.ritaPerson.ID, h.water).want(422)
	skills(h.manager, h.tomPerson.ID, uuid.New()).want(422)
	skills(h.manager, h.tomPerson.ID, h.water, h.water).want(204)
	for range 3 {
		if h.worker(h.ask(h.rita)) != h.tomPerson.ID {
			t.Fatal("a request did not go to the one who knows the work")
		}
	}
	// Tom has shifts, and none now: the work goes to whoever has the least, as before.
	employee := scalar[uuid.UUID](h.env, `INSERT INTO hr.employees (tenant_id, society_id, number, name, job_title, kind, joined_on, user_id, created_by)
		VALUES ($1, $2, 1, 'Tom', 'Plumber', 'full_time', '2020-01-01', $3, $3) RETURNING id`, h.tenant, h.society, h.tomPerson.ID)
	shift := func(from, until time.Duration) {
		h.exec(`INSERT INTO hr.shifts (tenant_id, society_id, employee_id, starts_at, ends_at, created_by) VALUES ($1, $2, $3, $4, $5, $6)`,
			h.tenant, h.society, employee, time.Now().Add(from), time.Now().Add(until), h.tomPerson.ID)
	}
	shift(24*time.Hour, 32*time.Hour)
	if h.worker(h.ask(h.rita)) != h.utePerson.ID {
		t.Error("a request went to somebody who is off duty")
	}
	shift(-time.Hour, time.Hour)
	if h.worker(h.ask(h.rita)) != h.tomPerson.ID {
		t.Error("on duty again, and the work went to somebody else")
	}
	skills(h.manager, h.tomPerson.ID).want(204)
	if h.worker(h.ask(h.rita)) != h.utePerson.ID {
		t.Error("with nobody listed it does not go to whoever has the least work")
	}
}

func TestVisitorAsksAtTheGate(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	visitor := s.client()
	admin := s.signIn(s.societyPerson("asha", s.tenant, s.society, "society_admin"))
	s.boss.do("POST", s.at(s.main, "ask-code"), nil).want(403)
	make := func() string {
		t.Helper()
		return data[gateCode](admin.do("POST", s.at(s.main, "ask-code"), nil).want(200)).Token
	}
	old := make()
	code := make()
	visitor.do("POST", "/gate-asks/look", object{"token": old}).wantCode(404, "CODE_UNKNOWN")
	if got := string(visitor.do("POST", "/gate-asks/look", object{"token": code}).want(200).body); !strings.Contains(got, "Main gate") || strings.Contains(got, s.society.String()) {
		t.Errorf("the visitor sees %s", got)
	}
	ask := func(home string, more ...object) response {
		return visitor.do("POST", "/gate-asks", with(object{"token": code, "home": home, "visitor_name": "Cousin Dev", "purpose": "guest", "party_size": 2}, more...))
	}
	count := func() int { return scalar[int](s.env, `SELECT count(*) FROM security.visits`) }
	ask("").want(422)
	ask("Z-999").want(202) // The answer is the same for a home that does not exist.
	if count() != 0 {
		t.Fatal("a visit for nobody")
	}
	ask(" a 101 ").want(202)
	visit := scalar[uuid.UUID](s.env, `SELECT id FROM security.visits`)
	s.work()
	wantTitle(t, allTitles(s.env, s.ritaPerson), "Someone at the gate asks to visit you")
	entry := func(more ...object) response {
		return s.guard.do("POST", s.at(s.main, "entries"), with(object{"visit_id": visit}, more...))
	}
	entry().wantCode(409, "NOT_AGREED")
	s.exec(`UPDATE security.visits SET answer_by = now() - interval '1 minute' WHERE id = $1`, visit)
	entry(object{"reason": "They look fine."}).wantCode(409, "NOT_AGREED")
	s.exec(`UPDATE security.visits SET answer_by = now() + interval '5 minutes' WHERE id = $1`, visit)
	s.neighbour.do("POST", "/visits/"+visit.String()+"/approve", object{}).want(404)
	s.rita.do("POST", "/visits/"+visit.String()+"/approve", object{}).want(204)
	if got := string(s.guard.do("GET", s.at(s.main, "desk"), nil).want(200).body); !strings.Contains(got, `"kind":"scan"`) {
		t.Errorf("the guard sees %s", got)
	}
	entry().want(201)

	// Nobody can flood a home.
	for range 5 {
		ask("A101").want(202)
	}
	if n := count(); n > 4 {
		t.Errorf("one home was asked %d times", n)
	}
	admin.do("DELETE", s.at(s.main, "ask-code"), nil).want(204)
	ask("A101").wantCode(404, "CODE_UNKNOWN")
}

func TestOwnStartPage(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	type page struct{ Parts, Hidden []string }
	get := func(c *client) page { return data[page](c.do("GET", "/me/home", nil).want(200)) }
	if got := get(s.rita); len(got.Parts) != 0 || len(got.Hidden) != 0 {
		t.Errorf("before anything was chosen: %+v", got)
	}
	put := func(parts, hidden []string) response {
		return s.rita.do("PUT", "/me/home", object{"parts": parts, "hidden": hidden})
	}
	put([]string{"bills", "bills"}, nil).want(422)
	put([]string{"<b>"}, []string{}).want(422)
	put([]string{"bills", "visitors"}, []string{"polls"}).want(204)
	if got := get(s.rita); strings.Join(got.Parts, " ") != "bills visitors" || strings.Join(got.Hidden, " ") != "polls" {
		t.Errorf("what was chosen: %+v", got)
	}
	if got := get(s.neighbour); len(got.Parts) != 0 {
		t.Errorf("somebody else got it too: %+v", got)
	}
}
