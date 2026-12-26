"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { z } from "zod";

import { FormDialog, Input, Select, Tick } from "@/components/forms";
import { SearchField } from "@/components/search-field";
import { Field, Notice } from "@/components/ui";
import { formatSpan } from "@/features/clubs/booking-list";
import { unitChoices, useMyRecord } from "@/features/residents/use-my-record";
import {
  api,
  ApiError,
  call,
  type Place,
  type PlaceSlot,
  type UnitListItem,
} from "@/lib/api/client";
import { chosen, optionalText, useIdempotencyKey } from "@/lib/forms";
import { formatMoney, today } from "@/lib/format";
import { count, say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

import { cancelRules, inARow, length } from "./words";

const other = "other";

/** For which home it is, how long, and what it costs. */
export function BookDialog({
  place,
  currency,
  slot,
  slots,
  forOthers,
  onClose,
  onDone,
}: {
  place: Place;
  currency: string;
  slot: PlaceSlot;
  slots: PlaceSlot[];
  /** Staff who book for any home. */
  forOthers: boolean;
  onClose: () => void;
  onDone: (id: string) => void;
}) {
  const { can, societyId } = useCurrent();
  const client = useQueryClient();
  const mine = useMyRecord();
  // Extras and a chosen unit are no fields of the form, so the key covers the whole request.
  const keyOf = useIdempotencyKey();
  const [unit, setUnit] = useState<UnitListItem | null>(null);
  const [extras, setExtras] = useState<Record<string, string>>({});
  // Set once some weeks of a series are not free, for exactly what was asked then.
  const [taken, setTaken] = useState<{ message: string; of: string }>();
  if (can("resident.self.view") && !mine.data) return null;
  const homes = unitChoices(mine.data?.units ?? []);
  const totals = inARow(slots, slot, place.max_slots);
  const form = z.object({
    unit_id: chosen(say("Choose a home.")),
    slots: z.string().transform(Number),
    people: z
      .string()
      .trim()
      .regex(/^[1-9]\d{0,3}$/, t("Enter how many people come."))
      .transform(Number)
      .refine((n) => n <= place.max_people, {
        message: t("There is room for {value}.", {
          value: count(place.max_people, "person", "people"),
        }),
      }),
    purpose: optionalText(300),
    weeks: z.string().transform(Number),
    agreed: z.boolean().refine((value) => value || !place.rules, {
      message: t("Read the rules and agree to them first."),
    }),
  });
  // Weekly bookings reach three months ahead, whatever the place allows for a single one.
  const ahead = (Date.parse(slot.day) - Date.parse(today())) / 86_400_000;
  const reach = Math.max(place.book_ahead_days, 92) - ahead;
  const weeks = Math.max(1, Math.min(14, 1 + Math.floor(reach / 7)));
  const wanted = place.extras.map((extra) => ({
    ...extra,
    quantity: Number(extras[extra.name] || 0),
  }));
  const wrong = wanted.find(
    ({ quantity, max_quantity }) =>
      !Number.isInteger(quantity) || quantity < 0 || quantity > max_quantity,
  );
  const added = wrong ? 0 : wanted.reduce((sum, x) => sum + x.quantity * x.price_minor, 0);
  const end = (n: number) =>
    slots.filter((s) => Date.parse(s.starts_at) >= Date.parse(slot.starts_at))[n - 1]!.ends_at;
  return (
    <FormDialog
      title={t("Book {place}", { place: place.name })}
      schema={form}
      defaults={{
        unit_id: homes.length === 0 ? other : homes.length === 1 ? homes[0]![0] : "",
        slots: "1",
        people: "",
        purpose: "",
        weeks: "1",
        agreed: false,
      }}
      save={
        taken
          ? t("Book the days that are free")
          : place.needs_approval
            ? t("Send request")
            : t("Book")
      }
      onClose={onClose}
      onSave={async (values) => {
        const unitId = values.unit_id === other ? unit?.id : values.unit_id;
        if (!unitId) {
          throw new ApiError(422, "VALIDATION", "", [
            { field: "unit_id", message: t("Choose a home.") },
          ]);
        }
        if (wrong) {
          throw new ApiError(
            0,
            "EXTRAS",
            t("At most {a} can be booked of this: {b}", { a: wrong.max_quantity, b: wrong.name }),
          );
        }
        const body = {
          unit_id: unitId,
          starts_at: slot.starts_at,
          slots: values.slots,
          people: values.people,
          purpose: values.purpose,
          weeks: values.weeks,
          extras: wanted
            .filter((x) => x.quantity > 0)
            .map(({ name, quantity }) => ({ name, quantity })),
          price_minor: totals[values.slots - 1]! + added,
        };
        const of = JSON.stringify(body);
        const skip = taken?.of === of;
        try {
          const { data } = await call(
            api.POST("/places/{placeId}/bookings", {
              params: {
                path: { placeId: place.id },
                header: { "Idempotency-Key": keyOf({ ...body, skip }) },
              },
              body: { ...body, skip_taken: skip },
            }),
          );
          onDone(data.id);
        } catch (error) {
          if (!(error instanceof ApiError)) throw error;
          if (error.code !== "SOME_TAKEN") {
            // Someone else was faster, or the office changed the price.
            if (error.status === 409) {
              void client.invalidateQueries({ queryKey: ["place-times"] });
              void client.invalidateQueries({ queryKey: ["places"] });
            }
            setTaken(undefined);
            throw error;
          }
          setTaken({ message: error.message, of });
        }
      }}
    >
      {(fields) => {
        const n = Number(fields.watch("slots"));
        const times = Number(fields.watch("weeks"));
        const price = (totals[n - 1] ?? 0) + added;
        return (
          <>
            <p className="text-lg font-medium">{formatSpan(slot.starts_at, end(n))}</p>
            {(homes.length > 1 || (homes.length > 0 && forOthers)) && (
              <Select
                form={fields}
                name="unit_id"
                label={t("For which home")}
                empty={t("Choose one")}
                options={[
                  ...homes,
                  ...(forOthers ? ([[other, t("Another home")]] as [string, string][]) : []),
                ]}
              />
            )}
            {forOthers && fields.watch("unit_id") === other && (
              <SearchField
                label={t("Home")}
                placeholder={t("Unit number or owner")}
                list={t("Units found")}
                another={t("Choose another unit")}
                error={homes.length === 0 ? fields.formState.errors.unit_id?.message : undefined}
                queryKey={["unit-search", societyId]}
                search={async (search) =>
                  (
                    await call(
                      api.GET("/societies/{societyId}/units", {
                        params: { path: { societyId }, query: { search } },
                      }),
                    )
                  ).data
                }
                describe={(found) => [found.code, found.building_name]}
                value={unit}
                onChange={setUnit}
              />
            )}
            <div className="grid items-end gap-4 sm:grid-cols-2">
              {totals.length > 1 && (
                <Select
                  form={fields}
                  name="slots"
                  label={t("How long")}
                  options={totals.map((_, i) => [
                    String(i + 1),
                    length(place.slot_minutes * (i + 1)),
                  ])}
                />
              )}
              <Input form={fields} name="people" inputMode="numeric" label={t("How many people")} />
            </div>
            <Input
              form={fields}
              name="purpose"
              label={t("What for (optional)")}
              hint={t("Only the office sees it.")}
            />
            {place.extras.length > 0 && (
              <fieldset className="space-y-2">
                <legend className="font-medium">{t("Extras")}</legend>
                {place.extras.map((extra) => (
                  <Field
                    key={extra.name}
                    label={extra.name}
                    hint={t("{price} each, at most {most}", {
                      price: extra.price_minor
                        ? formatMoney(extra.price_minor, currency)
                        : t("Free"),
                      most: extra.max_quantity,
                    })}
                    error={
                      wrong?.name === extra.name
                        ? t("Enter a number from 0 to {max}.", { max: extra.max_quantity })
                        : undefined
                    }
                  >
                    {(props) => (
                      <input
                        {...props}
                        inputMode="numeric"
                        placeholder="0"
                        value={extras[extra.name] ?? ""}
                        onChange={(event) =>
                          setExtras({ ...extras, [extra.name]: event.target.value.trim() })
                        }
                      />
                    )}
                  </Field>
                ))}
              </fieldset>
            )}
            {place.can_repeat && (
              <Select
                form={fields}
                name="weeks"
                label={t("How often")}
                options={Array.from({ length: weeks }, (_, i) => [
                  String(i + 1),
                  i === 0 ? t("Once") : t("Every week, {n} times", { n: i + 1 }),
                ])}
              />
            )}
            {place.rules && (
              <div className="space-y-2">
                <div
                  tabIndex={0}
                  role="region"
                  aria-label={t("Rules")}
                  className="max-h-40 overflow-y-auto rounded-md border border-border px-4 py-3 text-sm whitespace-pre-line"
                >
                  {place.rules}
                </div>
                <Tick form={fields} name="agreed" label={t("I agree to these rules")} />
              </div>
            )}
            <div className="rounded-md bg-muted px-4 py-3">
              <p className="text-lg font-semibold" aria-live="polite">
                {price === 0
                  ? t("Free")
                  : times > 1
                    ? t("{price} each time", { price: formatMoney(price, currency) })
                    : formatMoney(price, currency)}
              </p>
              <p className="text-sm">
                {price > 0 && t("It goes on the next bill of the home.")}{" "}
                {cancelRules(place, price)}{" "}
                {place.deposit_minor > 0 &&
                  t("The office also asks for a deposit of {amount}, which you get back.", {
                    amount: formatMoney(place.deposit_minor, currency),
                  })}
              </p>
              {place.needs_approval && (
                <p className="text-sm">{t("The office has to confirm it first.")}</p>
              )}
            </div>
            {taken && <Notice tone="warning">{taken.message}</Notice>}
          </>
        );
      }}
    </FormDialog>
  );
}
