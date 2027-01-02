package organization

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// Papers are the agenda, the accounts, a budget and the resolutions of a year, as they stood when somebody put them together. Later entries
// do not change what owners were given. See ADR-0085.
type Papers struct {
	Year         string                   `json:"year"`
	From         pgtype.Date              `json:"from"`
	Until        pgtype.Date              `json:"until"`
	Currency     string                   `json:"currency"`
	Result       accounting.ProfitAndLoss `json:"result"`
	BalanceSheet accounting.BalanceSheet  `json:"balance_sheet"`
	// Budget is what was or will be planned for the year that was chosen for it.
	Budget      accounting.Budget `json:"budget"`
	Resolutions []PastResolution  `json:"resolutions"`
	Agenda      []string          `json:"agenda"`
}

type PastResolution struct {
	Number     *int32     `json:"number"`
	Title      string     `json:"title"`
	ApprovedAt *time.Time `json:"approved_at"`
}

type PapersState struct {
	PreparedBy string     `json:"prepared_by"`
	PreparedAt time.Time  `json:"prepared_at"`
	SharedAt   *time.Time `json:"shared_at"`
	Content    Papers     `json:"content"`
}

// Attendance counts the homes that came. Whether that is enough, the bylaws say and not the application.
type Attendance struct {
	Came  int64 `json:"came"`
	Homes int64 `json:"homes"`
	// People is null for those who only see the count.
	People []Attendant `json:"people"`
}

type Attendant struct {
	UnitID   uuid.UUID `json:"unit_id"`
	UnitCode string    `json:"unit_code"`
	Name     string    `json:"name"`
	CameAs   string    `json:"came_as"`
	NotedAt  time.Time `json:"noted_at"`
}

// Folder is what belongs to a general meeting besides its agenda and minutes.
type Folder struct {
	Papers     *PapersState `json:"papers"`
	Attendance *Attendance  `json:"attendance"`
	CanPrepare bool         `json:"can_prepare"`
	CanNote    bool         `json:"can_note"`
}

// Folder shows those who own a home what was shared with them, and tenants nothing. The committee side sees the attendance by
// name, and those who can read the accounts also papers that are not shared yet.
func (s *Service) Folder(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Folder, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		m, err := loadMeeting(ctx, q, p, id, authorization.CommitteeView)
		if err != nil || m.Kind == "committee" {
			return err
		}
		at := authorization.Resource{ID: m.ID, TenantID: m.TenantID, SocietyID: m.SocietyID}
		accounts, manages := p.Holds(authorization.ReportView, at), p.Holds(authorization.CommitteeManage, at)
		side := manages || accounts || p.Holds(authorization.CommitteeParticipate, at)
		owner, err := q.OwnsInSociety(ctx, dbgen.OwnsInSocietyParams{SocietyID: m.SocietyID, UserID: p.UserID})
		if err != nil {
			return err
		}
		if !side && !owner {
			return nil
		}
		out.CanPrepare, out.CanNote = manages && accounts && m.Status != "cancelled", manages && m.Status != "cancelled"
		count, err := q.CountMeetingAttendance(ctx, dbgen.CountMeetingAttendanceParams{MeetingID: id, SocietyID: m.SocietyID})
		if err != nil {
			return err
		}
		out.Attendance = &Attendance{Came: count.Came, Homes: count.Homes}
		if side {
			rows, err := q.ListMeetingAttendance(ctx, id)
			if err != nil {
				return err
			}
			out.Attendance.People = httpx.Convert(rows, func(r dbgen.ListMeetingAttendanceRow) Attendant { return Attendant(r) })
		}
		r, err := q.GetMeetingPapers(ctx, id)
		if database.IsNoRows(err) {
			return nil
		}
		if err != nil {
			return err
		}
		x := r.OrganizationMeetingPaper
		if x.SharedAt == nil && !accounts {
			return nil
		}
		out.Papers = &PapersState{PreparedBy: r.PreparedByName, PreparedAt: x.PreparedAt, SharedAt: x.SharedAt}
		return json.Unmarshal(x.Content, &out.Papers.Content)
	})
	return out, err
}

type PrepareInput struct {
	YearID uuid.UUID `json:"year_id"`
	// BudgetYearID is the year whose budget is put before the meeting. It can be the next one.
	BudgetYearID uuid.UUID `json:"budget_year_id"`
}

// PreparePapers puts the papers together, or again as long as nobody else has seen them.
func (s *Service) PreparePapers(ctx context.Context, p *authorization.Principal, id uuid.UUID, in PrepareInput) error {
	m, err := s.general(ctx, p, id)
	if err != nil {
		return err
	}
	books, err := s.books.Books(ctx, p, m.SocietyID)
	if err != nil {
		return err
	}
	if len(books) == 0 {
		return apperr.Conflict("NO_BOOK", "The society keeps no accounts here yet, so there is nothing to put together.")
	}
	book := books[0]
	at := slices.IndexFunc(book.Years, func(y accounting.Year) bool { return y.ID == in.YearID })
	var v validate.Validator
	v.Check(at >= 0, "year_id", "Choose a year of the society's accounts.")
	v.Check(slices.ContainsFunc(book.Years, func(y accounting.Year) bool { return y.ID == in.BudgetYearID }), "budget_year_id", "Choose a year of the society's accounts.")
	if err := v.Err(); err != nil {
		return err
	}
	year := book.Years[at]
	days := accounting.Span{From: year.StartsOn, Until: year.EndsOn}
	papers := Papers{Year: year.Name, From: year.StartsOn, Until: year.EndsOn, Currency: book.Currency}
	if papers.Result, err = s.books.ProfitAndLoss(ctx, p, book.ID, days); err != nil {
		return err
	}
	if papers.BalanceSheet, err = s.books.BalanceSheet(ctx, p, book.ID, days); err != nil {
		return err
	}
	if papers.Budget, err = s.books.Budget(ctx, p, book.ID, in.BudgetYearID); err != nil {
		return err
	}
	// Accounts without a plan say nothing in a budget.
	papers.Budget.Lines = slices.DeleteFunc(papers.Budget.Lines, func(l accounting.BudgetLine) bool { return l.BudgetMinor == nil })
	return s.changeGeneral(ctx, p, id, func(q *dbgen.Queries, m dbgen.OrganizationMeeting) error {
		rows, err := q.ListResolutionsSince(ctx, dbgen.ListResolutionsSinceParams{SocietyID: m.SocietyID, FromDay: year.StartsOn})
		if err != nil {
			return err
		}
		papers.Resolutions = httpx.Convert(rows, func(r dbgen.ListResolutionsSinceRow) PastResolution { return PastResolution(r) })
		if papers.Agenda, err = q.ListAgenda(ctx, id); err != nil {
			return err
		}
		if papers.Agenda == nil {
			papers.Agenda = []string{}
		}
		content, err := json.Marshal(papers)
		if err != nil {
			return err
		}
		n, err := q.SaveMeetingPapers(ctx, dbgen.SaveMeetingPapersParams{MeetingID: id, TenantID: m.TenantID, SocietyID: m.SocietyID, Content: content, PreparedBy: p.UserID})
		if err := one(n, err, errShared); err != nil {
			return err
		}
		return record(ctx, q, p, "society.meeting.prepare_papers", "meeting", id, m.SocietyID, m.Title, map[string]any{"year": year.Name, "budget_year": papers.Budget.Year})
	})
}

var errShared = apperr.Conflict("SHARED", "The owners have these papers already, so they stay as they are.")

type ShareInput struct {
	// PreparedAt is when the papers were put together that somebody looked at.
	PreparedAt time.Time `json:"prepared_at"`
}

// SharePapers gives the papers to everybody who owns a home.
func (s *Service) SharePapers(ctx context.Context, p *authorization.Principal, id uuid.UUID, in ShareInput) error {
	if _, err := s.general(ctx, p, id); err != nil {
		return err
	}
	return s.changeGeneral(ctx, p, id, func(q *dbgen.Queries, m dbgen.OrganizationMeeting) error {
		r, err := q.GetMeetingPapers(ctx, id)
		if database.IsNoRows(err) {
			return apperr.Conflict("NO_PAPERS", "Put the papers together first.")
		}
		if err != nil {
			return err
		}
		if !r.OrganizationMeetingPaper.PreparedAt.Equal(in.PreparedAt) {
			return apperr.StaleVersion()
		}
		n, err := q.ShareMeetingPapers(ctx, dbgen.ShareMeetingPapersParams{MeetingID: id, SharedBy: p.UserID})
		if err := one(n, err, errShared); err != nil {
			return err
		}
		if err := notification.Announce(ctx, q, m.TenantID, notification.Announcement{
			SocietyID: m.SocietyID, Topic: notification.Meetings, Title: "The papers for a meeting are ready: " + m.Title, Path: "/meetings/" + id.String(),
			SubjectType: "meeting", SubjectID: id, Owners: true, Except: p.UserID,
		}); err != nil {
			return err
		}
		return record(ctx, q, p, "society.meeting.share_papers", "meeting", id, m.SocietyID, m.Title, nil)
	})
}

// general loads a general meeting whose papers the principal can handle: that needs the accounts as well.
func (s *Service) general(ctx context.Context, p *authorization.Principal, id uuid.UUID) (m dbgen.GetMeetingRow, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if m, err = loadMeeting(ctx, q, p, id, authorization.CommitteeManage); err != nil {
			return err
		}
		if m.Kind == "committee" {
			return errNotGeneral
		}
		return p.Require(authorization.ReportView, authorization.Resource{ID: m.ID, TenantID: m.TenantID, SocietyID: m.SocietyID})
	})
	return m, err
}

var errNotGeneral = apperr.Conflict("NOT_GENERAL", "This is a meeting of a committee. Papers and attendance by home are for general meetings.")

func (s *Service) changeGeneral(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, dbgen.OrganizationMeeting) error) error {
	return s.changeMeeting(ctx, p, id, func(q *dbgen.Queries, m dbgen.OrganizationMeeting) error {
		if m.Kind == "committee" {
			return errNotGeneral
		}
		if m.Status == "cancelled" {
			return errMeetingClosed
		}
		return fn(q, m)
	})
}

type AttendanceInput struct {
	UnitID uuid.UUID `json:"unit_id"`
	Name   string    `json:"name"`
	CameAs string    `json:"came_as"`
}

// NoteAttendance writes down who came for a home. A second time for the same home replaces the first.
func (s *Service) NoteAttendance(ctx context.Context, p *authorization.Principal, id uuid.UUID, in AttendanceInput) error {
	return s.changeGeneral(ctx, p, id, func(q *dbgen.Queries, m dbgen.OrganizationMeeting) error {
		in.Name = strings.Join(strings.Fields(in.Name), " ")
		var v validate.Validator
		v.Text("name", in.Name, 120)
		v.OneOf("came_as", in.CameAs, "owner", "representative")
		u, err := q.GetUnit(ctx, in.UnitID)
		if err != nil && !database.IsNoRows(err) {
			return err
		}
		v.Check(err == nil && u.SocietyID == m.SocietyID && u.Status == "active", "unit_id", "Choose a home of this society.")
		if err := v.Err(); err != nil {
			return err
		}
		// Owners come early, and the list is open before the start. A day is too early for that.
		if time.Until(m.StartsAt) > 12*time.Hour {
			return apperr.Conflict("NOT_STARTED", "This meeting is not today. Note who came on the day itself.")
		}
		if err := q.NoteMeetingAttendance(ctx, dbgen.NoteMeetingAttendanceParams{
			MeetingID: id, UnitID: u.ID, TenantID: m.TenantID, SocietyID: m.SocietyID, Name: in.Name, CameAs: in.CameAs, NotedBy: p.UserID,
		}); err != nil {
			return err
		}
		return record(ctx, q, p, "society.meeting.note_attendance", "meeting", id, m.SocietyID, m.Title, map[string]any{"unit": u.Code, "came_as": in.CameAs})
	})
}

type AttendanceUnit struct {
	UnitID uuid.UUID `json:"unit_id"`
}

func (s *Service) RemoveAttendance(ctx context.Context, p *authorization.Principal, id uuid.UUID, in AttendanceUnit) error {
	return s.changeGeneral(ctx, p, id, func(q *dbgen.Queries, m dbgen.OrganizationMeeting) error {
		n, err := q.RemoveMeetingAttendance(ctx, dbgen.RemoveMeetingAttendanceParams{MeetingID: id, UnitID: in.UnitID})
		if err := one(n, err, apperr.NotFound("entry")); err != nil {
			return err
		}
		u, err := q.GetUnit(ctx, in.UnitID)
		if err != nil {
			return err
		}
		return record(ctx, q, p, "society.meeting.remove_attendance", "meeting", id, m.SocietyID, m.Title, map[string]any{"unit": u.Code})
	})
}
