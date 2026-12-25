"use client";

import Link from "next/link";

import { Badge, Empty, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { api, call, type Approval } from "@/lib/api/client";
import { formatDateTime } from "@/lib/format";
import { useCurrent } from "@/lib/session";
import { usePages } from "@/lib/use-pages";

export function useApprovals(enabled = true) {
  const { societyId } = useCurrent();
  return usePages(
    ["approvals", societyId],
    (cursor) => call(api.GET("/approvals", { params: { query: { cursor } } })),
    enabled,
  );
}

const kinds: Record<Approval["kind"], string> = {
  ownership: "Check the proof and verify the owner",
  resolution: "Approve the resolution or send it back",
  move_request: "Approve the change of a household or turn it down",
  billing_run: "Check the bills and send them out, or send them back",
  correction: "Approve the correction or refund, or turn it down",
};

const places: Record<Approval["kind"], (approval: Approval) => string> = {
  ownership: (approval) => `/units/${approval.unit_id}`,
  resolution: (approval) => `/resolutions/${approval.subject_id}`,
  move_request: (approval) => `/requests/${approval.subject_id}`,
  billing_run: (approval) => `/billing/${approval.subject_id}`,
  correction: (approval) => `/corrections/${approval.subject_id}`,
};

export function Approvals() {
  const approvals = useApprovals();
  return (
    <>
      <PageHeader title="Approvals" intro="What waits for a decision, newest first." />
      <Loaded query={approvals}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>Nothing waits for a decision.</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">Subject</th>
                    <th scope="col">Asked by</th>
                    <th scope="col">Asked on</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((approval) => (
                    <tr key={approval.id}>
                      <td>
                        <Link href={places[approval.kind](approval)} className="link">
                          {approval.summary}
                        </Link>
                        <p className="text-sm text-muted">
                          {approval.can_decide ? (
                            kinds[approval.kind]
                          ) : (
                            <Badge>You asked for this, so someone else decides</Badge>
                          )}
                        </p>
                      </td>
                      <td data-label="Asked by">{approval.requested_by}</td>
                      <td data-label="Asked on">{formatDateTime(approval.requested_at)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={approvals} />
          </Panel>
        )}
      </Loaded>
    </>
  );
}
