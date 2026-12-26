package finance

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/dbgen"
)

func TestShareRoundsHalfUp(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		amount, times, by, want int64
	}{
		{1000, 1800, 10_000, 180},
		{25, 1000, 10_000, 3}, // 2.5
		{24, 1000, 10_000, 2}, // 2.4
		{35, 1000, 10_000, 4}, // 3.5
		{1, 1, 10_000, 0},     // Far below one.
		{333, 1234, 1, 410_922},
		{accounting.MaxAmount, 10_000, 10_000, accounting.MaxAmount},
	} {
		if got, ok := share(tc.amount, tc.times, tc.by); got != tc.want || !ok {
			t.Errorf("%d × %d ÷ %d = %d (%v), want %d", tc.amount, tc.times, tc.by, got, ok, tc.want)
		}
	}
	if _, ok := share(accounting.MaxAmount, 2, 1); ok {
		t.Error("an amount above the limit was accepted")
	}
	if _, ok := share(math.MaxInt64, math.MaxInt64, 1); ok {
		t.Error("an amount beyond 64 bits was accepted")
	}
}

// Every whole number of square feet survives being kept as square metres with two places.
func TestSquareFeetComeBack(t *testing.T) {
	t.Parallel()
	for feet := int64(1); feet <= 50_000; feet++ {
		if got := squareFeet(int64(math.Round(float64(feet) * 0.09290304 * 100))); got != feet {
			t.Fatalf("%d sq ft came back as %d", feet, got)
		}
	}
}

func TestPercent(t *testing.T) {
	t.Parallel()
	for in, want := range map[int64]string{1800: "18%", 250: "2.5%", 5: "0.05%", 10_000: "100%"} {
		if got := percent(in); got != want {
			t.Errorf("%d is %s, want %s", in, got, want)
		}
	}
}

func TestBill(t *testing.T) {
	t.Parallel()
	gst, off := uuid.New(), uuid.New()
	rates := taxes{gst: {ID: gst, Name: "GST", RateBasisPoints: 1800, Status: "active"}, off: {ID: off, Name: "Old", RateBasisPoints: 500, Status: "closed"}}
	month := func(m time.Month) pgtype.Date { return accounting.Day(time.Date(2026, m, 1, 0, 0, 0, 0, time.UTC)) }
	charge := func(name, method string, amount int64, taxes ...uuid.UUID) Charge {
		return Charge{ID: uuid.New(), NewCharge: NewCharge{Name: name, Method: method, AmountMinor: &amount, TaxIDs: taxes, FirstMonth: month(1)}}
	}
	area := 92.9 // 1,000 sq ft
	flat, shed := dbgen.ListUnitsToBillRow{ID: uuid.New(), Code: "A-1", UnitType: "apartment", AreaSqM: &area}, dbgen.ListUnitsToBillRow{ID: uuid.New(), Code: "S-1", UnitType: "other"}
	shops := charge("Shops", perUnit, 5)
	shops.UnitTypes = []string{"shop"}
	parking := Charge{ID: uuid.New(), NewCharge: NewCharge{Name: "Parking", Method: byUnit, Units: []UnitAmount{{UnitID: shed.ID, AmountMinor: 700}}}}
	all := []Charge{charge("By foot", perSqFoot, 325, gst), charge("By metre", perSqMetre, 101), charge("Same", perUnit, 1003, gst, off), shops, parking}

	for _, tc := range []struct {
		unit  dbgen.ListUnitsToBillRow
		lines string
		wrong string
	}{
		// Tax is on the sum of what it applies to, not on each charge: 18% of 3,260.03 is 586.8054.
		{flat, "charge By foot (1000 sq ft) 325000|charge By metre (92.90 sq m) 9383|charge Same 1003|tax GST 18% 58681|", "[]"},
		{shed, "charge Same 1003|charge Parking 700|tax GST 18% 181|", "[no_area By foot no_area By metre]"},
	} {
		for range 3 {
			lines, problems := bill(tc.unit, all, rates, nil)
			got, wrong := "", []string{}
			for _, l := range lines {
				got += fmt.Sprintf("%s %s %d|", l.Kind, l.Description, l.AmountMinor)
			}
			for _, p := range problems {
				wrong = append(wrong, p.Kind+" "+p.Charge)
			}
			if got != tc.lines || fmt.Sprint(wrong) != tc.wrong {
				t.Errorf("%s pays %s with %v", tc.unit.Code, got, wrong)
			}
		}
	}
}

func TestChargeCounts(t *testing.T) {
	t.Parallel()
	day := func(m time.Month) time.Time { return time.Date(2026, m, 1, 0, 0, 0, 0, time.UTC) }
	c := NewCharge{FirstMonth: accounting.Day(day(3)), LastMonth: accounting.Day(day(5))}
	for m, want := range map[time.Month]bool{2: false, 3: true, 4: true, 5: true, 6: false} {
		if c.counts(day(m)) != want {
			t.Errorf("month %d: %v", m, !want)
		}
	}
	c.LastMonth = pgtype.Date{}
	if !c.counts(day(12)) {
		t.Error("a charge without an end stopped")
	}
}

func TestLateFee(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		kind                 string
		value, overdue, want int64
	}{
		{accounting.NoLateFee, 0, 5000, 0},
		{accounting.FixedLateFee, 10_000, 1, 10_000},
		{accounting.FixedLateFee, 10_000, 0, 0},
		{accounting.PercentLateFee, 150, 10_050, 151}, // 150.75
		{accounting.PercentLateFee, 150, -5, 0},
	} {
		if got := lateFee(dbgen.FinanceBook{LateFeeKind: tc.kind, LateFeeValue: tc.value}, tc.overdue); got != tc.want {
			t.Errorf("%s of %d on %d is %d, want %d", tc.kind, tc.value, tc.overdue, got, tc.want)
		}
	}
}
