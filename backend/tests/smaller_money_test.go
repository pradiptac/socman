package tests

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

type fixedView struct {
	ID            uuid.UUID
	Status        string
	PastEnd       bool `json:"past_end"`
	InterestMinor int  `json:"interest_minor"`
	AmountMinor   int  `json:"amount_minor"`
	Account       string
	Steps         []struct {
		Kind          string
		InterestMinor int        `json:"interest_minor"`
		EntryID       *uuid.UUID `json:"entry_id"`
		Waiting       bool
	}
}

// See ADR-0076.
func TestFixedDeposits(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.entry(h.accountant, "1200", "3100", 1, h.start)
	look := func(id uuid.UUID) fixedView {
		t.Helper()
		return data[fixedView](h.accountant.do("GET", "/fixed-deposits/"+id.String(), nil).want(200))
	}
	act := func(id uuid.UUID, what string, body object) response {
		return h.accountant.do("POST", "/fixed-deposits/"+id.String()+"/"+what, body)
	}
	body := object{
		"bank": "Union Bank", "reference": "FD 17", "amount_minor": 500_000, "starts_on": iso(h.start), "ends_on": iso(h.today.AddDate(0, 0, 20)),
		"expected_interest_minor": 30_000, "money_account_id": h.bank,
	}
	h.accountant.do("POST", h.of("fixed-deposits"), with(body, object{"ends_on": iso(h.start)})).want(422)
	h.accountant.do("POST", h.of("fixed-deposits"), with(body, object{"money_account_id": h.a1})).want(422)
	h.omana.do("GET", h.of("fixed-deposits"), nil).want(403)
	h.omana.do("POST", h.of("fixed-deposits"), body).want(403)

	// Above the limit it waits for a second person, who posts the entry.
	id := data[created](h.accountant.do("POST", h.of("fixed-deposits"), body).want(201)).ID
	got := look(id)
	if got.Status != "waiting" || len(got.Steps) != 1 || !got.Steps[0].Waiting || h.on("1300") != 0 {
		t.Fatalf("before it is posted: %+v, %d in the books", got, h.on("1300"))
	}
	income := object{"happened_on": iso(h.today), "amount_minor": 1_000, "money_account_id": h.bank, "account_id": h.account["4300"]}
	act(id, "interest", income).want(409)
	entry := *got.Steps[0].EntryID
	if of := data[struct {
		SourceID uuid.UUID `json:"source_id"`
	}](h.accountant.do("GET", "/journals/"+entry.String(), nil).want(200)).SourceID; of != id {
		t.Errorf("the entry leads to %s", of)
	}
	h.accountant.do("PUT", "/journals/"+entry.String(), with(h.draft("1300", "3100", 7, h.start), object{"version": 1})).want(409)
	h.accountant.do("POST", journal(entry, "post"), object{"version": 1}).want(403)
	h.treasurer.do("POST", journal(entry, "post"), object{"version": 1}).want(204)
	if got = look(id); got.Status != "running" || got.PastEnd || h.on("1300") != 500_000 || got.Account != "Fixed deposits" {
		t.Errorf("after it was posted: %+v, %d in the books", got, h.on("1300"))
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM integrations.outbox_events WHERE event_type = 'finance.fixed_deposit'`); n != 1 {
		t.Errorf("%d reminders wait, where only the one of 7 days is still to come", n)
	}

	// Interest counts once the bank has paid it. Within the limit one person is enough, if they may post.
	h.limit(1_000_000)
	h.exec(`INSERT INTO iam.role_permissions (role_id, permission_id, access) SELECT r.id, p.id, 'any' FROM iam.roles r, iam.permissions p
		WHERE r.code = 'accountant' AND r.society_id IS NULL AND p.code = 'finance.journal.post' ON CONFLICT DO NOTHING`)
	act(id, "interest", with(income, object{"account_id": nil})).want(422)
	act(id, "interest", with(income, object{"account_id": h.account["5600"]})).want(422)
	act(id, "interest", with(income, object{"happened_on": iso(h.start.AddDate(0, 0, -1))})).want(422)
	act(id, "interest", income).want(201)
	if got = look(id); got.InterestMinor != 1_000 || h.on("4300") != -1_000 {
		t.Errorf("after interest: %+v, %d as income", got, h.on("4300"))
	}
	// That the money was placed cannot be undone while interest rests on it.
	undo := object{"kind": "journal", "subject_id": entry, "reason": "A mistake"}
	if r := h.accountant.do("POST", h.of("corrections"), undo).want(409); !strings.Contains(string(r.body), "HAS_ENTRIES") {
		t.Errorf("got %s", r.body)
	}
	// Somebody took it out of the books by hand: the end would count twice.
	byHand := h.entry(h.accountant, "1200", "1300", 500_000, h.today)
	h.treasurer.do("POST", journal(byHand, "post"), object{"version": 1}).want(204)
	act(id, "end", object{"happened_on": iso(h.today), "amount_minor": 500_000, "money_account_id": h.bank}).wantCode(409, "NOT_IN_BOOKS")
	h.treasurer.do("POST", decide(h.correct("journal", byHand), "approve"), nil).want(204)
	// The bank pays back less than it got, because it ended early and the bank took back interest.
	act(id, "end", object{"happened_on": iso(h.today), "amount_minor": 499_400, "money_account_id": h.bank}).want(422)
	act(id, "end", object{"happened_on": iso(h.today), "amount_minor": 499_400, "money_account_id": h.bank, "account_id": h.account["4300"]}).want(201)
	if got = look(id); got.Status != "ended" || got.InterestMinor != 400 || h.on("1300") != 0 || h.on("4300") != -400 {
		t.Errorf("at the end: %+v, %d in the books", got, h.on("1300"))
	}
	act(id, "interest", income).want(409)
	// The end was wrong: undone, it goes on.
	h.treasurer.do("POST", decide(h.correct("journal", *got.Steps[2].EntryID), "approve"), nil).want(204)
	if got = look(id); got.Status != "running" || len(got.Steps) != 2 || h.on("1300") != 500_000 {
		t.Errorf("after the end was undone: %+v", got)
	}
	act(id, "remove", nil).want(409)
	h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE event_type = 'finance.fixed_deposit'`)
	h.work()
	if n := scalar[int](h.env, `SELECT count(*) FROM communications.notifications WHERE subject_type = 'fixed_deposit'`); n == 0 {
		t.Error("nobody heard that it ends soon")
	}

	// One that is in the books already makes no entry, and can be taken off the list again.
	old := data[created](h.accountant.do("POST", h.of("fixed-deposits"), with(body, object{"money_account_id": nil, "account_id": h.account["1200"]})).want(201)).ID
	if got = look(old); got.Status != "running" || got.Steps[0].EntryID != nil || got.Account != "Deposits paid" || h.on("1300") != 500_000 {
		t.Errorf("one from before: %+v", got)
	}
	act(old, "remove", nil).want(204)
	act(old, "remove", nil).want(409)
	if list := ids(h.accountant.do("GET", h.of("fixed-deposits"), nil).want(200)); len(list) != 1 || list[0] != id {
		t.Errorf("the list has %v", list)
	}
}

func TestMoneyForOnePurpose(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.charge("Maintenance", 100_000)
	h.charge("Painting", 30_000, object{"account_id": h.account["3200"]})
	both := object{"invoice_id": h.a1, "purpose_account_id": h.account["4100"]}
	h.accountant.do("POST", h.of("payments"), h.payment(h.a1, 1, h.start, both)).want(422)
	h.accountant.do("POST", h.of("payments"), h.payment(h.a1, 1, h.start, object{"purpose_account_id": h.account["1100"]})).want(422)

	// A year of maintenance, and something for everything.
	ahead := h.pay(h.a1, 150_000, h.start, object{"purpose_account_id": h.account["4100"]})
	rest := h.pay(h.a1, 10_000, h.start)
	type balance struct {
		Due      int `json:"due_minor"`
		Credit   int `json:"credit_minor"`
		Reserved int `json:"reserved_minor"`
	}
	expect := func(when string, want balance) {
		t.Helper()
		if got := data[balance](h.omana.do("GET", h.in("dues"), nil).want(200)); got != want {
			t.Errorf("%s: got %+v, want %+v", when, got, want)
		}
	}
	expect("before any bill", balance{0, 160_000, 150_000})
	first := h.billOf(h.send(h.prepare(0)), h.a1)
	// 100,000 for maintenance, and 10,000 of the 30,000 for painting.
	expect("after one bill", balance{20_000, 50_000, 50_000})
	second := h.billOf(h.send(h.prepare(1)), h.a1)
	expect("after two bills", balance{20_000 + 80_000, 0, 0})

	// Something is taken off the maintenance of the first bill. What was kept for it goes to the next bill, not to painting.
	line := h.reduced(h.accountant, first).Lines[0].ID
	h.treasurer.do("POST", decide(h.correct("credit_note", first, object{"lines": []object{{"line_id": line, "amount_minor": 40_000}}}), "approve"), nil).want(204)
	if a, b := h.reduced(h.accountant, first), h.reduced(h.accountant, second); a.OpenMinor != 20_000 || b.OpenMinor != 40_000 {
		t.Errorf("open: %d and %d", a.OpenMinor, b.OpenMinor)
	}
	expect("after the credit note", balance{60_000, 0, 0})

	// More than what is left for the purpose waits, until the office frees it.
	more := h.pay(h.a1, 50_000, h.today, object{"purpose_account_id": h.account["4100"]})
	expect("after more of it", balance{50_000, 40_000, 40_000})
	h.ned.do("POST", "/payments/"+more.String()+"/free", nil).want(403)
	h.accountant.do("POST", "/payments/"+rest.String()+"/free", nil).want(409)
	h.accountant.do("POST", "/payments/"+more.String()+"/free", nil).want(204)
	h.accountant.do("POST", "/payments/"+more.String()+"/free", nil).want(409)
	expect("once it is free", balance{10_000, 0, 0})
	// Undone, both bills are open again for as much as it paid.
	h.treasurer.do("POST", decide(h.correct("payment", ahead), "approve"), nil).want(204)
	expect("after the first was undone", balance{160_000, 0, 0})
}

func TestPurposeWithTax(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	tax := data[created](h.accountant.do("POST", h.of("taxes"), object{"name": "GST 18%", "rate_basis_points": 1800, "account_id": h.account["2400"], "basis": "amount", "kind": "added"}).want(201)).ID
	h.charge("Maintenance", 100_000, object{"tax_ids": []uuid.UUID{tax}})
	h.charge("Parking", 50_000, object{"account_id": h.account["4900"], "tax_ids": []uuid.UUID{tax}})
	h.pay(h.a1, 500_000, h.start, object{"purpose_account_id": h.account["4100"]})
	bill := h.reduced(h.accountant, h.billOf(h.send(h.prepare(0)), h.a1))
	if bill.PaidMinor != 118_000 || bill.OpenMinor != 59_000 {
		t.Errorf("paid %d, open %d", bill.PaidMinor, bill.OpenMinor)
	}
}

// Two parts that do not divide evenly still come to the whole tax.
func TestPurposePaysAllOfTheTax(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	tax := data[created](h.accountant.do("POST", h.of("taxes"), object{"name": "GST 18%", "rate_basis_points": 1800, "account_id": h.account["2400"], "basis": "amount", "kind": "added"}).want(201)).ID
	h.charge("Maintenance", 100_003, object{"tax_ids": []uuid.UUID{tax}})
	h.charge("Parking", 50_001, object{"account_id": h.account["4900"], "tax_ids": []uuid.UUID{tax}})
	for _, account := range []string{"4100", "4900"} {
		h.pay(h.a1, 500_000, h.start, object{"purpose_account_id": h.account[account]})
	}
	if bill := h.reduced(h.accountant, h.billOf(h.send(h.prepare(0)), h.a1)); bill.OpenMinor != 0 {
		t.Errorf("%d of %d is open", bill.OpenMinor, bill.TotalMinor)
	}
}

// Something taken off one part sets general money free, and not what is kept for another part.
func TestReductionLeavesThePurpose(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.charge("Maintenance", 1000)
	h.charge("Painting", 300, object{"account_id": h.account["3200"]})
	bill := h.billOf(h.send(h.prepare(0)), h.a1)
	general := h.pay(h.a1, 300, h.start)
	kept := h.pay(h.a1, 1000, h.start.AddDate(0, 0, 4), object{"purpose_account_id": h.account["4100"]})
	line := scalar[uuid.UUID](h.env, `SELECT id FROM finance.invoice_lines WHERE invoice_id = $1 AND amount_minor = 300`, bill)
	h.treasurer.do("POST", decide(h.correct("credit_note", bill, object{"lines": []object{{"line_id": line, "amount_minor": 300}}}), "approve"), nil).want(204)
	if a, b := h.paid(h.accountant, general).LeftMinor, h.paid(h.accountant, kept).LeftMinor; a != 300 || b != 0 {
		t.Errorf("free again: %d of the general money and %d of the maintenance", a, b)
	}
}

// Money for maintenance that is entered late does not prove that the water was paid in time.
func TestLateFeeAndMoneyForOnePurpose(t *testing.T) {
	t.Parallel()
	for water, want := range map[int]int{500: 0, 0: 1} {
		h := newTill(t)
		h.charge("Maintenance", 1000)
		if water > 0 {
			h.charge("Water", water, object{"account_id": h.account["4900"]})
		}
		h.treasurer.do("PATCH", "/books/"+h.book.String(), object{
			"legal_entity": object{"name": "Lake"}, "due_days": 10, "own_entry_limit_minor": 0, "late_fee_kind": "fixed", "late_fee_value": 500,
			"late_fee_grace_days": 5, "late_fee_basis": "Bye-law 71, confirmed by Anil", "version": 1,
		}).want(204)
		h.send(h.prepare(0))
		h.send(h.prepare(1))
		h.pay(h.a1, 12_000, h.start.AddDate(0, 0, 4), object{"purpose_account_id": h.account["4100"]})
		if n := scalar[int](h.env, `SELECT count(*) FROM finance.corrections WHERE kind = 'credit_note'`); n != want {
			t.Errorf("with %d for water: %d proposals to take the late fee back, want %d", water, n, want)
		}
	}
}

func TestBillsFromAFile(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.charge("Maintenance", 100_000)
	h.charge("Interest on arrears", 1, object{"account_id": h.account["4200"], "first_month": iso(h.start), "last_month": iso(h.start)})
	path := h.of("uploads/bills") + "?month=" + iso(h.start) + "&issue_on=" + iso(h.start)
	h.omana.csv(path, "Unit,For,Amount", "A-101,Maintenance,1").want(403)
	h.accountant.csv(h.of("uploads/bills"), "Unit,For,Amount", "A-101,Maintenance,1").want(422)
	bad := data[report](h.accountant.csv(path+"&save=true", "Unit,For,Amount", "A-101,Maintenance,-5", "A-101,Swimming,5", "A-102,Maintenance,5", "A-102,maintenance,6", "Z-1,Maintenance,5", "A-102,Dues from units,5", "A-101,Late fees,1", "A-101,Interest on arrears,1").want(200))
	if bad.Saved || bad.ProblemCount != 6 {
		t.Errorf("got %d mistakes:\n%s", bad.ProblemCount, bad.mistakes())
	}
	good := []string{"Flat,Particulars,Amount", `A-101,Maintenance,"1,100.50"`, "A-101,Late fees,20", "A-102,Other income,7"}
	if got := data[report](h.accountant.csv(path, good...).want(200)); got.Saved || got.RunID != nil || got.Brings["bills"] != 2 || got.Brings["total_minor"] != 112_750 {
		t.Errorf("a check gave %+v", got)
	}
	got := data[report](h.accountant.csv(path+"&save=true", good...).want(200))
	if !got.Saved || got.RunID == nil {
		t.Fatalf("got %+v", got)
	}
	h.accountant.csv(path+"&save=true", good...).want(422) // That month has bills.
	if r := h.accountant.do("POST", run(*got.RunID, "prepare"), nil).want(409); !strings.Contains(string(r.body), "FROM_FILE") {
		t.Errorf("got %s", r.body)
	}
	h.accountant.do("POST", run(*got.RunID, "submit"), nil).want(204)
	h.accountant.do("POST", run(*got.RunID, "approve"), nil).want(403)
	h.treasurer.do("POST", run(*got.RunID, "approve"), nil).want(204)
	bill := h.bill(h.omana, h.billOf(*got.RunID, h.a1))
	if bill.TotalMinor != 112_050 || len(bill.Lines) != 2 || bill.Lines[1].Kind != "late_fee" || h.on("4100") != -110_050 || h.on("4200") != -2_000 {
		t.Errorf("got %+v", bill)
	}
}
