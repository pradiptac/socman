-- The version before would let in a whole group where the names say who may come.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM security.pass_people) OR EXISTS (SELECT 1 FROM security.works) OR EXISTS (SELECT 1 FROM organization.tasks) THEN
        RAISE EXCEPTION 'there are groups, renovation work or tasks that the version before cannot keep';
    END IF;
END
$$;

DELETE FROM iam.role_permissions WHERE permission_id IN (SELECT id FROM iam.permissions WHERE code LIKE 'security.work.%' OR code LIKE 'society.task.%' OR code = 'platform.usage.view');
DELETE FROM iam.authorization_policies WHERE permission_id IN (SELECT id FROM iam.permissions WHERE code LIKE 'security.work.%' OR code LIKE 'society.task.%' OR code = 'platform.usage.view');
DELETE FROM iam.permissions WHERE code LIKE 'security.work.%' OR code LIKE 'society.task.%' OR code = 'platform.usage.view';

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
        ELSE true END;
END
$$;

DROP TABLE platform.request_failures, organization.task_notes, organization.tasks;
ALTER TABLE platform.societies DROP COLUMN logo_file_id;
ALTER TABLE organization.meetings DROP COLUMN video_url;
DROP FUNCTION security.pass_used(uuid);
DROP TRIGGER group_leaves ON security.visits;
DROP FUNCTION security.group_leaves(), security.work_goes_on(uuid, date, uuid);
DROP TABLE security.visit_people, security.pass_people, security.work_hours;
ALTER TABLE security.passes DROP COLUMN work_id;
DROP TABLE security.works;
