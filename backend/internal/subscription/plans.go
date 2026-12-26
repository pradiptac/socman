package subscription

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// Price is what a plan costs from the next period of each customer on.
type Price struct {
	Currency     string    `json:"currency"`
	Term         string    `json:"term"`
	UnitMinor    int64     `json:"unit_minor"`
	MinimumMinor int64     `json:"minimum_minor"`
	Since        time.Time `json:"since"`
}

type Plan struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Modules     []string  `json:"modules"`
	Prices      []Price   `json:"prices"`
	Version     int32     `json:"version"`
}

// Module is a part of the product that a plan can include.
type Module struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// Always means that every plan has it.
	Always bool     `json:"always"`
	Needs  []string `json:"needs"`
}

type Catalogue struct {
	Modules []Module `json:"modules"`
	Plans   []Plan   `json:"plans"`
}

func (s *Service) Plans(ctx context.Context, p *authorization.Principal) (out Catalogue, err error) {
	if err := p.Require(authorization.BillingView, authorization.Resource{}); err != nil {
		return out, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		modules, err := q.ListModules(ctx)
		if err != nil {
			return err
		}
		out.Modules = httpx.Convert(modules, func(m dbgen.PlatformModule) Module { return Module{m.Code, m.Name, m.Description, m.Always, m.Needs} })
		plans, err := q.ListSubscriptionPlans(ctx)
		if err != nil {
			return err
		}
		prices, err := q.ListCurrentPrices(ctx)
		if err != nil {
			return err
		}
		out.Plans = httpx.Convert(plans, func(r dbgen.ListSubscriptionPlansRow) Plan {
			x := Plan{r.PlatformSubscriptionPlan.ID, r.PlatformSubscriptionPlan.Name, r.PlatformSubscriptionPlan.Description, r.Modules, []Price{}, r.PlatformSubscriptionPlan.Version}
			for _, c := range prices {
				if c.PlanID == x.ID {
					x.Prices = append(x.Prices, Price{c.Currency, c.Term, c.UnitMinor, c.MinimumMinor, c.CreatedAt})
				}
			}
			return x
		})
		return nil
	})
	return out, err
}

type PlanChange struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Modules     []string `json:"modules"`
	Version     int32    `json:"version"`
}

// UpdatePlan changes what a plan includes. Customers get at once what was added. They keep what was taken out
// until their period ends, because they have paid for it.
func (s *Service) UpdatePlan(ctx context.Context, p *authorization.Principal, id uuid.UUID, in PlanChange) error {
	if err := p.Require(authorization.PlanCatalogueManage, authorization.Resource{}); err != nil {
		return err
	}
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		before, err := q.LockSubscriptionPlan(ctx, id)
		if err != nil {
			return missing(err, "plan")
		}
		known, err := q.ListModules(ctx)
		if err != nil {
			return err
		}
		var v validate.Validator
		v.Text("name", in.Name, 60)
		v.Text("description", in.Description, 300)
		modules := []string{}
		for _, m := range known {
			if m.Always || slices.Contains(in.Modules, m.Code) {
				modules = append(modules, m.Code)
			}
		}
		for _, m := range known {
			for _, need := range m.Needs {
				v.Check(!slices.Contains(modules, m.Code) || slices.Contains(modules, need), "modules", m.Name+" does not work without "+nameOf(known, need)+".")
			}
		}
		for _, code := range in.Modules {
			v.Check(slices.Contains(modules, code), "modules", "Choose from the list.")
		}
		if err := v.Err(); err != nil {
			return err
		}
		had, err := q.ListPlanModules(ctx, id)
		if err != nil {
			return err
		}
		n, err := q.UpdateSubscriptionPlan(ctx, dbgen.UpdateSubscriptionPlanParams{Name: strings.TrimSpace(in.Name), Description: strings.TrimSpace(in.Description), ID: id, Version: in.Version})
		if err != nil {
			return err
		}
		if n == 0 {
			return apperr.StaleVersion()
		}
		if err := q.RemovePlanModules(ctx, dbgen.RemovePlanModulesParams{PlanID: id, Modules: modules}); err != nil {
			return err
		}
		if err := q.AddPlanModules(ctx, dbgen.AddPlanModulesParams{PlanID: id, Modules: modules}); err != nil {
			return err
		}
		customers, err := q.ListSubscriptionsOnPlan(ctx, &id)
		if err != nil {
			return err
		}
		for _, tenantID := range customers {
			if err := q.GiveParts(ctx, dbgen.GivePartsParams{TenantID: tenantID, Modules: modules}); err != nil {
				return err
			}
			if err := q.ReleaseEvents(ctx, &tenantID); err != nil {
				return err
			}
		}
		slices.Sort(modules)
		return recordSetting(ctx, q, p, "platform.plan.update", "plan", &id, in.Name, audit.Changes(
			"name", before.Name, strings.TrimSpace(in.Name), "description", before.Description, strings.TrimSpace(in.Description),
			"includes", strings.Join(had, ", "), strings.Join(modules, ", ")))
	})
}

func nameOf(modules []dbgen.PlatformModule, code string) string {
	for _, m := range modules {
		if m.Code == code {
			return m.Name
		}
	}
	return code
}

type NewPrice struct {
	Currency     string `json:"currency"`
	Term         string `json:"term"`
	UnitMinor    int64  `json:"unit_minor"`
	MinimumMinor int64  `json:"minimum_minor"`
}

// SetPrice counts for whoever starts or renews from now on. What customers have paid for stays as it was.
func (s *Service) SetPrice(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewPrice) error {
	if err := p.Require(authorization.PlanCatalogueManage, authorization.Resource{}); err != nil {
		return err
	}
	var v validate.Validator
	v.Currency("currency", in.Currency)
	v.OneOf("term", in.Term, monthly, yearly)
	v.Check(in.UnitMinor >= 0 && in.UnitMinor <= 1e8, "unit_minor", "Enter an amount from zero to a million.")
	v.Check(in.MinimumMinor >= 0 && in.MinimumMinor <= 1e10, "minimum_minor", "This is too much.")
	if err := v.Err(); err != nil {
		return err
	}
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		plan, err := q.LockSubscriptionPlan(ctx, id)
		if err != nil {
			return missing(err, "plan")
		}
		settings, err := q.GetBillingSettings(ctx)
		if err != nil {
			return err
		}
		if settings.SellerName == nil {
			return apperr.Conflict("BILLING_NOT_SET_UP", "First enter who sends the invoices and how customers pay.")
		}
		if err := q.AddPrice(ctx, dbgen.AddPriceParams{
			PlanID: id, Currency: in.Currency, Term: in.Term, UnitMinor: in.UnitMinor, MinimumMinor: in.MinimumMinor, CreatedBy: &p.UserID,
		}); err != nil {
			return err
		}
		return recordSetting(ctx, q, p, "platform.plan.price", "plan", &id, plan.Name, map[string]any{
			"currency": in.Currency, "term": in.Term, "unit_minor": in.UnitMinor, "minimum_minor": in.MinimumMinor,
		})
	})
}

// Settings says who sends our invoices, and how long customers have.
type Settings struct {
	SellerName    *string `json:"seller_name"`
	SellerAddress *string `json:"seller_address"`
	HowToPay      *string `json:"how_to_pay"`
	TrialDays     int16   `json:"trial_days"`
	PayWithinDays int16   `json:"pay_within_days"`
	GraceDays     int16   `json:"grace_days"`
	NumberPrefix  string  `json:"number_prefix"`
	Version       int32   `json:"version"`
}

func (s *Service) Settings(ctx context.Context, p *authorization.Principal) (out Settings, err error) {
	if err := p.Require(authorization.BillingView, authorization.Resource{}); err != nil {
		return out, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		r, err := q.GetBillingSettings(ctx)
		out = Settings{r.SellerName, r.SellerAddress, r.HowToPay, r.TrialDays, r.PayWithinDays, r.GraceDays, r.NumberPrefix, r.Version}
		return err
	})
	return out, err
}

type SettingsChange struct {
	SellerName    string `json:"seller_name"`
	SellerAddress string `json:"seller_address"`
	HowToPay      string `json:"how_to_pay"`
	TrialDays     int16  `json:"trial_days"`
	PayWithinDays int16  `json:"pay_within_days"`
	GraceDays     int16  `json:"grace_days"`
	NumberPrefix  string `json:"number_prefix"`
	Version       int32  `json:"version"`
}

var prefixPattern = regexp.MustCompile(`^[A-Z0-9/-]{0,10}$`)

// UpdateSettings counts for trials, invoices and reminders from now on. An invoice keeps what it says.
func (s *Service) UpdateSettings(ctx context.Context, p *authorization.Principal, in SettingsChange) error {
	if err := p.Require(authorization.PlanCatalogueManage, authorization.Resource{}); err != nil {
		return err
	}
	var v validate.Validator
	v.Text("seller_name", in.SellerName, 200)
	v.Text("seller_address", in.SellerAddress, 500)
	v.Text("how_to_pay", in.HowToPay, 500)
	v.Check(in.TrialDays >= 1 && in.TrialDays <= 180, "trial_days", "Enter 1 to 180 days.")
	v.Check(in.PayWithinDays >= 0 && in.PayWithinDays <= 90, "pay_within_days", "Enter 0 to 90 days.")
	v.Check(in.GraceDays >= 1 && in.GraceDays <= 90, "grace_days", "Enter 1 to 90 days.")
	v.Check(prefixPattern.MatchString(in.NumberPrefix), "number_prefix", "Use up to 10 capital letters, digits, dashes and slashes.")
	if err := v.Err(); err != nil {
		return err
	}
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		n, err := q.UpdateBillingSettings(ctx, dbgen.UpdateBillingSettingsParams{
			SellerName: strings.TrimSpace(in.SellerName), SellerAddress: strings.TrimSpace(in.SellerAddress), HowToPay: strings.TrimSpace(in.HowToPay),
			TrialDays: in.TrialDays, PayWithinDays: in.PayWithinDays, GraceDays: in.GraceDays, NumberPrefix: in.NumberPrefix, Version: in.Version,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return apperr.StaleVersion()
		}
		// The bank account itself stays out of the trail.
		return recordSetting(ctx, q, p, "platform.billing_settings.update", "billing_settings", nil, "", map[string]any{
			"trial_days": in.TrialDays, "pay_within_days": in.PayWithinDays, "grace_days": in.GraceDays,
		})
	})
}

func recordSetting(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action, kind string, id *uuid.UUID, target string, meta map[string]any) error {
	if target != "" {
		meta["target"] = target
	}
	return audit.Record(ctx, q, audit.Event{ActorID: &p.UserID, Action: action, ResourceType: kind, ResourceID: id, Outcome: audit.Success, Metadata: meta})
}
