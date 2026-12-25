package maintenance

import (
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// Target is an amount of time until something has to happen.
type Target struct {
	Amount int16  `json:"amount"`
	Unit   string `json:"unit"`
}

const (
	hours = "hours"
	days  = "days"
)

// calendar knows when a society's maintenance works. Its minutes count from midnight.
type calendar struct {
	loc         *time.Location
	weekdays    []int16
	from, until int16
	holidays    map[string]bool
}

func midnight(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, loc)
}

func (c calendar) at(day time.Time, minute int16) time.Time {
	y, m, d := day.Date()
	return time.Date(y, m, d, 0, int(minute), 0, 0, c.loc)
}

func (c calendar) worksOn(day time.Time) bool {
	weekday := int16(day.Weekday()) //nolint:gosec // At most 6.
	if weekday == 0 {
		weekday = 7
	}
	return slices.Contains(c.weekdays, weekday) && !c.holidays[day.Format(time.DateOnly)]
}

// nextDay is the first working day after the given one. There is one, because holidays are few and at
// least one weekday counts.
func (c calendar) nextDay(day time.Time) time.Time {
	for {
		if day = day.AddDate(0, 0, 1); c.worksOn(day) {
			return day
		}
	}
}

// open returns the first moment of working time that is not before t, and its day.
func (c calendar) open(t time.Time) (time.Time, time.Time) {
	day := midnight(t, c.loc)
	if c.worksOn(day) && t.Before(c.at(day, c.until)) {
		if start := c.at(day, c.from); t.Before(start) {
			t = start
		}
		return t, day
	}
	day = c.nextDay(day)
	return c.at(day, c.from), day
}

// after returns when a target that counts from t is due. In working time, hours count only while someone
// works, and one day later is the same time on the next working day.
func (c calendar) after(t time.Time, target Target, aroundTheClock bool) time.Time {
	amount := int(target.Amount)
	if aroundTheClock {
		if target.Unit == days {
			return t.In(c.loc).AddDate(0, 0, amount)
		}
		return t.Add(time.Duration(amount) * time.Hour)
	}
	t, day := c.open(t)
	if target.Unit == days {
		minutes := t.Sub(c.at(day, c.from))
		for range amount {
			day = c.nextDay(day)
		}
		return c.at(day, c.from).Add(minutes)
	}
	for left := time.Duration(amount) * time.Hour; ; {
		rest := c.at(day, c.until).Sub(t)
		if left <= rest {
			return t.Add(left)
		}
		left -= rest
		day = c.nextDay(day)
		t = c.at(day, c.from)
	}
}

// finish is the end of the last of so many working days, the first of which is the given day or the next
// one on which someone works.
func (c calendar) finish(day time.Time, count int16) time.Time {
	_, day = c.open(midnight(day, c.loc))
	for range count - 1 {
		day = c.nextDay(day)
	}
	return c.at(day, c.until)
}

// recurrence is a series of dates that starts on the first.
type recurrence struct {
	first time.Time
	every int
	unit  string
}

// from returns the first date of the series that is not before the given one. Months count from the first
// date, so a series that starts on the 31st comes back to the 31st after a shorter month.
func (r recurrence) from(day time.Time) time.Time {
	for n := 0; ; n += r.every {
		at := r.first
		switch r.unit {
		case "day":
			at = at.AddDate(0, 0, n)
		case "week":
			at = at.AddDate(0, 0, 7*n)
		default:
			month := time.Date(at.Year(), at.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
			last := month.AddDate(0, 1, -1).Day()
			at = month.AddDate(0, 0, min(at.Day(), last)-1)
		}
		if !at.Before(day) {
			return at
		}
	}
}

// date is a day without a place, as the database keeps it.
func date(t time.Time) pgtype.Date {
	y, m, d := t.Date()
	return pgtype.Date{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Valid: true}
}
