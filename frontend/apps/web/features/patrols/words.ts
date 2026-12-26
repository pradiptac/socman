import { t } from "@/lib/language";

/** What a printed code of a patrol holds. The words in front tell it from the pass of a visitor. */
const mark = "communityos-patrol:";

export const pointCode = (token: string) => mark + token;

export const readPointCode = (scanned: string) =>
  scanned.startsWith(mark) ? scanned.slice(mark.length) : undefined;

/** Reads "22:00, 1:30" as minutes after midnight, or gives nothing if a part is no time. */
export function readTimes(typed: string): number[] | undefined {
  const times = typed
    .split(/[\s,;]+/)
    .filter(Boolean)
    .map((part) => {
      const [, hours, minutes] = part.match(/^([01]?\d|2[0-3])[:.]([0-5]\d)$/) ?? [];
      return hours ? Number(hours) * 60 + Number(minutes) : -1;
    });
  return times.includes(-1) ? undefined : times;
}

/** "3 of 5 points" */
export const pointsOf = (scanned: number, points: number) =>
  t("{scanned} of {points} {value}", {
    scanned,
    points,
    value: points === 1 ? t("point") : t("points"),
  });
