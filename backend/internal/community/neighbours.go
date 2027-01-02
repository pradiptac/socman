package community

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/manners"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// HouseRules says which version of the rules holds, and whether the reader agreed to it. Their text is in the web.
type HouseRules struct {
	Version  int16 `json:"version"`
	Accepted bool  `json:"accepted"`
	// Own is what the society added.
	Own *string `json:"own"`
}

func (s *Service) HouseRules(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out HouseRules, err error) {
	err = s.inSociety(ctx, p, societyID, authorization.AdvertView, func(q *dbgen.Queries, _ dbgen.PlatformSociety) error {
		set, err := settings(ctx, q, societyID)
		if err != nil {
			return err
		}
		out = HouseRules{Version: manners.Rules, Own: set.Rules}
		out.Accepted, err = q.RulesAccepted(ctx, dbgen.RulesAcceptedParams{SocietyID: societyID, UserID: p.UserID, Version: manners.Rules})
		return err
	})
	return out, err
}

type Agreement struct {
	Version int16 `json:"version"`
}

func (s *Service) AcceptRules(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in Agreement) error {
	return s.inSociety(ctx, p, societyID, authorization.AdvertCreate, func(q *dbgen.Queries, x dbgen.PlatformSociety) error {
		if in.Version != manners.Rules {
			return apperr.Conflict("RULES_CHANGED", "The house rules have changed. Load the page again and read them.")
		}
		had, err := q.RulesAccepted(ctx, dbgen.RulesAcceptedParams{SocietyID: societyID, UserID: p.UserID, Version: in.Version})
		if err != nil || had {
			return err
		}
		if err := q.AcceptRules(ctx, dbgen.AcceptRulesParams{TenantID: x.TenantID, SocietyID: societyID, UserID: p.UserID, Version: in.Version}); err != nil {
			return err
		}
		return record(ctx, q, &p.UserID, x.TenantID, societyID, "rules.accept", "society", societyID, x.Name, map[string]any{"version": in.Version})
	})
}

// Whom names a person by something that the reader has from them, so that nobody needs the ID of a neighbour.
// Exactly one of them is set.
type Whom struct {
	AdvertID *uuid.UUID `json:"advert_id"`
	TalkID   *uuid.UUID `json:"talk_id"`
	NoticeID *uuid.UUID `json:"notice_id"`
	ShopID   *uuid.UUID `json:"shop_id"`
	// ShopOrderID is for the other one of the two.
	ShopOrderID *uuid.UUID `json:"shop_order_id"`
}

func (in Whom) check() error {
	n := 0
	for _, id := range []*uuid.UUID{in.AdvertID, in.TalkID, in.NoticeID, in.ShopID, in.ShopOrderID} {
		if id != nil {
			n++
		}
	}
	if n != 1 {
		return apperr.BadRequest("Name exactly one advert, conversation, notice, shop or order.")
	}
	return nil
}

var errYourself = apperr.Conflict("YOURSELF", "You wrote this yourself.")

// fromLead loads a notice that somebody who looks after a group wrote, if the reader can see it.
func fromLead(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, societyID, id uuid.UUID) (dbgen.GetNoticeRow, error) {
	n, err := q.GetNotice(ctx, dbgen.GetNoticeParams{UserID: &p.UserID, ID: id})
	if database.IsNoRows(err) || err == nil && (n.SocietyID != societyID || n.Status != "published" || !n.ForReader || n.Blocked) {
		return n, apperr.NotFound("notice")
	}
	if err == nil && !n.ByLead {
		err = apperr.Conflict("FROM_THE_OFFICE", "This notice is from the office. Notices from the office always arrive.")
	}
	if err == nil && n.CreatedBy == p.UserID {
		err = errYourself
	}
	return n, err
}

// person finds who is meant.
func (in Whom) person(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, societyID uuid.UUID) (uuid.UUID, error) {
	switch {
	case in.AdvertID != nil:
		a, err := load(ctx, q, p, *in.AdvertID)
		if err == nil && a.CommunityAdvert.SocietyID != societyID {
			err = apperr.NotFound("advert")
		}
		if err == nil && a.CommunityAdvert.ByOffice {
			err = apperr.Conflict("FROM_THE_OFFICE", "The office recommends this service. Only neighbours can be blocked.")
		}
		return a.CommunityAdvert.AuthorID, err
	case in.TalkID != nil:
		t, err := loadTalk(ctx, q, p, *in.TalkID, authorization.AdvertCreate)
		if err == nil && t.CommunityAdvertTalk.SocietyID != societyID {
			err = apperr.NotFound("conversation")
		}
		return other(t, p.UserID), err
	case in.ShopID != nil:
		x, err := loadShop(ctx, q, p, *in.ShopID)
		if err == nil && x.CommunityShop.SocietyID != societyID {
			err = apperr.NotFound("shop")
		}
		return x.CommunityShop.OwnerID, err
	case in.ShopOrderID != nil:
		o, err := loadOrder(ctx, q, p, *in.ShopOrderID)
		if err == nil && o.CommunityShopOrder.SocietyID != societyID {
			err = apperr.NotFound("order")
		}
		if o.OwnerID == p.UserID {
			return o.CommunityShopOrder.BuyerID, err
		}
		return o.OwnerID, err
	default:
		n, err := fromLead(ctx, q, p, societyID, *in.NoticeID)
		return n.CreatedBy, err
	}
}

// Block keeps two people apart: neither sees adverts of the other nor writes to them, and what the blocked one writes
// to a group does not arrive. The blocked person is not told.
func (s *Service) Block(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in Whom) error {
	if err := in.check(); err != nil {
		return err
	}
	return s.inSociety(ctx, p, societyID, authorization.AdvertCreate, func(q *dbgen.Queries, x dbgen.PlatformSociety) error {
		who, err := in.person(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if who == p.UserID {
			return errYourself
		}
		n, err := q.BlockPerson(ctx, dbgen.BlockPersonParams{TenantID: x.TenantID, SocietyID: societyID, UserID: p.UserID, BlockedID: who})
		if err != nil || n == 0 {
			return err
		}
		return recordBlock(ctx, q, p, x.TenantID, societyID, "person.block", who)
	})
}

func recordBlock(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, tenantID, societyID uuid.UUID, action string, who uuid.UUID) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: &tenantID, SocietyID: &societyID, ActorID: &p.UserID, Action: "community." + action, ResourceType: "user", ResourceID: &who, Outcome: audit.Success,
	})
}

type Blocked struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type BlockedList struct {
	Items []Blocked `json:"items"`
}

func (s *Service) BlockedPeople(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out BlockedList, err error) {
	err = s.inSociety(ctx, p, societyID, authorization.AdvertView, func(q *dbgen.Queries, _ dbgen.PlatformSociety) error {
		rows, err := q.ListBlocked(ctx, dbgen.ListBlockedParams{SocietyID: societyID, UserID: p.UserID})
		out.Items = httpx.Convert(rows, func(r dbgen.ListBlockedRow) Blocked { return Blocked(r) })
		return err
	})
	return out, err
}

func (s *Service) Unblock(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		b, err := q.GetBlock(ctx, id)
		if database.IsNoRows(err) || err == nil && (b.UserID != p.UserID || elsewhere(p, b.SocietyID)) {
			return apperr.NotFound("blocked person")
		}
		if err != nil {
			return err
		}
		if err := p.Require(authorization.AdvertCreate, at(b.TenantID, b.SocietyID)); err != nil {
			return err
		}
		if n, err := q.DropBlock(ctx, id); err != nil || n == 0 {
			return err
		}
		return recordBlock(ctx, q, p, b.TenantID, b.SocietyID, "person.unblock", b.BlockedID)
	})
}

// NewPostReport is about a conversation or a notice of a group. Whoever reports a conversation shows it to the office.
type NewPostReport struct {
	NewReport
	TalkID   *uuid.UUID `json:"talk_id"`
	NoticeID *uuid.UUID `json:"notice_id"`
}

const subjectReport = "post_report"

func (s *Service) Report(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewPostReport) error {
	in.Words = validate.Clean(in.Words)
	if err := (Whom{TalkID: in.TalkID, NoticeID: in.NoticeID}).check(); err != nil {
		return err
	}
	if err := in.check(); err != nil {
		return err
	}
	return s.inSociety(ctx, p, societyID, authorization.AdvertCreate, func(q *dbgen.Queries, x dbgen.PlatformSociety) error {
		about, err := (Whom{TalkID: in.TalkID, NoticeID: in.NoticeID}).person(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		n, err := q.AddReport(ctx, dbgen.AddReportParams{TenantID: x.TenantID, SocietyID: societyID, TalkID: in.TalkID, NoticeID: in.NoticeID, UserID: p.UserID, Reason: in.Reason, Words: in.Words})
		if err != nil || n == 0 {
			return err
		}
		id, err := q.LastReportOf(ctx, dbgen.LastReportOfParams{UserID: p.UserID, TalkID: in.TalkID, NoticeID: in.NoticeID})
		if err != nil {
			return err
		}
		title := "Someone reported a notice in a group"
		if in.TalkID != nil {
			title = "Someone reported a conversation"
		}
		if err := notification.Announce(ctx, q, x.TenantID, notification.Announcement{
			SocietyID: societyID, Topic: notification.Neighbours, Permission: authorization.AdvertModerate, Path: "/reported-posts/" + id.String(),
			SubjectType: subjectReport, SubjectID: id, Title: title, Except: about,
		}); err != nil {
			return err
		}
		return record(ctx, q, &p.UserID, x.TenantID, societyID, "post.report", "post_report", id, "", map[string]any{"reason": in.Reason})
	})
}

type PostReportItem struct {
	ID uuid.UUID `json:"id"`
	// Kind is conversation or notice.
	Kind string `json:"kind"`
	// Title is that of the notice, or of the advert that the conversation is about.
	Title     string    `json:"title"`
	GroupName string    `json:"group_name"`
	About     string    `json:"about"`
	Reporter  string    `json:"reporter"`
	Reason    string    `json:"reason"`
	Words     *string   `json:"words"`
	CreatedAt time.Time `json:"created_at"`
	// Removed is null until the office has decided.
	Removed   *bool      `json:"removed"`
	DecidedBy string     `json:"decided_by"`
	DecidedAt *time.Time `json:"decided_at"`
}

func kindOf(talk *uuid.UUID) string {
	if talk != nil {
		return "conversation"
	}
	return "notice"
}

func (s *Service) getReports(rec endpoint.Record) httpx.HandlerFunc {
	return endpointPage(rec, func(r *http.Request, p *authorization.Principal, societyID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[PostReportItem], err error) {
		list := r.URL.Query().Get("list")
		if list != "" && list != "decided" {
			return page, apperr.BadRequest("This list is not valid.")
		}
		ctx := r.Context()
		err = s.inSociety(ctx, p, societyID, authorization.AdvertModerate, func(q *dbgen.Queries, _ dbgen.PlatformSociety) error {
			rows, err := q.ListReports(ctx, dbgen.ListReportsParams{SocietyID: societyID, ReaderID: p.UserID, Decided: list != "", BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
			page = httpx.NewPage(rows, c,
				func(r dbgen.ListReportsRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
				func(r dbgen.ListReportsRow) PostReportItem {
					return PostReportItem{r.ID, kindOf(r.TalkID), r.Title, r.GroupName, r.About, r.Reporter, r.Reason, r.Words, r.CreatedAt, r.Removed, r.DecidedByName, r.DecidedAt}
				})
			return err
		})
		return page, err
	})
}

type SaidBy struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Words     string    `json:"words"`
	CreatedAt time.Time `json:"created_at"`
}

type PostReport struct {
	PostReportItem
	// Body is the text of the notice.
	Body string `json:"body"`
	// Messages is the conversation up to the report.
	Messages []SaidBy `json:"messages"`
}

// loadReport hides a report from the person that it is about, also when they work in the office.
func loadReport(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (dbgen.GetReportRow, error) {
	r, err := q.GetReport(ctx, id)
	x := r.CommunityReport
	if database.IsNoRows(err) || err == nil && (elsewhere(p, x.SocietyID) || r.AboutID == p.UserID) {
		return r, apperr.NotFound("report")
	}
	if err != nil {
		return r, err
	}
	return r, hide(p, p.Require(authorization.AdvertModerate, at(x.TenantID, x.SocietyID)), authorization.AdvertModerate, at(x.TenantID, x.SocietyID), "report")
}

func (s *Service) PostReport(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out PostReport, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := loadReport(ctx, q, p, id)
		if err != nil {
			return err
		}
		x := r.CommunityReport
		out = PostReport{
			PostReportItem: PostReportItem{x.ID, kindOf(x.TalkID), r.Title, r.GroupName, r.About, r.Reporter, x.Reason, x.Words, x.CreatedAt, x.Removed, r.DecidedByName, x.DecidedAt},
			Body:           r.Body, Messages: []SaidBy{},
		}
		if x.TalkID != nil {
			rows, err := q.ListReportedMessages(ctx, dbgen.ListReportedMessagesParams{TalkID: *x.TalkID, Until: x.CreatedAt})
			if err != nil {
				return err
			}
			out.Messages = httpx.Convert(rows, func(m dbgen.ListReportedMessagesRow) SaidBy { return SaidBy(m) })
			// Reading what two people wrote to each other leaves a trace.
			if err := record(ctx, q, &p.UserID, x.TenantID, x.SocietyID, "post.read_reported", "post_report", id, "", nil); err != nil {
				return err
			}
		}
		return notification.Seen(ctx, q, p.UserID, subjectReport, id)
	})
	return out, err
}

type Decision struct {
	// Remove withdraws the notice or stops the conversation. Otherwise nothing is wrong with it.
	Remove bool `json:"remove"`
	// Reason is for the one who wrote it. It is needed to remove a notice.
	Reason string `json:"reason"`
}

func (s *Service) DecideReport(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Decision) error {
	in.Reason = strings.TrimSpace(in.Reason)
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := loadReport(ctx, q, p, id)
		if err != nil {
			return err
		}
		x := r.CommunityReport
		if in.Remove {
			var v validate.Validator
			v.Text("reason", in.Reason, 500)
			if err := v.Err(); err != nil {
				return err
			}
		}
		reports, err := q.DecideReports(ctx, dbgen.DecideReportsParams{DecidedBy: &p.UserID, Removed: in.Remove, TalkID: x.TalkID, NoticeID: x.NoticeID})
		if err != nil {
			return err
		}
		if len(reports) == 0 {
			return apperr.Conflict("ALREADY_DECIDED", "Somebody has already decided about this.")
		}
		tell := func(who uuid.UUID, title, path string) error {
			return notification.Announce(ctx, q, x.TenantID, notification.Announcement{
				SocietyID: x.SocietyID, Topic: notification.Neighbours, UserID: &who, Path: path, SubjectType: subjectReport, SubjectID: id, Title: title,
			})
		}
		if in.Remove && x.TalkID != nil {
			if _, err := q.StopTalk(ctx, dbgen.StopTalkParams{StoppedBy: &p.UserID, ID: *x.TalkID}); err != nil {
				return err
			}
			if err := tell(r.AboutID, "The office stopped your conversation about: "+r.Title+" ("+in.Reason+")", "/advert-talks/"+x.TalkID.String()); err != nil {
				return err
			}
		}
		if in.Remove && x.NoticeID != nil {
			n, err := q.WithdrawNotice(ctx, dbgen.WithdrawNoticeParams{Reason: in.Reason, ID: *x.NoticeID})
			if err != nil {
				return err
			}
			if n > 0 {
				if err := tell(r.AboutID, "The office removed your notice: "+r.Title+" ("+in.Reason+")", "/groups"); err != nil {
					return err
				}
			}
		}
		for _, done := range reports {
			if err := tell(done.UserID, "The office has looked at your report about: "+r.Title, "/house-rules"); err != nil {
				return err
			}
		}
		return record(ctx, q, &p.UserID, x.TenantID, x.SocietyID, "post.decide", "post_report", id, r.Title, map[string]any{"removed": in.Remove, "reason": in.Reason})
	})
}

// ownWords checks the words that a society adds to our list.
func ownWords(words []string) ([]string, error) {
	out := []string{}
	var v validate.Validator
	v.Check(len(words) <= 200, "own_words", "Add at most 200 words.")
	for _, w := range words {
		w = strings.TrimSpace(w)
		v.Check(manners.One(w) && len(w) <= 100, "own_words", "Write single words, without spaces or signs.")
		out = append(out, w)
	}
	return out, v.Err()
}

func moderates(p *authorization.Principal, society dbgen.PlatformSociety) bool {
	return p.HoldsToRead(authorization.AdvertModerate, tenancy.At(society))
}
