package tests

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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
		'resident', 'property', 'documents', 'organization', 'communications', 'security', 'maintenance', 'finance', 'club', 'procurement', 'hr', 'reporting', 'amenity', 'poll', 'community')`).Scan(&left))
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

	mine := e.society(a, "one")
	unit := e.unit(a, mine, "A-1")
	file := scalar[uuid.UUID](e, `INSERT INTO documents.files (tenant_id, society_id, storage_key, file_name, content_type, size_bytes, sha256, uploaded_by)
		VALUES ($1, $2, 'x', 'x.pdf', 'application/pdf', 1, sha256(''), $3) RETURNING id`, a, mine, p.ID)
	money := e.books(a, mine, unit, file, p)
	part := scalar[uuid.UUID](e, `INSERT INTO maintenance.spare_parts (tenant_id, society_id, name, unit) VALUES ($1, $2, 'Washer', 'pieces') RETURNING id`, a, mine)
	e.purchasingRecords(a, mine, money, part, file, p)
	e.staffRecords(a, mine, file, p)
	e.customerRecords(a, mine, p)
	e.exec(`INSERT INTO organization.letter_templates (tenant_id, society_id, kind, title, body, created_by) VALUES ($1, $2, 'other', 'Letter', 'Hello', $3)`, a, mine, p.ID)
	e.exec(`INSERT INTO organization.letters (tenant_id, society_id, template_id, unit_id, kind, title, name, status, requested_by, decided_by, decided_at, number, body, issued_on, check_code)
		SELECT tenant_id, society_id, id, $1, kind, title, 'Rita', 'issued', $2, $2, now(), 1, 'Hello', '2026-01-10', 'code' FROM organization.letter_templates`, unit, p.ID)
	e.exec(`INSERT INTO organization.handovers (tenant_id, society_id, office, from_user, to_user, created_by) VALUES ($1, $2, 'Secretary', $3, $4, $3)`, a, mine, p.ID, e.person("next").ID)
	e.exec(`UPDATE finance.journals SET narration = 'Final', status = 'posted', number = 1, posted_by = created_by, posted_at = now()`)
	e.exec(`INSERT INTO finance.periods (tenant_id, society_id, book_id, fiscal_year_id, starts_on, ends_on, status, closed_by, closed_at)
		SELECT tenant_id, society_id, book_id, id, '2026-02-01', '2026-02-28', 'closed', $1, now() FROM finance.fiscal_years`, p.ID)
	for narration, d := range map[string]struct {
		on     string
		credit int
	}{"Lopsided": {"2026-01-10", 99}, "Early": {"2020-01-10", 100}, "Closed": {"2026-02-10", 100}} {
		id := scalar[uuid.UUID](e, `INSERT INTO finance.journals (tenant_id, society_id, book_id, posted_on, source_type, narration, created_by)
			VALUES ($1, $2, $3, $4::text::date, 'manual', $5, $6) RETURNING id`, a, mine, money["{bookId}"], d.on, narration, p.ID)
		e.exec(`INSERT INTO finance.journal_lines (tenant_id, society_id, book_id, journal_id, position, account_id, debit_minor, credit_minor)
			VALUES ($1, $2, $3, $4, 1, $5, 100, 0), ($1, $2, $3, $4, 2, $5, 0, $6)`, a, mine, money["{bookId}"], id, money["{accountId}"], d.credit)
	}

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
		{"entry that does not balance", `UPDATE finance.journals SET status = 'posted', number = 1, posted_by = created_by, posted_at = now() WHERE narration = 'Lopsided'`, nil},
		{"entry in a month without books", `UPDATE finance.journals SET status = 'posted', number = 1, posted_by = created_by, posted_at = now() WHERE narration = 'Early'`, nil},
		{"entry in a closed month", `UPDATE finance.journals SET status = 'posted', number = 1, posted_by = created_by, posted_at = now() WHERE narration = 'Closed'`, nil},
		{"entry that starts out as posted", `INSERT INTO finance.journals (tenant_id, society_id, book_id, posted_on, source_type, narration, created_by, status, number, period_id, posted_by, posted_at)
			SELECT tenant_id, society_id, book_id, posted_on, 'manual', 'x', created_by, 'posted', 99, period_id, created_by, now() FROM finance.journals WHERE narration = 'Final'`, nil},
		{"change of a posted entry by the owner", `UPDATE finance.journals SET narration = 'x' WHERE narration = 'Final'`, nil},
		{"removal of a posted entry by the owner", `DELETE FROM finance.journals WHERE narration = 'Final'`, nil},
		{"change of a posted line by the owner", `UPDATE finance.journal_lines SET debit_minor = 1 WHERE debit_minor > 0`, nil},
		{"removal of posted lines by the owner", `DELETE FROM finance.journal_lines`, nil},
		{"emptying the ledger by the owner", `TRUNCATE finance.journal_lines CASCADE`, nil},
		{"line with a debit and a credit", `INSERT INTO finance.journal_lines (tenant_id, society_id, book_id, journal_id, position, account_id, debit_minor, credit_minor)
			SELECT tenant_id, society_id, book_id, journal_id, 9, account_id, 5, 5 FROM finance.journal_lines l JOIN finance.journals j USING (tenant_id, society_id, book_id) WHERE j.narration = 'Lopsided'`, nil},
		{"payment used for more than it is", `INSERT INTO finance.allocations (tenant_id, society_id, book_id, payment_id, invoice_id, journal_id, amount_minor)
			SELECT p.tenant_id, p.society_id, p.book_id, p.id, i.id, j.id, p.amount_minor - p.allocated_minor + 1 FROM finance.payments p, finance.invoices i, finance.journals j WHERE j.narration = 'Final'`, nil},
		{"change of an allocation", `UPDATE finance.allocations SET amount_minor = 1`, nil},
		{"change of the amount of a payment", `UPDATE finance.payments SET amount_minor = 900`, nil},
		{"change of the total of a bill", `UPDATE finance.invoices SET total_minor = 900`, nil},
		{"change of the lines of a bill", `UPDATE finance.invoice_lines SET amount_minor = 900`, nil},
		{"removal of a sent bill", `DELETE FROM finance.invoices`, nil},
		{"approval of one's own correction", `UPDATE finance.corrections SET status = 'approved', decided_by = requested_by, decided_at = now()`, nil},
		{"payment to a vendor above the bill", `INSERT INTO procurement.vendor_payments (tenant_id, society_id, book_id, invoice_id, paid_on, amount_minor, method, money_account_id, created_by)
			SELECT tenant_id, society_id, book_id, id, '2026-01-07', 1, 'cash', $1, created_by FROM procurement.vendor_invoices`, []any{money["{moneyAccountId}"]}},
		{"change of a payment to a vendor", `UPDATE procurement.vendor_payments SET amount_minor = 1`, nil},
		{"change of the price of an order", `UPDATE procurement.purchase_orders SET total_minor = 5`, nil},
		{"change of the account a vendor is paid to", `UPDATE procurement.vendor_bank_details SET ending = '9999'`, nil},
		{"more received than ordered", `UPDATE procurement.purchase_order_items SET received = quantity + 1`, nil},
		{"change of a contract", `UPDATE procurement.contracts SET value_minor = 5`, nil},
		{"removal of a bill of a vendor", `DELETE FROM procurement.vendor_invoices`, nil},
		{"change of an attendance entry", `UPDATE hr.attendance_events SET happened_at = now()`, nil},
		{"change of what somebody earned", `UPDATE hr.pay_rates SET monthly_minor = 5`, nil},
		{"two shifts at the same time", `INSERT INTO hr.shifts (tenant_id, society_id, employee_id, starts_at, ends_at, created_by)
			SELECT tenant_id, society_id, employee_id, starts_at + interval '1 hour', ends_at, created_by FROM hr.shifts`, nil},
		{"leave twice on a day", `INSERT INTO hr.leave_requests (tenant_id, society_id, employee_id, leave_type_id, first_day, last_day, days, created_by)
			SELECT tenant_id, society_id, employee_id, leave_type_id, last_day, last_day, 1, created_by FROM hr.leave_requests`, nil},
		{"platform role inside a tenant", `INSERT INTO iam.role_assignments (user_id, role_id, scope_type, tenant_id) SELECT $1, id, 'platform', $2 FROM iam.roles LIMIT 1`, []any{p.ID, a}},
		{"tenant role without a tenant", `INSERT INTO iam.role_assignments (user_id, role_id, scope_type) SELECT $1, id, 'tenant' FROM iam.roles LIMIT 1`, []any{p.ID}},
		{"self-granted role", `INSERT INTO iam.role_assignments (user_id, role_id, scope_type, granted_by) SELECT $1, id, 'platform', $1 FROM iam.roles LIMIT 1`, []any{p.ID}},
		{"change of an invoice to a customer", `UPDATE platform.subscription_invoices SET plan_name = 'y'`, nil},
		{"removal of an invoice to a customer", `DELETE FROM platform.subscription_invoices`, nil},
		{"change of a line of an invoice to a customer", `UPDATE platform.subscription_invoice_lines SET amount_minor = 1`, nil},
		{"line that asks for more than its units cost", `INSERT INTO platform.subscription_invoice_lines SELECT invoice_id, tenant_id, customer_id, $1, society_name, counted_on, units,
			unit_minor, minimum_minor, billed_minor, monthly_minor, months, days, of_days, amount_minor + 1 FROM platform.subscription_invoice_lines`, []any{mine}},
		{"change of a count that was billed", `UPDATE platform.usage_counters SET units = 11`, nil},
		{"change of a transfer of a customer", `UPDATE platform.subscription_payments SET amount_minor = 9`, nil},
		{"change of a price", `UPDATE platform.plan_prices SET unit_minor = 1`, nil},
		{"approval of one's own support request", `UPDATE platform.support_access SET status = 'approved', decided_by = requested_by, decided_at = now(), expires_at = now()`, nil},
		{"support for longer than was agreed", `UPDATE platform.support_access SET status = 'approved', decided_by = $1, decided_at = now(), expires_at = now() + interval '2 hours'`, []any{e.person("other").ID}},
		{"approval of one's own request to let somebody in", `UPDATE platform.account_recoveries SET status = 'approved', decided_by = requested_by, decided_at = now()`, nil},
		{"another administrator than was asked for", `UPDATE platform.account_recoveries SET admin_email = 'z@y'`, nil},
		{"change of what is known about a copy of the audit trail", `INSERT INTO audit.copies (day, object_key, events, sha256, locked_until) VALUES ('2026-01-01', 'x', 1, sha256('x'), now());
			UPDATE audit.copies SET events = 0`, nil},
		{"change of an issued letter", `UPDATE organization.letters SET body = 'x'`, nil},
		{"two letters with one number", `INSERT INTO organization.letters (tenant_id, society_id, template_id, unit_id, kind, title, name, status, requested_by, decided_by, decided_at, number, body, issued_on, check_code)
			SELECT tenant_id, society_id, template_id, unit_id, kind, title, name, status, requested_by, decided_by, decided_at, number, body, issued_on, 'x' FROM organization.letters`, nil},
		{"handing over to oneself", `UPDATE organization.handovers SET to_user = from_user`, nil},
		{"reseller below itself", `UPDATE platform.tenants SET reseller_id = id`, nil},
		{"same email in another case", `INSERT INTO identity.users (display_name, primary_email) VALUES ('x', 'RITA@example.com')`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := e.owner.Exec(t.Context(), tc.sql, tc.args...)
			var refused *pgconn.PgError
			// Class 23 is for broken rules, and the triggers that keep records use it too.
			if !errors.As(err, &refused) || !strings.HasPrefix(refused.Code, "23") {
				t.Errorf("the database did not refuse it: %v", err)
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
		`UPDATE finance.journal_lines SET debit_minor = 1`,
		`DELETE FROM finance.journals`,
		`DELETE FROM finance.payments`,
		`DELETE FROM finance.allocations`,
		`UPDATE finance.fiscal_years SET name = 'x'`,
		`DELETE FROM procurement.vendors`,
		`UPDATE procurement.vendor_payments SET amount_minor = 1`,
		`UPDATE hr.attendance_events SET kind = 'out'`,
		`DELETE FROM organization.letters`,
		`UPDATE organization.letters SET name = 'x'`,
		`DELETE FROM organization.handovers`,
		`DELETE FROM hr.employees`,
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
	if got := strings.Join(open, " "); got != "iam.permissions platform.modules" {
		t.Errorf("tables without row security: %s", got)
	}
}
