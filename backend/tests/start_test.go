package tests

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/pradiptac/socman/backend/internal/platform/language"
)

type addressedNotice struct {
	Title      string
	Audience   string
	PlaceNames []string `json:"place_names"`
	Places     []struct{ Name string }
	Reaches    *int
	Version    int
}

// livesThere is lives with a kind of household and its first day.
func (h home) livesThere(kind string, unit, resident uuid.UUID, since string) {
	h.t.Helper()
	h.exec(`WITH o AS (INSERT INTO property.occupancies (tenant_id, society_id, unit_id, occupancy_type, valid_from, created_by)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING *)
		INSERT INTO property.household_members (tenant_id, society_id, occupancy_id, resident_id, relationship, valid_from, created_by)
		SELECT tenant_id, society_id, id, $7, 'primary', valid_from, created_by FROM o`, h.tenant, h.society, unit, kind, since, h.boss.ID, resident)
}

func TestNoticeToSomeOfThePeople(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	tower := h.unit(h.tenant, h.society, "T-1")
	building := scalar[uuid.UUID](h.env, `SELECT building_id FROM property.units WHERE id = $1`, tower)
	garden := scalar[uuid.UUID](h.env, `INSERT INTO property.buildings (tenant_id, society_id, code, name) VALUES ($1, $2, 'G', 'Garden') RETURNING id`, h.tenant, h.society)
	villa := scalar[uuid.UUID](h.env, `INSERT INTO property.units (tenant_id, society_id, building_id, code, unit_type) VALUES ($1, $2, $3, 'G-1', 'apartment') RETURNING id`, h.tenant, h.society, garden)
	// Omana owns the let unit T-1 where Rita lives, Vik owns the villa and lives there, Hana left last year.
	clients := map[string]*client{}
	for _, name := range []string{"omana", "rita", "vik", "hana"} {
		p, id := h.neighbour(name)
		switch name {
		case "omana":
			h.owns(h.tenant, h.society, tower, id, h.boss)
		case "rita":
			h.lives(h.tenant, h.society, tower, id, h.boss)
		case "vik":
			h.owns(h.tenant, h.society, villa, id, h.boss)
			h.livesThere("owner_occupied", villa, id, day(-400))
		case "hana":
			h.exec(`UPDATE property.ownerships SET valid_until = '2025-01-01' WHERE id = $1`, h.owns(h.tenant, h.society, villa, id, h.boss))
			h.livesThere("owner_occupied", h.unit(h.tenant, h.society, "T-9"), id, day(-400))
		}
		clients[name] = h.signIn(p)
	}
	treasurer := h.staff("tara", "treasurer")

	for _, tc := range []struct {
		title string
		to    object
		reach int
		sees  string
	}{
		{"owners", object{"audience": "owners"}, 2, "omana vik"},
		{"tenants", object{"audience": "tenants"}, 1, "rita"},
		{"tower", object{"building_ids": []uuid.UUID{building}}, 3, "hana omana rita"},
		{"owners in tower", object{"audience": "owners", "building_ids": []uuid.UUID{building}}, 1, "omana"},
		{"villa", object{"unit_ids": []uuid.UUID{villa, villa}}, 1, "vik"},
		{"two places", object{"unit_ids": []uuid.UUID{tower}, "building_ids": []uuid.UUID{garden}}, 3, "omana rita vik"},
	} {
		id := data[created](h.admin.do("POST", h.at+"/notices", with(object{"category": "general", "title": tc.title, "body": "x", "needs_acknowledgement": false}, tc.to)).want(201)).ID
		if got := data[addressedNotice](h.admin.do("GET", path("notices", id), nil).want(200)); got.Reaches == nil || *got.Reaches != tc.reach {
			t.Errorf("%s reaches %+v, want %d", tc.title, got, tc.reach)
		}
		h.admin.do("POST", path("notices", id, "/publish"), nil).want(204)
		h.work()
		var saw, told []string
		for name, c := range clients {
			listed := slices.ContainsFunc(data[[]addressedNotice](c.do("GET", h.at+"/notices", nil).want(200)), func(n addressedNotice) bool { return n.Title == tc.title })
			opened := c.do("GET", path("notices", id), nil)
			if (opened.status == 200) != listed {
				t.Errorf("%s: %s sees it in the list: %t, but opening it gives %d", tc.title, name, listed, opened.status)
			}
			if !listed {
				opened.want(404)
				c.do("POST", path("notices", id, "/read"), object{"acknowledge": false}).want(404)
			} else {
				saw = append(saw, name)
				if n := data[addressedNotice](opened); n.Reaches != nil || n.Places != nil || len(n.PlaceNames) != 0 {
					t.Errorf("a reader learns whom else it is for: %+v", n)
				}
			}
			if slices.Contains(titles(inbox(c)), "New notice: "+tc.title) {
				told = append(told, name)
			}
		}
		slices.Sort(saw)
		slices.Sort(told)
		if got := strings.Join(saw, " "); got != tc.sees {
			t.Errorf("%s is seen by %q, want %q", tc.title, got, tc.sees)
		}
		if !slices.Equal(saw, told) {
			t.Errorf("%s: seen by %v, but told to %v", tc.title, saw, told)
		}
		treasurer.do("GET", path("notices", id), nil).want(404)
	}

	// Whom it is for can change in a draft only, and places must be of this society.
	draft := object{"category": "general", "title": "Draft", "body": "x", "needs_acknowledgement": false, "audience": "owners", "unit_ids": []uuid.UUID{tower}}
	id := data[created](h.admin.do("POST", h.at+"/notices", draft).want(201)).ID
	change := with(draft, object{"urgent": false, "expires_on": nil, "building_ids": []uuid.UUID{garden}, "unit_ids": []uuid.UUID{}, "version": 1})
	h.admin.do("PATCH", path("notices", id), change).want(204)
	if got := data[addressedNotice](h.admin.do("GET", path("notices", id), nil).want(200)); len(got.Places) != 1 || got.Places[0].Name != "Garden" || got.Audience != "owners" {
		t.Errorf("after the change: %+v", got)
	}
	other := h.addSociety(h.tenant, "palm")
	theirs := h.unit(h.tenant, other, "P-1")
	h.admin.do("PATCH", path("notices", id), with(change, object{"version": 2, "unit_ids": []uuid.UUID{theirs}})).wantCode(422, "VALIDATION_FAILED")
	h.admin.do("PATCH", path("notices", id), with(change, object{"version": 2, "audience": "nobody"})).wantCode(422, "VALIDATION_FAILED")
	h.admin.do("PATCH", path("notices", id), with(change, object{"version": 2, "audience": "tenants"})).want(204)
	h.admin.do("POST", path("notices", id, "/publish"), nil).wantCode(409, "NOBODY_TO_REACH")
	h.admin.do("PATCH", path("notices", id), with(change, object{"version": 3})).want(204)
	h.admin.do("POST", path("notices", id, "/publish"), nil).want(204)
	for _, sql := range []string{
		`UPDATE organization.notices SET audience = 'everyone' WHERE id = $1`, `DELETE FROM organization.notice_places WHERE notice_id = $1`,
	} {
		if _, err := h.owner.Exec(t.Context(), sql, id); err == nil {
			t.Errorf("the database allowed: %s", sql)
		}
	}
}

func TestDocumentsForOneUnit(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	unit := h.unit(h.tenant, h.society, "T-1")
	ownerP, ownerID := h.neighbour("omana")
	h.owns(h.tenant, h.society, unit, ownerID, h.boss)
	ritaP, ritaID := h.neighbour("rita")
	_, member := h.lives(h.tenant, h.society, unit, ritaID, h.boss)
	owner, rita := h.signIn(ownerP), h.signIn(ritaP)
	neighbour, _ := h.participant("ned")
	carl := h.staff("carl", "committee_member")

	h.admin.do("POST", h.at+"/documents", object{"title": "x", "category": "other", "audience": "unit", "sensitive": false}).wantCode(422, "VALIDATION_FAILED")
	other := h.unit(h.tenant, h.addSociety(h.tenant, "palm"), "P-1")
	h.admin.do("POST", h.at+"/documents", object{"title": "x", "category": "other", "audience": "unit", "unit_id": other, "sensitive": false}).wantCode(422, "VALIDATION_FAILED")
	id := h.share("Leak report", "unit", object{"unit_id": unit})
	secret := h.share("Agreement", "unit", object{"unit_id": unit, "sensitive": true})
	h.work()
	for name, c := range map[string]*client{"owner": owner, "tenant": rita} {
		if got := titles(inbox(c)); !slices.Contains(got, "New document for T-1: Leak report") || !slices.Contains(got, "New document for T-1") {
			t.Errorf("the %s was told %v", name, got)
		}
		c.do("GET", path("documents", id, "/download-url"), nil).want(200)
		c.do("GET", path("documents", secret), nil).want(200)
	}
	for _, c := range []*client{neighbour, carl} {
		if got := shownDocuments(c.do("GET", h.at+"/documents", nil).want(200)); got != "" || len(inbox(c)) != 0 {
			t.Errorf("someone else sees %q", got)
		}
		c.do("GET", path("documents", id), nil).want(404)
		c.do("GET", path("documents", id, "/download-url"), nil).want(404)
		c.do("GET", h.at+"/documents?unit_id="+unit.String(), nil).want(200)
	}
	if got := shownDocuments(h.admin.do("GET", h.at+"/documents?unit_id="+unit.String(), nil).want(200)); got != "Agreement, Leak report" {
		t.Errorf("the office finds %q for the unit", got)
	}

	// The document is older than the move: the next household does not see it, and the last one no longer does.
	h.exec(`UPDATE documents.documents SET created_at = now() - interval '30 days'`)
	h.exec(`UPDATE property.household_members SET valid_until = $2 WHERE id = $1`, member, day(-5))
	h.exec(`UPDATE property.occupancies SET valid_until = $2 WHERE unit_id = $1`, unit, day(-5))
	newP, newID := h.neighbour("nora")
	h.livesThere("rented", unit, newID, day(-5))
	nora := h.signIn(newP)
	nora.do("GET", path("documents", id), nil).want(404)
	if got := shownDocuments(nora.do("GET", h.at+"/documents", nil).want(200)); got != "" {
		t.Errorf("a later resident sees %q", got)
	}
	rita.do("GET", path("documents", id), nil).want(403) // She has no place here any more.
	owner.do("GET", path("documents", id), nil).want(200)

	// Shown to all owners instead, it belongs to no unit.
	h.admin.do("PATCH", path("documents", id), object{"title": "Leak report", "category": "other", "description": nil, "audience": "owners", "unit_id": unit, "sensitive": false, "version": 2}).want(204)
	if scalar[bool](h.env, `SELECT unit_id IS NOT NULL FROM documents.documents WHERE id = $1`, id) {
		t.Error("a document for owners still names a unit")
	}
}

type roleView struct {
	ID          uuid.UUID
	Code, Name  string
	Own         bool
	Holders     int
	Version     int
	RequiresMFA bool `json:"requires_mfa"`
	Permissions []struct{ Permission, Access string }
}

func TestOwnRoles(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	other := h.addSociety(h.tenant, "palm")
	next := h.signIn(h.societyPerson("stella", h.tenant, other, "society_admin"))
	find := func(c *client, name string) *roleView {
		list := data[[]roleView](c.do("GET", "/iam/roles", nil).want(200))
		if i := slices.IndexFunc(list, func(r roleView) bool { return r.Name == name }); i >= 0 {
			return &list[i]
		}
		return nil
	}
	role := object{"name": "Notice writer", "description": "Writes notices", "permissions": []string{"society.notice.view", "society.notice.create"}}
	id := data[created](h.admin.do("POST", "/iam/roles", role).want(201)).ID
	made := find(h.admin, "Notice writer")
	if made == nil || made.ID != id || !made.Own || len(made.Permissions) != 2 || made.Permissions[0].Access != "any" || made.RequiresMFA {
		t.Fatalf("the role is %+v", made)
	}

	// Never more than the maker holds, and nothing that decides about access.
	refused := func(codes ...string) {
		t.Helper()
		h.admin.do("POST", "/iam/roles", with(role, object{"name": "Too much", "permissions": codes})).wantCode(422, "VALIDATION_FAILED")
		h.admin.do("PATCH", path("iam/roles", id), with(role, object{"version": 1, "permissions": append([]string{"society.notice.view"}, codes...)})).wantCode(422, "VALIDATION_FAILED")
	}
	refused("finance.journal.post")
	refused("iam.role.assign")
	refused("iam.role.manage")
	refused("society.management.manage")
	refused("tenant.society.create")
	refused("platform.tenant.view")
	refused("resident.self.manage")
	refused("nothing.at.all")
	h.admin.do("POST", "/iam/roles", with(role, object{"name": "Empty", "permissions": []string{}})).wantCode(422, "VALIDATION_FAILED")
	h.admin.do("POST", "/iam/roles", role).wantCode(422, "VALIDATION_FAILED")
	h.admin.do("POST", "/iam/roles", with(role, object{"name": "secretary"})).wantCode(422, "VALIDATION_FAILED")
	h.staff("sam", "secretary").do("POST", "/iam/roles", role).want(403)

	// Next door it does not exist.
	if find(next, "Notice writer") != nil {
		t.Error("the society next door sees the role")
	}
	stranger := h.societyPerson("sven", h.tenant, other)
	next.do("POST", "/iam/role-assignments", object{"user_id": stranger.ID, "role": made.Code}).wantCode(422, "VALIDATION_FAILED")
	next.do("PATCH", path("iam/roles", id), with(role, object{"version": 1})).want(404)
	next.do("POST", path("iam/roles", id, "/retire"), nil).want(404)

	// Someone with the role can do that and no more, and a change counts from the next request.
	nina := h.societyPerson("nina", h.tenant, h.society)
	h.admin.do("POST", "/iam/role-assignments", object{"user_id": nina.ID, "role": made.Code}).want(201)
	c := h.signIn(nina)
	notice := object{"category": "general", "title": "x", "body": "x", "needs_acknowledgement": false}
	first := data[created](c.do("POST", h.at+"/notices", notice).want(201)).ID
	c.do("POST", path("notices", first, "/publish"), nil).want(403)
	h.admin.do("PATCH", path("iam/roles", id), with(role, object{"version": 1, "permissions": []string{"society.notice.view", "society.notice.publish"}})).want(204)
	h.admin.do("PATCH", path("iam/roles", id), with(role, object{"version": 1})).wantCode(409, "STALE_VERSION")
	c.do("POST", h.at+"/notices", notice).want(403)
	c.do("POST", path("notices", first, "/publish"), nil).want(204)
	if got := find(h.admin, "Notice writer"); got.Holders != 1 || got.Version != 2 {
		t.Errorf("after the change: %+v", got)
	}

	// A fixed role cannot be changed or retired.
	fixed := scalar[uuid.UUID](h.env, `SELECT id FROM iam.roles WHERE code = 'secretary'`)
	h.admin.do("PATCH", path("iam/roles", fixed), with(role, object{"version": 1})).want(404)
	h.admin.do("POST", path("iam/roles", fixed, "/retire"), nil).want(404)

	h.admin.do("POST", path("iam/roles", id, "/retire"), nil).want(204)
	c.do("GET", h.at+"/notices", nil).want(403)
	h.admin.do("POST", "/iam/role-assignments", object{"user_id": nina.ID, "role": made.Code}).wantCode(422, "VALIDATION_FAILED")
	if find(h.admin, "Notice writer") != nil {
		t.Error("a retired role is still listed")
	}
	h.admin.do("POST", "/iam/roles", role).want(201) // The name is free again.
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE action IN ('iam.role.create', 'iam.role.update', 'iam.role.retire') AND society_id = $1`, h.society); n != 4 {
		t.Errorf("the trail holds %d changes of roles, want 4", n)
	}
}

// TestOwnRolesCannotTouchFixedOnes goes around the service, as a mistake in a query would.
func TestOwnRolesCannotTouchFixedOnes(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.exec(`INSERT INTO iam.roles (code, name, description, assignable_scopes, tenant_id, society_id) VALUES ('own_a', 'A', '', '{society}', $1, $2)`, h.tenant, h.society)
	other := h.addTenant("next")
	for _, sql := range []string{
		`UPDATE iam.roles SET name = 'x'`,
		`DELETE FROM iam.role_permissions`,
	} {
		tag, err := h.asTenant(other, sql)
		if err != nil || tag != 0 {
			t.Errorf("%s: %d rows, %v", sql, tag, err)
		}
	}
	for _, sql := range []string{
		`INSERT INTO iam.role_permissions (role_id, permission_id, access) SELECT r.id, p.id, 'any' FROM iam.roles r, iam.permissions p WHERE r.code = 'resident' AND p.code = 'finance.journal.post'`,
		`INSERT INTO iam.roles (code, name, description, assignable_scopes) VALUES ('x', 'x', '', '{tenant}')`,
		`INSERT INTO iam.roles (code, name, description, assignable_scopes, tenant_id, society_id) SELECT 'own_x', 'x', '', '{society}', tenant_id, id FROM platform.societies`,
	} {
		if tag, err := h.asTenant(h.tenant, sql); err == nil && tag != 1 || err == nil && !strings.Contains(sql, "own_x") {
			t.Errorf("%s: %d rows, %v", sql, tag, err)
		}
	}
}

func TestLanguageOfAPersonAndASociety(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	type choice struct {
		Language    string
		OwnLanguage *string `json:"own_language"`
	}
	is := func(want string, own bool) {
		t.Helper()
		if got := data[choice](h.admin.do("GET", "/me", nil).want(200)); got.Language != want || (got.OwnLanguage != nil) != own {
			t.Errorf("got %+v, want %s", got, want)
		}
	}
	is("en", false)
	society := object{"name": "Lake", "timezone": "Asia/Kolkata", "version": 1}
	h.admin.do("PATCH", h.at, with(society, object{"language": "fr"})).wantCode(422, "VALIDATION_FAILED")
	h.admin.do("PATCH", h.at, with(society, object{"language": "kn"})).want(200)
	is("kn", false)
	h.admin.do("PATCH", h.at, with(society, object{"version": 2})).want(200) // Left out, it stays.
	is("kn", false)
	h.admin.do("PUT", "/me/language", object{"language": "xx"}).wantCode(422, "VALIDATION_FAILED")
	h.admin.do("PUT", "/me/language", object{"language": "hi"}).want(204)
	is("hi", true)
	h.admin.do("PUT", "/me/language", object{"language": nil}).want(204)
	is("kn", false)
	h.client().do("PUT", "/me/language", object{"language": "hi"}).want(401)
}

func TestMessagesInTheLanguageOfTheReader(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	rita, _ := h.participant("rita")
	omar, _ := h.participant("omar")
	h.admin.do("PATCH", h.at, object{"name": "Lake", "timezone": "Asia/Kolkata", "version": 1, "language": "kn"}).want(200)
	rita.do("PUT", "/me/language", object{"language": "hi"}).want(204)
	id := h.publish("Water off", false)
	h.work()
	said := map[string]string{}
	for _, m := range h.mail.messages {
		if m.To == "rita@example.com" || m.To == "omar@example.com" {
			said[m.To] = m.Subject
			if strings.Contains(m.Text, "Hello") || strings.Contains(m.Text, "Read more") || !strings.Contains(m.Text, "/notices/"+id.String()) {
				t.Errorf("the email reads %q", m.Text)
			}
		}
	}
	for to, code := range map[string]string{"rita@example.com": "hi", "omar@example.com": "kn"} {
		if want := "Lake: " + language.Say(code, "New notice: Water off"); said[to] != want || !strings.Contains(want, "Water off") || strings.Contains(want, "notice") {
			t.Errorf("%s got %q, want %q", to, said[to], want)
		}
	}

	// On screen, the language of the request counts, for messages and for what went wrong.
	omar.header.Set("Accept-Language", "mr")
	if got, want := inbox(omar)[0].Title, language.Say("mr", "New notice: Water off"); got != want {
		t.Errorf("the inbox says %q, want %q", got, want)
	}
	wrong := omar.do("PUT", "/me/language", object{"language": "xx"}).wantCode(422, "VALIDATION_FAILED")
	for _, english := range []string{"Check the highlighted fields.", "Choose one of the languages."} {
		if got := string(wrong.body); strings.Contains(got, english) || !strings.Contains(got, language.Say("mr", english)) {
			t.Errorf("the answer is %s", got)
		}
	}
}

// asTenant runs one statement as the API does for a customer, and reports how many rows it touched.
func (e *env) asTenant(tenant uuid.UUID, sql string) (rows int64, err error) {
	e.t.Helper()
	api, err := pgx.Connect(e.t.Context(), databaseURL(e.owner.Config().ConnConfig.Database, apiUser()))
	must(e.t, err)
	defer func() { _ = api.Close(context.Background()) }()
	err = pgx.BeginFunc(e.t.Context(), api, func(tx pgx.Tx) error {
		if _, err := tx.Exec(e.t.Context(), `SELECT set_config('app.scope', 'tenant', true), set_config('app.tenant_id', $1, true)`, tenant.String()); err != nil {
			return err
		}
		tag, err := tx.Exec(e.t.Context(), sql)
		rows = tag.RowsAffected()
		return err
	})
	return rows, err
}
