package property

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// An agreement tells how long a home is let. It changes nothing by itself: the household stays until someone says that
// it moves out. See ADR-0067.

const (
	rented     = "rented"
	commercial = "commercial"

	eventAgreementEnds = "property.agreement_ends"
	remindAgreementAt  = 9 // o'clock
)

// remindAgreement is how many days before the end people hear of it.
var remindAgreement = []int{60, 15}

type Agreement struct {
	ID       uuid.UUID   `json:"id"`
	StartsOn pgtype.Date `json:"starts_on"`
	EndsOn   pgtype.Date `json:"ends_on"`
	FileName *string     `json:"file_name"`
	// The rest is for the office. An owner who lives elsewhere does not read in the register who lives in the home.
	TenantName    *string    `json:"tenant_name"`
	Note          *string    `json:"note"`
	CreatedBy     *string    `json:"created_by"`
	RemovedAt     *time.Time `json:"removed_at"`
	RemovedReason *string    `json:"removed_reason"`
}

// Agreements are those of a unit. An owner and the main contact of a household get their own.
func (s *Service) Agreements(ctx context.Context, p *authorization.Principal, unitID uuid.UUID) (out []Agreement, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		_, at, err := loadUnit(ctx, q, p, unitID, authorization.AgreementView)
		if err != nil {
			return err
		}
		var reader *uuid.UUID
		if at.Owners = nil; !p.Holds(authorization.AgreementView, at) {
			reader = &p.UserID
		}
		rows, err := q.ListAgreements(ctx, dbgen.ListAgreementsParams{UnitID: unitID, Reader: reader})
		out = httpx.Convert(rows, func(r dbgen.ListAgreementsRow) Agreement {
			a := Agreement{ID: r.ID, StartsOn: r.StartsOn, EndsOn: r.EndsOn, FileName: r.FileName}
			if reader == nil {
				a.TenantName = &r.TenantName
				a.Note, a.CreatedBy, a.RemovedAt, a.RemovedReason = r.Note, &r.CreatedByName, r.RemovedAt, r.RemovedReason
			}
			return a
		})
		return err
	})
	return out, err
}

// RentedHome is a home that is let today. Without an agreement, its dates are null.
type RentedHome struct {
	UnitID      uuid.UUID   `json:"unit_id"`
	UnitCode    string      `json:"unit_code"`
	TenantName  string      `json:"tenant_name"`
	AgreementID *uuid.UUID  `json:"agreement_id"`
	StartsOn    pgtype.Date `json:"starts_on"`
	EndsOn      pgtype.Date `json:"ends_on"`
	HasFile     bool        `json:"has_file"`
}

func (s *Service) RentedHomes(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []RentedHome, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.AgreementView, tenancy.At(society)); err != nil {
			return err
		}
		today, err := q.SocietyToday(ctx, societyID)
		if err != nil {
			return err
		}
		rows, err := q.ListRentedHomes(ctx, dbgen.ListRentedHomesParams{SocietyID: societyID, Today: today})
		out = httpx.Convert(rows, func(r dbgen.ListRentedHomesRow) RentedHome {
			home := RentedHome{r.UnitID, r.UnitCode, r.TenantName, nil, r.StartsOn, r.EndsOn, r.HasFile}
			if r.AgreementID != uuid.Nil {
				home.AgreementID = &r.AgreementID
			}
			return home
		})
		return err
	})
	return out, err
}

type NewAgreement struct {
	StartsOn pgtype.Date `json:"starts_on"`
	EndsOn   pgtype.Date `json:"ends_on"`
	Note     *string     `json:"note"`
}

func (in *NewAgreement) check() error {
	in.Note = validate.Clean(in.Note)
	var v validate.Validator
	v.Date("starts_on", in.StartsOn)
	v.Date("ends_on", in.EndsOn)
	v.Check(!in.StartsOn.Valid || !in.EndsOn.Valid || in.EndsOn.Time.After(in.StartsOn.Time), "ends_on", "Choose a day after the start.")
	v.Check(!in.EndsOn.Valid || !in.EndsOn.Time.After(in.StartsOn.Time.AddDate(99, 0, 0)), "ends_on", "Check the year.")
	v.Optional("note", in.Note, 500)
	return v.Err()
}

// AddAgreement enters one for the household that rents the home now, or moves in next.
func (s *Service) AddAgreement(ctx context.Context, p *authorization.Principal, unitID uuid.UUID, in NewAgreement) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		u, _, err := loadUnit(ctx, q, p, unitID, authorization.AgreementManage)
		if err != nil {
			return err
		}
		if err := in.check(); err != nil {
			return err
		}
		if _, err := q.LockUnit(ctx, unitID); err != nil {
			return err
		}
		oc, err := tenants(ctx, q, u, in)
		if err != nil {
			return err
		}
		if id, err = q.AddAgreement(ctx, dbgen.AddAgreementParams{
			TenantID: u.TenantID, SocietyID: u.SocietyID, UnitID: u.ID, OccupancyID: oc, StartsOn: in.StartsOn, EndsOn: in.EndsOn, Note: in.Note, CreatedBy: p.UserID,
		}); database.Violated(err) == "rental_agreements_once" {
			return apperr.Conflict("ALREADY_ENTERED", "An agreement with these days is already entered for this household.")
		} else if err != nil {
			return err
		}
		if err := remindOfEnd(ctx, q, u, id, in.EndsOn); err != nil {
			return err
		}
		return recordAt(ctx, q, p, "property.agreement.create", "rental_agreement", id, u.SocietyID, u.Code, map[string]any{"from": day(in.StartsOn), "until": day(in.EndsOn)})
	})
	return id, err
}

// tenants finds the household that a new agreement is about: of those that rent the home now or later, the one that is
// there for most of its time.
func tenants(ctx context.Context, q *dbgen.Queries, u dbgen.GetUnitRow, in NewAgreement) (uuid.UUID, error) {
	today, err := q.SocietyToday(ctx, u.SocietyID)
	if err != nil {
		return uuid.Nil, err
	}
	all, err := q.ListOccupancies(ctx, u.ID)
	if err != nil {
		return uuid.Nil, err
	}
	isLet, found, longest := false, uuid.Nil, time.Duration(0)
	for _, oc := range all {
		let := oc.OccupancyType == rented || oc.OccupancyType == commercial
		over := oc.ValidUntil.Valid && !oc.ValidUntil.Time.After(today.Time)
		if !let || over {
			continue
		}
		isLet = true
		from, until := oc.ValidFrom.Time, in.EndsOn.Time
		if from.Before(in.StartsOn.Time) {
			from = in.StartsOn.Time
		}
		if oc.ValidUntil.Valid && oc.ValidUntil.Time.Before(until) {
			until = oc.ValidUntil.Time
		}
		if both := until.Sub(from); both > longest {
			found, longest = oc.ID, both
		}
	}
	if !isLet {
		return uuid.Nil, apperr.Conflict("NOT_LET", "Nobody rents this home. Record first who moves in.")
	}
	if found == uuid.Nil {
		return uuid.Nil, apperr.Invalid(apperr.Detail{Field: "starts_on", Message: "The household that rents this home is not there in this time. Check the days, or record first who moves in."})
	}
	return found, nil
}

func remindOfEnd(ctx context.Context, q *dbgen.Queries, u dbgen.GetUnitRow, id uuid.UUID, endsOn pgtype.Date) error {
	society, err := q.GetSociety(ctx, u.SocietyID)
	if err != nil {
		return err
	}
	loc, err := time.LoadLocation(society.Timezone)
	if err != nil {
		return err
	}
	y, m, d := endsOn.Time.Date()
	for _, before := range remindAgreement {
		at := time.Date(y, m, d-before, remindAgreementAt, 0, 0, 0, loc)
		if at.Before(time.Now()) {
			continue
		}
		if err := outbox.Add(ctx, q, outbox.Event{
			TenantID: &u.TenantID, Type: eventAgreementEnds, AggregateType: "rental_agreement", AggregateID: id, Payload: json.RawMessage("{}"), NotBefore: at,
		}); err != nil {
			return err
		}
	}
	return nil
}

// Handlers returns the background jobs of this package.
func Handlers() map[string]outbox.Handler {
	return map[string]outbox.Handler{eventAgreementEnds: {Run: agreementEnds}}
}

// agreementEnds tells the office, the owner and the tenant, unless the household leaves anyway or has a new agreement.
func agreementEnds(ctx context.Context, q *dbgen.Queries, e dbgen.IntegrationsOutboxEvent) error {
	still, err := q.AgreementStillEnds(ctx, e.AggregateID)
	if err != nil || !still {
		return err
	}
	a, err := q.GetAgreement(ctx, e.AggregateID)
	if err != nil {
		return err
	}
	tell := func(to notification.Announcement) error {
		to.SocietyID, to.Topic, to.SubjectType, to.SubjectID = a.SocietyID, notification.Requests, "rental_agreement", a.ID
		to.Title = "The rental agreement of " + a.UnitCode + " ends on " + a.EndsOn.Time.Format("2 January 2006")
		return notification.Announce(ctx, q, a.TenantID, to)
	}
	path := "/units/" + a.UnitID.String()
	if err := tell(notification.Announcement{Permission: authorization.AgreementManage, Path: path}); err != nil {
		return err
	}
	for _, reader := range a.Readers {
		if err := tell(notification.Announcement{UserID: &reader, Path: path}); err != nil {
			return err
		}
	}
	return nil
}

// loadAgreement reads an agreement that the reader may see. One that was removed is there for the office only.
func loadAgreement(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetAgreementRow, error) {
	a, err := q.GetAgreement(ctx, id)
	if database.IsNoRows(err) || err == nil && p.SocietyID != uuid.Nil && p.SocietyID != a.SocietyID {
		return a, apperr.NotFound("agreement")
	}
	if err != nil {
		return a, err
	}
	at := authorization.Resource{ID: a.ID, TenantID: a.TenantID, SocietyID: a.SocietyID, BuildingID: a.BuildingID, UnitID: a.UnitID, Owners: a.Readers}
	if !p.Holds(authorization.AgreementView, at) {
		return a, apperr.NotFound("agreement")
	}
	return a, p.Require(permission, at)
}

var errAgreementDone = apperr.Conflict("INVALID_TRANSITION", "This agreement has its file already, or was removed. Enter a new one.")

func (s *Service) putAgreementFile(rec endpoint.Record) httpx.HandlerFunc {
	check := func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (dbgen.GetAgreementRow, error) {
		a, err := loadAgreement(ctx, q, p, id, authorization.AgreementManage)
		if err == nil && (a.FileID != nil || a.RemovedAt != nil) {
			err = errAgreementDone
		}
		return a, err
	}
	return s.shelf.Attach(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (uuid.UUID, error) {
		a, err := check(ctx, q, p, id)
		return a.SocietyID, err
	}, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id, fileID uuid.UUID) error {
		a, err := check(ctx, q, p, id)
		if err != nil {
			return err
		}
		if n, err := q.SetAgreementFile(ctx, dbgen.SetAgreementFileParams{FileID: &fileID, ID: id}); err != nil {
			return err
		} else if n == 0 {
			return errAgreementDone
		}
		return recordAt(ctx, q, p, "property.agreement.add_file", "rental_agreement", id, a.SocietyID, a.UnitCode, map[string]any{"file_id": fileID})
	})
}

// getAgreementFile also records who read it, because it is about the private affairs of two people.
func (s *Service) getAgreementFile(rec endpoint.Record) httpx.HandlerFunc {
	return s.shelf.Fetch(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (*uuid.UUID, error) {
		a, err := loadAgreement(ctx, q, p, id, authorization.AgreementView)
		if err != nil || a.FileID == nil {
			return nil, err
		}
		return a.FileID, recordAt(ctx, q, p, "property.agreement.read", "rental_agreement", id, a.SocietyID, a.UnitCode, nil)
	})
}

// RemoveAgreement is for one that was entered by mistake. The office can still see that it was there, and why not any more.
func (s *Service) RemoveAgreement(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Reason) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		a, err := loadAgreement(ctx, q, p, id, authorization.AgreementManage)
		if err != nil {
			return err
		}
		in.Reason = strings.TrimSpace(in.Reason)
		var v validate.Validator
		v.Text("reason", in.Reason, 500)
		if err := v.Err(); err != nil {
			return err
		}
		if n, err := q.RemoveAgreement(ctx, dbgen.RemoveAgreementParams{RemovedBy: &p.UserID, RemovedReason: &in.Reason, ID: id}); err != nil {
			return err
		} else if n == 0 {
			return apperr.Conflict("INVALID_TRANSITION", "This agreement was already removed.")
		}
		return recordAt(ctx, q, p, "property.agreement.remove", "rental_agreement", id, a.SocietyID, a.UnitCode, map[string]any{"reason": in.Reason})
	})
}
