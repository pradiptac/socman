"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";

import { Days } from "@/components/days";
import { Badge, Empty, Loaded, PageHeader, Panel } from "@/components/ui";
import { formatSpan } from "@/features/clubs/booking-list";
import { api, call } from "@/lib/api/client";
import { formatMoney, today } from "@/lib/format";
import { count, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

import { usePlaces } from "./data";
import { PlaceTabs } from "./tabs";
import { WaitingList } from "./waiting";
import { bookingStates } from "./words";

const monthsFrom = (day: string, n: number) => {
  const date = new Date(day);
  date.setUTCMonth(date.getUTCMonth() + n);
  return date.toISOString().slice(0, 10);
};

/** What is booked: of the own home, or of everyone for those who look after the places. */
export function Bookings() {
  const { societyId, me } = useCurrent();
  const places = usePlaces();
  const staff = places.data?.can.includes("see_all") ?? false;
  const [span, setSpan] = useState({ from: today(), until: monthsFrom(today(), 3) });
  const [place, setPlace] = useState("");
  const [waiting, setWaiting] = useState(false);
  const [ended, setEnded] = useState(false);
  const [mine, setMine] = useState(false);
  const filter = staff
    ? {
        ...span,
        place_id: place || undefined,
        waiting: waiting || undefined,
        ended: ended || undefined,
        mine: mine || undefined,
      }
    : ended
      ? { from: monthsFrom(today(), -12), until: monthsFrom(today(), 13), ended: true }
      : {};
  const bookings = useQuery({
    queryKey: ["place-bookings", societyId, filter],
    enabled: !!places.data,
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/place-bookings", {
            params: { path: { societyId }, query: filter },
          }),
        )
      ).data,
  });
  const tick = (label: string, value: boolean, set: (value: boolean) => void) => (
    <label className="flex min-h-11 items-center gap-2">
      <input
        type="checkbox"
        className="size-5"
        checked={value}
        onChange={(event) => set(event.target.checked)}
      />
      {label}
    </label>
  );
  return (
    <>
      <PlaceTabs />
      <PageHeader title={staff ? t("Bookings") : t("Bookings of your home")} />
      <div className="mb-4 flex flex-wrap items-center gap-x-6 gap-y-3">
        {staff ? (
          <>
            <Days {...span} set={(change) => setSpan({ ...span, ...change })} />
            <select
              className="control w-auto"
              aria-label={t("Place")}
              value={place}
              onChange={(event) => setPlace(event.target.value)}
            >
              <option value="">{t("All places")}</option>
              {places.data?.items.map((item) => (
                <option key={item.id} value={item.id}>
                  {item.name}
                </option>
              ))}
            </select>
            {tick(t("Only those that wait for an answer"), waiting, setWaiting)}
            {me.roles.includes("resident") && tick(t("Only of your home"), mine, setMine)}
            {tick(t("Cancelled ones too"), ended, setEnded)}
          </>
        ) : (
          tick(t("Earlier and cancelled ones too"), ended, setEnded)
        )}
      </div>
      <Loaded query={places.data ? bookings : places}>
        {() => (
          <Panel>
            {bookings.data?.items.length === 0 && (
              <Empty>
                {staff ? (
                  t("Nothing is booked in this time.")
                ) : (
                  <>
                    {t("Your home has booked nothing.")}{" "}
                    <Link href="/places" className="link">
                      {t("Book a place")}
                    </Link>
                  </>
                )}
              </Empty>
            )}
            <ul className="divide-y divide-border">
              {bookings.data?.items.map((b) => (
                <li
                  key={b.id}
                  className="grid items-center gap-x-6 gap-y-1 px-4 py-3 sm:grid-cols-[15rem_1fr_auto] sm:px-6"
                >
                  <span className="tabular-nums">{formatSpan(b.starts_at, b.ends_at)}</span>
                  <span>
                    <Link href={`/place-bookings/${b.id}`} className="link">
                      {b.place_name}
                    </Link>
                    <span className="block text-sm text-muted-foreground">
                      {[
                        b.unit_code,
                        count(b.people, "person", "people"),
                        b.repeats && t("every week"),
                        b.charge_minor > 0 &&
                          formatMoney(b.charge_minor, bookings.data?.currency ?? "INR"),
                      ]
                        .filter(Boolean)
                        .join(", ")}
                    </span>
                  </span>
                  <span className="flex flex-wrap gap-2">
                    {staff && b.status === "booked" && b.deposit_minor > 0 && (
                      <DepositBadge held={b.deposit_held_minor} />
                    )}
                    {b.status !== "booked" && (
                      <Badge attention={b.status === "requested"}>{bookingStates[b.status]}</Badge>
                    )}
                  </span>
                </li>
              ))}
            </ul>
            {bookings.data?.more && (
              <p className="border-t border-border px-4 py-3 sm:px-6">
                {t("There are more. Choose a shorter time to see them.")}
              </p>
            )}
          </Panel>
        )}
      </Loaded>
      <div className="mt-10">
        <WaitingList />
      </div>
    </>
  );
}

function DepositBadge({ held }: { held: number | null }) {
  if (held === null) return <Badge attention>{t("Deposit missing")}</Badge>;
  return held > 0 ? <Badge>{t("Deposit held")}</Badge> : <Badge>{t("Deposit settled")}</Badge>;
}
