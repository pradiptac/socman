"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";

import { Empty, Loaded, Notice, PageHeader, Panel } from "@/components/ui";
import { api, call, type Club, type ClubFacility, type ClubSlot } from "@/lib/api/client";
import { formatDay, today } from "@/lib/format";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";

import { BookDialog } from "./book-dialog";
import { formatSpan, formatTime } from "./booking-list";
import { priceWords } from "./club";
import { useFacilities } from "./data";
import { InClub, useMayIn } from "./frame";
import { count } from "./words";

/** The day sheet of a facility, as it would hang at the desk of the club. */
export function Book({ id }: { id: string }) {
  const facilities = useFacilities(id);
  return (
    <InClub id={id}>
      {(club) => (
        <>
          <PageHeader title="Book a place" />
          <Loaded query={facilities}>
            {(rows) => {
              const open = rows.filter((facility) => facility.status === "active");
              return open.length === 0 ? (
                <Panel>
                  <Empty>Nothing can be booked here yet.</Empty>
                </Panel>
              ) : (
                <Sheet club={club} facilities={open} />
              );
            }}
          </Loaded>
        </>
      )}
    </InClub>
  );
}

const weekday = new Intl.DateTimeFormat(undefined, { weekday: "short", timeZone: "UTC" });
const dayOfMonth = new Intl.DateTimeFormat(undefined, {
  day: "numeric",
  month: "short",
  timeZone: "UTC",
});
const daysAfter = (day: string, n: number) =>
  new Date(Date.parse(day) + n * 86_400_000).toISOString().slice(0, 10);

function Sheet({ club, facilities }: { club: Club; facilities: ClubFacility[] }) {
  const { may } = useCurrent();
  const mayIn = useMayIn(club);
  const openNew = useOpenNew();
  const router = useRouter();
  const path = usePathname();
  const query = useSearchParams();
  const { open, show, close } = useDialogs<{ name: "book"; slot: ClubSlot }>();
  // What is shown stays in the address, so that going back leads to the same sheet.
  const facility = facilities.find((f) => f.id === query.get("facility")) ?? facilities[0]!;
  const day = query.get("day") ?? today();
  const set = (change: Record<string, string>) => {
    const next = new URLSearchParams(query);
    for (const [name, value] of Object.entries(change)) next.set(name, value);
    router.replace(`${path}?${next}`, { scroll: false });
  };
  const sheet = useQuery({
    queryKey: ["club-availability", facility.id, day],
    staleTime: 0, // Others book at the same time.
    refetchInterval: 60_000,
    queryFn: async () =>
      (
        await call(
          api.GET("/facilities/{facilityId}/availability", {
            params: { path: { facilityId: facility.id }, query: { day } },
          }),
        )
      ).data,
  });
  const staff = mayIn("club.booking.create");
  const member = club.membership?.state === "current";
  const books = staff || (member && may("club.booking.create"));
  const lastDay = sheet.data?.last_day;
  // Staff can book for later days than members, with the date field.
  const days = Array.from({ length: Math.min(facility.book_ahead_days, 6) + 1 }, (_, i) =>
    daysAfter(today(), i),
  );
  return (
    <>
      {!books && (
        <div className="mb-6">
          <Notice>
            {club.membership ? (
              "Your membership is not active, so you can look but not book."
            ) : (
              <>
                Only members can book.{" "}
                <Link href={`/clubs/${club.id}`} className="link">
                  Become a member
                </Link>
              </>
            )}
          </Notice>
        </div>
      )}
      <div className="mb-5 flex flex-wrap items-end gap-x-6 gap-y-3">
        <label className="min-w-0 max-sm:w-full">
          <span className="block font-medium">Where</span>
          <select
            className="control sm:min-w-56"
            value={facility.id}
            onChange={(event) => set({ facility: event.target.value })}
          >
            {facilities.map((f) => (
              <option key={f.id} value={f.id}>
                {f.name}
              </option>
            ))}
          </select>
        </label>
        <label>
          <span className="block font-medium">Day</span>
          <input
            type="date"
            className="control w-auto"
            value={day}
            min={today()}
            max={staff ? undefined : lastDay}
            onChange={(event) => event.target.value && set({ day: event.target.value })}
          />
        </label>
        <p className="pb-2.5 text-muted-foreground">{priceWords(facility, club.currency)}</p>
      </div>
      <div role="group" aria-label="Days" className="mb-5 flex flex-wrap gap-2">
        {days.map((d) => (
          <button
            key={d}
            type="button"
            aria-pressed={d === day}
            onClick={() => set({ day: d })}
            className="min-h-11 rounded-md border border-input bg-card px-3 py-1 text-left leading-tight hover:border-foreground aria-pressed:border-primary aria-pressed:bg-primary aria-pressed:text-white"
          >
            <span className="block text-sm">
              {d === today() ? "Today" : weekday.format(new Date(d))}
            </span>
            <span className="font-semibold">{dayOfMonth.format(new Date(d))}</span>
          </button>
        ))}
      </div>
      <Loaded query={sheet}>
        {({ slots, last_day }) => (
          <Panel>
            <DaySheet
              facility={facility}
              slots={slots}
              books={books && (staff || day <= last_day)}
              onPick={(slot) => show({ name: "book", slot })}
            />
            {!staff && day > last_day && (
              <p className="border-t border-border px-4 py-3">
                This can be booked until {formatDay(last_day)} at the moment.
              </p>
            )}
          </Panel>
        )}
      </Loaded>
      {open && (
        <BookDialog
          club={club}
          title={[
            facility.name,
            open.slot.resource_name !== facility.name && open.slot.resource_name,
          ]
            .filter(Boolean)
            .join(", ")}
          when={formatSpan(open.slot.starts_at, open.slot.ends_at)}
          rules={facility}
          full={open.slot.state === "full"}
          most={open.slot.capacity}
          target={{
            facility_id: facility.id,
            starts_at: open.slot.starts_at,
            resource_id: open.slot.resource_id,
          }}
          onClose={close}
          onDone={(id) => openNew(`/bookings/${id}`)}
        />
      )}
    </>
  );
}

function DaySheet({
  facility,
  slots,
  books,
  onPick,
}: {
  facility: ClubFacility;
  slots: ClubSlot[];
  books: boolean;
  onPick: (slot: ClubSlot) => void;
}) {
  const times = [...new Set(slots.filter((s) => s.state !== "past").map((s) => s.starts_at))];
  if (times.length === 0) {
    return (
      <Empty>
        {slots.length > 0 ? "Nothing is left on this day." : "It is closed on this day."}
      </Empty>
    );
  }
  return (
    <ol className="divide-y divide-border">
      {times.map((time) => (
        <li
          key={time}
          className="grid grid-cols-[6rem_1fr] items-center gap-x-4 px-4 py-2.5 sm:px-6"
        >
          <span className="text-xl font-semibold tabular-nums">{formatTime(time)}</span>
          <span className="flex flex-wrap gap-2">
            {slots
              .filter((slot) => slot.starts_at === time)
              .map((slot) => (
                <Slot
                  key={slot.resource_id}
                  facility={facility}
                  slot={slot}
                  books={books}
                  onPick={() => onPick(slot)}
                />
              ))}
          </span>
        </li>
      ))}
    </ol>
  );
}

function Slot({
  facility,
  slot,
  books,
  onPick,
}: {
  facility: ClubFacility;
  slot: ClubSlot;
  books: boolean;
  onPick: () => void;
}) {
  const free = slot.state === "free";
  const words = free
    ? facility.whole
      ? facility.kind === "restaurant"
        ? `for ${slot.capacity}`
        : "free"
      : `${count(slot.free, "place", "places")} free`
    : slot.state === "closed"
      ? (slot.note ?? "closed")
      : (slot.note ?? "full") + (slot.waiting ? `, ${slot.waiting} waiting` : "");
  const content = (
    <>
      <span className="font-medium">{slot.resource_name}</span>{" "}
      <span className="text-sm">{words}</span>
    </>
  );
  const look = `inline-flex min-h-11 flex-wrap items-center gap-x-2 rounded-md border px-3 py-1 text-left ${
    free ? "border-primary bg-card text-primary" : "border-border bg-muted text-muted-foreground"
  }`;
  // Behind the title of an event there is nothing to wait for: it has places of its own.
  if (!books || slot.state === "closed" || (!free && slot.note)) {
    return <span className={look}>{content}</span>;
  }
  return (
    <button
      type="button"
      onClick={onPick}
      className={`${look} ${free ? "hover:bg-primary hover:text-white" : "hover:border-foreground hover:text-foreground"}`}
    >
      {content}
      <span className="sr-only">
        {free ? " Book" : " Join the waiting list"} at {formatTime(slot.starts_at)}
      </span>
    </button>
  );
}
