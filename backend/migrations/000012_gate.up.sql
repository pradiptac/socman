-- Gates, guards on shift, visitors, helpers, parcels and incidents. See ADR-0014 and ADR-0015.
CREATE SCHEMA security;
GRANT USAGE ON SCHEMA security TO communityos_app;

-- Who answers for a unit today: its household or, while it stands empty, its owners. "Since" tells one
-- household from the next, so that nobody reads or uses what the people before them left behind.
CREATE VIEW property.unit_hosts WITH (security_invoker = true) AS
WITH today AS (
    SELECT id AS society_id, (now() AT TIME ZONE timezone)::date AS day FROM platform.societies
), occupied AS (
    SELECT oc.* FROM property.occupancies oc JOIN today t ON t.society_id = oc.society_id
    WHERE oc.valid_from <= t.day AND (oc.valid_until IS NULL OR oc.valid_until > t.day)
)
SELECT oc.tenant_id, oc.society_id, oc.unit_id, h.resident_id, r.user_id, r.display_name, oc.valid_from AS since
FROM occupied oc
JOIN property.household_members h ON h.occupancy_id = oc.id
JOIN resident.residents r ON r.id = h.resident_id
JOIN today t ON t.society_id = oc.society_id
WHERE h.valid_from <= t.day AND (h.valid_until IS NULL OR h.valid_until > t.day)
UNION ALL
SELECT o.tenant_id, o.society_id, o.unit_id, o.resident_id, r.user_id, r.display_name,
    GREATEST(max(o.valid_from) OVER (PARTITION BY o.unit_id),
        (SELECT max(oc.valid_until) FROM property.occupancies oc WHERE oc.unit_id = o.unit_id AND oc.valid_until <= t.day))
FROM property.ownerships o
JOIN resident.residents r ON r.id = o.resident_id
JOIN today t ON t.society_id = o.society_id
WHERE o.verification_status = 'verified' AND o.valid_from <= t.day AND (o.valid_until IS NULL OR o.valid_until > t.day)
    AND NOT EXISTS (SELECT 1 FROM occupied oc WHERE oc.unit_id = o.unit_id);

CREATE TABLE security.gates (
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
CREATE UNIQUE INDEX gates_one_per_name ON security.gates (society_id, lower(name));

-- What a guard does at a gate counts only during a shift there.
CREATE TABLE security.shifts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    gate_id uuid NOT NULL,
    user_id uuid NOT NULL REFERENCES identity.users(id),
    started_at timestamptz NOT NULL DEFAULT now(),
    ended_at timestamptz,
    ended_by uuid REFERENCES identity.users(id),
    handover_note text,
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, gate_id) REFERENCES security.gates (tenant_id, society_id, id),
    CHECK ((ended_at IS NULL) = (ended_by IS NULL)),
    CHECK (handover_note IS NULL OR ended_at IS NOT NULL)
);
CREATE UNIQUE INDEX shifts_one_open ON security.shifts (society_id, user_id) WHERE ended_at IS NULL;
CREATE INDEX shifts_by_time ON security.shifts (society_id, started_at DESC);
CREATE INDEX shifts_by_gate ON security.shifts (gate_id, ended_at DESC);

-- A resident's permission for someone to come in, once or on certain days.
CREATE TABLE security.passes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    household_since date NOT NULL,
    visitor_name text NOT NULL CHECK (length(btrim(visitor_name)) > 0),
    purpose text NOT NULL CHECK (purpose IN ('guest', 'delivery', 'service', 'other')),
    party_size integer NOT NULL DEFAULT 1 CHECK (party_size BETWEEN 1 AND 50),
    registration text CHECK (length(registration) BETWEEN 1 AND 20),
    -- Encrypted, with a keyed hash to compare it with the blocklist.
    phone_sealed bytea,
    phone_hash bytea,
    single_use boolean NOT NULL,
    first_day date NOT NULL,
    last_day date NOT NULL,
    -- ISO days of the week, 1 for Monday. Null means every day.
    weekdays smallint[] CHECK (weekdays <@ '{1,2,3,4,5,6,7}'::smallint[] AND cardinality(weekdays) > 0),
    -- Minutes after midnight in the society. An end that is not after the start lies on the next day.
    from_minute smallint NOT NULL CHECK (from_minute BETWEEN 0 AND 1439),
    until_minute smallint NOT NULL CHECK (until_minute BETWEEN 1 AND 1440),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    revoked_at timestamptz,
    revoked_by uuid REFERENCES identity.users(id),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    CHECK (last_day >= first_day),
    CHECK ((phone_sealed IS NULL) = (phone_hash IS NULL)),
    CHECK ((revoked_at IS NULL) = (revoked_by IS NULL))
);
CREATE INDEX passes_by_day ON security.passes (society_id, last_day) WHERE revoked_at IS NULL;
CREATE INDEX passes_by_unit ON security.passes (unit_id, created_at DESC);

-- People who work in households and come regularly.
CREATE TABLE security.helpers (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    kind text NOT NULL CHECK (kind IN ('cleaner', 'cook', 'driver', 'childcare', 'nurse', 'gardener', 'other')),
    phone_sealed bytea,
    phone_hash bytea,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    -- While blocked they do not come in, whoever they work for.
    blocked_at timestamptz,
    blocked_reason text,
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    CHECK ((phone_sealed IS NULL) = (phone_hash IS NULL)),
    CHECK ((blocked_at IS NULL) = (blocked_reason IS NULL))
);

CREATE TABLE security.helper_engagements (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    helper_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    household_since date NOT NULL,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    ended_at timestamptz,
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, helper_id) REFERENCES security.helpers (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id)
);
CREATE UNIQUE INDEX helper_engagements_one_open ON security.helper_engagements (helper_id, unit_id, household_since)
    WHERE ended_at IS NULL;
CREATE INDEX helper_engagements_by_unit ON security.helper_engagements (unit_id);

-- An engagement ends by itself when the household moves out.
CREATE VIEW security.current_engagements WITH (security_invoker = true) AS
SELECT e.* FROM security.helper_engagements e
WHERE e.ended_at IS NULL AND EXISTS (
    SELECT 1 FROM property.unit_hosts h WHERE h.unit_id = e.unit_id AND h.since = e.household_since);

-- What someone shows at the gate: the token of a QR code, or six digits to say aloud. Only hashes are kept.
CREATE TABLE security.credentials (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    pass_id uuid,
    helper_id uuid,
    token_hash bytea NOT NULL UNIQUE,
    code_hash bytea NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    replaced_at timestamptz,
    FOREIGN KEY (tenant_id, society_id, pass_id) REFERENCES security.passes (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, helper_id) REFERENCES security.helpers (tenant_id, society_id, id),
    CHECK (num_nonnulls(pass_id, helper_id) = 1)
);
CREATE UNIQUE INDEX credentials_one_per_code ON security.credentials (society_id, code_hash) WHERE replaced_at IS NULL;
CREATE UNIQUE INDEX credentials_one_per_pass ON security.credentials (pass_id) WHERE replaced_at IS NULL;
CREATE UNIQUE INDEX credentials_one_per_helper ON security.credentials (helper_id) WHERE replaced_at IS NULL;

-- One arrival at a gate, until the person has left.
CREATE TABLE security.visits (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('pass', 'walk_in', 'helper', 'override')),
    pass_id uuid,
    helper_id uuid,
    -- Helpers work for several units, and an ambulance may not know its unit yet.
    unit_id uuid,
    household_since date,
    visitor_name text NOT NULL CHECK (length(btrim(visitor_name)) > 0),
    purpose text NOT NULL CHECK (purpose IN ('guest', 'delivery', 'service', 'helper', 'emergency', 'other')),
    party_size integer NOT NULL DEFAULT 1 CHECK (party_size BETWEEN 1 AND 50),
    registration text CHECK (length(registration) BETWEEN 1 AND 20),
    phone_sealed bytea,
    phone_hash bytea,
    status text NOT NULL CHECK (status IN ('waiting', 'approved', 'denied', 'turned_away', 'inside', 'left')),
    -- From then on the guard decides, because the household did not answer.
    answer_by timestamptz,
    answered_at timestamptz,
    answered_by uuid REFERENCES identity.users(id),
    entered_at timestamptz,
    entry_gate_id uuid,
    left_at timestamptz,
    exit_gate_id uuid,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, pass_id) REFERENCES security.passes (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, helper_id) REFERENCES security.helpers (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, entry_gate_id) REFERENCES security.gates (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, exit_gate_id) REFERENCES security.gates (tenant_id, society_id, id),
    CHECK ((kind = 'pass') = (pass_id IS NOT NULL)),
    CHECK ((kind = 'helper') = (helper_id IS NOT NULL)),
    CHECK (kind <> 'walk_in' OR unit_id IS NOT NULL AND answer_by IS NOT NULL),
    CHECK ((status IN ('inside', 'left')) = (entered_at IS NOT NULL)),
    CHECK ((status = 'left') = (left_at IS NOT NULL)),
    CHECK ((entered_at IS NULL) = (entry_gate_id IS NULL)),
    CHECK ((left_at IS NULL) = (exit_gate_id IS NULL)),
    CHECK ((answered_at IS NULL) = (answered_by IS NULL)),
    CHECK ((phone_sealed IS NULL) = (phone_hash IS NULL))
);
CREATE INDEX visits_by_time ON security.visits (society_id, created_at DESC);
CREATE INDEX visits_by_unit ON security.visits (unit_id, created_at DESC);
CREATE INDEX visits_by_pass ON security.visits (pass_id);
CREATE INDEX visits_by_helper ON security.visits (helper_id, created_at DESC);
CREATE INDEX visits_open ON security.visits (society_id, status) WHERE status IN ('waiting', 'approved', 'denied', 'inside');

-- A tablet or computer at a gate that may go on working without a connection. It signs what it sends with a
-- key that never leaves it.
CREATE TABLE security.devices (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    gate_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    public_key bytea NOT NULL,
    registered_by uuid NOT NULL REFERENCES identity.users(id),
    registered_at timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz,
    revoked_at timestamptz,
    revoked_by uuid REFERENCES identity.users(id),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, gate_id) REFERENCES security.gates (tenant_id, society_id, id),
    CHECK ((revoked_at IS NULL) = (revoked_by IS NULL))
);

-- What a device was given to work with offline: for one guard, one shift and a few hours.
CREATE TABLE security.offline_bundles (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    device_id uuid NOT NULL,
    shift_id uuid NOT NULL,
    first_issued_at timestamptz NOT NULL DEFAULT now(),
    issued_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    UNIQUE (device_id, shift_id),
    FOREIGN KEY (tenant_id, society_id, device_id) REFERENCES security.devices (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, shift_id) REFERENCES security.shifts (tenant_id, society_id, id)
);

-- Everything that happened at the gates. Nobody can change or remove it.
CREATE TABLE security.gate_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    -- Null for someone who was refused at once, before there was a visit.
    visit_id uuid,
    -- Null for what a household answers.
    gate_id uuid,
    kind text NOT NULL CHECK (kind IN ('asked', 'approved', 'denied', 'entered', 'left', 'turned_away', 'refused')),
    actor_id uuid NOT NULL REFERENCES identity.users(id),
    reason text,
    -- Why a supervisor has to look at it. Null when nobody has to.
    flag text CHECK (flag IN ('emergency', 'no_answer', 'offline_used', 'offline_revoked', 'offline_closed',
        'offline_blocked', 'offline_expired', 'offline_clock', 'offline_unknown')),
    occurred_at timestamptz NOT NULL DEFAULT now(),
    received_at timestamptz NOT NULL DEFAULT now(),
    -- Set for what a device recorded without a connection. The server had confirmed nothing then.
    device_id uuid,
    device_event_id uuid,
    device_time timestamptz,
    UNIQUE (tenant_id, society_id, id),
    UNIQUE (device_id, device_event_id),
    FOREIGN KEY (tenant_id, society_id, visit_id) REFERENCES security.visits (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, gate_id) REFERENCES security.gates (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, device_id) REFERENCES security.devices (tenant_id, society_id, id),
    CHECK (num_nulls(device_id, device_event_id, device_time) IN (0, 3)),
    CHECK (flag IS NULL OR flag NOT LIKE 'offline%' OR device_id IS NOT NULL),
    CHECK (flag IS DISTINCT FROM 'emergency' AND flag IS DISTINCT FROM 'no_answer' OR reason IS NOT NULL)
);
CREATE INDEX gate_events_by_time ON security.gate_events (society_id, occurred_at DESC);
CREATE INDEX gate_events_by_visit ON security.gate_events (visit_id);
CREATE INDEX gate_events_flagged ON security.gate_events (society_id, occurred_at DESC) WHERE flag IS NOT NULL;
CREATE INDEX gate_events_refused ON security.gate_events (actor_id, occurred_at DESC) WHERE kind = 'refused';
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON security.gate_events
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();

CREATE TABLE security.event_reviews (
    event_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    note text NOT NULL CHECK (length(btrim(note)) > 0),
    reviewed_by uuid NOT NULL REFERENCES identity.users(id),
    reviewed_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, society_id, event_id) REFERENCES security.gate_events (tenant_id, society_id, id)
);
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON security.event_reviews
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();

-- People and vehicles that are not let in.
CREATE TABLE security.blocklist (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    phone_sealed bytea,
    phone_hash bytea,
    registration text CHECK (length(registration) BETWEEN 1 AND 20),
    reason text NOT NULL CHECK (length(btrim(reason)) > 0),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    removed_at timestamptz,
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    CHECK ((phone_sealed IS NULL) = (phone_hash IS NULL)),
    CHECK (phone_hash IS NOT NULL OR registration IS NOT NULL)
);
CREATE INDEX blocklist_current ON security.blocklist (society_id) WHERE removed_at IS NULL;

-- Parcels that wait at a gate.
CREATE TABLE security.parcels (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    household_since date,
    gate_id uuid NOT NULL,
    carrier text NOT NULL CHECK (length(btrim(carrier)) > 0),
    description text,
    status text NOT NULL DEFAULT 'at_gate' CHECK (status IN ('at_gate', 'handed_over', 'returned')),
    received_by uuid NOT NULL REFERENCES identity.users(id),
    received_at timestamptz NOT NULL DEFAULT now(),
    closed_by uuid REFERENCES identity.users(id),
    closed_at timestamptz,
    -- Who took it, or why it went back.
    closing_note text,
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, gate_id) REFERENCES security.gates (tenant_id, society_id, id),
    CHECK ((status = 'at_gate') = (closed_at IS NULL)),
    CHECK (num_nulls(closed_by, closed_at, closing_note) IN (0, 3))
);
CREATE INDEX parcels_by_time ON security.parcels (society_id, received_at DESC);

CREATE TABLE security.incidents (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    gate_id uuid,
    category text NOT NULL CHECK (category IN ('intrusion', 'theft', 'damage', 'safety', 'dispute', 'other')),
    title text NOT NULL CHECK (length(btrim(title)) > 0),
    description text NOT NULL CHECK (length(btrim(description)) > 0),
    urgent boolean NOT NULL DEFAULT false,
    status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'closed')),
    reported_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    FOREIGN KEY (tenant_id, society_id, gate_id) REFERENCES security.gates (tenant_id, society_id, id)
);
CREATE INDEX incidents_by_time ON security.incidents (society_id, created_at DESC);

CREATE TABLE security.incident_updates (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    incident_id uuid NOT NULL,
    status text NOT NULL CHECK (status IN ('open', 'closed')),
    note text NOT NULL CHECK (length(btrim(note)) > 0),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, society_id, incident_id) REFERENCES security.incidents (tenant_id, society_id, id)
);
CREATE INDEX incident_updates_by_incident ON security.incident_updates (incident_id, created_at);
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON security.incident_updates
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();

GRANT SELECT ON property.unit_hosts, security.current_engagements TO communityos_app;
GRANT SELECT, INSERT, UPDATE ON security.gates, security.shifts, security.passes, security.helpers,
    security.helper_engagements, security.credentials, security.visits, security.devices, security.offline_bundles,
    security.blocklist, security.parcels, security.incidents TO communityos_app;
GRANT SELECT, INSERT ON security.gate_events, security.event_reviews, security.incident_updates TO communityos_app;

DO $$
DECLARE t text;
BEGIN
    FOR t IN SELECT format('security.%I', tablename) FROM pg_tables WHERE schemaname = 'security'
    LOOP
        EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %s USING (platform.is_system_scope()
            OR tenant_id = platform.current_tenant_id())', t);
    END LOOP;
END
$$;

-- That the gate may phone them. The guard's phone shows the number, so it is theirs to allow.
ALTER TABLE resident.consents DROP CONSTRAINT consents_purpose_check;
ALTER TABLE resident.consents ADD CONSTRAINT consents_purpose_check
    CHECK (purpose IN ('directory', 'directory_phone', 'directory_email', 'gate_calls'));

ALTER TABLE communications.notifications DROP CONSTRAINT notifications_topic_check;
ALTER TABLE communications.notifications ADD CONSTRAINT notifications_topic_check
    CHECK (topic IN ('notices', 'meetings', 'approvals', 'requests', 'gate'));
ALTER TABLE communications.message_preferences ADD COLUMN gate_emails boolean NOT NULL DEFAULT true;

CREATE OR REPLACE FUNCTION communications.wants_email(person uuid, society uuid, about text, always boolean) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
    SELECT always OR COALESCE((
        SELECT CASE about WHEN 'notices' THEN p.notice_emails WHEN 'meetings' THEN p.meeting_emails
            WHEN 'approvals' THEN p.approval_emails WHEN 'gate' THEN p.gate_emails ELSE true END
        FROM communications.message_preferences p WHERE p.user_id = person AND p.society_id = society), true)
$$;

CREATE OR REPLACE FUNCTION communications.still_matters(kind text, id uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
    SELECT CASE kind
        WHEN 'notice' THEN EXISTS (SELECT 1 FROM organization.notices n WHERE n.id = $2 AND n.status = 'published')
        WHEN 'approval' THEN EXISTS (SELECT 1 FROM organization.approval_requests a WHERE a.id = $2 AND a.status = 'pending')
        WHEN 'waiting_visit' THEN EXISTS (SELECT 1 FROM security.visits v WHERE v.id = $2 AND v.status = 'waiting'
            AND v.created_at > now() - interval '2 hours')
        ELSE true END
$$;

INSERT INTO iam.permissions (code, is_read, inherits_to_club, description) VALUES
    ('security.gate.view', true, false, 'See gates'),
    ('security.gate.manage', false, false, 'Add and close gates'),
    ('security.shift.view', true, false, 'See who worked at the gates'),
    ('security.shift.manage', false, false, 'End the shift of someone else'),
    ('security.device.manage', false, false, 'Let a device work at a gate without a connection'),
    ('security.blocklist.manage', false, false, 'Decide who is not let in'),
    ('security.override.review', false, false, 'Review exceptions at the gates'),
    ('security.parcel.view', true, false, 'See parcels at the gates'),
    ('security.parcel.record', false, false, 'Receive and hand over parcels'),
    ('visitor.contact.view', true, false, 'See the phone number of a visitor'),
    ('resident.helper.view', true, false, 'See household help'),
    ('resident.helper.manage', false, false, 'Register household help');

WITH wanted (role, access, code) AS (
    SELECT v.role, v.access, unnest(v.codes) FROM (VALUES
        ('resident', 'own', '{security.parcel.view,resident.helper.view,resident.helper.manage}'::text[]),
        ('gate_guard', 'any', '{security.gate.view,security.parcel.view,security.parcel.record}'),
        ('security_supervisor', 'any', '{security.gate.view,security.shift.view,security.shift.manage,security.device.manage,security.blocklist.manage,security.override.review,security.parcel.view,security.parcel.record,visitor.contact.view,resident.helper.view,resident.helper.manage}'),
        ('society_admin', 'any', '{security.gate.view,security.gate.manage,security.shift.view,security.shift.manage,security.device.manage,security.blocklist.manage,security.override.review,security.parcel.view,visitor.contact.view,resident.helper.view,resident.helper.manage}')
    ) AS v (role, access, codes)
)
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, w.access
FROM wanted w
LEFT JOIN iam.roles r ON r.code = w.role
LEFT JOIN iam.permissions p ON p.code = w.code;

-- Notices concern a society, and a guard's role only one gate, so it never let them read any.
DELETE FROM iam.role_permissions rp USING iam.roles r, iam.permissions p
WHERE r.id = rp.role_id AND p.id = rp.permission_id AND r.code = 'gate_guard' AND p.code = 'society.notice.view';
