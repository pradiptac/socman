import { weekdays, toTime } from "@/features/visitors/schedule";
import type { Work } from "@/lib/api/client";
import { t } from "@/lib/language";

/** What became of the work, and whether somebody has to do something. */
export const workStatus: Record<Work["status"], [words: string, waits: boolean]> = {
  get asked(): [string, boolean] {
    return [t("Waits for the office"), true];
  },
  get approved(): [string, boolean] {
    return [t("Allowed"), false];
  },
  get declined(): [string, boolean] {
    return [t("Not allowed"), false];
  },
  get withdrawn(): [string, boolean] {
    return [t("Taken back"), false];
  },
  get ended(): [string, boolean] {
    return [t("Finished"), false];
  },
  get stopped(): [string, boolean] {
    return [t("Stopped by the office"), true];
  },
  get over(): [string, boolean] {
    return [t("No longer goes on"), false];
  },
};

/** "Monday, Tuesday, 09:00 to 18:00". */
export const hoursWords = (hours: NonNullable<Work["hours"]>) =>
  [
    hours.weekdays.length === 7
      ? t("Every day")
      : hours.weekdays.map((day) => weekdays[day - 1]!.name).join(", "),
    t("{from} to {until}", { from: toTime(hours.from_minute), until: toTime(hours.until_minute) }),
  ].join(", ");
