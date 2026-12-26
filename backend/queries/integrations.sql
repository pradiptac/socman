-- name: AddConnectedDevice :one
INSERT INTO integrations.devices (tenant_id, society_id, kind, name, gate_id, place, direction, opens_id, pairing_hash, pairing_until, created_by)
VALUES (@tenant_id, @society_id, @kind, @name, @gate_id, @place, @direction, @opens_id, @pairing_hash, @pairing_until, @created_by)
RETURNING id;

-- name: GetConnectedDevice :one
SELECT sqlc.embed(d), g.name AS gate_name, b.name AS opens_name, u.display_name AS created_by_name
FROM integrations.devices d
JOIN identity.users u ON u.id = d.created_by
LEFT JOIN security.gates g ON g.id = d.gate_id
LEFT JOIN integrations.devices b ON b.id = d.opens_id
WHERE d.id = @id AND d.removed_at IS NULL;

-- name: ListConnectedDevices :many
SELECT sqlc.embed(d), g.name AS gate_name, b.name AS opens_name, u.display_name AS created_by_name
FROM integrations.devices d
JOIN identity.users u ON u.id = d.created_by
LEFT JOIN security.gates g ON g.id = d.gate_id
LEFT JOIN integrations.devices b ON b.id = d.opens_id
WHERE d.society_id = @society_id AND d.removed_at IS NULL AND d.kind = ANY(@kinds::text[])
ORDER BY lower(d.name);

-- name: LockConnectedDevice :one
-- Its events wait for each other, and none of them slips past its removal.
SELECT * FROM integrations.devices WHERE id = @id FOR NO KEY UPDATE;

-- name: UpdateConnectedDevice :execrows
UPDATE integrations.devices SET name = @name, place = @place, direction = @direction, opens_id = @opens_id, version = version + 1
WHERE id = @id AND version = @version AND removed_at IS NULL;

-- name: SetPairingCode :exec
UPDATE integrations.devices SET pairing_hash = @pairing_hash::bytea, pairing_until = @pairing_until::timestamptz WHERE id = @id AND removed_at IS NULL;

-- name: RemoveConnectedDevice :exec
UPDATE integrations.devices SET removed_at = now(), removed_by = @removed_by::uuid, pairing_hash = NULL, pairing_until = NULL WHERE id = @id AND removed_at IS NULL;

-- name: ReleaseBarrier :exec
-- Its readers go on, and the guard opens.
UPDATE integrations.devices SET opens_id = NULL, version = version + 1 WHERE opens_id = @barrier_id::uuid AND removed_at IS NULL;

-- name: FindDeviceByPairingCode :one
SELECT d.* FROM integrations.devices d
JOIN platform.societies s ON s.id = d.society_id AND s.status IN ('onboarding', 'active')
JOIN platform.tenants t ON t.id = d.tenant_id AND t.status = 'active'
WHERE d.pairing_hash = @pairing_hash::bytea AND d.pairing_until > now() AND d.removed_at IS NULL
FOR NO KEY UPDATE OF d;

-- name: PairDevice :exec
UPDATE integrations.devices SET public_key = @public_key::bytea, paired_at = now(), last_seen_at = now(), silent_since = NULL,
    fault = NULL, fault_since = NULL, pairing_hash = NULL, pairing_until = NULL
WHERE id = @id;

-- name: IdentifyDevice :one
-- Whose key a message has to be signed with, for devices that are connected and in use.
SELECT d.id, d.tenant_id, d.society_id, d.public_key, (s.status IN ('onboarding', 'active') AND t.status = 'active')::boolean AS active
FROM integrations.devices d
JOIN platform.societies s ON s.id = d.society_id
JOIN platform.tenants t ON t.id = d.tenant_id
WHERE d.id = @id AND d.removed_at IS NULL AND d.public_key IS NOT NULL;

-- name: HearDevice :exec
UPDATE integrations.devices SET last_seen_at = now(), silent_since = NULL, fault = sqlc.narg('fault')::text,
    fault_since = CASE WHEN sqlc.narg('fault')::text IS NULL THEN NULL WHEN fault = sqlc.narg('fault')::text THEN fault_since ELSE now() END,
    fault_told_at = CASE WHEN @tell::boolean THEN now() ELSE fault_told_at END
WHERE id = @id;

-- name: MarkSilentDevices :many
-- Those that have just been silent for too long. Each is returned once until it answers again.
UPDATE integrations.devices d SET silent_since = d.last_seen_at
FROM platform.societies s, platform.tenants t
WHERE s.id = d.society_id AND t.id = d.tenant_id AND s.status IN ('onboarding', 'active') AND t.status = 'active'
    AND d.removed_at IS NULL AND d.public_key IS NOT NULL AND d.silent_since IS NULL AND d.last_seen_at < @heard_before::timestamptz
RETURNING d.*;

-- name: CountRecentDeviceEvents :one
SELECT count(*) FROM integrations.device_events WHERE device_id = @device_id AND received_at > @since::timestamptz;

-- name: GetStoredDeviceEvent :one
SELECT * FROM integrations.device_events WHERE device_id = @device_id AND event_id = @event_id;

-- name: JustLetThrough :one
-- Whether this device let the same card or code through a moment ago.
SELECT EXISTS (SELECT 1 FROM integrations.device_events e LEFT JOIN security.visits v ON v.id = e.visit_id
    WHERE e.device_id = @device_id AND e.outcome IN ('let_in', 'let_out', 'let_through') AND e.received_at > @since::timestamptz
        AND (e.card_id = sqlc.narg('card_id')::uuid OR v.pass_id = sqlc.narg('pass_id')::uuid OR v.helper_id = sqlc.narg('helper_id')::uuid));

-- name: AddDeviceEvent :one
INSERT INTO integrations.device_events (tenant_id, society_id, device_id, event_id, kind, outcome, reason, visit_id, card_id, vehicle_id,
    pass_id, employee_id, note, happened_at)
VALUES (@tenant_id, @society_id, @device_id, @event_id, @kind, @outcome, @reason, @visit_id, @card_id, @vehicle_id,
    @pass_id, @employee_id, @note, @happened_at)
RETURNING id;

-- name: ListDeviceEvents :many
SELECT e.id, e.kind, e.outcome, e.reason, e.note, e.happened_at, e.received_at, v.visitor_name, vu.code AS visit_unit,
    r.display_name AS card_holder, cu.code AS card_unit, c.ending AS card_ending, w.registration, wu.code AS vehicle_unit,
    p.visitor_name AS expected_name, p.registration AS expected_registration, pu.code AS expected_unit, m.name AS employee_name
FROM integrations.device_events e
LEFT JOIN security.visits v ON v.id = e.visit_id
LEFT JOIN property.units vu ON vu.id = v.unit_id
LEFT JOIN security.access_cards c ON c.id = e.card_id
LEFT JOIN resident.residents r ON r.id = c.resident_id
LEFT JOIN property.units cu ON cu.id = c.unit_id
LEFT JOIN resident.vehicles w ON w.id = e.vehicle_id
LEFT JOIN property.units wu ON wu.id = w.unit_id
LEFT JOIN security.passes p ON p.id = e.pass_id
LEFT JOIN property.units pu ON pu.id = p.unit_id
LEFT JOIN hr.employees m ON m.id = e.employee_id
WHERE e.device_id = @device_id AND (e.received_at, e.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY e.received_at DESC, e.id DESC
LIMIT @row_limit;

-- name: ListRecentGateEvents :many
-- What the devices of a gate noticed in the last minutes, for the guard who stands there.
SELECT e.id, d.name AS device_name, e.kind, e.outcome, e.reason, e.received_at, v.visitor_name, vu.code AS visit_unit,
    r.display_name AS card_holder, cu.code AS card_unit, w.registration, wu.code AS vehicle_unit,
    p.visitor_name AS expected_name, p.registration AS expected_registration, pu.code AS expected_unit
FROM integrations.device_events e
JOIN integrations.devices d ON d.id = e.device_id
LEFT JOIN security.visits v ON v.id = e.visit_id
LEFT JOIN property.units vu ON vu.id = v.unit_id
LEFT JOIN security.access_cards c ON c.id = e.card_id
LEFT JOIN resident.residents r ON r.id = c.resident_id
LEFT JOIN property.units cu ON cu.id = c.unit_id
LEFT JOIN resident.vehicles w ON w.id = e.vehicle_id
LEFT JOIN property.units wu ON wu.id = w.unit_id
LEFT JOIN security.passes p ON p.id = e.pass_id
LEFT JOIN property.units pu ON pu.id = p.unit_id
WHERE d.gate_id = @gate_id::uuid AND d.removed_at IS NULL AND e.kind IN ('code', 'card', 'plate') AND e.outcome <> 'ignored'
    AND e.received_at > @since::timestamptz
ORDER BY e.received_at DESC, e.id DESC
LIMIT 8;

-- name: AddDeviceCommand :one
INSERT INTO integrations.device_commands (tenant_id, society_id, device_id, action, requested_by, event_id, expires_at)
VALUES (@tenant_id, @society_id, @device_id, @action, @requested_by, @event_id, @expires_at)
RETURNING id;

-- name: ListOpenCommands :many
-- What the device still has to do. It is told again until it answers or the time is over.
SELECT c.* FROM integrations.device_commands c JOIN integrations.devices d ON d.id = c.device_id AND d.removed_at IS NULL
WHERE c.device_id = @device_id AND c.expires_at > now()
    AND NOT EXISTS (SELECT 1 FROM integrations.device_command_results r WHERE r.command_id = c.id)
ORDER BY c.created_at;

-- name: AnswerDeviceCommand :execrows
-- Only for commands of the device itself. A repeated answer changes nothing.
INSERT INTO integrations.device_command_results (command_id, tenant_id, society_id, outcome, reason, happened_at)
SELECT c.id, c.tenant_id, c.society_id, @outcome, sqlc.narg('reason')::text, @happened_at FROM integrations.device_commands c
WHERE c.id = @command_id AND c.device_id = @device_id
ON CONFLICT (command_id) DO NOTHING;

-- name: ListDeviceCommands :many
SELECT c.id, c.created_at, c.expires_at, u.display_name AS requested_by_name, s.name AS reader_name, r.outcome, r.reason, r.received_at AS answered_at
FROM integrations.device_commands c
LEFT JOIN identity.users u ON u.id = c.requested_by
LEFT JOIN integrations.device_events e ON e.id = c.event_id
LEFT JOIN integrations.devices s ON s.id = e.device_id
LEFT JOIN integrations.device_command_results r ON r.command_id = c.id
WHERE c.device_id = @device_id AND (c.created_at, c.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY c.created_at DESC, c.id DESC
LIMIT @row_limit;

-- name: ListBarriers :many
-- The barriers of a gate with the last time that someone wanted each of them open.
SELECT sqlc.embed(d), c.id AS command_id, c.created_at AS asked_at, c.expires_at, r.outcome, r.reason
FROM integrations.devices d
LEFT JOIN integrations.device_commands c ON c.id = (SELECT l.id FROM integrations.device_commands l
    WHERE l.device_id = d.id ORDER BY l.created_at DESC, l.id DESC LIMIT 1)
LEFT JOIN integrations.device_command_results r ON r.command_id = c.id
WHERE d.gate_id = @gate_id::uuid AND d.kind = 'barrier' AND d.removed_at IS NULL
ORDER BY lower(d.name);
