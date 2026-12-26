import type {
  Deadlines,
  MaintenancePlan,
  ServiceContract,
  TicketListItem,
  TicketTask,
  TicketUpdate,
} from "@/lib/api/client";
import { formatDateTime } from "@/lib/format";

export const ticketStatus: Record<TicketListItem["status"], string> = {
  open: "New",
  assigned: "Given to someone",
  started: "In progress",
  done: "Done",
  closed: "Closed",
  cancelled: "Cancelled",
};

export const priorities: Record<TicketListItem["priority"], string> = {
  normal: "Normal",
  urgent: "Urgent",
  emergency: "Emergency",
};

/** The same choices for whoever asks, who does not know what the office calls urgent. */
export const howBad: Record<TicketListItem["priority"], string> = {
  normal: "It can wait a few days",
  urgent: "It should be solved within a day",
  emergency: "Emergency: danger or damage right now",
};

export const results: Record<NonNullable<TicketTask["result"]>, string> = {
  ok: "In order",
  problem: "Something is wrong",
  not_applicable: "Does not apply",
};

export const contractKinds: Record<ServiceContract["kind"], string> = {
  maintenance: "Service contract",
  warranty: "Warranty",
};

export const planUnits: Record<MaintenancePlan["unit"], string> = {
  day: "days",
  week: "weeks",
  month: "months",
};

export const movementKinds = {
  received: "Received",
  used: "Used",
  taken: "Taken out",
  returned: "Went back into the store",
  corrected: "Corrected after counting",
};

/** "Every month", "Every 3 months". */
export const howOften = ({ every, unit }: Pick<MaintenancePlan, "every" | "unit">) =>
  every === 1 ? `Every ${unit}` : `Every ${every} ${planUnits[unit]}`;

/** "4 hours", "1 day". */
export const targetWords = ({ amount, unit }: Deadlines["reply"]) =>
  `${amount} ${amount === 1 ? unit.slice(0, -1) : unit}`;

const number = new Intl.NumberFormat(undefined, { maximumFractionDigits: 3 });
export const count = (quantity: number, unit = "") => `${number.format(quantity)} ${unit}`.trim();

/** 95 becomes "1 h 35 min". */
export function duration(minutes: number): string {
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  return [hours && `${hours} h`, rest && `${rest} min`].filter(Boolean).join(" ") || "0 min";
}

export const numbered = (ticket: Pick<TicketListItem, "kind" | "number">) =>
  `${ticket.kind === "planned" ? "Planned work" : "Request"} ${ticket.number}`;

export const whereOf = (ticket: Pick<TicketListItem, "unit_code" | "place" | "asset_name">) =>
  [ticket.unit_code, ticket.asset_name, ticket.place].filter(Boolean).join(", ");

/** What happens next and by when, or how it ended. */
export function timing(
  t: Pick<
    TicketListItem,
    "status" | "reply_due_at" | "replied_at" | "resolve_due_at" | "done_at" | "ended_at"
  >,
): string {
  if (t.status === "closed") return `Closed ${formatDateTime(t.ended_at!)}`;
  if (t.status === "cancelled") return `Cancelled ${formatDateTime(t.ended_at!)}`;
  if (t.status === "done") return `Done ${formatDateTime(t.done_at!)}`;
  if (t.reply_due_at && !t.replied_at) return `First reply by ${formatDateTime(t.reply_due_at)}`;
  return `To be solved by ${formatDateTime(t.resolve_due_at)}`;
}

/** What happened, as a sentence without its subject: "Asha Rao" + "started the work". */
export function happened(update: TicketUpdate): string {
  const to = update.assignee_name ?? "someone";
  switch (update.kind) {
    case "comment":
      return "wrote";
    case "note":
      return "wrote to the team";
    case "assigned":
      return `gave it to ${to}`;
    case "started":
      return "started the work";
    case "done":
      return "finished the work";
    case "closed":
      return update.actor_name ? "confirmed that it is solved" : "Closed without an answer";
    case "reopened":
      return "opened it again";
    case "cancelled":
      return "cancelled it";
    case "moved":
      return `moved it to “${update.value}”`;
    case "priority":
      return `changed it to “${priorities[update.value as TicketListItem["priority"]]}”`;
    case "asset":
      return `linked it to ${update.value}`;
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
