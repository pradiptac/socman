import type { PlanOffer, Subscription, SubscriptionInvoice } from "@/lib/api/client";
import { formatDay } from "@/lib/format";

export const statusNames: Record<Subscription["status"], string> = {
  trial: "Trial",
  active: "In order",
  grace: "Needs attention",
  suspended: "Can only be read",
  included: "Included",
};

export const terms: Record<PlanOffer["term"], string> = { monthly: "Monthly", yearly: "Yearly" };

/** "Standard, paid yearly" */
export const planAndTerm = (plan: string, term: PlanOffer["term"] | null) =>
  `${plan}, paid ${term === "yearly" ? "yearly" : "monthly"}`;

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
        ? `Everything can be tried until ${formatDay(s.trial_ends_on!)}. Then ${planAndTerm(s.next_plan_name, s.next_term)}, starts.`
        : `Everything can be tried until ${formatDay(s.trial_ends_on!)}. Choose a plan to go on after that.`;
    case "grace":
      return `${s.plan_name ? "An invoice is late." : "The trial is over and no plan was chosen."} Everything works until ${formatDay(s.grace_ends_on!)}. After that, records can only be read. The gate keeps working.`;
    case "suspended":
      return `Since ${formatDay(s.suspended_on!)} records can only be read. Nothing was deleted, and the gate keeps working. ${
        s.plan_name
          ? "Everything works again once the late invoice is paid."
          : "Everything works again once a plan is chosen."
      }`;
    case "included":
      return "This installation has no plans. What it includes is in its agreement.";
    default: {
      const next = s.next_plan_name
        ? ` Then ${planAndTerm(s.next_plan_name, s.next_term)}, starts.`
        : " Then it goes on by itself.";
      return s.period_ends_on ? `This period ends on ${formatDay(s.period_ends_on)}.${next}` : "";
    }
  }
}

/** When a chosen plan begins. `running` is true while another one is paid for. */
export function startWords(starts: PlanOffer["starts"], running: boolean): string {
  if (starts === "after_trial")
    return "It starts, and costs something, only when the trial is over.";
  if (starts === "next_period") return "It starts with the next period.";
  return running
    ? "It starts today. The invoice is for the difference on the days that are left."
    : "It starts today, and an invoice is sent.";
}

export const invoiceKinds: Record<SubscriptionInvoice["kind"], string> = {
  period: "The plan",
  larger_plan: "Change to a larger plan",
  added_units: "Units that were added",
};

export function invoiceStatus(
  i: Pick<SubscriptionInvoice, "cancelled" | "open_minor" | "paid_minor" | "due_on">,
  today: string,
): [words: string, attention: boolean] {
  if (i.cancelled) return ["Cancelled", false];
  if (i.open_minor === 0) return ["Paid", false];
  if (i.due_on < today) return ["Late", true];
  return [i.paid_minor > 0 ? "Partly paid" : "To pay", false];
}

/** For how long a line of an invoice counts: "11 months and 5 of 30 days". */
export function duration(line: { months: number; days: number; of_days: number }): string {
  const months = line.months === 1 ? "1 month" : `${line.months} months`;
  const days = `${line.days} of ${line.of_days} days`;
  if (!line.days) return months;
  return line.months ? `${months} and ${days}` : days;
}

/** What a customer was told by email. */
export const told: Record<string, string> = {
  trial_ending: "The trial ends soon",
  plan_needed: "The trial is over, a plan is needed",
  invoice: "An invoice",
  due_soon: "An invoice is due soon",
  overdue: "An invoice is late",
  suspending: "Soon records can only be read",
  suspended: "Records can only be read",
  resumed: "Everything works again",
};

/** Lists with commas and "and". */
export const listed = (names: string[]) =>
  names.length < 2 ? names.join("") : `${names.slice(0, -1).join(", ")} and ${names.at(-1)}`;
