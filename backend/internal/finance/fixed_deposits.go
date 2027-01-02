package finance

import (
	"context"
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
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// A fixed deposit is money of a society or club that lies at a bank until a day. Each step is an entry of the books, so
// one above the book's limit waits for a second person, and one that was wrong is undone there. Interest is income
// once the bank has paid it, and not before. See ADR-0076.

const (
	eventFixedDeposit = "finance.fixed_deposit"

	// The steps.
	placed   = "placed"
	interest = "interest"
	ended    = "ended"
	removed  = "removed"

	running = "running"
)

// remindOfEnd are the days before the end on which the office hears of it.
var remindOfEnd = []int{30, 7}

type FixedDepositItem struct {
	ID        uuid.UUID   `json:"id"`
	Bank      string      `json:"bank"`
	Reference *string     `json:"reference"`
	StartsOn  pgtype.Date `json:"starts_on"`
	EndsOn    pgtype.Date `json:"ends_on"`
	// Account is where it stands in the books.
	Account               string `json:"account"`
	AmountMinor           int64  `json:"amount_minor"`
	ExpectedInterestMinor int64  `json:"expected_interest_minor"`
	// InterestMinor is what the bank has paid so far.
	InterestMinor int64 `json:"interest_minor"`
	// Status is waiting until someone has posted that the money was placed, and ending while its end waits for that.
	Status string `json:"status"`
	// PastEnd is true when it should have been paid back by now.
	PastEnd bool `json:"past_end"`
}

func fixedItem(r dbgen.ListFixedDepositsRow, today pgtype.Date) FixedDepositItem {
	d := r.FinanceFixedDeposit
	return FixedDepositItem{
		d.ID, d.Bank, d.Reference, d.StartsOn, d.EndsOn, r.AccountName, d.AmountMinor, d.ExpectedInterestMinor, r.InterestMinor, r.Status,
		r.Status == running && !d.EndsOn.Time.After(today.Time),
	}
}

func (s *Service) FixedDeposits(ctx context.Context, p *authorization.Principal, bookID uuid.UUID) (out []FixedDepositItem, err error) {
	err = accounting.InBook(ctx, s.db, p, bookID, authorization.JournalView, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		today, err := accounting.Today(ctx, q, b.SocietyID)
		if err != nil {
			return err
		}
		rows, err := q.ListFixedDeposits(ctx, dbgen.ListFixedDepositsParams{BookID: &bookID})
		out = httpx.Convert(rows, func(r dbgen.ListFixedDepositsRow) FixedDepositItem { return fixedItem(r, today) })
		return err
	})
	return out, err
}

type FixedDeposit struct {
	FixedDepositItem
	BookID    uuid.UUID          `json:"book_id"`
	Currency  string             `json:"currency"`
	Note      *string            `json:"note"`
	CreatedBy string             `json:"created_by"`
	Steps     []FixedDepositStep `json:"steps"`
}

// FixedDepositStep is one thing that happened. What was undone is not in the list.
type FixedDepositStep struct {
	Kind       string      `json:"kind"`
	HappenedOn pgtype.Date `json:"happened_on"`
	// InterestMinor is below zero when the bank paid back less than it got.
	InterestMinor int64 `json:"interest_minor"`
	// EntryID is null for a deposit that was in the books already.
	EntryID *uuid.UUID `json:"entry_id"`
	// Waiting is true until someone has posted the entry.
	Waiting bool `json:"waiting"`
	// CorrectionID is a request to undo it that nobody has decided yet.
	CorrectionID *uuid.UUID `json:"correction_id"`
}

// loadFixed finds one and its book. With lock, nobody else changes the book until the transaction ends.
func loadFixed(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string, lock bool) (r dbgen.ListFixedDepositsRow, b dbgen.FinanceBook, err error) {
	what := "fixed deposit"
	get := func() error {
		rows, err := q.ListFixedDeposits(ctx, dbgen.ListFixedDepositsParams{ID: &id})
		if err == nil && len(rows) == 0 {
			return apperr.NotFound(what)
		}
		if err == nil {
			r = rows[0]
		}
		return err
	}
	if err = get(); err != nil {
		return r, b, err
	}
	if !lock {
		b, err = accounting.Load(ctx, q, p, r.FinanceFixedDeposit.BookID, permission, what)
		return r, b, err
	}
	if b, err = accounting.Lock(ctx, q, p, r.FinanceFixedDeposit.BookID, permission, what); err != nil {
		return r, b, err
	}
	return r, b, get()
}

func (s *Service) FixedDeposit(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out FixedDeposit, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadFixed(ctx, q, p, id, authorization.JournalView, false)
		if err != nil {
			return err
		}
		today, err := accounting.Today(ctx, q, b.SocietyID)
		if err != nil {
			return err
		}
		rows, err := q.ListFixedDepositSteps(ctx, id)
		out = FixedDeposit{fixedItem(r, today), b.ID, b.Currency, r.FinanceFixedDeposit.Note, r.CreatedByName, httpx.Convert(rows, func(x dbgen.ListFixedDepositStepsRow) FixedDepositStep {
			return FixedDepositStep{x.Kind, x.HappenedOn, x.InterestMinor, x.JournalID, x.Waiting, x.CorrectionID}
		})}
		return err
	})
	return out, err
}

type NewFixedDeposit struct {
	Bank                  string      `json:"bank"`
	Reference             *string     `json:"reference"`
	AmountMinor           int64       `json:"amount_minor"`
	StartsOn              pgtype.Date `json:"starts_on"`
	EndsOn                pgtype.Date `json:"ends_on"`
	ExpectedInterestMinor int64       `json:"expected_interest_minor"`
	Note                  *string     `json:"note"`
	// MoneyAccountID is where the money came from. It is left out for a deposit that is in the books already, and
	// AccountID then says in which account.
	MoneyAccountID *uuid.UUID `json:"money_account_id"`
	AccountID      *uuid.UUID `json:"account_id"`
}

func (in *NewFixedDeposit) check(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook) error {
	today, err := accounting.Today(ctx, q, b.SocietyID)
	if err != nil {
		return err
	}
	in.Bank, in.Reference, in.Note = strings.TrimSpace(in.Bank), validate.Clean(in.Reference), validate.Clean(in.Note)
	var v validate.Validator
	v.Text("bank", in.Bank, 120)
	v.Optional("reference", in.Reference, 80)
	v.Optional("note", in.Note, 500)
	v.Check(in.AmountMinor > 0 && in.AmountMinor <= accounting.MaxAmount, "amount_minor", "Enter an amount above zero.")
	v.Check(in.ExpectedInterestMinor >= 0 && in.ExpectedInterestMinor <= accounting.MaxAmount, "expected_interest_minor", "Enter zero or more.")
	accounting.NotInFuture(&v, "starts_on", in.StartsOn, today)
	v.Date("ends_on", in.EndsOn)
	v.Check(in.EndsOn.Time.After(in.StartsOn.Time), "ends_on", "Choose a day after the first one.")
	v.Check(!in.EndsOn.Time.After(in.StartsOn.Time.AddDate(20, 0, 0)), "ends_on", "Choose a day within 20 years.")
	return v.Err()
}

// AddFixedDeposit enters money that was placed at a bank, or one that the books already have.
func (s *Service) AddFixedDeposit(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in NewFixedDeposit, key string) (id uuid.UUID, err error) {
	err = accounting.ChangeBook(ctx, s.db, p, bookID, authorization.JournalCreate, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		id, err = accounting.Once(ctx, q, p, "finance.fixed_deposit.create", key, in, func() (uuid.UUID, error) { return addFixed(ctx, q, p, b, in) })
		return err
	})
	return id, err
}

func addFixed(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, in NewFixedDeposit) (uuid.UUID, error) {
	if err := in.check(ctx, q, b); err != nil {
		return uuid.Nil, err
	}
	account, err := q.AccountFor(ctx, dbgen.AccountForParams{BookID: b.ID, Purpose: ptr(accounting.FixedDeposits)})
	if err != nil {
		return uuid.Nil, err
	}
	var entry *accounting.Entry
	if in.MoneyAccountID != nil {
		money, err := accounting.UsableMoney(ctx, q, b.ID, *in.MoneyAccountID)
		if err != nil {
			return uuid.Nil, err
		}
		entry = &accounting.Entry{
			On: in.StartsOn, Narration: "Fixed deposit placed at " + in.Bank,
			Lines: []accounting.Line{accounting.Debit(account, in.AmountMinor), accounting.CreditTo(money, in.AmountMinor)},
		}
	} else if in.AccountID != nil && *in.AccountID != account {
		if err := postable(ctx, q, b.ID, *in.AccountID, "account_id", accounting.Asset); err != nil {
			return uuid.Nil, err
		}
		account = *in.AccountID
	}
	id := uuid.New()
	if err := q.CreateFixedDeposit(ctx, dbgen.CreateFixedDepositParams{
		ID: id, TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, Bank: in.Bank, Reference: in.Reference, AccountID: account, AmountMinor: in.AmountMinor,
		StartsOn: in.StartsOn, EndsOn: in.EndsOn, ExpectedInterestMinor: in.ExpectedInterestMinor, Note: in.Note, CreatedBy: p.UserID,
	}); err != nil {
		return uuid.Nil, err
	}
	if err := step(ctx, q, p, b, id, in.Bank, placed, in.StartsOn, 0, entry, map[string]any{"amount_minor": in.AmountMinor, "ends_on": in.EndsOn}); err != nil {
		return uuid.Nil, err
	}
	society, err := q.GetSociety(ctx, b.SocietyID)
	if err != nil {
		return uuid.Nil, err
	}
	loc, err := time.LoadLocation(society.Timezone)
	if err != nil {
		return uuid.Nil, err
	}
	for _, days := range remindOfEnd {
		y, m, d := in.EndsOn.Time.Date()
		at := time.Date(y, m, d-days, remindHour, 0, 0, 0, loc)
		if at.Before(time.Now()) {
			continue
		}
		if err := outbox.Add(ctx, q, outbox.Event{
			TenantID: &b.TenantID, Type: eventFixedDeposit, AggregateType: "fixed_deposit", AggregateID: id, Payload: struct{}{}, NotBefore: at,
		}); err != nil {
			return uuid.Nil, err
		}
	}
	return id, nil
}

// step writes down what happened, with its entry unless the books have it already.
func step(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, deposit uuid.UUID, bank, kind string, on pgtype.Date, interestMinor int64, entry *accounting.Entry, meta map[string]any) error {
	row := dbgen.AddFixedDepositStepParams{ID: uuid.New(), Kind: kind, HappenedOn: on, InterestMinor: interestMinor, FixedDepositID: deposit}
	if entry != nil {
		entry.Source, entry.SourceID, entry.By = accounting.FromFixedDeposit, row.ID, p.UserID
		id, posted, err := accounting.PostOrDraft(ctx, q, p, b, *entry)
		if err != nil {
			return err
		}
		row.JournalID, meta["posted"] = &id, posted
	}
	if err := q.AddFixedDepositStep(ctx, row); err != nil {
		return err
	}
	return accounting.Record(ctx, q, p, b, "finance.fixed_deposit."+kind, "fixed_deposit", deposit, "Fixed deposit at "+bank, meta)
}

// BankPaid is money that came from the bank: interest alone, or the deposit at its end with the interest that is paid then.
type BankPaid struct {
	HappenedOn     pgtype.Date `json:"happened_on"`
	AmountMinor    int64       `json:"amount_minor"`
	MoneyAccountID uuid.UUID   `json:"money_account_id"`
	// AccountID is the income that the interest counts as. At the end it is only needed when the amount differs from
	// what was placed.
	AccountID *uuid.UUID `json:"account_id"`
}

// AddInterest enters interest that the bank has paid while the deposit goes on.
func (s *Service) AddInterest(ctx context.Context, p *authorization.Principal, id uuid.UUID, in BankPaid, key string) (uuid.UUID, error) {
	return s.bankPaid(ctx, p, id, interest, in, key)
}

// EndFixedDeposit enters that the bank paid the money back. One that goes on is entered again, with its new end.
func (s *Service) EndFixedDeposit(ctx context.Context, p *authorization.Principal, id uuid.UUID, in BankPaid, key string) (uuid.UUID, error) {
	return s.bankPaid(ctx, p, id, ended, in, key)
}

func (s *Service) bankPaid(ctx context.Context, p *authorization.Principal, id uuid.UUID, kind string, in BankPaid, key string) (uuid.UUID, error) {
	err := s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadFixed(ctx, q, p, id, authorization.JournalCreate, true)
		if err != nil {
			return err
		}
		_, err = accounting.Once(ctx, q, p, "finance.fixed_deposit."+kind, key, []any{id, in}, func() (uuid.UUID, error) { return id, paidBack(ctx, q, p, b, r, kind, in) })
		return err
	})
	return id, err
}

func paidBack(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, r dbgen.ListFixedDepositsRow, kind string, in BankPaid) error {
	d := r.FinanceFixedDeposit
	if r.Status != running {
		return apperr.Conflict("INVALID_TRANSITION", "This fixed deposit has ended, or one of its entries still waits to be posted.")
	}
	today, err := accounting.Today(ctx, q, b.SocietyID)
	if err != nil {
		return err
	}
	gain := in.AmountMinor
	if kind == ended {
		gain -= d.AmountMinor
	}
	var v validate.Validator
	accounting.NotInFuture(&v, "happened_on", in.HappenedOn, today)
	v.Check(!in.HappenedOn.Time.Before(d.StartsOn.Time), "happened_on", "Choose a day after the money was placed.")
	v.Check(in.AmountMinor > 0 && in.AmountMinor <= accounting.MaxAmount, "amount_minor", "Enter an amount above zero.")
	v.Check(gain == 0 || in.AccountID != nil, "account_id", "Choose which income the interest is.")
	if err := v.Err(); err != nil {
		return err
	}
	money, err := accounting.UsableMoney(ctx, q, b.ID, in.MoneyAccountID)
	if err != nil {
		return err
	}
	lines := []accounting.Line{accounting.Debit(money, in.AmountMinor)}
	if gain != 0 {
		if err := postable(ctx, q, b.ID, *in.AccountID, "account_id", accounting.Income); err != nil {
			return err
		}
		if gain > 0 {
			lines = append(lines, accounting.CreditTo(*in.AccountID, gain))
		} else { // The bank took back interest that it had paid before.
			lines = append(lines, accounting.Debit(*in.AccountID, -gain))
		}
	}
	text := "Interest on the fixed deposit at "
	if kind == ended {
		text = "Fixed deposit paid back by "
		// Somebody may have written the end as an entry by hand.
		if balance, err := q.AccountBalance(ctx, d.AccountID); err != nil {
			return err
		} else if balance < d.AmountMinor {
			return apperr.Conflict("NOT_IN_BOOKS", "The books no longer show this fixed deposit. Look whether an entry by hand took it out already, and undo that first.")
		}
		lines = append(lines, accounting.CreditTo(d.AccountID, d.AmountMinor))
	}
	return step(ctx, q, p, b, d.ID, d.Bank, kind, in.HappenedOn, gain, &accounting.Entry{On: in.HappenedOn, Narration: text + d.Bank, Lines: lines},
		map[string]any{"amount_minor": in.AmountMinor, "happened_on": in.HappenedOn})
}

// RemoveFixedDeposit takes one off the list that was in the books before and was entered wrongly. Where placing the money
// made an entry, that is undone instead.
func (s *Service) RemoveFixedDeposit(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, b, err := loadFixed(ctx, q, p, id, authorization.JournalCreate, true)
		if err != nil {
			return err
		}
		steps, err := q.ListFixedDepositSteps(ctx, id)
		if err != nil {
			return err
		}
		if r.Status == removed {
			return errMovedOn
		}
		if len(steps) > 1 || steps[0].JournalID != nil {
			return apperr.Conflict("HAS_ENTRIES", "This fixed deposit has entries in the books. Undo those instead.")
		}
		today, err := accounting.Today(ctx, q, b.SocietyID)
		if err != nil {
			return err
		}
		return step(ctx, q, p, b, id, r.FinanceFixedDeposit.Bank, removed, today, 0, nil, map[string]any{})
	})
}

// restsOnNothing refuses to undo that money was placed while later steps of the same deposit count.
func restsOnNothing(ctx context.Context, q *dbgen.Queries, entry uuid.UUID) error {
	others, err := q.StepHoldsOthers(ctx, &entry)
	if err == nil && others {
		return apperr.Conflict("HAS_ENTRIES", "This fixed deposit has later entries. Undo those first.")
	}
	return err
}

func remindOfFixedDeposit(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	rows, err := q.ListFixedDeposits(ctx, dbgen.ListFixedDepositsParams{ID: &e.AggregateID})
	if err != nil || len(rows) == 0 || rows[0].Status != running {
		return err
	}
	d := rows[0].FinanceFixedDeposit
	b, err := q.GetBook(ctx, d.BookID)
	if err != nil {
		if database.IsNoRows(err) {
			return nil
		}
		return err
	}
	a := notification.Announcement{
		SocietyID: b.SocietyID, Topic: notification.Bills, Title: "The fixed deposit at " + d.Bank + " ends on " + d.EndsOn.Time.Format("2 January 2006"),
		Path: "/fixed-deposits/" + d.ID.String(), SubjectType: "fixed_deposit", SubjectID: d.ID, Permission: authorization.JournalCreate, AccountWide: true,
	}
	if b.ClubID != nil {
		a.Topic, a.Permission, a.ClubID, a.AccountWide = notification.Clubs, accounting.InClub(authorization.JournalCreate), b.ClubID, false
	}
	return notification.Announce(ctx, q, b.TenantID, a)
}
