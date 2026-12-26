-- Purchasing: vendors, contracts, requests, quotations, orders, deliveries, bills of vendors and budgets.
-- Staff: people who work here, their shifts, attendance, leave and monthly pay.
-- See ADR-0022 for approvals by amount, ADR-0023 for vendors, and ADR-0024 for staff.

CREATE SCHEMA procurement;
CREATE SCHEMA hr;
GRANT USAGE ON SCHEMA procurement, hr TO communityos_app;

-- Everything here belongs to a book, which is that of the society or of one club. So a club buys for itself.

-- What was not decided otherwise. The view "rules" below fills in for a book without a row.
CREATE TABLE procurement.settings (
    book_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    -- Up to this amount one person approves, up to the next two do, and above it takes a resolution as well.
    one_approval_minor bigint NOT NULL DEFAULT 1000000 CHECK (one_approval_minor >= 0),
    two_approvals_minor bigint NOT NULL DEFAULT 10000000,
    -- Above this amount so many quotations are needed, or a reason.
    quotations_above_minor bigint NOT NULL DEFAULT 2500000 CHECK (quotations_above_minor >= 0),
    quotations_needed smallint NOT NULL DEFAULT 3 CHECK (quotations_needed BETWEEN 2 AND 10),
    version integer NOT NULL DEFAULT 1,
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    CHECK (two_approvals_minor >= one_approval_minor)
);

CREATE VIEW procurement.rules WITH (security_invoker = true) AS
SELECT b.id AS book_id, COALESCE(s.one_approval_minor, 1000000) AS one_approval_minor, COALESCE(s.two_approvals_minor, 10000000) AS two_approvals_minor,
    COALESCE(s.quotations_above_minor, 2500000) AS quotations_above_minor, COALESCE(s.quotations_needed, 3::smallint) AS quotations_needed,
    COALESCE(s.version, 0) AS version
FROM finance.books b LEFT JOIN procurement.settings s ON s.book_id = b.id;

CREATE TABLE procurement.vendors (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    -- What they sell or do.
    supplies text NOT NULL CHECK (length(btrim(supplies)) > 0),
    tax_number text,
    address text,
    email text,
    phone text,
    note text,
    status text NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'approved', 'declined', 'blocked')),
    -- Why they were blocked.
    reason text,
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    CHECK (status <> 'blocked' OR length(btrim(reason)) > 0)
);
CREATE UNIQUE INDEX vendors_one_per_name ON procurement.vendors (book_id, lower(name)) WHERE status <> 'declined';

CREATE TABLE procurement.vendor_contacts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    vendor_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    email text,
    phone text,
    -- Their login. It shows them this vendor and nothing else.
    user_id uuid REFERENCES identity.users(id),
    removed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, vendor_id) REFERENCES procurement.vendors (tenant_id, book_id, id)
);
CREATE INDEX vendor_contacts_by_vendor ON procurement.vendor_contacts (vendor_id);
CREATE UNIQUE INDEX vendor_contacts_one_per_login ON procurement.vendor_contacts (vendor_id, user_id) WHERE removed_at IS NULL;
CREATE INDEX vendor_contacts_by_user ON procurement.vendor_contacts (user_id) WHERE removed_at IS NULL;

CREATE TABLE procurement.vendor_documents (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    vendor_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('registration', 'tax', 'licence', 'insurance', 'other')),
    title text NOT NULL CHECK (length(btrim(title)) > 0),
    expires_on date,
    file_id uuid,
    added_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    removed_at timestamptz,
    UNIQUE (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, vendor_id) REFERENCES procurement.vendors (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, file_id) REFERENCES documents.files (tenant_id, society_id, id)
);
CREATE INDEX vendor_documents_by_vendor ON procurement.vendor_documents (vendor_id);

-- Where a vendor is paid. New details are another row, which counts once someone else has approved it.
CREATE TABLE procurement.vendor_bank_details (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    vendor_id uuid NOT NULL,
    holder text NOT NULL CHECK (length(btrim(holder)) > 0),
    bank_name text NOT NULL CHECK (length(btrim(bank_name)) > 0),
    -- The code of the branch, such as an IFSC.
    bank_code text NOT NULL CHECK (length(btrim(bank_code)) > 0),
    -- Encrypted by the application. Nobody can read it back; whoever approves it types it again.
    account_sealed bytea NOT NULL,
    ending text NOT NULL CHECK (ending ~ '^[0-9A-Z]{4}$'),
    proof_file_id uuid,
    status text NOT NULL DEFAULT 'waiting' CHECK (status IN ('waiting', 'approved', 'declined', 'withdrawn', 'replaced')),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, vendor_id) REFERENCES procurement.vendors (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, proof_file_id) REFERENCES documents.files (tenant_id, society_id, id),
    CHECK (status <> 'approved' OR proof_file_id IS NOT NULL)
);
CREATE UNIQUE INDEX vendor_bank_details_one_each ON procurement.vendor_bank_details (vendor_id, status) WHERE status IN ('waiting', 'approved');

CREATE TABLE procurement.contracts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    vendor_id uuid NOT NULL,
    number integer NOT NULL,
    title text NOT NULL CHECK (length(btrim(title)) > 0),
    terms text,
    starts_on date NOT NULL,
    ends_on date NOT NULL,
    -- What it may cost in all.
    value_minor bigint NOT NULL CHECK (value_minor > 0),
    account_id uuid NOT NULL,
    reminder_days smallint NOT NULL DEFAULT 30 CHECK (reminder_days BETWEEN 1 AND 365),
    -- The contract that this one carries on.
    renews_id uuid,
    file_id uuid,
    resolution_id uuid,
    approvals_needed smallint NOT NULL CHECK (approvals_needed IN (1, 2)),
    status text NOT NULL DEFAULT 'waiting' CHECK (status IN ('waiting', 'approved', 'declined', 'withdrawn', 'ended')),
    ended_on date,
    reason text,
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, book_id, id),
    UNIQUE (book_id, number),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, vendor_id) REFERENCES procurement.vendors (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, account_id) REFERENCES finance.accounts (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, renews_id) REFERENCES procurement.contracts (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, file_id) REFERENCES documents.files (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, resolution_id) REFERENCES organization.resolutions (tenant_id, society_id, id),
    CHECK (ends_on >= starts_on),
    CHECK ((status = 'ended') = (ended_on IS NOT NULL))
);
CREATE INDEX contracts_by_vendor ON procurement.contracts (vendor_id);
CREATE UNIQUE INDEX contracts_one_renewal ON procurement.contracts (renews_id) WHERE status IN ('waiting', 'approved', 'ended');

-- What somebody needs. Purchasing takes it on or declines it, and then asks for prices.
CREATE TABLE procurement.purchase_requisitions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    number integer NOT NULL,
    title text NOT NULL CHECK (length(btrim(title)) > 0),
    reason text NOT NULL CHECK (length(btrim(reason)) > 0),
    needed_by date,
    account_id uuid,
    -- The maintenance request it is for.
    ticket_id uuid,
    estimate_minor bigint NOT NULL CHECK (estimate_minor >= 0),
    status text NOT NULL DEFAULT 'requested' CHECK (status IN ('requested', 'accepted', 'declined', 'withdrawn')),
    decided_by uuid REFERENCES identity.users(id),
    decided_at timestamptz,
    decision_note text,
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, book_id, id),
    UNIQUE (book_id, number),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, account_id) REFERENCES finance.accounts (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, ticket_id) REFERENCES maintenance.tickets (tenant_id, society_id, id),
    CHECK ((status = 'requested') = (decided_at IS NULL)),
    CHECK (status <> 'declined' OR length(btrim(decision_note)) > 0)
);
CREATE INDEX purchase_requisitions_by_book ON procurement.purchase_requisitions (book_id, created_at, id);

CREATE TABLE procurement.requisition_items (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    requisition_id uuid NOT NULL,
    position smallint NOT NULL,
    description text NOT NULL CHECK (length(btrim(description)) > 0),
    unit text NOT NULL CHECK (length(btrim(unit)) > 0),
    quantity numeric(12, 3) NOT NULL CHECK (quantity > 0),
    -- What the whole line may cost.
    estimate_minor bigint NOT NULL CHECK (estimate_minor >= 0),
    -- Something in the store. A delivery then goes into it.
    part_id uuid,
    UNIQUE (tenant_id, requisition_id, id),
    UNIQUE (requisition_id, position),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, requisition_id) REFERENCES procurement.purchase_requisitions (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, part_id) REFERENCES maintenance.spare_parts (tenant_id, society_id, id)
);

CREATE TABLE procurement.quotation_requests (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    requisition_id uuid NOT NULL,
    note text,
    -- Until then vendors can send and change their quotation, and nobody here sees the prices.
    closes_at timestamptz NOT NULL,
    status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'closed', 'cancelled')),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, book_id, id),
    UNIQUE (tenant_id, requisition_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, requisition_id) REFERENCES procurement.purchase_requisitions (tenant_id, book_id, id)
);
CREATE UNIQUE INDEX quotation_requests_one_each ON procurement.quotation_requests (requisition_id) WHERE status <> 'cancelled';

CREATE TABLE procurement.quotation_invitations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    request_id uuid NOT NULL,
    vendor_id uuid NOT NULL,
    -- They said that they will not quote.
    declined_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (request_id, vendor_id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, request_id) REFERENCES procurement.quotation_requests (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, vendor_id) REFERENCES procurement.vendors (tenant_id, book_id, id)
);
CREATE INDEX quotation_invitations_by_vendor ON procurement.quotation_invitations (vendor_id);

CREATE TABLE procurement.quotations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    request_id uuid NOT NULL,
    vendor_id uuid NOT NULL,
    -- Delivery, taxes and whatever else the prices do not include.
    other_minor bigint NOT NULL DEFAULT 0 CHECK (other_minor >= 0),
    total_minor bigint NOT NULL CHECK (total_minor > 0),
    delivery_days smallint CHECK (delivery_days BETWEEN 0 AND 730),
    valid_until date,
    terms text,
    -- False when someone here entered a quotation that came by letter or email.
    by_vendor boolean NOT NULL,
    file_id uuid,
    -- Grows with every change before the closing time.
    revision smallint NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (request_id, vendor_id),
    UNIQUE (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (request_id, vendor_id) REFERENCES procurement.quotation_invitations (request_id, vendor_id),
    FOREIGN KEY (tenant_id, book_id, request_id) REFERENCES procurement.quotation_requests (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, file_id) REFERENCES documents.files (tenant_id, society_id, id)
);

CREATE TABLE procurement.quotation_items (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    quotation_id uuid NOT NULL,
    requisition_item_id uuid NOT NULL REFERENCES procurement.requisition_items (id),
    unit_price_minor bigint NOT NULL CHECK (unit_price_minor >= 0),
    amount_minor bigint NOT NULL CHECK (amount_minor >= 0),
    UNIQUE (quotation_id, requisition_item_id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, quotation_id) REFERENCES procurement.quotations (tenant_id, book_id, id)
);

CREATE TABLE procurement.purchase_orders (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    number integer NOT NULL,
    requisition_id uuid NOT NULL,
    vendor_id uuid NOT NULL,
    quotation_id uuid,
    account_id uuid NOT NULL,
    other_minor bigint NOT NULL DEFAULT 0 CHECK (other_minor >= 0),
    total_minor bigint NOT NULL CHECK (total_minor > 0),
    deliver_by date NOT NULL,
    terms text,
    -- Why there are fewer quotations than needed, and why it is not the cheapest.
    few_quotations_reason text,
    choice_reason text,
    resolution_id uuid,
    approvals_needed smallint NOT NULL CHECK (approvals_needed IN (1, 2)),
    status text NOT NULL DEFAULT 'waiting' CHECK (status IN ('waiting', 'approved', 'received', 'declined', 'withdrawn', 'cancelled')),
    reason text,
    approved_at timestamptz,
    -- When the vendor said that they will deliver.
    confirmed_at timestamptz,
    received_at timestamptz,
    -- How well it went, once everything is here.
    rating smallint CHECK (rating BETWEEN 1 AND 5),
    rating_note text,
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, book_id, id),
    UNIQUE (book_id, number),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, requisition_id) REFERENCES procurement.purchase_requisitions (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, vendor_id) REFERENCES procurement.vendors (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, quotation_id) REFERENCES procurement.quotations (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, account_id) REFERENCES finance.accounts (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, resolution_id) REFERENCES organization.resolutions (tenant_id, society_id, id),
    CHECK ((status = 'received') = (received_at IS NOT NULL)),
    CHECK (status NOT IN ('approved', 'received') OR approved_at IS NOT NULL),
    CHECK (rating IS NULL OR status = 'received'),
    CHECK (status <> 'cancelled' OR length(btrim(reason)) > 0)
);
CREATE UNIQUE INDEX purchase_orders_one_each ON procurement.purchase_orders (requisition_id) WHERE status IN ('waiting', 'approved', 'received');
CREATE INDEX purchase_orders_by_book ON procurement.purchase_orders (book_id, created_at, id);
CREATE INDEX purchase_orders_by_vendor ON procurement.purchase_orders (vendor_id, created_at);
CREATE INDEX purchase_orders_by_account ON procurement.purchase_orders (account_id) WHERE status IN ('approved', 'received');

CREATE TABLE procurement.purchase_order_items (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    order_id uuid NOT NULL,
    position smallint NOT NULL,
    description text NOT NULL,
    unit text NOT NULL,
    quantity numeric(12, 3) NOT NULL CHECK (quantity > 0),
    unit_price_minor bigint NOT NULL CHECK (unit_price_minor >= 0),
    amount_minor bigint NOT NULL CHECK (amount_minor >= 0),
    received numeric(12, 3) NOT NULL DEFAULT 0,
    part_id uuid,
    UNIQUE (tenant_id, order_id, id),
    UNIQUE (order_id, position),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, order_id) REFERENCES procurement.purchase_orders (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, part_id) REFERENCES maintenance.spare_parts (tenant_id, society_id, id),
    CONSTRAINT purchase_order_items_not_overreceived CHECK (received BETWEEN 0 AND quantity)
);

CREATE TABLE procurement.goods_receipts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    order_id uuid NOT NULL,
    received_on date NOT NULL,
    note text,
    received_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, order_id, id),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, order_id) REFERENCES procurement.purchase_orders (tenant_id, book_id, id)
);
CREATE INDEX goods_receipts_by_order ON procurement.goods_receipts (order_id, created_at);

CREATE TABLE procurement.goods_receipt_items (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    order_id uuid NOT NULL,
    receipt_id uuid NOT NULL,
    order_item_id uuid NOT NULL,
    quantity numeric(12, 3) NOT NULL CHECK (quantity > 0),
    UNIQUE (receipt_id, order_item_id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, order_id, receipt_id) REFERENCES procurement.goods_receipts (tenant_id, order_id, id),
    FOREIGN KEY (tenant_id, order_id, order_item_id) REFERENCES procurement.purchase_order_items (tenant_id, order_id, id)
);

-- Bills that vendors send. An approved one is in the books, as something owed to the vendor.
CREATE TABLE procurement.vendor_invoices (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    vendor_id uuid NOT NULL,
    order_id uuid,
    contract_id uuid,
    -- The number on the bill.
    vendor_number text NOT NULL CHECK (length(btrim(vendor_number)) > 0),
    description text NOT NULL CHECK (length(btrim(description)) > 0),
    billed_on date NOT NULL,
    due_on date NOT NULL,
    account_id uuid NOT NULL,
    total_minor bigint NOT NULL CHECK (total_minor > 0),
    paid_minor bigint NOT NULL DEFAULT 0,
    file_id uuid,
    by_vendor boolean NOT NULL,
    resolution_id uuid,
    approvals_needed smallint NOT NULL CHECK (approvals_needed IN (1, 2)),
    -- Why it was approved although more was billed than has arrived.
    mismatch_reason text,
    status text NOT NULL DEFAULT 'waiting' CHECK (status IN ('waiting', 'approved', 'declined', 'withdrawn', 'cancelled')),
    reason text,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, vendor_id) REFERENCES procurement.vendors (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, order_id) REFERENCES procurement.purchase_orders (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, contract_id) REFERENCES procurement.contracts (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, account_id) REFERENCES finance.accounts (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, file_id) REFERENCES documents.files (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, resolution_id) REFERENCES organization.resolutions (tenant_id, society_id, id),
    CHECK (due_on >= billed_on),
    CHECK (num_nonnulls(order_id, contract_id) < 2),
    CONSTRAINT vendor_invoices_not_overpaid CHECK (paid_minor BETWEEN 0 AND total_minor),
    CHECK (paid_minor = 0 OR status = 'approved')
);
-- The same bill cannot be entered, and paid, twice.
CREATE UNIQUE INDEX vendor_invoices_one_each ON procurement.vendor_invoices (vendor_id, lower(vendor_number)) WHERE status IN ('waiting', 'approved');
CREATE INDEX vendor_invoices_by_book ON procurement.vendor_invoices (book_id, created_at, id);
CREATE INDEX vendor_invoices_by_order ON procurement.vendor_invoices (order_id);
CREATE INDEX vendor_invoices_by_contract ON procurement.vendor_invoices (contract_id);

CREATE TABLE procurement.vendor_payments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    invoice_id uuid NOT NULL,
    kind text NOT NULL DEFAULT 'payment' CHECK (kind IN ('payment', 'undo')),
    paid_on date NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    method text NOT NULL CHECK (method IN ('transfer', 'upi', 'cheque', 'cash', 'other')),
    reference text,
    money_account_id uuid NOT NULL,
    -- Which bank account a transfer went to.
    bank_details_id uuid,
    undoes_id uuid UNIQUE,
    reason text,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, invoice_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, invoice_id) REFERENCES procurement.vendor_invoices (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, money_account_id) REFERENCES finance.money_accounts (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, bank_details_id) REFERENCES procurement.vendor_bank_details (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, invoice_id, undoes_id) REFERENCES procurement.vendor_payments (tenant_id, invoice_id, id),
    CHECK ((kind = 'undo') = (undoes_id IS NOT NULL)),
    CHECK (kind = 'payment' OR length(btrim(reason)) > 0),
    CHECK (kind = 'undo' OR (method = 'transfer') = (bank_details_id IS NOT NULL))
);
CREATE INDEX vendor_payments_by_invoice ON procurement.vendor_payments (invoice_id, created_at);

-- Keeps what was paid on a bill true. The checks of the bill refuse what does not add up.
CREATE FUNCTION procurement.apply_payment() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF NEW.kind = 'undo' AND NOT EXISTS (SELECT 1 FROM procurement.vendor_payments p
        WHERE p.id = NEW.undoes_id AND p.kind = 'payment' AND p.amount_minor = NEW.amount_minor AND p.created_by <> NEW.created_by) THEN
        RAISE EXCEPTION 'only a whole payment that someone else entered can be undone' USING ERRCODE = 'check_violation';
    END IF;
    UPDATE procurement.vendor_invoices SET paid_minor = paid_minor + CASE NEW.kind WHEN 'undo' THEN -NEW.amount_minor ELSE NEW.amount_minor END
    WHERE id = NEW.invoice_id;
    RETURN NULL;
END
$$;
CREATE TRIGGER apply AFTER INSERT ON procurement.vendor_payments FOR EACH ROW EXECUTE FUNCTION procurement.apply_payment();

-- What was agreed stays as it was agreed. Only what happens to it afterwards changes.
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON procurement.purchase_orders FOR EACH ROW EXECUTE FUNCTION finance.keep_record(
    'status', 'reason', 'approved_at', 'confirmed_at', 'received_at', 'rating', 'rating_note', 'version');
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON procurement.purchase_order_items FOR EACH ROW EXECUTE FUNCTION finance.keep_record('received');
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON procurement.contracts FOR EACH ROW EXECUTE FUNCTION finance.keep_record(
    'status', 'ended_on', 'reason', 'file_id', 'reminder_days', 'version');
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON procurement.vendor_invoices FOR EACH ROW EXECUTE FUNCTION finance.keep_record(
    'status', 'reason', 'paid_minor', 'file_id', 'mismatch_reason');
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON procurement.vendor_bank_details FOR EACH ROW EXECUTE FUNCTION finance.keep_record('status', 'proof_file_id');
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['goods_receipts', 'goods_receipt_items', 'vendor_payments']
    LOOP
        EXECUTE format('CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON procurement.%I
            FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change()', t);
    END LOOP;
END
$$;

-- Which vendors a login works for today.
CREATE VIEW procurement.current_contacts WITH (security_invoker = true) AS
SELECT c.user_id, c.tenant_id, c.society_id, b.club_id, c.vendor_id
FROM procurement.vendor_contacts c
JOIN procurement.vendors v ON v.id = c.vendor_id AND v.status IN ('new', 'approved')
JOIN finance.books b ON b.id = c.book_id
WHERE c.user_id IS NOT NULL AND c.removed_at IS NULL;

-- How much of an account is promised to vendors by orders whose bills are not in the books yet. Once everything
-- has arrived, the first bill settles an order, also when it is lower.
CREATE VIEW procurement.commitments WITH (security_invoker = true) AS
SELECT o.book_id, o.account_id, o.id AS order_id, o.approved_at,
    CASE WHEN o.status = 'received' AND b.billed > 0 THEN 0 ELSE greatest(o.total_minor - b.billed, 0) END::bigint AS open_minor
FROM procurement.purchase_orders o,
    LATERAL (SELECT COALESCE(sum(i.total_minor), 0) AS billed FROM procurement.vendor_invoices i WHERE i.order_id = o.id AND i.status = 'approved') b
WHERE o.status IN ('approved', 'received');

-- What may be spent on an account in a financial year.
CREATE TABLE finance.budgets (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    fiscal_year_id uuid NOT NULL,
    account_id uuid NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor >= 0),
    updated_by uuid NOT NULL REFERENCES identity.users(id),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (fiscal_year_id, account_id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, fiscal_year_id) REFERENCES finance.fiscal_years (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, account_id) REFERENCES finance.accounts (tenant_id, book_id, id)
);

ALTER TABLE finance.counters DROP CONSTRAINT counters_kind_check;
ALTER TABLE finance.counters ADD CONSTRAINT counters_kind_check CHECK (kind IN ('journal', 'invoice', 'payment', 'expense', 'correction',
    'club_bill', 'club_receipt', 'contract', 'requisition', 'purchase_order'));
ALTER TABLE finance.journals DROP CONSTRAINT journals_source_type_check;
ALTER TABLE finance.journals ADD CONSTRAINT journals_source_type_check CHECK (source_type IN ('manual', 'invoice', 'payment', 'settlement',
    'expense', 'correction', 'club_bill', 'club_entry', 'vendor_bill', 'vendor_bill_cancelled', 'vendor_payment'));
ALTER TABLE finance.accounts DROP CONSTRAINT accounts_purpose_check, DROP CONSTRAINT accounts_check;
ALTER TABLE finance.accounts ADD CONSTRAINT accounts_purpose_check CHECK (purpose IN ('dues', 'credit', 'opening', 'late_fee', 'money',
    'membership', 'booking', 'event', 'restaurant', 'vendors'));
ALTER TABLE finance.accounts ADD CONSTRAINT accounts_check CHECK (purpose IS NULL OR type = CASE purpose WHEN 'dues' THEN 'asset' WHEN 'money' THEN 'asset'
    WHEN 'credit' THEN 'liability' WHEN 'vendors' THEN 'liability' WHEN 'opening' THEN 'equity' ELSE 'income' END);
-- Books that are open already get the account that approved bills go to, under the first number that is free.
INSERT INTO finance.accounts (tenant_id, society_id, book_id, code, name, type, purpose)
SELECT b.tenant_id, b.society_id, b.id, (SELECT min(n)::text FROM generate_series(2250, 2999) n
        WHERE NOT EXISTS (SELECT 1 FROM finance.accounts a WHERE a.book_id = b.id AND a.code = n::text)),
    CASE WHEN EXISTS (SELECT 1 FROM finance.accounts a WHERE a.book_id = b.id AND lower(a.name) = 'owed to vendors')
        THEN 'Owed to vendors (approved bills)' ELSE 'Owed to vendors' END, 'liability', 'vendors'
FROM finance.books b;

-- The store of a club is like that of the society: the restaurant keeps its food in it.
ALTER TABLE maintenance.spare_parts ADD COLUMN club_id uuid;
ALTER TABLE maintenance.spare_parts ADD CONSTRAINT spare_parts_club_fkey
    FOREIGN KEY (tenant_id, society_id, club_id) REFERENCES club.clubs (tenant_id, society_id, id);
DROP INDEX maintenance.spare_parts_one_per_name;
CREATE UNIQUE INDEX spare_parts_one_per_name ON maintenance.spare_parts (society_id, club_id, lower(name)) NULLS NOT DISTINCT;
ALTER TABLE maintenance.stock_movements ADD COLUMN goods_receipt_id uuid;
ALTER TABLE maintenance.stock_movements ADD CONSTRAINT stock_movements_receipt_fkey
    FOREIGN KEY (tenant_id, society_id, goods_receipt_id) REFERENCES procurement.goods_receipts (tenant_id, society_id, id);
ALTER TABLE maintenance.stock_movements DROP CONSTRAINT stock_movements_kind_check, DROP CONSTRAINT stock_movements_check;
-- "taken" is used for something that has no request, such as food.
ALTER TABLE maintenance.stock_movements ADD CONSTRAINT stock_movements_kind_check CHECK (kind IN ('received', 'used', 'returned', 'corrected', 'taken'));
ALTER TABLE maintenance.stock_movements ADD CONSTRAINT stock_movements_check CHECK (kind = 'corrected' OR (kind IN ('used', 'taken')) = (quantity < 0));

-- A team can belong to a club.
ALTER TABLE organization.departments ADD COLUMN club_id uuid;
ALTER TABLE organization.departments ADD CONSTRAINT departments_club_fkey
    FOREIGN KEY (tenant_id, society_id, club_id) REFERENCES club.clubs (tenant_id, society_id, id);

CREATE TABLE hr.employees (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    -- Null for staff of the society itself.
    club_id uuid,
    number integer NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    email text,
    phone text,
    job_title text NOT NULL CHECK (length(btrim(job_title)) > 0),
    kind text NOT NULL CHECK (kind IN ('full_time', 'part_time', 'contract')),
    department_id uuid,
    -- Who approves their leave and can enter their attendance.
    supervisor_id uuid,
    -- Weekdays on which they do not work. 0 is Sunday.
    days_off smallint[] NOT NULL DEFAULT '{0}' CHECK (days_off <@ '{0,1,2,3,4,5,6}'::smallint[] AND cardinality(days_off) < 7),
    joined_on date NOT NULL,
    -- Their last day.
    left_on date,
    left_reason text,
    -- Their login. What it shows them ends with their last day.
    user_id uuid REFERENCES identity.users(id),
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, society_id, id),
    UNIQUE (society_id, number),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    FOREIGN KEY (tenant_id, society_id, club_id) REFERENCES club.clubs (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, department_id) REFERENCES organization.departments (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, supervisor_id) REFERENCES hr.employees (tenant_id, society_id, id),
    CHECK (supervisor_id <> id),
    CHECK (left_on >= joined_on),
    CHECK ((left_on IS NULL) = (left_reason IS NULL))
);
CREATE UNIQUE INDEX employees_one_per_login ON hr.employees (society_id, club_id, user_id) NULLS NOT DISTINCT WHERE user_id IS NOT NULL AND left_on IS NULL;
CREATE INDEX employees_by_user ON hr.employees (user_id);
CREATE INDEX employees_by_supervisor ON hr.employees (supervisor_id);

-- What someone earns in a month, from a day on. The latest row for a day counts.
CREATE TABLE hr.pay_rates (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    employee_id uuid NOT NULL,
    from_on date NOT NULL,
    monthly_minor bigint NOT NULL CHECK (monthly_minor >= 0),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY (tenant_id, society_id, employee_id) REFERENCES hr.employees (tenant_id, society_id, id)
);
CREATE INDEX pay_rates_by_employee ON hr.pay_rates (employee_id, from_on DESC, created_at DESC);

CREATE TABLE hr.employee_documents (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    employee_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('contract', 'identity', 'police_check', 'licence', 'certificate', 'other')),
    title text NOT NULL CHECK (length(btrim(title)) > 0),
    expires_on date,
    file_id uuid,
    added_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    removed_at timestamptz,
    FOREIGN KEY (tenant_id, society_id, employee_id) REFERENCES hr.employees (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, file_id) REFERENCES documents.files (tenant_id, society_id, id)
);
CREATE INDEX employee_documents_by_employee ON hr.employee_documents (employee_id);

CREATE TABLE hr.shifts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    employee_id uuid NOT NULL,
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL,
    place text,
    cancelled_at timestamptz,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY (tenant_id, society_id, employee_id) REFERENCES hr.employees (tenant_id, society_id, id),
    CHECK (ends_at > starts_at AND ends_at <= starts_at + interval '24 hours'),
    CONSTRAINT shifts_do_not_overlap EXCLUDE USING gist (employee_id WITH =, tstzrange(starts_at, ends_at) WITH &&) WHERE (cancelled_at IS NULL)
);
CREATE INDEX shifts_by_society ON hr.shifts (society_id, starts_at);

-- When someone came and went, and who says so. A wrong one is crossed out by a row in the next table.
CREATE TABLE hr.attendance_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    employee_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('in', 'out')),
    happened_at timestamptz NOT NULL,
    -- "self" is the person on their own phone, "supervisor" somebody else, "device" a machine.
    source text NOT NULL CHECK (source IN ('self', 'supervisor', 'device')),
    note text,
    recorded_by uuid REFERENCES identity.users(id),
    device_id uuid,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, society_id, id),
    UNIQUE (employee_id, happened_at, kind),
    FOREIGN KEY (tenant_id, society_id, employee_id) REFERENCES hr.employees (tenant_id, society_id, id),
    CHECK ((source = 'device') = (device_id IS NOT NULL)),
    CHECK ((source = 'device') = (recorded_by IS NULL)),
    CHECK (source <> 'supervisor' OR length(btrim(note)) > 0)
);
CREATE INDEX attendance_events_by_society ON hr.attendance_events (society_id, happened_at);

CREATE TABLE hr.attendance_cancellations (
    event_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    reason text NOT NULL CHECK (length(btrim(reason)) > 0),
    cancelled_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY (tenant_id, society_id, event_id) REFERENCES hr.attendance_events (tenant_id, society_id, id)
);

-- Each arrival with the departure after it. The time counts for the day on which the person came, so a
-- night belongs to one day.
CREATE VIEW hr.attendance_days WITH (security_invoker = true) AS
WITH counted AS (
    SELECT e.employee_id, e.society_id, e.kind, e.happened_at,
        lead(e.kind) OVER next_one AS next_kind, lead(e.happened_at) OVER next_one AS next_at
    FROM hr.attendance_events e
    WHERE NOT EXISTS (SELECT 1 FROM hr.attendance_cancellations x WHERE x.event_id = e.id)
    WINDOW next_one AS (PARTITION BY e.employee_id ORDER BY e.happened_at, e.created_at)
)
SELECT c.employee_id, c.society_id, (c.happened_at AT TIME ZONE s.timezone)::date AS day, min(c.happened_at) AS first_in,
    max(c.next_at) FILTER (WHERE c.next_kind = 'out') AS last_out,
    COALESCE(sum(extract(epoch FROM c.next_at - c.happened_at) / 60) FILTER (WHERE c.next_kind = 'out'), 0)::integer AS minutes,
    -- Someone forgot to check out, or is still here.
    bool_or(c.next_kind IS DISTINCT FROM 'out') AS unfinished
FROM counted c JOIN platform.societies s ON s.id = c.society_id
WHERE c.kind = 'in'
GROUP BY 1, 2, 3;

CREATE TABLE hr.leave_types (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    -- For each calendar year. Null is as many as they need.
    days_per_year numeric(4, 1) CHECK (days_per_year >= 0),
    paid boolean NOT NULL,
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'closed')),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    FOREIGN KEY (tenant_id, society_id, club_id) REFERENCES club.clubs (tenant_id, society_id, id)
);
CREATE UNIQUE INDEX leave_types_one_per_name ON hr.leave_types (society_id, club_id, lower(name)) NULLS NOT DISTINCT;

CREATE TABLE hr.leave_requests (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    employee_id uuid NOT NULL,
    leave_type_id uuid NOT NULL,
    first_day date NOT NULL,
    last_day date NOT NULL,
    half_day boolean NOT NULL DEFAULT false,
    -- Working days, without their days off.
    days numeric(4, 1) NOT NULL CHECK (days > 0),
    note text,
    status text NOT NULL DEFAULT 'waiting' CHECK (status IN ('waiting', 'approved', 'declined', 'withdrawn', 'cancelled')),
    decided_by uuid REFERENCES identity.users(id),
    decided_at timestamptz,
    decision_note text,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, employee_id) REFERENCES hr.employees (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, leave_type_id) REFERENCES hr.leave_types (tenant_id, society_id, id),
    CHECK (last_day >= first_day),
    -- The days of a year are counted against that year.
    CHECK (extract(year FROM first_day) = extract(year FROM last_day)),
    CHECK (NOT half_day OR first_day = last_day),
    CHECK ((status = 'waiting') = (decided_at IS NULL)),
    CHECK (status <> 'declined' OR length(btrim(decision_note)) > 0),
    CONSTRAINT leave_requests_do_not_overlap EXCLUDE USING gist (employee_id WITH =, daterange(first_day, last_day, '[]') WITH &&)
        WHERE (status IN ('waiting', 'approved'))
);
CREATE INDEX leave_requests_by_society ON hr.leave_requests (society_id, created_at, id);

CREATE TABLE hr.payroll_runs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid,
    -- The first day of the month.
    month date NOT NULL CHECK (extract(day FROM month) = 1),
    status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'waiting', 'approved', 'discarded')),
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    approved_by uuid REFERENCES identity.users(id),
    approved_at timestamptz,
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    FOREIGN KEY (tenant_id, society_id, club_id) REFERENCES club.clubs (tenant_id, society_id, id),
    CHECK ((status = 'approved') = (approved_at IS NOT NULL)),
    CHECK ((approved_at IS NULL) = (approved_by IS NULL))
);
CREATE UNIQUE INDEX payroll_runs_one_a_month ON hr.payroll_runs (society_id, club_id, month) NULLS NOT DISTINCT WHERE status <> 'discarded';

-- Nothing here is calculated by a rule of law. People enter what is added and taken off, and why.
CREATE TABLE hr.payroll_records (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    run_id uuid NOT NULL,
    employee_id uuid NOT NULL,
    job_title text NOT NULL,
    -- Days in the month that they were employed and not off, and what became of them.
    days_expected smallint NOT NULL CHECK (days_expected >= 0),
    days_present smallint NOT NULL CHECK (days_present >= 0),
    paid_leave numeric(4, 1) NOT NULL CHECK (paid_leave >= 0),
    unpaid_leave numeric(4, 1) NOT NULL CHECK (unpaid_leave >= 0),
    monthly_minor bigint NOT NULL CHECK (monthly_minor >= 0),
    added_minor bigint NOT NULL DEFAULT 0 CHECK (added_minor >= 0),
    added_note text,
    deducted_minor bigint NOT NULL DEFAULT 0 CHECK (deducted_minor >= 0),
    deducted_note text,
    pay_minor bigint NOT NULL GENERATED ALWAYS AS (monthly_minor + added_minor - deducted_minor) STORED,
    UNIQUE (run_id, employee_id),
    FOREIGN KEY (tenant_id, society_id, run_id) REFERENCES hr.payroll_runs (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, employee_id) REFERENCES hr.employees (tenant_id, society_id, id),
    CONSTRAINT payroll_records_not_negative CHECK (deducted_minor <= monthly_minor + added_minor),
    CHECK (added_minor = 0 OR length(btrim(added_note)) > 0),
    CHECK (deducted_minor = 0 OR length(btrim(deducted_note)) > 0)
);
CREATE INDEX payroll_records_by_employee ON hr.payroll_records (employee_id);

CREATE FUNCTION hr.keep_payroll() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    line hr.payroll_records := CASE TG_OP WHEN 'DELETE' THEN OLD ELSE NEW END;
BEGIN
    IF (SELECT status FROM hr.payroll_runs WHERE id = line.run_id FOR SHARE) <> 'draft' THEN
        RAISE EXCEPTION 'the payroll of a month keeps its records' USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN line;
END
$$;
CREATE TRIGGER keep_payroll BEFORE INSERT OR UPDATE OR DELETE ON hr.payroll_records FOR EACH ROW EXECUTE FUNCTION hr.keep_payroll();
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON hr.pay_rates FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON hr.attendance_events FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON hr.attendance_cancellations FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();

-- Which logins belong to staff today. The day after the last one, they no longer do.
CREATE VIEW hr.current_staff WITH (security_invoker = true) AS
SELECT e.user_id, e.tenant_id, e.society_id, e.club_id, e.id AS employee_id
FROM hr.employees e JOIN platform.societies s ON s.id = e.society_id
WHERE e.user_id IS NOT NULL AND (e.left_on IS NULL OR e.left_on >= (now() AT TIME ZONE s.timezone)::date);

GRANT SELECT ON procurement.rules, procurement.current_contacts, procurement.commitments, hr.attendance_days, hr.current_staff TO communityos_app;
GRANT SELECT, INSERT, UPDATE ON procurement.settings, procurement.vendors, procurement.vendor_contacts, procurement.vendor_documents,
    procurement.vendor_bank_details, procurement.contracts, procurement.purchase_requisitions, procurement.quotation_requests,
    procurement.quotation_invitations, procurement.quotations, procurement.purchase_orders, procurement.purchase_order_items,
    procurement.vendor_invoices, hr.employees, hr.employee_documents, hr.shifts, hr.leave_types, hr.leave_requests,
    hr.payroll_runs TO communityos_app;
GRANT SELECT, INSERT ON procurement.requisition_items, procurement.goods_receipts, procurement.goods_receipt_items, procurement.vendor_payments,
    hr.pay_rates, hr.attendance_events, hr.attendance_cancellations TO communityos_app;
GRANT SELECT, INSERT, DELETE ON procurement.quotation_items TO communityos_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON finance.budgets, hr.payroll_records TO communityos_app;

DO $$
DECLARE t text;
BEGIN
    FOR t IN SELECT format('%I.%I', schemaname, tablename) FROM pg_tables WHERE schemaname IN ('procurement', 'hr')
        UNION ALL SELECT 'finance.budgets'
    LOOP
        EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %s USING (platform.is_system_scope()
            OR tenant_id = platform.current_tenant_id())', t);
    END LOOP;
END
$$;

-- A tenant also sees the logins of its vendors and staff, who may hold no membership.
CREATE POLICY tenant_vendors ON identity.users FOR SELECT USING (EXISTS (
    SELECT 1 FROM procurement.vendor_contacts c WHERE c.user_id = users.id AND c.tenant_id = platform.current_tenant_id()));
CREATE POLICY tenant_staff ON identity.users FOR SELECT USING (EXISTS (
    SELECT 1 FROM hr.employees e WHERE e.user_id = users.id AND e.tenant_id = platform.current_tenant_id()));

CREATE OR REPLACE VIEW iam.user_contexts WITH (security_invoker = true) AS
WITH current_assignments AS (
    SELECT a.user_id, a.scope_type, a.tenant_id
    FROM iam.role_assignments a
    WHERE a.status = 'active' AND a.valid_from <= now()
        AND (a.valid_until IS NULL OR a.valid_until > now())
), linked AS (
    SELECT user_id, tenant_id, society_id FROM property.current_access
    UNION
    SELECT user_id, tenant_id, society_id FROM procurement.current_contacts
    UNION
    SELECT user_id, tenant_id, society_id FROM hr.current_staff
)
SELECT DISTINCT a.user_id, 'platform'::text AS kind, NULL::uuid AS tenant_id, NULL::uuid AS society_id
FROM current_assignments a WHERE a.scope_type = 'platform'
UNION
SELECT m.user_id, 'tenant', m.tenant_id, NULL
FROM iam.current_memberships m WHERE m.society_id IS NULL
UNION
SELECT m.user_id, 'society', m.tenant_id, m.society_id
FROM iam.current_memberships m
JOIN platform.societies s ON s.id = m.society_id AND s.status <> 'archived'
UNION
-- Someone with a role across the whole tenant may enter each of its societies.
SELECT m.user_id, 'society', m.tenant_id, s.id
FROM iam.current_memberships m
JOIN platform.societies s ON s.tenant_id = m.tenant_id AND s.status <> 'archived'
WHERE m.society_id IS NULL AND EXISTS (
    SELECT 1 FROM current_assignments a
    WHERE a.user_id = m.user_id AND a.scope_type = 'tenant' AND a.tenant_id = m.tenant_id)
UNION
-- Residents, vendors and staff get in through their records.
SELECT c.user_id, 'society', c.tenant_id, c.society_id
FROM linked c
JOIN platform.tenants t ON t.id = c.tenant_id AND t.status <> 'closed'
JOIN platform.societies s ON s.id = c.society_id AND s.status <> 'archived';

-- People who may not decide a request, besides whoever made it: those who took an earlier step, or who need
-- the thing that is bought.
ALTER TABLE organization.approval_requests ADD COLUMN barred uuid[] NOT NULL DEFAULT '{}';
ALTER TABLE organization.approval_requests ADD CONSTRAINT approval_requests_not_barred
    CHECK (status = 'withdrawn' OR decided_by IS NULL OR decided_by <> ALL (barred));

ALTER TABLE communications.notifications DROP CONSTRAINT notifications_topic_check;
ALTER TABLE communications.notifications ADD CONSTRAINT notifications_topic_check
    CHECK (topic IN ('notices', 'meetings', 'approvals', 'requests', 'gate', 'maintenance', 'bills', 'clubs', 'purchasing', 'staff'));
ALTER TABLE communications.message_preferences ADD COLUMN purchasing_emails boolean NOT NULL DEFAULT true,
    ADD COLUMN staff_emails boolean NOT NULL DEFAULT true;

CREATE OR REPLACE FUNCTION communications.wants_email(person uuid, society uuid, about text, always boolean) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
    SELECT always OR COALESCE((
        SELECT CASE about WHEN 'notices' THEN p.notice_emails WHEN 'meetings' THEN p.meeting_emails
            WHEN 'approvals' THEN p.approval_emails WHEN 'gate' THEN p.gate_emails
            WHEN 'maintenance' THEN p.maintenance_emails WHEN 'bills' THEN p.bill_emails
            WHEN 'clubs' THEN p.club_emails WHEN 'purchasing' THEN p.purchasing_emails
            WHEN 'staff' THEN p.staff_emails ELSE true END
        FROM communications.message_preferences p WHERE p.user_id = person AND p.society_id = society), true)
$$;

INSERT INTO iam.permissions (code, is_read, inherits_to_club, description) VALUES
    ('procurement.vendor.view', true, false, 'See vendors and how they do'),
    ('procurement.vendor.manage', false, false, 'Add and change vendors and invite them'),
    ('procurement.vendor.approve', false, false, 'Approve vendors and where they are paid'),
    ('procurement.contract.view', true, false, 'See contracts with vendors'),
    ('procurement.contract.manage', false, false, 'Prepare, renew and end contracts'),
    ('procurement.requisition.view', true, false, 'See what people asked to buy'),
    ('procurement.requisition.decide', false, false, 'Take on or decline what people asked to buy'),
    ('procurement.purchase_order.manage', false, false, 'Ask for quotations and prepare orders'),
    ('procurement.purchase_order.confirm', false, false, 'Give the second approval for larger amounts'),
    ('procurement.receipt.record', false, false, 'Record what was delivered'),
    ('procurement.bill.record', false, false, 'Enter bills of vendors'),
    ('procurement.bill.approve', false, false, 'Approve bills of vendors for payment'),
    ('procurement.bill.pay', false, false, 'Record payments to vendors'),
    ('procurement.settings.manage', false, false, 'Set the limits for approvals and quotations'),
    ('procurement.portal.view', true, false, 'See one''s own requests, orders, contracts and bills as a vendor'),
    ('procurement.portal.use', false, false, 'Send quotations and bills as a vendor'),
    ('finance.budget.manage', false, false, 'Set the budget'),
    ('hr.roster.manage', false, false, 'Plan shifts of staff'),
    ('hr.attendance.record', false, false, 'Enter when staff came and went'),
    ('hr.leave.approve', false, false, 'Decide about leave'),
    ('hr.payroll.view', true, false, 'See what staff earn'),
    ('hr.payroll.manage', false, false, 'Set what staff earn and prepare the monthly pay'),
    ('hr.payroll.approve', false, false, 'Approve the total of the monthly pay'),
    ('hr.summary.view', true, false, 'See how many staff there are and how many are here today'),
    ('hr.self.view', true, false, 'See one''s own shifts, attendance, leave and pay'),
    ('hr.self.use', false, false, 'Check in and out, and ask for leave');

INSERT INTO iam.roles (code, name, assignable_scopes, requires_mfa, description) VALUES
    ('purchasing_manager', 'Purchasing manager', '{society}', true, 'Finds vendors, compares quotations and prepares orders and contracts'),
    ('hr_manager', 'Staff manager', '{society}', true, 'Keeps the records of staff, their shifts, leave and pay'),
    ('vendor', 'Vendor', '{assigned_resource}', false, 'Works for a vendor. Follows from the record of the vendor'),
    ('employee', 'Employee', '{assigned_resource}', false, 'Works here now. Follows from the record of the person');

-- Approving takes two people from here on, so nobody holds both steps for the society. Administrators prepare.
DELETE FROM iam.role_permissions rp USING iam.roles r, iam.permissions p
WHERE r.id = rp.role_id AND p.id = rp.permission_id AND p.code = 'procurement.purchase_order.approve' AND r.code IN ('president', 'society_admin');

WITH wanted (role, access, code) AS (
    SELECT v.role, v.access, unnest(v.codes) FROM (VALUES
        ('society_admin', 'any', '{procurement.vendor.view,procurement.vendor.manage,procurement.vendor.approve,procurement.contract.view,procurement.contract.manage,procurement.requisition.view,procurement.requisition.decide,procurement.purchase_order.manage,procurement.receipt.record,procurement.bill.record,procurement.settings.manage,hr.roster.manage,hr.attendance.record,hr.leave.approve,hr.summary.view}'::text[]),
        ('purchasing_manager', 'any', '{procurement.vendor.view,procurement.vendor.manage,procurement.contract.view,procurement.contract.manage,procurement.requisition.view,procurement.requisition.create,procurement.requisition.decide,procurement.purchase_order.view,procurement.purchase_order.manage,procurement.receipt.record,procurement.bill.record,maintenance.part.view}'),
        ('treasurer', 'any', '{procurement.vendor.view,procurement.vendor.approve,procurement.contract.view,procurement.requisition.view,procurement.bill.approve,procurement.bill.pay,finance.budget.manage,hr.payroll.approve,hr.summary.view}'),
        ('president', 'any', '{procurement.vendor.view,procurement.vendor.approve,procurement.contract.view,procurement.requisition.view,procurement.purchase_order.confirm,hr.summary.view}'),
        ('secretary', 'any', '{procurement.vendor.view,procurement.contract.view,procurement.requisition.view,procurement.requisition.create,hr.summary.view}'),
        ('accountant', 'any', '{procurement.vendor.view,procurement.contract.view,procurement.requisition.view,procurement.bill.record,procurement.bill.pay,hr.payroll.view}'),
        ('internal_auditor', 'any', '{procurement.vendor.view,procurement.contract.view,procurement.requisition.view}'),
        ('maintenance_manager', 'own', '{procurement.requisition.view,procurement.purchase_order.view,procurement.receipt.record}'),
        ('hr_manager', 'any', '{hr.employee.view,hr.employee.manage,hr.roster.manage,hr.attendance.record,hr.leave.approve,hr.payroll.view,hr.payroll.manage,hr.summary.view,society.department.view}'),
        ('club_manager', 'any', '{procurement.vendor.view,procurement.vendor.manage,procurement.vendor.approve,procurement.contract.view,procurement.contract.manage,procurement.requisition.view,procurement.requisition.create,procurement.requisition.decide,procurement.purchase_order.view,procurement.purchase_order.manage,procurement.purchase_order.approve,procurement.purchase_order.confirm,procurement.receipt.record,procurement.bill.record,procurement.bill.approve,procurement.bill.pay,procurement.settings.manage,hr.employee.view,hr.employee.manage,hr.roster.manage,hr.attendance.record,hr.leave.approve,hr.payroll.view,hr.payroll.manage,hr.payroll.approve,hr.summary.view,maintenance.part.view,maintenance.part.manage}'),
        ('club_accountant', 'any', '{procurement.vendor.view,procurement.vendor.approve,procurement.contract.view,procurement.requisition.view,procurement.purchase_order.view,procurement.purchase_order.approve,procurement.purchase_order.confirm,procurement.bill.record,procurement.bill.approve,procurement.bill.pay,hr.payroll.view,hr.payroll.approve,maintenance.part.view}'),
        ('club_restaurant', 'any', '{procurement.requisition.create,maintenance.part.view,maintenance.part.manage}'),
        ('club_receptionist', 'any', '{procurement.requisition.create}'),
        ('club_restaurant', 'own', '{procurement.requisition.view,procurement.purchase_order.view,procurement.receipt.record}'),
        ('club_receptionist', 'own', '{procurement.requisition.view,procurement.purchase_order.view,procurement.receipt.record}'),
        ('vendor', 'own', '{procurement.portal.view,procurement.portal.use}'),
        ('employee', 'own', '{hr.self.view,hr.self.use}'),
        ('employee', 'assigned', '{hr.employee.view,hr.attendance.record,hr.leave.approve}')
    ) AS v (role, access, codes)
)
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, w.access
FROM wanted w
LEFT JOIN iam.roles r ON r.code = w.role
LEFT JOIN iam.permissions p ON p.code = w.code;
