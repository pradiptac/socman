-- Reports about problems with the application, and the guide for a new society. See ADR-0080 and ADR-0081.

-- name: AddProblem :one
INSERT INTO platform.problem_reports (tenant_id, society_id, reported_by, page, words, passed_on_by, passed_on_at)
SELECT @tenant_id, @society_id, @reported_by, @page, @words, CASE WHEN sqlc.narg('society_id')::uuid IS NULL THEN @reported_by::uuid END,
    CASE WHEN sqlc.narg('society_id')::uuid IS NULL THEN now() END RETURNING id;

-- name: CountProblemsToday :one
SELECT count(*) FROM platform.problem_reports WHERE reported_by = @user_id AND created_at > now() - interval '24 hours';

-- name: GetProblem :one
SELECT * FROM platform.problem_reports WHERE id = @id;

-- name: LockProblem :one
SELECT * FROM platform.problem_reports WHERE id = @id FOR UPDATE;

-- name: SetProblemPicture :execrows
UPDATE platform.problem_reports SET picture_id = @picture_id WHERE id = @id AND picture_id IS NULL;

-- name: ListProblems :many
-- Those of a society for its office, newest first.
SELECT sqlc.embed(r), u.display_name AS reported_by_name, c.display_name AS closed_by_name
FROM platform.problem_reports r JOIN identity.users u ON u.id = r.reported_by LEFT JOIN identity.users c ON c.id = r.closed_by
WHERE r.society_id = @society_id AND (NOT @open_only::boolean OR r.status = 'open') AND (r.created_at, r.id) < (@before_at, @before_id::uuid)
ORDER BY r.created_at DESC, r.id DESC LIMIT @row_limit;

-- name: ListMyProblems :many
SELECT id, page, words, created_at, status, answer, our_answer, society_id, (picture_id IS NOT NULL)::boolean AS has_picture FROM platform.problem_reports
WHERE reported_by = @user_id AND tenant_id = @tenant_id AND society_id IS NOT DISTINCT FROM sqlc.narg('society_id')::uuid
ORDER BY created_at DESC, id DESC LIMIT 50;

-- name: CloseProblem :exec
UPDATE platform.problem_reports SET status = 'closed', answer = @answer, closed_by = @closed_by, closed_at = now() WHERE id = @id;

-- name: PassProblemOn :exec
UPDATE platform.problem_reports SET passed_on_by = @passed_on_by, passed_on_at = now(), passed_note = @note, picture_passed = @picture_passed WHERE id = @id;

-- name: ListPassedProblems :many
-- For us: what societies and accounts passed on, without the name of whoever wrote it.
SELECT r.id, r.page, r.words, r.created_at, r.passed_on_at::timestamptz AS passed_on_at, r.passed_note, r.picture_passed, r.our_answer, r.answered_at,
    t.name AS tenant_name, s.name AS society_name, a.display_name AS answered_by_name
FROM platform.problem_reports r JOIN platform.tenants t ON t.id = r.tenant_id LEFT JOIN platform.societies s ON s.id = r.society_id
LEFT JOIN identity.users a ON a.id = r.answered_by
WHERE r.passed_on_at IS NOT NULL AND (NOT @open_only::boolean OR r.answered_at IS NULL) AND (r.passed_on_at, r.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY r.passed_on_at DESC, r.id DESC LIMIT @row_limit;

-- name: AnswerProblem :exec
UPDATE platform.problem_reports SET our_answer = @answer, answered_by = @answered_by, answered_at = now() WHERE id = @id;

-- name: SetupFacts :one
-- What a society has entered so far. Every step of the guide follows from this.
WITH book AS (SELECT b.id FROM finance.books b WHERE b.society_id = @society_id AND b.club_id IS NULL),
today AS (SELECT (now() AT TIME ZONE s.timezone)::date AS day FROM platform.societies s WHERE s.id = @society_id)
SELECT (SELECT count(*) FROM property.units u WHERE u.society_id = @society_id AND u.status = 'active') AS homes,
    (SELECT count(*) FROM property.units u, today WHERE u.society_id = @society_id AND u.status = 'active' AND NOT EXISTS (
        SELECT 1 FROM property.ownerships o WHERE o.unit_id = u.id AND (o.valid_until IS NULL OR o.valid_until > today.day))) AS homes_without_owner,
    (SELECT count(*) FROM resident.residents r WHERE r.society_id = @society_id) AS people,
    (SELECT count(*) FROM resident.residents r WHERE r.society_id = @society_id AND r.user_id IS NOT NULL) AS invited,
    (SELECT count(*) FROM resident.residents r, today WHERE r.society_id = @society_id AND r.kind = 'person' AND r.user_id IS NULL AND r.email IS NOT NULL
        AND (EXISTS (SELECT 1 FROM property.ownerships o WHERE o.resident_id = r.id AND (o.valid_until IS NULL OR o.valid_until > today.day))
            OR EXISTS (SELECT 1 FROM property.household_members m WHERE m.resident_id = r.id AND (m.valid_until IS NULL OR m.valid_until > today.day)))) AS to_invite,
    (SELECT count(DISTINCT a.user_id) FROM iam.role_assignments a JOIN iam.roles r ON r.id = a.role_id
        WHERE a.society_id = @society_id AND a.status = 'active' AND (a.valid_until IS NULL OR a.valid_until > now())
            AND r.code IN ('society_admin', 'president', 'secretary', 'treasurer', 'accountant')) AS team,
    (SELECT count(DISTINCT a.user_id) FROM iam.role_assignments a JOIN iam.roles r ON r.id = a.role_id
        WHERE a.society_id = @society_id AND a.status = 'active' AND (a.valid_until IS NULL OR a.valid_until > now()) AND r.code = 'gate_guard') AS guards,
    (SELECT count(*) FROM security.gates g WHERE g.society_id = @society_id AND g.status = 'active') AS gates,
    (SELECT count(*) FROM security.emergency_numbers n WHERE n.society_id = @society_id) AS emergency_numbers,
    (SELECT count(*) FROM finance.money_accounts m JOIN book ON book.id = m.book_id) AS money_accounts,
    (SELECT count(*) FROM finance.charges c JOIN book ON book.id = c.book_id) AS charges,
    (SELECT count(*) FROM finance.invoices i JOIN book ON book.id = i.book_id
        WHERE i.status = 'published' AND EXISTS (SELECT 1 FROM finance.invoice_lines l JOIN finance.accounts a ON a.id = l.account_id
            WHERE l.invoice_id = i.id AND a.purpose = 'opening')) AS opening_dues,
    (SELECT count(*) FROM finance.invoices i JOIN book ON book.id = i.book_id JOIN finance.billing_runs r ON r.id = i.run_id
        WHERE i.status = 'published' AND NOT EXISTS (SELECT 1 FROM finance.invoice_lines l JOIN finance.accounts a ON a.id = l.account_id
            WHERE l.invoice_id = i.id AND a.purpose = 'opening')) AS bills;

-- name: ListSetupSkips :many
SELECT step FROM platform.setup_skips WHERE society_id = @society_id;

-- name: SkipSetupStep :execrows
INSERT INTO platform.setup_skips (society_id, step, tenant_id, skipped_by) VALUES (@society_id, @step, @tenant_id, @skipped_by) ON CONFLICT DO NOTHING;

-- name: TakeUpSetupStep :execrows
DELETE FROM platform.setup_skips WHERE society_id = @society_id AND step = @step;

-- name: ListFullModules :many
SELECT module FROM platform.subscription_entitlements WHERE tenant_id = @tenant_id AND access = 'full';

-- name: LockReporter :exec
-- So that many reports at once do not all find the last free place of the day.
SELECT pg_advisory_xact_lock(hashtextextended('problem:' || @user_id::uuid, 0));
