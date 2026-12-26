package devseed

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/procurement"
)

// principals loads the people who do something here, as they are after signing in.
func principals(ctx context.Context, db *database.DB, emails ...string) ([]*authorization.Principal, error) {
	out := make([]*authorization.Principal, len(emails))
	err := db.SystemTx(ctx, func(q *dbgen.Queries) (err error) {
		for i, email := range emails {
			if out[i], err = office(ctx, q, email); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

// settle gives people who were invited the password that all seeded people have.
func settle(ctx context.Context, db *database.DB, hash string, emails ...string) error {
	return db.SystemTx(ctx, func(q *dbgen.Queries) error {
		for _, email := range emails {
			u, err := q.GetUserByEmail(ctx, email)
			if err != nil {
				return err
			}
			if err := q.SetPassword(ctx, dbgen.SetPasswordParams{UserID: u.ID, PasswordHash: hash}); err != nil {
				return err
			}
			if err := q.ActivateUser(ctx, u.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

// purchasing gives Lakeview vendors, a budget, and purchases at every step.
func purchasing(ctx context.Context, db *database.DB, members *authorization.Service, hash string) error {
	who, err := principals(ctx, db, "purchasing@example.com", "joint.treasurer@example.com", "vice.president@example.com", "maintenance@example.com", "lakeview.admin@example.com")
	if err != nil {
		return err
	}
	pooja, jaya, vikram, manoj, arjun := who[0], who[1], who[2], who[3], who[4]
	s := &seeder{ctx: ctx}
	buying, books := procurement.NewService(db, nil, nil, members), accounting.NewService(db)

	places, err := buying.Places(ctx, pooja, pooja.SocietyID)
	if err != nil {
		return err
	}
	book := places[0].BookID
	options, err := buying.Options(ctx, pooja, book)
	if err != nil {
		return err
	}
	account, part := map[string]uuid.UUID{}, map[string]uuid.UUID{}
	for _, a := range options.Accounts {
		account[a.Name] = a.ID
	}
	for _, p := range options.Parts {
		part[p.Name] = p.ID
	}
	repairs := account["5300 Repairs and maintenance"]

	vendor := func(name, supplies, contact, email string, approve bool) uuid.UUID {
		id, err := buying.AddVendor(ctx, pooja, book, procurement.NewVendor{Name: name, Supplies: supplies, Email: &email, Phone: ptr("+91 80 0000 0100")})
		if did(s, id, err); s.err != nil {
			return id
		}
		person, err := buying.AddContact(ctx, pooja, id, procurement.NewContact{Name: contact, Email: &email})
		if did(s, person, err); approve && s.err == nil {
			did(s, id, buying.ApproveVendor(ctx, jaya, id))
			did(s, id, buying.InviteContact(ctx, pooja, person))
			did(s, id, settle(ctx, db, hash, email))
		}
		return id
	}
	pumps := vendor("Kaveri Pumps", "Pumps, valves and pipes", "Kiran Pumps", "pumps@example.com", true)
	tools := vendor("City Hardware", "Tools, paint and small parts", "Hema Hardware", "hardware@example.com", true)
	pest := vendor("Clear Home Pest Control", "Pest control", "Nitin Pest", "pest@example.com", true)
	vendor("Bright Paints", "Paint and painters", "Bharat Paints", "paints@example.com", false)
	if s.err != nil {
		return s.err
	}

	y, m, d := time.Now().Date()
	today := on(y, m, d)
	day := func(n int) time.Time { return today.Time.AddDate(0, 0, n) }

	request := func(by *authorization.Principal, title, reason string, needed int, items ...procurement.NewRequisitionItem) uuid.UUID {
		id, err := buying.AddRequisition(ctx, by, book, procurement.NewRequisition{Title: title, Reason: reason, NeededBy: accounting.Day(day(needed)), AccountID: &repairs, Items: items}, "")
		return did(s, id, err)
	}
	item := func(name, unit string, quantity float64, estimate int64) procurement.NewRequisitionItem {
		return procurement.NewRequisitionItem{Description: name, Unit: unit, Quantity: quantity, EstimateMinor: estimate}
	}
	order := func(requisition, from uuid.UUID, price int64) uuid.UUID {
		if s.err != nil {
			return uuid.Nil
		}
		did(s, requisition, buying.AcceptRequisition(ctx, pooja, requisition))
		r, err := buying.Requisition(ctx, pooja, requisition)
		if did(s, r, err); s.err != nil {
			return uuid.Nil
		}
		id, err := buying.AddOrder(ctx, pooja, requisition, procurement.NewOrder{
			VendorID: from, AccountID: repairs, DeliverBy: accounting.Day(day(7)), Items: []procurement.QuotedPrice{{RequisitionItemID: r.Items[0].ID, UnitPriceMinor: price}},
		}, "")
		return did(s, id, err)
	}

	// Delivered and rated.
	washers := item("Tap washer", "pieces", 50, 75_000)
	washers.PartID = ptr(part["Tap washer"])
	first := order(request(manoj, "Washers for the store", "The store is running low.", 5, washers), tools, 1_400)
	if s.err != nil {
		return s.err
	}
	did(s, first, buying.ApproveOrder(ctx, jaya, first))
	o, err := buying.Order(ctx, manoj, first)
	if did(s, o, err); s.err != nil {
		return s.err
	}
	receipt, err := buying.Receive(ctx, manoj, first, procurement.NewReceipt{ReceivedOn: today, Items: []procurement.ReceivedItem{{OrderItemID: o.Items[0].ID, Quantity: 50}}}, "")
	did(s, receipt, err)
	did(s, first, buying.Rate(ctx, manoj, first, procurement.Rating{Rating: 4, Note: ptr("Came a day late, all in good order.")}))
	// Above the first limit: the treasurer has agreed, and the president has not yet.
	second := order(request(manoj, "Valves for the water tank", "Two valves leak and cannot be repaired.", 10, item("Gate valve, 4 inch", "pieces", 4, 1_900_000)), pumps, 460_000)
	if s.err != nil {
		return s.err
	}
	did(s, second, buying.ApproveOrder(ctx, jaya, second))
	// Vendors are asked for prices.
	pump := request(manoj, "New pump for the basement", "The old one runs hot. Repairs would cost half of a new one.", 30, item("Water pump, 5 HP", "pieces", 1, 5_800_000), item("Fitting and testing", "job", 1, 600_000))
	if s.err != nil {
		return s.err
	}
	did(s, pump, buying.AcceptRequisition(ctx, pooja, pump))
	asked, err := buying.AskForQuotations(ctx, pooja, pump, procurement.NewQuotationRequest{Note: ptr("Please include delivery to the basement."), ClosesAt: time.Now().AddDate(0, 0, 6), VendorIDs: []uuid.UUID{pumps, tools}})
	did(s, asked, err)
	// Nobody has looked at this one.
	request(arjun, "Paint for the stairs in Aster", "The walls are marked after the lift repairs.", 21, item("Wall paint, white", "litres", 40, 960_000))

	contract, err := buying.AddContract(ctx, pooja, book, procurement.NewContract{
		VendorID: pest, Title: "Pest control for all buildings", Terms: ptr("One visit each month, and within two days when somebody calls."),
		StartsOn: accounting.Day(day(-320)), EndsOn: accounting.Day(day(45)), ValueMinor: 4_800_000, AccountID: repairs, ReminderDays: 30,
	}, "")
	if did(s, contract, err); s.err != nil {
		return s.err
	}
	did(s, contract, buying.ApproveContract(ctx, jaya, contract))
	did(s, contract, buying.ApproveContract(ctx, vikram, contract))

	years, err := books.Budget(ctx, jaya, book, uuid.Nil)
	if did(s, years, err); s.err != nil {
		return s.err
	}
	amounts := map[string]int64{"Repairs and maintenance": 12_000_000, "Security": 60_000_000, "Cleaning": 21_000_000, "Electricity and water": 24_000_000}
	budget := accounting.BudgetChange{YearID: years.YearID}
	for _, line := range years.Lines {
		if amount, ok := amounts[line.Name]; ok {
			budget.Lines = append(budget.Lines, accounting.BudgetAmount{AccountID: line.AccountID, AmountMinor: &amount})
		}
	}
	did(s, years, books.SetBudget(ctx, jaya, book, budget))
	return s.err
}
