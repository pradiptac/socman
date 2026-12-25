package club

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
)

// States of a membership. The others follow from its terms.
const (
	applied   = "applied"
	suspended = "suspended"
	ended     = "ended"
	declined  = "declined"
	withdrawn = "withdrawn"
	current   = "current"
)

const (
	subjectMembership = "club_membership"
	renewEarly        = 14 // days
)

// Neighbour is someone from the register who can become a member.
type Neighbour struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	// You is the reader, and Units say where someone else lives.
	You   bool   `json:"you"`
	Units string `json:"units"`
}

// Household lists the reader and whoever shares a unit with them, who can join a family plan.
func (s *Service) Household(ctx context.Context, p *authorization.Principal, clubID uuid.UUID) (out []Neighbour, err error) {
	err = s.within(ctx, p, clubID, authorization.ClubView, func(q *dbgen.Queries, c dbgen.ClubClub) error {
		if err := p.Require(authorization.ClubMembershipApply, at(c, p.UserID)); err != nil {
			return err
		}
		out, err = household(ctx, q, p, c)
		return err
	})
	return out, err
}

func household(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, c dbgen.ClubClub) ([]Neighbour, error) {
	rows, err := q.ListHousehold(ctx, dbgen.ListHouseholdParams{UserID: p.UserID, SocietyID: c.SocietyID})
	return httpx.Convert(rows, func(r dbgen.ListHouseholdRow) Neighbour { return Neighbour{ID: r.ID, Name: r.DisplayName, You: r.You} }), err
}

func (s *Service) getResidents(rec endpoint.Record) httpx.HandlerFunc {
	return asked(rec, func(r *http.Request, p *authorization.Principal, id uuid.UUID) (out []Neighbour, err error) {
		ctx := r.Context()
		search := strings.TrimSpace(r.URL.Query().Get("search"))
		if len(search) < 2 {
			return []Neighbour{}, nil
		}
		err = s.within(ctx, p, id, authorization.ClubMembershipManage, func(q *dbgen.Queries, c dbgen.ClubClub) error {
			rows, err := q.SearchCurrentResidents(ctx, dbgen.SearchCurrentResidentsParams{SocietyID: c.SocietyID, Search: search})
			out = httpx.Convert(rows, func(x dbgen.SearchCurrentResidentsRow) Neighbour {
				return Neighbour{ID: x.ID, Name: x.DisplayName, Units: x.Units}
			})
			return err
		})
		return out, err
	})
}

type MembershipListItem struct {
	ID        uuid.UUID   `json:"id"`
	Number    *int32      `json:"number"`
	Name      string      `json:"name"`
	Company   *string     `json:"company"`
	PlanName  string      `json:"plan_name"`
	PlanKind  string      `json:"plan_kind"`
	People    int64       `json:"people"`
	State     string      `json:"state"`
	LastDay   pgtype.Date `json:"last_day"`
	Blocked   bool        `json:"blocked"`
	OpenMinor int64       `json:"open_minor"`
}

var membershipStates = []string{"", applied, current, "not_started", "expired", suspended, "late", "over"}

func (s *Service) getMemberships(rec endpoint.Record) httpx.HandlerFunc {
	return paged(rec, func(r *http.Request, p *authorization.Principal, id uuid.UUID, at httpx.Cursor) (page httpx.PageOf[MembershipListItem], err error) {
		ctx := r.Context()
		state := r.URL.Query().Get("state")
		if !slices.Contains(membershipStates, state) {
			return page, apperr.BadRequest("state must be one of: " + strings.Join(membershipStates[1:], ", ") + ".")
		}
		err = s.within(ctx, p, id, authorization.ClubMembershipView, func(q *dbgen.Queries, _ dbgen.ClubClub) error {
			rows, err := q.ListClubMemberships(ctx, dbgen.ListClubMembershipsParams{
				ClubID: id, State: state, Search: strings.TrimSpace(r.URL.Query().Get("search")), BeforeAt: at.BeforeAt, BeforeID: at.BeforeID, RowLimit: at.Fetch(),
			})
			page = httpx.NewPage(rows, at,
				func(m dbgen.ListClubMembershipsRow) (time.Time, uuid.UUID) { return m.CreatedAt, m.ID },
				func(m dbgen.ListClubMembershipsRow) MembershipListItem {
					return MembershipListItem{m.ID, m.Number, m.MainName, m.Company, m.PlanName, m.PlanKind, m.People, m.State, m.LastDay, m.Blocked, m.OpenMinor}
				})
			return err
		})
		return page, err
	})
}

type Person struct {
	ID         uuid.UUID  `json:"id"`
	ResidentID *uuid.UUID `json:"resident_id"`
	Name       string     `json:"name"`
	Email      *string    `json:"email"`
	Phone      *string    `json:"phone"`
	IsMain     bool       `json:"is_main"`
	You        bool       `json:"you"`
}

type Term struct {
	ID       uuid.UUID   `json:"id"`
	PlanName string      `json:"plan_name"`
	StartsOn pgtype.Date `json:"starts_on"`
	EndsOn   pgtype.Date `json:"ends_on"`
	BillID   *uuid.UUID  `json:"bill_id"`
	// Null when nothing had to be paid.
	TotalMinor *int64 `json:"total_minor"`
	OpenMinor  *int64 `json:"open_minor"`
}

type Happening struct {
	Kind   string    `json:"kind"`
	Reason *string   `json:"reason"`
	By     *string   `json:"by"`
	At     time.Time `json:"at"`
	// RefundPercent is how much of the price was taken off, for a cancelled booking.
	RefundPercent *int16 `json:"refund_percent"`
}

type Membership struct {
	ID        uuid.UUID `json:"id"`
	ClubID    uuid.UUID `json:"club_id"`
	ClubName  string    `json:"club_name"`
	Currency  string    `json:"currency"`
	Number    *int32    `json:"number"`
	Name      string    `json:"name"`
	Company   *string   `json:"company"`
	Note      *string   `json:"note"`
	PlanID    uuid.UUID `json:"plan_id"`
	PlanName  string    `json:"plan_name"`
	PlanKind  string    `json:"plan_kind"`
	MaxPeople int16     `json:"max_people"`
	State     string    `json:"state"`
	Blocked   bool      `json:"blocked"`
	OpenMinor int64     `json:"open_minor"`
	// LateSince is when the oldest unpaid bill was due.
	LateSince    pgtype.Date `json:"late_since"`
	LenientUntil pgtype.Date `json:"lenient_until"`
	// Renewable is true when a new term can be added now.
	Renewable bool        `json:"renewable"`
	Version   int32       `json:"version"`
	People    []Person    `json:"people"`
	Terms     []Term      `json:"terms"`
	History   []Happening `json:"history"`
	// Mine is true for a login of one of its people, and Can lists what the reader may do for everyone.
	Mine bool     `json:"mine"`
	Can  []string `json:"can"`
}

// loadMembership reads a membership that its people can read too.
func loadMembership(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetClubMembershipRow, dbgen.ClubClub, error) {
	m, err := q.GetClubMembership(ctx, id)
	if err := accounting.Found(err, "membership"); err != nil {
		return m, dbgen.ClubClub{}, err
	}
	c, err := reach(ctx, q, p, m.ClubMembership.ClubID, permission, authorization.ClubMembershipView, "membership", m.Owners...)
	return m, c, err
}

func isOver(status string) bool { return status == ended || status == declined || status == withdrawn }

func (s *Service) Membership(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Membership, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, c, err := loadMembership(ctx, q, p, id, authorization.ClubMembershipView)
		if err != nil {
			return err
		}
		society, err := q.GetSociety(ctx, c.SocietyID)
		if err != nil {
			return err
		}
		today, err := accounting.Today(ctx, q, c.SocietyID)
		if err != nil {
			return err
		}
		m, st, plan := r.ClubMembership, r.ClubStanding, r.ClubPlan
		out = Membership{
			ID: id, ClubID: c.ID, ClubName: c.Name, Currency: society.Currency, Number: m.Number, Name: r.MainName, Company: m.Company, Note: m.Note,
			PlanID: plan.ID, PlanName: plan.Name, PlanKind: plan.Kind, MaxPeople: plan.MaxPeople, State: st.State, Blocked: st.Blocked,
			OpenMinor: st.OpenMinor, LateSince: st.LateSince, LenientUntil: m.LenientUntil, Renewable: renewable(m, st, today), Version: m.Version,
			Mine: slices.Contains(r.Owners, p.UserID), Can: can(p, c),
		}
		people, err := q.ListClubPeople(ctx, dbgen.ListClubPeopleParams{MembershipID: id, WithRemoved: isOver(m.Status)})
		if err != nil {
			return err
		}
		out.People = httpx.Convert(people, func(x dbgen.ListClubPeopleRow) Person {
			return Person{x.ID, x.ResidentID, x.Name, x.Email, x.Phone, x.IsMain, x.UserID != nil && *x.UserID == p.UserID}
		})
		terms, err := q.ListTerms(ctx, id)
		if err != nil {
			return err
		}
		out.Terms = httpx.Convert(terms, func(t dbgen.ListTermsRow) Term {
			return Term{t.ID, t.PlanName, t.StartsOn, t.EndsOn, t.BillID, t.TotalMinor, t.OpenMinor}
		})
		events, err := q.ListMembershipEvents(ctx, id)
		if err != nil {
			return err
		}
		out.History = httpx.Convert(events, func(e dbgen.ListMembershipEventsRow) Happening {
			return Happening{Kind: e.Kind, Reason: e.Reason, By: &e.DisplayName, At: e.CreatedAt}
		})
		return notification.Seen(ctx, q, p.UserID, subjectMembership, id)
	})
	return out, err
}

func renewable(m dbgen.ClubMembership, st dbgen.ClubStanding, today pgtype.Date) bool {
	return m.Status == active && st.LastDay.Valid && !st.LastDay.Time.After(today.Time.AddDate(0, 0, renewEarly))
}

// NewPerson is someone to put on a membership: a resident by their ID, or somebody else by name.
type NewPerson struct {
	// ID is set for someone who is on it already.
	ID         *uuid.UUID `json:"id"`
	ResidentID *uuid.UUID `json:"resident_id"`
	Name       string     `json:"name"`
	Email      *string    `json:"email"`
	Phone      *string    `json:"phone"`
}

// enter adds a person to a membership. Residents have to own or live in a unit today.
func enter(ctx context.Context, q *dbgen.Queries, c dbgen.ClubClub, membershipID uuid.UUID, in NewPerson, main bool) error {
	in.Name, in.Email, in.Phone = strings.TrimSpace(in.Name), validate.Clean(in.Email), validate.Clean(in.Phone)
	if in.ResidentID != nil {
		r, err := q.CurrentResident(ctx, dbgen.CurrentResidentParams{ID: *in.ResidentID, SocietyID: c.SocietyID})
		if database.IsNoRows(err) {
			return accounting.Field("people", "Choose people who own or live in a unit of the society.")
		}
		if err != nil {
			return err
		}
		in.Name, in.Email, in.Phone = r.DisplayName, nil, nil
	} else if !c.AcceptsOutsiders {
		return accounting.Field("people", "This club only accepts people who own or live in a unit of the society.")
	}
	if err := in.check(); err != nil {
		return err
	}
	_, err := q.AddClubPerson(ctx, dbgen.AddClubPersonParams{
		ResidentID: in.ResidentID, Name: in.Name, Email: in.Email, Phone: in.Phone, IsMain: main, MembershipID: membershipID,
	})
	if database.Violated(err) == "people_one_membership" {
		return apperr.Conflict("ALREADY_A_MEMBER", in.Name+" is already a member of this club, or has asked to become one.")
	}
	return err
}

func (in *NewPerson) check() error {
	var v validate.Validator
	v.Text("people", in.Name, 120)
	v.Optional("people", in.Phone, 30)
	if in.Email != nil {
		v.Email("people", *in.Email)
	}
	return v.Err()
}

// begin makes a membership that waits for the club, with its people. The first is the main one.
func begin(ctx context.Context, q *dbgen.Queries, by uuid.UUID, c dbgen.ClubClub, planID uuid.UUID, company, note *string, people []NewPerson) (dbgen.ClubMembership, dbgen.ClubPlan, error) {
	var none dbgen.ClubMembership
	plan, err := usablePlan(ctx, q, c, planID)
	if err != nil {
		return none, plan, err
	}
	company, note = validate.Clean(company), validate.Clean(note)
	var v validate.Validator
	v.Optional("company", company, 120)
	v.Optional("note", note, 500)
	v.Check(plan.Kind != corporate || company != nil, "company", "Enter the name of the company.")
	v.Check(len(people) > 0, "people", "Choose who becomes a member.")
	v.Check(len(people) <= int(plan.MaxPeople), "people", fmt.Sprintf("This plan is for at most %d.", plan.MaxPeople))
	if err := v.Err(); err != nil {
		return none, plan, err
	}
	if plan.Kind != corporate {
		company = nil
	}
	m, err := q.CreateClubMembership(ctx, dbgen.CreateClubMembershipParams{
		TenantID: c.TenantID, SocietyID: c.SocietyID, ClubID: c.ID, PlanID: plan.ID, Company: company, Note: note, CreatedBy: by,
	})
	if err != nil {
		return none, plan, err
	}
	for i, person := range people {
		if err := enter(ctx, q, c, m.ID, person, i == 0); err != nil {
			return none, plan, err
		}
	}
	return m, plan, nil
}

func usablePlan(ctx context.Context, q *dbgen.Queries, c dbgen.ClubClub, id uuid.UUID) (dbgen.ClubPlan, error) {
	plan, err := q.GetClubPlan(ctx, id)
	if database.IsNoRows(err) || err == nil && (plan.ClubID != c.ID || plan.Status != active) {
		return plan, accounting.Field("plan_id", "Choose a plan from the list.")
	}
	return plan, err
}

type Application struct {
	PlanID uuid.UUID `json:"plan_id"`
	// ResidentIDs are others of the household, for a family plan.
	ResidentIDs []uuid.UUID `json:"resident_ids"`
	Company     *string     `json:"company"`
	Note        *string     `json:"note"`
}

// Apply is how residents ask to become members. The club decides.
func (s *Service) Apply(ctx context.Context, p *authorization.Principal, clubID uuid.UUID, in Application, key string) (id uuid.UUID, err error) {
	err = s.within(ctx, p, clubID, authorization.ClubView, func(q *dbgen.Queries, c dbgen.ClubClub) error {
		if err := p.Require(authorization.ClubMembershipApply, at(c, p.UserID)); err != nil {
			return err
		}
		id, err = accounting.Once(ctx, q, p, "club.membership.apply", key, []any{clubID, in}, func() (uuid.UUID, error) {
			if err := running(c); err != nil {
				return uuid.Nil, err
			}
			home, err := household(ctx, q, p, c)
			if err != nil {
				return uuid.Nil, err
			}
			if len(home) == 0 || !home[0].You {
				return uuid.Nil, apperr.Conflict("NOT_A_RESIDENT", "Only people who own or live in a unit can ask here. Talk to the club instead.")
			}
			people := []NewPerson{{ResidentID: &home[0].ID}}
			for _, resident := range in.ResidentIDs {
				if !slices.ContainsFunc(home[1:], func(n Neighbour) bool { return n.ID == resident }) {
					return uuid.Nil, accounting.Field("resident_ids", "Choose people of your household.")
				}
				people = append(people, NewPerson{ResidentID: &resident})
			}
			m, plan, err := begin(ctx, q, p.UserID, c, in.PlanID, in.Company, in.Note, people)
			if err != nil {
				return uuid.Nil, err
			}
			if err := note(ctx, q, p.UserID, m.ID, applied, nil); err != nil {
				return uuid.Nil, err
			}
			if err := notification.Announce(ctx, q, c.TenantID, notification.Announcement{
				SocietyID: c.SocietyID, Topic: notification.Clubs, Title: fmt.Sprintf("%s wants to join %s", home[0].Name, c.Name),
				Path: membershipPath(m.ID), SubjectType: subjectMembership, SubjectID: m.ID,
				Permission: authorization.ClubMembershipManage, ClubID: &c.ID, Except: p.UserID,
			}); err != nil {
				return uuid.Nil, err
			}
			return m.ID, record(ctx, q, p.UserID, c, "membership.apply", subjectMembership, m.ID, home[0].Name, map[string]any{"plan": plan.Name})
		})
		return err
	})
	return id, err
}

func membershipPath(id uuid.UUID) string { return "/club-memberships/" + id.String() }

func note(ctx context.Context, q *dbgen.Queries, by, membershipID uuid.UUID, kind string, reason *string) error {
	return q.AddMembershipEvent(ctx, dbgen.AddMembershipEventParams{Kind: kind, Reason: reason, ByUser: by, MembershipID: membershipID})
}

type NewMembership struct {
	PlanID uuid.UUID `json:"plan_id"`
	// People begin with the main member.
	People   []NewPerson `json:"people"`
	Company  *string     `json:"company"`
	Note     *string     `json:"note"`
	StartsOn pgtype.Date `json:"starts_on"`
}

// AddMembership is how the office makes someone a member at once.
func (s *Service) AddMembership(ctx context.Context, p *authorization.Principal, clubID uuid.UUID, in NewMembership, key string) (id uuid.UUID, err error) {
	err = s.within(ctx, p, clubID, authorization.ClubMembershipManage, func(q *dbgen.Queries, c dbgen.ClubClub) error {
		id, err = accounting.Once(ctx, q, p, "club.membership.create", key, []any{clubID, in}, func() (uuid.UUID, error) {
			if err := running(c); err != nil {
				return uuid.Nil, err
			}
			m, plan, err := begin(ctx, q, p.UserID, c, in.PlanID, in.Company, in.Note, in.People)
			if err != nil {
				return uuid.Nil, err
			}
			return m.ID, accept(ctx, q, p, c, m.ID, plan, in.StartsOn)
		})
		return err
	})
	return id, err
}

// accept gives a membership its number and its first term.
func accept(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, c dbgen.ClubClub, id uuid.UUID, plan dbgen.ClubPlan, start pgtype.Date) error {
	today, err := accounting.Today(ctx, q, c.SocietyID)
	if err != nil {
		return err
	}
	if !start.Valid {
		start = today
	}
	if start.Time.Before(today.Time.AddDate(0, -1, 0)) || start.Time.After(today.Time.AddDate(1, 0, 0)) {
		return accounting.Field("starts_on", "Choose a day from a month ago to a year ahead.")
	}
	number, err := q.TakeMemberNumber(ctx, c.ID)
	if err != nil {
		return err
	}
	n, err := q.AcceptClubMembership(ctx, dbgen.AcceptClubMembershipParams{Number: &number, ID: id})
	if err := moved(n, err, "This was already decided."); err != nil {
		return err
	}
	if err := note(ctx, q, p.UserID, id, "approved", nil); err != nil {
		return err
	}
	if err := addTerm(ctx, q, p, c, id, plan, start); err != nil {
		return err
	}
	name, err := mainName(ctx, q, id)
	if err != nil {
		return err
	}
	if err := tellMembers(ctx, q, c, id, p.UserID, notification.Announcement{
		Title: "You are now a member of " + c.Name, Path: membershipPath(id), SubjectType: subjectMembership, SubjectID: id,
	}, true); err != nil {
		return err
	}
	return record(ctx, q, p.UserID, c, "membership.approve", subjectMembership, id, name, map[string]any{"number": number, "plan": plan.Name, "starts_on": start})
}

func mainName(ctx context.Context, q *dbgen.Queries, membershipID uuid.UUID) (string, error) {
	m, err := q.GetClubMembership(ctx, membershipID)
	return m.MainName, err
}

// addTerm makes a membership count for one more month, quarter or year, and bills it.
func addTerm(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, c dbgen.ClubClub, id uuid.UUID, plan dbgen.ClubPlan, start pgtype.Date) error {
	end := termEnd(start, plan.Period)
	name, err := mainName(ctx, q, id)
	if err != nil {
		return err
	}
	today, err := accounting.Today(ctx, q, c.SocietyID)
	if err != nil {
		return err
	}
	title := fmt.Sprintf("%s, %s to %s", plan.Name, start.Time.Format("2 January 2006"), end.Time.Format("2 January 2006"))
	bill, err := charge(ctx, q, p.UserID, c, newBill{
		kind: accounting.Membership, membership: &id, to: name, title: title,
		due:   accounting.Day(today.Time.AddDate(0, 0, int(c.DueDays))),
		lines: []line{{title, 1, plan.PriceMinor}},
	})
	if err != nil {
		return err
	}
	term, err := q.AddTerm(ctx, dbgen.AddTermParams{
		PlanID: plan.ID, PlanName: plan.Name, StartsOn: start, EndsOn: end, BillID: bill, CreatedBy: p.UserID, MembershipID: id,
	})
	if database.Violated(err) == "terms_do_not_overlap" {
		return apperr.Conflict("ALREADY_RENEWED", "The membership already covers this time.")
	}
	if err != nil {
		return err
	}
	return watchTerm(ctx, q, c, term, end)
}

// changeMembership runs fn while nobody else can change the membership.
func (s *Service) changeMembership(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.ClubClub, dbgen.GetClubMembershipRow) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, _, err := loadMembership(ctx, q, p, id, permission); err != nil {
			return err
		}
		if _, err := q.LockClubMembership(ctx, id); err != nil {
			return err
		}
		m, c, err := loadMembership(ctx, q, p, id, permission)
		if err != nil {
			return err
		}
		return fn(q, c, m)
	})
}

type Approval struct {
	StartsOn pgtype.Date `json:"starts_on"`
}

func (s *Service) Approve(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Approval) error {
	return s.changeMembership(ctx, p, id, authorization.ClubMembershipManage, func(q *dbgen.Queries, c dbgen.ClubClub, m dbgen.GetClubMembershipRow) error {
		if err := running(c); err != nil {
			return err
		}
		if m.ClubMembership.Status != applied {
			return apperr.Conflict("INVALID_TRANSITION", "This was already decided.")
		}
		return accept(ctx, q, p, c, id, m.ClubPlan, in.StartsOn)
	})
}

// step changes the status of a membership and says why.
func step(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, c dbgen.ClubClub, m dbgen.GetClubMembershipRow, to, action string, reason *string, title string, from ...string) error {
	id := m.ClubMembership.ID
	n, err := q.MoveClubMembership(ctx, dbgen.MoveClubMembershipParams{ToStatus: to, ID: id, FromStatuses: from})
	if err := moved(n, err, "This is no longer possible for this membership."); err != nil {
		return err
	}
	kind := to
	if to == active {
		kind = "resumed"
	}
	if err := note(ctx, q, p.UserID, id, kind, reason); err != nil {
		return err
	}
	meta := map[string]any{}
	if reason != nil {
		meta["reason"] = *reason
	}
	if err := record(ctx, q, p.UserID, c, "membership."+action, subjectMembership, id, m.MainName, meta); err != nil {
		return err
	}
	if title != "" {
		if err := tellMembers(ctx, q, c, id, p.UserID, notification.Announcement{
			Title: title, Path: membershipPath(id), SubjectType: subjectMembership, SubjectID: id,
		}, true); err != nil {
			return err
		}
	}
	if isOver(to) {
		return q.RemoveClubPeople(ctx, dbgen.RemoveClubPeopleParams{MembershipID: id, Keep: []uuid.UUID{}})
	}
	return nil
}

func (s *Service) Decline(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.changeMembership(ctx, p, id, authorization.ClubMembershipManage, func(q *dbgen.Queries, c dbgen.ClubClub, m dbgen.GetClubMembershipRow) error {
		if err := in.Check(); err != nil {
			return err
		}
		return step(ctx, q, p, c, m, declined, "decline", &in.Reason, c.Name+" did not accept your request", applied)
	})
}

func (s *Service) Withdraw(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeMembership(ctx, p, id, authorization.ClubMembershipApply, func(q *dbgen.Queries, c dbgen.ClubClub, m dbgen.GetClubMembershipRow) error {
		return step(ctx, q, p, c, m, withdrawn, "withdraw", nil, "", applied)
	})
}

func (s *Service) Suspend(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.changeMembership(ctx, p, id, authorization.ClubMembershipManage, func(q *dbgen.Queries, c dbgen.ClubClub, m dbgen.GetClubMembershipRow) error {
		if err := in.Check(); err != nil {
			return err
		}
		return step(ctx, q, p, c, m, suspended, "suspend", &in.Reason, "Your membership of "+c.Name+" is suspended", active)
	})
}

func (s *Service) Resume(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.changeMembership(ctx, p, id, authorization.ClubMembershipManage, func(q *dbgen.Queries, c dbgen.ClubClub, m dbgen.GetClubMembershipRow) error {
		return step(ctx, q, p, c, m, active, "resume", nil, "Your membership of "+c.Name+" counts again", suspended)
	})
}

// End finishes a membership for good and gives its bookings back.
func (s *Service) End(ctx context.Context, p *authorization.Principal, id uuid.UUID, in accounting.Reason) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, _, err := loadMembership(ctx, q, p, id, authorization.ClubMembershipManage); err != nil {
			return err
		}
		if err := in.Check(); err != nil {
			return err
		}
		// Sessions are always locked before memberships, so that two changes never wait for each other.
		before, err := q.ListFutureBookingsOfMember(ctx, id)
		if err != nil {
			return err
		}
		locked := map[uuid.UUID]bool{}
		for _, b := range before {
			if _, err := q.LockSession(ctx, b.SessionID); err != nil {
				return err
			}
			locked[b.SessionID] = true
		}
		if _, err := q.LockClubMembership(ctx, id); err != nil {
			return err
		}
		m, c, err := loadMembership(ctx, q, p, id, authorization.ClubMembershipManage)
		if err != nil {
			return err
		}
		bookings, err := q.ListFutureBookingsOfMember(ctx, id)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(bookings, func(b dbgen.ListFutureBookingsOfMemberRow) bool { return !locked[b.SessionID] }) {
			return apperr.StaleVersion()
		}
		if err := step(ctx, q, p, c, m, ended, "end", &in.Reason, "Your membership of "+c.Name+" has ended", active, suspended); err != nil {
			return err
		}
		for _, b := range bookings {
			if err := s.cancel(ctx, q, p, c, b.ID, 100, "The membership ended"); err != nil {
				return err
			}
			if err := s.release(ctx, q, c, b.SessionID); err != nil {
				return err
			}
		}
		return nil
	})
}

type Leniency struct {
	Until  pgtype.Date `json:"until"`
	Reason string      `json:"reason"`
}

// BeLenient lets someone book although a bill is late.
func (s *Service) BeLenient(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Leniency) error {
	return s.changeMembership(ctx, p, id, authorization.BookingApprove, func(q *dbgen.Queries, c dbgen.ClubClub, m dbgen.GetClubMembershipRow) error {
		today, err := accounting.Today(ctx, q, c.SocietyID)
		if err != nil {
			return err
		}
		in.Reason = strings.TrimSpace(in.Reason)
		var v validate.Validator
		v.Text("reason", in.Reason, 500)
		v.Date("until", in.Until)
		v.Check(!in.Until.Time.Before(today.Time) && in.Until.Time.Before(today.Time.AddDate(1, 0, 0)), "until", "Choose a day from today to a year ahead.")
		if err := v.Err(); err != nil {
			return err
		}
		if m.ClubMembership.Status != active {
			return apperr.Conflict("INVALID_TRANSITION", "This is no longer possible for this membership.")
		}
		if err := q.SetLenientUntil(ctx, dbgen.SetLenientUntilParams{LenientUntil: in.Until, ID: id}); err != nil {
			return err
		}
		if err := note(ctx, q, p.UserID, id, "lenient", &in.Reason); err != nil {
			return err
		}
		return record(ctx, q, p.UserID, c, "membership.lenient", subjectMembership, id, m.MainName, map[string]any{"until": in.Until, "reason": in.Reason})
	})
}

// ownMain reports whether the principal is the main member, who acts for the others.
func ownMain(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, c dbgen.ClubClub, id uuid.UUID) (bool, error) {
	people, err := q.ListClubPeople(ctx, dbgen.ListClubPeopleParams{MembershipID: id})
	main := slices.ContainsFunc(people, func(x dbgen.ListClubPeopleRow) bool { return x.IsMain && x.UserID != nil && *x.UserID == p.UserID })
	if err != nil || !main {
		return false, err
	}
	return true, p.Require(authorization.ClubMembershipApply, at(c, p.UserID))
}

// byMainOrOffice lets the office and the main member through.
func byMainOrOffice(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, c dbgen.ClubClub, id uuid.UUID) (office bool, err error) {
	if p.Holds(authorization.ClubMembershipManage, at(c)) {
		return true, nil
	}
	main, err := ownMain(ctx, q, p, c, id)
	if err == nil && !main {
		err = apperr.Forbidden(authorization.ClubMembershipManage)
	}
	return false, err
}

type Renewal struct {
	// PlanID changes the plan. Without it the present one goes on.
	PlanID *uuid.UUID `json:"plan_id"`
}

// Renew adds the next term, from two weeks before the present one ends.
func (s *Service) Renew(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Renewal) error {
	return s.changeMembership(ctx, p, id, authorization.ClubMembershipView, func(q *dbgen.Queries, c dbgen.ClubClub, m dbgen.GetClubMembershipRow) error {
		if _, err := byMainOrOffice(ctx, q, p, c, id); err != nil {
			return err
		}
		if err := running(c); err != nil {
			return err
		}
		today, err := accounting.Today(ctx, q, c.SocietyID)
		if err != nil {
			return err
		}
		if m.ClubMembership.Status != active {
			return apperr.Conflict("INVALID_TRANSITION", "This is no longer possible for this membership.")
		}
		if !renewable(m.ClubMembership, m.ClubStanding, today) {
			return apperr.Conflict("TOO_EARLY", fmt.Sprintf("The membership can be renewed from %d days before it ends.", renewEarly))
		}
		plan := m.ClubPlan
		if in.PlanID != nil {
			plan.ID = *in.PlanID
		}
		if plan, err = usablePlan(ctx, q, c, plan.ID); err != nil {
			return err
		}
		people, err := q.ListClubPeople(ctx, dbgen.ListClubPeopleParams{MembershipID: id})
		if err != nil {
			return err
		}
		if len(people) > int(plan.MaxPeople) {
			return accounting.Field("plan_id", fmt.Sprintf("This plan is for at most %d. Take people off the membership first.", plan.MaxPeople))
		}
		if plan.Kind == corporate && m.ClubMembership.Company == nil {
			return accounting.Field("plan_id", "This plan is for companies.")
		}
		for _, x := range people {
			if !x.IsMain || c.AcceptsOutsiders {
				continue
			}
			resident := uuid.Nil
			if x.ResidentID != nil {
				resident = *x.ResidentID
			}
			if _, err := q.CurrentResident(ctx, dbgen.CurrentResidentParams{ID: resident, SocietyID: c.SocietyID}); database.IsNoRows(err) {
				return apperr.Conflict("NOT_A_RESIDENT", x.Name+" no longer owns or lives in a unit, and this club only accepts people who do.")
			} else if err != nil {
				return err
			}
		}
		start := accounting.Day(m.ClubStanding.LastDay.Time.AddDate(0, 0, 1))
		if start.Time.Before(today.Time) {
			start = today
		}
		if err := q.SetClubMembershipPlan(ctx, dbgen.SetClubMembershipPlanParams{PlanID: plan.ID, ID: id}); err != nil {
			return err
		}
		if err := addTerm(ctx, q, p, c, id, plan, start); err != nil {
			return err
		}
		if err := note(ctx, q, p.UserID, id, "renewed", nil); err != nil {
			return err
		}
		return record(ctx, q, p.UserID, c, "membership.renew", subjectMembership, id, m.MainName, map[string]any{"plan": plan.Name, "starts_on": start})
	})
}

type PeopleChange struct {
	// People are the others beside the main member. Whoever is missing is taken off.
	People  []NewPerson `json:"people"`
	Version int32       `json:"version"`
}

// SetPeople changes who shares a membership.
func (s *Service) SetPeople(ctx context.Context, p *authorization.Principal, id uuid.UUID, in PeopleChange) error {
	return s.changeMembership(ctx, p, id, authorization.ClubMembershipView, func(q *dbgen.Queries, c dbgen.ClubClub, m dbgen.GetClubMembershipRow) error {
		office, err := byMainOrOffice(ctx, q, p, c, id)
		if err != nil {
			return err
		}
		if isOver(m.ClubMembership.Status) {
			return apperr.Conflict("INVALID_TRANSITION", "This is no longer possible for this membership.")
		}
		if len(in.People)+1 > int(m.ClubPlan.MaxPeople) {
			return accounting.Field("people", fmt.Sprintf("This plan is for at most %d.", m.ClubPlan.MaxPeople))
		}
		if err := accounting.One(q.TouchClubMembership(ctx, dbgen.TouchClubMembershipParams{ID: id, Version: in.Version})); err != nil {
			return err
		}
		now, err := q.ListClubPeople(ctx, dbgen.ListClubPeopleParams{MembershipID: id})
		if err != nil {
			return err
		}
		home, err := household(ctx, q, p, c)
		if err != nil {
			return err
		}
		keep := []uuid.UUID{now[0].ID} // The main member comes first.
		var added []NewPerson
		for _, x := range in.People {
			if x.ID == nil {
				if !office && !slices.ContainsFunc(home, func(n Neighbour) bool { return x.ResidentID != nil && n.ID == *x.ResidentID }) {
					return accounting.Field("people", "Choose people of your household.")
				}
				added = append(added, x)
				continue
			}
			if !slices.ContainsFunc(now[1:], func(r dbgen.ListClubPeopleRow) bool { return r.ID == *x.ID }) {
				return accounting.Field("people", "One of these people is no longer on the membership.")
			}
			keep = append(keep, *x.ID)
		}
		if err := q.RemoveClubPeople(ctx, dbgen.RemoveClubPeopleParams{MembershipID: id, Keep: keep}); err != nil {
			return err
		}
		for _, x := range added {
			if err := enter(ctx, q, c, id, x, false); err != nil {
				return err
			}
		}
		if err := note(ctx, q, p.UserID, id, "people", nil); err != nil {
			return err
		}
		return record(ctx, q, p.UserID, c, "membership.people", subjectMembership, id, m.MainName, map[string]any{
			"added": len(added), "removed": len(now) - len(keep),
		})
	})
}
