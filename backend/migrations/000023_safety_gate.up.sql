-- Alarms, children who leave alone, visitors who stay too long, visits to the society itself, desks at the
-- towers, patrols, things that leave, parking and codes for parcels. See ADR-0037 to ADR-0040.

----------------------------------------------------------------------------------------------------------
-- What each society decides for itself

CREATE TABLE security.settings (
    society_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    -- After so many hours a visitor who is still inside counts as staying too long. Null turns it off.
    long_stay_hours smallint CHECK (long_stay_hours BETWEEN 1 AND 72),
    updated_by uuid NOT NULL REFERENCES identity.users(id),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);

-- Whom people call when something happens. We call nobody for them.
CREATE TABLE security.emergency_numbers (
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    position smallint NOT NULL CHECK (position BETWEEN 1 AND 10),
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    phone text NOT NULL CHECK (length(btrim(phone)) > 0),
    PRIMARY KEY (society_id, position),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);

----------------------------------------------------------------------------------------------------------
-- Alarms

-- That this person gets an SMS when the resident raises an alarm. The resident asked them before.
ALTER TABLE resident.emergency_contacts ADD COLUMN tell_by_sms boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT emergency_contacts_full_number CHECK (NOT tell_by_sms OR phone ~ '^\+[1-9][0-9]{7,14}$'),
    ADD CONSTRAINT emergency_contacts_in_society UNIQUE (tenant_id, society_id, id);

CREATE TABLE security.emergencies (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('medical', 'fire', 'lift', 'threat', 'other')),
    -- Where help has to go: a unit, or a place in words.
    unit_id uuid,
    household_since date,
    place text CHECK (length(btrim(place)) > 0),
    raised_by uuid NOT NULL REFERENCES identity.users(id),
    raised_at timestamptz NOT NULL DEFAULT now(),
    -- The first who said that they are on their way.
    coming_by uuid REFERENCES identity.users(id),
    coming_at timestamptz,
    closed_by uuid REFERENCES identity.users(id),
    closed_at timestamptz,
    closing_note text CHECK (length(btrim(closing_note)) > 0),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    CHECK (unit_id IS NOT NULL OR place IS NOT NULL),
    CHECK (num_nulls(coming_by, coming_at) IN (0, 2)),
    CHECK (num_nulls(closed_by, closed_at, closing_note) IN (0, 3))
);
-- Whoever presses twice in a panic gets the alarm that is already there.
CREATE UNIQUE INDEX emergencies_one_open ON security.emergencies (society_id, raised_by) WHERE closed_at IS NULL;
CREATE INDEX emergencies_by_time ON security.emergencies (society_id, raised_at DESC, id DESC);

CREATE TABLE security.emergency_updates (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    emergency_id uuid NOT NULL,
    -- mistake is what whoever raised it says. The alarm stays open until somebody has looked.
    kind text NOT NULL CHECK (kind IN ('raised', 'coming', 'note', 'mistake', 'closed')),
    note text CHECK (length(btrim(note)) > 0),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, society_id, emergency_id) REFERENCES security.emergencies (tenant_id, society_id, id),
    CHECK (kind NOT IN ('note', 'closed') OR note IS NOT NULL)
);
CREATE INDEX emergency_updates_by_emergency ON security.emergency_updates (emergency_id, created_at);
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON security.emergency_updates
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();

-- What became of the SMS to each emergency contact. The number stays with the contact.
CREATE TABLE security.emergency_messages (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    emergency_id uuid NOT NULL,
    contact_id uuid,
    name text NOT NULL,
    status text NOT NULL DEFAULT 'waiting' CHECK (status IN ('waiting', 'sent', 'failed')),
    created_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    UNIQUE (emergency_id, contact_id),
    FOREIGN KEY (tenant_id, society_id, emergency_id) REFERENCES security.emergencies (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, contact_id) REFERENCES resident.emergency_contacts (tenant_id, society_id, id)
        ON DELETE SET NULL (contact_id),
    CHECK ((status = 'waiting') = (finished_at IS NULL))
);

----------------------------------------------------------------------------------------------------------
-- Children who leave alone

-- A parent wants to hear when this child leaves alone. No age, no picture, no phone: the name is what the guard
-- asks for.
CREATE TABLE security.child_alerts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    household_since date NOT NULL,
    child_name text NOT NULL CHECK (length(btrim(child_name)) > 0),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    ended_at timestamptz,
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id)
);
CREATE UNIQUE INDEX child_alerts_one_per_name ON security.child_alerts (unit_id, household_since, lower(child_name)) WHERE ended_at IS NULL;

CREATE TABLE security.child_exits (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    child_alert_id uuid NOT NULL,
    gate_id uuid NOT NULL,
    recorded_by uuid NOT NULL REFERENCES identity.users(id),
    left_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, society_id, child_alert_id) REFERENCES security.child_alerts (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, gate_id) REFERENCES security.gates (tenant_id, society_id, id)
);
CREATE INDEX child_exits_by_alert ON security.child_exits (child_alert_id, left_at DESC);
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON security.child_exits
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();

----------------------------------------------------------------------------------------------------------
-- Parking

CREATE TABLE property.parking_places (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    label text NOT NULL CHECK (length(btrim(label)) > 0),
    -- For visitors, or for a unit. One for a unit can be free for now.
    for_visitors boolean NOT NULL DEFAULT false,
    unit_id uuid,
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'closed')),
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    CHECK (NOT for_visitors OR unit_id IS NULL)
);
CREATE UNIQUE INDEX parking_places_one_per_label ON property.parking_places (society_id, lower(label));
CREATE INDEX parking_places_by_unit ON property.parking_places (unit_id) WHERE unit_id IS NOT NULL;

----------------------------------------------------------------------------------------------------------
-- Visits: to the society itself, overnight, too long, at a tower, and with a place to park

-- A desk at the door of a building checks people who came through a gate already.
ALTER TABLE security.gates ADD COLUMN building_id uuid,
    ADD CONSTRAINT gates_building FOREIGN KEY (tenant_id, society_id, building_id) REFERENCES property.buildings (tenant_id, society_id, id);

ALTER TABLE security.passes ADD COLUMN overnight boolean NOT NULL DEFAULT false;

ALTER TABLE security.visits
    ADD COLUMN overnight boolean NOT NULL DEFAULT false,
    ADD COLUMN long_stay_told_at timestamptz,
    ADD COLUMN parking_place_id uuid,
    ADD CONSTRAINT visits_parking FOREIGN KEY (tenant_id, society_id, parking_place_id) REFERENCES property.parking_places (tenant_id, society_id, id),
    DROP CONSTRAINT visits_kind_check,
    ADD CONSTRAINT visits_kind_check CHECK (kind IN ('pass', 'walk_in', 'helper', 'override', 'society')),
    DROP CONSTRAINT visits_purpose_check,
    ADD CONSTRAINT visits_purpose_check CHECK (purpose IN ('guest', 'delivery', 'service', 'helper', 'emergency', 'other', 'water', 'waste', 'school_bus', 'office')),
    -- Those who come to the society itself visit nobody's home.
    ADD CONSTRAINT visits_to_society CHECK (kind <> 'society' OR unit_id IS NULL);
CREATE UNIQUE INDEX visits_one_per_place ON security.visits (parking_place_id) WHERE status = 'inside' AND parking_place_id IS NOT NULL;
CREATE INDEX visits_inside_unnoticed ON security.visits (entered_at)
    WHERE status = 'inside' AND NOT overnight AND long_stay_told_at IS NULL AND kind <> 'helper';

ALTER TABLE security.gate_events
    DROP CONSTRAINT gate_events_kind_check,
    ADD CONSTRAINT gate_events_kind_check CHECK (kind IN ('asked', 'approved', 'denied', 'entered', 'left', 'turned_away', 'refused', 'checked'));

----------------------------------------------------------------------------------------------------------
-- A code for a parcel

-- Whoever makes one decides that the parcel is only given to someone who knows it.
ALTER TABLE security.parcels ADD COLUMN code_hash bytea,
    ADD COLUMN wrong_codes smallint NOT NULL DEFAULT 0;

----------------------------------------------------------------------------------------------------------
-- Things that leave

CREATE TABLE security.material_passes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    -- Null for things of the society.
    unit_id uuid,
    household_since date,
    items text NOT NULL CHECK (length(btrim(items)) > 0),
    -- Who carries them out, with which vehicle.
    carrier_name text NOT NULL CHECK (length(btrim(carrier_name)) > 0),
    registration text CHECK (length(registration) BETWEEN 1 AND 20),
    leaves_on date NOT NULL,
    -- For things that are lent or go to be repaired.
    back_by date,
    status text NOT NULL CHECK (status IN ('waiting', 'approved', 'denied', 'cancelled', 'left', 'back')),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    -- The gate at which a guard asked, if nobody had made a pass.
    asked_gate_id uuid,
    decided_by uuid REFERENCES identity.users(id),
    decided_at timestamptz,
    exit_gate_id uuid,
    left_by uuid REFERENCES identity.users(id),
    left_at timestamptz,
    return_gate_id uuid,
    back_noted_by uuid REFERENCES identity.users(id),
    back_at timestamptz,
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, asked_gate_id) REFERENCES security.gates (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, exit_gate_id) REFERENCES security.gates (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, return_gate_id) REFERENCES security.gates (tenant_id, society_id, id),
    CHECK (back_by >= leaves_on),
    CHECK (num_nulls(decided_by, decided_at) IN (0, 2)),
    CHECK (num_nulls(exit_gate_id, left_by, left_at) IN (0, 3)),
    CHECK (num_nulls(return_gate_id, back_noted_by, back_at) IN (0, 3)),
    CHECK (status NOT IN ('approved', 'denied', 'left', 'back') OR decided_at IS NOT NULL),
    CHECK ((status IN ('left', 'back')) = (left_at IS NOT NULL)),
    CHECK ((status = 'back') = (back_at IS NOT NULL))
);
CREATE INDEX material_passes_by_time ON security.material_passes (society_id, created_at DESC, id DESC);
CREATE INDEX material_passes_open ON security.material_passes (society_id) WHERE status IN ('waiting', 'approved', 'left');

----------------------------------------------------------------------------------------------------------
-- Patrols

CREATE TABLE security.patrol_routes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    -- When a round is due, in minutes after midnight. Without any, nobody is told of a missing round.
    due_minutes smallint[] NOT NULL DEFAULT '{}' CHECK (cardinality(due_minutes) <= 24 AND 0 <= ALL (due_minutes) AND 1440 > ALL (due_minutes)),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'closed')),
    version integer NOT NULL DEFAULT 1,
    -- Rounds that were due before are not counted as missing.
    due_from timestamptz NOT NULL DEFAULT now(),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);
CREATE UNIQUE INDEX patrol_routes_one_per_name ON security.patrol_routes (society_id, lower(name));

-- A place on the route with a printed QR code. Only the hash of the code is kept.
CREATE TABLE security.patrol_points (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    route_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    position smallint NOT NULL,
    token_hash bytea NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now(),
    removed_at timestamptz,
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, route_id) REFERENCES security.patrol_routes (tenant_id, society_id, id)
);
CREATE INDEX patrol_points_by_route ON security.patrol_points (route_id, position) WHERE removed_at IS NULL;

CREATE TABLE security.patrol_rounds (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    route_id uuid NOT NULL,
    gate_id uuid NOT NULL,
    guard_id uuid NOT NULL REFERENCES identity.users(id),
    started_at timestamptz NOT NULL DEFAULT now(),
    ended_at timestamptz,
    note text CHECK (length(btrim(note)) > 0),
    -- Points of the route at the end, so that a later change of the route changes no old round.
    points smallint,
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, route_id) REFERENCES security.patrol_routes (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, gate_id) REFERENCES security.gates (tenant_id, society_id, id),
    CHECK ((ended_at IS NULL) = (points IS NULL))
);
CREATE UNIQUE INDEX patrol_rounds_one_open ON security.patrol_rounds (society_id, guard_id) WHERE ended_at IS NULL;
CREATE INDEX patrol_rounds_by_time ON security.patrol_rounds (society_id, started_at DESC, id DESC);
CREATE INDEX patrol_rounds_by_route ON security.patrol_rounds (route_id, started_at DESC);

CREATE TABLE security.patrol_scans (
    round_id uuid NOT NULL,
    point_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    scanned_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (round_id, point_id),
    FOREIGN KEY (tenant_id, society_id, round_id) REFERENCES security.patrol_rounds (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, point_id) REFERENCES security.patrol_points (tenant_id, society_id, id)
);
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON security.patrol_scans
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();

-- Rounds that were due and that nobody began.
CREATE TABLE security.patrol_misses (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    route_id uuid NOT NULL,
    due_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (route_id, due_at),
    FOREIGN KEY (tenant_id, society_id, route_id) REFERENCES security.patrol_routes (tenant_id, society_id, id)
);
CREATE INDEX patrol_misses_by_time ON security.patrol_misses (society_id, due_at DESC);
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON security.patrol_misses
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();

----------------------------------------------------------------------------------------------------------
-- Who may use them

GRANT SELECT, INSERT, UPDATE ON security.settings, security.emergencies, security.emergency_messages, security.child_alerts,
    security.material_passes, security.patrol_routes, security.patrol_points, security.patrol_rounds, property.parking_places TO communityos_app;
GRANT SELECT, INSERT, DELETE ON security.emergency_numbers TO communityos_app;
GRANT SELECT, INSERT ON security.emergency_updates, security.child_exits, security.patrol_scans, security.patrol_misses TO communityos_app;

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['security.settings', 'security.emergency_numbers', 'security.emergencies', 'security.emergency_updates',
        'security.emergency_messages', 'security.child_alerts', 'security.child_exits', 'security.material_passes', 'security.patrol_routes',
        'security.patrol_points', 'security.patrol_rounds', 'security.patrol_scans', 'security.patrol_misses', 'property.parking_places']
    LOOP
        EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %s USING ((SELECT platform.is_system_scope())
            OR tenant_id = (SELECT platform.current_tenant_id()))', t);
    END LOOP;
END
$$;

-- An alarm that is over, or an answer that was given, need not reach anybody any more.
CREATE OR REPLACE FUNCTION communications.still_matters(kind text, id uuid) RETURNS boolean
    LANGUAGE plpgsql STABLE SET plan_cache_mode = force_generic_plan
    AS $$
#variable_conflict use_column
BEGIN
    RETURN CASE kind
        WHEN 'notice' THEN EXISTS (SELECT 1 FROM organization.notices n WHERE n.id = $2 AND n.status = 'published')
        WHEN 'approval' THEN EXISTS (SELECT 1 FROM organization.approval_requests a WHERE a.id = $2 AND a.status = 'pending')
        WHEN 'waiting_visit' THEN EXISTS (SELECT 1 FROM security.visits v WHERE v.id = $2 AND v.status = 'waiting'
            AND v.created_at > now() - interval '2 hours')
        WHEN 'emergency' THEN EXISTS (SELECT 1 FROM security.emergencies e WHERE e.id = $2 AND e.closed_at IS NULL)
        WHEN 'waiting_material' THEN EXISTS (SELECT 1 FROM security.material_passes m WHERE m.id = $2 AND m.status = 'waiting')
        ELSE true END;
END
$$;

INSERT INTO iam.permissions (code, is_read, inherits_to_club, module, when_suspended, description) VALUES
    ('security.emergency.view', true, false, 'gate', false, 'See alarms'),
    ('security.emergency.raise', false, false, 'gate', true, 'Raise an alarm'),
    ('security.emergency.answer', false, false, 'gate', true, 'Go to an alarm and end it'),
    ('security.settings.view', true, false, 'gate', false, 'See the emergency numbers and rules of the gate'),
    ('security.settings.manage', false, false, 'gate', true, 'Set the emergency numbers and rules of the gate'),
    ('security.parcel.claim', false, false, 'gate', true, 'Make a code for a parcel of the household'),
    ('security.child_alert.manage', false, false, 'gate', true, 'Hear when a child of the household leaves alone'),
    ('security.material.view', true, false, 'gate', false, 'See passes for things that leave'),
    ('security.material.approve', false, false, 'gate', true, 'Allow things to leave'),
    ('security.material.record', false, false, 'gate', true, 'Record at the gate that things leave or come back'),
    ('security.patrol.walk', false, false, 'gate', true, 'Walk patrols'),
    ('security.patrol.view', true, false, 'gate', false, 'See patrols'),
    ('security.patrol.manage', false, false, 'gate', true, 'Set up patrols'),
    ('property.parking.view', true, false, 'core', false, 'See parking places'),
    ('property.parking.manage', false, false, 'core', false, 'Set up parking places and give them to units');

WITH wanted (role, access, code) AS (
    SELECT v.role, v.access, unnest(v.codes) FROM (VALUES
        ('resident', 'own', '{security.emergency.view,security.emergency.raise,security.parcel.claim,security.child_alert.manage,security.material.view,security.material.approve,property.parking.view}'::text[]),
        ('resident', 'any', '{security.settings.view}'),
        ('gate_guard', 'any', '{security.emergency.view,security.emergency.raise,security.emergency.answer,security.settings.view,security.material.view,security.material.record,security.patrol.walk,property.parking.view}'),
        ('security_supervisor', 'any', '{security.emergency.view,security.emergency.raise,security.emergency.answer,security.settings.view,security.settings.manage,security.material.view,security.material.record,security.patrol.walk,security.patrol.view,security.patrol.manage,property.parking.view}'),
        ('society_admin', 'any', '{security.emergency.view,security.emergency.raise,security.settings.view,security.settings.manage,security.material.view,security.material.approve,security.patrol.view,security.patrol.manage,property.parking.view,property.parking.manage}'),
        ('maintenance_manager', 'any', '{security.emergency.view,security.emergency.raise,security.settings.view,security.material.view,security.material.approve,property.parking.view,property.parking.manage}')
    ) AS v (role, access, codes)
)
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, w.access
FROM wanted w
LEFT JOIN iam.roles r ON r.code = w.role
LEFT JOIN iam.permissions p ON p.code = w.code;
