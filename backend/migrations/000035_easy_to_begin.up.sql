-- Easy to begin with: reports of problems, a guide for a new society, lower bills for shops and a link to them, and a
-- copy of what is stored about a person. See ADR-0080 to ADR-0083.

-- Somebody says that the application does not work as it should. Their society reads it, and can pass it on to us.

CREATE TABLE platform.problem_reports (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES platform.tenants(id),
    -- Null when it was written in the workspace of the account. Nobody but us can help there, so it is passed on at once.
    society_id uuid,
    reported_by uuid NOT NULL REFERENCES identity.users(id),
    -- The address of the screen, without anything behind a question mark.
    page text NOT NULL CHECK (page ~ '^/([a-zA-Z0-9_-][a-zA-Z0-9_./-]*)?$' AND length(page) <= 200),
    words text NOT NULL CHECK (length(btrim(words)) > 0),
    picture_id uuid,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'closed')),
    -- What the office tells the person who wrote it.
    answer text,
    closed_by uuid REFERENCES identity.users(id),
    closed_at timestamptz,
    passed_on_by uuid REFERENCES identity.users(id),
    passed_on_at timestamptz,
    -- What the office adds for us, and whether we may see the picture.
    passed_note text,
    picture_passed boolean NOT NULL DEFAULT false,
    -- What we tell the office.
    our_answer text,
    answered_by uuid REFERENCES identity.users(id),
    answered_at timestamptz,
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    FOREIGN KEY (tenant_id, society_id, picture_id) REFERENCES documents.files (tenant_id, society_id, id),
    CHECK (society_id IS NOT NULL OR passed_on_at IS NOT NULL AND picture_id IS NULL),
    CHECK (num_nonnulls(closed_by, closed_at) = CASE status WHEN 'closed' THEN 2 ELSE 0 END),
    CHECK (num_nonnulls(passed_on_by, passed_on_at) IN (0, 2)),
    CHECK (passed_on_at IS NOT NULL OR passed_note IS NULL AND NOT picture_passed),
    CHECK (num_nonnulls(our_answer, answered_by, answered_at) IN (0, 3)),
    CHECK (answered_at IS NULL OR passed_on_at IS NOT NULL)
);
CREATE INDEX problem_reports_by_society ON platform.problem_reports (society_id, created_at DESC, id DESC);
CREATE INDEX problem_reports_by_person ON platform.problem_reports (reported_by, created_at DESC);
CREATE INDEX problem_reports_passed_on ON platform.problem_reports (passed_on_at DESC, id DESC) WHERE passed_on_at IS NOT NULL;

-- Steps of the guide for a new society that its office does not need. All else follows from what is there.
CREATE TABLE platform.setup_skips (
    society_id uuid NOT NULL,
    step text NOT NULL CHECK (length(step) BETWEEN 1 AND 40),
    tenant_id uuid NOT NULL,
    skipped_by uuid NOT NULL REFERENCES identity.users(id),
    skipped_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (society_id, step),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);

-- Bills of those who own no home

-- A bill can be reduced after it was sent. What is left of it is what "open_minor" says.
ALTER TABLE finance.payer_bills
    ADD COLUMN credited_minor bigint NOT NULL DEFAULT 0,
    ADD CONSTRAINT payer_bills_credited_check CHECK (credited_minor >= 0 AND paid_minor + credited_minor <= total_minor
        AND (status = 'published' OR credited_minor = 0));
DROP TRIGGER keep_record ON finance.payer_bills;
-- The open amount is worked out, and no other table knows this column yet.
DROP INDEX finance.payer_bills_open;
ALTER TABLE finance.payer_bills DROP COLUMN open_minor;
ALTER TABLE finance.payer_bills ADD COLUMN open_minor bigint GENERATED ALWAYS AS (total_minor - credited_minor - paid_minor) STORED NOT NULL;
CREATE INDEX payer_bills_open ON finance.payer_bills (book_id, due_on) WHERE status = 'published' AND open_minor > 0;
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON finance.payer_bills FOR EACH ROW
    EXECUTE FUNCTION finance.keep_record('paid_minor', 'credited_minor', 'status', 'open_minor', 'label');

ALTER TABLE finance.payer_bill_lines ADD CONSTRAINT payer_bill_lines_in_book UNIQUE (tenant_id, book_id, id);
ALTER TABLE finance.corrections
    DROP CONSTRAINT corrections_kind_check,
    DROP CONSTRAINT corrections_subject_fits,
    ADD CONSTRAINT corrections_kind_check CHECK (kind IN ('invoice', 'payment', 'refund', 'expense', 'journal', 'credit_note', 'discount', 'deposit',
        'deposit_return', 'deposit_keep', 'payer_bill', 'payer_payment', 'payer_credit')),
    ADD CONSTRAINT corrections_subject_fits CHECK (CASE
        WHEN kind IN ('invoice', 'credit_note', 'discount') THEN invoice_id
        WHEN kind LIKE 'deposit%' THEN deposit_id
        WHEN kind = 'expense' THEN expense_id
        WHEN kind = 'journal' THEN journal_id
        WHEN kind IN ('payer_bill', 'payer_credit') THEN payer_bill_id
        WHEN kind = 'payer_payment' THEN payer_payment_id
        ELSE payment_id END IS NOT NULL);

-- By how much a reduction lowers each line of such a bill.
CREATE TABLE finance.payer_correction_lines (
    correction_id uuid NOT NULL,
    payer_bill_line_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    PRIMARY KEY (correction_id, payer_bill_line_id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, correction_id) REFERENCES finance.corrections (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, payer_bill_line_id) REFERENCES finance.payer_bill_lines (tenant_id, book_id, id)
);
CREATE INDEX payer_correction_lines_by_line ON finance.payer_correction_lines (payer_bill_line_id);
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON finance.payer_correction_lines
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();

-- A shop sees and prints its bills with a link, without a login. Only a hash of the link is stored.
CREATE TABLE finance.payer_links (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    payer_id uuid NOT NULL,
    token_hash bytea NOT NULL UNIQUE CHECK (length(token_hash) = 32),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    last_opened_at timestamptz,
    stopped_at timestamptz,
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, payer_id) REFERENCES finance.payers (tenant_id, book_id, id)
);
CREATE UNIQUE INDEX payer_links_one_per_payer ON finance.payer_links (payer_id) WHERE stopped_at IS NULL;

-- Files that a person asked for with what is stored about them. Each is deleted after a short time; that it existed stays.
CREATE TABLE identity.data_copies (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES identity.users(id),
    storage_key text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    removed_at timestamptz
);
CREATE INDEX data_copies_by_person ON identity.data_copies (user_id, created_at DESC);
CREATE INDEX data_copies_to_remove ON identity.data_copies (expires_at) WHERE removed_at IS NULL;

GRANT SELECT, INSERT ON platform.problem_reports, finance.payer_correction_lines, finance.payer_links, identity.data_copies TO communityos_app;
GRANT UPDATE (picture_id, status, answer, closed_by, closed_at, passed_on_by, passed_on_at, passed_note, picture_passed, our_answer, answered_by, answered_at)
    ON platform.problem_reports TO communityos_app;
GRANT UPDATE (last_opened_at, stopped_at) ON finance.payer_links TO communityos_app;
GRANT UPDATE (removed_at) ON identity.data_copies TO communityos_app;
GRANT SELECT, INSERT, DELETE ON platform.setup_skips TO communityos_app;

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['platform.problem_reports', 'platform.setup_skips', 'finance.payer_correction_lines', 'finance.payer_links']
    LOOP
        EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %s USING ((SELECT platform.is_system_scope())
            OR tenant_id = (SELECT platform.current_tenant_id()))', t);
    END LOOP;
END
$$;
-- Nobody but the person, and no customer, has anything to do with these.
ALTER TABLE identity.data_copies ENABLE ROW LEVEL SECURITY;
CREATE POLICY system_only ON identity.data_copies USING ((SELECT platform.is_system_scope()));

INSERT INTO iam.permissions (code, is_read, inherits_to_club, module, when_suspended, description) VALUES
    ('society.problem.manage', false, false, 'core', false, 'Answer reports about problems with the application, and pass them on');
WITH wanted (role, access, codes) AS (VALUES
    ('tenant_admin', 'any', '{society.problem.manage}'::text[]),
    ('society_admin', 'any', '{society.problem.manage}'),
    ('secretary', 'any', '{society.problem.manage}'))
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, w.access
FROM wanted w CROSS JOIN LATERAL unnest(w.codes) c
LEFT JOIN iam.roles r ON r.code = w.role AND r.society_id IS NULL
LEFT JOIN iam.permissions p ON p.code = c;

-- For the copy of one's own data.
CREATE INDEX ticket_updates_by_person ON maintenance.ticket_updates (actor_id) WHERE kind = 'comment';
