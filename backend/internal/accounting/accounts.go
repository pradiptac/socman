package accounting

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// Types of account.
const (
	Asset     = "asset"
	Liability = "liability"
	Equity    = "equity"
	Income    = "income"
	Expense   = "expense"
)

const (
	active = "active"
	closed = "closed"
)

// Account is a line in the chart of accounts.
type Account struct {
	ID   uuid.UUID `json:"id"`
	Code string    `json:"code"`
	Name string    `json:"name"`
	Type string    `json:"type"`
	// Purpose is what the application uses it for, if anything.
	Purpose *string `json:"purpose"`
	Status  string  `json:"status"`
	// BalanceMinor is above zero for more debits than credits.
	BalanceMinor int64 `json:"balance_minor"`
	Version      int32 `json:"version"`
}

func (s *Service) Accounts(ctx context.Context, p *authorization.Principal, bookID uuid.UUID) (out []Account, err error) {
	err = InBook(ctx, s.db, p, bookID, authorization.ReportView, func(q *dbgen.Queries, _ dbgen.FinanceBook) error {
		rows, err := q.ListAccounts(ctx, bookID)
		out = httpx.Convert(rows, func(a dbgen.ListAccountsRow) Account {
			return Account{a.ID, a.Code, a.Name, a.Type, a.Purpose, a.Status, a.BalanceMinor, a.Version}
		})
		return err
	})
	return out, err
}

type NewAccount struct {
	Code string `json:"code"`
	Name string `json:"name"`
	Type string `json:"type"`
}

var codePattern = regexp.MustCompile(`^[0-9]{3,8}$`)

func (s *Service) AddAccount(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in NewAccount) (id uuid.UUID, err error) {
	err = ChangeBook(ctx, s.db, p, bookID, authorization.AccountManage, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
		var v validate.Validator
		v.Check(codePattern.MatchString(in.Code), "code", "Use 3 to 8 digits.")
		v.Text("name", in.Name, 80)
		v.OneOf("type", in.Type, Asset, Liability, Equity, Income, Expense)
		if err := v.Err(); err != nil {
			return err
		}
		a, err := q.CreateAccount(ctx, dbgen.CreateAccountParams{
			TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, Code: in.Code, Name: in.Name, Type: in.Type,
		})
		if err != nil {
			return explainAccount(err)
		}
		id = a.ID
		return Record(ctx, q, p, b, "finance.account.create", "account", id, a.Code+" "+a.Name, map[string]any{"type": in.Type})
	})
	return id, err
}

func explainAccount(err error) error {
	switch database.Violated(err) {
	case "accounts_book_id_code_key":
		return Field("code", "Another account has this number.")
	case "accounts_one_per_name":
		return Field("name", "Another account has this name.")
	}
	return err
}

type AccountChange struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Version int32  `json:"version"`
}

func (s *Service) changeAccount(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.FinanceBook, dbgen.FinanceAccount) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		a, err := q.GetAccount(ctx, id)
		if err := Found(err, "account"); err != nil {
			return err
		}
		b, err := Lock(ctx, q, p, a.BookID, permission, "account")
		if err != nil {
			return err
		}
		return fn(q, b, a)
	})
}

func (s *Service) UpdateAccount(ctx context.Context, p *authorization.Principal, id uuid.UUID, in AccountChange) error {
	return s.changeAccount(ctx, p, id, authorization.AccountManage, func(q *dbgen.Queries, b dbgen.FinanceBook, a dbgen.FinanceAccount) error {
		in.Name = strings.TrimSpace(in.Name)
		var v validate.Validator
		v.Text("name", in.Name, 80)
		v.OneOf("status", in.Status, active, closed)
		if err := v.Err(); err != nil {
			return err
		}
		if deref(a.Purpose) == Money {
			return apperr.Conflict("MONEY_ACCOUNT", "Change this under bank and cash.")
		}
		if in.Status == closed && a.Status == active {
			if a.Purpose != nil {
				return Field("status", "Bills and payments use this account, so it stays open.")
			}
			if err := closable(ctx, q, b, a); err != nil {
				return err
			}
		}
		if err := One(q.UpdateAccount(ctx, dbgen.UpdateAccountParams{Name: in.Name, Status: in.Status, ID: id, Version: in.Version})); err != nil {
			return explainAccount(err)
		}
		return Record(ctx, q, p, b, "finance.account.update", "account", id, a.Code+" "+in.Name,
			audit.Changes("name", a.Name, in.Name, "status", a.Status, in.Status))
	})
}

// closable refuses to close an account that still holds something or would go on being used. What income and
// expense accounts hold only says what happened, so it does not matter.
func closable(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, a dbgen.FinanceAccount) error {
	if a.Type != Income && a.Type != Expense {
		if balance, err := q.AccountBalance(ctx, a.ID); err != nil {
			return err
		} else if balance != 0 {
			return Field("status", "This account still has a balance.")
		}
	}
	today, err := Today(ctx, q, b.SocietyID)
	if err != nil {
		return err
	}
	used, err := q.AccountInUse(ctx, dbgen.AccountInUseParams{AccountID: a.ID, Today: today})
	if err == nil && used {
		err = Field("status", "A charge, a tax, a shop or other payer, or a place to book still uses this account.")
	}
	return err
}

// Usable checks that an account chosen in a form is open, belongs to the book, and is of one of the types.
func Usable(ctx context.Context, q *dbgen.Queries, bookID, id uuid.UUID, field string, types ...string) (dbgen.FinanceAccount, error) {
	a, err := q.GetAccount(ctx, id)
	if err != nil && !database.IsNoRows(err) {
		return a, err
	}
	if err != nil || a.BookID != bookID || a.Status != active || len(types) > 0 && !slices.Contains(types, a.Type) {
		return a, Field(field, "Choose an account from the list.")
	}
	return a, nil
}

// MoneyAccount is a bank account or a cash box.
type MoneyAccount struct {
	ID        uuid.UUID `json:"id"`
	AccountID uuid.UUID `json:"account_id"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind"`
	BankName  *string   `json:"bank_name"`
	// Ending is the last digits of the account number.
	Ending       *string `json:"ending"`
	Status       string  `json:"status"`
	BalanceMinor int64   `json:"balance_minor"`
	// ComparedUntil is the day up to which the books were found to agree with the bank.
	ComparedUntil        pgtype.Date `json:"compared_until"`
	OpenReconciliationID *uuid.UUID  `json:"open_reconciliation_id"`
	Version              int32       `json:"version"`
}

func (s *Service) MoneyAccounts(ctx context.Context, p *authorization.Principal, bookID uuid.UUID) (out []MoneyAccount, err error) {
	err = InBook(ctx, s.db, p, bookID, authorization.ReportView, func(q *dbgen.Queries, _ dbgen.FinanceBook) error {
		rows, err := q.ListMoneyAccounts(ctx, bookID)
		out = httpx.Convert(rows, func(r dbgen.ListMoneyAccountsRow) MoneyAccount {
			m := r.FinanceMoneyAccount
			return MoneyAccount{
				m.ID, m.AccountID, r.Name, m.Kind, m.BankName, m.Ending, r.Status, r.BalanceMinor, r.ComparedUntil, r.OpenReconciliationID, m.Version,
			}
		})
		return err
	})
	return out, err
}

type NewMoneyAccount struct {
	Name     string  `json:"name"`
	Kind     string  `json:"kind"`
	BankName *string `json:"bank_name"`
	Ending   *string `json:"ending"`
}

var endingPattern = regexp.MustCompile(`^[0-9]{2,4}$`)

func (in *NewMoneyAccount) check(v *validate.Validator) {
	in.Name = strings.TrimSpace(in.Name)
	in.BankName, in.Ending = validate.Clean(in.BankName), validate.Clean(in.Ending)
	v.Text("name", in.Name, 80)
	v.OneOf("kind", in.Kind, "bank", "cash", "clearing")
	v.Optional("bank_name", in.BankName, 80)
	v.Check(in.Ending == nil || endingPattern.MatchString(*in.Ending), "ending", "Enter only the last 2 to 4 digits.")
}

func (s *Service) AddMoneyAccount(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in NewMoneyAccount) (id uuid.UUID, err error) {
	err = ChangeBook(ctx, s.db, p, bookID, authorization.AccountManage, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		var v validate.Validator
		in.check(&v)
		if err := v.Err(); err != nil {
			return err
		}
		if id, err = addMoneyAccount(ctx, q, b, in); err != nil {
			return err
		}
		return Record(ctx, q, p, b, "finance.money_account.create", "money_account", id, in.Name, map[string]any{"kind": in.Kind})
	})
	return id, err
}

func addMoneyAccount(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, in NewMoneyAccount) (uuid.UUID, error) {
	code, err := q.NextAccountCode(ctx, b.ID)
	if err != nil {
		return uuid.Nil, err
	}
	purpose := Money
	a, err := q.CreateAccount(ctx, dbgen.CreateAccountParams{
		TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, Code: fmt.Sprint(code), Name: in.Name, Type: Asset, Purpose: &purpose,
	})
	if err != nil {
		return uuid.Nil, explainAccount(err)
	}
	return q.CreateMoneyAccount(ctx, dbgen.CreateMoneyAccountParams{
		TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, AccountID: a.ID, Kind: in.Kind, BankName: in.BankName, Ending: in.Ending,
	})
}

type MoneyAccountChange struct {
	Name     string  `json:"name"`
	BankName *string `json:"bank_name"`
	Ending   *string `json:"ending"`
	Status   string  `json:"status"`
	Version  int32   `json:"version"`
}

func (s *Service) UpdateMoneyAccount(ctx context.Context, p *authorization.Principal, id uuid.UUID, in MoneyAccountChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		m, err := q.GetMoneyAccount(ctx, id)
		if err := Found(err, "bank account"); err != nil {
			return err
		}
		b, err := Lock(ctx, q, p, m.FinanceMoneyAccount.BookID, authorization.AccountManage, "bank account")
		if err != nil {
			return err
		}
		as := NewMoneyAccount{in.Name, m.FinanceMoneyAccount.Kind, in.BankName, in.Ending}
		var v validate.Validator
		as.check(&v)
		v.OneOf("status", in.Status, active, closed)
		if err := v.Err(); err != nil {
			return err
		}
		if in.Status == closed && m.Status == active {
			a, err := q.GetAccount(ctx, m.FinanceMoneyAccount.AccountID)
			if err != nil {
				return err
			}
			if err := closable(ctx, q, b, a); err != nil {
				return err
			}
		}
		if err := One(q.UpdateMoneyAccount(ctx, dbgen.UpdateMoneyAccountParams{BankName: as.BankName, Ending: as.Ending, ID: id, Version: in.Version})); err != nil {
			return err
		}
		if err := q.SetMoneyAccountName(ctx, dbgen.SetMoneyAccountNameParams{Name: as.Name, Status: in.Status, ID: m.FinanceMoneyAccount.AccountID}); err != nil {
			return explainAccount(err)
		}
		return Record(ctx, q, p, b, "finance.money_account.update", "money_account", id, as.Name,
			audit.Changes("name", m.Name, as.Name, "status", m.Status, in.Status))
	})
}

// UsableMoney checks that a bank account chosen in a form is open and belongs to the book, and returns its
// account in the books.
func UsableMoney(ctx context.Context, q *dbgen.Queries, bookID, id uuid.UUID) (uuid.UUID, error) {
	m, err := q.GetMoneyAccount(ctx, id)
	if database.IsNoRows(err) || err == nil && (m.FinanceMoneyAccount.BookID != bookID || m.Status != active) {
		return uuid.Nil, Field("money_account_id", "Choose a bank account or cash box from the list.")
	}
	return m.FinanceMoneyAccount.AccountID, err
}
