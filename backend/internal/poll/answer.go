package poll

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

type Answers struct {
	// UnitID says for which home, where each home has one answer.
	UnitID  *uuid.UUID `json:"unit_id"`
	Answers []Given    `json:"answers"`
}

func invalid(message string) error {
	return apperr.Invalid(apperr.Detail{Field: "answers", Message: message})
}

// check compares the answers with the questions and leaves out empty ones.
func check(asked []dbgen.PollQuestion, options []dbgen.ListPollOptionsRow, answers []Given) ([]Given, error) {
	out := []Given{}
	for _, x := range asked {
		var a Given
		for _, g := range answers {
			if g.QuestionID == x.ID {
				if a.QuestionID != uuid.Nil {
					return nil, invalid("A question is answered twice.")
				}
				a = g
			}
		}
		a.QuestionID, a.Words = x.ID, validate.Clean(a.Words)
		chosen := slices.Clone(a.OptionIDs)
		slices.SortFunc(chosen, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
		a.OptionIDs = slices.Compact(chosen)
		for _, id := range a.OptionIDs {
			if !slices.ContainsFunc(options, func(o dbgen.ListPollOptionsRow) bool { return o.ID == id && o.QuestionID == x.ID }) {
				return nil, invalid("Choose from the answers that are given.")
			}
		}
		empty := false
		switch x.Kind {
		case one, several:
			a.Rating, a.Words, empty = nil, nil, len(a.OptionIDs) == 0
			if x.Kind == one && len(a.OptionIDs) > 1 || x.Kind == several && len(a.OptionIDs) > int(*x.MaxChoices) {
				return nil, invalid("You chose more answers than you can.")
			}
		case rating:
			a.OptionIDs, a.Words, empty = nil, nil, a.Rating == nil
			if a.Rating != nil && (*a.Rating < 1 || *a.Rating > 5) {
				return nil, invalid("Choose from one to five stars.")
			}
		default:
			a.OptionIDs, a.Rating, empty = nil, nil, a.Words == nil
			if a.Words != nil && len([]rune(*a.Words)) > 2000 {
				return nil, invalid("Write at most 2000 characters.")
			}
		}
		if empty && x.Required {
			return nil, invalid("Answer every question that needs an answer.")
		}
		if !empty {
			out = append(out, a)
		}
	}
	for _, g := range answers {
		if !slices.ContainsFunc(asked, func(x dbgen.PollQuestion) bool { return x.ID == g.QuestionID }) {
			return nil, invalid("Choose from the answers that are given.")
		}
	}
	if len(out) == 0 {
		return nil, invalid("Answer at least one question.")
	}
	return out, nil
}

// Answer takes the answer of a home or a person. Until the poll closes, a later one takes its place.
func (s *Service) Answer(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Answers) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, _, err := load(ctx, q, p, id, authorization.PollAnswer); err != nil {
			return err
		}
		x, err := q.HoldPoll(ctx, id)
		if err != nil {
			return err
		}
		if !isOpen(x, time.Now()) {
			return errNotOpen
		}
		if x.Counts == person {
			in.UnitID = nil
		} else if in.UnitID == nil {
			return apperr.Invalid(apperr.Detail{Field: "unit_id", Message: "Choose the home that you answer for."})
		}
		if may, err := q.MayAnswerPoll(ctx, dbgen.MayAnswerPollParams{PollID: id, UserID: p.UserID, UnitID: in.UnitID}); err != nil {
			return err
		} else if !may {
			return apperr.Conflict("NOT_YOURS_TO_ANSWER", "You cannot answer this poll, or not for this home.")
		}
		asked, err := q.ListPollQuestions(ctx, id)
		if err != nil {
			return err
		}
		options, err := q.ListPollOptions(ctx, id)
		if err != nil {
			return err
		}
		answers, err := check(asked, options, in.Answers)
		if err != nil {
			return err
		}
		return s.put(ctx, q, p, x, in.UnitID, answers)
	})
}

func (s *Service) put(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, x dbgen.PollPoll, unitID *uuid.UUID, answers []Given) error {
	added, err := q.AddParticipation(ctx, dbgen.AddParticipationParams{TenantID: x.TenantID, SocietyID: x.SocietyID, PollID: x.ID, UnitID: unitID, UserID: p.UserID})
	if err != nil {
		return err
	}
	part, err := q.LockParticipation(ctx, dbgen.LockParticipationParams{PollID: x.ID, UnitID: unitID, UserID: p.UserID})
	if err != nil {
		return err
	}
	ballot := dbgen.AddBallotParams{TenantID: x.TenantID, SocietyID: x.SocietyID, PollID: x.ID}
	if x.Secret {
		who := p.UserID
		if unitID != nil {
			who = *unitID
		}
		ballot.VoterKey = s.box.Fingerprint("secret ballot", x.ID.String()+who.String())
	} else {
		ballot.ParticipationID = &part.ID
	}
	if added == 0 {
		n, err := q.DropBallot(ctx, dbgen.DropBallotParams{PollID: x.ID, ParticipationID: ballot.ParticipationID, VoterKey: ballot.VoterKey})
		if err != nil {
			return err
		}
		if n != 1 {
			// The key of the server has changed since. Adding another would count this home twice.
			return apperr.Conflict("CANNOT_CHANGE", "This answer can no longer be changed.")
		}
		if part.UserID != p.UserID {
			if err := q.SetParticipant(ctx, dbgen.SetParticipantParams{UserID: p.UserID, ID: part.ID}); err != nil {
				return err
			}
			if err := notification.Announce(ctx, q, x.TenantID, notification.Announcement{
				SocietyID: x.SocietyID, Topic: notification.Notices, Path: path(x), SubjectType: notification.SubjectPoll, SubjectID: x.ID, UserID: &part.UserID,
				Title: "Someone of your home has changed your answer: " + x.Title,
			}); err != nil {
				return err
			}
		}
	}
	made, err := q.AddBallot(ctx, ballot)
	if err != nil {
		return err
	}
	for _, a := range answers {
		row := dbgen.AddAnswerParams{TenantID: x.TenantID, SocietyID: x.SocietyID, PollID: x.ID, BallotID: made, QuestionID: a.QuestionID, Rating: a.Rating, Words: a.Words}
		if len(a.OptionIDs) == 0 {
			if err := q.AddAnswer(ctx, row); err != nil {
				return err
			}
		}
		for _, option := range a.OptionIDs {
			row.OptionID = &option
			if err := q.AddAnswer(ctx, row); err != nil {
				return err
			}
		}
	}
	if err := notification.Seen(ctx, q, p.UserID, notification.SubjectPoll, x.ID); err != nil {
		return err
	}
	// It says that somebody answered, and never what.
	return record(ctx, q, &p.UserID, x, "answer", map[string]any{"again": added == 0})
}
