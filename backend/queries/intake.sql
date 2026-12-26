-- name: LockUploads :exec
-- One upload at a time in a society: each builds on what the check found.
SELECT pg_advisory_xact_lock(hashtextextended('intake:' || @society_id::uuid::text, 0));

-- name: ListFloorsOfSociety :many
SELECT id, building_id, floor_number FROM property.floors WHERE society_id = @society_id;

-- name: ListUnitsForUpload :many
-- The units with what already stands there, from today on.
SELECT u.id, u.code::text AS code, u.unit_type, u.status,
    EXISTS (SELECT 1 FROM property.ownerships o WHERE o.unit_id = u.id AND o.verification_status <> 'rejected'
        AND (o.valid_until IS NULL OR o.valid_until > @today::date)) AS owned,
    EXISTS (SELECT 1 FROM property.occupancies c WHERE c.unit_id = u.id
        AND (c.valid_until IS NULL OR c.valid_until > @today::date)) AS occupied
FROM property.units u WHERE u.society_id = @society_id;

-- name: ListPeopleForUpload :many
SELECT id, display_name, email, phone FROM resident.residents WHERE society_id = @society_id ORDER BY created_at, id;

-- name: ListLinksForUpload :many
-- Who belongs to each unit today, the main contact of a household first and then the owners.
SELECT DISTINCT ON (l.unit_id, l.resident_id) l.unit_id, l.resident_id, r.display_name,
    COALESCE((SELECT h.relationship = 'primary' FROM property.household_members h JOIN property.occupancies c ON c.id = h.occupancy_id
        WHERE c.unit_id = l.unit_id AND h.resident_id = l.resident_id AND h.relationship = 'primary' LIMIT 1), false)::boolean AS main
FROM property.current_links l JOIN resident.residents r ON r.id = l.resident_id
WHERE l.society_id = @society_id ORDER BY l.unit_id, l.resident_id, l.relation DESC;

-- name: ListPlatesForUpload :many
SELECT registration::text FROM resident.current_vehicles WHERE society_id = @society_id AND registration IS NOT NULL;

-- name: UploadBuildings :exec
INSERT INTO property.buildings (id, tenant_id, society_id, code, name)
SELECT x.id, @tenant_id, @society_id, x.name, x.name FROM jsonb_to_recordset(@rows::jsonb) AS x(id uuid, name text);

-- name: UploadFloors :exec
INSERT INTO property.floors (id, tenant_id, society_id, building_id, floor_number)
SELECT x.id, @tenant_id, @society_id, x.building_id, x.number FROM jsonb_to_recordset(@rows::jsonb) AS x(id uuid, building_id uuid, number integer);

-- name: UploadUnits :exec
INSERT INTO property.units (tenant_id, society_id, building_id, floor_id, code, unit_type, area_sq_m)
SELECT @tenant_id, @society_id, x.building_id, x.floor_id, x.code, x.unit_type, x.area::numeric / 100
FROM jsonb_to_recordset(@rows::jsonb) AS x(building_id uuid, floor_id uuid, code text, unit_type text, area bigint);

-- name: UploadResidents :exec
INSERT INTO resident.residents (id, tenant_id, society_id, kind, display_name, email, phone, created_by)
SELECT x.id, @tenant_id, @society_id, x.kind, x.name, x.email, x.phone, @created_by::uuid
FROM jsonb_to_recordset(@rows::jsonb) AS x(id uuid, kind text, name text, email text, phone text);

-- name: UploadOwnerships :exec
-- The one who uploads has said that the owners were checked, and may check them.
INSERT INTO property.ownerships (tenant_id, society_id, unit_id, resident_id, share_basis_points, valid_from, verification_status, created_by)
SELECT @tenant_id, @society_id, x.unit_id, x.resident_id, x.share, x.since, 'verified', @created_by::uuid
FROM jsonb_to_recordset(@rows::jsonb) AS x(unit_id uuid, resident_id uuid, share integer, since date);

-- name: UploadOccupancies :exec
INSERT INTO property.occupancies (id, tenant_id, society_id, unit_id, occupancy_type, valid_from, created_by)
SELECT x.id, @tenant_id, @society_id, x.unit_id, x.type, x.since, @created_by::uuid
FROM jsonb_to_recordset(@rows::jsonb) AS x(id uuid, unit_id uuid, type text, since date);

-- name: UploadHouseholdMembers :exec
INSERT INTO property.household_members (tenant_id, society_id, occupancy_id, resident_id, relationship, valid_from, created_by)
SELECT @tenant_id, @society_id, x.occupancy_id, x.resident_id, x.relationship, x.since, @created_by::uuid
FROM jsonb_to_recordset(@rows::jsonb) AS x(occupancy_id uuid, resident_id uuid, relationship text, since date);

-- name: ReleasePlates :exec
-- Frees the plates of vehicles whose people have left.
UPDATE resident.vehicles v SET removed_at = now()
WHERE v.society_id = @society_id AND v.registration = ANY(@registrations::text[]) AND v.removed_at IS NULL
    AND NOT EXISTS (SELECT 1 FROM resident.current_vehicles c WHERE c.id = v.id);

-- name: UploadVehicles :exec
INSERT INTO resident.vehicles (tenant_id, society_id, resident_id, unit_id, kind, registration, description, created_by)
SELECT @tenant_id, @society_id, x.resident_id, x.unit_id, x.kind, x.registration, x.description, @created_by::uuid
FROM jsonb_to_recordset(@rows::jsonb) AS x(resident_id uuid, unit_id uuid, kind text, registration text, description text);

-- name: ListPeopleToInvite :many
-- People with an email address and no login, in portions.
SELECT id, display_name FROM resident.residents
WHERE society_id = @society_id AND kind = 'person' AND email IS NOT NULL AND user_id IS NULL AND id > @after::uuid
ORDER BY id LIMIT @row_limit;
