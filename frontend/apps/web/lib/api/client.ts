import createClient from "openapi-fetch";
import { language, t } from "@/lib/language";

import type { components, paths } from "./schema";
import { sessionFetch } from "./session-fetch";

type Schemas = components["schemas"];
export type Me = Schemas["Me"];
export type Context = Schemas["Context"];
export type ContextKind = Context["kind"];
export type Tenant = Schemas["Tenant"];
export type Recovery = Schemas["Recovery"];
export type Society = Schemas["Society"];
export type Member = Schemas["Member"];
export type Role = Schemas["Role"];
export type UploadReport = Schemas["UploadReport"];
export type Problem = Schemas["Problem"];
export type PassedProblem = Schemas["PassedProblem"];
export type SetupStep = Schemas["SetupStep"];
export type Permission = Schemas["Permission"];
export type RoleAssignment = Schemas["RoleAssignment"];
export type AuditEvent = Schemas["AuditEvent"];
export type Session = Schemas["Session"];
export type Building = Schemas["Building"];
export type Unit = Schemas["Unit"];
export type UnitListItem = Schemas["UnitListItem"];
export type RentalAgreement = Schemas["RentalAgreement"];
export type Ownership = Schemas["Ownership"];
export type Occupancy = Schemas["Occupancy"];
export type HouseholdMember = Schemas["HouseholdMember"];
export type Resident = Schemas["Resident"];
export type ResidentListItem = Schemas["ResidentListItem"];
export type Approval = Schemas["Approval"];
export type Committee = Schemas["Committee"];
export type Term = Schemas["Term"];
export type Meeting = Schemas["Meeting"];
export type MeetingFolder = Schemas["MeetingFolder"];
export type MeetingPapers = Schemas["MeetingPapers"];
export type OfficeHandover = Schemas["OfficeHandover"];
export type OpenMatters = Schemas["OpenMatters"];
export type Letter = Schemas["Letter"];
export type LetterTemplate = Schemas["LetterTemplate"];
export type CalendarEntry = Schemas["CalendarEntry"];
export type FoundRecord = Schemas["Found"];
export type MeetingListItem = Schemas["MeetingListItem"];
export type Resolution = Schemas["Resolution"];
export type ResolutionListItem = Schemas["ResolutionListItem"];
export type Notice = Schemas["Notice"];
export type NoticeListItem = Schemas["NoticeListItem"];
export type Organization = Schemas["Organization"];
export type ManagementLink = Schemas["ManagementLink"];
export type EmergencyContact = Schemas["EmergencyContact"];
export type IdentityCheck = Schemas["IdentityCheck"];
export type Vehicle = Schemas["Vehicle"];
export type MyRecord = Schemas["MyRecord"];
export type Sharing = Schemas["Sharing"];
export type MoveRequest = Schemas["MoveRequest"];
export type MoveRequestListItem = Schemas["MoveRequestListItem"];
export type NewMoveRequest = Schemas["NewMoveRequest"];
export type NotificationPreferences = Schemas["NotificationPreferences"];
export type PushDevice = components["schemas"]["PushDevice"];
export type Gate = Schemas["Gate"];
export type MyShift = Schemas["MyShift"];
export type DeskVisit = Schemas["DeskVisit"];
export type GateUnit = Schemas["GateUnit"];
export type CheckedCode = Schemas["CheckedCode"];
export type GateCode = Schemas["GateCode"];
export type VisitorPass = Schemas["VisitorPass"];
export type NewVisitorPass = Schemas["NewVisitorPass"];
export type Visit = Schemas["Visit"];
export type VisitListItem = Schemas["VisitListItem"];
export type GateEvent = Schemas["GateEvent"];
export type Helper = Schemas["Helper"];
export type HelperListItem = Schemas["HelperListItem"];
export type BlocklistEntry = Schemas["BlocklistEntry"];
export type Parcel = Schemas["Parcel"];
export type IncidentListItem = Schemas["IncidentListItem"];
export type GateDevice = Schemas["GateDevice"];
export type ConnectedDevice = Schemas["ConnectedDevice"];
export type PairingCode = Schemas["PairingCode"];
export type DeviceEvent = Schemas["DeviceEvent"];
export type BarrierOpening = Schemas["BarrierOpening"];
export type GateBarrier = Schemas["GateBarrier"];
export type GateSight = Schemas["GateSight"];
export type AccessCard = Schemas["AccessCard"];
export type Shift = Schemas["Shift"];
export type EmergencyListItem = Schemas["EmergencyListItem"];
export type Emergency = Schemas["Emergency"];
export type SafetySettings = Schemas["SafetySettings"];
export type ChildAlert = Schemas["ChildAlert"];
export type MaterialPass = Schemas["MaterialPass"];
export type PatrolRouteItem = Schemas["PatrolRouteItem"];
export type PatrolPoint = Schemas["PatrolPoint"];
export type PatrolRound = Schemas["PatrolRound"];
export type ParkingPlace = Schemas["ParkingPlace"];
export type ParkingSpot = Schemas["ParkingSpot"];
export type NewSocietyVisit = Schemas["NewSocietyVisit"];
export type VehicleFound = Schemas["VehicleFound"];
export type TowerVisitor = Schemas["TowerVisitor"];
export type SignedPayload = Schemas["SignedPayload"];
export type OfflineBundle = Schemas["OfflineBundle"];
export type OfflinePass = Schemas["OfflinePass"];
export type OfflineEvent = Schemas["OfflineEvent"];
export type Department = Schemas["Department"];
export type TicketCategory = Schemas["TicketCategory"];
export type TicketListItem = Schemas["TicketListItem"];
export type Ticket = Schemas["Ticket"];
export type TicketUpdate = Schemas["TicketUpdate"];
export type TicketTask = Schemas["TicketTask"];
export type TicketPhoto = Schemas["TicketPhoto"];
export type MaintenanceSettings = Schemas["MaintenanceSettings"];
export type Deadlines = Schemas["Deadlines"];
export type AssetListItem = Schemas["AssetListItem"];
export type Asset = Schemas["Asset"];
export type AssetDocument = Schemas["AssetDocument"];
export type MaintenancePlan = Schemas["MaintenancePlan"];
export type NewMaintenancePlan = Schemas["NewMaintenancePlan"];
export type ServiceContract = Schemas["ServiceContract"];
export type NewServiceContract = Schemas["NewServiceContract"];
export type SparePart = Schemas["SparePart"];
export type Book = Schemas["Book"];
export type BookMonth = Schemas["BookMonth"];
export type BookAccount = Schemas["BookAccount"];
export type MoneyAccount = Schemas["MoneyAccount"];
export type Entry = Schemas["Entry"];
export type EntryListItem = Schemas["EntryListItem"];
export type Reconciliation = Schemas["Reconciliation"];
export type AccountGroup = Schemas["AccountGroup"];
export type Tax = Schemas["Tax"];
export type Charge = Schemas["Charge"];
export type UnitAmount = Schemas["UnitAmount"];
export type BillingRun = Schemas["BillingRun"];
export type BillingRunListItem = Schemas["BillingRunListItem"];
export type BillingProblem = Schemas["BillingProblem"];
export type Dues = Schemas["Dues"];
export type UnitBalance = Schemas["UnitBalance"];
export type Bill = Schemas["Bill"];
export type BillListItem = Schemas["BillListItem"];
export type Payment = Schemas["Payment"];
export type PaymentListItem = Schemas["PaymentListItem"];
export type Expense = Schemas["Expense"];
export type Correction = Schemas["Correction"];
export type CorrectionListItem = Schemas["CorrectionListItem"];
export type NewCorrection = Schemas["NewCorrection"];
export type Decision = Schemas["Decision"];
export type BillLook = Schemas["BillLook"];
export type UPI = Schemas["UPI"];
export type BillSettings = Schemas["BillSettings"];
export type Deposit = Schemas["Deposit"];
export type DepositListItem = Schemas["DepositListItem"];
export type PaymentClaim = Schemas["PaymentClaim"];
export type PaymentClaimListItem = Schemas["PaymentClaimListItem"];
export type Meter = Schemas["Meter"];
export type MeterReading = Schemas["MeterReading"];
export type StatementLine = Schemas["StatementLine"];
export type BankLineSuggestion = Schemas["BankLineSuggestion"];
export type Club = Schemas["Club"];
export type ClubListItem = Schemas["ClubListItem"];
export type ClubPlan = Schemas["ClubPlan"];
export type ClubNeighbour = Schemas["ClubNeighbour"];
export type ClubMembership = Schemas["ClubMembership"];
export type ClubMembershipListItem = Schemas["ClubMembershipListItem"];
export type ClubPerson = Schemas["ClubPerson"];
export type ClubHappening = Schemas["ClubHappening"];
export type ClubCardResult = Schemas["ClubCardResult"];
export type ClubBooking = Schemas["ClubBooking"];
export type ClubBookingItem = Schemas["ClubBookingItem"];
export type NewClubBooking = Schemas["NewClubBooking"];
export type ClubFacility = Schemas["ClubFacility"];
export type ClubResource = Schemas["ClubResource"];
export type ClubHours = Schemas["ClubHours"];
export type ClubClosure = Schemas["ClubClosure"];
export type ClubSlot = Schemas["ClubSlot"];
export type Place = Schemas["Place"];
export type Advert = Schemas["Advert"];
export type AdvertListItem = Schemas["AdvertListItem"];
export type AdvertReport = Schemas["AdvertReport"];
export type AdvertTalk = Schemas["AdvertTalk"];
export type BlockedPerson = Schemas["BlockedPerson"];
export type ReportedPostItem = Schemas["ReportedPostItem"];
export type ReportedPost = Schemas["ReportedPost"];
export type AccountHurdle = Schemas["AccountHurdle"];
export type FoundHelper = Schemas["FoundHelper"];
export type Pet = Schemas["Pet"];
export type Poll = Schemas["Poll"];
export type PollListItem = Schemas["PollListItem"];
export type PollQuestion = Schemas["PollQuestion"];
export type PollYours = Schemas["PollYours"];
export type PollGiven = Schemas["PollGiven"];
export type Group = Schemas["Group"];
export type GroupMember = Schemas["GroupMember"];
export type UnitPerson = Schemas["UnitPerson"];
export type PlaceSlot = Schemas["PlaceSlot"];
export type PlaceBooking = Schemas["PlaceBooking"];
export type PlaceBookingItem = Schemas["PlaceBookingItem"];
export type PlaceGroup = Schemas["PlaceGroup"];
export type PlaceRules = Schemas["PlaceRules"];
export type PlaceWaiting = Schemas["PlaceWaiting"];
export type WorkerSkills = Schemas["WorkerSkills"];
export type ClubEvent = Schemas["ClubEvent"];
export type ClubEventItem = Schemas["ClubEventItem"];
export type ClubEventDate = Schemas["ClubEventDate"];
export type ClubDish = Schemas["ClubDish"];
export type ClubOrder = Schemas["ClubOrder"];
export type ClubOrderItem = Schemas["ClubOrderItem"];
export type ClubBill = Schemas["ClubBill"];
export type ClubBillListItem = Schemas["ClubBillListItem"];
export type ClubBillEntry = Schemas["ClubBillEntry"];
export type ClubReport = Schemas["ClubReport"];
export type PurchasingPlace = Schemas["PurchasingPlace"];
export type PurchasingRules = Schemas["PurchasingRules"];
export type PurchasingOptions = Schemas["PurchasingOptions"];
export type PurchaseBudget = Schemas["PurchaseBudget"];
export type PurchaseApproval = Schemas["PurchaseApproval"];
export type Vendor = Schemas["Vendor"];
export type VendorListItem = Schemas["VendorListItem"];
export type NewVendor = Schemas["NewVendor"];
export type VendorDocument = Schemas["VendorDocument"];
export type VendorBankDetails = Schemas["VendorBankDetails"];
export type NewVendorBankDetails = Schemas["NewVendorBankDetails"];
export type NewVendorDocument = Schemas["NewVendorDocument"];
export type VendorContact = Schemas["VendorContact"];
export type VendorContract = Schemas["VendorContract"];
export type VendorContractListItem = Schemas["VendorContractListItem"];
export type RequisitionListItem = Schemas["RequisitionListItem"];
export type Requisition = Schemas["Requisition"];
export type RequisitionItem = Schemas["RequisitionItem"];
export type QuotationComparison = Schemas["QuotationComparison"];
export type InvitedVendor = Schemas["InvitedVendor"];
export type Quotation = Schemas["Quotation"];
export type QuotedPrice = Schemas["QuotedPrice"];
export type PurchaseOrder = Schemas["PurchaseOrder"];
export type PurchaseOrderListItem = Schemas["PurchaseOrderListItem"];
export type PurchaseOrderItem = Schemas["PurchaseOrderItem"];
export type VendorBill = Schemas["VendorBill"];
export type VendorBillListItem = Schemas["VendorBillListItem"];
export type NewVendorBill = Schemas["NewVendorBill"];
export type PortalVendor = Schemas["PortalVendor"];
export type PortalVendorDetails = Schemas["PortalVendorDetails"];
export type PortalInvitationDetails = Schemas["PortalInvitationDetails"];
export type PortalOrder = Schemas["PortalOrder"];
export type Budget = Schemas["Budget"];
export type MonthlyBudget = Schemas["MonthlyBudget"];
export type Payer = Schemas["Payer"];
export type PayerBill = Schemas["PayerBill"];
export type PayerBillItem = Schemas["PayerBillItem"];
export type PayerListItem = Schemas["PayerListItem"];
export type PlacePause = Schemas["PlacePause"];
export type PlaceSettings = Schemas["PlaceSettings"];
export type PlaceSettingsChange = Schemas["PlaceSettingsChange"];
export type ExpectedAtPlace = Schemas["ExpectedAtPlace"];
export type HelperPay = Schemas["HelperPay"];
export type Shop = Schemas["Shop"];
export type ShopListItem = Schemas["ShopListItem"];
export type ShopOrder = Schemas["ShopOrder"];
export type ShopOrderItem = Schemas["ShopOrderItem"];
export type FixedDeposit = Schemas["FixedDeposit"];
export type PayerRun = Schemas["PayerRun"];
export type Workplace = Schemas["Workplace"];
export type EmployeeListItem = Schemas["EmployeeListItem"];
export type Employee = Schemas["Employee"];
export type StaffShift = Schemas["StaffShift"];
export type StaffDay = Schemas["StaffDay"];
export type AttendanceEvent = Schemas["AttendanceEvent"];
export type WorkDay = Schemas["WorkDay"];
export type LeaveType = Schemas["LeaveType"];
export type LeaveRequest = Schemas["LeaveRequest"];
export type Leave = Schemas["Leave"];
export type PayrollRun = Schemas["PayrollRun"];
export type PayrollRunListItem = Schemas["PayrollRunListItem"];
export type PayrollRecord = Schemas["PayrollRecord"];
export type Employment = Schemas["Employment"];
export type Payslip = Schemas["Payslip"];
export type Download = Schemas["Download"];
export type SharedDocument = Schemas["Document"];
export type DocumentListItem = Schemas["DocumentListItem"];
export type Retention = Schemas["Retention"];
export type ChannelProgress = Schemas["ChannelProgress"];
export type MessageTemplate = Schemas["MessageTemplate"];
export type FailedDelivery = Schemas["FailedDelivery"];
export type ReportOffer = Schemas["ReportOffer"];
export type Report = Schemas["Report"];
export type ReportExport = Schemas["ReportExport"];
export type Subscription = Schemas["Subscription"];
export type PlanOffer = Schemas["PlanOffer"];
export type PlanCatalogue = Schemas["PlanCatalogue"];
export type Plan = Schemas["Plan"];
export type BillingSettings = Schemas["BillingSettings"];
export type SubscriptionInvoice = Schemas["SubscriptionInvoice"];
export type PlatformPayment = Schemas["PlatformPayment"];
export type Usage = Schemas["Usage"];
export type SupportAccess = Schemas["SupportAccess"];
export type Installation = Schemas["Installation"];
export type TenantListItem = Schemas["TenantListItem"];
export type WorkAtGate = Schemas["WorkAtGate"];
export type Work = Schemas["Work"];
export type WorkListItem = Schemas["WorkListItem"];
export type Task = Schemas["Task"];
export type TaskListItem = Schemas["TaskListItem"];
export type SocietyInUse = Schemas["SocietyInUse"];
export type SocietyInUseDetail = Schemas["SocietyInUseDetail"];
export type FieldError = Schemas["FieldError"];

export const api = createClient<paths>({
  baseUrl: typeof window === "undefined" ? "http://localhost/api/v1" : "/api/v1",
  fetch: sessionFetch(
    (request) => fetch(request),
    () => window.location.origin,
  ),
});

// The API answers in the language of the screen, not in that of the browser.
api.use({
  onRequest({ request }) {
    request.headers.set("Accept-Language", language());
    return request;
  },
});

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly details: FieldError[] = [],
    readonly requestId = "",
  ) {
    super(message);
    this.name = "ApiError";
  }
}

export function toApiError(status: number, body: unknown): ApiError {
  const error = (body as Partial<Schemas["Error"]> | undefined)?.error;
  if (error?.code) {
    return new ApiError(status, error.code, error.message, error.details, error.request_id);
  }
  // Something between the browser and the API answered, such as a proxy during a restart.
  return new ApiError(
    status,
    "UNAVAILABLE",
    t("CommunityOS is not responding. Try again in a minute."),
  );
}

/** Returns the body of a successful call and throws `ApiError` for any other answer. */
export async function call<T>(
  request: Promise<{ data?: T; error?: unknown; response: Response }>,
): Promise<T> {
  let result;
  try {
    result = await request;
  } catch {
    throw new ApiError(
      0,
      "OFFLINE",
      t("Cannot reach CommunityOS. Check your connection and try again."),
    );
  }
  if (!result.response.ok) throw toApiError(result.response.status, result.error);
  return result.data as T;
}

export function errorMessage(error: unknown): string {
  return error instanceof ApiError ? error.message : t("This page stopped working. Reload it.");
}
