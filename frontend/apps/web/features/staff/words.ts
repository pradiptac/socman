import type {
  AttendanceEvent,
  Employee,
  LeaveRequest,
  PayrollRun,
  WorkDay,
} from "@/lib/api/client";
import { formatDay } from "@/lib/format";
import type { State } from "@/features/purchasing/words";
import { dates, t } from "@/lib/language";

export const employmentKinds: Record<Employee["kind"], string> = {
  get full_time() {
    return t("Full time");
  },
  get part_time() {
    return t("Part time");
  },
  get contract() {
    return t("On contract");
  },
};

export const paperKinds: Record<NonNullable<Employee["documents"]>[number]["kind"], string> = {
  get contract() {
    return t("Work contract");
  },
  get identity() {
    return t("Proof of identity");
  },
  get police_check() {
    return t("Police check");
  },
  get licence() {
    return t("Licence");
  },
  get certificate() {
    return t("Certificate");
  },
  get other() {
    return t("Something else");
  },
};

/** The number that the API gives a day of the week, and its name. Weeks start on Monday here. */
export const weekdays = (): [string, string][] => [
  ["1", t("Monday")],
  ["2", t("Tuesday")],
  ["3", t("Wednesday")],
  ["4", t("Thursday")],
  ["5", t("Friday")],
  ["6", t("Saturday")],
  ["0", t("Sunday")],
];

export function daysOff(days: number[]): string {
  const names = weekdays()
    .filter(([day]) => days.includes(Number(day)))
    .map(([, name]) => name);
  return names.length > 0 ? names.join(", ") : t("None");
}

/** 95 becomes "1 h 35 min". */
export function duration(minutes: number): string {
  const [hours, rest] = [Math.floor(minutes / 60), minutes % 60];
  if (hours === 0) return t("{rest} min", { rest });
  return rest === 0 ? t("{hours} h", { hours }) : t("{hours} h {rest} min", { hours, rest });
}

/** 0.5 becomes "half a day", and 2.5 "2.5 days". */
export function dayCount(days: number): string {
  if (days === 0.5) return t("half a day");
  return days === 1 ? t("1 day") : t("{days} days", { days });
}

const clock = dates({ timeStyle: "short" });
export const atClock = (iso: string) => clock.format(new Date(iso));

export const hoursOf = ({ first_in, last_out }: WorkDay) =>
  t("{value} to {value2}", {
    value: atClock(first_in),
    value2: last_out ? atClock(last_out) : t("now"),
  });

export const leaveStates: Record<LeaveRequest["status"], State> = {
  get waiting(): State {
    return [t("Waits for an answer"), true];
  },
  get approved(): State {
    return [t("Approved"), false];
  },
  get declined(): State {
    return [t("Turned down"), false];
  },
  get withdrawn(): State {
    return [t("Taken back"), false];
  },
  get cancelled(): State {
    return [t("Cancelled"), false];
  },
};

export function leavePeriod(
  leave: Pick<LeaveRequest, "first_day" | "last_day" | "half_day">,
): string {
  if (leave.first_day === leave.last_day) {
    return leave.half_day
      ? t("Half of {first_day}", { first_day: formatDay(leave.first_day) })
      : formatDay(leave.first_day);
  }
  return t("{first_day} to {last_day}", {
    first_day: formatDay(leave.first_day),
    last_day: formatDay(leave.last_day),
  });
}

export const payrollStates: Record<PayrollRun["status"], State> = {
  get draft(): State {
    return [t("Being prepared"), false];
  },
  get waiting(): State {
    return [t("Waits for approval"), true];
  },
  get approved(): State {
    return [t("Approved"), false];
  },
  get discarded(): State {
    return [t("Discarded"), false];
  },
};

/** How a time came into the list, so that everyone can tell who says so. */
export function enteredBy(event: AttendanceEvent): string {
  if (event.source === "self") return t("On their own phone");
  if (event.source === "device") return t("By a machine");
  return t("Entered by {recorded_by}", { recorded_by: event.recorded_by ?? t("someone") });
}

/** The Monday of the week in which a day is. */
export function mondayOf(day: string): string {
  const at = new Date(day);
  return plusDays(day, -((at.getUTCDay() + 6) % 7));
}

export function plusDays(day: string, days: number): string {
  const at = new Date(day);
  at.setUTCDate(at.getUTCDate() + days);
  return at.toISOString().slice(0, 10);
}

const shortDay = dates({
  weekday: "short",
  day: "numeric",
  month: "short",
  timeZone: "UTC",
});
export const formatWeekday = (day: string) => shortDay.format(new Date(day));
