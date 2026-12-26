package tests

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// market is a society with open books and everyone who takes part in buying: Bina buys, Tara and Theo are
// treasurers, Priya is the president, Anil keeps the books, and Mohan runs the maintenance.
type market struct {
	*till
	buyer, mohan, theo       *client
	buyerPerson, mohanPerson person
	pumps                    uuid.UUID // An approved vendor.
}

func newMarket(t *testing.T) *market {
	t.Helper()
	h := &market{till: newTill(t)}
	h.buyerPerson = h.societyPerson("bina", h.tenant, h.society, "purchasing_manager")
	h.mohanPerson = h.societyPerson("mohan", h.tenant, h.society, "maintenance_manager")
	h.buyer, h.mohan = h.signIn(h.buyerPerson), h.signIn(h.mohanPerson)
	h.theo = h.signIn(h.societyPerson("theo", h.tenant, h.society, "treasurer"))
	h.pumps = h.vendor("Lake Pumps")
	return h
}

func at(kind string, id uuid.UUID, rest string) string {
	return strings.TrimSuffix("/"+kind+"/"+id.String()+"/"+rest, "/")
}

func (h *market) vendor(name string) uuid.UUID {
	h.t.Helper()
	id := data[created](h.buyer.do("POST", h.of("vendors"), object{"name": name, "supplies": "Pumps"}).want(201)).ID
	h.treasurer.do("POST", at("vendors", id, "approve"), nil).want(204)
	return id
}

// login gives a vendor somebody who can sign in.
func (h *market) login(vendor uuid.UUID, name string) (*client, person) {
	h.t.Helper()
	contact := data[created](h.buyer.do("POST", at("vendors", vendor, "contacts"), object{"name": name, "email": name + "@example.com"}).want(201)).ID
	h.buyer.do("POST", at("vendor-contacts", contact, "invite"), nil).want(204)
	h.exec(`UPDATE identity.users SET status = 'active' WHERE primary_email = $1`, name+"@example.com")
	id := scalar[uuid.UUID](h.env, `SELECT id FROM identity.users WHERE primary_email = $1`, name+"@example.com")
	h.exec(`INSERT INTO identity.credentials (user_id, credential_type, password_hash) VALUES ($1, 'password', $2)
		ON CONFLICT DO NOTHING`, id, hashed)
	p := person{ID: id, Email: name + "@example.com"}
	return h.signIn(p), p
}

// request asks for two seals and a pump, and is taken on.
func (h *market) request(by *client, more ...object) uuid.UUID {
	h.t.Helper()
	id := data[created](by.do("POST", h.of("purchase-requisitions"), with(object{
		"title": "New pump", "reason": "The old one leaks.", "account_id": h.account["5300"], "items": []object{
			{"description": "Seal", "unit": "pieces", "quantity": 2, "estimate_minor": 20_000},
			{"description": "Pump", "unit": "pieces", "quantity": 1, "estimate_minor": 500_000},
		},
	}, more...)).want(201)).ID
	h.buyer.do("POST", at("purchase-requisitions", id, "approve"), nil).want(204)
	return id
}

type requisitionView struct {
	Status     string
	Items      []struct{ ID uuid.UUID }
	Quotations *struct {
		ID      uuid.UUID
		Opened  bool
		Vendors []struct {
			VendorID  uuid.UUID `json:"vendor_id"`
			Quoted    bool
			Quotation *struct {
				ID         uuid.UUID
				TotalMinor int `json:"total_minor"`
			}
		}
	}
	Budget *struct {
		OverMinor     int `json:"over_minor"`
		PromisedMinor int `json:"promised_minor"`
	}
}

func (h *market) requisition(c *client, id uuid.UUID) requisitionView {
	h.t.Helper()
	return data[requisitionView](c.do("GET", at("purchase-requisitions", id, ""), nil).want(200))
}

// prices are for the things that request asks for.
func (h *market) prices(request uuid.UUID, seal, pump int) []object {
	h.t.Helper()
	items := h.requisition(h.buyer, request).Items
	return []object{{"requisition_item_id": items[0].ID, "unit_price_minor": seal}, {"requisition_item_id": items[1].ID, "unit_price_minor": pump}}
}

func (h *market) newOrder(request uuid.UUID, pump int, more ...object) object {
	h.t.Helper()
	return with(object{
		"vendor_id": h.pumps, "account_id": h.account["5300"], "deliver_by": iso(h.today.AddDate(0, 0, 7)), "items": h.prices(request, 0, pump), "other_minor": 0,
	}, more...)
}

func (h *market) order(request uuid.UUID, pump int, more ...object) uuid.UUID {
	h.t.Helper()
	return data[created](h.buyer.do("POST", at("purchase-requisitions", request, "orders"), h.newOrder(request, pump, more...)).want(201)).ID
}

type orderView struct {
	Status     string
	TotalMinor int `json:"total_minor"`
	Items      []struct {
		ID       uuid.UUID
		Quantity float64
		Received float64
	}
	Approval struct {
		Needed    int
		CanDecide bool `json:"can_decide"`
	}
	Budget *struct {
		OverMinor int `json:"over_minor"`
	}
}

func (h *market) show(c *client, id uuid.UUID) orderView {
	h.t.Helper()
	return data[orderView](c.do("GET", at("purchase-orders", id, ""), nil).want(200))
}

func (h *market) resolution() uuid.UUID {
	h.t.Helper()
	return scalar[uuid.UUID](h.env, `INSERT INTO organization.resolutions (tenant_id, society_id, number, title, body, status, approved_at, created_by)
		VALUES ($1, $2, 1, 'New pumps', 'We buy new pumps.', 'approved', now(), $3) RETURNING id`, h.tenant, h.society, h.accountantPerson.ID)
}

// TestApprovalsRespectTheLimits is the acceptance criterion: how many people approve depends on the amount.
func TestApprovalsRespectTheLimits(t *testing.T) {
	t.Parallel()
	h := newMarket(t)
	step := func(c *client, id uuid.UUID) response { return c.do("POST", at("purchase-orders", id, "approve"), nil) }

	// Up to the first limit one person is enough, and it cannot be whoever prepared the order.
	small := h.order(h.request(h.mohan), 1_000_000)
	step(h.buyer, small).want(403)
	step(h.president, small).want(403)
	step(h.mohan, small).want(403)
	step(h.treasurer, small).want(204)
	if got := h.show(h.buyer, small); got.Status != "approved" || got.Approval.Needed != 1 {
		t.Fatalf("one approval was not enough: %+v", got)
	}
	step(h.theo, small).wantCode(409, "NOT_WAITING")

	// One more, and a second person has to agree, after the first.
	middle := h.order(h.request(h.mohan), 1_000_001)
	step(h.president, middle).want(403)
	step(h.treasurer, middle).want(204)
	if got := h.show(h.president, middle); got.Status != "waiting" || got.Approval.Needed != 2 || !got.Approval.CanDecide {
		t.Fatalf("after the first of two approvals: %+v", got)
	}
	step(h.theo, middle).want(403)
	step(h.president, middle).want(204)
	if got := h.show(h.buyer, middle); got.Status != "approved" {
		t.Fatalf("two approvals were not enough: %+v", got)
	}

	// Above the second limit it takes a resolution that was passed.
	big := h.request(h.mohan)
	few := object{"few_quotations_reason": "Nobody else makes them."}
	orders := at("purchase-requisitions", big, "orders")
	h.buyer.do("POST", orders, h.newOrder(big, 10_000_001, few)).want(422)
	draft := scalar[uuid.UUID](h.env, `INSERT INTO organization.resolutions (tenant_id, society_id, title, body, created_by) VALUES ($1, $2, 'x', 'x', $3) RETURNING id`,
		h.tenant, h.society, h.accountantPerson.ID)
	h.buyer.do("POST", orders, h.newOrder(big, 10_000_001, few, object{"resolution_id": draft})).want(422)
	passed := h.order(big, 10_000_001, few, object{"resolution_id": h.resolution()})
	step(h.treasurer, passed).want(204)
	step(h.president, passed).want(204)

	// A society can set other limits. What was asked for before keeps the old ones.
	before := h.order(h.request(h.mohan), 900_000)
	rules := object{"one_approval_minor": 100, "two_approvals_minor": 100_000_000, "quotations_above_minor": 100_000_000, "quotations_needed": 2, "version": 0}
	h.buyer.do("PUT", h.of("purchasing-rules"), rules).want(403)
	admin := h.signIn(h.societyPerson("sam", h.tenant, h.society, "society_admin"))
	admin.do("PUT", h.of("purchasing-rules"), rules).want(204)
	admin.do("PUT", h.of("purchasing-rules"), rules).want(409)
	after := h.order(h.request(h.mohan), 900_000)
	step(h.treasurer, before).want(204)
	step(h.treasurer, after).want(204)
	if one, two := h.show(h.buyer, before), h.show(h.buyer, after); one.Status != "approved" || two.Status != "waiting" {
		t.Errorf("the limits changed the wrong order: %+v %+v", one, two)
	}
}

// TestNobodyApprovesForThemselves gives people every role there is, so that only their part in the purchase
// stands in the way.
func TestNobodyApprovesForThemselves(t *testing.T) {
	t.Parallel()
	h := newMarket(t)
	all := func(name string) (person, *client) {
		p := h.societyPerson(name, h.tenant, h.society, "purchasing_manager", "treasurer", "president", "society_admin")
		return p, h.signIn(p)
	}
	_, ada := all("ada")
	_, ben := all("ben")
	_, cyd := all("cyd")

	vendor := data[created](ada.do("POST", h.of("vendors"), object{"name": "Ada's cousin", "supplies": "Everything"}).want(201)).ID
	ada.do("POST", at("vendors", vendor, "approve"), nil).wantCode(403, "SELF_APPROVAL")
	ben.do("POST", at("vendors", vendor, "approve"), nil).want(204)

	request := data[created](ada.do("POST", h.of("purchase-requisitions"), object{
		"title": "Lamps", "reason": "It is dark.", "items": []object{{"description": "Lamp", "unit": "pieces", "quantity": 1, "estimate_minor": 5_000_000}},
	}).want(201)).ID
	ada.do("POST", at("purchase-requisitions", request, "approve"), nil).wantCode(403, "SELF_APPROVAL")
	ben.do("POST", at("purchase-requisitions", request, "approve"), nil).want(204)
	item := h.requisition(ben, request).Items[0].ID
	order := data[created](ben.do("POST", at("purchase-requisitions", request, "orders"), object{
		"vendor_id": h.pumps, "account_id": h.account["5300"], "deliver_by": iso(h.today), "few_quotations_reason": "Urgent",
		"items": []object{{"requisition_item_id": item, "unit_price_minor": 5_000_000}},
	}).want(201)).ID
	step := func(c *client) response { return c.do("POST", at("purchase-orders", order, "approve"), nil) }
	step(ada).wantCode(403, "SELF_APPROVAL") // Asked for it.
	step(ben).wantCode(403, "SELF_APPROVAL") // Prepared it.
	step(cyd).want(204)
	step(cyd).wantCode(403, "SELF_APPROVAL") // Took the first step.
	step(ada).wantCode(403, "SELF_APPROVAL")
	step(h.president).want(204)

	bill := data[created](ben.do("POST", h.of("vendor-bills"), object{
		"vendor_id": h.pumps, "order_id": order, "vendor_number": "7", "description": "Lamp", "billed_on": iso(h.today), "due_on": iso(h.today), "total_minor": 100,
	}).want(201)).ID
	ben.do("POST", at("vendor-bills", bill, "approve"), object{}).wantCode(403, "SELF_APPROVAL")
}

func (h *market) ask(request uuid.UUID, vendors ...uuid.UUID) uuid.UUID {
	h.t.Helper()
	return data[created](h.buyer.do("POST", at("purchase-requisitions", request, "quotation-requests"), object{
		"closes_at": time.Now().Add(48 * time.Hour), "vendor_ids": vendors,
	}).want(201)).ID
}

func (h *market) invitation(asked, vendor uuid.UUID) uuid.UUID {
	h.t.Helper()
	return scalar[uuid.UUID](h.env, `SELECT id FROM procurement.quotation_invitations WHERE request_id = $1 AND vendor_id = $2`, asked, vendor)
}

// TestQuotationsStaySealed follows a request for quotations: nobody here sees a price until the time is over.
func TestQuotationsStaySealed(t *testing.T) {
	t.Parallel()
	h := newMarket(t)
	other, third := h.vendor("Second Pumps"), h.vendor("Third Pumps")
	vik, vikPerson := h.login(h.pumps, "vik")
	wes, _ := h.login(other, "wes")
	request := h.request(h.mohan)
	asked := h.ask(request, h.pumps, other)
	wantTitle(t, func() []string { h.work(); return allTitles(h.env, vikPerson) }(), "New pump")

	mine, theirs := h.invitation(asked, h.pumps), h.invitation(asked, other)
	quote := func(pump int) object { return object{"items": h.prices(request, 1_000, pump), "other_minor": 500} }
	path := func(id uuid.UUID) string { return "/vendor-portal/quotation-requests/" + id.String() }
	vik.do("GET", path(theirs), nil).want(404)
	vik.do("PUT", path(theirs)+"/quotation", quote(1)).want(404)
	vik.do("PUT", path(mine)+"/quotation", quote(3_000_000)).want(200)
	vik.do("PUT", path(mine)+"/quotation", quote(2_900_000)).want(200) // Changed their mind.
	wes.do("PUT", path(theirs)+"/quotation", quote(2_800_000)).want(200)
	if body := string(vik.do("GET", path(mine), nil).want(200).body); strings.Contains(body, "estimate") || strings.Contains(body, "Second Pumps") {
		t.Errorf("the vendor sees too much: %s", body)
	}

	sealed := h.buyer.do("GET", at("purchase-requisitions", request, ""), nil).want(200)
	for _, secret := range []string{"2900000", "2902500", "2800000", "2802500"} {
		if strings.Contains(string(sealed.body), secret) {
			t.Fatalf("a price shows before the time is over: %s", sealed.body)
		}
	}
	if got := data[requisitionView](sealed).Quotations; got.Opened || !got.Vendors[0].Quoted || got.Vendors[0].Quotation != nil {
		t.Errorf("before the end: %+v", got)
	}
	h.buyer.do("POST", at("purchase-requisitions", request, "orders"), h.newOrder(request, 1)).wantCode(409, "QUOTATIONS_OPEN")
	// A price that came on paper can be entered, but not in place of one that a vendor sent.
	h.buyer.do("POST", at("quotation-requests", asked, "quotations"), with(quote(1), object{"vendor_id": h.pumps})).want(409)
	h.buyer.do("POST", at("quotation-requests", asked, "invitations"), object{"vendor_ids": []uuid.UUID{third}}).want(204)
	h.buyer.do("POST", at("quotation-requests", asked, "quotations"), with(quote(3_100_000), object{"vendor_id": third})).want(201)

	h.buyer.do("POST", at("quotation-requests", asked, "close"), nil).want(204)
	vik.do("PUT", path(mine)+"/quotation", quote(1)).want(409)
	got := h.requisition(h.buyer, request).Quotations
	total := map[uuid.UUID]int{}
	for _, v := range got.Vendors {
		total[v.VendorID] = v.Quotation.TotalMinor
	}
	if !got.Opened || total[h.pumps] != 2_902_500 || total[other] != 2_802_500 || total[third] != 3_102_500 {
		t.Errorf("after the end: %+v", total)
	}
	// Whoever asked for the pump does not see what vendors want for it.
	if q := h.requisition(h.mohan, request).Quotations; q != nil {
		t.Errorf("Mohan sees the quotations: %+v", q)
	}

	// The order takes the price from the quotation, whatever the form says, and a dearer one needs a reason.
	h.buyer.do("POST", at("purchase-requisitions", request, "orders"), h.newOrder(request, 1)).want(422)
	order := h.order(request, 1, object{"choice_reason": "They bring it tomorrow."})
	if o := h.show(h.buyer, order); o.TotalMinor != 2_902_500 {
		t.Errorf("the order is for %d", o.TotalMinor)
	}
	// Placing it tells the vendor, and no one but them.
	h.treasurer.do("POST", at("purchase-orders", order, "approve"), nil).want(204)
	vik.do("GET", "/vendor-portal/orders/"+order.String(), nil).want(404)
	h.president.do("POST", at("purchase-orders", order, "approve"), nil).want(204)
	vik.do("GET", "/vendor-portal/orders/"+order.String(), nil).want(200)
	wes.do("GET", "/vendor-portal/orders/"+order.String(), nil).want(404)
	vik.do("POST", "/vendor-portal/orders/"+order.String()+"/confirm", nil).want(204)
	vik.do("POST", "/vendor-portal/orders/"+order.String()+"/confirm", nil).want(409)
}

func TestTooFewQuotationsNeedAReason(t *testing.T) {
	t.Parallel()
	h := newMarket(t)
	request := h.request(h.mohan)
	path := at("purchase-requisitions", request, "orders")
	if got := string(h.buyer.do("POST", path, h.newOrder(request, 2_500_001)).want(422).body); !strings.Contains(got, "few_quotations_reason") {
		t.Errorf("no word about quotations: %s", got)
	}
	h.buyer.do("POST", path, h.newOrder(request, 2_500_000)).want(201)
	// One order at a time for a request.
	h.buyer.do("POST", path, h.newOrder(request, 100)).want(409)

	// When the time runs out by itself, the buyers hear of it.
	second := h.request(h.mohan)
	asked := h.ask(second, h.pumps)
	h.exec(`UPDATE procurement.quotation_requests SET closes_at = now() WHERE id = $1`, asked)
	h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE aggregate_id = $1`, asked)
	h.work()
	wantTitle(t, allTitles(h.env, h.buyerPerson), "You can compare the quotations now")
}

// TestVendorsSeeOnlyThemselves is the acceptance criterion about the isolation of vendors.
func TestVendorsSeeOnlyThemselves(t *testing.T) {
	t.Parallel()
	h := newMarket(t)
	other := h.vendor("Second Pumps")
	vik, vikPerson := h.login(h.pumps, "vik")
	wes, _ := h.login(other, "wes")

	order := h.order(h.request(h.mohan), 500_000)
	h.treasurer.do("POST", at("purchase-orders", order, "approve"), nil).want(204)
	contract := h.contract(object{"value_minor": 500_000})
	h.treasurer.do("POST", at("vendor-contracts", contract, "approve"), nil).want(204)
	paper := data[created](vik.do("POST", "/vendor-portal/vendors/"+h.pumps.String()+"/documents", object{"kind": "licence", "title": "Licence"}).want(201)).ID
	vik.upload("POST", "/vendor-portal/documents/"+paper.String()+"/file", "licence.pdf", []byte("%PDF-1.7 x")).want(204)
	bank := data[created](vik.do("POST", "/vendor-portal/vendors/"+h.pumps.String()+"/bank-details", cityBank).want(201)).ID
	bill := object{"vendor_id": h.pumps, "order_id": order, "vendor_number": "A-1", "description": "Pump", "billed_on": iso(h.today), "due_on": iso(h.today), "total_minor": 500_000}
	sent := data[created](vik.do("POST", "/vendor-portal/vendors/"+h.pumps.String()+"/bills", bill).want(201)).ID

	for _, c := range []*client{wes, h.omana} {
		want := 404
		if c == h.omana {
			want = 403 // An owner has nothing to do with this at all.
		}
		for _, path := range []string{"vendors/" + h.pumps.String(), "documents/" + paper.String() + "/file", "orders/" + order.String(), "contracts/" + contract.String() + "/file", "bills/" + sent.String() + "/file"} {
			c.do("GET", "/vendor-portal/"+path, nil).want(want)
		}
		c.do("POST", "/vendor-portal/vendors/"+h.pumps.String()+"/bank-details", cityBank).want(want)
		c.do("POST", "/vendor-portal/vendors/"+h.pumps.String()+"/bills", bill).want(want)
		c.do("POST", "/vendor-portal/orders/"+order.String()+"/confirm", nil).want(want)
		c.upload("POST", "/vendor-portal/bank-details/"+bank.String()+"/proof", "x.pdf", []byte("%PDF-1.7 x")).want(want)
	}
	wes.do("POST", "/vendor-portal/vendors/"+other.String()+"/bills", with(bill, object{"vendor_id": other})).want(422) // For an order of somebody else.

	// What the staff use is closed to vendors, even about themselves.
	for _, path := range []string{at("vendors", h.pumps, ""), h.of("vendors"), h.of("purchase-orders"), at("purchase-orders", order, ""), h.of("vendor-bills"), h.of("entries"), h.in("purchasing"), h.in("residents"), h.in("units")} {
		if got := vik.do("GET", path, nil); got.status != 403 && got.status != 404 {
			t.Errorf("%s: a vendor got %d", path, got.status)
		}
	}
	list := data[[]struct{ ID uuid.UUID }](vik.do("GET", "/vendor-portal", nil).want(200))
	if len(list) != 1 || list[0].ID != h.pumps {
		t.Errorf("Vik works for %v", list)
	}

	// Blocking a vendor or removing the contact ends all of it at once.
	page := "/vendor-portal/vendors/" + h.pumps.String()
	vik.do("GET", page, nil).want(200)
	h.buyer.do("POST", at("vendors", h.pumps, "block"), object{"reason": "They never came."}).want(204)
	if got := vik.do("GET", page, nil); got.status == 200 {
		t.Error("a blocked vendor still gets in")
	}
	h.buyer.do("POST", at("vendors", h.pumps, "unblock"), nil).want(403)
	h.treasurer.do("POST", at("vendors", h.pumps, "unblock"), nil).want(204)
	vik.do("GET", page, nil).want(200)
	contact := scalar[uuid.UUID](h.env, `SELECT id FROM procurement.vendor_contacts WHERE user_id = $1`, vikPerson.ID)
	h.buyer.do("DELETE", at("vendor-contacts", contact, ""), nil).want(204)
	if got := vik.do("GET", page, nil); got.status == 200 {
		t.Error("a removed contact still sees the vendor")
	}
}

var cityBank = object{"holder": "Lake Pumps", "bank_name": "City Bank", "bank_code": "CITY0001", "account_number": "1234 5678 9012"}

func (h *market) contract(more ...object) uuid.UUID {
	h.t.Helper()
	return data[created](h.buyer.do("POST", h.of("vendor-contracts"), with(object{
		"vendor_id": h.pumps, "title": "Pump service", "starts_on": iso(h.today), "ends_on": iso(h.today.AddDate(1, 0, -1)), "value_minor": 900_000,
		"account_id": h.account["5300"], "reminder_days": 60,
	}, more...)).want(201)).ID
}

func (h *market) bank(vendor uuid.UUID) uuid.UUID {
	h.t.Helper()
	return data[created](h.buyer.do("POST", at("vendors", vendor, "bank-details"), cityBank).want(201)).ID
}

func TestBankDetailsNeedASecondPerson(t *testing.T) {
	t.Parallel()
	h := newMarket(t)
	_, vik := h.login(h.pumps, "vik")
	id := h.bank(h.pumps)
	approve := at("vendor-bank-details", id, "approve")
	number := object{"account_number": "123456789012"}
	h.buyer.do("POST", at("vendors", h.pumps, "bank-details"), cityBank).wantCode(409, "BANK_DETAILS_WAITING")
	h.buyer.do("POST", approve, number).want(403)
	h.treasurer.do("POST", approve, number).wantCode(409, "NO_PROOF")
	h.buyer.upload("POST", at("vendor-bank-details", id, "proof"), "cheque.pdf", []byte("%PDF-1.7 x")).want(204)
	h.buyer.do("GET", at("vendor-bank-details", id, "proof"), nil).want(403)
	h.work() // The check for viruses.
	h.treasurer.do("GET", at("vendor-bank-details", id, "proof"), nil).want(200)
	h.treasurer.do("POST", approve, object{"account_number": "123456789013"}).want(422)
	h.treasurer.do("POST", approve, number).want(204)
	h.work()
	wantTitle(t, allTitles(h.env, vik), "New bank details were entered for you")
	wantTitle(t, allTitles(h.env, vik), "account ending in 9012")

	// Nobody can read the number back: not here, not in the trail, not in the database.
	body := string(h.treasurer.do("GET", at("vendors", h.pumps, ""), nil).want(200).body)
	if !strings.Contains(body, `"ending":"9012"`) || strings.Contains(body, "56789012") {
		t.Errorf("the vendor shows %s", body)
	}
	for _, table := range []string{"audit.audit_events", "integrations.outbox_events", "procurement.vendor_bank_details", "organization.approval_requests"} {
		if n := scalar[int](h.env, `SELECT count(*) FROM `+table+` x WHERE x::text LIKE '%56789012%'`); n != 0 {
			t.Errorf("%s holds the account number", table)
		}
	}
	if strings.Contains(h.log.String(), "56789012") {
		t.Error("the log holds the account number")
	}
}

type vendorBill struct {
	Status        string
	OpenMinor     int  `json:"open_minor"`
	PaidMinor     int  `json:"paid_minor"`
	MismatchMinor int  `json:"mismatch_minor"`
	HasFile       bool `json:"has_file"`
	Payments      []struct{ ID uuid.UUID }
}

func (h *market) balance(code string) int {
	h.t.Helper()
	return scalar[int](h.env, `SELECT COALESCE(sum(change_minor), 0) FROM finance.ledger WHERE account_id = $1`, h.account[code])
}

// TestFromDeliveryToPayment follows a purchase of things for the store to the end, and back.
func TestFromDeliveryToPayment(t *testing.T) {
	t.Parallel()
	h := newMarket(t)
	part := data[created](h.mohan.do("POST", h.in("spare-parts"), object{"name": "Seal", "unit": "pieces", "minimum": 5}).want(201)).ID
	request := h.request(h.mohan, object{"items": []object{
		{"description": "Seal", "unit": "pieces", "quantity": 10, "estimate_minor": 20_000, "part_id": part},
		{"description": "Pump", "unit": "pieces", "quantity": 1, "estimate_minor": 500_000},
	}})
	order := data[created](h.buyer.do("POST", at("purchase-requisitions", request, "orders"), with(h.newOrder(request, 0), object{"items": h.prices(request, 1_000, 500_000), "other_minor": 5_000})).want(201)).ID
	receipts := at("purchase-orders", order, "receipts")
	items := h.show(h.buyer, order).Items
	arrived := func(seals float64) object {
		return object{"received_on": iso(h.today), "items": []object{{"order_item_id": items[0].ID, "quantity": seals}}}
	}
	h.buyer.do("POST", receipts, arrived(4)).want(409) // Not approved yet.
	h.treasurer.do("POST", at("purchase-orders", order, "approve"), nil).want(204)
	// Whoever asked for it can receive it.
	h.mohan.do("POST", receipts, arrived(4)).want(201)
	h.mohan.do("POST", receipts, arrived(7)).want(422) // More than ordered.
	h.omana.do("POST", receipts, arrived(1)).want(403)
	if n := scalar[float64](h.env, `SELECT on_hand::float8 FROM maintenance.spare_parts WHERE id = $1`, part); n != 4 {
		t.Errorf("the store has %v seals", n)
	}

	bill := func(number string, minor int, more ...object) object {
		return with(object{"vendor_id": h.pumps, "order_id": order, "vendor_number": number, "description": "Pump and seals", "billed_on": iso(h.today), "due_on": iso(h.today.AddDate(0, 0, 14)), "total_minor": minor}, more...)
	}
	h.accountant.do("POST", h.of("vendor-bills"), bill("1", 515_001)).want(422) // More than was ordered.
	id := data[created](h.accountant.do("POST", h.of("vendor-bills"), bill("1", 515_000)).want(201)).ID
	h.accountant.do("POST", h.of("vendor-bills"), bill("1", 0)).want(422)
	h.accountant.do("POST", h.of("vendor-bills"), bill("2", 1)).want(422) // With the first it is more than was ordered.
	approve := at("vendor-bills", id, "approve")
	h.accountant.do("POST", approve, object{}).want(403)
	h.treasurer.do("POST", approve, object{}).wantCode(409, "NO_FILE")
	h.accountant.upload("POST", at("vendor-bills", id, "file"), "bill.pdf", []byte("%PDF-1.7 x")).want(204)
	// Only four seals have come, so the bill is higher than it should be.
	if got := string(h.treasurer.do("POST", approve, object{}).want(422).body); !strings.Contains(got, "mismatch_reason") {
		t.Errorf("no word about what is missing: %s", got)
	}
	h.buyer.do("POST", receipts, object{"received_on": iso(h.today), "items": []object{{"order_item_id": items[0].ID, "quantity": 6}, {"order_item_id": items[1].ID, "quantity": 1}}}).want(201)
	if got := h.show(h.buyer, order); got.Status != "received" {
		t.Errorf("everything came, and the order is %s", got.Status)
	}
	h.treasurer.do("POST", approve, object{}).want(204)
	if h.balance("5300") != 515_000 || -h.balance("2250") != 515_000 {
		t.Errorf("the books show %d spent and %d owed", h.balance("5300"), h.balance("2250"))
	}

	pay := func(minor int, method string) object {
		return object{"paid_on": iso(h.today), "amount_minor": minor, "method": method, "reference": "T1", "money_account_id": h.bankOf()}
	}
	payments := at("vendor-bills", id, "payments")
	h.buyer.do("POST", payments, pay(1, "transfer")).want(403)
	h.accountant.do("POST", payments, pay(15_000, "transfer")).wantCode(409, "NO_BANK_DETAILS")
	account := h.bank(h.pumps)
	h.accountant.do("POST", payments, pay(15_000, "cheque")).wantCode(409, "BANK_DETAILS_WAITING")
	h.buyer.upload("POST", at("vendor-bank-details", account, "proof"), "cheque.pdf", []byte("%PDF-1.7 x")).want(204)
	h.treasurer.do("POST", at("vendor-bank-details", account, "approve"), object{"account_number": "123456789012"}).want(204)
	h.accountant.do("POST", payments, pay(515_001, "transfer")).want(422)
	// The same payment sent twice counts once, and two at a time cannot pay more than is owed.
	h.accountant.header.Set("Idempotency-Key", "once")
	first := data[created](h.accountant.do("POST", payments, pay(15_000, "transfer")).want(201)).ID
	if again := data[created](h.accountant.do("POST", payments, pay(15_000, "transfer")).want(201)).ID; again != first {
		t.Error("the payment was made twice")
	}
	h.accountant.header.Del("Idempotency-Key")
	try := func(c *client) func() response {
		return func() response { return c.do("POST", payments, pay(500_000, "transfer")) }
	}
	if got := atOnce(try(h.accountant), try(h.treasurer)); got[201] != 1 || got[422] != 1 {
		t.Errorf("two payments at once: %v", got)
	}
	show := func() vendorBill {
		return data[vendorBill](h.accountant.do("GET", at("vendor-bills", id, ""), nil).want(200))
	}
	if got := show(); got.PaidMinor != 515_000 || h.balance("2250") != 0 {
		t.Errorf("after paying: %+v and %d owed", got, h.balance("2250"))
	}

	// Entries stay. A mistake is taken back by somebody else, with a second entry.
	h.treasurer.do("POST", at("vendor-bills", id, "cancel"), object{"reason": "Wrong"}).wantCode(409, "BILL_PAID")
	undo := at("vendor-payments", first, "undo")
	h.accountant.do("POST", undo, object{"reason": "It came back."}).wantCode(403, "SELF_APPROVAL")
	h.treasurer.do("POST", undo, object{"reason": "It came back."}).want(204)
	h.treasurer.do("POST", undo, object{"reason": "It came back."}).want(409)
	if got := show(); got.PaidMinor != 500_000 || -h.balance("2250") != 15_000 {
		t.Errorf("after taking a payment back: %+v and %d owed", got, h.balance("2250"))
	}
	if got := data[[]struct {
		BilledMinor int `json:"billed_minor"`
		OwedMinor   int `json:"owed_minor"`
	}](h.accountant.do("GET", h.of("vendor-balances?from="+iso(h.start)+"&until="+iso(h.today)), nil).want(200)); len(got) != 1 || got[0].BilledMinor != 515_000 || got[0].OwedMinor != 15_000 {
		t.Errorf("the overview of vendors: %+v", got)
	}

	h.buyer.do("POST", at("purchase-orders", order, "rating"), object{"rating": 6}).want(422)
	h.buyer.do("POST", at("purchase-orders", order, "rating"), object{"rating": 4}).want(204)
	if got := data[struct {
		Performance struct {
			OrdersReceived int      `json:"orders_received"`
			AverageRating  *float64 `json:"average_rating"`
		}
	}](h.buyer.do("GET", at("vendors", h.pumps, ""), nil).want(200)).Performance; got.OrdersReceived != 1 || got.AverageRating == nil || *got.AverageRating != 4 {
		t.Errorf("how the vendor did: %+v", got)
	}
}

func (h *market) bankOf() uuid.UUID { return h.till.bank }

// TestBillWithoutAnOrder takes as many people as an order would, so that nobody gets around the limits.
func TestBillWithoutAnOrder(t *testing.T) {
	t.Parallel()
	h := newMarket(t)
	bill := func(minor int, more ...object) object {
		return with(object{"vendor_id": h.pumps, "vendor_number": fmt.Sprint(minor), "description": "Repair", "billed_on": iso(h.today), "due_on": iso(h.today), "total_minor": minor, "account_id": h.account["5300"]}, more...)
	}
	h.accountant.do("POST", h.of("vendor-bills"), bill(10_000_001)).want(422)
	id := data[created](h.accountant.do("POST", h.of("vendor-bills"), bill(2_000_000)).want(201)).ID
	h.accountant.upload("POST", at("vendor-bills", id, "file"), "bill.pdf", []byte("%PDF-1.7 x")).want(204)
	approve := at("vendor-bills", id, "approve")
	h.treasurer.do("POST", approve, object{}).want(204)
	if h.balance("5300") != 0 {
		t.Error("the bill is in the books after the first of two approvals")
	}
	h.theo.do("POST", approve, object{}).want(403)
	h.president.do("POST", approve, object{}).want(204)
	if h.balance("5300") != 2_000_000 {
		t.Error("the bill is not in the books")
	}
	h.treasurer.do("POST", at("vendor-bills", id, "cancel"), object{"reason": "Billed twice"}).want(204)
	if h.balance("5300") != 0 || h.balance("2250") != 0 {
		t.Error("a cancelled bill still counts")
	}
}

// TestContractRemindersArrive is the acceptance criterion about contracts.
func TestContractRemindersArrive(t *testing.T) {
	t.Parallel()
	h := newMarket(t)
	due := func() []string {
		h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE event_type = 'procurement.contract_ends' AND processed_at IS NULL
			AND id = (SELECT id FROM integrations.outbox_events WHERE event_type = 'procurement.contract_ends' AND processed_at IS NULL ORDER BY available_at LIMIT 1)`)
		h.work()
		return allTitles(h.env, h.buyerPerson)
	}
	ends := h.today.AddDate(0, 3, 0)
	id := h.contract(object{"ends_on": iso(ends)})
	if n := scalar[int](h.env, `SELECT count(*) FROM integrations.outbox_events WHERE event_type = 'procurement.contract_ends'`); n != 0 {
		t.Error("a contract that nobody approved has reminders")
	}
	h.treasurer.do("POST", at("vendor-contracts", id, "approve"), nil).want(204)
	when := scalar[string](h.env, `SELECT string_agg(to_char(available_at AT TIME ZONE 'Asia/Kolkata', 'YYYY-MM-DD HH24:MI'), ' and ' ORDER BY available_at) FROM integrations.outbox_events WHERE event_type = 'procurement.contract_ends'`)
	if want := iso(ends.AddDate(0, 0, -60)) + " 09:00 and " + iso(ends.AddDate(0, 0, 1)) + " 09:00"; when != want {
		t.Errorf("reminders are due on %s, want %s", when, want)
	}
	wantTitle(t, due(), "The contract with Lake Pumps ends on "+ends.Format("2 January 2006"))

	// Once there is a new contract, the old one needs no more words.
	h.contract(object{"renews_id": id, "starts_on": iso(ends.AddDate(0, 0, 1)), "ends_on": iso(ends.AddDate(1, 0, 0))})
	h.work()
	before := len(allTitles(h.env, h.buyerPerson))
	if after := len(due()); after != before {
		t.Error("a renewed contract still sends reminders")
	}

	// Bills under a contract cannot go above its value, and need no second person.
	other := h.contract(object{"value_minor": 1_500_000})
	h.treasurer.do("POST", at("vendor-contracts", other, "approve"), nil).want(204)
	h.president.do("POST", at("vendor-contracts", other, "approve"), nil).want(204)
	bill := object{"vendor_id": h.pumps, "contract_id": other, "vendor_number": "1", "description": "Service", "billed_on": iso(h.today), "due_on": iso(h.today), "total_minor": 1_500_001}
	h.accountant.do("POST", h.of("vendor-bills"), bill).want(422)
	h.accountant.do("POST", h.of("vendor-bills"), with(bill, object{"total_minor": 1_500_000})).want(201)
}

func TestBudgetWarns(t *testing.T) {
	t.Parallel()
	h := newMarket(t)
	type view struct {
		YearID uuid.UUID `json:"year_id"`
		Lines  []struct {
			Code          string
			BudgetMinor   *int `json:"budget_minor"`
			PromisedMinor int  `json:"promised_minor"`
		}
	}
	got := data[view](h.accountant.do("GET", h.of("budget"), nil).want(200))
	change := func(minor any) object {
		return object{"year_id": got.YearID, "lines": []object{{"account_id": h.account["5300"], "amount_minor": minor}}}
	}
	h.accountant.do("PUT", h.of("budget"), change(1)).want(403)
	h.treasurer.do("PUT", h.of("budget"), change(-1)).want(422)
	h.treasurer.do("PUT", h.of("budget"), object{"year_id": got.YearID, "lines": []object{{"account_id": h.account["2250"], "amount_minor": 5}}}).want(422)
	h.treasurer.do("PUT", h.of("budget"), change(600_000)).want(204)

	first, second := h.order(h.request(h.mohan), 500_000), h.order(h.request(h.mohan), 300_000)
	if b := h.show(h.treasurer, second).Budget; b == nil || b.OverMinor != 0 {
		t.Errorf("an order that is not approved counts already: %+v", b)
	}
	h.treasurer.do("POST", at("purchase-orders", first, "approve"), nil).want(204)
	if b := h.show(h.treasurer, second).Budget; b == nil || b.OverMinor != 200_000 {
		t.Errorf("the warning is wrong: %+v", b)
	}
	if b := h.show(h.treasurer, first).Budget; b == nil || b.OverMinor != 0 {
		t.Errorf("an order counts against itself: %+v", b)
	}
	// It is a warning and stops nobody.
	h.treasurer.do("POST", at("purchase-orders", second, "approve"), nil).want(204)
	for _, line := range data[view](h.accountant.do("GET", h.of("budget"), nil).want(200)).Lines {
		if line.Code == "5300" && (line.BudgetMinor == nil || *line.BudgetMinor != 600_000 || line.PromisedMinor != 800_000) {
			t.Errorf("the budget shows %+v", line)
		}
	}
	h.treasurer.do("PUT", h.of("budget"), change(nil)).want(204)
}

// TestClubsBuyForThemselves shows that a club uses its own book, vendors and store, and that the society's
// buyers and other clubs stay out.
func TestClubsBuyForThemselves(t *testing.T) {
	t.Parallel()
	h := newLounge(t)
	other, otherBook, _, _ := h.openClub("Arts", func(club uuid.UUID) *client {
		_, c := h.clubPerson("aki", "club_accountant", club)
		return c
	})
	_, stranger := h.clubPerson("sid", "club_manager", other)
	buyer := h.signIn(h.societyPerson("bina", h.tenant, h.society, "purchasing_manager"))
	_, chef := h.clubPerson("chitra", "club_restaurant", h.club)
	of := func(book uuid.UUID, what string) string { return "/books/" + book.String() + "/" + what }

	vendor := data[created](h.manager.do("POST", of(h.book, "vendors"), object{"name": "Farm", "supplies": "Vegetables"}).want(201)).ID
	h.keeper.do("POST", at("vendors", vendor, "approve"), nil).want(204)
	for _, c := range []*client{stranger, buyer} {
		c.do("GET", at("vendors", vendor, ""), nil).want(404)
		c.do("GET", of(h.book, "purchase-orders"), nil).want(404)
	}
	h.manager.do("GET", of(otherBook, "vendors"), nil).want(404)

	rice := data[created](chef.do("POST", "/clubs/"+h.club.String()+"/spare-parts", object{"name": "Rice", "unit": "kg", "minimum": 5}).want(201)).ID
	stranger.do("GET", "/clubs/"+h.club.String()+"/spare-parts", nil).want(404)
	chef.do("GET", "/societies/"+h.society.String()+"/spare-parts", nil).want(403) // That is the store of the society.
	account := scalar[uuid.UUID](h.env, `SELECT id FROM finance.accounts WHERE book_id = $1 AND code = '5700'`, h.book)
	request := data[created](chef.do("POST", of(h.book, "purchase-requisitions"), object{
		"title": "Rice", "reason": "For the week.", "items": []object{{"description": "Rice", "unit": "kg", "quantity": 25.5, "estimate_minor": 200_000, "part_id": rice}},
	}).want(201)).ID
	h.manager.do("POST", at("purchase-requisitions", request, "approve"), nil).want(204)
	item := data[requisitionView](h.manager.do("GET", at("purchase-requisitions", request, ""), nil).want(200)).Items[0].ID
	order := data[created](h.manager.do("POST", at("purchase-requisitions", request, "orders"), object{
		"vendor_id": vendor, "account_id": account, "deliver_by": iso(h.today), "items": []object{{"requisition_item_id": item, "unit_price_minor": 8_000}},
	}).want(201)).ID
	h.manager.do("POST", at("purchase-orders", order, "approve"), nil).wantCode(403, "SELF_APPROVAL")
	h.keeper.do("POST", at("purchase-orders", order, "approve"), nil).want(204)
	got := data[orderView](chef.do("GET", at("purchase-orders", order, ""), nil).want(200))
	if got.TotalMinor != 204_000 {
		t.Errorf("25.5 kg at 80 rupees come to %d", got.TotalMinor)
	}
	chef.do("POST", at("purchase-orders", order, "receipts"), object{"received_on": iso(h.today), "items": []object{{"order_item_id": got.Items[0].ID, "quantity": 25.5}}}).want(201)

	// What the kitchen uses goes out of the store without a request.
	chef.do("POST", at("spare-parts", rice, "movements"), object{"kind": "taken", "quantity": 30}).wantCode(409, "NOT_ENOUGH")
	chef.do("POST", at("spare-parts", rice, "movements"), object{"kind": "taken", "quantity": 21}).want(201)
	if left := scalar[float64](h.env, `SELECT on_hand::float8 FROM maintenance.spare_parts WHERE id = $1`, rice); left != 4.5 {
		t.Errorf("%v kg are left", left)
	}
	h.work()
}
