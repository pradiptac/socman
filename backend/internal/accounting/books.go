package accounting

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// Kinds of late fee.
const (
	NoLateFee      = "none"
	FixedLateFee   = "fixed"
	PercentLateFee = "percent"
)

// Book is one set of accounts.
type Book struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Currency string    `json:"currency"`
	Rules
	LegalEntity LegalEntity `json:"legal_entity"`
	Version     int32       `json:"version"`
	Years       []Year      `json:"years"`
}

// LegalEntity is who the money belongs to in law.
type LegalEntity struct {
	Name               string  `json:"name"`
	RegistrationNumber *string `json:"registration_number"`
	TaxNumber          *string `json:"tax_number"`
}

func (e *LegalEntity) check(v *validate.Validator) {
	e.Name = strings.TrimSpace(e.Name)
	e.RegistrationNumber, e.TaxNumber = validate.Clean(e.RegistrationNumber), validate.Clean(e.TaxNumber)
	v.Text("legal_entity.name", e.Name, 200)
	v.Optional("legal_entity.registration_number", e.RegistrationNumber, 80)
	v.Optional("legal_entity.tax_number", e.TaxNumber, 40)
}

// Rules are what a society decides about its bills and entries.
type Rules struct {
	// PaymentDetails say how to pay, on every bill.
	PaymentDetails *string `json:"payment_details"`
	DueDays        int16   `json:"due_days"`
	// OwnEntryLimitMinor is up to which amount someone may post an entry that they wrote themselves.
	OwnEntryLimitMinor int64 `json:"own_entry_limit_minor"`
	// LateFeeValue is an amount, or hundredths of a percent.
	LateFeeKind      string `json:"late_fee_kind"`
	LateFeeValue     int64  `json:"late_fee_value"`
	LateFeeGraceDays int16  `json:"late_fee_grace_days"`
	// LateFeeBasis says who confirmed that the society may charge it.
	LateFeeBasis *string `json:"late_fee_basis"`
}

func (in *Rules) check(v *validate.Validator) {
	in.PaymentDetails, in.LateFeeBasis = validate.Clean(in.PaymentDetails), validate.Clean(in.LateFeeBasis)
	v.Optional("payment_details", in.PaymentDetails, 1000)
	v.Check(in.DueDays >= 0 && in.DueDays <= 90, "due_days", "Enter a number from 0 to 90.")
	v.Check(in.OwnEntryLimitMinor >= 0 && in.OwnEntryLimitMinor <= MaxAmount, "own_entry_limit_minor", "Enter an amount of zero or more.")
	v.OneOf("late_fee_kind", in.LateFeeKind, NoLateFee, FixedLateFee, PercentLateFee)
	v.Check(in.LateFeeGraceDays >= 0 && in.LateFeeGraceDays <= 365, "late_fee_grace_days", "Enter a number from 0 to 365.")
	if in.LateFeeKind == NoLateFee {
		in.LateFeeValue, in.LateFeeBasis = 0, nil
		return
	}
	v.Check(in.LateFeeValue > 0 && in.LateFeeValue <= MaxAmount, "late_fee_value", "Enter more than zero.")
	v.Check(in.LateFeeKind != PercentLateFee || in.LateFeeValue <= 1000, "late_fee_value", "Enter at most 10% a month.")
	v.Check(in.LateFeeBasis != nil, "late_fee_basis", "Say who confirmed that the society may charge this.")
	v.Optional("late_fee_basis", in.LateFeeBasis, 300)
}

type Year struct {
	ID       uuid.UUID   `json:"id"`
	Name     string      `json:"name"`
	StartsOn pgtype.Date `json:"starts_on"`
	EndsOn   pgtype.Date `json:"ends_on"`
	Months   []Month     `json:"months"`
}

type Month struct {
	ID       uuid.UUID   `json:"id"`
	StartsOn pgtype.Date `json:"starts_on"`
	EndsOn   pgtype.Date `json:"ends_on"`
	Status   string      `json:"status"`
	ClosedBy *string     `json:"closed_by"`
	ClosedAt *time.Time  `json:"closed_at"`
}

// Books lists the book of the society, or nothing before it is opened.
func (s *Service) Books(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []Book, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.ReportView, tenancy.At(society)); err != nil {
			return err
		}
		rows, err := q.ListBooks(ctx, societyID)
		out = make([]Book, len(rows))
		for i, r := range rows {
			b, e := r.FinanceBook, r.FinanceLegalEntity
			out[i] = Book{
				ID: b.ID, Name: b.Name, Currency: b.Currency, Version: b.Version,
				LegalEntity: LegalEntity{e.Name, e.RegistrationNumber, e.TaxNumber},
				Rules: Rules{
					b.PaymentDetails, b.DueDays, b.OwnEntryLimitMinor, b.LateFeeKind, b.LateFeeValue, b.LateFeeGraceDays, b.LateFeeBasis,
				},
			}
			if out[i].Years, err = years(ctx, q, b.ID); err != nil {
				return err
			}
		}
		return err
	})
	return out, err
}

func years(ctx context.Context, q *dbgen.Queries, bookID uuid.UUID) ([]Year, error) {
	rows, err := q.ListFiscalYears(ctx, bookID)
	if err != nil {
		return nil, err
	}
	months, err := q.ListPeriods(ctx, bookID)
	out := make([]Year, len(rows))
	for i, y := range rows {
		out[i] = Year{y.ID, y.Name, y.StartsOn, y.EndsOn, []Month{}}
		for _, m := range months {
			if m.FiscalYearID == y.ID {
				out[i].Months = append(out[i].Months, Month{m.ID, m.StartsOn, m.EndsOn, m.Status, m.ClosedByName, m.ClosedAt})
			}
		}
	}
	return out, err
}

type NewBook struct {
	LegalEntity LegalEntity `json:"legal_entity"`
	// YearStartsOn is the first day of the financial year in which the books begin.
	YearStartsOn pgtype.Date `json:"year_starts_on"`
}

// Uses that the application itself has for an account.
const (
	Dues    = "dues"
	Credit  = "credit"
	Opening = "opening"
	LateFee = "late_fee"
	Money   = "money"
)

// chart is what a new book starts with. The society can rename accounts and add more.
var chart = []struct{ code, name, kind, purpose string }{
	{"1100", "Dues from units", "asset", Dues},
	{"1200", "Deposits paid", "asset", ""},
	{"2100", "Paid ahead by units", "liability", Credit},
	{"2200", "Bills to pay", "liability", ""},
	{"2300", "Deposits held", "liability", ""},
	{"2400", "Taxes to pay", "liability", ""},
	{"3100", "Opening balances", "equity", Opening},
	{"3200", "Reserve fund", "equity", ""},
	{"4100", "Maintenance charges", "income", ""},
	{"4200", "Late fees", "income", LateFee},
	{"4300", "Interest from the bank", "income", ""},
	{"4900", "Other income", "income", ""},
	{"5100", "Security", "expense", ""},
	{"5200", "Cleaning", "expense", ""},
	{"5300", "Repairs and maintenance", "expense", ""},
	{"5400", "Electricity and water", "expense", ""},
	{"5500", "Office and administration", "expense", ""},
	{"5600", "Bank charges", "expense", ""},
	{"5900", "Other expenses", "expense", ""},
}

// OpenBook starts the books of a society with a chart of accounts, a cash box and one financial year.
func (s *Service) OpenBook(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewBook) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.BookManage, tenancy.At(society)); err != nil {
			return err
		}
		today, err := Today(ctx, q, societyID)
		if err != nil {
			return err
		}
		var v validate.Validator
		in.LegalEntity.check(&v)
		v.Date("year_starts_on", in.YearStartsOn)
		start := in.YearStartsOn.Time
		v.Check(start.Day() == 1, "year_starts_on", "Choose the first day of a month.")
		v.Check(start.AddDate(2, 0, 0).After(today.Time) && !start.After(today.Time.AddDate(1, 0, 0)), "year_starts_on", "Choose this financial year, the one before or the next.")
		if err := v.Err(); err != nil {
			return err
		}
		entity, err := q.CreateLegalEntity(ctx, dbgen.CreateLegalEntityParams{
			TenantID: p.TenantID, SocietyID: societyID, Name: in.LegalEntity.Name,
			RegistrationNumber: in.LegalEntity.RegistrationNumber, TaxNumber: in.LegalEntity.TaxNumber,
		})
		if err != nil {
			return err
		}
		b, err := q.CreateBook(ctx, dbgen.CreateBookParams{
			TenantID: p.TenantID, SocietyID: societyID, LegalEntityID: entity, Name: society.Name, Currency: society.Currency,
			FirstMonth: int16(start.Month()), CreatedBy: p.UserID, //nolint:gosec // At most 12.
		})
		if database.Violated(err) == "books_one_per_society" {
			return apperr.Conflict("BOOKS_OPEN", "The books of this society are already open.")
		}
		if err != nil {
			return err
		}
		id = b.ID
		for _, a := range chart {
			row := dbgen.CreateAccountParams{TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, Code: a.code, Name: a.name, Type: a.kind}
			if a.purpose != "" {
				row.Purpose = &a.purpose
			}
			if _, err := q.CreateAccount(ctx, row); err != nil {
				return err
			}
		}
		if _, err := addMoneyAccount(ctx, q, b, NewMoneyAccount{Name: "Cash in hand", Kind: "cash"}); err != nil {
			return err
		}
		if err := addYear(ctx, q, b, start); err != nil {
			return err
		}
		return Record(ctx, q, p, b, "finance.book.open", "book", b.ID, b.Name, map[string]any{"year_starts_on": in.YearStartsOn, "currency": b.Currency})
	})
	return id, err
}

func addYear(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, start time.Time) error {
	end := start.AddDate(1, 0, -1)
	name := fmt.Sprint(start.Year())
	if end.Year() != start.Year() {
		name = fmt.Sprintf("%d–%02d", start.Year(), end.Year()%100)
	}
	id, err := q.CreateFiscalYear(ctx, dbgen.CreateFiscalYearParams{
		TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, Name: name, StartsOn: Day(start), EndsOn: Day(end),
	})
	if err != nil {
		return err
	}
	return q.CreatePeriods(ctx, id)
}

// AddYear adds the financial year after the last one.
func (s *Service) AddYear(ctx context.Context, p *authorization.Principal, bookID uuid.UUID) error {
	return ChangeBook(ctx, s.db, p, bookID, authorization.BookManage, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		rows, err := q.ListFiscalYears(ctx, bookID)
		if err != nil {
			return err
		}
		today, err := Today(ctx, q, b.SocietyID)
		if err != nil {
			return err
		}
		start := rows[0].EndsOn.Time.AddDate(0, 0, 1)
		if start.After(today.Time.AddDate(1, 0, 0)) {
			return apperr.Conflict("TOO_EARLY", "The next financial year is already there.")
		}
		if err := addYear(ctx, q, b, start); err != nil {
			return err
		}
		return Record(ctx, q, p, b, "finance.book.add_year", "book", b.ID, b.Name, map[string]any{"starts_on": Day(start)})
	})
}

type BookChange struct {
	Rules
	LegalEntity LegalEntity `json:"legal_entity"`
	Version     int32       `json:"version"`
}

func (s *Service) UpdateBook(ctx context.Context, p *authorization.Principal, id uuid.UUID, in BookChange) error {
	return ChangeBook(ctx, s.db, p, id, authorization.BookManage, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		var v validate.Validator
		in.LegalEntity.check(&v)
		in.check(&v)
		if err := v.Err(); err != nil {
			return err
		}
		if err := One(q.UpdateBook(ctx, dbgen.UpdateBookParams{
			PaymentDetails: in.PaymentDetails, DueDays: in.DueDays, OwnEntryLimitMinor: in.OwnEntryLimitMinor, LateFeeKind: in.LateFeeKind,
			LateFeeValue: in.LateFeeValue, LateFeeGraceDays: in.LateFeeGraceDays, LateFeeBasis: in.LateFeeBasis, ID: id, Version: in.Version,
		})); err != nil {
			return err
		}
		if err := q.UpdateLegalEntity(ctx, dbgen.UpdateLegalEntityParams{
			Name: in.LegalEntity.Name, RegistrationNumber: in.LegalEntity.RegistrationNumber, TaxNumber: in.LegalEntity.TaxNumber, ID: b.LegalEntityID,
		}); err != nil {
			return err
		}
		return Record(ctx, q, p, b, "finance.book.update", "book", id, b.Name, map[string]any{
			"payment_details_changed": deref(b.PaymentDetails) != deref(in.PaymentDetails), "due_days": in.DueDays,
			"own_entry_limit_minor": in.OwnEntryLimitMinor, "late_fee_kind": in.LateFeeKind, "late_fee_value": in.LateFeeValue,
			"late_fee_grace_days": in.LateFeeGraceDays, "late_fee_basis": in.LateFeeBasis,
		})
	})
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// changePeriod locks the book too, so that no entry is posted into a month while it is being closed.
func (s *Service) changePeriod(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, dbgen.FinanceBook, dbgen.FinancePeriod, dbgen.PeriodNeighboursRow) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		m, err := q.GetPeriod(ctx, id)
		if err := Found(err, "month"); err != nil {
			return err
		}
		b, err := Lock(ctx, q, p, m.BookID, authorization.BookManage, "month")
		if err != nil {
			return err
		}
		around, err := q.PeriodNeighbours(ctx, id)
		if err != nil {
			return err
		}
		return fn(q, b, m, around)
	})
}

// ClosePeriod makes a month final. Months close in order, so that nothing changes behind a closed one.
func (s *Service) ClosePeriod(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changePeriod(ctx, p, id, func(q *dbgen.Queries, b dbgen.FinanceBook, m dbgen.FinancePeriod, around dbgen.PeriodNeighboursRow) error {
		today, err := Today(ctx, q, b.SocietyID)
		if err != nil {
			return err
		}
		switch {
		case !m.EndsOn.Time.Before(today.Time):
			return apperr.Conflict("TOO_EARLY", "This month is not over yet.")
		case around.EarlierOpen:
			return apperr.Conflict("EARLIER_OPEN", "Close the months before this one first.")
		case around.Drafts > 0:
			return apperr.Conflict("DRAFTS_LEFT", "There are entries in this month that nobody has posted. Post or discard them first.")
		}
		n, err := q.ClosePeriod(ctx, dbgen.ClosePeriodParams{ClosedBy: &p.UserID, ID: id})
		if err := moved(n, err, "This month is already closed."); err != nil {
			return err
		}
		return Record(ctx, q, p, b, "finance.period.close", "period", id, monthName(m), nil)
	})
}

type Reason struct {
	Reason string `json:"reason"`
}

func (in *Reason) Check() error {
	in.Reason = strings.TrimSpace(in.Reason)
	var v validate.Validator
	v.Text("reason", in.Reason, 500)
	return v.Err()
}

func (s *Service) ReopenPeriod(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Reason) error {
	return s.changePeriod(ctx, p, id, func(q *dbgen.Queries, b dbgen.FinanceBook, m dbgen.FinancePeriod, around dbgen.PeriodNeighboursRow) error {
		if err := in.Check(); err != nil {
			return err
		}
		if around.LaterClosed {
			return apperr.Conflict("LATER_CLOSED", "Open the months after this one first.")
		}
		n, err := q.ReopenPeriod(ctx, id)
		if err := moved(n, err, "This month is open."); err != nil {
			return err
		}
		return Record(ctx, q, p, b, "finance.period.reopen", "period", id, monthName(m), map[string]any{"reason": in.Reason})
	})
}

func monthName(m dbgen.FinancePeriod) string { return m.StartsOn.Time.Format("January 2006") }

// moved reports a step that the record has already taken or can no longer take.
func moved(n int64, err error, message string) error {
	if err == nil && n == 0 {
		return apperr.Conflict("INVALID_TRANSITION", message)
	}
	return err
}
