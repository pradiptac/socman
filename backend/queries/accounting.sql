-- name: CreateLegalEntity :one
INSERT INTO finance.legal_entities (tenant_id, society_id, name, registration_number, tax_number)
VALUES (@tenant_id, @society_id, @name, @registration_number, @tax_number) RETURNING id;

-- name: UpdateLegalEntity :exec
UPDATE finance.legal_entities SET name = @name, registration_number = @registration_number, tax_number = @tax_number
WHERE id = @id;

-- name: CreateBook :one
INSERT INTO finance.books (tenant_id, society_id, club_id, legal_entity_id, name, currency, first_month, created_by)
VALUES (@tenant_id, @society_id, sqlc.narg('club_id'), @legal_entity_id, @name, @currency, @first_month, @created_by) RETURNING *;

-- name: ListBooks :many
-- The book of a society, or that of one of its clubs, whose money may belong to the society in law.
SELECT sqlc.embed(b), sqlc.embed(e),
    EXISTS (SELECT 1 FROM finance.books o WHERE o.legal_entity_id = e.id AND o.club_id IS NULL AND b.club_id IS NOT NULL) AS of_society
FROM finance.books b JOIN finance.legal_entities e ON e.id = b.legal_entity_id
WHERE b.society_id = @society_id AND b.club_id IS NOT DISTINCT FROM sqlc.narg('club_id')::uuid;

-- name: GetBook :one
SELECT * FROM finance.books WHERE id = @id;

-- name: LockBook :one
-- Every change to what a book holds takes this lock first, so that such changes happen one after another.
SELECT * FROM finance.books WHERE id = @id FOR NO KEY UPDATE;

-- name: UpdateBook :execrows
UPDATE finance.books SET payment_details = @payment_details, due_days = @due_days, own_entry_limit_minor = @own_entry_limit_minor,
    late_fee_kind = @late_fee_kind, late_fee_value = @late_fee_value, late_fee_grace_days = @late_fee_grace_days,
    late_fee_basis = @late_fee_basis, version = version + 1
WHERE id = @id AND version = @version;

-- name: TakeNumbers :one
-- Returns the last of the numbers it takes.
INSERT INTO finance.counters (book_id, kind, tenant_id, society_id, last)
VALUES (@book_id, @kind, @tenant_id, @society_id, @how_many)
ON CONFLICT (book_id, kind) DO UPDATE SET last = counters.last + EXCLUDED.last
RETURNING last;

-- name: CreateFiscalYear :one
INSERT INTO finance.fiscal_years (tenant_id, society_id, book_id, name, starts_on, ends_on)
VALUES (@tenant_id, @society_id, @book_id, @name, @starts_on, @ends_on) RETURNING id;

-- name: CreatePeriods :exec
-- The twelve months of a financial year.
INSERT INTO finance.periods (tenant_id, society_id, book_id, fiscal_year_id, starts_on, ends_on)
SELECT y.tenant_id, y.society_id, y.book_id, y.id, m::date, (m + interval '1 month' - interval '1 day')::date
FROM finance.fiscal_years y, generate_series(y.starts_on::timestamp, y.ends_on::timestamp, interval '1 month') m
WHERE y.id = @fiscal_year_id;

-- name: ListFiscalYears :many
SELECT * FROM finance.fiscal_years WHERE book_id = @book_id ORDER BY starts_on DESC;

-- name: ListPeriods :many
SELECT p.*, u.display_name AS closed_by_name FROM finance.periods p LEFT JOIN identity.users u ON u.id = p.closed_by
WHERE p.book_id = @book_id ORDER BY p.starts_on;

-- name: GetPeriod :one
SELECT * FROM finance.periods WHERE id = @id;

-- name: ClosePeriod :execrows
UPDATE finance.periods SET status = 'closed', closed_by = @closed_by, closed_at = now() WHERE id = @id AND status = 'open';

-- name: ReopenPeriod :execrows
UPDATE finance.periods SET status = 'open', closed_by = NULL, closed_at = NULL WHERE id = @id AND status = 'closed';

-- name: PeriodNeighbours :one
-- What keeps a month from being closed or opened again.
SELECT EXISTS (SELECT 1 FROM finance.periods e WHERE e.book_id = p.book_id AND e.starts_on < p.starts_on AND e.status = 'open') AS earlier_open,
    EXISTS (SELECT 1 FROM finance.periods l WHERE l.book_id = p.book_id AND l.starts_on > p.starts_on AND l.status = 'closed') AS later_closed,
    (SELECT count(*) FROM finance.journals j WHERE j.book_id = p.book_id AND j.status = 'draft'
        AND j.posted_on BETWEEN p.starts_on AND p.ends_on) AS drafts,
    (SELECT count(*) FROM finance.expenses e WHERE e.book_id = p.book_id AND e.status = 'waiting'
        AND e.paid_on BETWEEN p.starts_on AND p.ends_on) AS waiting_expenses
FROM finance.periods p WHERE p.id = @id;

-- name: CreateAccount :one
INSERT INTO finance.accounts (tenant_id, society_id, book_id, code, name, type, purpose)
VALUES (@tenant_id, @society_id, @book_id, @code, @name, @type, @purpose) RETURNING *;

-- name: ListAccounts :many
SELECT a.*, COALESCE(l.balance, 0)::bigint AS balance_minor
FROM finance.accounts a LEFT JOIN (
    SELECT g.account_id, sum(g.change_minor) AS balance FROM finance.ledger g WHERE g.book_id = @book_id GROUP BY g.account_id) l ON l.account_id = a.id
WHERE a.book_id = @book_id ORDER BY a.code;

-- name: GetAccount :one
SELECT * FROM finance.accounts WHERE id = @id;

-- name: AccountFor :one
SELECT id FROM finance.accounts WHERE book_id = @book_id AND purpose = @purpose;

-- name: AddAccountFor :one
-- The account that the application needs for a purpose, in a book that came without it. The caller holds the book.
INSERT INTO finance.accounts (tenant_id, society_id, book_id, code, name, type, purpose)
SELECT b.tenant_id, b.society_id, b.id, (SELECT min(n)::text FROM generate_series(@from_code::int, @from_code::int + 399) n
        WHERE NOT EXISTS (SELECT 1 FROM finance.accounts a WHERE a.book_id = b.id AND a.code = n::text)),
    CASE WHEN EXISTS (SELECT 1 FROM finance.accounts a WHERE a.book_id = b.id AND lower(a.name) = lower(@name::text))
        THEN @name::text || ' (made by itself)' ELSE @name::text END, @type, @purpose
FROM finance.books b WHERE b.id = @book_id
RETURNING id;

-- name: UpdateAccount :execrows
UPDATE finance.accounts SET name = @name, status = @status, version = version + 1 WHERE id = @id AND version = @version;

-- name: AccountBalance :one
SELECT COALESCE(sum(change_minor), 0)::bigint FROM finance.ledger WHERE account_id = @account_id;

-- name: AccountInUse :one
-- Whether something would go on posting to the account.
SELECT (EXISTS (SELECT 1 FROM finance.charges c WHERE c.account_id = @account_id AND (c.last_month IS NULL OR c.last_month >= @today::date))
    OR EXISTS (SELECT 1 FROM finance.taxes t WHERE t.account_id = @account_id AND t.status = 'active')
    OR EXISTS (SELECT 1 FROM finance.payer_dues d JOIN finance.payers p ON p.id = d.payer_id AND p.status = 'active'
        WHERE d.account_id = @account_id AND (d.last_month IS NULL OR d.last_month >= @today::date))
    OR EXISTS (SELECT 1 FROM amenity.accounts_in_use x WHERE x.account_id = @account_id))::boolean;

-- name: NextAccountCode :one
-- The next free code for a new bank account or cash box.
SELECT COALESCE(max(a.code::integer), 1000)::integer + 1 FROM finance.accounts a
WHERE a.book_id = @book_id AND a.code ~ '^10[0-9][0-9]$';

-- name: CreateMoneyAccount :one
INSERT INTO finance.money_accounts (tenant_id, society_id, book_id, account_id, kind, bank_name, ending)
VALUES (@tenant_id, @society_id, @book_id, @account_id, @kind, @bank_name, @ending) RETURNING id;

-- name: ListMoneyAccounts :many
SELECT sqlc.embed(m), a.name, a.code, a.status,
    (SELECT COALESCE(sum(l.change_minor), 0) FROM finance.ledger l WHERE l.account_id = a.id)::bigint AS balance_minor,
    (SELECT max(r.ends_on) FROM finance.reconciliations r WHERE r.money_account_id = m.id AND r.status = 'finished')::date AS compared_until,
    o.id AS open_reconciliation_id
FROM finance.money_accounts m JOIN finance.accounts a ON a.id = m.account_id
LEFT JOIN finance.reconciliations o ON o.money_account_id = m.id AND o.status = 'open'
WHERE m.book_id = @book_id ORDER BY a.status, a.code;

-- name: GetMoneyAccount :one
SELECT sqlc.embed(m), a.name, a.status, a.code FROM finance.money_accounts m JOIN finance.accounts a ON a.id = m.account_id WHERE m.id = @id;

-- name: UpdateMoneyAccount :execrows
UPDATE finance.money_accounts SET bank_name = @bank_name, ending = @ending, version = version + 1 WHERE id = @id AND version = @version;

-- name: SetMoneyAccountName :exec
UPDATE finance.accounts SET name = @name, status = @status, version = version + 1 WHERE id = @id;

-- name: CreateJournal :one
INSERT INTO finance.journals (tenant_id, society_id, book_id, posted_on, source_type, source_id, narration, reverses_id, created_by)
VALUES (@tenant_id, @society_id, @book_id, @posted_on, @source_type, @source_id, @narration, @reverses_id, @created_by) RETURNING id;

-- name: AddJournalLines :exec
INSERT INTO finance.journal_lines (tenant_id, society_id, book_id, journal_id, position, account_id, debit_minor, credit_minor, unit_id, note)
SELECT j.tenant_id, j.society_id, j.book_id, j.id, l.position, l.account_id, COALESCE(l.debit_minor, 0), COALESCE(l.credit_minor, 0), l.unit_id, l.note
FROM finance.journals j, jsonb_to_recordset(@lines::jsonb)
    AS l (position integer, account_id uuid, debit_minor bigint, credit_minor bigint, unit_id uuid, note text)
WHERE j.id = @journal_id;

-- name: AddReversedLines :exec
INSERT INTO finance.journal_lines (tenant_id, society_id, book_id, journal_id, position, account_id, debit_minor, credit_minor, unit_id, note)
SELECT l.tenant_id, l.society_id, l.book_id, @journal_id, l.position, l.account_id, l.credit_minor, l.debit_minor, l.unit_id, l.note
FROM finance.journal_lines l WHERE l.journal_id = @reverses_id;

-- name: PostJournal :execrows
UPDATE finance.journals SET status = 'posted', number = @number, posted_by = @posted_by, posted_at = now()
WHERE id = @id AND status = 'draft' AND version = @version;

-- name: UpdateJournal :execrows
UPDATE finance.journals SET posted_on = @posted_on, narration = @narration, version = version + 1
WHERE id = @id AND status = 'draft' AND version = @version;

-- name: ClearJournalLines :exec
DELETE FROM finance.journal_lines WHERE journal_id = @journal_id;

-- name: DiscardJournal :execrows
UPDATE finance.journals SET status = 'discarded' WHERE id = @id AND status = 'draft';

-- name: GetJournal :one
SELECT sqlc.embed(j), c.display_name AS created_by_name, p.display_name AS posted_by_name,
    r.id AS reversed_by_id, r.number AS reversed_by_number, o.number AS reverses_number
FROM finance.journals j
JOIN identity.users c ON c.id = j.created_by
LEFT JOIN identity.users p ON p.id = j.posted_by
LEFT JOIN finance.journals r ON r.reverses_id = j.id
LEFT JOIN finance.journals o ON o.id = j.reverses_id
WHERE j.id = @id;

-- name: JournalOfSource :one
SELECT id FROM finance.journals WHERE source_type = @source_type AND source_id = @source_id AND status = 'posted';

-- name: ListJournalLines :many
SELECT l.*, a.code AS account_code, a.name AS account_name, u.code AS unit_code
FROM finance.journal_lines l JOIN finance.accounts a ON a.id = l.account_id LEFT JOIN property.units u ON u.id = l.unit_id
WHERE l.journal_id = @journal_id ORDER BY l.position;

-- name: ListJournals :many
SELECT j.id, j.number, j.posted_on, j.narration, j.status, j.source_type, j.source_id, j.created_at, j.reverses_id,
    (SELECT COALESCE(sum(l.debit_minor), 0) FROM finance.journal_lines l WHERE l.journal_id = j.id)::bigint AS total_minor
FROM finance.journals j
WHERE j.book_id = @book_id AND j.status <> 'discarded' AND (j.created_at, j.id) < (@before_at, @before_id::uuid)
    AND (@status::text = '' OR j.status = @status)
    AND (@manual_only::boolean = false OR j.source_type = 'manual')
ORDER BY j.created_at DESC, j.id DESC LIMIT @row_limit;

-- name: AccountTotals :many
-- What every account held before a period, and what moved in it.
SELECT a.id, a.code, a.name, a.type, COALESCE(l.before, 0)::bigint AS before_minor,
    COALESCE(l.debit, 0)::bigint AS debit_minor, COALESCE(l.credit, 0)::bigint AS credit_minor
FROM finance.accounts a LEFT JOIN (
    SELECT g.account_id, sum(g.change_minor) FILTER (WHERE g.posted_on < @from_day::date) AS before,
        sum(g.debit_minor) FILTER (WHERE g.posted_on >= @from_day::date) AS debit,
        sum(g.credit_minor) FILTER (WHERE g.posted_on >= @from_day::date) AS credit
    FROM finance.ledger g WHERE g.book_id = @book_id AND g.posted_on <= @until_day::date
    GROUP BY g.account_id) l ON l.account_id = a.id
WHERE a.book_id = @book_id ORDER BY a.code;

-- name: AccountLedger :many
SELECT l.journal_id, l.number::integer AS number, l.posted_on, l.narration, l.note, l.debit_minor, l.credit_minor, u.code AS unit_code
FROM finance.ledger l LEFT JOIN property.units u ON u.id = l.unit_id
WHERE l.account_id = @account_id AND l.posted_on BETWEEN @from_day::date AND @until_day::date
ORDER BY l.posted_on, l.number, l.position LIMIT @row_limit;

-- name: BalanceBefore :one
SELECT COALESCE(sum(change_minor), 0)::bigint FROM finance.ledger WHERE account_id = @account_id AND posted_on < @day::date;

-- name: ExportLedger :many
SELECT l.posted_on, l.number::integer AS number, a.code AS account_code, a.name AS account_name, l.debit_minor, l.credit_minor,
    u.code AS unit_code, l.narration, l.note, l.source_type
FROM finance.ledger l JOIN finance.accounts a ON a.id = l.account_id LEFT JOIN property.units u ON u.id = l.unit_id
WHERE l.book_id = @book_id AND l.posted_on BETWEEN @from_day::date AND @until_day::date
ORDER BY l.posted_on, l.number, l.position;

-- name: CreateReconciliation :one
INSERT INTO finance.reconciliations (tenant_id, society_id, book_id, money_account_id, ends_on, closing_minor, created_by)
VALUES (@tenant_id, @society_id, @book_id, @money_account_id, @ends_on, @closing_minor, @created_by) RETURNING id;

-- name: ListReconciliations :many
SELECT r.*, u.display_name AS finished_by_name FROM finance.reconciliations r LEFT JOIN identity.users u ON u.id = r.finished_by
WHERE r.money_account_id = @money_account_id AND r.status <> 'discarded' ORDER BY r.ends_on DESC, r.created_at DESC;

-- name: GetReconciliation :one
SELECT r.*, a.id AS account_id, a.name AS account_name, u.display_name AS finished_by_name
FROM finance.reconciliations r
JOIN finance.money_accounts m ON m.id = r.money_account_id
JOIN finance.accounts a ON a.id = m.account_id
LEFT JOIN identity.users u ON u.id = r.finished_by
WHERE r.id = @id;

-- name: LastReconciledOn :one
SELECT max(ends_on)::date FROM finance.reconciliations WHERE money_account_id = @money_account_id AND status = 'finished';

-- name: ReconciledBefore :one
-- What earlier comparisons found, which is where this statement starts.
SELECT COALESCE(sum(l.debit_minor - l.credit_minor), 0)::bigint
FROM finance.reconciled_lines x
JOIN finance.reconciliations r ON r.id = x.reconciliation_id
JOIN finance.journal_lines l ON l.id = x.journal_line_id
WHERE r.money_account_id = @money_account_id AND r.status = 'finished' AND r.ends_on < @ends_on::date;

-- name: ListReconciliationLines :many
-- The lines this comparison found, and those that no comparison had found by its day.
SELECT l.id, l.journal_id, l.number::integer AS number, l.posted_on, l.narration, l.change_minor, (x.journal_line_id IS NOT NULL)::boolean AS found
FROM finance.ledger l
LEFT JOIN finance.reconciled_lines x ON x.journal_line_id = l.id AND x.reconciliation_id = @reconciliation_id
WHERE l.account_id = @account_id AND l.posted_on <= @ends_on::date
    AND (x.journal_line_id IS NOT NULL OR NOT EXISTS (SELECT 1 FROM finance.reconciled_lines o
        JOIN finance.reconciliations r ON r.id = o.reconciliation_id
        WHERE o.journal_line_id = l.id AND r.ends_on < @ends_on::date))
ORDER BY l.posted_on, l.number, l.position;

-- name: AddReconciledLines :execrows
INSERT INTO finance.reconciled_lines (journal_line_id, reconciliation_id, tenant_id, society_id, book_id)
SELECT l.id, @reconciliation_id, l.tenant_id, l.society_id, l.book_id FROM finance.ledger l
WHERE l.id = ANY(@line_ids::uuid[]) AND l.account_id = @account_id AND l.posted_on <= @ends_on::date
ON CONFLICT (journal_line_id) DO NOTHING;

-- name: AddBankFoundLines :execrows
-- What lines of the bank were matched with is on the statement, so nobody has to tick it again.
INSERT INTO finance.reconciled_lines (journal_line_id, reconciliation_id, tenant_id, society_id, book_id)
SELECT g.id, @reconciliation_id, g.tenant_id, g.society_id, g.book_id FROM finance.bank_lines b
JOIN finance.bank_line_entries e ON e.bank_line_id = b.id JOIN finance.ledger g ON g.id = e.journal_line_id
WHERE b.money_account_id = @money_account_id AND b.status = 'matched' AND b.happened_on <= @ends_on::date AND g.posted_on <= @ends_on::date
ON CONFLICT (journal_line_id) DO NOTHING;

-- name: RemoveReconciledLines :exec
DELETE FROM finance.reconciled_lines WHERE reconciliation_id = @reconciliation_id
    AND (@everything::boolean OR journal_line_id = ANY(@line_ids::uuid[]));

-- name: ReconciledSum :one
SELECT COALESCE(sum(l.debit_minor - l.credit_minor), 0)::bigint FROM finance.reconciled_lines x
JOIN finance.journal_lines l ON l.id = x.journal_line_id WHERE x.reconciliation_id = @reconciliation_id;

-- name: FinishReconciliation :execrows
UPDATE finance.reconciliations SET status = 'finished', finished_by = @finished_by, finished_at = now() WHERE id = @id AND status = 'open';

-- name: DiscardReconciliation :execrows
UPDATE finance.reconciliations SET status = 'discarded' WHERE id = @id AND status = 'open';

-- name: GetLegalEntity :one
SELECT * FROM finance.legal_entities WHERE id = @id;

-- name: ListBudget :many
-- Every expense account with what may be spent, what was, and what orders have promised already.
SELECT a.id AS account_id, a.code, a.name, b.amount_minor AS budget_minor,
    (SELECT COALESCE(sum(l.debit_minor - l.credit_minor), 0) FROM finance.ledger l
        WHERE l.account_id = a.id AND l.posted_on BETWEEN y.starts_on AND y.ends_on)::bigint AS spent_minor,
    CASE WHEN now()::date BETWEEN y.starts_on AND y.ends_on
        THEN (SELECT COALESCE(sum(c.open_minor), 0) FROM procurement.commitments c WHERE c.account_id = a.id) ELSE 0 END::bigint AS promised_minor
FROM finance.accounts a
JOIN finance.fiscal_years y ON y.id = @fiscal_year_id AND y.book_id = a.book_id
LEFT JOIN finance.budgets b ON b.account_id = a.id AND b.fiscal_year_id = y.id
WHERE a.type = 'expense' AND (a.status = 'active' OR b.id IS NOT NULL)
ORDER BY a.code;

-- name: SetBudget :exec
INSERT INTO finance.budgets (tenant_id, society_id, book_id, fiscal_year_id, account_id, amount_minor, updated_by)
VALUES (@tenant_id, @society_id, @book_id, @fiscal_year_id, @account_id, @amount_minor, @updated_by)
ON CONFLICT (fiscal_year_id, account_id) DO UPDATE SET amount_minor = EXCLUDED.amount_minor, updated_by = EXCLUDED.updated_by, updated_at = now();

-- name: ClearBudget :exec
DELETE FROM finance.budgets WHERE fiscal_year_id = @fiscal_year_id AND account_id = @account_id;

-- name: ListBudgetMonths :many
-- The months that somebody set by hand.
SELECT account_id, month, amount_minor FROM finance.budget_months WHERE fiscal_year_id = @fiscal_year_id;

-- name: SetBudgetMonth :exec
INSERT INTO finance.budget_months (fiscal_year_id, account_id, month, tenant_id, society_id, book_id, amount_minor)
VALUES (@fiscal_year_id, @account_id, @month, @tenant_id, @society_id, @book_id, @amount_minor);

-- name: ClearBudgetMonths :exec
DELETE FROM finance.budget_months WHERE fiscal_year_id = @fiscal_year_id AND account_id = @account_id;

-- name: ListSpentByMonth :many
-- What was spent on each expense account in each month of a year.
SELECT l.account_id, date_trunc('month', l.posted_on)::date AS month, sum(l.debit_minor - l.credit_minor)::bigint AS spent_minor
FROM finance.ledger l JOIN finance.accounts a ON a.id = l.account_id AND a.type = 'expense'
JOIN finance.fiscal_years y ON y.id = @fiscal_year_id AND y.book_id = l.book_id AND l.posted_on BETWEEN y.starts_on AND y.ends_on
GROUP BY 1, 2;

-- name: ExportEntries :many
-- Every posted entry of some days with its lines, for another program.
SELECT j.id, j.number::integer AS number, j.posted_on, j.source_type, j.narration, a.code AS account_code, a.name AS account_name, a.type AS account_type, a.purpose,
    m.kind AS money_kind, l.debit_minor, l.credit_minor
FROM finance.journals j JOIN finance.journal_lines l ON l.journal_id = j.id JOIN finance.accounts a ON a.id = l.account_id
LEFT JOIN finance.money_accounts m ON m.account_id = a.id
WHERE j.book_id = @book_id AND j.status = 'posted' AND j.posted_on BETWEEN @from_day AND @until_day
ORDER BY j.number, l.position;

-- name: PeriodStatusOn :one
SELECT status FROM finance.periods WHERE book_id = @book_id AND @day::date BETWEEN starts_on AND ends_on;

-- name: StandingEntries :many
-- Entries that the application proposed about something and that count: waiting, or posted and not undone.
SELECT j.id, j.source_type, j.number, j.posted_on, j.status FROM finance.journals j
WHERE j.source_id = @source_id::uuid AND j.source_type = ANY (@kinds::text[]) AND j.status <> 'discarded'
    AND NOT EXISTS (SELECT 1 FROM finance.journals r WHERE r.reverses_id = j.id AND r.status = 'posted')
ORDER BY j.created_at;
