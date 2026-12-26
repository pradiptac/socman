package tests

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestCompaniesOfAnAccount(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tenant := e.tenant("acme")
	lake := e.society(tenant, "lake")
	head := e.signIn(e.tenantPerson("tina", tenant, "tenant_admin"))
	head.enter("tenant", &tenant, nil).want(200)
	at := path("tenants", tenant, "/organizations")
	id := data[created](head.do("POST", at, map[string]any{"name": "North branch"}).want(201)).ID
	head.do("POST", at, map[string]any{"name": "North branch"}).wantCode(422, "VALIDATION_FAILED")
	head.do("PUT", path("societies", lake, "/organization"), map[string]any{"organization_id": id, "version": 1}).want(204)
	head.do("PUT", path("societies", lake, "/organization"), map[string]any{"organization_id": id, "version": 1}).wantCode(409, "STALE_VERSION")
	list := data[[]struct {
		Name         string
		SocietyCount int `json:"society_count"`
	}](head.do("GET", at, nil).want(200))
	if len(list) != 1 || list[0].SocietyCount != 1 {
		t.Errorf("got %+v", list)
	}
	head.do("PATCH", path("organizations", id), map[string]any{"name": "North", "status": "archived", "version": 1}).want(204)
	head.do("PUT", path("societies", lake, "/organization"), map[string]any{"organization_id": id, "version": 2}).wantCode(422, "VALIDATION_FAILED")

	foreign := e.tenant("bravo")
	theirs := scalar[uuid.UUID](e, `INSERT INTO platform.organizations (tenant_id, name, organization_type) VALUES ($1, 'x', 'management_company') RETURNING id`, foreign)
	head.do("PUT", path("societies", lake, "/organization"), map[string]any{"organization_id": theirs, "version": 2}).wantCode(422, "VALIDATION_FAILED")
	head.do("PUT", path("societies", lake, "/organization"), map[string]any{"organization_id": nil, "version": 2}).want(204)
}

// TestManagementLink follows a society that lets a management company in and takes that back.
func TestManagementLink(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	company, rival := h.addTenant("bright-homes"), h.addTenant("rival-homes")
	manager := h.tenantPerson("mia", company, "tenant_admin")
	worker, second := h.tenantPerson("will", company), h.tenantPerson("wes", company)
	outsider := h.person("olga")
	head := h.signIn(manager)
	links := h.at + "/management-links"

	offer := func(code string) response { return h.admin.do("POST", links, map[string]any{"company_code": code}) }
	offer("nobody-here").wantCode(422, "VALIDATION_FAILED")
	offer("acme").wantCode(422, "VALIDATION_FAILED") // Its own account.
	id := data[created](offer(" Bright-Homes ").want(201)).ID
	offer("rival-homes").wantCode(409, "ALREADY_MANAGED")

	send := func(p person, role string) response {
		return head.do("POST", path("management-links", id, "/staff"), map[string]any{"user_id": p.ID, "role": role})
	}
	send(worker, "secretary").wantCode(409, "NOT_ACTIVE")
	h.admin.do("POST", path("management-links", id, "/accept"), nil).wantCode(403, "FORBIDDEN")
	h.signIn(h.tenantPerson("ravi", rival, "tenant_admin")).do("POST", path("management-links", id, "/accept"), nil).wantCode(404, "NOT_FOUND")
	head.do("POST", path("management-links", id, "/accept"), nil).want(204)
	head.do("POST", path("management-links", id, "/accept"), nil).wantCode(409, "NOT_OFFERED")

	send(outsider, "secretary").wantCode(422, "VALIDATION_FAILED")
	send(manager, "society_admin").wantCode(403, "SELF_ASSIGNMENT")
	send(worker, "tenant_admin").wantCode(422, "VALIDATION_FAILED")
	send(worker, "secretary").want(201)
	send(worker, "treasurer").wantCode(409, "ALREADY_A_MEMBER")
	send(second, "society_admin").want(201)

	account := data[struct {
		Code      string
		MayManage bool `json:"may_manage_others"`
	}](head.do("GET", path("tenants", company, ""), nil))
	if account.Code != "bright-homes" || !account.MayManage {
		t.Errorf("the company cannot tell a society its code: %+v", account)
	}
	head.do("GET", path("tenants", h.tenant, ""), nil).want(404)

	// The company's own account does not contain the society, only the way there.
	head.do("GET", h.at, nil).want(404)
	head.enter("society", &h.tenant, &h.society).want(404)
	type linkView struct {
		Status      string
		CompanyName string `json:"company_name"`
		Staff       []struct {
			RoleNames string `json:"role_names"`
		}
	}
	for _, r := range []response{h.admin.do("GET", links, nil), head.do("GET", path("tenants", company, "/management-links"), nil)} {
		if got := data[[]linkView](r.want(200)); len(got) != 1 || got[0].Status != "active" || len(got[0].Staff) != 2 {
			t.Errorf("the link reads %+v", got)
		}
	}
	members := data[[]struct {
		FromCompany bool `json:"from_company"`
	}](h.admin.do("GET", "/iam/memberships", nil).want(200))
	n := 0
	for _, m := range members {
		if m.FromCompany {
			n++
		}
	}
	if n != 2 {
		t.Errorf("%d members are marked as sent by the company, want 2", n)
	}

	w, s := h.signIn(worker), h.signIn(second)
	w.enter("society", &h.tenant, &h.society).want(200)
	w.do("GET", h.at+"/residents", nil).want(200)
	w.do("POST", h.at+"/residents", map[string]any{}).wantCode(403, "FORBIDDEN")
	s.enter("society", &h.tenant, &h.society).want(200)

	// Someone who leaves the company leaves the society too, whether or not anyone remembers it.
	membership := scalar[uuid.UUID](h.env, `SELECT id FROM iam.memberships WHERE user_id = $1 AND tenant_id = $2`, worker.ID, company)
	head.do("DELETE", path("iam/memberships", membership), nil).want(204)
	w.do("GET", h.at+"/residents", nil).wantCode(403, "FORBIDDEN")

	h.admin.do("POST", path("management-links", id, "/end"), map[string]any{"reason": ""}).wantCode(422, "VALIDATION_FAILED")
	s.do("GET", h.at+"/residents", nil).want(200)
	h.admin.do("POST", path("management-links", id, "/end"), map[string]any{"reason": "Contract over"}).want(204)
	s.do("GET", h.at+"/residents", nil).wantCode(403, "FORBIDDEN")
	s.enter("society", &h.tenant, &h.society).want(404)
	h.admin.do("POST", path("management-links", id, "/end"), map[string]any{"reason": "Again"}).wantCode(409, "ALREADY_ENDED")
	if n := scalar[int](h.env, `SELECT count(*) FROM iam.role_assignments WHERE tenant_id = $1 AND status = 'active' AND user_id <> $2`, h.tenant, h.boss.ID); n != 0 {
		t.Errorf("%d roles outlived the link", n)
	}
	for _, tenant := range []uuid.UUID{h.tenant, company} {
		if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE tenant_id = $1 AND action = 'society.management.end'`, tenant); n != 1 {
			t.Errorf("the end is recorded %d times in the trail of %s", n, tenant)
		}
	}

	// A new offer to someone else, who declines.
	next := data[created](offer("rival-homes").want(201)).ID
	head.do("POST", path("management-links", next, "/decline"), map[string]any{"reason": "x"}).wantCode(404, "NOT_FOUND")
}

func TestCompanyRecallsItsPeople(t *testing.T) {
	t.Parallel()
	h := newHome(t)
	company := h.addTenant("bright-homes")
	head := h.signIn(h.tenantPerson("mia", company, "tenant_admin"))
	worker := h.tenantPerson("will", company)
	id := data[created](h.admin.do("POST", h.at+"/management-links", map[string]any{"company_code": "bright-homes"}).want(201)).ID
	at := path("management-links", id)
	head.do("POST", at+"/accept", nil).want(204)
	head.do("POST", at+"/staff", map[string]any{"user_id": worker.ID, "role": "secretary"}).want(201)
	w := h.signIn(worker)
	w.enter("society", &h.tenant, &h.society).want(200)
	head.do("DELETE", at+"/staff/"+worker.ID.String(), nil).want(204)
	head.do("DELETE", at+"/staff/"+worker.ID.String(), nil).wantCode(404, "NOT_FOUND")
	w.do("GET", h.at+"/residents", nil).wantCode(403, "FORBIDDEN")
	head.do("POST", at+"/staff", map[string]any{"user_id": worker.ID, "role": "treasurer"}).want(201)
	w.enter("society", &h.tenant, &h.society).want(200)
	if got := data[me](w.do("GET", "/me", nil).want(200)); len(got.Roles) != 1 || got.Roles[0] != "treasurer" {
		t.Errorf("the roles are %v", got.Roles)
	}

	// Whoever leaves the company does not come back into the society with the next contract.
	members := data[[]struct {
		ID     uuid.UUID
		UserID uuid.UUID `json:"user_id"`
	}](head.do("GET", "/iam/memberships", nil).want(200))
	for _, m := range members {
		if m.UserID == worker.ID {
			head.do("DELETE", "/iam/memberships/"+m.ID.String(), nil).want(204)
		}
	}
	h.join(worker, company, nil)
	if n := scalar[int](h.env, `SELECT count(*) FROM iam.current_memberships WHERE user_id = $1 AND tenant_id = $2`, worker.ID, h.tenant); n != 0 {
		t.Error("somebody who left the company and came back is in the society again")
	}
	if n := scalar[int](h.env, `SELECT count(*) FROM audit.audit_events WHERE tenant_id = $1 AND action = 'iam.membership.end' AND metadata->>'reason' = 'left the company'`, h.tenant); n != 1 {
		t.Errorf("the society has %d records of it", n)
	}

	// People whom the company's staff added stay when the company leaves, so the society has to know them.
	second := h.tenantPerson("wes", company)
	head.do("POST", at+"/staff", map[string]any{"user_id": second.ID, "role": "society_admin"}).want(201)
	inside := h.signIn(second)
	inside.enter("society", &h.tenant, &h.society).want(200)
	inside.do("POST", "/iam/memberships", map[string]any{"email": "cousin@example.com", "display_name": "Cousin", "roles": []string{}}).want(201)
	if body := string(h.admin.do("GET", "/iam/memberships", nil).want(200).body); strings.Count(body, `"added_by_company":true`) != 1 {
		t.Errorf("the society does not see whom the company added: %s", body)
	}
	head.do("POST", at+"/staff", map[string]any{"user_id": worker.ID, "role": "treasurer"}).want(201)
	w = h.signIn(worker)
	w.enter("society", &h.tenant, &h.society).want(200)
	head.do("POST", at+"/decline", map[string]any{"reason": "Too far away"}).want(204)
	w.do("GET", h.at, nil).want(403)
}
