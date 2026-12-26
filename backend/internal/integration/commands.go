package integration

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/integration/adapter"
	"github.com/pradiptac/socman/backend/internal/integration/deviceauth"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
	"github.com/pradiptac/socman/backend/internal/security"
)

// absent is how long a barrier may say nothing before we stop asking it. It calls about three times a minute.
const absent = 2 * time.Minute

// OpenBarrier is for the guard on shift at the gate, and for a supervisor wherever they are.
func (s *Service) OpenBarrier(ctx context.Context, p *authorization.Principal, id uuid.UUID, _ struct{}, key string) (command uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := q.GetConnectedDevice(ctx, id)
		d := r.IntegrationsDevice
		if database.IsNoRows(err) || err == nil && (d.TenantID != p.TenantID || d.SocietyID != p.SocietyID || d.Kind != adapter.Barrier) {
			return apperr.NotFound("barrier")
		}
		if err != nil {
			return err
		}
		if !p.Holds(authorization.BarrierOpen, p.Here()) {
			if _, err := security.OnDuty(ctx, q, p, *d.GateID, authorization.BarrierOpen); err != nil {
				return err
			}
		}
		command, err = idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: "integrations.barrier.open", TenantID: &p.TenantID, ActorID: p.UserID, Input: id},
			func() (uuid.UUID, error) {
				if d.LastSeenAt == nil || time.Since(*d.LastSeenAt) > absent {
					return uuid.Nil, apperr.Conflict("NO_ANSWER", "This barrier does not answer. Open it by hand.")
				}
				command, err := q.AddDeviceCommand(ctx, dbgen.AddDeviceCommandParams{
					TenantID: d.TenantID, SocietyID: d.SocietyID, DeviceID: id, Action: "open", RequestedBy: &p.UserID, ExpiresAt: time.Now().Add(commandLife),
				})
				if err != nil {
					return command, err
				}
				return command, record(ctx, q, &p.UserID, "security.barrier.open", d.TenantID, d.SocietyID, id, map[string]any{"target": d.Name, "gate_id": d.GateID, "command_id": command})
			})
		return err
	})
	return command, err
}

// answered keeps what the device says about commands. The first answer to each counts, and those to commands of
// another device count for nothing.
func answered(ctx context.Context, q *dbgen.Queries, d deviceauth.Device, results []Result, off time.Duration) error {
	for _, r := range results {
		in := dbgen.AnswerDeviceCommandParams{CommandID: r.CommandID, DeviceID: d.ID, Outcome: "done", HappenedAt: time.Now()}
		if at := r.At.Add(off); !r.At.IsZero() && at.Before(in.HappenedAt) {
			in.HappenedAt = at
		}
		if !r.Done {
			in.Outcome = "failed"
			switch r.Reason {
			case "jammed", "power", "blocked", "too_late":
				in.Reason = &r.Reason
			default:
				in.Reason = ptr("other")
			}
		}
		if _, err := q.AnswerDeviceCommand(ctx, in); err != nil {
			return err
		}
	}
	return nil
}

// Command is one opening of a barrier.
type Command struct {
	Opening
	// Either somebody asked for it or a reader did.
	RequestedBy *string    `json:"requested_by"`
	ReaderName  *string    `json:"reader_name"`
	AnsweredAt  *time.Time `json:"answered_at"`
}

func (s *Service) Commands(ctx context.Context, p *authorization.Principal, id uuid.UUID, c httpx.Cursor) (page httpx.PageOf[Command], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := load(ctx, q, p, id, authorization.ConnectedView); err != nil {
			return err
		}
		rows, err := q.ListDeviceCommands(ctx, dbgen.ListDeviceCommandsParams{DeviceID: id, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c, func(r dbgen.ListDeviceCommandsRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
			func(r dbgen.ListDeviceCommandsRow) Command {
				return Command{Opening{r.ID, r.CreatedAt, came(r.Outcome, r.ExpiresAt), r.Reason}, r.RequestedByName, r.ReaderName, r.AnsweredAt}
			})
		return err
	})
	return page, err
}
