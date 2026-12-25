package tests

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type self struct {
	ID          uuid.UUID
	DisplayName string `json:"display_name"`
	Phone       *string
	Version     int
	Sharing     struct{ Listed, Phone, Email bool }
	Units       []struct {
		Code string `json:"unit_code"`
	}
	IdentityCheck *struct {
		DocumentType string `json:"document_type"`
	} `json:"identity_check"`
}

func TestResidentsKeepTheirOwnDetails(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	rita, id := h.participant("rita")
	get := func(c *client) self { return data[self](c.do("GET", "/me/resident", nil).want(200)) }
	if got := get(rita); got.ID != id || len(got.Units) != 1 || got.Units[0].Code != "R-rita" || got.Sharing.Listed || got.IdentityCheck != nil {
		t.Errorf("rita sees %+v", got)
	}
	rita.do("PATCH", "/me/resident", map[string]any{"phone": " +91 80 1234 ", "version": 1}).want(204)
	rita.do("PATCH", "/me/resident", map[string]any{"phone": nil, "version": 1}).wantCode(409, "STALE_VERSION")
	rita.do("PATCH", "/me/resident", map[string]any{"display_name": "Queen", "phone": nil, "version": 2}).want(400)
	if got := get(rita); *got.Phone != "+91 80 1234" || got.DisplayName != "rita" {
		t.Errorf("after the change: %+v", got)
	}
	h.admin.do("GET", "/me/resident", nil).wantCode(403, "FORBIDDEN")
	rita.do("GET", path("residents", id), nil).wantCode(403, "FORBIDDEN")

	check := func(c *client, body map[string]any) response {
		return c.do("POST", path("residents", id, "/identity-checks"), body)
	}
	check(rita, map[string]any{"document_type": "passport"}).wantCode(403, "FORBIDDEN")
	check(h.admin, map[string]any{"document_type": "library card"}).wantCode(422, "VALIDATION_FAILED")
	check(h.admin, map[string]any{"document_type": "passport", "number": "X123"}).want(400)
	check(h.admin, map[string]any{"document_type": "passport"}).want(201)
	if got := get(rita); got.IdentityCheck == nil || got.IdentityCheck.DocumentType != "passport" {
		t.Errorf("after the check: %+v", got)
	}

	// Someone who left is no longer a resident here.
	h.exec(`UPDATE property.household_members SET valid_until = $1`, day(0))
	if got := rita.do("GET", "/me/resident", nil); got.status == 200 {
		t.Errorf("someone who moved out still reads %s", got.body)
	}
}

type listed struct {
	DisplayName string `json:"display_name"`
	Units       string
	Phone       *string
	Email       *string
}

func TestNeighboursSeeOnlyWhatIsShared(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	rita, id := h.participant("rita")
	ned, _ := h.participant("ned")
	look := func(query string) []listed {
		return data[[]listed](ned.do("GET", h.at+"/directory"+query, nil).want(200))
	}
	share := func(c *client, name, phone, email bool) {
		c.do("PUT", "/me/resident/sharing", map[string]any{"listed": name, "phone": phone, "email": email}).want(204)
	}
	if got := look(""); len(got) != 0 {
		t.Errorf("before anybody agreed: %+v", got)
	}
	share(rita, false, true, true)
	if got := look(""); len(got) != 0 {
		t.Errorf("a phone number is shown without a name: %+v", got)
	}
	share(rita, true, false, false)
	if got := look(""); len(got) != 1 || got[0] != (listed{"rita", "R-rita", nil, nil}) {
		t.Errorf("only the name was shared: %+v", got)
	}
	share(rita, true, false, true)
	if got := look("?search=r-RI"); len(got) != 1 || got[0].Phone != nil || got[0].Email == nil {
		t.Errorf("name and email were shared: %+v", got)
	}
	if got := look("?search=home.test"); len(got) != 0 {
		t.Errorf("the search goes through email addresses: %+v", got)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM resident.consents WHERE resident_id = $1`, id); n != 2 {
		t.Errorf("%d consents were recorded, want 2", n)
	}
	h.admin.do("GET", h.at+"/directory", nil).wantCode(403, "FORBIDDEN")

	h.exec(`UPDATE property.household_members SET valid_until = $1 WHERE resident_id = $2`, day(0), id)
	if got := look(""); len(got) != 0 {
		t.Errorf("someone who moved out is still listed: %+v", got)
	}
	h.exec(`UPDATE property.household_members SET valid_until = NULL WHERE resident_id = $1`, id)
	h.admin.do("DELETE", path("residents", id, "/login"), nil).want(204)
	if got := look(""); len(got) != 0 {
		t.Errorf("someone without a login cannot withdraw, and is still listed: %+v", got)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM resident.consents WHERE withdrawn_at IS NULL`); n != 0 {
		t.Errorf("%d consents are open", n)
	}
}

func TestEmergencyContacts(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	rita, id := h.participant("rita")
	ned, _ := h.participant("ned")
	at := path("residents", id, "/emergency-contacts")
	contact := map[string]any{"name": "Sister", "relationship": "", "phone": "+91 98 1111 1111"}
	add := func(c *client) response { return c.do("POST", at, contact) }
	first := data[created](add(rita).want(201)).ID
	one := path("emergency-contacts", first)

	for _, c := range []*client{ned, h.staff("tara", "treasurer")} {
		for _, r := range []response{c.do("GET", at, nil), add(c), c.do("PATCH", one, map[string]any{}), c.do("DELETE", one, nil)} {
			if r.status != 404 && r.status != 403 {
				t.Errorf("got %d: %s", r.status, r.body)
			}
		}
	}
	ned.do("GET", at, nil).wantCode(404, "NOT_FOUND")
	ned.do("DELETE", one, nil).wantCode(404, "NOT_FOUND")

	change := map[string]any{"name": "Big sister", "relationship": "Sister", "phone": "1", "version": 1}
	rita.do("PATCH", one, change).want(204)
	rita.do("PATCH", one, change).wantCode(409, "STALE_VERSION")
	for range 4 {
		add(h.admin).want(201)
	}
	add(rita).wantCode(409, "TOO_MANY")
	rita.do("DELETE", one, nil).want(204)
	rita.do("DELETE", one, nil).wantCode(404, "NOT_FOUND")

	views := func() int {
		return scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE action = 'resident.emergency_contact.view' AND outcome = 'success'`)
	}
	if got := data[[]struct{ Name string }](rita.do("GET", at, nil).want(200)); len(got) != 4 || views() != 0 {
		t.Errorf("rita reads %+v, audited %d times", got, views())
	}
	h.staff("sam", "secretary").do("GET", at, nil).want(200)
	if views() != 1 {
		t.Error("nobody learns that the office looked")
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE metadata::text ~* 'sister|1111'`); n != 0 {
		t.Error("the audit trail holds the contact")
	}
}

type vehicleView struct {
	ID           uuid.UUID
	Registration *string
	CanRemove    bool `json:"can_remove"`
}

func TestVehicles(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	owner, ownerID := h.neighbour("olga")
	tenant, tenantID := h.neighbour("rita")
	partner, partnerID := h.neighbour("paul")
	unit, other := h.unit(h.tenant, h.society, "A-1"), h.unit(h.tenant, h.society, "A-2")
	h.owns(h.tenant, h.society, unit, ownerID, h.boss)
	occupancy, _ := h.lives(h.tenant, h.society, unit, tenantID, h.boss)
	h.exec(`INSERT INTO property.household_members (tenant_id, society_id, occupancy_id, resident_id, relationship, valid_from, created_by)
		VALUES ($1, $2, $3, $4, 'spouse', '2020-01-01', $5)`, h.tenant, h.society, occupancy, partnerID, h.boss.ID)
	olga, rita, paul := h.signIn(owner), h.signIn(tenant), h.signIn(partner)
	at := h.at + "/vehicles"
	add := func(c *client, resident, unit uuid.UUID, kind string, plate any) response {
		return c.do("POST", at, map[string]any{"resident_id": resident, "unit_id": unit, "kind": kind, "registration": plate})
	}
	list := func(c *client, query string) []vehicleView {
		return data[[]vehicleView](c.do("GET", at+query, nil).want(200))
	}

	car := data[created](add(rita, tenantID, unit, "car", "ka-01 ab 1234").want(201)).ID
	add(rita, tenantID, unit, "car", nil).wantCode(422, "VALIDATION_FAILED")
	add(rita, tenantID, unit, "car", " - ").wantCode(422, "VALIDATION_FAILED")
	add(rita, tenantID, other, "bicycle", nil).wantCode(422, "VALIDATION_FAILED")
	add(rita, partnerID, unit, "bicycle", nil).wantCode(404, "NOT_FOUND")
	add(olga, ownerID, unit, "car", "KA01AB1234").wantCode(422, "VALIDATION_FAILED")
	add(olga, ownerID, unit, "bicycle", nil).want(201)

	if got := list(paul, ""); len(got) != 2 || got[1].ID != car || *got[1].Registration != "KA01AB1234" || got[1].CanRemove {
		t.Errorf("the household sees %+v", got)
	}
	if got := list(olga, ""); len(got) != 1 || got[0].ID == car {
		t.Errorf("an owner who let the unit sees %+v", got)
	}
	for query, want := range map[string]int{"": 2, "?search=b12": 1, "?search=KA-01": 1, "?search=a-1": 2, "?search=a-2": 0, "?unit_id=" + other.String(): 0} {
		if got := list(h.admin, query); len(got) != want {
			t.Errorf("%q finds %d, want %d", query, len(got), want)
		}
	}
	h.staff("tara", "treasurer").do("GET", at, nil).wantCode(403, "FORBIDDEN")
	paul.do("DELETE", path("vehicles", car), nil).wantCode(404, "NOT_FOUND")

	// The plate is free as soon as its person has left.
	h.exec(`UPDATE property.household_members SET valid_until = $1 WHERE resident_id = $2`, day(0), tenantID)
	if got := list(h.admin, ""); len(got) != 1 {
		t.Errorf("after moving out: %+v", got)
	}
	again := data[created](add(paul, partnerID, unit, "car", "KA01AB1234").want(201)).ID
	paul.do("DELETE", path("vehicles", again), nil).want(204)
	paul.do("DELETE", path("vehicles", again), nil).wantCode(404, "NOT_FOUND")
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE metadata::text ILIKE '%AB1234%'`); n != 0 {
		t.Error("the audit trail holds the plate")
	}
}

type requestView struct {
	Status string
	People []struct {
		ID         uuid.UUID
		ResidentID *uuid.UUID `json:"resident_id"`
		Email      *string
		Phone      *string
	}
	CanWithdraw bool `json:"can_withdraw"`
	CanDecide   bool `json:"can_decide"`
}

func TestMoveRequests(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	owner, ownerID := h.neighbour("olga")
	unit, foreign := h.unit(h.tenant, h.society, "A-1"), h.unit(h.tenant, h.society, "A-2")
	h.owns(h.tenant, h.society, unit, ownerID, h.boss)
	olga := h.signIn(owner)
	known := h.resident(h.tenant, h.society, "Bela", nil)
	ask := func(c *client, unit uuid.UUID, body map[string]any) response {
		return c.do("POST", path("units", unit, "/move-requests"), body)
	}
	get := func(c *client, id uuid.UUID) requestView {
		return data[requestView](c.do("GET", path("move-requests", id), nil).want(200))
	}
	newcomer := func(name, relationship string) map[string]any {
		return map[string]any{"display_name": name, "email": strings.ToLower(name) + "@new.test", "phone": "+91 98 2222 2222", "relationship": relationship}
	}
	moveIn := func(people ...map[string]any) map[string]any {
		return map[string]any{"kind": "move_in", "planned_on": day(0), "occupancy_type": "rented", "people": people}
	}

	ask(olga, foreign, moveIn(newcomer("Anil", "primary"))).wantCode(404, "NOT_FOUND")
	ask(h.admin, unit, moveIn(newcomer("Anil", "primary"))).wantCode(403, "FORBIDDEN")
	ask(olga, unit, moveIn(newcomer("Anil", "child"))).wantCode(422, "VALIDATION_FAILED")
	ask(olga, unit, map[string]any{"kind": "join", "planned_on": day(0), "people": []any{newcomer("Anil", "child")}}).wantCode(422, "VALIDATION_FAILED")
	ask(olga, unit, map[string]any{"kind": "move_out", "planned_on": day(0)}).wantCode(409, "VACANT")
	id := data[created](ask(olga, unit, moveIn(newcomer("Anil", "primary"), newcomer("Bela", "spouse"))).want(201)).ID
	ask(olga, unit, moveIn(newcomer("Carl", "primary"))).wantCode(409, "ALREADY_WAITING")
	h.work()
	if got := titles(inbox(h.admin)); !slices.Equal(got, []string{"Waiting for your decision: Move-in, A-1"}) {
		t.Errorf("the office was told %v", got)
	}

	at := path("move-requests", id)
	stranger, _ := h.participant("ned")
	stranger.do("GET", at, nil).wantCode(404, "NOT_FOUND")
	stranger.do("POST", at+"/withdraw", nil).wantCode(404, "NOT_FOUND")
	olga.do("POST", at+"/approve", map[string]any{"matches": []any{}}).wantCode(403, "FORBIDDEN")
	if got := data[[]created](stranger.do("GET", h.at+"/move-requests", nil).want(200)); len(got) != 0 {
		t.Errorf("a stranger sees %v", got)
	}
	if got := data[[]created](olga.do("GET", h.at+"/move-requests", nil).want(200)); len(got) != 1 {
		t.Errorf("the owner sees %v", got)
	}
	if got := get(olga, id); !got.CanWithdraw || got.CanDecide || len(got.People) != 2 || got.People[1].Email == nil {
		t.Errorf("the owner reads %+v", got)
	}

	seen := get(h.admin, id)
	if seen.CanWithdraw || !seen.CanDecide {
		t.Errorf("the office reads %+v", seen)
	}
	approve := func(person, resident uuid.UUID) response {
		return h.admin.do("POST", at+"/approve", map[string]any{"matches": []any{map[string]any{"person_id": person, "resident_id": resident}}})
	}
	approve(uuid.New(), known).wantCode(422, "VALIDATION_FAILED")
	approve(seen.People[1].ID, uuid.New()).want(422)
	if got := get(h.admin, id); got.Status != "pending" || got.People[1].Email == nil {
		t.Errorf("a refused approval left %+v", got)
	}
	approve(seen.People[1].ID, known).want(204)
	approve(seen.People[1].ID, known).wantCode(409, "NOT_WAITING")
	if got := get(olga, id); got.Status != "approved" || got.People[0].Email != nil || got.People[1].Phone != nil {
		t.Errorf("after the approval: %+v", got)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM resident.residents WHERE display_name IN ('Anil', 'Bela')`); n != 2 {
		t.Errorf("%d entries on the register, want 2", n)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM property.household_members`); n != 3 {
		t.Errorf("%d people live here, want Anil, Bela and Ned", n)
	}
	h.work()
	if got := inbox(olga); len(got) != 1 || got[0].Title != "Approved: Move-in, A-1" || got[0].Path != "/requests/"+id.String() {
		t.Errorf("the owner was told %+v", got)
	}

	// From here the tenant asks.
	h.exec(`UPDATE resident.residents SET user_id = $1 WHERE id = $2`, h.person("bela").ID, known)
	bela := h.signIn(person{Email: "bela@example.com"})
	ask(bela, unit, moveIn(newcomer("Eve", "primary"))).wantCode(422, "VALIDATION_FAILED")
	join := data[created](ask(bela, unit, map[string]any{"kind": "join", "planned_on": day(0), "people": []any{newcomer("Dev", "child")}}).want(201)).ID
	h.admin.do("POST", path("move-requests", join, "/reject"), map[string]any{"reason": " "}).wantCode(422, "VALIDATION_FAILED")
	h.admin.do("POST", path("move-requests", join, "/reject"), map[string]any{"reason": "Who is this?"}).want(204)
	if got := get(bela, join); got.Status != "rejected" || got.People[0].Email != nil {
		t.Errorf("after the rejection: %+v", got)
	}
	join = data[created](ask(bela, unit, map[string]any{"kind": "join", "planned_on": day(0), "people": []any{newcomer("Dev", "child")}}).want(201)).ID
	h.admin.do("POST", path("move-requests", join, "/approve"), map[string]any{"matches": []any{}}).want(204)

	member := scalar[uuid.UUID](h.env, `SELECT m.id FROM property.household_members m JOIN resident.residents r ON r.id = m.resident_id WHERE r.display_name = 'Dev'`)
	ask(bela, unit, map[string]any{"kind": "leave", "planned_on": day(5), "household_member_id": uuid.New()}).wantCode(422, "VALIDATION_FAILED")
	leave := data[created](ask(bela, unit, map[string]any{"kind": "leave", "planned_on": day(5), "household_member_id": member}).want(201)).ID
	bela.do("POST", path("move-requests", leave, "/withdraw"), nil).want(204)
	bela.do("POST", path("move-requests", leave, "/withdraw"), nil).wantCode(409, "NOT_WAITING")
	leave = data[created](ask(bela, unit, map[string]any{"kind": "leave", "planned_on": day(5), "household_member_id": member}).want(201)).ID
	h.admin.do("POST", path("move-requests", leave, "/approve"), map[string]any{"matches": []any{}}).want(204)
	if got := scalar[string](h.env, `SELECT valid_until::text FROM property.household_members WHERE id = $1`, member); got != day(5) {
		t.Errorf("Dev leaves on %s", got)
	}

	out := data[created](ask(bela, unit, map[string]any{"kind": "move_out", "planned_on": day(0)}).want(201)).ID
	h.admin.do("POST", path("move-requests", out, "/approve"), map[string]any{"matches": []any{}}).want(204)
	if n := scalar[int](h.env, `SELECT count(*) FROM property.current_links WHERE unit_id = $1 AND relation = 'occupant'`, unit); n != 0 {
		t.Errorf("%d people still live here", n)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE action LIKE 'property.move_request.%' AND metadata::text ~* 'anil|dev|2222|new.test'`); n != 0 {
		t.Error("the audit trail holds personal details")
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM integrations.outbox_events WHERE payload::text ~* 'anil|2222|new.test'`); n != 0 {
		t.Error("an event holds personal details")
	}
}

func TestRepeatedMoveRequestCountsOnce(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	rita, _ := h.participant("rita")
	unit := scalar[uuid.UUID](h.env, `SELECT id FROM property.units`)
	rita.header.Set("Idempotency-Key", "one")
	ask := func() uuid.UUID {
		return data[created](rita.do("POST", path("units", unit, "/move-requests"), map[string]any{
			"kind": "join", "planned_on": day(1), "people": []any{map[string]any{"display_name": "Dev", "relationship": "child"}},
		}).want(201)).ID
	}
	if first, second := ask(), ask(); first != second {
		t.Error("the same request was made twice")
	}
}
