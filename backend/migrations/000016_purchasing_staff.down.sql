DELETE FROM integrations.outbox_events WHERE event_type LIKE 'procurement.%' OR event_type LIKE 'hr.%';
DELETE FROM organization.approval_requests WHERE subject_type IN ('vendor', 'vendor_bank', 'contract', 'purchase_order', 'vendor_bill', 'payroll');
ALTER TABLE organization.approval_requests DROP COLUMN barred;

DELETE FROM iam.role_assignments a USING iam.roles r WHERE r.id = a.role_id AND r.code IN ('purchasing_manager', 'hr_manager', 'vendor', 'employee');
DELETE FROM iam.role_permissions rp USING iam.roles r WHERE r.id = rp.role_id AND r.code IN ('purchasing_manager', 'hr_manager', 'vendor', 'employee');
DELETE FROM iam.roles WHERE code IN ('purchasing_manager', 'hr_manager', 'vendor', 'employee');
-- The five that were there before, and the store of the society, keep the roles they had.
DELETE FROM iam.role_permissions rp USING iam.permissions p, iam.roles r WHERE p.id = rp.permission_id AND r.id = rp.role_id AND (
    p.code LIKE 'maintenance.part.%' AND r.code LIKE 'club\_%'
    OR (p.code, r.code) IN (('procurement.requisition.create', 'secretary'), ('procurement.purchase_order.view', 'maintenance_manager'))
    OR (p.code LIKE 'procurement.%' OR p.code LIKE 'hr.%') AND r.code LIKE 'club\_%');
CREATE TEMP TABLE newer ON COMMIT DROP AS SELECT id FROM iam.permissions
WHERE (code LIKE 'procurement.%' OR code LIKE 'hr.%' OR code = 'finance.budget.manage') AND code NOT IN ('procurement.requisition.create',
    'procurement.purchase_order.view', 'procurement.purchase_order.approve', 'hr.employee.view', 'hr.employee.manage');
DELETE FROM iam.role_permissions WHERE permission_id IN (SELECT id FROM newer);
DELETE FROM iam.authorization_policies WHERE permission_id IN (SELECT id FROM newer);
DELETE FROM iam.permissions WHERE id IN (SELECT id FROM newer);
DROP TABLE newer;
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, 'any' FROM iam.roles r, iam.permissions p
WHERE p.code = 'procurement.purchase_order.approve' AND r.code IN ('president', 'society_admin');

CREATE OR REPLACE FUNCTION communications.wants_email(person uuid, society uuid, about text, always boolean) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
    SELECT always OR COALESCE((
        SELECT CASE about WHEN 'notices' THEN p.notice_emails WHEN 'meetings' THEN p.meeting_emails
            WHEN 'approvals' THEN p.approval_emails WHEN 'gate' THEN p.gate_emails
            WHEN 'maintenance' THEN p.maintenance_emails WHEN 'bills' THEN p.bill_emails
            WHEN 'clubs' THEN p.club_emails ELSE true END
        FROM communications.message_preferences p WHERE p.user_id = person AND p.society_id = society), true)
$$;
ALTER TABLE communications.message_preferences DROP COLUMN purchasing_emails, DROP COLUMN staff_emails;
DELETE FROM communications.deliveries d USING communications.notifications n
WHERE n.id = d.notification_id AND n.topic IN ('purchasing', 'staff');
DELETE FROM communications.notifications WHERE topic IN ('purchasing', 'staff');
ALTER TABLE communications.notifications DROP CONSTRAINT notifications_topic_check;
ALTER TABLE communications.notifications ADD CONSTRAINT notifications_topic_check
    CHECK (topic IN ('notices', 'meetings', 'approvals', 'requests', 'gate', 'maintenance', 'bills', 'clubs'));

CREATE OR REPLACE VIEW iam.user_contexts WITH (security_invoker = true) AS
WITH current_assignments AS (
    SELECT a.user_id, a.scope_type, a.tenant_id
    FROM iam.role_assignments a
    WHERE a.status = 'active' AND a.valid_from <= now()
        AND (a.valid_until IS NULL OR a.valid_until > now())
)
SELECT DISTINCT a.user_id, 'platform'::text AS kind, NULL::uuid AS tenant_id, NULL::uuid AS society_id
FROM current_assignments a WHERE a.scope_type = 'platform'
UNION
SELECT m.user_id, 'tenant', m.tenant_id, NULL
FROM iam.current_memberships m WHERE m.society_id IS NULL
UNION
SELECT m.user_id, 'society', m.tenant_id, m.society_id
FROM iam.current_memberships m
JOIN platform.societies s ON s.id = m.society_id AND s.status <> 'archived'
UNION
-- Someone with a role across the whole tenant may enter each of its societies.
SELECT m.user_id, 'society', m.tenant_id, s.id
FROM iam.current_memberships m
JOIN platform.societies s ON s.tenant_id = m.tenant_id AND s.status <> 'archived'
WHERE m.society_id IS NULL AND EXISTS (
    SELECT 1 FROM current_assignments a
    WHERE a.user_id = m.user_id AND a.scope_type = 'tenant' AND a.tenant_id = m.tenant_id)
UNION
SELECT c.user_id, 'society', c.tenant_id, c.society_id
FROM property.current_access c
JOIN platform.tenants t ON t.id = c.tenant_id AND t.status <> 'closed'
JOIN platform.societies s ON s.id = c.society_id AND s.status <> 'archived';
DROP POLICY tenant_vendors ON identity.users;
DROP POLICY tenant_staff ON identity.users;

ALTER TABLE organization.departments DROP COLUMN club_id;
DO $$
BEGIN
    -- What came into a store and went out cannot be deleted, so the store of a club has to be moved by hand first.
    IF EXISTS (SELECT 1 FROM maintenance.spare_parts WHERE club_id IS NOT NULL) OR EXISTS (SELECT 1 FROM maintenance.stock_movements WHERE kind = 'taken') THEN
        RAISE EXCEPTION 'a club still has a store';
    END IF;
    -- Nor can posted entries.
    IF EXISTS (SELECT 1 FROM finance.journals WHERE source_type LIKE 'vendor\_%') THEN
        RAISE EXCEPTION 'the books still have bills of vendors';
    END IF;
END
$$;
ALTER TABLE maintenance.stock_movements DROP COLUMN goods_receipt_id;
ALTER TABLE maintenance.stock_movements DROP CONSTRAINT stock_movements_kind_check, DROP CONSTRAINT stock_movements_check;
ALTER TABLE maintenance.stock_movements ADD CONSTRAINT stock_movements_kind_check CHECK (kind IN ('received', 'used', 'returned', 'corrected'));
ALTER TABLE maintenance.stock_movements ADD CONSTRAINT stock_movements_check CHECK (kind = 'corrected' OR (kind = 'used') = (quantity < 0));
DROP INDEX maintenance.spare_parts_one_per_name;
ALTER TABLE maintenance.spare_parts DROP COLUMN club_id;
CREATE UNIQUE INDEX spare_parts_one_per_name ON maintenance.spare_parts (society_id, lower(name));

DROP SCHEMA hr CASCADE;
DROP SCHEMA procurement CASCADE;
DROP TABLE finance.budgets;

DELETE FROM finance.accounts WHERE purpose = 'vendors';
ALTER TABLE finance.accounts DROP CONSTRAINT accounts_purpose_check, DROP CONSTRAINT accounts_check;
ALTER TABLE finance.accounts ADD CONSTRAINT accounts_purpose_check
    CHECK (purpose IN ('dues', 'credit', 'opening', 'late_fee', 'money', 'membership', 'booking', 'event', 'restaurant'));
ALTER TABLE finance.accounts ADD CONSTRAINT accounts_check CHECK (purpose IS NULL OR type = CASE purpose WHEN 'dues' THEN 'asset' WHEN 'money' THEN 'asset'
    WHEN 'credit' THEN 'liability' WHEN 'opening' THEN 'equity' ELSE 'income' END);
ALTER TABLE finance.journals DROP CONSTRAINT journals_source_type_check;
ALTER TABLE finance.journals ADD CONSTRAINT journals_source_type_check
    CHECK (source_type IN ('manual', 'invoice', 'payment', 'settlement', 'expense', 'correction', 'club_bill', 'club_entry'));
DELETE FROM finance.counters WHERE kind IN ('contract', 'requisition', 'purchase_order');
ALTER TABLE finance.counters DROP CONSTRAINT counters_kind_check;
ALTER TABLE finance.counters ADD CONSTRAINT counters_kind_check
    CHECK (kind IN ('journal', 'invoice', 'payment', 'expense', 'correction', 'club_bill', 'club_receipt'));
