package security

import (
	"context"
	"errors"
	"math"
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
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// A home can note what it pays its household help. Only the people of that home see it: the office has no way to open it,
// and our audit log tells that something changed but no amount. No money moves here. See ADR-0075.

const (
	perMonth = "month"
	perDay   = "day"

	// mostPay keeps sums far away from what a number can hold.
	mostPay = 1_000_000_000
)

type Wage struct {
	// Per is month or day.
	Per         string `json:"per"`
	AmountMinor int64  `json:"amount_minor"`
	// FirstMonth is the first day of the month from which this holds.
	FirstMonth pgtype.Date `json:"first_month"`
}

type PayDay struct {
	Day pgtype.Date `json:"day"`
	// Came is what the gate saw. Worked is what counts: the home can correct it.
	Came   bool `json:"came"`
	Worked bool `json:"worked"`
}

type PayChange struct {
	Month       pgtype.Date `json:"month"`
	AmountMinor int64       `json:"amount_minor"`
	Note        *string     `json:"note"`
}

type PaymentMade struct {
	ID          uuid.UUID   `json:"id"`
	PaidOn      pgtype.Date `json:"paid_on"`
	AmountMinor int64       `json:"amount_minor"`
	Note        *string     `json:"note"`
	EnteredBy   string      `json:"entered_by"`
}

// Pay is one month of one helper at one home.
type Pay struct {
	HelperID   uuid.UUID   `json:"helper_id"`
	HelperName string      `json:"helper_name"`
	UnitCode   string      `json:"unit_code"`
	Currency   string      `json:"currency"`
	Month      pgtype.Date `json:"month"`
	// FirstMonth is when they began here, and LastMonth the newest that can be opened.
	FirstMonth pgtype.Date `json:"first_month"`
	LastMonth  pgtype.Date `json:"last_month"`
	// Wage is empty until the home has entered one that holds in this month.
	// Ended says that they no longer work for this home.
	Ended      bool      `json:"ended"`
	Wage       *Wage     `json:"wage"`
	Days       []PayDay  `json:"days"`
	DaysWorked int       `json:"days_worked"`
	Change     PayChange `json:"change"`
	// EarnedMinor is for this month, with the change.
	EarnedMinor int64         `json:"earned_minor"`
	Payments    []PaymentMade `json:"payments"`
	PaidMinor   int64         `json:"paid_minor"`
	// BeforeMinor is what is open from earlier months, or negative when more was paid. DueMinor has everything.
	BeforeMinor int64 `json:"before_minor"`
	DueMinor    int64 `json:"due_minor"`
}

func monthOf(t time.Time) pgtype.Date {
	return pgtype.Date{Time: time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC), Valid: true}
}

// job is the work of a helper for the home of the reader.
type job struct {
	dbgen.FindOwnEngagementRow
	// first and last are the months to look at, as the society counts days: a home can note something for a month before it
	// began here. today is a day there.
	began, first, last, today pgtype.Date
}

func (*Service) job(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (j job, err error) {
	missing := apperr.NotFound("entry")
	j.FindOwnEngagementRow, err = q.FindOwnEngagement(ctx, dbgen.FindOwnEngagementParams{UserID: p.UserID, ID: id})
	if database.IsNoRows(err) || err == nil && outside(p, j.TenantID, j.SocietyID) {
		return j, missing
	}
	if err != nil {
		return j, err
	}
	at := authorization.Resource{ID: id, TenantID: j.TenantID, SocietyID: j.SocietyID, UnitID: j.UnitID, Owners: []uuid.UUID{p.UserID}}
	if err := p.Require(authorization.HelperManage, at); err != nil {
		return j, hide(p, err, authorization.HelperView, at, "entry")
	}
	loc, err := time.LoadLocation(j.Timezone)
	if err != nil {
		return j, err
	}
	now := time.Now().In(loc)
	j.today = pgtype.Date{Time: time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC), Valid: true}
	j.first, j.last = monthOf(j.CreatedAt.In(loc)), monthOf(now)
	if j.EndedAt != nil {
		j.last = monthOf(j.EndedAt.In(loc))
	}
	j.began = j.first
	noted, err := q.FirstPayMonth(ctx, id)
	if err != nil {
		return j, err
	}
	if noted.Valid && noted.Time.Before(j.first.Time) {
		j.first = noted
	}
	return j, nil
}

// changing runs fn for a home that changes what it noted, one after the other.
func (s *Service) changing(ctx context.Context, p *authorization.Principal, id uuid.UUID, action string, fn func(*dbgen.Queries, job) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		j, err := s.job(ctx, q, p, id)
		if err != nil {
			return err
		}
		if err := q.LockEngagement(ctx, id); err != nil {
			return err
		}
		if err := fn(q, j); err != nil {
			return err
		}
		return record(ctx, q, p, "resident.helper_pay."+action, "helper", j.SocietyID, j.HelperID, map[string]any{"unit_id": j.UnitID})
	})
}

// month checks the month of something that is entered. A home may have used this before the helper was registered here.
func (j job) month(v *validate.Validator, field string, m pgtype.Date) {
	v.Check(m.Valid && m.Time.Day() == 1 && !m.Time.Before(j.began.Time.AddDate(0, -12, 0)) && !m.Time.After(j.last.Time), field, "Choose a month in which they work for you.")
}

func (s *Service) getPay(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		var month pgtype.Date
		if text := r.URL.Query().Get("month"); text != "" {
			t, err := time.Parse("2006-01", text)
			if err != nil {
				return apperr.BadRequest("This month is not valid.")
			}
			month = monthOf(t)
		}
		out, err := s.Pay(r.Context(), authorization.FromContext(r.Context()), id, month)
		if err != nil {
			return err
		}
		return httpx.OK(w, r, http.StatusOK, out)
	}
}

// Pay works out one month. Without a month it is the newest.
func (s *Service) Pay(ctx context.Context, p *authorization.Principal, id uuid.UUID, month pgtype.Date) (out Pay, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		j, err := s.job(ctx, q, p, id)
		if err != nil {
			return err
		}
		if !month.Valid {
			month = j.last
		}
		wages, err := q.ListHelperWages(ctx, id)
		if err != nil {
			return err
		}
		if month.Time.Before(j.first.Time) || month.Time.After(j.last.Time) {
			return apperr.NotFound("month")
		}
		out = Pay{
			HelperID: j.HelperID, HelperName: j.HelperName, UnitCode: j.UnitCode, Currency: j.Currency, Month: month, FirstMonth: j.first, LastMonth: j.last, Ended: j.EndedAt != nil,
			Days: []PayDay{}, Payments: []PaymentMade{}, Change: PayChange{Month: month},
		}
		end := pgtype.Date{Time: month.Time.AddDate(0, 1, -1), Valid: true}
		days, err := q.ListHelperDays(ctx, dbgen.ListHelperDaysParams{EngagementID: id, FromDay: j.first, UntilDay: end})
		if err != nil {
			return err
		}
		worked := map[pgtype.Date]int{}
		for _, d := range days {
			x := PayDay(d)
			if x.Worked {
				worked[monthOf(d.Day.Time)]++
			}
			if !d.Day.Time.Before(month.Time) {
				out.Days = append(out.Days, x)
			}
		}
		out.DaysWorked = worked[month]
		changes, err := q.ListHelperChanges(ctx, dbgen.ListHelperChangesParams{EngagementID: id, UntilMonth: month})
		if err != nil {
			return err
		}
		changed := map[pgtype.Date]int64{}
		for _, c := range changes {
			changed[c.Month] = c.AmountMinor
			if c.Month == month {
				out.Change = PayChange(c)
			}
		}
		for m := j.first; !m.Time.After(month.Time); m.Time = m.Time.AddDate(0, 1, 0) {
			earned := changed[m]
			if w := wageIn(wages, m); w != nil {
				earned += w.in(worked[m])
				if m == month {
					out.Wage = w
				}
			}
			if m == month {
				out.EarnedMinor = earned
			} else {
				out.BeforeMinor += earned
			}
		}
		paid, err := q.ListHelperPayments(ctx, dbgen.ListHelperPaymentsParams{EngagementID: id, UntilMonth: month})
		for _, x := range paid {
			if x.Month == month {
				out.Payments = append(out.Payments, PaymentMade{x.ID, x.PaidOn, x.AmountMinor, x.Note, x.EnteredByName})
				out.PaidMinor += x.AmountMinor
			} else {
				out.BeforeMinor -= x.AmountMinor
			}
		}
		out.DueMinor = out.BeforeMinor + out.EarnedMinor - out.PaidMinor
		return err
	})
	return out, err
}

// wageIn is the last wage that began by some month.
func wageIn(wages []dbgen.ListHelperWagesRow, month pgtype.Date) *Wage {
	var out *Wage
	for _, w := range wages {
		if !w.FirstMonth.Time.After(month.Time) {
			out = &Wage{w.Per, w.AmountMinor, w.FirstMonth}
		}
	}
	return out
}

// in is what a wage comes to in a month. A wage by the month is due in full: what is taken off is up to the home.
func (w Wage) in(days int) int64 {
	if w.Per == perDay {
		return w.AmountMinor * int64(days)
	}
	return w.AmountMinor
}

// EarlierWork is somebody who worked for the home of the reader before.
type EarlierWork struct {
	ID         uuid.UUID `json:"id"`
	HelperName string    `json:"helper_name"`
	HelperKind string    `json:"helper_kind"`
	UnitCode   string    `json:"unit_code"`
	EndedAt    time.Time `json:"ended_at"`
}

func (s *Service) EarlierWork(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []EarlierWork, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := tenancy.LoadSociety(ctx, q, p, societyID); err != nil {
			return err
		}
		rows, err := q.ListEarlierWork(ctx, dbgen.ListEarlierWorkParams{UserID: p.UserID, SocietyID: societyID})
		out = httpx.Convert(rows, func(r dbgen.ListEarlierWorkRow) EarlierWork { return EarlierWork(r) })
		return err
	})
	return out, err
}

func (s *Service) SetWage(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Wage) error {
	return s.changing(ctx, p, id, "wage", func(q *dbgen.Queries, j job) error {
		var v validate.Validator
		v.OneOf("per", in.Per, perMonth, perDay)
		v.Check(in.AmountMinor >= 0 && in.AmountMinor <= mostPay, "amount_minor", "Enter an amount above zero.")
		j.month(&v, "first_month", in.FirstMonth)
		if err := v.Err(); err != nil {
			return err
		}
		if in.AmountMinor == 0 { // Entered by mistake: the wage before it goes on.
			return q.ForgetHelperWage(ctx, dbgen.ForgetHelperWageParams{EngagementID: id, FirstMonth: in.FirstMonth})
		}
		return q.SetHelperWage(ctx, dbgen.SetHelperWageParams{
			TenantID: j.TenantID, SocietyID: j.SocietyID, EngagementID: id, FirstMonth: in.FirstMonth, Per: in.Per, AmountMinor: in.AmountMinor, SetBy: p.UserID,
		})
	})
}

type PayDayChange struct {
	Day pgtype.Date `json:"day"`
	// Worked is empty to go by what the gate saw again.
	Worked *bool `json:"worked"`
}

func (s *Service) SetPayDay(ctx context.Context, p *authorization.Principal, id uuid.UUID, in PayDayChange) error {
	return s.changing(ctx, p, id, "day", func(q *dbgen.Queries, j job) error {
		var v validate.Validator
		v.Date("day", in.Day)
		if err := v.Err(); err != nil {
			return err
		}
		j.month(&v, "day", monthOf(in.Day.Time))
		v.Check(!in.Day.Time.After(j.today.Time), "day", "Choose a day that is not after today.")
		if err := v.Err(); err != nil {
			return err
		}
		if in.Worked == nil {
			return q.ForgetHelperDay(ctx, dbgen.ForgetHelperDayParams{EngagementID: id, Day: in.Day})
		}
		return q.SetHelperDay(ctx, dbgen.SetHelperDayParams{EngagementID: id, Day: in.Day, TenantID: j.TenantID, SocietyID: j.SocietyID, Worked: *in.Worked})
	})
}

func (s *Service) SetPayChange(ctx context.Context, p *authorization.Principal, id uuid.UUID, in PayChange) error {
	in.Note = validate.Clean(in.Note)
	return s.changing(ctx, p, id, "change", func(q *dbgen.Queries, j job) error {
		var v validate.Validator
		j.month(&v, "month", in.Month)
		v.Check(math.Abs(float64(in.AmountMinor)) <= mostPay, "amount_minor", "This amount is too large.")
		v.Optional("note", in.Note, 300)
		if err := v.Err(); err != nil {
			return err
		}
		if in.AmountMinor == 0 {
			return q.ForgetHelperChange(ctx, dbgen.ForgetHelperChangeParams{EngagementID: id, Month: in.Month})
		}
		return q.SetHelperChange(ctx, dbgen.SetHelperChangeParams{
			EngagementID: id, Month: in.Month, TenantID: j.TenantID, SocietyID: j.SocietyID, AmountMinor: in.AmountMinor, Note: in.Note,
		})
	})
}

type NewPaymentMade struct {
	Month       pgtype.Date `json:"month"`
	PaidOn      pgtype.Date `json:"paid_on"`
	AmountMinor int64       `json:"amount_minor"`
	Note        *string     `json:"note"`
}

func (s *Service) AddPayment(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewPaymentMade) (made uuid.UUID, err error) {
	in.Note = validate.Clean(in.Note)
	err = s.changing(ctx, p, id, "payment", func(q *dbgen.Queries, j job) error {
		var v validate.Validator
		j.month(&v, "month", in.Month)
		v.Date("paid_on", in.PaidOn)
		v.Check(!in.PaidOn.Time.After(j.today.Time), "paid_on", "Choose a day that is not after today.")
		v.Check(in.AmountMinor > 0 && in.AmountMinor <= mostPay, "amount_minor", "Enter an amount above zero.")
		v.Optional("note", in.Note, 300)
		if err := v.Err(); err != nil {
			return err
		}
		made, err = q.AddHelperPayment(ctx, dbgen.AddHelperPaymentParams{
			TenantID: j.TenantID, SocietyID: j.SocietyID, EngagementID: id, Month: in.Month, PaidOn: in.PaidOn, AmountMinor: in.AmountMinor, Note: in.Note, EnteredBy: p.UserID,
		})
		return err
	})
	return made, err
}

// RemovePayment takes back what was entered by mistake. These are notes of the home and no books.
func (s *Service) RemovePayment(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	var engagement uuid.UUID
	if err := s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		x, err := q.GetHelperPayment(ctx, id)
		if database.IsNoRows(err) {
			return apperr.NotFound("payment")
		}
		engagement = x.EngagementID
		return err
	}); err != nil {
		return err
	}
	err := s.changing(ctx, p, engagement, "payment_removed", func(q *dbgen.Queries, _ job) error { return q.RemoveHelperPayment(ctx, id) })
	if errors.Is(err, apperr.NotFound("")) {
		return apperr.NotFound("payment")
	}
	return err
}
