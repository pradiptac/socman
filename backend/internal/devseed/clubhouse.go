package devseed

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/club"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/database"
)

const (
	lakeClub = "Lakeview Sports Club"
	artsClub = "Lakeview Arts Circle"
)

// clubhouse sets up the two clubs of Lakeview and uses the first for a day. Like accounts, it goes through
// the services.
func clubhouse(ctx context.Context, db *database.DB) error {
	emails := []string{"club.manager@example.com", "club.accountant@example.com", "club.desk@example.com", "club.waiter@example.com", "arts.manager@example.com", "resident@example.com", "host@example.com", "president@example.com"}
	who := map[string]*authorization.Principal{}
	if err := db.SystemTx(ctx, func(q *dbgen.Queries) (err error) {
		for _, email := range emails {
			if who[email], err = office(ctx, q, email); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	kavya, karan, dev, wilma, amrita := who[emails[0]], who[emails[1]], who[emails[2]], who[emails[3]], who[emails[4]]
	rohan, hema, prem := who[emails[5]], who[emails[6]], who[emails[7]]
	s := &seeder{ctx: ctx}
	books, clubs := accounting.NewService(db), club.NewService(db, nil)

	list, err := clubs.Clubs(ctx, kavya, kavya.SocietyID)
	if err != nil {
		return err
	}
	arts, err := clubs.Clubs(ctx, amrita, amrita.SocietyID)
	if err != nil {
		return err
	}
	lake, circle := list[0].ID, arts[0].ID
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return err
	}
	y, m, d := time.Now().In(loc).Date()
	at := func(days, hour int) time.Time { return time.Date(y, m, d+days, hour, 0, 0, 0, loc) }
	today := on(y, m, d)
	year := on(y, time.April, 1)
	if today.Time.Before(year.Time) {
		year = on(y-1, time.April, 1)
	}

	book, err := books.OpenClubBook(ctx, karan, lake, accounting.NewClubBook{YearStartsOn: year})
	if did(s, book, err); s.err != nil {
		return s.err
	}
	bank, err := books.AddMoneyAccount(ctx, karan, book, accounting.NewMoneyAccount{Name: "Club account", Kind: "bank", BankName: ptr("City Bank, Lake Road"), Ending: ptr("8765")})
	did(s, bank, err)

	did(s, lake, clubs.UpdateClub(ctx, kavya, lake, club.Change{
		Name: lakeClub, Description: ptr("Tennis, swimming and a terrace restaurant by the lake."), Contact: ptr("Desk by the pool, +91 80000 22222"), Status: "active",
		Rules: club.Rules{DueDays: 7, BlockAfterDays: 15, FullRefundHours: 24, PartRefundHours: 4, PartRefundPercent: 50, WaitlistUntilHours: 2}, Version: 1,
	}))
	plan := func(by *authorization.Principal, of uuid.UUID, name, about, kind, period string, price int64, people int16) uuid.UUID {
		id, err := clubs.AddPlan(ctx, by, of, club.NewPlan{Name: name, Description: &about, Kind: kind, Period: period, PriceMinor: price, MaxPeople: people})
		return did(s, id, err)
	}
	single := plan(kavya, lake, "Single", "Everything the club has, for one person.", "individual", "month", 150_000, 1)
	family := plan(kavya, lake, "Family", "For up to five people of one home.", "family", "quarter", 750_000, 5)
	plan(kavya, lake, "Company", "For the staff of a company.", "corporate", "year", 9_000_000, 20)
	plan(amrita, circle, "Friend of the circle", "Free. Come and join in.", "individual", "year", 0, 1)

	daily := func(opens, closes int16) (out []club.Hours) {
		for day := range int16(7) {
			out = append(out, club.Hours{Weekday: day, Opens: opens * 60, Closes: closes * 60})
		}
		return out
	}
	thing := func(name string, capacity int16) club.Resource {
		return club.Resource{Name: name, Capacity: capacity, Status: "active"}
	}
	facility := func(kind string, hours []club.Hours, rules club.FacilityRules, things ...club.Resource) uuid.UUID {
		id, err := clubs.AddFacility(ctx, kavya, lake, club.NewFacility{Kind: kind, FacilityRules: rules, Resources: things, Hours: hours})
		return did(s, id, err)
	}
	tennis := facility("sport", daily(6, 22), club.FacilityRules{
		Name: "Tennis", Description: ptr("Two hard courts with lights."), SlotMinutes: 60, Whole: true, PriceMinor: 20_000, GuestFeeMinor: 10_000, MaxGuests: 3, BookAheadDays: 7, MaxOpen: ptr(int16(3)),
	}, thing("Court 1", 4), thing("Court 2", 4))
	facility("pool", append(daily(6, 10), daily(16, 20)...), club.FacilityRules{
		Name: "Pool", Description: ptr("25 metres. A lifeguard is there at all times."), SlotMinutes: 60, GuestFeeMinor: 15_000, MaxGuests: 2, BookAheadDays: 3,
	}, thing("Pool", 20))
	terrace := facility("restaurant", daily(12, 23), club.FacilityRules{
		Name: "Terrace", Description: ptr("Lunch and dinner with a view of the lake."), SlotMinutes: 60, Whole: true, MaxGuests: 6, BookAheadDays: 14,
	}, thing("Table 1", 2), thing("Table 2", 4), thing("Table 3", 8))
	hall := facility("room", daily(7, 22), club.FacilityRules{
		Name: "Hall", SlotMinutes: 120, Whole: true, PriceMinor: 200_000, MaxGuests: 50, BookAheadDays: 60,
	}, thing("Hall", 60))
	if s.err != nil {
		return s.err
	}

	dish := func(section, name, about string, price int64) uuid.UUID {
		id, err := clubs.AddMenuItem(ctx, kavya, terrace, club.NewDish{Section: section, Name: name, Description: ptr(about), PriceMinor: price})
		return did(s, id, err)
	}
	soup := dish("Starters", "Tomato soup", "With basil and toast.", 14_000)
	thali := dish("Mains", "Lake thali", "Dal, two vegetables, rice, roti and curd.", 28_000)
	dish("Mains", "Grilled sandwich", "Cheese, tomato and green chutney.", 18_000)
	lime := dish("Drinks", "Fresh lime soda", "Sweet, salted or both.", 9_000)

	things, err := clubs.Facilities(ctx, kavya, lake)
	if did(s, things, err); s.err != nil {
		return s.err
	}
	var room *uuid.UUID
	for _, f := range things {
		if f.ID == hall {
			room = f.Resources[0].ID
		}
	}
	event := func(facts club.EventFacts, starts, ends time.Time, weeks int) uuid.UUID {
		id, err := clubs.AddEvent(ctx, kavya, lake, club.NewEvent{EventFacts: facts, Dates: club.Dates{StartsAt: starts, EndsAt: ends, Weeks: weeks}}, "")
		return did(s, id, err)
	}
	yoga := event(club.EventFacts{
		Kind: "class", Title: "Morning yoga", Description: ptr("For beginners and everyone else. Bring a mat."), LedBy: ptr("Uma Rao"), ResourceID: room, Capacity: 15, PriceMinor: 25_000,
	}, at(2, 7), at(2, 8), 6)
	event(club.EventFacts{
		Kind: "event", Title: "Quiz night", Description: ptr("Teams of four. The kitchen stays open."), Place: ptr("Terrace"), Capacity: 40, GuestFeeMinor: 20_000, MaxGuests: 3,
	}, at(9, 19), at(9, 22), 1)

	home, err := clubs.Household(ctx, rohan, lake)
	if did(s, home, err); s.err != nil {
		return s.err
	}
	apply := func(by *authorization.Principal, plan uuid.UUID, note *string, others ...uuid.UUID) uuid.UUID {
		id, err := clubs.Apply(ctx, by, lake, club.Application{PlanID: plan, ResidentIDs: others, Note: note}, "")
		return did(s, id, err)
	}
	var others []uuid.UUID
	for _, x := range home[1:] {
		if x.Name == "Ira Resident" {
			others = append(others, x.ID)
		}
	}
	rohans, hemas := apply(rohan, family, ptr("We play on weekends."), others...), apply(hema, single, nil)
	apply(prem, single, ptr("Mostly for the pool."))
	for _, id := range []uuid.UUID{rohans, hemas} {
		did(s, id, clubs.Approve(ctx, kavya, id, club.Approval{}))
	}
	if s.err != nil {
		return s.err
	}
	people := func(id uuid.UUID) (out []uuid.UUID) {
		m, err := clubs.Membership(ctx, kavya, id)
		did(s, id, err)
		for _, x := range m.People {
			out = append(out, x.ID)
		}
		return out
	}
	pay := func(bill *uuid.UUID, amount int64, method string) {
		if s.err == nil {
			id, err := clubs.TakePayment(ctx, dev, *bill, club.Payment{HappenedOn: pgtype.Date{Time: today.Time, Valid: true}, AmountMinor: amount, Method: method, MoneyAccountID: bank}, "")
			did(s, id, err)
		}
	}
	first, err := clubs.Membership(ctx, kavya, rohans)
	if did(s, first, err); s.err != nil {
		return s.err
	}
	pay(first.Terms[0].BillID, 750_000, "upi")

	reserve := func(by *authorization.Principal, in club.NewBooking) {
		id, err := clubs.Book(ctx, by, lake, in, "")
		did(s, id, err)
	}
	reserve(rohan, club.NewBooking{FacilityID: &tennis, StartsAt: ptr(at(1, 7)), PersonIDs: people(rohans), Guests: []string{"Meena Friend"}})
	reserve(hema, club.NewBooking{FacilityID: &tennis, StartsAt: ptr(at(1, 7)), PersonIDs: people(hemas)[:1]})
	reserve(hema, club.NewBooking{FacilityID: &terrace, StartsAt: ptr(at(1, 20)), PersonIDs: people(hemas)[:1], Guests: []string{"Hari Friend", "Lata Friend"}})
	class, err := clubs.Event(ctx, kavya, yoga)
	if did(s, class, err); s.err != nil {
		return s.err
	}
	reserve(rohan, club.NewBooking{SessionID: &class.Dates[0].ID, PersonIDs: people(rohans)[:1]})

	order := func(in club.NewOrder) uuid.UUID {
		id, err := clubs.AddOrder(ctx, wilma, terrace, in, "")
		return did(s, id, err)
	}
	served := order(club.NewOrder{MembershipID: &hemas, Items: []club.Wanted{{MenuItemID: thali, Quantity: 2}, {MenuItemID: lime, Quantity: 2}}})
	did(s, served, clubs.BillOrder(ctx, wilma, served, club.OrderVersion{Version: 1}))
	order(club.NewOrder{CustomerName: ptr("Walk-in, by the window"), Items: []club.Wanted{{MenuItemID: soup, Quantity: 1}}})
	return s.err
}
