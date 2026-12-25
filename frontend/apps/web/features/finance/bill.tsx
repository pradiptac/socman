"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useDeferredValue, useState } from "react";

import { Done } from "@/components/forms";
import {
  Button,
  Loaded,
  LoadMore,
  Notice,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { formatDay, formatMoney } from "@/lib/format";
import { seesDues } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { BillTable } from "./bill-table";
import { AskToUndo } from "./ask-correction";
import { AccountsTabs, InBook } from "./frame";
import { useBills } from "./lists";
import { Amounts, PrintButton, Sheet } from "./sheet";
import { billName, billStatus, methods } from "./words";

const states = [
  ["", "All bills"],
  ["open", "Not fully paid"],
  ["overdue", "Late"],
  ["paid", "Paid"],
  ["cancelled", "Cancelled"],
] as const;

/** Every bill that was sent, for the office. */
export function Bills() {
  const [typed, setTyped] = useState("");
  const [state, setState] = useState<(typeof states)[number][0]>("");
  const search = useDeferredValue(typed.trim());
  return (
    <InBook title="Bills">
      {(book) => (
        <>
          <PageHeader title="Bills" intro="Every bill that was sent, newest first." />
          <div className="mb-4 flex flex-wrap gap-3">
            <input
              type="search"
              aria-label="Search bills"
              placeholder="Number of the bill, unit or name"
              className="control max-w-sm"
              value={typed}
              onChange={(event) => setTyped(event.target.value)}
            />
            <select
              aria-label="Which bills"
              className="control max-w-48"
              value={state}
              onChange={(event) => setState(event.target.value as typeof state)}
            >
              {states.map(([value, words]) => (
                <option key={value} value={value}>
                  {words}
                </option>
              ))}
            </select>
          </div>
          <FoundBills
            bookId={book.id}
            currency={book.currency}
            filter={{ search: search || undefined, state: state || undefined }}
          />
        </>
      )}
    </InBook>
  );
}

function FoundBills({
  bookId,
  currency,
  filter,
}: {
  bookId: string;
  currency: string;
  filter: Parameters<typeof useBills>[1];
}) {
  const bills = useBills(bookId, filter);
  return (
    <Loaded query={bills}>
      {(rows) => (
        <Panel>
          <BillTable rows={rows} currency={currency} units empty="No bill matches." />
          <LoadMore query={bills} words="Show earlier bills" />
        </Panel>
      )}
    </Loaded>
  );
}

export function BillDetails({ id }: { id: string }) {
  const { can, may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{ name: "cancel" }>();
  const office = seesDues(can);
  const query = useQuery({
    queryKey: ["bill", id],
    queryFn: async () =>
      (await call(api.GET("/invoices/{invoiceId}", { params: { path: { invoiceId: id } } }))).data,
  });
  return (
    <>
      {office && <AccountsTabs />}
      <Loaded query={query}>
        {(bill) => {
          const money = (minor: number) => formatMoney(minor, bill.currency);
          const left = bill.total_minor - bill.paid_minor;
          const waits = bill.correction_id;
          return (
            <>
              <div className="mb-6 flex flex-wrap items-center justify-between gap-x-6 gap-y-3 print:hidden">
                <Link href={office ? `/dues/${bill.unit_id}` : "/my-bills"} className="link">
                  {office ? `Dues of ${bill.unit_code}` : "Your bills"}
                </Link>
                <div className="flex flex-wrap gap-3">
                  {may("finance.correction.request") && bill.status === "published" && !waits && (
                    <Button onClick={() => show({ name: "cancel" })}>Cancel this bill</Button>
                  )}
                  <PrintButton />
                </div>
              </div>
              <div className="print:hidden">
                <Done message={done} />
                {office && waits && (
                  <div className="mb-6">
                    <Notice tone="warning">
                      Someone asked to cancel this bill.{" "}
                      <Link href={`/corrections/${waits}`} className="link">
                        See the request
                      </Link>
                    </Notice>
                  </div>
                )}
              </div>
              <Sheet
                issuer={bill.issuer}
                name={bill.number === null ? bill.title : `Bill ${bill.number}`}
                badge={billStatus(bill)}
                facts={[
                  ["For", bill.title],
                  ["Unit", bill.unit_code],
                  ["To", bill.bill_to ?? "The owner"],
                  ["Date", formatDay(bill.issue_on)],
                  ["Pay by", formatDay(bill.due_on)],
                ]}
              >
                <Amounts
                  rows={[
                    ...bill.lines.map((line) => ({
                      label: line.description,
                      amount: money(line.amount_minor),
                    })),
                    { label: "Total", amount: money(bill.total_minor), strong: true },
                    ...bill.payments.map((payment) => ({
                      label: (
                        <>
                          <Link href={`/payments/${payment.payment_id}`} className="link">
                            Receipt {payment.payment_number}
                          </Link>
                          , {methods[payment.method].toLowerCase()} on{" "}
                          {formatDay(payment.received_on)}
                        </>
                      ),
                      amount: money(-payment.amount_minor),
                    })),
                    ...(bill.status === "published"
                      ? [{ label: "Left to pay", amount: money(left), strong: true as const }]
                      : []),
                  ]}
                />
                {bill.status === "cancelled" && (
                  <p className="mt-6">This bill was cancelled. There is nothing to pay.</p>
                )}
                {bill.status === "published" && left > 0 && bill.payment_details && (
                  <div className="mt-8">
                    <h2 className="mb-1 text-lg">How to pay</h2>
                    <Prose>{bill.payment_details}</Prose>
                  </div>
                )}
              </Sheet>
              {office && (bill.run_id || bill.entry_id) && (
                <div className="mt-8 print:hidden">
                  <Section title="In the books">
                    <ul className="flex flex-wrap gap-x-8 gap-y-2">
                      {bill.run_id && (
                        <li>
                          <Link href={`/billing/${bill.run_id}`} className="link">
                            All bills that were sent with it
                          </Link>
                        </li>
                      )}
                      {bill.entry_id && can("finance.journal.view") && (
                        <li>
                          <Link href={`/entries/${bill.entry_id}`} className="link">
                            Its entry
                          </Link>
                        </li>
                      )}
                    </ul>
                  </Section>
                </div>
              )}
              {open && (
                <AskToUndo
                  bookId={bill.book_id}
                  kind="invoice"
                  subjectId={bill.id}
                  title={`Cancel ${billName(bill)}?`}
                  onClose={close}
                  onDone={finish}
                >
                  <p>
                    What was already paid for it stays with the unit and counts for its next bills.
                  </p>
                </AskToUndo>
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}
