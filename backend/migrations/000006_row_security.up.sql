-- Second line of defence behind the application's own checks. See ADR-0002.
ALTER TABLE platform.tenants ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON platform.tenants
    USING (platform.is_system_scope() OR id = platform.current_tenant_id());

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['platform.organizations', 'platform.societies', 'iam.memberships',
        'iam.role_assignments', 'iam.authorization_policies', 'integrations.idempotency_keys',
        'integrations.outbox_events', 'audit.audit_events']
    LOOP
        EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %s USING (platform.is_system_scope()
            OR tenant_id = platform.current_tenant_id())', t);
    END LOOP;

    -- Authentication data is never visible from inside a tenant.
    FOREACH t IN ARRAY ARRAY['identity.credentials', 'identity.sessions', 'identity.refresh_tokens',
        'identity.mfa_factors', 'identity.recovery_codes', 'identity.password_links',
        'identity.auth_throttles', 'audit.security_events']
    LOOP
        EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY system_only ON %s USING (platform.is_system_scope())', t);
    END LOOP;
END
$$;

-- A tenant sees the people who are, or were, its members. It cannot change them.
ALTER TABLE identity.users ENABLE ROW LEVEL SECURITY;
CREATE POLICY system_all ON identity.users USING (platform.is_system_scope());
CREATE POLICY tenant_members ON identity.users FOR SELECT USING (EXISTS (
    SELECT 1 FROM iam.memberships m
    WHERE m.user_id = users.id AND m.tenant_id = platform.current_tenant_id()));
