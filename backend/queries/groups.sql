-- name: ListGroups :many
SELECT g.id, g.name, g.description, g.building_id, COALESCE(b.name, '')::text AS building_name, g.asks_first, g.status,
    (SELECT count(DISTINCT x.user_id) FROM organization.group_people x WHERE x.group_id = g.id) AS people,
    EXISTS (SELECT 1 FROM organization.group_people x WHERE x.group_id = g.id AND x.user_id = @user_id::uuid) AS member,
    COALESCE(m.status = 'asked', false)::boolean AS asked, EXISTS (SELECT 1 FROM organization.group_leads l WHERE l.group_id = g.id AND l.user_id = @user_id::uuid) AS leads,
    ARRAY(SELECT w.display_name FROM organization.group_leads l JOIN identity.users w ON w.id = l.user_id
        WHERE l.group_id = g.id ORDER BY lower(w.display_name))::text[] AS lead_names
FROM organization.groups g LEFT JOIN property.buildings b ON b.id = g.building_id
LEFT JOIN organization.group_members m ON m.group_id = g.id AND m.user_id = @user_id::uuid
WHERE g.society_id = @society_id AND (g.status = 'active' OR @closed_too::boolean)
ORDER BY g.status, lower(g.name), g.id;

-- name: GetGroup :one
SELECT sqlc.embed(g), COALESCE(b.name, '')::text AS building_name,
    (SELECT count(DISTINCT x.user_id) FROM organization.group_people x WHERE x.group_id = g.id) AS people,
    EXISTS (SELECT 1 FROM organization.group_people x WHERE x.group_id = g.id AND x.user_id = @user_id::uuid) AS member,
    COALESCE((SELECT m.status = 'asked' FROM organization.group_members m WHERE m.group_id = g.id AND m.user_id = @user_id::uuid), false)::boolean AS asked,
    ARRAY(SELECT m.user_id FROM organization.group_leads m WHERE m.group_id = g.id)::uuid[] AS leads
FROM organization.groups g LEFT JOIN property.buildings b ON b.id = g.building_id WHERE g.id = @id;

-- name: LockGroup :one
SELECT * FROM organization.groups WHERE id = @id FOR UPDATE;

-- name: AddGroup :one
INSERT INTO organization.groups (tenant_id, society_id, name, description, building_id, asks_first, created_by)
VALUES (@tenant_id, @society_id, @name, @description, @building_id, @asks_first, @created_by) RETURNING id;

-- name: UpdateGroup :execrows
UPDATE organization.groups SET name = @name, description = @description, asks_first = @asks_first, status = @status, version = version + 1 WHERE id = @id AND version = @version;

-- name: ListGroupMembers :many
-- Everyone who belongs to it, asked to or looks after it, with their units. MemberID is empty for those of a building.
WITH people AS (
    SELECT x.user_id FROM organization.group_people x WHERE x.group_id = @group_id
    UNION SELECT l.user_id FROM organization.group_leads l WHERE l.group_id = @group_id
    UNION SELECT m.user_id FROM organization.group_members m WHERE m.group_id = @group_id AND m.status = 'asked'
)
SELECT p.user_id, w.display_name, m.id AS member_id, COALESCE(m.status = 'asked', false)::boolean AS asked, COALESCE(m.leads, false)::boolean AS leads,
    ARRAY(SELECT DISTINCT u.code FROM property.unit_people a JOIN property.units u ON u.id = a.unit_id WHERE a.user_id = p.user_id AND a.society_id = @society_id ORDER BY 1)::text[] AS units
FROM people p JOIN identity.users w ON w.id = p.user_id
LEFT JOIN organization.group_members m ON m.group_id = @group_id AND m.user_id = p.user_id
ORDER BY COALESCE(m.status = 'asked', false) DESC, COALESCE(m.leads, false) DESC, lower(w.display_name), p.user_id LIMIT @row_limit;

-- name: GetGroupMember :one
SELECT sqlc.embed(m), w.display_name FROM organization.group_members m JOIN identity.users w ON w.id = m.user_id WHERE m.id = @id;

-- name: SaveGroupMember :one
-- Joining twice changes nothing.
INSERT INTO organization.group_members (tenant_id, society_id, group_id, user_id, status, leads) VALUES (@tenant_id, @society_id, @group_id, @user_id, @status, @leads)
ON CONFLICT (group_id, user_id) DO UPDATE SET status = CASE WHEN EXCLUDED.status = 'member' THEN 'member' ELSE group_members.status END, leads = group_members.leads OR EXCLUDED.leads
RETURNING *;

-- name: AcceptGroupMember :execrows
UPDATE organization.group_members SET status = 'member' WHERE id = @id AND status = 'asked';

-- name: AcceptEveryoneAsked :many
UPDATE organization.group_members SET status = 'member' WHERE group_id = @group_id AND status = 'asked' RETURNING user_id;

-- name: StopLeading :exec
UPDATE organization.group_members SET leads = false WHERE id = @id;

-- name: RemoveGroupMember :execrows
DELETE FROM organization.group_members WHERE group_id = @group_id AND user_id = @user_id;

-- name: LivesHere :one
-- Whether a person owns or lives in a unit of the society today.
SELECT EXISTS (SELECT 1 FROM property.unit_people a WHERE a.society_id = @society_id AND a.user_id = @user_id::uuid);

-- name: FindUnitPeople :many
-- People with a login who own or live in a unit, by a part of their name or unit.
SELECT w.id, w.display_name, string_agg(DISTINCT u.code, ', ')::text AS units
FROM property.unit_people a JOIN identity.users w ON w.id = a.user_id JOIN property.units u ON u.id = a.unit_id
WHERE a.society_id = @society_id AND (position(lower(@words::text) IN lower(w.display_name)) > 0 OR lower(u.code) LIKE lower(@words::text) || '%')
GROUP BY w.id ORDER BY lower(w.display_name), w.id LIMIT 20;

-- name: BuildingIsHere :one
SELECT EXISTS (SELECT 1 FROM property.buildings WHERE id = @id AND society_id = @society_id);

-- name: AddGroupNotice :one
INSERT INTO organization.notices (tenant_id, society_id, category, title, body, needs_acknowledgement, group_id, by_lead, created_by)
VALUES (@tenant_id, @society_id, 'general', @title, @body, false, @group_id, @by_lead, @created_by) RETURNING id;

-- name: ListGroupNotices :many
SELECT id, title, published_at FROM organization.notices n WHERE group_id = @group_id AND status = 'published'
    AND NOT (n.by_lead AND EXISTS (SELECT 1 FROM community.blocks b WHERE b.society_id = n.society_id AND b.user_id = @reader_id AND b.blocked_id = n.created_by))
ORDER BY published_at DESC, id LIMIT 20;
