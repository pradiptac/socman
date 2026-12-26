package tests

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// workplace is a society with staff: Hari manages them, Sima leads the guards, Gopal is one of them and has a
// login, and Mala has none. Tara is the treasurer.
type workplace struct {
	*env
	tenant, society             uuid.UUID
	hari, sima, gopal, tara     *client
	hariP, simaP, gopalP        person
	simaID, gopalID, malaID     uuid.UUID // As employees.
	today                       time.Time
	casual                      uuid.UUID // Six days of leave a year.
	accountant, admin, stranger *client
}

func (h *workplace) in(what string) string { return "/societies/" + h.society.String() + "/" + what }

func newWorkplace(t *testing.T) *workplace {
	t.Helper()
	e := newEnv(t)
	h := &workplace{env: e, tenant: e.tenant("acme")}
	h.society = e.society(h.tenant, "lake")
	h.today = dayIn(t)
	h.hariP = e.societyPerson("hari", h.tenant, h.society, "hr_manager")
	h.hari = e.signIn(h.hariP)
	h.tara = e.signIn(e.societyPerson("tara", h.tenant, h.society, "treasurer"))
	h.accountant = e.signIn(e.societyPerson("anil", h.tenant, h.society, "accountant"))
	h.admin = e.signIn(e.societyPerson("sam", h.tenant, h.society, "society_admin"))
	h.stranger = e.signIn(e.societyPerson("rita", h.tenant, h.society, "resident"))
	h.simaID = h.employ("Sima", object{"email": "sima@example.com", "job_title": "Head guard"})
	h.gopalID = h.employ("Gopal", object{"email": "gopal@example.com", "supervisor_id": h.simaID, "monthly_minor": 1_800_000})
	h.malaID = h.employ("Mala", object{"job_title": "Gardener", "monthly_minor": 1_500_000})
	h.sima, h.simaP = h.login(h.simaID, "sima")
	h.gopal, h.gopalP = h.login(h.gopalID, "gopal")
	h.casual = data[created](h.hari.do("POST", h.in("leave-types"), object{"name": "Casual leave", "days_per_year": 6, "paid": true}).want(201)).ID
	return h
}

// dayIn is today in the time zone of the test societies.
func dayIn(t *testing.T) time.Time {
	t.Helper()
	d, err := time.Parse(time.DateOnly, today())
	must(t, err)
	return d
}

func (h *workplace) employ(name string, more ...object) uuid.UUID {
	h.t.Helper()
	return data[created](h.hari.do("POST", h.in("employees"), with(object{
		"name": name, "job_title": "Guard", "kind": "full_time", "days_off": []int{}, "joined_on": iso(h.today.AddDate(-1, 0, 0)),
	}, more...)).want(201)).ID
}

// login follows the invitation the way people do.
func (h *workplace) login(id uuid.UUID, name string) (*client, person) {
	h.t.Helper()
	h.hari.do("POST", at("employees", id, "invite"), nil).want(204)
	h.work()
	c := h.client()
	c.do("POST", "/auth/password/reset", object{"token": h.mail.lastLink(h.t), "password": password}).want(204)
	p := person{ID: scalar[uuid.UUID](h.env, `SELECT id FROM identity.users WHERE primary_email = $1`, name+"@example.com"), Email: name + "@example.com"}
	return h.signIn(p), p
}

type employment struct {
	EmployeeID uuid.UUID  `json:"employee_id"`
	HereSince  *time.Time `json:"here_since"`
	Shifts     []struct{ ID uuid.UUID }
	Leave      struct {
		Balances []struct {
			Taken, Waiting float64
		}
		Requests []struct {
			ID     uuid.UUID
			Status string
			Days   float64
		}
	}
	Payslips []struct {
		PayMinor int `json:"pay_minor"`
	}
}

func work1(c *client) employment {
	c.e.t.Helper()
	all := data[[]employment](c.do("GET", "/my-work", nil).want(200))
	if len(all) != 1 {
		c.e.t.Fatalf("works in %d places", len(all))
	}
	return all[0]
}

func own(id uuid.UUID, what string) string { return at("my-work", id, what) }

// TestLeavingEndsAccess is the acceptance criterion: the day after somebody leaves, they are signed out and
// have no role any more, without anybody having to think of it.
func TestLeavingEndsAccess(t *testing.T) {
	t.Parallel()
	h := newWorkplace(t)
	h.join(h.gopalP, h.tenant, &h.society)
	h.join(h.simaP, h.tenant, &h.society)
	h.role(h.gopalP, "security_supervisor", "society", &h.tenant, &h.society, nil)
	h.role(h.gopalP, "committee_member", "society", &h.tenant, &h.society, nil) // An office, which does not come with the work.
	h.gopal.do("GET", h.in("gates"), nil).want(200)
	tomorrow := h.today.AddDate(0, 0, 1)
	h.hari.do("POST", h.in("staff-shifts"), object{"employee_ids": []uuid.UUID{h.gopalID}, "days": []string{iso(tomorrow), iso(tomorrow.AddDate(0, 0, 1))}, "starts": "08:00", "ends": "16:00"}).want(201)
	leave := data[created](h.gopal.do("POST", own(h.gopalID, "leave-requests"), object{"leave_type_id": h.casual, "first_day": iso(h.today.AddDate(0, 0, 5)), "last_day": iso(h.today.AddDate(0, 0, 5)), "half_day": false}).want(201))

	end := at("employees", h.gopalID, "end")
	body := object{"left_on": iso(tomorrow), "reason": "Moves away"}
	h.sima.do("POST", end, body).want(403)
	h.gopal.do("POST", end, body).want(403)
	h.hari.do("POST", end, object{"left_on": iso(tomorrow)}).want(422)
	h.hari.do("POST", end, body).want(204)
	// Until the last day is over, all goes on.
	h.work()
	h.gopal.do("GET", h.in("gates"), nil).want(200)
	h.gopal.do("GET", "/my-work", nil).want(200)
	if n := scalar[int](h.env, `SELECT count(*) FROM integrations.outbox_events WHERE event_type = 'hr.left' AND available_at = ($1::date + 1)::timestamp AT TIME ZONE 'Asia/Kolkata'`, iso(tomorrow)); n != 1 {
		t.Errorf("%d events wait for the midnight after the last day", n)
	}

	// Staying takes it back, and an event for a day that no longer counts does nothing.
	h.hari.do("POST", end, object{"left_on": nil, "reason": nil}).want(204)
	h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE event_type = 'hr.left'`)
	h.work()
	h.gopal.do("GET", h.in("gates"), nil).want(200)

	// The last day was yesterday.
	h.hari.do("POST", end, object{"left_on": iso(h.today.AddDate(0, 0, -1)), "reason": "Did not come back"}).want(204)
	// What follows from working here is over at once, even before the background job.
	h.gopal.do("POST", own(h.gopalID, "attendance-events"), object{"kind": "in"}).want(403)
	h.work()
	h.gopal.do("GET", "/me", nil).want(401)
	again := h.signIn(h.gopalP)
	again.do("GET", h.in("gates"), nil).want(403)
	again.do("GET", "/my-work", nil).want(403)
	roles := scalar[string](h.env, `SELECT COALESCE(string_agg(r.code, ' '), '') FROM iam.role_assignments a JOIN iam.roles r ON r.id = a.role_id WHERE a.user_id = $1 AND a.revoked_at IS NULL`, h.gopalP.ID)
	if roles != "committee_member" {
		t.Errorf("roles left: %s", roles)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM hr.shifts WHERE employee_id = $1 AND cancelled_at IS NULL AND starts_at > now()`, h.gopalID); n != 0 {
		t.Errorf("%d shifts are still planned", n)
	}
	if s := scalar[string](h.env, `SELECT status FROM hr.leave_requests WHERE id = $1`, leave.ID); s == "waiting" {
		t.Error("the request for leave still waits")
	}
	admin := scalar[uuid.UUID](h.env, `SELECT id FROM identity.users WHERE primary_email = 'sam@example.com'`)
	wantTitle(t, allTitles(h.env, person{ID: admin}), "Gopal has left, but still has other roles")
	h.hari.do("POST", end, body).wantCode(409, "ALREADY_LEFT")

	// Someone who manages members ends the offices as well, and then the membership.
	h.role(h.simaP, "secretary", "society", &h.tenant, &h.society, nil)
	h.admin.do("POST", at("employees", h.simaID, "end"), object{"left_on": iso(h.today.AddDate(0, 0, -1)), "reason": "Retired"}).want(204)
	h.work()
	if n := scalar[int](h.env, `SELECT count(*) FROM iam.role_assignments WHERE user_id = $1 AND revoked_at IS NULL`, h.simaP.ID); n != 0 {
		t.Errorf("%d roles are left", n)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM iam.memberships WHERE user_id = $1 AND status = 'active'`, h.simaP.ID); n != 0 {
		t.Error("the membership is still there")
	}
}

func TestAttendanceShowsWhoEnteredIt(t *testing.T) {
	t.Parallel()
	h := newWorkplace(t)
	self := own(h.gopalID, "attendance-events")
	h.gopal.do("POST", self, object{"kind": "out"}).wantCode(409, "NOT_CHECKED_IN")
	h.gopal.do("POST", self, object{"kind": "in", "happened_at": time.Now().Add(-time.Hour)}).want(400) // The time is not theirs to choose.
	h.gopal.do("POST", self, object{"kind": "in"}).want(201)
	h.gopal.do("POST", self, object{"kind": "in"}).wantCode(409, "CHECKED_IN")
	h.sima.do("POST", self, object{"kind": "out"}).want(403) // Nobody checks out for another.
	if work1(h.gopal).HereSince == nil {
		t.Error("Gopal does not see that they are checked in")
	}

	// Supervisors enter times for the people they lead, with a reason, and for nobody else.
	entry := func(kind string, before time.Duration) object {
		return object{"kind": kind, "happened_at": time.Now().Add(-before), "note": "The phone was empty."}
	}
	theirs := at("employees", h.gopalID, "attendance-events")
	wrong := data[created](h.sima.do("POST", theirs, entry("in", 30*time.Hour)).want(201)).ID
	h.sima.do("POST", theirs, with(entry("in", 29*time.Hour), object{"note": " "})).want(422)
	h.sima.do("POST", theirs, entry("in", -time.Hour)).want(422)
	h.sima.do("POST", at("employees", h.malaID, "attendance-events"), entry("in", 30*time.Hour)).want(404)
	h.sima.do("POST", at("employees", h.simaID, "attendance-events"), entry("in", 30*time.Hour)).want(403)
	h.gopal.do("POST", theirs, entry("out", time.Hour)).want(403)
	h.sima.do("POST", at("attendance-events", wrong, "cancel"), object{"reason": "Wrong person"}).want(204)
	h.sima.do("POST", at("attendance-events", wrong, "cancel"), object{"reason": "Wrong person"}).want(409)

	got := data[struct {
		Events []struct {
			Kind, Source    string
			RecordedBy      *string `json:"recorded_by"`
			CancelledReason *string `json:"cancelled_reason"`
		}
	}](h.hari.do("GET", theirs, nil).want(200)).Events
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	for _, e := range got {
		switch e.Source {
		case "self":
		case "supervisor":
			if e.RecordedBy == nil || *e.RecordedBy != "Sima" || e.CancelledReason == nil {
				t.Errorf("nobody knows who entered %+v", e)
			}
		default:
			t.Errorf("unexpected entry %+v", e)
		}
	}
	// Not even the application itself can change an entry afterwards.
	if _, err := h.owner.Exec(t.Context(), `UPDATE hr.attendance_events SET happened_at = now()`); err == nil {
		t.Error("an entry was changed")
	}
}

// TestStaffSeeOnlyTheirOwn covers who sees what about whom.
func TestStaffSeeOnlyTheirOwn(t *testing.T) {
	t.Parallel()
	h := newWorkplace(t)
	list := func(c *client) (names string) {
		for _, e := range data[[]struct{ Name string }](c.do("GET", h.in("employees"), nil).want(200)) {
			names += e.Name + " "
		}
		return names
	}
	if got := list(h.hari); got != "Gopal Mala Sima " {
		t.Errorf("Hari sees %s", got)
	}
	if got := list(h.sima); got != "Gopal " {
		t.Errorf("Sima sees %s", got)
	}
	if got := list(h.gopal); got != "" {
		t.Errorf("Gopal sees %s", got)
	}
	h.stranger.do("GET", h.in("employees"), nil).want(403)
	h.tara.do("GET", h.in("employees"), nil).want(403) // The treasurer has the numbers.
	h.tara.do("GET", h.in("staff-summary"), nil).want(200)
	h.gopal.do("GET", at("employees", h.malaID, ""), nil).want(404)
	h.gopal.do("GET", at("employees", h.malaID, "leave"), nil).want(404)

	// Pay and papers are for a few.
	paper := data[created](h.hari.do("POST", at("employees", h.gopalID, "documents"), object{"kind": "contract", "title": "Contract"}).want(201)).ID
	h.hari.upload("POST", at("employee-documents", paper, "file"), "contract.pdf", []byte("%PDF-1.7 x")).want(204)
	h.work() // The check for viruses.
	h.hari.do("GET", at("employee-documents", paper, "file"), nil).want(200)
	for _, c := range []*client{h.sima, h.gopal} {
		if got := c.do("GET", at("employee-documents", paper, "file"), nil); got.status != 403 && got.status != 404 {
			t.Errorf("a paper is open to all: %d", got.status)
		}
		if got := c.do("GET", at("employees", h.gopalID, "pay-rates"), nil); got.status != 403 && got.status != 404 {
			t.Errorf("what Gopal earns is open to all: %d", got.status)
		}
	}
	if body := string(h.sima.do("GET", at("employees", h.gopalID, ""), nil).want(200).body); strings.Contains(body, "contract.pdf") || strings.Contains(body, "1800000") {
		t.Errorf("Sima sees too much: %s", body)
	}
	h.admin.do("GET", at("employees", h.gopalID, "pay-rates"), nil).want(403)
	h.hari.do("GET", at("employees", h.gopalID, "pay-rates"), nil).want(200)

	// HR looks after everyone but themselves.
	me := h.employ("Hari", object{"email": "hari@example.com"})
	h.hari.do("POST", at("employees", me, "invite"), nil).want(204)
	h.hari.do("POST", at("employees", me, "pay-rates"), object{"from_on": iso(h.today), "monthly_minor": 9_999_999}).wantCode(403, "OWN_RECORD")
	h.hari.do("POST", at("employees", me, "end"), object{"left_on": iso(h.today), "reason": "x"}).wantCode(403, "OWN_RECORD")
	h.hari.do("POST", at("employees", me, "attendance-events"), object{"kind": "in", "happened_at": time.Now().Add(-time.Hour), "note": "x"}).wantCode(403, "OWN_RECORD")
	// The trail says that pay changed, not to how much and not whose name it is.
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE action LIKE 'hr.%' AND (metadata::text LIKE '%1800000%' OR metadata::text LIKE '%Gopal%')`); n != 0 {
		t.Errorf("%d entries of the trail say too much", n)
	}
}

func TestLeave(t *testing.T) {
	t.Parallel()
	h := newWorkplace(t)
	first := h.today.AddDate(0, 0, 3)
	if first.AddDate(0, 0, 10).Year() != first.Year() {
		first = time.Date(first.Year()+1, 1, 4, 0, 0, 0, 0, time.UTC) // Leave stays within a calendar year.
	}
	ask := func(from, days int, more ...object) object {
		return with(object{"leave_type_id": h.casual, "first_day": iso(first.AddDate(0, 0, from)), "last_day": iso(first.AddDate(0, 0, from+days-1)), "half_day": false}, more...)
	}
	path := own(h.gopalID, "leave-requests")
	h.gopal.do("POST", path, ask(0, 7)).want(422) // Six days a year.
	id := data[created](h.gopal.do("POST", path, ask(0, 4)).want(201)).ID
	h.gopal.do("POST", path, ask(3, 1)).want(422) // Overlaps.
	h.gopal.do("POST", path, ask(5, 3)).want(422) // Two are left.
	h.gopal.do("POST", path, ask(5, 1, object{"half_day": true})).want(201)
	h.work()
	wantTitle(t, allTitles(h.env, h.simaP), "Gopal asks for leave")

	decide := func(id uuid.UUID, what string) string { return at("leave-requests", id, what) }
	h.gopal.do("POST", decide(id, "approve"), nil).want(403)
	h.stranger.do("POST", decide(id, "approve"), nil).want(403)
	h.sima.do("POST", decide(id, "approve"), nil).want(204)
	h.sima.do("POST", decide(id, "decline"), object{"reason": "x"}).want(409)
	// Nobody plans a shift for a day of leave.
	h.hari.do("POST", h.in("staff-shifts"), object{"employee_ids": []uuid.UUID{h.gopalID}, "days": []string{iso(first)}, "starts": "08:00", "ends": "16:00"}).want(422)

	// Sima has no supervisor, so the office decides. Hari cannot decide about their own.
	hers := data[created](h.sima.do("POST", own(h.simaID, "leave-requests"), ask(0, 1)).want(201)).ID
	h.sima.do("POST", decide(hers, "approve"), nil).want(403)
	h.work()
	wantTitle(t, allTitles(h.env, h.hariP), "Sima asks for leave")
	h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE event_type = 'hr.leave_waits'`)
	h.work()
	wantTitle(t, allTitles(h.env, h.hariP), "Nobody has decided yet about the leave of Sima")
	h.hari.do("POST", decide(hers, "decline"), object{"reason": "Everyone is away then."}).want(204)

	got := work1(h.gopal).Leave
	if len(got.Balances) != 1 || got.Balances[0].Taken+got.Balances[0].Waiting != 4.5 {
		// The balance is for this year, and the days may be in the next.
		if first.Year() == h.today.Year() {
			t.Errorf("the balance is %+v", got.Balances)
		}
	}
	h.hari.do("POST", decide(id, "cancel"), object{"reason": "Festival"}).want(204)
	h.gopal.do("POST", path, ask(0, 5)).want(201)
}

func TestRoster(t *testing.T) {
	t.Parallel()
	h := newWorkplace(t)
	plan := func(more ...object) object {
		return with(object{"employee_ids": []uuid.UUID{h.gopalID, h.malaID}, "days": []string{iso(h.today.AddDate(0, 0, 1)), iso(h.today.AddDate(0, 0, 2))}, "starts": "22:00", "ends": "06:00", "place": "Main gate"}, more...)
	}
	h.sima.do("POST", h.in("staff-shifts"), plan()).want(403)
	if got := data[struct{ Shifts int }](h.hari.do("POST", h.in("staff-shifts"), plan()).want(201)); got.Shifts != 4 {
		t.Errorf("planned %d shifts", got.Shifts)
	}
	// One that overlaps stops all of them.
	h.hari.do("POST", h.in("staff-shifts"), plan(object{"days": []string{iso(h.today.AddDate(0, 0, 5)), iso(h.today.AddDate(0, 0, 3))}, "starts": "05:00", "ends": "09:00"})).want(422)
	if n := scalar[int](h.env, `SELECT count(*) FROM hr.shifts`); n != 4 {
		t.Errorf("%d shifts are there", n)
	}
	mine := work1(h.gopal).Shifts
	if len(mine) != 2 {
		t.Fatalf("Gopal sees %d shifts", len(mine))
	}
	h.gopal.do("POST", at("staff-shifts", mine[0].ID, "cancel"), nil).want(403)
	h.hari.do("POST", at("staff-shifts", mine[0].ID, "cancel"), nil).want(204)
	h.work()
	wantTitle(t, allTitles(h.env, h.gopalP), "was cancelled")
}

// TestPayroll follows a month to the file for the accountant, and shows who sees which amounts.
func TestPayroll(t *testing.T) {
	t.Parallel()
	h := newWorkplace(t)
	month := firstOf(h.today).AddDate(0, -1, 0)
	runs := h.in("payroll-runs")
	h.admin.do("POST", runs, object{"month": iso(month)}).want(403)
	id := data[created](h.hari.do("POST", runs, object{"month": iso(month)}).want(201)).ID
	h.hari.do("POST", runs, object{"month": iso(month)}).want(422)
	path := func(what string) string { return at("payroll-runs", id, what) }

	type view struct {
		Status    string
		People    int
		PayMinor  int  `json:"pay_minor"`
		CanDecide bool `json:"can_decide"`
		Records   []struct {
			ID   uuid.UUID
			Name string
		}
	}
	got := data[view](h.hari.do("GET", path(""), nil).want(200))
	if got.People != 3 || got.PayMinor != 3_300_000 {
		t.Fatalf("the draft is %+v", got)
	}
	var gopal uuid.UUID
	for _, r := range got.Records {
		if r.Name == "Gopal" {
			gopal = r.ID
		}
	}
	change := at("payroll-records", gopal, "")
	h.hari.do("PUT", change, object{"added_minor": 50_000, "added_note": nil, "deducted_minor": 0, "deducted_note": nil}).want(422) // No reason.
	h.hari.do("PUT", change, object{"added_minor": 0, "added_note": nil, "deducted_minor": 9_000_000, "deducted_note": "Loan"}).want(422)
	h.hari.do("PUT", change, object{"added_minor": 50_000, "added_note": "Three nights more", "deducted_minor": 100_000, "deducted_note": "Advance"}).want(204)

	h.hari.do("GET", path("export"), nil).want(409)
	h.tara.do("POST", path("approve"), nil).want(409)
	h.hari.do("POST", path("submit"), nil).want(204)
	h.hari.do("PUT", change, object{"added_minor": 0, "added_note": nil, "deducted_minor": 0, "deducted_note": nil}).want(409)
	h.hari.do("POST", path("approve"), nil).want(403)

	// The treasurer approves the total and sees no one's pay. Others see nothing.
	total := data[view](h.tara.do("GET", path(""), nil).want(200))
	if !total.CanDecide || total.Records != nil || total.PayMinor != 3_250_000 {
		t.Errorf("the treasurer sees %+v", total)
	}
	for _, c := range []*client{h.admin, h.sima, h.gopal, h.stranger} {
		c.do("GET", path(""), nil).want(404)
		c.do("GET", runs, nil).want(403)
	}
	if n := len(work1(h.gopal).Payslips); n != 0 {
		t.Error("pay shows before it was approved")
	}
	h.tara.do("POST", path("decline"), object{"reason": "Check the nights."}).want(204)
	h.hari.do("POST", path("submit"), nil).want(204)
	h.tara.do("POST", path("approve"), nil).want(204)
	h.tara.do("GET", path("export"), nil).want(403)
	file := string(h.accountant.do("GET", path("export"), nil).want(200).body)
	if !strings.Contains(file, "Gopal") || !strings.Contains(file, "17500.00") || !strings.Contains(file, "Three nights more") {
		t.Errorf("the file is %s", file)
	}
	if slips := work1(h.gopal).Payslips; len(slips) != 1 || slips[0].PayMinor != 1_750_000 {
		t.Errorf("Gopal sees %+v", slips)
	}
	if _, err := h.owner.Exec(t.Context(), `UPDATE hr.payroll_records SET added_minor = 1, added_note = 'x'`); err == nil {
		t.Error("an approved month was changed")
	}
}

// TestClubStaff shows that a club looks after its own people, and the society's HR after others.
func TestClubStaff(t *testing.T) {
	t.Parallel()
	h := newLounge(t)
	hr := h.signIn(h.societyPerson("hari", h.tenant, h.society, "hr_manager"))
	people := "/societies/" + h.society.String() + "/employees"
	cook := object{"club_id": h.club, "name": "Chitra", "job_title": "Cook", "kind": "full_time", "days_off": []int{1}, "joined_on": iso(h.today), "monthly_minor": 100}
	hr.do("POST", people, cook).want(404)
	id := data[created](h.manager.do("POST", people, cook).want(201)).ID
	h.manager.do("POST", people, with(cook, object{"club_id": nil})).want(403)
	hr.do("GET", at("employees", id, ""), nil).want(404)
	h.manager.do("GET", at("employees", id, ""), nil).want(200)
	h.manager.do("GET", people+"?club_id="+h.club.String(), nil).want(200)
	hr.do("GET", people+"?club_id="+h.club.String(), nil).want(404)
	places := data[[]struct {
		ClubID *uuid.UUID `json:"club_id"`
	}](h.manager.do("GET", "/societies/"+h.society.String()+"/workplaces", nil).want(200))
	if len(places) != 1 || places[0].ClubID == nil || *places[0].ClubID != h.club {
		t.Errorf("the club manager looks after %+v", places)
	}
}
