// Package reporting puts what other modules recorded into tables: on the screen, as a file, and each month as
// a reminder to look. It only reads their data, and asks for the same permissions that they do. See ADR-0027.
package reporting

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/language"
	"github.com/pradiptac/socman/backend/internal/platform/reqctx"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// What a report is about in time.
const (
	forNow  = "now"  // As things are today.
	forSpan = "span" // From one day until another.
	forYear = "year" // The financial year that the last day is in.
)

// maxDays keeps a report to a size that a person can read.
const maxDays = 366

// report is one of the reports that exist. Which ones a person sees follows from their permissions alone.
type report struct {
	key, name, about, period string
	// needs are the permissions, all of them. Those about money name the ones for the book of the society.
	needs []string
	// money reports come from a book, and need one more permission to leave as a file.
	money bool
	// inSociety and inClubs say where the report exists.
	inSociety, inClubs bool
	run                func(context.Context, *dbgen.Queries, place, Days) (Table, error)
}

var reports = []report{
	{"dues", "Dues", "What each unit owes today, and since when.", forNow, []string{authorization.CorrectionView}, true, true, false, dues},
	{"collection", "Collection", "What was billed and what came in, month by month.", forSpan, []string{authorization.CorrectionView}, true, true, false, collection},
	{"expenses", "Expenses", "What was spent, by account.", forSpan, []string{authorization.ReportView}, true, true, true, expenses},
	{"budget", "Budget", "What may be spent this financial year, and what was.", forYear, []string{authorization.ReportView}, true, true, true, budget},
	{"vendor_payments", "Vendor payments", "What was paid to vendors.", forSpan, []string{authorization.VendorView, authorization.ReportView}, true, true, true, vendorPayments},
	{"tax_on_bills", "Tax on bills", "The tax that was added to bills, month by month. It is no tax return.", forSpan, []string{authorization.CorrectionView}, true, true, false, taxOnBills},
	{"withheld_tax", "Tax withheld from vendors", "What was kept back from payments to vendors. It is no tax return.", forSpan, []string{authorization.VendorView, authorization.ReportView}, true, true, true, withheldTax},
	{"visitors", "Visitors", "How many people came in at the gates, day by day.", forSpan, []string{authorization.GateEventView}, false, true, false, visitors},
	{"deadlines", "Requests by team", "Open, late and finished requests of each team, the time they took, and how people rated the work.", forSpan, []string{authorization.TicketView}, false, true, false, requests("team", "Team", "No team")},
	{"requests_by_kind", "Requests by kind", "What people ask for most, and how long it takes.", forSpan, []string{authorization.TicketView}, false, true, false, requests("kind", "Kind", "No kind")},
	{"requests_by_building", "Requests by building", "Where the requests come from, and how long they take.", forSpan, []string{authorization.TicketView}, false, true, false, requests("building", "Building", "Shared places")},
	{"place_use", "Use of shared places", "How often the hall and other places were booked, and what that brought in.", forSpan, []string{authorization.PlaceBookingView}, false, true, false, placeUse},
	{"attendance", "Staff attendance", "Days, hours and leave of the staff.", forSpan, []string{authorization.EmployeeView}, false, true, true, attendance},
	{"club_use", "Club use", "How much the facilities of the club were booked.", forSpan, []string{authorization.BookingView}, false, false, true, clubUse},
}

func find(key string) (report, bool) {
	i := slices.IndexFunc(reports, func(r report) bool { return r.key == key })
	if i < 0 {
		return report{}, false
	}
	return reports[i], true
}

// place is what a report is about: a society or one of its clubs.
type place struct {
	society  dbgen.PlatformSociety
	clubID   *uuid.UUID
	name     string
	loc      *time.Location
	currency string
	// book is empty for reports that are not about money.
	book dbgen.FinanceBook
}

func (at place) resource() authorization.Resource {
	r := authorization.Resource{TenantID: at.society.TenantID, SocietyID: at.society.ID}
	if at.clubID != nil {
		r.ClubID = *at.clubID
	}
	return r
}

// allows is the one check for the screen, for files and for the monthly message.
func (r report) allows(p *authorization.Principal, at place, asFile bool) error {
	if at.clubID == nil && !r.inSociety || at.clubID != nil && !r.inClubs {
		return apperr.NotFound("report")
	}
	needs := r.needs
	if asFile && r.money {
		needs = append(slices.Clone(needs), authorization.ReportExport)
	}
	for _, permission := range needs {
		if own := accounting.InClub(permission); at.clubID != nil && own != "" {
			permission = own
		}
		if err := p.Require(permission, at.resource()); err != nil {
			return err
		}
	}
	return nil
}

type Service struct {
	db    *database.DB
	files document.Store
}

func NewService(db *database.DB, files document.Store) *Service { return &Service{db, files} }

func (s *Service) Routes() []httpx.Route {
	society := endpoint.Record{Param: "societyId", What: "society"}
	export := endpoint.Record{Param: "exportId", What: "file"}
	// Each report asks for its own permission, which only the service knows.
	route := func(method, path string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.SignedIn, Handler: h}
	}
	return []httpx.Route{
		route("GET", "/societies/{societyId}/reports", endpoint.Get(society, s.List)),
		route("GET", "/societies/{societyId}/reports/{report}", s.get),
		route("PUT", "/societies/{societyId}/report-subscriptions", endpoint.Act(society, s.Subscribe)),
		route("GET", "/societies/{societyId}/report-exports", endpoint.Get(society, s.Exports)),
		route("POST", "/societies/{societyId}/report-exports", endpoint.CreateOnce(society, s.Export)),
		route("GET", "/report-exports/{exportId}/download-url", endpoint.Get(export, s.Download)),
	}
}

// Offer is a report that the reader may open, in one place.
type Offer struct {
	Report string     `json:"report"`
	Name   string     `json:"name"`
	About  string     `json:"about"`
	Period string     `json:"period"`
	ClubID *uuid.UUID `json:"club_id"`
	Club   *string    `json:"club"`
	// CanExport is false for someone who may look but not take a file along.
	CanExport bool `json:"can_export"`
	// Monthly means that the reader hears each month that it is there.
	Monthly bool `json:"monthly"`
}

type Offers struct {
	Items []Offer `json:"items"`
}

func (s *Service) List(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out Offers, err error) {
	out.Items = []Offer{}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		wanted, err := q.ListSubscriptions(ctx, dbgen.ListSubscriptionsParams{SocietyID: societyID, UserID: p.UserID})
		if err != nil {
			return err
		}
		clubs, err := q.ListClubNames(ctx, societyID)
		if err != nil {
			return err
		}
		say := func(text string) string { return language.Say(reqctx.From(ctx).Language, text) }
		offer := func(at place) {
			for _, r := range reports {
				if r.allows(p, at, false) != nil {
					continue
				}
				o := Offer{Report: r.key, Name: say(r.name), About: say(r.about), Period: r.period, ClubID: at.clubID, CanExport: r.allows(p, at, true) == nil}
				if at.clubID != nil {
					o.Club = &at.name
				}
				o.Monthly = slices.ContainsFunc(wanted, func(w dbgen.ListSubscriptionsRow) bool {
					return w.Report == r.key && deref(w.ClubID) == deref(at.clubID)
				})
				out.Items = append(out.Items, o)
			}
		}
		offer(place{society: society})
		for _, c := range clubs {
			offer(place{society: society, clubID: &c.ID, name: c.Name})
		}
		return nil
	})
	return out, err
}

func deref(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.Nil
	}
	return *id
}

// open finds a report in a place and checks that the principal may have it.
func open(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, societyID uuid.UUID, key string, clubID *uuid.UUID, asFile bool) (r report, at place, err error) {
	if at.society, err = tenancy.LoadSociety(ctx, q, p, societyID); err != nil {
		return r, at, err
	}
	at.name, at.currency = at.society.Name, at.society.Currency
	if at.loc, err = time.LoadLocation(at.society.Timezone); err != nil {
		return r, at, err
	}
	r, ok := find(key)
	if !ok {
		return r, at, apperr.NotFound("report")
	}
	if clubID != nil {
		c, err := q.GetClub(ctx, *clubID)
		if database.IsNoRows(err) || err == nil && c.SocietyID != societyID {
			return r, at, apperr.NotFound("club")
		}
		if err != nil {
			return r, at, err
		}
		at.clubID, at.name = clubID, c.Name
	}
	if err := r.allows(p, at, asFile); err != nil {
		// Someone without anything to do in a club learns nothing about it.
		if clubID != nil && errors.Is(err, apperr.Forbidden("")) && !p.Holds(authorization.BookingView, at.resource()) {
			err = apperr.NotFound("club")
		}
		return r, at, err
	}
	if !r.money {
		return r, at, nil
	}
	books, err := q.ListBooks(ctx, dbgen.ListBooksParams{SocietyID: societyID, ClubID: clubID})
	if err != nil {
		return r, at, err
	}
	if len(books) == 0 {
		return r, at, apperr.Conflict("NO_BOOK", "There are no accounts here yet, so there is nothing to report.")
	}
	at.book = books[0].FinanceBook
	at.currency = at.book.Currency
	return r, at, nil
}

// Days are the first and the last day of a report. Both are included.
type Days struct {
	From  time.Time
	Until time.Time
}

// days reads the time that was asked for. Reports about now have no other time, and a year follows from its
// last day.
func (r report) days(at place, from, until string) (d Days, err error) {
	today := accounting.Day(time.Now().In(at.loc)).Time
	if r.period == forNow {
		return Days{today, today}, nil
	}
	d = Days{time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC), today}
	for _, asked := range []struct {
		text string
		day  *time.Time
	}{{from, &d.From}, {until, &d.Until}} {
		if asked.text == "" {
			continue
		}
		if *asked.day, err = time.Parse(time.DateOnly, asked.text); err != nil || asked.day.Year() < 1900 || asked.day.Year() > 2200 {
			return d, apperr.BadRequest("Dates must look like 2026-04-01.")
		}
	}
	if r.period == forYear {
		d.From = d.Until
	}
	if d.Until.Before(d.From) || d.Until.Sub(d.From) >= maxDays*24*time.Hour {
		return d, apperr.BadRequest("Choose at most one year, with the first day first.")
	}
	return d, nil
}

type Report struct {
	Report string `json:"report"`
	Name   string `json:"name"`
	Place  string `json:"place"`
	Period string `json:"period"`
	From   string `json:"from"`
	Until  string `json:"until"`
	// Currency is what the amounts are in.
	Currency string `json:"currency"`
	Table
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "societyId", "society")
	if err != nil {
		return err
	}
	ask := r.URL.Query()
	club, err := clubOf(ask.Get("club_id"))
	if err != nil {
		return err
	}
	out, err := s.Report(r.Context(), authorization.FromContext(r.Context()), id, chi.URLParam(r, "report"), club, ask.Get("from"), ask.Get("until"))
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusOK, out)
}

func clubOf(text string) (*uuid.UUID, error) {
	if text == "" {
		return nil, nil //nolint:nilnil // The society itself.
	}
	id, err := uuid.Parse(text)
	if err != nil {
		return nil, apperr.NotFound("club")
	}
	return &id, nil
}

func (s *Service) Report(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, key string, clubID *uuid.UUID, from, until string) (out Report, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, at, err := open(ctx, q, p, societyID, key, clubID, false)
		if err != nil {
			return err
		}
		d, err := r.days(at, from, until)
		if err != nil {
			return err
		}
		in := reqctx.From(ctx).Language
		out = Report{Report: r.key, Name: language.Say(in, r.name), Place: at.name, Period: r.period, Currency: at.currency}
		if out.Table, err = r.run(ctx, q, at, d); err != nil {
			return err
		}
		out.Table = out.in(in)
		out.From, out.Until = d.From.Format(time.DateOnly), d.Until.Format(time.DateOnly)
		return nil
	})
	return out, err
}

func record(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action string, societyID uuid.UUID, what string, id *uuid.UUID, metadata map[string]any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: &p.TenantID, SocietyID: &societyID, ActorID: &p.UserID, Action: action,
		ResourceType: what, ResourceID: id, Outcome: audit.Success, Metadata: metadata,
	})
}
