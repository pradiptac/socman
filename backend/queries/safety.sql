-- name: GetSafetySettings :one
SELECT * FROM security.settings WHERE society_id = @society_id;

-- name: SetSafetySettings :exec
INSERT INTO security.settings (society_id, tenant_id, long_stay_hours, updated_by)
VALUES (@society_id, @tenant_id, @long_stay_hours, @updated_by)
ON CONFLICT (society_id) DO UPDATE SET long_stay_hours = EXCLUDED.long_stay_hours, updated_by = EXCLUDED.updated_by, updated_at = now();

-- name: ListEmergencyNumbers :many
SELECT name, phone FROM security.emergency_numbers WHERE society_id = @society_id ORDER BY position;

-- name: ClearEmergencyNumbers :exec
DELETE FROM security.emergency_numbers WHERE society_id = @society_id;

-- name: AddEmergencyNumber :exec
INSERT INTO security.emergency_numbers (tenant_id, society_id, position, name, phone)
VALUES (@tenant_id, @society_id, @position, @name, @phone);

-- name: ListGuardsOnDuty :many
SELECT DISTINCT user_id FROM security.shifts WHERE society_id = @society_id AND ended_at IS NULL;

-- name: RaiseEmergency :one
-- Nothing comes back when this person has an open alarm.
INSERT INTO security.emergencies (tenant_id, society_id, kind, unit_id, household_since, place, raised_by)
VALUES (@tenant_id, @society_id, @kind, @unit_id, @household_since, @place, @raised_by)
ON CONFLICT (society_id, raised_by) WHERE closed_at IS NULL DO NOTHING
RETURNING id;

-- name: GetOpenEmergencyOf :one
SELECT * FROM security.emergencies WHERE society_id = @society_id AND raised_by = @raised_by AND closed_at IS NULL FOR UPDATE;

-- name: GetEmergency :one
SELECT e.*, u.code AS unit_code, b.name AS building_name, r.display_name AS raised_by_name, c.display_name AS coming_by_name
FROM security.emergencies e
LEFT JOIN property.units u ON u.id = e.unit_id
LEFT JOIN property.buildings b ON b.id = u.building_id
JOIN identity.users r ON r.id = e.raised_by
LEFT JOIN identity.users c ON c.id = e.coming_by
WHERE e.id = @id;

-- name: LockEmergency :one
SELECT * FROM security.emergencies WHERE id = @id FOR UPDATE;

-- name: ListEmergencies :many
SELECT e.id, e.kind, e.place, e.raised_at, e.coming_at, e.closed_at, u.code AS unit_code, b.name AS building_name,
    r.display_name AS raised_by_name, c.display_name AS coming_by_name
FROM security.emergencies e
LEFT JOIN property.units u ON u.id = e.unit_id
LEFT JOIN property.buildings b ON b.id = u.building_id
JOIN identity.users r ON r.id = e.raised_by
LEFT JOIN identity.users c ON c.id = e.coming_by
WHERE e.society_id = @society_id AND (sqlc.narg('only_for')::uuid IS NULL OR e.raised_by = sqlc.narg('only_for')::uuid)
    AND (NOT @only_open::boolean OR e.closed_at IS NULL)
    AND (e.raised_at, e.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY e.raised_at DESC, e.id DESC
LIMIT @row_limit;

-- name: EmergencyComing :exec
UPDATE security.emergencies SET coming_by = COALESCE(coming_by, @coming_by::uuid), coming_at = COALESCE(coming_at, now()) WHERE id = @id;

-- name: CloseEmergency :exec
UPDATE security.emergencies SET closed_by = @closed_by::uuid, closed_at = now(), closing_note = @closing_note::text WHERE id = @id;

-- name: AddEmergencyUpdate :exec
INSERT INTO security.emergency_updates (tenant_id, society_id, emergency_id, kind, note, created_by)
VALUES (@tenant_id, @society_id, @emergency_id, @kind, @note, @created_by);

-- name: ListEmergencyUpdates :many
SELECT eu.id, eu.kind, eu.note, eu.created_at, eu.created_by, u.display_name FROM security.emergency_updates eu
JOIN identity.users u ON u.id = eu.created_by
WHERE eu.emergency_id = @emergency_id ORDER BY eu.created_at, eu.id;

-- name: ListContactsInEmergency :many
-- Of whoever raised the alarm, or of the household if somebody raised it for them.
SELECT c.id, c.name, c.relationship, c.phone, c.tell_by_sms, r.display_name AS resident_name
FROM resident.emergency_contacts c JOIN resident.residents r ON r.id = c.resident_id
WHERE c.society_id = @society_id AND (r.user_id = @raised_by::uuid
    OR c.resident_id = ANY(ARRAY(SELECT h.resident_id FROM property.unit_hosts h WHERE h.unit_id = sqlc.narg('unit_id')::uuid
        AND NOT EXISTS (SELECT 1 FROM property.unit_hosts own WHERE own.unit_id = h.unit_id AND own.user_id = @raised_by::uuid))))
ORDER BY r.display_name, c.created_at, c.id;

-- name: AddEmergencyMessage :one
INSERT INTO security.emergency_messages (tenant_id, society_id, emergency_id, contact_id, name)
VALUES (@tenant_id, @society_id, @emergency_id, @contact_id, @name)
RETURNING id;

-- name: GetEmergencyMessage :one
-- Without a number if the contact was removed meanwhile.
SELECT m.id, m.status, c.phone, s.name AS society_name, u.display_name AS raised_by_name,
    (e.closed_at IS NULL)::boolean AS open, COALESCE(cs.sms, false)::boolean AS sms_on
FROM security.emergency_messages m
JOIN security.emergencies e ON e.id = m.emergency_id
JOIN platform.societies s ON s.id = m.society_id
JOIN identity.users u ON u.id = e.raised_by
LEFT JOIN resident.emergency_contacts c ON c.id = m.contact_id AND c.tell_by_sms
LEFT JOIN communications.channel_settings cs ON cs.society_id = m.society_id
WHERE m.id = @id;

-- name: FinishEmergencyMessage :exec
UPDATE security.emergency_messages SET status = @status, finished_at = now() WHERE id = @id AND status = 'waiting';

-- name: ListEmergencyMessages :many
SELECT name, status FROM security.emergency_messages WHERE emergency_id = @emergency_id ORDER BY name;

-- name: AddChildAlert :one
INSERT INTO security.child_alerts (tenant_id, society_id, unit_id, household_since, child_name, created_by)
VALUES (@tenant_id, @society_id, @unit_id, @household_since, @child_name, @created_by)
RETURNING id;

-- name: ListChildAlerts :many
-- Of the household that is in the unit today.
SELECT a.id, a.child_name, a.created_at, u.display_name AS created_by_name FROM security.child_alerts a JOIN identity.users u ON u.id = a.created_by
WHERE a.unit_id = @unit_id AND a.ended_at IS NULL AND property.household_since(a.unit_id) = a.household_since
ORDER BY lower(a.child_name);

-- name: GetChildAlert :one
SELECT a.*, un.code AS unit_code, COALESCE(property.household_since(a.unit_id) = a.household_since, false)::boolean AS household_here
FROM security.child_alerts a JOIN property.units un ON un.id = a.unit_id
WHERE a.id = @id AND a.ended_at IS NULL;

-- name: EndChildAlert :exec
UPDATE security.child_alerts SET ended_at = now() WHERE id = @id AND ended_at IS NULL;

-- name: AddChildExit :one
INSERT INTO security.child_exits (tenant_id, society_id, child_alert_id, gate_id, recorded_by)
VALUES (@tenant_id, @society_id, @child_alert_id, @gate_id, @recorded_by)
RETURNING *;

-- name: ListChildExits :many
-- The last ones, for the household only.
SELECT x.child_alert_id, x.left_at, g.name AS gate_name FROM security.child_exits x JOIN security.gates g ON g.id = x.gate_id
WHERE x.child_alert_id = ANY(@child_alert_ids::uuid[]) AND x.left_at > now() - interval '7 days'
ORDER BY x.left_at DESC LIMIT 50;

-- name: MarkLongStays :many
-- Visitors who are inside for longer than their society allows and of whom nobody was told yet. Helpers work all
-- day, and those who were forgotten long ago are left out.
UPDATE security.visits v SET long_stay_told_at = now()
FROM platform.societies s LEFT JOIN security.settings c ON c.society_id = s.id
WHERE s.id = v.society_id AND v.status = 'inside' AND NOT v.overnight AND v.long_stay_told_at IS NULL AND v.kind <> 'helper'
    AND v.entered_at > now() - interval '7 days'
    AND v.entered_at < now() - make_interval(hours => CASE WHEN c.society_id IS NULL THEN @usual_hours::integer ELSE c.long_stay_hours END)
RETURNING v.id, v.tenant_id, v.society_id, v.unit_id, v.household_since;

-- name: StayOvernight :execrows
UPDATE security.visits SET overnight = true WHERE id = @id AND status IN ('waiting', 'approved', 'inside') AND unit_id IS NOT NULL;

-- name: SetVisitParking :execrows
UPDATE security.visits SET parking_place_id = sqlc.narg('parking_place_id')::uuid WHERE id = @id AND status = 'inside';

-- name: ListVisitorParking :many
-- Every place for visitors, with whoever stands there now.
SELECT pk.id, pk.label, v.id AS visit_id, v.visitor_name, v.registration, v.entered_at
FROM property.parking_places pk LEFT JOIN security.visits v ON v.parking_place_id = pk.id AND v.status = 'inside'
WHERE pk.society_id = @society_id AND pk.for_visitors AND pk.status = 'active'
ORDER BY lower(pk.label) LIMIT 500;

-- name: ListParkingPlaces :many
SELECT pk.id, pk.label, pk.for_visitors, pk.unit_id, pk.status, pk.version, u.code AS unit_code
FROM property.parking_places pk LEFT JOIN property.units u ON u.id = pk.unit_id
WHERE pk.society_id = @society_id
    AND (sqlc.narg('only_for')::uuid IS NULL OR pk.status = 'active' AND pk.unit_id = ANY(ARRAY(SELECT h.unit_id FROM property.homes_of(sqlc.narg('only_for')::uuid) h)))
    AND (@search::text = '' OR strpos(lower(pk.label), lower(@search::text)) > 0 OR strpos(lower(u.code::text), lower(@search::text)) > 0)
    AND (lower(pk.label), pk.id) > (lower(@after_label::text), @after_id::uuid)
ORDER BY lower(pk.label), pk.id
LIMIT @row_limit;

-- name: GetParkingPlace :one
SELECT * FROM property.parking_places WHERE id = @id;

-- name: AddParkingPlace :one
INSERT INTO property.parking_places (tenant_id, society_id, label, for_visitors, created_by)
VALUES (@tenant_id, @society_id, @label, @for_visitors, @created_by)
RETURNING id;

-- name: UpdateParkingPlace :execrows
UPDATE property.parking_places SET label = @label, for_visitors = @for_visitors, unit_id = @unit_id, status = @status, version = version + 1
WHERE id = @id AND version = @version;

-- name: ParkingPlaceTaken :one
SELECT EXISTS (SELECT 1 FROM security.visits WHERE parking_place_id = @id::uuid AND status = 'inside');

-- name: FindPlateOfUnit :one
-- Whose vehicle this is, as far as a guard may know.
SELECT v.kind, v.description, u.code AS unit_code, b.name AS building_name,
    COALESCE((SELECT string_agg(h.display_name, ', ' ORDER BY h.display_name) FROM property.unit_hosts h WHERE h.unit_id = u.id), '')::text AS host_names,
    COALESCE((SELECT string_agg(pk.label, ', ' ORDER BY lower(pk.label)) FROM property.parking_places pk
        WHERE pk.unit_id = u.id AND pk.status = 'active'), '')::text AS parking
FROM resident.current_vehicles v
JOIN property.units u ON u.id = v.unit_id
JOIN property.buildings b ON b.id = u.building_id
WHERE v.society_id = @society_id AND v.registration = @registration::text
LIMIT 1;

-- name: FindPlateInside :one
SELECT v.id, v.visitor_name, v.entered_at::timestamptz AS entered_at, u.code AS unit_code, pk.label AS parking_label
FROM security.visits v LEFT JOIN property.units u ON u.id = v.unit_id LEFT JOIN property.parking_places pk ON pk.id = v.parking_place_id
WHERE v.society_id = @society_id AND v.registration = @registration::text AND v.status = 'inside'
ORDER BY v.entered_at DESC LIMIT 1;

-- name: CreateMaterialPass :one
INSERT INTO security.material_passes (tenant_id, society_id, unit_id, household_since, items, carrier_name, registration, leaves_on, back_by,
    status, created_by, asked_gate_id, decided_by, decided_at)
VALUES (@tenant_id, @society_id, @unit_id, @household_since, @items, @carrier_name, @registration, @leaves_on, @back_by,
    @status, @created_by, @asked_gate_id, @decided_by, CASE WHEN sqlc.narg('decided_by')::uuid IS NOT NULL THEN now() END)
RETURNING id;

-- name: GetMaterialPass :one
SELECT m.*, u.code AS unit_code, c.display_name AS created_by_name, d.display_name AS decided_by_name, xg.name AS exit_gate_name, rg.name AS return_gate_name,
    COALESCE(m.unit_id IS NULL OR property.household_since(m.unit_id) = m.household_since, false)::boolean AS household_here
FROM security.material_passes m
LEFT JOIN property.units u ON u.id = m.unit_id
JOIN identity.users c ON c.id = m.created_by
LEFT JOIN identity.users d ON d.id = m.decided_by
LEFT JOIN security.gates xg ON xg.id = m.exit_gate_id
LEFT JOIN security.gates rg ON rg.id = m.return_gate_id
WHERE m.id = @id;

-- name: LockMaterialPass :one
SELECT * FROM security.material_passes WHERE id = @id FOR UPDATE;

-- name: ListMaterialPasses :many
SELECT m.id, m.items, m.carrier_name, m.registration, m.leaves_on, m.back_by, m.status, m.created_at, m.left_at, m.back_at, u.code AS unit_code
FROM security.material_passes m LEFT JOIN property.units u ON u.id = m.unit_id
WHERE m.society_id = @society_id
    AND (sqlc.narg('only_for')::uuid IS NULL OR m.unit_id = ANY(ARRAY(SELECT h.unit_id FROM property.homes_of(sqlc.narg('only_for')::uuid) h)))
    AND (sqlc.narg('only_for')::uuid IS NULL OR EXISTS (SELECT 1 FROM property.homes_of(sqlc.narg('only_for')::uuid) h
        WHERE h.unit_id = m.unit_id AND h.since = m.household_since))
    AND (m.created_at, m.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY m.created_at DESC, m.id DESC
LIMIT @row_limit;

-- name: ListMaterialAtGate :many
-- What may leave today, waits for an answer, or has to come back.
SELECT m.id, m.items, m.carrier_name, m.registration, m.leaves_on, m.back_by, m.status, m.created_at, m.left_at, m.back_at, u.code AS unit_code
FROM security.material_passes m LEFT JOIN property.units u ON u.id = m.unit_id
WHERE m.society_id = @society_id AND (m.status IN ('waiting', 'approved', 'denied') AND m.leaves_on = @today::date AND (m.status <> 'denied' OR m.asked_gate_id IS NOT NULL)
    OR m.status = 'left' AND m.back_by IS NOT NULL)
ORDER BY m.status = 'left', m.created_at DESC LIMIT 200;

-- name: DecideMaterialPass :exec
UPDATE security.material_passes SET status = @status, decided_by = @decided_by::uuid, decided_at = now() WHERE id = @id;

-- name: CancelMaterialPass :exec
UPDATE security.material_passes SET status = 'cancelled' WHERE id = @id;

-- name: MaterialLeaves :exec
UPDATE security.material_passes SET status = 'left', exit_gate_id = @gate_id::uuid, left_by = @left_by::uuid, left_at = now() WHERE id = @id;

-- name: MaterialIsBack :exec
UPDATE security.material_passes SET status = 'back', return_gate_id = @gate_id::uuid, back_noted_by = @noted_by::uuid, back_at = now() WHERE id = @id;

-- name: ListPatrolRoutes :many
SELECT r.*, (SELECT count(*) FROM security.patrol_points pt WHERE pt.route_id = r.id AND pt.removed_at IS NULL) AS point_count
FROM security.patrol_routes r WHERE r.society_id = @society_id AND (@closed_too::boolean OR r.status = 'active') ORDER BY lower(r.name);

-- name: GetPatrolRoute :one
SELECT * FROM security.patrol_routes WHERE id = @id;

-- name: LockPatrolRoute :one
SELECT * FROM security.patrol_routes WHERE id = @id FOR UPDATE;

-- name: AddPatrolRoute :one
INSERT INTO security.patrol_routes (tenant_id, society_id, name, due_minutes, created_by)
VALUES (@tenant_id, @society_id, @name, @due_minutes, @created_by)
RETURNING id;

-- name: UpdatePatrolRoute :execrows
UPDATE security.patrol_routes SET name = @name, due_minutes = @due_minutes, status = @status, due_from = now(), version = version + 1
WHERE id = @id AND version = @version;

-- name: ListPatrolPoints :many
SELECT * FROM security.patrol_points WHERE route_id = @route_id AND removed_at IS NULL ORDER BY position, created_at;

-- name: GetPatrolPoint :one
SELECT * FROM security.patrol_points WHERE id = @id AND removed_at IS NULL;

-- name: FindPatrolPoint :one
SELECT * FROM security.patrol_points WHERE token_hash = @token_hash AND society_id = @society_id AND removed_at IS NULL;

-- name: AddPatrolPoint :one
INSERT INTO security.patrol_points (tenant_id, society_id, route_id, name, position, token_hash)
VALUES (@tenant_id, @society_id, @route_id, @name,
    (SELECT COALESCE(max(pt.position), 0) + 1 FROM security.patrol_points pt WHERE pt.route_id = @route_id AND pt.removed_at IS NULL), @token_hash)
RETURNING id;

-- name: SetPatrolPointCode :exec
UPDATE security.patrol_points SET token_hash = @token_hash WHERE id = @id;

-- name: RemovePatrolPoint :exec
UPDATE security.patrol_points SET removed_at = now() WHERE id = @id AND removed_at IS NULL;

-- name: StartPatrolRound :one
INSERT INTO security.patrol_rounds (tenant_id, society_id, route_id, gate_id, guard_id)
VALUES (@tenant_id, @society_id, @route_id, @gate_id, @guard_id)
RETURNING id;

-- name: GetPatrolRound :one
SELECT pr.*, r.name AS route_name, u.display_name AS guard_name, g.name AS gate_name FROM security.patrol_rounds pr
JOIN security.patrol_routes r ON r.id = pr.route_id
JOIN identity.users u ON u.id = pr.guard_id
JOIN security.gates g ON g.id = pr.gate_id
WHERE pr.id = @id;

-- name: LockPatrolRound :one
SELECT * FROM security.patrol_rounds WHERE id = @id FOR UPDATE;

-- name: GetOpenPatrolRound :one
SELECT id FROM security.patrol_rounds WHERE society_id = @society_id AND guard_id = @guard_id AND ended_at IS NULL;

-- name: ScanPatrolPoint :execrows
INSERT INTO security.patrol_scans (round_id, point_id, tenant_id, society_id) VALUES (@round_id, @point_id, @tenant_id, @society_id)
ON CONFLICT (round_id, point_id) DO NOTHING;

-- name: ListRoundPoints :many
-- The points of the route today, and those that were scanned although they were removed since.
SELECT pt.id, pt.name, s.scanned_at FROM security.patrol_points pt
LEFT JOIN security.patrol_scans s ON s.point_id = pt.id AND s.round_id = @round_id
WHERE pt.route_id = @route_id AND (pt.removed_at IS NULL OR s.scanned_at IS NOT NULL)
ORDER BY pt.position, pt.created_at;

-- name: EndPatrolRound :one
-- Points are those that had to be scanned: the ones of today and the ones that were.
UPDATE security.patrol_rounds pr SET ended_at = now(), note = @note, points = (SELECT count(*) FROM security.patrol_points pt
    WHERE pt.route_id = pr.route_id AND (pt.removed_at IS NULL OR EXISTS (SELECT 1 FROM security.patrol_scans s WHERE s.round_id = pr.id AND s.point_id = pt.id)))
WHERE pr.id = @id
RETURNING pr.*, (SELECT count(*) FROM security.patrol_scans s WHERE s.round_id = pr.id) AS scanned;

-- name: ListPatrolRounds :many
SELECT pr.id, pr.started_at, pr.ended_at, pr.points, pr.note, r.name AS route_name, u.display_name AS guard_name,
    (SELECT count(*) FROM security.patrol_scans s WHERE s.round_id = pr.id) AS scanned
FROM security.patrol_rounds pr
JOIN security.patrol_routes r ON r.id = pr.route_id
JOIN identity.users u ON u.id = pr.guard_id
WHERE pr.society_id = @society_id AND (pr.started_at, pr.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY pr.started_at DESC, pr.id DESC
LIMIT @row_limit;

-- name: ListPatrolMisses :many
SELECT m.id, m.due_at, r.name AS route_name FROM security.patrol_misses m JOIN security.patrol_routes r ON r.id = m.route_id
WHERE m.society_id = @society_id AND m.due_at > now() - interval '14 days'
ORDER BY m.due_at DESC LIMIT 100;

-- name: FindMissedRounds :many
-- Rounds that were due at least half an hour ago and that nobody began within half an hour of that time.
INSERT INTO security.patrol_misses (tenant_id, society_id, route_id, due_at)
SELECT r.tenant_id, r.society_id, r.id, d.due_at
FROM security.patrol_routes r
JOIN platform.societies s ON s.id = r.society_id
CROSS JOIN LATERAL unnest(r.due_minutes) AS m (minute)
CROSS JOIN LATERAL (VALUES (0), (1)) AS back (days)
CROSS JOIN LATERAL (SELECT ((now() AT TIME ZONE s.timezone)::date - back.days + make_interval(mins => m.minute)) AT TIME ZONE s.timezone AS due_at) d
WHERE r.status = 'active' AND d.due_at <= now() - interval '30 minutes' AND d.due_at > now() - interval '3 hours' AND d.due_at >= r.due_from
    AND EXISTS (SELECT 1 FROM security.patrol_points pt WHERE pt.route_id = r.id AND pt.removed_at IS NULL)
    AND NOT EXISTS (SELECT 1 FROM security.patrol_rounds pr WHERE pr.route_id = r.id
        AND pr.started_at BETWEEN d.due_at - interval '30 minutes' AND d.due_at + interval '30 minutes')
ON CONFLICT (route_id, due_at) DO NOTHING
RETURNING *;
