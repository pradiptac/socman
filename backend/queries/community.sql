-- name: GetCommunitySettings :one
SELECT * FROM community.settings WHERE society_id = @society_id;

-- name: SaveCommunitySettings :exec
INSERT INTO community.settings (society_id, tenant_id, adverts_on, rules) VALUES (@society_id, @tenant_id, @adverts_on, @rules)
ON CONFLICT (society_id) DO UPDATE SET adverts_on = EXCLUDED.adverts_on, rules = EXCLUDED.rules;

-- name: ListPets :many
-- Those of the reader's homes, those that are shared, and with everything all of them.
SELECT p.id, p.unit_id, u.code AS unit_code, p.name, p.kind, p.vaccinated_on, p.vaccination_due, p.shared, p.photo_id, p.version,
    EXISTS (SELECT 1 FROM property.homes_of(@user_id::uuid) m WHERE m.unit_id = p.unit_id AND m.since = p.household_since)::boolean AS mine
FROM community.current_pets p JOIN property.units u ON u.id = p.unit_id
WHERE p.society_id = @society_id AND (@everything::boolean OR p.shared
    OR EXISTS (SELECT 1 FROM property.homes_of(@user_id::uuid) m WHERE m.unit_id = p.unit_id AND m.since = p.household_since))
ORDER BY u.code, lower(p.name), p.id LIMIT @row_limit;

-- name: GetPet :one
SELECT p.id, p.tenant_id, p.society_id, p.unit_id, p.household_since, p.name, p.shared, p.photo_id, p.vaccination_due FROM community.current_pets p WHERE p.id = @id;

-- name: CountPets :one
SELECT count(*) FROM community.current_pets WHERE unit_id = @unit_id;

-- name: AddPet :one
INSERT INTO community.pets (tenant_id, society_id, unit_id, household_since, name, kind, vaccinated_on, vaccination_due, shared, created_by)
VALUES (@tenant_id, @society_id, @unit_id, @household_since, @name, @kind, @vaccinated_on, @vaccination_due, @shared, @created_by) RETURNING id;

-- name: UpdatePet :execrows
UPDATE community.pets SET name = @name, kind = @kind, vaccinated_on = @vaccinated_on, vaccination_due = @vaccination_due, shared = @shared, version = version + 1
WHERE id = @id AND version = @version AND removed_at IS NULL;

-- name: SetPetPhoto :exec
UPDATE community.pets SET photo_id = @photo_id, version = version + 1 WHERE id = @id;

-- name: RemovePet :execrows
UPDATE community.pets SET removed_at = now() WHERE id = @id AND removed_at IS NULL;

-- name: ListAdverts :many
SELECT sqlc.embed(a), w.display_name AS author_name, COALESCE(u.code, '')::text AS unit_code,
    ARRAY(SELECT f.id FROM community.advert_photos f WHERE f.advert_id = a.id ORDER BY f.created_at, f.id LIMIT 1)::uuid[] AS photos,
    EXISTS (SELECT 1 FROM community.shown_adverts s WHERE s.id = a.id)::boolean AS shown,
    (SELECT count(DISTINCT r.unit_id) FROM community.advert_reports r WHERE r.advert_id = a.id AND r.decided_at IS NULL) AS reports
FROM community.adverts a JOIN identity.users w ON w.id = a.author_id LEFT JOIN property.units u ON u.id = a.unit_id
WHERE a.society_id = @society_id
    AND CASE @list::text WHEN 'mine' THEN a.author_id = @user_id::uuid
        -- What the office has to look at, and what it removed. Somebody else decides about one's own.
        WHEN 'reported' THEN a.author_id <> @user_id AND (a.status = 'hidden'
            OR a.status = 'open' AND EXISTS (SELECT 1 FROM community.advert_reports r WHERE r.advert_id = a.id AND r.decided_at IS NULL))
        WHEN 'removed' THEN a.status = 'removed'
        ELSE a.id IN (SELECT s.id FROM community.shown_adverts s) END
    AND (cardinality(@kinds::text[]) = 0 OR a.kind = ANY(@kinds::text[]))
    AND (@search::text = '' OR position(lower(@search::text) IN lower(a.title || ' ' || a.body)) > 0)
    AND (a.created_at, a.id) < (@before_at::timestamptz, @before_id::uuid)
ORDER BY a.created_at DESC, a.id DESC LIMIT @row_limit;

-- name: GetAdvert :one
SELECT sqlc.embed(a), w.display_name AS author_name, COALESCE(u.code, '')::text AS unit_code,
    EXISTS (SELECT 1 FROM community.shown_adverts s WHERE s.id = a.id)::boolean AS shown,
    (SELECT (now() AT TIME ZONE s.timezone)::date FROM platform.societies s WHERE s.id = a.society_id)::date AS today
FROM community.adverts a JOIN identity.users w ON w.id = a.author_id LEFT JOIN property.units u ON u.id = a.unit_id WHERE a.id = @id;

-- name: LockAdvert :one
SELECT * FROM community.adverts WHERE id = @id FOR UPDATE;

-- name: CountOpenAdverts :one
SELECT count(*) FROM community.adverts a JOIN community.shown_adverts s ON s.id = a.id WHERE a.society_id = @society_id AND a.author_id = @author_id AND NOT a.by_office;

-- name: AddAdvert :one
INSERT INTO community.adverts (tenant_id, society_id, author_id, by_office, kind, title, body, price_minor, price_per, unit_id, phone_sealed, ends_on)
VALUES (@tenant_id, @society_id, @author_id, @by_office, @kind, @title, @body, @price_minor, @price_per, @unit_id, @phone_sealed, @ends_on) RETURNING id;

-- name: UpdateAdvert :execrows
UPDATE community.adverts SET title = @title, body = @body, price_minor = @price_minor, price_per = @price_per, phone_sealed = @phone_sealed, version = version + 1
WHERE id = @id AND version = @version AND status = 'open';

-- name: SetAdvertStatus :exec
-- The phone number goes once the advert has ended.
UPDATE community.adverts SET status = @status, removed_reason = sqlc.narg('reason'), version = version + 1,
    phone_sealed = CASE WHEN @status = 'ended' THEN NULL ELSE phone_sealed END WHERE id = @id;

-- name: RenewAdvert :exec
UPDATE community.adverts SET ends_on = @ends_on, version = version + 1 WHERE id = @id;

-- name: ForgetAdvertPhone :exec
-- Once its time is over. The number of a service that the office recommends is not that of a neighbour.
UPDATE community.adverts SET phone_sealed = NULL, version = version + 1 WHERE id = @id AND ends_on = @ends_on AND phone_sealed IS NOT NULL AND NOT by_office;

-- name: OneAtATime :exec
-- Whoever counts and then adds waits here for whoever does the same for this person or home.
SELECT pg_advisory_xact_lock(hashtextextended('community:' || @id::uuid::text, 0));

-- name: OwnsUnit :one
SELECT EXISTS (SELECT 1 FROM property.unit_people WHERE society_id = @society_id AND user_id = @user_id::uuid AND unit_id = @unit_id AND owns);

-- name: FirstUnitOf :one
-- Where somebody lives, or else what they own. So those who live together count as one home.
SELECT a.unit_id FROM property.unit_people a JOIN property.units u ON u.id = a.unit_id WHERE a.society_id = @society_id AND a.user_id = @user_id::uuid ORDER BY a.owns, u.code, u.id LIMIT 1;

-- name: ListAdvertPhotos :many
SELECT * FROM community.advert_photos WHERE advert_id = @advert_id ORDER BY created_at, id;

-- name: GetAdvertPhoto :one
SELECT * FROM community.advert_photos WHERE id = @id;

-- name: AddAdvertPhoto :exec
INSERT INTO community.advert_photos (tenant_id, society_id, advert_id, file_id) VALUES (@tenant_id, @society_id, @advert_id, @file_id);

-- name: DropAdvertPhoto :exec
DELETE FROM community.advert_photos WHERE id = @id;

-- name: ReportAdvert :execrows
INSERT INTO community.advert_reports (tenant_id, society_id, advert_id, user_id, unit_id, reason, words)
VALUES (@tenant_id, @society_id, @advert_id, @user_id, @unit_id, @reason, @words) ON CONFLICT DO NOTHING;

-- name: CountAdvertReports :one
SELECT count(DISTINCT unit_id) FROM community.advert_reports WHERE advert_id = @advert_id AND decided_at IS NULL;

-- name: CountNewReporters :one
-- Homes that reported it, without those whom the office has heard before.
SELECT count(DISTINCT r.unit_id) FROM community.advert_reports r WHERE r.advert_id = @advert_id AND r.decided_at IS NULL
    AND NOT EXISTS (SELECT 1 FROM community.advert_reports d WHERE d.advert_id = r.advert_id AND d.unit_id = r.unit_id AND d.decided_at IS NOT NULL);

-- name: ListAdvertReports :many
SELECT r.reason, r.words, r.created_at, w.display_name, u.code AS unit_code, (r.decided_at IS NOT NULL)::boolean AS decided
FROM community.advert_reports r JOIN identity.users w ON w.id = r.user_id JOIN property.units u ON u.id = r.unit_id
WHERE r.advert_id = @advert_id ORDER BY r.created_at, r.id;

-- name: MyReport :one
SELECT count(*) > 0 AS reported, count(*) FILTER (WHERE decided_at IS NULL) > 0 AS waiting FROM community.advert_reports WHERE advert_id = @advert_id AND user_id = @user_id;

-- name: DecideAdvertReports :exec
UPDATE community.advert_reports SET decided_at = now() WHERE advert_id = @advert_id AND decided_at IS NULL;

-- name: OpenTalk :one
INSERT INTO community.advert_talks (tenant_id, society_id, advert_id, user_id) VALUES (@tenant_id, @society_id, @advert_id, @user_id)
ON CONFLICT (advert_id, user_id) DO UPDATE SET user_id = EXCLUDED.user_id RETURNING *;

-- name: GetTalk :one
SELECT sqlc.embed(t), a.author_id, a.title, a.status AS advert_status, w.display_name AS with_name, o.display_name AS author_name
FROM community.advert_talks t JOIN community.adverts a ON a.id = t.advert_id JOIN identity.users w ON w.id = t.user_id JOIN identity.users o ON o.id = a.author_id
WHERE t.id = @id;

-- name: LockTalk :one
SELECT * FROM community.advert_talks WHERE id = @id FOR UPDATE;

-- name: ListTalks :many
-- For the author all of them, and for anybody else their own.
SELECT t.id, w.display_name AS with_name, (t.stopped_by IS NOT NULL)::boolean AS stopped,
    (SELECT max(m.created_at) FROM community.advert_messages m WHERE m.talk_id = t.id)::timestamptz AS last_at
FROM community.advert_talks t JOIN community.adverts a ON a.id = t.advert_id JOIN identity.users w ON w.id = t.user_id
WHERE t.advert_id = @advert_id AND (a.author_id = @reader_id OR t.user_id = @reader_id) ORDER BY last_at DESC, t.id LIMIT 200;

-- name: StopTalk :execrows
UPDATE community.advert_talks SET stopped_by = @stopped_by WHERE id = @id AND stopped_by IS NULL;

-- name: CountAdvertMessages :one
SELECT count(*) FROM community.advert_messages WHERE talk_id = @talk_id;

-- name: JustWrote :one
-- Whether the last message is by the same person and only minutes old, so that the other one has just been told.
SELECT EXISTS (SELECT 1 FROM community.advert_messages m WHERE m.talk_id = @talk_id AND m.user_id = @user_id AND m.created_at > now() - interval '10 minutes'
    AND NOT EXISTS (SELECT 1 FROM community.advert_messages n WHERE n.talk_id = m.talk_id AND n.created_at > m.created_at));

-- name: AddAdvertMessage :exec
INSERT INTO community.advert_messages (tenant_id, society_id, talk_id, user_id, words) VALUES (@tenant_id, @society_id, @talk_id, @user_id, @words);

-- name: ListAdvertMessages :many
SELECT id, user_id, words, created_at FROM community.advert_messages WHERE talk_id = @talk_id ORDER BY created_at, id;
