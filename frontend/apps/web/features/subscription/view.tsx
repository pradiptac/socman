"use client";

import Link from "next/link";
import { useState } from "react";

import { ActionDialog } from "@/components/forms";
import { Badge, Button, Empty, Facts, Panel, Section } from "@/components/ui";
import type { PlanOffer, Subscription, SubscriptionInvoice, Usage } from "@/lib/api/client";
import { formatDay, formatMoney, formatMonth, formatSize, today } from "@/lib/format";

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
          ["Units at the last count", String(s.units)],
          ...(s.may_choose && s.plan_name
            ? ([["Still to pay", formatMoney(s.open_minor, s.currency)]] as [string, string][])
            : []),
          ...(s.reseller_name ? ([["Sold by", s.reseller_name]] as [string, string][]) : []),
        ]}
      />
    </Panel>
  );
}

const accessWords = { full: "Yes", read: "Only to read", none: "No" };

export function Parts({ of: s }: { of: Subscription }) {
  return (
    <Section title="What the account can use">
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
      title="Plans"
      action={
        s.offers.length > 0 && (
          <fieldset className="flex gap-4">
            <legend className="sr-only">How often you pay</legend>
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
              ? `There are no prices in ${s.currency} yet. Until there are, nothing can be chosen.`
              : "No plan can be paid this way."}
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
                    <span className="text-xl font-semibold">{money(offer.unit_minor)}</span> for a
                    unit each month
                  </p>
                  {offer.minimum_minor > 0 && (
                    <p className="text-sm text-muted-foreground">
                      At least {money(offer.minimum_minor)} for a society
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
                      With your units:{" "}
                      <strong className="font-semibold">{money(offer.monthly_minor)}</strong> a
                      month
                      {term === "yearly" && `, ${money(offer.monthly_minor * 12)} a year`}
                    </p>
                  )}
                  {offer.next ? (
                    <Badge>Starts next</Badge>
                  ) : offer.current && !s.next_plan_name ? (
                    <Badge>Your plan</Badge>
                  ) : (
                    onChoose && (
                      <Button onClick={() => setAsked(offer)}>
                        {offer.current ? "Stay with" : "Choose"} {offer.name}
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
          title={`${asked.current ? "Stay with" : "Choose"} ${asked.name}?`}
          confirm={asked.current ? "Stay with it" : "Choose it"}
          tone="primary"
          onClose={() => setAsked(undefined)}
          onSave={async () => {
            await onChoose(asked);
            setAsked(undefined);
          }}
        >
          <p>
            {asked.current
              ? "The change that was planned for the next period is taken back."
              : startWords(asked.starts, !!s.plan_name)}
          </p>
          {!asked.current && s.units > 0 && (
            <p>
              With the units of today it costs {money(asked.monthly_minor)} a month
              {asked.term === "yearly" &&
                `, paid for twelve months at once: ${money(asked.monthly_minor * 12)}`}
              .
            </p>
          )}
          {!asked.current && asked.loses.length > 0 && (
            <p>
              Then {listed(asked.loses)} can no longer be used. What was entered there can still be
              read.
            </p>
          )}
        </ActionDialog>
      )}
    </Section>
  );
}

export function UsageView({ of: usage }: { of: Usage }) {
  return (
    <Section title="Usage">
      <Panel>
        {usage.societies.length === 0 ? (
          <Empty>Nothing was counted yet. Units are counted once a day.</Empty>
        ) : (
          <table className="table">
            <thead>
              <tr>
                <th scope="col">Society</th>
                <th scope="col" className="amount">
                  Units
                </th>
                <th scope="col" className="amount">
                  Files
                </th>
                <th scope="col">Counted on</th>
              </tr>
            </thead>
            <tbody>
              {usage.societies.map((s) => (
                <tr key={s.society_id}>
                  <td className="font-semibold">{s.society_name}</td>
                  <td data-label="Units" className="amount">
                    {s.units}
                  </td>
                  <td data-label="Files" className="amount">
                    {formatSize(s.stored_bytes)}
                  </td>
                  <td data-label="Counted on">{formatDay(s.counted_on)}</td>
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
              The most units on any day of a month
            </caption>
            <thead>
              <tr>
                <th scope="col">Month</th>
                <th scope="col" className="amount">
                  Units
                </th>
                <th scope="col" className="amount">
                  Files
                </th>
              </tr>
            </thead>
            <tbody>
              {usage.months.map((m) => (
                <tr key={m.month}>
                  <td>{formatMonth(m.month)}</td>
                  <td data-label="Units" className="amount">
                    {m.units}
                  </td>
                  <td data-label="Files" className="amount">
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
  if (rows.length === 0) return <Empty>There are no invoices.</Empty>;
  return (
    <table className="table">
      <thead>
        <tr>
          <th scope="col">Invoice</th>
          {customers && <th scope="col">Customer</th>}
          <th scope="col">For</th>
          <th scope="col">Pay by</th>
          <th scope="col" className="amount">
            Amount
          </th>
          <th scope="col">State</th>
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
                <td data-label="Customer">
                  {i.customer_name}
                  {i.payer_name !== i.customer_name && (
                    <p className="text-sm text-muted-foreground">Paid by {i.payer_name}</p>
                  )}
                </td>
              )}
              <td data-label="For">
                {i.plan_name}
                <p className="text-sm text-muted-foreground">
                  {formatDay(i.covers_from)} to {formatDay(i.covers_until)}
                </p>
              </td>
              <td data-label="Pay by">{formatDay(i.due_on)}</td>
              <td data-label="Amount" className="amount">
                {formatMoney(i.total_minor, i.currency)}
              </td>
              <td data-label="State">
                <Badge attention={attention}>{words}</Badge>
              </td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}
