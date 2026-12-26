import type {
  PurchaseOrder,
  Requisition,
  RequisitionListItem,
  Vendor,
  VendorBankDetails,
  VendorBill,
  VendorContract,
  VendorDocument,
} from "@/lib/api/client";
import { formatDay } from "@/lib/format";

/** What a record is waiting for or how it ended, and whether somebody should do something about it. */
export type State = [words: string, attention: boolean];

export const vendorStates: Record<Vendor["status"], State> = {
  new: ["Waits for approval", true],
  approved: ["Approved", false],
  declined: ["Not approved", false],
  blocked: ["Blocked", true],
};

export const orderStates: Record<PurchaseOrder["status"], State> = {
  waiting: ["Waits for approval", true],
  approved: ["Ordered", false],
  received: ["Delivered", false],
  declined: ["Not approved", false],
  withdrawn: ["Taken back", false],
  cancelled: ["Cancelled", false],
};

/** The order of a request says more than the request itself, as soon as there is one. */
export function requestState(
  r: Pick<RequisitionListItem, "status" | "order_status" | "quotations">,
): State {
  if (r.status === "requested") return ["Waits for purchasing", true];
  if (r.status === "declined") return ["Turned down", false];
  if (r.status === "withdrawn") return ["Taken back", false];
  if (r.order_status) return orderStates[r.order_status];
  if (r.quotations === "open") return ["Vendors are asked for prices", false];
  if (r.quotations === "closed") return ["Prices are in", true];
  return ["Accepted, not ordered yet", true];
}

export const requestSteps: Record<Requisition["status"], string> = {
  requested: "Waits for purchasing",
  accepted: "Accepted",
  declined: "Turned down",
  withdrawn: "Taken back",
};

export const bankStates: Record<VendorBankDetails["status"], State> = {
  waiting: ["Waits for approval", true],
  approved: ["In use", false],
  declined: ["Not approved", false],
  withdrawn: ["Taken back", false],
  replaced: ["No longer used", false],
};

export const documentKinds: Record<VendorDocument["kind"], string> = {
  registration: "Registration of the business",
  tax: "Tax registration",
  licence: "Licence",
  insurance: "Insurance",
  other: "Something else",
};

export function billState(
  bill: Pick<VendorBill, "status" | "due_on" | "paid_minor" | "total_minor">,
  today: string,
): State {
  switch (bill.status) {
    case "waiting":
      return ["Waits for approval", true];
    case "approved":
      if (bill.paid_minor >= bill.total_minor) return ["Paid", false];
      if (bill.due_on < today) return ["Late", true];
      return [bill.paid_minor > 0 ? "Partly paid" : "To pay", false];
    case "declined":
      return ["Not approved", false];
    case "withdrawn":
      return ["Taken back", false];
    case "cancelled":
      return ["Cancelled", false];
  }
}

export function contractState(
  contract: Pick<VendorContract, "status" | "starts_on" | "ends_on">,
  today: string,
): State {
  switch (contract.status) {
    case "waiting":
      return ["Waits for approval", true];
    case "approved":
      if (contract.ends_on < today) return ["Over", false];
      return contract.starts_on > today
        ? [`Starts on ${formatDay(contract.starts_on)}`, false]
        : ["Runs", false];
    case "declined":
      return ["Not approved", false];
    case "withdrawn":
      return ["Taken back", false];
    case "ended":
      return ["Ended early", false];
  }
}

const quantities = new Intl.NumberFormat(undefined, { maximumFractionDigits: 3 });
/** People type the unit, mostly for many. These are the usual ones, for a single thing. */
const single: Record<string, string> = {
  pieces: "piece",
  metres: "metre",
  litres: "litre",
  boxes: "box",
  bags: "bag",
  packets: "packet",
  sets: "set",
  hours: "hour",
  days: "day",
};

/** 2.5 and "metres" become "2.5 metres". */
export const quantity = (count: number, unit: string) =>
  `${quantities.format(count)} ${count === 1 ? (single[unit] ?? unit) : unit}`;

/** What a price for one comes to for all of them, rounded the way the API does. */
export const lineTotal = (count: number, price: number) =>
  // Quantities have at most three digits after the point, so whole numbers keep this exact.
  Math.round((Math.round(count * 1000) * price) / 1000);

/** How many approvals an amount needs, and whose. */
export function approvalsFor(
  minor: number,
  rules: { one_approval_minor: number; two_approvals_minor: number },
): "one" | "two" | "resolution" {
  if (minor <= rules.one_approval_minor) return "one";
  return minor <= rules.two_approvals_minor ? "two" : "resolution";
}
