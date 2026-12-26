"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { z } from "zod";

import { Done, FormDialog, Input, ReasonDialog, TextArea } from "@/components/forms";
import {
  Badge,
  Button,
  Dialog,
  Empty,
  Loaded,
  Notice,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import { api, call, type Club, type ClubEvent, type ClubEventDate } from "@/lib/api/client";
import { optionalText, text } from "@/lib/forms";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";

import { BookDialog } from "./book-dialog";
import { BookingList, formatSpan } from "./booking-list";
import { priceWords } from "./club";
import { useBookings } from "./data";
import { dateFields, dates } from "./events";
import { InClub, useMayIn } from "./frame";
import { count, eventKinds } from "./words";

type Open =
  | { name: "edit" | "dates" | "cancel" }
  | { name: "book" | "who" | "cancel-date"; date: ClubEventDate };

export function EventDetails({ id }: { id: string }) {
  const query = useQuery({
    queryKey: ["club-event", id],
    queryFn: async () =>
      (await call(api.GET("/club-events/{clubEventId}", { params: { path: { clubEventId: id } } })))
        .data,
  });
  return (
    <Loaded query={query}>
      {(event) => (
        <InClub id={event.club_id}>{(club) => <Details club={club} event={event} />}</InClub>
      )}
    </Loaded>
  );
}

function Details({ club, event }: { club: Club; event: ClubEvent }) {
  const { may } = useCurrent();
  const mayIn = useMayIn(club);
  const openNew = useOpenNew();
  const { open, done, show, close, finish } = useDialogs<Open>();
  const manages = mayIn("club.settings.manage") && event.status === "active";
  const books =
    mayIn("club.booking.create") ||
    (may("club.booking.create") && club.membership?.state === "current");
  const params = { path: { clubEventId: event.id } };
  const now = Date.now(); // eslint-disable-line react-hooks/purity -- Good enough for a list of dates.
  const coming = event.dates.filter((date) => Date.parse(date.ends_at) > now);
  const over = event.dates.filter((date) => Date.parse(date.ends_at) <= now).reverse();
  const list = (rows: ClubEventDate[]) => (
    <Panel>
      <ul className="divide-y divide-border">
        {rows.map((date) => {
          const open = date.status === "open";
          const begun = Date.parse(date.starts_at) <= now;
          const when = formatSpan(date.starts_at, date.ends_at);
          return (
            <li
              key={date.id}
              className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3 sm:px-6"
            >
              <div>
                <p className="font-medium tabular-nums">{when}</p>
                <p className="text-sm text-muted-foreground">
                  {!open
                    ? date.reason
                    : rows === over
                      ? `${count(date.capacity - date.free, "place was", "places were")} booked, ${date.arrived} came`
                      : date.free > 0
                        ? `${date.free} of ${count(date.capacity, "place", "places")} free`
                        : `Full${date.waiting > 0 ? `, ${date.waiting} waiting` : ""}`}
                </p>
              </div>
              <div className="flex flex-wrap items-center gap-x-4">
                {!open && <Badge>Cancelled</Badge>}
                {mayIn("club.booking.view") && open && (
                  <Button variant="quiet" onClick={() => show({ name: "who", date })}>
                    Who comes<span className="sr-only">: {when}</span>
                  </Button>
                )}
                {manages && open && !begun && (
                  <Button variant="quiet" onClick={() => show({ name: "cancel-date", date })}>
                    Cancel<span className="sr-only"> {when}</span>
                  </Button>
                )}
                {books && open && !begun && (
                  <Button
                    variant={date.free > 0 ? "primary" : "secondary"}
                    onClick={() => show({ name: "book", date })}
                  >
                    {date.free > 0 ? "Book" : "Join the waiting list"}
                    <span className="sr-only">: {when}</span>
                  </Button>
                )}
              </div>
            </li>
          );
        })}
      </ul>
    </Panel>
  );
  return (
    <>
      <PageHeader
        title={event.title}
        intro={[eventKinds[event.kind], event.led_by && `with ${event.led_by}`, event.place]
          .filter(Boolean)
          .join(", ")}
        action={
          manages && (
            <div className="flex flex-wrap gap-3">
              <Button onClick={() => show({ name: "cancel" })}>
                Cancel {event.kind === "class" ? "the class" : "the event"}
              </Button>
              <Button onClick={() => show({ name: "edit" })}>Edit</Button>
              <Button onClick={() => show({ name: "dates" })}>
                <Plus aria-hidden />
                Add dates
              </Button>
            </div>
          )
        }
      />
      <Done message={done} />
      {event.status === "cancelled" && (
        <div className="mb-6">
          <Notice tone="warning">This was cancelled.</Notice>
        </div>
      )}
      <div className="space-y-10">
        <div className="space-y-3">
          {event.description && <Prose>{event.description}</Prose>}
          <p className="font-medium">{priceWords(event, event.currency)}</p>
          {!books && event.status === "active" && !club.membership && (
            <p>
              Only members can book.{" "}
              <Link href={`/clubs/${club.id}`} className="link">
                Become a member
              </Link>
            </p>
          )}
        </div>
        <Section title="Dates">
          {coming.length > 0 ? (
            list(coming)
          ) : (
            <Panel>
              <Empty>There is no date to come.</Empty>
            </Panel>
          )}
        </Section>
        {over.length > 0 && <Section title="Earlier dates">{list(over)}</Section>}
      </div>
      {open?.name === "book" && (
        <BookDialog
          club={club}
          title={event.title}
          when={formatSpan(open.date.starts_at, open.date.ends_at)}
          rules={{ ...event, whole: false }}
          full={open.date.free <= 0}
          most={open.date.capacity}
          target={{ session_id: open.date.id }}
          onClose={close}
          onDone={(bookingId) => openNew(`/bookings/${bookingId}`)}
        />
      )}
      {open?.name === "who" && <Who club={club} date={open.date} onClose={close} />}
      {open?.name === "edit" && (
        <FormDialog
          title={`Edit ${event.title}`}
          schema={editForm}
          defaults={{
            title: event.title,
            description: event.description ?? "",
            led_by: event.led_by ?? "",
            place: event.place ?? "",
          }}
          save="Save changes"
          onClose={close}
          onSave={async (values) => {
            await call(
              api.PATCH("/club-events/{clubEventId}", {
                params,
                body: {
                  ...values,
                  place: event.resource_id ? null : values.place,
                  version: event.version,
                },
              }),
            );
            await finish("The changes were saved.");
          }}
        >
          {(form) => (
            <>
              <Input form={form} name="title" label="Name" />
              <TextArea form={form} name="description" label="About it (optional)" />
              <Input form={form} name="led_by" label="Led by (optional)" />
              {!event.resource_id && (
                <Input form={form} name="place" label="Name of the place (optional)" />
              )}
              <p className="text-sm text-muted-foreground">
                Price and places stay as they were when people booked. For others, plan a new one.
              </p>
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "dates" && (
        <FormDialog
          title="Add dates"
          schema={z.object(dateFields)}
          defaults={{ starts_at: "", ends_at: "", weeks: "1" }}
          save="Add dates"
          onClose={close}
          onSave={async (values) => {
            await call(
              api.POST("/club-events/{clubEventId}/sessions", { params, body: dates(values) }),
            );
            await finish("The dates were added.");
          }}
        >
          {(form) => (
            <>
              <Input form={form} name="starts_at" type="datetime-local" label="Starts" />
              <Input form={form} name="ends_at" type="datetime-local" label="Ends" />
              <Input form={form} name="weeks" inputMode="numeric" label="How many weeks in a row" />
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "cancel" && (
        <ReasonDialog
          title={`Cancel ${event.title}?`}
          confirm="Cancel all dates"
          onClose={close}
          onSave={async (reason) => {
            await call(api.POST("/club-events/{clubEventId}/cancel", { params, body: { reason } }));
            await finish("Everything still to come was cancelled, and everyone was told.");
          }}
        >
          <p>
            Every date still to come is cancelled. Everyone who booked is told and gets the full
            price back.
          </p>
        </ReasonDialog>
      )}
      {open?.name === "cancel-date" && (
        <ReasonDialog
          title={`Cancel ${formatSpan(open.date.starts_at, open.date.ends_at)}?`}
          confirm="Cancel this date"
          onClose={close}
          onSave={async (reason) => {
            await call(
              api.POST("/club-sessions/{clubSessionId}/cancel", {
                params: { path: { clubSessionId: open.date.id } },
                body: { reason },
              }),
            );
            await finish("The date was cancelled, and everyone was told.");
          }}
        >
          <p>Everyone who booked is told and gets the full price back.</p>
        </ReasonDialog>
      )}
    </>
  );
}

const editForm = z.object({
  title: text(120),
  description: optionalText(2000),
  led_by: optionalText(120),
  place: optionalText(120),
});

function Who({ club, date, onClose }: { club: Club; date: ClubEventDate; onClose: () => void }) {
  const bookings = useBookings(club.id, { session_id: date.id });
  return (
    <Dialog title={formatSpan(date.starts_at, date.ends_at)} onClose={onClose}>
      <Loaded query={bookings}>
        {(rows) => <BookingList rows={rows} names days={false} empty="Nobody has booked yet." />}
      </Loaded>
      <div className="mt-6 flex justify-end">
        <Button onClick={onClose}>Close</Button>
      </div>
    </Dialog>
  );
}
