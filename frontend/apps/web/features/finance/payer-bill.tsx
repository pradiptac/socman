"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { z } from "zod";

import { Done, FormDialog, Input, Select } from "@/components/forms";
import { Badge, Button, Loaded, Notice, Panel, Section } from "@/components/ui";
import { choices, codesOf } from "@/features/property/words";
import { api, call, type PayerBill } from "@/lib/api/client";
import { chosen, day, money, optionalText } from "@/lib/forms";
import { formatDate, formatDay, formatMoney, today, typedMoney } from "@/lib/format";
import { t, tx } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";
import { accountName } from "@/lib/standard-names";

import { AskToUndo, ReduceBill } from "./ask-correction";
import { useBooks, useMoneyAccounts } from "./data";
import { AccountsTabs } from "./frame";
import { payerBillStatus } from "./payer-status";
import { Amounts, PrintButton, Sheet } from "./sheet";
import { methods, paidBy } from "./words";

/** A bill for a shop or other, laid out so that it can be printed and handed over. */
export function PayerBillDetails({ id }: { id: string }) {
  const { may, can } = useBooks();
  const { open, done, show, close, finish } = useDialogs<{
    name: "pay" | "cancel" | "undo" | "lower";
    payment?: PayerBill["payments"][number];
  }>();
  const query = useQuery({
    queryKey: ["payer-bill", id],
    queryFn: async () =>
      (await call(api.GET("/payer-bills/{payerBillId}", { params: { path: { payerBillId: id } } })))
        .data,
  });
  return (
    <>
      <AccountsTabs />
      <Loaded query={query}>
        {(bill) => {
          const amount = (minor: number) => formatMoney(minor, bill.currency);
          const sent = bill.status === "published";
          const asks = may("finance.correction.request");
          const received = bill.payments.filter((payment) => payment.status === "received");
          return (
            <>
              <div className="mb-6 flex flex-wrap items-center justify-between gap-x-6 gap-y-3 print:hidden">
                <Link href={`/payers/${bill.payer_id}`} className="link">
                  {bill.bill_to}
                </Link>
                <div className="flex flex-wrap gap-3">
                  {asks && sent && !bill.correction_id && bill.open_minor > 0 && (
                    <Button onClick={() => show({ name: "lower" })}>
                      {t("Take something off")}
                    </Button>
                  )}
                  {asks &&
                    sent &&
                    !bill.correction_id &&
                    received.length === 0 &&
                    bill.credited_minor === 0 && (
                      <Button onClick={() => show({ name: "cancel" })}>
                        {t("Cancel this bill")}
                      </Button>
                    )}
                  {bill.label && <PrintButton />}
                  {sent && bill.open_minor > 0 && may("finance.payment.record") && (
                    <Button variant="primary" onClick={() => show({ name: "pay" })}>
                      {t("Record a payment")}
                    </Button>
                  )}
                </div>
              </div>
              <div className="print:hidden">
                <Done message={done} />
                {bill.correction_id && (
                  <div className="mb-6">
                    <Notice tone="warning">
                      {tx(
                        "Someone asked to cancel or lower this bill. <1>See the request</1>",
                        {},
                        {
                          1: (inner) => (
                            <Link href={`/corrections/${bill.correction_id}`} className="link">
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
                logo={{ bookId: bill.book_id, of: bill.logo }}
                name={
                  bill.label
                    ? t("Bill {label}", { label: bill.label })
                    : t("Bill without a number yet")
                }
                badge={payerBillStatus(bill)}
                facts={[
                  [t("For"), bill.title],
                  [t("To"), bill.bill_to],
                  ...(bill.address
                    ? [
                        [
                          t("Address"),
                          <span key="address" className="whitespace-pre-line">
                            {bill.address}
                          </span>,
                        ] as [string, React.ReactNode],
                      ]
                    : []),
                  ...(bill.tax_number
                    ? [[t("Their tax number"), bill.tax_number] as [string, string]]
                    : []),
                  [t("Date"), formatDay(bill.issue_on)],
                  [t("Pay by"), formatDay(bill.due_on)],
                ]}
              >
                <Amounts
                  rows={[
                    ...bill.lines.map((line) => ({
                      label: line.description,
                      amount: amount(line.amount_minor),
                    })),
                    { label: t("Total"), amount: amount(bill.total_minor), strong: true as const },
                    ...bill.reductions.map((reduction) => ({
                      label: (
                        <>
                          {t("Taken off on {day}", { day: formatDate(reduction.decided_at) })}
                          <span className="block text-sm text-muted-foreground">
                            {reduction.reason}
                          </span>
                        </>
                      ),
                      amount: amount(-reduction.amount_minor),
                    })),
                    ...received.map((payment) => ({
                      label: t("Paid by {value} on {received_on}", {
                        value: paidBy(payment.method),
                        received_on: formatDay(payment.received_on),
                      }),
                      amount: amount(-payment.amount_minor),
                    })),
                    ...(sent
                      ? [
                          {
                            label: t("Left to pay"),
                            amount: amount(bill.open_minor),
                            strong: true as const,
                          },
                        ]
                      : []),
                  ]}
                />
                {bill.status === "cancelled" && (
                  <p className="mt-6">{t("This bill was cancelled. There is nothing to pay.")}</p>
                )}
              </Sheet>
              <div className="mt-8 space-y-8 print:hidden">
                {bill.payments.length > 0 && (
                  <Section title={t("Payments")}>
                    <Panel>
                      <ul className="divide-y divide-border">
                        {bill.payments.map((payment) => (
                          <li
                            key={payment.id}
                            className="flex flex-wrap items-center justify-between gap-x-6 gap-y-1 px-4 py-3"
                          >
                            <p>
                              <span className="font-semibold">{amount(payment.amount_minor)}</span>{" "}
                              {payment.status === "reversed" && <Badge>{t("Undone")}</Badge>}
                              <span className="block text-sm text-muted-foreground">
                                {[
                                  formatDay(payment.received_on),
                                  methods[payment.method],
                                  payment.reference,
                                  payment.money_account,
                                ]
                                  .filter(Boolean)
                                  .join(", ")}
                              </span>
                            </p>
                            {payment.correction_id && payment.status === "received" ? (
                              <Link href={`/corrections/${payment.correction_id}`} className="link">
                                {t("Someone asked to undo it")}
                              </Link>
                            ) : (
                              asks &&
                              payment.status === "received" && (
                                <Button
                                  variant="quiet"
                                  onClick={() => show({ name: "undo", payment })}
                                >
                                  {t("Undo")}
                                  <span className="sr-only">
                                    {" "}
                                    {t("the payment of {value}", {
                                      value: amount(payment.amount_minor),
                                    })}
                                  </span>
                                </Button>
                              )
                            )}
                          </li>
                        ))}
                      </ul>
                    </Panel>
                  </Section>
                )}
                <ul className="flex flex-wrap gap-x-8 gap-y-2">
                  <li>
                    <Link href={`/payers/bills/${bill.run_id}`} className="link">
                      {t("Who prepared and approved it")}
                    </Link>
                  </li>
                  {bill.entry_id && can("finance.journal.view") && (
                    <li>
                      <Link href={`/entries/${bill.entry_id}`} className="link">
                        {t("Its entry in the books")}
                      </Link>
                    </li>
                  )}
                </ul>
              </div>
              {open?.name === "pay" && <Pay bill={bill} onClose={close} onDone={finish} />}
              {open?.name === "lower" && (
                <ReduceBill bill={bill} ofPayer onClose={close} onDone={finish} />
              )}
              {open?.name === "cancel" && (
                <AskToUndo
                  bookId={bill.book_id}
                  kind="payer_bill"
                  subjectId={bill.id}
                  title={t("Cancel bill {label}?", { label: bill.label })}
                  onClose={close}
                  onDone={finish}
                />
              )}
              {open?.name === "undo" && open.payment && (
                <AskToUndo
                  bookId={bill.book_id}
                  kind="payer_payment"
                  subjectId={open.payment.id}
                  title={t("Undo the payment of {value}?", {
                    value: amount(open.payment.amount_minor),
                  })}
                  onClose={close}
                  onDone={finish}
                />
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}

const payForm = (currency: string) =>
  z
    .object({
      amount_minor: money(currency),
      received_on: day,
      money_account_id: chosen(t("Choose where the money arrived.")),
      method: z.enum(codesOf(methods)),
      reference: optionalText(80),
    })
    .refine((values) => values.method !== "cheque" || values.reference, {
      path: ["reference"],
      message: t("Enter the number of the cheque."),
    });

function Pay({
  bill,
  onClose,
  onDone,
}: {
  bill: PayerBill;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const accounts = useMoneyAccounts(bill.book_id);
  if (!accounts.data) return null;
  const usable = accounts.data.filter((account) => account.status === "active");
  return (
    <FormDialog
      title={t("Record a payment for bill {label}", { label: bill.label })}
      schema={payForm(bill.currency)}
      defaults={{
        amount_minor: typedMoney(bill.open_minor, bill.currency),
        received_on: today(),
        money_account_id: usable.length === 1 ? usable[0]!.id : "",
        method: "transfer",
        reference: "",
      }}
      save={t("Record payment")}
      onClose={onClose}
      onSave={async (body, key) => {
        await call(
          api.POST("/payer-bills/{payerBillId}/payments", {
            params: { path: { payerBillId: bill.id }, header: { "Idempotency-Key": key } },
            body,
          }),
        );
        await onDone(
          t("{amount_minor} was recorded.", {
            amount_minor: formatMoney(body.amount_minor, bill.currency),
          }),
        );
      }}
    >
      {(form) => (
        <>
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Input
              form={form}
              name="amount_minor"
              inputMode="decimal"
              label={t("Amount in {currency}", { currency: bill.currency })}
            />
            <Input form={form} name="received_on" type="date" label={t("Received on")} />
            <Select form={form} name="method" label={t("How")} options={choices(methods)} />
            <Select
              form={form}
              name="money_account_id"
              label={t("Arrived in")}
              empty={t("Choose one")}
              options={usable.map((account) => [account.id, accountName(account.name)])}
            />
          </div>
          <Input
            form={form}
            name="reference"
            label={
              form.watch("method") === "cheque" ? t("Cheque number") : t("Reference (optional)")
            }
          />
        </>
      )}
    </FormDialog>
  );
}
