-- A society that is its own customer can let a management company in and take that back. Its records stay
-- in its own account the whole time. See ADR-0011.
CREATE TABLE platform.management_links (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    manager_tenant_id uuid NOT NULL REFERENCES platform.tenants(id),
    status text NOT NULL DEFAULT 'offered' CHECK (status IN ('offered', 'active', 'ended')),
    offered_by uuid NOT NULL REFERENCES identity.users(id),
    offered_at timestamptz NOT NULL DEFAULT now(),
    accepted_by uuid REFERENCES identity.users(id),
    accepted_at timestamptz,
    ended_by uuid REFERENCES identity.users(id),
    ended_at timestamptz,
    end_reason text,
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    CHECK (manager_tenant_id <> tenant_id),
    CHECK (status <> 'active' OR accepted_at IS NOT NULL),
    CHECK ((status = 'ended') = (ended_at IS NOT NULL))
);
CREATE UNIQUE INDEX management_links_one_open ON platform.management_links (society_id) WHERE status <> 'ended';
CREATE INDEX management_links_by_manager ON platform.management_links (manager_tenant_id);

-- Memberships that exist only because of the link, and end with it.
ALTER TABLE iam.memberships ADD COLUMN management_link_id uuid,
    ADD FOREIGN KEY (tenant_id, society_id, management_link_id)
        REFERENCES platform.management_links (tenant_id, society_id, id);
CREATE INDEX memberships_by_link ON iam.memberships (management_link_id) WHERE management_link_id IS NOT NULL;

-- They also count only while the link is active and the person still belongs to the company.
CREATE OR REPLACE VIEW iam.current_memberships WITH (security_invoker = true) AS
SELECT m.user_id, m.tenant_id, m.society_id
FROM iam.memberships m
JOIN platform.tenants t ON t.id = m.tenant_id AND t.status <> 'closed'
WHERE m.status = 'active' AND m.valid_from <= now() AND (m.valid_until IS NULL OR m.valid_until > now())
    AND (m.management_link_id IS NULL OR EXISTS (
        SELECT 1 FROM platform.management_links l
        JOIN iam.memberships staff ON staff.tenant_id = l.manager_tenant_id AND staff.society_id IS NULL
        WHERE l.id = m.management_link_id AND l.status = 'active' AND staff.user_id = m.user_id
            AND staff.status = 'active' AND staff.valid_from <= now()
            AND (staff.valid_until IS NULL OR staff.valid_until > now())));

GRANT SELECT, INSERT, UPDATE ON platform.management_links TO communityos_app;

ALTER TABLE platform.management_links ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON platform.management_links USING (platform.is_system_scope()
    OR tenant_id = platform.current_tenant_id());

INSERT INTO iam.permissions (code, is_read, inherits_to_club, description) VALUES
    ('tenant.organization.manage', false, false, 'Manage the companies that run societies in this account'),
    ('tenant.management.manage', false, false, 'Accept societies of other accounts and choose who works there'),
    ('society.management.manage', false, false, 'Let a management company in and end its access');
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, 'any' FROM iam.roles r, iam.permissions p
WHERE (r.code, p.code) IN (('tenant_admin', 'tenant.organization.manage'), ('tenant_admin', 'tenant.management.manage'),
    ('tenant_admin', 'society.management.manage'), ('society_admin', 'society.management.manage'));
