package amenity

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// States of a booking.
const (
	requested = "requested"
	booked    = "booked"
	declined  = "declined"
	cancelled = "cancelled"

	approved = "approved"
)

const (
	maxReason = 500
	// farAhead is how far ahead even the office books.
	farAhead = 366
	most     = 500
)

type ExtraWanted struct {
	Name     string `json:"name"`
	Quantity int16  `json:"quantity"`
}

type NewBooking struct {
	UnitID   uuid.UUID     `json:"unit_id"`
	StartsAt time.Time     `json:"starts_at"`
	Slots    int           `json:"slots"`
	People   int16         `json:"people"`
	Purpose  *string       `json:"purpose"`
	Extras   []ExtraWanted `json:"extras"`
	// PriceMinor is what the person was told that each time costs.
	PriceMinor int64 `json:"price_minor"`
	// Weeks is how many times it is booked, once a week. One is a single booking.
	Weeks int `json:"weeks"`
	// SkipTaken books the free weeks of a series when some are not.
	SkipTaken bool `json:"skip_taken"`
}

func (in *NewBooking) check(d details) error {
	in.Purpose = validate.Clean(in.Purpose)
	var v validate.Validator
	v.Optional("purpose", in.Purpose, 300)
	v.Check(in.Slots >= 1 && in.Slots <= int(d.MaxSlots), "slots", fmt.Sprintf("Choose at most %d in a row.", d.MaxSlots))
	v.Check(in.People >= 1 && in.People <= d.MaxPeople, "people", fmt.Sprintf("There is room for at most %d people.", d.MaxPeople))
	weeks := 1
	if d.CanRepeat {
		weeks = repeatWithin/7 + 1
	}
	v.Check(in.Weeks >= 1 && in.Weeks <= weeks, "weeks", fmt.Sprintf("This can be booked at most %d times in a row.", weeks))
	return v.Err()
}

// What only one week of a series may run into. The words differ, but the codes are the same.
var (
	errTaken = apperr.Conflict("TIME_TAKEN", "")
	errLimit = apperr.Conflict("LIMIT_REACHED", "")
)

// extrasOf works out the lines for what is added to a booking.
func extrasOf(ctx context.Context, q *dbgen.Queries, placeID uuid.UUID, wanted []ExtraWanted) ([]Item, error) {
	rows, err := q.ListPlaceExtras(ctx, []uuid.UUID{placeID})
	if err != nil {
		return nil, err
	}
	out, seen := []Item{}, map[string]bool{}
	for _, w := range wanted {
		if w.Quantity == 0 {
			continue
		}
		i := slices.IndexFunc(rows, func(e dbgen.AmenityExtra) bool { return e.Name == w.Name })
		if i < 0 || seen[w.Name] {
			return nil, accounting.Field("extras", "Choose extras from the list.")
		}
		if w.Quantity < 0 || w.Quantity > rows[i].MaxQuantity {
			return nil, accounting.Field("extras", fmt.Sprintf("At most %d can be booked of this: %s", rows[i].MaxQuantity, w.Name))
		}
		seen[w.Name] = true
		out = append(out, Item{Description: w.Name, Quantity: w.Quantity, AmountMinor: rows[i].PriceMinor * int64(w.Quantity), Extra: true})
	}
	return out, nil
}

// booker is for whom something is booked, and by whom.
type booker struct {
	unit   dbgen.GetUnitRow
	since  pgtype.Date
	owners []uuid.UUID
	// own is true for someone of the household itself, whom the limits of the place bind.
	own bool
}

func bookerOf(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, society dbgen.PlatformSociety, unitID uuid.UUID) (b booker, err error) {
	noSuch := accounting.Field("unit_id", "Choose a home from the list.")
	if b.unit, err = q.GetUnit(ctx, unitID); database.IsNoRows(err) || err == nil && b.unit.SocietyID != society.ID {
		return b, noSuch
	}
	if err != nil {
		return b, err
	}
	people, err := q.ListHosts(ctx, []uuid.UUID{unitID})
	if err != nil {
		return b, err
	}
	for _, person := range people {
		b.since = person.Since
		if person.UserID != nil {
			b.owners = append(b.owners, *person.UserID)
		}
	}
	b.own = slices.Contains(b.owners, p.UserID)
	if err := p.Require(authorization.PlaceBookingCreate, at(society.TenantID, society.ID, b.owners...)); err != nil {
		return b, noSuch
	}
	if len(people) == 0 {
		return b, accounting.Field("unit_id", "Nobody is recorded for this home.")
	}
	return b, nil
}

// Book takes one or more times for a home. It returns the first of a series.
func (s *Service) Book(ctx context.Context, p *authorization.Principal, placeID uuid.UUID, in NewBooking, key string) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		x, society, err := loadPlace(ctx, q, p, placeID, authorization.PlaceView)
		if err != nil {
			return err
		}
		id, err = accounting.Once(ctx, q, p, "amenity.booking.create", key, struct {
			PlaceID uuid.UUID
			In      NewBooking
		}{placeID, in}, func() (uuid.UUID, error) { return book(ctx, q, p, society, x.ID, in) })
		return err
	})
	return id, err
}

func book(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, society dbgen.PlatformSociety, placeID uuid.UUID, in NewBooking) (uuid.UUID, error) {
	who, err := bookerOf(ctx, q, p, society, in.UnitID)
	if err != nil {
		return uuid.Nil, err
	}
	x, err := q.LockPlace(ctx, placeID)
	if err != nil {
		return uuid.Nil, err
	}
	if x.Status != active {
		return uuid.Nil, apperr.Conflict("PLACE_CLOSED", "This can no longer be booked.")
	}
	if x.GroupID != nil {
		if _, err := q.LockPlaceGroup(ctx, *x.GroupID); err != nil {
			return uuid.Nil, err
		}
	}
	now := time.Now()
	d, err := detailsOf(ctx, q, x, society.Timezone, now)
	if err != nil {
		return uuid.Nil, err
	}
	if err := in.check(d); err != nil {
		return uuid.Nil, err
	}
	if who.own {
		if err := notLate(ctx, q, society.ID, in.UnitID, dayAt(now, d.loc)); err != nil {
			return uuid.Nil, err
		}
		if err := notPaused(ctx, q, in.UnitID, who.since, d.loc); err != nil {
			return uuid.Nil, err
		}
	}
	extras, err := extrasOf(ctx, q, x.ID, in.Extras)
	if err != nil {
		return uuid.Nil, err
	}

	status := booked
	if x.NeedsApproval && (who.own || !p.Holds(authorization.PlaceBookingApprove, tenancy.At(society))) {
		status = requested
	}
	row := dbgen.AddPlaceBookingParams{
		TenantID: x.TenantID, SocietyID: x.SocietyID, PlaceID: x.ID, UnitID: in.UnitID, HouseholdSince: who.since, People: in.People, Purpose: in.Purpose,
		Status: status, DepositMinor: x.DepositMinor, FreeCancelHours: x.FreeCancelHours, KeepPercent: x.KeepPercent, CreatedBy: p.UserID,
	}
	if in.Weeks > 1 {
		row.SeriesID = ptr(uuid.New())
	}
	var made []dbgen.AmenityBooking
	var refused []string
	local := in.StartsAt.In(d.loc)
	for week := range in.Weeks {
		start := time.Date(local.Year(), local.Month(), local.Day()+7*week, local.Hour(), local.Minute(), local.Second(), local.Nanosecond(), d.loc)
		if why := d.outOfReach(start, week, who.own, now); why != nil {
			return uuid.Nil, why
		}
		b, err := d.take(ctx, q, row, start, in, extras, who.own)
		if in.Weeks > 1 && (errors.Is(err, errTaken) || errors.Is(err, errLimit)) {
			refused = append(refused, start.Format("2 January"))
			continue
		}
		if err != nil {
			return uuid.Nil, err
		}
		made = append(made, b)
	}
	if len(made) == 0 {
		return uuid.Nil, apperr.Conflict("TIME_TAKEN", "None of these times is free. Choose another.")
	}
	if len(refused) > 0 && !in.SkipTaken {
		return uuid.Nil, apperr.Conflict("SOME_TAKEN", "These days are not free: "+strings.Join(refused, ", "))
	}
	first := made[0]
	for _, b := range made {
		if err := watch(ctx, q, b); err != nil {
			return uuid.Nil, err
		}
	}
	// Somebody may have been offered a longer time than they booked.
	if err := offerFree(ctx, q, x.ID); err != nil {
		return uuid.Nil, err
	}
	if err := tellBooked(ctx, q, p, who, x, d.loc, made); err != nil {
		return uuid.Nil, err
	}
	return first.ID, record(ctx, q, &p.UserID, x.TenantID, x.SocietyID, "booking.create", "place_booking", first.ID, title(x.Name, who.unit.Code, first.StartsAt, d.loc),
		map[string]any{"status": status, "times": len(made), "price_minor": first.PriceMinor, "for_others": !who.own})
}

// notLate refuses a home whose bills are late, if the society wants that. The words tell no tenant what the owner owes.
func notLate(ctx context.Context, q *dbgen.Queries, societyID, unitID uuid.UUID, today pgtype.Date) error {
	rules, err := loadSettings(ctx, q, societyID)
	if err != nil || !rules.BlockLateDues {
		return err
	}
	late, err := q.IsUnitLate(ctx, dbgen.IsUnitLateParams{UnitID: unitID, Before: accounting.Day(today.Time.AddDate(0, 0, -int(rules.BlockAfterDays)))})
	if err == nil && late {
		err = apperr.Conflict("BOOKING_PAUSED", "Bookings are paused for this home. Talk to the office.")
	}
	return err
}

// outOfReach refuses times that have begun or are too far ahead. A series may go on beyond how far ahead a
// single time can be booked.
func (d details) outOfReach(start time.Time, week int, own bool, now time.Time) error {
	if !start.After(now) {
		return apperr.Conflict("TIME_OVER", "This time has already begun. Choose another.")
	}
	days := farAhead
	if own {
		days = int(d.BookAheadDays)
		if week > 0 {
			days = max(days, repeatWithin)
		}
	}
	if !start.Before(midnight(dayAt(now, d.loc), days+1, d.loc)) {
		return apperr.Conflict("TOO_FAR_AHEAD", fmt.Sprintf("This can be booked at most %d days ahead.", days))
	}
	return nil
}

// take books one time, if it is free. The caller holds the row of the place.
func (d details) take(ctx context.Context, q *dbgen.Queries, row dbgen.AddPlaceBookingParams, start time.Time, in NewBooking, extras []Item, own bool) (b dbgen.AmenityBooking, err error) {
	slots := inARow(start, in.Slots, d.loc, d.hours, d.SlotMinutes)
	if slots == nil {
		return b, accounting.Field("starts_at", "Choose a time from the list.")
	}
	row.StartsAt, row.EndsAt = slots[0].start, slots[len(slots)-1].end
	row.FreeFrom = row.EndsAt.Add(d.gap())
	if closed(row.StartsAt, row.EndsAt, d.closures) != nil {
		return b, apperr.Conflict("TIME_TAKEN", "It is closed at this time. Choose another.")
	}
	if own {
		if err := d.withinLimit(ctx, q, row.UnitID, start); err != nil {
			return b, err
		}
	}
	taken, err := q.ListTakenSpots(ctx, dbgen.ListTakenSpotsParams{PlaceID: d.ID, FromTime: row.StartsAt, UntilTime: row.FreeFrom})
	if err != nil {
		return b, err
	}
	held := d.heldFor(row.StartsAt, row.EndsAt, []uuid.UUID{row.UnitID})
	// Spots above the limit are still taken after the office has lowered it.
	for spot := int16(1); len(taken)+held < int(d.BookingsAtOnce) && spot <= d.BookingsAtOnce && row.Spot == 0; spot++ {
		if !slices.Contains(taken, spot) {
			row.Spot = spot
		}
	}
	if row.Spot == 0 && held > 0 {
		return b, apperr.Conflict("TIME_TAKEN", "This time is kept for somebody from the waiting list. Choose another, or wait as well.")
	}
	if row.Spot == 0 {
		return b, apperr.Conflict("TIME_TAKEN", "Someone else has just taken this time. Choose another.")
	}
	items := priced(slots, d)
	items = append(items, extras...)
	for _, i := range items {
		row.PriceMinor += i.AmountMinor
	}
	if row.PriceMinor != in.PriceMinor {
		return b, apperr.New(http.StatusConflict, "PRICE_CHANGED", "The price has changed. Look at it again before you book.")
	}
	if row.PriceMinor > 0 {
		row.BookID, row.AccountID = d.BookID, d.AccountID
	}
	if row.Status == booked {
		row.ChargeMinor = row.PriceMinor
	}
	if b, err = q.AddPlaceBooking(ctx, row); err != nil {
		return b, err
	}
	for i, item := range items {
		if err := q.AddPlaceBookingItem(ctx, dbgen.AddPlaceBookingItemParams{
			TenantID: b.TenantID, SocietyID: b.SocietyID, BookingID: b.ID, Position: int16(i + 1), Description: item.Description, //nolint:gosec // Few.
			Quantity: item.Quantity, AmountMinor: item.AmountMinor, Extra: item.Extra,
		}); err != nil {
			return b, err
		}
	}
	if err := q.MarkWaitingBooked(ctx, dbgen.MarkWaitingBookedParams{PlaceID: b.PlaceID, UnitID: b.UnitID, FromTime: b.StartsAt, UntilTime: b.EndsAt}); err != nil {
		return b, err
	}
	return b, happened(ctx, q, b, row.Status, nil, nil, &row.CreatedBy)
}

// withinLimit refuses a home that has booked as often as it may in the month of a time: this place, or all of its group.
func (d details) withinLimit(ctx context.Context, q *dbgen.Queries, unitID uuid.UUID, start time.Time) error {
	day := start.In(d.loc)
	month := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, d.loc)
	next := month.AddDate(0, 1, 0)
	if d.MaxPerMonth != nil {
		n, err := q.CountPlaceBookings(ctx, dbgen.CountPlaceBookingsParams{PlaceID: d.ID, UnitID: unitID, FromTime: month, UntilTime: next})
		if err != nil {
			return err
		}
		if n >= int64(*d.MaxPerMonth) {
			return apperr.Conflict("LIMIT_REACHED", fmt.Sprintf("Your home can book this at most %d times in a month.", *d.MaxPerMonth))
		}
	}
	if d.GroupID == nil {
		return nil
	}
	group, err := q.GetPlaceGroup(ctx, *d.GroupID)
	if err != nil {
		return err
	}
	n, err := q.CountGroupBookings(ctx, dbgen.CountGroupBookingsParams{GroupID: group.ID, UnitID: unitID, FromTime: month, UntilTime: next})
	if err == nil && n >= int64(group.MaxPerMonth) {
		err = apperr.Conflict("LIMIT_REACHED", fmt.Sprintf("Your home can book at most %d times in a month, counting all of these together: %s", group.MaxPerMonth, group.Name))
	}
	return err
}

// priced puts slots of the same price together.
func priced(slots []slot, d details) []Item {
	var out []Item
	each := int64(-1)
	for _, s := range slots {
		price := priceOf(s, d.loc, d.PriceMinor, d.prices)
		if price != each {
			out, each = append(out, Item{Description: d.Name}), price
		}
		last := &out[len(out)-1]
		last.Quantity++
		last.AmountMinor += price
	}
	return out
}

func happened(ctx context.Context, q *dbgen.Queries, b dbgen.AmenityBooking, kind string, reason *string, keep *int64, by *uuid.UUID) error {
	return q.AddPlaceBookingEvent(ctx, dbgen.AddPlaceBookingEventParams{
		TenantID: b.TenantID, SocietyID: b.SocietyID, BookingID: b.ID, Kind: kind, Reason: reason, KeptMinor: keep, ByUser: by,
	})
}

func when(t time.Time, loc *time.Location) string { return t.In(loc).Format("2 January, 15:04") }

func title(place, unit string, start time.Time, loc *time.Location) string {
	return place + ", " + unit + ", " + start.In(loc).Format("2 January 2006, 15:04")
}

// tellBooked informs the household, whoever has to approve, and the owners of the home who will get the bill.
func tellBooked(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, who booker, x dbgen.AmenityPlace, loc *time.Location, made []dbgen.AmenityBooking) error {
	b := made[0]
	at := when(b.StartsAt, loc)
	if b.Status == requested {
		if len(made) > 1 {
			at = fmt.Sprintf("%s, and %d more times", at, len(made)-1)
		}
		return notification.Announce(ctx, q, b.TenantID, notification.Announcement{
			SocietyID: b.SocietyID, Topic: notification.Requests, Permission: authorization.PlaceBookingApprove, Path: "/place-bookings/" + b.ID.String(),
			SubjectType: "place_booking", SubjectID: b.ID, Title: fmt.Sprintf("%s would like to book %s on %s", who.unit.Code, x.Name, at),
		})
	}
	if err := tell(ctx, q, b, who.owners, p.UserID, fmt.Sprintf("Your home has booked %s on %s", x.Name, at)); err != nil {
		return err
	}
	return tellPayers(ctx, q, b, who.owners, x.Name, who.unit.Code)
}

// tellPayers informs the owners of a home that is let. They get the bill for what the tenants booked.
func tellPayers(ctx context.Context, q *dbgen.Queries, b dbgen.AmenityBooking, household []uuid.UUID, place, unit string) error {
	if b.PriceMinor == 0 {
		return nil
	}
	owners, err := q.ListUnitOwnerLogins(ctx, b.UnitID)
	if err != nil {
		return err
	}
	for _, id := range owners {
		if slices.Contains(household, id) {
			continue
		}
		if err := notification.Announce(ctx, q, b.TenantID, notification.Announcement{
			SocietyID: b.SocietyID, Topic: notification.Bills, UserID: &id, Path: "/bills", SubjectType: "place_booking", SubjectID: b.ID,
			Title: fmt.Sprintf("Your tenants booked %s for %s. The next bill can include the price", place, unit),
		}); err != nil {
			return err
		}
	}
	return nil
}

func tell(ctx context.Context, q *dbgen.Queries, b dbgen.AmenityBooking, people []uuid.UUID, except uuid.UUID, title string) error {
	people = slices.DeleteFunc(slices.Clone(people), func(id uuid.UUID) bool { return id == except })
	return tellAbout(ctx, q, b.TenantID, b.SocietyID, "/place-bookings/"+b.ID.String(), "place_booking", b.ID, people, title)
}

func tellAbout(ctx context.Context, q *dbgen.Queries, tenantID, societyID uuid.UUID, path, kind string, id uuid.UUID, people []uuid.UUID, title string) error {
	for _, person := range people {
		if err := notification.Announce(ctx, q, tenantID, notification.Announcement{
			SocietyID: societyID, Topic: notification.Requests, UserID: &person, Path: path, SubjectType: kind, SubjectID: id, Title: title,
		}); err != nil {
			return err
		}
	}
	return nil
}

type BookingListItem struct {
	ID           uuid.UUID `json:"id"`
	PlaceID      uuid.UUID `json:"place_id"`
	PlaceName    string    `json:"place_name"`
	UnitCode     string    `json:"unit_code"`
	StartsAt     time.Time `json:"starts_at"`
	EndsAt       time.Time `json:"ends_at"`
	People       int16     `json:"people"`
	Status       string    `json:"status"`
	PriceMinor   int64     `json:"price_minor"`
	ChargeMinor  int64     `json:"charge_minor"`
	DepositMinor int64     `json:"deposit_minor"`
	// DepositHeldMinor is empty until the office has taken it.
	DepositHeldMinor *int64 `json:"deposit_held_minor"`
	Repeats          bool   `json:"repeats"`
	Billed           bool   `json:"billed"`
	// Came is empty until somebody marked it.
	Came *bool `json:"came"`
}

type Bookings struct {
	Currency string            `json:"currency"`
	Items    []BookingListItem `json:"items"`
	// More is true when there are more than this list holds.
	More bool `json:"more"`
}

func (s *Service) getBookings(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		ctx, p, query := r.Context(), authorization.FromContext(r.Context()), r.URL.Query()
		societyID, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		var days [2]pgtype.Date
		for i, name := range []string{"from", "until"} {
			if text := query.Get(name); text != "" {
				t, err := time.Parse(time.DateOnly, text)
				if err != nil {
					return apperr.BadRequest("This " + name + " is not a date.")
				}
				days[i] = accounting.Day(t)
			}
		}
		var place *uuid.UUID
		if text := query.Get("place_id"); text != "" {
			id, err := uuid.Parse(text)
			if err != nil {
				return apperr.BadRequest("This place_id is not valid.")
			}
			place = &id
		}
		out := Bookings{}
		if err := s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
			society, err := tenancy.LoadSociety(ctx, q, p, societyID)
			if err != nil {
				return err
			}
			if err := p.RequireSomewhere(authorization.PlaceBookingView); err != nil {
				return err
			}
			loc, err := time.LoadLocation(society.Timezone)
			if err != nil {
				return err
			}
			if !days[0].Valid {
				days[0] = dayAt(time.Now(), loc)
			}
			if !days[1].Valid {
				days[1] = accounting.Day(days[0].Time.AddDate(1, 0, 1))
			}
			in := dbgen.ListPlaceBookingsParams{
				SocietyID: societyID, FromTime: midnight(days[0], 0, loc), UntilTime: midnight(days[1], 1, loc), PlaceID: place,
				Waiting: query.Get("waiting") == "true", Ended: query.Get("ended") == "true", RowLimit: most + 1,
			}
			if query.Get("mine") == "true" || !p.Holds(authorization.PlaceBookingView, tenancy.At(society)) {
				in.OnlyFor = &p.UserID
			}
			rows, err := q.ListPlaceBookings(ctx, in)
			if err != nil {
				return err
			}
			out.Currency, out.More = society.Currency, len(rows) > most
			out.Items = httpx.Convert(rows[:min(len(rows), most)], func(b dbgen.ListPlaceBookingsRow) BookingListItem {
				return BookingListItem{
					b.ID, b.PlaceID, b.PlaceName, b.UnitCode, b.StartsAt, b.EndsAt, b.People, b.Status, b.PriceMinor, b.ChargeMinor, b.DepositMinor,
					b.HeldMinor, b.SeriesID != nil, b.InvoiceID != nil, b.Came,
				}
			})
			return nil
		}); err != nil {
			return err
		}
		return httpx.OK(w, r, http.StatusOK, out)
	}
}

type Item struct {
	Description string `json:"description"`
	Quantity    int16  `json:"quantity"`
	AmountMinor int64  `json:"amount_minor"`
	Extra       bool   `json:"extra"`
}

type Step struct {
	Kind      string    `json:"kind"`
	Reason    *string   `json:"reason"`
	KeptMinor *int64    `json:"kept_minor"`
	At        time.Time `json:"at"`
	// By is empty when nobody decided in time.
	By *string `json:"by"`
}

type Sibling struct {
	ID       uuid.UUID `json:"id"`
	StartsAt time.Time `json:"starts_at"`
	Status   string    `json:"status"`
}

type Booking struct {
	BookingListItem
	Currency        string  `json:"currency"`
	Purpose         *string `json:"purpose"`
	PlaceRules      *string `json:"place_rules"`
	FreeCancelHours int16   `json:"free_cancel_hours"`
	KeepPercent     int16   `json:"keep_percent"`
	BookedBy        string  `json:"booked_by"`
	Items           []Item  `json:"items"`
	Steps           []Step  `json:"steps"`
	// Series lists all that were booked together.
	Series []Sibling `json:"series"`
	// CancelCostsMinor is what the home pays when it cancels now, and SeriesCancelCostsMinor for this and all later ones.
	CancelCostsMinor       int64 `json:"cancel_costs_minor"`
	SeriesCancelCostsMinor int64 `json:"series_cancel_costs_minor"`
	// CancelCounts is set when cancelling now counts towards a pause of the home.
	CancelCounts *Misses `json:"cancel_counts"`
	// The bill and the deposit, for those who may open them.
	InvoiceID     *uuid.UUID `json:"invoice_id"`
	InvoiceNumber *int32     `json:"invoice_number"`
	InvoiceLabel  *string    `json:"invoice_label"`
	DepositID     *uuid.UUID `json:"deposit_id"`
	DepositNumber *int32     `json:"deposit_number"`
	UnitID        uuid.UUID  `json:"unit_id"`
	// Can lists what the reader may do now: approve, decline, cancel, cancel_for_home, lower_costs, mark_came, mark_stayed_away.
	Can []string `json:"can"`
}

func loadBooking(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetPlaceBookingRow, error) {
	r, err := q.GetPlaceBooking(ctx, id)
	if err := accounting.Found(err, "booking"); err != nil {
		return r, err
	}
	b := r.AmenityBooking
	if p.SocietyID != uuid.Nil && p.SocietyID != b.SocietyID {
		return r, apperr.NotFound("booking")
	}
	x := at(b.TenantID, b.SocietyID, r.Owners...)
	if !p.Holds(authorization.PlaceBookingView, x) {
		return r, apperr.NotFound("booking")
	}
	return r, p.Require(permission, x)
}

func (s *Service) Booking(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Booking, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := loadBooking(ctx, q, p, id, authorization.PlaceBookingView)
		if err != nil {
			return err
		}
		b, x := r.AmenityBooking, r.AmenityPlace
		society, err := q.GetSociety(ctx, b.SocietyID)
		if err != nil {
			return err
		}
		items, err := q.ListPlaceBookingItems(ctx, id)
		if err != nil {
			return err
		}
		steps, err := q.ListPlaceBookingEvents(ctx, id)
		if err != nil {
			return err
		}
		own, staff := slices.Contains(r.Owners, p.UserID), p.Holds(authorization.PlaceBookingApprove, tenancy.At(society))
		out = Booking{
			BookingListItem: BookingListItem{
				b.ID, b.PlaceID, x.Name, r.UnitCode, b.StartsAt, b.EndsAt, b.People, b.Status, b.PriceMinor, b.ChargeMinor, b.DepositMinor,
				r.HeldMinor, b.SeriesID != nil, r.InvoiceID != nil, b.Came,
			},
			Currency: society.Currency, Purpose: b.Purpose, PlaceRules: x.Rules, FreeCancelHours: b.FreeCancelHours, KeepPercent: b.KeepPercent,
			BookedBy: r.CreatedByName, UnitID: b.UnitID, Series: []Sibling{}, Can: []string{},
			Items: httpx.Convert(items, func(i dbgen.AmenityBookingItem) Item {
				return Item{i.Description, i.Quantity, i.AmountMinor, i.Extra}
			}),
			Steps: httpx.Convert(steps, func(e dbgen.ListPlaceBookingEventsRow) Step {
				return Step{e.Kind, e.Reason, e.KeptMinor, e.CreatedAt, e.DisplayName}
			}),
		}
		// Bills and deposits belong to the owners of a home and to the accounts.
		if p.Holds(authorization.InvoiceView, tenancy.At(society)) {
			out.InvoiceID, out.InvoiceNumber, out.InvoiceLabel, out.DepositID, out.DepositNumber = r.InvoiceID, r.InvoiceNumber, r.InvoiceLabel, r.DepositID, r.DepositNumber
		}
		now := time.Now()
		if b.Status == requested && now.Before(b.StartsAt) && staff && b.CreatedBy != p.UserID && !own {
			out.Can = append(out.Can, "approve", "decline")
		}
		if b.Status == requested || b.Status == booked {
			if own && now.Before(b.StartsAt) && p.Holds(authorization.PlaceBookingCreate, at(b.TenantID, b.SocietyID, r.Owners...)) {
				out.Can = append(out.Can, "cancel")
				out.CancelCostsMinor = kept(b, now)
				if late(b, now) {
					if out.CancelCounts, err = missesOf(ctx, q, b.SocietyID, b.UnitID, b.HouseholdSince); err != nil {
						return err
					}
				}
			} else if staff && !own && b.Status == booked && r.InvoiceID == nil {
				out.Can = append(out.Can, "cancel_for_home")
			}
		}
		if staff && !own && x.CheckIn {
			out.Can = append(out.Can, markable(b, now)...)
		}
		if b.Status == cancelled && b.ChargeMinor > 0 && staff && !own && r.InvoiceID == nil {
			out.Can = append(out.Can, "lower_costs")
		}
		if staff && !own {
			if err := notPayer(ctx, q, p, b.UnitID); errors.Is(err, errOwn) {
				out.Can = slices.DeleteFunc(out.Can, func(can string) bool { return can == "cancel_for_home" || can == "lower_costs" })
			} else if err != nil {
				return err
			}
		}
		if b.SeriesID != nil {
			rows, err := q.ListSeriesBookings(ctx, *b.SeriesID)
			if err != nil {
				return err
			}
			for _, y := range rows {
				out.Series = append(out.Series, Sibling{y.ID, y.StartsAt, y.Status})
				if y.StartsAt.Before(b.StartsAt) || y.Status != booked && y.Status != requested {
					continue
				}
				z, err := q.GetPlaceBooking(ctx, y.ID)
				if err != nil {
					return err
				}
				out.SeriesCancelCostsMinor += kept(z.AmenityBooking, now)
			}
		}
		return notification.Seen(ctx, q, p.UserID, "place_booking", id)
	})
	return out, err
}

type Reason struct {
	Reason *string `json:"reason"`
}

// decide runs fn for a request that still waits, for someone who may decide it.
func (s *Service) decide(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, dbgen.GetPlaceBookingRow, *time.Location) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := loadBooking(ctx, q, p, id, authorization.PlaceBookingApprove)
		if err != nil {
			return err
		}
		if r.AmenityBooking.CreatedBy == p.UserID || slices.Contains(r.Owners, p.UserID) {
			return errOwn
		}
		if _, err := q.LockPlace(ctx, r.AmenityBooking.PlaceID); err != nil {
			return err
		}
		if r.AmenityBooking, err = q.LockPlaceBooking(ctx, id); err != nil {
			return err
		}
		if r.AmenityBooking.Status != requested || !time.Now().Before(r.AmenityBooking.StartsAt) {
			return errDecided
		}
		society, err := q.GetSociety(ctx, r.AmenityBooking.SocietyID)
		if err != nil {
			return err
		}
		loc, err := time.LoadLocation(society.Timezone)
		if err != nil {
			return err
		}
		return fn(q, r, loc)
	})
}

var errOwn = apperr.Conflict("OWN_REQUEST", "Someone else has to decide this, because it is your own.")

// notPayer refuses to let the owner of a home that is let decide what they themselves will pay.
func notPayer(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, unitID uuid.UUID) error {
	owners, err := q.ListUnitOwnerLogins(ctx, unitID)
	if err == nil && slices.Contains(owners, p.UserID) {
		err = errOwn
	}
	return err
}

var errDecided = apperr.Conflict("INVALID_TRANSITION", "This is decided already, or its time has begun.")

func move(ctx context.Context, q *dbgen.Queries, b dbgen.AmenityBooking, to string, charge int64) error {
	n, err := q.MovePlaceBooking(ctx, dbgen.MovePlaceBookingParams{ToStatus: to, ChargeMinor: charge, ID: b.ID, FromStatuses: []string{b.Status}})
	if err == nil && n == 0 {
		err = errDecided
	}
	return err
}

func (s *Service) Approve(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.decide(ctx, p, id, func(q *dbgen.Queries, r dbgen.GetPlaceBookingRow, loc *time.Location) error {
		b := r.AmenityBooking
		if err := move(ctx, q, b, booked, b.PriceMinor); err != nil {
			return err
		}
		if err := happened(ctx, q, b, approved, nil, nil, &p.UserID); err != nil {
			return err
		}
		if err := tell(ctx, q, b, r.Owners, p.UserID, fmt.Sprintf("Your booking is confirmed: %s on %s", r.AmenityPlace.Name, when(b.StartsAt, loc))); err != nil {
			return err
		}
		if err := tellPayers(ctx, q, b, r.Owners, r.AmenityPlace.Name, r.UnitCode); err != nil {
			return err
		}
		return record(ctx, q, &p.UserID, b.TenantID, b.SocietyID, "booking.approve", "place_booking", id, title(r.AmenityPlace.Name, r.UnitCode, b.StartsAt, loc), nil)
	})
}

func (s *Service) Decline(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Reason) error {
	return s.decide(ctx, p, id, func(q *dbgen.Queries, r dbgen.GetPlaceBookingRow, loc *time.Location) error {
		in.Reason = validate.Clean(in.Reason)
		var v validate.Validator
		v.Text("reason", value(in.Reason), maxReason)
		if err := v.Err(); err != nil {
			return err
		}
		return decline(ctx, q, r, loc, in.Reason, &p.UserID)
	})
}

func value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// decline is also what happens when nobody decides in time. Then by is empty.
func decline(ctx context.Context, q *dbgen.Queries, r dbgen.GetPlaceBookingRow, loc *time.Location, reason *string, by *uuid.UUID) error {
	b := r.AmenityBooking
	if err := move(ctx, q, b, declined, 0); err != nil {
		return err
	}
	if err := happened(ctx, q, b, declined, reason, nil, by); err != nil {
		return err
	}
	if err := tell(ctx, q, b, r.Owners, uuid.Nil, fmt.Sprintf("Your booking was not accepted: %s on %s", r.AmenityPlace.Name, when(b.StartsAt, loc))); err != nil {
		return err
	}
	if err := remindDeposit(ctx, q, r); err != nil {
		return err
	}
	if err := offerFree(ctx, q, b.PlaceID); err != nil {
		return err
	}
	return record(ctx, q, by, b.TenantID, b.SocietyID, "booking.decline", "place_booking", b.ID, title(r.AmenityPlace.Name, r.UnitCode, b.StartsAt, loc), nil)
}

type Cancellation struct {
	Reason *string `json:"reason"`
	// KeepMinor is what the home still pays. Whoever cancels their own booking sends what they were told that it costs.
	KeepMinor int64 `json:"keep_minor"`
	// Later also cancels all later ones of a series.
	Later bool `json:"later"`
}

// Cancel gives a time back. A household pays what the rules say; the office decides itself and says why. The office
// can also lower what a household has to pay that cancelled itself, until it is on a bill.
func (s *Service) Cancel(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Cancellation) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := loadBooking(ctx, q, p, id, authorization.PlaceBookingView)
		if err != nil {
			return err
		}
		b := r.AmenityBooking
		society, err := q.GetSociety(ctx, b.SocietyID)
		if err != nil {
			return err
		}
		own := slices.Contains(r.Owners, p.UserID)
		if own {
			err = p.Require(authorization.PlaceBookingCreate, at(b.TenantID, b.SocietyID, r.Owners...))
		} else {
			err = p.Require(authorization.PlaceBookingApprove, tenancy.At(society))
			if err == nil {
				err = notPayer(ctx, q, p, b.UnitID)
			}
		}
		if err != nil {
			return err
		}
		in.Reason = validate.Clean(in.Reason)
		var v validate.Validator
		v.Optional("reason", in.Reason, maxReason)
		v.Check(own || in.Reason != nil, "reason", "Say why.")
		amount(&v, "keep_minor", in.KeepMinor)
		if err := v.Err(); err != nil {
			return err
		}
		// The place first and then its bookings, as everywhere.
		if _, err := q.LockPlace(ctx, b.PlaceID); err != nil {
			return err
		}
		ids := []uuid.UUID{id}
		if in.Later && b.SeriesID != nil {
			rows, err := q.ListSeriesBookings(ctx, *b.SeriesID)
			if err != nil {
				return err
			}
			for _, y := range rows {
				if y.StartsAt.After(b.StartsAt) && (y.Status == booked || y.Status == requested) {
					ids = append(ids, y.ID)
				}
			}
		}
		if !own {
			for _, one := range ids {
				if err := cancelOne(ctx, q, p, society, one, &in.KeepMinor, in.Reason); err != nil {
					return err
				}
			}
			return offerFree(ctx, q, b.PlaceID)
		}
		total := int64(0)
		for _, one := range ids {
			cost, err := cancelOwn(ctx, q, p, society, one, in.Reason)
			if err != nil {
				return err
			}
			total += cost
		}
		if total > in.KeepMinor {
			return apperr.Conflict("COST_CHANGED", "Cancelling costs more now than before. Look at it again.")
		}
		return offerFree(ctx, q, b.PlaceID)
	})
}

var errOver = apperr.Conflict("INVALID_TRANSITION", "This can no longer be cancelled.")

func cancelOwn(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, society dbgen.PlatformSociety, id uuid.UUID, reason *string) (int64, error) {
	b, err := q.LockPlaceBooking(ctx, id)
	if err != nil {
		return 0, err
	}
	now := time.Now()
	if b.Status != booked && b.Status != requested || !now.Before(b.StartsAt) {
		return 0, errOver
	}
	keep := kept(b, now)
	if err := giveBack(ctx, q, p, society, b, keep, reason); err != nil || !late(b, now) {
		return keep, err
	}
	if err := q.MissBooking(ctx, id); err != nil {
		return keep, err
	}
	return keep, pauseOften(ctx, q, society, b)
}

// cancelOne cancels for the office. Without an amount it costs nothing and takes no notice of what is over.
func cancelOne(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, society dbgen.PlatformSociety, id uuid.UUID, keep *int64, reason *string) error {
	b, err := q.LockPlaceBooking(ctx, id)
	if err != nil {
		return err
	}
	if b.Status == declined || b.Status == cancelled && (keep == nil || b.ChargeMinor == 0) {
		if keep == nil {
			return nil
		}
		return errOver
	}
	if billed, err := q.IsBookingBilled(ctx, id); err != nil {
		return err
	} else if billed {
		return apperr.Conflict("ALREADY_BILLED", "This is on a bill already. Lower the bill instead.")
	}
	left := cmp.Or(keep, ptr(int64(0)))
	if b.Status == cancelled {
		if *left >= b.ChargeMinor {
			return accounting.Field("keep_minor", "Enter less than the home has to pay now.")
		}
		return lower(ctx, q, p, society, b, *left, reason)
	}
	if *left > b.PriceMinor || *left > 0 && b.Status == requested {
		return accounting.Field("keep_minor", "This is more than the price.")
	}
	return giveBack(ctx, q, p, society, b, *left, reason)
}

func giveBack(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, society dbgen.PlatformSociety, b dbgen.AmenityBooking, keep int64, reason *string) error {
	r, err := q.GetPlaceBooking(ctx, b.ID)
	if err != nil {
		return err
	}
	loc, err := time.LoadLocation(society.Timezone)
	if err != nil {
		return err
	}
	if err := move(ctx, q, b, cancelled, keep); err != nil {
		return err
	}
	if err := happened(ctx, q, b, cancelled, reason, &keep, &p.UserID); err != nil {
		return err
	}
	if err := tell(ctx, q, b, r.Owners, p.UserID, fmt.Sprintf("Your booking was cancelled: %s on %s", r.AmenityPlace.Name, when(b.StartsAt, loc))); err != nil {
		return err
	}
	if err := remindDeposit(ctx, q, r); err != nil {
		return err
	}
	if b.Came != nil && b.MissedAt != nil { // It no longer says that nobody came.
		if err := endWrongPause(ctx, q, p, society, b); err != nil {
			return err
		}
	}
	return record(ctx, q, &p.UserID, b.TenantID, b.SocietyID, "booking.cancel", "place_booking", b.ID, title(r.AmenityPlace.Name, r.UnitCode, b.StartsAt, loc),
		map[string]any{"kept_minor": keep})
}

// lower takes something off what a home has to pay for a booking that it cancelled late.
func lower(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, society dbgen.PlatformSociety, b dbgen.AmenityBooking, keep int64, reason *string) error {
	r, err := q.GetPlaceBooking(ctx, b.ID)
	if err != nil {
		return err
	}
	loc, err := time.LoadLocation(society.Timezone)
	if err != nil {
		return err
	}
	if err := move(ctx, q, b, cancelled, keep); err != nil {
		return err
	}
	if err := happened(ctx, q, b, "lowered", reason, &keep, &p.UserID); err != nil {
		return err
	}
	if err := tell(ctx, q, b, r.Owners, p.UserID, fmt.Sprintf("You pay less for the cancelled booking: %s on %s", r.AmenityPlace.Name, when(b.StartsAt, loc))); err != nil {
		return err
	}
	return record(ctx, q, &p.UserID, b.TenantID, b.SocietyID, "booking.lower", "place_booking", b.ID, title(r.AmenityPlace.Name, r.UnitCode, b.StartsAt, loc),
		map[string]any{"kept_minor": keep, "before_minor": b.ChargeMinor})
}
