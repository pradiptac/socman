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
                {staff ? i.customer_name : "Plan and invoices"}
              </Link>
              <div className="flex flex-wrap gap-3">
                {staff && can("platform.billing.manage") && !i.cancelled && (
                  <Button onClick={() => show({ name: "cancel" })}>Cancel this invoice</Button>
                )}
                <PrintButton />
              </div>
            </div>
            <div className="print:hidden">
              <Done message={done} />
              {staff && i.cancelled && (
                <div className="mb-6">
                  <Notice>
                    Cancelled: {i.cancel_reason}{" "}
                    {i.replaced ? "Another was sent in its place." : "The customer was let off."}
                  </Notice>
                </div>
              )}
            </div>
            <Sheet
              issuer={{ name: i.seller_name, address: i.seller_address }}
              name={`Invoice ${i.number}`}
              badge={invoiceStatus(i, today())}
              facts={[
                ["To", i.payer_name],
                ...(i.payer_name !== i.customer_name
                  ? ([["For your customer", i.customer_name]] as [string, string][])
                  : []),
                ["Plan", planAndTerm(i.plan_name, i.term)],
                ["For", invoiceKinds[i.kind]],
                ["From", `${formatDay(i.covers_from)} to ${formatDay(i.covers_until)}`],
                ["Date", formatDay(i.issued_on)],
                ["Pay by", formatDay(i.due_on)],
              ]}
            >
              <Amounts
                rows={[
                  ...i.lines.map((line) => ({
                    label: (
                      <>
                        <span className="font-medium">{line.society_name}</span>
                        <span className="block text-sm text-muted-foreground">
                          {line.units} {line.units === 1 ? "unit" : "units"} on{" "}
                          {formatDay(line.counted_on)} at {money(line.unit_minor)}
                          {line.units * line.unit_minor < line.minimum_minor &&
                            `, at least ${money(line.minimum_minor)}`}
                          {line.billed_minor > 0 &&
                            `, less ${money(line.billed_minor)} that is billed already`}
                          : {money(line.monthly_minor)} a month for {duration(line)}
                        </span>
                      </>
                    ),
                    amount: money(line.amount_minor),
                  })),
                  { label: "Total", amount: money(i.total_minor), strong: true },
                  ...i.payments.map((p) => ({
                    label: `Transfer ${p.reference}, received on ${formatDay(p.received_on)}`,
                    amount: money(-p.amount_minor),
                  })),
                  ...(i.cancelled
                    ? []
                    : [
                        {
                          label: "Left to pay",
                          amount: money(i.open_minor),
                          strong: true as const,
                        },
                      ]),
                ]}
              />
              {i.cancelled ? (
                <p className="mt-6">This invoice was cancelled. There is nothing to pay.</p>
              ) : (
                i.open_minor > 0 && (
                  <div className="mt-8">
                    <h2 className="mb-1 text-lg">How to pay</h2>
                    <Prose>{i.how_to_pay}</Prose>
                    <p className="mt-2">Give {i.number} as the reference of your transfer.</p>
                  </div>
                )
              )}
            </Sheet>
            {open?.name === "cancel" && (
              <FormDialog
                title={`Cancel invoice ${i.number}?`}
                schema={cancelling}
                defaults={{ reason: "", then: "replace" }}
                save="Cancel invoice"
                tone="danger"
                onClose={close}
                onSave={async ({ reason, then }) => {
                  await call(
                    api.POST("/platform/invoices/{invoiceId}/cancel", {
                      ...path,
                      body: { reason, replace: then === "replace" },
                    }),
                  );
                  await finish("The invoice was cancelled.");
                }}
              >
                {(form) => (
                  <>
                    <Select
                      form={form}
                      name="then"
                      label="What happens then"
                      hint="What was already paid for it is used for the customer’s other invoices."
                      options={[
                        ["replace", "Send another one with the units of today"],
                        ["free", "Let the customer off for this time"],
                      ]}
                    />
                    <TextArea form={form} name="reason" label="Reason" rows={3} />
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
      <PageHeader title="Invoices" intro="What customers were asked to pay, newest first." />
      <label className="mb-4 flex min-h-11 w-fit items-center gap-3 font-medium">
        <input
          type="checkbox"
          className="size-5 accent-primary"
          checked={open}
          onChange={(event) => setOpen(event.target.checked)}
        />
        Only those that are not fully paid
      </label>
      <Loaded query={invoices}>
        {(rows) => (
          <Panel>
            <InvoiceTable rows={rows} customers href={(id) => `/invoices/${id}`} />
            <LoadMore query={invoices} words="Show earlier invoices" />
          </Panel>
        )}
      </Loaded>
    </>
  );
}
