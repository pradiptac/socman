-- Reports read what other modules wrote, and change nothing of it.

-- name: ReportDues :many
-- What units owe on a day, by how long it is overdue. Money that was paid ahead stands beside it.
SELECT u.code, COALESCE((SELECT string_agg(o.display_name, ', ' ORDER BY o.display_name) FROM property.unit_owners o WHERE o.unit_id = u.id), '')::text AS owners,
    i.not_due_minor, i.month_minor, i.two_months_minor, i.three_months_minor, i.older_minor, p.credit_minor
FROM property.units u,
    LATERAL (SELECT
            COALESCE(sum(i.open_minor) FILTER (WHERE i.due_on >= @today::date), 0)::bigint AS not_due_minor,
            COALESCE(sum(i.open_minor) FILTER (WHERE @today::date - i.due_on BETWEEN 1 AND 30), 0)::bigint AS month_minor,
            COALESCE(sum(i.open_minor) FILTER (WHERE @today::date - i.due_on BETWEEN 31 AND 60), 0)::bigint AS two_months_minor,
            COALESCE(sum(i.open_minor) FILTER (WHERE @today::date - i.due_on BETWEEN 61 AND 90), 0)::bigint AS three_months_minor,
            COALESCE(sum(i.open_minor) FILTER (WHERE @today::date - i.due_on > 90), 0)::bigint AS older_minor
        FROM finance.invoices i WHERE i.book_id = @book_id AND i.unit_id = u.id AND i.status = 'published' AND i.open_minor > 0) i,
    LATERAL (SELECT COALESCE(sum(p.amount_minor - p.allocated_minor - p.refunded_minor), 0)::bigint AS credit_minor
        FROM finance.payments p WHERE p.book_id = @book_id AND p.unit_id = u.id AND p.status = 'received') p
WHERE u.society_id = @society_id AND (i.not_due_minor + i.month_minor + i.two_months_minor + i.three_months_minor + i.older_minor > 0 OR p.credit_minor > 0)
ORDER BY u.code;

-- name: ReportCollection :many
-- Month by month, what was billed and what came in.
SELECT m.month::date AS month, b.bills, b.billed_minor, p.payments, p.bank_minor, p.upi_minor, p.cheque_minor, p.cash_minor, p.other_minor
FROM generate_series(date_trunc('month', @from_day::date), @until_day::date, interval '1 month') AS m (month),
    LATERAL (SELECT count(*) AS bills, COALESCE(sum(i.total_minor - i.credited_minor), 0)::bigint AS billed_minor FROM finance.invoices i
        WHERE i.book_id = @book_id AND i.status = 'published' AND date_trunc('month', i.issue_on) = m.month AND i.issue_on BETWEEN @from_day AND @until_day) b,
    LATERAL (SELECT count(*) AS payments,
            COALESCE(sum(p.amount_minor - p.refunded_minor) FILTER (WHERE p.method = 'transfer'), 0)::bigint AS bank_minor,
            COALESCE(sum(p.amount_minor - p.refunded_minor) FILTER (WHERE p.method = 'upi'), 0)::bigint AS upi_minor,
            COALESCE(sum(p.amount_minor - p.refunded_minor) FILTER (WHERE p.method = 'cheque'), 0)::bigint AS cheque_minor,
            COALESCE(sum(p.amount_minor - p.refunded_minor) FILTER (WHERE p.method = 'cash'), 0)::bigint AS cash_minor,
            COALESCE(sum(p.amount_minor - p.refunded_minor) FILTER (WHERE p.method = 'other'), 0)::bigint AS other_minor
        FROM finance.payments p WHERE p.book_id = @book_id AND p.status = 'received' AND date_trunc('month', p.received_on) = m.month
            AND p.received_on BETWEEN @from_day AND @until_day) p
ORDER BY m.month;

-- name: ReportVendorPayments :many
SELECT p.paid_on, v.name AS vendor, i.vendor_number, i.description, a.name AS account, p.method, p.reference,
    (CASE p.kind WHEN 'undo' THEN -p.amount_minor ELSE p.amount_minor END)::bigint AS amount_minor
FROM procurement.vendor_payments p
JOIN procurement.vendor_invoices i ON i.id = p.invoice_id
JOIN procurement.vendors v ON v.id = i.vendor_id
JOIN finance.accounts a ON a.id = i.account_id
WHERE p.book_id = @book_id AND p.paid_on BETWEEN @from_day AND @until_day
ORDER BY p.paid_on, p.created_at;

-- name: ReportVisitors :many
-- Day by day, how many came in and for what. It counts, and names nobody.
WITH came AS (
    SELECT (v.entered_at AT TIME ZONE @timezone::text)::date AS day, count(*) FILTER (WHERE v.purpose = 'guest') AS guests,
        count(*) FILTER (WHERE v.purpose = 'delivery') AS deliveries, count(*) FILTER (WHERE v.purpose = 'service') AS services,
        count(*) FILTER (WHERE v.purpose = 'helper') AS helpers, count(*) FILTER (WHERE v.purpose NOT IN ('guest', 'delivery', 'service', 'helper')) AS others,
        sum(v.party_size) AS people, count(*) FILTER (WHERE v.kind = 'override') AS without_answer
    FROM security.visits v WHERE v.society_id = @society_id
        AND v.entered_at >= @from_day::date::timestamp AT TIME ZONE @timezone::text AND v.entered_at < (@until_day::date + 1)::timestamp AT TIME ZONE @timezone::text
    GROUP BY 1
), refused AS (
    SELECT (v.created_at AT TIME ZONE @timezone::text)::date AS day, count(*) AS refused
    FROM security.visits v WHERE v.society_id = @society_id AND v.status IN ('denied', 'turned_away')
        AND v.created_at >= @from_day::date::timestamp AT TIME ZONE @timezone::text AND v.created_at < (@until_day::date + 1)::timestamp AT TIME ZONE @timezone::text
    GROUP BY 1
)
SELECT d.day::date AS day, COALESCE(c.guests, 0)::bigint AS guests, COALESCE(c.deliveries, 0)::bigint AS deliveries, COALESCE(c.services, 0)::bigint AS services,
    COALESCE(c.helpers, 0)::bigint AS helpers, COALESCE(c.others, 0)::bigint AS others, COALESCE(c.people, 0)::bigint AS people,
    COALESCE(r.refused, 0)::bigint AS refused, COALESCE(c.without_answer, 0)::bigint AS without_answer
FROM generate_series(@from_day::date, @until_day::date, interval '1 day') AS d (day)
LEFT JOIN came c ON c.day = d.day::date LEFT JOIN refused r ON r.day = d.day::date
ORDER BY d.day;

-- name: ReportDeadlines :many
-- How the requests that came in during some time went, by team, kind or building. Planned work has no deadlines for an answer.
SELECT g.name, count(*) AS requests,
    count(*) FILTER (WHERE t.replied_at <= t.reply_due_at) AS answered_in_time,
    count(*) FILTER (WHERE COALESCE(t.replied_at, t.ended_at, now()) > t.reply_due_at) AS answered_late,
    count(*) FILTER (WHERE t.done_at <= t.resolve_due_at) AS done_in_time,
    count(*) FILTER (WHERE t.done_at > t.resolve_due_at) AS done_late,
    count(*) FILTER (WHERE t.done_at IS NULL AND t.ended_at IS NULL) AS still_open,
    count(*) FILTER (WHERE t.done_at IS NULL AND t.ended_at IS NULL AND t.resolve_due_at < now()) AS open_late,
    COALESCE(round(extract(epoch FROM avg(t.done_at - t.created_at)) / 60), 0)::bigint AS minutes_to_solve,
    COALESCE(round(avg(t.rating) * 10), 0)::bigint AS rating_tenths
FROM maintenance.tickets t
JOIN platform.societies s ON s.id = t.society_id
JOIN maintenance.categories c ON c.id = t.category_id
LEFT JOIN organization.departments d ON d.id = t.department_id
LEFT JOIN property.units u ON u.id = t.unit_id LEFT JOIN property.buildings b ON b.id = u.building_id,
    LATERAL (SELECT COALESCE(CASE @by_what::text WHEN 'kind' THEN c.name WHEN 'building' THEN b.name ELSE d.name END, '')::text AS name) g
WHERE t.society_id = @society_id AND t.kind = 'request'
    AND (t.created_at AT TIME ZONE s.timezone)::date BETWEEN @from_day::date AND @until_day::date
GROUP BY g.name ORDER BY g.name = '', g.name;

-- name: ReportAttendance :many
SELECT e.name, e.job_title, a.days, a.minutes, a.unfinished, l.leave_tenths
FROM hr.employees e,
    LATERAL (SELECT count(*) AS days, COALESCE(sum(a.minutes), 0)::bigint AS minutes, count(*) FILTER (WHERE a.unfinished) AS unfinished
        FROM hr.attendance_days a WHERE a.employee_id = e.id AND a.day BETWEEN @from_day::date AND @until_day::date) a,
    LATERAL (SELECT COALESCE(sum(CASE WHEN l.half_day THEN 5 ELSE 10 END), 0)::bigint AS leave_tenths
        FROM hr.leave_requests l, generate_series(GREATEST(l.first_day, @from_day::date), LEAST(l.last_day, @until_day::date), interval '1 day') AS x (day)
        WHERE l.employee_id = e.id AND l.status = 'approved' AND extract(dow FROM x.day)::smallint <> ALL (e.days_off)) l
WHERE e.society_id = @society_id AND e.club_id IS NOT DISTINCT FROM sqlc.narg('club_id')::uuid
    AND e.joined_on <= @until_day::date AND (e.left_on IS NULL OR e.left_on >= @from_day::date)
ORDER BY lower(e.name);

-- name: CreateExport :one
INSERT INTO reporting.exports (tenant_id, society_id, report, club_id, from_day, until_day, requested_by)
VALUES (@tenant_id, @society_id, @report, sqlc.narg('club_id'), @from_day, @until_day, @requested_by) RETURNING id;

-- name: GetExport :one
SELECT * FROM reporting.exports WHERE id = @id;

-- name: LanguageOfExport :one
SELECT u.language AS own, s.language AS society FROM reporting.exports x
JOIN identity.users u ON u.id = x.requested_by JOIN platform.societies s ON s.id = x.society_id WHERE x.id = @id;

-- name: ListExports :many
-- The newest files that a person asked for and can still get.
SELECT sqlc.embed(x), COALESCE((SELECT bool_or(e.dead_lettered_at IS NOT NULL) FROM integrations.outbox_events e
    WHERE e.aggregate_id = x.id AND e.event_type = 'reporting.export'), false)::boolean AS given_up
FROM reporting.exports x
WHERE x.society_id = @society_id AND x.requested_by = @requested_by AND x.status <> 'removed' AND x.created_at > now() - interval '7 days'
    AND (sqlc.narg('id')::uuid IS NULL OR x.id = sqlc.narg('id')::uuid)
ORDER BY x.created_at DESC LIMIT 20;

-- name: FinishExport :exec
UPDATE reporting.exports SET status = @status, file_name = sqlc.narg('file_name'), storage_key = sqlc.narg('storage_key'),
    line_count = sqlc.narg('line_count'), expires_at = sqlc.narg('expires_at'), finished_at = now()
WHERE id = @id;

-- name: LockExpiredExports :many
SELECT id, storage_key FROM reporting.exports WHERE status = 'ready' AND expires_at < now() ORDER BY expires_at LIMIT 100 FOR UPDATE SKIP LOCKED;

-- name: RemoveExport :exec
UPDATE reporting.exports SET status = 'removed', storage_key = NULL WHERE id = @id;

-- name: Subscribe :one
INSERT INTO reporting.subscriptions (tenant_id, society_id, user_id, report, club_id)
VALUES (@tenant_id, @society_id, @user_id, @report, sqlc.narg('club_id'))
ON CONFLICT DO NOTHING RETURNING id;

-- name: Unsubscribe :execrows
DELETE FROM reporting.subscriptions WHERE society_id = @society_id AND user_id = @user_id AND report = @report
    AND club_id IS NOT DISTINCT FROM sqlc.narg('club_id')::uuid;

-- name: GetSubscription :one
SELECT * FROM reporting.subscriptions WHERE id = @id;

-- name: ListSubscriptions :many
SELECT report, club_id FROM reporting.subscriptions WHERE society_id = @society_id AND user_id = @user_id;

-- name: BelongsHere :one
SELECT EXISTS (SELECT 1 FROM iam.user_contexts c JOIN identity.users u ON u.id = c.user_id AND u.status = 'active'
    WHERE c.user_id = @user_id::uuid AND c.society_id = @society_id::uuid)::boolean;

-- name: ListClubNames :many
SELECT id, name FROM club.clubs WHERE society_id = @society_id ORDER BY lower(name);

-- name: ReportTaxOnBills :many
-- Month by month, the tax that was added to bills, and what reductions took off again. Not a tax return.
WITH moved AS (
    SELECT i.issue_on AS day, l.tax_id, l.description, l.amount_minor AS added, 0::bigint AS taken, i.id AS invoice_id
    FROM finance.invoices i JOIN finance.invoice_lines l ON l.invoice_id = i.id AND l.kind = 'tax'
    WHERE i.book_id = @book_id AND i.status = 'published'
    UNION ALL
    SELECT b.issue_on, l.tax_id, l.description, l.amount_minor, 0, b.id
    FROM finance.payer_bills b JOIN finance.payer_bill_lines l ON l.bill_id = b.id AND l.tax_id IS NOT NULL
    WHERE b.book_id = @book_id AND b.status = 'published'
    UNION ALL
    SELECT j.posted_on, l.tax_id, l.description, 0, r.amount_minor, NULL
    FROM finance.corrections c JOIN finance.correction_lines r ON r.correction_id = c.id
    JOIN finance.invoice_lines l ON l.id = r.invoice_line_id AND l.kind = 'tax'
    JOIN finance.journals j ON j.source_type = 'correction' AND j.source_id = c.id
    WHERE c.book_id = @book_id AND c.status = 'approved'
    UNION ALL
    SELECT j.posted_on, l.tax_id, l.description, 0, r.amount_minor, NULL
    FROM finance.corrections c JOIN finance.payer_correction_lines r ON r.correction_id = c.id
    JOIN finance.payer_bill_lines l ON l.id = r.payer_bill_line_id AND l.tax_id IS NOT NULL
    JOIN finance.journals j ON j.source_type = 'correction' AND j.source_id = c.id
    WHERE c.book_id = @book_id AND c.status = 'approved'
)
SELECT date_trunc('month', m.day)::date AS month, COALESCE(t.name, m.description)::text AS tax, count(DISTINCT m.invoice_id) AS bills,
    sum(m.added)::bigint AS added_minor, sum(m.taken)::bigint AS taken_off_minor
FROM moved m LEFT JOIN finance.taxes t ON t.id = m.tax_id
WHERE m.day BETWEEN @from_day::date AND @until_day::date
GROUP BY 1, 2 ORDER BY 1, 2;

-- name: ReportWithheldTax :many
-- What was kept back from vendors for the tax office. A payment that was undone stands below zero.
SELECT p.paid_on, v.name AS vendor, v.tax_number, i.vendor_number, t.name AS tax, t.rate_basis_points,
    (CASE p.kind WHEN 'undo' THEN -p.amount_minor ELSE p.amount_minor END)::bigint AS amount_minor,
    (CASE p.kind WHEN 'undo' THEN -p.withheld_minor ELSE p.withheld_minor END)::bigint AS withheld_minor
FROM procurement.vendor_payments p JOIN finance.taxes t ON t.id = p.withheld_tax_id
JOIN procurement.vendor_invoices i ON i.id = p.invoice_id JOIN procurement.vendors v ON v.id = i.vendor_id
WHERE p.book_id = @book_id AND p.paid_on BETWEEN @from_day AND @until_day
ORDER BY p.paid_on, p.created_at;
