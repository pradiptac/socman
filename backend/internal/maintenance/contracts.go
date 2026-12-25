package maintenance

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// Contract is with a company that answers for equipment until a day: an annual maintenance contract or a
// warranty.
type Contract struct {
	ID        uuid.UUID   `json:"id"`
	Kind      string      `json:"kind"`
	Provider  string      `json:"provider"`
	Phone     *string     `json:"phone"`
	Reference *string     `json:"reference"`
	StartsOn  pgtype.Date `json:"starts_on"`
	EndsOn    pgtype.Date `json:"ends_on"`
	Note      *string     `json:"note"`
	Version   int32       `json:"version"`
	Assets    []AssetName `json:"assets"`
}

type AssetName struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

func contracts(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID, assetID *uuid.UUID) ([]Contract, error) {
	rows, err := q.ListContracts(ctx, dbgen.ListContractsParams{SocietyID: societyID, AssetID: assetID})
	if err != nil {
		return nil, err
	}
	out := []Contract{}
	for _, r := range rows {
		c := Contract{r.ID, r.Kind, r.Provider, r.Phone, r.Reference, r.StartsOn, r.EndsOn, r.Note, r.Version, nil}
		if err := json.Unmarshal(r.Assets, &c.Assets); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func (s *Service) Contracts(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []Contract, err error) {
	err = s.inSociety(ctx, p, societyID, authorization.ContractManage, func(q *dbgen.Queries, _ dbgen.PlatformSociety, _ authorization.Resource) error {
		out, err = contracts(ctx, q, societyID, nil)
		return err
	})
	return out, err
}

type NewContract struct {
	Kind      string      `json:"kind"`
	Provider  string      `json:"provider"`
	Phone     *string     `json:"phone"`
	Reference *string     `json:"reference"`
	StartsOn  pgtype.Date `json:"starts_on"`
	// EndsOn is the last day on which it counts.
	EndsOn   pgtype.Date `json:"ends_on"`
	Note     *string     `json:"note"`
	AssetIDs []uuid.UUID `json:"asset_ids"`
}

func (in *NewContract) check() error {
	in.Provider = strings.TrimSpace(in.Provider)
	in.Phone, in.Reference, in.Note = validate.Clean(in.Phone), validate.Clean(in.Reference), validate.Clean(in.Note)
	var v validate.Validator
	v.OneOf("kind", in.Kind, "maintenance", "warranty")
	v.Text("provider", in.Provider, 120)
	v.Optional("phone", in.Phone, 40)
	v.Optional("reference", in.Reference, 80)
	v.Optional("note", in.Note, 1000)
	v.Date("starts_on", in.StartsOn)
	v.Date("ends_on", in.EndsOn)
	v.Check(!in.EndsOn.Valid || !in.EndsOn.Time.Before(in.StartsOn.Time), "ends_on", "Choose an end after the start.")
	v.Check(len(in.AssetIDs) <= 200, "asset_ids", "Choose at most 200.")
	return v.Err()
}

// cover replaces the equipment that a contract is about.
func cover(ctx context.Context, q *dbgen.Queries, societyID, id uuid.UUID, assets []uuid.UUID) error {
	if err := q.ClearContractAssets(ctx, id); err != nil {
		return err
	}
	different := map[uuid.UUID]bool{}
	for _, a := range assets {
		different[a] = true
	}
	n, err := q.AddContractAssets(ctx, dbgen.AddContractAssetsParams{ContractID: id, SocietyID: societyID, AssetIds: assets})
	if err == nil && int(n) != len(different) {
		err = field("asset_ids", "Choose equipment of this society.")
	}
	return err
}

func (s *Service) AddContract(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewContract, key string) (id uuid.UUID, err error) {
	err = s.inSociety(ctx, p, societyID, authorization.ContractManage, func(q *dbgen.Queries, society dbgen.PlatformSociety, at authorization.Resource) error {
		if err := in.check(); err != nil {
			return err
		}
		id, err = once(ctx, q, p, "maintenance.contract.create", key, []any{societyID, in}, func() (uuid.UUID, error) {
			made, err := q.CreateContract(ctx, dbgen.CreateContractParams{
				TenantID: at.TenantID, SocietyID: societyID, Kind: in.Kind, Provider: in.Provider, Phone: in.Phone, Reference: in.Reference,
				StartsOn: in.StartsOn, EndsOn: in.EndsOn, Note: in.Note,
			})
			if err != nil {
				return made, err
			}
			if err := cover(ctx, q, societyID, made, in.AssetIDs); err != nil {
				return made, err
			}
			if err := scheduleEnding(ctx, q, society, made, in.EndsOn.Time); err != nil {
				return made, err
			}
			return made, record(ctx, q, p, "maintenance.contract.create", "service_contract", societyID, made, map[string]any{"target": in.Provider, "ends_on": in.EndsOn})
		})
		return err
	})
	return id, err
}

type ContractChange struct {
	NewContract
	Version int32 `json:"version"`
}

func (s *Service) UpdateContract(ctx context.Context, p *authorization.Principal, id uuid.UUID, in ContractChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		c, err := q.GetContract(ctx, id)
		if err := reach(err, p, authorization.ContractManage, "contract", id, c.TenantID, c.SocietyID); err != nil {
			return err
		}
		if err := in.check(); err != nil {
			return err
		}
		n, err := q.UpdateContract(ctx, dbgen.UpdateContractParams{
			Kind: in.Kind, Provider: in.Provider, Phone: in.Phone, Reference: in.Reference, StartsOn: in.StartsOn, EndsOn: in.EndsOn,
			Note: in.Note, ID: id, Version: in.Version,
		})
		if err := one(n, err); err != nil {
			return err
		}
		if err := cover(ctx, q, c.SocietyID, id, in.AssetIDs); err != nil {
			return err
		}
		if !in.EndsOn.Time.Equal(c.EndsOn.Time) {
			society, err := q.GetSociety(ctx, c.SocietyID)
			if err != nil {
				return err
			}
			if err := scheduleEnding(ctx, q, society, id, in.EndsOn.Time); err != nil {
				return err
			}
		}
		return record(ctx, q, p, "maintenance.contract.update", "service_contract", c.SocietyID, id, map[string]any{"target": in.Provider, "ends_on": in.EndsOn})
	})
}

// remindBefore is how many days before the end of a contract someone is told.
const remindBefore = 30

func scheduleEnding(ctx context.Context, q *dbgen.Queries, society dbgen.PlatformSociety, id uuid.UUID, end time.Time) error {
	now, loc, err := today(society)
	if err != nil || end.Before(now) {
		return err
	}
	return outbox.Add(ctx, q, outbox.Event{
		TenantID: &society.TenantID, Type: eventContractEnding, AggregateType: "service_contract", AggregateID: id,
		Payload: contractEnding{date(end)}, NotBefore: atMorning(end.AddDate(0, 0, -remindBefore), loc),
	})
}
