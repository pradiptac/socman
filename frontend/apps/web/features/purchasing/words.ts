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
import { numbers, t } from "@/lib/language";

/** What a record is waiting for or how it ended, and whether somebody should do something about it. */
export type State = [words: string, attention: boolean];

export const vendorStates: Record<Vendor["status"], State> = {
  get new(): State {
    return [t("Waits for approval"), true];
  },
  get approved(): State {
    return [t("Approved"), false];
  },
  get declined(): State {
    return [t("Not approved"), false];
  },
  get blocked(): State {
    return [t("Blocked"), true];
  },
};

export const orderStates: Record<PurchaseOrder["status"], State> = {
  get waiting(): State {
    return [t("Waits for approval"), true];
  },
  get approved(): State {
    return [t("Ordered"), false];
  },
  get received(): State {
    return [t("Delivered"), false];
  },
  get declined(): State {
    return [t("Not approved"), false];
  },
  get withdrawn(): State {
    return [t("Taken back"), false];
  },
  get cancelled(): State {
    return [t("Cancelled"), false];
  },
};

/** The order of a request says more than the request itself, as soon as there is one. */
export function requestState(
  r: Pick<RequisitionListItem, "status" | "order_status" | "quotations">,
): State {
  if (r.status === "requested") return [t("Waits for purchasing"), true];
  if (r.status === "declined") return [t("Turned down"), false];
  if (r.status === "withdrawn") return [t("Taken back"), false];
  if (r.order_status) return orderStates[r.order_status];
  if (r.quotations === "open") return [t("Vendors are asked for prices"), false];
  if (r.quotations === "closed") return [t("Prices are in"), true];
  return [t("Accepted, not ordered yet"), true];
}

export const requestSteps: Record<Requisition["status"], string> = {
  get requested() {
    return t("Waits for purchasing");
  },
  get accepted() {
    return t("Accepted");
  },
  get declined() {
    return t("Turned down");
  },
  get withdrawn() {
    return t("Taken back");
  },
};

export const bankStates: Record<VendorBankDetails["status"], State> = {
  get waiting(): State {
    return [t("Waits for approval"), true];
  },
  get approved(): State {
    return [t("In use"), false];
  },
  get declined(): State {
    return [t("Not approved"), false];
  },
  get withdrawn(): State {
    return [t("Taken back"), false];
  },
  get replaced(): State {
    return [t("No longer used"), false];
  },
};

export const documentKinds: Record<VendorDocument["kind"], string> = {
  get registration() {
    return t("Registration of the business");
  },
  get tax() {
    return t("Tax registration");
  },
  get licence() {
    return t("Licence");
  },
  get insurance() {
    return t("Insurance");
  },
  get other() {
    return t("Something else");
  },
};

export function billState(
  bill: Pick<VendorBill, "status" | "due_on" | "paid_minor" | "total_minor">,
  today: string,
): State {
  switch (bill.status) {
    case "waiting":
      return [t("Waits for approval"), true];
    case "approved":
      if (bill.paid_minor >= bill.total_minor) return [t("Paid"), false];
      if (bill.due_on < today) return [t("Late"), true];
      return [bill.paid_minor > 0 ? t("Partly paid") : t("To pay"), false];
    case "declined":
      return [t("Not approved"), false];
    case "withdrawn":
      return [t("Taken back"), false];
    case "cancelled":
      return [t("Cancelled"), false];
  }
}

export function contractState(
  contract: Pick<VendorContract, "status" | "starts_on" | "ends_on">,
  today: string,
): State {
  switch (contract.status) {
    case "waiting":
      return [t("Waits for approval"), true];
    case "approved":
      if (contract.ends_on < today) return [t("Over"), false];
      return contract.starts_on > today
        ? [t("Starts on {starts_on}", { starts_on: formatDay(contract.starts_on) }), false]
        : [t("Runs"), false];
    case "declined":
      return [t("Not approved"), false];
    case "withdrawn":
      return [t("Taken back"), false];
    case "ended":
      return [t("Ended early"), false];
  }
}

const quantities = numbers({ maximumFractionDigits: 3 });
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
