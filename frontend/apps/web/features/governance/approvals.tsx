"use client";

import Link from "next/link";

import { Badge, Empty, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { api, call, type Approval } from "@/lib/api/client";
import { formatDateTime } from "@/lib/format";
import { t } from "@/lib/language";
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
  get ownership() {
    return t("Check the proof and verify the owner");
  },
  get resolution() {
    return t("Approve the resolution or send it back");
  },
  get move_request() {
    return t("Approve the change of a household or turn it down");
  },
  get billing_run() {
    return t("Check the bills and send them out, or send them back");
  },
  get payer_run() {
    return t("Check the bills and send them out, or send them back");
  },
  get correction() {
    return t("Approve the correction or refund, or turn it down");
  },
  get expense() {
    return t("Approve the expense or turn it down");
  },
  get vendor() {
    return t("Check the vendor, and approve them or not");
  },
  get vendor_bank() {
    return t("Compare the bank details with the proof, and approve them or not");
  },
  get contract() {
    return t("Approve the contract or not");
  },
  get purchase_order() {
    return t("Approve the order or not");
  },
  get vendor_bill() {
    return t("Compare the bill with its file, and approve it or not");
  },
  get payroll() {
    return t("Approve the pay for the month, or send it back");
  },
};

const places: Record<Approval["kind"], (approval: Approval) => string> = {
  ownership: (approval) => `/units/${approval.unit_id}`,
  resolution: (approval) => `/resolutions/${approval.subject_id}`,
  move_request: (approval) => `/requests/${approval.subject_id}`,
  billing_run: (approval) => `/billing/${approval.subject_id}`,
  payer_run: (approval) => `/payers/bills/${approval.subject_id}`,
  correction: (approval) => `/corrections/${approval.subject_id}`,
  expense: (approval) => `/expenses/${approval.subject_id}`,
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
      <PageHeader title={t("Approvals")} intro={t("What waits for a decision, newest first.")} />
      <Loaded query={approvals}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("Nothing waits for a decision.")}</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Subject")}</th>
                    <th scope="col">{t("Asked by")}</th>
                    <th scope="col">{t("Asked on")}</th>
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
                              {t(
                                "You asked for this or approved it before, so someone else decides",
                              )}
                            </Badge>
                          )}
                        </p>
                      </td>
                      <td data-label={t("Asked by")}>{approval.requested_by}</td>
                      <td data-label={t("Asked on")}>{formatDateTime(approval.requested_at)}</td>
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
