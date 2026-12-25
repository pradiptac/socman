// Package audit writes and reads the append-only trail of sensitive actions.
package audit

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/reqctx"
)

const (
	Success = "success"
	Denied  = "denied"
	Failure = "failure"
)

// Event is one action on business data. Metadata must not hold passwords, tokens, codes or identity
// numbers, nor a resident's name or contact details, because the trail can never be corrected. Its
// "target" names what the event is about when that is not a person.
type Event struct {
	TenantID, SocietyID, ActorID, ResourceID *uuid.UUID
	Action, ResourceType                     string
	Outcome                                  string
	Metadata                                 map[string]any
}

// Record belongs in the same transaction as the action, so that neither exists without the other.
func Record(ctx context.Context, q *dbgen.Queries, e Event) error {
	meta, err := marshal(e.Metadata)
	if err != nil {
		return err
	}
	requestID, ip, ua := reqctx.From(ctx).Columns()
	return q.AddAuditEvent(ctx, dbgen.AddAuditEventParams{
		TenantID: e.TenantID, SocietyID: e.SocietyID,
		ActorUserID: e.ActorID, Action: e.Action, ResourceType: e.ResourceType, ResourceID: e.ResourceID,
		Outcome: e.Outcome, RequestID: requestID, IpAddress: ip, UserAgent: ua, Metadata: meta,
	})
}

// RecordSecurity stores a sign-in or session event. It needs a system transaction.
func RecordSecurity(ctx context.Context, q *dbgen.Queries, userID *uuid.UUID, eventType, outcome string,
	metadata map[string]any,
) error {
	meta, err := marshal(metadata)
	if err != nil {
		return err
	}
	requestID, ip, ua := reqctx.From(ctx).Columns()
	return q.AddSecurityEvent(ctx, dbgen.AddSecurityEventParams{
		UserID: userID, EventType: eventType,
		Outcome: outcome, RequestID: requestID, IpAddress: ip, UserAgent: ua, Metadata: meta,
	})
}

// Changes takes field, before, after triples and keeps those that differ, for the metadata of an edit.
func Changes(triples ...string) map[string]any {
	out := map[string]any{}
	for i := 0; i+2 < len(triples); i += 3 {
		if triples[i+1] != triples[i+2] {
			out[triples[i]] = map[string]string{"from": triples[i+1], "to": triples[i+2]}
		}
	}
	return out
}

func marshal(m map[string]any) (json.RawMessage, error) {
	if m == nil {
		return json.RawMessage("{}"), nil
	}
	return json.Marshal(m)
}

// Entry is an event as the API shows it.
type Entry struct {
	ID           uuid.UUID       `json:"id"`
	OccurredAt   time.Time       `json:"occurred_at"`
	ActorID      *uuid.UUID      `json:"actor_id"`
	ActorName    *string         `json:"actor_name"`
	TargetName   string          `json:"target_name"`
	Action       string          `json:"action"`
	ResourceType string          `json:"resource_type"`
	ResourceID   *uuid.UUID      `json:"resource_id"`
	SocietyID    *uuid.UUID      `json:"society_id"`
	Outcome      string          `json:"outcome"`
	RequestID    *string         `json:"request_id"`
	Metadata     json.RawMessage `json:"metadata"`
}

// List returns events for a tenant, one of its societies, or the platform when both are nil.
func List(ctx context.Context, q *dbgen.Queries, tenantID, societyID *uuid.UUID, c httpx.Cursor,
) (httpx.PageOf[Entry], error) {
	rows, err := q.ListAuditEvents(ctx, dbgen.ListAuditEventsParams{
		TenantID: tenantID, SocietyID: societyID,
		BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
	})
	if err != nil {
		return httpx.PageOf[Entry]{}, err
	}
	return httpx.NewPage(rows, c,
		func(r dbgen.ListAuditEventsRow) (time.Time, uuid.UUID) { return r.OccurredAt, r.ID },
		func(r dbgen.ListAuditEventsRow) Entry {
			return Entry{
				ID: r.ID, OccurredAt: r.OccurredAt, ActorID: r.ActorUserID, ActorName: r.ActorName, TargetName: r.TargetName,
				Action: r.Action, ResourceType: r.ResourceType, ResourceID: r.ResourceID, SocietyID: r.SocietyID,
				Outcome: r.Outcome, RequestID: r.RequestID, Metadata: r.Metadata,
			}
		}), nil
}
