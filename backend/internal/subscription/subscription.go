// Package subscription looks after what customers pay for: plans and prices, the parts of the product that an
// account can use, how much it uses, our invoices and what happens when they are not paid. See ADR-0030.
package subscription

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

type Service struct{ db *database.DB }

func NewService(db *database.DB) *Service { return &Service{db} }

var (
	customer = endpoint.Record{Param: "tenantId", What: "customer account"}
	plan     = endpoint.Record{Param: "planId", What: "plan"}
	invoice  = endpoint.Record{Param: "invoiceId", What: "invoice"}
	payment  = endpoint.Record{Param: "paymentId", What: "payment"}
)

func (s *Service) Routes() []httpx.Route {
	route := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.Permitted, Permission: permission, Handler: h}
	}
	look, bill, plans := authorization.BillingView, authorization.BillingManage, authorization.PlanCatalogueManage
	ours, choose := authorization.SubscriptionView, authorization.SubscriptionManage
	return []httpx.Route{
		route("GET", "/platform/plans", look, endpoint.Mine(s.Plans)),
		route("PUT", "/platform/plans/{planId}", plans, endpoint.Act(plan, s.UpdatePlan)),
		route("POST", "/platform/plans/{planId}/prices", plans, endpoint.Act(plan, s.SetPrice)),
		route("GET", "/platform/billing-settings", look, endpoint.Mine(s.Settings)),
		route("PUT", "/platform/billing-settings", plans, endpoint.MineAct(s.UpdateSettings)),
		route("GET", "/platform/tenants/{tenantId}/subscription", look, endpoint.Get(customer, s.Subscription)),
		route("PUT", "/platform/tenants/{tenantId}/subscription", bill, endpoint.Act(customer, s.ChooseFor)),
		route("PUT", "/platform/tenants/{tenantId}/trial", bill, endpoint.Act(customer, s.ExtendTrial)),
		route("GET", "/platform/tenants/{tenantId}/usage", look, endpoint.Get(customer, s.Usage)),
		route("GET", "/platform/tenants/{tenantId}/payments", look, endpoint.Page(customer, s.Payments)),
		route("POST", "/platform/tenants/{tenantId}/payments", bill, endpoint.CreateOnce(customer, s.RecordPayment)),
		route("POST", "/platform/payments/{paymentId}/cancel", bill, endpoint.Act(payment, s.CancelPayment)),
		route("GET", "/platform/resellers", look, endpoint.Mine(s.Resellers)),
		route("PUT", "/platform/tenants/{tenantId}/reseller", bill, endpoint.Act(customer, s.PlaceUnder)),
		route("GET", "/platform/invoices", look, s.getInvoices),
		route("GET", "/platform/invoices/{invoiceId}", look, endpoint.Get(invoice, s.AnyInvoice)),
		route("POST", "/platform/invoices/{invoiceId}/cancel", bill, endpoint.Act(invoice, s.CancelInvoice)),

		route("GET", "/tenants/{tenantId}/subscription", ours, endpoint.Get(customer, s.OurSubscription)),
		route("PUT", "/tenants/{tenantId}/subscription", choose, endpoint.Act(customer, s.Choose)),
		route("GET", "/tenants/{tenantId}/usage", ours, endpoint.Get(customer, s.OurUsage)),
		route("GET", "/tenants/{tenantId}/subscription-invoices", ours, endpoint.Page(customer, s.OurInvoices)),
		route("GET", "/subscription-invoices/{invoiceId}", ours, endpoint.Get(invoice, s.OurInvoice)),
		route("GET", "/tenants/{tenantId}/customers", ours, endpoint.Get(customer, s.Customers)),
		route("GET", "/tenants/{tenantId}/customers/{customerId}/subscription", ours, s.getCustomer),
		route("PUT", "/tenants/{tenantId}/customers/{customerId}/subscription", choose, s.putCustomer),
	}
}

func (s *Service) getInvoices(w http.ResponseWriter, r *http.Request) error {
	c, err := httpx.ParseCursor(r)
	if err != nil {
		return err
	}
	var of *uuid.UUID
	if text := r.URL.Query().Get("customer_id"); text != "" {
		id, err := uuid.Parse(text)
		if err != nil {
			return apperr.BadRequest("customer_id must be an ID.")
		}
		of = &id
	}
	page, err := s.AllInvoices(r.Context(), authorization.FromContext(r.Context()), of, r.URL.Query().Get("open") == "true", c)
	if err != nil {
		return err
	}
	return httpx.Page(w, r, page)
}

// both reads the account of the reseller and that of the customer from the path.
func both(r *http.Request) (reseller, of uuid.UUID, err error) {
	if reseller, err = httpx.PathID(r, customer.Param, customer.What); err != nil {
		return reseller, of, err
	}
	of, err = httpx.PathID(r, "customerId", customer.What)
	return reseller, of, err
}

func (s *Service) getCustomer(w http.ResponseWriter, r *http.Request) error {
	reseller, of, err := both(r)
	if err != nil {
		return err
	}
	out, err := s.CustomerSubscription(r.Context(), authorization.FromContext(r.Context()), reseller, of)
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusOK, out)
}

func (s *Service) putCustomer(w http.ResponseWriter, r *http.Request) error {
	reseller, of, err := both(r)
	if err != nil {
		return err
	}
	in, err := httpx.Decode[Choice](w, r)
	if err != nil {
		return err
	}
	if err := s.ChooseForCustomer(r.Context(), authorization.FromContext(r.Context()), reseller, of, in); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// Part is a part of the product and what the account can do with it: full, read or none.
type Part struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Access      string `json:"access"`
}

// Offer is a plan that can be chosen, with what it would cost with the units of the last count.
type Offer struct {
	PlanID       uuid.UUID `json:"plan_id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	Parts        []string  `json:"parts"`
	Term         string    `json:"term"`
	UnitMinor    int64     `json:"unit_minor"`
	MinimumMinor int64     `json:"minimum_minor"`
	MonthlyMinor int64     `json:"monthly_minor"`
	// Starts is now, after_trial or next_period.
	Starts  string `json:"starts"`
	Current bool   `json:"current"`
	Next    bool   `json:"next"`
	// Loses names the parts that can only be read, or are gone, once it starts.
	Loses []string `json:"loses"`
}

// Subscription is what an account has, pays and can choose.
type Subscription struct {
	Status         string      `json:"status"`
	TrialEndsOn    pgtype.Date `json:"trial_ends_on"`
	PlanName       *string     `json:"plan_name"`
	Term           *string     `json:"term"`
	PeriodStartsOn pgtype.Date `json:"period_starts_on"`
	PeriodEndsOn   pgtype.Date `json:"period_ends_on"`
	NextPlanName   *string     `json:"next_plan_name"`
	NextTerm       *string     `json:"next_term"`
	// GraceEndsOn is the last day on which everything works, while something is wrong.
	GraceEndsOn  pgtype.Date `json:"grace_ends_on"`
	SuspendedOn  pgtype.Date `json:"suspended_on"`
	Currency     string      `json:"currency"`
	Units        int64       `json:"units"`
	OpenMinor    int64       `json:"open_minor"`
	ResellerID   *uuid.UUID  `json:"reseller_id"`
	ResellerName *string     `json:"reseller_name"`
	// MayChoose is false when the reseller chooses, and in an installation of its own.
	MayChoose bool     `json:"may_choose"`
	Parts     []Part   `json:"parts"`
	Offers    []Offer  `json:"offers"`
	Told      []Notice `json:"told"`
	Version   int32    `json:"version"`
}

// Notice is something the customer was told by email.
type Notice struct {
	Kind string    `json:"kind"`
	At   time.Time `json:"at"`
}

// describe shows an account to whoever chooses its plan, or without prices to a customer of a reseller.
func describe(ctx context.Context, q *dbgen.Queries, tenantID uuid.UUID, chooses bool) (Subscription, error) {
	r, err := q.GetSubscriptionOf(ctx, tenantID)
	if err != nil {
		return Subscription{}, missing(err, "customer account")
	}
	b := r.PlatformSubscription
	out := Subscription{
		Status: b.Status, TrialEndsOn: b.TrialEndsOn, PlanName: r.PlanName, Term: b.Term, PeriodStartsOn: b.PeriodStartsOn, PeriodEndsOn: b.PeriodEndsOn,
		NextPlanName: r.NextPlanName, NextTerm: b.NextTerm, GraceEndsOn: b.GraceEndsOn, SuspendedOn: b.SuspendedOn, Currency: r.DefaultCurrency,
		ResellerID: r.ResellerID, ResellerName: r.ResellerName, MayChoose: chooses && b.Status != included, Offers: []Offer{}, Told: []Notice{}, Version: b.Version,
	}
	parts, err := q.ListEntitlements(ctx, tenantID)
	if err != nil {
		return out, err
	}
	names := map[string]string{}
	out.Parts = httpx.Convert(parts, func(p dbgen.ListEntitlementsRow) Part {
		names[p.Code] = p.Name
		return Part{p.Code, p.Name, p.Description, p.Access}
	})
	usage, err := q.ListUsageBySociety(ctx, tenantID)
	if err != nil {
		return out, err
	}
	for _, u := range usage {
		out.Units += int64(u.Units)
	}
	if !out.MayChoose {
		return out, nil
	}

	bills, err := q.ListOpenSubscriptionInvoices(ctx, tenantID)
	if err != nil {
		return out, err
	}
	for _, x := range bills {
		out.OpenMinor += x.OpenMinor
	}
	plans, err := q.ListSubscriptionPlans(ctx)
	if err != nil {
		return out, err
	}
	prices, err := q.ListCurrentPrices(ctx)
	if err != nil {
		return out, err
	}
	a := &account{PlatformSubscription: b, of: r}
	if a.today, err = todayIn(r.Timezone); err != nil {
		return out, err
	}
	for _, p := range plans {
		for _, x := range prices {
			if x.PlanID != p.PlatformSubscriptionPlan.ID || strings.TrimSpace(x.Currency) != strings.TrimSpace(r.DefaultCurrency) {
				continue
			}
			o := Offer{
				PlanID: x.PlanID, Name: p.PlatformSubscriptionPlan.Name, Description: p.PlatformSubscriptionPlan.Description, Term: x.Term, UnitMinor: x.UnitMinor, MinimumMinor: x.MinimumMinor,
				Current: b.PlanID != nil && *b.PlanID == x.PlanID && *b.Term == x.Term, Next: b.NextPlanID != nil && *b.NextPlanID == x.PlanID && *b.NextTerm == x.Term, Loses: []string{},
			}
			for _, m := range p.Modules {
				o.Parts = append(o.Parts, names[m])
			}
			for _, part := range parts {
				if part.Access == authorization.PartFull && !slices.Contains(p.Modules, part.Code) {
					o.Loses = append(o.Loses, part.Name)
				}
			}
			for _, u := range usage {
				if u.Units > 0 {
					o.MonthlyMinor += price{x.UnitMinor, x.MinimumMinor}.monthly(u.Units)
				}
			}
			if o.Starts, err = a.starts(ctx, q, x.PlanID, x.Term); err != nil {
				return out, err
			}
			out.Offers = append(out.Offers, o)
		}
	}
	return out, nil
}

// Subscription shows an account to the staff of the platform, with what it was told.
func (s *Service) Subscription(ctx context.Context, p *authorization.Principal, tenantID uuid.UUID) (out Subscription, err error) {
	if err := p.Require(authorization.BillingView, authorization.Resource{}); err != nil {
		return out, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		if out, err = describe(ctx, q, tenantID, true); err != nil {
			return err
		}
		told, err := q.ListSubscriptionNotices(ctx, tenantID)
		out.Told = httpx.Convert(told, func(r dbgen.ListSubscriptionNoticesRow) Notice { return Notice{r.Kind, r.CreatedAt} })
		return err
	})
	return out, err
}

func (s *Service) OurSubscription(ctx context.Context, p *authorization.Principal, tenantID uuid.UUID) (out Subscription, err error) {
	if err := mayIn(p, tenantID, authorization.SubscriptionView); err != nil {
		return out, err
	}
	// The name of the reseller is in another account.
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		t, err := q.GetTenant(ctx, tenantID)
		if err != nil {
			return err
		}
		out, err = describe(ctx, q, tenantID, t.ResellerID == nil)
		return err
	})
	return out, err
}

// Choice is the plan that somebody wants.
type Choice struct {
	PlanID  uuid.UUID `json:"plan_id"`
	Term    string    `json:"term"`
	Version int32     `json:"version"`
}

func choose(ctx context.Context, q *dbgen.Queries, by, tenantID uuid.UUID, in Choice) error {
	var v validate.Validator
	v.OneOf("term", in.Term, monthly, yearly)
	if err := v.Err(); err != nil {
		return err
	}
	a, err := open(ctx, q, tenantID, &by)
	if err != nil {
		return err
	}
	if a.Status == included {
		return apperr.Conflict("NOT_BILLED_HERE", "This installation has no plans. What it includes is in its agreement.")
	}
	if a.Version != in.Version {
		return apperr.StaleVersion()
	}
	if err := a.choose(ctx, q, in.PlanID, in.Term); err != nil {
		return err
	}
	name, _, err := findPlan(ctx, q, in.PlanID)
	if err != nil {
		return err
	}
	if err := a.record(ctx, q, "subscription.choose", map[string]any{"plan": name, "term": in.Term}); err != nil {
		return err
	}
	return a.catchUp(ctx, q)
}

func (s *Service) Choose(ctx context.Context, p *authorization.Principal, tenantID uuid.UUID, in Choice) error {
	if err := mayIn(p, tenantID, authorization.SubscriptionManage); err != nil {
		return err
	}
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		t, err := q.GetTenant(ctx, tenantID)
		if err != nil {
			return err
		}
		if t.ResellerID != nil {
			return apperr.Conflict("RESELLER_CHOOSES", "Whoever sold you CommunityOS chooses the plan. Ask them.")
		}
		return choose(ctx, q, p.UserID, tenantID, in)
	})
}

// ChooseFor is for staff of the platform, when a customer asks them.
func (s *Service) ChooseFor(ctx context.Context, p *authorization.Principal, tenantID uuid.UUID, in Choice) error {
	if err := p.Require(authorization.BillingManage, authorization.Resource{}); err != nil {
		return err
	}
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		if err := choose(ctx, q, p.UserID, tenantID, in); err != nil {
			return err
		}
		return recordPlatform(ctx, q, p, "platform.subscription.choose", tenantID, map[string]any{"plan_id": in.PlanID, "term": in.Term})
	})
}

type Trial struct {
	EndsOn pgtype.Date `json:"ends_on"`
	Reason string      `json:"reason"`
}

// ExtendTrial gives a customer more time before they choose a plan.
func (s *Service) ExtendTrial(ctx context.Context, p *authorization.Principal, tenantID uuid.UUID, in Trial) error {
	if err := p.Require(authorization.BillingManage, authorization.Resource{}); err != nil {
		return err
	}
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		a, err := open(ctx, q, tenantID, &p.UserID)
		if err != nil {
			return err
		}
		if a.PlanID != nil || a.Status == included {
			return apperr.Conflict("INVALID_TRANSITION", "This account is no longer in a trial.")
		}
		var v validate.Validator
		v.Text("reason", in.Reason, 500)
		v.Date("ends_on", in.EndsOn)
		v.Check(!in.EndsOn.Valid || !in.EndsOn.Time.Before(a.today) && !in.EndsOn.Time.After(a.today.AddDate(0, 0, 180)), "ends_on", "Choose a day from today to 180 days from now.")
		if err := v.Err(); err != nil {
			return err
		}
		from := a.TrialEndsOn.Time.Format(time.DateOnly)
		a.TrialEndsOn = in.EndsOn
		a.Version++
		if err := recordPlatform(ctx, q, p, "platform.subscription.trial", tenantID, map[string]any{
			"from": from, "to": in.EndsOn.Time.Format(time.DateOnly), "reason": strings.TrimSpace(in.Reason),
		}); err != nil {
			return err
		}
		return a.catchUp(ctx, q)
	})
}

// Usage is what an account uses, as it is counted once a day.
type Usage struct {
	Societies []SocietyUsage `json:"societies"`
	Months    []MonthUsage   `json:"months"`
}

type SocietyUsage struct {
	SocietyID   uuid.UUID   `json:"society_id"`
	SocietyName string      `json:"society_name"`
	CountedOn   pgtype.Date `json:"counted_on"`
	Units       int32       `json:"units"`
	StoredBytes int64       `json:"stored_bytes"`
}

// MonthUsage holds the highest counts of a month.
type MonthUsage struct {
	Month       pgtype.Date `json:"month"`
	Units       int64       `json:"units"`
	StoredBytes int64       `json:"stored_bytes"`
}

func usageOf(ctx context.Context, q *dbgen.Queries, tenantID uuid.UUID) (out Usage, err error) {
	societies, err := q.ListUsageBySociety(ctx, tenantID)
	if err != nil {
		return out, err
	}
	out.Societies = httpx.Convert(societies, func(r dbgen.ListUsageBySocietyRow) SocietyUsage {
		return SocietyUsage{r.SocietyID, r.SocietyName, r.Day, r.Units, r.StoredBytes}
	})
	slices.SortFunc(out.Societies, func(a, b SocietyUsage) int {
		return strings.Compare(strings.ToLower(a.SocietyName), strings.ToLower(b.SocietyName))
	})
	months, err := q.ListUsageByMonth(ctx, tenantID)
	out.Months = httpx.Convert(months, func(r dbgen.ListUsageByMonthRow) MonthUsage { return MonthUsage{r.Month, r.Units, r.StoredBytes} })
	return out, err
}

func (s *Service) Usage(ctx context.Context, p *authorization.Principal, tenantID uuid.UUID) (out Usage, err error) {
	if err := p.Require(authorization.BillingView, authorization.Resource{}); err != nil {
		return out, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) (err error) {
		if _, err := q.GetTenant(ctx, tenantID); err != nil {
			return missing(err, "customer account")
		}
		out, err = usageOf(ctx, q, tenantID)
		return err
	})
	return out, err
}

func (s *Service) OurUsage(ctx context.Context, p *authorization.Principal, tenantID uuid.UUID) (out Usage, err error) {
	if err := mayIn(p, tenantID, authorization.SubscriptionView); err != nil {
		return out, err
	}
	err = s.db.TenantTx(ctx, tenantID, func(q *dbgen.Queries) (err error) {
		out, err = usageOf(ctx, q, tenantID)
		return err
	})
	return out, err
}
