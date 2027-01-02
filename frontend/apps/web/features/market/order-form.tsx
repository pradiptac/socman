"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { z } from "zod";

import { FormDialog, Input, Select, TextArea } from "@/components/forms";
import { Field } from "@/components/ui";
import { ApiError, api, call, type Shop } from "@/lib/api/client";
import { chosen, optionalDay, optionalText, useIdempotencyKey } from "@/lib/forms";
import { formatMoney, today } from "@/lib/format";
import { say, t } from "@/lib/language";

import { priceOf } from "./shop-data";

const form = z.object({
  unit_id: chosen(say("Choose a home.")),
  wanted_on: optionalDay,
  note: optionalText(500),
});

/** What somebody wants from a shop, and how much of it. */
export function OrderForm({
  shop,
  onClose,
  onDone,
}: {
  shop: Shop;
  onClose: () => void;
  onDone: (id: string) => void;
}) {
  const client = useQueryClient();
  const keyOf = useIdempotencyKey(); // The numbers are no fields of the form.
  const [typed, setTyped] = useState<Record<string, string>>({});
  const [checked, setChecked] = useState(false);
  const goods = shop.goods.filter((item) => item.available);
  const wrong = (id: string) => !/^(\d{1,2}|100)?$/.test(typed[id] ?? "");
  const items = goods
    .map((item) => ({ item, quantity: wrong(item.id) ? 0 : Number(typed[item.id] || 0) }))
    .filter(({ quantity }) => quantity > 0);
  const total = items.reduce((sum, { item, quantity }) => sum + item.price_minor * quantity, 0);
  return (
    <FormDialog
      title={t("Order from {name}", { name: shop.name })}
      schema={form}
      defaults={{
        unit_id: shop.homes.length === 1 ? shop.homes[0]!.id : "",
        wanted_on: "",
        note: "",
      }}
      save={t("Send the order")}
      onClose={onClose}
      onSave={async (values) => {
        setChecked(true);
        if (goods.some((item) => wrong(item.id)) || items.length === 0) {
          throw new ApiError(
            0,
            "ITEMS",
            items.length === 0
              ? t("Choose something to order.")
              : t("Enter a number from 0 to {max}.", { max: 100 }),
          );
        }
        const body = {
          ...values,
          items: items.map(({ item, quantity }) => ({ item_id: item.id, quantity })),
          total_minor: total,
        };
        try {
          const { data } = await call(
            api.POST("/shops/{shopId}/orders", {
              params: {
                path: { shopId: shop.id },
                header: { "Idempotency-Key": keyOf(body) },
              },
              body,
            }),
          );
          onDone(data.id);
        } catch (error) {
          // A price changed, or something is no longer there, and the dialog has to show it.
          if (error instanceof ApiError && error.status === 409)
            void client.invalidateQueries({ queryKey: ["shop", shop.id] });
          throw error;
        }
      }}
    >
      {(fields) => (
        <>
          <fieldset className="space-y-3">
            <legend className="font-semibold">{t("How many of each")}</legend>
            {goods.map((item) => (
              <Field
                key={item.id}
                label={item.name}
                hint={priceOf(item, shop.currency)}
                error={
                  checked && wrong(item.id)
                    ? t("Enter a number from 0 to {max}.", { max: 100 })
                    : undefined
                }
              >
                {(props) => (
                  <input
                    {...props}
                    inputMode="numeric"
                    placeholder="0"
                    value={typed[item.id] ?? ""}
                    onChange={(event) =>
                      setTyped({ ...typed, [item.id]: event.target.value.trim() })
                    }
                  />
                )}
              </Field>
            ))}
          </fieldset>
          {shop.homes.length > 1 && (
            <Select
              form={fields}
              name="unit_id"
              label={t("For which home")}
              empty={t("Choose one")}
              options={shop.homes.map((home) => [home.id, home.code])}
            />
          )}
          <Input
            form={fields}
            name="wanted_on"
            type="date"
            min={today()}
            label={t("For which day (optional)")}
          />
          <TextArea form={fields} name="note" label={t("Note to the shop (optional)")} rows={2} />
          <div className="rounded-md bg-muted px-4 py-3">
            <p className="text-lg font-semibold" aria-live="polite">
              {t("Together {amount}", { amount: formatMoney(total, shop.currency) })}
            </p>
            <p className="text-sm">
              {t("The shop has to accept it first. You pay {name} yourself, not here.", {
                name: shop.owner,
              })}
            </p>
          </div>
        </>
      )}
    </FormDialog>
  );
}
