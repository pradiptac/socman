package tests

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// manor is a till whose society has a hall to book. Omana lives in her own home, and Rita rents Ned's.
type manor struct {
	*till
	loc        *time.Location
	office     *client
	rita       *client
	ritaPerson person
	hall       uuid.UUID
}

func newManor(t *testing.T) *manor {
	t.Helper()
	h := &manor{till: newTill(t)}
	h.loc, _ = time.LoadLocation("Asia/Kolkata")
	h.office = h.signIn(h.societyPerson("mira", h.tenant, h.society, "maintenance_manager"))
	h.lives(h.tenant, h.society, h.a1, scalar[uuid.UUID](h.env, `SELECT id FROM resident.residents WHERE user_id = $1`, h.omanaPerson.ID), h.omanaPerson)
	h.ritaPerson = h.person("rita")
	h.lives(h.tenant, h.society, h.a2, h.resident(h.tenant, h.society, "Rita", &h.ritaPerson), h.ritaPerson)
	h.rita = h.signIn(h.ritaPerson)
	h.omana = h.signIn(h.omanaPerson)
	h.hall = h.place()
	return h
}

func (h *manor) rules(more ...object) object {
	week := []object{}
	for d := range 7 {
		week = append(week, object{"weekday": d, "opens": 600, "closes": 1320})
	}
	return with(object{
		"name": "Party hall", "description": nil, "rules": "No loud music after ten.", "slot_minutes": 120, "max_slots": 3, "gap_minutes": 0, "bookings_at_once": 1,
		"max_people": 100, "price_minor": 50000, "account_id": h.account["4900"], "deposit_minor": 0, "needs_approval": false, "book_ahead_days": 30,
		"can_repeat": true, "free_cancel_hours": 48, "keep_percent": 50, "hours": week, "prices": []object{},
		"extras": []object{{"name": "Chairs", "price_minor": 1000, "max_quantity": 50}},
	}, more...)
}

func (h *manor) place(more ...object) uuid.UUID {
	h.t.Helper()
	return data[created](h.office.do("POST", h.in("places"), h.rules(more...)).want(201)).ID
}

// at is a time some days from today, on the clock of the society.
func (h *manor) at(days, hour int) time.Time {
	return time.Date(h.today.Year(), h.today.Month(), h.today.Day()+days, hour, 0, 0, 0, h.loc)
}

func (h *manor) wish(unit uuid.UUID, start time.Time, more ...object) object {
	return with(object{"unit_id": unit, "starts_at": start, "slots": 1, "people": 10, "price_minor": 50000, "weeks": 1}, more...)
}

func (h *manor) book(c *client, place uuid.UUID, body object) uuid.UUID {
	h.t.Helper()
	return data[created](c.do("POST", "/places/"+place.String()+"/bookings", body).want(201)).ID
}

type placeBooking struct {
	Status           string
	PriceMinor       int  `json:"price_minor"`
	ChargeMinor      int  `json:"charge_minor"`
	CancelCosts      int  `json:"cancel_costs_minor"`
	SeriesCosts      int  `json:"series_cancel_costs_minor"`
	DepositHeldMinor *int `json:"deposit_held_minor"`
	InvoiceNumber    *int `json:"invoice_number"`
	Billed           bool
	Items            []struct {
		Description string
		Quantity    int
		AmountMinor int `json:"amount_minor"`
	}
	Series []struct{ Status string }
	Steps  []struct {
		Kind   string
		By     *string
		Reason *string
	}
	Can []string
}

func (h *manor) show(c *client, id uuid.UUID) placeBooking {
	h.t.Helper()
	return data[placeBooking](c.do("GET", "/place-bookings/"+id.String(), nil).want(200))
}

func step(id uuid.UUID, what string) string { return "/place-bookings/" + id.String() + "/" + what }

type placeTimes struct {
	Slots []struct {
		StartsAt   time.Time `json:"starts_at"`
		State      string
		Free       int
		PriceMinor int `json:"price_minor"`
		Yours      bool
		Note       *string
	}
}

func (h *manor) slot(c *client, place uuid.UUID, start time.Time) (state string, yours bool, price int) {
	h.t.Helper()
	got := data[placeTimes](c.do("GET", "/places/"+place.String()+"/availability?from="+start.In(h.loc).Format(time.DateOnly), nil).want(200))
	for _, s := range got.Slots {
		if s.StartsAt.Equal(start) {
			return s.State, s.Yours, s.PriceMinor
		}
	}
	return "", false, 0
}

func (h *manor) told(p person, part string) bool {
	h.t.Helper()
	h.work()
	return strings.Contains(strings.Join(allTitles(h.env, p), "|"), part)
}

func TestPlaces(t *testing.T) {
	t.Parallel()
	h := newManor(t)
	h.rita.do("POST", h.in("places"), h.rules(object{"name": "Mine"})).want(403)
	h.rita.do("GET", h.in("place-settings"), nil).want(403)
	add := func(more object) response {
		return h.office.do("POST", h.in("places"), h.rules(object{"name": "Court"}, more))
	}
	add(object{"name": " party HALL "}).want(422)
	add(object{"account_id": nil}).want(422)
	add(object{"account_id": h.account["1001"]}).want(422)
	add(object{"account_id": nil, "price_minor": 0}).want(422) // The chairs cost something.
	add(object{"hours": []object{{"weekday": 1, "opens": 600, "closes": 660}}}).want(422)
	add(object{"hours": []object{{"weekday": 1, "opens": 600, "closes": 900}, {"weekday": 1, "opens": 840, "closes": 1200}}}).want(422)
	add(object{"account_id": nil, "price_minor": 0, "extras": []object{}}).want(201)

	type view struct {
		Can   []string
		Items []struct {
			Name      string
			AccountID *uuid.UUID `json:"account_id"`
			Version   int
			Status    string
		}
	}
	mine, all := data[view](h.rita.do("GET", h.in("places"), nil).want(200)), data[view](h.office.do("GET", h.in("places"), nil).want(200))
	if len(mine.Items) != 2 || mine.Items[1].Name != "Party hall" || mine.Items[1].AccountID != nil || len(mine.Can) != 0 {
		t.Errorf("a resident sees %+v", mine)
	}
	if all.Items[1].AccountID == nil || len(all.Can) != 4 {
		t.Errorf("the office sees %+v", all)
	}
	// An account that a place uses stays open.
	if n := scalar[bool](h.env, `SELECT EXISTS (SELECT 1 FROM amenity.accounts_in_use WHERE account_id = $1)`, h.account["4900"]); !n {
		t.Error("the income of the hall is not in use")
	}

	path := "/places/" + h.hall.String()
	h.book(h.rita, h.hall, h.wish(h.a2, h.at(3, 10)))
	h.office.do("PATCH", path, h.rules(object{"status": "closed", "version": 1})).wantCode(409, "STILL_BOOKED")
	h.office.do("PATCH", path, h.rules(object{"status": "active", "version": 1, "price_minor": 70000})).want(204)
	h.office.do("PATCH", path, h.rules(object{"status": "active", "version": 1})).wantCode(409, "STALE_VERSION")
	h.rita.do("POST", path+"/bookings", h.wish(h.a2, h.at(4, 10))).wantCode(409, "PRICE_CHANGED")

	// Closing it cancels what is booked, free of charge, once someone confirms.
	closing := object{"starts_at": h.at(3, 0), "ends_at": h.at(4, 0), "reason": "Painting"}
	h.rita.do("POST", path+"/closures", closing).want(403)
	h.office.do("POST", path+"/closures", closing).wantCode(409, "BOOKED_TIMES")
	closure := data[created](h.office.do("POST", path+"/closures", with(closing, object{"cancel_bookings": true})).want(201)).ID
	if state, _, _ := h.slot(h.rita, h.hall, h.at(3, 10)); state != "closed" {
		t.Errorf("while it is painted a time is %q", state)
	}
	if !h.told(h.ritaPerson, "Your booking was cancelled: Party hall on") {
		t.Error("nobody told the resident that the hall is closed")
	}
	if n := scalar[int](h.env, `SELECT sum(charge_minor) FROM amenity.bookings`); n != 0 {
		t.Errorf("a booking that the society cancelled costs %d", n)
	}
	h.office.do("DELETE", "/place-closures/"+closure.String(), nil).want(204)
	h.office.do("DELETE", "/place-closures/"+closure.String(), nil).want(404)
	if state, _, _ := h.slot(h.rita, h.hall, h.at(3, 10)); state != "free" {
		t.Errorf("after the painting a time is %q", state)
	}
}

func TestBookingAPlace(t *testing.T) {
	t.Parallel()
	h := newManor(t)
	path := "/places/" + h.hall.String() + "/bookings"
	id := h.book(h.rita, h.hall, h.wish(h.a2, h.at(5, 10), object{"slots": 2, "price_minor": 110000, "purpose": "Birthday", "extras": []object{{"name": "Chairs", "quantity": 10}}}))
	got := h.show(h.rita, id)
	if got.Status != "booked" || got.PriceMinor != 110000 || len(got.Items) != 2 || got.Items[0].Quantity != 2 || got.Items[1].AmountMinor != 10000 {
		t.Errorf("the booking is %+v", got)
	}
	// Others see that it is taken, and nothing else.
	h.omana.do("GET", "/place-bookings/"+id.String(), nil).want(404)
	h.omana.do("POST", step(id, "cancel"), object{"keep_minor": 0}).want(404)
	if state, yours, _ := h.slot(h.omana, h.hall, h.at(5, 12)); state != "taken" || yours {
		t.Errorf("a neighbour sees %q, %v", state, yours)
	}
	if _, yours, _ := h.slot(h.rita, h.hall, h.at(5, 12)); !yours {
		t.Error("the booker does not see their own booking")
	}
	// The owner gets the bill, so they hear of the price.
	if !h.told(h.nedPerson, "Your tenants booked Party hall for A-102") {
		t.Error("the owner did not hear of it")
	}
	h.ned.do("GET", "/place-bookings/"+id.String(), nil).want(404)

	for name, x := range map[string]struct {
		c    *client
		body object
		code string
	}{
		"a taken time":          {h.omana, h.wish(h.a1, h.at(5, 12)), "TIME_TAKEN"},
		"too far ahead":         {h.omana, h.wish(h.a1, h.at(31, 10)), "TOO_FAR_AHEAD"},
		"a time that has begun": {h.omana, h.wish(h.a1, h.at(-1, 10)), "TIME_OVER"},
		"another price":         {h.omana, h.wish(h.a1, h.at(6, 10), object{"price_minor": 1}), "PRICE_CHANGED"},
		"another home":          {h.omana, h.wish(h.a2, h.at(6, 10)), ""},
		"a home that owns only": {h.ned, h.wish(h.a2, h.at(6, 10)), ""},
		"a time between two":    {h.omana, h.wish(h.a1, h.at(6, 11)), ""},
		"past closing":          {h.omana, h.wish(h.a1, h.at(6, 20), object{"slots": 2, "price_minor": 100000}), ""},
		"too many slots":        {h.omana, h.wish(h.a1, h.at(6, 10), object{"slots": 4}), ""},
		"too many people":       {h.omana, h.wish(h.a1, h.at(6, 10), object{"people": 101}), ""},
		"too many chairs":       {h.omana, h.wish(h.a1, h.at(6, 10), object{"extras": []object{{"name": "Chairs", "quantity": 51}}}), ""},
		"unknown extras":        {h.omana, h.wish(h.a1, h.at(6, 10), object{"extras": []object{{"name": "Tent", "quantity": 1}}}), ""},
	} {
		if r := x.c.do("POST", path, x.body); x.code != "" {
			r.wantCode(409, x.code)
		} else if r.status != 422 {
			t.Errorf("%s: %d", name, r.status)
		}
	}

	// Of many who want the same time only one gets it.
	var wait sync.WaitGroup
	won := make(chan bool, 8)
	for i := range 8 {
		wait.Go(func() {
			c, unit := h.omana, h.a1
			if i%2 == 0 {
				c, unit = h.rita, h.a2
			}
			won <- c.do("POST", path, h.wish(unit, h.at(7, 10))).status == 201
		})
	}
	wait.Wait()
	close(won)
	winners := 0
	for ok := range won {
		if ok {
			winners++
		}
	}
	if winners != 1 {
		t.Errorf("%d people have the same time", winners)
	}

	// The office books for anyone, also further ahead.
	if got := h.show(h.omana, h.book(h.office, h.hall, h.wish(h.a1, h.at(60, 10)))); got.Status != "booked" {
		t.Errorf("the office booked, and it is %q", got.Status)
	}
	if !h.told(h.omanaPerson, "Your home has booked Party hall on") {
		t.Error("the home does not know what the office booked")
	}

	// Time to clean, several at a time, prices by hour, and a limit for each home.
	court := h.place(object{
		"name": "Court", "slot_minutes": 60, "gap_minutes": 30, "bookings_at_once": 2, "max_per_month": 2, "book_ahead_days": 90, "extras": []object{},
		"prices": []object{{"name": "Evening", "weekdays": []int{0, 1, 2, 3, 4, 5, 6}, "from_minute": 1020, "until_minute": 1320, "price_minor": 80000}},
	})
	if _, _, price := h.slot(h.rita, court, h.at(8, 17)); price != 80000 {
		t.Errorf("the evening costs %d", price)
	}
	month := time.Date(h.today.Year(), h.today.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	days := int(month.Sub(h.today).Hours()/24) + 1
	h.book(h.rita, court, h.wish(h.a2, h.at(days, 10)))
	h.book(h.omana, court, h.wish(h.a1, h.at(days, 10)))
	h.office.do("POST", "/places/"+court.String()+"/bookings", h.wish(h.a1, h.at(days, 10))).wantCode(409, "TIME_TAKEN")
	h.rita.do("POST", "/places/"+court.String()+"/bookings", h.wish(h.a2, h.at(days, 11))).wantCode(409, "TIME_TAKEN") // It is cleaned.
	h.book(h.rita, court, h.wish(h.a2, h.at(days, 16), object{"slots": 2, "price_minor": 130000}))
	h.rita.do("POST", "/places/"+court.String()+"/bookings", h.wish(h.a2, h.at(days+1, 10))).wantCode(409, "LIMIT_REACHED")

	list := data[struct {
		Items []struct {
			UnitCode string `json:"unit_code"`
		}
	}](h.rita.do("GET", h.in("place-bookings"), nil).want(200))
	for _, b := range list.Items {
		if b.UnitCode != "A-102" {
			t.Errorf("a resident sees a booking of %s", b.UnitCode)
		}
	}
	if len(list.Items) == 0 {
		t.Error("a resident sees no bookings")
	}
}

func TestBookingsWaitForApproval(t *testing.T) {
	t.Parallel()
	h := newManor(t)
	hall := h.place(object{"name": "Big hall", "needs_approval": true})
	officer := h.societyPerson("oscar", h.tenant, h.society, "secretary")
	id := h.book(h.rita, hall, h.wish(h.a2, h.at(5, 10)))
	if got := h.show(h.rita, id); got.Status != "requested" || got.ChargeMinor != 0 {
		t.Errorf("before the approval it is %+v", got)
	}
	if !h.told(officer, "A-102 would like to book Big hall on") {
		t.Error("nobody was asked")
	}
	h.omana.do("POST", "/places/"+hall.String()+"/bookings", h.wish(h.a1, h.at(5, 10))).wantCode(409, "TIME_TAKEN")
	h.rita.do("POST", step(id, "approve"), nil).want(403)
	h.omana.do("POST", step(id, "approve"), nil).want(403)
	h.office.do("POST", step(id, "approve"), nil).want(204)
	h.office.do("POST", step(id, "decline"), object{"reason": "No"}).wantCode(409, "INVALID_TRANSITION")
	if got := h.show(h.rita, id); got.Status != "booked" || got.ChargeMinor != 50000 {
		t.Errorf("after the approval it is %+v", got)
	}
	if !h.told(h.ritaPerson, "Your booking is confirmed: Big hall on") {
		t.Error("the resident does not know")
	}
	no := h.book(h.rita, hall, h.wish(h.a2, h.at(6, 10)))
	h.office.do("POST", step(no, "decline"), object{"reason": " "}).want(422)
	h.office.do("POST", step(no, "decline"), object{"reason": "A meeting"}).want(204)
	h.book(h.omana, hall, h.wish(h.a1, h.at(6, 10))) // The time is free again.

	// Nobody approves their own.
	own := h.signIn(officer)
	unit := h.unit(h.tenant, h.society, "A-103")
	h.lives(h.tenant, h.society, unit, h.resident(h.tenant, h.society, "Oscar", &officer), officer)
	mine := h.book(own, hall, h.wish(unit, h.at(7, 10)))
	own.do("POST", step(mine, "approve"), nil).wantCode(409, "OWN_REQUEST")

	// When nobody decides in time it is off.
	h.exec(`UPDATE amenity.bookings SET starts_at = now() - interval '1 minute', ends_at = now() + interval '1 hour', free_from = now() + interval '1 hour' WHERE id = $1`, mine)
	h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE aggregate_id = $1 AND event_type = 'amenity.begins'`, mine)
	if !h.told(officer, "Your booking was not accepted: Big hall on") {
		t.Error("nobody said that it is off")
	}
	if got := h.show(own, mine); got.Status != "declined" || got.Steps[len(got.Steps)-1].By != nil {
		t.Errorf("a request without a decision is %+v", got)
	}
}

func TestCancellingAPlace(t *testing.T) {
	t.Parallel()
	h := newManor(t)
	free := h.book(h.rita, h.hall, h.wish(h.a2, h.at(9, 10)))
	h.rita.do("POST", step(free, "cancel"), object{"keep_minor": 0}).want(204)
	h.rita.do("POST", step(free, "cancel"), object{"keep_minor": 0}).wantCode(409, "INVALID_TRANSITION")
	if got := h.show(h.rita, free); got.Status != "cancelled" || got.ChargeMinor != 0 {
		t.Errorf("cancelled in time: %+v", got)
	}
	late := h.book(h.rita, h.hall, h.wish(h.a2, h.at(1, 20)))
	if got := h.show(h.rita, late); got.CancelCosts != 25000 {
		t.Errorf("cancelling late costs %d", got.CancelCosts)
	}
	h.rita.do("POST", step(late, "cancel"), object{"keep_minor": 0}).wantCode(409, "COST_CHANGED")
	h.rita.do("POST", step(late, "cancel"), object{"keep_minor": 25000}).want(204)
	if got := h.show(h.rita, late); got.ChargeMinor != 25000 {
		t.Errorf("the society keeps %d", got.ChargeMinor)
	}
	office := h.book(h.rita, h.hall, h.wish(h.a2, h.at(2, 10)))
	h.office.do("POST", step(office, "cancel"), object{"keep_minor": 0}).want(422)
	h.office.do("POST", step(office, "cancel"), object{"keep_minor": 50001, "reason": "Damage"}).want(422)
	h.office.do("POST", step(office, "cancel"), object{"keep_minor": 100, "reason": "Water in the hall"}).want(204)
	if !h.told(h.ritaPerson, "Your booking was cancelled") {
		t.Error("the resident does not know")
	}

	// Week after week.
	h.book(h.omana, h.hall, h.wish(h.a1, h.at(17, 10)))
	weekly := h.wish(h.a2, h.at(3, 10), object{"weeks": 5})
	h.rita.do("POST", "/places/"+h.hall.String()+"/bookings", weekly).wantCode(409, "SOME_TAKEN")
	first := h.book(h.rita, h.hall, with(weekly, object{"skip_taken": true}))
	got := h.show(h.rita, first)
	if len(got.Series) != 4 {
		t.Fatalf("%d weeks were booked, want 4", len(got.Series))
	}
	h.rita.do("POST", step(first, "cancel"), object{"keep_minor": 0, "later": true}).want(204)
	if n := scalar[int](h.env, `SELECT count(*) FROM amenity.bookings WHERE series_id IS NOT NULL AND status = 'booked'`); n != 0 {
		t.Errorf("%d weeks are still booked", n)
	}
	h.rita.do("POST", "/places/"+h.hall.String()+"/bookings", with(weekly, object{"weeks": 15})).want(422)
}

func TestLateDuesPauseBookings(t *testing.T) {
	t.Parallel()
	h := newManor(t)
	h.extra(h.a2, 1000, h.today.AddDate(0, 0, -20))
	path := "/places/" + h.hall.String() + "/bookings"
	h.book(h.rita, h.hall, h.wish(h.a2, h.at(3, 10)))
	h.office.do("PUT", h.in("place-settings"), object{"block_late_dues": true, "block_after_days": 15, "pause_on": false, "pause_after": 3, "pause_within_days": 60, "pause_days": 14, "version": 0}).want(204)
	r := h.rita.do("POST", path, h.wish(h.a2, h.at(4, 10)))
	r.wantCode(409, "BOOKING_PAUSED")
	h.book(h.omana, h.hall, h.wish(h.a1, h.at(4, 10)))
	h.book(h.office, h.hall, h.wish(h.a2, h.at(4, 12)))
	h.office.do("PUT", h.in("place-settings"), object{"block_late_dues": true, "block_after_days": 25, "pause_on": false, "pause_after": 3, "pause_within_days": 60, "pause_days": 14, "version": 1}).want(204)
	h.book(h.rita, h.hall, h.wish(h.a2, h.at(4, 14)))
}

func TestBookingsGoOnTheBill(t *testing.T) {
	t.Parallel()
	h := newManor(t)
	used, late := h.book(h.rita, h.hall, h.wish(h.a2, h.at(3, 10))), h.book(h.rita, h.hall, h.wish(h.a2, h.at(1, 20)))
	h.book(h.rita, h.hall, h.wish(h.a2, h.at(5, 10))) // Still to come.
	h.rita.do("POST", step(late, "cancel"), object{"keep_minor": 25000}).want(204)
	h.exec(`UPDATE amenity.bookings SET starts_at = now() - interval '3 hours', ends_at = now() - interval '1 hour', free_from = now() - interval '1 hour' WHERE id = $1`, used)

	run := h.prepare(6)
	invoice := h.billOf(run, h.a2)
	if b := h.bill(h.accountant, invoice); b.TotalMinor != 75000 || len(b.Lines) != 2 || b.Lines[0].Kind != "booking" || !strings.HasPrefix(b.Lines[0].Description, "Party hall, ") ||
		!strings.Contains(b.Lines[0].Description+b.Lines[1].Description, "cancelled late") {
		t.Errorf("the bill is %+v", b)
	}
	// It is on a bill, so the office can no longer cancel it. Preparing the bills again changes nothing.
	h.office.do("POST", step(used, "cancel"), object{"keep_minor": 0, "reason": "Damage"}).wantCode(409, "ALREADY_BILLED")
	h.accountant.do("POST", "/billing-runs/"+run.String()+"/prepare", nil).want(204)
	h.send(run)
	invoice = h.billOf(run, h.a2)
	if b := h.bill(h.ned, invoice); b.TotalMinor != 75000 {
		t.Errorf("the owner has to pay %d", b.TotalMinor)
	}
	if got := h.show(h.rita, used); !got.Billed || got.InvoiceNumber != nil {
		t.Errorf("a tenant sees %+v", got)
	}
	// The next bills do not ask for it again.
	if n := scalar[int](h.env, `SELECT count(*) FROM amenity.charges c WHERE NOT EXISTS (SELECT 1 FROM finance.billed_bookings b WHERE b.booking_id = c.booking_id)`); n != 0 {
		t.Errorf("%d bookings would be billed again", n)
	}
	if got := scalar[int](h.env, `SELECT -sum(change_minor) FROM finance.ledger WHERE account_id = $1`, h.account["4900"]); got != 75000 {
		t.Errorf("the income is %d", got)
	}
}

func TestDepositOfABooking(t *testing.T) {
	t.Parallel()
	h := newManor(t)
	hall := h.place(object{"name": "Big hall", "deposit_minor": 200000})
	id := h.book(h.rita, hall, h.wish(h.a2, h.at(3, 10)))
	deposit := object{
		"unit_id": h.a2, "purpose": "Big hall", "payer": "Rita", "money_account_id": h.bank, "method": "transfer", "received_on": iso(h.today),
		"amount_minor": 200000, "booking_id": id,
	}
	h.accountant.do("POST", h.of("deposits"), with(deposit, object{"unit_id": h.a1})).want(422)
	h.accountant.do("POST", h.of("deposits"), deposit).want(201)
	h.accountant.do("POST", h.of("deposits"), deposit).wantCode(409, "DEPOSIT_TAKEN")
	if got := h.show(h.rita, id); got.DepositHeldMinor == nil || *got.DepositHeldMinor != 200000 {
		t.Errorf("the booking shows %v", got.DepositHeldMinor)
	}
	h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE aggregate_id = $1 AND event_type = 'amenity.ended'`, id)
	if !h.told(h.accountantPerson, "Pay back or keep the deposit of A-102 for Big hall") {
		t.Error("nobody reminded the office of the deposit")
	}
	gone := h.book(h.rita, hall, h.wish(h.a2, h.at(4, 10)))
	h.rita.do("POST", step(gone, "cancel"), object{"keep_minor": 0}).want(204)
	h.accountant.do("POST", h.of("deposits"), with(deposit, object{"booking_id": gone})).wantCode(409, "INVALID_TRANSITION")
}

func TestPlacesAreNeverOverfull(t *testing.T) {
	t.Parallel()
	h := newManor(t)
	courts := h.place(object{"name": "Courts", "bookings_at_once": 2})
	first := h.book(h.rita, courts, h.wish(h.a2, h.at(5, 10)))
	h.book(h.omana, courts, h.wish(h.a1, h.at(5, 10)))
	h.rita.do("POST", step(first, "cancel"), object{"keep_minor": 0}).want(204)
	version := scalar[int](h.env, `SELECT version FROM amenity.places WHERE id = $1`, courts)
	h.office.do("PATCH", "/places/"+courts.String(), h.rules(object{"name": "Courts", "status": "active", "version": version})).want(204)
	h.rita.do("POST", "/places/"+courts.String()+"/bookings", h.wish(h.a2, h.at(5, 10))).wantCode(409, "TIME_TAKEN")

	// A series reaches three months ahead from today, not from its first day.
	h.rita.do("POST", "/places/"+h.hall.String()+"/bookings", h.wish(h.a2, h.at(28, 10), object{"weeks": 14})).wantCode(409, "TOO_FAR_AHEAD")
	h.book(h.rita, h.hall, h.wish(h.a2, h.at(28, 10), object{"weeks": 10}))
}

func TestDepositsAreNotForgotten(t *testing.T) {
	t.Parallel()
	h := newManor(t)
	hall := h.place(object{"name": "Big hall", "needs_approval": true, "deposit_minor": 200000})
	pay := func(id uuid.UUID) {
		h.accountant.do("POST", h.of("deposits"), object{
			"unit_id": h.a2, "purpose": "Big hall", "payer": "Rita", "money_account_id": h.bank, "method": "transfer", "received_on": iso(h.today),
			"amount_minor": 200000, "booking_id": id,
		}).want(201)
	}
	reminders := func() (n int) {
		h.work()
		for _, title := range allTitles(h.env, h.accountantPerson) {
			if strings.HasPrefix(title, "Pay back or keep the deposit") {
				n++
			}
		}
		return n
	}
	id := h.book(h.rita, hall, h.wish(h.a2, h.at(5, 10)))
	pay(id)
	h.office.do("POST", step(id, "decline"), object{"reason": "A meeting"}).want(204)
	if n := reminders(); n != 1 {
		t.Errorf("%d reminders after a request was declined", n)
	}
	// One that is entered after the booking.
	late := h.book(h.rita, hall, h.wish(h.a2, h.at(6, 10)))
	h.office.do("POST", step(late, "approve"), nil).want(204)
	h.exec(`UPDATE amenity.bookings SET starts_at = now() - interval '3 hours', ends_at = now() - interval '1 hour', free_from = now() - interval '1 hour' WHERE id = $1`, late)
	h.exec(`UPDATE integrations.outbox_events SET processed_at = now() WHERE aggregate_id = $1 AND event_type = 'amenity.ended'`, late)
	pay(late)
	if n := reminders(); n != 2 {
		t.Errorf("%d reminders after a deposit that came late", n)
	}
}

func TestTheOfficeLowersALateFee(t *testing.T) {
	t.Parallel()
	h := newManor(t)
	id := h.book(h.rita, h.hall, h.wish(h.a2, h.at(1, 20)))
	h.rita.do("POST", step(id, "cancel"), object{"keep_minor": 25000}).want(204)
	if got := h.show(h.office, id); len(got.Can) != 1 || got.Can[0] != "lower_costs" {
		t.Errorf("the office may %v", got.Can)
	}
	less := func(keep int) object { return object{"keep_minor": keep, "reason": "An illness"} }
	h.office.do("POST", step(id, "cancel"), less(25000)).want(422)
	h.rita.do("POST", step(id, "cancel"), less(0)).wantCode(409, "INVALID_TRANSITION")

	// Ned lets the home and gets the bill, so he does not decide about it, whatever office he holds.
	h.join(h.nedPerson, h.tenant, &h.society)
	h.role(h.nedPerson, "secretary", "society", &h.tenant, &h.society, nil)
	ned := h.signIn(h.nedPerson)
	ned.do("POST", step(id, "cancel"), less(0)).wantCode(409, "OWN_REQUEST")
	if got := h.show(ned, id); len(got.Can) != 0 {
		t.Errorf("the landlord may %v", got.Can)
	}
	h.office.do("POST", step(id, "cancel"), less(1000)).want(204)
	if got := h.show(h.rita, id); got.ChargeMinor != 1000 || got.Steps[len(got.Steps)-1].Kind != "lowered" {
		t.Errorf("afterwards it is %+v", got)
	}
	if !h.told(h.ritaPerson, "You pay less for the cancelled booking: Party hall") {
		t.Error("the home does not know")
	}
	h.office.do("POST", step(id, "cancel"), less(0)).want(204)
	h.office.do("POST", step(id, "cancel"), less(0)).wantCode(409, "INVALID_TRANSITION")
}

func TestClosingLeavesWhatHasBegun(t *testing.T) {
	t.Parallel()
	h := newManor(t)
	running, next := h.book(h.rita, h.hall, h.wish(h.a2, h.at(3, 10))), h.book(h.rita, h.hall, h.wish(h.a2, h.at(4, 10)))
	h.exec(`UPDATE amenity.bookings SET starts_at = now() - interval '1 hour', ends_at = now() + interval '1 hour', free_from = now() + interval '1 hour' WHERE id = $1`, running)
	h.prepare(6)
	h.office.do("POST", "/places/"+h.hall.String()+"/closures", object{"starts_at": time.Now(), "ends_at": h.at(9, 10), "reason": "A burst pipe", "cancel_bookings": true}).want(201)
	if a, b := h.show(h.rita, running), h.show(h.rita, next); a.Status != "booked" || b.Status != "cancelled" || b.ChargeMinor != 0 {
		t.Errorf("the running one is %s, the next %s for %d", a.Status, b.Status, b.ChargeMinor)
	}

	// The record of the household is replaced from today. Whoever booked still sees what they booked.
	h.exec(`UPDATE amenity.bookings SET household_since = household_since - 30 WHERE id = $1`, running)
	h.show(h.rita, running)
}
