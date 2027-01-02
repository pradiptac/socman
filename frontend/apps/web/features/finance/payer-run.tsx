"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";

import { ActionDialog, Done, ReasonDialog } from "@/components/forms";
import { Badge, Button, Loaded, Notice, PageHeader, Panel, Section } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { formatMoney } from "@/lib/format";
import { useDialogs } from "@/lib/use-dialogs";

import { Decisions } from "./corrections";
import { useBooks } from "./data";
import { AccountsTabs, Sums } from "./frame";
import { PayerBills } from "./payer";
import { runStatus } from "./words";

/** Bills for those who own no home that one decision sends out together. */
export function PayerRunDetails({ id }: { id: string }) {
  const { may } = useBooks();
  const { open, done, show, close, finish } = useDialogs<{
    name: "approve" | "reject" | "withdraw";
  }>();
  const params = { path: { payerRunId: id } };
  const query = useQuery({
    queryKey: ["payer-run", id],
    queryFn: async () => (await call(api.GET("/payer-runs/{payerRunId}", { params }))).data,
  });
  return (
    <>
      <AccountsTabs />
      <Loaded query={query}>
        {(run) => {
          const waits = run.status === "in_review";
          const own = run.decisions.some((decision) => decision.requested_by_you);
          const decides = waits && may("finance.invoice.approve");
          const total = run.bills.reduce((sum, bill) => sum + bill.total_minor, 0);
          const sent = run.status === "published";
          return (
            <>
              <p className="mb-4">
                <Link href="/payers" className="link">
                  All shops and others
                </Link>
              </p>
              <PageHeader
                title={run.month ? `Bills for shops and others, ${run.title}` : run.title}
                intro={`Prepared by ${run.created_by}.`}
                action={
                  waits && (
                    <div className="flex flex-wrap gap-3">
                      {may("finance.invoice.create") && (
                        <Button onClick={() => show({ name: "withdraw" })}>Take back</Button>
                      )}
                      {decides && !own && (
                        <>
                          <Button onClick={() => show({ name: "reject" })}>Turn down</Button>
                          <Button variant="primary" onClick={() => show({ name: "approve" })}>
                            Approve
                          </Button>
                        </>
                      )}
                    </div>
                  )
                }
              />
              <Done message={done} />
              <p className="mb-5">
                <Badge attention={waits}>{runStatus[run.status]}</Badge>
              </p>
              <Sums
                currency={run.currency}
                items={[
                  [run.bills.length === 1 ? "On 1 bill" : `On ${run.bills.length} bills`, total],
                  ...(sent
                    ? [
                        [
                          "Not paid yet",
                          run.bills.reduce((sum, bill) => sum + bill.open_minor, 0),
                        ] as [string, number],
                      ]
                    : []),
                ]}
              />
              <div className="space-y-10">
                {decides && own && (
                  <Notice tone="warning">
                    You asked for this approval, so someone else has to decide.
                  </Notice>
                )}
                <Section title="Bills">
                  <Panel>
                    <PayerBills rows={run.bills} currency={run.currency} names />
                  </Panel>
                </Section>
                <Decisions decisions={run.decisions} turnedDown="turned them down" />
              </div>
              {open?.name === "approve" && (
                <ActionDialog
                  title="Approve these bills?"
                  confirm="Approve"
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/payer-runs/{payerRunId}/approve", { params }));
                    await finish(
                      "The bills have their numbers now. Print them, and hand them over.",
                    );
                  }}
                >
                  <p>
                    {run.bills.length === 1
                      ? "1 bill gets its number"
                      : `${run.bills.length} bills get their numbers`}
                    , and {formatMoney(total, run.currency)} is added to what shops and others owe.
                    The application does not send these bills by itself. After this, a bill can only
                    be cancelled.
                  </p>
                </ActionDialog>
              )}
              {open?.name === "reject" && (
                <ReasonDialog
                  title="Turn these bills down?"
                  confirm="Turn down"
                  onClose={close}
                  onSave={async (reason) => {
                    await call(
                      api.POST("/payer-runs/{payerRunId}/reject", { params, body: { reason } }),
                    );
                    await finish("The bills were turned down. New ones can be prepared.");
                  }}
                />
              )}
              {open?.name === "withdraw" && (
                <ActionDialog
                  title="Take these bills back?"
                  confirm="Take back"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/payer-runs/{payerRunId}/withdraw", { params }));
                    await finish("The bills were taken back. New ones can be prepared.");
                  }}
                >
                  <p>Nothing was added to what anybody owes.</p>
                </ActionDialog>
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}
