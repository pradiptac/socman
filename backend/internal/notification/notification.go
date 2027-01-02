// Package notification tells people what concerns them: in the app, by email, on their devices and, when it
// is urgent, by SMS or WhatsApp. Other modules announce
// something in the transaction that makes it true; the worker then works out whom to tell. See ADR-0012
// and ADR-0026.
package notification

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/audit"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/language"
	"github.com/pradiptac/socman/backend/internal/platform/outbox"
	"github.com/pradiptac/socman/backend/internal/platform/reqctx"
	"github.com/pradiptac/socman/backend/internal/platform/secure"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// Events that this package handles.
const (
	EventAnnounced = "notification.announced"
	EventDelivery  = "notification.delivery"
	EventPhoneCode = "notification.phone_code"
)

// Topics. People can turn off the emails about all but the last.
const (
	Notices   = "notices"
	Meetings  = "meetings"
	Approvals = "approvals"
	Gate      = "gate"
	// Maintenance is about requests to the maintenance teams.
	Maintenance = "maintenance"
	// Bills are about what units owe and have paid.
	Bills = "bills"
	// Clubs are about memberships, bookings and events of clubs.
	Clubs = "clubs"
	// Purchasing is about requests, quotations, orders and contracts, also for vendors.
	Purchasing = "purchasing"
	// Staff is about shifts, leave and pay of people who work here.
	Staff = "staff"
	// Reports are the monthly ones that the person asked for.
	Reports = "reports"
	// Neighbours are about adverts, messages of neighbours and pets.
	Neighbours = "neighbours"
	// Requests are answers to what the person asked for.
	Requests = "requests"
)

// Subjects whose announcement can become pointless. See communications.still_matters.
const (
	SubjectNotice   = "notice"
	SubjectApproval = "approval"
	SubjectWaiting  = "waiting_visit"
	// SubjectEmergency is an alarm that is still open, and SubjectMaterial things that wait at a gate.
	SubjectEmergency = "emergency"
	SubjectMaterial  = "waiting_material"
	// SubjectPoll is a poll that is open.
	SubjectPoll = "poll"
)

// Announcement is something to tell people. It must hold nothing that not all of them may read.
type Announcement struct {
	SocietyID uuid.UUID `json:"society_id"`
	Topic     string    `json:"topic"`
	Title     string    `json:"title"`
	// Path is where the web client shows more.
	Path        string    `json:"path"`
	SubjectType string    `json:"subject_type"`
	SubjectID   uuid.UUID `json:"subject_id"`
	// AlwaysEmail overrules what people prefer.
	AlwaysEmail bool `json:"always_email"`
	// Urgent also goes by SMS or WhatsApp to those who agreed to it. Each of these costs money.
	Urgent bool `json:"urgent,omitempty"`

	// Kind takes the title from the words that the society chose, with Values filled in. See wording.go.
	Kind   string            `json:"kind,omitempty"`
	Values map[string]string `json:"values,omitempty"`

	// Permission addresses everyone who has it across the society, and AccountWide also those who have
	// it across the whole account. UserID addresses one person instead.
	Permission string `json:"permission,omitempty"`
	// OrElse is the permission to ask for instead when nobody has the first.
	OrElse      string     `json:"or_else,omitempty"`
	AccountWide bool       `json:"account_wide,omitempty"`
	UserID      *uuid.UUID `json:"user_id,omitempty"`
	// PollID addresses those who may answer a poll instead, or with Missing only those whose answer is missing.
	PollID  *uuid.UUID `json:"poll_id,omitempty"`
	Missing bool       `json:"missing,omitempty"`
	// Owners addresses everybody who owns a home of the society and has a login.
	Owners bool `json:"owners,omitempty"`
	// DepartmentID narrows Permission to those who have it for one team. A team without such a person
	// leaves it to the whole society.
	DepartmentID *uuid.UUID `json:"department_id,omitempty"`
	// ClubID narrows Permission to those who have it through a role in one club.
	ClubID *uuid.UUID `json:"club_id,omitempty"`
	// Except leaves out the person who did it.
	Except uuid.UUID `json:"except"`
}

// Announce queues the announcement in the caller's transaction.
func Announce(ctx context.Context, q *dbgen.Queries, tenantID uuid.UUID, a Announcement) error {
	return outbox.Add(ctx, q, outbox.Event{
		TenantID: &tenantID, Type: EventAnnounced, AggregateType: a.SubjectType, AggregateID: a.SubjectID, Payload: a,
	})
}

// Seen marks what a person was told about a record as read, because they opened the record itself.
func Seen(ctx context.Context, q *dbgen.Queries, userID uuid.UUID, subjectType string, subjectID uuid.UUID) error {
	return q.ReadNotificationsAbout(ctx, dbgen.ReadNotificationsAboutParams{UserID: userID, SubjectType: subjectType, SubjectID: subjectID})
}

// Service is a person's own inbox and settings in the active society, and what its office sets for all.
type Service struct {
	db  *database.DB
	box *secure.Box
	// pushKey is what browsers need before they take messages from us.
	pushKey string
	// apps are the services for the apps from the stores.
	apps []string
	// connected lists the channels for which there is a provider.
	connected map[string]bool
}

func NewService(db *database.DB, box *secure.Box, pushKey string, apps []string, sms, whatsApp bool) *Service {
	return &Service{db, box, pushKey, apps, map[string]bool{SMS: sms, WhatsApp: whatsApp}}
}

func (s *Service) Routes() []httpx.Route {
	one := endpoint.Record{Param: "notificationId", What: "notification"}
	society := endpoint.Record{Param: "societyId", What: "society"}
	route := func(method, path string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.SignedIn, Handler: h}
	}
	office := func(method, path, permission string, h httpx.HandlerFunc) httpx.Route {
		return httpx.Route{Method: method, Path: path, Access: httpx.Permitted, Permission: permission, Handler: h}
	}
	return []httpx.Route{
		route("GET", "/notifications", s.getInbox),
		route("GET", "/notifications/unread", endpoint.Mine(s.Unread)),
		route("POST", "/notifications/read", endpoint.MineAct(s.ReadAll)),
		route("POST", "/notifications/{notificationId}/read", endpoint.Do(one, s.Read)),
		route("GET", "/notification-preferences", endpoint.Mine(s.Preferences)),
		route("PATCH", "/notification-preferences", endpoint.MineAct(s.SetPreferences)),

		route("GET", "/push-device", endpoint.Mine(s.PushDevice)),
		route("PUT", "/push-device", endpoint.MineAct(s.AddPushDevice)),
		route("PUT", "/push-device/app", endpoint.MineAct(s.AddPushApp)),
		route("DELETE", "/push-device", endpoint.MineDo(s.RemovePushDevice)),
		route("GET", "/message-phone", endpoint.Mine(s.Phone)),
		route("PUT", "/message-phone", endpoint.MineAct(s.SetPhone)),
		route("DELETE", "/message-phone", endpoint.MineDo(s.RemovePhone)),
		route("POST", "/message-phone/confirm", endpoint.MineAct(s.ConfirmPhone)),

		office("GET", "/societies/{societyId}/message-templates", authorization.MessageManage, endpoint.Get(society, s.Templates)),
		office("PUT", "/societies/{societyId}/message-templates/{kind}", authorization.MessageManage, s.putTemplate),
		office("DELETE", "/societies/{societyId}/message-templates/{kind}", authorization.MessageManage, s.deleteTemplate),
		office("GET", "/societies/{societyId}/message-channels", authorization.ChannelManage, endpoint.Get(society, s.ChannelSettings)),
		office("PUT", "/societies/{societyId}/message-channels", authorization.ChannelManage, endpoint.Act(society, s.SetChannelSettings)),
		office("GET", "/societies/{societyId}/deliveries", authorization.MessageManage, endpoint.Get(society, s.Deliveries)),
		office("GET", "/societies/{societyId}/deliveries/failed", authorization.MessageManage, endpoint.Page(society, s.FailedDeliveries)),
		office("POST", "/societies/{societyId}/deliveries/retry", authorization.MessageManage, endpoint.Act(society, s.RetryDeliveries)),
	}
}

type Notification struct {
	ID        uuid.UUID  `json:"id"`
	Topic     string     `json:"topic"`
	Title     string     `json:"title"`
	Path      string     `json:"path"`
	CreatedAt time.Time  `json:"created_at"`
	ReadAt    *time.Time `json:"read_at"`
}

func (s *Service) getInbox(w http.ResponseWriter, r *http.Request) error {
	c, err := httpx.ParseCursor(r)
	if err != nil {
		return err
	}
	page, err := s.Inbox(r.Context(), authorization.FromContext(r.Context()), c)
	if err != nil {
		return err
	}
	return httpx.Page(w, r, page)
}

// Inbox lists what the person was told in the active society, newest first.
func (s *Service) Inbox(ctx context.Context, p *authorization.Principal, c httpx.Cursor) (page httpx.PageOf[Notification], err error) {
	err = s.inSociety(ctx, p, func(q *dbgen.Queries) error {
		rows, err := q.ListNotifications(ctx, dbgen.ListNotificationsParams{
			SocietyID: p.SocietyID, UserID: p.UserID, BeforeAt: c.BeforeAt, BeforeID: c.BeforeID, RowLimit: c.Fetch(),
		})
		page = httpx.NewPage(rows, c,
			func(r dbgen.CommunicationsNotification) (time.Time, uuid.UUID) { return r.CreatedAt, r.ID },
			func(r dbgen.CommunicationsNotification) Notification {
				return Notification{r.ID, r.Topic, language.Say(reqctx.From(ctx).Language, r.Title), r.Path, r.CreatedAt, r.ReadAt}
			})
		return err
	})
	return page, err
}

type Unread struct {
	Count int64 `json:"count"`
}

func (s *Service) Unread(ctx context.Context, p *authorization.Principal) (out Unread, err error) {
	err = s.inSociety(ctx, p, func(q *dbgen.Queries) error {
		out.Count, err = q.CountUnreadNotifications(ctx, dbgen.CountUnreadNotificationsParams{SocietyID: p.SocietyID, UserID: p.UserID})
		return err
	})
	return out, err
}

func (s *Service) Read(ctx context.Context, p *authorization.Principal, id uuid.UUID) error {
	return s.inSociety(ctx, p, func(q *dbgen.Queries) error {
		n, err := q.ReadNotification(ctx, dbgen.ReadNotificationParams{ID: id, SocietyID: p.SocietyID, UserID: p.UserID})
		if err == nil && n == 0 {
			err = apperr.NotFound("notification")
		}
		return err
	})
}

type ReadUntil struct {
	Until time.Time `json:"until"`
}

func (s *Service) ReadAll(ctx context.Context, p *authorization.Principal, in ReadUntil) error {
	return s.inSociety(ctx, p, func(q *dbgen.Queries) error {
		return q.ReadNotifications(ctx, dbgen.ReadNotificationsParams{SocietyID: p.SocietyID, UserID: p.UserID, Until: in.Until})
	})
}

// Preferences say which emails a person wants from the active society, and whether their devices show only
// what is urgent. The app shows everything either way.
type Preferences struct {
	NoticeEmails      bool `json:"notice_emails"`
	MeetingEmails     bool `json:"meeting_emails"`
	ApprovalEmails    bool `json:"approval_emails"`
	GateEmails        bool `json:"gate_emails"`
	MaintenanceEmails bool `json:"maintenance_emails"`
	BillEmails        bool `json:"bill_emails"`
	ClubEmails        bool `json:"club_emails"`
	PurchasingEmails  bool `json:"purchasing_emails"`
	StaffEmails       bool `json:"staff_emails"`
	PushUrgentOnly    bool `json:"push_urgent_only"`
}

func (s *Service) Preferences(ctx context.Context, p *authorization.Principal) (out Preferences, err error) {
	err = s.inSociety(ctx, p, func(q *dbgen.Queries) error {
		out, err = preferences(ctx, q, p)
		return err
	})
	return out, err
}

func preferences(ctx context.Context, q *dbgen.Queries, p *authorization.Principal) (Preferences, error) {
	row, err := q.GetMessagePreferences(ctx, dbgen.GetMessagePreferencesParams{SocietyID: p.SocietyID, UserID: p.UserID})
	if database.IsNoRows(err) {
		return Preferences{true, true, true, true, true, true, true, true, true, false}, nil
	}
	return Preferences{row.NoticeEmails, row.MeetingEmails, row.ApprovalEmails, row.GateEmails, row.MaintenanceEmails, row.BillEmails, row.ClubEmails, row.PurchasingEmails, row.StaffEmails, row.PushUrgentOnly}, err
}

// PreferencesChange leaves alone what it does not mention.
type PreferencesChange struct {
	NoticeEmails      *bool `json:"notice_emails"`
	MeetingEmails     *bool `json:"meeting_emails"`
	ApprovalEmails    *bool `json:"approval_emails"`
	GateEmails        *bool `json:"gate_emails"`
	MaintenanceEmails *bool `json:"maintenance_emails"`
	BillEmails        *bool `json:"bill_emails"`
	ClubEmails        *bool `json:"club_emails"`
	PurchasingEmails  *bool `json:"purchasing_emails"`
	StaffEmails       *bool `json:"staff_emails"`
	PushUrgentOnly    *bool `json:"push_urgent_only"`
}

func (s *Service) SetPreferences(ctx context.Context, p *authorization.Principal, change PreferencesChange) error {
	return s.inSociety(ctx, p, func(q *dbgen.Queries) error {
		before, err := preferences(ctx, q, p)
		if err != nil {
			return err
		}
		in := before
		for to, from := range map[*bool]*bool{
			&in.NoticeEmails: change.NoticeEmails, &in.MeetingEmails: change.MeetingEmails, &in.ApprovalEmails: change.ApprovalEmails,
			&in.GateEmails: change.GateEmails, &in.MaintenanceEmails: change.MaintenanceEmails,
			&in.BillEmails: change.BillEmails, &in.ClubEmails: change.ClubEmails,
			&in.PurchasingEmails: change.PurchasingEmails, &in.StaffEmails: change.StaffEmails,
			&in.PushUrgentOnly: change.PushUrgentOnly,
		} {
			if from != nil {
				*to = *from
			}
		}
		if before == in {
			return nil
		}
		if err := q.SetMessagePreferences(ctx, dbgen.SetMessagePreferencesParams{
			TenantID: p.TenantID, SocietyID: p.SocietyID, UserID: p.UserID,
			NoticeEmails: in.NoticeEmails, MeetingEmails: in.MeetingEmails, ApprovalEmails: in.ApprovalEmails,
			GateEmails: in.GateEmails, MaintenanceEmails: in.MaintenanceEmails, BillEmails: in.BillEmails, ClubEmails: in.ClubEmails,
			PurchasingEmails: in.PurchasingEmails, StaffEmails: in.StaffEmails, PushUrgentOnly: in.PushUrgentOnly,
		}); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{
			TenantID: &p.TenantID, SocietyID: &p.SocietyID, ActorID: &p.UserID, Action: "notification.preferences.update",
			ResourceType: "user", ResourceID: &p.UserID, Outcome: audit.Success,
			Metadata: map[string]any{
				"notice_emails": in.NoticeEmails, "meeting_emails": in.MeetingEmails, "approval_emails": in.ApprovalEmails,
				"gate_emails": in.GateEmails, "maintenance_emails": in.MaintenanceEmails, "bill_emails": in.BillEmails, "club_emails": in.ClubEmails,
				"purchasing_emails": in.PurchasingEmails, "staff_emails": in.StaffEmails, "push_urgent_only": in.PushUrgentOnly,
			},
		})
	})
}

// inSociety needs no permission: everyone may read what they were told themselves.
func (s *Service) inSociety(ctx context.Context, p *authorization.Principal, fn func(*dbgen.Queries) error) error {
	if p.SocietyID == uuid.Nil {
		return apperr.Conflict("NO_SOCIETY", "Choose a society first.")
	}
	return s.db.TenantTx(ctx, p.TenantID, fn)
}

// inOffice runs fn for those who handle the messages of a society.
func (s *Service) inOffice(ctx context.Context, p *authorization.Principal, id uuid.UUID, permission string, fn func(*dbgen.Queries) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, id)
		if err != nil {
			return err
		}
		if err := p.Require(permission, tenancy.At(society)); err != nil {
			return err
		}
		return fn(q)
	})
}

// record adds to the audit trail what someone set for a society.
func record(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, societyID uuid.UUID, action, what string, id uuid.UUID, metadata map[string]any) error {
	return audit.Record(ctx, q, audit.Event{
		TenantID: &p.TenantID, SocietyID: &societyID, ActorID: &p.UserID, Action: action,
		ResourceType: what, ResourceID: &id, Outcome: audit.Success, Metadata: metadata,
	})
}
