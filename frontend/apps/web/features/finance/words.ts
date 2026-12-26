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
import { t } from "@/lib/language";

export const methods: Record<Payment["method"], string> = {
  get transfer() {
    return t("Bank transfer");
  },
  upi: "UPI",
  get cheque() {
    return t("Cheque");
  },
  get cash() {
    return t("Cash");
  },
  get other() {
    return t("Something else");
  },
};
/** The same in the middle of a sentence. */
export const paidBy = (method: Payment["method"]) =>
  method === "upi" ? "UPI" : methods[method].toLowerCase();

export const moneyKinds: Record<MoneyAccount["kind"], string> = {
  get bank() {
    return t("Bank account");
  },
  get cash() {
    return t("Cash box");
  },
  get clearing() {
    return t("Money a payment service still holds");
  },
};

export const accountTypes: Record<BookAccount["type"], string> = {
  get asset() {
    return t("Owned, or still to come in");
  },
  get liability() {
    return t("Owed to others");
  },
  get equity() {
    return t("Funds and reserves");
  },
  get income() {
    return t("Income");
  },
  get expense() {
    return t("Expense");
  },
};

export const sources: Record<Entry["source"], string> = {
  get manual() {
    return t("Written by hand");
  },
  get invoice() {
    return t("Bill");
  },
  get payment() {
    return t("Payment");
  },
  get settlement() {
    return t("Paid ahead, used for a bill");
  },
  get expense() {
    return t("Expense");
  },
  get correction() {
    return t("Correction");
  },
  get club_bill() {
    return t("Bill of the club");
  },
  get club_entry() {
    return t("Payment or credit of the club");
  },
};

export const runStatus: Record<BillingRun["status"], string> = {
  get draft() {
    return t("Being prepared");
  },
  get in_review() {
    return t("Waiting for approval");
  },
  get published() {
    return t("Sent");
  },
  get discarded() {
    return t("Discarded");
  },
};

export const chargeMethods: Record<Charge["method"], string> = {
  get per_unit() {
    return t("The same for every unit");
  },
  get per_sq_ft() {
    return t("By area, for each square foot");
  },
  get per_sq_m() {
    return t("By area, for each square metre");
  },
  get by_unit() {
    return t("An amount for each unit that you choose");
  },
};

export function chargeAmount(charge: Charge, currency: string): string {
  const amount = formatMoney(charge.amount_minor ?? 0, currency);
  switch (charge.method) {
    case "per_unit":
      return t("{amount} for each unit", { amount });
    case "per_sq_ft":
      return t("{amount} for each square foot", { amount });
    case "per_sq_m":
      return t("{amount} for each square metre", { amount });
    case "by_unit": {
      const count = charge.units?.length ?? 0;
      return t("Set for {value}", {
        value: count === 1 ? t("1 unit") : t("{count} units", { count }),
      });
    }
  }
}

export const problems: Record<BillingProblem["kind"], (problem: BillingProblem) => string> = {
  no_area: (problem) =>
    t("“{charge}” goes by area, but no area is recorded. Nothing is charged for it.", {
      charge: problem.charge,
    }),
  no_owner: () => t("No owner is recorded, so the bill names nobody."),
  nothing_to_pay: () => t("There is nothing to charge, so this unit gets no bill."),
  too_much: () => t("The amount is too large. Check the area of the unit and the charges."),
};

export const lateFees: Record<Book["late_fee_kind"], string> = {
  get none() {
    return t("No late fee");
  },
  get fixed() {
    return t("An amount each month");
  },
  get percent() {
    return t("A percentage of what is late, each month");
  },
};

const asked: Record<Correction["kind"], string> = {
  get invoice() {
    return t("Cancel bill");
  },
  get payment() {
    return t("Undo payment");
  },
  get refund() {
    return t("Pay back from payment");
  },
  get expense() {
    return t("Undo expense");
  },
  get journal() {
    return t("Undo entry");
  },
};
export const correctionTitle = (c: Pick<CorrectionListItem, "kind" | "subject_number">) =>
  `${asked[c.kind]} ${c.subject_number}`;

export const correctionStatus: Record<Correction["status"], string> = {
  get pending() {
    return t("Waiting for a decision");
  },
  get approved() {
    return t("Approved");
  },
  get rejected() {
    return t("Turned down");
  },
  get withdrawn() {
    return t("Taken back");
  },
};

/** What to call a bill in one word, and whether someone should look at it. */
export function billStatus(
  bill: Pick<BillListItem, "status" | "overdue" | "paid_minor" | "total_minor">,
): [words: string, attention: boolean] {
  if (bill.status === "cancelled") return [t("Cancelled"), false];
  if (bill.status === "draft") return [t("Not sent yet"), false];
  if (bill.paid_minor >= bill.total_minor) return [t("Paid"), false];
  if (bill.overdue) return [t("Late"), true];
  return [bill.paid_minor > 0 ? t("Partly paid") : t("Not paid yet"), false];
}

export const billName = (bill: { number: number | null; title: string }) =>
  bill.number === null
    ? bill.title
    : t("Bill {number}, {title}", { number: bill.number, title: bill.title });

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
