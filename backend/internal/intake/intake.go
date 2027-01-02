// Package intake brings in what a society has in a table: units, people, vehicles and unpaid dues. A file is
// checked as a whole. It is saved in one go or not at all, and the file itself is not kept. See ADR-0043.
package intake

import (
	"context"
	"crypto/sha256"
	"net/http"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/finance"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// maxShown is how many mistakes an answer lists. The rest shows after these are corrected.
const maxShown = 200

type Service struct {
	db    *database.DB
	bills *finance.Service
}

func NewService(db *database.DB, bills *finance.Service) *Service { return &Service{db, bills} }

// Problem is something to correct in the file.
type Problem struct {
	// Row counts as Excel does.
	Row     int    `json:"row"`
	Column  string `json:"column"`
	Message string `json:"message"`
}

// Report says what is wrong with a file, or what it brings.
type Report struct {
	// Saved is false after a check, and whenever there is a problem.
	Saved        bool      `json:"saved"`
	Rows         int       `json:"rows"`
	Problems     []Problem `json:"problems"`
	ProblemCount int       `json:"problem_count"`
	Brings       Brings    `json:"brings"`
	// RunID is the set of bills that was prepared.
	RunID *uuid.UUID `json:"run_id"`
}

// Brings counts what would be new, or is.
type Brings struct {
	Buildings  int `json:"buildings"`
	Units      int `json:"units"`
	People     int `json:"people"`
	Known      int `json:"known"`
	Owners     int `json:"owners"`
	Households int `json:"households"`
	Vehicles   int `json:"vehicles"`
	Bills      int `json:"bills"`
	Payments   int `json:"payments"`
	Readings   int `json:"readings"`
	// TotalMinor is what the bills or the payments come to.
	TotalMinor int64 `json:"total_minor"`
}

func (r *Report) wrong(row int, column, message string) {
	r.ProblemCount++
	if len(r.Problems) < maxShown {
		r.Problems = append(r.Problems, Problem{row, column, message})
	}
}

func (s *Service) Routes() []httpx.Route {
	route := func(path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: "POST", Path: path, Access: httpx.Permitted, Permission: permission, Handler: h}
	}
	return []httpx.Route{
		route("/societies/{societyId}/uploads/units", authorization.UnitManage, s.take("units", unitColumns, saveUnits, authorization.UnitManage)),
		route("/societies/{societyId}/uploads/people", authorization.ResidentManage, s.take("people", peopleColumns, savePeople,
			authorization.ResidentManage, authorization.UnitManage, authorization.OwnershipVerify)),
		route("/societies/{societyId}/uploads/vehicles", authorization.VehicleManage, s.take("vehicles", vehicleColumns, saveVehicles, authorization.VehicleManage)),
		route("/books/{bookId}/uploads/dues", authorization.InvoiceCreate, s.postDues),
		route("/books/{bookId}/uploads/bills", authorization.InvoiceCreate, s.postBills),
		route("/books/{bookId}/uploads/payments", authorization.PaymentRecord, s.postPayments),
		route("/meters/{meterId}/uploads/readings", authorization.MeterRecord, s.postReadings),
	}
}

// job is one upload while it is looked at.
type job struct {
	*table
	q       *dbgen.Queries
	p       *authorization.Principal
	society dbgen.PlatformSociety
	// ownersChecked says that someone compared the owners with their papers.
	ownersChecked bool
}

// take makes the handler for one kind of file. fn reads the rows, and saves them when it returns a function.
func (s *Service) take(kind string, columns []column, fn func(context.Context, *job) (save func() error, err error), permissions ...string) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, "societyId", "society")
		if err != nil {
			return err
		}
		ctx, p := r.Context(), authorization.FromContext(r.Context())
		inSociety := func(run func(*dbgen.Queries, dbgen.PlatformSociety) error) error {
			return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
				society, err := tenancy.LoadSociety(ctx, q, p, id)
				if err != nil {
					return err
				}
				for _, permission := range permissions {
					if err := p.Require(permission, tenancy.At(society)); err != nil {
						return err
					}
				}
				return run(q, society)
			})
		}
		// Nobody sends a file for nothing.
		if err := inSociety(func(*dbgen.Queries, dbgen.PlatformSociety) error { return nil }); err != nil {
			return err
		}
		body, table, err := receive(w, r, columns, maxRows)
		if err != nil {
			return err
		}
		out := table.Report
		if err := inSociety(func(q *dbgen.Queries, society dbgen.PlatformSociety) error {
			work := func() (*Report, error) {
				save, err := fn(ctx, &job{table, q, p, society, r.URL.Query().Get("owners_checked") == "true"})
				if err != nil || checkOnly(r) || table.ProblemCount > 0 {
					return table.Report, err
				}
				if err := save(); err != nil {
					return nil, err
				}
				table.Saved = true
				return table.Report, audit.Record(ctx, q, audit.Event{
					TenantID: &p.TenantID, SocietyID: &id, ActorID: &p.UserID, Action: "intake." + kind + ".save",
					ResourceType: "society", ResourceID: &id, Outcome: audit.Success,
					Metadata: map[string]any{"rows": table.Rows, "brings": table.Brings},
				})
			}
			if checkOnly(r) {
				_, err := work()
				return err
			}
			var err error
			out, err = idempotency.Do(ctx, q, idempotency.Request{
				Key: r.Header.Get("Idempotency-Key"), Operation: "intake." + kind, TenantID: &p.TenantID, ActorID: p.UserID, Input: []any{id, sha256.Sum256(body)},
			}, work)
			return err
		}); err != nil {
			return err
		}
		return httpx.OK(w, r, http.StatusOK, out)
	}
}

// checkOnly is true when nothing is to be saved. It is so unless the caller says otherwise.
func checkOnly(r *http.Request) bool { return r.URL.Query().Get("save") != "true" }

func receive(w http.ResponseWriter, r *http.Request, columns []column, most int) ([]byte, *table, error) {
	_, body, err := document.ReceiveBytes(w, r, maxFile, "Choose a file of at most 5 MB.")
	if err != nil {
		return nil, nil, err
	}
	table, err := read(body, columns, most)
	return body, table, err
}
