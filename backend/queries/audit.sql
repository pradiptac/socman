-- name: AddAuditEvent :exec
INSERT INTO audit.audit_events (tenant_id, society_id, actor_user_id, action, resource_type, resource_id,
    outcome, request_id, ip_address, user_agent, metadata)
VALUES (@tenant_id, @society_id, @actor_user_id, @action, @resource_type, @resource_id,
    @outcome, @request_id, @ip_address, @user_agent, @metadata);

-- name: AddSecurityEvent :exec
INSERT INTO audit.security_events (user_id, event_type, outcome, request_id, ip_address, user_agent, metadata)
VALUES (@user_id, @event_type, @outcome, @request_id, @ip_address, @user_agent, @metadata);

-- name: CountFailedSignIns :one
SELECT count(*) FROM audit.security_events
WHERE occurred_at > now() - interval '15 minutes' AND outcome <> 'success' AND event_type IN ('login', 'mfa', 'refresh_token_reused');

-- name: ListAuditEvents :many
-- A null tenant lists platform events. A null society lists the whole tenant.
SELECT e.id, e.society_id, e.action, e.resource_type, e.resource_id, e.outcome, e.request_id, e.metadata,
    e.occurred_at, e.actor_user_id, u.display_name AS actor_name,
    COALESCE(e.metadata ->> 'target', person.display_name, resident.display_name, society.name, tenant.name, '')::text AS target_name
-- The ID of the person is worked out in here, or each row would be compared with every login.
FROM (SELECT a.*, (a.metadata ->> 'user_id')::uuid AS person_id FROM audit.audit_events a
    WHERE (a.tenant_id = sqlc.narg('tenant_id')::uuid OR sqlc.narg('tenant_id')::uuid IS NULL AND a.tenant_id IS NULL)
        AND (sqlc.narg('society_id')::uuid IS NULL OR a.society_id = sqlc.narg('society_id')::uuid)
        AND (a.occurred_at, a.id) < (@before_at::timestamptz, @before_id::uuid)
    ORDER BY a.occurred_at DESC, a.id DESC
    LIMIT @row_limit) e
LEFT JOIN identity.users u ON u.id = e.actor_user_id
LEFT JOIN identity.users person ON person.id = e.person_id
LEFT JOIN resident.residents resident ON e.resource_type = 'resident' AND resident.id = e.resource_id
LEFT JOIN platform.societies society ON e.resource_type = 'society' AND society.id = e.resource_id
LEFT JOIN platform.tenants tenant ON e.resource_type = 'tenant' AND tenant.id = e.resource_id
ORDER BY e.occurred_at DESC, e.id DESC;
