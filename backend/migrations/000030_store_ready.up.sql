-- What the app stores ask for: people delete their account themselves, block each other, report what somebody wrote
-- and agree to the house rules. See ADR-0061 and ADR-0062.

-- Whom an account knew before their login was taken off a record. Without this, what they did here would vanish from
-- its lists together with their name.
CREATE TABLE iam.former_people (
    tenant_id uuid NOT NULL REFERENCES platform.tenants(id),
    user_id uuid NOT NULL REFERENCES identity.users(id),
    PRIMARY KEY (tenant_id, user_id)
);
GRANT SELECT, INSERT ON iam.former_people TO communityos_app;

CREATE FUNCTION iam.remember_person() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    INSERT INTO iam.former_people (tenant_id, user_id) VALUES (OLD.tenant_id, OLD.user_id) ON CONFLICT DO NOTHING;
    RETURN NEW;
END
$$;
CREATE TRIGGER remember_person AFTER UPDATE OF user_id ON resident.residents
    FOR EACH ROW WHEN (OLD.user_id IS NOT NULL AND OLD.user_id IS DISTINCT FROM NEW.user_id) EXECUTE FUNCTION iam.remember_person();
CREATE TRIGGER remember_person AFTER UPDATE OF user_id ON hr.employees
    FOR EACH ROW WHEN (OLD.user_id IS NOT NULL AND OLD.user_id IS DISTINCT FROM NEW.user_id) EXECUTE FUNCTION iam.remember_person();
CREATE TRIGGER remember_person AFTER UPDATE OF user_id ON procurement.vendor_contacts
    FOR EACH ROW WHEN (OLD.user_id IS NOT NULL AND OLD.user_id IS DISTINCT FROM NEW.user_id) EXECUTE FUNCTION iam.remember_person();

-- Those whose login was taken off before today, as far as the audit trail knows them.
INSERT INTO iam.former_people (tenant_id, user_id)
SELECT DISTINCT e.tenant_id, u.id FROM audit.audit_events e JOIN identity.users u ON u.id::text = e.metadata ->> 'user_id'
WHERE e.action = 'resident.detach_login' AND e.tenant_id IS NOT NULL
ON CONFLICT DO NOTHING;

CREATE POLICY tenant_former ON identity.users FOR SELECT USING (EXISTS (
    SELECT 1 FROM iam.former_people f WHERE f.user_id = users.id AND f.tenant_id = platform.current_tenant_id()));

-- A deleted account keeps nothing by which someone can sign in or be written to.
GRANT DELETE ON identity.credentials, communications.message_preferences TO communityos_app;
ALTER TABLE identity.users ADD COLUMN deleted_at timestamptz,
    ADD CONSTRAINT users_deleted CHECK (status <> 'deleted' OR deleted_at IS NOT NULL AND num_nonnulls(primary_email, primary_phone) = 0);

-- Who does not want to see or hear from whom. The other one is not told.
CREATE TABLE community.blocks (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    user_id uuid NOT NULL REFERENCES identity.users(id),
    blocked_id uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (society_id, user_id, blocked_id),
    CHECK (user_id <> blocked_id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);
CREATE INDEX blocks_by_blocked ON community.blocks (society_id, blocked_id);

-- Which version of the house rules someone agreed to.
CREATE TABLE community.rule_acceptances (
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    user_id uuid NOT NULL REFERENCES identity.users(id),
    version smallint NOT NULL CHECK (version > 0),
    accepted_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (society_id, user_id, version),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);

ALTER TABLE community.settings ADD COLUMN own_words text[] NOT NULL DEFAULT '{}' CHECK (cardinality(own_words) <= 200);

-- Written by the resident who looks after a group, and not by the office. Such a notice can be blocked and reported.
ALTER TABLE organization.notices ADD COLUMN by_lead boolean NOT NULL DEFAULT false CHECK (NOT by_lead OR group_id IS NOT NULL);
UPDATE organization.notices n SET by_lead = true WHERE n.group_id IS NOT NULL
    AND EXISTS (SELECT 1 FROM organization.group_leads l WHERE l.group_id = n.group_id AND l.user_id = n.created_by);

-- Somebody reports a conversation that they take part in, or a notice of a group. Adverts have their own reports.
CREATE TABLE community.reports (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    talk_id uuid,
    notice_id uuid,
    user_id uuid NOT NULL REFERENCES identity.users(id),
    reason text NOT NULL CHECK (reason IN ('forbidden', 'cheating', 'rude', 'wrong', 'other')),
    words text,
    created_at timestamptz NOT NULL DEFAULT now(),
    decided_at timestamptz,
    decided_by uuid REFERENCES identity.users(id),
    removed boolean,
    CHECK (num_nonnulls(talk_id, notice_id) = 1),
    CHECK (num_nonnulls(decided_at, decided_by, removed) IN (0, 3)),
    FOREIGN KEY (tenant_id, society_id, talk_id) REFERENCES community.advert_talks (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, notice_id) REFERENCES organization.notices (tenant_id, society_id, id)
);
CREATE UNIQUE INDEX reports_one_waiting ON community.reports (user_id, talk_id, notice_id) NULLS NOT DISTINCT WHERE decided_at IS NULL;
CREATE INDEX reports_by_time ON community.reports (society_id, created_at DESC, id DESC);

GRANT SELECT, INSERT, DELETE ON community.blocks TO communityos_app;
GRANT SELECT, INSERT ON community.rule_acceptances TO communityos_app;
GRANT SELECT, INSERT, UPDATE ON community.reports TO communityos_app;

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['iam.former_people', 'community.blocks', 'community.rule_acceptances', 'community.reports']
    LOOP
        EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %s USING ((SELECT platform.is_system_scope())
            OR tenant_id = (SELECT platform.current_tenant_id()))', t);
    END LOOP;
END
$$;
