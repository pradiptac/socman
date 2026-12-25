CREATE TABLE identity.users (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    display_name text NOT NULL CHECK (length(btrim(display_name)) > 0),
    primary_email text,
    primary_phone text,
    status text NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'active', 'locked', 'suspended', 'deleted')),
    email_verified_at timestamptz,
    phone_verified_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX users_email_unique_ci ON identity.users (lower(primary_email))
    WHERE primary_email IS NOT NULL;

CREATE TABLE identity.credentials (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES identity.users(id),
    credential_type text NOT NULL CHECK (credential_type IN ('password', 'external_oidc')),
    password_hash text,
    provider text,
    provider_subject text,
    created_at timestamptz NOT NULL DEFAULT now(),
    last_changed_at timestamptz NOT NULL DEFAULT now(),
    CHECK (
        (credential_type = 'password' AND password_hash IS NOT NULL
            AND provider IS NULL AND provider_subject IS NULL)
        OR (credential_type = 'external_oidc' AND password_hash IS NULL
            AND provider IS NOT NULL AND provider_subject IS NOT NULL)
    )
);

CREATE UNIQUE INDEX credentials_one_password_per_user ON identity.credentials (user_id)
    WHERE credential_type = 'password';
CREATE UNIQUE INDEX credentials_external_subject ON identity.credentials (provider, provider_subject)
    WHERE credential_type = 'external_oidc';

CREATE TABLE identity.sessions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES identity.users(id),
    access_token_hash bytea NOT NULL UNIQUE,
    access_expires_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    mfa_verified_at timestamptz,
    active_context text NOT NULL DEFAULT 'none'
        CHECK (active_context IN ('none', 'platform', 'tenant', 'society')),
    active_tenant_id uuid REFERENCES platform.tenants(id),
    active_society_id uuid,
    revoked_at timestamptz,
    revoke_reason text,
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    ip_address inet,
    user_agent text,
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (active_tenant_id, active_society_id) REFERENCES platform.societies (tenant_id, id),
    CHECK ((active_context IN ('tenant', 'society')) = (active_tenant_id IS NOT NULL)),
    CHECK ((active_context = 'society') = (active_society_id IS NOT NULL)),
    CHECK ((revoked_at IS NULL) = (revoke_reason IS NULL))
);
CREATE INDEX sessions_live_by_user ON identity.sessions (user_id) WHERE revoked_at IS NULL;

-- Used rows are kept so that a replayed token is recognised.
CREATE TABLE identity.refresh_tokens (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id uuid NOT NULL REFERENCES identity.sessions(id) ON DELETE CASCADE,
    token_hash bytea NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    used_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX refresh_tokens_one_live_per_session ON identity.refresh_tokens (session_id)
    WHERE used_at IS NULL;

CREATE TABLE identity.mfa_factors (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL UNIQUE REFERENCES identity.users(id),
    factor_type text NOT NULL DEFAULT 'totp' CHECK (factor_type = 'totp'),
    secret_ciphertext bytea,
    confirmed_at timestamptz,
    -- A new secret waits here until a code proves it works, so replacing a factor never leaves a gap.
    pending_ciphertext bytea,
    last_used_step bigint NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((secret_ciphertext IS NULL) = (confirmed_at IS NULL)),
    CHECK (secret_ciphertext IS NOT NULL OR pending_ciphertext IS NOT NULL)
);

CREATE TABLE identity.recovery_codes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES identity.users(id),
    code_hash bytea NOT NULL,
    used_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, code_hash)
);

-- One-time links that let a person set a password, sent by email.
CREATE TABLE identity.password_links (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES identity.users(id),
    purpose text NOT NULL CHECK (purpose IN ('invitation', 'reset')),
    token_hash bytea NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    used_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX password_links_open_by_user ON identity.password_links (user_id) WHERE used_at IS NULL;

CREATE TABLE identity.auth_throttles (
    key text PRIMARY KEY,
    attempts integer NOT NULL,
    window_ends_at timestamptz NOT NULL
);

GRANT SELECT, INSERT, UPDATE ON identity.users, identity.credentials, identity.sessions,
    identity.refresh_tokens, identity.password_links TO communityos_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON identity.mfa_factors, identity.recovery_codes,
    identity.auth_throttles TO communityos_app;
