package organization

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/pradiptac/socman/backend/internal/approval"
	"github.com/pradiptac/socman/backend/internal/authorization"
	"github.com/pradiptac/socman/backend/internal/dbgen"
	"github.com/pradiptac/socman/backend/internal/endpoint"
	"github.com/pradiptac/socman/backend/internal/notification"
	"github.com/pradiptac/socman/backend/internal/platform/apperr"
	"github.com/pradiptac/socman/backend/internal/platform/database"
	"github.com/pradiptac/socman/backend/internal/platform/httpx"
	"github.com/pradiptac/socman/backend/internal/platform/validate"
	"github.com/pradiptac/socman/backend/internal/tenancy"
)

// What becomes of handing over an office. Neither step gives or takes a right: People and roles does that. See ADR-0086.
const (
	started    = "started"
	handedOver = "handed_over"
	accepted   = "accepted"
)

// maxPeople is more than any society has in its offices, at its gates and in its teams.
const maxPeople = 1000

// endsSoon is how far the list of contracts looks ahead.
const endsSoon = 90

type HandoverListItem struct {
	ID           uuid.UUID  `json:"id"`
	Office       string     `json:"office"`
	Status       string     `json:"status"`
	StartedAt    time.Time  `json:"started_at"`
	HandedOverAt *time.Time `json:"handed_over_at"`
	AcceptedAt   *time.Time `json:"accepted_at"`
	From         string     `json:"from"`
	To           string     `json:"to"`
}

// Handovers lists them for those who manage them, and everybody else their own.
func (s *Service) Handovers(ctx context.Context, p *authorization.Principal, societyID uuid.UUID) (out []HandoverListItem, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		society, err := tenancy.LoadSociety(ctx, q, p, societyID)
		if err != nil {
			return err
		}
		rows, err := q.ListHandovers(ctx, dbgen.ListHandoversParams{SocietyID: societyID, Everything: p.Holds(authorization.HandoverView, tenancy.At(society)), UserID: p.UserID})
		out = httpx.Convert(rows, func(r dbgen.ListHandoversRow) HandoverListItem {
			return HandoverListItem{r.ID, r.Office, r.Status, r.CreatedAt, r.HandedOverAt, r.AcceptedAt, r.FromName, r.ToName}
		})
		return err
	})
	return out, err
}

type HandoverPerson struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

func (s *Service) getHandoverPeople(rec endpoint.Record) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		search := strings.TrimSpace(r.URL.Query().Get("search"))
		return endpoint.Get(rec, func(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out []HandoverPerson, err error) {
			err = s.inSociety(ctx, p, id, authorization.HandoverManage, func(q *dbgen.Queries, _ authorization.Resource) error {
				rows, err := q.ListHandoverPeople(ctx, dbgen.ListHandoverPeopleParams{SocietyID: &id, Search: search})
				out = httpx.Convert(rows, func(r dbgen.ListHandoverPeopleRow) HandoverPerson { return HandoverPerson{r.ID, r.DisplayName} })
				return err
			})
			return out, err
		})(w, r)
	}
}

type NewHandover struct {
	Office string    `json:"office"`
	From   uuid.UUID `json:"from"`
	To     uuid.UUID `json:"to"`
}

func (s *Service) StartHandover(ctx context.Context, p *authorization.Principal, societyID uuid.UUID, in NewHandover, key string) (uuid.UUID, error) {
	return s.create(ctx, p, societyID, authorization.HandoverManage, "society.handover.start", key, in, func(q *dbgen.Queries) (uuid.UUID, error) {
		in.Office = strings.Join(strings.Fields(in.Office), " ")
		var v validate.Validator
		v.Text("office", in.Office, 80)
		v.Check(in.From != in.To, "to", "Choose two different people.")
		people, err := q.KnownInSociety(ctx, dbgen.KnownInSocietyParams{SocietyID: &societyID, People: []uuid.UUID{in.From, in.To}})
		if err != nil {
			return uuid.Nil, err
		}
		v.Check(slices.Contains(people, in.From), "from", "Choose somebody of this society who has a login.")
		v.Check(slices.Contains(people, in.To), "to", "Choose somebody of this society who has a login.")
		if err := v.Err(); err != nil {
			return uuid.Nil, err
		}
		id, err := q.StartHandover(ctx, dbgen.StartHandoverParams{TenantID: p.TenantID, SocietyID: societyID, Office: in.Office, FromUser: in.From, ToUser: in.To, CreatedBy: p.UserID})
		if err != nil {
			return id, err
		}
		h := dbgen.OrganizationHandover{ID: id, TenantID: p.TenantID, SocietyID: societyID}
		if err := tell(ctx, q, p, h, in.From, "Please hand over your office: "+in.Office); err != nil {
			return id, err
		}
		if err := tell(ctx, q, p, h, in.To, "You take over an office: "+in.Office); err != nil {
			return id, err
		}
		return id, record(ctx, q, p, "society.handover.start", "handover", id, societyID, in.Office, nil)
	})
}

func tell(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, h dbgen.OrganizationHandover, to uuid.UUID, title string) error {
	return notification.Announce(ctx, q, h.TenantID, notification.Announcement{
		SocietyID: h.SocietyID, Topic: notification.Requests, Title: title, Path: "/handovers/" + h.ID.String(),
		SubjectType: "handover", SubjectID: h.ID, UserID: &to, Except: p.UserID,
	})
}

type WaitingFor struct {
	Summary string    `json:"summary"`
	Since   time.Time `json:"since"`
}

type EndingContract struct {
	Name   string      `json:"name"`
	EndsOn pgtype.Date `json:"ends_on"`
}

type HeldMoney struct {
	Name          string      `json:"name"`
	Kind          string      `json:"kind"`
	BalanceMinor  int64       `json:"balance_minor"`
	ComparedUntil pgtype.Date `json:"compared_until"`
}

type PersonWithAccess struct {
	UserID uuid.UUID `json:"user_id"`
	Name   string    `json:"name"`
	Roles  string    `json:"roles"`
}

// OpenTask is a task of the person who leaves.
type OpenTask struct {
	Title string      `json:"title"`
	DueOn pgtype.Date `json:"due_on"`
}

// OpenMatters is what stands open at an office. A part is null when the person who handed over could not see it, which
// is not the same as nothing. Partly names those of which they saw only some.
type OpenMatters struct {
	Approvals    []WaitingFor       `json:"approvals"`
	Contracts    []EndingContract   `json:"contracts"`
	Money        []HeldMoney        `json:"money"`
	Currency     string             `json:"currency"`
	OpenRequests *int64             `json:"open_requests"`
	Access       []PersonWithAccess `json:"access"`
	// Tasks are those of the person who leaves. Null in lists from before there were tasks.
	Tasks  []OpenTask `json:"tasks"`
	Partly []string   `json:"partly"`
}

type Handover struct {
	HandoverListItem
	FromUserID    uuid.UUID `json:"from_user_id"`
	ToUserID      uuid.UUID `json:"to_user_id"`
	Words         *string   `json:"words"`
	HandedOverBy  *string   `json:"handed_over_by"`
	AcceptedWords *string   `json:"accepted_words"`
	CancelReason  *string   `json:"cancel_reason"`
	// Content is what was open when it was handed over, and before that what is open now, for the person who can hand over.
	Content     *OpenMatters `json:"content"`
	CanHandOver bool         `json:"can_hand_over"`
	CanAccept   bool         `json:"can_accept"`
	CanCancel   bool         `json:"can_cancel"`
}

func (s *Service) Handover(ctx context.Context, p *authorization.Principal, id uuid.UUID) (out Handover, err error) {
	err = s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		r, at, err := loadHandover(ctx, q, p, id)
		if err != nil {
			return err
		}
		h := r.OrganizationHandover
		manages, open := p.Holds(authorization.HandoverManage, at), h.Status == started || h.Status == handedOver
		out = Handover{
			HandoverListItem: HandoverListItem{h.ID, h.Office, h.Status, h.CreatedAt, h.HandedOverAt, h.AcceptedAt, r.FromName, r.ToName},
			FromUserID:       h.FromUser, ToUserID: h.ToUser, Words: h.Words, HandedOverBy: r.HandedOverByName, AcceptedWords: h.AcceptedWords, CancelReason: h.CancelReason,
			CanHandOver: h.Status == started && mayHandOver(p, h, manages), CanAccept: h.Status == handedOver && h.ToUser == p.UserID, CanCancel: open && manages,
		}
		if h.Content != nil {
			out.Content = &OpenMatters{}
			if err := json.Unmarshal(h.Content, out.Content); err != nil {
				return err
			}
			// The two people have it from each other. Somebody else sees what they can see elsewhere.
			if !oneOfThem(p, h) {
				hide(p, at, out.Content)
			}
		} else if out.CanHandOver {
			now, err := openMatters(ctx, q, p, h)
			if err != nil {
				return err
			}
			out.Content = &now
		}
		return notification.Seen(ctx, q, p.UserID, "handover", id)
	})
	return out, err
}

// refused says in words why, where no permission is missing.
func refused(message string) error {
	e := apperr.Forbidden(authorization.HandoverView)
	e.Message = message
	return e
}

func oneOfThem(p *authorization.Principal, h dbgen.OrganizationHandover) bool {
	return p.UserID == h.FromUser || p.UserID == h.ToUser
}

// hide takes away the parts of somebody else's list that the reader has no right to see.
func hide(p *authorization.Principal, at authorization.Resource, m *OpenMatters) {
	if !p.Holds(authorization.ApprovalOversee, at) {
		m.Approvals = nil
	}
	if !p.Holds(authorization.ContractManage, at) || !p.Holds(authorization.VendorContractView, at) {
		m.Contracts = nil
	}
	if !p.Holds(authorization.ReportView, at) {
		m.Money = nil
	}
	if !p.Holds(authorization.TaskView, at) {
		m.Tasks = nil
	}
}

// mayHandOver is for the person who leaves. If they are gone, somebody who manages it can do it for them, but never the one who
// takes over: then nobody else would have looked.
func mayHandOver(p *authorization.Principal, h dbgen.OrganizationHandover, manages bool) bool {
	return p.UserID == h.FromUser || manages && p.UserID != h.ToUser
}

func loadHandover(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, id uuid.UUID) (dbgen.GetHandoverRow, authorization.Resource, error) {
	r, err := q.GetHandover(ctx, id)
	h := r.OrganizationHandover
	at := authorization.Resource{ID: h.ID, TenantID: h.TenantID, SocietyID: h.SocietyID}
	if database.IsNoRows(err) || err == nil && (h.SocietyID != p.SocietyID || !oneOfThem(p, h) && !p.Holds(authorization.HandoverView, at)) {
		return r, at, apperr.NotFound("handing over")
	}
	return r, at, err
}

// openMatters gathers what stands open, as far as the principal can see it elsewhere.
func openMatters(ctx context.Context, q *dbgen.Queries, p *authorization.Principal, h dbgen.OrganizationHandover) (out OpenMatters, err error) {
	at := authorization.Resource{TenantID: h.TenantID, SocietyID: h.SocietyID}
	out.Partly = []string{}
	everything, decides := p.Holds(authorization.ApprovalOversee, at), approval.Decides(p)
	if everything || len(decides) > 0 {
		waiting, err := q.ListApprovalsForHandover(ctx, dbgen.ListApprovalsForHandoverParams{SocietyID: h.SocietyID, Everything: everything, Permissions: decides})
		if err != nil {
			return out, err
		}
		out.Approvals = httpx.Convert(waiting, func(r dbgen.ListApprovalsForHandoverRow) WaitingFor { return WaitingFor{r.Summary, r.RequestedAt} })
		if !everything {
			out.Partly = append(out.Partly, "approvals")
		}
	}

	today, err := q.SocietyToday(ctx, h.SocietyID)
	if err != nil {
		return out, err
	}
	repairs, vendors := p.Holds(authorization.ContractManage, at), p.Holds(authorization.VendorContractView, at)
	if repairs || vendors {
		rows, err := q.ListContractsEnding(ctx, dbgen.ListContractsEndingParams{
			SocietyID: h.SocietyID, Maintenance: repairs, Vendors: vendors, FromDay: today, UntilDay: pgtype.Date{Time: today.Time.AddDate(0, 0, endsSoon), Valid: true},
		})
		if err != nil {
			return out, err
		}
		out.Contracts = httpx.Convert(rows, func(r dbgen.ListContractsEndingRow) EndingContract { return EndingContract{r.Name, r.EndsOn} })
		if !repairs || !vendors {
			out.Partly = append(out.Partly, "contracts")
		}
	}
	if p.Holds(authorization.ReportView, at) {
		b, err := q.GetOwnBook(ctx, h.SocietyID)
		if err != nil && !database.IsNoRows(err) {
			return out, err
		}
		if err == nil {
			rows, err := q.ListMoneyAccounts(ctx, b.ID)
			if err != nil {
				return out, err
			}
			out.Currency = b.Currency
			out.Money = []HeldMoney{}
			for _, r := range rows {
				if r.Status == "active" || r.BalanceMinor != 0 {
					out.Money = append(out.Money, HeldMoney{r.Name, r.FinanceMoneyAccount.Kind, r.BalanceMinor, r.ComparedUntil})
				}
			}
		}
	}
	if p.Holds(authorization.TicketView, at) {
		n, err := q.CountOpenTickets(ctx, h.SocietyID)
		if err != nil {
			return out, err
		}
		out.OpenRequests = &n
	}
	if p.Holds(authorization.TaskView, at) {
		rows, err := q.ListTasksOfPerson(ctx, dbgen.ListTasksOfPersonParams{SocietyID: h.SocietyID, AssigneeID: h.FromUser})
		if err != nil {
			return out, err
		}
		out.Tasks = httpx.Convert(rows, func(r dbgen.ListTasksOfPersonRow) OpenTask { return OpenTask(r) })
	}
	// Who works here and as what is for those who manage it. Others see the two people.
	all := p.Holds(authorization.HandoverManage, at) || p.Holds(authorization.MembershipView, at)
	people, err := q.ListRolesOfPeople(ctx, dbgen.ListRolesOfPeopleParams{
		SocietyID: &h.SocietyID, TenantID: h.TenantID, Everybody: all, People: []uuid.UUID{h.FromUser, h.ToUser},
	})
	if len(people) > maxPeople {
		people, all = people[:maxPeople], false
	}
	if !all {
		out.Partly = append(out.Partly, "access")
	}
	out.Access = httpx.Convert(people, func(r dbgen.ListRolesOfPeopleRow) PersonWithAccess {
		return PersonWithAccess{r.UserID, r.DisplayName, r.Roles}
	})
	return out, err
}

type HandoverWords struct {
	Words *string `json:"words"`
}

func (in *HandoverWords) check() error {
	in.Words = validate.Clean(in.Words)
	var v validate.Validator
	v.Optional("words", in.Words, 4000)
	return v.Err()
}

// HandOver keeps what is open now, with what the person who leaves wants to say about it.
func (s *Service) HandOver(ctx context.Context, p *authorization.Principal, id uuid.UUID, in HandoverWords) error {
	return s.changeHandover(ctx, p, id, func(q *dbgen.Queries, h dbgen.OrganizationHandover, manages bool) error {
		if !mayHandOver(p, h, manages) {
			return refused("Only the person who leaves the office can hand it over.")
		}
		if err := in.check(); err != nil {
			return err
		}
		if h.Status != started {
			return errNotOpen
		}
		now, err := openMatters(ctx, q, p, h)
		if err != nil {
			return err
		}
		content, err := json.Marshal(now)
		if err != nil {
			return err
		}
		if err := q.HandOver(ctx, dbgen.HandOverParams{Content: content, Words: in.Words, HandedOverBy: p.UserID, ID: id}); err != nil {
			return err
		}
		if err := tell(ctx, q, p, h, h.ToUser, "An office was handed over to you. Please look at it and confirm: "+h.Office); err != nil {
			return err
		}
		return record(ctx, q, p, "society.handover.hand_over", "handover", id, h.SocietyID, h.Office, map[string]any{"for_somebody": p.UserID != h.FromUser})
	})
}

var errNotOpen = apperr.Conflict("DECIDED", "Somebody answered this already. Load the page again.")

// AcceptHandover says that the new person has seen it.
func (s *Service) AcceptHandover(ctx context.Context, p *authorization.Principal, id uuid.UUID, in HandoverWords) error {
	return s.changeHandover(ctx, p, id, func(q *dbgen.Queries, h dbgen.OrganizationHandover, _ bool) error {
		if p.UserID != h.ToUser {
			return refused("Only the person who takes over the office can confirm this.")
		}
		if err := in.check(); err != nil {
			return err
		}
		if h.Status != handedOver {
			return errNotOpen
		}
		if err := q.AcceptHandover(ctx, dbgen.AcceptHandoverParams{Words: in.Words, ID: id}); err != nil {
			return err
		}
		// Access is not ended by this, so somebody has to be reminded.
		for _, to := range slices.Compact([]uuid.UUID{h.CreatedBy, h.FromUser}) {
			if err := tell(ctx, q, p, h, to, "The handing over is complete. Roles and access stay as they are until somebody changes them: "+h.Office); err != nil {
				return err
			}
		}
		return record(ctx, q, p, "society.handover.accept", "handover", id, h.SocietyID, h.Office, nil)
	})
}

func (s *Service) CancelHandover(ctx context.Context, p *authorization.Principal, id uuid.UUID, in Reason) error {
	return s.changeHandover(ctx, p, id, func(q *dbgen.Queries, h dbgen.OrganizationHandover, manages bool) error {
		if !manages {
			return refused("You cannot stop this.")
		}
		if err := in.check(); err != nil {
			return err
		}
		if h.Status != started && h.Status != handedOver {
			return errNotOpen
		}
		if err := q.CancelHandover(ctx, dbgen.CancelHandoverParams{CancelledBy: p.UserID, Reason: strings.TrimSpace(in.Reason), ID: id}); err != nil {
			return err
		}
		for _, to := range []uuid.UUID{h.FromUser, h.ToUser} {
			if err := tell(ctx, q, p, h, to, "The handing over was stopped: "+h.Office); err != nil {
				return err
			}
		}
		return record(ctx, q, p, "society.handover.cancel", "handover", id, h.SocietyID, h.Office, map[string]any{"reason": in.Reason})
	})
}

func (s *Service) changeHandover(ctx context.Context, p *authorization.Principal, id uuid.UUID, fn func(q *dbgen.Queries, h dbgen.OrganizationHandover, manages bool) error) error {
	return s.db.TenantTx(ctx, p.TenantID, func(q *dbgen.Queries) error {
		_, at, err := loadHandover(ctx, q, p, id)
		if err != nil {
			return err
		}
		h, err := q.LockHandover(ctx, id)
		if err != nil {
			return err
		}
		// The two act without a permission, which would otherwise stop these.
		if p.ReadOnly || p.SupportID != uuid.Nil {
			return refused("You can look at this now, but not change it.")
		}
		return fn(q, h, p.Holds(authorization.HandoverManage, at))
	})
}
