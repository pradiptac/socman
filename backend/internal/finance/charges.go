package finance

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// Tax is added to the charges that name it. The application suggests no rate.
type Tax struct {
	ID uuid.UUID `json:"id"`
	NewTax
	AccountName string `json:"account_name"`
	Status      string `json:"status"`
	Version     int32  `json:"version"`
}

type NewTax struct {
	Name string `json:"name"`
	// RateBasisPoints is in hundredths of a percent.
	RateBasisPoints int32     `json:"rate_basis_points"`
	AccountID       uuid.UUID `json:"account_id"`
	// Basis says who confirmed the rate.
	Basis string `json:"basis"`
	// Kind says whether it is added to bills, or withheld from what vendors get. It never changes.
	Kind string `json:"kind"`
}

// Kinds of tax.
const (
	taxAdded    = "added"
	taxWithheld = "withheld"
)

func (in *NewTax) check(ctx context.Context, q *dbgen.Queries, bookID uuid.UUID) error {
	in.Name, in.Basis = strings.TrimSpace(in.Name), strings.TrimSpace(in.Basis)
	var v validate.Validator
	v.Text("name", in.Name, 40)
	v.Text("basis", in.Basis, 300)
	if in.Kind == "" {
		in.Kind = taxAdded
	}
	v.OneOf("kind", in.Kind, taxAdded, taxWithheld)
	v.Check(in.Kind != taxWithheld || in.RateBasisPoints < 10000, "rate_basis_points", "Enter less than 100%.")
	v.Check(in.RateBasisPoints >= 1 && in.RateBasisPoints <= 10000, "rate_basis_points", "Enter more than 0% and at most 100%.")
	if err := v.Err(); err != nil {
		return err
	}
	return postable(ctx, q, bookID, in.AccountID, "account_id", accounting.Liability)
}

// postable checks an account that bills go to. Those that the application looks after itself would no longer
// agree with the bills and payments.
func postable(ctx context.Context, q *dbgen.Queries, bookID, id uuid.UUID, field string, types ...string) error {
	a, err := accounting.Usable(ctx, q, bookID, id, field, types...)
	if err == nil && a.Purpose != nil && slices.Contains([]string{accounting.Dues, accounting.Credit, accounting.Money, accounting.Vendors, accounting.Deposits, accounting.Payers, accounting.FixedDeposits}, *a.Purpose) {
		err = accounting.Field(field, "Choose an account from the list.")
	}
	return err
}

func (s *Service) Taxes(ctx context.Context, p *authorization.Principal, bookID uuid.UUID) (out []Tax, err error) {
	err = accounting.InBook(ctx, s.db, p, bookID, authorization.ReportView, func(q *dbgen.Queries, _ dbgen.FinanceBook) error {
		rows, err := q.ListTaxes(ctx, bookID)
		out = httpx.Convert(rows, func(t dbgen.ListTaxesRow) Tax {
			return Tax{t.ID, NewTax{t.Name, t.RateBasisPoints, t.AccountID, t.Basis, t.Kind}, t.AccountName, t.Status, t.Version}
		})
		return err
	})
	return out, err
}

func (s *Service) AddTax(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in NewTax) (id uuid.UUID, err error) {
	err = accounting.ChangeBook(ctx, s.db, p, bookID, authorization.AccountManage, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		if b.ClubID != nil { // A club sends no bills to units.
			return apperr.NotFound("book")
		}
		if err := in.check(ctx, q, b.ID); err != nil {
			return err
		}
		id, err = q.CreateTax(ctx, dbgen.CreateTaxParams{
			TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, Name: in.Name, RateBasisPoints: in.RateBasisPoints, AccountID: in.AccountID, Basis: in.Basis, Kind: in.Kind,
		})
		if err != nil {
			return explainTax(err)
		}
		return accounting.Record(ctx, q, p, b, "finance.tax.create", "tax", id, in.Name, map[string]any{"rate_basis_points": in.RateBasisPoints, "basis": in.Basis, "kind": in.Kind})
	})
	return id, err
}

func explainTax(err error) error {
	if database.Violated(err) == "taxes_one_per_name" {
		return accounting.Field("name", "Another tax has this name.")
	}
	return err
}

type TaxChange struct {
	NewTax
	Status  string `json:"status"`
	Version int32  `json:"version"`
}

// UpdateTax counts for bills that are prepared from now on.
func (s *Service) UpdateTax(ctx context.Context, p *authorization.Principal, id uuid.UUID, in TaxChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		t, err := q.GetTax(ctx, id)
		if err := accounting.Found(err, "tax"); err != nil {
			return err
		}
		b, err := accounting.Lock(ctx, q, p, t.BookID, authorization.AccountManage, "tax")
		if err != nil {
			return err
		}
		if in.Status != "active" && in.Status != "closed" {
			return accounting.Field("status", "Choose one of: active, closed.")
		}
		in.Kind = t.Kind
		if err := in.check(ctx, q, b.ID); err != nil {
			return err
		}
		if err := accounting.One(q.UpdateTax(ctx, dbgen.UpdateTaxParams{
			Name: in.Name, RateBasisPoints: in.RateBasisPoints, AccountID: in.AccountID, Basis: in.Basis, Status: in.Status, ID: id, Version: in.Version,
		})); err != nil {
			return explainTax(err)
		}
		return accounting.Record(ctx, q, p, b, "finance.tax.update", "tax", id, in.Name, map[string]any{
			"rate_basis_points": in.RateBasisPoints, "basis": in.Basis, "status": in.Status,
		})
	})
}

// Ways to work out a charge.
const (
	perUnit    = "per_unit"
	perSqMetre = "per_sq_m"
	perSqFoot  = "per_sq_ft"
	byUnit     = "by_unit"
	byMeter    = "by_meter"
	// For each parking place that the register gives to the home.
	perParking = "per_parking"
)

// NewCharge is what units pay every month from FirstMonth on.
type NewCharge struct {
	Name      string    `json:"name"`
	AccountID uuid.UUID `json:"account_id"`
	Method    string    `json:"method"`
	// AmountMinor is for one unit, square metre, square foot or parking place. Method by_unit has an amount for each unit.
	AmountMinor *int64       `json:"amount_minor"`
	Units       []UnitAmount `json:"units"`
	// MeterID is what method by_meter counts, and the amount is then the price of one of its units.
	MeterID *uuid.UUID `json:"meter_id"`
	// Steps are for method by_meter: other prices for what one bill counts above an amount. AmountMinor is the price up to the first.
	Steps []PriceStep `json:"steps"`
	// UnitTypes are the kinds of units that pay it. Null means all.
	UnitTypes []string `json:"unit_types"`
	// BuildingIDs are where they stand, and Occupancy is how they are used on the day of the bill. Null means all.
	BuildingIDs []uuid.UUID `json:"building_ids"`
	Occupancy   []string    `json:"occupancy"`
	TaxIDs      []uuid.UUID `json:"tax_ids"`
	// Months are given by their first day. The last one is included.
	FirstMonth pgtype.Date `json:"first_month"`
	LastMonth  pgtype.Date `json:"last_month"`
}

// PriceStep is the price of what lies above an amount, up to the next step.
type PriceStep struct {
	// AboveMilli is in thousandths of what the meter counts in, like its readings.
	AboveMilli int64 `json:"above_milli"`
	PriceMinor int64 `json:"price_minor"`
}

type UnitAmount struct {
	UnitID      uuid.UUID `json:"unit_id"`
	UnitCode    string    `json:"unit_code,omitempty"`
	AmountMinor int64     `json:"amount_minor"`
}

type Charge struct {
	ID uuid.UUID `json:"id"`
	NewCharge
	AccountName string `json:"account_name"`
	// Meter and Measure are the names of what a meter counts, such as Water and kL.
	Meter   *string `json:"meter"`
	Measure *string `json:"measure"`
	Version int32   `json:"version"`
}

func (s *Service) Charges(ctx context.Context, p *authorization.Principal, bookID uuid.UUID) (out []Charge, err error) {
	err = accounting.InBook(ctx, s.db, p, bookID, authorization.ReportView, func(q *dbgen.Queries, _ dbgen.FinanceBook) error {
		out, err = charges(ctx, q, bookID)
		return err
	})
	return out, err
}

func charges(ctx context.Context, q *dbgen.Queries, bookID uuid.UUID) ([]Charge, error) {
	rows, err := q.ListCharges(ctx, bookID)
	if err != nil {
		return nil, err
	}
	out := make([]Charge, len(rows))
	for i, r := range rows {
		c := r.FinanceCharge
		out[i] = Charge{ID: c.ID, AccountName: r.AccountName, Meter: r.MeterName, Measure: r.MeterMeasure, Version: c.Version, NewCharge: NewCharge{
			Name: c.Name, AccountID: c.AccountID, Method: c.Method, AmountMinor: c.AmountMinor, UnitTypes: c.UnitTypes, TaxIDs: r.TaxIds, Occupancy: c.Occupancy,
			FirstMonth: c.FirstMonth, LastMonth: c.LastMonth, MeterID: c.MeterID,
		}}
		if len(r.BuildingIds) > 0 {
			out[i].BuildingIDs = r.BuildingIds
		}
		if err := json.Unmarshal(r.Units, &out[i].Units); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(r.Steps, &out[i].Steps); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func firstDay(v *validate.Validator, field string, d pgtype.Date) {
	v.Date(field, d)
	v.Check(!d.Valid || d.Time.Day() == 1, field, "Choose a month.")
}

func (in *NewCharge) check(ctx context.Context, q *dbgen.Queries, bookID uuid.UUID) error {
	in.Name = strings.TrimSpace(in.Name)
	var v validate.Validator
	v.Text("name", in.Name, 80)
	v.OneOf("method", in.Method, perUnit, perSqMetre, perSqFoot, byUnit, byMeter, perParking)
	if in.Method != byMeter {
		in.MeterID, in.Steps = nil, nil
	}
	v.Check(in.Method != byMeter || in.MeterID != nil, "meter_id", "Choose what is counted.")
	v.Check(len(in.Steps) <= 10, "steps", "Enter at most 10 steps.")
	for i, step := range in.Steps {
		name := fmt.Sprintf("steps.%d", i)
		v.Check(step.AboveMilli > 0 && step.AboveMilli <= maxReading, name+".above_milli", "Enter more than zero.")
		v.Check(i == 0 || step.AboveMilli > in.Steps[i-1].AboveMilli, name+".above_milli", "Each step starts above the one before.")
		v.Check(step.PriceMinor > 0 && step.PriceMinor <= accounting.MaxAmount, name+".price_minor", "Enter more than zero.")
	}
	firstDay(&v, "first_month", in.FirstMonth)
	if in.LastMonth.Valid {
		firstDay(&v, "last_month", in.LastMonth)
		v.Check(!in.LastMonth.Time.Before(in.FirstMonth.Time), "last_month", "Choose a month that is not before the first.")
	}
	if len(in.UnitTypes) == 0 {
		in.UnitTypes = nil
	}
	for _, t := range in.UnitTypes {
		v.OneOf("unit_types", t, "apartment", "house", "shop", "office", "other")
	}
	if in.Occupancy = distinct(in.Occupancy); len(in.Occupancy) == 0 {
		in.Occupancy = nil
	}
	for _, o := range in.Occupancy {
		v.OneOf("occupancy", o, "owner_occupied", "rented", "commercial", "vacant")
	}
	if in.BuildingIDs = distinct(in.BuildingIDs); len(in.BuildingIDs) == 0 {
		in.BuildingIDs = nil
	}
	if in.Method == byUnit {
		in.AmountMinor, in.UnitTypes, in.BuildingIDs, in.Occupancy = nil, nil, nil, nil
		v.Check(len(in.Units) > 0 && len(in.Units) <= 5000, "units", "Enter an amount for at least one unit.")
		seen := map[uuid.UUID]bool{}
		for _, u := range in.Units {
			v.Check(u.AmountMinor > 0 && u.AmountMinor <= accounting.MaxAmount, "units", "Enter amounts above zero.")
			v.Check(!seen[u.UnitID], "units", "Enter each unit only once.")
			seen[u.UnitID] = true
		}
	} else {
		in.Units = nil
		v.Check(in.AmountMinor != nil && *in.AmountMinor > 0 && *in.AmountMinor <= accounting.MaxAmount, "amount_minor", "Enter more than zero.")
	}
	if err := v.Err(); err != nil {
		return err
	}
	if in.MeterID != nil {
		m, err := q.GetMeter(ctx, *in.MeterID)
		if database.IsNoRows(err) || err == nil && m.BookID != bookID {
			return accounting.Field("meter_id", "Choose what is counted.")
		}
		if err != nil {
			return err
		}
	}
	return postable(ctx, q, bookID, in.AccountID, "account_id", accounting.Income, accounting.Equity, accounting.Liability)
}

// detail replaces the amounts of units, the steps, the buildings and the taxes of a charge.
func (in *NewCharge) detail(ctx context.Context, q *dbgen.Queries, id uuid.UUID) error {
	if err := q.ClearChargeUnits(ctx, id); err != nil {
		return err
	}
	if err := q.ClearChargeTaxes(ctx, id); err != nil {
		return err
	}
	if err := q.ClearChargeBuildings(ctx, id); err != nil {
		return err
	}
	if err := q.ClearChargeSteps(ctx, id); err != nil {
		return err
	}
	if len(in.Steps) > 0 {
		raw, err := json.Marshal(in.Steps)
		if err != nil {
			return err
		}
		if err := q.AddChargeSteps(ctx, dbgen.AddChargeStepsParams{Steps: raw, ChargeID: id}); err != nil {
			return err
		}
	}
	if len(in.BuildingIDs) > 0 {
		if n, err := q.AddChargeBuildings(ctx, dbgen.AddChargeBuildingsParams{ChargeID: id, BuildingIds: in.BuildingIDs}); err != nil {
			return err
		} else if int(n) != len(in.BuildingIDs) {
			return accounting.Field("building_ids", "Choose buildings of this society.")
		}
	}
	if len(in.Units) > 0 {
		raw, err := json.Marshal(in.Units)
		if err != nil {
			return err
		}
		if n, err := q.AddChargeUnits(ctx, dbgen.AddChargeUnitsParams{Units: raw, ChargeID: id}); err != nil {
			return err
		} else if int(n) != len(in.Units) {
			return accounting.Field("units", "Choose units of this society.")
		}
	}
	different := map[uuid.UUID]bool{}
	for _, t := range in.TaxIDs {
		different[t] = true
	}
	if len(different) == 0 {
		return nil
	}
	n, err := q.AddChargeTaxes(ctx, dbgen.AddChargeTaxesParams{ChargeID: id, TaxIds: in.TaxIDs})
	if err == nil && int(n) != len(different) {
		err = accounting.Field("tax_ids", "Choose taxes from the list.")
	}
	return err
}

func (in *NewCharge) create(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook) (uuid.UUID, error) {
	id, err := q.CreateCharge(ctx, dbgen.CreateChargeParams{
		TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, Name: in.Name, AccountID: in.AccountID, Method: in.Method,
		AmountMinor: in.AmountMinor, UnitTypes: in.UnitTypes, Occupancy: in.Occupancy, FirstMonth: in.FirstMonth, LastMonth: in.LastMonth, MeterID: in.MeterID,
	})
	if err != nil {
		return id, err
	}
	return id, in.detail(ctx, q, id)
}

func (in *NewCharge) summary() map[string]any {
	return map[string]any{
		"method": in.Method, "amount_minor": in.AmountMinor, "units": len(in.Units), "first_month": in.FirstMonth, "last_month": in.LastMonth,
		"buildings": len(in.BuildingIDs), "occupancy": in.Occupancy, "steps": in.Steps,
	}
}

func (s *Service) AddCharge(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in NewCharge, key string) (id uuid.UUID, err error) {
	err = accounting.ChangeBook(ctx, s.db, p, bookID, authorization.AccountManage, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		if b.ClubID != nil { // A club sends no bills to units.
			return apperr.NotFound("book")
		}
		id, err = accounting.Once(ctx, q, p, "finance.charge.create", key, in, func() (uuid.UUID, error) {
			if err := in.check(ctx, q, b.ID); err != nil {
				return uuid.Nil, err
			}
			id, err := in.create(ctx, q, b)
			if err != nil {
				return id, err
			}
			return id, accounting.Record(ctx, q, p, b, "finance.charge.create", "charge", id, in.Name, in.summary())
		})
		return err
	})
	return id, err
}

func (s *Service) withCharge(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, dbgen.FinanceBook, dbgen.FinanceCharge, pgtype.Date) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		c, err := q.GetCharge(ctx, id)
		if err := accounting.Found(err, "charge"); err != nil {
			return err
		}
		b, err := accounting.Lock(ctx, q, p, c.BookID, authorization.AccountManage, "charge")
		if err != nil {
			return err
		}
		if c, err = q.GetCharge(ctx, id); err != nil {
			return err
		}
		billed, err := q.ChargeBilledUntil(ctx, &id)
		if err != nil {
			return err
		}
		return fn(q, b, c, billed)
	})
}

type ChargeChange struct {
	NewCharge
	Version int32 `json:"version"`
}

// ChangeCharge changes a charge from a month on. What was billed before keeps the old one, which then ends,
// and a new one takes its place. A charge that no bill has used is simply corrected.
func (s *Service) ChangeCharge(ctx context.Context, p *authorization.Principal, id uuid.UUID, in ChargeChange) (out authorization.Created, err error) {
	err = s.withCharge(ctx, p, id, func(q *dbgen.Queries, b dbgen.FinanceBook, c dbgen.FinanceCharge, billed pgtype.Date) error {
		if err := in.check(ctx, q, b.ID); err != nil {
			return err
		}
		out.ID = id
		if in.FirstMonth.Time.Before(c.FirstMonth.Time) {
			return accounting.Field("first_month", "This charge starts later. Choose its first month or a later one.")
		}
		if billed.Valid && !in.FirstMonth.Time.After(billed.Time) {
			return accounting.Field("first_month", "Bills up to "+billed.Time.Format("January 2006")+" use this charge. Choose a later month.")
		}
		if in.FirstMonth.Time.Equal(c.FirstMonth.Time) {
			if err := accounting.One(q.UpdateCharge(ctx, dbgen.UpdateChargeParams{
				Name: in.Name, AccountID: in.AccountID, Method: in.Method, AmountMinor: in.AmountMinor, UnitTypes: in.UnitTypes, Occupancy: in.Occupancy, LastMonth: in.LastMonth, MeterID: in.MeterID, ID: id, Version: in.Version,
			})); err != nil {
				return err
			}
			if err := in.detail(ctx, q, id); err != nil {
				return err
			}
		} else {
			if c.LastMonth.Valid && !in.FirstMonth.Time.After(c.LastMonth.Time) || !c.LastMonth.Valid {
				before := accounting.Day(in.FirstMonth.Time.AddDate(0, -1, 0))
				if err := accounting.One(q.EndCharge(ctx, dbgen.EndChargeParams{LastMonth: before, ID: id, Version: in.Version})); err != nil {
					return err
				}
			}
			if out.ID, err = in.create(ctx, q, b); err != nil {
				return err
			}
		}
		return accounting.Record(ctx, q, p, b, "finance.charge.change", "charge", out.ID, in.Name, in.summary())
	})
	return out, err
}

type ChargeEnd struct {
	LastMonth pgtype.Date `json:"last_month"`
	Version   int32       `json:"version"`
}

func (s *Service) EndCharge(ctx context.Context, p *authorization.Principal, id uuid.UUID, in ChargeEnd) error {
	return s.withCharge(ctx, p, id, func(q *dbgen.Queries, b dbgen.FinanceBook, c dbgen.FinanceCharge, billed pgtype.Date) error {
		var v validate.Validator
		firstDay(&v, "last_month", in.LastMonth)
		v.Check(!in.LastMonth.Time.Before(c.FirstMonth.Time), "last_month", "Choose a month that is not before the first.")
		v.Check(!billed.Valid || !in.LastMonth.Time.Before(billed.Time), "last_month", "Bills up to "+billed.Time.Format("January 2006")+" use this charge.")
		if err := v.Err(); err != nil {
			return err
		}
		if err := accounting.One(q.EndCharge(ctx, dbgen.EndChargeParams{LastMonth: in.LastMonth, ID: id, Version: in.Version})); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.charge.end", "charge", id, c.Name, map[string]any{"last_month": in.LastMonth})
	})
}

// distinct sorts a list and leaves each entry in it once.
func distinct[T uuid.UUID | string](list []T) []T {
	slices.SortFunc(list, func(a, b T) int { return strings.Compare(fmt.Sprint(a), fmt.Sprint(b)) })
	return slices.Compact(list)
}

// concerns tells whether a home pays the charge at all.
func (in *NewCharge) concerns(u dbgen.ListUnitsToBillRow) bool {
	return (in.UnitTypes == nil || slices.Contains(in.UnitTypes, u.UnitType)) &&
		(in.BuildingIDs == nil || slices.Contains(in.BuildingIDs, u.BuildingID)) &&
		(in.Occupancy == nil || slices.Contains(in.Occupancy, u.Occupancy))
}

// counts tells whether the charge is due in a month.
func (in *NewCharge) counts(month time.Time) bool {
	return !month.Before(in.FirstMonth.Time) && (!in.LastMonth.Valid || !month.After(in.LastMonth.Time))
}

var errMovedOn = apperr.Conflict("INVALID_TRANSITION", "These bills have moved on. Reload them to see where they stand.")
