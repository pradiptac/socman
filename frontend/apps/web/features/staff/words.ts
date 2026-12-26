import type {
  AttendanceEvent,
  Employee,
  LeaveRequest,
  PayrollRun,
  WorkDay,
} from "@/lib/api/client";
import { formatDay } from "@/lib/format";
import type { State } from "@/features/purchasing/words";

export const employmentKinds: Record<Employee["kind"], string> = {
  full_time: "Full time",
  part_time: "Part time",
  contract: "On contract",
};

export const paperKinds: Record<NonNullable<Employee["documents"]>[number]["kind"], string> = {
  contract: "Work contract",
  identity: "Proof of identity",
  police_check: "Police check",
  licence: "Licence",
  certificate: "Certificate",
  other: "Something else",
};

/** The number that the API gives a day of the week, and its name. Weeks start on Monday here. */
export const weekdays: [string, string][] = [
  ["1", "Monday"],
  ["2", "Tuesday"],
  ["3", "Wednesday"],
  ["4", "Thursday"],
  ["5", "Friday"],
  ["6", "Saturday"],
  ["0", "Sunday"],
];

export function daysOff(days: number[]): string {
  const names = weekdays.filter(([day]) => days.includes(Number(day))).map(([, name]) => name);
  return names.length > 0 ? names.join(", ") : "None";
}

/** 95 becomes "1 h 35 min". */
export function duration(minutes: number): string {
  const [hours, rest] = [Math.floor(minutes / 60), minutes % 60];
  if (hours === 0) return `${rest} min`;
  return rest === 0 ? `${hours} h` : `${hours} h ${rest} min`;
}

/** 0.5 becomes "half a day", and 2.5 "2.5 days". */
export function dayCount(days: number): string {
  if (days === 0.5) return "half a day";
  return days === 1 ? "1 day" : `${days} days`;
}

const clock = new Intl.DateTimeFormat(undefined, { timeStyle: "short" });
export const atClock = (iso: string) => clock.format(new Date(iso));

export const hoursOf = ({ first_in, last_out }: WorkDay) =>
  `${atClock(first_in)} to ${last_out ? atClock(last_out) : "now"}`;

export const leaveStates: Record<LeaveRequest["status"], State> = {
  waiting: ["Waits for an answer", true],
  approved: ["Approved", false],
  declined: ["Turned down", false],
  withdrawn: ["Taken back", false],
  cancelled: ["Cancelled", false],
};

export function leavePeriod(
  leave: Pick<LeaveRequest, "first_day" | "last_day" | "half_day">,
): string {
  if (leave.first_day === leave.last_day) {
    return leave.half_day ? `Half of ${formatDay(leave.first_day)}` : formatDay(leave.first_day);
  }
  return `${formatDay(leave.first_day)} to ${formatDay(leave.last_day)}`;
}

export const payrollStates: Record<PayrollRun["status"], State> = {
  draft: ["Being prepared", false],
  waiting: ["Waits for approval", true],
  approved: ["Approved", false],
  discarded: ["Discarded", false],
};

/** How a time came into the list, so that everyone can tell who says so. */
export function enteredBy(event: AttendanceEvent): string {
  if (event.source === "self") return "On their own phone";
  if (event.source === "device") return "By a machine";
  return `Entered by ${event.recorded_by ?? "someone"}`;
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

const shortDay = new Intl.DateTimeFormat(undefined, {
  weekday: "short",
  day: "numeric",
  month: "short",
  timeZone: "UTC",
});
export const formatWeekday = (day: string) => shortDay.format(new Date(day));
