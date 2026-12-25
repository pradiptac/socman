package tests

import (
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/audit"
)

type tenantView struct {
	ID           uuid.UUID `json:"id"`
	Name, Status string
	Version      int
}

func newTenantBody(code string) map[string]any {
	return map[string]any{
		"code": code, "name": "Orchid Homes", "tenant_type": "direct_customer", "timezone": "Asia/Kolkata",
		"default_currency": "INR", "admin_email": code + "@example.com", "admin_name": "First Admin",
	}
}

// TestOnboarding follows a new customer from creation to working in their first society.
func TestOnboarding(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	staff := e.signIn(e.platformPerson("ops", "platform_ops_admin"))
	made := data[tenantView](staff.do("POST", "/platform/tenants", newTenantBody("orchid")).want(201))
	if made.Status != "provisioning" {
		t.Errorf("got status %s", made.Status)
	}
	staff.do("POST", "/platform/tenants", newTenantBody("orchid")).wantCode(422, "VALIDATION_FAILED")
	staff.do("POST", "/platform/tenants/"+made.ID.String()+"/activate", nil).want(200)

	e.work()
	e.client().do("POST", "/auth/password/reset", map[string]string{"token": e.mail.lastLink(t), "password": password}).want(204)
	admin := e.signIn(person{Email: "orchid@example.com"})
	society := data[struct {
		ID       uuid.UUID
		Version  int
		TenantID uuid.UUID `json:"tenant_id"`
	}](admin.do("POST", "/tenants/"+made.ID.String()+"/societies", map[string]any{
		"code": "orchid-one", "name": "Orchid One",
		"jurisdiction_code": "IN-KA", "timezone": "Asia/Kolkata", "currency": "INR",
	}).want(201))
	admin.enter("society", &made.ID, &society.ID).want(200)
	path := "/societies/" + society.ID.String()
	change := map[string]any{"name": "Orchid One East", "timezone": "Asia/Kolkata", "version": society.Version}
	admin.do("PATCH", path, change).want(200)
	admin.do("PATCH", path, change).wantCode(409, "STALE_VERSION")
}

func TestFailedOnboardingLeavesNothing(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	staff := e.signIn(e.platformPerson("ops", "platform_ops_admin"))
	body := newTenantBody("orchid")
	body["admin_email"] = "not an address"
	body["timezone"] = "Mars/Olympus"
	staff.do("POST", "/platform/tenants", body).wantCode(422, "VALIDATION_FAILED")
	body = newTenantBody("orchid")
	body["admin_email"] = "OPS@example.com"
	staff.do("POST", "/platform/tenants", body).wantCode(422, "VALIDATION_FAILED")
	if n := scalar[int](e, `SELECT count(*) FROM platform.tenants`); n != 0 {
		t.Errorf("%d tenants were left behind", n)
	}
}

func TestSuspension(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tenant := e.tenant("acme")
	lake := e.society(tenant, "lake")
	admin := e.signIn(e.societyPerson("asha", tenant, lake, "society_admin"))
	staff := e.signIn(e.platformPerson("ops", "platform_ops_admin"))
	path := "/platform/tenants/" + tenant.String()

	staff.do("POST", path+"/suspend", map[string]string{"reason": " "}).want(422)
	staff.do("POST", path+"/suspend", map[string]string{"reason": "Unpaid"}).want(200)
	staff.do("POST", path+"/suspend", map[string]string{"reason": "Unpaid"}).wantCode(409, "INVALID_TRANSITION")

	admin.do("GET", "/iam/memberships", nil).want(200)
	admin.do("GET", "/societies/"+lake.String(), nil).want(200)
	invite := map[string]any{"email": "x@example.com", "display_name": "X"}
	admin.do("POST", "/iam/memberships", invite).wantCode(403, "ACCOUNT_SUSPENDED")
	if got := data[me](admin.do("GET", "/me", nil).want(200)); !got.Context.ReadOnly || slices.Contains(got.Permissions, "iam.membership.manage") {
		t.Errorf("the client is not told that the account is read-only: %+v", got)
	}
	staff.do("POST", path+"/activate", nil).want(200)
	admin.do("POST", "/iam/memberships", invite).want(201)

	if n := scalar[int](e, `SELECT count(*) FROM audit.audit_events WHERE action = 'platform.tenant.status'`); n != 2 {
		t.Errorf("recorded %d status changes, want 2", n)
	}
	auditor := e.signIn(e.platformPerson("aud", "platform_auditor"))
	latest := data[[]audit.Entry](auditor.do("GET", "/platform/audit/events", nil).want(200))[0]
	if latest.Action != "platform.tenant.status" || latest.TargetName == "" || latest.ActorName == nil {
		t.Errorf("the platform trail does not say who changed which account: %+v", latest)
	}
	latest = data[[]audit.Entry](admin.do("GET", "/audit/events", nil).want(200))[0]
	if latest.Action != "iam.membership.create" || latest.TargetName != "X" {
		t.Errorf("the account's trail does not say who was added: %+v", latest)
	}
}

func TestTenantEdit(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	path := "/platform/tenants/" + e.tenant("acme").String()
	staff := e.signIn(e.platformPerson("ops", "platform_ops_admin"))
	staff.do("PATCH", path, map[string]any{"name": "Acme Two", "timezone": "Asia/Kolkata", "version": 1}).want(200)
	staff.do("PATCH", path, map[string]any{"name": "Acme Three", "timezone": "Asia/Kolkata", "version": 1}).wantCode(409, "STALE_VERSION")
	if got := data[tenantView](staff.do("GET", path, nil).want(200)); got.Name != "Acme Two" || got.Version != 2 {
		t.Errorf("unexpected tenant %+v", got)
	}
	staff.do("GET", "/platform/tenants/not-an-id", nil).want(404)
}

func TestIdempotencyUnderConcurrency(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	staff := e.signIn(e.platformPerson("ops", "platform_ops_admin"))
	staff.header.Set("Idempotency-Key", "same")
	ids := make([]uuid.UUID, 6)
	var wg sync.WaitGroup
	for i := range ids {
		wg.Go(func() {
			ids[i] = data[tenantView](staff.do("POST", "/platform/tenants", newTenantBody("orchid")).want(201)).ID
		})
	}
	wg.Wait()
	for _, id := range ids {
		if id != ids[0] {
			t.Errorf("answers differ: %v", ids)
			break
		}
	}
	if n := scalar[int](e, `SELECT count(*) FROM integrations.outbox_events`); n != 1 {
		t.Errorf("%d invitations were queued, want 1", n)
	}
}

func TestPaging(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for i := range 7 {
		e.tenant(fmt.Sprintf("tenant-%d", i))
	}
	// Equal timestamps are the hard case for a cursor.
	e.exec(`UPDATE platform.tenants SET created_at = '2026-01-01' WHERE code <> 'tenant-0'`)
	staff := e.signIn(e.platformPerson("ops", "platform_support"))
	seen := map[uuid.UUID]bool{}
	cursor, pages := "", 0
	for {
		r := staff.do("GET", "/platform/tenants?limit=3&cursor="+cursor, nil).want(200)
		for _, item := range data[[]tenantView](r) {
			if seen[item.ID] {
				t.Errorf("%s was listed twice", item.ID)
			}
			seen[item.ID] = true
		}
		pages++
		if cursor = nextCursor(r); cursor == "" {
			break
		}
	}
	if len(seen) != 7 || pages != 3 {
		t.Errorf("saw %d tenants on %d pages, want 7 on 3", len(seen), pages)
	}
	staff.do("GET", "/platform/tenants?limit=0", nil).wantCode(400, "BAD_REQUEST")
}
