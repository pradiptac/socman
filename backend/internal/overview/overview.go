// Package overview gathers what other parts hold: what happens on which day, and where something is found. It shows nobody more
// than the screens it points to. See ADR-0087.
package overview

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

type Service struct{ db *database.DB }

func NewService(db *database.DB) *Service { return &Service{db} }

func (s *Service) Routes() []httpx.Route {
	society := endpoint.Record{Param: "societyId", What: "society"}
	return []httpx.Route{
		{Method: "GET", Path: "/societies/{societyId}/calendar", Access: httpx.SignedIn, Handler: s.getCalendar(society)},
		// The words are in the body, so that they are in no address and no log.
		{Method: "POST", Path: "/societies/{societyId}/find", Access: httpx.Permitted, Permission: authorization.UnitView, Handler: endpoint.Change(society, s.Find)},
	}
}

// Entry is something that happens on a day. Kind says what it is, and with ID where it is shown.
type Entry struct {
	Kind  string    `json:"kind"`
	ID    uuid.UUID `json:"id"`
	Title string    `json:"title"`
	// StartsAt is null for something that is due on a day, without an hour.
	StartsAt *time.Time  `json:"starts_at"`
	EndsAt   *time.Time  `json:"ends_at"`
	Day      pgtype.Date `json:"day"`
	// Place is the venue of a meeting, the club of a booking, or the home of a bill.
	Place       string  `json:"place"`
	AmountMinor *int64  `json:"amount_minor"`
	Currency    *string `json:"currency"`
	// Timezone is that of the society. The hours are shown in it, as the days are.
	Timezone string `json:"timezone"`
}

// maxDays is a little more than six weeks, which is the most that the page of a month shows.
const maxDays = 45

func (s *Service) getCalendar(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		var days [2]time.Time
		var wrong error
		for i, name := range []string{"from", "until"} {
			day, err := time.Parse(time.DateOnly, r.URL.Query().Get(name))
			if err != nil || day.Year() < 1900 || day.Year() > 2200 {
				wrong = apperr.BadRequest(name + " must be a date, such as 2026-04-01.")
			}
			days[i] = day
		}
		if wrong == nil && (days[1].Before(days[0]) || days[1].Sub(days[0]) > maxDays*24*time.Hour) {
			wrong = apperr.BadRequest("until must be at most 45 days after from.")
		}
		return endpoint.Get(rec, func(ctx context.Context, p *authorization.Principal, id uuid.UUID) ([]Entry, error) {
			return s.Calendar(ctx, p, id, days[0], days[1], wrong)
		})(w, r)
	}
}

func (s *Service) Calendar(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, from, until time.Time, wrong error) (out []Entry, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if wrong != nil {
			return wrong
		}
		zone, err := time.LoadLocation(society.Timezone)
		if err != nil {
			return err
		}
		at := tenancy.At(society)
		can := func(permission string) bool { return p.Holds(permission, at) }
		// For what belongs to the reader it is enough that they use that part at all.
		uses := func(permission string) bool { return p.RequireSomewhere(permission) == nil }
		midnight := func(day time.Time) time.Time { return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, zone) }
		rows, err := q.ListCalendar(ctx, dbgen.ListCalendarParams{
			Zone: society.Timezone, SocietyID: societyID, UserID: p.UserID,
			FromAt: midnight(from), UntilAt: midnight(until.AddDate(0, 0, 1)), FromDay: pgtype.Date{Time: from, Valid: true}, UntilDay: pgtype.Date{Time: until, Valid: true},
			Meetings: can(authorization.CommitteeView), ClosedMeetings: can(authorization.CommitteeParticipate),
			Bookings: uses(authorization.PlaceBookingView), Clubs: uses(authorization.BookingView), Bills: uses(authorization.InvoiceView),
			Polls: can(authorization.PollManage), Contracts: can(authorization.ContractManage), VendorContracts: can(authorization.VendorContractView),
			Agreements: can(authorization.AgreementView), Deposits: can(authorization.JournalView), Tasks: can(authorization.TaskView),
		})
		out = httpx.Convert(rows, func(r dbgen.ListCalendarRow) Entry {
			e := Entry{Kind: r.Kind, ID: r.ID, Title: r.Title, EndsAt: r.EndsAt, Day: r.Day, Place: r.Place, Timezone: society.Timezone}
			if !r.AllDay {
				e.StartsAt = &r.StartsAt
			}
			if r.Currency != "" {
				e.AmountMinor, e.Currency = &r.AmountMinor, &r.Currency
			}
			return e
		})
		return err
	})
	return out, err
}

type Words struct {
	Words string `json:"words"`
}

// Hit is a record that matches. Kind says what it is, and with ID where it is shown.
type Hit struct {
	Kind  string    `json:"kind"`
	ID    uuid.UUID `json:"id"`
	Title string    `json:"title"`
	More  string    `json:"more"`
}

// lastDigits are the number of a bill, behind what a society writes before it.
var lastDigits = regexp.MustCompile(`[0-9]+$`)

// Find looks for a word in the lists that the principal can open for the whole society. Nothing of it is kept.
func (s *Service) Find(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in Words) (out []Hit, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		at := tenancy.At(society)
		if err := p.Require(authorization.UnitView, at); err != nil {
			return err
		}
		in.Words = strings.Join(strings.Fields(in.Words), " ")
		var v validate.Validator
		// The number of a bill or a request can be one digit.
		v.Check(utf8.RuneCountInString(in.Words) >= 2 || len(in.Words) == 1 && in.Words[0] >= '0' && in.Words[0] <= '9', "words", "Type at least two characters.")
		v.Check(utf8.RuneCountInString(in.Words) <= 60, "words", "This is too long.")
		if err := v.Err(); err != nil {
			return err
		}
		// A number that does not fit is the number of nothing.
		number, err := strconv.ParseInt(lastDigits.FindString(in.Words), 10, 32)
		if err != nil {
			number = 0
		}
		rows, err := q.FindAnything(ctx, dbgen.FindAnythingParams{
			SocietyID: societyID, Words: in.Words, BillNumber: int32(number), Plate: validate.Plate(in.Words), Homes: true,
			Residents: p.Holds(authorization.ResidentView, at), Bills: p.Holds(authorization.InvoiceView, at), Requests: p.Holds(authorization.TicketView, at),
			Vehicles: p.Holds(authorization.VehicleView, at),
		})
		out = httpx.Convert(rows, func(r dbgen.FindAnythingRow) Hit { return Hit(r) })
		return err
	})
	return out, err
}
