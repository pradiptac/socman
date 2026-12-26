-- name: ListTaxes :many
SELECT t.*, a.name AS account_name FROM finance.taxes t JOIN finance.accounts a ON a.id = t.account_id
WHERE t.book_id = @book_id ORDER BY t.status, lower(t.name);

-- name: GetTax :one
SELECT * FROM finance.taxes WHERE id = @id;

-- name: CreateTax :one
INSERT INTO finance.taxes (tenant_id, society_id, book_id, name, rate_basis_points, account_id, basis)
VALUES (@tenant_id, @society_id, @book_id, @name, @rate_basis_points, @account_id, @basis) RETURNING id;

-- name: UpdateTax :execrows
UPDATE finance.taxes SET name = @name, rate_basis_points = @rate_basis_points, account_id = @account_id, basis = @basis,
    status = @status, version = version + 1
WHERE id = @id AND version = @version;

-- name: ListCharges :many
SELECT sqlc.embed(c), a.name AS account_name,
    ARRAY(SELECT x.tax_id FROM finance.charge_taxes x WHERE x.charge_id = c.id)::uuid[] AS tax_ids,
    COALESCE((SELECT jsonb_agg(jsonb_build_object('unit_id', x.unit_id, 'unit_code', u.code, 'amount_minor', x.amount_minor) ORDER BY u.code)
        FROM finance.charge_units x JOIN property.units u ON u.id = x.unit_id WHERE x.charge_id = c.id), '[]')::jsonb AS units
FROM finance.charges c JOIN finance.accounts a ON a.id = c.account_id
WHERE c.book_id = @book_id ORDER BY c.last_month DESC NULLS FIRST, lower(c.name), c.first_month DESC;

-- name: GetCharge :one
SELECT * FROM finance.charges WHERE id = @id;

-- name: CreateCharge :one
INSERT INTO finance.charges (tenant_id, society_id, book_id, name, account_id, method, amount_minor, unit_types, first_month, last_month)
VALUES (@tenant_id, @society_id, @book_id, @name, @account_id, @method, @amount_minor, @unit_types, @first_month, @last_month) RETURNING id;

-- name: UpdateCharge :execrows
UPDATE finance.charges SET name = @name, account_id = @account_id, method = @method, amount_minor = @amount_minor,
    unit_types = @unit_types, last_month = @last_month, version = version + 1
WHERE id = @id AND version = @version;

-- name: EndCharge :execrows
UPDATE finance.charges SET last_month = @last_month, version = version + 1 WHERE id = @id AND version = @version;

-- name: ChargeBilledUntil :one
-- The last month that bills were prepared for with this charge.
SELECT max(r.month)::date FROM finance.invoice_lines l
JOIN finance.invoices i ON i.id = l.invoice_id JOIN finance.billing_runs r ON r.id = i.run_id
WHERE l.charge_id = @charge_id AND r.status <> 'discarded';

-- name: ClearChargeUnits :exec
DELETE FROM finance.charge_units WHERE charge_id = @charge_id;

-- name: AddChargeUnits :execrows
INSERT INTO finance.charge_units (charge_id, unit_id, tenant_id, society_id, book_id, amount_minor)
SELECT c.id, u.id, c.tenant_id, c.society_id, c.book_id, x.amount_minor
FROM finance.charges c, jsonb_to_recordset(@units::jsonb) AS x (unit_id uuid, amount_minor bigint), property.units u
WHERE c.id = @charge_id AND u.id = x.unit_id AND u.society_id = c.society_id;

-- name: ClearChargeTaxes :exec
DELETE FROM finance.charge_taxes WHERE charge_id = @charge_id;

-- name: AddChargeTaxes :execrows
INSERT INTO finance.charge_taxes (charge_id, tax_id, tenant_id, book_id)
SELECT c.id, t.id, c.tenant_id, c.book_id FROM finance.charges c JOIN finance.taxes t ON t.book_id = c.book_id
WHERE c.id = @charge_id AND t.id = ANY(@tax_ids::uuid[]) AND t.status = 'active';

-- name: ListUnitsToBill :many
-- The units in use, with who owns them on a day.
SELECT u.id, u.code, u.unit_type, u.area_sq_m, main.id AS resident_id, COALESCE(o.names, '')::text AS names
FROM property.units u
LEFT JOIN LATERAL (
    SELECT (array_agg(w.resident_id ORDER BY w.share_basis_points DESC NULLS LAST, w.valid_from, w.id))[1]::uuid AS resident_id,
        string_agg(r.display_name, ', ' ORDER BY w.share_basis_points DESC NULLS LAST, w.valid_from, w.id) AS names
    FROM property.ownerships w JOIN resident.residents r ON r.id = w.resident_id
    WHERE w.unit_id = u.id AND w.verification_status = 'verified'
        AND w.valid_from <= @day::date AND (w.valid_until IS NULL OR w.valid_until > @day::date)) o ON true
LEFT JOIN resident.residents main ON main.id = o.resident_id
WHERE u.society_id = @society_id AND u.status = 'active' ORDER BY u.code;

-- name: ListOverdueByUnit :many
-- What each unit owes that was due before a day, without late fees.
SELECT i.unit_id, sum(i.total_minor - i.late_fee_minor - i.paid_minor)::bigint AS overdue_minor
FROM finance.invoices i
WHERE i.book_id = @book_id AND i.status = 'published' AND i.due_on < @before::date AND i.paid_minor < i.total_minor - i.late_fee_minor
GROUP BY i.unit_id;

-- name: CreateBillingRun :one
INSERT INTO finance.billing_runs (tenant_id, society_id, book_id, month, title, issue_on, due_on, created_by)
VALUES (@tenant_id, @society_id, @book_id, @month, @title, @issue_on, @due_on, @created_by) RETURNING *;

-- name: SetBillingProblems :exec
UPDATE finance.billing_runs SET problems = @problems WHERE id = @id;

-- name: MoveBillingRun :execrows
UPDATE finance.billing_runs SET status = @to_status,
    published_by = CASE WHEN @to_status = 'published' THEN sqlc.narg('published_by')::uuid END,
    published_at = CASE WHEN @to_status = 'published' THEN now() END
WHERE id = @id AND status = ANY(@from_statuses::text[]);

-- name: GetBillingRun :one
SELECT sqlc.embed(r), c.display_name AS created_by_name, t.bills, t.total_minor, t.paid_minor
FROM finance.billing_runs r JOIN identity.users c ON c.id = r.created_by,
    LATERAL (SELECT count(*) AS bills, COALESCE(sum(i.total_minor), 0)::bigint AS total_minor, COALESCE(sum(i.paid_minor), 0)::bigint AS paid_minor
        FROM finance.invoices i WHERE i.run_id = r.id AND i.status <> 'cancelled') t
WHERE r.id = @id;

-- name: ListBillingRuns :many
SELECT r.id, r.month, r.title, r.issue_on, r.due_on, r.status, r.created_at, t.bills, t.total_minor, t.paid_minor
FROM finance.billing_runs r,
    LATERAL (SELECT count(*) AS bills, COALESCE(sum(i.total_minor), 0)::bigint AS total_minor, COALESCE(sum(i.paid_minor), 0)::bigint AS paid_minor
        FROM finance.invoices i WHERE i.run_id = r.id AND i.status <> 'cancelled') t
WHERE r.book_id = @book_id AND r.status <> 'discarded' AND (r.created_at, r.id) < (@before_at, @before_id::uuid)
ORDER BY r.created_at DESC, r.id DESC LIMIT @row_limit;

-- name: DeleteRunLines :exec
DELETE FROM finance.invoice_lines l USING finance.invoices i WHERE i.id = l.invoice_id AND i.run_id = @run_id;

-- name: DeleteRunInvoices :exec
DELETE FROM finance.invoices WHERE run_id = @run_id;

-- name: CreateInvoice :one
INSERT INTO finance.invoices (tenant_id, society_id, book_id, run_id, unit_id, resident_id, bill_to, issue_on, due_on, total_minor, late_fee_minor)
SELECT r.tenant_id, r.society_id, r.book_id, r.id, @unit_id, sqlc.narg('resident_id'), sqlc.narg('bill_to'), r.issue_on, r.due_on, @total_minor, @late_fee_minor
FROM finance.billing_runs r WHERE r.id = @run_id
RETURNING id;

-- name: AddInvoiceLines :exec
INSERT INTO finance.invoice_lines (tenant_id, society_id, book_id, invoice_id, position, kind, charge_id, account_id, description, amount_minor)
SELECT i.tenant_id, i.society_id, i.book_id, i.id, l.position, l.kind, l.charge_id, l.account_id, l.description, l.amount_minor
FROM finance.invoices i, jsonb_to_recordset(@lines::jsonb)
    AS l (position integer, kind text, charge_id uuid, account_id uuid, description text, amount_minor bigint)
WHERE i.id = @invoice_id;

-- name: ListInvoicesOfRun :many
SELECT i.*, u.code AS unit_code FROM finance.invoices i JOIN property.units u ON u.id = i.unit_id
WHERE i.run_id = @run_id AND u.code > @after_code::text ORDER BY u.code LIMIT @row_limit;

-- name: ListInvoicesToPublish :many
SELECT i.*, u.code AS unit_code FROM finance.invoices i JOIN property.units u ON u.id = i.unit_id
WHERE i.run_id = @run_id AND i.status = 'draft' ORDER BY u.code;

-- name: PublishInvoice :exec
UPDATE finance.invoices SET status = 'published', number = @number WHERE id = @id AND status = 'draft';

-- name: CancelInvoice :execrows
UPDATE finance.invoices SET status = 'cancelled' WHERE id = @id AND status = 'published';

-- name: ListInvoiceLines :many
SELECT * FROM finance.invoice_lines WHERE invoice_id = @invoice_id ORDER BY position;

-- name: ListInvoiceLinesOfRun :many
SELECT l.invoice_id, l.account_id, sum(l.amount_minor)::bigint AS amount_minor
FROM finance.invoice_lines l JOIN finance.invoices i ON i.id = l.invoice_id
WHERE i.run_id = @run_id GROUP BY l.invoice_id, l.account_id, i.id ORDER BY l.invoice_id, min(l.position);

-- name: GetInvoice :one
SELECT sqlc.embed(i), u.code AS unit_code, r.title AS run_title, r.month,
    ARRAY(SELECT x.user_id FROM finance.invoice_readers x WHERE x.invoice_id = i.id)::uuid[] AS readers
FROM finance.invoices i JOIN property.units u ON u.id = i.unit_id JOIN finance.billing_runs r ON r.id = i.run_id
WHERE i.id = @id;

-- name: ListInvoices :many
-- With only_for, just the bills that this login may read as their own.
SELECT i.*, u.code AS unit_code, r.title AS run_title
FROM finance.invoices i JOIN property.units u ON u.id = i.unit_id JOIN finance.billing_runs r ON r.id = i.run_id
WHERE i.book_id = @book_id AND i.status <> 'draft' AND (i.created_at, i.id) < (@before_at, @before_id::uuid)
    AND (sqlc.narg('unit_id')::uuid IS NULL OR i.unit_id = sqlc.narg('unit_id')::uuid)
    AND (@state::text = '' OR CASE @state::text
        WHEN 'open' THEN i.status = 'published' AND i.paid_minor < i.total_minor
        WHEN 'overdue' THEN i.status = 'published' AND i.paid_minor < i.total_minor AND i.due_on < @today::date
        WHEN 'paid' THEN i.status = 'published' AND i.paid_minor = i.total_minor
        ELSE i.status = 'cancelled' END)
    AND (@search::text = '' OR strpos(lower(u.code), lower(@search::text)) > 0 OR i.number::text = @search::text
        OR strpos(lower(COALESCE(i.bill_to, '')), lower(@search::text)) > 0)
    AND (sqlc.narg('only_for')::uuid IS NULL OR i.unit_id = ANY(ARRAY(SELECT o.unit_id FROM property.unit_owners o WHERE o.user_id = sqlc.narg('only_for')::uuid)))
    AND (sqlc.narg('only_for')::uuid IS NULL OR EXISTS (
        SELECT 1 FROM finance.invoice_readers x WHERE x.invoice_id = i.id AND x.user_id = sqlc.narg('only_for')::uuid))
ORDER BY i.created_at DESC, i.id DESC LIMIT @row_limit;

-- name: ListOpenInvoices :many
-- What a unit still owes, oldest first.
SELECT * FROM finance.invoices WHERE book_id = @book_id AND unit_id = @unit_id AND status = 'published' AND paid_minor < total_minor
ORDER BY issue_on, number;

-- name: ListUsablePayments :many
-- Payments with something left over, oldest first. One whose refund is being decided is left alone.
SELECT p.* FROM finance.payments p
WHERE p.book_id = @book_id AND p.unit_id = @unit_id AND p.status = 'received' AND p.allocated_minor + p.refunded_minor < p.amount_minor
    AND NOT EXISTS (SELECT 1 FROM finance.corrections c WHERE c.payment_id = p.id AND c.status = 'pending')
ORDER BY p.received_on, p.number;

-- name: CreatePayment :one
INSERT INTO finance.payments (tenant_id, society_id, book_id, number, unit_id, payer, money_account_id, method, reference,
    received_on, amount_minor, note, created_by)
VALUES (@tenant_id, @society_id, @book_id, @number, @unit_id, @payer, @money_account_id, @method, @reference,
    @received_on, @amount_minor, @note, @created_by) RETURNING *;

-- name: RefundPayment :exec
UPDATE finance.payments SET refunded_minor = refunded_minor + @amount_minor WHERE id = @id;

-- name: ReversePayment :execrows
UPDATE finance.payments SET status = 'reversed' WHERE id = @id AND status = 'received';

-- name: AddAllocation :exec
INSERT INTO finance.allocations (tenant_id, society_id, book_id, payment_id, invoice_id, journal_id, amount_minor)
VALUES (@tenant_id, @society_id, @book_id, @payment_id, @invoice_id, @journal_id, @amount_minor);

-- name: ListAllocations :many
-- What payments pay of bills now. What was taken back is not in it.
SELECT a.payment_id, a.invoice_id, sum(a.amount_minor)::bigint AS amount_minor, p.number AS payment_number, p.received_on,
    i.number::integer AS invoice_number, r.title AS run_title, p.method
FROM finance.allocations a
JOIN finance.payments p ON p.id = a.payment_id JOIN finance.invoices i ON i.id = a.invoice_id JOIN finance.billing_runs r ON r.id = i.run_id
WHERE (sqlc.narg('payment_id')::uuid IS NULL OR a.payment_id = sqlc.narg('payment_id')::uuid)
    AND (sqlc.narg('invoice_id')::uuid IS NULL OR a.invoice_id = sqlc.narg('invoice_id')::uuid)
    AND num_nonnulls(sqlc.narg('payment_id')::uuid, sqlc.narg('invoice_id')::uuid) = 1
GROUP BY a.payment_id, a.invoice_id, p.id, i.id, r.id HAVING sum(a.amount_minor) <> 0
ORDER BY p.received_on, p.number, i.number;

-- name: GetPayment :one
SELECT sqlc.embed(p), u.code AS unit_code, a.name AS money_account_name, c.display_name AS created_by_name,
    ARRAY(SELECT x.user_id FROM finance.payment_readers x WHERE x.payment_id = p.id)::uuid[] AS readers
FROM finance.payments p JOIN property.units u ON u.id = p.unit_id
JOIN finance.money_accounts m ON m.id = p.money_account_id JOIN finance.accounts a ON a.id = m.account_id
JOIN identity.users c ON c.id = p.created_by
WHERE p.id = @id;

-- name: ListPayments :many
SELECT p.*, u.code AS unit_code FROM finance.payments p JOIN property.units u ON u.id = p.unit_id
WHERE p.book_id = @book_id AND (p.created_at, p.id) < (@before_at, @before_id::uuid)
    AND (sqlc.narg('unit_id')::uuid IS NULL OR p.unit_id = sqlc.narg('unit_id')::uuid)
    AND (@search::text = '' OR strpos(lower(u.code), lower(@search::text)) > 0 OR p.number::text = @search::text
        OR strpos(lower(p.payer), lower(@search::text)) > 0 OR strpos(lower(COALESCE(p.reference, '')), lower(@search::text)) > 0)
    AND (sqlc.narg('only_for')::uuid IS NULL OR p.unit_id = ANY(ARRAY(SELECT o.unit_id FROM property.unit_owners o WHERE o.user_id = sqlc.narg('only_for')::uuid)))
    AND (sqlc.narg('only_for')::uuid IS NULL OR EXISTS (
        SELECT 1 FROM finance.payment_readers x WHERE x.payment_id = p.id AND x.user_id = sqlc.narg('only_for')::uuid))
ORDER BY p.created_at DESC, p.id DESC LIMIT @row_limit;

-- name: ListUnitBalances :many
-- What units owe and what they have paid ahead. With only_for, just the units this login owns.
SELECT u.id, u.code, i.due_minor, i.overdue_minor, i.oldest_due_on, p.credit_minor
FROM property.units u,
    LATERAL (SELECT COALESCE(sum(i.total_minor - i.paid_minor), 0)::bigint AS due_minor,
            COALESCE(sum(i.total_minor - i.paid_minor) FILTER (WHERE i.due_on < @today::date), 0)::bigint AS overdue_minor,
            min(i.due_on)::date AS oldest_due_on
        FROM finance.invoices i WHERE i.book_id = @book_id AND i.unit_id = u.id AND i.status = 'published' AND i.paid_minor < i.total_minor) i,
    LATERAL (SELECT COALESCE(sum(p.amount_minor - p.allocated_minor - p.refunded_minor), 0)::bigint AS credit_minor
        FROM finance.payments p WHERE p.book_id = @book_id AND p.unit_id = u.id AND p.status = 'received') p
WHERE u.society_id = @society_id
    AND (sqlc.narg('only_for')::uuid IS NULL OR u.id = ANY(ARRAY(SELECT o.unit_id FROM property.unit_owners o WHERE o.user_id = sqlc.narg('only_for')::uuid)))
    AND (sqlc.narg('unit_id')::uuid IS NULL OR u.id = sqlc.narg('unit_id')::uuid)
    AND (sqlc.narg('only_for')::uuid IS NULL AND (i.due_minor > 0 OR p.credit_minor > 0 OR sqlc.narg('unit_id')::uuid IS NOT NULL)
        OR sqlc.narg('only_for')::uuid IS NOT NULL)
ORDER BY u.code;

-- name: ListUnitOwnerLogins :many
SELECT DISTINCT user_id::uuid AS user_id FROM property.unit_owners WHERE unit_id = @unit_id AND user_id IS NOT NULL;

-- name: ListBillReaders :many
-- Whom to tell about the bills of a run: everyone who may read one, or only those that are still unpaid.
SELECT i.id AS invoice_id, x.user_id::uuid AS user_id, u.code AS unit_code
FROM finance.invoices i JOIN finance.invoice_readers x ON x.invoice_id = i.id JOIN property.units u ON u.id = i.unit_id
WHERE i.run_id = @run_id AND i.status = 'published' AND (@unpaid_only::boolean = false OR i.paid_minor < i.total_minor)
ORDER BY u.code, x.user_id;

-- name: CreateExpense :one
INSERT INTO finance.expenses (tenant_id, society_id, book_id, number, paid_on, payee, description, account_id, money_account_id,
    method, reference, amount_minor, created_by)
VALUES (@tenant_id, @society_id, @book_id, @number, @paid_on, @payee, @description, @account_id, @money_account_id,
    @method, @reference, @amount_minor, @created_by) RETURNING *;

-- name: ListExpenses :many
SELECT e.*, a.name AS account_name FROM finance.expenses e JOIN finance.accounts a ON a.id = e.account_id
WHERE e.book_id = @book_id AND (e.created_at, e.id) < (@before_at, @before_id::uuid)
    AND (@search::text = '' OR strpos(lower(e.payee), lower(@search::text)) > 0 OR strpos(lower(e.description), lower(@search::text)) > 0
        OR e.number::text = @search::text)
ORDER BY e.created_at DESC, e.id DESC LIMIT @row_limit;

-- name: GetExpense :one
SELECT sqlc.embed(e), a.name AS account_name, ma.name AS money_account_name, c.display_name AS created_by_name, f.file_name
FROM finance.expenses e JOIN finance.accounts a ON a.id = e.account_id
JOIN finance.money_accounts m ON m.id = e.money_account_id JOIN finance.accounts ma ON ma.id = m.account_id
JOIN identity.users c ON c.id = e.created_by LEFT JOIN documents.files f ON f.id = e.file_id
WHERE e.id = @id;

-- name: SetExpenseFile :exec
UPDATE finance.expenses SET file_id = @file_id WHERE id = @id;

-- name: ReverseExpense :execrows
UPDATE finance.expenses SET status = 'reversed' WHERE id = @id AND status = 'paid';

-- name: CreateCorrection :one
INSERT INTO finance.corrections (tenant_id, society_id, book_id, number, kind, invoice_id, payment_id, expense_id, journal_id,
    amount_minor, money_account_id, method, reference, reason, requested_by)
VALUES (@tenant_id, @society_id, @book_id, @number, @kind, @invoice_id, @payment_id, @expense_id, @journal_id,
    @amount_minor, @money_account_id, @method, @reference, @reason, @requested_by) RETURNING id;

-- name: CloseCorrection :execrows
UPDATE finance.corrections SET status = @status, decided_by = @decided_by, decided_at = now() WHERE id = @id AND status = 'pending';

-- name: GetCorrection :one
SELECT sqlc.embed(c), book.club_id, u.display_name AS requested_by_name, a.name AS money_account_name,
    COALESCE(i.number, p.number, e.number, j.number)::integer AS subject_number, ut.code AS unit_code,
    entry.id AS entry_id, entry.number AS entry_number
FROM finance.corrections c JOIN identity.users u ON u.id = c.requested_by JOIN finance.books book ON book.id = c.book_id
LEFT JOIN finance.journals entry ON entry.source_type = 'correction' AND entry.source_id = c.id
LEFT JOIN finance.invoices i ON i.id = c.invoice_id
LEFT JOIN finance.payments p ON p.id = c.payment_id
LEFT JOIN finance.expenses e ON e.id = c.expense_id
LEFT JOIN finance.journals j ON j.id = c.journal_id
LEFT JOIN property.units ut ON ut.id = COALESCE(i.unit_id, p.unit_id)
LEFT JOIN finance.money_accounts m ON m.id = c.money_account_id LEFT JOIN finance.accounts a ON a.id = m.account_id
WHERE c.id = @id;

-- name: ListCorrections :many
SELECT c.id, c.number, c.kind, c.amount_minor, c.reason, c.status, c.requested_at, u.display_name AS requested_by_name,
    COALESCE(i.number, p.number, e.number, j.number)::integer AS subject_number, ut.code AS unit_code
FROM finance.corrections c JOIN identity.users u ON u.id = c.requested_by
LEFT JOIN finance.invoices i ON i.id = c.invoice_id
LEFT JOIN finance.payments p ON p.id = c.payment_id
LEFT JOIN finance.expenses e ON e.id = c.expense_id
LEFT JOIN finance.journals j ON j.id = c.journal_id
LEFT JOIN property.units ut ON ut.id = COALESCE(i.unit_id, p.unit_id)
WHERE c.book_id = @book_id AND (c.requested_at, c.id) < (@before_at, @before_id::uuid)
ORDER BY c.requested_at DESC, c.id DESC LIMIT @row_limit;

-- name: OpenCorrectionOf :one
SELECT id FROM finance.corrections WHERE COALESCE(invoice_id, payment_id, expense_id, journal_id) = @subject_id AND status = 'pending';
