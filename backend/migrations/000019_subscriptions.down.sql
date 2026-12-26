DROP POLICY tenant_support ON identity.users;
-- Whoever has one of the new roles loses it.
DELETE FROM iam.role_assignments a USING iam.roles r WHERE r.id = a.role_id AND r.code IN ('platform_billing', 'support_visitor');
DELETE FROM iam.role_permissions rp USING iam.permissions p WHERE p.id = rp.permission_id
    AND p.code LIKE ANY ('{platform.billing.%,platform.plan.%,platform.support.%,platform.installation.%,tenant.subscription.%,tenant.support.%}');
DELETE FROM iam.role_permissions rp USING iam.roles r WHERE r.id = rp.role_id AND r.code IN ('platform_billing', 'support_visitor');
DELETE FROM iam.authorization_policies a USING iam.permissions p WHERE p.id = a.permission_id
    AND p.code LIKE ANY ('{tenant.subscription.%,tenant.support.%}');
DELETE FROM iam.roles WHERE code IN ('platform_billing', 'support_visitor');
DELETE FROM iam.permissions
WHERE code LIKE ANY ('{platform.billing.%,platform.plan.%,platform.support.%,platform.installation.%,tenant.subscription.%,tenant.support.%}');

CREATE OR REPLACE VIEW iam.user_contexts WITH (security_invoker = true) AS
WITH current_assignments AS (
    SELECT a.user_id, a.scope_type, a.tenant_id
    FROM iam.role_assignments a
    WHERE a.status = 'active' AND a.valid_from <= now()
        AND (a.valid_until IS NULL OR a.valid_until > now())
), linked AS (
    SELECT user_id, tenant_id, society_id FROM property.current_access
    UNION
    SELECT user_id, tenant_id, society_id FROM procurement.current_contacts
    UNION
    SELECT user_id, tenant_id, society_id FROM hr.current_staff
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
-- Residents, vendors and staff get in through their records.
SELECT c.user_id, 'society', c.tenant_id, c.society_id
FROM linked c
JOIN platform.tenants t ON t.id = c.tenant_id AND t.status <> 'closed'
JOIN platform.societies s ON s.id = c.society_id AND s.status <> 'archived';

ALTER TABLE integrations.outbox_events DROP COLUMN held;
DROP INDEX audit.audit_events_support;
DROP VIEW integrations.places_with_devices, platform.current_support, platform.subscription_bills, platform.subscription_credits, platform.current_prices;
DROP TABLE platform.deployment_releases, platform.deployment_profiles, platform.support_access, platform.subscription_notices,
    platform.subscription_allocations, platform.subscription_payments, platform.subscription_invoice_lines,
    platform.subscription_invoices, platform.usage_counters;
DROP TRIGGER start_subscription ON platform.tenants;
DROP FUNCTION platform.start_subscription, platform.has_records;
DROP TABLE platform.subscription_entitlements, platform.subscriptions, platform.plan_prices, platform.plan_modules,
    platform.subscription_plans, platform.billing_settings, platform.installation;
ALTER TABLE platform.tenants DROP COLUMN reseller_id;
ALTER TABLE iam.permissions DROP COLUMN when_suspended, DROP COLUMN module;
DROP TABLE platform.modules;
