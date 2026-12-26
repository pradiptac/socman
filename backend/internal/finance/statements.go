package finance

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/sheet"
)

// A bank statement says what really happened on an account. Each of its lines is matched with entries of the
// books, becomes payments of units, or is set aside with a reason. The application only suggests; a person
// decides about every line. See ADR-0050.
const (
	lineNew      = "new"
	lineMatched  = "matched"
	lineSetAside = "set_aside"
)

func withMoneyAccount(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetMoneyAccountRow, dbgen.FinanceBook, error) {
	m, err := q.GetMoneyAccount(ctx, id)
	if err := accounting.Found(err, "bank account"); err != nil {
		return m, dbgen.FinanceBook{}, err
	}
	b, err := accounting.Load(ctx, q, p, m.FinanceMoneyAccount.BookID, permission, "bank account")
	return m, b, err
}

type BankStatement struct {
	ID        uuid.UUID   `json:"id"`
	FileName  string      `json:"file_name"`
	FirstDay  pgtype.Date `json:"first_day"`
	LastDay   pgtype.Date `json:"last_day"`
	Lines     int64       `json:"lines"`
	NewLines  int64       `json:"new_lines"`
	CreatedBy string      `json:"created_by"`
	CreatedAt time.Time   `json:"created_at"`
}

func (s *Service) Statements(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out []BankStatement, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, _, err := withMoneyAccount(ctx, q, p, id, authorization.ReportView); err != nil {
			return err
		}
		rows, err := q.ListBankStatements(ctx, id)
		out = httpx.Convert(rows, func(r dbgen.ListBankStatementsRow) BankStatement {
			return BankStatement{r.ID, r.FileName, r.FirstDay, r.LastDay, r.Lines, r.NewLines, r.CreatedByName, r.CreatedAt}
		})
		return err
	})
	return out, err
}

// ReadIn is what came out of an uploaded statement.
type ReadIn struct {
	ID uuid.UUID `json:"id"`
	// Lines are those that are new here, and Known those that an earlier file had already.
	Lines int64 `json:"lines"`
	Known int64 `json:"known"`
}

func (s *Service) postStatement(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		ctx, p := r.Context(), authorization.FromContext(r.Context())
		if err := s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
			_, _, err := withMoneyAccount(ctx, q, p, id, authorization.BankReconcile)
			return err
		}); err != nil {
			return err
		}
		name, body, err := document.ReceiveBytes(w, r, maxStatement, "Choose a file of at most 5 MB.")
		if err != nil {
			return err
		}
		out, err := s.AddStatement(ctx, p, id, name, body)
		if err != nil {
			return err
		}
		return httpx.OK(w, r, http.StatusCreated, out)
	}
}

func (s *Service) AddStatement(ctx context.Context, p *authorization.Principal, id uuid.UUID, name string, body []byte) (out ReadIn, err error) {
	var currency string
	var today pgtype.Date
	if err := s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		_, b, err := withMoneyAccount(ctx, q, p, id, authorization.BankReconcile)
		if err != nil {
			return err
		}
		currency = b.Currency
		today, err = accounting.Today(ctx, q, b.SocietyID)
		return err
	}); err != nil {
		return out, err
	}
	lines, err := readStatement(body, currency, today.Time)
	if err != nil {
		return out, err
	}
	raw, err := json.Marshal(lines)
	if err != nil {
		return out, err
	}
	first, last := lines[0].day, lines[0].day
	for _, l := range lines {
		if l.day.Before(first) {
			first = l.day
		}
		if l.day.After(last) {
			last = l.day
		}
	}
	if name = cut(sheet.Clean(filepath.Base(strings.ReplaceAll(name, `\`, "/"))), 200); name == "" || name == "." {
		name = "Statement"
	}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		m, b, err := withMoneyAccount(ctx, q, p, id, authorization.BankReconcile)
		if err != nil {
			return err
		}
		if _, err := q.LockBook(ctx, b.ID); err != nil {
			return err
		}
		out.ID, err = q.CreateBankStatement(ctx, dbgen.CreateBankStatementParams{
			TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, MoneyAccountID: id, FileName: name,
			FirstDay: accounting.Day(first), LastDay: accounting.Day(last), CreatedBy: p.UserID,
		})
		if err != nil {
			return err
		}
		if out.Lines, err = q.AddBankLines(ctx, dbgen.AddBankLinesParams{Lines: raw, StatementID: out.ID}); err != nil {
			return err
		}
		if out.Known = int64(len(lines)) - out.Lines; out.Lines == 0 {
			return apperr.Conflict("NOTHING_NEW", "All lines of this file are here already.")
		}
		return accounting.Record(ctx, q, p, b, "finance.bank_statement.add", "bank_statement", out.ID, m.Name, map[string]any{"lines": out.Lines, "first_day": accounting.Day(first), "last_day": accounting.Day(last)})
	})
	return out, err
}

// RemoveStatement is for the wrong file. It works until somebody has dealt with one of its lines.
func (s *Service) RemoveStatement(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := q.GetBankStatement(ctx, id)
		if err := accounting.Found(err, "statement"); err != nil {
			return err
		}
		b, err := accounting.Lock(ctx, q, p, r.BookID, authorization.BankReconcile, "statement")
		if err != nil {
			return err
		}
		if r, err = q.GetBankStatement(ctx, id); err != nil {
			return accounting.Found(err, "statement")
		}
		if r.Used {
			return apperr.Conflict("STATEMENT_USED", "Lines of this file were matched or set aside already. Reopen them first.")
		}
		if err := q.DeleteBankLines(ctx, id); err != nil {
			return err
		}
		if err := q.DeleteBankStatement(ctx, id); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.bank_statement.remove", "bank_statement", id, r.FileName, nil)
	})
}

// StatementLine is one movement on a bank account.
type StatementLine struct {
	ID          uuid.UUID   `json:"id"`
	HappenedOn  pgtype.Date `json:"happened_on"`
	Description string      `json:"description"`
	Reference   *string     `json:"reference"`
	// AmountMinor is above zero for money that came in.
	AmountMinor int64           `json:"amount_minor"`
	Status      string          `json:"status"`
	Reason      *string         `json:"reason"`
	HandledBy   *string         `json:"handled_by"`
	HandledAt   *time.Time      `json:"handled_at"`
	Entries     json.RawMessage `json:"entries"`
	// Suggestions are what the line could be, the most likely first. They are for lines that are new.
	Suggestions []Suggestion `json:"suggestions"`
}

// Suggestion is an entry that stands in the books, a payment that an owner reported, or an open bill.
type Suggestion struct {
	Kind string `json:"kind"`
	// ID is that of the line in the books, the report or the bill.
	ID          uuid.UUID  `json:"id"`
	Text        string     `json:"text"`
	Number      *int32     `json:"number"`
	UnitID      *uuid.UUID `json:"unit_id"`
	UnitCode    *string    `json:"unit_code"`
	Payer       *string    `json:"payer"`
	AmountMinor int64      `json:"amount_minor"`
	// Because says what fits: reference, amount, unit and day.
	Because []string `json:"because"`
	score   int
}

// Kinds of suggestion.
const (
	isEntry = "entry"
	isClaim = "claim"
	isBill  = "bill"
)

func (s *Service) getStatementLines(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		c, err := httpx.ParseCursor(r)
		if err != nil {
			return err
		}
		status := r.URL.Query().Get("status")
		if !slices.Contains([]string{"", lineNew, lineMatched, lineSetAside}, status) {
			return apperr.BadRequest("status must be new, matched or set_aside.")
		}
		page, err := s.StatementLines(r.Context(), authorization.FromContext(r.Context()), id, status, c)
		if err != nil {
			return err
		}
		return httpx.Page(w, r, page)
	}
}

func (s *Service) StatementLines(ctx context.Context, p *authorization.Principal, id uuid.UUID, status string, c httpx.Cursor) (page httpx.PageOf[StatementLine], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		m, b, err := withMoneyAccount(ctx, q, p, id, authorization.ReportView)
		if err != nil {
			return err
		}
		rows, err := q.ListBankLines(ctx, dbgen.ListBankLinesParams{
			MoneyAccountID: id, Status: status, BeforeDay: accounting.Day(c.BeforeAt), BeforeID: c.BeforeID, RowLimit: c.Fetch(),
		})
		if err != nil {
			return err
		}
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListBankLinesRow) (time.Time, uuid.UUID) { return r.HappenedOn.Time, r.ID },
			func(r dbgen.ListBankLinesRow) StatementLine {
				return StatementLine{r.ID, r.HappenedOn, r.Description, r.Reference, r.AmountMinor, r.Status, r.Reason, r.HandledByName, r.HandledAt, r.Entries, []Suggestion{}}
			})
		return suggest(ctx, q, p, b, m, page.Items)
	})
	return page, err
}

// nearby is how many days the bank and the books may be apart for the same movement.
const nearby = 10

// suggest looks for what the new lines could be.
func suggest(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, m dbgen.GetMoneyAccountRow, lines []StatementLine) error {
	var first, last time.Time
	for _, l := range lines {
		if l.Status != lineNew {
			continue
		}
		if day := l.HappenedOn.Time; first.IsZero() || day.Before(first) {
			first = day
		}
		if day := l.HappenedOn.Time; day.After(last) {
			last = day
		}
	}
	if first.IsZero() {
		return nil
	}
	entries, err := q.ListUnmatchedEntries(ctx, dbgen.ListUnmatchedEntriesParams{
		MoneyAccountID: m.FinanceMoneyAccount.ID, FromDay: accounting.Day(first.AddDate(0, 0, -nearby)), UntilDay: accounting.Day(last.AddDate(0, 0, nearby)),
	})
	if err != nil {
		return err
	}
	var claims []dbgen.ListOpenClaimsRow
	var bills []dbgen.ListOpenBillsOfBookRow
	// Who owes what is not for everyone who reads the balance of the bank.
	if b.ClubID == nil && p.Holds(authorization.InvoiceView, accounting.At(b)) {
		if claims, err = q.ListOpenClaims(ctx, b.ID); err != nil {
			return err
		}
		if bills, err = q.ListOpenBillsOfBook(ctx, b.ID); err != nil {
			return err
		}
	}
	for i := range lines {
		if lines[i].Status == lineNew {
			lines[i].Suggestions = likely(lines[i], entries, claims, bills)
		}
	}
	return nil
}

// bare keeps the letters and digits of a text, so that "UTR: 4417-22" is found in "NEFT/UTR441722/RAO".
func bare(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, text)
}

// mentions finds the code of a unit as a word of its own: A-1 is not in A-10, nor 101 in 4101.
func mentions(text, code string) bool {
	text, code = strings.ToLower(text), strings.ToLower(code)
	letter := func(b byte) bool { return b >= '0' && b <= '9' || b >= 'a' && b <= 'z' }
	for from := 0; ; {
		at := strings.Index(text[from:], code)
		if at < 0 || code == "" {
			return false
		}
		at += from
		end := at + len(code)
		if (at == 0 || !letter(text[at-1])) && (end == len(text) || !letter(text[end])) {
			return true
		}
		from = at + 1
	}
}

func likely(l StatementLine, entries []dbgen.ListUnmatchedEntriesRow, claims []dbgen.ListOpenClaimsRow, bills []dbgen.ListOpenBillsOfBookRow) []Suggestion {
	all := l.Description + " " + orEmpty(l.Reference)
	text := bare(all)
	refers := func(reference string) bool { r := bare(reference); return len(r) >= 5 && strings.Contains(text, r) }
	apart := func(day pgtype.Date) int { return int(abs(int64(day.Time.Sub(l.HappenedOn.Time).Hours() / 24))) }
	out := []Suggestion{}
	add := func(s Suggestion, byReference, byUnit bool, days int) {
		s.Because = []string{}
		if byReference {
			s.Because, s.score = append(s.Because, "reference"), s.score+100
		}
		if s.AmountMinor == l.AmountMinor {
			s.Because, s.score = append(s.Because, "amount"), s.score+40
		}
		if byUnit {
			s.Because, s.score = append(s.Because, "unit"), s.score+50
		}
		if days >= 0 && days <= 2 {
			s.Because, s.score = append(s.Because, "day"), s.score+20-days
		}
		out = append(out, s)
	}
	for _, e := range entries {
		if days := apart(e.PostedOn); e.ChangeMinor == l.AmountMinor && days <= nearby {
			// What stands in the books already must not be entered again, so it comes before anything else.
			add(Suggestion{Kind: isEntry, ID: e.ID, Text: e.Narration, Number: &e.Number, AmountMinor: e.ChangeMinor, score: 10}, refers(orEmpty(e.Reference)), false, days)
		}
	}
	reported := map[uuid.UUID]bool{}
	for _, c := range claims {
		byReference, days := refers(c.Reference), apart(c.PaidOn)
		if byReference || c.AmountMinor == l.AmountMinor && days <= nearby {
			reported[c.UnitID] = true
			add(Suggestion{Kind: isClaim, ID: c.ID, Text: c.Reference, UnitID: &c.UnitID, UnitCode: &c.UnitCode, Payer: &c.ReportedByName, AmountMinor: c.AmountMinor}, byReference, mentions(all, c.UnitCode), days)
		}
	}
	for _, i := range bills {
		byUnit := mentions(all, i.UnitCode)
		if l.AmountMinor > 0 && !reported[i.UnitID] && (byUnit || i.OpenMinor == l.AmountMinor) {
			add(Suggestion{Kind: isBill, ID: i.ID, Text: fmt.Sprintf("Bill %d", i.Number), Number: &i.Number, UnitID: &i.UnitID, UnitCode: &i.UnitCode, Payer: &i.BillTo, AmountMinor: i.OpenMinor}, false, byUnit, -1)
		}
	}
	slices.SortStableFunc(out, func(a, b Suggestion) int { return b.score - a.score })
	return out[:min(len(out), 5)]
}

func (s *Service) changeLine(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, dbgen.FinanceBook, dbgen.FinanceBankLine) (map[string]any, error), action string) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		l, err := q.GetBankLine(ctx, id)
		if err := accounting.Found(err, "line"); err != nil {
			return err
		}
		b, err := accounting.Lock(ctx, q, p, l.BookID, authorization.BankReconcile, "line")
		if err != nil {
			return err
		}
		if l, err = q.GetBankLine(ctx, id); err != nil {
			return accounting.Found(err, "line")
		}
		meta, err := fn(q, b, l)
		if err != nil {
			return err
		}
		meta["amount_minor"], meta["happened_on"] = l.AmountMinor, l.HappenedOn
		return accounting.Record(ctx, q, p, b, "finance.bank_line."+action, "bank_line", id, fmt.Sprintf("Line of %s", l.HappenedOn.Time.Format("2 January 2006")), meta)
	})
}

var errLineOver = apperr.Conflict("INVALID_TRANSITION", "Somebody has already dealt with this line.")

func endLine(ctx context.Context, q *dbgen.Queries, l dbgen.FinanceBankLine, status string, reason *string, by uuid.UUID, from ...string) error {
	n, err := q.SetBankLine(ctx, dbgen.SetBankLineParams{Status: status, Reason: reason, HandledBy: &by, ID: l.ID, FromStatuses: from})
	return moved(n, err, errLineOver.Message)
}

// connect notes which entries a line stands for. Together they have to be exactly what the bank says.
func connect(ctx context.Context, q *dbgen.Queries, l dbgen.FinanceBankLine, by uuid.UUID, lines, journals []uuid.UUID) error {
	if err := endLine(ctx, q, l, lineMatched, nil, by, lineNew); err != nil {
		return err
	}
	n, err := q.AddBankLineEntries(ctx, dbgen.AddBankLineEntriesParams{BankLineID: l.ID, JournalLineIds: append([]uuid.UUID{}, lines...), JournalIds: append([]uuid.UUID{}, journals...)})
	if database.IsUniqueViolation(err) {
		return apperr.Conflict("ALREADY_MATCHED", "One of these entries belongs to another line of the bank already.")
	}
	if err != nil {
		return err
	}
	if int(n) != len(lines)+len(journals) {
		return accounting.Field("journal_line_ids", "Choose entries of this bank account.")
	}
	sum, err := q.SumBankLineEntries(ctx, l.ID)
	if err == nil && sum != l.AmountMinor {
		err = accounting.Field("journal_line_ids", "Together these entries are not what the bank says.")
	}
	return err
}

// Match names the entries of the books that a line stands for.
type Match struct {
	JournalLineIDs []uuid.UUID `json:"journal_line_ids"`
}

func (s *Service) MatchLine(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Match) error {
	return s.changeLine(ctx, p, id, func(q *dbgen.Queries, _ dbgen.FinanceBook, l dbgen.FinanceBankLine) (map[string]any, error) {
		if len(in.JournalLineIDs) == 0 || len(in.JournalLineIDs) > 200 {
			return nil, accounting.Field("journal_line_ids", "Choose at least one entry.")
		}
		return map[string]any{"entries": len(in.JournalLineIDs)}, connect(ctx, q, l, p.UserID, in.JournalLineIDs, nil)
	}, "match")
}

// Incoming says whose money a line is. One transfer may pay for several units.
type Incoming struct {
	Method   string      `json:"method"`
	Payments []ForAnUnit `json:"payments"`
}

type ForAnUnit struct {
	UnitID      uuid.UUID `json:"unit_id"`
	Payer       string    `json:"payer"`
	AmountMinor int64     `json:"amount_minor"`
	// InvoiceID is a bill to pay before older ones.
	InvoiceID *uuid.UUID `json:"invoice_id"`
	// PaymentClaimID is a report that this money confirms. Its unit and payer count then.
	PaymentClaimID *uuid.UUID `json:"payment_claim_id"`
}

// RecordLine turns money that came in into payments of units, and matches the line with them.
func (s *Service) RecordLine(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Incoming) error {
	return s.changeLine(ctx, p, id, func(q *dbgen.Queries, b dbgen.FinanceBook, l dbgen.FinanceBankLine) (map[string]any, error) {
		if b.ClubID != nil {
			return nil, apperr.Conflict("NOT_POSSIBLE", "A club has no units that pay. Enter the money where it belongs, and match it here.")
		}
		if err := p.Require(authorization.PaymentRecord, accounting.At(b)); err != nil {
			return nil, err
		}
		if l.Status != lineNew {
			return nil, errLineOver
		}
		if l.AmountMinor < 0 {
			return nil, apperr.Conflict("NOT_POSSIBLE", "This money went out, so it is no payment of a unit.")
		}
		if len(in.Payments) == 0 || len(in.Payments) > 50 {
			return nil, accounting.Field("payments", "Say who paid.")
		}
		sum := int64(0)
		for _, x := range in.Payments {
			if x.AmountMinor <= 0 || x.AmountMinor > accounting.MaxAmount {
				return nil, accounting.Field("payments", "Enter amounts above zero.")
			}
			sum += x.AmountMinor
		}
		if sum != l.AmountMinor {
			return nil, accounting.Field("payments", "Together this has to be what the bank says.")
		}
		journals := make([]uuid.UUID, 0, len(in.Payments))
		for i, x := range in.Payments {
			payment, err := s.recordPart(ctx, q, p, b, l, x, in.Method)
			if err != nil {
				return nil, apperr.Under(err, fmt.Sprintf("payments.%d.", i))
			}
			source := payment
			journal, err := q.JournalOfSource(ctx, dbgen.JournalOfSourceParams{SourceType: accounting.FromPayment, SourceID: &source})
			if err != nil {
				return nil, err
			}
			journals = append(journals, journal)
		}
		return map[string]any{"payments": len(in.Payments)}, connect(ctx, q, l, p.UserID, nil, journals)
	}, "record")
}

func (s *Service) recordPart(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, l dbgen.FinanceBankLine, x ForAnUnit, method string) (uuid.UUID, error) {
	if x.PaymentClaimID == nil {
		// What the bank wrote is no reference: it may be the same each month, and a reference counts once.
		reference, note := l.Reference, l.Description
		if reference == nil && method == "cheque" {
			reference = ptr(strings.TrimSpace(cut(l.Description, 60)) + ", " + l.HappenedOn.Time.Format(time.DateOnly))
		}
		return record(ctx, q, p, b, NewPayment{
			UnitID: x.UnitID, Payer: x.Payer, MoneyAccountID: l.MoneyAccountID, Method: method, Reference: reference, ReceivedOn: l.HappenedOn,
			AmountMinor: x.AmountMinor, InvoiceID: x.InvoiceID, Note: &note,
		})
	}
	c, err := q.GetPaymentClaim(ctx, *x.PaymentClaimID)
	if database.IsNoRows(err) || err == nil && (c.FinancePaymentClaim.BookID != b.ID || c.FinancePaymentClaim.Status != claimReported) {
		return uuid.Nil, accounting.Field("payment_claim_id", "Somebody has already dealt with this report.")
	}
	if err != nil {
		return uuid.Nil, err
	}
	return confirm(ctx, q, p, b, c, Arrival{MoneyAccountID: l.MoneyAccountID, ReceivedOn: l.HappenedOn, AmountMinor: &x.AmountMinor})
}

// SetLineAside is for what needs no entry, or gets one later.
func (s *Service) SetLineAside(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.changeLine(ctx, p, id, func(q *dbgen.Queries, _ dbgen.FinanceBook, l dbgen.FinanceBankLine) (map[string]any, error) {
		if err := in.Check(); err != nil {
			return nil, err
		}
		return map[string]any{"reason": in.Reason}, endLine(ctx, q, l, lineSetAside, &in.Reason, p.UserID, lineNew)
	}, "set_aside")
}

// ReopenLine undoes what was decided about a line. Payments that came from it stay; they are corrected like others.
func (s *Service) ReopenLine(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeLine(ctx, p, id, func(q *dbgen.Queries, _ dbgen.FinanceBook, l dbgen.FinanceBankLine) (map[string]any, error) {
		if compared, err := q.BankLineIsCompared(ctx, id); err != nil {
			return nil, err
		} else if compared {
			return nil, apperr.Conflict("COMPARED", "A finished comparison with the bank relies on this line, so it stays as it is.")
		}
		if err := q.ClearBankLineEntries(ctx, id); err != nil {
			return nil, err
		}
		n, err := q.SetBankLine(ctx, dbgen.SetBankLineParams{Status: lineNew, ID: l.ID, FromStatuses: []string{lineMatched, lineSetAside}})
		return map[string]any{}, moved(n, err, "This line is open already.")
	}, "reopen")
}
