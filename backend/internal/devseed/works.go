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
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/security"
)

// works adds renovation work that the office allowed, work that waits, and tasks of the office.
func works(ctx context.Context, db *database.DB) error {
	var sara, rohan, prem *authorization.Principal
	var home uuid.UUID
	if err := db.SystemTx(ctx, func(q *dbgen.Queries) (err error) {
		for email, p := range map[string]**authorization.Principal{
			"secretary@example.com": &sara, "resident@example.com": &rohan, "president@example.com": &prem,
		} {
			if *p, err = office(ctx, q, email); err != nil {
				return err
			}
		}
		home, err = q.FirstUnitOf(ctx, dbgen.FirstUnitOfParams{SocietyID: rohan.SocietyID, UserID: rohan.UserID})
		return err
	}); err != nil {
		return err
	}
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return err
	}
	y, m, d := time.Now().In(loc).Date()
	day := func(offset int) pgtype.Date {
		return pgtype.Date{Time: time.Date(y, m, d+offset, 0, 0, 0, 0, time.UTC), Valid: true}
	}
	s, gate, tasks := &seeder{ctx: ctx}, security.NewService(db, &secure.Box{}, nil, false), organization.NewService(db)
	did(s, home, gate.SetWorkHours(ctx, sara, sara.SocietyID, security.WorkHours{FromMinute: 9 * 60, UntilMinute: 18 * 60, Weekdays: []int16{1, 2, 3, 4, 5, 6}}))
	ask := func(in security.NewWork) uuid.UUID {
		id, err := gate.AskForWork(ctx, rohan, home, in, "")
		return did(s, id, err)
	}
	tiles := ask(security.NewWork{
		Title: "New tiles in the kitchen", Details: ptr("The walls stay as they are. The company takes the rubble away."), Company: ptr("Sharma Interiors"),
		FirstDay: day(0), LastDay: day(14), Workers: []string{"Ramesh Mason", "Dinesh Helper"},
	})
	did(s, tiles, gate.ApproveWork(ctx, sara, tiles, security.Reply{Answer: ptr("Please use the service lift only.")}))
	ask(security.NewWork{Title: "Paint the living room", FirstDay: day(20), LastDay: day(24)})
	give := func(title string, to *authorization.Principal, due int) {
		id, err := tasks.AddTask(ctx, sara, sara.SocietyID, organization.NewTask{TaskDetails: organization.TaskDetails{Title: title, AssigneeID: to.UserID, DueOn: day(due)}}, "")
		did(s, id, err)
	}
	give("Ask three companies for the price of the lift repair", sara, 5)
	give("Renew the insurance of the building", prem, 20)
	return s.err
}
