CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE SCHEMA platform;
CREATE SCHEMA identity;
CREATE SCHEMA iam;
CREATE SCHEMA integrations;
CREATE SCHEMA audit;

-- Session settings read by row-level security. See ADR-0002.
CREATE FUNCTION platform.current_tenant_id() RETURNS uuid
    LANGUAGE sql STABLE PARALLEL SAFE
    AS $$ SELECT NULLIF(current_setting('app.tenant_id', true), '')::uuid $$;

CREATE FUNCTION platform.is_system_scope() RETURNS boolean
    LANGUAGE sql STABLE PARALLEL SAFE
    AS $$ SELECT COALESCE(current_setting('app.scope', true), '') = 'system' $$;

CREATE FUNCTION platform.reject_change() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    RAISE EXCEPTION '%.% is append-only', TG_TABLE_SCHEMA, TG_TABLE_NAME
        USING ERRCODE = 'restrict_violation';
END
$$;

-- Privileges are granted to this group role; login users are members of it. Normally an administrator
-- creates it, because the login that runs migrations may not create roles. It is created here only for a
-- login that may. Roles are shared by the whole cluster, so another database may be doing the same.
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'communityos_app') THEN
        CREATE ROLE communityos_app NOLOGIN;
    END IF;
EXCEPTION WHEN duplicate_object OR unique_violation THEN
    NULL;
END
$$;

GRANT USAGE ON SCHEMA platform, identity, iam, integrations, audit TO communityos_app;
