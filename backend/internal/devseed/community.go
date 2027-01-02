package devseed

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/community"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/manners"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/security"
)

// neighbours adds adverts, a pet and a helper whom others can find.
func neighbours(ctx context.Context, db *database.DB) error {
	var sara, hema, rohan, arjun *authorization.Principal
	var home, lakshmi uuid.UUID
	if err := db.SystemTx(ctx, func(q *dbgen.Queries) (err error) {
		for email, p := range map[string]**authorization.Principal{
			"secretary@example.com": &sara, "host@example.com": &hema, "resident@example.com": &rohan, "lakeview.admin@example.com": &arjun,
		} {
			if *p, err = office(ctx, q, email); err != nil {
				return err
			}
		}
		if home, err = q.FirstUnitOf(ctx, dbgen.FirstUnitOfParams{SocietyID: hema.SocietyID, UserID: hema.UserID}); err != nil {
			return err
		}
		helpers, err := q.ListHelpers(ctx, dbgen.ListHelpersParams{SocietyID: sara.SocietyID, BeforeAt: time.Now().AddDate(1, 0, 0), BeforeID: uuid.Max, RowLimit: 100})
		for _, h := range helpers {
			if h.Name == "Lakshmi" {
				lakshmi = h.ID
			}
		}
		return err
	}); err != nil {
		return err
	}
	// None of these shows a number, so no key is ever used.
	s, service := &seeder{ctx: ctx}, community.NewService(db, nil, &secure.Box{})
	did(s, home, service.SetSettings(ctx, sara, sara.SocietyID, community.Settings{AdvertsOn: true, Rules: ptr("No medicine, no alcohol and no weapons.")}))
	for _, p := range []*authorization.Principal{hema, rohan} {
		did(s, home, service.AcceptRules(ctx, p, p.SocietyID, community.Agreement{Version: manners.Rules}))
	}
	write := func(p *authorization.Principal, in community.NewAdvert) {
		id, err := service.AddAdvert(ctx, p, p.SocietyID, in, "")
		did(s, id, err)
	}
	price := func(rupees int64) *int64 { return ptr(rupees * 100) }
	write(hema, community.NewAdvert{Kind: "sell", AdvertDetails: community.AdvertDetails{
		Title: "Study table with a lamp", Body: "Teak, four years old, no scratches. You carry it down from the second floor.", PriceMinor: price(3500), PricePer: "once",
	}})
	write(hema, community.NewAdvert{Kind: "service", AdvertDetails: community.AdvertDetails{
		Title: "Maths lessons for classes 6 to 10", Body: "I teach at a school and have time on weekday evenings.", PriceMinor: price(400), PricePer: "hour",
	}})
	write(hema, community.NewAdvert{Kind: "give", AdvertDetails: community.AdvertDetails{
		Title: "Baby clothes, up to one year", Body: "Two bags, washed.", PricePer: "once",
	}})
	shop, err := service.OpenShop(ctx, hema, hema.SocietyID, community.ShopDetails{
		Name: "Hema's kitchen", About: "Pickles and sweets from my own kitchen. I cook on Saturdays.", Terms: ptr("UPI or cash when you collect it from B-201."),
	})
	did(s, shop, err)
	sell := func(name, about, unit string, rupees int64) {
		id, err := service.AddShopItem(ctx, hema, shop, community.ShopItemDetails{Name: name, About: ptr(about), Unit: unit, PriceMinor: rupees * 100, Available: true})
		did(s, id, err)
	}
	sell("Mango pickle", "Raw mango, chilli, mustard oil, salt.", "1 jar", 180)
	sell("Coconut laddu", "Coconut, sugar, milk, cardamom.", "box of 6", 120)
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return err
	}
	y, m, d := time.Now().In(loc).Date()
	day := func(offset int) pgtype.Date {
		return pgtype.Date{Time: time.Date(y, m, d+offset, 0, 0, 0, 0, time.UTC), Valid: true}
	}
	pet, err := service.AddPet(ctx, hema, home, community.PetDetails{Name: "Simba", Kind: "dog", VaccinatedOn: day(-200), VaccinationDue: day(165), Shared: true}, "")
	did(s, pet, err)
	did(s, lakshmi, security.NewService(db, &secure.Box{}, nil, false).ListHelper(ctx, arjun, lakshmi, security.Listing{FreeTimes: ptr("Weekday mornings")}))
	return s.err
}
