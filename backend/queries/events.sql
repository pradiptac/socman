-- name: AddOutboxEvent :one
INSERT INTO integrations.outbox_events (tenant_id, aggregate_type, aggregate_id, event_type, payload, available_at)
VALUES (@tenant_id, @aggregate_type, @aggregate_id, @event_type, @payload, COALESCE(sqlc.narg('available_at')::timestamptz, now()))
RETURNING id;

-- name: LockUnpublishedEvents :many
SELECT id, replays FROM integrations.outbox_events
WHERE published_at IS NULL AND available_at <= now()
ORDER BY available_at
LIMIT @row_limit
FOR UPDATE SKIP LOCKED;

-- name: MarkEventsPublished :exec
UPDATE integrations.outbox_events SET published_at = now() WHERE id = ANY(@ids::uuid[]);

-- name: GetEvent :one
SELECT * FROM integrations.outbox_events WHERE id = @id;

-- name: LockPendingEvent :one
-- Returns no row when the event is already processed.
SELECT * FROM integrations.outbox_events WHERE id = @id AND processed_at IS NULL FOR UPDATE;

-- name: MarkEventProcessed :exec
UPDATE integrations.outbox_events
SET processed_at = now(), attempts = attempts + 1, last_error = NULL, dead_lettered_at = NULL
WHERE id = @id;

-- name: MarkEventFailed :exec
UPDATE integrations.outbox_events
SET attempts = attempts + 1, last_error = @last_error::text,
    dead_lettered_at = CASE WHEN @final::boolean THEN now() END
WHERE id = @id;

-- name: PartWorks :one
-- Whether an account can use a part of the product now, rather than only read what is there.
SELECT EXISTS (SELECT 1 FROM platform.subscriptions b
    JOIN platform.tenants t ON t.id = b.tenant_id AND t.status NOT IN ('suspended', 'closed')
    JOIN platform.subscription_entitlements e ON e.tenant_id = b.tenant_id AND e.module = @module AND e.access = 'full'
    WHERE b.tenant_id = @tenant_id AND b.status <> 'suspended');

-- name: HoldEvent :exec
UPDATE integrations.outbox_events
SET published_at = NULL, replays = replays + 1, held = true, available_at = now() + interval '1 day'
WHERE id = @id;

-- name: ReleaseEvents :exec
UPDATE integrations.outbox_events SET held = false, available_at = now() WHERE tenant_id = @tenant_id AND held AND published_at IS NULL;

-- name: ReplayEvent :execrows
UPDATE integrations.outbox_events
SET published_at = NULL, dead_lettered_at = NULL, replays = replays + 1
WHERE id = @id AND dead_lettered_at IS NOT NULL;

-- name: OutboxBacklog :one
-- Events that wait for their time are not late.
SELECT late.n AS unpublished, late.seconds::float8 AS oldest_seconds, unfinished.seconds::float8 AS unfinished_seconds, dead.n AS dead
FROM (SELECT count(*) AS n, COALESCE(extract(epoch FROM now() - min(available_at)), 0) AS seconds
        FROM integrations.outbox_events WHERE published_at IS NULL AND available_at <= now()) late,
    (SELECT COALESCE(extract(epoch FROM now() - min(available_at)), 0) AS seconds
        FROM integrations.outbox_events WHERE published_at IS NOT NULL AND processed_at IS NULL AND dead_lettered_at IS NULL) unfinished,
    (SELECT count(*) AS n FROM integrations.outbox_events WHERE dead_lettered_at IS NOT NULL) dead;

-- name: QueueLostEvents :execrows
-- The queue remembers each event by its ID and refuses a second copy, so this only brings back what it lost.
UPDATE integrations.outbox_events SET published_at = NULL
WHERE published_at < now() - interval '15 minutes' AND processed_at IS NULL AND dead_lettered_at IS NULL;

-- name: ClaimIdempotencyKey :execrows
-- Waits for a concurrent holder of the same key to finish, then reports 0 rows. An expired key is reused.
INSERT INTO integrations.idempotency_keys (tenant_id, actor_user_id, operation, key, request_hash, expires_at)
VALUES (@tenant_id, @actor_user_id, @operation, @key, @request_hash, now() + interval '24 hours')
ON CONFLICT (tenant_id, actor_user_id, operation, key) DO UPDATE
SET request_hash = EXCLUDED.request_hash, response_body = NULL,
    expires_at = EXCLUDED.expires_at, created_at = now()
WHERE idempotency_keys.expires_at <= now();

-- name: GetIdempotentResponse :one
SELECT request_hash, response_body FROM integrations.idempotency_keys
WHERE tenant_id IS NOT DISTINCT FROM sqlc.narg('tenant_id')::uuid AND actor_user_id = @actor_user_id
    AND operation = @operation AND key = @key;

-- name: SaveIdempotentResponse :exec
UPDATE integrations.idempotency_keys SET response_body = @response_body
WHERE tenant_id IS NOT DISTINCT FROM sqlc.narg('tenant_id')::uuid AND actor_user_id = @actor_user_id
    AND operation = @operation AND key = @key;

-- name: PurgeExpiredIdempotencyKeys :execrows
DELETE FROM integrations.idempotency_keys WHERE expires_at <= now();
