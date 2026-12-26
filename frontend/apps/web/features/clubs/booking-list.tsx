import Link from "next/link";
import type { ReactNode } from "react";

import { Badge, Empty, Panel } from "@/components/ui";
import type { ClubBookingItem } from "@/lib/api/client";

import { bookingStates, count } from "./words";

const dayFormat = new Intl.DateTimeFormat(undefined, {
  weekday: "short",
  day: "numeric",
  month: "short",
});
const timeFormat = new Intl.DateTimeFormat(undefined, { hour: "numeric", minute: "2-digit" });

export const formatTime = (iso: string) => timeFormat.format(new Date(iso));

/** "Sun, 27 Dec, 07:00 to 08:00" */
export function formatSpan(starts: string, ends: string): string {
  const from = dayFormat.format(new Date(starts));
  const until = dayFormat.format(new Date(ends));
  // Midnight belongs to the day that ends.
  const sameDay = from === until || Date.parse(ends) - Date.parse(starts) < 86_400_000;
  return `${from}, ${formatTime(starts)} to ${sameDay ? "" : `${until}, `}${formatTime(ends)}`;
}

/** Bookings, each with its time first. `names` adds who booked, and `action` what staff can do with one. */
export function BookingList({
  rows,
  empty,
  names = false,
  days = true,
  action,
}: {
  rows: ClubBookingItem[];
  empty: string;
  names?: boolean;
  /** False where all are on the same day. */
  days?: boolean;
  action?: (booking: ClubBookingItem) => ReactNode;
}) {
  return (
    <Panel>
      {rows.length === 0 ? (
        <Empty>{empty}</Empty>
      ) : (
        <ul className="divide-y divide-border">
          {rows.map((booking) => (
            <li
              key={booking.id}
              className="grid items-center gap-x-6 gap-y-1 px-4 py-3 sm:grid-cols-[13rem_1fr_auto] sm:px-6"
            >
              <span className="tabular-nums">
                {days
                  ? formatSpan(booking.starts_at, booking.ends_at)
                  : `${formatTime(booking.starts_at)} to ${formatTime(booking.ends_at)}`}
              </span>
              <span>
                <Link href={`/bookings/${booking.id}`} className="link">
                  {names ? booking.name : booking.what}
                </Link>
                <span className="block text-sm text-muted-foreground">
                  {[
                    names && booking.what,
                    names && booking.member_number && `member ${booking.member_number}`,
                    count(booking.people, "person", "people"),
                  ]
                    .filter(Boolean)
                    .join(", ")}
                </span>
              </span>
              <span className="flex flex-wrap items-center gap-3">
                {booking.status !== "booked" && (
                  <Badge attention={["waiting", "missed"].includes(booking.status)}>
                    {booking.status === "arrived" && booking.arrived < booking.people
                      ? `${booking.arrived} of ${booking.people} arrived`
                      : bookingStates[booking.status]}
                  </Badge>
                )}
                {action?.(booking)}
              </span>
            </li>
          ))}
        </ul>
      )}
    </Panel>
  );
}
