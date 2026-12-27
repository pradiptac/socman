import { dates, inDays, t } from "@/lib/language";

const dateTime = dates({ dateStyle: "medium", timeStyle: "short" });
const date = dates({ dateStyle: "medium" });

export const formatDateTime = (iso: string) => dateTime.format(new Date(iso));
export const formatDate = (iso: string) => date.format(new Date(iso));

/** A day without a time, such as a move-in date. It is the same day in every timezone. */
const day = dates({ dateStyle: "medium", timeZone: "UTC" });
export const formatDay = (iso: string) => day.format(new Date(iso));

/** A moment as a date and time field wants it, in the timezone of the reader. */
export function localDateTime(iso: string): string {
  const at = new Date(iso);
  const two = (n: number) => String(n).padStart(2, "0");
  return `${at.getFullYear()}-${two(at.getMonth() + 1)}-${two(at.getDate())}T${two(at.getHours())}:${two(at.getMinutes())}`;
}

/** Today where the reader is, as a date field wants it. */
export const today = () => localDateTime(new Date().toISOString()).slice(0, 10);

/** How far away the day of a moment is, by the calendar of the reader. */
export const untilThen = (iso: string) =>
  inDays(Math.round((Date.parse(localDateTime(iso).slice(0, 10)) - Date.parse(today())) / 864e5));

/** A period whose end is the first day that no longer counts, or null when it is open. */
export type Period = { valid_from: string; valid_until: string | null };

export function phase(period: Period, on = today()): "past" | "current" | "upcoming" {
  if (period.valid_until && (period.valid_until <= on || period.valid_until <= period.valid_from))
    return "past";
  return period.valid_from > on ? "upcoming" : "current";
}

export function formatPeriod({ valid_from, valid_until }: Period): string {
  if (!valid_until) return t("Since {valid_from}", { valid_from: formatDay(valid_from) });
  return t("{valid_from} to {valid_until}", {
    valid_from: formatDay(valid_from),
    valid_until: formatDay(valid_until),
  });
}

/** How many digits follow the point in a currency: 2 for INR, 0 for JPY. */
export const decimals = (currency: string) =>
  new Intl.NumberFormat("en", { style: "currency", currency }).resolvedOptions()
    .maximumFractionDigits ?? 2;

const moneyFormats = new Map<string, Intl.NumberFormat>();

/** 12345600 becomes "₹1,23,456.00". Rupees are grouped the way they are in India, wherever the reader is. */
export function formatMoney(minor: number, currency: string, sign = true): string {
  const key = currency + sign;
  let format = moneyFormats.get(key);
  if (!format) {
    const digits = decimals(currency);
    format = new Intl.NumberFormat(
      currency === "INR" ? "en-IN" : undefined,
      sign
        ? { style: "currency", currency }
        : { minimumFractionDigits: digits, maximumFractionDigits: digits },
    );
    moneyFormats.set(key, format);
  }
  return format.format(minor / 10 ** decimals(currency)).replace("-", "−");
}

/** An amount the way someone would type it into a field. */
export const typedMoney = (minor: number, currency: string) =>
  (minor / 10 ** decimals(currency)).toFixed(decimals(currency));

const monthName = dates({
  month: "long",
  year: "numeric",
  timeZone: "UTC",
});
export const formatMonth = (iso: string) => monthName.format(new Date(iso));

/** 1536 becomes "2 KB". */
export const formatSize = (bytes: number) =>
  bytes < 1_000_000
    ? t("{value} KB", { value: Math.max(1, Math.round(bytes / 1000)) })
    : t("{value} MB", { value: (bytes / 1_000_000).toFixed(1) });

/** 3333 becomes "33.33%". */
export const formatShare = (basisPoints: number) => `${basisPoints / 100}%`;

/** "Chrome on Windows", or the reason why there is no better answer. */
export function deviceName(userAgent: string | null): string {
  if (!userAgent) return t("Unknown device");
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
  if (browser && system) return t("{browser} on {system}", { browser, system });
  return browser ?? system ?? t("Unknown device");
}
