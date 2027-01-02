package tests

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/installation"
	"github.com/pradiptac/socman/backend/internal/organization"
	"github.com/pradiptac/socman/backend/internal/platform/config"
	"github.com/pradiptac/socman/backend/internal/security"
)

type checkedGroup struct {
	Name          string
	PartySize     int        `json:"party_size"`
	InsideVisitID *uuid.UUID `json:"inside_visit_id"`
	People        []security.Expected
	Refused       *string
}

func (c checkedGroup) states() string {
	var out []string
	for _, x := range c.People {
		out = append(out, x.Name+":"+x.State)
	}
	return strings.Join(out, " ")
}

func (c checkedGroup) ids(names ...string) []uuid.UUID {
	var out []uuid.UUID
	for _, x := range c.People {
		if slices.Contains(names, x.Name) {
			out = append(out, x.ID)
		}
	}
	return out
}

func (s *site) group(shown object) checkedGroup {
	s.t.Helper()
	return data[checkedGroup](s.guard.do("POST", s.at(s.main, "checks"), shown).want(200))
}

func TestGroupAtTheGate(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	passes := "/units/" + s.unit.String() + "/visitor-passes"
	s.rita.do("POST", passes, with(allDay(), object{"people": []string{"Anu", "anu "}})).want(422)
	s.rita.do("POST", passes, with(allDay(), object{"people": slices.Repeat([]string{"x"}, 51)})).want(422)
	code := s.invite(object{"visitor_name": "Birthday", "people": []string{" Anu ", "Bala", "", "Chitra  Rao"}, "party_size": 9})

	shown := object{"token": code.Token}
	got := s.group(shown)
	if got.PartySize != 3 || got.states() != "Anu:expected Bala:expected Chitra Rao:expected" {
		t.Fatalf("the guard sees %+v", got)
	}
	enter := func(people []uuid.UUID) response {
		return s.guard.do("POST", s.at(s.main, "entries"), with(shown, object{"people": people}))
	}
	s.guard.do("POST", s.at(s.main, "entries"), shown).want(422)
	enter([]uuid.UUID{uuid.New()}).wantCode(409, "NAMES_CHANGED")
	first := data[created](enter(got.ids("Anu", "Bala")).want(201)).ID
	enter(got.ids("Anu")).wantCode(409, "NAMES_CHANGED")
	second := data[created](s.other.do("POST", s.at(s.back, "entries"), with(shown, object{"people": got.ids("Chitra Rao")})).want(201)).ID
	if now := s.group(shown); now.states() != "Anu:inside Bala:inside Chitra Rao:inside" || now.InsideVisitID == nil {
		t.Errorf("the guard sees %+v", now)
	}

	// One of the first two leaves, then the rest at once.
	leave := func(people []uuid.UUID) response {
		return s.guard.do("POST", s.at(s.main, "exits"), with(shown, object{"people": people}))
	}
	leave(got.ids("Anu")).want(204)
	leave(got.ids("Anu")).wantCode(409, "NAMES_CHANGED")
	desk := data[security.Desk](s.guard.do("GET", s.at(s.main, "desk"), nil).want(200))
	if n := len(desk.Visits); n != 2 {
		t.Errorf("%d visits are inside", n)
	}
	for _, v := range desk.Visits {
		if v.ID == first && (v.PartySize != 1 || len(v.People) != 2) {
			t.Errorf("the desk shows %+v", v)
		}
	}
	// On a pass for one visit, nobody comes twice.
	enter(got.ids("Anu")).wantCode(409, "NAMES_CHANGED")
	s.guard.do("POST", s.at(s.main, "exits"), shown).want(204)
	for _, v := range []uuid.UUID{first, second} {
		if status := scalar[string](s.env, `SELECT status FROM security.visits WHERE id = $1`, v); status != "left" {
			t.Errorf("a visit is %s", status)
		}
	}
	s.guard.do("POST", s.at(s.main, "checks"), shown).wantCode(409, "PASS_USED")
	v := data[security.Visit](s.rita.do("GET", "/visits/"+first.String(), nil).want(200))
	if len(v.People) != 2 || v.People[0].LeftAt == nil {
		t.Errorf("the home sees %+v", v.People)
	}
	if trail := scalar[string](s.env, `SELECT string_agg(metadata::text, ' ') FROM audit.audit_events`); strings.Contains(trail, "Chitra") {
		t.Error("the audit trail has names of visitors")
	}

	// Without a connection the guard ticks names too.
	third := s.invite(object{"people": []string{"Dev", "Esha"}})
	d := s.tablet()
	d.load()
	pass := d.scan(third)
	if pass == nil || len(pass.People) != 2 {
		t.Fatalf("the device knows %+v", pass)
	}
	in := security.OfflineEvent{ID: uuid.New(), Kind: "entered", At: time.Now(), CredentialID: &pass.CredentialID, People: []uuid.UUID{pass.People[1].ID}}
	if got := flags(d.sync(in)); got != "-" {
		t.Errorf("unexpected flags: %s", got)
	}
	if now := s.group(object{"token": third.Token}); now.states() != "Dev:expected Esha:inside" {
		t.Errorf("after the connection is back: %+v", now)
	}
	// Nobody comes in twice, whatever a device says, and without names somebody has to look.
	again := in
	again.ID = uuid.New()
	bare := in
	bare.ID, bare.People = uuid.New(), nil
	if got := flags(d.sync(again)); got != "offline_used" {
		t.Errorf("the same name again: %s", got)
	}
	// Of two who came without a connection, one leaves without one.
	pair := s.invite(object{"people": []string{"Farid", "Gita"}})
	d.load()
	known := d.scan(pair)
	came := security.OfflineEvent{ID: uuid.New(), Kind: "entered", At: time.Now(), CredentialID: &known.CredentialID, People: []uuid.UUID{known.People[0].ID, known.People[1].ID}}
	goes := security.OfflineEvent{ID: uuid.New(), Kind: "left", At: time.Now(), EntryEventID: &came.ID, People: []uuid.UUID{known.People[0].ID}}
	if got := flags(d.sync(came, goes)); got != "- -" {
		t.Errorf("unexpected flags: %s", got)
	}
	if now := s.group(object{"token": pair.Token}); now.states() != "Farid:gone Gita:inside" {
		t.Errorf("after one left: %+v", now)
	}
	d.load()
	if i := slices.IndexFunc(d.bundle.Inside, func(v security.OfflineVisit) bool { return len(v.People) == 1 && v.People[0].Name == "Gita" }); i < 0 {
		t.Errorf("the device does not know who is inside: %+v", d.bundle.Inside)
	}
	// The release before this one records an exit without knowing names.
	s.exec(`UPDATE security.visits SET status = 'left', left_at = now(), exit_gate_id = entry_gate_id WHERE pass_id = $1`, pair.ID)
	if n := scalar[int](s.env, `SELECT count(*)::int FROM security.visit_people y JOIN security.visits v ON v.id = y.visit_id WHERE v.pass_id = $1 AND y.left_at IS NULL`, pair.ID); n != 0 {
		t.Errorf("%d are still inside after the visit ended", n)
	}
	// It also lets in a whole group without names. The pass is used up then, and they leave together.
	whole := s.invite(object{"people": []string{"Hari", "Indu"}})
	d.load()
	bare.CredentialID = &d.scan(whole).CredentialID
	if got := flags(d.sync(bare)); got != "offline_unknown" {
		t.Errorf("a group without names: %s", got)
	}
	s.guard.do("POST", s.at(s.main, "exits"), object{"token": whole.Token}).want(204)
	s.guard.do("POST", s.at(s.main, "checks"), object{"token": whole.Token}).wantCode(409, "PASS_USED")
}

func TestRenovationWork(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	office := s.signIn(s.societyPerson("ofira", s.tenant, s.society, "secretary"))
	all := "/societies/" + s.society.String()
	in := object{"title": "New bathroom", "company": "Tiles Ltd", "first_day": today(), "last_day": today(), "workers": []string{"Ravi", "Manoj"}}
	ask := "/units/" + s.unit.String() + "/works"
	s.neighbour.do("POST", ask, in).want(404)
	s.guard.do("POST", ask, in).want(403)
	s.rita.do("POST", ask, with(in, object{"last_day": "2020-01-01"})).want(422)
	s.rita.do("POST", ask, with(in, object{"last_day": time.Now().AddDate(2, 0, 0).Format(time.DateOnly)})).want(422)
	id := data[created](s.rita.do("POST", ask, in).want(201)).ID
	path := "/works/" + id.String()

	s.neighbour.do("GET", path, nil).want(404)
	if n := len(data[[]object](s.neighbour.do("GET", all+"/works", nil).want(200))); n != 0 {
		t.Errorf("a neighbour sees %d", n)
	}
	s.rita.do("POST", path+"/approve", object{}).want(403)
	s.rita.do("PUT", all+"/work-hours", object{"from_minute": 540, "until_minute": 1080, "weekdays": []int{1}}).want(403)
	office.do("POST", path+"/approve", object{}).wantCode(409, "NO_WORK_HOURS")
	week := []int{1, 2, 3, 4, 5, 6, 7}
	office.do("PUT", all+"/work-hours", object{"from_minute": 600, "until_minute": 600, "weekdays": week}).want(422)
	office.do("PUT", all+"/work-hours", object{"from_minute": 0, "until_minute": 1440, "weekdays": week}).want(204)
	s.work()
	if got := s.sentTo("ofira"); len(got) != 1 || !strings.Contains(got[0], "asked for work in A-101") {
		t.Errorf("the office was told %v", got)
	}
	office.do("POST", path+"/approve", object{"answer": "No drilling after lunch."}).want(204)
	office.do("POST", path+"/decline", object{"answer": "x"}).wantCode(409, "INVALID_TRANSITION")
	w := data[security.Work](s.rita.do("GET", path, nil).want(200))
	if w.Status != "approved" || w.PassID == nil || !w.CanChange || w.CanDecide || w.Hours == nil {
		t.Fatalf("the home sees %+v", w)
	}

	// The guard finds the workers in a list, and ticks who came.
	list := data[[]security.WorkAtGate](s.guard.do("GET", s.at(s.main, "works"), nil).want(200))
	if len(list) != 1 || !list[0].OpenNow || len(list[0].People) != 2 {
		t.Fatalf("the guard sees %+v", list)
	}
	shown := object{"pass_id": w.PassID}
	got := s.group(shown)
	visit := data[created](s.guard.do("POST", s.at(s.main, "entries"), with(shown, object{"people": got.ids("Ravi")})).want(201)).ID
	// A pass of a guest is not opened by its number.
	s.guard.do("POST", s.at(s.main, "checks"), object{"pass_id": s.invite().ID}).want(404)
	s.rita.do("POST", "/visitor-passes/"+w.PassID.String()+"/revoke", nil).wantCode(409, "PASS_OF_WORK")
	// The home makes a code for them too, as for any pass.
	code := data[gateCode](s.rita.do("POST", "/visitor-passes/"+w.PassID.String()+"/code", nil).want(200))
	if now := s.group(object{"token": code.Token}); now.states() != "Ravi:inside Manoj:expected" {
		t.Errorf("with the code: %+v", now)
	}

	// Somebody else comes instead of Ravi, who is still inside and can leave.
	s.rita.do("PUT", path+"/workers", object{"names": []string{"Manoj", "Salim"}}).want(204)
	now := s.group(shown)
	if now.states() != "Ravi:inside Manoj:expected Salim:expected" {
		t.Errorf("after the change: %+v", now)
	}
	// Somebody who is on the list again is the same person, however the name is written.
	s.rita.do("PUT", path+"/workers", object{"names": []string{"Manoj", "Salim", "RAVI"}}).want(204)
	if back := s.group(shown); back.states() != "Ravi:inside Manoj:expected Salim:expected" {
		t.Errorf("after the change back: %+v", back)
	}
	// Outside the hours nobody else comes in, but everybody can leave.
	minute := time.Now().In(time.FixedZone("IST", 19800))
	closed := object{"from_minute": 0, "until_minute": 1, "weekdays": week}
	if minute.Hour() == 0 {
		closed = object{"from_minute": 1438, "until_minute": 1439, "weekdays": week}
	}
	office.do("PUT", all+"/work-hours", closed).want(204)
	if now := s.group(shown); now.Refused == nil || now.InsideVisitID == nil {
		t.Errorf("outside the hours: %+v", now)
	}
	s.guard.do("POST", s.at(s.main, "entries"), with(shown, object{"people": now.ids("Salim")})).want(409)
	office.do("POST", path+"/stop", object{"reason": "Too loud"}).want(204)
	s.guard.do("POST", s.at(s.main, "exits"), object{"visit_id": visit, "people": now.ids("Ravi")}).want(204)
	s.guard.do("POST", s.at(s.main, "checks"), shown).want(409)
	if list := data[[]security.WorkAtGate](s.guard.do("GET", s.at(s.main, "works"), nil).want(200)); len(list) != 0 {
		t.Errorf("the guard still sees %+v", list)
	}
	s.rita.do("PUT", path+"/workers", object{"names": []string{}}).wantCode(409, "INVALID_TRANSITION")
	if w := data[security.Work](s.rita.do("GET", path, nil).want(200)); w.Status != "stopped" || *w.StopReason != "Too loud" || len(w.Visits) != 1 || w.Visits[0].LeftAt == nil {
		t.Errorf("in the end: %+v", w)
	}
	s.work()
	if got := s.sentTo("rita"); !slices.ContainsFunc(got, func(x string) bool { return strings.Contains(x, "The office stopped the work") }) {
		t.Errorf("the home was told %v", got)
	}

	// Withdrawn, declined, finished, and longer.
	more := func() string {
		return "/works/" + data[created](s.rita.do("POST", ask, in).want(201)).ID.String()
	}
	a := more()
	s.rita.do("POST", a+"/withdraw", nil).want(204)
	office.do("POST", a+"/approve", object{}).wantCode(409, "INVALID_TRANSITION")
	b := more()
	office.do("POST", b+"/decline", object{}).want(422)
	office.do("POST", b+"/decline", object{"answer": "The lift is broken."}).want(204)
	c := more()
	office.do("POST", c+"/approve", object{}).want(204)
	next := time.Now().AddDate(0, 0, 10).Format(time.DateOnly)
	s.rita.do("PUT", c+"/last-day", object{"last_day": next}).want(403)
	office.do("PUT", c+"/last-day", object{"last_day": next}).want(204)
	if got := scalar[string](s.env, `SELECT to_char(last_day, 'YYYY-MM-DD') FROM security.passes WHERE work_id = $1`, uuid.MustParse(strings.TrimPrefix(c, "/works/"))); got != next {
		t.Errorf("the pass ends on %s", got)
	}
	s.rita.do("POST", c+"/end", nil).want(204)

	// What a household had allowed ends with it, and who buys the home does not read about it.
	e, f := more(), more()
	office.do("POST", e+"/approve", object{}).want(204)
	office.do("PUT", all+"/work-hours", object{"from_minute": 0, "until_minute": 1440, "weekdays": week}).want(204)
	if list := data[[]security.WorkAtGate](s.guard.do("GET", s.at(s.main, "works"), nil).want(200)); len(list) != 1 {
		t.Fatalf("the guard sees %+v", list)
	}
	s.exec(`UPDATE property.occupancies SET valid_until = current_date - 1 WHERE unit_id = $1`, s.unit)
	if list := data[[]security.WorkAtGate](s.guard.do("GET", s.at(s.main, "works"), nil).want(200)); len(list) != 0 {
		t.Errorf("after they moved out the guard sees %+v", list)
	}
	w = data[security.Work](office.do("GET", e, nil).want(200))
	s.guard.do("POST", s.at(s.main, "checks"), object{"pass_id": w.PassID}).wantCode(409, "PASS_CANCELLED")
	if w.Status != "over" {
		t.Errorf("the office sees %s", w.Status)
	}
	office.do("POST", f+"/approve", object{}).wantCode(409, "HOUSEHOLD_CHANGED")
	s.rita.do("GET", e, nil).want(403)
	buyer := s.person("next")
	s.owns(s.tenant, s.society, s.unit, s.resident(s.tenant, s.society, "next", &buyer), buyer)
	newcomer := s.signIn(buyer)
	newcomer.do("GET", e, nil).want(404)
	if n := len(data[[]object](newcomer.do("GET", all+"/works", nil).want(200))); n != 0 {
		t.Errorf("the next owner sees %d works of those before", n)
	}
}

func TestTasks(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	sam, mina := h.societyPerson("sam", h.tenant, h.society, "secretary"), h.societyPerson("mina", h.tenant, h.society, "committee_member")
	office, member := h.signIn(sam), h.signIn(mina)
	other := h.signIn(h.societyPerson("otto", h.tenant, h.society, "committee_member"))
	list := h.in("tasks")
	h.omana.do("GET", list, nil).want(403)
	member.do("POST", list, object{}).want(403)
	meeting := data[created](office.do("POST", h.in("meetings"), object{
		"kind": "general", "title": "Annual meeting", "starts_at": time.Now().Add(time.Hour), "agenda": []string{}, "video_url": "HTTPS://meet.example.com/abc",
	}).want(201)).ID
	office.do("POST", h.in("meetings"), object{"kind": "general", "title": "x", "starts_at": time.Now(), "agenda": []string{}, "video_url": "javascript:alert(1)"}).want(422)
	if m := data[organization.Meeting](member.do("GET", "/meetings/"+meeting.String(), nil).want(200)); m.VideoURL == nil || *m.VideoURL != "https://meet.example.com/abc" {
		t.Error("the meeting has no link")
	}

	in := object{"title": "Ask two painters", "assignee_id": mina.ID, "due_on": iso(h.today.AddDate(0, 0, 3)), "meeting_id": meeting}
	office.do("POST", list, with(in, object{"assignee_id": h.omanaPerson.ID})).want(422)
	office.do("POST", list, with(in, object{"meeting_id": uuid.New()})).want(422)
	id := data[created](office.do("POST", list, in).want(201)).ID
	path := "/tasks/" + id.String()
	if got := data[organization.TaskList](member.do("GET", "/meetings/"+meeting.String()+"/tasks", nil).want(200)); len(got.Tasks) != 1 {
		t.Errorf("the meeting has %+v", got)
	}
	h.omana.do("GET", "/meetings/"+meeting.String()+"/tasks", nil).want(403)
	if got := data[organization.Task](member.do("GET", path, nil).want(200)); got.CanManage || !got.CanFinish || got.Source == nil || *got.Source.Title != "Annual meeting" {
		t.Errorf("the one who has it sees %+v", got)
	}
	other.do("POST", path+"/done", object{}).want(403)
	other.do("POST", path+"/notes", object{"words": "x"}).want(403)
	member.do("POST", path+"/notes", object{"words": "One has answered"}).want(204)
	member.do("PATCH", path, object{}).want(403)

	// A reminder counts only for the day that stands now, and while the task is open.
	remind := func() []string {
		h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE event_type = 'organization.task_due' AND processed_at IS NULL`)
		h.work()
		return h.sentTo("mina")
	}
	// Moving the day there and back does not remind twice.
	for i, days := range []int{9, 3} {
		away := with(in, object{"due_on": iso(h.today.AddDate(0, 0, days)), "details": nil, "version": i + 1})
		delete(away, "meeting_id")
		office.do("PATCH", path, away).want(204)
	}
	change := with(in, object{"due_on": iso(h.today.AddDate(0, 0, 9)), "details": nil, "version": 3})
	delete(change, "meeting_id")
	office.do("PATCH", path, with(change, object{"version": 7})).wantCode(409, "STALE_VERSION")
	office.do("PATCH", path, change).want(204)
	due := 0
	for _, m := range remind() {
		if strings.Contains(m, "due tomorrow") || strings.Contains(m, "is late") {
			due++
		}
	}
	if due != 2 {
		t.Errorf("%d reminders, want one before and one after: %v", due, h.sentTo("mina"))
	}
	if got := h.sentTo("sam"); !slices.ContainsFunc(got, func(x string) bool { return strings.Contains(x, "A task is late, given to mina") }) {
		t.Errorf("whoever gave it was told %v", got)
	}
	member.do("POST", path+"/done", object{"words": "Done"}).want(204)
	member.do("POST", path+"/done", object{}).wantCode(409, "INVALID_TRANSITION")
	if got := data[[]organization.TaskListItem](member.do("GET", h.in("closed-tasks"), nil).want(200)); len(got) != 1 || got[0].Status != "done" {
		t.Errorf("closed: %+v", got)
	}
	office.do("POST", path+"/reopen", object{}).want(204)
	got := data[organization.Task](office.do("GET", path, nil).want(200))
	var kinds []string
	for _, e := range got.History {
		kinds = append(kinds, e.Kind)
	}
	if strings.Join(kinds, " ") != "note moved moved moved done reopened" {
		t.Errorf("history: %v", kinds)
	}
	// Who has left the committee hears nothing more of the task.
	h.work()
	told := len(h.sentTo("mina"))
	h.exec(`UPDATE iam.role_assignments SET status = 'revoked' WHERE user_id = $1`, mina.ID)
	office.do("POST", path+"/notes", object{"words": "Who takes this over?"}).want(204)
	h.work()
	if got := h.sentTo("mina"); len(got) != told {
		t.Errorf("somebody who left was told %v", got)
	}
	office.do("POST", path+"/drop", object{}).want(204)
}

func TestLogoOfASociety(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	admin := s.signIn(s.societyPerson("ada", s.tenant, s.society, "society_admin"))
	path := "/societies/" + s.society.String() + "/logo"
	logo := func() *string {
		return data[struct {
			Context struct {
				LogoID *string `json:"logo_id"`
			}
		}](s.rita.do("GET", "/me", nil).want(200)).Context.LogoID
	}
	s.rita.do("GET", path, nil).want(404)
	s.rita.upload("PUT", path, "logo.png", photo(t)).want(403)
	admin.upload("PUT", path, "logo.pdf", []byte("%PDF-1.4")).want(422)
	admin.upload("PUT", path, "logo.png", photo(t)).want(204)
	if logo() == nil {
		t.Error("residents do not hear of the logo")
	}
	s.work()
	s.rita.do("GET", path, nil).want(200)
	admin.do("DELETE", path, nil).want(204)
	admin.do("DELETE", path, nil).want(404)
	if logo() != nil {
		t.Error("the logo is still there")
	}
}

func TestUsageInNumbers(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	sana := s.signIn(s.platformPerson("sana", "platform_support"))
	s.rita.do("GET", "/units/"+uuid.NewString(), nil).want(404)
	s.rita.do("GET", "/units/"+uuid.NewString(), nil).want(404)
	s.invite()
	s.boss.do("GET", "/platform/societies-in-use", nil).want(403)
	list := data[[]installation.SocietyInUse](sana.do("GET", "/platform/societies-in-use", nil).want(200))
	if len(list) != 1 || list[0].Homes != 2 || list[0].ResidentsWithLogin != nil || list[0].PeopleLastWeek == nil || *list[0].PeopleLastWeek != 5 {
		t.Errorf("the list shows %+v", list)
	}
	r := sana.do("GET", "/platform/societies-in-use/"+s.society.String(), nil).want(200)
	got := data[installation.SocietyUsage](r)
	if got.Failures != 3 || len(got.FailedMost) != 2 || got.FailedMost[0].Route != "/units/{unitId}" || got.FailedMost[0].Times != 2 {
		t.Errorf("failures: %+v", got)
	}
	if i := slices.IndexFunc(got.Parts, func(p installation.Part) bool { return p.Code == "passes" }); got.Parts[i].Times != 1 {
		t.Errorf("parts: %+v", got.Parts)
	}
	for _, name := range []string{"rita", "gopal", "Meera"} {
		if strings.Contains(string(r.body), name) {
			t.Errorf("the numbers name %s", name)
		}
	}
	sana.do("GET", "/platform/societies-in-use/"+uuid.NewString(), nil).want(404)
	s.exec(`UPDATE platform.request_failures SET day = day - 100`)
	must(t, s.db.SystemTx(t.Context(), func(q queries) error { return s.jobs.Sweep(t.Context(), q) }))
	if n := scalar[int](s.env, `SELECT count(*) FROM platform.request_failures`); n != 0 {
		t.Errorf("%d old failures are left", n)
	}
}

func TestFloodOfRequests(t *testing.T) {
	t.Parallel()
	e := newEnvWith(t, func(c *config.Config) { c.PersonLimit = 30 })
	tenant := e.tenant("acme")
	society := e.society(tenant, "lake")
	rita, ned := e.person("rita"), e.person("ned")
	unit := e.unit(tenant, society, "A-101")
	e.lives(tenant, society, unit, e.resident(tenant, society, "rita", &rita), rita)
	e.lives(tenant, society, e.unit(tenant, society, "A-102"), e.resident(tenant, society, "ned", &ned), ned)
	c, other := e.signIn(rita), e.signIn(ned)
	var last response
	for range 40 {
		if last = c.do("GET", "/me", nil); last.status == http.StatusTooManyRequests {
			break
		}
	}
	last.wantCode(429, "TOO_MANY_REQUESTS")
	other.do("GET", "/me", nil).want(200)
	// An alarm always goes through.
	c.do("POST", "/societies/"+society.String()+"/emergencies", object{"kind": "medical", "unit_id": unit}).want(201)
}
