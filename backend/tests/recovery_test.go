package tests

import (
	"strings"
	"testing"
	"time"
)

type recovery struct {
	ID         string     `json:"id"`
	Status     string     `json:"status"`
	WaitsUntil *time.Time `json:"waits_until"`
}

// TestLostSecondStep goes from the lost phone to a new one, and tries what a deceiver would try.
func TestLostSecondStep(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tenant := e.tenant("acme")
	owner := e.tenantPerson("tara", tenant, "tenant_admin")
	tara := e.signIn(owner)
	support, ops := e.platformPerson("sana", "platform_support"), e.platformPerson("omar", "platform_ops_admin")
	sana, omar := e.signIn(support), e.signIn(ops)
	in := object{"kind": "two_step", "email": owner.Email, "reason": "Lost the phone on the train", "identity_check": "Called the number in the contract"}
	const all = "/platform/recoveries"

	sana.do("POST", all, with(in, object{"email": "nobody@example.com"})).want(422)
	sana.do("POST", all, with(in, object{"identity_check": " "})).want(422)
	sana.do("POST", all, with(in, object{"email": support.Email})).want(422)
	sana.do("POST", all, with(in, object{"tenant_id": tenant})).want(422)
	tara.do("POST", all, in).want(403)
	plain := e.person("paul")
	sana.do("POST", all, with(in, object{"email": plain.Email})).wantCode(409, "NO_TWO_STEP")
	first := data[created](sana.do("POST", all, in).want(201)).ID.String()
	sana.do("POST", all, in).wantCode(409, "ALREADY_ASKED")
	e.work()
	if m := e.mail.newest(owner.Email); !strings.Contains(m, "If it was not you, sign in as usual now") {
		t.Errorf("the person was told %q", m)
	}
	if m := e.mail.newest(ops.Email); !strings.Contains(m, "You decide as the second person") {
		t.Errorf("the colleague was told %q", m)
	}

	// One person is not enough, whatever their role.
	sana.do("POST", all+"/"+first+"/approve", nil).want(403)
	boss := e.signIn(e.platformPerson("sven", "platform_super_admin"))
	own := data[created](boss.do("POST", all, with(in, object{"email": ops.Email})).want(201)).ID.String()
	boss.do("POST", all+"/"+own+"/approve", nil).wantCode(409, "OWN_REQUEST")
	omar.do("POST", all+"/"+own+"/approve", nil).wantCode(409, "ABOUT_YOU")
	omar.do("POST", all+"/"+own+"/withdraw", nil).want(404)
	boss.do("POST", all+"/"+own+"/withdraw", nil).want(204)

	// The person still has the phone after all: somebody pretended to be them.
	e.exec(`UPDATE identity.sessions SET last_seen_at = now() + interval '1 second' WHERE user_id = $1`, owner.ID)
	omar.do("POST", all+"/"+first+"/approve", nil).wantCode(409, "NOT_NEEDED")
	if got := data[[]recovery](omar.do("GET", all, nil).want(200)); got[1].ID != first || got[1].Status != "not_needed" {
		t.Errorf("the list says %+v", got)
	}
	omar.do("POST", all+"/"+first+"/decline", nil).want(204)
	omar.do("POST", all+"/"+first+"/approve", nil).wantCode(409, "INVALID_TRANSITION")

	// This time it is true.
	e.exec(`UPDATE identity.sessions SET last_seen_at = now() - interval '1 hour' WHERE user_id = $1`, owner.ID)
	second := data[created](sana.do("POST", all, in).want(201)).ID.String()
	e.work()
	e.mail.messages = nil
	omar.do("POST", all+"/"+second+"/approve", nil).want(204)
	tara.do("GET", "/me", nil).want(401)
	if got := scalar[int](e, `SELECT count(*) FROM identity.mfa_factors WHERE user_id = $1`, owner.ID) + scalar[int](e, `SELECT count(*) FROM identity.recovery_codes WHERE user_id = $1`, owner.ID); got != 0 {
		t.Errorf("%d secrets are left", got)
	}
	// Whoever knows the password alone does not get in. Only the mailbox leads to a new one.
	e.client().login(owner).want(401)
	e.work()
	var link string
	for _, m := range e.mail.messages {
		if found := linkPattern.FindStringSubmatch(m.Text); found != nil && m.To == owner.Email {
			link = found[1]
		}
	}
	c := e.client()
	c.do("POST", "/auth/password/reset", object{"token": link, "password": "a quite different password"}).want(204)
	c.do("POST", "/auth/login", object{"email": owner.Email, "password": "a quite different password"}).want(200)
	c.do("GET", "/tenants/"+tenant.String()+"/subscription", nil).want(403)
	c.enrol("a quite different password")
	c.enter("tenant", &tenant, nil).want(200)
	c.do("GET", "/tenants/"+tenant.String()+"/subscription", nil).want(200)
	if got := scalar[int](e, `SELECT count(*) FROM audit.audit_events WHERE action = 'recovery.two_step' AND tenant_id = $1`, tenant); got != 1 {
		t.Error("the account does not see it in its trail")
	}
}

// TestNewAdministrator is for an account that nobody can open any more.
func TestNewAdministrator(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tenant, empty := e.tenant("acme"), e.tenant("empty")
	gone := e.tenantPerson("gita", tenant, "tenant_admin")
	sana, omar := e.signIn(e.platformPerson("sana", "platform_support")), e.signIn(e.platformPerson("omar", "platform_ops_admin"))
	in := object{"kind": "administrator", "tenant_id": tenant, "email": "nina@example.com", "name": "Nina New", "reason": "Gita left the company", "identity_check": "Letter of the committee, and a call"}
	const all = "/platform/recoveries"

	sana.do("POST", all, with(in, object{"name": ""})).want(422)
	sana.do("POST", all, with(in, object{"tenant_id": nil})).want(422)
	sana.do("POST", all, with(in, object{"email": gone.Email})).wantCode(409, "ALREADY_ADMINISTRATOR")
	id := data[created](sana.do("POST", all, in).want(201)).ID.String()
	e.work()
	if m := e.mail.newest(gone.Email); !strings.Contains(m, "sign in within three days") {
		t.Errorf("the administrator was told %q", m)
	}
	omar.do("POST", all+"/"+id+"/approve", nil).wantCode(409, "TOO_EARLY")
	if got := data[[]recovery](omar.do("GET", all, nil).want(200)); got[0].WaitsUntil == nil || time.Until(*got[0].WaitsUntil) < 71*time.Hour {
		t.Errorf("the list says %+v", got)
	}
	e.exec(`ALTER TABLE platform.account_recoveries DISABLE TRIGGER USER; UPDATE platform.account_recoveries SET requested_at = now() - interval '73 hours';
		ALTER TABLE platform.account_recoveries ENABLE TRIGGER USER`)
	e.signIn(gone) // Nobody is gone.
	omar.do("POST", all+"/"+id+"/approve", nil).wantCode(409, "NOT_NEEDED")
	e.exec(`UPDATE identity.sessions SET last_seen_at = now() - interval '5 days' WHERE user_id = $1`, gone.ID)
	omar.do("POST", all+"/"+id+"/approve", nil).want(204)
	e.work()
	if m := e.mail.newest("nina@example.com"); !strings.Contains(m, "set-password") {
		t.Errorf("the new administrator was told %q", m)
	}
	if m := e.mail.newest(gone.Email); !strings.Contains(m, "Nina New an administrator of acme") {
		t.Errorf("the old administrator was told %q", m)
	}

	// Nobody has to be asked in an account without administrators, and members can be promoted.
	member := e.tenantPerson("mona", empty, "tenant_auditor")
	id = data[created](sana.do("POST", all, with(in, object{"tenant_id": empty, "email": member.Email})).want(201)).ID.String()
	omar.do("POST", all+"/"+id+"/approve", nil).want(204)
	mona := e.signIn(member)
	mona.enter("tenant", &empty, nil).want(200)
	mona.do("PUT", "/tenants/"+empty.String()+"/subscription", object{}).want(422)

	// A request that nobody answered is over, and makes room.
	old := data[created](sana.do("POST", all, with(in, object{"email": "zoe@example.com"})).want(201)).ID.String()
	e.exec(`ALTER TABLE platform.account_recoveries DISABLE TRIGGER USER; UPDATE platform.account_recoveries SET requested_at = now() - interval '8 days' WHERE status = 'requested';
		ALTER TABLE platform.account_recoveries ENABLE TRIGGER USER`)
	omar.do("POST", all+"/"+old+"/approve", nil).wantCode(409, "INVALID_TRANSITION")
	sana.do("POST", all, with(in, object{"email": "zoe@example.com"})).want(201)
}
