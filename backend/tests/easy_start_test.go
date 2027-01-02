package tests

import (
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/finance"
	"github.com/pradiptac/socman/backend/internal/support"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// What came with phase 26: reports of problems, the guide for a new society, lower bills and links for shops, readings from a
// file, and a copy of what is stored about a person.

func TestProblemReports(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tenant := e.tenant("acme")
	lake, palm := e.society(tenant, "lake"), e.society(tenant, "palm")
	writer := e.societyPerson("rina", tenant, lake, "resident")
	rina := e.signIn(writer)
	office := e.signIn(e.societyPerson("sam", tenant, lake, "secretary"))
	neighbour := e.signIn(e.societyPerson("nora", tenant, palm, "secretary"))
	hari := e.signIn(e.platformPerson("hari", "platform_support"))
	list := "/societies/" + lake.String() + "/problems"

	rina.do("POST", "/me/problems", object{"page": "/bills", "words": " "}).want(422)
	for _, page := range []string{"bills", "//elsewhere.example/sign-in", `/\elsewhere.example`, "/bills\n"} {
		rina.do("POST", "/me/problems", object{"page": page, "words": "x"}).want(422)
	}
	hari.do("POST", "/me/problems", object{"page": "/", "words": "x"}).wantCode(409, "NO_WORKSPACE")
	id := data[created](rina.do("POST", "/me/problems", object{"page": "/bills?token=secret#more", "words": "The sum is wrong"}).want(201)).ID
	path := "/problems/" + id.String()
	if got := scalar[string](e, `SELECT page FROM platform.problem_reports`); got != "/bills" {
		t.Errorf("the screen is stored as %q", got)
	}
	if n := scalar[int](e, `SELECT count(*) FROM audit.audit_events WHERE metadata::text LIKE '%sum is wrong%' OR metadata::text LIKE '%secret%'`); n != 0 {
		t.Error("the words of the report are in the audit trail")
	}
	picture := "/me/problems/" + id.String() + "/picture"
	office.upload("POST", picture, "x.jpg", photo(t)).want(404)
	rina.upload("POST", picture, "x.pdf", []byte("%PDF-1.7")).want(422)
	rina.upload("POST", picture, "x.jpg", photo(t)).want(204)
	rina.upload("POST", picture, "x.jpg", photo(t)).wantCode(409, "TOO_LATE")
	e.work()
	if got := e.sentTo("sam"); !slices.Contains(got, "lake: Somebody reported a problem with the application") {
		t.Errorf("the office was told %v", got)
	}

	rina.do("GET", list, nil).want(403)
	neighbour.do("GET", list, nil).want(404)
	neighbour.do("POST", path+"/close", object{"answer": "Done"}).want(404)
	neighbour.do("GET", path+"/picture", nil).want(404)
	if got := data[[]support.Problem](office.do("GET", list+"?open=true", nil).want(200)); len(got) != 1 || !got[0].HasPicture || got[0].Words != "The sum is wrong" {
		t.Fatalf("the office sees %+v", got)
	}
	office.do("GET", path+"/picture", nil).want(200)

	// We see nothing until the office passes it on, and then not who wrote it.
	hari.do("POST", "/platform"+path+"/answer", object{"answer": "Hello"}).want(404)
	if got := data[[]support.PassedProblem](hari.do("GET", "/platform/problems", nil).want(200)); len(got) != 0 {
		t.Errorf("we see %+v", got)
	}
	office.do("POST", path+"/pass-on", object{"note": "Please look"}).want(204)
	office.do("POST", path+"/pass-on", object{}).wantCode(409, "PASSED_ON")
	res := hari.do("GET", "/platform/problems?open=true", nil).want(200)
	if got := data[[]support.PassedProblem](res); len(got) != 1 || got[0].HasPicture || strings.Contains(strings.ToLower(string(res.body)), "rina") {
		t.Errorf("we see %s", res.body)
	}
	hari.do("GET", "/platform"+path+"/picture", nil).want(404)
	hari.do("POST", "/platform"+path+"/answer", object{"answer": "It is mended"}).want(204)
	hari.do("POST", "/platform"+path+"/answer", object{"answer": "Again"}).wantCode(409, "CLOSED")
	office.do("POST", path+"/close", object{"answer": "Please look again"}).want(204)
	office.do("POST", path+"/close", object{"answer": "Twice"}).wantCode(409, "CLOSED")
	mine := data[[]support.MyProblem](rina.do("GET", "/me/problems", nil).want(200))
	if len(mine) != 1 || mine[0].Status != "closed" || mine[0].Answer == nil || *mine[0].Answer != "Please look again" {
		t.Errorf("the person who wrote it sees %+v", mine)
	}
	e.work()
	if got := e.sentTo("rina"); !slices.Contains(got, "lake: The office answered your report about a problem") {
		t.Errorf("the person was told %v", got)
	}

	// With the picture, when the office says so.
	second := data[created](rina.do("POST", "/me/problems", object{"page": "/", "words": "Look"}).want(201)).ID.String()
	office.do("POST", "/problems/"+second+"/pass-on", object{"with_picture": true}).want(422)
	rina.upload("POST", "/me/problems/"+second+"/picture", "x.jpg", photo(t)).want(204)
	office.do("POST", "/problems/"+second+"/pass-on", object{"with_picture": true}).want(204)
	hari.do("GET", "/platform/problems/"+second+"/picture", nil).want(200)

	// From the workspace of the account it comes to us at once, and our answer goes straight back.
	tara := e.signIn(e.tenantPerson("tara", tenant, "tenant_admin"))
	tara.enter("tenant", &tenant, nil).want(200)
	direct := data[created](tara.do("POST", "/me/problems", object{"page": "/societies", "words": "No button"}).want(201)).ID.String()
	hari.do("POST", "/platform/problems/"+direct+"/answer", object{"answer": "There is one now"}).want(204)
	if got := data[[]support.MyProblem](tara.do("GET", "/me/problems", nil).want(200)); len(got) != 1 || got[0].Answer == nil || got[0].Status != "closed" {
		t.Errorf("the administrator sees %+v", got)
	}

	e.exec(`INSERT INTO platform.problem_reports (tenant_id, society_id, reported_by, page, words) SELECT $1, $2, $3, '/', 'x' FROM generate_series(1, 18)`, tenant, lake, writer.ID)
	rina.do("POST", "/me/problems", object{"page": "/", "words": "One more"}).wantCode(409, "TOO_MANY")
}

func TestSetupGuide(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	admin := h.signIn(h.societyPerson("sam", h.tenant, h.society, "society_admin"))
	path := h.in("setup")
	step := func(code string) tenancy.SetupStep {
		t.Helper()
		all := data[[]tenancy.SetupStep](admin.do("GET", path, nil).want(200))
		i := slices.IndexFunc(all, func(s tenancy.SetupStep) bool { return s.Code == code })
		if i < 0 {
			t.Fatalf("there is no step %s in %+v", code, all)
		}
		return all[i]
	}
	h.omana.do("GET", path, nil).want(403)
	for code, want := range map[string]string{
		"homes": "done", "people": "done", "team": "done", "gates": "open", "guards": "open", "emergency_numbers": "open", "money_accounts": "done", "charges": "open",
		"opening_balances": "open", "first_bills": "open", "invitations": "done",
	} {
		if got := step(code); got.Status != want {
			t.Errorf("%s is %+v, not %s", code, got, want)
		}
	}
	h.unit(h.tenant, h.society, "A-103")
	if got := step("people"); got.Status != "open" || got.Missing != 1 {
		t.Errorf("a home without an owner: %+v", got)
	}
	skip := func(c *client, code string, on bool) response {
		return c.do("POST", path+"/skip", object{"code": code, "skipped": on})
	}
	skip(h.accountant, "people", true).want(403)
	skip(admin, "x", true).want(422)
	skip(admin, "people", true).want(204)
	skip(admin, "people", true).want(204)
	skip(admin, "homes", true).want(204)
	if step("people").Status != "skipped" || step("homes").Status != "done" {
		t.Error("a step that is done counts as skipped, or the other way round")
	}
	skip(admin, "people", false).want(204)
	if step("people").Status != "open" {
		t.Error("the step was not taken up again")
	}
	h.charge("Maintenance", 10000)
	h.send(h.prepare(0))
	if step("charges").Status != "done" || step("first_bills").Status != "done" || step("opening_balances").Status != "open" {
		t.Error("the bills of the first month do not count")
	}
	h.exec(`DELETE FROM platform.subscription_entitlements WHERE tenant_id = $1 AND module = 'gate'`, h.tenant)
	all := data[[]tenancy.SetupStep](admin.do("GET", path, nil).want(200))
	if slices.ContainsFunc(all, func(s tenancy.SetupStep) bool { return s.Code == "gates" }) {
		t.Error("the guide names a part that the society does not have")
	}
}

// shopBill sends a shop a bill with two lines and a tax.
func (h *till) shopBill(name string) (payer, bill uuid.UUID) {
	h.t.Helper()
	payer = data[created](h.accountant.do("POST", h.of("payers"), object{"name": name, "kind": "shop", "address": "Gate 1"}).want(201)).ID
	run := data[created](h.accountant.do("POST", h.of("payer-runs"), object{"payer_id": payer, "title": "Rent", "issue_on": iso(h.today), "lines": []object{
		{"description": "Rent", "account_id": h.account["4900"], "amount_minor": 50_000}, {"description": "Water", "account_id": h.account["4100"], "amount_minor": 20_000},
	}}).want(201)).ID
	h.treasurer.do("POST", others(run, "approve"), nil).want(204)
	return payer, scalar[uuid.UUID](h.env, `SELECT id FROM finance.payer_bills WHERE run_id = $1`, run)
}

func TestLowerBillOfShop(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	_, id := h.shopBill("Corner shop")
	_, other := h.shopBill("Bakery")
	bill := func(id uuid.UUID) finance.PayerBill {
		t.Helper()
		return data[finance.PayerBill](h.accountant.do("GET", "/payer-bills/"+id.String(), nil).want(200))
	}
	b := bill(id)
	rent, water := b.Lines[0].ID, b.Lines[1].ID
	lower := func(c *client, lines ...object) response {
		return c.do("POST", h.of("corrections"), object{"kind": "payer_credit", "subject_id": id, "reason": "Closed for a week", "lines": lines})
	}
	off := func(line uuid.UUID, minor int) object { return object{"line_id": line, "amount_minor": minor} }
	lower(h.president, off(rent, 1)).want(403)
	lower(h.accountant).want(422)
	lower(h.accountant, off(rent, 50_001)).want(422)
	lower(h.accountant, off(bill(other).Lines[0].ID, 1)).want(422)
	first := data[created](lower(h.accountant, off(rent, 10_000), off(water, 5_000)).want(201)).ID
	if b := bill(id); b.CreditedMinor != 0 || b.CorrectionID == nil || h.on("1150") != 140_000 {
		t.Errorf("a wish has already lowered the bill: %+v", b)
	}
	h.accountant.do("POST", decide(first, "approve"), nil).want(403)
	if got := atOnce(func() response { return h.treasurer.do("POST", decide(first, "approve"), nil) }, func() response { return h.treasurer.do("POST", decide(first, "approve"), nil) }); got[204] != 1 {
		t.Fatalf("approved twice at once: %v", got)
	}
	b = bill(id)
	if b.CreditedMinor != 15_000 || b.OpenMinor != 55_000 || b.Lines[0].CreditedMinor != 10_000 || len(b.Reductions) != 1 || h.on("1150") != 125_000 || h.on("4900") != -90_000 || h.on("4100") != -35_000 {
		t.Errorf("after it was lowered: %+v, others owe %d, income %d and %d", b, h.on("1150"), h.on("4900"), h.on("4100"))
	}
	h.accountant.do("POST", h.of("corrections"), object{"kind": "payer_bill", "subject_id": id, "reason": "Wrong"}).wantCode(409, "REDUCED")
	lower(h.accountant, off(rent, 40_001)).want(422)

	// What was paid meanwhile stays paid: the second wish can no longer be granted.
	second := data[created](lower(h.accountant, off(rent, 40_000)).want(201)).ID
	pay := func(minor int) response {
		return h.accountant.do("POST", "/payer-bills/"+id.String()+"/payments", object{"money_account_id": h.bank, "method": "transfer", "received_on": iso(h.today), "amount_minor": minor})
	}
	pay(55_001).want(422)
	pay(20_000).want(201)
	if s := h.treasurer.do("POST", decide(second, "approve"), nil).status; s != 409 {
		t.Errorf("the bill went below what was paid: %d", s)
	}
	h.treasurer.do("POST", decide(second, "reject"), object{"reason": "Paid"}).want(204)
	third := data[created](lower(h.accountant, off(rent, 35_000)).want(201)).ID
	h.treasurer.do("POST", decide(third, "approve"), nil).want(204)
	if b := bill(id); b.OpenMinor != 0 || b.CreditedMinor != 50_000 || b.PaidMinor != 20_000 {
		t.Errorf("at the end: %+v", b)
	}
}

func TestLinkToBillsOfShop(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	payer, id := h.shopBill("Corner shop")
	_, other := h.shopBill("Bakery")
	path := "/payers/" + payer.String()
	h.omana.do("POST", path+"/link", nil).want(403)
	h.president.do("POST", path+"/link", nil).want(403)
	link := data[finance.NewPayerLink](h.accountant.do("POST", path+"/link", nil).want(200))
	if left := time.Until(link.ExpiresAt); left < 89*24*time.Hour || left > 90*24*time.Hour {
		t.Errorf("the link works for %s", left)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM finance.payer_links WHERE token_hash = sha256($1::bytea)`, []byte(link.Token)); n != 1 {
		t.Error("the link is not stored as a hash")
	}
	shop := h.client()
	look := func(token string) response { return shop.do("POST", "/bill-links/look", object{"token": token}) }
	open := func(token string, bill uuid.UUID) response {
		return shop.do("POST", "/bill-links/bill", object{"token": token, "bill_id": bill})
	}
	all := data[finance.OwnBills](look(link.Token).want(200))
	if all.Payer != "Corner shop" || len(all.Bills) != 1 || all.Bills[0].ID != id || all.OpenMinor != 70_000 {
		t.Errorf("the shop sees %+v", all)
	}
	res := open(link.Token, id).want(200)
	if got := data[finance.OwnBill](res); len(got.Lines) != 2 || got.Issuer.Name != "Lake Owners Association" {
		t.Errorf("the bill: %+v", got)
	}
	for _, secret := range []string{"account_name", "entry_id", "money_account", "run_id", "created_by"} {
		if strings.Contains(string(res.body), secret) {
			t.Errorf("the shop can read %s", secret)
		}
	}
	open(link.Token, other).want(404)
	open(link.Token, uuid.New()).want(404)
	look("").wantCode(404, "LINK_UNKNOWN")
	look("x").wantCode(404, "LINK_UNKNOWN")
	if p := data[finance.Payer](h.accountant.do("GET", path, nil).want(200)); p.Link == nil || p.Link.LastOpenedAt == nil || p.Link.CreatedBy == "" {
		t.Errorf("the office sees %+v", p.Link)
	}

	// A new link stops the old one. Nobody reads anything with one that was stopped, is too old, or belongs to a society that left.
	next := data[finance.NewPayerLink](h.accountant.do("POST", path+"/link", nil).want(200))
	look(link.Token).wantCode(404, "LINK_UNKNOWN")
	look(next.Token).want(200)
	h.exec(`UPDATE platform.societies SET status = 'suspended' WHERE id = $1`, h.society)
	look(next.Token).wantCode(404, "LINK_UNKNOWN")
	h.exec(`UPDATE platform.societies SET status = 'active' WHERE id = $1`, h.society)
	h.exec(`UPDATE finance.payer_links SET expires_at = now() - interval '1 second' WHERE stopped_at IS NULL`)
	look(next.Token).wantCode(404, "LINK_UNKNOWN")
	h.exec(`UPDATE finance.payer_links SET expires_at = now() + interval '1 day' WHERE stopped_at IS NULL`)
	look(next.Token).want(200)
	h.accountant.do("POST", path+"/link/stop", nil).want(204)
	h.accountant.do("POST", path+"/link/stop", nil).want(204)
	look(next.Token).wantCode(404, "LINK_UNKNOWN")
	for range 130 {
		if s := look("guess").status; s == 429 {
			return
		}
	}
	t.Error("somebody can guess links without end")
}

func TestUploadOfReadings(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	meter := data[created](h.treasurer.do("POST", h.of("meters"), object{"name": "Water", "measure": "kL"}).want(201)).ID
	path := func(day time.Time, save bool) string {
		return fmt.Sprintf("/meters/%s/uploads/readings?read_on=%s&save=%v", meter, iso(day), save)
	}
	count := func() int { return scalar[int](h.env, `SELECT count(*) FROM finance.meter_readings`) }
	h.president.csv(path(h.start, true), "Unit,Reading", "A-101,1").want(403)
	h.omana.csv(path(h.start, true), "Unit,Reading", "A-101,1").want(403)
	h.accountant.csv("/meters/"+meter.String()+"/uploads/readings", "Unit,Reading", "A-101,1").want(422)
	h.accountant.csv(path(h.today.AddDate(0, 0, 1), true), "Unit,Reading", "A-101,1").want(422)

	bad := data[report](h.accountant.csv(path(h.start, true), "Flat,Current reading", "A-101,12.3456", "Z-9,5", "A-102,", "A-102,7", "A-102,8").want(200))
	if bad.Saved || len(bad.Problems) != 5 || count() != 0 {
		t.Errorf("saved %v, %d readings:\n%s", bad.Saved, count(), bad.mistakes())
	}
	checked := data[report](h.accountant.csv(path(h.start, false), "Unit,Reading", "A-101,112.505", "A-102,7").want(200))
	if checked.Saved || checked.Brings["readings"] != 2 || len(checked.Problems) != 0 || count() != 0 {
		t.Errorf("only looked at: %+v", checked)
	}
	if got := data[report](h.accountant.csv(path(h.start, true), "Unit,Reading", "A-101,112.505", "A-102,7").want(200)); !got.Saved || count() != 2 {
		t.Errorf("not saved: %s", got.mistakes())
	}
	if got := scalar[int](h.env, `SELECT reading_milli FROM finance.meter_readings WHERE unit_id = $1`, h.a1); got != 112_505 {
		t.Errorf("the meter shows %d", got)
	}
	// Less than before is a mistake of its row, unless the meter is new.
	next := h.start.AddDate(0, 1, 0)
	less := data[report](h.accountant.csv(path(next, true), "Unit,Reading", "A-102,9", "A-101,3").want(200))
	if less.Saved || len(less.Problems) != 1 || less.Problems[0].Row != 3 || count() != 2 {
		t.Errorf("less than before: %+v", less)
	}
	if got := data[report](h.accountant.csv(path(next, true), "Unit,Reading,New meter", "A-102,9,", "A-101,3,yes").want(200)); !got.Saved || count() != 4 {
		t.Errorf("a new meter: %s", got.mistakes())
	}
}

func TestCopyOfMyData(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	palm := h.env.society(h.tenant, "palm")
	h.charge("Maintenance", 10000)
	h.send(h.prepare(0))
	resident := scalar[uuid.UUID](h.env, `SELECT id FROM resident.residents WHERE user_id = $1`, h.omanaPerson.ID)
	h.exec(`INSERT INTO resident.vehicles (tenant_id, society_id, resident_id, unit_id, kind, registration, created_by) VALUES ($1, $2, $3, $4, 'car', 'MH12AB1234', $5)`, h.tenant, h.society, resident, h.a1, h.omanaPerson.ID)
	h.exec(`INSERT INTO resident.emergency_contacts (tenant_id, society_id, resident_id, name, phone, relationship) VALUES ($1, $2, $3, 'Zubin Contractor', '+919800000000', 'Brother')`, h.tenant, h.society, resident)
	h.resident(h.tenant, palm, "Omana at the palms", &h.omanaPerson)
	h.exec(`UPDATE resident.residents SET display_name = '<b>Omana</b>' WHERE id = $1`, resident)

	h.omana.do("POST", "/me/problems", object{"page": "/visitors", "words": "Nothing happens"}).want(201)
	h.exec(`UPDATE platform.problem_reports SET passed_on_at = now(), passed_on_by = reported_by, our_answer = 'For the office only', answered_by = reported_by, answered_at = now(), answer = 'Words of the office', status = 'closed', closed_by = reported_by, closed_at = now()`)
	h.exec(`INSERT INTO property.move_requests (tenant_id, society_id, unit_id, kind, occupancy_type, planned_on, note, requested_by) VALUES ($1, $2, $3, 'move_in', 'rented', CURRENT_DATE, 'Going to Pune', $4)`, h.tenant, h.society, h.a1, h.omanaPerson.ID)
	// A letter for somebody else in the home keeps quiet about them, and one that they wrote for the office is not here.
	for name, unit := range map[string]uuid.UUID{"<b>Omana</b>|For my bank|A letter": h.a1, "Zubin Contractor|For his hospital|A letter of the home": h.a1, "Kamala|For her school|A letter of the office": h.a2} {
		part := strings.Split(name, "|")
		h.exec(`INSERT INTO organization.letter_templates (tenant_id, society_id, kind, title, body, may_ask, created_by) VALUES ($1, $2, 'other', $3, 'Words', true, $4)`, h.tenant, h.society, part[2], h.omanaPerson.ID)
		h.exec(`INSERT INTO organization.letters (tenant_id, society_id, template_id, unit_id, kind, title, name, details, requested_by)
			SELECT $1, $2, t.id, $3, t.kind, t.title, $4, $5, $7 FROM organization.letter_templates t WHERE t.society_id = $2 AND t.title = $6`, h.tenant, h.society, unit, part[0], part[1], part[2], h.omanaPerson.ID)
	}
	h.omana.do("POST", "/me/data", object{"password": "not this one"}).want(422)
	link := data[document.Download](h.omana.do("POST", "/me/data", object{"password": password}).want(200))
	answer, err := http.Get(link.URL) //nolint:noctx // A test.
	must(t, err)
	body, err := io.ReadAll(answer.Body)
	must(t, err)
	must(t, answer.Body.Close())
	text := string(body)
	for _, want := range []string{"What is stored about you", h.omanaPerson.Email, "A-101", "MH12AB1234", "Omana at the palms", "Brother", "100.00", "Nothing happens", "Going to Pune", "&lt;b&gt;Omana", "Letters that you asked for", "For my bank", "A letter of the home", "<h2>lake</h2>", "<h2>palm</h2>"} {
		if !strings.Contains(text, want) {
			t.Errorf("the file does not say %q", want)
		}
	}
	for _, other := range []string{"Zubin", "+919800000000", "A-102", "Ned", "ned@", "<b>", "office only", "hospital", "Kamala", "school", "letter of the office", "Words of the office"} {
		if strings.Contains(text, other) {
			t.Errorf("the file says %q", other)
		}
	}
	if answer.Header.Get("Content-Disposition") == "" || !strings.Contains(answer.Header.Get("Content-Disposition"), "attachment") {
		t.Errorf("a browser would show the file at the address of the storage: %q", answer.Header.Get("Content-Disposition"))
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.security_events WHERE user_id = $1 AND event_type = 'data_copy'`, h.omanaPerson.ID); n != 1 {
		t.Errorf("%d security events", n)
	}

	h.exec(`UPDATE identity.data_copies SET expires_at = now() - interval '1 minute'`)
	must(t, h.db.SystemTx(t.Context(), func(q queries) error { return h.jobs.RemoveCopies(t.Context(), q) }))
	gone, err := http.Get(link.URL) //nolint:noctx // A test.
	must(t, err)
	must(t, gone.Body.Close())
	if gone.StatusCode == 200 || scalar[int](h.env, `SELECT count(*) FROM identity.data_copies WHERE removed_at IS NULL`) != 0 {
		t.Error("the file is still there")
	}
	// Who sold the home keeps what was theirs.
	h.exec(`UPDATE property.ownerships SET valid_until = $2 WHERE resident_id = $1`, resident, h.today.AddDate(0, 0, 1))
	link = data[document.Download](h.omana.do("POST", "/me/data", object{"password": password}).want(200))
	answer, err = http.Get(link.URL) //nolint:noctx // A test.
	must(t, err)
	body, err = io.ReadAll(answer.Body)
	must(t, err)
	must(t, answer.Body.Close())
	if !strings.Contains(string(body), "Bills for homes that you own") {
		t.Error("the bills are missing")
	}
	for range 3 {
		h.omana.do("POST", "/me/data", object{"password": password}).want(200)
	}
	h.omana.do("POST", "/me/data", object{"password": password}).wantCode(409, "TOO_MANY")
}
