// Package organization is how a society governs itself: committees and terms, meetings and minutes,
// resolutions, and notices.
package organization

import (
	"context"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/accounting"
	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/idempotency"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

const (
	maxTitle = 200
	maxBody  = 20000
)

type Service struct {
	db    *database.DB
	books *accounting.Service
}

func NewService(db *database.DB) *Service { return &Service{db, accounting.NewService(db)} }

func (s *Service) Routes() []httpx.Route {
	society := endpoint.Record{Param: "societyId", What: "society"}
	committee := endpoint.Record{Param: "committeeId", What: "committee"}
	term := endpoint.Record{Param: "committeeMemberId", What: "committee term"}
	meeting := endpoint.Record{Param: "meetingId", What: "meeting"}
	resolution := endpoint.Record{Param: "resolutionId", What: "resolution"}
	handover := endpoint.Record{Param: "handoverId", What: "handing over"}
	notice := endpoint.Record{Param: "noticeId", What: "notice"}
	// The two people of a handing over need no permission for it, whatever their role is. The service knows who they are.
	mine := func(method, path string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.SignedIn, Handler: h}
	}
	route := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.Permitted, Permission: permission, Handler: h}
	}
	view, manage, approve := authorization.CommitteeView, authorization.CommitteeManage, authorization.ResolutionApprove
	read, write, publish := authorization.NoticeView, authorization.NoticeCreate, authorization.NoticePublish
	department := endpoint.Record{Param: "departmentId", What: "team"}
	group := endpoint.Record{Param: "groupId", What: "group"}
	task := endpoint.Record{Param: "officeTaskId", What: "task"}
	groupMember := endpoint.Record{Param: "groupMemberId", What: "member"}
	see, lead := authorization.GroupView, authorization.GroupManage
	return []httpx.Route{
		route("GET", "/societies/{societyId}/departments", authorization.DepartmentView, endpoint.Get(society, s.Departments)),
		route("POST", "/societies/{societyId}/departments", authorization.DepartmentManage, endpoint.Create(society, s.AddDepartment)),
		route("PATCH", "/departments/{departmentId}", authorization.DepartmentManage, endpoint.Act(department, s.UpdateDepartment)),

		route("GET", "/societies/{societyId}/committees", view, endpoint.Get(society, s.Committees)),
		route("POST", "/societies/{societyId}/committees", manage, endpoint.Create(society, s.CreateCommittee)),
		route("GET", "/committees/{committeeId}", view, endpoint.Get(committee, s.Committee)),
		route("PATCH", "/committees/{committeeId}", manage, endpoint.Act(committee, s.UpdateCommittee)),
		route("POST", "/committees/{committeeId}/members", manage, endpoint.Create(committee, s.StartTerm)),
		route("POST", "/committee-members/{committeeMemberId}/end", manage, endpoint.Act(term, s.EndTerm)),

		route("GET", "/societies/{societyId}/meetings", view, endpoint.Page(society, s.Meetings)),
		route("POST", "/societies/{societyId}/meetings", manage, endpoint.CreateOnce(society, s.CreateMeeting)),
		route("GET", "/meetings/{meetingId}", view, endpoint.Get(meeting, s.Meeting)),
		route("PATCH", "/meetings/{meetingId}", manage, endpoint.Act(meeting, s.UpdateMeeting)),
		route("POST", "/meetings/{meetingId}/cancel", manage, endpoint.Act(meeting, s.CancelMeeting)),
		route("POST", "/meetings/{meetingId}/minutes", manage, endpoint.Act(meeting, s.RecordMinutes)),

		route("GET", "/meetings/{meetingId}/folder", view, endpoint.Get(meeting, s.Folder)),
		route("POST", "/meetings/{meetingId}/papers", manage, endpoint.Act(meeting, s.PreparePapers)),
		route("POST", "/meetings/{meetingId}/papers/share", manage, endpoint.Act(meeting, s.SharePapers)),
		route("PUT", "/meetings/{meetingId}/attendance", manage, endpoint.Act(meeting, s.NoteAttendance)),
		route("POST", "/meetings/{meetingId}/attendance/remove", manage, endpoint.Act(meeting, s.RemoveAttendance)),

		route("GET", "/societies/{societyId}/tasks", authorization.TaskView, endpoint.Get(society, s.Tasks)),
		route("POST", "/societies/{societyId}/tasks", authorization.TaskManage, endpoint.CreateOnce(society, s.AddTask)),
		route("GET", "/societies/{societyId}/closed-tasks", authorization.TaskView, endpoint.Page(society, s.ClosedTasks)),
		route("GET", "/societies/{societyId}/task-people", authorization.TaskManage, endpoint.Get(society, s.TaskPeople)),
		route("GET", "/meetings/{meetingId}/tasks", authorization.TaskView, endpoint.Get(meeting, s.MeetingTasks)),
		route("GET", "/resolutions/{resolutionId}/tasks", authorization.TaskView, endpoint.Get(resolution, s.ResolutionTasks)),
		route("GET", "/tasks/{officeTaskId}", authorization.TaskView, endpoint.Get(task, s.Task)),
		route("PATCH", "/tasks/{officeTaskId}", authorization.TaskManage, endpoint.Act(task, s.UpdateTask)),
		route("POST", "/tasks/{officeTaskId}/notes", authorization.TaskView, endpoint.Act(task, s.AddTaskNote)),
		route("POST", "/tasks/{officeTaskId}/done", authorization.TaskView, endpoint.Act(task, s.TaskDone)),
		route("POST", "/tasks/{officeTaskId}/drop", authorization.TaskManage, endpoint.Act(task, s.DropTask)),
		route("POST", "/tasks/{officeTaskId}/reopen", authorization.TaskManage, endpoint.Act(task, s.ReopenTask)),

		mine("GET", "/societies/{societyId}/handovers", endpoint.Get(society, s.Handovers)),
		route("POST", "/societies/{societyId}/handovers", authorization.HandoverManage, endpoint.CreateOnce(society, s.StartHandover)),
		route("GET", "/societies/{societyId}/handover-people", authorization.HandoverManage, s.getHandoverPeople(society)),
		mine("GET", "/handovers/{handoverId}", endpoint.Get(handover, s.Handover)),
		mine("POST", "/handovers/{handoverId}/hand-over", endpoint.Act(handover, s.HandOver)),
		mine("POST", "/handovers/{handoverId}/accept", endpoint.Act(handover, s.AcceptHandover)),
		route("POST", "/handovers/{handoverId}/cancel", authorization.HandoverManage, endpoint.Act(handover, s.CancelHandover)),

		route("GET", "/societies/{societyId}/resolutions", view, endpoint.Page(society, s.Resolutions)),
		route("POST", "/societies/{societyId}/resolutions", manage, endpoint.CreateOnce(society, s.CreateResolution)),
		route("GET", "/resolutions/{resolutionId}", view, endpoint.Get(resolution, s.Resolution)),
		route("PATCH", "/resolutions/{resolutionId}", manage, endpoint.Act(resolution, s.UpdateResolution)),
		route("POST", "/resolutions/{resolutionId}/submit", manage, endpoint.Do(resolution, s.SubmitResolution)),
		route("POST", "/resolutions/{resolutionId}/approve", approve, endpoint.Do(resolution, s.ApproveResolution)),
		route("POST", "/resolutions/{resolutionId}/reject", approve, endpoint.Act(resolution, s.RejectResolution)),
		route("POST", "/resolutions/{resolutionId}/publish", manage, endpoint.Do(resolution, s.PublishResolution)),
		route("POST", "/resolutions/{resolutionId}/withdraw", manage, endpoint.Do(resolution, s.WithdrawResolution)),

		route("GET", "/societies/{societyId}/notices", read, endpoint.Page(society, s.Notices)),
		route("POST", "/societies/{societyId}/notices", write, endpoint.CreateOnce(society, s.CreateNotice)),
		route("GET", "/notices/{noticeId}", read, endpoint.Get(notice, s.Notice)),
		route("PATCH", "/notices/{noticeId}", write, endpoint.Act(notice, s.UpdateNotice)),
		route("POST", "/notices/{noticeId}/publish", publish, endpoint.Do(notice, s.PublishNotice)),
		route("POST", "/notices/{noticeId}/withdraw", publish, endpoint.Act(notice, s.WithdrawNotice)),
		route("POST", "/notices/{noticeId}/read", read, endpoint.Act(notice, s.ReadNotice)),
		route("POST", "/notices/{noticeId}/deliveries/retry", publish, endpoint.Do(notice, s.RetryNotice)),

		route("GET", "/societies/{societyId}/groups", see, endpoint.Get(society, s.Groups)),
		route("POST", "/societies/{societyId}/groups", lead, endpoint.CreateOnce(society, s.CreateGroup)),
		route("GET", "/societies/{societyId}/unit-people", lead, s.findPeople(society)),
		route("GET", "/groups/{groupId}", see, endpoint.Get(group, s.Group)),
		route("PATCH", "/groups/{groupId}", lead, endpoint.Act(group, s.UpdateGroup)),
		route("POST", "/groups/{groupId}/join", authorization.GroupJoin, endpoint.Do(group, s.JoinGroup)),
		route("POST", "/groups/{groupId}/leave", authorization.GroupJoin, endpoint.Do(group, s.LeaveGroup)),
		route("POST", "/groups/{groupId}/leads", lead, endpoint.Act(group, s.AddGroupLead)),
		route("POST", "/groups/{groupId}/notices", lead, endpoint.CreateOnce(group, s.WriteToGroup)),
		route("POST", "/group-notices/{noticeId}/withdraw", lead, endpoint.Act(notice, s.WithdrawGroupNotice)),
		route("POST", "/group-members/{groupMemberId}/accept", lead, endpoint.Do(groupMember, s.AcceptGroupMember)),
		route("DELETE", "/group-members/{groupMemberId}", lead, endpoint.Do(groupMember, s.RemoveGroupMember)),
	}
}

type Reason struct {
	Reason string `json:"reason"`
}

func (in Reason) check() error {
	var v validate.Validator
	v.Text("reason", in.Reason, 500)
	return v.Err()
}

// inside is inSociety for what everyone who works anywhere in the society may read, also when their role
// counts for one team only.
func (s *Service) inside(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, authorization.Resource) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, id)
		if err != nil {
			return err
		}
		if err := p.RequireSomewhere(permission); err != nil {
			return err
		}
		return fn(q, tenancy.At(society))
	})
}

// inSociety runs fn for a list or a new record of a society, once the principal may do it there.
func (s *Service) inSociety(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries, authorization.Resource) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, id)
		if err != nil {
			return err
		}
		at := tenancy.At(society)
		if err := p.Require(permission, at); err != nil {
			return err
		}
		return fn(q, at)
	})
}

// create is inSociety for a record that a repeated request must not create twice.
func (s *Service) create(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, permission, operation, key string, in any,
	fn func(*dbgen.Queries) (uuid.UUID, error),
) (id uuid.UUID, err error) {
	err = s.inSociety(ctx, p, societyID, permission, func(q *dbgen.Queries, _ authorization.Resource) error {
		id, err = idempotency.Do(ctx, q, idempotency.Request{Key: key, Operation: operation, TenantID: &p.TenantID, ActorID: p.UserID, Input: []any{societyID, in}},
			func() (uuid.UUID, error) { return fn(q) })
		return err
	})
	return id, err
}

// reach checks that a loaded record exists, lies in the session's society, and may be used.
func reach(err error, p *authorization.Principal, permission, what string, id, tenantID, societyID uuid.UUID) error {
	if err := found(err, p, what, societyID); err != nil {
		return err
	}
	return p.Require(permission, authorization.Resource{ID: id, TenantID: tenantID, SocietyID: societyID})
}

func found(err error, p *authorization.Principal, what string, societyID uuid.UUID) error {
	if database.IsNoRows(err) || err == nil && p.SocietyID != uuid.Nil && p.SocietyID != societyID {
		return apperr.NotFound(what)
	}
	return err
}

// one turns "no row changed" into a conflict.
func one(n int64, err error, otherwise *apperr.Error) error {
	if err == nil && n == 0 {
		return otherwise
	}
	return err
}

func record(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, action, kind string, id, societyID uuid.UUID, target string, meta map[string]any) error {
	if meta == nil {
		meta = map[string]any{}
	}
	if target != "" {
		meta["target"] = target
	}
	return audit.Record(ctx, q, audit.Event{
		TenantID: &p.TenantID, SocietyID: &societyID, ActorID: &p.UserID, Action: action,
		ResourceType: kind, ResourceID: &id, Outcome: audit.Success, Metadata: meta,
	})
}

var errNotDraft = apperr.Conflict("NOT_A_DRAFT", "Only a draft can be changed.")
