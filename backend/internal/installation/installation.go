// Package installation says what runs here, and keeps the list of customers with an installation of their own.
// All of them run the same images and migrations; only settings differ. See ADR-0004 and ADR-0032.
package installation

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/schema"
)

// Kinds of installation.
const (
	Shared    = "shared"
	Dedicated = "dedicated"
)

// Release is the version of the software. The build sets it: see infrastructure/docker/backend.Dockerfile.
var Release = "development"

// Manifest says which software an installation runs and which parts it has.
type Manifest struct {
	Release       string   `json:"release"`
	SchemaVersion int      `json:"schema_version"`
	Kind          string   `json:"kind"`
	Modules       []string `json:"modules"`
}

// Describe reads the manifest of this installation.
func Describe(ctx context.Context, q *dbgen.Queries) (Manifest, error) {
	out := Manifest{Release: Release}
	here, err := q.GetInstallation(ctx)
	if err != nil {
		return out, err
	}
	out.Kind, out.Modules = here.Kind, here.Modules
	if here.Kind == Shared {
		modules, err := q.ListModules(ctx)
		if err != nil {
			return out, err
		}
		out.Modules = httpx.Convert(modules, func(m dbgen.PlatformModule) string { return m.Code })
	}
	out.SchemaVersion, err = schema.Latest()
	return out, err
}

// Dedicate makes this the installation of one customer, with the parts in their agreement. Their accounts have
// no plan and no invoices here. It can be repeated to change the parts.
func Dedicate(ctx context.Context, q *dbgen.Queries, modules []string) error {
	known, err := q.ListModules(ctx)
	if err != nil {
		return err
	}
	with := []string{}
	for _, m := range known {
		if m.Always || slices.Contains(modules, m.Code) {
			with = append(with, m.Code)
		}
	}
	if err := check(known, modules); err != "" {
		return apperr.BadRequest(err)
	}
	here, err := q.GetInstallation(ctx)
	if err != nil {
		return err
	}
	tenants, err := q.ListAllTenants(ctx)
	if err != nil {
		return err
	}
	if here.Kind == Shared && len(tenants) > 0 {
		return apperr.BadRequest("There are accounts here already. Only a new installation can become that of one customer.")
	}
	if err := q.SetInstallation(ctx, dbgen.SetInstallationParams{Kind: Dedicated, Modules: with}); err != nil {
		return err
	}
	for _, id := range tenants {
		if err := q.GiveParts(ctx, dbgen.GivePartsParams{TenantID: id, Modules: with}); err != nil {
			return err
		}
		if err := q.CloseParts(ctx, dbgen.ClosePartsParams{TenantID: id, Modules: with}); err != nil {
			return err
		}
		if err := q.DropParts(ctx, dbgen.DropPartsParams{TenantID: id, Modules: with}); err != nil {
			return err
		}
		if err := q.ReleaseEvents(ctx, &id); err != nil {
			return err
		}
	}
	return audit.Record(ctx, q, audit.Event{
		Action: "platform.installation.dedicate", ResourceType: "installation", Outcome: audit.Success, Metadata: map[string]any{"modules": with},
	})
}

// check says what is wrong with a choice of parts, or nothing.
func check(known []dbgen.PlatformModule, chosen []string) string {
	names := map[string]string{}
	for _, m := range known {
		names[m.Code] = m.Name
	}
	for _, code := range chosen {
		if names[code] == "" {
			return "There is no part called " + code + "."
		}
	}
	for _, m := range known {
		for _, need := range m.Needs {
			if slices.Contains(chosen, m.Code) && !slices.Contains(chosen, need) {
				return m.Name + " does not work without " + names[need] + "."
			}
		}
	}
	return ""
}

type Service struct{ db *database.DB }

func NewService(db *database.DB) *Service { return &Service{db} }

var profile = endpoint.Record{Param: "installationId", What: "installation"}

func (s *Service) Routes() []httpx.Route {
	route := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.Permitted, Permission: permission, Handler: h}
	}
	view, manage := authorization.InstallationView, authorization.InstallationManage
	return []httpx.Route{
		route("GET", "/platform/manifest", view, endpoint.Mine(s.Manifest)),
		route("GET", "/platform/societies-in-use", authorization.UsageView, s.getUsage),
		route("GET", "/platform/societies-in-use/{societyId}", authorization.UsageView, endpoint.Get(usedSociety, s.SocietyUsage)),
		route("GET", "/platform/installations", view, endpoint.Mine(s.List)),
		route("POST", "/platform/installations", manage, endpoint.MineCreate(s.Add)),
		route("PATCH", "/platform/installations/{installationId}", manage, endpoint.Act(profile, s.Update)),
		route("POST", "/platform/installations/{installationId}/releases", manage, endpoint.Act(profile, s.AddRelease)),
	}
}

func (s *Service) Manifest(ctx context.Context, p *authorization.Principal) (out Manifest, err error) {
	if err := p.Require(authorization.InstallationView, authorization.Resource{}); err != nil {
		return out, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) (err error) {
		out, err = Describe(ctx, q)
		return err
	})
	return out, err
}

// Installed is a release that was put on an installation.
type Installed struct {
	Release       string      `json:"release"`
	SchemaVersion int32       `json:"schema_version"`
	InstalledOn   pgtype.Date `json:"installed_on"`
	Note          *string     `json:"note"`
	ByName        string      `json:"by_name"`
}

// Profile is an installation that one customer has to themselves.
type Profile struct {
	ID              uuid.UUID   `json:"id"`
	TenantID        uuid.UUID   `json:"tenant_id"`
	TenantName      string      `json:"tenant_name"`
	Name            string      `json:"name"`
	WebAddress      string      `json:"web_address"`
	Region          string      `json:"region"`
	Status          string      `json:"status"`
	Modules         []string    `json:"modules"`
	Upgrades        string      `json:"upgrades"`
	KeepBackupsDays int16       `json:"keep_backups_days"`
	Note            *string     `json:"note"`
	Version         int32       `json:"version"`
	Releases        []Installed `json:"releases"`
}

func (s *Service) List(ctx context.Context, p *authorization.Principal) (out []Profile, err error) {
	if err := p.Require(authorization.InstallationView, authorization.Resource{}); err != nil {
		return nil, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		rows, err := q.ListDeploymentProfiles(ctx)
		if err != nil {
			return err
		}
		releases, err := q.ListDeploymentReleases(ctx)
		out = httpx.Convert(rows, func(r dbgen.ListDeploymentProfilesRow) Profile {
			d := r.PlatformDeploymentProfile
			x := Profile{
				d.ID, d.TenantID, r.TenantName, d.Name, d.WebAddress, d.Region, d.Status, d.Modules, d.Upgrades, d.KeepBackupsDays, d.Note, d.Version, []Installed{},
			}
			for _, v := range releases {
				if v.ProfileID == d.ID {
					x.Releases = append(x.Releases, Installed{v.Release, v.SchemaVersion, v.InstalledOn, v.Note, v.CreatedByName})
				}
			}
			return x
		})
		return err
	})
	return out, err
}

type Details struct {
	Name            string   `json:"name"`
	WebAddress      string   `json:"web_address"`
	Region          string   `json:"region"`
	Modules         []string `json:"modules"`
	Upgrades        string   `json:"upgrades"`
	KeepBackupsDays int16    `json:"keep_backups_days"`
	Note            *string  `json:"note"`
}

var addressPattern = regexp.MustCompile(`^https://[^\s/]+$`)

func (in *Details) check(ctx context.Context, q *dbgen.Queries, v *validate.Validator) error {
	known, err := q.ListModules(ctx)
	if err != nil {
		return err
	}
	in.Name, in.Region, in.Note = strings.TrimSpace(in.Name), strings.TrimSpace(in.Region), validate.Clean(in.Note)
	in.WebAddress = strings.TrimSuffix(strings.TrimSpace(in.WebAddress), "/")
	for _, m := range known {
		if m.Always && !slices.Contains(in.Modules, m.Code) {
			in.Modules = append(in.Modules, m.Code)
		}
	}
	v.Text("name", in.Name, 120)
	v.Text("region", in.Region, 80)
	v.Check(addressPattern.MatchString(in.WebAddress) && len(in.WebAddress) <= 200, "web_address", "Enter an address like https://community.example.com.")
	v.OneOf("upgrades", in.Upgrades, "each_release", "on_request")
	v.Check(in.KeepBackupsDays >= 1 && in.KeepBackupsDays <= 3650, "keep_backups_days", "Enter 1 to 3650 days.")
	v.Optional("note", in.Note, 1000)
	wrong := check(known, in.Modules)
	v.Check(wrong == "", "modules", wrong)
	return v.Err()
}

type NewProfile struct {
	TenantID uuid.UUID `json:"tenant_id"`
	Details
}

func (s *Service) Add(ctx context.Context, p *authorization.Principal, in NewProfile) (id uuid.UUID, err error) {
	if err := p.Require(authorization.InstallationManage, authorization.Resource{}); err != nil {
		return id, err
	}
	err = s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		if _, err := q.GetTenant(ctx, in.TenantID); database.IsNoRows(err) {
			return apperr.Invalid(apperr.Detail{Field: "tenant_id", Message: "Choose a customer."})
		} else if err != nil {
			return err
		}
		var v validate.Validator
		if err := in.check(ctx, q, &v); err != nil {
			return err
		}
		id, err = q.AddDeploymentProfile(ctx, dbgen.AddDeploymentProfileParams{
			TenantID: in.TenantID, Name: in.Name, WebAddress: in.WebAddress, Region: in.Region, Modules: in.Modules, Upgrades: in.Upgrades,
			KeepBackupsDays: in.KeepBackupsDays, Note: in.Note, CreatedBy: p.UserID,
		})
		if err != nil {
			return addressTaken(err)
		}
		return record(ctx, q, p, "platform.installation.create", id, in.Name, map[string]any{"web_address": in.WebAddress})
	})
	return id, err
}

func addressTaken(err error) error {
	if database.IsUniqueViolation(err) {
		return apperr.Invalid(apperr.Detail{Field: "web_address", Message: "Another installation has this address."})
	}
	return err
}

type Change struct {
	Details
	Status  string `json:"status"`
	Version int32  `json:"version"`
}

func (s *Service) Update(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Change) error {
	if err := p.Require(authorization.InstallationManage, authorization.Resource{}); err != nil {
		return err
	}
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		before, err := find(ctx, q, id)
		if err != nil {
			return err
		}
		var v validate.Validator
		v.OneOf("status", in.Status, "planned", "running", "retired")
		if err := in.check(ctx, q, &v); err != nil {
			return err
		}
		n, err := q.UpdateDeploymentProfile(ctx, dbgen.UpdateDeploymentProfileParams{
			Name: in.Name, WebAddress: in.WebAddress, Region: in.Region, Status: in.Status, Modules: in.Modules, Upgrades: in.Upgrades,
			KeepBackupsDays: in.KeepBackupsDays, Note: in.Note, ID: id, Version: in.Version,
		})
		if err != nil {
			return addressTaken(err)
		}
		if n == 0 {
			return apperr.StaleVersion()
		}
		return record(ctx, q, p, "platform.installation.update", id, in.Name, audit.Changes(
			"name", before.Name, in.Name, "web_address", before.WebAddress, in.WebAddress, "status", before.Status, in.Status,
			"modules", strings.Join(before.Modules, ", "), strings.Join(in.Modules, ", "), "upgrades", before.Upgrades, in.Upgrades))
	})
}

func find(ctx context.Context, q *dbgen.Queries, id uuid.UUID) (dbgen.PlatformDeploymentProfile, error) {
	d, err := q.GetDeploymentProfile(ctx, id)
	if database.IsNoRows(err) {
		return d, apperr.NotFound("installation")
	}
	return d, err
}

type NewRelease struct {
	Release       string      `json:"release"`
	SchemaVersion int32       `json:"schema_version"`
	InstalledOn   pgtype.Date `json:"installed_on"`
	BackupChecked bool        `json:"backup_checked"`
	Note          *string     `json:"note"`
}

// AddRelease enters what an installation says about itself after it was set up or upgraded.
func (s *Service) AddRelease(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewRelease) error {
	if err := p.Require(authorization.InstallationManage, authorization.Resource{}); err != nil {
		return err
	}
	in.Note = validate.Clean(in.Note)
	var v validate.Validator
	v.Text("release", in.Release, 80)
	v.Check(in.SchemaVersion > 0, "schema_version", "Enter the number that the installation shows.")
	v.Date("installed_on", in.InstalledOn)
	v.Check(in.BackupChecked, "backup_checked", "Make a backup and try it before you upgrade.")
	v.Optional("note", in.Note, 1000)
	if err := v.Err(); err != nil {
		return err
	}
	return s.db.SystemTx(ctx, func(q *dbgen.Queries) error {
		d, err := find(ctx, q, id)
		if err != nil {
			return err
		}
		if d.Status == "retired" {
			return apperr.Conflict("INVALID_TRANSITION", "This installation no longer runs.")
		}
		if err := q.AddDeploymentRelease(ctx, dbgen.AddDeploymentReleaseParams{
			TenantID: d.TenantID, ProfileID: id, Release: strings.TrimSpace(in.Release), SchemaVersion: in.SchemaVersion, InstalledOn: in.InstalledOn,
			BackupChecked: in.BackupChecked, Note: in.Note, CreatedBy: p.UserID,
		}); err != nil {
			return err
		}
		return record(ctx, q, p, "platform.installation.release", id, d.Name, map[string]any{"release": strings.TrimSpace(in.Release), "schema_version": in.SchemaVersion})
	})
}

func record(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action string, id uuid.UUID, target string, meta map[string]any) error {
	meta["target"] = target
	return audit.Record(ctx, q, audit.Event{ActorID: &p.UserID, Action: action, ResourceType: "installation", ResourceID: &id, Outcome: audit.Success, Metadata: meta})
}
