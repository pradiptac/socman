"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";

import { Badge, Empty, Loaded, Panel, Section } from "@/components/ui";
import { AccountGroupRows } from "@/features/finance/group-rows";
import { PrintButton } from "@/features/finance/sheet";
import { api, call, type Meeting, type MeetingPapers } from "@/lib/api/client";
import { formatDateTime, formatDay, formatMoney } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

import { useFolder } from "./folder";

/** The papers of a general meeting, one below the other, as they are read and printed. */
export function Papers({ id }: { id: string }) {
  const folder = useFolder(id);
  const meeting = useQuery({
    queryKey: ["meeting", id],
    queryFn: async () =>
      (await call(api.GET("/meetings/{meetingId}", { params: { path: { meetingId: id } } }))).data,
  });
  return (
    <>
      <p className="mb-4 print:hidden">
        <Link href={`/meetings/${id}`} className="link">
          {t("Back to the meeting")}
        </Link>
      </p>
      <Loaded query={meeting}>
        {(about) => (
          <Loaded query={folder}>
            {({ papers }) =>
              papers ? (
                <Together
                  meeting={about}
                  papers={papers.content}
                  preparedAt={papers.prepared_at}
                  draft={!papers.shared_at}
                />
              ) : (
                <Empty>{t("There are no papers for this meeting yet.")}</Empty>
              )
            }
          </Loaded>
        )}
      </Loaded>
    </>
  );
}

function Together({
  meeting,
  papers,
  preparedAt,
  draft,
}: {
  meeting: Meeting;
  papers: MeetingPapers;
  preparedAt: string;
  draft: boolean;
}) {
  const { me } = useCurrent();
  const amount = (minor: number) => formatMoney(minor, papers.currency, false);
  const { result, balance_sheet: position, budget, resolutions } = papers;
  const lines = budget.lines.filter((line) => line.budget_minor !== null);
  return (
    <div className="max-w-3xl space-y-10">
      <header className="space-y-2">
        <div className="flex flex-wrap items-start justify-between gap-4">
          <h1>{meeting.title}</h1>
          <span className="print:hidden">
            <PrintButton />
          </span>
        </div>
        <p className="font-semibold">{me.context.society_name}</p>
        <p>{[formatDateTime(meeting.starts_at), meeting.venue].filter(Boolean).join(", ")}</p>
        <p className="text-sm text-muted-foreground">
          {t("Figures of {when}, amounts in {currency}.", {
            when: formatDateTime(preparedAt),
            currency: papers.currency,
          })}
        </p>
        {draft && <Badge attention>{t("Draft, the owners do not see it yet")}</Badge>}
      </header>
      <Section title={t("Agenda")}>
        {papers.agenda.length === 0 ? (
          <p className="text-muted-foreground">{t("No agenda was set.")}</p>
        ) : (
          <ol className="max-w-prose list-decimal space-y-1 pl-6">
            {papers.agenda.map((item, index) => (
              <li key={index}>{item}</li>
            ))}
          </ol>
        )}
      </Section>
      <Section
        title={t("Income and expenses, {from} to {until}", {
          from: formatDay(papers.from),
          until: formatDay(papers.until),
        })}
      >
        <Panel>
          <table className="table statement">
            <AccountGroupRows
              title={t("Income")}
              total={t("Total income")}
              group={result.income}
              amount={amount}
            />
            <AccountGroupRows
              title={t("Expenses")}
              total={t("Total expenses")}
              group={result.expenses}
              amount={amount}
            />
            <tfoot>
              <tr>
                <td>{result.surplus_minor < 0 ? t("Shortfall") : t("Surplus")}</td>
                <td className="amount">{amount(result.surplus_minor)}</td>
              </tr>
            </tfoot>
          </table>
        </Panel>
      </Section>
      <Section
        title={t("What the society owns and owes on {until}", { until: formatDay(papers.until) })}
      >
        <Panel>
          <table className="table statement">
            <AccountGroupRows
              title={t("What it owns and is owed")}
              total={t("Total")}
              group={position.assets}
              amount={amount}
            />
            <AccountGroupRows
              title={t("What it owes")}
              total={t("Total owed")}
              group={position.liabilities}
              amount={amount}
            />
            <AccountGroupRows
              title={t("Funds")}
              total={t("Total funds")}
              group={position.equity}
              extra={[
                [t("Surplus of earlier years"), position.earlier_surplus_minor],
                [t("Surplus of this year"), position.surplus_of_year_minor],
              ]}
              sum={position.owed_and_equity_minor - position.liabilities.total_minor}
              amount={amount}
            />
            <tfoot>
              <tr>
                <td>{t("Owed and funds together")}</td>
                <td className="amount">{amount(position.owed_and_equity_minor)}</td>
              </tr>
            </tfoot>
          </table>
        </Panel>
      </Section>
      <Section title={t("Budget for {year}", { year: budget.year })}>
        {lines.length === 0 ? (
          <p className="text-muted-foreground">{t("No budget was set for this year.")}</p>
        ) : (
          <Panel>
            <table className="table statement">
              <thead className="sr-only">
                <tr>
                  <th scope="col">{t("Account")}</th>
                  <th scope="col">{t("Budget")}</th>
                </tr>
              </thead>
              <tbody>
                {lines.map((line) => (
                  <tr key={line.account_id}>
                    <td>{line.name}</td>
                    <td className="amount">{amount(line.budget_minor!)}</td>
                  </tr>
                ))}
              </tbody>
              <tfoot>
                <tr>
                  <td>{t("Total")}</td>
                  <td className="amount">
                    {amount(lines.reduce((sum, line) => sum + line.budget_minor!, 0))}
                  </td>
                </tr>
              </tfoot>
            </table>
          </Panel>
        )}
      </Section>
      <Section title={t("Resolutions since the year began")}>
        {resolutions.length === 0 ? (
          <p className="text-muted-foreground">{t("No resolution was approved in this time.")}</p>
        ) : (
          <Panel>
            <ul className="divide-y divide-border">
              {resolutions.map((one, index) => (
                <li key={index} className="px-4 py-2">
                  {one.number && <strong>{one.number}. </strong>}
                  {one.title}
                  {one.approved_at && (
                    <span className="text-sm text-muted-foreground">
                      , {formatDateTime(one.approved_at)}
                    </span>
                  )}
                </li>
              ))}
            </ul>
          </Panel>
        )}
      </Section>
    </div>
  );
}
