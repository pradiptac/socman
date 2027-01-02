package tests

import (
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/datacheck"
	"github.com/pradiptac/socman/backend/internal/document"
)

// TestAMonthOfASociety plays one month of a society of 200 homes, from the first list to the closed month,
// with everyone doing their own part. It keeps its own sums beside the application, and both must agree.
func TestAMonthOfASociety(t *testing.T) {
	t.Parallel()
	const homes, maintenance, water = 200, 250_000, 31_250
	h := newMarket(t) // Two of the homes are there: A-101 and A-102.
	h.limit(1_000_000)
	admin := h.signIn(h.societyPerson("sam", h.tenant, h.society, "society_admin"))
	month := firstOf(h.today).AddDate(0, -1, 0)
	on := func(day int) string { return iso(month.AddDate(0, 0, day-1)) }
	rupees := func(minor int) string { return fmt.Sprintf("%d.%02d", minor/100, minor%100) }

	// The lists: homes, people, vehicles, and what was unpaid before.
	units := []string{"Building,Unit,Floor,Type,Area sq ft"}
	people := []string{"Unit,Name,Email,Phone,Owner,Lives here,Relationship,Since"}
	vehicles := []string{"Unit,Registration,Kind"}
	unpaid := []string{"Unit,To pay"}
	opening, codes := 0, []string{"A-101", "A-102"}
	for i := len(codes); i < homes; i++ {
		code := fmt.Sprintf("%c-%d", 'B'+i%4, 100+i)
		codes = append(codes, code)
		units = append(units, fmt.Sprintf("Tower %c,%s,%d,apartment,1000", 'B'+i%4, code, i%12))
		email := ""
		if i < 12 {
			email = fmt.Sprintf("home%d@example.com", i)
		}
		people = append(people, fmt.Sprintf("%s,Owner %d,%s,98450%05d,yes,%s,,2020-04-01", code, i, email, i, map[bool]string{true: "no", false: "yes"}[i%5 == 0]))
		if i%5 == 0 {
			people = append(people, fmt.Sprintf("%s,Tenant %d,,97410%05d,no,yes,,2024-04-01", code, i, i))
		}
		if i%2 == 0 {
			vehicles = append(vehicles, fmt.Sprintf("%s,KA01AB%04d,car", code, i))
		}
		if i%20 == 0 {
			unpaid = append(unpaid, code+","+rupees(100_000+i))
			opening += 100_000 + i
		}
	}
	saved := func(r response) report {
		t.Helper()
		got := data[report](r.want(200))
		if !got.Saved {
			t.Fatalf("not saved:\n%s", got.mistakes())
		}
		return got
	}
	saved(admin.csv(h.in("uploads/units?save=true"), units...))
	if got := saved(admin.csv(h.in("uploads/people?save=true&owners_checked=true"), people...)); got.Brings["owners"] != homes-2 {
		t.Errorf("the list brings %d owners", got.Brings["owners"])
	}
	saved(admin.csv(h.in("uploads/vehicles?save=true"), vehicles...))
	h.send(*saved(h.accountant.csv(h.of("uploads/dues")+"?save=true&issue_on="+iso(h.start), unpaid...)).RunID)
	if got := data[struct{ Invited int }](admin.do("POST", h.in("residents/invitations"), object{}).want(200)); got.Invited != 10 {
		t.Errorf("%d were invited", got.Invited)
	}
	h.work()
	// Three of them follow the link and sign in.
	unitOf := func(code string) uuid.UUID {
		t.Helper()
		return scalar[uuid.UUID](h.env, `SELECT id FROM property.units WHERE society_id = $1 AND code = $2`, h.society, code)
	}
	home := make([]*client, 3)
	for i := range home {
		email := fmt.Sprintf("home%d@example.com", i+2)
		h.exec(`UPDATE identity.users SET status = 'active' WHERE primary_email = $1`, email)
		id := scalar[uuid.UUID](h.env, `SELECT id FROM identity.users WHERE primary_email = $1`, email)
		h.exec(`INSERT INTO identity.credentials (user_id, credential_type, password_hash) VALUES ($1, 'password', $2) ON CONFLICT DO NOTHING`, id, hashed)
		home[i] = h.signIn(person{ID: id, Email: email})
	}

	// The bills of the month.
	h.charge("Maintenance", maintenance)
	h.charge("Water", water, object{"account_id": h.account["4900"]})
	bills := h.send(h.prepare(5))
	if n, total := scalar[int](h.env, `SELECT count(*) FROM finance.invoices WHERE run_id = $1`, bills), scalar[int](h.env, `SELECT sum(total_minor) FROM finance.invoices WHERE run_id = $1`, bills); n != homes || total != homes*(maintenance+water) {
		t.Fatalf("%d bills of %d in all", n, total)
	}
	billed := homes * (maintenance + water)

	// Most pay by transfer, which comes as a file. Some pay a part, some too much, some in cash, one reports it, and some nothing.
	paid, inCash := 0, 0
	transfers := []string{"Unit,Amount,Date,Method,Reference"}
	for i := 10; i < homes; i++ {
		amount := maintenance + water
		switch i % 10 {
		case 7:
			continue
		case 8:
			amount /= 2
		case 9:
			amount += 50_000
		}
		paid += amount
		transfers = append(transfers, fmt.Sprintf("%s,%s,%s,NEFT,N%05d", codes[i], rupees(amount), on(3+i%20), i))
	}
	saved(h.accountant.csv(h.of("uploads/payments")+"?save=true&money_account_id="+h.bankOf().String(), transfers...))
	for i := 2; i < 6; i++ {
		h.pay(unitOf(codes[i]), maintenance+water, month.AddDate(0, 0, i), object{"payer": codes[i], "method": "cash", "money_account_id": h.cash})
		inCash += maintenance + water
	}
	claim := data[created](h.ned.do("POST", h.of("payment-claims"), object{"unit_id": h.a2, "method": "upi", "reference": "441722100", "paid_on": iso(h.today), "amount_minor": maintenance + water}).want(201)).ID
	// A cheque came back, so that payment is undone.
	bounced := h.pay(h.a1, maintenance+water, month.AddDate(0, 0, 9), object{"method": "cheque", "reference": "000123"})
	h.treasurer.do("POST", decide(h.correct("payment", bounced), "approve"), nil).want(204)

	// What the society spends: one cost that the accountant enters alone, and one that the treasurer agrees to.
	spend := func(minor int, account string) {
		t.Helper()
		h.accountant.do("POST", h.of("expenses"), object{"paid_on": on(12), "payee": "City Power", "description": "Electricity", "account_id": h.account[account], "money_account_id": h.bankOf(), "method": "transfer", "amount_minor": minor}).want(201)
	}
	spend(480_000, "5300")
	spend(1_180, "5600")
	spent := 480_000 + 1_180

	// The gate: visitors with a code and a delivery that the home lets in.
	gate := scalar[uuid.UUID](h.env, `INSERT INTO security.gates (tenant_id, society_id, name) VALUES ($1, $2, 'Main gate') RETURNING id`, h.tenant, h.society)
	guardPerson := h.societyPerson("gopal", h.tenant, h.society)
	h.role(guardPerson, "gate_guard", "gate", &h.tenant, &h.society, &gate)
	guard := h.signIn(guardPerson)
	gateway := func(what string) string { return at("gates", gate, what) }
	guard.do("POST", gateway("shifts"), nil).want(204)
	for i, c := range home {
		unit := unitOf(codes[i+2])
		code := data[gateCode](c.do("POST", at("units", unit, "visitor-passes"), allDay()).want(201))
		visit := data[created](guard.do("POST", gateway("entries"), object{"code": code.Digits}).want(201)).ID
		parcel := data[created](guard.do("POST", gateway("walk-ins"), object{"unit_id": unit, "visitor_name": "Courier", "purpose": "delivery"}).want(201)).ID
		c.do("POST", at("visits", parcel, "approve"), object{}).want(204)
		guard.do("POST", gateway("exits"), object{"visit_id": visit}).want(204)
	}

	// Repairs: each of the three has a dripping tap, and the first repair uses a seal that was bought for it.
	tomPerson := h.societyPerson("tom", h.tenant, h.society)
	team := scalar[uuid.UUID](h.env, `INSERT INTO organization.departments (tenant_id, society_id, name) VALUES ($1, $2, 'Plumbing') RETURNING id`, h.tenant, h.society)
	kind := scalar[uuid.UUID](h.env, `INSERT INTO maintenance.categories (tenant_id, society_id, name, department_id) VALUES ($1, $2, 'Water', $3) RETURNING id`, h.tenant, h.society, team)
	h.exec(`INSERT INTO maintenance.settings (tenant_id, society_id, weekdays, from_minute, until_minute, auto_assign) VALUES ($1, $2, '{1,2,3,4,5,6}', 540, 1080, false)`, h.tenant, h.society)
	h.role(tomPerson, "technician", "department", &h.tenant, &h.society, &team)
	tom := h.signIn(tomPerson)

	seal := data[created](h.mohan.do("POST", h.in("spare-parts"), object{"name": "Seal", "unit": "pieces", "minimum": 1, "price_minor": 1_000}).want(201)).ID
	request := h.request(h.mohan, object{"items": []object{
		{"description": "Seal", "unit": "pieces", "quantity": 10, "estimate_minor": 20_000, "part_id": seal},
		{"description": "Pump", "unit": "pieces", "quantity": 1, "estimate_minor": 500_000},
	}})
	const order, goods = "purchase-orders", 510_000
	bought := data[created](h.buyer.do("POST", at("purchase-requisitions", request, "orders"), with(h.newOrder(request, 0), object{"items": h.prices(request, 1_000, 500_000)})).want(201)).ID
	h.treasurer.do("POST", at(order, bought, "approve"), nil).want(204)
	items := h.show(h.buyer, bought).Items
	h.mohan.do("POST", at(order, bought, "receipts"), object{"received_on": iso(h.today), "items": []object{{"order_item_id": items[0].ID, "quantity": 10}, {"order_item_id": items[1].ID, "quantity": 1}}}).want(201)
	invoice := data[created](h.accountant.do("POST", h.of("vendor-bills"), object{"vendor_id": h.pumps, "order_id": bought, "vendor_number": "LP-1", "description": "Pump and seals", "billed_on": iso(h.today), "due_on": iso(h.today), "total_minor": goods}).want(201)).ID
	h.accountant.upload("POST", at("vendor-bills", invoice, "file"), "bill.pdf", []byte("%PDF-1.7 x")).want(204)
	h.treasurer.do("POST", at("vendor-bills", invoice, "approve"), object{}).want(204)
	h.buyer.upload("POST", at("vendor-bank-details", h.bank(h.pumps), "proof"), "cheque.pdf", []byte("%PDF-1.7 x")).want(204)
	h.treasurer.do("POST", at("vendor-bank-details", scalar[uuid.UUID](h.env, `SELECT id FROM procurement.vendor_bank_details`), "approve"), object{"account_number": "123456789012"}).want(204)
	h.accountant.do("POST", at("vendor-bills", invoice, "payments"), object{"paid_on": iso(h.today), "amount_minor": goods, "method": "transfer", "reference": "T1", "money_account_id": h.bankOf()}).want(201)

	for i, c := range home {
		job := data[created](c.do("POST", h.in("tickets"), with(tap, object{"category_id": kind, "unit_id": unitOf(codes[i+2])})).want(201)).ID
		do := func(c *client, what string, body any) {
			t.Helper()
			c.do("POST", at("tickets", job, what), body).want(204)
		}
		do(h.mohan, "assign", object{"user_id": tomPerson.ID})
		do(tom, "start", nil)
		if i == 0 {
			tom.do("POST", at("tickets", job, "parts"), object{"part_id": seal, "quantity": 2}).want(201)
		}
		do(tom, "complete", object{"text": "New seal."})
		do(c, "close", object{"rating": 5})
	}

	// The general meeting agrees to the new pump.
	meeting := data[created](admin.do("POST", h.in("meetings"), object{"kind": "general", "title": "General meeting", "starts_at": h.today.AddDate(0, 0, -2), "agenda": []string{"Accounts", "New pump"}}).want(201)).ID
	admin.do("POST", at("meetings", meeting, "minutes"), object{"body": "The accounts were passed."}).want(204)
	resolution := data[created](admin.do("POST", h.in("resolutions"), object{"title": "New pump", "body": "We buy a pump.", "meeting_id": meeting}).want(201)).ID
	admin.do("POST", at("resolutions", resolution, "submit"), nil).want(204)
	h.president.do("POST", at("resolutions", resolution, "approve"), nil).want(204)
	admin.do("POST", at("resolutions", resolution, "publish"), nil).want(204)
	if n := len(ids(home[0].do("GET", h.in("resolutions"), nil).want(200))); n != 1 {
		t.Errorf("the residents see %d resolutions", n)
	}

	// The staff get their pay. Two people take part in each step, and two more in the books.
	hari := h.signIn(h.societyPerson("hari", h.tenant, h.society, "hr_manager"))
	wages := 0
	for i, minor := range []int{1_800_000, 1_500_000, 1_450_000} {
		hari.do("POST", h.in("employees"), object{"name": fmt.Sprintf("Guard %d", i+1), "job_title": "Guard", "kind": "full_time", "days_off": []int{0}, "joined_on": iso(h.start), "monthly_minor": minor}).want(201)
		wages += minor
	}
	pay := data[created](hari.do("POST", h.in("payroll-runs"), object{"month": iso(month)}).want(201)).ID
	hari.do("POST", at("payroll-runs", pay, "submit"), nil).want(204)
	h.treasurer.do("POST", at("payroll-runs", pay, "approve"), nil).want(204)
	entries := func() payBooks {
		t.Helper()
		return data[payBooks](h.accountant.do("GET", at("payroll-runs", pay, ""), nil).want(200))
	}
	h.theo.do("POST", journal(entries().InBooks.Owed.ID, "post"), object{"version": 1}).want(204)
	h.accountant.do("POST", at("payroll-runs", pay, "pay-out"), object{"paid_on": iso(h.today), "money_account_id": h.bankOf()}).want(204)
	h.theo.do("POST", journal(entries().InBooks.Paid.ID, "post"), object{"version": 1}).want(204)

	// The bank: what it shows at the end of the month is what the books say, once every line was found.
	h.accountant.do("POST", at("payment-claims", claim, "confirm"), object{"money_account_id": h.bankOf(), "received_on": iso(h.today)}).want(201)
	compare := data[created](h.accountant.do("POST", at("money-accounts", h.bankOf(), "reconciliations"), object{"ends_on": iso(month.AddDate(0, 1, -1)), "closing_minor": paid - spent}).want(201)).ID
	type compared struct {
		DifferenceMinor int `json:"difference_minor"`
		Lines           []struct {
			ID    uuid.UUID
			Found bool
		}
	}
	look := func() compared {
		t.Helper()
		return data[compared](h.accountant.do("GET", at("reconciliations", compare, ""), nil).want(200))
	}
	// The cheque that came back never was on the statement, and its two entries cancel each other next month.
	never := scalar[uuid.UUID](h.env, `SELECT l.id FROM finance.journal_lines l JOIN finance.journals j ON j.id = l.journal_id JOIN finance.money_accounts m ON m.account_id = l.account_id
		WHERE j.source_id = $1 AND j.source_type = 'payment'`, bounced)
	found := []uuid.UUID{}
	for _, l := range look().Lines {
		if !l.Found && l.ID != never {
			found = append(found, l.ID)
		}
	}
	h.accountant.do("POST", at("reconciliations", compare, "lines"), object{"line_ids": found, "found": true}).want(204)
	if got := look().DifferenceMinor; got != 0 {
		t.Errorf("the bank differs by %d", got)
	}
	h.accountant.do("POST", at("reconciliations", compare, "finish"), nil).want(204)

	// The store counts from now on, and somebody else posts what it is worth.
	h.treasurer.do("PUT", h.of("store-value"), object{"on": true}).want(204)

	// The treasurer closes every month up to this one. After that nothing gets in any more.
	months := data[[]struct {
		Years []struct{ Months []created }
	}](h.treasurer.do("GET", h.in("books"), nil).want(200))[0].Years[0].Months
	for _, m := range months[:6] {
		h.treasurer.do("POST", at("periods", m.ID, "close"), nil).want(204)
	}
	h.accountant.do("POST", h.of("payments"), h.payment(h.a1, 100, month)).wantCode(409, "PERIOD_CLOSED")

	// The sums kept here against the books.
	paid += maintenance + water // Ned's, which arrived this month.
	for what, x := range map[string]struct{ got, want int }{
		"in the bank":              {scalar[int](h.env, `SELECT COALESCE(sum(change_minor), 0)::bigint FROM finance.ledger l JOIN finance.money_accounts m ON m.account_id = l.account_id WHERE m.id = $1`, h.bankOf()), paid - spent - goods - wages},
		"in cash":                  {scalar[int](h.env, `SELECT COALESCE(sum(change_minor), 0)::bigint FROM finance.ledger l JOIN finance.money_accounts m ON m.account_id = l.account_id WHERE m.id = $1`, h.cash), inCash},
		"owed by homes, less paid": {h.on("1100") + scalar[int](h.env, `SELECT COALESCE(sum(change_minor), 0)::bigint FROM finance.ledger l JOIN finance.accounts a ON a.id = l.account_id AND a.purpose = 'credit'`), billed + opening - paid - inCash},
		"income from maintenance":  {-h.on("4100"), homes * maintenance},
		"pay of staff":             {h.on("5050"), wages},
		"still owed to staff":      {h.on("2260"), 0},
		"still owed to vendors":    {h.on("2250"), 0},
	} {
		if x.got != x.want {
			t.Errorf("%s: %d, and the sums say %d", what, x.got, x.want)
		}
	}
	trial := data[struct {
		DebitMinor  int `json:"debit_minor"`
		CreditMinor int `json:"credit_minor"`
	}](h.accountant.do("GET", h.of("trial-balance?until="+iso(h.today)), nil).want(200))
	if trial.DebitMinor != trial.CreditMinor || trial.DebitMinor == 0 {
		t.Errorf("the trial balance: %+v", trial)
	}
	dues := data[reportView](h.accountant.do("GET", h.in("reports/dues"), nil).want(200))
	if got := int(dues.Totals[7].(float64)); got != h.on("1100") {
		t.Errorf("the report says homes owe %d, and the books say %d", got, h.on("1100"))
	}
	// Each home reads its own bill, and the three that paid in cash owe nothing.
	for i, c := range home {
		if owed := scalar[int](h.env, `SELECT COALESCE(sum(open_minor), 0)::bigint FROM finance.invoices WHERE unit_id = $1`, unitOf(codes[i+2])); owed != 0 || len(ids(c.do("GET", h.of("invoices"), nil).want(200))) != 1 {
			t.Errorf("%s owes %d", codes[i+2], owed)
		}
	}
	h.work()
	files, err := document.NewS3(document.S3Config(storage))
	must(t, err)
	check, err := datacheck.Check(t.Context(), h.db, files)
	must(t, err)
	if len(check.Problems) > 0 {
		t.Errorf("the check of all data found: %v", check.Problems)
	}
}
