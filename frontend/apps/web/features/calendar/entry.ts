import type { CalendarEntry } from "@/lib/api/client";
import { formatMoney } from "@/lib/format";
import { t } from "@/lib/language";

type Kind = CalendarEntry["kind"];

/** What an entry is called, and the screen it comes from. */
export const kinds: Record<Kind, { name: () => string; href: (id: string) => string }> = {
  meeting: { name: () => t("Meeting"), href: (id) => `/meetings/${id}` },
  booking: { name: () => t("Shared place"), href: (id) => `/place-bookings/${id}` },
  club_booking: { name: () => t("Club booking"), href: (id) => `/bookings/${id}` },
  bill: { name: () => t("Bill is due"), href: (id) => `/bills/${id}` },
  shift: { name: () => t("Your shift"), href: () => "/my-work" },
  poll: { name: () => t("Last day to vote"), href: (id) => `/polls/${id}` },
  contract: { name: () => t("Contract ends"), href: () => "/contracts" },
  vendor_contract: { name: () => t("Contract ends"), href: () => "/purchasing/contracts" },
  agreement: { name: () => t("Rental agreement ends"), href: () => "/rental-agreements" },
  task: { name: () => t("Your task"), href: (id) => `/tasks/${id}` },
  deposit: { name: () => t("Fixed deposit ends"), href: (id) => `/fixed-deposits/${id}` },
};

/** What stands in the calendar of the phone. */
export const fullTitle = (entry: CalendarEntry) =>
  `${kinds[entry.kind].name()}: ${entry.title || t("without a number")}`;

/** The amount and the place, if there are any. */
export const more = (entry: CalendarEntry) =>
  [
    entry.place,
    entry.amount_minor !== null &&
      entry.currency &&
      t("{amount} open", { amount: formatMoney(entry.amount_minor, entry.currency) }),
  ]
    .filter(Boolean)
    .join(", ");

/** Text inside a calendar file, where these characters mean something. */
const plain = (text: string) =>
  text
    .replace(/\\/g, "\\\\")
    .replace(/[,;]/g, "\\$&")
    .replace(/\r\n?|\n/g, "\\n");

/** A line has at most 75 bytes. The next one begins with a space. A character is never cut. */
function folded(line: string): string {
  const rows: string[] = [""];
  let bytes = 0;
  for (const one of line) {
    const size = new TextEncoder().encode(one).length;
    if (bytes + size > 74) {
      rows.push("");
      bytes = 0;
    }
    rows[rows.length - 1] += one;
    bytes += size;
  }
  return rows.join("\r\n ");
}

const moment = (iso: string) =>
  new Date(iso).toISOString().replace(/[-:]/g, "").replace(/\.\d+/, "");
const dayAfter = (day: string) => {
  const next = new Date(`${day}T00:00:00Z`);
  next.setUTCDate(next.getUTCDate() + 1);
  return next.toISOString().slice(0, 10);
};
const date = (day: string) => day.replaceAll("-", "");
/** An hour for what has no end, like a meeting. */
export const endOf = (entry: CalendarEntry) =>
  entry.ends_at ?? new Date(Date.parse(entry.starts_at!) + 3_600_000).toISOString();

/** One entry as a file that every calendar reads (RFC 5545). */
export function calendarFile(entry: CalendarEntry, now = new Date()): string {
  return [
    "BEGIN:VCALENDAR",
    "VERSION:2.0",
    "PRODID:-//CommunityOS//Calendar//EN",
    "BEGIN:VEVENT",
    `UID:${entry.kind}-${entry.id}@communityos`,
    `DTSTAMP:${moment(now.toISOString())}`,
    ...(entry.starts_at
      ? [`DTSTART:${moment(entry.starts_at)}`, `DTEND:${moment(endOf(entry))}`]
      : [
          `DTSTART;VALUE=DATE:${date(entry.day)}`,
          `DTEND;VALUE=DATE:${date(dayAfter(entry.day))}`,
          "TRANSP:TRANSPARENT",
        ]),
    `SUMMARY:${plain(fullTitle(entry))}`,
    ...(entry.place ? [`LOCATION:${plain(entry.place)}`] : []),
    "END:VEVENT",
    "END:VCALENDAR",
    "",
  ]
    .map(folded)
    .join("\r\n");
}
