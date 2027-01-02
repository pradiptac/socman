package tests

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
)

// TestNoCrossTenantAccess gives an administrator of one tenant the IDs of another tenant's records and
// tries them on every endpoint that takes one.
func TestNoCrossTenantAccess(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	mine, theirs := e.tenant("mine"), e.tenant("theirs")
	mySociety, theirSociety := e.society(mine, "home"), e.society(theirs, "away")
	victim := e.person("victim")
	membership := e.join(victim, theirs, &theirSociety)
	assignment := e.role(victim, "secretary", "society", &theirs, &theirSociety, nil)
	ids := e.records(theirs, theirSociety, victim)
	maps.Copy(ids, map[string]uuid.UUID{"{tenantId}": theirs, "{societyId}": theirSociety, "{membershipId}": membership, "{assignmentId}": assignment, "{userId}": victim.ID})
	words := strings.NewReplacer("{kind}", "notice", "{report}", "visitors")

	tenantAdmin := e.signIn(e.tenantPerson("ta", mine, "tenant_admin"))
	tenantAdmin.enter("tenant", &mine, nil).want(200)
	societyAdmin := e.signIn(e.societyPerson("sa", mine, mySociety, "society_admin"))

	held := data[me](tenantAdmin.do("GET", "/me", nil).want(200)).Permissions
	tried := 0
	for _, r := range e.server.Routes() {
		// Some that ask for a session alone decide by the record. The others are about oneself.
		if r.Access != httpx.Permitted && (r.Access != httpx.SignedIn || strings.HasPrefix(r.Path, "/me") || strings.HasPrefix(r.Path, "/auth") || strings.HasPrefix(r.Path, "/notifications")) || !strings.Contains(r.Path, "{") || strings.HasPrefix(r.Path, "/platform/") {
			continue
		}
		path := r.Path
		for name, id := range ids {
			// What several kinds of records are called by is told apart by the start of the path.
			if start, _, _ := strings.Cut(name, "{"); start != "" && strings.HasPrefix(path, name) {
				path = start + id.String() + strings.TrimPrefix(path, name)
			}
		}
		for name, id := range ids {
			path = strings.ReplaceAll(path, name, id.String())
		}
		path = words.Replace(path)
		if strings.Contains(path, "{") {
			t.Fatalf("%s has a parameter this test does not know", r.Path)
		}
		try := func(c *client) response {
			if r.Method == "PUT" && (strings.HasSuffix(path, "/proof") || strings.HasSuffix(path, "/receipt") || strings.HasPrefix(path, "/rental-agreements/")) ||
				r.Method == "POST" && (strings.HasSuffix(path, "/photos") || strings.HasSuffix(path, "/picture") || strings.HasSuffix(path, "/proof") || strings.HasSuffix(path, "/file") || strings.HasSuffix(path, "/versions") || strings.HasPrefix(path, "/assets/") && strings.HasSuffix(path, "/documents") || strings.Contains(path, "/uploads/")) {
				return c.upload(r.Method, path, "deed.pdf", []byte("%PDF-1.7"))
			}
			// Empty on purpose: what is wrong with a request must not show before the record is out of reach.
			return c.do(r.Method, path, map[string]any{})
		}
		if got := try(societyAdmin); got.status != 404 && got.status != 403 {
			t.Errorf("%s %s: got %d: %s", r.Method, r.Path, got.status, got.body)
		}
		// The tenant administrator holds many of these permissions, so there only the place can stop it.
		if got := try(tenantAdmin); got.status != 404 && (got.status != 403 || slices.Contains(held, r.Permission)) {
			t.Errorf("%s %s as tenant administrator: got %d: %s", r.Method, r.Path, got.status, got.body)
		}
		tried++
	}
	if tried < 515 {
		t.Fatalf("only %d endpoints were tried", tried)
	}
	if scalar[int](e, `SELECT count(*) FROM iam.memberships WHERE id = $1 AND status = 'active'`, membership) != 1 {
		t.Error("the other tenant's data changed")
	}

	for _, path := range []string{"/iam/memberships", "/iam/role-assignments", "/audit/events", "/tenants/" + mine.String() + "/societies"} {
		body := string(tenantAdmin.do("GET", path, nil).want(200).body)
		for _, secret := range []uuid.UUID{theirs, theirSociety, victim.ID, membership, assignment} {
			if strings.Contains(body, secret.String()) {
				t.Errorf("%s shows the other tenant's %s", path, secret)
			}
		}
	}
}

func TestNoAccessToASiblingSociety(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tenant := e.tenant("acme")
	lake, palm := e.society(tenant, "lake"), e.society(tenant, "palm")
	neighbour := e.person("ned")
	membership := e.join(neighbour, tenant, &palm)
	assignment := e.role(neighbour, "secretary", "society", &tenant, &palm, nil)
	admin := e.signIn(e.societyPerson("asha", tenant, lake, "society_admin"))

	admin.do("GET", "/societies/"+palm.String(), nil).want(404)
	admin.do("PATCH", "/societies/"+palm.String(), map[string]any{"name": "x", "timezone": "UTC", "version": 1}).want(404)
	admin.do("DELETE", "/iam/memberships/"+membership.String(), nil).want(404)
	admin.do("DELETE", "/iam/role-assignments/"+assignment.String(), nil).want(404)
	admin.do("POST", "/iam/role-assignments", map[string]any{"user_id": neighbour.ID, "role": "treasurer"}).want(422)
	admin.enter("society", &tenant, &palm).want(404)
	admin.enter("tenant", &tenant, nil).want(404)
	for _, path := range []string{"/iam/memberships", "/iam/role-assignments", "/audit/events"} {
		if strings.Contains(string(admin.do("GET", path, nil).want(200).body), neighbour.ID.String()) {
			t.Errorf("%s shows a member of the sibling society", path)
		}
	}

	// A tenant administrator reaches both, but only one at a time.
	head := e.signIn(e.tenantPerson("tina", tenant, "tenant_admin"))
	head.enter("society", &tenant, &lake).want(200)
	head.do("GET", "/societies/"+lake.String(), nil).want(200)
	head.do("GET", "/societies/"+palm.String(), nil).want(404)
	head.enter("society", &tenant, &palm).want(200)
	head.do("GET", "/societies/"+palm.String(), nil).want(200)
}

func TestPlatformStaffCannotReadCustomerData(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tenant := e.tenant("acme")
	lake := e.society(tenant, "lake")
	for _, role := range []string{"platform_super_admin", "platform_support"} {
		c := e.signIn(e.platformPerson(role, role))
		c.do("GET", "/platform/tenants", nil).want(200)
		c.enter("tenant", &tenant, nil).want(404)
		c.enter("society", &tenant, &lake).want(404)
		for _, path := range []string{"/societies/" + lake.String(), "/tenants/" + tenant.String() + "/societies", "/iam/memberships", "/audit/events"} {
			c.do("GET", path, nil).want(403)
		}
	}
}

// TestRowSecurity goes beneath the application: it queries every table that has a tenant_id with the
// API's own database login.
func TestRowSecurity(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	a, b := e.tenant("aaa"), e.tenant("bbb")
	for _, tenant := range []uuid.UUID{a, b} {
		s := e.society(tenant, "home")
		p := e.societyPerson("p"+tenant.String()[:8], tenant, s, "secretary")
		e.records(tenant, s, p)
		e.exec(`INSERT INTO iam.authorization_policies (tenant_id, user_id, permission_id, reason, created_by) SELECT $1, $2, id, 'r', $2 FROM iam.permissions LIMIT 1`, tenant, p.ID)
		e.exec(`INSERT INTO integrations.idempotency_keys (tenant_id, actor_user_id, operation, key, request_hash, expires_at) VALUES ($1, $2, 'o', 'k', '', now())`, tenant, p.ID)
		e.exec(`INSERT INTO integrations.outbox_events (tenant_id, aggregate_type, aggregate_id, event_type) VALUES ($1, 't', $1, 't')`, tenant)
		e.exec(`INSERT INTO audit.audit_events (tenant_id, action, resource_type, outcome) VALUES ($1, 'a', 'r', 'success')`, tenant)
	}

	rows, err := e.owner.Query(ctx, `SELECT format('%I.%I', table_schema, table_name) FROM information_schema.columns
		JOIN information_schema.tables USING (table_schema, table_name)
		WHERE column_name = 'tenant_id' AND table_type = 'BASE TABLE' ORDER BY 1`)
	must(t, err)
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	must(t, err)
	if len(tables) < 8 {
		t.Fatalf("found only %v", tables)
	}

	api, err := pgx.Connect(ctx, databaseURL(e.owner.Config().ConnConfig.Database, apiUser()))
	must(t, err)
	defer func() { _ = api.Close(ctx) }()
	inScope := func(scope string, tenant any, check func(pgx.Tx)) {
		t.Helper()
		tx, err := api.Begin(ctx)
		must(t, err)
		_, err = tx.Exec(ctx, `SELECT set_config('app.scope', $1, true), set_config('app.tenant_id', COALESCE($2::text, ''), true)`, scope, tenant)
		must(t, err)
		check(tx)
		must(t, tx.Rollback(ctx))
	}
	for _, table := range tables {
		if table == "iam.roles" {
			table = "(SELECT * FROM iam.roles WHERE created_by IS NOT NULL) own" // Everyone may read the fixed ones.
		}
		inScope("tenant", a.String(), func(tx pgx.Tx) {
			var own, foreign int
			must(t, tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE tenant_id = $1), count(*) FILTER (WHERE tenant_id IS DISTINCT FROM $1) FROM `+table, a).Scan(&own, &foreign))
			if table == "platform.account_recoveries" {
				own = 1 - own // Our own business: a customer hears about it by email and in the audit trail.
			}
			if own == 0 || foreign != 0 {
				t.Errorf("%s: sees %d own and %d foreign rows", table, own, foreign)
			}
		})
		inScope("", nil, func(tx pgx.Tx) {
			var n int
			must(t, tx.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n))
			if n != 0 {
				t.Errorf("%s: shows %d rows without a tenant", table, n)
			}
		})
	}
	inScope("tenant", a.String(), func(tx pgx.Tx) {
		tag, err := tx.Exec(ctx, `UPDATE platform.societies SET name = 'x' WHERE tenant_id = $1`, b)
		must(t, err)
		if tag.RowsAffected() != 0 {
			t.Error("changed another tenant's society")
		}
		if _, err := tx.Exec(ctx, `INSERT INTO platform.societies (tenant_id, code, name, jurisdiction_code, timezone, currency) VALUES ($1, 'new', 'n', 'IN', 'UTC', 'INR')`, b); err == nil {
			t.Error("inserted into another tenant")
		}
	})
	for _, table := range []string{"credentials", "sessions", "refresh_tokens", "mfa_factors", "recovery_codes", "password_links", "auth_throttles"} {
		inScope("tenant", a.String(), func(tx pgx.Tx) {
			var n int
			must(t, tx.QueryRow(ctx, `SELECT count(*) FROM identity.`+table).Scan(&n))
			if n != 0 {
				t.Errorf("identity.%s is visible from inside a tenant", table)
			}
		})
	}
	inScope("tenant", a.String(), func(tx pgx.Tx) {
		var n int
		must(t, tx.QueryRow(ctx, `SELECT count(*) FROM identity.users`).Scan(&n))
		if n != 2 {
			t.Errorf("sees %d people, want only its own member and the one who left", n)
		}
	})
}

func TestTenantTransactionNeedsATenant(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	if e.db.TenantTx(t.Context(), uuid.Nil, func(*dbgen.Queries) error { return nil }) == nil {
		t.Fatal("a tenant transaction started without a tenant")
	}
}

func TestDeniedRequestsAreAudited(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tenant := e.tenant("acme")
	lake := e.society(tenant, "lake")
	e.signIn(e.societyPerson("rita", tenant, lake, "resident")).do("GET", "/iam/memberships", nil).want(403)

	auditor := e.signIn(e.societyPerson("ivy", tenant, lake, "internal_auditor"))
	events := data[[]struct {
		Action, Outcome string
		ActorName       string `json:"actor_name"`
		Metadata        json.RawMessage
	}](auditor.do("GET", "/audit/events", nil).want(200))
	if len(events) != 1 || events[0].Action != "iam.membership.view" || events[0].Outcome != "denied" || events[0].ActorName != "rita" {
		t.Fatalf("unexpected trail: %+v", events)
	}

	// Trying again and again does not fill the trail, which nobody can empty.
	sam := e.signIn(e.societyPerson("sam", tenant, lake, "resident"))
	for range 12 {
		sam.do("GET", "/iam/memberships", nil).want(403)
	}
	if got := scalar[string](e, `SELECT string_agg(metadata->>'times', ' ' ORDER BY occurred_at) FROM audit.audit_events a JOIN identity.users u ON u.id = a.actor_user_id WHERE u.display_name = 'sam'`); got != "1 10" {
		t.Errorf("12 refusals left the records %s", got)
	}
}
