-- name: GetUser :one
SELECT * FROM identity.users WHERE id = @id;

-- name: GetUserByEmail :one
SELECT * FROM identity.users WHERE lower(primary_email) = lower(@email::text);

-- name: InsertUserIfNew :one
-- Returns no row when the address is already registered.
INSERT INTO identity.users (display_name, primary_email)
VALUES (@display_name, @email::text)
ON CONFLICT ((lower(primary_email))) WHERE primary_email IS NOT NULL DO NOTHING
RETURNING *;

-- name: ListInventedPeople :many
-- example.com belongs to nobody, so these are never real people.
SELECT id, display_name, primary_email::text AS email FROM identity.users
WHERE primary_email LIKE '%@example.com' AND status = 'active' ORDER BY created_at, email;

-- name: ActivateUser :exec
UPDATE identity.users
SET status = 'active', email_verified_at = COALESCE(email_verified_at, now()), updated_at = now()
WHERE id = @id AND status IN ('pending', 'active');

-- name: GetPasswordHash :one
SELECT password_hash::text FROM identity.credentials
WHERE user_id = @user_id AND credential_type = 'password';

-- name: IsPasswordStill :one
-- The lock makes a sign-in wait for a password change that is under way, and the other way round.
SELECT password_hash = @password_hash::text FROM identity.credentials
WHERE user_id = @user_id AND credential_type = 'password' FOR SHARE;

-- name: SetPassword :exec
INSERT INTO identity.credentials (user_id, credential_type, password_hash)
VALUES (@user_id, 'password', @password_hash::text)
ON CONFLICT (user_id) WHERE credential_type = 'password'
DO UPDATE SET password_hash = EXCLUDED.password_hash, last_changed_at = now();

-- name: CreateSession :one
INSERT INTO identity.sessions (user_id, access_token_hash, access_expires_at, expires_at, ip_address, user_agent)
VALUES (@user_id, @access_token_hash, now() + @access_ttl::interval, now() + @session_ttl::interval,
    @ip_address, @user_agent)
RETURNING id;

-- name: GetLiveSession :one
-- context_valid turns false as soon as the membership behind the active context ends.
SELECT s.id, s.user_id, s.expires_at, (s.last_seen_at < now() - interval '1 minute')::boolean AS seen_long_ago, s.mfa_verified_at, s.active_context, s.active_tenant_id, s.active_society_id,
    u.display_name, u.primary_email, u.language, COALESCE(c.language, 'en') AS society_language,
    COALESCE(t.name, '') AS tenant_name, COALESCE(t.status, '') AS tenant_status,
    COALESCE(c.name, '') AS society_name, c.logo_file_id, COALESCE(c.currency::text, '')::text AS currency, COALESCE(c.status, '') AS society_status,
    COALESCE(b.status, '') AS subscription_status,
    v.id AS support_id, v.expires_at AS support_until,
    EXISTS (SELECT 1 FROM identity.mfa_factors f
        WHERE f.user_id = s.user_id AND f.confirmed_at IS NOT NULL) AS mfa_enrolled,
    EXISTS (SELECT 1 FROM iam.user_contexts uc
        WHERE uc.user_id = s.user_id AND uc.kind = s.active_context
            AND uc.tenant_id IS NOT DISTINCT FROM s.active_tenant_id
            AND uc.society_id IS NOT DISTINCT FROM s.active_society_id) AS context_valid
FROM identity.sessions s
JOIN identity.users u ON u.id = s.user_id AND u.status = 'active'
LEFT JOIN platform.tenants t ON t.id = s.active_tenant_id
LEFT JOIN platform.subscriptions b ON b.tenant_id = s.active_tenant_id
LEFT JOIN platform.societies c ON c.id = s.active_society_id
LEFT JOIN platform.current_support v ON v.user_id = s.user_id AND v.society_id = s.active_society_id
WHERE s.access_token_hash = @access_token_hash AND s.revoked_at IS NULL
    AND s.access_expires_at > now() AND s.expires_at > now()
ORDER BY v.expires_at DESC NULLS LAST LIMIT 1;

-- name: TouchSession :exec
UPDATE identity.sessions SET last_seen_at = now()
WHERE id = @id AND last_seen_at < now() - interval '1 minute';

-- name: SetSessionAccessToken :exec
UPDATE identity.sessions
SET access_token_hash = @access_token_hash, access_expires_at = now() + @access_ttl::interval,
    last_seen_at = now()
WHERE id = @id;

-- name: SetSessionContext :exec
UPDATE identity.sessions
SET active_context = @kind, active_tenant_id = @tenant_id, active_society_id = @society_id
WHERE id = @id;

-- name: MarkSessionMFAVerified :exec
UPDATE identity.sessions SET mfa_verified_at = now() WHERE id = @id;

-- name: ListLiveSessions :many
SELECT id, created_at, last_seen_at, expires_at, ip_address, user_agent
FROM identity.sessions
WHERE user_id = @user_id AND revoked_at IS NULL AND expires_at > now()
ORDER BY last_seen_at DESC;

-- name: RevokeSession :execrows
UPDATE identity.sessions SET revoked_at = now(), revoke_reason = @reason::text
WHERE id = @id AND user_id = @user_id AND revoked_at IS NULL;

-- name: RevokeOtherSessions :exec
-- Pass a null keep_id to revoke them all.
UPDATE identity.sessions SET revoked_at = now(), revoke_reason = @reason::text
WHERE user_id = @user_id AND revoked_at IS NULL AND id IS DISTINCT FROM sqlc.narg('keep_id')::uuid;

-- name: CreateRefreshToken :exec
INSERT INTO identity.refresh_tokens (session_id, token_hash, expires_at)
SELECT s.id, @token_hash, LEAST(now() + @idle_ttl::interval, s.expires_at)
FROM identity.sessions s WHERE s.id = @session_id;

-- name: RetireRefreshTokens :exec
UPDATE identity.refresh_tokens SET used_at = now() WHERE session_id = @session_id AND used_at IS NULL;

-- name: LockRefreshToken :one
-- Locking the session serialises concurrent refreshes, so exactly one of them wins.
SELECT s.id AS session_id, s.user_id,
    (r.expires_at > now() AND s.expires_at > now() AND s.revoked_at IS NULL AND u.status = 'active')::boolean AS live
FROM identity.refresh_tokens r
JOIN identity.sessions s ON s.id = r.session_id
JOIN identity.users u ON u.id = s.user_id
WHERE r.token_hash = @token_hash
FOR UPDATE OF s;

-- name: ClaimRefreshToken :execrows
UPDATE identity.refresh_tokens SET used_at = now() WHERE token_hash = @token_hash AND used_at IS NULL;

-- name: RefreshTokenJustUsed :one
SELECT (used_at > now() - @grace::interval)::boolean FROM identity.refresh_tokens
WHERE token_hash = @token_hash;

-- name: GetMFAFactor :one
SELECT * FROM identity.mfa_factors WHERE user_id = @user_id FOR UPDATE;

-- name: StartMFAFactor :exec
INSERT INTO identity.mfa_factors (user_id, pending_ciphertext) VALUES (@user_id, @pending_ciphertext)
ON CONFLICT (user_id) DO UPDATE SET pending_ciphertext = EXCLUDED.pending_ciphertext;

-- name: ConfirmMFAFactor :exec
UPDATE identity.mfa_factors
SET secret_ciphertext = pending_ciphertext, pending_ciphertext = NULL, confirmed_at = now(),
    last_used_step = @step
WHERE user_id = @user_id AND pending_ciphertext IS NOT NULL;

-- name: AcceptMFAStep :execrows
-- Each time step is accepted once, which defeats replay of an observed code.
UPDATE identity.mfa_factors SET last_used_step = @step
WHERE user_id = @user_id AND last_used_step < @step;

-- name: DeleteRecoveryCodes :exec
DELETE FROM identity.recovery_codes WHERE user_id = @user_id;

-- name: AddRecoveryCode :exec
INSERT INTO identity.recovery_codes (user_id, code_hash) VALUES (@user_id, @code_hash);

-- name: UseRecoveryCode :execrows
UPDATE identity.recovery_codes SET used_at = now()
WHERE user_id = @user_id AND code_hash = @code_hash AND used_at IS NULL;

-- name: CreatePasswordLink :exec
INSERT INTO identity.password_links (user_id, purpose, token_hash, expires_at)
VALUES (@user_id, @purpose, @token_hash, now() + @ttl::interval);

-- name: IsPasswordLinkGood :one
SELECT EXISTS (
    SELECT 1 FROM identity.password_links l JOIN identity.users u ON u.id = l.user_id
    WHERE l.token_hash = @token_hash AND l.used_at IS NULL AND l.expires_at > now() AND u.status IN ('pending', 'active'));

-- name: ClaimPasswordLink :one
UPDATE identity.password_links l SET used_at = now()
FROM identity.users u
WHERE l.token_hash = @token_hash AND l.used_at IS NULL AND l.expires_at > now()
    AND u.id = l.user_id AND u.status IN ('pending', 'active')
RETURNING l.user_id;

-- name: VoidPasswordLinks :exec
UPDATE identity.password_links SET used_at = now() WHERE user_id = @user_id AND used_at IS NULL;

-- name: CountAuthAttempt :one
INSERT INTO identity.auth_throttles (key, attempts, window_ends_at)
VALUES (@key, 1, now() + @time_window::interval)
ON CONFLICT (key) DO UPDATE SET
    attempts = CASE WHEN auth_throttles.window_ends_at <= now() THEN 1 ELSE auth_throttles.attempts + 1 END,
    window_ends_at = CASE WHEN auth_throttles.window_ends_at <= now() THEN EXCLUDED.window_ends_at
        ELSE auth_throttles.window_ends_at END
RETURNING attempts, window_ends_at;

-- name: ClearAuthAttempts :exec
DELETE FROM identity.auth_throttles WHERE key = ANY(@keys::text[]);

-- name: PurgeExpiredThrottles :execrows
DELETE FROM identity.auth_throttles WHERE window_ends_at <= now();

-- name: SetUserLanguage :exec
-- Null follows the society.
UPDATE identity.users SET language = sqlc.narg('language'), updated_at = now() WHERE id = @id;

-- name: GetUserLanguage :one
SELECT identity.language_of(@id::uuid)::text;

-- name: LockAccountsOf :many
-- The accounts that somebody runs, locked so that two administrators cannot leave at the same moment.
SELECT t.id, t.name FROM platform.tenants t WHERE t.status <> 'closed'
    AND EXISTS (SELECT 1 FROM iam.role_assignments a WHERE a.user_id = @user_id AND a.tenant_id = t.id AND a.scope_type = 'tenant' AND a.status = 'active')
ORDER BY t.id FOR UPDATE;

-- name: WorksForPlatform :one
SELECT EXISTS (SELECT 1 FROM iam.role_assignments WHERE user_id = @user_id AND scope_type = 'platform' AND status <> 'revoked');

-- name: IsOnDuty :one
SELECT EXISTS (SELECT 1 FROM security.shifts WHERE user_id = @user_id AND ended_at IS NULL);

-- name: PlacesOfUser :many
-- Where somebody is known today. Without a society it is the whole account.
SELECT x.tenant_id, x.society_id, COALESCE(max(x.resident_id::text), '00000000-0000-0000-0000-000000000000')::uuid AS resident_id FROM (
    SELECT m.tenant_id, m.society_id, NULL::uuid AS resident_id FROM iam.memberships m WHERE m.user_id = @user_id AND m.status <> 'ended'
    UNION ALL SELECT r.tenant_id, r.society_id, r.id FROM resident.residents r WHERE r.user_id = @user_id
    UNION ALL SELECT e.tenant_id, e.society_id, NULL FROM hr.employees e WHERE e.user_id = @user_id
    UNION ALL SELECT c.tenant_id, c.society_id, NULL FROM procurement.vendor_contacts c WHERE c.user_id = @user_id AND c.removed_at IS NULL
) x GROUP BY x.tenant_id, x.society_id ORDER BY 1, 2;

-- name: GroupsLeftAlone :many
-- Groups that nobody else looks after.
SELECT g.id, g.tenant_id, g.society_id, g.name FROM organization.groups g JOIN organization.group_leads l ON l.group_id = g.id AND l.user_id = @user_id
WHERE g.status = 'active' AND NOT EXISTS (SELECT 1 FROM organization.group_leads o WHERE o.group_id = g.id AND o.user_id <> @user_id);

-- name: EraseSignIn :exec
-- Everything by which a person gets in or is reached. Their name stays on what they did.
WITH gone AS (
    UPDATE identity.users u SET status = 'deleted', deleted_at = now(), primary_email = NULL, primary_phone = NULL, email_verified_at = NULL, phone_verified_at = NULL, updated_at = now()
    WHERE u.id = @user_id RETURNING u.id
), keys AS (DELETE FROM identity.credentials c USING gone WHERE c.user_id = gone.id
), codes AS (DELETE FROM identity.recovery_codes c USING gone WHERE c.user_id = gone.id
), factors AS (DELETE FROM identity.mfa_factors f USING gone WHERE f.user_id = gone.id
), links AS (UPDATE identity.password_links l SET used_at = now() FROM gone WHERE l.user_id = gone.id AND l.used_at IS NULL
), sessions AS (UPDATE identity.sessions s SET revoked_at = now(), revoke_reason = 'account_deleted' FROM gone WHERE s.user_id = gone.id AND s.revoked_at IS NULL
), devices AS (DELETE FROM communications.push_devices d USING gone WHERE d.user_id = gone.id
), wishes AS (DELETE FROM communications.message_preferences m USING gone WHERE m.user_id = gone.id
), mails AS (DELETE FROM reporting.subscriptions r USING gone WHERE r.user_id = gone.id)
UPDATE communications.phones p SET number_sealed = NULL, ending = NULL, agreed_at = NULL, code_hash = NULL, code_expires_at = NULL, updated_at = now() FROM gone WHERE p.user_id = gone.id;

-- name: StopOrdersOfUser :many
-- The open orders of a person who goes, as a buyer or as a shop, with the other one who should hear of it.
UPDATE community.shop_orders o SET status = CASE WHEN o.buyer_id = @user_id THEN 'cancelled' ELSE 'declined' END,
    reason = CASE WHEN o.buyer_id <> @user_id THEN 'The shop has closed.' END, changed_at = now()
FROM community.shops x WHERE x.id = o.shop_id AND (x.owner_id = @user_id OR o.buyer_id = @user_id) AND o.status IN ('placed', 'accepted', 'ready')
RETURNING o.id, o.tenant_id, o.society_id, o.number, o.buyer_id, x.owner_id, x.name AS shop_name;

-- name: EraseFromPlaces :exec
-- Takes a person out of every society: roles, memberships, the login on their records, what neighbours see, groups, adverts, shops, blocks.
WITH roles AS (
    UPDATE iam.role_assignments a SET status = 'revoked', revoked_at = now(), revoked_by = @user_id WHERE a.user_id = @user_id AND a.status <> 'revoked'
), members AS (UPDATE iam.memberships m SET status = 'ended', valid_until = GREATEST(now(), m.valid_from + interval '1 microsecond') WHERE m.user_id = @user_id AND m.status <> 'ended'
), hidden AS (UPDATE resident.consents c SET withdrawn_at = now() FROM resident.residents r WHERE r.id = c.resident_id AND r.user_id = @user_id AND c.withdrawn_at IS NULL
), residents AS (UPDATE resident.residents r SET user_id = NULL, version = r.version + 1, updated_at = now() WHERE r.user_id = @user_id
), staff AS (UPDATE hr.employees e SET user_id = NULL, version = e.version + 1 WHERE e.user_id = @user_id
), contacts AS (UPDATE procurement.vendor_contacts c SET user_id = NULL WHERE c.user_id = @user_id
), groups AS (DELETE FROM organization.group_members g WHERE g.user_id = @user_id
), talks AS (UPDATE community.advert_talks t SET stopped_by = @user_id FROM community.adverts a WHERE a.id = t.advert_id AND t.stopped_by IS NULL AND (t.user_id = @user_id OR a.author_id = @user_id AND NOT a.by_office)
), shops AS (UPDATE community.shops x SET status = 'closed', removed_reason = NULL, version = x.version + 1 WHERE x.owner_id = @user_id AND x.status <> 'closed'
), blocks AS (DELETE FROM community.blocks b WHERE b.user_id = @user_id OR b.blocked_id = @user_id)
UPDATE community.adverts a SET status = 'ended', phone_sealed = NULL, version = a.version + 1 WHERE a.author_id = @user_id AND NOT a.by_office AND a.status IN ('open', 'hidden');

-- name: GetStartPage :one
SELECT parts, hidden FROM identity.start_pages WHERE user_id = @user_id AND society_id = @society_id;

-- name: SaveStartPage :exec
INSERT INTO identity.start_pages (user_id, society_id, tenant_id, parts, hidden) VALUES (@user_id, @society_id, @tenant_id, @parts, @hidden)
ON CONFLICT (user_id, society_id) DO UPDATE SET parts = EXCLUDED.parts, hidden = EXCLUDED.hidden;
