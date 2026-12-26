package tests

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// day is the date in the test societies, offset by a number of days.
func day(offset int) string {
	zone, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		panic(err)
	}
	return time.Now().In(zone).AddDate(0, 0, offset).Format(time.DateOnly)
}

type ownershipView struct {
	ID                 uuid.UUID
	ResidentID         uuid.UUID `json:"resident_id"`
	DisplayName        string    `json:"display_name"`
	Email              *string
	Share              *int    `json:"share_basis_points"`
	ValidFrom          string  `json:"valid_from"`
	ValidUntil         *string `json:"valid_until"`
	VerificationStatus string  `json:"verification_status"`
	RejectedReason     *string `json:"rejected_reason"`
	ProofFileName      *string `json:"proof_file_name"`
}

type memberView struct {
	ID          uuid.UUID
	DisplayName string `json:"display_name"`
	Email       *string
}

type unitView struct {
	Code           string
	Version        int
	HistoryVisible bool `json:"history_visible"`
	Ownerships     []ownershipView
	Occupancy      *struct {
		ID            uuid.UUID
		OccupancyType string `json:"occupancy_type"`
		Members       []memberView
	}
}

// home is one society with an administrator who is signed in.
type home struct {
	*env
	tenant, society uuid.UUID
	boss            person
	admin           *client
	at              string
}

func newHome(t *testing.T) home {
	t.Helper()
	e := newEnv(t)
	tenant := e.tenant("acme")
	society := e.society(tenant, "lake")
	boss := e.societyPerson("asha", tenant, society, "society_admin")
	return home{e, tenant, society, boss, e.signIn(boss), "/societies/" + society.String()}
}

func (h home) staff(name string, roles ...string) *client {
	h.t.Helper()
	return h.signIn(h.societyPerson(name, h.tenant, h.society, roles...))
}

// neighbour is on the register and has a login, but no unit yet.
func (h home) neighbour(name string) (person, uuid.UUID) {
	h.t.Helper()
	p := h.person(name)
	return p, h.resident(h.tenant, h.society, name, &p)
}

func (h home) addTenant(code string) uuid.UUID { return h.env.tenant(code) }

func (h home) addSociety(tenant uuid.UUID, code string) uuid.UUID {
	return h.env.society(tenant, code)
}

func path(kind string, id uuid.UUID, rest ...string) string {
	return "/" + kind + "/" + id.String() + strings.Join(rest, "")
}

func TestBuildingsAndUnits(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	a := data[created](h.admin.do("POST", h.at+"/buildings", map[string]any{"code": "A", "name": "Aster"}).want(201)).ID
	h.admin.do("POST", h.at+"/buildings", map[string]any{"code": "A", "name": "Again"}).wantCode(422, "VALIDATION_FAILED")

	unit := func(code string, floor any) map[string]any {
		return map[string]any{"code": code, "unit_type": "apartment", "floor_number": floor, "area_sq_m": 71.5}
	}
	add := func(units ...map[string]any) response {
		return h.admin.do("POST", path("buildings", a, "/units"), map[string]any{"units": units})
	}
	add(unit("A-10", 1), unit("A-2", 0), unit("A-1", nil)).want(200)
	// All or nothing.
	add(unit("A-3", 2), unit("A-2", 2)).wantCode(422, "VALIDATION_FAILED")
	add(unit("A-3", 2), unit("A-3", 2)).wantCode(422, "VALIDATION_FAILED")
	add().wantCode(422, "VALIDATION_FAILED")

	type row struct {
		ID          uuid.UUID
		Code        string
		FloorNumber *int `json:"floor_number"`
		Occupancy   string
	}
	var codes []string
	cursor := ""
	for {
		r := h.admin.do("GET", h.at+"/units?limit=2&cursor="+cursor, nil).want(200)
		for _, u := range data[[]row](r) {
			codes = append(codes, u.Code)
		}
		if cursor = nextCursor(r); cursor == "" {
			break
		}
	}
	if fmt.Sprint(codes) != "[A-1 A-2 A-10]" {
		t.Errorf("units are listed as %v", codes)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM property.floors`); n != 2 {
		t.Errorf("there are %d floors, want 2", n)
	}
	found := data[[]row](h.admin.do("GET", h.at+"/units?search=a-10", nil).want(200))
	if len(found) != 1 || found[0].Occupancy != "vacant" || *found[0].FloorNumber != 1 {
		t.Fatalf("searching found %+v", found)
	}

	change := map[string]any{"code": "A-10", "unit_type": "shop", "floor_number": 0, "area_sq_m": 20, "status": "retired", "version": 1}
	id := found[0].ID
	resident := h.resident(h.tenant, h.society, "Nila", nil)
	occupancy, _ := h.lives(h.tenant, h.society, id, resident, h.boss)
	h.admin.do("PATCH", path("units", id), change).wantCode(409, "UNIT_IN_USE")
	h.admin.do("POST", path("occupancies", occupancy, "/end"), map[string]any{"valid_until": day(0)}).want(204)
	h.admin.do("PATCH", path("units", id), change).want(204)
	h.admin.do("PATCH", path("units", id), change).wantCode(409, "STALE_VERSION")

	floor := data[[]struct{ ID uuid.UUID }](h.admin.do("GET", path("buildings", a, "/floors"), nil).want(200))[0].ID
	h.admin.do("PATCH", path("floors", floor), map[string]any{"name": "Garden level", "version": 1}).want(204)
	h.admin.do("PATCH", path("buildings", a), map[string]any{"code": "A", "name": "Aster Tower", "version": 1}).want(204)

	viewer := h.staff("tara", "treasurer")
	viewer.do("GET", h.at+"/buildings", nil).want(200)
	viewer.do("POST", h.at+"/buildings", map[string]any{"code": "B", "name": "B"}).wantCode(403, "FORBIDDEN")
}

func TestOwnershipHistory(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	unit := h.unit(h.tenant, h.society, "A-1")
	first, second, buyer := h.resident(h.tenant, h.society, "Anil", nil), h.resident(h.tenant, h.society, "Bela", nil), h.resident(h.tenant, h.society, "Chitra", nil)
	add := func(resident uuid.UUID, share int, from string) response {
		return h.admin.do("POST", path("units", unit, "/ownerships"), map[string]any{"resident_id": resident, "share_basis_points": share, "valid_from": from})
	}
	add(first, 6000, "2015-04-01").want(201)
	add(second, 5000, "2015-04-01").wantCode(422, "VALIDATION_FAILED") // 110 percent.
	add(second, 4000, "2015-04-01").want(201)
	add(second, 100, "2018-01-01").wantCode(409, "ALREADY_AN_OWNER")
	add(uuid.New(), 100, "2018-01-01").wantCode(422, "VALIDATION_FAILED")
	if got := data[unitView](h.admin.do("GET", path("units", unit), nil).want(200)); len(got.Ownerships) != 2 {
		t.Fatalf("the unit has %d owners, want 2", len(got.Ownerships))
	}

	transfer := func(on string, owners ...map[string]any) response {
		return h.admin.do("POST", path("units", unit, "/transfer"), map[string]any{"on": on, "owners": owners})
	}
	sale := map[string]any{"resident_id": buyer, "share_basis_points": 10000}
	transfer("2020-06-01", sale, map[string]any{"resident_id": first, "share_basis_points": 1}).wantCode(422, "VALIDATION_FAILED")
	transfer("2020-06-01", sale).want(200)
	transfer("2019-01-01", map[string]any{"resident_id": first}).wantCode(409, "LATER_OWNERSHIP")

	// By number or by the name of an owner of today. Anil has sold.
	for search, want := range map[string]int{"chit": 1, "a-1": 1, "anil": 0} {
		if got := data[[]created](h.admin.do("GET", h.at+"/units?search="+search, nil).want(200)); len(got) != want {
			t.Errorf("searching %q found %d units, want %d", search, len(got), want)
		}
	}

	history := data[[]ownershipView](h.admin.do("GET", path("units", unit, "/ownerships"), nil).want(200))
	if len(history) != 3 {
		t.Fatalf("the history has %d entries, want 3", len(history))
	}
	if o := history[0]; o.DisplayName != "Chitra" || o.ValidUntil != nil || o.ValidFrom != "2020-06-01" || o.VerificationStatus != "pending" {
		t.Errorf("the newest entry is %+v", o)
	}
	for _, o := range history[1:] {
		if o.ValidFrom != "2015-04-01" || o.ValidUntil == nil || *o.ValidUntil != "2020-06-01" {
			t.Errorf("an earlier entry changed: %+v", o)
		}
	}
	if got := data[unitView](h.admin.do("GET", path("units", unit), nil).want(200)); len(got.Ownerships) != 1 {
		t.Errorf("the unit has %d owners after the sale, want 1", len(got.Ownerships))
	}
	h.admin.do("POST", path("ownerships", history[1].ID, "/end"), map[string]any{"valid_until": day(0)}).wantCode(409, "ALREADY_ENDED")
	h.admin.do("POST", path("ownerships", history[0].ID, "/end"), map[string]any{"valid_until": "2020-05-01"}).wantCode(422, "VALIDATION_FAILED")

	for _, sql := range []string{
		`DELETE FROM property.ownerships`, `UPDATE property.ownerships SET valid_from = '2000-01-01'`,
		`UPDATE property.ownerships SET resident_id = '` + first.String() + `'`,
	} {
		if _, err := h.owner.Exec(t.Context(), sql); err == nil {
			t.Errorf("the database accepted %q", sql)
		}
	}
}

func TestOwnersSeeTheirUnitWhileTheyOwnIt(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	mine, other := h.unit(h.tenant, h.society, "A-1"), h.unit(h.tenant, h.society, "A-2")
	p, resident := h.neighbour("rita")
	tenant := h.resident(h.tenant, h.society, "Tenant", nil)
	h.lives(h.tenant, h.society, mine, tenant, h.boss)

	c := h.client()
	if got := data[me](c.login(p).want(200)); got.Context.Kind != "none" {
		t.Fatalf("someone without a unit entered %+v", got.Context)
	}
	id := data[created](h.admin.do("POST", path("units", mine, "/ownerships"), map[string]any{"resident_id": resident, "valid_from": "2020-01-01"}).want(201)).ID
	c.enter("society", &h.tenant, &h.society).want(404) // Not verified yet.
	h.admin.do("POST", path("ownerships", id, "/verify"), nil).want(204)
	h.admin.do("POST", path("ownerships", id, "/verify"), nil).wantCode(409, "NOT_WAITING")
	if got := data[me](c.enter("society", &h.tenant, &h.society).want(200)); fmt.Sprint(got.Roles) != "[resident]" {
		t.Fatalf("an owner has the roles %v", got.Roles)
	}

	if list := data[[]struct{ ID uuid.UUID }](c.do("GET", h.at+"/units", nil).want(200)); len(list) != 1 || list[0].ID != mine {
		t.Errorf("the owner sees the units %v", list)
	}
	got := data[unitView](c.do("GET", path("units", mine), nil).want(200))
	if got.HistoryVisible || len(got.Ownerships) != 1 || got.Ownerships[0].Email != nil {
		t.Errorf("the owner sees too much or too little: %+v", got)
	}
	if got.Occupancy == nil || got.Occupancy.Members != nil {
		t.Errorf("the owner sees who lives with the tenant: %+v", got.Occupancy)
	}
	c.do("GET", path("units", other), nil).wantCode(404, "NOT_FOUND")
	for _, p := range []string{path("units", mine, "/ownerships"), path("units", mine, "/occupancies"), h.at + "/buildings", h.at + "/residents"} {
		c.do("GET", p, nil).wantCode(403, "FORBIDDEN")
	}
	c.do("PATCH", path("units", mine), map[string]any{}).wantCode(403, "FORBIDDEN")

	h.admin.do("POST", path("ownerships", id, "/end"), map[string]any{"valid_until": day(1)}).want(204)
	c.do("GET", path("units", mine), nil).want(200) // Still the owner today.
	h.admin.do("POST", path("ownerships", id, "/end"), map[string]any{"valid_until": day(2)}).wantCode(422, "VALIDATION_FAILED")
	h.admin.do("POST", path("ownerships", id, "/end"), map[string]any{"valid_until": day(0)}).want(204)
	c.do("GET", path("units", mine), nil).wantCode(403, "FORBIDDEN")
	if got := data[me](c.do("GET", "/me", nil).want(200)); got.Context.Kind != "none" || len(got.Permissions) != 0 {
		t.Errorf("a former owner still has %+v", got)
	}
	if n := len(data[[]ownershipView](h.admin.do("GET", path("units", mine, "/ownerships"), nil).want(200))); n != 1 {
		t.Errorf("the history has %d entries, want 1", n)
	}
}

func TestOccupancyHistoryAndAccess(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	unit := h.unit(h.tenant, h.society, "A-1")
	rita, ritaID := h.neighbour("rita")
	tom, tomID := h.neighbour("tom")
	next, nextID := h.neighbour("nila")
	moveIn := func(from string, until any, members ...uuid.UUID) response {
		list := []map[string]any{}
		for i, m := range members {
			list = append(list, map[string]any{"resident_id": m, "relationship": map[bool]string{true: "primary", false: "spouse"}[i == 0]})
		}
		return h.admin.do("POST", path("units", unit, "/occupancies"), map[string]any{"occupancy_type": "rented", "valid_from": from, "valid_until": until, "members": list})
	}
	moveIn("2020-01-01", nil).wantCode(422, "VALIDATION_FAILED")
	first := data[created](moveIn("2020-01-01", nil, ritaID).want(201)).ID
	moveIn(day(0), nil, nextID).wantCode(409, "ALREADY_OCCUPIED")

	join := func(who uuid.UUID, relationship, from string) response {
		return h.admin.do("POST", path("occupancies", first, "/members"), map[string]any{"resident_id": who, "relationship": relationship, "valid_from": from})
	}
	join(tomID, "spouse", "2019-01-01").wantCode(422, "VALIDATION_FAILED")
	join(tomID, "primary", "2021-01-01").wantCode(409, "ALREADY_HAS_PRIMARY")
	member := data[created](join(tomID, "spouse", "2021-01-01").want(201)).ID
	join(tomID, "spouse", "2022-01-01").wantCode(409, "ALREADY_IN_HOUSEHOLD")

	r, tc := h.signIn(rita), h.signIn(tom)
	if got := data[unitView](r.do("GET", path("units", unit), nil).want(200)); len(got.Occupancy.Members) != 2 || got.Occupancy.Members[0].Email != nil {
		t.Errorf("the household looks wrong to its own member: %+v", got.Occupancy)
	}
	h.admin.do("POST", path("household-members", member, "/end"), map[string]any{"valid_until": day(0)}).want(204)
	tc.do("GET", path("units", unit), nil).want(403)
	r.do("GET", path("units", unit), nil).want(200)

	h.admin.do("POST", path("occupancies", first, "/end"), map[string]any{"valid_until": day(0)}).want(204)
	h.admin.do("POST", path("occupancies", first, "/end"), map[string]any{"valid_until": day(0)}).wantCode(409, "ALREADY_ENDED")
	join(tomID, "spouse", day(0)).wantCode(409, "ALREADY_ENDED")
	r.do("GET", path("units", unit), nil).want(403)

	// The next household moves in tomorrow and gets in then.
	moveIn(day(1), nil, nextID).want(201)
	c := h.client()
	c.login(next).want(200)
	c.enter("society", &h.tenant, &h.society).want(404)

	history := data[[]struct {
		ValidFrom  string  `json:"valid_from"`
		ValidUntil *string `json:"valid_until"`
		Members    []memberView
	}](h.admin.do("GET", path("units", unit, "/occupancies"), nil).want(200))
	if len(history) != 2 || history[1].ValidFrom != "2020-01-01" || *history[1].ValidUntil != day(0) || len(history[1].Members) != 2 {
		t.Errorf("the history was not kept: %+v", history)
	}
	if got := data[unitView](h.admin.do("GET", path("units", unit), nil).want(200)); got.Occupancy != nil {
		t.Errorf("the unit should be vacant today: %+v", got.Occupancy)
	}
}

func TestOneTransferWinsWhenTwoRace(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	unit := h.unit(h.tenant, h.society, "A-1")
	const n = 6
	buyers := make([]uuid.UUID, n)
	for i := range buyers {
		buyers[i] = h.resident(h.tenant, h.society, fmt.Sprintf("Buyer%d", i), nil)
	}
	var wg sync.WaitGroup
	for _, b := range buyers {
		wg.Go(func() {
			h.admin.do("POST", path("units", unit, "/transfer"), map[string]any{"on": "2024-01-01", "owners": []map[string]any{{"resident_id": b, "share_basis_points": 10000}}}).want(200)
		})
	}
	wg.Wait()
	if n := scalar[int](h.env, `SELECT count(*) FROM property.ownerships WHERE valid_until IS NULL`); n != 1 {
		t.Errorf("%d people own the whole unit", n)
	}
}

func TestRejectingAnOwnership(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	unit := h.unit(h.tenant, h.society, "A-1")
	p, resident := h.neighbour("rita")
	id := data[created](h.admin.do("POST", path("units", unit, "/ownerships"), map[string]any{"resident_id": resident, "valid_from": "2020-01-01"}).want(201)).ID
	type waiting struct {
		SubjectID uuid.UUID `json:"subject_id"`
		UnitID    uuid.UUID `json:"unit_id"`
		CanDecide bool      `json:"can_decide"`
	}
	list := data[[]waiting](h.admin.do("GET", "/approvals", nil).want(200))
	if len(list) != 1 || list[0] != (waiting{id, unit, true}) {
		t.Fatalf("waiting: %+v", list)
	}
	if got := data[[]waiting](h.staff("sam", "secretary").do("GET", "/approvals", nil).want(200)); len(got) != 0 {
		t.Errorf("the secretary cannot decide this but sees %+v", got)
	}
	h.admin.do("POST", path("ownerships", id, "/verify"), nil).want(204)
	c := h.signIn(p)
	c.do("GET", path("units", unit), nil).want(200)

	h.admin.do("POST", path("ownerships", id, "/reject"), map[string]any{"reason": " "}).wantCode(422, "VALIDATION_FAILED")
	h.admin.do("POST", path("ownerships", id, "/reject"), map[string]any{"reason": "Wrong flat"}).want(204)
	c.do("GET", path("units", unit), nil).want(403)
	got := data[[]ownershipView](h.admin.do("GET", path("units", unit, "/ownerships"), nil).want(200))
	if len(got) != 1 || got[0].VerificationStatus != "rejected" || got[0].RejectedReason == nil || *got[0].RejectedReason != "Wrong flat" {
		t.Errorf("the entry reads %+v", got)
	}
	h.admin.do("POST", path("ownerships", id, "/end"), map[string]any{"valid_until": day(0)}).wantCode(409, "REJECTED")
	// It no longer stands in the way of the right entry.
	h.admin.do("POST", path("units", unit, "/ownerships"), map[string]any{"resident_id": resident, "valid_from": "2020-01-01"}).want(201)
	if n := scalar[int](h.env, `SELECT count(*) FROM organization.approval_requests WHERE subject_id = $1`, id); n != 2 {
		t.Errorf("%d decisions were kept, want 2", n)
	}
}

func TestProofOfOwnership(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	unit := h.unit(h.tenant, h.society, "A-1")
	resident := h.resident(h.tenant, h.society, "Rita", nil)
	id := data[created](h.admin.do("POST", path("units", unit, "/ownerships"), map[string]any{"resident_id": resident, "valid_from": "2020-01-01"}).want(201)).ID
	proof := path("ownerships", id, "/proof")
	pdf := []byte("%PDF-1.7 the deed of flat A-1")

	h.admin.do("GET", proof, nil).want(404)
	h.admin.upload("PUT", proof, "deed.pdf", []byte("<html><script>alert(1)</script>")).wantCode(422, "VALIDATION_FAILED")
	h.admin.upload("PUT", proof, "deed.pdf", append([]byte("%PDF-1.7"), make([]byte, 10<<20)...)).wantCode(413, "BODY_TOO_LARGE")
	h.admin.do("PUT", proof, map[string]any{}).wantCode(400, "BAD_REQUEST")
	h.admin.upload("PUT", proof, "old.pdf", []byte("%PDF-1.7 wrong")).want(204)
	h.admin.upload("PUT", proof, `C:\scans\deed "of" A-1.exe`, pdf).want(204)

	h.work() // The check for viruses.
	link := data[struct {
		URL      string `json:"url"`
		FileName string `json:"file_name"`
	}](h.admin.do("GET", proof, nil).want(200))
	if link.FileName != "deed of A-1.pdf" {
		t.Errorf("the file is called %q", link.FileName)
	}
	fetch := func(url string) (*http.Response, []byte) {
		req, err := http.NewRequestWithContext(t.Context(), "GET", url, nil)
		must(t, err)
		res, err := http.DefaultClient.Do(req)
		must(t, err)
		defer func() { _ = res.Body.Close() }()
		b, err := io.ReadAll(res.Body)
		must(t, err)
		return res, b
	}
	if !strings.Contains(link.URL, "X-Amz-Expires=60&") {
		t.Errorf("the link does not end after a minute: %s", link.URL)
	}
	res, body := fetch(link.URL)
	if res.StatusCode != 200 || !bytes.Equal(body, pdf) || !strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment") {
		t.Errorf("the link gave %d %v %q", res.StatusCode, res.Header, body)
	}
	if res, _ := fetch(strings.Split(link.URL, "?")[0]); res.StatusCode != 403 {
		t.Errorf("without its signature the address gives %d, want 403", res.StatusCode)
	}

	// The secretary sees that there is a document, but not the document.
	secretary := h.staff("sam", "secretary")
	if got := data[[]ownershipView](secretary.do("GET", path("units", unit, "/ownerships"), nil).want(200)); got[0].ProofFileName == nil {
		t.Error("the secretary cannot tell that there is a document")
	}
	secretary.do("GET", proof, nil).wantCode(403, "FORBIDDEN")

	h.admin.do("POST", path("ownerships", id, "/verify"), nil).want(204)
	h.admin.upload("PUT", proof, "deed.pdf", pdf).wantCode(409, "ALREADY_DECIDED")
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE action = 'property.ownership.open_proof' AND outcome = 'success'`); n != 1 {
		t.Errorf("opening the document was recorded %d times, want 1", n)
	}
}

type residentView struct {
	ID          uuid.UUID
	DisplayName string `json:"display_name"`
	Email       *string
	Login       string
	Version     int
	Units       []struct {
		Relation string
		Current  bool
	}
}

func TestResidents(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	add := func(body map[string]any) response { return h.admin.do("POST", h.at+"/residents", body) }
	h.admin.header.Set("Idempotency-Key", "k")
	body := map[string]any{"kind": "person", "display_name": " Rita Rao ", "email": "rita@example.com"}
	id := data[created](add(body).want(201)).ID
	if again := data[created](add(body).want(201)).ID; again != id {
		t.Error("a repeated request made a second person")
	}
	h.admin.header.Del("Idempotency-Key")
	add(map[string]any{"kind": "person", "display_name": "", "email": "nonsense"}).wantCode(422, "VALIDATION_FAILED")
	firm := data[created](add(map[string]any{"kind": "organisation", "display_name": "Bright Homes LLP", "email": "office@bright.test"}).want(201)).ID
	child := data[created](add(map[string]any{"kind": "person", "display_name": "Ria Rao"}).want(201)).ID

	if got := data[[]residentView](h.admin.do("GET", h.at+"/residents?search=RAO", nil).want(200)); len(got) != 2 || got[0].DisplayName != "Ria Rao" {
		t.Errorf("searching found %+v", got)
	}
	r := h.admin.do("GET", h.at+"/residents?limit=2", nil).want(200)
	if rest := data[[]residentView](h.admin.do("GET", h.at+"/residents?limit=2&cursor="+nextCursor(r), nil).want(200)); len(rest) != 1 || rest[0].ID != id {
		t.Errorf("the second page holds %+v", rest)
	}

	change := map[string]any{"display_name": "Rita Rao", "email": "rita.rao@example.com", "phone": "+91 1", "version": 1}
	h.admin.do("PATCH", path("residents", id), change).want(204)
	h.admin.do("PATCH", path("residents", id), change).wantCode(409, "STALE_VERSION")
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE metadata::text ILIKE '%rao%'`); n != 0 {
		t.Error("the trail holds personal details of a resident")
	}

	invite := func(id uuid.UUID) response { return h.admin.do("POST", path("residents", id, "/invitation"), nil) }
	invite(firm).wantCode(409, "NOT_A_PERSON")
	invite(child).wantCode(409, "NO_EMAIL")
	invite(id).want(204)
	invite(id).want(204) // They lost the first email.
	view := func(id uuid.UUID) residentView {
		return data[residentView](h.admin.do("GET", path("residents", id), nil).want(200))
	}
	if got := view(id); got.Login != "invited" {
		t.Errorf("the login is %q", got.Login)
	}
	h.work()
	h.client().do("POST", "/auth/password/reset", map[string]string{"token": h.mail.lastLink(t), "password": password}).want(204)
	invite(id).wantCode(409, "ALREADY_HAS_LOGIN")

	unit := h.unit(h.tenant, h.society, "A-1")
	h.lives(h.tenant, h.society, unit, id, h.boss)
	if got := view(id); got.Login != "active" || len(got.Units) != 1 || !got.Units[0].Current || got.Units[0].Relation != "primary" {
		t.Errorf("the person reads %+v", got)
	}
	c := h.signIn(person{Email: "rita.rao@example.com"})
	c.do("GET", path("units", unit), nil).want(200)

	twin := data[created](add(map[string]any{"kind": "person", "display_name": "Rita Again", "email": "rita.rao@example.com"}).want(201)).ID
	invite(twin).wantCode(409, "LOGIN_IN_USE")

	h.admin.do("DELETE", path("residents", id, "/login"), nil).want(204)
	c.do("GET", path("units", unit), nil).want(403)
	if got := view(id); got.Login != "none" {
		t.Errorf("the login is %q", got.Login)
	}

	treasurer := h.staff("tara", "treasurer")
	treasurer.do("GET", h.at+"/residents", nil).wantCode(403, "FORBIDDEN")
	h.staff("sam", "secretary").do("POST", h.at+"/residents", map[string]any{}).wantCode(403, "FORBIDDEN")
}

func TestOneLoginInManyPlaces(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	other := h.addTenant("bravo")
	sun := h.addSociety(other, "sun")
	p, here := h.neighbour("rita")
	there := h.resident(other, sun, "Rita", &p)
	for _, code := range []string{"A-1", "A-2"} {
		h.owns(h.tenant, h.society, h.unit(h.tenant, h.society, code), here, h.boss)
	}
	h.lives(other, sun, h.unit(other, sun, "S-1"), there, h.boss)

	c := h.signIn(p)
	if n := len(data[[]map[string]any](c.do("GET", "/me/contexts", nil).want(200))); n != 2 {
		t.Fatalf("got %d workspaces, want 2", n)
	}
	for _, place := range []struct {
		tenant, society uuid.UUID
		units           int
	}{{h.tenant, h.society, 2}, {other, sun, 1}} {
		c.enter("society", &place.tenant, &place.society).want(200)
		if n := len(data[[]map[string]any](c.do("GET", path("societies", place.society, "/units"), nil).want(200))); n != place.units {
			t.Errorf("sees %d units, want %d", n, place.units)
		}
	}
	c.do("GET", h.at+"/units", nil).want(404)
}
