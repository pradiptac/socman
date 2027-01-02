// Package tests runs the API against a real PostgreSQL. Every response is checked against the OpenAPI
// document on the way.
//
// Set TEST_DATABASE_URL to a superuser login. Without it these tests are skipped.
package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alexedwards/argon2id"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pb33f/libopenapi"
	validator "github.com/pb33f/libopenapi-validator"
	"github.com/pquerna/otp/totp"

	"github.com/pradiptac/socman/backend/api"
	"github.com/pradiptac/socman/backend/internal/platform/config"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/mail"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/schema"
	"github.com/pradiptac/socman/backend/internal/server"
)

const (
	password = "a perfectly good password"
	apiLogin = "communityos_test_api"
	secret   = "test-only"
	// Runs the migrations. Like the production owner, it is no superuser and may not create roles.
	ownerLogin = "communityos_test_owner"
)

var (
	adminURL   = os.Getenv("TEST_DATABASE_URL")
	templateDB = fmt.Sprintf("cos_template_%d", os.Getpid())
	contract   validator.Validator
	hasher     *secure.Hasher
	hashed     string
	// The storage of docker-compose.yml. Only the tests about files reach it.
	storageURL = &url.URL{Scheme: "http", Host: "localhost:7070"}
	storage    = config.Storage{
		Endpoint: storageURL, PublicEndpoint: storageURL, Region: "us-east-1", Bucket: "communityos",
		AccessKey: "local-storage", SecretKey: "local-storage-secret",
	}
)

func TestMain(m *testing.M) {
	if adminURL == "" {
		fmt.Println("skipping integration tests: TEST_DATABASE_URL is not set")
		if os.Getenv("CI") != "" {
			os.Exit(1)
		}
		return
	}
	os.Exit(func() int {
		drop, err := setup(context.Background())
		if err != nil {
			fmt.Fprintln(os.Stderr, "setup:", err)
			return 1
		}
		defer drop()
		return m.Run()
	}())
}

func setup(ctx context.Context) (func(), error) {
	doc, err := libopenapi.NewDocument(api.OpenAPI)
	if err != nil {
		return nil, err
	}
	var errs []error
	if contract, errs = validator.NewValidator(doc); len(errs) > 0 {
		return nil, errs[0]
	}
	if ok, problems := contract.ValidateDocument(); !ok {
		return nil, fmt.Errorf("openapi.yaml is invalid: %w", problems[0])
	}
	// Weak on purpose: these tests are about behaviour, and the real settings take a noticeable time.
	if hasher, err = secure.NewHasher(argon2id.Params{Memory: 64, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}); err != nil {
		return nil, err
	}
	if hashed, err = hasher.Hash(ctx, password); err != nil {
		return nil, err
	}
	for _, role := range []string{
		"communityos_app NOLOGIN",
		fmt.Sprintf("%s LOGIN PASSWORD '%s' IN ROLE communityos_app", apiLogin, secret),
		fmt.Sprintf("%s LOGIN PASSWORD '%s'", ownerLogin, secret),
	} {
		err := adminExec(ctx, "DO $$ BEGIN CREATE ROLE "+role+
			"; EXCEPTION WHEN duplicate_object OR unique_violation THEN NULL; END $$")
		if err != nil {
			return nil, err
		}
	}
	// These databases are thrown away, so nothing has to wait until the disk has it.
	if err := adminExec(ctx, "ALTER ROLE "+apiLogin+" SET synchronous_commit = off"); err != nil {
		return nil, err
	}
	if err := adminExec(ctx, "CREATE DATABASE "+templateDB+" OWNER "+ownerLogin); err != nil {
		return nil, err
	}
	drop := func() { _ = adminExec(ctx, "DROP DATABASE IF EXISTS "+templateDB+" WITH (FORCE)") }
	if err := schema.Up(databaseURL(templateDB, url.UserPassword(ownerLogin, secret))); err != nil {
		drop()
		return nil, err
	}
	return drop, nil
}

func adminExec(ctx context.Context, sql string) error {
	c, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close(ctx) }()
	_, err = c.Exec(ctx, sql)
	return err
}

func databaseURL(name string, user *url.Userinfo) string {
	u, err := url.Parse(adminURL)
	if err != nil {
		panic(err)
	}
	u.Path = "/" + name
	if user != nil {
		u.User = user
	}
	return u.String()
}

// env is one isolated installation: its own database, API and mailbox.
type env struct {
	t      *testing.T
	owner  *pgxpool.Pool // Bypasses row security, for fixtures and assertions.
	db     *database.DB  // Logs in the way production does.
	server *server.Server
	http   *httptest.Server
	mail   *mailbox
	runner *outbox.Runner
	jobs   server.Jobs
	log    *bytes.Buffer
}

func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvWith(t, func(*config.Config) {})
}

func newEnvWith(t *testing.T, change func(*config.Config)) *env {
	t.Helper()
	ctx := t.Context()
	name := "cos_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	must(t, adminExec(ctx, fmt.Sprintf("CREATE DATABASE %s TEMPLATE %s", name, templateDB)))
	t.Cleanup(func() { _ = adminExec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)") })

	owner, err := pgxpool.New(ctx, databaseURL(name, nil))
	must(t, err)
	t.Cleanup(owner.Close)
	db, err := database.Open(ctx, databaseURL(name, url.UserPassword(apiLogin, secret)))
	must(t, err)
	t.Cleanup(db.Close)

	public, _ := url.Parse("http://app.test")
	cfg := config.Config{
		Env: "test", PublicURL: public, EncryptionKey: bytes.Repeat([]byte{1}, 32), Storage: storage,
		SMSProvider: config.Simulator, WhatsAppProvider: config.Simulator, PushProvider: config.Simulator,
	}
	change(&cfg)
	buf := &bytes.Buffer{}
	log := slog.New(slog.NewTextHandler(&lockedWriter{w: buf}, nil))
	srv, err := server.New(cfg, db, hasher, log)
	must(t, err)
	handler, err := srv.Handler()
	must(t, err)
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	mb := &mailbox{}
	jobs, err := server.NewJobs(cfg, db, hasher, mb)
	must(t, err)
	runner := outbox.NewRunner(db, nil, jobs.Handlers, log)
	return &env{t: t, owner: owner, db: db, jobs: jobs, server: srv, http: ts, mail: mb, runner: runner, log: buf}
}

type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

type mailbox struct {
	mu       sync.Mutex
	messages []mail.Message
	fail     error
}

func (m *mailbox) Send(_ context.Context, msg mail.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return m.fail
	}
	m.messages = append(m.messages, msg)
	return nil
}

var linkPattern = regexp.MustCompile(`http://app\.test/set-password#token=(\S+)`)

// lastLink returns the token of the newest emailed link.
func (m *mailbox) lastLink(t *testing.T) string {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.messages) == 0 {
		t.Fatal("no email was sent")
	}
	found := linkPattern.FindStringSubmatch(m.messages[len(m.messages)-1].Text)
	if found == nil {
		t.Fatal("the email has no link")
	}
	return found[1]
}

// newest returns the subject and text of the newest email to an address, or nothing.
func (m *mailbox) newest(address string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, msg := range slices.Backward(m.messages) {
		if msg.To == address {
			return msg.Subject + "\n" + msg.Text
		}
	}
	return ""
}

// work handles every waiting event and what follows from it, as the worker would.
func (e *env) work() {
	e.t.Helper()
	for {
		rows, err := e.owner.Query(e.t.Context(), `SELECT id FROM integrations.outbox_events WHERE processed_at IS NULL AND available_at <= now() ORDER BY available_at, id`)
		must(e.t, err)
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		must(e.t, err)
		if len(ids) == 0 {
			return
		}
		for _, id := range ids {
			must(e.t, e.runner.Handle(e.t.Context(), id, false))
		}
	}
}

// Fixtures write directly to the database, so that a test depends only on the feature it is about.

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	_, err := e.owner.Exec(e.t.Context(), sql, args...)
	must(e.t, err)
}

func scalar[T any](e *env, sql string, args ...any) T {
	e.t.Helper()
	var v T
	must(e.t, e.owner.QueryRow(e.t.Context(), sql, args...).Scan(&v))
	return v
}

func (e *env) tenant(code string) uuid.UUID {
	e.t.Helper()
	return scalar[uuid.UUID](e, `INSERT INTO platform.tenants (code, name, tenant_type, status, timezone, default_currency)
		VALUES ($1, $1, 'management_company', 'active', 'Asia/Kolkata', 'INR') RETURNING id`, code)
}

func (e *env) society(tenant uuid.UUID, code string) uuid.UUID {
	e.t.Helper()
	return scalar[uuid.UUID](e, `INSERT INTO platform.societies (tenant_id, code, name, jurisdiction_code, timezone, currency)
		VALUES ($1, $2, $2, 'IN-KA', 'Asia/Kolkata', 'INR') RETURNING id`, tenant, code)
}

type person struct {
	ID    uuid.UUID
	Email string
}

func (e *env) person(name string) person {
	e.t.Helper()
	p := person{Email: name + "@example.com"}
	p.ID = scalar[uuid.UUID](e, `INSERT INTO identity.users (display_name, primary_email, status) VALUES ($1, $2, 'active') RETURNING id`, name, p.Email)
	e.exec(`INSERT INTO identity.credentials (user_id, credential_type, password_hash) VALUES ($1, 'password', $2)`, p.ID, hashed)
	return p
}

func (e *env) join(p person, tenant uuid.UUID, society *uuid.UUID) uuid.UUID {
	e.t.Helper()
	return scalar[uuid.UUID](e, `INSERT INTO iam.memberships (user_id, tenant_id, society_id) VALUES ($1, $2, $3) RETURNING id`, p.ID, tenant, society)
}

func (e *env) role(p person, role, scope string, tenant, society, scopeID *uuid.UUID) uuid.UUID {
	e.t.Helper()
	return scalar[uuid.UUID](e, `INSERT INTO iam.role_assignments (user_id, role_id, scope_type, tenant_id, society_id, scope_id)
		SELECT $1, id, $3, $4, $5, $6 FROM iam.roles WHERE code = $2 RETURNING id`, p.ID, role, scope, tenant, society, scopeID)
}

// societyPerson is a member of one society with the given roles there.
func (e *env) societyPerson(name string, tenant, society uuid.UUID, roles ...string) person {
	e.t.Helper()
	p := e.person(name)
	e.join(p, tenant, &society)
	for _, r := range roles {
		e.role(p, r, "society", &tenant, &society, nil)
	}
	return p
}

func (e *env) tenantPerson(name string, tenant uuid.UUID, roles ...string) person {
	e.t.Helper()
	p := e.person(name)
	e.join(p, tenant, nil)
	for _, r := range roles {
		e.role(p, r, "tenant", &tenant, nil, nil)
	}
	return p
}

func (e *env) platformPerson(name, role string) person {
	e.t.Helper()
	p := e.person(name)
	e.role(p, role, "platform", nil, nil, nil)
	return p
}

// resident puts someone on a society's register, with a login if user is given.
func (e *env) resident(tenant, society uuid.UUID, name string, user *person) uuid.UUID {
	e.t.Helper()
	var login *uuid.UUID
	if user != nil {
		login = &user.ID
	}
	return scalar[uuid.UUID](e, `INSERT INTO resident.residents (tenant_id, society_id, kind, display_name, email, phone, user_id)
		VALUES ($1, $2, 'person', $3, lower($3) || '@home.test', '+91 98 0000 0000', $4) RETURNING id`, tenant, society, name, login)
}

// unit adds a unit in the tower of a society.
func (e *env) unit(tenant, society uuid.UUID, code string) uuid.UUID {
	e.t.Helper()
	building := scalar[uuid.UUID](e, `INSERT INTO property.buildings (tenant_id, society_id, code, name) VALUES ($1, $2, 'T', 'Tower')
		ON CONFLICT (society_id, code) DO UPDATE SET name = 'Tower' RETURNING id`, tenant, society)
	return scalar[uuid.UUID](e, `INSERT INTO property.units (tenant_id, society_id, building_id, code, unit_type)
		VALUES ($1, $2, $3, $4, 'apartment') RETURNING id`, tenant, society, building, code)
}

// owns records a verified ownership since 2020.
func (e *env) owns(tenant, society, unit, resident uuid.UUID, by person) uuid.UUID {
	e.t.Helper()
	return scalar[uuid.UUID](e, `INSERT INTO property.ownerships (tenant_id, society_id, unit_id, resident_id, valid_from, verification_status, created_by)
		VALUES ($1, $2, $3, $4, '2020-01-01', 'verified', $5) RETURNING id`, tenant, society, unit, resident, by.ID)
}

// lives records a household of one since 2020.
func (e *env) lives(tenant, society, unit, resident uuid.UUID, by person) (occupancy, member uuid.UUID) {
	e.t.Helper()
	occupancy = scalar[uuid.UUID](e, `INSERT INTO property.occupancies (tenant_id, society_id, unit_id, occupancy_type, valid_from, created_by)
		VALUES ($1, $2, $3, 'rented', '2020-01-01', $4) RETURNING id`, tenant, society, unit, by.ID)
	member = scalar[uuid.UUID](e, `INSERT INTO property.household_members (tenant_id, society_id, occupancy_id, resident_id, relationship, valid_from, created_by)
		VALUES ($1, $2, $3, $4, 'primary', '2020-01-01', $5) RETURNING id`, tenant, society, occupancy, resident, by.ID)
	return occupancy, member
}

// records puts at least one row into every table about a society. It returns the IDs by path parameter.
func (e *env) records(tenant, society uuid.UUID, by person) map[string]uuid.UUID {
	e.t.Helper()
	add := func(table, columns, values string, args ...any) uuid.UUID {
		e.t.Helper()
		return scalar[uuid.UUID](e, `INSERT INTO `+table+` (tenant_id, society_id, `+columns+`) VALUES ($1, $2, `+values+`) RETURNING id`,
			append([]any{tenant, society}, args...)...)
	}
	resident := e.resident(tenant, society, "Someone", nil)
	unit := e.unit(tenant, society, "T-1")
	ownership := e.owns(tenant, society, unit, resident, by)
	occupancy, member := e.lives(tenant, society, unit, resident, by)
	building := scalar[uuid.UUID](e, `SELECT building_id FROM property.units WHERE id = $1`, unit)
	floor := add("property.floors", "building_id, floor_number", "$3, 1", building)
	file := add("documents.files", "storage_key, file_name, content_type, size_bytes, sha256, uploaded_by, scan, scanned_at",
		"gen_random_uuid()::text, 'deed.pdf', 'application/pdf', 1, sha256(''), $3, 'clean', now()", by.ID)
	shared := add("documents.documents", "title, category, audience, sensitive, created_by", "'By-laws', 'rules', 'everyone', false, $3", by.ID)
	add("documents.document_versions", "document_id, number, file_id, created_by", "$3, 1, $4, $5", shared, file, by.ID)
	e.exec(`INSERT INTO documents.retention_periods (tenant_id, society_id, visitor_months, incident_months, maintenance_months, account_months, updated_by)
		VALUES ($1, $2, 12, 36, 36, 96, $3)`, tenant, society, by.ID)
	e.exec(`UPDATE property.ownerships SET proof_file_id = $1 WHERE id = $2`, file, ownership)
	committee := add("organization.committees", "name", "'Managing committee'")
	term := add("organization.committee_members", "committee_id, resident_id, position, valid_from, created_by", "$3, $4, 'member', '2020-01-01', $5", committee, resident, by.ID)
	meeting := add("organization.meetings", "kind, title, starts_at, created_by", "'general', 'Annual meeting', '2020-01-01', $3", by.ID)
	add("organization.agenda_items", "meeting_id, position, title", "$3, 1, 'Budget'", meeting)
	add("organization.meeting_minutes", "meeting_id, revision, body, recorded_by", "$3, 1, 'Agreed.', $4", meeting, by.ID)
	resolution := add("organization.resolutions", "title, body, created_by", "'Paint', 'Paint the gate.', $3", by.ID)
	add("organization.approval_requests", "subject_type, subject_id, summary, permission, requested_by",
		"'resolution', $3, 'Paint', 'society.resolution.approve', $4", resolution, by.ID)
	notice := add("organization.notices", "category, title, body, created_by", "'general', 'Water', 'Off at noon.', $3", by.ID)
	add("organization.notice_places", "notice_id, building_id", "$3, (SELECT id FROM property.buildings WHERE society_id = $2 LIMIT 1)", notice)
	ownRole := add("iam.roles", "code, name, description, assignable_scopes, created_by", "'own_' || gen_random_uuid(), 'Helper', '', '{society}', $3", by.ID)
	e.exec(`INSERT INTO organization.notice_reads (tenant_id, society_id, notice_id, user_id) VALUES ($1, $2, $3, $4)`, tenant, society, notice, by.ID)
	add("resident.consents", "resident_id, purpose", "$3, 'directory'", resident)
	add("resident.identity_checks", "resident_id, document_type, checked_by", "$3, 'passport', $4", resident, by.ID)
	contact := add("resident.emergency_contacts", "resident_id, name, phone", "$3, 'Sister', '+91 98 1111 1111'", resident)
	vehicle := add("resident.vehicles", "resident_id, unit_id, kind, registration, created_by", "$3, $4, 'car', 'KA01AB1234', $5", resident, unit, by.ID)
	move := add("property.move_requests", "unit_id, kind, planned_on, occupancy_id, requested_by", "$3, 'move_out', '2030-01-01', $4, $5", unit, occupancy, by.ID)
	lease := add("property.rental_agreements", "unit_id, occupancy_id, starts_on, ends_on, file_id, created_by", "$3, $4, '2026-01-01', '2030-01-01', $5, $6", unit, occupancy, file, by.ID)
	add("property.move_request_people", "move_request_id, display_name, relationship", "$3, 'Someone', 'child'", move)
	told := add("communications.notifications", "user_id, event_id, topic, title, path, subject_type, subject_id",
		"$3, gen_random_uuid(), 'notices', 'Water', '/notices', 'notice', $4", by.ID, notice)
	add("communications.deliveries", "notification_id, channel, event_id", "$3, 'email', gen_random_uuid()", told)
	e.exec(`INSERT INTO communications.message_preferences (tenant_id, society_id, user_id, notice_emails, meeting_emails, approval_emails) VALUES ($1, $2, $3, true, true, true)`, tenant, society, by.ID)
	e.exec(`INSERT INTO communications.phones (tenant_id, society_id, user_id, channel) VALUES ($1, $2, $3, 'sms')`, tenant, society, by.ID)
	e.exec(`INSERT INTO communications.channel_settings (tenant_id, society_id, sms, whatsapp, updated_by) VALUES ($1, $2, false, false, $3)`, tenant, society, by.ID)
	e.exec(`INSERT INTO communications.templates (tenant_id, society_id, kind, title, updated_by) VALUES ($1, $2, 'notice', 'News: {title}', $3)`, tenant, society, by.ID)
	export := add("reporting.exports", "report, from_day, until_day, requested_by", "'visitors', '2026-01-01', '2026-01-31', $3", by.ID)
	add("reporting.subscriptions", "user_id, report", "$3, 'visitors'", by.ID)
	manager := scalar[uuid.UUID](e, `INSERT INTO platform.tenants (code, name, tenant_type, status, timezone, default_currency)
		VALUES ('m-' || gen_random_uuid(), 'Manager', 'management_company', 'active', 'UTC', 'INR') RETURNING id`)
	link := add("platform.management_links", "manager_tenant_id, offered_by", "$3, $4", manager, by.ID)
	gate := add("security.gates", "name", "'Main gate'")
	shift := add("security.shifts", "gate_id, user_id", "$3, $4", gate, by.ID)
	pass := add("security.passes", "unit_id, household_since, visitor_name, purpose, single_use, first_day, last_day, from_minute, until_minute, created_by",
		"$3, '2020-01-01', 'Meera', 'guest', true, '2030-01-01', '2030-01-01', 0, 1440, $4", unit, by.ID)
	credential := add("security.credentials", "pass_id, token_hash, code_hash", "$3, sha256(gen_random_uuid()::text::bytea), sha256('code')", pass)
	e.exec(`INSERT INTO security.day_codes (tenant_id, society_id, credential_id, day, attempt, token_hash, code_hash) VALUES ($1, $2, $3, '2030-01-01', 0, sha256(gen_random_uuid()::text::bytea), sha256('day'))`, tenant, society, credential)
	helper := add("security.helpers", "name, kind, created_by", "'Lakshmi', 'cook', $3", by.ID)
	engagement := add("security.helper_engagements", "helper_id, unit_id, household_since, created_by", "$3, $4, '2020-01-01', $5", helper, unit, by.ID)
	add("security.helper_wages", "engagement_id, first_month, per, amount_minor, set_by", "$3, '2026-01-01', 'month', 100, $4", engagement, by.ID)
	e.exec(`INSERT INTO security.helper_days (tenant_id, society_id, engagement_id, day, worked) VALUES ($1, $2, $3, '2026-01-01', false)`, tenant, society, engagement)
	e.exec(`INSERT INTO security.helper_changes (tenant_id, society_id, engagement_id, month, amount_minor) VALUES ($1, $2, $3, '2026-01-01', -10)`, tenant, society, engagement)
	helperPayment := add("security.helper_payments", "engagement_id, month, paid_on, amount_minor, entered_by", "$3, '2026-01-01', '2026-01-31', 90, $4", engagement, by.ID)
	visit := add("security.visits", "kind, unit_id, household_since, visitor_name, purpose, status, answer_by, created_by",
		"'walk_in', $3, '2020-01-01', 'Courier', 'delivery', 'waiting', now() + interval '5 minutes', $4", unit, by.ID)
	work := add("security.works", "unit_id, household_since, title, first_day, last_day, workers, status, asked_by, decided_by, decided_at",
		"$3, '2020-01-01', 'New bathroom', '2030-01-01', '2030-01-31', ARRAY['Ravi'], 'approved', $4, $4, now()", unit, by.ID)
	workPass := add("security.passes", "unit_id, household_since, visitor_name, purpose, single_use, first_day, last_day, from_minute, until_minute, work_id, created_by",
		"$3, '2020-01-01', 'New bathroom', 'service', false, '2030-01-01', '2030-01-31', 540, 1080, $4, $5", unit, work, by.ID)
	worker := add("security.pass_people", "pass_id, position, name", "$3, 1, 'Ravi'", workPass)
	e.exec(`INSERT INTO security.visit_people (visit_id, person_id, tenant_id, society_id) VALUES ($1, $2, $3, $4)`, visit, worker, tenant, society)
	e.exec(`INSERT INTO security.work_hours (society_id, tenant_id, from_minute, until_minute, weekdays, updated_by) VALUES ($1, $2, 540, 1080, '{1,2,3,4,5,6}', $3)`, society, tenant, by.ID)
	officeTask := add("organization.tasks", "title, assignee_id, due_on, created_by", "'Paint the gate', $3, '2030-01-01', $3", by.ID)
	add("organization.task_notes", "task_id, kind, words, created_by", "$3, 'note', 'Asked two painters', $4", officeTask, by.ID)
	e.exec(`INSERT INTO platform.request_failures (tenant_id, society_id, day, method, route, code) VALUES ($1, $2, current_date, 'GET', '/x', 'NOT_FOUND')`, tenant, society)
	device := add("security.devices", "gate_id, name, public_key, registered_by", "$3, 'Tablet', '', $4", gate, by.ID)
	add("security.offline_bundles", "device_id, shift_id, expires_at", "$3, $4, now()", device, shift)
	event := add("security.gate_events", "visit_id, gate_id, kind, actor_id, reason, flag", "$3, $4, 'entered', $5, 'Ambulance', 'emergency'", visit, gate, by.ID)
	e.exec(`INSERT INTO security.event_reviews (tenant_id, society_id, event_id, note, reviewed_by) VALUES ($1, $2, $3, 'Fine', $4)`, tenant, society, event, by.ID)
	blocked := add("security.blocklist", "name, registration, reason, created_by", "'Someone', 'KA01ZZ9999', 'Theft', $3", by.ID)
	parcel := add("security.parcels", "unit_id, gate_id, carrier, received_by", "$3, $4, 'Post', $5", unit, gate, by.ID)
	incident := add("security.incidents", "category, title, description, reported_by", "'theft', 'Bicycle', 'It is gone.', $3", by.ID)
	add("security.incident_updates", "incident_id, status, note, created_by", "$3, 'open', 'Asked around.', $4", incident, by.ID)
	e.exec(`INSERT INTO security.settings (tenant_id, society_id, long_stay_hours, updated_by) VALUES ($1, $2, 4, $3)`, tenant, society, by.ID)
	e.exec(`INSERT INTO security.emergency_numbers (tenant_id, society_id, position, name, phone) VALUES ($1, $2, 1, 'Ambulance', '108')`, tenant, society)
	alarm := add("security.emergencies", "kind, unit_id, household_since, raised_by", "'medical', $3, '2020-01-01', $4", unit, by.ID)
	add("security.emergency_updates", "emergency_id, kind, created_by", "$3, 'raised', $4", alarm, by.ID)
	add("security.emergency_messages", "emergency_id, contact_id, name", "$3, $4, 'Sister'", alarm, contact)
	child := add("security.child_alerts", "unit_id, household_since, child_name, created_by", "$3, '2020-01-01', 'Anu', $4", unit, by.ID)
	add("security.child_exits", "child_alert_id, gate_id, recorded_by", "$3, $4, $5", child, gate, by.ID)
	parking := add("property.parking_places", "label, unit_id, created_by", "'P-1', $3, $4", unit, by.ID)
	material := add("security.material_passes", "unit_id, household_since, items, carrier_name, leaves_on, status, created_by",
		"$3, '2020-01-01', 'A cupboard', 'Movers', '2030-01-01', 'waiting', $4", unit, by.ID)
	patrol := add("security.patrol_routes", "name, created_by", "'Night', $3", by.ID)
	point := add("security.patrol_points", "route_id, name, position, token_hash", "$3, 'Pump room', 1, sha256(gen_random_uuid()::text::bytea)", patrol)
	round := add("security.patrol_rounds", "route_id, gate_id, guard_id", "$3, $4, $5", patrol, gate, by.ID)
	e.exec(`INSERT INTO security.patrol_scans (tenant_id, society_id, round_id, point_id) VALUES ($1, $2, $3, $4)`, tenant, society, round, point)
	add("security.patrol_misses", "route_id, due_at", "$3, '2026-01-01'", patrol)
	connected := add("integrations.devices", "kind, name, gate_id, created_by", "'barrier', 'Barrier', $3, $4", gate, by.ID)
	card := add("security.access_cards", "unit_id, household_since, resident_id, number_hash, ending, issued_by", "$3, '2020-01-01', $4, sha256('card'), '77C1', $5", unit, resident, by.ID)
	report := add("integrations.device_events", "device_id, event_id, kind, outcome, card_id, happened_at", "$3, gen_random_uuid(), 'card', 'let_in', $4, now()", connected, card)
	command := add("integrations.device_commands", "device_id, action, event_id, expires_at", "$3, 'open', $4, now() + interval '1 minute'", connected, report)
	e.exec(`INSERT INTO integrations.device_command_results (tenant_id, society_id, command_id, outcome, happened_at) VALUES ($1, $2, $3, 'done', now())`, tenant, society, command)
	add("security.incident_cameras", "incident_id, camera_id, seen_at, created_by", "$3, $4, now(), $5", incident, connected, by.ID)
	team := add("organization.departments", "name", "'Plumbing'")
	category := add("maintenance.categories", "name, department_id", "'Water', $3", team)
	subcategory := add("maintenance.subcategories", "category_id, name", "$3, 'Blocked drain'", category)
	e.exec(`INSERT INTO maintenance.skills (user_id, category_id, tenant_id, society_id) VALUES ($1, $2, $3, $4)`, by.ID, category, tenant, society)
	e.exec(`INSERT INTO maintenance.settings (tenant_id, society_id, weekdays, from_minute, until_minute) VALUES ($1, $2, '{1}', 0, 60)`, tenant, society)
	e.exec(`INSERT INTO maintenance.holidays (tenant_id, society_id, day, name) VALUES ($1, $2, '2030-01-01', 'New Year')`, tenant, society)
	e.exec(`INSERT INTO maintenance.sla_policies (tenant_id, society_id, priority, around_the_clock, reply_amount, reply_unit, resolve_amount, resolve_unit)
		VALUES ($1, $2, 'normal', false, 1, 'days', 2, 'days')`, tenant, society)
	e.exec(`INSERT INTO maintenance.numbers (tenant_id, society_id, last) VALUES ($1, $2, 1)`, tenant, society)
	asset := add("maintenance.assets", "code, name, category_id", "'P1', 'Pump', $3", category)
	add("maintenance.asset_readings", "asset_id, name, value, read_by", "$3, 'Hours', 1, $4", asset, by.ID)
	manual := add("maintenance.asset_documents", "asset_id, file_id", "$3, $4", asset, file)
	agreement := add("maintenance.contracts", "kind, provider, starts_on, ends_on", "'warranty', 'Pumps Ltd', '2020-01-01', '2030-01-01'")
	e.exec(`INSERT INTO maintenance.contract_assets (tenant_id, society_id, contract_id, asset_id) VALUES ($1, $2, $3, $4)`, tenant, society, agreement, asset)
	plan := add("maintenance.plans", "title, category_id, asset_id, every, unit, first_on, next_on, days_to_finish",
		"'Service', $3, $4, 1, 'month', '2030-01-01', '2030-01-01', 2", category, asset)
	ticket := add("maintenance.tickets", `number, kind, category_id, department_id, priority, title, description, unit_id, household_since, created_by, for_resident,
		counts_from, resolve_due_at`, "1, 'request', $3, $4, 'normal', 'Tap', 'It drips.', $5, '2020-01-01', $6, true, now(), now() + interval '1 day'", category, team, unit, by.ID)
	add("maintenance.ticket_updates", "ticket_id, kind, actor_id, text", "$3, 'comment', $4, 'Hello'", ticket, by.ID)
	add("maintenance.ticket_photos", "ticket_id, file_id, by_staff", "$3, $4, false", ticket, file)
	task := add("maintenance.ticket_tasks", "ticket_id, position, title", "$3, 1, 'Look'", ticket)
	add("maintenance.work_logs", "ticket_id, user_id, minutes", "$3, $4, 5", ticket, by.ID)
	add("maintenance.sla_events", "ticket_id, kind, due_at", "$3, 'reply_soon', now()", ticket)
	e.exec(`INSERT INTO maintenance.plan_runs (tenant_id, society_id, plan_id, planned_for) VALUES ($1, $2, $3, '2029-12-01')`, tenant, society, plan)
	part := add("maintenance.spare_parts", "name, unit, on_hand", "'Washer', 'pieces', 1")
	add("maintenance.stock_movements", "part_id, kind, quantity, created_by", "$3, 'received', 1, $4", part, by.ID)
	books := e.books(tenant, society, unit, file, by)
	organization := scalar[uuid.UUID](e, `INSERT INTO platform.organizations (tenant_id, name, organization_type) VALUES ($1, 'Branch', 'management_company') RETURNING id`, tenant)
	problem := add("platform.problem_reports", "reported_by, page, words, passed_on_by, passed_on_at", "$3, '/units', 'It is slow', $3, now()", by.ID)
	e.exec(`INSERT INTO platform.setup_skips (society_id, step, tenant_id, skipped_by) VALUES ($2, 'gates', $1, $3)`, tenant, society, by.ID)
	template := add("organization.letter_templates", "kind, title, body, status, confirmed_by, confirmed_at, created_by", "'residence', 'Proof of residence', '{name} lives in {home}.', 'active', $3, now(), $3", by.ID)
	letter := add("organization.letters", "template_id, unit_id, kind, title, name, status, requested_by, decided_by, decided_at, number, body, issued_on, check_code",
		"$3, $4, 'residence', 'Proof of residence', 'Rita', 'issued', $5, $5, now(), 1, 'Rita lives in A-1.', '2026-01-10', gen_random_uuid()::text", template, unit, by.ID)
	e.exec(`INSERT INTO organization.meeting_papers (meeting_id, tenant_id, society_id, content, prepared_by) VALUES ($1, $2, $3, '{"year": "2026", "from": "2026-04-01", "until": "2027-03-31", "currency": "INR", "result": {"income": {"accounts": [], "total_minor": 0}, "expenses": {"accounts": [], "total_minor": 0}, "surplus_minor": 0},
		"balance_sheet": {"assets": {"accounts": [], "total_minor": 0}, "liabilities": {"accounts": [], "total_minor": 0}, "equity": {"accounts": [], "total_minor": 0}, "earlier_surplus_minor": 0, "surplus_of_year_minor": 0, "assets_minor": 0, "owed_and_equity_minor": 0},
		"budget": {"year_id": "00000000-0000-0000-0000-000000000000", "year": "2026", "lines": []}, "resolutions": [], "agenda": []}', $4)`, meeting, tenant, society, by.ID)
	e.exec(`INSERT INTO organization.meeting_attendance (meeting_id, unit_id, tenant_id, society_id, name, came_as, noted_by) VALUES ($1, $2, $3, $4, 'Rita', 'owner', $5)`, meeting, unit, tenant, society, by.ID)
	successor := e.person("successor-" + society.String()[:8])
	handing := add("organization.handovers", "office, from_user, to_user, created_by", "'Secretary', $3, $4, $3", by.ID, successor.ID)
	ids := map[string]uuid.UUID{
		"{letterTemplateId}": template, "{letterId}": letter, "{handoverId}": handing,
		"{problemId}": problem, "{workId}": work, "{officeTaskId}": officeTask,
		"{residentId}": resident, "{unitId}": unit, "{ownershipId}": ownership, "{occupancyId}": occupancy, "{householdMemberId}": member,
		"{buildingId}": building, "{floorId}": floor, "{committeeId}": committee, "{committeeMemberId}": term, "{meetingId}": meeting,
		"{resolutionId}": resolution, "{noticeId}": notice, "{roleId}": ownRole, "{managementLinkId}": link, "{organizationId}": organization,
		"{emergencyContactId}": contact, "{vehicleId}": vehicle, "{moveRequestId}": move, "{notificationId}": told,
		"{gateId}": gate, "{shiftId}": shift, "{passId}": pass, "{visitId}": visit, "{eventId}": event, "{helperId}": helper, "{engagementId}": engagement, "{helperPaymentId}": helperPayment,
		"{blocklistEntryId}": blocked, "{parcelId}": parcel, "{incidentId}": incident, "{deviceId}": device, "/connected-devices/{deviceId}": connected, "{cardId}": card,
		"{emergencyId}": alarm, "{childAlertId}": child, "{parkingPlaceId}": parking, "{materialPassId}": material,
		"{patrolRouteId}": patrol, "{patrolPointId}": point, "{patrolRoundId}": round,
		"{departmentId}": team, "{categoryId}": category, "{subcategoryId}": subcategory, "{agreementId}": lease, "{ticketId}": ticket, "{taskId}": task, "{assetId}": asset, "{assetDocumentId}": manual,
		"{planId}": plan, "{contractId}": agreement, "{partId}": part, "/documents/{documentId}": shared, "{exportId}": export,
	}
	maps.Copy(ids, books)
	maps.Copy(ids, e.clubRecords(tenant, society, by))
	maps.Copy(ids, e.purchasingRecords(tenant, society, books, part, file, by))
	maps.Copy(ids, e.staffRecords(tenant, society, file, by))
	maps.Copy(ids, e.customerRecords(tenant, society, by))
	maps.Copy(ids, e.placeRecords(tenant, society, unit, by))
	maps.Copy(ids, e.pollRecords(tenant, society, by))
	maps.Copy(ids, e.communityRecords(tenant, society, unit, file, helper, by))
	return ids
}

// pollRecords puts one row into every table about groups and polls.
func (e *env) pollRecords(tenant, society uuid.UUID, by person) map[string]uuid.UUID {
	e.t.Helper()
	group := scalar[uuid.UUID](e, `INSERT INTO organization.groups (tenant_id, society_id, name, created_by) VALUES ($1, $2, 'Chess', $3) RETURNING id`, tenant, society, by.ID)
	member := scalar[uuid.UUID](e, `INSERT INTO organization.group_members (tenant_id, society_id, group_id, user_id, status) VALUES ($1, $2, $3, $4, 'asked') RETURNING id`, tenant, society, group, by.ID)
	poll := scalar[uuid.UUID](e, `INSERT INTO poll.polls (tenant_id, society_id, title, voters, counts, secret, last_day, created_by) VALUES ($1, $2, 'Gate', 'owners', 'person', false, current_date + 9, $3) RETURNING id`, tenant, society, by.ID)
	question := scalar[uuid.UUID](e, `INSERT INTO poll.questions (tenant_id, society_id, poll_id, position, kind, wording, required) VALUES ($1, $2, $3, 1, 'one', 'Colour?', true) RETURNING id`, tenant, society, poll)
	option := scalar[uuid.UUID](e, `INSERT INTO poll.options (tenant_id, society_id, question_id, position, wording) VALUES ($1, $2, $3, 1, 'Blue') RETURNING id`, tenant, society, question)
	e.exec(`UPDATE poll.polls SET status = 'open', opened_at = now(), closes_at = now() + interval '9 days' WHERE id = $1`, poll)
	part := scalar[uuid.UUID](e, `INSERT INTO poll.participations (tenant_id, society_id, poll_id, user_id) VALUES ($1, $2, $3, $4) RETURNING id`, tenant, society, poll, by.ID)
	ballot := scalar[uuid.UUID](e, `INSERT INTO poll.ballots (tenant_id, society_id, poll_id, participation_id) VALUES ($1, $2, $3, $4) RETURNING id`, tenant, society, poll, part)
	e.exec(`INSERT INTO poll.answers (tenant_id, society_id, poll_id, ballot_id, question_id, option_id) VALUES ($1, $2, $3, $4, $5, $6)`, tenant, society, poll, ballot, question, option)
	return map[string]uuid.UUID{"{groupId}": group, "{groupMemberId}": member, "{pollId}": poll}
}

// communityRecords puts one row into every table about pets, adverts and ratings of helpers.
func (e *env) communityRecords(tenant, society, unit, file, helper uuid.UUID, by person) map[string]uuid.UUID {
	e.t.Helper()
	e.exec(`INSERT INTO community.settings (tenant_id, society_id) VALUES ($1, $2)`, tenant, society)
	pet := scalar[uuid.UUID](e, `INSERT INTO community.pets (tenant_id, society_id, unit_id, household_since, name, kind, created_by) VALUES ($1, $2, $3, '2020-01-01', 'Bruno', 'dog', $4) RETURNING id`,
		tenant, society, unit, by.ID)
	advert := scalar[uuid.UUID](e, `INSERT INTO community.adverts (tenant_id, society_id, author_id, by_office, kind, title, body, ends_on)
		VALUES ($1, $2, $3, false, 'sell', 'Bicycle', 'Blue', '2040-01-01') RETURNING id`, tenant, society, by.ID)
	photo := scalar[uuid.UUID](e, `INSERT INTO community.advert_photos (tenant_id, society_id, advert_id, file_id) VALUES ($1, $2, $3, $4) RETURNING id`, tenant, society, advert, file)
	e.exec(`INSERT INTO community.advert_reports (tenant_id, society_id, advert_id, user_id, unit_id, reason) VALUES ($1, $2, $3, $4, $5, 'rude')`, tenant, society, advert, by.ID, unit)
	talk := scalar[uuid.UUID](e, `INSERT INTO community.advert_talks (tenant_id, society_id, advert_id, user_id) VALUES ($1, $2, $3, $4) RETURNING id`, tenant, society, advert, by.ID)
	e.exec(`INSERT INTO community.advert_messages (tenant_id, society_id, talk_id, user_id, words) VALUES ($1, $2, $3, $4, 'Hello')`, tenant, society, talk, by.ID)
	other := e.person("other" + uuid.NewString()[:8])
	block := scalar[uuid.UUID](e, `INSERT INTO community.blocks (tenant_id, society_id, user_id, blocked_id) VALUES ($1, $2, $3, $4) RETURNING id`, tenant, society, by.ID, other.ID)
	e.exec(`INSERT INTO community.rule_acceptances (tenant_id, society_id, user_id, version) VALUES ($1, $2, $3, 1)`, tenant, society, by.ID)
	report := scalar[uuid.UUID](e, `INSERT INTO community.reports (tenant_id, society_id, talk_id, user_id, reason) VALUES ($1, $2, $3, $4, 'rude') RETURNING id`, tenant, society, talk, by.ID)
	shop := scalar[uuid.UUID](e, `INSERT INTO community.shops (tenant_id, society_id, owner_id, name, about) VALUES ($1, $2, $3, 'Pickles', 'Made at home') RETURNING id`, tenant, society, by.ID)
	item := scalar[uuid.UUID](e, `INSERT INTO community.shop_items (tenant_id, society_id, shop_id, name, price_minor, unit) VALUES ($1, $2, $3, 'Lemon', 100, 'jar') RETURNING id`, tenant, society, shop)
	order := scalar[uuid.UUID](e, `INSERT INTO community.shop_orders (tenant_id, society_id, shop_id, number, buyer_id, unit_id, total_minor) VALUES ($1, $2, $3, 1, $4, $5, 100) RETURNING id`,
		tenant, society, shop, other.ID, unit)
	e.exec(`INSERT INTO community.shop_order_lines (order_id, item_id, tenant_id, society_id, shop_id, name, unit, price_minor, quantity) VALUES ($1, $2, $3, $4, $5, 'Lemon', 'jar', 100, 1)`, order, item, tenant, society, shop)
	e.exec(`INSERT INTO community.shop_reports (tenant_id, society_id, shop_id, user_id, reason) VALUES ($1, $2, $3, $4, 'rude')`, tenant, society, shop, other.ID)
	e.exec(`INSERT INTO iam.former_people (tenant_id, user_id) VALUES ($1, $2)`, tenant, other.ID)
	e.exec(`INSERT INTO security.helper_ratings (tenant_id, society_id, helper_id, unit_id, household_since, user_id, stars) VALUES ($1, $2, $3, $4, '2020-01-01', $5, 5)`, tenant, society, helper, unit, by.ID)
	return map[string]uuid.UUID{
		"{petId}": pet, "{advertId}": advert, "{advertPhotoId}": photo, "{advertTalkId}": talk, "{blockedPersonId}": block, "{reportedPostId}": report,
		"{shopId}": shop, "{shopItemId}": item, "{shopOrderId}": order,
	}
}

// placeRecords puts one row into every table about shared places.
func (e *env) placeRecords(tenant, society, unit uuid.UUID, by person) map[string]uuid.UUID {
	e.t.Helper()
	e.exec(`INSERT INTO amenity.settings (tenant_id, society_id) VALUES ($1, $2)`, tenant, society)
	place := scalar[uuid.UUID](e, `INSERT INTO amenity.places (tenant_id, society_id, name, slot_minutes, max_people) VALUES ($1, $2, 'Hall', 60, 10) RETURNING id`, tenant, society)
	e.exec(`INSERT INTO amenity.hours (tenant_id, society_id, place_id, weekday, opens, closes) VALUES ($1, $2, $3, 1, 600, 1200)`, tenant, society, place)
	e.exec(`INSERT INTO amenity.prices (tenant_id, society_id, place_id, position, name, weekdays, from_minute, until_minute, price_minor)
		VALUES ($1, $2, $3, 1, 'Evening', '{1}', 600, 1200, 0)`, tenant, society, place)
	e.exec(`INSERT INTO amenity.extras (tenant_id, society_id, place_id, position, name, price_minor, max_quantity) VALUES ($1, $2, $3, 1, 'Chairs', 0, 10)`, tenant, society, place)
	closure := scalar[uuid.UUID](e, `INSERT INTO amenity.closures (tenant_id, society_id, place_id, starts_at, ends_at, reason, created_by)
		VALUES ($1, $2, $3, '2040-01-01', '2040-01-02', 'Painting', $4) RETURNING id`, tenant, society, place, by.ID)
	booking := scalar[uuid.UUID](e, `INSERT INTO amenity.bookings (tenant_id, society_id, place_id, unit_id, household_since, spot, starts_at, ends_at, free_from, people, status,
			price_minor, deposit_minor, free_cancel_hours, keep_percent, charge_minor, created_by)
		VALUES ($1, $2, $3, $4, '2020-01-01', 1, '2040-02-01 10:00Z', '2040-02-01 11:00Z', '2040-02-01 11:00Z', 1, 'requested', 0, 0, 0, 0, 0, $5) RETURNING id`, tenant, society, place, unit, by.ID)
	group := scalar[uuid.UUID](e, `INSERT INTO amenity.place_groups (tenant_id, society_id, name, max_per_month) VALUES ($1, $2, 'Courts', 4) RETURNING id`, tenant, society)
	waiting := scalar[uuid.UUID](e, `INSERT INTO amenity.waiting (tenant_id, society_id, place_id, unit_id, household_since, starts_at, ends_at, created_by)
		VALUES ($1, $2, $3, $4, '2020-01-01', '2040-02-01 10:00Z', '2040-02-01 11:00Z', $5) RETURNING id`, tenant, society, place, unit, by.ID)
	e.exec(`INSERT INTO identity.start_pages (user_id, society_id, tenant_id, parts, hidden) VALUES ($3, $2, $1, '{bills}', '{}')`, tenant, society, by.ID)
	e.exec(`INSERT INTO amenity.booking_items (tenant_id, society_id, booking_id, position, description, quantity, amount_minor, extra) VALUES ($1, $2, $3, 1, 'Hall', 1, 0, false)`, tenant, society, booking)
	e.exec(`INSERT INTO amenity.booking_events (tenant_id, society_id, booking_id, kind, by_user) VALUES ($1, $2, $3, 'requested', $4)`, tenant, society, booking, by.ID)
	pause := scalar[uuid.UUID](e, `INSERT INTO amenity.pauses (tenant_id, society_id, unit_id, household_since, times, ends_at) VALUES ($1, $2, $3, '2020-01-01', 3, '2040-01-01') RETURNING id`, tenant, society, unit)
	return map[string]uuid.UUID{"{placePauseId}": pause, "{placeId}": place, "{placeClosureId}": closure, "{placeBookingId}": booking, "{placeGroupId}": group, "{placeWaitingId}": waiting}
}

// customerRecords is what we keep about an account as our customer.
func (e *env) customerRecords(tenant, society uuid.UUID, by person) map[string]uuid.UUID {
	e.t.Helper()
	e.exec(`INSERT INTO platform.usage_counters (tenant_id, society_id, day, units, stored_bytes) VALUES ($1, $2, '2026-01-01', 10, 0)`, tenant, society)
	invoice := scalar[uuid.UUID](e, `WITH price AS (INSERT INTO platform.plan_prices (plan_id, currency, term, unit_minor, minimum_minor)
			SELECT id, 'INR', 'monthly', 100, 0 FROM platform.subscription_plans ORDER BY position LIMIT 1 RETURNING id)
		INSERT INTO platform.subscription_invoices (tenant_id, customer_id, number, kind, currency, payer_name, customer_name, plan_name, seller_name, seller_address,
			how_to_pay, price_id, term, period_starts_on, covers_from, covers_until, months, issued_on, due_on)
		SELECT $1::uuid, $1::uuid, $1::uuid::text, 'period', 'INR', 'x', 'x', 'x', 'x', 'x', 'x', id, 'monthly', '2026-01-01', '2026-01-01', '2026-01-31', 1, '2026-01-01', '2099-01-16' FROM price RETURNING id`, tenant)
	e.exec(`INSERT INTO platform.subscription_invoice_lines (invoice_id, tenant_id, customer_id, society_id, society_name, counted_on, units, unit_minor, minimum_minor,
		monthly_minor, months, days, of_days, amount_minor) VALUES ($1, $2, $2, $3, 'x', '2026-01-01', 10, 100, 0, 1000, 1, 0, 1, 1000)`, invoice, tenant, society)
	payment := scalar[uuid.UUID](e, `INSERT INTO platform.subscription_payments (tenant_id, currency, amount_minor, received_on, reference, created_by)
		VALUES ($1, 'INR', 400, '2026-01-02', 'x', $2) RETURNING id`, tenant, by.ID)
	e.exec(`INSERT INTO platform.subscription_allocations (tenant_id, customer_id, payment_id, invoice_id, amount_minor) VALUES ($1, $1, $2, $3, 400)`, tenant, payment, invoice)
	e.exec(`INSERT INTO platform.subscription_notices (tenant_id, kind, about) VALUES ($1, 'invoice', 'x')`, tenant)
	e.exec(`INSERT INTO platform.account_recoveries (kind, tenant_id, admin_email, admin_name, reason, identity_check, requested_by) VALUES ('administrator', $1, 'x@y', 'x', 'x', 'x', $2)`, tenant, by.ID)
	access := scalar[uuid.UUID](e, `INSERT INTO platform.support_access (tenant_id, society_id, requested_by, reason, hours) VALUES ($1, $2, $3, 'x', 1) RETURNING id`, tenant, society, by.ID)
	profile := scalar[uuid.UUID](e, `INSERT INTO platform.deployment_profiles (tenant_id, name, web_address, region, modules, keep_backups_days, created_by)
		VALUES ($1, 'x', 'https://' || $1::uuid || '.example.com', 'x', '{core}', 30, $2) RETURNING id`, tenant, by.ID)
	e.exec(`INSERT INTO platform.deployment_releases (tenant_id, profile_id, release, schema_version, installed_on, backup_checked, created_by)
		VALUES ($1, $2, 'x', 19, '2026-01-01', true, $3)`, tenant, profile, by.ID)
	return map[string]uuid.UUID{"/subscription-invoices/{invoiceId}": invoice, "{accessId}": access, "{customerId}": tenant}
}

// club makes a club with its own book, straight in the database.
func (e *env) club(tenant, society uuid.UUID, name string, by person) (club, book uuid.UUID) {
	e.t.Helper()
	club = scalar[uuid.UUID](e, `INSERT INTO club.clubs (tenant_id, society_id, name, created_by) VALUES ($1, $2, $3, $4) RETURNING id`, tenant, society, name, by.ID)
	entity := scalar[uuid.UUID](e, `INSERT INTO finance.legal_entities (tenant_id, society_id, name) VALUES ($1, $2, $3) RETURNING id`, tenant, society, name)
	book = scalar[uuid.UUID](e, `INSERT INTO finance.books (tenant_id, society_id, club_id, legal_entity_id, name, currency, first_month, created_by)
		VALUES ($1, $2, $3, $4, $5, 'INR', 1, $6) RETURNING id`, tenant, society, club, entity, name, by.ID)
	return club, book
}

// clubRecords puts one row into every table about clubs. It returns the IDs by path parameter.
func (e *env) clubRecords(tenant, society uuid.UUID, by person) map[string]uuid.UUID {
	e.t.Helper()
	club, book := e.club(tenant, society, "Lake Club", by)
	bank := scalar[uuid.UUID](e, `INSERT INTO finance.accounts (tenant_id, society_id, book_id, code, name, type, purpose) VALUES ($1, $2, $3, '1001', 'Bank', 'asset', 'money') RETURNING id`, tenant, society, book)
	money := scalar[uuid.UUID](e, `INSERT INTO finance.money_accounts (tenant_id, society_id, book_id, account_id, kind) VALUES ($1, $2, $3, $4, 'bank') RETURNING id`, tenant, society, book, bank)
	add := func(table, columns, values string, args ...any) uuid.UUID {
		e.t.Helper()
		return scalar[uuid.UUID](e, `INSERT INTO club.`+table+` (tenant_id, society_id, club_id, `+columns+`) VALUES ($1, $2, $3, `+values+`) RETURNING id`,
			append([]any{tenant, society, club}, args...)...)
	}
	plan := add("plans", "name, kind, period, price_minor, max_people", "'Family', 'family', 'year', 100, 4")
	membership := add("memberships", "plan_id, number, status, created_by", "$4, 1, 'active', $5", plan, by.ID)
	person := add("people", "membership_id, name, is_main", "$4, 'Someone', true", membership)
	bill := add("bills", "book_id, number, kind, membership_id, bill_to, title, issued_on, due_on, total_minor, created_by",
		"$4, 1, 'membership', $5, 'Someone', 'Family', '2026-01-01', '2026-01-08', 100, $6", book, membership, by.ID)
	add("bill_lines", "bill_id, position, description, quantity, amount_minor", "$4, 1, 'Family', 1, 100", bill)
	entry := add("bill_entries", "book_id, bill_id, kind, number, happened_on, amount_minor, method, money_account_id, created_by",
		"$4, $5, 'payment', 1, '2026-01-05', 100, 'cash', $6, $7", book, bill, money, by.ID)
	add("terms", "membership_id, plan_id, plan_name, starts_on, ends_on, bill_id, created_by", "$4, $5, 'Family', '2026-01-01', '2026-12-31', $6, $7", membership, plan, bill, by.ID)
	add("membership_events", "membership_id, kind, by_user", "$4, 'approved', $5", membership, by.ID)
	facility := add("facilities", "name, kind, slot_minutes, whole", "'Restaurant', 'restaurant', 60, true")
	table := add("resources", "facility_id, name, capacity", "$4, 'Table 1', 4", facility)
	e.exec(`INSERT INTO club.hours (tenant_id, society_id, club_id, facility_id, weekday, opens, closes) VALUES ($1, $2, $3, $4, 1, 600, 1200)`, tenant, society, club, facility)
	closure := add("closures", "facility_id, starts_at, ends_at, reason, created_by", "$4, '2030-01-01', '2030-01-02', 'Painting', $5", facility, by.ID)
	event := add("events", "kind, title, capacity, created_by", "'class', 'Yoga', 10, $4", by.ID)
	session := add("sessions", "event_id, starts_at, ends_at, capacity, taken", "$4, '2030-01-05', '2030-01-06', 10, 1", event)
	booking := add("bookings", "session_id, membership_id, person_id, places, status, price_minor, full_refund_hours, part_refund_hours, part_refund_percent, created_by",
		"$4, $5, $6, 1, 'booked', 0, 24, 4, 50, $7", session, membership, person, by.ID)
	add("booking_people", "booking_id, position, person_id, name", "$4, 1, $5, 'Someone'", booking, person)
	add("booking_events", "booking_id, kind, by_user", "$4, 'booked', $5", booking, by.ID)
	dish := add("menu_items", "facility_id, section, name, price_minor", "$4, 'Mains', 'Thali', 100", facility)
	order := add("orders", "facility_id, resource_id, membership_id, created_by", "$4, $5, $6, $7", facility, table, membership, by.ID)
	add("order_items", "order_id, menu_item_id, name, price_minor, quantity", "$4, $5, 'Thali', 100, 1", order, dish)
	return map[string]uuid.UUID{
		"{clubId}": club, "{clubPlanId}": plan, "{clubMembershipId}": membership, "{clubPersonId}": person, "{facilityId}": facility, "{facilityClosureId}": closure,
		"{clubEventId}": event, "{clubSessionId}": session, "{bookingId}": booking, "{menuItemId}": dish, "{orderId}": order,
		"{clubBillId}": bill, "{clubBillEntryId}": entry,
	}
}

// books puts at least one row into every table about money. It returns the IDs by path parameter.
func (e *env) books(tenant, society, unit, file uuid.UUID, by person) map[string]uuid.UUID {
	e.t.Helper()
	entity := scalar[uuid.UUID](e, `INSERT INTO finance.legal_entities (tenant_id, society_id, name) VALUES ($1, $2, 'Home') RETURNING id`, tenant, society)
	book := scalar[uuid.UUID](e, `INSERT INTO finance.books (tenant_id, society_id, legal_entity_id, name, currency, first_month, created_by)
		VALUES ($1, $2, $3, 'Home', 'INR', 1, $4) RETURNING id`, tenant, society, entity, by.ID)
	add := func(table, columns, values string, args ...any) uuid.UUID {
		e.t.Helper()
		return scalar[uuid.UUID](e, `INSERT INTO finance.`+table+` (tenant_id, society_id, book_id, `+columns+`) VALUES ($1, $2, $3, `+values+`) RETURNING id`,
			append([]any{tenant, society, book}, args...)...)
	}
	e.exec(`INSERT INTO finance.counters (tenant_id, society_id, book_id, kind, last) VALUES ($1, $2, $3, 'journal', 5)`, tenant, society, book)
	year := add("fiscal_years", "name, starts_on, ends_on", "'2026', '2026-01-01', '2026-12-31'")
	month := add("periods", "fiscal_year_id, starts_on, ends_on", "$4, '2026-01-01', '2026-01-31'", year)
	dues := add("accounts", "code, name, type, purpose", "'1100', 'Dues', 'asset', 'dues'")
	income := add("accounts", "code, name, type", "'4100', 'Income', 'income'")
	bank := add("accounts", "code, name, type, purpose", "'1001', 'Bank', 'asset', 'money'")
	money := add("money_accounts", "account_id, kind", "$4, 'bank'", bank)
	entry := add("journals", "posted_on, source_type, narration, created_by", "'2026-01-05', 'manual', 'Interest', $4", by.ID)
	line := add("journal_lines", "journal_id, position, account_id, debit_minor", "$4, 1, $5, 100", entry, bank)
	add("journal_lines", "journal_id, position, account_id, credit_minor", "$4, 2, $5, 100", entry, income)
	tax := add("taxes", "name, rate_basis_points, account_id, basis", "'GST', 1800, $4, 'The accountant'", income)
	charge := add("charges", "name, account_id, method, first_month", "'Water', $4, 'by_unit', '2026-01-01'", income)
	e.exec(`INSERT INTO finance.charge_buildings (tenant_id, society_id, book_id, charge_id, building_id) SELECT $1, $2, $3, $4, building_id FROM property.units WHERE id = $5`,
		tenant, society, book, charge, unit)
	e.exec(`INSERT INTO finance.charge_units (charge_id, unit_id, tenant_id, society_id, book_id, amount_minor) VALUES ($4, $5, $1, $2, $3, 100)`, tenant, society, book, charge, unit)
	e.exec(`INSERT INTO finance.charge_taxes (charge_id, tax_id, tenant_id, book_id) VALUES ($3, $4, $1, $2)`, tenant, book, charge, tax)
	e.exec(`INSERT INTO finance.charge_steps (charge_id, above_milli, tenant_id, society_id, book_id, price_minor) VALUES ($4, 1000, $1, $2, $3, 200)`, tenant, society, book, charge)
	e.exec(`INSERT INTO finance.budgets (tenant_id, society_id, book_id, fiscal_year_id, account_id, amount_minor, updated_by) VALUES ($1, $2, $3, $4, $5, 100, $6)`, tenant, society, book, year, dues, by.ID)
	e.exec(`INSERT INTO finance.budget_months (fiscal_year_id, account_id, month, tenant_id, society_id, book_id, amount_minor) VALUES ($4, $5, '2026-01-01', $1, $2, $3, 10)`, tenant, society, book, year, dues)
	payer := add("payers", "name, kind", "'Corner shop', 'shop'")
	payerDue := add("payer_dues", "payer_id, name, account_id, amount_minor, first_month", "$4, 'Rent', $5, 100, '2026-01-01'", payer, income)
	payerRun := add("payer_runs", "title, created_by", "'January', $4", by.ID)
	payerBill := add("payer_bills", "run_id, payer_id, number, bill_to, issue_on, due_on, total_minor, status", "$4, $5, 1, 'Corner shop', '2026-01-01', '2026-01-10', 100, 'published'", payerRun, payer)
	payerLine := add("payer_bill_lines", "bill_id, position, due_id, account_id, description, amount_minor", "$4, 1, $5, $6, 'Rent', 100", payerBill, payerDue, income)
	add("payer_payments", "bill_id, number, money_account_id, method, received_on, amount_minor, created_by", "$4, 1, $5, 'cash', '2026-01-05', 10, $6", payerBill, money, by.ID)
	run := add("billing_runs", "title, issue_on, due_on, created_by", "'January 2026', '2026-01-01', '2026-01-10', $4", by.ID)
	invoice := add("invoices", "run_id, unit_id, issue_on, due_on, total_minor", "$4, $5, '2026-01-01', '2026-01-10', 100", run, unit)
	billed := add("invoice_lines", "invoice_id, position, kind, account_id, description, amount_minor", "$4, 1, 'extra', $5, 'Water', 100", invoice, income)
	e.exec(`UPDATE finance.invoices SET status = 'published', number = 1 WHERE id = $1`, invoice)
	payment := add("payments", "number, unit_id, payer, money_account_id, method, received_on, amount_minor, created_by",
		"1, $4, 'Someone', $5, 'cash', '2026-01-05', 100, $6", unit, money, by.ID)
	add("allocations", "payment_id, invoice_id, journal_id, amount_minor", "$4, $5, $6, 40", payment, invoice, entry)
	expense := add("expenses", "number, paid_on, payee, description, account_id, money_account_id, method, amount_minor, file_id, created_by",
		"1, '2026-01-05', 'Shop', 'Bulbs', $4, $5, 'cash', 100, $6, $7", dues, money, file, by.ID)
	deposit := add("deposits", "number, unit_id, purpose, payer, money_account_id, method, received_on, amount_minor, created_by",
		"1, $4, 'Interior work', 'Someone', $5, 'cash', '2026-01-05', 100, $6", unit, money, by.ID)
	claim := add("payment_claims", "unit_id, method, reference, paid_on, amount_minor, reported_by", "$4, 'upi', '4417221', '2026-01-05', 100, $5", unit, by.ID)
	meter := add("meters", "name, measure", "'Water', 'kL'")
	reading := add("meter_readings", "meter_id, unit_id, read_on, reading_milli, starts, created_by", "$4, $5, '2026-01-05', 1000, true, $6", meter, unit, by.ID)
	statement := add("bank_statements", "money_account_id, file_name, first_day, last_day, created_by", "$4, 'january.csv', '2026-01-01', '2026-01-31', $5", money, by.ID)
	bankLine := add("bank_lines", "statement_id, money_account_id, position, happened_on, description, amount_minor, occurrence, status, handled_by, handled_at", "$4, $5, 1, '2026-01-05', 'Interest', 100, 1, 'matched', $6, now()", statement, money, by.ID)
	e.exec(`INSERT INTO finance.bank_line_entries (journal_line_id, bank_line_id, tenant_id, society_id, book_id) VALUES ($4, $5, $1, $2, $3)`, tenant, society, book, line, bankLine)
	reduction := add("corrections", "number, kind, invoice_id, amount_minor, reason, requested_by", "2, 'discount', $4, 10, 'Kind', $5", invoice, by.ID)
	e.exec(`INSERT INTO finance.correction_lines (tenant_id, society_id, book_id, correction_id, invoice_line_id, amount_minor) VALUES ($1, $2, $3, $4, $5, 10)`, tenant, society, book, reduction, billed)
	lowered := add("corrections", "number, kind, payer_bill_id, amount_minor, reason, requested_by", "3, 'payer_credit', $4, 10, 'Closed', $5", payerBill, by.ID)
	e.exec(`INSERT INTO finance.payer_correction_lines (tenant_id, society_id, book_id, correction_id, payer_bill_line_id, amount_minor) VALUES ($1, $2, $3, $4, $5, 10)`, tenant, society, book, lowered, payerLine)
	add("payer_links", "payer_id, token_hash, created_by, expires_at", "$4, sha256(gen_random_uuid()::text::bytea), $5, now() + interval '90 days'", payer, by.ID)
	correction := add("corrections", "number, kind, expense_id, amount_minor, reason, requested_by", "1, 'expense', $4, 100, 'Twice', $5", expense, by.ID)
	comparison := add("reconciliations", "money_account_id, ends_on, closing_minor, created_by", "$4, '2026-01-31', 100, $5", money, by.ID)
	e.exec(`INSERT INTO finance.reconciled_lines (journal_line_id, reconciliation_id, tenant_id, society_id, book_id) VALUES ($4, $5, $1, $2, $3)`, tenant, society, book, line, comparison)
	fixed := add("fixed_deposits", "bank, account_id, amount_minor, starts_on, ends_on, expected_interest_minor, created_by", "'Union Bank', $4, 100, '2026-01-01', '2040-01-01', 10, $5", bank, by.ID)
	add("fixed_deposit_steps", "fixed_deposit_id, kind, happened_on", "$4, 'placed', '2026-01-01'", fixed)
	return map[string]uuid.UUID{
		"{fixedDepositId}": fixed, "{bookId}": book, "{periodId}": month, "{accountId}": income, "{moneyAccountId}": money, "{journalId}": entry, "{reconciliationId}": comparison,
		"{taxId}": tax, "{chargeId}": charge, "{billingRunId}": run, "{invoiceId}": invoice, "{paymentId}": payment, "{expenseId}": expense, "{correctionId}": correction,
		"{depositId}": deposit, "{paymentClaimId}": claim, "{meterId}": meter, "{meterReadingId}": reading, "{bankStatementId}": statement, "{bankLineId}": bankLine,
		"{payerId}": payer, "{payerDueId}": payerDue, "{payerRunId}": payerRun, "{payerBillId}": payerBill,
	}
}

// purchasingRecords puts one row into every table about buying. A name that other paths use for something
// else comes with the start of its path.
func (e *env) purchasingRecords(tenant, society uuid.UUID, books map[string]uuid.UUID, part, file uuid.UUID, by person) map[string]uuid.UUID {
	e.t.Helper()
	book, account := books["{bookId}"], books["{accountId}"]
	add := func(table, columns, values string, args ...any) uuid.UUID {
		e.t.Helper()
		return scalar[uuid.UUID](e, `INSERT INTO procurement.`+table+` (tenant_id, society_id, book_id, `+columns+`) VALUES ($1, $2, $3, `+values+`) RETURNING id`,
			append([]any{tenant, society, book}, args...)...)
	}
	e.exec(`INSERT INTO procurement.settings (tenant_id, society_id, book_id) VALUES ($1, $2, $3)`, tenant, society, book)
	e.exec(`INSERT INTO finance.budgets (tenant_id, society_id, book_id, fiscal_year_id, account_id, amount_minor, updated_by)
		SELECT $1, $2, $3, id, $4, 100, $5 FROM finance.fiscal_years WHERE book_id = $3`, tenant, society, book, account, by.ID)
	vendor := add("vendors", "name, supplies, status, created_by", "'Pumps Ltd', 'Pumps', 'approved', $4", by.ID)
	contact := add("vendor_contacts", "vendor_id, name, email", "$4, 'Vik', 'vik@pumps.test'", vendor)
	paper := add("vendor_documents", "vendor_id, kind, title, file_id, added_by", "$4, 'licence', 'Licence', $5, $6", vendor, file, by.ID)
	details := add("vendor_bank_details", "vendor_id, holder, bank_name, bank_code, account_sealed, ending, proof_file_id, created_by", "$4, 'Pumps Ltd', 'City Bank', 'CITY1', '', '1234', $5, $6", vendor, file, by.ID)
	contract := add("contracts", "vendor_id, number, title, starts_on, ends_on, value_minor, account_id, approvals_needed, file_id, created_by",
		"$4, 1, 'Pumps', '2020-01-01', '2030-01-01', 100, $5, 1, $6, $7", vendor, account, file, by.ID)
	request := add("purchase_requisitions", "number, title, reason, estimate_minor, created_by", "1, 'Seals', 'They leak.', 100, $4", by.ID)
	item := add("requisition_items", "requisition_id, position, description, unit, quantity, estimate_minor, part_id", "$4, 1, 'Seal', 'pieces', 1, 100, $5", request, part)
	asked := add("quotation_requests", "requisition_id, closes_at, created_by", "$4, now() + interval '1 day', $5", request, by.ID)
	invited := add("quotation_invitations", "request_id, vendor_id", "$4, $5", asked, vendor)
	quotation := add("quotations", "request_id, vendor_id, total_minor, by_vendor, file_id, created_by", "$4, $5, 100, true, $6, $7", asked, vendor, file, by.ID)
	e.exec(`INSERT INTO procurement.quotation_items (tenant_id, society_id, book_id, quotation_id, requisition_item_id, unit_price_minor, amount_minor) VALUES ($1, $2, $3, $4, $5, 100, 100)`, tenant, society, book, quotation, item)
	order := add("purchase_orders", "number, requisition_id, vendor_id, account_id, total_minor, deliver_by, approvals_needed, status, approved_at, created_by",
		"1, $4, $5, $6, 100, '2030-01-01', 1, 'approved', now(), $7", request, vendor, account, by.ID)
	line := add("purchase_order_items", "order_id, position, description, unit, quantity, unit_price_minor, amount_minor", "$4, 1, 'Seal', 'pieces', 1, 100, 100", order)
	receipt := add("goods_receipts", "order_id, received_on, received_by", "$4, '2026-01-05', $5", order, by.ID)
	e.exec(`INSERT INTO procurement.goods_receipt_items (tenant_id, society_id, book_id, order_id, receipt_id, order_item_id, quantity) VALUES ($1, $2, $3, $4, $5, $6, 1)`, tenant, society, book, order, receipt, line)
	bill := add("vendor_invoices", "vendor_id, order_id, vendor_number, description, billed_on, due_on, account_id, total_minor, approvals_needed, file_id, by_vendor, status, created_by",
		"$4, $5, 'A1', 'Seals', '2026-01-05', '2026-01-10', $6, 100, 1, $7, true, 'approved', $8", vendor, order, account, file, by.ID)
	payment := add("vendor_payments", "invoice_id, paid_on, amount_minor, method, money_account_id, created_by", "$4, '2026-01-06', 100, 'cash', $5, $6", bill, books["{moneyAccountId}"], by.ID)
	return map[string]uuid.UUID{
		"{vendorId}": vendor, "{contactId}": contact, "/vendor-documents/{documentId}": paper, "/vendor-portal/documents/{documentId}": paper, "{bankDetailsId}": details,
		"/vendor-contracts/{contractId}": contract, "/vendor-portal/contracts/{contractId}": contract, "{requisitionId}": request, "{quotationRequestId}": asked, "{invitationId}": invited,
		"{quotationId}": quotation, "/purchase-orders/{orderId}": order, "/vendor-portal/orders/{orderId}": order, "{billId}": bill, "/vendor-payments/{paymentId}": payment,
	}
}

// staffRecords puts one row into every table about staff.
func (e *env) staffRecords(tenant, society, file uuid.UUID, by person) map[string]uuid.UUID {
	e.t.Helper()
	add := func(table, columns, values string, args ...any) uuid.UUID {
		e.t.Helper()
		return scalar[uuid.UUID](e, `INSERT INTO hr.`+table+` (tenant_id, society_id, `+columns+`) VALUES ($1, $2, `+values+`) RETURNING id`, append([]any{tenant, society}, args...)...)
	}
	employee := add("employees", "number, name, job_title, kind, joined_on, created_by", "1, 'Gopal', 'Gardener', 'full_time', '2020-01-01', $3", by.ID)
	add("pay_rates", "employee_id, from_on, monthly_minor, created_by", "$3, '2020-01-01', 100, $4", employee, by.ID)
	paper := add("employee_documents", "employee_id, kind, title, file_id, added_by", "$3, 'contract', 'Contract', $4, $5", employee, file, by.ID)
	shift := add("shifts", "employee_id, starts_at, ends_at, created_by", "$3, '2030-01-01 08:00Z', '2030-01-01 16:00Z', $4", employee, by.ID)
	event := add("attendance_events", "employee_id, kind, happened_at, source, note, recorded_by", "$3, 'in', '2026-01-05 08:00Z', 'supervisor', 'No phone', $4", employee, by.ID)
	wrong := add("attendance_events", "employee_id, kind, happened_at, source, note, recorded_by", "$3, 'out', '2026-01-05 16:00Z', 'supervisor', 'No phone', $4", employee, by.ID)
	e.exec(`INSERT INTO hr.attendance_cancellations (tenant_id, society_id, event_id, reason, cancelled_by) VALUES ($1, $2, $3, 'Wrong', $4)`, tenant, society, wrong, by.ID)
	kind := add("leave_types", "name, paid", "'Casual', true")
	leave := add("leave_requests", "employee_id, leave_type_id, first_day, last_day, days, created_by", "$3, $4, '2030-02-01', '2030-02-02', 2, $5", employee, kind, by.ID)
	run := add("payroll_runs", "month, created_by", "'2026-01-01', $3", by.ID)
	record := add("payroll_records", "run_id, employee_id, job_title, days_expected, days_present, paid_leave, unpaid_leave, monthly_minor", "$3, $4, 'Gardener', 26, 26, 0, 0, 100", run, employee)
	return map[string]uuid.UUID{
		"{employeeId}": employee, "/employee-documents/{documentId}": paper, "/staff-shifts/{shiftId}": shift, "/attendance-events/{eventId}": event,
		"{leaveTypeId}": kind, "{leaveRequestId}": leave, "{payrollRunId}": run, "{payrollRecordId}": record,
	}
}

// client is one browser.
type client struct {
	e      *env
	jar    *cookiejar.Jar
	header http.Header
	secret string // Of the authenticator app, once enrolled.
	used   string // The code that completed the enrolment.
}

func (e *env) client() *client {
	jar, _ := cookiejar.New(nil)
	return &client{e: e, jar: jar, header: http.Header{"Sec-Fetch-Site": {"same-origin"}}}
}

type response struct {
	t      *testing.T
	status int
	header http.Header
	body   []byte
}

func (c *client) do(method, path string, body any) response {
	c.e.t.Helper()
	var b []byte
	if body != nil {
		var err error
		b, err = json.Marshal(body)
		must(c.e.t, err)
	}
	return c.raw(method, path, b)
}

func (c *client) raw(method, path string, body []byte) response {
	c.e.t.Helper()
	contentType := ""
	if body != nil {
		contentType = "application/json"
	}
	return c.send(method, path, contentType, body)
}

// upload sends a file the way a browser form does.
func (c *client) upload(method, path, name string, content []byte) response {
	c.e.t.Helper()
	var b bytes.Buffer
	form := multipart.NewWriter(&b)
	part, err := form.CreateFormFile("file", name)
	must(c.e.t, err)
	_, err = part.Write(content)
	must(c.e.t, err)
	must(c.e.t, form.Close())
	return c.send(method, path, form.FormDataContentType(), b.Bytes())
}

func (c *client) send(method, path, contentType string, body []byte) response {
	t := c.e.t
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, c.e.http.URL+"/api/v1"+path, bytes.NewReader(body))
	must(t, err)
	maps.Copy(req.Header, c.header)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := (&http.Client{Jar: c.jar}).Do(req)
	must(t, err)
	b, err := io.ReadAll(res.Body)
	must(t, err)
	_ = res.Body.Close()

	// Methods and paths outside the contract have nothing to be checked against.
	// Every call can be one too many, which the contract says once for all of them.
	if res.StatusCode != http.StatusMethodNotAllowed && !strings.Contains(string(b), "TOO_MANY_REQUESTS") && !strings.Contains(string(b), "This address does not exist") {
		res.Body = io.NopCloser(bytes.NewReader(b))
		if ok, problems := contract.ValidateHttpResponse(req, res); !ok {
			for _, p := range problems {
				t.Errorf("%s %s → %d breaks the contract: %s: %s %v", method, path, res.StatusCode, p.Message, p.Reason, p.SchemaValidationErrors)
				t.Logf("the answer: %.300s", b)
			}
		}
	}
	return response{t: t, status: res.StatusCode, header: res.Header, body: b}
}

func (r response) want(status int) response {
	r.t.Helper()
	if r.status != status {
		r.t.Fatalf("got %d, want %d: %s", r.status, status, r.body)
	}
	return r
}

func (r response) wantCode(status int, code string) response {
	r.t.Helper()
	r.want(status)
	var e struct{ Error struct{ Code string } }
	must(r.t, json.Unmarshal(r.body, &e))
	if e.Error.Code != code {
		r.t.Fatalf("got code %s, want %s: %s", e.Error.Code, code, r.body)
	}
	return r
}

// data decodes the "data" member.
func data[T any](r response) T {
	r.t.Helper()
	var out struct{ Data T }
	must(r.t, json.Unmarshal(r.body, &out))
	return out.Data
}

type me struct {
	User struct {
		ID uuid.UUID `json:"id"`
	} `json:"user"`
	Context struct {
		Kind      string     `json:"kind"`
		TenantID  *uuid.UUID `json:"tenant_id"`
		SocietyID *uuid.UUID `json:"society_id"`
		ReadOnly  bool       `json:"read_only"`
	} `json:"context"`
	Roles       []string `json:"roles"`
	Permissions []string `json:"permissions"`
	MFA         struct{ Enrolled, Verified, Needed bool }
}

type created struct {
	ID uuid.UUID `json:"id"`
}

func (c *client) login(p person) response {
	c.e.t.Helper()
	return c.do("POST", "/auth/login", map[string]string{"email": p.Email, "password": password})
}

// signIn logs in, and sets up two-step verification when a role needs it.
func (e *env) signIn(p person) *client {
	e.t.Helper()
	c := e.client()
	c.login(p).want(200)
	// Asked of the database, because a person with several workspaces has not entered one yet.
	if scalar[bool](e, `SELECT EXISTS (SELECT 1 FROM iam.role_assignments a JOIN iam.roles r ON r.id = a.role_id
		WHERE a.user_id = (SELECT id FROM identity.users WHERE lower(primary_email) = lower($1)) AND r.requires_mfa)`, p.Email) {
		c.enrol()
		// The email about it has a test of its own, and would be in the way of others.
		e.exec(`DELETE FROM integrations.outbox_events WHERE event_type = 'identity.second_step_added'`)
	}
	return c
}

func (c *client) enrol(with ...string) []string {
	c.e.t.Helper()
	out := data[struct{ Secret string }](c.do("POST", "/auth/mfa/enrol", map[string]string{"password": append(with, password)[0]}).want(200))
	c.secret = out.Secret
	c.used = c.code(0)
	return data[struct {
		Codes []string `json:"recovery_codes"`
	}](c.verify(c.used).want(200)).Codes
}

// code is what the authenticator app shows, offset by a number of 30-second periods.
func (c *client) code(offset int) string {
	c.e.t.Helper()
	code, err := totp.GenerateCode(c.secret, time.Now().Add(time.Duration(offset)*30*time.Second))
	must(c.e.t, err)
	return code
}

func (c *client) verify(code string) response {
	c.e.t.Helper()
	return c.do("POST", "/auth/mfa/verify", map[string]string{"code": code})
}

func (c *client) enter(kind string, tenant, society *uuid.UUID) response {
	c.e.t.Helper()
	return c.do("POST", "/me/contexts/switch", map[string]any{"kind": kind, "tenant_id": tenant, "society_id": society})
}

func (c *client) cookie(name string) string {
	u, _ := url.Parse(c.e.http.URL + "/api/v1/auth/x")
	for _, ck := range c.jar.Cookies(u) {
		if ck.Name == name {
			return ck.Value
		}
	}
	return ""
}

// withCookies is a second browser holding copies of this one's cookies.
func (c *client) copy() *client {
	d := c.e.client()
	u, _ := url.Parse(c.e.http.URL + "/api/v1/auth/x")
	d.jar.SetCookies(u, []*http.Cookie{
		{Name: "cos_access", Value: c.cookie("cos_access"), Path: "/api/v1"},
		{Name: "cos_refresh", Value: c.cookie("cos_refresh"), Path: "/api/v1/auth"},
	})
	d.secret = c.secret
	return d
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// sealed encrypts a number for the only person who gave one.
func (e *env) sealed(number string) []byte {
	e.t.Helper()
	box, err := secure.NewBox(bytes.Repeat([]byte{1}, 32))
	must(e.t, err)
	society, user := scalar[uuid.UUID](e, `SELECT society_id FROM communications.phones`), scalar[uuid.UUID](e, `SELECT user_id FROM communications.phones`)
	return box.Seal([]byte(number), append(society[:], user[:]...))
}
