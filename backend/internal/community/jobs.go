package community

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
)

const (
	eventVaccination = "community.vaccination"
	eventEnding      = "community.advert.ending"
	eventOver        = "community.advert.over"

	// remindPet and remindAdvert are how many days before the hint comes.
	remindPet    = 14
	remindAdvert = 3
)

// Handlers returns the background jobs of this package.
func Handlers() map[string]outbox.Handler {
	return map[string]outbox.Handler{eventVaccination: {Run: vaccinationDue}, eventEnding: {Run: advertEnding}, eventOver: {Run: advertOver}}
}

func queue(ctx context.Context, q *dbgen.Queries, tenantID uuid.UUID, kind, what string, id uuid.UUID, payload any, at time.Time) error {
	return outbox.Add(ctx, q, outbox.Event{TenantID: &tenantID, Type: kind, AggregateType: what, AggregateID: id, Payload: payload, NotBefore: at})
}

// Both reminders name the day that they were queued for. If it has changed since, another one is on its way.
type vaccination struct {
	Due string `json:"due"`
}

type ending struct {
	EndsOn string `json:"ends_on"`
}

func vaccinationDue(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	var in vaccination
	if err := json.Unmarshal(e.Payload, &in); err != nil {
		return err
	}
	x, err := q.GetPet(ctx, e.AggregateID)
	if database.IsNoRows(err) {
		return nil
	}
	if err != nil || !x.VaccinationDue.Valid || x.VaccinationDue.Time.Format(time.DateOnly) != in.Due {
		return err
	}
	logins, _, err := home(ctx, q, x.UnitID)
	if err != nil {
		return err
	}
	for _, login := range logins {
		if err := notification.Announce(ctx, q, x.TenantID, notification.Announcement{
			SocietyID: x.SocietyID, Topic: notification.Neighbours, UserID: &login, Path: "/pets", SubjectType: "pet", SubjectID: x.ID,
			Title: "A vaccination is due in two weeks: " + x.Name,
		}); err != nil {
			return err
		}
	}
	return nil
}

func advertEnding(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	var in ending
	if err := json.Unmarshal(e.Payload, &in); err != nil {
		return err
	}
	x, err := q.GetAdvert(ctx, dbgen.GetAdvertParams{ID: e.AggregateID})
	if database.IsNoRows(err) {
		return nil
	}
	if err != nil || !x.Shown || x.CommunityAdvert.EndsOn.Time.Format(time.DateOnly) != in.EndsOn {
		return err
	}
	return tellAuthor(ctx, q, x.CommunityAdvert, "Your advert ends in three days. You can renew it: ")
}

// advertOver forgets the phone number once the time of an advert has passed, unless it was renewed.
func advertOver(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	var in ending
	if err := json.Unmarshal(e.Payload, &in); err != nil {
		return err
	}
	day, err := time.Parse(time.DateOnly, in.EndsOn)
	if err != nil {
		return err
	}
	return q.ForgetAdvertPhone(ctx, dbgen.ForgetAdvertPhoneParams{ID: e.AggregateID, EndsOn: pgtype.Date{Time: day, Valid: true}})
}
