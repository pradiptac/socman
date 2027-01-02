package security

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// schedule says when a pass opens the gate, in the society's own time.
type schedule struct {
	first, last pgtype.Date
	weekdays    []int16
	// Minutes after midnight. An end that is not after the start lies on the next day.
	from, until int16
}

// span is one stretch of time in which a pass is good.
type span struct{ from, until time.Time }

// spans lists those that overlap a period, in order.
func (s schedule) spans(from, until time.Time, loc *time.Location) []span {
	var out []span
	// A day earlier, because that day's stretch may run past midnight.
	year, month, day := from.In(loc).Date()
	for d := time.Date(year, month, day-1, 0, 0, 0, 0, time.UTC); ; d = d.AddDate(0, 0, 1) {
		at := func(days int, minute int16) time.Time {
			return time.Date(d.Year(), d.Month(), d.Day()+days, 0, int(minute), 0, 0, loc)
		}
		next := 0
		if s.until <= s.from {
			next = 1
		}
		one := span{at(0, s.from), at(next, s.until)}
		if !one.from.Before(until) {
			return out
		}
		weekday := int16((d.Weekday()+6)%7 + 1) //nolint:gosec // From 1 to 7.
		if !d.Before(s.first.Time) && !d.After(s.last.Time) && one.until.After(from) &&
			(len(s.weekdays) == 0 || slices.Contains(s.weekdays, weekday)) {
			out = append(out, one)
		}
	}
}

func (s schedule) openAt(now time.Time, loc *time.Location) bool {
	return len(s.spans(now, now.Add(time.Nanosecond), loc)) > 0
}

// over reports that no day is left on which the pass could be used.
func (s schedule) over(now time.Time, loc *time.Location) bool {
	end := time.Date(s.last.Time.Year(), s.last.Time.Month(), s.last.Time.Day()+2, 0, 0, 0, 0, loc)
	return !end.After(now) || len(s.spans(now, end, loc)) == 0
}

// What became of a pass.
const (
	passActive    = "active"
	passUsed      = "used"
	passCancelled = "cancelled"
	passOver      = "over"
)

func passStatus(cancelled, singleUse, used bool, when schedule, now time.Time, loc *time.Location) string {
	switch {
	case cancelled:
		return passCancelled
	case singleUse && used:
		return passUsed
	case when.over(now, loc):
		return passOver
	default:
		return passActive
	}
}

type Pass struct {
	ID           uuid.UUID   `json:"id"`
	UnitID       uuid.UUID   `json:"unit_id"`
	UnitCode     string      `json:"unit_code"`
	VisitorName  string      `json:"visitor_name"`
	Purpose      string      `json:"purpose"`
	PartySize    int32       `json:"party_size"`
	Registration *string     `json:"registration"`
	SingleUse    bool        `json:"single_use"`
	FirstDay     pgtype.Date `json:"first_day"`
	LastDay      pgtype.Date `json:"last_day"`
	Weekdays     []int16     `json:"weekdays"`
	FromMinute   int16       `json:"from_minute"`
	UntilMinute  int16       `json:"until_minute"`
	Overnight    bool        `json:"overnight"`
	// DailyCode is whether the visitor gets a new code each day.
	DailyCode bool `json:"daily_code"`
	// WorkID is set for the pass of renovation work, which ends with the work.
	WorkID        *uuid.UUID `json:"work_id"`
	Status        string     `json:"status"`
	CreatedByName string     `json:"created_by_name"`
	CreatedAt     time.Time  `json:"created_at"`
}

// Passes lists passes, newest first. A resident gets those of their household.
func (s *Service) Passes(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[Pass], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		onlyFor, err := ownOrAll(ctx, q, p, societyID, authorization.PassView)
		if err != nil {
			return err
		}
		society, err := q.GetSociety(ctx, societyID)
		if err != nil {
			return err
		}
		now, loc, err := clock(society)
		if err != nil {
			return err
		}
		rows, err := q.ListPasses(ctx, dbgen.ListPassesParams{SocietyID: societyID, OnlyFor: onlyFor, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListPassesRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
			func(r dbgen.ListPassesRow) Pass {
				when := schedule{r.FirstDay, r.LastDay, r.Weekdays, r.FromMinute, r.UntilMinute}
				return Pass{
					r.ID, r.UnitID, r.UnitCode, r.VisitorName, r.Purpose, r.PartySize, r.Registration, r.SingleUse,
					r.FirstDay, r.LastDay, r.Weekdays, r.FromMinute, r.UntilMinute, r.Overnight, r.DailyCode, r.WorkID,
					passStatus(r.RevokedAt != nil || !r.HouseholdHere, r.SingleUse, r.Used, when, now, loc), r.CreatedByName, r.CreatedAt,
				}
			})
		return err
	})
	return page, err
}

type PassDetail struct {
	Pass
	// Phone is null for someone who may not see it.
	Phone     *string `json:"phone"`
	CanChange bool    `json:"can_change"`
	// People are the names of a group, or null.
	People []Expected `json:"people"`
}

func (s *Service) Pass(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out PassDetail, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, at, err := loadPass(ctx, q, p, id, authorization.PassView)
		if err != nil {
			return err
		}
		society, err := q.GetSociety(ctx, r.SocietyID)
		if err != nil {
			return err
		}
		now, loc, err := clock(society)
		if err != nil {
			return err
		}
		out.Pass = Pass{
			r.ID, r.UnitID, r.UnitCode, r.VisitorName, r.Purpose, r.PartySize, r.Registration, r.SingleUse,
			r.FirstDay, r.LastDay, r.Weekdays, r.FromMinute, r.UntilMinute, r.Overnight, r.DailyCode, r.WorkID,
			passStatus(r.RevokedAt != nil || !r.HouseholdHere, r.SingleUse, r.Used, scheduleOf(r), now, loc), r.CreatedByName, r.CreatedAt,
		}
		out.CanChange = out.Status == passActive && p.Holds(authorization.PassCreate, at)
		group := admission{pass: &r}
		if group.people, err = q.ListPassPeople(ctx, id); err != nil {
			return err
		}
		if group.group() {
			out.People = group.expected()
		}
		// Whoever invited the visitor entered the number.
		if slices.Contains(at.Owners, p.UserID) || p.Holds(authorization.ContactView, at) {
			out.Phone, err = s.open(r.SocietyID, r.PhoneSealed)
		}
		return err
	})
	return out, err
}

func scheduleOf(r dbgen.GetPassRow) schedule {
	return schedule{r.FirstDay, r.LastDay, r.Weekdays, r.FromMinute, r.UntilMinute}
}

func loadPass(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetPassRow, authorization.Resource, error) {
	r, err := q.GetPass(ctx, id)
	if database.IsNoRows(err) || err == nil && outside(p, r.TenantID, r.SocietyID) {
		return r, authorization.Resource{}, apperr.NotFound("pass")
	}
	if err != nil {
		return r, authorization.Resource{}, err
	}
	at := authorization.Resource{ID: r.ID, TenantID: r.TenantID, SocietyID: r.SocietyID, UnitID: r.UnitID}
	if r.WorkID != nil {
		if at.Owners, err = q.ListWorkReaders(ctx, *r.WorkID); err != nil {
			return r, at, err
		}
	} else if r.HouseholdHere {
		people, err := hosts(ctx, q, r.UnitID)
		if err != nil {
			return r, at, err
		}
		at.Owners = people.logins()
	}
	return r, at, hide(p, p.Require(permission, at), authorization.PassView, at, "pass")
}

type NewPass struct {
	VisitorName string `json:"visitor_name"`
	Purpose     string `json:"purpose"`
	PartySize   int32  `json:"party_size"`
	// People are the names of a group. The guard ticks who comes in and who leaves.
	People []string `json:"people"`
	particulars
	SingleUse   bool        `json:"single_use"`
	FirstDay    pgtype.Date `json:"first_day"`
	LastDay     pgtype.Date `json:"last_day"`
	Weekdays    []int16     `json:"weekdays"`
	FromMinute  int16       `json:"from_minute"`
	UntilMinute int16       `json:"until_minute"`
	// Overnight says that the visitor stays the night, so that nobody asks why they are still inside.
	Overnight bool `json:"overnight"`
	// DailyCode gives the visitor a link to a code that is new each day, so that an old picture of it is of no use.
	DailyCode bool `json:"daily_code"`
}

const (
	longestSingle    = 30
	longestRecurring = 366
)

func (in *NewPass) check(now time.Time, loc *time.Location) error {
	var v validate.Validator
	in.VisitorName = strings.TrimSpace(in.VisitorName)
	v.Text("visitor_name", in.VisitorName, 120)
	v.OneOf("purpose", in.Purpose, "guest", "delivery", "service", "other")
	if in.People = names(&v, "people", in.People, 50); len(in.People) > 0 {
		in.PartySize = int32(len(in.People)) //nolint:gosec // At most fifty.
	}
	party(&v, &in.PartySize)
	in.particulars.check(&v)
	v.Date("first_day", in.FirstDay)
	v.Date("last_day", in.LastDay)
	slices.Sort(in.Weekdays)
	in.Weekdays = slices.Compact(in.Weekdays)
	v.Check(!slices.ContainsFunc(in.Weekdays, func(d int16) bool { return d < 1 || d > 7 }), "weekdays", "Choose days of the week.")
	if len(in.Weekdays) == 0 || len(in.Weekdays) == 7 {
		in.Weekdays = nil
	}
	v.Check(in.FromMinute >= 0 && in.FromMinute < 24*60, "from_minute", "Choose a time.")
	v.Check(!in.DailyCode || !in.SingleUse, "daily_code", "Only a pass for several visits can have a new code each day.")
	v.Check(in.UntilMinute > 0 && in.UntilMinute <= 24*60, "until_minute", "Choose a time.")
	if err := v.Err(); err != nil {
		return err
	}
	days := int(in.LastDay.Time.Sub(in.FirstDay.Time).Hours()/24) + 1
	limit := longestRecurring
	if in.SingleUse {
		limit = longestSingle
	}
	v.Check(days >= 1, "last_day", "Choose a day that is not before the first.")
	v.Check(days <= limit, "last_day", fmt.Sprintf("Such a pass can last at most %d days.", limit))
	if err := v.Err(); err != nil {
		return err
	}
	v.Check(!schedule{in.FirstDay, in.LastDay, in.Weekdays, in.FromMinute, in.UntilMinute}.over(now, loc), "last_day", "This time has passed. Choose a later one.")
	return v.Err()
}

// Code is what a visitor or helper shows at the gate. It is only told once: we keep nothing that it could
// be read back from.
type Code struct {
	Token string `json:"token"`
	// Digits are for someone who cannot show the QR code.
	Digits string `json:"digits"`
	// Daily means that the token only opens the page with the code of the day. Then there are no digits.
	Daily bool `json:"daily"`
}

type NewCode struct {
	ID uuid.UUID `json:"id"`
	Code
}

func errBlocked() *apperr.Error {
	return apperr.Conflict("BLOCKED", "The society does not let this person or vehicle in. Ask the security supervisor.")
}

func (s *Service) CreatePass(ctx context.Context, p *authorization.Principal, unitID uuid.UUID, in NewPass) (out NewCode, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		u, people, err := forUnit(ctx, q, p, unitID, authorization.PassCreate)
		if err != nil {
			return err
		}
		society, err := q.GetSociety(ctx, u.SocietyID)
		if err != nil {
			return err
		}
		now, loc, err := clock(society)
		if err != nil {
			return err
		}
		if err := in.check(now, loc); err != nil {
			return err
		}
		sealed, hash := s.contact(u.SocietyID, in.Phone)
		if blocked, err := q.IsBlocked(ctx, dbgen.IsBlockedParams{SocietyID: u.SocietyID, PhoneHash: hash, Registration: in.Registration}); err != nil {
			return err
		} else if blocked {
			return errBlocked()
		}
		out.ID, err = q.CreatePass(ctx, dbgen.CreatePassParams{
			TenantID: u.TenantID, SocietyID: u.SocietyID, UnitID: u.ID, HouseholdSince: people.since(),
			VisitorName: in.VisitorName, Purpose: in.Purpose, PartySize: in.PartySize, Registration: in.Registration,
			PhoneSealed: sealed, PhoneHash: hash, SingleUse: in.SingleUse, FirstDay: in.FirstDay, LastDay: in.LastDay,
			Weekdays: in.Weekdays, FromMinute: in.FromMinute, UntilMinute: in.UntilMinute, Overnight: in.Overnight, DailyCode: in.DailyCode, CreatedBy: p.UserID,
		})
		if err != nil {
			return err
		}
		if len(in.People) > 0 {
			if err := q.AddPassPeople(ctx, dbgen.AddPassPeopleParams{TenantID: u.TenantID, SocietyID: u.SocietyID, PassID: out.ID, Names: in.People}); err != nil {
				return err
			}
		}
		if out.Code, err = s.newCode(ctx, q, dbgen.AddCredentialParams{TenantID: u.TenantID, SocietyID: u.SocietyID, PassID: &out.ID, Daily: in.DailyCode}); err != nil {
			return err
		}
		return record(ctx, q, p, "visitor.pass.create", "visitor_pass", u.SocietyID, out.ID, map[string]any{"unit_id": u.ID, "single_use": in.SingleUse, "daily_code": in.DailyCode, "names": len(in.People)})
	})
	return out, err
}

// codeHash belongs to one society, so equal codes elsewhere do not matter.
func (s *Service) codeHash(societyID uuid.UUID, code string) []byte {
	return s.box.Fingerprint("gate code", societyID.String()+code)
}

// newCode makes the current code of a pass or card, in place of any earlier one.
func (s *Service) newCode(ctx context.Context, q *dbgen.Queries, row dbgen.AddCredentialParams) (Code, error) {
	if err := q.ReplaceCredentials(ctx, dbgen.ReplaceCredentialsParams{PassID: row.PassID, HelperID: row.HelperID}); err != nil {
		return Code{}, err
	}
	var out Code
	out.Token, row.TokenHash = secure.NewToken()
	if row.Daily {
		out.Daily = true
		// No six digits open this, whatever somebody types.
		_, row.CodeHash = secure.NewToken()
		return out, q.AddCredential(ctx, row)
	}
	today, err := q.SocietyToday(ctx, row.SocietyID)
	if err != nil {
		return out, err
	}
	for range 20 {
		n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
		if err != nil {
			return out, err
		}
		out.Digits = fmt.Sprintf("%06d", n)
		row.CodeHash = s.codeHash(row.SocietyID, out.Digits)
		if taken, err := q.CodeInUse(ctx, dbgen.CodeInUseParams{SocietyID: row.SocietyID, CodeHash: row.CodeHash, Today: today}); err != nil {
			return out, err
		} else if !taken {
			return out, q.AddCredential(ctx, row)
		}
	}
	return out, apperr.Conflict("NO_CODE", "No free code was found. Try again.")
}

func (s *Service) RenewPassCode(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Code, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, _, err := s.lockPass(ctx, q, p, id)
		if err != nil {
			return err
		}
		if r.RevokedAt != nil || !r.HouseholdHere {
			return apperr.Conflict("PASS_CANCELLED", "This pass was cancelled.")
		}
		if out, err = s.newCode(ctx, q, dbgen.AddCredentialParams{TenantID: r.TenantID, SocietyID: r.SocietyID, PassID: &id, Daily: r.DailyCode}); err != nil {
			return err
		}
		return record(ctx, q, p, "visitor.pass.renew_code", "visitor_pass", r.SocietyID, id, map[string]any{})
	})
	return out, err
}

func (s *Service) lockPass(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (dbgen.GetPassRow, authorization.Resource, error) {
	r, at, err := loadPass(ctx, q, p, id, authorization.PassCreate)
	if err != nil {
		return r, at, err
	}
	if _, err := q.LockPass(ctx, id); err != nil {
		return r, at, err
	}
	r, err = q.GetPass(ctx, id)
	return r, at, err
}

func (s *Service) RevokePass(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, _, err := s.lockPass(ctx, q, p, id)
		if err != nil {
			return err
		}
		if r.WorkID != nil {
			return apperr.Conflict("PASS_OF_WORK", "This pass belongs to renovation work. It ends when the work ends.")
		}
		if n, err := q.RevokePass(ctx, dbgen.RevokePassParams{RevokedBy: p.UserID, ID: id}); err != nil || n == 0 {
			return err
		}
		return record(ctx, q, p, "visitor.pass.revoke", "visitor_pass", r.SocietyID, id, map[string]any{})
	})
}
