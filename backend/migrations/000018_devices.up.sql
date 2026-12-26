-- Readers, barriers, attendance machines and other devices. See ADR-0028 and ADR-0029.

GRANT USAGE ON SCHEMA integrations TO communityos_app;

-- A device outside the browser. It signs whatever it sends with a key that it made itself, and it reaches
-- nothing but the gateway.
CREATE TABLE integrations.devices (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('code_reader', 'card_reader', 'barrier', 'attendance', 'plate_camera', 'camera', 'sensor')),
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    -- Which adapter understands it. "standard" is our own language, which a connector can speak for any make.
    make text NOT NULL DEFAULT 'standard',
    gate_id uuid,
    -- Where it is, when that is not a gate.
    place text,
    -- The way that people go when they use a reader. Null for what is not a reader.
    direction text CHECK (direction IN ('in', 'out', 'both')),
    -- The barrier that a reader opens. Without one, the guard opens.
    opens_id uuid,
    -- What someone types into the device to connect it, once and within an hour.
    pairing_hash bytea UNIQUE,
    pairing_until timestamptz,
    public_key bytea,
    paired_at timestamptz,
    last_seen_at timestamptz,
    -- Set while it does not answer, so that people are told once.
    silent_since timestamptz,
    fault text CHECK (fault IN ('jammed', 'power', 'opened', 'other')),
    fault_since timestamptz,
    -- A fault that comes and goes must not fill inboxes.
    fault_told_at timestamptz,
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    removed_at timestamptz,
    removed_by uuid REFERENCES identity.users(id),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    FOREIGN KEY (tenant_id, society_id, gate_id) REFERENCES security.gates (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, opens_id) REFERENCES integrations.devices (tenant_id, society_id, id),
    CHECK (kind NOT IN ('code_reader', 'card_reader', 'barrier', 'plate_camera') OR gate_id IS NOT NULL),
    CHECK ((kind IN ('code_reader', 'card_reader', 'plate_camera')) = (direction IS NOT NULL)),
    CHECK (opens_id IS NULL OR kind IN ('code_reader', 'card_reader')),
    CHECK ((pairing_hash IS NULL) = (pairing_until IS NULL)),
    CHECK (num_nulls(public_key, paired_at, last_seen_at) IN (0, 3)),
    CHECK ((fault IS NULL) = (fault_since IS NULL)),
    CHECK ((removed_at IS NULL) = (removed_by IS NULL)),
    -- Nothing that could connect it again is left.
    CHECK (removed_at IS NULL OR pairing_hash IS NULL)
);
CREATE UNIQUE INDEX devices_one_per_name ON integrations.devices (society_id, lower(name)) WHERE removed_at IS NULL;
CREATE INDEX devices_by_gate ON integrations.devices (gate_id) WHERE removed_at IS NULL;
CREATE INDEX devices_heard ON integrations.devices (last_seen_at) WHERE removed_at IS NULL AND silent_since IS NULL;

----------------------------------------------------------------------------------------------------------
-- Cards of residents

-- The number itself is not kept: a keyed hash finds it, and the last characters tell cards apart.
CREATE TABLE security.access_cards (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    household_since date NOT NULL,
    resident_id uuid NOT NULL,
    number_hash bytea NOT NULL,
    ending text NOT NULL CHECK (length(ending) BETWEEN 1 AND 4),
    issued_by uuid NOT NULL REFERENCES identity.users(id),
    issued_at timestamptz NOT NULL DEFAULT now(),
    -- For good. A card that is found again is given out anew.
    blocked_at timestamptz,
    blocked_by uuid REFERENCES identity.users(id),
    blocked_reason text CHECK (blocked_reason IN ('lost', 'stolen', 'returned', 'other')),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, resident_id) REFERENCES resident.residents (tenant_id, society_id, id),
    CHECK (num_nulls(blocked_at, blocked_by, blocked_reason) IN (0, 3))
);
CREATE UNIQUE INDEX access_cards_one_per_number ON security.access_cards (society_id, number_hash) WHERE blocked_at IS NULL;
CREATE INDEX access_cards_by_time ON security.access_cards (society_id, issued_at DESC);
CREATE INDEX access_cards_by_unit ON security.access_cards (unit_id);

-- A card opens while its person belongs to the household for which it was given out.
CREATE VIEW security.valid_cards WITH (security_invoker = true) AS
SELECT c.* FROM security.access_cards c
WHERE c.blocked_at IS NULL AND EXISTS (SELECT 1 FROM property.unit_hosts h
    WHERE h.unit_id = c.unit_id AND h.since = c.household_since AND h.resident_id = c.resident_id);

----------------------------------------------------------------------------------------------------------
-- What devices report and what they are told

-- Nobody can change or remove it. The device gives each event its number, so sending it twice adds nothing.
CREATE TABLE integrations.device_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    device_id uuid NOT NULL,
    event_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('code', 'card', 'plate', 'attendance', 'sensor', 'unreadable')),
    outcome text NOT NULL CHECK (outcome IN ('let_in', 'let_out', 'let_through', 'ask_guard', 'recorded', 'ignored', 'refused')),
    reason text,
    visit_id uuid,
    card_id uuid,
    vehicle_id uuid,
    pass_id uuid,
    employee_id uuid,
    -- What a sensor says, or the staff number that nobody has. Never a plate, a card or a code.
    note text CHECK (length(note) <= 100),
    happened_at timestamptz NOT NULL,
    received_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, society_id, id),
    UNIQUE (device_id, event_id),
    FOREIGN KEY (tenant_id, society_id, device_id) REFERENCES integrations.devices (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, visit_id) REFERENCES security.visits (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, card_id) REFERENCES security.access_cards (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, vehicle_id) REFERENCES resident.vehicles (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, pass_id) REFERENCES security.passes (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, employee_id) REFERENCES hr.employees (tenant_id, society_id, id)
);
CREATE INDEX device_events_by_device ON integrations.device_events (device_id, received_at DESC, id DESC);
CREATE INDEX device_events_by_society ON integrations.device_events (society_id, received_at DESC);
CREATE INDEX device_events_by_card ON integrations.device_events (card_id, received_at DESC) WHERE card_id IS NOT NULL;

-- Each opening, whether a person or a reader asked for it.
CREATE TABLE integrations.device_commands (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    device_id uuid NOT NULL,
    action text NOT NULL CHECK (action IN ('open')),
    requested_by uuid REFERENCES identity.users(id),
    event_id uuid UNIQUE,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    -- After that the device must not do it any more: nobody expects the barrier to move.
    expires_at timestamptz NOT NULL,
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, device_id) REFERENCES integrations.devices (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, event_id) REFERENCES integrations.device_events (tenant_id, society_id, id),
    CHECK (num_nonnulls(requested_by, event_id) = 1),
    CHECK (expires_at > created_at)
);
CREATE INDEX device_commands_by_device ON integrations.device_commands (device_id, created_at DESC, id DESC);

-- What came of it. The first answer counts.
CREATE TABLE integrations.device_command_results (
    command_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    outcome text NOT NULL CHECK (outcome IN ('done', 'failed')),
    reason text CHECK (reason IN ('jammed', 'power', 'blocked', 'too_late', 'other')),
    happened_at timestamptz NOT NULL,
    received_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY (tenant_id, society_id, command_id) REFERENCES integrations.device_commands (tenant_id, society_id, id),
    CHECK ((outcome = 'failed') = (reason IS NOT NULL))
);

-- Which camera saw something, and when. The pictures stay with the camera system.
CREATE TABLE security.incident_cameras (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    incident_id uuid NOT NULL,
    camera_id uuid NOT NULL,
    seen_at timestamptz NOT NULL,
    note text,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, society_id, incident_id) REFERENCES security.incidents (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, camera_id) REFERENCES integrations.devices (tenant_id, society_id, id)
);
CREATE INDEX incident_cameras_by_incident ON security.incident_cameras (incident_id, seen_at);

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['integrations.device_events', 'integrations.device_commands', 'integrations.device_command_results', 'security.incident_cameras']
    LOOP
        EXECUTE format('CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON %s FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change()', t);
    END LOOP;
    FOREACH t IN ARRAY ARRAY['integrations.devices', 'integrations.device_events', 'integrations.device_commands', 'integrations.device_command_results',
        'security.access_cards', 'security.incident_cameras']
    LOOP
        EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %s USING (platform.is_system_scope() OR tenant_id = platform.current_tenant_id())', t);
    END LOOP;
END
$$;
GRANT SELECT, INSERT, UPDATE ON integrations.devices, security.access_cards TO communityos_app;
GRANT SELECT, INSERT ON integrations.device_events, integrations.device_commands, integrations.device_command_results,
    security.incident_cameras TO communityos_app;
GRANT SELECT ON security.valid_cards TO communityos_app;

----------------------------------------------------------------------------------------------------------
-- Records that a device can make instead of a person

ALTER TABLE security.visits ALTER COLUMN created_by DROP NOT NULL, ADD COLUMN reader_id uuid,
    ADD FOREIGN KEY (tenant_id, society_id, reader_id) REFERENCES integrations.devices (tenant_id, society_id, id),
    ADD CONSTRAINT visits_made_by CHECK (num_nonnulls(created_by, reader_id) = 1);
ALTER TABLE security.gate_events ALTER COLUMN actor_id DROP NOT NULL, ADD COLUMN reader_id uuid,
    ADD FOREIGN KEY (tenant_id, society_id, reader_id) REFERENCES integrations.devices (tenant_id, society_id, id),
    ADD CONSTRAINT gate_events_made_by CHECK (num_nonnulls(actor_id, reader_id) = 1);
ALTER TABLE hr.attendance_events ADD FOREIGN KEY (tenant_id, society_id, device_id) REFERENCES integrations.devices (tenant_id, society_id, id);

----------------------------------------------------------------------------------------------------------
-- Who may do what

INSERT INTO iam.permissions (code, is_read, inherits_to_club, description) VALUES
    ('integrations.device.view', true, false, 'Open the list of devices such as readers and barriers'),
    ('integrations.device.oversee', true, false, 'See every device, and hear when one is silent and nobody else looks after it'),
    ('integrations.device.manage', false, false, 'Add and remove devices'),
    ('integrations.gate_device.watch', true, false, 'Look after the devices at the gates, and hear when one is silent'),
    ('integrations.attendance_device.watch', true, false, 'Look after attendance machines, and hear when one is silent'),
    ('security.barrier.open', false, false, 'Open a barrier'),
    ('security.card.view', true, false, 'See cards that open the gates'),
    ('security.card.block', false, false, 'Block a card that opens the gates'),
    ('security.card.manage', false, false, 'Give out cards that open the gates');

WITH wanted (role, access, codes) AS (VALUES
    ('society_admin', 'any', '{integrations.device.view,integrations.device.oversee,integrations.device.manage,security.card.view,security.card.block,security.card.manage}'::text[]),
    ('security_supervisor', 'any', '{integrations.device.view,integrations.gate_device.watch,security.barrier.open,security.card.view,security.card.block}'),
    ('gate_guard', 'any', '{security.barrier.open}'),
    ('hr_manager', 'any', '{integrations.device.view,integrations.attendance_device.watch}'),
    ('resident', 'own', '{security.card.view,security.card.block}')
)
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, w.access
FROM wanted w CROSS JOIN LATERAL unnest(w.codes) AS c (code)
LEFT JOIN iam.roles r ON r.code = w.role
LEFT JOIN iam.permissions p ON p.code = c.code;
