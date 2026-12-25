package club

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
)

func date(t *testing.T, text string) pgtype.Date {
	t.Helper()
	d, err := time.Parse(time.DateOnly, text)
	if err != nil {
		t.Fatal(err)
	}
	return pgtype.Date{Time: d, Valid: true}
}

func TestTermEnd(t *testing.T) {
	for _, tc := range []struct{ start, period, end string }{
		{"2026-01-01", "month", "2026-01-31"},
		{"2026-01-15", "month", "2026-02-14"},
		{"2026-01-31", "month", "2026-02-28"},
		{"2028-01-30", "month", "2028-02-29"},
		{"2026-03-31", "month", "2026-04-30"},
		{"2026-11-10", "quarter", "2027-02-09"},
		{"2026-04-01", "year", "2027-03-31"},
		{"2028-02-29", "year", "2029-02-28"},
	} {
		if got := termEnd(date(t, tc.start), tc.period).Time.Format(time.DateOnly); got != tc.end {
			t.Errorf("a %s from %s ends on %s, want %s", tc.period, tc.start, got, tc.end)
		}
	}
}

func TestRefundPercent(t *testing.T) {
	start := time.Date(2026, 5, 10, 18, 0, 0, 0, time.UTC)
	rules := dbgen.ClubBooking{FullRefundHours: 24, PartRefundHours: 4, PartRefundPercent: 50}
	for _, tc := range []struct {
		before time.Duration
		want   int16
	}{
		{48 * time.Hour, 100}, {24 * time.Hour, 100}, {24*time.Hour - time.Second, 50}, {4 * time.Hour, 50}, {4*time.Hour - time.Second, 0}, {-time.Hour, 0},
	} {
		if got := refundPercent(rules, start, start.Add(-tc.before)); got != tc.want {
			t.Errorf("%s before: %d percent, want %d", tc.before, got, tc.want)
		}
	}
	moved := start.Add(-3 * time.Hour)
	rules.MovedUpAt = &moved
	if a, b := refundPercent(rules, start, moved.Add(59*time.Minute)), refundPercent(rules, start, moved.Add(time.Hour)); a != 100 || b != 0 {
		t.Errorf("after moving up: %d and then %d percent", a, b)
	}
	if share(333, 50) != 167 || share(333, 0) != 0 || share(333, 100) != 333 {
		t.Error("a share is rounded the wrong way")
	}
}

func TestPrice(t *testing.T) {
	if got := price(true, 200, 50, 3, 1); got != 250 {
		t.Errorf("a court: %d", got)
	}
	if got := price(false, 200, 50, 3, 1); got != 650 {
		t.Errorf("a pool: %d", got)
	}
}

func TestSlots(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	hours := []dbgen.ClubHour{{Weekday: 0, Opens: 60, Closes: 330}, {Weekday: 0, Opens: 1200, Closes: 1440}, {Weekday: 1, Opens: 0, Closes: 1440}}
	// Sunday 29 March 2026: the clocks go from two to three. The slots still follow the clock on the wall.
	got := slotsOf(date(t, "2026-03-29"), loc, hours, 60)
	if len(got) != 7 {
		t.Fatalf("%d slots, want 7", len(got))
	}
	if last := got[6]; last.start.In(loc).Format("15:04") != "23:00" || last.end.In(loc).Format("15:04") != "00:00" {
		t.Errorf("the last slot is %v", last)
	}
	for i, s := range got[1:] {
		if s.start.Before(got[i].end) {
			t.Errorf("slot %v overlaps %v", s, got[i])
		}
		if !s.end.After(s.start) {
			t.Errorf("slot %v has no length", s)
		}
	}
	shut := []dbgen.ClubClosure{{StartsAt: got[5].start.Add(time.Minute), EndsAt: got[6].start}}
	if closed(got[4], shut) != nil || closed(got[5], shut) == nil || closed(got[6], shut) != nil {
		t.Error("a closure takes the wrong slots")
	}
}

func TestCards(t *testing.T) {
	box, err := secure.NewBox(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	s, person := NewService(nil, box), uuid.New()
	code := s.cardCode(person, 3)
	if id, version, ok := s.readCard(" " + code + "\n"); !ok || id != person || version != 3 {
		t.Errorf("%q reads as %v, %d, %v", code, id, version, ok)
	}
	for _, bad := range []string{"", "club", code + "0", code[:len(code)-1], "club." + person.String() + ".4." + code[len(code)-32:], "pass" + code[4:], "club.x.3.00"} {
		if _, _, ok := s.readCard(bad); ok {
			t.Errorf("%q passes", bad)
		}
	}
}
