// Package authorization decides what a signed-in user may do. The decision itself is in this file and
// touches no database, so every rule can be tested directly. See docs/architecture/rbac-matrix.md.
package authorization

import (
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/pradiptac/socman/backend/internal/platform/apperr"
)

// Permissions that code refers to. The full registry is in the database.
const (
	PlatformTenantView    = "platform.tenant.view"
	PlatformTenantManage  = "platform.tenant.manage"
	PlatformTenantSuspend = "platform.tenant.suspend"
	PlatformAuditView     = "platform.audit.view"
	BillingView           = "platform.billing.view"
	BillingManage         = "platform.billing.manage"
	PlanCatalogueManage   = "platform.plan.manage"
	SupportView           = "platform.support.view"
	SupportRequest        = "platform.support.request"
	InstallationView      = "platform.installation.view"
	InstallationManage    = "platform.installation.manage"
	RecoveryView          = "platform.recovery.view"
	RecoveryRequest       = "platform.recovery.request"
	RecoveryApprove       = "platform.recovery.approve"
	SubscriptionView      = "tenant.subscription.view"
	SubscriptionManage    = "tenant.subscription.manage"
	SupportAccessView     = "tenant.support.view"
	SupportAccessDecide   = "tenant.support.decide"
	TenantSocietyView     = "tenant.society.view"
	TenantSocietyCreate   = "tenant.society.create"
	RoleView              = "iam.role.view"
	RoleAssign            = "iam.role.assign"
	RoleManage            = "iam.role.manage"
	MembershipView        = "iam.membership.view"
	MembershipManage      = "iam.membership.manage"
	SocietySettingsView   = "society.settings.view"
	SocietySettingsManage = "society.settings.manage"
	ProblemManage         = "society.problem.manage"
	AuditEventView        = "audit.event.view"

	OrganizationManage   = "tenant.organization.manage"
	ManagementManage     = "tenant.management.manage"
	SocietyManagement    = "society.management.manage"
	UnitView             = "property.unit.view"
	UnitManage           = "property.unit.manage"
	OwnershipVerify      = "property.ownership.verify"
	ResidentView         = "resident.profile.view"
	ResidentManage       = "resident.profile.manage"
	CommitteeView        = "society.committee.view"
	CommitteeManage      = "society.committee.manage"
	CommitteeParticipate = "society.committee.participate"
	ResolutionApprove    = "society.resolution.approve"
	NoticeView           = "society.notice.view"
	NoticeCreate         = "society.notice.create"
	NoticePublish        = "society.notice.publish"
	GroupView            = "society.group.view"
	GroupJoin            = "society.group.join"
	GroupManage          = "society.group.manage"
	PollView             = "society.poll.view"
	PollAnswer           = "society.poll.answer"
	PollManage           = "society.poll.manage"
	PetView              = "community.pet.view"
	PetManage            = "community.pet.manage"
	AdvertView           = "community.advert.view"
	AdvertCreate         = "community.advert.create"
	AdvertModerate       = "community.advert.moderate"
	HelperSearch         = "security.helper.search"
	HelperRate           = "security.helper.rate"
	HelperList           = "security.helper.list"
	DepartmentView       = "society.department.view"
	DepartmentManage     = "society.department.manage"
	ApprovalOversee      = "society.approval.oversee"
	LetterView           = "society.letter.view"
	LetterRequest        = "society.letter.request"
	LetterManage         = "society.letter.manage"
	HandoverView         = "society.handover.view"
	HandoverManage       = "society.handover.manage"

	PlaceView           = "amenity.place.view"
	PlaceCheckIn        = "amenity.booking.check_in"
	PlaceManage         = "amenity.place.manage"
	PlaceBookingView    = "amenity.booking.view"
	PlaceBookingCreate  = "amenity.booking.create"
	PlaceBookingApprove = "amenity.booking.approve"

	DocumentView     = "documents.document.view"
	DocumentDownload = "documents.document.download"
	DocumentManage   = "documents.document.manage"
	RetentionManage  = "documents.retention.manage"
	MessageManage    = "communications.message.manage"
	ChannelManage    = "communications.channel.manage"

	TicketView        = "maintenance.ticket.view"
	TicketCreate      = "maintenance.ticket.create"
	TicketAssign      = "maintenance.ticket.assign"
	TicketWork        = "maintenance.ticket.work"
	TicketClose       = "maintenance.ticket.close"
	TicketOversee     = "maintenance.ticket.oversee"
	CategoryView      = "maintenance.category.view"
	MaintenanceManage = "maintenance.settings.manage"
	AssetView         = "maintenance.asset.view"
	AssetManage       = "maintenance.asset.manage"
	ReadingRecord     = "maintenance.reading.record"
	PlanManage        = "maintenance.plan.manage"
	ContractManage    = "maintenance.contract.manage"
	PartView          = "maintenance.part.view"
	PartManage        = "maintenance.part.manage"

	InvoiceView       = "finance.invoice.view"
	InvoiceCreate     = "finance.invoice.create"
	InvoiceApprove    = "finance.invoice.approve"
	PaymentRecord     = "finance.payment.record"
	PaymentReport     = "finance.payment.report"
	MeterRecord       = "finance.meter.record"
	ExpenseRecord     = "finance.expense.record"
	JournalView       = "finance.journal.view"
	JournalCreate     = "finance.journal.create"
	JournalPost       = "finance.journal.post"
	ReportView        = "finance.report.view"
	ReportExport      = "finance.report.export"
	BookManage        = "finance.book.manage"
	AccountManage     = "finance.account.manage"
	BankReconcile     = "finance.bank.reconcile"
	CorrectionView    = "finance.correction.view"
	CorrectionRequest = "finance.correction.request"
	CorrectionApprove = "finance.correction.approve"

	BudgetManage = "finance.budget.manage"

	VendorView         = "procurement.vendor.view"
	VendorManage       = "procurement.vendor.manage"
	VendorApprove      = "procurement.vendor.approve"
	VendorContractView = "procurement.contract.view"
	VendorContractEdit = "procurement.contract.manage"
	RequisitionView    = "procurement.requisition.view"
	RequisitionCreate  = "procurement.requisition.create"
	RequisitionDecide  = "procurement.requisition.decide"
	OrderView          = "procurement.purchase_order.view"
	OrderManage        = "procurement.purchase_order.manage"
	OrderApprove       = "procurement.purchase_order.approve"
	OrderConfirm       = "procurement.purchase_order.confirm"
	ReceiptRecord      = "procurement.receipt.record"
	VendorBillRecord   = "procurement.bill.record"
	VendorBillApprove  = "procurement.bill.approve"
	VendorBillPay      = "procurement.bill.pay"
	PurchasingManage   = "procurement.settings.manage"
	PortalView         = "procurement.portal.view"
	PortalUse          = "procurement.portal.use"

	EmployeeView     = "hr.employee.view"
	EmployeeManage   = "hr.employee.manage"
	RosterManage     = "hr.roster.manage"
	AttendanceRecord = "hr.attendance.record"
	LeaveApprove     = "hr.leave.approve"
	PayrollView      = "hr.payroll.view"
	PayrollManage    = "hr.payroll.manage"
	PayrollApprove   = "hr.payroll.approve"
	StaffSummaryView = "hr.summary.view"
	WorkView         = "hr.self.view"
	WorkUse          = "hr.self.use"

	ClubView             = "club.club.view"
	ClubCreate           = "club.club.create"
	ClubManage           = "club.settings.manage"
	ClubMembershipView   = "club.membership.view"
	ClubMembershipApply  = "club.membership.apply"
	ClubMembershipManage = "club.membership.manage"
	ClubMembershipCheck  = "club.membership.check"
	BookingView          = "club.booking.view"
	BookingCreate        = "club.booking.create"
	BookingApprove       = "club.booking.approve"
	BookingCheckin       = "club.booking.checkin"
	ClubBillView         = "club.bill.view"
	ClubPaymentRecord    = "club.payment.record"
	ClubOrderManage      = "club.order.manage"
	ClubAccountingView   = "club.accounting.view"
	ClubAccountingManage = "club.accounting.manage"

	SelfView               = "resident.self.view"
	SelfManage             = "resident.self.manage"
	DirectoryView          = "resident.directory.view"
	EmergencyContactView   = "resident.emergency_contact.view"
	EmergencyContactManage = "resident.emergency_contact.manage"
	IdentityVerify         = "resident.identity.verify"
	VehicleView            = "resident.vehicle.view"
	VehicleManage          = "resident.vehicle.manage"
	MoveRequestView        = "property.move_request.view"
	MoveRequestCreate      = "property.move_request.create"
	MoveRequestDecide      = "property.move_request.decide"
	AgreementView          = "property.agreement.view"
	AgreementManage        = "property.agreement.manage"

	PassView         = "visitor.pass.view"
	PassCreate       = "visitor.pass.create"
	PassApprove      = "visitor.pass.approve"
	GateEventView    = "visitor.event.view"
	EntryRecord      = "visitor.entry.record"
	ExitRecord       = "visitor.exit.record"
	ContactView      = "visitor.contact.view"
	GateView         = "security.gate.view"
	GateManage       = "security.gate.manage"
	ShiftView        = "security.shift.view"
	ShiftManage      = "security.shift.manage"
	DeviceManage     = "security.device.manage"
	BlocklistManage  = "security.blocklist.manage"
	OverrideReview   = "security.override.review"
	ParcelView       = "security.parcel.view"
	ParcelRecord     = "security.parcel.record"
	IncidentView     = "security.incident.view"
	IncidentCreate   = "security.incident.create"
	IncidentManage   = "security.incident.manage"
	BarrierOpen      = "security.barrier.open"
	CardView         = "security.card.view"
	CardBlock        = "security.card.block"
	CardManage       = "security.card.manage"
	ParcelClaim      = "security.parcel.claim"
	EmergencyView    = "security.emergency.view"
	EmergencyRaise   = "security.emergency.raise"
	EmergencyAnswer  = "security.emergency.answer"
	SafetyView       = "security.settings.view"
	SafetyManage     = "security.settings.manage"
	ChildAlertOwn    = "security.child_alert.manage"
	MaterialView     = "security.material.view"
	MaterialApprove  = "security.material.approve"
	MaterialRecord   = "security.material.record"
	PatrolWalk       = "security.patrol.walk"
	PatrolView       = "security.patrol.view"
	PatrolManage     = "security.patrol.manage"
	RenovationView   = "security.work.view"
	RenovationAsk    = "security.work.request"
	RenovationManage = "security.work.manage"
	TaskView         = "society.task.view"
	TaskManage       = "society.task.manage"
	UsageView        = "platform.usage.view"
	ParkingView      = "property.parking.view"
	ParkingManage    = "property.parking.manage"
	HelperView       = "resident.helper.view"
	HelperManage     = "resident.helper.manage"

	ConnectedView    = "integrations.device.view"
	ConnectedOversee = "integrations.device.oversee"
	ConnectedManage  = "integrations.device.manage"
	GateDevicesWatch = "integrations.gate_device.watch"
	AttendanceWatch  = "integrations.attendance_device.watch"
)

// Kinds of context a session can be in.
const (
	ContextNone     = "none"
	ContextPlatform = "platform"
	ContextTenant   = "tenant"
	ContextSociety  = "society"
)

// Scope types of a role assignment.
const (
	ScopePlatform   = "platform"
	ScopeTenant     = "tenant"
	ScopeSociety    = "society"
	ScopeDepartment = "department"
	ScopeBuilding   = "building"
	ScopeUnit       = "unit"
	ScopeGate       = "gate"
	ScopeClub       = "club"
	ScopeFacility   = "facility"
	ScopeAssigned   = "assigned_resource"
)

// Access conditions of a role's permission.
const (
	AccessAny      = "any"
	AccessOwn      = "own"
	AccessAssigned = "assigned"
)

// What an account may do with the part of the product to which a permission belongs. Anything else means that
// its plan does not include the part.
const (
	PartFull = "full" // In the plan.
	PartRead = "read" // No longer in the plan. What was entered can be read.
)

// Grant is one permission a user holds through one role assignment.
type Grant struct {
	Role           string
	RequiresMFA    bool
	Permission     string
	Read           bool
	InheritsToClub bool
	// WhenSuspended is set for what a gate needs, which works whether or not the account is paid for.
	WhenSuspended bool
	// InPlan is PartFull, PartRead or something else.
	InPlan    string
	Access    string
	Scope     string
	TenantID  uuid.UUID
	SocietyID uuid.UUID
	ScopeID   uuid.UUID
}

// Principal is the signed-in user in their active context.
type Principal struct {
	SessionID   uuid.UUID
	SessionEnds time.Time
	UserID      uuid.UUID
	DisplayName string
	Email       string
	// Language is what the person chose, if they did. SocietyLanguage applies otherwise.
	Language        *string
	SocietyLanguage string

	Context     string
	TenantID    uuid.UUID
	TenantName  string
	SocietyID   uuid.UUID
	SocietyName string
	// SocietyLogo is its file, or nil. It changes with the picture, so that nobody keeps an old one.
	SocietyLogo *uuid.UUID
	// Currency is that of the society, and empty outside one.
	Currency string
	// ReadOnly is set while the tenant or society is suspended, or its account is not paid for.
	ReadOnly bool
	// SupportID is set for our own staff whom the customer lets look, until SupportUntil.
	SupportID    uuid.UUID
	SupportUntil *time.Time

	MFAEnrolled   bool
	MFAVerifiedAt *time.Time

	Grants []Grant
	Denied []string
}

// MFAPending means the user has set up two-step verification but this session has not passed it.
func (p *Principal) MFAPending() bool { return p.MFAEnrolled && p.MFAVerifiedAt == nil }

// Resource says where a record sits and whose it is. Leave out what does not apply.
type Resource struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	SocietyID    uuid.UUID
	DepartmentID uuid.UUID
	BuildingID   uuid.UUID
	UnitID       uuid.UUID
	GateID       uuid.UUID
	ClubID       uuid.UUID
	FacilityID   uuid.UUID
	Owners       []uuid.UUID
	Assignees    []uuid.UUID
}

// Here is the place the principal is working in, for actions that concern no particular record.
func (p *Principal) Here() Resource { return Resource{TenantID: p.TenantID, SocietyID: p.SocietyID} }

// Require returns nil if the principal may use the permission on the resource.
func (p *Principal) Require(permission string, r Resource) error {
	if !p.inContext(r) {
		return apperr.Forbidden(permission)
	}
	return p.decide(permission, func(g Grant) bool { return g.covers(r) && g.accepts(p.UserID, r) })
}

// RequireSomewhere is the coarse check made before a handler runs. It passes when the permission is
// held for any record in the context; the handler must still call Require on the record itself.
func (p *Principal) RequireSomewhere(permission string) error {
	return p.decide(permission, func(Grant) bool { return true })
}

// Holds is Require for deciding what an answer includes, rather than whether there is one.
func (p *Principal) Holds(permission string, r Resource) bool { return p.Require(permission, r) == nil }

// HoldsToRead is Holds for what an answer shows. A suspended account cannot change its records any more, and still sees
// what it saw before.
func (p *Principal) HoldsToRead(permission string, r Resource) bool {
	reader := *p
	reader.ReadOnly = false
	return reader.Holds(permission, r)
}

// Departments lists the teams for whose records the principal holds a permission. Someone who holds it
// for the whole society needs no such list.
func (p *Principal) Departments(permission string) []uuid.UUID {
	return p.places(ScopeDepartment, permission)
}

// Clubs lists the clubs in which the principal has a role with a permission.
func (p *Principal) Clubs(permission string) []uuid.UUID { return p.places(ScopeClub, permission) }

// HoldsAtAGate reports whether the principal works at a gate with a permission.
func (p *Principal) HoldsAtAGate(permission string) bool {
	return len(p.places(ScopeGate, permission)) > 0
}

func (p *Principal) places(scope, permission string) []uuid.UUID {
	out := []uuid.UUID{}
	for _, g := range p.Grants {
		if g.Permission == permission && g.Scope == scope && g.Access == AccessAny && p.RequireSomewhere(permission) == nil {
			out = append(out, g.ScopeID)
		}
	}
	return out
}

func (p *Principal) decide(permission string, applies func(Grant) bool) error {
	if slices.Contains(p.Denied, permission) {
		return apperr.Forbidden(permission)
	}
	needsMFA, suspended, partGone, notInPlan := false, false, false, false
	for _, g := range p.Grants {
		switch {
		case g.Permission != permission || !applies(g):
		case g.Scope == ScopePlatform && !strings.HasPrefix(permission, "platform."):
			// Platform staff hold nothing inside a customer's data, whatever a role may list.
		case p.SupportID != uuid.Nil && !g.Read:
			// Whoever looks for support changes nothing, whatever else they are here.
		case g.InPlan != PartFull && g.InPlan != PartRead:
			notInPlan = true
		case g.InPlan == PartRead && !g.Read:
			partGone = true
		case p.ReadOnly && !g.Read && !g.WhenSuspended:
			suspended = true
		case g.RequiresMFA && p.MFAVerifiedAt == nil:
			needsMFA = true
		default:
			return nil
		}
	}
	refused := func(code, message string) error {
		e := apperr.Forbidden(permission)
		e.Code, e.Message = code, message
		return e
	}
	switch {
	case suspended:
		return refused("ACCOUNT_SUSPENDED", "This account is suspended. You can view records but not change them.")
	case needsMFA:
		return apperr.MFARequired(permission)
	case partGone:
		return refused("NOT_IN_PLAN", "This is no longer part of the plan of your account. You can view the records but not change them.")
	case notInPlan:
		return refused("NOT_IN_PLAN", "This is not part of the plan of your account.")
	default:
		return apperr.Forbidden(permission)
	}
}

// inContext keeps a session inside the tenant and society it is working in.
func (p *Principal) inContext(r Resource) bool {
	return r.TenantID == p.TenantID && (p.SocietyID == uuid.Nil || r.SocietyID == p.SocietyID)
}

// covers reports whether the resource lies inside the grant's scope. Unknown scopes cover nothing.
func (g Grant) covers(r Resource) bool {
	if g.Scope == ScopePlatform {
		return r.TenantID == uuid.Nil
	}
	if g.TenantID == uuid.Nil || g.TenantID != r.TenantID {
		return false
	}
	if g.Scope != ScopeTenant && (g.SocietyID == uuid.Nil || g.SocietyID != r.SocietyID) {
		return false
	}
	// A club keeps its own books and staff, so wider grants stop at its edge. ADR-0003.
	if r.ClubID != uuid.Nil && g.Scope != ScopeClub && g.Scope != ScopeFacility && g.Scope != ScopeAssigned {
		return g.InheritsToClub && (g.Scope == ScopeTenant || g.Scope == ScopeSociety)
	}
	within := func(id uuid.UUID) bool { return g.ScopeID != uuid.Nil && g.ScopeID == id }
	switch g.Scope {
	case ScopeTenant, ScopeSociety:
		return true
	case ScopeDepartment:
		return within(r.DepartmentID)
	case ScopeBuilding:
		return within(r.BuildingID)
	case ScopeUnit:
		return within(r.UnitID)
	case ScopeGate:
		return within(r.GateID)
	case ScopeClub:
		return within(r.ClubID)
	case ScopeFacility:
		return within(r.FacilityID)
	case ScopeAssigned:
		return within(r.ID)
	default:
		return false
	}
}

func (g Grant) accepts(user uuid.UUID, r Resource) bool {
	switch g.Access {
	case AccessAny:
		return true
	case AccessOwn:
		return slices.Contains(r.Owners, user)
	case AccessAssigned:
		return slices.Contains(r.Assignees, user)
	default:
		return false
	}
}

// Permissions lists what the principal can use somewhere in this context. The web client uses it to
// decide what to show; it is never a substitute for Require.
func (p *Principal) Permissions() []string {
	out := []string{}
	for _, g := range p.Grants {
		if !slices.Contains(out, g.Permission) && p.RequireSomewhere(g.Permission) == nil {
			out = append(out, g.Permission)
		}
	}
	slices.Sort(out)
	return out
}

// Roles lists the codes of the roles that apply in this context.
func (p *Principal) Roles() []string {
	out := []string{}
	for _, g := range p.Grants {
		if !slices.Contains(out, g.Role) {
			out = append(out, g.Role)
		}
	}
	slices.Sort(out)
	return out
}

// MFANeeded reports whether a role in this context is waiting for an MFA-verified session.
func (p *Principal) MFANeeded() bool {
	return p.MFAVerifiedAt == nil && slices.ContainsFunc(p.Grants, func(g Grant) bool { return g.RequiresMFA })
}
