package tests

import (
	"io"
	"maps"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/hibiken/asynq"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/pradiptac/socman/backend/internal/auditcopy"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/config"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/server"
)

// Metrics that other programs export. An alert on a name that nobody exports would stay silent for ever.
var foreign = regexp.MustCompile(`^(up|probe_|pg_|redis_|node_|communityos_backup_|api:|website:|ALERTS)`)

// TestAlertsReadWhatWeExport compares the names in the alerts and on the dashboard with what the api and the worker
// really tell.
func TestAlertsReadWhatWeExport(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	redis, err := asynq.ParseRedisURI(os.Getenv("TEST_REDIS_URL"))
	must(t, err)
	queue := asynq.NewInspector(redis)
	defer func() { _ = queue.Close() }()
	client := asynq.NewClient(redis)
	defer func() { _ = client.Close() }()
	copies, err := auditcopy.New(e.db, config.AuditStorage{Endpoint: storageURL, Bucket: "x", AccessKey: "x", SecretKey: "x", KeepDays: 1}, discardLog)
	must(t, err)
	runner := outbox.NewRunner(e.db, client, e.jobs.Handlers, discardLog)
	worker := server.NewWorkerMetrics(e.db, queue, discardLog, copies, runner.Collector())

	p := e.person("rita")
	e.client().do("POST", "/auth/login", object{"email": p.Email, "password": "wrong"}).want(401)
	id := e.requestReset(p)
	_, err = runner.RelayOnce(ctx)
	must(t, err)
	must(t, runner.Handle(ctx, id, false))
	worker.Probe(ctx, e.jobs.Services)
	worker.Probe(ctx, map[string]func(contextT) error{"nowhere": func(contextT) error { return io.EOF }})

	all := ""
	for _, r := range []*prometheus.Registry{worker.Registry, e.server.Registry()} {
		out := httptest.NewRecorder()
		server.OpsHandler(r, e.db.Ping, discardLog).ServeHTTP(out, httptest.NewRequest("GET", "/metrics", nil))
		all += out.Body.String()
	}
	for _, want := range []string{
		`dependency_up{name="storage"} 1`, `dependency_up{name="nowhere"} 0`, "failed_sign_ins_recent 1", "audit_copy_configured 1",
		`event_handling_seconds_count{outcome="done",type="identity.password_reset_requested"} 1`, "outbox_unpublished_events 0",
		`http_request_duration_seconds_count{method="POST",route="/auth/login",status="401"} 1`, `db_pool_connections{state="busy"}`, `queue_tasks{state="pending"}`,
	} {
		if !strings.Contains(all, want) {
			t.Errorf("nobody tells %s", want)
		}
	}

	// These appear only after something happened that this test cannot arrange.
	known := map[string]bool{"repeated_work_last_success_timestamp_seconds": true, "password_leak_checks_total": true}
	for _, m := range regexp.MustCompile(`(?m)^# TYPE (\S+) (\S+)`).FindAllStringSubmatch(all, -1) {
		known[m[1]] = true
		if m[2] == "histogram" {
			known[m[1]+"_count"], known[m[1]+"_bucket"] = true, true
		}
	}
	reads := map[string]bool{}
	for file, line := range map[string]*regexp.Regexp{
		"rules.yml":                           regexp.MustCompile(`(?ms)^        expr: (.*?)\n        (?:for|labels):`),
		"grafana/dashboards/communityos.json": regexp.MustCompile(`"expr": "((?:[^"\\]|\\.)*)"`),
	} {
		text, err := os.ReadFile("../../infrastructure/monitoring/" + file)
		must(t, err)
		found := line.FindAllStringSubmatch(string(text), -1)
		if len(found) < 20 {
			t.Fatalf("%s: found only %d expressions", file, len(found))
		}
		for _, m := range found {
			// Labels and words of the language are no metrics.
			expr := regexp.MustCompile(`\{[^}]*\}|\b(by|on) \([^)]*\)|\[[^\]]*\]`).ReplaceAllString(m[1], " ")
			for _, name := range regexp.MustCompile(`[a-zA-Z_][a-zA-Z0-9_:]*_[a-zA-Z0-9_:]*|\bup\b`).FindAllString(expr, -1) {
				if !foreign.MatchString(name) && !slices.Contains([]string{"histogram_quantile", "predict_linear", "avg_over_time"}, name) {
					reads[name] = true
				}
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(reads)) {
		if !known[name] {
			t.Errorf("%s is read, but nobody tells it", name)
		}
	}
	if len(reads) < 12 {
		t.Errorf("found only %v", reads)
	}
}

// TestQueueThatForgets is for the day on which Redis starts again without its memory.
func TestQueueThatForgets(t *testing.T) {
	t.Parallel()
	redis, err := asynq.ParseRedisURI(os.Getenv("TEST_REDIS_URL"))
	must(t, err)
	opt, _ := redis.(asynq.RedisClientOpt)
	opt.DB++ // Another test has a worker on the first one, which would take the work away.
	redis = opt
	client, queue := asynq.NewClient(redis), asynq.NewInspector(redis)
	defer func() { _, _ = client.Close(), queue.Close() }()
	e := newEnv(t)
	id := e.requestReset(e.person("rita"))
	runner := outbox.NewRunner(e.db, client, e.jobs.Handlers, discardLog)
	relay := func(want int) {
		t.Helper()
		if n, err := runner.RelayOnce(t.Context()); err != nil || n != want {
			t.Fatalf("relayed %d, %v", n, err)
		}
	}
	watch := func() {
		must(t, e.db.SystemTx(t.Context(), func(q *dbgen.Queries) error { return e.jobs.Watch(t.Context(), q) }))
	}
	relay(1)
	watch()
	relay(0) // It may still be under way.
	e.exec(`UPDATE integrations.outbox_events SET published_at = now() - interval '16 minutes'`)
	watch()
	relay(1) // The queue still knows it, and takes no second copy.
	if _, err := queue.GetTaskInfo("default", id.String()+":0"); err != nil {
		t.Fatal(err)
	}
	must(t, queue.DeleteTask("default", id.String()+":0"))
	e.exec(`UPDATE integrations.outbox_events SET published_at = now() - interval '16 minutes'`)
	watch()
	relay(1)
	must(t, queue.DeleteTask("default", id.String()+":0")) // It is there again. Fails if it is not.
	must(t, runner.Handle(t.Context(), id, false))
	e.exec(`UPDATE integrations.outbox_events SET published_at = now() - interval '16 minutes'`)
	watch()
	relay(0)
}
