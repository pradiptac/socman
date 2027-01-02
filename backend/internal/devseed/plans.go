package devseed

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/subscription"
)

// customers adds staff of the platform, a reseller, and customers in each state. It runs with the first people.
func customers(ctx context.Context, q *dbgen.Queries, members *authorization.Service, staff uuid.UUID,
	tenant func(code, name, kind string) (uuid.UUID, error), society func(tenantID uuid.UUID, code, name, jurisdiction string) (uuid.UUID, error),
	member func(tenantID, societyID uuid.UUID, email, name string, roles ...string) error, people *[]uuid.UUID,
) error {
	for _, p := range [][3]string{
		{"prices@example.com", "Omar Platform", "platform_super_admin"},
		{"billing@example.com", "Bimal Billing", "platform_billing"},
		{"support@example.com", "Sana Support", "platform_support"},
		{"helpdesk@example.com", "Hari Helpdesk", "platform_support"},
		{"reports@example.com", "Rhea Reports", "platform_support"},
		{"operations@example.com", "Oona Operations", "platform_ops_admin"},
		{"auditor@example.com", "Asif Auditor", "platform_auditor"},
	} {
		id, err := members.GrantPlatformRole(ctx, q, p[0], p[1], p[2])
		if err != nil {
			return err
		}
		*people = append(*people, id)
	}
	coastal, err := tenant("coastal", "Coastal Property Services", "reseller")
	if err != nil {
		return err
	}
	if err := member(coastal, uuid.Nil, "coastal.admin@example.com", "Chitra Reseller", "tenant_admin"); err != nil {
		return err
	}
	for _, c := range []struct {
		code, name, email, admin, building string
	}{
		{"hilltop", "Hilltop Court", "hilltop.admin@example.com", "Hema Hilltop", "H"},
		{"maple", "Maple Gardens", "maple.admin@example.com", "Mohan Maple", "M"},
	} {
		id, err := tenant(c.code, c.name, "direct_customer")
		if err != nil {
			return err
		}
		place, err := society(id, c.code, c.name, "IN-KA")
		if err != nil {
			return err
		}
		if err := member(id, uuid.Nil, c.email, c.admin, "tenant_admin"); err != nil {
			return err
		}
		s := &seeder{ctx: ctx, q: q, tenant: id, society: place, by: &authorization.Principal{UserID: staff}}
		if s.building(c.building, c.name); s.err != nil {
			return s.err
		}
	}
	return nil
}

// plans enters invented prices, and brings some accounts further than the first day of their trial. It goes
// through the service, so that invoices are made the way they are in real use.
func plans(ctx context.Context, db *database.DB) error {
	now := time.Now()
	omar := &authorization.Principal{Context: authorization.ContextPlatform, MFAEnrolled: true, MFAVerifiedAt: &now}
	accounts := map[string]uuid.UUID{}
	if err := db.SystemTx(ctx, func(q *dbgen.Queries) error {
		u, err := q.GetUserByEmail(ctx, "prices@example.com")
		if err != nil {
			return err
		}
		omar.UserID, omar.DisplayName = u.ID, u.DisplayName
		tenants, err := q.ListTenants(ctx, dbgen.ListTenantsParams{BeforeAt: now.Add(time.Hour), RowLimit: 100})
		for _, t := range tenants {
			accounts[t.PlatformTenant.Code] = t.PlatformTenant.ID
		}
		return errors.Join(err, authorization.LoadGrants(ctx, q, omar))
	}); err != nil {
		return err
	}

	s := subscription.NewService(db)
	if err := s.UpdateSettings(ctx, omar, subscription.SettingsChange{
		SellerName: "CommunityOS (development)", SellerAddress: "1 Example Street\nBengaluru 560001", HowToPay: "Transfer to Example Bank, account 0000 1111, IFSC EXAM0000001.",
		TrialDays: 30, PayWithinDays: 15, GraceDays: 15, NumberPrefix: "DEV-", Version: 1,
	}); err != nil {
		return err
	}
	catalogue, err := s.Plans(ctx, omar)
	if err != nil {
		return err
	}
	ids := map[string]uuid.UUID{}
	for _, p := range catalogue.Plans {
		ids[p.Name] = p.ID
		each := map[string]int64{"Basic": 1000, "Standard": 2000, "Complete": 3000}[p.Name]
		if err := errors.Join(
			s.SetPrice(ctx, omar, p.ID, subscription.NewPrice{Currency: "INR", Term: "monthly", UnitMinor: each, MinimumMinor: 30 * each}),
			s.SetPrice(ctx, omar, p.ID, subscription.NewPrice{Currency: "INR", Term: "yearly", UnitMinor: each * 9 / 10, MinimumMinor: 27 * each}),
		); err != nil {
			return err
		}
	}

	coastal := accounts["coastal"]
	if err := s.PlaceUnder(ctx, omar, accounts["maple"], subscription.Placing{ResellerID: &coastal}); err != nil {
		return err
	}
	// Greenfield pays for a year, so that a development database stays useful. Hilltop forgot to choose.
	for code, days := range map[string]int{"greenfield": 1, "hilltop": 5} {
		if err := db.SystemTx(ctx, func(q *dbgen.Queries) error {
			b, err := q.LockSubscription(ctx, accounts[code])
			if err != nil {
				return err
			}
			b.TrialEndsOn = pgtype.Date{Time: b.TrialEndsOn.Time.AddDate(0, 0, -30-days), Valid: true}
			return q.SaveSubscription(ctx, dbgen.SaveSubscriptionParams{Status: b.Status, TrialEndsOn: b.TrialEndsOn, MonthsChecked: b.MonthsChecked, Version: b.Version, TenantID: b.TenantID})
		}); err != nil {
			return err
		}
	}
	green, err := s.Subscription(ctx, omar, accounts["greenfield"])
	if err != nil {
		return err
	}
	if err := s.ChooseFor(ctx, omar, accounts["greenfield"], subscription.Choice{PlanID: ids["Complete"], Term: "yearly", Version: green.Version}); err != nil {
		return err
	}
	if green, err = s.Subscription(ctx, omar, accounts["greenfield"]); err != nil {
		return err
	}
	if _, err := s.RecordPayment(ctx, omar, accounts["greenfield"], subscription.NewPayment{AmountMinor: green.OpenMinor, ReceivedOn: on(now.Year(), now.Month(), now.Day()), Reference: "NEFT 100200"}, "seed-greenfield"); err != nil {
		return err
	}
	return db.SystemTx(ctx, func(q *dbgen.Queries) error { return subscription.NewDays(ctx, q) })
}
