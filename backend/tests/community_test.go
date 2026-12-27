package tests

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
)

type advertShown struct {
	ID       uuid.UUID
	Kind     string
	Status   string
	Author   string
	UnitCode string `json:"unit_code"`
	Phone    *string
	Reports  *int
	Version  int
	Photos   []uuid.UUID
	Can      []string
	Removed  *string `json:"removed_reason"`
	EndsOn   string  `json:"ends_on"`
	Talks    []struct {
		ID       uuid.UUID
		WithName string `json:"with_name"`
	}
	ReportList []struct {
		Reason, Name string
		Decided      bool
	} `json:"report_list"`
}

func bicycle(more ...object) object {
	return with(object{"kind": "sell", "title": "Bicycle", "body": "Blue, two years old.", "price_minor": 250000, "price_per": "once", "phone": nil, "unit_id": nil, "by_office": false}, more...)
}

func (h *village) advert(c *client, id uuid.UUID) advertShown {
	h.t.Helper()
	return data[advertShown](c.do("GET", "/adverts/"+id.String(), nil).want(200))
}

func (h *village) adverts(c *client, query string) (titles []string) {
	h.t.Helper()
	for _, a := range data[[]struct{ Title string }](c.do("GET", h.in("adverts"+query), nil).want(200)) {
		titles = append(titles, a.Title)
	}
	return titles
}

func (h *village) write(name string, more ...object) (uuid.UUID, string) {
	h.t.Helper()
	id := data[created](h.as[name].do("POST", h.in("adverts"), bicycle(more...)).want(201)).ID
	return id, "/adverts/" + id.String()
}

func TestAdverts(t *testing.T) {
	t.Parallel()
	h := newVillage(t)
	una, vik := h.as["una"], h.as["vik"]
	id, path := h.write("una")

	if a := h.advert(una, id); a.Phone != nil || a.EndsOn != indiaDay(30) || !slices.Equal(a.Can, []string{"edit", "end"}) {
		t.Errorf("the author sees %+v", a)
	}
	if a := h.advert(vik, id); a.Author != "una" || a.Reports != nil || !slices.Equal(a.Can, []string{"answer", "block", "report"}) {
		t.Errorf("a neighbour sees %+v", a)
	}
	if got := h.adverts(vik, "?kind=sell&kind=give&search=BICY"); len(got) != 1 {
		t.Errorf("found %v", got)
	}
	if got := h.adverts(vik, "?kind=wanted"); len(got) != 0 {
		t.Errorf("found %v", got)
	}
	vik.do("GET", h.in("adverts?kind=x"), nil).want(400)
	vik.do("GET", h.in("adverts?list=reported"), nil).want(403)

	// Only the author changes it, and the number shows only while they want it.
	change := with(bicycle(object{"title": "Red bicycle", "phone": "98450 12345", "version": 1}), nil)
	for _, k := range []string{"kind", "unit_id", "by_office"} {
		delete(change, k)
	}
	vik.do("PATCH", path, change).want(403)
	una.do("PATCH", path, change).want(204)
	una.do("PATCH", path, change).want(409)
	if a := h.advert(vik, id); a.Phone == nil || *a.Phone != "98450 12345" {
		t.Errorf("the number does not show: %+v", a)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM community.adverts WHERE phone_sealed LIKE '%12345%'::bytea`); n != 0 {
		t.Error("the number is readable in the database")
	}
	una.do("POST", path+"/renew", nil).wantCode(409, "TOO_SOON")

	// Photos
	vik.upload("POST", path+"/photos", "x.jpg", photo(t)).want(403)
	for range 5 {
		una.upload("POST", path+"/photos", "x.jpg", photo(t)).want(204)
	}
	una.upload("POST", path+"/photos", "x.jpg", photo(t)).wantCode(409, "TOO_MANY")
	first := "/advert-photos/" + h.advert(vik, id).Photos[0].String()
	vik.do("GET", first, nil).want(200)
	vik.do("DELETE", first, nil).want(403)
	una.do("DELETE", first, nil).want(204)
	vik.do("GET", first, nil).want(404)

	// It ends, and can come back.
	h.exec(`UPDATE community.adverts SET ends_on = (now() AT TIME ZONE 'Asia/Kolkata')::date WHERE id = $1`, id)
	vik.do("GET", path, nil).want(404)
	if a := h.advert(una, id); a.Status != "over" || !slices.Contains(a.Can, "renew") {
		t.Errorf("an advert that is over: %+v", a)
	}
	if got := h.adverts(una, "?list=mine"); len(got) != 1 {
		t.Errorf("the author finds %v", got)
	}
	// The number is forgotten as soon as the time is over, and it has to be renewed before it can be changed.
	numbers := func() int {
		return scalar[int](h.env, `SELECT count(*) FROM community.adverts WHERE phone_sealed IS NOT NULL`)
	}
	h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE event_type = 'community.advert.over'`)
	h.work()
	if numbers() != 1 {
		t.Error("the number went although the advert was moved to another day")
	}
	h.exec(`INSERT INTO integrations.outbox_events (tenant_id, event_type, aggregate_type, aggregate_id, payload)
		SELECT tenant_id, 'community.advert.over', 'advert', id, jsonb_build_object('ends_on', ends_on) FROM community.adverts`)
	h.work()
	if numbers() != 0 {
		t.Error("the number stays after the time is over")
	}
	una.do("PATCH", path, change).wantCode(409, "RENEW_FIRST")
	una.do("POST", path+"/renew", nil).want(204)
	vik.do("GET", path, nil).want(200)
	una.do("PATCH", path, with(change, object{"version": h.advert(una, id).Version})).want(204)
	una.do("POST", path+"/end", nil).want(204)
	una.do("POST", path+"/renew", nil).wantCode(409, "INVALID_TRANSITION")
	vik.do("GET", path, nil).want(404)
	if numbers() != 0 {
		t.Error("the number stays after the end")
	}

	una.do("POST", h.in("adverts"), bicycle(object{"kind": "x", "title": " ", "price_minor": -1, "phone": "abc"})).want(422)
	h.secretary.do("POST", h.in("adverts"), bicycle()).want(403)
	for range 10 {
		h.write("una")
	}
	una.do("POST", h.in("adverts"), bicycle()).wantCode(409, "TOO_MANY")
}

func TestHomesInAdverts(t *testing.T) {
	t.Parallel()
	h := newVillage(t)
	flat := func(unit uuid.UUID) object {
		return bicycle(object{"kind": "rent_out", "title": "Two rooms", "unit_id": unit, "price_per": "month"})
	}
	h.as["rita"].do("POST", h.in("adverts"), flat(h.units[0])).want(422)
	h.as["vik"].do("POST", h.in("adverts"), flat(h.units[0])).want(422)
	h.as["olga"].do("POST", h.in("adverts"), with(flat(h.units[0]), object{"unit_id": nil})).want(422)
	id := data[created](h.as["olga"].do("POST", h.in("adverts"), flat(h.units[0])).want(201)).ID
	if a := h.advert(h.as["vik"], id); a.UnitCode != "A-1" {
		t.Errorf("got %+v", a)
	}
	// Once the home is sold, nobody sees the advert of the owner before.
	h.exec(`UPDATE property.ownerships SET valid_until = current_date - 1 WHERE unit_id = $1`, h.units[0])
	h.as["vik"].do("GET", "/adverts/"+id.String(), nil).want(404)
	if a := h.advert(h.as["olga"], id); a.Status != "unseen" {
		t.Errorf("the owner before reads %+v", a)
	}
}

// An author who also works in the office does not learn who reported them, and does not decide.
func TestReportsAboutTheOffice(t *testing.T) {
	t.Parallel()
	h := newVillage(t)
	h.join(h.people["vik"], h.tenant, &h.society)
	h.role(h.people["vik"], "president", "society", &h.tenant, &h.society, nil)
	h.as["vik"] = h.signIn(h.people["vik"])
	id, path := h.write("vik")
	h.as["una"].do("POST", path+"/report", object{"reason": "rude", "words": "Una wrote this."}).want(204)
	if a := h.advert(h.as["vik"], id); a.Reports != nil || len(a.ReportList) != 0 {
		t.Errorf("the author sees %+v", a)
	}
	if got := h.adverts(h.as["vik"], "?list=reported"); len(got) != 0 {
		t.Errorf("the author finds %v", got)
	}
	if got := h.adverts(h.secretary, "?list=reported"); len(got) != 1 {
		t.Errorf("the secretary finds %v", got)
	}
	h.as["vik"].do("POST", path+"/keep", nil).wantCode(409, "OWN_ADVERT")
}

func TestReportedAdverts(t *testing.T) {
	t.Parallel()
	h := newVillage(t)
	boss := h.signIn(h.boss)
	id, path := h.write("vik")
	report := object{"reason": "cheating", "words": nil}
	h.as["vik"].do("POST", path+"/report", report).wantCode(409, "OWN_ADVERT")
	h.as["una"].do("POST", path+"/report", object{"reason": "other", "words": nil}).want(422)
	// Una and Umar are one home, so together they count once.
	for _, name := range []string{"una", "umar", "una", "wim"} {
		h.as[name].do("POST", path+"/report", report).want(204)
	}
	if a := h.advert(boss, id); a.Status != "open" || a.Reports == nil || *a.Reports != 2 || len(a.ReportList) != 3 {
		t.Errorf("after two homes: %+v", a)
	}
	h.as["xia"].do("POST", path+"/report", report).want(204)
	h.as["rita"].do("GET", path, nil).want(404)
	a := h.advert(h.as["vik"], id)
	if a.Status != "hidden" || a.Reports != nil || len(a.ReportList) != 0 || !slices.Equal(a.Can, []string{"end"}) {
		t.Errorf("the author sees %+v", a)
	}
	if !h.told("vik", "Your advert is hidden until the office has looked at it: Bicycle") {
		t.Error("the author was not told")
	}
	if got := h.adverts(boss, "?list=reported"); len(got) != 1 {
		t.Errorf("the office finds %v", got)
	}

	h.as["una"].do("POST", path+"/keep", nil).want(403)
	// The time passed while it was hidden, so it is shown for one more week.
	h.exec(`UPDATE community.adverts SET ends_on = current_date - 5 WHERE id = $1`, id)
	boss.do("POST", path+"/keep", nil).want(204)
	if a := h.advert(h.as["vik"], id); a.EndsOn != indiaDay(7) {
		t.Errorf("kept, it ends on %s", a.EndsOn)
	}
	if a := h.advert(boss, id); a.Status != "open" || *a.Reports != 0 || !a.ReportList[0].Decided {
		t.Errorf("kept, it is %+v", a)
	}
	if got := h.adverts(boss, "?list=reported"); len(got) != 0 {
		t.Errorf("the office still finds %v", got)
	}
	// Those who were heard once cannot hide it again.
	h.as["una"].do("POST", path+"/report", report).want(204)
	if a := h.advert(boss, id); *a.Reports != 0 {
		t.Errorf("one person reported twice: %+v", a)
	}
	if n := scalar[int](h.env, `WITH x AS (UPDATE community.advert_reports SET user_id = $2 WHERE advert_id = $1 AND user_id = $3 RETURNING 1) SELECT count(*) FROM x`,
		id, h.boss.ID, h.people["una"].ID); n != 1 {
		t.Fatal("no report of una")
	}
	// So does nobody else of a home that was heard.
	h.as["una"].do("POST", path+"/report", report).want(204)
	h.as["rita"].do("POST", path+"/report", report).want(204)
	h.exec(`UPDATE community.advert_reports SET decided_at = NULL WHERE advert_id = $1 AND user_id IN ($2, $3)`, id, h.people["wim"].ID, h.people["xia"].ID)
	if a := h.advert(boss, id); a.Status != "open" {
		t.Errorf("a home that was heard hid it again: %+v", a)
	}
	boss.do("POST", path+"/remove", object{"reason": " "}).want(422)
	boss.do("POST", path+"/remove", object{"reason": "We do not sell tobacco here."}).want(204)
	if a := h.advert(h.as["vik"], id); a.Status != "removed" || a.Removed == nil || len(a.Can) != 0 {
		t.Errorf("removed, the author sees %+v", a)
	}
	h.as["rita"].do("GET", path, nil).want(404)
	if got := h.adverts(boss, "?list=removed"); len(got) != 1 {
		t.Errorf("removed ones: %v", got)
	}

	// Reports of three homes at the same moment hide it once.
	id, path = h.write("vik")
	var all sync.WaitGroup
	for _, name := range []string{"una", "wim", "xia", "rita"} {
		all.Go(func() { h.as[name].do("POST", path+"/report", report) })
	}
	all.Wait()
	if a := h.advert(boss, id); a.Status != "hidden" || *a.Reports != 3 {
		t.Errorf("four at once: %+v", a)
	}

	// The office turns adverts off.
	h.write("una")
	set := object{"adverts_on": false, "rules": "No weapons."}
	h.as["una"].do("PUT", h.in("community-settings"), set).want(403)
	boss.do("PUT", h.in("community-settings"), set).want(204)
	if got := h.adverts(h.as["rita"], ""); len(got) != 0 {
		t.Errorf("adverts are off, but there are %v", got)
	}
	h.as["una"].do("POST", h.in("adverts"), bicycle()).wantCode(409, "ADVERTS_OFF")
}

func TestServicesOfTheOffice(t *testing.T) {
	t.Parallel()
	h := newVillage(t)
	plumber := bicycle(object{"kind": "service", "title": "Plumber", "price_minor": 30000, "price_per": "visit", "by_office": true, "phone": "98450 11111"})
	h.as["una"].do("POST", h.in("adverts"), plumber).want(403)
	h.secretary.do("POST", h.in("adverts"), with(plumber, object{"phone": nil})).want(422)
	h.secretary.do("POST", h.in("adverts"), with(plumber, object{"kind": "sell"})).want(422)
	id := data[created](h.secretary.do("POST", h.in("adverts"), plumber).want(201)).ID
	if a := h.advert(h.as["una"], id); !slices.Equal(a.Can, []string{"report"}) || a.EndsOn != indiaDay(365) {
		t.Errorf("a resident sees %+v", a)
	}
	h.as["una"].do("POST", "/adverts/"+id.String()+"/messages", object{"words": "Hello"}).wantCode(409, "CALL_INSTEAD")
	// Whoever is in the office looks after it, also after the one who wrote it left.
	h.signIn(h.boss).do("POST", "/adverts/"+id.String()+"/end", nil).want(204)
}

func TestTalksAboutAnAdvert(t *testing.T) {
	t.Parallel()
	h := newVillage(t)
	type talkShown struct {
		WithName string `json:"with_name"`
		CanWrite bool   `json:"can_write"`
		Messages []struct {
			Mine  bool
			Words string
		}
	}
	boss := h.signIn(h.boss)
	id, path := h.write("vik")
	h.as["vik"].do("POST", path+"/messages", object{"words": "Hello"}).wantCode(409, "OWN_ADVERT")
	h.as["una"].do("POST", path+"/messages", object{"words": " "}).want(422)
	talk := data[created](h.as["una"].do("POST", path+"/messages", object{"words": "Is it still there?"}).want(201)).ID
	if again := data[created](h.as["una"].do("POST", path+"/messages", object{"words": "I can come today."}).want(201)).ID; again != talk {
		t.Error("the same person has two conversations about one advert")
	}
	h.as["wim"].do("POST", path+"/messages", object{"words": "What about 2000?"}).want(201)
	on := "/advert-talks/" + talk.String()

	h.work()
	if titles := strings.Join(allTitles(h.env, h.people["vik"]), "|"); strings.Count(titles, "una wrote to you about: Bicycle") != 1 {
		t.Errorf("the author was told %s", titles)
	}
	for _, c := range []*client{h.as["wim"], h.secretary, boss} {
		if got := c.do("GET", on, nil); got.status != 404 && got.status != 403 {
			t.Errorf("somebody else reads a conversation: %d", got.status)
		}
	}
	if a := h.advert(h.as["vik"], id); len(a.Talks) != 2 {
		t.Errorf("the author has %+v", a.Talks)
	}
	if a := h.advert(h.as["wim"], id); len(a.Talks) != 1 || a.Talks[0].WithName != "wim" {
		t.Errorf("wim has %+v", a.Talks)
	}
	if a := h.advert(boss, id); len(a.Talks) != 0 {
		t.Errorf("the office has %+v", a.Talks)
	}
	h.as["vik"].do("POST", on+"/messages", object{"words": "Yes, come at six."}).want(204)
	shown := data[talkShown](h.as["una"].do("GET", on, nil).want(200))
	if shown.WithName != "vik" || len(shown.Messages) != 3 || !shown.Messages[0].Mine || shown.Messages[2].Mine || !shown.CanWrite {
		t.Errorf("una reads %+v", shown)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE metadata::text LIKE '%come at six%'`); n != 0 {
		t.Error("the audit trail holds what people write")
	}

	h.as["wim"].do("POST", on+"/stop", nil).want(404)
	h.as["una"].do("POST", on+"/stop", nil).want(204)
	h.as["vik"].do("POST", on+"/messages", object{"words": "Hello?"}).wantCode(409, "STOPPED")
	h.as["una"].do("POST", path+"/messages", object{"words": "Hello?"}).wantCode(409, "STOPPED")
}

func TestPets(t *testing.T) {
	t.Parallel()
	h := newVillage(t)
	boss := h.signIn(h.boss)
	add := "/units/" + h.units[0].String() + "/pets"
	bruno := object{"name": "Bruno", "kind": "dog", "vaccinated_on": indiaDay(-300), "vaccination_due": indiaDay(20), "shared": false}
	h.as["una"].do("POST", add, bruno).want(404)
	boss.do("POST", add, bruno).want(403)
	h.as["rita"].do("POST", add, with(bruno, object{"vaccination_due": indiaDay(-301)})).want(422)
	h.as["rita"].do("POST", add, with(bruno, object{"vaccinated_on": indiaDay(1)})).want(422)
	id := data[created](h.as["rita"].do("POST", add, bruno).want(201)).ID
	path := "/pets/" + id.String()

	type petList struct {
		Items []struct {
			Name, UnitCode string
			Mine           bool
			HasPhoto       bool    `json:"has_photo"`
			Due            *string `json:"vaccination_due"`
		}
	}
	pets := func(c *client) petList { return data[petList](c.do("GET", h.in("pets"), nil).want(200)) }
	if got := pets(h.as["una"]).Items; len(got) != 0 {
		t.Errorf("a neighbour sees %+v", got)
	}
	// The owner lets the home, so the pet of the tenant is not theirs to see.
	if got := pets(h.as["olga"]).Items; len(got) != 0 {
		t.Errorf("the owner sees %+v", got)
	}
	if got := pets(boss).Items; len(got) != 1 || got[0].Due == nil || got[0].Mine {
		t.Errorf("the office sees %+v", got)
	}
	h.as["una"].upload("PUT", path+"/photo", "dog.jpg", photo(t)).want(404)
	h.as["rita"].do("GET", path+"/photo", nil).want(404)
	h.as["rita"].upload("PUT", path+"/photo", "dog.jpg", photo(t)).want(204)
	h.as["una"].do("GET", path+"/photo", nil).want(404)

	h.as["una"].do("PATCH", path, with(bruno, object{"version": 1})).want(404)
	h.as["rita"].do("PATCH", path, with(bruno, object{"shared": true, "version": 2})).want(204)
	h.as["rita"].do("PATCH", path, with(bruno, object{"shared": true, "version": 1})).want(409)
	if got := pets(h.as["una"]).Items; len(got) != 1 || got[0].Due != nil || !got[0].HasPhoto {
		t.Errorf("a neighbour sees of a shared pet %+v", got)
	}
	h.as["una"].do("GET", path+"/photo", nil).want(200)
	h.as["una"].do("DELETE", path, nil).want(403)

	// The reminder comes two weeks before, once.
	h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE event_type = 'community.vaccination'`)
	if !h.told("rita", "A vaccination is due in two weeks: Bruno") {
		t.Error("nobody was reminded")
	}
	if h.told("una", "vaccination") || h.told("olga", "vaccination") {
		t.Error("somebody else was reminded")
	}

	// With the family the pet goes too.
	h.exec(`UPDATE property.occupancies SET valid_until = current_date - 1 WHERE unit_id = $1`, h.units[0])
	if got := pets(boss).Items; len(got) != 0 {
		t.Errorf("the pet stayed behind: %+v", got)
	}
}

func TestVaccinationThatChanged(t *testing.T) {
	t.Parallel()
	h := newVillage(t)
	pet := object{"name": "Mia", "kind": "cat", "vaccinated_on": nil, "vaccination_due": indiaDay(20), "shared": false}
	id := data[created](h.as["vik"].do("POST", "/units/"+h.units[3].String()+"/pets", pet).want(201)).ID
	h.as["vik"].do("PATCH", "/pets/"+id.String(), with(pet, object{"vaccination_due": indiaDay(300), "version": 1})).want(204)
	h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE event_type = 'community.vaccination'
		AND payload::text LIKE '%' || $1 || '%'`, indiaDay(20))
	if h.told("vik", "vaccination") {
		t.Error("the reminder is for a day that no longer counts")
	}
}

func TestAdvertEndsSoon(t *testing.T) {
	t.Parallel()
	h := newVillage(t)
	h.write("vik")
	h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE event_type = 'community.advert.ending'`)
	if !h.told("vik", "Your advert ends in three days. You can renew it: Bicycle") {
		t.Error("the author was not told")
	}
}

type helperFound struct {
	ID        uuid.UUID
	Name      string
	Phone     *string
	Listed    bool
	Homes     *int
	Stars     *float64
	Ratings   *int
	FreeTimes *string `json:"free_times"`
	Yours     []struct {
		UnitID uuid.UUID `json:"unit_id"`
		Stars  *int
	}
}

func TestFindingAndRatingHelpers(t *testing.T) {
	t.Parallel()
	h := newVillage(t)
	boss := h.signIn(h.boss)
	find := func(c *client, query string) []helperFound {
		t.Helper()
		return data[struct{ Items []helperFound }](c.do("GET", h.in("helper-search"+query), nil).want(200)).Items
	}
	maid := object{"name": "Lakshmi", "kind": "cleaner", "phone": "9000000001"}
	homes := map[string]uuid.UUID{"rita": h.units[0], "una": h.units[2], "vik": h.units[3]}
	var id uuid.UUID
	for name, unit := range homes {
		id = data[created](h.as[name].do("POST", "/units/"+unit.String()+"/helpers", maid).want(201)).ID
	}
	path := "/helpers/" + id.String()

	if got := find(h.as["wim"], ""); len(got) != 0 {
		t.Errorf("found without having agreed: %+v", got)
	}
	if got := find(h.as["rita"], ""); len(got) != 1 || got[0].Listed || got[0].Homes != nil || len(got[0].Yours) != 0 {
		t.Errorf("her own home sees %+v", got)
	}
	stars := func(unit uuid.UUID, n int) object { return object{"unit_id": unit, "stars": n} }
	// She came too seldom, so there is nothing to rate yet.
	h.as["rita"].do("PUT", path+"/rating", stars(h.units[0], 5)).wantCode(409, "NEVER_WORKED_HERE")
	gate := scalar[uuid.UUID](h.env, `INSERT INTO security.gates (tenant_id, society_id, name) VALUES ($1, $2, 'Main') RETURNING id`, h.tenant, h.society)
	h.exec(`UPDATE security.helper_engagements SET created_at = now() - interval '9 days'`)
	came := func(days int) {
		h.exec(`INSERT INTO security.visits (tenant_id, society_id, entry_gate_id, kind, purpose, visitor_name, status, helper_id, entered_at, created_by)
			VALUES ($1, $2, $3, 'helper', 'helper', 'Lakshmi', 'inside', $4, now() - make_interval(days => $6), $5)`, h.tenant, h.society, gate, id, h.boss.ID, days)
	}
	for _, days := range []int{0, 0, 1} {
		came(days)
	}
	h.as["rita"].do("PUT", path+"/rating", stars(h.units[0], 5)).wantCode(409, "NEVER_WORKED_HERE")
	came(2)

	h.as["wim"].do("PUT", path+"/rating", stars(h.units[4], 1)).want(404)
	h.as["rita"].do("PUT", path+"/rating", stars(h.units[2], 1)).wantCode(409, "NEVER_WORKED_HERE")
	h.as["rita"].do("PUT", path+"/rating", stars(h.units[0], 6)).want(422)
	h.as["rita"].do("PUT", path+"/rating", stars(h.units[0], 1)).want(204)
	h.as["rita"].do("PUT", path+"/rating", stars(h.units[0], 5)).want(204)
	h.as["una"].do("PUT", path+"/rating", stars(h.units[2], 4)).want(204)

	h.as["rita"].do("PUT", path+"/listing", object{"free_times": nil, "shows_phone": true}).want(403)
	boss.do("PUT", path+"/listing", object{"free_times": "Mornings", "shows_phone": true}).want(204)
	// A guard asks too, at the gate where they are on shift.
	gita := h.societyPerson("gita", h.tenant, h.society)
	h.role(gita, "gate_guard", "gate", &h.tenant, &h.society, &gate)
	guard := h.signIn(gita)
	guard.do("GET", h.in("helper-search"), nil).wantCode(409, "NO_SHIFT")
	guard.do("PUT", path+"/listing", object{"free_times": nil, "shows_phone": false}).wantCode(409, "NO_SHIFT")
	guard.do("POST", "/gates/"+gate.String()+"/shifts", nil).want(204)
	if got := find(guard, ""); len(got) != 1 {
		t.Errorf("the guard sees %+v", got)
	}
	guard.do("PUT", path+"/listing", object{"free_times": "Mornings", "shows_phone": true}).want(204)

	got := find(h.as["wim"], "?kind=cleaner&search=lak")
	if len(got) != 1 || got[0].Phone == nil || *got[0].Homes != 3 || got[0].Stars != nil || got[0].Ratings != nil || *got[0].FreeTimes != "Mornings" {
		t.Fatalf("with two ratings a neighbour sees %+v", got)
	}
	h.as["vik"].do("PUT", path+"/rating", stars(h.units[3], 3)).want(204)
	// Somebody with several homes has one voice.
	h.exec(`UPDATE security.helper_ratings SET user_id = $1 WHERE unit_id = $2`, h.people["una"].ID, h.units[3])
	if got := find(h.as["wim"], ""); got[0].Stars != nil {
		t.Errorf("three ratings of two people show %+v", got)
	}
	h.exec(`UPDATE security.helper_ratings SET user_id = $1 WHERE unit_id = $2`, h.people["vik"].ID, h.units[3])
	if got := find(h.as["wim"], ""); got[0].Stars == nil || *got[0].Stars != 4 || *got[0].Ratings != 3 || len(got[0].Yours) != 0 {
		t.Errorf("with three ratings a neighbour sees %+v", got)
	}
	if got := find(h.as["rita"], ""); len(got[0].Yours) != 1 || *got[0].Yours[0].Stars != 5 {
		t.Errorf("rita sees %+v", got)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE action = 'security.helper.rate' AND metadata::text LIKE '%stars%'`); n != 0 {
		t.Error("the audit trail tells who gave how many stars")
	}

	// Who has worked for a home can still be rated by it, and is no longer found once blocked or after a year.
	h.exec(`UPDATE security.helper_engagements SET ended_at = now() WHERE unit_id = $1`, h.units[0])
	h.as["rita"].do("PUT", path+"/rating", stars(h.units[0], 4)).want(204)
	h.exec(`UPDATE security.helpers SET listed_at = now() - interval '13 months'`)
	if got := find(h.as["wim"], ""); len(got) != 0 {
		t.Errorf("an agreement of last year still counts: %+v", got)
	}
	boss.do("PUT", path+"/listing", object{"free_times": nil, "shows_phone": false}).want(204)
	if got := find(h.as["wim"], ""); len(got) != 1 || got[0].Phone != nil {
		t.Errorf("without her number: %+v", got)
	}
	boss.do("DELETE", path+"/listing", nil).want(204)
	if got := find(h.as["wim"], ""); len(got) != 0 {
		t.Errorf("she changed her mind, but: %+v", got)
	}
	boss.do("POST", path+"/block", object{"reason": "x"}).want(204)
	boss.do("PUT", path+"/listing", object{"free_times": nil, "shows_phone": false}).want(409)
}
