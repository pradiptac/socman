package community

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

const (
	mostPets = 20
	// petRows is how many pets one list holds.
	petRows = 1000
)

type Pet struct {
	ID       uuid.UUID `json:"id"`
	UnitID   uuid.UUID `json:"unit_id"`
	UnitCode string    `json:"unit_code"`
	Name     string    `json:"name"`
	Kind     string    `json:"kind"`
	HasPhoto bool      `json:"has_photo"`
	// Shared means that neighbours see it.
	Shared bool `json:"shared"`
	// Mine is true for a pet of the reader's own home.
	Mine bool `json:"mine"`
	// The dates are only for the home and the office.
	VaccinatedOn   pgtype.Date `json:"vaccinated_on"`
	VaccinationDue pgtype.Date `json:"vaccination_due"`
	Version        int32       `json:"version"`
}

type Pets struct {
	Items []Pet `json:"items"`
}

// Pets lists those of the reader's homes and those that neighbours share. The office sees all of them.
func (s *Service) Pets(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out Pets, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		all := p.Holds(authorization.PetView, tenancy.At(society))
		if err := p.Require(authorization.PetView, at(society.TenantID, societyID, p.UserID)); err != nil && !all {
			return err
		}
		rows, err := q.ListPets(ctx, dbgen.ListPetsParams{UserID: p.UserID, SocietyID: societyID, Everything: all, RowLimit: petRows})
		out.Items = httpx.Convert(rows, func(r dbgen.ListPetsRow) Pet {
			x := Pet{r.ID, r.UnitID, r.UnitCode, r.Name, r.Kind, r.PhotoID != nil, r.Shared, r.Mine, r.VaccinatedOn, r.VaccinationDue, r.Version}
			if !r.Mine && !all {
				x.VaccinatedOn, x.VaccinationDue = pgtype.Date{}, pgtype.Date{}
			}
			return x
		})
		return err
	})
	return out, err
}

type PetDetails struct {
	Name           string      `json:"name"`
	Kind           string      `json:"kind"`
	VaccinatedOn   pgtype.Date `json:"vaccinated_on"`
	VaccinationDue pgtype.Date `json:"vaccination_due"`
	Shared         bool        `json:"shared"`
}

func (in *PetDetails) check(today pgtype.Date) error {
	in.Name = strings.TrimSpace(in.Name)
	var v validate.Validator
	v.Text("name", in.Name, 60)
	v.OneOf("kind", in.Kind, "dog", "cat", "bird", "fish", "other")
	if in.VaccinatedOn.Valid {
		v.Date("vaccinated_on", in.VaccinatedOn)
		v.Check(!in.VaccinatedOn.Time.After(today.Time), "vaccinated_on", "Choose today or an earlier day.")
	}
	if in.VaccinationDue.Valid {
		v.Date("vaccination_due", in.VaccinationDue)
		v.Check(!in.VaccinatedOn.Valid || in.VaccinationDue.Time.After(in.VaccinatedOn.Time), "vaccination_due", "Choose a day after the last vaccination.")
	}
	return v.Err()
}

// home is who lives in a unit today, or owns it while it stands empty.
func home(ctx context.Context, q *dbgen.Queries, unitID uuid.UUID) (logins []uuid.UUID, since pgtype.Date, err error) {
	rows, err := q.ListHosts(ctx, []uuid.UUID{unitID})
	for _, r := range rows {
		since = r.Since
		if r.UserID != nil {
			logins = append(logins, *r.UserID)
		}
	}
	return logins, since, err
}

func (s *Service) AddPet(ctx context.Context, p *authorization.Principal, unitID uuid.UUID, in PetDetails, key string) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		u, err := q.GetUnit(ctx, unitID)
		if database.IsNoRows(err) || err == nil && elsewhere(p, u.SocietyID) {
			return apperr.NotFound("unit")
		}
		if err != nil {
			return err
		}
		logins, since, err := home(ctx, q, unitID)
		if err != nil {
			return err
		}
		r := at(u.TenantID, u.SocietyID, logins...)
		r.ID, r.UnitID, r.BuildingID = u.ID, u.ID, u.BuildingID
		if err := p.Require(authorization.PetManage, r); err != nil {
			return hide(p, err, authorization.UnitView, r, "unit")
		}
		society, err := q.GetSociety(ctx, u.SocietyID)
		if err != nil {
			return err
		}
		day, loc, err := today(society)
		if err != nil {
			return err
		}
		if err := in.check(day); err != nil {
			return err
		}
		id, err = idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: "community.pet.add", TenantID: &p.TenantID, ActorID: p.UserID, Input: []any{unitID, in}}, func() (id uuid.UUID, err error) {
			if err := q.OneAtATime(ctx, unitID); err != nil {
				return id, err
			}
			if n, err := q.CountPets(ctx, unitID); err != nil {
				return id, err
			} else if n >= mostPets {
				return id, apperr.Conflict("TOO_MANY", "There are already 20 pets in this home.")
			}
			if id, err = q.AddPet(ctx, dbgen.AddPetParams{
				TenantID: u.TenantID, SocietyID: u.SocietyID, UnitID: unitID, HouseholdSince: since, Name: in.Name, Kind: in.Kind,
				VaccinatedOn: in.VaccinatedOn, VaccinationDue: in.VaccinationDue, Shared: in.Shared, CreatedBy: p.UserID,
			}); err != nil {
				return id, err
			}
			if err := watchPet(ctx, q, u.TenantID, id, in.VaccinationDue, day, loc); err != nil {
				return id, err
			}
			return id, record(ctx, q, &p.UserID, u.TenantID, u.SocietyID, "pet.add", "pet", id, in.Name, map[string]any{"unit_id": unitID, "shared": in.Shared})
		})
		return err
	})
	return id, err
}

// loadPet hides a pet from everyone but its home, the office and, if it is shared, the neighbours.
func loadPet(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetPetRow, error) {
	missing := apperr.NotFound("pet")
	x, err := q.GetPet(ctx, id)
	if database.IsNoRows(err) || err == nil && elsewhere(p, x.SocietyID) {
		return x, missing
	}
	if err != nil {
		return x, err
	}
	logins, _, err := home(ctx, q, x.UnitID)
	if err != nil {
		return x, err
	}
	r := at(x.TenantID, x.SocietyID, logins...)
	if permission == authorization.PetView && x.Shared {
		r.Owners = []uuid.UUID{p.UserID}
	}
	if err := p.Require(permission, r); err != nil {
		if permission == authorization.PetView || !x.Shared {
			return x, hide(p, err, authorization.PetView, r, "pet")
		}
		return x, err
	}
	return x, nil
}

type PetChange struct {
	PetDetails
	Version int32 `json:"version"`
}

func (s *Service) UpdatePet(ctx context.Context, p *authorization.Principal, id uuid.UUID, in PetChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		x, err := loadPet(ctx, q, p, id, authorization.PetManage)
		if err != nil {
			return err
		}
		society, err := q.GetSociety(ctx, x.SocietyID)
		if err != nil {
			return err
		}
		day, loc, err := today(society)
		if err != nil {
			return err
		}
		if err := in.check(day); err != nil {
			return err
		}
		n, err := q.UpdatePet(ctx, dbgen.UpdatePetParams{
			Name: in.Name, Kind: in.Kind, VaccinatedOn: in.VaccinatedOn, VaccinationDue: in.VaccinationDue, Shared: in.Shared, ID: id, Version: in.Version,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return apperr.StaleVersion()
		}
		if in.VaccinationDue != x.VaccinationDue {
			if err := watchPet(ctx, q, x.TenantID, id, in.VaccinationDue, day, loc); err != nil {
				return err
			}
		}
		return record(ctx, q, &p.UserID, x.TenantID, x.SocietyID, "pet.update", "pet", id, in.Name, map[string]any{"shared": in.Shared})
	})
}

func (s *Service) RemovePet(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		x, err := loadPet(ctx, q, p, id, authorization.PetManage)
		if err != nil {
			return err
		}
		if n, err := q.RemovePet(ctx, id); err != nil || n == 0 {
			return err
		}
		return record(ctx, q, &p.UserID, x.TenantID, x.SocietyID, "pet.remove", "pet", id, x.Name, nil)
	})
}

func (s *Service) addPetPhoto(rec endpoint.Record) httpx.HandlerFunc {
	return s.shelf.AttachPhoto(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (uuid.UUID, error) {
		x, err := loadPet(ctx, q, p, id, authorization.PetManage)
		return x.SocietyID, err
	}, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id, fileID uuid.UUID) error {
		x, err := loadPet(ctx, q, p, id, authorization.PetManage)
		if err != nil {
			return err
		}
		if err := q.SetPetPhoto(ctx, dbgen.SetPetPhotoParams{PhotoID: &fileID, ID: id}); err != nil {
			return err
		}
		return record(ctx, q, &p.UserID, x.TenantID, x.SocietyID, "pet.photo", "pet", id, x.Name, map[string]any{"file_id": fileID})
	})
}

func (s *Service) getPetPhoto(rec endpoint.Record) httpx.HandlerFunc {
	return s.shelf.Fetch(rec, func(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (*uuid.UUID, error) {
		x, err := loadPet(ctx, q, p, id, authorization.PetView)
		return x.PhotoID, err
	})
}

// watchPet queues the reminder of a vaccination. Whoever enters one that is nearly due knows about it.
func watchPet(ctx context.Context, q *dbgen.Queries, tenantID, id uuid.UUID, due, today pgtype.Date, loc *time.Location) error {
	if !due.Valid || !plus(due, -remindPet).Time.After(today.Time) {
		return nil
	}
	return queue(ctx, q, tenantID, eventVaccination, "pet", id, vaccination{due.Time.Format(time.DateOnly)}, midnight(plus(due, -remindPet), loc))
}
