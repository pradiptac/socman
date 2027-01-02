package finance

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// Units pay for water, gas or power by what their meters show. A bill counts from the reading at which the
// last one stopped, so nothing is billed twice and nothing is lost. See ADR-0049.

type Meter struct {
	ID uuid.UUID `json:"id"`
	NewMeter
	LastReadOn pgtype.Date `json:"last_read_on"`
}

type NewMeter struct {
	Name string `json:"name"`
	// Measure is what it counts in, such as kL or units.
	Measure string `json:"measure"`
}

func (s *Service) Meters(ctx context.Context, p *authorization.Principal, bookID uuid.UUID) (out []Meter, err error) {
	err = accounting.InBook(ctx, s.db, p, bookID, authorization.MeterRecord, func(q *dbgen.Queries, _ dbgen.FinanceBook) error {
		rows, err := q.ListMeters(ctx, bookID)
		out = httpx.Convert(rows, func(m dbgen.ListMetersRow) Meter { return Meter{m.ID, NewMeter{m.Name, m.Measure}, m.LastReadOn} })
		return err
	})
	return out, err
}

func (s *Service) AddMeter(ctx context.Context, p *authorization.Principal, bookID uuid.UUID, in NewMeter) (id uuid.UUID, err error) {
	err = accounting.ChangeBook(ctx, s.db, p, bookID, authorization.AccountManage, func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		if b.ClubID != nil {
			return apperr.NotFound("book")
		}
		in.Name, in.Measure = strings.TrimSpace(in.Name), strings.TrimSpace(in.Measure)
		var v validate.Validator
		v.Text("name", in.Name, 40)
		v.Text("measure", in.Measure, 20)
		if err := v.Err(); err != nil {
			return err
		}
		id, err = q.CreateMeter(ctx, dbgen.CreateMeterParams{TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, Name: in.Name, Measure: in.Measure})
		if database.Violated(err) == "meters_one_per_name" {
			return accounting.Field("name", "There are meters with this name already.")
		}
		if err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.meter.create", "meter", id, in.Name, map[string]any{"measure": in.Measure})
	})
	return id, err
}

// UnitReading is where the meter of a unit stands. Readings are in thousandths of what it counts in.
type UnitReading struct {
	UnitID    uuid.UUID   `json:"unit_id"`
	UnitCode  string      `json:"unit_code"`
	ReadingID *uuid.UUID  `json:"reading_id"`
	ReadOn    pgtype.Date `json:"read_on"`
	Milli     *int64      `json:"reading_milli"`
	// UsedMilli is what was counted since the reading before. It is null for the first one.
	UsedMilli *int64 `json:"used_milli"`
	// CanRemove is false once a bill has used the reading.
	CanRemove bool `json:"can_remove"`
}

func (s *Service) Readings(ctx context.Context, p *authorization.Principal, meterID uuid.UUID) (out []UnitReading, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		m, err := q.GetMeter(ctx, meterID)
		if err := accounting.Found(err, "meter"); err != nil {
			return err
		}
		b, err := accounting.Load(ctx, q, p, m.BookID, authorization.MeterRecord, "meter")
		if err != nil {
			return err
		}
		last, err := lastReadings(ctx, q, meterID)
		if err != nil {
			return err
		}
		units, err := q.ListUnitsInUse(ctx, b.SocietyID)
		out = httpx.Convert(units, func(u dbgen.ListUnitsInUseRow) UnitReading {
			row := UnitReading{UnitID: u.ID, UnitCode: u.Code}
			if r, ok := last[u.ID]; ok {
				row.ReadingID, row.ReadOn, row.Milli, row.CanRemove = &r.ID, r.ReadOn, &r.ReadingMilli, !r.Billed
				if !r.Starts {
					row.UsedMilli = ptr(r.ReadingMilli - r.BeforeMilli)
				}
			}
			return row
		})
		return err
	})
	return out, err
}

// MeterOf finds the society of a meter, for somebody who may enter readings.
func (s *Service) MeterOf(ctx context.Context, p *authorization.Principal, meterID uuid.UUID) (b dbgen.FinanceBook, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		m, err := q.GetMeter(ctx, meterID)
		if err := accounting.Found(err, "meter"); err != nil {
			return err
		}
		b, err = accounting.Load(ctx, q, p, m.BookID, authorization.MeterRecord, "meter")
		return err
	})
	return b, err
}

func lastReadings(ctx context.Context, q *dbgen.Queries, meterID uuid.UUID) (map[uuid.UUID]dbgen.ListLastReadingsRow, error) {
	rows, err := q.ListLastReadings(ctx, meterID)
	last := map[uuid.UUID]dbgen.ListLastReadingsRow{}
	for _, r := range rows {
		if r.Place == 1 {
			last[r.UnitID] = r
		}
	}
	return last, err
}

type NewReadings struct {
	ReadOn   pgtype.Date  `json:"read_on"`
	Readings []NewReading `json:"readings"`
}

type NewReading struct {
	UnitID uuid.UUID `json:"unit_id"`
	Milli  int64     `json:"reading_milli"`
	// Starts says that a new meter begins here, which may show less than the old one.
	Starts bool `json:"starts"`
}

const maxReading = 1_000_000_000_000

// AddReadings enters what the meters show on a day.
func (s *Service) AddReadings(ctx context.Context, p *authorization.Principal, meterID uuid.UUID, in NewReadings) error {
	return s.TakeReadings(ctx, p, meterID, in, true)
}

// TakeReadings checks the readings as a whole, and keeps them if save says so. The mistakes name the reading, such as readings.4.
func (s *Service) TakeReadings(ctx context.Context, p *authorization.Principal, meterID uuid.UUID, in NewReadings, save bool) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		m, err := q.GetMeter(ctx, meterID)
		if err := accounting.Found(err, "meter"); err != nil {
			return err
		}
		b, err := accounting.Lock(ctx, q, p, m.BookID, authorization.MeterRecord, "meter")
		if err != nil {
			return err
		}
		today, err := accounting.Today(ctx, q, b.SocietyID)
		if err != nil {
			return err
		}
		units, err := q.ListUnitsInUse(ctx, b.SocietyID)
		if err != nil {
			return err
		}
		codes := map[uuid.UUID]string{}
		for _, u := range units {
			codes[u.ID] = u.Code
		}
		last, err := lastReadings(ctx, q, meterID)
		if err != nil {
			return err
		}
		var v validate.Validator
		accounting.NotInFuture(&v, "read_on", in.ReadOn, today)
		v.Check(len(in.Readings) > 0 && len(in.Readings) <= 5000, "readings", "Enter at least one reading.")
		if err := v.Err(); err != nil {
			return err
		}
		seen := map[uuid.UUID]bool{}
		for i := range in.Readings {
			r, field := &in.Readings[i], fmt.Sprintf("readings.%d", i)
			before, known := last[r.UnitID]
			v.Check(codes[r.UnitID] != "", field, "Choose units of this society that are in use.")
			v.Check(!seen[r.UnitID], field, "Enter each unit only once.")
			seen[r.UnitID] = true
			v.Check(r.Milli >= 0 && r.Milli <= maxReading, field, "Enter what the meter shows.")
			if !known {
				r.Starts = true
				continue
			}
			sameDay := before.ReadOn.Time.Equal(in.ReadOn.Time)
			v.Check(!before.ReadOn.Time.After(in.ReadOn.Time) && (!sameDay || r.Starts && !before.Starts), field,
				codes[r.UnitID]+" was read on "+before.ReadOn.Time.Format("2 January 2006")+" already. Choose a later day, or remove that reading first.")
			v.Check(r.Starts || r.Milli >= before.ReadingMilli, field,
				codes[r.UnitID]+" shows less than last time. Check the number, or say that the meter was changed.")
		}
		if err := v.Err(); err != nil || !save {
			return err
		}
		for _, r := range in.Readings {
			if _, err := q.AddMeterReading(ctx, dbgen.AddMeterReadingParams{
				TenantID: b.TenantID, SocietyID: b.SocietyID, BookID: b.ID, MeterID: meterID, UnitID: r.UnitID, ReadOn: in.ReadOn, ReadingMilli: r.Milli, Starts: r.Starts, CreatedBy: p.UserID,
			}); err != nil {
				return err
			}
		}
		return accounting.Record(ctx, q, p, b, "finance.meter.read", "meter", meterID, m.Name, map[string]any{"read_on": in.ReadOn, "readings": len(in.Readings)})
	})
}

// RemoveReading takes back the last reading of a unit, as long as no bill has used it.
func (s *Service) RemoveReading(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := q.GetMeterReading(ctx, id)
		if err := accounting.Found(err, "reading"); err != nil {
			return err
		}
		b, err := accounting.Lock(ctx, q, p, r.BookID, authorization.MeterRecord, "reading")
		if err != nil {
			return err
		}
		if r, err = q.GetMeterReading(ctx, id); err != nil {
			return accounting.Found(err, "reading")
		}
		if r.Billed || r.Later {
			return apperr.Conflict("READING_USED", "A bill or a later reading counts from this one, so it has to stay.")
		}
		if err := q.DeleteMeterReading(ctx, id); err != nil {
			return err
		}
		return accounting.Record(ctx, q, p, b, "finance.meter.remove_reading", "meter", r.MeterID, r.MeterName+" of "+r.UnitCode,
			map[string]any{"read_on": r.ReadOn, "reading": thousandths(r.ReadingMilli)})
	})
}

// used adds up what the meters of all units counted since their last bills, until a day.
func used(ctx context.Context, q *dbgen.Queries, meterID uuid.UUID, until pgtype.Date) (map[uuid.UUID]usage, error) {
	rows, err := q.ListReadingsToBill(ctx, dbgen.ListReadingsToBillParams{MeterID: meterID, UntilDay: until})
	out := map[uuid.UUID]usage{}
	for i, r := range rows {
		if i == 0 || rows[i-1].UnitID != r.UnitID {
			continue // Where the last bill stopped, or the first reading of all.
		}
		u, known := out[r.UnitID]
		if !known {
			u = usage{from: rows[i-1].ReadingMilli, oneMeter: true}
		}
		if r.Starts {
			u.oneMeter = false
		} else {
			u.used += r.ReadingMilli - rows[i-1].ReadingMilli
		}
		u.until, u.last = r.ReadingMilli, r.ID
		out[r.UnitID] = u
	}
	return out, err
}
