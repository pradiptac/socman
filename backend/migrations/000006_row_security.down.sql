DROP POLICY tenant_members ON identity.users;
DROP POLICY system_all ON identity.users;
ALTER TABLE identity.users DISABLE ROW LEVEL SECURITY;

DO $$
DECLARE p record;
BEGIN
    FOR p IN SELECT schemaname, tablename, policyname FROM pg_policies
        WHERE policyname IN ('tenant_isolation', 'system_only')
    LOOP
        EXECUTE format('DROP POLICY %I ON %I.%I', p.policyname, p.schemaname, p.tablename);
        EXECUTE format('ALTER TABLE %I.%I DISABLE ROW LEVEL SECURITY', p.schemaname, p.tablename);
    END LOOP;
END
$$;
