"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Select } from "@/components/forms";
import { Badge, Button, Panel, Section } from "@/components/ui";
import { formatSpan } from "@/features/clubs/booking-list";
import { unitChoices, useMyRecord } from "@/features/residents/use-my-record";
import {
  api,
  ApiError,
  call,
  type Place,
  type PlaceSlot,
  type PlaceWaiting,
  type UnitListItem,
} from "@/lib/api/client";
import { chosen } from "@/lib/forms";
import { formatDateTime, localDateTime } from "@/lib/format";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { AnyHome } from "./any-home";
import { length } from "./words";

const other = "other";

/** The day of a time, as the address of a place wants it. */
const localDay = (time: string) => localDateTime(time).slice(0, 10);

/** Who waits for a time that is taken. Nothing shows while nobody does. */
export function WaitingList({ placeId }: { placeId?: string }) {
  const { may, can, societyId } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{ name: "stop"; entry: PlaceWaiting }>();
  const { data } = useQuery({
    queryKey: ["place-waiting", societyId],
    enabled: can("amenity.booking.view"),
    staleTime: 0, // Others give up their time meanwhile.
    refetchInterval: 60_000,
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/place-waiting", { params: { path: { societyId } } }),
        )
      ).data,
  });
  const entries = (data ?? []).filter((entry) => !placeId || entry.place_id === placeId);
  return (
    <>
      <Done message={done} />
      {entries.length > 0 && (
        <Section title={t("Waiting for a time")}>
          <Panel>
            <ul className="divide-y divide-border">
              {entries.map((entry) => {
                const when = formatSpan(entry.starts_at, entry.ends_at);
                const day = `/places/${entry.place_id}?day=${localDay(entry.starts_at)}`;
                return (
                  <li
                    key={entry.id}
                    className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3 sm:px-6"
                  >
                    <div>
                      <p className="font-medium">
                        {!placeId && `${entry.place_name}, `}
                        {when}
                      </p>
                      <p className="text-sm text-muted-foreground">
                        {entry.unit_code}
                        {entry.status === "waiting" &&
                          `, ${
                            entry.ahead === 0
                              ? t("first in line")
                              : t("number {n} in line", { n: entry.ahead + 1 })
                          }`}
                      </p>
                      {entry.offered_until && (
                        <p className="mt-1">
                          <Badge attention>
                            {t("Free now. Kept until {time}", {
                              time: formatDateTime(entry.offered_until),
                            })}
                          </Badge>
                        </p>
                      )}
                    </div>
                    <div className="flex flex-wrap gap-x-4">
                      {entry.status === "offered" && !placeId && (
                        <Link href={day} className="link self-center">
                          {t("Book it")}
                        </Link>
                      )}
                      {may("amenity.booking.create") && (
                        <Button variant="quiet" onClick={() => show({ name: "stop", entry })}>
                          {t("Stop waiting")}
                          <span className="sr-only">
                            {" "}
                            {entry.place_name}, {when}
                          </span>
                        </Button>
                      )}
                    </div>
                  </li>
                );
              })}
            </ul>
          </Panel>
        </Section>
      )}
      {open && (
        <ActionDialog
          title={t("Stop waiting for {place}?", { place: open.entry.place_name })}
          confirm={t("Stop waiting")}
          onClose={close}
          onSave={async () => {
            await call(
              api.DELETE("/place-waiting/{placeWaitingId}", {
                params: { path: { placeWaitingId: open.entry.id } },
              }),
            );
            await finish(t("You no longer wait for it."));
          }}
        >
          <p>{t("The time then goes to the next in line.")}</p>
        </ActionDialog>
      )}
    </>
  );
}

const waitForm = z.object({
  unit_id: chosen(say("Choose a home.")),
  slots: z.string().transform(Number),
});

/** Puts a home in the line for a time that somebody else has. */
export function WaitDialog({
  place,
  slot,
  slots,
  forOthers,
  onClose,
  onDone,
}: {
  place: Place;
  slot: PlaceSlot;
  slots: PlaceSlot[];
  forOthers: boolean;
  onClose: () => void;
  onDone: (message: string) => unknown;
}) {
  const { can } = useCurrent();
  const mine = useMyRecord();
  const [unit, setUnit] = useState<UnitListItem | null>(null);
  if (can("resident.self.view") && !mine.data) return null;
  const homes = unitChoices(mine.data?.units ?? []);
  const from = slots.filter((s) => Date.parse(s.starts_at) >= Date.parse(slot.starts_at));
  let most = 1;
  while (
    most < place.max_slots &&
    from[most] &&
    from[most]!.state !== "closed" &&
    Date.parse(from[most]!.starts_at) === Date.parse(from[most - 1]!.ends_at)
  )
    most++;
  return (
    <FormDialog
      title={t("Wait for {place}", { place: place.name })}
      schema={waitForm}
      defaults={{
        unit_id: homes.length === 0 ? other : homes.length === 1 ? homes[0]![0] : "",
        slots: "1",
      }}
      save={t("Wait for it")}
      onClose={onClose}
      onSave={async (values) => {
        const unitId = values.unit_id === other ? unit?.id : values.unit_id;
        if (!unitId) {
          throw new ApiError(422, "VALIDATION", "", [
            { field: "unit_id", message: t("Choose a home.") },
          ]);
        }
        await call(
          api.POST("/places/{placeId}/waiting", {
            params: { path: { placeId: place.id } },
            body: { unit_id: unitId, starts_at: slot.starts_at, slots: values.slots },
          }),
        );
        await onDone(t("You are in the line. You get a message when the time becomes free."));
      }}
    >
      {(form) => (
        <>
          <p className="text-lg font-medium">
            {formatSpan(slot.starts_at, from[Number(form.watch("slots")) - 1]!.ends_at)}
          </p>
          <p>
            {t(
              "If this becomes free, the first in line gets a message. It is then kept for 12 hours, or until it starts. Nothing is booked before you do it yourself.",
            )}
          </p>
          {(homes.length > 1 || (homes.length > 0 && forOthers)) && (
            <Select
              form={form}
              name="unit_id"
              label={t("For which home")}
              empty={t("Choose one")}
              options={[
                ...homes,
                ...(forOthers ? ([[other, t("Another home")]] as [string, string][]) : []),
              ]}
            />
          )}
          {forOthers && form.watch("unit_id") === other && (
            <AnyHome
              error={homes.length === 0 ? form.formState.errors.unit_id?.message : undefined}
              value={unit}
              onChange={setUnit}
            />
          )}
          {most > 1 && (
            <Select
              form={form}
              name="slots"
              label={t("How long")}
              options={Array.from({ length: most }, (_, i) => [
                String(i + 1),
                length(place.slot_minutes * (i + 1)),
              ])}
            />
          )}
        </>
      )}
    </FormDialog>
  );
}
