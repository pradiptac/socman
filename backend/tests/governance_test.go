package tests

import (
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// participant is a resident of the society who is signed in.
func (h home) participant(name string) (*client, uuid.UUID) {
	h.t.Helper()
	p, id := h.neighbour(name)
	h.lives(h.tenant, h.society, h.unit(h.tenant, h.society, "R-"+name), id, h.boss)
	return h.signIn(p), id
}

func TestCommitteeTermsAreKept(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	id := data[created](h.admin.do("POST", h.at+"/committees", map[string]any{"name": "Managing committee"}).want(201)).ID
	h.admin.do("POST", h.at+"/committees", map[string]any{"name": "Managing committee"}).wantCode(422, "VALIDATION_FAILED")
	anil, bela := h.resident(h.tenant, h.society, "Anil", nil), h.resident(h.tenant, h.society, "Bela", nil)
	start := func(who uuid.UUID, position, from string, until any) response {
		return h.admin.do("POST", path("committees", id, "/members"), map[string]any{"resident_id": who, "position": position, "valid_from": from, "valid_until": until})
	}
	start(anil, "president", "2020-04-01", "2022-04-01").want(201)
	start(bela, "president", "2021-04-01", nil).wantCode(409, "POSITION_TAKEN")
	term := data[created](start(bela, "president", "2022-04-01", nil).want(201)).ID
	start(bela, "member", "2023-04-01", nil).wantCode(409, "ALREADY_A_MEMBER")
	start(anil, "member", "2022-04-01", nil).want(201)
	start(anil, "king", "2022-04-01", nil).wantCode(422, "VALIDATION_FAILED")

	type termView struct {
		Current    bool
		ValidUntil *string `json:"valid_until"`
	}
	type view struct {
		Status string
		Terms  []termView
	}
	resident, _ := h.participant("rita")
	got := data[view](resident.do("GET", path("committees", id), nil).want(200))
	current := 0
	for _, term := range got.Terms {
		if term.Current {
			current++
		}
	}
	if len(got.Terms) != 3 || current != 2 {
		t.Errorf("got %d terms, %d of them current: %+v", len(got.Terms), current, got.Terms)
	}
	resident.do("POST", path("committees", id, "/members"), map[string]any{}).wantCode(403, "FORBIDDEN")

	end := func(on string) response {
		return h.admin.do("POST", path("committee-members", term, "/end"), map[string]any{"valid_until": on})
	}
	end("2021-01-01").wantCode(422, "VALIDATION_FAILED")
	end(day(0)).want(204)
	end(day(0)).wantCode(409, "ALREADY_ENDED")

	dissolve := map[string]any{"name": "Managing committee", "purpose": nil, "status": "dissolved", "version": 1}
	h.admin.do("PATCH", path("committees", id), dissolve).want(204)
	h.admin.do("PATCH", path("committees", id), dissolve).wantCode(409, "DISSOLVED")
	start(bela, "treasurer", day(0), nil).wantCode(409, "DISSOLVED")
	got = data[view](h.admin.do("GET", path("committees", id), nil).want(200))
	if got.Status != "dissolved" || len(got.Terms) != 3 || slices.ContainsFunc(got.Terms, func(x termView) bool { return x.Current || x.ValidUntil == nil }) {
		t.Errorf("after dissolving: %+v", got)
	}
	if _, err := h.owner.Exec(t.Context(), `DELETE FROM organization.committee_members`); err == nil {
		t.Error("the database let go of a term")
	}
}

func TestMeetingsAndMinutes(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	committee := data[created](h.admin.do("POST", h.at+"/committees", map[string]any{"name": "Managing committee"}).want(201)).ID
	schedule := func(kind string, committee any, at time.Time) response {
		return h.admin.do("POST", h.at+"/meetings", map[string]any{"kind": kind, "committee_id": committee, "title": "Budget", "starts_at": at, "agenda": []string{"Accounts", "Lift repair"}})
	}
	past := time.Now().Add(-time.Hour)
	schedule("committee", nil, past).wantCode(422, "VALIDATION_FAILED")
	schedule("general", committee, past).wantCode(422, "VALIDATION_FAILED")
	closed := data[created](schedule("committee", committee, past).want(201)).ID
	open := data[created](schedule("general", nil, past).want(201)).ID
	later := data[created](schedule("general", nil, time.Now().Add(48*time.Hour)).want(201)).ID

	resident, _ := h.participant("rita")
	list := data[[]created](resident.do("GET", h.at+"/meetings", nil).want(200))
	if !slices.Equal(list, []created{{later}, {open}}) {
		t.Errorf("a resident sees %v", list)
	}
	resident.do("GET", path("meetings", closed), nil).wantCode(404, "NOT_FOUND")
	h.staff("mina", "committee_member").do("GET", path("meetings", closed), nil).want(200)

	minutes := func(id uuid.UUID, text string) response {
		return h.admin.do("POST", path("meetings", id, "/minutes"), map[string]any{"body": text})
	}
	minutes(later, "Too early").wantCode(409, "NOT_STARTED")
	minutes(open, "The accounts were rejected.").want(204)
	minutes(open, "The accounts were passed.").want(204)
	got := data[struct {
		Status  string
		Agenda  []string
		Minutes []struct {
			Revision int
			Body     string
		}
	}](resident.do("GET", path("meetings", open), nil).want(200))
	if got.Status != "held" || len(got.Agenda) != 2 || len(got.Minutes) != 2 || got.Minutes[0].Revision != 2 || got.Minutes[1].Body != "The accounts were rejected." {
		t.Errorf("the meeting reads %+v", got)
	}
	if _, err := h.owner.Exec(t.Context(), `UPDATE organization.meeting_minutes SET body = 'x'`); err == nil {
		t.Error("the database let the minutes change")
	}

	change := map[string]any{"title": "Budget and lift", "starts_at": time.Now().Add(72 * time.Hour), "venue": "Clubhouse", "agenda": []string{"Lift"}, "version": 1}
	h.admin.do("PATCH", path("meetings", later), change).want(204)
	h.admin.do("PATCH", path("meetings", later), change).wantCode(409, "STALE_VERSION")
	h.admin.do("PATCH", path("meetings", open), change).wantCode(409, "MEETING_CLOSED")
	h.admin.do("POST", path("meetings", later, "/cancel"), map[string]any{"reason": "No quorum"}).want(204)
	h.admin.do("POST", path("meetings", later, "/cancel"), map[string]any{"reason": "No quorum"}).wantCode(409, "MEETING_CLOSED")
	minutes(later, "x").wantCode(409, "CANCELLED")
}

type resolutionView struct {
	ID        uuid.UUID
	Status    string
	Number    *int
	Version   int
	Decisions []struct {
		Status  string
		OwnerIs bool    `json:"requested_by_you"`
		Reason  *string `json:"reason"`
	}
}

func TestResolutionIsDraftedReviewedApprovedAndPublished(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	secretary, president := h.staff("sam", "secretary"), h.staff("priya", "president")
	resident, _ := h.participant("rita")
	id := data[created](secretary.do("POST", h.at+"/resolutions", map[string]any{"title": "Paint the gate", "body": "Resolved to paint the gate."}).want(201)).ID
	at := path("resolutions", id)
	step := func(c *client, action string) response {
		var body any
		if action == "/reject" {
			body = map[string]any{"reason": "Say which colour"}
		}
		return c.do("POST", at+action, body)
	}
	hidden := func() {
		t.Helper()
		resident.do("GET", at, nil).wantCode(404, "NOT_FOUND")
		if n := len(data[[]created](resident.do("GET", h.at+"/resolutions", nil).want(200))); n != 0 {
			t.Errorf("a resident sees %d unpublished resolutions", n)
		}
	}
	hidden()
	step(secretary, "/publish").wantCode(409, "INVALID_TRANSITION")
	step(president, "/approve").wantCode(409, "NOT_WAITING")
	step(president, "/submit").wantCode(403, "FORBIDDEN")
	step(secretary, "/submit").want(204)
	step(secretary, "/approve").wantCode(403, "FORBIDDEN")
	change := map[string]any{"meeting_id": nil, "title": "Paint the gate", "body": "Resolved to paint the gate blue.", "version": 2}
	secretary.do("PATCH", at, change).wantCode(409, "NOT_A_DRAFT")
	step(president, "/reject").want(204)

	got := data[resolutionView](secretary.do("GET", at, nil).want(200))
	if got.Status != "draft" || len(got.Decisions) != 1 || got.Decisions[0].Reason == nil || !got.Decisions[0].OwnerIs {
		t.Fatalf("after a rejection it reads %+v", got)
	}
	change["version"] = got.Version
	secretary.do("PATCH", at, change).want(204)
	secretary.do("PATCH", at, change).wantCode(409, "STALE_VERSION")
	step(secretary, "/submit").want(204)
	hidden()
	step(president, "/approve").want(204)
	step(secretary, "/withdraw").wantCode(409, "INVALID_TRANSITION")
	hidden()
	step(secretary, "/publish").want(204)
	got = data[resolutionView](resident.do("GET", at, nil).want(200))
	if got.Status != "published" || got.Number == nil || *got.Number != 1 || len(got.Decisions) != 0 {
		t.Errorf("a resident reads %+v", got)
	}
	if _, err := h.owner.Exec(t.Context(), `UPDATE organization.resolutions SET body = 'x'`); err == nil {
		t.Error("the database let an approved wording change")
	}
}

func TestNobodyApprovesTheirOwnResolution(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	draft := func() uuid.UUID {
		id := data[created](h.admin.do("POST", h.at+"/resolutions", map[string]any{"title": "T", "body": "B"}).want(201)).ID
		h.admin.do("POST", path("resolutions", id, "/submit"), nil).want(204)
		return id
	}
	id := draft()
	h.admin.do("POST", path("resolutions", id, "/approve"), nil).wantCode(403, "SELF_APPROVAL")
	h.admin.do("POST", path("resolutions", id, "/reject"), map[string]any{"reason": "x"}).wantCode(403, "SELF_APPROVAL")
	if got := data[[]struct {
		CanDecide bool `json:"can_decide"`
	}](h.admin.do("GET", "/approvals", nil).want(200)); len(got) != 1 || got[0].CanDecide {
		t.Errorf("waiting: %+v", got)
	}
	if _, err := h.owner.Exec(t.Context(), `UPDATE organization.approval_requests SET status = 'approved', decided_by = requested_by, decided_at = now()`); err == nil {
		t.Error("the database accepted a self-approval")
	}
	h.admin.do("POST", path("resolutions", id, "/withdraw"), nil).want(204)
	if n := len(data[[]any](h.admin.do("GET", "/approvals", nil).want(200))); n != 0 {
		t.Errorf("%d requests still wait", n)
	}

	// Several at once get different numbers, and a double click approves once.
	president := h.staff("priya", "president")
	ids := []uuid.UUID{draft(), draft(), draft(), draft()}
	var wg sync.WaitGroup
	codes := make([]int, len(ids)*2)
	for i := range codes {
		wg.Go(func() { codes[i] = president.do("POST", path("resolutions", ids[i/2], "/approve"), nil).status })
	}
	wg.Wait()
	done := 0
	for _, c := range codes {
		switch c {
		case http.StatusNoContent:
			done++
		case http.StatusConflict:
		default:
			t.Errorf("got %d", c)
		}
	}
	if n := scalar[int](h.env, `SELECT count(DISTINCT number) FROM organization.resolutions WHERE number BETWEEN 1 AND 4`); done != 4 || n != 4 {
		t.Errorf("%d approvals gave %d numbers, want 4 of each", done, n)
	}
}

type noticeView struct {
	ID             uuid.UUID
	Title, Status  string
	Version        int
	ReadAt         *time.Time `json:"read_at"`
	AcknowledgedAt *time.Time `json:"acknowledged_at"`
	Reads          *struct{ Read, Acknowledged int }
}

func TestNotices(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	resident, _ := h.participant("rita")
	treasurer := h.staff("tara", "treasurer")
	write := func(title string, expires any) uuid.UUID {
		return data[created](h.admin.do("POST", h.at+"/notices", map[string]any{
			"category": "maintenance", "title": title, "body": "No water from ten to noon.", "needs_acknowledgement": true, "expires_on": expires,
		}).want(201)).ID
	}
	list := func(c *client) []noticeView { return data[[]noticeView](c.do("GET", h.at+"/notices", nil).want(200)) }
	id := write("Water", day(1))
	at := path("notices", id)

	resident.do("GET", at, nil).wantCode(404, "NOT_FOUND")
	if n := len(list(resident)); n != 0 {
		t.Errorf("a resident sees %d drafts", n)
	}
	for _, c := range []*client{resident, treasurer} {
		c.do("POST", h.at+"/notices", map[string]any{}).wantCode(403, "FORBIDDEN")
		c.do("POST", at+"/publish", nil).wantCode(403, "FORBIDDEN")
	}
	h.admin.do("POST", at+"/read", map[string]any{"acknowledge": false}).wantCode(409, "NOT_PUBLISHED")
	h.staff("priya", "president").do("POST", at+"/publish", nil).want(204)
	h.admin.do("POST", at+"/publish", nil).wantCode(409, "NOT_A_DRAFT")
	h.admin.do("PATCH", at, map[string]any{"category": "general", "title": "x", "body": "x", "needs_acknowledgement": false, "expires_on": nil, "version": 2}).wantCode(409, "NOT_A_DRAFT")

	if got := list(resident); len(got) != 1 || got[0].ReadAt != nil {
		t.Fatalf("a resident sees %+v", got)
	}
	resident.do("POST", at+"/read", map[string]any{"acknowledge": false}).want(204)
	resident.do("POST", at+"/read", map[string]any{"acknowledge": true}).want(204)
	first := data[noticeView](resident.do("GET", at, nil).want(200))
	if first.ReadAt == nil || first.AcknowledgedAt == nil || first.Reads != nil {
		t.Errorf("a resident reads %+v", first)
	}
	resident.do("POST", at+"/read", map[string]any{"acknowledge": false}).want(204)
	if again := data[noticeView](resident.do("GET", at, nil).want(200)); !again.ReadAt.Equal(*first.ReadAt) || again.AcknowledgedAt == nil {
		t.Errorf("reading again changed the record: %+v", again)
	}
	if got := data[noticeView](h.admin.do("GET", at, nil).want(200)); got.Reads == nil || got.Reads.Read != 1 || got.Reads.Acknowledged != 1 {
		t.Errorf("the counts are %+v", got.Reads)
	}

	// Yesterday was the last day of this one.
	old := write("Old", day(-1))
	h.admin.do("POST", path("notices", old, "/publish"), nil).wantCode(409, "EXPIRED")
	h.exec(`UPDATE organization.notices SET status = 'published', published_at = now(), published_by = $2 WHERE id = $1`, old, h.boss.ID)
	if got := list(resident); len(got) != 1 || got[0].ID != id {
		t.Errorf("a resident still sees the expired notice: %+v", got)
	}
	if n := len(list(h.admin)); n != 2 {
		t.Errorf("the administrator sees %d notices, want 2", n)
	}

	h.admin.do("POST", at+"/withdraw", map[string]any{"reason": "Wrong day"}).want(204)
	h.admin.do("POST", at+"/withdraw", map[string]any{"reason": "Wrong day"}).wantCode(409, "ALREADY_WITHDRAWN")
	resident.do("GET", at, nil).wantCode(404, "NOT_FOUND")
}
