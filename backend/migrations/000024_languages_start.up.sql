----------------------------------------------------------------------------------------------------------
-- Languages. A society sets the first one, and each person may choose another. See ADR-0042.

ALTER TABLE platform.societies ADD COLUMN language text NOT NULL DEFAULT 'en' CHECK (language IN ('en', 'hi', 'kn', 'mr'));
-- Null follows the society.
ALTER TABLE identity.users ADD COLUMN language text CHECK (language IN ('en', 'hi', 'kn', 'mr'));

-- For what is sent without a society, such as a new password.
CREATE FUNCTION identity.language_of(person uuid) RETURNS text
    LANGUAGE sql STABLE
    AS $$
    SELECT COALESCE((SELECT u.language FROM identity.users u WHERE u.id = person),
        (SELECT s.language FROM iam.user_contexts c JOIN platform.societies s ON s.id = c.society_id
            WHERE c.user_id = person ORDER BY s.created_at LIMIT 1), 'en')
$$;

----------------------------------------------------------------------------------------------------------
-- Roles that a society puts together itself, from permissions that exist. See ADR-0044.

ALTER TABLE iam.roles ADD COLUMN tenant_id uuid,
    ADD COLUMN society_id uuid,
    ADD COLUMN status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'retired')),
    ADD COLUMN version integer NOT NULL DEFAULT 1,
    ADD COLUMN created_by uuid REFERENCES identity.users(id),
    ADD FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    ADD CHECK ((tenant_id IS NULL) = (society_id IS NULL)),
    ADD CHECK (society_id IS NULL OR assignable_scopes = '{society}'),
    ADD CHECK (society_id IS NOT NULL OR status = 'active');
CREATE UNIQUE INDEX roles_one_per_name ON iam.roles (society_id, lower(name)) WHERE society_id IS NOT NULL AND status = 'active';

ALTER TABLE iam.roles ENABLE ROW LEVEL SECURITY;
CREATE POLICY fixed_roles ON iam.roles FOR SELECT USING (tenant_id IS NULL);
CREATE POLICY tenant_isolation ON iam.roles USING (tenant_id IS NOT NULL
    AND ((SELECT platform.is_system_scope()) OR tenant_id = (SELECT platform.current_tenant_id())));
ALTER TABLE iam.role_permissions ENABLE ROW LEVEL SECURITY;
CREATE POLICY readable ON iam.role_permissions FOR SELECT USING (true);
-- What a fixed role may do changes only by migration.
CREATE POLICY own_roles_add ON iam.role_permissions FOR INSERT WITH CHECK (EXISTS (
    SELECT 1 FROM iam.roles r WHERE r.id = role_id AND r.tenant_id = platform.current_tenant_id()));
CREATE POLICY own_roles_remove ON iam.role_permissions FOR DELETE USING (EXISTS (
    SELECT 1 FROM iam.roles r WHERE r.id = role_id AND r.tenant_id = platform.current_tenant_id()));
GRANT INSERT, UPDATE ON iam.roles TO communityos_app;
GRANT INSERT, DELETE ON iam.role_permissions TO communityos_app;

INSERT INTO iam.permissions (code, is_read, inherits_to_club, module, when_suspended, description) VALUES
    ('iam.role.manage', false, false, 'core', false, 'Put together own roles');
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, 'any' FROM iam.roles r, iam.permissions p WHERE r.code IN ('society_admin', 'tenant_admin') AND p.code = 'iam.role.manage';

----------------------------------------------------------------------------------------------------------
-- Notices to some of the people, and documents for one unit. See ADR-0045.

-- Everybody with a login who has or had a part in a unit, and when. The people of a let unit are its tenants.
CREATE VIEW property.unit_links WITH (security_invoker = true) AS
SELECT r.user_id, o.tenant_id, o.society_id, o.unit_id, true AS owns, false AS rents, o.valid_from, o.valid_until
FROM property.ownerships o JOIN resident.residents r ON r.id = o.resident_id AND r.user_id IS NOT NULL
WHERE o.verification_status = 'verified'
UNION ALL
SELECT r.user_id, c.tenant_id, c.society_id, c.unit_id, false, c.occupancy_type <> 'owner_occupied',
    GREATEST(h.valid_from, c.valid_from), LEAST(h.valid_until, c.valid_until)
FROM property.household_members h
JOIN property.occupancies c ON c.id = h.occupancy_id
JOIN resident.residents r ON r.id = h.resident_id AND r.user_id IS NOT NULL;

CREATE VIEW property.unit_people WITH (security_invoker = true) AS
SELECT l.user_id, l.tenant_id, l.society_id, l.unit_id, l.owns, l.rents
FROM property.unit_links l JOIN platform.societies s ON s.id = l.society_id
WHERE l.valid_from <= (now() AT TIME ZONE s.timezone)::date
    AND (l.valid_until IS NULL OR l.valid_until > (now() AT TIME ZONE s.timezone)::date);
GRANT SELECT ON property.unit_links, property.unit_people TO communityos_app;

ALTER TABLE organization.notices ADD COLUMN audience text NOT NULL DEFAULT 'everyone' CHECK (audience IN ('everyone', 'owners', 'tenants'));

-- The buildings and units that a notice is for. Without any it is for the whole society.
CREATE TABLE organization.notice_places (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    notice_id uuid NOT NULL,
    building_id uuid,
    unit_id uuid,
    UNIQUE NULLS NOT DISTINCT (notice_id, building_id, unit_id),
    CHECK (num_nonnulls(building_id, unit_id) = 1),
    FOREIGN KEY (tenant_id, society_id, notice_id) REFERENCES organization.notices (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, building_id) REFERENCES property.buildings (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id)
);
GRANT SELECT, INSERT, DELETE ON organization.notice_places TO communityos_app;
ALTER TABLE organization.notice_places ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON organization.notice_places USING ((SELECT platform.is_system_scope())
    OR tenant_id = (SELECT platform.current_tenant_id()));

-- Whom a notice is for is as final as its wording.
CREATE FUNCTION organization.keep_audience() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF TG_TABLE_NAME = 'notices' THEN
        IF OLD.status <> 'draft' AND NEW.audience <> OLD.audience THEN
            RAISE EXCEPTION 'the audience of a notice is final once it leaves draft' USING ERRCODE = 'restrict_violation';
        END IF;
    ELSIF EXISTS (SELECT 1 FROM organization.notices n WHERE n.id = COALESCE(NEW.notice_id, OLD.notice_id) AND n.status <> 'draft') THEN
        RAISE EXCEPTION 'the audience of a notice is final once it leaves draft' USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN COALESCE(NEW, OLD);
END
$$;
CREATE TRIGGER keep_audience BEFORE UPDATE ON organization.notices
    FOR EACH ROW EXECUTE FUNCTION organization.keep_audience();
CREATE TRIGGER keep_audience BEFORE INSERT OR UPDATE OR DELETE ON organization.notice_places
    FOR EACH ROW EXECUTE FUNCTION organization.keep_audience();

-- The people of units whom a notice addresses. Someone with two units is in it twice.
CREATE VIEW organization.notice_people WITH (security_invoker = true) AS
SELECT n.id AS notice_id, a.user_id
FROM organization.notices n
JOIN property.unit_people a ON a.society_id = n.society_id
WHERE CASE n.audience WHEN 'owners' THEN a.owns WHEN 'tenants' THEN a.rents ELSE true END
    AND (NOT EXISTS (SELECT 1 FROM organization.notice_places w WHERE w.notice_id = n.id)
        OR EXISTS (SELECT 1 FROM organization.notice_places w WHERE w.notice_id = n.id
            AND (w.unit_id = a.unit_id OR w.building_id = (SELECT u.building_id FROM property.units u WHERE u.id = a.unit_id))));
GRANT SELECT ON organization.notice_people TO communityos_app;

CREATE FUNCTION organization.notice_is_for_all(notice uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
    SELECT EXISTS (SELECT 1 FROM organization.notices n WHERE n.id = notice AND n.audience = 'everyone')
        AND NOT EXISTS (SELECT 1 FROM organization.notice_places w WHERE w.notice_id = notice)
$$;

ALTER TABLE documents.documents DROP CONSTRAINT documents_audience_check,
    ADD CONSTRAINT documents_audience_check CHECK (audience IN ('everyone', 'owners', 'committee', 'office', 'unit')),
    ADD COLUMN unit_id uuid,
    ADD FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    ADD CHECK ((audience = 'unit') = (unit_id IS NOT NULL));
CREATE INDEX documents_by_unit ON documents.documents (unit_id) WHERE unit_id IS NOT NULL;

-- Whoever has a part in the unit today and had one on the day when the document was made. What was written
-- about earlier people is not for those who came later.
CREATE VIEW documents.unit_readers WITH (security_invoker = true) AS
SELECT DISTINCT d.id AS document_id, a.user_id
FROM documents.documents d
JOIN platform.societies s ON s.id = d.society_id
JOIN property.unit_people a ON a.unit_id = d.unit_id
JOIN property.unit_links l ON l.unit_id = d.unit_id AND l.user_id = a.user_id
    AND l.valid_from <= (d.created_at AT TIME ZONE s.timezone)::date
    AND (l.valid_until IS NULL OR l.valid_until > (d.created_at AT TIME ZONE s.timezone)::date);
GRANT SELECT ON documents.unit_readers TO communityos_app;
