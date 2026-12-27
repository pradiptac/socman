package organization

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/manners"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// A group is a block, a sports team or anybody else who wants notices and polls of their own. A named resident
// looks after it. See ADR-0056.

const (
	groupActive = "active"
	groupClosed = "closed"
	asked       = "asked"
	member      = "member"
	mostMembers = 1000
)

type GroupListItem struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	// BuildingID is set where everyone of a building belongs to the group.
	BuildingID   *uuid.UUID `json:"building_id"`
	BuildingName string     `json:"building_name"`
	// AsksFirst means that whoever looks after the group decides who joins.
	AsksFirst bool   `json:"asks_first"`
	Status    string `json:"status"`
	People    int64  `json:"people"`
	// Member, Asked and Leads are about the reader.
	Member    bool     `json:"member"`
	Asked     bool     `json:"asked"`
	Leads     bool     `json:"leads"`
	LeadNames []string `json:"lead_names"`
}

type GroupList struct {
	Items []GroupListItem `json:"items"`
	// CanCreate says whether the reader may make groups.
	CanCreate bool `json:"can_create"`
}

func (s *Service) Groups(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out GroupList, err error) {
	err = s.inside(ctx, p, societyID, authorization.GroupView, func(q *dbgen.Queries, at authorization.Resource) error {
		out.CanCreate = p.Holds(authorization.GroupManage, at)
		rows, err := q.ListGroups(ctx, dbgen.ListGroupsParams{UserID: p.UserID, SocietyID: societyID, ClosedToo: p.HoldsToRead(authorization.GroupManage, at)})
		out.Items = httpx.Convert(rows, func(r dbgen.ListGroupsRow) GroupListItem { return GroupListItem(r) })
		return err
	})
	return out, err
}

type GroupMember struct {
	// ID is null for those who belong to it through their building.
	ID     *uuid.UUID `json:"id"`
	UserID uuid.UUID  `json:"user_id"`
	Name   string     `json:"name"`
	Units  []string   `json:"units"`
	Asked  bool       `json:"asked"`
	Leads  bool       `json:"leads"`
}

type GroupNotice struct {
	ID          uuid.UUID  `json:"id"`
	Title       string     `json:"title"`
	PublishedAt *time.Time `json:"published_at"`
}

type Group struct {
	GroupListItem
	Version int32 `json:"version"`
	// Members and Notices are empty for those who do not belong to the group.
	Members []GroupMember `json:"members"`
	Notices []GroupNotice `json:"notices"`
	// Can lists what the reader may do now: join, leave, write, change, close, reopen, choose_leads.
	Can []string `json:"can"`
}

// loadGroup also reports whether the reader sees what those see who manage the group.
func loadGroup(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID, permission string) (dbgen.GetGroupRow, bool, error) {
	g, err := q.GetGroup(ctx, dbgen.GetGroupParams{UserID: p.UserID, ID: id})
	x := g.OrganizationGroup
	if err := found(err, p, "group", x.SocietyID); err != nil {
		return g, false, err
	}
	if err := p.RequireSomewhere(authorization.GroupView); err != nil {
		return g, false, err
	}
	at := authorization.Resource{ID: x.ID, TenantID: x.TenantID, SocietyID: x.SocietyID, Owners: g.Leads}
	oversees := p.HoldsToRead(authorization.GroupManage, at)
	if !oversees && x.Status != groupActive {
		return g, false, apperr.NotFound("group")
	}
	if permission != authorization.GroupView {
		return g, oversees, p.Require(permission, at)
	}
	return g, oversees, nil
}

// office says whether the principal manages all groups, and not only the one that they look after.
func office(p *authorization.Principal, x dbgen.OrganizationGroup) bool {
	return p.Holds(authorization.GroupManage, authorization.Resource{TenantID: x.TenantID, SocietyID: x.SocietyID})
}

func (s *Service) Group(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Group, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		g, oversees, err := loadGroup(ctx, q, p, id, authorization.GroupView)
		if err != nil {
			return err
		}
		x := g.OrganizationGroup
		out = Group{
			GroupListItem: GroupListItem{x.ID, x.Name, x.Description, x.BuildingID, g.BuildingName, x.AsksFirst, x.Status, g.People, g.Member, g.Asked, slices.Contains(g.Leads, p.UserID), []string{}},
			Version:       x.Version, Members: []GroupMember{}, Notices: []GroupNotice{}, Can: []string{},
		}
		rows, err := q.ListGroupMembers(ctx, dbgen.ListGroupMembersParams{GroupID: id, SocietyID: x.SocietyID, RowLimit: mostMembers})
		if err != nil {
			return err
		}
		inside := g.Member || oversees
		for _, r := range rows {
			if r.Leads {
				out.LeadNames = append(out.LeadNames, r.DisplayName)
			}
			// Who asked to join concerns only whoever decides about it.
			if inside && (!r.Asked || oversees) {
				out.Members = append(out.Members, GroupMember{r.MemberID, *r.UserID, r.DisplayName, r.Units, r.Asked, r.Leads})
			}
		}
		if inside {
			notices, err := q.ListGroupNotices(ctx, dbgen.ListGroupNoticesParams{GroupID: &id, ReaderID: p.UserID})
			if err != nil {
				return err
			}
			out.Notices = httpx.Convert(notices, func(r dbgen.ListGroupNoticesRow) GroupNotice { return GroupNotice(r) })
		}
		if x.Status != groupActive {
			if office(p, x) {
				out.Can = append(out.Can, "reopen")
			}
			return nil
		}
		if x.BuildingID == nil {
			if g.Member || g.Asked {
				out.Can = append(out.Can, "leave")
			} else if lives, err := q.LivesHere(ctx, dbgen.LivesHereParams{SocietyID: x.SocietyID, UserID: p.UserID}); err != nil {
				return err
			} else if lives {
				out.Can = append(out.Can, "join")
			}
		}
		if p.Holds(authorization.GroupManage, authorization.Resource{TenantID: x.TenantID, SocietyID: x.SocietyID, Owners: g.Leads}) {
			out.Can = append(out.Can, "write", "change")
		}
		if office(p, x) {
			out.Can = append(out.Can, "close", "choose_leads")
		}
		return nil
	})
	return out, err
}

type NewGroup struct {
	Name        string     `json:"name"`
	Description *string    `json:"description"`
	BuildingID  *uuid.UUID `json:"building_id"`
	AsksFirst   bool       `json:"asks_first"`
	// LeadID is the login of the resident who looks after it.
	LeadID uuid.UUID `json:"lead_id"`
}

func checkGroup(name *string, description **string) error {
	*name, *description = strings.TrimSpace(*name), validate.Clean(*description)
	var v validate.Validator
	v.Text("name", *name, 100)
	v.Optional("description", *description, 1000)
	return v.Err()
}

func groupTaken(err error) error {
	if database.Violated(err) == "groups_one_per_name" {
		return apperr.Invalid(apperr.Detail{Field: "name", Message: "There is a group of this name already."})
	}
	return err
}

func (s *Service) CreateGroup(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewGroup, key string) (uuid.UUID, error) {
	return s.create(ctx, p, societyID, authorization.GroupManage, "society.group.create", key, in, func(q *dbgen.Queries) (uuid.UUID, error) {
		if err := checkGroup(&in.Name, &in.Description); err != nil {
			return uuid.Nil, err
		}
		if in.BuildingID != nil {
			in.AsksFirst = false
			if here, err := q.BuildingIsHere(ctx, dbgen.BuildingIsHereParams{ID: *in.BuildingID, SocietyID: societyID}); err != nil {
				return uuid.Nil, err
			} else if !here {
				return uuid.Nil, apperr.Invalid(apperr.Detail{Field: "building_id", Message: "Choose a building of this society."})
			}
		}
		id, err := q.AddGroup(ctx, dbgen.AddGroupParams{
			TenantID: p.TenantID, SocietyID: societyID, Name: in.Name, Description: in.Description, BuildingID: in.BuildingID, AsksFirst: in.AsksFirst, CreatedBy: p.UserID,
		})
		if err != nil {
			return id, groupTaken(err)
		}
		x := dbgen.OrganizationGroup{ID: id, TenantID: p.TenantID, SocietyID: societyID, Name: in.Name}
		if err := s.lead(ctx, q, p, x, in.LeadID, "lead_id"); err != nil {
			return id, err
		}
		return id, record(ctx, q, p, "society.group.create", "group", id, societyID, in.Name, map[string]any{"building": in.BuildingID, "asks_first": in.AsksFirst, "lead": in.LeadID})
	})
}

// lead makes a resident look after a group, and tells them.
func (s *Service) lead(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, x dbgen.OrganizationGroup, userID uuid.UUID, field string) error {
	if lives, err := q.LivesHere(ctx, dbgen.LivesHereParams{SocietyID: x.SocietyID, UserID: userID}); err != nil {
		return err
	} else if !lives {
		return apperr.Invalid(apperr.Detail{Field: field, Message: "Choose someone with a login who owns or lives in a unit here."})
	}
	if _, err := q.SaveGroupMember(ctx, dbgen.SaveGroupMemberParams{TenantID: x.TenantID, SocietyID: x.SocietyID, GroupID: x.ID, UserID: userID, Status: member, Leads: true}); err != nil {
		return err
	}
	return tellMember(ctx, q, x, userID, p.UserID, "You look after a group now: "+x.Name)
}

func tellMember(ctx context.Context, q *dbgen.Queries, x dbgen.OrganizationGroup, userID, except uuid.UUID, title string) error {
	if userID == except {
		return nil
	}
	return notification.Announce(ctx, q, x.TenantID, notification.Announcement{
		SocietyID: x.SocietyID, Topic: notification.Requests, UserID: &userID, Path: "/groups/" + x.ID.String(), SubjectType: "group", SubjectID: x.ID, Title: title,
	})
}

type GroupChange struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	AsksFirst   bool    `json:"asks_first"`
	// Status closes a group, or opens it again.
	Status  string `json:"status"`
	Version int32  `json:"version"`
}

// inGroup runs fn for a locked group.
func (s *Service) inGroup(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, dbgen.GetGroupRow) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		if _, _, err := loadGroup(ctx, q, p, id, permission); err != nil {
			return err
		}
		if _, err := q.LockGroup(ctx, id); err != nil {
			return err
		}
		// Again, as somebody else may have changed who looks after it.
		g, _, err := loadGroup(ctx, q, p, id, permission)
		if err != nil {
			return err
		}
		return fn(q, g)
	})
}

var errGroupClosed = apperr.Conflict("GROUP_CLOSED", "This group is closed.")

func (s *Service) UpdateGroup(ctx context.Context, p *authorization.Principal, id uuid.UUID, in GroupChange) error {
	return s.inGroup(ctx, p, id, authorization.GroupManage, func(q *dbgen.Queries, g dbgen.GetGroupRow) error {
		x := g.OrganizationGroup
		if err := checkGroup(&in.Name, &in.Description); err != nil {
			return err
		}
		var v validate.Validator
		v.OneOf("status", in.Status, groupActive, groupClosed)
		if err := v.Err(); err != nil {
			return err
		}
		// Whoever looks after a group cannot end it.
		if in.Status != x.Status && !office(p, x) {
			return apperr.Forbidden(authorization.GroupManage)
		}
		n, err := q.UpdateGroup(ctx, dbgen.UpdateGroupParams{
			Name: in.Name, Description: in.Description, AsksFirst: in.AsksFirst && x.BuildingID == nil, Status: in.Status, ID: id, Version: in.Version,
		})
		if err := one(n, err, apperr.StaleVersion()); err != nil {
			return groupTaken(err)
		}
		// Nobody has to be asked any more, so those who wait belong to it.
		if x.AsksFirst && !in.AsksFirst {
			waiting, err := q.AcceptEveryoneAsked(ctx, id)
			if err != nil {
				return err
			}
			for _, userID := range waiting {
				if err := tellMember(ctx, q, x, userID, p.UserID, "You belong to a group now: "+in.Name); err != nil {
					return err
				}
			}
		}
		return record(ctx, q, p, "society.group.update", "group", id, x.SocietyID, in.Name, map[string]any{"status": in.Status, "asks_first": in.AsksFirst})
	})
}

// JoinGroup makes the reader a member, or asks whoever looks after the group.
func (s *Service) JoinGroup(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.inGroup(ctx, p, id, authorization.GroupJoin, func(q *dbgen.Queries, g dbgen.GetGroupRow) error {
		x := g.OrganizationGroup
		if x.Status != groupActive {
			return errGroupClosed
		}
		if x.BuildingID != nil {
			return apperr.Conflict("BUILDING_GROUP", "This group is for everyone of a building, so nobody has to join.")
		}
		if lives, err := q.LivesHere(ctx, dbgen.LivesHereParams{SocietyID: x.SocietyID, UserID: p.UserID}); err != nil {
			return err
		} else if !lives {
			return apperr.Conflict("NOT_A_RESIDENT", "Only people who own or live in a unit here can join.")
		}
		if g.Member || g.Asked {
			return nil
		}
		status, title := member, ""
		if x.AsksFirst {
			status, title = asked, " would like to join your group: "
		}
		if _, err := q.SaveGroupMember(ctx, dbgen.SaveGroupMemberParams{TenantID: x.TenantID, SocietyID: x.SocietyID, GroupID: id, UserID: p.UserID, Status: status}); err != nil {
			return err
		}
		if title != "" {
			for _, lead := range g.Leads {
				if err := tellMember(ctx, q, x, lead, p.UserID, p.DisplayName+title+x.Name); err != nil {
					return err
				}
			}
			if len(g.Leads) == 0 {
				if err := notification.Announce(ctx, q, x.TenantID, notification.Announcement{
					SocietyID: x.SocietyID, Topic: notification.Requests, Permission: authorization.GroupManage, Path: "/groups/" + x.ID.String(),
					SubjectType: "group", SubjectID: x.ID, Title: "Someone wants to join a group that nobody looks after: " + x.Name, Except: p.UserID,
				}); err != nil {
					return err
				}
			}
		}
		return record(ctx, q, p, "society.group.join", "group", id, x.SocietyID, x.Name, map[string]any{"status": status})
	})
}

var errLastLead = apperr.Conflict("LAST_LEAD", "Somebody has to look after this group. The office chooses someone else first.")

func (s *Service) LeaveGroup(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.inGroup(ctx, p, id, authorization.GroupJoin, func(q *dbgen.Queries, g dbgen.GetGroupRow) error {
		x := g.OrganizationGroup
		if len(g.Leads) == 1 && g.Leads[0] == p.UserID && x.Status == groupActive {
			return errLastLead
		}
		n, err := q.RemoveGroupMember(ctx, dbgen.RemoveGroupMemberParams{GroupID: id, UserID: p.UserID})
		if err != nil || n == 0 {
			return err
		}
		return record(ctx, q, p, "society.group.leave", "group", id, x.SocietyID, x.Name, nil)
	})
}

type GroupLead struct {
	UserID uuid.UUID `json:"user_id"`
}

// AddGroupLead is for the office. It decides who looks after a group.
func (s *Service) AddGroupLead(ctx context.Context, p *authorization.Principal, id uuid.UUID, in GroupLead) error {
	return s.inGroup(ctx, p, id, authorization.GroupManage, func(q *dbgen.Queries, g dbgen.GetGroupRow) error {
		x := g.OrganizationGroup
		if !office(p, x) {
			return apperr.Forbidden(authorization.GroupManage)
		}
		if x.Status != groupActive {
			return errGroupClosed
		}
		if slices.Contains(g.Leads, in.UserID) {
			return nil
		}
		if err := s.lead(ctx, q, p, x, in.UserID, "user_id"); err != nil {
			return err
		}
		return record(ctx, q, p, "society.group.lead", "group", id, x.SocietyID, x.Name, map[string]any{"user_id": in.UserID})
	})
}

// inMember runs fn for someone who joined a group or asked to, for those who manage it.
func (s *Service) inMember(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(*dbgen.Queries, dbgen.GetGroupRow, dbgen.OrganizationGroupMember) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		m, err := q.GetGroupMember(ctx, id)
		if err := found(err, p, "member", m.OrganizationGroupMember.SocietyID); err != nil {
			return err
		}
		of := m.OrganizationGroupMember.GroupID
		if _, manages, err := loadGroup(ctx, q, p, of, authorization.GroupView); err != nil {
			return err
		} else if !manages {
			return apperr.NotFound("member")
		}
		if _, err := q.LockGroup(ctx, of); err != nil {
			return err
		}
		// Again, as somebody else may have changed who belongs to it and who looks after it.
		if m, err = q.GetGroupMember(ctx, id); err != nil {
			return found(err, p, "member", uuid.Nil)
		}
		g, _, err := loadGroup(ctx, q, p, of, authorization.GroupManage)
		if err != nil {
			return err
		}
		return fn(q, g, m.OrganizationGroupMember)
	})
}

func (s *Service) AcceptGroupMember(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.inMember(ctx, p, id, func(q *dbgen.Queries, g dbgen.GetGroupRow, m dbgen.OrganizationGroupMember) error {
		x := g.OrganizationGroup
		n, err := q.AcceptGroupMember(ctx, id)
		if err := one(n, err, apperr.Conflict("INVALID_TRANSITION", "This is decided already.")); err != nil {
			return err
		}
		if err := tellMember(ctx, q, x, m.UserID, p.UserID, "You belong to a group now: "+x.Name); err != nil {
			return err
		}
		return record(ctx, q, p, "society.group.accept", "group", x.ID, x.SocietyID, x.Name, map[string]any{"user_id": m.UserID})
	})
}

// RemoveGroupMember declines someone who asked, or takes a member out. Of a lead it takes only that.
func (s *Service) RemoveGroupMember(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.inMember(ctx, p, id, func(q *dbgen.Queries, g dbgen.GetGroupRow, m dbgen.OrganizationGroupMember) error {
		x := g.OrganizationGroup
		title, action := "You no longer belong to a group: "+x.Name, "society.group.remove"
		switch {
		case m.Leads:
			if !office(p, x) {
				return apperr.Conflict("LEAD_STAYS", "Only the office can change who looks after a group.")
			}
			if len(g.Leads) == 1 && g.Leads[0] == m.UserID && x.Status == groupActive {
				return errLastLead
			}
			title, action = "You no longer look after a group: "+x.Name, "society.group.unlead"
		case m.Status == asked:
			title, action = "You were not added to a group: "+x.Name, "society.group.decline"
		}
		var err error
		if m.Leads && x.BuildingID == nil {
			err = q.StopLeading(ctx, id)
		} else {
			_, err = q.RemoveGroupMember(ctx, dbgen.RemoveGroupMemberParams{GroupID: x.ID, UserID: m.UserID})
		}
		if err != nil {
			return err
		}
		if err := tellMember(ctx, q, x, m.UserID, p.UserID, title); err != nil {
			return err
		}
		return record(ctx, q, p, action, "group", x.ID, x.SocietyID, x.Name, map[string]any{"user_id": m.UserID})
	})
}

type NewGroupNotice struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

// WriteToGroup publishes a notice at once. Its wording is final, like that of every notice.
func (s *Service) WriteToGroup(ctx context.Context, p *authorization.Principal, id uuid.UUID, in NewGroupNotice, key string) (notice uuid.UUID, err error) {
	err = s.inGroup(ctx, p, id, authorization.GroupManage, func(q *dbgen.Queries, g dbgen.GetGroupRow) error {
		x := g.OrganizationGroup
		notice, err = idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: "society.group.write", TenantID: &p.TenantID, ActorID: p.UserID, Input: []any{id, in}}, func() (uuid.UUID, error) {
			if x.Status != groupActive {
				return uuid.Nil, errGroupClosed
			}
			in.Title, in.Body = strings.TrimSpace(in.Title), strings.TrimSpace(in.Body)
			var v validate.Validator
			v.Text("title", in.Title, maxTitle)
			v.Text("body", in.Body, maxBody)
			if err := v.Err(); err != nil {
				return uuid.Nil, err
			}
			byLead, writer := !office(p, x), uuid.Nil
			if byLead {
				writer = p.UserID
			}
			if err := manners.Check(ctx, q, x.SocietyID, writer, manners.Text{Field: "title", Words: in.Title}, manners.Text{Field: "body", Words: in.Body}); err != nil {
				return uuid.Nil, err
			}
			made, err := q.AddGroupNotice(ctx, dbgen.AddGroupNoticeParams{TenantID: x.TenantID, SocietyID: x.SocietyID, Title: in.Title, Body: in.Body, GroupID: &id, ByLead: byLead, CreatedBy: p.UserID})
			if err != nil {
				return made, err
			}
			if _, err := q.PublishNotice(ctx, dbgen.PublishNoticeParams{PublishedBy: p.UserID, ID: made}); err != nil {
				return made, err
			}
			if err := notification.Announce(ctx, q, x.TenantID, notification.Announcement{
				SocietyID: x.SocietyID, Topic: notification.Notices, Path: "/notices/" + made.String(), SubjectType: notification.SubjectNotice, SubjectID: made,
				Title: x.Name + ": " + in.Title, Permission: authorization.NoticeView, Except: p.UserID,
			}); err != nil {
				return made, err
			}
			return made, record(ctx, q, p, "society.notice.publish", "notice", made, x.SocietyID, in.Title, map[string]any{"group": x.Name})
		})
		return err
	})
	return notice, err
}

// WithdrawGroupNotice is for whoever looks after the group. The office withdraws it like any other notice.
func (s *Service) WithdrawGroupNotice(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Reason) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		n, err := q.GetNotice(ctx, dbgen.GetNoticeParams{UserID: &p.UserID, ID: id})
		if err := found(err, p, "notice", n.SocietyID); err != nil {
			return err
		}
		if n.GroupID == nil {
			return apperr.NotFound("notice")
		}
		if _, manages, err := loadGroup(ctx, q, p, *n.GroupID, authorization.GroupView); err != nil || !manages {
			if err != nil {
				return err
			}
			return apperr.NotFound("notice")
		}
		return withdraw(ctx, q, p, n, in)
	})
}

type Someone struct {
	UserID uuid.UUID `json:"user_id"`
	Name   string    `json:"name"`
	Units  string    `json:"units"`
}

type People struct {
	Items []Someone `json:"items"`
}

// findPeople is for the office, to choose who looks after a group.
func (s *Service) findPeople(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		ctx, p := r.Context(), authorization.FromContext(r.Context())
		societyID, err := httpx.PathID(r, rec.Param, rec.What)
		if err != nil {
			return err
		}
		out := People{Items: []Someone{}}
		if err := s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
			society, err := tenancy.LoadSociety(ctx, q, p, societyID)
			if err != nil {
				return err
			}
			if err := p.Require(authorization.GroupManage, tenancy.At(society)); err != nil {
				return err
			}
			text := strings.TrimSpace(r.URL.Query().Get("q"))
			if text == "" || len(text) > 100 {
				return nil
			}
			rows, err := q.FindUnitPeople(ctx, dbgen.FindUnitPeopleParams{SocietyID: societyID, Words: text})
			out.Items = httpx.Convert(rows, func(x dbgen.FindUnitPeopleRow) Someone { return Someone{x.ID, x.DisplayName, x.Units} })
			return err
		}); err != nil {
			return err
		}
		return httpx.OK(w, r, http.StatusOK, out)
	}
}
