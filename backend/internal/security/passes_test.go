package security

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestSchedule(t *testing.T) {
	t.Parallel()
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	day := func(s string) pgtype.Date {
		d, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return pgtype.Date{Time: d, Valid: true}
	}
	at := func(s string) time.Time {
		moment, err := time.ParseInLocation("2006-01-02 15:04", s, loc)
		if err != nil {
			t.Fatal(err)
		}
		return moment
	}
	office := schedule{day("2026-03-02"), day("2026-03-31"), nil, 9 * 60, 17 * 60}
	mondays := schedule{day("2026-03-02"), day("2026-03-31"), []int16{1}, 9 * 60, 17 * 60}
	nights := schedule{day("2026-03-02"), day("2026-03-02"), nil, 22 * 60, 6 * 60}
	whole := schedule{day("2026-03-02"), day("2026-03-02"), nil, 0, 24 * 60}
	for name, tc := range map[string]struct {
		s    schedule
		at   string
		want bool
	}{
		"first minute":                       {office, "2026-03-02 09:00", true},
		"too early":                          {office, "2026-03-02 08:59", false},
		"last minute":                        {office, "2026-03-31 16:59", true},
		"closing time":                       {office, "2026-03-31 17:00", false},
		"day before":                         {office, "2026-03-01 12:00", false},
		"day after":                          {office, "2026-04-01 12:00", false},
		"a Monday":                           {mondays, "2026-03-09 12:00", true},
		"a Tuesday":                          {mondays, "2026-03-10 12:00", false},
		"before midnight":                    {nights, "2026-03-02 23:59", true},
		"after midnight on the day after":    {nights, "2026-03-03 05:59", true},
		"morning after":                      {nights, "2026-03-03 06:00", false},
		"after midnight on the day it opens": {nights, "2026-03-02 01:00", false},
		"whole day, start":                   {whole, "2026-03-02 00:00", true},
		"whole day, end":                     {whole, "2026-03-02 23:59", true},
		"whole day, next":                    {whole, "2026-03-03 00:00", false},
	} {
		if got := tc.s.openAt(at(tc.at), loc); got != tc.want {
			t.Errorf("%s: got %t, want %t", name, got, tc.want)
		}
	}
	if spans := nights.spans(at("2026-03-03 01:00"), at("2026-03-03 05:00"), loc); len(spans) != 1 || !spans[0].from.Equal(at("2026-03-02 22:00")) || !spans[0].until.Equal(at("2026-03-03 06:00")) {
		t.Errorf("unexpected spans: %v", spans)
	}
}
