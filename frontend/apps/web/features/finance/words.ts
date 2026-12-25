import type {
  BillingProblem,
  BillingRun,
  BillListItem,
  Book,
  BookAccount,
  Charge,
  Correction,
  CorrectionListItem,
  Entry,
  MoneyAccount,
  Payment,
} from "@/lib/api/client";
import { formatMoney } from "@/lib/format";

export const methods: Record<Payment["method"], string> = {
  transfer: "Bank transfer",
  upi: "UPI",
  cheque: "Cheque",
  cash: "Cash",
  other: "Something else",
};
/** The same in the middle of a sentence. */
export const paidBy = (method: Payment["method"]) =>
  method === "upi" ? "UPI" : methods[method].toLowerCase();

export const moneyKinds: Record<MoneyAccount["kind"], string> = {
  bank: "Bank account",
  cash: "Cash box",
  clearing: "Money a payment service still holds",
};

export const accountTypes: Record<BookAccount["type"], string> = {
  asset: "Owned, or still to come in",
  liability: "Owed to others",
  equity: "Funds and reserves",
  income: "Income",
  expense: "Expense",
};

export const sources: Record<Entry["source"], string> = {
  manual: "Written by hand",
  invoice: "Bill",
  payment: "Payment",
  settlement: "Paid ahead, used for a bill",
  expense: "Expense",
  correction: "Correction",
  club_bill: "Bill of the club",
  club_entry: "Payment or credit of the club",
};

export const runStatus: Record<BillingRun["status"], string> = {
  draft: "Being prepared",
  in_review: "Waiting for approval",
  published: "Sent",
  discarded: "Discarded",
};

export const chargeMethods: Record<Charge["method"], string> = {
  per_unit: "The same for every unit",
  per_sq_ft: "By area, for each square foot",
  per_sq_m: "By area, for each square metre",
  by_unit: "An amount for each unit that you choose",
};

export function chargeAmount(charge: Charge, currency: string): string {
  const amount = formatMoney(charge.amount_minor ?? 0, currency);
  switch (charge.method) {
    case "per_unit":
      return `${amount} for each unit`;
    case "per_sq_ft":
      return `${amount} for each square foot`;
    case "per_sq_m":
      return `${amount} for each square metre`;
    case "by_unit": {
      const count = charge.units?.length ?? 0;
      return `Set for ${count === 1 ? "1 unit" : `${count} units`}`;
    }
  }
}

export const problems: Record<BillingProblem["kind"], (problem: BillingProblem) => string> = {
  no_area: (problem) =>
    `“${problem.charge}” goes by area, but no area is recorded. Nothing is charged for it.`,
  no_owner: () => "No owner is recorded, so the bill names nobody.",
  nothing_to_pay: () => "There is nothing to charge, so this unit gets no bill.",
  too_much: () => "The amount is too large. Check the area of the unit and the charges.",
};

export const lateFees: Record<Book["late_fee_kind"], string> = {
  none: "No late fee",
  fixed: "An amount each month",
  percent: "A percentage of what is late, each month",
};

const asked: Record<Correction["kind"], string> = {
  invoice: "Cancel bill",
  payment: "Undo payment",
  refund: "Pay back from payment",
  expense: "Undo expense",
  journal: "Undo entry",
};
export const correctionTitle = (c: Pick<CorrectionListItem, "kind" | "subject_number">) =>
  `${asked[c.kind]} ${c.subject_number}`;

export const correctionStatus: Record<Correction["status"], string> = {
  pending: "Waiting for a decision",
  approved: "Approved",
  rejected: "Turned down",
  withdrawn: "Taken back",
};

/** What to call a bill in one word, and whether someone should look at it. */
export function billStatus(
  bill: Pick<BillListItem, "status" | "overdue" | "paid_minor" | "total_minor">,
): [words: string, attention: boolean] {
  if (bill.status === "cancelled") return ["Cancelled", false];
  if (bill.status === "draft") return ["Not sent yet", false];
  if (bill.paid_minor >= bill.total_minor) return ["Paid", false];
  if (bill.overdue) return ["Late", true];
  return [bill.paid_minor > 0 ? "Partly paid" : "Not paid yet", false];
}

export const billName = (bill: { number: number | null; title: string }) =>
  bill.number === null ? bill.title : `Bill ${bill.number}, ${bill.title}`;

/** Accounts grow on one side. Turned to that side, a usual balance is above zero. */
export const usualSide = (type: BookAccount["type"], minor: number) =>
  minor === 0 || type === "asset" || type === "expense" ? minor : -minor;

/** "2026-04-01" to "2026-04", for a month field. */
export const typedMonth = (iso: string) => iso.slice(0, 7);

/** What a bill can be booked to: income, or money that the society holds for a purpose. */
export const billable = (accounts: BookAccount[]): [string, string][] =>
  accounts
    .filter(
      (account) =>
        account.status === "active" &&
        ["income", "equity", "liability"].includes(account.type) &&
        account.purpose !== "credit",
    )
    .sort((a, b) => Number(b.type === "income") - Number(a.type === "income"))
    .map((account) => [account.id, account.name]);
