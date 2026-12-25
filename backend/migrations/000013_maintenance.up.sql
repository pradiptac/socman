-- Teams, maintenance requests and the work on them, equipment, regular maintenance, contracts and spare
-- parts. See ADR-0016, and ADR-0017 for events that wait for their time.

ALTER TABLE integrations.outbox_events ADD COLUMN available_at timestamptz NOT NULL DEFAULT now();
UPDATE integrations.outbox_events SET available_at = occurred_at;
DROP INDEX integrations.outbox_events_unpublished;
CREATE INDEX outbox_events_unpublished ON integrations.outbox_events (available_at) WHERE published_at IS NULL;

-- A team. Who belongs to it follows from the roles that count there.
CREATE TABLE organization.departments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'closed')),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);
CREATE UNIQUE INDEX departments_one_per_name ON organization.departments (society_id, lower(name));

CREATE SCHEMA maintenance;
GRANT USAGE ON SCHEMA maintenance TO communityos_app;

-- When the office works. Societies without a row have the defaults of the application.
CREATE TABLE maintenance.settings (
    society_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    -- ISO days of the week, 1 for Monday.
    weekdays smallint[] NOT NULL CHECK (weekdays <@ '{1,2,3,4,5,6,7}'::smallint[] AND cardinality(weekdays) > 0),
    from_minute smallint NOT NULL CHECK (from_minute >= 0),
    until_minute smallint NOT NULL CHECK (until_minute <= 1440),
    version integer NOT NULL DEFAULT 1,
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    CHECK (until_minute > from_minute)
);

CREATE TABLE maintenance.holidays (
    society_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    day date NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    PRIMARY KEY (society_id, day),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);

-- How soon a request is answered and solved. Working time, unless it counts around the clock.
CREATE TABLE maintenance.sla_policies (
    society_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    priority text NOT NULL CHECK (priority IN ('normal', 'urgent', 'emergency')),
    around_the_clock boolean NOT NULL,
    reply_amount smallint NOT NULL CHECK (reply_amount BETWEEN 1 AND 365),
    reply_unit text NOT NULL CHECK (reply_unit IN ('hours', 'days')),
    resolve_amount smallint NOT NULL CHECK (resolve_amount BETWEEN 1 AND 365),
    resolve_unit text NOT NULL CHECK (resolve_unit IN ('hours', 'days')),
    PRIMARY KEY (society_id, priority),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);

-- The last number that a society gave to a request.
CREATE TABLE maintenance.numbers (
    society_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    last integer NOT NULL,
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);

CREATE TABLE maintenance.categories (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    -- The team that gets these requests. Without one they go to whoever runs maintenance.
    department_id uuid,
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'closed')),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    FOREIGN KEY (tenant_id, society_id, department_id) REFERENCES organization.departments (tenant_id, society_id, id)
);
CREATE UNIQUE INDEX categories_one_per_name ON maintenance.categories (society_id, lower(name));

-- Equipment that is looked after. It is retired, never deleted, so that its history stays.
CREATE TABLE maintenance.assets (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    code text NOT NULL CHECK (length(btrim(code)) > 0),
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    category_id uuid NOT NULL,
    place text,
    manufacturer text,
    model text,
    serial_number text,
    installed_on date,
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'retired')),
    retired_at timestamptz,
    retired_reason text,
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, category_id) REFERENCES maintenance.categories (tenant_id, society_id, id),
    CHECK ((status = 'retired') = (retired_at IS NOT NULL)),
    CHECK ((retired_at IS NULL) = (retired_reason IS NULL))
);
CREATE UNIQUE INDEX assets_one_per_code ON maintenance.assets (society_id, lower(code));

CREATE TABLE maintenance.asset_readings (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    asset_id uuid NOT NULL,
    -- What was read, such as "Running hours".
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    value numeric(14, 3) NOT NULL,
    read_by uuid NOT NULL REFERENCES identity.users(id),
    read_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, society_id, asset_id) REFERENCES maintenance.assets (tenant_id, society_id, id)
);
CREATE INDEX asset_readings_by_asset ON maintenance.asset_readings (asset_id, read_at DESC);

CREATE TABLE maintenance.asset_documents (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    asset_id uuid NOT NULL,
    file_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, society_id, asset_id) REFERENCES maintenance.assets (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, file_id) REFERENCES documents.files (tenant_id, society_id, id)
);
CREATE INDEX asset_documents_by_asset ON maintenance.asset_documents (asset_id);

-- Someone outside answers for equipment until a day: a maintenance contract or a warranty.
CREATE TABLE maintenance.contracts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('maintenance', 'warranty')),
    provider text NOT NULL CHECK (length(btrim(provider)) > 0),
    phone text,
    reference text,
    starts_on date NOT NULL,
    -- The last day on which it counts.
    ends_on date NOT NULL,
    note text,
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    CHECK (ends_on >= starts_on)
);

CREATE TABLE maintenance.contract_assets (
    contract_id uuid NOT NULL,
    asset_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    PRIMARY KEY (contract_id, asset_id),
    FOREIGN KEY (tenant_id, society_id, contract_id) REFERENCES maintenance.contracts (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, asset_id) REFERENCES maintenance.assets (tenant_id, society_id, id)
);
CREATE INDEX contract_assets_by_asset ON maintenance.contract_assets (asset_id);

-- Work that comes back: a service, an inspection, a round of cleaning.
CREATE TABLE maintenance.plans (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    title text NOT NULL CHECK (length(btrim(title)) > 0),
    instructions text,
    category_id uuid NOT NULL,
    asset_id uuid,
    place text,
    assignee_id uuid REFERENCES identity.users(id),
    checklist text[] NOT NULL DEFAULT '{}',
    -- Every so many days, weeks or months, counted from the first day.
    every smallint NOT NULL CHECK (every BETWEEN 1 AND 365),
    unit text NOT NULL CHECK (unit IN ('day', 'week', 'month')),
    first_on date NOT NULL,
    next_on date NOT NULL,
    days_to_finish smallint NOT NULL CHECK (days_to_finish BETWEEN 1 AND 90),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused')),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, category_id) REFERENCES maintenance.categories (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, asset_id) REFERENCES maintenance.assets (tenant_id, society_id, id),
    CHECK (next_on >= first_on)
);
CREATE INDEX plans_by_asset ON maintenance.plans (asset_id);

-- A request and the work on it are one record. Its state changes only as the application's table says.
CREATE TABLE maintenance.tickets (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    number integer NOT NULL,
    kind text NOT NULL CHECK (kind IN ('request', 'planned')),
    category_id uuid NOT NULL,
    department_id uuid,
    priority text NOT NULL CHECK (priority IN ('normal', 'urgent', 'emergency')),
    title text NOT NULL CHECK (length(btrim(title)) > 0),
    description text,
    -- Set for a home. Whoever moves in later does not see it.
    unit_id uuid,
    household_since date,
    place text,
    -- How to reach the person who asked, if they said so.
    contact text,
    asset_id uuid,
    plan_id uuid,
    created_by uuid REFERENCES identity.users(id),
    -- Then only a resident says that it is solved.
    for_resident boolean NOT NULL,
    status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'assigned', 'started', 'done', 'closed', 'cancelled')),
    assignee_id uuid REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    -- The deadlines count from here: when it was asked, or asked again.
    counts_from timestamptz NOT NULL,
    reply_due_at timestamptz,
    replied_at timestamptz,
    resolve_due_at timestamptz NOT NULL,
    done_at timestamptz,
    ended_at timestamptz,
    rating smallint CHECK (rating BETWEEN 1 AND 5),
    UNIQUE (tenant_id, society_id, id),
    UNIQUE (society_id, number),
    FOREIGN KEY (tenant_id, society_id, category_id) REFERENCES maintenance.categories (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, department_id) REFERENCES organization.departments (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, asset_id) REFERENCES maintenance.assets (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, plan_id) REFERENCES maintenance.plans (tenant_id, society_id, id),
    CHECK ((unit_id IS NULL) = (household_since IS NULL)),
    CHECK (kind = 'planned' OR description IS NOT NULL AND created_by IS NOT NULL),
    CHECK (kind = 'request' OR NOT for_resident),
    CHECK (plan_id IS NULL OR kind = 'planned'),
    CHECK (status NOT IN ('assigned', 'started') OR assignee_id IS NOT NULL),
    CHECK (status NOT IN ('done', 'closed') OR done_at IS NOT NULL),
    CHECK ((status IN ('closed', 'cancelled')) = (ended_at IS NOT NULL))
);
CREATE INDEX tickets_by_time ON maintenance.tickets (society_id, created_at DESC, id DESC);
CREATE INDEX tickets_open ON maintenance.tickets (society_id, resolve_due_at) WHERE status IN ('open', 'assigned', 'started');
CREATE INDEX tickets_by_asset ON maintenance.tickets (asset_id, created_at DESC);
CREATE INDEX tickets_by_unit ON maintenance.tickets (unit_id);
CREATE INDEX tickets_by_plan ON maintenance.tickets (plan_id);

-- Everything that happened to a request, in order. Nobody can change or remove it.
CREATE TABLE maintenance.ticket_updates (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    ticket_id uuid NOT NULL,
    -- A note is a comment that only those who work on it can read.
    kind text NOT NULL CHECK (kind IN ('comment', 'note', 'assigned', 'started', 'done', 'closed', 'reopened',
        'cancelled', 'moved', 'priority', 'asset')),
    -- Null for what happened by itself.
    actor_id uuid REFERENCES identity.users(id),
    text text CHECK (length(btrim(text)) > 0),
    assignee_id uuid REFERENCES identity.users(id),
    -- The new category or priority.
    value text,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY (tenant_id, society_id, ticket_id) REFERENCES maintenance.tickets (tenant_id, society_id, id),
    CHECK (kind NOT IN ('comment', 'note', 'done', 'reopened', 'cancelled') OR text IS NOT NULL),
    CHECK ((kind = 'assigned') = (assignee_id IS NOT NULL))
);
CREATE INDEX ticket_updates_by_ticket ON maintenance.ticket_updates (ticket_id, created_at);

CREATE TABLE maintenance.ticket_photos (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    ticket_id uuid NOT NULL,
    file_id uuid NOT NULL,
    -- From those who work on it, rather than from the resident.
    by_staff boolean NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, society_id, ticket_id) REFERENCES maintenance.tickets (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, file_id) REFERENCES documents.files (tenant_id, society_id, id)
);
CREATE INDEX ticket_photos_by_ticket ON maintenance.ticket_photos (ticket_id);

-- The checklist.
CREATE TABLE maintenance.ticket_tasks (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    ticket_id uuid NOT NULL,
    position smallint NOT NULL,
    title text NOT NULL CHECK (length(btrim(title)) > 0),
    result text CHECK (result IN ('ok', 'problem', 'not_applicable')),
    note text,
    checked_by uuid REFERENCES identity.users(id),
    checked_at timestamptz,
    UNIQUE (ticket_id, position),
    FOREIGN KEY (tenant_id, society_id, ticket_id) REFERENCES maintenance.tickets (tenant_id, society_id, id),
    CHECK (num_nulls(result, checked_by, checked_at) IN (0, 3)),
    CHECK (result IS DISTINCT FROM 'problem' OR note IS NOT NULL)
);

CREATE TABLE maintenance.work_logs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    ticket_id uuid NOT NULL,
    user_id uuid NOT NULL REFERENCES identity.users(id),
    minutes smallint NOT NULL CHECK (minutes BETWEEN 1 AND 1440),
    note text,
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, society_id, ticket_id) REFERENCES maintenance.tickets (tenant_id, society_id, id)
);
CREATE INDEX work_logs_by_ticket ON maintenance.work_logs (ticket_id, created_at);

-- Which deadlines came close and which were missed. Each counts once.
CREATE TABLE maintenance.sla_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    ticket_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('reply_soon', 'reply_missed', 'resolve_soon', 'resolve_missed')),
    due_at timestamptz NOT NULL,
    occurred_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (ticket_id, kind, due_at),
    FOREIGN KEY (tenant_id, society_id, ticket_id) REFERENCES maintenance.tickets (tenant_id, society_id, id)
);

-- Each day on which a plan was due. Without a ticket, the work from the time before was still open.
CREATE TABLE maintenance.plan_runs (
    plan_id uuid NOT NULL,
    planned_for date NOT NULL,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    ticket_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (plan_id, planned_for),
    FOREIGN KEY (tenant_id, society_id, plan_id) REFERENCES maintenance.plans (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, ticket_id) REFERENCES maintenance.tickets (tenant_id, society_id, id)
);

CREATE TABLE maintenance.spare_parts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    -- What is counted: pieces, metres, litres.
    unit text NOT NULL CHECK (length(btrim(unit)) > 0),
    place text,
    minimum numeric(12, 3) NOT NULL DEFAULT 0 CHECK (minimum >= 0),
    -- The sum of the movements, changed together with them.
    on_hand numeric(12, 3) NOT NULL DEFAULT 0 CHECK (on_hand >= 0),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'retired')),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);
CREATE UNIQUE INDEX spare_parts_one_per_name ON maintenance.spare_parts (society_id, lower(name));

CREATE TABLE maintenance.stock_movements (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    part_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('received', 'used', 'returned', 'corrected')),
    -- Below zero for what left the store.
    quantity numeric(12, 3) NOT NULL CHECK (quantity <> 0),
    ticket_id uuid,
    note text,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, society_id, part_id) REFERENCES maintenance.spare_parts (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, ticket_id) REFERENCES maintenance.tickets (tenant_id, society_id, id),
    CHECK (kind = 'corrected' OR (kind = 'used') = (quantity < 0)),
    CHECK (kind NOT IN ('used', 'returned') OR ticket_id IS NOT NULL),
    CHECK (kind <> 'corrected' OR note IS NOT NULL)
);
CREATE INDEX stock_movements_by_part ON maintenance.stock_movements (part_id, created_at DESC);
CREATE INDEX stock_movements_by_ticket ON maintenance.stock_movements (ticket_id);

-- Whose request it is: the household of the home, or the resident who asked about a shared place.
CREATE VIEW maintenance.ticket_owners WITH (security_invoker = true) AS
SELECT t.id AS ticket_id, h.user_id FROM maintenance.tickets t
JOIN property.unit_hosts h ON h.unit_id = t.unit_id AND h.since = t.household_since
WHERE h.user_id IS NOT NULL
UNION
SELECT t.id, t.created_by FROM maintenance.tickets t WHERE t.for_resident AND t.unit_id IS NULL;

-- A request with the names of what it refers to.
CREATE VIEW maintenance.ticket_details WITH (security_invoker = true) AS
SELECT t.*, c.name AS category_name, d.name AS department_name, u.code AS unit_code, a.code AS asset_code, a.name AS asset_name,
    w.display_name AS assignee_name, b.display_name AS created_by_name
FROM maintenance.tickets t
JOIN maintenance.categories c ON c.id = t.category_id
LEFT JOIN organization.departments d ON d.id = t.department_id
LEFT JOIN property.units u ON u.id = t.unit_id
LEFT JOIN maintenance.assets a ON a.id = t.asset_id
LEFT JOIN identity.users w ON w.id = t.assignee_id
LEFT JOIN identity.users b ON b.id = t.created_by;

GRANT SELECT ON maintenance.ticket_owners, maintenance.ticket_details TO communityos_app;
GRANT SELECT, INSERT, UPDATE ON organization.departments, maintenance.settings, maintenance.sla_policies, maintenance.numbers,
    maintenance.categories, maintenance.assets, maintenance.contracts, maintenance.plans, maintenance.tickets,
    maintenance.ticket_tasks, maintenance.spare_parts TO communityos_app;
GRANT SELECT, INSERT, DELETE ON maintenance.holidays, maintenance.contract_assets TO communityos_app;
GRANT SELECT, INSERT ON maintenance.asset_readings, maintenance.asset_documents, maintenance.ticket_updates, maintenance.ticket_photos,
    maintenance.work_logs, maintenance.sla_events, maintenance.plan_runs, maintenance.stock_movements TO communityos_app;

DO $$
DECLARE t text;
BEGIN
    FOR t IN SELECT format('maintenance.%I', tablename) FROM pg_tables WHERE schemaname = 'maintenance'
        UNION ALL SELECT 'organization.departments'
    LOOP
        EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %s USING (platform.is_system_scope()
            OR tenant_id = platform.current_tenant_id())', t);
    END LOOP;
    FOREACH t IN ARRAY '{asset_readings,ticket_updates,work_logs,sla_events,stock_movements}'::text[]
    LOOP
        EXECUTE format('CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON maintenance.%I
            FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change()', t);
    END LOOP;
END
$$;

ALTER TABLE communications.notifications DROP CONSTRAINT notifications_topic_check;
ALTER TABLE communications.notifications ADD CONSTRAINT notifications_topic_check
    CHECK (topic IN ('notices', 'meetings', 'approvals', 'requests', 'gate', 'maintenance'));
ALTER TABLE communications.message_preferences ADD COLUMN maintenance_emails boolean NOT NULL DEFAULT true;

CREATE OR REPLACE FUNCTION communications.wants_email(person uuid, society uuid, about text, always boolean) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
    SELECT always OR COALESCE((
        SELECT CASE about WHEN 'notices' THEN p.notice_emails WHEN 'meetings' THEN p.meeting_emails
            WHEN 'approvals' THEN p.approval_emails WHEN 'gate' THEN p.gate_emails
            WHEN 'maintenance' THEN p.maintenance_emails ELSE true END
        FROM communications.message_preferences p WHERE p.user_id = person AND p.society_id = society), true)
$$;

INSERT INTO iam.permissions (code, is_read, inherits_to_club, description) VALUES
    ('society.department.view', true, false, 'See teams and who works in them'),
    ('society.department.manage', false, false, 'Add, rename and close teams'),
    ('society.approval.oversee', true, false, 'Be told when nobody decides a request'),
    ('maintenance.category.view', true, false, 'See the kinds of maintenance requests'),
    ('maintenance.settings.manage', false, false, 'Set the kinds of requests, working hours and deadlines'),
    ('maintenance.reading.record', false, false, 'Record what a meter shows'),
    ('maintenance.plan.manage', false, false, 'Plan regular maintenance'),
    ('maintenance.contract.manage', false, false, 'Manage service contracts and warranties'),
    ('maintenance.part.view', true, false, 'See spare parts'),
    ('maintenance.part.manage', false, false, 'Receive, count and correct spare parts');

-- A supervisor runs one team. The manager runs all of them, so that role no longer counts for one team only.
UPDATE iam.roles SET assignable_scopes = '{society}' WHERE code = 'maintenance_manager';
INSERT INTO iam.roles (code, name, assignable_scopes, requires_mfa, description) VALUES
    ('maintenance_supervisor', 'Maintenance supervisor', '{department}', false, 'Runs one maintenance team');

WITH wanted (role, access, code) AS (
    SELECT v.role, v.access, unnest(v.codes) FROM (VALUES
        ('resident', 'any', '{maintenance.category.view}'::text[]),
        ('resident', 'own', '{maintenance.ticket.close}'),
        ('technician', 'any', '{maintenance.category.view,maintenance.part.view}'),
        ('technician', 'assigned', '{maintenance.reading.record}'),
        ('maintenance_supervisor', 'any', '{society.notice.view,society.department.view,maintenance.category.view,maintenance.ticket.view,maintenance.ticket.create,maintenance.ticket.assign,maintenance.ticket.work,maintenance.ticket.close,maintenance.asset.view,maintenance.reading.record,maintenance.part.view}'),
        ('maintenance_manager', 'any', '{society.department.view,society.department.manage,maintenance.category.view,maintenance.settings.manage,maintenance.reading.record,maintenance.plan.manage,maintenance.contract.manage,maintenance.part.view,maintenance.part.manage}'),
        ('society_admin', 'any', '{society.department.view,society.department.manage,society.approval.oversee,maintenance.category.view,maintenance.settings.manage,maintenance.reading.record,maintenance.plan.manage,maintenance.contract.manage,maintenance.part.view,maintenance.part.manage}'),
        ('president', 'any', '{maintenance.category.view}'),
        ('secretary', 'any', '{maintenance.category.view}'),
        ('treasurer', 'any', '{maintenance.category.view}')
    ) AS v (role, access, codes)
)
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, w.access
FROM wanted w
LEFT JOIN iam.roles r ON r.code = w.role
LEFT JOIN iam.permissions p ON p.code = w.code;

-- Requests for a decision that are already open get their reminders too.
INSERT INTO integrations.outbox_events (tenant_id, aggregate_type, aggregate_id, event_type, payload, available_at)
SELECT a.tenant_id, 'approval', a.id, 'approval.waiting', jsonb_build_object('days', d.days, 'path',
        CASE a.subject_type WHEN 'resolution' THEN '/resolutions/' || a.subject_id
            WHEN 'move_request' THEN '/requests/' || a.subject_id
            ELSE '/units/' || (SELECT o.unit_id FROM property.ownerships o WHERE o.id = a.subject_id) END),
    a.requested_at + make_interval(days => d.days)
FROM organization.approval_requests a, (VALUES (2), (5)) AS d (days)
WHERE a.status = 'pending';
