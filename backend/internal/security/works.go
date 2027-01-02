package security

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
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// What becomes of renovation work. Asked and approved share their words with a visit. See ADR-0089.
const (
	workDeclined  = "declined"
	workWithdrawn = "withdrawn"
	workEnded     = "ended"
	workStopped   = "stopped"
	// workOver is approved work whose last day has passed, or whose household is gone. The database does not keep it.
	workOver = "over"
)

const (
	maxWorkers  = 30
	longestWork = 366
)

// WorkHours are when renovation work may be done, in the whole society.
type WorkHours struct {
	FromMinute  int16   `json:"from_minute"`
	UntilMinute int16   `json:"until_minute"`
	Weekdays    []int16 `json:"weekdays"`
}

// HoursState is null inside until the society has set them.
type HoursState struct {
	Hours *WorkHours `json:"hours"`
}

func hoursOf(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID) (*WorkHours, error) {
	h, err := q.GetWorkHours(ctx, societyID)
	if database.IsNoRows(err) {
		return nil, nil
	}
	return &WorkHours{h.FromMinute, h.UntilMinute, h.Weekdays}, err
}

func (s *Service) WorkHours(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out HoursState, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := ownOrAll(ctx, q, p, societyID, authorization.RenovationView); err != nil {
			return err
		}
		out.Hours, err = hoursOf(ctx, q, societyID)
		return err
	})
	return out, err
}

// SetWorkHours also moves the hours of work that was allowed before.
func (s *Service) SetWorkHours(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in WorkHours) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := inSociety(ctx, q, p, societyID, authorization.RenovationManage)
		if err != nil {
			return err
		}
		slices.Sort(in.Weekdays)
		in.Weekdays = slices.Compact(in.Weekdays)
		var v validate.Validator
		v.Check(in.FromMinute >= 0 && in.FromMinute < 24*60, "from_minute", "Choose a time.")
		v.Check(in.UntilMinute > in.FromMinute && in.UntilMinute <= 24*60, "until_minute", "Choose a time after the start.")
		v.Check(len(in.Weekdays) > 0 && !slices.ContainsFunc(in.Weekdays, func(d int16) bool { return d < 1 || d > 7 }), "weekdays", "Choose days of the week.")
		if err := v.Err(); err != nil {
			return err
		}
		if err := q.SetWorkHours(ctx, dbgen.SetWorkHoursParams{
			SocietyID: societyID, TenantID: society.TenantID, FromMinute: in.FromMinute, UntilMinute: in.UntilMinute, Weekdays: in.Weekdays, UpdatedBy: p.UserID,
		}); err != nil {
			return err
		}
		if err := q.MoveWorkPasses(ctx, dbgen.MoveWorkPassesParams{FromMinute: in.FromMinute, UntilMinute: in.UntilMinute, Weekdays: in.Weekdays, SocietyID: societyID}); err != nil {
			return err
		}
		return record(ctx, q, p, "security.work_hours.update", "society", societyID, societyID, map[string]any{"from_minute": in.FromMinute, "until_minute": in.UntilMinute, "weekdays": in.Weekdays})
	})
}

type WorkListItem struct {
	ID       uuid.UUID   `json:"id"`
	UnitID   uuid.UUID   `json:"unit_id"`
	UnitCode string      `json:"unit_code"`
	Title    string      `json:"title"`
	Company  *string     `json:"company"`
	FirstDay pgtype.Date `json:"first_day"`
	LastDay  pgtype.Date `json:"last_day"`
	Status   string      `json:"status"`
	AskedAt  time.Time   `json:"asked_at"`
	// WorkerCount is how many names there are.
	WorkerCount int32 `json:"worker_count"`
}

func workStatus(status string, last, today pgtype.Date, goesOn bool) string {
	if status == approved && (!goesOn || last.Time.Before(today.Time)) {
		return workOver
	}
	return status
}

func (s *Service) getWorks(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		return endpoint.Page(rec, func(ctx context.Context, p *authorization.Principal, id uuid.UUID, c httpx.Cursor) (httpx.PageOf[WorkListItem], error) {
			return s.Works(ctx, p, id, r.URL.Query().Get("open") == "true", c)
		})(w, r)
	}
}

// Works lists renovation work, newest first. Residents get that of their home.
func (s *Service) Works(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, open bool, c httpx.Cursor) (page httpx.PageOf[WorkListItem], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		onlyFor, err := ownOrAll(ctx, q, p, societyID, authorization.RenovationView)
		if err != nil {
			return err
		}
		today, err := q.SocietyToday(ctx, societyID)
		if err != nil {
			return err
		}
		rows, err := q.ListWorks(ctx, dbgen.ListWorksParams{SocietyID: societyID, OnlyFor: onlyFor, OpenOnly: open, Today: today, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListWorksRow) (time.Time, uuid.UUID) { return r.AskedAt, r.ID },
			func(r dbgen.ListWorksRow) WorkListItem {
				return WorkListItem{r.ID, r.UnitID, r.UnitCode, r.Title, r.Company, r.FirstDay, r.LastDay, workStatus(r.Status, r.LastDay, today, r.GoesOn), r.AskedAt, r.Workers}
			})
		return err
	})
	return page, err
}

type WorkVisit struct {
	VisitID   uuid.UUID  `json:"visit_id"`
	EnteredAt time.Time  `json:"entered_at"`
	LeftAt    *time.Time `json:"left_at"`
	PartySize int32      `json:"party_size"`
}

type Work struct {
	WorkListItem
	Details     *string    `json:"details"`
	Workers     []string   `json:"workers"`
	AskedByName string     `json:"asked_by_name"`
	DecidedBy   *string    `json:"decided_by"`
	DecidedAt   *time.Time `json:"decided_at"`
	Answer      *string    `json:"answer"`
	EndedBy     *string    `json:"ended_by"`
	EndedAt     *time.Time `json:"ended_at"`
	StopReason  *string    `json:"stop_reason"`
	// PassID opens the gate for the workers. It is there once the office has allowed the work.
	PassID *uuid.UUID `json:"pass_id"`
	// Hours are those of the society, and null while it has set none.
	Hours *WorkHours `json:"hours"`
	// Visits are the latest times that workers came.
	Visits []WorkVisit `json:"visits"`
	// CanChange is for the home and the office: names, and to say that it is finished. CanDecide is for the office.
	CanChange bool `json:"can_change"`
	CanDecide bool `json:"can_decide"`
}

func loadWork(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetWorkRow, authorization.Resource, error) {
	r, err := q.GetWork(ctx, id)
	w := r.SecurityWork
	at := authorization.Resource{ID: w.ID, TenantID: w.TenantID, SocietyID: w.SocietyID, BuildingID: r.BuildingID, UnitID: w.UnitID}
	if database.IsNoRows(err) || err == nil && outside(p, w.TenantID, w.SocietyID) {
		return r, at, apperr.NotFound("work")
	}
	if err != nil {
		return r, at, err
	}
	if at.Owners, err = q.ListWorkReaders(ctx, id); err != nil {
		return r, at, err
	}
	return r, at, hide(p, p.Require(permission, at), authorization.RenovationView, at, "work")
}

func (s *Service) Work(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Work, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, at, err := loadWork(ctx, q, p, id, authorization.RenovationView)
		if err != nil {
			return err
		}
		w := r.SecurityWork
		today, err := q.SocietyToday(ctx, w.SocietyID)
		if err != nil {
			return err
		}
		out = Work{
			WorkListItem: WorkListItem{
				w.ID, w.UnitID, r.UnitCode, w.Title, w.Company, w.FirstDay, w.LastDay, workStatus(w.Status, w.LastDay, today, r.GoesOn), w.AskedAt, int32(len(w.Workers)), //nolint:gosec // At most thirty.
			},
			Details: w.Details, Workers: w.Workers, AskedByName: r.AskedByName, DecidedBy: r.DecidedByName, DecidedAt: w.DecidedAt, Answer: w.Answer,
			EndedBy: r.EndedByName, EndedAt: w.EndedAt, StopReason: w.StopReason, PassID: r.PassID,
			CanChange: (w.Status == asked || w.Status == approved) && p.Holds(authorization.RenovationAsk, at),
			CanDecide: (w.Status == asked || w.Status == approved) && p.Holds(authorization.RenovationManage, at),
		}
		if out.Hours, err = hoursOf(ctx, q, w.SocietyID); err != nil {
			return err
		}
		visits, err := q.ListWorkVisits(ctx, id)
		out.Visits = httpx.Convert(visits, func(v dbgen.ListWorkVisitsRow) WorkVisit { return WorkVisit{v.ID, v.EnteredAt, v.LeftAt, v.PartySize} })
		if err != nil {
			return err
		}
		return notification.Seen(ctx, q, p.UserID, "work", id)
	})
	return out, err
}

type NewWork struct {
	Title    string      `json:"title"`
	Details  *string     `json:"details"`
	Company  *string     `json:"company"`
	FirstDay pgtype.Date `json:"first_day"`
	LastDay  pgtype.Date `json:"last_day"`
	// Workers can be named later. Nobody comes in before.
	Workers []string `json:"workers"`
}

func (in *NewWork) check(today pgtype.Date) error {
	var v validate.Validator
	in.Title, in.Details, in.Company = strings.TrimSpace(in.Title), validate.Clean(in.Details), validate.Clean(in.Company)
	v.Text("title", in.Title, 120)
	v.Optional("details", in.Details, 2000)
	v.Optional("company", in.Company, 120)
	in.Workers = names(&v, "workers", in.Workers, maxWorkers)
	v.Date("first_day", in.FirstDay)
	v.Date("last_day", in.LastDay)
	if err := v.Err(); err != nil {
		return err
	}
	checkLastDay(&v, in.FirstDay, in.LastDay, today)
	return v.Err()
}

func checkLastDay(v *validate.Validator, first, last, today pgtype.Date) {
	v.Check(!last.Time.Before(first.Time), "last_day", "Choose a day that is not before the first.")
	v.Check(!last.Time.Before(today.Time), "last_day", "This day has passed. Choose a later one.")
	v.Check(last.Time.Sub(first.Time).Hours()/24 < longestWork, "last_day", fmt.Sprintf("Work can last at most %d days.", longestWork))
}

// AskForWork is for somebody who lives in a home or owns it, and for the office. An owner can ask while nobody lives there.
func (s *Service) AskForWork(ctx context.Context, p *authorization.Principal, unitID uuid.UUID, in NewWork, key string) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		missing := apperr.NotFound("unit")
		u, err := q.GetUnit(ctx, unitID)
		if database.IsNoRows(err) || err == nil && outside(p, u.TenantID, u.SocietyID) {
			return missing
		}
		if err != nil {
			return err
		}
		at := authorization.Resource{ID: u.ID, TenantID: u.TenantID, SocietyID: u.SocietyID, BuildingID: u.BuildingID, UnitID: u.ID}
		logins, err := q.ListUnitLogins(ctx, unitID)
		if err != nil {
			return err
		}
		for _, l := range logins {
			if l.UserID != nil {
				at.Owners = append(at.Owners, *l.UserID)
			}
		}
		if err := p.Require(authorization.RenovationAsk, at); err != nil {
			return hide(p, err, authorization.UnitView, at, "unit")
		}
		people, err := hosts(ctx, q, unitID)
		if err != nil {
			return err
		}
		if len(people) == 0 {
			return apperr.Conflict("NOBODY_THERE", "Nobody is recorded as living in this unit or owning it.")
		}
		today, err := q.SocietyToday(ctx, u.SocietyID)
		if err != nil {
			return err
		}
		if err := in.check(today); err != nil {
			return err
		}
		id, err = idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: "security.work.ask", TenantID: &p.TenantID, ActorID: p.UserID, Input: []any{unitID, in}}, func() (uuid.UUID, error) {
			id, err := q.AskForWork(ctx, dbgen.AskForWorkParams{
				TenantID: u.TenantID, SocietyID: u.SocietyID, UnitID: u.ID, HouseholdSince: people.since(), Title: in.Title, Details: in.Details, Company: in.Company,
				FirstDay: in.FirstDay, LastDay: in.LastDay, Workers: in.Workers, AskedBy: p.UserID,
			})
			if err != nil {
				return id, err
			}
			if err := notification.Announce(ctx, q, u.TenantID, notification.Announcement{
				SocietyID: u.SocietyID, Topic: notification.Approvals, Title: "Somebody asked for work in " + u.Code, Path: "/works/" + id.String(),
				SubjectType: "work", SubjectID: id, Permission: authorization.RenovationManage, AccountWide: true, Except: p.UserID,
			}); err != nil {
				return id, err
			}
			return id, record(ctx, q, p, "security.work.ask", "work", u.SocietyID, id, map[string]any{"unit_id": u.ID, "target": in.Title, "names": len(in.Workers)})
		})
		return err
	})
	return id, err
}

// changeWork locks work, and runs fn if it is in one of these states.
func (s *Service) changeWork(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, from []string, fn func(*dbgen.Queries, dbgen.GetWorkRow) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, _, err := loadWork(ctx, q, p, id, permission); err != nil {
			return err
		}
		if err := q.LockWork(ctx, id); err != nil {
			return err
		}
		r, _, err := loadWork(ctx, q, p, id, permission)
		if err != nil {
			return err
		}
		if !slices.Contains(from, r.SecurityWork.Status) {
			return apperr.Conflict("INVALID_TRANSITION", "Somebody else decided this meanwhile. Look at it again.")
		}
		return fn(q, r)
	})
}

func (s *Service) recordWork(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action string, w dbgen.SecurityWork, meta map[string]any) error {
	meta["target"], meta["unit_id"] = w.Title, w.UnitID
	return record(ctx, q, p, "security.work."+action, "work", w.SocietyID, w.ID, meta)
}

// tellHome writes to everybody who reads about the work, except whoever did it.
func tellHome(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, w dbgen.SecurityWork, title string) error {
	readers, err := q.ListWorkReaders(ctx, w.ID)
	if err != nil {
		return err
	}
	return tell(ctx, q, notification.Announcement{SocietyID: w.SocietyID, Title: title, Path: "/works/" + w.ID.String(), SubjectType: "work", SubjectID: w.ID, Except: p.UserID}, w.TenantID, readers)
}

type Workers struct {
	Names []string `json:"names"`
}

// SetWorkers replaces the names. Somebody who is taken off and is inside can still leave.
func (s *Service) SetWorkers(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Workers) error {
	return s.changeWork(ctx, p, id, authorization.RenovationAsk, []string{asked, approved}, func(q *dbgen.Queries, r dbgen.GetWorkRow) error {
		var v validate.Validator
		in.Names = names(&v, "names", in.Names, maxWorkers)
		if err := v.Err(); err != nil {
			return err
		}
		if err := q.SetWorkers(ctx, dbgen.SetWorkersParams{Workers: in.Names, ID: id}); err != nil {
			return err
		}
		if r.PassID != nil {
			if err := syncPeople(ctx, q, r.SecurityWork, *r.PassID, in.Names); err != nil {
				return err
			}
		}
		return s.recordWork(ctx, q, p, "set_workers", r.SecurityWork, map[string]any{"names": len(in.Names)})
	})
}

func syncPeople(ctx context.Context, q *dbgen.Queries, w dbgen.SecurityWork, passID uuid.UUID, wanted []string) error {
	// A guard who lets somebody in looks at the same pass.
	if _, err := q.LockPass(ctx, passID); err != nil {
		return err
	}
	known, err := q.ListPassPeople(ctx, passID)
	if err != nil {
		return err
	}
	var gone, back []uuid.UUID
	there := map[string]bool{}
	var last int32
	for _, x := range known {
		last = max(last, int32(x.Position))
		// Somebody who comes back to the list is the same person, who may still be inside.
		name := strings.ToLower(x.Name)
		wants := slices.ContainsFunc(wanted, func(one string) bool { return strings.ToLower(one) == name })
		switch {
		case wants && x.Removed:
			back = append(back, x.ID)
			there[name] = true
		case wants:
			there[name] = true
		case !x.Removed:
			gone = append(gone, x.ID)
		}
	}
	if err := q.RemovePassPeople(ctx, gone); err != nil {
		return err
	}
	if err := q.TakeBackPassPeople(ctx, back); err != nil {
		return err
	}
	var fresh []string
	for _, name := range wanted {
		if !there[strings.ToLower(name)] {
			fresh = append(fresh, name)
		}
	}
	if err := q.AddPassPeople(ctx, dbgen.AddPassPeopleParams{TenantID: w.TenantID, SocietyID: w.SocietyID, PassID: passID, After: last, Names: fresh}); err != nil {
		return err
	}
	return q.SetPassSize(ctx, dbgen.SetPassSizeParams{PartySize: int32(max(1, len(wanted))), ID: passID}) //nolint:gosec // At most thirty.
}

// Reply is what the office answers. The home reads it.
type Reply struct {
	Answer *string `json:"answer"`
}

func (in *Reply) check(needed bool) error {
	in.Answer = validate.Clean(in.Answer)
	var v validate.Validator
	v.Check(!needed || in.Answer != nil, "answer", "Say why. The home reads it.")
	v.Optional("answer", in.Answer, 1000)
	return v.Err()
}

// ApproveWork opens the gate for the named workers, in the hours that the society has set.
func (s *Service) ApproveWork(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Reply) error {
	if err := in.check(false); err != nil {
		return err
	}
	return s.changeWork(ctx, p, id, authorization.RenovationManage, []string{asked}, func(q *dbgen.Queries, r dbgen.GetWorkRow) error {
		w := r.SecurityWork
		if w.AskedBy == p.UserID {
			if readers, err := q.ListWorkReaders(ctx, id); err != nil || slices.Contains(readers, p.UserID) {
				return errorOr(err, apperr.Conflict("OWN_REQUEST", "You asked for this work in your own home. Somebody else of the office decides."))
			}
		}
		if err := q.HoldWorkHours(ctx, w.SocietyID); err != nil {
			return err
		}
		hours, err := hoursOf(ctx, q, w.SocietyID)
		if err != nil {
			return err
		}
		if hours == nil {
			return apperr.Conflict("NO_WORK_HOURS", "Set the hours for work first. They go for the whole society.")
		}
		today, err := q.SocietyToday(ctx, w.SocietyID)
		if err != nil {
			return err
		}
		if !r.GoesOn {
			return apperr.Conflict("HOUSEHOLD_CHANGED", "Whoever asked no longer belongs to this home. Decline it.")
		}
		if w.LastDay.Time.Before(today.Time) {
			return apperr.Conflict("WORK_OVER", "The last day of this work has passed. Decline it, and the home asks again.")
		}
		if err := q.DecideWork(ctx, dbgen.DecideWorkParams{Status: approved, Answer: in.Answer, DecidedBy: p.UserID, ID: id}); err != nil {
			return err
		}
		name := w.Title
		if w.Company != nil {
			name = *w.Company
		}
		pass, err := q.CreatePass(ctx, dbgen.CreatePassParams{
			TenantID: w.TenantID, SocietyID: w.SocietyID, UnitID: w.UnitID, HouseholdSince: w.HouseholdSince, VisitorName: name, Purpose: "service",
			PartySize: int32(max(1, len(w.Workers))), FirstDay: w.FirstDay, LastDay: w.LastDay, Weekdays: hours.Weekdays, //nolint:gosec // At most thirty.
			FromMinute: hours.FromMinute, UntilMinute: hours.UntilMinute, WorkID: &w.ID, CreatedBy: w.AskedBy,
		})
		if err != nil {
			return err
		}
		if err := q.AddPassPeople(ctx, dbgen.AddPassPeopleParams{TenantID: w.TenantID, SocietyID: w.SocietyID, PassID: pass, Names: w.Workers}); err != nil {
			return err
		}
		if err := tellHome(ctx, q, p, w, "The office allowed the work: "+w.Title); err != nil {
			return err
		}
		return s.recordWork(ctx, q, p, "approve", w, map[string]any{"pass_id": pass})
	})
}

func errorOr(err, otherwise error) error {
	if err != nil {
		return err
	}
	return otherwise
}

func (s *Service) DeclineWork(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Reply) error {
	return s.changeWork(ctx, p, id, authorization.RenovationManage, []string{asked}, func(q *dbgen.Queries, r dbgen.GetWorkRow) error {
		if err := in.check(true); err != nil {
			return err
		}
		if err := q.DecideWork(ctx, dbgen.DecideWorkParams{Status: workDeclined, Answer: in.Answer, DecidedBy: p.UserID, ID: id}); err != nil {
			return err
		}
		if err := tellHome(ctx, q, p, r.SecurityWork, "The office did not allow the work: "+r.SecurityWork.Title); err != nil {
			return err
		}
		return s.recordWork(ctx, q, p, "decline", r.SecurityWork, map[string]any{})
	})
}

func (s *Service) WithdrawWork(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeWork(ctx, p, id, authorization.RenovationAsk, []string{asked}, func(q *dbgen.Queries, r dbgen.GetWorkRow) error {
		if err := q.WithdrawWork(ctx, id); err != nil {
			return err
		}
		return s.recordWork(ctx, q, p, "withdraw", r.SecurityWork, map[string]any{})
	})
}

// closeWork ends the pass too. Whoever is inside can still leave.
func closeWork(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, r dbgen.GetWorkRow, status string, reason *string) error {
	if err := q.EndWork(ctx, dbgen.EndWorkParams{Status: status, Reason: reason, EndedBy: p.UserID, ID: r.SecurityWork.ID}); err != nil || r.PassID == nil {
		return err
	}
	_, err := q.RevokePass(ctx, dbgen.RevokePassParams{RevokedBy: p.UserID, ID: *r.PassID})
	return err
}

// EndWork says that the work is finished.
func (s *Service) EndWork(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeWork(ctx, p, id, authorization.RenovationAsk, []string{approved}, func(q *dbgen.Queries, r dbgen.GetWorkRow) error {
		if err := closeWork(ctx, q, p, r, workEnded, nil); err != nil {
			return err
		}
		return s.recordWork(ctx, q, p, "end", r.SecurityWork, map[string]any{})
	})
}

type StopReason struct {
	Reason string `json:"reason"`
}

// StopWork is for the office, when something is not as it was allowed.
func (s *Service) StopWork(ctx context.Context, p *authorization.Principal, id uuid.UUID, in StopReason) error {
	return s.changeWork(ctx, p, id, authorization.RenovationManage, []string{approved}, func(q *dbgen.Queries, r dbgen.GetWorkRow) error {
		in.Reason = strings.TrimSpace(in.Reason)
		var v validate.Validator
		v.Text("reason", in.Reason, 1000)
		if err := v.Err(); err != nil {
			return err
		}
		// Read before, because owners read only about work that goes on.
		if err := tellHome(ctx, q, p, r.SecurityWork, "The office stopped the work: "+r.SecurityWork.Title); err != nil {
			return err
		}
		if err := closeWork(ctx, q, p, r, workStopped, &in.Reason); err != nil {
			return err
		}
		return s.recordWork(ctx, q, p, "stop", r.SecurityWork, map[string]any{})
	})
}

type LastDay struct {
	LastDay pgtype.Date `json:"last_day"`
}

// SetWorkLastDay is for work that takes longer, or shorter.
func (s *Service) SetWorkLastDay(ctx context.Context, p *authorization.Principal, id uuid.UUID, in LastDay) error {
	return s.changeWork(ctx, p, id, authorization.RenovationManage, []string{approved}, func(q *dbgen.Queries, r dbgen.GetWorkRow) error {
		w := r.SecurityWork
		today, err := q.SocietyToday(ctx, w.SocietyID)
		if err != nil {
			return err
		}
		var v validate.Validator
		v.Date("last_day", in.LastDay)
		if err := v.Err(); err != nil {
			return err
		}
		checkLastDay(&v, w.FirstDay, in.LastDay, today)
		if err := v.Err(); err != nil {
			return err
		}
		if err := q.SetWorkLastDay(ctx, dbgen.SetWorkLastDayParams{LastDay: in.LastDay, ID: id}); err != nil {
			return err
		}
		if err := tellHome(ctx, q, p, w, "The last day of the work was changed: "+w.Title); err != nil {
			return err
		}
		return s.recordWork(ctx, q, p, "set_last_day", w, map[string]any{"from": w.LastDay, "to": in.LastDay})
	})
}

// WorkAtGate is work that is allowed today. OpenNow says whether the workers may come in at this moment.
type WorkAtGate struct {
	ID          uuid.UUID   `json:"id"`
	PassID      uuid.UUID   `json:"pass_id"`
	UnitCode    string      `json:"unit_code"`
	Title       string      `json:"title"`
	Company     *string     `json:"company"`
	LastDay     pgtype.Date `json:"last_day"`
	FromMinute  int16       `json:"from_minute"`
	UntilMinute int16       `json:"until_minute"`
	OpenNow     bool        `json:"open_now"`
	People      []Expected  `json:"people"`
}

func (s *Service) WorksAtGate(ctx context.Context, p *authorization.Principal, gateID uuid.UUID) (out []WorkAtGate, err error) {
	err = s.atTheGate(ctx, p, gateID, authorization.EntryRecord, func(q *dbgen.Queries, g dbgen.SecurityGate) error {
		society, err := tenancy.LoadSociety(ctx, q, p, g.SocietyID)
		if err != nil {
			return err
		}
		now, loc, err := clock(society)
		if err != nil {
			return err
		}
		today, err := q.SocietyToday(ctx, g.SocietyID)
		if err != nil {
			return err
		}
		rows, err := q.ListWorksAtGate(ctx, dbgen.ListWorksAtGateParams{SocietyID: g.SocietyID, Today: today})
		if err != nil {
			return err
		}
		passes := make([]uuid.UUID, len(rows))
		for i, r := range rows {
			passes[i] = r.PassID
		}
		people, err := q.ListPeopleOfPasses(ctx, passes)
		if err != nil {
			return err
		}
		byPass := map[uuid.UUID][]Expected{}
		for _, x := range people {
			state := stateExpected
			if x.Inside {
				state = stateInside
			}
			byPass[x.PassID] = append(byPass[x.PassID], Expected{x.ID, x.Name, state})
		}
		out = httpx.Convert(rows, func(r dbgen.ListWorksAtGateRow) WorkAtGate {
			named := byPass[r.PassID]
			if named == nil {
				named = []Expected{}
			}
			return WorkAtGate{
				r.ID, r.PassID, r.UnitCode, r.Title, r.Company, r.LastDay, r.FromMinute, r.UntilMinute,
				schedule{r.FirstDay, r.LastDay, r.Weekdays, r.FromMinute, r.UntilMinute}.openAt(now, loc), named,
			}
		})
		return nil
	})
	return out, err
}
