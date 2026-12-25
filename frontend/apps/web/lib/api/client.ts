import createClient from "openapi-fetch";

import type { components, paths } from "./schema";
import { sessionFetch } from "./session-fetch";

type Schemas = components["schemas"];
export type Me = Schemas["Me"];
export type Context = Schemas["Context"];
export type ContextKind = Context["kind"];
export type Tenant = Schemas["Tenant"];
export type Society = Schemas["Society"];
export type Member = Schemas["Member"];
export type Role = Schemas["Role"];
export type RoleAssignment = Schemas["RoleAssignment"];
export type AuditEvent = Schemas["AuditEvent"];
export type Session = Schemas["Session"];
export type Building = Schemas["Building"];
export type Unit = Schemas["Unit"];
export type UnitListItem = Schemas["UnitListItem"];
export type Ownership = Schemas["Ownership"];
export type Occupancy = Schemas["Occupancy"];
export type HouseholdMember = Schemas["HouseholdMember"];
export type Resident = Schemas["Resident"];
export type ResidentListItem = Schemas["ResidentListItem"];
export type Approval = Schemas["Approval"];
export type Committee = Schemas["Committee"];
export type Term = Schemas["Term"];
export type Meeting = Schemas["Meeting"];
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
export type Shift = Schemas["Shift"];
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
export type FieldError = Schemas["FieldError"];

export const api = createClient<paths>({
  baseUrl: typeof window === "undefined" ? "http://localhost/api/v1" : "/api/v1",
  fetch: sessionFetch(
    (request) => fetch(request),
    () => window.location.origin,
  ),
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
    "CommunityOS is not responding. Try again in a minute.",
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
      "Cannot reach CommunityOS. Check your connection and try again.",
    );
  }
  if (!result.response.ok) throw toApiError(result.response.status, result.error);
  return result.data as T;
}

export function errorMessage(error: unknown): string {
  return error instanceof ApiError ? error.message : "This page stopped working. Reload it.";
}
