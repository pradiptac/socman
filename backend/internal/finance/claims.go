package finance

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// An owner reports a payment. That changes nothing in the books: only the office, once it has seen the money,
// turns the report into a payment. See ADR-0048.
const (
	claimReported  = "reported"
	claimConfirmed = "confirmed"
	claimDeclined  = "declined"
	claimWithdrawn = "withdrawn"

	maxOpenClaims = 20
)

type ClaimListItem struct {
	ID          uuid.UUID   `json:"id"`
	UnitID      uuid.UUID   `json:"unit_id"`
	UnitCode    string      `json:"unit_code"`
	Method      string      `json:"method"`
	Reference   string      `json:"reference"`
	PaidOn      pgtype.Date `json:"paid_on"`
	AmountMinor int64       `json:"amount_minor"`
	HasPhoto    bool        `json:"has_photo"`
	Status      string      `json:"status"`
	ReportedBy  string      `json:"reported_by"`
	ReportedAt  time.Time   `json:"reported_at"`
}

func (s *Service) getClaims(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		ctx, p := r.Context(), authorization.FromContext(r.Context())
		id, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		c, err := httpx.ParseCursor(r)
		if err != nil {
			return err
		}
		var page httpx.PageOf[ClaimListItem]
		if err := s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
			b, err := readable(ctx, q, p, id)
			if err != nil {
				return err
			}
			rows, err := q.ListPaymentClaims(ctx, dbgen.ListPaymentClaimsParams{
				BookID: id, WaitingOnly: r.URL.Query().Get("waiting") == "true", OnlyFor: onlyOwn(r, p, accounting.At(b)),
				BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
			})
			page = httpx.NewPage(rows, c,
				func(r dbgen.ListPaymentClaimsRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
				func(r dbgen.ListPaymentClaimsRow) ClaimListItem {
					return ClaimListItem{r.ID, r.UnitID, r.UnitCode, r.Method, r.Reference, r.PaidOn, r.AmountMinor, r.PhotoFileID != nil, r.Status, r.ReportedByName, r.CreatedAt}
				})
			return err
		}); err != nil {
			return err
		}
		return httpx.Page(w, r, page)
	}
}

type NewClaim struct {
	UnitID uuid.UUID `json:"unit_id"`
	// InvoiceID is the bill that the payment is for, if it is for one.
	InvoiceID   *uuid.UUID  `json:"invoice_id"`
	Method      string      `json:"method"`
	Reference   string      `json:"reference"`
	PaidOn      pgtype.Date `json:"paid_on"`
	AmountMinor int64       `json:"amount_minor"`
	Note        *string     `json:"note"`
}

// ReportPayment tells the office that money was sent for a unit of the reporter.
func (s *Service) ReportPayment(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in NewClaim, key string) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		b, err := readable(ctx, q, p, bookID)
		if err != nil {
			return err
		}
		if b.ClubID != nil {
			return apperr.NotFound("book")
		}
		id, err = accounting.Once(ctx, q, p, "finance.payment.report", key, in, func() (uuid.UUID, error) { return report(ctx, q, p, b, in) })
		return err
	})
	return id, err
}

func report(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, in NewClaim) (uuid.UUID, error) {
	today, err := accounting.Today(ctx, q, b.SocietyID)
	if err != nil {
		return uuid.Nil, err
	}
	in.Note = validate.Clean(in.Note)
	var v validate.Validator
	if reference := accounting.MoneyMoved(&v, in.Method, &in.Reference, in.AmountMinor); reference != nil {
		in.Reference = *reference
	} else {
		in.Reference = ""
		v.Check(in.Method == "cheque", "reference", "Enter the number of the transfer.") // A cheque without one was refused already.
	}
	v.OneOf("method", in.Method, "transfer", "upi", "cheque")
	v.Optional("note", in.Note, 500)
	accounting.NotInFuture(&v, "paid_on", in.PaidOn, today)
	v.Check(!in.PaidOn.Valid || !in.PaidOn.Time.Before(today.Time.AddDate(-1, 0, 0)), "paid_on", "Choose a day in the last 12 months.")
	if err := v.Err(); err != nil {
		return uuid.Nil, err
	}
	owns, err := q.UnitOwnedBy(ctx, dbgen.UnitOwnedByParams{UnitID: in.UnitID, UserID: p.UserID})
	if err != nil {
		return uuid.Nil, err
	}
	unit, err := q.GetUnit(ctx, in.UnitID)
	if err != nil && !database.IsNoRows(err) {
		return uuid.Nil, err
	}
	at := accounting.At(b)
	at.Owners = []uuid.UUID{p.UserID}
	if !owns || unit.SocietyID != b.SocietyID || !p.Holds(authorization.PaymentReport, at) {
		return uuid.Nil, accounting.Field("unit_id", "Choose a unit that you own.")
	}
	if in.InvoiceID != nil {
		inv, err := q.GetInvoice(ctx, *in.InvoiceID)
		if err != nil && !database.IsNoRows(err) {
			return uuid.Nil, err
		}
		if f := inv.FinanceInvoice; err != nil || f.BookID != b.ID || f.UnitID != in.UnitID || f.Status != published {
			return uuid.Nil, accounting.Field("invoice_id", "Choose a bill of this unit.")
		}
	}
	if n, err := q.CountOpenClaims(ctx, p.UserID); err != nil {
		return uuid.Nil, err
	} else if n >= maxOpenClaims {
		return uuid.Nil, apperr.Conflict("TOO_MANY", "The office has not looked at your earlier payments yet. Wait for that, or withdraw one.")
	}
	id, err := q.CreatePaymentClaim(ctx, dbgen.CreatePaymentClaimParams{
		TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, UnitID: in.UnitID, InvoiceID: in.InvoiceID, Method: in.Method, Reference: in.Reference,
		PaidOn: in.PaidOn, AmountMinor: in.AmountMinor, Note: in.Note, ReportedBy: p.UserID,
	})
	if database.Violated(err) == "payment_claims_once" {
		return uuid.Nil, accounting.Field("reference", "A payment with this number was already reported for this unit.")
	}
	if err != nil {
		return uuid.Nil, err
	}
	if err := notification.Announce(ctx, q, b.TenantID, notification.Announcement{
		SocietyID: b.SocietyID, Topic: notification.Bills, Title: unit.Code + " says that it has paid. Check whether the money is there",
		Path: "/payment-reports/" + id.String(), SubjectType: "payment_claim", SubjectID: id, Permission: authorization.PaymentRecord, AccountWide: true, Except: p.UserID,
	}); err != nil {
		return uuid.Nil, err
	}
	return id, accounting.Record(ctx, q, p, b, "finance.payment.report", "payment_claim", id, "Payment reported for "+unit.Code,
		map[string]any{"amount_minor": in.AmountMinor, "method": in.Method, "paid_on": in.PaidOn})
}

type Claim struct {
	ClaimListItem
	BookID        uuid.UUID  `json:"book_id"`
	Currency      string     `json:"currency"`
	InvoiceID     *uuid.UUID `json:"invoice_id"`
	InvoiceNumber *int32     `json:"invoice_number"`
	InvoiceLabel  *string    `json:"invoice_label"`
	Note          *string    `json:"note"`
	// Mine is true for whoever reported it.
	Mine      bool       `json:"mine"`
	PaymentID *uuid.UUID `json:"payment_id"`
	Reason    *string    `json:"reason"`
	DecidedBy *string    `json:"decided_by"`
	DecidedAt *time.Time `json:"decided_at"`
}

// loadClaim reads a report for whoever made it, and for the office with the permission.
func loadClaim(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetPaymentClaimRow, dbgen.FinanceBook, error) {
	r, err := q.GetPaymentClaim(ctx, id)
	if err := accounting.Found(err, "reported payment"); err != nil {
		return r, dbgen.FinanceBook{}, err
	}
	b, err := q.GetBook(ctx, r.FinancePaymentClaim.BookID)
	if err != nil {
		return r, b, err
	}
	at := accounting.At(b)
	at.Owners = []uuid.UUID{r.FinancePaymentClaim.ReportedBy}
	switch {
	case p.Holds(permission, at):
		return r, b, nil
	case p.Holds(authorization.InvoiceView, at): // They know that it exists.
		return r, b, p.Require(permission, at)
	}
	return r, b, apperr.NotFound("reported payment")
}

func (s *Service) Claim(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Claim, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadClaim(ctx, q, p, id, authorization.InvoiceView)
		if err != nil {
			return err
		}
		c := r.FinancePaymentClaim
		out = Claim{
			ClaimListItem: ClaimListItem{c.ID, c.UnitID, r.UnitCode, c.Method, c.Reference, c.PaidOn, c.AmountMinor, c.PhotoFileID != nil, c.Status, r.ReportedByName, c.CreatedAt},
			BookID:        b.ID, Currency: b.Currency, InvoiceID: c.InvoiceID, InvoiceNumber: r.InvoiceNumber, InvoiceLabel: r.InvoiceLabel, Note: c.Note, Mine: c.ReportedBy == p.UserID,
			PaymentID: c.PaymentID, Reason: c.Reason, DecidedBy: r.DecidedByName, DecidedAt: c.DecidedAt,
		}
		if !p.Holds(authorization.InvoiceView, accounting.At(b)) && (c.DecidedBy == nil || *c.DecidedBy != p.UserID) {
			out.DecidedBy = nil // Who works in the office is for the office.
		}
		return notification.Seen(ctx, q, p.UserID, "payment_claim", id)
	})
	return out, err
}

// Arrival is what the office found on the account for a reported payment. Without an amount, a day or a
// reference, those of the report count.
type Arrival struct {
	MoneyAccountID uuid.UUID   `json:"money_account_id"`
	ReceivedOn     pgtype.Date `json:"received_on"`
	AmountMinor    *int64      `json:"amount_minor"`
}

func (s *Service) changeClaim(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.FinanceBook, dbgen.GetPaymentClaimRow) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadClaim(ctx, q, p, id, permission)
		if err != nil {
			return err
		}
		if _, err := q.LockBook(ctx, b.ID); err != nil {
			return err
		}
		if r, err = q.GetPaymentClaim(ctx, id); err != nil {
			return err
		}
		if r.FinancePaymentClaim.Status != claimReported {
			return errClaimOver
		}
		return fn(q, b, r)
	})
}

var errClaimOver = apperr.Conflict("INVALID_TRANSITION", "Somebody has already dealt with this.")

// ConfirmClaim turns a report into a payment, after somebody has seen the money.
func (s *Service) ConfirmClaim(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Arrival) (out authorization.Created, err error) {
	err = s.changeClaim(ctx, p, id, authorization.PaymentRecord, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetPaymentClaimRow) error {
		out.ID, err = confirm(ctx, q, p, b, r, in)
		return err
	})
	return out, err
}

func confirm(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, r dbgen.GetPaymentClaimRow, in Arrival) (uuid.UUID, error) {
	c := r.FinancePaymentClaim
	pay := NewPayment{
		UnitID: c.UnitID, Payer: r.ReportedByName, MoneyAccountID: in.MoneyAccountID, Method: c.Method, Reference: &c.Reference,
		ReceivedOn: in.ReceivedOn, AmountMinor: c.AmountMinor, Note: c.Note,
	}
	if in.AmountMinor != nil {
		pay.AmountMinor = *in.AmountMinor
	}
	if !pay.ReceivedOn.Valid {
		pay.ReceivedOn = c.PaidOn
	}
	if c.InvoiceID != nil { // Something else may have paid the bill in the meantime.
		inv, err := q.GetInvoice(ctx, *c.InvoiceID)
		if err != nil {
			return uuid.Nil, err
		}
		if inv.FinanceInvoice.Status == published && inv.FinanceInvoice.OpenMinor > 0 {
			pay.InvoiceID = c.InvoiceID
		}
	}
	id, err := record(ctx, q, p, b, pay)
	if err != nil {
		return uuid.Nil, err
	}
	n, err := q.DecidePaymentClaim(ctx, dbgen.DecidePaymentClaimParams{Status: claimConfirmed, PaymentID: &id, DecidedBy: &p.UserID, ID: c.ID})
	if err := moved(n, err, errClaimOver.Message); err != nil {
		return uuid.Nil, err
	}
	return id, accounting.Record(ctx, q, p, b, "finance.payment.confirm", "payment_claim", c.ID, "Payment reported for "+r.UnitCode, map[string]any{"payment_id": id, "amount_minor": pay.AmountMinor})
}

func (s *Service) DeclineClaim(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.changeClaim(ctx, p, id, authorization.PaymentRecord, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetPaymentClaimRow) error {
		if err := in.Check(); err != nil {
			return err
		}
		c := r.FinancePaymentClaim
		if _, err := q.DecidePaymentClaim(ctx, dbgen.DecidePaymentClaimParams{Status: claimDeclined, Reason: &in.Reason, DecidedBy: &p.UserID, ID: id}); err != nil {
			return err
		}
		if err := notification.Announce(ctx, q, b.TenantID, notification.Announcement{
			SocietyID: b.SocietyID, Topic: notification.Bills, Title: "The office did not find your payment for " + r.UnitCode, Path: "/payment-reports/" + id.String(),
			SubjectType: "payment_claim", SubjectID: id, UserID: &c.ReportedBy,
		}); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.payment.decline", "payment_claim", id, "Payment reported for "+r.UnitCode, map[string]any{"reason": in.Reason})
	})
}

// WithdrawClaim is for whoever reported it and made a mistake.
func (s *Service) WithdrawClaim(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeClaim(ctx, p, id, authorization.PaymentReport, func(q *dbgen.Queries, b dbgen.FinanceBook, r dbgen.GetPaymentClaimRow) error {
		if _, err := q.DecidePaymentClaim(ctx, dbgen.DecidePaymentClaimParams{Status: claimWithdrawn, DecidedBy: &p.UserID, ID: id}); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.payment.withdraw_report", "payment_claim", id, "Payment reported for "+r.UnitCode, nil)
	})
}

func (s *Service) putClaimPhoto(rec endpoint.Record) httpx.HandlerFunc {
	return s.shelf.AttachPhoto(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (uuid.UUID, error) {
		r, b, err := loadClaim(ctx, q, p, id, authorization.PaymentReport)
		if c := r.FinancePaymentClaim; err == nil && (c.PhotoFileID != nil || c.Status != claimReported) {
			err = apperr.Conflict("FILE_EXISTS", "This has its photo, or was dealt with already.")
		}
		return b.SocietyID, err
	}, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id, fileID uuid.UUID) error {
		r, b, err := loadClaim(ctx, q, p, id, authorization.PaymentReport)
		if err != nil {
			return err
		}
		n, err := q.SetClaimPhoto(ctx, dbgen.SetClaimPhotoParams{FileID: &fileID, ID: id})
		if err := moved(n, err, errClaimOver.Message); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.payment.add_photo", "payment_claim", id, "Payment reported for "+r.UnitCode, map[string]any{"file_id": fileID})
	})
}

func (s *Service) getClaimPhoto(rec endpoint.Record) httpx.HandlerFunc {
	return s.shelf.Fetch(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (*uuid.UUID, error) {
		r, _, err := loadClaim(ctx, q, p, id, authorization.InvoiceView)
		return r.FinancePaymentClaim.PhotoFileID, err
	})
}
