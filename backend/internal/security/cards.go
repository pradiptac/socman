package security

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// Card opens the gates for one person of a household. Its number is not kept, only how it ends.
type Card struct {
	ID         uuid.UUID `json:"id"`
	UnitID     uuid.UUID `json:"unit_id"`
	UnitCode   string    `json:"unit_code"`
	HolderName string    `json:"holder_name"`
	Ending     string    `json:"ending"`
	IssuedAt   time.Time `json:"issued_at"`
	// Status is "valid", "blocked", or "left" when its person does not belong to the household any more.
	Status        string     `json:"status"`
	BlockedReason *string    `json:"blocked_reason"`
	LastUsedAt    *time.Time `json:"last_used_at"`
}

func cardOf(r dbgen.ListCardsRow) Card {
	c := Card{r.ID, r.UnitID, r.UnitCode, r.HolderName, r.Ending, r.IssuedAt, "valid", r.BlockedReason, nil}
	if r.BlockedAt != nil {
		c.Status = "blocked"
	} else if !r.Valid {
		c.Status = "left"
	}
	if r.LastUsedAt.Unix() > 0 {
		c.LastUsedAt = &r.LastUsedAt
	}
	return c
}

func (s *Service) Cards(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[Card], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := inSociety(ctx, q, p, societyID, authorization.CardView); err != nil {
			return err
		}
		rows, err := q.ListCards(ctx, dbgen.ListCardsParams{SocietyID: societyID, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c, func(r dbgen.ListCardsRow) (time.Time, uuid.UUID) { return r.IssuedAt, r.ID }, cardOf)
		return err
	})
	return page, err
}

// CardsOfUnit is what a household sees of its own cards.
func (s *Service) CardsOfUnit(ctx context.Context, p *authorization.Principal, unitID uuid.UUID) (out []Card, err error) {
	out = []Card{}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		u, _, err := forUnit(ctx, q, p, unitID, authorization.CardView)
		if err != nil {
			return err
		}
		rows, err := q.ListCards(ctx, dbgen.ListCardsParams{SocietyID: u.SocietyID, UnitID: &unitID, BeforeAt: time.Now().Add(time.Minute), RowLimit: 100})
		out = httpx.Convert(rows, cardOf)
		return err
	})
	return out, err
}

type NewCard struct {
	ResidentID uuid.UUID `json:"resident_id"`
	// Number is what is printed on the card or what a reader types.
	Number string `json:"number"`
}

// cardNumber gives a number one spelling, however it is grouped.
func cardNumber(s string) string {
	return strings.Map(func(r rune) rune {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return unicode.ToUpper(r)
		}
		return -1
	}, s)
}

func (s *Service) cardHash(societyID uuid.UUID, number string) []byte {
	return s.box.Fingerprint("access card", societyID.String()+cardNumber(number))
}

// IssueCard gives a card to someone who belongs to the household of a unit today.
func (s *Service) IssueCard(ctx context.Context, p *authorization.Principal, unitID uuid.UUID, in NewCard) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		u, people, err := forUnit(ctx, q, p, unitID, authorization.CardManage)
		if err != nil {
			return err
		}
		number := cardNumber(in.Number)
		var v validate.Validator
		v.Check(slices.ContainsFunc(people, func(h dbgen.ListHostsRow) bool { return h.ResidentID == in.ResidentID }), "resident_id", "Choose someone who lives in this unit or owns it.")
		v.Check(len(number) >= 4 && len(number) <= 32, "number", "Enter the number of the card, with 4 to 32 letters and digits.")
		if err := v.Err(); err != nil {
			return err
		}
		id, err = q.IssueCard(ctx, dbgen.IssueCardParams{
			TenantID: u.TenantID, SocietyID: u.SocietyID, UnitID: unitID, HouseholdSince: people.since(), ResidentID: in.ResidentID,
			NumberHash: s.cardHash(u.SocietyID, number), Ending: number[len(number)-min(4, len(number)/2):], IssuedBy: p.UserID,
		})
		if database.IsUniqueViolation(err) {
			return apperr.Invalid(apperr.Detail{Field: "number", Message: "This card belongs to someone already. Block it there first."})
		}
		if err != nil {
			return err
		}
		return record(ctx, q, p, "security.card.issue", "access_card", u.SocietyID, id, map[string]any{"unit_id": unitID, "resident_id": in.ResidentID})
	})
	return id, err
}

type CardBlock struct {
	Reason string `json:"reason"`
}

// BlockCard stops a card at once and for good. Its household can do it as well, because a lost card should
// not wait for the office.
func (s *Service) BlockCard(ctx context.Context, p *authorization.Principal, id uuid.UUID, in CardBlock) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := q.GetCard(ctx, id)
		c := r.SecurityAccessCard
		if database.IsNoRows(err) || err == nil && outside(p, c.TenantID, c.SocietyID) {
			return apperr.NotFound("card")
		}
		if err != nil {
			return err
		}
		people, err := hosts(ctx, q, c.UnitID)
		if err != nil {
			return err
		}
		at := authorization.Resource{ID: id, TenantID: c.TenantID, SocietyID: c.SocietyID, BuildingID: r.BuildingID, UnitID: c.UnitID}
		if people.since() == c.HouseholdSince {
			at.Owners = people.logins()
		}
		if err := p.Require(authorization.CardBlock, at); err != nil {
			return hide(p, err, authorization.CardView, at, "card")
		}
		var v validate.Validator
		v.OneOf("reason", in.Reason, "lost", "stolen", "returned", "other")
		if err := v.Err(); err != nil {
			return err
		}
		n, err := q.BlockCard(ctx, dbgen.BlockCardParams{BlockedBy: p.UserID, Reason: in.Reason, ID: id})
		if err != nil {
			return err
		}
		if n == 0 {
			return apperr.Conflict("BLOCKED_ALREADY", "This card is blocked already.")
		}
		return record(ctx, q, p, "security.card.block", "access_card", c.SocietyID, id, map[string]any{"unit_id": c.UnitID, "reason": in.Reason})
	})
}
