package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pradiptac/socman/backend/internal/platform/secure"
)

// The targets of blueprint §20.5 for ordinary requests. Reports and bills for a whole society may take longer.
const (
	target95, target99 = 500 * time.Millisecond, 1500 * time.Millisecond
	heavy99            = 10 * time.Second
	warmUp             = 20 * time.Second
	perRole            = 20 // Of 20 people 17 live there, one is a guard, one keeps the accounts, one runs the maintenance.
)

type person struct {
	t                              *test
	kind                           string
	token                          string
	society, unit, gate, book, bnk uuid.UUID
	category                       uuid.UUID
	inside                         []string
}

type test struct {
	o      options
	http   *http.Client
	mu     sync.Mutex
	took   map[string][]time.Duration
	failed map[string]int
	paid   []string // References of payments that the API confirmed.
	on     atomic.Bool
}

func use(ctx context.Context, admin *pgxpool.Pool, o options) error {
	t := &test{o: o, took: map[string][]time.Duration{}, failed: map[string]int{}, http: &http.Client{
		Timeout: 30 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: o.people, MaxConnsPerHost: 0},
	}}
	people, err := t.crowd(ctx, admin)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, warmUp+o.length)
	defer cancel()
	var wg sync.WaitGroup
	for i, p := range people {
		wg.Go(func() {
			// They arrive one after another, and are all there for a while before anything is measured.
			if !wait(ctx, time.Duration(i)*warmUp/2/time.Duration(len(people))) {
				return
			}
			if p.kind == "guard" {
				p.post(ctx, "/gates/"+p.gate.String()+"/shifts", nil, nil, http.StatusConflict)
			}
			for {
				p.page(ctx)
				if !wait(ctx, time.Duration(rand.ExpFloat64()*float64(o.think))) { //nolint:gosec // Only spreads the load.
					return
				}
			}
		})
	}
	if wait(ctx, warmUp) {
		t.on.Store(true)
	}
	<-ctx.Done()
	wg.Wait()
	return errors.Join(t.report(), t.kept(context.WithoutCancel(ctx), admin))
}

func wait(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// crowd signs people in without their passwords: checking a password is slow on purpose, and nobody signs
// in a thousand people in ten seconds.
func (t *test) crowd(ctx context.Context, admin *pgxpool.Pool) ([]*person, error) {
	rows, err := admin.Query(ctx, `
	WITH s AS (SELECT s.id, s.tenant_id, right(s.code, 3) AS n, row_number() OVER (ORDER BY md5(s.code)) - 1 AS pos, count(*) OVER () AS societies
	  FROM platform.societies s WHERE code LIKE 'load-%'),
	who AS (SELECT i, CASE i % $2 WHEN 0 THEN 'guard' WHEN 1 THEN (ARRAY['accountant', 'treasurer', 'admin'])[1 + i / $2 % 3] WHEN 2 THEN 'maintenance' ELSE 'resident' END AS kind FROM generate_series(0, $1 - 1) i)
	SELECT who.kind, u.id, s.tenant_id, s.id, g.id, b.id, m.id, c.id, COALESCE(l.unit_id, (SELECT id FROM property.units WHERE society_id = s.id LIMIT 1))
	FROM who JOIN s ON s.pos = (who.i / $2 + who.i % $2 * 50) % s.societies
	JOIN identity.users u ON u.primary_email = who.kind || CASE who.kind WHEN 'resident' THEN (1 + who.i % 240)::text ELSE '' END || '@s' || s.n || '.example.com'
	JOIN security.gates g ON g.society_id = s.id JOIN finance.books b ON b.society_id = s.id JOIN finance.money_accounts m ON m.book_id = b.id AND m.kind = 'bank'
	JOIN maintenance.categories c ON c.society_id = s.id AND c.name = 'Water'
	LEFT JOIN LATERAL (SELECT unit_id FROM property.current_links WHERE user_id = u.id LIMIT 1) l ON true`, t.o.people, perRole)
	if err != nil {
		return nil, err
	}
	var people []*person
	batch := &pgx.Batch{}
	var user, tenant uuid.UUID
	p := person{}
	_, err = pgx.ForEachRow(rows, []any{&p.kind, &user, &tenant, &p.society, &p.gate, &p.book, &p.bnk, &p.category, &p.unit}, func() error {
		who, token, hash := p, "", []byte(nil)
		token, hash = secure.NewToken()
		who.t, who.token = t, token
		people = append(people, &who)
		batch.Queue(`INSERT INTO identity.sessions (user_id, access_token_hash, access_expires_at, expires_at, mfa_verified_at, active_context, active_tenant_id, active_society_id)
			VALUES ($1, $2, now() + interval '3 hours', now() + interval '3 hours', now(), 'society', $3, $4)`, user, hash, tenant, p.society)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(people) != t.o.people {
		return nil, fmt.Errorf("found %d people, not %d", len(people), t.o.people)
	}
	return people, admin.SendBatch(ctx, batch).Close()
}

var ids = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f-]{27}|\?.*`)

// call measures one request. What does not answer as expected counts as failed, with what it said.
func (p *person) call(ctx context.Context, method, path string, in, out any, key string, also ...int) bool {
	name := method + " " + ids.ReplaceAllString(path, "…")
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			panic(err)
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.t.o.url+"/api/v1"+path, body) //nolint:gosec // The address is the caller's own.
	if err != nil {
		panic(err)
	}
	req.Header.Set("Cookie", "cos_access="+p.token)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	began := time.Now()
	res, err := p.t.http.Do(req) //nolint:gosec // The address is the caller's own.
	if err != nil {
		if ctx.Err() == nil {
			p.t.note(name, time.Since(began), "no answer")
		}
		return false
	}
	defer res.Body.Close() //nolint:errcheck // Only read.
	b, err := io.ReadAll(res.Body)
	if ctx.Err() != nil {
		return false
	}
	good := err == nil && res.StatusCode < 300
	problem := ""
	if !good && !slices.Contains(also, res.StatusCode) {
		problem = fmt.Sprintf("%d %.100s", res.StatusCode, b)
	}
	p.t.note(name, time.Since(began), problem)
	if good && out != nil {
		if err := json.Unmarshal(b, &struct {
			Data any `json:"data"`
		}{out}); err != nil {
			p.t.note(name, 0, "not JSON")
			return false
		}
	}
	return good
}

func (t *test) note(name string, took time.Duration, problem string) {
	if !t.on.Load() && problem == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.took[name] = append(t.took[name], took)
	if problem != "" {
		t.failed[name+": "+problem]++
	}
}

func (p *person) get(ctx context.Context, path string, out ...any) bool {
	var to any
	if len(out) > 0 {
		to = out[0]
	}
	return p.call(ctx, http.MethodGet, path, nil, to, "")
}

func (p *person) post(ctx context.Context, path string, in any, out any, also ...int) bool {
	return p.call(ctx, http.MethodPost, path, in, out, uuid.NewString(), also...)
}

type list []struct {
	ID string `json:"id"`
}

// page is what one person does before they think again. A screen asks for several things at once.
func (p *person) page(ctx context.Context) {
	at, book, dice := "/societies/"+p.society.String(), "/books/"+p.book.String(), rand.IntN(100) //nolint:gosec // Not a secret.
	together := func(paths ...string) {
		var wg sync.WaitGroup
		for _, path := range paths {
			wg.Go(func() { p.get(ctx, path) })
		}
		wg.Wait()
	}
	today := time.Now().Format(time.DateOnly)
	switch p.kind {
	case "guard":
		p.guard(ctx, dice)
	case "resident":
		switch {
		case dice < 45:
			together("/me", "/notifications/unread", at+"/notices", at+"/dues?mine=true", at+"/visits", at+"/tickets")
		case dice < 60:
			var waiting list
			if p.get(ctx, at+"/visits?waiting=true", &waiting) {
				for _, v := range waiting {
					// Someone else of the household, or the guard, may have been faster.
					p.post(ctx, "/visits/"+v.ID+"/approve", map[string]any{}, nil, http.StatusConflict)
				}
			}
		case dice < 72:
			var bills list
			if p.get(ctx, book+"/invoices?mine=true", &bills) && len(bills) > 0 {
				p.get(ctx, "/invoices/"+bills[0].ID)
			}
		case dice < 82:
			together("/notifications", at+"/visitor-passes", at+"/directory")
		case dice < 90:
			p.post(ctx, "/units/"+p.unit.String()+"/visitor-passes", map[string]any{
				"visitor_name": "Guest of the test", "purpose": "guest", "single_use": true, "first_day": today, "last_day": today, "from_minute": 0, "until_minute": 1440,
			}, nil)
		case dice < 93:
			p.post(ctx, at+"/tickets", map[string]any{"category_id": p.category, "priority": "normal", "title": "The tap drips", "description": "In the kitchen.", "unit_id": p.unit}, nil)
		default:
			together(at+"/documents", at+"/tickets", "/me/resident")
		}
	case "maintenance":
		together("/notifications/unread", at+"/tickets?state=open", at+"/assets")
	case "admin":
		if dice < 50 {
			together("/me", at+"/units", at+"/residents", at+"/gate-events")
		} else {
			together("/audit/events", at+"/reports/visitors", "/notifications/unread")
		}
	default:
		switch {
		case dice < 40:
			together("/me", book+"/invoices", book+"/payments")
		case dice < 55 && p.kind == "accountant":
			p.pay(ctx, today)
		case dice < 60 && p.kind == "accountant":
			var run struct {
				ID string `json:"id"`
			}
			month := time.Now().UTC().Format("2006-01") + "-01"
			if p.post(ctx, book+"/billing-runs", map[string]any{"month": month, "issue_on": today}, &run, http.StatusConflict, http.StatusUnprocessableEntity) {
				p.post(ctx, "/billing-runs/"+run.ID+"/submit", map[string]any{}, nil)
			}
		case dice < 80:
			together(book+"/accounts", book+"/journals", at+"/dues")
		case dice < 90:
			together(book + "/trial-balance?until=" + today)
		default:
			together(at+"/reports/dues", at+"/reports/collection")
		}
	}
}

// pay sends the same payment three times at once, as a bad connection would. It must count once.
func (p *person) pay(ctx context.Context, today string) {
	reference, sure := "LOAD "+uuid.NewString()[:13], atomic.Bool{}
	in := map[string]any{"unit_id": p.unit, "payer": "Payer of the test", "money_account_id": p.bnk, "method": "upi", "reference": reference, "received_on": today, "amount_minor": 50_000}
	key := uuid.NewString()
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			if p.call(ctx, http.MethodPost, "/books/"+p.book.String()+"/payments", in, nil, key, http.StatusConflict) {
				sure.Store(true)
			}
		})
	}
	wg.Wait()
	if sure.Load() {
		p.t.mu.Lock()
		p.t.paid = append(p.t.paid, reference)
		p.t.mu.Unlock()
	}
}

func (p *person) guard(ctx context.Context, dice int) {
	gate := "/gates/" + p.gate.String()
	p.get(ctx, gate+"/desk")
	switch {
	case dice < 40:
		p.get(ctx, fmt.Sprintf("%s/units?search=A-%d0", gate, 1+dice%9))
		var visit struct {
			ID string `json:"id"`
		}
		if p.post(ctx, gate+"/walk-ins", map[string]any{"unit_id": p.unit, "visitor_name": "Courier of the test", "purpose": "delivery"}, &visit) &&
			p.post(ctx, gate+"/entries", map[string]any{"visit_id": visit.ID}, nil, http.StatusConflict, http.StatusUnprocessableEntity) {
			p.inside = append(p.inside, visit.ID)
		}
	case dice < 60 && len(p.inside) > 0:
		p.post(ctx, gate+"/exits", map[string]any{"visit_id": p.inside[0]}, nil)
		p.inside = p.inside[1:]
	case dice < 75:
		p.post(ctx, gate+"/checks", map[string]any{"code": "123456"}, nil, http.StatusTooManyRequests, http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusConflict)
	default:
		p.get(ctx, gate+"/parcels")
	}
}

func (t *test) report() error {
	at := func(d []time.Duration, share float64) time.Duration {
		return d[min(len(d)-1, int(share*float64(len(d))))].Round(time.Millisecond)
	}
	names := make([]string, 0, len(t.took))
	var ordinary []time.Duration
	total := 0
	for name, d := range t.took {
		slices.Sort(d)
		names = append(names, name)
		total += len(d)
		if !slow(name) {
			ordinary = append(ordinary, d...)
		}
	}
	if len(ordinary) == 0 {
		return errors.New("nothing was measured")
	}
	slices.Sort(ordinary)
	slices.SortFunc(names, func(a, b string) int { return int(at(t.took[b], .95) - at(t.took[a], .95)) })
	fmt.Printf("| Request | How many | p50 | p95 | p99 |\n|---|---:|---:|---:|---:|\n")
	var errs []error
	for _, name := range names {
		d := t.took[name]
		fmt.Printf("| %s | %d | %s | %s | %s |\n", name, len(d), at(d, .5), at(d, .95), at(d, .99))
		if slow(name) && at(d, .99) > heavy99 {
			errs = append(errs, fmt.Errorf("%s is slower than %s", name, heavy99))
		}
	}
	failures := 0
	for what, n := range t.failed {
		failures += n
		fmt.Printf("failed %d times: %s\n", n, what)
	}
	fmt.Printf("\n%d people, %d requests in %s (%.0f in a second), %d failed. Ordinary requests: p50 %s, p95 %s, p99 %s\n", t.o.people, total, t.o.length,
		float64(total)/t.o.length.Seconds(), failures, at(ordinary, .5), at(ordinary, .95), at(ordinary, .99))
	if at(ordinary, .95) > target95 || at(ordinary, .99) > target99 {
		errs = append(errs, fmt.Errorf("the targets are %s and %s", target95, target99))
	}
	// The target is 99.9 %.
	if failures*1000 > total {
		errs = append(errs, errors.New("more than one request in a thousand failed"))
	}
	if !t.o.strict {
		return nil
	}
	return errors.Join(errs...)
}

func slow(name string) bool {
	return strings.Contains(name, "/reports/") || strings.Contains(name, "/billing-runs") || strings.Contains(name, "-balance")
}

// kept looks whether the books are right after all of this.
func (t *test) kept(ctx context.Context, admin *pgxpool.Pool) error {
	var twice, found, crooked, wrong int
	err := admin.QueryRow(ctx, `SELECT
	  (SELECT count(*) FROM (SELECT FROM finance.payments WHERE reference LIKE 'LOAD %' GROUP BY reference HAVING count(*) > 1) x),
	  (SELECT count(DISTINCT reference) FROM finance.payments WHERE reference = ANY ($1)),
	  (SELECT count(*) FROM (SELECT FROM finance.journal_lines l JOIN finance.journals j ON j.id = l.journal_id AND j.status = 'posted'
	     WHERE l.journal_id IN (SELECT id FROM finance.journals WHERE posted_at > now() - interval '2 hours') GROUP BY l.journal_id HAVING sum(debit_minor) <> sum(credit_minor)) x),
	  (SELECT count(*) FROM (SELECT FROM finance.payments p LEFT JOIN finance.allocations a ON a.payment_id = p.id WHERE p.reference LIKE 'LOAD %'
	     GROUP BY p.id HAVING p.allocated_minor <> COALESCE(sum(a.amount_minor), 0)) x)`, t.paid).Scan(&twice, &found, &crooked, &wrong)
	if err != nil {
		return err
	}
	fmt.Printf("%d payments were confirmed, each sent three times. Recorded twice: %d. Lost: %d. Entries out of balance: %d. Wrongly used: %d\n",
		len(t.paid), twice, len(t.paid)-found, crooked, wrong)
	if twice+len(t.paid)-found+crooked+wrong > 0 {
		return errors.New("the books are wrong")
	}
	return nil
}
