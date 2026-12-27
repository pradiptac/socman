package tests

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// village is a society of six homes. Olga owns the first two and lets them to Rita and Raj, the others live in
// what they own: Una with the co-owner Umar, Vik, Wim and Xia.
type village struct {
	*env
	tenant, society uuid.UUID
	building        uuid.UUID
	boss            person
	secretary       *client
	units           []uuid.UUID
	people          map[string]person
	as              map[string]*client
}

func newVillage(t *testing.T) *village {
	t.Helper()
	h := &village{env: newEnv(t), people: map[string]person{}, as: map[string]*client{}}
	h.tenant = h.env.tenant("green")
	h.society = h.env.society(h.tenant, "lake")
	h.boss = h.societyPerson("boss", h.tenant, h.society, "society_admin")
	h.secretary = h.signIn(h.societyPerson("sara", h.tenant, h.society, "secretary"))
	for i := range 6 {
		h.units = append(h.units, h.unit(h.tenant, h.society, fmt.Sprintf("A-%d", i+1)))
	}
	h.building = scalar[uuid.UUID](h.env, `SELECT building_id FROM property.units WHERE id = $1`, h.units[0])
	records := map[string]uuid.UUID{}
	for _, name := range []string{"olga", "rita", "raj", "una", "umar", "vik", "wim", "xia"} {
		p := h.person(name)
		h.people[name], records[name] = p, h.resident(h.tenant, h.society, name, &p)
	}
	for i, owner := range []string{"olga", "olga", "una", "vik", "wim", "xia"} {
		h.owns(h.tenant, h.society, h.units[i], records[owner], h.boss)
	}
	h.owns(h.tenant, h.society, h.units[2], records["umar"], h.boss)
	h.lives(h.tenant, h.society, h.units[0], records["rita"], h.boss)
	h.lives(h.tenant, h.society, h.units[1], records["raj"], h.boss)
	for name, p := range h.people {
		h.as[name] = h.signIn(p)
		h.exec(`INSERT INTO community.rule_acceptances (tenant_id, society_id, user_id, version) VALUES ($1, $2, $3, 1)`, h.tenant, h.society, p.ID)
	}
	return h
}

func (h *village) in(path string) string { return "/societies/" + h.society.String() + "/" + path }

func (h *village) told(name, part string) bool {
	h.t.Helper()
	h.work()
	return strings.Contains(strings.Join(allTitles(h.env, h.people[name]), "|"), part)
}

func indiaDay(offset int) string {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	return time.Now().In(loc).AddDate(0, 0, offset).Format(time.DateOnly)
}

func (h *village) draft(more ...object) object {
	return with(object{
		"group_id": nil, "title": "Paint the gate", "description": nil, "voters": "owners", "counts": "home", "secret": false, "last_day": indiaDay(5),
		"questions": []object{
			{"kind": "one", "wording": "Which colour?", "required": true, "max_choices": nil, "options": []string{"Blue", "Green"}},
			{"kind": "several", "wording": "When?", "required": false, "max_choices": 2, "options": []string{"May", "June", "July"}},
			{"kind": "rating", "wording": "How is the gate now?", "required": false, "max_choices": nil, "options": []string{}},
			{"kind": "text", "wording": "Anything else?", "required": false, "max_choices": nil, "options": []string{}},
		},
	}, more...)
}

type pollShown struct {
	Status      string
	Answered    int
	CouldAnswer *int `json:"could_answer"`
	TooFew      bool `json:"too_few"`
	Waits       bool `json:"waits_for_reader"`
	Version     int
	Can         []string
	Questions   []struct {
		ID      uuid.UUID
		Options []struct {
			ID    uuid.UUID
			Votes *int
		}
		Answered *int
		TooFew   bool `json:"too_few"`
		Ratings  []int
		Words    []string
	}
	Yours []struct {
		UnitID     *uuid.UUID `json:"unit_id"`
		Answered   bool
		MayAnswer  bool    `json:"may_answer"`
		AnsweredBy *string `json:"answered_by"`
		Answers    []struct{ Words *string }
	}
}

func (h *village) poll(c *client, id uuid.UUID) pollShown {
	h.t.Helper()
	return data[pollShown](c.do("GET", "/polls/"+id.String(), nil).want(200))
}

func (h *village) opened(more ...object) uuid.UUID {
	h.t.Helper()
	id := data[created](h.secretary.do("POST", h.in("polls"), h.draft(more...)).want(201)).ID
	h.secretary.do("POST", "/polls/"+id.String()+"/open", nil).want(204)
	return id
}

// says chooses an option of the first question.
func says(p pollShown, unit *uuid.UUID, option int) object {
	return object{"unit_id": unit, "answers": []object{{"question_id": p.Questions[0].ID, "option_ids": []uuid.UUID{p.Questions[0].Options[option].ID}, "rating": nil, "words": nil}}}
}

// end lets the time of a poll run out.
func (h *village) end(id uuid.UUID) {
	h.t.Helper()
	h.exec(`ALTER TABLE poll.polls DISABLE TRIGGER keep_terms`)
	h.exec(`UPDATE poll.polls SET closes_at = now() - interval '1 second' WHERE id = $1`, id)
	h.exec(`ALTER TABLE poll.polls ENABLE TRIGGER keep_terms`)
	h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE aggregate_id = $1 AND event_type = 'poll.ends'`, id)
	h.work()
}

func TestPollOfOwners(t *testing.T) {
	t.Parallel()
	h := newVillage(t)
	h.as["una"].do("POST", h.in("polls"), h.draft()).want(403)
	h.secretary.do("POST", h.in("polls"), h.draft(object{"last_day": indiaDay(-1)})).want(422)
	h.secretary.do("POST", h.in("polls"), h.draft(object{"voters": "members"})).want(422)
	h.secretary.do("POST", h.in("polls"), h.draft(object{"questions": []object{{"kind": "one", "wording": "?", "required": true, "max_choices": nil, "options": []string{"Yes", " yes"}}}})).want(422)
	id := data[created](h.secretary.do("POST", h.in("polls"), h.draft()).want(201)).ID
	at := "/polls/" + id.String()
	h.as["una"].do("GET", at, nil).want(404)
	h.secretary.do("PATCH", at, with(h.draft(object{"title": "Paint the big gate"}), object{"version": 1})).want(204)
	h.secretary.do("PATCH", at, with(h.draft(), object{"version": 1})).want(409)
	h.secretary.do("POST", at+"/open", nil).want(204)
	h.secretary.do("POST", at+"/open", nil).wantCode(409, "NOT_A_DRAFT")
	h.secretary.do("PATCH", at, with(h.draft(), object{"version": 3})).wantCode(409, "NOT_A_DRAFT")
	if !h.told("umar", "Your answer is wanted: Paint the big gate") || h.told("rita", "Paint the big gate") {
		t.Error("the wrong people were asked")
	}
	// Tenants do not decide what belongs to the owners, and cannot see it.
	h.as["rita"].do("GET", at, nil).want(404)

	p := h.poll(h.as["olga"], id)
	if len(p.Yours) != 2 || !p.Waits || len(p.Can) != 0 {
		t.Fatalf("Olga sees %+v", p)
	}
	h.as["olga"].do("PUT", at+"/answer", says(p, nil, 0)).want(422)
	h.as["olga"].do("PUT", at+"/answer", says(p, &h.units[3], 0)).wantCode(409, "NOT_YOURS_TO_ANSWER")
	h.as["olga"].do("PUT", at+"/answer", object{"unit_id": h.units[0], "answers": []object{}}).want(422)
	h.as["olga"].do("PUT", at+"/answer", says(p, &h.units[0], 0)).want(204)
	if p = h.poll(h.as["olga"], id); !p.Waits || p.Answered != 1 {
		t.Errorf("after one of two homes it is %+v", p)
	}
	h.as["olga"].do("PUT", at+"/answer", says(p, &h.units[1], 0)).want(204)
	// One answer counts for a home. A co-owner can change it, and the other one hears of it.
	full := says(p, &h.units[2], 0)
	full["answers"] = append(full["answers"].([]object),
		object{"question_id": p.Questions[1].ID, "option_ids": []uuid.UUID{p.Questions[1].Options[0].ID, p.Questions[1].Options[2].ID}, "rating": nil, "words": nil},
		object{"question_id": p.Questions[2].ID, "option_ids": []uuid.UUID{}, "rating": 2, "words": nil},
		object{"question_id": p.Questions[3].ID, "option_ids": []uuid.UUID{}, "rating": nil, "words": "The hinges too"})
	h.as["una"].do("PUT", at+"/answer", full).want(204)
	h.as["umar"].do("PUT", at+"/answer", says(p, &h.units[2], 1)).want(204)
	if !h.told("una", "Someone of your home has changed your answer") {
		t.Error("Una does not know")
	}
	h.as["una"].do("PUT", at+"/answer", full).want(204)
	if p = h.poll(h.as["umar"], id); len(p.Yours) != 1 || *p.Yours[0].AnsweredBy != "una" || len(p.Yours[0].Answers) != 4 || p.Answered != 3 {
		t.Errorf("Umar sees %+v", p)
	}
	// Nobody sees how it is going, also not who started it.
	if p = h.poll(h.secretary, id); p.Questions[0].Options[0].Votes != nil || p.Questions[0].Answered != nil {
		t.Errorf("before the end it shows %+v", p)
	}
	h.secretary.do("GET", at+"/answers", nil).wantCode(409, "NOT_CLOSED")
	h.secretary.do("POST", at+"/extend", object{"last_day": indiaDay(4)}).want(422)
	h.secretary.do("POST", at+"/extend", object{"last_day": indiaDay(8)}).want(204)

	h.end(id)
	h.as["vik"].do("PUT", at+"/answer", says(p, &h.units[3], 1)).wantCode(409, "NOT_OPEN")
	if !h.told("vik", "The result is there: Paint the big gate") {
		t.Error("Vik does not know the result")
	}
	p = h.poll(h.as["vik"], id)
	if p.Status != "closed" || *p.CouldAnswer != 6 || *p.Questions[0].Options[0].Votes != 3 || *p.Questions[0].Options[1].Votes != 0 || p.Questions[2].Ratings[1] != 1 {
		t.Errorf("the result is %+v", p)
	}
	if p.Questions[3].Words != nil || len(h.poll(h.secretary, id).Questions[3].Words) != 1 {
		t.Error("only the office reads what people wrote")
	}
	h.as["vik"].do("GET", at+"/answers", nil).want(403)
	names := data[struct {
		Items []struct {
			UnitCode *string `json:"unit_code"`
			Answers  []struct{ Text string }
		}
	}](h.secretary.do("GET", at+"/answers", nil).want(200))
	if len(names.Items) != 3 || *names.Items[2].UnitCode != "A-3" || names.Items[2].Answers[1].Text != "May, July" {
		t.Errorf("the names are %+v", names)
	}
	h.secretary.do("POST", at+"/withdraw", object{"reason": "No"}).wantCode(409, "ALREADY_OVER")
}

func TestSecretPoll(t *testing.T) {
	t.Parallel()
	h := newVillage(t)
	id := h.opened(object{"secret": true, "counts": "person", "voters": "residents"})
	at := "/polls/" + id.String()
	h.as["olga"].do("GET", at, nil).want(404) // She lives elsewhere.
	p := h.poll(h.as["rita"], id)
	h.as["rita"].do("PUT", at+"/answer", says(p, nil, 0)).want(204)
	h.as["rita"].do("PUT", at+"/answer", says(p, nil, 1)).want(204)
	if p = h.poll(h.as["rita"], id); p.Answered != 1 || !p.Yours[0].Answered || p.Yours[0].Answers != nil {
		t.Errorf("Rita sees %+v", p)
	}
	for _, name := range []string{"raj", "una", "vik"} {
		h.as[name].do("PUT", at+"/answer", says(p, nil, 0)).want(204)
	}
	// Nothing leads from a person to a ballot, and the audit trail does not say what they chose.
	if n := scalar[int](h.env, `SELECT count(*) FROM poll.ballots WHERE poll_id = $1 AND participation_id IS NULL AND length(voter_key) >= 32`, id); n != 4 {
		t.Errorf("%d ballots have a key and no name", n)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE action = 'society.poll.answer' AND metadata::text ~ 'option|Blue|Green'`); n != 0 {
		t.Error("the audit trail tells what people chose")
	}
	secret := scalar[uuid.UUID](h.env, `SELECT id FROM poll.polls WHERE id = $1`, id)
	h.end(secret)
	p = h.poll(h.secretary, id)
	if !p.TooFew || p.Questions[0].Options[0].Votes != nil || p.Questions[3].Words != nil {
		t.Errorf("four answers are too few to show: %+v", p)
	}
	h.secretary.do("GET", at+"/answers", nil).wantCode(409, "SECRET")

	// With one more the result is there, and the keys are gone.
	id = h.opened(object{"secret": true})
	at = "/polls/" + id.String()
	p = h.poll(h.as["olga"], id)
	for i, name := range []string{"olga", "olga", "umar", "vik", "wim"} {
		said := says(p, &h.units[i], i%2)
		if i == 0 {
			said["answers"] = append(said["answers"].([]object), object{"question_id": p.Questions[3].ID, "option_ids": []uuid.UUID{}, "rating": nil, "words": "The hinge squeaks"})
		}
		h.as[name].do("PUT", at+"/answer", said).want(204)
	}
	h.as["una"].do("PUT", at+"/answer", says(p, &h.units[2], 1)).want(204)
	h.end(id)
	if p = h.poll(h.as["xia"], id); p.TooFew || *p.Questions[0].Options[0].Votes != 2 || *p.Questions[0].Options[1].Votes != 3 {
		t.Errorf("the result is %+v", p)
	}
	// A question that only one home answered tells too much, also to the office.
	if q := h.poll(h.secretary, id).Questions; q[0].TooFew || !q[3].TooFew || q[3].Words != nil || q[3].Answered != nil {
		t.Errorf("the questions are %+v", q)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM poll.ballots WHERE voter_key IS NOT NULL OR participation_id IS NOT NULL`); n != 0 {
		t.Errorf("%d ballots still lead to somebody", n)
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM poll.participations p WHERE EXISTS (SELECT 1 FROM poll.answers a WHERE a.xmin = p.xmin)
		OR EXISTS (SELECT 1 FROM poll.ballots b WHERE b.xmin = p.xmin)`); n != 0 {
		t.Errorf("%d answers still carry the transaction of whoever gave them", n)
	}
	// Neither do the questions and options that they point to, which PostgreSQL locks for each answer.
	if n := scalar[int](h.env, `SELECT count(*) FROM (SELECT xmax FROM poll.options UNION ALL SELECT xmax FROM poll.questions) l (locked_by)
		WHERE l.locked_by IN (SELECT xmin FROM poll.participations UNION SELECT xmin FROM audit.audit_events WHERE action = 'society.poll.answer')`); n != 0 {
		t.Errorf("%d options and questions name the transaction of someone who answered", n)
	}
	// The ballots of every poll here are copies, made in an order of their own.
	if n := scalar[int](h.env, `SELECT count(DISTINCT xmin::text) FROM poll.ballots WHERE poll_id = $1`, id); n != 1 {
		t.Errorf("the ballots come from %d transactions", n)
	}
}

func TestPollsKeepTheirTerms(t *testing.T) {
	t.Parallel()
	h := newVillage(t)
	id := h.opened()
	at := "/polls/" + id.String()
	for what, sql := range map[string]string{
		"secret":    `UPDATE poll.polls SET secret = true WHERE id = $1`,
		"an option": `DELETE FROM poll.options WHERE question_id IN (SELECT id FROM poll.questions WHERE poll_id = $1)`,
		"sooner":    `UPDATE poll.polls SET closes_at = now() + interval '1 minute' WHERE id = $1`,
	} {
		if _, err := h.owner.Exec(t.Context(), sql, id); err == nil {
			t.Errorf("the database let someone change %s", what)
		}
	}
	// Those who have not answered are reminded on the day before.
	p := h.poll(h.as["vik"], id)
	h.as["vik"].do("PUT", at+"/answer", says(p, &h.units[3], 0)).want(204)
	h.exec(`ALTER TABLE poll.polls DISABLE TRIGGER keep_terms`)
	h.exec(`UPDATE poll.polls SET closes_at = now() + interval '23 hours' WHERE id = $1`, id)
	h.exec(`ALTER TABLE poll.polls ENABLE TRIGGER keep_terms`)
	h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE aggregate_id = $1 AND event_type = 'poll.ending'`, id)
	if !h.told("wim", "Tomorrow is too late to answer: Paint the gate") || h.told("vik", "Tomorrow is too late") {
		t.Error("the reminder went to the wrong people")
	}
	h.secretary.do("POST", at+"/withdraw", object{"reason": ""}).want(422)
	h.secretary.do("POST", at+"/withdraw", object{"reason": "A question was wrong"}).want(204)
	if !h.told("wim", "This poll was stopped: Paint the gate") {
		t.Error("Wim does not know that it was stopped")
	}
	if p = h.poll(h.as["vik"], id); p.Status != "withdrawn" || p.Questions[0].Options[0].Votes != nil {
		t.Errorf("afterwards it is %+v", p)
	}
}

type groupShown struct {
	People  int
	Member  bool
	Asked   bool
	Version int
	Can     []string
	Members []struct {
		ID    *uuid.UUID
		Name  string
		Asked bool
		Units []string
	}
	Notices []struct{ ID uuid.UUID }
}

func (h *village) group(c *client, id uuid.UUID) groupShown {
	h.t.Helper()
	return data[groupShown](c.do("GET", "/groups/"+id.String(), nil).want(200))
}

func TestGroups(t *testing.T) {
	t.Parallel()
	h := newVillage(t)
	chess := object{"name": "Chess", "description": nil, "building_id": nil, "asks_first": true, "lead_id": h.people["una"].ID}
	h.as["una"].do("POST", h.in("groups"), chess).want(403)
	h.secretary.do("POST", h.in("groups"), with(chess, object{"lead_id": h.boss.ID})).want(422)
	id := data[created](h.secretary.do("POST", h.in("groups"), chess).want(201)).ID
	at := "/groups/" + id.String()
	h.secretary.do("POST", h.in("groups"), chess).want(422)
	if !h.told("una", "You look after a group now: Chess") {
		t.Error("Una does not know")
	}

	// Una decides who joins, and only members see each other.
	h.as["rita"].do("POST", at+"/join", nil).want(204)
	h.as["raj"].do("POST", at+"/join", nil).want(204)
	if !h.told("una", "rita would like to join your group: Chess") {
		t.Error("nobody asked Una")
	}
	if g := h.group(h.as["rita"], id); !g.Asked || len(g.Members) != 0 {
		t.Errorf("Rita sees %+v", g)
	}
	g := h.group(h.as["una"], id)
	if len(g.Members) != 3 || !g.Members[0].Asked || g.Members[0].Name != "raj" {
		t.Fatalf("Una sees %+v", g)
	}
	h.as["rita"].do("POST", "/group-members/"+g.Members[1].ID.String()+"/accept", nil).want(404)
	h.as["una"].do("POST", "/group-members/"+g.Members[1].ID.String()+"/accept", nil).want(204)
	h.as["una"].do("DELETE", "/group-members/"+g.Members[0].ID.String(), nil).want(204)
	if !h.told("rita", "You belong to a group now: Chess") || !h.told("raj", "You were not added to a group: Chess") {
		t.Error("they do not know")
	}
	if g := h.group(h.as["rita"], id); !g.Member || g.People != 2 || len(g.Members) != 2 || g.Members[1].Units[0] != "A-1" {
		t.Errorf("Rita sees %+v", g)
	}

	// A notice reaches only the group.
	notice := data[created](h.as["una"].do("POST", at+"/notices", object{"title": "Tournament", "body": "On Sunday."}).want(201)).ID
	h.as["rita"].do("POST", at+"/notices", object{"title": "Tournament", "body": "On Sunday."}).want(403)
	if !h.told("rita", "Chess: Tournament") || h.told("raj", "Tournament") {
		t.Error("the notice reached the wrong people")
	}
	h.as["rita"].do("GET", "/notices/"+notice.String(), nil).want(200)
	h.as["raj"].do("GET", "/notices/"+notice.String(), nil).want(404)
	h.as["rita"].do("POST", "/group-notices/"+notice.String()+"/withdraw", object{"reason": "x"}).want(404)
	h.as["una"].do("POST", "/group-notices/"+notice.String()+"/withdraw", object{"reason": "Rain"}).want(204)

	// So does a poll. Una cannot ask the whole society.
	h.as["una"].do("POST", h.in("polls"), h.draft()).want(403)
	h.as["rita"].do("POST", h.in("polls"), h.draft(object{"group_id": id, "voters": "members"})).want(403)
	poll := data[created](h.as["una"].do("POST", h.in("polls"), h.draft(object{"group_id": id, "voters": "members", "counts": "person"})).want(201)).ID
	h.as["una"].do("POST", "/polls/"+poll.String()+"/open", nil).want(204)
	h.as["rita"].do("PUT", "/polls/"+poll.String()+"/answer", says(h.poll(h.as["rita"], poll), nil, 0)).want(204)
	h.as["raj"].do("GET", "/polls/"+poll.String(), nil).want(404)
	few := data[created](h.as["una"].do("POST", h.in("polls"), h.draft(object{"group_id": id, "voters": "members", "secret": true})).want(201)).ID
	h.as["una"].do("POST", "/polls/"+few.String()+"/open", nil).wantCode(409, "TOO_FEW_TO_BE_SECRET")

	// Una cannot end the group or go before somebody else looks after it.
	change := object{"name": "Chess club", "description": nil, "asks_first": false, "status": "active", "version": 1}
	h.as["una"].do("PATCH", at, with(change, object{"status": "closed"})).want(403)
	h.as["raj"].do("POST", at+"/join", nil).want(204)
	h.as["una"].do("PATCH", at, change).want(204)
	h.as["una"].do("POST", at+"/leave", nil).wantCode(409, "LAST_LEAD")
	// Now that nobody has to be asked, Raj, who asked again before, belongs to it.
	if g := h.group(h.as["raj"], id); !g.Member || !h.told("raj", "You belong to a group now: Chess club") {
		t.Errorf("Raj sees %+v", g)
	}
	// Whoever answered and is taken out can no longer change it, and still counts as one who could answer.
	h.as["raj"].do("PUT", "/polls/"+poll.String()+"/answer", says(h.poll(h.as["raj"], poll), nil, 1)).want(204)
	h.as["raj"].do("POST", at+"/leave", nil).want(204)
	if p := h.poll(h.as["raj"], poll); len(p.Yours) != 1 || p.Yours[0].MayAnswer {
		t.Errorf("Raj sees %+v", p.Yours)
	}
	h.end(poll)
	if p := h.poll(h.as["rita"], poll); p.CouldAnswer == nil || *p.CouldAnswer != 3 || p.Answered != 2 {
		t.Errorf("the count is %+v", p)
	}
	h.as["una"].do("POST", at+"/leads", object{"user_id": h.people["rita"].ID}).want(403)
	h.secretary.do("POST", at+"/leads", object{"user_id": h.people["rita"].ID}).want(204)
	h.as["una"].do("POST", at+"/leave", nil).want(204)
	h.as["una"].do("POST", at+"/notices", object{"title": "Bye", "body": "Bye"}).want(403)
	h.secretary.do("PATCH", at, with(change, object{"status": "closed", "version": 2})).want(204)
	h.as["una"].do("GET", at, nil).want(404)
	h.as["una"].do("POST", at+"/join", nil).want(404)
}

func TestGroupOfABuilding(t *testing.T) {
	t.Parallel()
	h := newVillage(t)
	id := data[created](h.secretary.do("POST", h.in("groups"), object{"name": "Tower", "description": nil, "building_id": h.building, "asks_first": false, "lead_id": h.people["vik"].ID}).want(201)).ID
	g := h.group(h.as["raj"], id)
	if !g.Member || g.People != 8 || len(g.Can) != 0 {
		t.Errorf("Raj sees %+v", g)
	}
	h.as["raj"].do("POST", "/groups/"+id.String()+"/join", nil).wantCode(409, "BUILDING_GROUP")
	// Whoever moves out does not belong to it any more.
	h.exec(`UPDATE property.occupancies SET valid_until = '2025-01-01' WHERE unit_id = $1`, h.units[1])
	h.exec(`UPDATE property.household_members SET valid_until = '2025-01-01' WHERE resident_id IN (SELECT id FROM resident.residents WHERE user_id = $1)`, h.people["raj"].ID)
	if g := h.group(h.as["vik"], id); g.People != 7 {
		t.Errorf("%d people are left", g.People)
	}
	found := data[struct {
		Items []struct{ Name, Units string }
	}](h.secretary.do("GET", h.in("unit-people?q=OL"), nil).want(200))
	if len(found.Items) != 1 || found.Items[0].Units != "A-1, A-2" {
		t.Errorf("found %+v", found)
	}
	h.as["vik"].do("GET", h.in("unit-people?q=ol"), nil).want(403)
}

// TestWhoLooksAfterAGroup checks that somebody does, also when one moves out or two leave at the same time.
func TestWhoLooksAfterAGroup(t *testing.T) {
	t.Parallel()
	h := newVillage(t)
	chess := object{"name": "Chess", "description": nil, "building_id": nil, "asks_first": true, "lead_id": h.people["raj"].ID}
	id := data[created](h.secretary.do("POST", h.in("groups"), chess).want(201)).ID
	at := "/groups/" + id.String()
	h.secretary.do("POST", at+"/leads", object{"user_id": h.people["vik"].ID}).want(204)
	h.exec(`UPDATE property.household_members SET valid_until = '2025-01-01' WHERE resident_id IN (SELECT id FROM resident.residents WHERE user_id = $1)`, h.people["raj"].ID)
	if g := h.group(h.secretary, id); g.People != 1 || len(g.Members) != 1 || g.Members[0].Name != "vik" {
		t.Errorf("the office sees %+v", g)
	}
	h.as["vik"].do("POST", at+"/leave", nil).wantCode(409, "LAST_LEAD")

	h.secretary.do("POST", at+"/leads", object{"user_id": h.people["wim"].ID}).want(204)
	var wg sync.WaitGroup
	for _, name := range []string{"vik", "wim"} {
		wg.Go(func() { h.as[name].do("POST", at+"/leave", nil) })
	}
	wg.Wait()
	if g := h.group(h.secretary, id); len(g.Members) != 1 {
		t.Errorf("%d people look after it", len(g.Members))
	}
}

// TestSuspendedAccountStillReadsPolls checks that the office keeps its view of polls and groups.
func TestSuspendedAccountStillReadsPolls(t *testing.T) {
	t.Parallel()
	h := newVillage(t)
	id := h.opened()
	h.as["vik"].do("PUT", "/polls/"+id.String()+"/answer", says(h.poll(h.as["vik"], id), &h.units[3], 0)).want(204)
	h.end(id)
	group := data[created](h.secretary.do("POST", h.in("groups"), object{"name": "Chess", "description": nil, "building_id": nil, "asks_first": true, "lead_id": h.people["vik"].ID}).want(201)).ID
	h.exec(`UPDATE platform.tenants SET status = 'suspended' WHERE id = $1`, h.tenant)
	if p := h.poll(h.secretary, id); p.Questions[0].Answered == nil || len(p.Can) != 1 || p.Can[0] != "see_names" {
		t.Errorf("the office sees %+v", p)
	}
	h.secretary.do("GET", "/polls/"+id.String()+"/answers", nil).want(200)
	list := data[struct {
		Items     []struct{ ID uuid.UUID }
		CanCreate bool `json:"can_create"`
	}](h.secretary.do("GET", h.in("polls"), nil).want(200))
	if len(list.Items) != 1 || list.CanCreate {
		t.Errorf("the list is %+v", list)
	}
	if g := h.group(h.secretary, group); len(g.Members) != 1 || len(g.Can) != 0 {
		t.Errorf("the group is %+v", g)
	}
	h.secretary.do("POST", h.in("polls"), h.draft()).wantCode(403, "ACCOUNT_SUSPENDED")
}
