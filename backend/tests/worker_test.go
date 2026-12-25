package tests

import (
	"errors"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/identity"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
)

func (e *env) requestReset(p person) uuid.UUID {
	e.t.Helper()
	e.client().do("POST", "/auth/password/forgot", map[string]string{"email": p.Email}).want(202)
	return scalar[uuid.UUID](e, `SELECT id FROM integrations.outbox_events ORDER BY occurred_at DESC LIMIT 1`)
}

func TestEventIsHandledOnce(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	id := e.requestReset(e.person("rita"))
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if err := e.runner.Handle(t.Context(), id, false); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if len(e.mail.messages) != 1 {
		t.Errorf("sent %d emails, want 1", len(e.mail.messages))
	}
}

func TestFailuresAreKeptAndReplayable(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	ctx := t.Context()
	id := e.requestReset(e.person("rita"))
	e.mail.fail = errors.New("mail server is down")
	if e.runner.Handle(ctx, id, false) == nil {
		t.Fatal("the failure was hidden from the queue")
	}
	if outbox.Replay(ctx, e.db, id) == nil {
		t.Error("an event that is still being retried was replayed")
	}
	if e.runner.Handle(ctx, id, true) == nil {
		t.Fatal("the failure was hidden from the queue")
	}
	got := scalar[string](e, `SELECT attempts || ' ' || last_error || ' ' || (dead_lettered_at IS NOT NULL) FROM integrations.outbox_events WHERE id = $1`, id)
	if got != "2 mail server is down true" {
		t.Errorf("unexpected record: %s", got)
	}
	if n := scalar[int](e, `SELECT count(*) FROM identity.password_links`); n != 0 {
		t.Errorf("%d links were left by failed attempts", n)
	}

	e.mail.fail = nil
	must(t, outbox.Replay(ctx, e.db, id))
	must(t, e.runner.Handle(ctx, id, false))
	if len(e.mail.messages) != 1 {
		t.Errorf("sent %d emails after the replay, want 1", len(e.mail.messages))
	}
}

func TestUnknownEventIsNotDropped(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	id := scalar[uuid.UUID](e, `INSERT INTO integrations.outbox_events (aggregate_type, aggregate_id, event_type) VALUES ('x', gen_random_uuid(), 'mystery') RETURNING id`)
	if e.runner.Handle(t.Context(), id, true) == nil {
		t.Fatal("an event without a handler was accepted")
	}
}

func TestTenantHandlerSeesOnlyItsTenant(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a, b := e.tenant("aaa"), e.tenant("bbb")
	e.society(a, "one")
	e.society(b, "two")
	id := scalar[uuid.UUID](e, `INSERT INTO integrations.outbox_events (tenant_id, aggregate_type, aggregate_id, event_type) VALUES ($1, 'x', $1, 'probe') RETURNING id`, a)
	ran := false
	runner := outbox.NewRunner(e.db, nil, map[string]outbox.Handler{"probe": {
		Run: func(ctx contextT, q *dbgen.Queries, _ dbgen.IntegrationsOutboxEvent) error {
			ran = true
			if _, err := q.GetTenant(ctx, b); err == nil {
				t.Error("the handler can read another tenant")
			}
			_, err := q.GetTenant(ctx, a)
			return err
		},
	}}, discardLog)
	must(t, runner.Handle(t.Context(), id, false))
	if !ran {
		t.Error("the handler did not run")
	}
}

func TestSecretsStayOutOfTheLog(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	p := e.person("rita")
	c := e.signIn(p)
	e.requestReset(p)
	e.work()
	for name, secret := range map[string]string{
		"password": password, "access token": c.cookie("cos_access"),
		"refresh token": c.cookie("cos_refresh"), "email": p.Email, "link": e.mail.lastLink(t),
	} {
		if strings.Contains(e.log.String(), secret) {
			t.Errorf("the %s is in the log", name)
		}
	}
}

// TestRelayThroughRedis covers the whole path. It needs TEST_REDIS_URL.
func TestRelayThroughRedis(t *testing.T) {
	t.Parallel()
	addr := os.Getenv("TEST_REDIS_URL")
	if addr == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_REDIS_URL is not set")
		}
		t.Skip("TEST_REDIS_URL is not set")
	}
	redis, err := asynq.ParseRedisURI(addr)
	must(t, err)
	client := asynq.NewClient(redis)
	defer func() { _ = client.Close() }()
	e := newEnv(t)
	id := e.requestReset(e.person("rita"))
	handled := make(chan struct{})
	runner := outbox.NewRunner(e.db, client, map[string]outbox.Handler{identity.EventResetRequested: {
		System: true,
		Run:    func(contextT, *dbgen.Queries, dbgen.IntegrationsOutboxEvent) error { close(handled); return nil },
	}}, discardLog)

	n, err := runner.RelayOnce(t.Context())
	if err != nil || n != 1 {
		t.Fatalf("relayed %d, %v", n, err)
	}
	// As if the worker had died between queueing and committing: the queue must not get a second copy.
	e.exec(`UPDATE integrations.outbox_events SET published_at = NULL WHERE id = $1`, id)
	if n, err = runner.RelayOnce(t.Context()); err != nil || n != 1 {
		t.Fatalf("second relay: %d, %v", n, err)
	}
	if n, err = runner.RelayOnce(t.Context()); err != nil || n != 0 {
		t.Fatalf("third relay: %d, %v", n, err)
	}

	srv := asynq.NewServer(redis, asynq.Config{Concurrency: 2, LogLevel: asynq.FatalLevel})
	must(t, srv.Start(runner.Mux()))
	defer srv.Shutdown()
	<-handled // Closing twice would panic, so a duplicate cannot go unnoticed.
}
