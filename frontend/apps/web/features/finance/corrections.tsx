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
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { useBooks } from "./data";
import { AccountsTabs, InBook } from "./frame";
import { correctionStatus, correctionTitle, methods } from "./words";

export function Corrections() {
  return (
    <InBook title="Corrections">
      {(book) => (
        <>
          <PageHeader
            title="Corrections"
            intro="Requests to undo or lower a bill, to undo a payment, expense or entry, or to pay money back. You ask for one on the page of what is wrong."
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
            <Empty>Nothing had to be corrected yet.</Empty>
          ) : (
            <table className="table">
              <thead>
                <tr>
                  <th scope="col">What</th>
                  <th scope="col">Reason</th>
                  <th scope="col">Asked by</th>
                  <th scope="col">Status</th>
                  <th scope="col" className="amount">
                    Amount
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
                        <span className="text-muted-foreground"> for {row.unit_code}</span>
                      )}
                      {row.payer && <span className="text-muted-foreground"> for {row.payer}</span>}
                    </td>
                    <td data-label="Reason" className="max-w-72">
                      {row.reason}
                    </td>
                    <td data-label="Asked by">{row.requested_by}</td>
                    <td data-label="Status">
                      <Badge attention={row.status === "pending"}>
                        {correctionStatus[row.status]}
                      </Badge>
                    </td>
                    <td data-label="Amount" className="amount">
                      {formatMoney(row.amount_minor, currency)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
          <LoadMore query={corrections} words="Show earlier corrections" />
        </Panel>
      )}
    </Loaded>
  );
}

const subjects: Record<Correction["kind"], (id: string) => [path: string, words: string]> = {
  invoice: (id) => [`/bills/${id}`, "Open the bill"],
  payment: (id) => [`/payments/${id}`, "Open the payment"],
  refund: (id) => [`/payments/${id}`, "Open the payment"],
  expense: (id) => [`/expenses/${id}`, "Open the expense"],
  credit_note: (id) => [`/bills/${id}`, "Open the bill"],
  discount: (id) => [`/bills/${id}`, "Open the bill"],
  deposit: (id) => [`/deposits/${id}`, "Open the deposit"],
  deposit_return: (id) => [`/deposits/${id}`, "Open the deposit"],
  deposit_keep: (id) => [`/deposits/${id}`, "Open the deposit"],
  journal: (id) => [`/entries/${id}`, "Open the entry"],
  payer_bill: (id) => [`/payer-bills/${id}`, "Open the bill"],
  payer_payment: () => ["/payers", "See all shops and others"],
};

const results: Record<Correction["kind"], string> = {
  invoice: "The bill is cancelled, and what was paid for it counts for the next bills of the unit.",
  payment: "The payment is undone, and the bills it settled are open again.",
  refund: "The books record that the money was paid back. Send it to the unit after that.",
  expense: "The expense is undone, as if the money had never left.",
  credit_note:
    "The bill is lower, and the owner gets a message. What was paid beyond it counts for other bills.",
  discount:
    "The bill is lower, and the owner gets a message. What was paid beyond it counts for other bills.",
  deposit: "The deposit is undone, as if the money had never arrived.",
  deposit_return: "The books record that the money was paid back. Send it to the unit after that.",
  deposit_keep:
    "This part of the deposit becomes income of the society, and the owner gets a message.",
  payer_bill: "The bill is cancelled. What it was for can go on a new bill.",
  payer_payment: "The payment is undone, and its bill is open again.",
  journal: "An entry with the opposite amounts is posted today.",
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
                }
              />
              <Done message={done} />
              <div className="space-y-10">
                {decides && own && (
                  <Notice tone="warning">You asked for this, so someone else has to decide.</Notice>
                )}
                <Panel className="space-y-5 p-6">
                  <p>
                    <Badge attention={pending}>{correctionStatus[correction.status]}</Badge>
                  </p>
                  <Facts
                    items={[
                      ["Amount", formatMoney(correction.amount_minor, correction.currency)],
                      ...(correction.unit_code
                        ? [["Unit", correction.unit_code] as [string, string]]
                        : []),
                      ...(correction.payer ? [["For", correction.payer] as [string, string]] : []),
                      ...(correction.money_account
                        ? [["Paid from", correction.money_account] as [string, string]]
                        : []),
                      ...(correction.account
                        ? [["Becomes", correction.account] as [string, string]]
                        : []),
                      ...(correction.method
                        ? [
                            [
                              "How",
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
                          {formatMoney(line.amount_minor, correction.currency)} off{" "}
                          {line.description}
                        </li>
                      ))}
                    </ul>
                  )}
                  <Prose>{correction.reason}</Prose>
                  {correction.within_limit && (
                    <p className="text-sm text-muted-foreground">
                      It is below the limit of the society, so nobody else had to approve it.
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
                        Entry {correction.entry_number} that corrects it
                      </Link>
                    )}
                  </p>
                </Panel>
                <Decisions decisions={correction.decisions} turnedDown="turned it down" />
              </div>
              {open?.name === "approve" && (
                <ActionDialog
                  title="Approve this?"
                  confirm="Approve"
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/corrections/{correctionId}/approve", { params }));
                    await finish("It was approved and is in the books.");
                  }}
                >
                  <p>{results[correction.kind]}</p>
                </ActionDialog>
              )}
              {open?.name === "reject" && (
                <ReasonDialog
                  title="Turn this down?"
                  confirm="Turn down"
                  onClose={close}
                  onSave={async (reason) => {
                    await call(
                      api.POST("/corrections/{correctionId}/reject", { params, body: { reason } }),
                    );
                    await finish("It was turned down. Nothing changed in the books.");
                  }}
                />
              )}
              {open?.name === "withdraw" && (
                <ActionDialog
                  title="Take this request back?"
                  confirm="Take back"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/corrections/{correctionId}/withdraw", { params }));
                    await finish("The request was taken back.");
                  }}
                >
                  <p>Nothing changes in the books.</p>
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
    <Section title="Approval">
      <ul className="space-y-2">
        {decisions.map((decision) => {
          const on = decision.decided_at && formatDateTime(decision.decided_at);
          return (
            <li key={decision.requested_at}>
              {
                {
                  pending: `${decision.requested_by} asked for approval on ${formatDateTime(decision.requested_at)}.`,
                  approved: `${decision.decided_by} approved it on ${on}, as ${decision.requested_by} had asked.`,
                  rejected: `${decision.decided_by} ${turnedDown} on ${on}: ${decision.reason}`,
                  withdrawn: `${decision.decided_by} took the request back on ${on}.`,
                }[decision.status]
              }
            </li>
          );
        })}
      </ul>
    </Section>
  );
}
