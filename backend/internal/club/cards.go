package club

import (
	"context"
	"crypto/hmac"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

const cardPrefix = "club"

// cardCode is what the QR code of a member holds. Nothing of it is stored: the last part proves that it
// came from here, and a new card counts the version up, which makes the old one worthless.
func (s *Service) cardCode(person uuid.UUID, version int32) string {
	body := fmt.Sprintf("%s.%s.%d", cardPrefix, person, version)
	return body + "." + hex.EncodeToString(s.box.Fingerprint("club card", body)[:16])
}

func (s *Service) readCard(code string) (person uuid.UUID, version int32, ok bool) {
	parts := strings.Split(strings.TrimSpace(code), ".")
	if len(parts) != 4 || parts[0] != cardPrefix {
		return person, 0, false
	}
	person, err := uuid.Parse(parts[1])
	n, err2 := strconv.ParseInt(parts[2], 10, 32)
	if err != nil || err2 != nil {
		return person, 0, false
	}
	version = int32(n)
	return person, version, hmac.Equal([]byte(s.cardCode(person, version)), []byte(strings.TrimSpace(code)))
}

type Card struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// holder loads a person whose card the principal may have: their own, that of someone on the membership
// they are the main member of, or any for the office.
func holder(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (dbgen.GetClubPersonRow, dbgen.ClubClub, error) {
	x, err := q.GetClubPerson(ctx, id)
	if err == nil && x.ClubPerson.RemovedAt != nil {
		err = apperr.NotFound("member")
	}
	if err := accounting.Found(err, "member"); err != nil {
		return x, dbgen.ClubClub{}, err
	}
	_, c, err := loadMembership(ctx, q, p, x.ClubPerson.MembershipID, authorization.ClubMembershipView)
	if err != nil {
		return x, c, err
	}
	if x.UserID != nil && *x.UserID == p.UserID {
		return x, c, nil
	}
	_, err = byMainOrOffice(ctx, q, p, c, x.ClubPerson.MembershipID)
	return x, c, err
}

func (s *Service) Card(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Card, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		x, _, err := holder(ctx, q, p, id)
		out = Card{s.cardCode(id, x.ClubPerson.CardVersion), x.ClubPerson.Name}
		return err
	})
	if err != nil {
		return Card{}, err
	}
	return out, nil
}

// ReplaceCard is for a card that someone else may have a picture of.
func (s *Service) ReplaceCard(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		x, c, err := holder(ctx, q, p, id)
		if err != nil {
			return err
		}
		if _, err := q.NewClubCard(ctx, id); err != nil {
			return err
		}
		return record(ctx, q, p.UserID, c, "card.replace", "club_person", id, x.ClubPerson.Name, nil)
	})
}

type CardCheck struct {
	Code string `json:"code"`
}

// Checked says whether someone may use the club, and what they booked today.
type Checked struct {
	ClubID       uuid.UUID     `json:"club_id"`
	ClubName     string        `json:"club_name"`
	MembershipID uuid.UUID     `json:"membership_id"`
	Name         string        `json:"name"`
	Number       *int32        `json:"number"`
	PlanName     string        `json:"plan_name"`
	State        string        `json:"state"`
	LastDay      pgtype.Date   `json:"last_day"`
	Blocked      bool          `json:"blocked"`
	Bookings     []BookingItem `json:"bookings"`
}

// Check reads the card of a member, at the gate or at the desk of the club.
func (s *Service) Check(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in CardCheck) (out Checked, err error) {
	unknown := apperr.New(404, "CARD_UNKNOWN", "This is not a valid member card. It may have been replaced by a new one.")
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := tenancy.LoadSociety(ctx, q, p, societyID); err != nil {
			return err
		}
		id, version, ok := s.readCard(in.Code)
		if !ok {
			return unknown
		}
		x, err := q.GetClubPerson(ctx, id)
		if database.IsNoRows(err) || err == nil && (x.ClubPerson.RemovedAt != nil || x.ClubPerson.CardVersion != version || x.ClubPerson.SocietyID != societyID) {
			return unknown
		}
		if err != nil {
			return err
		}
		c, err := q.GetClub(ctx, x.ClubPerson.ClubID)
		if err != nil {
			return err
		}
		// Guards let the members of every club in, and everyone else those of the club where they work.
		if !p.Holds(authorization.ClubMembershipCheck, at(c)) && !p.HoldsAtAGate(authorization.ClubMembershipCheck) {
			return unknown
		}
		m, err := q.GetClubMembership(ctx, x.ClubPerson.MembershipID)
		if err != nil {
			return err
		}
		out = Checked{
			c.ID, c.Name, m.ClubMembership.ID, x.ClubPerson.Name, m.ClubMembership.Number, m.ClubPlan.Name, m.ClubStanding.State,
			m.ClubStanding.LastDay, m.ClubStanding.Blocked,
			[]BookingItem{},
		}
		if !p.Holds(authorization.BookingView, at(c)) {
			return nil
		}
		_, loc, err := zone(ctx, q, c)
		if err != nil {
			return err
		}
		y, month, d := time.Now().In(loc).Date()
		rows, err := q.ListBookingsBetween(ctx, dbgen.ListBookingsBetweenParams{
			ClubID: c.ID, FromTime: time.Now(), UntilTime: time.Date(y, month, d+1, 0, 0, 0, 0, loc), MembershipID: &m.ClubMembership.ID,
		})
		out.Bookings = append(out.Bookings, bookingItems(rows)...)
		return err
	})
	return out, err
}
