package subscription

import (
	"testing"
	"time"
)

func day(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestAfterMonths(t *testing.T) {
	for _, tc := range []struct {
		anchor string
		months int
		want   string
	}{
		{"2026-01-15", 1, "2026-02-15"},
		{"2026-01-31", 1, "2026-02-28"},
		{"2026-01-31", 2, "2026-03-31"},
		{"2028-01-31", 1, "2028-02-29"},
		{"2026-12-26", 1, "2027-01-26"},
		{"2028-02-29", 12, "2029-02-28"},
		{"2028-02-29", 48, "2032-02-29"},
	} {
		if got := afterMonths(day(tc.anchor), tc.months); !got.Equal(day(tc.want)) {
			t.Errorf("%s and %d months is %s, want %s", tc.anchor, tc.months, got.Format(time.DateOnly), tc.want)
		}
	}
}

func TestPosition(t *testing.T) {
	for _, tc := range []struct {
		anchor, starts, day string
		over                int
		from, until         string
	}{
		{"2026-01-31", "2026-01-31", "2026-01-31", 0, "2026-01-31", "2026-02-28"},
		{"2026-01-31", "2026-01-31", "2026-02-27", 0, "2026-01-31", "2026-02-28"},
		{"2026-01-31", "2026-01-31", "2026-02-28", 1, "2026-02-28", "2026-03-31"},
		{"2026-01-31", "2026-02-28", "2026-03-01", 0, "2026-02-28", "2026-03-31"},
		{"2026-04-10", "2027-04-10", "2028-04-09", 11, "2028-03-10", "2028-04-10"},
	} {
		over, from, until := position(day(tc.anchor), day(tc.starts), day(tc.day))
		if over != tc.over || !from.Equal(day(tc.from)) || !until.Equal(day(tc.until)) {
			t.Errorf("%+v: got %d, %s to %s", tc, over, from.Format(time.DateOnly), until.Format(time.DateOnly))
		}
	}
}

func TestStand(t *testing.T) {
	base := facts{trialEnds: day("2026-03-31"), hasUnits: true, graceDays: 15}
	for _, tc := range []struct {
		name, today string
		change      func(*facts)
		state       string
		until       string
	}{
		{"in the trial", "2026-03-31", func(*facts) {}, trial, ""},
		{"without a plan after it", "2026-04-01", func(*facts) {}, grace, "2026-04-15"},
		{"on the last day of grace", "2026-04-15", func(*facts) {}, grace, "2026-04-15"},
		{"when grace is over", "2026-04-16", func(*facts) {}, suspended, "2026-04-15"},
		{"with nothing to pay for", "2026-12-01", func(f *facts) { f.hasUnits = false }, trial, ""},
		{"with a plan for later", "2026-04-20", func(f *facts) { f.chosen = true }, active, ""},
		{"with a plan", "2026-06-01", func(f *facts) { f.hasPlan = true }, active, ""},
		{"with an invoice that is due today", "2026-06-10", func(f *facts) { f.hasPlan, f.unpaid = true, day("2026-06-10") }, active, ""},
		{"with a late invoice", "2026-06-11", func(f *facts) { f.hasPlan, f.unpaid = true, day("2026-06-10") }, grace, "2026-06-25"},
		{"with one that is too late", "2026-06-26", func(f *facts) { f.hasPlan, f.unpaid = true, day("2026-06-10") }, suspended, "2026-06-25"},
		{"without units but with a debt", "2026-06-26", func(f *facts) { f.hasPlan, f.hasUnits, f.unpaid = true, false, day("2026-06-10") }, suspended, "2026-06-25"},
	} {
		f := base
		f.today = day(tc.today)
		tc.change(&f)
		state, until := stand(f)
		got := ""
		if !until.IsZero() {
			got = until.Format(time.DateOnly)
		}
		if state != tc.state || got != tc.until {
			t.Errorf("%s: got %s until %q, want %s until %q", tc.name, state, got, tc.state, tc.until)
		}
	}
}

func TestAmounts(t *testing.T) {
	p := price{unit: 1000, minimum: 50000}
	if p.monthly(10) != 50000 || p.monthly(50) != 50000 || p.monthly(51) != 51000 {
		t.Error("the minimum does not count as it should")
	}
	if got := (span{months: 12, ofDays: 1}).amount(51000); got != 612000 {
		t.Errorf("a year costs %d", got)
	}
	// Ten days of a month with 31, rounded down.
	if got := (span{months: 0, days: 10, ofDays: 31}).amount(10000); got != 3225 {
		t.Errorf("ten days cost %d", got)
	}
	if got := (span{months: 2, days: 10, ofDays: 31}).amount(10000); got != 23225 {
		t.Errorf("ten days and two months cost %d", got)
	}
}
