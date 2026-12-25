import type {
  ClubBill,
  ClubBillListItem,
  ClubBookingItem,
  ClubEvent,
  ClubFacility,
  ClubHappening,
  ClubHours,
  ClubMembershipListItem,
  ClubPlan,
} from "@/lib/api/client";
import { formatMoney } from "@/lib/format";

export const planKinds: Record<ClubPlan["kind"], string> = {
  individual: "One person",
  family: "People of one home",
  corporate: "A company",
};

export const periods: Record<ClubPlan["period"], string> = {
  month: "Month",
  quarter: "Three months",
  year: "Year",
};

const each: Record<ClubPlan["period"], string> = {
  month: "a month",
  quarter: "for three months",
  year: "a year",
};
export const planPrice = (plan: Pick<ClubPlan, "price_minor" | "period">, currency: string) =>
  plan.price_minor === 0
    ? "Free"
    : `${formatMoney(plan.price_minor, currency)} ${each[plan.period]}`;

export type MembershipState = ClubMembershipListItem["state"];
export const states: Record<MembershipState, string> = {
  applied: "Waiting for the club",
  current: "Active",
  not_started: "Starts later",
  expired: "Expired",
  suspended: "Suspended",
  ended: "Ended",
  declined: "Turned down",
  withdrawn: "Taken back",
};

/** What to call a membership in a word or two, and whether someone should look at it. */
export function standing(m: { state: MembershipState; blocked: boolean }): [string, boolean] {
  if (m.state === "current" && m.blocked) return ["No bookings: bill late", true];
  return [states[m.state], ["applied", "expired", "suspended"].includes(m.state)];
}

export const facilityKinds: Record<ClubFacility["kind"], string> = {
  sport: "Sport",
  pool: "Pool",
  gym: "Gym",
  room: "Room or hall",
  restaurant: "Restaurant",
  other: "Something else",
};

export const eventKinds: Record<ClubEvent["kind"], string> = { event: "Event", class: "Class" };

export const bookingStates: Record<ClubBookingItem["status"], string> = {
  waiting: "On the waiting list",
  booked: "Booked",
  arrived: "Arrived",
  missed: "Did not come",
  cancelled: "Cancelled",
};

export const billKinds: Record<ClubBill["kind"], string> = {
  membership: "Memberships",
  booking: "Bookings",
  event: "Events and classes",
  restaurant: "Restaurant",
};

export function billState(
  bill: Pick<ClubBillListItem, "open_minor" | "owed_back_minor" | "total_minor" | "due_on">,
  today: string,
): [string, boolean] {
  if (bill.owed_back_minor > 0) return ["To pay back", true];
  if (bill.open_minor === 0) return ["Settled", false];
  if (bill.due_on < today) return ["Late", true];
  return [bill.open_minor < bill.total_minor ? "Partly paid" : "Not paid yet", false];
}

const happenings: Record<string, string> = {
  applied: "Asked to become a member",
  approved: "Became a member",
  declined: "Turned down",
  withdrawn: "Request taken back",
  renewed: "Renewed",
  suspended: "Suspended",
  resumed: "Active again",
  ended: "Ended",
  lenient: "May book although a bill is late",
  people: "People changed",
  waiting: "Put on the waiting list",
  booked: "Booked",
  moved_up: "Got a place from the waiting list",
  arrived: "Arrived",
  cancelled: "Cancelled",
};
export const happened = ({ kind, refund_percent }: ClubHappening) =>
  (happenings[kind] ?? kind) +
  (kind === "cancelled" && refund_percent != null && refund_percent < 100
    ? `, with ${refund_percent}% taken off the bill`
    : "");

export const weekdays = [
  "Sunday",
  "Monday",
  "Tuesday",
  "Wednesday",
  "Thursday",
  "Friday",
  "Saturday",
] as const;

const two = (n: number) => String(n).padStart(2, "0");
/** 390 becomes "06:30". The end of a day is "24:00". */
export const clock = (minutes: number) => `${two(Math.floor(minutes / 60))}:${two(minutes % 60)}`;

/** "6-10, 16-20:30" becomes stretches in minutes. Nothing means closed, and undefined a mistake. */
export function readHours(typed: string): { opens: number; closes: number }[] | undefined {
  const minutes = (text: string) => {
    const [, hour, minute = "00"] = text.match(/^(\d{1,2})(?:[:.](\d{2}))?$/) ?? [];
    const total = Number(hour) * 60 + Number(minute);
    return hour && Number(minute) < 60 && total <= 1440 ? total : NaN;
  };
  const out: { opens: number; closes: number }[] = [];
  for (const part of typed.split(",").map((text) => text.replace(/\s/g, ""))) {
    if (!part) continue;
    const [from = "", to = "", more] = part.split(/[-–]/);
    const [opens, closes] = [minutes(from), minutes(to)];
    if (more !== undefined || !(opens < closes)) return undefined;
    out.push({ opens, closes });
  }
  out.sort((a, b) => a.opens - b.opens);
  return out.every((x, i) => i === 0 || out[i - 1]!.closes <= x.opens) ? out : undefined;
}

export const dayHours = (hours: ClubHours[], weekday: number) =>
  hours
    .filter((h) => h.weekday === weekday)
    .map((h) => `${clock(h.opens)}-${clock(h.closes)}`)
    .join(", ");

/** Days with the same hours together: "Monday to Friday, 06:00-22:00". */
const time = new Intl.DateTimeFormat(undefined, {
  hour: "numeric",
  minute: "2-digit",
  timeZone: "UTC",
});
const timeOfDay = (minutes: number) => time.format(new Date(minutes * 60_000));

export function openingTimes(hours: ClubHours[]): [days: string, times: string][] {
  const groups: { first: number; last: number; times: string }[] = [];
  for (const weekday of [1, 2, 3, 4, 5, 6, 0]) {
    const times =
      hours
        .filter((h) => h.weekday === weekday)
        .map((h) => `${timeOfDay(h.opens)} to ${timeOfDay(h.closes)}`)
        .join(", ") || "Closed";
    const group = groups.at(-1);
    if (group?.times === times) group.last = weekday;
    else groups.push({ first: weekday, last: weekday, times });
  }
  return groups.map(({ first, last, times }) => [
    first === last
      ? weekdays[first]!
      : first === 1 && last === 0
        ? "Every day"
        : `${weekdays[first]} to ${weekdays[last]}`,
    times,
  ]);
}

/** What a booking costs. Where it takes the whole court or table, the number of members does not matter. */
export const bookingPrice = (
  rules: { whole: boolean; price_minor: number; guest_fee_minor: number },
  members: number,
  guests: number,
) => rules.price_minor * (rules.whole ? 1 : members) + rules.guest_fee_minor * guests;

/** The rules for cancelling, for a member who reads them before they book. */
export function cancelRules(rules: {
  full_refund_hours: number;
  part_refund_hours: number;
  part_refund_percent: number;
}): string {
  const { full_refund_hours: full, part_refund_hours: part, part_refund_percent: percent } = rules;
  const hours = (n: number) => (n === 1 ? "1 hour" : `${n} hours`);
  const first =
    full === 0
      ? "You can cancel for free until it starts."
      : `You can cancel for free until ${hours(full)} before.`;
  if (full === 0) return first;
  if (percent === 0 || part >= full) return `${first} After that the full price stays.`;
  if (part === 0) return `${first} After that ${percent}% is taken off the bill.`;
  return `${first} Until ${hours(part)} before, ${percent}% is taken off the bill, and after that nothing.`;
}

export const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;
