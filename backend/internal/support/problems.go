package support

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// Reports about problems with the application. The office of the society reads them first and can pass one on to us. Nobody at
// our side sees who wrote it. See ADR-0080.

const (
	closed = "closed"
	// problemsPerDay is how many reports one person can write within 24 hours.
	problemsPerDay = 20
	aboutProblem   = "problem_report"
)

var problem = endpoint.Record{Param: "problemId", What: "report"}

func (s *Service) problemRoutes() []httpx.Route {
	route := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.Permitted, Permission: permission, Handler: h}
	}
	manage, society := authorization.ProblemManage, endpoint.Record{Param: "societyId", What: "society"}
	return []httpx.Route{
		{Method: "GET", Path: "/me/problems", Access: httpx.SignedIn, Handler: endpoint.Mine(s.MyProblems)},
		{Method: "POST", Path: "/me/problems", Access: httpx.SignedIn, Handler: endpoint.MineCreate(s.ReportProblem)},
		{Method: "POST", Path: "/me/problems/{problemId}/picture", Access: httpx.SignedIn, Handler: s.addPicture()},
		route("GET", "/societies/{societyId}/problems", manage, s.getProblems(society)),
		route("GET", "/problems/{problemId}/picture", manage, s.officePicture()),
		route("POST", "/problems/{problemId}/close", manage, endpoint.Act(problem, s.CloseProblem)),
		route("POST", "/problems/{problemId}/pass-on", manage, endpoint.Act(problem, s.PassProblemOn)),

		route("GET", "/platform/problems", authorization.SupportView, s.getPassed),
		route("GET", "/platform/problems/{problemId}/picture", authorization.SupportView, endpoint.Get(problem, s.PassedPicture)),
		route("POST", "/platform/problems/{problemId}/answer", authorization.SupportRequest, endpoint.Act(problem, s.AnswerProblem)),
	}
}

// ownPage is an address of the application: neither "//elsewhere" nor "/\\elsewhere", which browsers take for another site.
var ownPage = regexp.MustCompile(`^/([a-zA-Z0-9_-][a-zA-Z0-9_./-]*)?$`)

type NewProblem struct {
	// Page is the address of the screen. What stands behind a question mark is dropped.
	Page  string `json:"page"`
	Words string `json:"words"`
}

func (s *Service) ReportProblem(ctx context.Context, p *authorization.Principal, in NewProblem) (id uuid.UUID, err error) {
	if p.TenantID == uuid.Nil || p.SupportID != uuid.Nil {
		return id, apperr.Conflict("NO_WORKSPACE", "Open the workspace of a society first. Your report goes to its office.")
	}
	in.Words = strings.TrimSpace(in.Words)
	if i := strings.IndexAny(in.Page, "?#"); i >= 0 {
		in.Page = in.Page[:i]
	}
	var v validate.Validator
	v.Text("words", in.Words, 2000)
	v.Text("page", in.Page, 200)
	// The office opens this address, so it has to stay within the application.
	v.Check(ownPage.MatchString(in.Page), "page", "Name the screen.")
	if err := v.Err(); err != nil {
		return id, err
	}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if err := q.LockReporter(ctx, p.UserID); err != nil {
			return err
		}
		if n, err := q.CountProblemsToday(ctx, p.UserID); err != nil {
			return err
		} else if n >= problemsPerDay {
			return apperr.Conflict("TOO_MANY", "You have written many reports today. Write the next one tomorrow, or call the office.")
		}
		row := dbgen.AddProblemParams{TenantID: p.TenantID, ReportedBy: p.UserID, Page: in.Page, Words: in.Words}
		if p.SocietyID != uuid.Nil {
			row.SocietyID = &p.SocietyID
		}
		if id, err = q.AddProblem(ctx, row); err != nil {
			return err
		}
		if row.SocietyID != nil {
			if err := notification.Announce(ctx, q, p.TenantID, notification.Announcement{
				SocietyID: p.SocietyID, Topic: notification.Maintenance, Title: "Somebody reported a problem with the application", Path: "/problems",
				SubjectType: aboutProblem, SubjectID: id, Permission: authorization.ProblemManage, AccountWide: true,
			}); err != nil {
				return err
			}
		}
		return recordProblem(ctx, q, p, "problem.report", p.TenantID, row.SocietyID, id, map[string]any{"page": in.Page})
	})
	return id, err
}

// recordProblem leaves the words out: they may be about people.
func recordProblem(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action string, tenantID uuid.UUID, societyID *uuid.UUID, id uuid.UUID, meta map[string]any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: &tenantID, SocietyID: societyID, ActorID: &p.UserID, Action: action, ResourceType: aboutProblem, ResourceID: &id, Outcome: audit.Success, Metadata: meta,
	})
}

type MyProblem struct {
	ID        uuid.UUID `json:"id"`
	Page      string    `json:"page"`
	Words     string    `json:"words"`
	CreatedAt time.Time `json:"created_at"`
	// Status is open or closed.
	Status     string  `json:"status"`
	Answer     *string `json:"answer"`
	HasPicture bool    `json:"has_picture"`
}

func (s *Service) MyProblems(ctx context.Context, p *authorization.Principal) (out []MyProblem, err error) {
	if p.TenantID == uuid.Nil || p.SupportID != uuid.Nil {
		return []MyProblem{}, nil
	}
	var societyID *uuid.UUID
	if p.SocietyID != uuid.Nil {
		societyID = &p.SocietyID
	}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		rows, err := q.ListMyProblems(ctx, dbgen.ListMyProblemsParams{UserID: p.UserID, TenantID: p.TenantID, SocietyID: societyID})
		out = httpx.Convert(rows, func(r dbgen.ListMyProblemsRow) MyProblem {
			m := MyProblem{r.ID, r.Page, r.Words, r.CreatedAt, r.Status, r.Answer, r.HasPicture}
			if r.SocietyID == nil && r.OurAnswer != nil { // No office stands between.
				m.Status, m.Answer = closed, r.OurAnswer
			}
			return m
		})
		return err
	})
	return out, err
}

// addPicture lets the person who wrote a report add one picture to it.
func (s *Service) addPicture() httpx.HandlerFunc {
	return s.shelf.AttachPhoto(problem, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (uuid.UUID, error) {
		r, err := q.GetProblem(ctx, id)
		if database.IsNoRows(err) || err == nil && (r.ReportedBy != p.UserID || r.SocietyID == nil || *r.SocietyID != p.SocietyID) {
			return uuid.Nil, apperr.NotFound("report")
		}
		if err != nil {
			return uuid.Nil, err
		}
		if r.PictureID != nil || r.Status != "open" || r.PassedOnAt != nil {
			return uuid.Nil, apperr.Conflict("TOO_LATE", "A picture can no longer be added to this report. Write a new one.")
		}
		return *r.SocietyID, nil
	}, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id, fileID uuid.UUID) error {
		if n, err := q.SetProblemPicture(ctx, dbgen.SetProblemPictureParams{PictureID: &fileID, ID: id}); err != nil {
			return err
		} else if n == 0 {
			return apperr.Conflict("TOO_LATE", "A picture can no longer be added to this report. Write a new one.")
		}
		return recordProblem(ctx, q, p, "problem.add_picture", p.TenantID, &p.SocietyID, id, nil)
	})
}

// Problem is a report as the office sees it.
type Problem struct {
	ID         uuid.UUID `json:"id"`
	Page       string    `json:"page"`
	Words      string    `json:"words"`
	ReportedBy string    `json:"reported_by"`
	CreatedAt  time.Time `json:"created_at"`
	HasPicture bool      `json:"has_picture"`
	// Status is open or closed.
	Status     string     `json:"status"`
	Answer     *string    `json:"answer"`
	ClosedBy   *string    `json:"closed_by"`
	ClosedAt   *time.Time `json:"closed_at"`
	PassedOnAt *time.Time `json:"passed_on_at"`
	PassedNote *string    `json:"passed_note"`
	// OurAnswer is what those who run the application replied.
	OurAnswer  *string    `json:"our_answer"`
	AnsweredAt *time.Time `json:"answered_at"`
}

func (s *Service) getProblems(society endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		openOnly := r.URL.Query().Get("open") == "true"
		return endpoint.Page(society, func(ctx context.Context, p *authorization.Principal, id uuid.UUID, c httpx.Cursor) (httpx.PageOf[Problem], error) {
			return s.Problems(ctx, p, id, openOnly, c)
		})(w, r)
	}
}

func (s *Service) Problems(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, openOnly bool, c httpx.Cursor) (page httpx.PageOf[Problem], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.ProblemManage, tenancy.At(society)); err != nil {
			return err
		}
		rows, err := q.ListProblems(ctx, dbgen.ListProblemsParams{SocietyID: &societyID, OpenOnly: openOnly, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListProblemsRow) (time.Time, uuid.UUID) {
				return r.PlatformProblemReport.CreatedAt, r.PlatformProblemReport.ID
			},
			func(r dbgen.ListProblemsRow) Problem {
				x := r.PlatformProblemReport
				return Problem{
					x.ID, x.Page, x.Words, r.ReportedByName, x.CreatedAt, x.PictureID != nil, x.Status, x.Answer, r.ClosedByName, x.ClosedAt, x.PassedOnAt, x.PassedNote, x.OurAnswer, x.AnsweredAt,
				}
			})
		return err
	})
	return page, err
}

// lockForOffice reads a report of the society of the office, and keeps others from changing it meanwhile.
func lockForOffice(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (dbgen.PlatformProblemReport, error) {
	r, err := q.LockProblem(ctx, id)
	if database.IsNoRows(err) || err == nil && (r.SocietyID == nil || p.SocietyID != uuid.Nil && p.SocietyID != *r.SocietyID) {
		return r, apperr.NotFound("report")
	}
	if err != nil {
		return r, err
	}
	return r, p.Require(authorization.ProblemManage, authorization.Resource{TenantID: r.TenantID, SocietyID: *r.SocietyID})
}

func (s *Service) officePicture() httpx.HandlerFunc {
	return s.shelf.Fetch(problem, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (*uuid.UUID, error) {
		r, err := lockForOffice(ctx, q, p, id)
		if err != nil {
			return nil, err
		}
		return r.PictureID, recordProblem(ctx, q, p, "problem.view_picture", r.TenantID, r.SocietyID, id, nil)
	})
}

type ProblemAnswer struct {
	Answer string `json:"answer"`
}

func (in *ProblemAnswer) check() error {
	in.Answer = strings.TrimSpace(in.Answer)
	var v validate.Validator
	v.Text("answer", in.Answer, 1000)
	return v.Err()
}

// CloseProblem ends a report with an answer for the person who wrote it.
func (s *Service) CloseProblem(ctx context.Context, p *authorization.Principal, id uuid.UUID, in ProblemAnswer) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := lockForOffice(ctx, q, p, id)
		if err != nil {
			return err
		}
		if err := in.check(); err != nil {
			return err
		}
		if r.Status == closed {
			return apperr.Conflict("CLOSED", "Somebody has already answered this report.")
		}
		if err := q.CloseProblem(ctx, dbgen.CloseProblemParams{Answer: &in.Answer, ClosedBy: &p.UserID, ID: id}); err != nil {
			return err
		}
		if err := notification.Announce(ctx, q, r.TenantID, notification.Announcement{
			SocietyID: *r.SocietyID, Topic: notification.Maintenance, Title: "The office answered your report about a problem", Path: "/my-reports",
			SubjectType: aboutProblem, SubjectID: id, UserID: &r.ReportedBy,
		}); err != nil {
			return err
		}
		return recordProblem(ctx, q, p, "problem.close", r.TenantID, r.SocietyID, id, nil)
	})
}

type PassOn struct {
	Note *string `json:"note"`
	// WithPicture lets us see the picture. It may show details of people, so the office looks at it first.
	WithPicture bool `json:"with_picture"`
}

// PassProblemOn lets us read a report. Our answer comes back to the office.
func (s *Service) PassProblemOn(ctx context.Context, p *authorization.Principal, id uuid.UUID, in PassOn) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := lockForOffice(ctx, q, p, id)
		if err != nil {
			return err
		}
		in.Note = validate.Clean(in.Note)
		var v validate.Validator
		v.Optional("note", in.Note, 1000)
		v.Check(!in.WithPicture || r.PictureID != nil, "with_picture", "This report has no picture.")
		if err := v.Err(); err != nil {
			return err
		}
		if r.PassedOnAt != nil {
			return apperr.Conflict("PASSED_ON", "This report was already passed on.")
		}
		if err := q.PassProblemOn(ctx, dbgen.PassProblemOnParams{PassedOnBy: &p.UserID, Note: in.Note, PicturePassed: in.WithPicture, ID: id}); err != nil {
			return err
		}
		return recordProblem(ctx, q, p, "problem.pass_on", r.TenantID, r.SocietyID, id, map[string]any{"picture": in.WithPicture})
	})
}

// PassedProblem is a report as we see it. It does not say who wrote it.
type PassedProblem struct {
	ID          uuid.UUID  `json:"id"`
	Page        string     `json:"page"`
	Words       string     `json:"words"`
	CreatedAt   time.Time  `json:"created_at"`
	PassedOnAt  time.Time  `json:"passed_on_at"`
	Note        *string    `json:"note"`
	HasPicture  bool       `json:"has_picture"`
	TenantName  string     `json:"tenant_name"`
	SocietyName *string    `json:"society_name"`
	Answer      *string    `json:"answer"`
	AnsweredBy  *string    `json:"answered_by"`
	AnsweredAt  *time.Time `json:"answered_at"`
}

func (s *Service) getPassed(w http.ResponseWriter, r *http.Request) error {
	c, err := httpx.ParseCursor(r)
	if err != nil {
		return err
	}
	page, err := s.PassedProblems(r.Context(), authorization.FromContext(r.Context()), r.URL.Query().Get("open") == "true", c)
	if err != nil {
		return err
	}
	return httpx.Page(w, r, page)
}

func (s *Service) PassedProblems(ctx context.Context, p *authorization.Principal, openOnly bool, c httpx.Cursor) (page httpx.PageOf[PassedProblem], err error) {
	if err := p.Require(authorization.SupportView, authorization.Resource{}); err != nil {
		return page, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		rows, err := q.ListPassedProblems(ctx, dbgen.ListPassedProblemsParams{OpenOnly: openOnly, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListPassedProblemsRow) (time.Time, uuid.UUID) { return r.PassedOnAt, r.ID },
			func(r dbgen.ListPassedProblemsRow) PassedProblem {
				return PassedProblem{
					r.ID, r.Page, r.Words, r.CreatedAt, r.PassedOnAt, r.PassedNote, r.PicturePassed, r.TenantName, r.SocietyName, r.OurAnswer, r.AnsweredByName, r.AnsweredAt,
				}
			})
		return err
	})
	return page, err
}

// lockPassed reads a report that was passed on to us. All others do not exist for us.
func lockPassed(ctx context.Context, q *dbgen.Queries, id uuid.UUID) (dbgen.PlatformProblemReport, error) {
	r, err := q.LockProblem(ctx, id)
	if database.IsNoRows(err) || err == nil && r.PassedOnAt == nil {
		return r, apperr.NotFound("report")
	}
	return r, err
}

func (s *Service) PassedPicture(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out document.Download, err error) {
	if err := p.Require(authorization.SupportView, authorization.Resource{}); err != nil {
		return out, err
	}
	var file dbgen.DocumentsFile
	if err := s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		r, err := lockPassed(ctx, q, id)
		if err != nil {
			return err
		}
		if !r.PicturePassed {
			return apperr.NotFound("picture")
		}
		if file, err = q.GetFile(ctx, *r.PictureID); err != nil {
			return err
		}
		return recordProblem(ctx, q, p, "problem.view_picture", r.TenantID, r.SocietyID, id, nil)
	}); err != nil {
		return out, err
	}
	return document.Open(ctx, s.store, file)
}

// AnswerProblem tells the office what we think. Whoever wrote the report hears from the office.
func (s *Service) AnswerProblem(ctx context.Context, p *authorization.Principal, id uuid.UUID, in ProblemAnswer) error {
	if err := p.Require(authorization.SupportRequest, authorization.Resource{}); err != nil {
		return err
	}
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		r, err := lockPassed(ctx, q, id)
		if err != nil {
			return err
		}
		if err := in.check(); err != nil {
			return err
		}
		if r.AnsweredAt != nil {
			return apperr.Conflict("CLOSED", "Somebody has already answered this report.")
		}
		if err := q.AnswerProblem(ctx, dbgen.AnswerProblemParams{Answer: &in.Answer, AnsweredBy: &p.UserID, ID: id}); err != nil {
			return err
		}
		if r.SocietyID != nil {
			if err := notification.Announce(ctx, q, r.TenantID, notification.Announcement{
				SocietyID: *r.SocietyID, Topic: notification.Maintenance, Title: "There is an answer to a report that you passed on", Path: "/problems",
				SubjectType: aboutProblem, SubjectID: id, Permission: authorization.ProblemManage, AccountWide: true,
			}); err != nil {
				return err
			}
		}
		return recordProblem(ctx, q, p, "problem.answer", r.TenantID, r.SocietyID, id, nil)
	})
}
