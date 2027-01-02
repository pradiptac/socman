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
	"github.com/pradiptac/socman/backend/internal/finance/billlink"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
)

type Service struct {
	db    *database.DB
	files document.Store
	shelf document.Shelf
	links billlink.Service
}

func NewService(db *database.DB, files document.Store) *Service {
	return &Service{db: db, files: files, shelf: document.NewShelf(db, files), links: billlink.New(db)}
}

func (s *Service) Routes() []httpx.Route {
	society := endpoint.Record{Param: "societyId", What: "society"}
	book := endpoint.Record{Param: "bookId", What: "book"}
	tax := endpoint.Record{Param: "taxId", What: "tax"}
	charge := endpoint.Record{Param: "chargeId", What: "charge"}
	run := endpoint.Record{Param: "billingRunId", What: "set of bills"}
	invoice := endpoint.Record{Param: "invoiceId", What: "bill"}
	payment := endpoint.Record{Param: "paymentId", What: "payment"}
	deposit := endpoint.Record{Param: "depositId", What: "deposit"}
	fixed := endpoint.Record{Param: "fixedDepositId", What: "fixed deposit"}
	payer := endpoint.Record{Param: "payerId", What: "payer"}
	payerDue := endpoint.Record{Param: "payerDueId", What: "monthly amount"}
	payerRun := endpoint.Record{Param: "payerRunId", What: "set of bills"}
	payerBill := endpoint.Record{Param: "payerBillId", What: "bill"}
	claim := endpoint.Record{Param: "paymentClaimId", What: "reported payment"}
	meter := endpoint.Record{Param: "meterId", What: "meter"}
	reading := endpoint.Record{Param: "meterReadingId", What: "reading"}
	bank := endpoint.Record{Param: "moneyAccountId", What: "bank account"}
	statement := endpoint.Record{Param: "bankStatementId", What: "statement"}
	line := endpoint.Record{Param: "bankLineId", What: "line"}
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

		route("POST", "/payments/{paymentId}/free", authorization.PaymentRecord, endpoint.Do(payment, s.FreePayment)),

		route("GET", "/books/{bookId}/bill-settings", authorization.BookManage, endpoint.Get(book, s.BillSettings)),
		route("PUT", "/books/{bookId}/bill-settings", authorization.BookManage, endpoint.Act(book, s.SetBillSettings)),
		route("PUT", "/books/{bookId}/logo", authorization.BookManage, s.putLogo(book)),
		route("DELETE", "/books/{bookId}/logo", authorization.BookManage, endpoint.Do(book, s.RemoveLogo)),
		route("GET", "/books/{bookId}/logo", view, s.getLogo(book)),

		route("GET", "/books/{bookId}/deposits", view, s.getDeposits(book)),
		route("POST", "/books/{bookId}/deposits", authorization.PaymentRecord, endpoint.CreateOnce(book, s.TakeDeposit)),
		route("GET", "/deposits/{depositId}", view, endpoint.Get(deposit, s.Deposit)),

		shared("GET", "/books/{bookId}/fixed-deposits", authorization.JournalView, endpoint.Get(book, s.FixedDeposits)),
		shared("POST", "/books/{bookId}/fixed-deposits", authorization.JournalCreate, endpoint.CreateOnce(book, s.AddFixedDeposit)),
		shared("GET", "/books/{bookId}/store-value", authorization.JournalView, endpoint.Get(book, s.StoreValue)),
		shared("PUT", "/books/{bookId}/store-value", authorization.BookManage, endpoint.Act(book, s.SwitchStore)),
		shared("POST", "/books/{bookId}/store-value/entry", authorization.JournalCreate, endpoint.Do(book, s.EnterStore)),
		shared("GET", "/fixed-deposits/{fixedDepositId}", authorization.JournalView, endpoint.Get(fixed, s.FixedDeposit)),
		shared("POST", "/fixed-deposits/{fixedDepositId}/interest", authorization.JournalCreate, endpoint.CreateOnce(fixed, s.AddInterest)),
		shared("POST", "/fixed-deposits/{fixedDepositId}/end", authorization.JournalCreate, endpoint.CreateOnce(fixed, s.EndFixedDeposit)),
		shared("POST", "/fixed-deposits/{fixedDepositId}/remove", authorization.JournalCreate, endpoint.Do(fixed, s.RemoveFixedDeposit)),

		// Whoever owns a home may read its bills, but not these, which the service checks.
		route("GET", "/books/{bookId}/payers", view, endpoint.Get(book, s.Payers)),
		route("POST", "/books/{bookId}/payers", create, endpoint.CreateOnce(book, s.AddPayer)),
		route("GET", "/payers/{payerId}", view, endpoint.Get(payer, s.Payer)),
		route("PATCH", "/payers/{payerId}", create, endpoint.Act(payer, s.UpdatePayer)),
		route("POST", "/payers/{payerId}/dues", create, endpoint.Create(payer, s.AddPayerDue)),
		route("POST", "/payers/{payerId}/link", create, endpoint.Get(payer, s.MakePayerLink)),
		route("POST", "/payers/{payerId}/link/stop", create, endpoint.Do(payer, s.StopPayerLink)),
		{Method: "POST", Path: "/bill-links/look", Access: httpx.Public, Handler: s.postOwnBills},
		{Method: "POST", Path: "/bill-links/bill", Access: httpx.Public, Handler: s.postOwnBill},
		route("POST", "/payer-dues/{payerDueId}/end", create, endpoint.Act(payerDue, s.EndPayerDue)),
		route("DELETE", "/payer-dues/{payerDueId}", create, endpoint.Do(payerDue, s.RemovePayerDue)),
		route("GET", "/books/{bookId}/payer-runs", view, endpoint.Page(book, s.PayerRuns)),
		route("POST", "/books/{bookId}/payer-runs", create, endpoint.CreateOnce(book, s.PreparePayerRun)),
		route("GET", "/payer-runs/{payerRunId}", view, endpoint.Get(payerRun, s.PayerRun)),
		route("POST", "/payer-runs/{payerRunId}/approve", approve, endpoint.Do(payerRun, s.ApprovePayerRun)),
		route("POST", "/payer-runs/{payerRunId}/reject", approve, endpoint.Act(payerRun, s.RejectPayerRun)),
		route("POST", "/payer-runs/{payerRunId}/withdraw", create, endpoint.Do(payerRun, s.WithdrawPayerRun)),
		route("GET", "/payer-bills/{payerBillId}", view, endpoint.Get(payerBill, s.PayerBill)),
		route("POST", "/payer-bills/{payerBillId}/payments", authorization.PaymentRecord, endpoint.CreateOnce(payerBill, s.RecordPayerPayment)),

		route("GET", "/books/{bookId}/payment-claims", view, s.getClaims(book)),
		route("POST", "/books/{bookId}/payment-claims", authorization.PaymentReport, endpoint.CreateOnce(book, s.ReportPayment)),
		route("GET", "/payment-claims/{paymentClaimId}", view, endpoint.Get(claim, s.Claim)),
		route("POST", "/payment-claims/{paymentClaimId}/confirm", authorization.PaymentRecord, endpoint.Make(claim, s.ConfirmClaim)),
		route("POST", "/payment-claims/{paymentClaimId}/decline", authorization.PaymentRecord, endpoint.Act(claim, s.DeclineClaim)),
		route("POST", "/payment-claims/{paymentClaimId}/withdraw", authorization.PaymentReport, endpoint.Do(claim, s.WithdrawClaim)),
		route("PUT", "/payment-claims/{paymentClaimId}/photo", authorization.PaymentReport, s.putClaimPhoto(claim)),
		route("GET", "/payment-claims/{paymentClaimId}/photo", view, s.getClaimPhoto(claim)),

		route("GET", "/books/{bookId}/meters", authorization.MeterRecord, endpoint.Get(book, s.Meters)),
		route("POST", "/books/{bookId}/meters", setUp, endpoint.Create(book, s.AddMeter)),
		route("GET", "/meters/{meterId}/readings", authorization.MeterRecord, endpoint.Get(meter, s.Readings)),
		route("POST", "/meters/{meterId}/readings", authorization.MeterRecord, endpoint.Act(meter, s.AddReadings)),
		route("DELETE", "/meter-readings/{meterReadingId}", authorization.MeterRecord, endpoint.Do(reading, s.RemoveReading)),

		shared("GET", "/books/{bookId}/expenses", read, s.getExpenses(book)),
		shared("POST", "/books/{bookId}/expenses", authorization.ExpenseRecord, endpoint.CreateOnce(book, s.RecordExpense)),
		shared("GET", "/expenses/{expenseId}", read, endpoint.Get(expense, s.Expense)),
		shared("POST", "/expenses/{expenseId}/approve", authorization.CorrectionApprove, endpoint.Do(expense, s.ApproveExpense)),
		shared("POST", "/expenses/{expenseId}/reject", authorization.CorrectionApprove, endpoint.Act(expense, s.RejectExpense)),
		shared("POST", "/expenses/{expenseId}/withdraw", authorization.ExpenseRecord, endpoint.Do(expense, s.WithdrawExpense)),
		shared("PUT", "/expenses/{expenseId}/receipt", authorization.ExpenseRecord, s.putReceipt(expense)),
		shared("GET", "/expenses/{expenseId}/receipt", read, endpoint.Get(expense, s.Receipt)),

		shared("GET", "/money-accounts/{moneyAccountId}/bank-statements", read, endpoint.Get(bank, s.Statements)),
		shared("POST", "/money-accounts/{moneyAccountId}/bank-statements", authorization.BankReconcile, s.postStatement(bank)),
		shared("DELETE", "/bank-statements/{bankStatementId}", authorization.BankReconcile, endpoint.Do(statement, s.RemoveStatement)),
		shared("GET", "/money-accounts/{moneyAccountId}/bank-lines", read, s.getStatementLines(bank)),
		shared("POST", "/bank-lines/{bankLineId}/match", authorization.BankReconcile, endpoint.Act(line, s.MatchLine)),
		shared("POST", "/bank-lines/{bankLineId}/record", authorization.BankReconcile, endpoint.Act(line, s.RecordLine)),
		shared("POST", "/bank-lines/{bankLineId}/set-aside", authorization.BankReconcile, endpoint.Act(line, s.SetLineAside)),
		shared("POST", "/bank-lines/{bankLineId}/reopen", authorization.BankReconcile, endpoint.Do(line, s.ReopenLine)),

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
