package tests

import (
	"slices"
	"testing"

	"github.com/google/uuid"
)

type payBooks struct {
	Status  string
	InBooks struct {
		BookID *uuid.UUID `json:"book_id"`
		Owed   *struct {
			ID       uuid.UUID
			Status   string
			PostedOn string `json:"posted_on"`
		}
		Paid *struct {
			ID     uuid.UUID
			Status string
		}
		CanEnter  bool `json:"can_enter"`
		CanPayOut bool `json:"can_pay_out"`
		CanView   bool `json:"can_view"`
	} `json:"in_books"`
}

// See ADR-0078.
func TestPayInBooks(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.limit(100_000_000) // Even then it takes a second person.
	hari := h.signIn(h.societyPerson("hari", h.tenant, h.society, "hr_manager"))
	hari.do("POST", h.in("employees"), object{
		"name": "Gopal", "job_title": "Guard", "kind": "full_time", "days_off": []int{0}, "joined_on": iso(h.start), "monthly_minor": 1_800_000,
	}).want(201)
	month := firstOf(h.today).AddDate(0, -1, 0)
	approve := func(back int) func(string) string {
		t.Helper()
		id := data[created](hari.do("POST", h.in("payroll-runs"), object{"month": iso(month.AddDate(0, -back, 0))}).want(201)).ID
		path := func(what string) string { return at("payroll-runs", id, what) }
		hari.do("POST", path("submit"), nil).want(204)
		h.treasurer.do("POST", path("entry"), nil).want(409)
		h.treasurer.do("POST", path("approve"), nil).want(204)
		return path
	}
	run := approve(0)
	look := func(c *client) payBooks { t.Helper(); return data[payBooks](c.do("GET", run(""), nil).want(200)) }
	got := look(h.accountant)
	if got.InBooks.Owed == nil || got.InBooks.Owed.Status != "draft" || got.InBooks.Owed.PostedOn != iso(month.AddDate(0, 1, -1)) || got.InBooks.CanPayOut || got.InBooks.CanEnter {
		t.Fatalf("after the approval: %+v", got)
	}
	if h.on("5050") != 0 {
		t.Error("it counts before anybody posted it")
	}
	if hr := look(hari).InBooks; hr.CanView || hr.CanEnter {
		t.Errorf("HR has nothing to do with the books: %+v", hr)
	}
	pay := object{"paid_on": iso(h.today), "money_account_id": h.bank}
	h.accountant.do("POST", run("pay-out"), pay).want(409)

	// The treasurer approved the pay, so somebody else posts the entry, although it is below the limit.
	second := h.signIn(h.societyPerson("tina", h.tenant, h.society, "treasurer"))
	h.treasurer.do("POST", journal(got.InBooks.Owed.ID, "post"), object{"version": 1}).wantCode(403, "SELF_APPROVAL")
	second.do("POST", journal(got.InBooks.Owed.ID, "post"), object{"version": 1}).want(204)
	if h.on("5050") != 1_800_000 || h.on("2260") != -1_800_000 {
		t.Errorf("owed: %d and %d", h.on("5050"), h.on("2260"))
	}
	h.accountant.do("POST", run("entry"), nil).wantCode(409, "ALREADY_ENTERED")

	h.accountant.do("POST", run("pay-out"), with(pay, object{"paid_on": iso(h.today.AddDate(0, 0, 1))})).want(422)
	h.accountant.do("POST", run("pay-out"), with(pay, object{"money_account_id": h.account["5050"]})).want(422)
	hari.do("POST", run("pay-out"), pay).want(404)
	h.omana.do("POST", run("pay-out"), pay).want(404)
	h.accountant.do("POST", run("pay-out"), pay).want(204)
	h.accountant.do("POST", run("pay-out"), pay).want(409)
	paid := look(h.accountant).InBooks.Paid
	h.treasurer.do("POST", journal(paid.ID, "post"), object{"version": 1}).want(204)
	if h.on("2260") != 0 {
		t.Errorf("still owed: %d", h.on("2260"))
	}

	// What is owed cannot be undone while it was paid out. Undone in the right order, both can be entered again.
	h.accountant.do("POST", h.of("corrections"), object{"kind": "journal", "subject_id": got.InBooks.Owed.ID, "reason": "A mistake"}).wantCode(409, "HAS_ENTRIES")
	h.treasurer.do("POST", decide(h.correct("journal", paid.ID), "approve"), nil).want(204)
	undo := h.correct("journal", got.InBooks.Owed.ID)
	h.accountant.do("POST", run("pay-out"), pay).wantCode(409, "BEING_CORRECTED")
	h.treasurer.do("POST", decide(undo, "approve"), nil).want(204)
	if again := look(h.accountant).InBooks; again.Owed != nil || again.Paid != nil || !again.CanEnter {
		t.Errorf("after undoing: %+v", again)
	}
	h.accountant.do("POST", run("entry"), nil).want(204)
	draft := look(h.accountant).InBooks.Owed
	h.accountant.do("POST", journal(draft.ID, "discard"), nil).want(204)
	if !look(h.accountant).InBooks.CanEnter {
		t.Error("a discarded entry still counts")
	}

	// A month that is closed: the entry is for today.
	h.exec(`UPDATE finance.periods SET status = 'closed', closed_by = $2, closed_at = now() WHERE starts_on = $1`, month.AddDate(0, -1, 0), h.accountantPerson.ID)
	run = approve(1)
	if late := look(h.accountant).InBooks.Owed; late == nil || late.PostedOn != iso(h.today) {
		t.Errorf("for a closed month: %+v", late)
	}
}

// A book that an older release opened after the database was changed has no accounts for pay. It gets them with the
// first pay, also where somebody made one of that name.
func TestPayInOlderBooks(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.exec(`UPDATE finance.accounts SET purpose = NULL WHERE purpose IN ('pay', 'pay_owed')`)
	hari := h.signIn(h.societyPerson("hari", h.tenant, h.society, "hr_manager"))
	hari.do("POST", h.in("employees"), object{
		"name": "Gopal", "job_title": "Guard", "kind": "full_time", "days_off": []int{0}, "joined_on": iso(h.start), "monthly_minor": 1_800_000,
	}).want(201)
	id := data[created](hari.do("POST", h.in("payroll-runs"), object{"month": iso(firstOf(h.today).AddDate(0, -1, 0))}).want(201)).ID
	hari.do("POST", at("payroll-runs", id, "submit"), nil).want(204)
	h.treasurer.do("POST", at("payroll-runs", id, "approve"), nil).want(204)
	if got := scalar[string](h.env, `SELECT string_agg(a.code || ' ' || a.name, ', ' ORDER BY a.code) FROM finance.accounts a JOIN finance.journal_lines l ON l.account_id = a.id
		JOIN finance.journals j ON j.id = l.journal_id WHERE j.source_type = 'payroll'`); got != "2261 Pay owed to staff (made by itself), 5051 Pay of staff (made by itself)" {
		t.Errorf("got %s", got)
	}
}

func TestPayWithoutBooks(t *testing.T) {
	t.Parallel()
	h := newWorkplace(t)
	id := data[created](h.hari.do("POST", h.in("payroll-runs"), object{"month": iso(firstOf(h.today).AddDate(0, -1, 0))}).want(201)).ID
	h.hari.do("POST", at("payroll-runs", id, "submit"), nil).want(204)
	h.tara.do("POST", at("payroll-runs", id, "approve"), nil).want(204)
	if got := data[payBooks](h.tara.do("GET", at("payroll-runs", id, ""), nil).want(200)).InBooks; got.BookID != nil || got.CanEnter {
		t.Errorf("got %+v", got)
	}
	h.tara.do("POST", at("payroll-runs", id, "entry"), nil).wantCode(409, "NO_BOOKS")
}

// See ADR-0079.
func TestStoreInBooks(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.limit(100_000_000)
	manager := h.signIn(h.societyPerson("mohan", h.tenant, h.society, "society_admin"))
	part := func(name string, more ...object) uuid.UUID {
		return data[created](manager.do("POST", h.in("spare-parts"), with(object{"name": name, "unit": "pieces", "minimum": 0}, more...)).want(201)).ID
	}
	move := func(id uuid.UUID, kind string, n float64) {
		t.Helper()
		manager.do("POST", at("spare-parts", id, "movements"), object{"kind": kind, "quantity": n, "note": "x"}).want(201)
	}
	lamps, rope := part("Lamp", object{"price_minor": 12_050}), part("Rope")
	move(lamps, "received", 10)
	move(rope, "received", 3)
	// They came last month. What happens from now on does not change the value of its end.
	h.exec(`ALTER TABLE maintenance.stock_movements DISABLE TRIGGER USER`)
	h.exec(`UPDATE maintenance.stock_movements SET created_at = $1`, firstOf(h.today).AddDate(0, 0, -5))
	h.exec(`ALTER TABLE maintenance.stock_movements ENABLE TRIGGER USER`)
	move(lamps, "taken", 2.5)

	type view struct {
		On           bool
		Month        string
		ValueMinor   int        `json:"value_minor"`
		WithoutPrice int        `json:"without_price"`
		BookMinor    int        `json:"book_minor"`
		EntryID      *uuid.UUID `json:"entry_id"`
	}
	path := h.of("store-value")
	look := func() view { t.Helper(); return data[view](h.accountant.do("GET", path, nil).want(200)) }
	got := look()
	if got.On || got.ValueMinor != 120_500 || got.WithoutPrice != 1 || got.BookMinor != 0 || got.Month != iso(firstOf(h.today).AddDate(0, -1, 0)) {
		t.Fatalf("got %+v", got)
	}
	h.omana.do("GET", path, nil).want(403)
	h.accountant.do("PUT", path, object{"on": true}).want(403)
	h.accountant.do("POST", path+"/entry", nil).wantCode(409, "SWITCHED_OFF")
	h.treasurer.do("PUT", path, object{"on": true}).want(204)

	// It begins with the month that runs now, so nothing is worked out for the one before by itself.
	h.sweep()
	h.work()
	if look().EntryID != nil {
		t.Error("it did not begin with this month")
	}
	h.exec(`UPDATE finance.books SET store_month = $1`, firstOf(h.today).AddDate(0, -2, 0))
	h.sweep()
	h.sweep()
	h.work()
	got = look()
	if got.EntryID == nil {
		t.Fatal("no entry was proposed")
	}
	h.accountant.do("POST", path+"/entry", nil).wantCode(409, "ALREADY_WAITING")
	h.treasurer.do("POST", journal(*got.EntryID, "post"), object{"version": 1}).wantCode(403, "SELF_APPROVAL")
	second := h.signIn(h.societyPerson("tina", h.tenant, h.society, "treasurer"))
	second.do("POST", journal(*got.EntryID, "post"), object{"version": 1}).want(204)
	if h.on("1400") != 120_500 || h.on("5350") != -120_500 {
		t.Errorf("in the books: %d and %d", h.on("1400"), h.on("5350"))
	}
	h.accountant.do("POST", path+"/entry", nil).wantCode(409, "NOTHING_CHANGED")

	h.accountant.do("POST", h.of("corrections"), object{"kind": "journal", "subject_id": *got.EntryID, "reason": "Wrong"}).wantCode(409, "NOT_MANUAL")

	// The price was wrong: the difference goes the other way.
	manager.do("PATCH", at("spare-parts", lamps, ""), object{"name": "Lamp", "unit": "pieces", "minimum": 0, "price_minor": 10_000, "status": "active", "version": 1}).want(204)
	h.accountant.do("POST", path+"/entry", nil).want(204)
	second.do("POST", journal(*look().EntryID, "post"), object{"version": 1}).want(204)
	if h.on("1400") != 100_000 || look().BookMinor != 100_000 {
		t.Errorf("in the books: %d", h.on("1400"))
	}
	h.treasurer.do("PUT", path, object{"on": false}).want(204)
	if look().On || h.on("1400") != 100_000 {
		t.Error("switching off changed the books")
	}
}

func TestCancelBookingsOfWhoLeaves(t *testing.T) {
	t.Parallel()
	h := newManor(t)
	admin := h.signIn(h.societyPerson("asha", h.tenant, h.society, "society_admin"))
	first, second := h.book(h.omana, h.hall, h.wish(h.a1, h.at(3, 10))), h.book(h.omana, h.hall, h.wish(h.a1, h.at(5, 10)))
	path := "/units/" + h.a1.String() + "/place-bookings/cancel"
	body := object{"booking_ids": []uuid.UUID{first, second}, "reason": "They move out"}
	open := func() []uuid.UUID {
		out := []uuid.UUID{}
		for _, b := range data[struct{ Bookings []created }](admin.do("GET", "/units/"+h.a1.String()+"/leaving", nil).want(200)).Bookings {
			out = append(out, b.ID)
		}
		return out
	}
	h.omana.do("POST", path, body).want(403)
	admin.do("POST", path, with(body, object{"reason": " "})).want(422)
	admin.do("POST", path, with(body, object{"booking_ids": []uuid.UUID{}})).want(422)
	// One that is not of this home stops all of them.
	admin.do("POST", path, with(body, object{"booking_ids": []uuid.UUID{first, uuid.New()}})).want(404)
	admin.do("POST", "/units/"+h.a2.String()+"/place-bookings/cancel", body).want(404)
	if got := open(); !slices.Equal(got, []uuid.UUID{first, second}) {
		t.Fatalf("some were cancelled: %v", got)
	}
	// The home also waits for a time of somebody else. It must not be offered what it gives back.
	h.book(h.rita, h.hall, h.wish(h.a2, h.at(6, 10)))
	h.omana.do("POST", "/places/"+h.hall.String()+"/waiting", object{"unit_id": h.a1, "starts_at": h.at(6, 10), "slots": 1}).want(201)
	admin.do("POST", path, body).want(204)
	if got := h.waiting(h.omana); len(got) != 0 {
		t.Errorf("still waiting: %+v", got)
	}
	if got := open(); len(got) != 0 {
		t.Errorf("still booked: %v", got)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM amenity.bookings WHERE unit_id = $1 AND (charge_minor > 0 OR missed_at IS NOT NULL)`, h.a1); n != 0 {
		t.Errorf("%d cost something or count towards a pause", n)
	}
	admin.do("POST", path, body).want(409)
}
