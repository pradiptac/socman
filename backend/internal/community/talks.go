package community

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/manners"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

const (
	subjectTalk  = "advert_talk"
	mostMessages = 200
)

type NewMessage struct {
	Words string `json:"words"`
}

func (in *NewMessage) check() error {
	in.Words = strings.TrimSpace(in.Words)
	var v validate.Validator
	v.Text("words", in.Words, 1000)
	return v.Err()
}

// AnswerAdvert starts a conversation with the author, or goes on with it.
func (s *Service) AnswerAdvert(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewMessage) (talk uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		a, err := load(ctx, q, p, id)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.AdvertCreate, a.at()); err != nil {
			return err
		}
		x := a.CommunityAdvert
		switch {
		case a.mine:
			return apperr.Conflict("OWN_ADVERT", "This is your own advert.")
		case x.ByOffice:
			return apperr.Conflict("CALL_INSTEAD", "Call this service. It does not read messages here.")
		case !a.Shown:
			return errNotNow
		}
		if err := in.check(); err != nil {
			return err
		}
		t, err := q.OpenTalk(ctx, dbgen.OpenTalkParams{TenantID: x.TenantID, SocietyID: x.SocietyID, AdvertID: id, UserID: p.UserID})
		if err != nil {
			return err
		}
		talk = t.ID
		return write(ctx, q, p, t.ID, in.Words)
	})
	return talk, err
}

// loadTalk hides a conversation from everyone but the two who have it.
func loadTalk(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetTalkRow, error) {
	t, err := q.GetTalk(ctx, id)
	x := t.CommunityAdvertTalk
	if database.IsNoRows(err) || err == nil && (elsewhere(p, x.SocietyID) || p.UserID != x.UserID && p.UserID != t.AuthorID) {
		return t, apperr.NotFound("conversation")
	}
	if err != nil {
		return t, err
	}
	return t, p.Require(permission, at(x.TenantID, x.SocietyID))
}

func (s *Service) Write(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewMessage) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := loadTalk(ctx, q, p, id, authorization.AdvertCreate); err != nil {
			return err
		}
		if err := in.check(); err != nil {
			return err
		}
		return write(ctx, q, p, id, in.Words)
	})
}

// other is the other one of the two.
func other(t dbgen.GetTalkRow, one uuid.UUID) uuid.UUID {
	if one == t.AuthorID {
		return t.CommunityAdvertTalk.UserID
	}
	return t.AuthorID
}

// closed says why nobody can write in a conversation, or nothing.
func closed(t dbgen.GetTalkRow, messages int64) error {
	switch {
	// Being blocked looks the same, so nobody learns of it.
	case t.CommunityAdvertTalk.StoppedBy != nil || t.Apart:
		return apperr.Conflict("STOPPED", "This conversation was stopped.")
	case t.AdvertStatus == removed || t.AdvertStatus == hidden:
		return apperr.Conflict("ADVERT_HIDDEN", "This advert is hidden or removed, so nobody can write about it.")
	case messages >= mostMessages:
		return apperr.Conflict("TOO_MANY", "This conversation is full. Exchange phone numbers to go on.")
	}
	return nil
}

func write(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, words string) error {
	if _, err := q.LockTalk(ctx, id); err != nil {
		return err
	}
	t, err := q.GetTalk(ctx, id)
	if err != nil {
		return err
	}
	n, err := q.CountAdvertMessages(ctx, id)
	if err != nil {
		return err
	}
	if err := closed(t, n); err != nil {
		return err
	}
	if err := manners.Check(ctx, q, t.CommunityAdvertTalk.SocietyID, p.UserID, manners.Text{Field: "words", Words: words}); err != nil {
		return err
	}
	told, err := q.JustWrote(ctx, dbgen.JustWroteParams{TalkID: id, UserID: p.UserID})
	if err != nil {
		return err
	}
	x := t.CommunityAdvertTalk
	if err := q.AddAdvertMessage(ctx, dbgen.AddAdvertMessageParams{TenantID: x.TenantID, SocietyID: x.SocietyID, TalkID: id, UserID: p.UserID, Words: words}); err != nil {
		return err
	}
	to := other(t, p.UserID)
	// It says that somebody wrote, and never what.
	if err := record(ctx, q, &p.UserID, x.TenantID, x.SocietyID, "advert.write", "advert", x.AdvertID, t.Title, nil); err != nil {
		return err
	}
	// Several messages in a row are one thing to be told about.
	if told {
		return nil
	}
	return notification.Announce(ctx, q, x.TenantID, notification.Announcement{
		SocietyID: x.SocietyID, Topic: notification.Neighbours, UserID: &to, Path: "/advert-talks/" + id.String(), SubjectType: subjectTalk, SubjectID: id,
		Title: p.DisplayName + " wrote to you about: " + t.Title,
	})
}

type Message struct {
	ID        uuid.UUID `json:"id"`
	Mine      bool      `json:"mine"`
	Words     string    `json:"words"`
	CreatedAt time.Time `json:"created_at"`
}

type Talk struct {
	ID       uuid.UUID `json:"id"`
	AdvertID uuid.UUID `json:"advert_id"`
	Title    string    `json:"title"`
	// WithName is the other one of the two.
	WithName string    `json:"with_name"`
	Messages []Message `json:"messages"`
	Stopped  bool      `json:"stopped"`
	CanWrite bool      `json:"can_write"`
	// AdvertShown is false once the reader can no longer open the advert.
	AdvertShown bool `json:"advert_shown"`
	// Blocked is true if the reader blocked the other one. Whoever is blocked only sees that it stopped.
	Blocked bool `json:"blocked"`
	// Reported is true while the office has not looked at the reader's report.
	Reported bool `json:"reported"`
}

func (s *Service) Talk(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Talk, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		t, err := loadTalk(ctx, q, p, id, authorization.AdvertView)
		if err != nil {
			return err
		}
		rows, err := q.ListAdvertMessages(ctx, id)
		if err != nil {
			return err
		}
		x := t.CommunityAdvertTalk
		out = Talk{
			ID: id, AdvertID: x.AdvertID, Title: t.Title, WithName: t.AuthorName, Stopped: x.StoppedBy != nil || t.Apart, CanWrite: closed(t, int64(len(rows))) == nil && p.Holds(authorization.AdvertCreate, at(x.TenantID, x.SocietyID)),
			Messages: httpx.Convert(rows, func(m dbgen.ListAdvertMessagesRow) Message {
				return Message{m.ID, m.UserID == p.UserID, m.Words, m.CreatedAt}
			}),
		}
		if p.UserID == t.AuthorID {
			out.WithName = t.WithName
		}
		if out.Blocked, err = q.HasBlocked(ctx, dbgen.HasBlockedParams{SocietyID: x.SocietyID, UserID: p.UserID, BlockedID: other(t, p.UserID)}); err != nil {
			return err
		}
		if out.Reported, err = q.HasReported(ctx, dbgen.HasReportedParams{UserID: p.UserID, TalkID: &id}); err != nil {
			return err
		}
		_, err = load(ctx, q, p, x.AdvertID)
		out.AdvertShown = err == nil
		return notification.Seen(ctx, q, p.UserID, subjectTalk, id)
	})
	return out, err
}

// StopTalk ends a conversation for both. The advert stays.
func (s *Service) StopTalk(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		t, err := loadTalk(ctx, q, p, id, authorization.AdvertCreate)
		if err != nil {
			return err
		}
		if n, err := q.StopTalk(ctx, dbgen.StopTalkParams{StoppedBy: &p.UserID, ID: id}); err != nil || n == 0 {
			return err
		}
		x := t.CommunityAdvertTalk
		return record(ctx, q, &p.UserID, x.TenantID, x.SocietyID, "advert.stop_talk", "advert", x.AdvertID, t.Title, nil)
	})
}
