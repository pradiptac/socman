DELETE FROM integrations.outbox_events WHERE event_type LIKE 'club.%';
DELETE FROM organization.approval_requests WHERE club_id IS NOT NULL;
ALTER TABLE organization.approval_requests DROP COLUMN club_id;

DELETE FROM iam.role_assignments a USING iam.roles r WHERE r.id = a.role_id AND r.code IN ('club_receptionist', 'club_restaurant');
DELETE FROM iam.role_permissions rp USING iam.roles r WHERE r.id = rp.role_id AND r.code IN ('club_receptionist', 'club_restaurant');
DELETE FROM iam.roles WHERE code IN ('club_receptionist', 'club_restaurant');
UPDATE iam.roles SET requires_mfa = false WHERE code = 'club_manager';
DELETE FROM iam.role_permissions rp USING iam.permissions p WHERE p.id = rp.permission_id AND p.code
    LIKE ANY ('{club.club.%,club.settings.%,club.membership.apply,club.bill.%,club.payment.%,club.order.%}');
DELETE FROM iam.authorization_policies d USING iam.permissions p WHERE p.id = d.permission_id AND p.code
    LIKE ANY ('{club.club.%,club.settings.%,club.membership.apply,club.bill.%,club.payment.%,club.order.%}');
DELETE FROM iam.permissions WHERE code
    LIKE ANY ('{club.club.%,club.settings.%,club.membership.apply,club.bill.%,club.payment.%,club.order.%}');
UPDATE iam.permissions SET inherits_to_club = false WHERE code IN ('club.membership.check', 'club.booking.create');

CREATE OR REPLACE FUNCTION communications.wants_email(person uuid, society uuid, about text, always boolean) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
    SELECT always OR COALESCE((
        SELECT CASE about WHEN 'notices' THEN p.notice_emails WHEN 'meetings' THEN p.meeting_emails
            WHEN 'approvals' THEN p.approval_emails WHEN 'gate' THEN p.gate_emails
            WHEN 'maintenance' THEN p.maintenance_emails WHEN 'bills' THEN p.bill_emails ELSE true END
        FROM communications.message_preferences p WHERE p.user_id = person AND p.society_id = society), true)
$$;
ALTER TABLE communications.message_preferences DROP COLUMN club_emails;
DELETE FROM communications.deliveries d USING communications.notifications n
WHERE n.id = d.notification_id AND n.topic = 'clubs';
DELETE FROM communications.notifications WHERE topic = 'clubs';
ALTER TABLE communications.notifications DROP CONSTRAINT notifications_topic_check;
ALTER TABLE communications.notifications ADD CONSTRAINT notifications_topic_check
    CHECK (topic IN ('notices', 'meetings', 'approvals', 'requests', 'gate', 'maintenance', 'bills'));

ALTER TABLE finance.books DROP CONSTRAINT books_club_fkey;
DROP SCHEMA club CASCADE;
DO $$
BEGIN
    -- Posted entries cannot be deleted, so the books of a club have to be moved out by hand before this.
    IF EXISTS (SELECT 1 FROM finance.books WHERE club_id IS NOT NULL) THEN
        RAISE EXCEPTION 'a club still has books';
    END IF;
END
$$;
ALTER TABLE finance.books DROP CONSTRAINT books_tenant_id_club_id_id_key;
ALTER TABLE finance.journals DROP CONSTRAINT journals_source_type_check;
ALTER TABLE finance.journals ADD CONSTRAINT journals_source_type_check
    CHECK (source_type IN ('manual', 'invoice', 'payment', 'settlement', 'expense', 'correction'));
ALTER TABLE finance.accounts DROP CONSTRAINT accounts_purpose_check;
ALTER TABLE finance.accounts ADD CONSTRAINT accounts_purpose_check
    CHECK (purpose IN ('dues', 'credit', 'opening', 'late_fee', 'money'));
ALTER TABLE finance.counters DROP CONSTRAINT counters_kind_check;
ALTER TABLE finance.counters ADD CONSTRAINT counters_kind_check
    CHECK (kind IN ('journal', 'invoice', 'payment', 'expense', 'correction'));
