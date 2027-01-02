package installation

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
)

// How societies use the application, for our own staff. Numbers only: no names and nothing that somebody wrote. See ADR-0092.

const (
	// usageDays is how far back the numbers go.
	usageDays = 30
	// fewPeople is the number below which we only say that there are few, so that it points to nobody.
	fewPeople = 5
)

// people leaves out a small number that is not zero.
func people(n int64) *int64 {
	if n > 0 && n < fewPeople {
		return nil
	}
	return &n
}

type SocietyInUse struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	TenantName string    `json:"tenant_name"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"created_at"`
	Homes      int64     `json:"homes"`
	// ResidentsWithLogin and PeopleLastWeek are null for one to four people.
	ResidentsWithLogin *int64 `json:"residents_with_login"`
	PeopleLastWeek     *int64 `json:"people_last_week"`
	Undelivered        int64  `json:"undelivered"`
	OpenProblems       int64  `json:"open_problems"`
	Failures           int64  `json:"failures"`
}

func inUse(r dbgen.ListSocietiesInUseRow) SocietyInUse {
	return SocietyInUse{
		r.ID, r.Name, r.TenantName, r.Status, r.CreatedAt, r.Homes, people(r.ResidentsWithLogin), people(r.PeopleLastWeek), r.Undelivered, r.OpenProblems, r.Failures,
	}
}

func (s *Service) getUsage(w http.ResponseWriter, r *http.Request) error {
	c, err := httpx.ParseCursor(r)
	if err != nil {
		return err
	}
	page, err := s.Usage(r.Context(), authorization.FromContext(r.Context()), c)
	if err != nil {
		return err
	}
	return httpx.Page(w, r, page)
}

// Usage lists the societies, newest first.
func (s *Service) Usage(ctx context.Context, p *authorization.Principal, c httpx.Cursor) (page httpx.PageOf[SocietyInUse], err error) {
	if err := p.Require(authorization.UsageView, authorization.Resource{}); err != nil {
		return page, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		rows, err := q.ListSocietiesInUse(ctx, dbgen.ListSocietiesInUseParams{Days: usageDays, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c, func(r dbgen.ListSocietiesInUseRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID }, inUse)
		return err
	})
	return page, err
}

// Part is how often one part of the product was used.
type Part struct {
	Code  string `json:"code"`
	Times int64  `json:"times"`
}

// Failure is something that did not work: where, why, how often and on how many days.
type Failure struct {
	Method  string      `json:"method"`
	Route   string      `json:"route"`
	Code    string      `json:"code"`
	Times   int64       `json:"times"`
	Days    int64       `json:"days"`
	LastDay pgtype.Date `json:"last_day"`
}

type Undelivered struct {
	Channel string `json:"channel"`
	Reason  string `json:"reason"`
	Times   int64  `json:"times"`
}

type Problems struct {
	Open         int64 `json:"open"`
	All          int64 `json:"all"`
	WaitingForUs int64 `json:"waiting_for_us"`
}

type SocietyUsage struct {
	SocietyInUse
	Days        int           `json:"days"`
	Parts       []Part        `json:"parts"`
	FailedMost  []Failure     `json:"failed_most"`
	NotArrived  []Undelivered `json:"not_arrived"`
	ProblemsNow Problems      `json:"problems"`
}

var usedSociety = endpoint.Record{Param: "societyId", What: "society"}

// SocietyUsage says which parts one society uses, and where it gets stuck.
func (s *Service) SocietyUsage(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out SocietyUsage, err error) {
	if err := p.Require(authorization.UsageView, authorization.Resource{}); err != nil {
		return out, err
	}
	since := time.Now().AddDate(0, 0, -usageDays)
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		r, err := q.GetSocietyInUse(ctx, dbgen.GetSocietyInUseParams{Days: usageDays, ID: id})
		if database.IsNoRows(err) {
			return apperr.NotFound("society")
		}
		if err != nil {
			return err
		}
		out = SocietyUsage{SocietyInUse: inUse(dbgen.ListSocietiesInUseRow(r)), Days: usageDays}
		n, err := q.CountUse(ctx, dbgen.CountUseParams{SocietyID: id, Since: since})
		if err != nil {
			return err
		}
		out.Parts = []Part{
			{"bills", n.Bills},
			{"payments", n.Payments},
			{"passes", n.Passes},
			{"visits", n.Visits},
			{"works", n.Works},
			{"requests", n.Requests},
			{"bookings", n.Bookings},
			{"notices", n.Notices},
			{"polls", n.Polls},
			{"documents", n.Documents},
			{"letters", n.Letters},
			{"tasks", n.Tasks},
		}
		failed, err := q.ListFailures(ctx, dbgen.ListFailuresParams{SocietyID: id, Days: usageDays})
		if err != nil {
			return err
		}
		out.FailedMost = httpx.Convert(failed, func(r dbgen.ListFailuresRow) Failure { return Failure(r) })
		lost, err := q.CountUndelivered(ctx, dbgen.CountUndeliveredParams{SocietyID: id, Since: since})
		if err != nil {
			return err
		}
		out.NotArrived = httpx.Convert(lost, func(r dbgen.CountUndeliveredRow) Undelivered { return Undelivered(r) })
		told, err := q.CountProblems(ctx, dbgen.CountProblemsParams{SocietyID: &id, Since: since})
		out.ProblemsNow = Problems{told.Open, told.AllOfThem, told.WaitingForUs}
		return err
	})
	return out, err
}
