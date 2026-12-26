"use client";

import Link from "next/link";

import { Badge, Empty, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { api, call, type MoveRequestListItem } from "@/lib/api/client";
import { formatDate, formatDay } from "@/lib/format";
import { t, tx } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { usePages } from "@/lib/use-pages";

import { requestKinds, requestStatus } from "./words";

export function useRequests() {
  const { societyId } = useCurrent();
  return usePages(["requests", societyId], (cursor) =>
    call(
      api.GET("/societies/{societyId}/move-requests", {
        params: { path: { societyId }, query: { cursor } },
      }),
    ),
  );
}

export function RequestStatus({ status }: { status: MoveRequestListItem["status"] }) {
  return <Badge attention={status === "pending"}>{requestStatus[status]}</Badge>;
}

export function Requests() {
  const { can } = useCurrent();
  const requests = useRequests();
  const office = can("property.move_request.decide");
  return (
    <>
      <PageHeader
        title={t("Household requests")}
        intro={
          office ? (
            t("What residents ask you to record about who lives where.")
          ) : (
            <>
              {tx(
                "What you asked the office to record. To ask for something new, open <1>your unit</1>.",
                {},
                {
                  1: (inner) => (
                    <Link href="/units" className="link">
                      {inner}
                    </Link>
                  ),
                },
              )}
            </>
          )
        }
      />
      <Loaded query={requests}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("There are no requests yet.")}</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Request")}</th>
                    <th scope="col">{t("Unit")}</th>
                    <th scope="col">{t("Planned for")}</th>
                    {office && <th scope="col">{t("Asked by")}</th>}
                    <th scope="col">{t("Status")}</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((request) => (
                    <tr key={request.id}>
                      <td>
                        <Link href={`/requests/${request.id}`} className="link">
                          {requestKinds[request.kind]}
                        </Link>
                        <p className="text-sm text-muted-foreground">
                          {t("Asked on {requested_at}", {
                            requested_at: formatDate(request.requested_at),
                          })}
                        </p>
                      </td>
                      <td data-label={t("Unit")}>{request.unit_code}</td>
                      <td data-label={t("Planned for")}>{formatDay(request.planned_on)}</td>
                      {office && <td data-label={t("Asked by")}>{request.requested_by}</td>}
                      <td>
                        <RequestStatus status={request.status} />
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={requests} words={t("Show earlier requests")} />
          </Panel>
        )}
      </Loaded>
    </>
  );
}
