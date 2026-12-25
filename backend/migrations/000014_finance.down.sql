DELETE FROM integrations.outbox_events WHERE event_type LIKE 'finance.%';
DELETE FROM organization.approval_requests WHERE subject_type IN ('billing_run', 'correction');

DELETE FROM iam.role_permissions rp USING iam.roles r, iam.permissions p
WHERE r.id = rp.role_id AND p.id = rp.permission_id AND r.code = 'president' AND p.code = 'finance.invoice.approve';
DELETE FROM iam.role_permissions rp USING iam.permissions p WHERE p.id = rp.permission_id AND p.code
    LIKE ANY ('{finance.book.%,finance.account.%,finance.expense.%,finance.bank.%,finance.correction.%}');
DELETE FROM iam.authorization_policies d USING iam.permissions p WHERE p.id = d.permission_id AND p.code
    LIKE ANY ('{finance.book.%,finance.account.%,finance.expense.%,finance.bank.%,finance.correction.%}');
DELETE FROM iam.permissions WHERE code
    LIKE ANY ('{finance.book.%,finance.account.%,finance.expense.%,finance.bank.%,finance.correction.%}');

CREATE OR REPLACE FUNCTION communications.wants_email(person uuid, society uuid, about text, always boolean) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
    SELECT always OR COALESCE((
        SELECT CASE about WHEN 'notices' THEN p.notice_emails WHEN 'meetings' THEN p.meeting_emails
            WHEN 'approvals' THEN p.approval_emails WHEN 'gate' THEN p.gate_emails
            WHEN 'maintenance' THEN p.maintenance_emails ELSE true END
        FROM communications.message_preferences p WHERE p.user_id = person AND p.society_id = society), true)
$$;
ALTER TABLE communications.message_preferences DROP COLUMN bill_emails;
DELETE FROM communications.deliveries d USING communications.notifications n
WHERE n.id = d.notification_id AND n.topic = 'bills';
DELETE FROM communications.notifications WHERE topic = 'bills';
ALTER TABLE communications.notifications DROP CONSTRAINT notifications_topic_check;
ALTER TABLE communications.notifications ADD CONSTRAINT notifications_topic_check
    CHECK (topic IN ('notices', 'meetings', 'approvals', 'requests', 'gate', 'maintenance'));

DROP SCHEMA finance CASCADE;
DROP VIEW property.unit_owners;
