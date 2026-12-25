-- name: ListClubs :many
SELECT c.* FROM club.clubs c WHERE c.society_id = @society_id ORDER BY c.status, lower(c.name);

-- name: GetClub :one
SELECT * FROM club.clubs WHERE id = @id;

-- name: CreateClub :one
INSERT INTO club.clubs (tenant_id, society_id, name, description, contact, accepts_outsiders, created_by)
VALUES (@tenant_id, @society_id, @name, @description, @contact, @accepts_outsiders, @created_by) RETURNING *;

-- name: UpdateClub :execrows
UPDATE club.clubs SET name = @name, description = @description, contact = @contact, status = @status,
    accepts_outsiders = @accepts_outsiders, due_days = @due_days, block_after_days = @block_after_days,
    full_refund_hours = @full_refund_hours, part_refund_hours = @part_refund_hours, part_refund_percent = @part_refund_percent,
    waitlist_until_hours = @waitlist_until_hours, version = version + 1
WHERE id = @id AND version = @version;

-- name: IsClubOf :one
SELECT EXISTS (SELECT 1 FROM club.clubs WHERE id = @id AND society_id = @society_id AND status = 'active');

-- name: BookOfClub :one
SELECT * FROM finance.books WHERE club_id = @club_id;

-- name: ListTills :many
-- Where money of a club goes, for people who take payments but do not see the accounts.
SELECT m.id, a.name, m.kind FROM finance.money_accounts m JOIN finance.accounts a ON a.id = m.account_id
WHERE m.book_id = @book_id AND a.status = 'active' ORDER BY a.code;

-- name: ListClubPlans :many
SELECT * FROM club.plans WHERE club_id = @club_id ORDER BY status, price_minor, lower(name);

-- name: GetClubPlan :one
SELECT * FROM club.plans WHERE id = @id;

-- name: CreateClubPlan :one
INSERT INTO club.plans (tenant_id, society_id, club_id, name, description, kind, period, price_minor, max_people)
VALUES (@tenant_id, @society_id, @club_id, @name, @description, @kind, @period, @price_minor, @max_people) RETURNING id;

-- name: UpdateClubPlan :execrows
UPDATE club.plans SET name = @name, description = @description, price_minor = @price_minor, max_people = @max_people,
    status = @status, version = version + 1
WHERE id = @id AND version = @version;

-- name: CreateClubMembership :one
INSERT INTO club.memberships (tenant_id, society_id, club_id, plan_id, company, note, created_by)
VALUES (@tenant_id, @society_id, @club_id, @plan_id, @company, @note, @created_by) RETURNING *;

-- name: LockClubMembership :one
SELECT * FROM club.memberships WHERE id = @id FOR UPDATE;

-- name: GetClubMembership :one
-- Owners are the logins of its people, who may read it as their own.
SELECT sqlc.embed(m), sqlc.embed(s), sqlc.embed(p), main.name AS main_name,
    ARRAY(SELECT r.user_id FROM club.people x JOIN resident.residents r ON r.id = x.resident_id
        WHERE x.membership_id = m.id AND r.user_id IS NOT NULL AND (x.removed_at IS NULL OR m.status IN ('ended', 'declined', 'withdrawn')))::uuid[] AS owners
FROM club.memberships m JOIN club.standings s ON s.membership_id = m.id JOIN club.plans p ON p.id = m.plan_id
JOIN LATERAL (SELECT x.name FROM club.people x WHERE x.membership_id = m.id AND x.is_main
    ORDER BY x.removed_at DESC NULLS FIRST LIMIT 1) main ON true
WHERE m.id = @id;

-- name: ListClubMemberships :many
SELECT m.id, m.number, m.company, m.created_at, m.status, p.name AS plan_name, p.kind AS plan_kind, main.name AS main_name,
    s.state, s.last_day, s.blocked, s.open_minor,
    (SELECT count(*) FROM club.people x WHERE x.membership_id = m.id AND x.removed_at IS NULL) AS people
FROM club.memberships m JOIN club.standings s ON s.membership_id = m.id JOIN club.plans p ON p.id = m.plan_id
JOIN LATERAL (SELECT x.name FROM club.people x WHERE x.membership_id = m.id AND x.is_main
    ORDER BY x.removed_at DESC NULLS FIRST LIMIT 1) main ON true
WHERE m.club_id = @club_id AND (m.created_at, m.id) < (@before_at, @before_id::uuid)
    AND (@state::text = '' OR CASE @state::text WHEN 'late' THEN s.late_since IS NOT NULL
        WHEN 'over' THEN s.state IN ('ended', 'declined', 'withdrawn') ELSE s.state = @state::text END)
    AND (@search::text = '' OR m.number::text = @search::text OR strpos(lower(COALESCE(m.company, '')), lower(@search::text)) > 0
        OR EXISTS (SELECT 1 FROM club.people x WHERE x.membership_id = m.id AND strpos(lower(x.name), lower(@search::text)) > 0))
ORDER BY m.created_at DESC, m.id DESC LIMIT @row_limit;

-- name: ListMyClubMemberships :many
-- The memberships of a login in all clubs of a society, except those that came to nothing.
SELECT DISTINCT ON (m.club_id) m.club_id, m.id, x.id AS person_id, x.is_main, x.name, m.number, p.name AS plan_name, s.state, s.last_day, s.blocked, s.open_minor
FROM club.people x JOIN resident.residents r ON r.id = x.resident_id
JOIN club.memberships m ON m.id = x.membership_id JOIN club.standings s ON s.membership_id = m.id JOIN club.plans p ON p.id = m.plan_id
WHERE r.society_id = @society_id AND r.user_id = @user_id::uuid AND x.removed_at IS NULL
ORDER BY m.club_id, m.created_at DESC;

-- name: AcceptClubMembership :execrows
UPDATE club.memberships m SET status = 'active', number = COALESCE(m.number, @number), version = version + 1
WHERE m.id = @id AND m.status = 'applied';

-- name: TakeMemberNumber :one
UPDATE club.clubs SET last_member = last_member + 1 WHERE id = @id RETURNING last_member;

-- name: MoveClubMembership :execrows
UPDATE club.memberships SET status = @to_status, version = version + 1 WHERE id = @id AND status = ANY(@from_statuses::text[]);

-- name: SetClubMembershipPlan :exec
UPDATE club.memberships SET plan_id = @plan_id WHERE id = @id;

-- name: SetLenientUntil :exec
UPDATE club.memberships SET lenient_until = @lenient_until WHERE id = @id;

-- name: TouchClubMembership :execrows
UPDATE club.memberships SET version = version + 1 WHERE id = @id AND version = @version;

-- name: AddMembershipEvent :exec
INSERT INTO club.membership_events (tenant_id, society_id, club_id, membership_id, kind, reason, by_user)
SELECT m.tenant_id, m.society_id, m.club_id, m.id, @kind, @reason, @by_user FROM club.memberships m WHERE m.id = @membership_id;

-- name: ListMembershipEvents :many
SELECT e.kind, e.reason, e.created_at, u.display_name FROM club.membership_events e JOIN identity.users u ON u.id = e.by_user
WHERE e.membership_id = @membership_id ORDER BY e.created_at DESC;

-- name: AddClubPerson :one
INSERT INTO club.people (tenant_id, society_id, club_id, membership_id, resident_id, name, email, phone, is_main)
SELECT m.tenant_id, m.society_id, m.club_id, m.id, sqlc.narg('resident_id'), @name, @email, @phone, @is_main
FROM club.memberships m WHERE m.id = @membership_id RETURNING id;

-- name: RemoveClubPeople :exec
-- Everyone but the ones named.
UPDATE club.people SET removed_at = now() WHERE membership_id = @membership_id AND removed_at IS NULL AND id <> ALL(@keep::uuid[]);

-- name: ListClubPeople :many
SELECT x.*, r.user_id FROM club.people x LEFT JOIN resident.residents r ON r.id = x.resident_id
WHERE x.membership_id = @membership_id AND (x.removed_at IS NULL OR @with_removed::boolean)
ORDER BY x.is_main DESC, x.created_at, x.id;

-- name: GetClubPerson :one
SELECT sqlc.embed(x), r.user_id, m.status AS membership_status FROM club.people x
JOIN club.memberships m ON m.id = x.membership_id LEFT JOIN resident.residents r ON r.id = x.resident_id
WHERE x.id = @id;

-- name: NewClubCard :one
UPDATE club.people SET card_version = card_version + 1 WHERE id = @id AND removed_at IS NULL RETURNING card_version;

-- name: ListHousehold :many
-- Whoever owns or lives in the same units as a login does today, that person first.
SELECT DISTINCT r.id, r.display_name, COALESCE(r.user_id = @user_id::uuid, false)::boolean AS you
FROM property.current_access mine JOIN property.current_links l ON l.unit_id = mine.unit_id
JOIN resident.residents r ON r.id = l.resident_id AND r.kind = 'person'
WHERE mine.user_id = @user_id::uuid AND mine.society_id = @society_id
ORDER BY you DESC, r.display_name;

-- name: SearchCurrentResidents :many
SELECT r.id, r.display_name, string_agg(DISTINCT u.code, ', ')::text AS units
FROM property.current_links l JOIN resident.residents r ON r.id = l.resident_id AND r.kind = 'person' JOIN property.units u ON u.id = l.unit_id
WHERE r.society_id = @society_id AND (strpos(lower(r.display_name), lower(@search::text)) > 0 OR lower(u.code) = lower(@search::text))
GROUP BY r.id ORDER BY r.display_name LIMIT 20;

-- name: CurrentResident :one
SELECT r.id, r.display_name FROM resident.residents r
WHERE r.id = @id AND r.society_id = @society_id AND EXISTS (SELECT 1 FROM property.current_links l WHERE l.resident_id = r.id);

-- name: AddTerm :one
INSERT INTO club.terms (tenant_id, society_id, club_id, membership_id, plan_id, plan_name, starts_on, ends_on, bill_id, created_by)
SELECT m.tenant_id, m.society_id, m.club_id, m.id, @plan_id, @plan_name, @starts_on, @ends_on, sqlc.narg('bill_id'), @created_by
FROM club.memberships m WHERE m.id = @membership_id RETURNING id;

-- name: ListTerms :many
SELECT t.*, b.total_minor, b.open_minor FROM club.terms t LEFT JOIN club.bills b ON b.id = t.bill_id
WHERE t.membership_id = @membership_id ORDER BY t.starts_on DESC;

-- name: GetTerm :one
SELECT * FROM club.terms WHERE id = @id;

-- name: IsMemberOn :one
SELECT EXISTS (SELECT 1 FROM club.terms t JOIN club.memberships m ON m.id = t.membership_id
    WHERE t.membership_id = @membership_id AND m.status = 'active' AND @day::date BETWEEN t.starts_on AND t.ends_on);

-- name: ListFacilities :many
SELECT * FROM club.facilities WHERE club_id = @club_id ORDER BY status, lower(name);

-- name: GetFacility :one
SELECT * FROM club.facilities WHERE id = @id;

-- name: CreateFacility :one
INSERT INTO club.facilities (tenant_id, society_id, club_id, name, kind, description, slot_minutes, whole, price_minor,
    guest_fee_minor, max_guests, book_ahead_days, max_open)
VALUES (@tenant_id, @society_id, @club_id, @name, @kind, @description, @slot_minutes, @whole, @price_minor,
    @guest_fee_minor, @max_guests, @book_ahead_days, @max_open) RETURNING *;

-- name: UpdateFacility :execrows
UPDATE club.facilities SET name = @name, description = @description, slot_minutes = @slot_minutes, whole = @whole,
    price_minor = @price_minor, guest_fee_minor = @guest_fee_minor, max_guests = @max_guests, book_ahead_days = @book_ahead_days,
    max_open = @max_open, status = @status, version = version + 1
WHERE id = @id AND version = @version;

-- name: ListResources :many
SELECT * FROM club.resources WHERE facility_id = @facility_id ORDER BY status, capacity, created_at, id;

-- name: ListResourcesOfClub :many
SELECT r.* FROM club.resources r WHERE r.club_id = @club_id ORDER BY r.status, r.capacity, r.created_at, r.id;

-- name: LockResources :many
-- Whoever takes a time of a court or table holds its row, so that two people never do so at once.
SELECT * FROM club.resources WHERE facility_id = @facility_id AND status = 'active' AND capacity >= @people
    AND (sqlc.narg('only')::uuid IS NULL OR id = sqlc.narg('only')::uuid)
ORDER BY capacity, created_at, id FOR UPDATE;

-- name: LockResource :one
SELECT r.*, f.name AS facility_name FROM club.resources r JOIN club.facilities f ON f.id = r.facility_id
WHERE r.id = @id AND r.club_id = @club_id AND r.status = 'active' AND f.status = 'active' FOR UPDATE OF r;

-- name: CreateResource :one
INSERT INTO club.resources (tenant_id, society_id, club_id, facility_id, name, capacity)
SELECT f.tenant_id, f.society_id, f.club_id, f.id, @name, @capacity FROM club.facilities f WHERE f.id = @facility_id RETURNING id;

-- name: UpdateResource :execrows
UPDATE club.resources SET name = @name, capacity = @capacity, status = @status WHERE id = @id AND facility_id = @facility_id;

-- name: ResourceIsBooked :one
SELECT EXISTS (SELECT 1 FROM club.sessions s WHERE s.resource_id = @resource_id AND s.status = 'open' AND s.ends_at > now()
    AND (s.taken > 0 OR s.event_id IS NOT NULL));

-- name: ListHours :many
SELECT * FROM club.hours WHERE facility_id = @facility_id ORDER BY weekday, opens;

-- name: ListHoursOfClub :many
SELECT * FROM club.hours WHERE club_id = @club_id ORDER BY facility_id, weekday, opens;

-- name: ClearHours :exec
DELETE FROM club.hours WHERE facility_id = @facility_id;

-- name: AddHours :exec
INSERT INTO club.hours (facility_id, tenant_id, society_id, club_id, weekday, opens, closes)
SELECT f.id, f.tenant_id, f.society_id, f.club_id, @weekday, @opens, @closes FROM club.facilities f WHERE f.id = @facility_id;

-- name: ListClosures :many
SELECT * FROM club.closures WHERE facility_id = @facility_id AND removed_at IS NULL AND ends_at > @after::timestamptz ORDER BY starts_at;

-- name: ListClosuresOfClub :many
SELECT * FROM club.closures WHERE club_id = @club_id AND removed_at IS NULL AND ends_at > @from_time::timestamptz AND starts_at < @until_time::timestamptz;

-- name: AddClosure :one
INSERT INTO club.closures (tenant_id, society_id, club_id, facility_id, starts_at, ends_at, reason, created_by)
SELECT f.tenant_id, f.society_id, f.club_id, f.id, @starts_at, @ends_at, @reason, @created_by FROM club.facilities f WHERE f.id = @facility_id
RETURNING id;

-- name: GetClosure :one
SELECT * FROM club.closures WHERE id = @id AND removed_at IS NULL;

-- name: RemoveClosure :exec
UPDATE club.closures SET removed_at = now() WHERE id = @id;

-- name: ListSessionsBetween :many
SELECT s.*, e.title AS event_title,
    (SELECT count(*) FROM club.bookings b WHERE b.session_id = s.id AND b.status = 'waiting') AS waiting
FROM club.sessions s JOIN club.resources r ON r.id = s.resource_id LEFT JOIN club.events e ON e.id = s.event_id
WHERE r.facility_id = @facility_id AND s.status = 'open' AND s.starts_at < @until_time::timestamptz AND s.ends_at > @from_time::timestamptz
ORDER BY s.starts_at;

-- name: OverlappingSession :many
SELECT * FROM club.sessions WHERE resource_id = @resource_id AND status = 'open' AND starts_at < @ends_at AND ends_at > @starts_at FOR UPDATE;

-- name: AddSession :one
INSERT INTO club.sessions (tenant_id, society_id, club_id, resource_id, event_id, starts_at, ends_at, capacity)
VALUES (@tenant_id, @society_id, @club_id, sqlc.narg('resource_id'), sqlc.narg('event_id'), @starts_at, @ends_at, @capacity) RETURNING *;

-- name: LockSession :one
SELECT * FROM club.sessions WHERE id = @id FOR UPDATE;

-- name: GetSession :one
SELECT * FROM club.sessions WHERE id = @id;

-- name: TakePlaces :one
-- Below zero to give them back. A check refuses more than there are.
UPDATE club.sessions SET taken = taken + @places WHERE id = @id RETURNING *;

-- name: ReleaseSession :exec
UPDATE club.sessions s SET status = 'released' WHERE s.id = @id AND s.status = 'open' AND s.taken = 0 AND s.event_id IS NULL
    AND NOT EXISTS (SELECT 1 FROM club.bookings b WHERE b.session_id = s.id AND b.status = 'waiting');

-- name: CancelSession :exec
UPDATE club.sessions SET status = 'cancelled', taken = 0, reason = @reason WHERE id = @id;

-- name: ListClubEvents :many
SELECT sqlc.embed(e), r.name AS resource_name, f.name AS facility_name, (n.id IS NOT NULL)::boolean AS has_next,
    COALESCE(n.next_at, e.created_at)::timestamptz AS next_at, COALESCE(n.id, e.id)::uuid AS next_id, COALESCE(n.free, 0)::integer AS next_free
FROM club.events e LEFT JOIN club.resources r ON r.id = e.resource_id LEFT JOIN club.facilities f ON f.id = r.facility_id
LEFT JOIN LATERAL (SELECT s.starts_at AS next_at, s.id, (s.capacity - s.taken)::integer AS free FROM club.sessions s
    WHERE s.event_id = e.id AND s.status = 'open' AND s.ends_at > now() ORDER BY s.starts_at LIMIT 1) n ON true
WHERE e.club_id = @club_id AND ((n.next_at IS NOT NULL AND e.status = 'active') <> @past::boolean)
ORDER BY n.next_at, e.created_at DESC LIMIT 200;

-- name: GetClubEvent :one
SELECT sqlc.embed(e), r.name AS resource_name, f.name AS facility_name
FROM club.events e LEFT JOIN club.resources r ON r.id = e.resource_id LEFT JOIN club.facilities f ON f.id = r.facility_id
WHERE e.id = @id;

-- name: CreateClubEvent :one
INSERT INTO club.events (tenant_id, society_id, club_id, kind, title, description, led_by, place, resource_id, capacity, price_minor,
    guest_fee_minor, max_guests, created_by)
VALUES (@tenant_id, @society_id, @club_id, @kind, @title, @description, @led_by, @place, sqlc.narg('resource_id'), @capacity, @price_minor,
    @guest_fee_minor, @max_guests, @created_by) RETURNING *;

-- name: UpdateClubEvent :execrows
UPDATE club.events SET title = @title, description = @description, led_by = @led_by, place = @place, version = version + 1
WHERE id = @id AND version = @version AND status = 'active';

-- name: CancelClubEvent :execrows
UPDATE club.events SET status = 'cancelled', version = version + 1 WHERE id = @id AND status = 'active';

-- name: ListSessionsOfEvent :many
SELECT s.*, (SELECT count(*) FROM club.bookings b WHERE b.session_id = s.id AND b.status = 'waiting') AS waiting,
    (SELECT count(*) FROM club.bookings b JOIN club.booking_people x ON x.booking_id = b.id
        WHERE b.session_id = s.id AND x.arrived_at IS NOT NULL) AS arrived
FROM club.sessions s WHERE s.event_id = @event_id ORDER BY s.starts_at;

-- name: ListFutureSessions :many
SELECT s.id FROM club.sessions s LEFT JOIN club.resources r ON r.id = s.resource_id
WHERE s.status = 'open' AND s.ends_at > GREATEST(now(), sqlc.narg('from_time')::timestamptz)
    AND (sqlc.narg('until_time')::timestamptz IS NULL OR s.starts_at < sqlc.narg('until_time')::timestamptz)
    AND (sqlc.narg('event_id')::uuid IS NULL OR s.event_id = sqlc.narg('event_id')::uuid)
    AND (sqlc.narg('facility_id')::uuid IS NULL OR r.facility_id = sqlc.narg('facility_id')::uuid)
    AND num_nonnulls(sqlc.narg('event_id')::uuid, sqlc.narg('facility_id')::uuid) = 1
ORDER BY s.starts_at, s.id;

-- name: AddBooking :one
INSERT INTO club.bookings (tenant_id, society_id, club_id, session_id, membership_id, person_id, places, status, price_minor,
    full_refund_hours, part_refund_hours, part_refund_percent, created_by)
SELECT c.tenant_id, c.society_id, c.id, @session_id, @membership_id, @person_id, @places, @status, @price_minor,
    c.full_refund_hours, c.part_refund_hours, c.part_refund_percent, @created_by
FROM club.clubs c WHERE c.id = @club_id RETURNING *;

-- name: AddBookingPerson :exec
INSERT INTO club.booking_people (tenant_id, society_id, club_id, booking_id, position, person_id, name)
SELECT b.tenant_id, b.society_id, b.club_id, b.id, @position, sqlc.narg('person_id'), @name FROM club.bookings b WHERE b.id = @booking_id;

-- name: AddBookingEvent :exec
INSERT INTO club.booking_events (tenant_id, society_id, club_id, booking_id, kind, reason, refund_percent, by_user)
SELECT b.tenant_id, b.society_id, b.club_id, b.id, @kind, sqlc.narg('reason'), sqlc.narg('refund_percent'), sqlc.narg('by_user')
FROM club.bookings b WHERE b.id = @booking_id;

-- name: ListBookingEvents :many
SELECT e.kind, e.reason, e.refund_percent, e.created_at, u.display_name FROM club.booking_events e LEFT JOIN identity.users u ON u.id = e.by_user
WHERE e.booking_id = @booking_id ORDER BY e.created_at DESC;

-- name: PeopleBookedInSession :one
-- Whether one of these people has booked this already, waits for it, or plays next to it at the same time.
SELECT EXISTS (SELECT 1 FROM club.booking_people p
    JOIN club.bookings b ON b.id = p.booking_id
    JOIN club.sessions s ON s.id = b.session_id
    LEFT JOIN club.resources r ON r.id = s.resource_id
    WHERE p.person_id = ANY(@people::uuid[]) AND (b.session_id = @session_id AND b.status <> 'cancelled'
        OR b.status IN ('booked', 'arrived') AND s.event_id IS NULL AND (s.starts_at, s.ends_at) OVERLAPS (@starts_at::timestamptz, @ends_at::timestamptz)
            AND r.facility_id = @facility_id::uuid));

-- name: CountOpenBookings :one
SELECT count(*) FROM club.bookings b JOIN club.sessions s ON s.id = b.session_id JOIN club.resources r ON r.id = s.resource_id
WHERE b.membership_id = @membership_id AND r.facility_id = @facility_id AND s.event_id IS NULL
    AND b.status IN ('waiting', 'booked') AND s.ends_at > now();

-- name: GetBooking :one
SELECT sqlc.embed(b), sqlc.embed(s), x.name AS person_name, m.number AS member_number, e.title AS event_title, e.kind AS event_kind, e.place,
    r.name AS resource_name, f.id AS facility_id, f.name AS facility_name, f.kind AS facility_kind, l.open_minor, l.owed_back_minor,
    ARRAY(SELECT q.user_id FROM club.people y JOIN resident.residents q ON q.id = y.resident_id
        WHERE y.membership_id = b.membership_id AND q.user_id IS NOT NULL AND y.removed_at IS NULL)::uuid[] AS owners
FROM club.bookings b JOIN club.sessions s ON s.id = b.session_id JOIN club.people x ON x.id = b.person_id
JOIN club.memberships m ON m.id = b.membership_id
LEFT JOIN club.events e ON e.id = s.event_id LEFT JOIN club.resources r ON r.id = s.resource_id LEFT JOIN club.facilities f ON f.id = r.facility_id
LEFT JOIN club.bills l ON l.id = b.bill_id
WHERE b.id = @id;

-- name: LockBooking :one
SELECT * FROM club.bookings WHERE id = @id FOR UPDATE;

-- name: ListBookingPeople :many
SELECT * FROM club.booking_people WHERE booking_id = @booking_id ORDER BY position;

-- name: ListBookingsBetween :many
-- Everything that is booked in a club in some time, or the bookings of one membership.
SELECT b.id, b.status, b.places, b.created_at, b.membership_id, s.id AS session_id, s.starts_at, s.ends_at, x.name AS person_name, m.number AS member_number,
    e.title AS event_title, r.name AS resource_name, f.name AS facility_name, f.kind AS facility_kind, l.open_minor, l.id AS bill_id,
    (SELECT count(*) FROM club.booking_people y WHERE y.booking_id = b.id) AS people,
    (SELECT count(*) FROM club.booking_people y WHERE y.booking_id = b.id AND y.arrived_at IS NOT NULL) AS arrived
FROM club.bookings b JOIN club.sessions s ON s.id = b.session_id JOIN club.people x ON x.id = b.person_id
JOIN club.memberships m ON m.id = b.membership_id
LEFT JOIN club.events e ON e.id = s.event_id LEFT JOIN club.resources r ON r.id = s.resource_id LEFT JOIN club.facilities f ON f.id = r.facility_id
LEFT JOIN club.bills l ON l.id = b.bill_id
WHERE b.club_id = @club_id AND s.ends_at > @from_time::timestamptz AND s.starts_at < @until_time::timestamptz
    AND (sqlc.narg('membership_id')::uuid IS NULL OR b.membership_id = sqlc.narg('membership_id')::uuid)
    AND (sqlc.narg('session_id')::uuid IS NULL OR b.session_id = sqlc.narg('session_id')::uuid)
    AND (b.status <> 'cancelled' OR @with_cancelled::boolean)
ORDER BY s.starts_at, b.created_at LIMIT 500;

-- name: ListActiveBookings :many
SELECT id FROM club.bookings WHERE session_id = @session_id AND status IN ('waiting', 'booked') ORDER BY created_at, id;

-- name: ListFutureBookingsOfMember :many
SELECT b.id, b.session_id FROM club.bookings b JOIN club.sessions s ON s.id = b.session_id
WHERE b.membership_id = @membership_id AND b.status IN ('waiting', 'booked') AND s.starts_at > now() ORDER BY s.starts_at, s.id, b.id;

-- name: ListWaiting :many
SELECT * FROM club.bookings WHERE session_id = @session_id AND status = 'waiting' ORDER BY created_at, id FOR UPDATE;

-- name: MoveUpBooking :exec
UPDATE club.bookings SET status = 'booked', moved_up_at = now() WHERE id = @id;

-- name: SetBookingBill :exec
UPDATE club.bookings SET bill_id = @bill_id WHERE id = @id;

-- name: CancelBooking :exec
UPDATE club.bookings SET status = 'cancelled', cancelled_at = now() WHERE id = @id;

-- name: Arrive :execrows
UPDATE club.booking_people SET arrived_at = now(), arrived_by = @arrived_by
WHERE booking_id = @booking_id AND position = ANY(@positions::int[]) AND arrived_at IS NULL;

-- name: MarkArrived :exec
UPDATE club.bookings SET status = 'arrived' WHERE id = @id;

-- name: CreateClubBill :one
INSERT INTO club.bills (tenant_id, society_id, club_id, book_id, number, kind, membership_id, bill_to, title, issued_on, due_on, total_minor, created_by)
VALUES (@tenant_id, @society_id, @club_id, @book_id, @number, @kind, sqlc.narg('membership_id'), @bill_to, @title, @issued_on, @due_on, @total_minor, @created_by)
RETURNING *;

-- name: AddClubBillLine :exec
INSERT INTO club.bill_lines (tenant_id, society_id, club_id, bill_id, position, description, quantity, amount_minor)
SELECT b.tenant_id, b.society_id, b.club_id, b.id, @position, @description, @quantity, @amount_minor FROM club.bills b WHERE b.id = @bill_id;

-- name: ListClubBillLines :many
SELECT * FROM club.bill_lines WHERE bill_id = @bill_id ORDER BY position;

-- name: GetClubBill :one
SELECT sqlc.embed(b), m.number AS member_number,
    ARRAY(SELECT q.user_id FROM club.people y JOIN resident.residents q ON q.id = y.resident_id
        WHERE y.membership_id = b.membership_id AND q.user_id IS NOT NULL
            AND (y.removed_at IS NULL OR m.status IN ('ended', 'declined', 'withdrawn')))::uuid[] AS owners
FROM club.bills b LEFT JOIN club.memberships m ON m.id = b.membership_id WHERE b.id = @id;

-- name: LockClubBill :one
SELECT * FROM club.bills WHERE id = @id FOR UPDATE;

-- name: ListClubBills :many
SELECT b.*, m.number AS member_number FROM club.bills b LEFT JOIN club.memberships m ON m.id = b.membership_id
WHERE b.club_id = @club_id AND (b.created_at, b.id) < (@before_at, @before_id::uuid)
    AND (sqlc.narg('membership_id')::uuid IS NULL OR b.membership_id = sqlc.narg('membership_id')::uuid)
    AND (@state::text = '' OR CASE @state::text WHEN 'open' THEN b.open_minor > 0 WHEN 'late' THEN b.open_minor > 0 AND b.due_on < @today::date
        ELSE b.owed_back_minor > 0 END)
    AND (@search::text = '' OR b.number::text = @search::text OR strpos(lower(b.bill_to), lower(@search::text)) > 0)
ORDER BY b.created_at DESC, b.id DESC LIMIT @row_limit;

-- name: AddClubBillEntry :one
INSERT INTO club.bill_entries (tenant_id, society_id, club_id, book_id, bill_id, kind, number, happened_on, amount_minor, method, reference,
    money_account_id, reason, undoes_id, created_by)
SELECT b.tenant_id, b.society_id, b.club_id, b.book_id, b.id, @kind, sqlc.narg('number'), @happened_on, @amount_minor, sqlc.narg('method'), sqlc.narg('reference'),
    sqlc.narg('money_account_id'), sqlc.narg('reason'), sqlc.narg('undoes_id'), @created_by
FROM club.bills b WHERE b.id = @bill_id RETURNING id;

-- name: GetClubBillEntry :one
SELECT * FROM club.bill_entries WHERE id = @id;

-- name: ListClubBillEntries :many
SELECT e.*, u.display_name, a.name AS money_account_name, (z.id IS NOT NULL)::boolean AS undone
FROM club.bill_entries e JOIN identity.users u ON u.id = e.created_by
LEFT JOIN finance.money_accounts m ON m.id = e.money_account_id LEFT JOIN finance.accounts a ON a.id = m.account_id
LEFT JOIN club.bill_entries z ON z.undoes_id = e.id
WHERE e.bill_id = @bill_id ORDER BY e.created_at;

-- name: ListMemberLogins :many
SELECT DISTINCT r.user_id::uuid AS user_id FROM club.people x JOIN resident.residents r ON r.id = x.resident_id
WHERE x.membership_id = @membership_id AND r.user_id IS NOT NULL AND (x.is_main OR @everyone::boolean)
    AND (x.removed_at IS NULL OR EXISTS (SELECT 1 FROM club.memberships m WHERE m.id = x.membership_id AND m.status IN ('ended', 'declined')));

-- name: ListMenu :many
SELECT * FROM club.menu_items WHERE facility_id = @facility_id AND status <> 'removed' ORDER BY lower(section), created_at;

-- name: GetMenuItem :one
SELECT * FROM club.menu_items WHERE id = @id;

-- name: AddMenuItem :one
INSERT INTO club.menu_items (tenant_id, society_id, club_id, facility_id, section, name, description, price_minor)
SELECT f.tenant_id, f.society_id, f.club_id, f.id, @section, @name, @description, @price_minor FROM club.facilities f WHERE f.id = @facility_id RETURNING id;

-- name: UpdateMenuItem :execrows
UPDATE club.menu_items SET section = @section, name = @name, description = @description, price_minor = @price_minor, status = @status,
    version = version + 1
WHERE id = @id AND version = @version AND status <> 'removed';

-- name: CreateOrder :one
INSERT INTO club.orders (tenant_id, society_id, club_id, facility_id, resource_id, membership_id, customer, note, created_by)
SELECT f.tenant_id, f.society_id, f.club_id, f.id, sqlc.narg('resource_id'), sqlc.narg('membership_id'), sqlc.narg('customer'), sqlc.narg('note'), @created_by
FROM club.facilities f WHERE f.id = @facility_id RETURNING *;

-- name: UpdateOrder :execrows
UPDATE club.orders SET resource_id = sqlc.narg('resource_id'), membership_id = sqlc.narg('membership_id'), customer = sqlc.narg('customer'),
    note = sqlc.narg('note'), version = version + 1
WHERE id = @id AND version = @version AND status = 'open';

-- name: LockOrder :one
SELECT * FROM club.orders WHERE id = @id FOR UPDATE;

-- name: GetOrder :one
SELECT sqlc.embed(o), f.name AS facility_name, r.name AS table_name, m.number AS member_number, main.name AS member_name, b.number AS bill_number,
    COALESCE(b.open_minor, 0)::bigint AS open_minor, u.display_name AS created_by_name
FROM club.orders o JOIN club.facilities f ON f.id = o.facility_id JOIN identity.users u ON u.id = o.created_by
LEFT JOIN club.resources r ON r.id = o.resource_id LEFT JOIN club.memberships m ON m.id = o.membership_id
LEFT JOIN club.people main ON main.membership_id = m.id AND main.is_main AND main.removed_at IS NULL
LEFT JOIN club.bills b ON b.id = o.bill_id
WHERE o.id = @id;

-- name: ListOrders :many
SELECT o.id, o.status, o.customer, o.created_at, f.name AS facility_name, r.name AS table_name, m.number AS member_number, main.name AS member_name,
    COALESCE(b.open_minor, 0)::bigint AS open_minor,
    (SELECT COALESCE(sum(i.price_minor * i.quantity), 0) FROM club.order_items i WHERE i.order_id = o.id)::bigint AS total_minor
FROM club.orders o JOIN club.facilities f ON f.id = o.facility_id
LEFT JOIN club.resources r ON r.id = o.resource_id LEFT JOIN club.memberships m ON m.id = o.membership_id
LEFT JOIN club.people main ON main.membership_id = m.id AND main.is_main AND main.removed_at IS NULL
LEFT JOIN club.bills b ON b.id = o.bill_id
WHERE o.club_id = @club_id AND (o.created_at, o.id) < (@before_at, @before_id::uuid) AND (o.status = 'open') = @open::boolean
ORDER BY o.created_at DESC, o.id DESC LIMIT @row_limit;

-- name: ListOrderItems :many
SELECT * FROM club.order_items WHERE order_id = @order_id ORDER BY name;

-- name: ClearOrderItems :exec
DELETE FROM club.order_items WHERE order_id = @order_id;

-- name: AddOrderItem :exec
INSERT INTO club.order_items (tenant_id, society_id, club_id, order_id, menu_item_id, name, price_minor, quantity)
SELECT o.tenant_id, o.society_id, o.club_id, o.id, @menu_item_id, @name, @price_minor, @quantity FROM club.orders o WHERE o.id = @order_id;

-- name: BillOrder :exec
UPDATE club.orders SET status = 'billed', bill_id = sqlc.narg('bill_id'), version = version + 1 WHERE id = @id;

-- name: CancelOrder :exec
UPDATE club.orders SET status = 'cancelled', reason = @reason, version = version + 1 WHERE id = @id;

-- name: ClubMemberCounts :many
SELECT s.state, count(*) AS memberships, count(*) FILTER (WHERE s.late_since IS NOT NULL) AS late
FROM club.standings s WHERE s.club_id = @club_id GROUP BY s.state;

-- name: ClubFacilityUse :many
SELECT f.id, f.name, count(*) FILTER (WHERE b.status <> 'cancelled') AS bookings,
    count(*) FILTER (WHERE b.status = 'cancelled') AS cancelled,
    count(*) FILTER (WHERE b.status = 'booked' AND s.ends_at < now()) AS missed,
    COALESCE(sum(b.places) FILTER (WHERE b.status IN ('booked', 'arrived')), 0)::bigint AS places
FROM club.bookings b JOIN club.sessions s ON s.id = b.session_id AND s.event_id IS NULL
JOIN club.resources r ON r.id = s.resource_id JOIN club.facilities f ON f.id = r.facility_id
WHERE f.club_id = @club_id AND s.starts_at >= @from_time::timestamptz AND s.starts_at < @until_time::timestamptz
GROUP BY f.id;

-- name: ClubEventUse :many
SELECT e.id, e.title, e.kind, count(DISTINCT s.id) AS times, x.offered, x.taken,
    count(b.id) FILTER (WHERE b.status = 'cancelled') AS cancelled,
    COALESCE(sum((SELECT count(*) FROM club.booking_people y WHERE y.booking_id = b.id AND y.arrived_at IS NOT NULL)), 0)::bigint AS arrived
FROM club.events e JOIN club.sessions s ON s.event_id = e.id AND s.starts_at >= @from_time::timestamptz AND s.starts_at < @until_time::timestamptz
LEFT JOIN club.bookings b ON b.session_id = s.id,
    LATERAL (SELECT COALESCE(sum(q.capacity) FILTER (WHERE q.status = 'open'), 0)::bigint AS offered, COALESCE(sum(q.taken), 0)::bigint AS taken FROM club.sessions q
        WHERE q.event_id = e.id AND q.starts_at >= @from_time::timestamptz AND q.starts_at < @until_time::timestamptz) x
WHERE e.club_id = @club_id GROUP BY e.id, x.offered, x.taken ORDER BY min(s.starts_at);

-- name: ClubIncome :many
-- What was billed in some time, less what was taken off bills in it.
SELECT x.kind, sum(x.amount)::bigint AS amount_minor FROM (
    SELECT b.kind, b.total_minor AS amount FROM club.bills b WHERE b.club_id = @club_id AND b.issued_on BETWEEN @from_day::date AND @until_day::date
    UNION ALL
    SELECT b.kind, -e.amount_minor FROM club.bill_entries e JOIN club.bills b ON b.id = e.bill_id
    WHERE b.club_id = @club_id AND e.kind = 'credit' AND e.happened_on BETWEEN @from_day::date AND @until_day::date) x
GROUP BY x.kind;
