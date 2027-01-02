-- The smaller gaps of daily use and of the books: ADR-0073 to ADR-0077.

-- Shared places

ALTER TABLE amenity.places ADD COLUMN check_in boolean NOT NULL DEFAULT false;
ALTER TABLE amenity.bookings
    -- Whether somebody came. Null until the office or a guard has said so.
    ADD COLUMN came boolean,
    ADD COLUMN came_by uuid REFERENCES identity.users(id),
    -- When the home let the society down: it cancelled late by itself, or nobody came.
    ADD COLUMN missed_at timestamptz,
    ADD CONSTRAINT bookings_came_check CHECK ((came IS NULL) = (came_by IS NULL) AND (came IS NULL OR status = 'booked')),
    ADD CONSTRAINT bookings_missed_check CHECK (missed_at IS NULL OR status = 'cancelled' OR NOT came);
CREATE INDEX bookings_missed ON amenity.bookings (unit_id, missed_at) WHERE missed_at IS NOT NULL;
ALTER TABLE amenity.booking_events DROP CONSTRAINT booking_events_kind_check,
    ADD CONSTRAINT booking_events_kind_check CHECK (kind IN ('requested', 'booked', 'approved', 'declined', 'cancelled', 'lowered', 'came', 'stayed_away'));
ALTER TABLE amenity.settings
    -- Since when homes are paused. What they did before does not count. Null while the rule is off.
    ADD COLUMN pause_since timestamptz,
    ADD COLUMN pause_after smallint NOT NULL DEFAULT 3 CHECK (pause_after BETWEEN 2 AND 20),
    ADD COLUMN pause_within_days smallint NOT NULL DEFAULT 60 CHECK (pause_within_days BETWEEN 7 AND 365),
    ADD COLUMN pause_days smallint NOT NULL DEFAULT 14 CHECK (pause_days BETWEEN 1 AND 90);

-- A time in which a home cannot book. What led to one pause does not count for the next.
CREATE TABLE amenity.pauses (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    household_since date NOT NULL,
    -- How many times it took when it began.
    times smallint NOT NULL,
    starts_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    ends_at timestamptz NOT NULL,
    lifted_at timestamptz,
    -- Null when it ended because a booking was marked wrongly.
    lifted_by uuid REFERENCES identity.users(id),
    reason text,
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    CHECK (ends_at > starts_at),
    CHECK (lifted_at IS NOT NULL OR lifted_by IS NULL AND reason IS NULL)
);
CREATE INDEX pauses_by_unit ON amenity.pauses (unit_id, starts_at DESC);

-- A new code each day

ALTER TABLE security.passes ADD COLUMN daily_code boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT passes_daily_check CHECK (NOT daily_code OR NOT single_use);
-- The token of such a pass only opens the page with the code of the day. No gate lets anyone in with it.
ALTER TABLE security.credentials ADD COLUMN daily boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT credentials_daily_check CHECK (NOT daily OR pass_id IS NOT NULL),
    ADD UNIQUE (tenant_id, society_id, id);
CREATE TABLE security.day_codes (
    credential_id uuid NOT NULL,
    day date NOT NULL,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    -- The codes follow from the credential, the day and this number. It only moves on when six digits are taken already.
    attempt smallint NOT NULL,
    token_hash bytea NOT NULL UNIQUE,
    code_hash bytea NOT NULL,
    PRIMARY KEY (credential_id, day),
    UNIQUE (society_id, day, code_hash),
    FOREIGN KEY (tenant_id, society_id, credential_id) REFERENCES security.credentials (tenant_id, society_id, id)
);

-- What a home agreed with its household help. Only the people of that home read it: no permission opens it to others.

CREATE TABLE security.helper_wages (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    engagement_id uuid NOT NULL,
    first_month date NOT NULL CHECK (extract(day FROM first_month) = 1),
    per text NOT NULL CHECK (per IN ('month', 'day')),
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    set_by uuid NOT NULL REFERENCES identity.users(id),
    UNIQUE (engagement_id, first_month),
    FOREIGN KEY (tenant_id, society_id, engagement_id) REFERENCES security.helper_engagements (tenant_id, society_id, id)
);
-- Where the gate is wrong about a day: they worked elsewhere in the society, or came without passing it.
CREATE TABLE security.helper_days (
    engagement_id uuid NOT NULL,
    day date NOT NULL,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    worked boolean NOT NULL,
    PRIMARY KEY (engagement_id, day),
    FOREIGN KEY (tenant_id, society_id, engagement_id) REFERENCES security.helper_engagements (tenant_id, society_id, id)
);
-- What is added to a month, such as a gift, or taken off, such as for days missed.
CREATE TABLE security.helper_changes (
    engagement_id uuid NOT NULL,
    month date NOT NULL CHECK (extract(day FROM month) = 1),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor <> 0),
    note text,
    PRIMARY KEY (engagement_id, month),
    FOREIGN KEY (tenant_id, society_id, engagement_id) REFERENCES security.helper_engagements (tenant_id, society_id, id)
);
CREATE TABLE security.helper_payments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    engagement_id uuid NOT NULL,
    month date NOT NULL CHECK (extract(day FROM month) = 1),
    paid_on date NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    note text,
    entered_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, society_id, engagement_id) REFERENCES security.helper_engagements (tenant_id, society_id, id)
);
CREATE INDEX helper_payments_by_month ON security.helper_payments (engagement_id, month);

-- Small shops of neighbours

ALTER TABLE community.settings ADD COLUMN shops_on boolean NOT NULL DEFAULT true;
CREATE TABLE community.shops (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    owner_id uuid NOT NULL REFERENCES identity.users(id),
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    about text NOT NULL CHECK (length(btrim(about)) > 0),
    -- How people pay and get what they ordered. No money moves through the application.
    terms text,
    -- A shop can stay and take no orders for a while.
    takes_orders boolean NOT NULL DEFAULT true,
    status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'removed', 'closed')),
    removed_reason text,
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    CHECK ((status = 'removed') = (removed_reason IS NOT NULL))
);
CREATE UNIQUE INDEX shops_one_each ON community.shops (society_id, owner_id) WHERE status <> 'closed';
CREATE INDEX shops_by_name ON community.shops (society_id, lower(name), id);

-- What neighbours see: open, and by somebody who still owns or lives in a unit here.
CREATE VIEW community.shown_shops WITH (security_invoker = true) AS
SELECT x.id FROM community.shops x
WHERE x.status = 'open' AND NOT EXISTS (SELECT 1 FROM community.settings o WHERE o.society_id = x.society_id AND NOT o.shops_on)
    AND EXISTS (SELECT 1 FROM property.unit_people u WHERE u.user_id = x.owner_id AND u.society_id = x.society_id);

CREATE TABLE community.shop_items (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    shop_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    about text,
    price_minor bigint NOT NULL CHECK (price_minor >= 0),
    -- What the price is for, such as "box of 6".
    unit text NOT NULL CHECK (length(btrim(unit)) > 0),
    available boolean NOT NULL DEFAULT true,
    photo_file_id uuid,
    removed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, society_id, id),
    UNIQUE (tenant_id, shop_id, id),
    FOREIGN KEY (tenant_id, society_id, shop_id) REFERENCES community.shops (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, photo_file_id) REFERENCES documents.files (tenant_id, society_id, id)
);
CREATE INDEX shop_items_by_shop ON community.shop_items (shop_id, created_at);

CREATE TABLE community.shop_orders (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    shop_id uuid NOT NULL,
    number integer NOT NULL,
    buyer_id uuid NOT NULL REFERENCES identity.users(id),
    -- Where to bring it.
    unit_id uuid NOT NULL,
    note text,
    wanted_on date,
    total_minor bigint NOT NULL CHECK (total_minor >= 0),
    status text NOT NULL DEFAULT 'placed' CHECK (status IN ('placed', 'accepted', 'ready', 'done', 'declined', 'cancelled')),
    -- Why the shop said no.
    reason text,
    created_at timestamptz NOT NULL DEFAULT now(),
    changed_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    UNIQUE (tenant_id, shop_id, id),
    UNIQUE (shop_id, number),
    FOREIGN KEY (tenant_id, society_id, shop_id) REFERENCES community.shops (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id)
);
CREATE INDEX shop_orders_by_shop ON community.shop_orders (shop_id, created_at DESC, id DESC);
CREATE INDEX shop_orders_by_buyer ON community.shop_orders (buyer_id, created_at DESC, id DESC);

-- The name and price as they were when somebody ordered.
CREATE TABLE community.shop_order_lines (
    order_id uuid NOT NULL,
    item_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    shop_id uuid NOT NULL,
    name text NOT NULL,
    unit text NOT NULL,
    price_minor bigint NOT NULL CHECK (price_minor >= 0),
    quantity smallint NOT NULL CHECK (quantity BETWEEN 1 AND 100),
    PRIMARY KEY (order_id, item_id),
    FOREIGN KEY (tenant_id, society_id, shop_id) REFERENCES community.shops (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, shop_id, order_id) REFERENCES community.shop_orders (tenant_id, shop_id, id),
    FOREIGN KEY (tenant_id, shop_id, item_id) REFERENCES community.shop_items (tenant_id, shop_id, id)
);

CREATE TABLE community.shop_reports (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    shop_id uuid NOT NULL,
    user_id uuid NOT NULL REFERENCES identity.users(id),
    reason text NOT NULL CHECK (reason IN ('forbidden', 'cheating', 'rude', 'wrong', 'other')),
    words text,
    created_at timestamptz NOT NULL DEFAULT now(),
    -- When the office looked at it.
    decided_at timestamptz,
    FOREIGN KEY (tenant_id, society_id, shop_id) REFERENCES community.shops (tenant_id, society_id, id)
);
CREATE UNIQUE INDEX shop_reports_one_open ON community.shop_reports (shop_id, user_id) WHERE decided_at IS NULL;

-- Money that a unit paid ahead for one thing, such as a year of maintenance

-- The income that it is for. Such a payment only pays for that part of a bill. Null counts for everything.
ALTER TABLE finance.payments ADD COLUMN purpose_account_id uuid,
    ADD FOREIGN KEY (tenant_id, book_id, purpose_account_id) REFERENCES finance.accounts (tenant_id, book_id, id);
DROP TRIGGER keep_record ON finance.payments;
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON finance.payments
    FOR EACH ROW EXECUTE FUNCTION finance.keep_record('allocated_minor', 'refunded_minor', 'status', 'purpose_account_id');

-- The bills of a month can come from a file. They are not worked out again from the charges.
ALTER TABLE finance.billing_runs ADD COLUMN from_file boolean NOT NULL DEFAULT false;

-- Money of the society that lies at a bank until a day

ALTER TABLE finance.accounts DROP CONSTRAINT accounts_purpose_check, DROP CONSTRAINT accounts_check;
ALTER TABLE finance.accounts ADD CONSTRAINT accounts_purpose_check CHECK (purpose IN ('dues', 'credit', 'opening', 'late_fee', 'money',
    'membership', 'booking', 'event', 'restaurant', 'vendors', 'deposits', 'payers', 'fixed_deposits'));
ALTER TABLE finance.accounts ADD CONSTRAINT accounts_check CHECK (purpose IS NULL OR type = CASE purpose WHEN 'dues' THEN 'asset' WHEN 'money' THEN 'asset'
    WHEN 'payers' THEN 'asset' WHEN 'fixed_deposits' THEN 'asset' WHEN 'credit' THEN 'liability' WHEN 'vendors' THEN 'liability' WHEN 'deposits' THEN 'liability'
    WHEN 'opening' THEN 'equity' ELSE 'income' END);
INSERT INTO finance.accounts (tenant_id, society_id, book_id, code, name, type, purpose)
SELECT b.tenant_id, b.society_id, b.id, (SELECT min(n)::text FROM generate_series(1300, 1999) n
        WHERE NOT EXISTS (SELECT 1 FROM finance.accounts a WHERE a.book_id = b.id AND a.code = n::text)),
    CASE WHEN EXISTS (SELECT 1 FROM finance.accounts a WHERE a.book_id = b.id AND lower(a.name) = 'fixed deposits')
        THEN 'Fixed deposits (list of fixed deposits)' ELSE 'Fixed deposits' END, 'asset', 'fixed_deposits'
FROM finance.books b;
ALTER TABLE finance.journals DROP CONSTRAINT journals_source_type_check;
ALTER TABLE finance.journals ADD CONSTRAINT journals_source_type_check CHECK (source_type IN ('manual', 'invoice', 'payment', 'settlement',
    'expense', 'correction', 'club_bill', 'club_entry', 'vendor_bill', 'vendor_bill_cancelled', 'vendor_payment', 'deposit', 'payer_bill', 'payer_payment',
    'fixed_deposit'));

CREATE TABLE finance.fixed_deposits (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    bank text NOT NULL CHECK (length(btrim(bank)) > 0),
    -- The number on the receipt of the bank.
    reference text,
    -- Where it stands in the books.
    account_id uuid NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    starts_on date NOT NULL,
    ends_on date NOT NULL,
    -- What the bank promised. It is no income before the bank has paid it.
    expected_interest_minor bigint NOT NULL CHECK (expected_interest_minor >= 0),
    note text,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, account_id) REFERENCES finance.accounts (tenant_id, book_id, id),
    CHECK (ends_on > starts_on)
);
CREATE INDEX fixed_deposits_by_end ON finance.fixed_deposits (book_id, ends_on, id);
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON finance.fixed_deposits FOR EACH ROW EXECUTE FUNCTION finance.keep_record();

-- What happened to it. Each step is an entry of the books, and counts while that entry does.
CREATE TABLE finance.fixed_deposit_steps (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    book_id uuid NOT NULL,
    fixed_deposit_id uuid NOT NULL,
    -- Removed is for one that was in the books before and was entered wrongly here.
    kind text NOT NULL CHECK (kind IN ('placed', 'interest', 'ended', 'removed')),
    happened_on date NOT NULL,
    -- Below zero when the bank paid back less than was placed, such as after ending it early.
    interest_minor bigint NOT NULL DEFAULT 0,
    -- Null for a deposit that was in the books before it came into this list.
    journal_id uuid,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, fixed_deposit_id) REFERENCES finance.fixed_deposits (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, journal_id) REFERENCES finance.journals (tenant_id, book_id, id),
    CHECK (journal_id IS NOT NULL OR kind IN ('placed', 'removed')),
    CHECK (CASE kind WHEN 'interest' THEN interest_minor > 0 WHEN 'ended' THEN true ELSE interest_minor = 0 END)
);
CREATE INDEX fixed_deposit_steps_by_deposit ON finance.fixed_deposit_steps (fixed_deposit_id, created_at);
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON finance.fixed_deposit_steps
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();

-- Steps that count: waiting while the entry is a draft, done once it is posted. One that was discarded or undone is gone.
CREATE VIEW finance.counted_deposit_steps WITH (security_invoker = true) AS
SELECT s.id, s.fixed_deposit_id, s.kind, s.happened_on, s.interest_minor, s.journal_id, s.created_at, COALESCE(j.status = 'draft', false) AS waiting
FROM finance.fixed_deposit_steps s LEFT JOIN finance.journals j ON j.id = s.journal_id
WHERE s.journal_id IS NULL OR j.status <> 'discarded' AND NOT EXISTS (SELECT 1 FROM finance.journals r WHERE r.reverses_id = j.id AND r.status = 'posted');

GRANT SELECT ON community.shown_shops, finance.counted_deposit_steps TO communityos_app;
GRANT SELECT, INSERT, DELETE ON security.day_codes TO communityos_app;
GRANT SELECT, INSERT ON community.shop_order_lines, finance.fixed_deposits, finance.fixed_deposit_steps TO communityos_app;
GRANT UPDATE (came, came_by, missed_at) ON amenity.bookings TO communityos_app;
GRANT SELECT, INSERT, UPDATE ON amenity.pauses, community.shops, community.shop_items, community.shop_orders, community.shop_reports
    TO communityos_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON security.helper_wages, security.helper_days, security.helper_changes, security.helper_payments TO communityos_app;

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['amenity.pauses', 'security.day_codes', 'security.helper_wages', 'security.helper_days', 'security.helper_changes', 'security.helper_payments',
        'community.shops', 'community.shop_items', 'community.shop_orders', 'community.shop_order_lines', 'community.shop_reports',
        'finance.fixed_deposits', 'finance.fixed_deposit_steps']
    LOOP
        EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %s USING ((SELECT platform.is_system_scope())
            OR tenant_id = (SELECT platform.current_tenant_id()))', t);
    END LOOP;
END
$$;

-- Guards see who is expected at a place today, and nothing else of its bookings.
INSERT INTO iam.permissions (code, is_read, inherits_to_club, module, when_suspended, description) VALUES
    ('amenity.booking.check_in', false, false, 'gate', false, 'See at the gate who is expected at a shared place, and mark who came');
WITH wanted (role, access, codes) AS (VALUES
    ('gate_guard', 'any', '{amenity.booking.check_in}'::text[]),
    ('security_supervisor', 'any', '{amenity.booking.check_in}'))
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, w.access
FROM wanted w CROSS JOIN LATERAL unnest(w.codes) c
LEFT JOIN iam.roles r ON r.code = w.role AND r.society_id IS NULL
LEFT JOIN iam.permissions p ON p.code = c;
