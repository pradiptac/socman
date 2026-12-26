package tests

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

type told struct {
	ID     uuid.UUID
	Topic  string
	Title  string
	Path   string
	ReadAt *time.Time `json:"read_at"`
}

func inbox(c *client) []told { return data[[]told](c.do("GET", "/notifications", nil).want(200)) }

func titles(list []told) []string {
	out := []string{}
	for _, n := range list {
		out = append(out, n.Title)
	}
	return out
}

func unread(c *client) int {
	return data[struct{ Count int }](c.do("GET", "/notifications/unread", nil).want(200)).Count
}

// sentTo returns the subjects of the emails to one person.
func (e *env) sentTo(name string) []string {
	out := []string{}
	for _, m := range e.mail.messages {
		if m.To == name+"@example.com" {
			out = append(out, m.Subject)
		}
	}
	return out
}

func (h home) publish(title string, confirm bool) uuid.UUID {
	h.t.Helper()
	id := data[created](h.admin.do("POST", h.at+"/notices", map[string]any{
		"category": "general", "title": title, "body": "The body stays behind the sign-in.", "needs_acknowledgement": confirm,
	}).want(201)).ID
	h.admin.do("POST", path("notices", id, "/publish"), nil).want(204)
	return id
}

func TestNoticeReachesEveryoneWhoMayReadIt(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	rita, _ := h.participant("rita")
	h.neighbour("ned") // On the register, but in no unit.
	h.staff("sam", "secretary")
	h.tenantPerson("tina", h.tenant, "tenant_admin")
	company := h.addTenant("bright-homes")
	worker := h.tenantPerson("will", company)
	link := scalar[uuid.UUID](h.env, `INSERT INTO platform.management_links (tenant_id, society_id, manager_tenant_id, status, offered_by, accepted_by, accepted_at)
		VALUES ($1, $2, $3, 'active', $4, $4, now()) RETURNING id`, h.tenant, h.society, company, h.boss.ID)
	h.exec(`INSERT INTO iam.memberships (user_id, tenant_id, society_id, management_link_id) VALUES ($1, $2, $3, $4)`, worker.ID, h.tenant, h.society, link)
	h.role(worker, "secretary", "society", &h.tenant, &h.society, nil)
	barred := h.societyPerson("bart", h.tenant, h.society, "secretary")
	h.exec(`INSERT INTO iam.authorization_policies (tenant_id, society_id, user_id, permission_id, reason, created_by)
		SELECT $1, $2, $3, id, 'r', $4 FROM iam.permissions WHERE code = 'society.notice.view'`, h.tenant, h.society, barred.ID, h.boss.ID)

	id := h.publish("Water", false)
	h.work()
	var got []string
	for _, m := range h.mail.messages {
		got = append(got, m.To)
		if m.Subject != "lake: New notice: Water" || strings.Contains(m.Text, "behind the sign-in") ||
			!strings.Contains(m.Text, "http://app.test/notices/"+id.String()+"?society="+h.society.String()) || !strings.Contains(m.Text, "turn off") {
			t.Errorf("the email reads %+v", m)
		}
	}
	slices.Sort(got)
	if want := []string{"rita@example.com", "sam@example.com", "will@example.com"}; !slices.Equal(got, want) {
		t.Errorf("emails went to %v, want %v", got, want)
	}

	list := inbox(rita)
	if len(list) != 1 || list[0].Title != "New notice: Water" || list[0].Path != "/notices/"+id.String() || list[0].Topic != "notices" || unread(rita) != 1 {
		t.Fatalf("the inbox holds %+v", list)
	}
	// Someone else's message cannot be touched.
	h.admin.do("POST", path("notifications", list[0].ID, "/read"), nil).wantCode(404, "NOT_FOUND")
	rita.do("POST", path("notifications", uuid.New(), "/read"), nil).wantCode(404, "NOT_FOUND")
	rita.do("POST", path("notices", id, "/read"), map[string]any{"acknowledge": false}).want(204)
	if unread(rita) != 0 || inbox(rita)[0].ReadAt == nil {
		t.Error("reading the notice did not mark its message as read")
	}

	// A withdrawn notice disappears from the inbox too, and one withdrawn at once is never announced.
	h.admin.do("POST", path("notices", id, "/withdraw"), map[string]any{"reason": "Wrong"}).want(204)
	h.admin.do("POST", path("notices", h.publish("Never mind", true), "/withdraw"), map[string]any{"reason": "Wrong"}).want(204)
	h.work()
	if list := inbox(rita); len(list) != 0 || len(h.sentTo("rita")) != 1 {
		t.Errorf("after the withdrawal: %+v, %v", list, h.sentTo("rita"))
	}
}

func TestPeopleChooseTheirEmails(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	rita, _ := h.participant("rita")
	type preferences struct {
		Notices   bool `json:"notice_emails"`
		Meetings  bool `json:"meeting_emails"`
		Approvals bool `json:"approval_emails"`
	}
	get := func(c *client) preferences {
		return data[preferences](c.do("GET", "/notification-preferences", nil).want(200))
	}
	if got := get(rita); got != (preferences{true, true, true}) {
		t.Errorf("without a choice: %+v", got)
	}
	rita.do("PATCH", "/notification-preferences", map[string]any{"notice_emails": false}).want(204)
	rita.do("PATCH", "/notification-preferences", map[string]any{"meeting_emails": false}).want(204)
	if got := get(rita); got != (preferences{false, false, true}) {
		t.Errorf("after two choices: %+v", got)
	}
	if got := get(h.admin); got != (preferences{true, true, true}) {
		t.Errorf("someone else's choice changed: %+v", got)
	}

	h.publish("Water", false)
	h.publish("Fire drill", true)
	h.work()
	if got := h.sentTo("rita"); !slices.Equal(got, []string{"lake: New notice: Fire drill"}) {
		t.Errorf("emails about %v, want only the one that asks for confirmation", got)
	}
	if got := titles(inbox(rita)); !slices.Equal(got, []string{"New notice: Fire drill", "New notice: Water"}) {
		t.Errorf("the inbox holds %v", got)
	}
	if unread(rita) != 2 {
		t.Error("the messages are not new")
	}
	rita.do("POST", "/notifications/read", map[string]any{"until": time.Now().Add(-time.Hour)}).want(204)
	if unread(rita) != 2 {
		t.Error("messages that came later were marked as read")
	}
	rita.do("POST", "/notifications/read", map[string]any{"until": time.Now().Add(time.Minute)}).want(204)
	if unread(rita) != 0 {
		t.Error("messages are still new")
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE action = 'notification.preferences.update'`); n != 2 {
		t.Errorf("%d changes were audited, want 2", n)
	}
}

func TestAFailedEmailRepeatsNothingElse(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	ctx := t.Context()
	h.participant("rita")
	id := h.publish("Water", false)
	announced := scalar[uuid.UUID](h.env, `SELECT id FROM integrations.outbox_events WHERE event_type = 'notification.announced'`)
	must(t, h.runner.Handle(ctx, announced, false))
	// The queue may deliver an event twice, even after it was handled.
	must(t, h.runner.Handle(ctx, announced, false))
	h.exec(`UPDATE integrations.outbox_events SET processed_at = NULL WHERE id = $1`, announced)
	must(t, h.runner.Handle(ctx, announced, false))
	if n := scalar[int](h.env, `SELECT (SELECT count(*) FROM communications.notifications) * 10 + (SELECT count(*) FROM communications.deliveries)`); n != 11 {
		t.Fatalf("handling it three times left %d", n)
	}

	email := scalar[uuid.UUID](h.env, `SELECT event_id FROM communications.deliveries`)
	h.mail.fail = errors.New("mail server is down")
	for _, last := range []bool{false, true} {
		if h.runner.Handle(ctx, email, last) == nil {
			t.Fatal("the failure was hidden from the queue")
		}
	}
	type view struct {
		Deliveries []struct {
			Channel               string
			Sent, Waiting, Failed int
		}
	}
	at := path("notices", id)
	if got := data[view](h.admin.do("GET", at, nil).want(200)).Deliveries; len(got) != 1 || got[0].Channel != "email" || got[0].Failed != 1 || got[0].Sent+got[0].Waiting != 0 {
		t.Errorf("the publisher sees %+v", got)
	}
	rita := h.signIn(person{Email: "rita@example.com"})
	if len(inbox(rita)) != 1 {
		t.Error("the failed email took the message in the app with it")
	}
	if got := data[view](rita.do("GET", at, nil).want(200)).Deliveries; got != nil {
		t.Errorf("a resident sees %+v", got)
	}

	rita.do("POST", at+"/deliveries/retry", nil).wantCode(403, "FORBIDDEN")
	h.mail.fail = nil
	h.admin.do("POST", at+"/deliveries/retry", nil).want(204)
	h.admin.do("POST", at+"/deliveries/retry", nil).wantCode(409, "NOTHING_FAILED")
	must(t, h.runner.Handle(ctx, email, false))
	must(t, h.runner.Handle(ctx, email, false))
	if got := data[view](h.admin.do("GET", at, nil).want(200)).Deliveries; got[0].Sent != 1 || got[0].Failed != 0 || len(h.sentTo("rita")) != 1 {
		t.Errorf("after the retry: %+v, sent %v", got, h.sentTo("rita"))
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE action = 'society.notice.publish' AND outcome = 'success'`); n != 1 {
		t.Errorf("the notice was published %d times", n)
	}
}

// TestALateEmailLooksAgain changes something between the announcement and the email.
func TestALateEmailLooksAgain(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(home, *client, uuid.UUID){
		"moved out": func(h home, _ *client, _ uuid.UUID) {
			h.exec(`UPDATE property.household_members SET valid_until = '2021-01-01'`)
		},
		"withdrawn": func(h home, _ *client, id uuid.UUID) {
			h.admin.do("POST", path("notices", id, "/withdraw"), map[string]any{"reason": "Wrong"}).want(204)
		},
		"turned off": func(_ home, rita *client, _ uuid.UUID) {
			rita.do("PATCH", "/notification-preferences", map[string]any{"notice_emails": false}).want(204)
		},
		"suspended": func(h home, _ *client, _ uuid.UUID) {
			h.exec(`UPDATE identity.users SET status = 'suspended' WHERE primary_email = 'rita@example.com'`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newHome(t)
			rita, _ := h.participant("rita")
			id := h.publish("Water", false)
			must(t, h.runner.Handle(t.Context(), scalar[uuid.UUID](h.env, `SELECT id FROM integrations.outbox_events WHERE event_type = 'notification.announced'`), false))
			change(h, rita, id)
			h.work()
			if got := scalar[string](h.env, `SELECT status FROM communications.deliveries`); got != "skipped" || len(h.mail.messages) != 0 {
				t.Errorf("the email is %s, and %d went out", got, len(h.mail.messages))
			}
		})
	}
}

func TestMeetingsAreAnnounced(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	rita, _ := h.participant("rita")
	mina := h.staff("mina", "committee_member")
	committee := data[created](h.admin.do("POST", h.at+"/committees", map[string]any{"name": "Managing committee"}).want(201)).ID
	at := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 3).Add(12 * time.Hour)
	plan := func(kind, title string, committee any, at time.Time) uuid.UUID {
		return data[created](h.admin.do("POST", h.at+"/meetings", map[string]any{"kind": kind, "committee_id": committee, "title": title, "starts_at": at, "agenda": []string{}}).want(201)).ID
	}
	plan("general", "Long ago", nil, time.Now().AddDate(0, 0, -3))
	plan("committee", "In private", committee, at)
	open := plan("general", "Budget", nil, at)
	change := func(at time.Time, title string, version int) {
		h.admin.do("PATCH", path("meetings", open), map[string]any{"title": title, "starts_at": at, "venue": nil, "agenda": []string{"Lift"}, "version": version}).want(204)
	}
	change(at, "Budget 2030", 1) // Nothing that people have to know.
	change(at.Add(time.Hour), "Budget 2030", 2)
	h.admin.do("POST", path("meetings", open, "/cancel"), map[string]any{"reason": "No quorum"}).want(204)
	h.work()

	date := at.Format("2 January 2006")
	public := []string{"Meeting cancelled: Budget 2030, " + date + " at 18:30", "Meeting moved: Budget 2030, " + date + " at 18:30", "Meeting planned: Budget, " + date + " at 17:30"}
	if got := titles(inbox(rita)); !slices.Equal(got, public) {
		t.Errorf("a resident was told %q", got)
	}
	if got := titles(inbox(mina)); !slices.Equal(got, append(public, "Meeting planned: In private, "+date+" at 17:30")) {
		t.Errorf("the committee was told %q", got)
	}
}

func TestDecisionsAreAnnounced(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	sam, priya := h.staff("sam", "secretary"), h.staff("priya", "president")
	rita, _ := h.participant("rita")
	submit := func(title string) uuid.UUID {
		id := data[created](sam.do("POST", h.at+"/resolutions", map[string]any{"title": title, "body": "Paint it."}).want(201)).ID
		sam.do("POST", path("resolutions", id, "/submit"), nil).want(204)
		return id
	}
	gate := submit("Paint the gate")
	h.work()
	if got := inbox(priya); len(got) != 1 || got[0].Title != "Waiting for your decision: Paint the gate" || got[0].Path != "/resolutions/"+gate.String() {
		t.Fatalf("the president was told %+v", got)
	}
	if n := len(inbox(sam)) + len(inbox(rita)); n != 0 {
		t.Errorf("%d people were told who cannot decide", n)
	}
	priya.do("POST", path("resolutions", gate, "/reject"), map[string]any{"reason": "Too expensive for a gate"}).want(204)
	h.work()
	if got := inbox(priya); len(got) != 0 {
		t.Errorf("what is decided still waits: %+v", got)
	}
	if got := titles(inbox(sam)); !slices.Equal(got, []string{"Not approved: Paint the gate"}) {
		t.Errorf("the secretary was told %v", got)
	}
	for _, m := range h.mail.messages {
		if strings.Contains(m.Text, "expensive") {
			t.Error("the reason went out by email")
		}
	}
	// Taking it back is no news to the person who does it.
	sam.do("POST", path("resolutions", submit("Paint the wall"), "/withdraw"), nil).want(204)
	h.work()
	if got := inbox(sam); len(got) != 1 {
		t.Errorf("the secretary was told %+v", got)
	}
}
