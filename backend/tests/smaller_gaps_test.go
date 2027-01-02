package tests

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

type bookingSeen struct {
	Status       string
	Came         *bool
	Can          []string
	CancelCounts *struct {
		SoFar      int `json:"so_far"`
		PauseAfter int `json:"pause_after"`
	} `json:"cancel_counts"`
}

func (h *manor) pauseRule(more ...object) {
	h.t.Helper()
	version := data[struct{ Version int }](h.office.do("GET", h.in("place-settings"), nil).want(200)).Version
	h.office.do("PUT", h.in("place-settings"), with(object{
		"block_late_dues": false, "block_after_days": 15, "pause_on": true, "pause_after": 2, "pause_within_days": 60, "pause_days": 14, "version": version,
	}, more...)).want(204)
}

func TestWhoCameToAPlace(t *testing.T) {
	t.Parallel()
	h := newManor(t)
	gate := scalar[uuid.UUID](h.env, `INSERT INTO security.gates (tenant_id, society_id, name) VALUES ($1, $2, 'Main gate') RETURNING id`, h.tenant, h.society)
	person := h.societyPerson("gopal", h.tenant, h.society)
	h.role(person, "gate_guard", "gate", &h.tenant, &h.society, &gate)
	guard := h.signIn(person)
	court := h.place(object{"name": "Court", "check_in": true, "max_slots": 1})
	seen := func(c *client, id uuid.UUID) bookingSeen {
		t.Helper()
		return data[bookingSeen](c.do("GET", "/place-bookings/"+id.String(), nil).want(200))
	}
	// begun puts a booking that runs now.
	begun := func(place uuid.UUID, days int) uuid.UUID {
		t.Helper()
		id := h.book(h.rita, place, h.wish(h.a2, h.at(days, 12)))
		h.exec(`UPDATE amenity.bookings SET starts_at = now() - interval '30 minutes', ends_at = now() + interval '1 second' * $2, free_from = now() + interval '1 second' * $2 WHERE id = $1`, id, days)
		return id
	}
	first := begun(court, 3)
	hall := begun(h.hall, 3)
	later := h.book(h.rita, court, h.wish(h.a2, h.at(5, 12)))
	mark := func(c *client, id uuid.UUID, here bool) response {
		return c.do("POST", "/gates/"+gate.String()+"/place-attendance", object{"booking_id": id, "came": here})
	}
	list := "/gates/" + gate.String() + "/place-bookings"

	guard.do("GET", list, nil).wantCode(409, "NO_SHIFT")
	guard.do("POST", "/gates/"+gate.String()+"/shifts", nil).want(204)
	got := string(guard.do("GET", list, nil).want(200).body)
	if !strings.Contains(got, first.String()) || strings.Contains(got, hall.String()) || strings.Contains(got, later.String()) || strings.Contains(got, "rita") {
		t.Errorf("the guard sees %s", got)
	}
	h.rita.do("GET", list, nil).want(403)
	mark(guard, later, true).wantCode(404, "NOT_FOUND")
	mark(guard, hall, true).want(404)
	mark(guard, first, true).want(204)
	mark(guard, first, true).want(204)
	if b := seen(h.office, first); b.Came == nil || !*b.Came || !slices.Contains(b.Can, "mark_stayed_away") || slices.Contains(b.Can, "mark_came") {
		t.Errorf("the office sees %+v", b)
	}
	if b := seen(h.rita, first); slices.Contains(b.Can, "mark_stayed_away") {
		t.Errorf("the home can mark itself: %+v", b)
	}
	h.rita.do("POST", step(first, "attendance"), object{"came": false}).want(403)
	h.office.do("POST", step(hall, "attendance"), object{"came": true}).wantCode(409, "NOT_CHECKED")
	h.office.do("POST", step(later, "attendance"), object{"came": false}).wantCode(409, "TOO_EARLY")
	h.office.do("POST", step(first, "attendance"), object{"came": false}).want(204)
	if !h.told(h.ritaPerson, "Marked as not used: Court") {
		t.Error("the home does not hear that it did not come")
	}
	// An edit of a place can turn it on, and keeps it.
	edit := func(on bool) object {
		return h.rules(object{"name": "Hall 2", "status": "active", "check_in": on, "version": scalar[int](h.env, `SELECT version FROM amenity.places WHERE id = $1`, h.hall)})
	}
	for _, on := range []bool{true, true, false} {
		h.office.do("PATCH", "/places/"+h.hall.String(), edit(on)).want(204)
		if got := scalar[bool](h.env, `SELECT check_in FROM amenity.places WHERE id = $1`, h.hall); got != on {
			t.Errorf("the edit to %t was not kept", on)
		}
	}
	h.exec(`UPDATE amenity.bookings SET starts_at = starts_at - interval '9 days', ends_at = ends_at - interval '9 days', free_from = free_from - interval '9 days' WHERE id = $1`, first)
	h.office.do("POST", step(first, "attendance"), object{"came": true}).wantCode(409, "TIME_OVER")
}

func TestHomesThatOftenCancelLate(t *testing.T) {
	t.Parallel()
	h := newManor(t)
	court := h.place(object{"name": "Court", "check_in": true, "price_minor": 0})
	wish := func(days, hour int) object { return h.wish(h.a2, h.at(days, hour), object{"price_minor": 0}) }
	cancelLate := func(hour int) {
		t.Helper()
		id := h.book(h.rita, court, wish(1, hour))
		h.rita.do("POST", step(id, "cancel"), object{"keep_minor": 0}).want(204)
	}
	// Nothing counts before the society wants it.
	cancelLate(10)
	cancelLate(12)
	h.office.do("PUT", h.in("place-settings"), object{"block_late_dues": false, "block_after_days": 15, "pause_on": true, "pause_after": 1, "pause_within_days": 1, "pause_days": 0, "version": 0}).want(422)
	h.pauseRule()
	cancelLate(14)
	// The rule is a day old, and what was cancelled late is older.
	h.exec(`UPDATE amenity.settings SET pause_since = now() - interval '1 day'`)
	h.exec(`UPDATE amenity.bookings SET missed_at = missed_at - interval '2 days' WHERE missed_at < (SELECT max(missed_at) FROM amenity.bookings)`)

	early := h.book(h.rita, court, wish(9, 10))
	if b := data[bookingSeen](h.rita.do("GET", "/place-bookings/"+early.String(), nil).want(200)); b.CancelCounts != nil {
		t.Errorf("cancelling in time counts: %+v", b.CancelCounts)
	}
	missed := h.book(h.rita, court, wish(1, 16))
	if b := data[bookingSeen](h.rita.do("GET", "/place-bookings/"+missed.String(), nil).want(200)); b.CancelCounts == nil || b.CancelCounts.SoFar != 1 || b.CancelCounts.PauseAfter != 2 {
		t.Errorf("the home is not warned: %+v", b.CancelCounts)
	}
	h.exec(`UPDATE amenity.bookings SET starts_at = now() - interval '3 hours', ends_at = now() - interval '1 hour', free_from = now() - interval '1 hour' WHERE id = $1`, missed)
	// Marked today, but from before the rule.
	h.exec(`UPDATE amenity.bookings SET starts_at = starts_at - interval '2 days', ends_at = ends_at - interval '2 days', free_from = free_from - interval '2 days' WHERE id = $1`, missed)
	h.office.do("POST", step(missed, "attendance"), object{"came": false}).want(204)
	if n := scalar[int](h.env, `SELECT count(*) FROM amenity.pauses`); n != 0 {
		t.Error("what happened before the rule counts")
	}
	h.office.do("POST", step(missed, "attendance"), object{"came": true}).want(204)
	h.exec(`UPDATE amenity.bookings SET starts_at = starts_at + interval '2 days', ends_at = ends_at + interval '2 days', free_from = free_from + interval '2 days' WHERE id = $1`, missed)
	h.office.do("POST", step(missed, "attendance"), object{"came": false}).want(204)
	again := func() response { return h.rita.do("POST", "/places/"+court.String()+"/bookings", wish(6, 10)) }
	again().wantCode(409, "BOOKING_PAUSED")
	if !h.told(h.ritaPerson, "Your home cannot book until") {
		t.Error("the home was not told")
	}
	// What it has booked stays, and other homes go on.
	if got := h.show(h.rita, early); got.Status != "booked" {
		t.Errorf("an earlier booking is %s", got.Status)
	}
	h.book(h.omana, court, h.wish(h.a1, h.at(6, 14), object{"price_minor": 0}))

	type pause struct {
		ID       uuid.UUID
		UnitCode string    `json:"unit_code"`
		EndsAt   time.Time `json:"ends_at"`
	}
	pauses := func(c *client) []pause {
		t.Helper()
		return data[[]pause](c.do("GET", h.in("place-pauses"), nil).want(200))
	}
	if got := pauses(h.rita); len(got) != 1 || !got[0].EndsAt.Equal(h.at(15, 0)) {
		t.Errorf("the home sees %+v", got)
	}
	if got := pauses(h.omana); len(got) != 0 {
		t.Errorf("a neighbour sees %+v", got)
	}
	// Marked by mistake: the pause goes with it.
	h.office.do("POST", step(missed, "attendance"), object{"came": true}).want(204)
	if got := pauses(h.office); len(got) != 0 {
		t.Errorf("the pause stays: %+v", got)
	}
	h.office.do("POST", step(missed, "attendance"), object{"came": false}).want(204)
	got := pauses(h.office)
	if len(got) != 1 {
		t.Fatalf("the office sees %+v", got)
	}
	lift := "/place-pauses/" + got[0].ID.String() + "/lift"
	h.rita.do("POST", lift, object{"reason": "Please"}).want(403)
	h.office.do("POST", lift, object{"reason": " "}).want(422)
	h.office.do("POST", lift, object{"reason": "They were in hospital"}).want(204)
	h.office.do("POST", lift, object{"reason": "Again"}).want(409)
	again().want(201)
	// What counted for the pause that is over does not begin the next one.
	cancelLate(18)
	// A booking that was marked can still be cancelled, and then nobody stayed away.
	h.office.do("POST", step(missed, "cancel"), object{"keep_minor": 0, "reason": "The court was wet"}).want(204)
	if b := data[bookingSeen](h.office.do("GET", "/place-bookings/"+missed.String(), nil).want(200)); b.Status != "cancelled" || b.Came != nil {
		t.Errorf("after the office cancelled: %+v", b)
	}
	if got := pauses(h.office); len(got) != 0 {
		t.Errorf("one more began a pause: %+v", got)
	}
}

type dayCode struct {
	SocietyName string `json:"society_name"`
	VisitorName string `json:"visitor_name"`
	Code        *gateCode
	ChangesAt   time.Time `json:"changes_at"`
}

func TestNewCodeEachDay(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	in := with(allDay(), object{"single_use": false, "last_day": time.Now().AddDate(0, 0, 20).Format(time.DateOnly), "daily_code": true})
	s.rita.do("POST", "/units/"+s.unit.String()+"/visitor-passes", with(in, object{"single_use": true})).want(422)
	link := s.invite(in)
	if link.Digits != "" {
		t.Errorf("the link has digits: %s", link.Digits)
	}
	visitor := s.client()
	look := func() dayCode {
		t.Helper()
		got := data[dayCode](visitor.do("POST", "/day-codes/look", object{"token": link.Token}).want(200))
		if got.Code == nil || got.Code.Token == link.Token {
			t.Fatalf("the visitor sees %+v", got)
		}
		return got
	}
	day := look()
	if day.VisitorName != "Meera Shah" || len(day.Code.Digits) != 6 || time.Until(day.ChangesAt) > 24*time.Hour || look().Code.Token != day.Code.Token {
		t.Errorf("the visitor sees %+v", day)
	}
	visitor.do("POST", "/day-codes/look", object{"token": "x"}).want(404)
	visitor.do("POST", "/day-codes/look", object{"token": s.invite().Token}).want(404)

	// The link itself opens no gate, and the code of the day does, also by its digits.
	s.guard.do("POST", s.at(s.main, "entries"), object{"token": link.Token}).wantCode(409, "CODE_UNKNOWN")
	visit := data[created](s.guard.do("POST", s.at(s.main, "entries"), object{"code": day.Code.Digits}).want(201)).ID
	if n := scalar[int](s.env, `SELECT count(*) FROM security.day_codes WHERE token_hash = sha256($1::bytea)`, []byte(day.Code.Token)); n != 1 {
		t.Error("the code of the day is not stored as a hash")
	}

	// A tablet knows the code of yesterday too, and the visitor sees one to leave when nobody expects them any more.
	s.exec(`INSERT INTO security.day_codes (credential_id, day, tenant_id, society_id, attempt, token_hash, code_hash)
		SELECT credential_id, day - 1, tenant_id, society_id, attempt, sha256('a'), sha256('b') FROM security.day_codes WHERE token_hash = sha256($1::bytea)`, []byte(day.Code.Token))
	d := s.tablet()
	d.load()
	if b := d.bundle; len(b.Inside) != 1 || b.Inside[0].CredentialID == nil || len(b.Inside[0].OldHashes) != 1 {
		t.Errorf("the tablet has %+v", b.Inside)
	}
	over := func(days int) {
		s.exec(`UPDATE security.passes SET first_day = first_day + $2::int, last_day = last_day + $2::int WHERE id = $1`, link.ID, days)
	}
	over(-60)
	look()

	// A day later an old picture gets nobody in, and whoever is inside can still leave with it.
	s.exec(`DELETE FROM security.day_codes WHERE token_hash <> sha256($1::bytea)`, []byte(day.Code.Token))
	s.exec(`UPDATE security.day_codes SET day = day - 1`)
	s.guard.do("POST", s.at(s.main, "exits"), object{"token": day.Code.Token}).want(204)
	visitor.do("POST", "/day-codes/look", object{"token": link.Token}).want(404)
	over(60)
	s.guard.do("POST", s.at(s.main, "entries"), object{"token": day.Code.Token}).wantCode(409, "CODE_OLD")
	s.guard.do("POST", s.at(s.main, "checks"), object{"code": day.Code.Digits}).want(409)
	if n := scalar[int](s.env, `SELECT count(*) FROM security.gate_events WHERE kind = 'refused' AND reason = 'old'`); n == 0 {
		t.Error("the refusal is not recorded")
	}
	if got := s.events(visit); got != "entered left" {
		t.Errorf("unexpected events: %s", got)
	}

	// Gates without a connection get the codes of today only for today.
	s.exec(`DELETE FROM security.day_codes`)
	d.load()
	if d.scan(link) != nil {
		t.Error("the tablet lets somebody in with the link")
	}
	pass := d.scan(*look().Code)
	if pass == nil || len(pass.Open) == 0 || pass.Open[0].Until.After(day.ChangesAt) {
		t.Errorf("the tablet has %+v", pass)
	}

	fresh := data[gateCode](s.rita.do("POST", "/visitor-passes/"+link.ID.String()+"/code", nil).want(200))
	visitor.do("POST", "/day-codes/look", object{"token": link.Token}).want(404)
	visitor.do("POST", "/day-codes/look", object{"token": fresh.Token}).want(200)
	s.rita.do("POST", "/visitor-passes/"+link.ID.String()+"/revoke", nil).want(204)
	visitor.do("POST", "/day-codes/look", object{"token": fresh.Token}).want(404)
}

type helperPay struct {
	Month       string
	DaysWorked  int   `json:"days_worked"`
	EarnedMinor int64 `json:"earned_minor"`
	PaidMinor   int64 `json:"paid_minor"`
	BeforeMinor int64 `json:"before_minor"`
	DueMinor    int64 `json:"due_minor"`
	Payments    []struct{ ID uuid.UUID }
	Days        []struct {
		Day          string
		Came, Worked bool
	}
}

func TestPayOfAHelper(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	helper := data[struct {
		ID   uuid.UUID
		Code *gateCode
	}](s.rita.do("POST", "/units/"+s.unit.String()+"/helpers", object{"name": "Lakshmi", "kind": "cook", "phone": "9000000001"}).want(201))
	job := scalar[uuid.UUID](s.env, `SELECT id FROM security.helper_engagements`)
	path := "/helper-engagements/" + job.String()
	loc, _ := time.LoadLocation("Asia/Kolkata")
	now := time.Now().In(loc)
	this := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	last := this.AddDate(0, -1, 0)
	s.exec(`UPDATE security.helper_engagements SET created_at = $1`, last.AddDate(0, 0, -20))
	date := func(t time.Time) string { return t.Format(time.DateOnly) }
	pay := func(month time.Time) helperPay {
		t.Helper()
		return data[helperPay](s.rita.do("GET", path+"/pay?month="+month.Format("2006-01"), nil).want(200))
	}
	visit := data[created](s.guard.do("POST", s.at(s.main, "entries"), object{"token": helper.Code.Token}).want(201)).ID
	s.guard.do("POST", s.at(s.main, "exits"), object{"visit_id": visit}).want(204)

	s.rita.do("PUT", path+"/wage", object{"per": "week", "amount_minor": 0, "first_month": "2026-01-05"}).want(422)
	s.rita.do("PUT", path+"/wage", object{"per": "day", "amount_minor": 50000, "first_month": date(last)}).want(204)
	if p := pay(this); p.DaysWorked != 1 || p.EarnedMinor != 50000 || p.DueMinor != 50000 {
		t.Errorf("this month: %+v", p)
	}
	// The home knows better than the gate.
	for _, day := range []int{2, 3, 4} {
		s.rita.do("PUT", path+"/pay-day", object{"day": date(last.AddDate(0, 0, day)), "worked": true}).want(204)
	}
	s.rita.do("PUT", path+"/pay-day", object{"day": date(last.AddDate(0, 0, 4)), "worked": nil}).want(204)
	s.rita.do("PUT", path+"/pay-day", object{"day": date(now.AddDate(0, 0, 2)), "worked": true}).want(422)
	s.rita.do("PUT", path+"/pay-change", object{"month": date(last), "amount_minor": -10000, "note": "Broken plate"}).want(204)
	s.rita.do("POST", path+"/payments", object{"month": date(last), "paid_on": date(now), "amount_minor": 40000}).want(201)
	if p := pay(last); p.DaysWorked != 2 || p.EarnedMinor != 90000 || p.PaidMinor != 40000 || p.DueMinor != 50000 {
		t.Errorf("last month: %+v", p)
	}
	p := pay(this)
	if p.BeforeMinor != 50000 || p.DueMinor != 100000 {
		t.Errorf("what is left does not move on: %+v", p)
	}
	// A monthly wage from this month leaves the last one as it was.
	s.rita.do("PUT", path+"/wage", object{"per": "month", "amount_minor": 600000, "first_month": date(this)}).want(204)
	if p := pay(this); p.EarnedMinor != 600000 || p.BeforeMinor != 50000 {
		t.Errorf("after the change: %+v", p)
	}
	paid := pay(last).Payments[0].ID.String()

	// Nobody else reads it, not even those who see the helper.
	for _, c := range []*client{s.neighbour, s.boss, s.signIn(s.societyPerson("asha", s.tenant, s.society, "society_admin"))} {
		if r := c.do("GET", path+"/pay", nil); r.status != 404 && r.status != 403 {
			t.Errorf("somebody else reads it: %d", r.status)
		}
		if r := c.do("DELETE", "/helper-payments/"+paid, nil); r.status != 404 && r.status != 403 {
			t.Errorf("somebody else changes it: %d", r.status)
		}
	}
	if n := scalar[int](s.env, `SELECT count(*) FROM audit.audit_events WHERE metadata::text ~ '50000|40000|10000|600000|plate'`); n != 0 {
		t.Error("the audit log tells what the home pays")
	}
	s.rita.do("DELETE", "/helper-payments/"+paid, nil).want(204)
	if p := pay(last); p.PaidMinor != 0 {
		t.Errorf("the payment stays: %+v", p)
	}
	// A wage from a month that was a mistake can be taken back, and a payment of long ago can be seen.
	before := last.AddDate(0, -6, 0)
	s.rita.do("PUT", path+"/wage", object{"per": "month", "amount_minor": 100000, "first_month": date(before)}).want(204)
	if p := pay(last); p.BeforeMinor != 600000 {
		t.Errorf("with the mistake: %+v", p)
	}
	s.rita.do("PUT", path+"/wage", object{"per": "month", "amount_minor": 0, "first_month": date(before)}).want(204)
	if p := pay(last); p.BeforeMinor != 0 {
		t.Errorf("without it: %+v", p)
	}
	s.rita.do("POST", path+"/payments", object{"month": date(before), "paid_on": date(now), "amount_minor": 700}).want(201)
	if p := pay(before); p.PaidMinor != 700 {
		t.Errorf("long ago: %+v", p)
	}
	// What the home noted stays when they no longer work here.
	s.rita.do("POST", path+"/end", nil).want(204)
	for c, want := range map[*client]int{s.rita: 1, s.neighbour: 0} {
		if got := data[[]object](c.do("GET", s.path("earlier-helpers"), nil).want(200)); len(got) != want {
			t.Errorf("who worked here before: %v", got)
		}
	}
	pay(last)
}

type shopSeen struct {
	Status   string
	Version  int
	Can      []string
	Reports  *int
	Reported bool
	Removed  *string `json:"removed_reason"`
	Goods    []struct {
		ID       uuid.UUID
		HasPhoto bool `json:"has_photo"`
	}
	Homes []struct{ ID uuid.UUID }
}

func TestSmallShops(t *testing.T) {
	t.Parallel()
	h := newVillage(t)
	una, vik, rita := h.as["una"], h.as["vik"], h.as["rita"]
	details := object{"name": "Una's pickles", "about": "Made at home every Saturday.", "terms": "Cash or UPI at the door."}
	h.secretary.do("POST", h.in("shops"), details).want(403)
	id := data[created](una.do("POST", h.in("shops"), details).want(201)).ID
	una.do("POST", h.in("shops"), details).wantCode(409, "HAS_A_SHOP")
	path := "/shops/" + id.String()
	show := func(c *client) shopSeen {
		t.Helper()
		return data[shopSeen](c.do("GET", path, nil).want(200))
	}
	lemon := object{"name": "Lemon pickle", "about": nil, "price_minor": 15000, "unit": "jar", "available": true}
	vik.do("POST", path+"/items", lemon).want(403)
	jar := data[created](una.do("POST", path+"/items", lemon).want(201)).ID
	una.do("PATCH", path, with(details, object{"about": "You bastard", "takes_orders": true, "version": 1})).want(422)
	una.do("PATCH", path, with(details, object{"takes_orders": true, "version": 1})).want(204)
	una.do("PATCH", path, with(details, object{"takes_orders": true, "version": 1})).want(409)
	una.upload("PUT", "/shop-items/"+jar.String()+"/photo", "x.jpg", photo(t)).want(204)
	vik.upload("PUT", "/shop-items/"+jar.String()+"/photo", "x.jpg", photo(t)).want(403)
	vik.do("GET", "/shop-items/"+jar.String()+"/photo", nil).want(200)
	if x := show(una); !slices.Equal(x.Can, []string{"edit", "close"}) || !x.Goods[0].HasPhoto {
		t.Errorf("the owner sees %+v", x)
	}
	if x := show(vik); !slices.Equal(x.Can, []string{"order", "block", "report"}) || len(x.Homes) != 1 || x.Reports != nil {
		t.Errorf("a neighbour sees %+v", x)
	}

	wish := object{"items": []object{{"item_id": jar, "quantity": 2}}, "unit_id": h.units[3], "note": "Not too hot", "wanted_on": nil, "total_minor": 30000}
	orders := path + "/orders"
	una.do("POST", orders, with(wish, object{"unit_id": h.units[2]})).wantCode(409, "OWN_SHOP")
	vik.do("POST", orders, with(wish, object{"unit_id": h.units[0]})).want(422)
	vik.do("POST", orders, with(wish, object{"total_minor": 100})).wantCode(409, "PRICE_CHANGED")
	vik.do("POST", orders, with(wish, object{"items": []object{{"item_id": uuid.New(), "quantity": 1}}})).wantCode(409, "NOT_AVAILABLE")
	vik.do("POST", orders, with(wish, object{"items": []object{}})).want(422)
	order := data[created](vik.do("POST", orders, wish).want(201)).ID
	one := "/shop-orders/" + order.String()
	type orderSeen struct {
		Status, What string
		Number       int
		Reason       *string
		Can          []string
	}
	see := func(c *client) orderSeen {
		t.Helper()
		return data[orderSeen](c.do("GET", one, nil).want(200))
	}
	// Only the two of them see it.
	rita.do("GET", one, nil).want(404)
	h.secretary.do("GET", one, nil).want(404)
	if o := see(una); o.What != "2 × Lemon pickle" || o.Number != 1 || !slices.Equal(o.Can, []string{"accepted", "declined", "block"}) {
		t.Errorf("the shop sees %+v", o)
	}
	if o := see(vik); !slices.Equal(o.Can, []string{"cancelled", "block"}) {
		t.Errorf("the buyer sees %+v", o)
	}
	h.work()
	wantTitle(t, allTitles(h.env, h.people["una"]), "New order for your shop from A-4: number 1")

	// A price that changes later leaves the order as it is.
	una.do("PATCH", "/shop-items/"+jar.String(), with(lemon, object{"price_minor": 20000})).want(204)
	move := func(c *client, status string, reason any) response {
		return c.do("POST", one+"/status", object{"status": status, "reason": reason})
	}
	move(vik, "accepted", nil).wantCode(409, "INVALID_TRANSITION")
	move(una, "declined", nil).want(422)
	move(una, "accepted", nil).want(204)
	move(vik, "cancelled", nil).wantCode(409, "INVALID_TRANSITION")
	move(una, "ready", nil).want(204)
	move(una, "done", nil).want(204)
	move(una, "done", nil).wantCode(409, "INVALID_TRANSITION")
	h.work()
	wantTitle(t, allTitles(h.env, h.people["vik"]), "Your order is ready: Una's pickles")
	if got := string(vik.do("GET", h.in("shop-orders?list=mine"), nil).want(200).body); !strings.Contains(got, `"total_minor":30000`) {
		t.Errorf("the buyer finds %s", got)
	}
	if got := data[[]object](una.do("GET", h.in("shop-orders?list=shop&open=true"), nil).want(200)); len(got) != 0 {
		t.Errorf("a finished order is still open: %v", got)
	}

	// The office removes a shop, without seeing who ordered what.
	again := data[created](vik.do("POST", orders, with(wish, object{"total_minor": 40000})).want(201)).ID
	rita.do("POST", path+"/report", object{"reason": "other", "words": nil}).want(422)
	rita.do("POST", path+"/report", object{"reason": "cheating"}).want(204)
	una.do("POST", path+"/report", object{"reason": "rude"}).wantCode(409, "OWN_SHOP")
	if x := show(h.secretary); x.Reports == nil || *x.Reports != 1 || !slices.Equal(x.Can, []string{"remove", "keep"}) {
		t.Errorf("the office sees %+v", x)
	}
	vik.do("POST", path+"/remove", object{"reason": "x"}).want(403)
	h.secretary.do("POST", path+"/remove", object{"reason": "Food needs a licence here."}).want(204)
	vik.do("GET", path, nil).want(404)
	if x := show(una); x.Status != "removed" || x.Removed == nil || len(x.Can) != 0 {
		t.Errorf("the owner sees %+v", x)
	}
	if got := data[orderSeen](vik.do("GET", "/shop-orders/"+again.String(), nil).want(200)); got.Status != "declined" || got.Reason == nil {
		t.Errorf("the order waits for a shop that is gone: %+v", got)
	}
	una.do("POST", path+"/items", lemon).want(409)
	h.secretary.do("POST", path+"/keep", nil).want(204)
	show(vik)

	// Blocked, or without a home here: gone for the other one.
	vik.do("POST", h.in("blocked-people"), object{"shop_id": id}).want(204)
	una.do("GET", one, nil).want(200)
	vik.do("GET", path, nil).want(404)
	vik.do("POST", orders, wish).want(404)
	show(rita)
	settings := object{"adverts_on": true, "rules": nil, "shops_on": false}
	h.secretary.do("PUT", h.in("community-settings"), settings).want(204)
	rita.do("GET", path, nil).want(404)
	h.as["wim"].do("POST", h.in("shops"), details).wantCode(409, "SHOPS_OFF")
	h.secretary.do("PUT", h.in("community-settings"), with(settings, object{"shops_on": nil})).want(204)
	rita.do("GET", path, nil).want(404)
	h.secretary.do("PUT", h.in("community-settings"), with(settings, object{"shops_on": true})).want(204)
	h.exec(`UPDATE property.ownerships SET valid_until = current_date - 1 WHERE unit_id = $1`, h.units[2])
	rita.do("GET", path, nil).want(404)
	h.exec(`UPDATE property.ownerships SET valid_until = NULL WHERE unit_id = $1`, h.units[2])
	una.do("POST", path+"/close", nil).want(204)
	una.do("GET", path, nil).want(404)
	una.do("POST", h.in("shops"), details).want(201)
}
