package club

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/language"
	"github.com/pradiptac/socman/backend/internal/platform/reqctx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// What can happen to a bill.
const (
	payment = "payment"
	credit  = "credit"
	refund  = "refund"
	undo    = "undo"
)

type line struct {
	text     string
	quantity int
	minor    int64
}

type newBill struct {
	kind       string
	membership *uuid.UUID
	to, title  string
	due        pgtype.Date
	lines      []line
}

// charge makes a bill and posts it in the book of the club, which stays locked until the end of the
// transaction. So everything else that has to be locked comes before it. Nothing to pay makes no bill.
func charge(ctx context.Context, q *dbgen.Queries, by uuid.UUID, c dbgen.ClubClub, n newBill) (*uuid.UUID, error) {
	var total int64
	for _, l := range n.lines {
		total += l.minor
	}
	if total == 0 {
		return nil, nil //nolint:nilnil // There is no bill.
	}
	b, err := lockBook(ctx, q, c)
	if err != nil {
		return nil, err
	}
	today, err := accounting.Today(ctx, q, c.SocietyID)
	if err != nil {
		return nil, err
	}
	if n.due.Time.Before(today.Time) {
		n.due = today
	}
	number, err := accounting.Number(ctx, q, b, "club_bill", 1)
	if err != nil {
		return nil, err
	}
	bill, err := q.CreateClubBill(ctx, dbgen.CreateClubBillParams{
		TenantID: c.TenantID, SocietyID: c.SocietyID, ClubID: c.ID, BookID: b.ID, Number: number, Kind: n.kind, MembershipID: n.membership,
		BillTo: n.to, Title: n.title, IssuedOn: today, DueOn: n.due, TotalMinor: total, CreatedBy: by,
	})
	if err != nil {
		return nil, err
	}
	for i, l := range n.lines {
		if err := q.AddClubBillLine(ctx, dbgen.AddClubBillLineParams{
			Position: int16(i + 1), Description: l.text, Quantity: int32(l.quantity), AmountMinor: l.minor, BillID: bill.ID, //nolint:gosec // Both are small.
		}); err != nil {
			return nil, err
		}
	}
	income, err := account(ctx, q, b, n.kind)
	if err != nil {
		return nil, err
	}
	if err := post(ctx, q, b, dbgen.ClubBill{}, bill, income, accounting.Entry{
		On: today, Source: accounting.FromClubBill, SourceID: bill.ID, Narration: fmt.Sprintf("Bill %d for %s: %s", number, n.to, n.title), By: by,
	}); err != nil {
		return nil, err
	}
	return &bill.ID, watchBill(ctx, q, c, bill)
}

func lockBook(ctx context.Context, q *dbgen.Queries, c dbgen.ClubClub) (dbgen.FinanceBook, error) {
	b, err := q.BookOfClub(ctx, &c.ID)
	if database.IsNoRows(err) {
		return b, apperr.Conflict("NO_CLUB_BOOKS", "The club has not opened its books yet, so it cannot charge anything.")
	}
	if err != nil {
		return b, err
	}
	return q.LockBook(ctx, b.ID)
}

func account(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, purpose string) (uuid.UUID, error) {
	return q.AccountFor(ctx, dbgen.AccountForParams{BookID: b.ID, Purpose: &purpose})
}

// post writes what changed on a bill into the book: what the member owes, what the club has to pay back,
// and the rest on the other account, which is where the money or the income is.
func post(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, was, is dbgen.ClubBill, other uuid.UUID, e accounting.Entry) error {
	dues, err := account(ctx, q, b, accounting.Dues)
	if err != nil {
		return err
	}
	owed, err := account(ctx, q, b, accounting.Credit)
	if err != nil {
		return err
	}
	opened, owing := is.OpenMinor-was.OpenMinor, is.OwedBackMinor-was.OwedBackMinor
	for _, x := range []struct {
		account uuid.UUID
		minor   int64
	}{{dues, opened}, {owed, -owing}, {other, owing - opened}} {
		if x.minor > 0 {
			e.Lines = append(e.Lines, accounting.Debit(x.account, x.minor))
		} else if x.minor < 0 {
			e.Lines = append(e.Lines, accounting.CreditTo(x.account, -x.minor))
		}
	}
	_, err = accounting.Post(ctx, q, b, e)
	return err
}

// happened adds an entry to a bill and posts it. The caller holds the lock on the bill and the book.
func happened(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, was dbgen.ClubBill, other uuid.UUID, row dbgen.AddClubBillEntryParams, narration string) (uuid.UUID, error) {
	row.BillID = was.ID
	id, err := q.AddClubBillEntry(ctx, row)
	switch database.Violated(err) {
	case "bills_not_overpaid", "bills_not_overcredited":
		return id, accounting.Field("amount_minor", "This is more than what is still open on the bill.")
	case "bills_not_overrefunded":
		return id, apperr.Conflict("REFUNDED", "The club has paid money back on this bill, so this can no longer be undone.")
	case "bill_entries_undoes_id_key":
		return id, apperr.Conflict("ALREADY_UNDONE", "This was already undone.")
	}
	if err != nil {
		return id, err
	}
	is, err := q.LockClubBill(ctx, was.ID)
	if err != nil {
		return id, err
	}
	return id, post(ctx, q, b, was, is, other, accounting.Entry{
		On: row.HappenedOn, Source: accounting.FromClubEntry, SourceID: id, By: row.CreatedBy,
		Narration: fmt.Sprintf("%s, bill %d of %s", narration, was.Number, was.BillTo),
	})
}

// takeOff lowers a bill by an amount, at most to what was billed.
func takeOff(ctx context.Context, q *dbgen.Queries, by uuid.UUID, c dbgen.ClubClub, billID uuid.UUID, minor int64, reason string) (uuid.UUID, error) {
	b, err := lockBook(ctx, q, c)
	if err != nil {
		return uuid.Nil, err
	}
	bill, err := q.LockClubBill(ctx, billID)
	if err != nil {
		return uuid.Nil, err
	}
	minor = min(minor, bill.TotalMinor-bill.CreditedMinor)
	if minor == 0 {
		return uuid.Nil, nil
	}
	income, err := account(ctx, q, b, bill.Kind)
	if err != nil {
		return uuid.Nil, err
	}
	today, err := accounting.Today(ctx, q, c.SocietyID)
	if err != nil {
		return uuid.Nil, err
	}
	return happened(ctx, q, b, bill, income, dbgen.AddClubBillEntryParams{
		Kind: credit, HappenedOn: today, AmountMinor: minor, Reason: &reason, CreatedBy: by,
	}, "Taken off: "+reason)
}

type BillListItem struct {
	ID            uuid.UUID   `json:"id"`
	Number        int32       `json:"number"`
	Kind          string      `json:"kind"`
	MembershipID  *uuid.UUID  `json:"membership_id"`
	MemberNumber  *int32      `json:"member_number"`
	BillTo        string      `json:"bill_to"`
	Title         string      `json:"title"`
	IssuedOn      pgtype.Date `json:"issued_on"`
	DueOn         pgtype.Date `json:"due_on"`
	TotalMinor    int64       `json:"total_minor"`
	OpenMinor     int64       `json:"open_minor"`
	OwedBackMinor int64       `json:"owed_back_minor"`
}

var billStates = []string{"", "open", "late", "owed_back"}

func (s *Service) getBills(rec endpoint.Record) httpx.HandlerFunc {
	return paged(rec, func(r *http.Request, p *authorization.Principal, id uuid.UUID, at httpx.Cursor) (page httpx.PageOf[BillListItem], err error) {
		of, err := optionalID(r, "membership_id")
		if err != nil {
			return page, err
		}
		state := r.URL.Query().Get("state")
		if !slices.Contains(billStates, state) {
			return page, apperr.BadRequest("state must be open, late or owed_back.")
		}
		ctx := r.Context()
		err = s.within(ctx, p, id, authorization.ClubView, func(q *dbgen.Queries, c dbgen.ClubClub) error {
			if of, err = whose(ctx, q, r, p, c, authorization.ClubBillView, of); err != nil {
				return err
			}
			today, err := accounting.Today(ctx, q, c.SocietyID)
			if err != nil {
				return err
			}
			rows, err := q.ListClubBills(ctx, dbgen.ListClubBillsParams{
				ClubID: id, MembershipID: of, State: state, Today: today, Search: strings.TrimSpace(r.URL.Query().Get("search")),
				BeforeAt: at.BeforeAt, BeforeID: at.BeforeID, RowLimit: at.Fetch(),
			})
			page = httpx.NewPage(rows, at,
				func(b dbgen.ListClubBillsRow) (time.Time, uuid.UUID) { return b.CreatedAt, b.ID },
				func(b dbgen.ListClubBillsRow) BillListItem {
					return BillListItem{
						b.ID, b.Number, b.Kind, b.MembershipID, b.MemberNumber, b.BillTo, b.Title, b.IssuedOn, b.DueOn, b.TotalMinor, b.OpenMinor, b.OwedBackMinor,
					}
				})
			return err
		})
		return page, err
	})
}

type BillLine struct {
	Description string `json:"description"`
	Quantity    int32  `json:"quantity"`
	AmountMinor int64  `json:"amount_minor"`
}

type BillEntry struct {
	ID           uuid.UUID   `json:"id"`
	Kind         string      `json:"kind"`
	Number       *int32      `json:"number"`
	HappenedOn   pgtype.Date `json:"happened_on"`
	AmountMinor  int64       `json:"amount_minor"`
	Method       *string     `json:"method"`
	Reference    *string     `json:"reference"`
	MoneyAccount *string     `json:"money_account"`
	Reason       *string     `json:"reason"`
	RecordedBy   string      `json:"recorded_by"`
	Undone       bool        `json:"undone"`
	// UndoesID is the entry that this one takes back.
	UndoesID *uuid.UUID `json:"undoes_id"`
}

type Bill struct {
	BillListItem
	ClubID         uuid.UUID         `json:"club_id"`
	ClubName       string            `json:"club_name"`
	Issuer         accounting.Issuer `json:"issuer"`
	Currency       string            `json:"currency"`
	PaymentDetails *string           `json:"payment_details"`
	Lines          []BillLine        `json:"lines"`
	Entries        []BillEntry       `json:"entries"`
	// Can lists what the reader may do with it.
	Can []string `json:"can"`
}

// loadBill reads a bill, which its member can read too.
func loadBill(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetClubBillRow, dbgen.ClubClub, error) {
	r, err := q.GetClubBill(ctx, id)
	if err := accounting.Found(err, "bill"); err != nil {
		return r, dbgen.ClubClub{}, err
	}
	c, err := reach(ctx, q, p, r.ClubBill.ClubID, permission, authorization.ClubBillView, "bill", r.Owners...)
	return r, c, err
}

func (s *Service) Bill(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Bill, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, c, err := loadBill(ctx, q, p, id, authorization.ClubBillView)
		if err != nil {
			return err
		}
		b := r.ClubBill
		book, err := q.GetBook(ctx, b.BookID)
		if err != nil {
			return err
		}
		out = Bill{
			BillListItem: BillListItem{
				b.ID, b.Number, b.Kind, b.MembershipID, r.MemberNumber, b.BillTo, b.Title, b.IssuedOn, b.DueOn, b.TotalMinor, b.OpenMinor, b.OwedBackMinor,
			},
			ClubID: c.ID, ClubName: c.Name, Currency: book.Currency, PaymentDetails: book.PaymentDetails, Can: can(p, c),
		}
		if out.Issuer, err = accounting.IssuerOf(ctx, q, book); err != nil {
			return err
		}
		lines, err := q.ListClubBillLines(ctx, id)
		if err != nil {
			return err
		}
		// Some lines and reasons are ours. What people wrote stays as it is.
		say := func(text string) string { return language.Say(reqctx.From(ctx).Language, text) }
		out.Lines = httpx.Convert(lines, func(l dbgen.ClubBillLine) BillLine { return BillLine{say(l.Description), l.Quantity, l.AmountMinor} })
		entries, err := q.ListClubBillEntries(ctx, id)
		out.Entries = httpx.Convert(entries, func(e dbgen.ListClubBillEntriesRow) BillEntry {
			if e.Reason != nil {
				*e.Reason = say(*e.Reason)
			}
			return BillEntry{e.ID, e.Kind, e.Number, e.HappenedOn, e.AmountMinor, e.Method, e.Reference, e.MoneyAccountName, e.Reason, e.DisplayName, e.Undone, e.UndoesID}
		})
		return err
	})
	return out, err
}

// Till is where money of a club goes. Whoever takes payments sees its name, not how much is in it.
type Till struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Kind string    `json:"kind"`
}

func (s *Service) Tills(ctx context.Context, p *authorization.Principal, clubID uuid.UUID) (out []Till, err error) {
	out = []Till{}
	err = s.within(ctx, p, clubID, authorization.ClubPaymentRecord, func(q *dbgen.Queries, c dbgen.ClubClub) error {
		b, err := q.BookOfClub(ctx, &c.ID)
		if database.IsNoRows(err) {
			return nil
		}
		if err != nil {
			return err
		}
		rows, err := q.ListTills(ctx, b.ID)
		out = httpx.Convert(rows, func(t dbgen.ListTillsRow) Till { return Till{t.ID, t.Name, t.Kind} })
		return err
	})
	return out, err
}

// Payment is money that a member paid, or got back.
type Payment struct {
	HappenedOn     pgtype.Date `json:"happened_on"`
	AmountMinor    int64       `json:"amount_minor"`
	Method         string      `json:"method"`
	Reference      *string     `json:"reference"`
	MoneyAccountID uuid.UUID   `json:"money_account_id"`
}

// TakePayment enters what was paid on a bill. The bill then says how much is still open.
func (s *Service) TakePayment(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Payment, key string) (uuid.UUID, error) {
	return s.moveMoney(ctx, p, id, payment, in, key)
}

// PayBack enters what the club returned, at most what it owes on this bill.
func (s *Service) PayBack(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Payment, key string) (uuid.UUID, error) {
	return s.moveMoney(ctx, p, id, refund, in, key)
}

func (s *Service) moveMoney(ctx context.Context, p *authorization.Principal, id uuid.UUID, kind string, in Payment, key string) (out uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		_, c, err := loadBill(ctx, q, p, id, authorization.ClubPaymentRecord)
		if err != nil {
			return err
		}
		out, err = accounting.Once(ctx, q, p, "club."+kind+".record", key, []any{id, in}, func() (uuid.UUID, error) {
			b, err := lockBook(ctx, q, c)
			if err != nil {
				return uuid.Nil, err
			}
			bill, err := q.LockClubBill(ctx, id)
			if err != nil {
				return uuid.Nil, err
			}
			today, err := accounting.Today(ctx, q, c.SocietyID)
			if err != nil {
				return uuid.Nil, err
			}
			limit, message, narration := bill.OpenMinor, "This is more than what is still open on the bill.", "Paid"
			row := dbgen.AddClubBillEntryParams{Kind: kind, HappenedOn: in.HappenedOn, AmountMinor: in.AmountMinor, Method: &in.Method, CreatedBy: p.UserID}
			if kind == refund {
				limit, message, narration = bill.OwedBackMinor, "This is more than what the club owes on this bill.", "Paid back"
			}
			var v validate.Validator
			row.Reference = accounting.MoneyMoved(&v, in.Method, in.Reference, in.AmountMinor)
			accounting.NotInFuture(&v, "happened_on", in.HappenedOn, today)
			v.Check(!in.HappenedOn.Time.Before(bill.IssuedOn.Time), "happened_on", "This is before the bill was made.")
			v.Check(in.AmountMinor <= limit, "amount_minor", message)
			if err := v.Err(); err != nil {
				return uuid.Nil, err
			}
			money, err := accounting.UsableMoney(ctx, q, b.ID, in.MoneyAccountID)
			if err != nil {
				return uuid.Nil, err
			}
			row.MoneyAccountID = &in.MoneyAccountID
			if kind == payment {
				number, err := accounting.Number(ctx, q, b, "club_receipt", 1)
				if err != nil {
					return uuid.Nil, err
				}
				row.Number, narration = &number, fmt.Sprintf("Receipt %d", number)
			}
			entry, err := happened(ctx, q, b, bill, money, row, narration)
			if err != nil {
				return uuid.Nil, err
			}
			return entry, record(ctx, q, p.UserID, c, kind+".record", "club_bill", id, fmt.Sprintf("%s %d", bill.BillTo, bill.Number),
				map[string]any{"amount_minor": in.AmountMinor, "currency": b.Currency, "method": in.Method})
		})
		return err
	})
	return out, err
}

type Credit struct {
	AmountMinor int64  `json:"amount_minor"`
	Reason      string `json:"reason"`
}

// TakeOff lowers a bill, such as after a complaint or a mistake. What was paid too much is owed back.
func (s *Service) TakeOff(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Credit, key string) (out uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, c, err := loadBill(ctx, q, p, id, authorization.ClubAccountingManage)
		if err != nil {
			return err
		}
		out, err = accounting.Once(ctx, q, p, "club.credit.record", key, []any{id, in}, func() (uuid.UUID, error) {
			why := accounting.Reason{Reason: in.Reason}
			if err := why.Check(); err != nil {
				return uuid.Nil, err
			}
			b, err := lockBook(ctx, q, c)
			if err != nil {
				return uuid.Nil, err
			}
			bill, err := q.LockClubBill(ctx, id)
			if err != nil {
				return uuid.Nil, err
			}
			if in.AmountMinor <= 0 || in.AmountMinor > bill.TotalMinor-bill.CreditedMinor {
				return uuid.Nil, accounting.Field("amount_minor", "Enter an amount up to what the bill is for.")
			}
			entry, err := takeOff(ctx, q, p.UserID, c, id, in.AmountMinor, why.Reason)
			if err != nil {
				return uuid.Nil, err
			}
			return entry, record(ctx, q, p.UserID, c, "credit.record", "club_bill", id, fmt.Sprintf("%s %d", r.ClubBill.BillTo, r.ClubBill.Number),
				map[string]any{"amount_minor": in.AmountMinor, "currency": b.Currency, "reason": why.Reason})
		})
		return err
	})
	return out, err
}

// Undo takes back a payment that did not arrive, or that was entered by mistake.
func (s *Service) Undo(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		e, err := q.GetClubBillEntry(ctx, id)
		if err := accounting.Found(err, "payment"); err != nil {
			return err
		}
		c, err := reach(ctx, q, p, e.ClubID, authorization.ClubAccountingManage, authorization.ClubAccountingView, "payment")
		if err != nil {
			return err
		}
		if err := in.Check(); err != nil {
			return err
		}
		if e.Kind != payment && e.Kind != refund {
			return apperr.Conflict("NOT_POSSIBLE", "Only a payment or money paid back can be undone.")
		}
		b, err := lockBook(ctx, q, c)
		if err != nil {
			return err
		}
		bill, err := q.LockClubBill(ctx, e.BillID)
		if err != nil {
			return err
		}
		today, err := accounting.Today(ctx, q, c.SocietyID)
		if err != nil {
			return err
		}
		money, err := q.GetMoneyAccount(ctx, *e.MoneyAccountID)
		if err != nil {
			return err
		}
		what := "Money paid back"
		if e.Number != nil {
			what = fmt.Sprintf("Receipt %d", *e.Number)
		}
		if _, err := happened(ctx, q, b, bill, money.FinanceMoneyAccount.AccountID, dbgen.AddClubBillEntryParams{
			Kind: undo, HappenedOn: today, AmountMinor: e.AmountMinor, Method: e.Method, MoneyAccountID: e.MoneyAccountID,
			Reason: &in.Reason, UndoesID: &id, CreatedBy: p.UserID,
		}, what+" undone"); err != nil {
			return err
		}
		return record(ctx, q, p.UserID, c, "payment.undo", "club_bill", bill.ID, fmt.Sprintf("%s %d", bill.BillTo, bill.Number),
			map[string]any{"amount_minor": e.AmountMinor, "currency": b.Currency, "reason": in.Reason})
	})
}
