package maintenance

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// Priorities.
const (
	normal    = "normal"
	urgent    = "urgent"
	emergency = "emergency"
)

const active = "active"

// Policy says how soon a request of one priority is answered and solved.
type Policy struct {
	Priority string `json:"priority"`
	// AroundTheClock counts nights, Sundays and holidays too.
	AroundTheClock bool   `json:"around_the_clock"`
	Reply          Target `json:"reply"`
	Resolve        Target `json:"resolve"`
	// Manager and Committee say how long after a missed deadline they hear of it. The team hears at once.
	Manager   Target `json:"manager"`
	Committee Target `json:"committee"`
}

type Holiday struct {
	Day  pgtype.Date `json:"day"`
	Name string      `json:"name"`
}

// Settings are the working hours and deadlines of a society.
type Settings struct {
	// Weekdays are ISO days, 1 for Monday. The minutes count from midnight.
	Weekdays    []int16   `json:"weekdays"`
	FromMinute  int16     `json:"from_minute"`
	UntilMinute int16     `json:"until_minute"`
	Holidays    []Holiday `json:"holidays"`
	Policies    []Policy  `json:"policies"`
	// AutoAssign gives new requests to whoever of the team has the least open work.
	AutoAssign bool  `json:"auto_assign"`
	Version    int32 `json:"version"`
}

// defaults hold until a society chooses its own. The owner approved the times on 2026-12-25.
func defaults() Settings {
	return Settings{
		Weekdays: []int16{1, 2, 3, 4, 5, 6}, FromMinute: 9 * 60, UntilMinute: 18 * 60, Holidays: []Holiday{}, AutoAssign: true,
		Policies: []Policy{
			{emergency, true, Target{1, hours}, Target{4, hours}, Target{1, hours}, Target{4, hours}},
			{urgent, false, Target{4, hours}, Target{1, days}, Target{4, hours}, Target{2, days}},
			{normal, false, Target{1, days}, Target{5, days}, Target{1, days}, Target{3, days}},
		},
	}
}

func loadSettings(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID) (Settings, error) {
	out := defaults()
	r, err := q.GetMaintenanceSettings(ctx, societyID)
	if database.IsNoRows(err) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.Weekdays, out.FromMinute, out.UntilMinute, out.AutoAssign, out.Version = r.Weekdays, r.FromMinute, r.UntilMinute, r.AutoAssign, r.Version
	free, err := q.ListHolidays(ctx, societyID)
	if err != nil {
		return out, err
	}
	out.Holidays = httpx.Convert(free, func(h dbgen.ListHolidaysRow) Holiday { return Holiday(h) })
	policies, err := q.ListSLAPolicies(ctx, societyID)
	for _, r := range policies {
		i := slices.IndexFunc(out.Policies, func(p Policy) bool { return p.Priority == r.Priority })
		out.Policies[i] = Policy{
			r.Priority, r.AroundTheClock,
			Target{r.ReplyAmount, r.ReplyUnit},
			Target{r.ResolveAmount, r.ResolveUnit},
			Target{r.ManagerAmount, r.ManagerUnit},
			Target{r.CommitteeAmount, r.CommitteeUnit},
		}
	}
	return out, err
}

func (s Settings) calendar(timezone string) (calendar, error) {
	loc, err := time.LoadLocation(timezone)
	c := calendar{loc: loc, weekdays: s.Weekdays, from: s.FromMinute, until: s.UntilMinute, holidays: map[string]bool{}}
	for _, h := range s.Holidays {
		c.holidays[h.Day.Time.Format(time.DateOnly)] = true
	}
	return c, err
}

func (s Settings) policy(priority string) Policy {
	return s.Policies[slices.IndexFunc(s.Policies, func(p Policy) bool { return p.Priority == priority })]
}

// deadlines returns when a request that counts from t has to be answered and solved.
func (s Settings) deadlines(c calendar, priority string, t time.Time) (reply, resolve time.Time) {
	p := s.policy(priority)
	return c.after(t, p.Reply, p.AroundTheClock), c.after(t, p.Resolve, p.AroundTheClock)
}

func (s *Service) Settings(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out Settings, err error) {
	err = s.inSociety(ctx, p, societyID, authorization.MaintenanceManage, func(q *dbgen.Queries, _ dbgen.PlatformSociety, _ authorization.Resource) error {
		out, err = loadSettings(ctx, q, societyID)
		return err
	})
	return out, err
}

func (in *Settings) check(timezone string) error {
	var v validate.Validator
	slices.Sort(in.Weekdays)
	in.Weekdays = slices.Compact(in.Weekdays)
	v.Check(len(in.Weekdays) > 0, "weekdays", "Choose at least one day.")
	v.Check(!slices.ContainsFunc(in.Weekdays, func(d int16) bool { return d < 1 || d > 7 }), "weekdays", "Choose days from Monday to Sunday.")
	v.Check(in.FromMinute >= 0 && in.UntilMinute <= 1440 && in.UntilMinute > in.FromMinute, "until_minute", "Choose an end after the start.")
	v.Check(len(in.Holidays) <= 100, "holidays", "Enter at most 100 days.")
	seen := map[time.Time]bool{}
	for i := range in.Holidays {
		h := &in.Holidays[i]
		h.Name = strings.TrimSpace(h.Name)
		v.Date("holidays", h.Day)
		v.Text("holidays", h.Name, 80)
		v.Check(!seen[h.Day.Time], "holidays", "Enter each day once.")
		seen[h.Day.Time] = true
	}
	given := []string{}
	for _, policy := range in.Policies {
		given = append(given, policy.Priority)
		for _, target := range []Target{policy.Reply, policy.Resolve, policy.Manager, policy.Committee} {
			v.OneOf("policies", target.Unit, hours, days)
			v.Check(target.Amount >= 1 && target.Amount <= 365, "policies", "Enter a time from 1 to 365.")
		}
	}
	slices.Sort(given)
	v.Check(slices.Equal(given, []string{emergency, normal, urgent}), "policies", "Enter the times for each priority once.")
	if err := v.Err(); err != nil {
		return err
	}
	c, err := in.calendar(timezone)
	if err != nil {
		return err
	}
	start, _ := c.open(time.Now())
	for _, policy := range in.Policies {
		reply, resolve := in.deadlines(c, policy.Priority, start)
		v.Check(!resolve.Before(reply), "policies", "Solving a request cannot be due before the first reply.")
		v.Check(!c.after(start, policy.Committee, policy.AroundTheClock).Before(c.after(start, policy.Manager, policy.AroundTheClock)), "policies",
			"The committee cannot hear of it before the manager.")
	}
	return v.Err()
}

// SetSettings replaces them. Requests that are already open keep their deadlines.
func (s *Service) SetSettings(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in Settings) error {
	return s.inSociety(ctx, p, societyID, authorization.MaintenanceManage, func(q *dbgen.Queries, society dbgen.PlatformSociety, at authorization.Resource) error {
		if err := in.check(society.Timezone); err != nil {
			return err
		}
		n, err := q.SaveMaintenanceSettings(ctx, dbgen.SaveMaintenanceSettingsParams{
			TenantID: at.TenantID, SocietyID: societyID, Weekdays: in.Weekdays, FromMinute: in.FromMinute, UntilMinute: in.UntilMinute,
			AutoAssign: in.AutoAssign, Version: in.Version,
		})
		if err := one(n, err); err != nil {
			return err
		}
		if err := q.ClearHolidays(ctx, societyID); err != nil {
			return err
		}
		for _, h := range in.Holidays {
			if err := q.AddHoliday(ctx, dbgen.AddHolidayParams{TenantID: at.TenantID, SocietyID: societyID, Day: h.Day, Name: h.Name}); err != nil {
				return err
			}
		}
		for _, policy := range in.Policies {
			if err := q.SaveSLAPolicy(ctx, dbgen.SaveSLAPolicyParams{
				TenantID: at.TenantID, SocietyID: societyID, Priority: policy.Priority, AroundTheClock: policy.AroundTheClock,
				ReplyAmount: policy.Reply.Amount, ReplyUnit: policy.Reply.Unit, ResolveAmount: policy.Resolve.Amount, ResolveUnit: policy.Resolve.Unit,
				ManagerAmount: policy.Manager.Amount, ManagerUnit: policy.Manager.Unit, CommitteeAmount: policy.Committee.Amount, CommitteeUnit: policy.Committee.Unit,
			}); err != nil {
				return err
			}
		}
		return record(ctx, q, p, "maintenance.settings.update", "society", societyID, societyID, map[string]any{
			"weekdays": in.Weekdays, "from_minute": in.FromMinute, "until_minute": in.UntilMinute, "holidays": len(in.Holidays), "policies": in.Policies,
			"auto_assign": in.AutoAssign,
		})
	})
}

// Category is a kind of request. It decides which team gets it.
type Category struct {
	ID             uuid.UUID  `json:"id"`
	Name           string     `json:"name"`
	DepartmentID   *uuid.UUID `json:"department_id"`
	DepartmentName *string    `json:"department_name"`
	Status         string     `json:"status"`
	Version        int32      `json:"version"`
	// Subcategories say it in more detail, such as "blocked drain". The society makes its own list.
	Subcategories []Subcategory `json:"subcategories"`
}

type Subcategory struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Status  string    `json:"status"`
	Version int32     `json:"version"`
}

func (s *Service) Categories(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []Category, err error) {
	err = s.inside(ctx, p, societyID, authorization.CategoryView, func(q *dbgen.Queries) error {
		details, err := q.ListSubcategories(ctx, societyID)
		if err != nil {
			return err
		}
		of := map[uuid.UUID][]Subcategory{}
		for _, d := range details {
			of[d.CategoryID] = append(of[d.CategoryID], Subcategory{d.ID, d.Name, d.Status, d.Version})
		}
		rows, err := q.ListTicketCategories(ctx, societyID)
		out = httpx.Convert(rows, func(r dbgen.ListTicketCategoriesRow) Category {
			return Category{r.ID, r.Name, r.DepartmentID, r.DepartmentName, r.Status, r.Version, append([]Subcategory{}, of[r.ID]...)}
		})
		return err
	})
	return out, err
}

type NewCategory struct {
	Name         string     `json:"name"`
	DepartmentID *uuid.UUID `json:"department_id"`
}

func (in *NewCategory) check(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID) error {
	in.Name = strings.TrimSpace(in.Name)
	var v validate.Validator
	v.Text("name", in.Name, 60)
	if in.DepartmentID != nil {
		here, err := q.IsDepartmentOf(ctx, dbgen.IsDepartmentOfParams{ID: *in.DepartmentID, SocietyID: societyID})
		if err != nil {
			return err
		}
		v.Check(here, "department_id", "Choose a team.")
	}
	return v.Err()
}

func categoryName(err error) error {
	if database.Violated(err) == "categories_one_per_name" {
		return apperr.Invalid(apperr.Detail{Field: "name", Message: "This name is already in use."})
	}
	return err
}

func (s *Service) AddCategory(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewCategory) (id uuid.UUID, err error) {
	err = s.inSociety(ctx, p, societyID, authorization.MaintenanceManage, func(q *dbgen.Queries, _ dbgen.PlatformSociety, at authorization.Resource) error {
		if err := in.check(ctx, q, societyID); err != nil {
			return err
		}
		id, err = q.CreateTicketCategory(ctx, dbgen.CreateTicketCategoryParams{TenantID: at.TenantID, SocietyID: societyID, Name: in.Name, DepartmentID: in.DepartmentID})
		if err != nil {
			return categoryName(err)
		}
		return record(ctx, q, p, "maintenance.category.create", "ticket_category", societyID, id, map[string]any{"target": in.Name, "department_id": in.DepartmentID})
	})
	return id, err
}

type CategoryChange struct {
	NewCategory
	Status  string `json:"status"`
	Version int32  `json:"version"`
}

// UpdateCategory leaves requests that already came in with the team that has them.
func (s *Service) UpdateCategory(ctx context.Context, p *authorization.Principal, id uuid.UUID, in CategoryChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		c, err := q.GetTicketCategory(ctx, id)
		if err := reach(err, p, authorization.MaintenanceManage, "kind of request", id, c.TenantID, c.SocietyID); err != nil {
			return err
		}
		var v validate.Validator
		v.OneOf("status", in.Status, active, "closed")
		if err := v.Err(); err != nil {
			return err
		}
		if err := in.check(ctx, q, c.SocietyID); err != nil {
			return err
		}
		n, err := q.UpdateTicketCategory(ctx, dbgen.UpdateTicketCategoryParams{Name: in.Name, DepartmentID: in.DepartmentID, Status: in.Status, ID: id, Version: in.Version})
		if err := one(n, categoryName(err)); err != nil {
			return err
		}
		return record(ctx, q, p, "maintenance.category.update", "ticket_category", c.SocietyID, id,
			map[string]any{"target": in.Name, "department_id": in.DepartmentID, "status": in.Status})
	})
}

type NewSubcategory struct {
	Name string `json:"name"`
}

func (in *NewSubcategory) check() error {
	in.Name = strings.TrimSpace(in.Name)
	var v validate.Validator
	v.Text("name", in.Name, 60)
	return v.Err()
}

func subcategoryName(err error) error {
	if database.Violated(err) == "subcategories_one_per_name" {
		return field("name", "This name is already in use.")
	}
	return err
}

func (s *Service) AddSubcategory(ctx context.Context, p *authorization.Principal, categoryID uuid.UUID, in NewSubcategory) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		c, err := q.GetTicketCategory(ctx, categoryID)
		if err := reach(err, p, authorization.MaintenanceManage, "kind of request", categoryID, c.TenantID, c.SocietyID); err != nil {
			return err
		}
		if err := in.check(); err != nil {
			return err
		}
		if id, err = q.CreateSubcategory(ctx, dbgen.CreateSubcategoryParams{TenantID: c.TenantID, SocietyID: c.SocietyID, CategoryID: c.ID, Name: in.Name}); err != nil {
			return subcategoryName(err)
		}
		return record(ctx, q, p, "maintenance.subcategory.create", "ticket_subcategory", c.SocietyID, id, map[string]any{"target": in.Name, "category_id": c.ID})
	})
	return id, err
}

type SubcategoryChange struct {
	NewSubcategory
	Status  string `json:"status"`
	Version int32  `json:"version"`
}

// UpdateSubcategory also changes how it reads on requests that already have it.
func (s *Service) UpdateSubcategory(ctx context.Context, p *authorization.Principal, id uuid.UUID, in SubcategoryChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		d, err := q.GetSubcategory(ctx, id)
		if err := reach(err, p, authorization.MaintenanceManage, "detail", id, d.TenantID, d.SocietyID); err != nil {
			return err
		}
		var v validate.Validator
		v.OneOf("status", in.Status, active, "closed")
		if err := v.Err(); err != nil {
			return err
		}
		if err := in.check(); err != nil {
			return err
		}
		n, err := q.UpdateSubcategory(ctx, dbgen.UpdateSubcategoryParams{Name: in.Name, Status: in.Status, ID: id, Version: in.Version})
		if err := one(n, subcategoryName(err)); err != nil {
			return err
		}
		return record(ctx, q, p, "maintenance.subcategory.update", "ticket_subcategory", d.SocietyID, id, map[string]any{"target": in.Name, "status": in.Status})
	})
}

// usableSubcategory checks a detail that someone chose for a kind of request.
func usableSubcategory(ctx context.Context, q *dbgen.Queries, categoryID, id uuid.UUID) (string, error) {
	d, err := q.GetSubcategory(ctx, id)
	if database.IsNoRows(err) || err == nil && (d.CategoryID != categoryID || d.Status != active) {
		return "", field("subcategory_id", "Choose one from the list.")
	}
	return d.Name, err
}
