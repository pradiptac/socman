-- What people answered, and what groups were told, would be lost, so this only works before anybody used it.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM poll.participations) OR EXISTS (SELECT 1 FROM organization.notices WHERE group_id IS NOT NULL) THEN
        RAISE EXCEPTION 'there are answers to polls or notices to groups that the version before cannot keep';
    END IF;
END
$$;

DELETE FROM iam.role_permissions rp USING iam.permissions p WHERE p.id = rp.permission_id AND (p.code LIKE 'society.group.%' OR p.code LIKE 'society.poll.%');
DELETE FROM iam.permissions WHERE code LIKE 'society.group.%' OR code LIKE 'society.poll.%';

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
        ELSE true END;
END
$$;

DROP VIEW poll.voters;
DROP TABLE poll.answers, poll.ballots, poll.participations, poll.options, poll.questions, poll.polls;
DROP FUNCTION poll.shuffle(uuid), poll.keep_terms(), poll.keep_questions(), poll.while_open();
DROP SCHEMA poll;

CREATE OR REPLACE FUNCTION organization.keep_audience() RETURNS trigger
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

CREATE OR REPLACE FUNCTION organization.notice_is_for_all(notice uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
    SELECT EXISTS (SELECT 1 FROM organization.notices n WHERE n.id = notice AND n.audience = 'everyone')
        AND NOT EXISTS (SELECT 1 FROM organization.notice_places w WHERE w.notice_id = notice)
$$;

CREATE OR REPLACE VIEW organization.notice_people WITH (security_invoker = true) AS
SELECT n.id AS notice_id, a.user_id
FROM organization.notices n
JOIN property.unit_people a ON a.society_id = n.society_id
WHERE CASE n.audience WHEN 'owners' THEN a.owns WHEN 'tenants' THEN a.rents ELSE true END
    AND (NOT EXISTS (SELECT 1 FROM organization.notice_places w WHERE w.notice_id = n.id)
        OR EXISTS (SELECT 1 FROM organization.notice_places w WHERE w.notice_id = n.id
            AND (w.unit_id = a.unit_id OR w.building_id = (SELECT u.building_id FROM property.units u WHERE u.id = a.unit_id))));

ALTER TABLE organization.notices DROP COLUMN group_id;
DROP VIEW organization.group_leads, organization.group_people;
DROP TABLE organization.group_members, organization.groups;
