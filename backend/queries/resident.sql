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

-- name: GetResidentOfLogin :one
SELECT * FROM resident.residents WHERE society_id = @society_id AND user_id = @user_id::uuid;

-- name: UpdateResidentPhone :one
UPDATE resident.residents SET phone = @phone, version = version + 1, updated_at = now()
WHERE id = @id AND version = @version
RETURNING *;

-- name: IsLinkedToUnit :one
SELECT EXISTS (SELECT 1 FROM property.current_links WHERE resident_id = @resident_id AND unit_id = @unit_id) AS linked;

-- name: ListConsents :many
SELECT purpose FROM resident.consents WHERE resident_id = @resident_id AND withdrawn_at IS NULL ORDER BY purpose;

-- name: GrantConsents :exec
INSERT INTO resident.consents (tenant_id, society_id, resident_id, purpose)
SELECT @tenant_id, @society_id, @resident_id, unnest(@purposes::text[])
ON CONFLICT (resident_id, purpose) WHERE withdrawn_at IS NULL DO NOTHING;

-- name: WithdrawConsentsExcept :exec
UPDATE resident.consents SET withdrawn_at = now()
WHERE resident_id = @resident_id AND withdrawn_at IS NULL AND purpose <> ALL(@purposes::text[]);

-- name: ListDirectory :many
-- Neighbours who agreed to be listed, while they own or live in a unit.
SELECT r.id, r.display_name,
    (SELECT string_agg(DISTINCT u.code::text, ', ') FROM property.current_links l JOIN property.units u ON u.id = l.unit_id
        WHERE l.resident_id = r.id)::text AS units,
    r.phone, r.email,
    EXISTS (SELECT 1 FROM resident.consents c WHERE c.resident_id = r.id AND c.withdrawn_at IS NULL
        AND c.purpose = 'directory_phone') AS shows_phone,
    EXISTS (SELECT 1 FROM resident.consents c WHERE c.resident_id = r.id AND c.withdrawn_at IS NULL
        AND c.purpose = 'directory_email') AS shows_email
FROM resident.residents r
WHERE r.society_id = @society_id AND (r.display_name, r.id) > (@after_name::text, @after_id::uuid)
    AND EXISTS (SELECT 1 FROM resident.consents c WHERE c.resident_id = r.id AND c.withdrawn_at IS NULL AND c.purpose = 'directory')
    AND EXISTS (SELECT 1 FROM property.current_links l WHERE l.resident_id = r.id)
    AND (@search::text = '' OR strpos(lower(r.display_name), lower(@search::text)) > 0
        OR EXISTS (SELECT 1 FROM property.current_links l JOIN property.units u ON u.id = l.unit_id
            WHERE l.resident_id = r.id AND strpos(lower(u.code::text), lower(@search::text)) > 0))
ORDER BY r.display_name, r.id
LIMIT @row_limit;

-- name: ListEmergencyContacts :many
SELECT * FROM resident.emergency_contacts WHERE resident_id = @resident_id ORDER BY created_at, id;

-- name: GetEmergencyContact :one
SELECT * FROM resident.emergency_contacts WHERE id = @id;

-- name: CreateEmergencyContact :one
INSERT INTO resident.emergency_contacts (tenant_id, society_id, resident_id, name, relationship, phone, tell_by_sms)
VALUES (@tenant_id, @society_id, @resident_id, @name, @relationship, @phone, @tell_by_sms)
RETURNING id;

-- name: UpdateEmergencyContact :execrows
UPDATE resident.emergency_contacts SET name = @name, relationship = @relationship, phone = @phone, tell_by_sms = @tell_by_sms, version = version + 1
WHERE id = @id AND version = @version;

-- name: DeleteEmergencyContact :exec
DELETE FROM resident.emergency_contacts WHERE id = @id;

-- name: CreateIdentityCheck :one
INSERT INTO resident.identity_checks (tenant_id, society_id, resident_id, document_type, checked_by)
VALUES (@tenant_id, @society_id, @resident_id, @document_type, @checked_by)
RETURNING id;

-- name: LatestIdentityCheck :one
SELECT c.document_type, c.checked_at, COALESCE(u.display_name, '')::text AS checked_by_name
FROM resident.identity_checks c
LEFT JOIN identity.users u ON u.id = c.checked_by
WHERE c.resident_id = @resident_id
ORDER BY c.checked_at DESC
LIMIT 1;

-- name: ListVehicles :many
-- With only_for, the vehicles of that login and of the households it lives in.
SELECT v.id, v.kind, v.registration, v.description, v.resident_id, r.display_name, v.unit_id, u.code::text AS unit_code,
    v.created_at, r.user_id
FROM resident.current_vehicles v
JOIN resident.residents r ON r.id = v.resident_id
JOIN property.units u ON u.id = v.unit_id
WHERE v.society_id = @society_id AND (v.created_at, v.id) < (@before_at::timestamptz, @before_id::uuid)
    AND (sqlc.narg('unit_id')::uuid IS NULL OR v.unit_id = sqlc.narg('unit_id')::uuid)
    AND (@search::text = '' OR @plate::text <> '' AND strpos(v.registration, @plate::text) > 0
        OR lower(u.code::text) = lower(@search::text))
    AND (sqlc.narg('only_for')::uuid IS NULL OR r.user_id = sqlc.narg('only_for')::uuid
        OR EXISTS (SELECT 1 FROM property.current_links l
            WHERE l.unit_id = v.unit_id AND l.user_id = sqlc.narg('only_for')::uuid AND l.relation = 'occupant'))
ORDER BY v.created_at DESC, v.id DESC
LIMIT @row_limit;

-- name: GetVehicle :one
SELECT v.*, r.user_id, u.code::text AS unit_code FROM resident.current_vehicles v
JOIN resident.residents r ON r.id = v.resident_id
JOIN property.units u ON u.id = v.unit_id
WHERE v.id = @id;

-- name: ReleasePlate :exec
-- Frees the plate of a vehicle whose person has left.
UPDATE resident.vehicles v SET removed_at = now()
WHERE v.society_id = @society_id AND v.registration = @registration::text AND v.removed_at IS NULL
    AND NOT EXISTS (SELECT 1 FROM resident.current_vehicles c WHERE c.id = v.id);

-- name: CreateVehicle :one
INSERT INTO resident.vehicles (tenant_id, society_id, resident_id, unit_id, kind, registration, description, created_by)
VALUES (@tenant_id, @society_id, @resident_id, @unit_id, @kind, @registration, @description, @created_by)
RETURNING id;

-- name: RemoveVehicle :execrows
UPDATE resident.vehicles SET removed_at = now() WHERE id = @id AND removed_at IS NULL;
