"use client";

import { useState } from "react";
import { z } from "zod";

import { FileDialog } from "@/components/file-dialog";
import { ActionDialog, Checks, FormDialog, Input, Select, TextArea } from "@/components/forms";
import { OpenFile } from "@/components/open-file";
import { Badge, Button, Panel, Section } from "@/components/ui";
import {
  api,
  call,
  type InvitedVendor,
  type Quotation,
  type QuotationComparison,
  type Requisition,
} from "@/lib/api/client";
import { chosen, optionalDay, optionalText } from "@/lib/forms";
import { formatDateTime, formatDay, formatMoney, localDateTime } from "@/lib/format";
import { t, tx } from "@/lib/language";

import { useOptions } from "./data";
import { noPrices, Prices, pricesForm } from "./prices";
import { quantity } from "./words";

type Finish = (message: string) => Promise<unknown>;

const inAWeek = () => {
  const at = new Date();
  at.setDate(at.getDate() + 7);
  at.setHours(17, 0, 0, 0);
  return localDateTime(at.toISOString());
};

export function AskForPrices({
  request,
  onClose,
  onDone,
}: {
  request: Requisition;
  onClose: () => void;
  onDone: Finish;
}) {
  const options = useOptions(request.book_id);
  if (!options.data) return null;
  const { vendors } = options.data;
  return (
    <FormDialog
      title={t("Ask vendors for prices")}
      schema={z.object({
        vendor_ids: z.array(z.string()).min(1, t("Choose at least one vendor.")),
        closes_at: z.string().min(1, t("Choose a day and time.")),
        note: optionalText(2000),
      })}
      defaults={{ vendor_ids: [], closes_at: inAWeek(), note: "" }}
      save={t("Ask for prices")}
      onClose={onClose}
      onSave={async ({ closes_at, ...body }) => {
        await call(
          api.POST("/purchase-requisitions/{requisitionId}/quotation-requests", {
            params: { path: { requisitionId: request.id } },
            body: { ...body, closes_at: new Date(closes_at).toISOString() },
          }),
        );
        await onDone(t("The vendors were asked. Their prices show when the time is over."));
      }}
    >
      {(form) => (
        <>
          <Checks
            form={form}
            name="vendor_ids"
            label={t("Whom to ask")}
            hint={
              vendors.length === 0
                ? t("There is no approved vendor yet. Add one under “Vendors” first.")
                : t("Above {quotations_above_minor}, {quotations_needed} prices are needed.", {
                    quotations_above_minor: formatMoney(
                      request.rules.quotations_above_minor,
                      request.currency,
                    ),
                    quotations_needed: request.rules.quotations_needed,
                  })
            }
            options={vendors.map((vendor) => [vendor.id, vendor.name])}
          />
          <Input
            form={form}
            name="closes_at"
            type="datetime-local"
            label={t("Prices are accepted until")}
            hint={t("Nobody sees a price before then, so that all vendors are treated alike.")}
          />
          <TextArea
            form={form}
            name="note"
            label={t("What vendors should know (optional)")}
            rows={3}
          />
        </>
      )}
    </FormDialog>
  );
}

type Open = "invite" | "close" | "cancel" | "enter" | { quotation: string };

/** The comparison that people choose from: things in rows and vendors beside each other. */
export function Comparison({
  request,
  comparison,
  manages,
  onDone,
}: {
  request: Requisition;
  comparison: QuotationComparison;
  manages: boolean;
  onDone: Finish;
}) {
  const [open, setOpen] = useState<Open>();
  const close = () => setOpen(undefined);
  const finish: Finish = (message) => {
    close();
    return onDone(message);
  };
  const params = { path: { quotationRequestId: comparison.id } };
  const { vendors, opened } = comparison;
  const silent = vendors.filter((vendor) => !vendor.quoted && !vendor.declined);
  return (
    <Section
      title={t("Prices of vendors")}
      action={
        manages &&
        !opened && (
          <>
            <Button onClick={() => setOpen("invite")}>{t("Ask more vendors")}</Button>
            {silent.length > 0 && (
              <Button onClick={() => setOpen("enter")}>{t("Enter a price from paper")}</Button>
            )}
            <Button onClick={() => setOpen("cancel")}>{t("Stop asking")}</Button>
            <Button onClick={() => setOpen("close")}>{t("Close now")}</Button>
          </>
        )
      }
    >
      {opened ? (
        <Compared request={request} vendors={vendors} />
      ) : (
        <Panel className="space-y-4 p-6">
          <p>
            {tx(
              "Open until <1>{closes_at}</1>. Prices stay sealed until then.",
              { closes_at: formatDateTime(comparison.closes_at) },
              { 1: (inner) => <strong>{inner}</strong> },
            )}
          </p>
          <ul className="divide-y divide-border">
            {vendors.map((vendor) => (
              <li
                key={vendor.vendor_id}
                className="flex flex-wrap items-center justify-between gap-x-6 gap-y-1 py-2"
              >
                <span>
                  {vendor.vendor_name}{" "}
                  {!vendor.has_login && (
                    <span className="text-sm text-muted-foreground">
                      {t("No login. Ask them yourself and enter their price.")}
                    </span>
                  )}
                </span>
                <span className="flex flex-wrap items-center gap-x-4">
                  <Answered vendor={vendor} />
                  {manages && vendor.quotation_id && !vendor.has_login && (
                    <Button
                      variant="quiet"
                      onClick={() => setOpen({ quotation: vendor.quotation_id! })}
                    >
                      {t("Add the paper")}
                      <span className="sr-only">
                        {" "}
                        {t("of {vendor_name}", { vendor_name: vendor.vendor_name })}
                      </span>
                    </Button>
                  )}
                </span>
              </li>
            ))}
          </ul>
        </Panel>
      )}
      {comparison.note && (
        <p className="mt-2 max-w-prose text-sm text-muted-foreground">
          {t("Told to the vendors: {note}", { note: comparison.note })}
        </p>
      )}
      {open === "invite" && (
        <InviteMore request={request} comparison={comparison} onClose={close} onDone={finish} />
      )}
      {open === "enter" && (
        <EnterPrice
          request={request}
          vendors={silent}
          id={comparison.id}
          onClose={close}
          onDone={finish}
        />
      )}
      {open === "close" && (
        <ActionDialog
          title={t("Close and look at the prices?")}
          confirm={t("Close now")}
          tone="primary"
          onClose={close}
          onSave={async () => {
            await call(api.POST("/quotation-requests/{quotationRequestId}/close", { params }));
            await finish(t("Closed. Compare the prices below."));
          }}
        >
          <p>
            {t("Vendors were told that they have until {closes_at}. {value}", {
              closes_at: formatDateTime(comparison.closes_at),
              value:
                silent.length > 0
                  ? t("{count} of them {value} not answered, and cannot after this.", {
                      count: silent.length,
                      value: silent.length === 1 ? t("has") : t("have"),
                    })
                  : t("All have answered."),
            })}
          </p>
        </ActionDialog>
      )}
      {open === "cancel" && (
        <ActionDialog
          title={t("Stop asking for prices?")}
          confirm={t("Stop asking")}
          onClose={close}
          onSave={async () => {
            await call(api.POST("/quotation-requests/{quotationRequestId}/cancel", { params }));
            await finish(t("The vendors were told that no prices are needed any more."));
          }}
        >
          <p>{t("The prices that came in are not shown to anybody. You can ask again.")}</p>
        </ActionDialog>
      )}
      {typeof open === "object" && (
        <FileDialog
          title={t("Add the quotation")}
          save={t("Add file")}
          onClose={close}
          onSend={async (form) => {
            await call(
              api.POST("/quotations/{quotationId}/file", {
                params: { path: { quotationId: open.quotation } },
                body: { file: "" }, // The form is what is sent.
                bodySerializer: () => form,
              }),
            );
            await finish(t("The quotation was added."));
          }}
        />
      )}
    </Section>
  );
}

function Answered({ vendor }: { vendor: InvitedVendor }) {
  if (vendor.declined) return <Badge>{t("Sends no price")}</Badge>;
  return vendor.quoted ? (
    <Badge>{t("Has sent a price")}</Badge>
  ) : (
    <Badge attention>{t("No answer yet")}</Badge>
  );
}

function Compared({ request, vendors }: { request: Requisition; vendors: InvitedVendor[] }) {
  const quoted = vendors
    .filter((vendor) => vendor.quotation)
    .map((vendor) => ({ ...vendor, quotation: vendor.quotation! }))
    .sort((a, b) => a.quotation.total_minor - b.quotation.total_minor);
  const others = vendors.filter((vendor) => !vendor.quotation);
  const money = (minor: number) => formatMoney(minor, request.currency);
  if (quoted.length === 0) {
    return (
      <Panel className="p-6">
        <p>
          {t(
            "No vendor has sent a price. Make the order with a price that you know, or ask again.",
          )}
        </p>
      </Panel>
    );
  }
  const lowest = quoted[0]!.quotation.total_minor;
  const price = (quotation: Quotation, item: string) =>
    quotation.items.find((line) => line.requisition_item_id === item);
  return (
    <>
      <Panel>
        <div
          tabIndex={0}
          role="region"
          aria-label={t("Comparison of prices")}
          className="overflow-x-auto"
        >
          <table className="w-full text-left [&_td]:border-t [&_td]:border-border [&_td]:px-4 [&_td]:py-3 [&_td]:align-top [&_th]:px-4 [&_th]:py-3 [&_th]:align-bottom">
            <thead>
              <tr>
                <th scope="col" className="text-sm font-medium text-muted-foreground">
                  {t("What")}
                </th>
                {quoted.map((vendor) => (
                  <th key={vendor.vendor_id} scope="col" className="amount font-semibold">
                    {vendor.vendor_name}
                    {vendor.quotation.total_minor === lowest && (
                      <span className="block">
                        <Badge>{t("Lowest price")}</Badge>
                      </span>
                    )}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {request.items.map((item) => (
                <tr key={item.id}>
                  <td>
                    {item.description}
                    <span className="block text-sm text-muted-foreground">
                      {quantity(item.quantity, item.unit)}
                    </span>
                  </td>
                  {quoted.map((vendor) => {
                    const line = price(vendor.quotation, item.id);
                    return (
                      <td key={vendor.vendor_id} className="amount">
                        {line && money(line.amount_minor)}
                        {line && (
                          <span className="block text-sm text-muted-foreground">
                            {t("{unit_price_minor} each", {
                              unit_price_minor: money(line.unit_price_minor),
                            })}
                          </span>
                        )}
                      </td>
                    );
                  })}
                </tr>
              ))}
              <tr>
                <td>{t("Everything else")}</td>
                {quoted.map((vendor) => (
                  <td key={vendor.vendor_id} className="amount">
                    {money(vendor.quotation.other_minor)}
                  </td>
                ))}
              </tr>
              <tr className="text-lg font-semibold [&_td]:border-t-2 [&_td]:border-foreground">
                <td>{t("In all")}</td>
                {quoted.map((vendor) => (
                  <td key={vendor.vendor_id} className="amount">
                    {money(vendor.quotation.total_minor)}
                  </td>
                ))}
              </tr>
              <tr>
                <td>{t("Delivery")}</td>
                {quoted.map((vendor) => (
                  <td key={vendor.vendor_id} className="text-right">
                    {vendor.quotation.delivery_days === null
                      ? t("Not said")
                      : vendor.quotation.delivery_days === 1
                        ? t("In 1 day")
                        : t("In {delivery_days} days", {
                            delivery_days: vendor.quotation.delivery_days,
                          })}
                    {vendor.quotation.valid_until && (
                      <span className="block text-sm text-muted-foreground">
                        {t("Price holds until {valid_until}", {
                          valid_until: formatDay(vendor.quotation.valid_until),
                        })}
                      </span>
                    )}
                    {vendor.quotation.terms && (
                      <span className="block text-sm">{vendor.quotation.terms}</span>
                    )}
                    {!vendor.quotation.by_vendor && (
                      <span className="block text-sm text-muted-foreground">
                        {t("Entered here from paper")}
                      </span>
                    )}
                    {vendor.quotation.has_file && (
                      <OpenFile
                        words={t("Download")}
                        about={t("quotation of {vendor_name}", { vendor_name: vendor.vendor_name })}
                        read={() =>
                          call(
                            api.GET("/quotations/{quotationId}/file", {
                              params: { path: { quotationId: vendor.quotation.id } },
                            }),
                          )
                        }
                      />
                    )}
                  </td>
                ))}
              </tr>
            </tbody>
          </table>
        </div>
      </Panel>
      {others.length > 0 && (
        <p className="mt-2 text-sm text-muted-foreground">
          {t("No price from {value}.", {
            value: others.map((vendor) => vendor.vendor_name).join(", "),
          })}
        </p>
      )}
    </>
  );
}

function InviteMore({
  request,
  comparison,
  onClose,
  onDone,
}: {
  request: Requisition;
  comparison: QuotationComparison;
  onClose: () => void;
  onDone: Finish;
}) {
  const options = useOptions(request.book_id);
  if (!options.data) return null;
  const asked = comparison.vendors.map((vendor) => vendor.vendor_id);
  const others = options.data.vendors.filter((vendor) => !asked.includes(vendor.id));
  return (
    <FormDialog
      title={t("Ask more vendors")}
      schema={z.object({
        vendor_ids: z.array(z.string()).min(1, t("Choose at least one vendor.")),
      })}
      defaults={{ vendor_ids: [] }}
      save={t("Ask them")}
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/quotation-requests/{quotationRequestId}/invitations", {
            params: { path: { quotationRequestId: comparison.id } },
            body,
          }),
        );
        await onDone(t("The vendors were asked."));
      }}
    >
      {(form) => (
        <Checks
          form={form}
          name="vendor_ids"
          label={t("Whom to ask")}
          hint={
            others.length === 0
              ? t("All approved vendors were asked already.")
              : t("They have until {closes_at} as well.", {
                  closes_at: formatDateTime(comparison.closes_at),
                })
          }
          options={others.map((vendor) => [vendor.id, vendor.name])}
        />
      )}
    </FormDialog>
  );
}

/** The fields that a quotation has besides its prices. */
export const quotationForm = (currency: string) => ({
  ...pricesForm(currency),
  delivery_days: z
    .string()
    .trim()
    .regex(/^\d{0,3}$/, t("Enter a number of days."))
    .transform((value) => (value ? Number(value) : null)),
  valid_until: optionalDay,
  terms: optionalText(2000),
});

function EnterPrice({
  request,
  vendors,
  id,
  onClose,
  onDone,
}: {
  request: Requisition;
  vendors: InvitedVendor[];
  id: string;
  onClose: () => void;
  onDone: Finish;
}) {
  return (
    <FormDialog
      title={t("Enter a price from paper")}
      schema={z.object({
        vendor_id: chosen(t("Choose a vendor.")),
        ...quotationForm(request.currency),
      })}
      defaults={{
        vendor_id: vendors.length === 1 ? vendors[0]!.vendor_id : "",
        ...noPrices(request.items),
        delivery_days: "",
        valid_until: "",
        terms: "",
      }}
      save={t("Save price")}
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/quotation-requests/{quotationRequestId}/quotations", {
            params: { path: { quotationRequestId: id } },
            body,
          }),
        );
        await onDone(
          t("The price was saved. Add the paper as a file, so that others can check it."),
        );
      }}
    >
      {(form) => (
        <>
          <Select
            form={form}
            name="vendor_id"
            label={t("Vendor")}
            empty={t("Choose one")}
            options={vendors.map((vendor) => [vendor.vendor_id, vendor.vendor_name])}
          />
          <Prices form={form} items={request.items} currency={request.currency} />
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Input
              form={form}
              name="delivery_days"
              inputMode="numeric"
              label={t("Days to deliver (optional)")}
            />
            <Input
              form={form}
              name="valid_until"
              type="date"
              label={t("Price holds until (optional)")}
            />
          </div>
          <TextArea form={form} name="terms" label={t("Conditions (optional)")} rows={2} />
        </>
      )}
    </FormDialog>
  );
}
