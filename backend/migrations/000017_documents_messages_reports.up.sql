-- Documents, messages through more channels, and reports. See ADR-0025, ADR-0026 and ADR-0027.

CREATE SCHEMA reporting;
GRANT USAGE ON SCHEMA reporting TO communityos_app;

----------------------------------------------------------------------------------------------------------
-- Files

-- A file opens only once it was checked for viruses. Photos were drawn again when they arrived, so nothing
-- of what was sent is left in them.
ALTER TABLE documents.files ADD COLUMN scan text NOT NULL DEFAULT 'waiting' CHECK (scan IN ('waiting', 'clean', 'infected', 'not_needed')),
    ADD COLUMN scanned_at timestamptz,
    ADD CHECK ((scan IN ('clean', 'infected')) = (scanned_at IS NOT NULL));
UPDATE documents.files f SET scan = 'not_needed' WHERE EXISTS (SELECT 1 FROM maintenance.ticket_photos p WHERE p.file_id = f.id);
INSERT INTO integrations.outbox_events (tenant_id, aggregate_type, aggregate_id, event_type)
SELECT tenant_id, 'file', id, 'document.scan' FROM documents.files WHERE scan = 'waiting';
-- In the database, so that no module can add a file and forget to have it checked.
CREATE FUNCTION documents.queue_scan() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    INSERT INTO integrations.outbox_events (tenant_id, aggregate_type, aggregate_id, event_type)
    VALUES (NEW.tenant_id, 'file', NEW.id, 'document.scan');
    RETURN NULL;
END
$$;
CREATE TRIGGER queue_scan AFTER INSERT ON documents.files FOR EACH ROW WHEN (NEW.scan = 'waiting') EXECUTE FUNCTION documents.queue_scan();
GRANT UPDATE (scan, scanned_at) ON documents.files TO communityos_app;

----------------------------------------------------------------------------------------------------------
-- Documents that people share

CREATE TABLE documents.documents (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    title text NOT NULL CHECK (length(btrim(title)) > 0),
    category text NOT NULL CHECK (category IN ('rules', 'minutes', 'accounts', 'contracts', 'plans', 'forms', 'other')),
    description text,
    -- Who may see it, from many to few. Those who manage documents see all of them.
    audience text NOT NULL CHECK (audience IN ('everyone', 'owners', 'committee', 'office')),
    -- Each time someone opens it, the audit trail says who.
    sensitive boolean NOT NULL,
    status text NOT NULL DEFAULT 'current' CHECK (status IN ('current', 'withdrawn')),
    withdrawn_reason text,
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    CHECK ((status = 'withdrawn') = (withdrawn_reason IS NOT NULL))
);
CREATE INDEX documents_by_time ON documents.documents (society_id, updated_at DESC);

-- Every version is kept. The one with the highest number is the current one.
CREATE TABLE documents.document_versions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    document_id uuid NOT NULL,
    number integer NOT NULL CHECK (number > 0),
    file_id uuid NOT NULL UNIQUE,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (document_id, number),
    FOREIGN KEY (tenant_id, society_id, document_id) REFERENCES documents.documents (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, file_id) REFERENCES documents.files (tenant_id, society_id, id)
);
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON documents.document_versions
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();

-- Who opened a sensitive document is read back from the audit trail.
CREATE INDEX audit_events_document_opened ON audit.audit_events (resource_id, occurred_at DESC) WHERE action = 'documents.document.open';

-- How long records are kept. Nothing is deleted yet: the periods have to be confirmed first. See ADR-0025.
CREATE TABLE documents.retention_periods (
    society_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    visitor_months smallint NOT NULL CHECK (visitor_months BETWEEN 1 AND 240),
    incident_months smallint NOT NULL CHECK (incident_months BETWEEN 1 AND 240),
    maintenance_months smallint NOT NULL CHECK (maintenance_months BETWEEN 1 AND 240),
    account_months smallint NOT NULL CHECK (account_months BETWEEN 1 AND 240),
    updated_by uuid NOT NULL REFERENCES identity.users(id),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);

----------------------------------------------------------------------------------------------------------
-- Messages

-- An emergency also goes out by SMS or WhatsApp, to those who agreed to it.
ALTER TABLE organization.notices ADD COLUMN urgent boolean NOT NULL DEFAULT false;

ALTER TABLE communications.notifications ADD COLUMN urgent boolean NOT NULL DEFAULT false,
    -- What an email says besides the title, in the words of the society.
    ADD COLUMN body text;
ALTER TABLE communications.notifications DROP CONSTRAINT notifications_topic_check;
ALTER TABLE communications.notifications ADD CONSTRAINT notifications_topic_check
    CHECK (topic IN ('notices', 'meetings', 'approvals', 'requests', 'gate', 'maintenance', 'bills', 'clubs', 'purchasing', 'staff', 'reports'));

ALTER TABLE communications.deliveries DROP CONSTRAINT deliveries_channel_check, DROP CONSTRAINT deliveries_status_check;
ALTER TABLE communications.deliveries ADD CONSTRAINT deliveries_channel_check CHECK (channel IN ('email', 'push', 'sms', 'whatsapp')),
    -- Failed is for good, such as an address that does not exist. While a service only does not answer, the
    -- message waits and its event counts the attempts.
    ADD CONSTRAINT deliveries_status_check CHECK (status IN ('waiting', 'sent', 'skipped', 'failed')),
    ADD COLUMN reason text CHECK (reason IN ('refused', 'not_connected')),
    ADD CHECK ((status = 'failed') = (reason IS NOT NULL));
UPDATE integrations.outbox_events SET event_type = 'notification.delivery' WHERE event_type = 'notification.email';
CREATE INDEX deliveries_of_society ON communications.deliveries (society_id, created_at DESC, id DESC);
CREATE INDEX deliveries_failed ON communications.deliveries (society_id) WHERE status = 'failed';

ALTER TABLE communications.message_preferences ADD COLUMN push_urgent_only boolean NOT NULL DEFAULT false;

-- Phones and computers that show messages. They belong to a person and a sign-in rather than to a society,
-- and stop when the sign-in ends.
CREATE TABLE communications.push_devices (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES identity.users(id),
    session_id uuid NOT NULL REFERENCES identity.sessions(id),
    endpoint text NOT NULL UNIQUE CHECK (endpoint LIKE 'https://%' AND length(endpoint) <= 2000),
    p256dh text NOT NULL,
    auth text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX push_devices_by_user ON communications.push_devices (user_id);
-- When another person signs in with the same browser, it is theirs. The one before may belong to an account
-- that this transaction cannot see. Only the browser itself knows the endpoint.
CREATE FUNCTION communications.release_push_device(address text) RETURNS void
    LANGUAGE sql SECURITY DEFINER SET search_path = ''
    AS $$ DELETE FROM communications.push_devices d WHERE d.endpoint = address $$;
REVOKE EXECUTE ON FUNCTION communications.release_push_device FROM PUBLIC;
GRANT EXECUTE ON FUNCTION communications.release_push_device TO communityos_app;

-- The number to which someone agreed to get urgent messages from one society. Stopping empties it. The row
-- stays, so that codes cannot be asked for without an end.
CREATE TABLE communications.phones (
    society_id uuid NOT NULL,
    user_id uuid NOT NULL REFERENCES identity.users(id),
    tenant_id uuid NOT NULL,
    channel text NOT NULL CHECK (channel IN ('sms', 'whatsapp')),
    number_sealed bytea,
    ending text CHECK (length(ending) = 4),
    code_hash bytea,
    code_expires_at timestamptz,
    wrong_codes smallint NOT NULL DEFAULT 0,
    codes_on date NOT NULL DEFAULT CURRENT_DATE,
    codes_sent smallint NOT NULL DEFAULT 1,
    -- When they proved that the number is theirs, which is also when they agreed.
    agreed_at timestamptz,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (society_id, user_id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    CHECK (num_nulls(number_sealed, ending) <> 1),
    CHECK (agreed_at IS NULL OR number_sealed IS NOT NULL),
    CHECK ((code_hash IS NULL) = (code_expires_at IS NULL))
);

-- These cost money, so each society turns them on itself.
CREATE TABLE communications.channel_settings (
    society_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    sms boolean NOT NULL,
    whatsapp boolean NOT NULL,
    updated_by uuid NOT NULL REFERENCES identity.users(id),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);

-- The society's own words for some messages. Without a row the usual words apply.
CREATE TABLE communications.templates (
    society_id uuid NOT NULL,
    kind text NOT NULL,
    tenant_id uuid NOT NULL,
    title text NOT NULL CHECK (length(btrim(title)) > 0),
    body text,
    updated_by uuid NOT NULL REFERENCES identity.users(id),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (society_id, kind),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);

-- Whether a person gets a message through a channel. The worker asks when a message is new, and again
-- each time it sends.
CREATE FUNCTION communications.reaches(channel text, person uuid, society uuid, about text, always boolean, urgent boolean) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
    SELECT CASE channel
        WHEN 'email' THEN communications.wants_email(person, society, about, always)
        WHEN 'push' THEN (urgent OR NOT COALESCE((SELECT p.push_urgent_only FROM communications.message_preferences p
                WHERE p.user_id = person AND p.society_id = society), false))
            AND EXISTS (SELECT 1 FROM communications.push_devices d JOIN identity.sessions s ON s.id = d.session_id
                WHERE d.user_id = person AND s.revoked_at IS NULL AND s.expires_at > now())
        ELSE urgent
            AND EXISTS (SELECT 1 FROM communications.phones h
                WHERE h.user_id = person AND h.society_id = society AND h.channel = reaches.channel AND h.agreed_at IS NOT NULL)
            AND EXISTS (SELECT 1 FROM communications.channel_settings c
                WHERE c.society_id = society AND CASE reaches.channel WHEN 'sms' THEN c.sms ELSE c.whatsapp END) END
$$;

----------------------------------------------------------------------------------------------------------
-- Reports

-- A report as a file. It is kept for a few days, and only for the person who asked for it.
CREATE TABLE reporting.exports (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    report text NOT NULL,
    club_id uuid,
    from_day date NOT NULL,
    until_day date NOT NULL CHECK (until_day >= from_day),
    status text NOT NULL DEFAULT 'waiting' CHECK (status IN ('waiting', 'ready', 'refused', 'removed')),
    file_name text,
    storage_key text,
    line_count integer,
    requested_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    expires_at timestamptz,
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    FOREIGN KEY (tenant_id, society_id, club_id) REFERENCES club.clubs (tenant_id, society_id, id),
    CHECK ((status = 'ready') = (storage_key IS NOT NULL)),
    CHECK ((status = 'waiting') = (finished_at IS NULL)),
    CHECK (status <> 'ready' OR num_nulls(file_name, line_count, expires_at) = 0)
);
CREATE INDEX exports_by_person ON reporting.exports (society_id, requested_by, created_at DESC);
CREATE INDEX exports_to_remove ON reporting.exports (expires_at) WHERE status = 'ready';
CREATE INDEX outbox_events_of_exports ON integrations.outbox_events (aggregate_id) WHERE event_type = 'reporting.export';

-- Someone wants to hear each month that a report is there. They get a link, never the report.
CREATE TABLE reporting.subscriptions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    user_id uuid NOT NULL REFERENCES identity.users(id),
    report text NOT NULL,
    club_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    UNIQUE NULLS NOT DISTINCT (society_id, user_id, report, club_id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    FOREIGN KEY (tenant_id, society_id, club_id) REFERENCES club.clubs (tenant_id, society_id, id)
);

----------------------------------------------------------------------------------------------------------
-- Access

GRANT SELECT, INSERT, UPDATE ON documents.documents, documents.retention_periods, communications.phones,
    communications.channel_settings, reporting.exports TO communityos_app;
GRANT SELECT, INSERT ON documents.document_versions TO communityos_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON communications.push_devices, communications.templates TO communityos_app;
GRANT SELECT, INSERT, DELETE ON reporting.subscriptions TO communityos_app;

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['documents.documents', 'documents.document_versions', 'documents.retention_periods', 'communications.phones',
        'communications.channel_settings', 'communications.templates', 'reporting.exports', 'reporting.subscriptions']
    LOOP
        EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %s USING (platform.is_system_scope()
            OR tenant_id = platform.current_tenant_id())', t);
    END LOOP;
END
$$;

ALTER TABLE communications.push_devices ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_people ON communications.push_devices USING (platform.is_system_scope() OR EXISTS (
    SELECT 1 FROM iam.user_contexts c WHERE c.user_id = push_devices.user_id AND c.tenant_id = platform.current_tenant_id()));

INSERT INTO iam.permissions (code, is_read, inherits_to_club, description) VALUES
    ('documents.retention.manage', false, false, 'Set how long records are kept'),
    ('communications.message.manage', false, false, 'Change the wording of messages and send failed ones again'),
    ('communications.channel.manage', false, false, 'Turn SMS and WhatsApp on and off');

-- Documents have an audience now, so everyone in the society may look which of them are for them.
DELETE FROM iam.role_permissions rp USING iam.permissions p WHERE p.id = rp.permission_id AND p.code IN ('documents.document.view', 'documents.document.download');
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT rp.role_id, d.id, 'any' FROM iam.role_permissions rp JOIN iam.permissions n ON n.id = rp.permission_id AND n.code = 'society.notice.view',
    iam.permissions d WHERE d.code IN ('documents.document.view', 'documents.document.download');

WITH wanted (role, code) AS (VALUES
    ('society_admin', 'documents.retention.manage'), ('society_admin', 'communications.message.manage'),
    ('society_admin', 'communications.channel.manage'), ('secretary', 'communications.message.manage')
)
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, 'any'
FROM wanted w
LEFT JOIN iam.roles r ON r.code = w.role
LEFT JOIN iam.permissions p ON p.code = w.code;
