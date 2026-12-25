package tests

import (
	"context"
	"io"
	"log/slog"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pradiptac/socman/backend/internal/schema"
)

type contextT = context.Context

var discardLog = slog.New(slog.NewTextHandler(io.Discard, nil))

// TestMigrationsReverse builds an empty database, takes it all the way down and up again.
func TestMigrationsReverse(t *testing.T) {
	t.Parallel()
	name := "cos_mig_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	must(t, adminExec(t.Context(), "CREATE DATABASE "+name+" OWNER "+ownerLogin))
	t.Cleanup(func() { _ = adminExec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)") })
	m, err := schema.Open(databaseURL(name, url.UserPassword(ownerLogin, secret)))
	must(t, err)
	defer func() { _, _ = m.Close() }()
	must(t, m.Up())
	must(t, m.Down())

	pool, err := pgxpool.New(t.Context(), databaseURL(name, nil))
	must(t, err)
	defer pool.Close()
	var left int
	must(t, pool.QueryRow(t.Context(), `SELECT count(*) FROM pg_namespace WHERE nspname IN ('platform', 'identity', 'iam', 'integrations', 'audit',
		'resident', 'property', 'documents', 'organization', 'communications', 'security', 'maintenance')`).Scan(&left))
	if left != 0 {
		t.Errorf("%d schemas were left behind", left)
	}
	must(t, m.Up())
}

// TestDatabaseRules checks what the database refuses by itself. The first four were accepted by the
// blueprint's SQL; see docs/architecture/blueprint-review.md.
func TestDatabaseRules(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a, b := e.tenant("aaa"), e.tenant("bbb")
	theirs := e.society(b, "two")
	p := e.person("rita")
	e.exec(`INSERT INTO audit.audit_events (tenant_id, action, resource_type, outcome) VALUES ($1, 'a', 'r', 'success')`, a)
	e.exec(`INSERT INTO audit.security_events (event_type, outcome) VALUES ('login', 'success')`)

	for _, tc := range []struct {
		name, sql string
		args      []any
	}{
		{"role in one tenant for a society of another", `INSERT INTO iam.role_assignments (user_id, role_id, scope_type, tenant_id, society_id)
			SELECT $1, id, 'society', $2, $3 FROM iam.roles WHERE code = 'secretary'`, []any{p.ID, a, theirs}},
		{"membership in one tenant for a society of another", `INSERT INTO iam.memberships (user_id, tenant_id, society_id) VALUES ($1, $2, $3)`, []any{p.ID, a, theirs}},
		{"second password", `INSERT INTO identity.credentials (user_id, credential_type, password_hash) VALUES ($1, 'password', 'x')`, []any{p.ID}},
		{"audit update by the owner", `UPDATE audit.audit_events SET action = 'x'`, nil},
		{"audit delete by the owner", `DELETE FROM audit.audit_events`, nil},
		{"audit truncate by the owner", `TRUNCATE audit.audit_events`, nil},
		{"security event delete by the owner", `DELETE FROM audit.security_events`, nil},
		{"gate event update by the owner", `UPDATE security.gate_events SET reason = 'x'`, nil},
		{"gate event delete by the owner", `DELETE FROM security.gate_events`, nil},
		{"gate event truncate by the owner", `TRUNCATE security.gate_events CASCADE`, nil},
		{"request history update by the owner", `UPDATE maintenance.ticket_updates SET text = 'x'`, nil},
		{"stock movement delete by the owner", `DELETE FROM maintenance.stock_movements`, nil},
		{"platform role inside a tenant", `INSERT INTO iam.role_assignments (user_id, role_id, scope_type, tenant_id) SELECT $1, id, 'platform', $2 FROM iam.roles LIMIT 1`, []any{p.ID, a}},
		{"tenant role without a tenant", `INSERT INTO iam.role_assignments (user_id, role_id, scope_type) SELECT $1, id, 'tenant' FROM iam.roles LIMIT 1`, []any{p.ID}},
		{"self-granted role", `INSERT INTO iam.role_assignments (user_id, role_id, scope_type, granted_by) SELECT $1, id, 'platform', $1 FROM iam.roles LIMIT 1`, []any{p.ID}},
		{"same email in another case", `INSERT INTO identity.users (display_name, primary_email) VALUES ('x', 'RITA@example.com')`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := e.owner.Exec(t.Context(), tc.sql, tc.args...); err == nil {
				t.Error("the database accepted it")
			}
		})
	}
	e.platformPerson("ops", "platform_support") // Rejected by the blueprint's SQL.
}

func TestAPILoginHasOnlyWhatItNeeds(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	api, err := pgx.Connect(ctx, databaseURL(e.owner.Config().ConnConfig.Database, apiUser()))
	must(t, err)
	defer func() { _ = api.Close(ctx) }()
	for _, sql := range []string{
		`UPDATE audit.audit_events SET action = 'x'`,
		`DELETE FROM audit.security_events`,
		`UPDATE iam.role_permissions SET access = 'any'`,
		`INSERT INTO iam.permissions (code, description, is_read) VALUES ('a.b.c', 'x', true)`,
		`DELETE FROM iam.role_assignments`,
		`UPDATE security.gate_events SET flag = NULL`,
		`DELETE FROM security.visits`,
		`UPDATE maintenance.ticket_updates SET text = 'x'`,
		`DELETE FROM maintenance.tickets`,
		`DELETE FROM maintenance.assets`,
		`DELETE FROM platform.tenants`,
		`ALTER TABLE platform.tenants DISABLE ROW LEVEL SECURITY`,
		`CREATE TABLE platform.x (id int)`,
	} {
		if _, err := api.Exec(ctx, sql); err == nil || !strings.Contains(err.Error(), "42501") {
			t.Errorf("%s: got %v, want a permission error", sql, err)
		}
	}
}

// TestEveryTableIsProtected fails when a migration adds a table without row security.
func TestEveryTableIsProtected(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	rows, err := e.owner.Query(t.Context(), `SELECT n.nspname || '.' || c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind IN ('r', 'p') AND NOT c.relrowsecurity
		AND n.nspname NOT IN ('pg_catalog', 'information_schema', 'public') ORDER BY 1`)
	must(t, err)
	open, err := pgx.CollectRows(rows, pgx.RowTo[string])
	must(t, err)
	// The registry is the same for everyone and holds nothing about any customer.
	if got := strings.Join(open, " "); got != "iam.permissions iam.role_permissions iam.roles" {
		t.Errorf("tables without row security: %s", got)
	}
}
