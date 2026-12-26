-- Places that a society lets its residents book without a club, and a helpdesk that gives work out by itself and
-- tells more people the longer something stays late. See ADR-0052, ADR-0053 and ADR-0054.

CREATE SCHEMA amenity;
GRANT USAGE ON SCHEMA amenity TO communityos_app;

CREATE TABLE amenity.settings (
    society_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    -- A home with a bill that is late cannot book. Off, unless the society wants it.
    block_late_dues boolean NOT NULL DEFAULT false,
    block_after_days smallint NOT NULL DEFAULT 15 CHECK (block_after_days BETWEEN 0 AND 365),
    version integer NOT NULL DEFAULT 1,
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);

-- A hall, a guest room or a court. A booking takes one or more slots in a row.
CREATE TABLE amenity.places (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    description text,
    -- What people accept when they book.
    rules text,
    -- How long one slot is. The first starts when the place opens.
    slot_minutes smallint NOT NULL CHECK (slot_minutes BETWEEN 15 AND 1440),
    max_slots smallint NOT NULL DEFAULT 1 CHECK (max_slots BETWEEN 1 AND 60),
    -- Time to clean between two bookings.
    gap_minutes smallint NOT NULL DEFAULT 0 CHECK (gap_minutes BETWEEN 0 AND 1440),
    -- How many bookings fit at the same time: one for a hall, more for equal courts or a pool.
    bookings_at_once smallint NOT NULL DEFAULT 1 CHECK (bookings_at_once BETWEEN 1 AND 200),
    -- For one booking.
    max_people smallint NOT NULL CHECK (max_people BETWEEN 1 AND 5000),
    -- For one slot, unless a rule in amenity.prices says otherwise.
    price_minor bigint NOT NULL DEFAULT 0 CHECK (price_minor >= 0),
    -- Which income it is. Without it nothing can cost money.
    book_id uuid,
    account_id uuid,
    deposit_minor bigint NOT NULL DEFAULT 0 CHECK (deposit_minor >= 0),
    needs_approval boolean NOT NULL DEFAULT false,
    book_ahead_days smallint NOT NULL DEFAULT 30 CHECK (book_ahead_days BETWEEN 1 AND 365),
    -- Bookings of one home in a calendar month.
    max_per_month smallint CHECK (max_per_month BETWEEN 1 AND 100),
    can_repeat boolean NOT NULL DEFAULT false,
    -- Cancelling costs nothing until so long before the start. After that this part of the price is kept.
    free_cancel_hours smallint NOT NULL DEFAULT 24 CHECK (free_cancel_hours BETWEEN 0 AND 2160),
    keep_percent smallint NOT NULL DEFAULT 50 CHECK (keep_percent BETWEEN 0 AND 100),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'closed')),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, account_id) REFERENCES finance.accounts (tenant_id, book_id, id),
    CHECK ((book_id IS NULL) = (account_id IS NULL)),
    CHECK (price_minor = 0 OR account_id IS NOT NULL)
);
CREATE UNIQUE INDEX places_one_per_name ON amenity.places (society_id, lower(name));

-- When it is open, in minutes after midnight. A day can have several rows.
CREATE TABLE amenity.hours (
    place_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    -- 0 is Sunday.
    weekday smallint NOT NULL CHECK (weekday BETWEEN 0 AND 6),
    opens smallint NOT NULL CHECK (opens BETWEEN 0 AND 1439),
    closes smallint NOT NULL CHECK (closes BETWEEN 1 AND 1440),
    PRIMARY KEY (place_id, weekday, opens),
    FOREIGN KEY (tenant_id, society_id, place_id) REFERENCES amenity.places (tenant_id, society_id, id),
    CHECK (closes > opens),
    CONSTRAINT hours_do_not_overlap EXCLUDE USING gist (place_id WITH =, weekday WITH =, int4range(opens, closes) WITH &&)
);

-- Another price at some times. The first rule that fits the start of a slot counts.
CREATE TABLE amenity.prices (
    place_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    position smallint NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    weekdays smallint[] NOT NULL CHECK (weekdays <@ '{0,1,2,3,4,5,6}'::smallint[] AND cardinality(weekdays) > 0),
    from_minute smallint NOT NULL CHECK (from_minute BETWEEN 0 AND 1439),
    until_minute smallint NOT NULL CHECK (until_minute BETWEEN 1 AND 1440),
    price_minor bigint NOT NULL CHECK (price_minor >= 0),
    PRIMARY KEY (place_id, position),
    FOREIGN KEY (tenant_id, society_id, place_id) REFERENCES amenity.places (tenant_id, society_id, id),
    CHECK (until_minute > from_minute)
);

-- What can be added to a booking, such as chairs or cleaning.
CREATE TABLE amenity.extras (
    place_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    position smallint NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    price_minor bigint NOT NULL CHECK (price_minor >= 0),
    max_quantity smallint NOT NULL DEFAULT 1 CHECK (max_quantity BETWEEN 1 AND 5000),
    PRIMARY KEY (place_id, position),
    FOREIGN KEY (tenant_id, society_id, place_id) REFERENCES amenity.places (tenant_id, society_id, id)
);

-- Days or hours in which nobody can book, such as for repairs or a meeting of the society.
CREATE TABLE amenity.closures (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    place_id uuid NOT NULL,
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL,
    -- Everyone who may book can read it.
    reason text NOT NULL CHECK (length(btrim(reason)) > 0),
    removed_at timestamptz,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, society_id, place_id) REFERENCES amenity.places (tenant_id, society_id, id),
    CHECK (ends_at > starts_at)
);
CREATE INDEX closures_by_place ON amenity.closures (place_id, ends_at) WHERE removed_at IS NULL;

CREATE TABLE amenity.bookings (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    place_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    -- Whoever moves in later does not see it.
    household_since date NOT NULL,
    -- Which of the bookings that fit at the same time it is.
    spot smallint NOT NULL CHECK (spot >= 1),
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL,
    -- When the next booking can start, after the time to clean.
    free_from timestamptz NOT NULL,
    people smallint NOT NULL CHECK (people > 0),
    purpose text,
    status text NOT NULL CHECK (status IN ('requested', 'booked', 'declined', 'cancelled')),
    -- The price and the rules as they were when it was booked.
    price_minor bigint NOT NULL CHECK (price_minor >= 0),
    deposit_minor bigint NOT NULL CHECK (deposit_minor >= 0),
    free_cancel_hours smallint NOT NULL,
    keep_percent smallint NOT NULL,
    -- What goes on the bill of the unit: the price, or what is kept of it after a late cancellation.
    charge_minor bigint NOT NULL CHECK (charge_minor BETWEEN 0 AND price_minor),
    book_id uuid,
    account_id uuid,
    -- The same for all that were booked together, week after week.
    series_id uuid,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, society_id, id),
    UNIQUE (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, society_id, place_id) REFERENCES amenity.places (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, book_id) REFERENCES finance.books (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, account_id) REFERENCES finance.accounts (tenant_id, book_id, id),
    CHECK (ends_at > starts_at AND free_from >= ends_at),
    CHECK ((book_id IS NULL) = (account_id IS NULL)),
    CHECK (price_minor = 0 OR account_id IS NOT NULL),
    CHECK (status = 'booked' AND charge_minor = price_minor OR status = 'cancelled' OR charge_minor = 0),
    -- Two people never get the same time, whatever the application does.
    CONSTRAINT bookings_do_not_overlap EXCLUDE USING gist (place_id WITH =, spot WITH =, tstzrange(starts_at, free_from) WITH &&)
        WHERE (status IN ('requested', 'booked'))
);
CREATE INDEX bookings_by_time ON amenity.bookings (society_id, starts_at, id);
CREATE INDEX bookings_by_unit ON amenity.bookings (unit_id, starts_at);
CREATE INDEX bookings_by_series ON amenity.bookings (series_id, starts_at) WHERE series_id IS NOT NULL;
CREATE INDEX bookings_with_charge ON amenity.bookings (book_id, starts_at) WHERE charge_minor > 0;

-- What the price is made of.
CREATE TABLE amenity.booking_items (
    booking_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    position smallint NOT NULL,
    description text NOT NULL CHECK (length(btrim(description)) > 0),
    quantity smallint NOT NULL CHECK (quantity > 0),
    amount_minor bigint NOT NULL CHECK (amount_minor >= 0),
    -- True for what was added, such as chairs.
    extra boolean NOT NULL,
    PRIMARY KEY (booking_id, position),
    FOREIGN KEY (tenant_id, society_id, booking_id) REFERENCES amenity.bookings (tenant_id, society_id, id)
);

CREATE TABLE amenity.booking_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    booking_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('requested', 'booked', 'approved', 'declined', 'cancelled', 'lowered')),
    reason text,
    -- What the society kept of the price when it was cancelled.
    kept_minor bigint,
    -- Null when nobody decided in time.
    by_user uuid REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY (tenant_id, society_id, booking_id) REFERENCES amenity.bookings (tenant_id, society_id, id)
);
CREATE INDEX booking_events_by_booking ON amenity.booking_events (booking_id, created_at);
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON amenity.booking_items
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON amenity.booking_events
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();

-- The household that booked, as long as it lives there. Whoever booked themselves keeps it as long as they are at home
-- there, also when a new co-owner or a new record of the household changes since when it counts.
CREATE VIEW amenity.booking_owners WITH (security_invoker = true) AS
SELECT b.id AS booking_id, h.user_id FROM amenity.bookings b
JOIN property.unit_hosts h ON h.unit_id = b.unit_id AND (h.since = b.household_since OR h.user_id = b.created_by)
WHERE h.user_id IS NOT NULL;

-- Bookings that have begun, or that were cancelled too late, and what they cost. The next bill of the unit takes them.
CREATE VIEW amenity.charges WITH (security_invoker = true) AS
SELECT b.id AS booking_id, b.tenant_id, b.society_id, b.book_id, b.account_id, b.unit_id, p.name AS place, b.starts_at, b.status = 'cancelled' AS cancelled, b.charge_minor
FROM amenity.bookings b JOIN amenity.places p ON p.id = b.place_id
WHERE b.charge_minor > 0 AND (b.status = 'cancelled' OR b.starts_at <= now());

-- What the accounts keep about bookings

ALTER TABLE finance.invoice_lines ADD COLUMN booking_id uuid,
    ADD FOREIGN KEY (tenant_id, book_id, booking_id) REFERENCES amenity.bookings (tenant_id, book_id, id),
    DROP CONSTRAINT invoice_lines_kind_check,
    ADD CONSTRAINT invoice_lines_kind_check CHECK (kind IN ('charge', 'tax', 'late_fee', 'extra', 'booking')),
    ADD CONSTRAINT invoice_lines_booking_check CHECK ((kind = 'booking') = (booking_id IS NOT NULL));
-- Nobody pays for a booking twice.
CREATE UNIQUE INDEX invoice_lines_one_per_booking ON finance.invoice_lines (booking_id) WHERE booking_id IS NOT NULL;

ALTER TABLE finance.deposits ADD COLUMN booking_id uuid,
    ADD FOREIGN KEY (tenant_id, society_id, booking_id) REFERENCES amenity.bookings (tenant_id, society_id, id);
CREATE UNIQUE INDEX deposits_one_per_booking ON finance.deposits (booking_id) WHERE status = 'received' AND booking_id IS NOT NULL;

CREATE VIEW finance.billed_bookings WITH (security_invoker = true) AS
SELECT l.booking_id, i.id AS invoice_id, i.number AS invoice_number
FROM finance.invoice_lines l JOIN finance.invoices i ON i.id = l.invoice_id WHERE l.booking_id IS NOT NULL;

-- Accounts that places, and bookings that are not on a bill yet, go on needing.
CREATE VIEW amenity.accounts_in_use WITH (security_invoker = true) AS
SELECT account_id FROM amenity.places WHERE account_id IS NOT NULL AND status = 'active'
UNION
SELECT b.account_id FROM amenity.bookings b WHERE b.price_minor > 0 AND (b.status IN ('requested', 'booked') OR b.charge_minor > 0)
    AND NOT EXISTS (SELECT 1 FROM finance.billed_bookings x WHERE x.booking_id = b.id);

CREATE VIEW finance.booking_deposits WITH (security_invoker = true) AS
SELECT d.booking_id, d.id AS deposit_id, d.number, d.amount_minor, (d.amount_minor - d.returned_minor - d.kept_minor)::bigint AS held_minor
FROM finance.deposits d WHERE d.booking_id IS NOT NULL AND d.status = 'received';

-- Units with a bill that is due and open, and since when.
CREATE VIEW finance.late_units WITH (security_invoker = true) AS
SELECT i.society_id, i.unit_id, min(i.due_on) AS since
FROM finance.invoices i WHERE i.status = 'published' AND i.open_minor > 0
GROUP BY i.society_id, i.unit_id;

-- The helpdesk

ALTER TABLE maintenance.settings
    -- New requests go to whoever of the team has the least open work.
    ADD COLUMN auto_assign boolean NOT NULL DEFAULT true;

-- How long after a deadline the maintenance manager hears of it, and then the committee.
ALTER TABLE maintenance.sla_policies
    ADD COLUMN manager_amount smallint NOT NULL DEFAULT 1 CHECK (manager_amount BETWEEN 1 AND 365),
    ADD COLUMN manager_unit text NOT NULL DEFAULT 'days' CHECK (manager_unit IN ('hours', 'days')),
    ADD COLUMN committee_amount smallint NOT NULL DEFAULT 3 CHECK (committee_amount BETWEEN 1 AND 365),
    ADD COLUMN committee_unit text NOT NULL DEFAULT 'days' CHECK (committee_unit IN ('hours', 'days'));
UPDATE maintenance.sla_policies SET manager_amount = 1, manager_unit = 'hours', committee_amount = 4, committee_unit = 'hours' WHERE priority = 'emergency';
UPDATE maintenance.sla_policies SET manager_amount = 4, manager_unit = 'hours', committee_amount = 2, committee_unit = 'days' WHERE priority = 'urgent';

ALTER TABLE maintenance.sla_events DROP CONSTRAINT sla_events_kind_check,
    ADD CONSTRAINT sla_events_kind_check CHECK (kind IN ('reply_soon', 'reply_missed', 'reply_manager',
        'resolve_soon', 'resolve_missed', 'resolve_manager', 'resolve_committee'));
CREATE INDEX tickets_by_assignee ON maintenance.tickets (assignee_id) WHERE ended_at IS NULL AND assignee_id IS NOT NULL;

-- Who has leave today, for whoever gives out work.
CREATE VIEW hr.on_leave WITH (security_invoker = true) AS
SELECT e.user_id, e.society_id FROM hr.employees e
JOIN platform.societies s ON s.id = e.society_id
JOIN hr.leave_requests l ON l.employee_id = e.id AND l.status = 'approved' AND NOT l.half_day
    AND (now() AT TIME ZONE s.timezone)::date BETWEEN l.first_day AND l.last_day
WHERE e.user_id IS NOT NULL;

GRANT SELECT ON amenity.booking_owners, amenity.charges, amenity.accounts_in_use, finance.billed_bookings, finance.booking_deposits, finance.late_units, hr.on_leave TO communityos_app;
GRANT SELECT, INSERT, UPDATE ON amenity.settings, amenity.places, amenity.closures TO communityos_app;
GRANT SELECT, INSERT, DELETE ON amenity.hours, amenity.prices, amenity.extras TO communityos_app;
GRANT SELECT, INSERT ON amenity.bookings, amenity.booking_items, amenity.booking_events TO communityos_app;
GRANT UPDATE (status, charge_minor) ON amenity.bookings TO communityos_app;

DO $$
DECLARE t text;
BEGIN
    FOR t IN SELECT tablename FROM pg_tables WHERE schemaname = 'amenity'
    LOOP
        EXECUTE format('ALTER TABLE amenity.%I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON amenity.%I USING (platform.is_system_scope()
            OR tenant_id = platform.current_tenant_id())', t);
    END LOOP;
END
$$;

INSERT INTO iam.permissions (code, is_read, inherits_to_club, module, when_suspended, description) VALUES
    ('amenity.place.view', true, false, 'core', false, 'See which places can be booked, and when they are free'),
    ('amenity.place.manage', false, false, 'core', false, 'Add places, and change their hours, prices and rules'),
    ('amenity.booking.view', true, false, 'core', false, 'See who booked the hall and other places'),
    ('amenity.booking.create', false, false, 'core', false, 'Book the hall and other places'),
    ('amenity.booking.approve', false, false, 'core', false, 'Decide about bookings, and cancel them'),
    ('maintenance.ticket.oversee', true, false, 'maintenance', false, 'Hear about requests that stay late for long');
WITH wanted (role, access, codes) AS (VALUES
    ('resident', 'any', '{amenity.place.view}'::text[]),
    ('resident', 'own', '{amenity.booking.view,amenity.booking.create}'),
    ('society_admin', 'any', '{amenity.place.view,amenity.place.manage,amenity.booking.view,amenity.booking.create,amenity.booking.approve}'),
    ('secretary', 'any', '{amenity.place.view,amenity.booking.view,amenity.booking.create,amenity.booking.approve,maintenance.ticket.oversee}'),
    ('maintenance_manager', 'any', '{amenity.place.view,amenity.place.manage,amenity.booking.view,amenity.booking.create,amenity.booking.approve}'),
    ('president', 'any', '{amenity.place.view,amenity.booking.view,amenity.booking.approve,maintenance.ticket.oversee}'),
    ('treasurer', 'any', '{amenity.place.view,amenity.booking.view,maintenance.ticket.oversee}'),
    ('accountant', 'any', '{amenity.place.view,amenity.booking.view}'))
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, w.access
FROM wanted w CROSS JOIN LATERAL unnest(w.codes) c
LEFT JOIN iam.roles r ON r.code = w.role AND r.society_id IS NULL
LEFT JOIN iam.permissions p ON p.code = c;
