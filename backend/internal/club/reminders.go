package club

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
)

const (
	eventTerm = "club.term"
	eventBill = "club.bill"

	remindHour = 9
)

// What members hear about their membership and bills.
const (
	endsSoon = "ends_soon"
	overNow  = "over"
	late     = "late"
	stopped  = "blocked"
)

type reminder struct {
	Kind string `json:"kind"`
}

// Handlers returns the background jobs of this package.
func Handlers() map[string]outbox.Handler {
	return map[string]outbox.Handler{
		eventTerm: {Part: "clubs", Run: remindTerm}, eventBill: {Part: "clubs", Run: remindBill},
	}
}

type later struct {
	kind string
	days int
}

// remindOn queues reminders for some days after a date, in the morning at the society. Days that have
// passed are left out.
func remindOn(ctx context.Context, q *dbgen.Queries, c dbgen.ClubClub, event, kind string, id uuid.UUID, day pgtype.Date, when ...later) error {
	_, loc, err := zone(ctx, q, c)
	if err != nil {
		return err
	}
	y, m, d := day.Time.Date()
	for _, w := range when {
		at := time.Date(y, m, d+w.days, remindHour, 0, 0, 0, loc)
		if at.Before(time.Now()) {
			continue
		}
		if err := outbox.Add(ctx, q, outbox.Event{
			TenantID: &c.TenantID, Type: event, AggregateType: kind, AggregateID: id, Payload: reminder{w.kind}, NotBefore: at,
		}); err != nil {
			return err
		}
	}
	return nil
}

func watchTerm(ctx context.Context, q *dbgen.Queries, c dbgen.ClubClub, id uuid.UUID, end pgtype.Date) error {
	return remindOn(ctx, q, c, eventTerm, "club_term", id, end, later{endsSoon, -renewEarly}, later{endsSoon, -3}, later{overNow, 1})
}

func watchBill(ctx context.Context, q *dbgen.Queries, c dbgen.ClubClub, b dbgen.ClubBill) error {
	if b.MembershipID == nil {
		return nil
	}
	return remindOn(ctx, q, c, eventBill, "club_bill", b.ID, b.DueOn, later{late, 1}, later{stopped, max(int(c.BlockAfterDays), 1)})
}

func remindTerm(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	var what reminder
	if err := json.Unmarshal(e.Payload, &what); err != nil {
		return err
	}
	t, err := q.GetTerm(ctx, e.AggregateID)
	if err != nil {
		return err
	}
	m, err := q.GetClubMembership(ctx, t.MembershipID)
	if err != nil {
		return err
	}
	// Nothing to say to someone who has renewed or left.
	if m.ClubMembership.Status != active || !m.ClubStanding.LastDay.Time.Equal(t.EndsOn.Time) {
		return nil
	}
	c, err := q.GetClub(ctx, t.ClubID)
	if err != nil {
		return err
	}
	title := fmt.Sprintf("Your membership of %s ends on %s", c.Name, t.EndsOn.Time.Format("2 January"))
	if what.Kind == overNow {
		title = fmt.Sprintf("Your membership of %s is over. Renew it to use the club again", c.Name)
	}
	return tellMembers(ctx, q, c, t.MembershipID, uuid.Nil, notification.Announcement{
		Title: title, Path: membershipPath(t.MembershipID), SubjectType: subjectMembership, SubjectID: t.MembershipID,
	}, false)
}

func remindBill(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	var what reminder
	if err := json.Unmarshal(e.Payload, &what); err != nil {
		return err
	}
	r, err := q.GetClubBill(ctx, e.AggregateID)
	if err != nil {
		return err
	}
	b := r.ClubBill
	if b.OpenMinor == 0 || b.MembershipID == nil {
		return nil
	}
	c, err := q.GetClub(ctx, b.ClubID)
	if err != nil {
		return err
	}
	title := fmt.Sprintf("Your bill from %s is late: %s", c.Name, b.Title)
	if what.Kind == stopped {
		m, err := q.GetClubMembership(ctx, *b.MembershipID)
		if err != nil || !m.ClubStanding.Blocked {
			return err
		}
		title = fmt.Sprintf("You cannot book at %s until you pay your bill: %s", c.Name, b.Title)
	}
	return tellMembers(ctx, q, c, *b.MembershipID, uuid.Nil, notification.Announcement{
		Title: title, Path: "/club-bills/" + b.ID.String(), SubjectType: "club_bill", SubjectID: b.ID,
	}, false)
}

// tellMembers tells the main member of a membership, or everyone on it, except whoever did it.
func tellMembers(ctx context.Context, q *dbgen.Queries, c dbgen.ClubClub, membershipID, except uuid.UUID, a notification.Announcement, everyone bool) error {
	logins, err := q.ListMemberLogins(ctx, dbgen.ListMemberLoginsParams{MembershipID: membershipID, Everyone: everyone})
	if err != nil {
		return err
	}
	a.SocietyID, a.Topic = c.SocietyID, notification.Clubs
	for _, login := range logins {
		if login == except {
			continue
		}
		a.UserID = &login
		if err := notification.Announce(ctx, q, c.TenantID, a); err != nil {
			return err
		}
	}
	return nil
}

// dayAt is the calendar day of a moment at the society.
func dayAt(t time.Time, loc *time.Location) pgtype.Date { return accounting.Day(t.In(loc)) }
