package subscription

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

const typeReseller = "reseller"

// Reseller is an account that sells to others.
type Reseller struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

func (s *Service) Resellers(ctx context.Context, p *authorization.Principal) (out []Reseller, err error) {
	if err := p.Require(authorization.BillingView, authorization.Resource{}); err != nil {
		return nil, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		rows, err := q.ListResellers(ctx)
		out = httpx.Convert(rows, func(r dbgen.ListResellersRow) Reseller { return Reseller(r) })
		return err
	})
	return out, err
}

type Placing struct {
	ResellerID *uuid.UUID `json:"reseller_id"`
}

// PlaceUnder says through whom a customer came. That account gets the invoices from now on. Those that were
// sent before stay with whoever got them.
func (s *Service) PlaceUnder(ctx context.Context, p *authorization.Principal, tenantID uuid.UUID, in Placing) error {
	if err := p.Require(authorization.BillingManage, authorization.Resource{}); err != nil {
		return err
	}
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		a, err := open(ctx, q, tenantID, &p.UserID)
		if err != nil {
			return err
		}
		var v validate.Validator
		v.Check(a.of.TenantType != typeReseller, "reseller_id", "This account is a reseller itself.")
		if in.ResellerID != nil {
			r, err := q.GetTenant(ctx, *in.ResellerID)
			if err != nil {
				return missing(err, "reseller")
			}
			v.Check(r.TenantType == typeReseller && r.Status != "closed", "reseller_id", "Choose a reseller.")
			v.Check(r.DefaultCurrency == a.of.DefaultCurrency, "reseller_id", "Choose a reseller that pays in the same currency.")
		}
		if err := v.Err(); err != nil {
			return err
		}
		if err := q.SetReseller(ctx, dbgen.SetResellerParams{ResellerID: in.ResellerID, ID: tenantID}); err != nil {
			return err
		}
		return recordPlatform(ctx, q, p, "platform.tenant.reseller", tenantID, map[string]any{"from_id": a.of.ResellerID, "to_id": in.ResellerID})
	})
}

// Customer is an account that a reseller pays for.
type Customer struct {
	ID           uuid.UUID   `json:"id"`
	Name         string      `json:"name"`
	Status       string      `json:"status"`
	TrialEndsOn  pgtype.Date `json:"trial_ends_on"`
	PlanName     *string     `json:"plan_name"`
	Term         *string     `json:"term"`
	PeriodEndsOn pgtype.Date `json:"period_ends_on"`
	NextPlanName *string     `json:"next_plan_name"`
	Units        int64       `json:"units"`
}

// Customers lists the accounts for which this one gets the invoices. It says nothing about their records.
func (s *Service) Customers(ctx context.Context, p *authorization.Principal, tenantID uuid.UUID) (out []Customer, err error) {
	if err := mayIn(p, tenantID, authorization.SubscriptionView); err != nil {
		return nil, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		rows, err := q.ListCustomersOfReseller(ctx, tenantID)
		out = httpx.Convert(rows, func(r dbgen.ListCustomersOfResellerRow) Customer {
			return Customer{r.ID, r.Name, r.Status, r.TrialEndsOn, r.PlanName, r.Term, r.PeriodEndsOn, r.NextPlanName, r.Units}
		})
		return err
	})
	return out, err
}

// soldBy finds a customer of a reseller. Others do not exist for them.
func soldBy(ctx context.Context, q *dbgen.Queries, reseller, tenantID uuid.UUID) error {
	t, err := q.GetTenant(ctx, tenantID)
	if err != nil {
		return missing(err, "customer account")
	}
	if t.ResellerID == nil || *t.ResellerID != reseller || t.Status == "closed" {
		return apperr.NotFound("customer account")
	}
	return nil
}

func (s *Service) CustomerSubscription(ctx context.Context, p *authorization.Principal, reseller, tenantID uuid.UUID) (out Subscription, err error) {
	if err := mayIn(p, reseller, authorization.SubscriptionView); err != nil {
		return out, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		if err := soldBy(ctx, q, reseller, tenantID); err != nil {
			return err
		}
		out, err = describe(ctx, q, tenantID, true)
		return err
	})
	return out, err
}

func (s *Service) ChooseForCustomer(ctx context.Context, p *authorization.Principal, reseller, tenantID uuid.UUID, in Choice) error {
	if err := mayIn(p, reseller, authorization.SubscriptionManage); err != nil {
		return err
	}
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		if err := soldBy(ctx, q, reseller, tenantID); err != nil {
			return err
		}
		return choose(ctx, q, p.UserID, tenantID, in)
	})
}
