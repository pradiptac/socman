package tests

import (
	"bytes"
	"testing"

	"github.com/google/uuid"
)

func TestPrivilegedRoleNeedsMFA(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tenant := e.tenant("acme")
	lake := e.society(tenant, "lake")
	p := e.societyPerson("asha", tenant, lake, "society_admin", "resident")

	c := e.client()
	got := data[me](c.login(p).want(200))
	if !got.MFA.Needed || got.MFA.Enrolled {
		t.Fatalf("unexpected MFA state: %+v", got.MFA)
	}
	c.do("GET", "/iam/memberships", nil).wantCode(403, "MFA_REQUIRED")

	old := e.signIn(p) // Enrols on another device and signs this one out.
	c.do("GET", "/me", nil).want(401)
	old.do("GET", "/iam/memberships", nil).want(200)
}

func TestMFALogin(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tenant := e.tenant("acme")
	p := e.societyPerson("asha", tenant, e.society(tenant, "lake"), "society_admin")
	first := e.signIn(p)

	c := e.client()
	c.secret = first.secret
	got := data[me](c.login(p).want(200))
	if !got.MFA.Enrolled || got.MFA.Verified || len(got.Permissions) != 0 || got.Context.Kind != "none" {
		t.Fatalf("a half signed-in session shows too much: %+v", got)
	}
	for _, r := range e.server.Routes() {
		if r.Access.String() == "public" || r.Access.String() == "half_signed_in" {
			continue
		}
		c.do(r.Method, fillPath(r.Path, uuid.NewString()), map[string]any{}).wantCode(403, "MFA_REQUIRED")
	}

	c.verify("000000").wantCode(422, "INVALID_CODE")
	c.verify("").wantCode(422, "INVALID_CODE")
	c.verify(c.code(-5)).wantCode(422, "INVALID_CODE")
	c.verify(c.code(0)).wantCode(422, "INVALID_CODE") // Used during enrolment.
	before := c.cookie("cos_access")
	next := c.code(1)
	c.verify(next).want(200)
	if c.cookie("cos_access") == before {
		t.Error("the session kept its old token after gaining privileges")
	}
	c.do("GET", "/iam/memberships", nil).want(200)

	replay := e.client()
	replay.login(p).want(200)
	replay.verify(next).wantCode(422, "INVALID_CODE")
}

func TestRecoveryCodes(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := resident(e)
	c := e.client()
	c.login(p).want(200)
	codes := c.enrol()
	if len(codes) != 10 {
		t.Fatalf("got %d recovery codes, want 10", len(codes))
	}

	lost := e.client()
	lost.login(p).want(200)
	lost.verify(codes[0]).want(200)
	lost.do("GET", "/auth/sessions", nil).want(200)

	again := e.client()
	again.login(p).want(200)
	again.verify(codes[0]).wantCode(422, "INVALID_CODE")
	again.verify(codes[1]).want(200)
}

func TestReplacingAFactor(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := resident(e)
	c := e.client()
	c.login(p).want(200)
	c.enrol()
	oldSecret := c.secret

	c.do("POST", "/auth/mfa/enrol", map[string]string{"password": "wrong"}).wantCode(422, "VALIDATION_FAILED")
	pending := data[struct{ Secret string }](c.do("POST", "/auth/mfa/enrol", map[string]string{"password": password}).want(200)).Secret

	// Until the new secret is confirmed, only the old one opens a session.
	half := e.client()
	half.login(p).want(200)
	half.secret = pending
	half.verify(half.code(0)).wantCode(422, "INVALID_CODE")
	half.secret = oldSecret
	half.verify(half.code(1)).want(200)

	c.secret = pending
	c.verify(c.code(0)).want(200)
	after := e.client()
	after.login(p).want(200)
	after.secret = oldSecret
	after.verify(after.code(1)).wantCode(422, "INVALID_CODE")
}

func TestMFAGuessingIsThrottled(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := resident(e)
	c := e.client()
	c.login(p).want(200)
	c.verify("123456").wantCode(409, "MFA_NOT_SET_UP")
	c.enrol()
	half := e.client()
	half.secret = c.secret
	half.login(p).want(200)
	for range 10 {
		half.verify("000000").want(422)
	}
	half.verify(half.code(1)).wantCode(429, "TOO_MANY_ATTEMPTS")
}

func TestMFASecretIsEncrypted(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	c := e.client()
	c.login(resident(e)).want(200)
	c.enrol()
	if stored := scalar[[]byte](e, `SELECT secret_ciphertext FROM identity.mfa_factors`); bytes.Contains(stored, []byte(c.secret)) {
		t.Fatal("the secret is stored in the clear")
	}
}
