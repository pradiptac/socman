"use client";

import Link from "next/link";
import { useState } from "react";

import { ActionDialog } from "@/components/forms";
import { Badge, Button, Empty, Facts, Panel, Section } from "@/components/ui";
import type { PlanOffer, Subscription, SubscriptionInvoice, Usage } from "@/lib/api/client";
import { formatDay, formatMoney, formatMonth, formatSize, today } from "@/lib/format";
import { t, tx } from "@/lib/language";

import {
  invoiceStatus,
  listed,
  planAndTerm,
  standing,
  startWords,
  statusNames,
  terms,
} from "./words";

const needsAttention = (status: Subscription["status"]) =>
  status === "grace" || status === "suspended";

export function StatusBadge({ status }: { status: Subscription["status"] }) {
  return <Badge attention={needsAttention(status)}>{statusNames[status]}</Badge>;
}

/** How an account stands, for whoever may see it. */
export function Standing({ of: s }: { of: Subscription }) {
  return (
    <Panel className="space-y-5 p-6">
      <div className="space-y-2">
        <div className="flex flex-wrap items-center gap-3">
          <p className="text-xl font-semibold">
            {s.plan_name ? planAndTerm(s.plan_name, s.term) : statusNames[s.status]}
          </p>
          {s.plan_name && <StatusBadge status={s.status} />}
        </div>
        <p className="max-w-prose">{standing(s)}</p>
      </div>
      <Facts
        items={[
          [t("Units at the last count"), String(s.units)],
          ...(s.may_choose && s.plan_name
            ? ([[t("Still to pay"), formatMoney(s.open_minor, s.currency)]] as [string, string][])
            : []),
          ...(s.reseller_name ? ([[t("Sold by"), s.reseller_name]] as [string, string][]) : []),
        ]}
      />
    </Panel>
  );
}

const accessWords = {
  get full() {
    return t("Yes");
  },
  get read() {
    return t("Only to read");
  },
  get none() {
    return t("No");
  },
};

export function Parts({ of: s }: { of: Subscription }) {
  return (
    <Section title={t("What the account can use")}>
      <Panel>
        <ul className="divide-y divide-border">
          {s.parts.map((part) => (
            <li key={part.code} className="flex items-start justify-between gap-6 px-4 py-3">
              <div>
                <p className={part.access === "none" ? "text-muted-foreground" : "font-medium"}>
                  {part.name}
                </p>
                <p className="text-sm text-muted-foreground">{part.description}</p>
              </div>
              <Badge attention={part.access === "read"}>{accessWords[part.access]}</Badge>
            </li>
          ))}
        </ul>
      </Panel>
    </Section>
  );
}

/** The plans beside each other. `onChoose` sends the choice; without it they are only shown. */
export function Offers({
  of: s,
  onChoose,
}: {
  of: Subscription;
  onChoose?: (offer: PlanOffer) => Promise<unknown>;
}) {
  const [term, setTerm] = useState<PlanOffer["term"]>(s.next_term ?? s.term ?? "monthly");
  const [asked, setAsked] = useState<PlanOffer>();
  if (!s.may_choose) return null;
  const money = (minor: number) => formatMoney(minor, s.currency);
  const offers = s.offers.filter((offer) => offer.term === term);
  return (
    <Section
      title={t("Plans")}
      action={
        s.offers.length > 0 && (
          <fieldset className="flex gap-4">
            <legend className="sr-only">{t("How often you pay")}</legend>
            {(["monthly", "yearly"] as const).map((t) => (
              <label key={t} className="flex min-h-11 items-center gap-2 font-medium">
                <input
                  type="radio"
                  name="term"
                  className="size-5 accent-primary"
                  checked={term === t}
                  onChange={() => setTerm(t)}
                />
                {terms[t]}
              </label>
            ))}
          </fieldset>
        )
      }
    >
      {offers.length === 0 ? (
        <Panel>
          <Empty>
            {s.offers.length === 0
              ? t(
                  "There are no prices in {currency} yet. Until there are, nothing can be chosen.",
                  { currency: s.currency },
                )
              : t("No plan can be paid this way.")}
          </Empty>
        </Panel>
      ) : (
        <Panel className="overflow-hidden">
          <ul className="grid divide-border max-md:divide-y md:auto-cols-fr md:grid-flow-col md:divide-x">
            {offers.map((offer) => (
              <li
                key={offer.plan_id}
                className={`flex flex-col gap-4 border-t-4 p-5 ${offer.current ? "border-t-accent" : "border-t-transparent"}`}
              >
                <div>
                  <h3 className="text-lg font-semibold">{offer.name}</h3>
                  <p className="text-sm text-muted-foreground">{offer.description}</p>
                </div>
                <div>
                  <p>
                    {tx(
                      "<1>{unit_minor}</1> for a unit each month",
                      { unit_minor: money(offer.unit_minor) },
                      { 1: (inner) => <span className="text-xl font-semibold">{inner}</span> },
                    )}
                  </p>
                  {offer.minimum_minor > 0 && (
                    <p className="text-sm text-muted-foreground">
                      {t("At least {minimum_minor} for a society", {
                        minimum_minor: money(offer.minimum_minor),
                      })}
                    </p>
                  )}
                </div>
                <ul className="list-inside list-disc text-sm">
                  {offer.parts.map((part) => (
                    <li key={part}>{part}</li>
                  ))}
                </ul>
                <div className="mt-auto space-y-3">
                  {s.units > 0 && (
                    <p className="text-sm">
                      {tx(
                        "With your units: <1>{monthly_minor}</1> a month{term}",
                        {
                          monthly_minor: money(offer.monthly_minor),
                          term:
                            term === "yearly" &&
                            t(", {monthly_minor} a year", {
                              monthly_minor: money(offer.monthly_minor * 12),
                            }),
                        },
                        { 1: (inner) => <strong className="font-semibold">{inner}</strong> },
                      )}
                    </p>
                  )}
                  {offer.next ? (
                    <Badge>{t("Starts next")}</Badge>
                  ) : offer.current && !s.next_plan_name ? (
                    <Badge>{t("Your plan")}</Badge>
                  ) : (
                    onChoose && (
                      <Button onClick={() => setAsked(offer)}>
                        {offer.current ? t("Stay with") : t("Choose")} {offer.name}
                      </Button>
                    )
                  )}
                </div>
              </li>
            ))}
          </ul>
        </Panel>
      )}
      {asked && onChoose && (
        <ActionDialog
          title={`${asked.current ? t("Stay with") : t("Choose")} ${asked.name}?`}
          confirm={asked.current ? t("Stay with it") : t("Choose it")}
          tone="primary"
          onClose={() => setAsked(undefined)}
          onSave={async () => {
            await onChoose(asked);
            setAsked(undefined);
          }}
        >
          <p>
            {asked.current
              ? t("The change that was planned for the next period is taken back.")
              : startWords(asked.starts, !!s.plan_name)}
          </p>
          {!asked.current && s.units > 0 && (
            <p>
              {t("With the units of today it costs {monthly_minor} a month{term}.", {
                monthly_minor: money(asked.monthly_minor),
                term:
                  asked.term === "yearly" &&
                  t(", paid for twelve months at once: {monthly_minor}", {
                    monthly_minor: money(asked.monthly_minor * 12),
                  }),
              })}
            </p>
          )}
          {!asked.current && asked.loses.length > 0 && (
            <p>
              {t("Then {value} can no longer be used. What was entered there can still be read.", {
                value: listed(asked.loses),
              })}
            </p>
          )}
        </ActionDialog>
      )}
    </Section>
  );
}

export function UsageView({ of: usage }: { of: Usage }) {
  return (
    <Section title={t("Usage")}>
      <Panel>
        {usage.societies.length === 0 ? (
          <Empty>{t("Nothing was counted yet. Units are counted once a day.")}</Empty>
        ) : (
          <table className="table">
            <thead>
              <tr>
                <th scope="col">{t("Society")}</th>
                <th scope="col" className="amount">
                  {t("Units")}
                </th>
                <th scope="col" className="amount">
                  {t("Files")}
                </th>
                <th scope="col">{t("Counted on")}</th>
              </tr>
            </thead>
            <tbody>
              {usage.societies.map((s) => (
                <tr key={s.society_id}>
                  <td className="font-semibold">{s.society_name}</td>
                  <td data-label={t("Units")} className="amount">
                    {s.units}
                  </td>
                  <td data-label={t("Files")} className="amount">
                    {formatSize(s.stored_bytes)}
                  </td>
                  <td data-label={t("Counted on")}>{formatDay(s.counted_on)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Panel>
      {usage.months.length > 1 && (
        <Panel className="mt-4">
          <table className="table">
            <caption className="px-4 pt-3 text-left text-sm text-muted-foreground">
              {t("The most units on any day of a month")}
            </caption>
            <thead>
              <tr>
                <th scope="col">{t("Month")}</th>
                <th scope="col" className="amount">
                  {t("Units")}
                </th>
                <th scope="col" className="amount">
                  {t("Files")}
                </th>
              </tr>
            </thead>
            <tbody>
              {usage.months.map((m) => (
                <tr key={m.month}>
                  <td>{formatMonth(m.month)}</td>
                  <td data-label={t("Units")} className="amount">
                    {m.units}
                  </td>
                  <td data-label={t("Files")} className="amount">
                    {formatSize(m.stored_bytes)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </Panel>
      )}
    </Section>
  );
}

export function InvoiceTable({
  rows,
  href,
  customers = false,
}: {
  rows: SubscriptionInvoice[];
  href: (id: string) => string;
  /** Whether the list is about several customers. */
  customers?: boolean;
}) {
  if (rows.length === 0) return <Empty>{t("There are no invoices.")}</Empty>;
  return (
    <table className="table">
      <thead>
        <tr>
          <th scope="col">{t("Invoice")}</th>
          {customers && <th scope="col">{t("Customer")}</th>}
          <th scope="col">{t("For")}</th>
          <th scope="col">{t("Pay by")}</th>
          <th scope="col" className="amount">
            {t("Amount")}
          </th>
          <th scope="col">{t("State")}</th>
        </tr>
      </thead>
      <tbody>
        {rows.map((i) => {
          const [words, attention] = invoiceStatus(i, today());
          return (
            <tr key={i.id}>
              <td>
                <Link href={href(i.id)} className="link">
                  {i.number}
                </Link>
              </td>
              {customers && (
                <td data-label={t("Customer")}>
                  {i.customer_name}
                  {i.payer_name !== i.customer_name && (
                    <p className="text-sm text-muted-foreground">
                      {t("Paid by {payer_name}", { payer_name: i.payer_name })}
                    </p>
                  )}
                </td>
              )}
              <td data-label={t("For")}>
                {i.plan_name}
                <p className="text-sm text-muted-foreground">
                  {t("{covers_from} to {covers_until}", {
                    covers_from: formatDay(i.covers_from),
                    covers_until: formatDay(i.covers_until),
                  })}
                </p>
              </td>
              <td data-label={t("Pay by")}>{formatDay(i.due_on)}</td>
              <td data-label={t("Amount")} className="amount">
                {formatMoney(i.total_minor, i.currency)}
              </td>
              <td data-label={t("State")}>
                <Badge attention={attention}>{words}</Badge>
              </td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}
