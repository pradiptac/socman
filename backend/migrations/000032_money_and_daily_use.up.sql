-- Money and daily use: fees for parking places, prices in steps, bills for those who own no home, a budget by month,
-- shared places that belong together, a waiting list, who knows which work, visitors who ask by themselves, and a
-- start page of one's own. See ADR-0068 to ADR-0071.

-- A fee for each parking place that belongs to a home, and a price that changes with how much was used.
ALTER TABLE finance.charges DROP CONSTRAINT charges_method_check;
ALTER TABLE finance.charges ADD CONSTRAINT charges_method_check
    CHECK (method IN ('per_unit', 'per_sq_m', 'per_sq_ft', 'by_unit', 'by_meter', 'per_parking'));

-- The price in finance.charges counts from zero. Each step is the price of what is used above an amount, on one bill.
CREATE TABLE finance.charge_steps (
    charge_id uuid NOT NULL,
    -- In thousandths of what the meter counts in.
    above_milli bigint NOT NULL CHECK (above_milli BETWEEN 1 AND 1000000000000),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    price_minor bigint NOT NULL CHECK (price_minor > 0),
    PRIMARY KEY (charge_id, above_milli),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, charge_id) REFERENCES finance.charges (tenant_id, book_id, id)
);

-- Months of a budget that the society set by hand. The rest of the year is split evenly over the other months.
ALTER TABLE finance.budgets ADD UNIQUE (tenant_id, fiscal_year_id, account_id);
CREATE TABLE finance.budget_months (
    fiscal_year_id uuid NOT NULL,
    account_id uuid NOT NULL,
    month date NOT NULL CHECK (extract(day FROM month) = 1),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor >= 0),
    PRIMARY KEY (fiscal_year_id, account_id, month),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, fiscal_year_id, account_id) REFERENCES finance.budgets (tenant_id, fiscal_year_id, account_id) ON DELETE CASCADE
);

-- Bills for a shop, a mobile tower and others who own no home

ALTER TABLE finance.counters DROP CONSTRAINT counters_kind_check;
ALTER TABLE finance.counters ADD CONSTRAINT counters_kind_check CHECK (kind IN ('journal', 'invoice', 'payment', 'expense', 'correction',
    'club_bill', 'club_receipt', 'contract', 'requisition', 'purchase_order', 'deposit', 'payer_bill', 'payer_payment'));
ALTER TABLE finance.journals DROP CONSTRAINT journals_source_type_check;
ALTER TABLE finance.journals ADD CONSTRAINT journals_source_type_check CHECK (source_type IN ('manual', 'invoice', 'payment', 'settlement',
    'expense', 'correction', 'club_bill', 'club_entry', 'vendor_bill', 'vendor_bill_cancelled', 'vendor_payment', 'deposit', 'payer_bill', 'payer_payment'));
ALTER TABLE finance.accounts DROP CONSTRAINT accounts_purpose_check, DROP CONSTRAINT accounts_check;
ALTER TABLE finance.accounts ADD CONSTRAINT accounts_purpose_check CHECK (purpose IN ('dues', 'credit', 'opening', 'late_fee', 'money',
    'membership', 'booking', 'event', 'restaurant', 'vendors', 'deposits', 'payers'));
ALTER TABLE finance.accounts ADD CONSTRAINT accounts_check CHECK (purpose IS NULL OR type = CASE purpose WHEN 'dues' THEN 'asset' WHEN 'money' THEN 'asset'
    WHEN 'payers' THEN 'asset' WHEN 'credit' THEN 'liability' WHEN 'vendors' THEN 'liability' WHEN 'deposits' THEN 'liability' WHEN 'opening' THEN 'equity'
    ELSE 'income' END);
-- Books that are open already get the account, under the first number that is free.
INSERT INTO finance.accounts (tenant_id, society_id, book_id, code, name, type, purpose)
SELECT b.tenant_id, b.society_id, b.id, (SELECT min(n)::text FROM generate_series(1150, 1999) n
        WHERE NOT EXISTS (SELECT 1 FROM finance.accounts a WHERE a.book_id = b.id AND a.code = n::text)),
    CASE WHEN EXISTS (SELECT 1 FROM finance.accounts a WHERE a.book_id = b.id AND lower(a.name) = 'owed by others')
        THEN 'Owed by others (bills)' ELSE 'Owed by others' END, 'asset', 'payers'
FROM finance.books b WHERE b.club_id IS NULL;

CREATE TABLE finance.payers (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    kind text NOT NULL CHECK (kind IN ('shop', 'tower', 'advert', 'other')),
    contact text,
    phone text,
    email text,
    address text,
    tax_number text,
    note text,
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'closed')),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id)
);
CREATE UNIQUE INDEX payers_one_per_name ON finance.payers (book_id, lower(name));

-- What a payer pays every month.
CREATE TABLE finance.payer_dues (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    payer_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    account_id uuid NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    tax_ids uuid[] NOT NULL DEFAULT '{}',
    first_month date NOT NULL CHECK (extract(day FROM first_month) = 1),
    last_month date CHECK (extract(day FROM last_month) = 1 AND last_month >= first_month),
    -- Entered by mistake. It is kept because bills that were discarded or cancelled name it.
    removed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, payer_id) REFERENCES finance.payers (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, account_id) REFERENCES finance.accounts (tenant_id, book_id, id)
);
CREATE INDEX payer_dues_by_payer ON finance.payer_dues (payer_id);

-- Bills that one decision sends out together.
CREATE TABLE finance.payer_runs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    -- Null for a bill that is not for a month.
    month date CHECK (extract(day FROM month) = 1),
    title text NOT NULL CHECK (length(btrim(title)) > 0),
    status text NOT NULL DEFAULT 'in_review' CHECK (status IN ('in_review', 'published', 'discarded')),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    published_by uuid REFERENCES identity.users(id),
    published_at timestamptz,
    UNIQUE (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    CHECK (num_nonnulls(published_by, published_at) = CASE status WHEN 'published' THEN 2 ELSE 0 END)
);
CREATE INDEX payer_runs_by_book ON finance.payer_runs (book_id, created_at DESC, id DESC);

CREATE TABLE finance.payer_bills (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    run_id uuid NOT NULL,
    payer_id uuid NOT NULL,
    number integer,
    -- Apart from the numbers of the bills for homes, so that nobody mixes them up.
    label text GENERATED ALWAYS AS ('N' || number::text) STORED,
    -- The payer as it was when the bill was written.
    bill_to text NOT NULL,
    address text,
    tax_number text,
    issue_on date NOT NULL,
    due_on date NOT NULL,
    total_minor bigint NOT NULL CHECK (total_minor > 0),
    paid_minor bigint NOT NULL DEFAULT 0 CHECK (paid_minor BETWEEN 0 AND total_minor),
    open_minor bigint GENERATED ALWAYS AS (total_minor - paid_minor) STORED,
    status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published', 'cancelled', 'discarded')),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, book_id, id),
    UNIQUE (book_id, number),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, run_id) REFERENCES finance.payer_runs (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, payer_id) REFERENCES finance.payers (tenant_id, book_id, id),
    CHECK (due_on >= issue_on),
    CHECK ((status IN ('published', 'cancelled')) = (number IS NOT NULL)),
    CHECK (status = 'published' OR paid_minor = 0)
);
CREATE INDEX payer_bills_by_run ON finance.payer_bills (run_id);
CREATE INDEX payer_bills_by_payer ON finance.payer_bills (payer_id, issue_on DESC);
CREATE INDEX payer_bills_open ON finance.payer_bills (book_id, due_on) WHERE status = 'published' AND open_minor > 0;
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON finance.payer_bills FOR EACH ROW
    EXECUTE FUNCTION finance.keep_record('paid_minor', 'status', 'open_minor', 'label');

CREATE TABLE finance.payer_bill_lines (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    bill_id uuid NOT NULL,
    position smallint NOT NULL,
    due_id uuid,
    tax_id uuid,
    account_id uuid NOT NULL,
    description text NOT NULL CHECK (length(btrim(description)) > 0),
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    UNIQUE (bill_id, position),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, bill_id) REFERENCES finance.payer_bills (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, due_id) REFERENCES finance.payer_dues (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, tax_id) REFERENCES finance.taxes (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, account_id) REFERENCES finance.accounts (tenant_id, book_id, id),
    CHECK (num_nonnulls(due_id, tax_id) <= 1)
);
CREATE INDEX payer_bill_lines_by_due ON finance.payer_bill_lines (due_id) WHERE due_id IS NOT NULL;
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON finance.payer_bill_lines
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();

CREATE TABLE finance.payer_payments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    bill_id uuid NOT NULL,
    number integer NOT NULL,
    money_account_id uuid NOT NULL,
    method text NOT NULL CHECK (method IN ('transfer', 'upi', 'cheque', 'cash', 'other')),
    reference text,
    received_on date NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    status text NOT NULL DEFAULT 'received' CHECK (status IN ('received', 'reversed')),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, book_id, id),
    UNIQUE (book_id, number),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, bill_id) REFERENCES finance.payer_bills (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, money_account_id) REFERENCES finance.money_accounts (tenant_id, book_id, id)
);
CREATE INDEX payer_payments_by_bill ON finance.payer_payments (bill_id);
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON finance.payer_payments FOR EACH ROW EXECUTE FUNCTION finance.keep_record('status');

-- A bill or payment of somebody who owns no home is taken back like every other: a second person decides.
ALTER TABLE finance.corrections ADD COLUMN payer_bill_id uuid, ADD COLUMN payer_payment_id uuid,
    ADD FOREIGN KEY (tenant_id, book_id, payer_bill_id) REFERENCES finance.payer_bills (tenant_id, book_id, id),
    ADD FOREIGN KEY (tenant_id, book_id, payer_payment_id) REFERENCES finance.payer_payments (tenant_id, book_id, id),
    DROP CONSTRAINT corrections_kind_check,
    DROP CONSTRAINT corrections_one_subject,
    DROP CONSTRAINT corrections_subject_fits,
    ADD CONSTRAINT corrections_kind_check CHECK (kind IN ('invoice', 'payment', 'refund', 'expense', 'journal', 'credit_note', 'discount', 'deposit',
        'deposit_return', 'deposit_keep', 'payer_bill', 'payer_payment')),
    ADD CONSTRAINT corrections_one_subject CHECK (num_nonnulls(invoice_id, payment_id, expense_id, journal_id, deposit_id, payer_bill_id, payer_payment_id) = 1),
    ADD CONSTRAINT corrections_subject_fits CHECK (CASE
        WHEN kind IN ('invoice', 'credit_note', 'discount') THEN invoice_id
        WHEN kind LIKE 'deposit%' THEN deposit_id
        WHEN kind = 'expense' THEN expense_id
        WHEN kind = 'journal' THEN journal_id
        WHEN kind = 'payer_bill' THEN payer_bill_id
        WHEN kind = 'payer_payment' THEN payer_payment_id
        ELSE payment_id END IS NOT NULL);
DROP INDEX finance.corrections_one_open;
CREATE UNIQUE INDEX corrections_one_open ON finance.corrections
    ((COALESCE(invoice_id, payment_id, expense_id, journal_id, deposit_id, payer_bill_id, payer_payment_id))) WHERE status = 'pending';

-- Shared places

-- Places that are alike, such as two tennis courts. A home can book all of them together only so often.
CREATE TABLE amenity.place_groups (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    max_per_month smallint NOT NULL CHECK (max_per_month BETWEEN 1 AND 100),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);
CREATE UNIQUE INDEX place_groups_one_per_name ON amenity.place_groups (society_id, lower(name));
ALTER TABLE amenity.places ADD COLUMN group_id uuid,
    ADD FOREIGN KEY (tenant_id, society_id, group_id) REFERENCES amenity.place_groups (tenant_id, society_id, id);

-- Who would like a time that somebody else has. The first in line gets an offer, and the time is held until it ends.
CREATE TABLE amenity.waiting (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    place_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    -- Whoever moves in later does not see it.
    household_since date NOT NULL,
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL,
    status text NOT NULL DEFAULT 'waiting' CHECK (status IN ('waiting', 'offered', 'booked', 'left', 'passed')),
    offered_until timestamptz,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, place_id) REFERENCES amenity.places (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    CHECK (ends_at > starts_at),
    CHECK (status <> 'offered' OR offered_until IS NOT NULL)
);
CREATE UNIQUE INDEX waiting_once ON amenity.waiting (place_id, unit_id, starts_at) WHERE status IN ('waiting', 'offered');
CREATE INDEX waiting_in_line ON amenity.waiting (place_id, created_at) WHERE status IN ('waiting', 'offered');
CREATE INDEX waiting_by_unit ON amenity.waiting (unit_id) WHERE status IN ('waiting', 'offered');

-- Which kinds of work somebody knows. Without any entry for a kind, everybody of the team counts as knowing it.
CREATE TABLE maintenance.skills (
    user_id uuid NOT NULL REFERENCES identity.users(id),
    category_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    PRIMARY KEY (user_id, category_id),
    FOREIGN KEY (tenant_id, society_id, category_id) REFERENCES maintenance.categories (tenant_id, society_id, id)
);
CREATE INDEX skills_by_category ON maintenance.skills (category_id);

-- A visitor who scans the code at a gate asks a home by themselves

-- The hash of what the printed code holds. A new code makes the old print worthless. Null while a gate has none.
ALTER TABLE security.gates ADD COLUMN ask_hash bytea;
CREATE UNIQUE INDEX gates_by_ask_hash ON security.gates (ask_hash) WHERE ask_hash IS NOT NULL;
ALTER TABLE security.visits
    DROP CONSTRAINT visits_kind_check,
    ADD CONSTRAINT visits_kind_check CHECK (kind IN ('pass', 'walk_in', 'helper', 'override', 'society', 'scan')),
    DROP CONSTRAINT visits_check2,
    ADD CONSTRAINT visits_asks_home CHECK (kind NOT IN ('walk_in', 'scan') OR unit_id IS NOT NULL AND answer_by IS NOT NULL),
    DROP CONSTRAINT visits_made_by,
    ADD CONSTRAINT visits_made_by CHECK (num_nonnulls(created_by, reader_id) = CASE kind WHEN 'scan' THEN 0 ELSE 1 END);
ALTER TABLE security.gate_events
    DROP CONSTRAINT gate_events_made_by,
    ADD CONSTRAINT gate_events_made_by CHECK (num_nonnulls(actor_id, reader_id) = 1 OR kind = 'asked' AND num_nonnulls(actor_id, reader_id) = 0);

-- In which order somebody wants the parts of their start page, and which of them they left out.
CREATE TABLE identity.start_pages (
    user_id uuid NOT NULL REFERENCES identity.users(id),
    society_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    parts text[] NOT NULL CHECK (cardinality(parts) <= 30),
    hidden text[] NOT NULL CHECK (cardinality(hidden) <= 30),
    PRIMARY KEY (user_id, society_id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);

GRANT SELECT, INSERT, DELETE ON finance.charge_steps, finance.budget_months, maintenance.skills TO communityos_app;
GRANT SELECT, INSERT ON finance.payer_bill_lines TO communityos_app;
GRANT SELECT, INSERT, UPDATE ON finance.payers, finance.payer_runs, finance.payer_bills, finance.payer_payments, amenity.waiting, identity.start_pages
    TO communityos_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON finance.payer_dues, amenity.place_groups TO communityos_app;

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['finance.charge_steps', 'finance.budget_months', 'finance.payers', 'finance.payer_dues', 'finance.payer_runs', 'finance.payer_bills',
        'finance.payer_bill_lines', 'finance.payer_payments', 'amenity.place_groups', 'amenity.waiting', 'maintenance.skills', 'identity.start_pages']
    LOOP
        EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %s USING ((SELECT platform.is_system_scope())
            OR tenant_id = (SELECT platform.current_tenant_id()))', t);
    END LOOP;
END
$$;
