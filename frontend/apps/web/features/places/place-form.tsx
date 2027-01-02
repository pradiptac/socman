"use client";

import { useState } from "react";
import { z } from "zod";

import { FormDialog, Input, Select, TextArea, Tick } from "@/components/forms";
import { Button, Field, Notice } from "@/components/ui";
import { clock, dayHours, readHours, weekdays } from "@/features/clubs/words";
import { api, ApiError, call, type Place, type PlaceGroup } from "@/lib/api/client";
import { minorUnits, optionalMoney, optionalText, text, wholeNumber } from "@/lib/forms";
import { typedMoney } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

const between = (from: number, to: number) =>
  wholeNumber(to).refine((n) => n >= from, t("Enter a number from {from} to {to}.", { from, to }));
// The week starts on Monday here, as in the calendars of most offices.
const week = [1, 2, 3, 4, 5, 6, 0];

type PriceRow = { name: string; days: number[]; hours: string; price: string };
type ExtraRow = { name: string; price: string; most: string };

const placeForm = (currency: string) =>
  z.object({
    name: text(80),
    description: optionalText(1000),
    rules: optionalText(5000),
    hours: z.array(z.string()),
    slot_minutes: between(15, 1440),
    max_slots: between(1, 60),
    gap_minutes: wholeNumber(1440),
    bookings_at_once: between(1, 200),
    max_people: between(1, 5000),
    price_minor: optionalMoney(currency),
    account_id: z.string().transform((value) => value || null),
    deposit_minor: optionalMoney(currency),
    needs_approval: z.enum(["yes", "no"]),
    book_ahead_days: between(1, 365),
    max_per_month: z.union([z.literal("").transform(() => null), between(1, 100)]),
    group_id: z.string().transform((value) => value || null),
    can_repeat: z.boolean(),
    check_in: z.boolean(),
    free_cancel_hours: wholeNumber(2160),
    keep_percent: wholeNumber(100),
    status: z.enum(["active", "closed"]),
  });

/** Adds a place that can be booked, or changes one. */
export function PlaceForm({
  place,
  currency,
  income,
  groups,
  onClose,
  onDone,
}: {
  place?: Place;
  currency: string;
  /** What the price can count as in the accounts. */
  income: { id: string; name: string }[];
  groups: PlaceGroup[];
  onClose: () => void;
  onDone: () => unknown;
}) {
  const { societyId } = useCurrent();
  const [prices, setPrices] = useState<PriceRow[]>(
    place?.prices.map((price) => ({
      name: price.name,
      days: price.weekdays,
      hours: `${clock(price.from_minute)}-${clock(price.until_minute)}`,
      price: typedMoney(price.price_minor, currency),
    })) ?? [],
  );
  const [extras, setExtras] = useState<ExtraRow[]>(
    place?.extras.map((extra) => ({
      name: extra.name,
      price: typedMoney(extra.price_minor, currency),
      most: String(extra.max_quantity),
    })) ?? [],
  );
  const money = (minor: number | undefined) => (minor ? typedMoney(minor, currency) : "");
  return (
    <FormDialog
      title={place ? t("Edit {name}", { name: place.name }) : t("Add a place")}
      schema={placeForm(currency).superRefine((values, ctx) => {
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
        name: place?.name ?? "",
        description: place?.description ?? "",
        rules: place?.rules ?? "",
        hours: weekdays().map((_, day) => (place ? dayHours(place.hours, day) : "9-22")),
        slot_minutes: String(place?.slot_minutes ?? 60),
        max_slots: String(place?.max_slots ?? 4),
        gap_minutes: String(place?.gap_minutes ?? 0),
        bookings_at_once: String(place?.bookings_at_once ?? 1),
        max_people: String(place?.max_people ?? 50),
        price_minor: money(place?.price_minor),
        account_id: place?.account_id ?? "",
        deposit_minor: money(place?.deposit_minor),
        needs_approval: place?.needs_approval ? "yes" : "no",
        book_ahead_days: String(place?.book_ahead_days ?? 30),
        max_per_month: String(place?.max_per_month ?? ""),
        group_id: place?.group_id ?? "",
        can_repeat: place?.can_repeat ?? false,
        check_in: place?.check_in ?? false,
        free_cancel_hours: String(place?.free_cancel_hours ?? 24),
        keep_percent: String(place?.keep_percent ?? 50),
        status: place?.status ?? "active",
      }}
      save={place ? t("Save changes") : t("Add place")}
      onClose={onClose}
      onSave={async ({ status, hours, ...values }) => {
        const body = {
          ...values,
          price_minor: values.price_minor ?? 0,
          deposit_minor: values.deposit_minor ?? 0,
          needs_approval: values.needs_approval === "yes",
          hours: hours.flatMap((typed, weekday) =>
            readHours(typed)!.map((stretch) => ({ weekday, ...stretch })),
          ),
          prices: prices.map((row) => {
            const [hours, ...more] = readHours(row.hours) ?? [];
            const price = minorUnits(row.price, currency);
            if (!row.name.trim() || row.days.length === 0 || !hours || more.length || price == null)
              throw wrong(
                t(
                  "Each other price needs a name, its days, one stretch of time such as 17-22, and an amount.",
                ),
              );
            return {
              name: row.name.trim(),
              weekdays: row.days,
              from_minute: hours.opens,
              until_minute: hours.closes,
              price_minor: price,
            };
          }),
          extras: extras.map((row) => {
            const price = minorUnits(row.price, currency);
            if (!row.name.trim() || price === undefined || !/^[1-9]\d{0,3}$/.test(row.most))
              throw wrong(t("Each extra needs a name and how many can be booked."));
            return {
              name: row.name.trim(),
              price_minor: price ?? 0,
              max_quantity: Number(row.most),
            };
          }),
        };
        await call(
          place
            ? api.PATCH("/places/{placeId}", {
                params: { path: { placeId: place.id } },
                body: { ...body, status, version: place.version },
              })
            : api.POST("/societies/{societyId}/places", {
                params: { path: { societyId } },
                body,
              }),
        );
        await onDone();
      }}
    >
      {(form) => (
        <>
          <Input form={form} name="name" label={t("Name")} hint={t("Such as Party hall.")} />
          <TextArea form={form} name="description" label={t("About it (optional)")} rows={2} />
          <fieldset className="space-y-2">
            <legend className="font-semibold">{t("Opening hours")}</legend>
            <p className="text-sm text-muted-foreground">
              {t(
                "Such as 6-22, or 6-10, 16-21:30. Leave a day empty if it is closed. A guest room is open 0-24.",
              )}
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
          <fieldset className="grid items-end gap-4 sm:grid-cols-2">
            <legend className="mb-2 font-semibold">{t("Size of a booking")}</legend>
            <Input
              form={form}
              name="slot_minutes"
              inputMode="numeric"
              label={t("Minutes of one time")}
              hint={t("1440 is a whole day.")}
            />
            <Input
              form={form}
              name="max_slots"
              inputMode="numeric"
              label={t("Times in a row, at most")}
            />
            <Input
              form={form}
              name="gap_minutes"
              inputMode="numeric"
              label={t("Minutes to clean after each")}
            />
            <Input
              form={form}
              name="bookings_at_once"
              inputMode="numeric"
              label={t("Bookings at the same time")}
              hint={t("More than 1 for several equal rooms or courts.")}
            />
            <Input form={form} name="max_people" inputMode="numeric" label={t("People, at most")} />
          </fieldset>
          <fieldset className="space-y-4">
            <legend className="font-semibold">{t("Price")}</legend>
            {income.length === 0 && (
              <Notice>
                {t(
                  "A price needs the accounts of the society, which nobody has opened yet. Until then a place can be booked for free.",
                )}
              </Notice>
            )}
            <div className="grid items-end gap-4 sm:grid-cols-2">
              <Input
                form={form}
                name="price_minor"
                inputMode="decimal"
                label={t("Price of one time in {currency}", { currency })}
                hint={t("Empty if it is free.")}
              />
              <Select
                form={form}
                name="account_id"
                label={t("Counts as this income")}
                empty={t("Choose one if it costs something")}
                options={income.map((account) => [account.id, account.name])}
              />
              <Input
                form={form}
                name="deposit_minor"
                inputMode="decimal"
                label={t("Deposit in {currency}", { currency })}
                hint={t("Empty if there is none. The office takes it and pays it back.")}
              />
            </div>
            <Rows
              title={t("Other prices at some times")}
              hint={t(
                "The first that fits the beginning of a time counts, such as for evenings and weekends.",
              )}
              add={t("Add another price")}
              rows={prices}
              blank={{ name: "", days: [6, 0], hours: "17-22", price: "" }}
              onChange={setPrices}
            >
              {(row, i, change) => (
                <>
                  <Box
                    label={t("Name of price {i}", { i: i + 1 })}
                    placeholder={t("Weekend")}
                    className="min-w-32 flex-1"
                    value={row.name}
                    onChange={(name) => change({ name })}
                  />
                  <Box
                    label={t("Hours of price {i}", { i: i + 1 })}
                    placeholder="17-22"
                    className="w-28"
                    value={row.hours}
                    onChange={(hours) => change({ hours })}
                  />
                  <Box
                    label={t("Price {i} in {currency}", { i: i + 1, currency })}
                    placeholder={t("Price")}
                    className="w-28"
                    value={row.price}
                    onChange={(price) => change({ price })}
                  />
                  <span
                    role="group"
                    aria-label={t("Days of price {i}", { i: i + 1 })}
                    className="flex w-full flex-wrap gap-x-4"
                  >
                    {week.map((day) => (
                      <label key={day} className="flex min-h-11 items-center gap-1.5">
                        <input
                          type="checkbox"
                          className="size-5"
                          checked={row.days.includes(day)}
                          onChange={(event) =>
                            change({
                              days: event.target.checked
                                ? [...row.days, day]
                                : row.days.filter((other) => other !== day),
                            })
                          }
                        />
                        {weekdays()[day]!.slice(0, 3)}
                      </label>
                    ))}
                  </span>
                </>
              )}
            </Rows>
            <Rows
              title={t("Extras")}
              hint={t(
                "What can be added, such as chairs or cleaning, with the price of one and how many there are.",
              )}
              add={t("Add an extra")}
              rows={extras}
              blank={{ name: "", price: "", most: "1" }}
              onChange={setExtras}
            >
              {(row, i, change) => (
                <>
                  <Box
                    label={t("Name of extra {i}", { i: i + 1 })}
                    placeholder={t("Cleaning")}
                    className="min-w-32 flex-1"
                    value={row.name}
                    onChange={(name) => change({ name })}
                  />
                  <Box
                    label={t("Price of extra {i} in {currency}", { i: i + 1, currency })}
                    placeholder={t("Price")}
                    className="w-28"
                    value={row.price}
                    onChange={(price) => change({ price })}
                  />
                  <Box
                    label={t("How many of extra {i}", { i: i + 1 })}
                    placeholder={t("Number")}
                    className="w-20"
                    value={row.most}
                    onChange={(most) => change({ most })}
                  />
                </>
              )}
            </Rows>
          </fieldset>
          <fieldset className="grid items-end gap-4 sm:grid-cols-2">
            <legend className="mb-2 font-semibold">{t("Rules")}</legend>
            <Select
              form={form}
              name="needs_approval"
              label={t("Who confirms a booking")}
              options={[
                ["no", t("Nobody, it is booked at once")],
                ["yes", t("The office")],
              ]}
            />
            <Input
              form={form}
              name="book_ahead_days"
              inputMode="numeric"
              label={t("Days ahead it can be booked")}
            />
            <Input
              form={form}
              name="max_per_month"
              inputMode="numeric"
              label={t("Bookings of one home in a month")}
              hint={t("Empty if there is no limit.")}
            />
            {groups.length > 0 && (
              <Select
                form={form}
                name="group_id"
                label={t("Shares a limit with similar places")}
                empty={t("No, only its own")}
                options={groups.map((group) => [group.id, group.name])}
              />
            )}
            <Input
              form={form}
              name="free_cancel_hours"
              inputMode="numeric"
              label={t("Free to cancel until hours before")}
            />
            <Input
              form={form}
              name="keep_percent"
              inputMode="numeric"
              label={t("Percent to pay after that")}
            />
            <Tick
              form={form}
              name="can_repeat"
              label={t("Can be booked every week, up to three months ahead")}
            />
            <Tick
              form={form}
              name="check_in"
              label={t("Somebody marks who came")}
              hint={t(
                "Guards see the bookings of the day at the gate. The office can mark them too, or correct a mark for a week.",
              )}
            />
            {place && (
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
          </fieldset>
          <TextArea
            form={form}
            name="rules"
            label={t("Rules to agree to (optional)")}
            hint={t("Everyone who books has to agree to them.")}
            rows={4}
          />
          {place && (
            <p className="text-sm text-muted-foreground">
              {t("Changes count for new bookings. What is booked stays as it is.")}
            </p>
          )}
        </>
      )}
    </FormDialog>
  );
}

const wrong = (message: string) => new ApiError(0, "ROWS", message);

function Box({
  label,
  className,
  onChange,
  ...input
}: {
  label: string;
  placeholder: string;
  className: string;
  value: string;
  onChange: (value: string) => void;
}) {
  return (
    <input
      {...input}
      aria-label={label}
      className={`control ${className}`}
      onChange={(event) => onChange(event.target.value)}
    />
  );
}

/** Lines that can be added and removed. */
function Rows<T>({
  title,
  hint,
  add,
  rows,
  blank,
  onChange,
  children,
}: {
  title: string;
  hint: string;
  add: string;
  rows: T[];
  blank: T;
  onChange: (rows: T[]) => void;
  children: (row: T, i: number, change: (next: Partial<T>) => void) => React.ReactNode;
}) {
  return (
    <div role="group" aria-label={title} className="space-y-2">
      <p className="font-medium">{title}</p>
      <p className="text-sm text-muted-foreground">{hint}</p>
      {rows.map((row, i) => (
        <div key={i} className="flex flex-wrap items-center gap-2">
          {children(row, i, (next) =>
            onChange(rows.map((other, at) => (at === i ? { ...other, ...next } : other))),
          )}
          <Button variant="quiet" onClick={() => onChange(rows.filter((_, at) => at !== i))}>
            {t("Remove")}
            <span className="sr-only">
              {" "}
              {t("line {i} of {value}", { i: i + 1, value: title.toLowerCase() })}
            </span>
          </Button>
        </div>
      ))}
      <Button variant="quiet" onClick={() => onChange([...rows, blank])}>
        {add}
      </Button>
    </div>
  );
}
