DELETE FROM integrations.outbox_events WHERE event_type LIKE 'maintenance.%' OR event_type = 'approval.waiting';

DELETE FROM iam.role_assignments a USING iam.roles r WHERE r.id = a.role_id
    AND (r.code = 'maintenance_supervisor' OR a.scope_type = 'department');
DELETE FROM iam.role_permissions rp USING iam.roles r WHERE r.id = rp.role_id AND r.code = 'maintenance_supervisor';
DELETE FROM iam.roles WHERE code = 'maintenance_supervisor';
UPDATE iam.roles SET assignable_scopes = '{society,department}' WHERE code = 'maintenance_manager';
DELETE FROM iam.role_permissions rp USING iam.roles r, iam.permissions p
WHERE r.id = rp.role_id AND p.id = rp.permission_id AND r.code = 'resident' AND p.code = 'maintenance.ticket.close';
DELETE FROM iam.role_permissions rp USING iam.permissions p WHERE p.id = rp.permission_id AND p.code
    LIKE ANY ('{society.department.%,society.approval.%,maintenance.category.%,maintenance.settings.%,maintenance.reading.%,
    maintenance.plan.%,maintenance.contract.%,maintenance.part.%}');
DELETE FROM iam.authorization_policies d USING iam.permissions p WHERE p.id = d.permission_id AND p.code
    LIKE ANY ('{society.department.%,society.approval.%,maintenance.category.%,maintenance.settings.%,maintenance.reading.%,
    maintenance.plan.%,maintenance.contract.%,maintenance.part.%}');
DELETE FROM iam.permissions WHERE code
    LIKE ANY ('{society.department.%,society.approval.%,maintenance.category.%,maintenance.settings.%,maintenance.reading.%,
    maintenance.plan.%,maintenance.contract.%,maintenance.part.%}');

CREATE OR REPLACE FUNCTION communications.wants_email(person uuid, society uuid, about text, always boolean) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
    SELECT always OR COALESCE((
        SELECT CASE about WHEN 'notices' THEN p.notice_emails WHEN 'meetings' THEN p.meeting_emails
            WHEN 'approvals' THEN p.approval_emails WHEN 'gate' THEN p.gate_emails ELSE true END
        FROM communications.message_preferences p WHERE p.user_id = person AND p.society_id = society), true)
$$;
ALTER TABLE communications.message_preferences DROP COLUMN maintenance_emails;
DELETE FROM communications.deliveries d USING communications.notifications n
WHERE n.id = d.notification_id AND n.topic = 'maintenance';
DELETE FROM communications.notifications WHERE topic = 'maintenance';
ALTER TABLE communications.notifications DROP CONSTRAINT notifications_topic_check;
ALTER TABLE communications.notifications ADD CONSTRAINT notifications_topic_check
    CHECK (topic IN ('notices', 'meetings', 'approvals', 'requests', 'gate'));

DROP SCHEMA maintenance CASCADE;
DROP TABLE organization.departments;

DROP INDEX integrations.outbox_events_unpublished;
ALTER TABLE integrations.outbox_events DROP COLUMN available_at;
CREATE INDEX outbox_events_unpublished ON integrations.outbox_events (occurred_at) WHERE published_at IS NULL;
