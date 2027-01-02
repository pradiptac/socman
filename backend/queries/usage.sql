-- How societies use the application, in numbers. All of it runs across the customers and names nobody.

-- name: CountFailure :exec
INSERT INTO platform.request_failures (tenant_id, society_id, day, method, route, code) VALUES (@tenant_id, @society_id, current_date, @method, @route, @code)
ON CONFLICT (society_id, day, method, route, code) DO UPDATE SET times = request_failures.times + 1;

-- name: DropOldFailures :exec
DELETE FROM platform.request_failures WHERE day < current_date - 90;

-- name: ListSocietiesInUse :many
SELECT s.id, s.name, t.name AS tenant_name, s.status, s.created_at,
    (SELECT count(*) FROM property.units u WHERE u.society_id = s.id AND u.status = 'active') AS homes,
    (SELECT count(DISTINCT a.user_id) FROM property.current_access a WHERE a.society_id = s.id AND a.user_id IS NOT NULL) AS residents_with_login,
    (SELECT count(DISTINCT x.user_id) FROM identity.sessions x WHERE x.active_society_id = s.id AND x.last_seen_at > now() - interval '7 days') AS people_last_week,
    (SELECT count(*) FROM communications.deliveries d WHERE d.society_id = s.id AND d.status = 'failed' AND d.created_at > now() - make_interval(days => @days::integer)) AS undelivered,
    (SELECT count(*) FROM platform.problem_reports r WHERE r.society_id = s.id AND r.status = 'open') AS open_problems,
    COALESCE((SELECT sum(f.times) FROM platform.request_failures f WHERE f.society_id = s.id AND f.day > current_date - @days::integer), 0)::bigint AS failures
FROM platform.societies s JOIN platform.tenants t ON t.id = s.tenant_id
WHERE s.status <> 'archived' AND (s.created_at, s.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY s.created_at DESC, s.id DESC LIMIT @row_limit;

-- name: GetSocietyInUse :one
SELECT s.id, s.name, t.name AS tenant_name, s.status, s.created_at,
    (SELECT count(*) FROM property.units u WHERE u.society_id = s.id AND u.status = 'active') AS homes,
    (SELECT count(DISTINCT a.user_id) FROM property.current_access a WHERE a.society_id = s.id AND a.user_id IS NOT NULL) AS residents_with_login,
    (SELECT count(DISTINCT x.user_id) FROM identity.sessions x WHERE x.active_society_id = s.id AND x.last_seen_at > now() - interval '7 days') AS people_last_week,
    (SELECT count(*) FROM communications.deliveries d WHERE d.society_id = s.id AND d.status = 'failed' AND d.created_at > now() - make_interval(days => @days::integer)) AS undelivered,
    (SELECT count(*) FROM platform.problem_reports r WHERE r.society_id = s.id AND r.status = 'open') AS open_problems,
    COALESCE((SELECT sum(f.times) FROM platform.request_failures f WHERE f.society_id = s.id AND f.day > current_date - @days::integer), 0)::bigint AS failures
FROM platform.societies s JOIN platform.tenants t ON t.id = s.tenant_id
WHERE s.id = @id;

-- name: CountUse :one
-- What was done in some days, each part by itself.
SELECT
    (SELECT count(*) FROM finance.invoices x WHERE x.society_id = @society_id AND x.status <> 'draft' AND x.created_at > @since::timestamptz) AS bills,
    (SELECT count(*) FROM finance.payments x WHERE x.society_id = @society_id AND x.created_at > @since::timestamptz) AS payments,
    (SELECT count(*) FROM security.passes x WHERE x.society_id = @society_id AND x.created_at > @since::timestamptz) AS passes,
    (SELECT count(*) FROM security.visits x WHERE x.society_id = @society_id AND x.created_at > @since::timestamptz) AS visits,
    (SELECT count(*) FROM security.works x WHERE x.society_id = @society_id AND x.asked_at > @since::timestamptz) AS works,
    (SELECT count(*) FROM maintenance.tickets x WHERE x.society_id = @society_id AND x.created_at > @since::timestamptz) AS requests,
    (SELECT count(*) FROM amenity.bookings x WHERE x.society_id = @society_id AND x.created_at > @since::timestamptz) AS bookings,
    (SELECT count(*) FROM organization.notices x WHERE x.society_id = @society_id AND x.status = 'published' AND x.published_at > @since::timestamptz) AS notices,
    (SELECT count(*) FROM poll.polls x WHERE x.society_id = @society_id AND x.created_at > @since::timestamptz) AS polls,
    (SELECT count(*) FROM documents.documents x WHERE x.society_id = @society_id AND x.created_at > @since::timestamptz) AS documents,
    (SELECT count(*) FROM organization.letters x WHERE x.society_id = @society_id AND x.requested_at > @since::timestamptz) AS letters,
    (SELECT count(*) FROM organization.tasks x WHERE x.society_id = @society_id AND x.created_at > @since::timestamptz) AS tasks;

-- name: ListFailures :many
SELECT f.method, f.route, f.code, sum(f.times)::bigint AS times, count(*) AS days, max(f.day)::date AS last_day FROM platform.request_failures f
WHERE f.society_id = @society_id AND f.day > current_date - @days::integer GROUP BY f.method, f.route, f.code ORDER BY sum(f.times) DESC, f.route, f.code LIMIT 50;

-- name: CountUndelivered :many
SELECT d.channel, d.reason::text AS reason, count(*) AS times FROM communications.deliveries d
WHERE d.society_id = @society_id AND d.status = 'failed' AND d.created_at > @since::timestamptz GROUP BY d.channel, d.reason ORDER BY count(*) DESC;

-- name: CountProblems :one
-- What is open counts however old it is.
SELECT count(*) FILTER (WHERE r.status = 'open') AS open, count(*) FILTER (WHERE r.created_at > @since::timestamptz) AS all_of_them,
    count(*) FILTER (WHERE r.passed_on_at IS NOT NULL AND r.answered_at IS NULL) AS waiting_for_us
FROM platform.problem_reports r WHERE r.society_id = @society_id;
