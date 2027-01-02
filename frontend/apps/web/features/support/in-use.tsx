"use client";

import Link from "next/link";

import { Badge, Empty, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { t } from "@/lib/language";
import { usePages } from "@/lib/use-pages";

/** Fewer than five people could be recognised from their number, so it is not told. */
export const few = (count: number | null) => (count === null ? t("fewer than 5") : String(count));

/** For our own staff: how each society gets on. Only numbers, and nothing about single people. */
export function SocietiesInUse() {
  const societies = usePages(["societies-in-use"], (cursor) =>
    call(api.GET("/platform/societies-in-use", { params: { query: { cursor } } })),
  );
  return (
    <>
      <PageHeader
        title={t("Societies in use")}
        intro={t(
          "Which societies use the application, and where something does not work for them. These are numbers only. They tell nothing about a person.",
        )}
      />
      <Loaded query={societies}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("There is no society yet.")}</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Society")}</th>
                    <th scope="col">{t("Homes")}</th>
                    <th scope="col">{t("Residents who can sign in")}</th>
                    <th scope="col">{t("People in the last 7 days")}</th>
                    <th scope="col">{t("Needs a look")}</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((row) => {
                    const looks = [
                      row.open_problems > 0 &&
                        t("{count} reported problems open", { count: row.open_problems }),
                      row.undelivered > 0 &&
                        t("{count} messages did not arrive", { count: row.undelivered }),
                      row.failures > 0 &&
                        t("{count} times something did not work", { count: row.failures }),
                    ].filter(Boolean);
                    return (
                      <tr key={row.id}>
                        <td>
                          <Link href={`/societies-in-use/${row.id}`} className="link">
                            {row.name}
                          </Link>
                          <p className="text-sm text-muted-foreground">{row.tenant_name}</p>
                        </td>
                        <td data-label={t("Homes")}>{row.homes}</td>
                        <td data-label={t("Residents who can sign in")}>
                          {few(row.residents_with_login)}
                        </td>
                        <td data-label={t("People in the last 7 days")}>
                          {few(row.people_last_week)}
                        </td>
                        <td data-label={t("Needs a look")}>
                          {looks.length > 0 ? (
                            <Badge attention>{looks.join(", ")}</Badge>
                          ) : (
                            t("Nothing")
                          )}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            )}
            <LoadMore query={societies} />
          </Panel>
        )}
      </Loaded>
    </>
  );
}
