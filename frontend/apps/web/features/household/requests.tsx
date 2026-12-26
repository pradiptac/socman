"use client";

import Link from "next/link";

import { Badge, Empty, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { api, call, type MoveRequestListItem } from "@/lib/api/client";
import { formatDate, formatDay } from "@/lib/format";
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
        title="Household requests"
        intro={
          office ? (
            "What residents ask you to record about who lives where."
          ) : (
            <>
              What you asked the office to record. To ask for something new, open{" "}
              <Link href="/units" className="link">
                your unit
              </Link>
              .
            </>
          )
        }
      />
      <Loaded query={requests}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>There are no requests yet.</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">Request</th>
                    <th scope="col">Unit</th>
                    <th scope="col">Planned for</th>
                    {office && <th scope="col">Asked by</th>}
                    <th scope="col">Status</th>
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
                          Asked on {formatDate(request.requested_at)}
                        </p>
                      </td>
                      <td data-label="Unit">{request.unit_code}</td>
                      <td data-label="Planned for">{formatDay(request.planned_on)}</td>
                      {office && <td data-label="Asked by">{request.requested_by}</td>}
                      <td>
                        <RequestStatus status={request.status} />
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={requests} words="Show earlier requests" />
          </Panel>
        )}
      </Loaded>
    </>
  );
}
