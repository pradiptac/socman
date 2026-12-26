package devseed

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/approval"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/database"
)

// seeder writes one society's records and remembers the first error, so that the data below reads as a
// list.
type seeder struct {
	ctx             context.Context //nolint:containedctx // Lives as long as one call of register.
	q               *dbgen.Queries
	by              *authorization.Principal
	tenant, society uuid.UUID
	err             error
}

func did[T any](s *seeder, v T, err error) T {
	if s.err == nil {
		s.err = err
	}
	return v
}

func on(year int, month time.Month, day int) pgtype.Date {
	return pgtype.Date{Time: time.Date(year, month, day, 0, 0, 0, 0, time.UTC), Valid: true}
}

var never pgtype.Date

func ptr[T any](v T) *T { return &v }

// building adds three floors with four units each: A-101 to A-304.
func (s *seeder) building(code, name string) map[string]uuid.UUID {
	units := map[string]uuid.UUID{}
	b, err := s.q.CreateBuilding(s.ctx, dbgen.CreateBuildingParams{TenantID: s.tenant, SocietyID: s.society, Code: code, Name: name})
	did(s, b, err)
	for number := range int32(3) {
		if s.err != nil {
			return units
		}
		floor, err := s.q.EnsureFloor(s.ctx, dbgen.EnsureFloorParams{TenantID: s.tenant, SocietyID: s.society, BuildingID: b.ID, FloorNumber: number + 1})
		did(s, floor, err)
		for i := range 4 {
			unit := fmt.Sprintf("%s-%d%02d", code, number+1, i+1)
			id, err := s.q.CreateUnit(s.ctx, dbgen.CreateUnitParams{
				TenantID: s.tenant, SocietyID: s.society, BuildingID: b.ID, FloorID: &floor, Code: unit, UnitType: "apartment", AreaSqM: ptr(82.5),
			})
			units[unit] = did(s, id, err)
		}
	}
	return units
}

func (s *seeder) resident(kind, name string, email *string, login *uuid.UUID) uuid.UUID {
	r, err := s.q.CreateResident(s.ctx, dbgen.CreateResidentParams{
		TenantID: s.tenant, SocietyID: s.society, Kind: kind, DisplayName: name, Email: email, Phone: ptr("+91 98000 00000"), CreatedBy: &s.by.UserID,
	})
	did(s, r, err)
	if login != nil && s.err == nil {
		s.err = s.q.SetResidentLogin(s.ctx, dbgen.SetResidentLoginParams{UserID: login, ID: r.ID})
	}
	return r.ID
}

func (s *seeder) owns(unit uuid.UUID, unitCode string, resident uuid.UUID, share int32, from, until pgtype.Date, verified bool) {
	id, err := s.q.CreateOwnership(s.ctx, dbgen.CreateOwnershipParams{
		TenantID: s.tenant, SocietyID: s.society, UnitID: unit, ResidentID: resident, ShareBasisPoints: &share,
		ValidFrom: from, ValidUntil: until, CreatedBy: s.by.UserID,
	})
	did(s, id, err)
	if s.err != nil {
		return
	}
	subject := approval.Subject{
		Kind: approval.Ownership, ID: id, TenantID: s.tenant, SocietyID: s.society, Summary: "Ownership of " + unitCode,
		Permission: authorization.OwnershipVerify, SelfDecision: true, Path: "/units/" + unit.String(),
	}
	s.err = approval.Open(s.ctx, s.q, s.by, subject)
	if s.err != nil || !verified {
		return
	}
	_, err = approval.Close(s.ctx, s.q, s.by, subject, approval.Approved, nil)
	did(s, id, err)
	n, err := s.q.SetOwnershipVerification(s.ctx, dbgen.SetOwnershipVerificationParams{Status: "verified", ID: id, FromStatuses: []string{"pending"}})
	did(s, n, err)
}

type housemate struct {
	resident     uuid.UUID
	relationship string
}

func (s *seeder) lives(unit uuid.UUID, kind string, from, until pgtype.Date, people ...housemate) {
	oc, err := s.q.CreateOccupancy(s.ctx, dbgen.CreateOccupancyParams{
		TenantID: s.tenant, SocietyID: s.society, UnitID: unit, OccupancyType: kind, ValidFrom: from, ValidUntil: until, CreatedBy: s.by.UserID,
	})
	did(s, oc, err)
	for _, p := range people {
		if s.err != nil {
			return
		}
		id, err := s.q.CreateHouseholdMember(s.ctx, dbgen.CreateHouseholdMemberParams{
			TenantID: s.tenant, SocietyID: s.society, OccupancyID: oc.ID, ResidentID: p.resident, Relationship: p.relationship,
			ValidFrom: from, ValidUntil: until, CreatedBy: s.by.UserID,
		})
		did(s, id, err)
	}
}

func (s *seeder) notice(category, title, body string, acknowledge, publish bool) {
	id, err := s.q.CreateNotice(s.ctx, dbgen.CreateNoticeParams{
		Audience: "everyone",
		TenantID: s.tenant, SocietyID: s.society, Category: category, Title: title, Body: body, NeedsAcknowledgement: acknowledge, CreatedBy: s.by.UserID,
	})
	did(s, id, err)
	if publish && s.err == nil {
		n, err := s.q.PublishNotice(s.ctx, dbgen.PublishNoticeParams{PublishedBy: s.by.UserID, ID: id})
		if did(s, n, err); s.err != nil {
			return
		}
		s.err = notification.Announce(s.ctx, s.q, s.tenant, notification.Announcement{
			SocietyID: s.society, Topic: notification.Notices, Title: "New notice: " + title, Path: "/notices/" + id.String(),
			SubjectType: notification.SubjectNotice, SubjectID: id, AlwaysEmail: acknowledge,
			Permission: authorization.NoticeView, Except: s.by.UserID,
		})
	}
}

func (s *seeder) vehicle(resident, unit uuid.UUID, kind string, plate, description *string) {
	id, err := s.q.CreateVehicle(s.ctx, dbgen.CreateVehicleParams{
		TenantID: s.tenant, SocietyID: s.society, ResidentID: resident, UnitID: unit, Kind: kind, Registration: plate, Description: description, CreatedBy: s.by.UserID,
	})
	did(s, id, err)
}

func (s *seeder) shares(resident uuid.UUID, purposes ...string) {
	did(s, 0, s.q.GrantConsents(s.ctx, dbgen.GrantConsentsParams{TenantID: s.tenant, SocietyID: s.society, ResidentID: resident, Purposes: purposes}))
}

// The second society has a gate at the road and a desk at the door of its building.
const palmGate, palmDesk = "Palm gate", "Palm Court desk"

// register fills two societies with units, people and a little history.
func register(ctx context.Context, q *dbgen.Queries, tenant, lakeview, palm uuid.UUID, people *[]uuid.UUID) error {
	login := func(email, name string) (*uuid.UUID, error) {
		u, err := q.GetUserByEmail(ctx, email)
		if database.IsNoRows(err) {
			created, err := q.InsertUserIfNew(ctx, dbgen.InsertUserIfNewParams{DisplayName: name, Email: email})
			*people = append(*people, created.ID)
			return &created.ID, err
		}
		return &u.ID, err
	}
	rohan, err := login("resident@example.com", "Rohan Resident")
	if err != nil {
		return err
	}
	olivia, err := login("owner@example.com", "Omana Owner")
	if err != nil {
		return err
	}
	tara, err := login("treasurer@example.com", "")
	if err != nil {
		return err
	}
	prem, err := login("president@example.com", "")
	if err != nil {
		return err
	}
	sara, err := login("secretary@example.com", "")
	if err != nil {
		return err
	}
	hema, err := login("host@example.com", "Hema Host")
	if err != nil {
		return err
	}
	author, err := login("lakeview.admin@example.com", "")
	if err != nil {
		return err
	}

	s := &seeder{ctx: ctx, q: q, by: &authorization.Principal{UserID: *author, TenantID: tenant}, tenant: tenant, society: lakeview}
	units := s.building("A", "Aster")
	for code, id := range s.building("B", "Banyan") {
		units[code] = id
	}
	residentRohan := s.resident("person", "Rohan Resident", ptr("resident@example.com"), rohan)
	ira := s.resident("person", "Ira Resident", nil, nil)
	owner := s.resident("person", "Omana Owner", ptr("owner@example.com"), olivia)
	coOwner := s.resident("person", "Oscar Owner", nil, nil)
	former := s.resident("person", "Farid Former", nil, nil)
	treasurer := s.resident("person", "Tara Treasurer", ptr("treasurer@example.com"), tara)
	president := s.resident("person", "Prem President", ptr("president@example.com"), prem)
	secretary := s.resident("person", "Sara Secretary", ptr("secretary@example.com"), sara)
	host := s.resident("person", "Hema Host", ptr("host@example.com"), hema)
	firm := s.resident("organisation", "Bright Homes LLP", ptr("office@brighthomes.example.com"), nil)

	s.owns(units["A-101"], "A-101", former, 10000, on(2016, 4, 1), on(2021, 7, 1), true)
	s.owns(units["A-101"], "A-101", owner, 6000, on(2021, 7, 1), never, true)
	s.owns(units["A-101"], "A-101", coOwner, 4000, on(2021, 7, 1), never, true)
	s.lives(units["A-101"], "owner_occupied", on(2016, 4, 1), on(2021, 7, 1), housemate{former, "primary"})
	s.lives(units["A-101"], "rented", on(2023, 9, 1), never, housemate{residentRohan, "primary"}, housemate{ira, "spouse"})
	s.owns(units["A-102"], "A-102", treasurer, 10000, on(2018, 1, 15), never, true)
	s.lives(units["A-102"], "owner_occupied", on(2018, 1, 15), never, housemate{treasurer, "primary"})
	s.owns(units["A-103"], "A-103", president, 10000, on(2017, 3, 1), never, true)
	s.lives(units["A-103"], "owner_occupied", on(2017, 3, 1), never, housemate{president, "primary"})
	s.owns(units["A-201"], "A-201", secretary, 10000, on(2019, 6, 1), never, true)
	s.lives(units["A-201"], "owner_occupied", on(2019, 6, 1), never, housemate{secretary, "primary"})
	s.owns(units["B-201"], "B-201", host, 10000, on(2020, 9, 1), never, true)
	s.lives(units["B-201"], "owner_occupied", on(2020, 9, 1), never, housemate{host, "primary"})
	s.owns(units["B-101"], "B-101", firm, 10000, on(2024, 2, 1), never, false)
	if s.err != nil {
		return s.err
	}

	s.vehicle(residentRohan, units["A-101"], "car", ptr("KA01AB1234"), ptr("Blue hatchback"))
	s.vehicle(ira, units["A-101"], "bicycle", nil, ptr("Red, with a basket"))
	s.vehicle(treasurer, units["A-102"], "motorcycle", ptr("KA05XY77"), nil)
	contact, err := q.CreateEmergencyContact(ctx, dbgen.CreateEmergencyContactParams{
		TenantID: tenant, SocietyID: lakeview, ResidentID: residentRohan, Name: "Reena Relative", Relationship: ptr("Sister"), Phone: "+91 98000 11111",
	})
	did(s, contact, err)
	s.shares(treasurer, "directory", "directory_email")
	s.shares(president, "directory", "directory_phone", "directory_email")
	s.shares(owner, "directory")
	if s.err != nil {
		return s.err
	}

	committee, err := q.CreateCommittee(ctx, dbgen.CreateCommitteeParams{TenantID: tenant, SocietyID: lakeview, Name: "Managing committee", Purpose: ptr("Runs the society between general meetings.")})
	did(s, committee, err)
	for _, term := range []struct {
		resident    uuid.UUID
		position    string
		from, until pgtype.Date
	}{
		{former, "president", on(2018, 4, 1), on(2021, 4, 1)},
		{president, "president", on(2021, 4, 1), never},
		{secretary, "secretary", on(2021, 4, 1), never},
		{treasurer, "treasurer", on(2021, 4, 1), never},
	} {
		if s.err != nil {
			return s.err
		}
		id, err := q.CreateCommitteeMember(ctx, dbgen.CreateCommitteeMemberParams{
			TenantID: tenant, SocietyID: lakeview, CommitteeID: committee.ID, ResidentID: term.resident, Position: term.position,
			ValidFrom: term.from, ValidUntil: term.until, CreatedBy: *author,
		})
		did(s, id, err)
	}
	meeting, err := q.CreateMeeting(ctx, dbgen.CreateMeetingParams{
		TenantID: tenant, SocietyID: lakeview, Kind: "general", Title: "Annual general meeting", Venue: ptr("Clubhouse"),
		StartsAt: time.Now().AddDate(0, -2, 0), CreatedBy: *author,
	})
	if did(s, meeting, err); s.err != nil {
		return s.err
	}
	if err := q.AddAgenda(ctx, dbgen.AddAgendaParams{TenantID: tenant, SocietyID: lakeview, MeetingID: meeting, Titles: []string{"Accounts of last year", "Repainting the towers"}}); err != nil {
		return err
	}
	if err := q.MarkMeetingHeld(ctx, meeting); err != nil {
		return err
	}
	if _, err := q.AddMinutes(ctx, dbgen.AddMinutesParams{
		TenantID: tenant, SocietyID: lakeview, MeetingID: meeting, RecordedBy: *author,
		Body: "The accounts were adopted. Members asked the committee to get three quotes for repainting.",
	}); err != nil {
		return err
	}
	next, err := q.CreateMeeting(ctx, dbgen.CreateMeetingParams{
		TenantID: tenant, SocietyID: lakeview, Kind: "general", Title: "Repainting: choosing a quote", Venue: ptr("Clubhouse"),
		StartsAt: time.Now().Truncate(time.Hour).AddDate(0, 0, 10), CreatedBy: *author,
	})
	did(s, next, err)
	s.notice("maintenance", "Water off on Tuesday morning", "The tank is cleaned on Tuesday from 9 to 12. Please store water the evening before.", true, true)
	s.notice("event", "Harvest lunch in the clubhouse", "Everyone is welcome on Sunday at one. Tell the office how many of you are coming.", false, true)

	// Rohan owns a flat in the other society, so they have two workspaces.
	s.society = palm
	admin, err := login("palm.admin@example.com", "")
	if err != nil {
		return err
	}
	s.by = &authorization.Principal{UserID: *admin, TenantID: tenant}
	palms := s.building("P", "Palm Court")
	s.owns(palms["P-101"], "P-101", s.resident("person", "Rohan Resident", ptr("resident@example.com"), rohan), 10000, on(2020, 2, 1), never, true)
	tanvi, err := login("palm.resident@example.com", "")
	if err != nil {
		return err
	}
	s.lives(palms["P-202"], "rented", on(2024, 6, 1), never, housemate{s.resident("person", "Tanvi Tenant", ptr("palm.resident@example.com"), tanvi), "primary"})
	harini, err := login("palm.host@example.com", "Harini Host")
	if err != nil {
		return err
	}
	family := s.resident("person", "Harini Host", ptr("palm.host@example.com"), harini)
	s.owns(palms["P-102"], "P-102", family, 10000, on(2021, 5, 1), never, true)
	s.lives(palms["P-102"], "owner_occupied", on(2021, 5, 1), never, housemate{family, "primary"})
	s.vehicle(family, palms["P-102"], "car", ptr("KA03MN4567"), ptr("White, five doors"))
	for i, label := range []string{"P1", "P2", "V1", "V2"} {
		if s.err != nil {
			return s.err
		}
		id, err := q.AddParkingPlace(ctx, dbgen.AddParkingPlaceParams{TenantID: tenant, SocietyID: palm, Label: label, ForVisitors: i > 1, CreatedBy: *admin})
		did(s, id, err)
	}
	if s.err != nil {
		return s.err
	}
	home, err := q.GetUnit(ctx, palms["P-102"])
	if err != nil {
		return err
	}
	for name, building := range map[string]*uuid.UUID{palmGate: nil, palmDesk: &home.BuildingID} {
		id, err := q.CreateGate(ctx, dbgen.CreateGateParams{TenantID: tenant, SocietyID: palm, Name: name, BuildingID: building})
		did(s, id, err)
	}
	return s.err
}
