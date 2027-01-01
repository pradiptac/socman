"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";

import { Notice } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { formatDateTime, formatMoney } from "@/lib/format";
import { seesDues } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";

/** What is still open when a household leaves, for the office. It never blocks the move: see ADR-0067. */
export function StillOpen({ unitId }: { unitId: string }) {
  const { can } = useCurrent();
  const query = useQuery({
    queryKey: ["leaving", unitId],
    queryFn: async () =>
      (await call(api.GET("/units/{unitId}/leaving", { params: { path: { unitId } } }))).data,
  });
  if (query.isPending) return <p role="status">Looking for what is still open…</p>;
  if (query.error) {
    return (
      <Notice tone="warning">
        What this home still owes could not be read. Look at its dues before you go on.
      </Notice>
    );
  }
  const { currency, due_minor, overdue_minor, credit_minor, deposits, bookings } = query.data;
  const money = (minor: number) => formatMoney(minor, currency ?? "INR");
  const deposit = can("finance.deposit.view");
  if (!due_minor && !credit_minor && !deposits.length && !bookings.length) {
    return <Notice>Nothing is open: no dues, no deposit and no bookings.</Notice>;
  }
  return (
    <Notice tone="warning">
      <p className="font-semibold">Still open for this home</p>
      <ul className="list-disc space-y-1 pl-5">
        {due_minor > 0 && (
          <li>
            {money(due_minor)} to pay
            {overdue_minor > 0 && `, of which ${money(overdue_minor)} is late`}.{" "}
            {seesDues(can) && (
              <Link href={`/dues/${unitId}`} className="link">
                See the bills
              </Link>
            )}
          </li>
        )}
        {credit_minor > 0 && <li>{money(credit_minor)} that it paid ahead.</li>}
        {deposits.map((held) => (
          <li key={held.id}>
            {money(held.held_minor)} held as{" "}
            {deposit ? (
              <Link href={`/deposits/${held.id}`} className="link">
                deposit {held.number}
              </Link>
            ) : (
              `deposit ${held.number}`
            )}
            : {held.purpose}
          </li>
        ))}
        {bookings.map((booking) => (
          <li key={booking.id}>
            <Link href={`/place-bookings/${booking.id}`} className="link">
              {booking.place_name}
            </Link>{" "}
            on {formatDateTime(booking.starts_at)}
            {booking.status === "requested" && ", not yet approved"}
          </li>
        ))}
      </ul>
      <p>You can go on all the same.</p>
    </Notice>
  );
}
