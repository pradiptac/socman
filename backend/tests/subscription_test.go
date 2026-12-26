package tests

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/subscription"
)

// shop is a platform with prices, and one customer with a society of ten units.
type shop struct {
	*env
	tenant, lake uuid.UUID
	// seller sets prices and enters payments. Admin chooses for the customer.
	seller, admin *client
	boss          person
	plans         map[string]uuid.UUID
}

func newShop(t *testing.T) *shop {
	t.Helper()
	m := &shop{env: newEnv(t), plans: map[string]uuid.UUID{}}
	m.tenant = m.env.tenant("acme")
	m.lake = m.society(m.tenant, "lake")
	m.units(m.lake, 1, 10)
	m.boss = m.tenantPerson("tara", m.tenant, "tenant_admin")
	m.admin = m.signIn(m.boss)
	m.admin.enter("tenant", &m.tenant, nil).want(200)
	m.seller = m.signIn(m.platformPerson("sue", "platform_super_admin"))
	m.seller.do("PUT", "/platform/billing-settings", object{
		"seller_name": "CommunityOS Private Limited", "seller_address": "1 Test Street", "how_to_pay": "Test Bank, account 1", "trial_days": 30, "pay_within_days": 15,
		"grace_days": 15, "number_prefix": "T-", "version": 1,
	}).want(204)
	for _, p := range data[subscription.Catalogue](m.seller.do("GET", "/platform/plans", nil).want(200)).Plans {
		m.plans[p.Name] = p.ID
		each := map[string]int64{"Basic": 1000, "Standard": 2000, "Complete": 3000}[p.Name]
		m.price(p.Name, "monthly", each, 5000)
		m.price(p.Name, "yearly", each*9/10, 4000)
	}
	return m
}

func (m *shop) price(plan, term string, each, minimum int64) {
	m.t.Helper()
	m.seller.do("POST", "/platform/plans/"+m.plans[plan].String()+"/prices", object{"currency": "INR", "term": term, "unit_minor": each, "minimum_minor": minimum}).want(204)
}

func (m *shop) units(society uuid.UUID, from, to int) {
	for i := from; i <= to; i++ {
		m.unit(m.tenant, society, fmt.Sprintf("U-%d", i))
	}
}

// later lets time go by for the account: everything that has a day was so much earlier.
func (e *env) later(span string) {
	e.t.Helper()
	tx, err := e.owner.Begin(e.t.Context())
	must(e.t, err)
	defer func() { _ = tx.Rollback(e.t.Context()) }()
	// The owner alone can do this. What was billed and counted cannot be changed otherwise.
	for _, sql := range []string{
		`SET LOCAL session_replication_role = replica`,
		`UPDATE platform.subscriptions SET trial_ends_on = trial_ends_on - '%[1]s'::interval, anchor_on = anchor_on - '%[1]s'::interval,
			period_starts_on = period_starts_on - '%[1]s'::interval, period_ends_on = period_ends_on - '%[1]s'::interval,
			grace_ends_on = grace_ends_on - '%[1]s'::interval, suspended_on = suspended_on - '%[1]s'::interval, checked_on = checked_on - '%[1]s'::interval`,
		`UPDATE platform.subscription_invoices SET period_starts_on = period_starts_on - '%[1]s'::interval, covers_from = covers_from - '%[1]s'::interval,
			covers_until = covers_until - '%[1]s'::interval, issued_on = issued_on - '%[1]s'::interval, due_on = due_on - '%[1]s'::interval`,
		`UPDATE platform.subscription_invoice_lines SET counted_on = counted_on - '%[1]s'::interval`,
		`UPDATE platform.usage_counters SET day = day - '%[1]s'::interval`,
		`UPDATE platform.subscription_notices SET about = (left(about, 10)::date - '%[1]s'::interval)::date::text || substr(about, 11) WHERE about ~ '^\d{4}-\d\d-\d\d'`,
	} {
		if strings.Contains(sql, "%") {
			sql = fmt.Sprintf(sql, span)
		}
		_, err := tx.Exec(e.t.Context(), sql)
		must(e.t, err)
	}
	must(e.t, tx.Commit(e.t.Context()))
	e.newDay()
}

// newDay does what the worker does every hour.
func (e *env) newDay() {
	e.t.Helper()
	must(e.t, e.db.SystemTx(e.t.Context(), func(q *dbgen.Queries) error { return subscription.NewDays(e.t.Context(), q) }))
	e.work()
}

func (m *shop) account() string { return "/tenants/" + m.tenant.String() + "/subscription" }
func (m *shop) ours(path string) string {
	return "/platform/tenants/" + m.tenant.String() + path
}

func (m *shop) now() subscription.Subscription {
	m.t.Helper()
	return data[subscription.Subscription](m.admin.do("GET", m.account(), nil).want(200))
}

func (m *shop) choose(plan, term string) response {
	m.t.Helper()
	return m.admin.do("PUT", m.account(), object{"plan_id": m.plans[plan], "term": term, "version": m.now().Version})
}

func (m *shop) invoices() []subscription.Invoice {
	m.t.Helper()
	return data[[]subscription.Invoice](m.admin.do("GET", "/tenants/"+m.tenant.String()+"/subscription-invoices", nil).want(200))
}

func (m *shop) pay(minor int64, reference string) response {
	m.t.Helper()
	return m.seller.do("POST", m.ours("/payments"), object{"amount_minor": minor, "received_on": "2026-01-05", "reference": reference})
}

func (m *shop) expect(status string) subscription.Subscription {
	m.t.Helper()
	got := m.now()
	if got.Status != status {
		m.t.Fatalf("the account is %s, want %s: %+v", got.Status, status, got)
	}
	return got
}

// mails counts the emails about something since the last time, and forgets them.
func (m *shop) mails(subject string) int {
	m.mail.mu.Lock()
	defer m.mail.mu.Unlock()
	n := 0
	for _, x := range m.mail.messages {
		if strings.Contains(x.Subject, subject) {
			n++
		}
	}
	m.mail.messages = nil
	return n
}

func (m *shop) can(c *client, permission string) bool {
	m.t.Helper()
	return slices.Contains(data[me](c.do("GET", "/me", nil).want(200)).Permissions, permission)
}

func TestTrialAndSuspension(t *testing.T) {
	t.Parallel()
	m := newShop(t)
	office := m.signIn(m.societyPerson("sam", m.tenant, m.lake, "society_admin", "security_supervisor", "maintenance_manager"))
	got := m.expect("trial")
	if len(got.Offers) != 6 || got.Offers[0].Starts != "after_trial" || got.PlanName != nil {
		t.Errorf("in the trial it offers %+v", got.Offers)
	}
	for _, p := range got.Parts {
		if p.Access != "full" {
			t.Errorf("the trial has no %s", p.Code)
		}
	}
	m.newDay()
	if n := m.mails("trial"); n != 0 {
		t.Errorf("%d reminders on the first day", n)
	}
	m.later("24 days")
	m.later("0 days")
	if n := m.mails("The trial of acme ends on"); n != 1 {
		t.Errorf("%d reminders a week before the end, want 1", n)
	}
	m.later("5 days")
	if n := m.mails("The trial of acme ends on"); n != 1 {
		t.Errorf("%d reminders on the day before the end, want 1", n)
	}
	m.expect("trial")

	m.later("2 days")
	if got := m.expect("grace"); !got.GraceEndsOn.Valid || m.mails("Choose a plan for acme") != 1 {
		t.Errorf("grace goes on until %v", got.GraceEndsOn)
	}
	office.do("PATCH", "/societies/"+m.lake.String(), object{"name": "Lake", "timezone": "Asia/Kolkata", "version": 1}).want(200)
	m.later("11 days")
	if n := m.mails("can only be read after"); n != 1 {
		t.Errorf("%d warnings before the end of grace, want 1", n)
	}
	m.expect("grace")
	m.later("4 days")
	m.expect("suspended")
	if n := m.mails("can only be read now"); n != 1 {
		t.Errorf("%d notices of the suspension, want 1", n)
	}

	// Nothing can be changed, everything can be read, and the gate goes on.
	office.do("GET", "/societies/"+m.lake.String(), nil).want(200)
	office.do("PATCH", "/societies/"+m.lake.String(), object{"name": "Lake", "timezone": "Asia/Kolkata", "version": 2}).wantCode(403, "ACCOUNT_SUSPENDED")
	if m.can(office, "maintenance.asset.manage") || !m.can(office, "visitor.entry.record") {
		t.Error("the suspension stops the wrong things")
	}

	// Choosing a plan is what ends it, on the same day.
	m.choose("Standard", "monthly").want(204)
	got = m.expect("active")
	if *got.PlanName != "Standard" || got.OpenMinor != 20000 || got.GraceEndsOn.Valid {
		t.Errorf("after choosing it is %+v", got)
	}
	m.work()
	if n := m.mails("works again"); n != 1 {
		t.Errorf("%d notices of the end, want 1", n)
	}
	office.do("PATCH", "/societies/"+m.lake.String(), object{"name": "Lake", "timezone": "Asia/Kolkata", "version": 2}).want(200)
	if n := scalar[int](m.env, `SELECT count(*) FROM audit.audit_events WHERE action = 'subscription.status' AND tenant_id = $1`, m.tenant); n != 3 {
		t.Errorf("the trail has %d changes of the state, want 3", n)
	}
}

func TestAnAccountWithoutUnitsOwesNothing(t *testing.T) {
	t.Parallel()
	m := newShop(t)
	m.exec(`UPDATE property.units SET status = 'retired'`)
	m.later("80 days")
	m.expect("trial")
	if n := m.mails("acme"); n != 0 {
		t.Errorf("%d emails to somebody without units", n)
	}
	// The days of grace begin with the first unit, not with the trial that nobody used.
	m.exec(`UPDATE property.units SET status = 'active'`)
	m.later("1 day")
	m.expect("grace")
}

func TestPayingAndNotPaying(t *testing.T) {
	t.Parallel()
	m := newShop(t)
	m.choose("Standard", "monthly").want(204)
	if got := m.expect("trial"); *got.NextPlanName != "Standard" || len(m.invoices()) != 0 {
		t.Error("a plan that is chosen in the trial costs something before the end")
	}
	m.later("31 days")
	got := m.expect("active")
	bills := m.invoices()
	if len(bills) != 1 || bills[0].TotalMinor != 20000 || bills[0].OpenMinor != 20000 || bills[0].Number != "T-000001" || got.OpenMinor != 20000 {
		t.Fatalf("the first invoice is %+v", bills)
	}
	for _, p := range got.Parts {
		if (p.Access == "none") != slices.Contains([]string{"clubs", "purchasing", "staff", "devices"}, p.Code) {
			t.Errorf("Standard has %s: %s", p.Code, p.Access)
		}
	}
	if n := m.mails("Invoice T-000001 from CommunityOS Private Limited"); n != 1 {
		t.Errorf("%d emails with the invoice", n)
	}
	m.later("13 days")
	if n := m.mails("Invoice T-000001 is due on"); n != 1 {
		t.Errorf("%d reminders before the day, want 1", n)
	}
	m.later("3 days")
	m.expect("grace")
	if n := m.mails("Invoice T-000001 is late"); n != 1 {
		t.Errorf("%d reminders after the day, want 1", n)
	}
	m.choose("Complete", "monthly").wantCode(409, "PAY_FIRST")

	// Half of it is not enough. The same transfer cannot be entered twice.
	m.pay(8000, "UTR 1").want(201)
	m.pay(8000, " utr 1 ").wantCode(409, "ALREADY_ENTERED")
	if got := m.expect("grace"); got.OpenMinor != 12000 {
		t.Errorf("%d is open", got.OpenMinor)
	}
	m.later("15 days")
	m.expect("suspended")
	// A month in which they could only read is not billed.
	m.later("40 days")
	if n := len(m.invoices()); n != 1 {
		t.Errorf("%d invoices while suspended, want 1", n)
	}
	m.mails("")
	m.pay(15000, "UTR 2").want(201)
	m.work()
	got = m.expect("active")
	bills = m.invoices()
	if len(bills) != 2 || bills[1].OpenMinor != 0 || bills[0].TotalMinor != 20000 || bills[0].PaidMinor != 3000 || got.OpenMinor != 17000 {
		t.Fatalf("what was left did not pay for the new month: %+v", bills)
	}
	if n := m.mails("works again"); n != 1 {
		t.Errorf("%d notices that it works again", n)
	}

	// A wrong entry is taken back, and both invoices are open again. The first is late since long ago.
	pays := data[[]subscription.Payment](m.seller.do("GET", m.ours("/payments"), nil).want(200))
	if len(pays) != 2 || pays[0].LeftMinor != 0 || pays[0].Reference != "UTR 2" {
		t.Fatalf("the payments are %+v", pays)
	}
	cancel := "/platform/payments/" + pays[0].ID.String() + "/cancel"
	m.seller.do("POST", cancel, object{"reason": " "}).want(422)
	m.seller.do("POST", cancel, object{"reason": "Belongs to another customer"}).want(204)
	m.seller.do("POST", cancel, object{"reason": "Again"}).wantCode(409, "INVALID_TRANSITION")
	if got := m.expect("suspended"); got.OpenMinor != 32000 {
		t.Errorf("%d is open, want 32000", got.OpenMinor)
	}
}

func TestLargerAndSmallerPlans(t *testing.T) {
	t.Parallel()
	m := newShop(t)
	member := m.societyPerson("sam", m.tenant, m.lake, "society_admin", "hr_manager")
	office := m.signIn(member)
	m.choose("Basic", "monthly").want(204)
	m.later("31 days")
	m.expect("active")
	office.do("GET", "/societies/"+m.lake.String()+"/employees", nil).wantCode(403, "NOT_IN_PLAN")

	// More starts at once, for the days that are left and only for the difference.
	offers := m.now().Offers
	i := slices.IndexFunc(offers, func(o subscription.Offer) bool { return o.Name == "Complete" && o.Term == "monthly" })
	if offers[i].Starts != "now" || len(offers[i].Loses) != 0 || offers[i].MonthlyMinor != 30000 {
		t.Errorf("the offer is %+v", offers[i])
	}
	m.choose("Complete", "monthly").want(204)
	bills := m.invoices()
	if len(bills) != 2 || bills[0].Kind != "larger_plan" || bills[0].TotalMinor != 20000 {
		t.Fatalf("the difference is %+v", bills[0])
	}
	office.do("GET", "/societies/"+m.lake.String()+"/employees", nil).want(200)
	m.exec(`INSERT INTO hr.employees (tenant_id, society_id, number, name, job_title, kind, joined_on, created_by) VALUES ($1, $2, 1, 'Gopal', 'Gardener', 'full_time', '2020-01-01', $3)`, m.tenant, m.lake, member.ID)

	// Less comes with the next period. What was entered can still be read then.
	m.choose("Standard", "monthly").want(204)
	if got := m.now(); *got.PlanName != "Complete" || *got.NextPlanName != "Standard" || len(m.invoices()) != 2 {
		t.Errorf("a smaller plan starts at once: %+v", got)
	}
	// Choosing the plan that one has takes that back.
	m.choose("Complete", "monthly").want(204)
	if got := m.now(); got.NextPlanName != nil {
		t.Errorf("still changes to %s", *got.NextPlanName)
	}
	m.choose("Standard", "monthly").want(204)
	m.pay(100000, "UTR 3").want(201)
	m.later("1 month")
	got := m.expect("active")
	access := map[string]string{}
	for _, p := range got.Parts {
		access[p.Code] = p.Access
	}
	if *got.PlanName != "Standard" || access["staff"] != "read" || access["clubs"] != "none" || access["accounts"] != "full" {
		t.Errorf("after the change it has %v", access)
	}
	office.do("GET", "/societies/"+m.lake.String()+"/employees", nil).want(200)
	office.do("POST", "/societies/"+m.lake.String()+"/employees", object{}).wantCode(403, "NOT_IN_PLAN")
	if bills := m.invoices(); len(bills) != 3 || bills[0].TotalMinor != 20000 || bills[0].OpenMinor != 0 {
		t.Errorf("the next month costs %+v", bills[0])
	}
}

func TestUnitsAddedInAYear(t *testing.T) {
	t.Parallel()
	m := newShop(t)
	m.choose("Basic", "yearly").want(204)
	m.later("31 days")
	if bills := m.invoices(); len(bills) != 1 || bills[0].TotalMinor != 12*9000 {
		t.Fatalf("a year costs %+v", bills)
	}
	m.pay(12*9000, "UTR 1").want(201)
	m.units(m.lake, 11, 15)
	m.later("1 day")
	if n := len(m.invoices()); n != 1 {
		t.Errorf("%d invoices before the month is over, want 1", n)
	}
	m.later("1 month")
	bills := m.invoices()
	if len(bills) != 2 || bills[0].Kind != "added_units" || bills[0].TotalMinor != 11*5*900 {
		t.Fatalf("five more units for eleven months cost %+v", bills[0])
	}
	m.later("1 month")
	if n := len(m.invoices()); n != 2 {
		t.Errorf("the same units were billed again: %d invoices", n)
	}
	// Prices that change count from the next period.
	m.price("Basic", "yearly", 5000, 0)
	m.pay(11*5*900, "UTR 2").want(201)
	m.later("11 months")
	if bills := m.invoices(); len(bills) != 3 || bills[0].TotalMinor != 12*15*5000 {
		t.Errorf("the second year costs %+v", bills[0])
	}
}

// TestUsageAndInvoicesAgree adds everything up again from the units themselves.
func TestUsageAndInvoicesAgree(t *testing.T) {
	t.Parallel()
	m := newShop(t)
	palm := m.society(m.tenant, "palm")
	m.units(palm, 1, 2)
	m.choose("Basic", "monthly").want(204)
	m.later("31 days")
	// Two units cost less than the minimum of a society.
	bills := m.invoices()
	if len(bills) != 1 || bills[0].TotalMinor != 10000+5000 {
		t.Fatalf("two societies cost %+v", bills)
	}
	detail := data[subscription.InvoiceDetail](m.admin.do("GET", "/subscription-invoices/"+bills[0].ID.String(), nil).want(200))
	if len(detail.Lines) != 2 || detail.Lines[0].Units != 10 || detail.Lines[1].Units != 2 || detail.Lines[1].MonthlyMinor != 5000 || detail.HowToPay != "Test Bank, account 1" {
		t.Errorf("the lines are %+v", detail.Lines)
	}
	m.pay(15000, "UTR 1").want(201)
	m.units(palm, 3, 9)
	m.later("1 month")
	usage := data[subscription.Usage](m.admin.do("GET", "/tenants/"+m.tenant.String()+"/usage", nil).want(200))
	if len(usage.Societies) != 2 || usage.Societies[0].Units != 10 || usage.Societies[1].Units != 9 || len(usage.Months) < 2 || usage.Months[0].Units != 19 {
		t.Errorf("the usage is %+v", usage)
	}
	if wrong := scalar[int](m.env, `SELECT count(*) FROM platform.subscription_invoice_lines l
		LEFT JOIN platform.usage_counters u ON u.society_id = l.society_id AND u.day = l.counted_on WHERE u.units IS DISTINCT FROM l.units`); wrong != 0 {
		t.Errorf("%d lines ask for other units than were counted", wrong)
	}
	if n := scalar[int](m.env, `SELECT sum(units)::int FROM platform.usage_counters WHERE day = (SELECT max(day) FROM platform.usage_counters)`); n !=
		scalar[int](m.env, `SELECT count(*) FROM property.units WHERE status = 'active'`) {
		t.Errorf("%d units were counted", n)
	}
	if got := scalar[int64](m.env, `SELECT sum(total_minor)::bigint FROM platform.subscription_bills`); got != 15000+19000 {
		t.Errorf("%d was billed in all, want 34000", got)
	}

	// Sent again with the units of the day, or let off. Either way nothing is billed twice.
	last := m.invoices()[0]
	m.units(palm, 10, 10)
	m.later("1 day")
	cancel := "/platform/invoices/" + last.ID.String() + "/cancel"
	m.seller.do("POST", cancel, object{"reason": "Wrong address", "replace": true}).want(204)
	m.seller.do("POST", cancel, object{"reason": "Wrong address", "replace": true}).wantCode(409, "INVALID_TRANSITION")
	bills = m.invoices()
	if len(bills) != 3 || bills[0].TotalMinor != 20000 || !bills[1].Cancelled || bills[1].OpenMinor != 0 || bills[0].CoversFrom != bills[1].CoversFrom {
		t.Fatalf("the one in its place is %+v", bills[0])
	}
	m.seller.do("POST", "/platform/invoices/"+bills[0].ID.String()+"/cancel", object{"reason": "A gift", "replace": false}).want(204)
	m.later("1 day")
	if got := m.expect("active"); got.OpenMinor != 0 || len(m.invoices()) != 3 {
		t.Errorf("what was let off is billed again: %+v", m.invoices()[0])
	}
}

func TestResellerPaysForItsCustomers(t *testing.T) {
	t.Parallel()
	m := newShop(t)
	partner := scalar[uuid.UUID](m.env, `INSERT INTO platform.tenants (code, name, tenant_type, status, timezone, default_currency)
		VALUES ('partner', 'Partner', 'reseller', 'active', 'Asia/Kolkata', 'INR') RETURNING id`)
	other := m.env.tenant("other")
	m.seller.do("PUT", m.ours("/reseller"), object{"reseller_id": other}).want(422)
	m.seller.do("PUT", m.ours("/reseller"), object{"reseller_id": partner}).want(204)

	ravi := m.signIn(m.tenantPerson("ravi", partner, "tenant_admin"))
	ravi.enter("tenant", &partner, nil).want(200)
	list := "/tenants/" + partner.String() + "/customers"
	if got := data[[]subscription.Customer](ravi.do("GET", list, nil).want(200)); len(got) != 1 || got[0].Name != "acme" {
		t.Errorf("the customers are %+v", got)
	}
	// The customer sees what it has, but no price, and does not choose.
	if got := m.now(); got.MayChoose || len(got.Offers) != 0 || *got.ResellerName != "Partner" || len(got.Parts) == 0 {
		t.Errorf("the customer sees %+v", got)
	}
	m.choose("Basic", "monthly").wantCode(409, "RESELLER_CHOOSES")
	ravi.do("GET", list+"/"+other.String()+"/subscription", nil).want(404)
	m.admin.do("GET", "/tenants/"+m.tenant.String()+"/customers/"+m.tenant.String()+"/subscription", nil).want(404)
	path := list + "/" + m.tenant.String() + "/subscription"
	ravi.do("PUT", path, object{"plan_id": m.plans["Basic"], "term": "monthly", "version": 99}).wantCode(409, "STALE_VERSION")
	ravi.do("PUT", path, object{"plan_id": m.plans["Basic"], "term": "monthly", "version": data[subscription.Subscription](ravi.do("GET", path, nil).want(200)).Version}).want(204)
	m.mails("")
	m.later("31 days")
	if n := len(m.invoices()); n != 0 {
		t.Errorf("the customer sees %d invoices", n)
	}
	bills := data[[]subscription.Invoice](ravi.do("GET", "/tenants/"+partner.String()+"/subscription-invoices", nil).want(200))
	if len(bills) != 1 || bills[0].PayerName != "Partner" || bills[0].CustomerName != "acme" || bills[0].TotalMinor != 10000 {
		t.Fatalf("the reseller gets %+v", bills)
	}
	m.admin.do("GET", "/subscription-invoices/"+bills[0].ID.String(), nil).want(404)
	if to := m.mail.messages; len(to) != 1 || to[0].To != "ravi@example.com" {
		t.Errorf("the invoice went to %+v", to)
	}
	// If the reseller does not pay, the customer is told as well, but not how much.
	m.mails("")
	m.later("30 days")
	m.expect("grace")
	told := map[string]string{}
	for _, x := range m.mail.messages {
		told[x.To] += x.Subject + "\n" + x.Text
	}
	if !strings.Contains(told["tara@example.com"], "can only be read after") || strings.Contains(told["tara@example.com"], "INR") || !strings.Contains(told["ravi@example.com"], "is late") {
		t.Errorf("they were told %v", told)
	}
	m.seller.do("POST", "/platform/tenants/"+partner.String()+"/payments", object{"amount_minor": 10000, "received_on": "2026-01-05", "reference": "P 1"}).want(201)
	m.expect("active")
}

func TestChangingAPlan(t *testing.T) {
	t.Parallel()
	m := newShop(t)
	m.choose("Basic", "monthly").want(204)
	m.later("31 days")
	path := "/platform/plans/" + m.plans["Basic"].String()
	in := object{"name": "Basic", "description": "Less", "modules": []string{"clubs"}, "version": 1}
	m.seller.do("PUT", path, in).want(422)
	in["modules"] = []string{"documents"}
	m.seller.do("PUT", path, in).want(204)
	m.seller.do("PUT", path, in).wantCode(409, "STALE_VERSION")
	has := func(code string) string {
		got := m.now().Parts
		return got[slices.IndexFunc(got, func(p subscription.Part) bool { return p.Code == code })].Access
	}
	// They have what was added at once, and keep what they have paid for.
	if has("documents") != "full" || has("gate") != "full" {
		t.Errorf("documents: %s, gate: %s", has("documents"), has("gate"))
	}
	m.pay(10000, "UTR 1").want(201)
	m.later("1 month")
	if has("gate") != "none" || has("core") != "full" {
		t.Errorf("in the next period gate: %s", has("gate"))
	}

	billing := m.signIn(m.platformPerson("bill", "platform_billing"))
	billing.do("GET", "/platform/plans", nil).want(200)
	billing.do("PUT", path, in).want(403)
	billing.do("PUT", m.ours("/trial"), object{"ends_on": "2027-12-31", "reason": "x"}).wantCode(409, "INVALID_TRANSITION")
}

func TestPricesNeedASeller(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.tenant("acme")
	c := e.signIn(e.platformPerson("sue", "platform_super_admin"))
	plan := data[subscription.Catalogue](c.do("GET", "/platform/plans", nil).want(200)).Plans[0]
	if len(plan.Prices) != 0 {
		t.Errorf("there is a price that nobody entered: %+v", plan.Prices)
	}
	in := object{"currency": "INR", "term": "monthly", "unit_minor": 100, "minimum_minor": 0}
	c.do("POST", "/platform/plans/"+plan.ID.String()+"/prices", in).wantCode(409, "BILLING_NOT_SET_UP")
	c.do("POST", "/platform/plans/"+plan.ID.String()+"/prices", with(in, object{"unit_minor": -1})).want(422)
}

// TestWorkWaitsForAPart checks that reminders of a part that an account cannot use are kept until it can.
func TestWorkWaitsForAPart(t *testing.T) {
	t.Parallel()
	m := newShop(t)
	m.exec(`UPDATE platform.subscription_entitlements SET access = 'read' WHERE module = 'accounts' AND tenant_id = $1`, m.tenant)
	const kind = "test.reminder"
	done := 0
	m.jobs.Handlers[kind] = outbox.Handler{Part: "accounts", Run: func(contextT, *dbgen.Queries, dbgen.IntegrationsOutboxEvent) error { done++; return nil }}
	m.exec(`INSERT INTO integrations.outbox_events (tenant_id, aggregate_type, aggregate_id, event_type) VALUES ($1, 'bill', gen_random_uuid(), $2)`, m.tenant, kind)
	m.work()
	held := func() int {
		return scalar[int](m.env, `SELECT count(*) FROM integrations.outbox_events WHERE event_type = $1 AND held AND processed_at IS NULL`, kind)
	}
	if held() != 1 || done != 0 {
		t.Errorf("%d events wait, want 1, and %d are done", held(), done)
	}
	m.choose("Standard", "monthly").want(204)
	m.later("31 days")
	if held() != 0 || done != 1 {
		t.Error("it still waits although the plan includes accounts")
	}
}
