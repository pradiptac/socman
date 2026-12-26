package tests

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

type offerView struct {
	Report    string
	Club      *string
	ClubID    *uuid.UUID `json:"club_id"`
	CanExport bool       `json:"can_export"`
	Monthly   bool
}

type reportView struct {
	Name, Place, From, Until, Currency string
	Columns                            []struct{ Name, Kind string }
	Rows                               [][]any
	Totals                             []any
}

type exportView struct {
	ID        uuid.UUID
	Status    string
	Lines     *int
	ExpiresAt *time.Time `json:"expires_at"`
}

// offers returns the reports of a person: with a star when they may not take a file, and with the club.
func offers(c *client, society uuid.UUID) string {
	out := []string{}
	for _, o := range data[struct{ Items []offerView }](c.do("GET", "/societies/"+society.String()+"/reports", nil).want(200)).Items {
		name := o.Report
		if !o.CanExport {
			name += "*"
		}
		if o.Club != nil {
			name += "@" + *o.Club
		}
		out = append(out, name)
	}
	return strings.Join(out, " ")
}

// row finds a line by what stands in a column.
func (r reportView) row(column int, value string) []any {
	for _, cells := range r.Rows {
		if cells[column] == value {
			return cells
		}
	}
	return nil
}

func TestReportsShowTheBooks(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	last := h.start.AddDate(0, 4, 0)
	h.limit(100_000)
	h.charge("Maintenance", 10000)
	h.send(h.prepare(4))
	h.pay(h.a2, 12500, last.AddDate(0, 0, 4), object{"payer": "Ned", "method": "upi"})
	h.accountant.do("POST", h.of("expenses"), object{"paid_on": iso(last), "payee": "=cmd()", "description": "Bulbs", "account_id": h.account["5300"], "money_account_id": h.cash, "method": "cash", "amount_minor": 45050}).want(201)
	show := func(c *client, name string) reportView {
		t.Helper()
		return data[reportView](c.do("GET", h.in("reports/"+name+"?from="+iso(last)+"&until="+iso(last.AddDate(0, 1, -1))), nil).want(200))
	}

	dues := show(h.accountant, "dues")
	if omana := dues.row(0, "A-101"); dues.From != iso(h.today) || len(dues.Rows) != 2 || omana[1] != "Omana" || omana[7] != 10000.0 || dues.row(0, "A-102")[8] != 2500.0 || dues.Totals[7] != 10000.0 {
		t.Errorf("dues: %+v", dues)
	}
	in := show(h.accountant, "collection")
	if len(in.Rows) != 1 || in.Rows[0][0] != iso(last) || in.Rows[0][1] != 2.0 || in.Rows[0][2] != 20000.0 || in.Rows[0][4] != 12500.0 || in.Rows[0][6] != 12500.0 {
		t.Errorf("collection: %+v", in)
	}
	spent := show(h.president, "expenses")
	if len(spent.Rows) != 1 || spent.Rows[0][0] != "5300" || spent.Rows[0][2] != 45050.0 || spent.Totals[2] != 45050.0 {
		t.Errorf("expenses: %+v", spent)
	}
	if budget := show(h.president, "budget"); budget.row(0, "5300")[3] != 45050.0 || budget.row(0, "5300")[2] != nil {
		t.Errorf("budget: %+v", budget)
	}
	if paid := show(h.accountant, "vendor_payments"); len(paid.Rows) != 0 || paid.Totals != nil {
		t.Errorf("vendor payments: %+v", paid)
	}

	at := h.in("reports/expenses")
	h.accountant.do("GET", at+"?from=2026-13-01", nil).want(400)
	h.accountant.do("GET", at+"?from=2026-02-01&until=2026-01-01", nil).want(400)
	h.accountant.do("GET", at+"?from=2024-01-01&until=2026-01-01", nil).want(400)
	h.accountant.do("GET", at+"?club_id=x", nil).want(404)
	h.accountant.do("GET", h.in("reports/secrets"), nil).want(404)
	h.omana.do("GET", at, nil).want(403)
}

func TestEveryReportNeedsItsPermission(t *testing.T) {
	t.Parallel()
	h := newLounge(t)
	staff := func(name, role string) *client {
		return h.signIn(h.societyPerson(name, h.tenant, h.society, role))
	}
	for name, tc := range map[string]struct {
		c    *client
		want string
	}{
		"resident":      {h.asha, ""},
		"president":     {staff("priya", "president"), "dues* collection* expenses* budget* vendor_payments* tax_on_bills* withheld_tax* deadlines requests_by_kind requests_by_building place_use"},
		"accountant":    {staff("anil", "accountant"), "dues collection expenses budget vendor_payments tax_on_bills withheld_tax place_use"},
		"employee":      {staff("emma", "employee"), ""},
		"technician":    {staff("tom", "technician"), ""},
		"hr":            {staff("hari", "hr_manager"), "attendance"},
		"club manager":  {h.manager, "expenses@Lake Club budget@Lake Club vendor_payments@Lake Club withheld_tax@Lake Club attendance@Lake Club club_use@Lake Club"},
		"club desk":     {h.desk, "club_use@Lake Club"},
		"club accounts": {h.keeper, "expenses@Lake Club budget@Lake Club vendor_payments@Lake Club withheld_tax@Lake Club club_use@Lake Club"},
	} {
		if got := offers(tc.c, h.society); got != tc.want {
			t.Errorf("%s: %s\nwant %s", name, got, tc.want)
		}
		// What the list leaves out does not open either, neither as a page nor as a file nor each month.
		for _, club := range []*uuid.UUID{nil, &h.club} {
			for _, report := range []string{"dues", "collection", "expenses", "budget", "vendor_payments", "tax_on_bills", "withheld_tax", "visitors", "deadlines", "requests_by_kind", "requests_by_building", "place_use", "attendance", "club_use"} {
				full, query := report, ""
				if club != nil {
					full, query = report+"@Lake Club", "?club_id="+club.String()
				}
				fields := strings.Fields(strings.ReplaceAll(tc.want, "Lake Club", "Lake_Club"))
				full = strings.ReplaceAll(full, "Lake Club", "Lake_Club")
				starred := strings.Replace(full, report, report+"*", 1)
				reads, takes := slices.Contains(fields, full) || slices.Contains(fields, starred), slices.Contains(fields, full)
				page := tc.c.do("GET", "/societies/"+h.society.String()+"/reports/"+report+query, nil).status
				monthly := tc.c.do("PUT", "/societies/"+h.society.String()+"/report-subscriptions", object{"report": report, "club_id": club, "monthly": true}).status
				file := tc.c.do("POST", "/societies/"+h.society.String()+"/report-exports", object{"report": report, "club_id": club}).status
				if (page == 200) != reads || (monthly == 204) != reads || (file == 201) != takes {
					t.Errorf("%s, %s: page %d, monthly %d, file %d", name, full, page, monthly, file)
				}
			}
		}
	}
	// Reports of another society do not exist.
	other := h.env.society(h.tenant, "palm")
	h.admin.do("GET", "/societies/"+other.String()+"/reports", nil).want(404)
	h.admin.do("GET", "/societies/"+other.String()+"/reports/visitors", nil).want(404)
	h.admin.do("POST", "/societies/"+other.String()+"/report-exports", object{"report": "visitors"}).want(404)
}

func TestReportsAboutPeopleAndWork(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	h.records(h.tenant, h.society, h.boss)
	h.exec(`UPDATE security.visits SET status = 'inside', entered_at = now(), entry_gate_id = (SELECT id FROM security.gates), party_size = 3`)
	show := func(name string) reportView {
		return data[reportView](h.admin.do("GET", h.at+"/reports/"+name, nil).want(200))
	}
	if r := show("visitors"); r.Totals[2] != 1.0 || r.Totals[6] != 3.0 || r.Rows[len(r.Rows)-1][6] != 3.0 {
		t.Errorf("visitors: %+v", r)
	}
	if r := show("deadlines"); len(r.Rows) != 1 || r.Rows[0][0] != "Plumbing" || r.Rows[0][1] != 1.0 || r.Rows[0][6] != 1.0 || r.Rows[0][7] != 0.0 {
		t.Errorf("deadlines: %+v", r)
	}
	if r := show("attendance"); len(r.Columns) != 6 {
		t.Errorf("attendance: %+v", r)
	}
	if body := string(h.admin.do("GET", h.at+"/reports/visitors", nil).body); strings.Contains(body, "Courier") {
		t.Error("the report names a visitor")
	}
}

func TestFilesOfReports(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	h.accountant.do("POST", h.of("accounts"), object{"code": "5999", "name": "=SUM(A1)", "type": "expense"}).want(201)
	odd := scalar[uuid.UUID](h.env, `SELECT id FROM finance.accounts WHERE code = '5999'`)
	h.exec(`UPDATE finance.books SET own_entry_limit_minor = 100000`) // An expense above the limit would wait.
	h.accountant.do("POST", h.of("expenses"), object{"paid_on": iso(h.today), "payee": "Shop", "description": "Bulbs", "account_id": odd, "money_account_id": h.cash, "method": "cash", "amount_minor": 45050}).want(201)
	at := h.in("report-exports")
	list := func(c *client) []exportView {
		return data[struct{ Items []exportView }](c.do("GET", at, nil).want(200)).Items
	}
	ask := object{"report": "expenses", "from": iso(h.today), "until": iso(h.today)}
	h.president.do("POST", at, ask).want(403)
	h.accountant.header.Set("Idempotency-Key", "once")
	first := data[created](h.accountant.do("POST", at, ask).want(201)).ID
	if again := data[created](h.accountant.do("POST", at, ask).want(201)).ID; again != first {
		t.Error("asking twice made two files")
	}
	h.accountant.header.Del("Idempotency-Key")
	open := "/report-exports/" + first.String() + "/download-url"
	h.accountant.do("GET", open, nil).wantCode(409, "NOT_READY")
	h.work()
	if got := list(h.accountant); len(got) != 1 || got[0].Status != "ready" || *got[0].Lines != 1 || time.Until(*got[0].ExpiresAt) < 6*24*time.Hour {
		t.Fatalf("the list: %+v", got)
	}
	// Only for who asked, even if others may see the report.
	if len(list(h.treasurer)) != 0 {
		t.Error("another person sees the file")
	}
	h.treasurer.do("GET", open, nil).want(404)

	l := data[link](h.accountant.do("GET", open, nil).want(200))
	answer, err := http.Get(l.URL)
	must(t, err)
	body, err := io.ReadAll(answer.Body)
	must(t, err)
	_ = answer.Body.Close()
	want := "\uFEFFAccount,Name,Spent (INR)\n5999,'=SUM(A1),450.50\nTotal,,450.50\n"
	if string(body) != want || l.FileName != "expenses-"+iso(h.today)+"-"+iso(h.today)+".csv" {
		t.Errorf("%s holds %q", l.FileName, body)
	}
	for action, n := range map[string]int{"reporting.export.request": 1, "reporting.export.download": 1} {
		if got := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE action = $1 AND outcome = 'success' AND actor_user_id = $2`, action, h.accountantPerson.ID); got != n {
			t.Errorf("%s was recorded %d times", action, got)
		}
	}

	// Someone who loses the permission gets neither the file that is there nor the one under way.
	second := data[created](h.accountant.do("POST", at, ask).want(201)).ID
	h.exec(`DELETE FROM iam.role_assignments WHERE user_id = $1`, h.accountantPerson.ID)
	h.role(h.accountantPerson, "secretary", "society", &h.tenant, &h.society, nil)
	h.accountant.do("GET", open, nil).want(403)
	h.work()
	if got := list(h.accountant); len(got) != 2 || got[0].ID != second || got[0].Status != "refused" {
		t.Errorf("the second file: %+v", got)
	}
	h.exec(`DELETE FROM iam.role_assignments WHERE user_id = $1`, h.accountantPerson.ID)
	h.role(h.accountantPerson, "accountant", "society", &h.tenant, &h.society, nil)
	h.accountant.do("GET", "/report-exports/"+second.String()+"/download-url", nil).wantCode(409, "EXPIRED")

	// After a week the file goes, and the record stays.
	h.exec(`UPDATE reporting.exports SET expires_at = now() - interval '1 second' WHERE id = $1`, first)
	h.accountant.do("GET", open, nil).wantCode(409, "EXPIRED")
	must(t, h.db.SystemTx(t.Context(), func(q queries) error { return h.jobs.Sweep(t.Context(), q) }))
	gone, err := http.Get(l.URL)
	must(t, err)
	_ = gone.Body.Close()
	if gone.StatusCode != 404 {
		t.Errorf("the storage answers %d", gone.StatusCode)
	}

	// A storage that fails is tried again, and then the person is told.
	third := data[created](h.accountant.do("POST", at, ask).want(201)).ID
	h.exec(`UPDATE reporting.exports SET from_day = '0001-01-01' WHERE id = $1`, third)
	h.exec(`UPDATE integrations.outbox_events SET dead_lettered_at = now() WHERE aggregate_id = $1`, third)
	if got := list(h.accountant); got[0].Status != "failed" {
		t.Errorf("the third file: %+v", got[0])
	}
}

func TestMonthlyReports(t *testing.T) {
	t.Parallel()
	h := newTill(t)
	at := h.in("report-subscriptions")
	ask := object{"report": "expenses", "monthly": true}
	h.omana.do("PUT", at, ask).want(403)
	for range 2 {
		h.accountant.do("PUT", at, ask).want(204)
	}
	h.accountant.do("PUT", at, object{"report": "dues", "monthly": true}).want(204)
	h.accountant.do("PUT", at, object{"report": "dues", "monthly": false}).want(204)
	if n := scalar[int](h.env, `SELECT count(*) FROM reporting.subscriptions`); n != 1 {
		t.Fatalf("%d are wanted each month", n)
	}
	first := h.today.AddDate(0, 0, 1-h.today.Day())
	next := func() {
		h.exec(`UPDATE integrations.outbox_events SET available_at = now() WHERE processed_at IS NULL AND event_type = 'reporting.monthly'`)
		h.work()
	}
	waiting := func() int {
		return scalar[int](h.env, `SELECT count(*) FROM integrations.outbox_events WHERE processed_at IS NULL AND event_type = 'reporting.monthly' AND available_at = $1`,
			first.AddDate(0, 1, 0).Add(150*time.Minute)) // Eight o'clock in India.
	}
	if waiting() != 2 {
		t.Error("nothing is planned for the first of the month")
	}
	next()
	path := "/reports/expenses?from=" + iso(first.AddDate(0, -1, 0)) + "&until=" + iso(first.AddDate(0, 0, -1))
	if list := inbox(h.accountant); len(list) != 1 || list[0].Path != path || list[0].Title != "Your monthly report is there: Expenses" {
		t.Errorf("the message: %+v", list)
	}
	mails := h.mail.to("anil@example.com")
	if len(mails) != 1 || !strings.Contains(mails[0], "http://app.test"+path+"&society="+h.society.String()) {
		t.Errorf("the email: %q", mails)
	}
	h.accountant.do("GET", "/societies/"+h.society.String()+path, nil).want(200)
	if waiting() != 1 {
		t.Error("the next month is not planned")
	}

	h.exec(`DELETE FROM iam.role_assignments WHERE user_id = $1`, h.accountantPerson.ID)
	next()
	if n := scalar[int](h.env, `SELECT (SELECT count(*) FROM reporting.subscriptions) + (SELECT count(*) FROM communications.notifications)`); n != 1 {
		t.Errorf("after losing the role: %d", n)
	}
}
