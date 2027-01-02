import type { PlanOffer, Subscription, SubscriptionInvoice } from "@/lib/api/client";
import { formatDay } from "@/lib/format";
import { t } from "@/lib/language";

export const statusNames: Record<Subscription["status"], string> = {
  get trial() {
    return t("Trial");
  },
  get active() {
    return t("In order");
  },
  get grace() {
    return t("Needs attention");
  },
  get suspended() {
    return t("Can only be read");
  },
  get included() {
    return t("Included");
  },
};

export const terms: Record<PlanOffer["term"], string> = {
  get monthly() {
    return t("Monthly");
  },
  get yearly() {
    return t("Yearly");
  },
};

/** "Standard, paid yearly" */
export const planAndTerm = (plan: string, term: PlanOffer["term"] | null) =>
  t("{plan}, paid {value}", { plan, value: term === "yearly" ? t("yearly") : t("monthly") });

type Standing = Pick<
  Subscription,
  | "status"
  | "trial_ends_on"
  | "plan_name"
  | "period_ends_on"
  | "next_plan_name"
  | "next_term"
  | "grace_ends_on"
  | "suspended_on"
  | "open_minor"
>;

/** What is going on with an account, in one or two sentences. */
export function standing(s: Standing): string {
  switch (s.status) {
    case "trial":
      return s.next_plan_name
        ? t("Everything can be tried until {trial_ends_on}. Then {value}, starts.", {
            trial_ends_on: formatDay(s.trial_ends_on!),
            value: planAndTerm(s.next_plan_name, s.next_term),
          })
        : t("Everything can be tried until {trial_ends_on}. Choose a plan to go on after that.", {
            trial_ends_on: formatDay(s.trial_ends_on!),
          });
    case "grace":
      return t(
        "{value} Everything works until {grace_ends_on}. After that, records can only be read. The gate keeps working.",
        {
          value: s.plan_name
            ? t("An invoice is late.")
            : t("The trial is over and no plan was chosen."),
          grace_ends_on: formatDay(s.grace_ends_on!),
        },
      );
    case "suspended":
      return t(
        "Since {suspended_on} records can only be read. Nothing was deleted, and the gate keeps working. {value}",
        {
          suspended_on: formatDay(s.suspended_on!),
          value: s.plan_name
            ? t("Everything works again once the late invoice is paid.")
            : t("Everything works again once a plan is chosen."),
        },
      );
    case "included":
      return t("This installation has no plans. What it includes is in its agreement.");
    default: {
      const next = s.next_plan_name
        ? t(" Then {value}, starts.", { value: planAndTerm(s.next_plan_name, s.next_term) })
        : t(" Then it goes on by itself.");
      return s.period_ends_on
        ? t("This period ends on {period_ends_on}.{next}", {
            period_ends_on: formatDay(s.period_ends_on),
            next,
          })
        : "";
    }
  }
}

/** When a chosen plan begins. `running` is true while another one is paid for. */
export function startWords(starts: PlanOffer["starts"], running: boolean): string {
  if (starts === "after_trial")
    return t("It starts, and costs something, only when the trial is over.");
  if (starts === "next_period") return t("It starts with the next period.");
  return running
    ? t("It starts today. The invoice is for the difference on the days that are left.")
    : t("It starts today, and an invoice is sent.");
}

export const invoiceKinds: Record<SubscriptionInvoice["kind"], string> = {
  get period() {
    return t("The plan");
  },
  get larger_plan() {
    return t("Change to a larger plan");
  },
  get added_units() {
    return t("Units that were added");
  },
};

export function invoiceStatus(
  i: Pick<SubscriptionInvoice, "cancelled" | "open_minor" | "paid_minor" | "due_on">,
  today: string,
): [words: string, attention: boolean] {
  if (i.cancelled) return [t("Cancelled"), false];
  if (i.open_minor === 0) return [t("Paid"), false];
  if (i.due_on < today) return [t("Late"), true];
  return [i.paid_minor > 0 ? t("Partly paid") : t("To pay"), false];
}

/** For how long a line of an invoice counts: "11 months and 5 of 30 days". */
export function duration(line: { months: number; days: number; of_days: number }): string {
  const months = line.months === 1 ? t("1 month") : t("{months} months", { months: line.months });
  const days = t("{days} of {of_days} days", { days: line.days, of_days: line.of_days });
  if (!line.days) return months;
  return line.months ? t("{months} and {days}", { months, days }) : days;
}

/** What a customer was told by email. */
export const told: Record<string, string> = {
  get trial_ending() {
    return t("The trial ends soon");
  },
  get plan_needed() {
    return t("The trial is over, a plan is needed");
  },
  get invoice() {
    return t("An invoice");
  },
  get due_soon() {
    return t("An invoice is due soon");
  },
  get overdue() {
    return t("An invoice is late");
  },
  get suspending() {
    return t("Soon records can only be read");
  },
  get suspended() {
    return t("Records can only be read");
  },
  get resumed() {
    return t("Everything works again");
  },
};

/** Lists with commas and "and". */
export const listed = (names: string[]) =>
  names.length < 2
    ? names.join("")
    : t("{value} and {value2}", { value: names.slice(0, -1).join(", "), value2: names.at(-1) });
