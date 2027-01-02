import type { VisitorPass } from "@/lib/api/client";
import { formatDay } from "@/lib/format";
import { dates, t } from "@/lib/language";

/** Monday is 1, as in ISO 8601. */
export const weekdays = [1, 2, 3, 4, 5, 6, 7].map((number) => ({
  number,
  // 1 January 2024 was a Monday.
  get name() {
    return dates({ weekday: "long", timeZone: "UTC" }).format(Date.UTC(2024, 0, number));
  },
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

export const daysOf = (x: { first_day: string; last_day: string }) =>
  x.first_day === x.last_day
    ? formatDay(x.first_day)
    : t("{first_day} to {last_day}", {
        first_day: formatDay(x.first_day),
        last_day: formatDay(x.last_day),
      });

/** "3 Mar 2026, 09:00 to 17:00", or the days of the week between two dates. */
export function whenOf(pass: Times): string {
  const only = pass.weekdays?.length
    ? t("only {value}", { value: pass.weekdays.map((day) => weekdays[day - 1]!.name).join(", ") })
    : "";
  const allDay = pass.from_minute === 0 && pass.until_minute === 1440;
  const overnight = pass.until_minute <= pass.from_minute ? " " + t("the next day") : "";
  const hours = allDay
    ? t("all day")
    : t("{value} to {value2}{overnight}", {
        value: toTime(pass.from_minute),
        value2: toTime(pass.until_minute),
        overnight,
      });
  return [daysOf(pass), only, hours].filter(Boolean).join(", ");
}
