DELETE FROM iam.role_permissions rp USING iam.permissions p
WHERE p.id = rp.permission_id AND p.code IN ('tenant.organization.manage', 'tenant.management.manage', 'society.management.manage');
DELETE FROM iam.authorization_policies d USING iam.permissions p
WHERE p.id = d.permission_id AND p.code IN ('tenant.organization.manage', 'tenant.management.manage', 'society.management.manage');
DELETE FROM iam.permissions
WHERE code IN ('tenant.organization.manage', 'tenant.management.manage', 'society.management.manage');
CREATE OR REPLACE VIEW iam.current_memberships WITH (security_invoker = true) AS
SELECT m.user_id, m.tenant_id, m.society_id
FROM iam.memberships m
JOIN platform.tenants t ON t.id = m.tenant_id AND t.status <> 'closed'
WHERE m.status = 'active' AND m.valid_from <= now() AND (m.valid_until IS NULL OR m.valid_until > now());
ALTER TABLE iam.memberships DROP COLUMN management_link_id;
DROP TABLE platform.management_links;
