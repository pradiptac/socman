package finance

import (
	"context"
	"fmt"
	"net/http"
	"strings"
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
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// A deposit is money that the society holds for a unit, such as for work in the flat. It is a debt and no
// income, so it stays apart from bills and payments. See ADR-0047.

type DepositListItem struct {
	ID          uuid.UUID   `json:"id"`
	Number      int32       `json:"number"`
	UnitID      uuid.UUID   `json:"unit_id"`
	UnitCode    string      `json:"unit_code"`
	Purpose     string      `json:"purpose"`
	Payer       string      `json:"payer"`
	ReceivedOn  pgtype.Date `json:"received_on"`
	AmountMinor int64       `json:"amount_minor"`
	// HeldMinor is what the society still holds.
	HeldMinor     int64  `json:"held_minor"`
	ReturnedMinor int64  `json:"returned_minor"`
	KeptMinor     int64  `json:"kept_minor"`
	Status        string `json:"status"`
}

func depositItem(d dbgen.FinanceDeposit, unit string) DepositListItem {
	held := d.AmountMinor - d.ReturnedMinor - d.KeptMinor
	if d.Status != "received" {
		held = 0
	}
	return DepositListItem{d.ID, d.Number, d.UnitID, unit, d.Purpose, d.Payer, d.ReceivedOn, d.AmountMinor, held, d.ReturnedMinor, d.KeptMinor, d.Status}
}

func (s *Service) getDeposits(rec endpoint.Record) httpx.HandlerFunc {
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
		var page httpx.PageOf[DepositListItem]
		if err := s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
			b, err := readable(ctx, q, p, id)
			if err != nil {
				return err
			}
			rows, err := q.ListDeposits(ctx, dbgen.ListDepositsParams{
				BookID: id, HeldOnly: r.URL.Query().Get("held") == "true", Search: strings.TrimSpace(r.URL.Query().Get("search")),
				OnlyFor: onlyOwn(r, p, accounting.At(b)), BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
			})
			page = httpx.NewPage(rows, c,
				func(r dbgen.ListDepositsRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
				func(r dbgen.ListDepositsRow) DepositListItem {
					return depositItem(dbgen.FinanceDeposit{
						ID: r.ID, Number: r.Number, UnitID: r.UnitID, Purpose: r.Purpose, Payer: r.Payer, ReceivedOn: r.ReceivedOn, AmountMinor: r.AmountMinor,
						ReturnedMinor: r.ReturnedMinor, KeptMinor: r.KeptMinor, Status: r.Status,
					}, r.UnitCode)
				})
			return err
		}); err != nil {
			return err
		}
		return httpx.Page(w, r, page)
	}
}

type NewDeposit struct {
	UnitID         uuid.UUID   `json:"unit_id"`
	Purpose        string      `json:"purpose"`
	Payer          string      `json:"payer"`
	MoneyAccountID uuid.UUID   `json:"money_account_id"`
	Method         string      `json:"method"`
	Reference      *string     `json:"reference"`
	ReceivedOn     pgtype.Date `json:"received_on"`
	AmountMinor    int64       `json:"amount_minor"`
	// BookingID is set when it is for the booking of a shared place.
	BookingID *uuid.UUID `json:"booking_id"`
}

// TakeDeposit enters money that the society has to give back one day.
func (s *Service) TakeDeposit(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in NewDeposit, key string) (id uuid.UUID, err error) {
	err = accounting.ChangeBook(ctx, s.db, p, bookID, authorization.PaymentRecord, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		id, err = accounting.Once(ctx, q, p, "finance.deposit.take", key, in, func() (uuid.UUID, error) { return takeDeposit(ctx, q, p, b, in) })
		return err
	})
	return id, err
}

func takeDeposit(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, in NewDeposit) (uuid.UUID, error) {
	today, err := accounting.Today(ctx, q, b.SocietyID)
	if err != nil {
		return uuid.Nil, err
	}
	in.Purpose, in.Payer = strings.TrimSpace(in.Purpose), strings.TrimSpace(in.Payer)
	var v validate.Validator
	v.Text("purpose", in.Purpose, 120)
	v.Text("payer", in.Payer, 120)
	in.Reference = accounting.MoneyMoved(&v, in.Method, in.Reference, in.AmountMinor)
	accounting.NotInFuture(&v, "received_on", in.ReceivedOn, today)
	if err := v.Err(); err != nil {
		return uuid.Nil, err
	}
	unit, err := q.GetUnit(ctx, in.UnitID)
	if database.IsNoRows(err) || err == nil && unit.SocietyID != b.SocietyID {
		return uuid.Nil, accounting.Field("unit_id", "Choose a unit of this society.")
	}
	if err != nil {
		return uuid.Nil, err
	}
	over := false
	if in.BookingID != nil {
		// Whoever takes money may not see bookings, so they learn nothing about one of another unit.
		x, err := q.LockPlaceBooking(ctx, *in.BookingID)
		if database.IsNoRows(err) || err == nil && (x.UnitID != in.UnitID || x.SocietyID != b.SocietyID) {
			return uuid.Nil, accounting.Field("unit_id", "Choose the unit that booked.")
		}
		if err != nil {
			return uuid.Nil, err
		}
		if x.Status != "booked" && x.Status != "requested" {
			return uuid.Nil, apperr.Conflict("INVALID_TRANSITION", "This booking was cancelled, so it needs no deposit.")
		}
		over = !time.Now().Before(x.EndsAt)
	}
	money, err := accounting.UsableMoney(ctx, q, b.ID, in.MoneyAccountID)
	if err != nil {
		return uuid.Nil, err
	}
	held, err := q.AccountFor(ctx, dbgen.AccountForParams{BookID: b.ID, Purpose: ptr(accounting.Deposits)})
	if err != nil {
		return uuid.Nil, err
	}
	number, err := accounting.Number(ctx, q, b, "deposit", 1)
	if err != nil {
		return uuid.Nil, err
	}
	id, err := q.CreateDeposit(ctx, dbgen.CreateDepositParams{
		TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, Number: number, UnitID: in.UnitID, Purpose: in.Purpose, Payer: in.Payer,
		MoneyAccountID: in.MoneyAccountID, Method: in.Method, Reference: in.Reference, ReceivedOn: in.ReceivedOn, AmountMinor: in.AmountMinor, CreatedBy: p.UserID,
		BookingID: in.BookingID,
	})
	if database.Violated(err) == "deposits_one_per_booking" {
		return uuid.Nil, apperr.Conflict("DEPOSIT_TAKEN", "The society already holds a deposit for this booking.")
	}
	if err != nil {
		return uuid.Nil, err
	}
	if over {
		// The reminder at the end of the booking came too early for this one.
		if err := outbox.Add(ctx, q, outbox.Event{
			TenantID: &b.TenantID, Type: "amenity.ended", AggregateType: "place_booking", AggregateID: *in.BookingID, Payload: struct{}{},
		}); err != nil {
			return uuid.Nil, err
		}
	}
	name := fmt.Sprintf("Deposit %d from %s", number, unit.Code)
	if _, err := accounting.Post(ctx, q, b, accounting.Entry{
		On: in.ReceivedOn, Source: accounting.FromDeposit, SourceID: id, By: p.UserID, Narration: name + ": " + in.Purpose,
		Lines: []accounting.Line{accounting.Debit(money, in.AmountMinor), accounting.CreditTo(held, in.AmountMinor).For(in.UnitID)},
	}); err != nil {
		return uuid.Nil, err
	}
	if err := tellOwners(ctx, q, b, in.UnitID, notification.Announcement{
		Title: "The society holds a deposit for " + unit.Code, Path: "/deposits/" + id.String(), SubjectType: "deposit", SubjectID: id,
	}); err != nil {
		return uuid.Nil, err
	}
	return id, accounting.Record(ctx, q, p, b, "finance.deposit.take", "deposit", id, name,
		map[string]any{"amount_minor": in.AmountMinor, "method": in.Method, "received_on": in.ReceivedOn, "purpose": in.Purpose})
}

// Deposit is also its receipt.
type Deposit struct {
	DepositListItem
	BookID    uuid.UUID         `json:"book_id"`
	Currency  string            `json:"currency"`
	Issuer    accounting.Issuer `json:"issuer"`
	Logo      string            `json:"logo"`
	Method    string            `json:"method"`
	Reference *string           `json:"reference"`
	// Uses are what was paid back or kept.
	Uses []DepositUse `json:"uses"`
	// The rest is for the office.
	MoneyAccount *string    `json:"money_account"`
	RecordedBy   *string    `json:"recorded_by"`
	EntryID      *uuid.UUID `json:"entry_id"`
	CorrectionID *uuid.UUID `json:"correction_id"`
}

type DepositUse struct {
	Kind        string    `json:"kind"`
	AmountMinor int64     `json:"amount_minor"`
	Reason      string    `json:"reason"`
	Method      *string   `json:"method"`
	Reference   *string   `json:"reference"`
	At          time.Time `json:"at"`
}

func (s *Service) Deposit(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Deposit, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := q.GetDeposit(ctx, id)
		if err := accounting.Found(err, "deposit"); err != nil {
			return err
		}
		d := r.FinanceDeposit
		b, err := mayRead(ctx, q, p, d.BookID, r.Readers, "deposit")
		if err != nil {
			return err
		}
		out = Deposit{DepositListItem: depositItem(d, r.UnitCode), BookID: b.ID, Currency: b.Currency, Method: d.Method, Reference: d.Reference}
		out.Logo = logoOf(b)
		if out.Issuer, err = accounting.IssuerOf(ctx, q, b); err != nil {
			return err
		}
		uses, err := q.ListDepositUses(ctx, &id)
		if err != nil {
			return err
		}
		out.Uses = httpx.Convert(uses, func(u dbgen.ListDepositUsesRow) DepositUse {
			return DepositUse{u.Kind, u.AmountMinor, u.Reason, u.Method, u.Reference, u.DecidedAt}
		})
		if p.Holds(authorization.InvoiceView, accounting.At(b)) {
			out.MoneyAccount, out.RecordedBy = &r.MoneyAccountName, &r.CreatedByName
			if out.EntryID, out.CorrectionID, err = office(ctx, q, accounting.FromDeposit, id); err != nil {
				return err
			}
		}
		return notification.Seen(ctx, q, p.UserID, "deposit", id)
	})
	return out, err
}

// endsDeposit checks a request to pay a deposit back, to keep it, or to undo it, and completes its row.
func endsDeposit(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, d dbgen.FinanceDeposit, in NewCorrection, row *dbgen.CreateCorrectionParams) (bool, error) {
	used := d.ReturnedMinor + d.KeptMinor
	possible := d.Status == "received" && used < d.AmountMinor
	if in.Kind == undoDeposit {
		if used > 0 {
			return false, apperr.Conflict("DEPOSIT_USED", "Part of this deposit was paid back or kept, so it cannot be undone.")
		}
		row.AmountMinor = d.AmountMinor
		return possible, nil
	}
	if in.AmountMinor > d.AmountMinor-used {
		return false, accounting.Field("amount_minor", "This is more than what is left of the deposit.")
	}
	if in.Kind == keepDeposit {
		return possible, postable(ctx, q, b.ID, *in.AccountID, "account_id", accounting.Income)
	}
	_, err := accounting.UsableMoney(ctx, q, b.ID, *in.MoneyAccountID)
	return possible, err
}

func (d desk) endDeposit(ctx context.Context, q *dbgen.Queries, c dbgen.FinanceCorrection, today pgtype.Date) error {
	r, err := q.GetDeposit(ctx, *c.DepositID)
	if err != nil {
		return err
	}
	dep := r.FinanceDeposit
	on := latest(today, dep.ReceivedOn)
	title := fmt.Sprintf("Deposit %d of %s was paid back", dep.Number, r.UnitCode)
	if c.Kind == undoDeposit {
		title = fmt.Sprintf("Deposit %d of %s no longer counts", dep.Number, r.UnitCode)
		if err := d.reverse(ctx, q, c, accounting.FromDeposit, dep.ID, on, fmt.Sprintf("Deposit %d from %s undone: %s", dep.Number, r.UnitCode, c.Reason)); err != nil {
			return err
		}
		n, err := q.ReverseDeposit(ctx, dep.ID)
		if err := moved(n, err, errNotCorrectable.Message); err != nil {
			return err
		}
	} else {
		held, err := q.AccountFor(ctx, dbgen.AccountForParams{BookID: d.book.ID, Purpose: ptr(accounting.Deposits)})
		if err != nil {
			return err
		}
		use, what := dbgen.UseDepositParams{ID: dep.ID, ReturnedMinor: c.AmountMinor}, "Deposit %d of %s paid back: %s"
		var to uuid.UUID
		if c.Kind == keepDeposit {
			use.ReturnedMinor, use.KeptMinor, to = 0, c.AmountMinor, *c.AccountID
			what, title = "Deposit %d of %s kept: %s", fmt.Sprintf("The society keeps part of deposit %d of %s", dep.Number, r.UnitCode)
			if c.AmountMinor == dep.AmountMinor {
				title = fmt.Sprintf("The society keeps deposit %d of %s", dep.Number, r.UnitCode)
			}
		} else if to, err = accounting.UsableMoney(ctx, q, d.book.ID, *c.MoneyAccountID); err != nil {
			return err
		}
		if err := q.UseDeposit(ctx, use); database.Violated(err) == "deposits_not_overused" {
			return apperr.Conflict("NOT_POSSIBLE", "This is more than what is left of the deposit.")
		} else if err != nil {
			return err
		}
		if err := d.post(ctx, q, c, on, fmt.Sprintf(what, dep.Number, r.UnitCode, c.Reason), nil, []accounting.Line{
			accounting.Debit(held, c.AmountMinor).For(dep.UnitID), accounting.CreditTo(to, c.AmountMinor),
		}); err != nil {
			return err
		}
	}
	return tellOwners(ctx, q, d.book, dep.UnitID, notification.Announcement{
		Title: title, Path: "/deposits/" + dep.ID.String(), SubjectType: "deposit", SubjectID: dep.ID,
	})
}
