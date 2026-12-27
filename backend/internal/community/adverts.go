package community

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/manners"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// The states of an advert and the kinds that need a rule of their own.
const (
	open    = "open"
	hidden  = "hidden"
	removed = "removed"
	ended   = "ended"

	give     = "give"
	service  = "service"
	rentOut  = "rent_out"
	sellHome = "sell_home"

	subjectAdvert = "advert"
)

var kinds = []string{"sell", give, "wanted", service, rentOut, sellHome}

const (
	// adverts of neighbours stay for a month, and what the office recommends for a year.
	stays       = 30
	staysOffice = 365
	// renewable is how many days before the end it can be renewed.
	renewable     = 7
	mostAdverts   = 10
	mostPhotos    = 5
	enoughReports = 3
)

type AdvertListItem struct {
	ID    uuid.UUID `json:"id"`
	Kind  string    `json:"kind"`
	Title string    `json:"title"`
	// PriceMinor is null where people agree about it, and where it is a gift.
	PriceMinor *int64 `json:"price_minor"`
	PricePer   string `json:"price_per"`
	Currency   string `json:"currency"`
	// UnitCode is empty unless the advert is about a home.
	UnitCode string `json:"unit_code"`
	Author   string `json:"author"`
	// ByOffice marks a service that the office recommends.
	ByOffice bool `json:"by_office"`
	Mine     bool `json:"mine"`
	// Status is open, over, hidden, removed or ended, or unseen: adverts are off, or the author is no longer who can
	// offer this. Neighbours see only open ones.
	Status    string      `json:"status"`
	EndsOn    pgtype.Date `json:"ends_on"`
	CreatedAt time.Time   `json:"created_at"`
	PhotoID   *uuid.UUID  `json:"photo_id"`
	// Reports counts homes that reported it since the office last looked. It is null for everyone but the office.
	Reports *int64 `json:"reports"`
}

func statusOf(a dbgen.CommunityAdvert, today pgtype.Date, shown bool) string {
	switch {
	case a.Status != open || shown:
		return a.Status
	case !a.EndsOn.Time.After(today.Time):
		return "over"
	}
	return "unseen"
}

func (s *Service) getAdverts(rec endpoint.Record) httpx.HandlerFunc {
	return endpointPage(rec, func(r *http.Request, p *authorization.Principal, societyID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[AdvertListItem], err error) {
		ctx, query := r.Context(), r.URL.Query()
		list := query.Get("list")
		if !slices.Contains([]string{"", "mine", "reported", "removed"}, list) {
			return page, apperr.BadRequest("This list is not valid.")
		}
		wanted := []string{}
		for _, kind := range query["kind"] {
			if !slices.Contains(kinds, kind) {
				return page, apperr.BadRequest("This kind is not valid.")
			}
			wanted = append(wanted, kind)
		}
		err = s.inSociety(ctx, p, societyID, authorization.AdvertView, func(q *dbgen.Queries, society dbgen.PlatformSociety) error {
			moderates := moderates(p, society)
			if !moderates && (list == "reported" || list == "removed") {
				return apperr.Forbidden(authorization.AdvertModerate)
			}
			day, _, err := today(society)
			if err != nil {
				return err
			}
			rows, err := q.ListAdverts(ctx, dbgen.ListAdvertsParams{
				SocietyID: societyID, List: list, UserID: p.UserID, Kinds: wanted, Search: strings.TrimSpace(query.Get("search")),
				BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
			})
			page = httpx.NewPage(rows, c,
				func(r dbgen.ListAdvertsRow) (time.Time, uuid.UUID) {
					return r.CommunityAdvert.CreatedAt, r.CommunityAdvert.ID
				},
				func(r dbgen.ListAdvertsRow) AdvertListItem {
					a := r.CommunityAdvert
					x := item(a, p, society.Currency, r.UnitCode, r.AuthorName, statusOf(a, day, r.Shown))
					if len(r.Photos) > 0 {
						x.PhotoID = &r.Photos[0]
					}
					if moderates && !x.Mine {
						x.Reports = &r.Reports
					}
					return x
				})
			return err
		})
		return page, err
	})
}

func item(a dbgen.CommunityAdvert, p *authorization.Principal, currency, unit, author, status string) AdvertListItem {
	return AdvertListItem{
		ID: a.ID, Kind: a.Kind, Title: a.Title, PriceMinor: a.PriceMinor, PricePer: a.PricePer, Currency: currency, UnitCode: unit, Author: author,
		ByOffice: a.ByOffice, Mine: a.AuthorID == p.UserID, Status: status, EndsOn: a.EndsOn, CreatedAt: a.CreatedAt,
	}
}

// endpointPage is endpoint.Page for a list that takes more than a cursor.
func endpointPage[T any](rec endpoint.Record, fn func(*http.Request, *authorization.Principal, uuid.UUID, httpx.Cursor) (httpx.PageOf[T], error)) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		return endpoint.Page(rec, func(_ context.Context, p *authorization.Principal, id uuid.UUID, c httpx.Cursor) (httpx.PageOf[T], error) {
			return fn(r, p, id, c)
		})(w, r)
	}
}

type Report struct {
	Reason    string    `json:"reason"`
	Words     *string   `json:"words"`
	Name      string    `json:"name"`
	UnitCode  string    `json:"unit_code"`
	CreatedAt time.Time `json:"created_at"`
	// Decided is true once the office has looked at it.
	Decided bool `json:"decided"`
}

type TalkItem struct {
	ID       uuid.UUID `json:"id"`
	WithName string    `json:"with_name"`
	Stopped  bool      `json:"stopped"`
	LastAt   time.Time `json:"last_at"`
}

type Advert struct {
	AdvertListItem
	Body string `json:"body"`
	// Phone is null unless the author wants it shown.
	Phone         *string     `json:"phone"`
	RemovedReason *string     `json:"removed_reason"`
	Photos        []uuid.UUID `json:"photos"`
	Version       int32       `json:"version"`
	// Talks are the conversations that the reader takes part in. The office does not see those of others.
	Talks []TalkItem `json:"talks"`
	// ReportList is only for the office.
	ReportList []Report `json:"report_list"`
	// Reported is true if the reader has reported it and the office has not looked yet.
	Reported bool `json:"reported"`
	// Can lists what the reader may do now: edit, end, renew, answer, block, report, remove, keep.
	Can []string `json:"can"`
}

type advert struct {
	dbgen.GetAdvertRow
	// mine, and whether the reader decides about adverts here.
	mine, oversees bool
}

func (a advert) at() authorization.Resource {
	return at(a.CommunityAdvert.TenantID, a.CommunityAdvert.SocietyID)
}

// load hides an advert from everyone but its author and the office unless neighbours can see it.
func load(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (a advert, err error) {
	a.GetAdvertRow, err = q.GetAdvert(ctx, dbgen.GetAdvertParams{ReaderID: p.UserID, ID: id})
	x := a.CommunityAdvert
	if database.IsNoRows(err) || err == nil && elsewhere(p, x.SocietyID) {
		return a, apperr.NotFound("advert")
	}
	if err != nil {
		return a, err
	}
	if err := p.Require(authorization.AdvertView, a.at()); err != nil {
		return a, err
	}
	a.mine, a.oversees = x.AuthorID == p.UserID, p.HoldsToRead(authorization.AdvertModerate, a.at())
	if (!a.Shown || a.Apart) && !a.mine && !a.oversees {
		return a, apperr.NotFound("advert")
	}
	return a, nil
}

// mayWrite says whether the reader looks after this advert: their own, or as the office one that it recommends.
func (a advert) mayWrite(p *authorization.Principal) bool {
	if a.CommunityAdvert.ByOffice {
		return p.Holds(authorization.AdvertModerate, a.at())
	}
	return a.mine && p.Holds(authorization.AdvertCreate, a.at())
}

// over says whether its time has passed. Then it can be renewed, and changed after that.
func (a advert) over() bool { return !a.CommunityAdvert.EndsOn.Time.After(a.Today.Time) }

func (a advert) renewable() bool {
	return a.CommunityAdvert.Status == open && (a.Shown || a.over()) && !a.CommunityAdvert.EndsOn.Time.After(plus(a.Today, renewable).Time)
}

func (s *Service) Advert(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Advert, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		a, err := load(ctx, q, p, id)
		if err != nil {
			return err
		}
		x := a.CommunityAdvert
		society, err := q.GetSociety(ctx, x.SocietyID)
		if err != nil {
			return err
		}
		out = Advert{
			AdvertListItem: item(x, p, society.Currency, a.UnitCode, a.AuthorName, statusOf(x, a.Today, a.Shown)), Body: x.Body, RemovedReason: x.RemovedReason,
			Photos: []uuid.UUID{}, Version: x.Version, Talks: []TalkItem{}, ReportList: []Report{}, Can: []string{},
		}
		if a.Shown || a.mayWrite(p) {
			if out.Phone, err = s.unseal(x); err != nil {
				return err
			}
		}
		photos, err := q.ListAdvertPhotos(ctx, id)
		if err != nil {
			return err
		}
		for _, f := range photos {
			out.Photos = append(out.Photos, f.ID)
		}
		if len(photos) > 0 {
			out.PhotoID = &out.Photos[0]
		}
		talks, err := q.ListTalks(ctx, dbgen.ListTalksParams{AdvertID: id, ReaderID: p.UserID})
		if err != nil {
			return err
		}
		out.Talks = httpx.Convert(talks, func(t dbgen.ListTalksRow) TalkItem { return TalkItem(t) })
		mine, err := q.MyReport(ctx, dbgen.MyReportParams{AdvertID: id, UserID: p.UserID})
		if err != nil {
			return err
		}
		out.Reported = mine.Waiting
		waiting := int64(0)
		// An author who also works in the office does not learn who reported them.
		if a.oversees && !a.mine {
			if waiting, err = q.CountAdvertReports(ctx, id); err != nil {
				return err
			}
			reports, err := q.ListAdvertReports(ctx, id)
			if err != nil {
				return err
			}
			out.Reports = &waiting
			out.ReportList = httpx.Convert(reports, func(r dbgen.ListAdvertReportsRow) Report {
				return Report{r.Reason, r.Words, r.DisplayName, r.UnitCode, r.CreatedAt, r.Decided}
			})
		}
		out.Can = a.can(p, waiting, mine.Reported)
		return notification.Seen(ctx, q, p.UserID, subjectAdvert, id)
	})
	return out, err
}

func (a advert) can(p *authorization.Principal, waiting int64, reported bool) []string {
	x, out := a.CommunityAdvert, []string{}
	if a.mayWrite(p) {
		if x.Status == open && !a.over() {
			out = append(out, "edit")
		}
		if x.Status == open || x.Status == hidden {
			out = append(out, "end")
		}
		if a.renewable() {
			out = append(out, "renew")
		}
	}
	if a.Shown && !a.mine && p.Holds(authorization.AdvertCreate, a.at()) {
		if !x.ByOffice && !a.Apart {
			out = append(out, "answer", "block")
		}
		if !reported {
			out = append(out, "report")
		}
	}
	if p.Holds(authorization.AdvertModerate, a.at()) && !a.mine {
		if x.Status == open || x.Status == hidden {
			out = append(out, "remove")
		}
		if x.Status == hidden || x.Status == removed || x.Status == open && waiting > 0 {
			out = append(out, "keep")
		}
	}
	return out
}

func (s *Service) unseal(x dbgen.CommunityAdvert) (*string, error) {
	if x.PhoneSealed == nil {
		return nil, nil
	}
	b, err := s.box.Open(x.PhoneSealed, x.SocietyID[:])
	if err != nil {
		return nil, err
	}
	phone := string(b)
	return &phone, nil
}

func (s *Service) seal(societyID uuid.UUID, phone *string) []byte {
	if phone == nil {
		return nil
	}
	return s.box.Seal([]byte(*phone), societyID[:])
}

type AdvertDetails struct {
	Title      string `json:"title"`
	Body       string `json:"body"`
	PriceMinor *int64 `json:"price_minor"`
	PricePer   string `json:"price_per"`
	// Phone is shown to all who see the advert. Leave it out to be reached through the app only.
	Phone *string `json:"phone"`
}

func (in *AdvertDetails) check(v *validate.Validator, kind string, byOffice bool) {
	in.Title, in.Body, in.Phone = strings.TrimSpace(in.Title), strings.TrimSpace(in.Body), validate.Clean(in.Phone)
	if kind == give {
		in.PriceMinor, in.PricePer = nil, "once"
	}
	v.Text("title", in.Title, 120)
	v.Text("body", in.Body, 3000)
	v.OneOf("price_per", in.PricePer, "once", "hour", "visit", "day", "month")
	v.Check(in.PriceMinor == nil || *in.PriceMinor >= 0 && *in.PriceMinor <= accounting.MaxAmount/1000, "price_minor", "Enter an amount of zero or more.")
	v.Optional("phone", in.Phone, 30)
	digits := 0
	if in.Phone != nil {
		for _, r := range *in.Phone {
			if unicode.IsDigit(r) {
				digits++
			}
		}
	}
	v.Check(in.Phone == nil || digits >= 6, "phone", "Enter a phone number.")
	v.Check(!byOffice || in.Phone != nil, "phone", "Enter the number under which people reach this service.")
}

// polite checks the words. For the office, which recommends a service, the author is uuid.Nil.
func (in AdvertDetails) polite(ctx context.Context, q *dbgen.Queries, societyID, author uuid.UUID, byOffice bool) error {
	if byOffice {
		author = uuid.Nil
	}
	return manners.Check(ctx, q, societyID, author, manners.Text{Field: "title", Words: in.Title}, manners.Text{Field: "body", Words: in.Body})
}

type NewAdvert struct {
	AdvertDetails
	Kind string `json:"kind"`
	// UnitID is the home that is let or sold. It has to belong to the author.
	UnitID *uuid.UUID `json:"unit_id"`
	// ByOffice is for a service from outside that the office recommends.
	ByOffice bool `json:"by_office"`
}

var errOff = apperr.Conflict("ADVERTS_OFF", "This society has turned adverts off.")

// room says whether somebody can have one more advert.
func room(ctx context.Context, q *dbgen.Queries, societyID, userID uuid.UUID) error {
	if err := q.OneAtATime(ctx, userID); err != nil {
		return err
	}
	n, err := q.CountOpenAdverts(ctx, dbgen.CountOpenAdvertsParams{SocietyID: societyID, AuthorID: userID})
	if err == nil && n >= mostAdverts {
		err = apperr.Conflict("TOO_MANY", "You already have 10 adverts. End one of them first.")
	}
	return err
}

func (s *Service) AddAdvert(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewAdvert, key string) (id uuid.UUID, err error) {
	permission := authorization.AdvertCreate
	if in.ByOffice {
		permission = authorization.AdvertModerate
	}
	err = s.inSociety(ctx, p, societyID, permission, func(q *dbgen.Queries, society dbgen.PlatformSociety) error {
		id, err = idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: "community.advert.add", TenantID: &p.TenantID, ActorID: p.UserID, Input: []any{societyID, in}}, func() (uuid.UUID, error) {
			return s.addAdvert(ctx, q, p, society, in)
		})
		return err
	})
	return id, err
}

func (s *Service) addAdvert(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, society dbgen.PlatformSociety, in NewAdvert) (uuid.UUID, error) {
	about := in.Kind == rentOut || in.Kind == sellHome
	var v validate.Validator
	v.OneOf("kind", in.Kind, kinds...)
	v.Check(!in.ByOffice || in.Kind == service, "kind", "The office can only recommend services.")
	v.Check(!about || in.UnitID != nil, "unit_id", "Choose the home that it is about.")
	in.check(&v, in.Kind, in.ByOffice)
	if err := v.Err(); err != nil {
		return uuid.Nil, err
	}
	if set, err := settings(ctx, q, society.ID); err != nil {
		return uuid.Nil, err
	} else if !set.AdvertsOn {
		return uuid.Nil, errOff
	}
	if err := in.polite(ctx, q, society.ID, p.UserID, in.ByOffice); err != nil {
		return uuid.Nil, err
	}
	days := staysOffice
	if !in.ByOffice {
		days = stays
		if _, err := q.FirstUnitOf(ctx, dbgen.FirstUnitOfParams{SocietyID: society.ID, UserID: p.UserID}); database.IsNoRows(err) {
			return uuid.Nil, apperr.Conflict("NOT_A_RESIDENT", "Only people who own or live in a unit here can do this.")
		} else if err != nil {
			return uuid.Nil, err
		}
		if err := room(ctx, q, society.ID, p.UserID); err != nil {
			return uuid.Nil, err
		}
	}
	if !about {
		in.UnitID = nil
	} else if owns, err := q.OwnsUnit(ctx, dbgen.OwnsUnitParams{SocietyID: society.ID, UserID: p.UserID, UnitID: *in.UnitID}); err != nil {
		return uuid.Nil, err
	} else if !owns {
		return uuid.Nil, apperr.Invalid(apperr.Detail{Field: "unit_id", Message: "You can only let or sell a home that you own."})
	}
	day, loc, err := today(society)
	if err != nil {
		return uuid.Nil, err
	}
	ends := plus(day, days)
	id, err := q.AddAdvert(ctx, dbgen.AddAdvertParams{
		TenantID: society.TenantID, SocietyID: society.ID, AuthorID: p.UserID, ByOffice: in.ByOffice, Kind: in.Kind, Title: in.Title, Body: in.Body,
		PriceMinor: in.PriceMinor, PricePer: in.PricePer, UnitID: in.UnitID, PhoneSealed: s.seal(society.ID, in.Phone), EndsOn: ends,
	})
	if err != nil {
		return id, err
	}
	if err := watchAdvert(ctx, q, society.TenantID, id, ends, loc); err != nil {
		return id, err
	}
	return id, record(ctx, q, &p.UserID, society.TenantID, society.ID, "advert.add", "advert", id, in.Title, map[string]any{"kind": in.Kind, "by_office": in.ByOffice, "shows_phone": in.Phone != nil})
}

// watchAdvert queues the reminder and what happens at the end.
func watchAdvert(ctx context.Context, q *dbgen.Queries, tenantID, id uuid.UUID, ends pgtype.Date, loc *time.Location) error {
	on := ending{ends.Time.Format(time.DateOnly)}
	if err := queue(ctx, q, tenantID, eventEnding, "advert", id, on, midnight(plus(ends, -remindAdvert), loc)); err != nil {
		return err
	}
	return queue(ctx, q, tenantID, eventOver, "advert", id, on, midnight(ends, loc))
}

var errNotNow = apperr.Conflict("INVALID_TRANSITION", "This advert is no longer open, so this is not possible now.")

// change runs fn for a locked advert.
func (s *Service) change(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, advert) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := load(ctx, q, p, id); err != nil {
			return err
		}
		if _, err := q.LockAdvert(ctx, id); err != nil {
			return err
		}
		// Again, as somebody else may have changed it.
		a, err := load(ctx, q, p, id)
		if err != nil {
			return err
		}
		return fn(q, a)
	})
}

// writable says whether the reader may change an advert now.
func (a advert) writable(p *authorization.Principal) error {
	if !a.mayWrite(p) {
		return apperr.Forbidden(authorization.AdvertCreate)
	}
	if a.CommunityAdvert.Status != open {
		return errNotNow
	}
	return nil
}

func note(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, a dbgen.CommunityAdvert, action string, meta map[string]any) error {
	return record(ctx, q, &p.UserID, a.TenantID, a.SocietyID, "advert."+action, "advert", a.ID, a.Title, meta)
}

type AdvertChange struct {
	AdvertDetails
	Version int32 `json:"version"`
}

func (s *Service) UpdateAdvert(ctx context.Context, p *authorization.Principal, id uuid.UUID, in AdvertChange) error {
	return s.change(ctx, p, id, func(q *dbgen.Queries, x advert) error {
		if err := x.writable(p); err != nil {
			return err
		}
		if x.over() {
			return apperr.Conflict("RENEW_FIRST", "Its time is over. Renew it first.")
		}
		a := x.CommunityAdvert
		var v validate.Validator
		in.check(&v, a.Kind, a.ByOffice)
		if err := v.Err(); err != nil {
			return err
		}
		if err := in.polite(ctx, q, a.SocietyID, p.UserID, a.ByOffice); err != nil {
			return err
		}
		n, err := q.UpdateAdvert(ctx, dbgen.UpdateAdvertParams{
			Title: in.Title, Body: in.Body, PriceMinor: in.PriceMinor, PricePer: in.PricePer, PhoneSealed: s.seal(a.SocietyID, in.Phone), ID: id, Version: in.Version,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return apperr.StaleVersion()
		}
		return note(ctx, q, p, a, "update", map[string]any{"shows_phone": in.Phone != nil})
	})
}

// EndAdvert is for something that is sold or no longer offered.
func (s *Service) EndAdvert(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.change(ctx, p, id, func(q *dbgen.Queries, a advert) error {
		x := a.CommunityAdvert
		if !a.mayWrite(p) {
			return apperr.Forbidden(authorization.AdvertCreate)
		}
		if x.Status != open && x.Status != hidden {
			return errNotNow
		}
		if err := q.SetAdvertStatus(ctx, dbgen.SetAdvertStatusParams{Status: ended, ID: id}); err != nil {
			return err
		}
		return note(ctx, q, p, x, "end", nil)
	})
}

func (s *Service) RenewAdvert(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.change(ctx, p, id, func(q *dbgen.Queries, a advert) error {
		if err := a.writable(p); err != nil {
			return err
		}
		if set, err := settings(ctx, q, a.CommunityAdvert.SocietyID); err != nil {
			return err
		} else if !set.AdvertsOn {
			return errOff
		}
		if !a.renewable() {
			return apperr.Conflict("TOO_SOON", "You can renew an advert in its last week.")
		}
		x, days := a.CommunityAdvert, staysOffice
		if !x.ByOffice {
			days = stays
			if x.UnitID != nil {
				if owns, err := q.OwnsUnit(ctx, dbgen.OwnsUnitParams{SocietyID: x.SocietyID, UserID: p.UserID, UnitID: *x.UnitID}); err != nil {
					return err
				} else if !owns {
					return apperr.Conflict("NOT_THE_OWNER", "You can only let or sell a home that you own.")
				}
			}
			if !a.Shown {
				if err := room(ctx, q, x.SocietyID, p.UserID); err != nil {
					return err
				}
			}
		}
		society, err := q.GetSociety(ctx, x.SocietyID)
		if err != nil {
			return err
		}
		day, loc, err := today(society)
		if err != nil {
			return err
		}
		ends := plus(day, days)
		if err := q.RenewAdvert(ctx, dbgen.RenewAdvertParams{EndsOn: ends, ID: id}); err != nil {
			return err
		}
		if err := watchAdvert(ctx, q, x.TenantID, id, ends, loc); err != nil {
			return err
		}
		return note(ctx, q, p, x, "renew", map[string]any{"ends_on": ends})
	})
}

func (s *Service) addAdvertPhoto(rec endpoint.Record) httpx.HandlerFunc {
	return s.shelf.AttachPhoto(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (uuid.UUID, error) {
		// The lock makes sure that two uploads at once do not both find the last free place.
		if _, err := q.LockAdvert(ctx, id); err != nil && !database.IsNoRows(err) {
			return uuid.Nil, err
		}
		a, err := load(ctx, q, p, id)
		if err != nil {
			return uuid.Nil, err
		}
		if err := a.writable(p); err != nil {
			return uuid.Nil, err
		}
		photos, err := q.ListAdvertPhotos(ctx, id)
		if err == nil && len(photos) >= mostPhotos {
			err = apperr.Conflict("TOO_MANY", "There are already 5 photos.")
		}
		return a.CommunityAdvert.SocietyID, err
	}, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id, fileID uuid.UUID) error {
		a, err := load(ctx, q, p, id)
		if err != nil {
			return err
		}
		x := a.CommunityAdvert
		if err := q.AddAdvertPhoto(ctx, dbgen.AddAdvertPhotoParams{TenantID: x.TenantID, SocietyID: x.SocietyID, AdvertID: id, FileID: fileID}); err != nil {
			return err
		}
		return note(ctx, q, p, x, "add_photo", map[string]any{"file_id": fileID})
	})
}

func loadPhoto(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (dbgen.CommunityAdvertPhoto, error) {
	f, err := q.GetAdvertPhoto(ctx, id)
	if database.IsNoRows(err) {
		return f, apperr.NotFound("photo")
	}
	if err == nil {
		_, err = load(ctx, q, p, f.AdvertID)
	}
	return f, err
}

func (s *Service) getAdvertPhoto(rec endpoint.Record) httpx.HandlerFunc {
	return s.shelf.Fetch(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (*uuid.UUID, error) {
		f, err := loadPhoto(ctx, q, p, id)
		return &f.FileID, err
	})
}

func (s *Service) DropAdvertPhoto(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		f, err := loadPhoto(ctx, q, p, id)
		if err != nil {
			return err
		}
		a, err := load(ctx, q, p, f.AdvertID)
		if err != nil {
			return err
		}
		if err := a.writable(p); err != nil {
			return err
		}
		if err := q.DropAdvertPhoto(ctx, id); err != nil {
			return err
		}
		return note(ctx, q, p, a.CommunityAdvert, "drop_photo", map[string]any{"file_id": f.FileID})
	})
}
