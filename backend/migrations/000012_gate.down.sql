DELETE FROM iam.role_permissions rp USING iam.permissions p WHERE p.id = rp.permission_id AND (p.code
    LIKE ANY ('{security.gate.%,security.shift.%,security.device.%,security.blocklist.%,security.override.%,
    security.parcel.%,visitor.contact.%,resident.helper.%}'));
DELETE FROM iam.authorization_policies d USING iam.permissions p WHERE p.id = d.permission_id AND p.code
    LIKE ANY ('{security.gate.%,security.shift.%,security.device.%,security.blocklist.%,security.override.%,
    security.parcel.%,visitor.contact.%,resident.helper.%}');
DELETE FROM iam.permissions WHERE code
    LIKE ANY ('{security.gate.%,security.shift.%,security.device.%,security.blocklist.%,security.override.%,
    security.parcel.%,visitor.contact.%,resident.helper.%}');
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, 'any' FROM iam.roles r, iam.permissions p
WHERE r.code = 'gate_guard' AND p.code = 'society.notice.view';

CREATE OR REPLACE FUNCTION communications.still_matters(kind text, id uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
    SELECT CASE kind
        WHEN 'notice' THEN EXISTS (SELECT 1 FROM organization.notices n WHERE n.id = $2 AND n.status = 'published')
        WHEN 'approval' THEN EXISTS (SELECT 1 FROM organization.approval_requests a WHERE a.id = $2 AND a.status = 'pending')
        ELSE true END
$$;

CREATE OR REPLACE FUNCTION communications.wants_email(person uuid, society uuid, about text, always boolean) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
    SELECT always OR COALESCE((
        SELECT CASE about WHEN 'notices' THEN p.notice_emails WHEN 'meetings' THEN p.meeting_emails
            WHEN 'approvals' THEN p.approval_emails ELSE true END
        FROM communications.message_preferences p WHERE p.user_id = person AND p.society_id = society), true)
$$;

ALTER TABLE communications.message_preferences DROP COLUMN gate_emails;
DELETE FROM communications.deliveries d USING communications.notifications n
WHERE n.id = d.notification_id AND n.topic = 'gate';
DELETE FROM communications.notifications WHERE topic = 'gate';
ALTER TABLE communications.notifications DROP CONSTRAINT notifications_topic_check;
ALTER TABLE communications.notifications ADD CONSTRAINT notifications_topic_check
    CHECK (topic IN ('notices', 'meetings', 'approvals', 'requests'));

DELETE FROM resident.consents WHERE purpose = 'gate_calls';
ALTER TABLE resident.consents DROP CONSTRAINT consents_purpose_check;
ALTER TABLE resident.consents ADD CONSTRAINT consents_purpose_check
    CHECK (purpose IN ('directory', 'directory_phone', 'directory_email'));

DROP SCHEMA security CASCADE;
DROP VIEW property.unit_hosts;
