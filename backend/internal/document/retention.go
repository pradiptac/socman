package document

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// Periods say for how many months a society keeps its records.
type Periods struct {
	VisitorMonths     int16 `json:"visitor_months"`
	IncidentMonths    int16 `json:"incident_months"`
	MaintenanceMonths int16 `json:"maintenance_months"`
	AccountMonths     int16 `json:"account_months"`
}

// usualPeriods are the owner's proposal. A lawyer has to confirm them before anything may be deleted, which
// is why there is no code here that deletes. See ADR-0025.
var usualPeriods = Periods{12, 36, 36, 96}

// Older counts records that are past their period.
type Older struct {
	Visits int64 `json:"visits"`
	// DeviceEvents are what readers and cameras at the gates noticed. They are kept as long as visits.
	DeviceEvents int64 `json:"device_events"`
	Incidents    int64 `json:"incidents"`
	Tickets      int64 `json:"tickets"`
	Journals     int64 `json:"journals"`
}

type Retention struct {
	Periods
	Older     Older      `json:"older"`
	UpdatedAt *time.Time `json:"updated_at"`
}

func (s *Service) Retention(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out Retention, err error) {
	err = s.keeping(ctx, p, societyID, func(q *dbgen.Queries) error {
		if out.Periods, out.UpdatedAt, err = periods(ctx, q, societyID); err != nil {
			return err
		}
		older, err := q.CountOldRecords(ctx, dbgen.CountOldRecordsParams{
			SocietyID: societyID, VisitorMonths: int32(out.VisitorMonths), IncidentMonths: int32(out.IncidentMonths),
			MaintenanceMonths: int32(out.MaintenanceMonths), AccountMonths: int32(out.AccountMonths),
		})
		out.Older = Older(older)
		return err
	})
	return out, err
}

func periods(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID) (Periods, *time.Time, error) {
	row, err := q.GetRetentionPeriods(ctx, societyID)
	if database.IsNoRows(err) {
		return usualPeriods, nil, nil
	}
	return Periods{row.VisitorMonths, row.IncidentMonths, row.MaintenanceMonths, row.AccountMonths}, &row.UpdatedAt, err
}

func (s *Service) SetRetention(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in Periods) error {
	return s.keeping(ctx, p, societyID, func(q *dbgen.Queries) error {
		var v validate.Validator
		for field, months := range map[string]int16{
			"visitor_months": in.VisitorMonths, "incident_months": in.IncidentMonths, "maintenance_months": in.MaintenanceMonths, "account_months": in.AccountMonths,
		} {
			v.Check(months >= 1 && months <= 240, field, "Enter between 1 and 240 months.")
		}
		if err := v.Err(); err != nil {
			return err
		}
		before, _, err := periods(ctx, q, societyID)
		if err != nil {
			return err
		}
		if err := q.SetRetentionPeriods(ctx, dbgen.SetRetentionPeriodsParams{
			TenantID: p.TenantID, SocietyID: societyID, VisitorMonths: in.VisitorMonths, IncidentMonths: in.IncidentMonths,
			MaintenanceMonths: in.MaintenanceMonths, AccountMonths: in.AccountMonths, UpdatedBy: p.UserID,
		}); err != nil {
			return err
		}
		return record(ctx, q, p, "documents.retention.update", societyID, societyID, map[string]any{"before": before, "after": in})
	})
}

func (s *Service) keeping(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, fn func(*dbgen.Queries) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.RetentionManage, tenancy.At(society)); err != nil {
			return err
		}
		return fn(q)
	})
}
