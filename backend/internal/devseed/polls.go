package devseed

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/organization"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/poll"
)

// polls adds a group that Rohan looks after, a poll that is open, and one whose result is there.
func polls(ctx context.Context, db *database.DB) error {
	var sara, rohan, hema, prem *authorization.Principal
	if err := db.SystemTx(ctx, func(q *dbgen.Queries) (err error) {
		for email, p := range map[string]**authorization.Principal{
			"secretary@example.com": &sara, "resident@example.com": &rohan, "host@example.com": &hema, "president@example.com": &prem,
		} {
			if *p, err = office(ctx, q, email); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	s := &seeder{ctx: ctx}
	groups := organization.NewService(db)
	badminton, err := groups.CreateGroup(ctx, sara, sara.SocietyID, organization.NewGroup{
		Name: "Badminton", Description: ptr("We play on Tuesdays and Saturdays at seven in the evening."), AsksFirst: true, LeadID: rohan.UserID,
	}, "")
	did(s, badminton, err)
	did(s, badminton, groups.JoinGroup(ctx, hema, badminton))
	if s.err != nil {
		return s.err
	}

	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return err
	}
	y, m, d := time.Now().In(loc).Date()
	day := func(ahead int) pgtype.Date {
		return pgtype.Date{Time: time.Date(y, m, d+ahead, 0, 0, 0, 0, time.UTC), Valid: true}
	}
	// None of these is secret, so no key is ever used.
	service := poll.NewService(db, &secure.Box{})
	write := func(in poll.NewPoll) uuid.UUID {
		in.Voters, in.Counts = "residents", "home"
		id, err := service.Create(ctx, sara, sara.SocietyID, in, "")
		return did(s, id, err)
	}
	id := write(poll.NewPoll{
		Title: "Garden behind block B", Description: ptr("The committee has kept money for one thing this year. Tell us what your family would use."), LastDay: day(10),
		Questions: []poll.NewQuestion{
			{Kind: "one", Wording: "What should we build first?", Required: true, Options: []string{"Swings for children", "Benches in the shade", "A path for walking"}},
			{Kind: "several", Wording: "When would you use it?", Options: []string{"In the morning", "In the afternoon", "In the evening"}},
			{Kind: "rating", Wording: "How do you like the garden today?"},
			{Kind: "text", Wording: "Anything else we should think of?"},
		},
	})
	did(s, id, service.Open(ctx, sara, id))

	// This one ends a moment after it began, so that the worker counts it.
	id = write(poll.NewPoll{Title: "Water tanker in summer", LastDay: day(0), Questions: []poll.NewQuestion{
		{Kind: "one", Wording: "When should the tanker come?", Required: true, Options: []string{"Before seven", "After nine"}},
		{Kind: "rating", Wording: "How was the water last summer?"},
	}})
	if s.err != nil {
		return s.err
	}
	ends := time.Now().Add(10 * time.Second)
	if err := db.TenantTx(ctx, sara.TenantID, func(q *dbgen.Queries) error {
		if _, err := q.OpenPoll(ctx, dbgen.OpenPollParams{ID: id, ClosesAt: ends}); err != nil {
			return err
		}
		return outbox.Add(ctx, q, outbox.Event{TenantID: &sara.TenantID, Type: "poll.ends", AggregateType: "poll", AggregateID: id, Payload: struct{}{}, NotBefore: ends})
	}); err != nil {
		return err
	}
	for i, p := range []*authorization.Principal{rohan, hema, prem} {
		shown, err := service.Poll(ctx, p, id)
		if did(s, shown, err); s.err != nil {
			return s.err
		}
		if len(shown.Yours) == 0 {
			continue
		}
		stars := int16(i + 2) //nolint:gosec // 2 to 4.
		did(s, id, service.Answer(ctx, p, id, poll.Answers{UnitID: shown.Yours[0].UnitID, Answers: []poll.Given{
			{QuestionID: shown.Questions[0].ID, OptionIDs: []uuid.UUID{shown.Questions[0].Options[i%2].ID}},
			{QuestionID: shown.Questions[1].ID, Rating: &stars},
		}}))
	}
	return s.err
}
