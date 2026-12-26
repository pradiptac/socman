-- Plans, what they include, subscriptions, usage, our invoices to customers, access for support staff, and
-- installations of their own. See ADR-0030, ADR-0031 and ADR-0032.

----------------------------------------------------------------------------------------------------------
-- The parts of the product

CREATE TABLE platform.modules (
    code text PRIMARY KEY CHECK (code ~ '^[a-z]{2,20}$'),
    name text NOT NULL,
    description text NOT NULL,
    position smallint NOT NULL UNIQUE,
    -- Every plan has it.
    always boolean NOT NULL DEFAULT false,
    -- Parts without which this one does not work.
    needs text[] NOT NULL DEFAULT '{}'
);
INSERT INTO platform.modules (code, name, description, position, always, needs) VALUES
    ('core', 'Units and residents', 'Buildings, units, residents, notices, meetings and approvals', 1, true, '{}'),
    ('gate', 'Gate', 'Visitors, passes, parcels, household help and incidents', 2, false, '{}'),
    ('maintenance', 'Maintenance', 'Requests, equipment, service plans and spare parts', 3, false, '{}'),
    ('accounts', 'Accounts', 'Bills to units, payments, books and reports', 4, false, '{}'),
    ('documents', 'Documents', 'The document library', 5, false, '{}'),
    ('clubs', 'Clubs', 'Members, bookings, events and club accounts', 6, false, '{accounts}'),
    ('purchasing', 'Purchasing', 'Vendors, orders, contracts and their bills', 7, false, '{accounts}'),
    ('staff', 'Staff', 'Staff records, shifts, attendance, leave and pay', 8, false, '{}'),
    ('devices', 'Devices', 'Barriers, readers, cards and attendance machines', 9, false, '{gate}');

-- Whoever adds a permission says to which part it belongs.
ALTER TABLE iam.permissions ADD COLUMN module text REFERENCES platform.modules(code);
UPDATE iam.permissions SET module = CASE
    WHEN code LIKE 'integrations.%' OR code LIKE 'security.card.%' OR code LIKE 'security.barrier.%' THEN 'devices'
    WHEN code LIKE 'visitor.%' OR code LIKE 'security.%' OR code LIKE 'resident.helper.%' THEN 'gate'
    WHEN code LIKE 'maintenance.%' THEN 'maintenance'
    WHEN code LIKE 'finance.%' THEN 'accounts'
    WHEN code LIKE 'documents.%' THEN 'documents'
    WHEN code LIKE 'club.%' THEN 'clubs'
    WHEN code LIKE 'procurement.%' THEN 'purchasing'
    WHEN code LIKE 'hr.%' THEN 'staff'
    ELSE 'core' END;
ALTER TABLE iam.permissions ALTER COLUMN module SET NOT NULL;

-- A gate has to work whether or not the account is paid for: people must get home, and strangers must not
-- get in. These permissions are not stopped by a suspension.
ALTER TABLE iam.permissions ADD COLUMN when_suspended boolean NOT NULL DEFAULT false;
UPDATE iam.permissions SET when_suspended = true WHERE code IN (
    'visitor.entry.record', 'visitor.exit.record', 'visitor.pass.create', 'visitor.pass.approve',
    'security.parcel.record', 'security.incident.create', 'security.incident.manage', 'security.shift.manage',
    'security.device.manage', 'security.blocklist.manage', 'security.barrier.open', 'security.card.block',
    'resident.helper.manage');

----------------------------------------------------------------------------------------------------------
-- This installation

-- One row. In an installation of its own a customer is not billed here, and the parts are in the agreement.
CREATE TABLE platform.installation (
    only_row boolean PRIMARY KEY DEFAULT true CHECK (only_row),
    kind text NOT NULL DEFAULT 'shared' CHECK (kind IN ('shared', 'dedicated')),
    modules text[] NOT NULL DEFAULT '{}',
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (kind = 'dedicated' OR modules = '{}')
);
INSERT INTO platform.installation DEFAULT VALUES;

-- One row. Whoever runs the platform fills in who sends the invoices and how they are paid.
CREATE TABLE platform.billing_settings (
    only_row boolean PRIMARY KEY DEFAULT true CHECK (only_row),
    seller_name text CHECK (length(btrim(seller_name)) BETWEEN 1 AND 200),
    seller_address text CHECK (length(btrim(seller_address)) BETWEEN 1 AND 500),
    -- The bank account to which customers transfer. It is printed on each invoice.
    how_to_pay text CHECK (length(btrim(how_to_pay)) BETWEEN 1 AND 500),
    trial_days smallint NOT NULL DEFAULT 30 CHECK (trial_days BETWEEN 1 AND 180),
    pay_within_days smallint NOT NULL DEFAULT 15 CHECK (pay_within_days BETWEEN 0 AND 90),
    grace_days smallint NOT NULL DEFAULT 15 CHECK (grace_days BETWEEN 1 AND 90),
    number_prefix text NOT NULL DEFAULT 'INV-' CHECK (number_prefix ~ '^[A-Z0-9/-]{0,10}$'),
    next_number integer NOT NULL DEFAULT 1 CHECK (next_number > 0),
    version integer NOT NULL DEFAULT 1,
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (num_nonnulls(seller_name, seller_address, how_to_pay) IN (0, 3))
);
INSERT INTO platform.billing_settings DEFAULT VALUES;

----------------------------------------------------------------------------------------------------------
-- Plans and prices

CREATE TABLE platform.subscription_plans (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code text NOT NULL UNIQUE CHECK (code ~ '^[a-z]{2,20}$'),
    name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 60),
    description text NOT NULL CHECK (length(description) <= 300),
    position smallint NOT NULL UNIQUE,
    version integer NOT NULL DEFAULT 1,
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE platform.plan_modules (
    plan_id uuid NOT NULL REFERENCES platform.subscription_plans(id),
    module text NOT NULL REFERENCES platform.modules(code),
    PRIMARY KEY (plan_id, module)
);
INSERT INTO platform.subscription_plans (code, name, description, position) VALUES
    ('basic', 'Basic', 'Units, residents, notices and the gate', 1),
    ('standard', 'Standard', 'Also maintenance, accounts and documents', 2),
    ('complete', 'Complete', 'Everything, with clubs, purchasing, staff and devices', 3);
INSERT INTO platform.plan_modules (plan_id, module)
SELECT p.id, m.code FROM platform.subscription_plans p JOIN platform.modules m ON m.always
    OR m.code = 'gate' OR p.code <> 'basic' AND m.code IN ('maintenance', 'accounts', 'documents') OR p.code = 'complete';

-- Prices are entered by whoever runs the platform. There are none to begin with. The latest counts for
-- whoever starts or renews; what somebody already has stays as it was. Yearly means twelve months at once,
-- also priced per month. The minimum is for each society.
CREATE TABLE platform.plan_prices (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    plan_id uuid NOT NULL REFERENCES platform.subscription_plans(id),
    currency char(3) NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    term text NOT NULL CHECK (term IN ('monthly', 'yearly')),
    unit_minor bigint NOT NULL CHECK (unit_minor BETWEEN 0 AND 100000000),
    minimum_minor bigint NOT NULL CHECK (minimum_minor BETWEEN 0 AND 10000000000),
    created_by uuid REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (id, plan_id, term)
);
CREATE INDEX plan_prices_latest ON platform.plan_prices (plan_id, currency, term, created_at DESC);
CREATE VIEW platform.current_prices WITH (security_invoker = true) AS
SELECT DISTINCT ON (plan_id, currency, term) * FROM platform.plan_prices ORDER BY plan_id, currency, term, created_at DESC, id;

----------------------------------------------------------------------------------------------------------
-- Subscriptions

-- A reseller sells to customers of its own and gets the invoices for them.
ALTER TABLE platform.tenants ADD COLUMN reseller_id uuid REFERENCES platform.tenants(id),
    ADD CONSTRAINT tenants_reseller_check CHECK (reseller_id IS NULL OR reseller_id <> id AND tenant_type <> 'reseller');
CREATE INDEX tenants_by_reseller ON platform.tenants (reseller_id) WHERE reseller_id IS NOT NULL;

CREATE TABLE platform.subscriptions (
    tenant_id uuid PRIMARY KEY REFERENCES platform.tenants(id),
    -- 'included' is an account in an installation of its own, which has no plan here.
    status text NOT NULL CHECK (status IN ('trial', 'active', 'grace', 'suspended', 'included')),
    trial_ends_on date,
    plan_id uuid,
    term text,
    price_id uuid,
    -- The day of the month on which periods start.
    anchor_on date,
    period_starts_on date,
    period_ends_on date,
    -- Up to which month of the period it was checked whether units were added.
    months_checked smallint NOT NULL DEFAULT 0,
    -- What comes after the trial or the period, if that differs.
    next_plan_id uuid REFERENCES platform.subscription_plans(id),
    next_term text CHECK (next_term IN ('monthly', 'yearly')),
    grace_ends_on date,
    suspended_on date,
    -- The last day on which the state was worked out, by the calendar of the account.
    checked_on date,
    version integer NOT NULL DEFAULT 1,
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (price_id, plan_id, term) REFERENCES platform.plan_prices (id, plan_id, term),
    CHECK (num_nonnulls(plan_id, term, price_id, anchor_on, period_starts_on, period_ends_on) IN (0, 6)),
    CHECK (period_ends_on >= period_starts_on),
    CHECK ((next_plan_id IS NULL) = (next_term IS NULL)),
    CHECK ((status = 'included') = (trial_ends_on IS NULL)),
    CHECK ((status = 'suspended') = (suspended_on IS NOT NULL)),
    CHECK ((status IN ('grace', 'suspended')) = (grace_ends_on IS NOT NULL)),
    CHECK (status <> 'active' OR plan_id IS NOT NULL)
);

-- What an account can use now. 'read' is a part that it no longer has but in which it left records.
CREATE TABLE platform.subscription_entitlements (
    tenant_id uuid NOT NULL REFERENCES platform.tenants(id),
    module text NOT NULL REFERENCES platform.modules(code),
    access text NOT NULL CHECK (access IN ('full', 'read')),
    since timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, module)
);

-- Every account has a subscription from its first moment, however it was made.
CREATE FUNCTION platform.start_subscription() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    here platform.installation;
BEGIN
    SELECT * INTO STRICT here FROM platform.installation;
    INSERT INTO platform.subscriptions (tenant_id, status, trial_ends_on)
    SELECT NEW.id, CASE here.kind WHEN 'shared' THEN 'trial' ELSE 'included' END,
        CASE here.kind WHEN 'shared' THEN (now() AT TIME ZONE NEW.timezone)::date + s.trial_days END
    FROM platform.billing_settings s;
    INSERT INTO platform.subscription_entitlements (tenant_id, module, access)
    SELECT NEW.id, m.code, 'full' FROM platform.modules m
    WHERE here.kind = 'shared' OR m.always OR m.code = ANY (here.modules);
    RETURN NULL;
END
$$;
CREATE TRIGGER start_subscription AFTER INSERT ON platform.tenants
    FOR EACH ROW EXECUTE FUNCTION platform.start_subscription();

-- Accounts from before there were plans start with a trial like everybody else, so nothing stops today.
INSERT INTO platform.subscriptions (tenant_id, status, trial_ends_on)
SELECT t.id, 'trial', (now() AT TIME ZONE t.timezone)::date + s.trial_days FROM platform.tenants t, platform.billing_settings s;
INSERT INTO platform.subscription_entitlements (tenant_id, module, access)
SELECT t.id, m.code, 'full' FROM platform.tenants t, platform.modules m;

-- Whether an account has records in a part. If not, nothing is left to read when it loses that part.
CREATE FUNCTION platform.has_records(tenant uuid, part text) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
SELECT CASE part
    WHEN 'gate' THEN EXISTS (SELECT 1 FROM security.gates WHERE tenant_id = tenant)
    WHEN 'maintenance' THEN EXISTS (SELECT 1 FROM maintenance.tickets WHERE tenant_id = tenant) OR EXISTS (SELECT 1 FROM maintenance.assets WHERE tenant_id = tenant)
    WHEN 'accounts' THEN EXISTS (SELECT 1 FROM finance.books WHERE tenant_id = tenant AND club_id IS NULL)
    WHEN 'documents' THEN EXISTS (SELECT 1 FROM documents.documents WHERE tenant_id = tenant)
    WHEN 'clubs' THEN EXISTS (SELECT 1 FROM club.clubs WHERE tenant_id = tenant)
    WHEN 'purchasing' THEN EXISTS (SELECT 1 FROM procurement.vendors WHERE tenant_id = tenant) OR EXISTS (SELECT 1 FROM procurement.purchase_requisitions WHERE tenant_id = tenant)
    WHEN 'staff' THEN EXISTS (SELECT 1 FROM hr.employees WHERE tenant_id = tenant)
    WHEN 'devices' THEN EXISTS (SELECT 1 FROM integrations.devices WHERE tenant_id = tenant) OR EXISTS (SELECT 1 FROM security.access_cards WHERE tenant_id = tenant)
    ELSE true
END
$$;

-- Where devices are answered. A suspension does not stop them, for the same reason as at the gate.
CREATE VIEW integrations.places_with_devices WITH (security_invoker = true) AS
SELECT s.tenant_id, s.id AS society_id FROM platform.societies s
JOIN platform.tenants t ON t.id = s.tenant_id AND t.status IN ('active', 'suspended')
JOIN platform.subscription_entitlements e ON e.tenant_id = s.tenant_id AND e.module = 'devices' AND e.access = 'full'
WHERE s.status <> 'archived';
GRANT SELECT ON integrations.places_with_devices TO communityos_app;

-- Work for an account that cannot use a part waits. It goes on when the account can.
ALTER TABLE integrations.outbox_events ADD COLUMN held boolean NOT NULL DEFAULT false;
CREATE INDEX outbox_events_held ON integrations.outbox_events (tenant_id) WHERE held AND published_at IS NULL;

----------------------------------------------------------------------------------------------------------
-- Usage

-- Counted once a day for each society, by the calendar of the account. Invoices point at these rows.
CREATE TABLE platform.usage_counters (
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    day date NOT NULL,
    units integer NOT NULL CHECK (units >= 0),
    stored_bytes bigint NOT NULL CHECK (stored_bytes >= 0),
    counted_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (society_id, day),
    UNIQUE (tenant_id, society_id, day, units),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);
CREATE INDEX usage_counters_by_tenant ON platform.usage_counters (tenant_id, day DESC);

----------------------------------------------------------------------------------------------------------
-- Our invoices to customers

-- tenant_id is who pays: the customer, or the reseller of the customer. Totals are never stored, so they
-- cannot differ from the lines. No tax is charged until an accountant has given the rules for it.
CREATE TABLE platform.subscription_invoices (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES platform.tenants(id),
    customer_id uuid NOT NULL REFERENCES platform.tenants(id),
    number text NOT NULL UNIQUE,
    kind text NOT NULL CHECK (kind IN ('period', 'added_units', 'larger_plan')),
    currency char(3) NOT NULL,
    -- As they were on the day.
    payer_name text NOT NULL,
    customer_name text NOT NULL,
    plan_name text NOT NULL,
    seller_name text NOT NULL,
    seller_address text NOT NULL,
    how_to_pay text NOT NULL,
    price_id uuid NOT NULL REFERENCES platform.plan_prices(id),
    term text NOT NULL CHECK (term IN ('monthly', 'yearly')),
    period_starts_on date NOT NULL,
    covers_from date NOT NULL,
    covers_until date NOT NULL,
    months smallint NOT NULL CHECK (months BETWEEN 0 AND 12),
    days smallint NOT NULL DEFAULT 0 CHECK (days BETWEEN 0 AND 31),
    issued_on date NOT NULL,
    due_on date NOT NULL,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    replaces_id uuid UNIQUE REFERENCES platform.subscription_invoices(id),
    cancelled_at timestamptz,
    cancelled_by uuid REFERENCES identity.users(id),
    cancel_reason text CHECK (length(btrim(cancel_reason)) BETWEEN 1 AND 500),
    -- Whether another was sent instead. If not, the customer was let off, and nothing is billed again.
    replaced boolean NOT NULL DEFAULT false,
    UNIQUE (tenant_id, customer_id, id),
    CHECK (covers_from BETWEEN period_starts_on AND covers_until),
    CHECK (due_on >= issued_on),
    CHECK (num_nonnulls(cancelled_at, cancelled_by, cancel_reason) IN (0, 3)),
    CHECK (NOT replaced OR cancelled_at IS NOT NULL)
);
CREATE INDEX subscription_invoices_by_payer ON platform.subscription_invoices (tenant_id, created_at DESC, id DESC);
CREATE INDEX subscription_invoices_by_customer ON platform.subscription_invoices (customer_id, created_at DESC, id DESC);

-- One for each society. The database checks the sum and that the units are those that were counted.
CREATE TABLE platform.subscription_invoice_lines (
    invoice_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    customer_id uuid NOT NULL,
    society_id uuid NOT NULL,
    society_name text NOT NULL,
    counted_on date NOT NULL,
    units integer NOT NULL CHECK (units > 0),
    unit_minor bigint NOT NULL,
    minimum_minor bigint NOT NULL,
    -- What other invoices already ask for each month of the period.
    billed_minor bigint NOT NULL DEFAULT 0 CHECK (billed_minor >= 0),
    monthly_minor bigint NOT NULL CHECK (monthly_minor > 0),
    months smallint NOT NULL,
    days smallint NOT NULL,
    of_days smallint NOT NULL CHECK (of_days BETWEEN 1 AND 31),
    amount_minor bigint NOT NULL CHECK (amount_minor >= 0),
    PRIMARY KEY (invoice_id, society_id),
    FOREIGN KEY (tenant_id, customer_id, invoice_id) REFERENCES platform.subscription_invoices (tenant_id, customer_id, id),
    FOREIGN KEY (customer_id, society_id, counted_on, units) REFERENCES platform.usage_counters (tenant_id, society_id, day, units),
    CHECK (monthly_minor = GREATEST(units * unit_minor, minimum_minor) - billed_minor),
    CHECK (amount_minor = monthly_minor * months + monthly_minor * days / of_days)
);

-- Transfers that arrived, entered by our staff. A wrong entry is cancelled, not changed.
CREATE TABLE platform.subscription_payments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES platform.tenants(id),
    currency char(3) NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    received_on date NOT NULL,
    reference text NOT NULL CHECK (length(btrim(reference)) BETWEEN 1 AND 80),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    cancelled_at timestamptz,
    cancelled_by uuid REFERENCES identity.users(id),
    cancel_reason text CHECK (length(btrim(cancel_reason)) BETWEEN 1 AND 500),
    UNIQUE (tenant_id, id),
    CHECK (num_nonnulls(cancelled_at, cancelled_by, cancel_reason) IN (0, 3))
);
CREATE INDEX subscription_payments_by_payer ON platform.subscription_payments (tenant_id, created_at DESC, id DESC);
CREATE UNIQUE INDEX subscription_payments_once ON platform.subscription_payments (tenant_id, lower(btrim(reference)), received_on, amount_minor)
    WHERE cancelled_at IS NULL;

-- Which payment settled what. It counts while neither the payment nor the invoice is cancelled.
CREATE TABLE platform.subscription_allocations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    customer_id uuid NOT NULL,
    payment_id uuid NOT NULL,
    invoice_id uuid NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY (tenant_id, payment_id) REFERENCES platform.subscription_payments (tenant_id, id),
    FOREIGN KEY (tenant_id, customer_id, invoice_id) REFERENCES platform.subscription_invoices (tenant_id, customer_id, id)
);
CREATE INDEX subscription_allocations_by_invoice ON platform.subscription_allocations (invoice_id);
CREATE INDEX subscription_allocations_by_payment ON platform.subscription_allocations (payment_id);

CREATE VIEW platform.subscription_bills WITH (security_invoker = true) AS
SELECT i.*, l.total_minor, a.paid_minor,
    (CASE WHEN i.cancelled_at IS NULL THEN l.total_minor - a.paid_minor ELSE 0 END)::bigint AS open_minor
FROM platform.subscription_invoices i
CROSS JOIN LATERAL (SELECT COALESCE(sum(x.amount_minor), 0)::bigint AS total_minor
    FROM platform.subscription_invoice_lines x WHERE x.invoice_id = i.id) l
CROSS JOIN LATERAL (SELECT COALESCE(sum(x.amount_minor), 0)::bigint AS paid_minor
    FROM platform.subscription_allocations x JOIN platform.subscription_payments p ON p.id = x.payment_id
    WHERE x.invoice_id = i.id AND p.cancelled_at IS NULL AND i.cancelled_at IS NULL) a;
CREATE VIEW platform.subscription_credits WITH (security_invoker = true) AS
SELECT p.*, (CASE WHEN p.cancelled_at IS NULL THEN p.amount_minor - a.used_minor ELSE 0 END)::bigint AS left_minor
FROM platform.subscription_payments p
CROSS JOIN LATERAL (SELECT COALESCE(sum(x.amount_minor), 0)::bigint AS used_minor
    FROM platform.subscription_allocations x JOIN platform.subscription_invoices i ON i.id = x.invoice_id
    WHERE x.payment_id = p.id AND i.cancelled_at IS NULL) a;

-- What we told a customer, so that each thing is told once. "about" is the day or the invoice.
CREATE TABLE platform.subscription_notices (
    tenant_id uuid NOT NULL REFERENCES platform.tenants(id),
    kind text NOT NULL CHECK (kind IN ('trial_ending', 'plan_needed', 'invoice', 'due_soon', 'overdue', 'suspending', 'suspended', 'resumed')),
    about text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, kind, about)
);

----------------------------------------------------------------------------------------------------------
-- Access for support staff

CREATE TABLE platform.support_access (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    requested_by uuid NOT NULL REFERENCES identity.users(id),
    reason text NOT NULL CHECK (length(btrim(reason)) BETWEEN 1 AND 500),
    hours smallint NOT NULL CHECK (hours BETWEEN 1 AND 24),
    requested_at timestamptz NOT NULL DEFAULT now(),
    status text NOT NULL DEFAULT 'requested' CHECK (status IN ('requested', 'approved', 'declined', 'withdrawn', 'ended')),
    decided_by uuid REFERENCES identity.users(id),
    decided_at timestamptz,
    expires_at timestamptz,
    ended_by uuid REFERENCES identity.users(id),
    ended_at timestamptz,
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    CHECK (decided_by <> requested_by),
    CHECK ((decided_by IS NULL) = (decided_at IS NULL)),
    CHECK ((status IN ('approved', 'declined', 'ended')) = (decided_at IS NOT NULL)),
    CHECK ((status IN ('approved', 'ended')) = (expires_at IS NOT NULL)),
    CHECK (expires_at <= decided_at + hours * interval '1 hour'),
    CHECK ((status = 'ended') = (ended_at IS NOT NULL) AND (ended_by IS NULL) = (ended_at IS NULL))
);
CREATE UNIQUE INDEX support_access_one_open ON platform.support_access (society_id, requested_by) WHERE status = 'requested';
CREATE INDEX support_access_by_tenant ON platform.support_access (tenant_id, requested_at DESC, id DESC);
CREATE INDEX support_access_by_time ON platform.support_access (requested_at DESC, id DESC);

CREATE INDEX audit_events_support ON audit.audit_events (resource_id, occurred_at DESC) WHERE action = 'support.look';

-- Whoever may look at a society right now. It ends by itself, also when they leave support.
CREATE VIEW platform.current_support WITH (security_invoker = true) AS
SELECT s.id, s.requested_by AS user_id, s.tenant_id, s.society_id, s.expires_at
FROM platform.support_access s
WHERE s.status = 'approved' AND s.expires_at > now() AND EXISTS (
    SELECT 1 FROM iam.role_assignments a
    JOIN iam.role_permissions rp ON rp.role_id = a.role_id
    JOIN iam.permissions p ON p.id = rp.permission_id AND p.code = 'platform.support.request'
    WHERE a.user_id = s.requested_by AND a.scope_type = 'platform' AND a.status = 'active'
        AND a.valid_from <= now() AND (a.valid_until IS NULL OR a.valid_until > now()));

-- A customer sees who asked to look.
CREATE POLICY tenant_support ON identity.users FOR SELECT
    USING (EXISTS (SELECT 1 FROM platform.support_access a WHERE a.requested_by = users.id AND a.tenant_id = platform.current_tenant_id()));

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
    UNION
    SELECT user_id, tenant_id, society_id FROM platform.current_support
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
-- Residents, vendors and staff get in through their records, and our support staff while they are let in.
SELECT c.user_id, 'society', c.tenant_id, c.society_id
FROM linked c
JOIN platform.tenants t ON t.id = c.tenant_id AND t.status <> 'closed'
JOIN platform.societies s ON s.id = c.society_id AND s.status <> 'archived';

----------------------------------------------------------------------------------------------------------
-- Installations of their own

-- Our list of them. They run elsewhere and are told nothing from here.
CREATE TABLE platform.deployment_profiles (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES platform.tenants(id),
    name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 120),
    web_address text NOT NULL CHECK (web_address ~ '^https://[^\s/]+$' AND length(web_address) <= 200),
    region text NOT NULL CHECK (length(btrim(region)) BETWEEN 1 AND 80),
    status text NOT NULL DEFAULT 'planned' CHECK (status IN ('planned', 'running', 'retired')),
    modules text[] NOT NULL,
    -- Whether it gets each release, or only when the customer agrees to it.
    upgrades text NOT NULL DEFAULT 'each_release' CHECK (upgrades IN ('each_release', 'on_request')),
    keep_backups_days smallint NOT NULL CHECK (keep_backups_days BETWEEN 1 AND 3650),
    note text CHECK (length(note) <= 1000),
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id)
);
CREATE UNIQUE INDEX deployment_profiles_address ON platform.deployment_profiles (lower(web_address)) WHERE status <> 'retired';
CREATE INDEX deployment_profiles_by_tenant ON platform.deployment_profiles (tenant_id);

-- What was installed there and when, copied from what the installation says about itself.
CREATE TABLE platform.deployment_releases (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    profile_id uuid NOT NULL,
    release text NOT NULL CHECK (length(btrim(release)) BETWEEN 1 AND 80),
    schema_version integer NOT NULL CHECK (schema_version > 0),
    installed_on date NOT NULL,
    -- Nobody upgrades without a backup that was tried.
    backup_checked boolean NOT NULL,
    note text CHECK (length(note) <= 1000),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY (tenant_id, profile_id) REFERENCES platform.deployment_profiles (tenant_id, id)
);
CREATE INDEX deployment_releases_by_profile ON platform.deployment_releases (profile_id, created_at DESC);

----------------------------------------------------------------------------------------------------------
-- Who may read and write

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['plan_prices', 'usage_counters', 'subscription_invoice_lines', 'subscription_allocations', 'subscription_notices', 'deployment_releases']
    LOOP
        EXECUTE format('CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON platform.%I FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change()', t);
    END LOOP;
    FOREACH t IN ARRAY ARRAY['subscriptions', 'subscription_entitlements', 'usage_counters', 'subscription_invoices', 'subscription_invoice_lines',
        'subscription_payments', 'subscription_allocations', 'subscription_notices', 'support_access', 'deployment_profiles', 'deployment_releases']
    LOOP
        EXECUTE format('ALTER TABLE platform.%I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON platform.%I USING (platform.is_system_scope() OR tenant_id = platform.current_tenant_id())', t);
    END LOOP;
    -- These belong to nobody. Everyone can read them, and only work for the platform changes them.
    FOREACH t IN ARRAY ARRAY['subscription_plans', 'plan_modules', 'plan_prices', 'billing_settings', 'installation']
    LOOP
        EXECUTE format('ALTER TABLE platform.%I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY everyone_reads ON platform.%I FOR SELECT USING (true)', t);
        EXECUTE format('CREATE POLICY platform_writes ON platform.%I USING (platform.is_system_scope())', t);
    END LOOP;
END
$$;
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON platform.subscription_invoices
    FOR EACH ROW EXECUTE FUNCTION finance.keep_record('cancelled_at', 'cancelled_by', 'cancel_reason', 'replaced');
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON platform.subscription_payments
    FOR EACH ROW EXECUTE FUNCTION finance.keep_record('cancelled_at', 'cancelled_by', 'cancel_reason');

GRANT SELECT ON platform.modules, platform.installation, platform.current_prices, platform.subscription_bills,
    platform.subscription_credits, platform.current_support TO communityos_app;
GRANT SELECT, INSERT ON platform.plan_prices, platform.usage_counters, platform.subscription_invoice_lines,
    platform.subscription_allocations, platform.subscription_notices, platform.deployment_releases TO communityos_app;
GRANT SELECT, UPDATE ON platform.subscription_plans, platform.billing_settings TO communityos_app;
GRANT SELECT, INSERT, DELETE ON platform.plan_modules TO communityos_app;
GRANT SELECT, INSERT, UPDATE ON platform.subscriptions, platform.subscription_invoices, platform.subscription_payments,
    platform.support_access, platform.deployment_profiles TO communityos_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON platform.subscription_entitlements TO communityos_app;

INSERT INTO iam.permissions (code, is_read, inherits_to_club, module, when_suspended, description) VALUES
    ('platform.billing.view', true, false, 'core', false, 'See plans, prices, usage and invoices to customers'),
    ('platform.billing.manage', false, false, 'core', false, 'Record payments, cancel invoices and change the plan of a customer'),
    ('platform.plan.manage', false, false, 'core', false, 'Change plans, prices and how customers pay'),
    ('platform.support.view', true, false, 'core', false, 'See which support staff looked into which society'),
    ('platform.support.request', false, false, 'core', false, 'Ask a customer for permission to look into a society'),
    ('platform.installation.view', true, false, 'core', false, 'See which customers have an installation of their own'),
    ('platform.installation.manage', false, false, 'core', false, 'Keep the list of installations'),
    ('tenant.subscription.view', true, false, 'core', false, 'See the plan and the invoices of the account'),
    ('tenant.subscription.manage', false, false, 'core', true, 'Choose the plan of the account'),
    ('tenant.support.view', true, false, 'core', false, 'See when support staff looked into a society'),
    ('tenant.support.decide', false, false, 'core', true, 'Let support staff look into a society, and end it');

INSERT INTO iam.roles (code, name, assignable_scopes, requires_mfa, description) VALUES
    ('platform_billing', 'Platform accounts', '{platform}', true, 'Records payments of customers and looks after their plans'),
    ('support_visitor', 'Support', '{assigned_resource}', true, 'Our support staff, for as long as the customer lets them look');

WITH wanted (role, access, codes) AS (VALUES
    ('platform_super_admin', 'any', '{platform.billing.view,platform.billing.manage,platform.plan.manage,platform.support.view,platform.support.request,platform.installation.view,platform.installation.manage}'::text[]),
    ('platform_ops_admin', 'any', '{platform.billing.view,platform.support.view,platform.installation.view,platform.installation.manage}'),
    ('platform_billing', 'any', '{platform.tenant.view,platform.billing.view,platform.billing.manage}'),
    ('platform_support', 'any', '{platform.support.view,platform.support.request}'),
    ('platform_auditor', 'any', '{platform.billing.view,platform.support.view,platform.installation.view}'),
    ('tenant_admin', 'any', '{tenant.subscription.view,tenant.subscription.manage,tenant.support.view,tenant.support.decide}'),
    ('tenant_auditor', 'any', '{tenant.subscription.view,tenant.support.view}'),
    -- Nothing about pay, staff records, incidents, phone numbers of visitors, contacts for emergencies, or the
    -- content of documents.
    ('support_visitor', 'any', '{society.settings.view,society.committee.view,society.department.view,society.notice.view,property.unit.view,property.move_request.view,resident.profile.view,resident.vehicle.view,resident.helper.view,visitor.pass.view,visitor.event.view,security.gate.view,security.shift.view,security.parcel.view,security.card.view,integrations.device.view,maintenance.ticket.view,maintenance.category.view,maintenance.asset.view,maintenance.part.view,finance.invoice.view,finance.journal.view,finance.report.view,finance.correction.view,club.club.view,club.membership.view,club.booking.view,club.bill.view,procurement.vendor.view,procurement.contract.view,procurement.requisition.view,procurement.purchase_order.view,hr.summary.view,documents.document.view,iam.membership.view,iam.role.view}')
)
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, w.access
FROM wanted w CROSS JOIN LATERAL unnest(w.codes) AS c (code)
LEFT JOIN iam.roles r ON r.code = w.role
LEFT JOIN iam.permissions p ON p.code = c.code;
