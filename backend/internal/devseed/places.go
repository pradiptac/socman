package devseed

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/amenity"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/database"
)

// places adds what the homes of Lakeview can book without a club. It needs the accounts, for the prices.
func places(ctx context.Context, db *database.DB) error {
	var manoj, rohan, hema *authorization.Principal
	home := map[string]uuid.UUID{}
	if err := db.SystemTx(ctx, func(q *dbgen.Queries) (err error) {
		if manoj, err = office(ctx, q, "maintenance@example.com"); err != nil {
			return err
		}
		if rohan, err = office(ctx, q, "resident@example.com"); err != nil {
			return err
		}
		if hema, err = office(ctx, q, "host@example.com"); err != nil {
			return err
		}
		rows, err := q.ListUnitsToBill(ctx, dbgen.ListUnitsToBillParams{Day: on(2026, time.January, 1), SocietyID: manoj.SocietyID})
		for _, u := range rows {
			home[u.Code] = u.ID
		}
		return err
	}); err != nil {
		return err
	}
	s := &seeder{ctx: ctx}
	service := amenity.NewService(db)
	settings, err := service.Settings(ctx, manoj, manoj.SocietyID)
	if did(s, settings, err); s.err != nil {
		return s.err
	}
	var income *uuid.UUID
	for _, account := range settings.Income {
		if account.Name == "Other income" {
			income = &account.ID
		}
	}
	daily := func(opens, closes int16) (out []amenity.Hours) {
		for day := range int16(7) {
			out = append(out, amenity.Hours{Weekday: day, Opens: opens * 60, Closes: closes * 60})
		}
		return out
	}
	add := func(rules amenity.Rules) uuid.UUID {
		id, err := service.AddPlace(ctx, manoj, manoj.SocietyID, rules)
		return did(s, id, err)
	}
	hall := add(amenity.Rules{
		Name: "Party hall", Description: ptr("Ground floor of block A, with a small kitchen and a stage."),
		Rules:       ptr("Music ends at 10 in the evening.\nLeave the hall as you found it, or book the cleaning.\nNothing is nailed or glued to the walls."),
		SlotMinutes: 120, MaxSlots: 4, GapMinutes: 60, BookingsAtOnce: 1, MaxPeople: 120, PriceMinor: 200_000, AccountID: income, DepositMinor: 500_000,
		NeedsApproval: true, BookAheadDays: 90, MaxPerMonth: ptr(int16(2)), FreeCancelHours: 48, KeepPercent: 50, Hours: daily(8, 22),
		Prices: []amenity.Price{{Name: "Weekend", Weekdays: []int16{0, 6}, FromMinute: 0, UntilMinute: 1440, PriceMinor: 300_000}},
		Extras: []amenity.Extra{{Name: "Chairs, ten", PriceMinor: 10_000, MaxQuantity: 12}, {Name: "Cleaning", PriceMinor: 80_000, MaxQuantity: 1}},
	})
	add(amenity.Rules{
		Name: "Guest room", Description: ptr("Two beds and a bathroom. Bring your own towels."), SlotMinutes: 1440, MaxSlots: 5, BookingsAtOnce: 2, MaxPeople: 3,
		PriceMinor: 120_000, AccountID: income, BookAheadDays: 60, FreeCancelHours: 24, KeepPercent: 100, Hours: daily(0, 24),
	})
	court := add(amenity.Rules{
		Name: "Badminton court", SlotMinutes: 60, MaxSlots: 2, BookingsAtOnce: 1, MaxPeople: 8, BookAheadDays: 14, MaxPerMonth: ptr(int16(8)), CanRepeat: true, FreeCancelHours: 0, Hours: daily(6, 22),
	})
	reading := add(amenity.Rules{
		Name: "Reading room", Description: ptr("Six quiet seats next to the office."), SlotMinutes: 60, MaxSlots: 3, BookingsAtOnce: 2, MaxPeople: 6,
		BookAheadDays: 14, FreeCancelHours: 48, CheckIn: true, Hours: daily(0, 24),
	})
	if s.err != nil {
		return s.err
	}
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return err
	}
	y, m, d := time.Now().In(loc).Date()
	at := func(days, hour int) time.Time { return time.Date(y, m, d+days, hour, 0, 0, 0, loc) }
	id, err := service.Book(ctx, rohan, court, amenity.NewBooking{UnitID: home["A-101"], StartsAt: at(1, 18), Slots: 1, People: 4, Weeks: 1}, "")
	did(s, id, err)
	// The guard expects somebody within the hour.
	id, err = service.Book(ctx, rohan, reading, amenity.NewBooking{UnitID: home["A-101"], StartsAt: at(0, time.Now().In(loc).Hour()+1), Slots: 1, People: 2, Weeks: 1}, "")
	did(s, id, err)
	party := at(20, 16)
	price := int64(400_000 + 50_000)
	if day := party.Weekday(); day == time.Saturday || day == time.Sunday {
		price += 200_000
	}
	id, err = service.Book(ctx, hema, hall, amenity.NewBooking{
		UnitID: home["B-201"], StartsAt: party, Slots: 2, People: 60, Purpose: ptr("Birthday of our daughter"), PriceMinor: price, Weeks: 1,
		Extras: []amenity.ExtraWanted{{Name: "Chairs, ten", Quantity: 5}},
	}, "")
	did(s, id, err)
	return s.err
}
