package subscription

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
)

// account is the subscription of one customer while it is worked on. It is locked, and so is whoever pays.
type account struct {
	dbgen.PlatformSubscription
	of       dbgen.GetSubscriptionOfRow
	settings dbgen.PlatformBillingSetting
	today    time.Time
	// by is the person who does it, or nil for the daily work.
	by *uuid.UUID
}

// payer is who gets the invoices.
func (a *account) payer() uuid.UUID {
	if a.of.ResellerID != nil {
		return *a.of.ResellerID
	}
	return a.TenantID
}

func todayIn(timezone string) (time.Time, error) {
	loc, err := time.LoadLocation(timezone)
	return date(time.Now().In(loc)).Time, err
}

// open locks whoever pays before the subscription, everywhere in the same order.
func open(ctx context.Context, q *dbgen.Queries, tenantID uuid.UUID, by *uuid.UUID) (*account, error) {
	a := &account{by: by}
	var err error
	if a.of, err = q.GetSubscriptionOf(ctx, tenantID); err != nil {
		if database.IsNoRows(err) {
			err = apperr.NotFound("customer account")
		}
		return nil, err
	}
	a.TenantID = tenantID
	if err := q.LockPayer(ctx, a.payer()); err != nil {
		return nil, err
	}
	if a.PlatformSubscription, err = q.LockSubscription(ctx, tenantID); err != nil {
		return nil, err
	}
	if a.settings, err = q.GetBillingSettings(ctx); err != nil {
		return nil, err
	}
	a.today, err = todayIn(a.of.Timezone)
	return a, err
}

func (a *account) save(ctx context.Context, q *dbgen.Queries) error {
	return q.SaveSubscription(ctx, dbgen.SaveSubscriptionParams{
		Status: a.Status, TrialEndsOn: a.TrialEndsOn, PlanID: a.PlanID, Term: a.Term, PriceID: a.PriceID, AnchorOn: a.AnchorOn,
		PeriodStartsOn: a.PeriodStartsOn, PeriodEndsOn: a.PeriodEndsOn, MonthsChecked: a.MonthsChecked, NextPlanID: a.NextPlanID,
		NextTerm: a.NextTerm, GraceEndsOn: a.GraceEndsOn, SuspendedOn: a.SuspendedOn, CheckedOn: a.CheckedOn, Version: a.Version, TenantID: a.TenantID,
	})
}

func (a *account) record(ctx context.Context, q *dbgen.Queries, action string, meta map[string]any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: &a.TenantID, ActorID: a.by, Action: action, ResourceType: "tenant", ResourceID: &a.TenantID, Outcome: audit.Success, Metadata: meta,
	})
}

// catchUp brings the account to where it has to be today: it starts what has come, asks for what was added, and
// works out whether everything works. It can run any number of times a day, and after days without a worker.
func (a *account) catchUp(ctx context.Context, q *dbgen.Queries) error {
	if err := q.CountUsage(ctx, dbgen.CountUsageParams{TenantID: a.TenantID, Day: date(a.today)}); err != nil {
		return err
	}
	if a.Status == included {
		return nil
	}
	before := a.Status
	units, err := q.HasUnits(ctx, a.TenantID)
	if err != nil {
		return err
	}
	if a.PlanID == nil && !units && a.today.After(a.TrialEndsOn.Time) {
		// The days of grace count from when there is something to pay for.
		a.TrialEndsOn = date(a.today)
	}
	state, _, err := a.standing(ctx, q)
	if err != nil {
		return err
	}
	// Nobody pays for months in which they could only read. The next period starts when that is over.
	if state != suspended {
		if err := a.advance(ctx, q, before == suspended); err != nil {
			return err
		}
	}
	state, until, err := a.standing(ctx, q)
	if err != nil {
		return err
	}
	a.Status, a.GraceEndsOn = state, pgtype.Date{}
	if !until.IsZero() {
		a.GraceEndsOn = date(until)
	}
	switch {
	case state != suspended:
		a.SuspendedOn = pgtype.Date{}
	case !a.SuspendedOn.Valid:
		a.SuspendedOn = date(a.today)
	}
	if err := a.save(ctx, q); err != nil {
		return err
	}
	if before != state {
		if err := a.record(ctx, q, "subscription.status", map[string]any{"from": before, "to": state}); err != nil {
			return err
		}
		if before == suspended {
			if err := q.ReleaseEvents(ctx, &a.TenantID); err != nil {
				return err
			}
		}
	}
	return a.tell(ctx, q, before)
}

func (a *account) standing(ctx context.Context, q *dbgen.Queries) (string, time.Time, error) {
	units, err := q.HasUnits(ctx, a.TenantID)
	if err != nil {
		return "", time.Time{}, err
	}
	unpaid, err := q.OldestUnpaid(ctx, a.TenantID)
	if err != nil {
		return "", time.Time{}, err
	}
	state, until := stand(facts{
		today: a.today, trialEnds: a.TrialEndsOn.Time, hasPlan: a.PlanID != nil, chosen: a.NextPlanID != nil,
		hasUnits: units, unpaid: unpaid.Time, graceDays: int(a.settings.GraceDays),
	})
	return state, until, nil
}

// advance starts the first period after the trial, and each one after that.
func (a *account) advance(ctx context.Context, q *dbgen.Queries, wasSuspended bool) error {
	for {
		starts := a.today
		switch {
		case a.PlanID == nil:
			if a.NextPlanID == nil || !a.today.After(a.TrialEndsOn.Time) {
				return nil
			}
			a.AnchorOn = date(starts)
		case !a.today.After(a.PeriodEndsOn.Time):
			return a.askForAdded(ctx, q)
		case wasSuspended:
			a.AnchorOn = date(starts)
		default:
			starts = a.PeriodEndsOn.Time.AddDate(0, 0, 1)
		}
		if err := a.begin(ctx, q, starts); err != nil {
			return err
		}
	}
}

// begin starts a period with the plan that was chosen for it, at the prices of the day, and sends its invoice.
func (a *account) begin(ctx context.Context, q *dbgen.Queries, starts time.Time) error {
	if a.NextPlanID != nil {
		a.PlanID, a.Term = a.NextPlanID, a.NextTerm
		a.PriceID = nil
	}
	now, err := q.GetCurrentPrice(ctx, dbgen.GetCurrentPriceParams{PlanID: *a.PlanID, Currency: a.of.DefaultCurrency, Term: *a.Term})
	if err != nil {
		return err
	}
	a.PriceID, a.NextPlanID, a.NextTerm = &now.ID, nil, nil
	ends := afterMonths(a.AnchorOn.Time, monthsApart(a.AnchorOn.Time, starts)+monthsOf(*a.Term))
	a.PeriodStartsOn, a.PeriodEndsOn, a.MonthsChecked = date(starts), date(ends.AddDate(0, 0, -1)), 0
	plan, err := a.useParts(ctx, q, false)
	if err != nil {
		return err
	}
	if err := a.record(ctx, q, "subscription.period", map[string]any{"plan": plan, "term": *a.Term, "from": starts.Format(time.DateOnly), "until": a.PeriodEndsOn.Time.Format(time.DateOnly)}); err != nil {
		return err
	}
	return a.charge(ctx, q, "period", span{from: starts, until: a.PeriodEndsOn.Time, months: monthsOf(*a.Term), ofDays: 1}, nil)
}

// useParts gives the account what its plan includes. What it no longer includes can still be read, unless
// the account only gains.
func (a *account) useParts(ctx context.Context, q *dbgen.Queries, onlyMore bool) (plan string, err error) {
	name, modules, err := findPlan(ctx, q, *a.PlanID)
	if err != nil {
		return "", err
	}
	if err := q.GiveParts(ctx, dbgen.GivePartsParams{TenantID: a.TenantID, Modules: modules}); err != nil {
		return "", err
	}
	if !onlyMore {
		if err := q.CloseParts(ctx, dbgen.ClosePartsParams{TenantID: a.TenantID, Modules: modules}); err != nil {
			return "", err
		}
		if err := q.DropParts(ctx, dbgen.DropPartsParams{TenantID: a.TenantID, Modules: modules}); err != nil {
			return "", err
		}
	}
	return name, q.ReleaseEvents(ctx, &a.TenantID)
}

// askForAdded sends an invoice in the middle of a year for units that were added, from the month that begins.
// In a monthly period they count from the next one.
func (a *account) askForAdded(ctx context.Context, q *dbgen.Queries) error {
	over, monthStarts, _ := position(a.AnchorOn.Time, a.PeriodStartsOn.Time, a.today)
	if over <= int(a.MonthsChecked) {
		return nil
	}
	a.MonthsChecked = int16(over) //nolint:gosec // At most eleven.
	return a.charge(ctx, q, "added_units", span{from: monthStarts, until: a.PeriodEndsOn.Time, months: monthsOf(*a.Term) - over, ofDays: 1}, nil)
}

// choose sets the plan. More starts at once and is charged for the days that are left. Anything else starts
// with the next period, or after the trial.
func (a *account) choose(ctx context.Context, q *dbgen.Queries, planID uuid.UUID, term string) error {
	if _, err := q.GetCurrentPrice(ctx, dbgen.GetCurrentPriceParams{PlanID: planID, Currency: a.of.DefaultCurrency, Term: term}); err != nil {
		if database.IsNoRows(err) {
			return apperr.Conflict("NO_PRICE", "This plan has no price in "+a.of.DefaultCurrency+" yet.")
		}
		return err
	}
	when, err := a.starts(ctx, q, planID, term)
	if err != nil {
		return err
	}
	a.Version++
	switch {
	case a.PlanID != nil && *a.PlanID == planID && *a.Term == term:
		a.NextPlanID, a.NextTerm = nil, nil
	case when == startsNow && a.PlanID != nil:
		if a.Status != active {
			return apperr.Conflict("PAY_FIRST", "An invoice is late. A larger plan is possible once it is paid.")
		}
		return a.enlarge(ctx, q, planID)
	default:
		a.NextPlanID, a.NextTerm = &planID, &term
	}
	return nil
}

func (a *account) enlarge(ctx context.Context, q *dbgen.Queries, planID uuid.UUID) error {
	now, err := q.GetCurrentPrice(ctx, dbgen.GetCurrentPriceParams{PlanID: planID, Currency: a.of.DefaultCurrency, Term: *a.Term})
	if err != nil {
		return err
	}
	a.PlanID, a.PriceID, a.NextPlanID, a.NextTerm = &planID, &now.ID, nil, nil
	if _, err := a.useParts(ctx, q, true); err != nil {
		return err
	}
	over, monthStarts, monthEnds := position(a.AnchorOn.Time, a.PeriodStartsOn.Time, a.today)
	return a.charge(ctx, q, "larger_plan", span{
		from: a.today, until: a.PeriodEndsOn.Time, months: monthsOf(*a.Term) - over - 1, days: daysBetween(a.today, monthEnds), ofDays: daysBetween(monthStarts, monthEnds),
	}, nil)
}

// When a plan would start.
const (
	startsNow        = "now"
	startsAfterTrial = "after_trial"
	startsNext       = "next_period"
)

func (a *account) starts(ctx context.Context, q *dbgen.Queries, planID uuid.UUID, term string) (string, error) {
	if a.PlanID == nil {
		if a.today.After(a.TrialEndsOn.Time) {
			return startsNow, nil
		}
		return startsAfterTrial, nil
	}
	if *a.PlanID == planID || *a.Term != term {
		return startsNext, nil
	}
	has, err := q.ListPlanModules(ctx, *a.PlanID)
	if err != nil {
		return "", err
	}
	gets, err := q.ListPlanModules(ctx, planID)
	if err != nil {
		return "", err
	}
	if slices.ContainsFunc(has, func(m string) bool { return !slices.Contains(gets, m) }) {
		return startsNext, nil
	}
	return startsNow, nil
}

func findPlan(ctx context.Context, q *dbgen.Queries, id uuid.UUID) (name string, modules []string, err error) {
	plans, err := q.ListSubscriptionPlans(ctx)
	if err != nil {
		return "", nil, err
	}
	for _, p := range plans {
		if p.PlatformSubscriptionPlan.ID == id {
			return p.PlatformSubscriptionPlan.Name, p.Modules, nil
		}
	}
	return "", nil, apperr.NotFound("plan")
}
