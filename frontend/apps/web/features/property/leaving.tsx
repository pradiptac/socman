"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";

import { Button, Notice } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { formatDateTime, formatMoney } from "@/lib/format";
import { t, tx } from "@/lib/language";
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
  if (query.isPending) return <p role="status">{t("Looking for what is still open…")}</p>;
  if (query.error) {
    return (
      <Notice tone="warning">
        {t("What this home still owes could not be read. Look at its dues before you go on.")}
      </Notice>
    );
  }
  const { currency, due_minor, overdue_minor, credit_minor, deposits, bookings } = query.data;
  const money = (minor: number) => formatMoney(minor, currency ?? "INR");
  const deposit = can("finance.deposit.view");
  if (!due_minor && !credit_minor && !deposits.length && !bookings.length) {
    return <Notice>{t("Nothing is open: no dues, no deposit and no bookings.")}</Notice>;
  }
  return (
    <Notice tone="warning">
      <p className="font-semibold">{t("Still open for this home")}</p>
      <ul className="list-disc space-y-1 pl-5">
        {due_minor > 0 && (
          <li>
            {t("{due_minor} to pay{overdue_minor}.", {
              due_minor: money(due_minor),
              overdue_minor:
                overdue_minor > 0 &&
                t(", of which {overdue_minor} is late", { overdue_minor: money(overdue_minor) }),
            })}{" "}
            {seesDues(can) && (
              <Link href={`/dues/${unitId}`} className="link">
                {t("See the bills")}
              </Link>
            )}
          </li>
        )}
        {credit_minor > 0 && (
          <li>{t("{credit_minor} that it paid ahead.", { credit_minor: money(credit_minor) })}</li>
        )}
        {deposits.map((held) => (
          <li key={held.id}>
            {t("{held_minor} held as", { held_minor: money(held.held_minor) })}{" "}
            {deposit ? (
              <Link href={`/deposits/${held.id}`} className="link">
                {t("deposit {number}", { number: held.number })}
              </Link>
            ) : (
              t("deposit {number}", { number: held.number })
            )}
            : {held.purpose}
          </li>
        ))}
        {bookings.map((booking) => (
          <li key={booking.id}>
            {tx(
              "<1>{place_name}</1> on {starts_at}{status}{billed}",
              {
                place_name: booking.place_name,
                starts_at: formatDateTime(booking.starts_at),
                status: booking.status === "requested" && t(", not yet approved"),
                billed: booking.billed && t(", on a bill already"),
              },
              {
                1: (inner) => (
                  <Link href={`/place-bookings/${booking.id}`} className="link">
                    {inner}
                  </Link>
                ),
              },
            )}
          </li>
        ))}
      </ul>
      {can("amenity.booking.approve") && (
        <CancelBookings
          unitId={unitId}
          bookings={bookings.filter(
            (booking) =>
              !booking.billed && new Date(booking.starts_at) > new Date(query.dataUpdatedAt),
          )}
        />
      )}
      <p>{t("You can go on all the same.")}</p>
    </Notice>
  );
}

/**
 * Cancels those that the office chose, all or none. It stands inside the form of the move, so it has no form and no
 * text field of its own: pressing Enter there would record the move.
 */
function CancelBookings({
  unitId,
  bookings,
}: {
  unitId: string;
  bookings: { id: string; place_name: string; starts_at: string }[];
}) {
  const client = useQueryClient();
  const [kept, keep] = useState<string[]>([]);
  const [asking, ask] = useState(false);
  const chosen = bookings.filter((booking) => !kept.includes(booking.id));
  const cancel = useMutation({
    mutationFn: () =>
      call(
        api.POST("/units/{unitId}/place-bookings/cancel", {
          params: { path: { unitId } },
          body: {
            booking_ids: chosen.map((booking) => booking.id),
            reason: t("The household moves out."),
          },
        }),
      ),
    onSettled: () => {
      ask(false);
      return client.invalidateQueries();
    },
  });
  if (bookings.length === 0) return null;
  const many =
    chosen.length === 1 ? t("1 booking") : t("{count} bookings", { count: chosen.length });
  return (
    <fieldset className="space-y-2">
      <legend className="font-semibold">{t("Cancel bookings of this home")}</legend>
      {bookings.map((booking) => (
        <label key={booking.id} className="flex items-center gap-2">
          <input
            type="checkbox"
            checked={!kept.includes(booking.id)}
            onChange={(event) => {
              ask(false);
              keep(
                event.target.checked
                  ? kept.filter((id) => id !== booking.id)
                  : [...kept, booking.id],
              );
            }}
          />
          {t("{place_name} on {starts_at}", {
            place_name: booking.place_name,
            starts_at: formatDateTime(booking.starts_at),
          })}
        </label>
      ))}
      {cancel.error && (
        <p role="alert" className="font-medium text-destructive">
          {cancel.error.message}
        </p>
      )}
      {asking ? (
        <div className="flex flex-wrap items-center gap-3">
          <p role="status">
            {t(
              "Cancel {many} without a charge? Everybody who booked is told. The home also leaves the waiting lists of these places.",
              { many },
            )}
          </p>
          <Button variant="danger" disabled={cancel.isPending} onClick={() => cancel.mutate()}>
            {t("Yes, cancel")}
          </Button>
          <Button onClick={() => ask(false)}>{t("Keep them")}</Button>
        </div>
      ) : (
        <Button disabled={chosen.length === 0} onClick={() => ask(true)}>
          {t("Cancel {many}", { many })}
        </Button>
      )}
    </fieldset>
  );
}
