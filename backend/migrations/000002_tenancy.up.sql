CREATE TABLE platform.tenants (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code text NOT NULL UNIQUE CHECK (code ~ '^[a-z0-9][a-z0-9-]{1,48}[a-z0-9]$'),
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    tenant_type text NOT NULL CHECK (tenant_type IN ('direct_customer', 'reseller', 'management_company')),
    status text NOT NULL DEFAULT 'provisioning'
        CHECK (status IN ('provisioning', 'active', 'suspended', 'closed')),
    status_reason text,
    timezone text NOT NULL,
    default_currency char(3) NOT NULL CHECK (default_currency ~ '^[A-Z]{3}$'),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE platform.organizations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES platform.tenants(id),
    name text NOT NULL,
    organization_type text NOT NULL CHECK (organization_type IN ('reseller', 'management_company')),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended', 'archived')),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, name)
);

CREATE TABLE platform.societies (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES platform.tenants(id),
    organization_id uuid,
    code text NOT NULL CHECK (code ~ '^[a-z0-9][a-z0-9-]{1,48}[a-z0-9]$'),
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    registered_name text,
    registration_number text,
    -- No default: the applicable rules depend on it, so it must be chosen.
    jurisdiction_code text NOT NULL CHECK (jurisdiction_code ~ '^[A-Z]{2}(-[A-Z0-9]{1,3})?$'),
    timezone text NOT NULL,
    currency char(3) NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    address jsonb NOT NULL DEFAULT '{}'::jsonb,
    settings jsonb NOT NULL DEFAULT '{}'::jsonb,
    status text NOT NULL DEFAULT 'onboarding'
        CHECK (status IN ('onboarding', 'active', 'suspended', 'archived')),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, code),
    FOREIGN KEY (tenant_id, organization_id) REFERENCES platform.organizations (tenant_id, id)
);

GRANT SELECT, INSERT, UPDATE ON platform.tenants, platform.organizations, platform.societies
    TO communityos_app;
