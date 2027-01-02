-- name: CheckData :many
-- What must always be true, and how often it is not. Read by `migrate check`, above all after a restore.
WITH held AS (
    SELECT a.book_id, a.purpose, COALESCE(sum(l.change_minor), 0)::bigint AS amount
    FROM finance.accounts a LEFT JOIN finance.ledger l ON l.account_id = a.id
    WHERE a.purpose IN ('dues', 'credit', 'vendors', 'deposits', 'payers') GROUP BY a.book_id, a.purpose
), used AS (
    SELECT payment_id, sum(amount_minor) AS amount FROM finance.allocations GROUP BY payment_id
), covered AS (
    SELECT invoice_id, sum(amount_minor) AS amount FROM finance.allocations GROUP BY invoice_id
), open_dues AS (
    SELECT book_id, sum(amount) AS amount FROM (
        SELECT book_id, open_minor AS amount FROM finance.invoices WHERE status = 'published'
        UNION ALL SELECT book_id, open_minor FROM club.bills) d GROUP BY book_id
), unused AS (
    SELECT book_id, sum(amount) AS amount FROM (
        SELECT book_id, amount_minor - allocated_minor - refunded_minor AS amount FROM finance.payments WHERE status = 'received'
        UNION ALL SELECT book_id, owed_back_minor FROM club.bills) c GROUP BY book_id
), owed AS (
    SELECT book_id, sum(total_minor - paid_minor) AS amount FROM procurement.vendor_invoices WHERE status = 'approved' GROUP BY book_id
), kept AS (
    SELECT book_id, sum(amount_minor - returned_minor - kept_minor) AS amount FROM finance.deposits WHERE status = 'received' GROUP BY book_id
), others AS (
    SELECT book_id, sum(open_minor) AS amount FROM finance.payer_bills WHERE status = 'published' GROUP BY book_id
), reduced AS (
    SELECT l.invoice_id, sum(r.amount_minor) AS amount FROM finance.correction_lines r
    JOIN finance.corrections c ON c.id = r.correction_id AND c.status = 'approved'
    JOIN finance.invoice_lines l ON l.id = r.invoice_line_id GROUP BY l.invoice_id
)
SELECT 'Ledger entries whose two sides differ'::text AS problem, count(*) AS found FROM (
    SELECT journal_id FROM finance.ledger GROUP BY journal_id HAVING sum(change_minor) <> 0) x
UNION ALL SELECT 'Bills whose total is not the sum of their lines', count(*) FROM (
    SELECT i.id FROM finance.invoices i LEFT JOIN finance.invoice_lines l ON l.invoice_id = i.id
    GROUP BY i.id HAVING i.total_minor <> COALESCE(sum(l.amount_minor), 0)) x
UNION ALL SELECT 'Bills that count more or less money than was used for them', count(*)
    FROM finance.invoices i LEFT JOIN covered c ON c.invoice_id = i.id WHERE i.paid_minor <> COALESCE(c.amount, 0)
UNION ALL SELECT 'Payments that count more or less money than was used from them', count(*)
    FROM finance.payments p LEFT JOIN used u ON u.payment_id = p.id WHERE p.allocated_minor <> COALESCE(u.amount, 0)
UNION ALL SELECT 'Books whose dues are not the sum of open bills', count(*)
    FROM held h LEFT JOIN open_dues o ON o.book_id = h.book_id WHERE h.purpose = 'dues' AND h.amount <> COALESCE(o.amount, 0)
UNION ALL SELECT 'Books whose credit is not the sum of unused payments', count(*)
    FROM held h LEFT JOIN unused o ON o.book_id = h.book_id WHERE h.purpose = 'credit' AND -h.amount <> COALESCE(o.amount, 0)
UNION ALL SELECT 'Books whose debt to vendors is not the sum of their open bills', count(*)
    FROM held h LEFT JOIN owed o ON o.book_id = h.book_id WHERE h.purpose = 'vendors' AND -h.amount <> COALESCE(o.amount, 0)
UNION ALL SELECT 'Books whose deposits are not the sum of what they still hold', count(*)
    FROM held h LEFT JOIN kept o ON o.book_id = h.book_id WHERE h.purpose = 'deposits' AND -h.amount <> COALESCE(o.amount, 0)
UNION ALL SELECT 'Books where others owe more or less than their open bills', count(*)
    FROM held h LEFT JOIN others o ON o.book_id = h.book_id WHERE h.purpose = 'payers' AND h.amount <> COALESCE(o.amount, 0)
UNION ALL SELECT 'Bills of others that count more or less money than was paid on them', count(*)
    FROM finance.payer_bills b WHERE b.paid_minor <> (SELECT COALESCE(sum(p.amount_minor), 0) FROM finance.payer_payments p WHERE p.bill_id = b.id AND p.status = 'received')
UNION ALL SELECT 'Bills that were reduced by more or less than was approved', count(*)
    FROM finance.invoices i LEFT JOIN reduced r ON r.invoice_id = i.id WHERE i.credited_minor <> COALESCE(r.amount, 0)
UNION ALL SELECT 'Bills of others that were reduced by more or less than was approved', count(*)
    FROM finance.payer_bills b WHERE b.credited_minor <> (SELECT COALESCE(sum(r.amount_minor), 0) FROM finance.payer_correction_lines r
        JOIN finance.corrections c ON c.id = r.correction_id AND c.status = 'approved' JOIN finance.payer_bill_lines l ON l.id = r.payer_bill_line_id WHERE l.bill_id = b.id)
UNION ALL SELECT 'Books with a gap in the numbers of their entries, bills or payments', count(*) FROM (
    SELECT book_id FROM finance.journals WHERE number IS NOT NULL GROUP BY book_id HAVING max(number) <> count(*)
    UNION ALL SELECT book_id FROM finance.invoices WHERE number IS NOT NULL GROUP BY book_id HAVING max(number) <> count(*)
    UNION ALL SELECT book_id FROM finance.payments GROUP BY book_id HAVING max(number) <> count(*)
    UNION ALL SELECT book_id FROM finance.payer_bills WHERE number IS NOT NULL GROUP BY book_id HAVING max(number) <> count(*)
    UNION ALL SELECT book_id FROM finance.payer_payments GROUP BY book_id HAVING max(number) <> count(*)) x
UNION ALL SELECT 'Spare parts whose stock is not the sum of what came and went', count(*) FROM (
    SELECT p.id FROM maintenance.spare_parts p LEFT JOIN maintenance.stock_movements m ON m.part_id = p.id
    GROUP BY p.id HAVING p.on_hand <> COALESCE(sum(m.quantity), 0)) x;

-- name: NewestRecord :one
-- The last thing that happened, which tells how much a restore lost.
SELECT max(occurred_at)::timestamptz FROM (
    SELECT max(occurred_at) AS occurred_at FROM audit.audit_events
    UNION ALL SELECT max(occurred_at) FROM audit.security_events
    UNION ALL SELECT max(occurred_at) FROM integrations.outbox_events) x;

-- name: ListStoredFiles :many
SELECT storage_key, size_bytes FROM documents.files WHERE storage_key > @after ORDER BY storage_key LIMIT 1000;
