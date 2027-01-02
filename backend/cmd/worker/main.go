// Command worker relays business events to the queue and handles them.
//
//	worker                 run until stopped
//	worker replay <id>     queue a dead-lettered event again
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	"github.com/pradiptac/socman/backend/internal/auditcopy"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/installation"
	"github.com/pradiptac/socman/backend/internal/platform/config"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/logging"
	"github.com/pradiptac/socman/backend/internal/platform/mail"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/platform/tracing"
	"github.com/pradiptac/socman/backend/internal/server"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "worker:", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := logging.New(os.Stdout, cfg.LogLevel)
	db, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	if len(os.Args) > 1 {
		if len(os.Args) != 3 || os.Args[1] != "replay" {
			return errors.New("usage: worker [replay <event-id>]")
		}
		id, err := uuid.Parse(os.Args[2])
		if err != nil {
			return errors.New("the event ID must be a UUID")
		}
		if err := outbox.Replay(ctx, db, id); err != nil {
			return err
		}
		fmt.Println("queued; the running worker will pick it up")
		return nil
	}

	redis, err := asynq.ParseRedisURI(cfg.RedisURL)
	if err != nil {
		return errors.New("REDIS_URL is not a valid Redis address")
	}
	client := asynq.NewClient(redis)
	defer func() { _ = client.Close() }()
	flush, err := tracing.Setup(ctx, "worker", installation.Release)
	if err != nil {
		return err
	}
	defer func() { _ = flush(context.WithoutCancel(ctx)) }()
	hasher, err := secure.NewHasher(secure.DefaultParams)
	if err != nil {
		return err
	}
	sender := mail.SMTP{
		Addr: cfg.SMTPAddr, User: cfg.SMTPUser,
		Password: cfg.SMTPPassword, From: cfg.MailFrom, RequireTLS: cfg.Production(),
	}
	jobs, err := server.NewJobs(cfg, db, hasher, sender)
	if err != nil {
		return err
	}
	runner := outbox.NewRunner(db, client, jobs.Handlers, log)

	consumer := asynq.NewServer(redis, asynq.Config{Concurrency: 10, Logger: queueLog{log}, ShutdownTimeout: 20 * time.Second})
	if err := consumer.Start(runner.Mux()); err != nil {
		return err
	}
	defer consumer.Shutdown()
	go runner.Relay(ctx)
	copies, err := auditcopy.New(db, cfg.AuditStorage, log)
	if err != nil {
		return err
	}
	if !copies.On() {
		log.Warn("the audit trail is not copied anywhere; set AUDIT_S3_ENDPOINT")
	}
	inspector := asynq.NewInspector(redis)
	defer func() { _ = inspector.Close() }()
	metrics := server.NewWorkerMetrics(db, inspector, log, copies, runner.Collector())
	go metrics.Repeat(ctx, "probe", time.Minute, func(ctx context.Context) error { metrics.Probe(ctx, jobs.Services); return nil })
	go metrics.Repeat(ctx, "audit copy", time.Hour, copies.Run)
	inTx := func(work func(context.Context, *dbgen.Queries) error) func(context.Context) error {
		return func(ctx context.Context) error {
			return db.SystemTx(ctx, func(q *dbgen.Queries) error { return work(ctx, q) })
		}
	}
	go metrics.Repeat(ctx, "sweep", time.Hour, inTx(jobs.Sweep))
	go metrics.Repeat(ctx, "data copies", 5*time.Minute, inTx(jobs.RemoveCopies))
	go metrics.Repeat(ctx, "watch", time.Minute, inTx(jobs.Watch))

	ready := func(ctx context.Context) error { return errors.Join(db.Ping(ctx), client.Ping()) }
	return server.Run(ctx, cfg.OpsAddr, server.OpsHandler(metrics.Registry, ready, log), log)
}

// queueLog adapts the structured logger to asynq.
type queueLog struct{ log *slog.Logger }

func (l queueLog) Debug(args ...any) { l.log.Debug(fmt.Sprint(args...)) }
func (l queueLog) Info(args ...any)  { l.log.Info(fmt.Sprint(args...)) }
func (l queueLog) Warn(args ...any)  { l.log.Warn(fmt.Sprint(args...)) }
func (l queueLog) Error(args ...any) { l.log.Error(fmt.Sprint(args...)) }
func (l queueLog) Fatal(args ...any) { l.log.Error(fmt.Sprint(args...)); os.Exit(1) }
