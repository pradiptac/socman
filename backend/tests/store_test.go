package tests

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// What the app stores ask for: deleting one's account, house rules, blocking, a word list and reports.

type hurdles struct {
	Hurdles []struct{ Kind, Where string }
}

func (c *client) hurdles() (out []string) {
	c.e.t.Helper()
	for _, x := range data[hurdles](c.do("GET", "/me/deletion", nil).want(200)).Hurdles {
		out = append(out, x.Kind)
	}
	return out
}

func TestDeleteAccount(t *testing.T) {
	t.Parallel()
	h := newVillage(t)
	una, p := h.as["una"], h.people["una"]
	phone := una.copy()
	advert, path := h.write("una", object{"phone": "98450 12345"})
	talk := data[created](h.as["vik"].do("POST", path+"/messages", object{"words": "Is it still there?"}).want(201)).ID
	h.secretary.do("POST", h.in("groups"), object{"name": "Chess", "description": nil, "building_id": nil, "asks_first": false, "lead_id": p.ID}).want(201)
	shop := data[created](una.do("POST", h.in("shops"), object{"name": "Pickles", "about": "Made at home"}).want(201)).ID
	h.exec(`INSERT INTO community.shop_orders (tenant_id, society_id, shop_id, number, buyer_id, unit_id, total_minor) VALUES ($1, $2, $3, 1, $4, $5, 0)`, h.tenant, h.society, shop, h.people["vik"].ID, h.units[3])
	record := scalar[uuid.UUID](h.env, `SELECT id FROM resident.residents WHERE user_id = $1`, p.ID)
	h.exec(`INSERT INTO resident.consents (tenant_id, society_id, resident_id, purpose) VALUES ($1, $2, $3, 'directory')`, h.tenant, h.society, record)
	h.exec(`UPDATE resident.residents SET email = $1 WHERE id = $2`, p.Email, record)
	pass := scalar[uuid.UUID](h.env, `INSERT INTO organization.notices (tenant_id, society_id, category, title, body, created_by, status, published_at, published_by)
		VALUES ($1, $2, 'general', 'From una', 'Hello', $3, 'published', now(), $3) RETURNING id`, h.tenant, h.society, p.ID)

	if got := una.hurdles(); len(got) != 0 {
		t.Fatalf("una cannot go because of %v", got)
	}
	una.do("POST", "/me/deletion", object{"password": "not this one"}).want(422)
	una.do("GET", "/me", nil).want(200)
	una.do("POST", "/me/deletion", object{"password": password}).want(204)

	// Nobody gets in any more, on no device, and the address is free.
	una.do("GET", "/me", nil).want(401)
	phone.do("GET", "/me", nil).want(401)
	phone.do("POST", "/auth/refresh", nil).want(401)
	h.client().login(p).want(401)
	for what, query := range map[string]string{
		"credentials": `SELECT count(*) FROM identity.credentials WHERE user_id = $1`,
		"an address":  `SELECT count(*) FROM identity.users WHERE id = $1 AND (primary_email IS NOT NULL OR status <> 'deleted')`,
		"a record":    `SELECT count(*) FROM resident.residents WHERE user_id = $1`,
		"consents":    `SELECT count(*) FROM resident.consents c JOIN resident.residents r ON r.id = c.resident_id WHERE r.display_name = 'una' AND c.withdrawn_at IS NULL AND $1::uuid IS NOT NULL`,
		"a group":     `SELECT count(*) FROM organization.group_members WHERE user_id = $1`,
		"adverts":     `SELECT count(*) FROM community.adverts WHERE author_id = $1 AND (status <> 'ended' OR phone_sealed IS NOT NULL)`,
		"a shop":      `SELECT count(*) FROM community.shops WHERE owner_id = $1 AND status <> 'closed'`,
		"orders":      `SELECT count(*) FROM community.shop_orders WHERE status <> 'declined' AND $1::uuid IS NOT NULL`,
		"open events": `SELECT count(*) FROM integrations.outbox_events WHERE payload::text LIKE '%una@example.com%' AND $1::uuid IS NOT NULL`,
	} {
		if n := scalar[int](h.env, query, p.ID); n != 0 {
			t.Errorf("%d of %s left", n, what)
		}
	}
	h.work()
	wantTitle(t, allTitles(h.env, h.people["vik"]), "Your order was stopped, because the shop has closed: Pickles")
	h.as["vik"].do("GET", "/adverts/"+advert.String(), nil).want(404)
	if x := data[struct{ Stopped bool }](h.as["vik"].do("GET", "/advert-talks/"+talk.String(), nil).want(200)); !x.Stopped {
		t.Error("the conversation goes on")
	}

	// What they did stays under their name.
	if n := data[struct {
		PublishedBy string `json:"published_by"`
	}](h.as["vik"].do("GET", "/notices/"+pass.String(), nil).want(200)); n.PublishedBy != "una" {
		t.Errorf("the notice is by %q", n.PublishedBy)
	}
	h.work()
	if told := strings.Join(allTitles(h.env, h.boss), "|"); !strings.Contains(told, "Deleted their account: una") || !strings.Contains(told, "Nobody looks after this group any more: Chess") {
		t.Errorf("the office hears: %s", told)
	}
	if mail := h.mail.to(p.Email); len(mail) == 0 || !strings.Contains(mail[len(mail)-1], "You deleted your account") {
		t.Errorf("the last email is %v", mail)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE action = 'identity.account.delete' AND society_id = $1`, h.society); n != 1 {
		t.Errorf("%d audit events", n)
	}

	// The office can invite them again, as somebody new.
	h.secretaryInvites(record)
	if n := scalar[int](h.env, `SELECT count(*) FROM identity.users WHERE primary_email = $1 AND status = 'pending' AND id <> $2`, p.Email, p.ID); n != 1 {
		t.Error("they cannot be invited again")
	}
}

func (h *village) secretaryInvites(record uuid.UUID) {
	h.t.Helper()
	h.signIn(h.boss).do("POST", "/residents/"+record.String()+"/invitation", nil).want(204)
}

func TestWhoCannotGoYet(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tenant := e.tenant("green")
	society := e.society(tenant, "lake")
	admin := e.tenantPerson("ada", tenant, "tenant_admin")
	a := e.signIn(admin)
	if got := a.hurdles(); !slices.Equal(got, []string{"only_administrator"}) {
		t.Errorf("the only administrator: %v", got)
	}
	a.do("POST", "/me/deletion", object{"password": password}).wantCode(409, "NOT_YET")
	second := e.tenantPerson("bob", tenant, "tenant_admin")
	b := e.signIn(second)
	if got := a.hurdles(); len(got) != 0 {
		t.Errorf("one of two administrators: %v", got)
	}

	guard := e.societyPerson("gus", tenant, society, "gate_guard")
	gate := scalar[uuid.UUID](e, `INSERT INTO security.gates (tenant_id, society_id, name) VALUES ($1, $2, 'Main') RETURNING id`, tenant, society)
	e.exec(`INSERT INTO security.shifts (tenant_id, society_id, gate_id, user_id) VALUES ($1, $2, $3, $4)`, tenant, society, gate, guard.ID)
	g := e.signIn(guard)
	if got := g.hurdles(); !slices.Equal(got, []string{"on_duty"}) {
		t.Errorf("a guard on duty: %v", got)
	}
	e.exec(`UPDATE security.shifts SET ended_at = now(), ended_by = user_id`)
	g.do("POST", "/me/deletion", object{"password": password}).want(204)
	if n := scalar[int](e, `SELECT count(*) FROM iam.role_assignments WHERE user_id = $1 AND status <> 'revoked'`, guard.ID); n != 0 {
		t.Error("the guard still has a role")
	}

	// Both administrators at the same moment: one of them has to stay.
	codes := make(chan int, 2)
	for _, c := range []*client{a, b} {
		go func() { codes <- c.do("POST", "/me/deletion", object{"password": password}).status }()
	}
	if x, y := <-codes, <-codes; x+y != 204+409 {
		t.Errorf("both leave: %d and %d", x, y)
	}
}

// TestDetachedLoginKeepsHistory checks that taking a login off a record does not hide what its person did.
func TestDetachedLoginKeepsHistory(t *testing.T) {
	t.Parallel()
	h := newVillage(t)
	_, path := h.write("una")
	record := scalar[uuid.UUID](h.env, `SELECT id FROM resident.residents WHERE user_id = $1`, h.people["una"].ID)
	boss := h.signIn(h.boss)
	boss.do("DELETE", "/residents/"+record.String()+"/login", nil).want(204)
	if a := data[advertShown](boss.do("GET", path, nil).want(200)); a.Author != "una" {
		t.Errorf("the advert is by %q", a.Author)
	}
}

func TestHouseRules(t *testing.T) {
	t.Parallel()
	h := newVillage(t)
	h.exec(`DELETE FROM community.rule_acceptances`)
	una, at := h.as["una"], h.in("house-rules")
	type rules struct {
		Version  int
		Accepted bool
	}
	if r := data[rules](una.do("GET", at, nil).want(200)); r.Accepted || r.Version != 1 {
		t.Errorf("at first: %+v", r)
	}
	una.do("POST", h.in("adverts"), bicycle()).wantCode(409, "RULES_NOT_ACCEPTED")
	una.do("POST", at+"/accept", object{"version": 2}).wantCode(409, "RULES_CHANGED")
	for range 2 {
		una.do("POST", at+"/accept", object{"version": 1}).want(204)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE action = 'community.rules.accept'`); n != 1 {
		t.Errorf("%d agreements in the audit trail", n)
	}
	_, path := h.write("una")
	h.as["vik"].do("POST", path+"/messages", object{"words": "Hello"}).wantCode(409, "RULES_NOT_ACCEPTED")

	// Words that nobody may write, ours and those of the society.
	una.do("POST", h.in("adverts"), bicycle(object{"title": "You b1tch"})).want(422)
	boss := h.signIn(h.boss)
	set := object{"adverts_on": true, "rules": nil, "own_words": []string{"Durian"}}
	boss.do("PUT", h.in("community-settings"), with(set, object{"own_words": []string{"two words"}})).want(422)
	boss.do("PUT", h.in("community-settings"), set).want(204)
	una.do("POST", h.in("adverts"), bicycle(object{"body": "Smells of durian."})).want(422)
	delete(set, "own_words")
	boss.do("PUT", h.in("community-settings"), set).want(204)
	una.do("POST", h.in("adverts"), bicycle(object{"body": "Smells of durian."})).want(422)
	type settings struct {
		OwnWords []string `json:"own_words"`
	}
	if s := data[settings](una.do("GET", h.in("community-settings"), nil).want(200)); len(s.OwnWords) != 0 {
		t.Errorf("a neighbour sees the words %v", s.OwnWords)
	}
	if s := data[settings](boss.do("GET", h.in("community-settings"), nil).want(200)); len(s.OwnWords) != 1 {
		t.Errorf("the office sees the words %v", s.OwnWords)
	}
}

type talkShown struct {
	Stopped, Blocked, Reported bool
	CanWrite                   bool `json:"can_write"`
}

func TestBlocking(t *testing.T) {
	t.Parallel()
	h := newVillage(t)
	una, vik := h.as["una"], h.as["vik"]
	mine, minePath := h.write("una")
	theirs, theirPath := h.write("vik")
	talk := "/advert-talks/" + data[created](vik.do("POST", minePath+"/messages", object{"words": "Hello"}).want(201)).ID.String()
	at := h.in("blocked-people")

	una.do("POST", at, object{}).want(400)
	una.do("POST", at, object{"advert_id": theirs, "notice_id": mine}).want(400)
	una.do("POST", at, object{"advert_id": mine}).wantCode(409, "YOURSELF")
	h.as["wim"].do("POST", at, object{"talk_id": strings.TrimPrefix(talk, "/advert-talks/")}).want(404)
	una.do("POST", at, object{"advert_id": theirs}).want(204)
	una.do("POST", at, object{"advert_id": theirs}).want(404)
	una.do("POST", at, object{"talk_id": strings.TrimPrefix(talk, "/advert-talks/")}).want(204)

	// Neither sees the other, and the other one only finds that the conversation stopped.
	una.do("GET", theirPath, nil).want(404)
	vik.do("GET", minePath, nil).want(404)
	if a, b := h.adverts(una, ""), h.adverts(vik, ""); len(a) != 1 || len(b) != 1 {
		t.Errorf("una finds %v, vik finds %v", a, b)
	}
	if got := h.adverts(h.as["wim"], ""); len(got) != 2 {
		t.Errorf("somebody else finds %v", got)
	}
	for c, want := range map[*client]talkShown{una: {Stopped: true, Blocked: true}, vik: {Stopped: true}} {
		if x := data[talkShown](c.do("GET", talk, nil).want(200)); x != want {
			t.Errorf("the conversation: %+v instead of %+v", x, want)
		}
	}
	vik.do("POST", talk+"/messages", object{"words": "Hello?"}).wantCode(409, "STOPPED")
	vik.do("POST", minePath+"/messages", object{"words": "Hello?"}).want(404)
	if h.told("vik", "block") {
		t.Error("vik was told")
	}

	// A notice to a group: that of the blocked neighbour does not arrive, and that of the office does.
	group := data[created](h.secretary.do("POST", h.in("groups"), object{"name": "Chess", "description": nil, "building_id": nil, "asks_first": false, "lead_id": h.people["vik"].ID}).want(201)).ID.String()
	una.do("POST", "/groups/"+group+"/join", nil).want(204)
	h.as["wim"].do("POST", "/groups/"+group+"/join", nil).want(204)
	post := data[created](vik.do("POST", "/groups/"+group+"/notices", object{"title": "Blitz on Friday", "body": "At six."}).want(201)).ID
	office := data[created](h.secretary.do("POST", "/groups/"+group+"/notices", object{"title": "The hall is closed", "body": "On Friday."}).want(201)).ID
	if h.told("una", "Blitz on Friday") || !h.told("una", "The hall is closed") || !h.told("wim", "Blitz on Friday") {
		t.Error("the wrong notices arrived")
	}
	una.do("GET", "/notices/"+post.String(), nil).want(404)
	una.do("GET", "/notices/"+office.String(), nil).want(200)
	if g := data[struct{ Notices []struct{ Title string } }](una.do("GET", "/groups/"+group, nil).want(200)); len(g.Notices) != 1 {
		t.Errorf("the group shows una %v", g.Notices)
	}
	if n := data[[]struct{ Title string }](una.do("GET", h.in("notices"), nil).want(200)); len(n) != 1 {
		t.Errorf("the notices of una: %v", n)
	}
	h.as["wim"].do("POST", at, object{"notice_id": office}).wantCode(409, "FROM_THE_OFFICE")

	// Unblocking brings everything back.
	list := data[struct {
		Items []struct {
			ID   uuid.UUID
			Name string
		}
	}](una.do("GET", at, nil).want(200)).Items
	if len(list) != 1 || list[0].Name != "vik" {
		t.Fatalf("blocked: %v", list)
	}
	vik.do("DELETE", "/blocked-people/"+list[0].ID.String(), nil).want(404)
	una.do("DELETE", "/blocked-people/"+list[0].ID.String(), nil).want(204)
	una.do("GET", theirPath, nil).want(200)
	vik.do("POST", talk+"/messages", object{"words": "There you are."}).want(204)
}

func TestReportedPosts(t *testing.T) {
	t.Parallel()
	h := newVillage(t)
	una, vik, boss := h.as["una"], h.as["vik"], h.signIn(h.boss)
	_, path := h.write("una")
	talkID := data[created](vik.do("POST", path+"/messages", object{"words": "You are a thief"}).want(201)).ID
	at := h.in("reported-posts")
	report := object{"talk_id": talkID, "notice_id": nil, "reason": "rude", "words": nil}

	una.do("GET", at, nil).want(403)
	h.as["wim"].do("POST", at, report).want(404)
	una.do("POST", at, with(report, object{"reason": "other"})).want(422)
	for range 2 {
		una.do("POST", at, report).want(204)
	}
	una.do("POST", "/advert-talks/"+talkID.String()+"/messages", object{"words": "This is private."}).want(204)
	type item struct {
		ID                           uuid.UUID
		Kind, Title, About, Reporter string
		Messages                     []struct{ Name, Words string }
	}
	list := data[[]item](boss.do("GET", at, nil).want(200))
	if len(list) != 1 || list[0].About != "vik" || list[0].Reporter != "una" || list[0].Kind != "conversation" {
		t.Fatalf("the office finds %+v", list)
	}
	one := "/reported-posts/" + list[0].ID.String()
	if x := data[item](boss.do("GET", one, nil).want(200)); len(x.Messages) != 1 || x.Messages[0].Words != "You are a thief" {
		t.Errorf("the office reads %+v", x.Messages)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE action = 'community.post.read_reported'`); n != 1 {
		t.Error("reading it left no trace")
	}
	boss.do("POST", one+"/decide", object{"remove": true, "reason": ""}).want(422)
	boss.do("POST", one+"/decide", object{"remove": true, "reason": "Stay polite."}).want(204)
	boss.do("POST", one+"/decide", object{"remove": true, "reason": "Again"}).wantCode(409, "ALREADY_DECIDED")
	vik.do("POST", "/advert-talks/"+talkID.String()+"/messages", object{"words": "Sorry"}).wantCode(409, "STOPPED")
	if !h.told("vik", "The office stopped your conversation") || !h.told("una", "The office has looked at your report") {
		t.Error("they were not told")
	}

	// A notice of a group, reported by two.
	group := data[created](h.secretary.do("POST", h.in("groups"), object{"name": "Chess", "description": nil, "building_id": nil, "asks_first": false, "lead_id": h.people["vik"].ID}).want(201)).ID.String()
	una.do("POST", "/groups/"+group+"/join", nil).want(204)
	h.as["wim"].do("POST", "/groups/"+group+"/join", nil).want(204)
	post := data[created](vik.do("POST", "/groups/"+group+"/notices", object{"title": "Una cheats", "body": "Everyone knows."}).want(201)).ID
	report = object{"talk_id": nil, "notice_id": post, "reason": "wrong", "words": "This is not true."}
	vik.do("POST", at, report).wantCode(409, "YOURSELF")
	una.do("POST", at, report).want(204)
	h.as["wim"].do("POST", at, report).want(204)
	if n := data[struct {
		ByNeighbour bool `json:"by_neighbour"`
		Reported    bool
	}](una.do("GET", "/notices/"+post.String(), nil).want(200)); !n.ByNeighbour || !n.Reported {
		t.Errorf("the notice shows %+v", n)
	}
	list = data[[]item](boss.do("GET", at, nil).want(200))
	if len(list) != 2 {
		t.Fatalf("the office finds %+v", list)
	}
	boss.do("POST", "/reported-posts/"+list[0].ID.String()+"/decide", object{"remove": true, "reason": "Nobody may be accused here."}).want(204)
	una.do("GET", "/notices/"+post.String(), nil).want(404)
	if got := data[[]item](boss.do("GET", at+"?list=decided", nil).want(200)); len(got) != 3 {
		t.Errorf("%d decided", len(got))
	}
}
