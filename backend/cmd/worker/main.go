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
	"maps"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/pradiptac/socman/backend/internal/approval"
	"github.com/pradiptac/socman/backend/internal/club"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/finance"
	"github.com/pradiptac/socman/backend/internal/hr"
	"github.com/pradiptac/socman/backend/internal/identity"
	"github.com/pradiptac/socman/backend/internal/maintenance"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/config"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/logging"
	"github.com/pradiptac/socman/backend/internal/platform/mail"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/procurement"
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
	hasher, err := secure.NewHasher(secure.DefaultParams)
	if err != nil {
		return err
	}
	box, err := secure.NewBox(cfg.EncryptionKey)
	if err != nil {
		return err
	}
	people := identity.NewService(db, hasher, box, cfg.PublicURL)
	sender := mail.SMTP{
		Addr: cfg.SMTPAddr, User: cfg.SMTPUser,
		Password: cfg.SMTPPassword, From: cfg.MailFrom, RequireTLS: cfg.Production(),
	}
	handlers := people.Handlers(sender)
	maps.Copy(handlers, notification.Handlers(sender, cfg.PublicURL))
	maps.Copy(handlers, approval.Handlers())
	maps.Copy(handlers, maintenance.Handlers())
	maps.Copy(handlers, finance.Handlers())
	maps.Copy(handlers, club.Handlers())
	maps.Copy(handlers, procurement.Handlers())
	maps.Copy(handlers, hr.Handlers())
	runner := outbox.NewRunner(db, client, handlers, log)

	consumer := asynq.NewServer(redis, asynq.Config{Concurrency: 10, Logger: queueLog{log}, ShutdownTimeout: 20 * time.Second})
	if err := consumer.Start(runner.Mux()); err != nil {
		return err
	}
	defer consumer.Shutdown()
	go runner.Relay(ctx)
	go sweep(ctx, db, log)

	registry := prometheus.NewRegistry()
	registry.MustRegister(backlog{db})
	ready := func(ctx context.Context) error { return errors.Join(db.Ping(ctx), client.Ping()) }
	return server.Run(ctx, cfg.OpsAddr, server.OpsHandler(registry, ready, log), log)
}

// sweep deletes rows that have expired.
func sweep(ctx context.Context, db *database.DB, log *slog.Logger) {
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		if err := db.SystemTx(ctx, func(q *dbgen.Queries) error {
			_, keysErr := q.PurgeExpiredIdempotencyKeys(ctx)
			_, throttleErr := q.PurgeExpiredThrottles(ctx)
			return errors.Join(keysErr, throttleErr)
		}); err != nil && ctx.Err() == nil {
			log.ErrorContext(ctx, "sweep failed; will retry", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// backlog reports the outbox when metrics are read.
type backlog struct{ db *database.DB }

var (
	unpublishedDesc = prometheus.NewDesc("outbox_unpublished_events", "Events waiting to be queued.", nil, nil)
	deadDesc        = prometheus.NewDesc("outbox_dead_events", "Events that failed every attempt and need a replay.", nil, nil)
)

func (backlog) Describe(ch chan<- *prometheus.Desc) { ch <- unpublishedDesc; ch <- deadDesc }

func (b backlog) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := b.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		n, err := q.OutboxBacklog(ctx)
		if err != nil {
			return err
		}
		ch <- prometheus.MustNewConstMetric(unpublishedDesc, prometheus.GaugeValue, float64(n.Unpublished))
		ch <- prometheus.MustNewConstMetric(deadDesc, prometheus.GaugeValue, float64(n.Dead))
		return nil
	}); err != nil {
		ch <- prometheus.NewInvalidMetric(unpublishedDesc, err)
	}
}

// queueLog adapts the structured logger to asynq.
type queueLog struct{ log *slog.Logger }

func (l queueLog) Debug(args ...any) { l.log.Debug(fmt.Sprint(args...)) }
func (l queueLog) Info(args ...any)  { l.log.Info(fmt.Sprint(args...)) }
func (l queueLog) Warn(args ...any)  { l.log.Warn(fmt.Sprint(args...)) }
func (l queueLog) Error(args ...any) { l.log.Error(fmt.Sprint(args...)) }
func (l queueLog) Fatal(args ...any) { l.log.Error(fmt.Sprint(args...)); os.Exit(1) }
