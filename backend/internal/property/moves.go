package property

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/approval"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/resident"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// Kinds of request: a whole household moves in or out, or one person joins or leaves it.
const (
	moveInKind  = "move_in"
	moveOutKind = "move_out"
	joinKind    = "join"
	leaveKind   = "leave"
)

var kindWords = map[string]string{
	moveInKind: "Move-in", moveOutKind: "Move-out", joinKind: "New person in the household", leaveKind: "Person leaves the household",
}

type MoveRequestListItem struct {
	ID          uuid.UUID   `json:"id"`
	Kind        string      `json:"kind"`
	UnitID      uuid.UUID   `json:"unit_id"`
	UnitCode    string      `json:"unit_code"`
	PlannedOn   pgtype.Date `json:"planned_on"`
	Status      string      `json:"status"`
	RequestedBy string      `json:"requested_by"`
	RequestedAt time.Time   `json:"requested_at"`
}

// MoveRequests lists what residents asked for, newest first. A resident gets their own requests.
func (s *Service) MoveRequests(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, c httpx.Cursor) (page httpx.PageOf[MoveRequestListItem], err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		here := tenancy.At(society)
		var onlyFor *uuid.UUID
		if !p.Holds(authorization.MoveRequestView, here) {
			here.Owners = []uuid.UUID{p.UserID}
			if err := p.Require(authorization.MoveRequestView, here); err != nil {
				return err
			}
			onlyFor = &p.UserID
		}
		rows, err := q.ListMoveRequests(ctx, dbgen.ListMoveRequestsParams{SocietyID: societyID, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, OnlyFor: onlyFor, RowLimit: c.Fetch()})
		page = httpx.NewPage(rows, c,
			func(r dbgen.ListMoveRequestsRow) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
			func(r dbgen.ListMoveRequestsRow) MoveRequestListItem {
				return MoveRequestListItem{r.ID, r.Kind, r.UnitID, r.UnitCode, r.PlannedOn, r.Status, r.RequestedByName, r.CreatedAt}
			})
		return err
	})
	return page, err
}

type MoveRequestPerson struct {
	ID uuid.UUID `json:"id"`
	// ResidentID is null for someone who is not on the register yet.
	ResidentID   *uuid.UUID `json:"resident_id"`
	DisplayName  string     `json:"display_name"`
	Email        *string    `json:"email"`
	Phone        *string    `json:"phone"`
	Relationship string     `json:"relationship"`
}

type MoveRequest struct {
	MoveRequestListItem
	OccupancyType *string             `json:"occupancy_type"`
	Note          *string             `json:"note"`
	People        []MoveRequestPerson `json:"people"`
	Decisions     []approval.Decision `json:"decisions"`
	CanWithdraw   bool                `json:"can_withdraw"`
	CanDecide     bool                `json:"can_decide"`
}

func (s *Service) MoveRequest(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out MoveRequest, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		m, at, err := loadMoveRequest(ctx, q, p, id, authorization.MoveRequestView)
		if err != nil {
			return err
		}
		people, err := q.ListMoveRequestPeople(ctx, id)
		if err != nil {
			return err
		}
		decisions, err := approval.History(ctx, q, p, approval.MoveRequest, id)
		waiting := m.Status == approval.Pending
		out = MoveRequest{
			MoveRequestListItem: MoveRequestListItem{m.ID, m.Kind, m.UnitID, m.UnitCode, m.PlannedOn, m.Status, m.RequestedByName, m.CreatedAt},
			OccupancyType:       m.OccupancyType, Note: m.Note, Decisions: decisions,
			People: httpx.Convert(people, func(r dbgen.PropertyMoveRequestPerson) MoveRequestPerson {
				return MoveRequestPerson{r.ID, r.ResidentID, r.DisplayName, r.Email, r.Phone, r.Relationship}
			}),
			CanWithdraw: waiting && p.Holds(authorization.MoveRequestCreate, at),
			CanDecide:   waiting && p.Holds(authorization.MoveRequestDecide, at),
		}
		return err
	})
	return out, err
}

type RequestedPerson struct {
	// Self stands for the person who asks. Their name and contact details come from the register.
	Self         bool    `json:"self"`
	DisplayName  string  `json:"display_name"`
	Email        *string `json:"email"`
	Phone        *string `json:"phone"`
	Relationship string  `json:"relationship"`
}

type NewMoveRequest struct {
	Kind      string      `json:"kind"`
	PlannedOn pgtype.Date `json:"planned_on"`
	// OccupancyType and more than one person belong to a move-in, HouseholdMemberID to someone who leaves.
	OccupancyType     *string           `json:"occupancy_type"`
	People            []RequestedPerson `json:"people"`
	HouseholdMemberID *uuid.UUID        `json:"household_member_id"`
	Note              *string           `json:"note"`
}

func (in *NewMoveRequest) check() error {
	var v validate.Validator
	v.OneOf("kind", in.Kind, moveInKind, moveOutKind, joinKind, leaveKind)
	v.Date("planned_on", in.PlannedOn)
	in.Note = validate.Clean(in.Note)
	v.Optional("note", in.Note, 1000)
	v.Check((in.HouseholdMemberID != nil) == (in.Kind == leaveKind), "household_member_id", "Choose who leaves, and nobody for any other request.")
	if in.Kind == moveInKind {
		v.Check(in.OccupancyType != nil && slices.Contains(occupancyTypes, *in.OccupancyType), "occupancy_type", "Choose how the unit will be used.")
	} else {
		v.Check(in.OccupancyType == nil, "occupancy_type", "Leave this out.")
	}
	primaries, selves := 0, 0
	for i := range in.People {
		person := &in.People[i]
		person.DisplayName, person.Email, person.Phone = strings.TrimSpace(person.DisplayName), validate.Clean(person.Email), validate.Clean(person.Phone)
		v.OneOf("people.relationship", person.Relationship, relationships...)
		if person.Relationship == "primary" {
			primaries++
		}
		if person.Self {
			selves++
			continue
		}
		v.Text("people.display_name", person.DisplayName, 120)
		v.Optional("people.phone", person.Phone, 30)
		if person.Email != nil {
			v.Email("people.email", *person.Email)
		}
	}
	switch in.Kind {
	case moveInKind:
		v.Check(len(in.People) <= maxHousehold, "people", "Add at most 30 people at once.")
		v.Check(primaries == 1, "people", "Choose exactly one main contact.")
		v.Check(selves <= 1, "people", "Add yourself only once.")
	case joinKind:
		v.Check(len(in.People) == 1 && selves == 0, "people", "Name the one person who joins.")
		v.Check(primaries == 0, "people", "The household already has a main contact.")
	default:
		v.Check(len(in.People) == 0, "people", "Leave this out.")
	}
	return v.Err()
}

// RequestMove asks the office to record a change of a household. Owners announce who moves in; whoever
// lives in the unit asks about their own household; both can say that it moves out.
func (s *Service) RequestMove(ctx context.Context, p *authorization.Principal, unitID uuid.UUID, in NewMoveRequest, key string) (id uuid.UUID, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		u, _, err := loadUnit(ctx, q, p, unitID, authorization.MoveRequestCreate)
		if err != nil {
			return err
		}
		if err := in.check(); err != nil {
			return err
		}
		id, err = idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: "property.move_request.create", TenantID: &p.TenantID, ActorID: p.UserID, Input: []any{unitID, in}},
			func() (uuid.UUID, error) { return requestMove(ctx, q, p, u, in) })
		return err
	})
	return id, err
}

func requestMove(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, u dbgen.GetUnitRow, in NewMoveRequest) (uuid.UUID, error) {
	logins, err := q.ListUnitLogins(ctx, u.ID)
	if err != nil {
		return uuid.Nil, err
	}
	is := func(relation string) bool {
		return slices.ContainsFunc(logins, func(l dbgen.ListUnitLoginsRow) bool {
			return l.UserID != nil && *l.UserID == p.UserID && l.Relation == relation
		})
	}
	var v validate.Validator
	v.Check(in.Kind != moveInKind || is("owner"), "kind", "Only an owner of the unit can announce who moves in.")
	v.Check(in.Kind != joinKind && in.Kind != leaveKind || is("occupant"), "kind", "Only someone who lives in the unit can ask this.")
	if err := v.Err(); err != nil {
		return uuid.Nil, err
	}
	self, err := q.GetResidentOfLogin(ctx, dbgen.GetResidentOfLoginParams{SocietyID: u.SocietyID, UserID: p.UserID})
	if err != nil {
		return uuid.Nil, err
	}

	row := dbgen.CreateMoveRequestParams{
		TenantID: u.TenantID, SocietyID: u.SocietyID, UnitID: u.ID, Kind: in.Kind, PlannedOn: in.PlannedOn,
		OccupancyType: in.OccupancyType, Note: in.Note, RequestedBy: p.UserID,
	}
	var people []dbgen.AddMoveRequestPersonParams
	for _, person := range in.People {
		add := dbgen.AddMoveRequestPersonParams{DisplayName: person.DisplayName, Email: person.Email, Phone: person.Phone, Relationship: person.Relationship}
		if person.Self {
			add.ResidentID, add.DisplayName, add.Email, add.Phone = &self.ID, self.DisplayName, nil, nil
		}
		people = append(people, add)
	}
	if in.Kind != moveInKind {
		oc, members, err := household(ctx, q, u)
		if err != nil {
			return uuid.Nil, err
		}
		row.OccupancyID = &oc
		if in.Kind == leaveKind {
			i := slices.IndexFunc(members, func(m dbgen.ListUnitHouseholdRow) bool { return m.ID == *in.HouseholdMemberID })
			if i < 0 {
				return uuid.Nil, apperr.Invalid(apperr.Detail{Field: "household_member_id", Message: "Choose someone who lives here now."})
			}
			row.HouseholdMemberID = in.HouseholdMemberID
			people = append(people, dbgen.AddMoveRequestPersonParams{ResidentID: &members[i].ResidentID, DisplayName: members[i].DisplayName, Relationship: members[i].Relationship})
		}
	}

	id, err := q.CreateMoveRequest(ctx, row)
	if database.Violated(err) == "move_requests_one_open" {
		return id, apperr.Conflict("ALREADY_WAITING", "You already asked this, and the office has not decided yet.")
	}
	if err != nil {
		return id, err
	}
	for _, person := range people {
		person.TenantID, person.SocietyID, person.MoveRequestID = u.TenantID, u.SocietyID, id
		if err := q.AddMoveRequestPerson(ctx, person); err != nil {
			return id, err
		}
	}
	m, err := q.GetMoveRequest(ctx, id)
	if err != nil {
		return id, err
	}
	if err := approval.Open(ctx, q, p, moveSubject(m)); err != nil {
		return id, err
	}
	return id, recordMove(ctx, q, p, "property.move_request.create", m, map[string]any{"on": day(in.PlannedOn), "people": len(people)})
}

// household returns today's occupancy of a unit and the people who live there now.
func household(ctx context.Context, q *dbgen.Queries, u dbgen.GetUnitRow) (uuid.UUID, []dbgen.ListUnitHouseholdRow, error) {
	today, err := q.SocietyToday(ctx, u.SocietyID)
	if err != nil {
		return uuid.Nil, nil, err
	}
	occupancies, err := q.ListOccupancies(ctx, u.ID)
	if err != nil {
		return uuid.Nil, nil, err
	}
	i := slices.IndexFunc(occupancies, func(oc dbgen.PropertyOccupancy) bool { return current(oc.ValidFrom, oc.ValidUntil, today) })
	if i < 0 {
		return uuid.Nil, nil, apperr.Conflict("VACANT", "Nobody is recorded as living in this unit.")
	}
	members, err := q.ListUnitHousehold(ctx, u.ID)
	return occupancies[i].ID, slices.DeleteFunc(members, func(m dbgen.ListUnitHouseholdRow) bool {
		return m.OccupancyID != occupancies[i].ID || !current(m.ValidFrom, m.ValidUntil, today)
	}), err
}

// Match says that a person in a request is already on the register.
type Match struct {
	PersonID   uuid.UUID `json:"person_id"`
	ResidentID uuid.UUID `json:"resident_id"`
}

type MoveApproval struct {
	Matches []Match `json:"matches"`
}

// ApproveMove makes the change that was asked for. People without a match are added to the register.
func (s *Service) ApproveMove(ctx context.Context, p *authorization.Principal, id uuid.UUID, in MoveApproval) error {
	return s.closeMove(ctx, p, id, authorization.MoveRequestDecide, approval.Approved, nil, func(q *dbgen.Queries, m dbgen.GetMoveRequestRow, people []dbgen.PropertyMoveRequestPerson) error {
		residents, err := register(ctx, q, p, m, people, in.Matches)
		if err != nil {
			return err
		}
		return apply(ctx, q, p, m, residents)
	})
}

// register finds or adds the people of a request on the register.
func register(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, m dbgen.GetMoveRequestRow, people []dbgen.PropertyMoveRequestPerson, matches []Match) ([]NewMember, error) {
	for _, match := range matches {
		if !slices.ContainsFunc(people, func(person dbgen.PropertyMoveRequestPerson) bool {
			return person.ID == match.PersonID && person.ResidentID == nil
		}) {
			return nil, apperr.Invalid(apperr.Detail{Field: "matches", Message: "Match only people of this request who are not on the register yet."})
		}
	}
	var out []NewMember
	for _, person := range people {
		id := person.ResidentID
		if id == nil {
			if i := slices.IndexFunc(matches, func(match Match) bool { return match.PersonID == person.ID }); i >= 0 {
				id = &matches[i].ResidentID
			}
		}
		if id == nil {
			added, err := resident.Add(ctx, q, p, m.SocietyID, resident.NewResident{
				Kind: "person", Details: resident.Details{DisplayName: person.DisplayName, Email: person.Email, Phone: person.Phone},
			})
			if err != nil {
				return nil, err
			}
			id = &added
		}
		out = append(out, NewMember{ResidentID: *id, Relationship: person.Relationship})
	}
	return out, nil
}

func apply(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, m dbgen.GetMoveRequestRow, people []NewMember) error {
	if m.Kind == moveInKind {
		u, err := q.GetUnit(ctx, m.UnitID)
		if err != nil {
			return err
		}
		_, err = moveIn(ctx, q, p, u, NewOccupancy{OccupancyType: *m.OccupancyType, ValidFrom: m.PlannedOn, Members: people})
		return err
	}
	today, err := q.SocietyToday(ctx, m.SocietyID)
	if err != nil {
		return err
	}
	if m.Kind == leaveKind {
		member, err := q.GetHouseholdMember(ctx, *m.HouseholdMemberID)
		if err != nil {
			return err
		}
		return leave(ctx, q, p, member, m.PlannedOn, today)
	}
	oc, err := q.GetOccupancy(ctx, *m.OccupancyID)
	if err != nil {
		return err
	}
	if m.Kind == moveOutKind {
		return moveOut(ctx, q, p, oc, m.PlannedOn, today)
	}
	_, err = join(ctx, q, p, oc, JoiningMember{NewMember: people[0], ValidFrom: m.PlannedOn}, today)
	return err
}

func (s *Service) RejectMove(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Reason) error {
	var v validate.Validator
	v.Text("reason", in.Reason, 500)
	return s.closeMove(ctx, p, id, authorization.MoveRequestDecide, approval.Rejected, &in.Reason, func(*dbgen.Queries, dbgen.GetMoveRequestRow, []dbgen.PropertyMoveRequestPerson) error {
		return v.Err()
	})
}

// WithdrawMove is for the person who asked.
func (s *Service) WithdrawMove(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.closeMove(ctx, p, id, authorization.MoveRequestCreate, approval.Withdrawn, nil, func(*dbgen.Queries, dbgen.GetMoveRequestRow, []dbgen.PropertyMoveRequestPerson) error {
		return nil
	})
}

// closeMove runs fn for a request that still waits, and records its outcome in the same transaction.
func (s *Service) closeMove(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission, outcome string, reason *string,
	fn func(*dbgen.Queries, dbgen.GetMoveRequestRow, []dbgen.PropertyMoveRequestPerson) error,
) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		m, _, err := loadMoveRequest(ctx, q, p, id, permission)
		if err != nil {
			return err
		}
		if _, err := q.LockUnit(ctx, m.UnitID); err != nil {
			return err
		}
		if n, err := q.CloseMoveRequest(ctx, dbgen.CloseMoveRequestParams{Status: outcome, ID: id}); err != nil {
			return err
		} else if n == 0 {
			return apperr.Conflict("NOT_WAITING", "This is not waiting for a decision.")
		}
		people, err := q.ListMoveRequestPeople(ctx, id)
		if err != nil {
			return err
		}
		if err := fn(q, m, people); err != nil {
			return err
		}
		for _, person := range people {
			if err := q.ForgetMoveRequestContact(ctx, person.ID); err != nil {
				return err
			}
		}
		own, err := approval.Close(ctx, q, p, moveSubject(m), outcome, reason)
		if err != nil {
			return err
		}
		action := map[string]string{approval.Approved: "approve", approval.Rejected: "reject", approval.Withdrawn: "withdraw"}[outcome]
		return recordMove(ctx, q, p, "property.move_request."+action, m, map[string]any{"requested_by_same_person": own})
	})
}

func loadMoveRequest(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetMoveRequestRow, authorization.Resource, error) {
	missing := apperr.NotFound("request")
	m, err := q.GetMoveRequest(ctx, id)
	if database.IsNoRows(err) || err == nil && p.SocietyID != uuid.Nil && p.SocietyID != m.SocietyID {
		return m, authorization.Resource{}, missing
	}
	if err != nil {
		return m, authorization.Resource{}, err
	}
	at := authorization.Resource{
		ID: m.ID, TenantID: m.TenantID, SocietyID: m.SocietyID, BuildingID: m.BuildingID, UnitID: m.UnitID,
		Owners: []uuid.UUID{m.RequestedBy},
	}
	if err := p.Require(authorization.MoveRequestView, at); err != nil {
		return m, at, missing
	}
	return m, at, p.Require(permission, at)
}

func moveSubject(m dbgen.GetMoveRequestRow) approval.Subject {
	return approval.Subject{
		Kind: approval.MoveRequest, ID: m.ID, TenantID: m.TenantID, SocietyID: m.SocietyID, Summary: kindWords[m.Kind] + ", " + m.UnitCode,
		Permission: authorization.MoveRequestDecide,
		// An administrator who lives here could record the change without asking, so this gives them nothing more.
		SelfDecision: true, Path: "/requests/" + m.ID.String(),
	}
}

func recordMove(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action string, m dbgen.GetMoveRequestRow, meta map[string]any) error {
	meta["kind"] = m.Kind
	return recordAt(ctx, q, p, action, "move_request", m.ID, m.SocietyID, m.UnitCode, meta)
}
