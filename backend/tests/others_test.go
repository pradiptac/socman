package tests

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// What came with phase 23 for the money: those who own no home, prices in steps, fees for parking, and a budget by month.

type otherBill struct {
	ID         uuid.UUID
	Label      *string
	Status     string
	TotalMinor int     `json:"total_minor"`
	PaidMinor  int     `json:"paid_minor"`
	OpenMinor  int     `json:"open_minor"`
	TaxNumber  *string `json:"tax_number"`
	Lines      []struct {
		Description string
		AmountMinor int `json:"amount_minor"`
	}
	Payments []struct {
		ID     uuid.UUID
		Status string
	}
	EntryID *uuid.UUID `json:"entry_id"`
}

func (h *till) otherBill(id uuid.UUID) otherBill {
	h.t.Helper()
	return data[otherBill](h.accountant.do("GET", "/payer-bills/"+id.String(), nil).want(200))
}

func others(id uuid.UUID, what string) string { return "/payer-runs/" + id.String() + "/" + what }

func TestBillsForShopsAndOthers(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.omana.do("GET", h.of("payers"), nil).want(403)
	h.president.do("POST", h.of("payers"), object{"name": "Corner shop", "kind": "shop"}).want(403)
	add := func(name, kind string) uuid.UUID {
		t.Helper()
		return data[created](h.accountant.do("POST", h.of("payers"), object{"name": name, "kind": kind, "tax_number": "27AAAPL1234C1ZV"}).want(201)).ID
	}
	shop, tower := add("Corner shop", "shop"), add("Tower One", "tower")
	h.accountant.do("POST", h.of("payers"), object{"name": "corner SHOP", "kind": "shop"}).want(422)
	tax := data[created](h.treasurer.do("POST", h.of("taxes"), object{"name": "GST", "rate_basis_points": 1800, "account_id": h.account["2200"], "basis": "Our accountant said so"}).want(201)).ID
	due := func(payer uuid.UUID, name string, minor int, more ...object) response {
		return h.accountant.do("POST", "/payers/"+payer.String()+"/dues",
			with(object{"name": name, "account_id": h.account["4900"], "amount_minor": minor, "first_month": iso(firstOf(h.today))}, more...))
	}
	due(shop, "Rent", 0).want(422)
	due(shop, "Rent", 1, object{"account_id": h.account["1100"]}).want(422)
	rent := data[created](due(shop, "Rent", 500_000, object{"tax_ids": []uuid.UUID{tax}}).want(201)).ID
	due(shop, "Water", 20_000).want(201)
	due(tower, "Roof", 900_000).want(201)

	month := object{"month": iso(firstOf(h.today)), "issue_on": iso(h.today)}
	prepare := func(body object) response { return h.accountant.do("POST", h.of("payer-runs"), body) }
	prepare(with(month, object{"month": iso(firstOf(h.today).AddDate(0, -1, 0))})).wantCode(409, "NOTHING_DUE")
	run := data[created](prepare(month).want(201)).ID
	prepare(month).wantCode(409, "NOTHING_DUE") // Each amount is on one bill for a month.
	h.accountant.do("POST", others(run, "approve"), nil).want(403)
	if n := scalar[int](h.env, `SELECT count(*) FROM finance.journals`); n != 0 {
		t.Errorf("bills that nobody approved are in the books: %d entries", n)
	}
	h.treasurer.do("POST", others(run, "reject"), object{"reason": "The rent is wrong"}).want(204)
	if got := data[[]struct{}](h.treasurer.do("GET", "/approvals", nil).want(200)); len(got) != 0 {
		t.Errorf("%d decisions still wait", len(got))
	}
	// A wrong amount goes, although the bill that was sent back names it.
	h.accountant.do("DELETE", "/payer-dues/"+rent.String(), nil).want(204)
	h.accountant.do("DELETE", "/payer-dues/"+rent.String(), nil).want(404)
	rent = data[created](due(shop, "Rent", 500_000, object{"tax_ids": []uuid.UUID{tax}}).want(201)).ID
	run = data[created](prepare(month).want(201)).ID
	if got := atOnce(func() response { return h.treasurer.do("POST", others(run, "approve"), nil) }, func() response { return h.treasurer.do("POST", others(run, "approve"), nil) }); got[204] != 1 {
		t.Fatalf("approved twice at once: %v", got)
	}
	h.accountant.do("DELETE", "/payer-dues/"+rent.String(), nil).wantCode(409, "IN_USE")
	bills := map[uuid.UUID]otherBill{}
	for _, b := range data[struct {
		Bills []struct {
			ID      uuid.UUID
			PayerID uuid.UUID `json:"payer_id"`
		}
	}](h.accountant.do("GET", "/payer-runs/"+run.String(), nil).want(200)).Bills {
		bills[b.PayerID] = h.otherBill(b.ID)
	}
	b := bills[shop]
	if b.TotalMinor != 500_000+90_000+20_000 || b.Label == nil || !strings.HasPrefix(*b.Label, "N") || len(b.Lines) != 3 || b.EntryID == nil || b.TaxNumber == nil {
		t.Fatalf("the bill of the shop: %+v", b)
	}
	if got := h.on("1150"); got != 610_000+900_000 {
		t.Errorf("others owe %d in the books", got)
	}
	if got := h.on("1100"); got != 0 {
		t.Errorf("homes owe %d, and nobody billed them", got)
	}

	pay := func(c *client, minor int) response {
		return c.do("POST", "/payer-bills/"+b.ID.String()+"/payments", object{"money_account_id": h.bank, "method": "transfer", "received_on": iso(h.today), "amount_minor": minor})
	}
	pay(h.president, 1).want(403)
	pay(h.accountant, 610_001).want(422)
	paid := data[created](pay(h.accountant, 600_000).want(201)).ID
	if b = h.otherBill(b.ID); b.OpenMinor != 10_000 || len(b.Payments) != 1 {
		t.Errorf("after a payment: %+v", b)
	}
	// A bill with a payment stays. A payment is undone first, by two people.
	correct := func(kind string, id uuid.UUID) response {
		return h.accountant.do("POST", h.of("corrections"), object{"kind": kind, "subject_id": id, "reason": "A mistake"})
	}
	if s := correct("payer_bill", b.ID).status; s != 409 && s != 422 {
		t.Errorf("a paid bill can be cancelled: %d", s)
	}
	undo := data[created](correct("payer_payment", paid).want(201)).ID
	h.accountant.do("POST", decide(undo, "approve"), nil).want(403)
	h.treasurer.do("POST", decide(undo, "approve"), nil).want(204)
	if b = h.otherBill(b.ID); b.OpenMinor != 610_000 || b.Payments[0].Status != "reversed" {
		t.Errorf("after the payment was undone: %+v", b)
	}
	cancel := data[created](correct("payer_bill", b.ID).want(201)).ID
	h.treasurer.do("POST", decide(cancel, "approve"), nil).want(204)
	if b = h.otherBill(b.ID); b.Status != "cancelled" || h.on("1150") != 900_000 || h.on("1001")+h.on("1002") != 0 {
		t.Errorf("after the bill was cancelled: %+v, others owe %d", b, h.on("1150"))
	}
	// What was cancelled may be billed again.
	h.accountant.do("POST", "/payer-dues/"+rent.String()+"/end", object{"last_month": iso(firstOf(h.today))}).want(204)
	again := data[created](prepare(month).want(201)).ID
	h.accountant.do("POST", others(again, "withdraw"), nil).want(204)

	// One bill for something else.
	single := data[created](prepare(object{"payer_id": tower, "title": "Repair of the roof", "issue_on": iso(h.today), "lines": []object{{"description": "Tiles", "account_id": h.account["4900"], "amount_minor": 1234}}}).want(201)).ID
	h.treasurer.do("POST", others(single, "approve"), nil).want(204)
	if got := h.on("1150"); got != 901_234 {
		t.Errorf("others owe %d after one more bill", got)
	}
	// Homes never see any of it.
	h.omana.do("GET", "/payer-runs/"+run.String(), nil).want(403)
	h.omana.do("GET", "/payers/"+shop.String(), nil).want(403)
}

func TestBillsForOthersByThemselves(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	shop := data[created](h.accountant.do("POST", h.of("payers"), object{"name": "Corner shop", "kind": "shop"}).want(201)).ID
	h.accountant.do("POST", "/payers/"+shop.String()+"/dues", object{"name": "Rent", "account_id": h.account["4900"], "amount_minor": 100, "first_month": iso(h.start)}).want(201)
	h.treasurer.do("PUT", h.of("bill-settings"), h.settings(object{"auto_bill_day": 1})).want(204)
	h.exec(`UPDATE finance.books SET auto_billed_month = NULL WHERE id = $1`, h.book)
	h.sweep()
	h.sweep()
	if got := scalar[string](h.env, `SELECT string_agg(status || ' ' || month, ',') FROM finance.payer_runs`); got != "in_review "+iso(firstOf(h.today)) {
		t.Errorf("the bills that were prepared: %q", got)
	}
}

func TestPriceInSteps(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	meter := data[created](h.treasurer.do("POST", h.of("meters"), object{"name": "Water", "measure": "kL"}).want(201)).ID
	read := func(day time.Time, a, b int) {
		t.Helper()
		h.accountant.do("POST", "/meters/"+meter.String()+"/readings", object{"read_on": iso(day), "readings": []object{{"unit_id": h.a1, "reading_milli": a}, {"unit_id": h.a2, "reading_milli": b}}}).want(204)
	}
	read(h.start, 0, 0)
	read(h.start.AddDate(0, 1, 0), 10_000, 25_500)
	water := object{"name": "Water", "account_id": h.account["4100"], "method": "by_meter", "amount_minor": 1000, "first_month": iso(h.start), "meter_id": meter}
	steps := func(list ...object) object { return object{"steps": list} }
	step := func(above, price int) object { return object{"above_milli": above, "price_minor": price} }
	h.accountant.do("POST", h.of("charges"), with(water, steps(step(10_000, 2000), step(10_000, 3000)))).want(422)
	h.accountant.do("POST", h.of("charges"), with(water, steps(step(0, 2000)))).want(422)
	h.accountant.do("POST", h.of("charges"), with(water, steps(step(10_000, 2000), step(20_000, 4000)))).want(201)
	run := h.prepare(1)
	if b := h.bill(h.accountant, h.billOf(run, h.a1)); b.TotalMinor != 10_000 {
		t.Errorf("up to the first step: %+v", b)
	}
	// 10 at 10.00, 10 at 20.00 and 5.5 at 40.00.
	if b := h.bill(h.accountant, h.billOf(run, h.a2)); b.TotalMinor != 10_000+20_000+22_000 || !strings.Contains(b.Lines[0].Description, "10 + 10 + 5.5") {
		t.Errorf("over two steps: %+v", b)
	}
}

func TestFeeForParking(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	for label, status := range map[string]string{"B-1": "active", "B-2": "active", "B-3": "closed"} {
		h.exec(`INSERT INTO property.parking_places (tenant_id, society_id, label, unit_id, status, created_by) VALUES ($1, $2, $3, $4, $5, $6)`, h.tenant, h.society, label, h.a1, status, h.omanaPerson.ID)
	}
	h.charge("Maintenance", 100)
	h.charge("Parking", 30_000, object{"method": "per_parking"})
	run := h.prepare(0)
	if b := h.bill(h.accountant, h.billOf(run, h.a1)); b.TotalMinor != 60_100 || b.Lines[1].Description != "Parking (B-1, B-2)" {
		t.Errorf("with two places: %+v", b)
	}
	if b := h.bill(h.accountant, h.billOf(run, h.a2)); b.TotalMinor != 100 {
		t.Errorf("without a place: %+v", b)
	}
}

func TestBudgetByMonth(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	type view struct {
		YearID uuid.UUID `json:"year_id"`
		Months []string
		Lines  []struct {
			Code   string
			Months []struct {
				PlannedMinor *int `json:"planned_minor"`
				SpentMinor   int  `json:"spent_minor"`
				ByHand       bool `json:"by_hand"`
			}
		}
	}
	plan := func() (out []int, spent int, got view) {
		got = data[view](h.accountant.do("GET", h.of("budget-months"), nil).want(200))
		for _, l := range got.Lines {
			if l.Code != "5300" {
				continue
			}
			for _, m := range l.Months {
				if m.PlannedMinor != nil {
					out = append(out, *m.PlannedMinor)
				}
				spent += m.SpentMinor
			}
		}
		return out, spent, got
	}
	_, _, v := plan()
	account := h.account["5300"]
	year := func(minor int) response {
		return h.treasurer.do("PUT", h.of("budget"), object{"year_id": v.YearID, "lines": []object{{"account_id": account, "amount_minor": minor}}})
	}
	set := func(c *client, amounts ...any) response {
		months := []object{}
		for i, a := range amounts {
			months = append(months, object{"month": v.Months[i], "amount_minor": a})
		}
		return c.do("PUT", h.of("budget-months"), object{"year_id": v.YearID, "account_id": account, "months": months})
	}
	set(h.treasurer, 1).want(422) // There is no budget for the year yet.
	year(1_000).want(204)
	months, _, _ := plan()
	sum := 0
	for _, m := range months {
		sum += m
		if m != 83 && m != 84 {
			t.Errorf("a month has %d", m)
		}
	}
	if len(months) != 12 || sum != 1_000 {
		t.Fatalf("the plan by month: %v", months)
	}
	set(h.accountant, 500).want(403)
	set(h.treasurer, 1_001).want(422)
	set(h.treasurer, 450, 0).want(204)
	if months, _, _ = plan(); months[0] != 450 || months[1] != 0 || months[2] != 55 {
		t.Errorf("after two months were set: %v", months)
	}
	year(400).want(422) // Less than the months that were set.
	set(h.treasurer, nil).want(204)
	if months, _, _ = plan(); months[1] != 0 || months[0] < 90 {
		t.Errorf("after a month got its share back: %v", months)
	}
	h.accountant.do("POST", h.of("expenses"), object{"paid_on": iso(h.today), "payee": "Shop", "description": "Bulbs", "account_id": account, "money_account_id": h.cash, "method": "cash", "amount_minor": 70}).want(201)
	if _, spent, _ := plan(); spent != scalar[int](h.env, `SELECT COALESCE(sum(change_minor), 0) FROM finance.ledger WHERE account_id = $1`, account) {
		t.Errorf("%d was spent", spent)
	}
}
