package maintenance

import (
	"testing"
	"time"
)

func office(t *testing.T, zone string) calendar {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	// Monday to Saturday, 9 to 18. Friday, 1 January 2027 is a holiday.
	return calendar{loc: loc, weekdays: []int16{1, 2, 3, 4, 5, 6}, from: 540, until: 1080, holidays: map[string]bool{"2027-01-01": true}}
}

func TestDeadlines(t *testing.T) {
	t.Parallel()
	c := office(t, "Asia/Kolkata")
	for _, tc := range []struct {
		name, from string
		target     Target
		clock      bool
		want       string
	}{
		{"hours within a day", "2026-12-28 10:15", Target{4, hours}, false, "2026-12-28 14:15"},
		{"hours that end exactly at closing time", "2026-12-28 14:00", Target{4, hours}, false, "2026-12-28 18:00"},
		{"hours over night", "2026-12-28 16:00", Target{4, hours}, false, "2026-12-29 11:00"},
		{"asked at night", "2026-12-28 23:30", Target{4, hours}, false, "2026-12-29 13:00"},
		{"asked early", "2026-12-28 06:00", Target{4, hours}, false, "2026-12-28 13:00"},
		{"asked at closing time", "2026-12-28 18:00", Target{1, hours}, false, "2026-12-29 10:00"},
		{"over Sunday", "2026-12-26 17:00", Target{4, hours}, false, "2026-12-28 12:00"},
		{"over a holiday", "2026-12-31 17:00", Target{4, hours}, false, "2027-01-02 12:00"},
		{"longer than a day", "2026-12-28 10:00", Target{20, hours}, false, "2026-12-30 12:00"},
		{"one working day", "2026-12-28 10:15", Target{1, days}, false, "2026-12-29 10:15"},
		{"one working day over a holiday", "2026-12-31 10:15", Target{1, days}, false, "2027-01-02 10:15"},
		{"five working days", "2026-12-28 10:15", Target{5, days}, false, "2027-01-04 10:15"},
		{"one working day from Sunday", "2026-12-27 10:15", Target{1, days}, false, "2026-12-29 09:00"},
		{"around the clock", "2026-12-26 23:30", Target{4, hours}, true, "2026-12-27 03:30"},
		{"days around the clock", "2026-12-31 23:30", Target{2, days}, true, "2027-01-02 23:30"},
	} {
		from, err := time.ParseInLocation("2006-01-02 15:04", tc.from, c.loc)
		if err != nil {
			t.Fatal(err)
		}
		// The place of whoever asks makes no difference.
		if got := c.after(from.UTC(), tc.target, tc.clock).In(c.loc).Format("2006-01-02 15:04"); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}

// TestDeadlinesWhenClocksChange uses a place where Sunday, 28 March 2027 has 23 hours.
func TestDeadlinesWhenClocksChange(t *testing.T) {
	t.Parallel()
	c := office(t, "Europe/Berlin")
	from := time.Date(2027, 3, 27, 17, 0, 0, 0, c.loc)
	if got := c.after(from, Target{2, hours}, false); !got.Equal(time.Date(2027, 3, 29, 10, 0, 0, 0, c.loc)) {
		t.Errorf("working time: got %v", got)
	}
	if got := c.after(from, Target{1, days}, false); !got.Equal(time.Date(2027, 3, 29, 17, 0, 0, 0, c.loc)) {
		t.Errorf("working day: got %v", got)
	}
}

func TestFinish(t *testing.T) {
	t.Parallel()
	c := office(t, "Asia/Kolkata")
	for from, want := range map[string]string{"2026-12-28": "2026-12-30 18:00", "2026-12-27": "2026-12-30 18:00", "2026-12-31": "2027-01-04 18:00"} {
		day, _ := time.Parse(time.DateOnly, from)
		if got := c.finish(time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, c.loc), 3).Format("2006-01-02 15:04"); got != want {
			t.Errorf("from %s: got %s, want %s", from, got, want)
		}
	}
}

func TestRecurrence(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		first string
		every int
		unit  string
		after string
		want  string
	}{
		{"2027-01-31", 1, "month", "2027-02-01", "2027-02-28"},
		{"2027-01-31", 1, "month", "2027-03-01", "2027-03-31"},
		{"2027-01-31", 3, "month", "2027-02-01", "2027-04-30"},
		{"2027-01-31", 1, "month", "2027-01-31", "2027-01-31"},
		{"2027-01-31", 12, "month", "2029-06-01", "2030-01-31"},
		{"2027-01-04", 2, "week", "2027-01-05", "2027-01-18"},
		{"2027-01-04", 1, "day", "2027-02-10", "2027-02-10"},
	} {
		first, _ := time.Parse(time.DateOnly, tc.first)
		after, _ := time.Parse(time.DateOnly, tc.after)
		if got := (recurrence{first, tc.every, tc.unit}).from(after).Format(time.DateOnly); got != tc.want {
			t.Errorf("%+v: got %s", tc, got)
		}
	}
}
