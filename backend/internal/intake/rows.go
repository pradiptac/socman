package intake

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/finance"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/sheet"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// overtaken explains a rule of the database that the check did not foresee: the register changed meanwhile.
func overtaken(err error) error {
	if database.Violated(err) != "" {
		return apperr.Conflict("CHANGED_MEANWHILE", "Someone changed the register at the same time. Check the file again.")
	}
	return err
}

// add sends many rows to the database at once.
func add[T any](rows []T, insert func(rows []byte) error) error {
	if len(rows) == 0 {
		return nil
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	return overtaken(insert(raw))
}

// inOrder runs steps until one fails.
func inOrder(steps ...func() error) error {
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

func same(text string) string { return strings.ToLower(strings.TrimSpace(text)) }

var unitColumns = []column{
	{name: "Building", also: []string{"Block", "Wing", "Tower"}, required: true},
	{name: "Unit", also: []string{"Flat", "Unit number", "Flat number", "Flat no"}, required: true},
	{name: "Floor"},
	{name: "Type", also: []string{"Unit type"}},
	{name: "Area sq m", also: []string{"Area (m²)", "Area m2"}},
	{name: "Area sq ft", also: []string{"Area", "Sq ft", "Area sqft"}},
}

const squareMetresPerSquareFoot = 0.09290304

type newBuilding struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type floorKey struct {
	Building uuid.UUID
	Number   int32
}

type newFloor struct {
	ID         uuid.UUID `json:"id"`
	BuildingID uuid.UUID `json:"building_id"`
	Number     int32     `json:"number"`
}

type newUnit struct {
	BuildingID uuid.UUID  `json:"building_id"`
	FloorID    *uuid.UUID `json:"floor_id"`
	Code       string     `json:"code"`
	UnitType   string     `json:"unit_type"`
	// Area is in hundredths of a square metre.
	Area *int64 `json:"area"`
}

func saveUnits(ctx context.Context, j *job) (func() error, error) {
	if err := j.q.LockUploads(ctx, j.society.ID); err != nil {
		return nil, err
	}
	today, err := j.q.SocietyToday(ctx, j.society.ID)
	if err != nil {
		return nil, err
	}
	known, err := j.units(ctx, today)
	if err != nil {
		return nil, err
	}
	listed, err := j.q.ListBuildings(ctx, j.society.ID)
	if err != nil {
		return nil, err
	}
	buildings := map[string]uuid.UUID{}
	for _, b := range listed {
		buildings[same(b.Name)] = b.ID
	}
	for _, b := range listed {
		buildings[same(b.Code)] = b.ID
	}
	have, err := j.q.ListFloorsOfSociety(ctx, j.society.ID)
	if err != nil {
		return nil, err
	}
	floors := map[floorKey]uuid.UUID{}
	for _, f := range have {
		floors[floorKey{f.BuildingID, f.FloorNumber}] = f.ID
	}

	var units []newUnit
	var newBuildings []newBuilding
	var newFloors []newFloor
	seen := map[string]int{}
	for _, r := range j.rows {
		u := newUnit{Code: j.text(r, "Unit", 30, true)}
		if building := j.text(r, "Building", 120, true); building != "" {
			id, ok := buildings[same(building)]
			if !ok {
				if j.text(r, "Building", 20, true) == "" {
					continue
				}
				id = uuid.New()
				buildings[same(building)] = id
				newBuildings = append(newBuildings, newBuilding{id, building})
			}
			u.BuildingID = id
		}
		u.UnitType = j.choice(r, "Type", []string{"apartment", "house", "shop", "office", "other"},
			map[string]string{"flat": "apartment", "villa": "house", "row house": "house", "bungalow": "house"})
		if number, ok := j.floor(r); ok && u.BuildingID != uuid.Nil {
			key := floorKey{u.BuildingID, number}
			id, there := floors[key]
			if !there {
				id = uuid.New()
				floors[key] = id
				newFloors = append(newFloors, newFloor{id, u.BuildingID, number})
			}
			u.FloorID = &id
		}
		u.Area = j.area(r)
		if u.Code == "" {
			continue
		}
		if _, there := known[same(u.Code)]; there {
			j.wrong(r.number, "Unit", u.Code+" is in the register already. Delete this row.")
		} else if first, twice := seen[same(u.Code)]; twice {
			j.wrong(r.number, "Unit", fmt.Sprintf("%s is in row %d too. Each unit needs its own number.", u.Code, first))
		}
		seen[same(u.Code)] = r.number
		units = append(units, u)
	}
	j.Brings.Buildings, j.Brings.Units = len(newBuildings), len(units)
	at := j.society
	return func() error {
		return inOrder(
			func() error {
				return add(newBuildings, func(rows []byte) error {
					return j.q.UploadBuildings(ctx, dbgen.UploadBuildingsParams{TenantID: at.TenantID, SocietyID: at.ID, Rows: rows})
				})
			},
			func() error {
				return add(newFloors, func(rows []byte) error {
					return j.q.UploadFloors(ctx, dbgen.UploadFloorsParams{TenantID: at.TenantID, SocietyID: at.ID, Rows: rows})
				})
			},
			func() error {
				return add(units, func(rows []byte) error {
					return j.q.UploadUnits(ctx, dbgen.UploadUnitsParams{TenantID: at.TenantID, SocietyID: at.ID, Rows: rows})
				})
			},
		)
	}, nil
}

func (s *table) floor(r row) (int32, bool) {
	switch same(r.cells["Floor"]) {
	case "":
		return 0, false
	case "g", "gf", "ground", "ground floor":
		return 0, true
	}
	n, ok := s.number(r, "Floor")
	if ok && (n%100 != 0 || n < -1000 || n > 20_000) {
		s.wrong(r.number, "Floor", "Write a floor from -10 to 200. The ground floor is 0.")
		return 0, false
	}
	return int32(n / 100), ok //nolint:gosec // Within the limits above.
}

func (s *table) area(r row) *int64 {
	metres, ok := s.number(r, "Area sq m")
	feet, inFeet := s.number(r, "Area sq ft")
	name := "Area sq m"
	switch {
	case ok && inFeet:
		s.wrong(r.number, name, "Give the area once, in square metres or in square feet.")
		return nil
	case inFeet:
		name, metres = "Area sq ft", int64(math.Round(float64(feet)*squareMetresPerSquareFoot))
	case !ok:
		return nil
	}
	if metres < 1 || metres > 100_000_000 {
		s.wrong(r.number, name, "This area is not possible. Leave it empty if it is not known.")
		return nil
	}
	return &metres
}

// units finds the units of the society by their number in small letters.
func (j *job) units(ctx context.Context, today pgtype.Date) (map[string]dbgen.ListUnitsForUploadRow, error) {
	return unitsByCode(ctx, j.q, j.society.ID, today)
}

func unitsByCode(ctx context.Context, q *dbgen.Queries, societyID uuid.UUID, today pgtype.Date) (map[string]dbgen.ListUnitsForUploadRow, error) {
	rows, err := q.ListUnitsForUpload(ctx, dbgen.ListUnitsForUploadParams{Today: today, SocietyID: societyID})
	out := map[string]dbgen.ListUnitsForUploadRow{}
	for _, u := range rows {
		out[same(u.Code)] = u
	}
	return out, err
}

// unit finds the unit that a row names.
func (s *table) unit(r row, known map[string]dbgen.ListUnitsForUploadRow) (dbgen.ListUnitsForUploadRow, bool) {
	code := s.text(r, "Unit", 30, true)
	if code == "" {
		return dbgen.ListUnitsForUploadRow{}, false
	}
	u, ok := known[same(code)]
	switch {
	case !ok:
		s.wrong(r.number, "Unit", "There is no unit "+code+" in the register.")
	case u.Status != "active":
		s.wrong(r.number, "Unit", code+" is retired. Make it active first.")
		ok = false
	}
	return u, ok
}

var peopleColumns = []column{
	{name: "Unit", also: []string{"Flat", "Unit number", "Flat number", "Flat no"}, required: true},
	{name: "Name", also: []string{"Full name"}, required: true},
	{name: "Email", also: []string{"Email address", "E-mail"}},
	{name: "Phone", also: []string{"Mobile", "Phone number", "Mobile number"}},
	{name: "Owner", required: true},
	{name: "Lives here", also: []string{"Resident"}, required: true},
	{name: "Relationship"},
	{name: "Share %", also: []string{"Share"}},
	{name: "Since", also: []string{"From", "Since date"}},
	{name: "Company"},
}

type newPerson struct {
	ID    uuid.UUID `json:"id"`
	Kind  string    `json:"kind"`
	Name  string    `json:"name"`
	Email *string   `json:"email"`
	Phone *string   `json:"phone"`
}

type newOwner struct {
	UnitID     uuid.UUID   `json:"unit_id"`
	ResidentID uuid.UUID   `json:"resident_id"`
	Share      *int64      `json:"share"`
	Since      pgtype.Date `json:"since"`
}

type newHousehold struct {
	ID     uuid.UUID   `json:"id"`
	UnitID uuid.UUID   `json:"unit_id"`
	Type   string      `json:"type"`
	Since  pgtype.Date `json:"since"`
}

type newMember struct {
	HouseholdID  uuid.UUID   `json:"occupancy_id"`
	ResidentID   uuid.UUID   `json:"resident_id"`
	Relationship string      `json:"relationship"`
	Since        pgtype.Date `json:"since"`
}

// people knows who is who. Two rows mean the same person only when the name matches and the email address
// or the phone number does too: families share these, and names are not rare.
type people map[string][]newPerson

func (p people) add(n newPerson) { p[same(n.Name)] = append(p[same(n.Name)], n) }

func (p people) find(n newPerson) (uuid.UUID, bool) {
	for _, k := range p[same(n.Name)] {
		if n.Email != nil && k.Email != nil && same(*n.Email) == same(*k.Email) || n.Phone != nil && k.Phone != nil && samePhone(*n.Phone, *k.Phone) {
			return k.ID, true
		}
	}
	return uuid.Nil, false
}

// samePhone compares the last ten digits, because the country code is often left out.
func samePhone(a, b string) bool {
	a, b = digits(a), digits(b)
	if len(a) > 10 && len(b) >= 10 || len(b) > 10 && len(a) >= 10 {
		a, b = a[len(a)-10:], b[len(b)-10:]
	}
	return a != "" && a == b
}

func digits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

// home gathers what the rows say about one unit.
type home struct {
	unit         dbgen.ListUnitsForUploadRow
	firstOwner   int
	firstLiving  int
	shares       int64
	household    newHousehold
	members      []newMember
	main         int
	ownerInside  bool
	people       map[uuid.UUID]int
	overReported bool
}

func savePeople(ctx context.Context, j *job) (func() error, error) {
	if err := j.q.LockUploads(ctx, j.society.ID); err != nil {
		return nil, err
	}
	today, err := j.q.SocietyToday(ctx, j.society.ID)
	if err != nil {
		return nil, err
	}
	known, err := j.units(ctx, today)
	if err != nil {
		return nil, err
	}
	listed, err := j.q.ListPeopleForUpload(ctx, j.society.ID)
	if err != nil {
		return nil, err
	}
	register, inFile := people{}, people{}
	for _, r := range listed {
		register.add(newPerson{ID: r.ID, Name: r.DisplayName, Email: r.Email, Phone: r.Phone})
	}

	var newPeople []newPerson
	var owners []newOwner
	homes, order := map[uuid.UUID]*home{}, []*home{}
	recognised := map[uuid.UUID]bool{}
	for _, r := range j.rows {
		person := newPerson{Kind: "person", Name: j.text(r, "Name", 120, true), Email: j.optional(r, "Email", 254), Phone: j.optional(r, "Phone", 30)}
		if person.Email != nil {
			var v validate.Validator
			if v.Email("Email", *person.Email); v.Err() != nil {
				j.wrong(r.number, "Email", "This is not an email address.")
			}
		}
		if person.Phone != nil && len(digits(*person.Phone)) < 5 {
			j.wrong(r.number, "Phone", "This is not a phone number.")
		}
		if j.yes(r, "Company") {
			person.Kind = "organisation"
		}
		owns, lives := j.yes(r, "Owner"), j.yes(r, "Lives here")
		since := j.since(r, today.Time, today.Time)
		relationship := ""
		if r.cells["Relationship"] != "" {
			relationship = j.choice(r, "Relationship", []string{"main contact", "spouse", "child", "parent", "relative", "flatmate", "employee", "other"},
				map[string]string{
					"primary": "main contact", "self": "main contact", "head": "main contact", "wife": "spouse", "husband": "spouse",
					"son": "child", "daughter": "child", "father": "parent", "mother": "parent", "tenant": "main contact", "owner": "main contact",
				})
		}
		share := j.share(r, owns)
		u, ok := j.unit(r, known)
		if !owns && !lives {
			if o, l := same(r.cells["Owner"]), same(r.cells["Lives here"]); (o == "" || o == "no" || o == "n") && (l == "" || l == "no" || l == "n") {
				j.wrong(r.number, "Owner", "Write yes under Owner, under Lives here, or under both.")
			}
			continue
		}
		if !ok || person.Name == "" {
			continue
		}
		h := homes[u.ID]
		if h == nil {
			h = &home{unit: u, main: -1, people: map[uuid.UUID]int{}, household: newHousehold{ID: uuid.New(), UnitID: u.ID, Since: since}}
			homes[u.ID] = h
			order = append(order, h)
		}

		if id, there := register.find(person); there {
			person.ID, recognised[id] = id, true
		} else if id, there := inFile.find(person); there {
			person.ID = id
		} else {
			person.ID = uuid.New()
			inFile.add(person)
			newPeople = append(newPeople, person)
		}
		if first, twice := h.people[person.ID]; twice {
			j.wrong(r.number, "Name", fmt.Sprintf("%s is in row %d for this unit too. Use one row.", person.Name, first))
			continue
		}
		h.people[person.ID] = r.number

		if owns {
			if u.Owned && h.firstOwner == 0 {
				j.wrong(r.number, "Owner", u.Code+" has an owner in the register already. Change the owners on the page of the unit.")
			}
			h.firstOwner = cmp.Or(h.firstOwner, r.number)
			if share != nil {
				h.shares += *share
			}
			if h.shares > 10_000 && !h.overReported {
				h.overReported = true
				j.wrong(r.number, "Share %", "Together the owners of "+u.Code+" would hold more than 100 percent.")
			}
			owners = append(owners, newOwner{u.ID, person.ID, share, since})
		}
		if lives {
			if u.Occupied && h.firstLiving == 0 {
				j.wrong(r.number, "Lives here", "People live in "+u.Code+" already. Change the household on the page of the unit.")
			}
			h.firstLiving = cmp.Or(h.firstLiving, r.number)
			h.ownerInside = h.ownerInside || owns
			if relationship == "main contact" {
				if h.main >= 0 {
					j.wrong(r.number, "Relationship", u.Code+" has a main contact in an earlier row. Only one person can be it.")
				}
				h.main, relationship = len(h.members), "primary"
			}
			if len(h.members) == 0 || since.Time.Before(h.household.Since.Time) {
				h.household.Since = since
			}
			h.members = append(h.members, newMember{h.household.ID, person.ID, relationship, since})
			if len(h.members) == 31 {
				j.wrong(r.number, "Unit", "At most 30 people can live in one unit.")
			}
		}
	}

	var households []newHousehold
	var members []newMember
	for _, h := range order {
		if len(h.members) == 0 {
			continue
		}
		h.household.Type = "rented"
		switch {
		case h.unit.UnitType == "shop" || h.unit.UnitType == "office":
			h.household.Type = "commercial"
		case h.ownerInside:
			h.household.Type = "owner_occupied"
		}
		if h.main < 0 {
			// Nobody was named, so it is the first one without another part in the family.
			h.main = 0
			for i, m := range h.members {
				if m.Relationship == "" {
					h.main = i
					break
				}
			}
			h.members[h.main].Relationship = "primary"
		}
		// The household needs its main contact from the first day on.
		h.members[h.main].Since = h.household.Since
		for _, m := range h.members {
			m.Relationship = cmp.Or(m.Relationship, "other")
			members = append(members, m)
		}
		households = append(households, h.household)
	}
	j.Brings.People, j.Brings.Known, j.Brings.Owners, j.Brings.Households = len(newPeople), len(recognised), len(owners), len(households)
	at, by := j.society, j.p.UserID
	return func() error {
		if len(owners) > 0 && !j.ownersChecked {
			return apperr.Invalid(apperr.Detail{Field: "owners_checked", Message: "Confirm that the owners were checked against their papers."})
		}
		return inOrder(
			func() error {
				return add(newPeople, func(rows []byte) error {
					return j.q.UploadResidents(ctx, dbgen.UploadResidentsParams{TenantID: at.TenantID, SocietyID: at.ID, CreatedBy: by, Rows: rows})
				})
			},
			func() error {
				return add(owners, func(rows []byte) error {
					return j.q.UploadOwnerships(ctx, dbgen.UploadOwnershipsParams{TenantID: at.TenantID, SocietyID: at.ID, CreatedBy: by, Rows: rows})
				})
			},
			func() error {
				return add(households, func(rows []byte) error {
					return j.q.UploadOccupancies(ctx, dbgen.UploadOccupanciesParams{TenantID: at.TenantID, SocietyID: at.ID, CreatedBy: by, Rows: rows})
				})
			},
			func() error {
				return add(members, func(rows []byte) error {
					return j.q.UploadHouseholdMembers(ctx, dbgen.UploadHouseholdMembersParams{TenantID: at.TenantID, SocietyID: at.ID, CreatedBy: by, Rows: rows})
				})
			},
		)
	}, nil
}

// share reads a part of the unit in hundredths of a percent. Nothing written means that it is not known.
func (s *table) share(r row, owns bool) *int64 {
	value := r.cells["Share %"]
	if value == "" {
		return nil
	}
	r.cells["Share %"] = strings.TrimSpace(strings.TrimSuffix(value, "%"))
	n, ok := s.number(r, "Share %")
	switch {
	case !ok:
		return nil
	case !owns:
		s.wrong(r.number, "Share %", "Only an owner has a share.")
		return nil
	case n < 1 || n > 10_000:
		s.wrong(r.number, "Share %", "Write a share from 0.01 to 100.")
		return nil
	}
	return &n
}

var vehicleColumns = []column{
	{name: "Unit", also: []string{"Flat", "Unit number", "Flat number", "Flat no"}, required: true},
	{name: "Registration", also: []string{"Vehicle number", "Number plate", "Registration number", "Vehicle no"}, required: true},
	{name: "Kind", also: []string{"Vehicle type", "Type"}},
	{name: "Person", also: []string{"Name"}},
	{name: "Description", also: []string{"Model"}},
}

type newVehicle struct {
	ResidentID   uuid.UUID `json:"resident_id"`
	UnitID       uuid.UUID `json:"unit_id"`
	Kind         string    `json:"kind"`
	Registration *string   `json:"registration"`
	Description  *string   `json:"description"`
}

func saveVehicles(ctx context.Context, j *job) (func() error, error) {
	if err := j.q.LockUploads(ctx, j.society.ID); err != nil {
		return nil, err
	}
	today, err := j.q.SocietyToday(ctx, j.society.ID)
	if err != nil {
		return nil, err
	}
	known, err := j.units(ctx, today)
	if err != nil {
		return nil, err
	}
	linked, err := j.q.ListLinksForUpload(ctx, j.society.ID)
	if err != nil {
		return nil, err
	}
	links := map[uuid.UUID][]dbgen.ListLinksForUploadRow{}
	for _, l := range linked {
		links[l.UnitID] = append(links[l.UnitID], l)
	}
	taken, err := j.q.ListPlatesForUpload(ctx, j.society.ID)
	if err != nil {
		return nil, err
	}
	plates := map[string]int{}
	for _, p := range taken {
		plates[p] = 0
	}

	var vehicles []newVehicle
	var numbers []string
	for _, r := range j.rows {
		v := newVehicle{
			Kind: j.choice(r, "Kind", []string{"car", "motorcycle", "bicycle", "other"},
				map[string]string{"4w": "car", "four wheeler": "car", "2w": "motorcycle", "two wheeler": "motorcycle", "bike": "motorcycle", "scooter": "motorcycle", "cycle": "bicycle"}),
			Description: j.optional(r, "Description", 100),
		}
		plate := validate.Plate(j.text(r, "Registration", 40, v.Kind == "car" || v.Kind == "motorcycle"))
		if len([]rune(plate)) > 20 {
			j.wrong(r.number, "Registration", "This is too long for a registration number.")
		} else if plate != "" {
			if row, there := plates[plate]; there && row == 0 {
				j.wrong(r.number, "Registration", plate+" is registered here already. Delete this row.")
			} else if there {
				j.wrong(r.number, "Registration", fmt.Sprintf("%s is in row %d too.", plate, row))
			} else {
				plates[plate] = r.number
			}
			v.Registration = &plate
			numbers = append(numbers, plate)
		}
		name := j.text(r, "Person", 120, false)
		u, ok := j.unit(r, known)
		if !ok {
			continue
		}
		v.UnitID = u.ID
		if v.ResidentID, ok = j.keeper(r, u.Code, name, links[u.ID]); ok {
			vehicles = append(vehicles, v)
		}
	}
	j.Brings.Vehicles = len(vehicles)
	at := j.society
	return func() error {
		if err := j.q.ReleasePlates(ctx, dbgen.ReleasePlatesParams{SocietyID: at.ID, Registrations: numbers}); err != nil {
			return err
		}
		return add(vehicles, func(rows []byte) error {
			return j.q.UploadVehicles(ctx, dbgen.UploadVehiclesParams{TenantID: at.TenantID, SocietyID: at.ID, CreatedBy: j.p.UserID, Rows: rows})
		})
	}, nil
}

// keeper finds who a vehicle belongs to: the one named, or the main contact of the unit.
func (s *table) keeper(r row, code, name string, links []dbgen.ListLinksForUploadRow) (uuid.UUID, bool) {
	if len(links) == 0 {
		s.wrong(r.number, "Unit", "Nobody owns or lives in "+code+" yet. Bring in the people first.")
		return uuid.Nil, false
	}
	if name == "" {
		for _, l := range links {
			if l.Main {
				return l.ResidentID, true
			}
		}
		if len(links) == 1 {
			return links[0].ResidentID, true
		}
		s.wrong(r.number, "Person", "Several people own "+code+". Write whose vehicle this is.")
		return uuid.Nil, false
	}
	var found []uuid.UUID
	for _, l := range links {
		if same(l.DisplayName) == same(name) {
			found = append(found, l.ResidentID)
		}
	}
	if len(found) != 1 {
		s.wrong(r.number, "Person", "Write the name of one person who owns or lives in "+code+", as in the register.")
		return uuid.Nil, false
	}
	return found[0], true
}

var dueColumns = []column{
	{name: "Unit", also: []string{"Flat", "Unit number", "Flat number", "Flat no"}, required: true},
	{name: "To pay", also: []string{"Amount", "Due", "Dues", "Balance", "Outstanding"}, required: true},
}

// postDues turns unpaid amounts into one set of bills. Like any other set it goes to a second person before
// it counts, so an upload alone changes no balance.
func (s *Service) postDues(w http.ResponseWriter, r *http.Request) error {
	bookID, err := httpx.PathID(r, "bookId", "book")
	if err != nil {
		return err
	}
	issueOn := pgtype.Date{}
	if day := r.URL.Query().Get("issue_on"); day != "" {
		t, err := time.Parse(time.DateOnly, day)
		if err != nil {
			return apperr.Invalid(apperr.Detail{Field: "issue_on", Message: "Choose a date."})
		}
		issueOn = accounting.Day(t)
	}
	ctx, p := r.Context(), authorization.FromContext(r.Context())
	inBook := func(fn func(*dbgen.Queries, dbgen.FinanceBook) error) error {
		return accounting.InBook(ctx, s.db, p, bookID, authorization.InvoiceCreate, fn)
	}
	if err := inBook(func(*dbgen.Queries, dbgen.FinanceBook) error { return nil }); err != nil {
		return err
	}
	_, table, err := receive(w, r, dueColumns, maxRows)
	if err != nil {
		return err
	}
	extra := finance.Extra{Description: "Unpaid when the books were opened"}
	if err := inBook(func(q *dbgen.Queries, b dbgen.FinanceBook) error {
		today, err := accounting.Today(ctx, q, b.SocietyID)
		if err != nil {
			return err
		}
		if !issueOn.Valid {
			issueOn = today
		}
		known, err := unitsByCode(ctx, q, b.SocietyID, today)
		if err != nil {
			return err
		}
		purpose := "opening"
		if extra.AccountID, err = q.AccountFor(ctx, dbgen.AccountForParams{BookID: bookID, Purpose: &purpose}); err != nil {
			return err
		}
		seen := map[uuid.UUID]int{}
		for _, r := range table.rows {
			u, ok := table.unit(r, known)
			if ok {
				if first, twice := seen[u.ID]; twice {
					table.wrong(r.number, "Unit", fmt.Sprintf("%s is in row %d too. Write one amount for each unit.", u.Code, first))
				}
				seen[u.ID] = r.number
			}
			amount, given := table.number(r, "To pay")
			switch {
			case !given && r.cells["To pay"] == "":
				table.wrong(r.number, "To pay", "Fill this in. Write 0 when nothing is unpaid.")
			case amount < 0:
				table.wrong(r.number, "To pay", "Money paid ahead is no unpaid bill. Delete this row, and enter the money as a payment of the unit.")
			case amount > accounting.MaxAmount:
				table.wrong(r.number, "To pay", "This number is too large.")
			case ok && amount > 0:
				extra.Units = append(extra.Units, finance.UnitAmount{UnitID: u.ID, AmountMinor: amount})
				table.Brings.TotalMinor += amount
			}
		}
		if len(extra.Units) == 0 && table.ProblemCount == 0 {
			return sheet.Unreadable("Nothing is unpaid in this file, so there is nothing to save.")
		}
		return nil
	}); err != nil {
		return err
	}
	table.Brings.Bills = len(extra.Units)
	if !checkOnly(r) && table.ProblemCount == 0 {
		run := finance.NewRun{Title: "Dues from before", IssueOn: issueOn, Extra: []finance.Extra{extra}}
		id, err := s.bills.PrepareRun(ctx, p, bookID, run, r.Header.Get("Idempotency-Key"))
		if err != nil {
			return err
		}
		table.Saved, table.RunID = true, &id
	}
	return httpx.OK(w, r, http.StatusOK, table.Report)
}
