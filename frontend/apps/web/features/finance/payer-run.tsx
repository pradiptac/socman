"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";

import { ActionDialog, Done, ReasonDialog } from "@/components/forms";
import { Badge, Button, Loaded, Notice, PageHeader, Panel, Section } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { formatMoney } from "@/lib/format";
import { t } from "@/lib/language";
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
                  {t("All shops and others")}
                </Link>
              </p>
              <PageHeader
                title={
                  run.month
                    ? t("Bills for shops and others, {title}", { title: run.title })
                    : run.title
                }
                intro={t("Prepared by {created_by}.", { created_by: run.created_by })}
                action={
                  waits && (
                    <div className="flex flex-wrap gap-3">
                      {may("finance.invoice.create") && (
                        <Button onClick={() => show({ name: "withdraw" })}>{t("Take back")}</Button>
                      )}
                      {decides && !own && (
                        <>
                          <Button onClick={() => show({ name: "reject" })}>{t("Turn down")}</Button>
                          <Button variant="primary" onClick={() => show({ name: "approve" })}>
                            {t("Approve")}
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
                  [
                    run.bills.length === 1
                      ? t("On 1 bill")
                      : t("On {count} bills", { count: run.bills.length }),
                    total,
                  ],
                  ...(sent
                    ? [
                        [
                          t("Not paid yet"),
                          run.bills.reduce((sum, bill) => sum + bill.open_minor, 0),
                        ] as [string, number],
                      ]
                    : []),
                ]}
              />
              <div className="space-y-10">
                {decides && own && (
                  <Notice tone="warning">
                    {t("You asked for this approval, so someone else has to decide.")}
                  </Notice>
                )}
                <Section title={t("Bills")}>
                  <Panel>
                    <PayerBills rows={run.bills} currency={run.currency} names />
                  </Panel>
                </Section>
                <Decisions decisions={run.decisions} turnedDown={t("turned them down")} />
              </div>
              {open?.name === "approve" && (
                <ActionDialog
                  title={t("Approve these bills?")}
                  confirm={t("Approve")}
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/payer-runs/{payerRunId}/approve", { params }));
                    await finish(
                      t("The bills have their numbers now. Print them, and hand them over."),
                    );
                  }}
                >
                  <p>
                    {t(
                      "{value}, and {total} is added to what shops and others owe. The application does not send these bills by itself. After this, a bill can only be cancelled.",
                      {
                        value:
                          run.bills.length === 1
                            ? t("1 bill gets its number")
                            : t("{count} bills get their numbers", { count: run.bills.length }),
                        total: formatMoney(total, run.currency),
                      },
                    )}
                  </p>
                </ActionDialog>
              )}
              {open?.name === "reject" && (
                <ReasonDialog
                  title={t("Turn these bills down?")}
                  confirm={t("Turn down")}
                  onClose={close}
                  onSave={async (reason) => {
                    await call(
                      api.POST("/payer-runs/{payerRunId}/reject", { params, body: { reason } }),
                    );
                    await finish(t("The bills were turned down. New ones can be prepared."));
                  }}
                />
              )}
              {open?.name === "withdraw" && (
                <ActionDialog
                  title={t("Take these bills back?")}
                  confirm={t("Take back")}
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/payer-runs/{payerRunId}/withdraw", { params }));
                    await finish(t("The bills were taken back. New ones can be prepared."));
                  }}
                >
                  <p>{t("Nothing was added to what anybody owes.")}</p>
                </ActionDialog>
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}
