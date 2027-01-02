-- name: ListTaxes :many
SELECT t.*, a.name AS account_name FROM finance.taxes t JOIN finance.accounts a ON a.id = t.account_id
WHERE t.book_id = @book_id ORDER BY t.status, lower(t.name);

-- name: GetTax :one
SELECT * FROM finance.taxes WHERE id = @id;

-- name: CreateTax :one
INSERT INTO finance.taxes (tenant_id, society_id, book_id, name, rate_basis_points, account_id, basis, kind)
VALUES (@tenant_id, @society_id, @book_id, @name, @rate_basis_points, @account_id, @basis, @kind) RETURNING id;

-- name: UpdateTax :execrows
UPDATE finance.taxes SET name = @name, rate_basis_points = @rate_basis_points, account_id = @account_id, basis = @basis,
    status = @status, version = version + 1
WHERE id = @id AND version = @version;

-- name: ListCharges :many
SELECT sqlc.embed(c), a.name AS account_name, m.name AS meter_name, m.measure AS meter_measure,
    ARRAY(SELECT x.tax_id FROM finance.charge_taxes x WHERE x.charge_id = c.id)::uuid[] AS tax_ids,
    ARRAY(SELECT x.building_id FROM finance.charge_buildings x WHERE x.charge_id = c.id ORDER BY x.building_id)::uuid[] AS building_ids,
    COALESCE((SELECT jsonb_agg(jsonb_build_object('unit_id', x.unit_id, 'unit_code', u.code, 'amount_minor', x.amount_minor) ORDER BY u.code)
        FROM finance.charge_units x JOIN property.units u ON u.id = x.unit_id WHERE x.charge_id = c.id), '[]')::jsonb AS units,
    COALESCE((SELECT jsonb_agg(jsonb_build_object('above_milli', x.above_milli, 'price_minor', x.price_minor) ORDER BY x.above_milli)
        FROM finance.charge_steps x WHERE x.charge_id = c.id), '[]')::jsonb AS steps
FROM finance.charges c JOIN finance.accounts a ON a.id = c.account_id LEFT JOIN finance.meters m ON m.id = c.meter_id
WHERE c.book_id = @book_id ORDER BY c.last_month DESC NULLS FIRST, lower(c.name), c.first_month DESC;

-- name: GetCharge :one
SELECT * FROM finance.charges WHERE id = @id;

-- name: CreateCharge :one
INSERT INTO finance.charges (tenant_id, society_id, book_id, name, account_id, method, amount_minor, unit_types, occupancy, first_month, last_month, meter_id)
VALUES (@tenant_id, @society_id, @book_id, @name, @account_id, @method, @amount_minor, @unit_types, @occupancy, @first_month, @last_month, @meter_id) RETURNING id;

-- name: UpdateCharge :execrows
UPDATE finance.charges SET name = @name, account_id = @account_id, method = @method, amount_minor = @amount_minor,
    unit_types = @unit_types, occupancy = @occupancy, last_month = @last_month, meter_id = @meter_id, version = version + 1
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

-- name: ClearChargeSteps :exec
DELETE FROM finance.charge_steps WHERE charge_id = @charge_id;

-- name: AddChargeSteps :exec
INSERT INTO finance.charge_steps (charge_id, above_milli, tenant_id, society_id, book_id, price_minor)
SELECT c.id, x.above_milli, c.tenant_id, c.society_id, c.book_id, x.price_minor
FROM finance.charges c, jsonb_to_recordset(@steps::jsonb) AS x (above_milli bigint, price_minor bigint) WHERE c.id = @charge_id;

-- name: ClearChargeBuildings :exec
DELETE FROM finance.charge_buildings WHERE charge_id = @charge_id;

-- name: AddChargeBuildings :execrows
INSERT INTO finance.charge_buildings (charge_id, building_id, tenant_id, society_id, book_id)
SELECT c.id, b.id, c.tenant_id, c.society_id, c.book_id FROM finance.charges c JOIN property.buildings b ON b.society_id = c.society_id
WHERE c.id = @charge_id AND b.id = ANY(@building_ids::uuid[]);

-- name: ClearChargeTaxes :exec
DELETE FROM finance.charge_taxes WHERE charge_id = @charge_id;

-- name: AddChargeTaxes :execrows
INSERT INTO finance.charge_taxes (charge_id, tax_id, tenant_id, book_id)
SELECT c.id, t.id, c.tenant_id, c.book_id FROM finance.charges c JOIN finance.taxes t ON t.book_id = c.book_id
WHERE c.id = @charge_id AND t.id = ANY(@tax_ids::uuid[]) AND t.status = 'active' AND t.kind = 'added';

-- name: ListUnitsToBill :many
-- The units in use, with who owns them and how they are used on a day.
SELECT u.id, u.code, u.unit_type, u.area_sq_m, u.building_id,
    COALESCE((SELECT c.occupancy_type FROM property.occupancies c WHERE c.unit_id = u.id AND c.valid_from <= @day::date
        AND (c.valid_until IS NULL OR c.valid_until > @day::date)), 'vacant')::text AS occupancy,
    ARRAY(SELECT k.label FROM property.parking_places k WHERE k.unit_id = u.id AND k.status = 'active' ORDER BY lower(k.label))::text[] AS parking_places,
    main.id AS resident_id, COALESCE(o.names, '')::text AS names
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
SELECT i.unit_id, sum(i.open_minor - i.late_fee_minor + i.credited_late_fee_minor)::bigint AS overdue_minor
FROM finance.invoices i
WHERE i.book_id = @book_id AND i.status = 'published' AND i.due_on < @before::date AND i.open_minor > i.late_fee_minor - i.credited_late_fee_minor
GROUP BY i.unit_id;

-- name: CreateBillingRun :one
INSERT INTO finance.billing_runs (tenant_id, society_id, book_id, month, title, issue_on, due_on, occupancy_id, moved, from_file, created_by)
VALUES (@tenant_id, @society_id, @book_id, @month, @title, @issue_on, @due_on, @occupancy_id, @moved, @from_file, @created_by) RETURNING *;

-- name: SetBillingProblems :exec
UPDATE finance.billing_runs SET problems = @problems WHERE id = @id;

-- name: MoveBillingRun :execrows
UPDATE finance.billing_runs SET status = @to_status,
    published_by = CASE WHEN @to_status = 'published' THEN sqlc.narg('published_by')::uuid END,
    published_at = CASE WHEN @to_status = 'published' THEN now() END
WHERE id = @id AND status = ANY(@from_statuses::text[]);

-- name: GetBillingRun :one
SELECT sqlc.embed(r), c.display_name AS created_by_name, t.bills, t.total_minor, t.paid_minor, t.credited_minor
FROM finance.billing_runs r JOIN identity.users c ON c.id = r.created_by,
    LATERAL (SELECT count(*) AS bills, COALESCE(sum(i.total_minor), 0)::bigint AS total_minor, COALESCE(sum(i.paid_minor), 0)::bigint AS paid_minor,
            COALESCE(sum(i.credited_minor), 0)::bigint AS credited_minor
        FROM finance.invoices i WHERE i.run_id = r.id AND i.status <> 'cancelled') t
WHERE r.id = @id;

-- name: ListBillingRuns :many
SELECT r.id, r.month, r.title, r.issue_on, r.due_on, r.status, r.created_at, t.bills, t.total_minor, t.paid_minor, t.credited_minor
FROM finance.billing_runs r,
    LATERAL (SELECT count(*) AS bills, COALESCE(sum(i.total_minor), 0)::bigint AS total_minor, COALESCE(sum(i.paid_minor), 0)::bigint AS paid_minor,
            COALESCE(sum(i.credited_minor), 0)::bigint AS credited_minor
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
INSERT INTO finance.invoice_lines (tenant_id, society_id, book_id, invoice_id, position, kind, charge_id, account_id, description, amount_minor, reading_id, tax_id, booking_id)
SELECT i.tenant_id, i.society_id, i.book_id, i.id, l.position, l.kind, l.charge_id, l.account_id, l.description, l.amount_minor, l.reading_id, l.tax_id, l.booking_id
FROM finance.invoices i, jsonb_to_recordset(@lines::jsonb)
    AS l (position integer, kind text, charge_id uuid, account_id uuid, description text, amount_minor bigint, reading_id uuid, tax_id uuid, booking_id uuid)
WHERE i.id = @invoice_id;

-- name: ListInvoicesOfRun :many
SELECT i.*, u.code AS unit_code FROM finance.invoices i JOIN property.units u ON u.id = i.unit_id
WHERE i.run_id = @run_id AND u.code > @after_code::text ORDER BY u.code LIMIT @row_limit;

-- name: ListInvoicesToPublish :many
SELECT i.*, u.code AS unit_code FROM finance.invoices i JOIN property.units u ON u.id = i.unit_id
WHERE i.run_id = @run_id AND i.status = 'draft' ORDER BY u.code;

-- name: PublishInvoice :exec
UPDATE finance.invoices SET status = 'published', number = @number, prefix = @prefix WHERE id = @id AND status = 'draft';

-- name: CancelInvoice :execrows
UPDATE finance.invoices SET status = 'cancelled' WHERE id = @id AND status = 'published';

-- name: ListInvoiceLines :many
SELECT l.*, COALESCE((SELECT sum(r.amount_minor) FROM finance.correction_lines r JOIN finance.corrections c ON c.id = r.correction_id
    WHERE r.invoice_line_id = l.id AND c.status = 'approved'), 0)::bigint AS credited_minor
FROM finance.invoice_lines l WHERE l.invoice_id = @invoice_id ORDER BY l.position;

-- name: ReduceInvoice :exec
UPDATE finance.invoices SET credited_minor = credited_minor + @amount_minor, credited_late_fee_minor = credited_late_fee_minor + @late_fee_minor
WHERE id = @id AND status = 'published';

-- name: ListReductions :many
-- What took something off a bill, for whoever reads it.
SELECT c.id, c.kind, c.number, c.amount_minor, c.reason, c.decided_at::timestamptz AS decided_at
FROM finance.corrections c WHERE c.invoice_id = @invoice_id AND c.kind IN ('credit_note', 'discount') AND c.status = 'approved'
ORDER BY c.number;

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
        WHEN 'open' THEN i.status = 'published' AND i.open_minor > 0
        WHEN 'overdue' THEN i.status = 'published' AND i.open_minor > 0 AND i.due_on < @today::date
        WHEN 'paid' THEN i.status = 'published' AND i.open_minor = 0
        ELSE i.status = 'cancelled' END)
    AND (@search::text = '' OR strpos(lower(u.code), lower(@search::text)) > 0 OR i.number::text = @search::text
        OR lower(i.label) = lower(@search::text) OR strpos(lower(COALESCE(i.bill_to, '')), lower(@search::text)) > 0)
    AND (sqlc.narg('only_for')::uuid IS NULL OR i.unit_id = ANY(ARRAY(SELECT o.unit_id FROM property.unit_owners o WHERE o.user_id = sqlc.narg('only_for')::uuid)))
    AND (sqlc.narg('only_for')::uuid IS NULL OR EXISTS (
        SELECT 1 FROM finance.invoice_readers x WHERE x.invoice_id = i.id AND x.user_id = sqlc.narg('only_for')::uuid))
ORDER BY i.created_at DESC, i.id DESC LIMIT @row_limit;

-- name: ListOwnInvoices :many
-- What ListInvoices gives with only_for and without a filter. PostgreSQL can keep the plan of this one.
SELECT i.*, u.code AS unit_code, r.title AS run_title
FROM finance.invoices i JOIN property.units u ON u.id = i.unit_id JOIN finance.billing_runs r ON r.id = i.run_id
WHERE i.book_id = @book_id AND i.status <> 'draft' AND (i.created_at, i.id) < (@before_at, @before_id::uuid)
    AND i.unit_id = ANY(ARRAY(SELECT o.unit_id FROM property.unit_owners o WHERE o.user_id = @user_id::uuid))
    AND EXISTS (SELECT 1 FROM finance.invoice_readers x WHERE x.invoice_id = i.id AND x.user_id = @user_id::uuid)
ORDER BY i.created_at DESC, i.id DESC LIMIT @row_limit;

-- name: ListOpenInvoices :many
-- What a unit still owes, oldest first.
SELECT * FROM finance.invoices WHERE book_id = @book_id AND unit_id = @unit_id AND status = 'published' AND open_minor > 0
ORDER BY issue_on, number;

-- name: ListUsablePayments :many
-- Payments with something left over, oldest first. One whose refund is being decided is left alone.
SELECT p.* FROM finance.payments p
WHERE p.book_id = @book_id AND p.unit_id = @unit_id AND p.status = 'received' AND p.allocated_minor + p.refunded_minor < p.amount_minor
    AND NOT EXISTS (SELECT 1 FROM finance.corrections c WHERE c.payment_id = p.id AND c.status = 'pending')
ORDER BY p.received_on, p.number;

-- name: CreatePayment :one
INSERT INTO finance.payments (tenant_id, society_id, book_id, number, unit_id, payer, money_account_id, method, reference,
    received_on, amount_minor, note, purpose_account_id, created_by)
VALUES (@tenant_id, @society_id, @book_id, @number, @unit_id, @payer, @money_account_id, @method, @reference,
    @received_on, @amount_minor, @note, @purpose_account_id, @created_by) RETURNING *;

-- name: FreePurpose :execrows
UPDATE finance.payments SET purpose_account_id = NULL WHERE id = @id AND status = 'received' AND purpose_account_id IS NOT NULL;

-- name: ListPurposeShares :many
-- How much of each bill a payment for one purpose may pay: the lines of that account with their part of the tax, less what
-- was taken off, and what payments for the same purpose pay of it now. See ADR-0076.
WITH lines AS (
    SELECT l.invoice_id, l.account_id, l.charge_id, l.tax_id, l.amount_minor - COALESCE((SELECT sum(r.amount_minor) FROM finance.correction_lines r
        JOIN finance.corrections c ON c.id = r.correction_id WHERE r.invoice_line_id = l.id AND c.status = 'approved'), 0) AS minor
    FROM finance.invoice_lines l WHERE l.invoice_id = ANY(@invoice_ids::uuid[])
), taxed AS (
    SELECT t.invoice_id, t.tax_id, t.minor, b.account_id, sum(b.minor) AS of_account, sum(sum(b.minor)) OVER (PARTITION BY t.invoice_id, t.tax_id) AS of_all
    FROM lines t JOIN lines b ON b.invoice_id = t.invoice_id AND b.charge_id IS NOT NULL
        AND EXISTS (SELECT 1 FROM finance.charge_taxes x WHERE x.charge_id = b.charge_id AND x.tax_id = t.tax_id)
    WHERE t.tax_id IS NOT NULL GROUP BY t.invoice_id, t.tax_id, t.minor, b.account_id
), floors AS (
    SELECT *, floor(minor * of_account / NULLIF(of_all, 0)) AS part FROM taxed
), split AS (
    -- What rounding leaves goes to the largest part, so that the parts are the whole tax.
    SELECT invoice_id, account_id, part + CASE WHEN row_number() OVER (PARTITION BY invoice_id, tax_id ORDER BY of_account DESC, account_id) = 1
        THEN minor - sum(part) OVER (PARTITION BY invoice_id, tax_id) ELSE 0 END AS minor FROM floors
), parts AS (
    SELECT invoice_id, account_id, sum(minor) AS minor FROM lines WHERE tax_id IS NULL GROUP BY invoice_id, account_id
    UNION ALL
    SELECT invoice_id, account_id, sum(minor) FROM split GROUP BY invoice_id, account_id
)
SELECT s.invoice_id, s.account_id, COALESCE(sum(s.minor), 0)::bigint AS share_minor, COALESCE((SELECT sum(a.amount_minor) FROM finance.allocations a
    JOIN finance.payments p ON p.id = a.payment_id WHERE a.invoice_id = s.invoice_id AND p.purpose_account_id = s.account_id), 0)::bigint AS used_minor
FROM parts s GROUP BY s.invoice_id, s.account_id;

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
    i.number::integer AS invoice_number, i.label::text AS invoice_label, r.title AS run_title, p.method, p.purpose_account_id
FROM finance.allocations a
JOIN finance.payments p ON p.id = a.payment_id JOIN finance.invoices i ON i.id = a.invoice_id JOIN finance.billing_runs r ON r.id = i.run_id
WHERE (sqlc.narg('payment_id')::uuid IS NULL OR a.payment_id = sqlc.narg('payment_id')::uuid)
    AND (sqlc.narg('invoice_id')::uuid IS NULL OR a.invoice_id = sqlc.narg('invoice_id')::uuid)
    AND num_nonnulls(sqlc.narg('payment_id')::uuid, sqlc.narg('invoice_id')::uuid) = 1
GROUP BY a.payment_id, a.invoice_id, p.id, i.id, r.id HAVING sum(a.amount_minor) <> 0
ORDER BY p.received_on, p.number, i.number;

-- name: GetPayment :one
SELECT sqlc.embed(p), u.code AS unit_code, a.name AS money_account_name, c.display_name AS created_by_name, f.name AS purpose,
    ARRAY(SELECT x.user_id FROM finance.payment_readers x WHERE x.payment_id = p.id)::uuid[] AS readers
FROM finance.payments p JOIN property.units u ON u.id = p.unit_id
JOIN finance.money_accounts m ON m.id = p.money_account_id JOIN finance.accounts a ON a.id = m.account_id
JOIN identity.users c ON c.id = p.created_by LEFT JOIN finance.accounts f ON f.id = p.purpose_account_id
WHERE p.id = @id;

-- name: ListPayments :many
SELECT p.*, u.code AS unit_code, f.name AS purpose FROM finance.payments p JOIN property.units u ON u.id = p.unit_id
LEFT JOIN finance.accounts f ON f.id = p.purpose_account_id
WHERE p.book_id = @book_id AND (p.created_at, p.id) < (@before_at, @before_id::uuid)
    AND (sqlc.narg('unit_id')::uuid IS NULL OR p.unit_id = sqlc.narg('unit_id')::uuid)
    AND (@search::text = '' OR strpos(lower(u.code), lower(@search::text)) > 0 OR p.number::text = @search::text
        OR strpos(lower(p.payer), lower(@search::text)) > 0 OR strpos(lower(COALESCE(p.reference, '')), lower(@search::text)) > 0)
    AND (sqlc.narg('only_for')::uuid IS NULL OR p.unit_id = ANY(ARRAY(SELECT o.unit_id FROM property.unit_owners o WHERE o.user_id = sqlc.narg('only_for')::uuid)))
    AND (sqlc.narg('only_for')::uuid IS NULL OR EXISTS (
        SELECT 1 FROM finance.payment_readers x WHERE x.payment_id = p.id AND x.user_id = sqlc.narg('only_for')::uuid))
ORDER BY p.created_at DESC, p.id DESC LIMIT @row_limit;

-- name: ListUnitBalances :many
-- What units owe and what they have paid ahead. Without a unit it leaves out those with nothing to show.
SELECT u.id, u.code, i.due_minor, i.overdue_minor, i.oldest_due_on, p.credit_minor, p.reserved_minor
FROM property.units u,
    LATERAL (SELECT COALESCE(sum(i.open_minor), 0)::bigint AS due_minor,
            COALESCE(sum(i.open_minor) FILTER (WHERE i.due_on < @today::date), 0)::bigint AS overdue_minor,
            min(i.due_on)::date AS oldest_due_on
        FROM finance.invoices i WHERE i.book_id = @book_id AND i.unit_id = u.id AND i.status = 'published' AND i.open_minor > 0) i,
    LATERAL (SELECT COALESCE(sum(p.amount_minor - p.allocated_minor - p.refunded_minor), 0)::bigint AS credit_minor,
            COALESCE(sum(p.amount_minor - p.allocated_minor - p.refunded_minor) FILTER (WHERE p.purpose_account_id IS NOT NULL), 0)::bigint AS reserved_minor
        FROM finance.payments p WHERE p.book_id = @book_id AND p.unit_id = u.id AND p.status = 'received') p
WHERE u.society_id = @society_id
    AND (sqlc.narg('unit_id')::uuid IS NULL OR u.id = sqlc.narg('unit_id')::uuid)
    AND (i.due_minor > 0 OR p.credit_minor > 0 OR sqlc.narg('unit_id')::uuid IS NOT NULL)
ORDER BY u.code;

-- name: ListOwnUnitBalances :many
-- The same for the units that this login owns. It is a query of its own, because PostgreSQL can keep the plan of it.
SELECT u.id, u.code, i.due_minor, i.overdue_minor, i.oldest_due_on, p.credit_minor, p.reserved_minor
FROM property.units u,
    LATERAL (SELECT COALESCE(sum(i.open_minor), 0)::bigint AS due_minor,
            COALESCE(sum(i.open_minor) FILTER (WHERE i.due_on < @today::date), 0)::bigint AS overdue_minor,
            min(i.due_on)::date AS oldest_due_on
        FROM finance.invoices i WHERE i.book_id = @book_id AND i.unit_id = u.id AND i.status = 'published' AND i.open_minor > 0) i,
    LATERAL (SELECT COALESCE(sum(p.amount_minor - p.allocated_minor - p.refunded_minor), 0)::bigint AS credit_minor,
            COALESCE(sum(p.amount_minor - p.allocated_minor - p.refunded_minor) FILTER (WHERE p.purpose_account_id IS NOT NULL), 0)::bigint AS reserved_minor
        FROM finance.payments p WHERE p.book_id = @book_id AND p.unit_id = u.id AND p.status = 'received') p
WHERE u.society_id = @society_id AND u.id = ANY(ARRAY(SELECT o.unit_id FROM property.unit_owners o WHERE o.user_id = @user_id::uuid))
    AND (sqlc.narg('unit_id')::uuid IS NULL OR u.id = sqlc.narg('unit_id')::uuid)
ORDER BY u.code;

-- name: ListUnitOwnerLogins :many
SELECT DISTINCT user_id::uuid AS user_id FROM property.unit_owners WHERE unit_id = @unit_id AND user_id IS NOT NULL;

-- name: ListBillReaders :many
-- Whom to tell about the bills of a run: everyone who may read one, or only those that are still unpaid.
SELECT i.id AS invoice_id, x.user_id::uuid AS user_id, u.code AS unit_code
FROM finance.invoices i JOIN finance.invoice_readers x ON x.invoice_id = i.id JOIN property.units u ON u.id = i.unit_id
WHERE i.run_id = @run_id AND i.status = 'published' AND (@unpaid_only::boolean = false OR i.open_minor > 0)
ORDER BY u.code, x.user_id;

-- name: CreateExpense :one
INSERT INTO finance.expenses (tenant_id, society_id, book_id, number, paid_on, payee, description, account_id, money_account_id,
    method, reference, amount_minor, status, created_by)
VALUES (@tenant_id, @society_id, @book_id, @number, @paid_on, @payee, @description, @account_id, @money_account_id,
    @method, @reference, @amount_minor, @status, @created_by) RETURNING *;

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

-- name: DecideExpense :execrows
UPDATE finance.expenses SET status = @status WHERE id = @id AND status = 'waiting';

-- name: ReverseExpense :execrows
UPDATE finance.expenses SET status = 'reversed' WHERE id = @id AND status = 'paid';

-- name: CreateCorrection :one
INSERT INTO finance.corrections (tenant_id, society_id, book_id, number, kind, invoice_id, payment_id, expense_id, journal_id,
    deposit_id, payer_bill_id, payer_payment_id, account_id, within_limit, amount_minor, money_account_id, method, reference, reason, requested_by, prompted_by)
VALUES (@tenant_id, @society_id, @book_id, @number, @kind, @invoice_id, @payment_id, @expense_id, @journal_id,
    @deposit_id, @payer_bill_id, @payer_payment_id, @account_id, @within_limit, @amount_minor, @money_account_id, @method, @reference, @reason, @requested_by, @prompted_by) RETURNING id;

-- name: CloseCorrection :execrows
UPDATE finance.corrections SET status = @status, decided_by = @decided_by, decided_at = now() WHERE id = @id AND status = 'pending';

-- name: GetCorrection :one
SELECT sqlc.embed(c), book.club_id, u.display_name AS requested_by_name, a.name AS money_account_name, kept.name AS account_name,
    COALESCE(i.number, p.number, e.number, j.number, d.number, ob.number, op.number)::integer AS subject_number,
    COALESCE(i.label, ob.label) AS bill_label, payer.name AS payer_name, ut.code AS unit_code,
    entry.id AS entry_id, entry.number AS entry_number
FROM finance.corrections c JOIN identity.users u ON u.id = c.requested_by JOIN finance.books book ON book.id = c.book_id
LEFT JOIN finance.journals entry ON entry.source_type = 'correction' AND entry.source_id = c.id
LEFT JOIN finance.invoices i ON i.id = c.invoice_id
LEFT JOIN finance.payments p ON p.id = c.payment_id
LEFT JOIN finance.expenses e ON e.id = c.expense_id
LEFT JOIN finance.journals j ON j.id = c.journal_id
LEFT JOIN finance.deposits d ON d.id = c.deposit_id
LEFT JOIN finance.payer_payments op ON op.id = c.payer_payment_id
LEFT JOIN finance.payer_bills ob ON ob.id = c.payer_bill_id
LEFT JOIN finance.payers payer ON payer.id = COALESCE(ob.payer_id, (SELECT x.payer_id FROM finance.payer_bills x WHERE x.id = op.bill_id))
LEFT JOIN property.units ut ON ut.id = COALESCE(i.unit_id, p.unit_id, d.unit_id)
LEFT JOIN finance.money_accounts m ON m.id = c.money_account_id LEFT JOIN finance.accounts a ON a.id = m.account_id
LEFT JOIN finance.accounts kept ON kept.id = c.account_id
WHERE c.id = @id;

-- name: ListCorrections :many
SELECT c.id, c.number, c.kind, c.amount_minor, c.reason, c.status, c.requested_at, u.display_name AS requested_by_name,
    COALESCE(i.number, p.number, e.number, j.number, d.number, ob.number, op.number)::integer AS subject_number,
    COALESCE(i.label, ob.label) AS bill_label, payer.name AS payer_name, ut.code AS unit_code
FROM finance.corrections c JOIN identity.users u ON u.id = c.requested_by
LEFT JOIN finance.invoices i ON i.id = c.invoice_id
LEFT JOIN finance.payments p ON p.id = c.payment_id
LEFT JOIN finance.expenses e ON e.id = c.expense_id
LEFT JOIN finance.journals j ON j.id = c.journal_id
LEFT JOIN finance.deposits d ON d.id = c.deposit_id
LEFT JOIN finance.payer_payments op ON op.id = c.payer_payment_id
LEFT JOIN finance.payer_bills ob ON ob.id = c.payer_bill_id
LEFT JOIN finance.payers payer ON payer.id = COALESCE(ob.payer_id, (SELECT x.payer_id FROM finance.payer_bills x WHERE x.id = op.bill_id))
LEFT JOIN property.units ut ON ut.id = COALESCE(i.unit_id, p.unit_id, d.unit_id)
WHERE c.book_id = @book_id AND (c.requested_at, c.id) < (@before_at, @before_id::uuid)
ORDER BY c.requested_at DESC, c.id DESC LIMIT @row_limit;

-- name: OpenCorrectionOf :one
SELECT id FROM finance.corrections WHERE COALESCE(invoice_id, payment_id, expense_id, journal_id, deposit_id, payer_bill_id, payer_payment_id) = @subject_id AND status = 'pending';

-- name: AddCorrectionLines :execrows
-- Only lines of the bill that the correction is about.
INSERT INTO finance.correction_lines (correction_id, invoice_line_id, tenant_id, society_id, book_id, amount_minor)
SELECT c.id, l.id, c.tenant_id, c.society_id, c.book_id, x.amount_minor
FROM finance.corrections c, jsonb_to_recordset(@lines::jsonb) AS x (line_id uuid, amount_minor bigint), finance.invoice_lines l
WHERE c.id = @correction_id AND l.id = x.line_id AND l.invoice_id = c.invoice_id;

-- name: ListCorrectionLines :many
SELECT l.id, l.kind, l.description, l.account_id, r.amount_minor FROM finance.correction_lines r
JOIN finance.invoice_lines l ON l.id = r.invoice_line_id WHERE r.correction_id = @correction_id ORDER BY l.position;

-- name: UpdateBillSettings :execrows
UPDATE finance.books SET upi_id = @upi_id, upi_name = @upi_name, auto_bill_day = @auto_bill_day,
    auto_bill_by = @auto_bill_by, auto_billed_month = @auto_billed_month, move_in_minor = @move_in_minor,
    move_out_minor = @move_out_minor, move_account_id = @move_account_id, bill_colour = @bill_colour, bill_footer = @bill_footer, bill_prefix = @bill_prefix, version = version + 1
WHERE id = @id AND version = @version;

-- name: SetBookLogo :exec
UPDATE finance.books SET logo_file_id = @file_id, version = version + 1 WHERE id = @id;

-- name: ListBooksToBill :many
-- Societies whose day has come. A month that was tried is not tried again.
SELECT b.id, b.tenant_id, b.society_id, (date_trunc('month', t.day))::date AS month
FROM finance.books b JOIN platform.societies s ON s.id = b.society_id AND s.status NOT IN ('suspended', 'archived')
JOIN platform.tenants n ON n.id = b.tenant_id AND n.status NOT IN ('suspended', 'closed'),
    LATERAL (SELECT (now() AT TIME ZONE s.timezone)::date AS day) t
WHERE b.auto_bill_day IS NOT NULL AND b.club_id IS NULL AND extract(day FROM t.day) >= b.auto_bill_day
    AND b.auto_billed_month IS DISTINCT FROM date_trunc('month', t.day)::date;

-- name: MarkAutoBilled :exec
UPDATE finance.books SET auto_billed_month = @month WHERE id = @id;

-- name: CreateDeposit :one
INSERT INTO finance.deposits (tenant_id, society_id, book_id, number, unit_id, purpose, payer, money_account_id, method, reference,
    received_on, amount_minor, created_by, booking_id)
VALUES (@tenant_id, @society_id, @book_id, @number, @unit_id, @purpose, @payer, @money_account_id, @method, @reference,
    @received_on, @amount_minor, @created_by, @booking_id) RETURNING id;

-- name: GetDeposit :one
SELECT sqlc.embed(d), u.code AS unit_code, a.name AS money_account_name, c.display_name AS created_by_name,
    ARRAY(SELECT x.user_id FROM finance.deposit_readers x WHERE x.deposit_id = d.id)::uuid[] AS readers
FROM finance.deposits d JOIN property.units u ON u.id = d.unit_id
JOIN finance.money_accounts m ON m.id = d.money_account_id JOIN finance.accounts a ON a.id = m.account_id
JOIN identity.users c ON c.id = d.created_by
WHERE d.id = @id;

-- name: ListDeposits :many
SELECT d.*, u.code AS unit_code FROM finance.deposits d JOIN property.units u ON u.id = d.unit_id
WHERE d.book_id = @book_id AND (d.created_at, d.id) < (@before_at, @before_id::uuid)
    AND (NOT @held_only::boolean OR d.status = 'received' AND d.returned_minor + d.kept_minor < d.amount_minor)
    AND (@search::text = '' OR strpos(lower(u.code), lower(@search::text)) > 0 OR d.number::text = @search::text
        OR strpos(lower(d.payer), lower(@search::text)) > 0 OR strpos(lower(d.purpose), lower(@search::text)) > 0)
    AND (sqlc.narg('only_for')::uuid IS NULL OR d.unit_id = ANY(ARRAY(SELECT o.unit_id FROM property.unit_owners o WHERE o.user_id = sqlc.narg('only_for')::uuid)))
    AND (sqlc.narg('only_for')::uuid IS NULL OR EXISTS (
        SELECT 1 FROM finance.deposit_readers x WHERE x.deposit_id = d.id AND x.user_id = sqlc.narg('only_for')::uuid))
ORDER BY d.created_at DESC, d.id DESC LIMIT @row_limit;

-- name: DepositsHeld :one
SELECT count(*) AS deposits, COALESCE(sum(amount_minor - returned_minor - kept_minor), 0)::bigint AS held_minor
FROM finance.deposits WHERE book_id = @book_id AND status = 'received' AND returned_minor + kept_minor < amount_minor;

-- name: UseDeposit :exec
UPDATE finance.deposits SET returned_minor = returned_minor + @returned_minor, kept_minor = kept_minor + @kept_minor WHERE id = @id;

-- name: ReverseDeposit :execrows
UPDATE finance.deposits SET status = 'reversed' WHERE id = @id AND status = 'received';

-- name: ListDepositUses :many
SELECT c.id, c.kind, c.number, c.amount_minor, c.reason, c.method, c.reference, c.decided_at::timestamptz AS decided_at
FROM finance.corrections c WHERE c.deposit_id = @deposit_id AND c.status = 'approved' ORDER BY c.number;

-- name: CreatePaymentClaim :one
INSERT INTO finance.payment_claims (tenant_id, society_id, book_id, unit_id, invoice_id, method, reference, paid_on, amount_minor, note, reported_by)
VALUES (@tenant_id, @society_id, @book_id, @unit_id, @invoice_id, @method, @reference, @paid_on, @amount_minor, @note, @reported_by) RETURNING id;

-- name: GetPaymentClaim :one
SELECT sqlc.embed(c), u.code AS unit_code, r.display_name AS reported_by_name, d.display_name AS decided_by_name, i.number AS invoice_number, i.label AS invoice_label
FROM finance.payment_claims c JOIN property.units u ON u.id = c.unit_id JOIN identity.users r ON r.id = c.reported_by
LEFT JOIN identity.users d ON d.id = c.decided_by LEFT JOIN finance.invoices i ON i.id = c.invoice_id
WHERE c.id = @id;

-- name: ListPaymentClaims :many
SELECT c.*, u.code AS unit_code, r.display_name AS reported_by_name
FROM finance.payment_claims c JOIN property.units u ON u.id = c.unit_id JOIN identity.users r ON r.id = c.reported_by
WHERE c.book_id = @book_id AND (c.created_at, c.id) < (@before_at, @before_id::uuid)
    AND (NOT @waiting_only::boolean OR c.status = 'reported')
    AND (sqlc.narg('only_for')::uuid IS NULL OR c.reported_by = sqlc.narg('only_for')::uuid)
ORDER BY c.created_at DESC, c.id DESC LIMIT @row_limit;

-- name: CountOpenClaims :one
SELECT count(*) FROM finance.payment_claims WHERE reported_by = @reported_by AND status = 'reported';

-- name: DecidePaymentClaim :execrows
UPDATE finance.payment_claims SET status = @status, payment_id = @payment_id, reason = @reason, decided_by = @decided_by, decided_at = now()
WHERE id = @id AND status = 'reported';

-- name: UndoPaymentClaim :many
-- The payment of a report was undone, so the same transfer or cheque can be reported again.
UPDATE finance.payment_claims SET status = 'declined', payment_id = NULL, reason = @reason, decided_by = @decided_by, decided_at = now()
WHERE payment_id = @payment_id RETURNING id;

-- name: SetClaimPhoto :execrows
UPDATE finance.payment_claims SET photo_file_id = @file_id WHERE id = @id AND photo_file_id IS NULL AND status = 'reported';

-- name: UnitOwnedBy :one
SELECT EXISTS (SELECT 1 FROM property.unit_owners WHERE unit_id = @unit_id AND user_id = @user_id::uuid);

-- name: ListMeters :many
SELECT m.*, (SELECT max(r.read_on) FROM finance.meter_readings r WHERE r.meter_id = m.id)::date AS last_read_on
FROM finance.meters m WHERE m.book_id = @book_id ORDER BY lower(m.name);

-- name: GetMeter :one
SELECT * FROM finance.meters WHERE id = @id;

-- name: CreateMeter :one
INSERT INTO finance.meters (tenant_id, society_id, book_id, name, measure) VALUES (@tenant_id, @society_id, @book_id, @name, @measure) RETURNING id;

-- name: ListLastReadings :many
-- The last reading of each unit, and the one before it if use was counted between them.
SELECT r.unit_id, r.id, r.read_on, r.reading_milli, r.starts,
    EXISTS (SELECT 1 FROM finance.invoice_lines l WHERE l.reading_id = r.id) AS billed,
    COALESCE(lag(r.reading_milli) OVER (PARTITION BY r.unit_id ORDER BY r.read_on, r.created_at), 0)::bigint AS before_milli,
    row_number() OVER (PARTITION BY r.unit_id ORDER BY r.read_on DESC, r.created_at DESC) AS place
FROM finance.meter_readings r WHERE r.meter_id = @meter_id
ORDER BY place, r.unit_id LIMIT 5000;

-- name: ListUnitsInUse :many
SELECT id, code FROM property.units WHERE society_id = @society_id AND status = 'active' ORDER BY code;

-- name: ListReadingsToBill :many
-- For each unit the reading up to which its bills count already, or its first one, and all later ones until a day.
-- A cancelled bill counts too: what it charged is billed again by hand, or it would be charged twice (ADR-0049).
WITH billed AS (
    SELECT DISTINCT ON (r.unit_id) r.unit_id, r.read_on, r.created_at
    FROM finance.meter_readings r JOIN finance.invoice_lines l ON l.reading_id = r.id
    WHERE r.meter_id = @meter_id ORDER BY r.unit_id, r.read_on DESC, r.created_at DESC
)
SELECT r.id, r.unit_id, r.read_on, r.reading_milli, r.starts
FROM finance.meter_readings r LEFT JOIN billed b ON b.unit_id = r.unit_id
WHERE r.meter_id = @meter_id AND r.read_on <= @until_day::date
    AND (b.unit_id IS NULL OR (r.read_on, r.created_at) >= (b.read_on, b.created_at))
ORDER BY r.unit_id, r.read_on, r.created_at;

-- name: AddMeterReading :one
INSERT INTO finance.meter_readings (tenant_id, society_id, book_id, meter_id, unit_id, read_on, reading_milli, starts, created_by)
VALUES (@tenant_id, @society_id, @book_id, @meter_id, @unit_id, @read_on, @reading_milli, @starts, @created_by) RETURNING id;

-- name: GetMeterReading :one
SELECT r.*, m.name AS meter_name, u.code AS unit_code,
    EXISTS (SELECT 1 FROM finance.invoice_lines l WHERE l.reading_id = r.id) AS billed,
    EXISTS (SELECT 1 FROM finance.meter_readings x WHERE x.meter_id = r.meter_id AND x.unit_id = r.unit_id AND (x.read_on, x.created_at) > (r.read_on, r.created_at)) AS later
FROM finance.meter_readings r JOIN finance.meters m ON m.id = r.meter_id JOIN property.units u ON u.id = r.unit_id WHERE r.id = @id;

-- name: DeleteMeterReading :exec
DELETE FROM finance.meter_readings WHERE id = @id;

-- name: CreateBankStatement :one
INSERT INTO finance.bank_statements (tenant_id, society_id, book_id, money_account_id, file_name, first_day, last_day, created_by)
VALUES (@tenant_id, @society_id, @book_id, @money_account_id, @file_name, @first_day, @last_day, @created_by) RETURNING id;

-- name: AddBankLines :execrows
INSERT INTO finance.bank_lines (tenant_id, society_id, book_id, statement_id, money_account_id, position, happened_on, description, reference, amount_minor, occurrence)
SELECT s.tenant_id, s.society_id, s.book_id, s.id, s.money_account_id, x.position, x.happened_on, x.description, x.reference, x.amount_minor, x.occurrence
FROM finance.bank_statements s, jsonb_to_recordset(@lines::jsonb)
    AS x (position integer, happened_on date, description text, reference text, amount_minor bigint, occurrence integer)
WHERE s.id = @statement_id
ON CONFLICT (money_account_id, happened_on, amount_minor, md5(lower(description) || '|' || lower(COALESCE(reference, ''))), occurrence) DO NOTHING;

-- name: ListBankStatements :many
SELECT s.id, s.file_name, s.first_day, s.last_day, s.created_at, u.display_name AS created_by_name,
    count(l.id) AS lines, count(l.id) FILTER (WHERE l.status = 'new') AS new_lines
FROM finance.bank_statements s JOIN identity.users u ON u.id = s.created_by LEFT JOIN finance.bank_lines l ON l.statement_id = s.id
WHERE s.money_account_id = @money_account_id GROUP BY s.id, u.id ORDER BY s.created_at DESC LIMIT 100;

-- name: GetBankStatement :one
SELECT s.*, EXISTS (SELECT 1 FROM finance.bank_lines l WHERE l.statement_id = s.id AND l.status <> 'new') AS used
FROM finance.bank_statements s WHERE s.id = @id;

-- name: DeleteBankLines :exec
DELETE FROM finance.bank_lines WHERE statement_id = @statement_id;

-- name: DeleteBankStatement :exec
DELETE FROM finance.bank_statements WHERE id = @id;

-- name: ListBankLines :many
SELECT l.*, u.display_name AS handled_by_name,
    COALESCE((SELECT jsonb_agg(jsonb_build_object('journal_id', g.journal_id, 'number', g.number, 'narration', g.narration) ORDER BY g.number)
        FROM finance.bank_line_entries e JOIN finance.ledger g ON g.id = e.journal_line_id WHERE e.bank_line_id = l.id), '[]')::jsonb AS entries
FROM finance.bank_lines l LEFT JOIN identity.users u ON u.id = l.handled_by
WHERE l.money_account_id = @money_account_id AND (@status::text = '' OR l.status = @status::text)
    AND (l.happened_on, l.id) < (@before_day::date, @before_id::uuid)
ORDER BY l.happened_on DESC, l.id DESC LIMIT @row_limit;

-- name: GetBankLine :one
SELECT * FROM finance.bank_lines WHERE id = @id;

-- name: SetBankLine :execrows
UPDATE finance.bank_lines SET status = @status, reason = @reason, handled_by = @handled_by,
    handled_at = CASE WHEN @status::text = 'new' THEN NULL ELSE now() END
WHERE id = @id AND status = ANY(@from_statuses::text[]);

-- name: AddBankLineEntries :execrows
INSERT INTO finance.bank_line_entries (journal_line_id, bank_line_id, tenant_id, society_id, book_id)
SELECT g.id, b.id, b.tenant_id, b.society_id, b.book_id FROM finance.bank_lines b JOIN finance.money_accounts m ON m.id = b.money_account_id
JOIN finance.ledger g ON g.account_id = m.account_id
WHERE b.id = @bank_line_id AND (g.id = ANY(@journal_line_ids::uuid[]) OR g.journal_id = ANY(@journal_ids::uuid[]));

-- name: SumBankLineEntries :one
SELECT COALESCE(sum(g.change_minor), 0)::bigint FROM finance.bank_line_entries e JOIN finance.ledger g ON g.id = e.journal_line_id
WHERE e.bank_line_id = @bank_line_id;

-- name: ClearBankLineEntries :exec
DELETE FROM finance.bank_line_entries WHERE bank_line_id = @bank_line_id;

-- name: BankLineIsCompared :one
-- Whether a finished comparison relies on what a line of the bank was matched with.
SELECT EXISTS (SELECT 1 FROM finance.bank_line_entries e JOIN finance.reconciled_lines r ON r.journal_line_id = e.journal_line_id
    JOIN finance.reconciliations c ON c.id = r.reconciliation_id AND c.status = 'finished' WHERE e.bank_line_id = @bank_line_id);

-- name: ListUnmatchedEntries :many
-- Entries on a bank account between two days that no line of the bank stands for yet.
SELECT g.id, g.journal_id, g.number::integer AS number, g.posted_on, g.narration, g.change_minor,
    COALESCE(p.reference, e.reference, d.reference, v.reference, o.reference, c.reference) AS reference
FROM finance.ledger g JOIN finance.money_accounts m ON m.account_id = g.account_id
LEFT JOIN finance.payments p ON g.source_type = 'payment' AND p.id = g.source_id
LEFT JOIN finance.expenses e ON g.source_type = 'expense' AND e.id = g.source_id
LEFT JOIN finance.deposits d ON g.source_type = 'deposit' AND d.id = g.source_id
LEFT JOIN finance.corrections c ON g.source_type = 'correction' AND c.id = g.source_id
LEFT JOIN procurement.vendor_payments v ON g.source_type = 'vendor_payment' AND v.id = g.source_id
LEFT JOIN finance.payer_payments o ON g.source_type = 'payer_payment' AND o.id = g.source_id
WHERE m.id = @money_account_id AND g.posted_on BETWEEN @from_day::date AND @until_day::date
    AND NOT EXISTS (SELECT 1 FROM finance.bank_line_entries x WHERE x.journal_line_id = g.id)
    AND NOT EXISTS (SELECT 1 FROM finance.reconciled_lines r JOIN finance.reconciliations f ON f.id = r.reconciliation_id
        WHERE r.journal_line_id = g.id AND f.status = 'finished')
ORDER BY g.posted_on, g.number, g.id LIMIT 5000;

-- name: ListOpenClaims :many
SELECT c.*, u.code AS unit_code, r.display_name AS reported_by_name FROM finance.payment_claims c
JOIN property.units u ON u.id = c.unit_id JOIN identity.users r ON r.id = c.reported_by
WHERE c.book_id = @book_id AND c.status = 'reported' ORDER BY c.created_at LIMIT 5000;

-- name: ListOpenBillsOfBook :many
SELECT i.id, i.number::integer AS number, i.label::text AS label, i.unit_id, u.code AS unit_code, COALESCE(i.bill_to, '')::text AS bill_to, i.open_minor::bigint AS open_minor
FROM finance.invoices i JOIN property.units u ON u.id = i.unit_id
WHERE i.book_id = @book_id AND i.status = 'published' AND i.open_minor > 0 ORDER BY i.issue_on, i.number LIMIT 20000;

-- name: ListBillLineNames :many
-- What a line of an uploaded bill can be for: the name of a charge that still runs, or of an account that bills may go to.
SELECT c.name, c.account_id, a.purpose, true AS charge FROM finance.charges c JOIN finance.accounts a ON a.id = c.account_id
WHERE c.book_id = @book_id AND (c.last_month IS NULL OR c.last_month >= @month::date) AND a.status = 'active'
UNION ALL
SELECT a.name, a.id, a.purpose, false FROM finance.accounts a WHERE a.book_id = @book_id AND a.status = 'active' AND a.type IN ('income', 'equity', 'liability')
    AND COALESCE(a.purpose, '') NOT IN ('credit', 'vendors', 'deposits')
ORDER BY charge DESC;

-- name: MonthHasRun :one
SELECT EXISTS (SELECT 1 FROM finance.billing_runs WHERE book_id = @book_id AND month = @month::date AND status <> 'discarded');

-- name: MoveHasRun :one
SELECT EXISTS (SELECT 1 FROM finance.billing_runs WHERE occupancy_id = @occupancy_id::uuid AND moved = @moved::text);

-- name: ListLateFeesSince :many
-- Late fees on bills that went out after the day on which a payment arrived, with what was overdue then, counted again
-- from the days on which money arrived: once with this payment (overdue_minor) and once without it. With a run, it looks at the bills that
-- wait there to go out. See ADR-0066.
WITH fees AS (
    SELECT i.id, i.unit_id, i.book_id, i.label, i.issue_on, i.late_fee_minor - i.credited_late_fee_minor AS fee_minor, l.id AS line_id
    FROM finance.invoices i JOIN finance.invoice_lines l ON l.invoice_id = i.id AND l.kind = 'late_fee'
    WHERE i.book_id = @book_id AND i.unit_id = @unit_id AND i.issue_on > @received_on::date
        AND (sqlc.narg('run_id')::uuid IS NULL AND i.status = 'published' OR i.run_id = sqlc.narg('run_id')::uuid)
        AND i.late_fee_minor > i.credited_late_fee_minor
        AND NOT EXISTS (SELECT 1 FROM finance.corrections c WHERE c.invoice_id = i.id AND c.status = 'pending')
), bills AS (
    -- What each bill that was late then asked for, and what had arrived for it.
    SELECT f.id AS fee_id, x.total_minor - x.credited_minor AS all_minor,
        x.total_minor - x.late_fee_minor - x.credited_minor + x.credited_late_fee_minor AS charges_minor,
        COALESCE(paid.minor, 0) AS paid_minor, COALESCE(paid.here_minor, 0) AS here_minor
    FROM fees f JOIN finance.invoices x ON x.book_id = f.book_id AND x.unit_id = f.unit_id AND x.status = 'published' AND x.due_on < f.issue_on - @grace_days::integer
    LEFT JOIN LATERAL (SELECT sum(a.amount_minor) AS minor, sum(a.amount_minor) FILTER (WHERE p.id = @payment_id::uuid) AS here_minor
        FROM finance.allocations a JOIN finance.payments p ON p.id = a.payment_id WHERE a.invoice_id = x.id AND p.received_on < f.issue_on) paid ON true
), money AS (
    -- What had arrived, without what went to bills that were not late yet.
    -- Money for one purpose counts only as far as it pays a late bill: it may not pay the rest of it.
    SELECT f.id AS fee_id, COALESCE(sum(free.minor), 0) AS minor, COALESCE(sum(free.minor) FILTER (WHERE p.id = @payment_id::uuid), 0) AS here_minor
    FROM fees f LEFT JOIN finance.payments p ON p.book_id = f.book_id AND p.unit_id = f.unit_id AND p.status = 'received' AND p.received_on < f.issue_on
    LEFT JOIN LATERAL (SELECT COALESCE(sum(a.amount_minor), 0) AS minor FROM finance.allocations a JOIN finance.invoices x ON x.id = a.invoice_id
        WHERE a.payment_id = p.id AND x.id <> f.id AND x.issue_on < f.issue_on AND x.due_on >= f.issue_on - @grace_days::integer) other ON true
    LEFT JOIN LATERAL (SELECT CASE WHEN p.purpose_account_id IS NULL THEN p.amount_minor - p.refunded_minor - other.minor
        ELSE (SELECT COALESCE(sum(a.amount_minor), 0) FROM finance.allocations a JOIN finance.invoices x ON x.id = a.invoice_id
            WHERE a.payment_id = p.id AND x.due_on < f.issue_on - @grace_days::integer) END AS minor) free ON true
    GROUP BY f.id
)
SELECT f.id AS invoice_id, f.line_id, COALESCE(f.label, '')::text AS label, f.fee_minor::bigint AS fee_minor,
    LEAST(sum(GREATEST(0, b.charges_minor - b.paid_minor)), GREATEST(0, sum(b.all_minor) - m.minor))::bigint AS overdue_minor,
    LEAST(sum(GREATEST(0, b.charges_minor - b.paid_minor + b.here_minor)), GREATEST(0, sum(b.all_minor) - m.minor + m.here_minor))::bigint AS without_minor
FROM fees f JOIN bills b ON b.fee_id = f.id JOIN money m ON m.fee_id = f.id
GROUP BY f.id, f.line_id, f.label, f.fee_minor, f.issue_on, m.minor, m.here_minor
ORDER BY f.issue_on, f.label;

-- name: ListPaymentsSinceRun :many
-- Payments of units with a late fee in this run that were entered after it was prepared, but had arrived before its day.
SELECT p.*, u.code AS unit_code FROM finance.billing_runs r JOIN finance.invoices i ON i.run_id = r.id AND i.late_fee_minor > 0
JOIN finance.payments p ON p.book_id = r.book_id AND p.unit_id = i.unit_id AND p.status = 'received' AND p.created_at > r.created_at AND p.received_on < i.issue_on
JOIN property.units u ON u.id = i.unit_id
WHERE r.id = @run_id ORDER BY u.code, p.number;

-- name: ListKnownReferences :many
-- References of an upload that are recorded already, so that every row with one can be named at once.
SELECT p.unit_id, p.method, lower(p.reference)::text AS reference FROM finance.payments p
WHERE p.money_account_id = @money_account_id AND p.status = 'received' AND lower(p.reference) = ANY(@references::text[]);

-- name: ListPaymentsLike :many
-- Payments that an upload may bring a second time: those on its days.
SELECT p.unit_id, p.received_on, p.amount_minor, p.method FROM finance.payments p
WHERE p.book_id = @book_id AND p.status = 'received' AND p.received_on = ANY(@days::date[]);

-- Bills for those who own no home, such as a shop. See ADR-0068.

-- name: ListPayers :many
SELECT p.id, p.name, p.kind, p.status,
    (SELECT COALESCE(sum(d.amount_minor), 0) FROM finance.payer_dues d WHERE d.payer_id = p.id AND d.removed_at IS NULL AND p.status = 'active'
        AND date_trunc('month', @today::date)::date BETWEEN d.first_month AND COALESCE(d.last_month, 'infinity'))::bigint AS monthly_minor,
    COALESCE(b.open_minor, 0)::bigint AS open_minor, COALESCE(b.overdue_minor, 0)::bigint AS overdue_minor
FROM finance.payers p LEFT JOIN LATERAL (
    SELECT sum(x.open_minor) AS open_minor, sum(x.open_minor) FILTER (WHERE x.due_on < @today::date) AS overdue_minor
    FROM finance.payer_bills x WHERE x.payer_id = p.id AND x.status = 'published' AND x.open_minor > 0) b ON true
WHERE p.book_id = @book_id ORDER BY p.status, lower(p.name);

-- name: GetPayer :one
SELECT * FROM finance.payers WHERE id = @id;

-- name: CreatePayer :one
INSERT INTO finance.payers (tenant_id, society_id, book_id, name, kind, contact, phone, email, address, tax_number, note)
VALUES (@tenant_id, @society_id, @book_id, @name, @kind, @contact, @phone, @email, @address, @tax_number, @note) RETURNING id;

-- name: UpdatePayer :execrows
UPDATE finance.payers SET name = @name, kind = @kind, contact = @contact, phone = @phone, email = @email, address = @address, tax_number = @tax_number,
    note = @note, status = @status, version = version + 1
WHERE id = @id AND version = @version;

-- name: ListPayerDues :many
SELECT sqlc.embed(d), a.name AS account_name,
    (SELECT max(r.month) FROM finance.payer_bill_lines l JOIN finance.payer_bills b ON b.id = l.bill_id JOIN finance.payer_runs r ON r.id = b.run_id
        WHERE l.due_id = d.id AND b.status IN ('draft', 'published'))::date AS billed_until
FROM finance.payer_dues d JOIN finance.accounts a ON a.id = d.account_id
WHERE d.payer_id = @payer_id AND d.removed_at IS NULL ORDER BY d.last_month DESC NULLS FIRST, lower(d.name), d.first_month DESC;

-- name: GetPayerDue :one
SELECT sqlc.embed(d), p.name AS payer_name,
    (SELECT max(r.month) FROM finance.payer_bill_lines l JOIN finance.payer_bills b ON b.id = l.bill_id JOIN finance.payer_runs r ON r.id = b.run_id
        WHERE l.due_id = d.id AND b.status IN ('draft', 'published'))::date AS billed_until,
    EXISTS (SELECT 1 FROM finance.payer_bill_lines l WHERE l.due_id = d.id) AS used
FROM finance.payer_dues d JOIN finance.payers p ON p.id = d.payer_id WHERE d.id = @id AND d.removed_at IS NULL;

-- name: CreatePayerDue :one
INSERT INTO finance.payer_dues (tenant_id, society_id, book_id, payer_id, name, account_id, amount_minor, tax_ids, first_month, last_month)
VALUES (@tenant_id, @society_id, @book_id, @payer_id, @name, @account_id, @amount_minor, @tax_ids, @first_month, @last_month) RETURNING id;

-- name: EndPayerDue :exec
UPDATE finance.payer_dues SET last_month = @last_month WHERE id = @id;

-- name: DeletePayerDue :exec
DELETE FROM finance.payer_dues WHERE id = @id;

-- name: HidePayerDue :exec
UPDATE finance.payer_dues SET removed_at = now() WHERE id = @id;

-- name: ListPayerDuesToBill :many
-- What is due for a month and on no bill yet. A bill that was cancelled can be written again.
SELECT d.id, d.payer_id, d.name, d.account_id, d.amount_minor, d.tax_ids, p.name AS payer_name, p.address, p.tax_number
FROM finance.payer_dues d JOIN finance.payers p ON p.id = d.payer_id AND p.status = 'active'
WHERE d.book_id = @book_id AND d.removed_at IS NULL AND @month::date BETWEEN d.first_month AND COALESCE(d.last_month, 'infinity')
    AND NOT EXISTS (SELECT 1 FROM finance.payer_bill_lines l JOIN finance.payer_bills b ON b.id = l.bill_id JOIN finance.payer_runs r ON r.id = b.run_id
        WHERE l.due_id = d.id AND r.month = @month::date AND b.status IN ('draft', 'published'))
ORDER BY lower(p.name), p.id, lower(d.name), d.id;

-- name: CreatePayerRun :one
INSERT INTO finance.payer_runs (tenant_id, society_id, book_id, month, title, created_by)
VALUES (@tenant_id, @society_id, @book_id, @month, @title, @created_by) RETURNING *;

-- name: GetPayerRun :one
SELECT sqlc.embed(r), c.display_name AS created_by_name FROM finance.payer_runs r JOIN identity.users c ON c.id = r.created_by WHERE r.id = @id;

-- name: ListPayerRuns :many
SELECT r.id, r.month, r.title, r.status, r.created_at, t.bills, t.total_minor, t.open_minor
FROM finance.payer_runs r, LATERAL (SELECT count(*) AS bills, COALESCE(sum(b.total_minor), 0)::bigint AS total_minor,
        COALESCE(sum(b.open_minor) FILTER (WHERE b.status = 'published'), 0)::bigint AS open_minor
    FROM finance.payer_bills b WHERE b.run_id = r.id AND b.status <> 'cancelled') t
WHERE r.book_id = @book_id AND r.status <> 'discarded' AND (r.created_at, r.id) < (@before_at, @before_id::uuid)
ORDER BY r.created_at DESC, r.id DESC LIMIT @row_limit;

-- name: MovePayerRun :execrows
UPDATE finance.payer_runs SET status = @to_status, published_by = sqlc.narg('published_by')::uuid,
    published_at = CASE WHEN sqlc.narg('published_by')::uuid IS NOT NULL THEN now() END
WHERE id = @id AND status = 'in_review';

-- name: DiscardPayerBills :exec
UPDATE finance.payer_bills SET status = 'discarded' WHERE run_id = @run_id AND status = 'draft';

-- name: CreatePayerBill :one
INSERT INTO finance.payer_bills (tenant_id, society_id, book_id, run_id, payer_id, bill_to, address, tax_number, issue_on, due_on, total_minor)
VALUES (@tenant_id, @society_id, @book_id, @run_id, @payer_id, @bill_to, @address, @tax_number, @issue_on, @due_on, @total_minor) RETURNING id;

-- name: AddPayerBillLines :exec
INSERT INTO finance.payer_bill_lines (tenant_id, society_id, book_id, bill_id, position, due_id, tax_id, account_id, description, amount_minor)
SELECT b.tenant_id, b.society_id, b.book_id, b.id, x.position, x.due_id, x.tax_id, x.account_id, x.description, x.amount_minor
FROM finance.payer_bills b, jsonb_to_recordset(@lines::jsonb)
    AS x (position smallint, due_id uuid, tax_id uuid, account_id uuid, description text, amount_minor bigint)
WHERE b.id = @bill_id;

-- name: ListPayerBillLines :many
SELECT l.id, COALESCE((SELECT sum(r.amount_minor) FROM finance.payer_correction_lines r JOIN finance.corrections c ON c.id = r.correction_id
        WHERE r.payer_bill_line_id = l.id AND c.status = 'approved'), 0)::bigint AS credited_minor, l.position, l.account_id, a.name AS account_name, l.description, l.amount_minor, l.tax_id FROM finance.payer_bill_lines l
JOIN finance.accounts a ON a.id = l.account_id WHERE l.bill_id = @bill_id ORDER BY l.position;

-- name: ListPayerBills :many
-- The bills of a run, or those of a payer, which then have the newest first.
SELECT b.id, b.payer_id, b.label, b.bill_to, b.issue_on, b.due_on, b.total_minor, b.credited_minor, b.paid_minor, b.open_minor, b.status, r.title
FROM finance.payer_bills b JOIN finance.payer_runs r ON r.id = b.run_id
WHERE b.run_id = sqlc.narg('run_id')::uuid OR b.payer_id = sqlc.narg('payer_id')::uuid AND b.status <> 'discarded'
ORDER BY CASE WHEN sqlc.narg('run_id')::uuid IS NULL THEN b.created_at END DESC, lower(b.bill_to), b.id LIMIT 500;

-- name: GetPayerBill :one
SELECT sqlc.embed(b), r.title, r.month FROM finance.payer_bills b JOIN finance.payer_runs r ON r.id = b.run_id WHERE b.id = @id;

-- name: PublishPayerBill :exec
UPDATE finance.payer_bills SET number = @number, status = 'published' WHERE id = @id AND status = 'draft';

-- name: CancelPayerBill :execrows
UPDATE finance.payer_bills SET status = 'cancelled' WHERE id = @id AND status = 'published' AND paid_minor = 0 AND credited_minor = 0;

-- name: PayPayerBill :execrows
-- A negative amount takes a payment back.
UPDATE finance.payer_bills SET paid_minor = paid_minor + @amount_minor WHERE id = @id AND status = 'published' AND paid_minor + @amount_minor BETWEEN 0 AND total_minor - credited_minor;

-- name: ReducePayerBill :execrows
-- Never below what was paid on it.
UPDATE finance.payer_bills SET credited_minor = credited_minor + @amount_minor WHERE id = @id AND status = 'published' AND open_minor >= @amount_minor;

-- name: AddPayerCorrectionLines :execrows
-- Only lines of the bill that the correction is about.
INSERT INTO finance.payer_correction_lines (correction_id, payer_bill_line_id, tenant_id, society_id, book_id, amount_minor)
SELECT c.id, l.id, c.tenant_id, c.society_id, c.book_id, x.amount_minor
FROM finance.corrections c, jsonb_to_recordset(@lines::jsonb) AS x (line_id uuid, amount_minor bigint), finance.payer_bill_lines l
WHERE c.id = @correction_id AND l.id = x.line_id AND l.bill_id = c.payer_bill_id;

-- name: ListPayerCorrectionLines :many
SELECT l.id, l.description, l.account_id, r.amount_minor FROM finance.payer_correction_lines r
JOIN finance.payer_bill_lines l ON l.id = r.payer_bill_line_id WHERE r.correction_id = @correction_id ORDER BY l.position;

-- name: ListPayerReductions :many
-- What took something off a bill, for whoever reads it.
SELECT c.id, c.number, c.amount_minor, c.reason, c.decided_at::timestamptz AS decided_at
FROM finance.corrections c WHERE c.payer_bill_id = @bill_id AND c.kind = 'payer_credit' AND c.status = 'approved' ORDER BY c.number;

-- name: CreatePayerLink :one
INSERT INTO finance.payer_links (tenant_id, society_id, book_id, payer_id, token_hash, created_by, expires_at)
VALUES (@tenant_id, @society_id, @book_id, @payer_id, @token_hash, @created_by, @expires_at) RETURNING id;

-- name: GetPayerLink :one
SELECT l.created_at, l.expires_at, l.last_opened_at, u.display_name AS created_by_name FROM finance.payer_links l JOIN identity.users u ON u.id = l.created_by
WHERE l.payer_id = @payer_id AND l.stopped_at IS NULL AND l.expires_at > now();

-- name: StopPayerLink :execrows
UPDATE finance.payer_links SET stopped_at = now() WHERE payer_id = @payer_id AND stopped_at IS NULL;

-- name: ListBillsForPayer :many
-- What a payer sees of their own bills, newest first.
SELECT b.id, b.label, b.issue_on, b.due_on, b.total_minor, b.credited_minor, b.paid_minor, b.open_minor, b.status, r.title
FROM finance.payer_bills b JOIN finance.payer_runs r ON r.id = b.run_id
WHERE b.payer_id = @payer_id AND b.status IN ('published', 'cancelled') ORDER BY b.issue_on DESC, b.number DESC LIMIT 200;

-- name: FindPayerLink :one
-- Only for a society that is in use and still has the accounts.
UPDATE finance.payer_links l SET last_opened_at = now()
FROM platform.societies s, platform.tenants t, platform.subscription_entitlements e
WHERE l.token_hash = @token_hash::bytea AND l.stopped_at IS NULL AND l.expires_at > now()
    AND s.id = l.society_id AND s.status IN ('onboarding', 'active') AND t.id = l.tenant_id AND t.status = 'active'
    AND e.tenant_id = l.tenant_id AND e.module = 'accounts'
RETURNING l.tenant_id, l.book_id, l.payer_id, l.expires_at, s.name AS society_name;

-- name: CreatePayerPayment :one
INSERT INTO finance.payer_payments (tenant_id, society_id, book_id, bill_id, number, money_account_id, method, reference, received_on, amount_minor, created_by)
VALUES (@tenant_id, @society_id, @book_id, @bill_id, @number, @money_account_id, @method, @reference, @received_on, @amount_minor, @created_by) RETURNING id;

-- name: GetPayerPayment :one
SELECT sqlc.embed(p), b.bill_to FROM finance.payer_payments p JOIN finance.payer_bills b ON b.id = p.bill_id WHERE p.id = @id;

-- name: ListPayerPayments :many
SELECT p.id, p.number, p.received_on, p.method, p.reference, p.amount_minor, p.status, a.name AS money_account, c.id AS correction_id
FROM finance.payer_payments p JOIN finance.money_accounts m ON m.id = p.money_account_id JOIN finance.accounts a ON a.id = m.account_id
LEFT JOIN finance.corrections c ON c.payer_payment_id = p.id AND c.status = 'pending'
WHERE p.bill_id = @bill_id ORDER BY p.number;

-- name: ReversePayerPayment :execrows
UPDATE finance.payer_payments SET status = 'reversed' WHERE id = @id AND status = 'received';

-- Money of the society that lies at a bank until a day. See ADR-0076.

-- name: CreateFixedDeposit :exec
INSERT INTO finance.fixed_deposits (id, tenant_id, society_id, book_id, bank, reference, account_id, amount_minor, starts_on, ends_on, expected_interest_minor, note, created_by)
VALUES (@id, @tenant_id, @society_id, @book_id, @bank, @reference, @account_id, @amount_minor, @starts_on, @ends_on, @expected_interest_minor, @note, @created_by);

-- name: AddFixedDepositStep :exec
INSERT INTO finance.fixed_deposit_steps (id, tenant_id, society_id, book_id, fixed_deposit_id, kind, happened_on, interest_minor, journal_id)
SELECT @id, d.tenant_id, d.society_id, d.book_id, d.id, @kind, @happened_on, @interest_minor, sqlc.narg('journal_id')::uuid
FROM finance.fixed_deposits d WHERE d.id = @fixed_deposit_id;

-- name: ListFixedDeposits :many
-- With an ID only that one, also when its entry was undone. The list leaves those out.
SELECT sqlc.embed(d), a.name AS account_name, u.display_name AS created_by_name,
    (CASE WHEN s.removed OR NOT s.placed THEN 'removed' WHEN s.placing THEN 'waiting' WHEN s.ending THEN 'ending' WHEN s.ended THEN 'ended' ELSE 'running' END)::text AS status,
    s.interest_minor
FROM finance.fixed_deposits d JOIN finance.accounts a ON a.id = d.account_id JOIN identity.users u ON u.id = d.created_by,
    LATERAL (SELECT COALESCE(bool_or(c.kind = 'removed'), false) AS removed, COALESCE(bool_or(c.kind = 'placed'), false) AS placed,
            COALESCE(bool_or(c.kind = 'placed' AND c.waiting), false) AS placing, COALESCE(bool_or(c.kind = 'ended' AND c.waiting), false) AS ending,
            COALESCE(bool_or(c.kind = 'ended'), false) AS ended, COALESCE(sum(c.interest_minor) FILTER (WHERE NOT c.waiting), 0)::bigint AS interest_minor
        FROM finance.counted_deposit_steps c WHERE c.fixed_deposit_id = d.id) s
WHERE (sqlc.narg('id')::uuid IS NOT NULL AND d.id = sqlc.narg('id')::uuid
    OR sqlc.narg('id')::uuid IS NULL AND d.book_id = sqlc.narg('book_id')::uuid AND s.placed AND NOT s.removed)
ORDER BY (s.ended AND NOT s.ending), CASE WHEN s.ended AND NOT s.ending THEN NULL ELSE d.ends_on END, d.ends_on DESC, d.id;

-- name: ListFixedDepositSteps :many
SELECT c.id, c.kind, c.happened_on, c.interest_minor, c.journal_id, c.waiting::boolean AS waiting, x.id AS correction_id
FROM finance.counted_deposit_steps c LEFT JOIN finance.corrections x ON x.journal_id = c.journal_id AND x.status = 'pending'
WHERE c.fixed_deposit_id = @fixed_deposit_id ORDER BY c.created_at;

-- name: FixedDepositOfStep :one
SELECT fixed_deposit_id FROM finance.fixed_deposit_steps WHERE id = @id;

-- name: StepHoldsOthers :one
-- Whether later steps rest on the one that this entry is about. Only placing the money carries others.
SELECT EXISTS (SELECT 1 FROM finance.fixed_deposit_steps s JOIN finance.counted_deposit_steps c ON c.fixed_deposit_id = s.fixed_deposit_id AND c.id <> s.id
    WHERE s.journal_id = @journal_id AND s.kind = 'placed');

-- name: SetStoreInBooks :exec
UPDATE finance.books SET store_by = sqlc.narg('store_by')::uuid, store_month = @store_month, version = version + 1 WHERE id = @id;

-- name: ListBooksToValue :many
-- Books whose store was not worked out for the month that ended last.
SELECT b.id, b.tenant_id, t.month FROM finance.books b JOIN platform.societies s ON s.id = b.society_id AND s.status NOT IN ('suspended', 'archived')
JOIN platform.tenants n ON n.id = b.tenant_id AND n.status NOT IN ('suspended', 'closed'),
    LATERAL (SELECT (date_trunc('month', now() AT TIME ZONE s.timezone) - interval '1 month')::date AS month) t
WHERE b.store_by IS NOT NULL AND (b.store_month IS NULL OR b.store_month < t.month);

-- name: MarkStoreValued :exec
UPDATE finance.books SET store_month = @month WHERE id = @id;

-- name: ValueOfStore :one
-- What was in the store at the end of a day, at the prices of now: what is there now without what moved since.
SELECT COALESCE(sum(round(x.held * p.price_minor)), 0)::bigint AS value_minor, count(*) FILTER (WHERE x.held > 0 AND p.price_minor IS NULL) AS without_price
FROM finance.books b JOIN platform.societies s ON s.id = b.society_id
JOIN maintenance.spare_parts p ON p.society_id = b.society_id AND p.club_id IS NOT DISTINCT FROM b.club_id,
    LATERAL (SELECT p.on_hand - COALESCE(sum(m.quantity), 0) AS held FROM maintenance.stock_movements m
        WHERE m.part_id = p.id AND m.created_at >= ((@until::date + 1)::timestamp AT TIME ZONE s.timezone)) x
WHERE b.id = @book_id;

-- name: BalanceOfPurpose :one
-- Posted entries until a day, debits above zero.
SELECT COALESCE(sum(l.debit_minor - l.credit_minor), 0)::bigint AS balance_minor
FROM finance.accounts a JOIN finance.journal_lines l ON l.account_id = a.id JOIN finance.journals j ON j.id = l.journal_id AND j.status = 'posted'
WHERE a.book_id = @book_id AND a.purpose = @purpose AND j.posted_on <= @until::date;
