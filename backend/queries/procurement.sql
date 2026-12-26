-- name: ListPurchasingBooks :many
-- The books of a society and its clubs, with the limits that count for buying.
SELECT b.id, b.tenant_id, b.society_id, b.club_id, b.currency, COALESCE(c.name, s.name) AS name, sqlc.embed(r)
FROM finance.books b
JOIN procurement.rules r ON r.book_id = b.id
JOIN platform.societies s ON s.id = b.society_id
LEFT JOIN club.clubs c ON c.id = b.club_id
WHERE b.society_id = @society_id
ORDER BY b.club_id IS NOT NULL, lower(c.name);

-- name: PurchasingRules :one
SELECT * FROM procurement.rules WHERE book_id = @book_id;

-- name: SetPurchasingRules :one
-- Someone who read an older version changes nothing and gets no row.
INSERT INTO procurement.settings AS s (book_id, tenant_id, society_id, one_approval_minor, two_approvals_minor, quotations_above_minor, quotations_needed)
VALUES (@book_id, @tenant_id, @society_id, @one_approval_minor, @two_approvals_minor, @quotations_above_minor, @quotations_needed)
ON CONFLICT (book_id) DO UPDATE SET one_approval_minor = EXCLUDED.one_approval_minor, two_approvals_minor = EXCLUDED.two_approvals_minor,
    quotations_above_minor = EXCLUDED.quotations_above_minor, quotations_needed = EXCLUDED.quotations_needed, version = s.version + 1
WHERE s.version = @version::integer
RETURNING s.version;

-- name: ListSpendingAccounts :many
-- What something can be bought for: a cost, or something of value.
SELECT id, code, name, type FROM finance.accounts
WHERE book_id = @book_id AND status = 'active' AND type IN ('expense', 'asset') AND purpose IS NULL ORDER BY type DESC, code;

-- name: ListPassedResolutions :many
SELECT id, number::integer AS number, title FROM organization.resolutions
WHERE society_id = @society_id AND status IN ('approved', 'published') ORDER BY number DESC LIMIT 100;

-- name: NameOfBook :one
SELECT COALESCE(c.name, s.name)::text AS name FROM finance.books b
JOIN platform.societies s ON s.id = b.society_id
LEFT JOIN club.clubs c ON c.id = b.club_id
WHERE b.id = @id;

-- name: BudgetOf :one
-- How an account stands in the financial year of a day. An order can be left out of what is promised.
SELECT y.name AS year_name, g.amount_minor AS budget_minor,
    (SELECT COALESCE(sum(l.debit_minor - l.credit_minor), 0) FROM finance.ledger l
        WHERE l.account_id = @account_id AND l.posted_on BETWEEN y.starts_on AND y.ends_on)::bigint AS spent_minor,
    (SELECT COALESCE(sum(c.open_minor), 0) FROM procurement.commitments c
        WHERE c.account_id = @account_id AND c.order_id IS DISTINCT FROM sqlc.narg('except_order')::uuid)::bigint AS promised_minor
FROM finance.fiscal_years y
LEFT JOIN finance.budgets g ON g.fiscal_year_id = y.id AND g.account_id = @account_id
WHERE y.book_id = @book_id AND @day::date BETWEEN y.starts_on AND y.ends_on;

-- name: DayIsOpen :one
SELECT EXISTS (SELECT 1 FROM finance.periods p WHERE p.book_id = @book_id AND p.status = 'open' AND @day::date BETWEEN p.starts_on AND p.ends_on);

-- name: ListVendors :many
SELECT v.id, v.name, v.supplies, v.status, v.created_at,
    (SELECT COALESCE(sum(i.total_minor - i.paid_minor), 0) FROM procurement.vendor_invoices i WHERE i.vendor_id = v.id AND i.status = 'approved')::bigint AS owed_minor
FROM procurement.vendors v
WHERE v.book_id = @book_id AND (@status::text = '' OR v.status = @status)
    AND (@search::text = '' OR v.name ILIKE '%' || @search || '%' OR v.supplies ILIKE '%' || @search || '%')
    AND (v.created_at, v.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY v.created_at DESC, v.id DESC
LIMIT @row_limit;

-- name: ListVendorChoices :many
SELECT id, name, supplies FROM procurement.vendors WHERE book_id = @book_id AND status = 'approved' ORDER BY lower(name);

-- name: CreateVendor :one
INSERT INTO procurement.vendors (tenant_id, society_id, book_id, name, supplies, tax_number, address, email, phone, note, created_by)
VALUES (@tenant_id, @society_id, @book_id, @name, @supplies, @tax_number, @address, @email, @phone, @note, @created_by) RETURNING id;

-- name: GetVendor :one
SELECT sqlc.embed(v), u.display_name AS created_by_name,
    ARRAY(SELECT c.user_id FROM procurement.current_contacts c WHERE c.vendor_id = v.id)::uuid[] AS owners
FROM procurement.vendors v LEFT JOIN identity.users u ON u.id = v.created_by
WHERE v.id = @id;

-- name: UpdateVendor :execrows
UPDATE procurement.vendors SET name = @name, supplies = @supplies, tax_number = @tax_number, address = @address, email = @email, phone = @phone,
    note = @note, version = version + 1
WHERE id = @id AND version = @version;

-- name: MoveVendor :execrows
UPDATE procurement.vendors SET status = @status, reason = @reason, version = version + 1 WHERE id = @id AND status = ANY(@from_statuses::text[]);

-- name: ListVendorContacts :many
SELECT c.id, c.name, c.email, c.phone, c.user_id, u.status AS login_status FROM procurement.vendor_contacts c
LEFT JOIN identity.users u ON u.id = c.user_id
WHERE c.vendor_id = @vendor_id AND c.removed_at IS NULL ORDER BY c.created_at;

-- name: AddVendorContact :one
INSERT INTO procurement.vendor_contacts (tenant_id, society_id, book_id, vendor_id, name, email, phone)
VALUES (@tenant_id, @society_id, @book_id, @vendor_id, @name, @email, @phone) RETURNING id;

-- name: GetVendorContact :one
SELECT sqlc.embed(c), u.status AS login_status FROM procurement.vendor_contacts c
LEFT JOIN identity.users u ON u.id = c.user_id WHERE c.id = @id;

-- name: SetVendorContactLogin :exec
UPDATE procurement.vendor_contacts SET user_id = @user_id WHERE id = @id;

-- name: RemoveVendorContact :execrows
UPDATE procurement.vendor_contacts SET removed_at = now() WHERE id = @id AND removed_at IS NULL;

-- name: VendorLogins :many
-- Who is told about something of a vendor.
SELECT user_id::uuid AS user_id FROM procurement.current_contacts WHERE vendor_id = @vendor_id;

-- name: ListVendorDocuments :many
SELECT d.id, d.kind, d.title, d.expires_on, f.file_name FROM procurement.vendor_documents d
LEFT JOIN documents.files f ON f.id = d.file_id
WHERE d.vendor_id = @vendor_id AND d.removed_at IS NULL ORDER BY d.created_at DESC;

-- name: AddVendorDocument :one
INSERT INTO procurement.vendor_documents (tenant_id, society_id, book_id, vendor_id, kind, title, expires_on, added_by)
VALUES (@tenant_id, @society_id, @book_id, @vendor_id, @kind, @title, @expires_on, @added_by) RETURNING id;

-- name: GetVendorDocument :one
SELECT * FROM procurement.vendor_documents WHERE id = @id;

-- name: SetVendorDocumentFile :exec
UPDATE procurement.vendor_documents SET file_id = @file_id WHERE id = @id;

-- name: RemoveVendorDocument :execrows
UPDATE procurement.vendor_documents SET removed_at = now() WHERE id = @id AND removed_at IS NULL;

-- name: ListVendorBankDetails :many
SELECT d.id, d.holder, d.bank_name, d.bank_code, d.ending, d.status, d.created_at, d.created_by, (d.proof_file_id IS NOT NULL)::boolean AS has_proof,
    u.display_name AS created_by_name
FROM procurement.vendor_bank_details d LEFT JOIN identity.users u ON u.id = d.created_by
WHERE d.vendor_id = @vendor_id AND d.status IN ('waiting', 'approved') ORDER BY d.status;

-- name: AddVendorBankDetails :one
INSERT INTO procurement.vendor_bank_details (id, tenant_id, society_id, book_id, vendor_id, holder, bank_name, bank_code, account_sealed, ending, created_by)
VALUES (@id, @tenant_id, @society_id, @book_id, @vendor_id, @holder, @bank_name, @bank_code, @account_sealed, @ending, @created_by) RETURNING id;

-- name: GetVendorBankDetails :one
SELECT * FROM procurement.vendor_bank_details WHERE id = @id;

-- name: BankDetailsOfVendor :one
SELECT * FROM procurement.vendor_bank_details WHERE vendor_id = @vendor_id AND status = @status;

-- name: SetVendorBankProof :exec
UPDATE procurement.vendor_bank_details SET proof_file_id = @proof_file_id WHERE id = @id;

-- name: MoveVendorBankDetails :execrows
UPDATE procurement.vendor_bank_details SET status = @status WHERE id = @id AND status = @from_status;

-- name: ReplaceVendorBankDetails :exec
UPDATE procurement.vendor_bank_details SET status = 'replaced' WHERE vendor_id = @vendor_id AND status = 'approved';

-- name: VendorPerformance :one
SELECT count(*) FILTER (WHERE o.status = 'received') AS received,
    count(*) FILTER (WHERE o.status = 'received' AND (o.received_at AT TIME ZONE s.timezone)::date <= o.deliver_by) AS on_time,
    count(o.rating) AS ratings, COALESCE(avg(o.rating), 0)::float8 AS average_rating,
    (SELECT count(*) FROM procurement.quotation_invitations i WHERE i.vendor_id = @vendor_id) AS invited,
    (SELECT count(*) FROM procurement.quotations t WHERE t.vendor_id = @vendor_id) AS quoted
FROM procurement.purchase_orders o JOIN platform.societies s ON s.id = o.society_id WHERE o.vendor_id = @vendor_id;

-- name: VendorBalances :many
-- What each vendor billed and was paid between two days, and is owed now.
SELECT v.id, v.name, b.billed_minor, p.paid_minor, b.owed_minor
FROM procurement.vendors v,
    LATERAL (SELECT COALESCE(sum(i.total_minor) FILTER (WHERE i.billed_on BETWEEN @from_day::date AND @until_day::date), 0)::bigint AS billed_minor,
            COALESCE(sum(i.total_minor - i.paid_minor), 0)::bigint AS owed_minor
        FROM procurement.vendor_invoices i WHERE i.vendor_id = v.id AND i.status = 'approved') b,
    LATERAL (SELECT COALESCE(sum(CASE y.kind WHEN 'undo' THEN -y.amount_minor ELSE y.amount_minor END), 0)::bigint AS paid_minor
        FROM procurement.vendor_payments y JOIN procurement.vendor_invoices i ON i.id = y.invoice_id
        WHERE i.vendor_id = v.id AND y.paid_on BETWEEN @from_day::date AND @until_day::date) p
WHERE v.book_id = @book_id AND (b.billed_minor <> 0 OR b.owed_minor <> 0 OR p.paid_minor <> 0)
ORDER BY b.owed_minor DESC, lower(v.name);

-- name: ListVendorContracts :many
-- Those that end soonest first. A vendor narrows it to their own.
SELECT c.id, c.number, c.title, c.starts_on, c.ends_on, c.value_minor, c.status, c.ended_on, v.name AS vendor_name, v.id AS vendor_id,
    EXISTS (SELECT 1 FROM procurement.contracts n WHERE n.renews_id = c.id AND n.status = 'approved') AS renewed,
    (SELECT COALESCE(sum(i.total_minor), 0) FROM procurement.vendor_invoices i WHERE i.contract_id = c.id AND i.status = 'approved')::bigint AS billed_minor
FROM procurement.contracts c JOIN procurement.vendors v ON v.id = c.vendor_id
WHERE c.book_id = @book_id AND (sqlc.narg('vendor_id')::uuid IS NULL OR c.vendor_id = sqlc.narg('vendor_id')::uuid)
    AND (NOT @approved_only::boolean OR c.status IN ('approved', 'ended'))
ORDER BY c.status NOT IN ('waiting', 'approved'), c.ends_on, c.number LIMIT 500;

-- name: CreateVendorContract :one
INSERT INTO procurement.contracts (tenant_id, society_id, book_id, vendor_id, number, title, terms, starts_on, ends_on, value_minor, account_id,
    reminder_days, renews_id, resolution_id, approvals_needed, created_by)
VALUES (@tenant_id, @society_id, @book_id, @vendor_id, @number, @title, @terms, @starts_on, @ends_on, @value_minor, @account_id,
    @reminder_days, @renews_id, @resolution_id, @approvals_needed, @created_by) RETURNING *;

-- name: GetVendorContract :one
SELECT sqlc.embed(c), v.name AS vendor_name, a.name AS account_name, u.display_name AS created_by_name, f.file_name, r.number AS resolution_number,
    r.title AS resolution_title, o.number AS renews_number, n.id AS renewed_by_id,
    (SELECT COALESCE(sum(i.total_minor), 0) FROM procurement.vendor_invoices i WHERE i.contract_id = c.id AND i.status = 'approved')::bigint AS billed_minor
FROM procurement.contracts c
JOIN procurement.vendors v ON v.id = c.vendor_id
JOIN finance.accounts a ON a.id = c.account_id
LEFT JOIN identity.users u ON u.id = c.created_by
LEFT JOIN documents.files f ON f.id = c.file_id
LEFT JOIN organization.resolutions r ON r.id = c.resolution_id
LEFT JOIN procurement.contracts o ON o.id = c.renews_id
LEFT JOIN procurement.contracts n ON n.renews_id = c.id AND n.status IN ('waiting', 'approved')
WHERE c.id = @id;

-- name: MoveVendorContract :execrows
UPDATE procurement.contracts SET status = @status, reason = @reason, ended_on = @ended_on, version = version + 1 WHERE id = @id AND status = @from_status;

-- name: SetVendorContractFile :exec
UPDATE procurement.contracts SET file_id = @file_id WHERE id = @id;

-- name: ListRequisitions :many
-- Someone who may only see their own passes their ID.
SELECT r.id, r.number, r.title, r.needed_by, r.estimate_minor, r.status, r.created_at, u.display_name AS created_by_name,
    o.id AS order_id, o.status AS order_status, q.status AS request_status
FROM procurement.purchase_requisitions r
LEFT JOIN identity.users u ON u.id = r.created_by
LEFT JOIN procurement.purchase_orders o ON o.requisition_id = r.id AND o.status IN ('waiting', 'approved', 'received')
LEFT JOIN procurement.quotation_requests q ON q.requisition_id = r.id AND q.status <> 'cancelled'
WHERE r.book_id = @book_id AND (sqlc.narg('created_by')::uuid IS NULL OR r.created_by = sqlc.narg('created_by')::uuid)
    AND (NOT @open_only::boolean OR r.status IN ('requested', 'accepted') AND o.id IS NULL)
    AND (r.created_at, r.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY r.created_at DESC, r.id DESC
LIMIT @row_limit;

-- name: CreateRequisition :one
INSERT INTO procurement.purchase_requisitions (tenant_id, society_id, book_id, number, title, reason, needed_by, account_id, ticket_id, estimate_minor, created_by)
VALUES (@tenant_id, @society_id, @book_id, @number, @title, @reason, @needed_by, @account_id, @ticket_id, @estimate_minor, @created_by) RETURNING *;

-- name: AddRequisitionItem :exec
INSERT INTO procurement.requisition_items (tenant_id, society_id, book_id, requisition_id, position, description, unit, quantity, estimate_minor, part_id)
VALUES (@tenant_id, @society_id, @book_id, @requisition_id, @position, @description, @unit, @quantity, @estimate_minor, @part_id);

-- name: GetRequisition :one
SELECT sqlc.embed(r), u.display_name AS created_by_name, d.display_name AS decided_by_name, a.name AS account_name, t.number AS ticket_number
FROM procurement.purchase_requisitions r
LEFT JOIN identity.users u ON u.id = r.created_by
LEFT JOIN identity.users d ON d.id = r.decided_by
LEFT JOIN finance.accounts a ON a.id = r.account_id
LEFT JOIN maintenance.tickets t ON t.id = r.ticket_id
WHERE r.id = @id;

-- name: ListRequisitionItems :many
SELECT * FROM procurement.requisition_items WHERE requisition_id = @requisition_id ORDER BY position;

-- name: DecideRequisition :execrows
UPDATE procurement.purchase_requisitions SET status = @status, decided_by = @decided_by, decided_at = now(), decision_note = @decision_note, version = version + 1
WHERE id = @id AND status = ANY(@from_statuses::text[]);

-- name: CreateQuotationRequest :one
INSERT INTO procurement.quotation_requests (tenant_id, society_id, book_id, requisition_id, note, closes_at, created_by)
VALUES (@tenant_id, @society_id, @book_id, @requisition_id, @note, @closes_at, @created_by) RETURNING *;

-- name: QuotationRequestOf :one
SELECT * FROM procurement.quotation_requests WHERE requisition_id = @requisition_id AND status <> 'cancelled';

-- name: GetQuotationRequest :one
SELECT * FROM procurement.quotation_requests WHERE id = @id;

-- name: MoveQuotationRequest :execrows
UPDATE procurement.quotation_requests SET status = @status WHERE id = @id AND status = 'open';

-- name: InviteToQuote :one
INSERT INTO procurement.quotation_invitations (tenant_id, society_id, book_id, request_id, vendor_id)
VALUES (@tenant_id, @society_id, @book_id, @request_id, @vendor_id) ON CONFLICT (request_id, vendor_id) DO NOTHING RETURNING id;

-- name: ListInvitations :many
SELECT i.id, i.vendor_id, v.name AS vendor_name, i.declined_at,
    EXISTS (SELECT 1 FROM procurement.current_contacts c WHERE c.vendor_id = v.id) AS has_login,
    t.id AS quotation_id, t.other_minor, t.total_minor, t.delivery_days, t.valid_until, t.terms, t.by_vendor, t.file_id, t.revision, t.updated_at
FROM procurement.quotation_invitations i
JOIN procurement.vendors v ON v.id = i.vendor_id
LEFT JOIN procurement.quotations t ON t.request_id = i.request_id AND t.vendor_id = i.vendor_id
WHERE i.request_id = @request_id ORDER BY i.created_at;

-- name: GetInvitation :one
SELECT sqlc.embed(i), sqlc.embed(r), q.title, q.number, q.needed_by, t.id AS quotation_id
FROM procurement.quotation_invitations i
JOIN procurement.quotation_requests r ON r.id = i.request_id
JOIN procurement.purchase_requisitions q ON q.id = r.requisition_id
LEFT JOIN procurement.quotations t ON t.request_id = i.request_id AND t.vendor_id = i.vendor_id
WHERE i.id = @id;

-- name: InvitationOf :one
SELECT id FROM procurement.quotation_invitations WHERE request_id = @request_id AND vendor_id = @vendor_id;

-- name: DeclineToQuote :execrows
UPDATE procurement.quotation_invitations SET declined_at = CASE WHEN @declined::boolean THEN now() END WHERE id = @id;

-- name: ListInvitationsOfVendor :many
SELECT i.id, q.number, q.title, r.closes_at, r.status, i.declined_at, t.total_minor, t.updated_at AS quoted_at,
    EXISTS (SELECT 1 FROM procurement.purchase_orders o WHERE o.quotation_id = t.id AND o.status IN ('approved', 'received')) AS won
FROM procurement.quotation_invitations i
JOIN procurement.quotation_requests r ON r.id = i.request_id
JOIN procurement.purchase_requisitions q ON q.id = r.requisition_id
LEFT JOIN procurement.quotations t ON t.request_id = i.request_id AND t.vendor_id = i.vendor_id
WHERE i.vendor_id = @vendor_id ORDER BY r.closes_at DESC LIMIT 100;

-- name: SaveQuotation :one
INSERT INTO procurement.quotations AS t (tenant_id, society_id, book_id, request_id, vendor_id, other_minor, total_minor, delivery_days, valid_until, terms, by_vendor, created_by)
VALUES (@tenant_id, @society_id, @book_id, @request_id, @vendor_id, @other_minor, @total_minor, @delivery_days, @valid_until, @terms, @by_vendor, @created_by)
ON CONFLICT (request_id, vendor_id) DO UPDATE SET other_minor = EXCLUDED.other_minor, total_minor = EXCLUDED.total_minor,
    delivery_days = EXCLUDED.delivery_days, valid_until = EXCLUDED.valid_until, terms = EXCLUDED.terms, by_vendor = EXCLUDED.by_vendor,
    created_by = EXCLUDED.created_by, updated_at = clock_timestamp(), revision = t.revision + 1
RETURNING *;

-- name: ClearQuotationItems :exec
DELETE FROM procurement.quotation_items WHERE quotation_id = @quotation_id;

-- name: AddQuotationItem :exec
INSERT INTO procurement.quotation_items (tenant_id, society_id, book_id, quotation_id, requisition_item_id, unit_price_minor, amount_minor)
VALUES (@tenant_id, @society_id, @book_id, @quotation_id, @requisition_item_id, @unit_price_minor, @amount_minor);

-- name: ListQuotationItems :many
SELECT * FROM procurement.quotation_items WHERE quotation_id = ANY(@quotation_ids::uuid[]);

-- name: GetQuotation :one
SELECT * FROM procurement.quotations WHERE id = @id;

-- name: SetQuotationFile :exec
UPDATE procurement.quotations SET file_id = @file_id WHERE id = @id;

-- name: CreatePurchaseOrder :one
INSERT INTO procurement.purchase_orders (tenant_id, society_id, book_id, number, requisition_id, vendor_id, quotation_id, account_id, other_minor,
    total_minor, deliver_by, terms, few_quotations_reason, choice_reason, resolution_id, approvals_needed, created_by)
VALUES (@tenant_id, @society_id, @book_id, @number, @requisition_id, @vendor_id, @quotation_id, @account_id, @other_minor,
    @total_minor, @deliver_by, @terms, @few_quotations_reason, @choice_reason, @resolution_id, @approvals_needed, @created_by) RETURNING *;

-- name: AddPurchaseOrderItem :exec
INSERT INTO procurement.purchase_order_items (tenant_id, society_id, book_id, order_id, position, description, unit, quantity, unit_price_minor, amount_minor, part_id)
VALUES (@tenant_id, @society_id, @book_id, @order_id, @position, @description, @unit, @quantity, @unit_price_minor, @amount_minor, @part_id);

-- name: ListPurchaseOrders :many
SELECT o.id, o.number, r.title, v.name AS vendor_name, o.total_minor, o.deliver_by, o.status, o.created_at
FROM procurement.purchase_orders o
JOIN procurement.purchase_requisitions r ON r.id = o.requisition_id
JOIN procurement.vendors v ON v.id = o.vendor_id
WHERE o.book_id = @book_id AND (sqlc.narg('requested_by')::uuid IS NULL OR r.created_by = sqlc.narg('requested_by')::uuid)
    AND (sqlc.narg('vendor_id')::uuid IS NULL OR o.vendor_id = sqlc.narg('vendor_id')::uuid)
    AND (NOT @open_only::boolean OR o.status IN ('waiting', 'approved'))
    AND (NOT @placed_only::boolean OR o.approved_at IS NOT NULL)
    AND (o.created_at, o.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY o.created_at DESC, o.id DESC
LIMIT @row_limit;

-- name: GetPurchaseOrder :one
SELECT sqlc.embed(o), r.title, r.number AS requisition_number, r.created_by AS requested_by, v.name AS vendor_name, a.name AS account_name,
    u.display_name AS created_by_name, x.number AS resolution_number, x.title AS resolution_title,
    (SELECT COALESCE(sum(i.total_minor), 0) FROM procurement.vendor_invoices i WHERE i.order_id = o.id AND i.status IN ('waiting', 'approved'))::bigint AS billed_minor
FROM procurement.purchase_orders o
JOIN procurement.purchase_requisitions r ON r.id = o.requisition_id
JOIN procurement.vendors v ON v.id = o.vendor_id
JOIN finance.accounts a ON a.id = o.account_id
LEFT JOIN identity.users u ON u.id = o.created_by
LEFT JOIN organization.resolutions x ON x.id = o.resolution_id
WHERE o.id = @id;

-- name: ListPurchaseOrderItems :many
SELECT * FROM procurement.purchase_order_items WHERE order_id = @order_id ORDER BY position;

-- name: MovePurchaseOrder :execrows
UPDATE procurement.purchase_orders SET status = @status, reason = @reason, version = version + 1,
    approved_at = CASE WHEN @status = 'approved' THEN now() ELSE approved_at END,
    received_at = CASE WHEN @status = 'received' THEN now() END
WHERE id = @id AND status = @from_status;

-- name: ConfirmPurchaseOrder :execrows
UPDATE procurement.purchase_orders SET confirmed_at = now() WHERE id = @id AND status = 'approved' AND confirmed_at IS NULL;

-- name: RatePurchaseOrder :execrows
UPDATE procurement.purchase_orders SET rating = @rating, rating_note = @rating_note WHERE id = @id AND status = 'received';

-- name: ReceiveOrderItem :one
UPDATE procurement.purchase_order_items SET received = received + round(@quantity::float8::numeric, 3)
WHERE id = @id AND order_id = @order_id RETURNING *;

-- name: OrderIsComplete :one
SELECT NOT EXISTS (SELECT 1 FROM procurement.purchase_order_items WHERE order_id = @order_id AND received < quantity);

-- name: CreateGoodsReceipt :one
INSERT INTO procurement.goods_receipts (tenant_id, society_id, book_id, order_id, received_on, note, received_by)
VALUES (@tenant_id, @society_id, @book_id, @order_id, @received_on, @note, @received_by) RETURNING id;

-- name: AddGoodsReceiptItem :exec
INSERT INTO procurement.goods_receipt_items (tenant_id, society_id, book_id, order_id, receipt_id, order_item_id, quantity)
VALUES (@tenant_id, @society_id, @book_id, @order_id, @receipt_id, @order_item_id, @quantity);

-- name: ListGoodsReceipts :many
SELECT g.id, g.received_on, g.note, u.display_name AS received_by_name,
    (SELECT COALESCE(jsonb_agg(jsonb_build_object('order_item_id', i.order_item_id, 'quantity', i.quantity)), '[]')
        FROM procurement.goods_receipt_items i WHERE i.receipt_id = g.id)::jsonb AS items
FROM procurement.goods_receipts g LEFT JOIN identity.users u ON u.id = g.received_by
WHERE g.order_id = @order_id ORDER BY g.created_at;

-- name: ListVendorBills :many
SELECT i.id, i.vendor_number, i.description, v.name AS vendor_name, i.billed_on, i.due_on, i.total_minor, i.paid_minor, i.status, i.created_at
FROM procurement.vendor_invoices i JOIN procurement.vendors v ON v.id = i.vendor_id
WHERE i.book_id = @book_id AND (sqlc.narg('vendor_id')::uuid IS NULL OR i.vendor_id = sqlc.narg('vendor_id')::uuid)
    AND (sqlc.narg('order_id')::uuid IS NULL OR i.order_id = sqlc.narg('order_id')::uuid)
    AND (sqlc.narg('contract_id')::uuid IS NULL OR i.contract_id = sqlc.narg('contract_id')::uuid)
    AND (NOT @open_only::boolean OR i.status = 'waiting' OR i.status = 'approved' AND i.paid_minor < i.total_minor)
    AND (i.created_at, i.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY i.created_at DESC, i.id DESC
LIMIT @row_limit;

-- name: CreateVendorBill :one
INSERT INTO procurement.vendor_invoices (tenant_id, society_id, book_id, vendor_id, order_id, contract_id, vendor_number, description, billed_on, due_on,
    account_id, total_minor, by_vendor, resolution_id, approvals_needed, created_by)
VALUES (@tenant_id, @society_id, @book_id, @vendor_id, @order_id, @contract_id, @vendor_number, @description, @billed_on, @due_on,
    @account_id, @total_minor, @by_vendor, @resolution_id, @approvals_needed, @created_by) RETURNING *;

-- name: GetVendorBill :one
SELECT sqlc.embed(i), v.name AS vendor_name, a.name AS account_name, u.display_name AS created_by_name, f.file_name, o.number AS order_number,
    c.number AS contract_number, r.number AS resolution_number, r.title AS resolution_title
FROM procurement.vendor_invoices i
JOIN procurement.vendors v ON v.id = i.vendor_id
JOIN finance.accounts a ON a.id = i.account_id
LEFT JOIN identity.users u ON u.id = i.created_by
LEFT JOIN documents.files f ON f.id = i.file_id
LEFT JOIN procurement.purchase_orders o ON o.id = i.order_id
LEFT JOIN procurement.contracts c ON c.id = i.contract_id
LEFT JOIN organization.resolutions r ON r.id = i.resolution_id
WHERE i.id = @id;

-- name: SetVendorBillFile :exec
UPDATE procurement.vendor_invoices SET file_id = @file_id WHERE id = @id;

-- name: MoveVendorBill :execrows
UPDATE procurement.vendor_invoices SET status = @status, reason = @reason, mismatch_reason = COALESCE(@mismatch_reason, mismatch_reason)
WHERE id = @id AND status = @from_status;

-- name: BilledElsewhere :one
-- What other bills for the same order or contract come to.
SELECT COALESCE(sum(total_minor), 0)::bigint AS total_minor FROM procurement.vendor_invoices
WHERE id <> @except_id AND (order_id = sqlc.narg('order_id')::uuid OR contract_id = sqlc.narg('contract_id')::uuid) AND status = ANY(@statuses::text[]);

-- name: AddVendorPayment :one
INSERT INTO procurement.vendor_payments (tenant_id, society_id, book_id, invoice_id, kind, paid_on, amount_minor, method, reference, money_account_id,
    bank_details_id, undoes_id, reason, withheld_minor, withheld_tax_id, created_by)
VALUES (@tenant_id, @society_id, @book_id, @invoice_id, @kind, @paid_on, @amount_minor, @method, @reference, @money_account_id,
    @bank_details_id, @undoes_id, @reason, @withheld_minor, @withheld_tax_id, @created_by) RETURNING id;

-- name: GetVendorPayment :one
SELECT * FROM procurement.vendor_payments WHERE id = @id;

-- name: ListVendorPayments :many
SELECT p.id, p.kind, p.paid_on, p.amount_minor, p.withheld_minor, p.method, p.reference, p.reason, p.undoes_id, p.created_by, u.display_name AS created_by_name, a.name AS money_account_name,
    d.ending AS bank_ending, EXISTS (SELECT 1 FROM procurement.vendor_payments x WHERE x.undoes_id = p.id) AS undone
FROM procurement.vendor_payments p
JOIN finance.money_accounts m ON m.id = p.money_account_id
JOIN finance.accounts a ON a.id = m.account_id
LEFT JOIN procurement.vendor_bank_details d ON d.id = p.bank_details_id
LEFT JOIN identity.users u ON u.id = p.created_by
WHERE p.invoice_id = @invoice_id ORDER BY p.created_at;

-- name: ListPortalVendors :many
-- The vendors that a login works for.
SELECT v.id, v.name, v.status, b.currency, COALESCE(c.name, s.name)::text AS buyer
FROM procurement.current_contacts x
JOIN procurement.vendors v ON v.id = x.vendor_id
JOIN finance.books b ON b.id = v.book_id
JOIN platform.societies s ON s.id = v.society_id
LEFT JOIN club.clubs c ON c.id = b.club_id
WHERE x.user_id = @user_id AND x.society_id = @society_id
ORDER BY c.name IS NOT NULL, lower(v.name);

-- name: LiveOrderOf :one
SELECT id FROM procurement.purchase_orders WHERE requisition_id = @requisition_id AND status IN ('waiting', 'approved', 'received');
