-- name: CreateTenant :one
INSERT INTO platform.tenants (code, name, tenant_type, timezone, default_currency)
VALUES (@code, @name, @tenant_type, @timezone, @default_currency)
RETURNING *;

-- name: GetTenant :one
SELECT * FROM platform.tenants WHERE id = @id;

-- name: ListTenants :many
SELECT sqlc.embed(t), (SELECT count(*) FROM platform.societies s WHERE s.tenant_id = t.id) AS society_count,
    COALESCE(b.status, '')::text AS subscription_status, p.name AS plan_name
FROM platform.tenants t
LEFT JOIN platform.subscriptions b ON b.tenant_id = t.id
LEFT JOIN platform.subscription_plans p ON p.id = b.plan_id
WHERE (t.created_at, t.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY t.created_at DESC, t.id DESC
LIMIT @row_limit;

-- name: UpdateTenant :one
UPDATE platform.tenants
SET name = @name, timezone = @timezone, version = version + 1, updated_at = now()
WHERE id = @id AND version = @version
RETURNING *;

-- name: SetTenantStatus :one
UPDATE platform.tenants
SET status = @status, status_reason = @reason, version = version + 1, updated_at = now()
WHERE id = @id AND status = ANY(@from_statuses::text[])
RETURNING *;

-- name: CreateSociety :one
INSERT INTO platform.societies (tenant_id, code, name, jurisdiction_code, timezone, currency)
VALUES (@tenant_id, @code, @name, @jurisdiction_code, @timezone, @currency)
RETURNING *;

-- name: GetSociety :one
SELECT * FROM platform.societies WHERE id = @id;

-- name: ListSocieties :many
SELECT * FROM platform.societies s
WHERE s.tenant_id = @tenant_id AND (s.created_at, s.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY s.created_at DESC, s.id DESC
LIMIT @row_limit;

-- name: UpdateSociety :one
UPDATE platform.societies
SET name = @name, registered_name = @registered_name, registration_number = @registration_number,
    timezone = @timezone, language = @language, version = version + 1, updated_at = now()
WHERE id = @id AND version = @version
RETURNING *;

-- name: SetSocietyLogo :exec
UPDATE platform.societies SET logo_file_id = sqlc.narg('file_id')::uuid, version = version + 1, updated_at = now() WHERE id = @id;
