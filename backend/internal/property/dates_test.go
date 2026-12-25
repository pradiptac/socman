package property

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func date(s string) pgtype.Date {
	if s == "" {
		return pgtype.Date{}
	}
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return pgtype.Date{Time: t, Valid: true}
}

func TestCurrent(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		from, until, day string
		want             bool
	}{
		{"2026-01-01", "", "2025-12-31", false},
		{"2026-01-01", "", "2026-01-01", true},
		{"2026-01-01", "2026-02-01", "2026-01-31", true},
		{"2026-01-01", "2026-02-01", "2026-02-01", false},
		{"2026-01-01", "2026-01-01", "2026-01-01", false},
	} {
		if got := current(date(tc.from), date(tc.until), date(tc.day)); got != tc.want {
			t.Errorf("%s to %s on %s: got %v", tc.from, tc.until, tc.day, got)
		}
	}
}

func TestCheckEnd(t *testing.T) {
	t.Parallel()
	const today = "2026-06-15"
	for _, tc := range []struct {
		name, from, until, end string
		ok                     bool
	}{
		{"today", "2026-01-01", "", today, true},
		{"in the past", "2026-01-01", "", "2026-03-01", true},
		{"later on", "2026-01-01", "", "2026-12-31", true},
		{"on the first day", "2026-01-01", "", "2026-01-01", true},
		{"before the first day", "2026-01-01", "", "2025-12-31", false},
		{"without a day", "2026-01-01", "", "", false},
		{"earlier than agreed", "2026-01-01", "2026-12-31", "2026-07-01", true},
		{"later than agreed", "2026-01-01", "2026-12-31", "2027-01-31", false},
		{"ended yesterday", "2026-01-01", "2026-06-14", "2026-06-01", false},
		{"ended today", "2026-01-01", today, "2026-06-01", false},
		{"cancelled before it starts", "2026-09-01", "", "2026-09-01", true},
	} {
		if err := checkEnd(date(tc.from), date(tc.until), date(tc.end), date(today)); (err == nil) != tc.ok {
			t.Errorf("%s: got %v", tc.name, err)
		}
	}
}
