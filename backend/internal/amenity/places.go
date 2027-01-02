package amenity

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

const (
	active = "active"
	shut   = "closed"
)

// Hours are one stretch in which a place is open, in minutes after midnight. Weekday 0 is Sunday.
type Hours struct {
	Weekday int16 `json:"weekday"`
	Opens   int16 `json:"opens"`
	Closes  int16 `json:"closes"`
}

// Price is another price at some times.
type Price struct {
	Name        string  `json:"name"`
	Weekdays    []int16 `json:"weekdays"`
	FromMinute  int16   `json:"from_minute"`
	UntilMinute int16   `json:"until_minute"`
	PriceMinor  int64   `json:"price_minor"`
}

// Extra can be added to a booking, such as chairs.
type Extra struct {
	Name        string `json:"name"`
	PriceMinor  int64  `json:"price_minor"`
	MaxQuantity int16  `json:"max_quantity"`
}

// Rules are what a society decides about one place.
type Rules struct {
	Name           string  `json:"name"`
	Description    *string `json:"description"`
	Rules          *string `json:"rules"`
	SlotMinutes    int16   `json:"slot_minutes"`
	MaxSlots       int16   `json:"max_slots"`
	GapMinutes     int16   `json:"gap_minutes"`
	BookingsAtOnce int16   `json:"bookings_at_once"`
	MaxPeople      int16   `json:"max_people"`
	// PriceMinor is for one slot.
	PriceMinor int64 `json:"price_minor"`
	// AccountID is the income that the price counts as. Only those who manage places see it.
	AccountID     *uuid.UUID `json:"account_id"`
	DepositMinor  int64      `json:"deposit_minor"`
	NeedsApproval bool       `json:"needs_approval"`
	BookAheadDays int16      `json:"book_ahead_days"`
	MaxPerMonth   *int16     `json:"max_per_month"`
	// GroupID is for places that are alike. Their group has a limit for all of them together.
	GroupID         *uuid.UUID `json:"group_id"`
	CanRepeat       bool       `json:"can_repeat"`
	FreeCancelHours int16      `json:"free_cancel_hours"`
	KeepPercent     int16      `json:"keep_percent"`
	// CheckIn is whether somebody marks who came.
	CheckIn bool    `json:"check_in"`
	Hours   []Hours `json:"hours"`
	Prices  []Price `json:"prices"`
	Extras  []Extra `json:"extras"`
}

type Closure struct {
	ID       uuid.UUID `json:"id"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
	Reason   string    `json:"reason"`
}

type Place struct {
	ID uuid.UUID `json:"id"`
	Rules
	Closures []Closure `json:"closures"`
	Status   string    `json:"status"`
	Version  int32     `json:"version"`
}

type Places struct {
	Currency string  `json:"currency"`
	Items    []Place `json:"items"`
	Groups   []Group `json:"groups"`
	// Can lists what the reader may do with the places: manage, book for others, approve.
	Can []string `json:"can"`
}

func (s *Service) Places(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out Places, err error) {
	err = s.inSociety(ctx, p, societyID, authorization.PlaceView, func(q *dbgen.Queries, society dbgen.PlatformSociety) error {
		out = Places{Currency: society.Currency, Can: []string{}}
		manages := p.Holds(authorization.PlaceManage, tenancy.At(society))
		for _, x := range []struct{ name, permission string }{
			{"manage", authorization.PlaceManage},
			{"book_for_others", authorization.PlaceBookingCreate},
			{"approve", authorization.PlaceBookingApprove},
			{"see_all", authorization.PlaceBookingView},
		} {
			if p.Holds(x.permission, tenancy.At(society)) {
				out.Can = append(out.Can, x.name)
			}
		}
		rows, err := q.ListPlaces(ctx, dbgen.ListPlacesParams{SocietyID: societyID, WithClosed: manages})
		if err != nil {
			return err
		}
		groups, err := q.ListPlaceGroups(ctx, societyID)
		if err != nil {
			return err
		}
		out.Groups = httpx.Convert(groups, func(r dbgen.ListPlaceGroupsRow) Group { return Group{r.ID, NewGroup{r.Name, r.MaxPerMonth}, r.Version} })
		ids := httpx.Convert(rows, func(x dbgen.AmenityPlace) uuid.UUID { return x.ID })
		hours, err := q.ListPlaceHours(ctx, ids)
		if err != nil {
			return err
		}
		prices, err := q.ListPlacePrices(ctx, ids)
		if err != nil {
			return err
		}
		extras, err := q.ListPlaceExtras(ctx, ids)
		if err != nil {
			return err
		}
		closures, err := q.ListPlaceClosures(ctx, dbgen.ListPlaceClosuresParams{PlaceIds: ids, After: time.Now()})
		out.Items = httpx.Convert(rows, func(x dbgen.AmenityPlace) Place {
			r := Place{ID: x.ID, Status: x.Status, Version: x.Version, Closures: []Closure{}, Rules: Rules{
				Name: x.Name, Description: x.Description, Rules: x.Rules, SlotMinutes: x.SlotMinutes, MaxSlots: x.MaxSlots, GapMinutes: x.GapMinutes,
				BookingsAtOnce: x.BookingsAtOnce, MaxPeople: x.MaxPeople, PriceMinor: x.PriceMinor, DepositMinor: x.DepositMinor, NeedsApproval: x.NeedsApproval,
				BookAheadDays: x.BookAheadDays, MaxPerMonth: x.MaxPerMonth, GroupID: x.GroupID, CanRepeat: x.CanRepeat, FreeCancelHours: x.FreeCancelHours, KeepPercent: x.KeepPercent, CheckIn: x.CheckIn,
				Hours: []Hours{}, Prices: []Price{}, Extras: []Extra{},
			}}
			if manages {
				r.AccountID = x.AccountID
			}
			for _, h := range hours {
				if h.PlaceID == x.ID {
					r.Hours = append(r.Hours, Hours{h.Weekday, h.Opens, h.Closes})
				}
			}
			for _, y := range prices {
				if y.PlaceID == x.ID {
					r.Prices = append(r.Prices, Price{y.Name, y.Weekdays, y.FromMinute, y.UntilMinute, y.PriceMinor})
				}
			}
			for _, e := range extras {
				if e.PlaceID == x.ID {
					r.Extras = append(r.Extras, Extra{e.Name, e.PriceMinor, e.MaxQuantity})
				}
			}
			for _, c := range closures {
				if c.PlaceID == x.ID {
					r.Closures = append(r.Closures, Closure{c.ID, c.StartsAt, c.EndsAt, c.Reason})
				}
			}
			return r
		})
		return err
	})
	return out, err
}

func (in *Rules) check() error {
	in.Name, in.Description, in.Rules = strings.TrimSpace(in.Name), validate.Clean(in.Description), validate.Clean(in.Rules)
	var v validate.Validator
	v.Text("name", in.Name, 80)
	v.Optional("description", in.Description, 1000)
	v.Optional("rules", in.Rules, 5000)
	within(&v, "slot_minutes", in.SlotMinutes, 15, 1440, "Enter a number from 15 to 1440.")
	within(&v, "max_slots", in.MaxSlots, 1, 60, "Enter a number from 1 to 60.")
	within(&v, "gap_minutes", in.GapMinutes, 0, 1440, "Enter a number from 0 to 1440.")
	within(&v, "bookings_at_once", in.BookingsAtOnce, 1, 200, "Enter a number from 1 to 200.")
	within(&v, "max_people", in.MaxPeople, 1, 5000, "Enter a number from 1 to 5000.")
	amount(&v, "price_minor", in.PriceMinor)
	amount(&v, "deposit_minor", in.DepositMinor)
	within(&v, "book_ahead_days", in.BookAheadDays, 1, 365, "Enter a number from 1 to 365.")
	v.Check(in.MaxPerMonth == nil || *in.MaxPerMonth >= 1 && *in.MaxPerMonth <= 100, "max_per_month", "Enter a number from 1 to 100, or leave it empty.")
	within(&v, "free_cancel_hours", in.FreeCancelHours, 0, 2160, "Enter a number from 0 to 2160.")
	within(&v, "keep_percent", in.KeepPercent, 0, 100, "Enter a number from 0 to 100.")
	costs := in.PriceMinor > 0

	v.Check(len(in.Hours) > 0 && len(in.Hours) <= 50, "hours", "Say when it is open.")
	slices.SortFunc(in.Hours, func(a, b Hours) int { return (int(a.Weekday)-int(b.Weekday))*1440 + int(a.Opens) - int(b.Opens) })
	for i, h := range in.Hours {
		v.Check(h.Weekday >= 0 && h.Weekday <= 6 && h.Opens >= 0 && h.Closes <= 1440 && h.Opens < h.Closes, "hours", "Each day has to open before it closes.")
		v.Check(int(h.Closes)-int(h.Opens) >= int(in.SlotMinutes), "hours", "One of these times is shorter than a booking.")
		v.Check(i == 0 || in.Hours[i-1].Weekday != h.Weekday || in.Hours[i-1].Closes <= h.Opens, "hours", "The opening hours of a day overlap.")
	}
	v.Check(len(in.Prices) <= 20, "prices", "Enter at most 20 prices.")
	for i := range in.Prices {
		x := &in.Prices[i]
		x.Name = strings.TrimSpace(x.Name)
		v.Text("prices", x.Name, 60)
		slices.Sort(x.Weekdays)
		x.Weekdays = slices.Compact(x.Weekdays)
		v.Check(len(x.Weekdays) > 0 && x.Weekdays[0] >= 0 && x.Weekdays[len(x.Weekdays)-1] <= 6, "prices", "Choose the days of each price.")
		v.Check(x.FromMinute >= 0 && x.UntilMinute <= 1440 && x.FromMinute < x.UntilMinute, "prices", "Choose an end after the start.")
		amount(&v, "prices", x.PriceMinor)
		costs = costs || x.PriceMinor > 0
	}
	v.Check(len(in.Extras) <= 30, "extras", "Enter at most 30 extras.")
	names := map[string]bool{}
	for i := range in.Extras {
		x := &in.Extras[i]
		x.Name = strings.TrimSpace(x.Name)
		v.Text("extras", x.Name, 60)
		v.Check(!names[strings.ToLower(x.Name)], "extras", "Give each a name of its own.")
		names[strings.ToLower(x.Name)] = true
		amount(&v, "extras", x.PriceMinor)
		within(&v, "extras", x.MaxQuantity, 1, 5000, "Say how many can be booked, from 1 to 5000.")
		costs = costs || x.PriceMinor > 0
	}
	v.Check(!costs || in.AccountID != nil, "account_id", "Choose which income the price is.")
	return v.Err()
}

// book returns the book of the income, which has to be the one of the society.
func (in *Rules) book(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID) (*uuid.UUID, error) {
	if in.AccountID == nil {
		return nil, nil //nolint:nilnil // It costs nothing.
	}
	rows, err := q.ListPlaceIncome(ctx, societyID)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(rows, func(r dbgen.ListPlaceIncomeRow) bool { return r.ID == *in.AccountID })
	if i < 0 {
		return nil, accounting.Field("account_id", "Choose an account from the list.")
	}
	return &rows[i].BookID, nil
}

func explain(err error) error {
	if database.Violated(err) == "places_one_per_name" {
		return accounting.Field("name", "Another place has this name.")
	}
	return err
}

// setLists replaces the hours, prices and extras of a place.
func (in *Rules) setLists(ctx context.Context, q *dbgen.Queries, id uuid.UUID) error {
	for _, clear := range []func(context.Context, uuid.UUID) error{q.ClearPlaceHours, q.ClearPlacePrices, q.ClearPlaceExtras} {
		if err := clear(ctx, id); err != nil {
			return err
		}
	}
	for _, h := range in.Hours {
		if err := q.AddPlaceHours(ctx, dbgen.AddPlaceHoursParams{Weekday: h.Weekday, Opens: h.Opens, Closes: h.Closes, PlaceID: id}); err != nil {
			return err
		}
	}
	for i, x := range in.Prices {
		if err := q.AddPlacePrice(ctx, dbgen.AddPlacePriceParams{
			Position: int16(i + 1), Name: x.Name, Weekdays: x.Weekdays, FromMinute: x.FromMinute, UntilMinute: x.UntilMinute, PriceMinor: x.PriceMinor, PlaceID: id, //nolint:gosec // At most 20.
		}); err != nil {
			return err
		}
	}
	for i, x := range in.Extras {
		if err := q.AddPlaceExtra(ctx, dbgen.AddPlaceExtraParams{Position: int16(i + 1), Name: x.Name, PriceMinor: x.PriceMinor, MaxQuantity: x.MaxQuantity, PlaceID: id}); err != nil { //nolint:gosec // At most 30.
			return err
		}
	}
	return nil
}

func (s *Service) AddPlace(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in Rules) (id uuid.UUID, err error) {
	err = s.inSociety(ctx, p, societyID, authorization.PlaceManage, func(q *dbgen.Queries, society dbgen.PlatformSociety) error {
		if err := in.check(); err != nil {
			return err
		}
		book, err := in.book(ctx, q, societyID)
		if err != nil {
			return err
		}
		if err := in.group(ctx, q, societyID); err != nil {
			return err
		}
		if id, err = q.CreatePlace(ctx, dbgen.CreatePlaceParams{
			TenantID: society.TenantID, SocietyID: societyID, Name: in.Name, Description: in.Description, Rules: in.Rules, SlotMinutes: in.SlotMinutes,
			MaxSlots: in.MaxSlots, GapMinutes: in.GapMinutes, BookingsAtOnce: in.BookingsAtOnce, MaxPeople: in.MaxPeople, PriceMinor: in.PriceMinor,
			BookID: book, AccountID: in.AccountID, DepositMinor: in.DepositMinor, NeedsApproval: in.NeedsApproval, BookAheadDays: in.BookAheadDays,
			MaxPerMonth: in.MaxPerMonth, GroupID: in.GroupID, CanRepeat: in.CanRepeat, FreeCancelHours: in.FreeCancelHours, KeepPercent: in.KeepPercent, CheckIn: in.CheckIn,
		}); err != nil {
			return explain(err)
		}
		if err := in.setLists(ctx, q, id); err != nil {
			return err
		}
		return record(ctx, q, &p.UserID, society.TenantID, societyID, "place.create", "place", id, in.Name, map[string]any{"price_minor": in.PriceMinor})
	})
	return id, err
}

type PlaceChange struct {
	Rules
	Status  string `json:"status"`
	Version int32  `json:"version"`
}

// UpdatePlace counts for bookings from now on. What is booked keeps its time, price and rules.
func (s *Service) UpdatePlace(ctx context.Context, p *authorization.Principal, id uuid.UUID, in PlaceChange) error {
	return s.inPlace(ctx, p, id, authorization.PlaceManage, func(q *dbgen.Queries, society dbgen.PlatformSociety, _ dbgen.AmenityPlace) error {
		if err := in.check(); err != nil {
			return err
		}
		if in.Status != active && in.Status != shut {
			return accounting.Field("status", "Choose one of: active, closed.")
		}
		book, err := in.book(ctx, q, society.ID)
		if err != nil {
			return err
		}
		if err := in.group(ctx, q, society.ID); err != nil {
			return err
		}
		// Nobody books while this changes.
		if _, err := q.LockPlace(ctx, id); err != nil {
			return err
		}
		if in.Status == shut {
			if taken, err := q.PlaceIsBooked(ctx, id); err != nil {
				return err
			} else if taken {
				return apperr.Conflict("STILL_BOOKED", "This is booked. Close it for those times first, which cancels the bookings.")
			}
		}
		if err := accounting.One(q.UpdatePlace(ctx, dbgen.UpdatePlaceParams{
			Name: in.Name, Description: in.Description, Rules: in.Rules.Rules, SlotMinutes: in.SlotMinutes, MaxSlots: in.MaxSlots, GapMinutes: in.GapMinutes,
			BookingsAtOnce: in.BookingsAtOnce, MaxPeople: in.MaxPeople, PriceMinor: in.PriceMinor, BookID: book, AccountID: in.AccountID, DepositMinor: in.DepositMinor,
			NeedsApproval: in.NeedsApproval, BookAheadDays: in.BookAheadDays, MaxPerMonth: in.MaxPerMonth, GroupID: in.GroupID, CanRepeat: in.CanRepeat,
			FreeCancelHours: in.FreeCancelHours, KeepPercent: in.KeepPercent, CheckIn: in.CheckIn, Status: in.Status, ID: id, Version: in.Version,
		})); err != nil {
			return explain(err)
		}
		if err := in.setLists(ctx, q, id); err != nil {
			return err
		}
		if err := offerFree(ctx, q, id); err != nil {
			return err
		}
		return record(ctx, q, &p.UserID, society.TenantID, society.ID, "place.update", "place", id, in.Name, map[string]any{"price_minor": in.PriceMinor, "status": in.Status})
	})
}

// States of a slot, for someone who wants to book it.
const (
	slotFree   = "free"
	slotTaken  = "taken"
	slotPast   = "past"
	slotClosed = "closed"
)

// Slot is one time of a place. Nobody learns who has it.
type Slot struct {
	// Day is that of the society, which can differ from that of the reader.
	Day        pgtype.Date `json:"day"`
	StartsAt   time.Time   `json:"starts_at"`
	EndsAt     time.Time   `json:"ends_at"`
	State      string      `json:"state"`
	Free       int         `json:"free"`
	PriceMinor int64       `json:"price_minor"`
	// Yours is true where the reader's own household has booked.
	Yours bool `json:"yours"`
	// Note says why it is closed.
	Note *string `json:"note"`
}

type Availability struct {
	From pgtype.Date `json:"from"`
	// LastDay is how far ahead residents can book.
	LastDay pgtype.Date `json:"last_day"`
	Slots   []Slot      `json:"slots"`
}

// place with everything that decides about its times.
type details struct {
	dbgen.AmenityPlace
	loc      *time.Location
	hours    []dbgen.AmenityHour
	prices   []dbgen.AmenityPrice
	closures []dbgen.AmenityClosure
	// held are times that were offered to somebody in the waiting list.
	held []dbgen.ListHeldTimesRow
}

func detailsOf(ctx context.Context, q *dbgen.Queries, x dbgen.AmenityPlace, timezone string, after time.Time) (d details, err error) {
	d.AmenityPlace = x
	if d.loc, err = time.LoadLocation(timezone); err != nil {
		return d, err
	}
	one := []uuid.UUID{x.ID}
	if d.hours, err = q.ListPlaceHours(ctx, one); err != nil {
		return d, err
	}
	if d.prices, err = q.ListPlacePrices(ctx, one); err != nil {
		return d, err
	}
	if d.closures, err = q.ListPlaceClosures(ctx, dbgen.ListPlaceClosuresParams{PlaceIds: one, After: after}); err != nil {
		return d, err
	}
	d.held, err = q.ListHeldTimes(ctx, x.ID)
	return d, err
}

func (d details) gap() time.Duration { return time.Duration(d.GapMinutes) * time.Minute }

func (s *Service) getAvailability(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		days := 1
		if text := r.URL.Query().Get("days"); text != "" {
			if days, err = strconv.Atoi(text); err != nil || days < 1 || days > 31 {
				return apperr.BadRequest("days must be a number from 1 to 31.")
			}
		}
		var from pgtype.Date
		if text := r.URL.Query().Get("from"); text != "" {
			day, err := time.Parse(time.DateOnly, text)
			if err != nil {
				return apperr.BadRequest("This from is not a date.")
			}
			from = accounting.Day(day)
		}
		out, err := s.Availability(r.Context(), authorization.FromContext(r.Context()), id, from, days)
		if err != nil {
			return err
		}
		return httpx.OK(w, r, http.StatusOK, out)
	}
}

// Availability lists the slots of some days, the first of which is today unless another is given.
func (s *Service) Availability(ctx context.Context, p *authorization.Principal, id uuid.UUID, from pgtype.Date, days int) (out Availability, err error) {
	err = s.inPlace(ctx, p, id, authorization.PlaceView, func(q *dbgen.Queries, society dbgen.PlatformSociety, x dbgen.AmenityPlace) error {
		now := time.Now()
		d, err := detailsOf(ctx, q, x, society.Timezone, now)
		if err != nil {
			return err
		}
		today := dayAt(now, d.loc)
		if !from.Valid {
			from = today
		}
		own, err := q.ListUnitsOfHost(ctx, dbgen.ListUnitsOfHostParams{SocietyID: society.ID, UserID: p.UserID})
		if err != nil {
			return err
		}
		out = Availability{From: from, LastDay: accounting.Day(today.Time.AddDate(0, 0, int(x.BookAheadDays))), Slots: []Slot{}}
		taken, err := q.ListTakenTimes(ctx, dbgen.ListTakenTimesParams{
			UserID: p.UserID, PlaceID: id, FromTime: midnight(from, 0, d.loc), UntilTime: midnight(from, days+1, d.loc),
		})
		if err != nil {
			return err
		}
		for i := range days {
			day := accounting.Day(from.Time.AddDate(0, 0, i))
			for _, t := range slotsOf(day, d.loc, d.hours, x.SlotMinutes) {
				slot := d.look(t, taken, now, own)
				slot.Day = day
				out.Slots = append(out.Slots, slot)
			}
		}
		return nil
	})
	return out, err
}

// look says whether a slot can be booked now.
func (d details) look(t slot, taken []dbgen.ListTakenTimesRow, now time.Time, own []uuid.UUID) Slot {
	out := Slot{StartsAt: t.start, EndsAt: t.end, State: slotFree, PriceMinor: priceOf(t, d.loc, d.PriceMinor, d.prices)}
	spots := map[int16]bool{}
	for _, b := range taken {
		if t.start.Before(b.FreeFrom) && t.end.Add(d.gap()).After(b.StartsAt) {
			spots[b.Spot] = true
			out.Yours = out.Yours || b.Yours && t.end.After(b.StartsAt)
		}
	}
	out.Free = max(int(d.BookingsAtOnce)-len(spots)-d.heldFor(t.start, t.end, own), 0)
	by := closed(t.start, t.end, d.closures)
	switch {
	case !t.start.After(now):
		out.State = slotPast
	case by != nil:
		out.State, out.Note = slotClosed, &by.Reason
	case d.Status != active:
		out.State = slotClosed
	case out.Free == 0:
		out.State = slotTaken
	}
	if out.State != slotFree {
		out.Free = 0
	}
	return out
}

type NewClosure struct {
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
	Reason   string    `json:"reason"`
	// CancelBookings has to be true when something is booked in that time.
	CancelBookings bool `json:"cancel_bookings"`
}

// closeFor cancels what is booked in some time, and closes the place for it.
func closeFor(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, society dbgen.PlatformSociety, placeID uuid.UUID, in NewClosure, bookings []uuid.UUID) (uuid.UUID, error) {
	for _, id := range bookings {
		if err := cancelOne(ctx, q, p, society, id, nil, &in.Reason); err != nil {
			return uuid.Nil, err
		}
	}
	return q.AddPlaceClosure(ctx, dbgen.AddPlaceClosureParams{StartsAt: in.StartsAt, EndsAt: in.EndsAt, Reason: in.Reason, CreatedBy: p.UserID, PlaceID: placeID})
}

// AddClosure closes a place for some time. Whoever booked then pays nothing. A booking that has already begun stays,
// because it was used, and may be on a bill. The office settles it with the home.
func (s *Service) AddClosure(ctx context.Context, p *authorization.Principal, placeID uuid.UUID, in NewClosure) (id uuid.UUID, err error) {
	err = s.inPlace(ctx, p, placeID, authorization.PlaceManage, func(q *dbgen.Queries, society dbgen.PlatformSociety, x dbgen.AmenityPlace) error {
		in.Reason = strings.TrimSpace(in.Reason)
		var v validate.Validator
		v.Text("reason", in.Reason, 200)
		v.Check(in.EndsAt.After(in.StartsAt), "ends_at", "This has to be after the start.")
		v.Check(in.EndsAt.After(time.Now()) && in.EndsAt.Before(time.Now().AddDate(3, 0, 0)), "ends_at", "Choose a time that is still to come.")
		if err := v.Err(); err != nil {
			return err
		}
		if _, err := q.LockPlace(ctx, placeID); err != nil {
			return err
		}
		ids, err := q.ListPlaceBookingsBetween(ctx, dbgen.ListPlaceBookingsBetweenParams{PlaceID: placeID, FromTime: in.StartsAt, UntilTime: in.EndsAt})
		if err != nil {
			return err
		}
		if len(ids) > 0 && !in.CancelBookings {
			return apperr.Conflict("BOOKED_TIMES", fmt.Sprintf("Bookings in this time: %d. Confirm that they are cancelled.", len(ids)))
		}
		if id, err = closeFor(ctx, q, p, society, placeID, in, ids); err != nil {
			return err
		}
		if err := offerFree(ctx, q, placeID); err != nil {
			return err
		}
		return record(ctx, q, &p.UserID, society.TenantID, society.ID, "place.close", "place", placeID, x.Name, map[string]any{
			"from": in.StartsAt, "until": in.EndsAt, "reason": in.Reason, "cancelled_bookings": len(ids),
		})
	})
	return id, err
}

func (s *Service) RemoveClosure(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		c, err := q.GetPlaceClosure(ctx, id)
		if err := accounting.Found(err, "closed time"); err != nil {
			return err
		}
		x, society, err := loadPlace(ctx, q, p, c.PlaceID, authorization.PlaceManage)
		if err != nil {
			return err
		}
		if _, err := q.LockPlace(ctx, x.ID); err != nil {
			return err
		}
		if err := q.RemovePlaceClosure(ctx, id); err != nil {
			return err
		}
		if err := offerFree(ctx, q, x.ID); err != nil {
			return err
		}
		return record(ctx, q, &p.UserID, society.TenantID, society.ID, "place.reopen", "place", x.ID, x.Name, nil)
	})
}
