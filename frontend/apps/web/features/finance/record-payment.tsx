"use client";

import { useState } from "react";
import { z } from "zod";

import { FormDialog, Input, Select } from "@/components/forms";
import { choices, codesOf } from "@/features/property/words";
import { ApiError, api, call, type Book } from "@/lib/api/client";
import { chosen, day, money, optionalText, text } from "@/lib/forms";
import { formatMoney, today } from "@/lib/format";

import { useAccounts, useMoneyAccounts } from "./data";
import { useBills } from "./lists";
import { UnitPicker, type PickedUnit } from "./unit-picker";
import { billable, billName, methods } from "./words";

const form = (currency: string) =>
  z
    .object({
      unit_id: z.string(),
      payer: text(120),
      amount_minor: money(currency),
      received_on: day,
      money_account_id: chosen("Choose where the money arrived."),
      method: z.enum(codesOf(methods), "Choose how it was paid."),
      reference: optionalText(80),
      invoice_id: z.string().transform((value) => value || null),
      purpose_account_id: z.string().transform((value) => value || null),
      note: optionalText(500),
    })
    .refine((values) => values.method !== "cheque" || values.reference, {
      path: ["reference"],
      message: "Enter the number of the cheque.",
    });

/** For the office: money that arrived from a unit. */
export function RecordPayment({
  book,
  unit: known,
  onClose,
  onDone,
}: {
  book: Book;
  unit?: PickedUnit;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const [unit, setUnit] = useState<PickedUnit | null>(known ?? null);
  const accounts = useMoneyAccounts(book.id);
  const purposes = useAccounts(book.id);
  const bills = useBills(unit ? book.id : null, { unit_id: unit?.id, state: "open" });
  // Whoever the last bill names has probably paid it.
  if (!accounts.data || !purposes.data || (known && !bills.data && !bills.error)) return null;
  const usable = accounts.data.filter((account) => account.status === "active");
  const { currency } = book;
  return (
    <FormDialog
      title="Record a payment"
      schema={form(currency)}
      defaults={{
        unit_id: "",
        payer: (known && bills.data?.[0]?.bill_to) || "",
        amount_minor: "",
        received_on: today(),
        money_account_id: usable.length === 1 ? usable[0]!.id : "",
        method: "transfer",
        reference: "",
        invoice_id: "",
        purpose_account_id: "",
        note: "",
      }}
      save="Record payment"
      onClose={onClose}
      onSave={async (values, key) => {
        if (!unit) {
          throw new ApiError(422, "VALIDATION", "", [
            { field: "unit_id", message: "Choose a unit." },
          ]);
        }
        await call(
          api.POST("/books/{bookId}/payments", {
            params: { path: { bookId: book.id }, header: { "Idempotency-Key": key } },
            body: {
              ...values,
              unit_id: unit.id,
              invoice_id: values.purpose_account_id ? null : values.invoice_id,
            },
          }),
        );
        await onDone(
          `${formatMoney(values.amount_minor, currency)} from ${values.payer} was recorded for ${unit.code}.`,
        );
      }}
    >
      {(fields) => (
        <>
          <UnitPicker
            value={unit}
            error={fields.formState.errors.unit_id?.message}
            onChange={(picked) => {
              setUnit(picked);
              fields.setValue("invoice_id", "");
              if (picked?.owner_names) fields.setValue("payer", picked.owner_names);
            }}
          />
          <Input
            form={fields}
            name="payer"
            label="Paid by"
            hint="As on the bank statement or the cheque."
          />
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Input
              form={fields}
              name="amount_minor"
              inputMode="decimal"
              label={`Amount in ${currency}`}
            />
            <Input form={fields} name="received_on" type="date" label="Received on" />
            <Select form={fields} name="method" label="How" options={choices(methods)} />
            <Select
              form={fields}
              name="money_account_id"
              label="Arrived in"
              empty="Choose one"
              options={usable.map((account) => [account.id, account.name])}
            />
          </div>
          <Input
            form={fields}
            name="reference"
            label={fields.watch("method") === "cheque" ? "Cheque number" : "Reference (optional)"}
            hint="It keeps the same payment from being recorded twice."
          />
          <Select
            form={fields}
            name="purpose_account_id"
            label="Counts for"
            hint="Choose an account only when the money is meant for one thing, such as a year of maintenance. It then pays nothing else."
            empty="Every bill"
            options={billable(purposes.data)}
          />
          {!!bills.data?.length && !fields.watch("purpose_account_id") && (
            <Select
              form={fields}
              name="invoice_id"
              label="Settles first"
              empty="The oldest bill"
              options={bills.data.map((bill) => [
                bill.id,
                `${billName(bill)}, ${formatMoney(bill.open_minor, currency)} left`,
              ])}
            />
          )}
          <Input form={fields} name="note" label="Note for the office (optional)" />
        </>
      )}
    </FormDialog>
  );
}
