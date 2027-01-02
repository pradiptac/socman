-- name: GetPlaceSettings :one
SELECT * FROM amenity.settings WHERE society_id = @society_id;

-- name: SavePlaceSettings :execrows
INSERT INTO amenity.settings (tenant_id, society_id, block_late_dues, block_after_days, pause_since, pause_after, pause_within_days, pause_days)
VALUES (@tenant_id, @society_id, @block_late_dues, @block_after_days, CASE WHEN @pause_on::boolean THEN now() END, @pause_after, @pause_within_days, @pause_days)
ON CONFLICT (society_id) DO UPDATE SET block_late_dues = EXCLUDED.block_late_dues, block_after_days = EXCLUDED.block_after_days,
    pause_since = CASE WHEN @pause_on::boolean THEN COALESCE(settings.pause_since, now()) END, pause_after = EXCLUDED.pause_after,
    pause_within_days = EXCLUDED.pause_within_days, pause_days = EXCLUDED.pause_days, version = settings.version + 1
WHERE settings.version = @version;

-- name: ListPlaceIncome :many
-- What the price of a place can count as, for people who do not see the accounts.
SELECT a.id, a.name, a.book_id FROM finance.accounts a JOIN finance.books b ON b.id = a.book_id
WHERE b.society_id = @society_id AND b.club_id IS NULL AND a.type = 'income' AND a.purpose IS NULL AND a.status = 'active' ORDER BY a.code;

-- name: ListPlaces :many
SELECT * FROM amenity.places WHERE society_id = @society_id AND (@with_closed::boolean OR status = 'active') ORDER BY status, lower(name);

-- name: GetPlace :one
SELECT * FROM amenity.places WHERE id = @id;

-- name: LockPlace :one
-- Whoever takes a time of a place holds its row, so that two people never do so at once.
SELECT * FROM amenity.places WHERE id = @id FOR UPDATE;

-- name: CreatePlace :one
INSERT INTO amenity.places (tenant_id, society_id, name, description, rules, slot_minutes, max_slots, gap_minutes, bookings_at_once, max_people,
    price_minor, book_id, account_id, deposit_minor, needs_approval, book_ahead_days, max_per_month, group_id, can_repeat, free_cancel_hours, keep_percent, check_in)
VALUES (@tenant_id, @society_id, @name, @description, @rules, @slot_minutes, @max_slots, @gap_minutes, @bookings_at_once, @max_people,
    @price_minor, @book_id, @account_id, @deposit_minor, @needs_approval, @book_ahead_days, @max_per_month, @group_id, @can_repeat, @free_cancel_hours, @keep_percent, @check_in)
RETURNING id;

-- name: UpdatePlace :execrows
UPDATE amenity.places SET name = @name, description = @description, rules = @rules, slot_minutes = @slot_minutes, max_slots = @max_slots,
    gap_minutes = @gap_minutes, bookings_at_once = @bookings_at_once, max_people = @max_people, price_minor = @price_minor, book_id = @book_id,
    account_id = @account_id, deposit_minor = @deposit_minor, needs_approval = @needs_approval, book_ahead_days = @book_ahead_days,
    max_per_month = @max_per_month, group_id = @group_id, can_repeat = @can_repeat, free_cancel_hours = @free_cancel_hours, keep_percent = @keep_percent,
    check_in = @check_in, status = @status, version = version + 1
WHERE id = @id AND version = @version;

-- name: ListPlaceHours :many
SELECT * FROM amenity.hours WHERE place_id = ANY(@place_ids::uuid[]) ORDER BY place_id, weekday, opens;

-- name: ListPlacePrices :many
SELECT * FROM amenity.prices WHERE place_id = ANY(@place_ids::uuid[]) ORDER BY place_id, position;

-- name: ListPlaceExtras :many
SELECT * FROM amenity.extras WHERE place_id = ANY(@place_ids::uuid[]) ORDER BY place_id, position;

-- name: ClearPlaceHours :exec
DELETE FROM amenity.hours WHERE place_id = @place_id;

-- name: ClearPlacePrices :exec
DELETE FROM amenity.prices WHERE place_id = @place_id;

-- name: ClearPlaceExtras :exec
DELETE FROM amenity.extras WHERE place_id = @place_id;

-- name: AddPlaceHours :exec
INSERT INTO amenity.hours (tenant_id, society_id, place_id, weekday, opens, closes)
SELECT p.tenant_id, p.society_id, p.id, @weekday, @opens, @closes FROM amenity.places p WHERE p.id = @place_id;

-- name: AddPlacePrice :exec
INSERT INTO amenity.prices (tenant_id, society_id, place_id, position, name, weekdays, from_minute, until_minute, price_minor)
SELECT p.tenant_id, p.society_id, p.id, @position, @name, @weekdays, @from_minute, @until_minute, @price_minor FROM amenity.places p WHERE p.id = @place_id;

-- name: AddPlaceExtra :exec
INSERT INTO amenity.extras (tenant_id, society_id, place_id, position, name, price_minor, max_quantity)
SELECT p.tenant_id, p.society_id, p.id, @position, @name, @price_minor, @max_quantity FROM amenity.places p WHERE p.id = @place_id;

-- name: ListPlaceClosures :many
SELECT * FROM amenity.closures WHERE place_id = ANY(@place_ids::uuid[]) AND removed_at IS NULL AND ends_at > @after::timestamptz ORDER BY starts_at;

-- name: AddPlaceClosure :one
INSERT INTO amenity.closures (tenant_id, society_id, place_id, starts_at, ends_at, reason, created_by)
SELECT p.tenant_id, p.society_id, p.id, @starts_at, @ends_at, @reason, @created_by FROM amenity.places p WHERE p.id = @place_id RETURNING id;

-- name: GetPlaceClosure :one
SELECT * FROM amenity.closures WHERE id = @id AND removed_at IS NULL;

-- name: RemovePlaceClosure :exec
UPDATE amenity.closures SET removed_at = now() WHERE id = @id;

-- name: ListTakenTimes :many
-- What is taken in some time, without who has it. Yours is true for the reader's own household.
SELECT b.spot, b.starts_at, b.free_from, EXISTS (SELECT 1 FROM amenity.booking_owners o WHERE o.booking_id = b.id AND o.user_id = @user_id::uuid) AS yours
FROM amenity.bookings b
WHERE b.place_id = @place_id AND b.status IN ('requested', 'booked') AND tstzrange(b.starts_at, b.free_from) && tstzrange(@from_time::timestamptz, @until_time::timestamptz);

-- name: ListTakenSpots :many
SELECT DISTINCT b.spot FROM amenity.bookings b
WHERE b.place_id = @place_id AND b.status IN ('requested', 'booked') AND tstzrange(b.starts_at, b.free_from) && tstzrange(@from_time::timestamptz, @until_time::timestamptz);

-- name: CountPlaceBookings :one
-- What a home has in some time, normally a month.
SELECT count(*) FROM amenity.bookings b
WHERE b.place_id = @place_id AND b.unit_id = @unit_id AND b.status IN ('requested', 'booked') AND b.starts_at >= @from_time::timestamptz AND b.starts_at < @until_time::timestamptz;

-- name: IsUnitLate :one
SELECT EXISTS (SELECT 1 FROM finance.late_units l WHERE l.unit_id = @unit_id AND l.since < @before::date);

-- name: AddPlaceBooking :one
INSERT INTO amenity.bookings (tenant_id, society_id, place_id, unit_id, household_since, spot, starts_at, ends_at, free_from, people, purpose, status,
    price_minor, deposit_minor, free_cancel_hours, keep_percent, charge_minor, book_id, account_id, series_id, created_by)
VALUES (@tenant_id, @society_id, @place_id, @unit_id, @household_since, @spot, @starts_at, @ends_at, @free_from, @people, @purpose, @status,
    @price_minor, @deposit_minor, @free_cancel_hours, @keep_percent, @charge_minor, @book_id, @account_id, @series_id, @created_by) RETURNING *;

-- name: AddPlaceBookingItem :exec
INSERT INTO amenity.booking_items (tenant_id, society_id, booking_id, position, description, quantity, amount_minor, extra)
VALUES (@tenant_id, @society_id, @booking_id, @position, @description, @quantity, @amount_minor, @extra);

-- name: AddPlaceBookingEvent :exec
INSERT INTO amenity.booking_events (tenant_id, society_id, booking_id, kind, reason, kept_minor, by_user)
VALUES (@tenant_id, @society_id, @booking_id, @kind, @reason, @kept_minor, @by_user);

-- name: GetPlaceBooking :one
SELECT sqlc.embed(b), sqlc.embed(p), u.code AS unit_code, c.display_name AS created_by_name,
    ARRAY(SELECT o.user_id FROM amenity.booking_owners o WHERE o.booking_id = b.id)::uuid[] AS owners,
    x.invoice_id, x.invoice_number, x.invoice_label, d.deposit_id, d.number AS deposit_number, d.held_minor
FROM amenity.bookings b JOIN amenity.places p ON p.id = b.place_id JOIN property.units u ON u.id = b.unit_id JOIN identity.users c ON c.id = b.created_by
LEFT JOIN finance.billed_bookings x ON x.booking_id = b.id LEFT JOIN finance.booking_deposits d ON d.booking_id = b.id
WHERE b.id = @id;

-- name: LockPlaceBooking :one
SELECT * FROM amenity.bookings WHERE id = @id FOR UPDATE;

-- name: IsBookingBilled :one
SELECT EXISTS (SELECT 1 FROM finance.billed_bookings WHERE booking_id = @booking_id::uuid);

-- name: MovePlaceBooking :execrows
-- What was said about who came goes when it does not count any more.
UPDATE amenity.bookings SET status = @to_status, charge_minor = @charge_minor,
    came = CASE WHEN @to_status = 'booked' THEN came END, came_by = CASE WHEN @to_status = 'booked' THEN came_by END,
    missed_at = CASE WHEN came IS NULL THEN missed_at END
WHERE id = @id AND status = ANY(@from_statuses::text[]);

-- name: ListPlaceBookingItems :many
SELECT * FROM amenity.booking_items WHERE booking_id = @booking_id ORDER BY position;

-- name: ListPlaceBookingEvents :many
SELECT e.*, u.display_name FROM amenity.booking_events e LEFT JOIN identity.users u ON u.id = e.by_user WHERE e.booking_id = @booking_id ORDER BY e.created_at, e.id;

-- name: ListSeriesBookings :many
SELECT id, starts_at, ends_at, status FROM amenity.bookings WHERE series_id = @series_id::uuid ORDER BY starts_at, id;

-- name: ListPlaceBookings :many
-- In the order of time. Without OnlyFor it is everything, for those who look after the places.
SELECT b.id, b.place_id, p.name AS place_name, u.code AS unit_code, b.starts_at, b.ends_at, b.people, b.status, b.price_minor, b.charge_minor, b.deposit_minor,
    b.series_id, b.came, x.invoice_id, d.held_minor
FROM amenity.bookings b JOIN amenity.places p ON p.id = b.place_id JOIN property.units u ON u.id = b.unit_id
LEFT JOIN finance.billed_bookings x ON x.booking_id = b.id LEFT JOIN finance.booking_deposits d ON d.booking_id = b.id
WHERE b.society_id = @society_id AND b.ends_at > @from_time::timestamptz AND b.starts_at < @until_time::timestamptz
    AND (sqlc.narg('place_id')::uuid IS NULL OR b.place_id = sqlc.narg('place_id')::uuid)
    AND (NOT @waiting::boolean OR b.status = 'requested')
    AND (@ended::boolean OR b.status IN ('requested', 'booked'))
    AND (sqlc.narg('only_for')::uuid IS NULL OR b.id = ANY(ARRAY(SELECT o.booking_id FROM amenity.booking_owners o WHERE o.user_id = sqlc.narg('only_for')::uuid)))
ORDER BY b.starts_at, p.name, b.id LIMIT @row_limit;

-- name: ListPlaceBookingsBetween :many
-- What is taken in a time that shall be closed, and has not begun.
SELECT id FROM amenity.bookings WHERE place_id = @place_id AND status IN ('requested', 'booked') AND starts_at < @until_time::timestamptz AND ends_at > @from_time::timestamptz
    AND starts_at > now() ORDER BY id;

-- name: PlaceIsBooked :one
SELECT EXISTS (SELECT 1 FROM amenity.bookings WHERE place_id = @place_id AND status IN ('requested', 'booked') AND ends_at > now());

-- name: LockBookingsToBill :exec
-- Nobody cancels them while they are put on a bill.
SELECT id FROM amenity.bookings WHERE book_id = @book_id AND charge_minor > 0 AND (status = 'cancelled' OR starts_at <= now()) ORDER BY id FOR SHARE;

-- name: ListBookingsToBill :many
-- Units that are not in use get no bill.
SELECT c.* FROM amenity.charges c JOIN property.units u ON u.id = c.unit_id AND u.status = 'active'
WHERE c.book_id = @book_id AND NOT EXISTS (SELECT 1 FROM finance.billed_bookings x WHERE x.booking_id = c.booking_id)
ORDER BY c.starts_at, c.booking_id;

-- name: ReportPlaceUse :many
-- What was booked for some days. Income is what was or will be billed for it.
SELECT p.name, count(b.id) FILTER (WHERE b.status = 'booked') AS booked, count(b.id) FILTER (WHERE b.status = 'cancelled') AS cancelled,
    count(b.id) FILTER (WHERE b.status = 'declined') AS declined,
    COALESCE(sum(extract(epoch FROM b.ends_at - b.starts_at) / 60) FILTER (WHERE b.status = 'booked'), 0)::bigint AS minutes,
    COALESCE(sum(b.charge_minor), 0)::bigint AS charged_minor
FROM amenity.places p JOIN platform.societies s ON s.id = p.society_id
LEFT JOIN amenity.bookings b ON b.place_id = p.id AND (b.starts_at AT TIME ZONE s.timezone)::date BETWEEN @from_day::date AND @until_day::date
WHERE p.society_id = @society_id
GROUP BY p.id ORDER BY lower(p.name);

-- name: ListPlaceGroups :many
SELECT id, name, max_per_month, version FROM amenity.place_groups WHERE society_id = @society_id ORDER BY lower(name);

-- name: GetPlaceGroup :one
SELECT * FROM amenity.place_groups WHERE id = @id;

-- name: LockPlaceGroup :one
-- Whoever books a place of a group holds the group too, so that a home cannot pass the limit at two places at once.
SELECT * FROM amenity.place_groups WHERE id = @id FOR UPDATE;

-- name: CreatePlaceGroup :one
INSERT INTO amenity.place_groups (tenant_id, society_id, name, max_per_month) VALUES (@tenant_id, @society_id, @name, @max_per_month) RETURNING id;

-- name: UpdatePlaceGroup :execrows
UPDATE amenity.place_groups SET name = @name, max_per_month = @max_per_month, version = version + 1 WHERE id = @id AND version = @version;

-- name: LeavePlaceGroup :exec
UPDATE amenity.places SET group_id = NULL, version = version + 1 WHERE group_id = @group_id::uuid;

-- name: DeletePlaceGroup :exec
DELETE FROM amenity.place_groups WHERE id = @id;

-- name: CountGroupBookings :one
SELECT count(*) FROM amenity.bookings b JOIN amenity.places p ON p.id = b.place_id
WHERE p.group_id = @group_id::uuid AND b.unit_id = @unit_id AND b.status IN ('requested', 'booked') AND b.starts_at >= @from_time::timestamptz AND b.starts_at < @until_time::timestamptz;

-- name: ListHeldTimes :many
-- Times that were offered to somebody in the waiting list, and who that is.
SELECT unit_id, starts_at, ends_at, offered_until FROM amenity.waiting WHERE place_id = @place_id AND status = 'offered' AND offered_until > now();

-- name: ListUnitsOfHost :many
SELECT DISTINCT unit_id FROM property.unit_hosts WHERE society_id = @society_id AND user_id = @user_id::uuid;

-- name: ListWaitingAt :many
-- The line for a place, for somebody who holds its row.
SELECT * FROM amenity.waiting WHERE place_id = @place_id AND status IN ('waiting', 'offered') AND starts_at > now() ORDER BY created_at, id;

-- name: CountWaitingOf :one
SELECT count(*) FROM amenity.waiting w WHERE w.unit_id = @unit_id AND w.status IN ('waiting', 'offered') AND w.starts_at > now()
    AND EXISTS (SELECT 1 FROM property.unit_hosts h WHERE h.unit_id = w.unit_id AND h.since = w.household_since);

-- name: LeaveWaitingOfOthers :execrows
-- The entries of a household that has left the home, at a place whose row the caller holds.
UPDATE amenity.waiting w SET status = 'left' WHERE w.place_id = @place_id AND w.unit_id = @unit_id AND w.status IN ('waiting', 'offered')
    AND NOT EXISTS (SELECT 1 FROM property.unit_hosts h WHERE h.unit_id = w.unit_id AND h.since = w.household_since);

-- name: LeaveWaitingOf :exec
-- The entries of a home at a place whose row the caller holds.
UPDATE amenity.waiting SET status = 'left' WHERE place_id = @place_id AND unit_id = @unit_id AND status IN ('waiting', 'offered');

-- name: QueueWaitingPlaces :exec
-- Runs across all customers. A place whose last look is still to come gets no second one.
INSERT INTO integrations.outbox_events (tenant_id, aggregate_type, aggregate_id, event_type)
SELECT DISTINCT w.tenant_id, 'place', w.place_id, @event_type::text FROM amenity.waiting w
WHERE w.status IN ('waiting', 'offered') AND w.starts_at > now()
    AND NOT EXISTS (SELECT 1 FROM integrations.outbox_events e WHERE e.aggregate_id = w.place_id AND e.event_type = @event_type::text
        AND e.processed_at IS NULL AND e.dead_lettered_at IS NULL);

-- name: LockPlacesOfGroup :many
SELECT id FROM amenity.places WHERE group_id = @group_id::uuid ORDER BY id FOR UPDATE;

-- name: HasPlaceBooking :one
SELECT EXISTS (SELECT 1 FROM amenity.bookings WHERE place_id = @place_id AND unit_id = @unit_id AND status IN ('requested', 'booked')
    AND starts_at < @until_time::timestamptz AND ends_at > @from_time::timestamptz);

-- name: AddWaiting :one
INSERT INTO amenity.waiting (tenant_id, society_id, place_id, unit_id, household_since, starts_at, ends_at, created_by)
VALUES (@tenant_id, @society_id, @place_id, @unit_id, @household_since, @starts_at, @ends_at, @created_by) RETURNING *;

-- name: GetWaiting :one
SELECT w.*, p.name AS place_name, u.code AS unit_code,
    ARRAY(SELECT h.user_id FROM property.unit_hosts h WHERE h.unit_id = w.unit_id AND (h.since = w.household_since OR h.user_id = w.created_by) AND h.user_id IS NOT NULL)::uuid[] AS owners
FROM amenity.waiting w JOIN amenity.places p ON p.id = w.place_id JOIN property.units u ON u.id = w.unit_id WHERE w.id = @id;

-- name: MoveWaiting :execrows
UPDATE amenity.waiting SET status = @to_status, offered_until = @offered_until WHERE id = @id AND status IN ('waiting', 'offered');

-- name: MarkWaitingBooked :exec
-- The home has booked at the time that it waited for.
UPDATE amenity.waiting SET status = 'booked' WHERE place_id = @place_id AND unit_id = @unit_id AND status IN ('waiting', 'offered')
    AND starts_at < @until_time::timestamptz AND ends_at > @from_time::timestamptz;

-- name: ListPlaceWaiting :many
-- Without only_for it is everything, for those who look after the places. Ahead is how many asked earlier for some of this time.
SELECT w.id, w.place_id, p.name AS place_name, w.unit_id, u.code AS unit_code, w.starts_at, w.ends_at,
    (CASE WHEN w.status = 'offered' AND w.offered_until <= now() THEN 'waiting' ELSE w.status END)::text AS status, w.offered_until,
    (SELECT count(*) FROM amenity.waiting e WHERE e.place_id = w.place_id AND e.status IN ('waiting', 'offered') AND e.created_at < w.created_at
        AND e.starts_at < w.ends_at AND e.ends_at > w.starts_at) AS ahead
FROM amenity.waiting w JOIN amenity.places p ON p.id = w.place_id JOIN property.units u ON u.id = w.unit_id
WHERE w.society_id = @society_id AND w.status IN ('waiting', 'offered') AND w.starts_at > now()
    AND (sqlc.narg('only_for')::uuid IS NULL OR EXISTS (SELECT 1 FROM property.unit_hosts h
        WHERE h.unit_id = w.unit_id AND h.user_id = sqlc.narg('only_for')::uuid AND (h.since = w.household_since OR h.user_id = w.created_by)))
ORDER BY w.starts_at, w.created_at LIMIT 500;

-- name: OneMissAtATime :exec
-- Two late cancellations of a home at two places are counted one after the other.
SELECT pg_advisory_xact_lock(hashtextextended('amenity.miss:' || @unit_id::uuid::text, 0));

-- name: MissBooking :exec
UPDATE amenity.bookings SET missed_at = now() WHERE id = @id;

-- name: MarkAttendance :exec
UPDATE amenity.bookings SET came = @came::boolean, came_by = @by_user::uuid, missed_at = CASE WHEN NOT @came::boolean THEN now() END WHERE id = @id;

-- name: CountMisses :one
-- How often a household cancelled late or stayed away, from one moment to another. What led to an earlier pause is used up.
SELECT count(*) FROM amenity.bookings b
WHERE b.unit_id = @unit_id AND b.household_since = @household_since AND b.missed_at >= @from_time::timestamptz AND b.missed_at <= @until_time::timestamptz
    -- The office can mark days later. What was booked for a time before does not count.
    AND (b.came IS NULL OR b.starts_at >= @from_time::timestamptz)
    AND NOT EXISTS (SELECT 1 FROM amenity.pauses p WHERE p.unit_id = b.unit_id AND p.household_since = b.household_since
        AND p.starts_at >= b.missed_at AND p.starts_at < @until_time::timestamptz
        -- One that began by mistake used nothing up.
        AND (p.lifted_at IS NULL OR p.lifted_by IS NOT NULL));

-- name: AddPause :one
INSERT INTO amenity.pauses (tenant_id, society_id, unit_id, household_since, times, ends_at)
VALUES (@tenant_id, @society_id, @unit_id, @household_since, @times, @ends_at) RETURNING *;

-- name: CurrentPause :one
SELECT p.* FROM amenity.pauses p JOIN amenity.settings s ON s.society_id = p.society_id AND s.pause_since IS NOT NULL
WHERE p.unit_id = @unit_id AND p.household_since = @household_since AND p.lifted_at IS NULL AND p.ends_at > now() ORDER BY p.ends_at DESC LIMIT 1;

-- name: ListPauses :many
-- Homes that cannot book now. Without only_for it is every home, for those who look after the places.
SELECT p.id, p.unit_id, u.code AS unit_code, p.starts_at, p.ends_at, p.times
FROM amenity.pauses p JOIN amenity.settings s ON s.society_id = p.society_id AND s.pause_since IS NOT NULL JOIN property.units u ON u.id = p.unit_id
WHERE p.society_id = @society_id AND p.lifted_at IS NULL AND p.ends_at > now()
    AND EXISTS (SELECT 1 FROM property.unit_hosts h WHERE h.unit_id = p.unit_id AND h.since = p.household_since
        AND (sqlc.narg('only_for')::uuid IS NULL OR h.user_id = sqlc.narg('only_for')::uuid))
ORDER BY p.ends_at, u.code;

-- name: GetPause :one
SELECT p.*, u.code AS unit_code,
    ARRAY(SELECT h.user_id FROM property.unit_hosts h WHERE h.unit_id = p.unit_id AND h.since = p.household_since AND h.user_id IS NOT NULL)::uuid[] AS owners
FROM amenity.pauses p JOIN property.units u ON u.id = p.unit_id WHERE p.id = @id;

-- name: LiftPause :execrows
UPDATE amenity.pauses SET lifted_at = now(), lifted_by = @lifted_by, reason = @reason WHERE id = @id AND lifted_at IS NULL AND ends_at > now();

-- name: ListExpectedAtPlaces :many
-- Who comes to the places that are checked today, for a guard. It has nothing about money or why they booked.
SELECT b.id, p.name AS place_name, u.code AS unit_code, b.starts_at, b.ends_at, b.people, b.came
FROM amenity.bookings b JOIN amenity.places p ON p.id = b.place_id AND p.check_in JOIN property.units u ON u.id = b.unit_id
WHERE b.society_id = @society_id AND b.status = 'booked' AND b.ends_at > @from_time::timestamptz AND b.starts_at < @until_time::timestamptz
ORDER BY b.starts_at, p.name, u.code LIMIT 500;

-- name: ListHomeBookings :many
-- Those of one home among some, in the order in which they are locked everywhere: the place, then its bookings.
SELECT id, place_id, starts_at, status FROM amenity.bookings WHERE unit_id = @unit_id AND id = ANY (@ids::uuid[]) ORDER BY place_id, starts_at, id;
