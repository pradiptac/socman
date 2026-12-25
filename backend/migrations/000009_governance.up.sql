CREATE SCHEMA organization;
GRANT USAGE ON SCHEMA organization TO communityos_app;

-- One request for one decision, whatever it is about. A module opens it together with its own record and
-- applies the outcome in the transaction that decides it. See ADR-0010.
CREATE TABLE organization.approval_requests (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    subject_type text NOT NULL,
    subject_id uuid NOT NULL,
    summary text NOT NULL,
    -- What someone needs to decide it.
    permission text NOT NULL REFERENCES iam.permissions(code),
    self_decision_allowed boolean NOT NULL DEFAULT false,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'withdrawn')),
    requested_by uuid NOT NULL REFERENCES identity.users(id),
    requested_at timestamptz NOT NULL DEFAULT now(),
    decided_by uuid REFERENCES identity.users(id),
    decided_at timestamptz,
    reason text,
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    CHECK ((status = 'pending') = (decided_at IS NULL)),
    CHECK (status NOT IN ('approved', 'rejected') OR decided_by IS NOT NULL),
    CHECK (status <> 'rejected' OR length(btrim(reason)) > 0),
    CHECK (self_decision_allowed OR status = 'withdrawn' OR decided_by IS DISTINCT FROM requested_by)
);
CREATE UNIQUE INDEX approval_requests_one_open ON organization.approval_requests (subject_type, subject_id)
    WHERE status = 'pending';
CREATE INDEX approval_requests_waiting ON organization.approval_requests (society_id, requested_at)
    WHERE status = 'pending';
CREATE INDEX approval_requests_by_subject ON organization.approval_requests (subject_type, subject_id);

CREATE TABLE organization.committees (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    purpose text,
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'dissolved')),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    UNIQUE (society_id, name),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);

-- One person's term in one position. A second term is a second row.
CREATE TABLE organization.committee_members (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    committee_id uuid NOT NULL,
    resident_id uuid NOT NULL,
    position text NOT NULL CHECK (position IN ('president', 'vice_president', 'secretary', 'joint_secretary',
        'treasurer', 'member')),
    valid_from date NOT NULL,
    valid_until date CHECK (valid_until >= valid_from),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, committee_id) REFERENCES organization.committees (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, resident_id) REFERENCES resident.residents (tenant_id, society_id, id),
    CONSTRAINT committee_members_no_overlap EXCLUDE USING gist (
        committee_id WITH =, resident_id WITH =, daterange(valid_from, valid_until) WITH &&),
    CONSTRAINT committee_one_holder EXCLUDE USING gist (
        committee_id WITH =, position WITH =, daterange(valid_from, valid_until) WITH &&
    ) WHERE (position IN ('president', 'secretary', 'treasurer'))
);
CREATE TRIGGER keep_history BEFORE UPDATE OR DELETE ON organization.committee_members
    FOR EACH ROW EXECUTE FUNCTION property.keep_history();

CREATE TABLE organization.meetings (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    committee_id uuid,
    kind text NOT NULL CHECK (kind IN ('committee', 'general', 'special_general')),
    title text NOT NULL CHECK (length(btrim(title)) > 0),
    starts_at timestamptz NOT NULL,
    venue text,
    status text NOT NULL DEFAULT 'scheduled' CHECK (status IN ('scheduled', 'held', 'cancelled')),
    cancel_reason text,
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    FOREIGN KEY (tenant_id, society_id, committee_id) REFERENCES organization.committees (tenant_id, society_id, id),
    CHECK ((kind = 'committee') = (committee_id IS NOT NULL)),
    CHECK ((status = 'cancelled') = (cancel_reason IS NOT NULL))
);
CREATE INDEX meetings_by_time ON organization.meetings (society_id, starts_at DESC);

CREATE TABLE organization.agenda_items (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    meeting_id uuid NOT NULL,
    position integer NOT NULL,
    title text NOT NULL CHECK (length(btrim(title)) > 0),
    UNIQUE (meeting_id, position),
    FOREIGN KEY (tenant_id, society_id, meeting_id) REFERENCES organization.meetings (tenant_id, society_id, id)
);

-- A correction is a further revision. Earlier ones stay readable.
CREATE TABLE organization.meeting_minutes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    meeting_id uuid NOT NULL,
    revision integer NOT NULL CHECK (revision > 0),
    body text NOT NULL CHECK (length(btrim(body)) > 0),
    recorded_by uuid NOT NULL REFERENCES identity.users(id),
    recorded_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (meeting_id, revision),
    FOREIGN KEY (tenant_id, society_id, meeting_id) REFERENCES organization.meetings (tenant_id, society_id, id)
);
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE ON organization.meeting_minutes
    FOR EACH ROW EXECUTE FUNCTION platform.reject_change();

CREATE TABLE organization.resolutions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    meeting_id uuid,
    -- Counts up within the society from its first approved resolution.
    number integer,
    title text NOT NULL CHECK (length(btrim(title)) > 0),
    body text NOT NULL CHECK (length(btrim(body)) > 0),
    status text NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft', 'in_review', 'approved', 'published', 'withdrawn')),
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    approved_at timestamptz,
    published_at timestamptz,
    UNIQUE (tenant_id, society_id, id),
    UNIQUE (society_id, number),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    FOREIGN KEY (tenant_id, society_id, meeting_id) REFERENCES organization.meetings (tenant_id, society_id, id),
    CHECK ((status IN ('approved', 'published')) = (number IS NOT NULL)),
    CHECK ((number IS NOT NULL) = (approved_at IS NOT NULL)),
    CHECK ((status = 'published') = (published_at IS NOT NULL))
);

CREATE TABLE organization.notices (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    category text NOT NULL CHECK (category IN ('general', 'maintenance', 'meeting', 'safety', 'event')),
    title text NOT NULL CHECK (length(btrim(title)) > 0),
    body text NOT NULL CHECK (length(btrim(body)) > 0),
    needs_acknowledgement boolean NOT NULL DEFAULT false,
    status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published', 'withdrawn')),
    -- The last day on which it is shown as current.
    expires_on date,
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    published_by uuid REFERENCES identity.users(id),
    published_at timestamptz,
    withdrawn_reason text,
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    CHECK ((published_at IS NULL) = (published_by IS NULL)),
    CHECK (status <> 'published' OR published_at IS NOT NULL),
    CHECK ((status = 'withdrawn') = (withdrawn_reason IS NOT NULL))
);
CREATE INDEX notices_by_time ON organization.notices (society_id, created_at DESC);

CREATE TABLE organization.notice_reads (
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    notice_id uuid NOT NULL,
    user_id uuid NOT NULL REFERENCES identity.users(id),
    read_at timestamptz NOT NULL DEFAULT now(),
    acknowledged_at timestamptz,
    PRIMARY KEY (notice_id, user_id),
    FOREIGN KEY (tenant_id, society_id, notice_id) REFERENCES organization.notices (tenant_id, society_id, id)
);

-- What people approved or were shown stays as it was. A mistake is withdrawn or superseded.
CREATE FUNCTION organization.keep_wording() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF OLD.status <> 'draft' AND (NEW.title, NEW.body) IS DISTINCT FROM (OLD.title, OLD.body) THEN
        RAISE EXCEPTION 'the wording of %.% is final once it leaves draft', TG_TABLE_SCHEMA, TG_TABLE_NAME
            USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END
$$;
CREATE TRIGGER keep_wording BEFORE UPDATE ON organization.resolutions
    FOR EACH ROW EXECUTE FUNCTION organization.keep_wording();
CREATE TRIGGER keep_wording BEFORE UPDATE ON organization.notices
    FOR EACH ROW EXECUTE FUNCTION organization.keep_wording();

GRANT SELECT, INSERT, UPDATE ON organization.approval_requests, organization.committees,
    organization.committee_members, organization.meetings, organization.resolutions, organization.notices,
    organization.notice_reads TO communityos_app;
GRANT SELECT, INSERT, DELETE ON organization.agenda_items TO communityos_app;
GRANT SELECT, INSERT ON organization.meeting_minutes TO communityos_app;

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['approval_requests', 'committees', 'committee_members', 'meetings', 'agenda_items',
        'meeting_minutes', 'resolutions', 'notices', 'notice_reads']
    LOOP
        EXECUTE format('ALTER TABLE organization.%s ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON organization.%s USING (platform.is_system_scope()
            OR tenant_id = platform.current_tenant_id())', t);
    END LOOP;
END
$$;

INSERT INTO iam.permissions (code, is_read, inherits_to_club, description) VALUES
    ('society.committee.participate', true, false, 'See drafts and closed committee meetings');
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, 'any' FROM iam.roles r, iam.permissions p
WHERE p.code = 'society.committee.participate'
    AND r.code IN ('society_admin', 'president', 'secretary', 'treasurer', 'committee_member', 'internal_auditor');
