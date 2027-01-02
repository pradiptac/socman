-- The year of a society: letters of the office, papers and attendance of a general meeting, and handing over an office.
-- See ADR-0084 to ADR-0087.

-- Wording of a letter. The office writes and confirms it; what the law asks for, the application does not know.
CREATE TABLE organization.letter_templates (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    -- A letter about dues is not issued while something is unpaid. The others are only words.
    kind text NOT NULL CHECK (kind IN ('no_dues', 'residence', 'permission', 'other')),
    title text NOT NULL CHECK (length(btrim(title)) BETWEEN 1 AND 120),
    body text NOT NULL CHECK (length(btrim(body)) > 0),
    -- Whether residents can ask for it in the application.
    may_ask boolean NOT NULL DEFAULT true,
    -- A draft becomes active once somebody confirmed its words, and a change makes it a draft again.
    status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'active', 'retired')),
    confirmed_by uuid REFERENCES identity.users(id),
    confirmed_at timestamptz,
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    CHECK (num_nonnulls(confirmed_by, confirmed_at) IN (0, 2)),
    CHECK (status <> 'active' OR confirmed_at IS NOT NULL)
);
CREATE UNIQUE INDEX letter_templates_title ON organization.letter_templates (society_id, lower(title)) WHERE status <> 'retired';

CREATE TABLE organization.letters (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    template_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    kind text NOT NULL,
    title text NOT NULL,
    -- The person whom it is about, and what they want it for.
    name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 120),
    details text,
    status text NOT NULL DEFAULT 'asked' CHECK (status IN ('asked', 'issued', 'declined', 'withdrawn', 'cancelled')),
    requested_by uuid NOT NULL REFERENCES identity.users(id),
    requested_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    decided_by uuid REFERENCES identity.users(id),
    decided_at timestamptz,
    cancelled_by uuid REFERENCES identity.users(id),
    cancelled_at timestamptz,
    -- Why it was declined or cancelled. Whoever asked reads it.
    reason text,
    -- What was issued. It does not change any more.
    number integer CHECK (number > 0),
    body text,
    issued_on date,
    valid_until date CHECK (valid_until >= issued_on),
    -- Anybody who has the paper can ask with this whether it is genuine. It is printed on it, so it is no secret of ours.
    check_code text UNIQUE,
    UNIQUE (tenant_id, society_id, id),
    UNIQUE (society_id, number),
    FOREIGN KEY (tenant_id, society_id, template_id) REFERENCES organization.letter_templates (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    CHECK ((status IN ('issued', 'cancelled')) = (number IS NOT NULL)),
    CHECK (num_nonnulls(number, body, issued_on, check_code) IN (0, 4)),
    CHECK ((status IN ('asked', 'withdrawn')) = (decided_by IS NULL)),
    CHECK (num_nonnulls(decided_by, decided_at) IN (0, 2)),
    CHECK (num_nonnulls(cancelled_by, cancelled_at) = CASE status WHEN 'cancelled' THEN 2 ELSE 0 END),
    CHECK ((status IN ('declined', 'cancelled')) = (reason IS NOT NULL))
);
CREATE INDEX letters_by_society ON organization.letters (society_id, requested_at DESC, id DESC);
CREATE INDEX letters_by_person ON organization.letters (requested_by, requested_at DESC);
CREATE INDEX letters_by_template ON organization.letters (template_id);
CREATE INDEX letters_by_unit ON organization.letters (unit_id);
CREATE UNIQUE INDEX letters_one_wish ON organization.letters (template_id, unit_id, requested_by) WHERE status = 'asked';

-- What owners get before a general meeting: the accounts and resolutions as they stood when somebody put them together.
CREATE TABLE organization.meeting_papers (
    meeting_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    content jsonb NOT NULL,
    prepared_by uuid NOT NULL REFERENCES identity.users(id),
    prepared_at timestamptz NOT NULL DEFAULT now(),
    shared_by uuid REFERENCES identity.users(id),
    shared_at timestamptz,
    FOREIGN KEY (tenant_id, society_id, meeting_id) REFERENCES organization.meetings (tenant_id, society_id, id),
    CHECK (num_nonnulls(shared_by, shared_at) IN (0, 2))
);

-- Who came to a general meeting, by home.
CREATE TABLE organization.meeting_attendance (
    meeting_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 120),
    came_as text NOT NULL CHECK (came_as IN ('owner', 'representative')),
    noted_by uuid NOT NULL REFERENCES identity.users(id),
    noted_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (meeting_id, unit_id),
    FOREIGN KEY (tenant_id, society_id, meeting_id) REFERENCES organization.meetings (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id)
);
CREATE INDEX meeting_attendance_by_unit ON organization.meeting_attendance (unit_id);

-- Somebody passes their office on to somebody else. It changes no rights: those are given and ended on their own.
CREATE TABLE organization.handovers (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    office text NOT NULL CHECK (length(btrim(office)) BETWEEN 1 AND 80),
    from_user uuid NOT NULL REFERENCES identity.users(id),
    to_user uuid NOT NULL REFERENCES identity.users(id),
    status text NOT NULL DEFAULT 'started' CHECK (status IN ('started', 'handed_over', 'accepted', 'cancelled')),
    -- What was open when it was handed over, as the person who left the office could see it.
    content jsonb,
    words text,
    handed_over_by uuid REFERENCES identity.users(id),
    handed_over_at timestamptz,
    accepted_words text,
    accepted_at timestamptz,
    cancelled_by uuid REFERENCES identity.users(id),
    cancelled_at timestamptz,
    cancel_reason text,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    CHECK (from_user <> to_user),
    CHECK (num_nonnulls(content, handed_over_by, handed_over_at) IN (0, 3)),
    CHECK (status NOT IN ('handed_over', 'accepted') OR handed_over_at IS NOT NULL),
    CHECK ((status = 'accepted') = (accepted_at IS NOT NULL)),
    CHECK (num_nonnulls(cancelled_by, cancelled_at, cancel_reason) = CASE status WHEN 'cancelled' THEN 3 ELSE 0 END)
);
CREATE INDEX handovers_by_society ON organization.handovers (society_id, created_at DESC, id DESC);
CREATE INDEX handovers_by_from ON organization.handovers (from_user);
CREATE INDEX handovers_by_to ON organization.handovers (to_user);

GRANT SELECT, INSERT ON organization.letter_templates, organization.letters, organization.meeting_papers, organization.handovers TO communityos_app;
GRANT UPDATE (title, body, may_ask, status, confirmed_by, confirmed_at, version) ON organization.letter_templates TO communityos_app;
GRANT UPDATE (status, decided_by, decided_at, cancelled_by, cancelled_at, reason, number, body, issued_on, valid_until, check_code) ON organization.letters TO communityos_app;
GRANT UPDATE (content, prepared_by, prepared_at, shared_by, shared_at) ON organization.meeting_papers TO communityos_app;
GRANT SELECT, INSERT, DELETE, UPDATE (name, came_as, noted_by, noted_at) ON organization.meeting_attendance TO communityos_app;
GRANT UPDATE (status, content, words, handed_over_by, handed_over_at, accepted_words, accepted_at, cancelled_by, cancelled_at, cancel_reason)
    ON organization.handovers TO communityos_app;

-- An issued letter keeps its words, whoever asks.
CREATE FUNCTION organization.keep_letter() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.number IS NOT NULL AND (NEW.number, NEW.body, NEW.issued_on, NEW.valid_until, NEW.check_code, NEW.name, NEW.title, NEW.decided_by, NEW.decided_at)
        IS DISTINCT FROM (OLD.number, OLD.body, OLD.issued_on, OLD.valid_until, OLD.check_code, OLD.name, OLD.title, OLD.decided_by, OLD.decided_at) THEN
        RAISE EXCEPTION 'an issued letter does not change' USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END
$$;
CREATE TRIGGER keep_letter BEFORE UPDATE ON organization.letters FOR EACH ROW EXECUTE FUNCTION organization.keep_letter();

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['organization.letter_templates', 'organization.letters', 'organization.meeting_papers', 'organization.meeting_attendance',
        'organization.handovers']
    LOOP
        EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %s USING ((SELECT platform.is_system_scope())
            OR tenant_id = (SELECT platform.current_tenant_id()))', t);
    END LOOP;
END
$$;

INSERT INTO iam.permissions (code, is_read, inherits_to_club, module, when_suspended, description) VALUES
    ('society.letter.view', true, false, 'core', false, 'See letters of the office and who asked for them'),
    ('society.letter.request', false, false, 'core', false, 'Ask for a letter for a home'),
    ('society.letter.manage', false, false, 'core', false, 'Write the wording of letters, and issue them'),
    ('society.handover.view', true, false, 'core', false, 'See an office that is handed over'),
    ('society.handover.manage', false, false, 'core', false, 'Start and stop the handing over of an office');
WITH wanted (role, access, codes) AS (VALUES
    ('resident', 'own', '{society.letter.view,society.letter.request}'::text[]),
    ('society_admin', 'any', '{society.letter.view,society.letter.request,society.letter.manage,society.handover.view,society.handover.manage}'),
    ('secretary', 'any', '{society.letter.view,society.letter.request,society.letter.manage,society.handover.view,society.handover.manage}'),
    ('president', 'any', '{society.letter.view,society.handover.view,society.handover.manage}'))
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, w.access
FROM wanted w CROSS JOIN LATERAL unnest(w.codes) c
LEFT JOIN iam.roles r ON r.code = w.role AND r.society_id IS NULL
LEFT JOIN iam.permissions p ON p.code = c;
