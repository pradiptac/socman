package accounting

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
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
	// OfSociety is true for the book of a club that belongs to the society in law.
	OfSociety bool   `json:"of_society"`
	Version   int32  `json:"version"`
	Years     []Year `json:"years"`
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
		out, err = books(ctx, q, societyID, nil)
		return err
	})
	return out, err
}

// ClubBooks lists the book of a club, or nothing before it is opened.
func (s *Service) ClubBooks(ctx context.Context, p *authorization.Principal, clubID uuid.UUID) (out []Book, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		c, err := loadClub(ctx, q, p, clubID, authorization.ReportView)
		if err != nil {
			return err
		}
		out, err = books(ctx, q, c.SocietyID, &c.ID)
		return err
	})
	return out, err
}

func loadClub(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.ClubClub, error) {
	c, err := q.GetClub(ctx, id)
	return c, allow(err, p, dbgen.FinanceBook{TenantID: c.TenantID, SocietyID: c.SocietyID, ClubID: &id}, permission, "club")
}

func books(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID, clubID *uuid.UUID) ([]Book, error) {
	rows, err := q.ListBooks(ctx, dbgen.ListBooksParams{SocietyID: societyID, ClubID: clubID})
	out := make([]Book, len(rows))
	for i, r := range rows {
		b, e := r.FinanceBook, r.FinanceLegalEntity
		out[i] = Book{
			ID: b.ID, Name: b.Name, Currency: b.Currency, Version: b.Version, OfSociety: r.OfSociety,
			LegalEntity: LegalEntity{e.Name, e.RegistrationNumber, e.TaxNumber},
			Rules: Rules{
				b.PaymentDetails, b.DueDays, b.OwnEntryLimitMinor, b.LateFeeKind, b.LateFeeValue, b.LateFeeGraceDays, b.LateFeeBasis,
			},
		}
		if out[i].Years, err = years(ctx, q, b.ID); err != nil {
			return nil, err
		}
	}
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

// Uses that the application itself has for an account. In a club each kind of bill has its own.
const (
	Dues       = "dues"
	Credit     = "credit"
	Opening    = "opening"
	LateFee    = "late_fee"
	Money      = "money"
	Membership = "membership"
	Booking    = "booking"
	Event      = "event"
	Restaurant = "restaurant"
	Vendors    = "vendors"
	// Deposits are what the society holds for others. A club has none.
	Deposits = "deposits"
	// Payers owe the society although they own no home, such as a shop. A club has none.
	Payers = "payers"
	// FixedDeposits is money that lies at a bank until a day.
	FixedDeposits = "fixed_deposits"
	// StaffPay is what staff earned, and PayOwed what of it was not paid out yet.
	StaffPay = "pay"
	PayOwed  = "pay_owed"
	// Store is the value of the parts that are there, and StoreUsed what it went down by.
	Store     = "store"
	StoreUsed = "store_used"
)

type starting struct{ code, name, kind, purpose string }

// clubChart is what the book of a club starts with.
var clubChart = []starting{
	{"1100", "Owed by members", "asset", Dues},
	{"1200", "Deposits paid", "asset", ""},
	{"1300", "Fixed deposits", "asset", FixedDeposits},
	{"1400", "Parts in the store", "asset", Store},
	{"2100", "Owed to members", "liability", Credit},
	{"2200", "Bills to pay", "liability", ""},
	{"2250", "Owed to vendors", "liability", Vendors},
	{"2260", "Pay owed to staff", "liability", PayOwed},
	{"2300", "Deposits held", "liability", ""},
	{"2400", "Taxes to pay", "liability", ""},
	{"3100", "Opening balances", "equity", Opening},
	{"3200", "Reserve fund", "equity", ""},
	{"4100", "Memberships", "income", Membership},
	{"4200", "Bookings", "income", Booking},
	{"4300", "Events and classes", "income", Event},
	{"4400", "Restaurant", "income", Restaurant},
	{"4500", "Interest from the bank", "income", ""},
	{"4900", "Other income", "income", ""},
	{"5100", "Staff and coaches", "expense", StaffPay},
	{"5200", "Cleaning", "expense", ""},
	{"5300", "Repairs and maintenance", "expense", ""},
	{"5350", "Used from the store", "expense", StoreUsed},
	{"5400", "Electricity and water", "expense", ""},
	{"5500", "Office and administration", "expense", ""},
	{"5600", "Bank charges", "expense", ""},
	{"5700", "Food and drink", "expense", ""},
	{"5900", "Other expenses", "expense", ""},
}

// chart is what a new book starts with. The society can rename accounts and add more.
var chart = []starting{
	{"1100", "Dues from units", "asset", Dues},
	{"1150", "Owed by others", "asset", Payers},
	{"1200", "Deposits paid", "asset", ""},
	{"1300", "Fixed deposits", "asset", FixedDeposits},
	{"1400", "Parts in the store", "asset", Store},
	{"2100", "Paid ahead by units", "liability", Credit},
	{"2200", "Bills to pay", "liability", ""},
	{"2250", "Owed to vendors", "liability", Vendors},
	{"2260", "Pay owed to staff", "liability", PayOwed},
	{"2300", "Deposits held", "liability", Deposits},
	{"2400", "Taxes to pay", "liability", ""},
	{"3100", "Opening balances", "equity", Opening},
	{"3200", "Reserve fund", "equity", ""},
	{"4100", "Maintenance charges", "income", ""},
	{"4200", "Late fees", "income", LateFee},
	{"4300", "Interest from the bank", "income", ""},
	{"4900", "Other income", "income", ""},
	{"5050", "Pay of staff", "expense", StaffPay},
	{"5100", "Security", "expense", ""},
	{"5200", "Cleaning", "expense", ""},
	{"5300", "Repairs and maintenance", "expense", ""},
	{"5350", "Used from the store", "expense", StoreUsed},
	{"5400", "Electricity and water", "expense", ""},
	{"5500", "Office and administration", "expense", ""},
	{"5600", "Bank charges", "expense", ""},
	{"5900", "Other expenses", "expense", ""},
}

// AccountOf finds the account that a book has for a purpose. A book that an older release opened can be without it, and
// gets it now. The caller holds the book.
func AccountOf(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, purpose string) (uuid.UUID, error) {
	id, err := q.AccountFor(ctx, dbgen.AccountForParams{BookID: b.ID, Purpose: &purpose})
	if !database.IsNoRows(err) {
		return id, err
	}
	for _, a := range chart {
		if a.purpose != purpose {
			continue
		}
		code, err := strconv.ParseInt(a.code, 10, 32)
		if err != nil {
			return id, err
		}
		return q.AddAccountFor(ctx, dbgen.AddAccountForParams{BookID: b.ID, FromCode: int32(code), Name: a.name, Type: a.kind, Purpose: &purpose})
	}
	return id, err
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
		var v validate.Validator
		in.LegalEntity.check(&v)
		if err := checkStart(ctx, q, &v, societyID, in.YearStartsOn); err != nil {
			return err
		}
		id, err = openBook(ctx, q, p, dbgen.CreateBookParams{TenantID: p.TenantID, SocietyID: societyID, Name: society.Name, Currency: society.Currency}, &in.LegalEntity, in.YearStartsOn.Time)
		return err
	})
	return id, err
}

type NewClubBook struct {
	// LegalEntity is only given for a club that is registered on its own. Otherwise its money belongs to
	// the society, although it is counted apart.
	LegalEntity  *LegalEntity `json:"legal_entity"`
	YearStartsOn pgtype.Date  `json:"year_starts_on"`
}

// OpenClubBook starts the books of a club, which nobody of the society can read.
func (s *Service) OpenClubBook(ctx context.Context, p *authorization.Principal, clubID uuid.UUID, in NewClubBook) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		c, err := loadClub(ctx, q, p, clubID, authorization.BookManage)
		if err != nil {
			return err
		}
		society, err := q.GetSociety(ctx, c.SocietyID)
		if err != nil {
			return err
		}
		var v validate.Validator
		if in.LegalEntity != nil {
			in.LegalEntity.check(&v)
		}
		if err := checkStart(ctx, q, &v, c.SocietyID, in.YearStartsOn); err != nil {
			return err
		}
		row := dbgen.CreateBookParams{TenantID: c.TenantID, SocietyID: c.SocietyID, ClubID: &c.ID, Name: c.Name, Currency: society.Currency}
		if in.LegalEntity == nil {
			main, err := q.ListBooks(ctx, dbgen.ListBooksParams{SocietyID: c.SocietyID})
			if err != nil {
				return err
			}
			if len(main) == 0 {
				return apperr.Conflict("NO_BOOKS", "The society has not opened its books yet, so the club cannot belong to it there. Ask its treasurer to open them, or enter the club as registered on its own.")
			}
			row.LegalEntityID = main[0].FinanceBook.LegalEntityID
		}
		id, err = openBook(ctx, q, p, row, in.LegalEntity, in.YearStartsOn.Time)
		return err
	})
	return id, err
}

func checkStart(ctx context.Context, q *dbgen.Queries, v *validate.Validator, societyID uuid.UUID, day pgtype.Date) error {
	today, err := Today(ctx, q, societyID)
	if err != nil {
		return err
	}
	v.Date("year_starts_on", day)
	v.Check(day.Time.Day() == 1, "year_starts_on", "Choose the first day of a month.")
	v.Check(day.Time.AddDate(2, 0, 0).After(today.Time) && !day.Time.After(today.Time.AddDate(1, 0, 0)), "year_starts_on", "Choose this financial year, the one before or the next.")
	return v.Err()
}

// openBook makes a book with its accounts, a cash box and one financial year. Without an entity the row
// names one that is there.
func openBook(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, row dbgen.CreateBookParams, entity *LegalEntity, start time.Time) (id uuid.UUID, err error) {
	if entity != nil {
		if row.LegalEntityID, err = q.CreateLegalEntity(ctx, dbgen.CreateLegalEntityParams{
			TenantID: row.TenantID, SocietyID: row.SocietyID, Name: entity.Name, RegistrationNumber: entity.RegistrationNumber, TaxNumber: entity.TaxNumber,
		}); err != nil {
			return id, err
		}
	}
	row.FirstMonth, row.CreatedBy = int16(start.Month()), p.UserID //nolint:gosec // At most 12.
	b, err := q.CreateBook(ctx, row)
	switch database.Violated(err) {
	case "books_one_per_society":
		return id, apperr.Conflict("BOOKS_OPEN", "The books of this society are already open.")
	case "books_one_per_club":
		return id, apperr.Conflict("BOOKS_OPEN", "The books of this club are already open.")
	}
	if err != nil {
		return id, err
	}
	accounts := chart
	if b.ClubID != nil {
		accounts = clubChart
	}
	for _, a := range accounts {
		account := dbgen.CreateAccountParams{TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, Code: a.code, Name: a.name, Type: a.kind}
		if a.purpose != "" {
			account.Purpose = &a.purpose
		}
		if _, err := q.CreateAccount(ctx, account); err != nil {
			return id, err
		}
	}
	if _, err := addMoneyAccount(ctx, q, b, NewMoneyAccount{Name: "Cash in hand", Kind: "cash"}); err != nil {
		return id, err
	}
	if err := addYear(ctx, q, b, start); err != nil {
		return id, err
	}
	return b.ID, Record(ctx, q, p, b, "finance.book.open", "book", b.ID, b.Name, map[string]any{"year_starts_on": Day(start), "currency": b.Currency})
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
		v.Check(b.ClubID == nil || in.LateFeeKind == NoLateFee, "late_fee_kind", "A club cannot charge late fees here yet.")
		now, err := books(ctx, q, b.SocietyID, b.ClubID)
		if err != nil {
			return err
		}
		// People of a club do not change who the society is.
		e, was := in.LegalEntity, now[0].LegalEntity
		v.Check(!now[0].OfSociety || e.Name == was.Name && deref(e.RegistrationNumber) == deref(was.RegistrationNumber) && deref(e.TaxNumber) == deref(was.TaxNumber),
			"legal_entity.name", "The club belongs to the society, which changes this in its own books.")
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
		if in.OwnEntryLimitMinor > b.OwnEntryLimitMinor {
			// Whoever raises the limit may be the one whom it holds back.
			if err := TellDeciders(ctx, q, p, b, notification.Announcement{
				Title: "The limit up to which people post their own entries was raised", Path: "/book-settings", SubjectType: "book", SubjectID: id,
			}); err != nil {
				return err
			}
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
		case around.WaitingExpenses > 0:
			return apperr.Conflict("EXPENSES_WAITING", "There are expenses in this month that nobody has decided about. Approve or reject them first.")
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

// Issuer is who a bill or receipt comes from.
type Issuer struct {
	Name               string  `json:"name"`
	RegistrationNumber *string `json:"registration_number"`
	TaxNumber          *string `json:"tax_number"`
}

// IssuerOf finds it for what is written in a book.
func IssuerOf(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook) (Issuer, error) {
	e, err := q.GetLegalEntity(ctx, b.LegalEntityID)
	return Issuer{e.Name, e.RegistrationNumber, e.TaxNumber}, err
}

// CheckReason is Check for a reason that not every step has.
func CheckReason(reason *string) error {
	if reason == nil {
		return nil
	}
	in := Reason{*reason}
	err := in.Check()
	*reason = in.Reason
	return err
}
