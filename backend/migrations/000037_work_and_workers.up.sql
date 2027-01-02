-- Work and workers: groups at the gate by name, renovation work in homes, tasks of the office, the logo of a society, and what helps us
-- during a trial. See ADR-0088 to ADR-0093.

-- It changes tables that the gate reads all the time. Rather than let everybody wait behind a long report, it gives up and can run again.
SET LOCAL lock_timeout = '10s';

-- Renovation work in a home. The office allows it, and the gate lets in the named workers during the hours for work.
CREATE TABLE security.works (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    -- The household that the work is for. Those who move in later do not read about it.
    household_since date NOT NULL,
    title text NOT NULL CHECK (length(btrim(title)) BETWEEN 1 AND 120),
    details text,
    company text CHECK (length(btrim(company)) > 0),
    first_day date NOT NULL,
    last_day date NOT NULL CHECK (last_day >= first_day),
    -- Names only: no photo and no number of an identity document.
    workers text[] NOT NULL DEFAULT '{}' CHECK (cardinality(workers) <= 30),
    status text NOT NULL DEFAULT 'asked' CHECK (status IN ('asked', 'approved', 'declined', 'withdrawn', 'ended', 'stopped')),
    asked_by uuid NOT NULL REFERENCES identity.users(id),
    asked_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    decided_by uuid REFERENCES identity.users(id),
    decided_at timestamptz,
    -- What the office answered: conditions, or why not. The home reads it.
    answer text,
    ended_by uuid REFERENCES identity.users(id),
    ended_at timestamptz,
    stop_reason text,
    version integer NOT NULL DEFAULT 1,
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    CHECK (num_nonnulls(decided_by, decided_at) = CASE WHEN status IN ('asked', 'withdrawn') THEN 0 ELSE 2 END),
    CHECK (num_nonnulls(ended_by, ended_at) = CASE WHEN status IN ('ended', 'stopped') THEN 2 ELSE 0 END),
    CHECK ((status = 'stopped') = (stop_reason IS NOT NULL)),
    CHECK (status <> 'declined' OR answer IS NOT NULL)
);
CREATE INDEX works_by_society ON security.works (society_id, asked_at DESC, id DESC);
CREATE INDEX works_by_unit ON security.works (unit_id, asked_at DESC);

-- When work that makes noise may be done. The society sets it; the application knows no law about it.
CREATE TABLE security.work_hours (
    society_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    from_minute smallint NOT NULL CHECK (from_minute BETWEEN 0 AND 1439),
    until_minute smallint NOT NULL CHECK (until_minute BETWEEN 1 AND 1440),
    weekdays smallint[] NOT NULL CHECK (weekdays <@ '{1,2,3,4,5,6,7}'::smallint[] AND cardinality(weekdays) > 0),
    updated_by uuid NOT NULL REFERENCES identity.users(id),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    CHECK (until_minute > from_minute)
);

ALTER TABLE security.passes ADD COLUMN work_id uuid, ADD UNIQUE (work_id),
    ADD FOREIGN KEY (tenant_id, society_id, work_id) REFERENCES security.works (tenant_id, society_id, id);

-- Who is on a pass for a group. Without rows, a pass only says how many they are.
CREATE TABLE security.pass_people (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    pass_id uuid NOT NULL,
    position smallint NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 80),
    -- Somebody who no longer works there does not come in again, and can still leave.
    removed_at timestamptz,
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, pass_id) REFERENCES security.passes (tenant_id, society_id, id)
);
CREATE INDEX pass_people_by_pass ON security.pass_people (pass_id, position);

-- Who of them came in with a visit.
CREATE TABLE security.visit_people (
    visit_id uuid NOT NULL,
    person_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    left_at timestamptz,
    PRIMARY KEY (visit_id, person_id),
    FOREIGN KEY (tenant_id, society_id, visit_id) REFERENCES security.visits (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, person_id) REFERENCES security.pass_people (tenant_id, society_id, id)
);
CREATE INDEX visit_people_by_person ON security.visit_people (person_id);
-- Nobody is inside twice.
CREATE UNIQUE INDEX visit_people_inside ON security.visit_people (person_id) WHERE left_at IS NULL;

-- When a visit is over, nobody of its group is inside any more, whoever records it: the release before this one knows no names.
CREATE FUNCTION security.group_leaves() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE security.visit_people SET left_at = COALESCE(NEW.left_at, clock_timestamp()) WHERE visit_id = NEW.id AND left_at IS NULL;
    RETURN NULL;
END
$$;
CREATE TRIGGER group_leaves AFTER UPDATE OF status ON security.visits FOR EACH ROW
    WHEN (OLD.status = 'inside' AND NEW.status <> 'inside') EXECUTE FUNCTION security.group_leaves();

-- Whether allowed work still is for somebody who belongs to the home: the household that asked, or an owner, who can ask for a home that
-- others live in.
CREATE FUNCTION security.work_goes_on(unit uuid, since date, asker uuid) RETURNS boolean LANGUAGE plpgsql STABLE SET plan_cache_mode TO 'force_generic_plan' AS $$
BEGIN
    RETURN COALESCE(property.household_since($1) = $2, false)
        OR EXISTS (SELECT 1 FROM property.current_access a WHERE a.unit_id = $1 AND a.user_id = $3 AND a.relation = 'owner');
END
$$;

-- Whether a pass for one visit has been used. A group has used it once everybody on it has come, or once it came in without being ticked.
CREATE FUNCTION security.pass_used(pass uuid) RETURNS boolean LANGUAGE plpgsql STABLE SET plan_cache_mode TO 'force_generic_plan' AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM security.pass_people x WHERE x.pass_id = pass) THEN
        RETURN EXISTS (SELECT 1 FROM security.visits v WHERE v.pass_id = pass AND v.entered_at IS NOT NULL
                AND NOT EXISTS (SELECT 1 FROM security.visit_people y WHERE y.visit_id = v.id))
            OR NOT EXISTS (SELECT 1 FROM security.pass_people x WHERE x.pass_id = pass AND x.removed_at IS NULL
                AND NOT EXISTS (SELECT 1 FROM security.visit_people y WHERE y.person_id = x.id));
    END IF;
    RETURN EXISTS (SELECT 1 FROM security.visits v WHERE v.pass_id = pass AND v.entered_at IS NOT NULL);
END
$$;

-- What somebody of the office or the committee has to do by a day.
CREATE TABLE organization.tasks (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    title text NOT NULL CHECK (length(btrim(title)) BETWEEN 1 AND 200),
    details text,
    assignee_id uuid NOT NULL REFERENCES identity.users(id),
    due_on date NOT NULL,
    -- Where it was decided.
    meeting_id uuid,
    resolution_id uuid,
    status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'done', 'dropped')),
    closed_by uuid REFERENCES identity.users(id),
    closed_at timestamptz,
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    FOREIGN KEY (tenant_id, society_id, meeting_id) REFERENCES organization.meetings (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, resolution_id) REFERENCES organization.resolutions (tenant_id, society_id, id),
    CHECK (num_nonnulls(meeting_id, resolution_id) <= 1),
    CHECK (num_nonnulls(closed_by, closed_at) = CASE status WHEN 'open' THEN 0 ELSE 2 END)
);
CREATE INDEX tasks_open ON organization.tasks (society_id, due_on) WHERE status = 'open';
CREATE INDEX tasks_closed ON organization.tasks (society_id, closed_at DESC, id DESC) WHERE status <> 'open';
CREATE INDEX tasks_by_assignee ON organization.tasks (assignee_id, due_on) WHERE status = 'open';
CREATE INDEX tasks_by_meeting ON organization.tasks (meeting_id) WHERE meeting_id IS NOT NULL;
CREATE INDEX tasks_by_resolution ON organization.tasks (resolution_id) WHERE resolution_id IS NOT NULL;

CREATE TABLE organization.task_notes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    task_id uuid NOT NULL,
    -- What happened with the task, or only words.
    kind text NOT NULL CHECK (kind IN ('note', 'done', 'dropped', 'reopened', 'moved')),
    words text CHECK (length(btrim(words)) > 0),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY (tenant_id, society_id, task_id) REFERENCES organization.tasks (tenant_id, society_id, id),
    CHECK (kind <> 'note' OR words IS NOT NULL)
);
CREATE INDEX task_notes_by_task ON organization.task_notes (task_id, created_at);

-- A meeting is at a place, by video, or both.
ALTER TABLE organization.meetings ADD COLUMN video_url text CHECK (video_url ~ '^https://[^[:space:]]+$' AND length(video_url) <= 500);

ALTER TABLE platform.societies ADD COLUMN logo_file_id uuid,
    ADD FOREIGN KEY (tenant_id, id, logo_file_id) REFERENCES documents.files (tenant_id, society_id, id);

-- How often a day something did not work, for each society. It says nothing of who tried.
CREATE TABLE platform.request_failures (
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    day date NOT NULL,
    method text NOT NULL,
    route text NOT NULL,
    code text NOT NULL,
    times integer NOT NULL DEFAULT 1,
    PRIMARY KEY (society_id, day, method, route, code),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);
CREATE INDEX request_failures_by_day ON platform.request_failures (day);

GRANT SELECT, INSERT ON security.works, security.pass_people, security.visit_people, organization.tasks, organization.task_notes TO communityos_app;
GRANT SELECT, INSERT, UPDATE ON security.work_hours TO communityos_app;
GRANT SELECT, INSERT, DELETE, UPDATE (times) ON platform.request_failures TO communityos_app;
GRANT UPDATE (workers, last_day, status, decided_by, decided_at, answer, ended_by, ended_at, stop_reason, version) ON security.works TO communityos_app;
GRANT UPDATE (removed_at) ON security.pass_people TO communityos_app;
GRANT UPDATE (left_at) ON security.visit_people TO communityos_app;
GRANT UPDATE (title, details, assignee_id, due_on, status, closed_by, closed_at, version) ON organization.tasks TO communityos_app;

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['security.works', 'security.work_hours', 'security.pass_people', 'security.visit_people', 'organization.tasks',
        'organization.task_notes', 'platform.request_failures']
    LOOP
        EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %s USING ((SELECT platform.is_system_scope())
            OR tenant_id = (SELECT platform.current_tenant_id()))', t);
    END LOOP;
END
$$;

-- A reminder of a task that is done need not reach anybody any more.
CREATE OR REPLACE FUNCTION communications.still_matters(kind text, id uuid) RETURNS boolean
LANGUAGE plpgsql STABLE SET plan_cache_mode TO 'force_generic_plan' AS $$
#variable_conflict use_column
BEGIN
    RETURN CASE kind
        WHEN 'notice' THEN EXISTS (SELECT 1 FROM organization.notices n WHERE n.id = $2 AND n.status = 'published')
        WHEN 'approval' THEN EXISTS (SELECT 1 FROM organization.approval_requests a WHERE a.id = $2 AND a.status = 'pending')
        WHEN 'waiting_visit' THEN EXISTS (SELECT 1 FROM security.visits v WHERE v.id = $2 AND v.status = 'waiting'
            AND v.created_at > now() - interval '2 hours')
        WHEN 'emergency' THEN EXISTS (SELECT 1 FROM security.emergencies e WHERE e.id = $2 AND e.closed_at IS NULL)
        WHEN 'waiting_material' THEN EXISTS (SELECT 1 FROM security.material_passes m WHERE m.id = $2 AND m.status = 'waiting')
        WHEN 'poll' THEN EXISTS (SELECT 1 FROM poll.polls p WHERE p.id = $2 AND p.status = 'open' AND p.closes_at > now())
        WHEN 'task' THEN EXISTS (SELECT 1 FROM organization.tasks t WHERE t.id = $2 AND t.status = 'open')
        ELSE true END;
END
$$;

INSERT INTO iam.permissions (code, is_read, inherits_to_club, module, when_suspended, description) VALUES
    ('security.work.view', true, false, 'gate', false, 'See renovation work and who works there'),
    ('security.work.request', false, false, 'gate', true, 'Ask for renovation work in a home, and name the workers'),
    ('security.work.manage', false, false, 'gate', true, 'Allow and stop renovation work, and set the hours for it'),
    ('society.task.view', true, false, 'core', false, 'See the tasks of the office and the committee'),
    ('society.task.manage', false, false, 'core', false, 'Give tasks to people of the office and the committee'),
    ('platform.usage.view', true, false, 'core', true, 'See in numbers how societies use the application');
WITH wanted (role, access, codes) AS (VALUES
    ('resident', 'own', '{security.work.view,security.work.request}'::text[]),
    ('tenant_admin', 'any', '{security.work.view,security.work.request,security.work.manage,society.task.view,society.task.manage}'),
    ('society_admin', 'any', '{security.work.view,security.work.request,security.work.manage,society.task.view,society.task.manage}'),
    ('secretary', 'any', '{security.work.view,security.work.request,security.work.manage,society.task.view,society.task.manage}'),
    ('president', 'any', '{security.work.view,society.task.view,society.task.manage}'),
    ('treasurer', 'any', '{society.task.view,society.task.manage}'),
    ('committee_member', 'any', '{society.task.view}'),
    ('accountant', 'any', '{society.task.view}'),
    ('internal_auditor', 'any', '{society.task.view}'),
    ('hr_manager', 'any', '{society.task.view}'),
    ('purchasing_manager', 'any', '{society.task.view}'),
    ('maintenance_manager', 'any', '{security.work.view,security.work.manage,society.task.view}'),
    ('security_supervisor', 'any', '{security.work.view,society.task.view}'),
    ('platform_super_admin', 'any', '{platform.usage.view}'),
    ('platform_ops_admin', 'any', '{platform.usage.view}'),
    ('platform_support', 'any', '{platform.usage.view}'))
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, w.access
FROM wanted w CROSS JOIN LATERAL unnest(w.codes) c
LEFT JOIN iam.roles r ON r.code = w.role AND r.society_id IS NULL
LEFT JOIN iam.permissions p ON p.code = c;
