package tests

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

type report struct {
	Saved        bool
	Rows         int
	ProblemCount int `json:"problem_count"`
	Problems     []struct {
		Row     int
		Column  string
		Message string
	}
	Brings map[string]int64
	RunID  *uuid.UUID `json:"run_id"`
}

func (r report) mistakes() string {
	out := []string{}
	for _, p := range r.Problems {
		out = append(out, fmt.Sprintf("%d %s: %s", p.Row, p.Column, p.Message))
	}
	return strings.Join(out, "\n")
}

func (c *client) csv(path string, lines ...string) response {
	c.e.t.Helper()
	return c.upload("POST", path, "table.csv", []byte(strings.Join(lines, "\n")))
}

func TestUploadsOfARegister(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	at := "/societies/" + h.society.String() + "/uploads/"
	before := h.unit(h.tenant, h.society, "T-1")
	office := h.staff("anita", "society_admin")

	// A check changes nothing, and lists everything that is wrong.
	bad := data[report](office.csv(at+"units?save=true", "Building,Unit,Floor,Type,Area sq ft",
		"Rose,R-1,0,flat,1000", "Rose,r-1,1,flat,", "T,T-1,1,palace,-3", ",R-3,900,shop,x").want(200))
	if bad.Saved || bad.ProblemCount != 7 {
		t.Errorf("got %d mistakes:\n%s", bad.ProblemCount, bad.mistakes())
	}
	units := []string{"Building,Unit,Floor,Type,Area sq ft", "Rose,R-1,Ground,flat,1000", "Rose,R-2,1,flat,1000", "Rose,S-1,0,shop,"}
	if got := data[report](office.csv(at+"units", units...).want(200)); got.Saved || got.ProblemCount > 0 || got.Brings["units"] != 3 || got.Brings["buildings"] != 1 {
		t.Errorf("the check says %+v", got)
	}
	count := func(table string) int {
		return scalar[int](h.env, `SELECT count(*)::int FROM `+table+` WHERE society_id = $1`, h.society)
	}
	if n := count("property.units"); n != 1 {
		t.Fatalf("a check left %d units", n)
	}

	// Saving twice with the same key saves once.
	office.header.Set("Idempotency-Key", "units-1")
	for range 2 {
		if got := data[report](office.csv(at+"units?save=true", units...).want(200)); !got.Saved {
			t.Errorf("not saved: %+v", got)
		}
	}
	office.header.Del("Idempotency-Key")
	if n := count("property.units"); n != 4 {
		t.Errorf("there are %d units", n)
	}
	if area := scalar[string](h.env, `SELECT area_sq_m::text FROM property.units WHERE society_id = $1 AND code = 'R-1'`, h.society); area != "92.90" {
		t.Errorf("1000 square feet are %s square metres", area)
	}

	// People: Omana owns R-1 and R-2 and lives in R-1 with Oscar. A company owns the shop.
	_, known := h.neighbour("kiran")
	h.exec(`UPDATE resident.residents SET phone = '+91 98765 43210' WHERE id = $1`, known)
	knownName := scalar[string](h.env, `SELECT display_name FROM resident.residents WHERE id = $1`, known)
	h.owns(h.tenant, h.society, before, known, h.boss)
	bad = data[report](office.csv(at+"people", "Unit,Name,Email,Phone,Owner,Lives here,Relationship,Share %,Since",
		"X-9,Ann,,,yes,no,,,", "R-1,,,,yes,no,,,", "R-1,Bob,bob,12,yes,no,,60,", "R-1,Cid,,,yes,,,60,", "R-1,Dee,,,no,no,,,",
		"T-1,Eve,,,yes,,,,", "R-2,Fay,,,,yes,main contact,,", "R-2,Gus,,,,yes,main contact,,", "R-2,Hal,,,,yes,cousin,,31/12/2990").want(200))
	if bad.ProblemCount != 10 {
		t.Errorf("got %d mistakes:\n%s", bad.ProblemCount, bad.mistakes())
	}
	people := []string{
		"Unit,Name,Email,Phone,Owner,Lives here,Relationship,Share %,Since,Company",
		"R-1,Omana Pillai,omana@example.test,,yes,yes,,50,01/04/2020,",
		"R-1,Oscar Pillai,,99999 00001,yes,yes,spouse,50,01/04/2021,",
		"R-2,omana pillai,OMANA@example.test,,yes,no,,,,",
		"R-2," + knownName + ",,9876543210,,yes,,,,",
		"S-1,Corner Trading,,,yes,yes,,,,yes",
	}
	office.csv(at+"people?save=true", people...).want(422)
	got := data[report](office.csv(at+"people?save=true&owners_checked=true", people...).want(200))
	if !got.Saved || got.Brings["people"] != 3 || got.Brings["known"] != 1 || got.Brings["owners"] != 4 || got.Brings["households"] != 3 {
		t.Errorf("got %+v\n%s", got, got.mistakes())
	}
	homes := scalar[string](h.env, `SELECT string_agg(u.code || ' ' || o.occupancy_type || ' ' || r.display_name || ' ' || m.valid_from, ', ' ORDER BY u.code)
		FROM property.household_members m JOIN property.occupancies o ON o.id = m.occupancy_id JOIN property.units u ON u.id = o.unit_id
		JOIN resident.residents r ON r.id = m.resident_id WHERE m.relationship = 'primary' AND m.society_id = $1`, h.society)
	today := day(0)
	if want := "R-1 owner_occupied Omana Pillai 2020-04-01, R-2 rented " + knownName + " " + today + ", S-1 commercial Corner Trading " + today; homes != want {
		t.Errorf("households: %s, want %s", homes, want)
	}
	if n := scalar[int](h.env, `SELECT count(*)::int FROM property.ownerships WHERE society_id = $1 AND verification_status = 'verified'`, h.society); n != 5 {
		t.Errorf("%d owners count as checked", n)
	}
	if again := data[report](office.csv(at+"people", people...).want(200)); again.ProblemCount != 6 {
		t.Errorf("the same file again has %d mistakes:\n%s", again.ProblemCount, again.mistakes())
	}

	// Vehicles go to the main contact unless the row names someone.
	bad = data[report](office.csv(at+"vehicles", "Unit,Registration,Kind,Person", "R-1,,car,", "R-1,KA 1,car,Nobody", "R-1,ka-1,car,", "T-1,KA 2,tank,", "R-9,KA 3,car,").want(200))
	if bad.ProblemCount != 5 {
		t.Errorf("got %d mistakes:\n%s", bad.ProblemCount, bad.mistakes())
	}
	vehicles := []string{"Unit,Registration,Kind,Person", "R-1,ka 01 ab 1234,car,", "R-1,KA01AB1235,scooter,Oscar Pillai", "R-2,,cycle,"}
	if got := data[report](office.csv(at+"vehicles?save=true", vehicles...).want(200)); !got.Saved || got.Brings["vehicles"] != 3 {
		t.Errorf("got %+v\n%s", got, got.mistakes())
	}
	if again := data[report](office.csv(at+"vehicles", vehicles[:3]...).want(200)); again.ProblemCount != 2 {
		t.Errorf("the plates were accepted twice: %s", again.mistakes())
	}
	if n := scalar[int](h.env, `SELECT count(*)::int FROM audit.audit_events WHERE society_id = $1 AND action LIKE 'intake.%.save'`, h.society); n != 3 {
		t.Errorf("%d uploads are in the activity log", n)
	}

	// Everyone with an address and no login gets an invitation, once.
	type invited struct {
		Invited int
		Skipped []any
		Next    *string
	}
	path := "/societies/" + h.society.String() + "/residents/invitations"
	for i, want := range []int{1, 0} {
		if got := data[invited](office.do("POST", path, object{}).want(200)); got.Invited != want || got.Next != nil || len(got.Skipped) > 0 {
			t.Errorf("round %d: %+v", i, got)
		}
	}

	// Someone who may not check owners cannot bring them in, and a guard nothing at all.
	h.staff("gita", "gate_guard").csv(at+"units", units...).want(403)
	office.upload("POST", at+"units", "units.pdf", []byte("%PDF-1.7\x00")).want(422)
	office.upload("POST", at+"units", "units.csv", make([]byte, 5<<20+1)).want(413)
}

func TestLargeUpload(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	at := "/societies/" + h.society.String() + "/uploads/"
	office := h.staff("anita", "society_admin")
	units, people, vehicles := []string{"Building,Unit,Floor"}, []string{"Unit,Name,Phone,Owner,Lives here"}, []string{"Unit,Registration"}
	for i := range 3000 {
		units = append(units, fmt.Sprintf("B%d,U-%d,%d", i%20, i, i%30))
		people = append(people, fmt.Sprintf("U-%d,Person %d,98%08d,yes,yes", i, i, i))
		vehicles = append(vehicles, fmt.Sprintf("U-%d,KA%d", i, i))
	}
	for _, step := range []struct {
		kind  string
		lines []string
	}{{"units?save=true", units}, {"people?save=true&owners_checked=true", people}, {"vehicles?save=true", vehicles}} {
		start := time.Now()
		if got := data[report](office.csv(at+step.kind, step.lines...).want(200)); !got.Saved {
			t.Fatalf("%s: %s", step.kind, got.mistakes())
		}
		if took := time.Since(start); took > 15*time.Second {
			t.Errorf("%s took %s", step.kind, took)
		} else {
			t.Logf("%s took %s", step.kind, took)
		}
	}
}

func TestUploadOfUnpaidDues(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.unit(h.tenant, h.society, "D-1")
	h.unit(h.tenant, h.society, "D-2")
	path := h.of("uploads/dues")
	bad := data[report](h.accountant.csv(path+"?save=true", "Unit,To pay", "D-1,-100", "D-2,", "D-2,10", "D-3,5").want(200))
	if bad.Saved || bad.ProblemCount != 4 {
		t.Errorf("got %d mistakes:\n%s", bad.ProblemCount, bad.mistakes())
	}
	h.accountant.csv(path, "Unit,To pay", "D-1,0").want(422)
	got := data[report](h.accountant.csv(path+"?save=true&issue_on="+iso(h.start), "Unit,To pay", `D-1,"1,250.50"`, "D-2,0").want(200))
	if !got.Saved || got.RunID == nil || got.Brings["bills"] != 1 || got.Brings["total_minor"] != 125_050 {
		t.Fatalf("got %+v", got)
	}
	owed := func() int {
		return scalar[int](h.env, `SELECT COALESCE(sum(l.change_minor), 0)::int FROM finance.ledger l JOIN finance.accounts a ON a.id = l.account_id WHERE a.purpose = 'opening' AND a.book_id = $1`, h.book)
	}
	before := owed()
	h.send(*got.RunID)
	if change := owed() - before; change != -125_050 && change != 125_050 {
		t.Errorf("opening balances moved by %d after the approval", change)
	}
	h.signIn(h.societyPerson("gita", h.tenant, h.society, "gate_guard")).csv(path, "Unit,To pay", "D-1,1").want(403)
}
