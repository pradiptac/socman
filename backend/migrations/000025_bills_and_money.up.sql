-- Reductions of bills, deposits, reported transfers, meters, bank statements, withheld tax, and what a society
-- decides about its bills. See ADR-0046 to ADR-0051.

-- What a society decides about its bills.
ALTER TABLE finance.books
    -- Where owners pay with UPI. The money goes straight to the society.
    ADD COLUMN upi_id text CHECK (upi_id ~ '^[A-Za-z0-9._-]{2,255}@[A-Za-z][A-Za-z0-9.-]{1,63}$'),
    ADD COLUMN upi_name text CHECK (length(btrim(upi_name)) BETWEEN 1 AND 99),
    -- The day of a month on which its bills are prepared, who chose it, and the last month for which that was tried.
    ADD COLUMN auto_bill_day smallint CHECK (auto_bill_day BETWEEN 1 AND 28),
    ADD COLUMN auto_bill_by uuid REFERENCES identity.users(id),
    ADD COLUMN auto_billed_month date CHECK (extract(day FROM auto_billed_month) = 1),
    -- What a household pays when it moves in or out.
    ADD COLUMN move_in_minor bigint CHECK (move_in_minor > 0),
    ADD COLUMN move_out_minor bigint CHECK (move_out_minor > 0),
    ADD COLUMN move_account_id uuid,
    ADD COLUMN logo_file_id uuid,
    ADD COLUMN bill_colour text CHECK (bill_colour ~ '^#[0-9a-f]{6}$'),
    ADD COLUMN bill_footer text CHECK (length(bill_footer) <= 500),
    ADD CONSTRAINT books_auto_check CHECK ((auto_bill_day IS NULL) = (auto_bill_by IS NULL)),
    ADD CONSTRAINT books_upi_check CHECK ((upi_id IS NULL) = (upi_name IS NULL)),
    ADD CONSTRAINT books_move_check CHECK (num_nonnulls(move_in_minor, move_out_minor) = 0 OR move_account_id IS NOT NULL),
    ADD CONSTRAINT books_move_account_fkey FOREIGN KEY (tenant_id, id, move_account_id) REFERENCES finance.accounts (tenant_id, book_id, id),
    ADD CONSTRAINT books_logo_fkey FOREIGN KEY (tenant_id, society_id, logo_file_id) REFERENCES documents.files (tenant_id, society_id, id);

-- A bill can be reduced after it was sent. What is left of it is what "open_minor" says, and nothing else does.
ALTER TABLE finance.invoices
    ADD COLUMN credited_minor bigint NOT NULL DEFAULT 0,
    ADD COLUMN credited_late_fee_minor bigint NOT NULL DEFAULT 0;
ALTER TABLE finance.invoices
    ADD COLUMN open_minor bigint GENERATED ALWAYS AS (total_minor - credited_minor - paid_minor) STORED NOT NULL,
    DROP CONSTRAINT invoices_not_overpaid,
    ADD CONSTRAINT invoices_not_overpaid CHECK (paid_minor BETWEEN 0 AND total_minor - credited_minor),
    ADD CONSTRAINT invoices_credited_check CHECK (credited_late_fee_minor BETWEEN 0 AND late_fee_minor
        AND credited_minor BETWEEN credited_late_fee_minor AND total_minor AND (status = 'published' OR credited_minor = 0));
DROP TRIGGER keep_record ON finance.invoices;
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON finance.invoices FOR EACH ROW EXECUTE FUNCTION finance.keep_record(
    'paid_minor', 'status', 'credited_minor', 'credited_late_fee_minor', 'open_minor');
DROP INDEX finance.invoices_open;
CREATE INDEX invoices_open ON finance.invoices (book_id, due_on) WHERE status = 'published' AND open_minor > 0;

CREATE OR REPLACE VIEW finance.invoice_readers WITH (security_invoker = true) AS
SELECT i.id AS invoice_id, o.user_id FROM finance.invoices i
CROSS JOIN LATERAL (SELECT x.user_id, x.since FROM property.unit_owners x WHERE x.unit_id = i.unit_id OFFSET 0) o
WHERE o.user_id IS NOT NULL AND i.status <> 'draft'
    AND (i.issue_on >= o.since OR i.status = 'published' AND i.open_minor > 0);

-- Deposits are money that the society holds and does not own.
ALTER TABLE finance.counters DROP CONSTRAINT counters_kind_check;
ALTER TABLE finance.counters ADD CONSTRAINT counters_kind_check CHECK (kind IN ('journal', 'invoice', 'payment', 'expense', 'correction',
    'club_bill', 'club_receipt', 'contract', 'requisition', 'purchase_order', 'deposit'));
ALTER TABLE finance.journals DROP CONSTRAINT journals_source_type_check;
ALTER TABLE finance.journals ADD CONSTRAINT journals_source_type_check CHECK (source_type IN ('manual', 'invoice', 'payment', 'settlement',
    'expense', 'correction', 'club_bill', 'club_entry', 'vendor_bill', 'vendor_bill_cancelled', 'vendor_payment', 'deposit'));
ALTER TABLE finance.accounts DROP CONSTRAINT accounts_purpose_check, DROP CONSTRAINT accounts_check;
ALTER TABLE finance.accounts ADD CONSTRAINT accounts_purpose_check CHECK (purpose IN ('dues', 'credit', 'opening', 'late_fee', 'money',
    'membership', 'booking', 'event', 'restaurant', 'vendors', 'deposits'));
ALTER TABLE finance.accounts ADD CONSTRAINT accounts_check CHECK (purpose IS NULL OR type = CASE purpose WHEN 'dues' THEN 'asset' WHEN 'money' THEN 'asset'
    WHEN 'credit' THEN 'liability' WHEN 'vendors' THEN 'liability' WHEN 'deposits' THEN 'liability' WHEN 'opening' THEN 'equity' ELSE 'income' END);
-- An account whose balance came from entries by hand would never agree with the list of deposits, so books that
-- are open already get another one. It takes the first number that is free.
INSERT INTO finance.accounts (tenant_id, society_id, book_id, code, name, type, purpose)
SELECT b.tenant_id, b.society_id, b.id, (SELECT min(n)::text FROM generate_series(2310, 2999) n
        WHERE NOT EXISTS (SELECT 1 FROM finance.accounts a WHERE a.book_id = b.id AND a.code = n::text)),
    CASE WHEN EXISTS (SELECT 1 FROM finance.accounts a WHERE a.book_id = b.id AND lower(a.name) = 'deposits of units')
        THEN 'Deposits of units (list of deposits)' ELSE 'Deposits of units' END, 'liability', 'deposits'
FROM finance.books b WHERE b.club_id IS NULL;

CREATE TABLE finance.deposits (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    number integer NOT NULL,
    unit_id uuid NOT NULL,
    -- What it is for, such as work in the flat.
    purpose text NOT NULL CHECK (length(btrim(purpose)) > 0),
    payer text NOT NULL CHECK (length(btrim(payer)) > 0),
    money_account_id uuid NOT NULL,
    method text NOT NULL CHECK (method IN ('transfer', 'upi', 'cheque', 'cash', 'other')),
    reference text,
    received_on date NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    returned_minor bigint NOT NULL DEFAULT 0 CHECK (returned_minor >= 0),
    -- Kept for a reason, which makes it income.
    kept_minor bigint NOT NULL DEFAULT 0 CHECK (kept_minor >= 0),
    status text NOT NULL DEFAULT 'received' CHECK (status IN ('received', 'reversed')),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, book_id, id),
    UNIQUE (book_id, number),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, money_account_id) REFERENCES finance.money_accounts (tenant_id, book_id, id),
    CONSTRAINT deposits_not_overused CHECK (returned_minor + kept_minor <= amount_minor),
    CHECK (status = 'received' OR returned_minor + kept_minor = 0)
);
CREATE INDEX deposits_by_time ON finance.deposits (book_id, created_at DESC, id DESC);
CREATE INDEX deposits_by_unit ON finance.deposits (unit_id);
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON finance.deposits
    FOR EACH ROW EXECUTE FUNCTION finance.keep_record('returned_minor', 'kept_minor', 'status');

-- Who may read a deposit as their own: whoever owns the unit now, if they did when it was paid.
CREATE VIEW finance.deposit_readers WITH (security_invoker = true) AS
SELECT d.id AS deposit_id, o.user_id FROM finance.deposits d
CROSS JOIN LATERAL (SELECT x.user_id, x.since FROM property.unit_owners x WHERE x.unit_id = d.unit_id OFFSET 0) o
WHERE o.user_id IS NOT NULL AND d.received_on >= o.since;

-- Corrections now also reduce bills, and pay deposits back or keep them.
ALTER TABLE finance.invoice_lines ADD UNIQUE (tenant_id, book_id, id);
ALTER TABLE finance.corrections
    ADD COLUMN deposit_id uuid,
    -- The income that a deposit becomes which the society keeps.
    ADD COLUMN account_id uuid,
    -- A reduction up to the limit of the book needs nobody else.
    ADD COLUMN within_limit boolean NOT NULL DEFAULT false,
    ADD FOREIGN KEY (tenant_id, book_id, deposit_id) REFERENCES finance.deposits (tenant_id, book_id, id),
    ADD FOREIGN KEY (tenant_id, book_id, account_id) REFERENCES finance.accounts (tenant_id, book_id, id),
    DROP CONSTRAINT corrections_kind_check, DROP CONSTRAINT corrections_check, DROP CONSTRAINT corrections_check1,
    DROP CONSTRAINT corrections_check2, DROP CONSTRAINT corrections_check5,
    ADD CONSTRAINT corrections_kind_check CHECK (kind IN ('invoice', 'payment', 'refund', 'expense', 'journal', 'credit_note', 'discount',
        'deposit', 'deposit_return', 'deposit_keep')),
    ADD CONSTRAINT corrections_one_subject CHECK (num_nonnulls(invoice_id, payment_id, expense_id, journal_id, deposit_id) = 1),
    ADD CONSTRAINT corrections_subject_fits CHECK (CASE WHEN kind IN ('invoice', 'credit_note', 'discount') THEN invoice_id
        WHEN kind LIKE 'deposit%' THEN deposit_id WHEN kind = 'expense' THEN expense_id WHEN kind = 'journal' THEN journal_id
        ELSE payment_id END IS NOT NULL),
    ADD CONSTRAINT corrections_money_leaves CHECK ((kind IN ('refund', 'deposit_return')) = (money_account_id IS NOT NULL)),
    ADD CONSTRAINT corrections_kept_as CHECK ((kind = 'deposit_keep') = (account_id IS NOT NULL)),
    ADD CONSTRAINT corrections_limit_check CHECK (NOT within_limit OR kind IN ('credit_note', 'discount')),
    ADD CONSTRAINT corrections_two_people CHECK (status <> 'approved' OR within_limit OR decided_by <> requested_by);
DROP INDEX finance.corrections_one_open;
CREATE UNIQUE INDEX corrections_one_open ON finance.corrections
    ((COALESCE(invoice_id, payment_id, expense_id, journal_id, deposit_id))) WHERE status = 'pending';
CREATE INDEX corrections_by_invoice ON finance.corrections (invoice_id) WHERE invoice_id IS NOT NULL;
CREATE INDEX corrections_by_deposit ON finance.corrections (deposit_id) WHERE deposit_id IS NOT NULL;

-- By how much a reduction lowers each line of a bill.
CREATE TABLE finance.correction_lines (
    correction_id uuid NOT NULL,
    invoice_line_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    PRIMARY KEY (correction_id, invoice_line_id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, correction_id) REFERENCES finance.corrections (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, invoice_line_id) REFERENCES finance.invoice_lines (tenant_id, book_id, id)
);
CREATE INDEX correction_lines_by_line ON finance.correction_lines (invoice_line_id);
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON finance.correction_lines
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();

-- An expense above the limit of the book waits for a second person, and is not in the books until then.
ALTER TABLE finance.expenses DROP CONSTRAINT expenses_status_check,
    ADD CONSTRAINT expenses_status_check CHECK (status IN ('waiting', 'paid', 'reversed', 'rejected', 'withdrawn'));

-- A household that moved in or out may be charged once for it.
ALTER TABLE finance.billing_runs
    ADD COLUMN occupancy_id uuid,
    ADD COLUMN moved text CHECK (moved IN ('in', 'out')),
    ADD CONSTRAINT billing_runs_move_check CHECK ((occupancy_id IS NULL) = (moved IS NULL) AND (moved IS NULL OR month IS NULL)),
    ADD CONSTRAINT billing_runs_one_per_move UNIQUE (occupancy_id, moved);

-- An owner says that they paid. It is no payment until the office has seen the money.
CREATE TABLE finance.payment_claims (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    -- The bill they meant, if they named one.
    invoice_id uuid,
    method text NOT NULL CHECK (method IN ('transfer', 'upi', 'cheque', 'cash', 'other')),
    reference text NOT NULL CHECK (length(btrim(reference)) > 0),
    paid_on date NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    note text,
    photo_file_id uuid,
    status text NOT NULL DEFAULT 'reported' CHECK (status IN ('reported', 'confirmed', 'declined', 'withdrawn')),
    payment_id uuid UNIQUE,
    reason text,
    reported_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    decided_by uuid REFERENCES identity.users(id),
    decided_at timestamptz,
    UNIQUE (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, invoice_id) REFERENCES finance.invoices (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, photo_file_id) REFERENCES documents.files (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, payment_id) REFERENCES finance.payments (tenant_id, book_id, id),
    CHECK ((status = 'confirmed') = (payment_id IS NOT NULL)),
    CHECK ((status = 'reported') = (decided_at IS NULL)),
    CHECK ((decided_at IS NULL) = (decided_by IS NULL)),
    CHECK (status <> 'declined' OR length(btrim(reason)) > 0)
);
CREATE UNIQUE INDEX payment_claims_once ON finance.payment_claims (unit_id, method, lower(btrim(reference))) WHERE status IN ('reported', 'confirmed');
CREATE INDEX payment_claims_by_time ON finance.payment_claims (book_id, created_at DESC, id DESC);
CREATE INDEX payment_claims_by_person ON finance.payment_claims (reported_by, created_at DESC, id DESC);
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON finance.payment_claims
    FOR EACH ROW EXECUTE FUNCTION finance.keep_record('photo_file_id', 'status', 'payment_id', 'reason', 'decided_by', 'decided_at');

ALTER TABLE finance.charges DROP CONSTRAINT charges_method_check,
    ADD CONSTRAINT charges_method_check CHECK (method IN ('per_unit', 'per_sq_m', 'per_sq_ft', 'by_unit', 'by_meter'));

-- What the units have meters for, such as water. A charge by use puts a price on it. Readings belong to the kind
-- of meter and not to the charge, because the price changes and the meter goes on.
CREATE TABLE finance.meters (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 40),
    measure text NOT NULL CHECK (length(btrim(measure)) BETWEEN 1 AND 20),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id)
);
CREATE UNIQUE INDEX meters_one_per_name ON finance.meters (book_id, lower(name));
ALTER TABLE finance.charges ADD COLUMN meter_id uuid,
    ADD CONSTRAINT charges_meter_check CHECK ((method = 'by_meter') = (meter_id IS NOT NULL)),
    ADD FOREIGN KEY (tenant_id, book_id, meter_id) REFERENCES finance.meters (tenant_id, book_id, id);

CREATE TABLE finance.meter_readings (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    meter_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    read_on date NOT NULL,
    -- Thousandths of what the meter counts.
    reading_milli bigint NOT NULL CHECK (reading_milli BETWEEN 0 AND 1000000000000),
    -- Counting starts here: the first reading, or that of a new meter. What came before it is not billed.
    starts boolean NOT NULL DEFAULT false,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, book_id, id),
    UNIQUE (meter_id, unit_id, read_on, starts),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, meter_id) REFERENCES finance.meters (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id)
);
CREATE TRIGGER keep_record BEFORE UPDATE ON finance.meter_readings FOR EACH ROW EXECUTE FUNCTION finance.keep_record();

ALTER TABLE finance.invoice_lines
    -- The last reading that the line counts. The next bill goes on from it.
    ADD COLUMN reading_id uuid,
    ADD COLUMN tax_id uuid,
    ADD FOREIGN KEY (tenant_id, book_id, reading_id) REFERENCES finance.meter_readings (tenant_id, book_id, id),
    ADD FOREIGN KEY (tenant_id, book_id, tax_id) REFERENCES finance.taxes (tenant_id, book_id, id);
CREATE INDEX invoice_lines_by_reading ON finance.invoice_lines (reading_id) WHERE reading_id IS NOT NULL;

-- A tax is added to bills, or kept back from what a vendor gets. As before, each needs a word on who confirmed it.
ALTER TABLE finance.taxes ADD COLUMN kind text NOT NULL DEFAULT 'added' CHECK (kind IN ('added', 'withheld'));
ALTER TABLE procurement.vendor_payments
    -- The part of the amount that went to the tax account and not to the vendor.
    ADD COLUMN withheld_minor bigint NOT NULL DEFAULT 0,
    ADD COLUMN withheld_tax_id uuid,
    ADD CONSTRAINT vendor_payments_withheld_check CHECK (withheld_minor >= 0 AND withheld_minor < amount_minor
        AND (withheld_minor > 0) = (withheld_tax_id IS NOT NULL)),
    ADD FOREIGN KEY (tenant_id, book_id, withheld_tax_id) REFERENCES finance.taxes (tenant_id, book_id, id);

-- What a bank says happened on an account.
CREATE TABLE finance.bank_statements (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    money_account_id uuid NOT NULL,
    file_name text NOT NULL CHECK (length(file_name) BETWEEN 1 AND 200),
    first_day date NOT NULL,
    last_day date NOT NULL CHECK (last_day >= first_day),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, money_account_id) REFERENCES finance.money_accounts (tenant_id, book_id, id)
);
CREATE INDEX bank_statements_by_account ON finance.bank_statements (money_account_id, created_at DESC);

CREATE TABLE finance.bank_lines (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    statement_id uuid NOT NULL,
    money_account_id uuid NOT NULL,
    position integer NOT NULL,
    happened_on date NOT NULL,
    description text NOT NULL,
    reference text,
    -- Above zero for money that came in.
    amount_minor bigint NOT NULL CHECK (amount_minor <> 0),
    -- Tells lines apart that look the same, so that a file which overlaps an earlier one brings nothing twice.
    occurrence integer NOT NULL CHECK (occurrence > 0),
    status text NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'matched', 'set_aside')),
    reason text,
    handled_by uuid REFERENCES identity.users(id),
    handled_at timestamptz,
    UNIQUE (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, statement_id) REFERENCES finance.bank_statements (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, money_account_id) REFERENCES finance.money_accounts (tenant_id, book_id, id),
    CHECK ((status = 'new') = (handled_at IS NULL)),
    CHECK ((handled_at IS NULL) = (handled_by IS NULL)),
    CHECK ((status = 'set_aside') = (reason IS NOT NULL AND length(btrim(reason)) > 0))
);
CREATE UNIQUE INDEX bank_lines_once ON finance.bank_lines (money_account_id, happened_on, amount_minor,
    md5(lower(description) || '|' || lower(COALESCE(reference, ''))), occurrence);
CREATE INDEX bank_lines_by_account ON finance.bank_lines (money_account_id, status, happened_on, position);
CREATE INDEX bank_lines_by_statement ON finance.bank_lines (statement_id);

-- Which entries of the books a line of the bank stands for. One transfer may pay for several units.
CREATE TABLE finance.bank_line_entries (
    journal_line_id uuid PRIMARY KEY,
    bank_line_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, journal_line_id) REFERENCES finance.journal_lines (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, bank_line_id) REFERENCES finance.bank_lines (tenant_id, book_id, id)
);
CREATE INDEX bank_line_entries_by_line ON finance.bank_line_entries (bank_line_id);

GRANT SELECT ON finance.deposit_readers TO communityos_app;
GRANT SELECT, INSERT, UPDATE ON finance.deposits, finance.payment_claims TO communityos_app;
GRANT SELECT, INSERT ON finance.correction_lines, finance.meters TO communityos_app;
GRANT SELECT, INSERT, DELETE ON finance.meter_readings, finance.bank_statements, finance.bank_lines, finance.bank_line_entries TO communityos_app;
GRANT UPDATE (status, reason, handled_by, handled_at) ON finance.bank_lines TO communityos_app;

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['deposits', 'correction_lines', 'payment_claims', 'meters', 'meter_readings', 'bank_statements', 'bank_lines', 'bank_line_entries']
    LOOP
        EXECUTE format('ALTER TABLE finance.%I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON finance.%I USING (platform.is_system_scope()
            OR tenant_id = platform.current_tenant_id())', t);
    END LOOP;
END
$$;

INSERT INTO iam.permissions (code, is_read, inherits_to_club, module, when_suspended, description) VALUES
    ('finance.payment.report', false, false, 'accounts', false, 'Tell the office about a payment'),
    ('finance.meter.record', false, false, 'accounts', false, 'Enter readings of meters');
WITH wanted (role, access, code) AS (VALUES
    ('resident', 'own', 'finance.payment.report'),
    ('treasurer', 'any', 'finance.meter.record'),
    ('accountant', 'any', 'finance.meter.record'))
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, w.access
FROM wanted w
LEFT JOIN iam.roles r ON r.code = w.role AND r.society_id IS NULL
LEFT JOIN iam.permissions p ON p.code = w.code;
