CREATE OR REPLACE VIEW finance.invoice_readers WITH (security_invoker = true) AS
SELECT i.id AS invoice_id, o.user_id FROM finance.invoices i
JOIN property.unit_owners o ON o.unit_id = i.unit_id
WHERE o.user_id IS NOT NULL AND i.status <> 'draft'
    AND (i.issue_on >= o.since OR i.status = 'published' AND i.paid_minor < i.total_minor);
CREATE OR REPLACE VIEW finance.payment_readers WITH (security_invoker = true) AS
SELECT p.id AS payment_id, o.user_id FROM finance.payments p
JOIN property.unit_owners o ON o.unit_id = p.unit_id
WHERE o.user_id IS NOT NULL AND p.received_on >= o.since;
ALTER POLICY tenant_isolation ON platform.tenants USING (platform.is_system_scope() OR id = platform.current_tenant_id());
DROP FUNCTION property.homes_of, property.household_since, iam.may_enter;
CREATE OR REPLACE FUNCTION communications.still_matters(kind text, id uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
    SELECT CASE kind
        WHEN 'notice' THEN EXISTS (SELECT 1 FROM organization.notices n WHERE n.id = $2 AND n.status = 'published')
        WHEN 'approval' THEN EXISTS (SELECT 1 FROM organization.approval_requests a WHERE a.id = $2 AND a.status = 'pending')
        WHEN 'waiting_visit' THEN EXISTS (SELECT 1 FROM security.visits v WHERE v.id = $2 AND v.status = 'waiting'
            AND v.created_at > now() - interval '2 hours')
        ELSE true END
$$;

CREATE OR REPLACE FUNCTION communications.reaches(channel text, person uuid, society uuid, about text, always boolean, urgent boolean) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
    SELECT CASE channel
        WHEN 'email' THEN communications.wants_email(person, society, about, always)
        WHEN 'push' THEN (urgent OR NOT COALESCE((SELECT p.push_urgent_only FROM communications.message_preferences p
                WHERE p.user_id = person AND p.society_id = society), false))
            AND EXISTS (SELECT 1 FROM communications.push_devices d JOIN identity.sessions s ON s.id = d.session_id
                WHERE d.user_id = person AND s.revoked_at IS NULL AND s.expires_at > now())
        ELSE urgent
            AND EXISTS (SELECT 1 FROM communications.phones h
                WHERE h.user_id = person AND h.society_id = society AND h.channel = reaches.channel AND h.agreed_at IS NOT NULL)
            AND EXISTS (SELECT 1 FROM communications.channel_settings c
                WHERE c.society_id = society AND CASE reaches.channel WHEN 'sms' THEN c.sms ELSE c.whatsapp END) END
$$;

DROP INDEX audit.audit_events_of_society, finance.invoices_by_time, finance.payments_by_time, security.visits_by_entry;
DO $$
DECLARE
    t regclass;
BEGIN
    FOR t IN SELECT polrelid FROM pg_policy WHERE polname = 'tenant_isolation' AND pg_get_expr(polqual, polrelid) LIKE '%SELECT platform.is_system_scope()%tenant_id = %'
    LOOP
        EXECUTE format('ALTER POLICY tenant_isolation ON %s USING (platform.is_system_scope() OR tenant_id = platform.current_tenant_id())', t);
    END LOOP;
END
$$;
DROP INDEX property.household_members_by_occupancy;
ALTER TABLE property.household_members DROP CONSTRAINT household_members_no_overlap,
    ADD CONSTRAINT household_members_no_overlap EXCLUDE USING gist (
        occupancy_id WITH =, resident_id WITH =, daterange(valid_from, valid_until) WITH &&);
ALTER TABLE property.ownerships DROP CONSTRAINT ownerships_no_overlap,
    ADD CONSTRAINT ownerships_no_overlap EXCLUDE USING gist (
        unit_id WITH =, resident_id WITH =, daterange(valid_from, valid_until) WITH &&
    ) WHERE (verification_status <> 'rejected');

CREATE OR REPLACE VIEW property.current_links WITH (security_invoker = true) AS
WITH today AS (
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
WITH today AS (
    SELECT id AS society_id, (now() AT TIME ZONE timezone)::date AS day FROM platform.societies
), occupied AS (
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
    GREATEST(max(o.valid_from) OVER (PARTITION BY o.unit_id),
        (SELECT max(oc.valid_until) FROM property.occupancies oc WHERE oc.unit_id = o.unit_id AND oc.valid_until <= t.day))
FROM property.ownerships o
JOIN resident.residents r ON r.id = o.resident_id
JOIN today t ON t.society_id = o.society_id
WHERE o.verification_status = 'verified' AND o.valid_from <= t.day AND (o.valid_until IS NULL OR o.valid_until > t.day)
    AND NOT EXISTS (SELECT 1 FROM occupied oc WHERE oc.unit_id = o.unit_id);

CREATE OR REPLACE VIEW iam.user_contexts WITH (security_invoker = true) AS
WITH current_assignments AS (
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
