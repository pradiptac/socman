-- name: ListGrants :many
-- Grants that count in the given context: assignments that are current, unrevoked and backed by an active
-- membership, the resident role for whoever owns or lives in a unit of the society today, the roles of vendors
-- and staff for as long as their records say so, and that of our support staff while the customer lets them
-- look. Vendors and staff count in a club if the record is there. in_plan says what the account may do with
-- the part of the product to which a permission belongs: full, read or none.
WITH held AS (
    SELECT a.role_id, a.scope_type, a.tenant_id, a.society_id, a.scope_id
    FROM iam.role_assignments a
    WHERE a.user_id = @user_id AND a.status = 'active'
        AND a.valid_from <= now() AND (a.valid_until IS NULL OR a.valid_until > now())
        AND a.tenant_id IS NOT DISTINCT FROM sqlc.narg('tenant_id')::uuid
        AND (a.society_id IS NULL OR a.society_id = sqlc.narg('society_id')::uuid)
        AND (a.scope_type = 'platform' OR EXISTS (
            SELECT 1 FROM iam.current_memberships m
            WHERE m.user_id = a.user_id AND m.tenant_id = a.tenant_id
                AND (m.society_id IS NULL OR m.society_id = a.society_id)))
    UNION
    SELECT r.id, 'society', c.tenant_id, c.society_id, NULL::uuid
    FROM property.current_access c, iam.roles r
    WHERE r.code = 'resident' AND c.user_id = @user_id AND c.tenant_id = sqlc.narg('tenant_id')::uuid
        AND c.society_id = sqlc.narg('society_id')::uuid
    UNION
    SELECT r.id, CASE WHEN w.club_id IS NULL THEN 'society' ELSE 'club' END, w.tenant_id, w.society_id, w.club_id
    FROM (SELECT 'vendor' AS code, c.tenant_id, c.society_id, c.club_id FROM procurement.current_contacts c WHERE c.user_id = @user_id
        UNION ALL SELECT 'employee', e.tenant_id, e.society_id, e.club_id FROM hr.current_staff e WHERE e.user_id = @user_id) w
    JOIN iam.roles r ON r.code = w.code
    WHERE w.tenant_id = sqlc.narg('tenant_id')::uuid AND w.society_id = sqlc.narg('society_id')::uuid
    UNION
    SELECT r.id, 'society', c.tenant_id, c.society_id, NULL::uuid
    FROM platform.current_support c JOIN iam.roles r ON r.code = 'support_visitor'
    WHERE c.user_id = @user_id AND c.tenant_id = sqlc.narg('tenant_id')::uuid AND c.society_id = sqlc.narg('society_id')::uuid
)
SELECT r.code AS role_code, r.requires_mfa, h.scope_type, h.tenant_id,
    h.society_id, h.scope_id, p.code AS permission, p.is_read, p.inherits_to_club, p.when_suspended, rp.access,
    (CASE WHEN p.module = 'core' THEN 'full' ELSE COALESCE(e.access, 'none') END)::text AS in_plan,
    EXISTS (SELECT 1 FROM iam.authorization_policies d WHERE d.user_id = @user_id AND d.tenant_id = sqlc.narg('tenant_id')::uuid) AS has_denies
FROM held h
JOIN iam.roles r ON r.id = h.role_id AND r.status = 'active'
JOIN iam.role_permissions rp ON rp.role_id = r.id
JOIN iam.permissions p ON p.id = rp.permission_id
LEFT JOIN platform.subscription_entitlements e ON e.tenant_id = h.tenant_id AND e.tenant_id = sqlc.narg('tenant_id')::uuid AND e.module = p.module;

-- name: ListDenies :many
SELECT p.code AS permission, d.society_id
FROM iam.authorization_policies d
JOIN iam.permissions p ON p.id = d.permission_id
WHERE d.user_id = @user_id AND d.tenant_id = @tenant_id
    AND (d.society_id IS NULL OR d.society_id = sqlc.narg('society_id')::uuid)
    AND d.valid_from <= now() AND (d.valid_until IS NULL OR d.valid_until > now());

-- name: ListUserContexts :many
SELECT uc.kind, uc.tenant_id, uc.society_id, COALESCE(t.name, '') AS tenant_name,
    COALESCE(s.name, '') AS society_name
FROM iam.user_contexts uc
LEFT JOIN platform.tenants t ON t.id = uc.tenant_id
LEFT JOIN platform.societies s ON s.id = uc.society_id
WHERE uc.user_id = @user_id
ORDER BY uc.kind = 'platform' DESC, t.name, s.name NULLS FIRST;

-- name: ListRoles :many
-- The fixed roles, and those that the society made itself.
SELECT r.id, r.society_id, r.version,
    (SELECT count(*) FROM iam.role_assignments a WHERE a.role_id = r.id AND a.society_id = r.society_id AND a.status <> 'revoked') AS holders, r.code, r.name, r.description, r.assignable_scopes, r.requires_mfa,
    COALESCE(jsonb_agg(jsonb_build_object('permission', p.code, 'access', rp.access) ORDER BY p.code) FILTER (WHERE p.id IS NOT NULL), '[]')::jsonb AS permissions
FROM iam.roles r
LEFT JOIN iam.role_permissions rp ON rp.role_id = r.id
LEFT JOIN iam.permissions p ON p.id = rp.permission_id
WHERE r.status = 'active' AND (r.society_id IS NULL OR r.society_id = sqlc.narg('society_id')::uuid)
GROUP BY r.id ORDER BY r.name;

-- name: ListPermissions :many
SELECT id, code, description, is_read, inherits_to_club FROM iam.permissions ORDER BY code;

-- name: GetRoleByCode :one
-- A role that another society made does not exist here.
SELECT * FROM iam.roles WHERE code = @code AND status = 'active' AND (society_id IS NULL OR society_id = sqlc.narg('society_id')::uuid);

-- name: LockOwnRole :one
SELECT * FROM iam.roles WHERE id = @id AND society_id IS NOT NULL AND status = 'active' FOR UPDATE;

-- name: CountOwnRoles :one
SELECT count(*) FROM iam.roles WHERE society_id = @society_id AND status = 'active';

-- name: CreateOwnRole :one
INSERT INTO iam.roles (code, name, description, assignable_scopes, requires_mfa, tenant_id, society_id, created_by)
VALUES (@code, @name, @description, '{society}', false, @tenant_id, @society_id, @created_by) RETURNING id;

-- name: UpdateOwnRole :execrows
UPDATE iam.roles SET name = @name, description = @description, version = version + 1 WHERE id = @id AND version = @version AND society_id IS NOT NULL;

-- name: ListRolePermissions :many
SELECT p.code FROM iam.role_permissions rp JOIN iam.permissions p ON p.id = rp.permission_id WHERE rp.role_id = @role_id ORDER BY p.code;

-- name: AddRolePermissions :execrows
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT @role_id, p.id, 'any' FROM iam.permissions p WHERE p.code = ANY(@codes::text[]);

-- name: RemoveRolePermissions :exec
DELETE FROM iam.role_permissions rp USING iam.permissions p WHERE rp.role_id = @role_id AND p.id = rp.permission_id AND p.code = ANY(@codes::text[]);

-- name: SetOwnRoleMFA :one
-- Two-step verification is needed as soon as the role can do something that otherwise only roles with it can.
UPDATE iam.roles r SET requires_mfa = EXISTS (
    SELECT 1 FROM iam.role_permissions mine WHERE mine.role_id = r.id AND NOT EXISTS (
        SELECT 1 FROM iam.role_permissions x JOIN iam.roles f ON f.id = x.role_id
        WHERE x.permission_id = mine.permission_id AND x.access = 'any' AND f.society_id IS NULL AND NOT f.requires_mfa))
WHERE r.id = @id AND r.society_id IS NOT NULL
RETURNING requires_mfa;

-- name: RetireOwnRole :exec
UPDATE iam.roles SET status = 'retired', version = version + 1 WHERE id = @id AND society_id IS NOT NULL;

-- name: RevokeRole :many
UPDATE iam.role_assignments SET status = 'revoked', revoked_at = now(), revoked_by = @revoked_by
WHERE role_id = @role_id AND status <> 'revoked' RETURNING id, user_id;

-- name: InsertMembershipIfNew :one
INSERT INTO iam.memberships (user_id, tenant_id, society_id, created_by)
VALUES (@user_id, @tenant_id, @society_id, @created_by)
ON CONFLICT (user_id, tenant_id, society_id) WHERE status <> 'ended' DO NOTHING
RETURNING *;

-- name: GetMembership :one
SELECT * FROM iam.memberships WHERE id = @id;

-- name: EndMembership :execrows
UPDATE iam.memberships SET status = 'ended', valid_until = GREATEST(now(), valid_from + interval '1 microsecond')
WHERE id = @id AND status <> 'ended';

-- name: ListMemberships :many
-- A null society lists tenant-wide members only.
SELECT m.id, m.user_id, m.society_id, m.status, m.created_at, u.display_name, u.primary_email,
    u.status AS user_status, (m.management_link_id IS NOT NULL)::boolean AS from_company,
    -- Added by somebody whom the company sent. They stay when it leaves, so the society has to see them.
    (m.management_link_id IS NULL AND EXISTS (
        SELECT 1 FROM iam.memberships c
        WHERE c.user_id = m.created_by AND c.tenant_id = m.tenant_id AND c.society_id = m.society_id AND c.management_link_id IS NOT NULL
    ))::boolean AS added_by_company
FROM iam.memberships m
JOIN identity.users u ON u.id = m.user_id
WHERE m.tenant_id = @tenant_id AND m.society_id IS NOT DISTINCT FROM sqlc.narg('society_id')::uuid
    AND m.status <> 'ended' AND (m.created_at, m.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY m.created_at DESC, m.id DESC
LIMIT @row_limit;

-- name: HasCoveringMembership :one
SELECT EXISTS (
    SELECT 1 FROM iam.memberships m
    WHERE m.user_id = @user_id AND m.tenant_id = @tenant_id AND m.status = 'active'
        AND (m.society_id IS NULL OR m.society_id = sqlc.narg('society_id')::uuid));

-- name: InsertAssignmentIfNew :one
INSERT INTO iam.role_assignments (user_id, role_id, scope_type, tenant_id, society_id, scope_id, valid_until, granted_by)
VALUES (@user_id, @role_id, @scope_type, @tenant_id, @society_id, @scope_id, @valid_until, @granted_by)
ON CONFLICT (user_id, role_id, scope_type, tenant_id, society_id, scope_id) WHERE status <> 'revoked'
DO NOTHING
RETURNING id;

-- name: GetAssignment :one
SELECT a.*, r.code AS role_code FROM iam.role_assignments a JOIN iam.roles r ON r.id = a.role_id
WHERE a.id = @id;

-- name: ListAssignments :many
SELECT a.id, a.user_id, u.display_name, r.code AS role_code, r.name AS role_name, a.scope_type,
    a.valid_from, a.valid_until, a.created_at, g.name AS gate_name, d.name AS department_name, c.name AS club_name
FROM iam.role_assignments a
JOIN iam.roles r ON r.id = a.role_id
JOIN identity.users u ON u.id = a.user_id
LEFT JOIN security.gates g ON a.scope_type = 'gate' AND g.id = a.scope_id
LEFT JOIN organization.departments d ON a.scope_type = 'department' AND d.id = a.scope_id
LEFT JOIN club.clubs c ON a.scope_type = 'club' AND c.id = a.scope_id
WHERE a.tenant_id = @tenant_id AND a.society_id IS NOT DISTINCT FROM sqlc.narg('society_id')::uuid
    AND a.status <> 'revoked' AND (a.created_at, a.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY a.created_at DESC, a.id DESC
LIMIT @row_limit;

-- name: RevokeAssignment :execrows
UPDATE iam.role_assignments SET status = 'revoked', revoked_at = now(), revoked_by = @revoked_by
WHERE id = @id AND status <> 'revoked';

-- name: RevokeUncoveredAssignments :execrows
-- After a membership ends, roles that depended on it are revoked for good, so that inviting the person
-- again does not bring them back.
UPDATE iam.role_assignments a SET status = 'revoked', revoked_at = now(), revoked_by = @revoked_by
WHERE a.user_id = @user_id AND a.tenant_id = @tenant_id AND a.status <> 'revoked'
    AND NOT EXISTS (
        SELECT 1 FROM iam.memberships m
        WHERE m.user_id = a.user_id AND m.tenant_id = a.tenant_id AND m.status <> 'ended'
            AND (m.society_id IS NULL OR m.society_id = a.society_id));

-- name: IsGateOf :one
SELECT EXISTS (SELECT 1 FROM security.gates WHERE id = @id AND society_id = @society_id AND status = 'active');

-- name: IsDepartmentOf :one
SELECT EXISTS (SELECT 1 FROM organization.departments WHERE id = @id AND society_id = @society_id AND status = 'active');
