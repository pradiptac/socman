-- Books, journals, dues, bills, payments, expenses, corrections and bank reconciliation.
-- See ADR-0018 for the books, and ADR-0019 for bills and payments.

-- Who owns a unit today, and since when that person has.
CREATE VIEW property.unit_owners WITH (security_invoker = true) AS
WITH today AS (
    SELECT id AS society_id, (now() AT TIME ZONE timezone)::date AS day FROM platform.societies
)
SELECT DISTINCT o.tenant_id, o.society_id, o.unit_id, o.resident_id, r.user_id, r.display_name,
    (SELECT min(p.valid_from) FROM property.ownerships p WHERE p.unit_id = o.unit_id AND p.resident_id = o.resident_id
        AND p.verification_status = 'verified') AS since
FROM property.ownerships o
JOIN resident.residents r ON r.id = o.resident_id
JOIN today t ON t.society_id = o.society_id
WHERE o.verification_status = 'verified' AND o.valid_from <= t.day AND (o.valid_until IS NULL OR o.valid_until > t.day);

CREATE SCHEMA finance;
GRANT USAGE ON SCHEMA finance TO communityos_app;

-- Who the money belongs to in law.
CREATE TABLE finance.legal_entities (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    registration_number text,
    tax_number text,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);

-- One set of accounts. The society has one, and later each club has its own.
CREATE TABLE finance.books (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    legal_entity_id uuid NOT NULL,
    -- Refers to a club once there are clubs (Phase 7).
    club_id uuid,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    currency char(3) NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    -- The month in which the financial year starts.
    first_month smallint NOT NULL CHECK (first_month BETWEEN 1 AND 12),
    -- How to pay, as it stands on every bill.
    payment_details text,
    due_days smallint NOT NULL DEFAULT 10 CHECK (due_days BETWEEN 0 AND 90),
    -- Someone who writes an entry by hand may post it alone up to this amount.
    own_entry_limit_minor bigint NOT NULL DEFAULT 0 CHECK (own_entry_limit_minor >= 0),
    -- A fixed amount, or hundredths of a percent, for each month in which something is overdue.
    late_fee_kind text NOT NULL DEFAULT 'none' CHECK (late_fee_kind IN ('none', 'fixed', 'percent')),
    late_fee_value bigint NOT NULL DEFAULT 0 CHECK (late_fee_value >= 0),
    late_fee_grace_days smallint NOT NULL DEFAULT 0 CHECK (late_fee_grace_days BETWEEN 0 AND 365),
    -- Who confirmed that the society may charge it.
    late_fee_basis text,
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, legal_entity_id) REFERENCES finance.legal_entities (tenant_id, society_id, id),
    CHECK (late_fee_kind = 'none' OR late_fee_value > 0 AND length(btrim(late_fee_basis)) > 0),
    CHECK (late_fee_kind <> 'percent' OR late_fee_value <= 1000)
);
CREATE UNIQUE INDEX books_one_per_society ON finance.books (society_id) WHERE club_id IS NULL;
CREATE UNIQUE INDEX books_one_per_club ON finance.books (club_id) WHERE club_id IS NOT NULL;

-- The last number given out in a book.
CREATE TABLE finance.counters (
    book_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('journal', 'invoice', 'payment', 'expense', 'correction')),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    last integer NOT NULL DEFAULT 0,
    PRIMARY KEY (book_id, kind),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id)
);

CREATE TABLE finance.fiscal_years (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    name text NOT NULL,
    starts_on date NOT NULL,
    ends_on date NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    CHECK (ends_on > starts_on),
    EXCLUDE USING gist (book_id WITH =, daterange(starts_on, ends_on, '[]') WITH &&)
);

-- A month of a book. Nothing can be posted into it once it is closed.
CREATE TABLE finance.periods (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    fiscal_year_id uuid NOT NULL,
    starts_on date NOT NULL,
    ends_on date NOT NULL,
    status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'closed')),
    closed_by uuid REFERENCES identity.users(id),
    closed_at timestamptz,
    UNIQUE (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, fiscal_year_id) REFERENCES finance.fiscal_years (tenant_id, book_id, id),
    CHECK (ends_on >= starts_on),
    CHECK ((status = 'closed') = (closed_at IS NOT NULL)),
    CHECK ((closed_at IS NULL) = (closed_by IS NULL)),
    EXCLUDE USING gist (book_id WITH =, daterange(starts_on, ends_on, '[]') WITH &&)
);

CREATE TABLE finance.accounts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    code text NOT NULL CHECK (code ~ '^[0-9]{3,8}$'),
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    type text NOT NULL CHECK (type IN ('asset', 'liability', 'equity', 'income', 'expense')),
    -- What the application itself uses the account for. On "dues" and "credit" only it posts, so that they
    -- always agree with the bills and payments.
    purpose text CHECK (purpose IN ('dues', 'credit', 'opening', 'late_fee', 'money')),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'closed')),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, book_id, id),
    UNIQUE (book_id, code),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    CHECK (purpose IS NULL OR type = CASE purpose WHEN 'dues' THEN 'asset' WHEN 'money' THEN 'asset'
        WHEN 'credit' THEN 'liability' WHEN 'opening' THEN 'equity' ELSE 'income' END)
);
CREATE UNIQUE INDEX accounts_one_per_name ON finance.accounts (book_id, lower(name));
CREATE UNIQUE INDEX accounts_one_per_purpose ON finance.accounts (book_id, purpose) WHERE purpose <> 'money';

-- Where the money is: a bank account or a cash box. Its balance is that of its account in the books.
CREATE TABLE finance.money_accounts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    account_id uuid NOT NULL UNIQUE,
    -- "clearing" holds what a payment provider has taken in and not yet paid out.
    kind text NOT NULL CHECK (kind IN ('bank', 'cash', 'clearing')),
    bank_name text,
    -- The last digits only, to tell accounts apart.
    ending text CHECK (ending ~ '^[0-9]{2,4}$'),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, account_id) REFERENCES finance.accounts (tenant_id, book_id, id)
);

CREATE TABLE finance.journals (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    number integer,
    posted_on date NOT NULL,
    period_id uuid,
    -- What it came from. "settlement" uses credit of a unit for its bills.
    source_type text NOT NULL CHECK (source_type IN ('manual', 'invoice', 'payment', 'settlement', 'expense', 'correction')),
    source_id uuid,
    narration text NOT NULL CHECK (length(btrim(narration)) > 0),
    status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'posted', 'discarded')),
    reverses_id uuid UNIQUE,
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    posted_by uuid REFERENCES identity.users(id),
    posted_at timestamptz,
    UNIQUE (tenant_id, book_id, id),
    UNIQUE (book_id, number),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, period_id) REFERENCES finance.periods (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, reverses_id) REFERENCES finance.journals (tenant_id, book_id, id),
    CHECK (num_nulls(number, period_id, posted_by, posted_at) = CASE status WHEN 'posted' THEN 0 ELSE 4 END),
    CHECK ((source_type = 'manual') = (source_id IS NULL))
);
-- The same bill, payment or correction is never posted twice.
CREATE UNIQUE INDEX journals_one_per_source ON finance.journals (source_type, source_id)
    WHERE source_type NOT IN ('manual', 'settlement');
CREATE INDEX journals_by_date ON finance.journals (book_id, posted_on, number) WHERE status = 'posted';

CREATE TABLE finance.journal_lines (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    journal_id uuid NOT NULL,
    position integer NOT NULL,
    account_id uuid NOT NULL,
    debit_minor bigint NOT NULL DEFAULT 0 CHECK (debit_minor >= 0),
    credit_minor bigint NOT NULL DEFAULT 0 CHECK (credit_minor >= 0),
    -- The unit whose dues or credit it changes.
    unit_id uuid,
    note text,
    UNIQUE (tenant_id, book_id, id),
    UNIQUE (journal_id, position),
    FOREIGN KEY (tenant_id, book_id, journal_id) REFERENCES finance.journals (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, account_id) REFERENCES finance.accounts (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    CHECK ((debit_minor > 0) <> (credit_minor > 0))
);
CREATE INDEX journal_lines_by_account ON finance.journal_lines (account_id, journal_id);
CREATE INDEX journal_lines_by_unit ON finance.journal_lines (unit_id, account_id) WHERE unit_id IS NOT NULL;

-- An entry starts as a draft with its lines and becomes final by posting. Posting checks what no
-- constraint can: that the entry balances, and that its month is open. Closing a month waits for it.
CREATE FUNCTION finance.guard_journal() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    n integer;
    balance numeric;
    month finance.periods;
BEGIN
    IF TG_OP = 'INSERT' THEN
        IF NEW.status <> 'draft' THEN
            RAISE EXCEPTION 'an entry starts as a draft' USING ERRCODE = 'restrict_violation';
        END IF;
        RETURN NEW;
    END IF;
    IF TG_OP = 'DELETE' OR OLD.status <> 'draft' THEN
        RAISE EXCEPTION 'entry % is final', OLD.id USING ERRCODE = 'restrict_violation';
    END IF;
    IF NEW.status = 'posted' THEN
        SELECT count(*), COALESCE(sum(debit_minor), 0) - COALESCE(sum(credit_minor), 0) INTO n, balance
        FROM finance.journal_lines WHERE journal_id = NEW.id;
        IF n < 2 OR balance <> 0 THEN
            RAISE EXCEPTION 'entry % does not balance', NEW.id USING ERRCODE = 'check_violation', CONSTRAINT = 'journals_balance';
        END IF;
        SELECT * INTO month FROM finance.periods
        WHERE book_id = NEW.book_id AND NEW.posted_on BETWEEN starts_on AND ends_on FOR SHARE;
        IF month.id IS NULL THEN
            RAISE EXCEPTION 'no month for %', NEW.posted_on USING ERRCODE = 'check_violation', CONSTRAINT = 'journals_no_period';
        ELSIF month.status <> 'open' THEN
            RAISE EXCEPTION 'the month of % is closed', NEW.posted_on USING ERRCODE = 'check_violation', CONSTRAINT = 'journals_period_closed';
        END IF;
        NEW.period_id := month.id;
    END IF;
    RETURN NEW;
END
$$;
CREATE TRIGGER guard BEFORE INSERT OR UPDATE OR DELETE ON finance.journals
    FOR EACH ROW EXECUTE FUNCTION finance.guard_journal();

CREATE FUNCTION finance.guard_journal_line() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    line finance.journal_lines := CASE TG_OP WHEN 'DELETE' THEN OLD ELSE NEW END;
    state text;
BEGIN
    -- Locked, so that nobody posts the entry meanwhile.
    SELECT status INTO state FROM finance.journals WHERE id = line.journal_id FOR SHARE;
    IF state <> 'draft' OR TG_OP = 'UPDATE' AND OLD.journal_id <> NEW.journal_id THEN
        RAISE EXCEPTION 'entry % is final', line.journal_id USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN line;
END
$$;
CREATE TRIGGER guard BEFORE INSERT OR UPDATE OR DELETE ON finance.journal_lines
    FOR EACH ROW EXECUTE FUNCTION finance.guard_journal_line();
CREATE TRIGGER no_truncate BEFORE TRUNCATE ON finance.journals
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();
CREATE TRIGGER no_truncate BEFORE TRUNCATE ON finance.journal_lines
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();

-- A tax that is added to charges. The application knows no rates: each needs a word on who confirmed it.
CREATE TABLE finance.taxes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    -- Hundredths of a percent.
    rate_basis_points integer NOT NULL CHECK (rate_basis_points BETWEEN 1 AND 10000),
    account_id uuid NOT NULL,
    basis text NOT NULL CHECK (length(btrim(basis)) > 0),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'closed')),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, account_id) REFERENCES finance.accounts (tenant_id, book_id, id)
);
CREATE UNIQUE INDEX taxes_one_per_name ON finance.taxes (book_id, lower(name));

-- What units pay every month.
CREATE TABLE finance.charges (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    account_id uuid NOT NULL,
    -- The same for every unit, by area, or an amount for each unit in charge_units.
    method text NOT NULL CHECK (method IN ('per_unit', 'per_sq_m', 'per_sq_ft', 'by_unit')),
    amount_minor bigint CHECK (amount_minor > 0),
    -- Kinds of units that pay it. Null for all.
    unit_types text[] CHECK (cardinality(unit_types) > 0),
    -- Months, each as its first day. The last one is included.
    first_month date NOT NULL CHECK (extract(day FROM first_month) = 1),
    last_month date CHECK (extract(day FROM last_month) = 1 AND last_month >= first_month),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, account_id) REFERENCES finance.accounts (tenant_id, book_id, id),
    CHECK ((method = 'by_unit') = (amount_minor IS NULL))
);

CREATE TABLE finance.charge_units (
    charge_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    PRIMARY KEY (charge_id, unit_id),
    FOREIGN KEY (tenant_id, book_id, charge_id) REFERENCES finance.charges (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id)
);

CREATE TABLE finance.charge_taxes (
    charge_id uuid NOT NULL,
    tax_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    book_id uuid NOT NULL,
    PRIMARY KEY (charge_id, tax_id),
    FOREIGN KEY (tenant_id, book_id, charge_id) REFERENCES finance.charges (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, tax_id) REFERENCES finance.taxes (tenant_id, book_id, id)
);

-- Bills that are prepared, checked and sent together: those of a month, or extra ones for some units.
CREATE TABLE finance.billing_runs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    month date CHECK (extract(day FROM month) = 1),
    title text NOT NULL CHECK (length(btrim(title)) > 0),
    issue_on date NOT NULL,
    due_on date NOT NULL,
    -- What was left out or needs a look, as found when the bills were prepared.
    problems jsonb NOT NULL DEFAULT '[]',
    status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'in_review', 'published', 'discarded')),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    published_by uuid REFERENCES identity.users(id),
    published_at timestamptz,
    UNIQUE (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    CHECK (due_on >= issue_on),
    CHECK ((status = 'published') = (published_at IS NOT NULL)),
    CHECK ((published_at IS NULL) = (published_by IS NULL))
);
CREATE UNIQUE INDEX billing_runs_one_per_month ON finance.billing_runs (book_id, month) WHERE status <> 'discarded';

-- A bill. The unit owes it, and it names who owned the unit then.
CREATE TABLE finance.invoices (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    run_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    number integer,
    resident_id uuid,
    -- The name as it was then. Null when nobody was recorded as the owner.
    bill_to text,
    issue_on date NOT NULL,
    due_on date NOT NULL,
    total_minor bigint NOT NULL CHECK (total_minor > 0),
    -- The part of the total that is a late fee. No late fee is charged on it.
    late_fee_minor bigint NOT NULL DEFAULT 0 CHECK (late_fee_minor BETWEEN 0 AND total_minor),
    -- The sum of the allocations.
    paid_minor bigint NOT NULL DEFAULT 0 CONSTRAINT invoices_not_overpaid CHECK (paid_minor BETWEEN 0 AND total_minor),
    status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published', 'cancelled')),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, book_id, id),
    UNIQUE (book_id, number),
    UNIQUE (run_id, unit_id),
    FOREIGN KEY (tenant_id, book_id, run_id) REFERENCES finance.billing_runs (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, resident_id) REFERENCES resident.residents (tenant_id, society_id, id),
    CHECK ((status = 'draft') = (number IS NULL)),
    CHECK (status = 'published' OR paid_minor = 0),
    CHECK (due_on >= issue_on)
);
CREATE INDEX invoices_by_unit ON finance.invoices (unit_id, issue_on);
CREATE INDEX invoices_open ON finance.invoices (book_id, due_on) WHERE status = 'published' AND paid_minor < total_minor;

CREATE TABLE finance.invoice_lines (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    invoice_id uuid NOT NULL,
    position integer NOT NULL,
    kind text NOT NULL CHECK (kind IN ('charge', 'tax', 'late_fee', 'extra')),
    charge_id uuid,
    account_id uuid NOT NULL,
    description text NOT NULL CHECK (length(btrim(description)) > 0),
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    UNIQUE (invoice_id, position),
    FOREIGN KEY (tenant_id, book_id, invoice_id) REFERENCES finance.invoices (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, charge_id) REFERENCES finance.charges (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, account_id) REFERENCES finance.accounts (tenant_id, book_id, id)
);

-- Money that came in for a unit.
CREATE TABLE finance.payments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    number integer NOT NULL,
    unit_id uuid NOT NULL,
    payer text NOT NULL CHECK (length(btrim(payer)) > 0),
    money_account_id uuid NOT NULL,
    method text NOT NULL CHECK (method IN ('transfer', 'upi', 'cheque', 'cash', 'other')),
    -- The number of the cheque or transfer.
    reference text,
    received_on date NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    -- The sum of the allocations.
    allocated_minor bigint NOT NULL DEFAULT 0 CHECK (allocated_minor >= 0),
    refunded_minor bigint NOT NULL DEFAULT 0 CHECK (refunded_minor >= 0),
    note text,
    status text NOT NULL DEFAULT 'received' CHECK (status IN ('received', 'reversed')),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, book_id, id),
    UNIQUE (book_id, number),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, money_account_id) REFERENCES finance.money_accounts (tenant_id, book_id, id),
    CONSTRAINT payments_not_overused CHECK (allocated_minor + refunded_minor <= amount_minor),
    CHECK (status = 'received' OR allocated_minor + refunded_minor = 0)
);
-- One transfer may pay for several units, but for each of them only once.
CREATE UNIQUE INDEX payments_one_per_reference ON finance.payments (money_account_id, method, lower(reference), unit_id)
    WHERE status = 'received' AND reference IS NOT NULL;
CREATE INDEX payments_by_unit ON finance.payments (unit_id, received_on);

-- What a payment pays. Taken back by another row below zero.
CREATE TABLE finance.allocations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    payment_id uuid NOT NULL,
    invoice_id uuid NOT NULL,
    journal_id uuid NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor <> 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, book_id, payment_id) REFERENCES finance.payments (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, invoice_id) REFERENCES finance.invoices (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, journal_id) REFERENCES finance.journals (tenant_id, book_id, id)
);
CREATE INDEX allocations_by_payment ON finance.allocations (payment_id);
CREATE INDEX allocations_by_invoice ON finance.allocations (invoice_id);

-- Keeps both sums true. Their checks refuse an allocation of more than there is, or more than is owed.
CREATE FUNCTION finance.apply_allocation() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    UPDATE finance.payments SET allocated_minor = allocated_minor + NEW.amount_minor WHERE id = NEW.payment_id;
    UPDATE finance.invoices SET paid_minor = paid_minor + NEW.amount_minor WHERE id = NEW.invoice_id;
    RETURN NULL;
END
$$;
CREATE TRIGGER apply AFTER INSERT ON finance.allocations FOR EACH ROW EXECUTE FUNCTION finance.apply_allocation();

CREATE TABLE finance.expenses (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    number integer NOT NULL,
    paid_on date NOT NULL,
    payee text NOT NULL CHECK (length(btrim(payee)) > 0),
    description text NOT NULL CHECK (length(btrim(description)) > 0),
    account_id uuid NOT NULL,
    money_account_id uuid NOT NULL,
    method text NOT NULL CHECK (method IN ('transfer', 'upi', 'cheque', 'cash', 'other')),
    reference text,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    file_id uuid,
    status text NOT NULL DEFAULT 'paid' CHECK (status IN ('paid', 'reversed')),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, book_id, id),
    UNIQUE (book_id, number),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, account_id) REFERENCES finance.accounts (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, money_account_id) REFERENCES finance.money_accounts (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, file_id) REFERENCES documents.files (tenant_id, society_id, id)
);

-- Something posted that was wrong, or money that goes back. It counts once someone else has approved it.
CREATE TABLE finance.corrections (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    number integer NOT NULL,
    kind text NOT NULL CHECK (kind IN ('invoice', 'payment', 'refund', 'expense', 'journal')),
    invoice_id uuid,
    payment_id uuid,
    expense_id uuid,
    journal_id uuid,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    -- For a refund: where the money comes from, and how it is paid.
    money_account_id uuid,
    method text CHECK (method IN ('transfer', 'upi', 'cheque', 'cash', 'other')),
    reference text,
    reason text NOT NULL CHECK (length(btrim(reason)) > 0),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'withdrawn')),
    requested_by uuid NOT NULL REFERENCES identity.users(id),
    requested_at timestamptz NOT NULL DEFAULT now(),
    decided_by uuid REFERENCES identity.users(id),
    decided_at timestamptz,
    UNIQUE (tenant_id, book_id, id),
    UNIQUE (book_id, number),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, invoice_id) REFERENCES finance.invoices (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, payment_id) REFERENCES finance.payments (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, expense_id) REFERENCES finance.expenses (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, journal_id) REFERENCES finance.journals (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, money_account_id) REFERENCES finance.money_accounts (tenant_id, book_id, id),
    CHECK (num_nonnulls(invoice_id, payment_id, expense_id, journal_id) = 1),
    CHECK (CASE kind WHEN 'invoice' THEN invoice_id WHEN 'expense' THEN expense_id WHEN 'journal' THEN journal_id
        ELSE payment_id END IS NOT NULL),
    CHECK ((kind = 'refund') = (money_account_id IS NOT NULL)),
    CHECK ((money_account_id IS NULL) = (method IS NULL)),
    CHECK ((status = 'pending') = (decided_at IS NULL)),
    CHECK (status <> 'approved' OR decided_by <> requested_by)
);
CREATE UNIQUE INDEX corrections_one_open ON finance.corrections
    ((COALESCE(invoice_id, payment_id, expense_id, journal_id))) WHERE status = 'pending';

-- What the bank says at the end of a day, compared with the books.
CREATE TABLE finance.reconciliations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    money_account_id uuid NOT NULL,
    ends_on date NOT NULL,
    -- The balance on the statement, below zero for an overdraft.
    closing_minor bigint NOT NULL,
    status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'finished', 'discarded')),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    finished_by uuid REFERENCES identity.users(id),
    finished_at timestamptz,
    UNIQUE (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, money_account_id) REFERENCES finance.money_accounts (tenant_id, book_id, id),
    CHECK ((status = 'finished') = (finished_at IS NOT NULL)),
    CHECK ((finished_at IS NULL) = (finished_by IS NULL))
);
CREATE UNIQUE INDEX reconciliations_one_open ON finance.reconciliations (money_account_id) WHERE status = 'open';
CREATE UNIQUE INDEX reconciliations_one_per_day ON finance.reconciliations (money_account_id, ends_on) WHERE status = 'finished';

-- Lines of the books that were found on a statement. Each is found once.
CREATE TABLE finance.reconciled_lines (
    journal_line_id uuid PRIMARY KEY,
    reconciliation_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    FOREIGN KEY (tenant_id, book_id, journal_line_id) REFERENCES finance.journal_lines (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, reconciliation_id) REFERENCES finance.reconciliations (tenant_id, book_id, id)
);
CREATE INDEX reconciled_lines_by_reconciliation ON finance.reconciled_lines (reconciliation_id);

-- What was sent, received or paid stays as it was. Only the columns that the trigger names can change, and
-- only a draft can be deleted.
CREATE FUNCTION finance.keep_record() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    -- Without arguments TG_ARGV is null.
    free text[] := COALESCE(TG_ARGV, '{}');
BEGIN
    IF to_jsonb(OLD)->>'status' IN ('draft', 'open') THEN
        RETURN CASE TG_OP WHEN 'DELETE' THEN OLD ELSE NEW END;
    END IF;
    IF TG_OP = 'DELETE' OR to_jsonb(OLD) - free IS DISTINCT FROM to_jsonb(NEW) - free THEN
        RAISE EXCEPTION '%.% keeps its records', TG_TABLE_SCHEMA, TG_TABLE_NAME USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END
$$;
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON finance.invoices
    FOR EACH ROW EXECUTE FUNCTION finance.keep_record('paid_minor', 'status');
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON finance.payments
    FOR EACH ROW EXECUTE FUNCTION finance.keep_record('allocated_minor', 'refunded_minor', 'status');
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON finance.expenses
    FOR EACH ROW EXECUTE FUNCTION finance.keep_record('file_id', 'status');
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON finance.corrections
    FOR EACH ROW EXECUTE FUNCTION finance.keep_record('status', 'decided_by', 'decided_at');
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON finance.reconciliations
    FOR EACH ROW EXECUTE FUNCTION finance.keep_record();

-- The lines of a bill or a reconciliation change only as long as it does.
CREATE FUNCTION finance.keep_lines() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    line jsonb := to_jsonb(CASE TG_OP WHEN 'DELETE' THEN OLD ELSE NEW END);
    state text;
BEGIN
    IF TG_TABLE_NAME = 'invoice_lines' THEN
        SELECT status INTO state FROM finance.invoices WHERE id = (line->>'invoice_id')::uuid FOR SHARE;
    ELSE
        SELECT status INTO state FROM finance.reconciliations WHERE id = (line->>'reconciliation_id')::uuid FOR SHARE;
    END IF;
    IF TG_OP = 'UPDATE' OR state NOT IN ('draft', 'open') THEN
        RAISE EXCEPTION '%.% keeps its records', TG_TABLE_SCHEMA, TG_TABLE_NAME USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN CASE TG_OP WHEN 'DELETE' THEN OLD ELSE NEW END;
END
$$;
CREATE TRIGGER keep_lines BEFORE INSERT OR UPDATE OR DELETE ON finance.invoice_lines
    FOR EACH ROW EXECUTE FUNCTION finance.keep_lines();
CREATE TRIGGER keep_lines BEFORE INSERT OR UPDATE OR DELETE ON finance.reconciled_lines
    FOR EACH ROW EXECUTE FUNCTION finance.keep_lines();
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON finance.allocations
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();

-- Who may read a bill or a payment as their own: whoever owns the unit today, from the day they bought it.
-- What is still unpaid from before stays with the unit, so they see that too.
CREATE VIEW finance.invoice_readers WITH (security_invoker = true) AS
SELECT i.id AS invoice_id, o.user_id FROM finance.invoices i
JOIN property.unit_owners o ON o.unit_id = i.unit_id
WHERE o.user_id IS NOT NULL AND i.status <> 'draft'
    AND (i.issue_on >= o.since OR i.status = 'published' AND i.paid_minor < i.total_minor);
CREATE VIEW finance.payment_readers WITH (security_invoker = true) AS
SELECT p.id AS payment_id, o.user_id FROM finance.payments p
JOIN property.unit_owners o ON o.unit_id = p.unit_id
WHERE o.user_id IS NOT NULL AND p.received_on >= o.since;

-- Every posted line with its date.
CREATE VIEW finance.ledger WITH (security_invoker = true) AS
SELECT l.*, (l.debit_minor - l.credit_minor)::bigint AS change_minor, j.posted_on, j.number, j.narration, j.source_type, j.source_id
FROM finance.journal_lines l JOIN finance.journals j ON j.id = l.journal_id AND j.status = 'posted';

GRANT SELECT ON property.unit_owners, finance.invoice_readers, finance.payment_readers, finance.ledger TO communityos_app;
GRANT SELECT, INSERT, UPDATE ON finance.legal_entities, finance.books, finance.counters, finance.periods, finance.accounts,
    finance.money_accounts, finance.journals, finance.taxes, finance.charges, finance.billing_runs, finance.invoices,
    finance.payments, finance.expenses, finance.corrections, finance.reconciliations TO communityos_app;
GRANT SELECT, INSERT ON finance.fiscal_years, finance.allocations TO communityos_app;
GRANT SELECT, INSERT, DELETE ON finance.journal_lines, finance.charge_units, finance.charge_taxes, finance.invoice_lines,
    finance.reconciled_lines TO communityos_app;
GRANT DELETE ON finance.invoices TO communityos_app;

DO $$
DECLARE t text;
BEGIN
    FOR t IN SELECT format('finance.%I', tablename) FROM pg_tables WHERE schemaname = 'finance'
    LOOP
        EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %s USING (platform.is_system_scope()
            OR tenant_id = platform.current_tenant_id())', t);
    END LOOP;
END
$$;

ALTER TABLE communications.notifications DROP CONSTRAINT notifications_topic_check;
ALTER TABLE communications.notifications ADD CONSTRAINT notifications_topic_check
    CHECK (topic IN ('notices', 'meetings', 'approvals', 'requests', 'gate', 'maintenance', 'bills'));
ALTER TABLE communications.message_preferences ADD COLUMN bill_emails boolean NOT NULL DEFAULT true;

CREATE OR REPLACE FUNCTION communications.wants_email(person uuid, society uuid, about text, always boolean) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
    SELECT always OR COALESCE((
        SELECT CASE about WHEN 'notices' THEN p.notice_emails WHEN 'meetings' THEN p.meeting_emails
            WHEN 'approvals' THEN p.approval_emails WHEN 'gate' THEN p.gate_emails
            WHEN 'maintenance' THEN p.maintenance_emails WHEN 'bills' THEN p.bill_emails ELSE true END
        FROM communications.message_preferences p WHERE p.user_id = person AND p.society_id = society), true)
$$;

INSERT INTO iam.permissions (code, is_read, inherits_to_club, description) VALUES
    ('finance.book.manage', false, false, 'Open the books, set their rules, and close months'),
    ('finance.account.manage', false, false, 'Set up accounts, bank accounts and charges'),
    ('finance.expense.record', false, false, 'Record what was paid'),
    ('finance.bank.reconcile', false, false, 'Compare the books with the bank'),
    ('finance.correction.view', true, false, 'See corrections and refunds'),
    ('finance.correction.request', false, false, 'Ask for a correction or refund'),
    ('finance.correction.approve', false, false, 'Approve corrections and refunds of others');

WITH wanted (role, access, code) AS (
    SELECT v.role, v.access, unnest(v.codes) FROM (VALUES
        ('treasurer', 'any', '{finance.book.manage,finance.account.manage,finance.expense.record,finance.bank.reconcile,finance.correction.view,finance.correction.request,finance.correction.approve}'::text[]),
        ('accountant', 'any', '{finance.account.manage,finance.expense.record,finance.bank.reconcile,finance.correction.view,finance.correction.request}'),
        ('president', 'any', '{finance.invoice.approve,finance.correction.view,finance.correction.approve}'),
        ('internal_auditor', 'any', '{finance.correction.view}')
    ) AS v (role, access, codes)
)
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, w.access
FROM wanted w
LEFT JOIN iam.roles r ON r.code = w.role
LEFT JOIN iam.permissions p ON p.code = w.code;
