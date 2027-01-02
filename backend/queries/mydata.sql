-- What is stored about a person, for the file that they can ask for. Each row is one line of a table: the place, and the cells as
-- text. None of these queries returns the name, the number or the words of anybody else. See ADR-0083.

-- name: LockCopies :exec
-- So that several at once do not all find the last free place of the day.
SELECT pg_advisory_xact_lock(hashtextextended('copy:' || @user_id::uuid, 0));

-- name: CountCopiesToday :one
SELECT count(*) FROM identity.data_copies WHERE user_id = @user_id AND created_at > now() - interval '24 hours';

-- name: AddDataCopy :exec
INSERT INTO identity.data_copies (id, user_id, storage_key, expires_at) VALUES (@id, @user_id, @storage_key, @expires_at);

-- name: LockExpiredDataCopies :many
SELECT id, storage_key FROM identity.data_copies WHERE removed_at IS NULL AND expires_at < now() ORDER BY expires_at LIMIT 200 FOR UPDATE SKIP LOCKED;

-- name: DataCopyRemoved :exec
UPDATE identity.data_copies SET removed_at = now() WHERE id = @id;

-- name: AccountForCopy :one
SELECT u.display_name, u.primary_email, u.primary_phone, u.language, u.created_at, u.email_verified_at,
    EXISTS (SELECT 1 FROM identity.mfa_factors f WHERE f.user_id = u.id AND f.confirmed_at IS NOT NULL) AS second_step
FROM identity.users u WHERE u.id = @user_id;

-- name: SignInsForCopy :many
-- Times are in UTC, because a login belongs to no society.
SELECT 'sessions'::text AS section, s.created_at AS at, ARRAY[to_char(s.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI'),
    to_char(s.last_seen_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI'), COALESCE(host(s.ip_address), ''), COALESCE(s.user_agent, '')]::text[] AS cells
FROM identity.sessions s WHERE s.user_id = @user_id
UNION ALL
SELECT 'security', e.occurred_at, ARRAY[to_char(e.occurred_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI'), e.event_type, e.outcome,
    COALESCE(host(e.ip_address), ''), COALESCE(e.user_agent, '')]::text[]
FROM audit.security_events e WHERE e.user_id = @user_id
ORDER BY 2 DESC;

-- name: RecordsForCopy :many
WITH me AS MATERIALIZED (SELECT r.* FROM resident.residents r WHERE r.user_id = @user_id::uuid),
-- Where the person is known. It keeps the searches below to these places.
places AS MATERIALIZED (SELECT society_id AS id FROM iam.role_assignments WHERE user_id = @user_id::uuid AND society_id IS NOT NULL
    UNION SELECT society_id FROM resident.residents WHERE user_id = @user_id::uuid UNION SELECT society_id FROM hr.employees WHERE user_id = @user_id::uuid
    UNION SELECT society_id FROM procurement.vendor_contacts WHERE user_id = @user_id::uuid),
-- Without it, every bill of every society would be looked at.
owned AS MATERIALIZED (SELECT l.* FROM property.unit_links l WHERE l.user_id = @user_id::uuid AND l.owns),
staff AS MATERIALIZED (SELECT e.* FROM hr.employees e WHERE e.user_id = @user_id::uuid),
found AS (
    SELECT 'roles'::text AS section, a.tenant_id, a.society_id, a.valid_from AS at, ARRAY[r.name, a.valid_from::text, COALESCE(a.valid_until::text, ''), a.status]::text[] AS cells
    FROM iam.role_assignments a JOIN iam.roles r ON r.id = a.role_id WHERE a.user_id = @user_id::uuid
    UNION ALL SELECT 'details', m.tenant_id, m.society_id, m.created_at, ARRAY[m.display_name, COALESCE(m.email, ''), COALESCE(m.phone, ''), m.created_at::text] FROM me m
    UNION ALL SELECT 'homes', l.tenant_id, l.society_id, l.valid_from::timestamptz, ARRAY[u.code, CASE WHEN l.owns THEN 'owner' WHEN l.rents THEN 'tenant' ELSE 'lives here' END,
        to_char(l.valid_from, 'YYYY-MM-DD'), COALESCE(to_char(l.valid_until, 'YYYY-MM-DD'), '')]
    FROM property.unit_links l JOIN property.units u ON u.id = l.unit_id WHERE l.user_id = @user_id::uuid
    UNION ALL SELECT 'consents', c.tenant_id, c.society_id, c.granted_at, ARRAY[c.purpose, c.granted_at::text, COALESCE(c.withdrawn_at::text, '')]
    FROM resident.consents c JOIN me ON me.id = c.resident_id
    UNION ALL SELECT 'consents', p.tenant_id, p.society_id, p.agreed_at, ARRAY['Messages by ' || CASE p.channel WHEN 'sms' THEN 'SMS' ELSE 'WhatsApp' END || ' to the number that ends in ' || p.ending, p.agreed_at::text, '']
    FROM communications.phones p WHERE p.user_id = @user_id::uuid AND p.agreed_at IS NOT NULL
    UNION ALL SELECT 'checks', c.tenant_id, c.society_id, c.checked_at, ARRAY[c.document_type, c.checked_at::text]
    FROM resident.identity_checks c JOIN me ON me.id = c.resident_id
    UNION ALL SELECT 'contacts', c.tenant_id, c.society_id, c.created_at, ARRAY[COALESCE(c.relationship, ''), c.created_at::text]
    FROM resident.emergency_contacts c JOIN me ON me.id = c.resident_id
    UNION ALL SELECT 'vehicles', v.tenant_id, v.society_id, v.created_at, ARRAY[v.kind, v.registration, COALESCE(v.description, ''), v.created_at::text, COALESCE(v.removed_at::text, '')]
    FROM resident.vehicles v JOIN me ON me.id = v.resident_id
    UNION ALL SELECT 'pets', p.tenant_id, p.society_id, p.created_at, ARRAY[p.name, p.kind, p.created_at::text, COALESCE(p.removed_at::text, '')]
    FROM community.pets p WHERE p.society_id IN (SELECT id FROM places) AND p.created_by = @user_id::uuid
    UNION ALL SELECT 'cards', c.tenant_id, c.society_id, c.issued_at, ARRAY[c.ending, c.issued_at::text, COALESCE(c.blocked_at::text, '')]
    FROM security.access_cards c JOIN me ON me.id = c.resident_id
    UNION ALL SELECT 'passes', p.tenant_id, p.society_id, p.created_at, ARRAY[p.created_at::text, p.purpose, p.party_size::text, to_char(p.first_day, 'YYYY-MM-DD'), to_char(p.last_day, 'YYYY-MM-DD')]
    FROM security.passes p WHERE p.society_id IN (SELECT id FROM places) AND p.created_by = @user_id::uuid
    UNION ALL SELECT 'works', w.tenant_id, w.society_id, w.asked_at, ARRAY[u.code, w.title, COALESCE(w.details, ''), COALESCE(w.company, ''), array_to_string(w.workers, ', '), w.asked_at::text, w.status]
    FROM security.works w JOIN property.units u ON u.id = w.unit_id WHERE w.society_id IN (SELECT id FROM places) AND w.asked_by = @user_id::uuid
    UNION ALL SELECT 'tasks', t.tenant_id, t.society_id, t.created_at, ARRAY[t.title, to_char(t.due_on, 'YYYY-MM-DD'), t.created_at::text, t.status]
    FROM organization.tasks t WHERE t.assignee_id = @user_id::uuid
    UNION ALL SELECT 'answers', v.tenant_id, v.society_id, v.answered_at, ARRAY[v.answered_at::text, v.purpose, v.status]
    FROM security.visits v WHERE v.society_id IN (SELECT id FROM places) AND v.answered_by = @user_id::uuid AND v.answered_at IS NOT NULL
    UNION ALL SELECT 'requests', t.tenant_id, t.society_id, t.created_at, ARRAY[t.number::text, t.title, COALESCE(t.description, ''), t.created_at::text, t.status]
    FROM maintenance.tickets t WHERE t.society_id IN (SELECT id FROM places) AND t.created_by = @user_id::uuid
    UNION ALL SELECT 'comments', c.tenant_id, c.society_id, c.created_at, ARRAY[t.number::text, c.created_at::text, COALESCE(c.text, '')]
    FROM maintenance.ticket_updates c JOIN maintenance.tickets t ON t.id = c.ticket_id WHERE c.actor_id = @user_id::uuid AND c.kind = 'comment'
    UNION ALL SELECT 'moves', r.tenant_id, r.society_id, r.created_at, ARRAY[u.code, r.kind, COALESCE(to_char(r.planned_on, 'YYYY-MM-DD'), ''), COALESCE(r.note, ''), r.created_at::text, r.status]
    FROM property.move_requests r JOIN property.units u ON u.id = r.unit_id WHERE r.society_id IN (SELECT id FROM places) AND r.requested_by = @user_id::uuid
    UNION ALL SELECT 'alarms', e.tenant_id, e.society_id, e.raised_at, ARRAY[e.raised_at::text, e.kind, COALESCE(e.place, ''), COALESCE(e.closed_at::text, '')]
    FROM security.emergencies e WHERE e.society_id IN (SELECT id FROM places) AND e.raised_by = @user_id::uuid
    UNION ALL SELECT 'bookings', b.tenant_id, b.society_id, b.starts_at, ARRAY[p.name, b.starts_at::text, b.ends_at::text, b.status, round(b.price_minor / 100.0, 2)::text]
    FROM amenity.bookings b JOIN amenity.places p ON p.id = b.place_id WHERE b.society_id IN (SELECT id FROM places) AND b.created_by = @user_id::uuid
    UNION ALL SELECT 'bills', i.tenant_id, i.society_id, i.issue_on::timestamptz, ARRAY[COALESCE(i.label, ''), u.code, to_char(i.issue_on, 'YYYY-MM-DD'), to_char(i.due_on, 'YYYY-MM-DD'),
        round(i.total_minor / 100.0, 2)::text, round(i.open_minor / 100.0, 2)::text, i.status]
    FROM finance.invoices i JOIN property.units u ON u.id = i.unit_id
    WHERE i.unit_id = ANY (ARRAY(SELECT unit_id FROM owned)) AND i.status <> 'draft' AND (
        EXISTS (SELECT 1 FROM owned l WHERE l.unit_id = i.unit_id AND i.issue_on >= l.valid_from AND (l.valid_until IS NULL OR i.issue_on < l.valid_until))
        OR EXISTS (SELECT 1 FROM finance.invoice_readers r WHERE r.invoice_id = i.id AND r.user_id = @user_id::uuid))
    UNION ALL SELECT 'reported', c.tenant_id, c.society_id, c.created_at, ARRAY[to_char(c.paid_on, 'YYYY-MM-DD'), c.method, COALESCE(c.reference, ''), round(c.amount_minor / 100.0, 2)::text, c.status]
    FROM finance.payment_claims c WHERE c.reported_by = @user_id::uuid
    UNION ALL SELECT 'payments', p.tenant_id, p.society_id, p.received_on::timestamptz, ARRAY[p.number::text, u.code, to_char(p.received_on, 'YYYY-MM-DD'), p.method, COALESCE(p.reference, ''),
        round(p.amount_minor / 100.0, 2)::text, p.status]
    FROM finance.payments p JOIN property.units u ON u.id = p.unit_id
    WHERE p.unit_id = ANY (ARRAY(SELECT unit_id FROM owned)) AND EXISTS (SELECT 1 FROM owned l WHERE l.unit_id = p.unit_id
        AND p.received_on >= l.valid_from AND (l.valid_until IS NULL OR p.received_on < l.valid_until))
    UNION ALL SELECT 'adverts', a.tenant_id, a.society_id, a.created_at, ARRAY[a.title, a.body, a.created_at::text, a.status] FROM community.adverts a WHERE a.author_id = @user_id::uuid
    UNION ALL SELECT 'adverts', s.tenant_id, s.society_id, s.created_at, ARRAY[s.name, s.about, s.created_at::text, s.status] FROM community.shops s WHERE s.owner_id = @user_id::uuid
    UNION ALL SELECT 'messages', m.tenant_id, m.society_id, m.created_at, ARRAY[m.created_at::text, m.words] FROM community.advert_messages m WHERE m.society_id IN (SELECT id FROM places) AND m.user_id = @user_id::uuid
    UNION ALL SELECT 'orders', o.tenant_id, o.society_id, o.created_at, ARRAY[o.number::text, o.created_at::text, round(o.total_minor / 100.0, 2)::text, COALESCE(o.note, ''), o.status]
    FROM community.shop_orders o WHERE o.buyer_id = @user_id::uuid
    UNION ALL SELECT 'polls', p.tenant_id, p.society_id, p.closes_at, ARRAY[p.title, COALESCE(p.closes_at::text, '')]
    FROM poll.participations x JOIN poll.polls p ON p.id = x.poll_id WHERE x.user_id = @user_id::uuid
    UNION ALL SELECT 'notices', r.tenant_id, r.society_id, r.read_at, ARRAY[n.title, r.read_at::text, COALESCE(r.acknowledged_at::text, '')]
    FROM organization.notice_reads r JOIN organization.notices n ON n.id = r.notice_id WHERE r.user_id = @user_id::uuid
    UNION ALL SELECT 'clubs', c.tenant_id, c.society_id, m.created_at, ARRAY[c.name, m.number::text, p.name, m.status, m.created_at::text]
    FROM club.people x JOIN me ON me.id = x.resident_id JOIN club.memberships m ON m.id = x.membership_id JOIN club.clubs c ON c.id = m.club_id JOIN club.plans p ON p.id = m.plan_id
    UNION ALL SELECT 'club_bookings', b.tenant_id, b.society_id, s.starts_at, ARRAY[c.name, s.starts_at::text, s.ends_at::text, b.places::text, b.status, round(b.price_minor / 100.0, 2)::text]
    FROM club.people x JOIN me ON me.id = x.resident_id JOIN club.bookings b ON b.membership_id = x.membership_id AND b.person_id = x.id JOIN club.sessions s ON s.id = b.session_id JOIN club.clubs c ON c.id = b.club_id
    UNION ALL SELECT 'club_bills', b.tenant_id, b.society_id, b.issued_on::timestamptz, ARRAY[c.name, b.number::text, b.title, to_char(b.issued_on, 'YYYY-MM-DD'), round(b.total_minor / 100.0, 2)::text, round(b.open_minor / 100.0, 2)::text]
    FROM club.people x JOIN me ON me.id = x.resident_id JOIN club.bills b ON b.membership_id = x.membership_id AND b.club_id = x.club_id JOIN club.clubs c ON c.id = b.club_id WHERE x.is_main
    UNION ALL SELECT 'vendors', c.tenant_id, c.society_id, c.created_at, ARRAY[v.name, c.name, COALESCE(c.email, ''), COALESCE(c.phone, ''), c.created_at::text, COALESCE(c.removed_at::text, '')]
    FROM procurement.vendor_contacts c JOIN procurement.vendors v ON v.id = c.vendor_id WHERE c.user_id = @user_id::uuid
    UNION ALL SELECT 'work', e.tenant_id, e.society_id, e.joined_on::timestamptz, ARRAY[e.number::text, e.name, e.job_title, COALESCE(e.email, ''), COALESCE(e.phone, ''), to_char(e.joined_on, 'YYYY-MM-DD'),
        COALESCE(to_char(e.left_on, 'YYYY-MM-DD'), '')] FROM staff e
    UNION ALL SELECT 'attendance', a.tenant_id, a.society_id, a.happened_at, ARRAY[a.happened_at::text, a.kind, a.source, CASE WHEN x.event_id IS NULL THEN '' ELSE 'cancelled' END]
    FROM hr.attendance_events a JOIN staff ON staff.id = a.employee_id LEFT JOIN hr.attendance_cancellations x ON x.event_id = a.id
    UNION ALL SELECT 'leave', l.tenant_id, l.society_id, l.first_day::timestamptz, ARRAY[t.name, to_char(l.first_day, 'YYYY-MM-DD'), to_char(l.last_day, 'YYYY-MM-DD'), l.days::text, COALESCE(l.note, ''), l.status]
    FROM hr.leave_requests l JOIN staff ON staff.id = l.employee_id JOIN hr.leave_types t ON t.id = l.leave_type_id
    UNION ALL SELECT 'pay', p.tenant_id, p.society_id, r.month::timestamptz, ARRAY[to_char(r.month, 'YYYY-MM'), p.days_present::text, p.days_expected::text, round(p.pay_minor / 100.0, 2)::text]
    FROM hr.payroll_records p JOIN staff ON staff.id = p.employee_id JOIN hr.payroll_runs r ON r.id = p.run_id AND r.status = 'approved'
    UNION ALL SELECT 'shifts', s.tenant_id, s.society_id, s.starts_at, ARRAY[COALESCE(s.place, ''), s.starts_at::text, s.ends_at::text]
    FROM hr.shifts s JOIN staff ON staff.id = s.employee_id WHERE s.cancelled_at IS NULL
    UNION ALL SELECT 'shifts', s.tenant_id, s.society_id, s.started_at, ARRAY[g.name, s.started_at::text, COALESCE(s.ended_at::text, '')]
    FROM security.shifts s JOIN security.gates g ON g.id = s.gate_id WHERE s.society_id IN (SELECT id FROM places) AND s.user_id = @user_id::uuid
    UNION ALL SELECT 'letters', l.tenant_id, l.society_id, l.requested_at, ARRAY[COALESCE(l.number::text, ''), l.title, u.code,
        -- What it is for, only if it is about the person: one can ask for somebody else in the home.
        CASE WHEN EXISTS (SELECT 1 FROM me WHERE me.society_id = l.society_id AND lower(me.display_name) = lower(l.name)) THEN COALESCE(l.details, '') ELSE '' END, l.requested_at::text, COALESCE(to_char(l.issued_on, 'YYYY-MM-DD'), ''), l.status]
    FROM organization.letters l JOIN property.units u ON u.id = l.unit_id WHERE l.society_id IN (SELECT id FROM places) AND l.requested_by = @user_id::uuid
        -- The office writes letters for others, and those are not about the one who wrote them.
        AND EXISTS (SELECT 1 FROM property.unit_links x WHERE x.user_id = @user_id::uuid AND x.unit_id = l.unit_id)
    UNION ALL SELECT 'handovers', h.tenant_id, h.society_id, h.created_at, ARRAY[h.office, CASE WHEN h.from_user = @user_id::uuid THEN 'handed over' ELSE 'took over' END, h.created_at::text, h.status]
    FROM organization.handovers h WHERE h.society_id IN (SELECT id FROM places) AND @user_id::uuid IN (h.from_user, h.to_user)
    UNION ALL SELECT 'problems', r.tenant_id, r.society_id, r.created_at, ARRAY[r.created_at::text, r.page, r.words, r.status]
    FROM platform.problem_reports r WHERE r.reported_by = @user_id::uuid
    UNION ALL SELECT 'told', n.tenant_id, n.society_id, date_trunc('month', n.created_at), ARRAY[to_char(date_trunc('month', n.created_at), 'YYYY-MM'), count(*)::text]
    FROM communications.notifications n WHERE n.society_id IN (SELECT id FROM places) AND n.user_id = @user_id::uuid GROUP BY n.tenant_id, n.society_id, date_trunc('month', n.created_at)
)
SELECT f.section, COALESCE(f.society_id, f.tenant_id, '00000000-0000-0000-0000-000000000000')::uuid AS society_id, COALESCE(s.name, t.name, '')::text AS place, COALESCE(s.timezone, 'UTC')::text AS timezone, f.cells
FROM found f LEFT JOIN platform.societies s ON s.id = f.society_id LEFT JOIN platform.tenants t ON t.id = f.tenant_id
ORDER BY 3, 2, f.section, f.at DESC;
