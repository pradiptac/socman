-- Who is linked to which unit today, with or without a login. "Today" is the date in the society.
CREATE VIEW property.current_links WITH (security_invoker = true) AS
WITH today AS (
    SELECT id AS society_id, (now() AT TIME ZONE timezone)::date AS day FROM platform.societies
)
SELECT r.user_id, o.tenant_id, o.society_id, o.unit_id, 'owner'::text AS relation, o.resident_id
FROM property.ownerships o
JOIN resident.residents r ON r.id = o.resident_id
JOIN today t ON t.society_id = o.society_id
WHERE o.verification_status = 'verified' AND o.valid_from <= t.day AND (o.valid_until IS NULL OR o.valid_until > t.day)
UNION
SELECT r.user_id, oc.tenant_id, oc.society_id, oc.unit_id, 'occupant', h.resident_id
FROM property.household_members h
JOIN property.occupancies oc ON oc.id = h.occupancy_id
JOIN resident.residents r ON r.id = h.resident_id
JOIN today t ON t.society_id = oc.society_id
WHERE h.valid_from <= t.day AND (h.valid_until IS NULL OR h.valid_until > t.day)
    AND oc.valid_from <= t.day AND (oc.valid_until IS NULL OR oc.valid_until > t.day);

CREATE OR REPLACE VIEW property.current_access WITH (security_invoker = true) AS
SELECT user_id, tenant_id, society_id, unit_id, relation FROM property.current_links WHERE user_id IS NOT NULL;

-- Whom to call when something happens to a resident.
CREATE TABLE resident.emergency_contacts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    resident_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    relationship text CHECK (length(btrim(relationship)) > 0),
    phone text NOT NULL CHECK (length(btrim(phone)) > 0),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, resident_id) REFERENCES resident.residents (tenant_id, society_id, id)
);
CREATE INDEX emergency_contacts_by_resident ON resident.emergency_contacts (resident_id);

-- What a resident agreed to show to the other residents. Without an open row they show nothing.
CREATE TABLE resident.consents (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    resident_id uuid NOT NULL,
    purpose text NOT NULL CHECK (purpose IN ('directory', 'directory_phone', 'directory_email')),
    granted_at timestamptz NOT NULL DEFAULT now(),
    withdrawn_at timestamptz,
    FOREIGN KEY (tenant_id, society_id, resident_id) REFERENCES resident.residents (tenant_id, society_id, id)
);
CREATE UNIQUE INDEX consents_one_open ON resident.consents (resident_id, purpose) WHERE withdrawn_at IS NULL;

-- That someone in the office saw an identity document. Neither its number nor a copy is kept.
CREATE TABLE resident.identity_checks (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    resident_id uuid NOT NULL,
    document_type text NOT NULL
        CHECK (document_type IN ('passport', 'driving_licence', 'national_identity', 'voter_card', 'other')),
    checked_by uuid NOT NULL REFERENCES identity.users(id),
    checked_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, society_id, resident_id) REFERENCES resident.residents (tenant_id, society_id, id)
);
CREATE INDEX identity_checks_by_resident ON resident.identity_checks (resident_id, checked_at DESC);
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE ON resident.identity_checks
    FOR EACH ROW EXECUTE FUNCTION platform.reject_change();

CREATE TABLE resident.vehicles (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    resident_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('car', 'motorcycle', 'bicycle', 'other')),
    -- Capital letters and digits only, so that one plate has one spelling.
    registration text CHECK (length(registration) BETWEEN 1 AND 20),
    description text,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    removed_at timestamptz,
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, resident_id) REFERENCES resident.residents (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    CHECK (registration IS NOT NULL OR kind IN ('bicycle', 'other'))
);
CREATE UNIQUE INDEX vehicles_one_per_plate ON resident.vehicles (society_id, registration) WHERE removed_at IS NULL;
CREATE INDEX vehicles_by_unit ON resident.vehicles (unit_id) WHERE removed_at IS NULL;

-- A vehicle counts while its person owns or lives in the unit. Nobody has to remove it when they leave.
CREATE VIEW resident.current_vehicles WITH (security_invoker = true) AS
SELECT v.* FROM resident.vehicles v
WHERE v.removed_at IS NULL AND EXISTS (
    SELECT 1 FROM property.current_links l WHERE l.resident_id = v.resident_id AND l.unit_id = v.unit_id);

-- What a resident asks the office to record about their household. Approving it makes the change.
CREATE TABLE property.move_requests (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    -- A whole household moves in or out, or one person joins or leaves it.
    kind text NOT NULL CHECK (kind IN ('move_in', 'move_out', 'join', 'leave')),
    planned_on date NOT NULL,
    occupancy_type text CHECK (occupancy_type IN ('owner_occupied', 'rented', 'commercial')),
    occupancy_id uuid,
    household_member_id uuid,
    note text,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'withdrawn')),
    requested_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, occupancy_id) REFERENCES property.occupancies (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, household_member_id)
        REFERENCES property.household_members (tenant_id, society_id, id),
    CHECK ((kind = 'move_in') = (occupancy_type IS NOT NULL)),
    CHECK ((kind = 'move_in') = (occupancy_id IS NULL)),
    CHECK ((kind = 'leave') = (household_member_id IS NOT NULL))
);
CREATE INDEX move_requests_by_time ON property.move_requests (society_id, created_at DESC);
CREATE UNIQUE INDEX move_requests_one_open ON property.move_requests
    (unit_id, kind, requested_by, COALESCE(household_member_id, unit_id)) WHERE status = 'pending' AND kind <> 'join';

CREATE TABLE property.move_request_people (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    move_request_id uuid NOT NULL,
    -- Set for someone who was on the register already: the person who asks, or a member who leaves.
    resident_id uuid,
    display_name text NOT NULL CHECK (length(btrim(display_name)) > 0),
    -- Contact details are cleared once the request is closed.
    email text,
    phone text,
    relationship text NOT NULL CHECK (relationship IN
        ('primary', 'spouse', 'child', 'parent', 'relative', 'flatmate', 'employee', 'other')),
    FOREIGN KEY (tenant_id, society_id, move_request_id)
        REFERENCES property.move_requests (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, resident_id) REFERENCES resident.residents (tenant_id, society_id, id)
);
CREATE INDEX move_request_people_by_request ON property.move_request_people (move_request_id);

CREATE SCHEMA communications;
GRANT USAGE ON SCHEMA communications TO communityos_app;

-- What someone is told in the app. An event tells each person once, however often it is handled.
CREATE TABLE communications.notifications (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    user_id uuid NOT NULL REFERENCES identity.users(id),
    event_id uuid NOT NULL,
    topic text NOT NULL CHECK (topic IN ('notices', 'meetings', 'approvals', 'requests')),
    title text NOT NULL CHECK (length(btrim(title)) > 0),
    -- Where the web client shows more, such as /notices/1.
    path text NOT NULL CHECK (path LIKE '/%'),
    subject_type text NOT NULL,
    subject_id uuid NOT NULL,
    -- Goes out by email whatever the person prefers.
    always_email boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    read_at timestamptz,
    UNIQUE (tenant_id, society_id, id),
    UNIQUE (event_id, user_id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);
CREATE INDEX notifications_by_person ON communications.notifications (society_id, user_id, created_at DESC);
CREATE INDEX notifications_by_subject ON communications.notifications (subject_type, subject_id);

-- One message in one channel. Its outbox event carries the attempts, the last error and whether it was given up.
CREATE TABLE communications.deliveries (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    notification_id uuid NOT NULL,
    channel text NOT NULL CHECK (channel IN ('email')),
    event_id uuid NOT NULL UNIQUE,
    -- Skipped when the person left, changed their mind, or the subject was withdrawn before it went out.
    status text NOT NULL DEFAULT 'waiting' CHECK (status IN ('waiting', 'sent', 'skipped')),
    created_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    UNIQUE (notification_id, channel),
    FOREIGN KEY (tenant_id, society_id, notification_id)
        REFERENCES communications.notifications (tenant_id, society_id, id),
    CHECK ((status = 'waiting') = (finished_at IS NULL))
);

-- Someone without a row gets every email.
CREATE TABLE communications.message_preferences (
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    user_id uuid NOT NULL REFERENCES identity.users(id),
    notice_emails boolean NOT NULL,
    meeting_emails boolean NOT NULL,
    approval_emails boolean NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (society_id, user_id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);

CREATE FUNCTION communications.wants_email(person uuid, society uuid, about text, always boolean) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
    SELECT always OR COALESCE((
        SELECT CASE about WHEN 'notices' THEN p.notice_emails WHEN 'meetings' THEN p.meeting_emails
            WHEN 'approvals' THEN p.approval_emails ELSE true END
        FROM communications.message_preferences p WHERE p.user_id = person AND p.society_id = society), true)
$$;

-- False once there is nothing left to tell: the notice was withdrawn, or the decision taken.
CREATE FUNCTION communications.still_matters(kind text, id uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
    SELECT CASE kind
        WHEN 'notice' THEN EXISTS (SELECT 1 FROM organization.notices n WHERE n.id = $2 AND n.status = 'published')
        WHEN 'approval' THEN EXISTS (SELECT 1 FROM organization.approval_requests a WHERE a.id = $2 AND a.status = 'pending')
        ELSE true END
$$;

GRANT SELECT, INSERT, UPDATE ON resident.consents, resident.vehicles, property.move_requests,
    property.move_request_people, communications.notifications, communications.deliveries,
    communications.message_preferences TO communityos_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON resident.emergency_contacts TO communityos_app;
GRANT SELECT, INSERT ON resident.identity_checks TO communityos_app;
GRANT SELECT ON property.current_links, resident.current_vehicles TO communityos_app;

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['resident.emergency_contacts', 'resident.consents', 'resident.identity_checks',
        'resident.vehicles', 'property.move_requests', 'property.move_request_people',
        'communications.notifications', 'communications.deliveries', 'communications.message_preferences']
    LOOP
        EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %s USING (platform.is_system_scope()
            OR tenant_id = platform.current_tenant_id())', t);
    END LOOP;
END
$$;

INSERT INTO iam.permissions (code, is_read, inherits_to_club, description) VALUES
    ('resident.self.view', true, false, 'See your own details as a resident'),
    ('resident.self.manage', false, false, 'Change your own phone number and what neighbours see'),
    ('resident.directory.view', true, false, 'See the neighbours who chose to be listed'),
    ('resident.emergency_contact.view', true, false, 'See whom to call in an emergency'),
    ('resident.emergency_contact.manage', false, false, 'Change whom to call in an emergency'),
    ('resident.identity.verify', false, false, 'Record that an identity document was seen'),
    ('resident.vehicle.view', true, false, 'See registered vehicles'),
    ('resident.vehicle.manage', false, false, 'Register and remove vehicles'),
    ('property.move_request.view', true, false, 'See requests to move in, move out or change a household'),
    ('property.move_request.create', false, false, 'Ask to move in, move out or change a household'),
    ('property.move_request.decide', false, false, 'Decide on requests about households');

WITH wanted (role, access, code) AS (
    SELECT v.role, v.access, unnest(v.codes) FROM (VALUES
        ('resident', 'own', '{resident.self.view,resident.self.manage,resident.emergency_contact.view,resident.emergency_contact.manage,resident.vehicle.view,resident.vehicle.manage,property.move_request.view,property.move_request.create}'::text[]),
        ('resident', 'any', '{resident.directory.view}'),
        ('society_admin', 'any', '{resident.emergency_contact.view,resident.emergency_contact.manage,resident.identity.verify,resident.vehicle.view,resident.vehicle.manage,property.move_request.view,property.move_request.decide}'),
        ('president', 'any', '{resident.emergency_contact.view,resident.vehicle.view}'),
        ('secretary', 'any', '{resident.emergency_contact.view,resident.vehicle.view}')
    ) AS v (role, access, codes)
)
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, w.access
FROM wanted w
LEFT JOIN iam.roles r ON r.code = w.role
LEFT JOIN iam.permissions p ON p.code = w.code;
