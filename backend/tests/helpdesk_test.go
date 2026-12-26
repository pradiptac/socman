package tests

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// worker says who has a request.
func (h *house) worker(id uuid.UUID) uuid.UUID {
	h.t.Helper()
	return scalar[uuid.UUID](h.env, `SELECT COALESCE(assignee_id, '00000000-0000-0000-0000-000000000000') FROM maintenance.tickets WHERE id = $1`, id)
}

func TestRequestsGoToWhoeverHasTheLeastWork(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	h.autoAssign(true)
	first, second := h.ask(h.rita), h.ask(h.rita)
	a, b := h.worker(first), h.worker(second)
	if a == b || a != h.tomPerson.ID && a != h.utePerson.ID || b != h.tomPerson.ID && b != h.utePerson.ID {
		t.Fatalf("the two requests went to %v and %v, not one each to the two technicians", a, b)
	}
	busy, idle := h.tom, h.ute
	if a == h.utePerson.ID {
		busy, idle = h.ute, h.tom
	}
	// Nobody has replied yet, so the deadline counts on until someone starts.
	if got := h.show(busy, first); got.Status != "assigned" || got.RepliedAt != nil || got.Updates[0].Kind != "assigned" || got.Updates[0].ActorName != nil {
		t.Errorf("after the automatic assignment: %+v", got)
	}
	wantTitle(t, h.told(h.tomPerson), "You have new work: maintenance request")
	if titles := strings.Join(h.told(h.bossPerson), "|"); strings.Contains(titles, "New maintenance request") {
		t.Errorf("the supervisor was asked to give out work that was given out: %s", titles)
	}
	busy.do("POST", on(first, "start"), nil).want(204)
	if h.show(busy, first).RepliedAt == nil {
		t.Error("starting the work is no reply")
	}
	idle.do("POST", on(second, "start"), nil).want(204)
	idle.do("POST", on(second, "complete"), object{"text": "Done."}).want(204)
	if got := h.worker(h.ask(h.rita)); got != b {
		t.Error("the next request did not go to whoever is free")
	}
	// The team also hears of an emergency.
	h.ask(h.rita, object{"priority": "emergency"})
	if titles := strings.ToLower(strings.Join(h.told(h.bossPerson), "|")); !strings.Contains(titles, "emergency") && !strings.Contains(titles, "new maintenance request") {
		t.Errorf("the supervisor did not hear of an emergency: %s", titles)
	}

	// Whoever is on leave gets nothing.
	leave := func(who person, number int) {
		h.exec(`WITH e AS (INSERT INTO hr.employees (tenant_id, society_id, number, name, job_title, kind, joined_on, user_id, created_by)
				VALUES ($1, $2, $3, 'Someone', 'Plumber', 'full_time', '2020-01-01', $4, $4) RETURNING id),
			k AS (INSERT INTO hr.leave_types (tenant_id, society_id, name, paid) VALUES ($1, $2, 'Leave ' || $3::int, true) RETURNING id)
			INSERT INTO hr.leave_requests (tenant_id, society_id, employee_id, leave_type_id, first_day, last_day, days, status, decided_by, decided_at, created_by)
			SELECT $1, $2, e.id, k.id, d, d, 1, 'approved', $4, now(), $4 FROM e, k, (SELECT (now() AT TIME ZONE 'Asia/Kolkata')::date AS d) t`, h.tenant, h.society, number, who.ID)
	}
	leave(h.tomPerson, 1)
	for range 3 {
		if got := h.worker(h.ask(h.rita)); got != h.utePerson.ID {
			t.Errorf("while Tom is on leave a request went to %v", got)
		}
	}
	leave(h.utePerson, 2)
	if got := h.worker(h.ask(h.rita)); got != uuid.Nil {
		t.Errorf("while both are on leave a request went to %v", got)
	}
	h.exec(`UPDATE hr.leave_requests SET status = 'cancelled'`)
	// Nobody of the other team is a technician, so its supervisor hears of the request as before.
	if got := h.worker(h.ask(h.rita, object{"category_id": h.light})); got != uuid.Nil {
		t.Errorf("a request without a technician went to %v", got)
	}
	// Work that moves to another team goes to somebody there.
	light := h.ask(h.manager, object{"category_id": h.light, "unit_id": nil, "place": "Garden"})
	h.manager.do("PATCH", "/tickets/"+light.String(), object{"category_id": h.water}).want(204)
	if got := h.worker(light); got != h.tomPerson.ID && got != h.utePerson.ID {
		t.Errorf("after the move it is with %v", got)
	}
	h.autoAssign(false)
	if got := h.worker(h.ask(h.rita)); got != uuid.Nil {
		t.Error("a request was given out although this is switched off")
	}
}

func TestLateRequestsClimb(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	h.autoAssign(true)
	manager := person{ID: scalar[uuid.UUID](h.env, `SELECT id FROM identity.users WHERE display_name = 'mira'`)}
	head := h.societyPerson("omar", h.tenant, h.society, "president")
	id := h.ask(h.rita)
	heard := func(p person, part string) bool { return strings.Contains(strings.Join(h.told(p), "|"), part) }
	due := time.Now().Add(-time.Minute).Truncate(time.Second)
	h.exec(`UPDATE maintenance.tickets SET resolve_due_at = $2 WHERE id = $1`, id, due)
	ripe := func(kind string) {
		h.exec(`UPDATE integrations.outbox_events e SET available_at = now(), payload = jsonb_set(payload, '{due_at}', to_jsonb(t.resolve_due_at)) FROM maintenance.tickets t
			WHERE t.id = $1 AND e.aggregate_id = t.id AND e.processed_at IS NULL AND e.payload ->> 'kind' = $2`, id, kind)
	}
	ripe("resolve_missed")
	if !heard(h.bossPerson, "is overdue") || heard(manager, "overdue") || heard(head, "overdue") {
		t.Fatal("at first only the supervisor hears of it")
	}
	// The time for the next level counts from the deadline.
	next := scalar[time.Time](h.env, `SELECT available_at FROM integrations.outbox_events WHERE aggregate_id = $1 AND payload ->> 'kind' = 'resolve_manager'`, id)
	if !next.After(due.Add(12 * time.Hour)) {
		t.Errorf("the manager hears of it at %v, for a deadline at %v", next, due)
	}
	ripe("resolve_manager")
	if !heard(manager, "is still overdue") || heard(head, "overdue") {
		t.Fatal("then the manager hears of it")
	}
	ripe("resolve_committee")
	if !heard(head, "has been overdue for too long") {
		t.Fatal("at last the committee hears of it")
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM maintenance.sla_events WHERE ticket_id = $1 AND kind LIKE 'resolve_%' AND kind <> 'resolve_soon'`, id); n != 3 {
		t.Errorf("%d steps were kept, want 3", n)
	}
	// What is done in the meantime climbs no further.
	other := h.ask(h.rita)
	h.exec(`UPDATE maintenance.tickets SET resolve_due_at = $2, status = 'done', done_at = now() WHERE id = $1`, other, due)
	before := len(h.told(h.bossPerson))
	id = other
	ripe("resolve_missed")
	if after := len(h.told(h.bossPerson)); after != before {
		t.Error("finished work climbed")
	}
}
