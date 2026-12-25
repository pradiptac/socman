CREATE TABLE integrations.idempotency_keys (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid REFERENCES platform.tenants(id),
    actor_user_id uuid NOT NULL REFERENCES identity.users(id),
    operation text NOT NULL,
    key text NOT NULL,
    request_hash bytea NOT NULL,
    response_body jsonb,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE NULLS NOT DISTINCT (tenant_id, actor_user_id, operation, key)
);
CREATE INDEX idempotency_keys_expiry ON integrations.idempotency_keys (expires_at);

CREATE TABLE integrations.outbox_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    -- Null for events that belong to no tenant, such as a password reset.
    tenant_id uuid REFERENCES platform.tenants(id),
    aggregate_type text NOT NULL,
    aggregate_id uuid NOT NULL,
    event_type text NOT NULL,
    payload jsonb NOT NULL DEFAULT '{}'::jsonb,
    occurred_at timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz,
    -- Set in the same transaction as the handler's effects, so a repeat delivery does nothing.
    processed_at timestamptz,
    dead_lettered_at timestamptz,
    attempts integer NOT NULL DEFAULT 0,
    replays integer NOT NULL DEFAULT 0,
    last_error text
);
CREATE INDEX outbox_events_unpublished ON integrations.outbox_events (occurred_at)
    WHERE published_at IS NULL;
CREATE INDEX outbox_events_dead ON integrations.outbox_events (dead_lettered_at)
    WHERE dead_lettered_at IS NOT NULL;

CREATE TABLE audit.audit_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid,
    society_id uuid,
    actor_user_id uuid REFERENCES identity.users(id),
    action text NOT NULL,
    resource_type text NOT NULL,
    resource_id uuid,
    outcome text NOT NULL CHECK (outcome IN ('success', 'denied', 'failure')),
    request_id text,
    ip_address inet,
    user_agent text,
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
    occurred_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_events_feed ON audit.audit_events (tenant_id, occurred_at DESC, id DESC);

-- Sign-in and session events. They belong to a person rather than a tenant.
CREATE TABLE audit.security_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid REFERENCES identity.users(id),
    event_type text NOT NULL,
    outcome text NOT NULL CHECK (outcome IN ('success', 'denied', 'failure')),
    request_id text,
    ip_address inet,
    user_agent text,
    metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
    occurred_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX security_events_by_user ON audit.security_events (user_id, occurred_at DESC);

CREATE TRIGGER audit_events_append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON audit.audit_events
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();
CREATE TRIGGER security_events_append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON audit.security_events
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();

GRANT SELECT, INSERT, UPDATE, DELETE ON integrations.idempotency_keys TO communityos_app;
GRANT SELECT, INSERT, UPDATE ON integrations.outbox_events TO communityos_app;
GRANT SELECT, INSERT ON audit.audit_events, audit.security_events
    TO communityos_app;
