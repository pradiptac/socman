DELETE FROM integrations.outbox_events WHERE event_type IN ('document.scan', 'reporting.export', 'reporting.monthly', 'notification.phone_code');

DELETE FROM iam.role_permissions rp USING iam.permissions p WHERE p.id = rp.permission_id
    AND p.code IN ('documents.document.view', 'documents.document.download', 'documents.retention.manage', 'communications.message.manage', 'communications.channel.manage');
DELETE FROM iam.authorization_policies a USING iam.permissions p WHERE p.id = a.permission_id
    AND p.code IN ('documents.retention.manage', 'communications.message.manage', 'communications.channel.manage');
DELETE FROM iam.permissions WHERE code IN ('documents.retention.manage', 'communications.message.manage', 'communications.channel.manage');
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, CASE r.code WHEN 'resident' THEN 'own' ELSE 'any' END FROM iam.roles r, iam.permissions p
WHERE p.code IN ('documents.document.view', 'documents.document.download') AND r.code IN ('society_admin', 'president', 'secretary', 'treasurer', 'resident');

DROP SCHEMA reporting CASCADE;
DROP INDEX integrations.outbox_events_of_exports;

DROP FUNCTION communications.reaches, communications.release_push_device;
DROP TABLE communications.templates, communications.channel_settings, communications.phones, communications.push_devices;
ALTER TABLE communications.message_preferences DROP COLUMN push_urgent_only;
DELETE FROM integrations.outbox_events e USING communications.deliveries d JOIN communications.notifications n ON n.id = d.notification_id
WHERE e.id = d.event_id AND (d.channel <> 'email' OR d.status = 'failed' OR n.topic = 'reports');
DELETE FROM communications.deliveries d USING communications.notifications n
WHERE n.id = d.notification_id AND (d.channel <> 'email' OR d.status = 'failed' OR n.topic = 'reports');
UPDATE integrations.outbox_events SET event_type = 'notification.email' WHERE event_type = 'notification.delivery';
DROP INDEX communications.deliveries_of_society, communications.deliveries_failed;
ALTER TABLE communications.deliveries DROP COLUMN reason, DROP CONSTRAINT deliveries_channel_check, DROP CONSTRAINT deliveries_status_check;
ALTER TABLE communications.deliveries ADD CONSTRAINT deliveries_channel_check CHECK (channel IN ('email')),
    ADD CONSTRAINT deliveries_status_check CHECK (status IN ('waiting', 'sent', 'skipped'));
DELETE FROM communications.notifications WHERE topic = 'reports';
ALTER TABLE communications.notifications DROP COLUMN urgent, DROP COLUMN body;
ALTER TABLE communications.notifications DROP CONSTRAINT notifications_topic_check;
ALTER TABLE communications.notifications ADD CONSTRAINT notifications_topic_check
    CHECK (topic IN ('notices', 'meetings', 'approvals', 'requests', 'gate', 'maintenance', 'bills', 'clubs', 'purchasing', 'staff'));
ALTER TABLE organization.notices DROP COLUMN urgent;

DROP TABLE documents.retention_periods, documents.document_versions, documents.documents;
DROP INDEX audit.audit_events_document_opened;
DROP TRIGGER queue_scan ON documents.files;
DROP FUNCTION documents.queue_scan;
REVOKE UPDATE (scan, scanned_at) ON documents.files FROM communityos_app;
ALTER TABLE documents.files DROP COLUMN scan, DROP COLUMN scanned_at;
