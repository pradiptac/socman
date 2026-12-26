DELETE FROM iam.role_permissions rp USING iam.permissions p WHERE p.id = rp.permission_id
    AND p.code LIKE ANY ('{integrations.%,security.barrier.%,security.card.%}');
DELETE FROM iam.authorization_policies a USING iam.permissions p WHERE p.id = a.permission_id
    AND p.code LIKE ANY ('{integrations.%,security.barrier.%,security.card.%}');
DELETE FROM iam.permissions WHERE code LIKE ANY ('{integrations.%,security.barrier.%,security.card.%}');

DROP TABLE security.incident_cameras, integrations.device_command_results, integrations.device_commands, integrations.device_events;

-- Without the devices, nobody would be left as the one who made these records.
ALTER TABLE hr.attendance_events DISABLE TRIGGER USER;
ALTER TABLE hr.attendance_cancellations DISABLE TRIGGER USER;
DELETE FROM hr.attendance_cancellations x USING hr.attendance_events e WHERE e.id = x.event_id AND e.source = 'device';
DELETE FROM hr.attendance_events WHERE source = 'device';
ALTER TABLE hr.attendance_events ENABLE TRIGGER USER;
ALTER TABLE hr.attendance_cancellations ENABLE TRIGGER USER;
ALTER TABLE hr.attendance_events DROP CONSTRAINT attendance_events_tenant_id_society_id_device_id_fkey;

ALTER TABLE security.gate_events DISABLE TRIGGER USER;
ALTER TABLE security.event_reviews DISABLE TRIGGER USER;
DELETE FROM security.event_reviews r USING security.gate_events e LEFT JOIN security.visits v ON v.id = e.visit_id
WHERE e.id = r.event_id AND (e.reader_id IS NOT NULL OR v.reader_id IS NOT NULL);
DELETE FROM security.gate_events e WHERE e.reader_id IS NOT NULL
    OR EXISTS (SELECT 1 FROM security.visits v WHERE v.id = e.visit_id AND v.reader_id IS NOT NULL);
ALTER TABLE security.gate_events ENABLE TRIGGER USER;
ALTER TABLE security.event_reviews ENABLE TRIGGER USER;
DELETE FROM security.visits WHERE reader_id IS NOT NULL;
ALTER TABLE security.gate_events DROP COLUMN reader_id, ALTER COLUMN actor_id SET NOT NULL;
ALTER TABLE security.visits DROP COLUMN reader_id, ALTER COLUMN created_by SET NOT NULL;

DROP VIEW security.valid_cards;
DROP TABLE security.access_cards, integrations.devices;
