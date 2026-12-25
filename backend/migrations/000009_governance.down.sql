DELETE FROM iam.role_permissions rp USING iam.permissions p
WHERE p.id = rp.permission_id AND p.code = 'society.committee.participate';
DELETE FROM iam.authorization_policies d USING iam.permissions p
WHERE p.id = d.permission_id AND p.code = 'society.committee.participate';
DELETE FROM iam.permissions WHERE code = 'society.committee.participate';
DROP SCHEMA organization CASCADE;
