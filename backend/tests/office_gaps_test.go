package tests

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestBillsForSomeHomes(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	shop := h.unit(h.tenant, h.society, "C-1")
	tower := scalar[uuid.UUID](h.env, `INSERT INTO property.buildings (tenant_id, society_id, code, name) VALUES ($1, $2, 'N', 'North tower') RETURNING id`, h.tenant, h.society)
	h.exec(`UPDATE property.units SET building_id = $2 WHERE id = $1`, h.a2, tower)
	// Ned lets the home from the second month on.
	h.exec(`INSERT INTO property.occupancies (tenant_id, society_id, unit_id, occupancy_type, valid_from, created_by) VALUES ($1, $2, $3, 'rented', $4, $5)`,
		h.tenant, h.society, h.a2, h.start.AddDate(0, 1, 0), h.nedPerson.ID)
	h.charge("Everyone", 100)
	h.charge("Lift of the tower", 200, object{"building_ids": []uuid.UUID{tower}})
	h.charge("Rented", 400, object{"occupancy": []string{"rented"}})
	h.charge("Empty", 800, object{"occupancy": []string{"vacant"}})
	h.charge("Tower if rented", 1600, object{"building_ids": []uuid.UUID{tower}, "occupancy": []string{"rented"}})
	wrong := object{"name": "X", "account_id": h.account["4100"], "method": "per_unit", "amount_minor": 1, "first_month": iso(h.start)}
	h.accountant.do("POST", h.of("charges"), with(wrong, object{"occupancy": []string{"haunted"}})).want(422)
	elsewhere := h.env.society(h.tenant, "hill")
	other := scalar[uuid.UUID](h.env, `INSERT INTO property.buildings (tenant_id, society_id, code, name) VALUES ($1, $2, 'N', 'North tower') RETURNING id`, h.tenant, elsewhere)
	h.accountant.do("POST", h.of("charges"), with(wrong, object{"building_ids": []uuid.UUID{other}})).want(422)

	total := func(run, unit uuid.UUID) int {
		return scalar[int](h.env, `SELECT total_minor::int FROM finance.invoices WHERE run_id = $1 AND unit_id = $2`, run, unit)
	}
	first, second := h.prepare(0), h.prepare(1)
	for _, c := range []struct {
		name      string
		run, unit uuid.UUID
		want      int
	}{
		{"empty home outside the tower", first, h.a1, 900},
		{"empty home in the tower", first, h.a2, 1100},
		{"rented home in the tower", second, h.a2, 2300},
	} {
		if got := total(c.run, c.unit); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
	_ = shop // Nobody owns it, so it gets no bill.
	list := data[[]struct {
		Name      string
		Buildings []uuid.UUID `json:"building_ids"`
		Occupancy []string
	}](h.accountant.do("GET", h.of("charges"), nil).want(200))
	for _, c := range list {
		if c.Name == "Tower if rented" && (!slices.Equal(c.Buildings, []uuid.UUID{tower}) || !slices.Equal(c.Occupancy, []string{"rented"})) {
			t.Errorf("got %+v", c)
		}
	}
}

func TestOwnBillNumbers(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.charge("Maintenance", 10050)
	old := h.billOf(h.send(h.prepare(0)), h.a1)
	set := func(prefix string) response {
		return h.treasurer.do("PUT", h.of("bill-settings"), h.settings(object{"prefix": prefix}))
	}
	for _, wrong := range []string{"LV 1", "LV26", "<b>", strings.Repeat("A", 30)} {
		set(wrong).want(422)
	}
	waiting := h.prepare(1)
	set("lv/").want(204)
	h.send(waiting)
	label := func(c *client, id uuid.UUID) string {
		return data[struct{ Label string }](c.do("GET", "/invoices/"+id.String(), nil).want(200)).Label
	}
	now := h.billOf(waiting, h.a1)
	number := scalar[int](h.env, `SELECT number FROM finance.invoices WHERE id = $1`, now)
	if got, want := label(h.omana, now), fmt.Sprintf("LV/%d", number); got != want {
		t.Errorf("the new bill is %q, want %q", got, want)
	}
	before := label(h.omana, old)
	if strings.Contains(before, "LV") {
		t.Errorf("the old bill is now %q", before)
	}
	// Both can be found by what stands on them.
	for _, want := range []uuid.UUID{now, old} {
		if got := ids(h.accountant.do("GET", h.of("invoices")+"?search="+strings.ReplaceAll(label(h.accountant, want), "/", "%2F"), nil).want(200)); !slices.Contains(got, want) {
			t.Errorf("searching for %q gives %v", label(h.accountant, want), got)
		}
	}
	if _, err := h.owner.Exec(t.Context(), `UPDATE finance.invoices SET prefix = 'XX/' WHERE id = $1`, now); err == nil {
		t.Error("the number of a bill that was sent can be changed")
	}
}

func TestLateFeeTakenBack(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.charge("Maintenance", 10000)
	h.treasurer.do("PATCH", "/books/"+h.book.String(), object{
		"legal_entity": object{"name": "Lake"}, "due_days": 10, "own_entry_limit_minor": 0, "late_fee_kind": "fixed", "late_fee_value": 500,
		"late_fee_grace_days": 5, "late_fee_basis": "Bye-law 71, confirmed by Anil", "version": 1,
	}).want(204)
	h.send(h.prepare(0))
	later := h.send(h.prepare(1))
	proposed := func(unit uuid.UUID) int {
		return scalar[int](h.env, `SELECT count(*) FROM finance.corrections c JOIN finance.invoices i ON i.id = c.invoice_id WHERE i.unit_id = $1 AND c.kind = 'credit_note'`, unit)
	}
	// Omana paid within the days of grace, and the office enters it only now.
	h.pay(h.a1, 10000, h.start.AddDate(0, 0, 12))
	// Ned really paid late: after the bill with the fee went out.
	h.pay(h.a2, 10000, h.start.AddDate(0, 1, 3), object{"payer": "Ned"})
	if a, b := proposed(h.a1), proposed(h.a2); a != 1 || b != 0 {
		t.Fatalf("proposals: %d for who paid in time, %d for who did not; want 1 and 0", a, b)
	}
	bill := h.billOf(later, h.a1)
	if got := h.bill(h.omana, bill).TotalMinor; got != 10500 {
		t.Fatalf("the bill is %d", got)
	}
	id := scalar[uuid.UUID](h.env, `SELECT id FROM finance.corrections WHERE invoice_id = $1`, bill)
	h.accountant.do("POST", decide(id, "approve"), nil).want(403)
	h.treasurer.do("POST", decide(id, "approve"), nil).want(204)
	if open := scalar[int](h.env, `SELECT open_minor::int FROM finance.invoices WHERE id = $1`, bill); open != 10000 {
		t.Errorf("%d is still open, want 10000", open)
	}
	// Another payment for the same month proposes nothing a second time.
	h.pay(h.a1, 100, h.start.AddDate(0, 0, 13))
	if n := proposed(h.a1); n != 1 {
		t.Errorf("proposed %d times", n)
	}
}

// Each of these would take off a fee that was right, or send out one that is wrong.
func TestLateFeeStays(t *testing.T) {
	t.Parallel()
	start := func(t *testing.T) *till {
		h := newTill(t)
		h.charge("Maintenance", 10000)
		h.treasurer.do("PATCH", "/books/"+h.book.String(), object{
			"legal_entity": object{"name": "Lake"}, "due_days": 10, "own_entry_limit_minor": 0, "late_fee_kind": "fixed", "late_fee_value": 500,
			"late_fee_grace_days": 5, "late_fee_basis": "Bye-law 71, confirmed by Anil", "version": 1,
		}).want(204)
		return h
	}
	proposals := func(h *till) int {
		return scalar[int](h.env, `SELECT count(*) FROM finance.corrections WHERE kind = 'credit_note'`)
	}
	t.Run("the payment went to a bill that was not late", func(t *testing.T) {
		t.Parallel()
		h := start(t)
		id := data[created](h.accountant.do("POST", h.of("billing-runs"), object{
			"title": "Hall", "issue_on": iso(h.start), "due_on": iso(h.start.AddDate(0, 2, 0)),
			"extra": []object{{"description": "Use of the hall", "account_id": h.account["4900"], "units": []object{{"unit_id": h.a1, "amount_minor": 10000}}}},
		}).want(201)).ID
		h.send(id)
		h.send(h.prepare(0))
		h.send(h.prepare(1))
		h.pay(h.a1, 10000, h.start.AddDate(0, 0, 12), object{"invoice_id": h.billOf(id, h.a1)})
		if n := proposals(h); n != 0 {
			t.Errorf("%d proposals, though the monthly bill was late", n)
		}
	})
	t.Run("the bills still wait", func(t *testing.T) {
		t.Parallel()
		h := start(t)
		h.send(h.prepare(0))
		waiting := h.prepare(1)
		h.accountant.do("POST", run(waiting, "submit"), nil).want(204)
		h.pay(h.a2, 10000, h.start.AddDate(0, 1, 3), object{"payer": "Ned"}) // Too late, so the fee is right.
		h.pay(h.a1, 10000, h.start.AddDate(0, 0, 12))
		h.treasurer.do("POST", run(waiting, "approve"), nil).wantCode(409, "PAID_IN_TIME")
		h.accountant.do("POST", run(waiting, "discard"), nil).want(204)
		again := h.send(h.prepare(1))
		if got := h.bill(h.omana, h.billOf(again, h.a1)).TotalMinor; got != 10000 {
			t.Errorf("the new bill is %d, want 10000", got)
		}
	})
	t.Run("the payment was undone", func(t *testing.T) {
		t.Parallel()
		h := start(t)
		h.send(h.prepare(0))
		h.send(h.prepare(1))
		pay := h.pay(h.a1, 10000, h.start.AddDate(0, 0, 12))
		fee := scalar[uuid.UUID](h.env, `SELECT id FROM finance.corrections WHERE kind = 'credit_note'`)
		undo := data[created](h.accountant.do("POST", h.of("corrections"), object{"kind": "payment", "subject_id": pay, "reason": "Wrong home"}).want(201)).ID
		h.treasurer.do("POST", decide(undo, "approve"), nil).want(204)
		h.treasurer.do("POST", decide(fee, "approve"), nil).wantCode(409, "NOT_POSSIBLE")
		h.treasurer.do("POST", decide(fee, "reject"), object{"reason": "Payment undone"}).want(204)
	})
}

func TestUploadOfPayments(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.charge("Maintenance", 10000)
	bill := h.billOf(h.send(h.prepare(0)), h.a1)
	path := h.of("uploads/payments") + "?money_account_id=" + h.bank.String()
	paidOn := iso(h.start.AddDate(0, 0, 3))
	payments := func() int { return scalar[int](h.env, `SELECT count(*) FROM finance.payments`) }

	h.accountant.csv(h.of("uploads/payments"), "Unit,Amount,Date", "A-101,1,"+paidOn).want(422)
	h.accountant.csv(h.of("uploads/payments")+"?money_account_id="+uuid.NewString(), "Unit,Amount,Date", "A-101,1,"+paidOn).want(422)
	h.president.csv(path, "Unit,Amount,Date", "A-101,1,"+paidOn).want(403)
	h.omana.csv(path, "Unit,Amount,Date", "A-101,1,"+paidOn).want(403)

	bad := data[report](h.accountant.csv(path+"&save=true", "Unit,Amount,Date,Method,Reference",
		"A-101,100,"+paidOn+",NEFT,R1",
		"Z-9,100,"+paidOn+",NEFT,R2",
		"A-101,-5,"+paidOn+",NEFT,R3",
		"A-101,100,"+iso(h.today.AddDate(0, 0, 2))+",NEFT,R4",
		"A-101,100,"+paidOn+",Shells,R5",
		"A-101,100,"+paidOn+",NEFT,r1",
		"A-102,70,"+paidOn+",cash,",
		"A-102,70,"+paidOn+",cash,",
		"A-102,70,"+iso(h.start.AddDate(-1, 0, 0))+",cash,",
	).want(200))
	rows := map[int]bool{}
	for _, p := range bad.Problems {
		rows[p.Row] = true
	}
	for _, want := range []int{3, 4, 5, 6} {
		if !rows[want] {
			t.Errorf("row %d is not named:\n%s", want, bad.mistakes())
		}
	}
	if bad.Saved || rows[2] || payments() != 0 {
		t.Errorf("saved %v, %d payments:\n%s", bad.Saved, payments(), bad.mistakes())
	}
	// A day without an open month is a mistake of its row, and the rows after it are looked at all the same.
	bad = data[report](h.accountant.csv(path, "Unit,Amount,Date,Method,Reference",
		"A-101,100,"+iso(h.start.AddDate(-1, 0, 0))+",NEFT,R1",
		"A-102,100,"+paidOn+",NEFT,R2",
	).want(200))
	if len(bad.Problems) != 1 || bad.Problems[0].Row != 2 {
		t.Errorf("want one mistake in row 2:\n%s", bad.mistakes())
	}
	// Once the rows can be read, the checks of a payment follow.
	bad = data[report](h.accountant.csv(path+"&save=true", "Unit,Amount,Date,Method,Reference",
		"A-101,100,"+paidOn+",NEFT,R1", "A-101,100,"+paidOn+",NEFT,r1", "A-102,70,"+paidOn+",cash,", "A-102,70,"+paidOn+",cash,",
		"A-102,70,"+iso(h.start.AddDate(-1, 0, 0))+",cash,").want(200))
	if bad.Saved || bad.ProblemCount != 3 || payments() != 0 {
		t.Errorf("saved %v, %d payments, %d mistakes:\n%s", bad.Saved, payments(), bad.ProblemCount, bad.mistakes())
	}

	good := []string{"Unit,Amount,Date,Method,Reference,Payer", "A-101,100," + paidOn + ",NEFT,R1,", `A-102,"1,050.50",` + paidOn + ",,,Ned's son"}
	if r := data[report](h.accountant.csv(path, good...).want(200)); r.Saved || r.ProblemCount != 0 || r.Brings["payments"] != 2 || payments() != 0 {
		t.Errorf("only checked: %+v, %d payments", r, payments())
	}
	r := data[report](h.accountant.csv(path+"&save=true", good...).want(200))
	if !r.Saved || r.Brings["payments"] != 2 || r.Brings["total_minor"] != 115_050 || payments() != 2 {
		t.Fatalf("got %+v\n%s", r, r.mistakes())
	}
	if got := h.bill(h.omana, bill); got.PaidMinor != 10000 {
		t.Errorf("the bill has %d of 10000", got.PaidMinor)
	}
	if again := data[report](h.accountant.csv(path+"&save=true", good...).want(200)); again.Saved || again.ProblemCount != 2 || payments() != 2 {
		t.Errorf("the same file again: %+v, %d payments", again, payments())
	}
}

func TestLeaving(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.charge("Maintenance", 10000)
	h.send(h.prepare(0))
	h.accountant.do("POST", h.of("deposits"), object{
		"unit_id": h.a1, "purpose": "Work in the home", "payer": "Omana", "money_account_id": h.bank, "method": "transfer", "received_on": iso(h.today), "amount_minor": 5000,
	}).want(201)
	admin := h.signIn(h.societyPerson("asha", h.tenant, h.society, "society_admin"))
	path := "/units/" + h.a1.String() + "/leaving"
	type view struct {
		Currency *string
		Due      int `json:"due_minor"`
		Overdue  int `json:"overdue_minor"`
		Deposits []struct {
			Held int `json:"held_minor"`
		}
		Bookings []struct{ ID uuid.UUID }
	}
	got := data[view](admin.do("GET", path, nil).want(200))
	if got.Currency == nil || got.Due != 10000 || got.Overdue != 10000 || len(got.Deposits) != 1 || got.Deposits[0].Held != 5000 || len(got.Bookings) != 0 {
		t.Errorf("got %+v", got)
	}
	h.omana.do("GET", path, nil).want(403)
	h.ned.do("GET", path, nil).want(403)

	// A society without books gets an answer too.
	home := newHome(t)
	if got := data[view](home.admin.do("GET", "/units/"+home.unit(home.tenant, home.society, "A-1").String()+"/leaving", nil).want(200)); got.Currency != nil || got.Due != 0 {
		t.Errorf("without books: %+v", got)
	}
}

func TestBookingsOfWhoLeaves(t *testing.T) {
	t.Parallel()
	h := newManor(t)
	id := h.book(h.omana, h.hall, h.wish(h.a1, h.at(3, 10)))
	admin := h.signIn(h.societyPerson("asha", h.tenant, h.society, "society_admin"))
	bookings := func() []uuid.UUID {
		out := []uuid.UUID{}
		for _, b := range data[struct{ Bookings []created }](admin.do("GET", "/units/"+h.a1.String()+"/leaving", nil).want(200)).Bookings {
			out = append(out, b.ID)
		}
		return out
	}
	if got := bookings(); !slices.Equal(got, []uuid.UUID{id}) {
		t.Errorf("got %v", got)
	}
	h.omana.do("POST", step(id, "cancel"), object{}).want(204)
	if got := bookings(); len(got) != 0 {
		t.Errorf("a cancelled booking is still there: %v", got)
	}
}

type agreementView struct {
	ID            uuid.UUID
	TenantName    *string `json:"tenant_name"`
	EndsOn        string  `json:"ends_on"`
	FileName      *string `json:"file_name"`
	Note          *string
	RemovedReason *string `json:"removed_reason"`
}

func TestRentalAgreements(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	unit := h.unit(h.tenant, h.society, "A-1")
	owner, ownerRecord := h.neighbour("olga")
	h.owns(h.tenant, h.society, unit, ownerRecord, h.boss)
	tenant, tenantRecord := h.neighbour("tina")
	stranger, strangerRecord := h.neighbour("sven")
	elsewhere := h.unit(h.tenant, h.society, "A-2")
	h.owns(h.tenant, h.society, elsewhere, strangerRecord, h.boss)
	h.owns(h.tenant, h.society, h.unit(h.tenant, h.society, "A-3"), ownerRecord, h.boss)
	list := path("units", unit, "/rental-agreements")
	wish := object{"starts_on": day(-300), "ends_on": day(61), "note": "Two parking places"}
	h.admin.do("POST", list, wish).wantCode(409, "NOT_LET")
	h.exec(`INSERT INTO property.occupancies (tenant_id, society_id, unit_id, occupancy_type, valid_from, valid_until, created_by)
		VALUES ($1, $2, $3, 'rented', '2018-01-01', '2019-01-01', $4)`, h.tenant, h.society, unit, h.boss.ID)
	h.admin.do("POST", list, wish).wantCode(409, "NOT_LET") // Those left long ago.
	occupancy, _ := h.lives(h.tenant, h.society, unit, tenantRecord, h.boss)
	// The child of the household lives there too.
	child, childRecord := h.neighbour("carl")
	h.exec(`INSERT INTO property.household_members (tenant_id, society_id, occupancy_id, resident_id, relationship, valid_from, created_by)
		SELECT tenant_id, society_id, occupancy_id, $2, 'child', valid_from, created_by FROM property.household_members WHERE occupancy_id = $1`, occupancy, childRecord)
	o, tn, s, c := h.signIn(owner), h.signIn(tenant), h.signIn(stranger), h.signIn(child)
	guard, secretary := h.staff("gita", "gate_guard"), h.staff("sam", "secretary")

	h.admin.do("POST", list, with(wish, object{"ends_on": day(-300)})).want(422)
	id := data[created](h.admin.do("POST", list, wish).want(201)).ID
	h.admin.do("POST", list, wish).wantCode(409, "ALREADY_ENTERED")
	o.do("POST", list, wish).want(403)
	s.do("GET", list, nil).want(404)
	guard.do("GET", list, nil).want(403)
	secretary.do("GET", list, nil).want(403)

	file := path("rental-agreements", id, "/file")
	o.upload("PUT", file, "lease.pdf", []byte("%PDF-1.7 lease")).want(403)
	s.upload("PUT", file, "lease.pdf", []byte("%PDF-1.7 lease")).want(403)
	h.admin.upload("PUT", file, "lease.pdf", []byte("%PDF-1.7 lease")).want(204)
	h.admin.upload("PUT", file, "other.pdf", []byte("%PDF-1.7 other")).want(409)
	h.work()
	for name, reader := range map[string]*client{"office": h.admin, "owner": o, "tenant": tn} {
		got := data[[]agreementView](reader.do("GET", list, nil).want(200))
		if len(got) != 1 || got[0].FileName == nil || (got[0].Note != nil) != (name == "office") || (got[0].TenantName != nil) != (name == "office") {
			t.Errorf("%s: %+v", name, got)
		}
		reader.do("GET", file, nil).want(200)
	}
	if got := data[[]agreementView](c.do("GET", list, nil).want(200)); len(got) != 0 {
		t.Errorf("the child sees %+v", got)
	}
	c.do("GET", file, nil).want(404)
	s.do("GET", file, nil).want(404)
	secretary.do("GET", file, nil).want(403)
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE action = 'property.agreement.read' AND outcome = 'success'`); n != 3 {
		t.Errorf("reading was recorded %d times, want 3", n)
	}

	homes := data[[]struct {
		AgreementID *uuid.UUID `json:"agreement_id"`
		HasFile     bool       `json:"has_file"`
	}](h.admin.do("GET", h.at+"/rental-agreements", nil).want(200))
	if len(homes) != 1 || homes[0].AgreementID == nil || !homes[0].HasFile {
		t.Errorf("homes: %+v", homes)
	}
	o.do("GET", h.at+"/rental-agreements", nil).want(403)

	// Reminders: both are planned, and each goes to office, owner and tenant.
	waiting := func() int {
		return scalar[int](h.env, `SELECT count(*) FROM integrations.outbox_events WHERE event_type = 'property.agreement_ends' AND aggregate_id = $1 AND processed_at IS NULL`, id)
	}
	if n := waiting(); n != 2 {
		t.Fatalf("%d reminders are planned, want 2", n)
	}
	due := func() {
		h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE event_type = 'property.agreement_ends' AND processed_at IS NULL`)
		h.work()
	}
	told := func(p person) int {
		n := 0
		for _, title := range allTitles(h.env, p) {
			if strings.HasPrefix(title, "The rental agreement of A-1 ends on ") {
				n++
			}
		}
		return n
	}
	due()
	for name, want := range map[string]struct {
		who person
		n   int
	}{"office": {h.boss, 2}, "owner": {owner, 2}, "tenant": {tenant, 2}, "child": {child, 0}, "stranger": {stranger, 0}} {
		if got := told(want.who); got != want.n {
			t.Errorf("%s was told %d times, want %d", name, got, want.n)
		}
	}
	// A later agreement makes the reminders of the first one pointless.
	next := data[created](h.admin.do("POST", list, object{"starts_on": day(61), "ends_on": day(400)}).want(201)).ID
	h.exec(`UPDATE integrations.outbox_events SET processed_at = NULL WHERE event_type = 'property.agreement_ends' AND aggregate_id = $1`, id)
	h.exec(`UPDATE property.occupancies SET valid_until = $2 WHERE id = $1`, occupancy, day(30)) // And the household leaves before the second ends.
	due()
	if got := told(h.boss); got != 2 {
		t.Errorf("told %d times after all, want 2", got)
	}

	h.admin.do("POST", path("rental-agreements", next, "/remove"), object{"reason": " "}).want(422)
	h.admin.do("POST", path("rental-agreements", next, "/remove"), object{"reason": "Wrong home"}).want(204)
	h.admin.do("POST", path("rental-agreements", next, "/remove"), object{"reason": "Again"}).want(409)
	if got := data[[]agreementView](h.admin.do("GET", list, nil).want(200)); len(got) != 2 || got[0].RemovedReason == nil {
		t.Errorf("the office sees %+v", got)
	}
	if got := data[[]agreementView](tn.do("GET", list, nil).want(200)); len(got) != 1 {
		t.Errorf("the tenant sees %+v", got)
	}
	// Who no longer owns the home does not see it any more.
	h.exec(`UPDATE property.ownerships SET valid_until = $2 WHERE unit_id = $1`, unit, day(0))
	o.do("GET", file, nil).want(404)
}

func TestKindsOfRequestsInDetail(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	add := func(c *client, kind uuid.UUID, name string) response {
		return c.do("POST", "/ticket-categories/"+kind.String()+"/subcategories", object{"name": name})
	}
	drain := data[created](add(h.manager, h.water, "Blocked drain").want(201)).ID
	lamp := data[created](add(h.manager, h.light, "Lamp").want(201)).ID
	add(h.manager, h.water, "blocked drain").want(422)
	add(h.manager, h.light, "Blocked drain").want(201)
	add(h.manager, h.water, " ").want(422)
	add(h.tom, h.water, "Tap").want(403)
	add(h.rita, h.water, "Tap").want(403)

	type detail struct {
		Name *string    `json:"subcategory_name"`
		ID   *uuid.UUID `json:"subcategory_id"`
	}
	show := func(id uuid.UUID) detail {
		return data[detail](h.manager.do("GET", "/tickets/"+id.String(), nil).want(200))
	}
	id := h.ask(h.rita, object{"subcategory_id": drain})
	if got := show(id); got.Name == nil || *got.Name != "Blocked drain" {
		t.Errorf("got %+v", got)
	}
	h.rita.do("POST", h.in("tickets"), with(tap, object{"category_id": h.water, "unit_id": h.unit, "subcategory_id": lamp})).want(422)

	change := func(body object) response { return h.manager.do("PATCH", "/tickets/"+id.String(), body) }
	change(object{"subcategory_id": lamp}).want(422)
	change(object{"category_id": h.light}).want(204)
	if got := show(id); got.ID != nil {
		t.Errorf("after moving it is still %+v", got)
	}
	change(object{"category_id": h.water, "subcategory_id": drain}).want(204)
	if got := show(id); got.ID == nil || *got.ID != drain {
		t.Errorf("after moving back: %+v", got)
	}

	patch := "/ticket-subcategories/" + drain.String()
	h.tom.do("PATCH", patch, object{"name": "Drain", "status": "closed", "version": 1}).want(403)
	h.manager.do("PATCH", patch, object{"name": "Drain", "status": "closed", "version": 1}).want(204)
	h.manager.do("PATCH", patch, object{"name": "Drain", "status": "closed", "version": 1}).wantCode(409, "STALE_VERSION")
	h.rita.do("POST", h.in("tickets"), with(tap, object{"category_id": h.water, "unit_id": h.unit, "subcategory_id": drain})).want(422)
	if got := show(id); got.Name == nil || *got.Name != "Drain" {
		t.Errorf("an older request shows %+v", got)
	}
}

func TestWorthOfParts(t *testing.T) {
	t.Parallel()
	h := newHouse(t)
	add := func(body object) response {
		return h.manager.do("POST", h.in("spare-parts"), with(object{"name": "Pipe", "unit": "metres", "minimum": 0}, body))
	}
	add(object{"price_minor": 0}).want(422)
	id := data[created](add(object{"price_minor": 333, "place": "Shelf 4"}).want(201)).ID
	path := "/spare-parts/" + id.String()
	h.manager.do("POST", path+"/movements", object{"kind": "received", "quantity": 1.5}).want(201)
	type part struct {
		Price *int64 `json:"price_minor"`
		Worth *int64 `json:"value_minor"`
	}
	show := func() part { return data[[]part](h.manager.do("GET", h.in("spare-parts"), nil).want(200))[0] }
	if got := show(); got.Worth == nil || *got.Worth != 500 { // 499.5
		t.Errorf("got %+v", got)
	}
	h.manager.do("PATCH", path, object{"name": "Pipe", "unit": "metres", "minimum": 0, "status": "active", "version": 1}).want(204)
	if got := show(); got.Price != nil || got.Worth != nil {
		t.Errorf("without a price: %+v", got)
	}
}

func TestAgreementOfTheNextHousehold(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	unit := h.unit(h.tenant, h.society, "A-1")
	first, firstRecord := h.neighbour("tina")
	_, nextRecord := h.neighbour("nora")
	now, _ := h.lives(h.tenant, h.society, unit, firstRecord, h.boss)
	h.exec(`UPDATE property.household_members SET valid_until = $2 WHERE occupancy_id = $1`, now, day(20))
	h.exec(`UPDATE property.occupancies SET valid_until = $2, occupancy_type = 'rented' WHERE id = $1`, now, day(20))
	list := path("units", unit, "/rental-agreements")
	h.admin.do("POST", list, object{"starts_on": day(20), "ends_on": day(300)}).want(422)
	next := scalar[uuid.UUID](h.env, `INSERT INTO property.occupancies (tenant_id, society_id, unit_id, occupancy_type, valid_from, created_by)
		VALUES ($1, $2, $3, 'rented', $4, $5) RETURNING id`, h.tenant, h.society, unit, day(20), h.boss.ID)
	h.exec(`INSERT INTO property.household_members (tenant_id, society_id, occupancy_id, resident_id, relationship, valid_from, created_by)
		VALUES ($1, $2, $3, $4, 'primary', $5, $6)`, h.tenant, h.society, next, nextRecord, day(20), h.boss.ID)
	// It may begin some days before they move in.
	id := data[created](h.admin.do("POST", list, object{"starts_on": day(15), "ends_on": day(300)}).want(201)).ID
	if got := scalar[uuid.UUID](h.env, `SELECT occupancy_id FROM property.rental_agreements WHERE id = $1`, id); got != next {
		t.Error("it went to the household that leaves")
	}
	if got := data[[]agreementView](h.signIn(first).do("GET", list, nil).want(200)); len(got) != 0 {
		t.Errorf("who leaves reads the agreement of the next: %v", got)
	}
}
