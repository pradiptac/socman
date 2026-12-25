UPDATE iam.roles SET assignable_scopes = '{society,unit}', description = 'Lives in or owns a unit' WHERE code = 'resident';

CREATE OR REPLACE VIEW iam.user_contexts WITH (security_invoker = true) AS
WITH current_memberships AS (
    SELECT m.user_id, m.tenant_id, m.society_id
    FROM iam.memberships m
    JOIN platform.tenants t ON t.id = m.tenant_id AND t.status <> 'closed'
    WHERE m.status = 'active' AND m.valid_from <= now()
        AND (m.valid_until IS NULL OR m.valid_until > now())
), current_assignments AS (
    SELECT a.user_id, a.scope_type, a.tenant_id
    FROM iam.role_assignments a
    WHERE a.status = 'active' AND a.valid_from <= now()
        AND (a.valid_until IS NULL OR a.valid_until > now())
)
SELECT DISTINCT a.user_id, 'platform'::text AS kind, NULL::uuid AS tenant_id, NULL::uuid AS society_id
FROM current_assignments a WHERE a.scope_type = 'platform'
UNION
SELECT m.user_id, 'tenant', m.tenant_id, NULL
FROM current_memberships m WHERE m.society_id IS NULL
UNION
SELECT m.user_id, 'society', m.tenant_id, m.society_id
FROM current_memberships m
JOIN platform.societies s ON s.id = m.society_id AND s.status <> 'archived'
UNION
-- Someone with a role across the whole tenant may enter each of its societies.
SELECT m.user_id, 'society', m.tenant_id, s.id
FROM current_memberships m
JOIN platform.societies s ON s.tenant_id = m.tenant_id AND s.status <> 'archived'
WHERE m.society_id IS NULL AND EXISTS (
    SELECT 1 FROM current_assignments a
    WHERE a.user_id = m.user_id AND a.scope_type = 'tenant' AND a.tenant_id = m.tenant_id);

DROP VIEW iam.current_memberships;
DROP POLICY tenant_residents ON identity.users;
DROP SCHEMA property, resident, documents CASCADE;
