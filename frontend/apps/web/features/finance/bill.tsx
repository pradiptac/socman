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
import { t, tx } from "@/lib/language";
import { seesDues } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";

import { BillTable } from "./bill-table";
import { AskToUndo, ReduceBill } from "./ask-correction";
import { ReportPayment } from "./claims";
import { useDues } from "./data";
import { AccountsTabs, InBook } from "./frame";
import { useBills } from "./lists";
import { PayByUPI } from "./pay-by-upi";
import { Amounts, PrintButton, Sheet } from "./sheet";
import { billName, billStatus, paidBy } from "./words";

const states = () =>
  [
    ["", t("All bills")],
    ["open", t("Not fully paid")],
    ["overdue", t("Late")],
    ["paid", t("Paid")],
    ["cancelled", t("Cancelled")],
  ] as const;

/** Every bill that was sent, for the office. */
export function Bills() {
  const [typed, setTyped] = useState("");
  const [state, setState] = useState<ReturnType<typeof states>[number][0]>("");
  const search = useDeferredValue(typed.trim());
  return (
    <InBook title={t("Bills")}>
      {(book) => (
        <>
          <PageHeader title={t("Bills")} intro={t("Every bill that was sent, newest first.")} />
          <div className="mb-4 flex flex-wrap gap-3">
            <input
              type="search"
              aria-label={t("Search bills")}
              placeholder={t("Number of the bill, unit or name")}
              className="control max-w-sm"
              value={typed}
              onChange={(event) => setTyped(event.target.value)}
            />
            <select
              aria-label={t("Which bills")}
              className="control max-w-48"
              value={state}
              onChange={(event) => setState(event.target.value as typeof state)}
            >
              {states().map(([value, words]) => (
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
          <BillTable rows={rows} currency={currency} units empty={t("No bill matches.")} />
          <LoadMore query={bills} words={t("Show earlier bills")} />
        </Panel>
      )}
    </Loaded>
  );
}

export function BillDetails({ id }: { id: string }) {
  const { can, may } = useCurrent();
  const openNew = useOpenNew();
  const { open, done, show, close, finish } = useDialogs<{
    name: "cancel" | "reduce" | "report";
  }>();
  const office = seesDues(can);
  const query = useQuery({
    queryKey: ["bill", id],
    queryFn: async () =>
      (await call(api.GET("/invoices/{invoiceId}", { params: { path: { invoiceId: id } } }))).data,
  });
  // Whoever works in the office sees every bill, and reports payments only for a unit of their own.
  const mayReport = may("finance.payment.report");
  const own = useDues({ mine: true }, mayReport);
  return (
    <>
      {office && <AccountsTabs />}
      <Loaded query={query}>
        {(bill) => {
          const reports =
            mayReport &&
            bill.status === "published" &&
            bill.open_minor > 0 &&
            !!own.data?.units.some((unit) => unit.unit_id === bill.unit_id);
          const money = (minor: number) => formatMoney(minor, bill.currency);
          const left = bill.open_minor;
          const waits = bill.correction_id;
          const changes =
            may("finance.correction.request") && bill.status === "published" && !waits;
          return (
            <>
              <div className="mb-6 flex flex-wrap items-center justify-between gap-x-6 gap-y-3 print:hidden">
                <Link href={office ? `/dues/${bill.unit_id}` : "/my-bills"} className="link">
                  {office
                    ? t("Dues of {unit_code}", { unit_code: bill.unit_code })
                    : t("Your bills")}
                </Link>
                <div className="flex flex-wrap gap-3">
                  {changes && bill.credited_minor < bill.total_minor && (
                    <Button onClick={() => show({ name: "reduce" })}>
                      {t("Take something off")}
                    </Button>
                  )}
                  {changes && bill.credited_minor === 0 && (
                    <Button onClick={() => show({ name: "cancel" })}>
                      {t("Cancel this bill")}
                    </Button>
                  )}
                  <PrintButton />
                  {reports && (
                    <Button variant="primary" onClick={() => show({ name: "report" })}>
                      {t("I have paid this")}
                    </Button>
                  )}
                </div>
              </div>
              <div className="print:hidden">
                <Done message={done} />
                {office && waits && (
                  <div className="mb-6">
                    <Notice tone="warning">
                      {tx(
                        "Someone asked to change this bill. <1>See the request</1>",
                        {},
                        {
                          1: (inner) => (
                            <Link href={`/corrections/${waits}`} className="link">
                              {inner}
                            </Link>
                          ),
                        },
                      )}
                    </Notice>
                  </div>
                )}
              </div>
              <Sheet
                issuer={bill.issuer}
                logo={{ bookId: bill.book_id, of: bill.look.has_logo ? "book" : "society" }}
                look={bill.look}
                name={bill.label === null ? bill.title : t("Bill {number}", { number: bill.label })}
                badge={billStatus(bill)}
                facts={[
                  [t("For"), bill.title],
                  [t("Unit"), bill.unit_code],
                  [t("To"), bill.bill_to ?? t("The owner")],
                  [t("Date"), formatDay(bill.issue_on)],
                  [t("Pay by"), formatDay(bill.due_on)],
                ]}
              >
                <Amounts
                  rows={[
                    ...bill.lines.map((line) => ({
                      label: line.description,
                      amount: money(line.amount_minor),
                    })),
                    { label: t("Total"), amount: money(bill.total_minor), strong: true },
                    ...bill.reductions.map((reduction) => ({
                      label: (
                        <>
                          {reduction.kind === "discount"
                            ? t("Discount {number}", { number: reduction.number })
                            : t("Credit note {number}", { number: reduction.number })}
                          <span className="block text-sm text-muted-foreground">
                            {reduction.reason}
                          </span>
                        </>
                      ),
                      amount: money(-reduction.amount_minor),
                    })),
                    ...bill.payments.map((payment) => ({
                      label: (
                        <>
                          {tx(
                            "<1>Receipt {payment_number}</1>, {value} on {received_on}",
                            {
                              payment_number: payment.payment_number,
                              value: paidBy(payment.method),
                              received_on: formatDay(payment.received_on),
                            },
                            {
                              1: (inner) => (
                                <Link href={`/payments/${payment.payment_id}`} className="link">
                                  {inner}
                                </Link>
                              ),
                            },
                          )}
                        </>
                      ),
                      amount: money(-payment.amount_minor),
                    })),
                    ...(bill.status === "published"
                      ? [{ label: t("Left to pay"), amount: money(left), strong: true as const }]
                      : []),
                  ]}
                />
                {bill.status === "cancelled" && (
                  <p className="mt-6">{t("This bill was cancelled. There is nothing to pay.")}</p>
                )}
                {bill.upi && <PayByUPI upi={bill.upi} amount={money(left)} />}
                {bill.status === "published" && left > 0 && bill.payment_details && (
                  <div className="mt-8">
                    <h2 className="mb-1 text-lg">
                      {bill.upi ? t("Or pay this way") : t("How to pay")}
                    </h2>
                    <Prose>{bill.payment_details}</Prose>
                  </div>
                )}
              </Sheet>
              {office && (bill.run_id || bill.entry_id) && (
                <div className="mt-8 print:hidden">
                  <Section title={t("In the books")}>
                    <ul className="flex flex-wrap gap-x-8 gap-y-2">
                      {bill.run_id && (
                        <li>
                          <Link href={`/billing/${bill.run_id}`} className="link">
                            {t("All bills that were sent with it")}
                          </Link>
                        </li>
                      )}
                      {bill.entry_id && can("finance.journal.view") && (
                        <li>
                          <Link href={`/entries/${bill.entry_id}`} className="link">
                            {t("Its entry")}
                          </Link>
                        </li>
                      )}
                    </ul>
                  </Section>
                </div>
              )}
              {open?.name === "reduce" && (
                <ReduceBill bill={bill} onClose={close} onDone={finish} />
              )}
              {open?.name === "report" && (
                <ReportPayment
                  bookId={bill.book_id}
                  currency={bill.currency}
                  units={[{ id: bill.unit_id, code: bill.unit_code }]}
                  bill={bill}
                  onClose={close}
                  onDone={(claim) => openNew(`/payment-reports/${claim}`)}
                />
              )}
              {open?.name === "cancel" && (
                <AskToUndo
                  bookId={bill.book_id}
                  kind="invoice"
                  subjectId={bill.id}
                  title={t("Cancel {value}?", { value: billName(bill) })}
                  onClose={close}
                  onDone={finish}
                >
                  <p>
                    {t(
                      "What was already paid for it stays with the unit and counts for its next bills.",
                    )}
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
