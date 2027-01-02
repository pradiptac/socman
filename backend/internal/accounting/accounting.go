// Package accounting keeps the books: accounts, months, entries, reports and the comparison with the bank.
// It is the only package that writes entries. Others ask it to post in their own transaction. See ADR-0003.
package accounting

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
)

// MaxAmount is the largest amount that someone can enter, in the smallest unit of the currency. Sums of
// many such amounts still fit a number of JavaScript exactly.
const MaxAmount = 1_000_000_000_000

type Service struct{ db *database.DB }

func NewService(db *database.DB) *Service { return &Service{db: db} }

func (s *Service) Routes() []httpx.Route {
	society := endpoint.Record{Param: "societyId", What: "society"}
	book := endpoint.Record{Param: "bookId", What: "book"}
	period := endpoint.Record{Param: "periodId", What: "month"}
	account := endpoint.Record{Param: "accountId", What: "account"}
	money := endpoint.Record{Param: "moneyAccountId", What: "bank account"}
	journal := endpoint.Record{Param: "journalId", What: "entry"}
	comparison := endpoint.Record{Param: "reconciliationId", What: "comparison"}
	route := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.Permitted, Permission: permission, InClub: InClub(permission), Handler: h}
	}
	club := endpoint.Record{Param: "clubId", What: "club"}
	view, manage, setUp := authorization.ReportView, authorization.BookManage, authorization.AccountManage
	return []httpx.Route{
		route("GET", "/societies/{societyId}/books", view, endpoint.Get(society, s.Books)),
		route("POST", "/societies/{societyId}/books", manage, endpoint.Create(society, s.OpenBook)),
		route("GET", "/clubs/{clubId}/books", authorization.ClubAccountingView, endpoint.Get(club, s.ClubBooks)),
		route("POST", "/clubs/{clubId}/books", authorization.ClubAccountingManage, endpoint.Create(club, s.OpenClubBook)),
		route("PATCH", "/books/{bookId}", manage, endpoint.Act(book, s.UpdateBook)),
		route("POST", "/books/{bookId}/years", manage, endpoint.Do(book, s.AddYear)),
		route("POST", "/periods/{periodId}/close", manage, endpoint.Do(period, s.ClosePeriod)),
		route("POST", "/periods/{periodId}/reopen", manage, endpoint.Act(period, s.ReopenPeriod)),

		route("GET", "/books/{bookId}/accounts", view, endpoint.Get(book, s.Accounts)),
		route("POST", "/books/{bookId}/accounts", setUp, endpoint.Create(book, s.AddAccount)),
		route("PATCH", "/accounts/{accountId}", setUp, endpoint.Act(account, s.UpdateAccount)),
		route("GET", "/accounts/{accountId}/ledger", view, overTime(account, s.Ledger)),
		route("GET", "/books/{bookId}/money-accounts", view, endpoint.Get(book, s.MoneyAccounts)),
		route("POST", "/books/{bookId}/money-accounts", setUp, endpoint.Create(book, s.AddMoneyAccount)),
		route("PATCH", "/money-accounts/{moneyAccountId}", setUp, endpoint.Act(money, s.UpdateMoneyAccount)),

		route("GET", "/books/{bookId}/journals", authorization.JournalView, s.getJournals(book)),
		route("POST", "/books/{bookId}/journals", authorization.JournalCreate, endpoint.CreateOnce(book, s.AddJournal)),
		route("GET", "/journals/{journalId}", authorization.JournalView, endpoint.Get(journal, s.Journal)),
		route("PUT", "/journals/{journalId}", authorization.JournalCreate, endpoint.Act(journal, s.UpdateJournal)),
		route("POST", "/journals/{journalId}/post", authorization.JournalPost, endpoint.Act(journal, s.PostJournal)),
		route("POST", "/journals/{journalId}/discard", authorization.JournalCreate, endpoint.Do(journal, s.DiscardJournal)),

		route("GET", "/money-accounts/{moneyAccountId}/reconciliations", view, endpoint.Get(money, s.Reconciliations)),
		route("POST", "/money-accounts/{moneyAccountId}/reconciliations", authorization.BankReconcile, endpoint.Create(money, s.StartReconciliation)),
		route("GET", "/reconciliations/{reconciliationId}", view, endpoint.Get(comparison, s.Reconciliation)),
		route("POST", "/reconciliations/{reconciliationId}/lines", authorization.BankReconcile, endpoint.Act(comparison, s.MarkLines)),
		route("POST", "/reconciliations/{reconciliationId}/finish", authorization.BankReconcile, endpoint.Do(comparison, s.FinishReconciliation)),
		route("POST", "/reconciliations/{reconciliationId}/discard", authorization.BankReconcile, endpoint.Do(comparison, s.DiscardReconciliation)),

		route("GET", "/books/{bookId}/budget", view, s.getBudget(book)),
		route("PUT", "/books/{bookId}/budget", authorization.BudgetManage, endpoint.Act(book, s.SetBudget)),
		route("GET", "/books/{bookId}/budget-months", view, s.getMonthlyBudget(book)),
		route("PUT", "/books/{bookId}/budget-months", authorization.BudgetManage, endpoint.Act(book, s.SetMonthlyBudget)),
		route("GET", "/books/{bookId}/trial-balance", view, overTime(book, s.TrialBalance)),
		route("GET", "/books/{bookId}/profit-and-loss", view, overTime(book, s.ProfitAndLoss)),
		route("GET", "/books/{bookId}/balance-sheet", view, overTime(book, s.BalanceSheet)),
		route("GET", "/books/{bookId}/export", authorization.ReportExport, s.export(book)),
		route("GET", "/books/{bookId}/tally", authorization.ReportExport, s.exportTally(book)),
	}
}

// At is the book as a place where records are. A club's book lies in the club, which grants for the society
// do not reach.
func At(b dbgen.FinanceBook) authorization.Resource {
	r := authorization.Resource{ID: b.ID, TenantID: b.TenantID, SocietyID: b.SocietyID}
	if b.ClubID != nil {
		r.ClubID = *b.ClubID
	}
	return r
}

// inClub says what somebody needs in a club to do in its book what the key allows in that of the society.
// What is not here, such as bills for units, does not exist in the book of a club.
var inClub = map[string]string{
	authorization.ReportView:        authorization.ClubAccountingView,
	authorization.ReportExport:      authorization.ClubAccountingView,
	authorization.JournalView:       authorization.ClubAccountingView,
	authorization.CorrectionView:    authorization.ClubAccountingView,
	authorization.JournalCreate:     authorization.ClubAccountingManage,
	authorization.JournalPost:       authorization.ClubAccountingManage,
	authorization.ExpenseRecord:     authorization.ClubAccountingManage,
	authorization.BookManage:        authorization.ClubAccountingManage,
	authorization.AccountManage:     authorization.ClubAccountingManage,
	authorization.BankReconcile:     authorization.ClubAccountingManage,
	authorization.CorrectionRequest: authorization.ClubAccountingManage,
	authorization.CorrectionApprove: authorization.ClubAccountingManage,
	authorization.BudgetManage:      authorization.ClubAccountingManage,
}

// InClub is the permission of a club that stands for one of the society, or "".
func InClub(permission string) string { return inClub[permission] }

// TellDeciders tells those who decide about corrections in a book, except the person who did it.
func TellDeciders(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, a notification.Announcement) error {
	a.SocietyID, a.Topic, a.ClubID, a.AccountWide, a.Except = b.SocietyID, notification.Bills, b.ClubID, b.ClubID == nil, p.UserID
	a.Permission = authorization.CorrectionApprove
	if b.ClubID != nil {
		a.Permission = InClub(a.Permission)
	}
	return notification.Announce(ctx, q, b.TenantID, a)
}

// May reports whether the principal can use the permission in a book.
func May(p *authorization.Principal, b dbgen.FinanceBook, permission string) bool {
	return allow(nil, p, b, permission, "") == nil
}

// Load reads the book that a record belongs to and checks that the principal may use the permission there.
// What names the record for someone who may not know that it exists.
func Load(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission, what string) (dbgen.FinanceBook, error) {
	b, err := q.GetBook(ctx, id)
	return b, allow(err, p, b, permission, what)
}

// Lock is Load for a change to what the book holds. Such changes happen one after another.
func Lock(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission, what string) (dbgen.FinanceBook, error) {
	b, err := q.LockBook(ctx, id)
	return b, allow(err, p, b, permission, what)
}

func allow(err error, p *authorization.Principal, b dbgen.FinanceBook, permission, what string) error {
	if database.IsNoRows(err) || err == nil && p.SocietyID != uuid.Nil && p.SocietyID != b.SocietyID {
		return apperr.NotFound(what)
	}
	if err != nil {
		return err
	}
	if b.ClubID == nil {
		// Someone who got here by working for a club learns nothing about the book of the society.
		if err = p.Require(permission, At(b)); errors.Is(err, apperr.Forbidden("")) && p.RequireSomewhere(permission) != nil {
			return apperr.NotFound(what)
		}
		return err
	}
	if err = p.Require(InClub(permission), At(b)); errors.Is(err, apperr.Forbidden("")) && !p.Holds(authorization.ClubAccountingView, At(b)) {
		return apperr.NotFound(what)
	}
	return err
}

// Found turns a missing row into "not found".
func Found(err error, what string) error {
	if database.IsNoRows(err) {
		return apperr.NotFound(what)
	}
	return err
}

// InBook runs fn once the principal may use the permission on the book.
func InBook(ctx context.Context, db *database.DB, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.FinanceBook) error) error {
	return db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		b, err := Load(ctx, q, p, id, permission, "book")
		if err != nil {
			return err
		}
		return fn(q, b)
	})
}

// ChangeBook is InBook for changes to what the book holds.
func ChangeBook(ctx context.Context, db *database.DB, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.FinanceBook) error) error {
	return db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		b, err := Lock(ctx, q, p, id, permission, "book")
		if err != nil {
			return err
		}
		return fn(q, b)
	})
}

// Once runs fn for a new record that a repeated request must not create twice.
func Once(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, operation, key string, input any, fn func() (uuid.UUID, error)) (uuid.UUID, error) {
	return idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: operation, TenantID: &p.TenantID, ActorID: p.UserID, Input: input}, fn)
}

// One reports a change that someone else overtook.
func One(n int64, err error) error {
	if err == nil && n == 0 {
		return apperr.StaleVersion()
	}
	return err
}

// Field reports a mistake in a single field.
func Field(name, message string) error {
	return apperr.Invalid(apperr.Detail{Field: name, Message: message})
}

// Record writes the audit event of a change in a book. Target names the record in words.
func Record(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, action, kind string, id uuid.UUID, target string, meta map[string]any) error {
	if meta == nil {
		meta = map[string]any{}
	}
	meta["target"] = target
	for key := range meta {
		if strings.HasSuffix(key, "_minor") {
			meta["currency"] = b.Currency // An amount says nothing without it.
			break
		}
	}
	return audit.Record(ctx, q, audit.Event{
		TenantID: &b.TenantID, SocietyID: &b.SocietyID, ActorID: &p.UserID, Action: action,
		ResourceType: kind, ResourceID: &id, Outcome: audit.Success, Metadata: meta,
	})
}

// Day is the calendar day of a moment, where it is.
func Day(t time.Time) pgtype.Date {
	y, m, d := t.Date()
	return pgtype.Date{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Valid: true}
}

// Today is the date at the society.
func Today(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID) (pgtype.Date, error) {
	society, err := q.GetSociety(ctx, societyID)
	if err != nil {
		return pgtype.Date{}, err
	}
	loc, err := time.LoadLocation(society.Timezone)
	return Day(time.Now().In(loc)), err
}
