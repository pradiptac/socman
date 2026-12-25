-- name: ListResidents :many
SELECT r.*, (r.user_id IS NOT NULL)::boolean AS has_login,
    COALESCE((SELECT string_agg(DISTINCT x.code, ', ') FROM (
        SELECT u.code::text AS code FROM property.ownerships o JOIN property.units u ON u.id = o.unit_id
        WHERE o.resident_id = r.id AND o.verification_status <> 'rejected' AND o.valid_from <= @today::date
            AND (o.valid_until IS NULL OR o.valid_until > @today::date)
        UNION
        SELECT u.code::text FROM property.household_members h
        JOIN property.occupancies oc ON oc.id = h.occupancy_id JOIN property.units u ON u.id = oc.unit_id
        WHERE h.resident_id = r.id AND h.valid_from <= @today::date
            AND (h.valid_until IS NULL OR h.valid_until > @today::date)) x), '')::text AS current_units
FROM resident.residents r
WHERE r.society_id = @society_id AND (r.display_name, r.id) > (@after_name::text, @after_id::uuid)
    AND (@search::text = '' OR strpos(lower(r.display_name), lower(@search::text)) > 0
        OR strpos(lower(r.email), lower(@search::text)) > 0)
ORDER BY r.display_name, r.id
LIMIT @row_limit;

-- name: GetResident :one
SELECT r.*, COALESCE(u.status, '')::text AS login_status FROM resident.residents r
LEFT JOIN identity.users u ON u.id = r.user_id
WHERE r.id = @id;

-- name: LockResident :one
SELECT * FROM resident.residents WHERE id = @id FOR UPDATE;

-- name: CreateResident :one
INSERT INTO resident.residents (tenant_id, society_id, kind, display_name, email, phone, created_by)
VALUES (@tenant_id, @society_id, @kind, @display_name, @email, @phone, @created_by)
RETURNING *;

-- name: UpdateResident :one
UPDATE resident.residents SET display_name = @display_name, email = @email, phone = @phone,
    version = version + 1, updated_at = now()
WHERE id = @id AND version = @version
RETURNING *;

-- name: SetResidentLogin :exec
UPDATE resident.residents SET user_id = sqlc.narg('user_id'), version = version + 1, updated_at = now() WHERE id = @id;

-- name: ListResidentUnits :many
-- Every link between a person and a unit, past ones included.
SELECT 'owner'::text AS relation, u.id AS unit_id, u.code::text AS unit_code, b.name AS building_name,
    o.valid_from, o.valid_until, o.verification_status
FROM property.ownerships o
JOIN property.units u ON u.id = o.unit_id JOIN property.buildings b ON b.id = u.building_id
WHERE o.resident_id = @resident_id
UNION ALL
SELECT h.relationship, u.id, u.code::text, b.name, h.valid_from, h.valid_until, 'verified'
FROM property.household_members h
JOIN property.occupancies oc ON oc.id = h.occupancy_id
JOIN property.units u ON u.id = oc.unit_id JOIN property.buildings b ON b.id = u.building_id
WHERE h.resident_id = @resident_id
ORDER BY valid_from DESC, unit_code, relation;
