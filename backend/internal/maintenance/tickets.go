package maintenance

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

const (
	kindRequest = "request"
	kindPlanned = "planned"

	maxText  = 5000
	maxTasks = 50
	maxWork  = 200
)

type TicketListItem struct {
	ID     uuid.UUID `json:"id"`
	Number int32     `json:"number"`
	// Kind is "planned" for work that a plan or the staff scheduled rather than asked for.
	Kind         string `json:"kind"`
	Title        string `json:"title"`
	CategoryName string `json:"category_name"`
	// SubcategoryName says it in more detail, if the society has a list for that.
	SubcategoryName *string    `json:"subcategory_name"`
	DepartmentName  *string    `json:"department_name"`
	Priority        string     `json:"priority"`
	Status          string     `json:"status"`
	UnitCode        *string    `json:"unit_code"`
	Place           *string    `json:"place"`
	AssetName       *string    `json:"asset_name"`
	AssigneeID      *uuid.UUID `json:"assignee_id"`
	AssigneeName    *string    `json:"assignee_name"`
	CreatedAt       time.Time  `json:"created_at"`
	ReplyDueAt      *time.Time `json:"reply_due_at"`
	RepliedAt       *time.Time `json:"replied_at"`
	ResolveDueAt    time.Time  `json:"resolve_due_at"`
	DoneAt          *time.Time `json:"done_at"`
	EndedAt         *time.Time `json:"ended_at"`
	// Late is set while nobody has replied, or the work is not done, after it was due.
	Late bool `json:"late"`
}

func listItem(t dbgen.MaintenanceTicketDetail) TicketListItem {
	now := time.Now()
	unfinished := slices.Contains([]string{open, assigned, started}, t.Status)
	late := unfinished && (now.After(t.ResolveDueAt) || t.ReplyDueAt != nil && t.RepliedAt == nil && now.After(*t.ReplyDueAt))
	return TicketListItem{
		t.ID, t.Number, t.Kind, t.Title, t.CategoryName, t.SubcategoryName, t.DepartmentName, t.Priority, t.Status, t.UnitCode, t.Place, t.AssetName,
		t.AssigneeID, t.AssigneeName, t.CreatedAt, t.ReplyDueAt, t.RepliedAt, t.ResolveDueAt, t.DoneAt, t.EndedAt, late,
	}
}

func (s *Service) getTickets(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "societyId", "society")
	if err != nil {
		return err
	}
	c, err := httpx.ParseCursor(r)
	if err != nil {
		return err
	}
	var ended *bool
	switch r.URL.Query().Get("state") {
	case "":
	case "open":
		ended = new(bool)
	case "ended":
		yes := true
		ended = &yes
	default:
		return apperr.BadRequest("state must be open or ended.")
	}
	page, err := s.Tickets(r.Context(), authorization.FromContext(r.Context()), id, ended, c)
	if err != nil {
		return err
	}
	return httpx.Page(w, r, page)
}

// Tickets lists what the reader may see, newest first.
func (s *Service) Tickets(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, ended *bool, c httpx.Cursor) (page httpx.PageOf[TicketListItem], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if err := p.RequireSomewhere(authorization.TicketView); err != nil {
			return err
		}
		rows, err := q.ListTickets(ctx, dbgen.ListTicketsParams{
			SocietyID: societyID, Everything: p.Holds(authorization.TicketView, tenancy.At(society)), Departments: p.Departments(authorization.TicketView),
			AssigneeID: &p.UserID, OwnerID: &p.UserID, Ended: ended, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
		})
		page = httpx.NewPage(rows, c, func(t dbgen.MaintenanceTicketDetail) (time.Time, uuid.UUID) { return t.CreatedAt, t.ID }, listItem)
		return err
	})
	return page, err
}

// Work lists the most pressing unfinished work of the reader or their teams, and what waits for someone
// to confirm it. Residents who have no part in it get nothing.
func (s *Service) Work(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []TicketListItem, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if err := p.RequireSomewhere(authorization.TicketView); err != nil {
			return err
		}
		rows, err := q.ListWork(ctx, dbgen.ListWorkParams{
			SocietyID: societyID, Everything: p.Holds(authorization.TicketView, tenancy.At(society)),
			Departments: p.Departments(authorization.TicketView), AssigneeID: &p.UserID, RowLimit: maxWork,
		})
		out = httpx.Convert(rows, listItem)
		return err
	})
	return out, err
}

type Ticket struct {
	TicketListItem
	Description *string `json:"description"`
	// Contact is how to reach the person who asked, while the request is open.
	Contact       *string    `json:"contact"`
	CategoryID    uuid.UUID  `json:"category_id"`
	SubcategoryID *uuid.UUID `json:"subcategory_id"`
	AssetID       *uuid.UUID `json:"asset_id"`
	CreatedByName *string    `json:"created_by_name"`
	// Yours is set for the household or resident who asked, and ForResident when they confirm the result.
	Yours       bool   `json:"yours"`
	ForResident bool   `json:"for_resident"`
	Rating      *int16 `json:"rating"`
	// ClosesAt is when finished work closes without an answer.
	ClosesAt *time.Time     `json:"closes_at"`
	Updates  []TicketUpdate `json:"updates"`
	// Work is null for those who only asked.
	Work *TicketWork `json:"work"`
	// Actions are what the reader may do now.
	Actions []string `json:"actions"`
}

type TicketUpdate struct {
	ID   uuid.UUID `json:"id"`
	Kind string    `json:"kind"`
	// ActorName is null for what happened by itself.
	ActorName    *string `json:"actor_name"`
	Text         *string `json:"text"`
	AssigneeName *string `json:"assignee_name"`
	// Value is the new kind of request, priority or equipment.
	Value     *string   `json:"value"`
	CreatedAt time.Time `json:"created_at"`
}

// TicketWork is the record of the work itself.
type TicketWork struct {
	Tasks []TicketTask `json:"tasks"`
	Logs  []WorkLog    `json:"logs"`
	Parts []UsedPart   `json:"parts"`
}

type TicketTask struct {
	ID            uuid.UUID  `json:"id"`
	Title         string     `json:"title"`
	Result        *string    `json:"result"`
	Note          *string    `json:"note"`
	CheckedByName *string    `json:"checked_by_name"`
	CheckedAt     *time.Time `json:"checked_at"`
}

type WorkLog struct {
	ID        uuid.UUID `json:"id"`
	Name      *string   `json:"name"`
	Minutes   int16     `json:"minutes"`
	Note      *string   `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

type UsedPart struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Unit     string    `json:"unit"`
	Quantity float64   `json:"quantity"`
}

func (s *Service) Ticket(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Ticket, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		t, err := load(ctx, q, p, id, false)
		if err != nil {
			return err
		}
		out = Ticket{
			TicketListItem: listItem(t.MaintenanceTicketDetail), Description: t.Description, CategoryID: t.CategoryID, SubcategoryID: t.SubcategoryID, AssetID: t.AssetID,
			CreatedByName: t.CreatedByName, Yours: t.own, ForResident: t.ForResident, Rating: t.Rating, Actions: t.actions(p),
		}
		if t.EndedAt == nil {
			out.Contact = t.Contact
		}
		if t.Status == done {
			at := t.DoneAt.Add(CloseAfter)
			out.ClosesAt = &at
		}
		updates, err := q.ListTicketUpdates(ctx, id)
		if err != nil {
			return err
		}
		out.Updates = []TicketUpdate{}
		for _, u := range updates {
			if t.staff || u.Kind != "note" {
				out.Updates = append(out.Updates, TicketUpdate{u.ID, u.Kind, u.ActorName, u.Text, u.AssigneeName, u.Value, u.CreatedAt})
			}
		}
		if t.staff {
			out.Work, err = workOn(ctx, q, id)
		}
		if err != nil {
			return err
		}
		return notification.Seen(ctx, q, p.UserID, "ticket", id)
	})
	return out, err
}

func workOn(ctx context.Context, q *dbgen.Queries, id uuid.UUID) (*TicketWork, error) {
	tasks, err := q.ListTicketTasks(ctx, id)
	if err != nil {
		return nil, err
	}
	logs, err := q.ListWorkLogs(ctx, id)
	if err != nil {
		return nil, err
	}
	parts, err := q.ListTicketParts(ctx, &id)
	return &TicketWork{
		Tasks: httpx.Convert(tasks, func(r dbgen.ListTicketTasksRow) TicketTask {
			return TicketTask{r.ID, r.Title, r.Result, r.Note, r.CheckedByName, r.CheckedAt}
		}),
		Logs: httpx.Convert(logs, func(r dbgen.ListWorkLogsRow) WorkLog {
			return WorkLog{r.ID, r.DisplayName, r.Minutes, r.Note, r.CreatedAt}
		}),
		Parts: httpx.Convert(parts, func(r dbgen.ListTicketPartsRow) UsedPart { return UsedPart{r.ID, r.Name, r.Unit, r.Used} }),
	}, err
}

type NewTicket struct {
	CategoryID uuid.UUID `json:"category_id"`
	// SubcategoryID can be left out.
	SubcategoryID *uuid.UUID `json:"subcategory_id"`
	Priority      string     `json:"priority"`
	Title         string     `json:"title"`
	Description   string     `json:"description"`
	// UnitID is the home it is about. Place says where it is, and is needed when it is about no home.
	UnitID *uuid.UUID `json:"unit_id"`
	Place  *string    `json:"place"`
	// Contact is how to reach the person who asks, if they want to say so.
	Contact *string `json:"contact"`
	// AssetID and Checklist are for staff.
	AssetID   *uuid.UUID `json:"asset_id"`
	Checklist []string   `json:"checklist"`
}

func (in *NewTicket) check() error {
	in.Title, in.Description = strings.TrimSpace(in.Title), strings.TrimSpace(in.Description)
	in.Place, in.Contact = validate.Clean(in.Place), validate.Clean(in.Contact)
	var v validate.Validator
	v.Check(in.CategoryID != uuid.Nil, "category_id", "Choose what it is about.")
	v.OneOf("priority", in.Priority, normal, urgent, emergency)
	v.Text("title", in.Title, 120)
	v.Text("description", in.Description, maxText)
	v.Optional("place", in.Place, 120)
	v.Check(in.UnitID != nil || in.Place != nil, "place", "Say where it is.")
	v.Optional("contact", in.Contact, 120)
	in.Checklist = checklist(&v, in.Checklist)
	return v.Err()
}

func checklist(v *validate.Validator, titles []string) []string {
	out := []string{}
	for _, title := range titles {
		if title = strings.TrimSpace(title); title != "" {
			v.Text("checklist", title, 200)
			out = append(out, title)
		}
	}
	v.Check(len(out) <= maxTasks, "checklist", "Enter at most 50 steps.")
	return out
}

// CreateTicket takes a request from a resident about their home or a shared place, or from staff.
func (s *Service) CreateTicket(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewTicket, key string) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if err := p.RequireSomewhere(authorization.TicketCreate); err != nil {
			return err
		}
		if err := in.check(); err != nil {
			return err
		}
		id, err = once(ctx, q, p, "maintenance.ticket.create", key, []any{societyID, in}, func() (uuid.UUID, error) { return create(ctx, q, p, society, in) })
		return err
	})
	return id, err
}

func create(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, society dbgen.PlatformSociety, in NewTicket) (uuid.UUID, error) {
	category, err := q.GetTicketCategory(ctx, in.CategoryID)
	if found(err, p, "", category.TenantID, category.SocietyID) != nil || category.SocietyID != society.ID || category.Status != active {
		return uuid.Nil, field("category_id", "Choose what it is about.")
	}
	if in.SubcategoryID != nil {
		if _, err := usableSubcategory(ctx, q, category.ID, *in.SubcategoryID); err != nil {
			return uuid.Nil, err
		}
	}
	at := tenancy.At(society)
	if category.DepartmentID != nil {
		at.DepartmentID = *category.DepartmentID
	}
	staff := p.Holds(authorization.TicketCreate, at)
	if !staff && (in.AssetID != nil || len(in.Checklist) > 0) {
		return uuid.Nil, field("asset_id", "Leave this to the staff.")
	}
	var since pgtype.Date
	if in.UnitID == nil {
		at.Owners = []uuid.UUID{p.UserID}
	} else {
		noSuch := field("unit_id", "Choose a home.")
		u, err := q.GetUnit(ctx, *in.UnitID)
		if found(err, p, "", u.TenantID, u.SocietyID) != nil || u.SocietyID != society.ID {
			return uuid.Nil, noSuch
		}
		people, err := q.ListHosts(ctx, []uuid.UUID{u.ID})
		if err != nil {
			return uuid.Nil, err
		}
		for _, person := range people {
			since = person.Since
			if person.UserID != nil {
				at.Owners = append(at.Owners, *person.UserID)
			}
		}
		if !slices.Contains(at.Owners, p.UserID) && (!staff || !p.Holds(authorization.UnitView, tenancy.At(society))) {
			return uuid.Nil, noSuch
		}
		if len(people) == 0 {
			return uuid.Nil, field("unit_id", "Nobody is recorded for this home. Describe the place instead.")
		}
	}
	if err := p.Require(authorization.TicketCreate, at); err != nil {
		if len(p.Departments(authorization.TicketCreate)) > 0 {
			return uuid.Nil, field("category_id", "Another team looks after this. Choose a kind of request that comes to your team.")
		}
		return uuid.Nil, err
	}
	if in.AssetID != nil {
		if err := usableAsset(ctx, q, society.ID, *in.AssetID); err != nil {
			return uuid.Nil, err
		}
	}
	settings, err := loadSettings(ctx, q, society.ID)
	if err != nil {
		return uuid.Nil, err
	}
	c, err := settings.calendar(society.Timezone)
	if err != nil {
		return uuid.Nil, err
	}
	now := time.Now().Truncate(time.Second)
	reply, resolve := settings.deadlines(c, in.Priority, now)
	row := dbgen.CreateTicketParams{
		TenantID: society.TenantID, SocietyID: society.ID, Kind: kindRequest, CategoryID: in.CategoryID, SubcategoryID: in.SubcategoryID, DepartmentID: category.DepartmentID,
		Priority: in.Priority, Title: in.Title, Description: &in.Description, UnitID: in.UnitID, HouseholdSince: since, Place: in.Place,
		Contact: in.Contact, AssetID: in.AssetID, CreatedBy: &p.UserID, ForResident: in.UnitID != nil || !staff, Status: open,
		CountsFrom: now, ReplyDueAt: &reply, ResolveDueAt: resolve,
	}
	t, err := insert(ctx, q, row, in.Checklist)
	if err != nil {
		return uuid.Nil, err
	}
	what := "New maintenance request %d"
	if in.Priority == emergency {
		what = "Emergency: maintenance request %d"
	}
	given, err := t.giveOut(ctx, q, settings.AutoAssign)
	if err != nil {
		return uuid.Nil, err
	}
	if !given || in.Priority == emergency {
		if err := t.tellTeam(ctx, q, p.UserID, fmt.Sprintf(what, t.Number)); err != nil {
			return uuid.Nil, err
		}
	}
	return t.ID, t.record(ctx, q, p, "maintenance.ticket.create", map[string]any{
		"priority": in.Priority, "category_id": in.CategoryID, "subcategory_id": in.SubcategoryID, "unit_id": in.UnitID, "given_to_user_id": t.AssigneeID,
	})
}

// insert gives a new ticket its number and checklist and schedules its deadlines.
func insert(ctx context.Context, q *dbgen.Queries, row dbgen.CreateTicketParams, tasks []string) (*ticket, error) {
	var err error
	if row.Number, err = q.NextTicketNumber(ctx, dbgen.NextTicketNumberParams{TenantID: row.TenantID, SocietyID: row.SocietyID}); err != nil {
		return nil, err
	}
	id, err := q.CreateTicket(ctx, row)
	if err != nil {
		return nil, err
	}
	for _, title := range tasks {
		if _, err := q.AddTicketTask(ctx, dbgen.AddTicketTaskParams{TenantID: row.TenantID, SocietyID: row.SocietyID, TicketID: id, Title: title}); err != nil {
			return nil, err
		}
	}
	t := &ticket{}
	if t.MaintenanceTicketDetail, err = q.GetTicket(ctx, id); err != nil {
		return nil, err
	}
	return t, t.schedule(ctx, q)
}

// name is what messages call it. They leave the rest behind the sign-in.
func (t *ticket) name() string {
	if t.Kind == kindPlanned {
		return fmt.Sprintf("planned work %d", t.Number)
	}
	return fmt.Sprintf("maintenance request %d", t.Number)
}

func (t *ticket) tell(ctx context.Context, q *dbgen.Queries, a notification.Announcement, title string) error {
	a.SocietyID, a.Topic, a.Path = t.SocietyID, notification.Maintenance, "/maintenance/"+t.ID.String()
	a.SubjectType, a.SubjectID, a.Title = "ticket", t.ID, strings.ToUpper(title[:1])+title[1:]
	return notification.Announce(ctx, q, t.TenantID, a)
}

func (t *ticket) tellTeam(ctx context.Context, q *dbgen.Queries, except uuid.UUID, title string) error {
	return t.tell(ctx, q, notification.Announcement{Permission: authorization.TicketAssign, DepartmentID: t.DepartmentID, Except: except}, title)
}

// tellWorker tells whoever has the work, or the team while nobody has it.
func (t *ticket) tellWorker(ctx context.Context, q *dbgen.Queries, except uuid.UUID, title string) error {
	if t.AssigneeID == nil {
		return t.tellTeam(ctx, q, except, title)
	}
	if *t.AssigneeID == except {
		return nil
	}
	return t.tell(ctx, q, notification.Announcement{UserID: t.AssigneeID}, title)
}

func (t *ticket) tellOwners(ctx context.Context, q *dbgen.Queries, except uuid.UUID, title string) error {
	for _, id := range t.owners {
		if id == except {
			continue
		}
		if err := t.tell(ctx, q, notification.Announcement{UserID: &id}, title); err != nil {
			return err
		}
	}
	return nil
}

func (t *ticket) note(ctx context.Context, q *dbgen.Queries, actor *uuid.UUID, kind string, text, value *string) error {
	row := dbgen.AddTicketUpdateParams{TenantID: t.TenantID, SocietyID: t.SocietyID, TicketID: t.ID, Kind: kind, ActorID: actor, Text: text, Value: value}
	if kind == assigned {
		row.AssigneeID = t.AssigneeID
	}
	return q.AddTicketUpdate(ctx, row)
}

func (t *ticket) record(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action string, meta map[string]any) error {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["target"] = fmt.Sprintf("No. %d", t.Number)
	return record(ctx, q, p, action, "ticket", t.SocietyID, t.ID, meta)
}
