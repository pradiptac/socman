package finance

import (
	"fmt"
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/dbgen"
)

// Kinds of line on a bill.
const (
	lineCharge  = "charge"
	lineTax     = "tax"
	lineLateFee = "late_fee"
	lineExtra   = "extra"
	lineBooking = "booking"
)

type invoiceLine struct {
	Position    int        `json:"position"`
	Kind        string     `json:"kind"`
	ChargeID    *uuid.UUID `json:"charge_id"`
	AccountID   uuid.UUID  `json:"account_id"`
	Description string     `json:"description"`
	AmountMinor int64      `json:"amount_minor"`
	// ReadingID is the last reading of the meter that the line counts.
	ReadingID *uuid.UUID `json:"reading_id"`
	TaxID     *uuid.UUID `json:"tax_id"`
	// BookingID is the booking of a shared place that the line is for.
	BookingID *uuid.UUID `json:"booking_id"`
}

// Kinds of problem found while preparing bills.
const (
	noArea   = "no_area"
	noOwner  = "no_owner"
	noCharge = "nothing_to_pay"
	tooMuch  = "too_much"
	// Nobody read the meter since the last bill.
	noReading = "no_reading"
)

// Problem is something about a unit that someone should look at before the bills go out.
type Problem struct {
	UnitID   uuid.UUID `json:"unit_id"`
	UnitCode string    `json:"unit_code"`
	Kind     string    `json:"kind"`
	// Charge names what could not be worked out.
	Charge string `json:"charge,omitempty"`
}

// share returns amount × times ÷ by, rounded to the nearest unit of money, half of one upwards. It reports
// false for a result beyond what an amount may be.
func share(amount, times, by int64) (int64, bool) {
	n := new(big.Int).Mul(big.NewInt(amount), big.NewInt(times))
	n.Add(n.Lsh(n, 1), big.NewInt(by)) // 2n + by
	n.Div(n, new(big.Int).Lsh(big.NewInt(by), 1))
	return n.Int64(), n.IsInt64() && n.Int64() <= accounting.MaxAmount
}

// squareFeet turns an area into whole square feet. The register keeps square metres to two places, so an area
// that was measured in square feet comes back exactly.
func squareFeet(hundredthsOfSqMetre int64) int64 {
	feet, _ := share(hundredthsOfSqMetre, 1_000_000, 9_290_304)
	return feet
}

// percent writes hundredths of a percent, such as 9% or 2.5%.
func percent(basisPoints int64) string {
	return strconv.FormatFloat(float64(basisPoints)/100, 'f', -1, 64) + "%"
}

// thousandths writes what a meter shows, such as 120.5.
func thousandths(n int64) string {
	return strings.TrimSuffix(strings.TrimRight(accounting.Decimal(n, 3), "0"), ".")
}

// taxes of the charges, by ID.
type taxes map[uuid.UUID]dbgen.ListTaxesRow

// usage is what a meter counted since the last bill, in thousandths.
type usage struct {
	from, until, used int64
	// oneMeter is false after a change of the meter, when the difference of the readings says nothing.
	oneMeter bool
	last     uuid.UUID
}

// meters has the use of units by the kind of meter.
type meters map[uuid.UUID]map[uuid.UUID]usage

// bill works out what a unit pays for a month. Every line is rounded for itself, and the total is their sum,
// so the same rules always give the same bill.
func bill(u dbgen.ListUnitsToBillRow, due []Charge, rates taxes, counted meters) (lines []invoiceLine, problems []Problem) {
	problem := func(kind, charge string) {
		problems = append(problems, Problem{u.ID, u.Code, kind, charge})
	}
	taxed := map[uuid.UUID]int64{}
	var order []uuid.UUID
	for _, c := range due {
		if len(c.UnitTypes) > 0 && !slices.Contains(c.UnitTypes, u.UnitType) {
			continue
		}
		amount, ok, text := int64(0), true, c.Name
		var reading *uuid.UUID
		switch c.Method {
		case perUnit:
			amount = *c.AmountMinor
		case byUnit:
			i := slices.IndexFunc(c.Units, func(a UnitAmount) bool { return a.UnitID == u.ID })
			if i < 0 {
				continue
			}
			amount = c.Units[i].AmountMinor
		case byMeter:
			use, known := counted[*c.MeterID][u.ID]
			if !known {
				problem(noReading, c.Name)
				continue
			}
			amount, ok = share(*c.AmountMinor, use.used, 1000)
			reading, text = &use.last, fmt.Sprintf("%s (%s %s)", c.Name, thousandths(use.used), *c.Measure)
			if use.oneMeter {
				text = fmt.Sprintf("%s (%s to %s, %s %s)", c.Name, thousandths(use.from), thousandths(use.until), thousandths(use.used), *c.Measure)
			}
		default:
			if u.AreaSqM == nil {
				problem(noArea, c.Name)
				continue
			}
			area := int64(math.Round(*u.AreaSqM * 100))
			if c.Method == perSqFoot {
				feet := squareFeet(area)
				amount, ok = share(*c.AmountMinor, feet, 1)
				text = fmt.Sprintf("%s (%d sq ft)", c.Name, feet)
			} else {
				amount, ok = share(*c.AmountMinor, area, 100)
				text = fmt.Sprintf("%s (%s sq m)", c.Name, strings.TrimSuffix(strconv.FormatFloat(*u.AreaSqM, 'f', 2, 64), ".00"))
			}
		}
		if !ok {
			problem(tooMuch, c.Name)
			continue
		}
		if amount == 0 {
			continue
		}
		lines = append(lines, invoiceLine{Kind: lineCharge, ChargeID: &c.ID, AccountID: c.AccountID, Description: text, AmountMinor: amount, ReadingID: reading})
		for _, t := range c.TaxIDs {
			if _, known := taxed[t]; !known {
				order = append(order, t)
			}
			taxed[t] += amount
		}
	}
	for _, id := range order {
		t := rates[id]
		if t.Status != "active" {
			continue
		}
		amount, ok := share(taxed[id], int64(t.RateBasisPoints), 10_000)
		if !ok {
			problem(tooMuch, t.Name)
			continue
		}
		if amount > 0 {
			lines = append(lines, invoiceLine{Kind: lineTax, AccountID: t.AccountID, Description: t.Name + " " + percent(int64(t.RateBasisPoints)), AmountMinor: amount, TaxID: &t.ID})
		}
	}
	return lines, problems
}

// lateFee is what the rules of the book add for a month in which something is overdue. The overdue amount
// holds no earlier late fees, so none is charged on another.
func lateFee(b dbgen.FinanceBook, overdue int64) int64 {
	if overdue <= 0 {
		return 0
	}
	switch b.LateFeeKind {
	case accounting.FixedLateFee:
		return b.LateFeeValue
	case accounting.PercentLateFee:
		fee, _ := share(overdue, b.LateFeeValue, 10_000)
		return fee
	}
	return 0
}
