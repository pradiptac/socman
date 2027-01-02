-- name: GetMaintenanceSettings :one
SELECT * FROM maintenance.settings WHERE society_id = @society_id;

-- name: ListHolidays :many
SELECT day, name FROM maintenance.holidays WHERE society_id = @society_id ORDER BY day;

-- name: ListSLAPolicies :many
SELECT * FROM maintenance.sla_policies WHERE society_id = @society_id;

-- name: SaveMaintenanceSettings :execrows
INSERT INTO maintenance.settings (tenant_id, society_id, weekdays, from_minute, until_minute, auto_assign)
VALUES (@tenant_id, @society_id, @weekdays, @from_minute, @until_minute, @auto_assign)
ON CONFLICT (society_id) DO UPDATE SET weekdays = EXCLUDED.weekdays, from_minute = EXCLUDED.from_minute,
    until_minute = EXCLUDED.until_minute, auto_assign = EXCLUDED.auto_assign, version = settings.version + 1
WHERE settings.version = @version;

-- name: ClearHolidays :exec
DELETE FROM maintenance.holidays WHERE society_id = @society_id;

-- name: AddHoliday :exec
INSERT INTO maintenance.holidays (tenant_id, society_id, day, name) VALUES (@tenant_id, @society_id, @day, @name);

-- name: SaveSLAPolicy :exec
INSERT INTO maintenance.sla_policies (tenant_id, society_id, priority, around_the_clock, reply_amount, reply_unit, resolve_amount, resolve_unit,
    manager_amount, manager_unit, committee_amount, committee_unit)
VALUES (@tenant_id, @society_id, @priority, @around_the_clock, @reply_amount, @reply_unit, @resolve_amount, @resolve_unit,
    @manager_amount, @manager_unit, @committee_amount, @committee_unit)
ON CONFLICT (society_id, priority) DO UPDATE SET around_the_clock = EXCLUDED.around_the_clock, reply_amount = EXCLUDED.reply_amount,
    reply_unit = EXCLUDED.reply_unit, resolve_amount = EXCLUDED.resolve_amount, resolve_unit = EXCLUDED.resolve_unit,
    manager_amount = EXCLUDED.manager_amount, manager_unit = EXCLUDED.manager_unit, committee_amount = EXCLUDED.committee_amount,
    committee_unit = EXCLUDED.committee_unit;

-- name: ListTicketCategories :many
SELECT c.*, d.name AS department_name FROM maintenance.categories c
LEFT JOIN organization.departments d ON d.id = c.department_id
WHERE c.society_id = @society_id ORDER BY c.status, lower(c.name);

-- name: GetTicketCategory :one
SELECT * FROM maintenance.categories WHERE id = @id;

-- name: ListSubcategories :many
SELECT s.* FROM maintenance.subcategories s WHERE s.society_id = @society_id ORDER BY s.status, lower(s.name);

-- name: GetSubcategory :one
SELECT * FROM maintenance.subcategories WHERE id = @id;

-- name: CreateSubcategory :one
INSERT INTO maintenance.subcategories (tenant_id, society_id, category_id, name)
VALUES (@tenant_id, @society_id, @category_id, @name) RETURNING id;

-- name: UpdateSubcategory :execrows
UPDATE maintenance.subcategories SET name = @name, status = @status, version = version + 1 WHERE id = @id AND version = @version;

-- name: CreateTicketCategory :one
INSERT INTO maintenance.categories (tenant_id, society_id, name, department_id)
VALUES (@tenant_id, @society_id, @name, @department_id) RETURNING id;

-- name: UpdateTicketCategory :execrows
UPDATE maintenance.categories SET name = @name, department_id = @department_id, status = @status, version = version + 1
WHERE id = @id AND version = @version;

-- name: NextTicketNumber :one
INSERT INTO maintenance.numbers (tenant_id, society_id, last) VALUES (@tenant_id, @society_id, 1)
ON CONFLICT (society_id) DO UPDATE SET last = numbers.last + 1
RETURNING last;

-- name: CreateTicket :one
INSERT INTO maintenance.tickets (tenant_id, society_id, number, kind, category_id, subcategory_id, department_id, priority, title, description, unit_id,
    household_since, place, contact, asset_id, plan_id, created_by, for_resident, status, assignee_id, created_at, counts_from,
    reply_due_at, resolve_due_at)
VALUES (@tenant_id, @society_id, @number, @kind, @category_id, @subcategory_id, @department_id, @priority, @title, @description, @unit_id,
    @household_since, @place, @contact, @asset_id, @plan_id, @created_by, @for_resident, @status, @assignee_id, @counts_from, @counts_from,
    @reply_due_at, @resolve_due_at)
RETURNING id;

-- name: LockTicket :one
SELECT * FROM maintenance.tickets WHERE id = @id FOR UPDATE;

-- name: GetTicket :one
SELECT * FROM maintenance.ticket_details WHERE id = @id;

-- name: SaveTicket :exec
-- The caller holds the lock.
UPDATE maintenance.tickets SET category_id = @category_id, subcategory_id = @subcategory_id, department_id = @department_id, priority = @priority, asset_id = @asset_id,
    status = @status, assignee_id = @assignee_id, counts_from = @counts_from, reply_due_at = @reply_due_at, replied_at = @replied_at,
    resolve_due_at = @resolve_due_at, done_at = @done_at, ended_at = @ended_at, rating = @rating
WHERE id = @id;

-- name: ListTicketOwners :many
SELECT user_id::uuid AS user_id FROM maintenance.ticket_owners WHERE ticket_id = @ticket_id;

-- name: ListTickets :many
-- What the reader reaches: everything, or what goes to their teams, is given to them, or is their own.
SELECT * FROM maintenance.ticket_details t
WHERE t.society_id = @society_id
    AND (@everything::boolean OR t.department_id = ANY(@departments::uuid[]) OR t.assignee_id = sqlc.narg('assignee_id')::uuid
        OR t.id = ANY(ARRAY(SELECT o.ticket_id FROM maintenance.ticket_owners o WHERE o.user_id = sqlc.narg('owner_id')::uuid)))
    AND (sqlc.narg('ended')::boolean IS NULL OR (t.ended_at IS NOT NULL) = sqlc.narg('ended')::boolean)
    AND (t.created_at, t.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY t.created_at DESC, t.id DESC
LIMIT @row_limit;

-- name: ListWork :many
-- What is not finished, the most pressing first.
SELECT * FROM maintenance.ticket_details t
WHERE t.society_id = @society_id AND t.ended_at IS NULL
    AND (@everything::boolean OR t.department_id = ANY(@departments::uuid[]) OR t.assignee_id = sqlc.narg('assignee_id')::uuid)
ORDER BY t.status = 'done', t.resolve_due_at, t.id
LIMIT @row_limit;

-- name: ListAssetTickets :many
SELECT * FROM maintenance.ticket_details t
WHERE t.asset_id = @asset_id
    AND (@everything::boolean OR t.department_id = ANY(@departments::uuid[]) OR t.assignee_id = sqlc.narg('assignee_id')::uuid)
    AND (t.created_at, t.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY t.created_at DESC, t.id DESC
LIMIT @row_limit;

-- name: ListWorkers :many
-- Who may be given work of a team, or of no team in particular.
SELECT u.id, u.display_name FROM identity.users u
WHERE EXISTS (
    SELECT 1 FROM iam.role_assignments a
    JOIN iam.role_permissions rp ON rp.role_id = a.role_id
    JOIN iam.permissions p ON p.id = rp.permission_id AND p.code = 'maintenance.ticket.work'
    WHERE a.user_id = u.id AND a.society_id = @society_id AND a.status = 'active'
        AND a.valid_from <= now() AND (a.valid_until IS NULL OR a.valid_until > now())
        AND (a.scope_type = 'society' OR a.scope_type = 'department' AND a.scope_id = sqlc.narg('department_id')::uuid)
        AND EXISTS (SELECT 1 FROM iam.current_memberships m WHERE m.user_id = a.user_id AND m.tenant_id = a.tenant_id
            AND (m.society_id IS NULL OR m.society_id = a.society_id))
        AND NOT EXISTS (SELECT 1 FROM iam.authorization_policies d WHERE d.user_id = a.user_id AND d.permission_id = p.id
            AND d.tenant_id = a.tenant_id AND (d.society_id IS NULL OR d.society_id = a.society_id)
            AND d.valid_from <= now() AND (d.valid_until IS NULL OR d.valid_until > now())))
ORDER BY u.display_name;

-- name: PickWorker :one
-- Who gets a new request by itself: whoever of the team is here and has the least open work, and among equals the
-- one who got something longest ago. Those who give out work themselves are left out. See ADR-0054.
-- Before all of them comes whoever knows the kind of work and is on duty. Where nobody who works here is listed for a kind, everybody
-- knows it, and somebody without planned shifts around now counts as on duty. See ADR-0070.
WITH may AS (
    SELECT a.user_id, bool_or(p.code = 'maintenance.ticket.work') AS works, bool_or(p.code = 'maintenance.ticket.assign') AS leads,
        bool_or(a.scope_type = 'department') AS in_team
    FROM iam.role_assignments a
    JOIN iam.role_permissions rp ON rp.role_id = a.role_id
    JOIN iam.permissions p ON p.id = rp.permission_id AND p.code IN ('maintenance.ticket.work', 'maintenance.ticket.assign')
    WHERE a.society_id = @society_id AND a.status = 'active'
        AND a.valid_from <= now() AND (a.valid_until IS NULL OR a.valid_until > now())
        AND (a.scope_type = 'society' OR a.scope_type = 'department' AND a.scope_id = sqlc.narg('department_id')::uuid)
        AND EXISTS (SELECT 1 FROM iam.current_memberships m WHERE m.user_id = a.user_id AND m.tenant_id = a.tenant_id
            AND (m.society_id IS NULL OR m.society_id = a.society_id))
        AND NOT EXISTS (SELECT 1 FROM iam.authorization_policies d WHERE d.user_id = a.user_id AND d.permission_id = p.id
            AND d.tenant_id = a.tenant_id AND (d.society_id IS NULL OR d.society_id = a.society_id)
            AND d.valid_from <= now() AND (d.valid_until IS NULL OR d.valid_until > now()))
    GROUP BY a.user_id
)
SELECT w.user_id FROM may w
WHERE w.works AND NOT w.leads
    AND NOT EXISTS (SELECT 1 FROM hr.on_leave l WHERE l.user_id = w.user_id AND l.society_id = @society_id)
ORDER BY ((NOT EXISTS (SELECT 1 FROM maintenance.skills s JOIN may k ON k.user_id = s.user_id AND k.works WHERE s.category_id = @category_id)
            OR EXISTS (SELECT 1 FROM maintenance.skills s WHERE s.category_id = @category_id AND s.user_id = w.user_id))
        AND NOT EXISTS (SELECT 1 FROM hr.shifts h JOIN hr.employees e ON e.id = h.employee_id
            WHERE e.user_id = w.user_id AND h.society_id = @society_id AND h.cancelled_at IS NULL
                AND h.starts_at < now() + interval '7 days' AND h.ends_at > now() - interval '7 days'
            HAVING NOT bool_or(h.starts_at <= now() AND h.ends_at > now()))) DESC,
    w.in_team DESC,
    (SELECT count(*) FROM maintenance.tickets t WHERE t.assignee_id = w.user_id AND t.ended_at IS NULL AND t.status IN ('assigned', 'started')),
    (SELECT max(t.counts_from) FROM maintenance.tickets t WHERE t.assignee_id = w.user_id) NULLS FIRST, w.user_id
LIMIT 1;

-- name: AddTicketUpdate :exec
INSERT INTO maintenance.ticket_updates (tenant_id, society_id, ticket_id, kind, actor_id, text, assignee_id, value)
VALUES (@tenant_id, @society_id, @ticket_id, @kind, @actor_id, @text, @assignee_id, @value);

-- name: ListTicketUpdates :many
SELECT up.*, a.display_name AS actor_name, w.display_name AS assignee_name FROM maintenance.ticket_updates up
LEFT JOIN identity.users a ON a.id = up.actor_id
LEFT JOIN identity.users w ON w.id = up.assignee_id
WHERE up.ticket_id = @ticket_id ORDER BY up.created_at, up.id;

-- name: AddTicketPhoto :exec
INSERT INTO maintenance.ticket_photos (tenant_id, society_id, ticket_id, file_id, by_staff)
VALUES (@tenant_id, @society_id, @ticket_id, @file_id, @by_staff);

-- name: CountTicketPhotos :one
SELECT count(*) FROM maintenance.ticket_photos WHERE ticket_id = @ticket_id AND by_staff = @by_staff;

-- name: ListTicketPhotos :many
SELECT p.id AS photo_id, p.by_staff, sqlc.embed(f) FROM maintenance.ticket_photos p
JOIN documents.files f ON f.id = p.file_id
WHERE p.ticket_id = @ticket_id ORDER BY p.created_at, p.id;

-- name: AddTicketTask :one
INSERT INTO maintenance.ticket_tasks (tenant_id, society_id, ticket_id, title, position)
SELECT @tenant_id, @society_id, @ticket_id, @title, COALESCE(max(x.position), 0) + 1 FROM maintenance.ticket_tasks x WHERE x.ticket_id = @ticket_id
RETURNING id;

-- name: ListTicketTasks :many
SELECT t.*, u.display_name AS checked_by_name FROM maintenance.ticket_tasks t LEFT JOIN identity.users u ON u.id = t.checked_by
WHERE t.ticket_id = @ticket_id ORDER BY t.position;

-- name: GetTicketTask :one
SELECT * FROM maintenance.ticket_tasks WHERE id = @id;

-- name: CheckTicketTask :exec
UPDATE maintenance.ticket_tasks SET result = @result, note = @note, checked_by = @checked_by, checked_at = now() WHERE id = @id;

-- name: CountTicketTasks :one
SELECT count(*) FILTER (WHERE result IS NULL) AS unchecked, count(*) FILTER (WHERE result = 'problem') AS problems
FROM maintenance.ticket_tasks WHERE ticket_id = @ticket_id;

-- name: AddWorkLog :one
INSERT INTO maintenance.work_logs (tenant_id, society_id, ticket_id, user_id, minutes, note)
VALUES (@tenant_id, @society_id, @ticket_id, @user_id, @minutes, @note) RETURNING id;

-- name: ListWorkLogs :many
SELECT l.*, u.display_name FROM maintenance.work_logs l LEFT JOIN identity.users u ON u.id = l.user_id
WHERE l.ticket_id = @ticket_id ORDER BY l.created_at;

-- name: ListTicketParts :many
SELECT p.id, p.name, p.unit, (-sum(m.quantity))::float8 AS used FROM maintenance.stock_movements m
JOIN maintenance.spare_parts p ON p.id = m.part_id
WHERE m.ticket_id = @ticket_id
GROUP BY p.id HAVING sum(m.quantity) <> 0 ORDER BY lower(p.name);

-- name: AddSLAEvent :execrows
INSERT INTO maintenance.sla_events (tenant_id, society_id, ticket_id, kind, due_at)
VALUES (@tenant_id, @society_id, @ticket_id, @kind, @due_at)
ON CONFLICT (ticket_id, kind, due_at) DO NOTHING;

-- name: ListAssets :many
-- By name. Those who work in teams get the equipment of their teams, and what they have open work on.
SELECT a.*, c.name AS category_name, c.department_id FROM maintenance.assets a
JOIN maintenance.categories c ON c.id = a.category_id
WHERE a.society_id = @society_id
    AND (@everything::boolean OR c.department_id = ANY(@departments::uuid[]) OR EXISTS (
        SELECT 1 FROM maintenance.tickets t WHERE t.asset_id = a.id AND t.assignee_id = sqlc.narg('assignee_id')::uuid AND t.ended_at IS NULL))
    AND (@search::text = '' OR position(lower(@search::text) IN lower(concat_ws(' ', a.code, a.name, a.place))) > 0)
    AND (lower(a.name), a.id) > (@after_name::text, @after_id::uuid)
ORDER BY lower(a.name), a.id
LIMIT @row_limit;

-- name: GetAsset :one
SELECT a.*, c.name AS category_name, c.department_id FROM maintenance.assets a
JOIN maintenance.categories c ON c.id = a.category_id WHERE a.id = @id;

-- name: ListAssetWorkers :many
-- Who has unfinished work on it.
SELECT DISTINCT assignee_id::uuid AS assignee_id FROM maintenance.tickets
WHERE asset_id = @asset_id AND assignee_id IS NOT NULL AND ended_at IS NULL;

-- name: CreateAsset :one
INSERT INTO maintenance.assets (tenant_id, society_id, code, name, category_id, place, manufacturer, model, serial_number, installed_on)
VALUES (@tenant_id, @society_id, @code, @name, @category_id, @place, @manufacturer, @model, @serial_number, @installed_on) RETURNING id;

-- name: UpdateAsset :execrows
UPDATE maintenance.assets SET code = @code, name = @name, category_id = @category_id, place = @place, manufacturer = @manufacturer,
    model = @model, serial_number = @serial_number, installed_on = @installed_on, version = version + 1
WHERE id = @id AND version = @version AND status = 'active';

-- name: RetireAsset :execrows
UPDATE maintenance.assets SET status = 'retired', retired_at = now(), retired_reason = @reason, version = version + 1
WHERE id = @id AND status = 'active';

-- name: PausePlansOfAsset :execrows
UPDATE maintenance.plans SET status = 'paused', version = version + 1 WHERE asset_id = @asset_id AND status = 'active';

-- name: AddAssetReading :one
INSERT INTO maintenance.asset_readings (tenant_id, society_id, asset_id, name, value, read_by)
VALUES (@tenant_id, @society_id, @asset_id, @name, @value, @read_by) RETURNING id;

-- name: ListAssetReadings :many
SELECT r.*, u.display_name FROM maintenance.asset_readings r LEFT JOIN identity.users u ON u.id = r.read_by
WHERE r.asset_id = @asset_id ORDER BY r.read_at DESC, r.id LIMIT 50;

-- name: AddAssetDocument :one
INSERT INTO maintenance.asset_documents (tenant_id, society_id, asset_id, file_id)
VALUES (@tenant_id, @society_id, @asset_id, @file_id) RETURNING id;

-- name: ListAssetDocuments :many
SELECT d.id, f.file_name, d.created_at FROM maintenance.asset_documents d JOIN documents.files f ON f.id = d.file_id
WHERE d.asset_id = @asset_id ORDER BY d.created_at DESC;

-- name: GetAssetDocument :one
SELECT * FROM maintenance.asset_documents WHERE id = @id;

-- name: ListPlans :many
SELECT p.*, c.name AS category_name, c.department_id, a.name AS asset_name, u.display_name AS assignee_name FROM maintenance.plans p
JOIN maintenance.categories c ON c.id = p.category_id
LEFT JOIN maintenance.assets a ON a.id = p.asset_id
LEFT JOIN identity.users u ON u.id = p.assignee_id
WHERE p.society_id = @society_id AND (sqlc.narg('asset_id')::uuid IS NULL OR p.asset_id = sqlc.narg('asset_id')::uuid)
    AND (@everything::boolean OR c.department_id = ANY(@departments::uuid[]))
ORDER BY p.status, p.next_on, lower(p.title);

-- name: LockPlan :one
SELECT * FROM maintenance.plans WHERE id = @id FOR UPDATE;

-- name: CreatePlan :one
INSERT INTO maintenance.plans (tenant_id, society_id, title, instructions, category_id, asset_id, place, assignee_id, checklist, every, unit,
    first_on, next_on, days_to_finish)
VALUES (@tenant_id, @society_id, @title, @instructions, @category_id, @asset_id, @place, @assignee_id, @checklist, @every, @unit,
    @first_on, @next_on, @days_to_finish)
RETURNING id;

-- name: UpdatePlan :execrows
UPDATE maintenance.plans SET title = @title, instructions = @instructions, category_id = @category_id, asset_id = @asset_id, place = @place,
    assignee_id = @assignee_id, checklist = @checklist, every = @every, unit = @unit, first_on = @first_on, next_on = @next_on,
    days_to_finish = @days_to_finish, status = @status, version = version + 1
WHERE id = @id AND version = @version;

-- name: PlanHasOpenTicket :one
SELECT EXISTS (SELECT 1 FROM maintenance.tickets WHERE plan_id = @plan_id AND status IN ('open', 'assigned', 'started'));

-- name: AddPlanRun :exec
INSERT INTO maintenance.plan_runs (tenant_id, society_id, plan_id, planned_for, ticket_id)
VALUES (@tenant_id, @society_id, @plan_id, @planned_for, @ticket_id);

-- name: LastPlanRun :one
SELECT max(planned_for)::date AS day FROM maintenance.plan_runs WHERE plan_id = @plan_id;

-- name: MovePlan :exec
UPDATE maintenance.plans SET next_on = @next_on WHERE id = @id;

-- name: ListContracts :many
SELECT c.*, COALESCE((SELECT jsonb_agg(jsonb_build_object('id', a.id, 'name', a.name) ORDER BY lower(a.name))
    FROM maintenance.contract_assets ca JOIN maintenance.assets a ON a.id = ca.asset_id WHERE ca.contract_id = c.id), '[]')::jsonb AS assets
FROM maintenance.contracts c
WHERE c.society_id = @society_id AND (sqlc.narg('asset_id')::uuid IS NULL OR EXISTS (
    SELECT 1 FROM maintenance.contract_assets ca WHERE ca.contract_id = c.id AND ca.asset_id = sqlc.narg('asset_id')::uuid))
ORDER BY c.ends_on DESC, lower(c.provider);

-- name: GetContract :one
SELECT * FROM maintenance.contracts WHERE id = @id;

-- name: CreateContract :one
INSERT INTO maintenance.contracts (tenant_id, society_id, kind, provider, phone, reference, starts_on, ends_on, note)
VALUES (@tenant_id, @society_id, @kind, @provider, @phone, @reference, @starts_on, @ends_on, @note) RETURNING id;

-- name: UpdateContract :execrows
UPDATE maintenance.contracts SET kind = @kind, provider = @provider, phone = @phone, reference = @reference, starts_on = @starts_on,
    ends_on = @ends_on, note = @note, version = version + 1
WHERE id = @id AND version = @version;

-- name: ClearContractAssets :exec
DELETE FROM maintenance.contract_assets WHERE contract_id = @contract_id;

-- name: AddContractAssets :execrows
INSERT INTO maintenance.contract_assets (tenant_id, society_id, contract_id, asset_id)
SELECT a.tenant_id, a.society_id, @contract_id, a.id FROM maintenance.assets a
WHERE a.society_id = @society_id AND a.id = ANY(@asset_ids::uuid[]);

-- name: ListSpareParts :many
-- The store of a club is separate from that of the society.
SELECT * FROM maintenance.spare_parts WHERE society_id = @society_id AND club_id IS NOT DISTINCT FROM sqlc.narg('club_id')::uuid
ORDER BY status, lower(name);

-- name: LockSparePart :one
SELECT * FROM maintenance.spare_parts WHERE id = @id FOR UPDATE;

-- name: CreateSparePart :one
INSERT INTO maintenance.spare_parts (tenant_id, society_id, club_id, name, unit, place, minimum, price_minor)
VALUES (@tenant_id, @society_id, @club_id, @name, @unit, @place, @minimum, @price_minor) RETURNING id;

-- name: UpdateSparePart :execrows
UPDATE maintenance.spare_parts SET name = @name, unit = @unit, place = @place, minimum = @minimum, price_minor = @price_minor, status = @status, version = version + 1
WHERE id = @id AND version = @version;

-- name: MoveStock :one
-- Fails when more would leave than there is.
UPDATE maintenance.spare_parts SET on_hand = on_hand + round(@quantity::float8::numeric, 3) WHERE id = @id RETURNING on_hand;

-- name: AddStockMovement :one
INSERT INTO maintenance.stock_movements (tenant_id, society_id, part_id, kind, quantity, ticket_id, goods_receipt_id, note, created_by)
VALUES (@tenant_id, @society_id, @part_id, @kind, @quantity, @ticket_id, @goods_receipt_id, @note, @created_by) RETURNING id;

-- name: ListStockMovements :many
SELECT m.*, u.display_name, t.number AS ticket_number, r.order_id FROM maintenance.stock_movements m
LEFT JOIN identity.users u ON u.id = m.created_by
LEFT JOIN maintenance.tickets t ON t.id = m.ticket_id
LEFT JOIN procurement.goods_receipts r ON r.id = m.goods_receipt_id
WHERE m.part_id = @part_id AND (m.created_at, m.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY m.created_at DESC, m.id DESC
LIMIT @row_limit;

-- name: UsedOnTicket :one
SELECT COALESCE(-sum(quantity), 0)::float8 AS used FROM maintenance.stock_movements WHERE ticket_id = @ticket_id AND part_id = @part_id;

-- name: ListSkilledWorkers :many
-- Everybody who can get work by itself, whichever their team, and the kinds of work that they know.
SELECT u.id, u.display_name, ARRAY(SELECT s.category_id FROM maintenance.skills s WHERE s.user_id = u.id AND s.society_id = @society_id)::uuid[] AS categories
FROM identity.users u
WHERE EXISTS (SELECT 1 FROM iam.role_assignments a
        JOIN iam.role_permissions rp ON rp.role_id = a.role_id
        JOIN iam.permissions p ON p.id = rp.permission_id AND p.code = 'maintenance.ticket.work'
        WHERE a.user_id = u.id AND a.society_id = @society_id AND a.status = 'active' AND a.scope_type IN ('society', 'department')
            AND a.valid_from <= now() AND (a.valid_until IS NULL OR a.valid_until > now())
            AND EXISTS (SELECT 1 FROM iam.current_memberships m WHERE m.user_id = a.user_id AND m.tenant_id = a.tenant_id
                AND (m.society_id IS NULL OR m.society_id = a.society_id)))
ORDER BY u.display_name, u.id;

-- name: ClearSkills :exec
DELETE FROM maintenance.skills WHERE society_id = @society_id AND user_id = @user_id;

-- name: AddSkill :exec
INSERT INTO maintenance.skills (user_id, category_id, tenant_id, society_id) VALUES (@user_id, @category_id, @tenant_id, @society_id);
