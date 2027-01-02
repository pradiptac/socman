package intake

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/finance"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
)

var readingColumns = []column{
	{name: "Unit", also: []string{"Flat", "Unit number", "Flat number", "Flat no"}, required: true},
	{name: "Reading", also: []string{"Meter reading", "Now", "Current reading", "New reading"}, required: true},
	{name: "New meter", also: []string{"Meter changed", "Changed"}},
}

// postReadings brings in what the meters of many units show on one day. It follows the same rules as typed readings.
func (s *Service) postReadings(w http.ResponseWriter, r *http.Request) error {
	meterID, err := httpx.PathID(r, "meterId", "meter")
	if err != nil {
		return err
	}
	day, err := dateOf(r, "read_on")
	if err != nil {
		return err
	}
	ctx, p := r.Context(), authorization.FromContext(r.Context())
	b, err := s.bills.MeterOf(ctx, p, meterID)
	if err != nil {
		return err
	}
	_, table, err := receive(w, r, readingColumns, maxRows)
	if err != nil {
		return err
	}
	in, at, err := s.readings(ctx, p, b, table, day)
	if err != nil {
		return err
	}
	save := !checkOnly(r) && table.ProblemCount == 0
	if len(in.Readings) > 0 {
		err := s.bills.TakeReadings(ctx, p, meterID, in, save)
		var refused *apperr.Error
		if errors.As(err, &refused) && len(refused.Details) > 0 {
			for _, d := range refused.Details {
				i, err := strconv.Atoi(strings.TrimPrefix(d.Field, "readings."))
				if err != nil || i < 0 || i >= len(at) {
					return refused // The day, and not a row.
				}
				table.wrong(at[i], "Reading", d.Message)
			}
			slices.SortStableFunc(table.Problems, func(a, b Problem) int { return a.Row - b.Row })
		} else if err != nil {
			return err
		}
	}
	table.Brings.Readings = len(in.Readings)
	table.Saved = save && table.ProblemCount == 0
	return httpx.OK(w, r, http.StatusOK, table.Report)
}

// readings reads the rows, and says in which row of the file each one was.
func (s *Service) readings(ctx context.Context, p *authorization.Principal, b dbgen.FinanceBook, t *table, day pgtype.Date) (in finance.NewReadings, at []int, err error) {
	in.ReadOn = day
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		today, err := accounting.Today(ctx, q, b.SocietyID)
		if err != nil {
			return err
		}
		known, err := unitsByCode(ctx, q, b.SocietyID, today)
		if err != nil {
			return err
		}
		seen := map[uuid.UUID]int{}
		for _, r := range t.rows {
			before := t.ProblemCount
			u, found := t.unit(r, known)
			if first, twice := seen[u.ID]; found && twice {
				t.wrong(r.number, "Unit", u.Code+" is in row "+strconv.Itoa(first)+" too. Each unit has one reading.")
			} else if found {
				seen[u.ID] = r.number
			}
			if r.cells["Reading"] == "" {
				t.wrong(r.number, "Reading", "Write what the meter shows, or delete this row.")
			}
			shows, _ := t.decimal(r, "Reading", 3)
			starts := t.yes(r, "New meter")
			if t.ProblemCount == before {
				in.Readings, at = append(in.Readings, finance.NewReading{UnitID: u.ID, Milli: shows, Starts: starts}), append(at, r.number)
			}
		}
		return nil
	})
	return in, at, err
}
