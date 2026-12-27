package poll

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/manners"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// longest is how many days a poll can stay open.
const longest = 92

type NewQuestion struct {
	Kind     string `json:"kind"`
	Wording  string `json:"wording"`
	Required bool   `json:"required"`
	// MaxChoices is for the kind several.
	MaxChoices *int16   `json:"max_choices"`
	Options    []string `json:"options"`
}

type NewPoll struct {
	// GroupID is set for a poll of a group. It stays as it is.
	GroupID     *uuid.UUID    `json:"group_id"`
	Title       string        `json:"title"`
	Description *string       `json:"description"`
	Voters      string        `json:"voters"`
	Counts      string        `json:"counts"`
	Secret      bool          `json:"secret"`
	LastDay     pgtype.Date   `json:"last_day"`
	Questions   []NewQuestion `json:"questions"`
}

func (in *NewPoll) check(today pgtype.Date) error {
	in.Title, in.Description = strings.TrimSpace(in.Title), validate.Clean(in.Description)
	var v validate.Validator
	v.Text("title", in.Title, 200)
	v.Optional("description", in.Description, 5000)
	if in.GroupID == nil {
		v.OneOf("voters", in.Voters, "owners", "residents")
	} else {
		v.OneOf("voters", in.Voters, members)
	}
	v.OneOf("counts", in.Counts, home, person)
	checkLastDay(&v, in.LastDay, today)
	v.Check(len(in.Questions) >= 1 && len(in.Questions) <= 30, "questions", "Ask at least one question and at most 30.")
	for i := range in.Questions {
		x := &in.Questions[i]
		field := func(name string) string { return fmt.Sprintf("questions.%d.%s", i, name) }
		x.Wording = strings.TrimSpace(x.Wording)
		v.OneOf(field("kind"), x.Kind, one, several, rating, words)
		v.Text(field("wording"), x.Wording, 500)
		choose := x.Kind == one || x.Kind == several
		if !choose {
			x.Options = nil
		} else {
			v.Check(len(x.Options) >= 2 && len(x.Options) <= 20, field("options"), "Give at least two answers to choose from, and at most 20.")
		}
		seen := map[string]bool{}
		for j, text := range x.Options {
			x.Options[j] = strings.TrimSpace(text)
			name := fmt.Sprintf("%s.%d", field("options"), j)
			v.Text(name, x.Options[j], 200)
			v.Check(!seen[strings.ToLower(x.Options[j])], name, "This answer is there twice.")
			seen[strings.ToLower(x.Options[j])] = true
		}
		if x.Kind != several {
			x.MaxChoices = nil
			continue
		}
		if x.MaxChoices == nil {
			n := int16(max(len(x.Options), 2)) //nolint:gosec // At most 20, or refused above.
			x.MaxChoices = &n
		}
		v.Check(*x.MaxChoices >= 2 && int(*x.MaxChoices) <= max(len(x.Options), 2), field("max_choices"), "Enter a number from 2 to the number of answers.")
	}
	return v.Err()
}

// polite checks what is written to a group. The committee asks in the name of the society.
func (in *NewPoll) polite(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, society authorization.Resource) error {
	if in.GroupID == nil {
		return nil
	}
	writer := p.UserID
	if p.Holds(authorization.PollManage, authorization.Resource{TenantID: society.TenantID, SocietyID: society.SocietyID}) {
		writer = uuid.Nil
	}
	texts := []manners.Text{{Field: "title", Words: in.Title}}
	if in.Description != nil {
		texts = append(texts, manners.Text{Field: "description", Words: *in.Description})
	}
	for _, x := range in.Questions {
		texts = append(texts, manners.Text{Field: "questions", Words: x.Wording + " " + strings.Join(x.Options, " ")})
	}
	return manners.Check(ctx, q, society.SocietyID, writer, texts...)
}

func checkLastDay(v *validate.Validator, day, today pgtype.Date) {
	v.Check(day.Valid && !day.Time.Before(today.Time) && !day.Time.After(today.Time.AddDate(0, 0, longest)), "last_day", "Choose a day from today to three months ahead.")
}

func (in *NewPoll) save(ctx context.Context, q *dbgen.Queries, tenantID, societyID, id uuid.UUID) error {
	if err := q.ClearPollOptions(ctx, id); err != nil {
		return err
	}
	if err := q.ClearPollQuestions(ctx, id); err != nil {
		return err
	}
	for i, x := range in.Questions {
		question, err := q.AddPollQuestion(ctx, dbgen.AddPollQuestionParams{
			TenantID: tenantID, SocietyID: societyID, PollID: id, Position: int16(i + 1), Kind: x.Kind, Wording: x.Wording, Required: x.Required, MaxChoices: x.MaxChoices, //nolint:gosec // At most 30.
		})
		if err != nil {
			return err
		}
		for j, text := range x.Options {
			if err := q.AddPollOption(ctx, dbgen.AddPollOptionParams{TenantID: tenantID, SocietyID: societyID, QuestionID: question, Position: int16(j + 1), Wording: text}); err != nil { //nolint:gosec // At most 20.
				return err
			}
		}
	}
	return nil
}

func (in *NewPoll) terms() map[string]any {
	return map[string]any{"voters": in.Voters, "counts": in.Counts, "secret": in.Secret, "last_day": in.LastDay, "questions": len(in.Questions)}
}

// Create writes a draft. Someone who looks after a group does it for that group, and the committee for the society.
func (s *Service) Create(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewPoll, key string) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		r := tenancy.At(society)
		if in.GroupID != nil {
			g, err := q.GetGroup(ctx, dbgen.GetGroupParams{UserID: p.UserID, ID: *in.GroupID})
			if database.IsNoRows(err) || err == nil && (g.OrganizationGroup.SocietyID != societyID || g.OrganizationGroup.Status != "active") {
				return apperr.Invalid(apperr.Detail{Field: "group_id", Message: "Choose a group of this society."})
			}
			if err != nil {
				return err
			}
			r.Owners = g.Leads
		}
		if err := p.Require(authorization.PollManage, r); err != nil {
			return err
		}
		id, err = idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: "society.poll.create", TenantID: &p.TenantID, ActorID: p.UserID, Input: []any{societyID, in}}, func() (uuid.UUID, error) {
			today, err := q.SocietyToday(ctx, societyID)
			if err != nil {
				return uuid.Nil, err
			}
			if err := in.check(today); err != nil {
				return uuid.Nil, err
			}
			if err := in.polite(ctx, q, p, r); err != nil {
				return uuid.Nil, err
			}
			made, err := q.AddPoll(ctx, dbgen.AddPollParams{
				TenantID: society.TenantID, SocietyID: societyID, GroupID: in.GroupID, Title: in.Title, Description: in.Description, Voters: in.Voters,
				Counts: in.Counts, Secret: in.Secret, LastDay: in.LastDay, CreatedBy: p.UserID,
			})
			if err != nil {
				return made, err
			}
			if err := in.save(ctx, q, society.TenantID, societyID, made); err != nil {
				return made, err
			}
			return made, record(ctx, q, &p.UserID, dbgen.PollPoll{ID: made, TenantID: society.TenantID, SocietyID: societyID, Title: in.Title}, "create", in.terms())
		})
		return err
	})
	return id, err
}

type Change struct {
	NewPoll
	Version int32 `json:"version"`
}

// change runs fn for a locked poll that the principal manages.
func (s *Service) change(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, dbgen.PollPoll, *time.Location) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, _, err := load(ctx, q, p, id, authorization.PollManage)
		if err != nil {
			return err
		}
		x, err := q.LockPoll(ctx, r.PollPoll.ID)
		if err != nil {
			return err
		}
		loc, err := zone(ctx, q, x)
		if err != nil {
			return err
		}
		return fn(q, x, loc)
	})
}

func zone(ctx context.Context, q *dbgen.Queries, x dbgen.PollPoll) (*time.Location, error) {
	society, err := q.GetSociety(ctx, x.SocietyID)
	if err != nil {
		return nil, err
	}
	return time.LoadLocation(society.Timezone)
}

// endOf is when a poll closes that can be answered on a day.
func endOf(day pgtype.Date, loc *time.Location) time.Time {
	y, m, d := day.Time.Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, loc)
}

var (
	errNotDraft = apperr.Conflict("NOT_A_DRAFT", "Only a draft can be changed.")
	errNotOpen  = apperr.Conflict("NOT_OPEN", "This poll is not open.")
)

func (s *Service) Update(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Change) error {
	return s.change(ctx, p, id, func(q *dbgen.Queries, x dbgen.PollPoll, _ *time.Location) error {
		if x.Status != draft {
			return errNotDraft
		}
		in.GroupID = x.GroupID
		today, err := q.SocietyToday(ctx, x.SocietyID)
		if err != nil {
			return err
		}
		if err := in.check(today); err != nil {
			return err
		}
		if err := in.polite(ctx, q, p, at(x, nil)); err != nil {
			return err
		}
		n, err := q.UpdatePoll(ctx, dbgen.UpdatePollParams{
			Title: in.Title, Description: in.Description, Voters: in.Voters, Counts: in.Counts, Secret: in.Secret, LastDay: in.LastDay, ID: id, Version: in.Version,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return apperr.StaleVersion()
		}
		if err := in.save(ctx, q, x.TenantID, x.SocietyID, id); err != nil {
			return err
		}
		x.Title = in.Title
		return record(ctx, q, &p.UserID, x, "update", in.terms())
	})
}

// Open lets people answer. From here on neither the questions nor who may answer change.
func (s *Service) Open(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.change(ctx, p, id, func(q *dbgen.Queries, x dbgen.PollPoll, loc *time.Location) error {
		if x.Status != draft {
			return errNotDraft
		}
		if x.GroupID != nil {
			if g, err := q.LockGroup(ctx, *x.GroupID); err != nil {
				return err
			} else if g.Status != "active" {
				return apperr.Conflict("GROUP_CLOSED", "This group is closed.")
			}
		}
		now := time.Now()
		closes := endOf(x.LastDay, loc)
		if !closes.After(now) {
			return apperr.Conflict("DAY_PASSED", "The last day of this poll has passed. Choose a later one first.")
		}
		can, err := voters(ctx, q, x)
		if err != nil {
			return err
		}
		if can == 0 {
			return apperr.Conflict("NOBODY_TO_REACH", "Nobody who may answer has a login. Invite them first.")
		}
		if x.Secret && can < fewest {
			return apperr.Conflict("TOO_FEW_TO_BE_SECRET", fmt.Sprintf("Fewer than %d can answer, so it could not stay secret. Make it an open poll.", fewest))
		}
		if n, err := q.OpenPoll(ctx, dbgen.OpenPollParams{ClosesAt: closes, ID: id}); err != nil {
			return err
		} else if n == 0 {
			return errNotDraft
		}
		x.ClosesAt = &closes
		if err := watch(ctx, q, x, now); err != nil {
			return err
		}
		if err := tell(ctx, q, x, notification.SubjectPoll, "Your answer is wanted: "+x.Title, false, p.UserID); err != nil {
			return err
		}
		return record(ctx, q, &p.UserID, x, "open", map[string]any{"voters": x.Voters, "counts": x.Counts, "secret": x.Secret, "last_day": x.LastDay})
	})
}

func voters(ctx context.Context, q *dbgen.Queries, x dbgen.PollPoll) (int64, error) {
	n, err := q.CountPollVoters(ctx, x.ID)
	if x.Counts == home {
		return n.Homes, err
	}
	return n.People, err
}

type Extension struct {
	LastDay pgtype.Date `json:"last_day"`
}

// Extend gives more time. A poll never closes earlier than people were told.
func (s *Service) Extend(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Extension) error {
	return s.change(ctx, p, id, func(q *dbgen.Queries, x dbgen.PollPoll, loc *time.Location) error {
		if !isOpen(x, time.Now()) {
			return errNotOpen
		}
		today, err := q.SocietyToday(ctx, x.SocietyID)
		if err != nil {
			return err
		}
		var v validate.Validator
		checkLastDay(&v, in.LastDay, today)
		v.Check(!in.LastDay.Valid || in.LastDay.Time.After(x.LastDay.Time), "last_day", "Choose a later day than now.")
		if err := v.Err(); err != nil {
			return err
		}
		closes := endOf(in.LastDay, loc)
		if n, err := q.ExtendPoll(ctx, dbgen.ExtendPollParams{LastDay: in.LastDay, ClosesAt: closes, ID: id}); err != nil {
			return err
		} else if n == 0 {
			return errNotOpen
		}
		before := x.LastDay
		x.LastDay, x.ClosesAt = in.LastDay, &closes
		if err := watch(ctx, q, x, time.Now()); err != nil {
			return err
		}
		if err := tell(ctx, q, x, notification.SubjectPoll, "There is more time to answer: "+x.Title, false, p.UserID); err != nil {
			return err
		}
		return record(ctx, q, &p.UserID, x, "extend", map[string]any{"before": before, "last_day": in.LastDay})
	})
}

type Reason struct {
	Reason string `json:"reason"`
}

// Withdraw stops a poll without a result, for good.
func (s *Service) Withdraw(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Reason) error {
	return s.change(ctx, p, id, func(q *dbgen.Queries, x dbgen.PollPoll, _ *time.Location) error {
		in.Reason = strings.TrimSpace(in.Reason)
		var v validate.Validator
		v.Text("reason", in.Reason, 500)
		if err := v.Err(); err != nil {
			return err
		}
		if !slices.Contains([]string{draft, open}, status(x, time.Now())) {
			return apperr.Conflict("ALREADY_OVER", "This poll is over already.")
		}
		if n, err := q.WithdrawPoll(ctx, dbgen.WithdrawPollParams{Reason: in.Reason, ID: id}); err != nil {
			return err
		} else if n == 0 {
			return apperr.Conflict("ALREADY_OVER", "This poll is over already.")
		}
		if err := q.ShuffleBallots(ctx, id); err != nil {
			return err
		}
		if x.Status == open {
			if err := tell(ctx, q, x, subjectResult, "This poll was stopped: "+x.Title, false, p.UserID); err != nil {
				return err
			}
		}
		return record(ctx, q, &p.UserID, x, "withdraw", map[string]any{"reason": in.Reason, "from": x.Status})
	})
}
