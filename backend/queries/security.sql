-- name: ListGates :many
SELECT g.*, b.name AS building_name FROM security.gates g LEFT JOIN property.buildings b ON b.id = g.building_id
WHERE g.society_id = @society_id ORDER BY g.building_id IS NOT NULL, lower(g.name);

-- name: GetGate :one
SELECT * FROM security.gates WHERE id = @id;

-- name: LockGate :one
SELECT * FROM security.gates WHERE id = @id FOR UPDATE;

-- name: CreateGate :one
INSERT INTO security.gates (tenant_id, society_id, name, building_id) VALUES (@tenant_id, @society_id, @name, @building_id) RETURNING id;

-- name: UpdateGate :execrows
UPDATE security.gates SET name = @name, status = @status, building_id = @building_id, version = version + 1 WHERE id = @id AND version = @version;

-- name: StartShift :one
INSERT INTO security.shifts (tenant_id, society_id, gate_id, user_id)
VALUES (@tenant_id, @society_id, @gate_id, @user_id)
RETURNING *;

-- name: GetOpenShift :one
SELECT sh.*, g.name AS gate_name, g.building_id FROM security.shifts sh JOIN security.gates g ON g.id = sh.gate_id
WHERE sh.society_id = @society_id AND sh.user_id = @user_id AND sh.ended_at IS NULL;

-- name: CountOpenShifts :one
SELECT count(*) FROM security.shifts WHERE gate_id = @gate_id AND ended_at IS NULL;

-- name: GetShift :one
SELECT * FROM security.shifts WHERE id = @id;

-- name: EndShift :execrows
UPDATE security.shifts SET ended_at = now(), ended_by = @ended_by, handover_note = @handover_note
WHERE id = @id AND ended_at IS NULL;

-- name: LastHandover :one
SELECT sh.handover_note, sh.ended_at, u.display_name FROM security.shifts sh JOIN identity.users u ON u.id = sh.user_id
WHERE sh.gate_id = @gate_id AND sh.ended_at IS NOT NULL
ORDER BY sh.ended_at DESC LIMIT 1;

-- name: ListShifts :many
SELECT sh.*, g.name AS gate_name, u.display_name FROM security.shifts sh
JOIN security.gates g ON g.id = sh.gate_id
JOIN identity.users u ON u.id = sh.user_id
WHERE sh.society_id = @society_id AND (sh.started_at, sh.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY sh.started_at DESC, sh.id DESC
LIMIT @row_limit;

-- name: ListHosts :many
SELECT h.unit_id, h.resident_id, h.user_id, h.display_name, h.since,
    (r.phone IS NOT NULL AND EXISTS (SELECT 1 FROM resident.consents c
        WHERE c.resident_id = h.resident_id AND c.withdrawn_at IS NULL AND c.purpose = 'gate_calls'))::boolean AS can_call
FROM property.unit_hosts h JOIN resident.residents r ON r.id = h.resident_id
WHERE h.unit_id = ANY(@unit_ids::uuid[])
ORDER BY h.display_name;

-- name: GetHostPhone :one
-- Of the first person of the household who agreed that the gate may phone them.
SELECT h.resident_id, h.display_name, r.phone::text AS phone
FROM property.unit_hosts h JOIN resident.residents r ON r.id = h.resident_id
WHERE h.unit_id = @unit_id AND r.phone IS NOT NULL AND EXISTS (SELECT 1 FROM resident.consents c
    WHERE c.resident_id = h.resident_id AND c.withdrawn_at IS NULL AND c.purpose = 'gate_calls')
ORDER BY h.display_name LIMIT 1;

-- name: FindGateUnits :many
-- What a guard may know of the people who live here: their names and their units.
SELECT u.id, u.code, b.name AS building_name,
    COALESCE((SELECT string_agg(h.display_name, ', ' ORDER BY h.display_name) FROM property.unit_hosts h
        WHERE h.unit_id = u.id), '')::text AS host_names
FROM property.units u JOIN property.buildings b ON b.id = u.building_id
WHERE u.society_id = @society_id AND u.status = 'active'
    AND (strpos(lower(u.code::text), lower(@search::text)) > 0
        OR u.id = ANY(ARRAY(SELECT h.unit_id FROM property.unit_hosts h WHERE h.society_id = @society_id AND strpos(lower(h.display_name), lower(@search::text)) > 0)))
ORDER BY lower(u.code::text) = lower(@search::text) DESC, u.code
LIMIT 20;

-- name: CreatePass :one
INSERT INTO security.passes (tenant_id, society_id, unit_id, household_since, visitor_name, purpose, party_size,
    registration, phone_sealed, phone_hash, single_use, first_day, last_day, weekdays, from_minute, until_minute, overnight, daily_code, work_id, created_by)
VALUES (@tenant_id, @society_id, @unit_id, @household_since, @visitor_name, @purpose, @party_size,
    @registration, @phone_sealed, @phone_hash, @single_use, @first_day, @last_day, @weekdays, @from_minute, @until_minute, @overnight, @daily_code, sqlc.narg('work_id'), @created_by)
RETURNING id;

-- name: GetPass :one
SELECT ps.*, u.code AS unit_code, c.display_name AS created_by_name,
    (ps.single_use AND security.pass_used(ps.id))::boolean AS used,
    (CASE WHEN ps.work_id IS NULL THEN COALESCE(property.household_since(ps.unit_id) = ps.household_since, false)
        ELSE security.work_goes_on(ps.unit_id, ps.household_since, ps.created_by) END)::boolean AS household_here
FROM security.passes ps
JOIN property.units u ON u.id = ps.unit_id
JOIN identity.users c ON c.id = ps.created_by
WHERE ps.id = @id;

-- name: LockPassOfVisit :exec
-- Before the visit itself, in the same order as somebody who shows the code.
SELECT 1 FROM security.passes WHERE id = (SELECT v.pass_id FROM security.visits v WHERE v.id = @id) FOR UPDATE;

-- name: LockPass :one
-- Two guards with the same pass take turns.
SELECT id FROM security.passes WHERE id = @id FOR UPDATE;

-- name: ListPasses :many
-- With only_for, those of the household that this login belongs to today. Who lives in a home now is asked once for each home.
WITH page AS MATERIALIZED (
    SELECT ps.*
    FROM security.passes ps
    WHERE ps.society_id = @society_id
        AND (sqlc.narg('only_for')::uuid IS NULL OR ps.unit_id = ANY(ARRAY(SELECT h.unit_id FROM property.homes_of(sqlc.narg('only_for')::uuid) h)))
        AND (sqlc.narg('only_for')::uuid IS NULL OR EXISTS (SELECT 1 FROM property.homes_of(sqlc.narg('only_for')::uuid) h
            WHERE h.unit_id = ps.unit_id AND h.since = ps.household_since))
        AND (ps.created_at, ps.id) < (@before_at::timestamptz, @before_id::uuid)
    ORDER BY ps.created_at DESC, ps.id DESC
    LIMIT @row_limit
), lived AS MATERIALIZED (
    SELECT d.unit_id, property.household_since(d.unit_id) AS since FROM (SELECT DISTINCT unit_id FROM page) d
)
SELECT ps.id, ps.unit_id, u.code AS unit_code, ps.visitor_name, ps.purpose, ps.party_size, ps.registration, ps.single_use,
    ps.first_day, ps.last_day, ps.weekdays, ps.from_minute, ps.until_minute, ps.overnight, ps.daily_code, ps.work_id, ps.created_at, ps.revoked_at,
    c.display_name AS created_by_name,
    (ps.single_use AND CASE WHEN EXISTS (SELECT 1 FROM security.pass_people x WHERE x.pass_id = ps.id) THEN security.pass_used(ps.id)
        ELSE EXISTS (SELECT 1 FROM security.visits v WHERE v.pass_id = ps.id AND v.entered_at IS NOT NULL) END)::boolean AS used,
    (CASE WHEN ps.work_id IS NULL THEN COALESCE(l.since = ps.household_since, false)
        ELSE security.work_goes_on(ps.unit_id, ps.household_since, ps.created_by) END)::boolean AS household_here
FROM page ps
JOIN lived l ON l.unit_id = ps.unit_id
JOIN property.units u ON u.id = ps.unit_id
JOIN identity.users c ON c.id = ps.created_by
ORDER BY ps.created_at DESC, ps.id DESC;

-- name: RevokePass :execrows
UPDATE security.passes SET revoked_at = now(), revoked_by = @revoked_by::uuid WHERE id = @id AND revoked_at IS NULL;

-- name: AddCredential :exec
INSERT INTO security.credentials (tenant_id, society_id, pass_id, helper_id, token_hash, code_hash, daily)
VALUES (@tenant_id, @society_id, @pass_id, @helper_id, @token_hash, @code_hash, @daily);

-- name: ReplaceCredentials :exec
UPDATE security.credentials SET replaced_at = now()
WHERE replaced_at IS NULL AND (pass_id = sqlc.narg('pass_id')::uuid OR helper_id = sqlc.narg('helper_id')::uuid);

-- name: CodeInUse :one
-- Counts the codes of today and later too, from passes with a new code each day.
SELECT (EXISTS (SELECT 1 FROM security.credentials c
    WHERE c.society_id = @society_id AND c.code_hash = @code_hash AND c.replaced_at IS NULL)
    OR EXISTS (SELECT 1 FROM security.day_codes d WHERE d.society_id = @society_id AND d.code_hash = @code_hash AND d.day >= @today::date))::boolean;

-- name: FindCredential :one
-- What a code stands for. The code of another day is old: it can still be used to leave. The link to the codes of a pass is no code.
SELECT sqlc.embed(c), false::boolean AS old FROM security.credentials c
WHERE c.society_id = @society_id AND c.replaced_at IS NULL AND NOT c.daily AND (c.token_hash = @token_hash OR c.code_hash = @code_hash)
UNION ALL
SELECT sqlc.embed(c), (d.day <> @today::date)::boolean AS old FROM security.day_codes d JOIN security.credentials c ON c.id = d.credential_id AND c.replaced_at IS NULL
WHERE d.society_id = @society_id AND (d.token_hash = @token_hash OR d.code_hash = @code_hash AND d.day BETWEEN @today::date - 1 AND @today::date)
ORDER BY old LIMIT 1;

-- name: ListDayCodes :many
SELECT * FROM security.day_codes WHERE credential_id = ANY(@credential_ids::uuid[]) AND day = ANY(@days::date[]);

-- name: AddDayCode :execrows
INSERT INTO security.day_codes (credential_id, day, tenant_id, society_id, attempt, token_hash, code_hash)
VALUES (@credential_id, @day, @tenant_id, @society_id, @attempt, @token_hash, @code_hash) ON CONFLICT DO NOTHING;

-- name: DropOldDayCodes :exec
-- Runs across all customers. Nobody can come in or leave with them any more.
DELETE FROM security.day_codes WHERE day < current_date - 7;

-- name: FindDailyPass :one
-- Only for a society that is in use and has the gate.
SELECT c.id AS credential_id, c.pass_id::uuid AS pass_id, c.tenant_id, c.society_id, s.name AS society_name, s.timezone FROM security.credentials c
JOIN platform.societies s ON s.id = c.society_id AND s.status IN ('onboarding', 'active')
JOIN platform.tenants t ON t.id = c.tenant_id AND t.status = 'active'
JOIN platform.subscription_entitlements e ON e.tenant_id = c.tenant_id AND e.module = 'gate' AND e.access = 'full'
WHERE c.token_hash = @token_hash::bytea AND c.daily AND c.replaced_at IS NULL;

-- name: GetCredential :one
SELECT * FROM security.credentials WHERE id = @id;

-- name: CreateVisit :one
INSERT INTO security.visits (tenant_id, society_id, kind, pass_id, helper_id, unit_id, household_since, visitor_name,
    purpose, party_size, registration, phone_sealed, phone_hash, status, answer_by, entered_at, entry_gate_id, overnight, created_by, reader_id, created_at)
VALUES (@tenant_id, @society_id, @kind, @pass_id, @helper_id, @unit_id, @household_since, @visitor_name,
    @purpose, @party_size, @registration, @phone_sealed, @phone_hash, @status, @answer_by, @entered_at, @entry_gate_id,
    @overnight, @created_by, @reader_id, COALESCE(sqlc.narg('entered_at')::timestamptz, now()))
RETURNING id;

-- name: GetVisit :one
SELECT v.*, u.code AS unit_code, eg.name AS entry_gate_name, xg.name AS exit_gate_name, pk.label AS parking_label,
    COALESCE(v.unit_id IS NULL OR property.household_since(v.unit_id) = v.household_since, false)::boolean AS household_here
FROM security.visits v
LEFT JOIN property.units u ON u.id = v.unit_id
LEFT JOIN security.gates eg ON eg.id = v.entry_gate_id
LEFT JOIN security.gates xg ON xg.id = v.exit_gate_id
LEFT JOIN property.parking_places pk ON pk.id = v.parking_place_id
WHERE v.id = @id;

-- name: LockVisit :one
SELECT * FROM security.visits WHERE id = @id FOR UPDATE;

-- name: FindOpenVisit :one
-- Of someone who came in with this pass or card and has not left.
SELECT v.*, g.name AS gate_name FROM security.visits v JOIN security.gates g ON g.id = v.entry_gate_id
WHERE v.status = 'inside' AND (v.pass_id = sqlc.narg('pass_id')::uuid OR v.helper_id = sqlc.narg('helper_id')::uuid)
ORDER BY v.entered_at DESC LIMIT 1;

-- name: AnswerVisit :exec
UPDATE security.visits SET status = @status, answered_at = now(), answered_by = @answered_by::uuid WHERE id = @id;

-- name: EnterVisit :exec
UPDATE security.visits SET status = 'inside', entered_at = now(), entry_gate_id = @gate_id::uuid,
    registration = @registration, party_size = @party_size
WHERE id = @id;

-- name: TurnAwayVisit :exec
UPDATE security.visits SET status = 'turned_away' WHERE id = @id;

-- name: LeaveVisit :execrows
-- A trigger lets those of a group who are still inside leave with it.
UPDATE security.visits SET status = 'left', left_at = GREATEST(@left_at::timestamptz, entered_at), exit_gate_id = @gate_id::uuid
WHERE id = @id AND status = 'inside';

-- name: ListDeskVisits :many
-- Who is waiting and who is inside, at whichever gate they came. Of a group, those who are still inside.
SELECT v.id, v.kind, v.visitor_name, v.purpose, COALESCE((SELECT count(*)::integer FROM security.visit_people vp WHERE vp.visit_id = v.id AND vp.left_at IS NULL HAVING count(*) > 0), v.party_size)::integer AS party_size, v.registration, v.status, v.answer_by, v.created_at,
    v.entered_at, v.unit_id, v.helper_id, u.code AS unit_code, u.building_id, g.name AS entry_gate_name, pk.label AS parking_label,
    (v.long_stay_told_at IS NOT NULL AND NOT v.overnight)::boolean AS too_long
FROM security.visits v
LEFT JOIN property.units u ON u.id = v.unit_id
LEFT JOIN security.gates g ON g.id = v.entry_gate_id
LEFT JOIN property.parking_places pk ON pk.id = v.parking_place_id
WHERE v.society_id = @society_id
    AND (v.status = 'inside' OR v.status IN ('waiting', 'approved', 'denied') AND v.created_at > @since::timestamptz)
ORDER BY v.status = 'inside', v.created_at DESC
LIMIT 500;

-- name: ListVisits :many
SELECT v.id, v.kind, v.visitor_name, v.purpose, v.party_size, v.registration, v.status, v.answer_by, v.created_at,
    v.entered_at, v.left_at, v.unit_id, u.code AS unit_code, eg.name AS entry_gate_name, xg.name AS exit_gate_name,
    (v.long_stay_told_at IS NOT NULL AND NOT v.overnight)::boolean AS too_long
FROM security.visits v
LEFT JOIN property.units u ON u.id = v.unit_id
LEFT JOIN security.gates eg ON eg.id = v.entry_gate_id
LEFT JOIN security.gates xg ON xg.id = v.exit_gate_id
WHERE v.society_id = @society_id
    AND (NOT @waiting::boolean OR v.status = 'waiting' AND v.created_at > @since::timestamptz)
    AND (NOT @too_long::boolean OR v.status = 'inside' AND v.long_stay_told_at IS NOT NULL AND NOT v.overnight)
    AND (v.created_at, v.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY v.created_at DESC, v.id DESC
LIMIT @row_limit;

-- name: ListHouseholdVisits :many
-- Those of the households to which this login belongs today. ListVisits is for the whole society: one query for both
-- would be planned anew each time, which takes longer than answering it.
SELECT v.id, v.kind, v.visitor_name, v.purpose, v.party_size, v.registration, v.status, v.answer_by, v.created_at,
    v.entered_at, v.left_at, v.unit_id, u.code AS unit_code, eg.name AS entry_gate_name, xg.name AS exit_gate_name,
    (v.long_stay_told_at IS NOT NULL AND NOT v.overnight)::boolean AS too_long
FROM property.homes_of(@user_id::uuid) h
JOIN security.visits v ON v.unit_id = h.unit_id AND v.household_since = h.since
LEFT JOIN property.units u ON u.id = v.unit_id
LEFT JOIN security.gates eg ON eg.id = v.entry_gate_id
LEFT JOIN security.gates xg ON xg.id = v.exit_gate_id
WHERE v.society_id = @society_id
    AND (NOT @waiting::boolean OR v.status = 'waiting' AND v.created_at > @since::timestamptz)
    AND (NOT @too_long::boolean OR v.status = 'inside' AND v.long_stay_told_at IS NOT NULL AND NOT v.overnight)
    AND (v.created_at, v.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY v.created_at DESC, v.id DESC
LIMIT @row_limit;

-- name: ListHelperVisits :many
SELECT v.id, v.entered_at::timestamptz AS entered_at, v.left_at FROM security.visits v
WHERE v.helper_id = @helper_id::uuid AND v.entered_at >= @since::timestamptz
ORDER BY v.entered_at DESC LIMIT 200;

-- name: AddGateEvent :one
INSERT INTO security.gate_events (tenant_id, society_id, visit_id, gate_id, kind, actor_id, reader_id, reason, flag, occurred_at,
    device_id, device_event_id, device_time)
VALUES (@tenant_id, @society_id, @visit_id, @gate_id, @kind, @actor_id, @reader_id, @reason, @flag,
    COALESCE(sqlc.narg('occurred_at')::timestamptz, now()), @device_id, @device_event_id, @device_time)
RETURNING id;

-- name: GetDeviceEvent :one
SELECT * FROM security.gate_events WHERE device_id = @device_id::uuid AND device_event_id = @device_event_id::uuid;

-- name: GetGateEvent :one
SELECT * FROM security.gate_events WHERE id = @id;

-- name: CountUnknownCodes :one
SELECT count(*) FROM security.gate_events
WHERE actor_id = @actor_id AND kind = 'refused' AND reason IN ('unknown', 'old') AND occurred_at > @since::timestamptz;

-- name: ListGateEvents :many
-- With to_review, only what a supervisor has not looked at yet.
SELECT e.id, e.kind, e.reason, e.flag, e.occurred_at, e.received_at, e.visit_id, v.visitor_name, u.code AS unit_code,
    g.name AS gate_name, COALESCE(a.display_name, rd.name, '')::text AS actor_name, d.name AS device_name, e.device_time,
    r.note AS review_note, r.reviewed_at, ru.display_name AS reviewed_by_name
FROM security.gate_events e
LEFT JOIN identity.users a ON a.id = e.actor_id
LEFT JOIN integrations.devices rd ON rd.id = e.reader_id
LEFT JOIN security.gates g ON g.id = e.gate_id
LEFT JOIN security.visits v ON v.id = e.visit_id
LEFT JOIN property.units u ON u.id = v.unit_id
LEFT JOIN security.devices d ON d.id = e.device_id
LEFT JOIN security.event_reviews r ON r.event_id = e.id
LEFT JOIN identity.users ru ON ru.id = r.reviewed_by
WHERE e.society_id = @society_id AND (NOT @to_review::boolean OR e.flag IS NOT NULL AND r.event_id IS NULL)
    AND (e.occurred_at, e.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY e.occurred_at DESC, e.id DESC
LIMIT @row_limit;

-- name: ListVisitEvents :many
SELECT e.id, e.kind, e.reason, e.flag, e.occurred_at, e.device_id, g.name AS gate_name, COALESCE(a.display_name, rd.name, '')::text AS actor_name
FROM security.gate_events e
LEFT JOIN identity.users a ON a.id = e.actor_id
LEFT JOIN integrations.devices rd ON rd.id = e.reader_id
LEFT JOIN security.gates g ON g.id = e.gate_id
WHERE e.visit_id = @visit_id::uuid
ORDER BY e.occurred_at, e.received_at, e.id;

-- name: ReviewGateEvent :execrows
INSERT INTO security.event_reviews (event_id, tenant_id, society_id, note, reviewed_by)
VALUES (@event_id, @tenant_id, @society_id, @note, @reviewed_by)
ON CONFLICT (event_id) DO NOTHING;

-- name: ListBlocklist :many
SELECT b.*, u.display_name AS created_by_name FROM security.blocklist b JOIN identity.users u ON u.id = b.created_by
WHERE b.society_id = @society_id AND b.removed_at IS NULL
ORDER BY b.created_at DESC;

-- name: GetBlocklistEntry :one
SELECT * FROM security.blocklist WHERE id = @id AND removed_at IS NULL;

-- name: AddBlocklistEntry :one
INSERT INTO security.blocklist (tenant_id, society_id, name, phone_sealed, phone_hash, registration, reason, created_by)
VALUES (@tenant_id, @society_id, @name, @phone_sealed, @phone_hash, @registration, @reason, @created_by)
RETURNING id;

-- name: RemoveBlocklistEntry :exec
UPDATE security.blocklist SET removed_at = now() WHERE id = @id AND removed_at IS NULL;

-- name: IsBlocked :one
SELECT EXISTS (SELECT 1 FROM security.blocklist WHERE society_id = @society_id AND removed_at IS NULL
    AND (phone_hash = sqlc.narg('phone_hash')::bytea OR registration = sqlc.narg('registration')::text)) AS blocked;

-- name: CreateHelper :one
INSERT INTO security.helpers (tenant_id, society_id, name, kind, phone_sealed, phone_hash, created_by)
VALUES (@tenant_id, @society_id, @name, @kind, @phone_sealed, @phone_hash, @created_by)
RETURNING id;

-- name: FindHelperByPhone :one
SELECT * FROM security.helpers WHERE society_id = @society_id AND phone_hash = @phone_hash::bytea
ORDER BY created_at LIMIT 1;

-- name: GetHelper :one
SELECT * FROM security.helpers WHERE id = @id;

-- name: LockHelper :one
SELECT * FROM security.helpers WHERE id = @id FOR UPDATE;

-- name: BlockHelper :exec
UPDATE security.helpers SET blocked_at = CASE WHEN sqlc.narg('reason')::text IS NULL THEN NULL ELSE now() END,
    blocked_reason = sqlc.narg('reason')::text
WHERE id = @id;

-- name: ListHelpers :many
-- With only_for, those who work for the household that this login belongs to today.
SELECT h.id, h.name, h.kind, h.created_at, h.blocked_at,
    COALESCE((SELECT v.entered_at FROM security.visits v WHERE v.helper_id = h.id AND v.status = 'inside'
        ORDER BY v.entered_at DESC LIMIT 1), 'epoch')::timestamptz AS inside_since
FROM security.helpers h
WHERE h.society_id = @society_id
    AND (sqlc.narg('only_for')::uuid IS NULL OR EXISTS (SELECT 1 FROM security.current_engagements e
        JOIN property.homes_of(sqlc.narg('only_for')::uuid) uh ON uh.unit_id = e.unit_id AND uh.since = e.household_since
        WHERE e.helper_id = h.id))
    AND (h.created_at, h.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY h.created_at DESC, h.id DESC
LIMIT @row_limit;

-- name: Engage :one
INSERT INTO security.helper_engagements (tenant_id, society_id, helper_id, unit_id, household_since, created_by, created_at)
VALUES (@tenant_id, @society_id, @helper_id, @unit_id, @household_since, @created_by, COALESCE(sqlc.narg('engaged_at')::timestamptz, now()))
ON CONFLICT (helper_id, unit_id, household_since) WHERE ended_at IS NULL DO NOTHING
RETURNING id;

-- name: ListEngagements :many
SELECT e.id, e.helper_id, e.unit_id, e.household_since, e.created_at, u.code AS unit_code
FROM security.current_engagements e JOIN property.units u ON u.id = e.unit_id
WHERE e.helper_id = ANY(@helper_ids::uuid[])
ORDER BY u.code;

-- name: GetEngagement :one
SELECT * FROM security.current_engagements WHERE id = @id;

-- name: EndEngagement :exec
UPDATE security.helper_engagements SET ended_at = now() WHERE id = @id AND ended_at IS NULL;

-- name: RegisterDevice :one
INSERT INTO security.devices (tenant_id, society_id, gate_id, name, public_key, registered_by)
VALUES (@tenant_id, @society_id, @gate_id, @name, @public_key, @registered_by)
RETURNING id;

-- name: GetDevice :one
SELECT * FROM security.devices WHERE id = @id;

-- name: LockDevice :one
SELECT * FROM security.devices WHERE id = @id FOR UPDATE;

-- name: ListDevices :many
SELECT d.id, d.name, d.gate_id, g.name AS gate_name, d.registered_at, d.last_seen_at, u.display_name AS registered_by_name
FROM security.devices d
JOIN security.gates g ON g.id = d.gate_id
JOIN identity.users u ON u.id = d.registered_by
WHERE d.society_id = @society_id AND d.revoked_at IS NULL
ORDER BY g.name, d.name;

-- name: RevokeDevice :exec
UPDATE security.devices SET revoked_at = now(), revoked_by = @revoked_by::uuid WHERE id = @id AND revoked_at IS NULL;

-- name: SeeDevice :exec
UPDATE security.devices SET last_seen_at = now() WHERE id = @id;

-- name: IssueBundle :one
INSERT INTO security.offline_bundles (tenant_id, society_id, device_id, shift_id, expires_at)
VALUES (@tenant_id, @society_id, @device_id, @shift_id, @expires_at)
ON CONFLICT (device_id, shift_id) DO UPDATE SET issued_at = now(), expires_at = EXCLUDED.expires_at
RETURNING *;

-- name: GetBundle :one
SELECT b.first_issued_at, b.expires_at, sh.user_id, sh.ended_at
FROM security.offline_bundles b JOIN security.shifts sh ON sh.id = b.shift_id
WHERE b.device_id = @device_id AND b.shift_id = @shift_id;

-- name: ListBundlePasses :many
-- Passes that can admit someone around now, without those that are used up.
SELECT ps.*, c.id AS credential_id, c.token_hash, u.code AS unit_code,
    COALESCE((SELECT string_agg(h.display_name, ', ' ORDER BY h.display_name) FROM property.unit_hosts h
        WHERE h.unit_id = ps.unit_id), '')::text AS host_names
FROM security.passes ps
JOIN security.credentials c ON c.pass_id = ps.id AND c.replaced_at IS NULL
JOIN property.units u ON u.id = ps.unit_id
WHERE ps.society_id = @society_id AND ps.revoked_at IS NULL
    AND ps.first_day <= @last_day::date AND ps.last_day >= @first_day::date
    AND CASE WHEN ps.work_id IS NULL THEN property.household_since(ps.unit_id) = ps.household_since
        ELSE security.work_goes_on(ps.unit_id, ps.household_since, ps.created_by) END
    AND NOT (ps.single_use AND security.pass_used(ps.id))
    AND NOT EXISTS (SELECT 1 FROM security.blocklist b WHERE b.society_id = ps.society_id AND b.removed_at IS NULL
        AND (b.phone_hash = ps.phone_hash OR b.registration = ps.registration));

-- name: ListBundleHelpers :many
SELECT hp.id, hp.name, c.id AS credential_id, c.token_hash,
    (SELECT string_agg(DISTINCT u.code::text, ', ') FROM security.current_engagements e JOIN property.units u ON u.id = e.unit_id
        WHERE e.helper_id = hp.id)::text AS units
FROM security.helpers hp
JOIN security.credentials c ON c.helper_id = hp.id AND c.replaced_at IS NULL
WHERE hp.society_id = @society_id AND hp.blocked_at IS NULL
    AND EXISTS (SELECT 1 FROM security.current_engagements e WHERE e.helper_id = hp.id)
    AND NOT EXISTS (SELECT 1 FROM security.blocklist b WHERE b.society_id = hp.society_id AND b.removed_at IS NULL
        AND b.phone_hash = hp.phone_hash);

-- name: CreateParcel :one
INSERT INTO security.parcels (tenant_id, society_id, unit_id, household_since, gate_id, carrier, description, received_by)
VALUES (@tenant_id, @society_id, @unit_id, @household_since, @gate_id, @carrier, @description, @received_by)
RETURNING id;

-- name: GetParcel :one
SELECT * FROM security.parcels WHERE id = @id;

-- name: LockParcel :one
SELECT * FROM security.parcels WHERE id = @id FOR UPDATE;

-- name: SetParcelCode :execrows
UPDATE security.parcels SET code_hash = @code_hash::bytea, wrong_codes = 0 WHERE id = @id AND status = 'at_gate';

-- name: CountWrongParcelCode :exec
UPDATE security.parcels SET wrong_codes = wrong_codes + 1 WHERE id = @id;

-- name: CloseParcel :execrows
UPDATE security.parcels SET status = @status, closed_by = @closed_by::uuid, closed_at = now(), closing_note = @closing_note::text
WHERE id = @id AND status = 'at_gate';

-- name: ListParcels :many
SELECT pc.id, pc.unit_id, u.code AS unit_code, pc.gate_id, g.name AS gate_name, pc.carrier, pc.description, pc.status,
    pc.received_at, pc.closed_at, pc.closing_note, (pc.code_hash IS NOT NULL)::boolean AS has_code
FROM security.parcels pc
JOIN property.units u ON u.id = pc.unit_id
JOIN security.gates g ON g.id = pc.gate_id
WHERE pc.society_id = @society_id
    AND (sqlc.narg('gate_id')::uuid IS NULL OR pc.gate_id = sqlc.narg('gate_id')::uuid AND pc.status = 'at_gate')
    AND (sqlc.narg('only_for')::uuid IS NULL OR pc.unit_id = ANY(ARRAY(SELECT h.unit_id FROM property.homes_of(sqlc.narg('only_for')::uuid) h)))
    AND (sqlc.narg('only_for')::uuid IS NULL OR EXISTS (SELECT 1 FROM property.homes_of(sqlc.narg('only_for')::uuid) h
        WHERE h.unit_id = pc.unit_id AND h.since = pc.household_since))
    AND (pc.received_at, pc.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY pc.received_at DESC, pc.id DESC
LIMIT @row_limit;

-- name: CreateIncident :one
INSERT INTO security.incidents (tenant_id, society_id, gate_id, category, title, description, urgent, reported_by)
VALUES (@tenant_id, @society_id, @gate_id, @category, @title, @description, @urgent, @reported_by)
RETURNING id;

-- name: GetIncident :one
SELECT i.*, g.name AS gate_name, u.display_name AS reported_by_name FROM security.incidents i
LEFT JOIN security.gates g ON g.id = i.gate_id
JOIN identity.users u ON u.id = i.reported_by
WHERE i.id = @id;

-- name: SetIncidentStatus :exec
UPDATE security.incidents SET status = @status WHERE id = @id;

-- name: ListIncidents :many
SELECT i.id, i.category, i.title, i.urgent, i.status, i.created_at, g.name AS gate_name, u.display_name AS reported_by_name
FROM security.incidents i
LEFT JOIN security.gates g ON g.id = i.gate_id
JOIN identity.users u ON u.id = i.reported_by
WHERE i.society_id = @society_id AND (sqlc.narg('only_for')::uuid IS NULL OR i.reported_by = sqlc.narg('only_for')::uuid)
    AND (i.created_at, i.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY i.created_at DESC, i.id DESC
LIMIT @row_limit;

-- name: AddIncidentUpdate :one
INSERT INTO security.incident_updates (tenant_id, society_id, incident_id, status, note, created_by)
VALUES (@tenant_id, @society_id, @incident_id, @status, @note, @created_by)
RETURNING id;

-- name: ListIncidentUpdates :many
SELECT iu.id, iu.status, iu.note, iu.created_at, u.display_name FROM security.incident_updates iu
JOIN identity.users u ON u.id = iu.created_by
WHERE iu.incident_id = @incident_id ORDER BY iu.created_at, iu.id;

-- name: ListInside :many
-- With the code that each came in with, so that a device can recognise it when they leave.
SELECT v.id, v.visitor_name, COALESCE((SELECT count(*)::integer FROM security.visit_people vp WHERE vp.visit_id = v.id AND vp.left_at IS NULL HAVING count(*) > 0), v.party_size)::integer AS party_size, v.registration, v.entered_at::timestamptz AS entered_at,
    CASE WHEN c.daily THEN (SELECT d.token_hash FROM security.day_codes d WHERE d.credential_id = c.id AND d.day = @today::date) ELSE c.token_hash END::bytea AS token_hash, c.id AS credential_id,
    ARRAY(SELECT d.token_hash FROM security.day_codes d WHERE d.credential_id = c.id AND d.day < @today::date)::bytea[] AS old_hashes,
    COALESCE(u.code::text, (SELECT string_agg(DISTINCT eu.code::text, ', ') FROM security.current_engagements e
        JOIN property.units eu ON eu.id = e.unit_id WHERE e.helper_id = v.helper_id), '')::text AS unit_code
FROM security.visits v
LEFT JOIN property.units u ON u.id = v.unit_id
LEFT JOIN security.credentials c ON c.replaced_at IS NULL AND (c.pass_id = v.pass_id OR c.helper_id = v.helper_id)
WHERE v.society_id = @society_id AND v.status = 'inside'
ORDER BY v.entered_at DESC
LIMIT 500;

-- name: IssueCard :one
INSERT INTO security.access_cards (tenant_id, society_id, unit_id, household_since, resident_id, number_hash, ending, issued_by)
VALUES (@tenant_id, @society_id, @unit_id, @household_since, @resident_id, @number_hash, @ending, @issued_by)
RETURNING id;

-- name: GetCard :one
SELECT sqlc.embed(c), u.building_id FROM security.access_cards c JOIN property.units u ON u.id = c.unit_id WHERE c.id = @id;

-- name: BlockCard :execrows
UPDATE security.access_cards SET blocked_at = now(), blocked_by = @blocked_by::uuid, blocked_reason = @reason::text
WHERE id = @id AND blocked_at IS NULL;

-- name: FindCard :one
SELECT * FROM security.access_cards WHERE society_id = @society_id AND number_hash = @number_hash
ORDER BY blocked_at DESC NULLS FIRST LIMIT 1;

-- name: CardIsValid :one
SELECT EXISTS (SELECT 1 FROM security.valid_cards WHERE id = @id);

-- name: ListCards :many
-- With a unit, those of the household that is there today.
SELECT c.id, c.unit_id, u.code AS unit_code, r.display_name AS holder_name, c.ending, c.issued_at, c.blocked_at, c.blocked_reason,
    EXISTS (SELECT 1 FROM security.valid_cards v WHERE v.id = c.id) AS valid,
    COALESCE((SELECT max(e.received_at) FROM integrations.device_events e WHERE e.card_id = c.id AND e.outcome LIKE 'let%'), 'epoch')::timestamptz AS last_used_at
FROM security.access_cards c
JOIN property.units u ON u.id = c.unit_id
JOIN resident.residents r ON r.id = c.resident_id
WHERE c.society_id = @society_id
    AND (sqlc.narg('unit_id')::uuid IS NULL OR c.unit_id = sqlc.narg('unit_id')::uuid
        AND property.household_since(c.unit_id) = c.household_since)
    AND (c.issued_at, c.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY c.issued_at DESC, c.id DESC
LIMIT @row_limit;

-- name: FindVehicleByPlate :one
SELECT v.id FROM resident.current_vehicles v WHERE v.society_id = @society_id AND v.registration = @registration::text;

-- name: ListPassesByPlate :many
-- Passes with this vehicle that nobody has cancelled or used up, for around now.
SELECT ps.id, ps.first_day, ps.last_day, ps.weekdays, ps.from_minute, ps.until_minute FROM security.passes ps
WHERE ps.society_id = @society_id AND ps.registration = @registration::text AND ps.revoked_at IS NULL
    AND ps.first_day <= @last_day::date AND ps.last_day >= @first_day::date
    AND property.household_since(ps.unit_id) = ps.household_since
    AND NOT (ps.single_use AND security.pass_used(ps.id))
ORDER BY ps.first_day, ps.id;

-- name: ListCameras :many
SELECT id, name FROM integrations.devices WHERE society_id = @society_id AND kind = 'camera' AND removed_at IS NULL ORDER BY lower(name);

-- name: AddIncidentCamera :one
INSERT INTO security.incident_cameras (tenant_id, society_id, incident_id, camera_id, seen_at, note, created_by)
VALUES (@tenant_id, @society_id, @incident_id, @camera_id, @seen_at, @note, @created_by)
RETURNING id;

-- name: ListIncidentCameras :many
SELECT x.id, d.name AS camera_name, x.seen_at, x.note, u.display_name AS added_by
FROM security.incident_cameras x JOIN integrations.devices d ON d.id = x.camera_id JOIN identity.users u ON u.id = x.created_by
WHERE x.incident_id = @incident_id ORDER BY x.seen_at, x.id;

-- name: FindHelpers :many
-- Those who agreed to be found, and those who work or worked for a home of the reader. The gate and the office see all.
SELECT h.id, h.name, h.kind, h.free_times, h.shows_phone, h.phone_sealed, h.society_id, (h.phone_sealed IS NOT NULL)::boolean AS has_phone,
    COALESCE(h.listed_at > now() - interval '1 year' AND h.blocked_at IS NULL, false)::boolean AS listed,
    (SELECT count(DISTINCT e.unit_id) FROM security.current_engagements e WHERE e.helper_id = h.id) AS homes,
    g.ratings, g.stars
FROM security.helpers h
-- Somebody with several homes has one voice.
CROSS JOIN LATERAL (SELECT count(*) AS ratings, COALESCE(avg(o.stars), 0)::float8 AS stars
    FROM (SELECT avg(r.stars) AS stars FROM security.helper_ratings r WHERE r.helper_id = h.id GROUP BY r.user_id) o) g
WHERE h.society_id = @society_id AND (@kind::text = '' OR h.kind = @kind::text)
    AND (@search::text = '' OR position(lower(@search::text) IN lower(h.name || ' ' || COALESCE(h.free_times, ''))) > 0)
    AND (@everyone::boolean AND h.blocked_at IS NULL OR h.listed_at > now() - interval '1 year' AND h.blocked_at IS NULL
        OR EXISTS (SELECT 1 FROM security.helper_engagements e JOIN property.homes_of(@user_id::uuid) m ON m.unit_id = e.unit_id AND m.since = e.household_since
            WHERE e.helper_id = h.id))
ORDER BY lower(h.name), h.id LIMIT @row_limit;

-- name: ListRateableHomes :many
-- The homes of a person with the stars that they gave. The gate does not know for which home a helper comes. So it takes
-- three days on which they came while they were registered there.
SELECT DISTINCT e.helper_id, e.unit_id, e.household_since, u.code AS unit_code, r.stars
FROM security.helper_engagements e
JOIN property.homes_of(@user_id::uuid) m ON m.unit_id = e.unit_id AND m.since = e.household_since
JOIN property.units u ON u.id = e.unit_id
LEFT JOIN security.helper_ratings r ON r.helper_id = e.helper_id AND r.unit_id = e.unit_id AND r.household_since = e.household_since
WHERE e.helper_id = ANY(@helper_ids::uuid[]) AND 3 <= (SELECT count(DISTINCT (v.entered_at AT TIME ZONE s.timezone)::date) FROM security.visits v JOIN platform.societies s ON s.id = v.society_id
    WHERE v.helper_id = e.helper_id AND v.entered_at >= e.created_at AND v.entered_at < COALESCE(e.ended_at, 'infinity'))
ORDER BY u.code;

-- name: RateHelper :exec
INSERT INTO security.helper_ratings (tenant_id, society_id, helper_id, unit_id, household_since, user_id, stars)
VALUES (@tenant_id, @society_id, @helper_id, @unit_id, @household_since, @user_id, @stars)
ON CONFLICT (helper_id, unit_id, household_since) DO UPDATE SET stars = EXCLUDED.stars, user_id = EXCLUDED.user_id;

-- name: ListHelper :exec
UPDATE security.helpers SET listed_at = now(), listed_by = @listed_by::uuid, shows_phone = @shows_phone, free_times = @free_times WHERE id = @id;

-- name: UnlistHelper :exec
UPDATE security.helpers SET listed_at = NULL, listed_by = NULL, shows_phone = false, free_times = NULL WHERE id = @id;

-- name: SetGateAskCode :exec
-- Null turns off that visitors can ask by themselves at this gate.
UPDATE security.gates SET ask_hash = sqlc.narg('ask_hash')::bytea WHERE id = @id;

-- name: FindGateByAskCode :one
-- Only for a society that is in use and has the gate.
SELECT g.id, g.tenant_id, g.society_id, g.name, s.name AS society_name FROM security.gates g
JOIN platform.societies s ON s.id = g.society_id AND s.status IN ('onboarding', 'active')
JOIN platform.tenants t ON t.id = g.tenant_id AND t.status = 'active'
JOIN platform.subscription_entitlements e ON e.tenant_id = g.tenant_id AND e.module = 'gate' AND e.access = 'full'
WHERE g.ask_hash = @ask_hash::bytea AND g.status = 'active' AND g.building_id IS NULL;

-- name: FindUnitsTyped :many
-- The homes whose number is this one without spaces and signs. A visitor does not know how the society writes it.
SELECT id FROM property.units WHERE society_id = @society_id AND status = 'active'
    AND regexp_replace(lower(code), '[^[:alnum:]]', '', 'g') = @typed::text LIMIT 2;

-- name: OneAskAtATime :exec
-- Visitors can ask the same home at two gates at once.
SELECT pg_advisory_xact_lock(hashtextextended('asked:' || @unit_id::uuid::text, 0));

-- name: CountSelfAsked :one
SELECT count(*) FROM security.visits WHERE unit_id = @unit_id::uuid AND kind = 'scan' AND created_at > now() - interval '15 minutes';

-- name: FindOwnEngagement :one
-- Work for a home, for somebody who belongs to that household today. For everybody else it is not there.
SELECT e.id, e.tenant_id, e.society_id, e.helper_id, e.unit_id, e.created_at, e.ended_at, h.name AS helper_name, u.code AS unit_code, s.currency, s.timezone
FROM security.helper_engagements e JOIN security.helpers h ON h.id = e.helper_id JOIN property.units u ON u.id = e.unit_id JOIN platform.societies s ON s.id = e.society_id
JOIN property.homes_of(@user_id::uuid) m ON m.unit_id = e.unit_id AND m.since = e.household_since
WHERE e.id = @id;

-- name: ListEarlierWork :many
-- Work for the home of a person that has ended, so that they can still look up what they paid.
SELECT e.id, h.name AS helper_name, h.kind AS helper_kind, u.code AS unit_code, e.ended_at::timestamptz AS ended_at
FROM security.helper_engagements e JOIN security.helpers h ON h.id = e.helper_id JOIN property.units u ON u.id = e.unit_id
JOIN property.homes_of(@user_id::uuid) m ON m.unit_id = e.unit_id AND m.since = e.household_since
WHERE e.society_id = @society_id AND e.ended_at IS NOT NULL ORDER BY e.ended_at DESC LIMIT 100;

-- name: LockEngagement :exec
SELECT id FROM security.helper_engagements WHERE id = @id FOR UPDATE;

-- name: ListHelperWages :many
SELECT first_month, per, amount_minor FROM security.helper_wages WHERE engagement_id = @engagement_id ORDER BY first_month;

-- name: FirstPayMonth :one
-- The earliest month for which a home noted something. Empty is none.
SELECT min(x.month)::date FROM (SELECT first_month AS month FROM security.helper_wages w WHERE w.engagement_id = @engagement_id
    UNION ALL SELECT c.month FROM security.helper_changes c WHERE c.engagement_id = @engagement_id
    UNION ALL SELECT p.month FROM security.helper_payments p WHERE p.engagement_id = @engagement_id
    UNION ALL SELECT date_trunc('month', d.day)::date FROM security.helper_days d WHERE d.engagement_id = @engagement_id) x;

-- name: ForgetHelperWage :exec
DELETE FROM security.helper_wages WHERE engagement_id = @engagement_id AND first_month = @first_month;

-- name: SetHelperWage :exec
INSERT INTO security.helper_wages (tenant_id, society_id, engagement_id, first_month, per, amount_minor, set_by)
VALUES (@tenant_id, @society_id, @engagement_id, @first_month, @per, @amount_minor, @set_by)
ON CONFLICT (engagement_id, first_month) DO UPDATE SET per = EXCLUDED.per, amount_minor = EXCLUDED.amount_minor, set_by = EXCLUDED.set_by;

-- name: ListHelperDays :many
-- The days on which the gate let them in while they worked for this home, and what the home says about a day.
SELECT COALESCE(g.day, d.day)::date AS day, (g.day IS NOT NULL)::boolean AS came, COALESCE(d.worked, true)::boolean AS worked
FROM (SELECT DISTINCT (v.entered_at AT TIME ZONE s.timezone)::date AS day
    FROM security.helper_engagements e JOIN security.visits v ON v.helper_id = e.helper_id JOIN platform.societies s ON s.id = e.society_id
    WHERE e.id = @engagement_id AND v.entered_at >= e.created_at AND v.entered_at < COALESCE(e.ended_at, 'infinity')
        AND (v.entered_at AT TIME ZONE s.timezone)::date BETWEEN @from_day::date AND @until_day::date) g
FULL JOIN (SELECT x.day, x.worked FROM security.helper_days x WHERE x.engagement_id = @engagement_id AND x.day BETWEEN @from_day::date AND @until_day::date) d ON d.day = g.day
ORDER BY 1;

-- name: SetHelperDay :exec
INSERT INTO security.helper_days (engagement_id, day, tenant_id, society_id, worked) VALUES (@engagement_id, @day, @tenant_id, @society_id, @worked)
ON CONFLICT (engagement_id, day) DO UPDATE SET worked = EXCLUDED.worked;

-- name: ForgetHelperDay :exec
DELETE FROM security.helper_days WHERE engagement_id = @engagement_id AND day = @day;

-- name: ListHelperChanges :many
SELECT month, amount_minor, note FROM security.helper_changes WHERE engagement_id = @engagement_id AND month <= @until_month::date;

-- name: SetHelperChange :exec
INSERT INTO security.helper_changes (engagement_id, month, tenant_id, society_id, amount_minor, note)
VALUES (@engagement_id, @month, @tenant_id, @society_id, @amount_minor, @note)
ON CONFLICT (engagement_id, month) DO UPDATE SET amount_minor = EXCLUDED.amount_minor, note = EXCLUDED.note;

-- name: ForgetHelperChange :exec
DELETE FROM security.helper_changes WHERE engagement_id = @engagement_id AND month = @month;

-- name: ListHelperPayments :many
SELECT p.id, p.month, p.paid_on, p.amount_minor, p.note, u.display_name AS entered_by_name
FROM security.helper_payments p JOIN identity.users u ON u.id = p.entered_by
WHERE p.engagement_id = @engagement_id AND p.month <= @until_month::date ORDER BY p.paid_on, p.created_at;

-- name: AddHelperPayment :one
INSERT INTO security.helper_payments (tenant_id, society_id, engagement_id, month, paid_on, amount_minor, note, entered_by)
VALUES (@tenant_id, @society_id, @engagement_id, @month, @paid_on, @amount_minor, @note, @entered_by) RETURNING id;

-- name: GetHelperPayment :one
SELECT * FROM security.helper_payments WHERE id = @id;

-- name: RemoveHelperPayment :exec
DELETE FROM security.helper_payments WHERE id = @id;

-- name: AddPassPeople :exec
INSERT INTO security.pass_people (tenant_id, society_id, pass_id, position, name)
SELECT @tenant_id::uuid, @society_id::uuid, @pass_id::uuid, @after::integer + x.position, x.name FROM unnest(@names::text[]) WITH ORDINALITY AS x (name, position);

-- name: ListPassPeople :many
-- Who is on a pass, and whether they are inside or have been.
SELECT x.id, x.name, x.position, (x.removed_at IS NOT NULL)::boolean AS removed,
    EXISTS (SELECT 1 FROM security.visit_people y WHERE y.person_id = x.id) AS came,
    EXISTS (SELECT 1 FROM security.visit_people y WHERE y.person_id = x.id AND y.left_at IS NULL) AS inside
FROM security.pass_people x WHERE x.pass_id = @pass_id ORDER BY x.position, x.id;

-- name: ListPeopleOfPasses :many
SELECT x.pass_id, x.id, x.name, EXISTS (SELECT 1 FROM security.visit_people y WHERE y.person_id = x.id) AS came,
    EXISTS (SELECT 1 FROM security.visit_people y WHERE y.person_id = x.id AND y.left_at IS NULL) AS inside
FROM security.pass_people x WHERE x.pass_id = ANY(@pass_ids::uuid[]) AND x.removed_at IS NULL ORDER BY x.pass_id, x.position;

-- name: RemovePassPeople :exec
UPDATE security.pass_people SET removed_at = now() WHERE id = ANY(@ids::uuid[]) AND removed_at IS NULL;

-- name: TakeBackPassPeople :exec
-- Somebody who was taken off the list is on it again.
UPDATE security.pass_people SET removed_at = NULL WHERE id = ANY(@ids::uuid[]);

-- name: AddVisitPeople :exec
INSERT INTO security.visit_people (visit_id, person_id, tenant_id, society_id)
SELECT @visit_id::uuid, x.id, x.tenant_id, x.society_id FROM security.pass_people x WHERE x.id = ANY(@people::uuid[]);

-- name: ListVisitPeople :many
SELECT y.visit_id, x.id, x.name, y.left_at FROM security.visit_people y JOIN security.pass_people x ON x.id = y.person_id
WHERE y.visit_id = ANY(@visit_ids::uuid[]) ORDER BY y.visit_id, x.position;

-- name: LetPeopleLeave :many
-- Some of a group. It names the visits that they came with.
UPDATE security.visit_people y SET left_at = @left_at::timestamptz FROM security.visits v
WHERE y.visit_id = v.id AND v.pass_id = @pass_id::uuid AND (sqlc.narg('visit_id')::uuid IS NULL OR v.id = sqlc.narg('visit_id')::uuid) AND v.status = 'inside' AND y.left_at IS NULL AND y.person_id = ANY(@people::uuid[])
RETURNING y.visit_id, y.person_id;

-- name: SomebodyStillInside :one
SELECT EXISTS (SELECT 1 FROM security.visit_people WHERE visit_id = @visit_id AND left_at IS NULL);

-- name: GetWorkHours :one
SELECT * FROM security.work_hours WHERE society_id = @society_id;

-- name: HoldWorkHours :exec
-- Whoever changes the hours waits until the work that was allowed with them is there.
SELECT 1 FROM security.work_hours WHERE society_id = @society_id FOR SHARE;

-- name: SetWorkHours :exec
INSERT INTO security.work_hours (society_id, tenant_id, from_minute, until_minute, weekdays, updated_by)
VALUES (@society_id, @tenant_id, @from_minute, @until_minute, @weekdays, @updated_by)
ON CONFLICT (society_id) DO UPDATE SET from_minute = excluded.from_minute, until_minute = excluded.until_minute, weekdays = excluded.weekdays,
    updated_by = excluded.updated_by, updated_at = now();

-- name: MoveWorkPasses :exec
-- The hours go for work that has been allowed before, too.
UPDATE security.passes ps SET from_minute = @from_minute, until_minute = @until_minute, weekdays = @weekdays::smallint[]
FROM security.works w WHERE w.id = ps.work_id AND w.society_id = @society_id AND w.status = 'approved' AND ps.revoked_at IS NULL;

-- name: AskForWork :one
INSERT INTO security.works (tenant_id, society_id, unit_id, household_since, title, details, company, first_day, last_day, workers, asked_by)
VALUES (@tenant_id, @society_id, @unit_id, @household_since, @title, @details, @company, @first_day, @last_day, @workers, @asked_by) RETURNING id;

-- name: GetWork :one
SELECT sqlc.embed(w), u.code AS unit_code, u.building_id, a.display_name AS asked_by_name, d.display_name AS decided_by_name, e.display_name AS ended_by_name,
    ps.id AS pass_id, ps.from_minute, ps.until_minute, ps.weekdays, security.work_goes_on(w.unit_id, w.household_since, w.asked_by) AS goes_on
FROM security.works w JOIN property.units u ON u.id = w.unit_id JOIN identity.users a ON a.id = w.asked_by LEFT JOIN identity.users d ON d.id = w.decided_by
LEFT JOIN identity.users e ON e.id = w.ended_by LEFT JOIN security.passes ps ON ps.work_id = w.id
WHERE w.id = @id;

-- name: LockWork :exec
SELECT 1 FROM security.works WHERE id = @id FOR UPDATE;

-- name: ListWorkReaders :many
-- Who reads about the work of a home: whoever asked and still belongs to it, the household that it is for, and while it is not over the owners.
SELECT DISTINCT a.user_id::uuid AS user_id FROM security.works w JOIN property.current_access a ON a.unit_id = w.unit_id JOIN platform.societies s ON s.id = w.society_id
WHERE w.id = @id AND a.user_id IS NOT NULL AND (a.user_id = w.asked_by OR a.relation = 'owner' AND w.status IN ('asked', 'approved')
        AND w.last_day >= (now() AT TIME ZONE s.timezone)::date AND security.work_goes_on(w.unit_id, w.household_since, w.asked_by)
    OR EXISTS (SELECT 1 FROM property.homes_of(a.user_id) h WHERE h.unit_id = w.unit_id AND h.since = w.household_since));

-- name: ListWorks :many
-- With only_for, those that this login reads about, as in ListWorkReaders.
SELECT w.id, w.unit_id, u.code AS unit_code, w.title, w.company, w.first_day, w.last_day, w.status, w.asked_at, cardinality(w.workers)::integer AS workers,
    security.work_goes_on(w.unit_id, w.household_since, w.asked_by) AS goes_on
FROM security.works w JOIN property.units u ON u.id = w.unit_id
WHERE w.society_id = @society_id AND (w.asked_at, w.id) < (@before_at::timestamptz, @before_id::uuid)
    AND (NOT @open_only::boolean OR w.status = 'asked' OR w.status = 'approved' AND w.last_day >= @today::date AND security.work_goes_on(w.unit_id, w.household_since, w.asked_by))
    AND (sqlc.narg('only_for')::uuid IS NULL OR EXISTS (SELECT 1 FROM property.current_access a WHERE a.unit_id = w.unit_id AND a.user_id = sqlc.narg('only_for')::uuid
        AND (a.user_id = w.asked_by OR a.relation = 'owner' AND w.status IN ('asked', 'approved')
            AND w.last_day >= @today::date AND security.work_goes_on(w.unit_id, w.household_since, w.asked_by)))
        OR EXISTS (SELECT 1 FROM property.homes_of(sqlc.narg('only_for')::uuid) h WHERE h.unit_id = w.unit_id AND h.since = w.household_since))
ORDER BY w.asked_at DESC, w.id DESC LIMIT @row_limit;

-- name: DecideWork :exec
UPDATE security.works SET status = @status, answer = sqlc.narg('answer'), decided_by = @decided_by::uuid, decided_at = now(), version = version + 1 WHERE id = @id;

-- name: WithdrawWork :exec
UPDATE security.works SET status = 'withdrawn', version = version + 1 WHERE id = @id;

-- name: EndWork :exec
UPDATE security.works SET status = @status, stop_reason = sqlc.narg('reason'), ended_by = @ended_by::uuid, ended_at = now(), version = version + 1 WHERE id = @id;

-- name: SetWorkers :exec
UPDATE security.works SET workers = @workers, version = version + 1 WHERE id = @id;

-- name: SetPassSize :exec
UPDATE security.passes SET party_size = @party_size WHERE id = @id;

-- name: SetWorkLastDay :exec
WITH moved AS (UPDATE security.passes SET last_day = @last_day WHERE work_id = @id::uuid)
UPDATE security.works SET last_day = @last_day, version = version + 1 WHERE id = @id::uuid;

-- name: ListWorksAtGate :many
-- What is allowed today, for the guard.
SELECT w.id, ps.id AS pass_id, u.code AS unit_code, w.title, w.company, w.last_day, ps.from_minute, ps.until_minute, ps.weekdays, ps.first_day
FROM security.works w JOIN security.passes ps ON ps.work_id = w.id AND ps.revoked_at IS NULL JOIN property.units u ON u.id = w.unit_id
WHERE w.society_id = @society_id AND w.status = 'approved' AND @today::date BETWEEN w.first_day AND w.last_day
    AND security.work_goes_on(w.unit_id, w.household_since, w.asked_by) ORDER BY u.code, w.asked_at LIMIT 300;

-- name: ListWorkVisits :many
SELECT v.id, v.entered_at::timestamptz AS entered_at, v.left_at, v.party_size FROM security.visits v JOIN security.passes ps ON ps.id = v.pass_id
WHERE ps.work_id = @work_id::uuid AND v.entered_at IS NOT NULL ORDER BY v.entered_at DESC LIMIT 30;
