package tenancy

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
)

// The guide for a new society. Each step is done when the data says so, and nothing waits for it. See ADR-0081.

// SetupStep is one thing to do before a society can use the application fully.
type SetupStep struct {
	// Code is one of: homes, people, team, gates, guards, emergency_numbers, money_accounts, charges, opening_balances, first_bills, invitations.
	Code string `json:"code"`
	// Status is done, open or skipped.
	Status string `json:"status"`
	// Count is how much is there, and Missing what the step still lacks.
	Count   int64 `json:"count"`
	Missing int64 `json:"missing"`
}

type step struct {
	code, module string
	count        func(dbgen.SetupFactsRow) int64
	missing      func(dbgen.SetupFactsRow) int64
}

func none(dbgen.SetupFactsRow) int64 { return 0 }

// A second person has to approve much of what touches money, so one person alone is no office.
func secondPerson(f dbgen.SetupFactsRow) int64 { return max(0, 2-f.Team) }

var steps = []step{
	{"homes", "core", func(f dbgen.SetupFactsRow) int64 { return f.Homes }, none},
	{"people", "core", func(f dbgen.SetupFactsRow) int64 { return f.People }, func(f dbgen.SetupFactsRow) int64 { return f.HomesWithoutOwner }},
	{"team", "core", func(f dbgen.SetupFactsRow) int64 { return f.Team }, secondPerson},
	{"gates", "gate", func(f dbgen.SetupFactsRow) int64 { return f.Gates }, none},
	{"guards", "gate", func(f dbgen.SetupFactsRow) int64 { return f.Guards }, none},
	{"emergency_numbers", "gate", func(f dbgen.SetupFactsRow) int64 { return f.EmergencyNumbers }, none},
	{"money_accounts", "accounts", func(f dbgen.SetupFactsRow) int64 { return f.MoneyAccounts }, none},
	{"charges", "accounts", func(f dbgen.SetupFactsRow) int64 { return f.Charges }, none},
	{"opening_balances", "accounts", func(f dbgen.SetupFactsRow) int64 { return f.OpeningDues }, none},
	{"first_bills", "accounts", func(f dbgen.SetupFactsRow) int64 { return f.Bills }, none},
	{"invitations", "core", func(f dbgen.SetupFactsRow) int64 { return f.Invited }, func(f dbgen.SetupFactsRow) int64 { return f.ToInvite }},
}

func (s *Service) setupRoutes() []httpx.Route {
	return []httpx.Route{
		{Method: "GET", Path: "/societies/{societyId}/setup", Access: httpx.Permitted, Permission: authorization.SocietySettingsView, Handler: endpoint.Get(society, s.Setup)},
		{Method: "POST", Path: "/societies/{societyId}/setup/skip", Access: httpx.Permitted, Permission: authorization.SocietySettingsManage, Handler: endpoint.Act(society, s.SkipStep)},
	}
}

// Setup lists the steps of the parts that the society has.
func (s *Service) Setup(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []SetupStep, err error) {
	out = []SetupStep{}
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.SocietySettingsView, At(r)); err != nil {
			return err
		}
		facts, err := q.SetupFacts(ctx, societyID)
		if err != nil {
			return err
		}
		modules, err := q.ListFullModules(ctx, r.TenantID)
		if err != nil {
			return err
		}
		skipped, err := q.ListSetupSkips(ctx, societyID)
		if err != nil {
			return err
		}
		for _, st := range steps {
			if !slices.Contains(modules, st.module) {
				continue
			}
			x := SetupStep{Code: st.code, Status: "open", Count: st.count(facts), Missing: st.missing(facts)}
			switch {
			case x.Count > 0 && x.Missing == 0:
				x.Status = "done"
			case slices.Contains(skipped, st.code):
				x.Status = "skipped"
			}
			out = append(out, x)
		}
		return nil
	})
	return out, err
}

type SkipSetupStep struct {
	Code string `json:"code"`
	// Skipped is false to take the step up again.
	Skipped bool `json:"skipped"`
}

// SkipStep marks a step as not needed, or takes that back.
func (s *Service) SkipStep(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in SkipSetupStep) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, err := LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		if err := p.Require(authorization.SocietySettingsManage, At(r)); err != nil {
			return err
		}
		if !slices.ContainsFunc(steps, func(st step) bool { return st.code == in.Code }) {
			return apperr.Invalid(apperr.Detail{Field: "code", Message: "This step does not exist."})
		}
		action, changed := "society.setup.skip", int64(0)
		if in.Skipped {
			changed, err = q.SkipSetupStep(ctx, dbgen.SkipSetupStepParams{SocietyID: societyID, Step: in.Code, TenantID: r.TenantID, SkippedBy: p.UserID})
		} else {
			action = "society.setup.take_up"
			changed, err = q.TakeUpSetupStep(ctx, dbgen.TakeUpSetupStepParams{SocietyID: societyID, Step: in.Code})
		}
		if err != nil || changed == 0 {
			return err
		}
		return recordSociety(ctx, q, p, action, r, map[string]any{"step": in.Code})
	})
}
