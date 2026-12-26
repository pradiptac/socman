DELETE FROM iam.role_permissions rp USING iam.permissions p WHERE p.id = rp.permission_id AND p.code IN (
    'security.emergency.view', 'security.emergency.raise', 'security.emergency.answer', 'security.settings.view', 'security.settings.manage',
    'security.parcel.claim', 'security.child_alert.manage', 'security.material.view', 'security.material.approve', 'security.material.record',
    'security.patrol.walk', 'security.patrol.view', 'security.patrol.manage', 'property.parking.view', 'property.parking.manage');
DELETE FROM iam.permissions WHERE code IN (
    'security.emergency.view', 'security.emergency.raise', 'security.emergency.answer', 'security.settings.view', 'security.settings.manage',
    'security.parcel.claim', 'security.child_alert.manage', 'security.material.view', 'security.material.approve', 'security.material.record',
    'security.patrol.walk', 'security.patrol.view', 'security.patrol.manage', 'property.parking.view', 'property.parking.manage');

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

DROP TABLE security.patrol_misses, security.patrol_scans, security.patrol_rounds, security.patrol_points, security.patrol_routes,
    security.material_passes, security.child_exits, security.child_alerts, security.emergency_messages, security.emergency_updates,
    security.emergencies, security.emergency_numbers, security.settings;

ALTER TABLE security.parcels DROP COLUMN code_hash, DROP COLUMN wrong_codes;

-- The visits themselves stay, in the words that were there before.
ALTER TABLE security.gate_events DISABLE TRIGGER USER;
DELETE FROM security.gate_events WHERE kind = 'checked';
ALTER TABLE security.gate_events ENABLE TRIGGER USER;
ALTER TABLE security.gate_events
    DROP CONSTRAINT gate_events_kind_check,
    ADD CONSTRAINT gate_events_kind_check CHECK (kind IN ('asked', 'approved', 'denied', 'entered', 'left', 'turned_away', 'refused'));

DROP INDEX security.visits_inside_unnoticed, security.visits_one_per_place;
ALTER TABLE security.visits DROP CONSTRAINT visits_to_society, DROP CONSTRAINT visits_kind_check, DROP CONSTRAINT visits_purpose_check;
UPDATE security.visits SET kind = 'override' WHERE kind = 'society';
UPDATE security.visits SET purpose = 'other' WHERE purpose IN ('water', 'waste', 'school_bus', 'office');
ALTER TABLE security.visits
    DROP COLUMN overnight, DROP COLUMN long_stay_told_at, DROP COLUMN parking_place_id,
    ADD CONSTRAINT visits_kind_check CHECK (kind IN ('pass', 'walk_in', 'helper', 'override')),
    ADD CONSTRAINT visits_purpose_check CHECK (purpose IN ('guest', 'delivery', 'service', 'helper', 'emergency', 'other'));
ALTER TABLE security.passes DROP COLUMN overnight;
ALTER TABLE security.gates DROP COLUMN building_id;

DROP TABLE property.parking_places;
ALTER TABLE resident.emergency_contacts DROP COLUMN tell_by_sms, DROP CONSTRAINT emergency_contacts_in_society;
