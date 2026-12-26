package authorization

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/platform/apperr"
)

var (
	tenantA, tenantB       = uuid.New(), uuid.New()
	societyA1, societyA2   = uuid.New(), uuid.New()
	clubX, clubY           = uuid.New(), uuid.New()
	alice, bob             = uuid.New(), uuid.New()
	unit1, unit2, gate, id = uuid.New(), uuid.New(), uuid.New(), uuid.New()
)

func code(err error) string {
	var e *apperr.Error
	switch {
	case err == nil:
		return "OK"
	case errors.As(err, &e):
		return e.Code
	default:
		return err.Error()
	}
}

func society(perm string) Grant {
	return Grant{Permission: perm, Access: AccessAny, InPlan: PartFull, Scope: ScopeSociety, TenantID: tenantA, SocietyID: societyA1}
}

func with(g Grant, change func(*Grant)) Grant { change(&g); return g }

func TestRequire(t *testing.T) {
	const perm = "finance.journal.post"
	here := Resource{TenantID: tenantA, SocietyID: societyA1}
	now := time.Now()

	scoped := func(scope string, scopeID uuid.UUID) Grant {
		return with(society(perm), func(g *Grant) { g.Scope, g.ScopeID = scope, scopeID })
	}
	tenantWide := with(society(perm), func(g *Grant) { g.Scope, g.SocietyID = ScopeTenant, uuid.Nil })
	own := with(society(perm), func(g *Grant) { g.Access = AccessOwn })
	assigned := with(society(perm), func(g *Grant) { g.Access = AccessAssigned })
	inherits := with(society(perm), func(g *Grant) { g.InheritsToClub = true })
	mfa := with(society(perm), func(g *Grant) { g.RequiresMFA = true })
	read := with(society(perm), func(g *Grant) { g.Read = true })
	gate247 := with(society(perm), func(g *Grant) { g.WhenSuspended = true })
	part := func(g Grant, inPlan string) Grant { return with(g, func(g *Grant) { g.InPlan = inPlan }) }
	readOnly := func(p *Principal) { p.ReadOnly = true }
	support := func(p *Principal) { p.SupportID = id }
	inClub := Resource{TenantID: tenantA, SocietyID: societyA1, ClubID: clubX}

	for _, tc := range []struct {
		name     string
		grant    Grant
		resource Resource
		change   func(*Principal)
		want     string
	}{
		{"society grant in its society", society(perm), here, nil, "OK"},
		{"another permission", society("finance.journal.view"), here, nil, "FORBIDDEN"},
		{"other tenant", society(perm), Resource{TenantID: tenantB, SocietyID: societyA1}, nil, "FORBIDDEN"},
		{"sibling society", society(perm), Resource{TenantID: tenantA, SocietyID: societyA2}, nil, "FORBIDDEN"},
		{"society grant on a tenant-level record", society(perm), Resource{TenantID: tenantA}, nil, "FORBIDDEN"},
		{"record without a place", society(perm), Resource{}, nil, "FORBIDDEN"},

		{"tenant grant covers a society", tenantWide, here, nil, "OK"},
		{
			"tenant grant, sibling society, tenant context", tenantWide,
			Resource{TenantID: tenantA, SocietyID: societyA2},
			func(p *Principal) { p.SocietyID = uuid.Nil }, "OK",
		},
		{"tenant grant stays in the active society", tenantWide, Resource{TenantID: tenantA, SocietyID: societyA2}, nil, "FORBIDDEN"},
		{
			"tenant grant, other tenant", tenantWide,
			Resource{TenantID: tenantB},
			func(p *Principal) { p.SocietyID = uuid.Nil }, "FORBIDDEN",
		},

		{"society grant stops at a club", society(perm), inClub, nil, "FORBIDDEN"},
		{"tenant grant stops at a club", tenantWide, inClub, nil, "FORBIDDEN"},
		{"inheriting permission reaches a club", inherits, inClub, nil, "OK"},
		{"club grant in its club", scoped(ScopeClub, clubX), inClub, nil, "OK"},
		{"club grant in another club", scoped(ScopeClub, clubY), inClub, nil, "FORBIDDEN"},
		{"club grant on a society record", scoped(ScopeClub, clubX), here, nil, "FORBIDDEN"},

		{"unit grant on its unit", scoped(ScopeUnit, unit1), Resource{TenantID: tenantA, SocietyID: societyA1, UnitID: unit1}, nil, "OK"},
		{"unit grant on another unit", scoped(ScopeUnit, unit1), Resource{TenantID: tenantA, SocietyID: societyA1, UnitID: unit2}, nil, "FORBIDDEN"},
		{"gate grant on its gate", scoped(ScopeGate, gate), Resource{TenantID: tenantA, SocietyID: societyA1, GateID: gate}, nil, "OK"},
		{"gate grant on a record without a gate", scoped(ScopeGate, gate), here, nil, "FORBIDDEN"},
		{"gate grant without a gate", scoped(ScopeGate, uuid.Nil), here, nil, "FORBIDDEN"},
		{"single-record grant", scoped(ScopeAssigned, id), Resource{ID: id, TenantID: tenantA, SocietyID: societyA1}, nil, "OK"},
		{"single-record grant on another record", scoped(ScopeAssigned, id), Resource{ID: unit1, TenantID: tenantA, SocietyID: societyA1}, nil, "FORBIDDEN"},
		{"unknown scope", scoped("galaxy", id), here, nil, "FORBIDDEN"},

		{"own record", own, Resource{TenantID: tenantA, SocietyID: societyA1, Owners: []uuid.UUID{bob, alice}}, nil, "OK"},
		{"someone else's record", own, Resource{TenantID: tenantA, SocietyID: societyA1, Owners: []uuid.UUID{bob}}, nil, "FORBIDDEN"},
		{"record without an owner", own, here, nil, "FORBIDDEN"},
		{"assigned record", assigned, Resource{TenantID: tenantA, SocietyID: societyA1, Assignees: []uuid.UUID{alice}}, nil, "OK"},
		{"unassigned record", assigned, Resource{TenantID: tenantA, SocietyID: societyA1, Owners: []uuid.UUID{alice}}, nil, "FORBIDDEN"},
		{"unknown access condition", with(society(perm), func(g *Grant) { g.Access = "" }), here, nil, "FORBIDDEN"},

		{"deny wins over a grant", society(perm), here, func(p *Principal) { p.Denied = []string{perm} }, "FORBIDDEN"},
		{"suspended account cannot change", society(perm), here, func(p *Principal) { p.ReadOnly = true }, "ACCOUNT_SUSPENDED"},
		{"suspended account can read", read, here, func(p *Principal) { p.ReadOnly = true }, "OK"},
		{"suspended account can do what a gate needs", gate247, here, readOnly, "OK"},
		{"part outside the plan", part(society(perm), ""), here, nil, "NOT_IN_PLAN"},
		{"part outside the plan cannot be read", part(read, ""), here, nil, "NOT_IN_PLAN"},
		{"part that was lost can be read", part(read, PartRead), here, nil, "OK"},
		{"part that was lost cannot be changed", part(society(perm), PartRead), here, nil, "NOT_IN_PLAN"},
		{"a suspension does not give back a lost part", part(gate247, PartRead), here, readOnly, "NOT_IN_PLAN"},
		{"the plan says nothing about an uncovered record", part(society(perm), ""), Resource{TenantID: tenantA, SocietyID: societyA2}, nil, "FORBIDDEN"},
		{"support can read", read, here, support, "OK"},
		{"support cannot change", society(perm), here, support, "FORBIDDEN"},
		{"support cannot do what a gate needs", gate247, here, support, "FORBIDDEN"},
		{"privileged role without MFA", mfa, here, nil, "MFA_REQUIRED"},
		{"privileged role with MFA", mfa, here, func(p *Principal) { p.MFAVerifiedAt = &now }, "OK"},
		{"MFA hint is not given for an uncovered record", mfa, Resource{TenantID: tenantA, SocietyID: societyA2}, nil, "FORBIDDEN"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &Principal{UserID: alice, Context: ContextSociety, TenantID: tenantA, SocietyID: societyA1, Grants: []Grant{tc.grant}}
			if tc.change != nil {
				tc.change(p)
			}
			if got := code(p.Require(perm, tc.resource)); got != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestPlatformGrantsStayOnThePlatform(t *testing.T) {
	grant := func(perm string) Grant {
		return Grant{Permission: perm, Access: AccessAny, InPlan: PartFull, Scope: ScopePlatform}
	}
	staff := &Principal{
		UserID: alice, Context: ContextPlatform,
		Grants: []Grant{grant(PlatformTenantView), grant("finance.journal.view")},
	}
	if err := staff.Require(PlatformTenantView, Resource{}); err != nil {
		t.Fatal(err)
	}
	if staff.Require("finance.journal.view", Resource{}) == nil {
		t.Fatal("a platform role gave a customer permission")
	}
	// Even if the session were somehow placed inside a tenant.
	staff.TenantID = tenantA
	if staff.Require("finance.journal.view", Resource{TenantID: tenantA}) == nil {
		t.Fatal("platform staff reached customer data")
	}
}

func TestNoGrantsMeansNoAccess(t *testing.T) {
	p := &Principal{UserID: alice, TenantID: tenantA}
	if p.Require(RoleView, p.Here()) == nil || p.RequireSomewhere(RoleView) == nil || len(p.Permissions()) != 0 {
		t.Fatal("access without a grant")
	}
}
