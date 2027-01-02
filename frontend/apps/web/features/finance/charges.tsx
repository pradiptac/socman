"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useFieldArray } from "react-hook-form";
import { z } from "zod";

import { Checks, FormDialog, Input, Select, TextArea, type Form } from "@/components/forms";
import { Badge, Button, Empty, Loaded, Notice, Panel, Section } from "@/components/ui";
import { useBuildings } from "@/features/property/use-buildings";
import { choices, codesOf, unitTypes, uses } from "@/features/property/words";
import { api, call, type Book, type Charge } from "@/lib/api/client";
import { chosen, month, optionalMoney, optionalMonth, text } from "@/lib/forms";
import { formatMonth, today, typedMoney } from "@/lib/format";
import { t, tx } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { writeUnitAmounts } from "@/lib/unit-amounts";
import { useDialogs } from "@/lib/use-dialogs";
import { accountName } from "@/lib/standard-names";

import { useAccounts } from "./data";
import { useMeters } from "./meters";
import { readMilli, showMilli } from "./readings";
import { Taxes, useTaxes } from "./taxes";
import { unitAmounts, unitAmountsHint } from "./unit-amounts-field";
import { billable, chargeAmount, chargeMethods, typedMonth } from "./words";

type Finish = (message: string) => Promise<unknown>;

/** What the monthly bills are made of, and the taxes on it. */
export function Charges({ book, onDone }: { book: Book; onDone: Finish }) {
  const { may } = useCurrent();
  const manages = may("finance.account.manage");
  const { open, show, close } = useDialogs<{
    name: "add" | "change" | "end";
    charge?: Charge;
  }>();
  const charges = useQuery({
    queryKey: ["charges", book.id],
    queryFn: async () =>
      (await call(api.GET("/books/{bookId}/charges", { params: { path: { bookId: book.id } } })))
        .data,
  });
  const taxes = useTaxes(book.id);
  const buildings = useBuildings(may("property.unit.view"));
  const done: Finish = (message) => {
    close();
    return onDone(message);
  };
  const thisMonth = `${typedMonth(today())}-01`;
  return (
    <>
      <Section
        title={t("Charges on every monthly bill")}
        action={
          manages && (
            <Button onClick={() => show({ name: "add" })}>
              <Plus aria-hidden />
              {t("Add a charge")}
            </Button>
          )
        }
      >
        <Loaded query={charges}>
          {(rows) => (
            <Panel>
              {rows.length === 0 ? (
                <Empty>{t("There is no charge yet, so monthly bills would be empty.")}</Empty>
              ) : (
                <ul className="divide-y divide-border">
                  {rows.map((charge) => {
                    const over = !!charge.last_month && charge.last_month < thisMonth;
                    const taxed = (charge.tax_ids ?? [])
                      .map((id) => taxes.data?.find((tax) => tax.id === id)?.name)
                      .filter(Boolean);
                    return (
                      <li
                        key={charge.id}
                        className="flex flex-wrap items-start justify-between gap-x-6 gap-y-1 px-4 py-3"
                      >
                        <div>
                          <p className="flex flex-wrap items-center gap-x-3">
                            <span className="font-semibold">{charge.name}</span>
                            {over && <Badge>{t("Ended")}</Badge>}
                            {charge.first_month > thisMonth && <Badge>{t("Not started")}</Badge>}
                          </p>
                          <p>
                            {chargeAmount(charge, book.currency)}
                            {charge.unit_types &&
                              t(", only for: {value}", {
                                value: charge.unit_types
                                  .map((type) => unitTypes[type].toLowerCase())
                                  .join(", "),
                              })}
                            {charge.occupancy &&
                              t(", only homes that are: {value}", {
                                value: charge.occupancy
                                  .map((use) => uses[use].toLowerCase())
                                  .join(", "),
                              })}
                            {charge.building_ids &&
                              t(", only in: {value}", {
                                value: charge.building_ids
                                  .map(
                                    (id) =>
                                      buildings.data?.find((b) => b.id === id)?.name ??
                                      t("another building"),
                                  )
                                  .join(", "),
                              })}
                            {taxed.length > 0 &&
                              t(", plus {value}", { value: taxed.join(t(" and ")) })}
                          </p>
                          <p className="text-sm text-muted-foreground">
                            {t("{value}, goes to {account_name}", {
                              value: charge.last_month
                                ? t("{first_month} to {last_month}", {
                                    first_month: formatMonth(charge.first_month),
                                    last_month: formatMonth(charge.last_month),
                                  })
                                : t("Since {first_month}", {
                                    first_month: formatMonth(charge.first_month),
                                  }),
                              account_name: accountName(charge.account_name),
                            })}
                          </p>
                        </div>
                        {manages && !over && (
                          <div className="flex gap-4">
                            <Button
                              variant="quiet"
                              onClick={() => show({ name: "change", charge })}
                            >
                              {t("Change")}
                              <span className="sr-only"> {charge.name}</span>
                            </Button>
                            {!charge.last_month && (
                              <Button variant="quiet" onClick={() => show({ name: "end", charge })}>
                                {t("End")}
                                <span className="sr-only"> {charge.name}</span>
                              </Button>
                            )}
                          </div>
                        )}
                      </li>
                    );
                  })}
                </ul>
              )}
            </Panel>
          )}
        </Loaded>
      </Section>
      <Taxes book={book} onDone={onDone} />
      {open && open.name !== "end" && (
        <ChargeForm book={book} charge={open.charge} onClose={close} onDone={done} />
      )}
      {open?.name === "end" && open.charge && (
        <EndCharge charge={open.charge} onClose={close} onDone={done} />
      )}
    </>
  );
}

const chargeForm = (currency: string) =>
  z
    .object({
      name: text(80),
      account_id: chosen(t("Choose an account.")),
      method: z.enum(codesOf(chargeMethods)),
      amount_minor: optionalMoney(currency),
      steps: z.array(z.object({ above: z.string(), price: optionalMoney(currency) })),
      units: z.string(),
      meter_id: z.string(),
      unit_types: z.array(z.enum(codesOf(unitTypes))),
      building_ids: z.array(z.string()),
      occupancy: z.array(z.enum(codesOf(uses))),
      tax_ids: z.array(z.string()),
      first_month: month,
      last_month: optionalMonth,
    })
    .refine((values) => values.method === "by_unit" || values.amount_minor, {
      path: ["amount_minor"],
      message: t("Enter more than zero."),
    })
    .refine((values) => values.method !== "by_meter" || values.meter_id, {
      path: ["meter_id"],
      message: t("Choose what is counted."),
    })
    .superRefine(({ method, steps }, ctx) => {
      if (method !== "by_meter") return;
      steps.forEach((step, i) => {
        const above = readMilli(step.above);
        const before = i ? (readMilli(steps[i - 1]!.above) ?? 0) : 0;
        if (!above || above <= before) {
          const message = i
            ? t("Enter a number above the one before.")
            : t("Enter a number, such as 10 or 12.5.");
          ctx.addIssue({ code: "custom", path: ["steps", i, "above"], message });
        }
        if (!step.price) {
          const message = t("Enter more than zero.");
          ctx.addIssue({ code: "custom", path: ["steps", i, "price"], message });
        }
      });
    })
    .refine((values) => values.method !== "by_unit" || values.units.trim(), {
      path: ["units"],
      message: t("Enter at least one unit."),
    });

function ChargeForm({
  book,
  charge,
  onClose,
  onDone,
}: {
  book: Book;
  charge?: Charge;
  onClose: () => void;
  onDone: Finish;
}) {
  const { societyId } = useCurrent();
  const accounts = useAccounts(book.id);
  const taxes = useTaxes(book.id);
  const { may } = useCurrent();
  const reads = may("finance.meter.record");
  const meters = useMeters(book.id, reads);
  const places = may("property.unit.view");
  const buildings = useBuildings(places);
  if (!accounts.data || !taxes.data || (places && !buildings.data) || (reads && !meters.data))
    return null;
  const { currency } = book;
  const offered = taxes.data.filter(
    (tax) => tax.kind === "added" && (tax.status === "active" || charge?.tax_ids?.includes(tax.id)),
  );
  const next = typedMonth(today());
  return (
    <FormDialog
      title={charge ? t("Change {name}", { name: charge.name }) : t("Add a charge")}
      schema={chargeForm(currency)}
      defaults={{
        name: charge?.name ?? "",
        account_id: charge?.account_id ?? "",
        method: charge?.method ?? "per_unit",
        amount_minor: charge?.amount_minor ? typedMoney(charge.amount_minor, currency) : "",
        steps: (charge?.steps ?? []).map((step) => ({
          above: showMilli(step.above_milli),
          price: typedMoney(step.price_minor, currency),
        })),
        units: writeUnitAmounts(charge?.units ?? [], currency),
        meter_id: charge?.meter_id ?? "",
        unit_types: charge?.unit_types ?? [],
        building_ids: charge?.building_ids ?? [],
        occupancy: charge?.occupancy ?? [],
        tax_ids: charge?.tax_ids ?? [],
        first_month:
          charge && typedMonth(charge.first_month) > next ? typedMonth(charge.first_month) : next,
        last_month: charge?.last_month ? typedMonth(charge.last_month) : "",
      }}
      save={charge ? t("Save changes") : t("Add charge")}
      onClose={onClose}
      onSave={async (
        {
          units,
          steps,
          amount_minor,
          unit_types,
          building_ids,
          occupancy,
          tax_ids,
          meter_id,
          ...values
        },
        key,
      ) => {
        const byUnit = values.method === "by_unit";
        const body = {
          ...values,
          amount_minor: byUnit ? null : amount_minor,
          units: byUnit ? await unitAmounts(societyId, units, currency) : null,
          unit_types: !byUnit && unit_types.length ? unit_types : null,
          building_ids: !byUnit && building_ids.length ? building_ids : null,
          occupancy: !byUnit && occupancy.length ? occupancy : null,
          tax_ids,
          steps:
            values.method === "by_meter"
              ? steps.map((step) => ({
                  above_milli: readMilli(step.above)!,
                  price_minor: step.price!,
                }))
              : null,
          meter_id: values.method === "by_meter" ? meter_id : null,
        };
        if (charge) {
          await call(
            api.POST("/charges/{chargeId}/change", {
              params: { path: { chargeId: charge.id } },
              body: { ...body, version: charge.version },
            }),
          );
          return onDone(
            t("{name} was changed. Bills that were sent stay as they are.", { name: values.name }),
          );
        }
        await call(
          api.POST("/books/{bookId}/charges", {
            params: { path: { bookId: book.id }, header: { "Idempotency-Key": key } },
            body,
          }),
        );
        return onDone(t("{name} was added.", { name: values.name }));
      }}
    >
      {(form) => {
        const method = form.watch("method");
        return (
          <>
            <Input
              form={form}
              name="name"
              label={t("Name")}
              hint={t("It stands on the bill, such as Water.")}
            />
            <Select
              form={form}
              name="method"
              label={t("How much")}
              options={choices(chargeMethods)}
            />
            {method === "by_meter" &&
              (meters.data?.length ? (
                <Select
                  form={form}
                  name="meter_id"
                  label={t("What is counted")}
                  empty={t("Choose one")}
                  options={meters.data.map((meter) => [
                    meter.id,
                    t("{name}, in {measure}", { name: meter.name, measure: meter.measure }),
                  ])}
                />
              ) : (
                <Notice tone="warning">
                  {tx(
                    "There are no meters yet. <1>Add what is counted first</1>",
                    {},
                    {
                      1: (inner) => (
                        <Link href="/meters" className="link">
                          {inner}
                        </Link>
                      ),
                    },
                  )}
                </Notice>
              ))}
            {method === "by_unit" ? (
              <TextArea
                form={form}
                name="units"
                label={t("Units and amounts in {currency}", { currency })}
                hint={unitAmountsHint()}
              />
            ) : (
              <>
                <Input
                  form={form}
                  name="amount_minor"
                  inputMode="decimal"
                  label={
                    method === "by_meter"
                      ? t("Price in {currency}", { currency })
                      : t("Amount in {currency} each month", { currency })
                  }
                  hint={
                    method === "per_unit"
                      ? undefined
                      : method === "by_meter"
                        ? t(
                            "For one of what the meter counts, such as 1,000 litres. A bill charges what was used between the last two readings.",
                          )
                        : method === "per_parking"
                          ? t(
                              "For one parking place. A home pays for each one that is given to it under “Parking”.",
                            )
                          : t(
                              "For one square foot or square metre. The area comes from the details of the unit.",
                            )
                  }
                />
                {method === "by_meter" && (
                  <PriceSteps
                    form={form}
                    currency={currency}
                    measure={
                      meters.data?.find((meter) => meter.id === form.watch("meter_id"))?.measure
                    }
                  />
                )}
                <Checks
                  form={form}
                  name="unit_types"
                  label={t("Only for some kinds of units (optional)")}
                  hint={t("With none ticked, all units pay it.")}
                  options={choices(unitTypes)}
                />
                <Checks
                  form={form}
                  name="occupancy"
                  label={t("Only for homes that are used in some way (optional)")}
                  hint={t(
                    "What counts is who lives there on the date of the bill. The owner still gets the bill.",
                  )}
                  options={choices(uses)}
                />
                {(buildings.data?.length ?? 0) > 1 && (
                  <Checks
                    form={form}
                    name="building_ids"
                    label={t("Only in some buildings (optional)")}
                    options={buildings.data!.map((building) => [building.id, building.name])}
                  />
                )}
              </>
            )}
            <Select
              form={form}
              name="account_id"
              label={t("Goes to")}
              empty={t("Choose an account")}
              options={billable(accounts.data)}
            />
            {offered.length > 0 && (
              <Checks
                form={form}
                name="tax_ids"
                label={t("Taxes on it")}
                options={offered.map((tax) => [tax.id, tax.name])}
              />
            )}
            <div className="grid gap-4 sm:grid-cols-2">
              <Input
                form={form}
                name="first_month"
                type="month"
                label={charge ? t("From month") : t("First month")}
                hint={charge && t("Earlier bills stay as they are.")}
              />
              <Input
                form={form}
                name="last_month"
                type="month"
                label={t("Last month (optional)")}
              />
            </div>
          </>
        );
      }}
    </FormDialog>
  );
}

type ChargeFields = z.input<ReturnType<typeof chargeForm>>;

/** Other prices for what is used above an amount, such as to make people save water. */
function PriceSteps({
  form,
  currency,
  measure = "",
}: {
  form: Form<ChargeFields>;
  currency: string;
  measure?: string;
}) {
  const { fields, append, remove } = useFieldArray({ control: form.control, name: "steps" });
  return (
    <fieldset className="space-y-3">
      <legend className="font-medium">{t("Another price for high use (optional)")}</legend>
      <p className="text-sm text-muted-foreground">
        {t(
          "The price above counts up to the first step. What one bill charges beyond it costs the price of the step.",
        )}
      </p>
      {fields.map((field, i) => (
        <div
          key={field.id}
          role="group"
          aria-label={t("Step {i}", { i: i + 1 })}
          className="space-y-2 rounded-md bg-muted p-3"
        >
          <div className="grid grid-cols-2 items-start gap-3">
            <Input
              form={form}
              name={`steps.${i}.above`}
              inputMode="decimal"
              label={measure ? t("Above, in {measure}", { measure }) : t("Above")}
            />
            <Input
              form={form}
              name={`steps.${i}.price`}
              inputMode="decimal"
              label={t("Price in {currency}", { currency })}
            />
          </div>
          <Button variant="quiet" onClick={() => remove(i)}>
            {t("Remove this step")}
            <span className="sr-only">{t(", step {i}", { i: i + 1 })}</span>
          </Button>
        </div>
      ))}
      {fields.length < 10 && (
        <Button onClick={() => append({ above: "", price: "" })}>
          <Plus aria-hidden />
          {t("Add a step")}
        </Button>
      )}
    </fieldset>
  );
}

const endForm = z.object({ last_month: month });

function EndCharge({
  charge,
  onClose,
  onDone,
}: {
  charge: Charge;
  onClose: () => void;
  onDone: Finish;
}) {
  return (
    <FormDialog
      title={t("End {name}", { name: charge.name })}
      schema={endForm}
      defaults={{ last_month: typedMonth(today()) }}
      save={t("End charge")}
      tone="danger"
      onClose={onClose}
      onSave={async ({ last_month }) => {
        await call(
          api.POST("/charges/{chargeId}/end", {
            params: { path: { chargeId: charge.id } },
            body: { last_month, version: charge.version },
          }),
        );
        await onDone(
          t("{name} is on no bill after {last_month}.", {
            name: charge.name,
            last_month: formatMonth(last_month),
          }),
        );
      }}
    >
      {(form) => (
        <Input
          form={form}
          name="last_month"
          type="month"
          label={t("Last month")}
          hint={t("It is still on the bills of this month.")}
        />
      )}
    </FormDialog>
  );
}
