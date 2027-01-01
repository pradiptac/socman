package devseed

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/dbgen"
)

// teams adds two maintenance teams and the kinds of requests that go to them.
func teams(ctx context.Context, q *dbgen.Queries, tenant, society uuid.UUID) (map[string]uuid.UUID, error) {
	out := map[string]uuid.UUID{}
	for _, t := range []struct {
		name  string
		kinds []string
	}{{"Plumbing", []string{"Water and drains"}}, {"Electrical", []string{"Electricity", "Lifts"}}} {
		id, err := q.CreateDepartment(ctx, dbgen.CreateDepartmentParams{TenantID: tenant, SocietyID: society, Name: t.name})
		if err != nil {
			return nil, err
		}
		out[t.name] = id
		for _, kind := range t.kinds {
			if out[kind], err = q.CreateTicketCategory(ctx, dbgen.CreateTicketCategoryParams{TenantID: tenant, SocietyID: society, Name: kind, DepartmentID: &id}); err != nil {
				return nil, err
			}
		}
	}
	for _, detail := range []string{"Blocked drain", "Leak from above", "No water"} {
		if _, err := q.CreateSubcategory(ctx, dbgen.CreateSubcategoryParams{TenantID: tenant, SocietyID: society, CategoryID: out["Water and drains"], Name: detail}); err != nil {
			return nil, err
		}
	}
	_, err := q.CreateTicketCategory(ctx, dbgen.CreateTicketCategoryParams{TenantID: tenant, SocietyID: society, Name: "Something else"})
	return out, err
}

// workshop gives the teams equipment, parts, regular work, and requests in every state.
func workshop(ctx context.Context, q *dbgen.Queries, tenant, society uuid.UUID, ids map[string]uuid.UUID) error {
	people := map[string]uuid.UUID{}
	for _, email := range []string{"resident@example.com", "plumbing@example.com", "technician@example.com", "maintenance@example.com"} {
		u, err := q.GetUserByEmail(ctx, email)
		if err != nil {
			return err
		}
		people[email] = u.ID
	}
	resident, boss, tom, manager := people["resident@example.com"], people["plumbing@example.com"], people["technician@example.com"], people["maintenance@example.com"]
	s := &seeder{ctx: ctx, q: q, tenant: tenant, society: society}
	event := func(kind string, id uuid.UUID, payload any, at time.Time) {
		b, err := json.Marshal(payload)
		did(s, b, err)
		_, err = q.AddOutboxEvent(ctx, dbgen.AddOutboxEventParams{TenantID: &tenant, AggregateType: "maintenance", AggregateID: id, EventType: kind, Payload: b, AvailableAt: &at})
		did(s, id, err)
	}

	asset := func(code, name, kind, place, maker string) uuid.UUID {
		id, err := q.CreateAsset(ctx, dbgen.CreateAssetParams{TenantID: tenant, SocietyID: society, Code: code, Name: name, CategoryID: ids[kind], Place: &place, Manufacturer: &maker, InstalledOn: on(2019, time.June, 1)})
		return did(s, id, err)
	}
	pump := asset("PMP-1", "Water pump", "Water and drains", "Basement", "Kirloskar")
	lift := asset("LFT-A", "Lift in Aster", "Lifts", "Aster", "Otis")
	asset("GEN-1", "Generator", "Electricity", "Behind the clubhouse", "Cummins")
	for i, hours := range []float64{4120, 4256, 4391} {
		id, err := q.AddAssetReading(ctx, dbgen.AddAssetReadingParams{TenantID: tenant, SocietyID: society, AssetID: pump, Name: "Running hours", Value: hours + float64(i)/2, ReadBy: tom})
		did(s, id, err)
	}

	today := time.Now().UTC().Truncate(24 * time.Hour)
	date := func(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }
	ends := today.AddDate(0, 2, 0)
	contract, err := q.CreateContract(ctx, dbgen.CreateContractParams{
		TenantID: tenant, SocietyID: society, Kind: "maintenance", Provider: "Swift Lift Services", Phone: ptr("+91 80 0000 0000"), Reference: ptr("SL-2219"),
		StartsOn: date(ends.AddDate(-1, 0, 1)), EndsOn: date(ends), Note: ptr("Four visits a year. Breakdowns within two hours."),
	})
	did(s, contract, err)
	n, err := q.AddContractAssets(ctx, dbgen.AddContractAssetsParams{ContractID: contract, SocietyID: society, AssetIds: []uuid.UUID{lift}})
	did(s, n, err)
	event("maintenance.contract_ending", contract, map[string]any{"ends_on": date(ends)}, ends.AddDate(0, 0, -30))

	next := today.AddDate(0, 0, 5)
	plan, err := q.CreatePlan(ctx, dbgen.CreatePlanParams{
		TenantID: tenant, SocietyID: society, Title: "Service the water pump", Instructions: ptr("Switch to the second pump first."), CategoryID: ids["Water and drains"], AssetID: &pump,
		AssigneeID: &tom, Checklist: []string{"Check the seals for leaks", "Grease the bearings", "Read the running hours"}, Every: 3, Unit: "month", FirstOn: date(next), NextOn: date(next), DaysToFinish: 3,
	})
	did(s, plan, err)
	event("maintenance.plan_due", plan, map[string]any{"next_on": date(next)}, next)

	for _, p := range []struct {
		name, unit      string
		minimum, onHand float64
		price           *int64
	}{{"Tap washer", "pieces", 20, 34, ptr(int64(1250))}, {"PVC pipe, 1 inch", "metres", 10, 18.5, nil}, {"Lift door roller", "pieces", 4, 4, ptr(int64(85000))}} {
		id, err := q.CreateSparePart(ctx, dbgen.CreateSparePartParams{TenantID: tenant, SocietyID: society, Name: p.name, Unit: p.unit, Place: ptr("Store room"), Minimum: p.minimum, PriceMinor: p.price})
		did(s, id, err)
		left, err := q.MoveStock(ctx, dbgen.MoveStockParams{Quantity: p.onHand, ID: id})
		did(s, left, err)
		moved, err := q.AddStockMovement(ctx, dbgen.AddStockMovementParams{TenantID: tenant, SocietyID: society, PartID: id, Kind: "received", Quantity: p.onHand, CreatedBy: manager})
		did(s, moved, err)
	}

	homes, err := q.FindGateUnits(ctx, dbgen.FindGateUnitsParams{SocietyID: society, Search: "Rohan"})
	if did(s, homes, err); s.err != nil {
		return s.err
	}
	now := time.Now().Truncate(time.Second)
	for _, r := range []struct {
		title, text, priority, state string
		age                          time.Duration
	}{
		{"Bathroom drain is slow", "The water stands for half an hour after a shower.", "normal", "closed", 9 * 24 * time.Hour},
		{"Tap in the kitchen drips", "It started last week and is getting worse.", "normal", "done", 30 * time.Hour},
		{"No hot water", "The geyser runs but the water stays cold.", "urgent", "assigned", 3 * time.Hour},
		{"Damp patch on the ceiling", "In the small bedroom, about the size of a plate.", "normal", "open", time.Hour},
	} {
		asked := now.Add(-r.age)
		number, err := q.NextTicketNumber(ctx, dbgen.NextTicketNumberParams{TenantID: tenant, SocietyID: society})
		did(s, number, err)
		id, err := q.CreateTicket(ctx, dbgen.CreateTicketParams{
			TenantID: tenant, SocietyID: society, Number: number, Kind: "request", CategoryID: ids["Water and drains"], DepartmentID: ptr(ids["Plumbing"]),
			Priority: r.priority, Title: r.title, Description: &r.text, UnitID: &homes[0].ID, HouseholdSince: on(2023, time.September, 1), CreatedBy: &resident,
			ForResident: true, Status: "open", CountsFrom: asked, ReplyDueAt: ptr(asked.Add(24 * time.Hour)), ResolveDueAt: asked.Add(5 * 24 * time.Hour),
		})
		if did(s, id, err); s.err != nil {
			return s.err
		}
		if r.state == "open" {
			continue
		}
		save := dbgen.SaveTicketParams{
			ID: id, CategoryID: ids["Water and drains"], DepartmentID: ptr(ids["Plumbing"]), Priority: r.priority, Status: r.state, AssigneeID: &tom,
			CountsFrom: asked, ReplyDueAt: ptr(asked.Add(24 * time.Hour)), RepliedAt: ptr(asked.Add(time.Hour)), ResolveDueAt: asked.Add(5 * 24 * time.Hour),
		}
		update := func(kind string, by uuid.UUID, text *string) {
			row := dbgen.AddTicketUpdateParams{TenantID: tenant, SocietyID: society, TicketID: id, Kind: kind, ActorID: &by, Text: text}
			if kind == "assigned" {
				row.AssigneeID = &tom
			}
			did(s, id, q.AddTicketUpdate(ctx, row))
		}
		update("assigned", boss, nil)
		if r.state != "assigned" {
			update("started", tom, nil)
			update("done", tom, ptr("Replaced a worn part and tested it for ten minutes."))
			save.DoneAt = ptr(asked.Add(26 * time.Hour))
		}
		if r.state == "closed" {
			update("closed", resident, nil)
			save.EndedAt, save.Rating = ptr(asked.Add(40*time.Hour)), ptr(int16(5))
		}
		did(s, id, q.SaveTicket(ctx, save))
		if r.state == "done" {
			event("maintenance.autoclose", id, map[string]any{"done_at": save.DoneAt}, save.DoneAt.Add(72*time.Hour))
		}
	}
	return s.err
}
