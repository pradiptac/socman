-- name: ListPolls :many
-- Without All, those that the reader can or could answer, and those of groups that they look after.
SELECT sqlc.embed(p), COALESCE(g.name, '')::text AS group_name,
    (SELECT count(*) FROM poll.participations x WHERE x.poll_id = p.id) AS answered,
    CASE WHEN p.counts = 'home' THEN EXISTS (SELECT 1 FROM poll.voters v WHERE v.poll_id = p.id AND v.user_id = @user_id::uuid
            AND NOT EXISTS (SELECT 1 FROM poll.participations x WHERE x.poll_id = p.id AND x.unit_id = v.unit_id))
        ELSE EXISTS (SELECT 1 FROM poll.voters v WHERE v.poll_id = p.id AND v.user_id = @user_id::uuid)
            AND NOT EXISTS (SELECT 1 FROM poll.participations x WHERE x.poll_id = p.id AND x.user_id = @user_id::uuid) END::boolean AS waits_for_reader
FROM poll.polls p LEFT JOIN organization.groups g ON g.id = p.group_id
WHERE p.society_id = @society_id AND (sqlc.narg('group_id')::uuid IS NULL OR p.group_id = sqlc.narg('group_id')::uuid)
    AND (@everything::boolean
        OR EXISTS (SELECT 1 FROM organization.group_leads m WHERE m.group_id = p.group_id AND m.user_id = @user_id::uuid)
        OR p.opened_at IS NOT NULL AND (EXISTS (SELECT 1 FROM poll.voters v WHERE v.poll_id = p.id AND v.user_id = @user_id::uuid)
            OR EXISTS (SELECT 1 FROM poll.participations x WHERE x.poll_id = p.id AND x.user_id = @user_id::uuid)))
ORDER BY p.status = 'open' DESC, p.status = 'draft' DESC, p.created_at DESC, p.id LIMIT @row_limit;

-- name: GetPoll :one
SELECT sqlc.embed(p), COALESCE(g.name, '')::text AS group_name, u.display_name AS created_by_name,
    (SELECT count(*) FROM poll.participations x WHERE x.poll_id = p.id) AS answered,
    ARRAY(SELECT m.user_id FROM organization.group_leads m WHERE m.group_id = p.group_id)::uuid[] AS leads,
    (EXISTS (SELECT 1 FROM poll.voters v WHERE v.poll_id = p.id AND v.user_id = @user_id::uuid)
        OR EXISTS (SELECT 1 FROM poll.participations x WHERE x.poll_id = p.id AND x.user_id = @user_id::uuid))::boolean AS for_reader
FROM poll.polls p LEFT JOIN organization.groups g ON g.id = p.group_id JOIN identity.users u ON u.id = p.created_by
WHERE p.id = @id;

-- name: LockPoll :one
SELECT * FROM poll.polls WHERE id = @id FOR UPDATE;

-- name: HoldPoll :one
-- It cannot close while an answer is being written. Many can answer at the same time.
SELECT * FROM poll.polls WHERE id = @id FOR SHARE;

-- name: AddPoll :one
INSERT INTO poll.polls (tenant_id, society_id, group_id, title, description, voters, counts, secret, last_day, created_by)
VALUES (@tenant_id, @society_id, @group_id, @title, @description, @voters, @counts, @secret, @last_day, @created_by) RETURNING id;

-- name: UpdatePoll :execrows
UPDATE poll.polls SET title = @title, description = @description, voters = @voters, counts = @counts, secret = @secret, last_day = @last_day, version = version + 1
WHERE id = @id AND status = 'draft' AND version = @version;

-- name: ClearPollOptions :exec
DELETE FROM poll.options o USING poll.questions q WHERE q.id = o.question_id AND q.poll_id = @poll_id;

-- name: ClearPollQuestions :exec
DELETE FROM poll.questions WHERE poll_id = @poll_id;

-- name: AddPollQuestion :one
INSERT INTO poll.questions (tenant_id, society_id, poll_id, position, kind, wording, required, max_choices)
VALUES (@tenant_id, @society_id, @poll_id, @position, @kind, @wording, @required, @max_choices) RETURNING id;

-- name: AddPollOption :exec
INSERT INTO poll.options (tenant_id, society_id, question_id, position, wording) VALUES (@tenant_id, @society_id, @question_id, @position, @wording);

-- name: ListPollQuestions :many
SELECT * FROM poll.questions WHERE poll_id = @poll_id ORDER BY position;

-- name: ListPollOptions :many
-- Votes count only once the poll is closed.
SELECT o.id, o.question_id, o.wording, CASE WHEN p.status = 'closed' THEN (SELECT count(*) FROM poll.answers a WHERE a.option_id = o.id AND a.question_id = q.id) ELSE 0 END::bigint AS votes
FROM poll.options o JOIN poll.questions q ON q.id = o.question_id JOIN poll.polls p ON p.id = q.poll_id
WHERE q.poll_id = @poll_id ORDER BY q.position, o.position;

-- name: ListPollRatings :many
SELECT a.question_id, a.rating::smallint AS rating, count(*) AS votes FROM poll.answers a
WHERE a.poll_id = @poll_id AND a.rating IS NOT NULL GROUP BY a.question_id, a.rating;

-- name: ListPollWords :many
-- In the order of the alphabet, so that the order does not show who was first.
SELECT a.question_id, a.words::text AS words FROM poll.answers a WHERE a.poll_id = @poll_id AND a.words IS NOT NULL ORDER BY a.question_id, lower(a.words);

-- name: CountPollAnswers :many
-- How many answered each question.
SELECT a.question_id, count(DISTINCT a.ballot_id) AS ballots FROM poll.answers a WHERE a.poll_id = @poll_id GROUP BY a.question_id;

-- name: CountPollVoters :one
-- Whoever answered and has left since could answer too.
SELECT count(DISTINCT v.unit_id) AS homes, count(DISTINCT v.user_id) AS people FROM (
    SELECT d.unit_id, d.user_id FROM poll.voters d WHERE d.poll_id = @poll_id
    UNION ALL SELECT x.unit_id, x.user_id FROM poll.participations x WHERE x.poll_id = @poll_id) v;

-- name: OpenPoll :execrows
UPDATE poll.polls SET status = 'open', opened_at = now(), closes_at = @closes_at::timestamptz, version = version + 1 WHERE id = @id AND status = 'draft';

-- name: ExtendPoll :execrows
UPDATE poll.polls SET last_day = @last_day, closes_at = @closes_at::timestamptz, version = version + 1 WHERE id = @id AND status = 'open' AND closes_at > now();

-- name: WithdrawPoll :execrows
UPDATE poll.polls SET status = 'withdrawn', withdrawn_reason = @reason::text, version = version + 1 WHERE id = @id AND status IN ('draft', 'open');

-- name: ClosePoll :execrows
UPDATE poll.polls SET status = 'closed', could_answer = @could_answer::integer, version = version + 1 WHERE id = @id AND status = 'open' AND closes_at <= now();

-- name: ShuffleBallots :exec
-- From now on nothing in the database leads from a person to a secret answer.
SELECT poll.shuffle(@poll_id::uuid);

-- name: ListPollHomes :many
-- The homes for which somebody can answer, and who did.
SELECT v.unit_id, u.code, x.id AS participation_id, x.user_id AS answered_by, w.display_name AS answered_by_name
FROM (SELECT DISTINCT d.unit_id FROM poll.voters d WHERE d.poll_id = @poll_id AND d.user_id = @user_id::uuid) v
JOIN property.units u ON u.id = v.unit_id
LEFT JOIN poll.participations x ON x.poll_id = @poll_id AND x.unit_id = v.unit_id
LEFT JOIN identity.users w ON w.id = x.user_id
ORDER BY u.code, u.id;

-- name: GetPollPart :one
SELECT * FROM poll.participations WHERE poll_id = @poll_id AND user_id = @user_id AND unit_id IS NULL;

-- name: ListBallotAnswers :many
SELECT a.question_id, a.option_id, a.rating, a.words FROM poll.answers a JOIN poll.ballots b ON b.id = a.ballot_id WHERE b.participation_id = @participation_id::uuid;

-- name: MayAnswerPoll :one
SELECT EXISTS (SELECT 1 FROM poll.voters v WHERE v.poll_id = @poll_id AND v.user_id = @user_id::uuid
    AND (sqlc.narg('unit_id')::uuid IS NULL OR v.unit_id = sqlc.narg('unit_id')::uuid));

-- name: AddParticipation :execrows
INSERT INTO poll.participations (tenant_id, society_id, poll_id, unit_id, user_id) VALUES (@tenant_id, @society_id, @poll_id, @unit_id, @user_id) ON CONFLICT DO NOTHING;

-- name: LockParticipation :one
SELECT * FROM poll.participations WHERE poll_id = @poll_id AND (unit_id = sqlc.narg('unit_id')::uuid OR sqlc.narg('unit_id')::uuid IS NULL AND unit_id IS NULL AND user_id = @user_id) FOR UPDATE;

-- name: SetParticipant :exec
UPDATE poll.participations SET user_id = @user_id WHERE id = @id;

-- name: DropBallot :execrows
DELETE FROM poll.ballots WHERE poll_id = @poll_id AND (participation_id = sqlc.narg('participation_id')::uuid OR voter_key = sqlc.narg('voter_key')::bytea);

-- name: AddBallot :one
INSERT INTO poll.ballots (tenant_id, society_id, poll_id, participation_id, voter_key) VALUES (@tenant_id, @society_id, @poll_id, @participation_id, @voter_key) RETURNING id;

-- name: AddAnswer :exec
INSERT INTO poll.answers (tenant_id, society_id, poll_id, ballot_id, question_id, option_id, rating, words)
VALUES (@tenant_id, @society_id, @poll_id, @ballot_id, @question_id, @option_id, @rating, @words);

-- name: ListPollVoters :many
-- Whom to tell: everyone who may answer, or only those whose answer is missing.
SELECT DISTINCT v.user_id::uuid AS user_id FROM poll.voters v JOIN poll.polls p ON p.id = v.poll_id
WHERE v.poll_id = @poll_id AND (NOT @missing::boolean OR NOT EXISTS (SELECT 1 FROM poll.participations x WHERE x.poll_id = v.poll_id
    AND CASE WHEN p.counts = 'home' THEN x.unit_id = v.unit_id ELSE x.user_id = v.user_id END))
UNION
SELECT x.user_id FROM poll.participations x WHERE x.poll_id = @poll_id AND NOT @missing::boolean;

-- name: ListNamedAnswers :many
-- Who said what, for a poll that is not secret.
SELECT x.id, u.code AS unit_code, w.display_name, a.question_id, COALESCE(o.wording, a.words, a.rating::text)::text AS answer
FROM poll.participations x JOIN poll.polls p ON p.id = x.poll_id AND NOT p.secret AND p.status = 'closed'
JOIN identity.users w ON w.id = x.user_id LEFT JOIN property.units u ON u.id = x.unit_id
JOIN poll.ballots b ON b.participation_id = x.id JOIN poll.answers a ON a.ballot_id = b.id
JOIN poll.questions q ON q.id = a.question_id LEFT JOIN poll.options o ON o.id = a.option_id
WHERE x.poll_id = @poll_id
ORDER BY u.code, lower(w.display_name), x.id, q.position, o.position;
