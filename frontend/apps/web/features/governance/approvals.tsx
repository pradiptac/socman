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
  vendor: "Check the vendor, and approve them or not",
  vendor_bank: "Compare the bank details with the proof, and approve them or not",
  contract: "Approve the contract or not",
  purchase_order: "Approve the order or not",
  vendor_bill: "Compare the bill with its file, and approve it or not",
  payroll: "Approve the pay for the month, or send it back",
};

const places: Record<Approval["kind"], (approval: Approval) => string> = {
  ownership: (approval) => `/units/${approval.unit_id}`,
  resolution: (approval) => `/resolutions/${approval.subject_id}`,
  move_request: (approval) => `/requests/${approval.subject_id}`,
  billing_run: (approval) => `/billing/${approval.subject_id}`,
  correction: (approval) => `/corrections/${approval.subject_id}`,
  vendor: (approval) => `/purchasing/vendors/${approval.subject_id}`,
  vendor_bank: (approval) => `/purchasing/vendors/${approval.vendor_id}`,
  contract: (approval) => `/purchasing/contracts/${approval.subject_id}`,
  purchase_order: (approval) => `/purchasing/orders/${approval.subject_id}`,
  vendor_bill: (approval) => `/purchasing/bills/${approval.subject_id}`,
  payroll: (approval) => `/staff/payroll/${approval.subject_id}`,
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
                        <p className="text-sm text-muted-foreground">
                          {approval.can_decide ? (
                            kinds[approval.kind]
                          ) : (
                            <Badge>
                              You asked for this or approved it before, so someone else decides
                            </Badge>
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
