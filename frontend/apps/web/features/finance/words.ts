import type {
  BillingProblem,
  BillingRun,
  BillListItem,
  Book,
  BookAccount,
  Charge,
  Correction,
  CorrectionListItem,
  Deposit,
  Entry,
  MoneyAccount,
  Payer,
  Payment,
  PaymentClaim,
} from "@/lib/api/client";
import { formatMoney } from "@/lib/format";
import { t } from "@/lib/language";
import { accountName } from "@/lib/standard-names";

import { showMilli } from "./readings";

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
  get deposit() {
    return t("Deposit");
  },
  get fixed_deposit() {
    return t("Fixed deposit");
  },
  get payroll() {
    return t("Pay of staff");
  },
  get payroll_payment() {
    return t("Pay of staff, paid out");
  },
  get store() {
    return t("Value of the store");
  },
  get payer_bill() {
    return t("Bill for a shop or other");
  },
  get payer_payment() {
    return t("Payment of a shop or other");
  },
  get vendor_bill() {
    return t("Bill of a vendor");
  },
  get vendor_bill_cancelled() {
    return t("Bill of a vendor, cancelled");
  },
  get vendor_payment() {
    return t("Payment to a vendor");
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
  get by_meter() {
    return t("By use, from the readings of a meter");
  },
  get per_parking() {
    return t("For each parking place of a home");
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
    case "by_meter":
      return (
        t("{amount} for each {measure}, by the readings of “{meter}”", {
          amount,
          measure: charge.measure,
          meter: charge.meter,
        }) +
        (charge.steps ?? [])
          .map((step) =>
            t(". Above {value} {measure} on one bill: {price_minor}", {
              value: showMilli(step.above_milli),
              measure: charge.measure,
              price_minor: formatMoney(step.price_minor, currency),
            }),
          )
          .join("")
      );
    case "per_parking":
      return t("{amount} for each parking place", { amount });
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
  no_reading: (problem) =>
    t(
      "“{charge}” goes by use, but there are not two readings to compare. Nothing is charged for it.",
      { charge: problem.charge },
    ),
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
  get credit_note() {
    return t("Credit note for bill");
  },
  get discount() {
    return t("Discount on bill");
  },
  get deposit() {
    return t("Undo deposit");
  },
  get deposit_return() {
    return t("Pay back deposit");
  },
  get deposit_keep() {
    return t("Keep from deposit");
  },
  get payer_bill() {
    return t("Cancel bill");
  },
  get payer_credit() {
    return t("Take something off bill");
  },
  get payer_payment() {
    return t("Undo payment");
  },
};
export const correctionTitle = (c: Pick<CorrectionListItem, "kind" | "subject_label">) =>
  `${asked[c.kind]} ${c.subject_label}`;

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
  bill: Pick<BillListItem, "status" | "overdue" | "paid_minor" | "open_minor">,
): [words: string, attention: boolean] {
  if (bill.status === "cancelled") return [t("Cancelled"), false];
  if (bill.status === "draft") return [t("Not sent yet"), false];
  if (bill.open_minor <= 0) {
    return [bill.paid_minor > 0 ? t("Paid") : t("Nothing to pay"), false];
  }
  if (bill.overdue) return [t("Late"), true];
  return [bill.paid_minor > 0 ? t("Partly paid") : t("Not paid yet"), false];
}

export const billName = (bill: { label: string | null; title: string }) =>
  bill.label === null
    ? bill.title
    : t("Bill {number}, {title}", { number: bill.label, title: bill.title });

export const payerKinds: Record<Payer["kind"], string> = {
  get shop() {
    return t("Shop");
  },
  get tower() {
    return t("Mobile tower");
  },
  get advert() {
    return t("Advertising board");
  },
  get other() {
    return t("Somebody else");
  },
};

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
    .map((account) => [account.id, accountName(account.name)]);

export const claimStatus: Record<PaymentClaim["status"], string> = {
  get reported() {
    return t("The office is checking it");
  },
  get confirmed() {
    return t("Arrived");
  },
  get declined() {
    return t("Not found");
  },
  get withdrawn() {
    return t("Taken back");
  },
};

/** What is left of a deposit, in words. */
export const depositStatus = (
  deposit: Pick<Deposit, "status" | "held_minor" | "amount_minor" | "kept_minor">,
): string => {
  if (deposit.status === "reversed") return t("Undone");
  if (deposit.held_minor === deposit.amount_minor) return t("Held");
  if (deposit.held_minor > 0) return t("Partly paid back or kept");
  if (deposit.kept_minor === deposit.amount_minor) return t("Kept by the society");
  return deposit.kept_minor > 0 ? t("Partly paid back, the rest kept") : t("Paid back");
};
