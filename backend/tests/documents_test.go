package tests

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type documentView struct {
	ID        uuid.UUID
	Title     string
	Audience  string
	Status    string
	Sensitive bool
	Version   int
	File      *struct {
		Number   int
		FileName string `json:"file_name"`
		Scan     string
	}
	Versions []struct{ Number int }
	Readers  []struct {
		Name   string
		Number int
	}
}

type link struct {
	URL      string `json:"url"`
	FileName string `json:"file_name"`
}

// share puts a document with one file into the library.
func (h home) share(title, audience string, more ...object) uuid.UUID {
	h.t.Helper()
	id := data[created](h.admin.do("POST", h.at+"/documents", with(object{"title": title, "category": "rules", "audience": audience, "sensitive": false}, more...)).want(201)).ID
	h.admin.upload("POST", path("documents", id, "/versions"), title+".pdf", []byte("%PDF-1.7 "+title)).want(204)
	return id
}

func shownDocuments(r response) string {
	out := []string{}
	for _, d := range data[[]documentView](r) {
		out = append(out, d.Title)
	}
	return strings.Join(out, ", ")
}

func TestDocumentsAreForTheirAudience(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	rita, _ := h.participant("rita")
	omanaPerson, omanaID := h.neighbour("omana")
	h.owns(h.tenant, h.society, h.unit(h.tenant, h.society, "O-1"), omanaID, h.boss)
	omana := h.signIn(omanaPerson)
	carl := h.staff("carl", "committee_member")
	secretary := h.staff("sam", "secretary")
	guard := h.staff("gary", "accountant")

	shared := map[string]uuid.UUID{}
	for _, audience := range []string{"everyone", "owners", "committee", "office"} {
		shared[audience] = h.share("For "+audience, audience)
	}
	h.work()
	readers := []struct {
		name string
		c    *client
		sees string
	}{
		{"resident", rita, "everyone"},
		{"accountant", guard, "everyone"},
		{"owner", omana, "everyone owners"},
		{"committee", carl, "everyone owners committee"},
		{"secretary", secretary, "everyone owners committee office"},
	}
	for _, r := range readers {
		list := shownDocuments(r.c.do("GET", h.at+"/documents", nil).want(200))
		for audience, id := range shared {
			want := 404
			if strings.Contains(r.sees, audience) {
				want = 200
			}
			if strings.Contains(list, "For "+audience) != (want == 200) {
				t.Errorf("%s: the list is %q", r.name, list)
			}
			r.c.do("GET", path("documents", id), nil).want(want)
			r.c.do("GET", path("documents", id, "/download-url"), nil).want(want)
		}
	}
	// Reading is all that most may do.
	for _, c := range []*client{rita, omana, carl} {
		c.do("POST", h.at+"/documents", object{"title": "x", "category": "rules", "audience": "everyone", "sensitive": false}).want(403)
		c.do("PATCH", path("documents", shared["everyone"]), object{}).want(403)
		c.upload("POST", path("documents", shared["everyone"], "/versions"), "x.pdf", []byte("%PDF-1.7 x")).want(403)
		c.do("POST", path("documents", shared["everyone"], "/withdraw"), object{"reason": "x"}).want(403)
		if got := data[documentView](c.do("GET", path("documents", shared["everyone"]), nil).want(200)); got.Versions != nil || got.Readers != nil {
			t.Errorf("a reader sees %+v", got)
		}
	}

	// A narrower audience applies at once, also to someone who kept the address.
	id := shared["everyone"]
	h.admin.do("PATCH", path("documents", id), object{"title": "For everyone", "category": "rules", "audience": "office", "sensitive": false, "version": 1}).wantCode(409, "STALE_VERSION")
	h.admin.do("PATCH", path("documents", id), object{"title": "For everyone", "category": "rules", "audience": "office", "sensitive": false, "version": 2}).want(204)
	rita.do("GET", path("documents", id, "/download-url"), nil).want(404)

	// The society next door shares nothing with this one.
	other := h.addSociety(h.tenant, "palm")
	stranger := h.signIn(h.societyPerson("stella", h.tenant, other, "society_admin"))
	stranger.do("GET", path("documents", shared["owners"]), nil).want(404)
	stranger.do("GET", path("documents", shared["owners"], "/download-url"), nil).want(404)
	stranger.do("GET", h.at+"/documents", nil).want(404)
}

func TestVersionsOfADocument(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	rita, _ := h.participant("rita")

	// Nobody sees a document before its file arrived.
	id := data[created](h.admin.do("POST", h.at+"/documents", object{"title": "By-laws", "category": "rules", "audience": "everyone", "sensitive": true}).want(201)).ID
	at := path("documents", id)
	if got := shownDocuments(rita.do("GET", h.at+"/documents", nil).want(200)); got != "" {
		t.Errorf("the resident sees %q", got)
	}
	rita.do("GET", at, nil).want(404)
	if got := shownDocuments(h.admin.do("GET", h.at+"/documents", nil).want(200)); got != "By-laws" {
		t.Errorf("the office sees %q", got)
	}
	h.admin.do("GET", at+"/download-url", nil).want(404)
	h.admin.upload("POST", at+"/versions", "bylaws.exe", []byte("MZ")).want(422)
	h.admin.upload("POST", at+"/versions", "bylaws 2020.pdf", []byte("%PDF-1.7 old")).want(204)
	rita.do("GET", at+"/download-url", nil).wantCode(409, "FILE_WAITING")
	h.work()

	fetch := func(c *client, query string) string {
		t.Helper()
		l := data[link](c.do("GET", at+"/download-url"+query, nil).want(200))
		if l.FileName == "" || !strings.Contains(l.URL, "X-Amz-Expires=60") {
			t.Errorf("the link is %+v", l)
		}
		answer, err := http.Get(l.URL)
		must(t, err)
		defer func() { _ = answer.Body.Close() }()
		body, err := io.ReadAll(answer.Body)
		must(t, err)
		// The bytes are never public: without the signature the storage refuses.
		bare, _, _ := strings.Cut(l.URL, "?")
		refused, err := http.Get(bare)
		must(t, err)
		_ = refused.Body.Close()
		if refused.StatusCode != 403 {
			t.Errorf("the address without a signature answers %d", refused.StatusCode)
		}
		return string(body)
	}
	if got := fetch(rita, ""); got != "%PDF-1.7 old" {
		t.Errorf("got %q", got)
	}
	h.admin.upload("POST", at+"/versions", "bylaws 2026.pdf", []byte("%PDF-1.7 new")).want(204)
	h.work()
	if got := fetch(rita, ""); got != "%PDF-1.7 new" {
		t.Errorf("got %q", got)
	}
	rita.do("GET", at+"/download-url?version=1", nil).want(404)
	if got := fetch(h.admin, "?version=1"); got != "%PDF-1.7 old" {
		t.Errorf("got %q", got)
	}
	h.admin.do("GET", at+"/download-url?version=3", nil).want(404)
	h.admin.do("GET", at+"/download-url?version=x", nil).want(400)

	// It is sensitive, so everyone who opened it is on record.
	got := data[documentView](h.admin.do("GET", at, nil).want(200))
	if len(got.Versions) != 2 || len(got.Readers) != 3 || got.Readers[0].Name != "asha" || got.Readers[0].Number != 1 || got.Readers[1].Name != "rita" || got.Readers[1].Number != 2 {
		t.Errorf("the office sees %+v", got)
	}

	h.admin.do("POST", at+"/withdraw", object{"reason": ""}).want(422)
	h.admin.do("POST", at+"/withdraw", object{"reason": "Out of date"}).want(204)
	h.admin.do("POST", at+"/withdraw", object{"reason": "Again"}).wantCode(409, "WITHDRAWN")
	h.admin.upload("POST", at+"/versions", "x.pdf", []byte("%PDF-1.7 x")).wantCode(409, "WITHDRAWN")
	rita.do("GET", at, nil).want(404)
	rita.do("GET", at+"/download-url", nil).want(404)
	if got := shownDocuments(rita.do("GET", h.at+"/documents?withdrawn=true", nil).want(200)); got != "" {
		t.Errorf("the resident finds the withdrawn %q", got)
	}
	if got := shownDocuments(h.admin.do("GET", h.at+"/documents?withdrawn=true", nil).want(200)); got != "By-laws" {
		t.Errorf("the office finds %q", got)
	}
	h.admin.do("POST", at+"/restore", nil).want(204)
	h.admin.do("POST", at+"/restore", nil).wantCode(409, "NOT_WITHDRAWN")
	rita.do("GET", at, nil).want(200)

	if n := shownDocuments(h.admin.do("GET", h.at+"/documents?search=LAWS&category=rules", nil).want(200)); n != "By-laws" {
		t.Errorf("the search finds %q", n)
	}
	if n := shownDocuments(h.admin.do("GET", h.at+"/documents?category=plans", nil).want(200)); n != "" {
		t.Errorf("among the plans is %q", n)
	}
	if _, err := h.owner.Exec(t.Context(), `DELETE FROM documents.document_versions`); err == nil {
		t.Error("a version was deleted")
	}
}

func TestAFileWithAVirusStaysClosed(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	rita, _ := h.participant("rita")
	id := data[created](h.admin.do("POST", h.at+"/documents", object{"title": "Form", "category": "forms", "audience": "everyone", "sensitive": false}).want(201)).ID
	h.admin.upload("POST", path("documents", id, "/versions"), "form.pdf", []byte("%PDF-1.7 EICAR-STANDARD-ANTIVIRUS-TEST-FILE")).want(204)
	h.work()
	for _, c := range []*client{rita, h.admin} {
		c.do("GET", path("documents", id, "/download-url"), nil).wantCode(409, "FILE_INFECTED")
	}
	if got := data[documentView](rita.do("GET", path("documents", id), nil).want(200)); got.File.Scan != "infected" {
		t.Errorf("it is %+v", got.File)
	}
	if list := inbox(h.admin); len(list) != 1 || !strings.Contains(list[0].Title, "holds a virus") {
		t.Errorf("the person who added it was told %+v", list)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE action = 'documents.file.infected' AND metadata ->> 'found' = 'Eicar-Test-Signature'`); n != 1 {
		t.Errorf("%d records of the virus", n)
	}

	// A scanner that finds no file, or does not answer, opens nothing.
	h.admin.upload("POST", path("documents", id, "/versions"), "form.pdf", []byte("%PDF-1.7 fine")).want(204)
	h.exec(`UPDATE documents.files SET storage_key = 'gone' WHERE scan = 'waiting'`)
	event := scalar[uuid.UUID](h.env, `SELECT id FROM integrations.outbox_events WHERE event_type = 'document.scan' AND processed_at IS NULL`)
	if h.runner.Handle(t.Context(), event, false) == nil {
		t.Error("the failure was hidden from the queue")
	}
	rita.do("GET", path("documents", id, "/download-url"), nil).wantCode(409, "FILE_WAITING")
}

func TestHowLongRecordsAreKept(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.records(h.tenant, h.society, h.boss)
	h.exec(`DELETE FROM documents.retention_periods`)
	at := h.at + "/retention"
	type view struct {
		VisitorMonths int `json:"visitor_months"`
		AccountMonths int `json:"account_months"`
		Older         struct{ Visits, Incidents, Tickets, Journals int }
		UpdatedAt     *string `json:"updated_at"`
	}
	if got := data[view](h.admin.do("GET", at, nil).want(200)); got.VisitorMonths != 12 || got.AccountMonths != 96 || got.UpdatedAt != nil || got.Older.Visits != 0 {
		t.Errorf("the usual periods: %+v", got)
	}
	h.exec(`UPDATE security.visits SET created_at = now() - interval '7 months'`)
	periods := object{"visitor_months": 6, "incident_months": 36, "maintenance_months": 36, "account_months": 96}
	h.admin.do("PUT", at, with(periods, object{"visitor_months": 0})).want(422)
	h.admin.do("PUT", at, periods).want(204)
	if got := data[view](h.admin.do("GET", at, nil).want(200)); got.VisitorMonths != 6 || got.Older.Visits != 1 || got.UpdatedAt == nil {
		t.Errorf("after the change: %+v", got)
	}
	h.work()
	must(t, h.db.SystemTx(t.Context(), func(q queries) error { return h.jobs.Sweep(t.Context(), q) }))
	if n := scalar[int](h.env, `SELECT count(*) FROM security.visits`); n != 1 {
		t.Error("something was deleted before the periods are confirmed")
	}
	h.staff("sam", "secretary").do("GET", at, nil).want(403)
}
