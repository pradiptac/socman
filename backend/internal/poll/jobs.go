package poll

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
)

const (
	eventEnding = "poll.ending"
	eventEnds   = "poll.ends"

	// subjectResult is for messages that matter after the poll too.
	subjectResult = "poll_result"
	// reminder is how long before the end those hear of it who have not answered.
	reminder = 24 * time.Hour
)

// Handlers returns the background jobs of this package.
func Handlers() map[string]outbox.Handler {
	return map[string]outbox.Handler{eventEnding: {Run: remind}, eventEnds: {Run: finish}}
}

func path(x dbgen.PollPoll) string { return "/polls/" + x.ID.String() }

// tell reaches everyone who may answer, or only those who have not.
func tell(ctx context.Context, q *dbgen.Queries, x dbgen.PollPoll, subject, title string, missing bool, except uuid.UUID) error {
	return notification.Announce(ctx, q, x.TenantID, notification.Announcement{
		SocietyID: x.SocietyID, Topic: notification.Notices, Path: path(x), SubjectType: subject, SubjectID: x.ID, Title: title, PollID: &x.ID, Missing: missing, Except: except,
	})
}

// watch queues the reminder and the end. After an extension the earlier ones find that it is too soon.
func watch(ctx context.Context, q *dbgen.Queries, x dbgen.PollPoll, now time.Time) error {
	add := func(kind string, at time.Time) error {
		return outbox.Add(ctx, q, outbox.Event{TenantID: &x.TenantID, Type: kind, AggregateType: "poll", AggregateID: x.ID, Payload: struct{}{}, NotBefore: at})
	}
	// People who were asked only yesterday need no reminder.
	if at := x.ClosesAt.Add(-reminder); at.After(now.Add(reminder)) {
		if err := add(eventEnding, at); err != nil {
			return err
		}
	}
	return add(eventEnds, *x.ClosesAt)
}

func remind(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	x, err := q.LockPoll(ctx, e.AggregateID)
	if database.IsNoRows(err) {
		return nil
	}
	// The clock of the database started this, and ours can be a little behind.
	if err != nil || !isOpen(x, time.Now()) || time.Until(*x.ClosesAt) > reminder+time.Minute {
		return err
	}
	return tell(ctx, q, x, notification.SubjectPoll, "Tomorrow is too late to answer: "+x.Title, true, uuid.Nil)
}

// finish closes a poll, forgets who gave the secret answers, and shows the result to everyone who could answer.
func finish(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	x, err := q.LockPoll(ctx, e.AggregateID)
	if database.IsNoRows(err) {
		return nil
	}
	if err != nil || x.Status != open {
		return err
	}
	can, err := voters(ctx, q, x)
	if err != nil {
		return err
	}
	// The database says whether it is time, because its clock started this. After an extension it is too soon.
	if n, err := q.ClosePoll(ctx, dbgen.ClosePollParams{CouldAnswer: int32(can), ID: x.ID}); err != nil || n == 0 { //nolint:gosec // The people of one society.
		return err
	}
	if err := q.ShuffleBallots(ctx, x.ID); err != nil {
		return err
	}
	if err := tell(ctx, q, x, subjectResult, "The result is there: "+x.Title, false, uuid.Nil); err != nil {
		return err
	}
	return record(ctx, q, nil, x, "close", map[string]any{"could_answer": can})
}
