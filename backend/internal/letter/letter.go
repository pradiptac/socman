// Package letter issues the letters of a society's office: that a home owes nothing, that somebody lives there, or what the
// society itself has words for. The office writes and confirms the words. See ADR-0084.
package letter

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/letter/lettercheck"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// noDues is the kind that is not issued while something is unpaid.
const noDues = "no_dues"

var kinds = []string{noDues, "residence", "permission", "other"}

// What becomes of a letter.
const (
	asked     = "asked"
	issued    = "issued"
	declined  = "declined"
	withdrawn = "withdrawn"
	cancelled = "cancelled"
)

const maxBody = 6000

type Service struct {
	db    *database.DB
	check lettercheck.Service
}

func NewService(db *database.DB) *Service { return &Service{db, lettercheck.New(db)} }

func (s *Service) Routes() []httpx.Route {
	society := endpoint.Record{Param: "societyId", What: "society"}
	unit := endpoint.Record{Param: "unitId", What: "unit"}
	template := endpoint.Record{Param: "letterTemplateId", What: "wording"}
	letter := endpoint.Record{Param: "letterId", What: "letter"}
	route := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.Permitted, Permission: permission, Handler: h}
	}
	view, ask, manage := authorization.LetterView, authorization.LetterRequest, authorization.LetterManage
	return []httpx.Route{
		route("GET", "/societies/{societyId}/letter-templates", view, endpoint.Get(society, s.Templates)),
		route("POST", "/societies/{societyId}/letter-templates", manage, endpoint.CreateOnce(society, s.AddTemplate)),
		route("PATCH", "/letter-templates/{letterTemplateId}", manage, endpoint.Act(template, s.UpdateTemplate)),
		route("POST", "/letter-templates/{letterTemplateId}/confirm", manage, endpoint.Act(template, s.ConfirmTemplate)),
		route("POST", "/letter-templates/{letterTemplateId}/retire", manage, endpoint.Do(template, s.RetireTemplate)),
		route("GET", "/societies/{societyId}/letters", view, s.getLetters(society)),
		route("POST", "/units/{unitId}/letters", ask, endpoint.CreateOnce(unit, s.Ask)),
		route("GET", "/letters/{letterId}", view, endpoint.Get(letter, s.Letter)),
		route("POST", "/letters/{letterId}/issue", manage, endpoint.Act(letter, s.Issue)),
		route("POST", "/letters/{letterId}/decline", manage, endpoint.Act(letter, s.Decline)),
		route("POST", "/letters/{letterId}/withdraw", ask, endpoint.Do(letter, s.Withdraw)),
		route("POST", "/letters/{letterId}/cancel", manage, endpoint.Act(letter, s.Cancel)),
		{Method: "POST", Path: "/letter-checks", Access: httpx.Public, Handler: s.postCheck},
	}
}

type Template struct {
	ID    uuid.UUID `json:"id"`
	Kind  string    `json:"kind"`
	Title string    `json:"title"`
	// Body is null for those who can only ask.
	Body        *string    `json:"body"`
	MayAsk      bool       `json:"may_ask"`
	Status      string     `json:"status"`
	ConfirmedBy *string    `json:"confirmed_by"`
	ConfirmedAt *time.Time `json:"confirmed_at"`
	Version     int32      `json:"version"`
}

// Templates lists the wordings. Residents get those they can ask for, without the words.
func (s *Service) Templates(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []Template, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		here, all, err := reach(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		rows, err := q.ListLetterTemplates(ctx, dbgen.ListLetterTemplatesParams{SocietyID: societyID, Everything: all && p.Holds(authorization.LetterManage, here)})
		out = httpx.Convert(rows, func(r dbgen.ListLetterTemplatesRow) Template {
			t := Template{r.ID, r.Kind, r.Title, nil, r.MayAsk, r.Status, nil, nil, r.Version}
			if all {
				t.Body, t.ConfirmedBy, t.ConfirmedAt = &r.Body, r.ConfirmedByName, r.ConfirmedAt
			}
			return t
		})
		return err
	})
	return out, err
}

// reach says whether the principal sees everybody's letters in a society, or only their own.
func reach(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, societyID uuid.UUID) (here authorization.Resource, all bool, err error) {
	society, err := tenancy.LoadSociety(ctx, q, p, societyID)
	if err != nil {
		return here, false, err
	}
	here = tenancy.At(society)
	if p.Holds(authorization.LetterView, here) {
		return here, true, nil
	}
	own := here
	own.Owners = []uuid.UUID{p.UserID}
	return here, false, p.Require(authorization.LetterView, own)
}

// gaps are what a wording can leave open. Each is filled when the letter is issued.
var gaps = []string{"name", "home", "society", "date", "details"}

var gap = regexp.MustCompile(`\{[^{}]*\}`)

type NewTemplate struct {
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	MayAsk bool   `json:"may_ask"`
}

func checkWords(v *validate.Validator, title, body *string) {
	*title, *body = strings.Join(strings.Fields(*title), " "), strings.TrimSpace(strings.ReplaceAll(*body, "\r\n", "\n"))
	v.Text("title", *title, 120)
	v.Text("body", *body, maxBody)
	for _, found := range gap.FindAllString(*body, -1) {
		if !slices.Contains(gaps, strings.Trim(found, "{}")) {
			v.Check(false, "body", "Only these gaps are filled: {name}, {home}, {society}, {date} and {details}.")
			break
		}
	}
}

func (s *Service) AddTemplate(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewTemplate, key string) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.LetterManage, tenancy.At(society)); err != nil {
			return err
		}
		var v validate.Validator
		v.OneOf("kind", in.Kind, kinds...)
		checkWords(&v, &in.Title, &in.Body)
		if err := v.Err(); err != nil {
			return err
		}
		id, err = once(ctx, q, p, "society.letter_template.create", key, []any{societyID, in}, func() (uuid.UUID, error) {
			id, err := q.AddLetterTemplate(ctx, dbgen.AddLetterTemplateParams{
				TenantID: society.TenantID, SocietyID: societyID, Kind: in.Kind, Title: in.Title, Body: in.Body, MayAsk: in.MayAsk, CreatedBy: p.UserID,
			})
			if err != nil {
				return id, sameTitle(err)
			}
			return id, record(ctx, q, p, "society.letter_template.create", "letter_template", id, societyID, map[string]any{"target": in.Title, "kind": in.Kind})
		})
		return err
	})
	return id, err
}

func sameTitle(err error) error {
	if database.Violated(err) == "letter_templates_title" {
		return apperr.Invalid(apperr.Detail{Field: "title", Message: "There is a letter with this name already."})
	}
	return err
}

// Version names what somebody looked at, so that a change in between is noticed.
type Version struct {
	Version int32 `json:"version"`
}

type TemplateChange struct {
	Title   string `json:"title"`
	Body    string `json:"body"`
	MayAsk  bool   `json:"may_ask"`
	Version int32  `json:"version"`
}

func (s *Service) UpdateTemplate(ctx context.Context, p *authorization.Principal, id uuid.UUID, in TemplateChange) error {
	return s.changeTemplate(ctx, p, id, func(q *dbgen.Queries, t dbgen.OrganizationLetterTemplate) error {
		var v validate.Validator
		checkWords(&v, &in.Title, &in.Body)
		if err := v.Err(); err != nil {
			return err
		}
		if t.Version != in.Version {
			return apperr.StaleVersion()
		}
		if err := q.UpdateLetterTemplate(ctx, dbgen.UpdateLetterTemplateParams{Title: in.Title, Body: in.Body, MayAsk: in.MayAsk, ID: id}); err != nil {
			return sameTitle(err)
		}
		meta := audit.Changes("title", t.Title, in.Title)
		meta["target"], meta["new_words"], meta["may_ask"] = in.Title, in.Body != t.Body, in.MayAsk
		return record(ctx, q, p, "society.letter_template.update", "letter_template", id, t.SocietyID, meta)
	})
}

// ConfirmTemplate says that the society stands behind these words. Nobody can ask for the letter before.
func (s *Service) ConfirmTemplate(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Version) error {
	return s.changeTemplate(ctx, p, id, func(q *dbgen.Queries, t dbgen.OrganizationLetterTemplate) error {
		if t.Version != in.Version {
			return apperr.StaleVersion()
		}
		if t.Status == "active" {
			return nil
		}
		if err := q.ConfirmLetterTemplate(ctx, dbgen.ConfirmLetterTemplateParams{ConfirmedBy: p.UserID, ID: id}); err != nil {
			return err
		}
		return record(ctx, q, p, "society.letter_template.confirm", "letter_template", id, t.SocietyID, map[string]any{"target": t.Title})
	})
}

func (s *Service) RetireTemplate(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeTemplate(ctx, p, id, func(q *dbgen.Queries, t dbgen.OrganizationLetterTemplate) error {
		if err := q.RetireLetterTemplate(ctx, id); err != nil {
			return err
		}
		return record(ctx, q, p, "society.letter_template.retire", "letter_template", id, t.SocietyID, map[string]any{"target": t.Title})
	})
}

func (s *Service) changeTemplate(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, dbgen.OrganizationLetterTemplate) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		t, err := q.LockLetterTemplate(ctx, id)
		if database.IsNoRows(err) || err == nil && (t.SocietyID != p.SocietyID || t.Status == "retired") {
			return apperr.NotFound("wording")
		}
		if err != nil {
			return err
		}
		if err := p.Require(authorization.LetterManage, authorization.Resource{ID: id, TenantID: t.TenantID, SocietyID: t.SocietyID}); err != nil {
			return err
		}
		return fn(q, t)
	})
}

type ListItem struct {
	ID          uuid.UUID   `json:"id"`
	Kind        string      `json:"kind"`
	Title       string      `json:"title"`
	UnitID      uuid.UUID   `json:"unit_id"`
	UnitCode    string      `json:"unit_code"`
	Name        string      `json:"name"`
	Status      string      `json:"status"`
	Number      *int32      `json:"number"`
	IssuedOn    pgtype.Date `json:"issued_on"`
	ValidUntil  pgtype.Date `json:"valid_until"`
	RequestedBy string      `json:"requested_by"`
	RequestedAt time.Time   `json:"requested_at"`
}

func (s *Service) getLetters(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		open := r.URL.Query().Get("open") == "true"
		return endpoint.Page(rec, func(ctx context.Context, p *authorization.Principal, id uuid.UUID, c httpx.Cursor) (httpx.PageOf[ListItem], error) {
			return s.Letters(ctx, p, id, c, open)
		})(w, r)
	}
}

// Letters lists letters, newest first. A resident gets those they asked for themselves.
func (s *Service) Letters(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, c httpx.Cursor, open bool) (page httpx.PageOf[ListItem], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		_, all, err := reach(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		in := dbgen.ListLettersParams{SocietyID: societyID, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, OpenOnly: open, RowLimit: c.Fetch()}
		if !all {
			in.OnlyFor = &p.UserID
		}
		rows, err := q.ListLetters(ctx, in)
		page = httpx.NewPage(rows, c, func(r dbgen.ListLettersRow) (time.Time, uuid.UUID) { return r.RequestedAt, r.ID }, func(r dbgen.ListLettersRow) ListItem {
			return ListItem{r.ID, r.Kind, r.Title, r.UnitID, r.UnitCode, r.Name, r.Status, r.Number, r.IssuedOn, r.ValidUntil, r.RequestedByName, r.RequestedAt}
		})
		return err
	})
	return page, err
}

// Head is what stands above a letter.
type Head struct {
	Society            string          `json:"society"`
	RegisteredName     *string         `json:"registered_name"`
	RegistrationNumber *string         `json:"registration_number"`
	Address            json.RawMessage `json:"address"`
}

type Letter struct {
	ListItem
	Details *string `json:"details"`
	Reason  *string `json:"reason"`
	Head    Head    `json:"head"`
	// Body is what was issued. Before that it is null, and Draft holds the words with the gaps filled, for those who can issue it.
	Body      *string    `json:"body"`
	Draft     *string    `json:"draft"`
	CheckCode *string    `json:"check_code"`
	DecidedBy *string    `json:"decided_by"`
	DecidedAt *time.Time `json:"decided_at"`
	// An issued letter keeps who issued it beside who cancelled it.
	CancelledBy *string    `json:"cancelled_by"`
	CancelledAt *time.Time `json:"cancelled_at"`
	// WordingVersion names the wording behind the draft, so that nobody issues words that they have not read.
	WordingVersion *int32 `json:"wording_version"`
	// DueMinor is what the home owes, for a letter about dues and those who can issue it.
	DueMinor    *int64  `json:"due_minor"`
	Currency    *string `json:"currency"`
	CanWithdraw bool    `json:"can_withdraw"`
	CanDecide   bool    `json:"can_decide"`
	CanCancel   bool    `json:"can_cancel"`
}

func (s *Service) Letter(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Letter, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, at, err := load(ctx, q, p, id, authorization.LetterView)
		if err != nil {
			return err
		}
		l := r.OrganizationLetter
		office := p.Holds(authorization.LetterManage, at)
		out = Letter{
			ListItem: ListItem{l.ID, l.Kind, l.Title, l.UnitID, r.UnitCode, l.Name, l.Status, l.Number, l.IssuedOn, l.ValidUntil, r.RequestedByName, l.RequestedAt},
			Details:  l.Details, Reason: l.Reason, Head: Head{r.SocietyName, r.RegisteredName, r.RegistrationNumber, r.Address},
			Body: l.Body, CheckCode: l.CheckCode, DecidedBy: r.DecidedByName, DecidedAt: l.DecidedAt, CancelledBy: r.CancelledByName, CancelledAt: l.CancelledAt,
			CanWithdraw: l.Status == asked && l.RequestedBy == p.UserID, CanDecide: l.Status == asked && office, CanCancel: l.Status == issued && office,
		}
		if out.CanDecide {
			today, err := q.SocietyToday(ctx, l.SocietyID)
			if err != nil {
				return err
			}
			draft := fill(r, today)
			out.Draft, out.WordingVersion = &draft, &r.TemplateVersion
			if l.Kind == noDues {
				due, err := q.GetLeaving(ctx, dbgen.GetLeavingParams{UnitID: l.UnitID, SocietyID: l.SocietyID, Today: today})
				if err != nil && !database.IsNoRows(err) {
					return err
				}
				if err == nil {
					out.DueMinor, out.Currency = &due.DueMinor, &due.Currency
				}
			}
		}
		return notification.Seen(ctx, q, p.UserID, "letter", id)
	})
	return out, err
}

// fill puts what is known into the gaps, in one go: a gap inside what a resident wrote stays a word.
func fill(r dbgen.GetLetterRow, today pgtype.Date) string {
	l := r.OrganizationLetter
	details := ""
	if l.Details != nil {
		details = *l.Details
	}
	return strings.TrimSpace(strings.NewReplacer("{home}", r.UnitCode, "{society}", r.SocietyName, "{date}", today.Time.Format("2 January 2006"), "{name}", l.Name, "{details}", details).Replace(r.TemplateBody))
}

// load finds a letter. Somebody who lives in the home too does not see it: what it is for may be private.
func load(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetLetterRow, authorization.Resource, error) {
	r, err := q.GetLetter(ctx, id)
	l := r.OrganizationLetter
	at := authorization.Resource{ID: l.ID, TenantID: l.TenantID, SocietyID: l.SocietyID, BuildingID: r.BuildingID, UnitID: l.UnitID, Owners: []uuid.UUID{l.RequestedBy}}
	if database.IsNoRows(err) || err == nil && (l.SocietyID != p.SocietyID || !p.Holds(authorization.LetterView, at)) {
		return r, at, apperr.NotFound("letter")
	}
	if err != nil {
		return r, at, err
	}
	return r, at, p.Require(permission, at)
}

type NewLetter struct {
	TemplateID uuid.UUID `json:"template_id"`
	// Name is the person whom it is about. Residents can leave it out for themselves.
	Name    string  `json:"name"`
	Details *string `json:"details"`
}

// Ask wants a letter for a home. Residents ask for their own home, and the office for any.
func (s *Service) Ask(ctx context.Context, p *authorization.Principal, unitID uuid.UUID, in NewLetter, key string) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		u, err := q.GetUnit(ctx, unitID)
		if database.IsNoRows(err) || err == nil && u.SocietyID != p.SocietyID {
			return apperr.NotFound("unit")
		}
		if err != nil {
			return err
		}
		at := authorization.Resource{ID: u.ID, TenantID: u.TenantID, SocietyID: u.SocietyID, BuildingID: u.BuildingID, UnitID: u.ID}
		office := p.Holds(authorization.LetterRequest, at)
		logins, err := q.ListUnitLogins(ctx, unitID)
		if err != nil {
			return err
		}
		owns := false
		for _, l := range logins {
			if l.UserID != nil {
				at.Owners = append(at.Owners, *l.UserID)
				owns = owns || *l.UserID == p.UserID && l.Relation == "owner"
			}
		}
		if !p.Holds(authorization.LetterRequest, at) {
			return apperr.NotFound("unit")
		}
		in.Name, in.Details = strings.Join(strings.Fields(in.Name), " "), validate.Clean(in.Details)
		if in.Name == "" && !office {
			self, err := q.GetResidentOfLogin(ctx, dbgen.GetResidentOfLoginParams{SocietyID: u.SocietyID, UserID: p.UserID})
			if err != nil {
				return err
			}
			in.Name = self.DisplayName
		}
		var v validate.Validator
		v.Text("name", in.Name, 120)
		v.Optional("details", in.Details, 1000)
		t, err := q.GetLetterTemplate(ctx, in.TemplateID)
		if err != nil && !database.IsNoRows(err) {
			return err
		}
		v.Check(err == nil && t.SocietyID == u.SocietyID && t.Status == "active" && (office || t.MayAsk), "template_id", "Choose a letter from the list.")
		v.Check(t.Kind != noDues || office || owns, "template_id", "Only an owner can ask for this letter, because the bills of a home are theirs.")
		if err := v.Err(); err != nil {
			return err
		}
		id, err = once(ctx, q, p, "society.letter.ask", key, []any{unitID, in}, func() (uuid.UUID, error) {
			id, err := q.AskForLetter(ctx, dbgen.AskForLetterParams{
				TenantID: u.TenantID, SocietyID: u.SocietyID, TemplateID: t.ID, UnitID: u.ID, Kind: t.Kind, Title: t.Title, Name: in.Name, Details: in.Details, RequestedBy: p.UserID,
			})
			if database.Violated(err) == "letters_one_wish" {
				return id, apperr.Conflict("ALREADY_WAITING", "You already asked for this letter, and the office has not answered yet.")
			}
			if err != nil {
				return id, err
			}
			if !office {
				if err := notification.Announce(ctx, q, u.TenantID, notification.Announcement{
					SocietyID: u.SocietyID, Topic: notification.Approvals, Title: "Somebody asked for a letter: " + t.Title + ", " + u.Code, Path: "/letters/" + id.String(),
					SubjectType: "letter", SubjectID: id, Permission: authorization.LetterManage, AccountWide: true, Except: p.UserID,
				}); err != nil {
					return id, err
				}
			}
			return id, record(ctx, q, p, "society.letter.ask", "letter", id, u.SocietyID, map[string]any{"target": t.Title, "unit": u.Code})
		})
		return err
	})
	return id, err
}

type Issue struct {
	// Body is the final text. Without it the wording is used as it is.
	Body       *string     `json:"body"`
	ValidUntil pgtype.Date `json:"valid_until"`
	// WordingVersion is the one that somebody read.
	WordingVersion int32 `json:"wording_version"`
}

// Issue gives the letter a number and keeps its words for good.
func (s *Service) Issue(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Issue) error {
	return s.decide(ctx, p, id, asked, func(q *dbgen.Queries, r dbgen.GetLetterRow) error {
		l := r.OrganizationLetter
		today, err := q.SocietyToday(ctx, l.SocietyID)
		if err != nil {
			return err
		}
		if r.TemplateStatus != "active" {
			return apperr.Conflict("NOT_CONFIRMED", "The wording of this letter changed or was taken away. Confirm it first.")
		}
		if r.TemplateVersion != in.WordingVersion {
			return apperr.StaleVersion()
		}
		filled := fill(r, today)
		body := filled
		if in.Body = validate.Clean(in.Body); in.Body != nil {
			body = strings.ReplaceAll(*in.Body, "\r\n", "\n")
		}
		var v validate.Validator
		v.Text("body", body, 2*maxBody)
		if in.ValidUntil.Valid {
			v.Date("valid_until", in.ValidUntil)
			v.Check(!in.ValidUntil.Time.Before(today.Time), "valid_until", "Choose today or a later day.")
		}
		if err := v.Err(); err != nil {
			return err
		}
		if l.Kind == noDues {
			if err := paid(ctx, q, l, today); err != nil {
				return err
			}
		}
		if err := q.LockLetterNumbers(ctx, l.SocietyID); err != nil {
			return err
		}
		code, _ := secure.NewToken()
		number, err := q.IssueLetter(ctx, dbgen.IssueLetterParams{DecidedBy: p.UserID, Body: body, IssuedOn: today, ValidUntil: in.ValidUntil, CheckCode: code, ID: id})
		if err != nil {
			return err
		}
		if err := answer(ctx, q, p, l, "Your letter is ready: "); err != nil {
			return err
		}
		return record(ctx, q, p, "society.letter.issue", "letter", id, l.SocietyID, map[string]any{"target": l.Title, "unit": r.UnitCode, "number": number, "own_words": body != filled})
	})
}

// paid refuses a letter about dues while the home owes something in the book of the society. The book of a club is its own business.
func paid(ctx context.Context, q *dbgen.Queries, l dbgen.OrganizationLetter, today pgtype.Date) error {
	due, err := q.GetLeaving(ctx, dbgen.GetLeavingParams{UnitID: l.UnitID, SocietyID: l.SocietyID, Today: today})
	if database.IsNoRows(err) {
		return apperr.Conflict("NO_BOOK", "The society keeps no accounts here, so the application does not know what this home owes.")
	}
	if err != nil {
		return err
	}
	if due.DueMinor > 0 {
		return apperr.Conflict("NOT_PAID", "Something is still unpaid for this home, so this letter cannot be issued.")
	}
	return nil
}

type Reason struct {
	Reason string `json:"reason"`
}

func (in *Reason) check() error {
	in.Reason = strings.TrimSpace(in.Reason)
	var v validate.Validator
	v.Text("reason", in.Reason, 500)
	return v.Err()
}

func (s *Service) Decline(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Reason) error {
	return s.end(ctx, p, id, asked, declined, "society.letter.decline", "Your wish for a letter was declined: ", in)
}

// Cancel takes an issued letter back. Whoever checks the paper reads it, and the number is not used again.
func (s *Service) Cancel(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Reason) error {
	return s.end(ctx, p, id, issued, cancelled, "society.letter.cancel", "A letter is no longer valid: ", in)
}

func (s *Service) end(ctx context.Context, p *authorization.Principal, id uuid.UUID, from, to, action, title string, in Reason) error {
	return s.decide(ctx, p, id, from, func(q *dbgen.Queries, r dbgen.GetLetterRow) error {
		if err := in.check(); err != nil {
			return err
		}
		var err error
		if to == cancelled {
			err = q.CancelLetter(ctx, dbgen.CancelLetterParams{CancelledBy: p.UserID, Reason: in.Reason, ID: id})
		} else {
			err = q.EndLetter(ctx, dbgen.EndLetterParams{Status: to, DecidedBy: &p.UserID, Reason: &in.Reason, ID: id})
		}
		if err != nil {
			return err
		}
		l := r.OrganizationLetter
		if err := answer(ctx, q, p, l, title); err != nil {
			return err
		}
		return record(ctx, q, p, action, "letter", id, l.SocietyID, map[string]any{"target": l.Title, "unit": r.UnitCode, "reason": in.Reason})
	})
}

// Withdraw takes back what one asked for.
func (s *Service) Withdraw(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.change(ctx, p, id, authorization.LetterRequest, asked, func(q *dbgen.Queries, r dbgen.GetLetterRow) error {
		l := r.OrganizationLetter
		if l.RequestedBy != p.UserID {
			return apperr.Forbidden("Only the person who asked can take this back. You can decline it.")
		}
		if err := q.EndLetter(ctx, dbgen.EndLetterParams{Status: withdrawn, ID: id}); err != nil {
			return err
		}
		return record(ctx, q, p, "society.letter.withdraw", "letter", id, l.SocietyID, map[string]any{"target": l.Title, "unit": r.UnitCode})
	})
}

func (s *Service) decide(ctx context.Context, p *authorization.Principal, id uuid.UUID, from string, fn func(*dbgen.Queries, dbgen.GetLetterRow) error) error {
	return s.change(ctx, p, id, authorization.LetterManage, from, fn)
}

func (s *Service) change(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission, from string, fn func(*dbgen.Queries, dbgen.GetLetterRow) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, _, err := load(ctx, q, p, id, permission); err != nil {
			return err
		}
		if _, err := q.LockLetter(ctx, id); err != nil {
			return err
		}
		r, err := q.GetLetter(ctx, id)
		if err != nil {
			return err
		}
		if r.OrganizationLetter.Status != from {
			return apperr.Conflict("DECIDED", "Somebody answered this already. Load the page again.")
		}
		return fn(q, r)
	})
}

// answer tells whoever asked.
func answer(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, l dbgen.OrganizationLetter, title string) error {
	return notification.Announce(ctx, q, l.TenantID, notification.Announcement{
		SocietyID: l.SocietyID, Topic: notification.Requests, Title: title + l.Title, Path: "/letters/" + l.ID.String(),
		SubjectType: "letter", SubjectID: l.ID, UserID: &l.RequestedBy, Except: p.UserID,
	})
}

func once(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, operation, key string, input any, fn func() (uuid.UUID, error)) (uuid.UUID, error) {
	return idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: operation, TenantID: &p.TenantID, ActorID: p.UserID, Input: input}, fn)
}

func record(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action, kind string, id, societyID uuid.UUID, meta map[string]any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: &p.TenantID, SocietyID: &societyID, ActorID: &p.UserID, Action: action, ResourceType: kind, ResourceID: &id, Outcome: audit.Success, Metadata: meta,
	})
}

// Checked is what somebody with the paper learns. Whether the words on it are the ones that were issued, only the office can say.
type Checked struct {
	Society    string      `json:"society"`
	Title      string      `json:"title"`
	Number     int32       `json:"number"`
	IssuedOn   pgtype.Date `json:"issued_on"`
	ValidUntil pgtype.Date `json:"valid_until"`
	// State is valid, expired or cancelled.
	State string `json:"state"`
}

func (s *Service) postCheck(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[struct {
		Code string `json:"code"`
	}](w, r)
	if err != nil {
		return err
	}
	l, err := s.check.Find(r.Context(), in.Code)
	if err != nil {
		return err
	}
	out := Checked{l.SocietyName, l.Title, l.Number, l.IssuedOn, l.ValidUntil, "valid"}
	switch {
	case l.Status == cancelled:
		out.State = cancelled
	case l.Expired:
		out.State = "expired"
	}
	return httpx.OK(w, r, http.StatusOK, out)
}
