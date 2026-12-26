"use client";

import { Plus } from "lucide-react";
import { useState } from "react";
import Link from "next/link";
import { z } from "zod";

import { FormDialog, Input, Select, TextArea } from "@/components/forms";
import { Badge, Button, Empty, Loaded, PageHeader, Panel } from "@/components/ui";
import { choices, codesOf } from "@/features/property/words";
import { api, call, type Club } from "@/lib/api/client";
import { optionalMoney, optionalText, text, wholeNumber } from "@/lib/forms";
import { formatDateTime } from "@/lib/format";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";

import { priceWords } from "./club";
import { useClubEvents, useFacilities } from "./data";
import { InClub, useMayIn } from "./frame";
import { count, eventKinds } from "./words";

export function Events({ id }: { id: string }) {
  return <InClub id={id}>{(club) => <EventList club={club} />}</InClub>;
}

function EventList({ club }: { club: Club }) {
  const mayIn = useMayIn(club);
  const openNew = useOpenNew();
  const [past, setPast] = useState(false);
  const events = useClubEvents(club.id, past);
  const { open, show, close } = useDialogs<{ name: "add" }>();
  return (
    <>
      <PageHeader
        title="Events and classes"
        action={
          mayIn("club.settings.manage") && (
            <Button variant="primary" onClick={() => show({ name: "add" })}>
              <Plus aria-hidden />
              Plan an event or class
            </Button>
          )
        }
      />
      <Loaded query={events}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{past ? "There was none yet." : "Nothing is planned at the moment."}</Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((event) => (
                  <li
                    key={event.id}
                    className="flex flex-wrap items-start justify-between gap-x-8 gap-y-1 px-4 py-4 sm:px-6"
                  >
                    <div className="max-w-prose">
                      <h2 className="text-lg">
                        <Link href={`/club-events/${event.id}`} className="link">
                          {event.title}
                        </Link>
                      </h2>
                      <p>
                        {[
                          eventKinds[event.kind],
                          event.led_by && `with ${event.led_by}`,
                          event.place,
                        ]
                          .filter(Boolean)
                          .join(", ")}
                      </p>
                      <p className="text-sm text-muted-foreground">
                        {priceWords(event, club.currency)}
                      </p>
                    </div>
                    {event.status === "cancelled" ? (
                      <Badge>Cancelled</Badge>
                    ) : (
                      event.next_at && (
                        <p className="sm:text-right">
                          {formatDateTime(event.next_at)}
                          <span className="block text-sm text-muted-foreground">
                            {event.next_free
                              ? `${count(event.next_free, "place", "places")} free`
                              : "Full"}
                          </span>
                        </p>
                      )
                    )}
                  </li>
                ))}
              </ul>
            )}
          </Panel>
        )}
      </Loaded>
      <p className="mt-4">
        <Button variant="quiet" onClick={() => setPast(!past)}>
          {past ? "Show what is to come" : "Show what is over"}
        </Button>
      </p>
      {open && (
        <NewEvent
          club={club}
          onClose={close}
          onDone={(eventId) => openNew(`/club-events/${eventId}`)}
        />
      )}
    </>
  );
}

const moment = z.string().min(1, "Choose a day and time.");
const inUtc = (local: string) => new Date(local).toISOString();
export const dateFields = { starts_at: moment, ends_at: moment, weeks: wholeNumber(52) };
export const dates = (v: { starts_at: string; ends_at: string; weeks: number }) => ({
  starts_at: inUtc(v.starts_at),
  ends_at: inUtc(v.ends_at),
  weeks: v.weeks,
});

const eventForm = (currency: string) =>
  z.object({
    kind: z.enum(codesOf(eventKinds)),
    title: text(120),
    description: optionalText(2000),
    led_by: optionalText(120),
    resource_id: z.string(),
    place: optionalText(120),
    capacity: wholeNumber(5000),
    price_minor: optionalMoney(currency),
    guest_fee_minor: optionalMoney(currency),
    max_guests: wholeNumber(100),
    ...dateFields,
  });

function NewEvent({
  club,
  onClose,
  onDone,
}: {
  club: Club;
  onClose: () => void;
  onDone: (id: string) => void;
}) {
  const facilities = useFacilities(club.id);
  if (!facilities.data) return null;
  const places = facilities.data
    .filter((facility) => facility.status === "active")
    .flatMap((facility) =>
      facility.resources
        .filter((resource) => resource.status === "active")
        .map((resource): [string, string] => [
          resource.id!,
          `${facility.name === resource.name ? "" : `${facility.name}, `}${resource.name} (${resource.capacity})`,
        ]),
    );
  return (
    <FormDialog
      title="Plan an event or class"
      schema={eventForm(club.currency)}
      defaults={{
        kind: "event",
        title: "",
        description: "",
        led_by: "",
        resource_id: "",
        place: "",
        capacity: "20",
        price_minor: "",
        guest_fee_minor: "",
        max_guests: "0",
        starts_at: "",
        ends_at: "",
        weeks: "1",
      }}
      save="Publish"
      onClose={onClose}
      onSave={async (values, key) => {
        const { data } = await call(
          api.POST("/clubs/{clubId}/events", {
            params: { path: { clubId: club.id }, header: { "Idempotency-Key": key } },
            body: {
              ...values,
              ...dates(values),
              resource_id: values.resource_id || null,
              place: values.resource_id ? null : values.place,
              price_minor: values.price_minor ?? 0,
              guest_fee_minor: values.guest_fee_minor ?? 0,
            },
          }),
        );
        onDone(data.id);
      }}
    >
      {(form) => (
        <>
          <div className="grid items-end gap-4 sm:grid-cols-[10rem_1fr]">
            <Select form={form} name="kind" label="Kind" options={choices(eventKinds)} />
            <Input form={form} name="title" label="Name" />
          </div>
          <TextArea form={form} name="description" label="About it (optional)" rows={3} />
          <Input form={form} name="led_by" label="Led by (optional)" />
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Input form={form} name="starts_at" type="datetime-local" label="Starts" />
            <Input form={form} name="ends_at" type="datetime-local" label="Ends" />
          </div>
          <Input
            form={form}
            name="weeks"
            inputMode="numeric"
            label="How many weeks in a row"
            hint="1 for a single time. Members book each date on its own."
          />
          <Select
            form={form}
            name="resource_id"
            label="Where"
            hint="A place of the club is taken for this time, so nobody else can book it."
            empty="Somewhere else"
            options={places}
          />
          {!form.watch("resource_id") && (
            <Input form={form} name="place" label="Name of the place (optional)" />
          )}
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Input form={form} name="capacity" inputMode="numeric" label="Places" />
            <Input
              form={form}
              name="price_minor"
              inputMode="decimal"
              label={`Price for a member in ${club.currency}`}
              hint="Empty if it is free."
            />
            <Input
              form={form}
              name="max_guests"
              inputMode="numeric"
              label="Guests a member can bring"
            />
            <Input
              form={form}
              name="guest_fee_minor"
              inputMode="decimal"
              label={`Price for a guest in ${club.currency}`}
            />
          </div>
        </>
      )}
    </FormDialog>
  );
}
