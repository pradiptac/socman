-- name: ListOrganizations :many
SELECT o.*, (SELECT count(*) FROM platform.societies s WHERE s.organization_id = o.id) AS society_count
FROM platform.organizations o
WHERE o.tenant_id = @tenant_id
ORDER BY o.status, o.name;

-- name: CreateOrganization :one
INSERT INTO platform.organizations (tenant_id, name, organization_type)
VALUES (@tenant_id, @name, 'management_company')
RETURNING *;

-- name: GetOrganization :one
SELECT * FROM platform.organizations WHERE id = @id;

-- name: UpdateOrganization :one
UPDATE platform.organizations SET name = @name, status = @status, version = version + 1, updated_at = now()
WHERE id = @id AND version = @version
RETURNING *;

-- name: SetSocietyOrganization :one
UPDATE platform.societies SET organization_id = sqlc.narg('organization_id'), version = version + 1, updated_at = now()
WHERE id = @id AND version = @version
RETURNING *;

-- name: FindManagementCompany :one
SELECT id, name FROM platform.tenants
WHERE code = @code AND tenant_type IN ('management_company', 'reseller') AND status = 'active';

-- name: CreateManagementLink :one
INSERT INTO platform.management_links (tenant_id, society_id, manager_tenant_id, offered_by)
VALUES (@tenant_id, @society_id, @manager_tenant_id, @offered_by)
ON CONFLICT (society_id) WHERE status <> 'ended' DO NOTHING
RETURNING id;

-- name: GetManagementLink :one
SELECT l.*, s.name AS society_name, m.name AS manager_name, t.name AS tenant_name
FROM platform.management_links l
JOIN platform.societies s ON s.id = l.society_id
JOIN platform.tenants m ON m.id = l.manager_tenant_id
JOIN platform.tenants t ON t.id = l.tenant_id
WHERE l.id = @id;

-- name: LockManagementLink :one
SELECT * FROM platform.management_links WHERE id = @id FOR UPDATE;

-- name: ListManagementLinks :many
-- Links of one society, or every link that a company holds.
SELECT l.*, s.name AS society_name, m.name AS manager_name, t.name AS tenant_name
FROM platform.management_links l
JOIN platform.societies s ON s.id = l.society_id
JOIN platform.tenants m ON m.id = l.manager_tenant_id
JOIN platform.tenants t ON t.id = l.tenant_id
WHERE (sqlc.narg('society_id')::uuid IS NOT NULL AND l.society_id = sqlc.narg('society_id')::uuid)
    OR (sqlc.narg('manager_tenant_id')::uuid IS NOT NULL AND l.manager_tenant_id = sqlc.narg('manager_tenant_id')::uuid)
ORDER BY l.status = 'ended', l.offered_at DESC;

-- name: AcceptManagementLink :execrows
UPDATE platform.management_links SET status = 'active', accepted_by = @accepted_by::uuid, accepted_at = now()
WHERE id = @id AND status = 'offered';

-- name: EndManagementLink :execrows
UPDATE platform.management_links SET status = 'ended', ended_by = @ended_by::uuid, ended_at = now(), end_reason = @reason::text
WHERE id = @id AND status <> 'ended';

-- name: ListLinkStaff :many
SELECT m.id AS membership_id, m.management_link_id, m.user_id, u.display_name,
    COALESCE((SELECT string_agg(r.name, ', ' ORDER BY r.name) FROM iam.role_assignments a JOIN iam.roles r ON r.id = a.role_id
        WHERE a.user_id = m.user_id AND a.tenant_id = m.tenant_id AND a.society_id = m.society_id AND a.status = 'active'), '')::text AS role_names
FROM iam.memberships m
JOIN identity.users u ON u.id = m.user_id
WHERE m.management_link_id = ANY(@link_ids::uuid[]) AND m.status <> 'ended'
ORDER BY u.display_name;

-- name: InsertLinkedMembershipIfNew :one
INSERT INTO iam.memberships (user_id, tenant_id, society_id, created_by, management_link_id)
VALUES (@user_id, @tenant_id, @society_id::uuid, @created_by, @management_link_id)
ON CONFLICT (user_id, tenant_id, society_id) WHERE status <> 'ended' DO NOTHING
RETURNING id;

-- name: EndStaffSentOut :many
-- Whoever leaves a company leaves its societies for good, and does not come back to them with the next contract.
UPDATE iam.memberships m SET status = 'ended', valid_until = GREATEST(now(), m.valid_from + interval '1 microsecond')
FROM platform.management_links l
WHERE l.id = m.management_link_id AND l.manager_tenant_id = @manager_tenant_id AND m.user_id = @user_id AND m.status <> 'ended'
RETURNING m.id, m.tenant_id, m.society_id;

-- name: EndLinkedMemberships :many
UPDATE iam.memberships SET status = 'ended', valid_until = GREATEST(now(), valid_from + interval '1 microsecond')
WHERE management_link_id = @management_link_id AND status <> 'ended'
    AND (sqlc.narg('user_id')::uuid IS NULL OR user_id = sqlc.narg('user_id')::uuid)
RETURNING user_id;
