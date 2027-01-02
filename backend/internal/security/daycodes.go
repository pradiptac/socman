package security

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/security/gatecode"
)

// A pass for several visits can have a new code each day. The visitor has a link that shows the one of today. The codes
// follow from our key, the link and the day, so that we can show one again although we only keep its hash. See ADR-0074.

// dayOf is a pass on one day.
type dayOf struct {
	credential uuid.UUID
	day        pgtype.Date
}

func (s *Service) dayCode(credential uuid.UUID, day pgtype.Date, attempt int16) Code {
	of := fmt.Sprintf("%s %s %d", credential, day.Time.Format(time.DateOnly), attempt)
	n := binary.BigEndian.Uint64(s.box.Fingerprint("digits of the day", of)) % 1_000_000
	return Code{Token: base64.RawURLEncoding.EncodeToString(s.box.Fingerprint("code of the day", of)), Digits: fmt.Sprintf("%06d", n), Daily: true}
}

// dayCodes returns the codes of some passes on some days, and makes those that are missing.
func (s *Service) dayCodes(ctx context.Context, q *dbgen.Queries, credentials []dbgen.SecurityCredential, days []pgtype.Date, today pgtype.Date) (map[dayOf]dbgen.SecurityDayCode, error) {
	out := map[dayOf]dbgen.SecurityDayCode{}
	if len(credentials) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, len(credentials))
	for i, c := range credentials {
		ids[i] = c.ID
	}
	load := func() error {
		rows, err := q.ListDayCodes(ctx, dbgen.ListDayCodesParams{CredentialIds: ids, Days: days})
		for _, r := range rows {
			out[dayOf{r.CredentialID, r.Day}] = r
		}
		return err
	}
	if err := load(); err != nil {
		return nil, err
	}
	for _, c := range credentials {
		for _, day := range days {
			if _, there := out[dayOf{c.ID, day}]; !there {
				if err := s.makeDayCode(ctx, q, c, day, today); err != nil {
					return nil, err
				}
			}
		}
	}
	// Read again, because somebody else may have made one at the same time.
	if err := load(); err != nil {
		return nil, err
	}
	if len(out) != len(credentials)*len(days) {
		return nil, apperr.Conflict("NO_CODE", "No free code was found. Try again.")
	}
	return out, nil
}

func (s *Service) makeDayCode(ctx context.Context, q *dbgen.Queries, c dbgen.SecurityCredential, day, today pgtype.Date) error {
	for attempt := range int16(20) {
		code := s.dayCode(c.ID, day, attempt)
		hash := s.codeHash(c.SocietyID, code.Digits)
		if taken, err := q.CodeInUse(ctx, dbgen.CodeInUseParams{SocietyID: c.SocietyID, CodeHash: hash, Today: today}); err != nil {
			return err
		} else if taken {
			continue
		}
		_, err := q.AddDayCode(ctx, dbgen.AddDayCodeParams{
			CredentialID: c.ID, Day: day, TenantID: c.TenantID, SocietyID: c.SocietyID, Attempt: attempt, TokenHash: secure.HashToken(code.Token), CodeHash: hash,
		})
		return err
	}
	return nil
}

// daysOf lists the days of a society that some time touches.
func daysOf(from, until time.Time, loc *time.Location) []pgtype.Date {
	year, month, day := from.In(loc).Date()
	var out []pgtype.Date
	for d := time.Date(year, month, day, 0, 0, 0, 0, time.UTC); time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, loc).Before(until); d = d.AddDate(0, 0, 1) {
		out = append(out, pgtype.Date{Time: d, Valid: true})
	}
	return out
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// DayCode is what the visitor sees behind their link.
type DayCode struct {
	SocietyName string `json:"society_name"`
	VisitorName string `json:"visitor_name"`
	// Inside says that they came in and need the code to leave.
	Inside bool `json:"inside"`
	// Code is empty on a day without a visit.
	Code *Code `json:"code"`
	// From and Until are the time for which the code is meant, or the next time when they are expected.
	From  time.Time `json:"from"`
	Until time.Time `json:"until"`
	// ChangesAt is when to look again.
	ChangesAt time.Time `json:"changes_at"`
	// Timezone is the one of the society, for the times on the page.
	Timezone string `json:"timezone"`
}

func (s *Service) postDayCode(w http.ResponseWriter, r *http.Request) error {
	in, err := httpx.Decode[AskToken](w, r)
	if err != nil {
		return err
	}
	out, err := s.DayCode(r.Context(), strings.TrimSpace(in.Token))
	if err != nil {
		return err
	}
	return httpx.OK(w, r, http.StatusOK, out)
}

// DayCode shows the code of today to whoever has the link.
func (s *Service) DayCode(ctx context.Context, token string) (out DayCode, err error) {
	found, err := s.codes.FindDaily(ctx, token)
	if err != nil {
		return out, err
	}
	err = s.db.TenantTx(ctx, found.TenantID, func(q *dbgen.Queries) error {
		pass, err := q.GetPass(ctx, found.PassID)
		if err != nil {
			return err
		}
		loc, err := time.LoadLocation(found.Timezone)
		if err != nil {
			return err
		}
		now := time.Now()
		when := scheduleOf(pass)
		inside := true
		if _, err := q.FindOpenVisit(ctx, dbgen.FindOpenVisitParams{PassID: &found.PassID}); database.IsNoRows(err) {
			inside = false
		} else if err != nil {
			return err
		}
		// Whoever is inside needs the code to leave, at any time.
		if !inside && (pass.RevokedAt != nil || !pass.HouseholdHere || when.over(now, loc)) {
			return gatecode.NoDaily()
		}
		year, month, day := now.In(loc).Date()
		tomorrow := time.Date(year, month, day+1, 0, 0, 0, 0, loc)
		// The end is far enough away for a pass of one day of the week.
		next := when.spans(now, later(tomorrow, when.first.Time).AddDate(0, 0, 9), loc)
		if inside {
			next = []span{{now, tomorrow}}
		}
		if len(next) == 0 {
			return gatecode.NoDaily()
		}
		out = DayCode{SocietyName: found.SocietyName, VisitorName: pass.VisitorName, Inside: inside, From: next[0].from, Until: next[0].until, ChangesAt: tomorrow, Timezone: found.Timezone}
		if !next[0].from.Before(tomorrow) {
			return nil
		}
		today := daysOf(now, now.Add(time.Nanosecond), loc)
		c := dbgen.SecurityCredential{ID: found.CredentialID, TenantID: found.TenantID, SocietyID: found.SocietyID}
		codes, err := s.dayCodes(ctx, q, []dbgen.SecurityCredential{c}, today, today[0])
		if err != nil {
			return err
		}
		code := s.dayCode(c.ID, today[0], codes[dayOf{c.ID, today[0]}].Attempt)
		out.Code = &code
		return nil
	})
	return out, err
}
