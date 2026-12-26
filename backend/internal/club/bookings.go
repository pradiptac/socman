package club

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

const (
	waiting = "waiting"
	booked  = "booked"
	arrived = "arrived"

	subjectBooking = "club_booking"
)

// BookingItem is a booking in a list.
type BookingItem struct {
	ID           uuid.UUID `json:"id"`
	MembershipID uuid.UUID `json:"membership_id"`
	SessionID    uuid.UUID `json:"session_id"`
	What         string    `json:"what"`
	StartsAt     time.Time `json:"starts_at"`
	EndsAt       time.Time `json:"ends_at"`
	Name         string    `json:"name"`
	MemberNumber *int32    `json:"member_number"`
	People       int64     `json:"people"`
	Arrived      int64     `json:"arrived"`
	// Status is "missed" when nobody came.
	Status    string `json:"status"`
	OpenMinor int64  `json:"open_minor"`
}

func bookingItems(rows []dbgen.ListBookingsBetweenRow) []BookingItem {
	return httpx.Convert(rows, func(b dbgen.ListBookingsBetweenRow) BookingItem {
		x := BookingItem{
			ID: b.ID, MembershipID: b.MembershipID, SessionID: b.SessionID, What: what(b.EventTitle, b.FacilityName, b.ResourceName), StartsAt: b.StartsAt, EndsAt: b.EndsAt,
			Name: b.PersonName, MemberNumber: b.MemberNumber, People: b.People, Arrived: b.Arrived, Status: status(b.Status, b.EndsAt),
		}
		if b.OpenMinor != nil {
			x.OpenMinor = *b.OpenMinor
		}
		return x
	})
}

// what names a booking: the event, or the facility with the court or table.
func what(event, facility, resource *string) string {
	if event != nil {
		return *event
	}
	if deref(facility) == deref(resource) {
		return deref(facility)
	}
	return deref(facility) + ", " + deref(resource)
}

func status(s string, end time.Time) string {
	if s == booked && end.Before(time.Now()) {
		return "missed"
	}
	return s
}

func (s *Service) getBookings(rec endpoint.Record) httpx.HandlerFunc {
	return asked(rec, func(r *http.Request, p *authorization.Principal, id uuid.UUID) (out []BookingItem, err error) {
		of, err := optionalID(r, "membership_id")
		if err != nil {
			return nil, err
		}
		session, err := optionalID(r, "session_id")
		if err != nil {
			return nil, err
		}
		ctx := r.Context()
		err = s.within(ctx, p, id, authorization.ClubView, func(q *dbgen.Queries, c dbgen.ClubClub) error {
			_, loc, err := zone(ctx, q, c)
			if err != nil {
				return err
			}
			if of, err = whose(ctx, q, r, p, c, authorization.BookingView, of); err != nil {
				return err
			}
			// Without days it is everything from now on, or everything about one date of an event.
			from, until := time.Now(), farAhead()
			if session != nil {
				from = time.Time{}
			}
			midnight := func(name string, otherwise time.Time, plus int) (time.Time, error) {
				if r.URL.Query().Get(name) == "" {
					return otherwise, nil
				}
				on, err := day(r, name, dayAt(otherwise, loc))
				y, m, d := on.Time.Date()
				return time.Date(y, m, d+plus, 0, 0, 0, 0, loc), err
			}
			if from, err = midnight("from", from, 0); err != nil {
				return err
			}
			if until, err = midnight("until", until, 1); err != nil {
				return err
			}
			rows, err := q.ListBookingsBetween(ctx, dbgen.ListBookingsBetweenParams{
				ClubID: id, FromTime: from, UntilTime: until, MembershipID: of, SessionID: session,
				WithCancelled: r.URL.Query().Get("cancelled") == "true",
			})
			out = bookingItems(rows)
			return err
		})
		return out, err
	})
}

type BookingPerson struct {
	Position  int16      `json:"position"`
	Name      string     `json:"name"`
	Guest     bool       `json:"guest"`
	ArrivedAt *time.Time `json:"arrived_at"`
}

type Booking struct {
	BookingItem
	ClubID     uuid.UUID       `json:"club_id"`
	ClubName   string          `json:"club_name"`
	Currency   string          `json:"currency"`
	EventID    *uuid.UUID      `json:"event_id"`
	Place      *string         `json:"place"`
	PriceMinor int64           `json:"price_minor"`
	BillID     *uuid.UUID      `json:"bill_id"`
	Attendees  []BookingPerson `json:"attendees"`
	// RefundPercent is how much of the price would be taken off if the member cancelled now.
	RefundPercent int16 `json:"refund_percent"`
	// Cancellable is true for as long as the reader can cancel, and PlaceFree when someone who waits can
	// take a place now.
	Cancellable bool        `json:"cancellable"`
	PlaceFree   bool        `json:"place_free"`
	History     []Happening `json:"history"`
	Mine        bool        `json:"mine"`
	Can         []string    `json:"can"`
	Rules       CancelRules `json:"rules"`
}

// CancelRules are those that the booking was made with.
type CancelRules struct {
	FullRefundHours   int16 `json:"full_refund_hours"`
	PartRefundHours   int16 `json:"part_refund_hours"`
	PartRefundPercent int16 `json:"part_refund_percent"`
}

// loadBooking reads a booking that everyone on the membership can read too.
func loadBooking(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetBookingRow, dbgen.ClubClub, error) {
	b, err := q.GetBooking(ctx, id)
	if err := accounting.Found(err, "booking"); err != nil {
		return b, dbgen.ClubClub{}, err
	}
	c, err := reach(ctx, q, p, b.ClubBooking.ClubID, permission, authorization.BookingView, "booking", b.Owners...)
	return b, c, err
}

func (s *Service) Booking(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Booking, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, c, err := loadBooking(ctx, q, p, id, authorization.BookingView)
		if err != nil {
			return err
		}
		society, err := q.GetSociety(ctx, c.SocietyID)
		if err != nil {
			return err
		}
		b, x, now := r.ClubBooking, r.ClubSession, time.Now()
		out = Booking{
			BookingItem: BookingItem{
				ID: b.ID, MembershipID: b.MembershipID, SessionID: x.ID, What: what(r.EventTitle, r.FacilityName, r.ResourceName),
				StartsAt: x.StartsAt, EndsAt: x.EndsAt, Name: r.PersonName, MemberNumber: r.MemberNumber, Status: status(b.Status, x.EndsAt),
			},
			ClubID: c.ID, ClubName: c.Name, Currency: society.Currency, EventID: x.EventID, Place: r.Place, PriceMinor: b.PriceMinor, BillID: b.BillID,
			RefundPercent: refundPercent(b, x.StartsAt, now), Mine: slices.Contains(r.Owners, p.UserID), Can: can(p, c),
			Rules:     CancelRules{b.FullRefundHours, b.PartRefundHours, b.PartRefundPercent},
			PlaceFree: b.Status == waiting && x.Status == open && now.Before(x.StartsAt) && x.Capacity-x.Taken >= b.Places,
		}
		if r.EventTitle != nil && r.ResourceName != nil {
			out.Place = ptr(what(nil, r.FacilityName, r.ResourceName))
		}
		if r.OpenMinor != nil {
			out.OpenMinor = *r.OpenMinor
		}
		live := b.Status == booked || b.Status == waiting
		out.Cancellable = live && (now.Before(x.StartsAt) && p.Holds(authorization.BookingCreate, at(c, r.Owners...)) || p.Holds(authorization.BookingApprove, at(c)))
		people, err := q.ListBookingPeople(ctx, id)
		if err != nil {
			return err
		}
		out.Attendees = httpx.Convert(people, func(y dbgen.ClubBookingPerson) BookingPerson {
			out.People++
			if y.ArrivedAt != nil {
				out.Arrived++
			}
			return BookingPerson{y.Position, y.Name, y.PersonID == nil, y.ArrivedAt}
		})
		events, err := q.ListBookingEvents(ctx, id)
		if err != nil {
			return err
		}
		out.History = httpx.Convert(events, func(e dbgen.ListBookingEventsRow) Happening {
			return Happening{e.Kind, e.Reason, e.DisplayName, e.CreatedAt, e.RefundPercent}
		})
		return notification.Seen(ctx, q, p.UserID, subjectBooking, id)
	})
	return out, err
}

type NewBooking struct {
	// SessionID is a date of an event or class. Otherwise the facility and the start of the slot say what is booked.
	SessionID  *uuid.UUID `json:"session_id"`
	FacilityID *uuid.UUID `json:"facility_id"`
	StartsAt   *time.Time `json:"starts_at"`
	// ResourceID is one court or table. Without it the smallest that fits is taken.
	ResourceID *uuid.UUID `json:"resource_id"`
	// MembershipID is given by staff who book for a member.
	MembershipID *uuid.UUID `json:"membership_id"`
	// PersonIDs are the members who come. The first is responsible, unless the member books it themselves.
	PersonIDs []uuid.UUID `json:"person_ids"`
	Guests    []string    `json:"guests"`
	// Wait puts the booking on the waiting list when there is no place.
	Wait bool `json:"wait"`
}

// target is what somebody wants to book.
type target struct {
	session   dbgen.ClubSession
	title     string
	kind      string // of the bill
	whole     bool
	price     int64
	guestFee  int64
	maxGuests int16
	facility  *dbgen.ClubFacility
}

func errFull() error {
	return apperr.Conflict("NO_PLACE", "There is no place left at this time.")
}

// Book takes places, or a place in the waiting list. All locks are taken in one order: the court or table,
// the session, the membership, and the book of the club last.
func (s *Service) Book(ctx context.Context, p *authorization.Principal, clubID uuid.UUID, in NewBooking, key string) (id uuid.UUID, err error) {
	err = s.within(ctx, p, clubID, authorization.ClubView, func(q *dbgen.Queries, c dbgen.ClubClub) error {
		staff := p.Holds(authorization.BookingCreate, at(c))
		if !staff {
			if err := p.Require(authorization.BookingCreate, at(c, p.UserID)); err != nil {
				return err
			}
			in.MembershipID = nil // Members book on their own.
		}
		id, err = accounting.Once(ctx, q, p, "club.booking.create", key, []any{clubID, in}, func() (uuid.UUID, error) {
			if err := running(c); err != nil {
				return uuid.Nil, err
			}
			return s.book(ctx, q, p, c, in, staff && in.MembershipID != nil)
		})
		return err
	})
	return id, err
}

func (s *Service) book(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, c dbgen.ClubClub, in NewBooking, forOther bool) (uuid.UUID, error) {
	none := uuid.Nil
	var v validate.Validator
	for i := range in.Guests {
		in.Guests[i] = strings.TrimSpace(in.Guests[i])
		v.Text("guests", in.Guests[i], 120)
	}
	v.Check(len(in.PersonIDs) > 0, "person_ids", "Choose which members come.")
	if err := v.Err(); err != nil {
		return none, err
	}
	people := len(in.PersonIDs) + len(in.Guests)
	if people > 5000 {
		return none, accounting.Field("person_ids", "These are too many people.")
	}
	_, loc, err := zone(ctx, q, c)
	if err != nil {
		return none, err
	}
	t, err := s.find(ctx, q, c, in, int16(people), loc) //nolint:gosec // Checked above.
	if err != nil {
		return none, err
	}
	membershipID, booker, err := s.bookFor(ctx, q, p, c, in, forOther)
	if err != nil {
		return none, err
	}
	m, err := q.LockClubMembership(ctx, membershipID)
	if err != nil {
		return none, err
	}
	names, err := peopleOf(ctx, q, m.ID, in.PersonIDs)
	if err != nil {
		return none, err
	}
	if err := mayBook(ctx, q, t, m.ID, forOther, loc); err != nil {
		return none, err
	}
	if len(in.Guests) > int(t.maxGuests) {
		if t.maxGuests == 0 {
			return none, accounting.Field("guests", "Guests are not allowed here.")
		}
		return none, accounting.Field("guests", fmt.Sprintf("At most %d guests can come.", t.maxGuests))
	}
	same := dbgen.PeopleBookedInSessionParams{SessionID: t.session.ID, People: in.PersonIDs, StartsAt: t.session.StartsAt, EndsAt: t.session.EndsAt}
	if t.facility != nil {
		same.FacilityID = t.facility.ID
	}
	if twice, err := q.PeopleBookedInSession(ctx, same); err != nil {
		return none, err
	} else if twice {
		return none, apperr.Conflict("ALREADY_BOOKED", "One of these members has already booked at this time, or waits for a place.")
	}
	places := int16(people) //nolint:gosec // Checked above.
	if t.whole {
		places = t.session.Capacity
	}
	state := booked
	if t.session.Capacity-t.session.Taken < places {
		if !in.Wait {
			return none, errFull()
		}
		if people > int(t.session.Capacity) {
			return none, accounting.Field("person_ids", fmt.Sprintf("At most %d people can come.", t.session.Capacity))
		}
		state = waiting
	}
	b, err := q.AddBooking(ctx, dbgen.AddBookingParams{
		SessionID: t.session.ID, MembershipID: m.ID, PersonID: booker, Places: places, Status: state,
		PriceMinor: price(t.whole, t.price, t.guestFee, len(in.PersonIDs), len(in.Guests)), CreatedBy: p.UserID, ClubID: c.ID,
	})
	if err != nil {
		return none, err
	}
	for i, person := range in.PersonIDs {
		if err := q.AddBookingPerson(ctx, dbgen.AddBookingPersonParams{Position: int16(i + 1), PersonID: &person, Name: names[person], BookingID: b.ID}); err != nil { //nolint:gosec // Checked above.
			return none, err
		}
	}
	for i, guest := range in.Guests {
		if err := q.AddBookingPerson(ctx, dbgen.AddBookingPersonParams{Position: int16(len(in.PersonIDs) + i + 1), Name: guest, BookingID: b.ID}); err != nil { //nolint:gosec // Checked above.
			return none, err
		}
	}
	if err := q.AddBookingEvent(ctx, dbgen.AddBookingEventParams{Kind: state, ByUser: &p.UserID, BookingID: b.ID}); err != nil {
		return none, err
	}
	if state == booked {
		if err := s.take(ctx, q, p.UserID, c, b, t.session, loc); err != nil {
			return none, err
		}
	}
	name := cmp.Or(names[booker], t.title)
	return b.ID, record(ctx, q, p.UserID, c, "booking.create", subjectBooking, b.ID, name, map[string]any{
		"what": t.title, "starts_at": t.session.StartsAt, "people": people, "waiting": state == waiting,
	})
}

// take uses up the places of a booking and makes its bill. The caller holds the lock on the session.
func (s *Service) take(ctx context.Context, q *dbgen.Queries, by uuid.UUID, c dbgen.ClubClub, b dbgen.ClubBooking, x dbgen.ClubSession, loc *time.Location) error {
	if _, err := q.TakePlaces(ctx, dbgen.TakePlacesParams{Places: b.Places, ID: x.ID}); err != nil {
		return err
	}
	r, err := q.GetBooking(ctx, b.ID)
	if err != nil {
		return err
	}
	kind := accounting.Booking
	if x.EventID != nil {
		kind = accounting.Event
	}
	people, err := q.ListBookingPeople(ctx, b.ID)
	if err != nil {
		return err
	}
	title := what(r.EventTitle, r.FacilityName, r.ResourceName) + ", " + x.StartsAt.In(loc).Format("2 January 2006, 15:04")
	text := title + ", 1 person"
	if len(people) != 1 {
		text = fmt.Sprintf("%s, %d people", title, len(people))
	}
	bill, err := charge(ctx, q, by, c, newBill{
		kind: kind, membership: &b.MembershipID, to: r.PersonName, title: title, due: dayAt(x.StartsAt, loc),
		lines: []line{{text, 1, b.PriceMinor}},
	})
	if err != nil || bill == nil {
		return err
	}
	return q.SetBookingBill(ctx, dbgen.SetBookingBillParams{BillID: bill, ID: b.ID})
}

// bookFor finds the membership and the person who is responsible.
func (s *Service) bookFor(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, c dbgen.ClubClub, in NewBooking, forOther bool) (membership, person uuid.UUID, err error) {
	if forOther {
		m, err := q.GetClubMembership(ctx, *in.MembershipID)
		if err := accounting.Found(err, "membership"); err != nil {
			return membership, person, err
		}
		if m.ClubMembership.ClubID != c.ID {
			return membership, person, apperr.NotFound("membership")
		}
		return m.ClubMembership.ID, in.PersonIDs[0], nil
	}
	own, err := mine(ctx, q, p, c.SocietyID)
	if err != nil {
		return membership, person, err
	}
	m := own[c.ID]
	if m == nil {
		return membership, person, apperr.Conflict("NOT_A_MEMBER", "Only members can book. Join the club first.")
	}
	return m.ID, m.PersonID, nil
}

func peopleOf(ctx context.Context, q *dbgen.Queries, membershipID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	rows, err := q.ListClubPeople(ctx, dbgen.ListClubPeopleParams{MembershipID: membershipID})
	if err != nil {
		return nil, err
	}
	all, out := map[uuid.UUID]string{}, map[uuid.UUID]string{}
	for _, x := range rows {
		all[x.ID] = x.Name
	}
	for _, id := range ids {
		name, ok := all[id]
		if _, twice := out[id]; !ok || twice {
			return nil, accounting.Field("person_ids", "Choose people of the membership, each once.")
		}
		out[id] = name
	}
	for id, name := range all { // Whoever books need not come.
		if _, there := out[id]; !there {
			out[id] = name
		}
	}
	return out, nil
}

// mayBook checks the membership and, unless staff book, the rules of the facility.
func mayBook(ctx context.Context, q *dbgen.Queries, t target, membershipID uuid.UUID, staff bool, loc *time.Location) error {
	now := time.Now()
	if staff && !t.session.EndsAt.After(now) || !staff && !t.session.StartsAt.After(now) {
		return apperr.Conflict("TOO_LATE", "This time has already begun or passed.")
	}
	if ok, err := mayUse(ctx, q, membershipID, t.session.StartsAt, loc); err != nil || !ok {
		return cmp.Or(err, error(apperr.Conflict("NOT_COVERED", "The membership does not cover this day. Renew it, or choose an earlier day.")))
	}
	m, err := q.GetClubMembership(ctx, membershipID)
	if err != nil {
		return err
	}
	if m.ClubStanding.Blocked {
		return apperr.Conflict("BILL_LATE", "A bill has been open for too long. Pay it to book again, or talk to the club.")
	}
	if staff || t.facility == nil {
		return nil
	}
	if last := dayAt(now, loc).Time.AddDate(0, 0, int(t.facility.BookAheadDays)); dayAt(t.session.StartsAt, loc).Time.After(last) {
		return apperr.Conflict("TOO_EARLY", fmt.Sprintf("This can be booked at most %d days ahead.", t.facility.BookAheadDays))
	}
	if t.facility.MaxOpen != nil {
		n, err := q.CountOpenBookings(ctx, dbgen.CountOpenBookingsParams{MembershipID: membershipID, FacilityID: t.facility.ID})
		if err != nil {
			return err
		}
		if n >= int64(*t.facility.MaxOpen) {
			return apperr.Conflict("TOO_MANY", fmt.Sprintf("You can have %d open bookings here. Use or cancel one first.", *t.facility.MaxOpen))
		}
	}
	return nil
}

func mayUse(ctx context.Context, q *dbgen.Queries, membershipID uuid.UUID, when time.Time, loc *time.Location) (bool, error) {
	return q.IsMemberOn(ctx, dbgen.IsMemberOnParams{MembershipID: membershipID, Day: dayAt(when, loc)})
}

// find locks the session that is wanted. The first booking of a slot makes its session, while the court or
// table is locked, so that two people never make one each.
func (s *Service) find(ctx context.Context, q *dbgen.Queries, c dbgen.ClubClub, in NewBooking, people int16, loc *time.Location) (t target, err error) {
	if in.SessionID != nil {
		return findEvent(ctx, q, c, *in.SessionID)
	}
	if in.FacilityID == nil || in.StartsAt == nil {
		return t, accounting.Field("starts_at", "Choose a time.")
	}
	f, err := q.GetFacility(ctx, *in.FacilityID)
	if err := accounting.Found(err, "facility"); err != nil {
		return t, err
	}
	if f.ClubID != c.ID || f.Status != active {
		return t, apperr.NotFound("facility")
	}
	tables, err := q.LockResources(ctx, dbgen.LockResourcesParams{FacilityID: f.ID, People: people, Only: in.ResourceID})
	if err != nil {
		return t, err
	}
	if len(tables) == 0 {
		return t, tooMany(ctx, q, f.ID, in.ResourceID)
	}
	// What the club decides about the facility cannot change any more once its courts are locked.
	if f, err = q.GetFacility(ctx, f.ID); err != nil {
		return t, err
	}
	hours, err := q.ListHours(ctx, f.ID)
	if err != nil {
		return t, err
	}
	slots := slotsOf(dayAt(*in.StartsAt, loc), loc, hours, f.SlotMinutes)
	i := slices.IndexFunc(slots, func(x slot) bool { return x.start.Equal(*in.StartsAt) })
	if i < 0 {
		return t, accounting.Field("starts_at", "Choose one of the times that are offered.")
	}
	x := slots[i]
	closures, err := q.ListClosures(ctx, dbgen.ListClosuresParams{FacilityID: f.ID, After: x.start})
	if err != nil {
		return t, err
	}
	if by := closed(x, closures); by != nil {
		return t, apperr.Conflict("CLOSED", "This is closed at that time: "+by.Reason)
	}
	t = target{title: f.Name, kind: accounting.Booking, whole: f.Whole, price: f.PriceMinor, guestFee: f.GuestFeeMinor, maxGuests: f.MaxGuests, facility: &f}
	var full *dbgen.ClubSession
	for _, r := range tables {
		there, err := q.OverlappingSession(ctx, dbgen.OverlappingSessionParams{ResourceID: &r.ID, StartsAt: x.start, EndsAt: x.end})
		if err != nil {
			return t, err
		}
		if len(there) == 0 {
			t.session, err = q.AddSession(ctx, dbgen.AddSessionParams{
				TenantID: c.TenantID, SocietyID: c.SocietyID, ClubID: c.ID, ResourceID: &r.ID, StartsAt: x.start, EndsAt: x.end, Capacity: r.Capacity,
			})
			return t, err
		}
		if e := there[0]; len(there) == 1 && e.EventID == nil && e.StartsAt.Equal(x.start) && e.EndsAt.Equal(x.end) {
			if free := e.Capacity - e.Taken; !f.Whole && free >= people || f.Whole && e.Taken == 0 {
				t.session = e
				return t, nil
			}
			full = cmp.Or(full, &e)
		}
	}
	if full == nil {
		return t, errFull()
	}
	t.session = *full // To wait for.
	return t, nil
}

// tooMany says for how many people the largest table or court is.
func tooMany(ctx context.Context, q *dbgen.Queries, facilityID uuid.UUID, only *uuid.UUID) error {
	all, err := q.ListResources(ctx, facilityID)
	if err != nil {
		return err
	}
	var most int16
	for _, r := range all {
		if r.Status == active && (only == nil || r.ID == *only) {
			most = max(most, r.Capacity)
		}
	}
	if most == 0 {
		return apperr.Conflict("CLOSED", "This is closed.")
	}
	return accounting.Field("person_ids", fmt.Sprintf("At most %d people can come.", most))
}

func findEvent(ctx context.Context, q *dbgen.Queries, c dbgen.ClubClub, id uuid.UUID) (t target, err error) {
	t.session, err = q.LockSession(ctx, id)
	if err := accounting.Found(err, "date"); err != nil {
		return t, err
	}
	if t.session.ClubID != c.ID || t.session.EventID == nil {
		return t, apperr.NotFound("date")
	}
	if t.session.Status != open {
		return t, apperr.Conflict("CANCELLED", "The club has cancelled this.")
	}
	e, err := q.GetClubEvent(ctx, *t.session.EventID)
	x := e.ClubEvent
	t.title, t.kind, t.price, t.guestFee, t.maxGuests = x.Title, accounting.Event, x.PriceMinor, x.GuestFeeMinor, x.MaxGuests
	return t, err
}

// lockBooking locks the session of a booking and then the booking.
func lockBooking(ctx context.Context, q *dbgen.Queries, id, sessionID uuid.UUID) (x dbgen.ClubSession, b dbgen.ClubBooking, err error) {
	if x, err = q.LockSession(ctx, sessionID); err == nil {
		b, err = q.LockBooking(ctx, id)
	}
	return x, b, err
}

// TakePlace is for someone who waits when a place became free too late to be given out.
func (s *Service) TakePlace(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, c, err := loadBooking(ctx, q, p, id, authorization.BookingCreate)
		if err != nil {
			return err
		}
		x, b, err := lockBooking(ctx, q, id, r.ClubSession.ID)
		if err != nil {
			return err
		}
		if b.Status != waiting || x.Status != open {
			return apperr.Conflict("INVALID_TRANSITION", "This booking no longer waits for a place.")
		}
		if x.Capacity-x.Taken < b.Places {
			return errFull()
		}
		_, loc, err := zone(ctx, q, c)
		if err != nil {
			return err
		}
		if err := mayBook(ctx, q, target{session: x}, b.MembershipID, p.Holds(authorization.BookingCreate, at(c)), loc); err != nil {
			return err
		}
		return s.moveUp(ctx, q, p.UserID, c, b, x, loc)
	})
}

// moveUp gives a place to someone who waited. By is nil when the application does it.
func (s *Service) moveUp(ctx context.Context, q *dbgen.Queries, by uuid.UUID, c dbgen.ClubClub, b dbgen.ClubBooking, x dbgen.ClubSession, loc *time.Location) error {
	if err := q.MoveUpBooking(ctx, b.ID); err != nil {
		return err
	}
	if err := q.AddBookingEvent(ctx, dbgen.AddBookingEventParams{Kind: "moved_up", ByUser: authorization.Ref(by), BookingID: b.ID}); err != nil {
		return err
	}
	return s.take(ctx, q, cmp.Or(by, b.CreatedBy), c, b, x, loc)
}

// fill gives free places to those who wait, first come first served, to whom they are enough for. Shortly
// before the start it only tells them, because they may no longer count on it.
func (s *Service) fill(ctx context.Context, q *dbgen.Queries, c dbgen.ClubClub, sessionID uuid.UUID) error {
	x, err := q.LockSession(ctx, sessionID)
	if err != nil || x.Status != open || !x.StartsAt.After(time.Now()) {
		return err
	}
	list, err := q.ListWaiting(ctx, sessionID)
	if err != nil || len(list) == 0 {
		return err
	}
	_, loc, err := zone(ctx, q, c)
	if err != nil {
		return err
	}
	give := time.Now().Before(x.StartsAt.Add(-time.Duration(c.WaitlistUntilHours) * time.Hour))
	for _, b := range list {
		if x.Capacity-x.Taken < b.Places {
			continue
		}
		if err := mayBook(ctx, q, target{session: x}, b.MembershipID, false, loc); apperr.Refused(err) {
			continue
		} else if err != nil {
			return err
		}
		r, err := q.GetBooking(ctx, b.ID)
		if err != nil {
			return err
		}
		when := x.StartsAt.In(loc).Format("2 January, 15:04")
		title := fmt.Sprintf("A place is free: %s on %s. Whoever takes it first gets it", what(r.EventTitle, r.FacilityName, r.ResourceName), when)
		if give {
			if err := s.moveUp(ctx, q, uuid.Nil, c, b, x, loc); err != nil {
				return err
			}
			x.Taken += b.Places
			title = fmt.Sprintf("You got a place: %s on %s", what(r.EventTitle, r.FacilityName, r.ResourceName), when)
		}
		if err := tellMembers(ctx, q, c, b.MembershipID, uuid.Nil, notification.Announcement{
			Title: title, Path: bookingPath(b.ID), SubjectType: subjectBooking, SubjectID: b.ID, AlwaysEmail: give,
		}, true); err != nil {
			return err
		}
	}
	return nil
}

func bookingPath(id uuid.UUID) string { return "/bookings/" + id.String() }

type Cancellation struct {
	Reason *string `json:"reason"`
	// RefundPercent overrules what the rules say. Only those who approve bookings can.
	RefundPercent *int16 `json:"refund_percent"`
}

// CancelBooking gives the places back. The rules of the club say how much of the price goes with them.
func (s *Service) CancelBooking(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Cancellation) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, c, err := loadBooking(ctx, q, p, id, authorization.BookingCreate)
		if err != nil {
			return err
		}
		x, b, err := lockBooking(ctx, q, id, r.ClubSession.ID)
		if err != nil {
			return err
		}
		if b.Status != booked && b.Status != waiting {
			return apperr.Conflict("INVALID_TRANSITION", "This booking was already used or cancelled.")
		}
		percent := refundPercent(b, x.StartsAt, time.Now())
		in.Reason = validate.Clean(in.Reason)
		approve := p.Require(authorization.BookingApprove, at(c))
		if in.RefundPercent != nil && *in.RefundPercent != percent {
			if approve != nil {
				return approve
			}
			percent = *in.RefundPercent
			var v validate.Validator
			v.Check(percent >= 0 && percent <= 100, "refund_percent", "Enter a number from 0 to 100.")
			v.Check(in.Reason != nil, "reason", "Say why the rules do not count here.")
			if err := v.Err(); err != nil {
				return err
			}
		}
		var v validate.Validator
		v.Optional("reason", in.Reason, 300)
		if err := v.Err(); err != nil {
			return err
		}
		if !x.StartsAt.After(time.Now()) && approve != nil {
			return apperr.Conflict("TOO_LATE", "This time has already begun or passed.")
		}
		if err := s.cancel(ctx, q, p, c, id, percent, deref(in.Reason)); err != nil {
			return err
		}
		return s.release(ctx, q, c, x.ID)
	})
}

// release passes on the places that a cancellation left, or makes the time free for something else.
func (s *Service) release(ctx context.Context, q *dbgen.Queries, c dbgen.ClubClub, sessionID uuid.UUID) error {
	if err := s.fill(ctx, q, c, sessionID); err != nil {
		return err
	}
	return q.ReleaseSession(ctx, sessionID)
}

// cancel ends one booking. The caller holds the lock on the session, and fills the place if it wants to.
func (s *Service) cancel(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, c dbgen.ClubClub, id uuid.UUID, percent int16, reason string) error {
	b, err := q.LockBooking(ctx, id)
	if err != nil || b.Status == cancelled {
		return err
	}
	event := dbgen.AddBookingEventParams{Kind: cancelled, ByUser: &p.UserID, BookingID: id, Reason: validate.Clean(&reason)}
	if b.BillID != nil {
		event.RefundPercent = &percent
	}
	if err := q.CancelBooking(ctx, id); err != nil {
		return err
	}
	if err := q.AddBookingEvent(ctx, event); err != nil {
		return err
	}
	if b.Status != waiting {
		if _, err := q.TakePlaces(ctx, dbgen.TakePlacesParams{Places: -b.Places, ID: b.SessionID}); err != nil {
			return err
		}
	}
	r, err := q.GetBooking(ctx, id)
	if err != nil {
		return err
	}
	if b.BillID != nil && percent > 0 {
		if _, err := takeOff(ctx, q, p.UserID, c, *b.BillID, share(b.PriceMinor, percent), "The booking was cancelled"); err != nil {
			return err
		}
	}
	name := what(r.EventTitle, r.FacilityName, r.ResourceName)
	if !slices.Contains(r.Owners, p.UserID) {
		_, loc, err := zone(ctx, q, c)
		if err != nil {
			return err
		}
		if err := tellMembers(ctx, q, c, b.MembershipID, p.UserID, notification.Announcement{
			Title: fmt.Sprintf("Your booking was cancelled: %s on %s", name, r.ClubSession.StartsAt.In(loc).Format("2 January, 15:04")),
			Path:  bookingPath(id), SubjectType: subjectBooking, SubjectID: id, AlwaysEmail: true,
		}, true); err != nil {
			return err
		}
	}
	return record(ctx, q, p.UserID, c, "booking.cancel", subjectBooking, id, r.PersonName, map[string]any{
		"what": name, "starts_at": r.ClubSession.StartsAt, "refund_percent": percent, "reason": reason,
	})
}

// cancelSessions cancels times with everything that is booked in them, and returns how many bookings that
// were. They are locked first and in one order; the book of the club comes after all of them.
func (s *Service) cancelSessions(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, c dbgen.ClubClub, ids []uuid.UUID, reason string) (int, error) {
	for _, id := range ids {
		if _, err := q.LockSession(ctx, id); err != nil {
			return 0, err
		}
	}
	n := 0
	for _, id := range ids {
		bookings, err := q.ListActiveBookings(ctx, id)
		if err != nil {
			return n, err
		}
		for _, b := range bookings {
			if err := s.cancel(ctx, q, p, c, b, 100, reason); err != nil {
				return n, err
			}
			n++
		}
		if err := q.CancelSession(ctx, dbgen.CancelSessionParams{Reason: &reason, ID: id}); err != nil {
			return n, err
		}
	}
	return n, nil
}

type Arrival struct {
	// Positions are those of the people who are here. An empty list means everyone.
	Positions []int32 `json:"positions"`
}

// CheckIn records who came. Without a valid membership nobody gets in.
func (s *Service) CheckIn(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Arrival) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, c, err := loadBooking(ctx, q, p, id, authorization.BookingCheckin)
		if err != nil {
			return err
		}
		x, b, err := lockBooking(ctx, q, id, r.ClubSession.ID)
		if err != nil {
			return err
		}
		_, loc, err := zone(ctx, q, c)
		if err != nil {
			return err
		}
		now := time.Now()
		switch {
		case b.Status != booked && b.Status != arrived:
			return apperr.Conflict("NOT_BOOKED", "This booking has no place.")
		case !x.EndsAt.After(now):
			return apperr.Conflict("TOO_LATE", "This time has passed.")
		case dayAt(x.StartsAt, loc).Time.After(dayAt(now, loc).Time):
			return apperr.Conflict("TOO_EARLY", "This booking is for another day.")
		}
		if ok, err := mayUse(ctx, q, b.MembershipID, x.StartsAt, loc); err != nil || !ok {
			return cmp.Or(err, error(apperr.Conflict("NOT_COVERED", "This membership is suspended or over.")))
		}
		people, err := q.ListBookingPeople(ctx, id)
		if err != nil {
			return err
		}
		if len(in.Positions) == 0 {
			for _, y := range people {
				in.Positions = append(in.Positions, int32(y.Position))
			}
		}
		n, err := q.Arrive(ctx, dbgen.ArriveParams{ArrivedBy: &p.UserID, BookingID: id, Positions: in.Positions})
		if err != nil || n == 0 { // They were already here.
			return err
		}
		if b.Status == booked {
			if err := q.MarkArrived(ctx, id); err != nil {
				return err
			}
		}
		if err := q.AddBookingEvent(ctx, dbgen.AddBookingEventParams{Kind: arrived, ByUser: &p.UserID, BookingID: id}); err != nil {
			return err
		}
		return record(ctx, q, p.UserID, c, "booking.check_in", subjectBooking, id, r.PersonName, map[string]any{"people": n})
	})
}
