"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";

import { ActionDialog, Done, ReasonDialog } from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  Facts,
  Loaded,
  LoadMore,
  Notice,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import { api, call, type Correction, type Decision } from "@/lib/api/client";
import { formatDateTime, formatMoney } from "@/lib/format";
import { t } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { useBooks } from "./data";
import { AccountsTabs, InBook } from "./frame";
import { correctionStatus, correctionTitle, methods } from "./words";

export function Corrections() {
  return (
    <InBook title={t("Corrections")}>
      {(book) => (
        <>
          <PageHeader
            title={t("Corrections")}
            intro={t(
              "Requests to undo or lower a bill, to undo a payment, expense or entry, or to pay money back. You ask for one on the page of what is wrong.",
            )}
          />
          <CorrectionList bookId={book.id} currency={book.currency} />
        </>
      )}
    </InBook>
  );
}

function CorrectionList({ bookId, currency }: { bookId: string; currency: string }) {
  const corrections = usePages(["corrections", bookId], (cursor) =>
    call(
      api.GET("/books/{bookId}/corrections", {
        params: { path: { bookId }, query: { cursor } },
      }),
    ),
  );
  return (
    <Loaded query={corrections}>
      {(rows) => (
        <Panel>
          {rows.length === 0 ? (
            <Empty>{t("Nothing had to be corrected yet.")}</Empty>
          ) : (
            <table className="table">
              <thead>
                <tr>
                  <th scope="col">{t("What")}</th>
                  <th scope="col">{t("Reason")}</th>
                  <th scope="col">{t("Asked by")}</th>
                  <th scope="col">{t("Status")}</th>
                  <th scope="col" className="amount">
                    {t("Amount")}
                  </th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => (
                  <tr key={row.id}>
                    <td>
                      <Link href={`/corrections/${row.id}`} className="link">
                        {correctionTitle(row)}
                      </Link>
                      {row.unit_code && (
                        <span className="text-muted-foreground">
                          {" "}
                          {t("for {unit_code}", { unit_code: row.unit_code })}
                        </span>
                      )}
                      {row.payer && (
                        <span className="text-muted-foreground">
                          {" "}
                          {t("for {payer}", { payer: row.payer })}
                        </span>
                      )}
                    </td>
                    <td data-label={t("Reason")} className="max-w-72">
                      {row.reason}
                    </td>
                    <td data-label={t("Asked by")}>{row.requested_by}</td>
                    <td data-label={t("Status")}>
                      <Badge attention={row.status === "pending"}>
                        {correctionStatus[row.status]}
                      </Badge>
                    </td>
                    <td data-label={t("Amount")} className="amount">
                      {formatMoney(row.amount_minor, currency)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
          <LoadMore query={corrections} words={t("Show earlier corrections")} />
        </Panel>
      )}
    </Loaded>
  );
}

const subjects: Record<Correction["kind"], (id: string) => [path: string, words: string]> = {
  invoice: (id) => [`/bills/${id}`, t("Open the bill")],
  payment: (id) => [`/payments/${id}`, t("Open the payment")],
  refund: (id) => [`/payments/${id}`, t("Open the payment")],
  expense: (id) => [`/expenses/${id}`, t("Open the expense")],
  credit_note: (id) => [`/bills/${id}`, t("Open the bill")],
  discount: (id) => [`/bills/${id}`, t("Open the bill")],
  deposit: (id) => [`/deposits/${id}`, t("Open the deposit")],
  deposit_return: (id) => [`/deposits/${id}`, t("Open the deposit")],
  deposit_keep: (id) => [`/deposits/${id}`, t("Open the deposit")],
  journal: (id) => [`/entries/${id}`, t("Open the entry")],
  payer_bill: (id) => [`/payer-bills/${id}`, t("Open the bill")],
  payer_credit: (id) => [`/payer-bills/${id}`, t("Open the bill")],
  payer_payment: () => ["/payers", t("See all shops and others")],
};

const results: Record<Correction["kind"], string> = {
  get invoice() {
    return t(
      "The bill is cancelled, and what was paid for it counts for the next bills of the unit.",
    );
  },
  get payment() {
    return t("The payment is undone, and the bills it settled are open again.");
  },
  get refund() {
    return t("The books record that the money was paid back. Send it to the unit after that.");
  },
  get expense() {
    return t("The expense is undone, as if the money had never left.");
  },
  get credit_note() {
    return t(
      "The bill is lower, and the owner gets a message. What was paid beyond it counts for other bills.",
    );
  },
  get discount() {
    return t(
      "The bill is lower, and the owner gets a message. What was paid beyond it counts for other bills.",
    );
  },
  get deposit() {
    return t("The deposit is undone, as if the money had never arrived.");
  },
  get deposit_return() {
    return t("The books record that the money was paid back. Send it to the unit after that.");
  },
  get deposit_keep() {
    return t(
      "This part of the deposit becomes income of the society, and the owner gets a message.",
    );
  },
  get payer_bill() {
    return t("The bill is cancelled. What it was for can go on a new bill.");
  },
  get payer_credit() {
    return t("The bill is lower now.");
  },
  get payer_payment() {
    return t("The payment is undone, and its bill is open again.");
  },
  get journal() {
    return t("An entry with the opposite amounts is posted today.");
  },
};

export function CorrectionDetails({ id }: { id: string }) {
  const { open, done, show, close, finish } = useDialogs<{
    name: "approve" | "reject" | "withdraw";
  }>();
  const params = { path: { correctionId: id } };
  const query = useQuery({
    queryKey: ["correction", id],
    queryFn: async () => (await call(api.GET("/corrections/{correctionId}", { params }))).data,
  });
  const { can, may } = useBooks(query.data?.book_id);
  return (
    <>
      <AccountsTabs bookId={query.data?.book_id} />
      <Loaded query={query}>
        {(correction) => {
          const pending = correction.status === "pending";
          const own = !!correction.decisions.find((decision) => decision.requested_by_you);
          const decides = pending && may("finance.correction.approve");
          const [path, words] = subjects[correction.kind](correction.subject_id);
          const opens = correction.kind !== "journal" || can("finance.journal.view");
          return (
            <>
              <PageHeader
                title={correctionTitle(correction)}
                action={
                  <div className="flex flex-wrap gap-3">
                    {pending && own && may("finance.correction.request") && (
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
                }
              />
              <Done message={done} />
              <div className="space-y-10">
                {decides && own && (
                  <Notice tone="warning">
                    {t("You asked for this, so someone else has to decide.")}
                  </Notice>
                )}
                <Panel className="space-y-5 p-6">
                  <p>
                    <Badge attention={pending}>{correctionStatus[correction.status]}</Badge>
                  </p>
                  <Facts
                    items={[
                      [t("Amount"), formatMoney(correction.amount_minor, correction.currency)],
                      ...(correction.unit_code
                        ? [[t("Unit"), correction.unit_code] as [string, string]]
                        : []),
                      ...(correction.payer
                        ? [[t("For"), correction.payer] as [string, string]]
                        : []),
                      ...(correction.money_account
                        ? [[t("Paid from"), correction.money_account] as [string, string]]
                        : []),
                      ...(correction.account
                        ? [[t("Becomes"), correction.account] as [string, string]]
                        : []),
                      ...(correction.method
                        ? [
                            [
                              t("How"),
                              [methods[correction.method], correction.reference]
                                .filter(Boolean)
                                .join(", "),
                            ] as [string, string],
                          ]
                        : []),
                    ]}
                  />
                  {correction.lines.length > 0 && (
                    <ul className="space-y-1">
                      {correction.lines.map((line, i) => (
                        <li key={i}>
                          {t("{amount_minor} off {description}", {
                            amount_minor: formatMoney(line.amount_minor, correction.currency),
                            description: line.description,
                          })}
                        </li>
                      ))}
                    </ul>
                  )}
                  <Prose>{correction.reason}</Prose>
                  {correction.within_limit && (
                    <p className="text-sm text-muted-foreground">
                      {t("It is below the limit of the society, so nobody else had to approve it.")}
                    </p>
                  )}
                  <p className="flex flex-wrap gap-x-6 gap-y-2">
                    {opens && (
                      <Link href={path} className="link">
                        {words}
                      </Link>
                    )}
                    {correction.entry_id && can("finance.journal.view") && (
                      <Link href={`/entries/${correction.entry_id}`} className="link">
                        {t("Entry {entry_number} that corrects it", {
                          entry_number: correction.entry_number,
                        })}
                      </Link>
                    )}
                  </p>
                </Panel>
                <Decisions decisions={correction.decisions} turnedDown={t("turned it down")} />
              </div>
              {open?.name === "approve" && (
                <ActionDialog
                  title={t("Approve this?")}
                  confirm={t("Approve")}
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/corrections/{correctionId}/approve", { params }));
                    await finish(t("It was approved and is in the books."));
                  }}
                >
                  <p>{results[correction.kind]}</p>
                </ActionDialog>
              )}
              {open?.name === "reject" && (
                <ReasonDialog
                  title={t("Turn this down?")}
                  confirm={t("Turn down")}
                  onClose={close}
                  onSave={async (reason) => {
                    await call(
                      api.POST("/corrections/{correctionId}/reject", { params, body: { reason } }),
                    );
                    await finish(t("It was turned down. Nothing changed in the books."));
                  }}
                />
              )}
              {open?.name === "withdraw" && (
                <ActionDialog
                  title={t("Take this request back?")}
                  confirm={t("Take back")}
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/corrections/{correctionId}/withdraw", { params }));
                    await finish(t("The request was taken back."));
                  }}
                >
                  <p>{t("Nothing changes in the books.")}</p>
                </ActionDialog>
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}

/** Who asked and who decided, for bills as well as corrections. */
export function Decisions({
  decisions,
  turnedDown,
}: {
  decisions: Decision[];
  turnedDown: string;
}) {
  if (decisions.length === 0) return null;
  return (
    <Section title={t("Approval")}>
      <ul className="space-y-2">
        {decisions.map((decision) => {
          const on = decision.decided_at && formatDateTime(decision.decided_at);
          return (
            <li key={decision.requested_at}>
              {
                {
                  pending: t("{requested_by} asked for approval on {requested_at}.", {
                    requested_by: decision.requested_by,
                    requested_at: formatDateTime(decision.requested_at),
                  }),
                  approved: t("{decided_by} approved it on {on}, as {requested_by} had asked.", {
                    decided_by: decision.decided_by,
                    on,
                    requested_by: decision.requested_by,
                  }),
                  rejected: t("{decided_by} {turnedDown} on {on}: {reason}", {
                    decided_by: decision.decided_by,
                    turnedDown,
                    on,
                    reason: decision.reason,
                  }),
                  withdrawn: t("{decided_by} took the request back on {on}.", {
                    decided_by: decision.decided_by,
                    on,
                  }),
                }[decision.status]
              }
            </li>
          );
        })}
      </ul>
    </Section>
  );
}
