"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";

import { Empty, Facts, Loaded, PageHeader, Panel, Section } from "@/components/ui";
import { channels, reasons } from "@/features/messages/words";
import { api, call, type SocietyInUseDetail } from "@/lib/api/client";
import { formatDate, formatDay } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

import { few } from "./in-use";

const parts: Record<SocietyInUseDetail["parts"][number]["code"], () => string> = {
  bills: () => t("Bills sent"),
  payments: () => t("Payments entered"),
  passes: () => t("Visitors invited"),
  visits: () => t("Visits at the gate"),
  works: () => t("Renovation work entered"),
  requests: () => t("Repairs asked for"),
  bookings: () => t("Shared places booked"),
  notices: () => t("Notices"),
  polls: () => t("Polls"),
  documents: () => t("Documents"),
  letters: () => t("Letters"),
  tasks: () => t("Tasks"),
};

export function SocietyInUseDetails({ id }: { id: string }) {
  const { can } = useCurrent();
  const query = useQuery({
    queryKey: ["society-in-use", id],
    queryFn: async () =>
      (
        await call(
          api.GET("/platform/societies-in-use/{societyId}", {
            params: { path: { societyId: id } },
          }),
        )
      ).data,
  });
  return (
    <Loaded query={query}>
      {(society) => (
        <>
          <PageHeader
            title={society.name}
            intro={t("{name}. The numbers are of the last {days} days.", {
              name: society.tenant_name,
              days: society.days,
            })}
          />
          <div className="space-y-10">
            <Facts
              items={[
                [t("Added"), formatDate(society.created_at)],
                [t("Homes"), String(society.homes)],
                [t("Residents who can sign in"), few(society.residents_with_login)],
                [t("People in the last 7 days"), few(society.people_last_week)],
              ]}
            />
            <Section title={t("What they use")}>
              <Panel>
                <dl className="divide-y divide-border">
                  {society.parts.map(({ code, times }) => (
                    <div key={code} className="flex justify-between gap-6 px-4 py-2">
                      <dt>{parts[code]()}</dt>
                      <dd className={times === 0 ? "text-muted-foreground" : "font-semibold"}>
                        {times === 0 ? t("Not used") : times}
                      </dd>
                    </div>
                  ))}
                </dl>
              </Panel>
            </Section>
            <Section title={t("Where people get stuck")}>
              <Panel>
                {society.failed_most.length === 0 ? (
                  <Empty>{t("Nothing was refused or failed.")}</Empty>
                ) : (
                  <table className="table">
                    <thead>
                      <tr>
                        <th scope="col">{t("Request to the server")}</th>
                        <th scope="col">{t("Answer")}</th>
                        <th scope="col">{t("Times")}</th>
                        <th scope="col">{t("Last")}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {society.failed_most.map((row) => (
                        <tr key={`${row.method} ${row.route} ${row.code}`}>
                          <td className="break-all">
                            {row.method} {row.route}
                          </td>
                          <td data-label={t("Answer")} className="break-all">
                            {row.code}
                          </td>
                          <td data-label={t("Times")}>
                            {row.days === 1
                              ? t("{times} on 1 day", { times: row.times })
                              : t("{times} on {days} days", { times: row.times, days: row.days })}
                          </td>
                          <td data-label={t("Last")}>{formatDay(row.last_day)}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </Panel>
            </Section>
            <Section title={t("Messages that did not arrive")}>
              <Panel>
                {society.not_arrived.length === 0 ? (
                  <Empty>{t("All messages arrived, or are on their way.")}</Empty>
                ) : (
                  <ul className="divide-y divide-border">
                    {society.not_arrived.map((row) => (
                      <li
                        key={`${row.channel} ${row.reason}`}
                        className="flex justify-between gap-6 px-4 py-2"
                      >
                        <span>
                          {(channels as Record<string, string>)[row.channel] ?? row.channel}
                          <span className="block text-sm text-muted-foreground">
                            {(reasons as Record<string, string>)[row.reason] ?? row.reason}
                          </span>
                        </span>
                        <strong>{row.times}</strong>
                      </li>
                    ))}
                  </ul>
                )}
              </Panel>
            </Section>
            <Section title={t("Problems they reported")}>
              <Facts
                items={[
                  [t("Reported"), String(society.problems.all)],
                  [t("Still open"), String(society.problems.open)],
                  [t("Wait for us"), String(society.problems.waiting_for_us)],
                ]}
              />
              {can("platform.support.view") && (
                <p className="mt-3">
                  <Link href="/passed-problems" className="link">
                    {t("Read the reports that societies passed on")}
                  </Link>
                </p>
              )}
            </Section>
          </div>
        </>
      )}
    </Loaded>
  );
}
