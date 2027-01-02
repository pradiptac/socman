-- name: OpenApproval :one
INSERT INTO organization.approval_requests (tenant_id, society_id, club_id, subject_type, subject_id, summary, permission,
    self_decision_allowed, requested_by, barred)
VALUES (@tenant_id, @society_id, sqlc.narg('club_id'), @subject_type, @subject_id, @summary, @permission, @self_decision_allowed, @requested_by, @barred)
RETURNING id;

-- name: LockOpenApproval :one
SELECT * FROM organization.approval_requests
WHERE subject_type = @subject_type AND subject_id = @subject_id AND status = 'pending'
FOR UPDATE;

-- name: CloseApproval :exec
UPDATE organization.approval_requests SET status = @status, decided_by = @decided_by, decided_at = now(), reason = @reason
WHERE id = @id;

-- name: ListOpenApprovals :many
SELECT a.id, a.subject_type, a.subject_id, a.summary, a.requested_by, a.requested_at, a.self_decision_allowed, a.barred,
    COALESCE(u.display_name, '')::text AS requested_by_name, o.unit_id, k.vendor_id
FROM organization.approval_requests a
LEFT JOIN identity.users u ON u.id = a.requested_by
LEFT JOIN property.ownerships o ON a.subject_type = 'ownership' AND o.id = a.subject_id
LEFT JOIN procurement.vendor_bank_details k ON a.subject_type = 'vendor_bank' AND k.id = a.subject_id
WHERE a.society_id = @society_id AND a.status = 'pending'
    AND CASE WHEN a.club_id IS NULL THEN a.permission = ANY(@permissions::text[]) ELSE a.club_id::text || ' ' || a.permission = ANY(@in_clubs::text[]) END
    AND (a.requested_at, a.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY a.requested_at DESC, a.id DESC
LIMIT @row_limit;

-- name: GetApproval :one
SELECT * FROM organization.approval_requests WHERE id = @id;

-- name: ListApprovalsOfSubject :many
SELECT a.id, a.status, a.requested_by, a.requested_at, a.decided_at, a.reason,
    COALESCE(r.display_name, '')::text AS requested_by_name, COALESCE(d.display_name, '')::text AS decided_by_name
FROM organization.approval_requests a
LEFT JOIN identity.users r ON r.id = a.requested_by
LEFT JOIN identity.users d ON d.id = a.decided_by
WHERE a.subject_type = @subject_type AND a.subject_id = @subject_id
ORDER BY a.requested_at DESC;

-- name: ListCommittees :many
SELECT c.*, (SELECT count(DISTINCT m.resident_id) FROM organization.committee_members m
    WHERE m.committee_id = c.id AND m.valid_from <= @today::date
        AND (m.valid_until IS NULL OR m.valid_until > @today::date)) AS member_count
FROM organization.committees c
WHERE c.society_id = @society_id
ORDER BY c.status, c.name;

-- name: GetCommittee :one
SELECT * FROM organization.committees WHERE id = @id;

-- name: CreateCommittee :one
INSERT INTO organization.committees (tenant_id, society_id, name, purpose)
VALUES (@tenant_id, @society_id, @name, @purpose)
RETURNING *;

-- name: UpdateCommittee :one
UPDATE organization.committees SET name = @name, purpose = @purpose, status = @status, version = version + 1, updated_at = now()
WHERE id = @id AND version = @version
RETURNING *;

-- name: ListCommitteeMembers :many
SELECT m.id, m.resident_id, r.display_name, m.position, m.valid_from, m.valid_until
FROM organization.committee_members m
JOIN resident.residents r ON r.id = m.resident_id
WHERE m.committee_id = @committee_id
ORDER BY m.valid_from DESC,
    array_position(ARRAY['president', 'vice_president', 'secretary', 'joint_secretary', 'treasurer', 'member'], m.position),
    r.display_name;

-- name: CreateCommitteeMember :one
INSERT INTO organization.committee_members (tenant_id, society_id, committee_id, resident_id, position, valid_from,
    valid_until, created_by)
VALUES (@tenant_id, @society_id, @committee_id, @resident_id, @position, @valid_from, @valid_until, @created_by)
RETURNING id;

-- name: GetCommitteeMember :one
SELECT m.*, c.name AS committee_name FROM organization.committee_members m
JOIN organization.committees c ON c.id = m.committee_id
WHERE m.id = @id;

-- name: EndCommitteeMember :execrows
UPDATE organization.committee_members SET valid_until = @valid_until
WHERE id = @id AND valid_from <= @valid_until AND (valid_until IS NULL OR valid_until > @today::date);

-- name: EndCommitteeMembers :execrows
UPDATE organization.committee_members SET valid_until = GREATEST(valid_from, @valid_until::date)
WHERE committee_id = @committee_id AND (valid_until IS NULL OR valid_until > @valid_until::date);

-- name: ListMeetings :many
SELECT m.*, c.name AS committee_name,
    EXISTS (SELECT 1 FROM organization.meeting_minutes x WHERE x.meeting_id = m.id) AS has_minutes
FROM organization.meetings m
LEFT JOIN organization.committees c ON c.id = m.committee_id
WHERE m.society_id = @society_id AND (@closed_too::boolean OR m.kind <> 'committee')
    AND (m.starts_at, m.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY m.starts_at DESC, m.id DESC
LIMIT @row_limit;

-- name: GetMeeting :one
SELECT m.*, c.name AS committee_name FROM organization.meetings m
LEFT JOIN organization.committees c ON c.id = m.committee_id
WHERE m.id = @id;

-- name: LockMeeting :one
SELECT * FROM organization.meetings WHERE id = @id FOR UPDATE;

-- name: CreateMeeting :one
INSERT INTO organization.meetings (tenant_id, society_id, committee_id, kind, title, starts_at, venue, video_url, created_by)
VALUES (@tenant_id, @society_id, @committee_id, @kind, @title, @starts_at, @venue, @video_url, @created_by)
RETURNING id;

-- name: UpdateMeeting :execrows
UPDATE organization.meetings SET title = @title, starts_at = @starts_at, venue = @venue, video_url = @video_url, version = version + 1, updated_at = now()
WHERE id = @id AND version = @version;

-- name: CancelMeeting :execrows
UPDATE organization.meetings SET status = 'cancelled', cancel_reason = @reason::text, version = version + 1, updated_at = now()
WHERE id = @id AND status = 'scheduled';

-- name: MarkMeetingHeld :exec
UPDATE organization.meetings SET status = 'held', version = version + 1, updated_at = now()
WHERE id = @id AND status = 'scheduled';

-- name: ListAgenda :many
SELECT title FROM organization.agenda_items WHERE meeting_id = @meeting_id ORDER BY position;

-- name: ClearAgenda :exec
DELETE FROM organization.agenda_items WHERE meeting_id = @meeting_id;

-- name: AddAgenda :exec
INSERT INTO organization.agenda_items (tenant_id, society_id, meeting_id, position, title)
SELECT @tenant_id, @society_id, @meeting_id, i.ordinality, i.title
FROM unnest(@titles::text[]) WITH ORDINALITY AS i (title, ordinality);

-- name: AddMinutes :one
INSERT INTO organization.meeting_minutes (tenant_id, society_id, meeting_id, revision, body, recorded_by)
SELECT @tenant_id, @society_id, @meeting_id, COALESCE(max(revision), 0) + 1, @body, @recorded_by
FROM organization.meeting_minutes WHERE meeting_id = @meeting_id
RETURNING revision;

-- name: ListMinutes :many
SELECT n.revision, n.body, n.recorded_at, COALESCE(u.display_name, '')::text AS recorded_by_name
FROM organization.meeting_minutes n
LEFT JOIN identity.users u ON u.id = n.recorded_by
WHERE n.meeting_id = @meeting_id
ORDER BY n.revision DESC;

-- name: ListResolutions :many
SELECT * FROM organization.resolutions r
WHERE r.society_id = @society_id AND (@drafts_too::boolean OR r.status = 'published')
    AND (r.created_at, r.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY r.created_at DESC, r.id DESC
LIMIT @row_limit;

-- name: GetResolution :one
SELECT r.*, m.title AS meeting_title FROM organization.resolutions r
LEFT JOIN organization.meetings m ON m.id = r.meeting_id
WHERE r.id = @id;

-- name: CreateResolution :one
INSERT INTO organization.resolutions (tenant_id, society_id, meeting_id, title, body, created_by)
VALUES (@tenant_id, @society_id, @meeting_id, @title, @body, @created_by)
RETURNING id;

-- name: UpdateResolution :execrows
UPDATE organization.resolutions SET meeting_id = @meeting_id, title = @title, body = @body,
    version = version + 1, updated_at = now()
WHERE id = @id AND version = @version AND status = 'draft';

-- name: MoveResolution :execrows
UPDATE organization.resolutions SET status = @to_status, version = version + 1, updated_at = now(),
    published_at = CASE WHEN @to_status = 'published' THEN now() END
WHERE id = @id AND status = ANY(@from_statuses::text[]);

-- name: ApproveResolution :one
-- The caller holds the society's lock, so that two approvals cannot take the same number.
UPDATE organization.resolutions r SET status = 'approved', approved_at = now(), version = version + 1, updated_at = now(),
    number = (SELECT COALESCE(max(x.number), 0) + 1 FROM organization.resolutions x WHERE x.society_id = r.society_id)
WHERE r.id = @id AND r.status = 'in_review'
RETURNING r.number;

-- name: LockSociety :one
SELECT id FROM platform.societies WHERE id = @id FOR UPDATE;

-- name: ListNotices :many
-- Without drafts_too, what residents see: published notices for them that have not expired.
SELECT n.*, d.read_at, d.acknowledged_at,
    ARRAY(SELECT COALESCE(b.name, y.name || ' ' || u.code)::text FROM organization.notice_places w
        LEFT JOIN property.buildings b ON b.id = w.building_id
        LEFT JOIN property.units u ON u.id = w.unit_id LEFT JOIN property.buildings y ON y.id = u.building_id
        WHERE w.notice_id = n.id ORDER BY 1 LIMIT 6)::text[] AS place_names,
    COALESCE((SELECT g.name FROM organization.groups g WHERE g.id = n.group_id), '')::text AS group_name
FROM organization.notices n
LEFT JOIN organization.notice_reads d ON d.notice_id = n.id AND d.user_id = @user_id
WHERE n.society_id = @society_id
    AND (@drafts_too::boolean OR n.status = 'published' AND (n.expires_on IS NULL OR n.expires_on >= @today::date)
        AND (organization.notice_is_for_all(n.id)
            OR EXISTS (SELECT 1 FROM organization.notice_people a WHERE a.notice_id = n.id AND a.user_id = @user_id))
        AND NOT (n.by_lead AND EXISTS (SELECT 1 FROM community.blocks b WHERE b.society_id = n.society_id AND b.user_id = @user_id AND b.blocked_id = n.created_by)))
    AND (COALESCE(n.published_at, n.created_at), n.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY COALESCE(n.published_at, n.created_at) DESC, n.id DESC
LIMIT @row_limit;

-- name: GetNotice :one
SELECT n.*, d.read_at, d.acknowledged_at, COALESCE(p.display_name, '')::text AS published_by_name,
    organization.notice_is_for_all(n.id) AS for_all,
    (EXISTS (SELECT 1 FROM organization.notice_people a WHERE a.notice_id = n.id AND a.user_id = @user_id)
        OR EXISTS (SELECT 1 FROM organization.group_leads m WHERE m.group_id = n.group_id AND m.user_id = @user_id))::boolean AS for_reader,
    (n.by_lead AND EXISTS (SELECT 1 FROM community.blocks b WHERE b.society_id = n.society_id AND b.user_id = @user_id AND b.blocked_id = n.created_by))::boolean AS blocked,
    COALESCE((SELECT g.name FROM organization.groups g WHERE g.id = n.group_id), '')::text AS group_name,
    (SELECT count(*) FROM organization.notice_reads x WHERE x.notice_id = n.id) AS read_count,
    (SELECT count(x.acknowledged_at) FROM organization.notice_reads x WHERE x.notice_id = n.id) AS acknowledged_count
FROM organization.notices n
LEFT JOIN organization.notice_reads d ON d.notice_id = n.id AND d.user_id = @user_id
LEFT JOIN identity.users p ON p.id = n.published_by
WHERE n.id = @id;

-- name: CreateNotice :one
INSERT INTO organization.notices (tenant_id, society_id, category, title, body, needs_acknowledgement, urgent, audience, expires_on, created_by)
VALUES (@tenant_id, @society_id, @category, @title, @body, @needs_acknowledgement, @urgent, @audience, @expires_on, @created_by)
RETURNING id;

-- name: UpdateNotice :execrows
UPDATE organization.notices SET category = @category, title = @title, body = @body,
    needs_acknowledgement = @needs_acknowledgement, urgent = @urgent, audience = @audience, expires_on = @expires_on, version = version + 1, updated_at = now()
WHERE id = @id AND version = @version AND status = 'draft';

-- name: ClearNoticePlaces :exec
DELETE FROM organization.notice_places WHERE notice_id = @notice_id;

-- name: AddNoticePlaces :execrows
-- IDs that name nothing in use in the society add nothing.
INSERT INTO organization.notice_places (tenant_id, society_id, notice_id, building_id, unit_id)
SELECT n.tenant_id, n.society_id, n.id, w.building_id, w.unit_id
FROM organization.notices n
JOIN (SELECT b.society_id, b.id AS building_id, NULL::uuid AS unit_id FROM property.buildings b WHERE b.id = ANY(@building_ids::uuid[])
    UNION ALL SELECT u.society_id, NULL::uuid AS building_id, u.id AS unit_id FROM property.units u
        WHERE u.id = ANY(@unit_ids::uuid[]) AND u.status <> 'retired') w ON w.society_id = n.society_id
WHERE n.id = @notice_id;

-- name: ListNoticePlaces :many
SELECT w.building_id, w.unit_id, COALESCE(b.name, y.name || ' ' || u.code)::text AS name
FROM organization.notice_places w
LEFT JOIN property.buildings b ON b.id = w.building_id
LEFT JOIN property.units u ON u.id = w.unit_id LEFT JOIN property.buildings y ON y.id = u.building_id
WHERE w.notice_id = @notice_id ORDER BY w.building_id IS NULL, 3;

-- name: CountNoticePeople :one
SELECT count(DISTINCT a.user_id) FROM organization.notice_people a WHERE a.notice_id = @notice_id;

-- name: KeepNoticePeople :many
-- Of some people, those whom the notice is for.
SELECT person::uuid AS user_id FROM unnest(@people::uuid[]) AS person
WHERE (organization.notice_is_for_all(@notice_id) OR person IN (SELECT a.user_id FROM organization.notice_people a WHERE a.notice_id = @notice_id))
    AND NOT EXISTS (SELECT 1 FROM organization.notices n JOIN community.blocks b ON b.society_id = n.society_id AND b.blocked_id = n.created_by
        WHERE n.id = @notice_id AND n.by_lead AND b.user_id = person);

-- name: PublishNotice :execrows
UPDATE organization.notices SET status = 'published', published_by = @published_by::uuid, published_at = now(),
    version = version + 1, updated_at = now()
WHERE id = @id AND status = 'draft';

-- name: WithdrawNotice :execrows
UPDATE organization.notices SET status = 'withdrawn', withdrawn_reason = @reason::text, version = version + 1, updated_at = now()
WHERE id = @id AND status IN ('draft', 'published');

-- name: ReadNotice :exec
INSERT INTO organization.notice_reads (tenant_id, society_id, notice_id, user_id, acknowledged_at)
VALUES (@tenant_id, @society_id, @notice_id, @user_id, CASE WHEN @acknowledge::boolean THEN now() END)
ON CONFLICT (notice_id, user_id) DO UPDATE
SET acknowledged_at = COALESCE(notice_reads.acknowledged_at, EXCLUDED.acknowledged_at);

-- name: ListDepartments :many
SELECT * FROM organization.departments WHERE society_id = @society_id ORDER BY status, lower(name);

-- name: ListTeamMembers :many
-- Everyone whose role counts for one team today.
SELECT a.scope_id::uuid AS department_id, a.user_id, u.display_name, r.name AS role_name
FROM iam.role_assignments a
JOIN iam.roles r ON r.id = a.role_id
JOIN identity.users u ON u.id = a.user_id
WHERE a.society_id = @society_id AND a.scope_type = 'department' AND a.status = 'active'
    AND a.valid_from <= now() AND (a.valid_until IS NULL OR a.valid_until > now())
    AND EXISTS (SELECT 1 FROM iam.current_memberships m WHERE m.user_id = a.user_id AND m.tenant_id = a.tenant_id
        AND (m.society_id IS NULL OR m.society_id = a.society_id))
ORDER BY u.display_name, r.name;

-- name: GetDepartment :one
SELECT * FROM organization.departments WHERE id = @id;

-- name: CreateDepartment :one
INSERT INTO organization.departments (tenant_id, society_id, club_id, name) VALUES (@tenant_id, @society_id, @club_id, @name) RETURNING id;

-- name: UpdateDepartment :execrows
UPDATE organization.departments SET name = @name, status = @status, version = version + 1 WHERE id = @id AND version = @version;

-- name: DepartmentIsNeeded :one
-- While kinds of requests or open work go to it.
SELECT (EXISTS (SELECT 1 FROM maintenance.categories c WHERE c.department_id = @id::uuid AND c.status = 'active')
    OR EXISTS (SELECT 1 FROM maintenance.tickets t WHERE t.department_id = @id::uuid AND t.ended_at IS NULL))::boolean;
