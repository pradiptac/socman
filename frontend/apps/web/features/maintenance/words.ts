import type {
  Deadlines,
  MaintenancePlan,
  ServiceContract,
  TicketListItem,
  TicketTask,
  TicketUpdate,
} from "@/lib/api/client";
import { formatDateTime } from "@/lib/format";
import { numbers, t } from "@/lib/language";

export const ticketStatus: Record<TicketListItem["status"], string> = {
  get open() {
    return t("New");
  },
  get assigned() {
    return t("Given to someone");
  },
  get started() {
    return t("In progress");
  },
  get done() {
    return t("Done");
  },
  get closed() {
    return t("Closed");
  },
  get cancelled() {
    return t("Cancelled");
  },
};

export const priorities: Record<TicketListItem["priority"], string> = {
  get normal() {
    return t("Normal");
  },
  get urgent() {
    return t("Urgent");
  },
  get emergency() {
    return t("Emergency");
  },
};

/** The same choices for whoever asks, who does not know what the office calls urgent. */
export const howBad: Record<TicketListItem["priority"], string> = {
  get normal() {
    return t("It can wait a few days");
  },
  get urgent() {
    return t("It should be solved within a day");
  },
  get emergency() {
    return t("Emergency: danger or damage right now");
  },
};

export const results: Record<NonNullable<TicketTask["result"]>, string> = {
  get ok() {
    return t("In order");
  },
  get problem() {
    return t("Something is wrong");
  },
  get not_applicable() {
    return t("Does not apply");
  },
};

export const contractKinds: Record<ServiceContract["kind"], string> = {
  get maintenance() {
    return t("Service contract");
  },
  get warranty() {
    return t("Warranty");
  },
};

export const planUnits: Record<MaintenancePlan["unit"], string> = {
  day: "days",
  week: "weeks",
  month: "months",
};

export const movementKinds = {
  get received() {
    return t("Received");
  },
  get used() {
    return t("Used");
  },
  get taken() {
    return t("Taken out");
  },
  get returned() {
    return t("Went back into the store");
  },
  get corrected() {
    return t("Corrected after counting");
  },
};

/** "Every month", "Every 3 months". */
export const howOften = ({ every, unit }: Pick<MaintenancePlan, "every" | "unit">) =>
  every === 1
    ? t("Every {unit}", { unit })
    : t("Every {every} {unit}", { every, unit: planUnits[unit] });

/** "4 hours", "1 day". */
export function targetWords({ amount, unit }: Deadlines["reply"]): string {
  if (unit === "hours") return amount === 1 ? t("1 hour") : t("{amount} hours", { amount });
  return amount === 1 ? t("1 day") : t("{amount} days", { amount });
}

const number = numbers({ maximumFractionDigits: 3 });
export const count = (quantity: number, unit = "") => `${number.format(quantity)} ${unit}`.trim();

/** 95 becomes "1 h 35 min". */
export function duration(minutes: number): string {
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  return (
    [hours && t("{hours} h", { hours }), rest && t("{rest} min", { rest })]
      .filter(Boolean)
      .join(" ") || t("{rest} min", { rest: 0 })
  );
}

export const numbered = (ticket: Pick<TicketListItem, "kind" | "number">) =>
  `${ticket.kind === "planned" ? t("Planned work") : t("Request")} ${ticket.number}`;

export const whereOf = (ticket: Pick<TicketListItem, "unit_code" | "place" | "asset_name">) =>
  [ticket.unit_code, ticket.asset_name, ticket.place].filter(Boolean).join(", ");

/** What happens next and by when, or how it ended. */
export function timing(
  ticket: Pick<
    TicketListItem,
    "status" | "reply_due_at" | "replied_at" | "resolve_due_at" | "done_at" | "ended_at"
  >,
): string {
  if (ticket.status === "closed")
    return t("Closed {ended_at}", { ended_at: formatDateTime(ticket.ended_at!) });
  if (ticket.status === "cancelled")
    return t("Cancelled {ended_at}", { ended_at: formatDateTime(ticket.ended_at!) });
  if (ticket.status === "done")
    return t("Done {done_at}", { done_at: formatDateTime(ticket.done_at!) });
  if (ticket.reply_due_at && !ticket.replied_at)
    return t("First reply by {reply_due_at}", {
      reply_due_at: formatDateTime(ticket.reply_due_at),
    });
  return t("To be solved by {resolve_due_at}", {
    resolve_due_at: formatDateTime(ticket.resolve_due_at),
  });
}

/** What happened, as a sentence without its subject: "Asha Rao" + "started the work". */
export function happened(update: TicketUpdate): string {
  const to = update.assignee_name ?? t("someone");
  switch (update.kind) {
    case "comment":
      return t("wrote");
    case "note":
      return t("wrote to the team");
    case "assigned":
      return update.actor_name
        ? t("gave it to {to}", { to })
        : t("Given to {to} by itself", { to });
    case "started":
      return t("started the work");
    case "done":
      return t("finished the work");
    case "closed":
      return update.actor_name ? t("confirmed that it is solved") : t("Closed without an answer");
    case "reopened":
      return t("opened it again");
    case "cancelled":
      return t("cancelled it");
    case "moved":
      return t("moved it to “{value}”", { value: update.value });
    case "priority":
      return t("changed it to “{value}”", {
        value: priorities[update.value as TicketListItem["priority"]],
      });
    case "asset":
      return t("linked it to {value}", { value: update.value });
  }
}

/** The lines of a text field, one step in each. */
export const linesOf = (text: string) =>
  text
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean);

/** Days from today until a day, below zero when it has passed. */
export const daysUntil = (day: string, today: string) =>
  Math.round((Date.parse(day) - Date.parse(today)) / 86_400_000);
