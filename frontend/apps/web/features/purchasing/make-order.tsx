"use client";

import { useQueryClient } from "@tanstack/react-query";
import { z } from "zod";

import { FormDialog, Input, Select, TextArea } from "@/components/forms";
import { Notice } from "@/components/ui";
import { api, call, type Requisition } from "@/lib/api/client";
import { chosen, day, optionalText } from "@/lib/forms";
import { formatMoney, today } from "@/lib/format";
import { t } from "@/lib/language";
import { accountName } from "@/lib/standard-names";

import { useOptions, usePlaces } from "./data";
import { noPrices, Prices, pricesForm, totalOf } from "./prices";
import { approvalsFor } from "./words";

/** When vendors have sent prices, theirs count and cannot be changed here. */
const orderForm = (currency: string, quoted: boolean) => {
  const typed = pricesForm(currency);
  const fromQuotation = {
    items: z.array(z.unknown()).transform(() => []),
    other_minor: z.string().transform(() => 0),
  };
  return z.object({
    vendor_id: chosen(t("Choose a vendor.")),
    account_id: chosen(t("Choose an account.")),
    deliver_by: day,
    terms: optionalText(2000),
    choice_reason: optionalText(500),
    few_quotations_reason: optionalText(500),
    resolution_id: z.string().transform((value) => value || null),
    ...(quoted ? (fromQuotation as unknown as typeof typed) : typed),
  });
};

export function MakeOrder({
  request,
  onClose,
  onDone,
}: {
  request: Requisition;
  onClose: () => void;
  onDone: (id: string) => unknown;
}) {
  const client = useQueryClient();
  const options = useOptions(request.book_id);
  const { place } = usePlaces(request.book_id);
  if (!options.data) return null;
  const { vendors, accounts, resolutions } = options.data;
  const { rules, currency, items } = request;
  const quotes = (request.quotations?.vendors ?? [])
    .flatMap((vendor) => (vendor.quotation ? [{ ...vendor, quotation: vendor.quotation }] : []))
    .sort((a, b) => a.quotation.total_minor - b.quotation.total_minor);
  const quoted = quotes.length > 0;
  const money = (minor: number) => formatMoney(minor, currency);
  return (
    <FormDialog
      title={t("Make the order")}
      schema={orderForm(currency, quoted)}
      defaults={{
        vendor_id: quotes[0]?.vendor_id ?? "",
        account_id: request.account_id ?? "",
        deliver_by: request.needed_by && request.needed_by >= today() ? request.needed_by : "",
        terms: "",
        choice_reason: "",
        few_quotations_reason: "",
        resolution_id: "",
        ...noPrices(items),
      }}
      save={t("Send for approval")}
      onClose={onClose}
      onSave={async (body, key) => {
        const { data } = await call(
          api.POST("/purchase-requisitions/{requisitionId}/orders", {
            params: { path: { requisitionId: request.id }, header: { "Idempotency-Key": key } },
            body,
          }),
        );
        await client.invalidateQueries({ queryKey: ["purchase-request", request.id] });
        onDone(data.id);
      }}
    >
      {(form) => {
        const typed = form.watch();
        const chosenQuote = quotes.find((vendor) => vendor.vendor_id === typed.vendor_id);
        const total = quoted
          ? (chosenQuote?.quotation.total_minor ?? 0)
          : totalOf(items, typed, currency);
        const dearer = !!chosenQuote && total > quotes[0]!.quotation.total_minor;
        const few = total > rules.quotations_above_minor && quotes.length < rules.quotations_needed;
        const approvals = approvalsFor(total, rules);
        return (
          <>
            <Select
              form={form}
              name="vendor_id"
              label={t("Vendor")}
              empty={t("Choose one")}
              options={
                quoted
                  ? quotes.map((vendor) => [
                      vendor.vendor_id,
                      `${vendor.vendor_name}, ${money(vendor.quotation.total_minor)}`,
                    ])
                  : vendors.map((vendor) => [vendor.id, vendor.name])
              }
            />
            {!quoted && <Prices form={form} items={items} currency={currency} />}
            {dearer && (
              <TextArea
                form={form}
                name="choice_reason"
                label={t("Why not the lowest price?")}
                hint={t("Everyone who approves reads this.")}
                rows={2}
              />
            )}
            {few && (
              <TextArea
                form={form}
                name="few_quotations_reason"
                label={t("Why fewer than {quotations_needed} prices?", {
                  quotations_needed: rules.quotations_needed,
                })}
                hint={t(
                  "Above {quotations_above_minor}, {quotations_needed} vendors have to send a price. {value}.",
                  {
                    quotations_above_minor: money(rules.quotations_above_minor),
                    quotations_needed: rules.quotations_needed,
                    value:
                      quotes.length === 1
                        ? t("There is 1")
                        : t("There are {count}", { count: quotes.length }),
                  },
                )}
                rows={2}
              />
            )}
            <div className="grid items-end gap-4 sm:grid-cols-2">
              <Select
                form={form}
                name="account_id"
                label={t("Paid from the budget for")}
                empty={t("Choose one")}
                options={accounts.map((account) => [account.id, accountName(account.name)])}
              />
              <Input
                form={form}
                name="deliver_by"
                type="date"
                label={t("Deliver by")}
                min={today()}
              />
            </div>
            <TextArea form={form} name="terms" label={t("Conditions (optional)")} rows={2} />
            {approvals === "resolution" && (
              <Select
                form={form}
                name="resolution_id"
                label={t("Resolution that allows this")}
                hint={
                  resolutions.length === 0
                    ? t("No resolution was passed yet. The committee has to pass one first.")
                    : undefined
                }
                empty={t("Choose one")}
                options={resolutions.map((resolution) => [resolution.id, resolution.name])}
              />
            )}
            {total > 0 && (
              <Notice>
                <strong>{money(total)}</strong> {whoApproves(approvals, !!place?.club_id)}
              </Notice>
            )}
          </>
        );
      }}
    </FormDialog>
  );
}

function whoApproves(approvals: "one" | "two" | "resolution", ofClub: boolean): string {
  if (ofClub) {
    return approvals === "one"
      ? t("needs the approval of one other person of the club.")
      : t("needs the approval of two other people of the club.");
  }
  return approvals === "one"
    ? t("needs the approval of the treasurer.")
    : t("needs the approval of the treasurer and then of the president.");
}
