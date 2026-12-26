package tests

import (
	"context"
	"io/fs"
	"net/url"
	"strings"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/installation"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/schema"
	"github.com/pradiptac/socman/backend/internal/subscription"
	"github.com/pradiptac/socman/backend/migrations"
)

// TestInstallationOfItsOwn checks that a customer with an installation of their own is not billed there, and
// has the parts that were agreed.
func TestInstallationOfItsOwn(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	// Only the login that owns the schema can say what an installation is.
	owner, err := database.Open(t.Context(), databaseURL(e.owner.Config().ConnConfig.Database, url.UserPassword(ownerLogin, secret)))
	must(t, err)
	t.Cleanup(owner.Close)
	dedicate := func(modules ...string) error {
		return owner.SystemTx(t.Context(), func(q *dbgen.Queries) error { return installation.Dedicate(t.Context(), q, modules) })
	}
	if err := dedicate("clubs"); err == nil {
		t.Error("clubs without accounts are accepted")
	}
	if err := dedicate("nonsense"); err == nil {
		t.Error("a part that does not exist is accepted")
	}
	must(t, dedicate("gate", "maintenance"))

	tenant := e.tenant("acme")
	lake := e.society(tenant, "lake")
	e.unit(tenant, lake, "A-1")
	boss := e.signIn(e.tenantPerson("tara", tenant, "tenant_admin"))
	boss.enter("tenant", &tenant, nil).want(200)
	path := "/tenants/" + tenant.String() + "/subscription"
	got := data[subscription.Subscription](boss.do("GET", path, nil).want(200))
	access := map[string]string{}
	for _, p := range got.Parts {
		access[p.Code] = p.Access
	}
	if got.Status != "included" || got.MayChoose || access["gate"] != "full" || access["maintenance"] != "full" || access["accounts"] != "none" {
		t.Errorf("the account has %+v", got)
	}
	boss.do("PUT", path, object{"plan_id": uuid.New(), "term": "monthly", "version": got.Version}).wantCode(409, "NOT_BILLED_HERE")
	e.newDay()
	e.later("90 days")
	if got := data[subscription.Subscription](boss.do("GET", path, nil).want(200)); got.Status != "included" {
		t.Errorf("after 90 days it is %s", got.Status)
	}
	if n := scalar[int](e, `SELECT count(*) FROM platform.usage_counters WHERE units = 1`); n < 1 {
		t.Error("what it uses is not counted")
	}
	must(t, dedicate("gate", "accounts"))
	if n := scalar[int](e, `SELECT count(*) FROM platform.subscription_entitlements WHERE module IN ('core', 'gate', 'accounts')`); n != 3 {
		t.Errorf("after the change it has %d of its three parts", n)
	}

	shared := newEnv(t)
	shared.tenant("acme")
	if err := shared.db.SystemTx(t.Context(), func(q *dbgen.Queries) error { return installation.Dedicate(t.Context(), q, nil) }); err == nil || !strings.Contains(err.Error(), "accounts here already") {
		t.Error("an installation with customers becomes that of one")
	}
}

// TestUpgradeKeepsWhatIsThere takes an installation with records from the release before to this one.
func TestUpgradeKeepsWhatIsThere(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	name := "cos_up_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	must(t, adminExec(ctx, "CREATE DATABASE "+name+" OWNER "+ownerLogin))
	t.Cleanup(func() { _ = adminExec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)") })
	login := databaseURL(name, url.UserPassword(ownerLogin, secret))
	m, err := schema.Open(login)
	must(t, err)
	defer func() { _, _ = m.Close() }()
	must(t, m.Migrate(18))

	owner, err := pgxpool.New(ctx, databaseURL(name, nil))
	must(t, err)
	defer owner.Close()
	e := &env{t: t, owner: owner}
	tenant := e.tenant("acme")
	lake := e.society(tenant, "lake")
	e.unit(tenant, lake, "A-1")
	e.exec(`INSERT INTO audit.audit_events (tenant_id, action, resource_type, outcome) VALUES ($1, 'a', 'r', 'success')`, tenant)

	must(t, schema.Up(login))
	must(t, schema.Up(login)) // A second time changes nothing.
	latest, err := schema.Latest()
	must(t, err)
	files, err := fs.Glob(migrations.FS, "*.up.sql")
	must(t, err)
	if version, dirty, err := m.Version(); err != nil && err != migrate.ErrNilVersion || dirty || int(version) != latest || latest != len(files) { //nolint:gosec,errorlint // Small, and never wrapped.
		t.Errorf("it is at %d, want %d of %d: %v", version, latest, len(files), err)
	}
	if n := scalar[int](e, `SELECT (SELECT count(*) FROM property.units) + (SELECT count(*) FROM audit.audit_events)`); n != 2 {
		t.Errorf("%d of 2 records are left", n)
	}
	// Nothing stops on the day of the upgrade: whoever was there starts with a trial of everything.
	if status, parts := scalar[string](e, `SELECT status FROM platform.subscriptions`), scalar[int](e, `SELECT count(*) FROM platform.subscription_entitlements WHERE access = 'full'`); status != "trial" || parts != 9 {
		t.Errorf("the account is %s with %d parts", status, parts)
	}
}
