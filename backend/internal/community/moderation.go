package community

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

func path(a dbgen.CommunityAdvert) string { return "/adverts/" + a.ID.String() }

func tellAuthor(ctx context.Context, q *dbgen.Queries, a dbgen.CommunityAdvert, title string) error {
	return notification.Announce(ctx, q, a.TenantID, notification.Announcement{
		SocietyID: a.SocietyID, Topic: notification.Neighbours, UserID: &a.AuthorID, Path: path(a), SubjectType: subjectAdvert, SubjectID: a.ID, Title: title + a.Title,
	})
}

func tellOffice(ctx context.Context, q *dbgen.Queries, a dbgen.CommunityAdvert, title string) error {
	return notification.Announce(ctx, q, a.TenantID, notification.Announcement{
		SocietyID: a.SocietyID, Topic: notification.Neighbours, Permission: authorization.AdvertModerate, Path: path(a), SubjectType: subjectAdvert, SubjectID: a.ID,
		Title: title + a.Title, Except: a.AuthorID,
	})
}

type NewReport struct {
	Reason string  `json:"reason"`
	Words  *string `json:"words"`
}

func (in *NewReport) check() error {
	var v validate.Validator
	v.OneOf("reason", in.Reason, "forbidden", "cheating", "rude", "wrong", "other")
	v.Optional("words", in.Words, 1000)
	v.Check(in.Reason != "other" || in.Words != nil, "words", "Write what is wrong.")
	return v.Err()
}

// ReportAdvert tells the office that something is wrong. The third home hides the advert until the office has looked.
func (s *Service) ReportAdvert(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewReport) error {
	in.Words = validate.Clean(in.Words)
	return s.change(ctx, p, id, func(q *dbgen.Queries, a advert) error {
		x := a.CommunityAdvert
		if err := p.Require(authorization.AdvertCreate, a.at()); err != nil {
			return err
		}
		if a.mine {
			return apperr.Conflict("OWN_ADVERT", "This is your own advert.")
		}
		if !a.Shown {
			return errNotNow
		}
		if err := in.check(); err != nil {
			return err
		}
		unit, err := q.FirstUnitOf(ctx, dbgen.FirstUnitOfParams{SocietyID: x.SocietyID, UserID: p.UserID})
		if database.IsNoRows(err) {
			return apperr.Conflict("NOT_A_RESIDENT", "Only people who own or live in a unit here can do this.")
		}
		if err != nil {
			return err
		}
		n, err := q.ReportAdvert(ctx, dbgen.ReportAdvertParams{TenantID: x.TenantID, SocietyID: x.SocietyID, AdvertID: id, UserID: p.UserID, UnitID: unit, Reason: in.Reason, Words: in.Words})
		if err != nil || n == 0 {
			return err
		}
		homes, err := q.CountNewReporters(ctx, id)
		if err != nil {
			return err
		}
		if homes >= enoughReports {
			if err := q.SetAdvertStatus(ctx, dbgen.SetAdvertStatusParams{Status: hidden, ID: id}); err != nil {
				return err
			}
			if !x.ByOffice {
				if err := tellAuthor(ctx, q, x, "Your advert is hidden until the office has looked at it: "); err != nil {
					return err
				}
			}
			if err := tellOffice(ctx, q, x, "Three homes reported an advert, so it is hidden: "); err != nil {
				return err
			}
		} else if err := tellOffice(ctx, q, x, "Someone reported an advert: "); err != nil {
			return err
		}
		return note(ctx, q, p, x, "report", map[string]any{"reason": in.Reason, "hidden": homes >= enoughReports})
	})
}

type Removal struct {
	Reason string `json:"reason"`
}

// decide is for the office. Nobody decides about their own advert.
func (s *Service) decide(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, advert) error) error {
	return s.change(ctx, p, id, func(q *dbgen.Queries, a advert) error {
		if err := p.Require(authorization.AdvertModerate, a.at()); err != nil {
			return err
		}
		if a.mine {
			return apperr.Conflict("OWN_ADVERT", "This is your own advert, so somebody else of the office decides.")
		}
		if err := fn(q, a); err != nil {
			return err
		}
		return q.DecideAdvertReports(ctx, id)
	})
}

func (s *Service) RemoveAdvert(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Removal) error {
	in.Reason = strings.TrimSpace(in.Reason)
	return s.decide(ctx, p, id, func(q *dbgen.Queries, x advert) error {
		a := x.CommunityAdvert
		var v validate.Validator
		v.Text("reason", in.Reason, 500)
		if err := v.Err(); err != nil {
			return err
		}
		if a.Status != open && a.Status != hidden {
			return errNotNow
		}
		if err := q.SetAdvertStatus(ctx, dbgen.SetAdvertStatusParams{Status: removed, Reason: &in.Reason, ID: id}); err != nil {
			return err
		}
		if err := tellAuthor(ctx, q, a, "The office removed your advert: "); err != nil {
			return err
		}
		return note(ctx, q, p, a, "remove", map[string]any{"reason": in.Reason})
	})
}

// KeepAdvert says that nothing is wrong, and shows a hidden or removed advert again, for a week at least.
func (s *Service) KeepAdvert(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.decide(ctx, p, id, func(q *dbgen.Queries, x advert) error {
		a := x.CommunityAdvert
		if a.Status == ended {
			return errNotNow
		}
		if a.Status != open {
			if err := q.SetAdvertStatus(ctx, dbgen.SetAdvertStatusParams{Status: open, ID: id}); err != nil {
				return err
			}
			if ends := plus(x.Today, renewable); ends.Time.After(a.EndsOn.Time) {
				society, err := q.GetSociety(ctx, a.SocietyID)
				if err != nil {
					return err
				}
				_, loc, err := today(society)
				if err != nil {
					return err
				}
				if err := q.RenewAdvert(ctx, dbgen.RenewAdvertParams{EndsOn: ends, ID: id}); err != nil {
					return err
				}
				if err := watchAdvert(ctx, q, a.TenantID, id, ends, loc); err != nil {
					return err
				}
			}
			if err := tellAuthor(ctx, q, a, "Your advert can be seen again: "); err != nil {
				return err
			}
		}
		return note(ctx, q, p, a, "keep", map[string]any{"from": a.Status})
	})
}
