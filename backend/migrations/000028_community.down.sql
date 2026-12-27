-- What people wrote and rated would be lost, so this only works before anybody used it.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM community.pets) OR EXISTS (SELECT 1 FROM community.adverts) OR EXISTS (SELECT 1 FROM security.helper_ratings)
        OR EXISTS (SELECT 1 FROM security.helpers WHERE listed_at IS NOT NULL) THEN
        RAISE EXCEPTION 'there are pets, adverts or ratings that the version before cannot keep';
    END IF;
END
$$;

DELETE FROM iam.role_permissions rp USING iam.permissions p WHERE p.id = rp.permission_id
    AND (p.code LIKE 'community.%' OR p.code IN ('security.helper.search', 'security.helper.rate', 'security.helper.list'));
DELETE FROM iam.permissions WHERE code LIKE 'community.%' OR code IN ('security.helper.search', 'security.helper.rate', 'security.helper.list');

DELETE FROM communications.deliveries d USING communications.notifications n WHERE n.id = d.notification_id AND n.topic = 'neighbours';
DELETE FROM communications.notifications WHERE topic = 'neighbours';
ALTER TABLE communications.notifications DROP CONSTRAINT notifications_topic_check;
ALTER TABLE communications.notifications ADD CONSTRAINT notifications_topic_check
    CHECK (topic IN ('notices', 'meetings', 'approvals', 'requests', 'gate', 'maintenance', 'bills', 'clubs', 'purchasing', 'staff', 'reports'));

DROP TABLE security.helper_ratings;
ALTER TABLE security.helpers DROP COLUMN listed_at, DROP COLUMN listed_by, DROP COLUMN shows_phone, DROP COLUMN free_times;
DROP VIEW community.current_pets, community.shown_adverts;
DROP TABLE community.advert_messages, community.advert_talks, community.advert_reports, community.advert_photos, community.adverts,
    community.pets, community.settings;
DROP SCHEMA community;
