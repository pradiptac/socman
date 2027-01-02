package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/integration"
	"github.com/pradiptac/socman/backend/internal/integration/adapter"
	"github.com/pradiptac/socman/backend/internal/integration/simulator"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/security"
)

type reading = adapter.StandardReading

// yard is a site with an administrator who connects simulated devices.
type yard struct {
	*site
	admin *client
}

func newYard(t *testing.T) *yard {
	t.Helper()
	s := newSite(t)
	return &yard{s, s.signIn(s.societyPerson("asha", s.tenant, s.society, "society_admin"))}
}

func (y *yard) in(what string) string { return "/societies/" + y.society.String() + "/" + what }
func dev(id uuid.UUID, what ...string) string {
	return strings.Join(append([]string{"/connected-devices", id.String()}, what...), "/")
}

// wire sends to the API, and checks every answer against the contract.
func (y *yard) wire() simulator.Send {
	c := y.client()
	c.header = nil // A device is no browser.
	return func(_ context.Context, path string, body []byte) (int, []byte, error) {
		r := c.raw("POST", path, body) //nolint:contextcheck // Clients of the tests use the context of the test.
		return r.status, r.body, nil
	}
}

func (y *yard) register(kind, name string, more ...object) (uuid.UUID, string) {
	y.t.Helper()
	base := object{"kind": kind, "name": name, "gate_id": y.main}
	if kind == "code_reader" || kind == "card_reader" || kind == "plate_camera" {
		base["direction"] = "in"
	}
	out := data[integration.PairingCode](y.admin.do("POST", y.in("connected-devices"), with(base, more...)).want(201))
	return out.ID, out.Code
}

func (y *yard) connect(kind, name string, more ...object) *simulator.Device {
	y.t.Helper()
	_, code := y.register(kind, name, more...)
	d, err := simulator.Pair(y.t.Context(), y.wire(), code)
	must(y.t, err)
	return d
}

// barrier is one that has just answered, and a reader that opens it.
func (y *yard) barrier(kind string, more ...object) (barrier, reader *simulator.Device) {
	y.t.Helper()
	barrier = y.connect("barrier", "Main barrier")
	return barrier, y.connect(kind, "Main reader", append(more, object{"opens_id": barrier.ID})...)
}

// show lets a device notice something and returns the answer.
func (y *yard) show(d *simulator.Device, r reading) string {
	y.t.Helper()
	d.Notice(r)
	return y.exchange(d)
}

func (y *yard) exchange(d *simulator.Device) string {
	y.t.Helper()
	answers, err := d.Exchange(y.t.Context(), 0)
	must(y.t, err)
	words := []string{}
	for _, a := range answers {
		words = append(words, a.Answer)
	}
	return strings.Join(words, " ")
}

// log lists what a device reported, oldest first.
func (y *yard) reports(d *simulator.Device) string {
	y.t.Helper()
	return scalar[string](y.env, `SELECT COALESCE(string_agg(outcome || COALESCE(':' || reason, ''), ' ' ORDER BY received_at), '') FROM integrations.device_events WHERE device_id = $1`, d.ID)
}

func refusedWith(t *testing.T, err error, status int, code string) {
	t.Helper()
	var r *simulator.Refused
	if !errors.As(err, &r) || r.Status != status || r.Code != code {
		t.Fatalf("got %v, want %d %s", err, status, code)
	}
}

func TestDevicesAreConnectedAndRemoved(t *testing.T) {
	t.Parallel()
	y := newYard(t)
	ctx := t.Context()
	add := func(in object) response { return y.admin.do("POST", y.in("connected-devices"), in) }
	add(object{"kind": "door", "name": "X"}).want(422)
	add(object{"kind": "barrier", "name": "X"}).want(422)                                                                   // No gate.
	add(object{"kind": "sensor", "name": "X"}).want(422)                                                                    // No place.
	add(object{"kind": "code_reader", "name": "X", "gate_id": y.main}).want(422)                                            // No direction.
	add(object{"kind": "code_reader", "name": "X", "gate_id": y.main, "direction": "in", "opens_id": uuid.New()}).want(422) // No such barrier.
	for _, c := range []*client{y.guard, y.boss, y.rita} {
		c.do("POST", y.in("connected-devices"), object{"kind": "barrier", "name": "X", "gate_id": y.main}).want(403)
	}

	id, code := y.register("barrier", "Main barrier")
	add(object{"kind": "barrier", "name": "main BARRIER", "gate_id": y.main}).want(422)
	state := func() string { return data[integration.Device](y.admin.do("GET", dev(id), nil).want(200)).Status }
	if got := state(); got != "waiting" {
		t.Fatalf("a new device is %s", got)
	}
	_, err := simulator.Pair(ctx, y.wire(), "AAAAA-AAAAA")
	refusedWith(t, err, 409, "CODE_UNKNOWN")
	d, err := simulator.Pair(ctx, y.wire(), strings.ToLower(code))
	must(t, err)
	if d.ID != id || state() != "working" {
		t.Fatal("the device is not connected")
	}
	_, err = simulator.Pair(ctx, y.wire(), code)
	refusedWith(t, err, 409, "CODE_UNKNOWN")
	y.exchange(d)

	// Only its own key speaks for it, and only now.
	stranger := *d
	stranger.Secret = bytes.Repeat([]byte{7}, 32)
	_, err = stranger.Exchange(ctx, 0)
	refusedWith(t, err, 401, "DEVICE_UNKNOWN")
	nobody := *d
	nobody.ID = uuid.New()
	_, err = nobody.Exchange(ctx, 0)
	refusedWith(t, err, 401, "DEVICE_UNKNOWN")
	y.client().do("POST", "/device-gateway/exchange", object{"device_id": id, "payload": "{}", "signature": ""}).want(401)
	d.ClockOff = -6 * time.Minute
	_, err = d.Exchange(ctx, 0)
	refusedWith(t, err, 409, "CLOCK_WRONG")
	d.ClockOff = 0

	// A code that nobody used in time.
	_, late := y.register("barrier", "Second")
	y.exec(`UPDATE integrations.devices SET pairing_until = now() - interval '1 second' WHERE name = 'Second'`)
	_, err = simulator.Pair(ctx, y.wire(), late)
	refusedWith(t, err, 409, "CODE_UNKNOWN")

	// A replacement takes over when it is connected, and not before.
	fresh := data[integration.PairingCode](y.admin.do("POST", dev(id, "pairing-code"), nil).want(200))
	y.exchange(d)
	d2, err := simulator.Pair(ctx, y.wire(), fresh.Code)
	must(t, err)
	_, err = d.Exchange(ctx, 0)
	refusedWith(t, err, 401, "DEVICE_UNKNOWN")
	y.exchange(d2)

	y.admin.do("PATCH", dev(id), object{"name": "Entry", "version": 9}).want(409)
	y.admin.do("PATCH", dev(id), object{"name": "Entry", "version": 1}).want(204)
	y.boss.do("DELETE", dev(id), nil).want(403)
	y.admin.do("DELETE", dev(id), nil).want(204)
	_, err = d2.Exchange(ctx, 0)
	refusedWith(t, err, 401, "DEVICE_UNKNOWN")
	y.admin.do("GET", dev(id), nil).want(404)
	y.admin.do("POST", dev(id, "pairing-code"), nil).want(404)

	trail := scalar[string](y.env, `SELECT string_agg(action, ' ' ORDER BY occurred_at, id) FROM audit.audit_events WHERE resource_id = $1`, id)
	want := "integrations.device.add integrations.device.connect integrations.device.new_code integrations.device.connect integrations.device.update integrations.device.remove"
	if trail != want {
		t.Errorf("audit trail: %s", trail)
	}
	for _, secret := range []string{code, strings.ReplaceAll(code, "-", ""), fresh.Code} {
		if strings.Contains(y.log.String(), secret) || scalar[bool](y.env, `SELECT EXISTS (SELECT 1 FROM audit.audit_events WHERE metadata::text ILIKE '%' || $1 || '%')`, secret) {
			t.Error("a code was written down")
		}
	}
}

func TestCodesCannotBeGuessed(t *testing.T) {
	t.Parallel()
	y := newYard(t)
	_, code := y.register("barrier", "Main barrier")
	for range 20 {
		_, err := simulator.Pair(t.Context(), y.wire(), "AAAAA-AAAAA")
		refusedWith(t, err, 409, "CODE_UNKNOWN")
	}
	_, err := simulator.Pair(t.Context(), y.wire(), code)
	refusedWith(t, err, 429, "TOO_MANY_ATTEMPTS")
}

func TestWhoSeesWhichDevices(t *testing.T) {
	t.Parallel()
	y := newYard(t)
	barrier, _ := y.register("barrier", "Main barrier")
	clock, _ := y.register("attendance", "Clock", object{"gate_id": nil, "place": "Office"})
	hari := y.signIn(y.societyPerson("hari", y.tenant, y.society, "hr_manager"))
	names := func(c *client) string {
		out := []string{}
		for _, d := range data[[]integration.Device](c.do("GET", y.in("connected-devices"), nil).want(200)) {
			out = append(out, d.Name)
		}
		return strings.Join(out, ", ")
	}
	if a, b, c := names(y.admin), names(y.boss), names(hari); a != "Clock, Main barrier" || b != "Main barrier" || c != "Clock" {
		t.Errorf("office %q, security %q, staff manager %q", a, b, c)
	}
	y.boss.do("GET", dev(clock), nil).want(404)
	y.boss.do("GET", dev(clock, "events"), nil).want(404)
	hari.do("GET", dev(barrier), nil).want(404)
	hari.do("POST", dev(barrier, "open"), object{}).want(403)
	y.guard.do("GET", y.in("connected-devices"), nil).want(403)
	y.rita.do("GET", y.in("connected-devices"), nil).want(403)
}

// TestReaderLetsAVisitorIn is about the main rule: what the reader does is what a guard would have done, once,
// however often the device has to say it.
func TestReaderLetsAVisitorIn(t *testing.T) {
	t.Parallel()
	y := newYard(t)
	barrier, reader := y.barrier("code_reader", object{"direction": "both"})
	code := y.invite()

	// The answer gets lost twice. The device sends the same event until it hears something.
	reader.LoseAnswers = 2
	reader.Notice(reading{Token: code.Token})
	for range 2 {
		if _, err := reader.Exchange(t.Context(), 0); !errors.Is(err, simulator.ErrLost) {
			t.Fatal(err)
		}
	}
	if got := y.exchange(reader); got != "welcome" {
		t.Fatalf("the visitor hears %q", got)
	}
	visit := scalar[uuid.UUID](y.env, `SELECT id FROM security.visits WHERE status = 'inside' AND reader_id = $1 AND created_by IS NULL`, reader.ID)
	if n := scalar[int](y.env, `SELECT count(*) FROM integrations.device_commands`); n != 1 || y.events(visit) != "entered" {
		t.Fatalf("%d openings, events %s", n, y.events(visit))
	}

	// So does the one of the barrier, which opens once.
	barrier.LoseAnswers = 1
	_, _ = barrier.Exchange(t.Context(), 0)
	y.exchange(barrier)
	barrier.LoseAnswers = 1
	_, _ = barrier.Exchange(t.Context(), 0)
	y.exchange(barrier)
	y.exchange(barrier)
	if barrier.Opened != 1 || len(barrier.Results) != 0 {
		t.Fatalf("opened %d times", barrier.Opened)
	}

	// The code is still in front of the reader. That is no way out.
	if got := y.show(reader, reading{Token: code.Token}); got != "recorded" || y.events(visit) != "entered" {
		t.Fatalf("shown again at once: %q, %s", got, y.events(visit))
	}
	y.work()
	if inbox := string(y.rita.do("GET", "/notifications", nil).want(200).body); strings.Count(inbox, "Your visitor has come in") != 1 {
		t.Errorf("the household does not hear of it: %s", inbox)
	}

	y.exec(`ALTER TABLE integrations.device_events DISABLE TRIGGER append_only`)
	y.exec(`UPDATE integrations.device_events SET received_at = received_at - interval '1 hour'`)
	if got := y.show(reader, reading{Token: code.Token}); got != "goodbye" || y.events(visit) != "entered left" {
		t.Fatalf("on the way out: %q, %s", got, y.events(visit))
	}
	// Used once, so nobody comes in with it again. The guard decides.
	y.exec(`UPDATE integrations.device_events SET received_at = received_at - interval '1 hour'`)
	if got := y.show(reader, reading{Token: code.Token}); got != "see_guard" {
		t.Fatalf("with a used pass: %q", got)
	}
	if got := y.reports(reader); got != "let_in ignored:twice let_out ask_guard:used" {
		t.Errorf("recorded: %s", got)
	}

	// The guard sees all that, with the name.
	seen := data[integration.AtGate](y.guard.do("GET", y.at(y.main, "connected-devices"), nil).want(200))
	if len(seen.Barriers) != 1 || seen.Barriers[0].Last == nil {
		t.Fatalf("unexpected barriers: %+v", seen.Barriers)
	}
	log := data[[]integration.Event](y.boss.do("GET", dev(reader.ID, "events"), nil).want(200))
	if len(log) != 4 || log[3].About == nil || *log[3].About != "Meera Shah" || *log[3].Unit != "A-101" {
		t.Errorf("unexpected log: %+v", log)
	}
	if got := data[[]integration.Command](y.boss.do("GET", dev(barrier.ID, "commands"), nil).want(200)); len(got) != 2 || got[1].Status != "done" || *got[1].ReaderName != "Main reader" {
		t.Errorf("unexpected openings: %+v", got)
	}
	y.guard.do("GET", y.in("visits"), nil)
	y.boss.do("GET", y.in("gate-events"), nil).want(200)
}

func TestReaderLeavesDoubtToTheGuard(t *testing.T) {
	t.Parallel()
	y := newYard(t)
	barrier, reader := y.barrier("code_reader")
	withdrawn, good, banned := y.invite(), y.invite(), y.invite(object{"registration": "KA01ZZ9999"})
	y.rita.do("POST", "/visitor-passes/"+withdrawn.ID.String()+"/revoke", nil).want(204)
	y.boss.do("POST", y.in("blocklist"), object{"name": "Someone", "registration": "KA01ZZ9999", "reason": "Theft"}).want(201)

	for name, token := range map[string]string{"unknown": "nonsense", "withdrawn": withdrawn.Token, "blocked": banned.Token, "digits": good.Digits} {
		if got := y.show(reader, reading{Token: token}); got != "see_guard" {
			t.Errorf("%s: %q", name, got)
		}
	}
	// Something that waited for the connection opens nothing: whoever it was is gone.
	reader.NoticeAt(time.Now().Add(-time.Minute), reading{Token: good.Token})
	if got := y.exchange(reader); got != "see_guard" || !strings.HasSuffix(y.reports(reader), "ask_guard:too_late") {
		t.Errorf("late: %q, %s", got, y.reports(reader))
	}
	version := scalar[int](y.env, `SELECT version FROM security.gates WHERE id = $1`, y.main)
	y.exec(`UPDATE security.gates SET status = 'closed' WHERE id = $1 AND version = $2`, y.main, version)
	if got := y.show(reader, reading{Token: good.Token}); got != "see_guard" {
		t.Errorf("at a closed gate: %q", got)
	}
	y.exchange(barrier)
	if n := scalar[int](y.env, `SELECT count(*) FROM security.visits`); n != 0 || barrier.Opened != 0 {
		t.Errorf("%d visits, opened %d times", n, barrier.Opened)
	}
}

func TestCardsOfResidents(t *testing.T) {
	t.Parallel()
	y := newYard(t)
	barrier, reader := y.barrier("card_reader")
	cards := "/units/" + y.unit.String() + "/access-cards"
	in := object{"resident_id": y.ritaRecord, "number": "04:a3 9F-77c1"}
	y.rita.do("POST", cards, in).want(403)
	y.guard.do("GET", cards, nil).want(403)
	y.admin.do("POST", cards, with(in, object{"resident_id": uuid.New()})).want(422)
	y.admin.do("POST", cards, with(in, object{"number": "12"})).want(422)
	card := data[created](y.admin.do("POST", cards, in).want(201)).ID
	y.boss.do("POST", cards, in).want(403)
	y.admin.do("POST", cards, in).want(422) // It belongs to someone already.
	y.rita.do("GET", y.in("access-cards"), nil).want(403)
	if n := scalar[int](y.env, `SELECT count(*) FROM audit.audit_events WHERE metadata::text ILIKE '%77c1%'`); n != 0 {
		t.Error("the number of a card is in the audit trail")
	}

	if got := y.show(reader, reading{CardNumber: "04A39F77C1"}); got != "welcome" {
		t.Fatalf("with a card: %q", got)
	}
	y.show(reader, reading{CardNumber: "04a39f77c1"}) // Held in front of it for a second longer.
	y.exchange(barrier)
	if barrier.Opened != 1 {
		t.Fatalf("opened %d times", barrier.Opened)
	}
	mine := data[[]security.Card](y.rita.do("GET", cards, nil).want(200))
	if len(mine) != 1 || mine[0].Status != "valid" || mine[0].LastUsedAt == nil || mine[0].Ending != "77C1" {
		t.Fatalf("unexpected cards: %+v", mine)
	}
	if got := y.show(reader, reading{CardNumber: "FFFF0000"}); got != "see_guard" {
		t.Errorf("with an unknown card: %q", got)
	}

	// A household blocks its own lost card itself.
	block := "/access-cards/" + card.String() + "/block"
	y.neighbour.do("GET", cards, nil).want(404)
	y.neighbour.do("POST", block, object{"reason": "lost"}).want(404)
	y.rita.do("POST", block, object{"reason": "eaten"}).want(422)
	y.rita.do("POST", block, object{"reason": "lost"}).want(204)
	y.rita.do("POST", block, object{"reason": "lost"}).wantCode(409, "BLOCKED_ALREADY")
	if got := y.show(reader, reading{CardNumber: "04A39F77C1"}); got != "see_guard" {
		t.Errorf("with a blocked card: %q", got)
	}

	// And a card ends with the household.
	y.admin.do("POST", cards, with(in, object{"number": "5555"})).want(201)
	y.exec(`UPDATE property.occupancies SET valid_until = current_date - 2, valid_from = LEAST(valid_from, current_date - 10) WHERE unit_id = $1`, y.unit)
	if got := y.show(reader, reading{CardNumber: "5555"}); got != "see_guard" {
		t.Errorf("after moving out: %q", got)
	}
	if got := y.reports(reader); got != "let_in ignored:twice ask_guard:unknown ask_guard:blocked ask_guard:left" {
		t.Errorf("recorded: %s", got)
	}
	if got := data[[]security.Card](y.boss.do("GET", y.in("access-cards"), nil).want(200)); len(got) != 2 || got[0].Status != "left" || got[1].Status != "blocked" {
		t.Errorf("unexpected list: %+v", got)
	}
}

func TestPlatesAreOnlyRecognised(t *testing.T) {
	t.Parallel()
	y := newYard(t)
	barrier := y.connect("barrier", "Main barrier")
	y.admin.do("POST", y.in("connected-devices"), object{"kind": "plate_camera", "name": "X", "gate_id": y.main, "direction": "in", "opens_id": barrier.ID}).want(422)
	camera := y.connect("plate_camera", "Entry camera")
	y.exec(`INSERT INTO resident.vehicles (tenant_id, society_id, resident_id, unit_id, kind, registration, created_by) VALUES ($1, $2, $3, $4, 'car', 'KA01AB1234', $5)`,
		y.tenant, y.society, y.ritaRecord, y.unit, y.ritaPerson.ID)
	y.invite(object{"registration": "KA05MN1111"})
	y.invite(object{"registration": "KA05MN2222", "first_day": iso(time.Now().AddDate(0, 0, 5)), "last_day": iso(time.Now().AddDate(0, 0, 5))})
	for _, plate := range []string{"ka 01 ab 1234", "KA05MN1111", "KA05MN2222", "DL09XX7777"} {
		if got := y.show(camera, reading{Plate: plate}); got != "recorded" {
			t.Errorf("%s: %q", plate, got)
		}
	}
	if got := y.reports(camera); got != "recorded recorded ignored:unknown ignored:unknown" {
		t.Errorf("recorded: %s", got)
	}
	// Of strangers, not even the plate is kept. The digits alone also stand in random IDs.
	if scalar[bool](y.env, `SELECT EXISTS (SELECT 1 FROM integrations.device_events e WHERE e::text ILIKE '%XX7777%')`) || strings.Contains(y.log.String(), "XX7777") {
		t.Error("the plate of a stranger was kept")
	}
	seen := data[integration.AtGate](y.guard.do("GET", y.at(y.main, "connected-devices"), nil).want(200)).Seen
	if len(seen) != 2 || *seen[0].About != "Meera Shah, KA05MN1111" || *seen[1].About != "KA01AB1234" || *seen[1].Unit != "A-101" {
		t.Errorf("the guard sees %+v", seen)
	}
	if n := scalar[int](y.env, `SELECT count(*) FROM integrations.device_commands`); n != 0 {
		t.Error("a plate opened the barrier")
	}
}

func TestOpeningABarrier(t *testing.T) {
	t.Parallel()
	y := newYard(t)
	barrier := y.connect("barrier", "Main barrier")
	open := func(c *client, key string) response {
		c.header.Set("Idempotency-Key", key)
		return c.do("POST", dev(barrier.ID, "open"), object{})
	}
	last := func() integration.Opening {
		y.t.Helper()
		return *data[integration.AtGate](y.guard.do("GET", y.at(y.main, "connected-devices"), nil).want(200)).Barriers[0].Last
	}
	open(y.other, "a").want(404) // Works at the other gate.
	open(y.rita, "a").want(403)
	open(y.admin, "a").want(403)

	first := data[created](open(y.guard, "a").want(201)).ID
	if again := data[created](open(y.guard, "a").want(201)).ID; again != first || last().Status != "waiting" {
		t.Fatal("the same press opened twice")
	}
	y.exchange(barrier)
	if y.exchange(barrier); barrier.Opened != 1 || last().Status != "done" {
		t.Fatalf("opened %d times, status %s", barrier.Opened, last().Status)
	}
	if n := scalar[int](y.env, `SELECT count(*) FROM audit.audit_events WHERE action = 'security.barrier.open' AND actor_user_id = $1 AND resource_id = $2`, y.guardPerson.ID, barrier.ID); n != 1 {
		t.Errorf("%d audit events", n)
	}

	// It says why it could not. The first answer stays.
	barrier.Broken = "jammed"
	open(y.boss, "b").want(201)
	y.exchange(barrier)
	y.exchange(barrier)
	if got := last(); got.Status != "failed" || *got.Reason != "jammed" {
		t.Errorf("unexpected: %+v", got)
	}
	barrier.Broken = ""
	// Another device cannot answer for it.
	id := data[created](open(y.guard, "c").want(201)).ID
	second := y.connect("barrier", "Second")
	second.Results = append(second.Results, integration.Result{CommandID: id, Done: true, At: time.Now()})
	y.exchange(second)
	if got := last(); got.Status != "waiting" {
		t.Errorf("answered by another device: %+v", got)
	}
	// Time is over. The barrier must not move any more.
	y.exec(`ALTER TABLE integrations.device_commands DISABLE TRIGGER append_only`)
	y.exec(`UPDATE integrations.device_commands SET created_at = now() - interval '20 seconds', expires_at = now() - interval '5 seconds' WHERE id = $1`, id)
	y.exec(`UPDATE integrations.device_commands SET created_at = now() - interval '1 minute' WHERE id <> $1`, id)
	if y.exchange(barrier); barrier.Opened != 1 || last().Status != "no_answer" {
		t.Errorf("opened %d times, status %s", barrier.Opened, last().Status)
	}

	// While it waits for a command, it hears at once.
	heard := make(chan error, 1)
	start := time.Now()
	go func() {
		_, err := barrier.Exchange(t.Context(), 10*time.Second)
		heard <- err
	}()
	time.Sleep(300 * time.Millisecond)
	open(y.guard, "d").want(201)
	must(t, <-heard)
	if barrier.Opened != 2 || time.Since(start) > 5*time.Second {
		t.Errorf("opened %d times after %s", barrier.Opened, time.Since(start))
	}

	// The guard does not wait for one that has gone silent, and one without a shift opens nothing.
	y.exec(`UPDATE integrations.devices SET last_seen_at = now() - interval '3 minutes' WHERE id = $1`, barrier.ID)
	open(y.guard, "e").wantCode(409, "NO_ANSWER")
	y.exchange(barrier)
	y.guard.do("POST", "/me/shift/end", object{"handover_note": ""}).want(204)
	open(y.guard, "f").wantCode(409, "NO_SHIFT")
	y.guard.do("GET", y.at(y.main, "connected-devices"), nil).wantCode(409, "NO_SHIFT")
	open(y.boss, "g").want(201)
	// Removing it takes back what it has not heard yet.
	y.admin.do("DELETE", dev(barrier.ID), nil).want(204)
	_, err := barrier.Exchange(t.Context(), 0)
	refusedWith(t, err, 401, "DEVICE_UNKNOWN")
}

// TestAFailureLeavesNothingBehind breaks the last step of letting somebody in. Nothing of it may stay, and
// when the device tries again, it happens once.
func TestAFailureLeavesNothingBehind(t *testing.T) {
	t.Parallel()
	y := newYard(t)
	_, reader := y.barrier("code_reader")
	code := y.invite()
	y.exec(`CREATE FUNCTION break() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE 'broken'; END $$`)
	y.exec(`CREATE TRIGGER break BEFORE INSERT ON integrations.device_commands FOR EACH ROW EXECUTE FUNCTION break()`)
	other := y.connect("sensor", "Tank", object{"gate_id": nil, "place": "Roof"})
	reader.Notice(reading{Token: "nonsense"})
	reader.Notice(reading{Token: code.Token})
	if got := y.exchange(reader); got != "see_guard try_again" {
		t.Fatalf("the device hears %q", got)
	}
	left := func() string {
		return scalar[string](y.env, `SELECT concat_ws(' ', (SELECT count(*) FROM security.visits), (SELECT count(*) FROM security.gate_events WHERE kind = 'entered'),
			(SELECT count(*) FROM integrations.device_events), (SELECT count(*) FROM audit.audit_events WHERE action = 'visitor.visit.entered'))`)
	}
	if got := left(); got != "0 0 1 0" {
		t.Fatalf("something stayed: %s", got)
	}
	// Meanwhile the guard and the other devices go on.
	if got := y.show(other, reading{Note: "Tank is low", Alarm: true}); got != "recorded" {
		t.Errorf("the sensor hears %q", got)
	}
	y.exec(`DROP TRIGGER break ON integrations.device_commands`)
	if got := y.exchange(reader); got != "welcome" || left() != "1 1 3 1" {
		t.Errorf("the device hears %q: %s", got, left())
	}
}

// brand is a make of device with a language of its own, and with bugs.
type brand struct{}

func (brand) Capabilities(string) adapter.Capabilities {
	return adapter.Capabilities{Reads: []string{adapter.Code}, Opens: true}
}

func (brand) Read(_ string, message json.RawMessage) (adapter.Reading, error) {
	var in struct{ QR, Tag string }
	if json.Unmarshal(message, &in) != nil || in.QR+in.Tag == "" {
		return adapter.Reading{}, adapter.ErrUnreadable
	}
	if in.Tag != "" {
		return adapter.Reading{Kind: adapter.Card, Value: in.Tag}, nil // It never said that it could.
	}
	return adapter.Reading{Kind: adapter.Code, Value: in.QR}, nil
}

func (brand) Write(c adapter.Open) (json.RawMessage, error) {
	return json.RawMessage(fmt.Sprintf(`{"cmd":"RAISE","ref":%q}`, c.ID)), nil
}

func TestAnotherMakeNeedsOnlyAnAdapter(t *testing.T) {
	t.Parallel()
	y := newYard(t)
	key := bytes.Repeat([]byte{1}, 32)
	box, err := secure.NewBox(key)
	must(t, err)
	signer, err := secure.NewSigner(key)
	must(t, err)
	makes := adapter.Known()
	makes["brand"] = brand{}
	service := integration.NewService(y.db, box, signer, security.NewService(y.db, box, signer, false), makes, slog.New(slog.NewTextHandler(io.Discard, nil)))
	barrier, reader := y.barrier("code_reader")
	y.exec(`UPDATE integrations.devices SET make = 'brand'`)
	send := func(d *simulator.Device, events ...string) integration.Reply {
		t.Helper()
		in := integration.Report{RequestID: uuid.New(), SentAt: time.Now()}
		for _, e := range events {
			in.Events = append(in.Events, integration.DeviceEvent{ID: uuid.New(), At: time.Now(), Data: json.RawMessage(e)})
		}
		payload, _ := json.Marshal(in)
		message, err := d.Sign(payload)
		must(t, err)
		out, err := service.Exchange(t.Context(), message)
		must(t, err)
		var reply integration.Reply
		must(t, json.Unmarshal([]byte(out.Payload), &reply))
		return reply
	}
	got := send(reader, `{"QR":"`+y.invite().Token+`"}`, `{"Tag":"04A3"}`, `"rubbish"`, `null`)
	if a := got.Answers; a[0].Answer != "welcome" || a[1].Answer != "refused" || a[2].Answer != "refused" || a[3].Answer != "refused" {
		t.Errorf("unexpected answers: %+v", a)
	}
	if c := send(barrier).Commands; len(c) != 1 || !strings.Contains(string(c[0]), "RAISE") {
		t.Errorf("unexpected commands: %s", c)
	}
	// The server that does not know this make stores nothing and keeps the devices waiting.
	if got := y.show(reader, reading{Token: "x"}); got != "try_again" {
		t.Errorf("without the adapter: %q", got)
	}
}

func TestAttendanceMachine(t *testing.T) {
	t.Parallel()
	h := newWorkplace(t)
	y := &yard{&site{env: h.env, tenant: h.tenant, society: h.society}, h.admin}
	d := y.connect("attendance", "Clock", object{"gate_id": nil, "place": "Office"})
	number := scalar[int32](h.env, `SELECT number FROM hr.employees WHERE id = $1`, h.malaID)
	at := func(ago time.Duration, r reading) { r.StaffNumber = number; d.NoticeAt(time.Now().Add(-ago), r) }

	// It was offline for a day and sends everything at once. The answer gets lost.
	at(26*time.Hour, reading{})
	at(26*time.Hour-time.Minute, reading{}) // Twice, to be sure.
	at(18*time.Hour, reading{})
	at(2*time.Hour, reading{Direction: "in"})
	at(90*24*time.Hour, reading{})
	d.Notice(reading{StaffNumber: 999})
	d.LoseAnswers = 1
	_, _ = d.Exchange(t.Context(), 0)
	if got := y.exchange(d); got != "recorded recorded recorded recorded refused refused" {
		t.Fatalf("it hears %q", got)
	}
	if got := scalar[string](h.env, `SELECT string_agg(kind, ' ' ORDER BY happened_at) FROM hr.attendance_events WHERE employee_id = $1 AND source = 'device' AND device_id = $2 AND recorded_by IS NULL`, h.malaID, d.ID); got != "in out in" {
		t.Errorf("recorded: %s", got)
	}
	if got := y.reports(d); got != "recorded ignored:twice recorded recorded refused:too_old refused:unknown" {
		t.Errorf("reported: %s", got)
	}
	log := data[[]integration.Event](h.hari.do("GET", dev(d.ID, "events"), nil).want(200))
	if *log[0].Note != "999" || *log[2].About != "Mala" {
		t.Errorf("the staff manager sees %+v", log)
	}
	h.hari.do("GET", "/employees/"+h.malaID.String(), nil).want(200)
	// It is no reader, whatever it sends.
	if got := y.show(d, reading{CardNumber: "04A39F77C1"}); got != "refused" {
		t.Errorf("a card at the clock: %q", got)
	}
}

func TestSilentDevicesAreNoticed(t *testing.T) {
	t.Parallel()
	y := newYard(t)
	barrier := y.connect("barrier", "Main barrier")
	clock := y.connect("attendance", "Clock", object{"gate_id": nil, "place": "Office"})
	y.register("barrier", "Never connected")
	watch := func(minutes int) {
		t.Helper()
		if minutes > 0 {
			y.exec(`UPDATE integrations.devices SET last_seen_at = now() - make_interval(mins => $1) WHERE last_seen_at IS NOT NULL`, minutes)
		}
		must(t, y.db.SystemTx(t.Context(), func(q *dbgen.Queries) error { return y.jobs.Watch(t.Context(), q) }))
		y.work()
	}
	heard := func(c *client, title string) int {
		t.Helper()
		return strings.Count(strings.Join(titles(inbox(c)), "|")+"|", title+"|")
	}
	const silent = " does not answer. Until it does, carry on by hand"
	watch(9)
	if heard(y.boss, "Main barrier"+silent) != 0 {
		t.Fatal("told too early")
	}
	watch(11)
	watch(0)
	if n := heard(y.boss, "Main barrier"+silent); n != 1 || heard(y.boss, "Clock"+silent) != 0 {
		t.Errorf("the supervisor hears of the barrier %d times: %v", n, titles(inbox(y.boss)))
	}
	// Nobody manages staff here, so the office hears of the clock, and only of that.
	if a, b := heard(y.admin, "Clock"+silent), heard(y.admin, "Main barrier"+silent); a != 1 || b != 0 {
		t.Errorf("the office hears of the clock %d times and of the barrier %d times", a, b)
	}
	if len(y.sentTo("sunil")) != 1 {
		t.Errorf("mails: %v", y.sentTo("sunil"))
	}
	if got := data[integration.Device](y.boss.do("GET", dev(barrier.ID), nil).want(200)).Status; got != "silent" {
		t.Errorf("it is %s", got)
	}

	jammed := "jammed"
	barrier.Fault = &jammed
	y.exchange(barrier)
	y.exchange(barrier)
	barrier.Fault = nil
	y.exchange(barrier)
	barrier.Fault = &jammed // It comes and goes.
	y.exchange(barrier)
	y.exchange(clock)
	y.work()
	if a, b := heard(y.boss, "Main barrier answers again"), heard(y.boss, "Main barrier is jammed"); a != 1 || b != 1 {
		t.Errorf("told %d times that it is back and %d times that it is jammed", a, b)
	}
	if got := data[integration.Device](y.boss.do("GET", dev(barrier.ID), nil).want(200)); got.Status != "faulty" || *got.Fault != "jammed" {
		t.Errorf("unexpected: %+v", got)
	}
}

func TestDevicesCannotFloodTheServer(t *testing.T) {
	t.Parallel()
	y := newYard(t)
	d := y.connect("sensor", "Tank", object{"gate_id": nil, "place": "Roof"})
	for range 350 {
		d.Notice(reading{Note: "Full"})
	}
	d.Notice(reading{Note: strings.Repeat("x", 101)})
	for range 3 {
		if got := y.exchange(d); strings.Count(got, "recorded") != 100 {
			t.Fatalf("it hears %q", got)
		}
	}
	_, err := d.Exchange(t.Context(), 0)
	refusedWith(t, err, 429, "TOO_MANY_EVENTS")
	y.exec(`ALTER TABLE integrations.device_events DISABLE TRIGGER append_only`)
	y.exec(`UPDATE integrations.device_events SET received_at = received_at - interval '2 minutes'`)
	if got := y.exchange(d); strings.Count(got, "recorded") != 50 || !strings.HasSuffix(got, " refused") {
		t.Errorf("it hears %q", got)
	}

	// A suspension does not stop what opens a gate. A plan without devices does.
	y.exec(`UPDATE platform.societies SET status = 'suspended' WHERE id = $1`, y.society)
	if got := y.exchange(d); strings.Contains(got, "NOT_IN_USE") {
		t.Errorf("it hears %q", got)
	}
	y.exec(`DELETE FROM platform.subscription_entitlements WHERE module = 'devices'`)
	_, err = d.Exchange(t.Context(), 0)
	refusedWith(t, err, 403, "NOT_IN_USE")
}

func TestCamerasOfAnIncident(t *testing.T) {
	t.Parallel()
	y := newYard(t)
	camera, _ := y.register("camera", "Garage camera", object{"gate_id": nil, "place": "Garage"})
	barrier, _ := y.register("barrier", "Main barrier")
	id := data[created](y.guard.do("POST", y.in("incidents"), object{"gate_id": y.main, "category": "theft", "title": "Bicycle", "description": "It is gone."}).want(201)).ID
	path := "/incidents/" + id.String()
	in := object{"camera_id": camera, "seen_at": time.Now().Add(-time.Hour), "note": " Two people "}
	y.guard.do("POST", path+"/cameras", in).want(403)
	y.boss.do("POST", path+"/cameras", with(in, object{"camera_id": barrier})).want(422)
	y.boss.do("POST", path+"/cameras", with(in, object{"seen_at": time.Now().Add(time.Hour)})).want(422)
	y.boss.do("POST", path+"/cameras", in).want(204)
	got := data[security.Incident](y.boss.do("GET", path, nil).want(200))
	if len(got.Seen) != 1 || got.Seen[0].CameraName != "Garage camera" || *got.Seen[0].Note != "Two people" || len(got.Cameras) != 1 {
		t.Errorf("unexpected: %+v", got)
	}
	if got := data[security.Incident](y.guard.do("GET", path, nil).want(200)); len(got.Seen) != 1 || len(got.Cameras) != 0 {
		t.Errorf("the guard sees %+v", got)
	}
}
