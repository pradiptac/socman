package devseed

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/hr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
)

// staff writes down who works at Lakeview, with their days since the start of last month.
func staff(ctx context.Context, db *database.DB, members *authorization.Service, hash string) error {
	who, err := principals(ctx, db, "hr@example.com", "joint.treasurer@example.com")
	if err != nil {
		return err
	}
	harish, jaya := who[0], who[1]
	society := harish.SocietyID
	s := &seeder{ctx: ctx}
	office := hr.NewService(db, nil, members)
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return err
	}
	y, m, d := time.Now().In(loc).Date()
	today := on(y, m, d)
	day := func(n int) pgtype.Date { return accounting.Day(today.Time.AddDate(0, 0, n)) }

	var logins []string
	employ := func(name, email, job string, monthly int64, joined pgtype.Date, leads *uuid.UUID, login bool) uuid.UUID {
		if s.err != nil {
			return uuid.Nil
		}
		in := hr.EmployeeInput{Name: name, Phone: ptr("+91 98000 00000"), JobTitle: job, Kind: "full_time", SupervisorID: leads, DaysOff: []int16{0}, JoinedOn: joined}
		if email != "" {
			in.Email = &email
		}
		id, err := office.AddEmployee(ctx, harish, society, hr.NewEmployee{EmployeeInput: in, MonthlyMinor: &monthly}, "")
		if did(s, id, err); login && s.err == nil {
			did(s, id, office.Invite(ctx, harish, id))
			logins = append(logins, email)
		}
		return id
	}
	usha := employ("Usha Housekeeping", "housekeeping@example.com", "Head of housekeeping", 2_400_000, on(2021, time.July, 1), nil, true)
	ganesh := employ("Ganesh Gardener", "gardener@example.com", "Gardener", 1_650_000, on(2022, time.March, 14), &usha, true)
	chandra := employ("Chandra Cleaner", "", "Cleaner", 1_480_000, on(2023, time.January, 9), &usha, false)
	gopal := employ("Gopal Guard", "guard@example.com", "Guard", 1_900_000, on(2020, time.November, 2), nil, true)
	employ("Lalit Driver", "driver@example.com", "Driver", 1_750_000, day(-20), nil, true)
	if s.err != nil {
		return s.err
	}
	did(s, usha, settle(ctx, db, hash, logins...))

	kinds := map[string]uuid.UUID{}
	for _, k := range []struct {
		name string
		days *float64
		paid bool
	}{{"Casual leave", ptr(12.0), true}, {"Sick leave", ptr(10.0), true}, {"Unpaid leave", nil, false}} {
		id, err := office.AddLeaveType(ctx, harish, society, hr.NewLeaveType{LeaveTypeInput: hr.LeaveTypeInput{Name: k.name, DaysPerYear: k.days, Paid: k.paid}})
		kinds[k.name] = did(s, id, err)
	}
	if s.err != nil {
		return s.err
	}

	// The paper register from before.
	lastMonth := on(y, m-1, 1)
	if err := db.TenantTx(ctx, harish.TenantID, func(q *dbgen.Queries) error {
		for _, id := range []uuid.UUID{usha, ganesh, chandra, gopal} {
			for at := lastMonth.Time; at.Before(today.Time); at = at.AddDate(0, 0, 1) {
				if at.Weekday() == time.Sunday {
					continue
				}
				ay, am, ad := at.Date()
				for kind, hour := range map[string]int{"in": 8, "out": 17} {
					if _, err := q.AddAttendance(ctx, dbgen.AddAttendanceParams{
						TenantID: harish.TenantID, SocietyID: society, EmployeeID: id, Kind: kind, HappenedAt: time.Date(ay, am, ad, hour, ad%12, 0, 0, loc),
						Source: "supervisor", Note: ptr("From the paper register"), RecordedBy: &harish.UserID,
					}); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}); err != nil {
		return err
	}
	week := []pgtype.Date{}
	for n := 1; n <= 7; n++ {
		if next := day(n); next.Time.Weekday() != time.Sunday {
			week = append(week, next)
		}
	}
	plan := func(starts, ends, place string, people ...uuid.UUID) {
		out, err := office.AddShifts(ctx, harish, society, hr.NewShifts{EmployeeIDs: people, Days: week, Starts: starts, Ends: ends, Place: &place})
		did(s, out, err)
	}
	plan("08:00", "17:00", "Gardens and paths", ganesh)
	plan("07:00", "15:00", "Aster and Begonia", chandra)
	plan("22:00", "06:00", "Main gate", gopal)

	gardener, err := principals(ctx, db, "gardener@example.com")
	if did(s, gardener, err); s.err != nil {
		return s.err
	}
	away := day(12)
	for away.Time.Weekday() == time.Sunday || away.Time.AddDate(0, 0, 1).Year() != away.Time.Year() {
		away = accounting.Day(away.Time.AddDate(0, 0, 1))
	}
	leave, err := office.AskForLeave(ctx, gardener[0], ganesh, hr.NewLeave{LeaveTypeID: kinds["Casual leave"], FirstDay: away, LastDay: away, Note: ptr("My sister gets married.")}, "")
	did(s, leave, err)

	run, err := office.AddPayrollRun(ctx, harish, society, hr.NewPayrollRun{Month: lastMonth}, "")
	if did(s, run, err); s.err != nil {
		return s.err
	}
	did(s, run, office.SubmitPayroll(ctx, harish, run))
	did(s, run, office.ApprovePayroll(ctx, jaya, run))
	return s.err
}
