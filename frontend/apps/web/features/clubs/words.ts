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
import { dates, t } from "@/lib/language";

export const planKinds: Record<ClubPlan["kind"], string> = {
  get individual() {
    return t("One person");
  },
  get family() {
    return t("People of one home");
  },
  get corporate() {
    return t("A company");
  },
};

export const periods: Record<ClubPlan["period"], string> = {
  get month() {
    return t("Month");
  },
  get quarter() {
    return t("Three months");
  },
  get year() {
    return t("Year");
  },
};

const each: Record<ClubPlan["period"], string> = {
  get month() {
    return t("a month");
  },
  get quarter() {
    return t("for three months");
  },
  get year() {
    return t("a year");
  },
};
export const planPrice = (plan: Pick<ClubPlan, "price_minor" | "period">, currency: string) =>
  plan.price_minor === 0
    ? t("Free")
    : `${formatMoney(plan.price_minor, currency)} ${each[plan.period]}`;

export type MembershipState = ClubMembershipListItem["state"];
export const states: Record<MembershipState, string> = {
  get applied() {
    return t("Waiting for the club");
  },
  get current() {
    return t("Active");
  },
  get not_started() {
    return t("Starts later");
  },
  get expired() {
    return t("Expired");
  },
  get suspended() {
    return t("Suspended");
  },
  get ended() {
    return t("Ended");
  },
  get declined() {
    return t("Turned down");
  },
  get withdrawn() {
    return t("Taken back");
  },
};

/** What to call a membership in a word or two, and whether someone should look at it. */
export function standing(m: { state: MembershipState; blocked: boolean }): [string, boolean] {
  if (m.state === "current" && m.blocked) return [t("No bookings: bill late"), true];
  return [states[m.state], ["applied", "expired", "suspended"].includes(m.state)];
}

export const facilityKinds: Record<ClubFacility["kind"], string> = {
  get sport() {
    return t("Sport");
  },
  get pool() {
    return t("Pool");
  },
  get gym() {
    return t("Gym");
  },
  get room() {
    return t("Room or hall");
  },
  get restaurant() {
    return t("Restaurant");
  },
  get other() {
    return t("Something else");
  },
};

export const eventKinds: Record<ClubEvent["kind"], string> = {
  get event() {
    return t("Event");
  },
  get class() {
    return t("Class");
  },
};

export const bookingStates: Record<ClubBookingItem["status"], string> = {
  get waiting() {
    return t("On the waiting list");
  },
  get booked() {
    return t("Booked");
  },
  get arrived() {
    return t("Arrived");
  },
  get missed() {
    return t("Did not come");
  },
  get cancelled() {
    return t("Cancelled");
  },
};

export const billKinds: Record<ClubBill["kind"], string> = {
  get membership() {
    return t("Memberships");
  },
  get booking() {
    return t("Bookings");
  },
  get event() {
    return t("Events and classes");
  },
  get restaurant() {
    return t("Restaurant");
  },
};

export function billState(
  bill: Pick<ClubBillListItem, "open_minor" | "owed_back_minor" | "total_minor" | "due_on">,
  today: string,
): [string, boolean] {
  if (bill.owed_back_minor > 0) return [t("To pay back"), true];
  if (bill.open_minor === 0) return [t("Settled"), false];
  if (bill.due_on < today) return [t("Late"), true];
  return [bill.open_minor < bill.total_minor ? t("Partly paid") : t("Not paid yet"), false];
}

const happenings: Record<string, string> = {
  get applied() {
    return t("Asked to become a member");
  },
  get approved() {
    return t("Became a member");
  },
  get declined() {
    return t("Turned down");
  },
  get withdrawn() {
    return t("Request taken back");
  },
  get renewed() {
    return t("Renewed");
  },
  get suspended() {
    return t("Suspended");
  },
  get resumed() {
    return t("Active again");
  },
  get ended() {
    return t("Ended");
  },
  get lenient() {
    return t("May book although a bill is late");
  },
  get people() {
    return t("People changed");
  },
  get waiting() {
    return t("Put on the waiting list");
  },
  get booked() {
    return t("Booked");
  },
  get moved_up() {
    return t("Got a place from the waiting list");
  },
  get arrived() {
    return t("Arrived");
  },
  get cancelled() {
    return t("Cancelled");
  },
};
export const happened = ({ kind, refund_percent }: ClubHappening) =>
  (happenings[kind] ?? kind) +
  (kind === "cancelled" && refund_percent != null && refund_percent < 100
    ? t(", with {refund_percent}% taken off the bill", { refund_percent })
    : "");

export const weekdays = () =>
  [
    t("Sunday"),
    t("Monday"),
    t("Tuesday"),
    t("Wednesday"),
    t("Thursday"),
    t("Friday"),
    t("Saturday"),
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
const time = dates({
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
        .map((h) =>
          t("{value} to {value2}", { value: timeOfDay(h.opens), value2: timeOfDay(h.closes) }),
        )
        .join(", ") || t("Closed");
    const group = groups.at(-1);
    if (group?.times === times) group.last = weekday;
    else groups.push({ first: weekday, last: weekday, times });
  }
  return groups.map(({ first, last, times }) => [
    first === last
      ? weekdays()[first]!
      : first === 1 && last === 0
        ? t("Every day")
        : t("{first} to {last}", { first: weekdays()[first], last: weekdays()[last] }),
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
  const hours = (n: number) => (n === 1 ? t("1 hour") : t("{n} hours", { n }));
  const first =
    full === 0
      ? t("You can cancel for free until it starts.")
      : t("You can cancel for free until {value} before.", { value: hours(full) });
  if (full === 0) return first;
  if (percent === 0 || part >= full)
    return t("{first} After that the full price stays.", { first });
  if (part === 0)
    return t("{first} After that {percent}% is taken off the bill.", { first, percent });
  return t(
    "{first} Until {value} before, {percent}% is taken off the bill, and after that nothing.",
    { first, value: hours(part), percent },
  );
}
