"use client";

import { z } from "zod";

import { FormDialog, Input, Select, TextArea } from "@/components/forms";
import { Button, Field } from "@/components/ui";
import { choices } from "@/features/property/words";
import { api, call, type ClubFacility, type ClubResource } from "@/lib/api/client";
import { optionalMoney, optionalText, text, wholeNumber } from "@/lib/forms";
import { typedMoney } from "@/lib/format";
import { t } from "@/lib/language";

import { dayHours, facilityKinds, readHours, weekdays } from "./words";

type Row = { id: string | null; name: string; capacity: string; status: ClubResource["status"] };
const between = (from: number, to: number) =>
  wholeNumber(to).refine((n) => n >= from, t("Enter a number from {from} to {to}.", { from, to }));
// The week starts on Monday here, as at the door of most clubs.
const week = [1, 2, 3, 4, 5, 6, 0];

const facilityForm = (currency: string) =>
  z.object({
    kind: z.enum(Object.keys(facilityKinds) as [ClubFacility["kind"]]),
    name: text(80),
    description: optionalText(1000),
    slot_minutes: between(5, 1440),
    whole: z.enum(["whole", "person"]),
    price_minor: optionalMoney(currency),
    guest_fee_minor: optionalMoney(currency),
    max_guests: wholeNumber(100),
    book_ahead_days: wholeNumber(365),
    max_open: z.union([z.literal("").transform(() => null), between(1, 100)]),
    status: z.enum(["active", "closed"]),
    hours: z.array(z.string()),
    resources: z
      .custom<Row[]>()
      .refine((rows) => rows.every((row) => row.name.trim() && /^[1-9]\d*$/.test(row.capacity)), {
        message: t("Enter a name and a number of people on each line."),
      }),
  });

/** Adds a facility, or changes one. */
export function FacilityForm({
  clubId,
  currency,
  facility,
  onClose,
  onDone,
}: {
  clubId: string;
  currency: string;
  facility?: ClubFacility;
  onClose: () => void;
  onDone: (id: string) => unknown;
}) {
  return (
    <FormDialog
      title={facility ? t("Edit {name}", { name: facility.name }) : t("Add a facility")}
      schema={facilityForm(currency).superRefine((values, ctx) => {
        values.hours.forEach((typed, weekday) => {
          if (!readHours(typed)) {
            ctx.addIssue({
              code: "custom",
              path: ["hours", weekday],
              message: t("Enter times such as 6-22, or 6-10, 16-21:30."),
            });
          }
        });
      })}
      defaults={{
        kind: facility?.kind ?? "sport",
        name: facility?.name ?? "",
        description: facility?.description ?? "",
        slot_minutes: String(facility?.slot_minutes ?? 60),
        whole: facility && !facility.whole ? "person" : "whole",
        price_minor: facility ? typedMoney(facility.price_minor, currency) : "",
        guest_fee_minor: facility ? typedMoney(facility.guest_fee_minor, currency) : "",
        max_guests: String(facility?.max_guests ?? 2),
        book_ahead_days: String(facility?.book_ahead_days ?? 14),
        max_open: String(facility?.max_open ?? ""),
        status: facility?.status ?? "active",
        hours: weekdays().map((_, day) => (facility ? dayHours(facility.hours, day) : "6-22")),
        resources: facility?.resources.map(({ id, name, capacity, status }): Row => ({
          id: id ?? null,
          name,
          capacity: String(capacity),
          status,
        })) ?? [{ id: null, name: "", capacity: "4", status: "active" }],
      }}
      save={facility ? t("Save changes") : t("Add facility")}
      onClose={onClose}
      onSave={async ({ kind, status, ...values }) => {
        const body = {
          ...values,
          whole: values.whole === "whole",
          price_minor: values.price_minor ?? 0,
          guest_fee_minor: values.guest_fee_minor ?? 0,
          hours: values.hours.flatMap((typed, weekday) =>
            readHours(typed)!.map((stretch) => ({ weekday, ...stretch })),
          ),
          resources: values.resources.map((row) => ({
            ...row,
            name: row.name.trim(),
            capacity: Number(row.capacity),
          })),
        };
        if (facility) {
          await call(
            api.PUT("/facilities/{facilityId}", {
              params: { path: { facilityId: facility.id } },
              body: { ...body, status, version: facility.version },
            }),
          );
          return onDone(facility.id);
        }
        const { data } = await call(
          api.POST("/clubs/{clubId}/facilities", {
            params: { path: { clubId } },
            body: { ...body, kind },
          }),
        );
        return onDone(data.id);
      }}
    >
      {(form) => {
        const table = form.watch("kind") === "restaurant";
        const thing = table ? t("table") : t("court, lane or room");
        const rows = form.watch("resources");
        const wrong = form.formState.errors.resources?.message as string | undefined;
        const setRows = (next: Row[]) =>
          form.setValue("resources", next, { shouldValidate: form.formState.isSubmitted });
        const change = (at: number, next: Partial<Row>) =>
          setRows(rows.map((row, i) => (i === at ? { ...row, ...next } : row)));
        return (
          <>
            <div className="grid items-end gap-4 sm:grid-cols-[1fr_12rem]">
              <Input form={form} name="name" label={t("Name")} />
              {!facility && (
                <Select
                  form={form}
                  name="kind"
                  label={t("Kind")}
                  options={choices(facilityKinds)}
                />
              )}
            </div>
            <TextArea form={form} name="description" label={t("About it (optional)")} rows={2} />
            <fieldset className="space-y-2">
              <legend className="font-medium">{t("What can be booked")}</legend>
              <p className="text-sm text-muted-foreground">
                {t(
                  "Each {thing}, and for how many people it is. A pool or gym is one line with its number of places.",
                  { thing },
                )}
              </p>
              {rows.map((row, i) => (
                <div key={i} className="flex flex-wrap items-center gap-2">
                  <input
                    aria-label={t("Name {i}", { i: i + 1 })}
                    aria-invalid={!!wrong && !row.name.trim()}
                    placeholder={table ? t("Table 1") : t("Court 1")}
                    className="control min-w-32 flex-1"
                    value={row.name}
                    onChange={(event) => change(i, { name: event.target.value })}
                  />
                  <input
                    aria-label={t("People {i}", { i: i + 1 })}
                    aria-invalid={!!wrong && !(Number(row.capacity) >= 1)}
                    inputMode="numeric"
                    className="control w-20"
                    value={row.capacity}
                    onChange={(event) => change(i, { capacity: event.target.value })}
                  />
                  {row.id ? (
                    <label className="flex min-h-11 items-center gap-2">
                      <input
                        type="checkbox"
                        className="size-5"
                        checked={row.status === "active"}
                        onChange={(event) =>
                          change(i, { status: event.target.checked ? "active" : "closed" })
                        }
                      />
                      {t("In use")}
                    </label>
                  ) : (
                    rows.length > 1 && (
                      <Button
                        variant="quiet"
                        onClick={() => setRows(rows.filter((_, at) => at !== i))}
                      >
                        {t("Remove")}
                        <span className="sr-only"> {t("line {i}", { i: i + 1 })}</span>
                      </Button>
                    )
                  )}
                </div>
              ))}
              {wrong && <p className="text-sm font-medium text-destructive">{wrong}</p>}
              <Button
                variant="quiet"
                onClick={() =>
                  setRows([
                    ...rows,
                    {
                      id: null,
                      name: "",
                      capacity: rows.at(-1)?.capacity ?? "4",
                      status: "active",
                    },
                  ])
                }
              >
                {t("Add another")}
              </Button>
            </fieldset>
            <fieldset className="space-y-2">
              <legend className="font-medium">{t("Opening hours")}</legend>
              <p className="text-sm text-muted-foreground">
                {t("Such as 6-22, or 6-10, 16-21:30. Leave a day empty if it is closed.")}
              </p>
              <div className="grid gap-x-4 gap-y-2 sm:grid-cols-2">
                {week.map((weekday) => (
                  <Field
                    key={weekday}
                    label={weekdays()[weekday]!}
                    error={form.getFieldState(`hours.${weekday}`, form.formState).error?.message}
                  >
                    {(props) => (
                      <input autoComplete="off" {...props} {...form.register(`hours.${weekday}`)} />
                    )}
                  </Field>
                ))}
              </div>
            </fieldset>
            <div className="grid items-end gap-4 sm:grid-cols-2">
              <Input
                form={form}
                name="slot_minutes"
                inputMode="numeric"
                label={t("Minutes of one booking")}
              />
              <Select
                form={form}
                name="whole"
                label={t("One booking takes")}
                options={[
                  ["whole", t("The whole {thing}", { thing })],
                  ["person", t("One place for each person")],
                ]}
              />
              <Input
                form={form}
                name="price_minor"
                inputMode="decimal"
                label={
                  form.watch("whole") === "whole"
                    ? t("Price in {currency}", { currency })
                    : t("Price for a member in {currency}", { currency })
                }
                hint={t("Empty if it is free.")}
              />
              <Input
                form={form}
                name="guest_fee_minor"
                inputMode="decimal"
                label={t("Price for each guest in {currency}", { currency })}
              />
              <Input
                form={form}
                name="max_guests"
                inputMode="numeric"
                label={t("Guests a member can bring")}
              />
              <Input
                form={form}
                name="book_ahead_days"
                inputMode="numeric"
                label={t("Days ahead it can be booked")}
              />
              <Input
                form={form}
                name="max_open"
                inputMode="numeric"
                label={t("Bookings a membership can have at once")}
                hint={t("Empty if there is no limit.")}
              />
              {facility && (
                <Select
                  form={form}
                  name="status"
                  label={t("Is it in use?")}
                  options={[
                    ["active", t("Yes")],
                    ["closed", t("No, it is closed for good")],
                  ]}
                />
              )}
            </div>
            {facility && (
              <p className="text-sm text-muted-foreground">
                {t("New hours and prices count for new bookings. What is booked stays as it is.")}
              </p>
            )}
          </>
        );
      }}
    </FormDialog>
  );
}
