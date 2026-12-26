DROP VIEW documents.unit_readers;
-- Without a unit, only the office may see such a document.
ALTER TABLE documents.documents DROP COLUMN unit_id, DROP CONSTRAINT documents_audience_check;
UPDATE documents.documents SET audience = 'office' WHERE audience = 'unit';
ALTER TABLE documents.documents ADD CONSTRAINT documents_audience_check CHECK (audience IN ('everyone', 'owners', 'committee', 'office'));

-- A notice to some must not become one to all.
UPDATE organization.notices n SET status = 'withdrawn', withdrawn_reason = 'Was not for everyone', version = version + 1
WHERE status <> 'withdrawn' AND NOT organization.notice_is_for_all(id);
DROP FUNCTION organization.notice_is_for_all;
DROP VIEW organization.notice_people;
DROP TRIGGER keep_audience ON organization.notices;
DROP TABLE organization.notice_places;
DROP FUNCTION organization.keep_audience;
ALTER TABLE organization.notices DROP COLUMN audience;
DROP VIEW property.unit_people, property.unit_links;

DELETE FROM iam.role_permissions rp USING iam.permissions p WHERE p.id = rp.permission_id AND p.code = 'iam.role.manage';
DELETE FROM iam.permissions WHERE code = 'iam.role.manage';
DELETE FROM iam.role_assignments a USING iam.roles r WHERE r.id = a.role_id AND r.society_id IS NOT NULL;
DELETE FROM iam.role_permissions rp USING iam.roles r WHERE r.id = rp.role_id AND r.society_id IS NOT NULL;
DELETE FROM iam.roles WHERE society_id IS NOT NULL;
REVOKE INSERT, DELETE ON iam.role_permissions FROM communityos_app;
REVOKE INSERT, UPDATE ON iam.roles FROM communityos_app;
DROP POLICY own_roles_add ON iam.role_permissions;
DROP POLICY own_roles_remove ON iam.role_permissions;
DROP POLICY readable ON iam.role_permissions;
ALTER TABLE iam.role_permissions DISABLE ROW LEVEL SECURITY;
DROP POLICY tenant_isolation ON iam.roles;
DROP POLICY fixed_roles ON iam.roles;
ALTER TABLE iam.roles DISABLE ROW LEVEL SECURITY,
    DROP COLUMN created_by, DROP COLUMN version, DROP COLUMN status, DROP COLUMN society_id, DROP COLUMN tenant_id;

DROP FUNCTION identity.language_of;
ALTER TABLE identity.users DROP COLUMN language;
ALTER TABLE platform.societies DROP COLUMN language;
