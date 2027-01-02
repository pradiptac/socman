package finance

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
)

// Shops and others see and print their own bills with a link, without a login. See ADR-0082.

// linkLives is how long a link works. A new one takes its place, and the old one stops then.
const linkLives = 90 * 24 * time.Hour

// PayerLink is the link that works now. The link itself is shown only once, when it is made.
type PayerLink struct {
	CreatedAt    time.Time  `json:"created_at"`
	ExpiresAt    time.Time  `json:"expires_at"`
	LastOpenedAt *time.Time `json:"last_opened_at"`
	CreatedBy    string     `json:"created_by"`
}

func linkOf(ctx context.Context, q *dbgen.Queries, payerID uuid.UUID) (*PayerLink, error) {
	r, err := q.GetPayerLink(ctx, payerID)
	if database.IsNoRows(err) {
		return nil, nil
	}
	return &PayerLink{r.CreatedAt, r.ExpiresAt, r.LastOpenedAt, r.CreatedByName}, err
}

type NewPayerLink struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (s *Service) MakePayerLink(ctx context.Context, p *authorization.Principal, payerID uuid.UUID) (out NewPayerLink, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadPayer(ctx, q, p, payerID, authorization.InvoiceCreate)
		if err != nil {
			return err
		}
		if _, err := q.LockBook(ctx, b.ID); err != nil { // Two at once would both want to be the only one.
			return err
		}
		if _, err := q.StopPayerLink(ctx, payerID); err != nil {
			return err
		}
		token, hash := secure.NewToken()
		out = NewPayerLink{token, time.Now().Add(linkLives).UTC().Truncate(time.Second)}
		if _, err := q.CreatePayerLink(ctx, dbgen.CreatePayerLinkParams{
			TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, PayerID: payerID, TokenHash: hash, CreatedBy: p.UserID, ExpiresAt: out.ExpiresAt,
		}); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.payer_link.create", "payer", payerID, r.Name, map[string]any{"until": out.ExpiresAt.Format(time.DateOnly)})
	})
	return out, err
}

func (s *Service) StopPayerLink(ctx context.Context, p *authorization.Principal, payerID uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadPayer(ctx, q, p, payerID, authorization.InvoiceCreate)
		if err != nil {
			return err
		}
		if n, err := q.StopPayerLink(ctx, payerID); err != nil || n == 0 {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.payer_link.stop", "payer", payerID, r.Name, nil)
	})
}

// OwnBillItem is a bill as its payer sees it: nothing of how the society counts it.
type OwnBillItem struct {
	ID            uuid.UUID   `json:"id"`
	Label         *string     `json:"label"`
	IssueOn       pgtype.Date `json:"issue_on"`
	DueOn         pgtype.Date `json:"due_on"`
	TotalMinor    int64       `json:"total_minor"`
	CreditedMinor int64       `json:"credited_minor"`
	PaidMinor     int64       `json:"paid_minor"`
	OpenMinor     int64       `json:"open_minor"`
	// Status is published or cancelled.
	Status string `json:"status"`
	Title  string `json:"title"`
}

type OwnBills struct {
	SocietyName string        `json:"society_name"`
	Payer       string        `json:"payer"`
	Currency    string        `json:"currency"`
	ExpiresAt   time.Time     `json:"expires_at"`
	OpenMinor   int64         `json:"open_minor"`
	Bills       []OwnBillItem `json:"bills"`
	// PaymentDetails are how to pay, in the words of the society.
	PaymentDetails *string `json:"payment_details"`
}

type OwnBillLine struct {
	Description   string `json:"description"`
	AmountMinor   int64  `json:"amount_minor"`
	CreditedMinor int64  `json:"credited_minor"`
	IsTax         bool   `json:"is_tax"`
}

type OwnPayment struct {
	Number      int32       `json:"number"`
	ReceivedOn  pgtype.Date `json:"received_on"`
	Method      string      `json:"method"`
	AmountMinor int64       `json:"amount_minor"`
}

// OwnReduction is what was taken off the bill after it was sent.
type OwnReduction struct {
	AmountMinor int64     `json:"amount_minor"`
	Reason      string    `json:"reason"`
	DecidedAt   time.Time `json:"decided_at"`
}

type OwnBill struct {
	OwnBillItem
	BillTo         string            `json:"bill_to"`
	Address        *string           `json:"address"`
	TaxNumber      *string           `json:"tax_number"`
	Currency       string            `json:"currency"`
	Issuer         accounting.Issuer `json:"issuer"`
	PaymentDetails *string           `json:"payment_details"`
	Lines          []OwnBillLine     `json:"lines"`
	Reductions     []OwnReduction    `json:"reductions"`
	Payments       []OwnPayment      `json:"payments"`
}

// behindLink runs fn for the payer whose link this is, and for nobody else.
func (s *Service) behindLink(ctx context.Context, token string, fn func(*dbgen.Queries, dbgen.FindPayerLinkRow, dbgen.FinanceBook) error) error {
	l, err := s.links.Find(ctx, strings.TrimSpace(token))
	if err != nil {
		return err
	}
	return s.db.TenantTx(ctx, l.TenantID, func(q *dbgen.Queries) error {
		b, err := q.GetBook(ctx, l.BookID)
		if err != nil {
			return err
		}
		return fn(q, l, b)
	})
}

func (s *Service) OwnBills(ctx context.Context, token string) (out OwnBills, err error) {
	err = s.behindLink(ctx, token, func(q *dbgen.Queries, l dbgen.FindPayerLinkRow, b dbgen.FinanceBook) error {
		r, err := q.GetPayer(ctx, l.PayerID)
		if err != nil {
			return err
		}
		rows, err := q.ListBillsForPayer(ctx, l.PayerID)
		if err != nil {
			return err
		}
		out = OwnBills{SocietyName: l.SocietyName, Payer: r.Name, Currency: b.Currency, ExpiresAt: l.ExpiresAt, PaymentDetails: b.PaymentDetails}
		out.Bills = httpx.Convert(rows, func(x dbgen.ListBillsForPayerRow) OwnBillItem {
			if x.Status == published {
				out.OpenMinor += x.OpenMinor
			}
			return OwnBillItem(x)
		})
		return nil
	})
	return out, err
}

func (s *Service) OwnBill(ctx context.Context, token string, id uuid.UUID) (out OwnBill, err error) {
	err = s.behindLink(ctx, token, func(q *dbgen.Queries, l dbgen.FindPayerLinkRow, b dbgen.FinanceBook) error {
		r, err := q.GetPayerBill(ctx, id)
		x := r.FinancePayerBill
		if database.IsNoRows(err) || err == nil && (x.PayerID != l.PayerID || x.Status != published && x.Status != "cancelled") {
			return apperr.NotFound("bill")
		}
		if err != nil {
			return err
		}
		out = OwnBill{
			OwnBillItem: OwnBillItem{x.ID, x.Label, x.IssueOn, x.DueOn, x.TotalMinor, x.CreditedMinor, x.PaidMinor, x.OpenMinor, x.Status, r.Title},
			BillTo:      x.BillTo, Address: x.Address, TaxNumber: x.TaxNumber, Currency: b.Currency, PaymentDetails: b.PaymentDetails, Payments: []OwnPayment{},
		}
		if out.Issuer, err = accounting.IssuerOf(ctx, q, b); err != nil {
			return err
		}
		lines, err := q.ListPayerBillLines(ctx, id)
		if err != nil {
			return err
		}
		out.Lines = httpx.Convert(lines, func(l dbgen.ListPayerBillLinesRow) OwnBillLine {
			return OwnBillLine{l.Description, l.AmountMinor, l.CreditedMinor, l.TaxID != nil}
		})
		lowered, err := q.ListPayerReductions(ctx, &id)
		if err != nil {
			return err
		}
		out.Reductions = httpx.Convert(lowered, func(x dbgen.ListPayerReductionsRow) OwnReduction {
			return OwnReduction{x.AmountMinor, x.Reason, x.DecidedAt}
		})
		paid, err := q.ListPayerPayments(ctx, id)
		for _, y := range paid {
			if y.Status == "received" {
				out.Payments = append(out.Payments, OwnPayment{y.Number, y.ReceivedOn, y.Method, y.AmountMinor})
			}
		}
		return err
	})
	return out, err
}

func (s *Service) postOwnBills(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[struct {
		Token string `json:"token"`
	}](w, r)
	if err != nil {
		return err
	}
	out, err := s.OwnBills(r.Context(), in.Token)
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusOK, out)
}

func (s *Service) postOwnBill(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[struct {
		Token  string    `json:"token"`
		BillID uuid.UUID `json:"bill_id"`
	}](w, r)
	if err != nil {
		return err
	}
	out, err := s.OwnBill(r.Context(), in.Token, in.BillID)
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusOK, out)
}
