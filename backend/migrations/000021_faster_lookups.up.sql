-- The same views as before, for many societies in one database. Without NOT MATERIALIZED, PostgreSQL works out
-- a part that is used twice for every society before it looks for the one person or unit that was asked for.
-- A window function has the same effect. See docs/operations/load-test.md.
CREATE OR REPLACE VIEW property.current_links WITH (security_invoker = true) AS
WITH today AS NOT MATERIALIZED (
    SELECT id AS society_id, (now() AT TIME ZONE timezone)::date AS day FROM platform.societies
)
SELECT r.user_id, o.tenant_id, o.society_id, o.unit_id, 'owner'::text AS relation, o.resident_id
FROM property.ownerships o
JOIN resident.residents r ON r.id = o.resident_id
JOIN today t ON t.society_id = o.society_id
WHERE o.verification_status = 'verified' AND o.valid_from <= t.day AND (o.valid_until IS NULL OR o.valid_until > t.day)
UNION
SELECT r.user_id, oc.tenant_id, oc.society_id, oc.unit_id, 'occupant', h.resident_id
FROM property.household_members h
JOIN property.occupancies oc ON oc.id = h.occupancy_id
JOIN resident.residents r ON r.id = h.resident_id
JOIN today t ON t.society_id = oc.society_id
WHERE h.valid_from <= t.day AND (h.valid_until IS NULL OR h.valid_until > t.day)
    AND oc.valid_from <= t.day AND (oc.valid_until IS NULL OR oc.valid_until > t.day);

CREATE OR REPLACE VIEW property.unit_hosts WITH (security_invoker = true) AS
WITH today AS NOT MATERIALIZED (
    SELECT id AS society_id, (now() AT TIME ZONE timezone)::date AS day FROM platform.societies
), occupied AS NOT MATERIALIZED (
    SELECT oc.* FROM property.occupancies oc JOIN today t ON t.society_id = oc.society_id
    WHERE oc.valid_from <= t.day AND (oc.valid_until IS NULL OR oc.valid_until > t.day)
)
SELECT oc.tenant_id, oc.society_id, oc.unit_id, h.resident_id, r.user_id, r.display_name, oc.valid_from AS since
FROM occupied oc
JOIN property.household_members h ON h.occupancy_id = oc.id
JOIN resident.residents r ON r.id = h.resident_id
JOIN today t ON t.society_id = oc.society_id
WHERE h.valid_from <= t.day AND (h.valid_until IS NULL OR h.valid_until > t.day)
UNION ALL
SELECT o.tenant_id, o.society_id, o.unit_id, o.resident_id, r.user_id, r.display_name,
    GREATEST((SELECT max(p.valid_from) FROM property.ownerships p WHERE p.unit_id = o.unit_id AND p.verification_status = 'verified'
            AND p.valid_from <= t.day AND (p.valid_until IS NULL OR p.valid_until > t.day)),
        (SELECT max(oc.valid_until) FROM property.occupancies oc WHERE oc.unit_id = o.unit_id AND oc.valid_until <= t.day))
FROM property.ownerships o
JOIN resident.residents r ON r.id = o.resident_id
JOIN today t ON t.society_id = o.society_id
WHERE o.verification_status = 'verified' AND o.valid_from <= t.day AND (o.valid_until IS NULL OR o.valid_until > t.day)
    AND NOT EXISTS (SELECT 1 FROM occupied oc WHERE oc.unit_id = o.unit_id);

CREATE OR REPLACE VIEW iam.user_contexts WITH (security_invoker = true) AS
WITH current_assignments AS NOT MATERIALIZED (
    SELECT a.user_id, a.scope_type, a.tenant_id
    FROM iam.role_assignments a
    WHERE a.status = 'active' AND a.valid_from <= now()
        AND (a.valid_until IS NULL OR a.valid_until > now())
), linked AS (
    SELECT user_id, tenant_id, society_id FROM property.current_access
    UNION
    SELECT user_id, tenant_id, society_id FROM procurement.current_contacts
    UNION
    SELECT user_id, tenant_id, society_id FROM hr.current_staff
    UNION
    SELECT user_id, tenant_id, society_id FROM platform.current_support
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
-- Residents, vendors and staff get in through their records, and our support staff while they are let in.
SELECT c.user_id, 'society', c.tenant_id, c.society_id
FROM linked c
JOIN platform.tenants t ON t.id = c.tenant_id AND t.status <> 'closed'
JOIN platform.societies s ON s.id = c.society_id AND s.status <> 'archived';

-- These rules used to be on two columns each. PostgreSQL then also used their index to find the units of one
-- person, for which it has to read all of it. Now only the ordinary indexes can be used for that.
ALTER TABLE property.ownerships DROP CONSTRAINT ownerships_no_overlap,
    ADD CONSTRAINT ownerships_no_overlap EXCLUDE USING gist (
        (unit_id::text || resident_id::text) WITH =, daterange(valid_from, valid_until) WITH &&
    ) WHERE (verification_status <> 'rejected');
ALTER TABLE property.household_members DROP CONSTRAINT household_members_no_overlap,
    ADD CONSTRAINT household_members_no_overlap EXCLUDE USING gist (
        (occupancy_id::text || resident_id::text) WITH =, daterange(valid_from, valid_until) WITH &&);
CREATE INDEX household_members_by_occupancy ON property.household_members (occupancy_id);

-- Whose rows may be seen is the same for a whole query. Inside a SELECT of its own it is worked out once, and
-- not for each row. PostgreSQL then also guesses better how many rows there will be.
DO $$
DECLARE
    t regclass;
BEGIN
    FOR t IN SELECT polrelid FROM pg_policy
        WHERE pg_get_expr(polqual, polrelid) = '(platform.is_system_scope() OR (tenant_id = platform.current_tenant_id()))' AND polwithcheck IS NULL
    LOOP
        EXECUTE format('ALTER POLICY tenant_isolation ON %s USING ((SELECT platform.is_system_scope()) OR tenant_id = (SELECT platform.current_tenant_id()))', t);
    END LOOP;
END
$$;
ALTER POLICY tenant_isolation ON platform.tenants USING ((SELECT platform.is_system_scope()) OR id = (SELECT platform.current_tenant_id()));

-- Lists that start with the newest, and visitors day by day.
CREATE INDEX invoices_by_time ON finance.invoices (book_id, created_at DESC, id DESC);
CREATE INDEX payments_by_time ON finance.payments (book_id, created_at DESC, id DESC);
CREATE INDEX audit_events_of_society ON audit.audit_events (society_id, occurred_at DESC, id DESC) WHERE society_id IS NOT NULL;
CREATE INDEX visits_by_entry ON security.visits (society_id, entered_at);

-- PostgreSQL makes a new plan each time for a query that a list asks with several choices, and with these views
-- in it that takes longer than the list itself. A function in PL/pgSQL keeps its plan. Each of them sees only
-- what row security shows to the caller, like the views.
CREATE FUNCTION property.homes_of(person uuid) RETURNS TABLE (unit_id uuid, since date)
    LANGUAGE plpgsql STABLE ROWS 2 SET plan_cache_mode = force_generic_plan AS $$
BEGIN
    RETURN QUERY SELECT h.unit_id, h.since FROM property.unit_hosts h WHERE h.user_id = person;
END
$$;
COMMENT ON FUNCTION property.homes_of IS 'The units in whose household this login is today, and since when that household is there.';

CREATE FUNCTION property.household_since(unit uuid) RETURNS date
    LANGUAGE plpgsql STABLE SET plan_cache_mode = force_generic_plan AS $$
BEGIN
    RETURN (SELECT h.since FROM property.unit_hosts h WHERE h.unit_id = unit LIMIT 1);
END
$$;
COMMENT ON FUNCTION property.household_since IS 'Since when the household of today is in a unit. Null if there is nobody.';

CREATE FUNCTION iam.may_enter(person uuid, society uuid) RETURNS boolean
    LANGUAGE plpgsql STABLE SET plan_cache_mode = force_generic_plan AS $$
BEGIN
    RETURN EXISTS (SELECT 1 FROM iam.user_contexts c WHERE c.user_id = person AND c.society_id = society);
END
$$;

CREATE OR REPLACE FUNCTION communications.still_matters(kind text, id uuid) RETURNS boolean
    LANGUAGE plpgsql STABLE SET plan_cache_mode = force_generic_plan
    AS $$
#variable_conflict use_column
BEGIN
    RETURN CASE kind
        WHEN 'notice' THEN EXISTS (SELECT 1 FROM organization.notices n WHERE n.id = $2 AND n.status = 'published')
        WHEN 'approval' THEN EXISTS (SELECT 1 FROM organization.approval_requests a WHERE a.id = $2 AND a.status = 'pending')
        WHEN 'waiting_visit' THEN EXISTS (SELECT 1 FROM security.visits v WHERE v.id = $2 AND v.status = 'waiting'
            AND v.created_at > now() - interval '2 hours')
        ELSE true END;
END
$$;

CREATE OR REPLACE FUNCTION communications.reaches(channel text, person uuid, society uuid, about text, always boolean, urgent boolean) RETURNS boolean
    LANGUAGE plpgsql STABLE SET plan_cache_mode = force_generic_plan
    AS $$
#variable_conflict use_column
BEGIN
    RETURN CASE channel
        WHEN 'email' THEN communications.wants_email(person, society, about, always)
        WHEN 'push' THEN (urgent OR NOT COALESCE((SELECT p.push_urgent_only FROM communications.message_preferences p
                WHERE p.user_id = person AND p.society_id = society), false))
            AND EXISTS (SELECT 1 FROM communications.push_devices d JOIN identity.sessions s ON s.id = d.session_id
                WHERE d.user_id = person AND s.revoked_at IS NULL AND s.expires_at > now())
        ELSE urgent
            AND EXISTS (SELECT 1 FROM communications.phones h
                WHERE h.user_id = person AND h.society_id = society AND h.channel = reaches.channel AND h.agreed_at IS NOT NULL)
            AND EXISTS (SELECT 1 FROM communications.channel_settings c
                WHERE c.society_id = society AND CASE reaches.channel WHEN 'sms' THEN c.sms ELSE c.whatsapp END) END;
END
$$;

-- Who may read a bill or a payment, starting from the unit of that one bill and not from all owners.
-- OFFSET 0 keeps PostgreSQL from turning it into a join again.
CREATE OR REPLACE VIEW finance.invoice_readers WITH (security_invoker = true) AS
SELECT i.id AS invoice_id, o.user_id FROM finance.invoices i
CROSS JOIN LATERAL (SELECT x.user_id, x.since FROM property.unit_owners x WHERE x.unit_id = i.unit_id OFFSET 0) o
WHERE o.user_id IS NOT NULL AND i.status <> 'draft'
    AND (i.issue_on >= o.since OR i.status = 'published' AND i.paid_minor < i.total_minor);
CREATE OR REPLACE VIEW finance.payment_readers WITH (security_invoker = true) AS
SELECT p.id AS payment_id, o.user_id FROM finance.payments p
CROSS JOIN LATERAL (SELECT x.user_id, x.since FROM property.unit_owners x WHERE x.unit_id = p.unit_id OFFSET 0) o
WHERE o.user_id IS NOT NULL AND p.received_on >= o.since;
