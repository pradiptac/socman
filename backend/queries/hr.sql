-- name: ListEmployees :many
-- Staff of the society, or of one club. A supervisor gets only their own people.
SELECT e.id, e.number, e.name, e.job_title, e.kind, e.joined_on, e.left_on, e.phone, d.name AS department_name, s.name AS supervisor_name,
    (e.user_id IS NOT NULL)::boolean AS has_login
FROM hr.employees e
LEFT JOIN organization.departments d ON d.id = e.department_id
LEFT JOIN hr.employees s ON s.id = e.supervisor_id
WHERE e.society_id = @society_id AND e.club_id IS NOT DISTINCT FROM sqlc.narg('club_id')::uuid
    AND (sqlc.narg('supervisor')::uuid IS NULL OR s.user_id = sqlc.narg('supervisor')::uuid)
    AND (e.left_on IS NOT NULL AND e.left_on < @today::date) = @former::boolean
    AND (@search::text = '' OR e.name ILIKE '%' || @search || '%' OR e.job_title ILIKE '%' || @search || '%')
ORDER BY lower(e.name), e.number LIMIT 1000;

-- name: CreateEmployee :one
INSERT INTO hr.employees (tenant_id, society_id, club_id, number, name, email, phone, job_title, kind, department_id, supervisor_id, days_off, joined_on, created_by)
VALUES (@tenant_id, @society_id, @club_id, (SELECT COALESCE(max(number), 0) + 1 FROM hr.employees WHERE society_id = @society_id),
    @name, @email, @phone, @job_title, @kind, @department_id, @supervisor_id, @days_off, @joined_on, @created_by) RETURNING *;

-- name: GetEmployee :one
SELECT sqlc.embed(e), d.name AS department_name, s.name AS supervisor_name, s.user_id AS supervisor_login, u.status AS login_status, c.name AS club_name
FROM hr.employees e
LEFT JOIN organization.departments d ON d.id = e.department_id
LEFT JOIN hr.employees s ON s.id = e.supervisor_id AND s.left_on IS NULL
LEFT JOIN identity.users u ON u.id = e.user_id
LEFT JOIN club.clubs c ON c.id = e.club_id
WHERE e.id = @id;

-- name: LockEmployee :one
SELECT * FROM hr.employees WHERE id = @id FOR UPDATE;

-- name: UpdateEmployee :execrows
UPDATE hr.employees SET name = @name, email = @email, phone = @phone, job_title = @job_title, kind = @kind, department_id = @department_id,
    supervisor_id = @supervisor_id, days_off = @days_off, joined_on = @joined_on, version = version + 1
WHERE id = @id AND version = @version;

-- name: SetEmployeeLogin :exec
UPDATE hr.employees SET user_id = @user_id WHERE id = @id;

-- name: SetEmploymentEnd :exec
UPDATE hr.employees SET left_on = @left_on, left_reason = @left_reason, version = version + 1 WHERE id = @id;

-- name: RevokeStaffAssignments :many
-- Roles that came with the work: those in the club for staff of a club, and all others in the society for its
-- own staff. Offices that people are elected to are left alone unless everything goes.
UPDATE iam.role_assignments a SET status = 'revoked', revoked_at = now(), revoked_by = @revoked_by
FROM iam.roles r
WHERE r.id = a.role_id AND a.user_id = @user_id AND a.society_id = @society_id AND a.status <> 'revoked'
    AND CASE WHEN sqlc.narg('club_id')::uuid IS NULL THEN a.scope_type <> 'club' ELSE a.scope_type = 'club' AND a.scope_id = sqlc.narg('club_id')::uuid END
    AND (@everything::boolean OR r.code <> ALL (@kept::text[]))
RETURNING r.code;

-- name: CountStaffAssignments :one
SELECT count(*) FROM iam.role_assignments a WHERE a.user_id = @user_id AND a.society_id = @society_id AND a.status <> 'revoked';

-- name: EndStaffMembership :execrows
-- Someone who has no role left in the society is no longer a member of its team.
UPDATE iam.memberships m SET status = 'ended', valid_until = GREATEST(now(), valid_from + interval '1 microsecond')
WHERE m.user_id = @user_id AND m.society_id = @society_id AND m.status <> 'ended' AND m.management_link_id IS NULL
    AND NOT EXISTS (SELECT 1 FROM iam.role_assignments a WHERE a.user_id = m.user_id AND a.society_id = m.society_id AND a.status <> 'revoked');

-- name: CountWorkOf :one
-- Requests for maintenance that are waiting for somebody.
SELECT count(*) FROM maintenance.tickets WHERE society_id = @society_id AND assignee_id = @user_id AND status IN ('assigned', 'started');

-- name: AddPayRate :one
INSERT INTO hr.pay_rates (tenant_id, society_id, employee_id, from_on, monthly_minor, created_by)
VALUES (@tenant_id, @society_id, @employee_id, @from_on, @monthly_minor, @created_by) RETURNING id;

-- name: ListPayRates :many
SELECT p.id, p.from_on, p.monthly_minor, p.created_at, u.display_name AS created_by_name FROM hr.pay_rates p
LEFT JOIN identity.users u ON u.id = p.created_by
WHERE p.employee_id = @employee_id ORDER BY p.from_on DESC, p.created_at DESC;

-- name: ListEmployeeDocuments :many
SELECT d.id, d.kind, d.title, d.expires_on, f.file_name FROM hr.employee_documents d
LEFT JOIN documents.files f ON f.id = d.file_id
WHERE d.employee_id = @employee_id AND d.removed_at IS NULL ORDER BY d.created_at DESC;

-- name: AddEmployeeDocument :one
INSERT INTO hr.employee_documents (tenant_id, society_id, employee_id, kind, title, expires_on, added_by)
VALUES (@tenant_id, @society_id, @employee_id, @kind, @title, @expires_on, @added_by) RETURNING id;

-- name: GetEmployeeDocument :one
SELECT * FROM hr.employee_documents WHERE id = @id;

-- name: SetEmployeeDocumentFile :exec
UPDATE hr.employee_documents SET file_id = @file_id WHERE id = @id;

-- name: RemoveEmployeeDocument :execrows
UPDATE hr.employee_documents SET removed_at = now() WHERE id = @id AND removed_at IS NULL;

-- name: ListShiftsBetween :many
SELECT h.id, h.employee_id, h.starts_at, h.ends_at, h.place, e.name AS employee_name, e.job_title FROM hr.shifts h
JOIN hr.employees e ON e.id = h.employee_id
LEFT JOIN hr.employees s ON s.id = e.supervisor_id
WHERE h.society_id = @society_id AND e.club_id IS NOT DISTINCT FROM sqlc.narg('club_id')::uuid AND h.cancelled_at IS NULL
    AND (sqlc.narg('supervisor')::uuid IS NULL OR s.user_id = sqlc.narg('supervisor')::uuid)
    AND (sqlc.narg('employee_id')::uuid IS NULL OR h.employee_id = sqlc.narg('employee_id')::uuid)
    AND h.starts_at < @until_time::timestamptz AND h.ends_at > @from_time::timestamptz
ORDER BY h.starts_at, lower(e.name) LIMIT 2000;

-- name: AddStaffShift :one
INSERT INTO hr.shifts (tenant_id, society_id, employee_id, starts_at, ends_at, place, created_by)
VALUES (@tenant_id, @society_id, @employee_id, @starts_at, @ends_at, @place, @created_by) RETURNING id;

-- name: GetStaffShift :one
SELECT * FROM hr.shifts WHERE id = @id;

-- name: CancelStaffShift :execrows
UPDATE hr.shifts SET cancelled_at = now() WHERE id = @id AND cancelled_at IS NULL;

-- name: CancelStaffShiftsFrom :execrows
UPDATE hr.shifts SET cancelled_at = now() WHERE employee_id = @employee_id AND starts_at >= @from_time::timestamptz AND cancelled_at IS NULL;

-- name: FindEmployeeByNumber :one
SELECT * FROM hr.employees WHERE society_id = @society_id AND number = @number;

-- name: LastAttendance :one
SELECT e.* FROM hr.attendance_events e
WHERE e.employee_id = @employee_id AND e.happened_at <= @until::timestamptz
    AND NOT EXISTS (SELECT 1 FROM hr.attendance_cancellations x WHERE x.event_id = e.id)
ORDER BY e.happened_at DESC, e.created_at DESC LIMIT 1;

-- name: AddAttendance :one
INSERT INTO hr.attendance_events (tenant_id, society_id, employee_id, kind, happened_at, source, note, recorded_by, device_id)
VALUES (@tenant_id, @society_id, @employee_id, @kind, @happened_at, @source, @note, @recorded_by, @device_id) RETURNING id;

-- name: GetAttendance :one
SELECT * FROM hr.attendance_events WHERE id = @id;

-- name: CancelAttendance :execrows
INSERT INTO hr.attendance_cancellations (event_id, tenant_id, society_id, reason, cancelled_by)
VALUES (@event_id, @tenant_id, @society_id, @reason, @cancelled_by) ON CONFLICT DO NOTHING;

-- name: ListAttendanceOf :many
-- Everything entered for a person in a period, also what was crossed out.
SELECT e.id, e.kind, e.happened_at, e.source, e.note, e.created_at, u.display_name AS recorded_by_name, x.reason AS cancelled_reason, y.display_name AS cancelled_by_name
FROM hr.attendance_events e
LEFT JOIN identity.users u ON u.id = e.recorded_by
LEFT JOIN hr.attendance_cancellations x ON x.event_id = e.id
LEFT JOIN identity.users y ON y.id = x.cancelled_by
WHERE e.employee_id = @employee_id AND e.happened_at >= @from_time::timestamptz AND e.happened_at < @until_time::timestamptz
ORDER BY e.happened_at DESC, e.created_at DESC;

-- name: ListAttendanceDays :many
SELECT day::date AS day, first_in::timestamptz AS first_in, last_out, minutes::integer AS minutes, unfinished::boolean AS unfinished
FROM hr.attendance_days WHERE employee_id = @employee_id AND day BETWEEN @from_day::date AND @until_day::date ORDER BY day DESC;

-- name: ListAttendanceOn :many
-- How a day goes: who came, and who is on leave.
SELECT e.id AS employee_id, e.name, e.job_title, a.first_in, a.last_out, COALESCE(a.minutes, 0)::integer AS minutes, COALESCE(a.unfinished, false)::boolean AS unfinished,
    EXISTS (SELECT 1 FROM hr.leave_requests l WHERE l.employee_id = e.id AND l.status = 'approved' AND @day::date BETWEEN l.first_day AND l.last_day) AS on_leave,
    (extract(dow FROM @day::date)::smallint = ANY (e.days_off))::boolean AS day_off
FROM hr.employees e
LEFT JOIN hr.employees s ON s.id = e.supervisor_id
LEFT JOIN hr.attendance_days a ON a.employee_id = e.id AND a.day = @day::date
WHERE e.society_id = @society_id AND e.club_id IS NOT DISTINCT FROM sqlc.narg('club_id')::uuid
    AND (sqlc.narg('supervisor')::uuid IS NULL OR s.user_id = sqlc.narg('supervisor')::uuid)
    AND e.joined_on <= @day::date AND (e.left_on IS NULL OR e.left_on >= @day::date)
ORDER BY lower(e.name);

-- name: ListLeaveTypes :many
SELECT * FROM hr.leave_types WHERE society_id = @society_id AND club_id IS NOT DISTINCT FROM sqlc.narg('club_id')::uuid ORDER BY status, lower(name);

-- name: CreateLeaveType :one
INSERT INTO hr.leave_types (tenant_id, society_id, club_id, name, days_per_year, paid)
VALUES (@tenant_id, @society_id, @club_id, @name, round(sqlc.narg('days_per_year')::float8::numeric, 1), @paid) RETURNING id;

-- name: GetLeaveType :one
SELECT * FROM hr.leave_types WHERE id = @id;

-- name: UpdateLeaveType :execrows
UPDATE hr.leave_types SET name = @name, days_per_year = round(sqlc.narg('days_per_year')::float8::numeric, 1), paid = @paid, status = @status, version = version + 1
WHERE id = @id AND version = @version;

-- name: ListLeaveBalances :many
-- What a person may take and has taken of each kind in a calendar year. Requests that wait count as taken.
SELECT t.id, t.name, t.days_per_year, t.paid,
    COALESCE((SELECT sum(l.days) FROM hr.leave_requests l WHERE l.employee_id = e.id AND l.leave_type_id = t.id AND l.status = 'approved'
        AND extract(year FROM l.first_day) = @year::integer), 0)::float8 AS taken,
    COALESCE((SELECT sum(l.days) FROM hr.leave_requests l WHERE l.employee_id = e.id AND l.leave_type_id = t.id AND l.status = 'waiting'
        AND extract(year FROM l.first_day) = @year::integer), 0)::float8 AS waiting
FROM hr.employees e JOIN hr.leave_types t ON t.society_id = e.society_id AND t.club_id IS NOT DISTINCT FROM e.club_id
WHERE e.id = @employee_id AND t.status = 'active' ORDER BY lower(t.name);

-- name: CreateLeaveRequest :one
INSERT INTO hr.leave_requests (tenant_id, society_id, employee_id, leave_type_id, first_day, last_day, half_day, days, note, created_by)
VALUES (@tenant_id, @society_id, @employee_id, @leave_type_id, @first_day, @last_day, @half_day, @days, @note, @created_by) RETURNING id;

-- name: GetLeaveRequest :one
SELECT sqlc.embed(l), t.name AS type_name FROM hr.leave_requests l JOIN hr.leave_types t ON t.id = l.leave_type_id WHERE l.id = @id;

-- name: DecideLeaveRequest :execrows
UPDATE hr.leave_requests SET status = @status, decided_by = @decided_by, decided_at = now(), decision_note = @decision_note
WHERE id = @id AND status = @from_status;

-- name: ListLeaveRequests :many
SELECT l.id, l.employee_id, e.name AS employee_name, e.user_id, t.name AS type_name, t.paid, l.first_day, l.last_day, l.half_day, l.days, l.note, l.status,
    l.decision_note, u.display_name AS decided_by_name, l.created_at
FROM hr.leave_requests l
JOIN hr.employees e ON e.id = l.employee_id
JOIN hr.leave_types t ON t.id = l.leave_type_id
LEFT JOIN hr.employees s ON s.id = e.supervisor_id
LEFT JOIN identity.users u ON u.id = l.decided_by
WHERE l.society_id = @society_id AND e.club_id IS NOT DISTINCT FROM sqlc.narg('club_id')::uuid
    AND (sqlc.narg('supervisor')::uuid IS NULL OR s.user_id = sqlc.narg('supervisor')::uuid)
    AND (sqlc.narg('employee_id')::uuid IS NULL OR l.employee_id = sqlc.narg('employee_id')::uuid)
    AND (NOT @waiting_only::boolean OR l.status = 'waiting')
    AND (l.created_at, l.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY l.created_at DESC, l.id DESC
LIMIT @row_limit;

-- name: ListPayrollRuns :many
SELECT r.id, r.month, r.status, r.approved_at, count(p.id) AS people, COALESCE(sum(p.pay_minor), 0)::bigint AS total_minor
FROM hr.payroll_runs r LEFT JOIN hr.payroll_records p ON p.run_id = r.id
WHERE r.society_id = @society_id AND r.club_id IS NOT DISTINCT FROM sqlc.narg('club_id')::uuid AND r.status <> 'discarded'
GROUP BY r.id ORDER BY r.month DESC LIMIT 120;

-- name: CreatePayrollRun :one
INSERT INTO hr.payroll_runs (tenant_id, society_id, club_id, month, created_by)
VALUES (@tenant_id, @society_id, @club_id, @month, @created_by) RETURNING *;

-- name: FillPayrollRun :execrows
-- A line for everyone who worked here in the month, with the facts about their days. Amounts that the rules of
-- a country ask for are entered by people.
INSERT INTO hr.payroll_records (tenant_id, society_id, run_id, employee_id, job_title, days_expected, days_present, paid_leave, unpaid_leave, monthly_minor)
SELECT r.tenant_id, r.society_id, r.id, e.id, e.job_title, d.expected, a.present, l.paid, l.unpaid,
    COALESCE((SELECT p.monthly_minor FROM hr.pay_rates p WHERE p.employee_id = e.id AND p.from_on < (r.month + interval '1 month')::date
        ORDER BY p.from_on DESC, p.created_at DESC LIMIT 1), 0)
FROM hr.payroll_runs r
JOIN hr.employees e ON e.society_id = r.society_id AND e.club_id IS NOT DISTINCT FROM r.club_id
    AND e.joined_on < (r.month + interval '1 month')::date AND (e.left_on IS NULL OR e.left_on >= r.month),
    LATERAL (SELECT count(*)::smallint AS expected FROM generate_series(greatest(r.month, e.joined_on), least((r.month + interval '1 month' - interval '1 day')::date, e.left_on), interval '1 day') day
        WHERE extract(dow FROM day)::smallint <> ALL (e.days_off)) d,
    LATERAL (SELECT count(*)::smallint AS present FROM hr.attendance_days x WHERE x.employee_id = e.id AND x.day >= r.month AND x.day < (r.month + interval '1 month')::date) a,
    LATERAL (SELECT COALESCE(sum(CASE WHEN q.half_day THEN 0.5 ELSE 1 END) FILTER (WHERE t.paid), 0) AS paid,
            COALESCE(sum(CASE WHEN q.half_day THEN 0.5 ELSE 1 END) FILTER (WHERE NOT t.paid), 0) AS unpaid
        FROM hr.leave_requests q JOIN hr.leave_types t ON t.id = q.leave_type_id,
            generate_series(greatest(q.first_day, r.month), least(q.last_day, (r.month + interval '1 month' - interval '1 day')::date), interval '1 day') day
        WHERE q.employee_id = e.id AND q.status = 'approved' AND extract(dow FROM day)::smallint <> ALL (e.days_off)) l
WHERE r.id = @run_id;

-- name: GetPayrollRun :one
SELECT sqlc.embed(r), c.name AS club_name, u.display_name AS created_by_name, a.display_name AS approved_by_name FROM hr.payroll_runs r
LEFT JOIN club.clubs c ON c.id = r.club_id
LEFT JOIN identity.users u ON u.id = r.created_by
LEFT JOIN identity.users a ON a.id = r.approved_by
WHERE r.id = @id;

-- name: LockPayrollRun :one
SELECT * FROM hr.payroll_runs WHERE id = @id FOR UPDATE;

-- name: MovePayrollRun :execrows
UPDATE hr.payroll_runs SET status = @status, version = version + 1, approved_by = sqlc.narg('approved_by')::uuid,
    approved_at = CASE WHEN sqlc.narg('approved_by')::uuid IS NOT NULL THEN now() END
WHERE id = @id AND status = @from_status;

-- name: PayrollTotals :one
SELECT count(*) AS people, COALESCE(sum(monthly_minor), 0)::bigint AS monthly_minor, COALESCE(sum(added_minor), 0)::bigint AS added_minor,
    COALESCE(sum(deducted_minor), 0)::bigint AS deducted_minor, COALESCE(sum(pay_minor), 0)::bigint AS pay_minor
FROM hr.payroll_records WHERE run_id = @run_id;

-- name: ListPayrollRecords :many
SELECT sqlc.embed(p), e.number, e.name FROM hr.payroll_records p JOIN hr.employees e ON e.id = p.employee_id
WHERE p.run_id = @run_id ORDER BY lower(e.name), e.number;

-- name: GetPayrollRecord :one
SELECT sqlc.embed(p), e.user_id, e.name FROM hr.payroll_records p JOIN hr.employees e ON e.id = p.employee_id WHERE p.id = @id;

-- name: SetPayrollRecord :exec
UPDATE hr.payroll_records SET added_minor = @added_minor, added_note = @added_note, deducted_minor = @deducted_minor, deducted_note = @deducted_note WHERE id = @id;

-- name: ListPayslips :many
-- What a person was paid, once the month was approved.
SELECT sqlc.embed(p), r.month FROM hr.payroll_records p JOIN hr.payroll_runs r ON r.id = p.run_id
WHERE p.employee_id = @employee_id AND r.status = 'approved' ORDER BY r.month DESC LIMIT 60;

-- name: ListEmploymentsOf :many
-- Where a login works today.
SELECT sqlc.embed(e), c.name AS club_name, b.currency FROM hr.current_staff w JOIN hr.employees e ON e.id = w.employee_id
LEFT JOIN club.clubs c ON c.id = e.club_id
JOIN platform.societies b ON b.id = e.society_id
WHERE w.user_id = @user_id AND w.society_id = @society_id ORDER BY e.club_id IS NOT NULL, lower(c.name);

-- name: CountStaff :one
SELECT count(*) AS people,
    count(*) FILTER (WHERE EXISTS (SELECT 1 FROM hr.attendance_days a WHERE a.employee_id = e.id AND a.day = @day::date)) AS present,
    count(*) FILTER (WHERE EXISTS (SELECT 1 FROM hr.leave_requests l WHERE l.employee_id = e.id AND l.status = 'approved' AND @day::date BETWEEN l.first_day AND l.last_day)) AS on_leave,
    (SELECT count(*) FROM hr.leave_requests l JOIN hr.employees x ON x.id = l.employee_id
        WHERE l.society_id = @society_id AND x.club_id IS NOT DISTINCT FROM sqlc.narg('club_id')::uuid AND l.status = 'waiting') AS leave_waiting
FROM hr.employees e
WHERE e.society_id = @society_id AND e.club_id IS NOT DISTINCT FROM sqlc.narg('club_id')::uuid
    AND e.joined_on <= @day::date AND (e.left_on IS NULL OR e.left_on >= @day::date);

-- name: ListSupervisedPlaces :many
-- Where a login leads people today: each club, and null for the society itself.
SELECT DISTINCT e.club_id FROM hr.employees e JOIN hr.employees s ON s.id = e.supervisor_id AND s.left_on IS NULL
WHERE s.user_id = @user_id AND e.society_id = @society_id AND e.left_on IS NULL;

-- name: IsOnLeave :one
SELECT EXISTS (SELECT 1 FROM hr.leave_requests l WHERE l.employee_id = @employee_id AND l.status = 'approved' AND NOT l.half_day AND @day::date BETWEEN l.first_day AND l.last_day);

-- name: CancelLeaveOnLeaving :execrows
-- Requests that wait, and leave that would begin after the last day.
UPDATE hr.leave_requests SET status = 'cancelled', decided_at = COALESCE(decided_at, now()), decision_note = COALESCE(decision_note, 'No longer works here')
WHERE employee_id = @employee_id AND (status = 'waiting' OR status = 'approved' AND first_day > @last_day::date);

-- name: ListPayrollPeople :many
-- The logins of everyone whose pay is in a month.
SELECT e.user_id::uuid AS user_id FROM hr.payroll_records p JOIN hr.employees e ON e.id = p.employee_id WHERE p.run_id = @run_id AND e.user_id IS NOT NULL;
