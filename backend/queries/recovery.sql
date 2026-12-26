-- name: AddRecovery :one
INSERT INTO platform.account_recoveries (kind, user_id, tenant_id, admin_email, admin_name, reason, identity_check, requested_by)
VALUES (@kind, sqlc.narg('user_id'), sqlc.narg('tenant_id'), sqlc.narg('admin_email'), sqlc.narg('admin_name'), @reason, @identity_check, @requested_by)
RETURNING id;

-- name: ListRecoveries :many
SELECT sqlc.embed(r), COALESCE(p.display_name, r.admin_name, '')::text AS person_name, COALESCE(p.primary_email, r.admin_email, '')::text AS person_email,
    COALESCE(t.name, '')::text AS tenant_name, u.display_name AS requested_by_name, d.display_name AS decided_by_name,
    (r.status = 'requested' AND r.requested_at < now() - interval '7 days')::boolean AS stale
FROM platform.account_recoveries r
LEFT JOIN identity.users p ON p.id = r.user_id
LEFT JOIN platform.tenants t ON t.id = r.tenant_id
JOIN identity.users u ON u.id = r.requested_by
LEFT JOIN identity.users d ON d.id = r.decided_by
WHERE (r.requested_at, r.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY r.requested_at DESC, r.id DESC LIMIT @row_limit;

-- name: LockRecovery :one
SELECT sqlc.embed(r), (r.requested_at < now() - interval '7 days')::boolean AS stale
FROM platform.account_recoveries r WHERE r.id = @id FOR UPDATE;

-- name: DecideRecovery :exec
UPDATE platform.account_recoveries SET status = @status, decided_by = @decided_by::uuid, decided_at = now() WHERE id = @id;

-- name: WithdrawRecovery :exec
UPDATE platform.account_recoveries SET status = 'withdrawn' WHERE id = @id;

-- name: DropStaleRecoveries :exec
-- A request that nobody answered in time makes room for a new one.
UPDATE platform.account_recoveries SET status = 'withdrawn'
WHERE status = 'requested' AND requested_at < now() - interval '7 days'
    AND (user_id = sqlc.narg('user_id')::uuid OR tenant_id = sqlc.narg('tenant_id')::uuid);

-- name: SeenWithSecondStep :one
-- Whether one of these people was here after a moment, in a session that passed the second step.
SELECT EXISTS (SELECT 1 FROM identity.sessions s
    WHERE s.user_id = ANY (@user_ids::uuid[]) AND s.mfa_verified_at IS NOT NULL AND s.last_seen_at > @since::timestamptz) AS seen;

-- name: ClearSecondStep :exec
WITH codes AS (DELETE FROM identity.recovery_codes c WHERE c.user_id = @user_id)
DELETE FROM identity.mfa_factors f WHERE f.user_id = @user_id;

-- name: ListAccountsOfPerson :many
SELECT DISTINCT tenant_id FROM iam.current_memberships WHERE user_id = @user_id ORDER BY tenant_id;

-- name: ListPlatformPeople :many
-- Our staff with a permission, who can be written to.
SELECT DISTINCT u.id, u.primary_email::text AS email
FROM iam.role_assignments a
JOIN iam.role_permissions rp ON rp.role_id = a.role_id
JOIN iam.permissions p ON p.id = rp.permission_id AND p.code = @permission
JOIN identity.users u ON u.id = a.user_id AND u.status = 'active' AND u.primary_email IS NOT NULL
WHERE a.scope_type = 'platform' AND a.status = 'active' AND a.valid_from <= now() AND (a.valid_until IS NULL OR a.valid_until > now());
