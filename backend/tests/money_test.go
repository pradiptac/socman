package tests

import (
	"encoding/xml"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func (h *till) on(code string) int {
	h.t.Helper()
	return scalar[int](h.env, `SELECT COALESCE(sum(change_minor), 0)::bigint FROM finance.ledger WHERE account_id = $1`, h.account[code])
}

func (h *till) sweep() {
	h.t.Helper()
	must(h.t, h.db.SystemTx(h.t.Context(), func(q queries) error { return h.jobs.Sweep(h.t.Context(), q) }))
	h.work()
}

// limit sets up to which amount one person decides alone.
func (h *till) limit(minor int) {
	h.t.Helper()
	h.exec(`UPDATE finance.books SET own_entry_limit_minor = $1 WHERE id = $2`, minor, h.book)
}

type reduced struct {
	billView
	CreditedMinor int `json:"credited_minor"`
	OpenMinor     int `json:"open_minor"`
	Lines         []struct {
		ID            uuid.UUID
		CreditedMinor int `json:"credited_minor"`
	}
	Reductions []struct {
		Kind, Reason string
		AmountMinor  int `json:"amount_minor"`
	}
	UPI *struct{ ID, Name, Link string }
}

func (h *till) reduced(c *client, id uuid.UUID) reduced {
	h.t.Helper()
	return data[reduced](c.do("GET", "/invoices/"+id.String(), nil).want(200))
}

func TestReducingBills(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.charge("Maintenance", 10000)
	first, second := h.billOf(h.send(h.prepare(0)), h.a1), h.billOf(h.send(h.prepare(1)), h.a1)
	h.pay(h.a1, 10000, h.today)
	line := h.reduced(h.omana, first).Lines[0].ID
	off := func(kind string, id, line uuid.UUID, minor int) object {
		return object{"kind": kind, "subject_id": id, "reason": "The lift stood still", "lines": []object{{"line_id": line, "amount_minor": minor}}}
	}
	h.accountant.do("POST", h.of("corrections"), off("credit_note", first, line, 10001)).want(422)
	h.accountant.do("POST", h.of("corrections"), off("credit_note", second, line, 1)).want(422)
	h.accountant.do("POST", h.of("corrections"), with(off("credit_note", first, line, 1), object{"reason": " "})).want(422)
	h.omana.do("POST", h.of("corrections"), off("credit_note", first, line, 1)).want(403)

	// Above the limit a second person decides, and until then nothing changes.
	id := data[created](h.accountant.do("POST", h.of("corrections"), off("credit_note", first, line, 3000)).want(201)).ID
	if b := h.reduced(h.omana, first); b.CreditedMinor != 0 {
		t.Errorf("the request alone took something off: %+v", b)
	}
	h.treasurer.do("POST", decide(id, "approve"), nil).want(204)
	b := h.reduced(h.omana, first)
	if b.TotalMinor != 10000 || b.CreditedMinor != 3000 || b.PaidMinor != 7000 || b.OpenMinor != 0 || b.Lines[0].CreditedMinor != 3000 || len(b.Reductions) != 1 || b.Reductions[0].Reason != "The lift stood still" {
		t.Errorf("after the credit note: %+v", b)
	}
	// What was paid too much pays the next bill.
	if b := h.reduced(h.omana, second); b.PaidMinor != 3000 || b.OpenMinor != 7000 {
		t.Errorf("the next bill: %+v", b)
	}
	h.work()
	wantTitle(t, allTitles(h.env, h.omanaPerson), "is lower now")

	// Small ones need nobody else, but many small ones count together.
	h.limit(1000)
	line = h.reduced(h.omana, second).Lines[0].ID
	small := data[created](h.accountant.do("POST", h.of("corrections"), off("discount", second, line, 600)).want(201)).ID
	type view struct {
		Status      string
		WithinLimit bool `json:"within_limit"`
	}
	if got := data[view](h.accountant.do("GET", "/corrections/"+small.String(), nil).want(200)); got.Status != "approved" || !got.WithinLimit {
		t.Errorf("the small discount: %+v", got)
	}
	next := data[created](h.accountant.do("POST", h.of("corrections"), off("discount", second, line, 600)).want(201)).ID
	if got := data[view](h.accountant.do("GET", "/corrections/"+next.String(), nil).want(200)); got.Status != "pending" {
		t.Errorf("the second small discount: %+v", got)
	}
	if b := h.reduced(h.omana, second); b.OpenMinor != 6400 {
		t.Errorf("the bill after the discount: %+v", b)
	}
	// A bill that was reduced cannot be cancelled as well. The rest of it can be taken off.
	h.accountant.do("POST", decide(next, "withdraw"), nil).want(204)
	h.accountant.do("POST", h.of("corrections"), object{"kind": "invoice", "subject_id": second, "reason": "Mistake"}).wantCode(409, "REDUCED")
	rest := data[created](h.accountant.do("POST", h.of("corrections"), off("credit_note", second, line, 9400)).want(201)).ID
	h.treasurer.do("POST", decide(rest, "approve"), nil).want(204)
	if got := -h.on("4100"); got != 10000+7000+10000 {
		t.Errorf("income is %d", got)
	}
}

func TestDeposits(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	body := object{"unit_id": h.a1, "purpose": "Interior work", "payer": "Omana", "money_account_id": h.bank, "method": "transfer", "reference": "D1", "received_on": iso(h.today), "amount_minor": 50000}
	h.omana.do("POST", h.of("deposits"), body).want(403)
	h.accountant.do("POST", h.of("deposits"), with(body, object{"purpose": ""})).want(422)
	id := data[created](h.accountant.do("POST", h.of("deposits"), body).want(201)).ID
	path := "/deposits/" + id.String()
	type view struct {
		Status        string
		HeldMinor     int `json:"held_minor"`
		ReturnedMinor int `json:"returned_minor"`
		KeptMinor     int `json:"kept_minor"`
		Uses          []struct{ Kind string }
	}
	show := func(c *client) view { return data[view](c.do("GET", path, nil).want(200)) }
	if got := show(h.omana); got.HeldMinor != 50000 || h.on("2300") != -50000 {
		t.Errorf("the deposit: %+v, the books say %d", got, h.on("2300"))
	}
	h.ned.do("GET", path, nil).want(404)
	if n := len(ids(h.ned.do("GET", h.of("deposits"), nil).want(200))); n != 0 {
		t.Errorf("a neighbour sees %d deposits", n)
	}
	// It pays no bill, and is no income.
	bill := h.extra(h.a1, 1000, h.today)
	if h.bill(h.omana, bill).PaidMinor != 0 {
		t.Error("the deposit paid a bill")
	}
	back := object{"amount_minor": 40000, "money_account_id": h.bank, "method": "transfer"}
	h.accountant.do("POST", h.of("corrections"), with(object{"kind": "deposit_return", "subject_id": id, "reason": "Work done"}, back, object{"amount_minor": 50001})).want(422)
	r := h.correct("deposit_return", id, back)
	if show(h.omana).HeldMinor != 50000 {
		t.Error("the request alone paid something back")
	}
	h.accountant.do("POST", h.of("corrections"), object{"kind": "deposit_keep", "subject_id": id, "reason": "x", "amount_minor": 1, "account_id": h.account["4900"]}).wantCode(409, "ALREADY_ASKED")
	h.treasurer.do("POST", decide(r, "approve"), nil).want(204)
	h.accountant.do("POST", h.of("corrections"), object{"kind": "deposit", "subject_id": id, "reason": "x"}).want(409) // Part of it is gone.
	k := h.correct("deposit_keep", id, object{"amount_minor": 10000, "account_id": h.account["4900"]})
	h.treasurer.do("POST", decide(k, "approve"), nil).want(204)
	if got := show(h.omana); got.HeldMinor != 0 || got.ReturnedMinor != 40000 || got.KeptMinor != 10000 || len(got.Uses) != 2 || h.on("2300") != 0 {
		t.Errorf("at the end: %+v", got)
	}
	// One that never came is undone completely.
	wrong := data[created](h.accountant.do("POST", h.of("deposits"), with(body, object{"reference": "D2"})).want(201)).ID
	h.treasurer.do("POST", decide(h.correct("deposit", wrong), "approve"), nil).want(204)
	if h.on("2300") != 0 {
		t.Error("the wrong deposit is still in the books")
	}
	// One stays, so that the check after the test compares it with the books.
	h.accountant.do("POST", h.of("deposits"), with(body, object{"reference": "D3"})).want(201)
}

func TestReportedPayments(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.charge("Maintenance", 10000)
	bill := h.billOf(h.send(h.prepare(0)), h.a1)
	body := object{"unit_id": h.a1, "invoice_id": bill, "method": "upi", "reference": "441722100", "paid_on": iso(h.today), "amount_minor": 10000}
	h.ned.do("POST", h.of("payment-claims"), body).want(422)
	h.accountant.do("POST", h.of("payment-claims"), body).want(403)
	h.omana.do("POST", h.of("payment-claims"), with(body, object{"reference": " "})).want(422)
	h.omana.do("POST", h.of("payment-claims"), with(body, object{"method": "cash"})).want(422)
	h.omana.do("POST", h.of("payment-claims"), with(body, object{"paid_on": iso(h.today.AddDate(0, 0, 1))})).want(422)
	id := data[created](h.omana.do("POST", h.of("payment-claims"), body).want(201)).ID
	h.omana.do("POST", h.of("payment-claims"), body).want(422) // The same transfer twice.
	path := "/payment-claims/" + id.String()
	h.omana.upload("PUT", path+"/photo", "paid.pdf", []byte("%PDF-1.7 x")).want(422)
	h.omana.upload("PUT", path+"/photo", "paid.png", photo(t)).want(204)
	h.ned.do("GET", path, nil).want(404)
	h.ned.do("GET", path+"/photo", nil).want(404)
	h.work()
	h.accountant.do("GET", path+"/photo", nil).want(200)
	wantTitle(t, allTitles(h.env, h.accountantPerson), "says that it has paid")
	if h.bill(h.omana, bill).PaidMinor != 0 {
		t.Error("the report alone paid the bill")
	}

	h.omana.do("POST", path+"/confirm", object{"money_account_id": h.bank, "received_on": iso(h.today)}).want(403)
	confirm := func() response {
		return h.accountant.copy().do("POST", path+"/confirm", object{"money_account_id": h.bank, "received_on": iso(h.today), "amount_minor": 9000})
	}
	if got := atOnce(confirm, confirm); got[201] != 1 || got[409] != 1 {
		t.Errorf("confirming twice at once: %v", got)
	}
	if b := h.bill(h.omana, bill); b.PaidMinor != 9000 { // What arrived counts, not what was reported.
		t.Errorf("the bill after that: %+v", b)
	}

	other := data[created](h.omana.do("POST", h.of("payment-claims"), with(body, object{"reference": "2"})).want(201)).ID
	at := "/payment-claims/" + other.String()
	h.accountant.do("POST", at+"/decline", object{"reason": ""}).want(422)
	h.accountant.do("POST", at+"/decline", object{"reason": "Nothing arrived"}).want(204)
	h.omana.do("POST", at+"/withdraw", nil).wantCode(409, "INVALID_TRANSITION")
	h.work()
	wantTitle(t, allTitles(h.env, h.omanaPerson), "did not find your payment")
	third := data[created](h.omana.do("POST", h.of("payment-claims"), with(body, object{"reference": "2"})).want(201)).ID // After a refusal it can be reported again.
	h.omana.do("POST", "/payment-claims/"+third.String()+"/withdraw", nil).want(204)

	// A cheque that bounces can be reported again. The owner learns why, but not who works in the office.
	type outcome struct {
		Status    string
		DecidedBy *string    `json:"decided_by"`
		Reason    *string    `json:"reason"`
		PaymentID *uuid.UUID `json:"payment_id"`
	}
	confirmed := data[outcome](h.omana.do("GET", path, nil).want(200))
	if confirmed.DecidedBy != nil || confirmed.PaymentID == nil {
		t.Errorf("what the owner sees: %+v", confirmed)
	}
	if o := data[outcome](h.accountant.do("GET", path, nil).want(200)); o.DecidedBy == nil {
		t.Error("the office does not see who recorded it")
	}
	undo := data[created](h.accountant.do("POST", h.of("corrections"), object{"kind": "payment", "subject_id": confirmed.PaymentID, "reason": "Bounced"}).want(201)).ID
	h.treasurer.do("POST", "/corrections/"+undo.String()+"/approve", nil).want(204)
	if o := data[outcome](h.omana.do("GET", path, nil).want(200)); o.Status != "declined" || o.Reason == nil || *o.Reason != "Bounced" {
		t.Errorf("after the payment was undone: %+v", o)
	}
	again := data[created](h.omana.do("POST", h.of("payment-claims"), body).want(201)).ID
	h.omana.do("POST", "/payment-claims/"+again.String()+"/withdraw", nil).want(204)
	if n := len(ids(h.accountant.do("GET", h.of("payment-claims")+"?waiting=true", nil).want(200))); n != 0 {
		t.Errorf("%d reports still wait", n)
	}
}

func TestBillsByMeter(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.ned.do("GET", h.of("meters"), nil).want(403)
	h.president.do("POST", h.of("meters"), object{"name": "Water", "measure": "kL"}).want(403)
	meter := data[created](h.treasurer.do("POST", h.of("meters"), object{"name": "Water", "measure": "kL"}).want(201)).ID
	h.treasurer.do("POST", h.of("meters"), object{"name": "water", "measure": "kL"}).want(422)
	path := "/meters/" + meter.String() + "/readings"
	read := func(day time.Time, list ...object) response {
		return h.accountant.do("POST", path, object{"read_on": iso(day), "readings": list})
	}
	at := func(unit uuid.UUID, milli int, more ...object) object {
		return with(object{"unit_id": unit, "reading_milli": milli}, more...)
	}
	month := func(i int) time.Time { return h.start.AddDate(0, i, 0) }
	read(month(0), at(h.a1, 100_000), at(h.a2, 50_000)).want(204)
	h.charge("Water", 2500, object{"method": "by_meter", "meter_id": meter})
	h.accountant.do("POST", h.of("charges"), object{"name": "x", "account_id": h.account["4100"], "method": "by_meter", "amount_minor": 1, "first_month": iso(h.start)}).want(422)

	read(month(1), at(h.a1, 99_999)).want(422) // Less than before.
	read(month(0), at(h.a1, 110_000)).want(422)
	read(month(1), at(h.a1, 112_500), at(h.a1, 113_000)).want(422)
	read(h.today.AddDate(0, 0, 1), at(h.a1, 112_500)).want(422)
	read(month(1), at(h.a1, 112_500)).want(204)

	// 12.5 kL at 25.00 each. A-102 was not read, which the office learns.
	r := h.prepare(1)
	problems := data[struct {
		Problems []struct {
			UnitCode string `json:"unit_code"`
			Kind     string
		}
	}](h.accountant.do("GET", "/billing-runs/"+r.String(), nil).want(200)).Problems
	found := false
	for _, p := range problems {
		found = found || p.UnitCode == "A-102" && p.Kind == "no_reading"
	}
	if !found {
		t.Errorf("nobody learns of the missing reading: %+v", problems)
	}
	sent := h.billOf(h.send(r), h.a1)
	if b := h.bill(h.accountant, sent); b.TotalMinor != 31250 || !strings.Contains(b.Lines[0].Description, "12.5") {
		t.Errorf("the bill by meter: %+v", b)
	}

	// The next one counts from there, also over a change of the meter. A-102 pays for two months at once.
	read(month(2), at(h.a1, 113_500), at(h.a2, 56_000)).want(204)
	read(month(2), at(h.a1, 3_000)).want(422)
	read(month(2), at(h.a1, 0, object{"starts": true})).want(204)
	read(month(3), at(h.a1, 2_000)).want(204)
	r = h.prepare(3)
	if b := h.bill(h.accountant, h.billOf(r, h.a1)); b.TotalMinor != 7500 {
		t.Errorf("over a new meter: %+v", b)
	}
	if b := h.bill(h.accountant, h.billOf(r, h.a2)); b.TotalMinor != 15000 {
		t.Errorf("after a missed month: %+v", b)
	}

	type row struct {
		UnitCode  string     `json:"unit_code"`
		ReadingID *uuid.UUID `json:"reading_id"`
		CanRemove bool       `json:"can_remove"`
	}
	last := data[[]row](h.accountant.do("GET", path, nil).want(200))
	if last[0].CanRemove {
		t.Errorf("a reading that a bill uses can be removed: %+v", last)
	}
	h.accountant.do("DELETE", "/meter-readings/"+last[0].ReadingID.String(), nil).wantCode(409, "READING_USED")
	h.accountant.do("POST", run(r, "discard"), nil).want(204)
	h.accountant.do("DELETE", "/meter-readings/"+last[0].ReadingID.String(), nil).want(204)

	// What a cancelled bill charged is billed again by hand, so the next bill does not take it up too.
	r = h.prepare(3)
	before := h.bill(h.accountant, h.billOf(r, h.a1)).TotalMinor
	h.accountant.do("POST", run(r, "discard"), nil).want(204)
	cancel := data[created](h.accountant.do("POST", h.of("corrections"), object{"kind": "invoice", "subject_id": sent, "reason": "Wrong price"}).want(201)).ID
	h.treasurer.do("POST", "/corrections/"+cancel.String()+"/approve", nil).want(204)
	if after := h.bill(h.accountant, h.billOf(h.prepare(3), h.a1)).TotalMinor; after != before {
		t.Errorf("the next bill after one was cancelled: %d, before %d", after, before)
	}
}

func (h *till) settings(more object) object {
	h.t.Helper()
	now := data[object](h.treasurer.do("GET", h.of("bill-settings"), nil).want(200))
	delete(now, "has_logo")
	return with(now, more)
}

func TestHowBillsLook(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.charge("Maintenance", 10050)
	bill := h.billOf(h.send(h.prepare(0)), h.a1)
	set := func(more object) response { return h.treasurer.do("PUT", h.of("bill-settings"), h.settings(more)) }
	h.accountant.do("GET", h.of("bill-settings"), nil).want(403)
	set(object{"upi_id": "not an address", "upi_name": "Lake"}).want(422)
	set(object{"upi_id": "lake@bank&am=1", "upi_name": "Lake"}).want(422)
	set(object{"upi_id": "lake@bank"}).want(422)
	set(object{"colour": "red"}).want(422)
	set(object{"auto_bill_day": 31}).want(422)
	set(object{"move_in_minor": 5}).want(422)
	set(object{"upi_id": "lake@bank", "upi_name": "Lake Owners & Co", "colour": "#0F766E", "footer": "Thank you."}).want(204)
	h.treasurer.do("PUT", h.of("bill-settings"), object{"version": 1}).wantCode(409, "STALE_VERSION")
	h.treasurer.upload("PUT", h.of("logo"), "logo.png", photo(t)).want(204)
	h.work()
	h.omana.do("GET", h.of("logo"), nil).want(200)

	b := h.reduced(h.omana, bill)
	if b.UPI == nil {
		t.Fatal("the bill has no UPI")
	}
	link, err := url.Parse(b.UPI.Link)
	must(t, err)
	if q := link.Query(); link.Scheme != "upi" || link.Host != "pay" || q.Get("pa") != "lake@bank" || q.Get("pn") != "Lake Owners & Co" || q.Get("am") != "100.50" || q.Get("cu") != "INR" {
		t.Errorf("the link: %s", b.UPI.Link)
	}
	look := data[struct {
		Look struct {
			Colour, Footer string
			HasLogo        bool `json:"has_logo"`
		}
	}](h.omana.do("GET", "/invoices/"+bill.String(), nil).want(200)).Look
	if look.Colour != "#0f766e" || look.Footer != "Thank you." || !look.HasLogo {
		t.Errorf("the look: %+v", look)
	}
	// Everyone who decides about money learns of a new address.
	if inbox := string(h.president.do("GET", "/notifications", nil).want(200).body); !strings.Contains(inbox, "UPI address on the bills was changed") {
		t.Errorf("the president knows nothing: %s", inbox)
	}
	h.pay(h.a1, 10050, h.today)
	if h.reduced(h.omana, bill).UPI != nil {
		t.Error("a paid bill still asks for money")
	}
	h.treasurer.do("DELETE", h.of("logo"), nil).want(204)
	h.omana.do("GET", h.of("logo"), nil).want(404)
}

func TestAutomaticBills(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.charge("Maintenance", 10000)
	runs := func() int { return scalar[int](h.env, `SELECT count(*) FROM finance.billing_runs`) }
	h.sweep()
	if runs() != 0 {
		t.Fatal("bills were prepared, and nobody had asked for that")
	}
	h.treasurer.do("PUT", h.of("bill-settings"), h.settings(object{"auto_bill_day": 1})).want(204)
	// Set after its day, it starts next month.
	h.sweep()
	if want := map[bool]int{true: 1}[h.today.Day() == 1]; runs() != want {
		t.Errorf("%d runs on the %d.", runs(), h.today.Day())
	}
	h.exec(`UPDATE finance.books SET auto_billed_month = NULL WHERE id = $1`, h.book)
	h.sweep()
	h.sweep()
	if status := scalar[string](h.env, `SELECT string_agg(status || ' ' || month, ',') FROM finance.billing_runs`); status != "draft "+iso(firstOf(h.today)) {
		t.Errorf("the prepared bills: %s", status)
	}
	wantTitle(t, allTitles(h.env, h.accountantPerson), "are prepared. Check them")
	if n := len(ids(h.omana.do("GET", h.of("invoices"), nil).want(200))); n != 0 {
		t.Error("the owner sees a draft")
	}
	// The bills of a month that somebody prepared are left alone, and so is the day when nothing is to be paid.
	h.exec(`UPDATE finance.books SET auto_billed_month = NULL WHERE id = $1`, h.book)
	h.sweep()
	if runs() != 1 {
		t.Errorf("%d runs for one month", runs())
	}
}

func TestChargeForMoving(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	manager := h.signIn(h.societyPerson("mia", h.tenant, h.society, "society_admin"))
	mover := h.resident(h.tenant, h.society, "Mover", nil)
	moveIn := func(unit uuid.UUID, on time.Time) uuid.UUID {
		t.Helper()
		out := data[created](manager.do("POST", "/units/"+unit.String()+"/occupancies", object{
			"occupancy_type": "rented", "valid_from": iso(on), "valid_until": nil, "members": []object{{"resident_id": mover, "relationship": "primary"}},
		}).want(201)).ID
		h.work()
		return out
	}
	moveOut := func(id uuid.UUID, on time.Time) {
		t.Helper()
		manager.do("POST", "/occupancies/"+id.String()+"/end", object{"valid_until": iso(on)}).want(204)
		h.work()
	}
	titles := func() string {
		return scalar[string](h.env, `SELECT COALESCE(string_agg(r.title || ' ' || r.status || ' ' || i.total_minor, ', ' ORDER BY r.created_at), '') FROM finance.billing_runs r JOIN finance.invoices i ON i.run_id = r.id`)
	}
	moveOut(moveIn(h.a1, h.today.AddDate(0, 0, -20)), h.today.AddDate(0, 0, -10))
	if titles() != "" {
		t.Errorf("moving was charged without an amount: %s", titles())
	}
	h.treasurer.do("PUT", h.of("bill-settings"), h.settings(object{"move_in_minor": 50000, "move_out_minor": 30000, "move_account_id": h.account["1100"]})).want(422)
	h.treasurer.do("PUT", h.of("bill-settings"), h.settings(object{"move_in_minor": 50000, "move_out_minor": 30000, "move_account_id": h.account["4900"]})).want(204)
	moveIn(h.a2, h.today.AddDate(0, 0, -90)) // Long ago.
	if titles() != "" {
		t.Errorf("an old move was charged: %s", titles())
	}
	id := moveIn(h.a1, h.today.AddDate(0, 0, -5))
	moveOut(id, h.today)
	if got := titles(); got != "Moving in: A-101 draft 50000, Moving out: A-101 draft 30000" {
		t.Errorf("the charges for moving: %s", got)
	}
	wantTitle(t, allTitles(h.env, h.accountantPerson), "charge for the move of A-101")
}

type bankLine struct {
	ID          uuid.UUID
	AmountMinor int `json:"amount_minor"`
	Status      string
	Entries     []struct{ Number int }
	Suggestions []struct {
		Kind    string
		ID      uuid.UUID
		UnitID  *uuid.UUID `json:"unit_id"`
		Because []string
	}
}

func TestBankStatements(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.limit(100_000)
	h.charge("Maintenance", 10000)
	month := h.start.AddDate(0, 1, 0)
	r := h.send(h.prepare(1))
	h.pay(h.a1, 4000, month.AddDate(0, 0, 1), object{"reference": "OLD-778899"})
	h.accountant.do("POST", h.of("expenses"), object{"paid_on": iso(month), "payee": "City Bank", "description": "Fee", "account_id": h.account["5600"], "money_account_id": h.bank, "method": "other", "amount_minor": 1180}).want(201)
	claim := data[created](h.ned.do("POST", h.of("payment-claims"), object{"unit_id": h.a2, "method": "upi", "reference": "441722100", "paid_on": iso(h.today), "amount_minor": 10000}).want(201)).ID

	day := func(d int) string { return month.AddDate(0, 0, d).Format("02/01/2006") }
	file := []byte("City Bank Ltd,,,,,\nAccount,XXXX4321,,,,\n,,,,,\n" +
		"Txn Date,Narration,Chq./Ref.No.,Withdrawal Amt.,Deposit Amt.,Closing Balance\n" +
		"****,****,****,****,****,****\n" +
		day(0) + ",CHARGES GST,,11.80,,100.00\n" +
		day(2) + ",NEFT CR OMANA OLD778899,,,40.00,140.00\n" +
		day(3) + `,UPI/441722100/ned@bank,,,"1,00.00",240.00` + "\n" +
		day(4) + ",IMPS FOR A-101 AND A-102,,,60.50,300.50\n" +
		day(5) + ",INTEREST,,,3.25,303.75\n" +
		"Statement summary,,,,,\n")
	path := "/money-accounts/" + h.bank.String()
	h.president.upload("POST", path+"/bank-statements", "bank.csv", file).want(403)
	h.accountant.upload("POST", path+"/bank-statements", "bank.csv", []byte("Name,Phone\nx,y\n")).want(422)
	h.accountant.upload("POST", path+"/bank-statements", "bank.csv", []byte("Date,Narration,Debit,Credit\n"+day(1)+",x,abc,\n")).want(422)
	type readIn struct {
		ID           uuid.UUID
		Lines, Known int
	}
	in := data[readIn](h.accountant.upload("POST", path+"/bank-statements", "bank.csv", file).want(201))
	if in.Lines != 5 || in.Known != 0 {
		t.Fatalf("read: %+v", in)
	}
	h.accountant.upload("POST", path+"/bank-statements", "bank.csv", file).wantCode(409, "NOTHING_NEW")
	more := data[readIn](h.accountant.upload("POST", path+"/bank-statements", "bank.csv", []byte(strings.Replace(string(file), "Statement summary", day(6)+",LATER,,,1.00,1\nStatement summary", 1))).want(201))
	if more.Lines != 1 || more.Known != 5 {
		t.Errorf("the second file: %+v", more)
	}
	h.accountant.do("DELETE", "/bank-statements/"+more.ID.String(), nil).want(204)

	lines := func() map[int]bankLine {
		t.Helper()
		out := map[int]bankLine{}
		for _, l := range data[[]bankLine](h.accountant.do("GET", path+"/bank-lines", nil).want(200)) {
			out[l.AmountMinor] = l
		}
		return out
	}
	l := lines()
	do := func(id uuid.UUID, what string, body any) response {
		return h.accountant.do("POST", "/bank-lines/"+id.String()+"/"+what, body)
	}
	for amount, kind := range map[int]string{-1180: "entry", 4000: "entry", 10000: "claim", 6050: "bill"} {
		if s := l[amount].Suggestions; len(s) == 0 || s[0].Kind != kind {
			t.Fatalf("%d: %+v", amount, l[amount])
		}
	}
	if s := l[4000].Suggestions[0]; !strings.Contains(fmt.Sprint(s.Because), "reference") {
		t.Errorf("the reference was not found: %+v", s)
	}
	if n := len(l[325].Suggestions); n != 0 {
		t.Errorf("interest looks like something: %+v", l[325])
	}

	// Who reads balances but no bills does not learn who owes what.
	secretary := h.signIn(h.societyPerson("sara", h.tenant, h.society, "secretary"))
	for _, l := range data[[]bankLine](secretary.do("GET", path+"/bank-lines", nil).want(200)) {
		for _, s := range l.Suggestions {
			if s.Kind != "entry" {
				t.Errorf("the secretary sees %+v", s)
			}
		}
	}

	do(l[-1180].ID, "match", object{"journal_line_ids": []uuid.UUID{l[4000].Suggestions[0].ID}}).want(422)
	do(l[-1180].ID, "match", object{"journal_line_ids": []uuid.UUID{l[-1180].Suggestions[0].ID}}).want(204)
	do(l[-1180].ID, "match", object{"journal_line_ids": []uuid.UUID{l[-1180].Suggestions[0].ID}}).wantCode(409, "INVALID_TRANSITION")
	do(l[4000].ID, "match", object{"journal_line_ids": []uuid.UUID{l[4000].Suggestions[0].ID}}).want(204)

	do(l[10000].ID, "record", object{"method": "upi", "payments": []object{{"unit_id": h.a2, "amount_minor": 9999, "payment_claim_id": claim}}}).want(422)
	do(l[10000].ID, "record", object{"method": "upi", "payments": []object{{"unit_id": h.a2, "amount_minor": 10000, "payment_claim_id": claim}}}).want(204)
	if b := h.bill(h.ned, h.billOf(r, h.a2)); b.PaidMinor != 10000 {
		t.Errorf("Ned's bill: %+v", b)
	}
	do(l[6050].ID, "record", object{"method": "transfer", "payments": []object{{"unit_id": h.a1, "payer": "", "amount_minor": 6050}}}).want(422)
	do(l[6050].ID, "record", object{"method": "transfer", "payments": []object{{"unit_id": h.a1, "payer": "Omana", "amount_minor": 6000}, {"unit_id": h.a2, "payer": "Ned", "amount_minor": 50}}}).want(204)
	if b := h.bill(h.omana, h.billOf(r, h.a1)); b.PaidMinor != 10000 {
		t.Errorf("Omana's bill: %+v", b)
	}
	// Without a number, the same words can come back each month.
	for d := 7; d < 9; d++ {
		h.accountant.upload("POST", path+"/bank-statements", "bank.csv", []byte("Date,Narration,Debit,Credit\n"+day(d)+",UPI RAMESH RAO,,"+strconv.Itoa(d)+".00\n")).want(201)
		do(lines()[d*100].ID, "record", object{"method": "upi", "payments": []object{{"unit_id": h.a1, "payer": "Omana", "amount_minor": d * 100}}}).want(204)
	}
	do(l[325].ID, "set-aside", object{"reason": ""}).want(422)
	do(l[325].ID, "set-aside", object{"reason": "Interest, entered by hand"}).want(204)
	h.accountant.do("DELETE", "/bank-statements/"+in.ID.String(), nil).wantCode(409, "STATEMENT_USED")
	do(l[325].ID, "reopen", nil).want(204)
	do(l[325].ID, "reopen", nil).wantCode(409, "INVALID_TRANSITION")
	do(l[-1180].ID, "record", object{"method": "upi", "payments": []object{}}).wantCode(409, "INVALID_TRANSITION")

	// What was matched counts as found when the month is compared with the bank.
	compare := data[created](h.accountant.do("POST", path+"/reconciliations", object{"ends_on": iso(month.AddDate(0, 1, -1)), "closing_minor": 20370}).want(201)).ID
	if got := data[struct {
		DifferenceMinor int `json:"difference_minor"`
	}](h.accountant.do("GET", "/reconciliations/"+compare.String(), nil).want(200)); got.DifferenceMinor != 0 {
		t.Errorf("the comparison differs by %d", got.DifferenceMinor)
	}
	h.accountant.do("POST", "/reconciliations/"+compare.String()+"/finish", nil).want(204)
	do(l[4000].ID, "reopen", nil).wantCode(409, "COMPARED")
}

func TestTaxAndTally(t *testing.T) {
	t.Parallel()
	h := newMarket(t)
	tax := func(name, kind string, rate int, account string) uuid.UUID {
		t.Helper()
		return data[created](h.accountant.do("POST", h.of("taxes"), object{"name": name, "kind": kind, "rate_basis_points": rate, "account_id": h.account[account], "basis": "The adviser"}).want(201)).ID
	}
	added, withheld := tax("Tax on services", "added", 1800, "2200"), tax("Tax withheld", "withheld", 1000, "2200")
	h.accountant.do("POST", h.of("charges"), object{"name": "x", "account_id": h.account["4100"], "method": "per_unit", "amount_minor": 1, "first_month": iso(h.start), "tax_ids": []uuid.UUID{withheld}}).want(422)
	h.charge("Maintenance", 10000, object{"tax_ids": []uuid.UUID{added}})
	h.send(h.prepare(6))

	bill := data[created](h.accountant.do("POST", h.of("vendor-bills"), object{
		"vendor_id": h.pumps, "vendor_number": "7", "description": "Repair", "billed_on": iso(h.today), "due_on": iso(h.today), "total_minor": 20000, "account_id": h.account["5300"],
	}).want(201)).ID
	h.accountant.upload("POST", at("vendor-bills", bill, "file"), "bill.pdf", []byte("%PDF-1.7 x")).want(204)
	h.treasurer.do("POST", at("vendor-bills", bill, "approve"), object{}).want(204)
	pay := func(more object) response {
		return h.accountant.do("POST", at("vendor-bills", bill, "payments"), with(object{"paid_on": iso(h.today), "amount_minor": 20000, "method": "cheque", "reference": "T1", "money_account_id": h.bankOf()}, more))
	}
	before := h.on("2200")
	pay(object{"withheld_minor": 2000}).want(422)
	pay(object{"withheld_minor": 2000, "withheld_tax_id": added}).want(422)
	pay(object{"withheld_minor": 20000, "withheld_tax_id": withheld}).want(422)
	pay(object{"withheld_minor": 2000, "withheld_tax_id": withheld}).want(201)
	if h.on("2200") != before-2000 || h.on("2250") != 0 {
		t.Errorf("withheld: the tax account went from %d to %d, and %d is still owed", before, h.on("2200"), h.on("2250"))
	}

	show := func(name string) reportView {
		t.Helper()
		return data[reportView](h.accountant.do("GET", h.in("reports/"+name+"?from="+iso(firstOf(h.today))+"&until="+iso(h.today)), nil).want(200))
	}
	if got := show("tax_on_bills"); len(got.Rows) != 1 || got.Rows[0][3] != 3600.0 || got.Rows[0][5] != 3600.0 {
		t.Errorf("tax on bills: %+v", got)
	}
	if got := show("withheld_tax"); len(got.Rows) != 1 || got.Rows[0][5] != 20000.0 || got.Rows[0][6] != 2000.0 {
		t.Errorf("tax withheld: %+v", got)
	}

	at := h.of("tally") + "?from=" + iso(firstOf(h.today)) + "&until=" + iso(h.today)
	h.omana.do("GET", at, nil).want(403)
	var tally struct {
		Messages []struct {
			Ledger struct {
				Name string `xml:"NAME,attr"`
			} `xml:"LEDGER"`
			Voucher struct {
				Type  string `xml:"VCHTYPE,attr"`
				Lines []struct {
					Amount string `xml:"AMOUNT"`
				} `xml:"ALLLEDGERENTRIES.LIST"`
			} `xml:"VOUCHER"`
		} `xml:"BODY>IMPORTDATA>REQUESTDATA>TALLYMESSAGE"`
	}
	must(t, xml.Unmarshal(h.accountant.do("GET", at, nil).want(200).body, &tally))
	kinds := map[string]int{}
	for _, m := range tally.Messages {
		kinds[m.Voucher.Type]++
		sum := 0.0
		for _, l := range m.Voucher.Lines {
			var n float64
			_, err := fmt.Sscan(l.Amount, &n)
			must(t, err)
			sum += n
		}
		if sum > 0.001 || sum < -0.001 {
			t.Errorf("a voucher does not balance: %+v", m)
		}
	}
	if want := scalar[int](h.env, `SELECT count(*) FROM finance.journals WHERE status = 'posted' AND posted_on >= $1`, firstOf(h.today)); kinds["Journal"]+kinds["Payment"]+kinds["Receipt"] != want || kinds["Payment"] != 1 || kinds[""] == 0 {
		t.Errorf("the file holds %v for %d entries", kinds, want)
	}
}
