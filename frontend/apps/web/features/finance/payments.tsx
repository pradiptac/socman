"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useDeferredValue, useState } from "react";

import { ActionDialog, Done } from "@/components/forms";
import { Button, Loaded, LoadMore, Notice, PageHeader, Panel, Section } from "@/components/ui";
import { api, call, type Payment } from "@/lib/api/client";
import { formatDay, formatMoney } from "@/lib/format";
import { t, tx } from "@/lib/language";
import { seesDues } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { AskToUndo, PayBack } from "./ask-correction";
import { PaymentTable } from "./bill-table";
import { ReportsWaiting } from "./claims";
import { AccountsTabs, InBook } from "./frame";
import { usePayments } from "./lists";
import { RecordPayment } from "./record-payment";
import { Amounts, PrintButton, Sheet } from "./sheet";
import { methods } from "./words";

export function Payments() {
  const { may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{ name: "pay" }>();
  const [typed, setTyped] = useState("");
  const search = useDeferredValue(typed.trim());
  return (
    <InBook title={t("Payments")}>
      {(book) => (
        <>
          <PageHeader
            title={t("Payments")}
            intro={t(
              "What units have paid. A payment settles the oldest bill first, and the rest counts for the next.",
            )}
            action={
              <div className="flex flex-wrap items-center gap-x-5 gap-y-3">
                <Link href="/payment-reports" className="link">
                  {t("Reported payments")}
                </Link>
                <Link href="/deposits" className="link">
                  {t("Deposits")}
                </Link>
                {may("finance.payment.record") && (
                  <Button variant="primary" onClick={() => show({ name: "pay" })}>
                    <Plus aria-hidden />
                    {t("Record a payment")}
                  </Button>
                )}
              </div>
            }
          />
          <Done message={done} />
          <ReportsWaiting bookId={book.id} />
          <input
            type="search"
            aria-label={t("Search payments")}
            placeholder={t("Number, unit, name or reference")}
            className="control mb-4 max-w-sm"
            value={typed}
            onChange={(event) => setTyped(event.target.value)}
          />
          <Found bookId={book.id} currency={book.currency} search={search} />
          {open && <RecordPayment book={book} onClose={close} onDone={finish} />}
        </>
      )}
    </InBook>
  );
}

function Found({ bookId, currency, search }: { bookId: string; currency: string; search: string }) {
  const payments = usePayments(bookId, { search: search || undefined });
  return (
    <Loaded query={payments}>
      {(rows) => (
        <Panel>
          <PaymentTable
            rows={rows}
            currency={currency}
            units
            empty={search ? t("No payment matches.") : t("No payment is recorded yet.")}
          />
          <LoadMore query={payments} words={t("Show earlier payments")} />
        </Panel>
      )}
    </Loaded>
  );
}

export function Receipt({ id }: { id: string }) {
  const { can, may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{
    name: "undo" | "refund" | "free";
    payment: Payment;
  }>();
  const office = seesDues(can);
  const query = useQuery({
    queryKey: ["payment", id],
    queryFn: async () =>
      (await call(api.GET("/payments/{paymentId}", { params: { path: { paymentId: id } } }))).data,
  });
  return (
    <>
      {office && <AccountsTabs />}
      <Loaded query={query}>
        {(payment) => {
          const money = (minor: number) => formatMoney(minor, payment.currency);
          const waits = payment.correction_id;
          const asks = may("finance.correction.request") && payment.status === "received" && !waits;
          return (
            <>
              <div className="mb-6 flex flex-wrap items-center justify-between gap-x-6 gap-y-3 print:hidden">
                <Link href={office ? "/payments" : "/my-bills"} className="link">
                  {office ? t("All payments") : t("Your bills")}
                </Link>
                <div className="flex flex-wrap gap-3">
                  {asks && payment.refunded_minor === 0 && (
                    <Button onClick={() => show({ name: "undo", payment })}>
                      {t("Undo this payment")}
                    </Button>
                  )}
                  {may("finance.payment.record") &&
                    office &&
                    payment.status === "received" &&
                    payment.purpose && (
                      <Button onClick={() => show({ name: "free", payment })}>
                        {t("Use it for every bill")}
                      </Button>
                    )}
                  {asks && payment.left_minor > 0 && (
                    <Button onClick={() => show({ name: "refund", payment })}>
                      {t("Pay back")}
                    </Button>
                  )}
                  <PrintButton />
                </div>
              </div>
              <div className="print:hidden">
                <Done message={done} />
                {office && waits && (
                  <div className="mb-6">
                    <Notice tone="warning">
                      {tx(
                        "A correction of this payment waits for a decision. <1>See the request</1>",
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
                issuer={payment.issuer}
                logo={{ bookId: payment.book_id, of: payment.logo }}
                name={t("Receipt {number}", { number: payment.number })}
                badge={payment.status === "reversed" ? [t("Undone"), true] : undefined}
                facts={[
                  [t("Received from"), payment.payer],
                  [t("For unit"), payment.unit_code],
                  [t("Date"), formatDay(payment.received_on)],
                  [
                    t("Paid by"),
                    [methods[payment.method], payment.reference].filter(Boolean).join(", "),
                  ],
                  ...(payment.purpose
                    ? [[t("Only for"), payment.purpose] as [string, string]]
                    : []),
                ]}
              >
                <Amounts
                  rows={[
                    ...payment.allocations.map((part) => ({
                      label: (
                        <>
                          {tx(
                            "For <1>bill {number}</1>, {title}",
                            { number: part.invoice_label, title: part.invoice_title },
                            {
                              1: (inner) => (
                                <Link href={`/bills/${part.invoice_id}`} className="link">
                                  {inner}
                                </Link>
                              ),
                            },
                          )}
                        </>
                      ),
                      amount: money(part.amount_minor),
                    })),
                    ...(payment.refunded_minor > 0
                      ? [{ label: t("Paid back"), amount: money(payment.refunded_minor) }]
                      : []),
                    ...(payment.left_minor > 0
                      ? [
                          {
                            label: payment.purpose
                              ? t("Paid ahead, kept for {purpose}", { purpose: payment.purpose })
                              : t("Paid ahead, counts for the next bills"),
                            amount: money(payment.left_minor),
                          },
                        ]
                      : []),
                    {
                      label: t("Amount received"),
                      amount: money(payment.amount_minor),
                      strong: true,
                    },
                  ]}
                />
                {payment.status === "reversed" && (
                  <p className="mt-6">
                    {t(
                      "This payment was undone and settles nothing. The bills it had paid are open again.",
                    )}
                  </p>
                )}
              </Sheet>
              {office && (
                <div className="mt-8 print:hidden">
                  <Section title={t("In the books")}>
                    <ul className="space-y-2">
                      <li>
                        {t("{recorded_by} recorded it in “{money_account}”.{note}", {
                          recorded_by: payment.recorded_by,
                          money_account: payment.money_account,
                          note: payment.note && t(" Note: {note}", { note: payment.note }),
                        })}
                      </li>
                      {payment.entry_id && can("finance.journal.view") && (
                        <li>
                          <Link href={`/entries/${payment.entry_id}`} className="link">
                            {t("Its entry")}
                          </Link>
                        </li>
                      )}
                    </ul>
                  </Section>
                </div>
              )}
              {open?.name === "undo" && (
                <AskToUndo
                  bookId={payment.book_id}
                  kind="payment"
                  subjectId={payment.id}
                  title={t("Undo payment {number}?", { number: payment.number })}
                  onClose={close}
                  onDone={finish}
                >
                  <p>
                    {t(
                      "Such as for a cheque that was returned, or a payment of another unit. The bills it settled are open again.",
                    )}
                  </p>
                </AskToUndo>
              )}
              {open?.name === "free" && (
                <ActionDialog
                  title={t("Use this money for every bill?")}
                  confirm={t("Use it for every bill")}
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(
                      api.POST("/payments/{paymentId}/free", {
                        params: { path: { paymentId: payment.id } },
                      }),
                    );
                    await finish(t("It counts for every bill now."));
                  }}
                >
                  <p>
                    {t(
                      "It was kept for “{purpose}”. What is left pays the oldest open bills at once. The owners get a message.",
                      { purpose: payment.purpose },
                    )}
                  </p>
                </ActionDialog>
              )}
              {open?.name === "refund" && (
                <PayBack
                  kind="refund"
                  of={open.payment}
                  name={`payment ${open.payment.number}`}
                  onClose={close}
                  onDone={finish}
                >
                  <p>
                    {t(
                      "{left_minor} of this payment settled no bill yet. Send the money only after someone else has approved it.",
                      { left_minor: money(open.payment.left_minor) },
                    )}
                  </p>
                </PayBack>
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}
