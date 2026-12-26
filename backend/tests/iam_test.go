package tests

import (
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
)

// fillPath replaces every path parameter with id.
func fillPath(path, id string) string {
	parts := strings.Split(path, "/")
	for i, p := range parts {
		if strings.HasPrefix(p, "{") {
			parts[i] = id
		}
	}
	return strings.Join(parts, "/")
}

// TestRBACMatrix tries every role on every endpoint. The expectation comes straight from the seeded
// tables, so it does not depend on the code under test.
func TestRBACMatrix(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tenant := e.tenant("acme")
	lake := e.society(tenant, "lake")

	rows, err := e.owner.Query(t.Context(), `SELECT code, assignable_scopes[1] FROM iam.roles ORDER BY code`)
	must(t, err)
	type role struct{ Code, Scope string }
	roles, err := pgx.CollectRows(rows, pgx.RowToStructByPos[role])
	must(t, err)

	var allowed, refused atomic.Int64
	t.Run("roles", func(t *testing.T) {
		for _, r := range roles {
			t.Run(r.Code, func(t *testing.T) {
				t.Parallel()
				if r.Code == "support_visitor" {
					return // It comes from a request that a customer approved: see TestSupportSeesOnlyWhatItMay.
				}
				e := *e // Each role reports for itself.
				e.t = t
				p := e.person("p-" + r.Code)
				switch r.Scope {
				case "platform":
					e.role(p, r.Code, "platform", nil, nil, nil)
				case "tenant":
					e.join(p, tenant, nil)
					e.role(p, r.Code, "tenant", &tenant, nil, nil)
				default:
					e.join(p, tenant, &lake)
					var scopeID *uuid.UUID
					if r.Scope != "society" {
						id := uuid.New()
						scopeID = &id
					}
					e.role(p, r.Code, r.Scope, &tenant, &lake, scopeID)
				}
				c := e.signIn(p)
				// Entering explicitly, because tenant-wide people have several workspaces.
				switch r.Scope {
				case "platform":
					c.enter("platform", nil, nil).want(200)
				case "tenant":
					c.enter("tenant", &tenant, nil).want(200)
				default:
					c.enter("society", &tenant, &lake).want(200)
				}
				held := scalar[[]string](&e, `SELECT array_agg(p.code) FROM iam.role_permissions rp JOIN iam.roles r ON r.id = rp.role_id
					JOIN iam.permissions p ON p.id = rp.permission_id WHERE r.code = $1`, r.Code)
				for _, route := range e.server.Routes() {
					if route.Access != httpx.Permitted {
						continue
					}
					holds := slices.Contains(held, route.Permission) || slices.Contains(held, route.InClub)
					// The ID names nothing, so an allowed request fails later: on the body, or with 404.
					got := c.do(route.Method, fillPath(route.Path, uuid.NewString()), map[string]any{"nonsense": 1})
					if holds == (got.status == 403) || got.status >= 500 {
						t.Errorf("%s %s: got %d, holds %s: %v", route.Method, route.Path, got.status, route.Permission, holds)
					}
					if holds {
						allowed.Add(1)
					} else {
						refused.Add(1)
					}
				}
			})
		}
	})
	t.Logf("%d roles: %d allowed and %d refused combinations", len(roles), allowed.Load(), refused.Load())
}

// TestSeededBoundaries pins the separations that the blueprint names in §6.4 and §16.2.
func TestSeededBoundaries(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	holds := func(role, pattern string) bool {
		return scalar[bool](e, `SELECT EXISTS (SELECT 1 FROM iam.role_permissions rp JOIN iam.roles r ON r.id = rp.role_id
			JOIN iam.permissions p ON p.id = rp.permission_id WHERE r.code = $1 AND p.code LIKE $2)`, role, pattern)
	}
	for _, tc := range []struct{ role, pattern string }{
		{"treasurer", "club.accounting.%"},
		{"society_admin", "club.accounting.%"},
		{"society_admin", "finance.%"},
		{"tenant_admin", "finance.%"},
		{"club_manager", "finance.%"},
		{"club_accountant", "finance.%"},
		{"gate_guard", "finance.%"},
		{"gate_guard", "resident.%"},
		{"technician", "procurement.%approve"},
		{"maintenance_manager", "procurement.%approve"},
	} {
		if holds(tc.role, tc.pattern) {
			t.Errorf("%s holds %s", tc.role, tc.pattern)
		}
	}
	if n := scalar[int](e, `SELECT count(*) FROM iam.role_permissions rp JOIN iam.roles r ON r.id = rp.role_id
		JOIN iam.permissions p ON p.id = rp.permission_id
		WHERE ('platform' = ANY(r.assignable_scopes)) <> (p.code LIKE 'platform.%')`); n != 0 {
		t.Errorf("%d permissions cross the line between platform and customers", n)
	}
	if access := scalar[string](e, `SELECT string_agg(DISTINCT rp.access, ',') FROM iam.role_permissions rp JOIN iam.roles r ON r.id = rp.role_id
		JOIN iam.permissions p ON p.id = rp.permission_id WHERE r.code = 'technician' AND p.code LIKE 'maintenance.%'
			AND p.code NOT IN ('maintenance.category.view', 'maintenance.part.view')`); access != "assigned" {
		t.Errorf("technicians have %q access to maintenance work", access)
	}
}

func TestPermissionConstantsExist(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for _, r := range e.server.Routes() {
		for _, code := range []string{r.Permission, r.InClub} {
			if code != "" && !scalar[bool](e, `SELECT EXISTS (SELECT 1 FROM iam.permissions WHERE code = $1)`, code) {
				t.Errorf("%s %s needs the unknown permission %s", r.Method, r.Path, code)
			}
		}
	}
}

func TestInviteAndAssign(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tenant := e.tenant("acme")
	lake := e.society(tenant, "lake")
	admin := e.societyPerson("asha", tenant, lake, "society_admin")
	c := e.signIn(admin)

	invite := map[string]any{"email": "new@example.com", "display_name": "New Person", "roles": []string{"treasurer"}}
	c.header.Set("Idempotency-Key", "k1")
	first := data[created](c.do("POST", "/iam/memberships", invite).want(201))
	second := data[created](c.do("POST", "/iam/memberships", invite).want(201))
	if first != second {
		t.Error("a repeated request made a second membership")
	}
	invite["display_name"] = "Someone Else"
	c.do("POST", "/iam/memberships", invite).wantCode(422, "IDEMPOTENCY_KEY_REUSED")
	c.header.Del("Idempotency-Key")
	c.do("POST", "/iam/memberships", invite).wantCode(409, "ALREADY_A_MEMBER")

	e.work()
	if len(e.mail.messages) != 1 {
		t.Fatalf("sent %d invitations, want 1", len(e.mail.messages))
	}
	newcomer := person{Email: "new@example.com"}
	e.client().login(newcomer).want(401)
	e.client().do("POST", "/auth/password/reset", map[string]string{"token": e.mail.lastLink(t), "password": password}).want(204)
	n := e.client()
	got := data[me](n.login(newcomer).want(200))
	if !slices.Equal(got.Roles, []string{"treasurer"}) || *got.Context.SocietyID != lake {
		t.Errorf("unexpected roles or workspace: %+v", got)
	}

	assign := func(user uuid.UUID, role string) response {
		return c.do("POST", "/iam/role-assignments", map[string]any{"user_id": user, "role": role})
	}
	extra := data[created](assign(got.User.ID, "committee_member").want(201))
	assign(got.User.ID, "committee_member").wantCode(409, "ALREADY_ASSIGNED")
	assign(admin.ID, "treasurer").wantCode(403, "SELF_ASSIGNMENT")
	for _, role := range []string{"tenant_admin", "platform_super_admin", "gate_guard", "club_manager", "resident", "nonsense"} {
		assign(got.User.ID, role).wantCode(422, "VALIDATION_FAILED")
	}
	assign(e.person("stranger").ID, "committee_member").wantCode(422, "VALIDATION_FAILED")

	c.do("DELETE", "/iam/role-assignments/"+extra.ID.String(), nil).want(204)
	if roles := data[me](n.do("GET", "/me", nil).want(200)).Roles; slices.Contains(roles, "committee_member") {
		t.Error("a revoked role still applies")
	}
	own := scalar[uuid.UUID](e, `SELECT id FROM iam.role_assignments WHERE user_id = $1`, admin.ID)
	c.do("DELETE", "/iam/role-assignments/"+own.String(), nil).wantCode(409, "OWN_ROLE")
}

func TestInvitingWithRolesNeedsBothPermissions(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tenant := e.tenant("acme")
	lake := e.society(tenant, "lake")
	admin := e.societyPerson("asha", tenant, lake, "society_admin")
	e.exec(`INSERT INTO iam.authorization_policies (tenant_id, user_id, permission_id, reason, created_by)
		SELECT $1, $2, id, 'test', $2 FROM iam.permissions WHERE code = 'iam.role.assign'`, tenant, admin.ID)
	c := e.signIn(admin)
	c.do("POST", "/iam/memberships", map[string]any{"email": "a@example.com", "display_name": "A", "roles": []string{"treasurer"}}).wantCode(403, "FORBIDDEN")
	c.do("POST", "/iam/memberships", map[string]any{"email": "a@example.com", "display_name": "A"}).want(201)
	c.do("POST", "/iam/role-assignments", map[string]any{"user_id": admin.ID, "role": "treasurer"}).wantCode(403, "FORBIDDEN")
}

func TestRemovingAMemberEndsAccess(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tenant := e.tenant("acme")
	lake := e.society(tenant, "lake")
	admin := e.signIn(e.societyPerson("asha", tenant, lake, "society_admin"))
	p := e.societyPerson("bina", tenant, lake, "committee_member", "society_admin")
	c := e.signIn(p)
	c.do("GET", "/iam/memberships", nil).want(200)

	membership := scalar[uuid.UUID](e, `SELECT id FROM iam.memberships WHERE user_id = $1`, p.ID).String()
	c.do("DELETE", "/iam/memberships/"+membership, nil).wantCode(409, "OWN_MEMBERSHIP")
	admin.do("DELETE", "/iam/memberships/"+membership, nil).want(204)

	got := data[me](c.do("GET", "/me", nil).want(200))
	if got.Context.Kind != "none" || len(got.Permissions) != 0 {
		t.Errorf("a removed member still has %+v", got)
	}
	c.do("GET", "/iam/memberships", nil).want(403)
	c.enter("society", &tenant, &lake).want(404)

	// Coming back does not bring the old roles back.
	admin.do("POST", "/iam/memberships", map[string]any{"email": p.Email, "display_name": "Bina"}).want(201)
	got = data[me](c.enter("society", &tenant, &lake).want(200))
	if len(got.Roles) != 0 {
		t.Errorf("old roles returned: %v", got.Roles)
	}
}

func TestExpiredGrantsStopWorking(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tenant := e.tenant("acme")
	lake := e.society(tenant, "lake")
	p := e.societyPerson("ivy", tenant, lake, "internal_auditor")
	c := e.signIn(p)
	c.do("GET", "/audit/events", nil).want(200)
	e.exec(`UPDATE iam.role_assignments SET valid_from = now() - interval '2 days', valid_until = now() - interval '1 day' WHERE user_id = $1`, p.ID)
	c.do("GET", "/audit/events", nil).want(403)

	e.exec(`UPDATE iam.role_assignments SET valid_until = NULL WHERE user_id = $1`, p.ID)
	c.do("GET", "/audit/events", nil).want(200)
	e.exec(`UPDATE iam.memberships SET valid_from = now() - interval '2 days', valid_until = now() - interval '1 day' WHERE user_id = $1`, p.ID)
	c.do("GET", "/audit/events", nil).want(403)
}

func TestOnePersonManyWorkspaces(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tenantA, tenantB := e.tenant("acme"), e.tenant("bravo")
	lake, palm, sun := e.society(tenantA, "lake"), e.society(tenantA, "palm"), e.society(tenantB, "sun")
	p := e.societyPerson("mia", tenantA, lake, "resident", "internal_auditor")
	e.join(p, tenantA, &palm)
	e.role(p, "resident", "society", &tenantA, &palm, nil)
	e.join(p, tenantB, &sun)
	e.role(p, "committee_member", "society", &tenantB, &sun, nil)

	c := e.client()
	if got := data[me](c.login(p).want(200)); got.Context.Kind != "none" || len(got.Permissions) != 0 {
		t.Fatalf("a workspace was chosen for the user: %+v", got)
	}
	if n := len(data[[]map[string]any](c.do("GET", "/me/contexts", nil).want(200))); n != 3 {
		t.Fatalf("got %d workspaces, want 3", n)
	}
	for _, tc := range []struct {
		tenant, society uuid.UUID
		roles           []string
		audit           int
	}{
		{tenantA, lake, []string{"internal_auditor", "resident"}, 200},
		{tenantA, palm, []string{"resident"}, 403},
		{tenantB, sun, []string{"committee_member"}, 403},
	} {
		got := data[me](c.enter("society", &tc.tenant, &tc.society).want(200))
		if !slices.Equal(got.Roles, tc.roles) {
			t.Errorf("got roles %v, want %v", got.Roles, tc.roles)
		}
		c.do("GET", "/audit/events", nil).want(tc.audit)
	}
	c.enter("tenant", &tenantA, nil).want(404)
	c.enter("platform", nil, nil).want(404)
	c.enter("society", &tenantB, &lake).want(404)
	c.enter("society", nil, nil).want(404)
}

func TestAssignmentWithEndDate(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tenant := e.tenant("acme")
	lake := e.society(tenant, "lake")
	c := e.signIn(e.societyPerson("asha", tenant, lake, "society_admin"))
	p := e.societyPerson("dev", tenant, lake)
	body := map[string]any{"user_id": p.ID, "role": "secretary", "valid_until": time.Now().Add(-time.Hour)}
	c.do("POST", "/iam/role-assignments", body).wantCode(422, "VALIDATION_FAILED")
	body["valid_until"] = time.Now().Add(time.Hour)
	c.do("POST", "/iam/role-assignments", body).want(201)
}

func TestRegistryEndpoints(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tenant := e.tenant("acme")
	c := e.signIn(e.tenantPerson("tina", tenant, "tenant_auditor"))
	if n := len(data[[]map[string]any](c.do("GET", "/iam/roles", nil).want(200))); n != 29 {
		t.Errorf("got %d roles, want 29", n)
	}
	if n := len(data[[]map[string]any](c.do("GET", "/iam/permissions", nil).want(200))); n < 60 {
		t.Errorf("got only %d permissions", n)
	}
	if got := data[me](c.do("GET", "/me", nil).want(200)); !slices.Contains(got.Permissions, authorization.RoleView) {
		t.Errorf("unexpected permissions %v", got.Permissions)
	}
}
