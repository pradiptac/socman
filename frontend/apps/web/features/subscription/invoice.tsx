"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { z } from "zod";

import { Done, FormDialog, Select, TextArea } from "@/components/forms";
import { Button, Loaded, LoadMore, Notice, PageHeader, Panel, Prose } from "@/components/ui";
import { Amounts, PrintButton, Sheet } from "@/features/finance/sheet";
import { api, call } from "@/lib/api/client";
import { formatDay, formatMoney, today } from "@/lib/format";
import { text } from "@/lib/forms";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";
import { useState } from "react";

import { InvoiceTable } from "./view";
import { duration, invoiceKinds, invoiceStatus, planAndTerm } from "./words";

const cancelling = z.object({ reason: text(500), then: z.enum(["replace", "free"]) });

/** An invoice of ours, as the customer gets it. Platform staff can also cancel it. */
export function InvoiceDetails({ id, staff = false }: { id: string; staff?: boolean }) {
  const { can } = useCurrent();
  const path = { params: { path: { invoiceId: id } } };
  const query = useQuery({
    queryKey: ["platform-invoice", id],
    queryFn: async () =>
      (
        await call(
          staff
            ? api.GET("/platform/invoices/{invoiceId}", path)
            : api.GET("/subscription-invoices/{invoiceId}", path),
        )
      ).data,
  });
  const { open, done, show, close, finish } = useDialogs<{ name: "cancel" }>();
  return (
    <Loaded query={query}>
      {(i) => {
        const money = (minor: number) => formatMoney(minor, i.currency);
        return (
          <>
            <div className="mb-6 flex flex-wrap items-center justify-between gap-x-6 gap-y-3 print:hidden">
              <Link href={staff ? `/accounts/${i.customer_id}` : "/plan"} className="link">
                {staff ? i.customer_name : t("Plan and invoices")}
              </Link>
              <div className="flex flex-wrap gap-3">
                {staff && can("platform.billing.manage") && !i.cancelled && (
                  <Button onClick={() => show({ name: "cancel" })}>
                    {t("Cancel this invoice")}
                  </Button>
                )}
                <PrintButton />
              </div>
            </div>
            <div className="print:hidden">
              <Done message={done} />
              {staff && i.cancelled && (
                <div className="mb-6">
                  <Notice>
                    {t("Cancelled: {cancel_reason} {value}", {
                      cancel_reason: i.cancel_reason,
                      value: i.replaced
                        ? t("Another was sent in its place.")
                        : t("The customer was let off."),
                    })}
                  </Notice>
                </div>
              )}
            </div>
            <Sheet
              issuer={{ name: i.seller_name, address: i.seller_address }}
              name={t("Invoice {number}", { number: i.number })}
              badge={invoiceStatus(i, today())}
              facts={[
                [t("To"), i.payer_name],
                ...(i.payer_name !== i.customer_name
                  ? ([[t("For your customer"), i.customer_name]] as [string, string][])
                  : []),
                [t("Plan"), planAndTerm(i.plan_name, i.term)],
                [t("For"), invoiceKinds[i.kind]],
                [
                  t("From"),
                  t("{covers_from} to {covers_until}", {
                    covers_from: formatDay(i.covers_from),
                    covers_until: formatDay(i.covers_until),
                  }),
                ],
                [t("Date"), formatDay(i.issued_on)],
                [t("Pay by"), formatDay(i.due_on)],
              ]}
            >
              <Amounts
                rows={[
                  ...i.lines.map((line) => ({
                    label: (
                      <>
                        <span className="font-medium">{line.society_name}</span>
                        <span className="block text-sm text-muted-foreground">
                          {t(
                            "{units} {value} on {counted_on} at {unit_minor}{units2}{billed_minor}: {monthly_minor} a month for {value2}",
                            {
                              units: line.units,
                              value: line.units === 1 ? t("unit") : t("units"),
                              counted_on: formatDay(line.counted_on),
                              unit_minor: money(line.unit_minor),
                              units2:
                                line.units * line.unit_minor < line.minimum_minor &&
                                t(", at least {minimum_minor}", {
                                  minimum_minor: money(line.minimum_minor),
                                }),
                              billed_minor:
                                line.billed_minor > 0 &&
                                t(", less {billed_minor} that is billed already", {
                                  billed_minor: money(line.billed_minor),
                                }),
                              monthly_minor: money(line.monthly_minor),
                              value2: duration(line),
                            },
                          )}
                        </span>
                      </>
                    ),
                    amount: money(line.amount_minor),
                  })),
                  { label: t("Total"), amount: money(i.total_minor), strong: true },
                  ...i.payments.map((p) => ({
                    label: t("Transfer {reference}, received on {received_on}", {
                      reference: p.reference,
                      received_on: formatDay(p.received_on),
                    }),
                    amount: money(-p.amount_minor),
                  })),
                  ...(i.cancelled
                    ? []
                    : [
                        {
                          label: t("Left to pay"),
                          amount: money(i.open_minor),
                          strong: true as const,
                        },
                      ]),
                ]}
              />
              {i.cancelled ? (
                <p className="mt-6">{t("This invoice was cancelled. There is nothing to pay.")}</p>
              ) : (
                i.open_minor > 0 && (
                  <div className="mt-8">
                    <h2 className="mb-1 text-lg">{t("How to pay")}</h2>
                    <Prose>{i.how_to_pay}</Prose>
                    <p className="mt-2">
                      {t("Give {number} as the reference of your transfer.", { number: i.number })}
                    </p>
                  </div>
                )
              )}
            </Sheet>
            {open?.name === "cancel" && (
              <FormDialog
                title={t("Cancel invoice {number}?", { number: i.number })}
                schema={cancelling}
                defaults={{ reason: "", then: "replace" }}
                save={t("Cancel invoice")}
                tone="danger"
                onClose={close}
                onSave={async ({ reason, then }) => {
                  await call(
                    api.POST("/platform/invoices/{invoiceId}/cancel", {
                      ...path,
                      body: { reason, replace: then === "replace" },
                    }),
                  );
                  await finish(t("The invoice was cancelled."));
                }}
              >
                {(form) => (
                  <>
                    <Select
                      form={form}
                      name="then"
                      label={t("What happens then")}
                      hint={t(
                        "What was already paid for it is used for the customer’s other invoices.",
                      )}
                      options={[
                        ["replace", t("Send another one with the units of today")],
                        ["free", t("Let the customer off for this time")],
                      ]}
                    />
                    <TextArea form={form} name="reason" label={t("Reason")} rows={3} />
                  </>
                )}
              </FormDialog>
            )}
          </>
        );
      }}
    </Loaded>
  );
}

/** Every invoice to every customer. */
export function AllInvoices() {
  const [open, setOpen] = useState(true);
  const invoices = usePages(["platform-invoices", open], (cursor) =>
    call(
      api.GET("/platform/invoices", {
        params: { query: { cursor, open: open || undefined } },
      }),
    ),
  );
  return (
    <>
      <PageHeader
        title={t("Invoices")}
        intro={t("What customers were asked to pay, newest first.")}
      />
      <label className="mb-4 flex min-h-11 w-fit items-center gap-3 font-medium">
        <input
          type="checkbox"
          className="size-5 accent-primary"
          checked={open}
          onChange={(event) => setOpen(event.target.checked)}
        />
        {t("Only those that are not fully paid")}
      </label>
      <Loaded query={invoices}>
        {(rows) => (
          <Panel>
            <InvoiceTable rows={rows} customers href={(id) => `/invoices/${id}`} />
            <LoadMore query={invoices} words={t("Show earlier invoices")} />
          </Panel>
        )}
      </Loaded>
    </>
  );
}
