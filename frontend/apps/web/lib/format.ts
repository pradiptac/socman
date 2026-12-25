const dateTime = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" });
const date = new Intl.DateTimeFormat(undefined, { dateStyle: "medium" });

export const formatDateTime = (iso: string) => dateTime.format(new Date(iso));
export const formatDate = (iso: string) => date.format(new Date(iso));

/** A day without a time, such as a move-in date. It is the same day in every timezone. */
const day = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeZone: "UTC" });
export const formatDay = (iso: string) => day.format(new Date(iso));

/** A moment as a date and time field wants it, in the timezone of the reader. */
export function localDateTime(iso: string): string {
  const at = new Date(iso);
  const two = (n: number) => String(n).padStart(2, "0");
  return `${at.getFullYear()}-${two(at.getMonth() + 1)}-${two(at.getDate())}T${two(at.getHours())}:${two(at.getMinutes())}`;
}

/** Today where the reader is, as a date field wants it. */
export const today = () => localDateTime(new Date().toISOString()).slice(0, 10);

/** A period whose end is the first day that no longer counts, or null when it is open. */
export type Period = { valid_from: string; valid_until: string | null };

export function phase(period: Period, on = today()): "past" | "current" | "upcoming" {
  if (period.valid_until && (period.valid_until <= on || period.valid_until <= period.valid_from))
    return "past";
  return period.valid_from > on ? "upcoming" : "current";
}

export function formatPeriod({ valid_from, valid_until }: Period): string {
  if (!valid_until) return `Since ${formatDay(valid_from)}`;
  return `${formatDay(valid_from)} to ${formatDay(valid_until)}`;
}

/** 3333 becomes "33.33%". */
export const formatShare = (basisPoints: number) => `${basisPoints / 100}%`;

/** "Chrome on Windows", or the reason why there is no better answer. */
export function deviceName(userAgent: string | null): string {
  if (!userAgent) return "Unknown device";
  const find = (names: [RegExp, string][]) =>
    names.find(([pattern]) => pattern.test(userAgent))?.[1];
  // Order matters: Edge also says Chrome, Chrome also says Safari, and Android also says Linux.
  const browser = find([
    [/Edg/, "Edge"],
    [/Firefox|FxiOS/, "Firefox"],
    [/Chrome|CriOS/, "Chrome"],
    [/Safari/, "Safari"],
  ]);
  const system = find([
    [/iPhone/, "iPhone"],
    [/iPad/, "iPad"],
    [/Android/, "Android"],
    [/Windows/, "Windows"],
    [/Mac OS X/, "Mac"],
    [/Linux/, "Linux"],
  ]);
  if (browser && system) return `${browser} on ${system}`;
  return browser ?? system ?? "Unknown device";
}
