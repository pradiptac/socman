package tests

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/dbgen"
)

func (s *site) path(what string) string {
	return "/societies/" + s.society.String() + "/" + what
}

// refused wants the answer to be about one field.
func refused(r response, field string) {
	r.t.Helper()
	r.want(422)
	if !strings.Contains(string(r.body), `"field":"`+field+`"`) {
		r.t.Fatalf("not about %s: %s", field, r.body)
	}
}

// look runs what the worker does every minute.
func (s *site) look() {
	s.t.Helper()
	must(s.t, s.db.SystemTx(s.t.Context(), func(q *dbgen.Queries) error { return s.jobs.Watch(s.t.Context(), q) }))
}

// told counts what a person was told about one thing.
func (s *site) told(who uuid.UUID, title string) int {
	s.t.Helper()
	return scalar[int](s.env, `SELECT count(*) FROM communications.notifications WHERE user_id = $1 AND title LIKE $2`, who, title)
}

type alarm struct {
	ID        uuid.UUID
	Kind      string
	ComingBy  *string    `json:"coming_by"`
	ClosedAt  *time.Time `json:"closed_at"`
	CanAnswer bool       `json:"can_answer"`
	Coming    bool
	Mine      bool
	Updates   []struct{ Kind string }
	Numbers   []struct{ Phone string }
	Contacts  []struct{ Name, Phone string }
	Messages  []struct{ Name, Status string }
}

func TestEmergency(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	all := s.path("emergencies")
	s.exec(`INSERT INTO communications.channel_settings (tenant_id, society_id, sms, whatsapp, updated_by) VALUES ($1, $2, true, false, $3)`, s.tenant, s.society, s.guardPerson.ID)
	contacts := "/residents/" + s.ritaRecord.String() + "/emergency-contacts"
	refused(s.rita.do("POST", contacts, object{"name": "Asha", "phone": "0484 1234", "tell_by_sms": true}), "phone")
	s.rita.do("POST", contacts, object{"name": "Asha", "phone": "+91 98765-43210", "tell_by_sms": true}).want(201)
	s.rita.do("POST", contacts, object{"name": "Ravi", "phone": "0484 1234"}).want(201)

	refused(s.rita.do("POST", all, object{"kind": "medical"}), "place")
	refused(s.rita.do("POST", all, object{"kind": "medical", "unit_id": uuid.New()}), "unit_id")
	id := data[created](s.rita.do("POST", all, object{"kind": "medical", "unit_id": s.unit}).want(201)).ID
	if again := data[created](s.rita.do("POST", all, object{"kind": "medical", "unit_id": s.unit}).want(201)).ID; again != id {
		t.Fatal("pressing twice raised two alarms")
	}
	s.work()

	// Every guard on duty and the supervisor hear of it, and nobody else.
	if n := scalar[int](s.env, `SELECT count(DISTINCT user_id) FROM communications.notifications WHERE subject_type = 'emergency' AND title = 'Alarm, medical help needed: A-101'`); n != 3 {
		t.Errorf("%d people were told, want both guards and the supervisor", n)
	}
	one := "/emergencies/" + id.String()
	s.neighbour.do("GET", one, nil).want(404)
	s.neighbour.do("POST", one+"/notes", object{"note": "x"}).want(404)
	if got := data[[]alarm](s.neighbour.do("GET", all, nil).want(200)); len(got) != 0 {
		t.Error("the neighbour sees the alarm")
	}
	mine := data[alarm](s.rita.do("GET", one, nil).want(200))
	if !mine.Mine || mine.CanAnswer || mine.Contacts != nil || len(mine.Numbers) != 1 || mine.Numbers[0].Phone != "112" || len(mine.Messages) != 1 || mine.Messages[0].Status != "sent" {
		t.Errorf("unexpected: %+v", mine)
	}
	if n := scalar[int](s.env, `SELECT count(*) FROM security.emergency_messages`); n != 1 {
		t.Errorf("%d messages, want one: the other contact did not agree", n)
	}
	s.rita.do("POST", one+"/coming", nil).want(403)

	// The numbers of relatives are for whoever said that they are coming.
	if got := data[alarm](s.other.do("GET", one, nil).want(200)); got.Contacts != nil || !got.CanAnswer {
		t.Errorf("unexpected: %+v", got)
	}
	s.other.do("POST", one+"/coming", nil).want(204)
	if got := data[alarm](s.other.do("GET", one, nil).want(200)); len(got.Contacts) != 2 || got.ComingBy == nil {
		t.Errorf("the guard who comes cannot call anybody: %+v", got)
	}
	if got := data[alarm](s.guard.do("GET", one, nil).want(200)); got.Contacts != nil {
		t.Error("the other guard sees the numbers as well")
	}
	s.work()
	if s.told(s.ritaPerson.ID, "% is on the way to you") != 1 {
		t.Error("the resident does not know that help is coming")
	}

	// Saying that it was a mistake does not send the guard away.
	s.guard.do("POST", one+"/mistake", nil).wantCode(409, "NOT_YOURS")
	s.rita.do("POST", one+"/mistake", nil).want(204)
	if got := data[[]alarm](s.guard.do("GET", all+"?open=true", nil).want(200)); len(got) != 1 {
		t.Error("the alarm is not at the gate")
	}
	s.rita.do("POST", one+"/close", object{"note": "Fine"}).want(403)
	refused(s.other.do("POST", one+"/close", object{"note": " "}), "note")
	s.other.do("POST", one+"/close", object{"note": "I went up. She is well."}).want(204)
	s.other.do("POST", one+"/close", object{"note": "Again"}).wantCode(409, "EMERGENCY_CLOSED")
	if got := data[alarm](s.other.do("GET", one, nil).want(200)); got.ClosedAt == nil || got.Contacts != nil || len(got.Updates) != 4 {
		t.Errorf("unexpected: %+v", got)
	}
	if got := data[[]alarm](s.guard.do("GET", all+"?open=true", nil).want(200)); len(got) != 0 {
		t.Error("an ended alarm is still at the gate")
	}

	// A guard who has gone home sees nothing any more.
	s.exec(`UPDATE security.shifts SET ended_at = now(), ended_by = user_id WHERE gate_id = $1`, s.back)
	s.other.do("GET", one, nil).want(404)
	if got := data[[]alarm](s.other.do("GET", all, nil).want(200)); len(got) != 0 {
		t.Error("a guard who went home sees alarms")
	}
	s.guard.do("POST", all, object{"kind": "fire", "place": "Generator room"}).want(201)

	if n := scalar[int](s.env, `SELECT count(*) FROM audit.audit_events WHERE metadata::text LIKE '%98765%' OR metadata::text LIKE '%Asha%'`); n != 0 {
		t.Error("the audit trail holds the contact")
	}
}

// An alarm that nobody ended must not swallow the next one of the same person.
func TestNewAlarmIsHeard(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	all := s.path("emergencies")
	raise := func(body object) uuid.UUID {
		id := data[created](s.rita.do("POST", all, body).want(201)).ID
		s.work()
		return id
	}
	lift := raise(object{"kind": "lift", "place": "Block A"})
	fire := raise(object{"kind": "fire", "unit_id": s.unit})
	if fire == lift {
		t.Fatal("something else happened, and nobody hears it")
	}
	s.guard.do("POST", "/emergencies/"+fire.String()+"/coming", nil).want(204)
	again := raise(object{"kind": "fire", "unit_id": s.unit})
	if again == fire {
		t.Fatal("a guard came to the last alarm, and nobody hears the new one")
	}
	s.exec(`UPDATE security.emergencies SET raised_at = now() - interval '1 day' WHERE id = $1`, again)
	last := raise(object{"kind": "fire", "unit_id": s.unit})
	if n := s.told(s.guardPerson.ID, "Alarm, fire: A-101"); n != 3 {
		t.Errorf("the guard heard %d alarms, want 3", n)
	}
	if got := data[[]alarm](s.guard.do("GET", all+"?open=true", nil).want(200)); len(got) != 1 || got[0].ComingBy != nil {
		t.Errorf("unexpected: %+v", got)
	}
	if got := data[alarm](s.guard.do("GET", "/emergencies/"+last.String(), nil).want(200)); got.Coming || !got.CanAnswer {
		t.Errorf("unexpected: %+v", got)
	}
	// Two presses at the same moment.
	s.exec(`UPDATE security.emergencies SET raised_at = now() - interval '1 day' WHERE id = $1`, last)
	var group sync.WaitGroup
	for range 4 {
		group.Go(func() { s.rita.do("POST", all, object{"kind": "threat", "place": "Garden"}).want(201) })
	}
	group.Wait()
	if n := scalar[int](s.env, `SELECT count(*) FROM security.emergencies WHERE kind = 'threat'`); n != 1 {
		t.Errorf("%d alarms from one panic", n)
	}
}

func TestSafetySettings(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	at := s.path("safety-settings")
	type settings struct {
		LongStayHours *int `json:"long_stay_hours"`
		Numbers       []struct{ Name, Phone string }
	}
	for name, c := range map[string]*client{"guard": s.guard, "resident": s.rita, "supervisor": s.boss} {
		if got := data[settings](c.do("GET", at, nil).want(200)); got.LongStayHours == nil || *got.LongStayHours != 4 || len(got.Numbers) != 1 {
			t.Errorf("%s: unexpected %+v", name, got)
		}
	}
	new := object{"long_stay_hours": nil, "numbers": []object{{"name": "Lift company", "phone": "0484 555"}, {"name": "Ambulance", "phone": "108"}}}
	s.rita.do("PUT", at, new).want(403)
	s.guard.do("PUT", at, new).want(403)
	refused(s.boss.do("PUT", at, object{"long_stay_hours": 0, "numbers": []object{}}), "long_stay_hours")
	refused(s.boss.do("PUT", at, object{"long_stay_hours": 4, "numbers": []object{{"name": "x", "phone": "call"}}}), "numbers")
	s.boss.do("PUT", at, new).want(204)
	if got := data[settings](s.rita.do("GET", at, nil).want(200)); got.LongStayHours != nil || len(got.Numbers) != 2 || got.Numbers[0].Name != "Lift company" {
		t.Errorf("unexpected: %+v", got)
	}
}

func TestChildLeavesAlone(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	alerts := "/units/" + s.unit.String() + "/child-alerts"
	children := s.at(s.main, "children") + "?unit_id=" + s.unit.String()
	type child struct {
		ID        uuid.UUID
		Name      string
		ChildName string `json:"child_name"`
		Exits     []struct {
			GateName string `json:"gate_name"`
		}
	}
	// Nothing is on by itself.
	if got := data[[]child](s.guard.do("GET", children, nil).want(200)); len(got) != 0 {
		t.Fatalf("unexpected: %+v", got)
	}
	refused(s.rita.do("POST", alerts, object{"child_name": "Anu", "is_parent": false}), "is_parent")
	id := data[created](s.rita.do("POST", alerts, object{"child_name": "Anu", "is_parent": true}).want(201)).ID
	refused(s.rita.do("POST", alerts, object{"child_name": "anu", "is_parent": true}), "child_name")
	for name, c := range map[string]*client{"neighbour": s.neighbour, "guard": s.guard, "supervisor": s.boss} {
		if got := c.do("GET", alerts, nil); got.status < 400 {
			t.Errorf("%s sees the children", name)
		}
	}
	s.neighbour.do("DELETE", "/child-alerts/"+id.String(), nil).want(404)

	if got := data[[]child](s.guard.do("GET", children, nil).want(200)); len(got) != 1 || got[0].Name != "Anu" {
		t.Fatalf("unexpected: %+v", got)
	}
	s.guard.do("POST", s.at(s.main, "child-exits"), object{"child_alert_id": id}).want(204)
	s.work()
	if s.told(s.ritaPerson.ID, "A child of your household has left alone through Main gate") != 1 {
		t.Error("the household was not told")
	}
	if n := scalar[int](s.env, `SELECT count(*) FROM communications.notifications WHERE title LIKE '%Anu%'`) + scalar[int](s.env, `SELECT count(*) FROM audit.audit_events WHERE metadata::text LIKE '%Anu%'`); n != 0 {
		t.Error("the name of the child stands in a message or in the audit trail")
	}
	if got := data[[]child](s.rita.do("GET", alerts, nil).want(200)); len(got) != 1 || len(got[0].Exits) != 1 || got[0].Exits[0].GateName != "Main gate" {
		t.Errorf("unexpected: %+v", got)
	}
	s.rita.do("DELETE", "/child-alerts/"+id.String(), nil).want(204)
	refused(s.guard.do("POST", s.at(s.main, "child-exits"), object{"child_alert_id": id}), "child_alert_id")

	// The next household does not inherit the children of the last.
	id = data[created](s.rita.do("POST", alerts, object{"child_name": "Anu", "is_parent": true}).want(201)).ID
	s.exec(`UPDATE property.household_members m SET valid_until = current_date - 1 FROM property.occupancies o WHERE o.id = m.occupancy_id AND o.unit_id = $1`, s.unit)
	s.exec(`UPDATE property.occupancies SET valid_until = current_date - 1 WHERE unit_id = $1`, s.unit)
	if got := data[[]child](s.guard.do("GET", children, nil).want(200)); len(got) != 0 {
		t.Error("the children of the last household are still there")
	}
	refused(s.guard.do("POST", s.at(s.main, "child-exits"), object{"child_alert_id": id}), "child_alert_id")
}

func (s *site) enter(more ...object) uuid.UUID {
	s.t.Helper()
	code := s.invite(more...)
	return data[created](s.guard.do("POST", s.at(s.main, "entries"), object{"token": code.Token}).want(201)).ID
}

func TestVisitorStaysTooLong(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	const asked = "Your visitor is still recorded as inside.%"
	long, night, short := s.enter(), s.enter(object{"overnight": true}), s.enter()
	s.exec(`UPDATE security.visits SET entered_at = now() - interval '5 hours' WHERE id = ANY ($1)`, []uuid.UUID{long, night})
	s.exec(`UPDATE security.visits SET entered_at = now() - interval '3 hours' WHERE id = $1`, short)
	s.look()
	s.look()
	s.work()
	if n := s.told(s.ritaPerson.ID, asked); n != 1 {
		t.Fatalf("the household was asked %d times, want once", n)
	}
	type visit struct {
		ID        uuid.UUID
		TooLong   bool `json:"too_long"`
		CanStay   bool `json:"can_stay"`
		Overnight bool
	}
	if got := data[[]visit](s.boss.do("GET", s.path("visits?too_long=true"), nil).want(200)); len(got) != 1 || got[0].ID != long {
		t.Fatalf("unexpected: %+v", got)
	}
	one := "/visits/" + long.String()
	if got := data[visit](s.rita.do("GET", one, nil).want(200)); !got.TooLong || !got.CanStay {
		t.Errorf("unexpected: %+v", got)
	}
	s.neighbour.do("POST", one+"/overnight", nil).want(404)
	s.rita.do("POST", one+"/overnight", nil).want(204)
	if got := data[visit](s.rita.do("GET", one, nil).want(200)); got.TooLong || got.CanStay || !got.Overnight {
		t.Errorf("unexpected: %+v", got)
	}

	// A society can wait less long, or not ask at all.
	s.boss.do("PUT", s.path("safety-settings"), object{"long_stay_hours": 2, "numbers": []object{}}).want(204)
	s.look()
	s.work()
	if n := s.told(s.ritaPerson.ID, asked); n != 2 {
		t.Errorf("the household was asked %d times, want twice", n)
	}
	s.boss.do("PUT", s.path("safety-settings"), object{"long_stay_hours": nil, "numbers": []object{}}).want(204)
	s.exec(`UPDATE security.visits SET entered_at = now() - interval '9 hours' WHERE id = $1`, s.enter())
	s.look()
	s.work()
	if n := s.told(s.ritaPerson.ID, asked); n != 2 {
		t.Error("the household was asked although the society turned it off")
	}
}

func TestVisitToTheSociety(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	at := s.at(s.main, "society-visits")
	s.rita.do("POST", at, object{"visitor_name": "x", "purpose": "water"}).want(403)
	refused(s.guard.do("POST", at, object{"visitor_name": "x", "purpose": "guest"}), "purpose")
	id := data[created](s.guard.do("POST", at, object{"visitor_name": "Clear Water", "purpose": "water", "registration": "kl 07 aa 1"}).want(201)).ID
	if got := s.events(id); got != "entered" {
		t.Errorf("unexpected events: %s", got)
	}
	s.boss.do("POST", s.path("blocklist"), object{"name": "Tanker", "registration": "KL07AA1", "reason": "Dirty water"}).want(201)
	s.guard.do("POST", at, object{"visitor_name": "Clear Water", "purpose": "water", "registration": "KL-07-AA-1"}).wantCode(409, "BLOCKED")
	if n := scalar[int](s.env, `SELECT count(*) FROM security.visits WHERE visitor_name = 'Clear Water'`); n != 1 {
		t.Errorf("%d visits, want 1", n)
	}
	// Nobody at home can say that it stays, so the guards are told.
	s.exec(`UPDATE security.visits SET entered_at = now() - interval '5 hours' WHERE id = $1`, id)
	s.look()
	s.work()
	if s.told(s.guardPerson.ID, "A visitor has been inside for a long time") != 1 {
		t.Error("the guard was not told")
	}
	s.other.do("POST", s.at(s.back, "exits"), object{"visit_id": id}).want(204)
}

func TestDeskOfABuilding(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	office := s.signIn(s.societyPerson("office", s.tenant, s.society, "society_admin"))
	building := scalar[uuid.UUID](s.env, `SELECT building_id FROM property.units WHERE id = $1`, s.unit)
	elsewhere := scalar[uuid.UUID](s.env, `INSERT INTO property.buildings (tenant_id, society_id, code, name) VALUES ($1, $2, 'Z', 'Tower Z') RETURNING id`, s.tenant, s.society)
	s.other.do("PATCH", "/gates/"+s.back.String(), object{"name": "Desk", "status": "active", "version": 1, "building_id": building}).want(403)
	change := func(b uuid.UUID, version int) {
		s.exec(`UPDATE security.shifts SET ended_at = now(), ended_by = user_id WHERE gate_id = $1 AND ended_at IS NULL`, s.back)
		office.do("PATCH", "/gates/"+s.back.String(), object{"name": "Desk", "status": "active", "version": version, "building_id": b}).want(204)
		s.other.do("POST", s.at(s.back, "shifts"), nil).want(204)
	}
	change(building, 1)
	check := s.at(s.back, "tower-checks")
	type visitor struct {
		VisitorName string `json:"visitor_name"`
		Units       string
		Here        bool
	}
	code := s.invite()
	s.other.do("POST", check, object{"token": code.Token}).wantCode(409, "NOT_INSIDE")
	s.other.do("POST", s.at(s.back, "entries"), object{"token": code.Token}).wantCode(409, "TOWER_DESK")
	s.other.do("POST", s.at(s.back, "society-visits"), object{"visitor_name": "x", "purpose": "water"}).wantCode(409, "TOWER_DESK")
	s.guard.do("POST", s.at(s.main, "tower-checks"), object{"token": code.Token}).wantCode(409, "NOT_A_DESK")
	visit := data[created](s.guard.do("POST", s.at(s.main, "entries"), object{"token": code.Token}).want(201)).ID
	if got := data[visitor](s.other.do("POST", check, object{"token": code.Token}).want(200)); !got.Here || got.Units != "A-101" || got.VisitorName != "Meera Shah" {
		t.Errorf("unexpected: %+v", got)
	}
	s.other.do("POST", s.at(s.back, "exits"), object{"visit_id": visit}).wantCode(409, "TOWER_DESK")
	change(elsewhere, 2)
	if got := data[visitor](s.other.do("POST", check, object{"visit_id": visit}).want(200)); got.Here {
		t.Error("the visitor goes to another building")
	}
	if got := s.events(visit); got != "entered checked checked" {
		t.Errorf("unexpected events: %s", got)
	}
	s.guard.do("POST", s.at(s.main, "exits"), object{"visit_id": visit}).want(204)
	s.other.do("POST", check, object{"visit_id": visit}).wantCode(409, "NOT_INSIDE")
}

func TestParking(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	office := s.signIn(s.societyPerson("office", s.tenant, s.society, "society_admin"))
	all := s.path("parking-places")
	s.rita.do("POST", all, object{"labels": []string{"P-1"}, "for_visitors": false}).want(403)
	refused(office.do("POST", all, object{"labels": []string{"P-1", "P-2", "P-1"}, "for_visitors": false}), "labels")
	office.do("POST", all, object{"labels": []string{"P-1", " ", "P-2"}, "for_visitors": false}).want(201)
	office.do("POST", all, object{"labels": []string{"V-1"}, "for_visitors": true}).want(201)
	type place struct {
		ID       uuid.UUID
		Label    string
		UnitCode *string `json:"unit_code"`
		Version  int
	}
	places := data[[]place](office.do("GET", all, nil).want(200))
	if len(places) != 3 || places[0].Label != "P-1" || places[2].Label != "V-1" {
		t.Fatalf("unexpected: %+v", places)
	}
	mine, visitors := "/parking-places/"+places[0].ID.String(), "/parking-places/"+places[2].ID.String()
	give := object{"label": "P-1", "for_visitors": false, "unit_id": s.unit, "status": "active", "version": 1}
	s.rita.do("PATCH", mine, give).want(403)
	refused(office.do("PATCH", mine, with(give, object{"for_visitors": true})), "unit_id")
	refused(office.do("PATCH", mine, with(give, object{"unit_id": uuid.New()})), "unit_id")
	office.do("PATCH", mine, give).want(204)
	office.do("PATCH", mine, give).wantCode(409, "STALE_VERSION")
	if got := data[[]place](s.rita.do("GET", all, nil).want(200)); len(got) != 1 || got[0].Label != "P-1" {
		t.Errorf("a resident sees %+v", got)
	}
	if got := data[[]place](s.neighbour.do("GET", all, nil).want(200)); len(got) != 0 {
		t.Errorf("the neighbour sees %+v", got)
	}

	// The guard gives a visitor a place. It is free again once they have left.
	park := s.at(s.main, "visitor-parking")
	first, second := s.enter(object{"registration": "KA 01 X 1"}), s.enter()
	refused(s.guard.do("POST", park, object{"visit_id": first, "parking_place_id": places[0].ID}), "parking_place_id")
	s.guard.do("POST", park, object{"visit_id": first, "parking_place_id": places[2].ID}).want(204)
	s.guard.do("POST", park, object{"visit_id": second, "parking_place_id": places[2].ID}).wantCode(409, "PLACE_TAKEN")
	office.do("PATCH", visitors, object{"label": "V-1", "for_visitors": true, "unit_id": nil, "status": "closed", "version": 1}).wantCode(409, "PLACE_TAKEN")
	type spot struct{ Visitor *struct{ Name string } }
	if got := data[[]spot](s.guard.do("GET", park, nil).want(200)); len(got) != 1 || got[0].Visitor == nil {
		t.Errorf("unexpected: %+v", got)
	}

	// Whose vehicle is it?
	s.rita.do("POST", s.path("vehicles"), object{"resident_id": s.ritaRecord, "kind": "car", "registration": "KL 07 B 22", "unit_id": s.unit}).want(201)
	type found struct {
		Blocked bool
		Unit    *struct {
			UnitCode  string `json:"unit_code"`
			HostNames string `json:"host_names"`
			Parking   string
		}
		Visitor *struct{ Parking *string }
	}
	look := s.at(s.main, "vehicle-checks")
	s.rita.do("POST", look, object{"registration": "KL07B22"}).want(403)
	refused(s.guard.do("POST", look, object{"registration": " "}), "registration")
	if got := data[found](s.guard.do("POST", look, object{"registration": "kl-07 b22"}).want(200)); got.Unit == nil || got.Unit.UnitCode != "A-101" || got.Unit.HostNames != "rita" || got.Unit.Parking != "P-1" || got.Visitor != nil {
		t.Errorf("unexpected: %+v", got)
	}
	if got := data[found](s.guard.do("POST", look, object{"registration": "KA01X1"}).want(200)); got.Unit != nil || got.Visitor == nil || *got.Visitor.Parking != "V-1" {
		t.Errorf("unexpected: %+v", got)
	}
	if got := data[found](s.guard.do("POST", look, object{"registration": "KA01"}).want(200)); got.Unit != nil || got.Visitor != nil {
		t.Error("part of a number finds a vehicle")
	}
	if n := scalar[int](s.env, `SELECT count(*) FROM audit.audit_events WHERE action = 'visitor.vehicle.check'`); n != 3 {
		t.Errorf("%d looks were recorded, want 3", n)
	}
	s.guard.do("POST", s.at(s.main, "exits"), object{"visit_id": first}).want(204)
	s.guard.do("POST", park, object{"visit_id": second, "parking_place_id": places[2].ID}).want(204)
	s.guard.do("POST", park, object{"visit_id": second, "parking_place_id": nil}).want(204)
}

func TestMaterialPass(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	office := s.signIn(s.societyPerson("office", s.tenant, s.society, "society_admin"))
	all, gate := s.path("material-passes"), s.at(s.main, "material-passes")
	things := object{"unit_id": s.unit, "items": "A cupboard", "carrier_name": "Ravi Movers", "registration": "ka 01 m 5", "leaves_on": today()}
	type pass struct {
		ID        uuid.UUID
		Status    string
		UnitCode  *string `json:"unit_code"`
		CanDecide bool    `json:"can_decide"`
	}
	s.neighbour.do("POST", all, things).want(404)
	// The office does not decide about what a household owns.
	office.do("POST", all, things).wantCode(409, "NOT_YOURS")
	s.rita.do("POST", all, with(things, object{"unit_id": nil})).want(403)
	refused(s.rita.do("POST", all, with(things, object{"leaves_on": "2020-01-01"})), "leaves_on")
	refused(s.rita.do("POST", all, with(things, object{"back_by": "2020-01-01"})), "back_by")
	id := data[created](s.rita.do("POST", all, things).want(201)).ID
	ref := object{"material_pass_id": id}
	if got := data[[]pass](s.guard.do("GET", gate, nil).want(200)); len(got) != 1 || got[0].Status != "approved" {
		t.Fatalf("unexpected: %+v", got)
	}
	s.guard.do("POST", s.at(s.main, "material-exits"), ref).want(204)
	s.guard.do("POST", s.at(s.main, "material-exits"), ref).want(409)
	s.guard.do("POST", s.at(s.main, "material-returns"), ref).want(204)
	s.work()
	if s.told(s.ritaPerson.ID, "Your things have left through Main gate") != 1 {
		t.Error("the household was not told")
	}

	// Without a pass, the guard asks. Nothing leaves before somebody says yes.
	question := object{"unit_id": s.unit, "items": "A television", "carrier_name": "Someone"}
	id = data[created](s.guard.do("POST", gate, question).want(201)).ID
	ref, one := object{"material_pass_id": id}, "/material-passes/"+id.String()
	s.work()
	if s.told(s.ritaPerson.ID, "Somebody wants to take your things out at the gate") != 1 {
		t.Error("the household was not asked")
	}
	s.guard.do("POST", s.at(s.main, "material-exits"), ref).wantCode(409, "STILL_WAITING")
	s.neighbour.do("POST", one+"/approve", nil).want(404)
	office.do("POST", one+"/approve", nil).want(403)
	if got := data[pass](office.do("GET", one, nil).want(200)); got.CanDecide {
		t.Error("the office may decide about the things of a household")
	}
	s.rita.do("POST", one+"/deny", nil).want(204)
	s.rita.do("POST", one+"/approve", nil).want(409)
	s.guard.do("POST", s.at(s.main, "material-exits"), ref).wantCode(409, "MATERIAL_DENIED")

	// The office decides about what belongs to everybody.
	id = data[created](s.guard.do("POST", gate, with(question, object{"unit_id": nil})).want(201)).ID
	s.rita.do("GET", "/material-passes/"+id.String(), nil).want(404)
	office.do("POST", "/material-passes/"+id.String()+"/approve", nil).want(204)
	s.guard.do("POST", s.at(s.main, "material-exits"), object{"material_pass_id": id}).want(204)

	// A pass only counts on its day.
	india, _ := time.LoadLocation("Asia/Kolkata")
	tomorrow := time.Now().In(india).AddDate(0, 0, 1).Format(time.DateOnly)
	id = data[created](s.rita.do("POST", all, with(things, object{"leaves_on": tomorrow})).want(201)).ID
	s.guard.do("POST", s.at(s.main, "material-exits"), object{"material_pass_id": id}).wantCode(409, "PASS_NOT_NOW")
	s.exec(`UPDATE security.material_passes SET leaves_on = leaves_on - 10 WHERE id = $1`, id)
	if got := data[pass](s.rita.do("GET", "/material-passes/"+id.String(), nil).want(200)); got.Status != "over" {
		t.Errorf("unexpected: %+v", got)
	}
	s.guard.do("POST", s.at(s.main, "material-exits"), object{"material_pass_id": id}).want(409)
}

func TestPatrol(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	routes, walk := s.path("patrol-routes"), s.at(s.main, "patrols")
	s.guard.do("POST", routes, object{"name": "Night", "due_minutes": []int{}}).want(403)
	refused(s.boss.do("POST", routes, object{"name": "Night", "due_minutes": []int{1440}}), "due_minutes")
	night := data[created](s.boss.do("POST", routes, object{"name": "Night", "due_minutes": []int{120, 60, 60}}).want(201)).ID
	refused(s.boss.do("POST", routes, object{"name": "night", "due_minutes": []int{}}), "name")
	day := data[created](s.boss.do("POST", routes, object{"name": "Day", "due_minutes": []int{}}).want(201)).ID
	type code struct {
		ID    uuid.UUID
		Token string
	}
	point := func(route uuid.UUID, name string) code {
		return data[code](s.boss.do("POST", "/patrol-routes/"+route.String()+"/points", object{"name": name}).want(201))
	}
	pump, roof, pool := point(night, "Pump room"), point(night, "Roof"), point(day, "Pool")
	if n := scalar[int](s.env, `SELECT count(*) FROM security.patrol_points WHERE encode(token_hash, 'escape') LIKE '%' || $1 || '%'`, pump.Token); n != 0 {
		t.Fatal("the code is stored readably")
	}
	type round struct {
		ID     uuid.UUID
		Points []struct {
			Name      string
			ScannedAt *time.Time `json:"scanned_at"`
		}
	}
	type walks struct {
		Routes []struct{ Name string }
		Round  *round
	}
	if got := data[walks](s.guard.do("GET", walk, nil).want(200)); len(got.Routes) != 2 || got.Round != nil {
		t.Fatalf("unexpected: %+v", got)
	}
	scan := func(token string) response {
		return s.guard.do("POST", s.at(s.main, "patrol-scans"), object{"token": token})
	}
	scan(pump.Token).wantCode(409, "NO_PATROL")
	id := data[created](s.guard.do("POST", walk, object{"patrol_route_id": night}).want(201)).ID
	s.guard.do("POST", walk, object{"patrol_route_id": day}).wantCode(409, "ON_PATROL")
	scan("nonsense").wantCode(409, "POINT_UNKNOWN")
	scan(pool.Token).wantCode(409, "OTHER_PATROL")
	fresh := data[code](s.boss.do("POST", "/patrol-points/"+roof.ID.String()+"/code", nil).want(200))
	scan(roof.Token).wantCode(409, "POINT_UNKNOWN")
	first := data[round](scan(fresh.Token).want(200))
	again := data[round](scan(fresh.Token).want(200))
	if len(again.Points) != 2 || again.Points[1].ScannedAt == nil || !again.Points[1].ScannedAt.Equal(*first.Points[1].ScannedAt) || again.Points[0].ScannedAt != nil {
		t.Errorf("unexpected: %+v", again)
	}
	s.guard.do("GET", s.path("patrol-rounds"), nil).want(403)
	s.guard.do("POST", s.at(s.main, "patrol-end"), object{"note": "The pump room was locked."}).want(204)
	s.guard.do("POST", s.at(s.main, "patrol-end"), object{}).wantCode(409, "NO_PATROL")
	s.work()
	if n := scalar[int](s.env, `SELECT count(*) FROM communications.notifications WHERE title = 'A patrol ended with 1 of 2 points'`); n != 1 {
		t.Errorf("the supervisor was told %d times", n)
	}
	type item struct {
		ID              uuid.UUID
		Points, Scanned int
		Note            *string
	}
	if got := data[[]item](s.boss.do("GET", s.path("patrol-rounds"), nil).want(200)); len(got) != 1 || got[0].ID != id || got[0].Points != 2 || got[0].Scanned != 1 || got[0].Note == nil {
		t.Errorf("unexpected: %+v", got)
	}

	// Ending the shift ends the round.
	s.guard.do("POST", walk, object{"patrol_route_id": night}).want(201)
	scan(pump.Token).want(200)
	shift := scalar[uuid.UUID](s.env, `SELECT id FROM security.shifts WHERE user_id = $1 AND ended_at IS NULL`, s.guardPerson.ID)
	s.boss.do("POST", "/shifts/"+shift.String()+"/end", nil).want(204)
	if n := scalar[int](s.env, `SELECT count(*) FROM security.patrol_rounds WHERE ended_at IS NULL`); n != 0 {
		t.Error("the round goes on after the shift")
	}
}

func TestMissedPatrol(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	due := func(ago time.Duration) int {
		loc, _ := time.LoadLocation("Asia/Kolkata")
		at := time.Now().In(loc).Add(-ago)
		return at.Hour()*60 + at.Minute()
	}
	route := func(name string, ago time.Duration) uuid.UUID {
		id := data[created](s.boss.do("POST", s.path("patrol-routes"), object{"name": name, "due_minutes": []int{due(ago)}}).want(201)).ID
		s.boss.do("POST", "/patrol-routes/"+id.String()+"/points", object{"name": "Pump room"}).want(201)
		s.exec(`UPDATE security.patrol_routes SET due_from = now() - interval '3 hours' WHERE id = $1`, id)
		return id
	}
	route("Forgotten", time.Hour)
	walked, soon := route("Walked", time.Hour), route("Soon", 10*time.Minute)
	s.exec(`INSERT INTO security.patrol_rounds (tenant_id, society_id, route_id, gate_id, guard_id, started_at, ended_at, points) VALUES ($1, $2, $3, $4, $5, now() - interval '50 minutes', now(), 1)`,
		s.tenant, s.society, walked, s.main, s.guardPerson.ID)
	s.look()
	s.look()
	s.work()
	type miss struct {
		RouteName string `json:"route_name"`
	}
	got := data[[]miss](s.boss.do("GET", s.path("patrol-misses"), nil).want(200))
	if len(got) != 1 || got[0].RouteName != "Forgotten" {
		t.Errorf("unexpected: %+v (soon is %s)", got, soon)
	}
	if n := scalar[int](s.env, `SELECT count(*) FROM communications.notifications WHERE title = 'Nobody has walked the patrol Forgotten'`); n != 1 {
		t.Errorf("the supervisor was told %d times", n)
	}
}

func TestParcelCode(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	parcel := func() string {
		return "/parcels/" + data[created](s.guard.do("POST", s.at(s.main, "parcels"), object{"unit_id": s.unit, "carrier": "Post"}).want(201)).ID.String()
	}
	type code struct{ Code string }
	one := parcel()
	s.neighbour.do("POST", one+"/code", nil).want(404)
	s.guard.do("POST", one+"/code", nil).want(403)
	old := data[code](s.rita.do("POST", one+"/code", nil).want(200)).Code
	made := data[code](s.rita.do("POST", one+"/code", nil).want(200)).Code
	if len(made) != 6 {
		t.Fatalf("unexpected code %q", made)
	}
	refused(s.guard.do("POST", one+"/hand-over", object{"to": "Rita"}), "code")
	if old != made {
		refused(s.guard.do("POST", one+"/hand-over", object{"to": "Rita", "code": old}), "code")
	}
	s.guard.do("POST", one+"/hand-over", object{"to": "Rita", "code": made[:3] + " " + made[3:]}).want(204)
	s.rita.do("POST", one+"/code", nil).wantCode(409, "PARCEL_GONE")

	// Guessing ends after five times, until the household makes a new code.
	two := parcel()
	made = data[code](s.rita.do("POST", two+"/code", nil).want(200)).Code
	wrong := "000000"
	if made == wrong {
		wrong = "111111"
	}
	for range 5 {
		refused(s.guard.do("POST", two+"/hand-over", object{"to": "x", "code": wrong}), "code")
	}
	s.guard.do("POST", two+"/hand-over", object{"to": "x", "code": made}).wantCode(409, "CODE_LOCKED")
	made = data[code](s.rita.do("POST", two+"/code", nil).want(200)).Code
	s.guard.do("POST", two+"/hand-over", object{"to": "Rita", "code": made}).want(204)
	if s := scalar[string](s.env, `SELECT string_agg(metadata::text, '') FROM audit.audit_events WHERE action LIKE 'security.parcel%'`); strings.Contains(s, made) {
		t.Error("the audit trail holds the code")
	}
}
