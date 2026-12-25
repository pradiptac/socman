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
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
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
	"github.com/pradiptac/socman/backend/internal/identity"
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
	log    *bytes.Buffer
}

func newEnv(t *testing.T) *env {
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
	cfg := config.Config{Env: "test", PublicURL: public, EncryptionKey: bytes.Repeat([]byte{1}, 32)}
	buf := &bytes.Buffer{}
	log := slog.New(slog.NewTextHandler(&lockedWriter{w: buf}, nil))
	srv, err := server.New(cfg, db, hasher, log)
	must(t, err)
	handler, err := srv.Handler()
	must(t, err)
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	box, err := secure.NewBox(cfg.EncryptionKey)
	must(t, err)
	mb := &mailbox{}
	runner := outbox.NewRunner(db, nil, identity.NewService(db, hasher, box, public).Handlers(mb), log)
	return &env{t: t, owner: owner, db: db, server: srv, http: ts, mail: mb, runner: runner, log: buf}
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

// work handles every waiting event, as the worker would.
func (e *env) work() {
	e.t.Helper()
	rows, err := e.owner.Query(e.t.Context(), `SELECT id FROM integrations.outbox_events WHERE processed_at IS NULL ORDER BY occurred_at`)
	must(e.t, err)
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	must(e.t, err)
	for _, id := range ids {
		must(e.t, e.runner.Handle(e.t.Context(), id, false))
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

// client is one browser.
type client struct {
	e      *env
	jar    *cookiejar.Jar
	header http.Header
	secret string // Of the authenticator app, once enrolled.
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
	t := c.e.t
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, c.e.http.URL+"/api/v1"+path, bytes.NewReader(body))
	must(t, err)
	maps.Copy(req.Header, c.header)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := (&http.Client{Jar: c.jar}).Do(req)
	must(t, err)
	b, err := io.ReadAll(res.Body)
	must(t, err)
	_ = res.Body.Close()

	// Methods and paths outside the contract have nothing to be checked against.
	if res.StatusCode != http.StatusMethodNotAllowed && !strings.Contains(string(b), "This address does not exist") {
		res.Body = io.NopCloser(bytes.NewReader(b))
		if ok, problems := contract.ValidateHttpResponse(req, res); !ok {
			for _, p := range problems {
				t.Errorf("%s %s → %d breaks the contract: %s: %s %v", method, path, res.StatusCode, p.Message, p.Reason, p.SchemaValidationErrors)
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
	}
	return c
}

func (c *client) enrol() []string {
	c.e.t.Helper()
	out := data[struct{ Secret string }](c.do("POST", "/auth/mfa/enrol", map[string]string{"password": password}).want(200))
	c.secret = out.Secret
	return data[struct {
		Codes []string `json:"recovery_codes"`
	}](c.verify(c.code(0)).want(200)).Codes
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
