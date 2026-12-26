-- Polls and surveys of a society, and groups of residents that have notices and polls of their own.
-- See ADR-0055 and ADR-0056.

-- Groups

CREATE TABLE organization.groups (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    description text,
    -- Everyone of this building belongs to it by themselves. Without a building people join.
    building_id uuid,
    -- Whoever looks after the group says yes before somebody new belongs to it.
    asks_first boolean NOT NULL DEFAULT false,
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'closed')),
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    FOREIGN KEY (tenant_id, society_id, building_id) REFERENCES property.buildings (tenant_id, society_id, id),
    CHECK (building_id IS NULL OR NOT asks_first)
);
CREATE UNIQUE INDEX groups_one_per_name ON organization.groups (society_id, lower(name)) WHERE status = 'active';

-- Who joined or asked to, and who looks after the group. A group of a building has rows only for the latter.
CREATE TABLE organization.group_members (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    group_id uuid NOT NULL,
    user_id uuid NOT NULL REFERENCES identity.users(id),
    status text NOT NULL CHECK (status IN ('asked', 'member')),
    leads boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (group_id, user_id),
    FOREIGN KEY (tenant_id, society_id, group_id) REFERENCES organization.groups (tenant_id, society_id, id),
    CHECK (NOT leads OR status = 'member')
);
CREATE INDEX group_members_by_user ON organization.group_members (user_id);

-- Who belongs to a group today, once for each of their units. Whoever has moved out is not in it any more.
CREATE VIEW organization.group_people WITH (security_invoker = true) AS
SELECT m.group_id, a.user_id, a.unit_id
FROM organization.group_members m
JOIN organization.groups g ON g.id = m.group_id AND g.building_id IS NULL
JOIN property.unit_people a ON a.user_id = m.user_id AND a.society_id = m.society_id
WHERE m.status = 'member'
UNION ALL
SELECT g.id, a.user_id, a.unit_id
FROM organization.groups g
JOIN property.units u ON u.building_id = g.building_id
JOIN property.unit_people a ON a.unit_id = u.id;

-- Who looks after a group today. It ends by itself when they no longer own or live in a unit.
CREATE VIEW organization.group_leads WITH (security_invoker = true) AS
SELECT m.group_id, m.user_id FROM organization.group_members m
WHERE m.leads AND EXISTS (SELECT 1 FROM property.unit_people a WHERE a.user_id = m.user_id AND a.society_id = m.society_id);

-- A notice to a group is only for the people of that group.
ALTER TABLE organization.notices ADD COLUMN group_id uuid,
    ADD FOREIGN KEY (tenant_id, society_id, group_id) REFERENCES organization.groups (tenant_id, society_id, id),
    ADD CHECK (group_id IS NULL OR audience = 'everyone');
CREATE INDEX notices_by_group ON organization.notices (group_id, created_at DESC) WHERE group_id IS NOT NULL;

CREATE OR REPLACE FUNCTION organization.keep_audience() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF TG_TABLE_NAME = 'notices' THEN
        IF NEW.group_id IS DISTINCT FROM OLD.group_id OR OLD.status <> 'draft' AND NEW.audience <> OLD.audience THEN
            RAISE EXCEPTION 'the audience of a notice is final once it leaves draft' USING ERRCODE = 'restrict_violation';
        END IF;
    ELSIF EXISTS (SELECT 1 FROM organization.notices n WHERE n.id = COALESCE(NEW.notice_id, OLD.notice_id) AND n.status <> 'draft') THEN
        RAISE EXCEPTION 'the audience of a notice is final once it leaves draft' USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN COALESCE(NEW, OLD);
END
$$;

CREATE OR REPLACE VIEW organization.notice_people WITH (security_invoker = true) AS
SELECT n.id AS notice_id, a.user_id
FROM organization.notices n
JOIN property.unit_people a ON a.society_id = n.society_id
WHERE n.group_id IS NULL AND CASE n.audience WHEN 'owners' THEN a.owns WHEN 'tenants' THEN a.rents ELSE true END
    AND (NOT EXISTS (SELECT 1 FROM organization.notice_places w WHERE w.notice_id = n.id)
        OR EXISTS (SELECT 1 FROM organization.notice_places w WHERE w.notice_id = n.id
            AND (w.unit_id = a.unit_id OR w.building_id = (SELECT u.building_id FROM property.units u WHERE u.id = a.unit_id))))
UNION ALL
SELECT n.id, m.user_id FROM organization.notices n JOIN organization.group_people m ON m.group_id = n.group_id;

CREATE OR REPLACE FUNCTION organization.notice_is_for_all(notice uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
    SELECT EXISTS (SELECT 1 FROM organization.notices n WHERE n.id = notice AND n.audience = 'everyone' AND n.group_id IS NULL)
        AND NOT EXISTS (SELECT 1 FROM organization.notice_places w WHERE w.notice_id = notice)
$$;

-- Polls

CREATE SCHEMA poll;
GRANT USAGE ON SCHEMA poll TO communityos_app;

CREATE TABLE poll.polls (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    group_id uuid,
    title text NOT NULL CHECK (length(btrim(title)) > 0),
    description text,
    -- Who answers: the owners of the units, whoever lives there, or the people of a group.
    voters text NOT NULL CHECK (voters IN ('owners', 'residents', 'members')),
    -- One answer for each home, or one for each person.
    counts text NOT NULL CHECK (counts IN ('home', 'person')),
    -- Nobody can see who chose what.
    secret boolean NOT NULL,
    status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'open', 'closed', 'withdrawn')),
    -- The last day to answer. It closes at the end of that day.
    last_day date NOT NULL,
    opened_at timestamptz,
    closes_at timestamptz,
    withdrawn_reason text,
    -- How many homes or people could have answered when it closed.
    could_answer integer CHECK (could_answer >= 0),
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    FOREIGN KEY (tenant_id, society_id, group_id) REFERENCES organization.groups (tenant_id, society_id, id),
    CHECK ((voters = 'members') = (group_id IS NOT NULL)),
    CHECK ((opened_at IS NULL) = (closes_at IS NULL)),
    CHECK (status = 'withdrawn' OR (status = 'draft') = (opened_at IS NULL)),
    CHECK ((status = 'withdrawn') = (withdrawn_reason IS NOT NULL)),
    CHECK ((status = 'closed') = (could_answer IS NOT NULL))
);
CREATE INDEX polls_by_time ON poll.polls (society_id, created_at DESC);
CREATE INDEX polls_by_group ON poll.polls (group_id, created_at DESC) WHERE group_id IS NOT NULL;

CREATE TABLE poll.questions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    poll_id uuid NOT NULL,
    position smallint NOT NULL CHECK (position >= 1),
    kind text NOT NULL CHECK (kind IN ('one', 'several', 'rating', 'text')),
    wording text NOT NULL CHECK (length(btrim(wording)) > 0),
    required boolean NOT NULL,
    -- How many options can be chosen, where several can.
    max_choices smallint CHECK (max_choices >= 2),
    UNIQUE (poll_id, position),
    UNIQUE (tenant_id, society_id, id),
    UNIQUE (tenant_id, society_id, poll_id, id),
    FOREIGN KEY (tenant_id, society_id, poll_id) REFERENCES poll.polls (tenant_id, society_id, id),
    CHECK ((kind = 'several') = (max_choices IS NOT NULL))
);

CREATE TABLE poll.options (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    question_id uuid NOT NULL,
    position smallint NOT NULL CHECK (position >= 1),
    wording text NOT NULL CHECK (length(btrim(wording)) > 0),
    UNIQUE (question_id, position),
    UNIQUE (question_id, id),
    FOREIGN KEY (tenant_id, society_id, question_id) REFERENCES poll.questions (tenant_id, society_id, id)
);

-- That a home or a person has answered, and never what. In a secret poll nothing leads from here to a ballot.
CREATE TABLE poll.participations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    poll_id uuid NOT NULL,
    -- Null where each person answers.
    unit_id uuid,
    -- Whoever answered last.
    user_id uuid NOT NULL REFERENCES identity.users(id),
    UNIQUE (tenant_id, society_id, poll_id, id),
    FOREIGN KEY (tenant_id, society_id, poll_id) REFERENCES poll.polls (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id)
);
CREATE UNIQUE INDEX participations_one_per_home ON poll.participations (poll_id, unit_id) WHERE unit_id IS NOT NULL;
CREATE UNIQUE INDEX participations_one_per_person ON poll.participations (poll_id, user_id) WHERE unit_id IS NULL;

-- The answers of one home or person. There is no time on it, because that could show whose it is.
CREATE TABLE poll.ballots (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    poll_id uuid NOT NULL,
    -- Only where it is not secret.
    participation_id uuid,
    -- Only in a secret poll that is open: a keyed hash, so that an answer can be changed. It goes when the poll closes, see poll.shuffle.
    voter_key bytea,
    UNIQUE (poll_id, participation_id),
    UNIQUE (poll_id, voter_key),
    UNIQUE (tenant_id, society_id, poll_id, id),
    FOREIGN KEY (tenant_id, society_id, poll_id) REFERENCES poll.polls (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, poll_id, participation_id) REFERENCES poll.participations (tenant_id, society_id, poll_id, id),
    CHECK (num_nonnulls(participation_id, voter_key) <= 1)
);

CREATE TABLE poll.answers (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    poll_id uuid NOT NULL,
    ballot_id uuid NOT NULL,
    question_id uuid NOT NULL,
    option_id uuid,
    rating smallint CHECK (rating BETWEEN 1 AND 5),
    words text CHECK (length(btrim(words)) > 0),
    UNIQUE NULLS NOT DISTINCT (ballot_id, question_id, option_id),
    CHECK (num_nonnulls(option_id, rating, words) = 1),
    FOREIGN KEY (tenant_id, society_id, poll_id, ballot_id) REFERENCES poll.ballots (tenant_id, society_id, poll_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, society_id, poll_id, question_id) REFERENCES poll.questions (tenant_id, society_id, poll_id, id),
    FOREIGN KEY (question_id, option_id) REFERENCES poll.options (question_id, id)
);
CREATE INDEX answers_by_question ON poll.answers (question_id, option_id);
CREATE INDEX answers_by_poll ON poll.answers (poll_id);

-- What people are asked, who may answer and whether it is secret stay as they are once it is open.
CREATE FUNCTION poll.keep_terms() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF OLD.status <> 'draft' AND (NEW.title, NEW.description, NEW.voters, NEW.counts, NEW.secret, NEW.group_id, NEW.opened_at)
        IS DISTINCT FROM (OLD.title, OLD.description, OLD.voters, OLD.counts, OLD.secret, OLD.group_id, OLD.opened_at) THEN
        RAISE EXCEPTION 'a poll is final once it is open' USING ERRCODE = 'restrict_violation';
    END IF;
    IF OLD.status IN ('closed', 'withdrawn') OR OLD.closes_at > NEW.closes_at THEN
        RAISE EXCEPTION 'a poll that is over does not change, and none closes earlier' USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END
$$;
CREATE TRIGGER keep_terms BEFORE UPDATE ON poll.polls FOR EACH ROW EXECUTE FUNCTION poll.keep_terms();

CREATE FUNCTION poll.keep_questions() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE asked uuid;
BEGIN
    IF TG_TABLE_NAME = 'questions' THEN
        asked := COALESCE(NEW.poll_id, OLD.poll_id);
    ELSE
        SELECT q.poll_id INTO asked FROM poll.questions q WHERE q.id = COALESCE(NEW.question_id, OLD.question_id);
    END IF;
    IF EXISTS (SELECT 1 FROM poll.polls p WHERE p.id = asked AND p.status <> 'draft') THEN
        RAISE EXCEPTION 'the questions of a poll are final once it is open' USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN COALESCE(NEW, OLD);
END
$$;
CREATE TRIGGER keep_questions BEFORE INSERT OR UPDATE OR DELETE ON poll.questions FOR EACH ROW EXECUTE FUNCTION poll.keep_questions();
CREATE TRIGGER keep_questions BEFORE INSERT OR UPDATE OR DELETE ON poll.options FOR EACH ROW EXECUTE FUNCTION poll.keep_questions();

-- Nobody answers, and nobody changes an answer, unless the poll is open. An answer is replaced and never edited.
CREATE FUNCTION poll.while_open() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF TG_TABLE_NAME <> 'participations' AND TG_OP <> 'UPDATE' AND current_setting('poll.shuffling', true) = COALESCE(NEW.poll_id, OLD.poll_id)::text THEN
        RETURN COALESCE(NEW, OLD);
    END IF;
    IF TG_TABLE_NAME <> 'participations' AND TG_OP = 'UPDATE' THEN
        RAISE EXCEPTION 'an answer does not change' USING ERRCODE = 'restrict_violation';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM poll.polls p WHERE p.id = COALESCE(NEW.poll_id, OLD.poll_id) AND p.status = 'open' AND p.closes_at > now()) THEN
        RAISE EXCEPTION 'this poll is not open' USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN COALESCE(NEW, OLD);
END
$$;
CREATE TRIGGER while_open BEFORE INSERT OR UPDATE OR DELETE ON poll.participations FOR EACH ROW EXECUTE FUNCTION poll.while_open();
CREATE TRIGGER while_open BEFORE INSERT OR UPDATE OR DELETE ON poll.ballots FOR EACH ROW EXECUTE FUNCTION poll.while_open();
CREATE TRIGGER while_open BEFORE INSERT OR UPDATE OR DELETE ON poll.answers FOR EACH ROW EXECUTE FUNCTION poll.while_open();

-- At the end of a secret poll its ballots are replaced by copies in a random order, with new IDs and without a key. Taking
-- away the key would not be enough: the rows would still lie in the order in which people answered, and carry the number
-- of the transaction that also wrote down who it was. Such a number also stays on every question and option that an answer
-- points to, until the next lock.
CREATE FUNCTION poll.shuffle(secret_poll uuid) RETURNS void
    LANGUAGE plpgsql
    AS $$
DECLARE
    old_ids uuid[];
    new_ids uuid[];
BEGIN
    SELECT array_agg(b.id ORDER BY random()), array_agg(gen_random_uuid()) INTO old_ids, new_ids
    FROM poll.ballots b WHERE b.poll_id = secret_poll AND b.voter_key IS NOT NULL;
    IF old_ids IS NULL THEN
        RETURN;
    END IF;
    PERFORM set_config('poll.shuffling', secret_poll::text, true);
    INSERT INTO poll.ballots (id, tenant_id, society_id, poll_id)
    SELECT n.new_id, b.tenant_id, b.society_id, b.poll_id
    FROM unnest(old_ids, new_ids) WITH ORDINALITY n (old_id, new_id, place) JOIN poll.ballots b ON b.id = n.old_id ORDER BY n.place;
    INSERT INTO poll.answers (tenant_id, society_id, poll_id, ballot_id, question_id, option_id, rating, words)
    SELECT a.tenant_id, a.society_id, a.poll_id, n.new_id, a.question_id, a.option_id, a.rating, a.words
    FROM unnest(old_ids, new_ids) n (old_id, new_id) JOIN poll.answers a ON a.ballot_id = n.old_id ORDER BY random();
    DELETE FROM poll.ballots WHERE id = ANY (old_ids);
    PERFORM 1 FROM poll.questions q WHERE q.poll_id = secret_poll FOR KEY SHARE;
    PERFORM 1 FROM poll.options o JOIN poll.questions q ON q.id = o.question_id WHERE q.poll_id = secret_poll FOR KEY SHARE OF o;
    PERFORM set_config('poll.shuffling', '', true);
END
$$;

-- Who may answer a poll today, once for each of their units.
CREATE VIEW poll.voters WITH (security_invoker = true) AS
SELECT p.id AS poll_id, a.user_id, a.unit_id FROM poll.polls p
JOIN property.unit_people a ON a.society_id = p.society_id AND a.owns WHERE p.voters = 'owners'
UNION ALL
SELECT p.id, h.user_id, h.unit_id FROM poll.polls p
JOIN property.unit_hosts h ON h.society_id = p.society_id AND h.user_id IS NOT NULL WHERE p.voters = 'residents'
UNION ALL
SELECT p.id, m.user_id, m.unit_id FROM poll.polls p
JOIN organization.group_people m ON m.group_id = p.group_id WHERE p.voters = 'members';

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
        WHEN 'emergency' THEN EXISTS (SELECT 1 FROM security.emergencies e WHERE e.id = $2 AND e.closed_at IS NULL)
        WHEN 'waiting_material' THEN EXISTS (SELECT 1 FROM security.material_passes m WHERE m.id = $2 AND m.status = 'waiting')
        WHEN 'poll' THEN EXISTS (SELECT 1 FROM poll.polls p WHERE p.id = $2 AND p.status = 'open' AND p.closes_at > now())
        ELSE true END;
END
$$;

GRANT SELECT ON organization.group_people, organization.group_leads, poll.voters TO communityos_app;
GRANT SELECT, INSERT, UPDATE ON organization.groups, poll.polls TO communityos_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON organization.group_members TO communityos_app;
GRANT SELECT, INSERT, DELETE ON poll.questions, poll.options, poll.ballots, poll.answers TO communityos_app;
GRANT SELECT, INSERT ON poll.participations TO communityos_app;
GRANT UPDATE (user_id) ON poll.participations TO communityos_app;
-- To lock them in poll.shuffle. The trigger keep_questions refuses any change once the poll is open.
GRANT UPDATE (position) ON poll.questions, poll.options TO communityos_app;

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['organization.groups', 'organization.group_members', 'poll.polls', 'poll.questions', 'poll.options', 'poll.participations',
        'poll.ballots', 'poll.answers']
    LOOP
        EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %s USING ((SELECT platform.is_system_scope())
            OR tenant_id = (SELECT platform.current_tenant_id()))', t);
    END LOOP;
END
$$;

INSERT INTO iam.permissions (code, is_read, inherits_to_club, module, when_suspended, description) VALUES
    ('society.group.view', true, false, 'core', false, 'See the groups of residents'),
    ('society.group.join', false, false, 'core', false, 'Join groups and leave them'),
    ('society.group.manage', false, false, 'core', false, 'Make groups, and say who looks after them'),
    ('society.poll.view', true, false, 'core', false, 'See polls and their results'),
    ('society.poll.answer', false, false, 'core', false, 'Answer polls'),
    ('society.poll.manage', false, false, 'core', false, 'Start polls and stop them');
WITH wanted (role, access, codes) AS (VALUES
    ('resident', 'any', '{society.group.view,society.group.join,society.poll.view,society.poll.answer}'::text[]),
    -- For the groups that they look after.
    ('resident', 'own', '{society.group.manage,society.poll.manage}'),
    ('society_admin', 'any', '{society.group.view,society.group.manage,society.poll.view,society.poll.manage}'),
    ('secretary', 'any', '{society.group.view,society.group.manage,society.poll.view,society.poll.manage}'),
    ('president', 'any', '{society.group.view,society.group.manage,society.poll.view,society.poll.manage}'),
    ('treasurer', 'any', '{society.group.view,society.poll.view,society.poll.manage}'),
    ('committee_member', 'any', '{society.group.view,society.poll.view,society.poll.manage}'))
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, w.access
FROM wanted w CROSS JOIN LATERAL unnest(w.codes) c
LEFT JOIN iam.roles r ON r.code = w.role AND r.society_id IS NULL
LEFT JOIN iam.permissions p ON p.code = c;
