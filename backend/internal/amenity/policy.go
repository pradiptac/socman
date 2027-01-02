package amenity

import (
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/dbgen"
)

// repeatWithin is how far ahead bookings of every week can go.
const repeatWithin = 92

// slot is one time in which a place can be booked.
type slot struct {
	start, end time.Time
	// minute is when it starts on the clock, counted from midnight.
	minute int16
}

// slotsOf lists the slots of a day from the opening hours, by the clock on the wall.
func slotsOf(day pgtype.Date, loc *time.Location, hours []dbgen.AmenityHour, minutes int16) []slot {
	var out []slot
	y, m, d := day.Time.Date()
	at := func(minute int) time.Time { return time.Date(y, m, d, 0, minute, 0, 0, loc) }
	for _, h := range hours {
		if int(h.Weekday) != int(day.Time.Weekday()) {
			continue
		}
		for from := int(h.Opens); from+int(minutes) <= int(h.Closes); from += int(minutes) {
			// An hour that the clocks leave out has no length.
			if s := (slot{at(from), at(from + int(minutes)), int16(from)}); s.end.After(s.start) { //nolint:gosec // Less than a day.
				out = append(out, s)
			}
		}
	}
	return out
}

// inARow returns so many slots, the first of which starts at a moment, or nothing if they do not follow one
// another. A guest room that is open all day goes on over midnight.
func inARow(start time.Time, count int, loc *time.Location, hours []dbgen.AmenityHour, minutes int16) []slot {
	var out []slot
	next := start
	for day := dayAt(start, loc); len(out) < count; day.Time = day.Time.AddDate(0, 0, 1) {
		before := len(out)
		for _, s := range slotsOf(day, loc, hours, minutes) {
			if len(out) < count && s.start.Equal(next) {
				out, next = append(out, s), s.end
			}
		}
		if len(out) == before {
			return nil
		}
	}
	return out
}

// priceOf is what a slot costs: the first rule that fits its start, or the normal price.
func priceOf(s slot, loc *time.Location, normal int64, rules []dbgen.AmenityPrice) int64 {
	weekday := int16(s.start.In(loc).Weekday()) //nolint:gosec // At most 6.
	for _, r := range rules {
		if slices.Contains(r.Weekdays, weekday) && s.minute >= r.FromMinute && s.minute < r.UntilMinute {
			return r.PriceMinor
		}
	}
	return normal
}

// late is whether a household that cancels now does so after the time in which it is free.
func late(b dbgen.AmenityBooking, now time.Time) bool {
	return b.Status == booked && now.After(b.StartsAt.Add(-time.Duration(b.FreeCancelHours)*time.Hour))
}

// kept is what the society keeps of the price when a household cancels now, under the rules that it booked
// with. What does not divide counts for the household.
func kept(b dbgen.AmenityBooking, now time.Time) int64 {
	if !late(b, now) {
		return 0
	}
	return b.PriceMinor * int64(b.KeepPercent) / 100
}

func closed(from, until time.Time, closures []dbgen.AmenityClosure) *dbgen.AmenityClosure {
	for i, c := range closures {
		if from.Before(c.EndsAt) && until.After(c.StartsAt) {
			return &closures[i]
		}
	}
	return nil
}
