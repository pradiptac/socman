-- name: LockAuditCopies :one
-- Several workers may try. One does it.
SELECT pg_try_advisory_xact_lock(hashtextextended('audit copies', 0));

-- name: ListAuditCopies :many
SELECT * FROM audit.copies WHERE day > @after::date ORDER BY day;

-- name: LastAuditCopy :one
-- Days that are not over yet can only have been written by somebody who wants the copies to stop.
SELECT * FROM audit.copies WHERE day < @today::date ORDER BY day DESC LIMIT 1;

-- name: FirstAuditDay :one
SELECT ((SELECT min(occurred_at) FROM (SELECT occurred_at FROM audit.audit_events UNION ALL SELECT occurred_at FROM audit.security_events) e) AT TIME ZONE 'UTC')::timestamp;

-- name: AddAuditCopy :exec
INSERT INTO audit.copies (day, object_key, events, sha256, locked_until) VALUES (@day, @object_key, @events, @sha256, @locked_until);

-- name: ListAuditLines :many
-- Every field of what happened in a stretch of time, as text that is the same whenever it is made.
SELECT line::text FROM (
    SELECT occurred_at, id, jsonb_build_object('trail', 'audit') || to_jsonb(a.*) || jsonb_build_object('occurred_at', a.occurred_at AT TIME ZONE 'UTC') AS line
    FROM audit.audit_events a WHERE a.occurred_at >= @from_at AND a.occurred_at < @until_at
    UNION ALL
    SELECT occurred_at, id, jsonb_build_object('trail', 'security') || to_jsonb(s.*) || jsonb_build_object('occurred_at', s.occurred_at AT TIME ZONE 'UTC')
    FROM audit.security_events s WHERE s.occurred_at >= @from_at AND s.occurred_at < @until_at
) e ORDER BY occurred_at, id;
