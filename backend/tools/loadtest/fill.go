package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/finance"
	"github.com/pradiptac/socman/backend/internal/identity"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
)

// fill builds one society through the services, so that its records are what real use leaves behind. All
// others are copies of it with identifiers of their own.
func fill(ctx context.Context, admin *pgxpool.Pool, o options) error {
	db, err := database.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()
	began := time.Now()
	if err := original(ctx, db, admin, o); err != nil {
		return fmt.Errorf("first society: %w", err)
	}
	fmt.Printf("first society after %s\n", time.Since(began).Round(time.Second))
	if err := copies(ctx, admin, o.societies); err != nil {
		return fmt.Errorf("copies: %w", err)
	}
	if _, err := admin.Exec(ctx, "VACUUM ANALYZE"); err != nil {
		return err
	}
	var size string
	var units, bills, visits, entries int
	err = admin.QueryRow(ctx, `SELECT pg_size_pretty(pg_database_size(current_database())), (SELECT count(*) FROM property.units),
		(SELECT count(*) FROM finance.invoices), (SELECT count(*) FROM security.visits), (SELECT count(*) FROM finance.journal_lines)`).
		Scan(&size, &units, &bills, &visits, &entries)
	fmt.Printf("%d societies, %d units, %d bills, %d visits, %d ledger lines, %s, %s\n", o.societies, units, bills, visits, entries, size,
		time.Since(began).Round(time.Second))
	return err
}

func date(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }

func ptr[T any](v T) *T { return &v }

type team struct {
	email, name, role string
	atGate            bool
}

var staff = []team{
	{"admin@s000.example.com", "Load Admin", "society_admin", false},
	{"treasurer@s000.example.com", "Load Treasurer", "treasurer", false},
	{"accountant@s000.example.com", "Load Accountant", "accountant", false},
	{"maintenance@s000.example.com", "Load Maintenance", "maintenance_manager", false},
	{"guard@s000.example.com", "Load Guard", "gate_guard", true},
}

func original(ctx context.Context, db *database.DB, admin *pgxpool.Pool, o options) error {
	hasher, err := secure.NewHasher(secure.DefaultParams)
	if err != nil {
		return err
	}
	box, err := secure.NewBox(make([]byte, 32))
	if err != nil {
		return err
	}
	members := authorization.NewService(db, identity.NewService(db, hasher, box, &url.URL{Scheme: "http", Host: "localhost"}))
	var tenant, society, gate uuid.UUID
	units := map[string]uuid.UUID{}
	err = db.SystemTx(ctx, func(q *dbgen.Queries) error {
		root, err := members.GrantPlatformRole(ctx, q, "platform@load.example.com", "Load Platform", "platform_super_admin")
		if err != nil {
			return err
		}
		t, err := q.CreateTenant(ctx, dbgen.CreateTenantParams{Code: "load-000", Name: "Load 000", TenantType: "direct_customer", Timezone: "Asia/Kolkata", DefaultCurrency: "INR"})
		if err != nil {
			return err
		}
		tenant = t.ID
		if _, err := q.SetTenantStatus(ctx, dbgen.SetTenantStatusParams{Status: "active", ID: t.ID, FromStatuses: []string{"provisioning"}}); err != nil {
			return err
		}
		s, err := q.CreateSociety(ctx, dbgen.CreateSocietyParams{TenantID: tenant, Code: "load-000", Name: "Load 000", JurisdictionCode: "IN-KA", Timezone: "Asia/Kolkata", Currency: "INR"})
		if err != nil {
			return err
		}
		society = s.ID
		if gate, err = q.CreateGate(ctx, dbgen.CreateGateParams{TenantID: tenant, SocietyID: society, Name: "Main gate"}); err != nil {
			return err
		}
		for _, w := range staff {
			in := authorization.NewMember{Email: w.email, DisplayName: w.name, Roles: []string{w.role}}
			if w.atGate {
				in.GateID = &gate
			}
			if _, err := members.AddMemberTx(ctx, q, root, tenant, society, in); err != nil {
				return err
			}
		}
		lead, err := q.GetUserByEmail(ctx, staff[0].email)
		if err != nil {
			return err
		}
		from := date(time.Now().AddDate(-3, 0, 0))
		var building uuid.UUID
		for i := range o.units {
			tower := string(rune('A' + i/50))
			if i%50 == 0 {
				b, err := q.CreateBuilding(ctx, dbgen.CreateBuildingParams{TenantID: tenant, SocietyID: society, Code: tower, Name: "Tower " + tower})
				if err != nil {
					return err
				}
				building = b.ID
			}
			code := fmt.Sprintf("%s-%d%02d", tower, i%50/5+1, i%5+1)
			unit, err := q.CreateUnit(ctx, dbgen.CreateUnitParams{TenantID: tenant, SocietyID: society, BuildingID: building, Code: code, UnitType: "apartment", AreaSqM: ptr(82.5)})
			if err != nil {
				return err
			}
			units[code] = unit
			home, err := q.CreateOccupancy(ctx, dbgen.CreateOccupancyParams{TenantID: tenant, SocietyID: society, UnitID: unit, OccupancyType: "owner_occupied", ValidFrom: from, CreatedBy: lead.ID})
			if err != nil {
				return err
			}
			for n, relationship := range []string{"primary", "spouse"} {
				name := fmt.Sprintf("Person %d%s", i+1, []string{"", " Junior"}[n])
				email := ptr(fmt.Sprintf("resident%d@s000.example.com", i+1))
				if n > 0 {
					email = nil
				}
				r, err := q.CreateResident(ctx, dbgen.CreateResidentParams{TenantID: tenant, SocietyID: society, Kind: "person", DisplayName: name, Email: email, Phone: ptr("+91 98000 00000"), CreatedBy: &lead.ID})
				if err != nil {
					return err
				}
				if _, err := q.CreateHouseholdMember(ctx, dbgen.CreateHouseholdMemberParams{
					TenantID: tenant, SocietyID: society, OccupancyID: home.ID, ResidentID: r.ID, Relationship: relationship, ValidFrom: from, CreatedBy: lead.ID,
				}); err != nil {
					return err
				}
				if n > 0 {
					continue
				}
				if _, err := members.AddMemberTx(ctx, q, root, tenant, society, authorization.NewMember{Email: *email, DisplayName: name}); err != nil {
					return err
				}
				u, err := q.GetUserByEmail(ctx, *email)
				if err != nil {
					return err
				}
				if err := q.SetResidentLogin(ctx, dbgen.SetResidentLoginParams{UserID: &u.ID, ID: r.ID}); err != nil {
					return err
				}
				own, err := q.CreateOwnership(ctx, dbgen.CreateOwnershipParams{TenantID: tenant, SocietyID: society, UnitID: unit, ResidentID: r.ID, ShareBasisPoints: ptr(int32(10000)), ValidFrom: from, CreatedBy: lead.ID})
				if err != nil {
					return err
				}
				if _, err := q.SetOwnershipVerification(ctx, dbgen.SetOwnershipVerificationParams{Status: "verified", ID: own, FromStatuses: []string{"pending"}}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := money(ctx, db, tenant, society, units, o.months); err != nil {
		return fmt.Errorf("money: %w", err)
	}
	for what, sql := range life {
		if _, err := admin.Exec(ctx, sql, society); err != nil {
			return fmt.Errorf("%s: %w", what, err)
		}
	}
	return nil
}

// money bills every unit each month. Most pay, some late, some not at all.
func money(ctx context.Context, db *database.DB, tenant, society uuid.UUID, units map[string]uuid.UUID, months int) error {
	as := func(email string) (p *authorization.Principal, err error) {
		err = db.SystemTx(ctx, func(q *dbgen.Queries) error {
			u, err := q.GetUserByEmail(ctx, email)
			if err != nil {
				return err
			}
			p = &authorization.Principal{UserID: u.ID, DisplayName: u.DisplayName, Context: authorization.ContextSociety, TenantID: tenant, SocietyID: society, MFAEnrolled: true, MFAVerifiedAt: ptr(time.Now())}
			return authorization.LoadGrants(ctx, q, p)
		})
		return p, err
	}
	treasurer, err := as(staff[1].email)
	if err != nil {
		return err
	}
	accountant, err := as(staff[2].email)
	if err != nil {
		return err
	}
	books, bills := accounting.NewService(db), finance.NewService(db, nil)
	now := time.Now().UTC()
	this := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	first := this.AddDate(0, 1-months, 0)
	year := time.Date(first.Year(), time.April, 1, 0, 0, 0, 0, time.UTC)
	if first.Before(year) {
		year = year.AddDate(-1, 0, 0)
	}
	book, err := books.OpenBook(ctx, treasurer, society, accounting.NewBook{LegalEntity: accounting.LegalEntity{Name: "Load Association"}, YearStartsOn: date(year)})
	if err != nil {
		return err
	}
	for next := year.AddDate(1, 0, 0); !next.After(now.AddDate(0, 2, 0)); next = next.AddDate(1, 0, 0) {
		if err := books.AddYear(ctx, treasurer, book); err != nil {
			return err
		}
	}
	bank, err := books.AddMoneyAccount(ctx, accountant, book, accounting.NewMoneyAccount{Name: "City Bank", Kind: "bank", BankName: ptr("City Bank"), Ending: ptr("4321")})
	if err != nil {
		return err
	}
	chart, err := books.Accounts(ctx, accountant, book)
	if err != nil {
		return err
	}
	for _, a := range chart {
		if a.Name != "Maintenance charges" {
			continue
		}
		for name, amount := range map[string]int64{"Maintenance": 288_600, "Water": 25_000} {
			if _, err := bills.AddCharge(ctx, accountant, book, finance.NewCharge{Name: name, AccountID: a.ID, Method: "per_unit", AmountMinor: ptr(amount), FirstMonth: date(first)}, ""); err != nil {
				return err
			}
		}
	}
	// The last month is left for the test to bill.
	for month := range months - 1 {
		start := first.AddDate(0, month, 0)
		run, err := bills.PrepareRun(ctx, accountant, book, finance.NewRun{Month: date(start), IssueOn: date(start)}, "")
		if err != nil {
			return err
		}
		if err := bills.SubmitRun(ctx, accountant, run); err != nil {
			return err
		}
		if err := bills.ApproveRun(ctx, treasurer, run); err != nil {
			return err
		}
		n := 0
		for code, unit := range units {
			if n++; (n+month)%12 == 0 {
				continue
			}
			if _, err := bills.RecordPayment(ctx, accountant, book, finance.NewPayment{
				UnitID: unit, Payer: "Owner of " + code, MoneyAccountID: bank, Method: "transfer", Reference: ptr(fmt.Sprintf("NEFT %d%s", month, code)),
				ReceivedOn: date(start.AddDate(0, 0, 3+n%20)), AmountMinor: 313_600,
			}, ""); err != nil {
				return err
			}
		}
	}
	return nil
}

// life is what 60 days leave behind. It goes in directly, because the services only record what happens now.
var life = map[string]string{
	"visits": `WITH s AS (SELECT id, tenant_id FROM platform.societies WHERE id = $1),
	 g AS (SELECT id FROM security.gates WHERE society_id = $1),
	 guard AS (SELECT u.id FROM identity.users u WHERE primary_email = 'guard@s000.example.com'),
	 u AS (SELECT o.unit_id, o.valid_from, row_number() OVER () AS n, count(*) OVER () AS all_units FROM property.occupancies o WHERE society_id = $1),
	 v AS (INSERT INTO security.visits (tenant_id, society_id, kind, unit_id, household_since, visitor_name, purpose, party_size, status, answer_by, answered_at, answered_by,
	   entered_at, entry_gate_id, left_at, exit_gate_id, created_by, created_at)
	  SELECT s.tenant_id, s.id, 'walk_in', u.unit_id, u.valid_from, 'Visitor ' || i, CASE i % 3 WHEN 0 THEN 'guest' ELSE 'delivery' END, 1, 'left',
	   t.at + interval '3 minutes', t.at + interval '1 minute', guard.id, t.at + interval '2 minutes', g.id, t.at + interval '40 minutes', g.id, guard.id, t.at
	  FROM s, g, guard, generate_series(1, 6000) i JOIN u ON u.n = i % u.all_units + 1, LATERAL (SELECT now() - interval '1 day' - i * interval '14 minutes' AS at) t
	  RETURNING id, tenant_id, society_id, entry_gate_id, created_by, created_at, entered_at, left_at)
	 INSERT INTO security.gate_events (tenant_id, society_id, visit_id, gate_id, kind, actor_id, occurred_at, received_at)
	 SELECT v.tenant_id, v.society_id, v.id, v.entry_gate_id, e.kind, v.created_by, e.at, e.at
	 FROM v, LATERAL (VALUES ('asked', v.created_at), ('entered', v.entered_at), ('left', v.left_at)) e(kind, at)`,
	"messages": `INSERT INTO communications.notifications (tenant_id, society_id, user_id, event_id, topic, title, path, subject_type, subject_id, created_at, read_at)
	 SELECT m.tenant_id, m.society_id, m.user_id, gen_random_uuid(), 'notices', 'New notice ' || i, '/notices', 'notice', gen_random_uuid(), t.at, CASE WHEN i > 3 THEN t.at + interval '1 hour' END
	 FROM iam.memberships m, generate_series(1, 30) i, LATERAL (SELECT now() - i * interval '2 days' AS at) t WHERE m.society_id = $1`,
	"audit": `INSERT INTO audit.audit_events (tenant_id, society_id, actor_user_id, action, resource_type, resource_id, outcome, metadata, occurred_at)
	 SELECT s.tenant_id, s.id, (SELECT id FROM identity.users WHERE primary_email = 'admin@s000.example.com'), 'visitor.pass.create', 'visitor_pass', gen_random_uuid(), 'success', '{}',
	  now() - i * interval '20 minutes' FROM platform.societies s, generate_series(1, 5000) i WHERE s.id = $1`,
	"kinds of work": `INSERT INTO maintenance.categories (tenant_id, society_id, name) SELECT tenant_id, id, unnest('{Water,Power,Lifts,Cleaning}'::text[]) FROM platform.societies WHERE id = $1`,
	// Every person may sign in, and everybody in the office has a second step.
	"accounts": `UPDATE identity.users SET status = 'active' WHERE $1::uuid IS NOT NULL`,
	"second step": `INSERT INTO identity.mfa_factors (user_id, secret_ciphertext, confirmed_at)
	 SELECT id, '\x00', now() FROM identity.users WHERE primary_email !~ '^resident' AND $1::uuid IS NOT NULL`,
	"tasks":        `UPDATE integrations.outbox_events SET published_at = now(), processed_at = now() WHERE $1::uuid IS NOT NULL`,
	"subscription": `UPDATE platform.subscriptions SET trial_ends_on = current_date + 30 WHERE $1::uuid IS NOT NULL`,
}

// ours lists the tables to copy, and for each column how: identifiers change, what is unique changes, the rest stays.
const ours = `
SELECT format('INSERT INTO %1$s (%2$s) SELECT %3$s FROM %1$s t%4$s', c.oid::regclass,
  string_agg(quote_ident(a.attname), ', ' ORDER BY a.attnum),
  string_agg(CASE
    WHEN a.attname IN ('role_id', 'plan_id', 'price_id', 'next_plan_id') THEN quote_ident(a.attname)
    WHEN a.atttypid = 'uuid'::regtype THEN format('md5(t.%I::text || $1::int)::uuid', a.attname)
    WHEN a.attname IN ('primary_email', 'email') THEN format('replace(t.%I, ''@s000.'', ''@s'' || lpad($1::int::text, 3, ''0'') || ''.'')', a.attname)
    WHEN c.oid::regclass::text IN ('platform.tenants', 'platform.societies') AND a.attname IN ('code', 'name') THEN format('replace(t.%I, ''000'', lpad($1::int::text, 3, ''0''))', a.attname)
    ELSE 't.' || quote_ident(a.attname) END, ', ' ORDER BY a.attnum),
  CASE c.oid::regclass::text
    WHEN 'platform.tenants' THEN ' WHERE code = ''load-000'''
    WHEN 'identity.users' THEN ' WHERE primary_email LIKE ''%@s000.%'''
    WHEN 'identity.mfa_factors' THEN ' WHERE user_id IN (SELECT id FROM identity.users WHERE primary_email LIKE ''%@s000.%'')'
    ELSE ' WHERE tenant_id = (SELECT id FROM platform.tenants WHERE code = ''load-000'')' END)
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped AND a.attgenerated = ''
WHERE c.relkind = 'r' AND c.oid::regclass::text NOT IN ('integrations.outbox_events', 'integrations.idempotency_keys')
  AND (c.oid::regclass::text IN ('platform.tenants', 'identity.users', 'identity.mfa_factors')
    OR n.nspname NOT IN ('pg_catalog', 'information_schema') AND EXISTS (SELECT 1 FROM pg_attribute t WHERE t.attrelid = c.oid AND t.attname = 'tenant_id'))
GROUP BY c.oid`

func copies(ctx context.Context, admin *pgxpool.Pool, societies int) error {
	rows, err := admin.Query(ctx, ours)
	if err != nil {
		return err
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(4)
	for n := 1; n < societies; n++ {
		g.Go(func() error {
			return pgx.BeginFunc(ctx, admin, func(tx pgx.Tx) error {
				// The rules of the tables were already kept by the original.
				if _, err := tx.Exec(ctx, "SET LOCAL session_replication_role = replica; SET LOCAL synchronous_commit = off"); err != nil {
					return err
				}
				for _, sql := range tables {
					if _, err := tx.Exec(ctx, sql, n); err != nil {
						return fmt.Errorf("%s: %w", strings.SplitN(sql, "(", 2)[0], err)
					}
				}
				return nil
			})
		})
	}
	return g.Wait()
}
