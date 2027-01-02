package accounting

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// What an entry came from.
const (
	FromInvoice    = "invoice"
	FromPayment    = "payment"
	FromSettlement = "settlement"
	FromExpense    = "expense"
	FromCorrection = "correction"
	FromClubBill   = "club_bill"
	FromClubEntry  = "club_entry"
	// What a society or club owes a vendor, that it no longer does, and that it paid.
	FromVendorBill          = "vendor_bill"
	FromVendorBillCancelled = "vendor_bill_cancelled"
	FromVendorPayment       = "vendor_payment"
	FromDeposit             = "deposit"
	// Bills for those who own no home, and what they paid.
	FromPayerBill    = "payer_bill"
	FromPayerPayment = "payer_payment"
	// A step of a fixed deposit.
	FromFixedDeposit = "fixed_deposit"
	// What staff earned in a month, and that it was paid out.
	FromPayroll        = "payroll"
	FromPayrollPayment = "payroll_payment"
	// The value of the store at the end of a month.
	FromStore = "store"
	manual    = "manual"
)

// Line is one side of an entry: a debit or a credit of one account.
type Line struct {
	AccountID   uuid.UUID `json:"account_id"`
	DebitMinor  int64     `json:"debit_minor"`
	CreditMinor int64     `json:"credit_minor"`
	Note        *string   `json:"note"`
	// UnitID is whose dues or credit it changes. Only bills and payments set it.
	UnitID *uuid.UUID `json:"-"`
}

// Debit and Credit make the two kinds of line.
func Debit(account uuid.UUID, minor int64) Line { return Line{AccountID: account, DebitMinor: minor} }

// CreditTo is the counterpart of Debit.
func CreditTo(account uuid.UUID, minor int64) Line {
	return Line{AccountID: account, CreditMinor: minor}
}

// For marks the line as being about a unit.
func (l Line) For(unit uuid.UUID) Line { l.UnitID = &unit; return l }

// Entry is something to post.
type Entry struct {
	On        pgtype.Date
	Source    string
	SourceID  uuid.UUID
	Narration string
	// Reverses names an entry that this one undoes. Its lines are then those of that entry, turned round.
	Reverses *uuid.UUID
	Lines    []Line
	By       uuid.UUID
}

// Post writes a final entry in the caller's transaction, which must hold the lock on the book.
func Post(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, e Entry) (uuid.UUID, error) {
	id, err := q.CreateJournal(ctx, dbgen.CreateJournalParams{
		TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, PostedOn: e.On, SourceType: e.Source, SourceID: &e.SourceID,
		Narration: e.Narration, ReversesID: e.Reverses, CreatedBy: e.By,
	})
	if err != nil {
		return id, explainPosting(err)
	}
	if e.Reverses != nil {
		err = q.AddReversedLines(ctx, dbgen.AddReversedLinesParams{JournalID: id, ReversesID: *e.Reverses})
	} else {
		err = addLines(ctx, q, id, e.Lines)
	}
	if err != nil {
		return id, err
	}
	_, err = post(ctx, q, b, id, 1, e.By)
	return id, err
}

// PostOrDraft writes an entry that a person could write by hand too. Above the book's limit it waits as a draft until
// someone else posts it. The caller holds the lock on the book.
func PostOrDraft(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, b dbgen.FinanceBook, e Entry) (id uuid.UUID, posted bool, err error) {
	if err := OpenOn(ctx, q, b.ID, e.On); err != nil {
		return id, false, err
	}
	var total int64
	for _, l := range e.Lines {
		total += l.DebitMinor
	}
	if May(p, b, authorization.JournalPost) && total <= b.OwnEntryLimitMinor {
		id, err = Post(ctx, q, b, e)
		return id, true, err
	}
	id, err = draft(ctx, q, b, e)
	return id, false, err
}

func draft(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, e Entry) (uuid.UUID, error) {
	id, err := q.CreateJournal(ctx, dbgen.CreateJournalParams{
		TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, PostedOn: e.On, SourceType: e.Source, SourceID: &e.SourceID, Narration: e.Narration, CreatedBy: e.By,
	})
	if err != nil {
		return id, err
	}
	return id, addLines(ctx, q, id, e.Lines)
}

// Propose writes an entry that the application worked out. It waits until somebody else than the person in whose name
// it was made has posted it, whatever the amount, and those who can are told. The caller holds the lock on the book.
func Propose(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, e Entry) (uuid.UUID, error) {
	if err := OpenOn(ctx, q, b.ID, e.On); err != nil {
		return uuid.Nil, err
	}
	id, err := draft(ctx, q, b, e)
	if database.Violated(err) == "journals_one_proposed" {
		return id, apperr.Conflict("ALREADY_WAITING", "An entry for this is already waiting to be posted.")
	}
	if err != nil {
		return id, err
	}
	a := notification.Announcement{
		SocietyID: b.SocietyID, Topic: notification.Bills, ClubID: b.ClubID, AccountWide: b.ClubID == nil, Except: e.By, Permission: authorization.JournalPost,
		Title: "An entry waits to be posted: " + e.Narration, Path: "/entries/" + id.String(), SubjectType: "journal", SubjectID: id,
	}
	if b.ClubID != nil {
		a.Permission = InClub(a.Permission)
	}
	return id, notification.Announce(ctx, q, b.TenantID, a)
}

// proposed are the sources of entries that the application works out.
var proposed = []string{FromPayroll, FromPayrollPayment, FromStore}

// Undoable says whether an entry is corrected by itself. Others follow from a bill or a payment, which is corrected instead.
func Undoable(source string) bool {
	return source == manual || source == FromFixedDeposit || source == FromPayroll || source == FromPayrollPayment
}

func addLines(ctx context.Context, q *dbgen.Queries, journalID uuid.UUID, lines []Line) error {
	type row struct {
		Line
		Position int        `json:"position"`
		UnitID   *uuid.UUID `json:"unit_id"`
	}
	rows := make([]row, len(lines))
	for i, l := range lines {
		rows[i] = row{l, i + 1, l.UnitID}
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	return q.AddJournalLines(ctx, dbgen.AddJournalLinesParams{Lines: raw, JournalID: journalID})
}

// post gives a draft its number and makes it final. The database checks the balance and the month.
func post(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, id uuid.UUID, version int32, by uuid.UUID) (int32, error) {
	number, err := Number(ctx, q, b, "journal", 1)
	if err != nil {
		return 0, err
	}
	n, err := q.PostJournal(ctx, dbgen.PostJournalParams{Number: &number, PostedBy: &by, ID: id, Version: version})
	return number, One(n, explainPosting(err))
}

// Number takes the next numbers of a kind in a book and returns the last of them. The numbers of a change
// that fails are free again, so none is ever missing.
func Number(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook, kind string, howMany int) (int32, error) {
	return q.TakeNumbers(ctx, dbgen.TakeNumbersParams{
		BookID: b.ID, Kind: kind, TenantID: b.TenantID, SocietyID: b.SocietyID, HowMany: int32(howMany), //nolint:gosec // At most the number of units.
	})
}

// OpenOn reports why nothing can be posted on a day, before something waits for a decision that posts it.
func OpenOn(ctx context.Context, q *dbgen.Queries, bookID uuid.UUID, day pgtype.Date) error {
	status, err := q.PeriodStatusOn(ctx, dbgen.PeriodStatusOnParams{BookID: bookID, Day: day})
	switch {
	case database.IsNoRows(err):
		return errNoPeriod
	case err == nil && status == "closed":
		return errPeriodClosed
	}
	return err
}

var (
	errNoPeriod     = apperr.Conflict("NO_PERIOD", "The books have no financial year for this date. Add the year, or choose another date.")
	errPeriodClosed = apperr.Conflict("PERIOD_CLOSED", "The books are closed for this month. Choose a date in an open month.")
)

func explainPosting(err error) error {
	switch database.Violated(err) {
	case "journals_no_period":
		return errNoPeriod
	case "journals_period_closed":
		return errPeriodClosed
	case "journals_balance":
		return apperr.Conflict("NOT_BALANCED", "The debits and credits of this entry are not equal.")
	case "journals_one_per_source", "journals_reverses_id_key":
		return apperr.Conflict("ALREADY_POSTED", "This was already posted.")
	}
	return err
}

// JournalListItem is an entry in a list. The unit in its narration makes it readable without its lines.
type JournalListItem struct {
	ID         uuid.UUID   `json:"id"`
	Number     *int32      `json:"number"`
	PostedOn   pgtype.Date `json:"posted_on"`
	Narration  string      `json:"narration"`
	Status     string      `json:"status"`
	Source     string      `json:"source"`
	TotalMinor int64       `json:"total_minor"`
	CreatedAt  time.Time   `json:"created_at"`
}

// JournalFilter narrows a list of entries.
type JournalFilter struct {
	Status string
	Manual bool
}

func (s *Service) getJournals(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		c, err := httpx.ParseCursor(r)
		if err != nil {
			return err
		}
		f := JournalFilter{Status: r.URL.Query().Get("status"), Manual: r.URL.Query().Get("manual") == "true"}
		if f.Status != "" && f.Status != "draft" && f.Status != "posted" {
			return apperr.BadRequest("status must be draft or posted.")
		}
		page, err := s.Journals(r.Context(), authorization.FromContext(r.Context()), id, f, c)
		if err != nil {
			return err
		}
		return httpx.Page(w, r, page)
	}
}

func (s *Service) Journals(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, f JournalFilter, c httpx.Cursor) (page httpx.PageOf[JournalListItem], err error) {
	err = InBook(ctx, s.db, p, bookID, authorization.JournalView, func(q *dbgen.Queries, _ dbgen.FinanceBook) error {
		rows, err := q.ListJournals(ctx, dbgen.ListJournalsParams{
			BookID: bookID, Status: f.Status, ManualOnly: f.Manual, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
		})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListJournalsRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
			func(r dbgen.ListJournalsRow) JournalListItem {
				return JournalListItem{r.ID, r.Number, r.PostedOn, r.Narration, r.Status, r.SourceType, r.TotalMinor, r.CreatedAt}
			})
		return err
	})
	return page, err
}

// Journal is an entry with its lines.
type Journal struct {
	JournalListItem
	// SourceID is the bill, payment, expense or correction it came from.
	SourceID     *uuid.UUID    `json:"source_id"`
	Version      int32         `json:"version"`
	CreatedBy    string        `json:"created_by"`
	CreatedByYou bool          `json:"created_by_you"`
	PostedBy     *string       `json:"posted_by"`
	PostedAt     *time.Time    `json:"posted_at"`
	Reverses     *JournalName  `json:"reverses"`
	ReversedBy   *JournalName  `json:"reversed_by"`
	Lines        []JournalLine `json:"lines"`
	// CanPost is false for an entry that someone else has to post.
	CanPost bool `json:"can_post"`
	// CorrectionID is a request to undo this entry that nobody has decided yet.
	CorrectionID *uuid.UUID `json:"correction_id"`
}

type JournalName struct {
	ID     uuid.UUID `json:"id"`
	Number int32     `json:"number"`
}

type JournalLine struct {
	Line
	AccountCode string  `json:"account_code"`
	AccountName string  `json:"account_name"`
	UnitCode    *string `json:"unit_code"`
}

func (s *Service) Journal(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Journal, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := q.GetJournal(ctx, id)
		if err := Found(err, "entry"); err != nil {
			return err
		}
		j := r.FinanceJournal
		b, err := Load(ctx, q, p, j.BookID, authorization.JournalView, "entry")
		if err != nil {
			return err
		}
		out = Journal{
			JournalListItem: JournalListItem{j.ID, j.Number, j.PostedOn, j.Narration, j.Status, j.SourceType, 0, j.CreatedAt},
			SourceID:        j.SourceID, Version: j.Version, CreatedBy: r.CreatedByName, CreatedByYou: j.CreatedBy == p.UserID,
			PostedBy: r.PostedByName, PostedAt: j.PostedAt,
		}
		if j.SourceType == FromFixedDeposit {
			of, err := q.FixedDepositOfStep(ctx, *j.SourceID)
			if err != nil {
				return err
			}
			out.SourceID = &of
		}
		if j.ReversesID != nil {
			out.Reverses = &JournalName{*j.ReversesID, *r.ReversesNumber}
		}
		if r.ReversedByID != nil && r.ReversedByNumber != nil {
			out.ReversedBy = &JournalName{*r.ReversedByID, *r.ReversedByNumber}
		}
		lines, err := q.ListJournalLines(ctx, id)
		if err != nil {
			return err
		}
		out.Lines = httpx.Convert(lines, func(l dbgen.ListJournalLinesRow) JournalLine {
			out.TotalMinor += l.DebitMinor
			return JournalLine{Line{l.AccountID, l.DebitMinor, l.CreditMinor, l.Note, l.UnitID}, l.AccountCode, l.AccountName, l.UnitCode}
		})
		out.CanPost = j.Status == "draft" && May(p, b, authorization.JournalPost) && mayPost(p, b, j, out.TotalMinor)
		pending, err := q.OpenCorrectionOf(ctx, &id)
		if database.IsNoRows(err) {
			return nil
		}
		out.CorrectionID = &pending
		return err
	})
	return out, err
}

type NewJournal struct {
	PostedOn  pgtype.Date `json:"posted_on"`
	Narration string      `json:"narration"`
	Lines     []Line      `json:"lines"`
}

func (in *NewJournal) check(ctx context.Context, q *dbgen.Queries, b dbgen.FinanceBook) error {
	in.Narration = strings.TrimSpace(in.Narration)
	var v validate.Validator
	v.Date("posted_on", in.PostedOn)
	v.Text("narration", in.Narration, 300)
	v.Check(len(in.Lines) >= 2 && len(in.Lines) <= 100, "lines", "An entry needs at least two lines.")
	if err := v.Err(); err != nil {
		return err
	}
	var debits, credits int64
	for i := range in.Lines {
		l, name := &in.Lines[i], fmt.Sprintf("lines.%d", i)
		l.Note = validate.Clean(l.Note)
		v.Optional(name+".note", l.Note, 200)
		one := (l.DebitMinor > 0) != (l.CreditMinor > 0) && l.DebitMinor >= 0 && l.CreditMinor >= 0
		v.Check(one && l.DebitMinor <= MaxAmount && l.CreditMinor <= MaxAmount, name, "Enter either a debit or a credit.")
		debits, credits = debits+l.DebitMinor, credits+l.CreditMinor
	}
	v.Check(debits == credits, "lines", "The debits and credits have to be equal.")
	if err := v.Err(); err != nil {
		return err
	}
	for i, l := range in.Lines {
		name := fmt.Sprintf("lines.%d.account_id", i)
		a, err := Usable(ctx, q, b.ID, l.AccountID, name)
		if err != nil {
			return err
		}
		if purpose := deref(a.Purpose); slices.Contains([]string{Dues, Credit, Vendors, Deposits, Payers}, purpose) {
			return Field(name, "Only bills, payments and deposits change this account.")
		}
	}
	return nil
}

// AddJournal writes a draft. It counts once it is posted.
func (s *Service) AddJournal(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in NewJournal, key string) (id uuid.UUID, err error) {
	err = ChangeBook(ctx, s.db, p, bookID, authorization.JournalCreate, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		id, err = Once(ctx, q, p, "finance.journal.create", key, in, func() (uuid.UUID, error) {
			if err := in.check(ctx, q, b); err != nil {
				return uuid.Nil, err
			}
			id, err := q.CreateJournal(ctx, dbgen.CreateJournalParams{
				TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, PostedOn: in.PostedOn, SourceType: manual, Narration: in.Narration, CreatedBy: p.UserID,
			})
			if err != nil {
				return id, err
			}
			if err := addLines(ctx, q, id, in.Lines); err != nil {
				return id, err
			}
			return id, Record(ctx, q, p, b, "finance.journal.create", "journal", id, in.Narration, nil)
		})
		return err
	})
	return id, err
}

// changeDraft runs fn for a draft that a person wrote.
func (s *Service) changeDraft(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.FinanceBook, dbgen.FinanceJournal) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		j, err := q.GetJournal(ctx, id)
		if err := Found(err, "entry"); err != nil {
			return err
		}
		b, err := Lock(ctx, q, p, j.FinanceJournal.BookID, permission, "entry")
		if err != nil {
			return err
		}
		// Read again under the lock.
		if j, err = q.GetJournal(ctx, id); err != nil {
			return err
		}
		if j.FinanceJournal.Status != "draft" {
			return apperr.Conflict("INVALID_TRANSITION", "This entry is final.")
		}
		return fn(q, b, j.FinanceJournal)
	})
}

type JournalChange struct {
	NewJournal
	Version int32 `json:"version"`
}

var errNotYours = apperr.New(http.StatusForbidden, "NOT_YOURS", "Only the person who wrote this entry can change it. You can discard it and write another.")

// UpdateJournal is for the person who wrote the draft. Otherwise someone could post, under another name,
// what they wrote themselves.
func (s *Service) UpdateJournal(ctx context.Context, p *authorization.Principal, id uuid.UUID, in JournalChange) error {
	return s.changeDraft(ctx, p, id, authorization.JournalCreate, func(q *dbgen.Queries, b dbgen.FinanceBook, j dbgen.FinanceJournal) error {
		if j.CreatedBy != p.UserID {
			return errNotYours
		}
		if j.SourceType != manual {
			return apperr.Conflict("NOT_MANUAL", "This entry was worked out from something else. Discard it and make it there again.")
		}
		if err := in.check(ctx, q, b); err != nil {
			return err
		}
		if err := One(q.UpdateJournal(ctx, dbgen.UpdateJournalParams{PostedOn: in.PostedOn, Narration: in.Narration, ID: id, Version: in.Version})); err != nil {
			return err
		}
		if err := q.ClearJournalLines(ctx, id); err != nil {
			return err
		}
		if err := addLines(ctx, q, id, in.Lines); err != nil {
			return err
		}
		return Record(ctx, q, p, b, "finance.journal.update", "journal", id, in.Narration, nil)
	})
}

// Seen is the version that someone looked at before they decided.
type Seen struct {
	Version int32 `json:"version"`
}

func mayPost(p *authorization.Principal, b dbgen.FinanceBook, j dbgen.FinanceJournal, total int64) bool {
	return j.CreatedBy != p.UserID || total <= b.OwnEntryLimitMinor && !slices.Contains(proposed, j.SourceType)
}

// PostJournal makes an entry final. Above the book's limit, and for what the application proposed, that takes someone
// else than its author.
func (s *Service) PostJournal(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Seen) error {
	return s.changeDraft(ctx, p, id, authorization.JournalPost, func(q *dbgen.Queries, b dbgen.FinanceBook, j dbgen.FinanceJournal) error {
		lines, err := q.ListJournalLines(ctx, id)
		if err != nil {
			return err
		}
		var total int64
		for _, l := range lines {
			total += l.DebitMinor
		}
		if !mayPost(p, b, j, total) {
			return apperr.New(http.StatusForbidden, "SELF_APPROVAL", "Someone else has to post this entry, because you wrote it.")
		}
		number, err := post(ctx, q, b, id, in.Version, p.UserID)
		if err != nil {
			return err
		}
		return Record(ctx, q, p, b, "finance.journal.post", "journal", id, j.Narration, map[string]any{"number": number, "total_minor": total})
	})
}

func (s *Service) DiscardJournal(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeDraft(ctx, p, id, authorization.JournalCreate, func(q *dbgen.Queries, b dbgen.FinanceBook, j dbgen.FinanceJournal) error {
		n, err := q.DiscardJournal(ctx, id)
		if err := moved(n, err, "This entry is final."); err != nil {
			return err
		}
		return Record(ctx, q, p, b, "finance.journal.discard", "journal", id, j.Narration, nil)
	})
}
