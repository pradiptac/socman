-- What running the platform needs: getting people back in who lost their second step or whose account has no
-- administrator any more, and copies of the audit trail that nobody can change.

CREATE TABLE platform.account_recoveries (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    kind text NOT NULL CHECK (kind IN ('two_step', 'administrator')),
    -- Who gets back in without their authenticator app and recovery codes.
    user_id uuid REFERENCES identity.users(id),
    -- The account that gets a new administrator, and who that is.
    tenant_id uuid REFERENCES platform.tenants(id),
    admin_email text CHECK (length(admin_email) BETWEEN 3 AND 254),
    admin_name text CHECK (length(btrim(admin_name)) BETWEEN 1 AND 120),
    reason text NOT NULL CHECK (length(btrim(reason)) BETWEEN 1 AND 500),
    -- How we know that it is really them. Never the number or a picture of a document.
    identity_check text NOT NULL CHECK (length(btrim(identity_check)) BETWEEN 1 AND 500),
    requested_by uuid NOT NULL REFERENCES identity.users(id),
    requested_at timestamptz NOT NULL DEFAULT now(),
    status text NOT NULL DEFAULT 'requested' CHECK (status IN ('requested', 'approved', 'declined', 'withdrawn')),
    decided_by uuid REFERENCES identity.users(id),
    decided_at timestamptz,
    CHECK ((kind = 'two_step') = (user_id IS NOT NULL)),
    CHECK ((kind = 'administrator') = (tenant_id IS NOT NULL)),
    CHECK ((tenant_id IS NULL) = (admin_email IS NULL) AND (tenant_id IS NULL) = (admin_name IS NULL)),
    CHECK ((status IN ('approved', 'declined')) = (decided_at IS NOT NULL) AND (decided_by IS NULL) = (decided_at IS NULL)),
    -- Two people, and neither of them for themselves.
    CHECK (decided_by <> requested_by AND user_id <> requested_by AND user_id <> decided_by)
);
CREATE UNIQUE INDEX account_recoveries_one_open_person ON platform.account_recoveries (user_id) WHERE status = 'requested';
CREATE UNIQUE INDEX account_recoveries_one_open_account ON platform.account_recoveries (tenant_id) WHERE status = 'requested';
CREATE INDEX account_recoveries_by_time ON platform.account_recoveries (requested_at DESC, id DESC);
ALTER TABLE platform.account_recoveries ENABLE ROW LEVEL SECURITY;
CREATE POLICY platform_only ON platform.account_recoveries USING (platform.is_system_scope());
CREATE TRIGGER keep_record BEFORE UPDATE OR DELETE ON platform.account_recoveries
    FOR EACH ROW EXECUTE FUNCTION finance.keep_record('status', 'decided_by', 'decided_at');
GRANT SELECT, INSERT, UPDATE ON platform.account_recoveries TO communityos_app;

-- Which day of the audit trail lies where in the locked storage. Each copy names the one before it, so that none
-- can be taken out unseen.
CREATE TABLE audit.copies (
    day date PRIMARY KEY,
    object_key text NOT NULL UNIQUE,
    events integer NOT NULL CHECK (events >= 0),
    sha256 bytea NOT NULL CHECK (length(sha256) = 32),
    locked_until timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE audit.copies ENABLE ROW LEVEL SECURITY;
CREATE POLICY platform_only ON audit.copies USING (platform.is_system_scope());
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE OR TRUNCATE ON audit.copies
    FOR EACH STATEMENT EXECUTE FUNCTION platform.reject_change();
GRANT SELECT, INSERT ON audit.copies TO communityos_app;

-- Both trails grow in the order of time, so this small index finds a day.
CREATE INDEX audit_events_by_time ON audit.audit_events USING brin (occurred_at);
CREATE INDEX security_events_by_time ON audit.security_events USING brin (occurred_at);

-- Events that were queued and are not handled yet. If the queue is lost with its memory, they are queued again.
CREATE INDEX outbox_events_unfinished ON integrations.outbox_events (published_at)
    WHERE published_at IS NOT NULL AND processed_at IS NULL AND dead_lettered_at IS NULL;

INSERT INTO iam.permissions (code, is_read, inherits_to_club, module, when_suspended, description) VALUES
    ('platform.recovery.view', true, false, 'core', false, 'See who was let back in without their second step'),
    ('platform.recovery.request', false, false, 'core', false, 'Ask to let somebody back in after checking who they are'),
    ('platform.recovery.approve', false, false, 'core', false, 'Let somebody back in when a colleague asked for it');

WITH wanted (role, codes) AS (VALUES
    ('platform_super_admin', '{platform.recovery.view,platform.recovery.request,platform.recovery.approve}'::text[]),
    ('platform_ops_admin', '{platform.recovery.view,platform.recovery.request,platform.recovery.approve}'),
    ('platform_support', '{platform.recovery.view,platform.recovery.request}'),
    ('platform_auditor', '{platform.recovery.view}')
)
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, 'any'
FROM wanted w CROSS JOIN LATERAL unnest(w.codes) AS c (code)
LEFT JOIN iam.roles r ON r.code = w.role
LEFT JOIN iam.permissions p ON p.code = c.code;
