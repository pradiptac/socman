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
-- Puts one message in each inbox and queues an email for those who want one. Repeating it for the same
-- event changes nothing.
WITH told AS (
    INSERT INTO communications.notifications (tenant_id, society_id, user_id, event_id, topic, title, path,
        subject_type, subject_id, always_email)
    SELECT @tenant_id, @society_id, person, @event_id, @topic, @title, @path, @subject_type, @subject_id, @always_email
    FROM unnest(@user_ids::uuid[]) AS person
    ON CONFLICT (event_id, user_id) DO NOTHING
    RETURNING id, user_id
), mailed AS (
    INSERT INTO communications.deliveries (tenant_id, society_id, notification_id, channel, event_id)
    SELECT @tenant_id, @society_id, t.id, 'email', gen_random_uuid()
    FROM told t
    JOIN identity.users u ON u.id = t.user_id AND u.status = 'active' AND u.primary_email IS NOT NULL
    WHERE communications.wants_email(t.user_id, @society_id, @topic, @always_email)
    RETURNING id, event_id
)
INSERT INTO integrations.outbox_events (id, tenant_id, aggregate_type, aggregate_id, event_type)
SELECT event_id, @tenant_id, 'delivery', id, @email_event_type FROM mailed;

-- name: GetDelivery :one
SELECT d.status, n.title, n.path, n.topic, n.always_email, n.society_id, s.name AS society_name,
    u.display_name, u.primary_email,
    (u.status = 'active' AND communications.still_matters(n.subject_type, n.subject_id)
        AND communications.wants_email(n.user_id, n.society_id, n.topic, n.always_email)
        AND EXISTS (SELECT 1 FROM iam.user_contexts c WHERE c.user_id = n.user_id AND c.society_id = n.society_id))::boolean AS wanted
FROM communications.deliveries d
JOIN communications.notifications n ON n.id = d.notification_id
JOIN platform.societies s ON s.id = n.society_id
JOIN identity.users u ON u.id = n.user_id
WHERE d.id = @id;

-- name: FinishDelivery :exec
UPDATE communications.deliveries SET status = @status, finished_at = now() WHERE id = @id;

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
INSERT INTO communications.message_preferences (tenant_id, society_id, user_id, notice_emails, meeting_emails, approval_emails, gate_emails, maintenance_emails, bill_emails, club_emails, purchasing_emails, staff_emails)
VALUES (@tenant_id, @society_id, @user_id, @notice_emails, @meeting_emails, @approval_emails, @gate_emails, @maintenance_emails, @bill_emails, @club_emails, @purchasing_emails, @staff_emails)
ON CONFLICT (society_id, user_id) DO UPDATE SET notice_emails = EXCLUDED.notice_emails,
    meeting_emails = EXCLUDED.meeting_emails, approval_emails = EXCLUDED.approval_emails, gate_emails = EXCLUDED.gate_emails,
    maintenance_emails = EXCLUDED.maintenance_emails, bill_emails = EXCLUDED.bill_emails, club_emails = EXCLUDED.club_emails,
    purchasing_emails = EXCLUDED.purchasing_emails, staff_emails = EXCLUDED.staff_emails, updated_at = now();

-- name: CountEmailsAbout :one
SELECT count(*) FILTER (WHERE d.status = 'sent') AS sent,
    count(*) FILTER (WHERE d.status = 'waiting' AND e.dead_lettered_at IS NULL) AS waiting,
    count(*) FILTER (WHERE d.status = 'waiting' AND e.dead_lettered_at IS NOT NULL) AS failed
FROM communications.notifications n
JOIN communications.deliveries d ON d.notification_id = n.id
JOIN integrations.outbox_events e ON e.id = d.event_id
WHERE n.subject_type = @subject_type AND n.subject_id = @subject_id;

-- name: RetryEmailsAbout :execrows
-- Queues the emails that were given up on.
UPDATE integrations.outbox_events e SET published_at = NULL, dead_lettered_at = NULL, replays = e.replays + 1
FROM communications.deliveries d
JOIN communications.notifications n ON n.id = d.notification_id
WHERE e.id = d.event_id AND e.dead_lettered_at IS NOT NULL AND n.subject_type = @subject_type AND n.subject_id = @subject_id;
