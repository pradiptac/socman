package organization

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

type CommitteeListItem struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Purpose     *string   `json:"purpose"`
	Status      string    `json:"status"`
	MemberCount int64     `json:"member_count"`
}

func (s *Service) Committees(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (list []CommitteeListItem, err error) {
	err = s.inSociety(ctx, p, societyID, authorization.CommitteeView, func(q *dbgen.Queries, _ authorization.Resource) error {
		today, err := q.SocietyToday(ctx, societyID)
		if err != nil {
			return err
		}
		rows, err := q.ListCommittees(ctx, dbgen.ListCommitteesParams{Today: today, SocietyID: societyID})
		list = httpx.Convert(rows, func(r dbgen.ListCommitteesRow) CommitteeListItem {
			return CommitteeListItem{r.ID, r.Name, r.Purpose, r.Status, r.MemberCount}
		})
		return err
	})
	return list, err
}

// Term is one person's time in one position.
type Term struct {
	ID          uuid.UUID   `json:"id"`
	ResidentID  uuid.UUID   `json:"resident_id"`
	DisplayName string      `json:"display_name"`
	Position    string      `json:"position"`
	ValidFrom   pgtype.Date `json:"valid_from"`
	ValidUntil  pgtype.Date `json:"valid_until"`
	Current     bool        `json:"current"`
}

type Committee struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Purpose *string   `json:"purpose"`
	Status  string    `json:"status"`
	Version int32     `json:"version"`
	// Terms holds every term there ever was, newest first.
	Terms []Term `json:"terms"`
}

func (s *Service) Committee(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Committee, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		c, err := loadCommittee(ctx, q, p, id, authorization.CommitteeView)
		if err != nil {
			return err
		}
		today, err := q.SocietyToday(ctx, c.SocietyID)
		if err != nil {
			return err
		}
		rows, err := q.ListCommitteeMembers(ctx, id)
		out = Committee{c.ID, c.Name, c.Purpose, c.Status, c.Version, httpx.Convert(rows, func(r dbgen.ListCommitteeMembersRow) Term {
			current := !r.ValidFrom.Time.After(today.Time) && (!r.ValidUntil.Valid || r.ValidUntil.Time.After(today.Time))
			return Term{r.ID, r.ResidentID, r.DisplayName, r.Position, r.ValidFrom, r.ValidUntil, current}
		})}
		return err
	})
	return out, err
}

type NewCommittee struct {
	Name    string  `json:"name"`
	Purpose *string `json:"purpose"`
}

func (in *NewCommittee) check(v *validate.Validator) {
	in.Name, in.Purpose = strings.TrimSpace(in.Name), validate.Clean(in.Purpose)
	v.Text("name", in.Name, 120)
	v.Optional("purpose", in.Purpose, 500)
}

func (s *Service) CreateCommittee(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewCommittee) (id uuid.UUID, err error) {
	err = s.inSociety(ctx, p, societyID, authorization.CommitteeManage, func(q *dbgen.Queries, _ authorization.Resource) error {
		var v validate.Validator
		in.check(&v)
		if err := v.Err(); err != nil {
			return err
		}
		c, err := q.CreateCommittee(ctx, dbgen.CreateCommitteeParams{TenantID: p.TenantID, SocietyID: societyID, Name: in.Name, Purpose: in.Purpose})
		if err != nil {
			return explainCommittee(err)
		}
		id = c.ID
		return record(ctx, q, p, "society.committee.create", "committee", id, societyID, c.Name, nil)
	})
	return id, err
}

type CommitteeChange struct {
	NewCommittee
	// Status can become "dissolved", which ends every term. It never goes back.
	Status  string `json:"status"`
	Version int32  `json:"version"`
}

func (s *Service) UpdateCommittee(ctx context.Context, p *authorization.Principal, id uuid.UUID, in CommitteeChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		before, err := loadCommittee(ctx, q, p, id, authorization.CommitteeManage)
		if err != nil {
			return err
		}
		var v validate.Validator
		in.check(&v)
		v.OneOf("status", in.Status, "active", "dissolved")
		if err := v.Err(); err != nil {
			return err
		}
		if before.Status == "dissolved" {
			return errDissolved
		}
		if _, err := q.UpdateCommittee(ctx, dbgen.UpdateCommitteeParams{Name: in.Name, Purpose: in.Purpose, Status: in.Status, ID: id, Version: in.Version}); database.IsNoRows(err) {
			return apperr.StaleVersion()
		} else if err != nil {
			return explainCommittee(err)
		}
		meta := audit.Changes("name", before.Name, in.Name, "status", before.Status, in.Status)
		if in.Status == "dissolved" {
			today, err := q.SocietyToday(ctx, before.SocietyID)
			if err != nil {
				return err
			}
			if meta["terms_ended"], err = q.EndCommitteeMembers(ctx, dbgen.EndCommitteeMembersParams{ValidUntil: today, CommitteeID: id}); err != nil {
				return err
			}
		}
		return record(ctx, q, p, "society.committee.update", "committee", id, before.SocietyID, in.Name, meta)
	})
}

type NewTerm struct {
	ResidentID uuid.UUID   `json:"resident_id"`
	Position   string      `json:"position"`
	ValidFrom  pgtype.Date `json:"valid_from"`
	ValidUntil pgtype.Date `json:"valid_until"`
}

// StartTerm records that someone serves on a committee. It gives no permission by itself: roles do that,
// and an administrator assigns them.
func (s *Service) StartTerm(ctx context.Context, p *authorization.Principal, committeeID uuid.UUID, in NewTerm) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		c, err := loadCommittee(ctx, q, p, committeeID, authorization.CommitteeManage)
		if err != nil {
			return err
		}
		var v validate.Validator
		v.Check(in.ResidentID != uuid.Nil, "resident_id", "Choose a person.")
		v.OneOf("position", in.Position, "president", "vice_president", "secretary", "joint_secretary", "treasurer", "member")
		v.Period("valid_from", in.ValidFrom, "valid_until", in.ValidUntil)
		if err := v.Err(); err != nil {
			return err
		}
		if c.Status == "dissolved" {
			return errDissolved
		}
		id, err = q.CreateCommitteeMember(ctx, dbgen.CreateCommitteeMemberParams{
			TenantID: c.TenantID, SocietyID: c.SocietyID, CommitteeID: committeeID, ResidentID: in.ResidentID,
			Position: in.Position, ValidFrom: in.ValidFrom, ValidUntil: in.ValidUntil, CreatedBy: p.UserID,
		})
		if err != nil {
			return explainCommittee(err)
		}
		return record(ctx, q, p, "society.committee.start_term", "committee_member", id, c.SocietyID, c.Name,
			map[string]any{"resident_id": in.ResidentID, "position": in.Position, "from": in.ValidFrom, "until": in.ValidUntil})
	})
	return id, err
}

type End struct {
	ValidUntil pgtype.Date `json:"valid_until"`
}

func (s *Service) EndTerm(ctx context.Context, p *authorization.Principal, id uuid.UUID, in End) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		m, err := q.GetCommitteeMember(ctx, id)
		if err := reach(err, p, authorization.CommitteeManage, "committee term", id, m.TenantID, m.SocietyID); err != nil {
			return err
		}
		today, err := q.SocietyToday(ctx, m.SocietyID)
		if err != nil {
			return err
		}
		if m.ValidUntil.Valid && !m.ValidUntil.Time.After(today.Time) {
			return errTermEnded
		}
		var v validate.Validator
		v.Date("valid_until", in.ValidUntil)
		v.Check(!in.ValidUntil.Valid || !in.ValidUntil.Time.Before(m.ValidFrom.Time), "valid_until", "The term started on "+m.ValidFrom.Time.Format(time.DateOnly)+". Choose that day or a later one.")
		v.Check(!in.ValidUntil.Valid || !m.ValidUntil.Valid || !in.ValidUntil.Time.After(m.ValidUntil.Time), "valid_until", "A term cannot be extended. Record a new one instead.")
		if err := v.Err(); err != nil {
			return err
		}
		n, err := q.EndCommitteeMember(ctx, dbgen.EndCommitteeMemberParams{ValidUntil: in.ValidUntil, ID: id, Today: today})
		if err := one(n, err, errTermEnded); err != nil {
			return err
		}
		return record(ctx, q, p, "society.committee.end_term", "committee_member", id, m.SocietyID, m.CommitteeName,
			map[string]any{"resident_id": m.ResidentID, "position": m.Position, "until": in.ValidUntil})
	})
}

var (
	errDissolved = apperr.Conflict("DISSOLVED", "This committee was dissolved. Its record can be read but not changed.")
	errTermEnded = apperr.Conflict("ALREADY_ENDED", "This term has already ended.")
)

func loadCommittee(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.OrganizationCommittee, error) {
	c, err := q.GetCommittee(ctx, id)
	return c, reach(err, p, permission, "committee", c.ID, c.TenantID, c.SocietyID)
}

func explainCommittee(err error) error {
	switch database.Violated(err) {
	case "committees_society_id_name_key":
		return apperr.Invalid(apperr.Detail{Field: "name", Message: "Another committee already has this name."})
	case "committee_members_no_overlap":
		return apperr.Conflict("ALREADY_A_MEMBER", "This person already serves on the committee during that time.")
	case "committee_one_holder":
		return apperr.Conflict("POSITION_TAKEN", "Someone else holds this position during that time. End their term first.")
	case "committee_members_tenant_id_society_id_resident_id_fkey":
		return apperr.Invalid(apperr.Detail{Field: "resident_id", Message: "Choose someone from this society's register."})
	default:
		return err
	}
}
