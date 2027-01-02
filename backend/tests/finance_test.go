package tests

import (
	"context"
	"encoding/csv"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// till is a society with open books that began six months ago, a bank account and two homes.
type till struct {
	*env
	tenant, society, book  uuid.UUID
	a1, a2                 uuid.UUID // A-101 belongs to Omana, A-102 to Ned.
	cash, bank             uuid.UUID
	account                map[string]uuid.UUID // By code.
	treasurer, accountant  *client
	president, omana, ned  *client
	accountantPerson       person
	omanaPerson, nedPerson person
	start, today           time.Time
}

func firstOf(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC) }

func iso(t time.Time) string { return t.Format(time.DateOnly) }

func newTill(t *testing.T) *till {
	t.Helper()
	e := newEnv(t)
	h := &till{env: e, tenant: e.tenant("acme")}
	h.society = e.society(h.tenant, "lake")
	loc, err := time.LoadLocation("Asia/Kolkata")
	must(t, err)
	y, m, d := time.Now().In(loc).Date()
	h.today = time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	h.start = firstOf(h.today).AddDate(0, -6, 0)
	h.treasurer = e.signIn(e.societyPerson("tara", h.tenant, h.society, "treasurer"))
	h.accountantPerson = e.societyPerson("anil", h.tenant, h.society, "accountant")
	h.accountant = e.signIn(h.accountantPerson)
	h.president = e.signIn(e.societyPerson("priya", h.tenant, h.society, "president"))
	owns := func(name, code string) (person, uuid.UUID, *client) {
		p := e.person(name)
		unit := e.unit(h.tenant, h.society, code)
		e.owns(h.tenant, h.society, unit, e.resident(h.tenant, h.society, strings.ToUpper(name[:1])+name[1:], &p), p)
		return p, unit, e.signIn(p)
	}
	h.omanaPerson, h.a1, h.omana = owns("omana", "A-101")
	h.nedPerson, h.a2, h.ned = owns("ned", "A-102")
	h.book = data[created](h.treasurer.do("POST", h.in("books"), object{
		"legal_entity": object{"name": "Lake Owners Association"}, "year_starts_on": iso(h.start),
	}).want(201)).ID
	h.account = map[string]uuid.UUID{}
	for _, a := range data[[]struct {
		ID   uuid.UUID
		Code string
	}](h.accountant.do("GET", h.of("accounts"), nil).want(200)) {
		h.account[a.Code] = a.ID
	}
	h.cash = ids(h.accountant.do("GET", h.of("money-accounts"), nil).want(200))[0]
	h.bank = data[created](h.accountant.do("POST", h.of("money-accounts"), object{"name": "City Bank", "kind": "bank", "ending": "4321"}).want(201)).ID
	h.accountant.do("POST", h.of("money-accounts"), object{"name": "Too much", "kind": "bank", "ending": "000012344321"}).want(422)
	t.Cleanup(h.agrees)
	return h
}

func (h *till) in(what string) string { return "/societies/" + h.society.String() + "/" + what }
func (h *till) of(what string) string { return "/books/" + h.book.String() + "/" + what }

// agrees checks what must hold after every test, whatever it did.
func (h *till) agrees() {
	if h.t.Failed() {
		return
	}
	for what, sql := range map[string]string{
		"posted entries that do not balance": `SELECT count(*) FROM (SELECT 1 FROM finance.journals j JOIN finance.journal_lines l ON l.journal_id = j.id
			WHERE j.status = 'posted' GROUP BY j.id HAVING sum(debit_minor) <> sum(credit_minor)) x`,
		"units whose dues differ from their bills": `SELECT count(*) FROM property.units u WHERE
			(SELECT COALESCE(sum(l.change_minor), 0) FROM finance.ledger l JOIN finance.accounts a ON a.id = l.account_id AND a.purpose = 'dues' WHERE l.unit_id = u.id)
			<> (SELECT COALESCE(sum(open_minor), 0) FROM finance.invoices i WHERE i.unit_id = u.id AND i.status = 'published')`,
		"units whose credit differs from their payments": `SELECT count(*) FROM property.units u WHERE
			(SELECT COALESCE(-sum(l.change_minor), 0) FROM finance.ledger l JOIN finance.accounts a ON a.id = l.account_id AND a.purpose = 'credit' WHERE l.unit_id = u.id)
			<> (SELECT COALESCE(sum(amount_minor - allocated_minor - refunded_minor), 0) FROM finance.payments p WHERE p.unit_id = u.id AND p.status = 'received')`,
		"dues and credit without a unit": `SELECT count(*) FROM finance.ledger l JOIN finance.accounts a ON a.id = l.account_id AND a.purpose IN ('dues', 'credit') WHERE l.unit_id IS NULL`,
		"units with credit and open bills": `SELECT count(*) FROM finance.payments p JOIN finance.invoices i USING (unit_id) WHERE p.status = 'received' AND i.status = 'published'
			AND p.amount_minor > p.allocated_minor + p.refunded_minor AND i.open_minor > 0 AND p.purpose_account_id IS NULL
			AND NOT EXISTS (SELECT 1 FROM finance.corrections c WHERE c.payment_id = p.id AND c.status = 'pending')`,
		"sums that differ from the allocations": `SELECT (SELECT count(*) FROM finance.payments p WHERE allocated_minor <> (SELECT COALESCE(sum(amount_minor), 0) FROM finance.allocations WHERE payment_id = p.id))
			+ (SELECT count(*) FROM finance.invoices i WHERE paid_minor <> (SELECT COALESCE(sum(amount_minor), 0) FROM finance.allocations WHERE invoice_id = i.id))`,
		"units whose deposits differ from the books": `SELECT count(*) FROM property.units u WHERE
			(SELECT COALESCE(-sum(l.change_minor), 0) FROM finance.ledger l JOIN finance.accounts a ON a.id = l.account_id AND a.purpose = 'deposits' WHERE l.unit_id = u.id)
			<> (SELECT COALESCE(sum(amount_minor - returned_minor - kept_minor), 0) FROM finance.deposits d WHERE d.unit_id = u.id AND d.status = 'received')`,
		"what others owe differs from their bills": `SELECT count(*) FROM (SELECT
			(SELECT COALESCE(sum(l.change_minor), 0) FROM finance.ledger l JOIN finance.accounts a ON a.id = l.account_id AND a.purpose = 'payers') AS owed,
			(SELECT COALESCE(sum(open_minor), 0) FROM finance.payer_bills WHERE status = 'published') AS open) x WHERE owed <> open`,
		"missing numbers of bills for others": `SELECT COALESCE(max(number), 0) - count(number) FROM finance.payer_bills`,
		"bank lines that differ from their entries": `SELECT count(*) FROM finance.bank_lines l WHERE status = 'matched' AND amount_minor <>
			(SELECT COALESCE(sum(g.change_minor), 0) FROM finance.bank_line_entries e JOIN finance.ledger g ON g.id = e.journal_line_id WHERE e.bank_line_id = l.id)`,
		"missing entry numbers":           `SELECT COALESCE(max(number), 0) - count(number) FROM finance.journals`,
		"missing bill numbers":            `SELECT COALESCE(max(number), 0) - count(number) FROM finance.invoices`,
		"bills whose lines do not add up": `SELECT count(*) FROM finance.invoices i WHERE total_minor <> (SELECT sum(amount_minor) FROM finance.invoice_lines WHERE invoice_id = i.id)`,
	} {
		// The test's own context is over by the time this runs.
		var n int
		if err := h.owner.QueryRow(context.Background(), sql).Scan(&n); err != nil || n != 0 {
			h.t.Errorf("%s: %d (%v)", what, n, err)
		}
	}
}

// charge adds a monthly charge from the first month of the books on.
func (h *till) charge(name string, minor int, more ...object) uuid.UUID {
	h.t.Helper()
	body := with(object{"name": name, "account_id": h.account["4100"], "method": "per_unit", "amount_minor": minor, "first_month": iso(h.start)}, more...)
	return data[created](h.accountant.do("POST", h.of("charges"), body).want(201)).ID
}

// prepare makes the bills of a month, counted from the first one of the books. They are due on the 10th.
func (h *till) prepare(month int, more ...object) uuid.UUID {
	h.t.Helper()
	first := h.start.AddDate(0, month, 0)
	return data[created](h.accountant.do("POST", h.of("billing-runs"), with(object{"month": iso(first), "issue_on": iso(first), "due_on": iso(first.AddDate(0, 0, 9))}, more...)).want(201)).ID
}

func run(id uuid.UUID, step string) string { return "/billing-runs/" + id.String() + "/" + step }

func (h *till) send(id uuid.UUID) uuid.UUID {
	h.t.Helper()
	h.accountant.do("POST", run(id, "submit"), nil).want(204)
	h.treasurer.do("POST", run(id, "approve"), nil).want(204)
	return id
}

// extra sends a bill of one line to one unit, issued on a day.
func (h *till) extra(unit uuid.UUID, minor int, on time.Time) uuid.UUID {
	h.t.Helper()
	id := data[created](h.accountant.do("POST", h.of("billing-runs"), object{
		"title": "Hall", "issue_on": iso(on), "due_on": iso(on),
		"extra": []object{{"description": "Use of the hall", "account_id": h.account["4900"], "units": []object{{"unit_id": unit, "amount_minor": minor}}}},
	}).want(201)).ID
	h.send(id)
	return scalar[uuid.UUID](h.env, `SELECT id FROM finance.invoices WHERE run_id = $1`, id)
}

func (h *till) payment(unit uuid.UUID, minor int, on time.Time, more ...object) object {
	return with(object{"unit_id": unit, "payer": "Omana", "money_account_id": h.bank, "method": "transfer", "received_on": iso(on), "amount_minor": minor}, more...)
}

func (h *till) pay(unit uuid.UUID, minor int, on time.Time, more ...object) uuid.UUID {
	h.t.Helper()
	return data[created](h.accountant.do("POST", h.of("payments"), h.payment(unit, minor, on, more...)).want(201)).ID
}

type billView struct {
	Number     *int
	UnitCode   string `json:"unit_code"`
	BillTo     string `json:"bill_to"`
	Status     string
	Overdue    bool
	TotalMinor int `json:"total_minor"`
	PaidMinor  int `json:"paid_minor"`
	Lines      []struct {
		Kind, Description string
		AmountMinor       int `json:"amount_minor"`
	}
	Payments []struct {
		PaymentNumber int `json:"payment_number"`
		AmountMinor   int `json:"amount_minor"`
	}
	EntryID *uuid.UUID `json:"entry_id"`
}

func (h *till) bill(c *client, id uuid.UUID) billView {
	h.t.Helper()
	return data[billView](c.do("GET", "/invoices/"+id.String(), nil).want(200))
}

func (h *till) billOf(run, unit uuid.UUID) uuid.UUID {
	h.t.Helper()
	return scalar[uuid.UUID](h.env, `SELECT id FROM finance.invoices WHERE run_id = $1 AND unit_id = $2`, run, unit)
}

type paymentView struct {
	Number        int
	Status        string
	LeftMinor     int `json:"left_minor"`
	RefundedMinor int `json:"refunded_minor"`
	RecordedBy    *string
	Allocations   []struct {
		InvoiceNumber int `json:"invoice_number"`
		AmountMinor   int `json:"amount_minor"`
	}
}

func (h *till) paid(c *client, id uuid.UUID) paymentView {
	h.t.Helper()
	return data[paymentView](c.do("GET", "/payments/"+id.String(), nil).want(200))
}

func (h *till) correct(kind string, subject uuid.UUID, more ...object) uuid.UUID {
	h.t.Helper()
	return data[created](h.accountant.do("POST", h.of("corrections"), with(object{"kind": kind, "subject_id": subject, "reason": "A mistake"}, more...)).want(201)).ID
}

func decide(id uuid.UUID, what string) string { return "/corrections/" + id.String() + "/" + what }

// entry writes a draft that moves an amount between two accounts.
func (h *till) entry(c *client, debit, credit string, minor int, on time.Time) uuid.UUID {
	h.t.Helper()
	return data[created](c.do("POST", h.of("journals"), h.draft(debit, credit, minor, on)).want(201)).ID
}

func (h *till) draft(debit, credit string, minor int, on time.Time) object {
	return object{"posted_on": iso(on), "narration": "Moved", "lines": []object{
		{"account_id": h.account[debit], "debit_minor": minor}, {"account_id": h.account[credit], "credit_minor": minor},
	}}
}

func journal(id uuid.UUID, what string) string { return "/journals/" + id.String() + "/" + what }

// atOnce runs steps at the same moment and counts the results by status.
func atOnce(steps ...func() response) map[int]int {
	out := make([]int, len(steps))
	var wg sync.WaitGroup
	for i, step := range steps {
		wg.Go(func() { out[i] = step().status })
	}
	wg.Wait()
	count := map[int]int{}
	for _, s := range out {
		count[s]++
	}
	return count
}

func TestOpeningAndClosingBooks(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	body := object{"legal_entity": object{"name": "Again"}, "year_starts_on": iso(h.start)}
	h.treasurer.do("POST", h.in("books"), body).wantCode(409, "BOOKS_OPEN")
	h.accountant.do("POST", h.in("books"), body).want(403)
	type month struct {
		ID     uuid.UUID
		Status string
	}
	months := func() []month {
		return data[[]struct{ Years []struct{ Months []month } }](h.treasurer.do("GET", h.in("books"), nil).want(200))[0].Years[0].Months
	}
	m := months()
	if len(m) != 12 {
		t.Fatalf("the year has %d months", len(m))
	}
	on := func(i int, what string) string { return "/periods/" + m[i].ID.String() + "/" + what }

	h.accountant.do("POST", on(0, "close"), nil).want(403)
	h.treasurer.do("POST", on(1, "close"), nil).wantCode(409, "EARLIER_OPEN")
	h.treasurer.do("POST", on(6, "close"), nil).wantCode(409, "TOO_EARLY")
	waiting := h.entry(h.accountant, "5600", "4300", 100, h.start.AddDate(0, 0, 3))
	h.treasurer.do("POST", on(0, "close"), nil).wantCode(409, "DRAFTS_LEFT")
	h.accountant.do("POST", journal(waiting, "discard"), nil).want(204)
	late := h.entry(h.accountant, "5600", "4300", 100, h.start.AddDate(0, 1, 3))
	spent := data[created](h.accountant.do("POST", h.of("expenses"), object{
		"paid_on": iso(h.start), "payee": "Shop", "description": "Bulbs", "account_id": h.account["5300"], "money_account_id": h.cash, "method": "cash", "amount_minor": 500,
	}).want(201)).ID
	h.treasurer.do("POST", on(0, "close"), nil).wantCode(409, "EXPENSES_WAITING")
	h.accountant.do("POST", "/expenses/"+spent.String()+"/withdraw", nil).want(204)
	h.treasurer.do("POST", on(0, "close"), nil).want(204)
	h.treasurer.do("POST", on(0, "close"), nil).wantCode(409, "INVALID_TRANSITION")

	// Nothing gets into a closed month, by whatever way.
	h.accountant.do("PUT", "/journals/"+late.String(), with(h.draft("5600", "4300", 100, h.start), object{"version": 1})).want(204)
	h.treasurer.do("POST", journal(late, "post"), object{"version": 2}).wantCode(409, "PERIOD_CLOSED")
	h.accountant.do("POST", h.of("payments"), h.payment(h.a1, 500, h.start)).wantCode(409, "PERIOD_CLOSED")
	h.accountant.do("POST", h.of("expenses"), object{
		"paid_on": iso(h.start), "payee": "Shop", "description": "Bulbs", "account_id": h.account["5300"],
		"money_account_id": h.cash, "method": "cash", "amount_minor": 500,
	}).wantCode(409, "PERIOD_CLOSED")
	h.charge("Maintenance", 1000)
	r := h.prepare(0)
	h.accountant.do("POST", run(r, "submit"), nil).want(204)
	h.treasurer.do("POST", run(r, "approve"), nil).wantCode(409, "PERIOD_CLOSED")
	if n := scalar[int](h.env, `SELECT count(*) FROM finance.journals WHERE status = 'posted'`); n != 0 {
		t.Errorf("%d entries were posted", n)
	}
	h.accountant.do("POST", h.of("payments"), h.payment(h.a1, 500, h.start.AddDate(0, -1, 0))).wantCode(409, "NO_PERIOD")

	h.treasurer.do("POST", on(0, "reopen"), object{"reason": " "}).want(422)
	h.treasurer.do("POST", on(0, "reopen"), object{"reason": "A bill was missing"}).want(204)
	h.treasurer.do("POST", run(r, "approve"), nil).want(204)
	if months()[0].Status != "open" {
		t.Error("the month is still closed")
	}
	h.treasurer.do("POST", h.of("years"), nil).want(204)
	h.treasurer.do("POST", h.of("years"), nil).wantCode(409, "TOO_EARLY")
}

func TestEntriesByHand(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	lopsided := h.draft("5600", "4300", 100, h.today)
	lopsided["lines"].([]object)[1]["credit_minor"] = 99
	h.accountant.do("POST", h.of("journals"), lopsided).want(422)
	h.accountant.do("POST", h.of("journals"), h.draft("1100", "4300", 100, h.today)).want(422) // Dues follow from bills.
	h.accountant.do("POST", h.of("journals"), h.draft("5600", "2100", 100, h.today)).want(422)

	id := h.entry(h.accountant, "5600", "4300", 100, h.today)
	h.accountant.do("POST", journal(id, "post"), object{"version": 1}).wantCode(403, "SELF_APPROVAL")
	h.treasurer.do("PUT", "/journals/"+id.String(), with(h.draft("5600", "4300", 900, h.today), object{"version": 1})).wantCode(403, "NOT_YOURS")
	h.accountant.do("PUT", "/journals/"+id.String(), with(h.draft("5600", "4300", 200, h.today), object{"version": 1})).want(204)
	h.treasurer.do("POST", journal(id, "post"), object{"version": 1}).wantCode(409, "STALE_VERSION") // Changed since they looked.

	// Two people post it at the same moment.
	second := h.signIn(h.societyPerson("abha", h.tenant, h.society, "accountant"))
	post := func(c *client) func() response {
		return func() response { return c.do("POST", journal(id, "post"), object{"version": 2}) }
	}
	if got := atOnce(post(h.treasurer), post(second)); got[204] != 1 || got[409] != 1 {
		t.Errorf("posting twice at once: %v", got)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM finance.ledger`); n != 2 {
		t.Errorf("the ledger has %d lines", n)
	}
	h.accountant.do("PUT", "/journals/"+id.String(), with(h.draft("5600", "4300", 1, h.today), object{"version": 3})).wantCode(409, "INVALID_TRANSITION")
	h.accountant.do("POST", journal(id, "discard"), nil).wantCode(409, "INVALID_TRANSITION")

	// Undone by its mirror image, once.
	c := h.correct("journal", id)
	h.accountant.do("POST", h.of("corrections"), object{"kind": "journal", "subject_id": id, "reason": "x"}).wantCode(409, "ALREADY_ASKED")
	h.treasurer.do("POST", decide(c, "approve"), nil).want(204)
	h.accountant.do("POST", h.of("corrections"), object{"kind": "journal", "subject_id": id, "reason": "x"}).wantCode(409, "NOT_POSSIBLE")
	if n := scalar[int](h.env, `SELECT count(*) FROM (SELECT account_id FROM finance.ledger GROUP BY 1 HAVING sum(change_minor) <> 0) x`); n != 0 {
		t.Error("the entry was not undone completely")
	}
	seen := data[struct {
		Status     string
		ReversedBy struct{ Number int } `json:"reversed_by"`
	}](h.accountant.do("GET", "/journals/"+id.String(), nil).want(200))
	if seen.Status != "posted" || seen.ReversedBy.Number != 2 {
		t.Errorf("the first entry now shows %+v", seen)
	}

	// Below the limit of the books, one person is enough.
	h.treasurer.do("PATCH", "/books/"+h.book.String(), object{
		"legal_entity": object{"name": "Lake"}, "due_days": 10, "own_entry_limit_minor": 500,
		"late_fee_kind": "none", "late_fee_value": 0, "late_fee_grace_days": 0, "version": 1,
	}).want(204)
	small, big := h.entry(h.accountant, "5600", "4300", 500, h.today), h.entry(h.accountant, "5600", "4300", 501, h.today)
	h.accountant.do("POST", journal(small, "post"), object{"version": 1}).want(204)
	h.accountant.do("POST", journal(big, "post"), object{"version": 1}).wantCode(403, "SELF_APPROVAL")
}

func TestMonthlyBills(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	// 1,234 sq ft as the register keeps it, and a flat without an area.
	h.exec(`UPDATE property.units SET area_sq_m = 114.64 WHERE id = $1`, h.a1)
	empty := h.unit(h.tenant, h.society, "A-103")
	tax := data[created](h.accountant.do("POST", h.of("taxes"), object{"name": "GST", "rate_basis_points": 1800, "account_id": h.account["2400"], "basis": "Anil's note"}).want(201)).ID
	h.accountant.do("POST", h.of("taxes"), object{"name": "Cess", "rate_basis_points": 100, "account_id": h.account["2400"], "basis": ""}).want(422)
	h.charge("Maintenance", 333, object{"method": "per_sq_ft", "tax_ids": []uuid.UUID{tax}})
	h.charge("Water", 25001, object{"tax_ids": []uuid.UUID{tax}})
	h.charge("Parking", 0, object{"method": "by_unit", "amount_minor": nil, "units": []object{{"unit_id": h.a2, "amount_minor": 50000}}})
	h.charge("Shops only", 700, object{"unit_types": []string{"shop"}})
	h.charge("Next year", 700, object{"first_month": iso(h.start.AddDate(1, 0, 0))})

	// Two people prepare the same month at once.
	prepare := func(c *client) func() response {
		return func() response {
			return c.do("POST", h.of("billing-runs"), object{"month": iso(h.start), "issue_on": iso(h.start)})
		}
	}
	if got := atOnce(prepare(h.accountant), prepare(h.treasurer)); got[201] != 1 || got[422] != 1 {
		t.Fatalf("preparing twice at once: %v", got)
	}
	id := scalar[uuid.UUID](h.env, `SELECT id FROM finance.billing_runs`)
	view := data[struct {
		Bills      int
		TotalMinor int    `json:"total_minor"`
		DueOn      string `json:"due_on"`
		Problems   []struct {
			UnitCode string `json:"unit_code"`
			Kind     string
		}
	}](h.accountant.do("GET", "/billing-runs/"+id.String(), nil).want(200))
	if got := fmt.Sprint(view.Problems); got != "[{A-102 no_area} {A-103 no_area} {A-103 no_owner}]" {
		t.Errorf("problems: %s", got)
	}
	if view.DueOn != iso(h.start.AddDate(0, 0, 10)) {
		t.Errorf("due on %s", view.DueOn)
	}
	// 1,234 × 3.33 = 4,109.22; with 250.01 that is 4,359.23, of which 18% is 784.6614.
	b := h.bill(h.accountant, h.billOf(id, h.a1))
	if got := fmt.Sprint(b.Lines); got != "[{charge Maintenance (1234 sq ft) 410922} {charge Water 25001} {tax GST 18% 78466}]" || b.TotalMinor != 514389 || b.BillTo != "Omana" {
		t.Errorf("A-101 pays %d for %s", b.TotalMinor, got)
	}
	if got := h.bill(h.accountant, h.billOf(id, h.a2)); got.TotalMinor != 50000+25001+4500 {
		t.Errorf("A-102 pays %+v", got)
	}
	// Until they are sent, bills do not exist for the owners, and nothing is in the books.
	h.omana.do("GET", "/invoices/"+h.billOf(id, h.a1).String(), nil).want(404)
	if n := len(ids(h.omana.do("GET", h.of("invoices"), nil).want(200))); n != 0 {
		t.Errorf("Omana sees %d bills", n)
	}

	// A charge is corrected, and the bills are worked out again.
	h.exec(`UPDATE property.units SET area_sq_m = 100 WHERE id IN ($1, $2)`, h.a2, empty)
	h.accountant.do("POST", run(id, "prepare"), nil).want(204)
	h.accountant.do("POST", run(id, "submit"), nil).want(204)
	h.accountant.do("POST", run(id, "prepare"), nil).wantCode(409, "INVALID_TRANSITION")
	h.accountant.do("POST", run(id, "approve"), nil).want(403)
	h.treasurer.do("POST", run(id, "reject"), object{"reason": "Check A-103"}).want(204)
	h.treasurer.do("POST", run(id, "submit"), nil).want(204)
	h.treasurer.do("POST", run(id, "approve"), nil).wantCode(403, "SELF_APPROVAL")
	approve := func(c *client) func() response {
		return func() response { return c.do("POST", run(id, "approve"), nil) }
	}
	if got := atOnce(approve(h.president), approve(h.president.copy())); got[204] != 1 || got[409] != 1 {
		t.Errorf("approving twice at once: %v", got)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM finance.journals WHERE source_type = 'invoice'`); n != 3 {
		t.Errorf("%d entries for 3 bills", n)
	}
	h.accountant.do("POST", run(id, "discard"), nil).wantCode(409, "INVALID_TRANSITION")

	// Each owner sees their own, and is told without an amount.
	mine, other := h.billOf(id, h.a1), h.billOf(id, h.a2)
	if got := ids(h.omana.do("GET", h.of("invoices"), nil).want(200)); !slices.Equal(got, []uuid.UUID{mine}) {
		t.Errorf("Omana sees %v", got)
	}
	if got := h.bill(h.omana, mine); *got.Number != 1 || got.EntryID != nil {
		t.Errorf("Omana's bill: %+v", got)
	}
	h.omana.do("GET", "/invoices/"+other.String(), nil).want(404)
	h.omana.do("GET", h.of("expenses"), nil).want(403)
	h.omana.do("GET", run(id, "invoices"), nil).want(403)
	h.work()
	titles := allTitles(h.env, h.omanaPerson)
	wantTitle(t, titles, "Your bill for A-101 is here")
	if slices.ContainsFunc(titles, func(s string) bool { return strings.Contains(s, "5") && strings.Contains(s, "514") }) {
		t.Errorf("a message gives an amount: %q", titles)
	}

	// The charge that these bills used can only change for later months.
	charge := scalar[uuid.UUID](h.env, `SELECT id FROM finance.charges WHERE name = 'Water'`)
	change := object{"name": "Water", "account_id": h.account["4100"], "method": "per_unit", "amount_minor": 30000, "version": 1}
	h.accountant.do("POST", "/charges/"+charge.String()+"/change", with(change, object{"first_month": iso(h.start)})).want(422)
	h.accountant.do("POST", "/charges/"+charge.String()+"/change", with(change, object{"first_month": iso(h.start.AddDate(0, 2, 0))})).want(201)
	for month, want := range map[int]string{1: "Water 25001", 2: "Water 30000"} {
		b := h.bill(h.accountant, h.billOf(h.prepare(month), h.a1))
		if !strings.Contains(fmt.Sprint(b.Lines), want) {
			t.Errorf("month %d: %v", month, b.Lines)
		}
	}
}

func TestPaymentsSettleBills(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.charge("Maintenance", 10000)
	first, second, third := h.send(h.prepare(0)), h.send(h.prepare(1)), h.send(h.prepare(2))
	b1, b2, b3 := h.billOf(first, h.a1), h.billOf(second, h.a1), h.billOf(third, h.a1)

	// The bill that was named, then the oldest, and the rest waits.
	p := h.pay(h.a1, 15000, h.today, object{"invoice_id": b2, "reference": "UTR1"})
	if got := h.paid(h.accountant, p); fmt.Sprint(got.Allocations) != "[{1 5000} {3 10000}]" && fmt.Sprint(got.Allocations) != "[{3 10000} {1 5000}]" {
		t.Errorf("used for %v", got.Allocations)
	}
	big := h.pay(h.a1, 40000, h.today)
	if h.bill(h.accountant, b1).PaidMinor != 10000 || h.bill(h.accountant, b3).PaidMinor != 10000 || h.paid(h.accountant, big).LeftMinor != 25000 {
		t.Errorf("after the second payment: %+v", h.paid(h.accountant, big))
	}
	h.accountant.do("POST", h.of("payments"), h.payment(h.a1, 100, h.today, object{"invoice_id": b1})).want(422) // Paid already.
	h.accountant.do("POST", h.of("payments"), h.payment(h.a1, 100, h.today, object{"invoice_id": h.billOf(first, h.a2)})).want(422)

	// The next bill takes what was paid ahead.
	fourth := h.send(h.prepare(3))
	if got := h.bill(h.omana, h.billOf(fourth, h.a1)); got.PaidMinor != 10000 || got.Overdue {
		t.Errorf("the next bill: %+v", got)
	}
	dues := data[struct {
		DueMinor    int `json:"due_minor"`
		CreditMinor int `json:"credit_minor"`
		Units       []struct {
			UnitCode string `json:"unit_code"`
		}
	}](h.omana.do("GET", h.in("dues"), nil).want(200))
	if dues.DueMinor != 0 || dues.CreditMinor != 15000 || len(dues.Units) != 1 {
		t.Errorf("Omana's dues: %+v", dues)
	}
	if got := h.bill(h.ned, h.billOf(first, h.a2)); !got.Overdue || got.PaidMinor != 0 {
		t.Errorf("Ned's bill: %+v", got)
	}

	// The same payment twice: by the same click, by two clicks at once, and by its reference.
	h.accountant.do("POST", h.of("payments"), h.payment(h.a1, 15000, h.today, object{"reference": "utr1"})).want(422)
	h.accountant.header.Set("Idempotency-Key", uuid.NewString())
	again := h.payment(h.a2, 7000, h.today, object{"payer": "Ned"})
	before := scalar[int](h.env, `SELECT count(*) FROM finance.journals`)
	other := h.accountant.copy()
	other.header = h.accountant.header.Clone()
	got := atOnce(func() response { return h.accountant.do("POST", h.of("payments"), again) }, func() response { return other.do("POST", h.of("payments"), again) })
	if got[201]+got[409] != 2 || got[201] < 1 {
		t.Errorf("paying twice at once: %v", got)
	}
	h.accountant.do("POST", h.of("payments"), again).want(201)
	if n := scalar[int](h.env, `SELECT count(*) FROM finance.payments WHERE unit_id = $1`, h.a2); n != 1 {
		t.Errorf("%d payments instead of one", n)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM finance.journals`) - before; n != 2 {
		t.Errorf("%d entries instead of the payment and its use", n)
	}
	h.accountant.header.Del("Idempotency-Key")

	// Who sees a receipt.
	if r := h.paid(h.omana, p); r.RecordedBy != nil {
		t.Errorf("Omana sees what is for the office: %+v", r)
	}
	h.ned.do("GET", "/payments/"+p.String(), nil).want(404)
	if n := len(ids(h.ned.do("GET", h.of("payments"), nil).want(200))); n != 1 {
		t.Errorf("Ned sees %d payments", n)
	}
	h.ned.do("POST", h.of("payments"), again).want(403)
	h.work()
	wantTitle(t, allTitles(h.env, h.omanaPerson), "Your payment for A-101 has arrived")

	for name, wrong := range map[string]object{
		"nothing": {"amount_minor": 0}, "tomorrow": {"received_on": iso(h.today.AddDate(0, 0, 1))}, "cheque without a number": {"method": "cheque"},
		"a foreign unit": {"unit_id": uuid.New()}, "no such account": {"money_account_id": uuid.New()},
	} {
		if got := h.accountant.do("POST", h.of("payments"), h.payment(h.a1, 100, h.today, wrong)); got.status != 422 {
			t.Errorf("%s: got %d", name, got.status)
		}
	}
}

func TestWhoeverSellsNoLongerSeesNewBills(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.charge("Maintenance", 10000)
	paid, open := h.billOf(h.send(h.prepare(0)), h.a1), h.billOf(h.send(h.prepare(1)), h.a1)
	h.pay(h.a1, 10000, h.start.AddDate(0, 1, 5))
	buyer := h.person("bina")
	h.exec(`UPDATE property.ownerships SET valid_until = $2 WHERE unit_id = $1`, h.a1, h.today)
	h.exec(`INSERT INTO property.ownerships (tenant_id, society_id, unit_id, resident_id, valid_from, verification_status, created_by) VALUES ($1, $2, $3, $4, $5, 'verified', $6)`,
		h.tenant, h.society, h.a1, h.resident(h.tenant, h.society, "Bina", &buyer), h.today, buyer.ID)
	b := h.signIn(buyer)
	// The unit still owes the second bill, so it is the buyer's now. What is settled is not their business.
	b.do("GET", "/invoices/"+paid.String(), nil).want(404)
	h.bill(b, open)
	if got := ids(b.do("GET", h.of("invoices"), nil).want(200)); !slices.Equal(got, []uuid.UUID{open}) {
		t.Errorf("Bina sees %v", got)
	}
	if got := h.omana.do("GET", "/invoices/"+open.String(), nil); got.status != 404 && got.status != 403 {
		t.Errorf("Omana sold the flat and gets %d", got.status)
	}
}

func TestCorrections(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.charge("Maintenance", 10000)
	first, second := h.billOf(h.send(h.prepare(0)), h.a1), h.billOf(h.send(h.prepare(1)), h.a1)
	cheque := h.pay(h.a1, 12000, h.today, object{"method": "cheque", "reference": "000123"})
	account := func(code string) int {
		return scalar[int](h.env, `SELECT COALESCE(sum(change_minor), 0)::bigint FROM finance.ledger WHERE account_id = $1`, h.account[code])
	}

	// Nobody decides on their own request, and nothing happens before the decision.
	c := data[created](h.treasurer.do("POST", h.of("corrections"), object{"kind": "payment", "subject_id": cheque, "reason": "The cheque bounced"}).want(201)).ID
	h.treasurer.do("POST", decide(c, "approve"), nil).wantCode(403, "SELF_APPROVAL")
	h.accountant.do("POST", decide(c, "approve"), nil).want(403)
	if h.bill(h.accountant, first).PaidMinor != 10000 {
		t.Error("the request alone changed something")
	}
	approve := func(c2 *client) func() response {
		return func() response { return c2.do("POST", decide(c, "approve"), nil) }
	}
	if got := atOnce(approve(h.president), approve(h.president.copy())); got[204] != 1 || got[409] != 1 {
		t.Errorf("approving twice at once: %v", got)
	}
	if h.bill(h.accountant, first).PaidMinor != 0 || h.bill(h.accountant, second).PaidMinor != 0 || h.paid(h.accountant, cheque).Status != "reversed" {
		t.Error("the bounced cheque still counts")
	}
	h.work()
	wantTitle(t, allTitles(h.env, h.omanaPerson), "no longer counts")
	h.pay(h.a1, 12000, h.today, object{"method": "cheque", "reference": "000123"}) // The bank tried again.

	// A cancelled bill gives back what was paid on it. That pays the next one.
	h.treasurer.do("POST", decide(h.correct("invoice", first), "approve"), nil).want(204)
	if b := h.bill(h.omana, first); b.Status != "cancelled" || b.PaidMinor != 0 {
		t.Errorf("the cancelled bill: %+v", b)
	}
	if b := h.bill(h.omana, second); b.PaidMinor != 10000 {
		t.Errorf("the other bill: %+v", b)
	}
	if account("4100") != -30000 { // Three of the four bills are left, one of them Omana's.
		t.Errorf("income is %d", account("4100"))
	}

	// What is left can be paid back, but no more.
	pay := scalar[uuid.UUID](h.env, `SELECT id FROM finance.payments WHERE status = 'received'`)
	refund := object{"amount_minor": 1500, "money_account_id": h.bank, "method": "transfer"}
	h.accountant.do("POST", h.of("corrections"), with(object{"kind": "refund", "subject_id": pay, "reason": "Moved out"}, refund, object{"amount_minor": 2001})).want(422)
	h.accountant.do("POST", h.of("corrections"), object{"kind": "refund", "subject_id": pay, "reason": "Moved out", "amount_minor": 5}).want(422)
	r := h.correct("refund", pay, refund)
	// While it waits, no bill takes the money.
	extra := h.extra(h.a1, 1000, h.today)
	if h.bill(h.accountant, extra).PaidMinor != 0 {
		t.Error("a bill took money that may go back")
	}
	h.treasurer.do("POST", decide(r, "reject"), object{"reason": "They still owe something"}).want(204)
	if h.bill(h.accountant, extra).PaidMinor != 1000 {
		t.Error("after the refusal the money does not count again")
	}
	h.treasurer.do("POST", decide(h.correct("refund", pay, refund, object{"amount_minor": 600}), "approve"), nil).want(204)
	if got := h.paid(h.omana, pay); got.LeftMinor != 400 || got.RefundedMinor != 600 {
		t.Errorf("after the refund: %+v", got)
	}
	if got := scalar[int](h.env, `SELECT sum(change_minor)::bigint FROM finance.ledger l JOIN finance.money_accounts m ON m.account_id = l.account_id AND m.id = $1`, h.bank); got != 11400 {
		t.Errorf("the bank holds %d", got)
	}
	h.accountant.do("POST", h.of("corrections"), object{"kind": "payment", "subject_id": pay, "reason": "x"}).wantCode(409, "REFUNDED")
	w := h.correct("invoice", second)
	h.accountant.do("POST", decide(w, "withdraw"), nil).want(204)
	h.treasurer.do("POST", decide(w, "approve"), nil).want(409)

	// Entries that follow from something else are undone there.
	entry := scalar[uuid.UUID](h.env, `SELECT id FROM finance.journals WHERE source_type = 'payment' LIMIT 1`)
	h.accountant.do("POST", h.of("corrections"), object{"kind": "journal", "subject_id": entry, "reason": "x"}).wantCode(409, "NOT_MANUAL")
	h.omana.do("GET", h.of("corrections"), nil).want(403)
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE action IN ('finance.correction.request', 'finance.correction.approve', 'finance.correction.reject', 'finance.correction.withdraw') AND outcome = 'success'`); n != 10 {
		t.Errorf("%d audit events about 5 corrections", n)
	}
}

func TestLateFees(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.charge("Maintenance", 10050)
	rules := object{"legal_entity": object{"name": "Lake"}, "due_days": 10, "own_entry_limit_minor": 0, "late_fee_kind": "percent", "late_fee_value": 150, "late_fee_grace_days": 15, "version": 1}
	h.treasurer.do("PATCH", "/books/"+h.book.String(), rules).want(422) // Nobody confirmed it.
	h.accountant.do("PATCH", "/books/"+h.book.String(), with(rules, object{"late_fee_basis": "x"})).want(403)
	h.send(h.prepare(0))
	h.treasurer.do("PATCH", "/books/"+h.book.String(), with(rules, object{"late_fee_basis": "Bye-law 71, confirmed by Anil"})).want(204)
	h.pay(h.a2, 10050, h.start.AddDate(0, 0, 20), object{"payer": "Ned"})

	// 1.5% of 100.50 is 1.5075. In the second month it is on two bills, but not on the first fee.
	for month, want := range []string{1: "151", 2: "302"} {
		if month == 0 {
			continue
		}
		r := h.send(h.prepare(month))
		if got := h.bill(h.accountant, h.billOf(r, h.a1)); !strings.Contains(fmt.Sprint(got.Lines), "{late_fee Late fee "+want+"}") {
			t.Errorf("month %d: %v, want %s", month, got.Lines, want)
		}
	}
	if got := h.bill(h.accountant, scalar[uuid.UUID](h.env, `SELECT id FROM finance.invoices WHERE unit_id = $1 ORDER BY issue_on OFFSET 1 LIMIT 1`, h.a2)); len(got.Lines) != 1 {
		t.Errorf("Ned paid in time and gets %v", got.Lines)
	}
	if got := scalar[int](h.env, `SELECT -sum(change_minor)::bigint FROM finance.ledger WHERE account_id = $1`, h.account["4200"]); got != 151+302+151 {
		t.Errorf("late fees in the books: %d", got) // The last is Ned's for the second month.
	}
}

func TestExpenses(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	body := object{"paid_on": iso(h.today), "payee": "Bright Electricals", "description": "Bulbs", "account_id": h.account["5300"], "money_account_id": h.cash, "method": "cash", "amount_minor": 45050}
	h.president.do("POST", h.of("expenses"), body).want(403)
	h.accountant.do("POST", h.of("expenses"), with(body, object{"account_id": h.account["4100"]})).want(422)
	h.accountant.do("POST", h.of("expenses"), with(body, object{"account_id": h.account["1100"]})).want(422)
	id := data[created](h.accountant.do("POST", h.of("expenses"), body).want(201)).ID
	path := "/expenses/" + id.String()
	status := func(path string) string {
		t.Helper()
		return data[struct{ Status string }](h.president.do("GET", path, nil).want(200)).Status
	}
	// Above the limit it counts only once a second person agrees. Until then its month stays open.
	if status(path) != "waiting" || h.on("5300") != 0 {
		t.Errorf("the expense is %s, and %d counts", status(path), h.on("5300"))
	}
	h.accountant.do("POST", path+"/approve", nil).want(403)
	h.accountant.do("POST", h.of("corrections"), object{"kind": "expense", "subject_id": id, "reason": "x"}).wantCode(409, "NOT_POSSIBLE")
	h.work()
	if inbox := string(h.president.do("GET", "/notifications", nil).want(200).body); !strings.Contains(inbox, "Expense 1") {
		t.Errorf("nobody else heard of the expense: %s", inbox)
	}
	approve := func(c *client) func() response { return func() response { return c.do("POST", path+"/approve", nil) } }
	if got := atOnce(approve(h.president), approve(h.treasurer)); got[204] != 1 || got[409] != 1 {
		t.Errorf("approving twice at once: %v", got)
	}
	if status(path) != "paid" || h.on("5300") != 45050 {
		t.Errorf("after the approval the expense is %s, and %d counts", status(path), h.on("5300"))
	}
	own := "/expenses/" + data[created](h.treasurer.do("POST", h.of("expenses"), body).want(201)).ID.String()
	h.treasurer.do("POST", own+"/approve", nil).wantCode(403, "SELF_APPROVAL")
	h.president.do("POST", own+"/reject", object{"reason": " "}).want(422)
	h.president.do("POST", own+"/reject", object{"reason": "Not ours"}).want(204)
	h.president.do("POST", own+"/approve", nil).want(409)
	taken := "/expenses/" + data[created](h.accountant.do("POST", h.of("expenses"), body).want(201)).ID.String()
	h.accountant.do("POST", taken+"/withdraw", nil).want(204)
	if h.on("5300") != 45050 || status(own) != "rejected" || status(taken) != "withdrawn" {
		t.Errorf("%d counts, though one is %s and one %s", h.on("5300"), status(own), status(taken))
	}
	h.accountant.do("GET", path+"/receipt", nil).want(404)
	h.accountant.upload("PUT", path+"/receipt", "bill.pdf", []byte("no picture")).want(422)
	h.accountant.upload("PUT", path+"/receipt", "bill.pdf", []byte("%PDF-1.7 x")).want(204)
	h.accountant.upload("PUT", path+"/receipt", "other.pdf", []byte("%PDF-1.7 y")).wantCode(409, "RECEIPT_EXISTS")
	h.president.do("GET", path+"/receipt", nil).wantCode(409, "FILE_WAITING")
	h.work()
	h.president.do("GET", path+"/receipt", nil).want(200)
	h.omana.do("GET", path+"/receipt", nil).want(403)

	h.president.do("POST", decide(h.correct("expense", id), "approve"), nil).want(204)
	if got := data[struct{ Status string }](h.president.do("GET", path, nil).want(200)); got.Status != "reversed" {
		t.Errorf("the expense is %s", got.Status)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM (SELECT account_id FROM finance.ledger GROUP BY 1 HAVING sum(change_minor) <> 0) x`); n != 0 {
		t.Error("the expense was not undone completely")
	}
}

type group struct {
	TotalMinor int `json:"total_minor"`
}

// TestReportsAgree does many things in a random order, and then compares the reports with each other.
func TestReportsAgree(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.limit(90_000)
	h.charge("Maintenance", 123457)
	h.exec(`UPDATE property.units SET area_sq_m = 87.65`)
	h.charge("Sinking fund", 1999, object{"method": "per_sq_m", "account_id": h.account["3200"]})
	random := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // The same order each time.
	units := []uuid.UUID{h.a1, h.a2}
	for month := range 6 {
		r := h.prepare(month)
		h.send(r)
		for range 3 {
			day := h.start.AddDate(0, month, random.IntN(27))
			unit := units[random.IntN(2)]
			switch random.IntN(4) {
			case 0:
				h.accountant.do("POST", h.of("expenses"), object{
					"paid_on": iso(day), "payee": "Guards Ltd", "description": "Guards", "account_id": h.account["5100"],
					"money_account_id": h.bank, "method": "transfer", "amount_minor": 1 + random.IntN(90000),
				}).want(201)
			case 1:
				id := h.entry(h.accountant, "5600", "2200", 1+random.IntN(5000), day)
				h.treasurer.do("POST", journal(id, "post"), object{"version": 1}).want(204)
			case 2:
				h.pay(unit, 1+random.IntN(400000), day)
			case 3:
				h.treasurer.do("POST", decide(h.correct("payment", h.pay(unit, 5000, day)), "approve"), nil).want(204)
			}
		}
	}
	h.entry(h.accountant, "5600", "4300", 777, h.today) // A draft counts nowhere.

	until := "?until=" + iso(h.today)
	middle := h.start.AddDate(0, 3, 0)
	trial := data[struct {
		DebitMinor  int `json:"debit_minor"`
		CreditMinor int `json:"credit_minor"`
		Accounts    []struct {
			ID          uuid.UUID
			Type        string
			BeforeMinor int `json:"before_minor"`
			DebitMinor  int `json:"debit_minor"`
			CreditMinor int `json:"credit_minor"`
			AfterMinor  int `json:"after_minor"`
		}
	}](h.accountant.do("GET", h.of("trial-balance")+until+"&from="+iso(middle), nil).want(200))
	sum, income := 0, 0
	for _, a := range trial.Accounts {
		sum += a.AfterMinor
		if a.BeforeMinor+a.DebitMinor-a.CreditMinor != a.AfterMinor {
			t.Errorf("an account does not add up: %+v", a)
		}
		if a.Type == "income" || a.Type == "expense" {
			income -= a.AfterMinor
		}
		ledger := data[struct {
			BeforeMinor int `json:"before_minor"`
			AfterMinor  int `json:"after_minor"`
			Lines       []struct {
				BalanceMinor int `json:"balance_minor"`
			}
		}](h.accountant.do("GET", "/accounts/"+a.ID.String()+"/ledger"+until+"&from="+iso(middle), nil).want(200))
		if ledger.BeforeMinor != a.BeforeMinor || ledger.AfterMinor != a.AfterMinor {
			t.Errorf("the ledger says %d to %d, the trial balance %+v", ledger.BeforeMinor, ledger.AfterMinor, a)
		}
		if n := len(ledger.Lines); n > 0 && ledger.Lines[n-1].BalanceMinor != a.AfterMinor {
			t.Errorf("the last line of the ledger says %d instead of %d", ledger.Lines[n-1].BalanceMinor, a.AfterMinor)
		}
	}
	if trial.DebitMinor != trial.CreditMinor || trial.DebitMinor == 0 || sum != 0 {
		t.Errorf("the trial balance: %d debit, %d credit, %d in all", trial.DebitMinor, trial.CreditMinor, sum)
	}
	result := data[struct {
		Income, Expenses group
		SurplusMinor     int `json:"surplus_minor"`
	}](h.accountant.do("GET", h.of("profit-and-loss")+until, nil).want(200))
	if result.SurplusMinor != income || result.Income.TotalMinor-result.Expenses.TotalMinor != income {
		t.Errorf("surplus %+v, but the trial balance says %d", result, income)
	}
	sheet := data[struct {
		Assets, Liabilities, Equity group
		Earlier                     int `json:"earlier_surplus_minor"`
		OfYear                      int `json:"surplus_of_year_minor"`
		AssetsMinor                 int `json:"assets_minor"`
		OwedAndEquityMinor          int `json:"owed_and_equity_minor"`
	}](h.accountant.do("GET", h.of("balance-sheet")+until, nil).want(200))
	if sheet.AssetsMinor != sheet.OwedAndEquityMinor || sheet.AssetsMinor != sheet.Assets.TotalMinor || sheet.Earlier+sheet.OfYear != income ||
		sheet.Liabilities.TotalMinor+sheet.Equity.TotalMinor+income != sheet.AssetsMinor {
		t.Errorf("the balance sheet: %+v", sheet)
	}

	file := h.treasurer.do("GET", h.of("export")+until+"&from="+iso(h.start), nil).want(200)
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(file.body), "\ufeff"))).ReadAll()
	must(t, err)
	if want := scalar[int](h.env, `SELECT count(*) FROM finance.ledger`); len(rows) != want+1 {
		t.Errorf("the download has %d rows for %d postings", len(rows)-1, want)
	}
	if scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE action = 'finance.report.export' AND outcome = 'success'`) != 1 {
		t.Error("nobody will know about the download")
	}
	h.accountant.do("GET", h.of("trial-balance"), nil).want(400)
	h.accountant.do("GET", h.of("balance-sheet")+"?until=2026-02-31", nil).want(400)
	h.omana.do("GET", h.of("balance-sheet")+until, nil).want(403)
}

func TestComparingWithTheBank(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.limit(100)
	h.pay(h.a1, 10000, h.start.AddDate(0, 0, 2))
	h.pay(h.a2, 7000, h.start.AddDate(0, 0, 28), object{"payer": "Ned", "method": "cheque", "reference": "9"}) // Reaches the bank in the next month.
	list := "/money-accounts/" + h.bank.String() + "/reconciliations"
	end := h.start.AddDate(0, 1, -1)
	h.accountant.do("POST", list, object{"ends_on": iso(h.today.AddDate(0, 0, 1)), "closing_minor": 0}).want(422)
	id := data[created](h.accountant.do("POST", list, object{"ends_on": iso(end), "closing_minor": 9900}).want(201)).ID
	h.accountant.do("POST", list, object{"ends_on": iso(end), "closing_minor": 9900}).wantCode(409, "ALREADY_OPEN")
	path := "/reconciliations/" + id.String()
	type view struct {
		DifferenceMinor int `json:"difference_minor"`
		OpeningMinor    int `json:"opening_minor"`
		Lines           []struct {
			ID          uuid.UUID
			AmountMinor int `json:"amount_minor"`
			Found       bool
		}
	}
	show := func(path string) view { return data[view](h.accountant.do("GET", path, nil).want(200)) }
	h.accountant.do("POST", path+"/lines", object{"line_ids": []uuid.UUID{show(path).Lines[0].ID}, "found": true}).want(204)
	if got := show(path).DifferenceMinor; got != -100 {
		t.Errorf("the difference is %d", got)
	}
	h.accountant.do("POST", path+"/finish", nil).wantCode(409, "DIFFERENCE")
	// The bank took a fee that nobody had recorded.
	h.accountant.do("POST", h.of("expenses"), object{
		"paid_on": iso(end), "payee": "City Bank", "description": "Fee", "account_id": h.account["5600"],
		"money_account_id": h.bank, "method": "other", "amount_minor": 100,
	}).want(201)
	for _, l := range show(path).Lines {
		if l.AmountMinor == -100 {
			h.accountant.do("POST", path+"/lines", object{"line_ids": []uuid.UUID{l.ID}, "found": true}).want(204)
		}
	}
	h.accountant.do("POST", path+"/finish", nil).want(204)
	h.accountant.do("POST", path+"/discard", nil).wantCode(409, "INVALID_TRANSITION")
	h.accountant.do("POST", list, object{"ends_on": iso(end), "closing_minor": 9900}).want(422)

	next := "/reconciliations/" + data[created](h.accountant.do("POST", list, object{"ends_on": iso(end.AddDate(0, 0, 5)), "closing_minor": 16900}).want(201)).ID.String()
	if got := show(next); got.OpeningMinor != 9900 || len(got.Lines) != 1 || got.Lines[0].AmountMinor != 7000 {
		t.Errorf("the next statement starts with %+v", got)
	}
	h.president.do("POST", next+"/discard", nil).want(403)
	h.accountant.do("POST", next+"/discard", nil).want(204)
}

// TestClubBooksAreApart puts a club's book next to the society's. Money that a payment
// service holds goes through a clearing account of its own.
func TestClubBooksAreApart(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	_, club := h.club(h.tenant, h.society, "Lake Club", h.accountantPerson)
	add := func(table, columns, values string, args ...any) uuid.UUID {
		t.Helper()
		return scalar[uuid.UUID](h.env, `INSERT INTO finance.`+table+` (tenant_id, society_id, book_id, `+columns+`) VALUES ($1, $2, $3, `+values+`) RETURNING id`, append([]any{h.tenant, h.society, club}, args...)...)
	}
	bar := add("accounts", "code, name, type", "'4100', 'Bar', 'income'")
	bank := add("accounts", "code, name, type, purpose", "'1001', 'Club bank', 'asset', 'money'")
	box := add("money_accounts", "account_id, kind", "$4, 'bank'", bank)
	sale := add("journals", "posted_on, source_type, narration, created_by", "$4, 'manual', 'Bar', $5", h.today, h.accountantPerson.ID)

	// People of the society do not reach the club's book by any address.
	for _, c := range []*client{h.accountant, h.treasurer, h.omana} {
		for _, path := range []string{"accounts", "journals", "invoices", "payments", "expenses", "trial-balance?until=" + iso(h.today)} {
			if got := c.do("GET", "/books/"+club.String()+"/"+path, nil); got.status != 404 && got.status != 403 {
				t.Errorf("%s of the club: got %d", path, got.status)
			}
		}
		c.do("GET", "/journals/"+sale.String(), nil).want(map[bool]int{true: 403, false: 404}[c == h.omana])
	}
	h.treasurer.do("GET", "/books/"+club.String()+"/trial-balance?until="+iso(h.today), nil).want(404)
	if got := ids(h.treasurer.do("GET", h.in("books"), nil).want(200)); !slices.Equal(got, []uuid.UUID{h.book}) {
		t.Errorf("the society's books: %v", got)
	}
	// Nor can an entry or payment of one book touch the other.
	h.accountant.do("POST", h.of("journals"), object{"posted_on": iso(h.today), "narration": "x", "lines": []object{
		{"account_id": bar, "debit_minor": 5}, {"account_id": h.account["4300"], "credit_minor": 5},
	}}).want(422)
	h.accountant.do("POST", h.of("payments"), h.payment(h.a1, 100, h.today, object{"money_account_id": box})).want(422)
	if _, err := h.owner.Exec(t.Context(), `INSERT INTO finance.journal_lines (tenant_id, society_id, book_id, journal_id, position, account_id, debit_minor)
		VALUES ($1, $2, $3, $4, 1, $5, 5)`, h.tenant, h.society, club, sale, h.account["4300"]); err == nil {
		t.Error("the database lets a club entry use an account of the society")
	}

	// A payment service collects for the society, keeps a fee, and pays out later.
	service := data[created](h.accountant.do("POST", h.of("money-accounts"), object{"name": "Payment service", "kind": "clearing"}).want(201)).ID
	h.pay(h.a1, 10000, h.today, object{"money_account_id": service, "method": "other"})
	at := func(money uuid.UUID) uuid.UUID {
		return scalar[uuid.UUID](h.env, `SELECT account_id FROM finance.money_accounts WHERE id = $1`, money)
	}
	payout := data[created](h.accountant.do("POST", h.of("journals"), object{"posted_on": iso(h.today), "narration": "Payout", "lines": []object{
		{"account_id": at(h.bank), "debit_minor": 9800}, {"account_id": h.account["5600"], "debit_minor": 200}, {"account_id": at(service), "credit_minor": 10000},
	}}).want(201)).ID
	h.treasurer.do("POST", journal(payout, "post"), object{"version": 1}).want(204)
	if left := scalar[int](h.env, `SELECT sum(change_minor)::bigint FROM finance.ledger WHERE account_id = $1`, at(service)); left != 0 {
		t.Errorf("the service still holds %d", left)
	}
}

func TestBillReminders(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.charge("Maintenance", 10000)
	h.send(h.prepare(5, object{"issue_on": iso(h.today), "due_on": iso(h.today.AddDate(0, 0, 20))}))
	h.work()
	due := func() { // Time passes.
		h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE id = (SELECT id FROM integrations.outbox_events WHERE processed_at IS NULL AND event_type = 'finance.bills' ORDER BY available_at LIMIT 1)`)
		h.work()
	}
	h.pay(h.a2, 10000, h.today, object{"payer": "Ned"})
	due()
	wantTitle(t, allTitles(h.env, h.omanaPerson), "is due on")
	due()
	wantTitle(t, allTitles(h.env, h.omanaPerson), "is overdue")
	due()
	wantTitle(t, allTitles(h.env, h.omanaPerson), "and is still unpaid")
	if n := scalar[int](h.env, `SELECT count(*) FROM communications.notifications WHERE urgent`); n != 1 {
		t.Errorf("%d messages are urgent, want only the last", n)
	}
	if got := strings.Join(allTitles(h.env, h.nedPerson), "|"); strings.Contains(got, "due") {
		t.Errorf("Ned has paid and still hears %q", got)
	}
}
