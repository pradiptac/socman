CREATE TABLE iam.roles (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code text NOT NULL UNIQUE,
    name text NOT NULL,
    description text NOT NULL,
    -- Scope types at which the role may be assigned.
    assignable_scopes text[] NOT NULL CHECK (cardinality(assignable_scopes) > 0),
    requires_mfa boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE iam.permissions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code text NOT NULL UNIQUE CHECK (code ~ '^[a-z_]+\.[a-z_]+\.[a-z_]+$'),
    description text NOT NULL,
    -- Read permissions keep working while a tenant is suspended.
    is_read boolean NOT NULL,
    -- Tenant and society grants stop at a club's edge unless this is set.
    inherits_to_club boolean NOT NULL DEFAULT false
);

CREATE TABLE iam.role_permissions (
    role_id uuid NOT NULL REFERENCES iam.roles(id),
    permission_id uuid NOT NULL REFERENCES iam.permissions(id),
    access text NOT NULL DEFAULT 'any' CHECK (access IN ('any', 'own', 'assigned')),
    PRIMARY KEY (role_id, permission_id)
);

CREATE TABLE iam.memberships (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES identity.users(id),
    tenant_id uuid NOT NULL REFERENCES platform.tenants(id),
    -- Null means the whole tenant.
    society_id uuid,
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended', 'ended')),
    valid_from timestamptz NOT NULL DEFAULT now(),
    valid_until timestamptz,
    created_by uuid REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    CHECK (valid_until IS NULL OR valid_until > valid_from)
);
-- Ended rows stay as history; only one current membership per place.
CREATE UNIQUE INDEX memberships_one_current ON iam.memberships (user_id, tenant_id, society_id)
    NULLS NOT DISTINCT WHERE status <> 'ended';
CREATE INDEX memberships_by_place ON iam.memberships (tenant_id, society_id);

CREATE TABLE iam.role_assignments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES identity.users(id),
    role_id uuid NOT NULL REFERENCES iam.roles(id),
    scope_type text NOT NULL CHECK (scope_type IN ('platform', 'tenant', 'society', 'department',
        'building', 'unit', 'gate', 'club', 'facility', 'assigned_resource')),
    tenant_id uuid REFERENCES platform.tenants(id),
    society_id uuid,
    -- Identifies the department, building, unit and so on for scopes narrower than a society.
    scope_id uuid,
    valid_from timestamptz NOT NULL DEFAULT now(),
    valid_until timestamptz,
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended', 'revoked')),
    granted_by uuid REFERENCES identity.users(id),
    revoked_by uuid REFERENCES identity.users(id),
    revoked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    CHECK (valid_until IS NULL OR valid_until > valid_from),
    CHECK (granted_by IS NULL OR granted_by <> user_id),
    CHECK ((scope_type = 'platform') = (tenant_id IS NULL)),
    CHECK ((scope_type IN ('platform', 'tenant')) = (society_id IS NULL)),
    CHECK ((scope_type IN ('platform', 'tenant', 'society')) = (scope_id IS NULL))
);
CREATE UNIQUE INDEX role_assignments_one_current
    ON iam.role_assignments (user_id, role_id, scope_type, tenant_id, society_id, scope_id)
    NULLS NOT DISTINCT WHERE status <> 'revoked';
CREATE INDEX role_assignments_by_place ON iam.role_assignments (tenant_id, society_id);

-- Explicit denials. They win over every grant.
CREATE TABLE iam.authorization_policies (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES platform.tenants(id),
    society_id uuid,
    user_id uuid NOT NULL REFERENCES identity.users(id),
    permission_id uuid NOT NULL REFERENCES iam.permissions(id),
    effect text NOT NULL DEFAULT 'deny' CHECK (effect = 'deny'),
    reason text NOT NULL,
    valid_from timestamptz NOT NULL DEFAULT now(),
    valid_until timestamptz,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    CHECK (valid_until IS NULL OR valid_until > valid_from)
);
CREATE INDEX authorization_policies_by_user ON iam.authorization_policies (user_id, tenant_id);

-- Every context a user may enter right now. Context switching and each request both rely on it.
CREATE VIEW iam.user_contexts WITH (security_invoker = true) AS
WITH current_memberships AS (
    SELECT m.user_id, m.tenant_id, m.society_id
    FROM iam.memberships m
    JOIN platform.tenants t ON t.id = m.tenant_id AND t.status <> 'closed'
    WHERE m.status = 'active' AND m.valid_from <= now()
        AND (m.valid_until IS NULL OR m.valid_until > now())
), current_assignments AS (
    SELECT a.user_id, a.scope_type, a.tenant_id
    FROM iam.role_assignments a
    WHERE a.status = 'active' AND a.valid_from <= now()
        AND (a.valid_until IS NULL OR a.valid_until > now())
)
SELECT DISTINCT a.user_id, 'platform'::text AS kind, NULL::uuid AS tenant_id, NULL::uuid AS society_id
FROM current_assignments a WHERE a.scope_type = 'platform'
UNION
SELECT m.user_id, 'tenant', m.tenant_id, NULL
FROM current_memberships m WHERE m.society_id IS NULL
UNION
SELECT m.user_id, 'society', m.tenant_id, m.society_id
FROM current_memberships m
JOIN platform.societies s ON s.id = m.society_id AND s.status <> 'archived'
UNION
-- Someone with a role across the whole tenant may enter each of its societies.
SELECT m.user_id, 'society', m.tenant_id, s.id
FROM current_memberships m
JOIN platform.societies s ON s.tenant_id = m.tenant_id AND s.status <> 'archived'
WHERE m.society_id IS NULL AND EXISTS (
    SELECT 1 FROM current_assignments a
    WHERE a.user_id = m.user_id AND a.scope_type = 'tenant' AND a.tenant_id = m.tenant_id);

GRANT SELECT ON iam.user_contexts, iam.roles, iam.permissions, iam.role_permissions TO communityos_app;
GRANT SELECT, INSERT, UPDATE ON iam.memberships, iam.role_assignments, iam.authorization_policies
    TO communityos_app;
