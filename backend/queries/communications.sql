-- name: ListAudience :many
-- Everyone who may use a permission across the whole society today. People who hold it through a role in
-- the whole account are left out unless asked for: they may look after dozens of societies. With a team,
-- those whose role counts for that team, and nobody else. A club is like a team.
WITH held AS (
    SELECT a.user_id, a.role_id FROM iam.role_assignments a
    WHERE a.tenant_id = @tenant_id AND a.status = 'active'
        AND a.valid_from <= now() AND (a.valid_until IS NULL OR a.valid_until > now())
        AND CASE WHEN sqlc.narg('department_id')::uuid IS NOT NULL THEN a.scope_type = 'department' AND a.scope_id = sqlc.narg('department_id')::uuid
            WHEN sqlc.narg('club_id')::uuid IS NOT NULL THEN a.scope_type = 'club' AND a.scope_id = sqlc.narg('club_id')::uuid
            ELSE a.scope_type = 'society' AND a.society_id = @society_id OR a.scope_type = 'tenant' AND @account_wide::boolean END
        AND EXISTS (SELECT 1 FROM iam.current_memberships m WHERE m.user_id = a.user_id AND m.tenant_id = a.tenant_id
            AND (m.society_id IS NULL OR m.society_id = @society_id))
    UNION
    SELECT c.user_id, r.id FROM property.current_access c, iam.roles r
    WHERE r.code = 'resident' AND c.society_id = @society_id AND num_nonnulls(sqlc.narg('department_id')::uuid, sqlc.narg('club_id')::uuid) = 0
        AND (SELECT EXISTS (SELECT 1 FROM iam.roles w JOIN iam.role_permissions x ON x.role_id = w.id AND x.access = 'any'
            JOIN iam.permissions y ON y.id = x.permission_id AND y.code = @permission WHERE w.code = 'resident'))
)
SELECT DISTINCT h.user_id FROM held h
JOIN iam.role_permissions rp ON rp.role_id = h.role_id AND rp.access = 'any'
JOIN iam.permissions p ON p.id = rp.permission_id AND p.code = @permission
WHERE NOT EXISTS (SELECT 1 FROM iam.authorization_policies d
    WHERE d.user_id = h.user_id AND d.permission_id = p.id AND d.tenant_id = @tenant_id
        AND (d.society_id IS NULL OR d.society_id = @society_id)
        AND d.valid_from <= now() AND (d.valid_until IS NULL OR d.valid_until > now()));

-- name: StillMatters :one
SELECT communications.still_matters(@subject_type, @subject_id)::boolean;

-- name: Notify :exec
-- Puts one message in each inbox, and queues it for each channel through which it reaches the person.
-- Repeating it for the same event changes nothing.
WITH told AS (
    INSERT INTO communications.notifications (tenant_id, society_id, user_id, event_id, topic, title, body, path,
        subject_type, subject_id, always_email, urgent)
    SELECT @tenant_id, @society_id, person, @event_id, @topic, @title, sqlc.narg('body'), @path, @subject_type, @subject_id, @always_email, @urgent
    FROM unnest(@user_ids::uuid[]) AS person
    ON CONFLICT (event_id, user_id) DO NOTHING
    RETURNING id, user_id
), queued AS (
    INSERT INTO communications.deliveries (tenant_id, society_id, notification_id, channel, event_id)
    SELECT @tenant_id, @society_id, t.id, c.channel, gen_random_uuid()
    FROM told t
    JOIN identity.users u ON u.id = t.user_id AND u.status = 'active'
    CROSS JOIN unnest(ARRAY['email', 'push', 'sms', 'whatsapp']) AS c (channel)
    WHERE (c.channel <> 'email' OR u.primary_email IS NOT NULL)
        AND communications.reaches(c.channel, t.user_id, @society_id, @topic, @always_email, @urgent)
    RETURNING id, event_id
)
INSERT INTO integrations.outbox_events (id, tenant_id, aggregate_type, aggregate_id, event_type)
SELECT event_id, @tenant_id, 'delivery', id, @delivery_event_type FROM queued;

-- name: GetDelivery :one
SELECT d.id, d.status, d.channel, n.id AS notification_id, n.title, n.body, n.path, n.topic, n.always_email, n.urgent, n.society_id, n.user_id,
    s.name AS society_name, u.display_name, u.primary_email, h.number_sealed,
    COALESCE(u.language, s.language)::text AS language,
    (u.status = 'active' AND communications.still_matters(n.subject_type, n.subject_id)
        AND communications.reaches(d.channel, n.user_id, n.society_id, n.topic, n.always_email, n.urgent)
        AND iam.may_enter(n.user_id, n.society_id))::boolean AS wanted
FROM communications.deliveries d
JOIN communications.notifications n ON n.id = d.notification_id
JOIN platform.societies s ON s.id = n.society_id
JOIN identity.users u ON u.id = n.user_id
LEFT JOIN communications.phones h ON h.society_id = n.society_id AND h.user_id = n.user_id AND d.channel IN ('sms', 'whatsapp')
WHERE d.id = @id;

-- name: FinishDelivery :exec
UPDATE communications.deliveries SET status = @status, reason = sqlc.narg('reason'), finished_at = now() WHERE id = @id;

-- name: ListNotifications :many
SELECT * FROM communications.notifications n
WHERE n.society_id = @society_id AND n.user_id = @user_id AND communications.still_matters(n.subject_type, n.subject_id)
    AND (n.created_at, n.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY n.created_at DESC, n.id DESC
LIMIT @row_limit;

-- name: CountUnreadNotifications :one
SELECT count(*) FROM communications.notifications n
WHERE n.society_id = @society_id AND n.user_id = @user_id AND n.read_at IS NULL
    AND communications.still_matters(n.subject_type, n.subject_id);

-- name: ReadNotification :execrows
UPDATE communications.notifications SET read_at = COALESCE(read_at, now())
WHERE id = @id AND society_id = @society_id AND user_id = @user_id;

-- name: ReadNotifications :exec
-- Up to a moment, so that what arrived since the person last looked stays new.
UPDATE communications.notifications SET read_at = now()
WHERE society_id = @society_id AND user_id = @user_id AND read_at IS NULL AND created_at <= @until;

-- name: ReadNotificationsAbout :exec
UPDATE communications.notifications SET read_at = now()
WHERE user_id = @user_id AND subject_type = @subject_type AND subject_id = @subject_id AND read_at IS NULL;

-- name: GetMessagePreferences :one
SELECT * FROM communications.message_preferences WHERE society_id = @society_id AND user_id = @user_id;

-- name: SetMessagePreferences :exec
INSERT INTO communications.message_preferences (tenant_id, society_id, user_id, notice_emails, meeting_emails, approval_emails, gate_emails, maintenance_emails, bill_emails, club_emails, purchasing_emails, staff_emails, push_urgent_only)
VALUES (@tenant_id, @society_id, @user_id, @notice_emails, @meeting_emails, @approval_emails, @gate_emails, @maintenance_emails, @bill_emails, @club_emails, @purchasing_emails, @staff_emails, @push_urgent_only)
ON CONFLICT (society_id, user_id) DO UPDATE SET notice_emails = EXCLUDED.notice_emails,
    meeting_emails = EXCLUDED.meeting_emails, approval_emails = EXCLUDED.approval_emails, gate_emails = EXCLUDED.gate_emails,
    maintenance_emails = EXCLUDED.maintenance_emails, bill_emails = EXCLUDED.bill_emails, club_emails = EXCLUDED.club_emails,
    purchasing_emails = EXCLUDED.purchasing_emails, staff_emails = EXCLUDED.staff_emails, push_urgent_only = EXCLUDED.push_urgent_only, updated_at = now();

-- name: CountDeliveriesAbout :many
SELECT d.channel, count(*) FILTER (WHERE d.status = 'sent') AS sent,
    count(*) FILTER (WHERE d.status = 'waiting' AND e.dead_lettered_at IS NULL) AS waiting,
    count(*) FILTER (WHERE d.status = 'failed' OR d.status = 'waiting' AND e.dead_lettered_at IS NOT NULL) AS failed
FROM communications.notifications n
JOIN communications.deliveries d ON d.notification_id = n.id
JOIN integrations.outbox_events e ON e.id = d.event_id
WHERE n.subject_type = @subject_type AND n.subject_id = @subject_id
GROUP BY d.channel ORDER BY d.channel;

-- name: ListFailedDeliveries :many
-- What could not be delivered lately. It says whom and about what topic, and not what the message says.
SELECT d.id, d.channel, d.reason, d.created_at, COALESCE(e.dead_lettered_at, d.finished_at)::timestamptz AS failed_at, n.topic, n.user_id, u.display_name
FROM communications.deliveries d
JOIN communications.notifications n ON n.id = d.notification_id
JOIN integrations.outbox_events e ON e.id = d.event_id
JOIN identity.users u ON u.id = n.user_id
WHERE d.society_id = @society_id AND (d.status = 'failed' OR d.status = 'waiting' AND e.dead_lettered_at IS NOT NULL)
    AND d.created_at > now() - interval '30 days' AND (d.created_at, d.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY d.created_at DESC, d.id DESC
LIMIT @row_limit;

-- name: CountRecentDeliveries :many
SELECT d.channel, count(*) FILTER (WHERE d.status = 'sent') AS sent,
    count(*) FILTER (WHERE d.status = 'waiting' AND e.dead_lettered_at IS NULL) AS waiting,
    count(*) FILTER (WHERE d.status = 'failed' OR d.status = 'waiting' AND e.dead_lettered_at IS NOT NULL) AS failed
FROM communications.deliveries d JOIN integrations.outbox_events e ON e.id = d.event_id
WHERE d.society_id = @society_id AND d.created_at > now() - interval '30 days'
GROUP BY d.channel ORDER BY d.channel;

-- name: RetryDeliveries :execrows
-- Queues again what was given up on: one message, those about a record, or all of a society.
WITH failed AS (
    SELECT d.id, d.event_id FROM communications.deliveries d
    JOIN communications.notifications n ON n.id = d.notification_id
    JOIN integrations.outbox_events e ON e.id = d.event_id
    WHERE d.society_id = @society_id AND (d.status = 'failed' OR d.status = 'waiting' AND e.dead_lettered_at IS NOT NULL)
        AND (sqlc.narg('delivery_id')::uuid IS NULL OR d.id = sqlc.narg('delivery_id')::uuid)
        AND (sqlc.narg('subject_id')::uuid IS NULL AND d.created_at > now() - interval '30 days' OR n.subject_id = sqlc.narg('subject_id')::uuid AND n.subject_type = @subject_type::text)
    FOR UPDATE OF d, e
), again AS (
    UPDATE communications.deliveries d SET status = 'waiting', reason = NULL, finished_at = NULL FROM failed WHERE d.id = failed.id AND d.status = 'failed'
)
UPDATE integrations.outbox_events e SET published_at = NULL, processed_at = NULL, dead_lettered_at = NULL, replays = e.replays + 1
FROM failed WHERE e.id = failed.event_id;

-- name: GetTemplate :one
SELECT title, body FROM communications.templates WHERE society_id = @society_id AND kind = @kind;

-- name: ListTemplates :many
SELECT t.kind, t.title, t.body, t.updated_at, u.display_name AS updated_by_name
FROM communications.templates t LEFT JOIN identity.users u ON u.id = t.updated_by WHERE t.society_id = @society_id;

-- name: SetTemplate :exec
INSERT INTO communications.templates (tenant_id, society_id, kind, title, body, updated_by)
VALUES (@tenant_id, @society_id, @kind, @title, @body, @updated_by)
ON CONFLICT (society_id, kind) DO UPDATE SET title = EXCLUDED.title, body = EXCLUDED.body, updated_by = EXCLUDED.updated_by, updated_at = now();

-- name: ClearTemplate :execrows
DELETE FROM communications.templates WHERE society_id = @society_id AND kind = @kind;

-- name: GetChannelSettings :one
SELECT sms, whatsapp FROM communications.channel_settings WHERE society_id = @society_id;

-- name: SetChannelSettings :exec
INSERT INTO communications.channel_settings (tenant_id, society_id, sms, whatsapp, updated_by)
VALUES (@tenant_id, @society_id, @sms, @whatsapp, @updated_by)
ON CONFLICT (society_id) DO UPDATE SET sms = EXCLUDED.sms, whatsapp = EXCLUDED.whatsapp, updated_by = EXCLUDED.updated_by, updated_at = now();

-- name: CountPhones :many
SELECT channel, count(*) AS people FROM communications.phones WHERE society_id = @society_id AND agreed_at IS NOT NULL GROUP BY channel;

-- name: GetMessagePhone :one
SELECT * FROM communications.phones WHERE society_id = @society_id AND user_id = @user_id;

-- name: SetMessagePhone :execrows
-- Starts over with a number that still has to be confirmed. At most so many codes go out on one day.
INSERT INTO communications.phones AS h (tenant_id, society_id, user_id, channel, number_sealed, ending)
VALUES (@tenant_id, @society_id, @user_id, @channel, @number_sealed, @ending::text)
ON CONFLICT (society_id, user_id) DO UPDATE SET channel = EXCLUDED.channel, number_sealed = EXCLUDED.number_sealed, ending = EXCLUDED.ending,
    code_hash = NULL, code_expires_at = NULL, wrong_codes = 0, agreed_at = NULL, updated_at = now(),
    codes_on = CURRENT_DATE, codes_sent = CASE WHEN h.codes_on = CURRENT_DATE THEN h.codes_sent + 1 ELSE 1 END
WHERE h.codes_on <> CURRENT_DATE OR h.codes_sent < @codes_a_day::smallint;

-- name: SetPhoneCode :exec
UPDATE communications.phones SET code_hash = @code_hash, code_expires_at = @code_expires_at, wrong_codes = 0
WHERE society_id = @society_id AND user_id = @user_id;

-- name: CountWrongPhoneCode :exec
UPDATE communications.phones SET wrong_codes = wrong_codes + 1 WHERE society_id = @society_id AND user_id = @user_id;

-- name: ConfirmMessagePhone :exec
UPDATE communications.phones SET agreed_at = now(), code_hash = NULL, code_expires_at = NULL, updated_at = now()
WHERE society_id = @society_id AND user_id = @user_id;

-- name: ClearMessagePhone :execrows
UPDATE communications.phones SET agreed_at = NULL, number_sealed = NULL, ending = NULL, code_hash = NULL, code_expires_at = NULL, updated_at = now()
WHERE society_id = @society_id AND user_id = @user_id AND number_sealed IS NOT NULL;

-- name: ReleasePushDevice :exec
SELECT communications.release_push_device(@endpoint::text);

-- name: AddPushDevice :exec
INSERT INTO communications.push_devices (user_id, session_id, service, endpoint, p256dh, auth) VALUES (@user_id, @session_id, @service, @endpoint, @p256dh, @auth);

-- name: RemovePushDevices :exec
-- Those of one sign-in.
DELETE FROM communications.push_devices WHERE user_id = @user_id AND session_id = @session_id;

-- name: GetPushDevice :one
-- That of one sign-in, or an empty text.
SELECT COALESCE((SELECT endpoint FROM communications.push_devices WHERE user_id = @user_id AND session_id = @session_id LIMIT 1), '')::text;

-- name: ListLivePushDevices :many
SELECT d.id, d.service, d.endpoint, d.p256dh, d.auth FROM communications.push_devices d JOIN identity.sessions s ON s.id = d.session_id
WHERE d.user_id = @user_id AND s.revoked_at IS NULL AND s.expires_at > now();

-- name: DropPushDevice :exec
DELETE FROM communications.push_devices WHERE id = @id;

-- name: PurgePushDevices :execrows
-- Devices whose sign-in has ended.
DELETE FROM communications.push_devices d USING identity.sessions s WHERE s.id = d.session_id AND (s.revoked_at IS NOT NULL OR s.expires_at <= now());
