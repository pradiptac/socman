"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";

import { ActionDialog, Done, ReasonDialog } from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  Loaded,
  LoadMore,
  Notice,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { api, call, type BillingRun } from "@/lib/api/client";
import { formatDay, formatMoney } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { Decisions } from "./corrections";
import { AccountsTabs, Sums } from "./frame";
import { problems, runStatus } from "./words";

type Step = "prepare" | "submit" | "approve" | "reject" | "discard";

/** The bills that go out together, from preparing them to what was paid. */
export function RunDetails({ id }: { id: string }) {
  const { may, can } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{ name: Step }>();
  const params = { path: { billingRunId: id } };
  const query = useQuery({
    queryKey: ["billing-run", id],
    queryFn: async () => (await call(api.GET("/billing-runs/{billingRunId}", { params }))).data,
  });
  return (
    <>
      <AccountsTabs />
      <Loaded query={query}>
        {(run) => {
          const { status } = run;
          const creates = may("finance.invoice.create");
          const waiting = run.decisions.find((decision) => decision.status === "pending");
          const mayDecide = may("finance.invoice.approve") && status === "in_review";
          const decides = mayDecide && !waiting?.requested_by_you;
          const steps: [Step, string, boolean][] = [
            ["discard", t("Discard"), creates && (status === "draft" || status === "in_review")],
            [
              "prepare",
              t("Prepare again"),
              creates && status === "draft" && !!run.month && !run.from_file,
            ],
            ["submit", t("Ask for approval"), creates && status === "draft" && run.bills > 0],
            ["reject", t("Send back"), decides],
            ["approve", t("Approve and send"), decides],
          ];
          const money = (minor: number) => formatMoney(minor, run.currency);
          return (
            <>
              {can("finance.invoice.create") && (
                <p className="mb-4">
                  <Link href="/billing" className="link">
                    {t("All monthly bills")}
                  </Link>
                </p>
              )}
              <PageHeader
                title={run.month ? t("Bills for {title}", { title: run.title }) : run.title}
                intro={t("Dated {issue_on}, to be paid by {due_on}. Prepared by {created_by}.", {
                  issue_on: formatDay(run.issue_on),
                  due_on: formatDay(run.due_on),
                  created_by: run.created_by,
                })}
                action={
                  <div className="flex flex-wrap gap-3">
                    {steps
                      .filter(([, , shown]) => shown)
                      .map(([name, words]) => (
                        <Button
                          key={name}
                          variant={
                            name === "submit" || name === "approve" ? "primary" : "secondary"
                          }
                          onClick={() => show({ name })}
                        >
                          {words}
                        </Button>
                      ))}
                  </div>
                }
              />
              <Done message={done} />
              <p className="mb-5">
                <Badge attention={status === "draft" || status === "in_review"}>
                  {runStatus[status]}
                </Badge>
              </p>
              <Sums
                currency={run.currency}
                items={[
                  [
                    run.bills === 1 ? t("On 1 bill") : t("On {bills} bills", { bills: run.bills }),
                    run.total_minor,
                  ],
                  ...(status === "published"
                    ? ([
                        [t("Paid so far"), run.paid_minor],
                        ...(run.credited_minor > 0
                          ? [[t("Taken off again"), run.credited_minor]]
                          : []),
                      ] as [string, number][])
                    : []),
                ]}
              />
              <div className="space-y-10">
                {mayDecide && waiting?.requested_by_you && (
                  <Notice tone="warning">
                    {t("You asked for this approval, so someone else has to decide.")}
                  </Notice>
                )}
                {status !== "discarded" && <Problems run={run} />}
                <RunBills run={run} money={money} />
                <Decisions decisions={run.decisions} turnedDown={t("sent them back")} />
              </div>
              {open?.name === "prepare" && (
                <ActionDialog
                  title={t("Prepare these bills again?")}
                  confirm={t("Prepare again")}
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/billing-runs/{billingRunId}/prepare", { params }));
                    await finish(t("The bills were prepared again."));
                  }}
                >
                  <p>
                    {t(
                      "They are worked out anew from the charges, areas and owners as they are recorded now.",
                    )}
                  </p>
                </ActionDialog>
              )}
              {open?.name === "submit" && (
                <ActionDialog
                  title={t("Ask for approval?")}
                  confirm={t("Ask for approval")}
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/billing-runs/{billingRunId}/submit", { params }));
                    await finish(t("The bills now wait for approval."));
                  }}
                >
                  <p>{t("Someone else checks them. Nothing goes to the owners before that.")}</p>
                </ActionDialog>
              )}
              {open?.name === "approve" && (
                <ActionDialog
                  title={t("Approve and send these bills?")}
                  confirm={t("Approve and send")}
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/billing-runs/{billingRunId}/approve", { params }));
                    await finish(t("The bills were sent."));
                  }}
                >
                  <p>
                    {t(
                      "{value}, and the owners get a message. {total_minor} is added to what units owe. After this, a bill can only be cancelled or lowered.",
                      {
                        value:
                          run.bills === 1
                            ? t("1 bill gets its number")
                            : t("{bills} bills get their numbers", { bills: run.bills }),
                        total_minor: money(run.total_minor),
                      },
                    )}
                  </p>
                </ActionDialog>
              )}
              {open?.name === "reject" && (
                <ReasonDialog
                  title={t("Send these bills back?")}
                  confirm={t("Send back")}
                  onClose={close}
                  onSave={async (reason) => {
                    await call(
                      api.POST("/billing-runs/{billingRunId}/reject", {
                        params,
                        body: { reason },
                      }),
                    );
                    await finish(t("The office can now change and prepare them again."));
                  }}
                />
              )}
              {open?.name === "discard" && (
                <ActionDialog
                  title={t("Discard these bills?")}
                  confirm={t("Discard")}
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/billing-runs/{billingRunId}/discard", { params }));
                    await finish(t("The bills were discarded."));
                  }}
                >
                  <p>{t("Nobody gets them. You can prepare new ones for the same month.")}</p>
                </ActionDialog>
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}

function Problems({ run }: { run: BillingRun }) {
  if (run.problems.length === 0) return null;
  const alike = Object.groupBy(run.problems, (problem) => problems[problem.kind](problem));
  return (
    <Section title={run.status === "published" ? t("What was missing") : t("Please check")}>
      <ul className="divide-y divide-warning rounded-xl border border-warning bg-warning-soft">
        {Object.entries(alike).map(([words, units]) => (
          <li key={words} className="px-4 py-3">
            <p>{words}</p>
            <p className="text-sm">
              {units!.length === 1 ? t("Unit") : t("{count} units:", { count: units!.length })}{" "}
              {units!.map((unit, i) => (
                <span key={unit.unit_id}>
                  {i > 0 && ", "}
                  <Link href={`/units/${unit.unit_id}`} className="underline underline-offset-4">
                    {unit.unit_code}
                  </Link>
                </span>
              ))}
            </p>
          </li>
        ))}
      </ul>
    </Section>
  );
}

function RunBills({ run, money }: { run: BillingRun; money: (minor: number) => string }) {
  const bills = usePages(["run-bills", run.id], (cursor) =>
    call(
      api.GET("/billing-runs/{billingRunId}/invoices", {
        params: { path: { billingRunId: run.id }, query: { cursor } },
      }),
    ),
  );
  const sent = run.status === "published";
  if (run.status === "discarded") return null;
  return (
    <Section title={t("Bills")}>
      <Loaded query={bills}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("There are no bills. Check the charges, and prepare them again.")}</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Unit")}</th>
                    <th scope="col">{t("To")}</th>
                    <th scope="col" className="amount">
                      {t("Late fee")}
                    </th>
                    <th scope="col" className="amount">
                      {t("Total")}
                    </th>
                    {sent && (
                      <th scope="col" className="amount">
                        {t("Paid")}
                      </th>
                    )}
                  </tr>
                </thead>
                <tbody>
                  {rows.map((bill) => (
                    <tr key={bill.id}>
                      <td>
                        <Link href={`/bills/${bill.id}`} className="link">
                          {bill.unit_code}
                          {bill.label !== null && (
                            <span className="sr-only">
                              {t(", bill {label}", { label: bill.label })}
                            </span>
                          )}
                        </Link>{" "}
                        {bill.status === "cancelled" && <Badge>{t("Cancelled")}</Badge>}
                      </td>
                      <td data-label={t("To")}>{bill.bill_to ?? t("Nobody recorded")}</td>
                      <td data-label={t("Late fee")} className="amount">
                        {money(bill.late_fee_minor)}
                      </td>
                      <td data-label={t("Total")} className="amount">
                        {money(bill.total_minor)}
                      </td>
                      {sent && (
                        <td data-label={t("Paid")} className="amount">
                          {money(bill.paid_minor)}
                        </td>
                      )}
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={bills} words={t("Show more")} />
          </Panel>
        )}
      </Loaded>
    </Section>
  );
}
