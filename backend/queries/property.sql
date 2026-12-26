-- name: SocietyToday :one
SELECT (now() AT TIME ZONE timezone)::date AS today FROM platform.societies WHERE id = @id;

-- name: ListBuildings :many
SELECT b.*, (SELECT count(*) FROM property.units u WHERE u.building_id = b.id AND u.status = 'active') AS unit_count
FROM property.buildings b
WHERE b.society_id = @society_id
ORDER BY b.code;

-- name: GetBuilding :one
SELECT * FROM property.buildings WHERE id = @id;

-- name: CreateBuilding :one
INSERT INTO property.buildings (tenant_id, society_id, code, name)
VALUES (@tenant_id, @society_id, @code, @name)
RETURNING *;

-- name: UpdateBuilding :one
UPDATE property.buildings SET code = @code, name = @name, version = version + 1, updated_at = now()
WHERE id = @id AND version = @version
RETURNING *;

-- name: ListFloors :many
SELECT f.*, (SELECT count(*) FROM property.units u WHERE u.floor_id = f.id AND u.status = 'active') AS unit_count
FROM property.floors f
WHERE f.building_id = @building_id
ORDER BY f.floor_number;

-- name: GetFloor :one
SELECT * FROM property.floors WHERE id = @id;

-- name: UpdateFloor :one
UPDATE property.floors SET name = sqlc.narg('name'), version = version + 1
WHERE id = @id AND version = @version
RETURNING *;

-- name: EnsureFloor :one
-- The empty update makes an existing row come back.
INSERT INTO property.floors (tenant_id, society_id, building_id, floor_number)
VALUES (@tenant_id, @society_id, @building_id, @floor_number)
ON CONFLICT (building_id, floor_number) DO UPDATE SET floor_number = EXCLUDED.floor_number
RETURNING id;

-- name: CreateUnit :one
INSERT INTO property.units (tenant_id, society_id, building_id, floor_id, code, unit_type, area_sq_m)
VALUES (@tenant_id, @society_id, @building_id, @floor_id, @code, @unit_type, @area_sq_m)
RETURNING id;

-- name: UpdateUnit :one
UPDATE property.units SET floor_id = @floor_id, code = @code, unit_type = @unit_type, area_sq_m = @area_sq_m,
    status = @status, version = version + 1, updated_at = now()
WHERE id = @id AND version = @version
RETURNING id;

-- name: GetUnit :one
SELECT u.*, b.name AS building_name, f.floor_number, f.name AS floor_name
FROM property.units u
JOIN property.buildings b ON b.id = u.building_id
LEFT JOIN property.floors f ON f.id = u.floor_id
WHERE u.id = @id;

-- name: LockUnit :one
-- Changes to who owns or lives in a unit happen one after another.
SELECT * FROM property.units WHERE id = @id FOR UPDATE;

-- name: ListUnits :many
-- With only_for, just the units that this login may see today.
SELECT u.id, u.code, u.unit_type, u.status, u.building_id, b.name AS building_name, f.floor_number,
    COALESCE((SELECT string_agg(r.display_name, ', ' ORDER BY o.share_basis_points DESC NULLS LAST, r.display_name)
        FROM property.ownerships o JOIN resident.residents r ON r.id = o.resident_id
        WHERE o.unit_id = u.id AND o.verification_status <> 'rejected'
            AND o.valid_from <= @today::date AND (o.valid_until IS NULL OR o.valid_until > @today::date)), '')::text AS owner_names,
    COALESCE((SELECT oc.occupancy_type FROM property.occupancies oc
        WHERE oc.unit_id = u.id AND oc.valid_from <= @today::date
            AND (oc.valid_until IS NULL OR oc.valid_until > @today::date)), 'vacant')::text AS occupancy_type
FROM property.units u
JOIN property.buildings b ON b.id = u.building_id
LEFT JOIN property.floors f ON f.id = u.floor_id
WHERE u.society_id = @society_id AND u.code > @after_code::text
    AND (sqlc.narg('building_id')::uuid IS NULL OR u.building_id = sqlc.narg('building_id')::uuid)
    AND (@search::text = '' OR strpos(lower(u.code), lower(@search::text)) > 0 OR EXISTS (
        SELECT 1 FROM property.ownerships o JOIN resident.residents r ON r.id = o.resident_id
        WHERE o.unit_id = u.id AND o.verification_status <> 'rejected' AND strpos(lower(r.display_name), lower(@search::text)) > 0
            AND o.valid_from <= @today::date AND (o.valid_until IS NULL OR o.valid_until > @today::date)))
    AND (sqlc.narg('only_for')::uuid IS NULL OR EXISTS (
        SELECT 1 FROM property.current_access c WHERE c.unit_id = u.id AND c.user_id = sqlc.narg('only_for')::uuid))
ORDER BY u.code
LIMIT @row_limit;

-- name: ListUnitLogins :many
-- The logins that may see a unit today, and why.
SELECT user_id, relation FROM property.current_access WHERE unit_id = @unit_id;

-- name: ListOwnerships :many
SELECT o.id, o.unit_id, o.resident_id, r.display_name, r.kind, r.email, r.phone, o.share_basis_points,
    o.valid_from, o.valid_until, o.verification_status, o.proof_file_id, f.file_name AS proof_file_name,
    a.reason AS decision_reason, (r.user_id IS NOT NULL)::boolean AS has_login
FROM property.ownerships o
JOIN resident.residents r ON r.id = o.resident_id
LEFT JOIN documents.files f ON f.id = o.proof_file_id
LEFT JOIN LATERAL (
    SELECT reason FROM organization.approval_requests
    WHERE subject_type = 'ownership' AND subject_id = o.id ORDER BY requested_at DESC LIMIT 1) a ON true
WHERE o.unit_id = @unit_id
ORDER BY o.valid_from DESC, o.created_at DESC, r.display_name;

-- name: GetOwnership :one
SELECT o.*, u.code AS unit_code, u.building_id FROM property.ownerships o
JOIN property.units u ON u.id = o.unit_id
WHERE o.id = @id;

-- name: CreateOwnership :one
INSERT INTO property.ownerships (tenant_id, society_id, unit_id, resident_id, share_basis_points, valid_from,
    valid_until, created_by)
VALUES (@tenant_id, @society_id, @unit_id, @resident_id, @share_basis_points, @valid_from, @valid_until, @created_by)
RETURNING id;

-- name: EndOwnership :execrows
UPDATE property.ownerships SET valid_until = @valid_until
WHERE id = @id AND verification_status <> 'rejected' AND valid_from <= @valid_until
    AND (valid_until IS NULL OR valid_until > @today::date);

-- name: EndUnitOwnerships :many
-- Everyone who owns the unit on that day, for a transfer.
UPDATE property.ownerships SET valid_until = @valid_until
WHERE unit_id = @unit_id AND verification_status <> 'rejected' AND valid_from <= @valid_until
    AND (valid_until IS NULL OR valid_until > @valid_until)
RETURNING id;

-- name: CountLaterOwnerships :one
SELECT count(*) FROM property.ownerships
WHERE unit_id = @unit_id AND verification_status <> 'rejected' AND valid_from > @after;

-- name: UnitIsOverowned :one
-- Shares only grow on a day when some ownership starts, so those days are enough to look at.
SELECT EXISTS (
    SELECT 1 FROM property.ownerships a
    WHERE a.unit_id = @unit_id AND a.verification_status <> 'rejected' AND (
        SELECT sum(b.share_basis_points) FROM property.ownerships b
        WHERE b.unit_id = a.unit_id AND b.verification_status <> 'rejected' AND b.valid_from <= a.valid_from
            AND (b.valid_until IS NULL OR b.valid_until > a.valid_from)) > 10000);

-- name: SetOwnershipVerification :execrows
UPDATE property.ownerships SET verification_status = @status
WHERE id = @id AND verification_status = ANY(@from_statuses::text[]);

-- name: SetOwnershipProof :exec
UPDATE property.ownerships SET proof_file_id = @proof_file_id WHERE id = @id;

-- name: CreateFile :one
INSERT INTO documents.files (id, tenant_id, society_id, storage_key, file_name, content_type, size_bytes, sha256, uploaded_by, scan)
VALUES (@id, @tenant_id, @society_id, @storage_key, @file_name, @content_type, @size_bytes, @sha256, @uploaded_by, @scan)
RETURNING *;

-- name: GetFile :one
SELECT * FROM documents.files WHERE id = @id;

-- name: ListOccupancies :many
SELECT * FROM property.occupancies WHERE unit_id = @unit_id ORDER BY valid_from DESC, created_at DESC;

-- name: ListUnitHousehold :many
SELECT h.id, h.occupancy_id, h.resident_id, r.display_name, r.email, r.phone, r.user_id, h.relationship,
    h.valid_from, h.valid_until
FROM property.household_members h
JOIN property.occupancies oc ON oc.id = h.occupancy_id
JOIN resident.residents r ON r.id = h.resident_id
WHERE oc.unit_id = @unit_id
ORDER BY h.relationship = 'primary' DESC, h.valid_from, r.display_name;

-- name: GetOccupancy :one
SELECT oc.*, u.code AS unit_code, u.building_id FROM property.occupancies oc
JOIN property.units u ON u.id = oc.unit_id
WHERE oc.id = @id;

-- name: CreateOccupancy :one
INSERT INTO property.occupancies (tenant_id, society_id, unit_id, occupancy_type, valid_from, valid_until, created_by)
VALUES (@tenant_id, @society_id, @unit_id, @occupancy_type, @valid_from, @valid_until, @created_by)
RETURNING *;

-- name: EndOccupancy :execrows
UPDATE property.occupancies SET valid_until = @valid_until
WHERE id = @id AND valid_from <= @valid_until AND (valid_until IS NULL OR valid_until > @today::date);

-- name: EndOccupancyMembers :execrows
-- Someone who was to join after the last day never does: their period becomes empty.
UPDATE property.household_members SET valid_until = GREATEST(valid_from, @valid_until::date)
WHERE occupancy_id = @occupancy_id AND (valid_until IS NULL OR valid_until > @valid_until::date);

-- name: CreateHouseholdMember :one
INSERT INTO property.household_members (tenant_id, society_id, occupancy_id, resident_id, relationship, valid_from,
    valid_until, created_by)
VALUES (@tenant_id, @society_id, @occupancy_id, @resident_id, @relationship, @valid_from, @valid_until, @created_by)
RETURNING id;

-- name: GetHouseholdMember :one
SELECT h.*, oc.unit_id, u.code AS unit_code, u.building_id FROM property.household_members h
JOIN property.occupancies oc ON oc.id = h.occupancy_id
JOIN property.units u ON u.id = oc.unit_id
WHERE h.id = @id;

-- name: EndHouseholdMember :execrows
UPDATE property.household_members SET valid_until = @valid_until
WHERE id = @id AND valid_from <= @valid_until AND (valid_until IS NULL OR valid_until > @today::date);

-- name: UnitIsInUse :one
SELECT EXISTS (SELECT 1 FROM property.occupancies oc
    WHERE oc.unit_id = @unit_id AND (oc.valid_until IS NULL OR oc.valid_until > @today::date)) AS in_use;

-- name: CreateMoveRequest :one
INSERT INTO property.move_requests (tenant_id, society_id, unit_id, kind, planned_on, occupancy_type, occupancy_id,
    household_member_id, note, requested_by)
VALUES (@tenant_id, @society_id, @unit_id, @kind, @planned_on, @occupancy_type, @occupancy_id, @household_member_id,
    @note, @requested_by)
RETURNING id;

-- name: AddMoveRequestPerson :exec
INSERT INTO property.move_request_people (tenant_id, society_id, move_request_id, resident_id, display_name, email, phone, relationship)
VALUES (@tenant_id, @society_id, @move_request_id, @resident_id, @display_name, @email, @phone, @relationship);

-- name: ListMoveRequests :many
-- With only_for, the requests that this person made.
SELECT m.id, m.kind, m.unit_id, u.code::text AS unit_code, m.planned_on, m.status, m.requested_by, m.created_at,
    COALESCE(p.display_name, '')::text AS requested_by_name
FROM property.move_requests m
JOIN property.units u ON u.id = m.unit_id
LEFT JOIN identity.users p ON p.id = m.requested_by
WHERE m.society_id = @society_id AND (m.created_at, m.id) < (@before_at::timestamptz, @before_id::uuid)
    AND (sqlc.narg('only_for')::uuid IS NULL OR m.requested_by = sqlc.narg('only_for')::uuid)
ORDER BY m.created_at DESC, m.id DESC
LIMIT @row_limit;

-- name: GetMoveRequest :one
SELECT m.*, u.code::text AS unit_code, u.building_id, COALESCE(p.display_name, '')::text AS requested_by_name
FROM property.move_requests m
JOIN property.units u ON u.id = m.unit_id
LEFT JOIN identity.users p ON p.id = m.requested_by
WHERE m.id = @id;

-- name: ListMoveRequestPeople :many
SELECT * FROM property.move_request_people WHERE move_request_id = @move_request_id
ORDER BY relationship = 'primary' DESC, display_name, id;

-- name: CloseMoveRequest :execrows
UPDATE property.move_requests SET status = @status WHERE id = @id AND status = 'pending';

-- name: ForgetMoveRequestContact :exec
-- A closed request keeps who it was about. How to reach them is on the register, or nobody's business.
UPDATE property.move_request_people SET email = NULL, phone = NULL WHERE id = @id;
