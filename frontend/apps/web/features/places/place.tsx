"use client";

import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";

import { Done } from "@/components/forms";
import { Button, Empty, Loaded, Notice, PageHeader, Panel, Prose, Section } from "@/components/ui";
import { openingTimes } from "@/features/clubs/words";
import { formatTime } from "@/features/clubs/booking-list";
import type { Place, PlaceSlot } from "@/lib/api/client";
import { formatDay, formatMoney, today } from "@/lib/format";
import { dates, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";

import { BookDialog } from "./book-dialog";
import { usePlaces, useTimes } from "./data";
import { PlaceTabs } from "./tabs";
import { WaitDialog, WaitingList } from "./waiting";
import { cancelRules, length, priceWords } from "./words";

/** One place with its free times. */
export function PlaceDetails({ id }: { id: string }) {
  const places = usePlaces();
  return (
    <>
      <PlaceTabs />
      <Loaded query={places}>
        {({ items, currency, can }) => {
          const place = items.find((item) => item.id === id);
          return place ? (
            <Times place={place} currency={currency} forOthers={can.includes("book_for_others")} />
          ) : (
            <Notice tone="warning">
              {t("This place can no longer be booked.")}{" "}
              <Link href="/places" className="link">
                {t("See the other places")}
              </Link>
            </Notice>
          );
        }}
      </Loaded>
    </>
  );
}

const weekday = dates({ weekday: "short", timeZone: "UTC" });
const dayOfMonth = dates({ day: "numeric", month: "short", timeZone: "UTC" });
const daysAfter = (day: string, n: number) =>
  new Date(Date.parse(day) + n * 86_400_000).toISOString().slice(0, 10);

function Times({
  place,
  currency,
  forOthers,
}: {
  place: Place;
  currency: string;
  forOthers: boolean;
}) {
  const { may } = useCurrent();
  const openNew = useOpenNew();
  const router = useRouter();
  const path = usePathname();
  const query = useSearchParams();
  const { open, done, show, close, finish } = useDialogs<{
    name: "book" | "wait";
    slot: PlaceSlot;
  }>();
  // The day stays in the address, so that going back leads to the same times.
  const day = query.get("day") ?? today();
  const pick = (next: string) => router.replace(`${path}?day=${next}`, { scroll: false });
  const times = useTimes(place, day);
  const books = may("amenity.booking.create") && place.status === "active";
  const days = Array.from({ length: Math.min(place.book_ahead_days, 6) + 1 }, (_, i) =>
    daysAfter(today(), i),
  );
  return (
    <>
      <PageHeader title={place.name} intro={place.description ?? undefined} />
      <Done message={done} />
      <div className="mb-5 flex flex-wrap items-end gap-x-6 gap-y-3">
        <label>
          <span className="block font-medium">{t("Day")}</span>
          <input
            type="date"
            className="control w-auto"
            value={day}
            min={today()}
            max={forOthers ? undefined : times.data?.last_day}
            onChange={(event) => event.target.value && pick(event.target.value)}
          />
        </label>
        <p className="pb-2.5 text-muted-foreground">{priceWords(place, currency)}</p>
      </div>
      <div role="group" aria-label={t("Days")} className="mb-5 flex flex-wrap gap-2">
        {days.map((d) => (
          <button
            key={d}
            type="button"
            aria-pressed={d === day}
            onClick={() => pick(d)}
            className="min-h-11 rounded-md border border-input bg-card px-3 py-1 text-left leading-tight hover:border-foreground aria-pressed:border-primary aria-pressed:bg-primary aria-pressed:text-white"
          >
            <span className="block text-sm">
              {d === today() ? t("Today") : weekday.format(new Date(d))}
            </span>
            <span className="font-semibold">{dayOfMonth.format(new Date(d))}</span>
          </button>
        ))}
      </div>
      <div className="space-y-10">
        <Loaded query={times}>
          {({ slots, last_day }) => (
            <Panel>
              <DaySheet
                slots={slots.filter((slot) => slot.day === day)}
                currency={currency}
                several={place.bookings_at_once > 1}
                onPick={
                  books && (forOthers || day <= last_day)
                    ? (slot) => show({ name: slot.state === "free" ? "book" : "wait", slot })
                    : undefined
                }
              />
              {!forOthers && day > last_day && (
                <p className="border-t border-border px-4 py-3">
                  {t("This can be booked until {last_day} at the moment.", {
                    last_day: formatDay(last_day),
                  })}
                </p>
              )}
            </Panel>
          )}
        </Loaded>
        <WaitingList placeId={place.id} />
        <Section title={t("Good to know")}>
          <Panel className="space-y-4 p-6">
            <dl className="grid gap-x-8 gap-y-1 sm:grid-cols-[max-content_1fr]">
              {openingTimes(place.hours).map(([when, hours]) => (
                <div key={when} className="contents">
                  <dt className="font-medium">{when}</dt>
                  <dd className="mb-2 sm:mb-0">{hours}</dd>
                </div>
              ))}
            </dl>
            <p>
              {t("One booking takes {length}, or up to {most} of these in a row.", {
                length: length(place.slot_minutes),
                most: place.max_slots,
              })}{" "}
              {cancelRules(
                place,
                Math.max(place.price_minor, ...place.prices.map((p) => p.price_minor)),
              )}
            </p>
            {place.deposit_minor > 0 && (
              <p>
                {t("The office also asks for a deposit of {amount}, which you get back.", {
                  amount: formatMoney(place.deposit_minor, currency),
                })}
              </p>
            )}
            {place.rules && (
              <div>
                <h3 className="font-medium">{t("Rules")}</h3>
                <Prose>{place.rules}</Prose>
              </div>
            )}
          </Panel>
        </Section>
      </div>
      {open?.name === "wait" && times.data && (
        <WaitDialog
          place={place}
          slot={open.slot}
          slots={times.data.slots}
          forOthers={forOthers}
          onClose={close}
          onDone={finish}
        />
      )}
      {open?.name === "book" && times.data && (
        <BookDialog
          place={place}
          currency={currency}
          slot={open.slot}
          slots={times.data.slots}
          forOthers={forOthers}
          onClose={close}
          onDone={(id) => openNew(`/place-bookings/${id}`)}
        />
      )}
    </>
  );
}

function DaySheet({
  slots,
  currency,
  several,
  onPick,
}: {
  slots: PlaceSlot[];
  currency: string;
  /** Whether more than one booking fits at the same time. */
  several: boolean;
  onPick?: (slot: PlaceSlot) => void;
}) {
  const shown = slots.filter((slot) => slot.state !== "past");
  if (shown.length === 0) {
    return <Empty>{t("There is no more time on this day. Choose another day.")}</Empty>;
  }
  return (
    <ul className="divide-y divide-border">
      {shown.map((slot) => {
        const when = t("{starts_at} to {ends_at}", {
          starts_at: formatTime(slot.starts_at),
          ends_at: formatTime(slot.ends_at),
        });
        return (
          <li
            key={slot.starts_at}
            className="flex min-h-14 flex-wrap items-center justify-between gap-x-6 gap-y-1 px-4 py-2 sm:px-6"
          >
            <span>
              <span className="font-medium tabular-nums">{when}</span>
              <span className="block text-sm text-muted-foreground">
                {slot.state === "free"
                  ? [
                      slot.price_minor === 0 ? t("Free") : formatMoney(slot.price_minor, currency),
                      several && t("{free} left", { free: slot.free }),
                    ]
                      .filter(Boolean)
                      .join(", ")
                  : slot.state === "closed"
                    ? [t("Closed"), slot.note].filter(Boolean).join(": ")
                    : slot.yours
                      ? t("Your booking")
                      : t("Taken")}
                {slot.state === "free" && slot.yours && `, ${t("Your booking")}`}
              </span>
            </span>
            {slot.state === "taken" && !slot.yours && onPick && (
              <Button variant="quiet" onClick={() => onPick(slot)}>
                {t("Wait for it")}
                <span className="sr-only"> {when}</span>
              </Button>
            )}
            {slot.state === "free" && onPick && (
              <Button onClick={() => onPick(slot)}>
                {t("Book")}
                <span className="sr-only"> {when}</span>
              </Button>
            )}
          </li>
        );
      })}
    </ul>
  );
}
