package maintenance

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

type AssetListItem struct {
	ID           uuid.UUID `json:"id"`
	Code         string    `json:"code"`
	Name         string    `json:"name"`
	CategoryID   uuid.UUID `json:"category_id"`
	CategoryName string    `json:"category_name"`
	Place        *string   `json:"place"`
	Status       string    `json:"status"`
}

func (s *Service) getAssets(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "societyId", "society")
	if err != nil {
		return err
	}
	c, err := httpx.ParseNameCursor(r)
	if err != nil {
		return err
	}
	page, err := s.Assets(r.Context(), authorization.FromContext(r.Context()), id, strings.TrimSpace(r.URL.Query().Get("search")), c)
	if err != nil {
		return err
	}
	return httpx.Page(w, r, page)
}

// Assets lists equipment: all of it, that of the reader's teams, or what they have work on.
func (s *Service) Assets(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, search string, c httpx.NameCursor) (page httpx.PageOf[AssetListItem], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if err := p.RequireSomewhere(authorization.AssetView); err != nil {
			return err
		}
		rows, err := q.ListAssets(ctx, dbgen.ListAssetsParams{
			SocietyID: societyID, Everything: p.Holds(authorization.AssetView, tenancy.At(society)), Departments: p.Departments(authorization.AssetView),
			AssigneeID: &p.UserID, Search: search, AfterName: c.AfterName, AfterID: c.AfterID, RowLimit: c.Fetch(),
		})
		page = httpx.NewNamePage(rows, c,
			func(r dbgen.ListAssetsRow) (string, uuid.UUID) { return strings.ToLower(r.Name), r.ID },
			func(r dbgen.ListAssetsRow) AssetListItem {
				return AssetListItem{r.ID, r.Code, r.Name, r.CategoryID, r.CategoryName, r.Place, r.Status}
			})
		return err
	})
	return page, err
}

type Asset struct {
	AssetListItem
	Manufacturer  *string         `json:"manufacturer"`
	Model         *string         `json:"model"`
	SerialNumber  *string         `json:"serial_number"`
	InstalledOn   pgtype.Date     `json:"installed_on"`
	RetiredAt     *time.Time      `json:"retired_at"`
	RetiredReason *string         `json:"retired_reason"`
	Version       int32           `json:"version"`
	Readings      []Reading       `json:"readings"`
	Documents     []AssetDocument `json:"documents"`
	Contracts     []Contract      `json:"contracts"`
	Plans         []Plan          `json:"plans"`
}

type Reading struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Value  float64   `json:"value"`
	ReadBy *string   `json:"read_by"`
	ReadAt time.Time `json:"read_at"`
}

type AssetDocument struct {
	ID        uuid.UUID `json:"id"`
	FileName  string    `json:"file_name"`
	CreatedAt time.Time `json:"created_at"`
}

// loadAsset reads equipment on which the principal may use a permission. Its team is the one for its kind
// of request, and whoever has unfinished work on it may see it too.
func loadAsset(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetAssetRow, error) {
	a, err := q.GetAsset(ctx, id)
	if err := found(err, p, "equipment", a.TenantID, a.SocietyID); err != nil {
		return a, err
	}
	at := authorization.Resource{ID: a.ID, TenantID: a.TenantID, SocietyID: a.SocietyID}
	if a.DepartmentID != nil {
		at.DepartmentID = *a.DepartmentID
	}
	if at.Assignees, err = q.ListAssetWorkers(ctx, &id); err != nil {
		return a, err
	}
	return a, hide(p, p.Require(permission, at), authorization.AssetView, at, "equipment")
}

func usableAsset(ctx context.Context, q *dbgen.Queries, societyID, id uuid.UUID) error {
	a, err := q.GetAsset(ctx, id)
	if database.IsNoRows(err) || err == nil && (a.SocietyID != societyID || a.Status != active) {
		return field("asset_id", "Choose equipment that is still in use.")
	}
	return err
}

func (s *Service) Asset(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Asset, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		a, err := loadAsset(ctx, q, p, id, authorization.AssetView)
		if err != nil {
			return err
		}
		out = Asset{
			AssetListItem: AssetListItem{a.ID, a.Code, a.Name, a.CategoryID, a.CategoryName, a.Place, a.Status},
			Manufacturer:  a.Manufacturer, Model: a.Model, SerialNumber: a.SerialNumber, InstalledOn: a.InstalledOn,
			RetiredAt: a.RetiredAt, RetiredReason: a.RetiredReason, Version: a.Version,
		}
		readings, err := q.ListAssetReadings(ctx, id)
		if err != nil {
			return err
		}
		out.Readings = httpx.Convert(readings, func(r dbgen.ListAssetReadingsRow) Reading {
			return Reading{r.ID, r.Name, r.Value, r.DisplayName, r.ReadAt}
		})
		files, err := q.ListAssetDocuments(ctx, id)
		if err != nil {
			return err
		}
		out.Documents = httpx.Convert(files, func(r dbgen.ListAssetDocumentsRow) AssetDocument { return AssetDocument(r) })
		if out.Contracts, err = contracts(ctx, q, a.SocietyID, &id); err != nil {
			return err
		}
		out.Plans, err = plans(ctx, q, dbgen.ListPlansParams{SocietyID: a.SocietyID, AssetID: &id, Everything: true})
		return err
	})
	return out, err
}

// AssetTickets is the history of the work on it, as far as the reader may see that work.
func (s *Service) AssetTickets(ctx context.Context, p *authorization.Principal, id uuid.UUID, c httpx.Cursor) (page httpx.PageOf[TicketListItem], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		a, err := loadAsset(ctx, q, p, id, authorization.AssetView)
		if err != nil {
			return err
		}
		rows, err := q.ListAssetTickets(ctx, dbgen.ListAssetTicketsParams{
			AssetID: &id, Everything: p.Holds(authorization.TicketView, authorization.Resource{TenantID: a.TenantID, SocietyID: a.SocietyID}),
			Departments: p.Departments(authorization.TicketView), AssigneeID: &p.UserID, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
		})
		page = httpx.NewPage(rows, c, func(t dbgen.MaintenanceTicketDetail) (time.Time, uuid.UUID) { return t.CreatedAt, t.ID }, listItem)
		return err
	})
	return page, err
}

type NewAsset struct {
	Code         string      `json:"code"`
	Name         string      `json:"name"`
	CategoryID   uuid.UUID   `json:"category_id"`
	Place        *string     `json:"place"`
	Manufacturer *string     `json:"manufacturer"`
	Model        *string     `json:"model"`
	SerialNumber *string     `json:"serial_number"`
	InstalledOn  pgtype.Date `json:"installed_on"`
}

func (in *NewAsset) check(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID) error {
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	var v validate.Validator
	v.Text("code", in.Code, 40)
	v.Text("name", in.Name, 120)
	for name, value := range map[string]**string{"place": &in.Place, "manufacturer": &in.Manufacturer, "model": &in.Model, "serial_number": &in.SerialNumber} {
		*value = validate.Clean(*value)
		v.Optional(name, *value, 120)
	}
	if in.InstalledOn.Valid {
		v.Date("installed_on", in.InstalledOn)
	}
	if err := v.Err(); err != nil {
		return err
	}
	return usableCategory(ctx, q, societyID, in.CategoryID)
}

func usableCategory(ctx context.Context, q *dbgen.Queries, societyID, id uuid.UUID) error {
	c, err := q.GetTicketCategory(ctx, id)
	if database.IsNoRows(err) || err == nil && (c.SocietyID != societyID || c.Status != active) {
		return field("category_id", "Choose which kind of request it belongs to.")
	}
	return err
}

func assetCode(err error) error {
	if database.Violated(err) == "assets_one_per_code" {
		return field("code", "Other equipment already has this number.")
	}
	return err
}

func (s *Service) AddAsset(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewAsset) (id uuid.UUID, err error) {
	err = s.inSociety(ctx, p, societyID, authorization.AssetManage, func(q *dbgen.Queries, _ dbgen.PlatformSociety, at authorization.Resource) error {
		if err := in.check(ctx, q, societyID); err != nil {
			return err
		}
		id, err = q.CreateAsset(ctx, dbgen.CreateAssetParams{
			TenantID: at.TenantID, SocietyID: societyID, Code: in.Code, Name: in.Name, CategoryID: in.CategoryID, Place: in.Place,
			Manufacturer: in.Manufacturer, Model: in.Model, SerialNumber: in.SerialNumber, InstalledOn: in.InstalledOn,
		})
		if err != nil {
			return assetCode(err)
		}
		return record(ctx, q, p, "maintenance.asset.create", "asset", societyID, id, map[string]any{"target": in.Name, "code": in.Code})
	})
	return id, err
}

type AssetChange struct {
	NewAsset
	Version int32 `json:"version"`
}

func errRetired() error {
	return apperr.Conflict("RETIRED", "This equipment is no longer in use, so its record cannot be changed.")
}

func (s *Service) UpdateAsset(ctx context.Context, p *authorization.Principal, id uuid.UUID, in AssetChange) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		a, err := loadAsset(ctx, q, p, id, authorization.AssetManage)
		if err != nil {
			return err
		}
		if a.Status != active {
			return errRetired()
		}
		if err := in.check(ctx, q, a.SocietyID); err != nil {
			return err
		}
		n, err := q.UpdateAsset(ctx, dbgen.UpdateAssetParams{
			Code: in.Code, Name: in.Name, CategoryID: in.CategoryID, Place: in.Place, Manufacturer: in.Manufacturer,
			Model: in.Model, SerialNumber: in.SerialNumber, InstalledOn: in.InstalledOn, ID: id, Version: in.Version,
		})
		if err := one(n, assetCode(err)); err != nil {
			return err
		}
		return record(ctx, q, p, "maintenance.asset.update", "asset", a.SocietyID, id, map[string]any{"target": in.Name, "code": in.Code})
	})
}

type Retirement struct {
	Reason string `json:"reason"`
}

// RetireAsset takes equipment out of use. Its record and everything done on it stay, and regular work on
// it stops.
func (s *Service) RetireAsset(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Retirement) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		a, err := loadAsset(ctx, q, p, id, authorization.AssetManage)
		if err != nil {
			return err
		}
		in.Reason = strings.TrimSpace(in.Reason)
		var v validate.Validator
		v.Text("reason", in.Reason, 1000)
		if err := v.Err(); err != nil {
			return err
		}
		if n, err := q.RetireAsset(ctx, dbgen.RetireAssetParams{Reason: &in.Reason, ID: id}); err != nil {
			return err
		} else if n == 0 {
			return errRetired()
		}
		paused, err := q.PausePlansOfAsset(ctx, &id)
		if err != nil {
			return err
		}
		return record(ctx, q, p, "maintenance.asset.retire", "asset", a.SocietyID, id, map[string]any{"target": a.Name, "paused_plans": paused})
	})
}

type NewReading struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
}

func (s *Service) AddReading(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewReading, key string) (reading uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		a, err := loadAsset(ctx, q, p, id, authorization.ReadingRecord)
		if err != nil {
			return err
		}
		if a.Status != active {
			return errRetired()
		}
		in.Name = strings.TrimSpace(in.Name)
		var v validate.Validator
		v.Text("name", in.Name, 60)
		v.Check(in.Value > -1e10 && in.Value < 1e10, "value", "Enter a smaller number.")
		if err := v.Err(); err != nil {
			return err
		}
		reading, err = once(ctx, q, p, "maintenance.asset.read", key, []any{id, in}, func() (uuid.UUID, error) {
			made, err := q.AddAssetReading(ctx, dbgen.AddAssetReadingParams{TenantID: a.TenantID, SocietyID: a.SocietyID, AssetID: id, Name: in.Name, Value: in.Value, ReadBy: p.UserID})
			if err != nil {
				return made, err
			}
			return made, record(ctx, q, p, "maintenance.asset.read", "asset", a.SocietyID, id, map[string]any{"target": a.Name, "name": in.Name, "value": in.Value})
		})
		return err
	})
	return reading, err
}

// AddDocument keeps a manual, an invoice or a certificate with the equipment.
func (s *Service) AddDocument(ctx context.Context, p *authorization.Principal, id uuid.UUID, up document.Upload) error {
	var a dbgen.GetAssetRow
	reach := func(q *dbgen.Queries) (err error) {
		a, err = loadAsset(ctx, q, p, id, authorization.AssetManage)
		return err
	}
	if err := s.db.TenantTx(ctx, p.TenantID, reach); err != nil {
		return err
	}
	// The upload may take a while, so no transaction is open during it.
	row, err := up.Save(ctx, s.files, p, a.SocietyID)
	if err != nil {
		return err
	}
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if err := reach(q); err != nil {
			return err
		}
		if _, err := q.CreateFile(ctx, row); err != nil {
			return err
		}
		if _, err := q.AddAssetDocument(ctx, dbgen.AddAssetDocumentParams{TenantID: a.TenantID, SocietyID: a.SocietyID, AssetID: id, FileID: row.ID}); err != nil {
			return err
		}
		return record(ctx, q, p, "maintenance.asset.add_document", "asset", a.SocietyID, id, map[string]any{"target": a.Name, "file_id": row.ID})
	})
}

func (s *Service) OpenDocument(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out document.Download, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		d, err := q.GetAssetDocument(ctx, id)
		if err := found(err, p, "document", d.TenantID, d.SocietyID); err != nil {
			return err
		}
		if _, err := loadAsset(ctx, q, p, d.AssetID, authorization.AssetView); err != nil {
			return err
		}
		f, err := q.GetFile(ctx, d.FileID)
		if err != nil {
			return err
		}
		out, err = document.Open(ctx, s.files, f)
		return err
	})
	return out, err
}
