DROP SCHEMA communications CASCADE;
DROP TABLE property.move_request_people, property.move_requests;
DROP VIEW resident.current_vehicles;
DROP TABLE resident.vehicles, resident.identity_checks, resident.consents, resident.emergency_contacts;

DELETE FROM organization.approval_requests WHERE permission = 'property.move_request.decide';
DELETE FROM iam.role_permissions rp USING iam.permissions p WHERE p.id = rp.permission_id AND p.code
    LIKE ANY ('{resident.self.%,resident.directory.%,resident.emergency_contact.%,resident.identity.%,
    resident.vehicle.%,property.move_request.%}');
DELETE FROM iam.authorization_policies d USING iam.permissions p WHERE p.id = d.permission_id AND p.code
    LIKE ANY ('{resident.self.%,resident.directory.%,resident.emergency_contact.%,resident.identity.%,
    resident.vehicle.%,property.move_request.%}');
DELETE FROM iam.permissions WHERE code
    LIKE ANY ('{resident.self.%,resident.directory.%,resident.emergency_contact.%,resident.identity.%,
    resident.vehicle.%,property.move_request.%}');

CREATE OR REPLACE VIEW property.current_access WITH (security_invoker = true) AS
WITH today AS (
    SELECT id AS society_id, (now() AT TIME ZONE timezone)::date AS day FROM platform.societies
)
SELECT r.user_id, o.tenant_id, o.society_id, o.unit_id, 'owner'::text AS relation
FROM property.ownerships o
JOIN resident.residents r ON r.id = o.resident_id AND r.user_id IS NOT NULL
JOIN today t ON t.society_id = o.society_id
WHERE o.verification_status = 'verified' AND o.valid_from <= t.day AND (o.valid_until IS NULL OR o.valid_until > t.day)
UNION
SELECT r.user_id, oc.tenant_id, oc.society_id, oc.unit_id, 'occupant'
FROM property.household_members h
JOIN property.occupancies oc ON oc.id = h.occupancy_id
JOIN resident.residents r ON r.id = h.resident_id AND r.user_id IS NOT NULL
JOIN today t ON t.society_id = oc.society_id
WHERE h.valid_from <= t.day AND (h.valid_until IS NULL OR h.valid_until > t.day)
    AND oc.valid_from <= t.day AND (oc.valid_until IS NULL OR oc.valid_until > t.day);
DROP VIEW property.current_links;
