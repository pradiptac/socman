package server

import (
	"context"
	"log/slog"
	"time"

	"github.com/hibiken/asynq"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/installation"
	"github.com/pradiptac/socman/backend/internal/platform/database"
)

// What each number means and which alert reads it is in docs/operations/monitoring.md.

// newRegistry holds what every one of our programs tells.
func newRegistry(db *database.DB) *prometheus.Registry {
	r := prometheus.NewRegistry()
	build := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "build_info", Help: "Always 1. The label says which release runs.", ConstLabels: prometheus.Labels{"release": installation.Release},
	})
	build.Set(1)
	r.MustRegister(build, pool{db}, collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	return r
}

type pool struct{ db *database.DB }

var (
	poolDesc    = prometheus.NewDesc("db_pool_connections", "Connections to the database, by state.", []string{"state"}, nil)
	poolMaxDesc = prometheus.NewDesc("db_pool_connections_max", "The most connections to the database this program may open.", nil, nil)
	waitDesc    = prometheus.NewDesc("db_pool_wait_seconds_total", "Time spent waiting for a connection to the database.", nil, nil)
)

func (pool) Describe(ch chan<- *prometheus.Desc) { ch <- poolDesc; ch <- poolMaxDesc; ch <- waitDesc }

func (p pool) Collect(ch chan<- prometheus.Metric) {
	s := p.db.Stats()
	ch <- prometheus.MustNewConstMetric(poolDesc, prometheus.GaugeValue, float64(s.AcquiredConns()), "busy")
	ch <- prometheus.MustNewConstMetric(poolDesc, prometheus.GaugeValue, float64(s.IdleConns()), "idle")
	ch <- prometheus.MustNewConstMetric(poolMaxDesc, prometheus.GaugeValue, float64(s.MaxConns()))
	ch <- prometheus.MustNewConstMetric(waitDesc, prometheus.CounterValue, s.EmptyAcquireWaitTime().Seconds())
}

// WorkerMetrics are the numbers that only the worker has.
type WorkerMetrics struct {
	Registry *prometheus.Registry
	log      *slog.Logger
	lastDone *prometheus.GaugeVec
	up       *prometheus.GaugeVec
}

func NewWorkerMetrics(db *database.DB, queue *asynq.Inspector, log *slog.Logger, more ...prometheus.Collector) *WorkerMetrics {
	m := &WorkerMetrics{
		Registry: newRegistry(db), log: log,
		lastDone: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "repeated_work_last_success_timestamp_seconds", Help: "When work that nobody starts was last done.",
		}, []string{"work"}),
		up: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "dependency_up", Help: "Whether a service we need answered in the last minute.",
		}, []string{"name"}),
	}
	m.Registry.MustRegister(m.lastDone, m.up, backlog{db, queue, log})
	m.Registry.MustRegister(more...)
	return m
}

// Repeat does work that no event starts, until ctx ends. Several workers may do it at once.
func (m *WorkerMetrics) Repeat(ctx context.Context, name string, every time.Duration, work func(context.Context) error) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		if err := work(ctx); err == nil {
			m.lastDone.WithLabelValues(name).SetToCurrentTime()
		} else if ctx.Err() == nil {
			m.log.ErrorContext(ctx, "repeated work failed; will retry", "work", name, "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// Probe asks each service whether it is there.
func (m *WorkerMetrics) Probe(ctx context.Context, services map[string]func(context.Context) error) {
	for name, ask := range services {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := ask(ctx)
		cancel()
		if err != nil {
			m.up.WithLabelValues(name).Set(0)
			m.log.WarnContext(ctx, "a service does not answer", "service", name, "error", err)
			continue
		}
		m.up.WithLabelValues(name).Set(1)
	}
}

// backlog reads the state of the outbox and the queue when metrics are asked for.
type backlog struct {
	db    *database.DB
	queue *asynq.Inspector
	log   *slog.Logger
}

var (
	unpublishedDesc = prometheus.NewDesc("outbox_unpublished_events", "Events waiting to be queued.", nil, nil)
	oldestDesc      = prometheus.NewDesc("outbox_oldest_unpublished_seconds", "How long the oldest of them has waited.", nil, nil)
	unfinishedDesc  = prometheus.NewDesc("outbox_oldest_unfinished_seconds", "How long ago the oldest event was queued that is not handled yet.", nil, nil)
	deadDesc        = prometheus.NewDesc("outbox_dead_events", "Events that failed every attempt and need a replay.", nil, nil)
	queueDesc       = prometheus.NewDesc("queue_tasks", "Tasks in Redis, by state.", []string{"state"}, nil)
	loginsDesc      = prometheus.NewDesc("failed_sign_ins_recent", "Failed sign-ins and codes in the last quarter of an hour.", nil, nil)
)

func (backlog) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{unpublishedDesc, oldestDesc, unfinishedDesc, deadDesc, queueDesc, loginsDesc} {
		ch <- d
	}
}

// Collect leaves a number out when it cannot tell. The alerts notice that too.
func (b backlog) Collect(ch chan<- prometheus.Metric) {
	gauge := func(d *prometheus.Desc, v float64, labels ...string) {
		ch <- prometheus.MustNewConstMetric(d, prometheus.GaugeValue, v, labels...)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := b.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		n, err := q.OutboxBacklog(ctx)
		if err != nil {
			return err
		}
		failed, err := q.CountFailedSignIns(ctx)
		if err != nil {
			return err
		}
		gauge(unpublishedDesc, float64(n.Unpublished))
		gauge(oldestDesc, n.OldestSeconds)
		gauge(unfinishedDesc, n.UnfinishedSeconds)
		gauge(deadDesc, float64(n.Dead))
		gauge(loginsDesc, float64(failed))
		return nil
	}); err != nil {
		b.log.Error("the state of the outbox is not known", "error", err)
	}
	info, err := b.queue.GetQueueInfo("default")
	if err != nil {
		return // The queue exists only once it was used.
	}
	gauge(queueDesc, float64(info.Pending), "pending")
	gauge(queueDesc, float64(info.Active), "active")
	gauge(queueDesc, float64(info.Retry), "retry")
}
