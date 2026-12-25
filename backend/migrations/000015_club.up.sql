-- Clubs: plans, memberships, facilities, bookings, events and classes, the restaurant, and what members owe.
-- See ADR-0020 for the club as a unit of its own, and ADR-0021 for sessions and places.

CREATE SCHEMA club;
GRANT USAGE ON SCHEMA club TO communityos_app;

CREATE TABLE club.clubs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    description text,
    -- How to reach the club.
    contact text,
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'closed')),
    -- Without it only people who own or live in a unit can become members.
    accepts_outsiders boolean NOT NULL DEFAULT false,
    -- A bill for a membership is due this many days after it was made.
    due_days smallint NOT NULL DEFAULT 7 CHECK (due_days BETWEEN 0 AND 90),
    -- So many days after a bill was due, a member who has not paid can no longer book.
    block_after_days smallint NOT NULL DEFAULT 15 CHECK (block_after_days BETWEEN 0 AND 365),
    -- Someone who cancels gets everything back up to one moment, a part up to a later one, and then nothing.
    full_refund_hours smallint NOT NULL DEFAULT 24 CHECK (full_refund_hours BETWEEN 0 AND 720),
    part_refund_hours smallint NOT NULL DEFAULT 4 CHECK (part_refund_hours >= 0),
    part_refund_percent smallint NOT NULL DEFAULT 50 CHECK (part_refund_percent BETWEEN 0 AND 100),
    -- Until so many hours before the start, a free place goes to whoever waits for it.
    waitlist_until_hours smallint NOT NULL DEFAULT 2 CHECK (waitlist_until_hours BETWEEN 0 AND 168),
    -- The last membership number given out.
    last_member integer NOT NULL DEFAULT 0,
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    CHECK (part_refund_hours <= full_refund_hours)
);
CREATE UNIQUE INDEX clubs_one_per_name ON club.clubs (society_id, lower(name));

CREATE TABLE club.plans (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    description text,
    kind text NOT NULL CHECK (kind IN ('individual', 'family', 'corporate')),
    period text NOT NULL CHECK (period IN ('month', 'quarter', 'year')),
    price_minor bigint NOT NULL CHECK (price_minor >= 0),
    max_people smallint NOT NULL CHECK (max_people BETWEEN 1 AND 500),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'closed')),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, club_id, id),
    FOREIGN KEY (tenant_id, society_id, club_id) REFERENCES club.clubs (tenant_id, society_id, id),
    CHECK ((kind = 'individual') = (max_people = 1))
);
CREATE UNIQUE INDEX plans_one_per_name ON club.plans (club_id, lower(name));

-- Whether someone is a member today follows from the status and the terms, so nothing has to run at midnight.
CREATE TABLE club.memberships (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid NOT NULL,
    plan_id uuid NOT NULL,
    -- Given out when the club accepts it.
    number integer,
    -- The company, for a corporate membership.
    company text CHECK (length(btrim(company)) > 0),
    note text,
    status text NOT NULL DEFAULT 'applied' CHECK (status IN ('applied', 'active', 'suspended', 'ended', 'declined', 'withdrawn')),
    -- Until this day they can book although a bill is late.
    lenient_until date,
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, club_id, id),
    UNIQUE (club_id, number),
    FOREIGN KEY (tenant_id, society_id, club_id) REFERENCES club.clubs (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, club_id, plan_id) REFERENCES club.plans (tenant_id, club_id, id),
    CHECK ((number IS NULL) = (status IN ('applied', 'declined', 'withdrawn')))
);
CREATE INDEX memberships_by_club ON club.memberships (club_id, created_at, id);

-- The people of a membership. The main one signs for the others.
CREATE TABLE club.people (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid NOT NULL,
    membership_id uuid NOT NULL,
    -- Null for someone who is not on the register of the society.
    resident_id uuid,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    email text,
    phone text,
    is_main boolean NOT NULL DEFAULT false,
    -- A new number makes every earlier card of this person worthless.
    card_version integer NOT NULL DEFAULT 1,
    removed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, club_id, id),
    FOREIGN KEY (tenant_id, club_id, membership_id) REFERENCES club.memberships (tenant_id, club_id, id),
    FOREIGN KEY (tenant_id, society_id, resident_id) REFERENCES resident.residents (tenant_id, society_id, id)
);
CREATE UNIQUE INDEX people_one_main ON club.people (membership_id) WHERE is_main AND removed_at IS NULL;
-- Nobody is a member of the same club twice.
CREATE UNIQUE INDEX people_one_membership ON club.people (club_id, resident_id) WHERE removed_at IS NULL;
CREATE INDEX people_by_membership ON club.people (membership_id);

-- What someone owes the club, and what they paid.
CREATE TABLE club.bills (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid NOT NULL,
    book_id uuid NOT NULL,
    number integer NOT NULL,
    kind text NOT NULL CHECK (kind IN ('membership', 'booking', 'event', 'restaurant')),
    -- Null for a guest of the restaurant who pays at once.
    membership_id uuid,
    bill_to text NOT NULL CHECK (length(btrim(bill_to)) > 0),
    title text NOT NULL CHECK (length(btrim(title)) > 0),
    issued_on date NOT NULL,
    due_on date NOT NULL,
    total_minor bigint NOT NULL CHECK (total_minor > 0),
    -- The sums of the entries. The first is what no longer has to be paid.
    credited_minor bigint NOT NULL DEFAULT 0 CONSTRAINT bills_not_overcredited CHECK (credited_minor BETWEEN 0 AND total_minor),
    paid_minor bigint NOT NULL DEFAULT 0 CHECK (paid_minor >= 0),
    refunded_minor bigint NOT NULL DEFAULT 0 CHECK (refunded_minor >= 0),
    open_minor bigint NOT NULL GENERATED ALWAYS AS (greatest(total_minor - credited_minor - paid_minor + refunded_minor, 0)) STORED,
    -- What the club has to pay back.
    owed_back_minor bigint NOT NULL GENERATED ALWAYS AS (greatest(paid_minor - refunded_minor - total_minor + credited_minor, 0)) STORED,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, club_id, id),
    UNIQUE (tenant_id, book_id, id),
    UNIQUE (book_id, number),
    FOREIGN KEY (tenant_id, society_id, club_id) REFERENCES club.clubs (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, club_id, membership_id) REFERENCES club.memberships (tenant_id, club_id, id),
    CHECK (due_on >= issued_on),
    CONSTRAINT bills_not_overpaid CHECK (paid_minor - refunded_minor <= total_minor),
    CONSTRAINT bills_not_overrefunded CHECK (refunded_minor <= greatest(paid_minor + credited_minor - total_minor, 0))
);
CREATE INDEX bills_by_club ON club.bills (club_id, created_at, id);
CREATE INDEX bills_open ON club.bills (membership_id, due_on) WHERE open_minor > 0;

CREATE TABLE club.bill_lines (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid NOT NULL,
    bill_id uuid NOT NULL,
    position smallint NOT NULL,
    description text NOT NULL CHECK (length(btrim(description)) > 0),
    quantity integer NOT NULL CHECK (quantity > 0),
    amount_minor bigint NOT NULL CHECK (amount_minor >= 0),
    UNIQUE (bill_id, position),
    FOREIGN KEY (tenant_id, club_id, bill_id) REFERENCES club.bills (tenant_id, club_id, id)
);

-- What happened to a bill after it was made. Mistakes are undone by another row.
CREATE TABLE club.bill_entries (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid NOT NULL,
    book_id uuid NOT NULL,
    bill_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('payment', 'credit', 'refund', 'undo')),
    -- The number of the receipt, for a payment.
    number integer,
    happened_on date NOT NULL,
    amount_minor bigint NOT NULL CHECK (amount_minor > 0),
    method text CHECK (method IN ('transfer', 'upi', 'cheque', 'cash', 'other')),
    reference text,
    money_account_id uuid,
    reason text CHECK (length(btrim(reason)) > 0),
    undoes_id uuid UNIQUE,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, bill_id, id),
    FOREIGN KEY (tenant_id, society_id, club_id) REFERENCES club.clubs (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, book_id, bill_id) REFERENCES club.bills (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, book_id, money_account_id) REFERENCES finance.money_accounts (tenant_id, book_id, id),
    FOREIGN KEY (tenant_id, bill_id, undoes_id) REFERENCES club.bill_entries (tenant_id, bill_id, id),
    CHECK ((kind = 'undo') = (undoes_id IS NOT NULL)),
    CHECK ((kind = 'payment') = (number IS NOT NULL)),
    CHECK (kind = 'credit' AND num_nonnulls(method, money_account_id) = 0 OR kind <> 'credit' AND num_nonnulls(method, money_account_id) = 2),
    CHECK (kind NOT IN ('credit', 'undo') OR reason IS NOT NULL)
);
CREATE INDEX bill_entries_by_bill ON club.bill_entries (bill_id, created_at);

-- Keeps the sums of a bill true. Its checks refuse whatever does not add up.
CREATE FUNCTION club.apply_bill_entry() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    what text := NEW.kind;
    change bigint := NEW.amount_minor;
BEGIN
    IF what = 'undo' THEN
        SELECT e.kind, -e.amount_minor INTO what, change FROM club.bill_entries e WHERE e.id = NEW.undoes_id;
        IF what NOT IN ('payment', 'refund') OR change <> -NEW.amount_minor THEN
            RAISE EXCEPTION 'only a whole payment or refund can be undone' USING ERRCODE = 'check_violation';
        END IF;
    END IF;
    UPDATE club.bills SET
        paid_minor = paid_minor + CASE what WHEN 'payment' THEN change ELSE 0 END,
        credited_minor = credited_minor + CASE what WHEN 'credit' THEN change ELSE 0 END,
        refunded_minor = refunded_minor + CASE what WHEN 'refund' THEN change ELSE 0 END
    WHERE id = NEW.bill_id;
    RETURN NULL;
END
$$;
CREATE TRIGGER apply AFTER INSERT ON club.bill_entries FOR EACH ROW EXECUTE FUNCTION club.apply_bill_entry();
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON club.bills
    FOR EACH ROW EXECUTE FUNCTION finance.keep_record('paid_minor', 'credited_minor', 'refunded_minor', 'open_minor', 'owed_back_minor');
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON club.bill_lines
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON club.bill_entries
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();

-- The time that a membership covers: one row for each month, quarter or year. Both days count.
CREATE TABLE club.terms (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid NOT NULL,
    membership_id uuid NOT NULL,
    plan_id uuid NOT NULL,
    -- As it was then. The plan may change its name later.
    plan_name text NOT NULL,
    starts_on date NOT NULL,
    ends_on date NOT NULL,
    bill_id uuid UNIQUE,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, club_id, id),
    FOREIGN KEY (tenant_id, club_id, membership_id) REFERENCES club.memberships (tenant_id, club_id, id),
    FOREIGN KEY (tenant_id, club_id, plan_id) REFERENCES club.plans (tenant_id, club_id, id),
    FOREIGN KEY (tenant_id, club_id, bill_id) REFERENCES club.bills (tenant_id, club_id, id),
    CHECK (ends_on >= starts_on),
    CONSTRAINT terms_do_not_overlap EXCLUDE USING gist (membership_id WITH =, daterange(starts_on, ends_on, '[]') WITH &&)
);

CREATE TABLE club.membership_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid NOT NULL,
    membership_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('applied', 'approved', 'declined', 'withdrawn', 'renewed', 'suspended', 'resumed', 'ended', 'lenient', 'people')),
    -- What the member can read about it.
    reason text,
    by_user uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY (tenant_id, club_id, membership_id) REFERENCES club.memberships (tenant_id, club_id, id)
);
CREATE INDEX membership_events_by_membership ON club.membership_events (membership_id, created_at);

-- A court, a pool, a hall or a restaurant.
CREATE TABLE club.facilities (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    kind text NOT NULL CHECK (kind IN ('sport', 'pool', 'gym', 'room', 'restaurant', 'other')),
    description text,
    -- How long one slot is. The first starts when the facility opens.
    slot_minutes smallint NOT NULL CHECK (slot_minutes BETWEEN 15 AND 1440),
    -- True where one booking takes the whole court or table, however many people come.
    whole boolean NOT NULL,
    -- For a booking where it takes the whole, otherwise for each member.
    price_minor bigint NOT NULL DEFAULT 0 CHECK (price_minor >= 0),
    guest_fee_minor bigint NOT NULL DEFAULT 0 CHECK (guest_fee_minor >= 0),
    max_guests smallint NOT NULL DEFAULT 0 CHECK (max_guests BETWEEN 0 AND 100),
    -- How many days ahead members can book, and how many bookings they can have open.
    book_ahead_days smallint NOT NULL DEFAULT 7 CHECK (book_ahead_days BETWEEN 0 AND 365),
    max_open smallint CHECK (max_open BETWEEN 1 AND 100),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'closed')),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, club_id, id),
    FOREIGN KEY (tenant_id, society_id, club_id) REFERENCES club.clubs (tenant_id, society_id, id)
);
CREATE UNIQUE INDEX facilities_one_per_name ON club.facilities (club_id, lower(name));

-- What is booked: court 1, court 2, table 4. A pool is one thing with room for many.
CREATE TABLE club.resources (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid NOT NULL,
    facility_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    -- For how many people.
    capacity smallint NOT NULL CHECK (capacity BETWEEN 1 AND 5000),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'closed')),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, club_id, id),
    FOREIGN KEY (tenant_id, club_id, facility_id) REFERENCES club.facilities (tenant_id, club_id, id)
);
CREATE UNIQUE INDEX resources_one_per_name ON club.resources (facility_id, lower(name));

-- When it is open, in minutes after midnight. A day can have several rows.
CREATE TABLE club.hours (
    facility_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid NOT NULL,
    -- 0 is Sunday.
    weekday smallint NOT NULL CHECK (weekday BETWEEN 0 AND 6),
    opens smallint NOT NULL CHECK (opens BETWEEN 0 AND 1439),
    closes smallint NOT NULL CHECK (closes BETWEEN 1 AND 1440),
    PRIMARY KEY (facility_id, weekday, opens),
    FOREIGN KEY (tenant_id, club_id, facility_id) REFERENCES club.facilities (tenant_id, club_id, id),
    CHECK (closes > opens),
    CONSTRAINT hours_do_not_overlap EXCLUDE USING gist (facility_id WITH =, weekday WITH =, int4range(opens, closes) WITH &&)
);

-- Days or hours in which nothing can be booked, such as for repairs.
CREATE TABLE club.closures (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid NOT NULL,
    facility_id uuid NOT NULL,
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL,
    reason text NOT NULL CHECK (length(btrim(reason)) > 0),
    -- Set when it opens again earlier.
    removed_at timestamptz,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, club_id, facility_id) REFERENCES club.facilities (tenant_id, club_id, id),
    CHECK (ends_at > starts_at)
);
CREATE INDEX closures_by_facility ON club.closures (facility_id, ends_at) WHERE removed_at IS NULL;

-- An event happens once or a few times. A class is held regularly, by a coach.
CREATE TABLE club.events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('event', 'class')),
    title text NOT NULL CHECK (length(btrim(title)) > 0),
    description text,
    led_by text,
    -- Where it is, unless it takes up something that can be booked.
    place text,
    resource_id uuid,
    capacity smallint NOT NULL CHECK (capacity BETWEEN 1 AND 5000),
    -- For each member, each time.
    price_minor bigint NOT NULL DEFAULT 0 CHECK (price_minor >= 0),
    guest_fee_minor bigint NOT NULL DEFAULT 0 CHECK (guest_fee_minor >= 0),
    max_guests smallint NOT NULL DEFAULT 0 CHECK (max_guests BETWEEN 0 AND 100),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'cancelled')),
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, club_id, id),
    FOREIGN KEY (tenant_id, society_id, club_id) REFERENCES club.clubs (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, club_id, resource_id) REFERENCES club.resources (tenant_id, club_id, id)
);
CREATE INDEX events_by_club ON club.events (club_id, created_at, id);

-- A time with places: a slot of a court, a table for the evening, one lesson of a class, or an event. A slot
-- gets its row with its first booking. Every place is taken here, so nothing else has to prevent overbooking.
CREATE TABLE club.sessions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid NOT NULL,
    resource_id uuid,
    event_id uuid,
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL,
    capacity smallint NOT NULL CHECK (capacity > 0),
    taken smallint NOT NULL DEFAULT 0,
    -- "released" is a slot that everyone cancelled, so the time is free for something else.
    status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'released', 'cancelled')),
    reason text,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, club_id, id),
    FOREIGN KEY (tenant_id, society_id, club_id) REFERENCES club.clubs (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, club_id, resource_id) REFERENCES club.resources (tenant_id, club_id, id),
    FOREIGN KEY (tenant_id, club_id, event_id) REFERENCES club.events (tenant_id, club_id, id),
    CHECK (num_nonnulls(resource_id, event_id) > 0),
    CHECK (ends_at > starts_at),
    CONSTRAINT sessions_not_overbooked CHECK (taken BETWEEN 0 AND capacity),
    CHECK (status = 'open' OR taken = 0),
    CONSTRAINT sessions_do_not_overlap EXCLUDE USING gist (resource_id WITH =, tstzrange(starts_at, ends_at) WITH &&) WHERE (status = 'open')
);
CREATE INDEX sessions_by_event ON club.sessions (event_id, starts_at) WHERE event_id IS NOT NULL;
CREATE INDEX sessions_by_time ON club.sessions (club_id, starts_at);

CREATE TABLE club.bookings (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid NOT NULL,
    session_id uuid NOT NULL,
    membership_id uuid NOT NULL,
    -- Who booked it, and is responsible for the guests.
    person_id uuid NOT NULL,
    -- How many of the places of the session it takes.
    places smallint NOT NULL CHECK (places > 0),
    status text NOT NULL CHECK (status IN ('waiting', 'booked', 'arrived', 'cancelled')),
    price_minor bigint NOT NULL CHECK (price_minor >= 0),
    bill_id uuid UNIQUE,
    -- The rules for cancelling as they were when it was booked.
    full_refund_hours smallint NOT NULL,
    part_refund_hours smallint NOT NULL,
    part_refund_percent smallint NOT NULL,
    -- When someone who waited got the place.
    moved_up_at timestamptz,
    cancelled_at timestamptz,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, club_id, id),
    FOREIGN KEY (tenant_id, club_id, session_id) REFERENCES club.sessions (tenant_id, club_id, id),
    FOREIGN KEY (tenant_id, club_id, membership_id) REFERENCES club.memberships (tenant_id, club_id, id),
    FOREIGN KEY (tenant_id, club_id, person_id) REFERENCES club.people (tenant_id, club_id, id),
    FOREIGN KEY (tenant_id, club_id, bill_id) REFERENCES club.bills (tenant_id, club_id, id),
    CHECK ((status = 'cancelled') = (cancelled_at IS NOT NULL)),
    CHECK (status <> 'waiting' OR bill_id IS NULL)
);
CREATE INDEX bookings_by_session ON club.bookings (session_id, created_at);
CREATE INDEX bookings_by_membership ON club.bookings (membership_id, created_at, id);

-- Who comes: people of the membership, and guests.
CREATE TABLE club.booking_people (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid NOT NULL,
    booking_id uuid NOT NULL,
    position smallint NOT NULL,
    -- Null for a guest.
    person_id uuid,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    arrived_at timestamptz,
    arrived_by uuid REFERENCES identity.users(id),
    UNIQUE (booking_id, position),
    UNIQUE (booking_id, person_id),
    FOREIGN KEY (tenant_id, club_id, booking_id) REFERENCES club.bookings (tenant_id, club_id, id),
    FOREIGN KEY (tenant_id, club_id, person_id) REFERENCES club.people (tenant_id, club_id, id),
    CHECK ((arrived_at IS NULL) = (arrived_by IS NULL))
);

CREATE TABLE club.booking_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid NOT NULL,
    booking_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('waiting', 'booked', 'moved_up', 'arrived', 'cancelled')),
    reason text,
    -- For a cancellation: how much of the price no longer has to be paid.
    refund_percent smallint CHECK (refund_percent BETWEEN 0 AND 100),
    -- Null when the application gave them the place.
    by_user uuid REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY (tenant_id, club_id, booking_id) REFERENCES club.bookings (tenant_id, club_id, id)
);
CREATE INDEX booking_events_by_booking ON club.booking_events (booking_id, created_at);

CREATE TABLE club.menu_items (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid NOT NULL,
    facility_id uuid NOT NULL,
    -- The part of the menu, such as "Starters".
    section text NOT NULL CHECK (length(btrim(section)) > 0),
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    description text,
    price_minor bigint NOT NULL CHECK (price_minor >= 0),
    -- "sold_out" stays on the menu, "removed" does not.
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'sold_out', 'removed')),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, club_id, id),
    FOREIGN KEY (tenant_id, club_id, facility_id) REFERENCES club.facilities (tenant_id, club_id, id)
);
CREATE UNIQUE INDEX menu_items_one_per_name ON club.menu_items (facility_id, lower(name)) WHERE status <> 'removed';

CREATE TABLE club.orders (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid NOT NULL,
    facility_id uuid NOT NULL,
    -- The table. Null for something to take away.
    resource_id uuid,
    membership_id uuid,
    -- Who it is for, unless it is for a member.
    customer text,
    note text,
    status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'billed', 'cancelled')),
    bill_id uuid UNIQUE,
    reason text,
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, club_id, id),
    FOREIGN KEY (tenant_id, club_id, facility_id) REFERENCES club.facilities (tenant_id, club_id, id),
    FOREIGN KEY (tenant_id, club_id, resource_id) REFERENCES club.resources (tenant_id, club_id, id),
    FOREIGN KEY (tenant_id, club_id, membership_id) REFERENCES club.memberships (tenant_id, club_id, id),
    FOREIGN KEY (tenant_id, club_id, bill_id) REFERENCES club.bills (tenant_id, club_id, id),
    CHECK (status = 'billed' OR bill_id IS NULL),
    CHECK (status <> 'cancelled' OR length(btrim(reason)) > 0)
);
CREATE INDEX orders_by_facility ON club.orders (facility_id, created_at, id);

CREATE TABLE club.order_items (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    club_id uuid NOT NULL,
    order_id uuid NOT NULL,
    menu_item_id uuid NOT NULL,
    -- As they were when it was ordered.
    name text NOT NULL,
    price_minor bigint NOT NULL CHECK (price_minor >= 0),
    quantity smallint NOT NULL CHECK (quantity BETWEEN 1 AND 500),
    UNIQUE (order_id, menu_item_id),
    FOREIGN KEY (tenant_id, club_id, order_id) REFERENCES club.orders (tenant_id, club_id, id),
    FOREIGN KEY (tenant_id, club_id, menu_item_id) REFERENCES club.menu_items (tenant_id, club_id, id)
);

CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON club.membership_events
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON club.booking_events
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();

-- How a membership stands today. Someone may use the club when the state is "current", and make new bookings
-- as long as nothing is late for too long.
CREATE VIEW club.standings WITH (security_invoker = true) AS
WITH today AS (
    SELECT id AS society_id, (now() AT TIME ZONE timezone)::date AS day FROM platform.societies
)
SELECT m.id AS membership_id, m.club_id,
    CASE WHEN m.status <> 'active' THEN m.status
        WHEN t.current THEN 'current'
        WHEN t.last_day >= d.day THEN 'not_started'
        ELSE 'expired' END AS state,
    t.first_day::date AS first_day, t.last_day::date AS last_day, b.open_minor, b.late_since::date AS late_since,
    COALESCE(d.day >= b.late_since + c.block_after_days AND (m.lenient_until IS NULL OR m.lenient_until < d.day), false)::boolean AS blocked
FROM club.memberships m
JOIN club.clubs c ON c.id = m.club_id
JOIN today d ON d.society_id = m.society_id,
    LATERAL (SELECT min(t.starts_on) AS first_day, max(t.ends_on) AS last_day,
            COALESCE(bool_or(d.day BETWEEN t.starts_on AND t.ends_on), false) AS current
        FROM club.terms t WHERE t.membership_id = m.id) t,
    LATERAL (SELECT COALESCE(sum(b.open_minor), 0)::bigint AS open_minor, min(b.due_on) FILTER (WHERE b.due_on < d.day) AS late_since
        FROM club.bills b WHERE b.membership_id = m.id AND b.open_minor > 0) b;

GRANT SELECT ON club.standings TO communityos_app;
GRANT SELECT, INSERT, UPDATE ON club.clubs, club.plans, club.memberships, club.people, club.bills, club.terms, club.facilities,
    club.resources, club.closures, club.events, club.sessions, club.bookings, club.booking_people, club.menu_items, club.orders
    TO communityos_app;
GRANT SELECT, INSERT ON club.bill_lines, club.bill_entries, club.membership_events, club.booking_events TO communityos_app;
GRANT SELECT, INSERT, DELETE ON club.hours, club.order_items TO communityos_app;

DO $$
DECLARE t text;
BEGIN
    FOR t IN SELECT format('club.%I', tablename) FROM pg_tables WHERE schemaname = 'club'
    LOOP
        EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %s USING (platform.is_system_scope()
            OR tenant_id = platform.current_tenant_id())', t);
    END LOOP;
END
$$;

-- The books of a club belong to a club, and its bills to its own books.
ALTER TABLE finance.books ADD UNIQUE (tenant_id, club_id, id);
ALTER TABLE finance.books ADD CONSTRAINT books_club_fkey
    FOREIGN KEY (tenant_id, society_id, club_id) REFERENCES club.clubs (tenant_id, society_id, id);
ALTER TABLE club.bills ADD CONSTRAINT bills_book_fkey
    FOREIGN KEY (tenant_id, club_id, book_id) REFERENCES finance.books (tenant_id, club_id, id);

ALTER TABLE finance.counters DROP CONSTRAINT counters_kind_check;
ALTER TABLE finance.counters ADD CONSTRAINT counters_kind_check
    CHECK (kind IN ('journal', 'invoice', 'payment', 'expense', 'correction', 'club_bill', 'club_receipt'));
ALTER TABLE finance.accounts DROP CONSTRAINT accounts_purpose_check;
ALTER TABLE finance.accounts ADD CONSTRAINT accounts_purpose_check
    CHECK (purpose IN ('dues', 'credit', 'opening', 'late_fee', 'money', 'membership', 'booking', 'event', 'restaurant'));
ALTER TABLE finance.journals DROP CONSTRAINT journals_source_type_check;
ALTER TABLE finance.journals ADD CONSTRAINT journals_source_type_check
    CHECK (source_type IN ('manual', 'invoice', 'payment', 'settlement', 'expense', 'correction', 'club_bill', 'club_entry'));

-- A request that people of a club decide.
ALTER TABLE organization.approval_requests ADD COLUMN club_id uuid;
ALTER TABLE organization.approval_requests ADD CONSTRAINT approval_requests_club_fkey
    FOREIGN KEY (tenant_id, society_id, club_id) REFERENCES club.clubs (tenant_id, society_id, id);

ALTER TABLE communications.notifications DROP CONSTRAINT notifications_topic_check;
ALTER TABLE communications.notifications ADD CONSTRAINT notifications_topic_check
    CHECK (topic IN ('notices', 'meetings', 'approvals', 'requests', 'gate', 'maintenance', 'bills', 'clubs'));
ALTER TABLE communications.message_preferences ADD COLUMN club_emails boolean NOT NULL DEFAULT true;

CREATE OR REPLACE FUNCTION communications.wants_email(person uuid, society uuid, about text, always boolean) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
    SELECT always OR COALESCE((
        SELECT CASE about WHEN 'notices' THEN p.notice_emails WHEN 'meetings' THEN p.meeting_emails
            WHEN 'approvals' THEN p.approval_emails WHEN 'gate' THEN p.gate_emails
            WHEN 'maintenance' THEN p.maintenance_emails WHEN 'bills' THEN p.bill_emails
            WHEN 'clubs' THEN p.club_emails ELSE true END
        FROM communications.message_preferences p WHERE p.user_id = person AND p.society_id = society), true)
$$;

INSERT INTO iam.permissions (code, is_read, inherits_to_club, description) VALUES
    ('club.club.view', true, true, 'See a club, its plans, facilities and events'),
    ('club.club.create', false, false, 'Add clubs to the society'),
    ('club.settings.manage', false, false, 'Set the rules, plans, facilities, events and menus of a club'),
    ('club.membership.apply', false, true, 'Ask to become a member of a club'),
    ('club.bill.view', true, true, 'See what members owe a club'),
    ('club.payment.record', false, false, 'Take payments for a club and pay money back'),
    ('club.order.manage', false, false, 'Take orders in the restaurant of a club');
-- Guards check members at the gate, and members book for themselves.
UPDATE iam.permissions SET inherits_to_club = true WHERE code IN ('club.membership.check', 'club.booking.create');

INSERT INTO iam.roles (code, name, assignable_scopes, requires_mfa, description) VALUES
    ('club_receptionist', 'Club receptionist', '{club}', false, 'Checks members in, books for them and takes payments'),
    ('club_restaurant', 'Club restaurant staff', '{club}', false, 'Takes table bookings, orders and payments in the restaurant');
-- Now that a club has books, whoever runs it can change them.
UPDATE iam.roles SET requires_mfa = true WHERE code = 'club_manager';

WITH wanted (role, access, code) AS (
    SELECT v.role, v.access, unnest(v.codes) FROM (VALUES
        ('society_admin', 'any', '{club.club.view,club.club.create}'::text[]),
        ('treasurer', 'any', '{club.club.view}'),
        ('resident', 'any', '{club.club.view}'),
        ('resident', 'own', '{club.membership.apply,club.bill.view}'),
        ('club_manager', 'any', '{club.club.view,club.settings.manage,club.bill.view,club.payment.record,club.order.manage}'),
        ('club_accountant', 'any', '{club.club.view,club.bill.view,club.payment.record}'),
        ('club_receptionist', 'any', '{club.club.view,club.membership.view,club.membership.check,club.booking.view,club.booking.create,club.booking.checkin,club.bill.view,club.payment.record,club.order.manage}'),
        ('club_restaurant', 'any', '{club.club.view,club.membership.view,club.membership.check,club.booking.view,club.booking.create,club.booking.checkin,club.bill.view,club.payment.record,club.order.manage}')
    ) AS v (role, access, codes)
)
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, w.access
FROM wanted w
LEFT JOIN iam.roles r ON r.code = w.role
LEFT JOIN iam.permissions p ON p.code = w.code;
