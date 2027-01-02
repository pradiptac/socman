package tests

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/letter"
	"github.com/pradiptac/socman/backend/internal/organization"
	"github.com/pradiptac/socman/backend/internal/overview"
)

// What came with phase 27: letters of the office, papers and attendance of a general meeting, handing over, the calendar and
// the search.

func letterPath(id uuid.UUID, step string) string { return "/letters/" + id.String() + step }

func TestLetters(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	office := h.signIn(h.societyPerson("sam", h.tenant, h.society, "society_admin"))
	templates := h.in("letter-templates")
	wording := object{"kind": "no_dues", "title": "No dues", "body": "{name} owes nothing for {home} at {society} on {date}. {details}", "may_ask": true}
	h.omana.do("POST", templates, wording).want(403)
	h.accountant.do("GET", templates, nil).want(403)
	office.do("POST", templates, with(wording, object{"body": "Dear {nme}"})).want(422)
	dues := data[created](office.do("POST", templates, wording).want(201)).ID
	office.do("POST", templates, with(wording, object{"title": "no  dues"})).want(422)
	if got := data[[]letter.Template](h.omana.do("GET", templates, nil).want(200)); len(got) != 0 {
		t.Errorf("a resident sees a draft: %+v", got)
	}
	ask := func(c *client, unit, template uuid.UUID, more ...object) response {
		return c.do("POST", "/units/"+unit.String()+"/letters", with(object{"template_id": template}, more...))
	}
	ask(h.omana, h.a1, dues).want(422)
	template := "/letter-templates/" + dues.String()
	office.do("POST", template+"/confirm", object{"version": 9}).wantCode(409, "STALE_VERSION")
	office.do("POST", template+"/confirm", object{"version": 1}).want(204)
	if got := data[[]letter.Template](h.omana.do("GET", templates, nil).want(200)); len(got) != 1 || got[0].Body != nil || got[0].ConfirmedBy != nil {
		t.Errorf("a resident sees %+v", got)
	}

	// Somebody who rents cannot ask about the owner's bills, and nobody for the home of another.
	rita := h.person("rita")
	tenant := h.resident(h.tenant, h.society, "Rita", &rita)
	h.lives(h.tenant, h.society, h.a1, tenant, rita)
	renter := h.signIn(rita)
	ask(renter, h.a1, dues).want(422)
	ask(h.ned, h.a1, dues).want(404)

	wish := data[created](ask(h.omana, h.a1, dues, object{"details": "For the bank. {society}"}).want(201)).ID
	ask(h.omana, h.a1, dues).wantCode(409, "ALREADY_WAITING")
	h.work()
	if got := h.sentTo("sam"); !slices.Contains(got, "lake: Somebody asked for a letter: No dues, A-101") {
		t.Errorf("the office was told %v", got)
	}
	for _, c := range []*client{h.ned, renter} {
		c.do("GET", letterPath(wish, ""), nil).want(404)
		c.do("POST", letterPath(wish, "/withdraw"), nil).want(404)
	}
	h.omana.do("POST", letterPath(wish, "/issue"), object{}).want(403)

	// Not while something is unpaid, whoever asks.
	h.charge("Maintenance", 10000)
	h.send(h.prepare(0))
	seen := data[letter.Letter](office.do("GET", letterPath(wish, ""), nil).want(200))
	if seen.DueMinor == nil || *seen.DueMinor != 10000 || seen.Draft == nil || !strings.HasPrefix(*seen.Draft, "Omana owes nothing for A-101 at lake on ") || !strings.HasSuffix(*seen.Draft, "For the bank. {society}") {
		t.Errorf("the office sees %+v", seen)
	}
	if got := data[letter.Letter](h.omana.do("GET", letterPath(wish, ""), nil).want(200)); got.DueMinor != nil || got.Draft != nil || !got.CanWithdraw || got.CanDecide {
		t.Errorf("the owner sees %+v", got)
	}
	office.do("POST", letterPath(wish, "/issue"), object{}).wantCode(409, "STALE_VERSION")
	read := object{"wording_version": *seen.WordingVersion}
	office.do("POST", letterPath(wish, "/issue"), read).wantCode(409, "NOT_PAID")
	h.pay(h.a1, 10000, h.today)
	office.do("POST", letterPath(wish, "/issue"), with(read, object{"valid_until": iso(h.today.AddDate(0, 0, -1))})).want(422)
	office.do("POST", letterPath(wish, "/issue"), with(read, object{"valid_until": iso(h.today.AddDate(0, 1, 0))})).want(204)
	office.do("POST", letterPath(wish, "/issue"), object{}).wantCode(409, "DECIDED")
	h.omana.do("POST", letterPath(wish, "/withdraw"), nil).wantCode(409, "DECIDED")
	done := data[letter.Letter](h.omana.do("GET", letterPath(wish, ""), nil).want(200))
	if done.Number == nil || *done.Number != 1 || done.Body == nil || *done.Body != *seen.Draft || done.CheckCode == nil || done.Status != "issued" {
		t.Fatalf("the letter is %+v", done)
	}

	// Whoever has the paper learns that it is genuine, and nothing of what it says.
	anybody := h.client()
	check := func(code string) response { return anybody.do("POST", "/letter-checks", object{"code": code}) }
	check("x").wantCode(404, "LETTER_UNKNOWN")
	res := check(*done.CheckCode).want(200)
	if got := data[letter.Checked](res); got.State != "valid" || got.Number != 1 || got.Society != "lake" {
		t.Errorf("the check says %+v", got)
	}
	if bytes.Contains(res.body, []byte("Omana")) || bytes.Contains(res.body, []byte("A-101")) {
		t.Errorf("the check tells too much: %s", res.body)
	}

	// New words have to be confirmed again, and do not touch what was issued.
	office.do("PATCH", template, object{"title": "No dues", "body": "New words for {name}", "may_ask": true, "version": 2}).want(204)
	ask(h.ned, h.a2, dues).want(422)
	office.do("POST", template+"/confirm", object{"version": 3}).want(204)
	office.do("PATCH", template, object{"title": "No dues", "body": "New words for {name}", "may_ask": false, "version": 4}).want(204)
	office.do("PATCH", template, object{"title": "No dues letter", "body": "New words for {name}", "may_ask": true, "version": 5}).want(204)
	ask(h.ned, h.a2, dues).want(422)
	office.do("POST", template+"/confirm", object{"version": 6}).want(204)
	second := data[created](ask(office, h.a2, dues, object{"name": "Ned"}).want(201)).ID
	office.do("POST", letterPath(second, "/decline"), object{"reason": " "}).want(422)
	h.pay(h.a2, 10000, h.today)
	// Two at once get two numbers.
	third := data[created](ask(h.ned, h.a2, dues).want(201)).ID
	if got := atOnce(
		func() response {
			return office.copy().do("POST", letterPath(second, "/issue"), object{"body": "Own words", "wording_version": 7})
		},
		func() response {
			return office.copy().do("POST", letterPath(third, "/issue"), object{"body": " New words for Ned\n", "wording_version": 7})
		},
	); got[204] != 2 {
		t.Fatalf("issuing two at once: %v", got)
	}
	if n := scalar[int](h.env, `SELECT count(DISTINCT number) FROM organization.letters WHERE number IN (2, 3)`); n != 2 {
		t.Errorf("%d numbers", n)
	}
	office.do("POST", letterPath(wish, "/cancel"), object{"reason": "A payment came back"}).want(204)
	if got := data[letter.Checked](check(*done.CheckCode).want(200)); got.State != "cancelled" {
		t.Errorf("the check says %+v after it was cancelled", got)
	}
	// A letter without a last day stays valid, and one that had a last day stops after it.
	endless := *data[letter.Letter](h.ned.do("GET", letterPath(third, ""), nil).want(200)).CheckCode
	if got := data[letter.Checked](check(endless).want(200)); got.State != "valid" || got.ValidUntil.Valid {
		t.Errorf("the check says %+v without a last day", got)
	}
	// The database does not let anybody change an issued letter, so time is moved around that guard.
	h.exec(`ALTER TABLE organization.letters DISABLE TRIGGER USER;
		UPDATE organization.letters SET issued_on = current_date - 9, valid_until = current_date - 3 WHERE id = '` + third.String() + `';
		ALTER TABLE organization.letters ENABLE TRIGGER USER`)
	if got := data[letter.Checked](check(endless).want(200)); got.State != "expired" {
		t.Errorf("the check says %+v after the last day", got)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE action = 'society.letter.issue' AND metadata->>'own_words' = 'true'`); n != 1 {
		t.Errorf("%d letters were issued in words of their own", n)
	}
	if got := data[letter.Letter](office.do("GET", letterPath(wish, ""), nil).want(200)); got.DecidedBy == nil || got.CancelledBy == nil || got.CancelledAt == nil {
		t.Errorf("a cancelled letter forgets who issued it: %+v", got)
	}
	h.work()
	if got := h.sentTo("omana"); !slices.Contains(got, "lake: Your letter is ready: No dues") || !slices.Contains(got, "lake: A letter is no longer valid: No dues") {
		t.Errorf("the owner was told %v", got)
	}
	if got := len(data[[]letter.ListItem](h.omana.do("GET", h.in("letters"), nil).want(200))); got != 1 {
		t.Errorf("the owner sees %d letters", got)
	}
	if got := len(data[[]letter.ListItem](office.do("GET", h.in("letters"), nil).want(200))); got != 3 {
		t.Errorf("the office sees %d letters", got)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE metadata::text LIKE '%For the bank%'`); n != 0 {
		t.Error("what a letter is for is in the audit trail")
	}

	// A letter that nobody can ask for any more.
	office.do("POST", template+"/retire", nil).want(204)
	ask(office, h.a1, dues, object{"name": "x"}).want(422)
	for range 62 {
		check("guess")
	}
	check("guess").want(429)
}

func TestMeetingFolder(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	secretary := h.signIn(h.societyPerson("sam", h.tenant, h.society, "secretary"))
	admin := h.signIn(h.societyPerson("ada", h.tenant, h.society, "society_admin"))
	rita := h.person("rita")
	h.lives(h.tenant, h.society, h.a1, h.resident(h.tenant, h.society, "Rita", &rita), rita)
	renter := h.signIn(rita)
	plan := func(kind string, at time.Time, more ...object) uuid.UUID {
		t.Helper()
		return data[created](secretary.do("POST", h.in("meetings"), with(object{"kind": kind, "title": "Annual meeting", "starts_at": at, "agenda": []string{"Accounts"}}, more...)).want(201)).ID
	}
	id := plan("general", time.Now().Add(time.Hour))
	path := "/meetings/" + id.String()
	h.charge("Maintenance", 10000)
	h.send(h.prepare(0))
	year := scalar[uuid.UUID](h.env, `SELECT id FROM finance.fiscal_years WHERE book_id = $1 ORDER BY starts_on LIMIT 1`, h.book)
	h.treasurer.do("PUT", h.of("budget"), object{"year_id": year, "lines": []object{{"account_id": h.account["5600"], "amount_minor": 250_000}}}).want(204)
	years := object{"year_id": year, "budget_year_id": year}
	folder := func(c *client) organization.Folder {
		t.Helper()
		return data[organization.Folder](c.do("GET", path+"/folder", nil).want(200))
	}

	h.omana.do("POST", path+"/papers", years).want(403)
	admin.do("POST", path+"/papers", years).want(403) // Without the accounts.
	secretary.do("POST", path+"/papers", object{"year_id": id, "budget_year_id": year}).want(422)
	secretary.do("POST", path+"/papers/share", object{"prepared_at": time.Now()}).wantCode(409, "NO_PAPERS")
	secretary.do("POST", path+"/papers", years).want(204)
	if f := folder(h.omana); f.Papers != nil || f.Attendance == nil || f.Attendance.People != nil || f.Attendance.Homes != 2 || f.CanPrepare || f.CanNote {
		t.Errorf("an owner sees %+v before the papers are shared", f)
	}
	if f := folder(admin); f.Papers != nil || f.CanPrepare || !f.CanNote {
		t.Errorf("without the accounts one sees %+v", f)
	}
	f := folder(secretary)
	if f.Papers == nil || f.Papers.Content.Result.Income.TotalMinor != 20000 || f.Papers.Content.BalanceSheet.AssetsMinor != 20000 || !f.CanPrepare {
		t.Fatalf("the papers are %+v", f.Papers)
	}
	secretary.do("POST", path+"/papers", years).want(204)
	secretary.do("POST", path+"/papers/share", object{"prepared_at": f.Papers.PreparedAt}).wantCode(409, "STALE_VERSION")
	f = folder(secretary)
	secretary.do("POST", path+"/papers/share", object{"prepared_at": f.Papers.PreparedAt}).want(204)
	secretary.do("POST", path+"/papers/share", object{"prepared_at": f.Papers.PreparedAt}).wantCode(409, "SHARED")
	secretary.do("POST", path+"/papers", years).wantCode(409, "SHARED")
	// Later entries do not change what owners were given.
	h.pay(h.a1, 10000, h.today)
	h.treasurer.do("POST", journal(h.entry(h.accountant, "5600", "4300", 5000, h.today), "post"), object{"version": 1}).want(204)
	if f := folder(h.omana); f.Papers == nil || f.Papers.Content.Result.Income.TotalMinor != 20000 || f.Papers.SharedAt == nil || !slices.Equal(f.Papers.Content.Agenda, []string{"Accounts"}) {
		t.Errorf("an owner sees %+v", f)
	}
	if f := folder(renter); f.Papers != nil || f.Attendance != nil {
		t.Errorf("somebody who rents sees %+v", f)
	}
	h.work()
	told := "lake: The papers for a meeting are ready: Annual meeting"
	if !slices.Contains(h.sentTo("omana"), told) || slices.Contains(h.sentTo("rita"), told) {
		t.Errorf("told: owner %v, tenant %v", h.sentTo("omana"), h.sentTo("rita"))
	}

	came := func(unit uuid.UUID, as string) response {
		return admin.do("PUT", path+"/attendance", object{"unit_id": unit, "name": "Omana", "came_as": as})
	}
	h.omana.do("PUT", path+"/attendance", object{"unit_id": h.a1, "name": "x", "came_as": "owner"}).want(403)
	came(id, "owner").want(422)
	came(h.a1, "guest").want(422)
	came(h.a1, "owner").want(204)
	came(h.a1, "representative").want(204)
	came(h.a2, "owner").want(204)
	if f := folder(h.omana); f.Attendance.Came != 2 || f.Attendance.People != nil {
		t.Errorf("an owner sees %+v", f.Attendance)
	}
	if f := folder(h.president); len(f.Attendance.People) != 2 || f.Attendance.People[0].CameAs != "representative" || f.CanNote {
		t.Errorf("the committee sees %+v", f.Attendance)
	}
	admin.do("POST", path+"/attendance/remove", object{"unit_id": h.a2}).want(204)
	admin.do("POST", path+"/attendance/remove", object{"unit_id": h.a2}).want(404)

	later := "/meetings/" + plan("special_general", time.Now().AddDate(0, 0, 9)).String()
	admin.do("PUT", later+"/attendance", object{"unit_id": h.a1, "name": "x", "came_as": "owner"}).wantCode(409, "NOT_STARTED")
	admin.do("POST", later+"/cancel", object{"reason": "No hall"}).want(204)
	admin.do("PUT", later+"/attendance", object{"unit_id": h.a1, "name": "x", "came_as": "owner"}).want(409)
	committee := data[created](secretary.do("POST", h.in("committees"), object{"name": "Managing"}).want(201)).ID
	closed := "/meetings/" + plan("committee", time.Now().Add(time.Hour), object{"committee_id": committee}).String()
	h.omana.do("GET", closed+"/folder", nil).want(404)
	secretary.do("POST", closed+"/papers", years).wantCode(409, "NOT_GENERAL")
}

func TestHandingOver(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	sam := h.societyPerson("sam", h.tenant, h.society, "secretary")
	old := h.signIn(sam)
	admin := h.signIn(h.societyPerson("ada", h.tenant, h.society, "society_admin"))
	list := h.in("handovers")
	h.exec(`INSERT INTO maintenance.contracts (tenant_id, society_id, kind, provider, starts_on, ends_on) VALUES ($1, $2, 'maintenance', 'Lifts Ltd', '2020-01-01', $3::text::date), ($1, $2, 'maintenance', 'Later Ltd', '2020-01-01', '2100-01-01')`,
		h.tenant, h.society, iso(h.today.AddDate(0, 0, 20)))

	h.omana.do("POST", list, object{}).want(403)
	h.omana.do("GET", h.in("handover-people"), nil).want(403)
	if got := data[[]organization.HandoverPerson](admin.do("GET", h.in("handover-people?search=OMA"), nil).want(200)); len(got) != 1 || got[0].ID != h.omanaPerson.ID {
		t.Errorf("found %+v", got)
	}
	stranger := h.person("stranger")
	for _, in := range []object{{"office": "", "from": sam.ID, "to": h.omanaPerson.ID}, {"office": "x", "from": sam.ID, "to": sam.ID}, {"office": "x", "from": sam.ID, "to": stranger.ID}} {
		admin.do("POST", list, in).want(422)
	}
	id := data[created](admin.do("POST", list, object{"office": "Secretary", "from": sam.ID, "to": h.omanaPerson.ID}).want(201)).ID
	path := "/handovers/" + id.String()
	// What somebody can confirm does not depend on their role: a guard has one for a gate only.
	gopal := h.societyPerson("gopal", h.tenant, h.society, "gate_guard")
	guard := h.signIn(gopal)
	small := "/handovers/" + data[created](admin.do("POST", list, object{"office": "Keys", "from": gopal.ID, "to": h.nedPerson.ID}).want(201)).ID.String()
	if got := data[organization.Handover](guard.do("GET", small, nil).want(200)); got.Content == nil || got.Content.Approvals != nil || got.Content.Contracts != nil || !slices.Equal(got.Content.Partly, []string{"access"}) {
		t.Errorf("a guard hands over %+v", got.Content)
	}
	guard.do("POST", small+"/hand-over", object{}).want(204)
	h.ned.do("POST", small+"/accept", object{}).want(204)
	guard.do("POST", small+"/cancel", object{"reason": "x"}).want(403)
	// The account manager works here too, without a role of this society.
	manager := h.person("manager")
	h.join(manager, h.tenant, nil)
	h.role(manager, "tenant_admin", "tenant", &h.tenant, nil, nil)
	see := func(c *client) organization.Handover {
		t.Helper()
		return data[organization.Handover](c.do("GET", path, nil).want(200))
	}
	h.ned.do("GET", path, nil).want(404)
	h.ned.do("POST", path+"/accept", object{}).want(404)
	if got := data[[]organization.HandoverListItem](h.ned.do("GET", list, nil).want(200)); len(got) != 1 || got[0].Office != "Keys" {
		t.Errorf("a neighbour sees %+v", got)
	}
	if got := data[[]organization.HandoverListItem](h.omana.do("GET", list, nil).want(200)); len(got) != 1 {
		t.Errorf("the one who takes over sees %+v", got)
	}
	if got := see(h.omana); got.Content != nil || got.CanAccept || got.CanHandOver {
		t.Errorf("before it is handed over one sees %+v", got)
	}
	// The administrator sees no accounts, so they see no money, but the contracts.
	if got := see(admin); got.Content == nil || got.Content.Money != nil || len(got.Content.Contracts) != 1 || !got.CanCancel {
		t.Errorf("the administrator sees %+v", got.Content)
	}
	h.omana.do("POST", path+"/hand-over", object{}).want(403)
	h.omana.do("POST", path+"/accept", object{}).wantCode(409, "DECIDED")
	old.do("POST", path+"/hand-over", object{"words": "The key is in the office"}).want(204)
	old.do("POST", path+"/hand-over", object{}).wantCode(409, "DECIDED")
	got := see(h.omana)
	if got.Content == nil || len(got.Content.Money) != 2 || got.Words == nil || !got.CanAccept || !slices.ContainsFunc(got.Content.Access, func(a organization.PersonWithAccess) bool { return a.UserID == manager.ID }) {
		t.Errorf("the one who takes over sees %+v", got.Content)
	}
	if got := see(admin); got.Content.Money != nil {
		t.Error("the administrator sees the money in what was handed over")
	}
	old.do("POST", path+"/accept", object{}).want(403)
	h.omana.do("POST", path+"/accept", object{"words": "Thank you"}).want(204)
	admin.do("POST", path+"/cancel", object{"reason": "x"}).wantCode(409, "DECIDED")
	// Nobody lost their access by it.
	old.do("GET", h.in("meetings"), nil).want(200)
	if n := scalar[int](h.env, `SELECT count(*) FROM iam.role_assignments WHERE user_id = $1 AND status = 'active'`, sam.ID); n != 1 {
		t.Errorf("%d roles are left", n)
	}
	h.work()
	if got := h.sentTo("ada"); !slices.ContainsFunc(got, func(s string) bool { return strings.Contains(s, "Roles and access stay as they are") }) {
		t.Errorf("the administrator was told %v", got)
	}

	// For somebody who is gone another person does it, but not the one who takes over.
	second := "/handovers/" + data[created](admin.do("POST", list, object{"office": "Treasurer", "from": h.nedPerson.ID, "to": sam.ID}).want(201)).ID.String()
	old.do("POST", second+"/hand-over", object{}).want(403)
	admin.do("POST", second+"/hand-over", object{}).want(204)
	h.ned.do("POST", second+"/cancel", object{"reason": "x"}).want(403)
	admin.do("POST", second+"/cancel", object{"reason": "Somebody else"}).want(204)
	old.do("POST", second+"/accept", object{}).wantCode(409, "DECIDED")
}

func TestCalendarAndFinding(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	secretary := h.signIn(h.societyPerson("sam", h.tenant, h.society, "secretary"))
	guard := h.signIn(h.societyPerson("gopal", h.tenant, h.society, "gate_guard"))
	h.charge("Maintenance", 10000)
	run := h.prepare(0, object{"issue_on": iso(h.today), "due_on": iso(h.today.AddDate(0, 0, 5)), "month": iso(firstOf(h.today))})
	h.send(run)
	secretary.do("POST", h.in("meetings"), object{"kind": "general", "title": "Annual meeting", "starts_at": h.today.AddDate(0, 0, 3).Add(20 * time.Hour)}).want(201)
	committee := data[created](secretary.do("POST", h.in("committees"), object{"name": "Managing"}).want(201)).ID
	secretary.do("POST", h.in("meetings"), object{"kind": "committee", "committee_id": committee, "title": "Closed meeting", "starts_at": h.today.AddDate(0, 0, 4)}).want(201)
	h.exec(`INSERT INTO maintenance.contracts (tenant_id, society_id, kind, provider, starts_on, ends_on) VALUES ($1, $2, 'maintenance', 'Lifts Ltd', '2020-01-01', $3::text::date)`, h.tenant, h.society, iso(h.today.AddDate(0, 0, 6)))
	admin := h.signIn(h.societyPerson("ada", h.tenant, h.society, "society_admin"))
	days := h.in("calendar?from=" + iso(h.today) + "&until=" + iso(h.today.AddDate(0, 0, 30)))
	kinds := func(c *client) string {
		t.Helper()
		var out []string
		for _, e := range data[[]overview.Entry](c.do("GET", days, nil).want(200)) {
			out = append(out, e.Kind+" "+e.Title)
		}
		return strings.Join(out, ", ")
	}
	bill := scalar[string](h.env, `SELECT COALESCE(label, number::text) FROM finance.invoices WHERE unit_id = $1 AND status = 'published'`, h.a1)
	for name, tc := range map[string]struct {
		c    *client
		want string
	}{
		"owner":     {h.omana, "meeting Annual meeting, bill " + bill},
		"secretary": {secretary, "meeting Annual meeting, meeting Closed meeting"},
		"admin":     {admin, "meeting Annual meeting, meeting Closed meeting, contract Lifts Ltd"},
		"guard":     {guard, ""},
	} {
		if got := kinds(tc.c); got != tc.want {
			t.Errorf("%s sees %q, not %q", name, got, tc.want)
		}
	}
	// Agreements that end on one day are one entry. One whose household leaves before is none.
	end := h.today.AddDate(0, 0, 9)
	for i := range 7 {
		unit := h.unit(h.tenant, h.society, fmt.Sprintf("Z-%d", i))
		occupancy, _ := h.lives(h.tenant, h.society, unit, h.resident(h.tenant, h.society, fmt.Sprintf("Renter %d", i), nil), h.omanaPerson)
		h.exec(`INSERT INTO property.rental_agreements (tenant_id, society_id, unit_id, occupancy_id, starts_on, ends_on, created_by) VALUES ($1, $2, $3, $4, '2020-01-01', $5, $6)`, h.tenant, h.society, unit, occupancy, end, h.omanaPerson.ID)
		if i == 0 {
			h.exec(`UPDATE property.occupancies SET valid_until = $2 WHERE id = $1`, occupancy, h.today.AddDate(0, 0, 2))
		}
	}
	if got := kinds(admin); !strings.HasSuffix(got, ", agreement Z-1, Z-2, Z-3, Z-4, Z-5 +1") {
		t.Errorf("the administrator sees %q", got)
	}
	// 20:00 UTC is the next day in India.
	if e := data[[]overview.Entry](h.omana.do("GET", days, nil).want(200)); !e[0].Day.Time.Equal(h.today.AddDate(0, 0, 4)) || e[0].StartsAt == nil || e[1].StartsAt != nil || *e[1].AmountMinor != 10000 || e[0].Timezone != "Asia/Kolkata" {
		t.Errorf("the calendar is %+v", e)
	}
	h.omana.do("GET", h.in("calendar?from=2026-01-01&until=2026-06-01"), nil).want(400)
	h.omana.do("GET", h.in("calendar"), nil).want(400)

	h.exec(`INSERT INTO resident.vehicles (tenant_id, society_id, resident_id, unit_id, kind, registration, created_by)
		SELECT $1, $2, r.id, $3, 'car', 'KA01AB1234', r.user_id FROM resident.residents r WHERE r.display_name = 'Omana'`, h.tenant, h.society, h.a1)
	find := func(c *client, words string) string {
		t.Helper()
		var out []string
		for _, f := range data[[]overview.Hit](c.do("POST", h.in("find"), object{"words": words}).want(200)) {
			out = append(out, f.Kind+" "+f.Title+" "+f.More)
		}
		return strings.Join(out, ", ")
	}
	h.omana.do("POST", h.in("find"), object{"words": "A-101"}).want(403)
	guard.do("POST", h.in("find"), object{"words": "A-101"}).want(403)
	secretary.do("POST", h.in("find"), object{"words": " é "}).want(422)
	if got := find(secretary, "a-101"); got != "home A-101 Block A" && !strings.HasPrefix(got, "home A-101 ") {
		t.Errorf("found %q", got)
	}
	if got := find(secretary, "oman"); got != "person Omana A-101" {
		t.Errorf("found %q", got)
	}
	if got := find(admin, "ka 01 ab"); got != "vehicle KA01AB1234 A-101" {
		t.Errorf("found %q", got)
	}
	if got := find(h.treasurer, bill); !strings.Contains(got, "bill "+bill+" A-10") {
		t.Errorf("found %q", got)
	}
	for _, words := range []string{"99999999999999999999", "x" + bill} {
		if got := find(h.treasurer, words); strings.Contains(got, "bill") {
			t.Errorf("found %q by %q", got, words)
		}
	}
	// The secretary cannot open bills, so none are found.
	if got := find(secretary, bill); strings.Contains(got, "bill") {
		t.Errorf("found %q", got)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE metadata::text ILIKE '%oman%'`); n != 0 {
		t.Error("what somebody looked for is in the audit trail")
	}
}

// What the product itself writes into tables and files is in the language of the reader. What people wrote stays.
func TestFilesInTheLanguageOfTheReader(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.charge("Maintenance", 10000)
	h.send(h.prepare(0))
	h.exec(`UPDATE identity.users SET language = 'hi' WHERE id = $1 OR id IN (SELECT a.user_id FROM iam.role_assignments a JOIN iam.roles r ON r.id = a.role_id WHERE r.code = 'treasurer' AND a.society_id = $2)`, h.omanaPerson.ID, h.society)
	h.treasurer.header.Set("Accept-Language", "hi")
	h.omana.header.Set("Accept-Language", "hi")
	hindi := func(c *client, path string) string { return string(c.do("GET", path, nil).want(200).body) }
	dues := hindi(h.treasurer, h.in("reports/dues"))
	entries := hindi(h.treasurer, h.of("export?from="+iso(h.start)+"&until="+iso(h.today)))
	for _, c := range []struct{ text, want string }{{dues, "कुल बकाया"}, {dues, "Omana"}, {entries, "डेबिट"}, {entries, "बिल"}, {entries, "\ufeff"}} {
		if !strings.Contains(c.text, c.want) {
			t.Errorf("%q is missing in %.300s", c.want, c.text)
		}
	}
	link := data[document.Download](h.omana.do("POST", "/me/data", object{"password": password}).want(200))
	answer, err := http.Get(link.URL) //nolint:noctx // A test.
	must(t, err)
	body, err := io.ReadAll(answer.Body)
	must(t, err)
	must(t, answer.Body.Close())
	for _, want := range []string{"मालिक", "जारी", "A-101"} {
		if !strings.Contains(string(body), want) {
			t.Errorf("the copy of the data does not say %q", want)
		}
	}
	for _, english := range []string{">owner<", ">Owner<", ">active<", ">Active<", ">published<", ">Published<", ">Resident<", ">login<", ">success<"} {
		if strings.Contains(string(body), english) {
			t.Errorf("the copy of the data says %q", english)
		}
	}
}
