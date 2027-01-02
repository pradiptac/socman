// Package devseed fills a development database with invented people and places.
package devseed

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/document"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
)

// Password is the same for every seeded person in development. It is public, so it must never reach production.
const Password = "communityos-dev" //nolint:gosec // Published development data.

// Run gives everybody the password. It does nothing when the data is already there.
func Run(ctx context.Context, db *database.DB, members *authorization.Service, hasher *secure.Hasher, files document.Store, password string) error {
	hash, err := hasher.Hash(ctx, password)
	if err != nil {
		return err
	}
	err = db.SystemTx(ctx, func(q *dbgen.Queries) error {
		staff, err := members.GrantPlatformRole(ctx, q, "platform@example.com", "Asha Platform", "platform_super_admin")
		if err != nil {
			return err
		}
		people := []uuid.UUID{staff}

		tenant := func(code, name, kind string) (uuid.UUID, error) {
			t, err := q.CreateTenant(ctx, dbgen.CreateTenantParams{Code: code, Name: name, TenantType: kind, Timezone: "Asia/Kolkata", DefaultCurrency: "INR"})
			if err != nil {
				return uuid.Nil, err
			}
			_, err = q.SetTenantStatus(ctx, dbgen.SetTenantStatusParams{Status: "active", ID: t.ID, FromStatuses: []string{"provisioning"}})
			return t.ID, err
		}
		society := func(tenantID uuid.UUID, code, name, jurisdiction string) (uuid.UUID, error) {
			s, err := q.CreateSociety(ctx, dbgen.CreateSocietyParams{TenantID: tenantID, Code: code, Name: name, JurisdictionCode: jurisdiction, Timezone: "Asia/Kolkata", Currency: "INR"})
			return s.ID, err
		}
		member := func(tenantID, societyID uuid.UUID, email, name string, roles ...string) error {
			if _, err := members.AddMemberTx(ctx, q, staff, tenantID, societyID, authorization.NewMember{Email: email, DisplayName: name, Roles: roles}); err != nil {
				return err
			}
			u, err := q.GetUserByEmail(ctx, email)
			people = append(people, u.ID)
			return err
		}

		greenfield, err := tenant("greenfield", "Greenfield Property Management", "management_company")
		if err != nil {
			return err
		}
		lakeview, err := society(greenfield, "lakeview", "Lakeview Residency", "IN-KA")
		if err != nil {
			return err
		}
		palm, err := society(greenfield, "palm-grove", "Palm Grove Heights", "IN-KA")
		if err != nil {
			return err
		}
		sunrise, err := tenant("sunrise", "Sunrise Cooperative Housing", "direct_customer")
		if err != nil {
			return err
		}
		sunriseSociety, err := society(sunrise, "sunrise", "Sunrise Cooperative Housing Society", "IN-MH")
		if err != nil {
			return err
		}
		// Just begun: nothing is in it yet.
		willow, err := tenant("willow", "Willow Park Owners", "direct_customer")
		if err != nil {
			return err
		}
		willowSociety, err := society(willow, "willow-park", "Willow Park", "IN-MH")
		if err != nil {
			return err
		}
		// A company without societies of its own, for Sunrise to hire.
		bright, err := tenant("bright-homes", "Bright Homes Management", "management_company")
		if err != nil {
			return err
		}
		if err := errors.Join(
			member(bright, uuid.Nil, "bright.admin@example.com", "Bela Bright", "tenant_admin"),
			member(bright, uuid.Nil, "bright.staff@example.com", "Wasim Worker"),
			member(sunrise, sunriseSociety, "sunrise.office@example.com", "Sonia Office", "society_admin"),
			member(greenfield, uuid.Nil, "manager@example.com", "Meera Manager", "tenant_admin"),
			member(greenfield, lakeview, "lakeview.admin@example.com", "Arjun Admin", "society_admin"),
			member(greenfield, lakeview, "lakeview.office@example.com", "Leela Office", "society_admin"),
			member(greenfield, lakeview, "joint.admin@example.com", "Jiya Admin", "society_admin"),
			member(greenfield, lakeview, "gates.admin@example.com", "Gita Admin", "society_admin"),
			member(greenfield, lakeview, "treasurer@example.com", "Tara Treasurer", "treasurer"),
			member(greenfield, lakeview, "accountant@example.com", "Anita Accountant", "accountant"),
			member(greenfield, lakeview, "secretary@example.com", "Sara Secretary", "secretary"),
			member(greenfield, lakeview, "joint.secretary@example.com", "Juhi Secretary", "secretary"),
			member(greenfield, lakeview, "president@example.com", "Prem President", "president"),
			member(greenfield, lakeview, "joint.treasurer@example.com", "Jaya Treasurer", "treasurer"),
			member(greenfield, lakeview, "vice.president@example.com", "Vikram President", "president"),
			member(greenfield, lakeview, "purchasing@example.com", "Pooja Buyer", "purchasing_manager"),
			member(greenfield, lakeview, "hr@example.com", "Harish Office", "hr_manager"),
			member(greenfield, palm, "palm.admin@example.com", "Priya Admin", "society_admin"),
			member(greenfield, palm, "palm.office@example.com", "Omar Office", "society_admin"),
			member(greenfield, palm, "palm.supervisor@example.com", "Selvi Supervisor", "security_supervisor"),
			member(greenfield, palm, "palm.treasurer@example.com", "Pavan Treasurer", "treasurer"),
			member(greenfield, palm, "palm.secretary@example.com", "Sudha Secretary", "secretary"),
			member(greenfield, palm, "palm.resident@example.com", "Tanvi Tenant"),
			member(willow, willowSociety, "willow.admin@example.com", "Wahida Admin", "society_admin"),
			member(willow, willowSociety, "willow.office@example.com", "Wanda Office", "society_admin"),
			member(willow, willowSociety, "willow.treasurer@example.com", "Wim Treasurer", "treasurer"),
			member(sunrise, sunriseSociety, "sunrise.admin@example.com", "Sunil Admin", "society_admin"),
		); err != nil {
			return err
		}
		if err := customers(ctx, q, members, staff, tenant, society, member, &people); err != nil {
			return err
		}
		if err := register(ctx, q, greenfield, lakeview, palm, &people); err != nil {
			return err
		}
		palmGates, err := q.ListGates(ctx, palm)
		if err != nil {
			return err
		}
		for _, g := range palmGates {
			in := authorization.NewMember{Email: "palm.guard@example.com", DisplayName: "Girish Guard", Roles: []string{"gate_guard"}, GateID: &g.ID}
			if g.Name == palmDesk {
				in.Email, in.DisplayName = "palm.desk@example.com", "Divya Desk"
			}
			if _, err := members.AddMemberTx(ctx, q, staff, greenfield, palm, in); err != nil {
				return err
			}
			u, err := q.GetUserByEmail(ctx, in.Email)
			if err != nil {
				return err
			}
			people = append(people, u.ID)
		}
		var gates []uuid.UUID
		for _, name := range []string{"Main gate", "Back gate", "North gate"} {
			id, err := q.CreateGate(ctx, dbgen.CreateGateParams{TenantID: greenfield, SocietyID: lakeview, Name: name})
			if err != nil {
				return err
			}
			gates = append(gates, id)
		}
		ids, err := teams(ctx, q, greenfield, lakeview)
		if err != nil {
			return err
		}
		admin, err := q.GetUserByEmail(ctx, "lakeview.admin@example.com")
		if err != nil {
			return err
		}
		clubs := map[string]uuid.UUID{}
		for name, about := range map[string]string{lakeClub: "Tennis, swimming and a terrace restaurant by the lake.", artsClub: "Painting, music and a reading room. Everyone is welcome."} {
			c, err := q.CreateClub(ctx, dbgen.CreateClubParams{
				TenantID: greenfield, SocietyID: lakeview, Name: name, Description: &about, AcceptsOutsiders: name == artsClub, CreatedBy: admin.ID,
			})
			if err != nil {
				return err
			}
			clubs[name] = c.ID
		}
		worker := func(email, name, role string, gate, team *uuid.UUID, club ...uuid.UUID) error {
			in := authorization.NewMember{Email: email, DisplayName: name, Roles: []string{role}, GateID: gate, DepartmentID: team}
			if len(club) > 0 {
				in.ClubID = &club[0]
			}
			_, err := members.AddMemberTx(ctx, q, staff, greenfield, lakeview, in)
			if err != nil {
				return err
			}
			u, err := q.GetUserByEmail(ctx, email)
			people = append(people, u.ID)
			return err
		}
		if err := errors.Join(
			worker("supervisor@example.com", "Sunita Supervisor", "security_supervisor", nil, nil),
			worker("guard@example.com", "Gopal Guard", "gate_guard", &gates[0], nil),
			worker("guard.back@example.com", "Bina Guard", "gate_guard", &gates[1], nil),
			worker("guard.north@example.com", "Nitin Guard", "gate_guard", &gates[2], nil),
			worker("maintenance@example.com", "Manoj Maintenance", "maintenance_manager", nil, nil),
			worker("plumbing@example.com", "Bala Supervisor", "maintenance_supervisor", nil, ptr(ids["Plumbing"])),
			worker("electrical@example.com", "Esha Supervisor", "maintenance_supervisor", nil, ptr(ids["Electrical"])),
			worker("technician@example.com", "Tarun Technician", "technician", nil, ptr(ids["Plumbing"])),
			worker("club.manager@example.com", "Kavya Manager", "club_manager", nil, nil, clubs[lakeClub]),
			worker("club.desk@example.com", "Dev Desk", "club_receptionist", nil, nil, clubs[lakeClub]),
			worker("club.waiter@example.com", "Wilma Waiter", "club_restaurant", nil, nil, clubs[lakeClub]),
			worker("club.accountant@example.com", "Karan Accountant", "club_accountant", nil, nil, clubs[lakeClub]),
			worker("arts.manager@example.com", "Amrita Manager", "club_manager", nil, nil, clubs[artsClub]),
		); err != nil {
			return err
		}
		if err := errors.Join(gatehouse(ctx, q, greenfield, lakeview, gates[0]), machines(ctx, q, greenfield, lakeview, gates[2], admin.ID), workshop(ctx, q, greenfield, lakeview, ids)); err != nil {
			return err
		}
		for _, id := range people {
			if err := errors.Join(q.SetPassword(ctx, dbgen.SetPasswordParams{UserID: id, PasswordHash: hash}), q.ActivateUser(ctx, id)); err != nil {
				return err
			}
		}
		return nil
	})
	if database.IsUniqueViolation(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := plans(ctx, db); err != nil {
		return err
	}
	if err := accounts(ctx, db); err != nil {
		return err
	}
	if err := places(ctx, db); err != nil {
		return err
	}
	if err := works(ctx, db); err != nil {
		return err
	}
	if err := neighbours(ctx, db); err != nil {
		return err
	}
	if err := polls(ctx, db); err != nil {
		return err
	}
	if err := clubhouse(ctx, db); err != nil {
		return err
	}
	if err := purchasing(ctx, db, members, hash); err != nil {
		return err
	}
	if err := staff(ctx, db, members, hash); err != nil {
		return err
	}
	return library(ctx, db, files)
}
