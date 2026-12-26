package tests

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/security"
)

// site is a society with two gates, a guard at each, a supervisor and a household.
type site struct {
	*env
	tenant, society, unit   uuid.UUID
	main, back              uuid.UUID
	guard, other, boss      *client
	rita, neighbour         *client
	ritaPerson, guardPerson person
	ritaRecord              uuid.UUID
}

func newSite(t *testing.T) *site {
	t.Helper()
	e := newEnv(t)
	s := &site{env: e, tenant: e.tenant("acme")}
	s.society = e.society(s.tenant, "lake")
	gate := func(name string) uuid.UUID {
		return scalar[uuid.UUID](e, `INSERT INTO security.gates (tenant_id, society_id, name) VALUES ($1, $2, $3) RETURNING id`, s.tenant, s.society, name)
	}
	s.main, s.back = gate("Main gate"), gate("Back gate")
	guard := func(name string, at uuid.UUID) (person, *client) {
		p := e.societyPerson(name, s.tenant, s.society)
		e.role(p, "gate_guard", "gate", &s.tenant, &s.society, &at)
		c := e.signIn(p)
		c.do("POST", "/gates/"+at.String()+"/shifts", nil).want(204)
		return p, c
	}
	s.guardPerson, s.guard = guard("gopal", s.main)
	_, s.other = guard("bina", s.back)
	s.boss = e.signIn(e.societyPerson("sunil", s.tenant, s.society, "security_supervisor"))

	lives := func(name, code string) (person, uuid.UUID, uuid.UUID, *client) {
		p := e.person(name)
		record, unit := e.resident(s.tenant, s.society, name, &p), e.unit(s.tenant, s.society, code)
		e.lives(s.tenant, s.society, unit, record, p)
		return p, record, unit, e.signIn(p)
	}
	s.ritaPerson, s.ritaRecord, s.unit, s.rita = lives("rita", "A-101")
	_, _, _, s.neighbour = lives("nila", "A-102")
	return s
}

func (s *site) at(gate uuid.UUID, what string) string { return "/gates/" + gate.String() + "/" + what }

type object = map[string]any

func with(base object, more ...object) object {
	out := object{}
	for _, m := range append([]object{base}, more...) {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

func today() string {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	return time.Now().In(loc).Format(time.DateOnly)
}

func allDay() object {
	return object{"visitor_name": "Meera Shah", "purpose": "guest", "single_use": true, "first_day": today(), "last_day": today(), "from_minute": 0, "until_minute": 1440}
}

type gateCode struct {
	ID            uuid.UUID
	Token, Digits string
}

func (s *site) invite(more ...object) gateCode {
	s.t.Helper()
	return data[gateCode](s.rita.do("POST", "/units/"+s.unit.String()+"/visitor-passes", with(allDay(), more...)).want(201))
}

func (s *site) events(visit uuid.UUID) string {
	s.t.Helper()
	return scalar[string](s.env, `SELECT COALESCE(string_agg(kind || COALESCE(':' || flag, ''), ' ' ORDER BY occurred_at, received_at), '') FROM security.gate_events WHERE visit_id = $1`, visit)
}

func TestVisitorWithAPass(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	code := s.invite(object{"phone": "+91 98765 43210", "registration": "ka 05 mn 1234", "party_size": 3})

	// Nothing that is stored gives the code away.
	if n := scalar[int](s.env, `SELECT count(*) FROM security.credentials WHERE token_hash = sha256($1::bytea) AND code_hash <> sha256($2::bytea)`, []byte(code.Token), []byte(code.Digits)); n != 1 {
		t.Fatal("the code is not stored as a hash")
	}
	if scalar[bool](s.env, `SELECT phone_sealed::text LIKE '%' || encode('98765', 'hex') || '%' FROM security.passes WHERE id = $1`, code.ID) {
		t.Fatal("the phone number is readable")
	}

	type checked struct {
		Name, Units   string
		HostNames     string     `json:"host_names"`
		InsideVisitID *uuid.UUID `json:"inside_visit_id"`
	}
	got := s.guard.do("POST", s.at(s.main, "checks"), object{"token": code.Token}).want(200)
	if c := data[checked](got); c.Name != "Meera Shah" || c.Units != "A-101" || c.HostNames != "rita" || c.InsideVisitID != nil {
		t.Fatalf("unexpected: %+v", c)
	}
	if body := string(got.body); strings.Contains(body, "98765") || strings.Contains(body, "home.test") {
		t.Fatalf("the guard sees contact details: %s", body)
	}
	s.guard.do("POST", s.at(s.main, "entries"), object{"code": code.Digits, "party_size": 4}).want(422)
	visit := data[created](s.guard.do("POST", s.at(s.main, "entries"), object{"code": code.Digits, "party_size": 2, "registration": "KA01 9999"}).want(201)).ID
	s.guard.do("POST", s.at(s.main, "entries"), object{"token": code.Token}).wantCode(409, "ALREADY_INSIDE")
	if c := data[checked](s.other.do("POST", s.at(s.back, "checks"), object{"token": code.Token}).want(200)); c.InsideVisitID == nil || *c.InsideVisitID != visit {
		t.Fatal("the other gate does not see that the visitor is inside")
	}

	// They leave by another gate, and the pass is used up.
	s.other.do("POST", s.at(s.back, "exits"), object{"token": code.Token}).want(204)
	s.other.do("POST", s.at(s.back, "exits"), object{"visit_id": visit}).wantCode(409, "VISIT_CLOSED")
	s.other.do("POST", s.at(s.back, "entries"), object{"token": code.Token}).wantCode(409, "PASS_USED")
	s.guard.do("POST", s.at(s.main, "checks"), object{"code": code.Digits}).wantCode(409, "PASS_USED")
	if got := s.events(visit); got != "entered left" {
		t.Errorf("unexpected events: %s", got)
	}
	if n := scalar[int](s.env, `SELECT count(*) FROM security.gate_events WHERE kind = 'refused' AND reason = 'used'`); n != 2 {
		t.Errorf("%d refusals were recorded, want 2", n)
	}

	s.work()
	inbox := string(s.rita.do("GET", "/notifications", nil).want(200).body)
	if strings.Count(inbox, "Your visitor has come in") != 1 || strings.Contains(inbox, "Meera") {
		t.Errorf("unexpected inbox: %s", inbox)
	}
	v := data[struct {
		Registration string
		PartySize    int    `json:"party_size"`
		ExitGateName string `json:"exit_gate_name"`
		Phone        *string
		Events       []struct{ Kind string }
	}](s.rita.do("GET", "/visits/"+visit.String(), nil).want(200))
	if v.Registration != "KA019999" || v.PartySize != 2 || v.ExitGateName != "Back gate" || len(v.Events) != 2 || v.Phone != nil {
		t.Errorf("unexpected visit: %+v", v)
	}
	if p := data[struct{ Status, Phone string }](s.rita.do("GET", "/visitor-passes/"+code.ID.String(), nil).want(200)); p.Status != "used" || p.Phone != "+91 98765 43210" {
		t.Errorf("unexpected pass: %+v", p)
	}
}

// TestOnePassAtTwoGates sends the same single-use pass to both gates at once, many times.
func TestOnePassAtTwoGates(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	for range 5 {
		code := s.invite()
		var wg sync.WaitGroup
		results := make([]int, 8)
		for i := range results {
			c, gate := s.guard, s.main
			if i%2 == 1 {
				c, gate = s.other, s.back
			}
			wg.Go(func() { results[i] = c.do("POST", s.at(gate, "entries"), object{"token": code.Token}).status })
		}
		wg.Wait()
		let := 0
		for _, status := range results {
			if status == 201 {
				let++
			} else if status != 409 {
				t.Errorf("got %d, want 201 or 409", status)
			}
		}
		if n := scalar[int](s.env, `SELECT count(*) FROM security.visits WHERE pass_id = $1`, code.ID); let != 1 || n != 1 {
			t.Fatalf("%d entries succeeded and %d were recorded, want one", let, n)
		}
	}
}

func TestPassesThatDoNotOpen(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	enter := func(code gateCode) response {
		return s.guard.do("POST", s.at(s.main, "entries"), object{"token": code.Token})
	}

	revoked := s.invite()
	s.neighbour.do("POST", "/visitor-passes/"+revoked.ID.String()+"/revoke", nil).want(404)
	s.guard.do("POST", "/visitor-passes/"+revoked.ID.String()+"/revoke", nil).want(403)
	s.rita.do("POST", "/visitor-passes/"+revoked.ID.String()+"/revoke", nil).want(204)
	enter(revoked).wantCode(409, "PASS_CANCELLED")
	s.rita.do("POST", "/visitor-passes/"+revoked.ID.String()+"/code", nil).wantCode(409, "PASS_CANCELLED")

	expired := s.invite()
	s.exec(`UPDATE security.passes SET first_day = first_day - 3, last_day = last_day - 3 WHERE id = $1`, expired.ID)
	enter(expired).wantCode(409, "PASS_NOT_NOW")

	tomorrow := time.Now().AddDate(0, 0, 2).Format(time.DateOnly)
	enter(s.invite(object{"first_day": tomorrow, "last_day": tomorrow})).wantCode(409, "PASS_NOT_NOW")

	old := s.invite()
	fresh := data[gateCode](s.rita.do("POST", "/visitor-passes/"+old.ID.String()+"/code", nil).want(200))
	enter(old).wantCode(409, "CODE_UNKNOWN")
	enter(fresh).want(201)

	// What a household leaves behind stops with it.
	left := s.invite()
	s.exec(`UPDATE property.occupancies SET valid_until = current_date - 1 WHERE unit_id = $1`, s.unit)
	enter(left).wantCode(409, "PASS_CANCELLED")
	s.rita.do("GET", "/visitor-passes/"+left.ID.String(), nil).want(403)

	// Trying codes at random is cut off.
	for range 20 {
		s.guard.do("POST", s.at(s.main, "checks"), object{"code": "999999x"})
	}
	s.guard.do("POST", s.at(s.main, "checks"), object{"code": "123456"}).wantCode(429, "TOO_MANY_ATTEMPTS")
}

func TestPassNeedsAPlausibleTime(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	for name, change := range map[string]object{
		"yesterday":        {"first_day": "2024-01-01", "last_day": "2024-01-01"},
		"ends first":       {"last_day": "2024-01-01"},
		"too long":         {"last_day": time.Now().AddDate(0, 0, 60).Format(time.DateOnly)},
		"no such weekday":  {"weekdays": []int{8}},
		"too many people":  {"party_size": 51},
		"no name":          {"visitor_name": " "},
		"no such time":     {"until_minute": 1441},
		"no phone at all":  {"phone": "abc"},
		"unknown purposes": {"purpose": "emergency"},
	} {
		if got := s.rita.do("POST", "/units/"+s.unit.String()+"/visitor-passes", with(allDay(), change)); got.status != 422 {
			t.Errorf("%s: got %d: %s", name, got.status, got.body)
		}
	}
	s.neighbour.do("POST", "/units/"+s.unit.String()+"/visitor-passes", allDay()).want(404)
}

func TestRecurringPass(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	code := s.invite(object{"single_use": false, "last_day": time.Now().AddDate(0, 3, 0).Format(time.DateOnly)})
	for range 2 {
		visit := data[created](s.guard.do("POST", s.at(s.main, "entries"), object{"token": code.Token}).want(201)).ID
		s.guard.do("POST", s.at(s.main, "exits"), object{"visit_id": visit}).want(204)
	}
	// The day before yesterday's weekday is neither today nor the night before.
	weekday := (int(time.Now().Weekday())+4)%7 + 1
	other := s.invite(object{"single_use": false, "last_day": time.Now().AddDate(0, 1, 0).Format(time.DateOnly), "weekdays": []int{weekday}})
	s.guard.do("POST", s.at(s.main, "entries"), object{"token": other.Token}).wantCode(409, "PASS_NOT_NOW")
}

func (s *site) walkIn(more ...object) uuid.UUID {
	s.t.Helper()
	return data[created](s.guard.do("POST", s.at(s.main, "walk-ins"), with(object{"unit_id": s.unit, "visitor_name": "Courier", "purpose": "delivery"}, more...)).want(201)).ID
}

func TestWalkInAsksTheHousehold(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	visit := s.walkIn()
	path := "/visits/" + visit.String()

	s.guard.do("POST", s.at(s.main, "entries"), object{"visit_id": visit}).wantCode(409, "STILL_WAITING")
	s.guard.do("POST", s.at(s.main, "entries"), object{"visit_id": visit, "reason": "They look fine."}).wantCode(409, "STILL_WAITING")
	s.neighbour.do("GET", path, nil).want(404)
	s.neighbour.do("POST", path+"/approve", object{}).want(404)
	s.guard.do("POST", path+"/approve", object{"reason": "x"}).want(403)

	s.work()
	if inbox := string(s.rita.do("GET", "/notifications", nil).want(200).body); !strings.Contains(inbox, "Someone is waiting for you at the gate") {
		t.Fatalf("the household was not told: %s", inbox)
	}
	if n := len(data[[]object](s.rita.do("GET", "/societies/"+s.society.String()+"/visits?waiting=true", nil).want(200))); n != 1 {
		t.Fatalf("%d visitors wait, want 1", n)
	}
	s.rita.do("POST", path+"/approve", object{}).want(204)
	s.rita.do("POST", path+"/deny", object{}).wantCode(409, "VISIT_CLOSED")
	s.other.do("POST", s.at(s.back, "entries"), object{"visit_id": visit}).want(201)
	if got := s.events(visit); got != "asked approved entered" {
		t.Errorf("unexpected events: %s", got)
	}

	refused := s.walkIn()
	s.rita.do("POST", "/visits/"+refused.String()+"/deny", object{}).want(204)
	s.guard.do("POST", s.at(s.main, "entries"), object{"visit_id": refused, "reason": "Please"}).wantCode(409, "VISIT_DENIED")
	s.guard.do("POST", s.at(s.main, "refusals"), object{"visit_id": refused}).want(204)

	// A supervisor may answer for them, but has to say why.
	third := "/visits/" + s.walkIn().String()
	s.boss.do("POST", third+"/approve", object{}).want(422)
	s.boss.do("POST", third+"/approve", object{"reason": "The owner phoned the office."}).want(204)

	// After a move, whoever comes next does not see who came before.
	s.exec(`UPDATE property.occupancies SET valid_until = current_date - 1 WHERE unit_id = $1`, s.unit)
	next := s.person("next")
	s.owns(s.tenant, s.society, s.unit, s.resident(s.tenant, s.society, "next", &next), next)
	newcomer := s.signIn(next)
	newcomer.do("GET", path, nil).want(404)
	if n := len(data[[]object](newcomer.do("GET", "/societies/"+s.society.String()+"/visits", nil).want(200))); n != 0 {
		t.Errorf("the next household sees %d earlier visits", n)
	}
}

func TestNobodyAnswers(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	visit := s.walkIn()
	s.exec(`UPDATE security.visits SET answer_by = now() - interval '1 second' WHERE id = $1`, visit)
	entries := s.at(s.main, "entries")
	s.guard.do("POST", entries, object{"visit_id": visit}).want(422)
	s.guard.do("POST", entries, object{"visit_id": visit, "reason": "The resident agreed by phone."}).want(201)
	if got := s.events(visit); got != "asked entered:no_answer" {
		t.Errorf("unexpected events: %s", got)
	}

	// The exception waits for someone other than the guard, and is reviewed once.
	log := "/societies/" + s.society.String() + "/gate-events?to_review=true"
	open := data[[]struct{ ID uuid.UUID }](s.boss.do("GET", log, nil).want(200))
	if len(open) != 1 {
		t.Fatalf("%d events wait for review, want 1", len(open))
	}
	review := "/gate-events/" + open[0].ID.String() + "/review"
	s.guard.do("POST", review, object{"note": "x"}).want(403)
	s.boss.do("POST", review, object{"note": "Asked the resident. Fine."}).want(204)
	s.boss.do("POST", review, object{"note": "Again"}).wantCode(409, "ALREADY_REVIEWED")
	if n := len(data[[]object](s.boss.do("GET", log, nil).want(200))); n != 0 {
		t.Errorf("%d events still wait", n)
	}

	forgotten := s.walkIn()
	s.exec(`UPDATE security.visits SET created_at = now() - interval '3 hours' WHERE id = $1`, forgotten)
	s.guard.do("POST", entries, object{"visit_id": forgotten, "reason": "x"}).wantCode(409, "VISIT_LAPSED")
	s.rita.do("POST", "/visits/"+forgotten.String()+"/approve", object{}).wantCode(409, "VISIT_LAPSED")
}

func TestEmergencyOverride(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	overrides := s.at(s.main, "overrides")
	s.guard.do("POST", overrides, object{"visitor_name": "Ambulance"}).want(422)
	s.guard.header.Set("Idempotency-Key", "siren")
	in := object{"visitor_name": "Ambulance", "party_size": 3, "reason": "Heart attack in A-101", "unit_id": s.unit}
	visit := data[created](s.guard.do("POST", overrides, in).want(201)).ID
	if again := data[created](s.guard.do("POST", overrides, in).want(201)).ID; again != visit {
		t.Fatal("a repeated request let in a second ambulance")
	}
	s.guard.header.Del("Idempotency-Key")
	if got := s.events(visit); got != "entered:emergency" {
		t.Errorf("unexpected events: %s", got)
	}
	if n := scalar[int](s.env, `SELECT count(*) FROM audit.audit_events WHERE action = 'visitor.visit.entered' AND resource_id = $1 AND metadata->>'flag' = 'emergency' AND metadata::text NOT LIKE '%Heart%'`, visit); n != 1 {
		t.Error("the override is not in the audit trail as it should be")
	}
	s.work()
	if inbox := string(s.boss.do("GET", "/notifications", nil).want(200).body); !strings.Contains(inbox, "A guard let someone in without a pass") {
		t.Errorf("the supervisor was not told: %s", inbox)
	}
}

func TestGuardsStayAtTheirGate(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	code := s.invite()
	for _, what := range []string{"entries", "checks"} {
		s.guard.do("POST", s.at(s.back, what), object{"token": code.Token}).want(404)
	}
	s.guard.do("GET", s.at(s.back, "desk"), nil).want(404)
	s.guard.do("POST", s.at(s.back, "shifts"), nil).want(404)

	// Neither the register nor any list of the whole society is theirs to read.
	society := "/societies/" + s.society.String()
	for _, path := range []string{"/residents", "/units", "/vehicles", "/visits", "/visitor-passes", "/gate-events", "/helpers", "/parcels", "/gates", "/blocklist", "/shifts", "/gate-devices"} {
		s.guard.do("GET", society+path, nil).want(403)
	}
	s.guard.do("GET", "/visitor-passes/"+code.ID.String(), nil).want(404)
	s.guard.do("GET", "/units/"+s.unit.String(), nil).want(403)

	units := s.guard.do("GET", s.at(s.main, "units")+"?search=rit", nil).want(200)
	if found := data[[]map[string]string](units); len(found) != 1 || found[0]["code"] != "A-101" || found[0]["host_names"] != "rita" || len(found[0]) != 4 {
		t.Errorf("unexpected: %s", units.body)
	}
	if n := len(data[[]object](s.guard.do("GET", s.at(s.main, "units")+"?search=", nil).want(200))); n != 0 {
		t.Errorf("an empty search lists %d units", n)
	}

	// Without a shift nothing can be recorded.
	s.guard.do("POST", s.at(s.main, "shifts"), nil).wantCode(409, "ON_SHIFT")
	s.guard.do("POST", "/me/shift/end", object{"handover_note": "The barrier is stuck."}).want(204)
	for _, what := range []string{"entries", "walk-ins", "overrides", "checks", "exits", "parcels"} {
		if got := s.guard.do("POST", s.at(s.main, what), object{}); got.status != 409 || !strings.Contains(string(got.body), "NO_SHIFT") {
			t.Errorf("%s without a shift: got %d: %s", what, got.status, got.body)
		}
	}
	s.guard.do("POST", s.at(s.main, "shifts"), nil).want(204)
	if mine := string(s.guard.do("GET", "/me/shift", nil).want(200).body); !strings.Contains(mine, "The barrier is stuck.") || strings.Contains(mine, "Back gate") {
		t.Errorf("unexpected shift: %s", mine)
	}

	// Taking the role away takes the gate away.
	s.exec(`UPDATE iam.role_assignments SET status = 'revoked' WHERE user_id = $1`, s.guardPerson.ID)
	s.guard.do("POST", s.at(s.main, "entries"), object{"token": code.Token}).want(403)
}

func TestGuardIsAssignedToAGate(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	admin := s.signIn(s.societyPerson("asha", s.tenant, s.society, "society_admin"))
	newcomer := s.societyPerson("kiran", s.tenant, s.society)
	elsewhere := scalar[uuid.UUID](s.env, `INSERT INTO security.gates (tenant_id, society_id, name) VALUES ($1, $2, 'Far gate') RETURNING id`, s.tenant, s.env.society(s.tenant, "palm"))
	give := func(gate any) response {
		return admin.do("POST", "/iam/role-assignments", object{"user_id": newcomer.ID, "role": "gate_guard", "gate_id": gate})
	}
	give(nil).want(422)
	give(elsewhere).want(422)
	give(s.main).want(201)
	give(s.main).wantCode(409, "ALREADY_ASSIGNED")
	give(s.back).want(201)
	if list := string(admin.do("GET", "/iam/role-assignments", nil).want(200).body); !strings.Contains(list, `"gate_name":"Back gate"`) {
		t.Errorf("the list does not name the gate: %s", list)
	}
	admin.do("POST", "/iam/memberships", object{"email": "new@example.com", "display_name": "New", "roles": []string{"gate_guard"}, "gate_id": s.main}).want(201)

	c := s.signIn(newcomer)
	c.do("POST", s.at(s.back, "shifts"), nil).want(204)
	s.guard.do("PATCH", "/gates/"+s.back.String(), object{"name": "x", "status": "closed", "version": 1}).want(403)
	admin.do("PATCH", "/gates/"+s.back.String(), object{"name": "Back gate", "status": "closed", "version": 1}).wantCode(409, "ON_SHIFT")
	gate := data[created](admin.do("POST", "/societies/"+s.society.String()+"/gates", object{"name": "Side gate"}).want(201)).ID
	admin.do("POST", "/societies/"+s.society.String()+"/gates", object{"name": "side gate"}).want(422)
	admin.do("PATCH", "/gates/"+gate.String(), object{"name": "Side gate", "status": "closed", "version": 1}).want(204)
	admin.do("PATCH", "/gates/"+gate.String(), object{"name": "Side gate", "status": "active", "version": 1}).wantCode(409, "STALE_VERSION")

	shift := scalar[uuid.UUID](s.env, `SELECT id FROM security.shifts WHERE user_id = $1 AND ended_at IS NULL`, newcomer.ID)
	s.boss.do("POST", "/shifts/"+shift.String()+"/end", nil).want(204)
	if n := len(data[[]object](s.boss.do("GET", "/societies/"+s.society.String()+"/shifts", nil).want(200))); n != 3 {
		t.Errorf("%d shifts, want 3", n)
	}
}

func TestGateCallsNeedConsent(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	visit := s.walkIn()
	call := func() response { return s.guard.do("POST", s.at(s.main, "calls"), object{"visit_id": visit}) }
	call().wantCode(409, "NO_CALLS")
	s.rita.do("PUT", "/me/resident/sharing", object{"listed": false, "phone": false, "email": false, "gate_calls": true}).want(204)
	desk := s.guard.do("GET", s.at(s.main, "desk"), nil).want(200)
	if body := string(desk.body); !strings.Contains(body, `"can_call":true`) || strings.Contains(body, "0000") && strings.Contains(body, "+91") {
		t.Errorf("unexpected desk: %s", body)
	}
	if c := data[struct{ Name, Phone string }](call().want(200)); c.Phone != "+91 98 0000 0000" || c.Name != "rita" {
		t.Errorf("unexpected: %+v", c)
	}
	if n := scalar[int](s.env, `SELECT count(*) FROM audit.audit_events WHERE action = 'visitor.visit.call' AND metadata::text NOT LIKE '%0000 0000%'`); n != 1 {
		t.Errorf("%d calls were recorded, want 1", n)
	}
	s.rita.do("POST", "/visits/"+visit.String()+"/approve", object{}).want(204)
	call().wantCode(409, "VISIT_CLOSED")
}

func TestBlocklist(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	invited := s.invite(object{"phone": "098765 43210"})
	list := "/societies/" + s.society.String() + "/blocklist"
	s.boss.do("POST", list, object{"name": "Meera Shah", "reason": "Theft"}).want(422)
	entry := data[created](s.boss.do("POST", list, object{"name": "Meera Shah", "phone": "+91-98765-43210", "registration": "KA 05 1", "reason": "Theft"}).want(201)).ID
	s.guard.do("POST", s.at(s.main, "entries"), object{"token": invited.Token}).wantCode(409, "BLOCKED")
	s.guard.do("POST", s.at(s.main, "walk-ins"), object{"unit_id": s.unit, "visitor_name": "M", "purpose": "guest", "phone": "9876543210"}).wantCode(409, "BLOCKED")
	clean := s.invite()
	s.guard.do("POST", s.at(s.main, "entries"), object{"token": clean.Token, "registration": "ka-05-1"}).wantCode(409, "BLOCKED")
	s.rita.do("POST", "/units/"+s.unit.String()+"/helpers", object{"name": "M", "kind": "cook", "phone": "9876543210"}).wantCode(409, "BLOCKED")
	s.rita.do("GET", list, nil).want(403)
	if got := data[[]struct{ Phone string }](s.boss.do("GET", list, nil).want(200)); len(got) != 1 || got[0].Phone != "+91-98765-43210" {
		t.Errorf("unexpected list: %+v", got)
	}
	s.boss.do("DELETE", "/blocklist/"+entry.String(), nil).want(204)
	s.guard.do("POST", s.at(s.main, "entries"), object{"token": invited.Token}).want(201)
}

func TestHouseholdHelp(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	type added struct {
		ID   uuid.UUID
		Code *gateCode
	}
	cook := object{"name": "Lakshmi", "kind": "cook", "phone": "9000000001"}
	first := data[added](s.rita.do("POST", "/units/"+s.unit.String()+"/helpers", cook).want(201))
	s.rita.do("POST", "/units/"+s.unit.String()+"/helpers", cook).wantCode(409, "ALREADY_HELPS")
	theirs := scalar[uuid.UUID](s.env, `SELECT id FROM property.units WHERE code = 'A-102'`)
	second := data[added](s.neighbour.do("POST", "/units/"+theirs.String()+"/helpers", with(cook, object{"phone": "+91 90000 00001"})).want(201))
	if first.Code == nil || second.ID != first.ID || second.Code != nil {
		t.Fatalf("the same person was registered twice: %+v %+v", first, second)
	}
	path := "/helpers/" + first.ID.String()

	visit := data[created](s.guard.do("POST", s.at(s.main, "entries"), object{"token": first.Code.Token}).want(201)).ID
	s.guard.do("POST", s.at(s.main, "exits"), object{"visit_id": visit}).want(204)
	type helper struct {
		Phone       *string
		Engagements []struct {
			ID       uuid.UUID
			UnitCode string `json:"unit_code"`
		}
		Days []object
	}
	h := data[helper](s.rita.do("GET", path, nil).want(200))
	if len(h.Engagements) != 1 || h.Engagements[0].UnitCode != "A-101" || len(h.Days) != 1 || h.Phone != nil {
		t.Errorf("a household sees too much or too little: %+v", h)
	}
	if h := data[helper](s.boss.do("GET", path, nil).want(200)); len(h.Engagements) != 2 || h.Phone == nil {
		t.Errorf("the supervisor sees too little: %+v", h)
	}

	// The neighbour relies on the same card, so one household alone cannot make it worthless.
	s.rita.do("POST", path+"/code", nil).wantCode(409, "WORKS_FOR_OTHERS")
	fresh := data[gateCode](s.boss.do("POST", path+"/code", nil).want(200))
	s.guard.do("POST", s.at(s.main, "checks"), object{"token": first.Code.Token}).wantCode(409, "CODE_UNKNOWN")
	s.rita.do("POST", path+"/block", object{"reason": "x"}).want(403)
	s.boss.do("POST", path+"/block", object{"reason": "Under investigation"}).want(204)
	s.guard.do("POST", s.at(s.main, "entries"), object{"token": fresh.Token}).wantCode(409, "BLOCKED")
	s.boss.do("POST", path+"/unblock", nil).want(204)

	s.neighbour.do("POST", "/helper-engagements/"+h.Engagements[0].ID.String()+"/end", nil).want(404)
	s.rita.do("POST", "/helper-engagements/"+h.Engagements[0].ID.String()+"/end", nil).want(204)
	s.rita.do("GET", path, nil).want(404)
	s.exec(`UPDATE security.helper_engagements SET created_at = now() + interval '1 second' WHERE unit_id = $1`, theirs)
	if h := data[helper](s.neighbour.do("GET", path, nil).want(200)); len(h.Days) != 0 {
		t.Errorf("a household sees days before the helper came to it: %+v", h.Days)
	}
	fresh = data[gateCode](s.neighbour.do("POST", path+"/code", nil).want(200))
	s.guard.do("POST", s.at(s.main, "checks"), object{"token": fresh.Token}).want(200)
	s.exec(`UPDATE property.occupancies SET valid_until = current_date - 1 WHERE unit_id = $1`, theirs)
	s.guard.do("POST", s.at(s.main, "checks"), object{"token": fresh.Token}).wantCode(409, "NO_WORK")
}

func TestParcels(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	take := func() uuid.UUID {
		return data[created](s.guard.do("POST", s.at(s.main, "parcels"), object{"unit_id": s.unit, "carrier": "India Post"}).want(201)).ID
	}
	parcel := "/parcels/" + take().String()
	s.work()
	if inbox := string(s.rita.do("GET", "/notifications", nil).want(200).body); !strings.Contains(inbox, "A parcel is waiting for you") {
		t.Errorf("the household was not told: %s", inbox)
	}
	society := "/societies/" + s.society.String() + "/parcels"
	if a, b := len(data[[]object](s.rita.do("GET", society, nil).want(200))), len(data[[]object](s.neighbour.do("GET", society, nil).want(200))); a != 1 || b != 0 {
		t.Errorf("the household sees %d and the neighbour %d parcels", a, b)
	}
	s.other.do("POST", parcel+"/hand-over", object{"to": "Rita"}).want(404)
	s.rita.do("POST", parcel+"/hand-over", object{"to": "Rita"}).want(403)
	s.guard.do("POST", parcel+"/hand-over", object{"to": " "}).want(422)
	s.guard.do("POST", parcel+"/hand-over", object{"to": "Rita"}).want(204)
	s.guard.do("POST", parcel+"/return", object{"reason": "Refused"}).wantCode(409, "PARCEL_GONE")
	s.guard.do("POST", "/parcels/"+take().String()+"/return", object{"reason": "Refused"}).want(204)
	if n := len(data[[]object](s.guard.do("GET", s.at(s.main, "parcels"), nil).want(200))); n != 0 {
		t.Errorf("%d parcels still wait", n)
	}
}

func TestIncidents(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	list := "/societies/" + s.society.String() + "/incidents"
	in := object{"category": "theft", "title": "Bicycle", "description": "It is gone.", "urgent": true}
	s.guard.do("POST", list, in).want(403)
	s.guard.do("POST", list, with(in, object{"gate_id": s.back})).want(403)
	s.guard.do("POST", list, with(in, object{"gate_id": uuid.New()})).want(422)
	id := data[created](s.guard.do("POST", list, with(in, object{"gate_id": s.main})).want(201)).ID
	own := data[created](s.rita.do("POST", list, with(in, object{"urgent": false})).want(201)).ID
	for name, tc := range map[string]struct {
		c    *client
		want int
	}{"guard": {s.guard, 1}, "resident": {s.rita, 1}, "neighbour": {s.neighbour, 0}, "supervisor": {s.boss, 2}} {
		if n := len(data[[]object](tc.c.do("GET", list, nil).want(200))); n != tc.want {
			t.Errorf("the %s sees %d incidents, want %d", name, n, tc.want)
		}
	}
	s.rita.do("GET", "/incidents/"+id.String(), nil).want(404)
	s.other.do("GET", "/incidents/"+id.String(), nil).want(404)
	s.guard.do("GET", "/incidents/"+id.String(), nil).want(200)
	s.guard.do("POST", "/incidents/"+id.String()+"/updates", object{"status": "closed", "note": "x"}).want(403)
	s.boss.do("POST", "/incidents/"+own.String()+"/updates", object{"status": "closed", "note": "Found in the basement."}).want(204)
	got := data[struct {
		Status  string
		Updates []object
	}](s.rita.do("GET", "/incidents/"+own.String(), nil).want(200))
	if got.Status != "closed" || len(got.Updates) != 1 {
		t.Errorf("unexpected incident: %+v", got)
	}
	s.work()
	if inbox := string(s.boss.do("GET", "/notifications", nil).want(200).body); strings.Count(inbox, "An urgent incident was reported") != 1 {
		t.Errorf("unexpected inbox: %s", inbox)
	}
}

// tablet is a simulated gate device: it does what the browser does, with keys of its own.
type tablet struct {
	s         *site
	id        uuid.UUID
	key       *ecdsa.PrivateKey
	serverKey []byte
	c         *client
	bundle    security.OfflineBundle
}

func (s *site) tablet() *tablet {
	s.t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	must(s.t, err)
	public, err := key.PublicKey.Bytes()
	must(s.t, err)
	in := object{"name": "Tablet", "public_key": public}
	s.guard.do("POST", s.at(s.main, "devices"), in).want(403)
	out := data[security.RegisteredDevice](s.boss.do("POST", s.at(s.main, "devices"), in).want(201))
	return &tablet{s: s, id: out.ID, key: key, serverKey: out.ServerKey, c: s.guard}
}

func (d *tablet) send(what string, payload any) response {
	d.s.t.Helper()
	body, err := json.Marshal(payload)
	must(d.s.t, err)
	digest := sha256.Sum256(body)
	r, v, err := ecdsa.Sign(rand.Reader, d.key, digest[:])
	must(d.s.t, err)
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	v.FillBytes(sig[32:])
	return d.c.do("POST", "/gate-devices/"+d.id.String()+"/"+what, security.Signed{Payload: string(body), Signature: sig})
}

func (d *tablet) load() {
	d.s.t.Helper()
	out := data[security.Signed](d.send("bundle", security.BundleRequest{DeviceID: d.id, SentAt: time.Now()}).want(200))
	must(d.s.t, secure.VerifySignature(d.serverKey, []byte(out.Payload), out.Signature))
	d.bundle = security.OfflineBundle{}
	must(d.s.t, json.Unmarshal([]byte(out.Payload), &d.bundle))
}

// scan looks a token up the way the device does, without a connection.
func (d *tablet) scan(code gateCode) *security.OfflinePass {
	hash := base64.StdEncoding.EncodeToString(secure.HashToken(code.Token))
	for i := range d.bundle.Passes {
		if d.bundle.Passes[i].TokenHash == hash {
			return &d.bundle.Passes[i]
		}
	}
	return nil
}

func (d *tablet) sync(events ...security.OfflineEvent) response {
	d.s.t.Helper()
	return d.send("sync", security.OfflineEvents{DeviceID: d.id, ShiftID: d.bundle.ShiftID, SentAt: time.Now(), Events: events})
}

func flags(r response) string {
	var out []string
	for _, e := range data[security.Synced](r.want(200)).Events {
		if e.Flag == nil {
			out = append(out, "-")
		} else {
			out = append(out, *e.Flag)
		}
	}
	return strings.Join(out, " ")
}

func TestOfflineGate(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	code := s.invite()
	tomorrow := time.Now().AddDate(0, 0, 3).Format(time.DateOnly)
	later := s.invite(object{"first_day": tomorrow, "last_day": tomorrow, "phone": "9876543210"})
	inside := s.invite()
	visit := data[created](s.guard.do("POST", s.at(s.main, "entries"), object{"token": inside.Token}).want(201)).ID
	d := s.tablet()
	d.load()

	pass := d.scan(code)
	if pass == nil || pass.Name != "Meera Shah" || pass.Units != "A-101" || len(pass.Open) == 0 {
		t.Fatalf("the device does not know the pass: %+v", d.bundle)
	}
	if d.scan(later) != nil || d.scan(inside) != nil || len(d.bundle.Passes) != 1 || len(d.bundle.Inside) != 1 {
		t.Errorf("the device got more than it needs: %+v", d.bundle)
	}
	if left := time.Until(d.bundle.ExpiresAt); left > 4*time.Hour || left < 3*time.Hour {
		t.Errorf("the bundle lasts %s", left)
	}

	entry := security.OfflineEvent{ID: uuid.New(), Kind: "entered", At: time.Now(), CredentialID: &pass.CredentialID}
	exit := security.OfflineEvent{ID: uuid.New(), Kind: "left", At: time.Now(), EntryEventID: &entry.ID}
	other := security.OfflineEvent{ID: uuid.New(), Kind: "left", At: time.Now(), VisitID: &visit}
	urgent := security.OfflineEvent{ID: uuid.New(), Kind: "entered", At: time.Now(), NewOverride: security.NewOverride{VisitorName: "Ambulance", Reason: "Accident"}}
	if got := flags(d.sync(entry, exit, other, urgent)); got != "- - - emergency" {
		t.Fatalf("unexpected flags: %s", got)
	}
	// Sent again, on its own or among others, an event changes nothing.
	replay := security.OfflineEvent{ID: uuid.New(), Kind: "entered", At: time.Now(), CredentialID: &pass.CredentialID}
	if got := flags(d.sync(urgent, exit, entry, replay)); got != "emergency - - offline_used" {
		t.Fatalf("unexpected flags: %s", got)
	}
	if n := scalar[int](s.env, `SELECT count(*) FROM security.gate_events WHERE device_id = $1`, d.id); n != 5 {
		t.Errorf("%d events were recorded, want 5", n)
	}
	s.guard.do("POST", s.at(s.main, "entries"), object{"token": code.Token}).wantCode(409, "ALREADY_INSIDE")
	if n := scalar[int](s.env, `SELECT count(*) FROM security.gate_events e JOIN security.shifts sh ON sh.id = $2 WHERE e.device_id = $1 AND e.actor_id = sh.user_id AND e.device_time IS NOT NULL`, d.id, d.bundle.ShiftID); n != 5 {
		t.Error("the events do not name the guard and the time of the device")
	}
	s.work()
	if inbox := string(s.boss.do("GET", "/notifications", nil).want(200).body); strings.Count(inbox, "without a connection needs a look") != 2 {
		t.Errorf("the supervisor was not told: %s", inbox)
	}
	if n := len(data[[]object](s.boss.do("GET", "/societies/"+s.society.String()+"/gate-events?to_review=true", nil).want(200))); n != 2 {
		t.Errorf("%d events wait for review, want 2", n)
	}
}

// TestOfflineEventsAreJudgedAfterwards records what happened, and says what was wrong with it.
func TestOfflineEventsAreJudgedAfterwards(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	revoked, blocked, good := s.invite(), s.invite(object{"phone": "9876543210"}), s.invite()
	// Shortly after midnight, five hours ago was yesterday.
	s.exec(`UPDATE security.passes SET first_day = first_day - 1 WHERE id = $1`, good.ID)
	d := s.tablet()
	d.load()
	enters := func(code gateCode, at time.Time) security.OfflineEvent {
		return security.OfflineEvent{ID: uuid.New(), Kind: "entered", At: at, CredentialID: &d.scan(code).CredentialID}
	}
	start := time.Now()
	s.rita.do("POST", "/visitor-passes/"+revoked.ID.String()+"/revoke", nil).want(204)
	s.boss.do("POST", "/societies/"+s.society.String()+"/blocklist", object{"name": "M", "phone": "9876543210", "reason": "Theft"}).want(201)
	stranger := uuid.New()
	got := flags(d.sync(
		enters(revoked, time.Now()), enters(blocked, time.Now()), enters(good, start.Add(-5*time.Hour)),
		security.OfflineEvent{ID: uuid.New(), Kind: "entered", At: time.Now(), CredentialID: &stranger},
		security.OfflineEvent{ID: uuid.New(), Kind: "left", At: time.Now(), VisitID: &stranger},
	))
	if got != "offline_revoked offline_blocked offline_expired offline_unknown offline_unknown" {
		t.Errorf("unexpected flags: %s", got)
	}

	// A wrong clock is corrected, and said to be wrong.
	slow := s.invite()
	d.load()
	hour := security.OfflineEvents{DeviceID: d.id, ShiftID: d.bundle.ShiftID, SentAt: time.Now().Add(-time.Hour), Events: []security.OfflineEvent{enters(slow, time.Now().Add(-time.Hour))}}
	if got := flags(d.send("sync", hour)); got != "offline_clock" {
		t.Errorf("unexpected flag: %s", got)
	}
	if !scalar[bool](s.env, `SELECT abs(extract(epoch FROM now() - occurred_at)) < 60 AND device_time < now() - interval '59 minutes' FROM security.gate_events WHERE device_event_id = $1`, hour.Events[0].ID) {
		t.Error("the time was not corrected")
	}
	d.send("bundle", security.BundleRequest{DeviceID: d.id, SentAt: time.Now().Add(-time.Hour)}).wantCode(409, "WRONG_CLOCK")
}

func TestOnlyARegisteredDeviceWorksOffline(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	d := s.tablet()
	d.sync().wantCode(409, "NO_BUNDLE")
	d.load()

	// Another key, another gate, and another device's payload.
	own := d.key
	d.key, _ = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	d.sync().wantCode(409, "BAD_SIGNATURE")
	d.key = own
	d.c = s.other
	d.sync().want(404)
	d.c = s.rita
	d.sync().want(403)
	d.c = s.guard
	d.send("sync", security.OfflineEvents{DeviceID: uuid.New(), ShiftID: d.bundle.ShiftID, SentAt: time.Now()}).wantCode(409, "BAD_SIGNATURE")
	s.boss.do("POST", s.at(s.main, "devices"), object{"name": "x", "public_key": []byte("no key")}).want(422)

	// No bundle without a shift, but what was recorded still counts after it.
	s.guard.do("POST", "/me/shift/end", object{}).want(204)
	d.send("bundle", security.BundleRequest{DeviceID: d.id, SentAt: time.Now()}).wantCode(409, "NO_SHIFT")
	late := security.OfflineEvent{ID: uuid.New(), Kind: "entered", At: time.Now(), NewOverride: security.NewOverride{VisitorName: "Doctor", Reason: "Fever"}}
	if got := flags(d.sync(late)); got != "emergency" {
		t.Errorf("unexpected flag: %s", got)
	}

	list := "/societies/" + s.society.String() + "/gate-devices"
	if n := len(data[[]object](s.boss.do("GET", list, nil).want(200))); n != 1 {
		t.Errorf("%d devices, want 1", n)
	}
	s.boss.do("DELETE", "/gate-devices/"+d.id.String(), nil).want(204)
	d.sync(late).want(404)
}

// TestSameBatchTwiceAtOnce is a device that sends again because the first answer got lost.
func TestSameBatchTwiceAtOnce(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	code := s.invite()
	d := s.tablet()
	d.load()
	entry := security.OfflineEvent{ID: uuid.New(), Kind: "entered", At: time.Now(), CredentialID: &d.scan(code).CredentialID}
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			if got := flags(d.sync(entry)); got != "-" {
				t.Errorf("unexpected flag: %s", got)
			}
		})
	}
	wg.Wait()
	if n := scalar[int](s.env, `SELECT count(*) FROM security.visits WHERE pass_id = $1`, code.ID); n != 1 {
		t.Errorf("%d visits, want 1", n)
	}
}

// TestNextGuardSendsWhatIsLeft lets somebody else send the entries of a shift, but not unseen.
func TestNextGuardSendsWhatIsLeft(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	code := s.invite()
	d := s.tablet()
	d.load()
	next := s.societyPerson("vikram", s.tenant, s.society)
	s.role(next, "gate_guard", "gate", &s.tenant, &s.society, &s.main)
	d.c = s.signIn(next)
	entry := security.OfflineEvent{ID: uuid.New(), Kind: "entered", At: time.Now(), CredentialID: &d.scan(code).CredentialID}
	if got := flags(d.sync(entry)); got != "offline_other" {
		t.Errorf("unexpected flags: %s", got)
	}
}
