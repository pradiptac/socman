// Package finance bills units, takes in their payments, records expenses and corrects what was wrong. Every
// step posts to the books through the accounting package, in the same transaction. See ADR-0018.
package finance

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
)

type Service struct {
	db    *database.DB
	files document.Store
}

func NewService(db *database.DB, files document.Store) *Service {
	return &Service{db: db, files: files}
}

func (s *Service) Routes() []httpx.Route {
	society := endpoint.Record{Param: "societyId", What: "society"}
	book := endpoint.Record{Param: "bookId", What: "book"}
	tax := endpoint.Record{Param: "taxId", What: "tax"}
	charge := endpoint.Record{Param: "chargeId", What: "charge"}
	run := endpoint.Record{Param: "billingRunId", What: "set of bills"}
	invoice := endpoint.Record{Param: "invoiceId", What: "bill"}
	payment := endpoint.Record{Param: "paymentId", What: "payment"}
	expense := endpoint.Record{Param: "expenseId", What: "expense"}
	correction := endpoint.Record{Param: "correctionId", What: "correction"}
	route := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.Permitted, Permission: permission, Handler: h}
	}
	// Expenses and corrections are in the books of clubs too.
	shared := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		r := route(method, path, permission, h)
		r.InClub = accounting.InClub(permission)
		return r
	}
	view, create, approve := authorization.InvoiceView, authorization.InvoiceCreate, authorization.InvoiceApprove
	read, setUp := authorization.ReportView, authorization.AccountManage
	return []httpx.Route{
		route("GET", "/books/{bookId}/taxes", read, endpoint.Get(book, s.Taxes)),
		route("POST", "/books/{bookId}/taxes", setUp, endpoint.Create(book, s.AddTax)),
		route("PATCH", "/taxes/{taxId}", setUp, endpoint.Act(tax, s.UpdateTax)),
		route("GET", "/books/{bookId}/charges", read, endpoint.Get(book, s.Charges)),
		route("POST", "/books/{bookId}/charges", setUp, endpoint.CreateOnce(book, s.AddCharge)),
		route("POST", "/charges/{chargeId}/change", setUp, endpoint.Make(charge, s.ChangeCharge)),
		route("POST", "/charges/{chargeId}/end", setUp, endpoint.Act(charge, s.EndCharge)),

		route("GET", "/books/{bookId}/billing-runs", create, endpoint.Page(book, s.Runs)),
		route("POST", "/books/{bookId}/billing-runs", create, endpoint.CreateOnce(book, s.PrepareRun)),
		// Whoever approves bills reads them too, which the service checks.
		route("GET", "/billing-runs/{billingRunId}", view, endpoint.Get(run, s.Run)),
		route("GET", "/billing-runs/{billingRunId}/invoices", view, s.getRunInvoices(run)),
		route("POST", "/billing-runs/{billingRunId}/prepare", create, endpoint.Do(run, s.PrepareAgain)),
		route("POST", "/billing-runs/{billingRunId}/submit", create, endpoint.Do(run, s.SubmitRun)),
		route("POST", "/billing-runs/{billingRunId}/approve", approve, endpoint.Do(run, s.ApproveRun)),
		route("POST", "/billing-runs/{billingRunId}/reject", approve, endpoint.Act(run, s.RejectRun)),
		route("POST", "/billing-runs/{billingRunId}/discard", create, endpoint.Do(run, s.DiscardRun)),

		route("GET", "/societies/{societyId}/dues", view, s.getDues(society)),
		route("GET", "/books/{bookId}/invoices", view, s.getInvoices(book)),
		route("GET", "/invoices/{invoiceId}", view, endpoint.Get(invoice, s.Invoice)),
		route("GET", "/books/{bookId}/payments", view, s.getPayments(book)),
		route("POST", "/books/{bookId}/payments", authorization.PaymentRecord, endpoint.CreateOnce(book, s.RecordPayment)),
		route("GET", "/payments/{paymentId}", view, endpoint.Get(payment, s.Payment)),

		shared("GET", "/books/{bookId}/expenses", read, s.getExpenses(book)),
		shared("POST", "/books/{bookId}/expenses", authorization.ExpenseRecord, endpoint.CreateOnce(book, s.RecordExpense)),
		shared("GET", "/expenses/{expenseId}", read, endpoint.Get(expense, s.Expense)),
		shared("PUT", "/expenses/{expenseId}/receipt", authorization.ExpenseRecord, s.putReceipt(expense)),
		shared("GET", "/expenses/{expenseId}/receipt", read, endpoint.Get(expense, s.Receipt)),

		shared("GET", "/books/{bookId}/corrections", authorization.CorrectionView, endpoint.Page(book, s.Corrections)),
		shared("POST", "/books/{bookId}/corrections", authorization.CorrectionRequest, endpoint.CreateOnce(book, s.RequestCorrection)),
		shared("GET", "/corrections/{correctionId}", authorization.CorrectionView, endpoint.Get(correction, s.Correction)),
		shared("POST", "/corrections/{correctionId}/approve", authorization.CorrectionApprove, endpoint.Do(correction, s.ApproveCorrection)),
		shared("POST", "/corrections/{correctionId}/reject", authorization.CorrectionApprove, endpoint.Act(correction, s.RejectCorrection)),
		shared("POST", "/corrections/{correctionId}/withdraw", authorization.CorrectionRequest, endpoint.Do(correction, s.WithdrawCorrection)),
	}
}

// mayRead checks a bill or payment, which belongs to a unit and is read by its owners too.
func mayRead(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, bookID uuid.UUID, readers []uuid.UUID, what string) (dbgen.FinanceBook, error) {
	b, err := q.GetBook(ctx, bookID)
	if err != nil {
		return b, err
	}
	at := accounting.At(b)
	at.Owners = readers
	if err = p.Require(authorization.InvoiceView, at); errors.Is(err, apperr.Forbidden("")) {
		err = apperr.NotFound(what)
	}
	return b, err
}

// onlyOwn returns the login whose bills are meant: the reader's, if they ask for theirs or may see no others.
func onlyOwn(r *http.Request, p *authorization.Principal, at authorization.Resource) *uuid.UUID {
	if r.URL.Query().Get("mine") == "true" || !p.Holds(authorization.InvoiceView, at) {
		return &p.UserID
	}
	return nil
}

// readable loads a book for a list of bills or payments. Residents may ask too, and get only their own.
func readable(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, bookID uuid.UUID) (dbgen.FinanceBook, error) {
	b, err := q.GetBook(ctx, bookID)
	if err := accounting.Found(err, "book"); err != nil {
		return b, err
	}
	if p.SocietyID != uuid.Nil && p.SocietyID != b.SocietyID || b.ClubID != nil && !p.Holds(authorization.InvoiceView, accounting.At(b)) {
		return b, apperr.NotFound("book")
	}
	return b, p.RequireSomewhere(authorization.InvoiceView)
}

// optionalID reads an ID from the address that may be left out.
func optionalID(r *http.Request, name string) (*uuid.UUID, error) {
	text := r.URL.Query().Get(name)
	if text == "" {
		return nil, nil //nolint:nilnil // Nothing was asked for.
	}
	id, err := uuid.Parse(text)
	if err != nil {
		return nil, apperr.BadRequest(name + " is not valid.")
	}
	return &id, nil
}

// tellOwners tells everyone who owns a unit today.
func tellOwners(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, unitID uuid.UUID, a notification.Announcement) error {
	owners, err := q.ListUnitOwnerLogins(ctx, unitID)
	if err != nil {
		return err
	}
	a.SocietyID, a.Topic = b.SocietyID, notification.Bills
	for _, id := range owners {
		a.UserID = &id
		if err := notification.Announce(ctx, q, b.TenantID, a); err != nil {
			return err
		}
	}
	return nil
}

// moved reports a step that the record has already taken or can no longer take.
func moved(n int64, err error, message string) error {
	if err == nil && n == 0 {
		return apperr.Conflict("INVALID_TRANSITION", message)
	}
	return err
}
