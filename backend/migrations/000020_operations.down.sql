DELETE FROM iam.role_permissions WHERE permission_id IN (SELECT id FROM iam.permissions WHERE code LIKE 'platform.recovery.%');
DELETE FROM iam.authorization_policies WHERE permission_id IN (SELECT id FROM iam.permissions WHERE code LIKE 'platform.recovery.%');
DELETE FROM iam.permissions WHERE code LIKE 'platform.recovery.%';
DROP INDEX integrations.outbox_events_unfinished;
DROP INDEX audit.audit_events_by_time, audit.security_events_by_time;
DROP TABLE audit.copies, platform.account_recoveries;
