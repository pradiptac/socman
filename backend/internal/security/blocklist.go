package security

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

type BlocklistEntry struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	Phone        *string   `json:"phone"`
	Registration *string   `json:"registration"`
	Reason       string    `json:"reason"`
	AddedBy      string    `json:"added_by"`
	CreatedAt    time.Time `json:"created_at"`
}

func (s *Service) Blocklist(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []BlocklistEntry, err error) {
	out = []BlocklistEntry{}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, err := inSociety(ctx, q, p, societyID, authorization.BlocklistManage); err != nil {
			return err
		}
		rows, err := q.ListBlocklist(ctx, societyID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			phone, err := s.open(societyID, r.PhoneSealed)
			if err != nil {
				return err
			}
			out = append(out, BlocklistEntry{r.ID, r.Name, phone, r.Registration, r.Reason, r.CreatedByName, r.CreatedAt})
		}
		return nil
	})
	return out, err
}

type NewBlocklistEntry struct {
	Name string `json:"name"`
	particulars
	Reason string `json:"reason"`
}

// AddToBlocklist needs a phone number or a vehicle to recognise the person by. A name alone would turn
// away others who share it.
func (s *Service) AddToBlocklist(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewBlocklistEntry) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := inSociety(ctx, q, p, societyID, authorization.BlocklistManage)
		if err != nil {
			return err
		}
		in.Name, in.Reason = strings.TrimSpace(in.Name), strings.TrimSpace(in.Reason)
		var v validate.Validator
		v.Text("name", in.Name, 120)
		v.Text("reason", in.Reason, 500)
		in.check(&v)
		v.Check(in.Phone != nil || in.Registration != nil, "phone", "Enter a phone number or a vehicle, so that the gate can recognise them.")
		if err := v.Err(); err != nil {
			return err
		}
		sealed, hash := s.contact(societyID, in.Phone)
		if id, err = q.AddBlocklistEntry(ctx, dbgen.AddBlocklistEntryParams{
			TenantID: society.TenantID, SocietyID: societyID, Name: in.Name, PhoneSealed: sealed, PhoneHash: hash,
			Registration: in.Registration, Reason: in.Reason, CreatedBy: p.UserID,
		}); err != nil {
			return err
		}
		return record(ctx, q, p, "security.blocklist.add", "blocklist_entry", societyID, id, map[string]any{})
	})
	return id, err
}

func (s *Service) RemoveFromBlocklist(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		missing := apperr.NotFound("entry")
		e, err := q.GetBlocklistEntry(ctx, id)
		if database.IsNoRows(err) || err == nil && outside(p, e.TenantID, e.SocietyID) {
			return missing
		}
		if err != nil {
			return err
		}
		at := authorization.Resource{ID: id, TenantID: e.TenantID, SocietyID: e.SocietyID}
		if err := p.Require(authorization.BlocklistManage, at); err != nil {
			return hide(p, err, authorization.BlocklistManage, at, "entry")
		}
		if err := q.RemoveBlocklistEntry(ctx, id); err != nil {
			return err
		}
		return record(ctx, q, p, "security.blocklist.remove", "blocklist_entry", e.SocietyID, id, map[string]any{})
	})
}
