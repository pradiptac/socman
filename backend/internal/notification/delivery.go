package notification

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
)

// Channels besides the app itself.
const (
	Email    = "email"
	Push     = "push"
	SMS      = "sms"
	WhatsApp = "whatsapp"
)

// Progress says how the messages through one channel are getting on.
type Progress struct {
	Channel string `json:"channel"`
	Sent    int64  `json:"sent"`
	Waiting int64  `json:"waiting"`
	Failed  int64  `json:"failed"`
}

// ProgressAbout counts the messages about a record for someone who handles it.
func ProgressAbout(ctx context.Context, q *dbgen.Queries, subjectType string, subjectID uuid.UUID) ([]Progress, error) {
	rows, err := q.CountDeliveriesAbout(ctx, dbgen.CountDeliveriesAboutParams{SubjectType: subjectType, SubjectID: subjectID})
	out := make([]Progress, len(rows))
	for i, r := range rows {
		out[i] = Progress(r)
	}
	return out, err
}

// Retry sends the failed messages about a record again and returns how many there are.
func Retry(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID, subjectType string, subjectID uuid.UUID) (int64, error) {
	return q.RetryDeliveries(ctx, dbgen.RetryDeliveriesParams{SocietyID: societyID, SubjectType: subjectType, SubjectID: &subjectID})
}

type Deliveries struct {
	Channels []Progress `json:"channels"`
}

// Deliveries counts what the society sent in the last 30 days.
func (s *Service) Deliveries(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out Deliveries, err error) {
	out.Channels = []Progress{}
	err = s.inOffice(ctx, p, societyID, authorization.MessageManage, func(q *dbgen.Queries) error {
		rows, err := q.CountRecentDeliveries(ctx, societyID)
		for _, r := range rows {
			out.Channels = append(out.Channels, Progress(r))
		}
		return err
	})
	return out, err
}

// FailedDelivery names the person and the topic. What the message says stays between the sender and them.
type FailedDelivery struct {
	ID       uuid.UUID `json:"id"`
	Channel  string    `json:"channel"`
	Topic    string    `json:"topic"`
	Person   string    `json:"person"`
	FailedAt time.Time `json:"failed_at"`
	// Reason is refused, not_connected, or unavailable when the service did not answer for days.
	Reason string `json:"reason"`
}

func (s *Service) FailedDeliveries(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[FailedDelivery], err error) {
	err = s.inOffice(ctx, p, societyID, authorization.MessageManage, func(q *dbgen.Queries) error {
		rows, err := q.ListFailedDeliveries(ctx, dbgen.ListFailedDeliveriesParams{SocietyID: societyID, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListFailedDeliveriesRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
			func(r dbgen.ListFailedDeliveriesRow) FailedDelivery {
				reason := "unavailable"
				if r.Reason != nil {
					reason = *r.Reason
				}
				return FailedDelivery{r.ID, r.Channel, r.Topic, r.DisplayName, r.FailedAt, reason}
			})
		return err
	})
	return page, err
}

// Again names one message, or none for all that failed.
type Again struct {
	DeliveryID *uuid.UUID `json:"delivery_id"`
}

func (s *Service) RetryDeliveries(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in Again) error {
	return s.inOffice(ctx, p, societyID, authorization.MessageManage, func(q *dbgen.Queries) error {
		n, err := q.RetryDeliveries(ctx, dbgen.RetryDeliveriesParams{SocietyID: societyID, DeliveryID: in.DeliveryID})
		if err == nil && n == 0 {
			err = apperr.Conflict("NOTHING_FAILED", "There is no failed message to send again.")
		}
		if err != nil {
			return err
		}
		return record(ctx, q, p, societyID, "communications.delivery.retry", "society", societyID, map[string]any{"count": n})
	})
}
