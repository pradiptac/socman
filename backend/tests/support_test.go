package tests

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/installation"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/support"
)

// TestSupportSeesOnlyWhatItMay goes from the request to the end of a look, and tries every endpoint on the way.
func TestSupportSeesOnlyWhatItMay(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tenant, other := e.tenant("acme"), e.tenant("other")
	lake, palm, far := e.society(tenant, "lake"), e.society(tenant, "palm"), e.society(other, "far")
	owner := e.tenantPerson("tara", tenant, "tenant_admin")
	admin := e.signIn(owner)
	admin.enter("tenant", &tenant, nil).want(200)
	helper := e.platformPerson("hari", "platform_support")
	hari := e.signIn(helper)
	ask := "/platform/tenants/" + tenant.String() + "/support-access"
	in := object{"society_id": lake, "reason": "Bills are missing", "hours": 2}

	hari.do("POST", ask, with(in, object{"hours": 25})).want(422)
	hari.do("POST", ask, with(in, object{"reason": " "})).want(422)
	hari.do("POST", ask, with(in, object{"society_id": far})).want(404)
	hari.do("POST", "/platform/tenants/"+other.String()+"/support-access", with(in, object{"society_id": far})).wantCode(409, "NOBODY_DECIDES")
	id := data[created](hari.do("POST", ask, in).want(201)).ID
	hari.do("POST", ask, in).wantCode(409, "ALREADY_ASKED")
	if got := data[[]map[string]any](hari.do("GET", "/platform/tenants/"+tenant.String()+"/societies", nil).want(200)); len(got) != 2 {
		t.Errorf("can ask about %v", got)
	}

	// Until somebody agrees there is nothing to see.
	hari.enter("society", &tenant, &lake).want(404)
	e.work()
	if m := e.mail.messages; len(m) != 1 || m[0].To != owner.Email || !strings.Contains(m[0].Text, "Bills are missing") || !strings.Contains(m[0].Text, "2 hours") {
		t.Fatalf("the administrator was told %+v", m)
	}
	office := e.signIn(e.societyPerson("sam", tenant, lake, "society_admin"))
	path := "/support-access/" + id.String()
	office.do("POST", path+"/approve", nil).want(403)
	stranger := e.signIn(e.tenantPerson("olga", other, "tenant_admin"))
	stranger.enter("tenant", &other, nil).want(200)
	stranger.do("POST", path+"/approve", nil).want(404)
	admin.do("POST", path+"/approve", nil).want(204)
	admin.do("POST", path+"/decline", nil).wantCode(409, "INVALID_TRANSITION")
	e.work()
	if m := e.mail.messages; len(m) != 2 || m[1].To != helper.Email || m[1].Subject != "You can look into lake" {
		t.Errorf("support was told %+v", m)
	}

	hari.enter("society", &tenant, &palm).want(404)
	hari.enter("tenant", &tenant, nil).want(404)
	hari.enter("society", &tenant, &lake).want(200)
	got := data[struct {
		me
		Context struct {
			Until *time.Time `json:"support_until"`
		} `json:"context"`
	}](hari.do("GET", "/me", nil).want(200))
	if got.Context.Until == nil || time.Until(*got.Context.Until) > 2*time.Hour || time.Until(*got.Context.Until) < 110*time.Minute {
		t.Errorf("it is open until %v", got.Context.Until)
	}

	// Every endpoint: what the role may read works, and nothing else does.
	held := scalar[[]string](e, `SELECT array_agg(p.code) FROM iam.role_permissions rp JOIN iam.roles r ON r.id = rp.role_id
		JOIN iam.permissions p ON p.id = rp.permission_id WHERE r.code = 'support_visitor'`)
	if len(held) < 30 {
		t.Fatalf("support holds %v", held)
	}
	for _, secret := range []string{"hr.payroll.view", "hr.employee.view", "security.incident.view", "resident.emergency_contact.view", "documents.document.manage", "audit.event.view"} {
		if slices.Contains(held, secret) {
			t.Errorf("support holds %s", secret)
		}
	}
	places := strings.NewReplacer("{tenantId}", tenant.String(), "{societyId}", lake.String())
	opened := 0
	for _, r := range e.server.Routes() {
		if r.Access != httpx.Permitted {
			continue
		}
		p := fillPath(places.Replace(r.Path), uuid.NewString())
		may := r.Method == "GET" && (slices.Contains(held, r.Permission) || slices.Contains(held, r.InClub))
		answer := hari.do(r.Method, p, object{})
		if may == (answer.status == 403) || answer.status >= 500 {
			t.Errorf("%s %s: got %d, may: %v", r.Method, r.Path, answer.status, may)
		}
		if may {
			opened++
		}
	}
	hari.do("POST", "/societies/"+lake.String()+"/notices", object{}).wantCode(403, "SUPPORT_READ_ONLY")

	looks := scalar[int](e, `SELECT count(*) FROM audit.audit_events WHERE action = 'support.look' AND tenant_id = $1 AND society_id = $2 AND actor_user_id = $3 AND resource_id = $4`,
		tenant, lake, helper.ID, id)
	if looks < opened {
		t.Errorf("%d looks are recorded, want at least %d", looks, opened)
	}
	if seen := data[[]support.Look](admin.do("GET", path+"/looks", nil).want(200)); len(seen) == 0 || seen[0].What == "" {
		t.Errorf("the customer sees %+v", seen)
	}
	list := data[[]support.Access](admin.do("GET", "/tenants/"+tenant.String()+"/support-access", nil).want(200))
	if len(list) != 1 || list[0].Status != "approved" || list[0].RequestedByName != "hari" || list[0].Looks == 0 {
		t.Errorf("the list shows %+v", list)
	}

	// It ends the moment that the customer says so, also for a session that is open.
	hari.do("GET", "/societies/"+lake.String(), nil).want(200)
	admin.do("POST", path+"/end", nil).want(204)
	if s := hari.do("GET", "/societies/"+lake.String(), nil).status; s != 403 && s != 404 && s != 401 {
		t.Errorf("after the end it answers %d", s)
	}
	hari.enter("society", &tenant, &lake).want(404)
	admin.do("POST", path+"/end", nil).wantCode(409, "INVALID_TRANSITION")
	if n := scalar[int](e, `SELECT count(*) FROM audit.audit_events WHERE tenant_id = $1 AND action IN ('support.ask', 'support.approve', 'support.end')`, tenant); n != 3 {
		t.Errorf("%d steps are in the trail of the customer, want 3", n)
	}
}

func TestSupportEndsByItself(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tenant := e.tenant("acme")
	lake := e.society(tenant, "lake")
	admin := e.signIn(e.tenantPerson("tara", tenant, "tenant_admin"))
	admin.enter("tenant", &tenant, nil).want(200)
	helper := e.platformPerson("hari", "platform_support")
	hari := e.signIn(helper)
	ask := func() string {
		return data[created](hari.do("POST", "/platform/tenants/"+tenant.String()+"/support-access", object{"society_id": lake, "reason": "Help", "hours": 1}).want(201)).ID.String()
	}

	// Withdrawn, declined, and left for too long.
	id := ask()
	hari.do("POST", "/platform/support-access/"+id+"/end", nil).want(204)
	admin.do("POST", "/support-access/"+id+"/approve", nil).wantCode(409, "INVALID_TRANSITION")
	id = ask()
	admin.do("POST", "/support-access/"+id+"/decline", nil).want(204)
	hari.enter("society", &tenant, &lake).want(404)
	id = ask()
	e.exec(`UPDATE platform.support_access SET requested_at = now() - interval '8 days' WHERE id = $1`, id)
	admin.do("POST", "/support-access/"+id+"/approve", nil).wantCode(409, "INVALID_TRANSITION")
	hari.do("POST", "/platform/support-access/"+id+"/end", nil).want(204)

	// The time is up.
	id = ask()
	admin.do("POST", "/support-access/"+id+"/approve", nil).want(204)
	hari.enter("society", &tenant, &lake).want(200)
	e.exec(`UPDATE platform.support_access SET decided_at = decided_at - interval '61 minutes', expires_at = expires_at - interval '61 minutes' WHERE id = $1`, id)
	if s := hari.do("GET", "/societies/"+lake.String(), nil).status; s != 403 && s != 404 && s != 401 {
		t.Errorf("after an hour it answers %d", s)
	}
	hari.enter("platform", nil, nil).want(200)
	if got := data[[]support.Access](hari.do("GET", "/platform/support-access", nil).want(200)); len(got) != 4 || got[0].Status != "over" || !got[0].Mine {
		t.Errorf("the list shows %+v", got)
	}

	// Whoever leaves support loses it at once.
	id = ask()
	admin.do("POST", "/support-access/"+id+"/approve", nil).want(204)
	hari.enter("society", &tenant, &lake).want(200)
	e.exec(`UPDATE iam.role_assignments SET status = 'revoked' WHERE user_id = $1`, helper.ID)
	if s := hari.do("GET", "/societies/"+lake.String(), nil).status; s < 400 {
		t.Errorf("after leaving support it answers %d", s)
	}

	// Somebody who belongs there does not come as support.
	both := e.platformPerson("bela", "platform_support")
	e.join(both, tenant, &lake)
	e.role(both, "secretary", "society", &tenant, &lake, nil)
	bela := e.signIn(both)
	bela.enter("platform", nil, nil).want(200)
	bela.do("POST", "/platform/tenants/"+tenant.String()+"/support-access", object{"society_id": lake, "reason": "Help", "hours": 1}).wantCode(409, "ALREADY_IN")
}

func TestListOfInstallations(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tenant := e.tenant("acme")
	c := e.signIn(e.platformPerson("ops", "platform_ops_admin"))
	here := data[installation.Manifest](c.do("GET", "/platform/manifest", nil).want(200))
	if here.Kind != "shared" || here.SchemaVersion != scalar[int](e, `SELECT version FROM public.schema_migrations`) || len(here.Modules) != 9 {
		t.Errorf("it says about itself %+v", here)
	}
	in := object{"tenant_id": tenant, "name": "Acme", "web_address": "https://acme.example.com/", "region": "Mumbai", "modules": []string{"gate"}, "upgrades": "each_release", "keep_backups_days": 35}
	c.do("POST", "/platform/installations", with(in, object{"web_address": "http://acme.example.com"})).want(422)
	c.do("POST", "/platform/installations", with(in, object{"modules": []string{"clubs"}})).want(422)
	id := data[created](c.do("POST", "/platform/installations", in).want(201)).ID
	c.do("POST", "/platform/installations", in).want(422)
	path := "/platform/installations/" + id.String()
	release := object{"release": "1.2.0", "schema_version": here.SchemaVersion, "installed_on": "2026-01-05", "backup_checked": false}
	c.do("POST", path+"/releases", release).want(422)
	c.do("POST", path+"/releases", with(release, object{"backup_checked": true})).want(204)
	delete(in, "tenant_id")
	c.do("PATCH", path, with(in, object{"status": "running", "version": 9})).wantCode(409, "STALE_VERSION")
	c.do("PATCH", path, with(in, object{"status": "running", "version": 1})).want(204)
	got := data[[]installation.Profile](c.do("GET", "/platform/installations", nil).want(200))
	if len(got) != 1 || got[0].Status != "running" || got[0].WebAddress != "https://acme.example.com" || !slices.Equal(got[0].Modules, []string{"gate", "core"}) || len(got[0].Releases) != 1 || got[0].Releases[0].ByName != "ops" {
		t.Errorf("the list shows %+v", got)
	}
}
