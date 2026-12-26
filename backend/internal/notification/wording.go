package notification

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// Messages whose wording a society may change. Those about sign-in and security are not here on purpose:
// people must be able to recognise them.
const (
	KindBillNew         = "bill_new"
	KindBillDueSoon     = "bill_due_soon"
	KindBillOverdue     = "bill_overdue"
	KindBillLongOverdue = "bill_long_overdue"
	KindNotice          = "notice"
	KindUrgentNotice    = "urgent_notice"
)

// Places are what a wording may fill in, written as {unit}. An email leaves our control, so nothing here
// may say more than the title of the matter.
const (
	PlaceUnit    = "unit"
	PlaceTitle   = "title"
	PlaceDueDate = "due_date"
)

type wording struct {
	kind, title string
	places      []string
}

var wordings = []wording{
	{KindBillNew, "Your bill for {unit} is here: {title}", []string{PlaceUnit, PlaceTitle, PlaceDueDate}},
	{KindBillDueSoon, "Your bill for {unit} is due on {due_date}: {title}", []string{PlaceUnit, PlaceTitle, PlaceDueDate}},
	{KindBillOverdue, "Your bill for {unit} is overdue: {title}", []string{PlaceUnit, PlaceTitle, PlaceDueDate}},
	{KindBillLongOverdue, "Your bill for {unit} was due on {due_date} and is still unpaid: {title}", []string{PlaceUnit, PlaceTitle, PlaceDueDate}},
	{KindNotice, "New notice: {title}", []string{PlaceTitle}},
	{KindUrgentNotice, "Urgent notice: {title}", []string{PlaceTitle}},
}

func wordingOf(kind string) (wording, bool) {
	i := slices.IndexFunc(wordings, func(w wording) bool { return w.kind == kind })
	if i < 0 {
		return wording{}, false
	}
	return wordings[i], true
}

// fill replaces every place at once, so that a value which looks like a place stays as it is.
func fill(text string, values map[string]string) string {
	var pairs []string
	for place, value := range values {
		pairs = append(pairs, "{"+place+"}", value)
	}
	return strings.NewReplacer(pairs...).Replace(text)
}

// words gives an announcement its title and, when the society wrote one, the text for emails.
func words(ctx context.Context, q *dbgen.Queries, a Announcement) (title string, body *string, err error) {
	usual, ok := wordingOf(a.Kind)
	if !ok {
		return a.Title, nil, nil
	}
	own, err := q.GetTemplate(ctx, dbgen.GetTemplateParams{SocietyID: a.SocietyID, Kind: a.Kind})
	if database.IsNoRows(err) {
		return fill(usual.title, a.Values), nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	if own.Body != nil {
		text := fill(*own.Body, a.Values)
		body = &text
	}
	return fill(own.Title, a.Values), body, nil
}

// Template is one kind of message as the society words it now.
type Template struct {
	Kind string `json:"kind"`
	// Title is what the app, the subject of an email and an SMS say. Body is added to emails.
	Title string  `json:"title"`
	Body  *string `json:"body"`
	// UsualTitle is what applies when the society takes back its own words.
	UsualTitle string     `json:"usual_title"`
	Places     []string   `json:"places"`
	UpdatedAt  *time.Time `json:"updated_at"`
	UpdatedBy  *string    `json:"updated_by"`
}

type Templates struct {
	Items []Template `json:"items"`
}

func (s *Service) Templates(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out Templates, err error) {
	err = s.inOffice(ctx, p, societyID, authorization.MessageManage, func(q *dbgen.Queries) error {
		rows, err := q.ListTemplates(ctx, societyID)
		if err != nil {
			return err
		}
		for _, w := range wordings {
			t := Template{Kind: w.kind, Title: w.title, UsualTitle: w.title, Places: w.places}
			for _, r := range rows {
				if r.Kind == w.kind {
					t.Title, t.Body, t.UpdatedAt, t.UpdatedBy = r.Title, r.Body, &r.UpdatedAt, r.UpdatedByName
				}
			}
			out.Items = append(out.Items, t)
		}
		return nil
	})
	return out, err
}

type NewWording struct {
	Title string  `json:"title"`
	Body  *string `json:"body"`
}

var placePattern = regexp.MustCompile(`\{[^{}]*\}`)

func (in *NewWording) check(w wording) error {
	in.Title, in.Body = strings.TrimSpace(in.Title), validate.Clean(in.Body)
	var v validate.Validator
	v.Text("title", in.Title, 160)
	v.Check(!strings.ContainsAny(in.Title, "\r\n"), "title", "Write this in one line.")
	v.Optional("body", in.Body, 2000)
	check := func(field, text string) {
		for _, place := range placePattern.FindAllString(text, -1) {
			v.Check(slices.Contains(w.places, place[1:len(place)-1]), field, place+" cannot be filled in here.")
		}
	}
	check("title", in.Title)
	if in.Body != nil {
		check("body", *in.Body)
	}
	return v.Err()
}

func templateOf(r *http.Request) (*authorization.Principal, uuid.UUID, wording, error) {
	id, err := httpx.PathID(r, "societyId", "society")
	if err != nil {
		return nil, id, wording{}, err
	}
	w, ok := wordingOf(chi.URLParam(r, "kind"))
	if !ok {
		return nil, id, w, apperr.NotFound("message")
	}
	return authorization.FromContext(r.Context()), id, w, nil
}

func (s *Service) putTemplate(w http.ResponseWriter, r *http.Request) error {
	p, id, kind, err := templateOf(r)
	if err != nil {
		return err
	}
	in, err := httpx.Decode[NewWording](w, r)
	if err != nil {
		return err
	}
	if err := s.SetTemplate(r.Context(), p, id, kind.kind, in); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// SetTemplate gives a kind of message the society's own words. Messages that were sent stay as they are.
func (s *Service) SetTemplate(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, kind string, in NewWording) error {
	return s.inOffice(ctx, p, societyID, authorization.MessageManage, func(q *dbgen.Queries) error {
		w, ok := wordingOf(kind)
		if !ok {
			return apperr.NotFound("message")
		}
		if err := in.check(w); err != nil {
			return err
		}
		if err := q.SetTemplate(ctx, dbgen.SetTemplateParams{
			TenantID: p.TenantID, SocietyID: societyID, Kind: kind, Title: in.Title, Body: in.Body, UpdatedBy: p.UserID,
		}); err != nil {
			return err
		}
		return record(ctx, q, p, societyID, "communications.template.update", "society", societyID, map[string]any{"kind": kind, "title": in.Title, "body": in.Body})
	})
}

func (s *Service) deleteTemplate(w http.ResponseWriter, r *http.Request) error {
	p, id, kind, err := templateOf(r)
	if err != nil {
		return err
	}
	if err := s.ClearTemplate(r.Context(), p, id, kind.kind); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ClearTemplate goes back to the usual words.
func (s *Service) ClearTemplate(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, kind string) error {
	return s.inOffice(ctx, p, societyID, authorization.MessageManage, func(q *dbgen.Queries) error {
		n, err := q.ClearTemplate(ctx, dbgen.ClearTemplateParams{SocietyID: societyID, Kind: kind})
		if err != nil || n == 0 {
			return err
		}
		return record(ctx, q, p, societyID, "communications.template.clear", "society", societyID, map[string]any{"kind": kind})
	})
}
