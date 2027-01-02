-- Letters of the office, papers and attendance of a general meeting, handing over, the calendar and the search.

-- name: ListLetterTemplates :many
SELECT t.*, c.display_name AS confirmed_by_name FROM organization.letter_templates t LEFT JOIN identity.users c ON c.id = t.confirmed_by
WHERE t.society_id = @society_id AND (@everything::boolean OR t.status = 'active' AND t.may_ask) AND t.status <> 'retired' ORDER BY lower(t.title);

-- name: GetLetterTemplate :one
SELECT * FROM organization.letter_templates WHERE id = @id;

-- name: LockLetterTemplate :one
SELECT * FROM organization.letter_templates WHERE id = @id FOR UPDATE;

-- name: AddLetterTemplate :one
INSERT INTO organization.letter_templates (tenant_id, society_id, kind, title, body, may_ask, created_by)
VALUES (@tenant_id, @society_id, @kind, @title, @body, @may_ask, @created_by) RETURNING id;

-- name: UpdateLetterTemplate :exec
-- New words have to be confirmed again, and so has a new title, which stands on the letter and is what a check shows.
UPDATE organization.letter_templates SET title = @title, body = @body, may_ask = @may_ask, version = version + 1,
    status = CASE WHEN (title, body) = (@title, @body) THEN status ELSE 'draft' END,
    confirmed_by = CASE WHEN (title, body) = (@title, @body) THEN confirmed_by END, confirmed_at = CASE WHEN (title, body) = (@title, @body) THEN confirmed_at END
WHERE id = @id;

-- name: ConfirmLetterTemplate :exec
UPDATE organization.letter_templates SET status = 'active', confirmed_by = @confirmed_by::uuid, confirmed_at = now(), version = version + 1 WHERE id = @id;

-- name: RetireLetterTemplate :exec
UPDATE organization.letter_templates SET status = 'retired', version = version + 1 WHERE id = @id;

-- name: ListLetters :many
-- With only_for, just those that this login asked for.
SELECT l.*, u.code AS unit_code, r.display_name AS requested_by_name FROM organization.letters l
JOIN property.units u ON u.id = l.unit_id JOIN identity.users r ON r.id = l.requested_by
WHERE l.society_id = @society_id AND (l.requested_at, l.id) < (@before_at::timestamptz, @before_id::uuid)
    AND (NOT @open_only::boolean OR l.status = 'asked')
    AND (sqlc.narg('only_for')::uuid IS NULL OR l.requested_by = sqlc.narg('only_for')::uuid)
ORDER BY l.requested_at DESC, l.id DESC LIMIT @row_limit;

-- name: GetLetter :one
SELECT sqlc.embed(l), u.code AS unit_code, u.building_id, r.display_name AS requested_by_name, d.display_name AS decided_by_name, c.display_name AS cancelled_by_name, s.name AS society_name, s.registered_name, s.registration_number, s.address,
    t.body AS template_body, t.status AS template_status, t.version AS template_version
FROM organization.letters l JOIN property.units u ON u.id = l.unit_id JOIN identity.users r ON r.id = l.requested_by
JOIN platform.societies s ON s.id = l.society_id JOIN organization.letter_templates t ON t.id = l.template_id LEFT JOIN identity.users d ON d.id = l.decided_by LEFT JOIN identity.users c ON c.id = l.cancelled_by
WHERE l.id = @id;

-- name: LockLetter :one
SELECT * FROM organization.letters WHERE id = @id FOR UPDATE;

-- name: AskForLetter :one
INSERT INTO organization.letters (tenant_id, society_id, template_id, unit_id, kind, title, name, details, requested_by)
VALUES (@tenant_id, @society_id, @template_id, @unit_id, @kind, @title, @name, @details, @requested_by) RETURNING id;

-- name: LockLetterNumbers :exec
-- Two letters at once would both take the next number.
SELECT pg_advisory_xact_lock(hashtextextended('letters:' || @society_id::uuid::text, 0));

-- name: IssueLetter :one
UPDATE organization.letters l SET status = 'issued', decided_by = @decided_by::uuid, decided_at = now(), body = @body::text, issued_on = @issued_on::date,
    valid_until = sqlc.narg('valid_until')::date, check_code = @check_code::text,
    number = (SELECT COALESCE(max(x.number), 0) + 1 FROM organization.letters x WHERE x.society_id = l.society_id)
WHERE l.id = @id RETURNING l.number::integer;

-- name: EndLetter :exec
UPDATE organization.letters SET status = @status, decided_by = sqlc.narg('decided_by')::uuid,
    decided_at = CASE WHEN sqlc.narg('decided_by')::uuid IS NULL THEN NULL ELSE now() END, reason = sqlc.narg('reason') WHERE id = @id;

-- name: CancelLetter :exec
-- Who issued it stays.
UPDATE organization.letters SET status = 'cancelled', cancelled_by = @cancelled_by::uuid, cancelled_at = now(), reason = @reason::text WHERE id = @id;

-- name: CheckLetter :one
-- For whoever holds the paper. It says nothing of what stands in it.
SELECT l.number::integer AS number, l.title, l.issued_on::date AS issued_on, l.valid_until, l.status, s.name AS society_name,
    COALESCE(l.valid_until < (now() AT TIME ZONE s.timezone)::date, false)::boolean AS expired
FROM organization.letters l JOIN platform.societies s ON s.id = l.society_id WHERE l.check_code = @check_code::text;

-- name: GetMeetingPapers :one
SELECT sqlc.embed(x), u.display_name AS prepared_by_name FROM organization.meeting_papers x JOIN identity.users u ON u.id = x.prepared_by WHERE x.meeting_id = @meeting_id;

-- name: SaveMeetingPapers :execrows
-- Once owners have them, they stay as they are.
INSERT INTO organization.meeting_papers (meeting_id, tenant_id, society_id, content, prepared_by) VALUES (@meeting_id, @tenant_id, @society_id, @content, @prepared_by)
ON CONFLICT (meeting_id) DO UPDATE SET content = excluded.content, prepared_by = excluded.prepared_by, prepared_at = now()
WHERE meeting_papers.shared_at IS NULL;

-- name: ShareMeetingPapers :execrows
UPDATE organization.meeting_papers SET shared_by = @shared_by::uuid, shared_at = now() WHERE meeting_id = @meeting_id AND shared_at IS NULL;

-- name: OwnsInSociety :one
SELECT EXISTS (SELECT 1 FROM property.current_access WHERE society_id = @society_id AND user_id = @user_id::uuid AND relation = 'owner');

-- name: ListResolutionsSince :many
-- Until today, because a meeting is often months after the end of the year that it is about.
SELECT r.number, r.title, r.approved_at FROM organization.resolutions r JOIN platform.societies s ON s.id = r.society_id
WHERE r.society_id = @society_id AND r.status = 'published' AND r.approved_at >= @from_day::date::timestamp AT TIME ZONE s.timezone ORDER BY r.approved_at, r.id LIMIT 500;

-- name: ListMeetingAttendance :many
SELECT a.unit_id, u.code AS unit_code, a.name, a.came_as, a.noted_at FROM organization.meeting_attendance a JOIN property.units u ON u.id = a.unit_id
WHERE a.meeting_id = @meeting_id ORDER BY u.code;

-- name: CountMeetingAttendance :one
SELECT (SELECT count(*) FROM organization.meeting_attendance a WHERE a.meeting_id = @meeting_id)::bigint AS came,
    (SELECT count(*) FROM property.units u WHERE u.society_id = @society_id AND u.status = 'active')::bigint AS homes;

-- name: NoteMeetingAttendance :exec
INSERT INTO organization.meeting_attendance (meeting_id, unit_id, tenant_id, society_id, name, came_as, noted_by)
VALUES (@meeting_id, @unit_id, @tenant_id, @society_id, @name, @came_as, @noted_by)
ON CONFLICT (meeting_id, unit_id) DO UPDATE SET name = excluded.name, came_as = excluded.came_as, noted_by = excluded.noted_by, noted_at = clock_timestamp();

-- name: RemoveMeetingAttendance :execrows
DELETE FROM organization.meeting_attendance WHERE meeting_id = @meeting_id AND unit_id = @unit_id;

-- name: ListHandoverPeople :many
-- Everybody who works for the society or lives or owns here, and has a login.
SELECT u.id, u.display_name FROM identity.users u WHERE u.status = 'active' AND (
    EXISTS (SELECT 1 FROM iam.memberships m WHERE m.user_id = u.id AND m.society_id = @society_id AND m.status = 'active')
    OR EXISTS (SELECT 1 FROM property.current_access a WHERE a.user_id = u.id AND a.society_id = @society_id))
    AND strpos(lower(u.display_name), lower(@search::text)) > 0
ORDER BY u.display_name, u.id LIMIT 20;

-- name: ListHandovers :many
SELECT h.id, h.office, h.status, h.created_at, h.handed_over_at, h.accepted_at, f.display_name AS from_name, t.display_name AS to_name
FROM organization.handovers h JOIN identity.users f ON f.id = h.from_user JOIN identity.users t ON t.id = h.to_user
WHERE h.society_id = @society_id AND (@everything::boolean OR h.from_user = @user_id::uuid OR h.to_user = @user_id::uuid)
ORDER BY h.created_at DESC, h.id DESC LIMIT 200;

-- name: GetHandover :one
SELECT sqlc.embed(h), f.display_name AS from_name, t.display_name AS to_name, b.display_name AS handed_over_by_name
FROM organization.handovers h JOIN identity.users f ON f.id = h.from_user JOIN identity.users t ON t.id = h.to_user
LEFT JOIN identity.users b ON b.id = h.handed_over_by WHERE h.id = @id;

-- name: LockHandover :one
SELECT * FROM organization.handovers WHERE id = @id FOR UPDATE;

-- name: StartHandover :one
INSERT INTO organization.handovers (tenant_id, society_id, office, from_user, to_user, created_by)
VALUES (@tenant_id, @society_id, @office, @from_user, @to_user, @created_by) RETURNING id;

-- name: HandOver :exec
UPDATE organization.handovers SET status = 'handed_over', content = @content::jsonb, words = @words, handed_over_by = @handed_over_by::uuid, handed_over_at = now() WHERE id = @id;

-- name: AcceptHandover :exec
UPDATE organization.handovers SET status = 'accepted', accepted_words = @words, accepted_at = now() WHERE id = @id;

-- name: CancelHandover :exec
UPDATE organization.handovers SET status = 'cancelled', cancelled_by = @cancelled_by::uuid, cancelled_at = now(), cancel_reason = @reason::text WHERE id = @id;

-- name: ListContractsEnding :many
-- What ends in some days, or ended not long ago.
SELECT 'maintenance'::text AS kind, c.id, c.provider AS name, c.ends_on FROM maintenance.contracts c
WHERE c.society_id = @society_id AND @maintenance::boolean AND c.ends_on BETWEEN @from_day::date AND @until_day::date
UNION ALL
SELECT 'vendor', c.id, v.name || ', ' || c.title, c.ends_on FROM procurement.contracts c JOIN procurement.vendors v ON v.id = c.vendor_id
WHERE c.society_id = @society_id AND @vendors::boolean AND c.status = 'active' AND c.ends_on BETWEEN @from_day::date AND @until_day::date
ORDER BY 4, 3 LIMIT 200;

-- name: ListRolesOfPeople :many
-- Who can do what in a society, also through a role in the whole account. With people, only for them.
SELECT u.id AS user_id, u.display_name, string_agg(DISTINCT r.name, ', ' ORDER BY r.name)::text AS roles
FROM iam.role_assignments a JOIN iam.roles r ON r.id = a.role_id JOIN identity.users u ON u.id = a.user_id
WHERE (a.society_id = @society_id OR a.society_id IS NULL AND a.tenant_id = @tenant_id::uuid) AND a.status = 'active' AND (a.valid_until IS NULL OR a.valid_until > now())
    AND (@everybody::boolean OR a.user_id = ANY(@people::uuid[]))
GROUP BY u.id, u.display_name ORDER BY u.display_name, u.id LIMIT 1001;

-- name: CountOpenTickets :one
SELECT count(*) FROM maintenance.tickets WHERE society_id = @society_id AND ended_at IS NULL;

-- name: ListCalendar :many
-- What happens between two days and concerns the reader. Each part has the same condition as the screen it comes from.
SELECT x.kind::text AS kind, x.id::uuid AS id, x.title::text AS title, (x.starts_at IS NULL)::boolean AS all_day,
    COALESCE(x.starts_at, x.day::timestamptz)::timestamptz AS starts_at, x.ends_at, x.day::date AS day, x.place::text AS place, x.amount_minor::bigint AS amount_minor, x.currency::text AS currency FROM (
    SELECT 'meeting' AS kind, m.id, m.title, m.starts_at, NULL::timestamptz AS ends_at, (m.starts_at AT TIME ZONE @zone::text)::date AS day, COALESCE(m.venue, '') AS place, 0 AS amount_minor, '' AS currency
    FROM organization.meetings m WHERE m.society_id = @society_id AND @meetings::boolean AND m.status <> 'cancelled' AND (@closed_meetings::boolean OR m.kind <> 'committee')
        AND m.starts_at >= @from_at::timestamptz AND m.starts_at < @until_at::timestamptz
    UNION ALL
    SELECT 'booking', b.id, p.name, b.starts_at, b.ends_at, (b.starts_at AT TIME ZONE @zone::text)::date, u.code::text, 0, ''
    FROM amenity.bookings b JOIN amenity.places p ON p.id = b.place_id JOIN property.units u ON u.id = b.unit_id
    WHERE b.society_id = @society_id AND b.status IN ('requested', 'booked') AND b.starts_at >= @from_at::timestamptz AND b.starts_at < @until_at::timestamptz
        AND @bookings::boolean AND b.created_by = @user_id::uuid AND EXISTS (SELECT 1 FROM property.current_access a WHERE a.unit_id = b.unit_id AND a.user_id = @user_id::uuid)
    UNION ALL
    SELECT 'club_booking', b.id, COALESCE(e.title, r.name, c.name), s.starts_at, s.ends_at, (s.starts_at AT TIME ZONE @zone::text)::date, c.name, 0, ''
    FROM club.bookings b JOIN club.sessions s ON s.id = b.session_id JOIN club.clubs c ON c.id = b.club_id JOIN club.people x ON x.id = b.person_id AND x.removed_at IS NULL
        JOIN resident.residents y ON y.id = x.resident_id AND y.user_id = @user_id::uuid
        LEFT JOIN club.events e ON e.id = s.event_id LEFT JOIN club.resources r ON r.id = s.resource_id
    WHERE b.society_id = @society_id AND @clubs::boolean AND b.status = 'booked' AND s.status <> 'cancelled' AND s.starts_at >= @from_at::timestamptz AND s.starts_at < @until_at::timestamptz
    UNION ALL
    SELECT 'bill', i.id, COALESCE(i.label, i.number::text, ''), NULL, NULL, i.due_on, u.code::text, i.open_minor, k.currency::text
    FROM finance.invoices i JOIN property.units u ON u.id = i.unit_id JOIN finance.books k ON k.id = i.book_id
    WHERE i.society_id = @society_id AND @bills::boolean AND i.status = 'published' AND i.open_minor > 0 AND i.due_on BETWEEN @from_day::date AND @until_day::date
        AND EXISTS (SELECT 1 FROM property.unit_owners o WHERE o.unit_id = i.unit_id AND o.user_id = @user_id::uuid)
        AND EXISTS (SELECT 1 FROM finance.invoice_readers o WHERE o.invoice_id = i.id AND o.user_id = @user_id::uuid)
    UNION ALL
    SELECT 'shift', s.id, COALESCE(s.place, e.job_title), s.starts_at, s.ends_at, (s.starts_at AT TIME ZONE @zone::text)::date, '', 0, ''
    FROM hr.shifts s JOIN hr.employees e ON e.id = s.employee_id AND e.user_id = @user_id::uuid
    WHERE s.society_id = @society_id AND s.cancelled_at IS NULL AND s.starts_at >= @from_at::timestamptz AND s.starts_at < @until_at::timestamptz
    UNION ALL
    SELECT 'poll', p.id, p.title, NULL, NULL, p.last_day, '', 0, ''
    FROM poll.polls p WHERE p.society_id = @society_id AND p.status = 'open' AND p.last_day BETWEEN @from_day::date AND @until_day::date
        AND (@polls::boolean AND p.group_id IS NULL OR EXISTS (SELECT 1 FROM poll.voters v WHERE v.poll_id = p.id AND v.user_id = @user_id::uuid))
    UNION ALL
    SELECT 'contract', c.id, c.provider, NULL, NULL, c.ends_on, '', 0, ''
    FROM maintenance.contracts c WHERE c.society_id = @society_id AND @contracts::boolean AND c.ends_on BETWEEN @from_day::date AND @until_day::date
    UNION ALL
    SELECT 'vendor_contract', c.id, c.title, NULL, NULL, c.ends_on, v.name, 0, ''
    FROM procurement.contracts c JOIN procurement.vendors v ON v.id = c.vendor_id
    WHERE c.society_id = @society_id AND @vendor_contracts::boolean AND c.status = 'active' AND c.ends_on BETWEEN @from_day::date AND @until_day::date
    UNION ALL
    -- One entry for a day, because hundreds can end on the last of a month. The same condition as AgreementStillEnds.
    SELECT 'agreement', (array_agg(a.id ORDER BY u.code))[1], array_to_string((array_agg(u.code::text ORDER BY u.code))[1:5], ', ') || CASE WHEN count(*) > 5 THEN ' +' || count(*) - 5 ELSE '' END, NULL, NULL, a.ends_on, '', 0, ''
    FROM property.rental_agreements a JOIN property.units u ON u.id = a.unit_id JOIN property.occupancies o ON o.id = a.occupancy_id
    WHERE a.society_id = @society_id AND @agreements::boolean AND a.removed_at IS NULL AND a.ends_on BETWEEN @from_day::date AND @until_day::date
        AND (o.valid_until IS NULL OR o.valid_until >= a.ends_on)
        AND NOT EXISTS (SELECT 1 FROM property.rental_agreements b WHERE b.occupancy_id = a.occupancy_id AND b.removed_at IS NULL AND b.ends_on > a.ends_on)
    GROUP BY a.ends_on
    UNION ALL
    SELECT 'deposit', d.id, d.bank, NULL, NULL, d.ends_on, '', 0, ''
    FROM finance.fixed_deposits d JOIN finance.books b ON b.id = d.book_id AND b.club_id IS NULL
    WHERE d.society_id = @society_id AND @deposits::boolean AND d.ends_on BETWEEN @from_day::date AND @until_day::date
        AND EXISTS (SELECT 1 FROM finance.counted_deposit_steps c WHERE c.fixed_deposit_id = d.id AND c.kind = 'placed')
        AND NOT EXISTS (SELECT 1 FROM finance.counted_deposit_steps c WHERE c.fixed_deposit_id = d.id AND c.kind IN ('removed', 'ended') AND NOT c.waiting)
    UNION ALL
    SELECT 'task', t.id, t.title, NULL, NULL, t.due_on, '', 0, ''
    FROM organization.tasks t WHERE t.society_id = @society_id AND @tasks::boolean AND t.status = 'open' AND t.assignee_id = @user_id::uuid AND t.due_on BETWEEN @from_day::date AND @until_day::date
) x ORDER BY x.day, x.starts_at NULLS FIRST, x.title, x.id LIMIT 1000;

-- name: FindAnything :many
-- At most eight of each kind. Each part has the same condition as the list it comes from. A bill is found by its whole number: the
-- digits at the end of the words come as bill_number, or 0, so that no search reads through all bills.
(SELECT 'home'::text AS kind, u.id, u.code::text AS title, b.name::text AS more FROM property.units u JOIN property.buildings b ON b.id = u.building_id
    WHERE u.society_id = @society_id AND @homes::boolean AND strpos(lower(u.code::text), lower(@words::text)) > 0 ORDER BY length(u.code::text), u.code LIMIT 8)
UNION ALL
(SELECT 'person', r.id, r.display_name, COALESCE((SELECT string_agg(DISTINCT u.code::text, ', ') FROM property.current_links l JOIN property.units u ON u.id = l.unit_id WHERE l.resident_id = r.id), '')
    FROM resident.residents r WHERE r.society_id = @society_id AND @residents::boolean
        AND (strpos(lower(r.display_name), lower(@words::text)) > 0 OR strpos(lower(r.email), lower(@words::text)) > 0) ORDER BY lower(r.display_name), r.id LIMIT 8)
UNION ALL
(SELECT 'bill', i.id, COALESCE(i.label, i.number::text, ''), u.code::text FROM finance.invoices i JOIN property.units u ON u.id = i.unit_id
    WHERE i.book_id IN (SELECT b.id FROM finance.books b WHERE b.society_id = @society_id) AND @bills::boolean AND i.status <> 'draft' AND i.number = @bill_number::integer
        AND (i.number::text = @words::text OR lower(i.label) = lower(@words::text)) ORDER BY i.created_at DESC LIMIT 8)
UNION ALL
(SELECT 'payer_bill', i.id, COALESCE(i.label, i.number::text, ''), i.bill_to FROM finance.payer_bills i JOIN finance.books b ON b.id = i.book_id AND b.society_id = @society_id AND b.club_id IS NULL
    WHERE i.society_id = @society_id AND @bills::boolean AND i.status NOT IN ('draft', 'discarded')
        AND (i.number::text = @words::text OR lower(i.label) = lower(@words::text) OR strpos(lower(i.bill_to), lower(@words::text)) > 0) ORDER BY i.created_at DESC LIMIT 8)
UNION ALL
(SELECT 'request', t.id, t.title, '#' || t.number FROM maintenance.tickets t
    WHERE t.society_id = @society_id AND @requests::boolean AND (t.number::text = ltrim(@words::text, '#') OR strpos(lower(t.title), lower(@words::text)) > 0) ORDER BY t.created_at DESC LIMIT 8)
UNION ALL
(SELECT 'vehicle', v.id, v.registration, u.code::text FROM resident.current_vehicles v JOIN property.units u ON u.id = v.unit_id
    WHERE v.society_id = @society_id AND @vehicles::boolean AND @plate::text <> '' AND strpos(v.registration, @plate::text) > 0 ORDER BY v.registration LIMIT 8);

-- name: ListApprovalsForHandover :many
-- What still waits for a decision that somebody can take, or everything.
SELECT a.summary, a.requested_at FROM organization.approval_requests a
WHERE a.society_id = @society_id AND a.status = 'pending' AND a.club_id IS NULL AND (@everything::boolean OR a.permission = ANY(@permissions::text[]))
ORDER BY a.requested_at, a.id LIMIT 200;

-- name: ListOwnerLogins :many
SELECT DISTINCT user_id::uuid AS user_id FROM property.current_access WHERE society_id = @society_id AND relation = 'owner';

-- name: GetOwnBook :one
-- The book of the society itself.
SELECT * FROM finance.books WHERE society_id = @society_id AND club_id IS NULL;

-- name: KnownInSociety :many
SELECT u.id FROM identity.users u WHERE u.id = ANY(@people::uuid[]) AND u.status = 'active' AND (
    EXISTS (SELECT 1 FROM iam.memberships m WHERE m.user_id = u.id AND m.society_id = @society_id AND m.status = 'active')
    OR EXISTS (SELECT 1 FROM property.current_access a WHERE a.user_id = u.id AND a.society_id = @society_id));

-- Tasks of the office and the committee.

-- name: ListTaskPeople :many
-- Who can have a task: everybody who can see them.
SELECT DISTINCT u.id, u.display_name FROM iam.role_assignments a JOIN iam.role_permissions rp ON rp.role_id = a.role_id
JOIN iam.permissions p ON p.id = rp.permission_id AND p.code = 'society.task.view' JOIN identity.users u ON u.id = a.user_id AND u.status = 'active'
WHERE (a.society_id = @society_id OR a.society_id IS NULL AND a.tenant_id = @tenant_id::uuid) AND a.status = 'active' AND (a.valid_until IS NULL OR a.valid_until > now())
ORDER BY u.display_name, u.id LIMIT 500;

-- name: ListTasks :many
-- All that are open, or all of a meeting or resolution.
SELECT t.id, t.title, t.due_on, t.status, t.assignee_id, u.display_name AS assignee_name, t.closed_at, t.created_at FROM organization.tasks t JOIN identity.users u ON u.id = t.assignee_id
WHERE t.society_id = @society_id AND (sqlc.narg('meeting_id')::uuid IS NULL AND sqlc.narg('resolution_id')::uuid IS NULL AND t.status = 'open'
    OR t.meeting_id = sqlc.narg('meeting_id')::uuid OR t.resolution_id = sqlc.narg('resolution_id')::uuid)
ORDER BY t.status <> 'open', t.due_on, t.created_at, t.id LIMIT 500;

-- name: ListClosedTasks :many
SELECT t.id, t.title, t.due_on, t.status, t.assignee_id, u.display_name AS assignee_name, t.closed_at::timestamptz AS closed_at, t.created_at FROM organization.tasks t JOIN identity.users u ON u.id = t.assignee_id
WHERE t.society_id = @society_id AND t.status <> 'open' AND (t.closed_at, t.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY t.closed_at DESC, t.id DESC LIMIT @row_limit;

-- name: GetTask :one
SELECT sqlc.embed(t), u.display_name AS assignee_name, c.display_name AS created_by_name, x.display_name AS closed_by_name,
    m.title AS meeting_title, m.kind AS meeting_kind, r.title AS resolution_title
FROM organization.tasks t JOIN identity.users u ON u.id = t.assignee_id JOIN identity.users c ON c.id = t.created_by LEFT JOIN identity.users x ON x.id = t.closed_by
LEFT JOIN organization.meetings m ON m.id = t.meeting_id LEFT JOIN organization.resolutions r ON r.id = t.resolution_id
WHERE t.id = @id;

-- name: LockTask :one
SELECT * FROM organization.tasks WHERE id = @id FOR UPDATE;

-- name: AddTask :one
INSERT INTO organization.tasks (tenant_id, society_id, title, details, assignee_id, due_on, meeting_id, resolution_id, created_by)
VALUES (@tenant_id, @society_id, @title, @details, @assignee_id, @due_on, @meeting_id, @resolution_id, @created_by) RETURNING id;

-- name: UpdateTask :exec
UPDATE organization.tasks SET title = @title, details = @details, assignee_id = @assignee_id, due_on = @due_on, version = version + 1 WHERE id = @id;

-- name: CloseTask :exec
UPDATE organization.tasks SET status = @status, closed_by = @closed_by::uuid, closed_at = now(), version = version + 1 WHERE id = @id;

-- name: ReopenTask :exec
UPDATE organization.tasks SET status = 'open', closed_by = NULL, closed_at = NULL, version = version + 1 WHERE id = @id;

-- name: CountTaskMoves :one
-- How often the day of a task was changed, so that reminders of an earlier plan stay silent.
SELECT count(*) FROM organization.task_notes WHERE task_id = @task_id AND kind = 'moved';

-- name: AddTaskNote :exec
INSERT INTO organization.task_notes (tenant_id, society_id, task_id, kind, words, created_by) VALUES (@tenant_id, @society_id, @task_id, @kind, @words, @created_by);

-- name: ListTaskNotes :many
SELECT n.id, n.kind, n.words, n.created_at, u.display_name AS created_by_name FROM organization.task_notes n JOIN identity.users u ON u.id = n.created_by
WHERE n.task_id = @task_id ORDER BY n.created_at, n.id LIMIT 500;

-- name: ListTasksOfPerson :many
-- For handing over an office.
SELECT t.title, t.due_on FROM organization.tasks t WHERE t.society_id = @society_id AND t.assignee_id = @assignee_id AND t.status = 'open' ORDER BY t.due_on, t.id LIMIT 200;
