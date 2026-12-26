package tests

import (
	"bytes"
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func resident(e *env) person {
	tenant := e.tenant("acme")
	return e.societyPerson("rita", tenant, e.society(tenant, "lake"), "resident")
}

func TestLogin(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := resident(e)
	c := e.client()
	res := c.login(p).want(200)

	got := data[me](res)
	if got.User.ID != p.ID || got.Context.Kind != "society" {
		t.Fatalf("the only workspace was not entered: %+v", got)
	}
	cookies := (&http.Response{Header: res.header}).Cookies()
	if len(cookies) != 2 {
		t.Fatalf("got %d cookies, want 2", len(cookies))
	}
	for _, ck := range cookies {
		if !ck.HttpOnly || ck.SameSite != http.SameSiteStrictMode {
			t.Errorf("cookie %s is not HttpOnly and SameSite=Strict", ck.Name)
		}
		if bytes.Contains(res.body, []byte(ck.Value)) {
			t.Errorf("the value of %s is in the response body", ck.Name)
		}
	}
	c.do("GET", "/me", nil).want(200)
	e.client().do("GET", "/me", nil).wantCode(401, "UNAUTHENTICATED")
}

func TestLoginFailuresLookAlike(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := resident(e)
	suspended := e.person("sam")
	e.exec(`UPDATE identity.users SET status = 'suspended' WHERE id = $1`, suspended.ID)

	body := func(email, pw string) string {
		r := e.client().do("POST", "/auth/login", map[string]string{"email": email, "password": pw}).wantCode(401, "INVALID_CREDENTIALS")
		var v struct{ Error map[string]any }
		must(t, json.Unmarshal(r.body, &v))
		delete(v.Error, "request_id")
		b, _ := json.Marshal(v)
		return string(b)
	}
	wrong := body(p.Email, "not the password")
	if unknown := body("nobody@example.com", password); unknown != wrong {
		t.Errorf("an unknown account answers differently: %s / %s", unknown, wrong)
	}
	if sus := body(suspended.Email, password); sus != wrong {
		t.Errorf("a suspended account answers differently: %s / %s", sus, wrong)
	}
	if n := scalar[int](e, `SELECT count(*) FROM audit.security_events WHERE event_type = 'login' AND outcome = 'failure'`); n != 3 {
		t.Errorf("recorded %d failures, want 3", n)
	}
}

func TestLoginThrottling(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := resident(e)
	bad := map[string]string{"email": p.Email, "password": "wrong"}

	// Guesses made in parallel are all counted.
	var wg sync.WaitGroup
	statuses := make(chan int, 30)
	for range 30 {
		wg.Go(func() { statuses <- e.client().do("POST", "/auth/login", bad).status })
	}
	wg.Wait()
	close(statuses)
	judged := 0
	for s := range statuses {
		if s == 401 {
			judged++
		} else if s != 429 {
			t.Errorf("unexpected status %d", s)
		}
	}
	if judged != 10 {
		t.Errorf("%d guesses were judged, want 10", judged)
	}
	e.client().login(p).wantCode(429, "TOO_MANY_ATTEMPTS")

	e.exec(`UPDATE identity.auth_throttles SET window_ends_at = now() - interval '1 second'`)
	e.client().login(p).want(200)
}

func TestSuccessForgetsEarlierFailures(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := resident(e)
	for range 3 {
		for range 9 {
			e.client().do("POST", "/auth/login", map[string]string{"email": p.Email, "password": "wrong"}).want(401)
		}
		e.client().login(p).want(200)
	}
}

func TestLogout(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.signIn(resident(e))
	stolen := c.copy()
	c.do("POST", "/auth/logout", nil).want(204)
	if c.cookie("cos_access") != "" || c.cookie("cos_refresh") != "" {
		t.Error("cookies were not cleared")
	}
	stolen.do("GET", "/me", nil).want(401)
	stolen.do("POST", "/auth/refresh", nil).want(401)
	c.do("POST", "/auth/logout", nil).want(204)
}

func TestLogoutWithOnlyARefreshToken(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.signIn(resident(e))
	e.exec(`UPDATE identity.sessions SET access_expires_at = now()`)
	stolen := c.copy()
	c.do("POST", "/auth/logout", nil).want(204)
	stolen.do("POST", "/auth/refresh", nil).want(401)
}

func TestRefresh(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.signIn(resident(e))
	e.exec(`UPDATE identity.sessions SET access_expires_at = now()`)
	c.do("GET", "/me", nil).want(401)
	c.do("POST", "/auth/refresh", nil).want(204)
	c.do("GET", "/me", nil).want(200)

	e.exec(`UPDATE identity.refresh_tokens SET expires_at = now()`)
	c.do("POST", "/auth/refresh", nil).want(401)
	e.client().do("POST", "/auth/refresh", nil).want(401)
}

func TestRefreshTokenReuseEndsTheSession(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.signIn(resident(e))
	thief := c.copy()
	c.do("POST", "/auth/refresh", nil).want(204)
	e.exec(`UPDATE identity.refresh_tokens SET used_at = now() - interval '1 minute' WHERE used_at IS NOT NULL`)

	thief.do("POST", "/auth/refresh", nil).want(401)
	c.do("GET", "/me", nil).want(401)
	c.do("POST", "/auth/refresh", nil).want(401)
	if n := scalar[int](e, `SELECT count(*) FROM audit.security_events WHERE event_type = 'refresh_token_reused'`); n != 1 {
		t.Errorf("recorded %d reuse events, want 1", n)
	}
}

func TestParallelRefresh(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.signIn(resident(e))
	tabs := make([]*client, 8)
	for i := range tabs {
		tabs[i] = c.copy()
	}
	var wg sync.WaitGroup
	statuses := make([]int, len(tabs))
	for i, tab := range tabs {
		wg.Go(func() { statuses[i] = tab.do("POST", "/auth/refresh", nil).status })
	}
	wg.Wait()
	winners := 0
	for i, s := range statuses {
		switch s {
		case 204:
			winners++
			tabs[i].do("GET", "/me", nil).want(200) // The losers did not end the session.
		case 409:
		default:
			t.Errorf("unexpected status %d", s)
		}
	}
	if winners != 1 {
		t.Errorf("%d refreshes succeeded, want 1", winners)
	}
}

func TestSuspendedUserLosesAccessAtOnce(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := resident(e)
	c := e.signIn(p)
	e.exec(`UPDATE identity.users SET status = 'suspended' WHERE id = $1`, p.ID)
	c.do("GET", "/me", nil).want(401)
	c.do("POST", "/auth/refresh", nil).want(401)
}

func TestSessions(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := resident(e)
	laptop, phone := e.signIn(p), e.signIn(p)
	other := e.signIn(e.person("olga"))

	type session struct {
		ID      uuid.UUID `json:"id"`
		Current bool      `json:"current"`
	}
	list := data[[]session](laptop.do("GET", "/auth/sessions", nil).want(200))
	if len(list) != 2 {
		t.Fatalf("got %d sessions, want 2", len(list))
	}
	phoneID := list[0].ID
	if list[0].Current {
		phoneID = list[1].ID
	}
	other.do("DELETE", "/auth/sessions/"+phoneID.String(), nil).want(404)
	phone.do("GET", "/me", nil).want(200)
	laptop.do("DELETE", "/auth/sessions/"+phoneID.String(), nil).want(204)
	phone.do("GET", "/me", nil).want(401)
	laptop.do("GET", "/me", nil).want(200)
}

func TestPasswordReset(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := resident(e)
	c := e.signIn(p)

	e.client().do("POST", "/auth/password/forgot", map[string]string{"email": "RITA@example.com"}).want(202)
	if stored := scalar[string](e, `SELECT payload::text FROM integrations.outbox_events`); stored != "{}" {
		t.Errorf("the event carries %s", stored)
	}
	e.work()
	link := e.mail.lastLink(t)

	set := func(token, pw string) response {
		return e.client().do("POST", "/auth/password/reset", map[string]string{"token": token, "password": pw})
	}
	set(link, "short").wantCode(422, "VALIDATION_FAILED")
	set(link, "123456789012").wantCode(422, "VALIDATION_FAILED")
	set(link, "Rita-2026-rita").wantCode(422, "VALIDATION_FAILED") // Her name. The link still works after it.
	set("guess", "another good password").wantCode(410, "LINK_EXPIRED")
	set(link, "another good password").want(204)
	set(link, "a third good password").wantCode(410, "LINK_EXPIRED")

	c.do("GET", "/me", nil).want(401)
	e.client().login(p).want(401)
	e.client().do("POST", "/auth/login", map[string]string{"email": p.Email, "password": "another good password"}).want(200)

	if n := scalar[int](e, `SELECT count(*) FROM identity.password_links WHERE token_hash = convert_to($1, 'UTF8')`, link); n != 0 {
		t.Error("the link is stored in the clear")
	}
}

func TestExpiredLink(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := resident(e)
	e.client().do("POST", "/auth/password/forgot", map[string]string{"email": p.Email}).want(202)
	e.work()
	e.exec(`UPDATE identity.password_links SET expires_at = now()`)
	e.client().do("POST", "/auth/password/reset", map[string]string{"token": e.mail.lastLink(t), "password": "another good password"}).want(410)
}

func TestForgotPasswordHidesWhoHasAnAccount(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	r := e.client().do("POST", "/auth/password/forgot", map[string]string{"email": "nobody@example.com"}).want(202)
	if len(r.body) != 0 {
		t.Errorf("unexpected body %s", r.body)
	}
	e.work()
	if len(e.mail.messages) != 0 {
		t.Error("an email went to an unknown address")
	}
}

func TestCrossSiteRequestsAreRefused(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.signIn(resident(e))
	c.header = http.Header{"Sec-Fetch-Site": {"cross-site"}, "Origin": {"https://evil.example"}}
	c.do("POST", "/auth/logout", nil).wantCode(403, "CROSS_ORIGIN")
	c.header = http.Header{"Origin": {"https://evil.example"}}
	c.do("POST", "/auth/logout", nil).wantCode(403, "CROSS_ORIGIN")
	c.header = http.Header{"Origin": {"http://app.test"}}
	c.do("POST", "/auth/logout", nil).want(204)
}

func TestMalformedRequests(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.client()
	for _, body := range []string{``, `{`, `[]`, `{"email":"a@b.c","password":"x","admin":true}`, `{"email":"a@b.c","password":"x"}{}`} {
		c.raw("POST", "/auth/login", []byte(body)).wantCode(400, "BAD_REQUEST")
	}
	c.do("GET", "/nowhere", nil).wantCode(404, "NOT_FOUND")
	c.do("GET", "/auth/login", nil).wantCode(405, "METHOD_NOT_ALLOWED")
}

// TestOwnersHearOfChanges is how somebody notices that another person has their password.
func TestOwnersHearOfChanges(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := resident(e)
	c := e.signIn(p)
	c.enrol()
	e.work()
	if m := e.mail.messages; len(m) != 1 || m[0].To != p.Email || m[0].Subject != "Two-step verification was set up" {
		t.Fatalf("unexpected emails: %+v", m)
	}
	e.requestReset(p)
	e.work()
	e.client().do("POST", "/auth/password/reset", object{"token": e.mail.lastLink(t), "password": "another good password"}).want(204)
	e.work()
	if m := e.mail.messages[len(e.mail.messages)-1]; m.Subject != "Your CommunityOS password was changed" {
		t.Errorf("the last email is %q", m.Subject)
	}
}

// TestSignInDuringAPasswordChange signs in with the old password while the new one is being saved.
func TestSignInDuringAPasswordChange(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.person("rita")
	tx, err := e.owner.Begin(t.Context())
	must(t, err)
	_, err = tx.Exec(t.Context(), `UPDATE identity.credentials SET password_hash = 'changed' WHERE user_id = $1`, p.ID)
	must(t, err)
	done := make(chan response)
	go func() { done <- e.client().login(p) }()
	select {
	case <-done:
		t.Error("the sign-in did not wait for the change")
	case <-time.After(time.Second):
	}
	must(t, tx.Commit(t.Context()))
	(<-done).wantCode(401, "INVALID_CREDENTIALS")
	if n := scalar[int](e, `SELECT count(*) FROM identity.sessions`); n != 0 {
		t.Errorf("%d sessions outlived the change", n)
	}
}

func TestInvitationsDoNotFillAMailbox(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	invite := func() response {
		h.exec(`UPDATE iam.memberships SET status = 'ended', valid_until = now() + interval '1 second' WHERE user_id IN (SELECT id FROM identity.users WHERE primary_email = 'nina@example.com')`)
		return h.admin.do("POST", "/iam/memberships", object{"email": "nina@example.com", "display_name": "Nina", "roles": []string{}})
	}
	for range 5 {
		invite().want(201)
	}
	invite().wantCode(409, "INVITED_TOO_OFTEN")
}
