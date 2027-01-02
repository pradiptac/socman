"use client";

import { z } from "zod";

import { Input, type Form } from "@/components/forms";
import { minorUnits, money, optionalMoney } from "@/lib/forms";
import { formatMoney } from "@/lib/format";
import { t } from "@/lib/language";

import { lineTotal, quantity } from "./words";

type Item = { id: string; description: string; unit: string; quantity: number };

/** One price for each thing, and one amount for the rest. */
export const pricesForm = (currency: string) => ({
  items: z.array(z.object({ requisition_item_id: z.string(), unit_price_minor: money(currency) })),
  other_minor: optionalMoney(currency).transform((amount) => amount ?? 0),
});

export type PriceFields = {
  items: { requisition_item_id: string; unit_price_minor: string }[];
  other_minor: string;
};

export const noPrices = (items: Item[]): PriceFields => ({
  items: items.map((item) => ({ requisition_item_id: item.id, unit_price_minor: "" })),
  other_minor: "",
});

/** What the prices typed so far come to. */
export function totalOf(items: Item[], typed: PriceFields, currency: string): number {
  return items.reduce(
    (sum, item, i) =>
      sum +
      lineTotal(item.quantity, minorUnits(typed.items[i]?.unit_price_minor ?? "", currency) ?? 0),
    minorUnits(typed.other_minor, currency) ?? 0,
  );
}

export function Prices<T extends PriceFields>({
  form: typedForm,
  items,
  currency,
}: {
  form: Form<T>;
  items: Item[];
  currency: string;
}) {
  // The fields are the same in every form that has prices.
  const form = typedForm as unknown as Form<PriceFields>;
  const total = totalOf(items, form.watch(), currency);
  return (
    <fieldset className="space-y-3">
      <legend className="font-medium">{t("Prices in {currency}", { currency })}</legend>
      <div className="divide-y divide-border rounded-md border border-border px-3">
        {items.map((item, i) => (
          <div key={item.id} className="py-3">
            <Input
              form={form}
              name={`items.${i}.unit_price_minor`}
              inputMode="decimal"
              label={item.description}
              hint={t("Price for one. They need {value}.", {
                value: quantity(item.quantity, item.unit),
              })}
            />
          </div>
        ))}
        <div className="py-3">
          <Input
            form={form}
            name="other_minor"
            inputMode="decimal"
            label={t("Everything else (optional)")}
            hint={t("Delivery, taxes and whatever the prices do not include.")}
          />
        </div>
      </div>
      <p role="status" className="text-right text-lg font-semibold tabular-nums">
        {t("{total} in all", { total: formatMoney(total, currency) })}
      </p>
    </fieldset>
  );
}
