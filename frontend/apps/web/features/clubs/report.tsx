"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import type { ReactNode } from "react";

import { Empty, Facts, Loaded, PageHeader, Panel, Section } from "@/components/ui";
import { PrintButton } from "@/features/finance/sheet";
import { api, call, type Club, type ClubReport } from "@/lib/api/client";
import { formatDay, formatMoney, today } from "@/lib/format";
import { t } from "@/lib/language";

import { InClub } from "./frame";
import { billKinds, eventKinds, states } from "./words";

export function Report({ id }: { id: string }) {
  return <InClub id={id}>{(club) => <Figures club={club} />}</InClub>;
}

function Figures({ club }: { club: Club }) {
  const router = useRouter();
  const path = usePathname();
  const query = useSearchParams();
  const until = query.get("until") ?? today();
  const from = query.get("from") ?? `${today().slice(0, 8)}01`;
  const set = (change: { from?: string; until?: string }) =>
    router.replace(`${path}?${new URLSearchParams({ from, until, ...change })}`, {
      scroll: false,
    });
  const report = useQuery({
    queryKey: ["club-report", club.id, from, until],
    queryFn: async () =>
      (
        await call(
          api.GET("/clubs/{clubId}/report", {
            params: { path: { clubId: club.id }, query: { from, until } },
          }),
        )
      ).data,
  });
  const date = (name: "from" | "until", label: string, value: string) => (
    <label className="flex items-center gap-2">
      {label}
      <input
        type="date"
        className="control w-auto"
        value={value}
        onChange={(event) => event.target.value && set({ [name]: event.target.value })}
      />
    </label>
  );
  return (
    <>
      <PageHeader
        title={t("Report")}
        intro={t("{name}, {from} to {until}", {
          name: club.name,
          from: formatDay(from),
          until: formatDay(until),
        })}
        action={
          <div className="print:hidden">
            <PrintButton />
          </div>
        }
      />
      <div className="mb-8 flex flex-wrap gap-x-6 gap-y-3 print:hidden">
        {date("from", t("From"), from)}
        {date("until", "to", until)}
      </div>
      <Loaded query={report}>{(data) => <Results report={data} club={club} />}</Loaded>
    </>
  );
}

const percent = (part: number, of: number) => (of > 0 ? `${Math.round((part / of) * 100)}%` : "");

function Results({ report, club }: { report: ClubReport; club: Club }) {
  const { income } = report;
  const counted = report.memberships.filter((row) => row.count > 0);
  return (
    <div className="space-y-10">
      <Section title={t("Memberships today")}>
        <Panel className="p-6">
          {counted.length === 0 ? (
            <p className="text-muted-foreground">{t("There are none yet.")}</p>
          ) : (
            <Facts
              items={[
                ...counted.map((row): [string, ReactNode] => [
                  states[row.state],
                  <span key="n" className="text-xl">
                    {row.count}
                  </span>,
                ]),
                [
                  t("With a late bill"),
                  <span key="n" className="text-xl">
                    {report.late}
                  </span>,
                ],
              ]}
            />
          )}
        </Panel>
      </Section>
      {income && (
        <Section title={t("What was billed")}>
          <Table
            empty={t("Nothing was billed in this time.")}
            heads={[t("For"), t("Amount")]}
            rows={[
              ...income.map((row) => [
                billKinds[row.kind],
                formatMoney(row.amount_minor, report.currency),
              ]),
              ...(income.length > 1
                ? [
                    [
                      <strong key="t">{t("Together")}</strong>,
                      <strong key="a">
                        {formatMoney(
                          income.reduce((sum, row) => sum + row.amount_minor, 0),
                          report.currency,
                        )}
                      </strong>,
                    ],
                  ]
                : []),
            ]}
          />
          <p className="mt-2 text-sm text-muted-foreground">
            {t(
              "After what was taken off. Expenses, the trial balance and the statements are in the accounts of the club.",
            )}
          </p>
        </Section>
      )}
      <Section title={t("Facilities")}>
        <Table
          empty={t("There are no facilities yet.")}
          heads={[t("Facility"), t("Bookings"), t("Cancelled"), t("Nobody came"), t("How full")]}
          rows={report.facilities.map((row) => [
            <Link key="n" href={`/clubs/${club.id}/facilities/${row.id}`} className="link">
              {row.name}
            </Link>,
            row.bookings,
            row.cancelled,
            row.missed,
            percent(row.taken, row.offered),
          ])}
        />
        <p className="mt-2 text-sm text-muted-foreground">
          {t(
            "How full compares what was booked with all that could be booked in the present opening hours.",
          )}
        </p>
      </Section>
      <Section title={t("Events and classes")}>
        <Table
          empty={t("There was none in this time.")}
          heads={[t("Name"), t("Times"), t("Places booked"), t("Cancelled"), t("Came")]}
          rows={report.events.map((row) => [
            <span key="n">
              <Link href={`/club-events/${row.id}`} className="link">
                {row.title}
              </Link>
              <span className="block text-sm text-muted-foreground">{eventKinds[row.kind]}</span>
            </span>,
            row.times,
            t("{taken} of {offered}", { taken: row.taken, offered: row.offered }),
            row.cancelled,
            row.arrived,
          ])}
        />
      </Section>
    </div>
  );
}

function Table({ heads, rows, empty }: { heads: string[]; rows: ReactNode[][]; empty: string }) {
  if (rows.length === 0) {
    return (
      <Panel>
        <Empty>{empty}</Empty>
      </Panel>
    );
  }
  return (
    <Panel>
      <table className="table">
        <thead>
          <tr>
            {heads.map((head, i) => (
              <th key={head} scope="col" className={i > 0 ? "amount" : undefined}>
                {head}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row, i) => (
            <tr key={i}>
              {row.map((cell, at) =>
                at === 0 ? (
                  <td key={at}>{cell}</td>
                ) : (
                  <td key={at} data-label={heads[at]} className="amount">
                    {cell}
                  </td>
                ),
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </Panel>
  );
}
