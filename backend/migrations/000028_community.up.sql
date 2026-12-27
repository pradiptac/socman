-- Pets, adverts between neighbours, and helpers that a household can find and rate. See ADR-0057 and ADR-0058.

CREATE SCHEMA community;
GRANT USAGE ON SCHEMA community TO communityos_app;

-- Without a row adverts are on and there are no rules.
CREATE TABLE community.settings (
    society_id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL,
    adverts_on boolean NOT NULL DEFAULT true,
    -- What the society does not want to see, in its own words.
    rules text,
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id)
);

-- Pets

CREATE TABLE community.pets (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    -- The household that keeps it. Whoever moves in later does not see it.
    household_since date NOT NULL,
    name text NOT NULL CHECK (length(btrim(name)) > 0),
    kind text NOT NULL CHECK (kind IN ('dog', 'cat', 'bird', 'fish', 'other')),
    vaccinated_on date,
    vaccination_due date,
    -- Neighbours see its name, photo and home.
    shared boolean NOT NULL DEFAULT false,
    photo_id uuid,
    version integer NOT NULL DEFAULT 1,
    created_by uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    removed_at timestamptz,
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, photo_id) REFERENCES documents.files (tenant_id, society_id, id),
    CHECK (vaccination_due > vaccinated_on)
);
CREATE INDEX pets_by_unit ON community.pets (unit_id) WHERE removed_at IS NULL;
CREATE INDEX pets_by_society ON community.pets (society_id) WHERE removed_at IS NULL;

-- Pets whose household still lives there.
CREATE VIEW community.current_pets WITH (security_invoker = true) AS
SELECT p.* FROM community.pets p
WHERE p.removed_at IS NULL AND EXISTS (
    SELECT 1 FROM property.unit_hosts h WHERE h.unit_id = p.unit_id AND h.since = p.household_since);

-- Adverts

CREATE TABLE community.adverts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    author_id uuid NOT NULL REFERENCES identity.users(id),
    -- A service from outside that the office recommends, such as a plumber.
    by_office boolean NOT NULL,
    kind text NOT NULL CHECK (kind IN ('sell', 'give', 'wanted', 'service', 'rent_out', 'sell_home')),
    title text NOT NULL CHECK (length(btrim(title)) > 0),
    body text NOT NULL CHECK (length(btrim(body)) > 0),
    -- Null means that people agree about it.
    price_minor bigint CHECK (price_minor >= 0),
    price_per text NOT NULL DEFAULT 'once' CHECK (price_per IN ('once', 'hour', 'visit', 'day', 'month')),
    -- Which home it is about.
    unit_id uuid,
    -- Only if the author wants it shown in this advert.
    phone_sealed bytea,
    status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'hidden', 'removed', 'ended')),
    removed_reason text,
    -- The first day on which nobody sees it any more.
    ends_on date NOT NULL,
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id) REFERENCES platform.societies (tenant_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id),
    CHECK ((kind IN ('rent_out', 'sell_home')) = (unit_id IS NOT NULL)),
    CHECK (NOT by_office OR kind = 'service'),
    CHECK (kind <> 'give' OR price_minor IS NULL),
    CHECK ((status = 'removed') = (removed_reason IS NOT NULL))
);
CREATE INDEX adverts_by_time ON community.adverts (society_id, created_at DESC, id DESC);
CREATE INDEX adverts_by_author ON community.adverts (author_id);

-- What neighbours see: open, not over, and by somebody who still owns or lives in a unit here.
CREATE VIEW community.shown_adverts WITH (security_invoker = true) AS
SELECT a.id FROM community.adverts a JOIN platform.societies s ON s.id = a.society_id
WHERE a.status = 'open' AND a.ends_on > (now() AT TIME ZONE s.timezone)::date
    AND NOT EXISTS (SELECT 1 FROM community.settings o WHERE o.society_id = a.society_id AND NOT o.adverts_on)
    AND (a.by_office OR EXISTS (SELECT 1 FROM property.unit_people u WHERE u.user_id = a.author_id AND u.society_id = a.society_id
        AND (a.unit_id IS NULL OR u.unit_id = a.unit_id AND u.owns)));

CREATE TABLE community.advert_photos (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    advert_id uuid NOT NULL,
    file_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, society_id, advert_id) REFERENCES community.adverts (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, file_id) REFERENCES documents.files (tenant_id, society_id, id)
);
CREATE INDEX advert_photos_by_advert ON community.advert_photos (advert_id, created_at);

CREATE TABLE community.advert_reports (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    advert_id uuid NOT NULL,
    user_id uuid NOT NULL REFERENCES identity.users(id),
    -- One home counts once, however many of its people report.
    unit_id uuid NOT NULL,
    reason text NOT NULL CHECK (reason IN ('forbidden', 'cheating', 'rude', 'wrong', 'other')),
    words text,
    created_at timestamptz NOT NULL DEFAULT now(),
    -- When the office looked at it. From then on it does not count any more.
    decided_at timestamptz,
    UNIQUE (advert_id, user_id),
    FOREIGN KEY (tenant_id, society_id, advert_id) REFERENCES community.adverts (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id)
);

-- One conversation between the author and each person who answers. Only these two read it.
CREATE TABLE community.advert_talks (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    advert_id uuid NOT NULL,
    user_id uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    -- Either of them can stop it.
    stopped_by uuid REFERENCES identity.users(id),
    UNIQUE (advert_id, user_id),
    UNIQUE (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, advert_id) REFERENCES community.adverts (tenant_id, society_id, id)
);
CREATE INDEX advert_talks_by_user ON community.advert_talks (user_id);

CREATE TABLE community.advert_messages (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    talk_id uuid NOT NULL,
    user_id uuid NOT NULL REFERENCES identity.users(id),
    words text NOT NULL CHECK (length(btrim(words)) > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, society_id, talk_id) REFERENCES community.advert_talks (tenant_id, society_id, id)
);
CREATE INDEX advert_messages_by_talk ON community.advert_messages (talk_id, created_at);

-- Helpers that others may find. Without a date they have not agreed. The agreement is asked for again after a year.
ALTER TABLE security.helpers
    ADD COLUMN listed_at timestamptz,
    ADD COLUMN listed_by uuid REFERENCES identity.users(id),
    ADD COLUMN shows_phone boolean NOT NULL DEFAULT false,
    ADD COLUMN free_times text,
    ADD CHECK ((listed_at IS NULL) = (listed_by IS NULL)),
    ADD CHECK (listed_at IS NOT NULL OR NOT shows_phone AND free_times IS NULL),
    ADD CHECK (NOT shows_phone OR phone_sealed IS NOT NULL);

-- One number of stars from each household that a helper works or has worked for. Stars only: the helper cannot answer.
CREATE TABLE security.helper_ratings (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL,
    society_id uuid NOT NULL,
    helper_id uuid NOT NULL,
    unit_id uuid NOT NULL,
    household_since date NOT NULL,
    user_id uuid NOT NULL REFERENCES identity.users(id),
    stars smallint NOT NULL CHECK (stars BETWEEN 1 AND 5),
    UNIQUE (helper_id, unit_id, household_since),
    FOREIGN KEY (tenant_id, society_id, helper_id) REFERENCES security.helpers (tenant_id, society_id, id),
    FOREIGN KEY (tenant_id, society_id, unit_id) REFERENCES property.units (tenant_id, society_id, id)
);

GRANT SELECT ON community.current_pets, community.shown_adverts TO communityos_app;
GRANT SELECT, INSERT, UPDATE ON community.settings, community.pets, community.adverts, community.advert_reports, community.advert_talks,
    security.helper_ratings TO communityos_app;
GRANT SELECT, INSERT, DELETE ON community.advert_photos TO communityos_app;
GRANT SELECT, INSERT ON community.advert_messages TO communityos_app;

ALTER TABLE communications.notifications DROP CONSTRAINT notifications_topic_check;
ALTER TABLE communications.notifications ADD CONSTRAINT notifications_topic_check
    CHECK (topic IN ('notices', 'meetings', 'approvals', 'requests', 'gate', 'maintenance', 'bills', 'clubs', 'purchasing', 'staff', 'reports', 'neighbours'));

DO $$
DECLARE t text;
BEGIN
    FOR t IN SELECT format('community.%I', tablename) FROM pg_tables WHERE schemaname = 'community' UNION ALL SELECT 'security.helper_ratings'
    LOOP
        EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %s USING ((SELECT platform.is_system_scope())
            OR tenant_id = (SELECT platform.current_tenant_id()))', t);
    END LOOP;
END
$$;

INSERT INTO iam.permissions (code, is_read, inherits_to_club, module, when_suspended, description) VALUES
    ('community.pet.view', true, false, 'core', false, 'See pets'),
    ('community.pet.manage', false, false, 'core', false, 'Enter pets of the own home'),
    ('community.advert.view', true, false, 'core', false, 'See adverts of neighbours'),
    ('community.advert.create', false, false, 'core', false, 'Write adverts, answer and report them'),
    ('community.advert.moderate', false, false, 'core', false, 'Remove adverts, recommend services and write the rules'),
    ('security.helper.search', true, false, 'gate', false, 'Find household help'),
    ('security.helper.rate', false, false, 'gate', false, 'Rate the household help of the own home'),
    ('security.helper.list', false, false, 'gate', true, 'Record that a helper agrees to be found');
WITH wanted (role, access, codes) AS (VALUES
    ('resident', 'own', '{community.pet.view,community.pet.manage}'::text[]),
    ('resident', 'any', '{community.advert.view,community.advert.create,security.helper.search,security.helper.rate}'),
    ('society_admin', 'any', '{community.pet.view,community.advert.view,community.advert.moderate,security.helper.search,security.helper.list}'),
    ('secretary', 'any', '{community.pet.view,community.advert.view,community.advert.moderate}'),
    ('president', 'any', '{community.advert.view,community.advert.moderate}'),
    ('security_supervisor', 'any', '{security.helper.search,security.helper.list}'),
    ('gate_guard', 'any', '{security.helper.search,security.helper.list}'))
INSERT INTO iam.role_permissions (role_id, permission_id, access)
SELECT r.id, p.id, w.access
FROM wanted w CROSS JOIN LATERAL unnest(w.codes) c
LEFT JOIN iam.roles r ON r.code = w.role AND r.society_id IS NULL
LEFT JOIN iam.permissions p ON p.code = c;
