package resident

import (
	"context"
	"net/http"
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

// Purposes of a consent.
const (
	shareName  = "directory"
	sharePhone = "directory_phone"
	shareEmail = "directory_email"
	gateCalls  = "gate_calls"
)

// Sharing is what other residents see of someone. Without Listed they see nothing. GateCalls stands on its
// own: the gate may phone the person about a visitor, and the guard's phone then shows the number.
type Sharing struct {
	Listed bool `json:"listed"`
	Phone  bool `json:"phone"`
	Email  bool `json:"email"`

	GateCalls bool `json:"gate_calls"`
}

// Self is a resident's own record.
type Self struct {
	ID          uuid.UUID `json:"id"`
	DisplayName string    `json:"display_name"`
	Email       *string   `json:"email"`
	Phone       *string   `json:"phone"`
	Version     int32     `json:"version"`
	Sharing     Sharing   `json:"sharing"`
	// Units are the ones that they own or live in today, or own once the office has verified it.
	Units         []Link         `json:"units"`
	IdentityCheck *IdentityCheck `json:"identity_check"`
}

func (s *Service) Self(ctx context.Context, p *authorization.Principal) (out Self, err error) {
	err = s.asSelf(ctx, p, authorization.SelfView, func(q *dbgen.Queries, r dbgen.GetResidentRow) error {
		units, err := listUnits(ctx, q, r.SocietyID, r.ID)
		if err != nil {
			return err
		}
		purposes, err := q.ListConsents(ctx, r.ID)
		if err != nil {
			return err
		}
		check, err := latestCheck(ctx, q, r.ID)
		shows := func(purpose string) bool { return slices.Contains(purposes, purpose) }
		out = Self{
			r.ID, r.DisplayName, r.Email, r.Phone, r.Version,
			Sharing{shows(shareName), shows(sharePhone), shows(shareEmail), shows(gateCalls)},
			slices.DeleteFunc(units, func(l Link) bool { return !l.Current }), check,
		}
		return err
	})
	return out, err
}

// SelfChange holds what residents change without the office. Names and ownership need its approval.
type SelfChange struct {
	Phone   *string `json:"phone"`
	Version int32   `json:"version"`
}

func (s *Service) UpdateSelf(ctx context.Context, p *authorization.Principal, in SelfChange) error {
	return s.asSelf(ctx, p, authorization.SelfManage, func(q *dbgen.Queries, r dbgen.GetResidentRow) error {
		in.Phone = validate.Clean(in.Phone)
		var v validate.Validator
		v.Optional("phone", in.Phone, 30)
		if err := v.Err(); err != nil {
			return err
		}
		if _, err := q.UpdateResidentPhone(ctx, dbgen.UpdateResidentPhoneParams{Phone: in.Phone, ID: r.ID, Version: in.Version}); database.IsNoRows(err) {
			return apperr.StaleVersion()
		} else if err != nil {
			return err
		}
		return record(ctx, q, p, "resident.self.update", r.SocietyID, r.ID, map[string]any{"fields": []string{"phone"}})
	})
}

// SetSharing keeps when each consent was given and withdrawn.
func (s *Service) SetSharing(ctx context.Context, p *authorization.Principal, in Sharing) error {
	return s.asSelf(ctx, p, authorization.SelfManage, func(q *dbgen.Queries, r dbgen.GetResidentRow) error {
		purposes := []string{}
		for _, c := range []struct {
			given   bool
			purpose string
		}{{in.Listed, shareName}, {in.Listed && in.Phone, sharePhone}, {in.Listed && in.Email, shareEmail}, {in.GateCalls, gateCalls}} {
			if c.given {
				purposes = append(purposes, c.purpose)
			}
		}
		if err := q.WithdrawConsentsExcept(ctx, dbgen.WithdrawConsentsExceptParams{ResidentID: r.ID, Purposes: purposes}); err != nil {
			return err
		}
		if err := q.GrantConsents(ctx, dbgen.GrantConsentsParams{TenantID: r.TenantID, SocietyID: r.SocietyID, ResidentID: r.ID, Purposes: purposes}); err != nil {
			return err
		}
		return record(ctx, q, p, "resident.self.share", r.SocietyID, r.ID, map[string]any{"shares": purposes})
	})
}

func (s *Service) asSelf(ctx context.Context, p *authorization.Principal, permission string, fn func(*dbgen.Queries, dbgen.GetResidentRow) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		own, err := q.GetResidentOfLogin(ctx, dbgen.GetResidentOfLoginParams{SocietyID: p.SocietyID, UserID: p.UserID})
		if database.IsNoRows(err) {
			return apperr.NotFound("record of you")
		}
		if err != nil {
			return err
		}
		r, err := load(ctx, q, p, own.ID, permission)
		if err != nil {
			return err
		}
		return fn(q, r)
	})
}

// Neighbour shows no more than the person chose to share.
type Neighbour struct {
	ID          uuid.UUID `json:"id"`
	DisplayName string    `json:"display_name"`
	Units       string    `json:"units"`
	Phone       *string   `json:"phone"`
	Email       *string   `json:"email"`
}

func (s *Service) getDirectory(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "societyId", "society")
	if err != nil {
		return err
	}
	c, err := httpx.ParseNameCursor(r)
	if err != nil {
		return err
	}
	page, err := s.Directory(r.Context(), authorization.FromContext(r.Context()), id, strings.TrimSpace(r.URL.Query().Get("search")), c)
	if err != nil {
		return err
	}
	return httpx.Page(w, r, page)
}

// Directory lists the neighbours who agreed to it, in the order of names.
func (s *Service) Directory(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, search string, c httpx.NameCursor) (page httpx.PageOf[Neighbour], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if err := inSociety(ctx, q, p, societyID, authorization.DirectoryView); err != nil {
			return err
		}
		rows, err := q.ListDirectory(ctx, dbgen.ListDirectoryParams{SocietyID: societyID, AfterName: c.AfterName, AfterID: c.AfterID, Search: search, RowLimit: c.Fetch()})
		page = httpx.NewNamePage(rows, c,
			func(r dbgen.ListDirectoryRow) (string, uuid.UUID) { return r.DisplayName, r.ID },
			func(r dbgen.ListDirectoryRow) Neighbour {
				n := Neighbour{ID: r.ID, DisplayName: r.DisplayName, Units: r.Units}
				if r.ShowsPhone {
					n.Phone = r.Phone
				}
				if r.ShowsEmail {
					n.Email = r.Email
				}
				return n
			})
		return err
	})
	return page, err
}

// IdentityCheck says that someone saw an identity document. Its number is never asked for or kept.
type IdentityCheck struct {
	DocumentType string    `json:"document_type"`
	CheckedAt    time.Time `json:"checked_at"`
	CheckedBy    string    `json:"checked_by"`
}

type NewIdentityCheck struct {
	DocumentType string `json:"document_type"`
}

func (s *Service) CheckIdentity(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewIdentityCheck) (check uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := load(ctx, q, p, id, authorization.IdentityVerify)
		if err != nil {
			return err
		}
		if r.Kind != "person" {
			return apperr.Conflict("NOT_A_PERSON", "An organisation has no identity document.")
		}
		var v validate.Validator
		v.OneOf("document_type", in.DocumentType, "passport", "driving_licence", "national_identity", "voter_card", "other")
		if err := v.Err(); err != nil {
			return err
		}
		if check, err = q.CreateIdentityCheck(ctx, dbgen.CreateIdentityCheckParams{
			TenantID: r.TenantID, SocietyID: r.SocietyID, ResidentID: id, DocumentType: in.DocumentType, CheckedBy: p.UserID,
		}); err != nil {
			return err
		}
		own := r.UserID != nil && *r.UserID == p.UserID
		return record(ctx, q, p, "resident.identity.verify", r.SocietyID, id, map[string]any{"document_type": in.DocumentType, "checked_themselves": own})
	})
	return check, err
}

func latestCheck(ctx context.Context, q *dbgen.Queries, id uuid.UUID) (*IdentityCheck, error) {
	c, err := q.LatestIdentityCheck(ctx, id)
	if database.IsNoRows(err) {
		return nil, nil
	}
	return &IdentityCheck{c.DocumentType, c.CheckedAt, c.CheckedByName}, err
}
