// Package outbox moves business events from PostgreSQL to background handlers. See ADR-0006.
package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/tracing"
)

const (
	taskType   = "outbox:event"
	batchSize  = 100
	maxRetries = 8
	pollEvery  = time.Second
	jobTimeout = time.Minute
)

// Event is something that happened. The payload must not hold secrets.
type Event struct {
	TenantID      *uuid.UUID
	Type          string
	AggregateType string
	AggregateID   uuid.UUID
	Payload       any
	// NotBefore keeps the event until then. Its handler has to look whether it still matters. See ADR-0017.
	NotBefore time.Time
}

// Add stores the event in the caller's transaction.
func Add(ctx context.Context, q *dbgen.Queries, e Event) error {
	payload := json.RawMessage("{}")
	if e.Payload != nil {
		var err error
		if payload, err = json.Marshal(e.Payload); err != nil {
			return err
		}
	}
	var at *time.Time
	if !e.NotBefore.IsZero() {
		at = &e.NotBefore
	}
	_, err := q.AddOutboxEvent(ctx, dbgen.AddOutboxEventParams{
		TenantID:      e.TenantID,
		AggregateType: e.AggregateType, AggregateID: e.AggregateID, EventType: e.Type, Payload: payload, AvailableAt: at,
	})
	return err
}

// Handler reacts to one event type.
type Handler struct {
	// System gives the handler a transaction that sees every tenant. Otherwise it sees only the
	// event's own tenant.
	System bool
	// Part is the part of the product that the work belongs to. While an account cannot use it, its events
	// wait. Leave it empty for work that has to be done in any case.
	Part string
	// Run must do its database work through q, so that the work commits with the event's completion.
	Run func(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error
}

type message struct {
	EventID uuid.UUID `json:"event_id"`
}

// Runner relays events to Redis and handles them.
type Runner struct {
	db       *database.DB
	client   *asynq.Client
	handlers map[string]Handler
	log      *slog.Logger
	handled  *prometheus.HistogramVec
}

func NewRunner(db *database.DB, client *asynq.Client, handlers map[string]Handler, log *slog.Logger) *Runner {
	return &Runner{db: db, client: client, handlers: handlers, log: log, handled: prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "event_handling_seconds", Help: "Time to handle an event, by its type and whether that worked.",
		Buckets: []float64{.01, .05, .25, 1, 5, 15, 60},
	}, []string{"type", "outcome"})}
}

func (r *Runner) Collector() prometheus.Collector { return r.handled }

// Relay publishes until ctx ends. Several relays may run at once.
func (r *Runner) Relay(ctx context.Context) {
	tick := time.NewTicker(pollEvery)
	defer tick.Stop()
	for {
		n, err := r.RelayOnce(ctx)
		if err != nil && ctx.Err() == nil {
			r.log.ErrorContext(ctx, "outbox relay failed; will retry", "error", err)
		}
		if n == batchSize && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// RelayOnce publishes one batch and returns its size.
func (r *Runner) RelayOnce(ctx context.Context) (int, error) {
	var n int
	err := r.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		events, err := q.LockUnpublishedEvents(ctx, batchSize)
		if err != nil {
			return err
		}
		ids := make([]uuid.UUID, 0, len(events))
		for _, e := range events {
			body, err := json.Marshal(message{EventID: e.ID})
			if err != nil {
				return err
			}
			// The ID stops a second copy when a crash separates this call from the commit.
			_, err = r.client.EnqueueContext(ctx, asynq.NewTask(taskType, body),
				asynq.TaskID(fmt.Sprintf("%s:%d", e.ID, e.Replays)), asynq.MaxRetry(maxRetries),
				asynq.Timeout(jobTimeout))
			if err != nil && !errors.Is(err, asynq.ErrTaskIDConflict) {
				return fmt.Errorf("enqueue: %w", err)
			}
			ids = append(ids, e.ID)
		}
		n = len(ids)
		if n == 0 {
			return nil
		}
		return q.MarkEventsPublished(ctx, ids)
	})
	return n, err
}

// Mux routes queue messages to Handle.
func (r *Runner) Mux() *asynq.ServeMux {
	mux := asynq.NewServeMux()
	mux.HandleFunc(taskType, func(ctx context.Context, t *asynq.Task) error {
		var m message
		if err := json.Unmarshal(t.Payload(), &m); err != nil {
			return fmt.Errorf("%w: %w", err, asynq.SkipRetry)
		}
		retried, _ := asynq.GetRetryCount(ctx)
		limit, _ := asynq.GetMaxRetry(ctx)
		return r.Handle(ctx, m.EventID, retried >= limit)
	})
	return mux
}

// Handle runs the handler of one event. A repeat delivery of a finished event does nothing. After a
// failure on the final attempt the event is dead-lettered until someone replays it.
func (r *Runner) Handle(ctx context.Context, id uuid.UUID, final bool) error {
	var event dbgen.IntegrationsOutboxEvent
	err := r.db.SystemTx(ctx, func(q *dbgen.Queries) (err error) {
		event, err = q.GetEvent(ctx, id)
		return err
	})
	if err != nil {
		return err
	}

	start := time.Now()
	ctx, end := tracing.Start(ctx, "event "+event.EventType)
	run := func(q *dbgen.Queries) error {
		locked, err := q.LockPendingEvent(ctx, id)
		if database.IsNoRows(err) {
			return nil
		}
		if err != nil {
			return err
		}
		h, ok := r.handlers[locked.EventType]
		if !ok {
			return fmt.Errorf("no handler for event type %q", locked.EventType)
		}
		if h.Part != "" && locked.TenantID != nil {
			works, err := q.PartWorks(ctx, dbgen.PartWorksParams{Module: h.Part, TenantID: *locked.TenantID})
			if err != nil {
				return err
			}
			if !works {
				return q.HoldEvent(ctx, id)
			}
		}
		if err := h.Run(ctx, q, locked); err != nil {
			return err
		}
		return q.MarkEventProcessed(ctx, id)
	}
	if r.handlers[event.EventType].System || event.TenantID == nil {
		err = r.db.SystemTx(ctx, run)
	} else {
		err = r.db.TenantTx(ctx, *event.TenantID, run)
	}
	end(err)
	if err == nil {
		r.handled.WithLabelValues(event.EventType, "done").Observe(time.Since(start).Seconds())
		return nil
	}
	r.handled.WithLabelValues(event.EventType, "failed").Observe(time.Since(start).Seconds())

	// The work may have failed because ctx ended, and the failure must still be recorded.
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	saveErr := r.db.SystemTx(saveCtx, func(q *dbgen.Queries) error {
		return q.MarkEventFailed(saveCtx, dbgen.MarkEventFailedParams{ID: id, LastError: err.Error(), Final: final})
	})
	r.log.ErrorContext(ctx, "event handler failed", "event_id", id, "event_type", event.EventType,
		"final", final, "error", err)
	return errors.Join(err, saveErr)
}

// Replay queues a dead-lettered event again.
func Replay(ctx context.Context, db *database.DB, id uuid.UUID) error {
	return db.SystemTx(ctx, func(q *dbgen.Queries) error {
		n, err := q.ReplayEvent(ctx, id)
		if err == nil && n == 0 {
			err = errors.New("no dead-lettered event has this ID")
		}
		return err
	})
}
