// Package poll asks the people of a society, or of one of its groups, what they think. It is no legal vote.
// See ADR-0055.
package poll

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// The states of a poll, the kinds of its questions, and who it counts.
const (
	draft     = "draft"
	open      = "open"
	closed    = "closed"
	withdrawn = "withdrawn"

	one     = "one"
	several = "several"
	rating  = "rating"
	words   = "text"

	home   = "home"
	person = "person"

	members = "members"
)

// fewest is how many answers a secret poll needs before anybody sees the result. With fewer it would be
// easy to guess who said what.
const fewest = 5

// most is how many polls or names one answer holds.
const most = 200

type Service struct {
	db  *database.DB
	box *secure.Box
}

func NewService(db *database.DB, box *secure.Box) *Service { return &Service{db, box} }

func (s *Service) Routes() []httpx.Route {
	society := endpoint.Record{Param: "societyId", What: "society"}
	poll := endpoint.Record{Param: "pollId", What: "poll"}
	route := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.Permitted, Permission: permission, Handler: h}
	}
	view, manage := authorization.PollView, authorization.PollManage
	return []httpx.Route{
		route("GET", "/societies/{societyId}/polls", view, s.getPolls(society)),
		route("POST", "/societies/{societyId}/polls", manage, endpoint.CreateOnce(society, s.Create)),
		route("GET", "/polls/{pollId}", view, endpoint.Get(poll, s.Poll)),
		route("PATCH", "/polls/{pollId}", manage, endpoint.Act(poll, s.Update)),
		route("POST", "/polls/{pollId}/open", manage, endpoint.Do(poll, s.Open)),
		route("POST", "/polls/{pollId}/extend", manage, endpoint.Act(poll, s.Extend)),
		route("POST", "/polls/{pollId}/withdraw", manage, endpoint.Act(poll, s.Withdraw)),
		route("PUT", "/polls/{pollId}/answer", authorization.PollAnswer, endpoint.Act(poll, s.Answer)),
		route("GET", "/polls/{pollId}/answers", view, endpoint.Get(poll, s.Named)),
	}
}

func at(p dbgen.PollPoll, leads []uuid.UUID) authorization.Resource {
	return authorization.Resource{ID: p.ID, TenantID: p.TenantID, SocietyID: p.SocietyID, Owners: leads}
}

// load hides a poll from everyone who neither answers nor manages it, and reports whether the reader sees what those
// see who manage it.
func load(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetPollRow, bool, error) {
	r, err := q.GetPoll(ctx, dbgen.GetPollParams{UserID: p.UserID, ID: id})
	if database.IsNoRows(err) || err == nil && p.SocietyID != uuid.Nil && p.SocietyID != r.PollPoll.SocietyID {
		return r, false, apperr.NotFound("poll")
	}
	if err != nil {
		return r, false, err
	}
	if err := p.RequireSomewhere(authorization.PollView); err != nil {
		return r, false, err
	}
	oversees := p.HoldsToRead(authorization.PollManage, at(r.PollPoll, r.Leads))
	if !oversees && (r.PollPoll.OpenedAt == nil || !r.ForReader) {
		return r, false, apperr.NotFound("poll")
	}
	if permission != authorization.PollView {
		return r, oversees, p.Require(permission, at(r.PollPoll, r.Leads))
	}
	return r, oversees, nil
}

func record(ctx context.Context, q *dbgen.Queries, by *uuid.UUID, p dbgen.PollPoll, action string, meta map[string]any) error {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["target"] = p.Title
	return audit.Record(ctx, q, audit.Event{
		TenantID: &p.TenantID, SocietyID: &p.SocietyID, ActorID: by, Action: "society.poll." + action,
		ResourceType: "poll", ResourceID: &p.ID, Outcome: audit.Success, Metadata: meta,
	})
}

type ListItem struct {
	ID      uuid.UUID  `json:"id"`
	Title   string     `json:"title"`
	GroupID *uuid.UUID `json:"group_id"`
	// GroupName is empty for a poll of the society.
	GroupName string `json:"group_name"`
	Status    string `json:"status"`
	// Voters is owners, residents or members, and Counts is home or person.
	Voters   string      `json:"voters"`
	Counts   string      `json:"counts"`
	Secret   bool        `json:"secret"`
	LastDay  pgtype.Date `json:"last_day"`
	Answered int64       `json:"answered"`
	// WaitsForReader is true as long as the reader, or one of their homes, has not answered.
	WaitsForReader bool `json:"waits_for_reader"`
}

type List struct {
	Items []ListItem `json:"items"`
	// More is true when there are older ones that are not listed.
	More bool `json:"more"`
	// CanCreate says whether the reader may start a poll here.
	CanCreate bool `json:"can_create"`
}

func item(p dbgen.PollPoll, group string, answered int64, waits bool) ListItem {
	return ListItem{p.ID, p.Title, p.GroupID, group, status(p, time.Now()), p.Voters, p.Counts, p.Secret, p.LastDay, answered, waits && isOpen(p, time.Now())}
}

func isOpen(p dbgen.PollPoll, now time.Time) bool {
	return p.Status == open && p.ClosesAt != nil && now.Before(*p.ClosesAt)
}

// status shows a poll as counting in the moment between its end and the job that closes it.
func status(p dbgen.PollPoll, now time.Time) string {
	if p.Status == open && !isOpen(p, now) {
		return "counting"
	}
	return p.Status
}

// getPolls lists the polls of a society, or with group_id those of one group.
func (s *Service) getPolls(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		ctx, p := r.Context(), authorization.FromContext(r.Context())
		societyID, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		var group *uuid.UUID
		if text := r.URL.Query().Get("group_id"); text != "" {
			id, err := uuid.Parse(text)
			if err != nil {
				return apperr.BadRequest("This group_id is not valid.")
			}
			group = &id
		}
		out := List{}
		if err := s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
			society, err := tenancy.LoadSociety(ctx, q, p, societyID)
			if err != nil {
				return err
			}
			if err := p.RequireSomewhere(authorization.PollView); err != nil {
				return err
			}
			everything := p.HoldsToRead(authorization.PollManage, tenancy.At(society))
			out.CanCreate = p.Holds(authorization.PollManage, tenancy.At(society))
			if group != nil && !everything {
				g, err := q.GetGroup(ctx, dbgen.GetGroupParams{UserID: p.UserID, ID: *group})
				if err != nil && !database.IsNoRows(err) {
					return err
				}
				x := g.OrganizationGroup
				out.CanCreate = err == nil && x.SocietyID == societyID && x.Status == "active" &&
					p.Holds(authorization.PollManage, authorization.Resource{TenantID: x.TenantID, SocietyID: x.SocietyID, Owners: g.Leads})
			}
			rows, err := q.ListPolls(ctx, dbgen.ListPollsParams{UserID: p.UserID, SocietyID: societyID, GroupID: group, Everything: everything, RowLimit: most + 1})
			if err != nil {
				return err
			}
			out.More = len(rows) > most
			out.Items = httpx.Convert(rows[:min(len(rows), most)], func(x dbgen.ListPollsRow) ListItem {
				return item(x.PollPoll, x.GroupName, x.Answered, x.WaitsForReader)
			})
			return nil
		}); err != nil {
			return err
		}
		return httpx.OK(w, r, http.StatusOK, out)
	}
}

type Option struct {
	ID      uuid.UUID `json:"id"`
	Wording string    `json:"wording"`
	// Votes is null until everyone may see the result.
	Votes *int64 `json:"votes"`
}

type Question struct {
	ID         uuid.UUID `json:"id"`
	Kind       string    `json:"kind"`
	Wording    string    `json:"wording"`
	Required   bool      `json:"required"`
	MaxChoices *int16    `json:"max_choices"`
	Options    []Option  `json:"options"`
	// The rest is the result, once everyone may see it. Ratings counts the ones, the twos and so on.
	Answered *int64  `json:"answered"`
	Ratings  []int64 `json:"ratings"`
	// Words are only for those who manage the poll.
	Words []string `json:"words"`
	// TooFew is true when so few answered this question of a secret poll that nobody sees the result.
	TooFew bool `json:"too_few"`
}

type Poll struct {
	ListItem
	Description     *string    `json:"description"`
	ClosesAt        *time.Time `json:"closes_at"`
	CreatedBy       string     `json:"created_by"`
	WithdrawnReason *string    `json:"withdrawn_reason"`
	Version         int32      `json:"version"`
	Questions       []Question `json:"questions"`
	// CouldAnswer is how many homes or people could have answered, once it is closed.
	CouldAnswer *int32 `json:"could_answer"`
	// TooFew is true when a secret poll had so few answers that nobody sees the result.
	TooFew bool `json:"too_few"`
	// Yours has one row for each home of the reader, or one for themselves. It is empty for those who cannot answer.
	Yours []Yours `json:"yours"`
	// Can lists what the reader may do now: edit, open, extend, withdraw, see_names.
	Can []string `json:"can"`
}

type Yours struct {
	UnitID   *uuid.UUID `json:"unit_id"`
	UnitCode *string    `json:"unit_code"`
	Answered bool       `json:"answered"`
	// MayAnswer is false for someone who answered and does not belong to those asked any more.
	MayAnswer bool `json:"may_answer"`
	// AnsweredBy is who answered for the home.
	AnsweredBy *string `json:"answered_by"`
	// Answers is null in a secret poll, also for whoever gave them.
	Answers []Given `json:"answers"`
}

type Given struct {
	QuestionID uuid.UUID   `json:"question_id"`
	OptionIDs  []uuid.UUID `json:"option_ids"`
	Rating     *int16      `json:"rating"`
	Words      *string     `json:"words"`
}

func (s *Service) Poll(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Poll, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, oversees, err := load(ctx, q, p, id, authorization.PollView)
		if err != nil {
			return err
		}
		x := r.PollPoll
		out = Poll{
			ListItem: item(x, r.GroupName, r.Answered, false), Description: x.Description, ClosesAt: x.ClosesAt, CreatedBy: r.CreatedByName,
			WithdrawnReason: x.WithdrawnReason, Version: x.Version, CouldAnswer: x.CouldAnswer, Yours: []Yours{}, Can: []string{},
		}
		out.TooFew = x.Status == closed && x.Secret && r.Answered < fewest
		if out.Questions, err = questions(ctx, q, x, x.Status == closed && !out.TooFew, oversees); err != nil {
			return err
		}
		if x.OpenedAt != nil {
			if out.Yours, err = yours(ctx, q, x, p.UserID); err != nil {
				return err
			}
		}
		for _, y := range out.Yours {
			out.WaitsForReader = out.WaitsForReader || !y.Answered && out.Status == open
		}
		if oversees {
			manages := p.Holds(authorization.PollManage, at(x, r.Leads))
			switch out.Status {
			case draft:
				if manages {
					out.Can = append(out.Can, "edit", "open", "withdraw")
				}
			case open:
				if manages {
					out.Can = append(out.Can, "extend", "withdraw")
				}
			case closed:
				if !x.Secret {
					out.Can = append(out.Can, "see_names")
				}
			}
		}
		for _, kind := range []string{notification.SubjectPoll, subjectResult} {
			if err := notification.Seen(ctx, q, p.UserID, kind, id); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

// questions adds the result where the reader may see it.
func questions(ctx context.Context, q *dbgen.Queries, x dbgen.PollPoll, result, oversees bool) ([]Question, error) {
	rows, err := q.ListPollQuestions(ctx, x.ID)
	if err != nil {
		return nil, err
	}
	out := httpx.Convert(rows, func(r dbgen.PollQuestion) Question {
		return Question{ID: r.ID, Kind: r.Kind, Wording: r.Wording, Required: r.Required, MaxChoices: r.MaxChoices, Options: []Option{}}
	})
	options, err := q.ListPollOptions(ctx, x.ID)
	if err != nil {
		return nil, err
	}
	of := func(id uuid.UUID) *Question {
		return &out[slices.IndexFunc(out, func(a Question) bool { return a.ID == id })]
	}
	for _, o := range options {
		a := Option{ID: o.ID, Wording: o.Wording}
		if result {
			a.Votes = &o.Votes
		}
		of(o.QuestionID).Options = append(of(o.QuestionID).Options, a)
	}
	if !result {
		return out, nil
	}
	counts, err := q.CountPollAnswers(ctx, x.ID)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Answered = new(int64)
		if out[i].Kind == rating {
			out[i].Ratings = make([]int64, 5)
		}
		if out[i].Kind == words && oversees {
			out[i].Words = []string{}
		}
	}
	for _, c := range counts {
		*of(c.QuestionID).Answered = c.Ballots
	}
	ratings, err := q.ListPollRatings(ctx, x.ID)
	if err != nil {
		return nil, err
	}
	for _, r := range ratings {
		of(r.QuestionID).Ratings[r.Rating-1] = r.Votes
	}
	if oversees {
		said, err := q.ListPollWords(ctx, x.ID)
		if err != nil {
			return nil, err
		}
		for _, w := range said {
			of(w.QuestionID).Words = append(of(w.QuestionID).Words, w.Words)
		}
	}
	for i := range out {
		if x.Secret && *out[i].Answered < fewest {
			out[i].TooFew, out[i].Answered, out[i].Ratings, out[i].Words = true, nil, nil, nil
			for o := range out[i].Options {
				out[i].Options[o].Votes = nil
			}
		}
	}
	return out, nil
}

func yours(ctx context.Context, q *dbgen.Queries, x dbgen.PollPoll, userID uuid.UUID) ([]Yours, error) {
	out := []Yours{}
	add := func(y Yours, participation *uuid.UUID) error {
		y.Answered = participation != nil
		if y.Answered && !x.Secret {
			rows, err := q.ListBallotAnswers(ctx, *participation)
			if err != nil {
				return err
			}
			y.Answers = given(rows)
		}
		out = append(out, y)
		return nil
	}
	if x.Counts == home {
		rows, err := q.ListPollHomes(ctx, dbgen.ListPollHomesParams{PollID: x.ID, UserID: userID})
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if err := add(Yours{MayAnswer: true, UnitID: &r.UnitID, UnitCode: &r.Code, AnsweredBy: r.AnsweredByName}, r.ParticipationID); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	may, err := q.MayAnswerPoll(ctx, dbgen.MayAnswerPollParams{PollID: x.ID, UserID: userID})
	if err != nil {
		return nil, err
	}
	mine, err := q.GetPollPart(ctx, dbgen.GetPollPartParams{PollID: x.ID, UserID: userID})
	switch {
	case err == nil:
		err = add(Yours{MayAnswer: may}, &mine.ID)
	case !database.IsNoRows(err):
	case may:
		err = add(Yours{MayAnswer: true}, nil)
	default:
		err = nil
	}
	return out, err
}

// given puts the options that belong to one question together.
func given(rows []dbgen.ListBallotAnswersRow) []Given {
	out := []Given{}
	for _, r := range rows {
		i := slices.IndexFunc(out, func(g Given) bool { return g.QuestionID == r.QuestionID })
		if i < 0 {
			i, out = len(out), append(out, Given{QuestionID: r.QuestionID, OptionIDs: []uuid.UUID{}, Rating: r.Rating, Words: r.Words})
		}
		if r.OptionID != nil {
			out[i].OptionIDs = append(out[i].OptionIDs, *r.OptionID)
		}
	}
	return out
}

// Names is who said what in a poll that was not secret.
type Names struct {
	Items []NamedAnswers `json:"items"`
}

type NamedAnswers struct {
	// UnitCode is null where each person answers.
	UnitCode *string  `json:"unit_code"`
	Name     string   `json:"name"`
	Answers  []Spoken `json:"answers"`
}

type Spoken struct {
	QuestionID uuid.UUID `json:"question_id"`
	Text       string    `json:"text"`
}

func (s *Service) Named(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Names, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, oversees, err := load(ctx, q, p, id, authorization.PollView)
		if err != nil {
			return err
		}
		if !oversees {
			return apperr.Forbidden(authorization.PollManage)
		}
		if r.PollPoll.Secret {
			return apperr.Conflict("SECRET", "This poll is secret, so nobody can see who chose what.")
		}
		if r.PollPoll.Status != closed {
			return apperr.Conflict("NOT_CLOSED", "The answers can be seen once the poll is closed.")
		}
		rows, err := q.ListNamedAnswers(ctx, id)
		if err != nil {
			return err
		}
		out.Items = []NamedAnswers{}
		last := uuid.Nil
		for _, x := range rows {
			if x.ID != last {
				last, out.Items = x.ID, append(out.Items, NamedAnswers{UnitCode: x.UnitCode, Name: x.DisplayName, Answers: []Spoken{}})
			}
			n := &out.Items[len(out.Items)-1]
			if k := len(n.Answers) - 1; k >= 0 && n.Answers[k].QuestionID == x.QuestionID {
				n.Answers[k].Text += ", " + x.Answer
				continue
			}
			n.Answers = append(n.Answers, Spoken{x.QuestionID, x.Answer})
		}
		return nil
	})
	return out, err
}
