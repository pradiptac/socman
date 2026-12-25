package club

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/dbgen"
)

// changeOfMind is how long someone who got a place from the waiting list can give it back for free: they
// did not choose the moment.
const changeOfMind = time.Hour

// refundPercent says how much of the price someone gets back who cancels now, under the rules that the
// booking was made with.
func refundPercent(b dbgen.ClubBooking, start, now time.Time) int16 {
	before := func(hours int16) bool { return !now.After(start.Add(-time.Duration(hours) * time.Hour)) }
	switch {
	case b.MovedUpAt != nil && now.Before(b.MovedUpAt.Add(changeOfMind)) && now.Before(start):
		return 100
	case before(b.FullRefundHours):
		return 100
	case before(b.PartRefundHours):
		return b.PartRefundPercent
	default:
		return 0
	}
}

// share is a percentage of an amount. What does not divide counts for the member.
func share(amount int64, percent int16) int64 { return (amount*int64(percent) + 99) / 100 }

// termEnd is the last day of a membership that starts on a day. A month from 31 January ends in February.
func termEnd(start pgtype.Date, period string) pgtype.Date {
	months := map[string]int{"month": 1, "quarter": 3, "year": 12}[period]
	y, m, d := start.Time.Date()
	first := time.Date(y, m+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1)
	if d > last.Day() {
		return pgtype.Date{Time: last, Valid: true} // The next one starts on the first.
	}
	return pgtype.Date{Time: first.AddDate(0, 0, d-2), Valid: true}
}

// price is what a booking costs. Where it takes the whole court or table, the number of members does not matter.
func price(whole bool, price, guestFee int64, members, guests int) int64 {
	if !whole {
		price *= int64(members)
	}
	return price + guestFee*int64(guests)
}

// slot is one time in which a facility can be booked.
type slot struct{ start, end time.Time }

// slotsOf lists the slots of a day from the opening hours, by the clock on the wall.
func slotsOf(day pgtype.Date, loc *time.Location, hours []dbgen.ClubHour, minutes int16) []slot {
	var out []slot
	y, m, d := day.Time.Date()
	at := func(minute int) time.Time { return time.Date(y, m, d, 0, minute, 0, 0, loc) }
	for _, h := range hours {
		if int(h.Weekday) != int(day.Time.Weekday()) {
			continue
		}
		for from := int(h.Opens); from+int(minutes) <= int(h.Closes); from += int(minutes) {
			// An hour that the clocks leave out has no length.
			if s := (slot{at(from), at(from + int(minutes))}); s.end.After(s.start) {
				out = append(out, s)
			}
		}
	}
	return out
}

func (s slot) overlaps(from, until time.Time) bool { return s.start.Before(until) && s.end.After(from) }

func closed(s slot, closures []dbgen.ClubClosure) *dbgen.ClubClosure {
	for i, c := range closures {
		if s.overlaps(c.StartsAt, c.EndsAt) {
			return &closures[i]
		}
	}
	return nil
}
