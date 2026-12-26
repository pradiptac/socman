package subscription

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
)

// States of a subscription.
const (
	trial     = "trial"
	active    = "active"
	grace     = "grace"
	suspended = "suspended"
	included  = "included"
)

const (
	monthly = "monthly"
	yearly  = "yearly"
)

func monthsOf(term string) int {
	if term == yearly {
		return 12
	}
	return 1
}

// Days are at midnight UTC, whatever the timezone of the account, so that they can be compared and counted.

func date(t time.Time) pgtype.Date { return accounting.Day(t) }

func daysBetween(from, until time.Time) int { return int(until.Sub(from).Hours() / 24) }

// afterMonths is the same day of the month some months later, or the last day of a month that is too short.
// Counting always from the first day keeps the 31st from sliding to the 28th for good.
func afterMonths(anchor time.Time, months int) time.Time {
	y, m, d := anchor.Date()
	last := time.Date(y, m+time.Month(months)+1, 0, 0, 0, 0, 0, time.UTC).Day()
	return time.Date(y, m+time.Month(months), min(d, last), 0, 0, 0, 0, time.UTC)
}

// monthsApart is how many months after the anchor a day is that lies on such a boundary.
func monthsApart(anchor, day time.Time) int {
	return (day.Year()-anchor.Year())*12 + int(day.Month()) - int(anchor.Month())
}

// position says where a day is in a period: how many of its months are over, and from when until when the
// running one goes. The end is the first day of the next month.
func position(anchor, starts, day time.Time) (over int, monthStarts, monthEnds time.Time) {
	first := monthsApart(anchor, starts)
	for afterMonths(anchor, first+over+1).Compare(day) <= 0 {
		over++
	}
	return over, afterMonths(anchor, first+over), afterMonths(anchor, first+over+1)
}

// facts are what the state of an account follows from.
type facts struct {
	today     time.Time
	trialEnds time.Time
	hasPlan   bool
	// chosen is a plan that starts when the trial is over.
	chosen   bool
	hasUnits bool
	// unpaid is the day by which the oldest open invoice had to be paid. Zero if nothing is open.
	unpaid    time.Time
	graceDays int
}

// stand is the state of an account, and the last day on which everything still works if it is in trouble.
// Trouble is an invoice that is late, or a trial that ended without a plan. An account without units owes
// nothing and loses nothing.
func stand(f facts) (state string, until time.Time) {
	var since time.Time
	switch {
	case !f.unpaid.IsZero() && f.today.After(f.unpaid):
		since = f.unpaid
	case f.hasPlan:
		return active, until
	case !f.today.After(f.trialEnds) || !f.hasUnits:
		return trial, until
	case f.chosen:
		return active, until
	default:
		since = f.trialEnds
	}
	until = since.AddDate(0, 0, f.graceDays)
	if f.today.After(until) {
		return suspended, until
	}
	return grace, until
}

// price is what a society costs in a month.
type price struct{ unit, minimum int64 }

func (p price) monthly(units int32) int64 { return max(int64(units)*p.unit, p.minimum) }

// span is the time that an invoice covers: whole months, and before them some days of a month that has begun.
type span struct {
	from, until          time.Time
	months, days, ofDays int
}

// amount rounds down, in favour of the customer. The database checks the same sum.
func (s span) amount(monthly int64) int64 {
	return monthly*int64(s.months) + monthly*int64(s.days)/int64(s.ofDays)
}
