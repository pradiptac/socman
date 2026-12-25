CREATE SCHEMA resident;
CREATE SCHEMA property;
CREATE SCHEMA documents;
GRANT USAGE ON SCHEMA resident, property, documents TO communityos_app;

-- Orders A-2 before A-10.
CREATE COLLATION property.natural_order (provider = icu, locale = 'en-u-kn-true');

-- A person or organisation that a society deals with: an owner, an occupant, a committee member. Many
-- have no login, such as companies, children and absent owners. See ADR-0008.
CREATE TABLE resident.residents (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('person', 'organisation')),
    display_name text NOT NULL CHECK (length(btrim(display_name)) > 0),
    email text,
    phone text,
    -- The login of this person, if they have one.
    user_id uuid REFERENCES identity.users(id),
    version integer NOT NULL DEFAULT 1,
    created_by uuid REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    CHECK (user_id IS NULL OR kind = 'person')
);
CREATE UNIQUE INDEX residents_one_per_login ON resident.residents (society_id, user_id) WHERE user_id IS NOT NULL;
CREATE INDEX residents_by_login ON resident.residents (user_id, tenant_id) WHERE user_id IS NOT NULL;
CREATE INDEX residents_by_name ON resident.residents (society_id, display_name, id);

-- Uploaded files. The bytes are in object storage under storage_key. See ADR-0009.
CREATE TABLE documents.files (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    storage_key text NOT NULL UNIQUE,
    file_name text NOT NULL CHECK (length(file_name) BETWEEN 1 AND 200),
    content_type text NOT NULL,
    size_bytes bigint NOT NULL CHECK (size_bytes > 0),
    sha256 bytea NOT NULL CHECK (length(sha256) = 32),
    uploaded_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);

CREATE TABLE property.buildings (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    code text COLLATE property.natural_order NOT NULL CHECK (length(btrim(code)) > 0),
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    UNIQUE (society_id, code),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);

CREATE TABLE property.floors (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    building_id uuid NOT NULL,
    -- 0 is the ground floor and negative numbers are basements.
    floor_number integer NOT NULL CHECK (floor_number BETWEEN -10 AND 200),
    name text CHECK (length(btrim(name)) > 0),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, building_id, id),
    UNIQUE (building_id, floor_number),
    FOREIGN KEY (tenant_id, society_id, building_id) REFERENCES property.buildings (tenant_id, society_id, id)
);

CREATE TABLE property.units (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    building_id uuid NOT NULL,
    floor_id uuid,
    code text COLLATE property.natural_order NOT NULL CHECK (length(btrim(code)) > 0),
    unit_type text NOT NULL CHECK (unit_type IN ('apartment', 'house', 'shop', 'office', 'other')),
    area_sq_m numeric(12, 2) CHECK (area_sq_m > 0),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'retired')),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    UNIQUE (society_id, code),
    FOREIGN KEY (tenant_id, society_id, building_id) REFERENCES property.buildings (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, building_id, floor_id)
        REFERENCES property.floors (tenant_id, society_id, building_id, id)
);
CREATE INDEX units_by_building ON property.units (building_id);

-- Periods run from valid_from up to, but not including, valid_until. A flat sold on 1 June has one row
-- that ends on 1 June and one that starts on it, with no gap and no overlap.
CREATE TABLE property.ownerships (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    resident_id uuid NOT NULL,
    -- Hundredths of a percent, so 10000 is the whole unit. Null when the shares are not known.
    share_basis_points integer CHECK (share_basis_points BETWEEN 1 AND 10000),
    valid_from date NOT NULL,
    valid_until date CHECK (valid_until >= valid_from),
    verification_status text NOT NULL DEFAULT 'pending'
        CHECK (verification_status IN ('pending', 'verified', 'rejected')),
    proof_file_id uuid,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, resident_id) REFERENCES resident.residents (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, proof_file_id) REFERENCES documents.files (tenant_id, society_id, id),
    CONSTRAINT ownerships_no_overlap EXCLUDE USING gist (
        unit_id WITH =, resident_id WITH =, daterange(valid_from, valid_until) WITH &&
    ) WHERE (verification_status <> 'rejected')
);
CREATE INDEX ownerships_by_unit ON property.ownerships (unit_id);
CREATE INDEX ownerships_by_resident ON property.ownerships (resident_id);

-- One household or business using a unit for a period. A unit without a current row is vacant.
CREATE TABLE property.occupancies (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    occupancy_type text NOT NULL CHECK (occupancy_type IN ('owner_occupied', 'rented', 'commercial')),
    valid_from date NOT NULL,
    valid_until date CHECK (valid_until >= valid_from),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    CONSTRAINT occupancies_no_overlap EXCLUDE USING gist (
        unit_id WITH =, daterange(valid_from, valid_until) WITH &&)
);

CREATE TABLE property.household_members (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    occupancy_id uuid NOT NULL,
    resident_id uuid NOT NULL,
    relationship text NOT NULL CHECK (relationship IN
        ('primary', 'spouse', 'child', 'parent', 'relative', 'flatmate', 'employee', 'other')),
    valid_from date NOT NULL,
    valid_until date CHECK (valid_until >= valid_from),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, occupancy_id) REFERENCES property.occupancies (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, resident_id) REFERENCES resident.residents (tenant_id, society_id, id),
    CONSTRAINT household_members_no_overlap EXCLUDE USING gist (
        occupancy_id WITH =, resident_id WITH =, daterange(valid_from, valid_until) WITH &&),
    CONSTRAINT household_one_primary EXCLUDE USING gist (
        occupancy_id WITH =, daterange(valid_from, valid_until) WITH &&) WHERE (relationship = 'primary')
);
CREATE INDEX household_members_by_resident ON property.household_members (resident_id);

-- The past is never rewritten. Of a dated row, only its end, its verification and its proof can change,
-- and rows are never deleted.
CREATE FUNCTION property.keep_history() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    may_change text[] := ARRAY['valid_until', 'verification_status', 'proof_file_id'];
BEGIN
    IF TG_OP = 'DELETE' OR to_jsonb(OLD) - may_change IS DISTINCT FROM to_jsonb(NEW) - may_change THEN
        RAISE EXCEPTION '%.% keeps its history', TG_TABLE_SCHEMA, TG_TABLE_NAME
            USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END
$$;
CREATE TRIGGER keep_history BEFORE UPDATE OR DELETE ON property.ownerships
    FOR EACH ROW EXECUTE FUNCTION property.keep_history();
CREATE TRIGGER keep_history BEFORE UPDATE OR DELETE ON property.occupancies
    FOR EACH ROW EXECUTE FUNCTION property.keep_history();
CREATE TRIGGER keep_history BEFORE UPDATE OR DELETE ON property.household_members
    FOR EACH ROW EXECUTE FUNCTION property.keep_history();

-- Every unit that a login may see today, as a verified owner or as part of the household. Access follows
-- the dates by itself: nobody has to withdraw it. "Today" is the date in the society.
CREATE VIEW property.current_access WITH (security_invoker = true) AS
WITH today AS (
    SELECT id AS society_id, (now() AT TIME ZONE timezone)::date AS day FROM platform.societies
)
SELECT r.user_id, o.tenant_id, o.society_id, o.unit_id, 'owner'::text AS relation
FROM property.ownerships o
JOIN resident.residents r ON r.id = o.resident_id AND r.user_id IS NOT NULL
JOIN today t ON t.society_id = o.society_id
WHERE o.verification_status = 'verified' AND o.valid_from <= t.day AND (o.valid_until IS NULL OR o.valid_until > t.day)
UNION
SELECT r.user_id, oc.tenant_id, oc.society_id, oc.unit_id, 'occupant'
FROM property.household_members h
JOIN property.occupancies oc ON oc.id = h.occupancy_id
JOIN resident.residents r ON r.id = h.resident_id AND r.user_id IS NOT NULL
JOIN today t ON t.society_id = oc.society_id
WHERE h.valid_from <= t.day AND (h.valid_until IS NULL OR h.valid_until > t.day)
    AND oc.valid_from <= t.day AND (oc.valid_until IS NULL OR oc.valid_until > t.day);

GRANT SELECT, INSERT, UPDATE ON resident.residents, property.buildings, property.floors, property.units,
    property.ownerships, property.occupancies, property.household_members TO communityos_app;
GRANT SELECT, INSERT ON documents.files TO communityos_app;
GRANT SELECT ON property.current_access TO communityos_app;

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['resident.residents', 'documents.files', 'property.buildings', 'property.floors',
        'property.units', 'property.ownerships', 'property.occupancies', 'property.household_members']
    LOOP
        EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %s USING (platform.is_system_scope()
            OR tenant_id = platform.current_tenant_id())', t);
    END LOOP;
END
$$;

-- A tenant also sees the logins of its residents, who hold no membership.
CREATE POLICY tenant_residents ON identity.users FOR SELECT USING (EXISTS (
    SELECT 1 FROM resident.residents r
    WHERE r.user_id = users.id AND r.tenant_id = platform.current_tenant_id()));

-- A current resident may enter the society without a membership.
CREATE VIEW iam.current_memberships WITH (security_invoker = true) AS
SELECT m.user_id, m.tenant_id, m.society_id
FROM iam.memberships m
JOIN platform.tenants t ON t.id = m.tenant_id AND t.status <> 'closed'
WHERE m.status = 'active' AND m.valid_from <= now() AND (m.valid_until IS NULL OR m.valid_until > now());
GRANT SELECT ON iam.current_memberships TO communityos_app;

CREATE OR REPLACE VIEW iam.user_contexts WITH (security_invoker = true) AS
WITH current_assignments AS (
    SELECT a.user_id, a.scope_type, a.tenant_id
    FROM iam.role_assignments a
    WHERE a.status = 'active' AND a.valid_from <= now()
        AND (a.valid_until IS NULL OR a.valid_until > now())
)
SELECT DISTINCT a.user_id, 'platform'::text AS kind, NULL::uuid AS tenant_id, NULL::uuid AS society_id
FROM current_assignments a WHERE a.scope_type = 'platform'
UNION
SELECT m.user_id, 'tenant', m.tenant_id, NULL
FROM iam.current_memberships m WHERE m.society_id IS NULL
UNION
SELECT m.user_id, 'society', m.tenant_id, m.society_id
FROM iam.current_memberships m
JOIN platform.societies s ON s.id = m.society_id AND s.status <> 'archived'
UNION
-- Someone with a role across the whole tenant may enter each of its societies.
SELECT m.user_id, 'society', m.tenant_id, s.id
FROM iam.current_memberships m
JOIN platform.societies s ON s.tenant_id = m.tenant_id AND s.status <> 'archived'
WHERE m.society_id IS NULL AND EXISTS (
    SELECT 1 FROM current_assignments a
    WHERE a.user_id = m.user_id AND a.scope_type = 'tenant' AND a.tenant_id = m.tenant_id)
UNION
SELECT c.user_id, 'society', c.tenant_id, c.society_id
FROM property.current_access c
JOIN platform.tenants t ON t.id = c.tenant_id AND t.status <> 'closed'
JOIN platform.societies s ON s.id = c.society_id AND s.status <> 'archived';

-- People become residents by owning or living in a unit, no longer by being given a role.
UPDATE iam.roles SET assignable_scopes = '{unit}', description = 'Owns or lives in a unit now' WHERE code = 'resident';
