import type { VisitorPass } from "@/lib/api/client";
import { formatDay } from "@/lib/format";

/** Monday is 1, as in ISO 8601. */
export const weekdays = [1, 2, 3, 4, 5, 6, 7].map((number) => ({
  number,
  // 1 January 2024 was a Monday.
  name: new Intl.DateTimeFormat(undefined, { weekday: "long", timeZone: "UTC" }).format(
    Date.UTC(2024, 0, number),
  ),
}));

export const toMinutes = (time: string) => {
  const [hours = "0", minutes = "0"] = time.split(":");
  return Number(hours) * 60 + Number(minutes);
};

const two = (n: number) => String(n).padStart(2, "0");
export const toTime = (minutes: number) => `${two(Math.floor(minutes / 60))}:${two(minutes % 60)}`;

type Times = Pick<
  VisitorPass,
  "first_day" | "last_day" | "weekdays" | "from_minute" | "until_minute"
>;

/** "3 Mar 2026, 09:00 to 17:00", or the days of the week between two dates. */
export function whenOf(pass: Times): string {
  const days =
    pass.first_day === pass.last_day
      ? formatDay(pass.first_day)
      : `${formatDay(pass.first_day)} to ${formatDay(pass.last_day)}`;
  const only = pass.weekdays?.length
    ? `only ${pass.weekdays.map((day) => weekdays[day - 1]!.name).join(", ")}`
    : "";
  const allDay = pass.from_minute === 0 && pass.until_minute === 1440;
  const overnight = pass.until_minute <= pass.from_minute ? " the next day" : "";
  const hours = allDay
    ? "all day"
    : `${toTime(pass.from_minute)} to ${toTime(pass.until_minute)}${overnight}`;
  return [days, only, hours].filter(Boolean).join(", ");
}
