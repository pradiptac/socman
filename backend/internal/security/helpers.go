package security

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// attendance is how far back the days of a helper are shown.
const attendance = 31 * 24 * time.Hour

var helperKinds = []string{"cleaner", "cook", "driver", "childcare", "nurse", "gardener", "other"}

type Engagement struct {
	ID       uuid.UUID `json:"id"`
	UnitID   uuid.UUID `json:"unit_id"`
	UnitCode string    `json:"unit_code"`
	Since    time.Time `json:"since"`
}

type HelperListItem struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Kind string    `json:"kind"`
	// Engagements are those that the reader may see: a resident only their own household's.
	Engagements []Engagement `json:"engagements"`
	Blocked     bool         `json:"blocked"`
	InsideSince *time.Time   `json:"inside_since"`
	CreatedAt   time.Time    `json:"created_at"`
}

// Helpers lists the household help of the society, newest first. A resident gets those who work for their
// household.
func (s *Service) Helpers(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[HelperListItem], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		onlyFor, err := ownOrAll(ctx, q, p, societyID, authorization.HelperView)
		if err != nil {
			return err
		}
		rows, err := q.ListHelpers(ctx, dbgen.ListHelpersParams{SocietyID: societyID, OnlyFor: onlyFor, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch()})
		if err != nil {
			return err
		}
		ids := make([]uuid.UUID, len(rows))
		for i, r := range rows {
			ids[i] = r.ID
		}
		work, err := visibleWork(ctx, q, p, onlyFor == nil, ids)
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListHelpersRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
			func(r dbgen.ListHelpersRow) HelperListItem {
				item := HelperListItem{r.ID, r.Name, r.Kind, engagementsOf(work, r.ID), r.BlockedAt != nil, nil, r.CreatedAt}
				if r.InsideSince.Unix() > 0 {
					item.InsideSince = &r.InsideSince
				}
				return item
			})
		return err
	})
	return page, err
}

// visibleWork lists the current engagements of helpers. For whom else someone works is not the business
// of a household.
func visibleWork(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, all bool, helpers []uuid.UUID) ([]dbgen.ListEngagementsRow, error) {
	work, err := q.ListEngagements(ctx, helpers)
	if err != nil || all {
		return work, err
	}
	var units []uuid.UUID
	for _, e := range work {
		units = append(units, e.UnitID)
	}
	people, err := q.ListHosts(ctx, units)
	return slices.DeleteFunc(work, func(e dbgen.ListEngagementsRow) bool {
		return !slices.ContainsFunc(people, func(h dbgen.ListHostsRow) bool {
			return h.UnitID == e.UnitID && h.UserID != nil && *h.UserID == p.UserID
		})
	}), err
}

func engagementsOf(work []dbgen.ListEngagementsRow, helper uuid.UUID) []Engagement {
	out := []Engagement{}
	for _, e := range work {
		if e.HelperID == helper {
			out = append(out, Engagement{e.ID, e.UnitID, e.UnitCode, e.CreatedAt})
		}
	}
	return out
}

type Attendance struct {
	VisitID   uuid.UUID  `json:"visit_id"`
	EnteredAt time.Time  `json:"entered_at"`
	LeftAt    *time.Time `json:"left_at"`
}

type Helper struct {
	HelperListItem
	// Phone and BlockedReason are null for someone who may not see them.
	Phone         *string `json:"phone"`
	BlockedReason *string `json:"blocked_reason"`
	// Days are when they came and went in the last 31 days.
	Days      []Attendance `json:"days"`
	CanChange bool         `json:"can_change"`
	// CanRenew is false for a household that shares the helper with others.
	CanRenew bool `json:"can_renew"`
	CanBlock bool `json:"can_block"`
}

func (s *Service) Helper(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Helper, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		h, at, err := loadHelper(ctx, q, p, id, authorization.HelperView)
		if err != nil {
			return err
		}
		everyone := at
		everyone.Owners = nil
		work, err := visibleWork(ctx, q, p, p.Holds(authorization.HelperView, everyone), []uuid.UUID{id})
		if err != nil {
			return err
		}
		visits, err := q.ListHelperVisits(ctx, dbgen.ListHelperVisitsParams{HelperID: id, Since: time.Now().Add(-attendance)})
		if err != nil {
			return err
		}
		if !p.Holds(authorization.HelperView, everyone) {
			// When they came before they worked here is the business of others.
			visits = slices.DeleteFunc(visits, func(v dbgen.ListHelperVisitsRow) bool {
				return !slices.ContainsFunc(work, func(e dbgen.ListEngagementsRow) bool { return !v.EnteredAt.Before(e.CreatedAt) })
			})
		}
		renews, err := mayRenew(ctx, q, p, h, at)
		if err != nil {
			return err
		}
		out = Helper{
			HelperListItem: HelperListItem{h.ID, h.Name, h.Kind, engagementsOf(work, id), h.BlockedAt != nil, nil, h.CreatedAt},
			Days: httpx.Convert(visits, func(v dbgen.ListHelperVisitsRow) Attendance {
				return Attendance{v.ID, v.EnteredAt, v.LeftAt}
			}),
			CanChange: p.Holds(authorization.HelperManage, at), CanRenew: renews, CanBlock: p.Holds(authorization.BlocklistManage, at),
		}
		if len(visits) > 0 && visits[0].LeftAt == nil {
			out.InsideSince = &visits[0].EnteredAt
		}
		if out.CanBlock {
			out.BlockedReason = h.BlockedReason
		}
		if p.Holds(authorization.ContactView, at) {
			out.Phone, err = s.open(h.SocietyID, h.PhoneSealed)
		}
		return err
	})
	return out, err
}

// mayRenew keeps a household from taking the card away from someone who works for others too. They all rely on it, and
// a phone number is all that it takes to register them once more.
func mayRenew(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, h dbgen.SecurityHelper, at authorization.Resource) (bool, error) {
	if !p.Holds(authorization.HelperManage, at) {
		return false, nil
	}
	at.Owners = nil
	if p.Holds(authorization.HelperManage, at) {
		return true, nil
	}
	work, err := q.ListEngagements(ctx, []uuid.UUID{h.ID})
	return len(work) <= 1, err
}

func loadHelper(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.SecurityHelper, authorization.Resource, error) {
	h, err := q.GetHelper(ctx, id)
	if database.IsNoRows(err) || err == nil && outside(p, h.TenantID, h.SocietyID) {
		return h, authorization.Resource{}, apperr.NotFound("person")
	}
	if err != nil {
		return h, authorization.Resource{}, err
	}
	at := authorization.Resource{ID: h.ID, TenantID: h.TenantID, SocietyID: h.SocietyID}
	work, err := q.ListEngagements(ctx, []uuid.UUID{id})
	if err != nil {
		return h, at, err
	}
	for _, e := range work {
		people, err := hosts(ctx, q, e.UnitID)
		if err != nil {
			return h, at, err
		}
		at.Owners = append(at.Owners, people.logins()...)
	}
	return h, at, hide(p, p.Require(permission, at), authorization.HelperView, at, "person")
}

type NewHelper struct {
	Name  string  `json:"name"`
	Kind  string  `json:"kind"`
	Phone *string `json:"phone"`
}

type AddedHelper struct {
	ID uuid.UUID `json:"id"`
	// Code is null for someone who already works here for others: the card that they have goes on working.
	Code *Code `json:"code"`
}

// AddHelper registers someone who works for a household. A phone number that is already known means the
// same person.
func (s *Service) AddHelper(ctx context.Context, p *authorization.Principal, unitID uuid.UUID, in NewHelper) (out AddedHelper, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		u, people, err := forUnit(ctx, q, p, unitID, authorization.HelperManage)
		if err != nil {
			return err
		}
		in.Name = strings.TrimSpace(in.Name)
		contact := particulars{Phone: in.Phone}
		var v validate.Validator
		v.Text("name", in.Name, 120)
		v.OneOf("kind", in.Kind, helperKinds...)
		contact.check(&v)
		if err := v.Err(); err != nil {
			return err
		}
		sealed, hash := s.contact(u.SocietyID, contact.Phone)
		if blocked, err := q.IsBlocked(ctx, dbgen.IsBlockedParams{SocietyID: u.SocietyID, PhoneHash: hash}); err != nil {
			return err
		} else if blocked {
			return errBlocked()
		}
		if hash != nil {
			known, err := q.FindHelperByPhone(ctx, dbgen.FindHelperByPhoneParams{SocietyID: u.SocietyID, PhoneHash: hash})
			switch {
			case err == nil && known.BlockedAt != nil:
				return errBlocked()
			case err == nil:
				out.ID = known.ID
			case !database.IsNoRows(err):
				return err
			}
		}
		if out.ID == uuid.Nil {
			if out.ID, err = q.CreateHelper(ctx, dbgen.CreateHelperParams{
				TenantID: u.TenantID, SocietyID: u.SocietyID, Name: in.Name, Kind: in.Kind, PhoneSealed: sealed, PhoneHash: hash, CreatedBy: p.UserID,
			}); err != nil {
				return err
			}
			code, err := s.newCode(ctx, q, dbgen.AddCredentialParams{TenantID: u.TenantID, SocietyID: u.SocietyID, HelperID: &out.ID})
			if err != nil {
				return err
			}
			out.Code = &code
		}
		_, err = q.Engage(ctx, dbgen.EngageParams{TenantID: u.TenantID, SocietyID: u.SocietyID, HelperID: out.ID, UnitID: u.ID, HouseholdSince: people.since(), CreatedBy: p.UserID})
		if database.IsNoRows(err) {
			return apperr.Conflict("ALREADY_HELPS", "This person is already registered for this unit.")
		}
		if err != nil {
			return err
		}
		return record(ctx, q, p, "resident.helper.add", "helper", u.SocietyID, out.ID, map[string]any{"unit_id": u.ID, "kind": in.Kind})
	})
	if err != nil {
		return AddedHelper{}, err
	}
	return out, nil
}

// RenewHelperCode replaces a lost card. The old one stops working at once.
func (s *Service) RenewHelperCode(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Code, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		h, at, err := loadHelper(ctx, q, p, id, authorization.HelperManage)
		if err != nil {
			return err
		}
		if _, err := q.LockHelper(ctx, id); err != nil {
			return err
		}
		if allowed, err := mayRenew(ctx, q, p, h, at); err != nil {
			return err
		} else if !allowed {
			return apperr.Conflict("WORKS_FOR_OTHERS", "This person works for another household too. Ask the office for a new code.")
		}
		if out, err = s.newCode(ctx, q, dbgen.AddCredentialParams{TenantID: h.TenantID, SocietyID: h.SocietyID, HelperID: &id}); err != nil {
			return err
		}
		return record(ctx, q, p, "resident.helper.renew_code", "helper", h.SocietyID, id, map[string]any{})
	})
	return out, err
}

type Block struct {
	Reason string `json:"reason"`
}

// BlockHelper keeps someone out whoever they work for.
func (s *Service) BlockHelper(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Block) error {
	in.Reason = strings.TrimSpace(in.Reason)
	return s.setBlocked(ctx, p, id, &in.Reason, "resident.helper.block")
}

func (s *Service) UnblockHelper(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.setBlocked(ctx, p, id, nil, "resident.helper.unblock")
}

func (s *Service) setBlocked(ctx context.Context, p *authorization.Principal, id uuid.UUID, reason *string, action string) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		h, _, err := loadHelper(ctx, q, p, id, authorization.BlocklistManage)
		if err != nil {
			return err
		}
		if reason != nil {
			var v validate.Validator
			v.Text("reason", *reason, 500)
			if err := v.Err(); err != nil {
				return err
			}
		}
		if err := q.BlockHelper(ctx, dbgen.BlockHelperParams{Reason: reason, ID: id}); err != nil {
			return err
		}
		return record(ctx, q, p, action, "helper", h.SocietyID, id, map[string]any{})
	})
}

// EndEngagement records that someone no longer works for a household.
func (s *Service) EndEngagement(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		missing := apperr.NotFound("entry")
		e, err := q.GetEngagement(ctx, id)
		if database.IsNoRows(err) || err == nil && outside(p, e.TenantID, e.SocietyID) {
			return missing
		}
		if err != nil {
			return err
		}
		people, err := hosts(ctx, q, e.UnitID)
		if err != nil {
			return err
		}
		at := authorization.Resource{ID: id, TenantID: e.TenantID, SocietyID: e.SocietyID, UnitID: e.UnitID, Owners: people.logins()}
		if err := p.Require(authorization.HelperManage, at); err != nil {
			return hide(p, err, authorization.HelperView, at, "entry")
		}
		if err := q.EndEngagement(ctx, id); err != nil {
			return err
		}
		return record(ctx, q, p, "resident.helper.end", "helper", e.SocietyID, e.HelperID, map[string]any{"unit_id": e.UnitID})
	})
}
