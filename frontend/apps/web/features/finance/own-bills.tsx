"use client";

import { useQuery } from "@tanstack/react-query";
import { useState } from "react";

import { Badge, Button, Empty, Loaded, Notice, Panel, Prose, Section } from "@/components/ui";
import { isToken, useFragment } from "@/features/visitors/fragment";
import { api, call } from "@/lib/api/client";
import { formatDate, formatDay, formatMoney } from "@/lib/format";
import { t } from "@/lib/language";

import { payerBillStatus } from "./payer-status";
import { Amounts, PrintButton, Sheet } from "./sheet";
import { paidBy } from "./words";

/** What a shop or another payer opens with the link that the office sent. It needs no login. */
export function OwnBills() {
  const token = useFragment();
  if (token === null) return null;
  if (!isToken(token)) {
    return <Notice tone="error">{t("This link is not complete. Ask for it again.")}</Notice>;
  }
  return <List key={token} token={token} />;
}

function List({ token }: { token: string }) {
  const [bill, setBill] = useState<string>();
  const query = useQuery({
    queryKey: ["own-bills", token],
    retry: false,
    staleTime: 0,
    queryFn: async () => (await call(api.POST("/bill-links/look", { body: { token } }))).data,
  });
  if (bill) return <OneBill token={token} id={bill} onBack={() => setBill(undefined)} />;
  return (
    <Loaded query={query}>
      {({ society_name, payer, currency, expires_at, open_minor, bills, payment_details }) => (
        <div className="space-y-8">
          <div className="space-y-2">
            <h1>{t("Bills for {name}", { name: payer })}</h1>
            <p>{society_name}</p>
            <p className="text-lg font-semibold">
              {open_minor > 0
                ? t("{amount} is not paid yet.", { amount: formatMoney(open_minor, currency) })
                : t("Everything is paid.")}
            </p>
          </div>
          <Panel>
            {bills.length === 0 ? (
              <Empty>{t("There is no bill yet.")}</Empty>
            ) : (
              <ul className="divide-y divide-border">
                {bills.map((row) => {
                  const [words, attention] = payerBillStatus(row);
                  return (
                    <li
                      key={row.id}
                      className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3"
                    >
                      <div className="min-w-0">
                        <p className="flex flex-wrap items-center gap-x-3">
                          <span className="font-semibold">{row.title}</span>
                          <Badge attention={attention}>{words}</Badge>
                        </p>
                        <p className="text-sm text-muted-foreground">
                          {t("Bill {label}, pay by {due_on}", {
                            label: row.label,
                            due_on: formatDay(row.due_on),
                          })}
                        </p>
                      </div>
                      <div className="flex items-center gap-4">
                        <span className="font-semibold tabular-nums">
                          {formatMoney(row.total_minor - row.credited_minor, currency)}
                        </span>
                        <Button onClick={() => setBill(row.id)}>
                          {t("Open")}
                          <span className="sr-only">
                            {" "}
                            {t("Bill {label}", { label: row.label })}
                          </span>
                        </Button>
                      </div>
                    </li>
                  );
                })}
              </ul>
            )}
          </Panel>
          {payment_details && (
            <Section title={t("How to pay")}>
              <Prose>{payment_details}</Prose>
            </Section>
          )}
          <p className="text-sm text-muted-foreground">
            {t(
              "This link works until {date}. Whoever has it can see these bills, so do not pass it on.",
              { date: formatDate(expires_at) },
            )}
          </p>
        </div>
      )}
    </Loaded>
  );
}

function OneBill({ token, id, onBack }: { token: string; id: string; onBack: () => void }) {
  const query = useQuery({
    queryKey: ["own-bills", token, id],
    retry: false,
    queryFn: async () =>
      (await call(api.POST("/bill-links/bill", { body: { token, bill_id: id } }))).data,
  });
  return (
    <>
      <div className="mb-6 flex flex-wrap items-center justify-between gap-3 print:hidden">
        <Button onClick={onBack}>{t("All bills")}</Button>
        <PrintButton />
      </div>
      <Loaded query={query}>
        {(bill) => {
          const amount = (minor: number) => formatMoney(minor, bill.currency);
          return (
            <Sheet
              issuer={bill.issuer}
              name={t("Bill {label}", { label: bill.label })}
              badge={payerBillStatus(bill)}
              facts={[
                [t("For"), bill.title],
                [t("To"), bill.bill_to],
                ...(bill.address ? [[t("Address"), bill.address] as [string, string]] : []),
                ...(bill.tax_number
                  ? [[t("Your tax number"), bill.tax_number] as [string, string]]
                  : []),
                [t("Date"), formatDay(bill.issue_on)],
                [t("Pay by"), formatDay(bill.due_on)],
              ]}
            >
              <Amounts
                rows={[
                  ...bill.lines.map((line) => ({
                    label: line.description,
                    amount: amount(line.amount_minor),
                  })),
                  { label: t("Total"), amount: amount(bill.total_minor), strong: true as const },
                  ...bill.reductions.map((reduction) => ({
                    label: (
                      <>
                        {t("Taken off on {day}", { day: formatDate(reduction.decided_at) })}
                        <span className="block text-sm text-muted-foreground">
                          {reduction.reason}
                        </span>
                      </>
                    ),
                    amount: amount(-reduction.amount_minor),
                  })),
                  ...bill.payments.map((payment) => ({
                    label: t("Paid by {value} on {received_on}", {
                      value: paidBy(payment.method),
                      received_on: formatDay(payment.received_on),
                    }),
                    amount: amount(-payment.amount_minor),
                  })),
                  ...(bill.status === "published"
                    ? [
                        {
                          label: t("Left to pay"),
                          amount: amount(bill.open_minor),
                          strong: true as const,
                        },
                      ]
                    : []),
                ]}
              />
              {bill.status === "cancelled" ? (
                <p className="mt-6">{t("This bill was cancelled. There is nothing to pay.")}</p>
              ) : (
                bill.payment_details &&
                bill.open_minor > 0 && (
                  <div className="mt-8">
                    <p className="font-semibold">{t("How to pay")}</p>
                    <Prose>{bill.payment_details}</Prose>
                  </div>
                )
              )}
            </Sheet>
          );
        }}
      </Loaded>
    </>
  );
}
