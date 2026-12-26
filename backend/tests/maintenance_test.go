package tests

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// house is a society with two teams, a supervisor and a technician in the first, and two homes.
type house struct {
	*env
	tenant, society, unit  uuid.UUID
	plumbing, electrical   uuid.UUID
	water, light           uuid.UUID
	manager, boss, sparks  *client
	tom, ute               *client
	rita, neighbour        *client
	bossPerson, tomPerson  person
	utePerson, ritaPerson  person
	ritaRecord, ritaMember uuid.UUID
}

func newHouse(t *testing.T) *house {
	t.Helper()
	e := newEnv(t)
	h := &house{env: e, tenant: e.tenant("acme")}
	h.society = e.society(h.tenant, "lake")
	team := func(name, kind string) (uuid.UUID, uuid.UUID) {
		d := scalar[uuid.UUID](e, `INSERT INTO organization.departments (tenant_id, society_id, name) VALUES ($1, $2, $3) RETURNING id`, h.tenant, h.society, name)
		return d, scalar[uuid.UUID](e, `INSERT INTO maintenance.categories (tenant_id, society_id, name, department_id) VALUES ($1, $2, $3, $4) RETURNING id`, h.tenant, h.society, kind, d)
	}
	// Most tests say themselves who does the work.
	h.autoAssign(false)
	h.plumbing, h.water = team("Plumbing", "Water")
	h.electrical, h.light = team("Electrical", "Light")
	staff := func(name, role string, team uuid.UUID) (person, *client) {
		p := e.societyPerson(name, h.tenant, h.society)
		e.role(p, role, "department", &h.tenant, &h.society, &team)
		return p, e.signIn(p)
	}
	h.manager = e.signIn(e.societyPerson("mira", h.tenant, h.society, "maintenance_manager"))
	h.bossPerson, h.boss = staff("bala", "maintenance_supervisor", h.plumbing)
	_, h.sparks = staff("esha", "maintenance_supervisor", h.electrical)
	h.tomPerson, h.tom = staff("tom", "technician", h.plumbing)
	h.utePerson, h.ute = staff("ute", "technician", h.plumbing)
	lives := func(name, code string) (person, uuid.UUID, uuid.UUID, uuid.UUID, *client) {
		p := e.person(name)
		record, unit := e.resident(h.tenant, h.society, name, &p), e.unit(h.tenant, h.society, code)
		_, member := e.lives(h.tenant, h.society, unit, record, p)
		return p, record, unit, member, e.signIn(p)
	}
	h.ritaPerson, h.ritaRecord, h.unit, h.ritaMember, h.rita = lives("rita", "A-101")
	_, _, _, _, h.neighbour = lives("nila", "A-102")
	return h
}

func (h *house) autoAssign(on bool) {
	h.exec(`INSERT INTO maintenance.settings (tenant_id, society_id, weekdays, from_minute, until_minute, auto_assign) VALUES ($1, $2, '{1,2,3,4,5,6}', 540, 1080, $3)
		ON CONFLICT (society_id) DO UPDATE SET auto_assign = EXCLUDED.auto_assign`, h.tenant, h.society, on)
}

func (h *house) in(what string) string { return "/societies/" + h.society.String() + "/" + what }

func on(ticket uuid.UUID, what string) string { return "/tickets/" + ticket.String() + "/" + what }

var tap = object{"priority": "normal", "title": "Kitchen tap", "description": "It drips all night."}

// ask makes a request, about Rita's home unless told otherwise.
func (h *house) ask(c *client, more ...object) uuid.UUID {
	h.t.Helper()
	body := with(tap, append([]object{{"category_id": h.water, "unit_id": h.unit}}, more...)...)
	return data[created](c.do("POST", h.in("tickets"), body).want(201)).ID
}

// shared makes a request of the staff about a shared place.
func (h *house) shared(more ...object) uuid.UUID {
	h.t.Helper()
	return h.ask(h.manager, append([]object{{"unit_id": nil, "place": "Garden"}}, more...)...)
}

// reach takes a request to a state, with Tom doing the work.
func (h *house) reach(ticket uuid.UUID, state string) uuid.UUID {
	h.t.Helper()
	for _, step := range []struct {
		state string
		take  func()
	}{
		{"assigned", func() { h.boss.do("POST", on(ticket, "assign"), object{"user_id": h.tomPerson.ID}).want(204) }},
		{"started", func() { h.tom.do("POST", on(ticket, "start"), nil).want(204) }},
		{"done", func() { h.tom.do("POST", on(ticket, "complete"), object{"text": "New washer."}).want(204) }},
	} {
		if state == "open" {
			break
		}
		step.take()
		if step.state == state {
			break
		}
	}
	return ticket
}

type ticketView struct {
	Number       int
	Kind, Status string
	Contact      *string
	AssigneeID   *uuid.UUID `json:"assignee_id"`
	ReplyDueAt   *time.Time `json:"reply_due_at"`
	RepliedAt    *time.Time `json:"replied_at"`
	ResolveDueAt time.Time  `json:"resolve_due_at"`
	ClosesAt     *time.Time `json:"closes_at"`
	Late, Yours  bool
	Rating       *int
	Updates      []struct {
		Kind      string
		ActorName *string `json:"actor_name"`
		Text      *string
	}
	Work *struct {
		Tasks []struct {
			ID     uuid.UUID
			Result *string
		}
		Logs  []struct{ Minutes int }
		Parts []struct{ Quantity float64 }
	}
	Actions []string
}

func (h *house) show(c *client, ticket uuid.UUID) ticketView {
	h.t.Helper()
	return data[ticketView](c.do("GET", "/tickets/"+ticket.String(), nil).want(200))
}

func (h *house) told(p person) []string {
	h.t.Helper()
	h.work()
	return allTitles(h.env, p)
}

func allTitles(e *env, p person) []string {
	e.t.Helper()
	return strings.Split(scalar[string](e, `SELECT COALESCE(string_agg(title, '|' ORDER BY created_at, id), '') FROM communications.notifications WHERE user_id = $1`, p.ID), "|")
}

func wantTitle(t *testing.T, titles []string, part string) {
	t.Helper()
	if !slices.ContainsFunc(titles, func(s string) bool { return strings.Contains(s, part) }) {
		t.Errorf("nobody said %q, only %q", part, titles)
	}
}

func ids(r response) []uuid.UUID {
	out := []uuid.UUID{}
	for _, x := range data[[]created](r) {
		out = append(out, x.ID)
	}
	return out
}

func TestRequestFromStartToEnd(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	id := h.ask(h.rita, object{"contact": "98450 00000"})
	wantTitle(t, h.told(h.bossPerson), "New maintenance request 1")

	got := h.show(h.rita, id)
	if got.Status != "open" || !got.Yours || got.Work != nil || got.Number != 1 || got.RepliedAt != nil {
		t.Errorf("Rita sees %+v", got)
	}
	if want := []string{"cancel", "comment"}; !slices.Equal(got.Actions, want) {
		t.Errorf("Rita may %v, want %v", got.Actions, want)
	}
	h.boss.do("POST", on(id, "comments"), object{"text": "Third time this year.", "internal": true}).want(204)
	if h.show(h.boss, id).RepliedAt != nil {
		t.Error("a note that Rita cannot see counts as a reply")
	}
	h.boss.do("POST", on(id, "comments"), object{"text": "Tom comes today."}).want(204)
	if h.show(h.boss, id).RepliedAt == nil {
		t.Error("a comment does not count as a reply")
	}
	h.reach(id, "assigned")
	wantTitle(t, h.told(h.tomPerson), "You have new work: maintenance request 1")
	wantTitle(t, h.told(h.ritaPerson), "Someone will take care of your maintenance request 1")
	if got := h.show(h.tom, id); got.Contact == nil || got.Work == nil {
		t.Errorf("Tom sees %+v", got)
	}

	task := data[created](h.tom.do("POST", on(id, "tasks"), object{"title": "Check the pressure"}).want(201)).ID
	h.tom.do("PATCH", "/ticket-tasks/"+task.String(), object{"result": "ok"}).wantCode(409, "NOT_NOW")
	h.tom.do("POST", on(id, "start"), nil).want(204)
	h.tom.do("POST", on(id, "work-logs"), object{"minutes": 40}).want(201)
	h.tom.do("POST", on(id, "complete"), object{"text": "New washer."}).wantCode(409, "CHECKLIST_OPEN")
	h.tom.do("PATCH", "/ticket-tasks/"+task.String(), object{"result": "problem"}).want(422)
	h.tom.do("PATCH", "/ticket-tasks/"+task.String(), object{"result": "problem", "note": "Too high."}).want(204)
	h.tom.do("POST", on(id, "complete"), object{"text": " "}).want(422)
	h.tom.do("POST", on(id, "complete"), object{"text": "New washer."}).want(204)
	wantTitle(t, h.told(h.ritaPerson), "Your maintenance request 1 is done. Is it solved?")
	wantTitle(t, h.told(h.bossPerson), "Maintenance request 1 found something wrong")

	// Only the household says that it is solved.
	h.tom.do("POST", on(id, "close"), object{}).want(403)
	h.boss.do("POST", on(id, "close"), object{}).wantCode(409, "RESIDENT_CONFIRMS")
	h.rita.do("POST", on(id, "reopen"), object{"text": "It drips again."}).want(204)
	got = h.show(h.tom, id)
	if got.Status != "assigned" || got.AssigneeID == nil || *got.AssigneeID != h.tomPerson.ID || len(got.Work.Tasks) != 1 {
		t.Errorf("after reopening: %+v", got)
	}
	h.tom.do("POST", on(id, "start"), nil).want(204)
	h.tom.do("POST", on(id, "complete"), object{"text": "New tap."}).want(204)
	h.rita.do("POST", on(id, "close"), object{"rating": 6}).want(422)
	h.rita.do("POST", on(id, "close"), object{"rating": 4, "text": "Thank you"}).want(204)
	got = h.show(h.tom, id)
	if got.Status != "closed" || *got.Rating != 4 || got.Contact != nil {
		t.Errorf("after closing: %+v", got)
	}

	// Rita's own copy leaves out the note and the work, and everything is in order.
	kinds := []string{}
	for _, u := range h.show(h.rita, id).Updates {
		kinds = append(kinds, u.Kind)
	}
	if got := strings.Join(kinds, " "); got != "comment assigned started done reopened started done closed" {
		t.Errorf("Rita's history: %s", got)
	}
	actions := scalar[string](h.env, `SELECT string_agg(action, ' ' ORDER BY occurred_at) FROM audit.audit_events WHERE resource_id = $1 AND actor_user_id IS NOT NULL`, id)
	for _, step := range []string{"create", "comment", "assign", "start", "check_task", "complete", "reopen", "close"} {
		if !strings.Contains(actions, "maintenance.ticket."+step) {
			t.Errorf("no audit event for %s: %s", step, actions)
		}
	}
	if meta := scalar[string](h.env, `SELECT string_agg(metadata::text, '') FROM audit.audit_events WHERE resource_id = $1`, id); strings.Contains(meta, "drips") || strings.Contains(meta, "98450") {
		t.Errorf("the audit trail repeats what was written: %s", meta)
	}

	h.exec(`UPDATE maintenance.tickets SET ended_at = now() - interval '8 days', done_at = now() - interval '9 days' WHERE id = $1`, id)
	h.rita.do("POST", on(id, "reopen"), object{"text": "Again."}).wantCode(409, "TOO_LATE")
}

// TestRequestStates tries every step in every state. Anything that is not listed here must be refused.
func TestRequestStates(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	steps := []struct {
		name, method, path string
		body               any
		by                 *client
		from               string
	}{
		{"assign", "POST", "assign", object{"user_id": h.utePerson.ID}, h.boss, "open assigned started"},
		{"change", "PATCH", "", object{"priority": "urgent"}, h.boss, "open assigned started"},
		{"start", "POST", "start", nil, h.tom, "assigned"},
		{"complete", "POST", "complete", object{"text": "Done."}, h.tom, "started"},
		{"close", "POST", "close", object{}, h.rita, "done"},
		{"reopen", "POST", "reopen", object{"text": "No."}, h.rita, "done closed"},
		{"cancel by the household", "POST", "cancel", object{"text": "No need."}, h.rita, "open assigned"},
		{"cancel by the team", "POST", "cancel", object{"text": "Not ours."}, h.boss, "open assigned started"},
		{"comment", "POST", "comments", object{"text": "Hello."}, h.rita, "open assigned started done"},
		{"task", "POST", "tasks", object{"title": "Look"}, h.boss, "open assigned started"},
		{"log", "POST", "work-logs", object{"minutes": 5}, h.tom, "started done"},
	}
	for _, state := range []string{"open", "assigned", "started", "done", "closed", "cancelled"} {
		for _, s := range steps {
			if state == "open" && s.by == h.tom {
				continue // Not his yet.
			}
			id := h.ask(h.rita)
			switch state {
			case "closed":
				h.reach(id, "done")
				h.rita.do("POST", on(id, "close"), object{}).want(204)
			case "cancelled":
				h.reach(id, "assigned")
				h.rita.do("POST", on(id, "cancel"), object{"text": "No need."}).want(204)
			default:
				h.reach(id, state)
			}
			allowed := slices.Contains(strings.Fields(s.from), state)
			if offered := slices.Contains(h.show(s.by, id).Actions, strings.Fields(s.name)[0]); s.name != "task" && offered != allowed {
				t.Errorf("%s while %s: offered is %v", s.name, state, offered)
			}
			got := s.by.do(s.method, strings.TrimSuffix(on(id, s.path), "/"), s.body)
			if allowed && got.status >= 300 {
				t.Errorf("%s while %s: got %d: %s", s.name, state, got.status, got.body)
			}
			if !allowed && got.status != 409 {
				t.Errorf("%s while %s: got %d, want a conflict: %s", s.name, state, got.status, got.body)
			}
			if now := scalar[string](h.env, `SELECT status FROM maintenance.tickets WHERE id = $1`, id); !allowed && now != state {
				t.Errorf("%s while %s was refused, but it is now %s", s.name, state, now)
			}
		}
	}
}

func TestWhoSeesARequest(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	id := h.reach(h.ask(h.rita), "assigned")
	path := "/tickets/" + id.String()
	for name, c := range map[string]*client{"a neighbour": h.neighbour, "another technician": h.ute, "another team": h.sparks} {
		c.do("GET", path, nil).want(404)
		c.do("GET", path+"/photos", nil).want(404)
		c.do("POST", path+"/comments", object{"text": "Hi"}).want(404)
		for _, list := range []string{"tickets", "work"} {
			if got := ids(c.do("GET", h.in(list), nil).want(200)); len(got) != 0 {
				t.Errorf("%s sees %v in %s", name, got, list)
			}
		}
	}
	h.neighbour.do("POST", path+"/cancel", object{"text": "x"}).want(404)
	h.ute.do("POST", path+"/start", nil).want(404)
	h.sparks.do("POST", path+"/assign", object{"user_id": h.utePerson.ID}).want(404)

	// Tom may work on it, and nothing else.
	h.tom.do("POST", path+"/assign", object{"user_id": h.utePerson.ID}).want(403)
	h.tom.do("PATCH", path, object{"priority": "urgent"}).want(403)
	h.tom.do("POST", path+"/cancel", object{"text": "x"}).want(403)
	h.rita.do("POST", path+"/start", nil).want(403)
	h.rita.do("POST", path+"/comments", object{"text": "x", "internal": true}).want(403)
	h.rita.do("GET", path+"/workers", nil).want(403)
	for _, c := range []*client{h.tom, h.boss, h.manager} {
		if got := ids(c.do("GET", h.in("work"), nil).want(200)); !slices.Equal(got, []uuid.UUID{id}) {
			t.Errorf("work: %v", got)
		}
	}
	if got := ids(h.rita.do("GET", h.in("work"), nil).want(200)); len(got) != 0 {
		t.Error("Rita has work to do")
	}

	// Only the people of the team can get it, and the manager of all teams.
	if got := string(h.boss.do("GET", path+"/workers", nil).want(200).body); strings.Count(got, `"id"`) != 4 || strings.Contains(got, "esha") {
		t.Errorf("workers: %s", got)
	}
	h.boss.do("POST", path+"/assign", object{"user_id": h.ritaPerson.ID}).want(422)
	// Once it goes to someone else, Tom no longer sees it.
	h.boss.do("POST", path+"/assign", object{"user_id": h.utePerson.ID}).want(204)
	h.tom.do("GET", path, nil).want(404)

	// Another kind of request takes it to the other team, which starts afresh.
	h.boss.do("PATCH", path, object{"category_id": h.light}).want(204)
	h.boss.do("GET", path, nil).want(404)
	h.ute.do("GET", path, nil).want(404)
	if got := h.show(h.sparks, id); got.Status != "open" || got.AssigneeID != nil {
		t.Errorf("after moving: %+v", got)
	}

	// Whoever moves in later sees nothing of it, and Rita no longer does either.
	h.exec(`UPDATE property.household_members SET valid_until = current_date - 1 WHERE id = $1`, h.ritaMember)
	h.exec(`UPDATE property.occupancies SET valid_until = current_date - 1 WHERE unit_id = $1`, h.unit)
	next := h.person("omar")
	occupancy := scalar[uuid.UUID](h.env, `INSERT INTO property.occupancies (tenant_id, society_id, unit_id, occupancy_type, valid_from, created_by)
		VALUES ($1, $2, $3, 'rented', current_date, $4) RETURNING id`, h.tenant, h.society, h.unit, next.ID)
	h.exec(`INSERT INTO property.household_members (tenant_id, society_id, occupancy_id, resident_id, relationship, valid_from, created_by)
		VALUES ($1, $2, $3, $4, 'primary', current_date, $5)`, h.tenant, h.society, occupancy, h.resident(h.tenant, h.society, "omar", &next), next.ID)
	omar := h.signIn(next)
	omar.do("GET", path, nil).want(404)
	if got := ids(omar.do("GET", h.in("tickets"), nil).want(200)); len(got) != 0 {
		t.Errorf("Omar sees %v", got)
	}
}

func TestAskingForMaintenance(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	other := h.unit
	try := func(c *client, more ...object) response {
		return c.do("POST", h.in("tickets"), with(with(tap, object{"category_id": h.water, "unit_id": h.unit}), more...))
	}
	h.neighbourTries(try, other)
	try(h.rita, object{"unit_id": nil}).want(422)
	try(h.rita, object{"category_id": uuid.New()}).want(422)
	try(h.rita, object{"priority": "whenever"}).want(422)
	try(h.rita, object{"title": ""}).want(422)
	try(h.rita, object{"checklist": []string{"Look"}}).want(422)
	try(h.tom).want(403)
	// A supervisor writes down what comes to their own team only.
	try(h.boss, object{"unit_id": nil, "place": "Garden", "category_id": h.light}).want(422)

	// Staff can ask for a household, which then confirms the result.
	id := h.reach(h.ask(h.manager), "done")
	if got := h.show(h.rita, id); !got.Yours || !slices.Contains(got.Actions, "close") {
		t.Errorf("Rita sees %+v", got)
	}
	// A resident's request about a shared place is their own, not the household's.
	shared := h.ask(h.neighbour, object{"unit_id": nil, "place": "Garden"})
	if got := h.show(h.neighbour, shared); !got.Yours {
		t.Errorf("%+v", got)
	}
	h.rita.do("GET", "/tickets/"+shared.String(), nil).want(404)

	// Pressing the button twice asks once.
	h.rita.header.Set("Idempotency-Key", "same")
	if first, second := h.ask(h.rita), h.ask(h.rita); first != second {
		t.Error("two requests were made")
	}
	h.rita.header.Del("Idempotency-Key")
}

func (h *house) neighbourTries(try func(*client, ...object) response, unit uuid.UUID) {
	h.t.Helper()
	try(h.neighbour, object{"unit_id": unit}).want(422)
	try(h.neighbour, object{"unit_id": uuid.New()}).want(422)
}

// TestOwnWork checks that nobody confirms their own work.
func TestOwnWork(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	id := h.shared()
	h.boss.do("POST", on(id, "assign"), object{"user_id": h.bossPerson.ID}).want(204)
	h.boss.do("POST", on(id, "start"), nil).want(204)
	h.boss.do("POST", on(id, "complete"), object{"text": "Done."}).want(204)
	h.boss.do("POST", on(id, "close"), object{}).wantCode(409, "OWN_WORK")
	h.manager.do("POST", on(id, "close"), object{}).want(204)
}

// TestOneStartsTheWork lets several copies of a request arrive at once.
func TestOneStartsTheWork(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	id := h.reach(h.ask(h.rita), "assigned")
	var wg sync.WaitGroup
	got := make([]int, 6)
	for i := range got {
		wg.Go(func() { got[i] = h.tom.do("POST", on(id, "start"), nil).status })
	}
	wg.Wait()
	slices.Sort(got)
	if !slices.Equal(got, []int{204, 409, 409, 409, 409, 409}) {
		t.Errorf("got %v", got)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM maintenance.ticket_updates WHERE ticket_id = $1 AND kind = 'started'`, id); n != 1 {
		t.Errorf("it started %d times", n)
	}
}

func TestDeadlinesOfARequest(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	id := h.ask(h.rita, object{"priority": "emergency"})
	got := h.show(h.boss, id)
	created := scalar[time.Time](h.env, `SELECT counts_from FROM maintenance.tickets WHERE id = $1`, id)
	if !got.ReplyDueAt.Equal(created.Add(time.Hour)) || !got.ResolveDueAt.Equal(created.Add(4*time.Hour)) {
		t.Errorf("an emergency is due at %v and %v", got.ReplyDueAt, got.ResolveDueAt)
	}
	if soon := scalar[time.Time](h.env, `SELECT available_at FROM integrations.outbox_events WHERE aggregate_id = $1 AND payload ->> 'kind' = 'reply_soon'`, id); !soon.Equal(created.Add(45 * time.Minute)) {
		t.Errorf("the reminder comes at %v", soon)
	}
	// Another priority counts from the same time.
	h.boss.do("PATCH", "/tickets/"+id.String(), object{"priority": "normal"}).want(204)
	if later := h.show(h.boss, id); !later.ResolveDueAt.After(got.ResolveDueAt.Add(24 * time.Hour)) {
		t.Errorf("a normal request is due at %v", later.ResolveDueAt)
	}

	// As if the time had come. What the emergency had scheduled no longer matters.
	h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE aggregate_id = $1 AND payload ->> 'kind' LIKE '%soon'`, id)
	titles := h.told(h.bossPerson)
	wantTitle(t, titles, "Maintenance request 1 needs a first reply soon")
	if n := scalar[int](h.env, `SELECT count(*) FROM maintenance.sla_events WHERE ticket_id = $1`, id); n != 2 {
		t.Errorf("%d reminders, want 2", n)
	}
	past := `UPDATE maintenance.tickets SET %s = date_trunc('second', now()) - interval '1 minute' WHERE id = $1`
	event := `UPDATE integrations.outbox_events e SET available_at = now(), payload = jsonb_set(payload, '{due_at}', to_jsonb(t.%s)) FROM maintenance.tickets t
		WHERE t.id = $1 AND e.aggregate_id = t.id AND e.processed_at IS NULL AND e.payload ->> 'kind' = '%s'`
	pass := func(column, kind string) {
		h.exec(strings.Replace(past, "%s", column, 1), id)
		h.exec(strings.Replace(strings.Replace(event, "%s", column, 1), "%s", kind, 1), id)
	}
	pass("reply_due_at", "reply_missed")
	manager := person{ID: scalar[uuid.UUID](h.env, `SELECT id FROM identity.users WHERE display_name = 'mira'`)}
	wantTitle(t, h.told(h.bossPerson), "Nobody has replied to maintenance request 1 in time")
	if titles := h.told(manager); strings.Contains(strings.Join(titles, "|"), "in time") {
		t.Errorf("the manager heard of it before their turn: %v", titles)
	}
	h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE aggregate_id = $1 AND payload ->> 'kind' = 'reply_manager' AND processed_at IS NULL`, id)
	wantTitle(t, h.told(manager), "Still nobody has replied to maintenance request 1")
	if !h.show(h.boss, id).Late {
		t.Error("it is not shown as late")
	}

	// Work that is finished in time is never overdue.
	h.reach(id, "done")
	before := len(h.told(h.bossPerson))
	pass("resolve_due_at", "resolve_missed")
	if after := h.told(h.bossPerson); len(after) != before {
		t.Errorf("told about finished work: %v", after)
	}
	if h.show(h.boss, id).Late {
		t.Error("finished work is shown as late")
	}
}

func TestMaintenanceSettings(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	h.exec(`DELETE FROM maintenance.settings`)
	h.boss.do("GET", h.in("maintenance-settings"), nil).want(403)
	type target struct {
		Amount int    `json:"amount"`
		Unit   string `json:"unit"`
	}
	type policy struct {
		Priority       string `json:"priority"`
		AroundTheClock bool   `json:"around_the_clock"`
		Reply          target `json:"reply"`
		Resolve        target `json:"resolve"`
		Manager        target `json:"manager"`
		Committee      target `json:"committee"`
	}
	type settings struct {
		Weekdays    []int    `json:"weekdays"`
		FromMinute  int      `json:"from_minute"`
		UntilMinute int      `json:"until_minute"`
		Holidays    []object `json:"holidays"`
		Policies    []policy `json:"policies"`
		AutoAssign  bool     `json:"auto_assign"`
		Version     int      `json:"version"`
	}
	get := func() settings {
		return data[settings](h.manager.do("GET", h.in("maintenance-settings"), nil).want(200))
	}
	was := get()
	if was.Version != 0 || !was.AutoAssign || len(was.Policies) != 3 || was.Policies[0] != (policy{"emergency", true, target{1, "hours"}, target{4, "hours"}, target{1, "hours"}, target{4, "hours"}}) {
		t.Fatalf("got %+v", was)
	}
	set := func(change func(*settings)) response {
		s := get()
		change(&s)
		return h.manager.do("PUT", h.in("maintenance-settings"), s)
	}
	set(func(s *settings) { s.Weekdays = []int{} }).want(422)
	set(func(s *settings) { s.UntilMinute = s.FromMinute }).want(422)
	set(func(s *settings) { s.Policies = s.Policies[:2] }).want(422)
	set(func(s *settings) { s.Policies[1].Resolve = target{1, "hours"} }).want(422)
	set(func(s *settings) { s.Policies[0].Committee = target{30, "minutes"} }).want(422)
	set(func(s *settings) {
		s.Holidays = []object{{"day": "2027-01-26", "name": "Republic Day"}, {"day": "2027-01-26", "name": "Again"}}
	}).want(422)
	earlier := h.ask(h.rita)
	promised := h.show(h.boss, earlier).ResolveDueAt
	set(func(s *settings) {
		s.Holidays = []object{{"day": "2027-01-26", "name": "Republic Day"}}
		s.Policies[2] = policy{"normal", true, target{2, "hours"}, target{2, "days"}, target{1, "days"}, target{2, "days"}}
	}).want(204)
	h.manager.do("PUT", h.in("maintenance-settings"), was).wantCode(409, "STALE_VERSION")
	id := h.ask(h.rita)
	if got := h.show(h.boss, id); got.ResolveDueAt.Sub(*got.ReplyDueAt) != 46*time.Hour {
		t.Errorf("the new times do not count: %+v", got)
	}
	if got := h.show(h.boss, earlier); !got.ResolveDueAt.Equal(promised) {
		t.Errorf("a request that was open has another deadline: %+v", got)
	}
}

func TestClosesWithoutAnAnswer(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	id := h.reach(h.ask(h.rita), "done")
	done := scalar[time.Time](h.env, `SELECT done_at FROM maintenance.tickets WHERE id = $1`, id)
	if got := h.show(h.rita, id); got.ClosesAt == nil || !got.ClosesAt.Equal(done.Add(72*time.Hour)) {
		t.Fatalf("it closes at %v", got.ClosesAt)
	}
	h.work()
	if h.show(h.rita, id).Status != "done" {
		t.Fatal("it closed at once")
	}
	early := func() {
		h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE aggregate_id = $1 AND event_type = 'maintenance.autoclose' AND processed_at IS NULL`, id)
	}
	// Reopened and done again: the first date no longer counts.
	h.rita.do("POST", on(id, "reopen"), object{"text": "No."}).want(204)
	early()
	h.work()
	if h.show(h.rita, id).Status != "assigned" {
		t.Fatal("reopened work was closed")
	}
	h.tom.do("POST", on(id, "start"), nil).want(204)
	h.tom.do("POST", on(id, "complete"), object{"text": "Better."}).want(204)
	early()
	wantTitle(t, h.told(h.ritaPerson), "Your maintenance request 1 was closed. You can reopen it for 7 days")
	got := h.show(h.rita, id)
	if last := got.Updates[len(got.Updates)-1]; got.Status != "closed" || last.Kind != "closed" || last.ActorName != nil {
		t.Errorf("got %+v", got)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE resource_id = $1 AND action = 'maintenance.ticket.close' AND actor_user_id IS NULL`, id); n != 1 {
		t.Errorf("%d audit events", n)
	}
	h.rita.do("POST", on(id, "reopen"), object{"text": "It is back."}).want(204)
}

func photo(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	must(t, jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 20, 10)), nil))
	place := "Exif\x00\x00II*\x00\x08\x00\x00\x00\x00\x00 GPS 77.5946"
	head := append([]byte{0xFF, 0xD8, 0xFF, 0xE1, 0, byte(len(place) + 2)}, place...)
	return append(head, b.Bytes()[2:]...)
}

func TestPhotosOfARequest(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	id := h.ask(h.rita)
	h.rita.upload("POST", on(id, "photos"), "deed.pdf", []byte("%PDF-1.7")).want(422)
	h.neighbour.upload("POST", on(id, "photos"), "x.jpg", photo(t)).want(404)
	for range 5 {
		h.rita.upload("POST", on(id, "photos"), "IMG.jpg", photo(t)).want(204)
	}
	h.rita.upload("POST", on(id, "photos"), "IMG.jpg", photo(t)).wantCode(409, "TOO_MANY")
	h.boss.upload("POST", on(id, "photos"), "after.jpg", photo(t)).want(204)

	photos := data[[]struct {
		URL     string `json:"url"`
		ByStaff bool   `json:"by_staff"`
	}](h.boss.do("GET", on(id, "photos"), nil).want(200))
	if len(photos) != 6 || photos[0].ByStaff || !photos[5].ByStaff {
		t.Fatalf("got %+v", photos)
	}
	res, err := http.Get(photos[0].URL) //nolint:noctx // A test.
	must(t, err)
	defer func() { _ = res.Body.Close() }()
	stored, err := io.ReadAll(res.Body)
	must(t, err)
	if res.StatusCode != 200 || bytes.Contains(stored, []byte("GPS")) || bytes.Contains(stored, []byte("Exif")) {
		t.Errorf("got %d with %q", res.StatusCode, stored[:min(80, len(stored))])
	}
	if _, err := jpeg.Decode(bytes.NewReader(stored)); err != nil {
		t.Error(err)
	}
}

func (h *house) pump() uuid.UUID {
	h.t.Helper()
	return data[created](h.manager.do("POST", h.in("assets"), object{"code": "P-1", "name": "Water pump", "category_id": h.water, "place": "Basement"}).want(201)).ID
}

type assetView struct {
	Name, Status  string
	RetiredReason *string `json:"retired_reason"`
	Version       int
	Readings      []struct{ Value float64 }
	Documents     []created
	Contracts     []struct{ Provider string }
	Plans         []planView
}

type planView struct {
	ID     uuid.UUID
	Status string
	NextOn string `json:"next_on"`
}

func TestEquipment(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	pump := h.pump()
	path := "/assets/" + pump.String()
	h.manager.do("POST", h.in("assets"), object{"code": "p-1", "name": "Another", "category_id": h.water}).want(422)
	h.boss.do("POST", h.in("assets"), object{"code": "P-2", "name": "x", "category_id": h.water}).want(403)

	// The team of its kind sees it, a technician only with work on it.
	h.boss.do("GET", path, nil).want(200)
	h.sparks.do("GET", path, nil).want(404)
	h.rita.do("GET", path, nil).want(403)
	h.tom.do("GET", path, nil).want(404)
	id := h.reach(h.shared(object{"asset_id": pump, "checklist": []string{"Oil", " ", "Belt"}}), "assigned")
	if got := h.show(h.tom, id); len(got.Work.Tasks) != 2 {
		t.Errorf("checklist: %+v", got.Work)
	}
	h.tom.do("GET", path, nil).want(200)
	if got := ids(h.tom.do("GET", h.in("assets?search=BASE"), nil).want(200)); !slices.Equal(got, []uuid.UUID{pump}) {
		t.Errorf("Tom's equipment: %v", got)
	}
	if got := ids(h.ute.do("GET", h.in("assets"), nil).want(200)); len(got) != 0 {
		t.Errorf("Ute's equipment: %v", got)
	}
	h.tom.do("POST", path+"/readings", object{"name": "Running hours", "value": 1204.5}).want(201)
	h.ute.do("POST", path+"/readings", object{"name": "Running hours", "value": 1}).want(404)
	h.tom.do("PATCH", path, object{"code": "x", "name": "x", "category_id": h.water, "version": 1}).want(403)

	h.manager.upload("POST", path+"/documents", "Manual (new).pdf", []byte("%PDF-1.7 manual")).want(204)
	manual := "/asset-documents/" + data[assetView](h.tom.do("GET", path, nil).want(200)).Documents[0].ID.String()
	h.work() // The check for viruses.
	h.tom.do("GET", manual, nil).want(200)
	h.ute.do("GET", manual, nil).want(404)

	h.manager.do("POST", h.in("service-contracts"), object{"kind": "warranty", "provider": "Pumps Ltd", "starts_on": "2026-01-01", "ends_on": "2040-01-01", "asset_ids": []uuid.UUID{pump}}).want(201)
	h.manager.do("POST", h.in("maintenance-plans"), object{"title": "Service", "category_id": h.water, "asset_id": pump, "every": 1, "unit": "month", "first_on": "2040-01-31", "days_to_finish": 2}).want(201)

	// Retired equipment keeps everything that was recorded about it.
	h.reach(h.shared(object{"asset_id": pump}), "done")
	h.manager.do("POST", path+"/retire", object{"reason": "Worn out"}).want(204)
	h.manager.do("POST", path+"/retire", object{"reason": "Worn out"}).wantCode(409, "RETIRED")
	got := data[assetView](h.manager.do("GET", path, nil).want(200))
	if got.Status != "retired" || *got.RetiredReason != "Worn out" || len(got.Readings) != 1 || got.Readings[0].Value != 1204.5 ||
		len(got.Documents) != 1 || len(got.Contracts) != 1 || got.Plans[0].Status != "paused" {
		t.Errorf("got %+v", got)
	}
	if history := ids(h.manager.do("GET", path+"/tickets", nil).want(200)); len(history) != 2 {
		t.Errorf("history: %v", history)
	}
	if history := ids(h.sparks.do("GET", h.in("tickets"), nil).want(200)); len(history) != 0 {
		t.Errorf("another team sees %v", history)
	}
	h.manager.do("POST", path+"/readings", object{"name": "Running hours", "value": 1}).wantCode(409, "RETIRED")
	h.manager.do("POST", h.in("tickets"), with(tap, object{"category_id": h.water, "place": "x", "asset_id": pump})).want(422)
}

func TestRegularWork(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	first := time.Now().In(time.FixedZone("IST", 19800))
	day := func(n int) string { return first.AddDate(0, 0, n).Format(time.DateOnly) }
	body := object{
		"title": "Clean the tank", "category_id": h.water, "place": "Roof", "assignee_id": h.tomPerson.ID,
		"checklist": []string{"Drain", "Scrub"}, "every": 7, "unit": "day", "first_on": day(-7), "days_to_finish": 2,
	}
	h.boss.do("POST", h.in("maintenance-plans"), body).want(403)
	h.manager.do("POST", h.in("maintenance-plans"), with(body, object{"place": nil})).want(422)
	h.manager.do("POST", h.in("maintenance-plans"), with(body, object{"assignee_id": h.ritaPerson.ID})).want(422)
	plan := data[created](h.manager.do("POST", h.in("maintenance-plans"), body).want(201)).ID
	show := func() planView {
		return data[[]planView](h.boss.do("GET", h.in("maintenance-plans"), nil).want(200))[0]
	}
	if got := show().NextOn; got != day(0) {
		t.Fatalf("it starts on %s", got)
	}
	run := func() {
		h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE aggregate_id = $1 AND processed_at IS NULL`, plan)
		h.work()
	}
	run()
	work := ids(h.tom.do("GET", h.in("work"), nil).want(200))
	if len(work) != 1 {
		t.Fatalf("Tom has %v", work)
	}
	got := h.show(h.tom, work[0])
	if got.Kind != "planned" || got.Status != "assigned" || len(got.Work.Tasks) != 2 || got.ReplyDueAt != nil {
		t.Errorf("got %+v", got)
	}
	wantTitle(t, h.told(h.tomPerson), "There is new work: planned work 1")
	if got := show().NextOn; got != day(7) {
		t.Errorf("next on %s", got)
	}

	// A week later the work is still unfinished, so there is no second one. The day is recorded.
	h.exec(`UPDATE maintenance.plan_runs SET planned_for = planned_for - 7`)
	week := func() {
		h.exec(`UPDATE maintenance.plans SET next_on = $1 WHERE id = $2`, first, plan)
		h.exec(`UPDATE integrations.outbox_events SET payload = jsonb_build_object('next_on', $1::text) WHERE aggregate_id = $2 AND processed_at IS NULL`, day(0), plan)
		run()
	}
	week()
	if n := scalar[int](h.env, `SELECT count(*) FROM maintenance.plan_runs WHERE ticket_id IS NULL`); n != 1 {
		t.Errorf("%d days were left out", n)
	}
	if work := ids(h.tom.do("GET", h.in("work"), nil).want(200)); len(work) != 1 {
		t.Errorf("Tom has %v", work)
	}

	// A paused plan does nothing. Once resumed, a day that already ran does not come again.
	version := scalar[int](h.env, `SELECT version FROM maintenance.plans`)
	h.manager.do("PATCH", "/maintenance-plans/"+plan.String(), with(body, object{"status": "paused", "version": version})).want(204)
	run()
	if n := scalar[int](h.env, `SELECT count(*) FROM maintenance.plan_runs`); n != 2 {
		t.Errorf("a paused plan ran: %d", n)
	}
	h.manager.do("PATCH", "/maintenance-plans/"+plan.String(), with(body, object{"status": "active", "version": version})).wantCode(409, "STALE_VERSION")
	h.manager.do("PATCH", "/maintenance-plans/"+plan.String(), with(body, object{"status": "active", "version": version + 1})).want(204)
	if got := show(); got.NextOn != day(7) || got.Status != "active" {
		t.Errorf("after resuming: %+v", got)
	}
	// Planned work is confirmed by someone else than whoever did it.
	h.tom.do("POST", on(work[0], "start"), nil).want(204)
	for _, task := range h.show(h.tom, work[0]).Work.Tasks {
		h.tom.do("PATCH", "/ticket-tasks/"+task.ID.String(), object{"result": "ok"}).want(204)
	}
	h.tom.do("POST", on(work[0], "complete"), object{"text": "Clean."}).want(204)
	wantTitle(t, h.told(h.bossPerson), "Planned work 1 is done and waits to be confirmed")
	h.boss.do("POST", on(work[0], "close"), object{}).want(204)
}

func TestContracts(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	pump := h.pump()
	h.boss.do("GET", h.in("service-contracts"), nil).want(403)
	body := object{"kind": "maintenance", "provider": "Lifts & Co", "phone": "080 1", "starts_on": "2026-01-01", "ends_on": "2040-03-31", "asset_ids": []uuid.UUID{pump, pump}}
	h.manager.do("POST", h.in("service-contracts"), with(body, object{"ends_on": "2025-01-01"})).want(422)
	h.manager.do("POST", h.in("service-contracts"), with(body, object{"asset_ids": []uuid.UUID{uuid.New()}})).want(422)
	id := data[created](h.manager.do("POST", h.in("service-contracts"), body).want(201)).ID
	if at := scalar[time.Time](h.env, `SELECT available_at FROM integrations.outbox_events WHERE aggregate_id = $1`, id); at.UTC().Format(time.RFC3339) != "2040-03-01T00:30:00Z" {
		t.Errorf("the reminder comes at %v", at)
	}
	// It was renewed meanwhile, so only the new end counts.
	h.manager.do("PATCH", "/service-contracts/"+id.String(), with(body, object{"ends_on": "2041-03-31", "version": 1})).want(204)
	h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE aggregate_id = $1`, id)
	manager := person{ID: scalar[uuid.UUID](h.env, `SELECT id FROM identity.users WHERE display_name = 'mira'`)}
	if got := h.told(manager); len(got) != 1 || got[0] != "The contract with Lifts & Co ends on 31 March 2041" {
		t.Errorf("got %q", got)
	}
}

func TestSpareParts(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	part := data[created](h.manager.do("POST", h.in("spare-parts"), object{"name": "Washer", "unit": "pieces", "minimum": 3}).want(201)).ID
	path := "/spare-parts/" + part.String()
	h.manager.do("POST", h.in("spare-parts"), object{"name": "washer", "unit": "pieces"}).want(422)
	h.manager.do("POST", path+"/movements", object{"kind": "received", "quantity": 5}).want(201)
	h.tom.do("POST", path+"/movements", object{"kind": "received", "quantity": 5}).want(403)
	h.rita.do("GET", h.in("spare-parts"), nil).want(403)

	id := h.reach(h.ask(h.rita), "started")
	use := func(quantity float64, back bool) response {
		return h.tom.do("POST", on(id, "parts"), object{"part_id": part, "quantity": quantity, "returned": back})
	}
	use(6, false).wantCode(409, "NOT_ENOUGH")
	use(0.0001, false).want(422)
	// Several at once can never take more than there is.
	var wg sync.WaitGroup
	got := make([]int, 7)
	for i := range got {
		wg.Go(func() { got[i] = use(1, false).status })
	}
	wg.Wait()
	slices.Sort(got)
	if !slices.Equal(got, []int{201, 201, 201, 201, 201, 409, 409}) {
		t.Errorf("got %v", got)
	}
	use(6, true).want(422)
	use(2, true).want(201)
	if parts := h.show(h.tom, id).Work.Parts; len(parts) != 1 || parts[0].Quantity != 3 {
		t.Errorf("used: %+v", parts)
	}
	manager := person{ID: scalar[uuid.UUID](h.env, `SELECT id FROM identity.users WHERE display_name = 'mira'`)}
	low := 0
	for _, title := range h.told(manager) {
		if title == "Running low: Washer" {
			low++
		}
	}
	if low != 1 {
		t.Errorf("told %d times that it runs low", low)
	}

	h.manager.do("POST", path+"/movements", object{"kind": "counted", "quantity": 1}).want(422)
	h.manager.do("POST", path+"/movements", object{"kind": "counted", "quantity": 2, "note": "Counted"}).want(422)
	h.manager.do("POST", path+"/movements", object{"kind": "counted", "quantity": 1.5, "note": "Counted"}).want(201)
	if onHand, sum := scalar[float64](h.env, `SELECT on_hand::float8 FROM maintenance.spare_parts`), scalar[float64](h.env, `SELECT sum(quantity)::float8 FROM maintenance.stock_movements`); onHand != 1.5 || sum != 1.5 {
		t.Errorf("there are %v, and the movements add up to %v", onHand, sum)
	}
	if n := len(ids(h.tom.do("GET", path+"/movements", nil).want(200))); n != 8 {
		t.Errorf("%d movements", n)
	}
}

func TestTeams(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	admin := h.signIn(h.societyPerson("asha", h.tenant, h.society, "society_admin"))
	h.boss.do("POST", h.in("departments"), object{"name": "Garden"}).want(403)
	admin.do("POST", h.in("departments"), object{"name": "plumbing"}).want(422)
	garden := data[created](admin.do("POST", h.in("departments"), object{"name": "Garden"}).want(201)).ID

	// A supervisor needs a team. A technician can work for one or for all.
	newcomer := h.societyPerson("gita", h.tenant, h.society)
	give := func(role string, team any) response {
		return admin.do("POST", "/iam/role-assignments", object{"user_id": newcomer.ID, "role": role, "department_id": team})
	}
	give("maintenance_supervisor", nil).want(422)
	give("maintenance_supervisor", uuid.New()).want(422)
	give("maintenance_supervisor", garden).want(201)
	give("technician", nil).want(201)
	if !strings.Contains(string(admin.do("GET", "/iam/role-assignments", nil).want(200).body), `"department_name":"Garden"`) {
		t.Error("the list of roles does not name the team")
	}
	var teams []struct {
		ID      uuid.UUID
		Members []struct {
			DisplayName string `json:"display_name"`
		}
	}
	// Whoever works for one team sees all of them, and reads notices like everyone else.
	gita := h.signIn(newcomer)
	must(t, json.Unmarshal(mustData(t, gita.do("GET", h.in("departments"), nil).want(200)), &teams))
	if len(teams) != 3 || len(teams[1].Members) != 1 || teams[1].Members[0].DisplayName != "gita" {
		t.Errorf("teams: %+v", teams)
	}
	notice := scalar[uuid.UUID](h.env, `INSERT INTO organization.notices (tenant_id, society_id, category, title, body, created_by, status, published_at, published_by)
		VALUES ($1, $2, 'general', 'Water', 'Off at noon.', $3, 'published', now(), $3) RETURNING id`, h.tenant, h.society, newcomer.ID)
	if got := ids(h.boss.do("GET", h.in("notices"), nil).want(200)); !slices.Equal(got, []uuid.UUID{notice}) {
		t.Errorf("notices: %v", got)
	}
	h.boss.do("GET", "/notices/"+notice.String(), nil).want(200)
	h.boss.do("GET", h.in("ticket-categories"), nil).want(200)
	h.boss.do("GET", h.in("spare-parts"), nil).want(200)

	// A team stays open while something goes to it.
	shut := object{"name": "Plumbing", "status": "closed", "version": 1}
	admin.do("PATCH", "/departments/"+h.plumbing.String(), shut).wantCode(409, "TEAM_NEEDED")
	id := h.ask(h.rita)
	h.manager.do("PATCH", "/ticket-categories/"+h.water.String(), object{"name": "Water", "department_id": garden, "status": "active", "version": 1}).want(204)
	admin.do("PATCH", "/departments/"+h.plumbing.String(), shut).wantCode(409, "TEAM_NEEDED")
	h.rita.do("POST", on(id, "cancel"), object{"text": "No need."}).want(204)
	admin.do("PATCH", "/departments/"+h.plumbing.String(), shut).want(204)
	// New requests go to the new team.
	if got := h.show(gita, h.ask(h.rita)); got.Status != "open" {
		t.Errorf("got %+v", got)
	}
}

func mustData(t *testing.T, r response) []byte {
	t.Helper()
	b, err := json.Marshal(data[any](r))
	must(t, err)
	return b
}

// TestUndecidedRequests checks the reminders for decisions. Nothing is approved by waiting.
func TestUndecidedRequests(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	admin, president := h.societyPerson("asha", h.tenant, h.society, "society_admin"), h.societyPerson("prem", h.tenant, h.society, "president")
	secretary := h.signIn(h.societyPerson("sima", h.tenant, h.society, "secretary"))
	id := data[created](secretary.do("POST", h.in("resolutions"), object{"title": "Paint the gate", "body": "Blue."}).want(201)).ID
	secretary.do("POST", "/resolutions/"+id.String()+"/submit", nil).want(204)
	wantTitle(t, h.told(president), "Waiting for your decision")
	wait := func(days string) {
		h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE event_type = 'approval.waiting' AND payload ->> 'days' = $1`, days)
	}
	wait("2")
	wantTitle(t, h.told(president), "Still waiting for your decision")
	for _, title := range h.told(admin) {
		if strings.Contains(title, "Nobody has decided") {
			t.Error("the administrator was told too early")
		}
	}
	wait("5")
	wantTitle(t, h.told(admin), "Nobody has decided this for 5 days")
	if status := scalar[string](h.env, `SELECT status FROM organization.approval_requests`); status != "pending" {
		t.Errorf("it is %s", status)
	}
}
