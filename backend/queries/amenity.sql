-- name: GetPlaceSettings :one
SELECT * FROM amenity.settings WHERE society_id = @society_id;

-- name: SavePlaceSettings :execrows
INSERT INTO amenity.settings (tenant_id, society_id, block_late_dues, block_after_days)
VALUES (@tenant_id, @society_id, @block_late_dues, @block_after_days)
ON CONFLICT (society_id) DO UPDATE SET block_late_dues = EXCLUDED.block_late_dues, block_after_days = EXCLUDED.block_after_days,
    version = settings.version + 1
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
    price_minor, book_id, account_id, deposit_minor, needs_approval, book_ahead_days, max_per_month, can_repeat, free_cancel_hours, keep_percent)
VALUES (@tenant_id, @society_id, @name, @description, @rules, @slot_minutes, @max_slots, @gap_minutes, @bookings_at_once, @max_people,
    @price_minor, @book_id, @account_id, @deposit_minor, @needs_approval, @book_ahead_days, @max_per_month, @can_repeat, @free_cancel_hours, @keep_percent)
RETURNING id;

-- name: UpdatePlace :execrows
UPDATE amenity.places SET name = @name, description = @description, rules = @rules, slot_minutes = @slot_minutes, max_slots = @max_slots,
    gap_minutes = @gap_minutes, bookings_at_once = @bookings_at_once, max_people = @max_people, price_minor = @price_minor, book_id = @book_id,
    account_id = @account_id, deposit_minor = @deposit_minor, needs_approval = @needs_approval, book_ahead_days = @book_ahead_days,
    max_per_month = @max_per_month, can_repeat = @can_repeat, free_cancel_hours = @free_cancel_hours, keep_percent = @keep_percent,
    status = @status, version = version + 1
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
UPDATE amenity.bookings SET status = @to_status, charge_minor = @charge_minor WHERE id = @id AND status = ANY(@from_statuses::text[]);

-- name: ListPlaceBookingItems :many
SELECT * FROM amenity.booking_items WHERE booking_id = @booking_id ORDER BY position;

-- name: ListPlaceBookingEvents :many
SELECT e.*, u.display_name FROM amenity.booking_events e LEFT JOIN identity.users u ON u.id = e.by_user WHERE e.booking_id = @booking_id ORDER BY e.created_at, e.id;

-- name: ListSeriesBookings :many
SELECT id, starts_at, ends_at, status FROM amenity.bookings WHERE series_id = @series_id::uuid ORDER BY starts_at, id;

-- name: ListPlaceBookings :many
-- In the order of time. Without OnlyFor it is everything, for those who look after the places.
SELECT b.id, b.place_id, p.name AS place_name, u.code AS unit_code, b.starts_at, b.ends_at, b.people, b.status, b.price_minor, b.charge_minor, b.deposit_minor,
    b.series_id, x.invoice_id, d.held_minor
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
