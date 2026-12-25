"use client";

import type { ReactNode } from "react";
import { z } from "zod";

import { FormDialog, Input, ReasonDialog, Select, TextArea } from "@/components/forms";
import { choices, codesOf } from "@/features/property/words";
import { api, call, type NewCorrection, type Payment } from "@/lib/api/client";
import { chosen, money, optionalText, text, useIdempotencyKey } from "@/lib/forms";
import { formatMoney, typedMoney } from "@/lib/format";

import { useMoneyAccounts } from "./data";
import { methods } from "./words";

const send = (bookId: string, body: NewCorrection, key: string) =>
  call(
    api.POST("/books/{bookId}/corrections", {
      params: { path: { bookId }, header: { "Idempotency-Key": key } },
      body,
    }),
  );
const asked = "You asked for it. It happens once someone else approves.";

/** What was posted stays. Someone else decides whether its opposite is posted as well. */
export function AskToUndo({
  bookId,
  kind,
  subjectId,
  title,
  children,
  onClose,
  onDone,
}: {
  bookId: string;
  kind: Exclude<NewCorrection["kind"], "refund">;
  subjectId: string;
  title: string;
  children?: ReactNode;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const key = useIdempotencyKey();
  return (
    <ReasonDialog
      title={title}
      confirm="Ask for approval"
      onClose={onClose}
      onSave={async (reason) => {
        const body = { kind, subject_id: subjectId, reason };
        await send(bookId, body, key(body));
        await onDone(asked);
      }}
    >
      {children}
      <p>
        The original stays in the books, and an entry that cancels it is added next to it. Someone
        else has to approve that.
      </p>
    </ReasonDialog>
  );
}

const refundForm = (currency: string) =>
  z.object({
    amount_minor: money(currency),
    money_account_id: chosen("Choose where the money comes from."),
    method: z.enum(codesOf(methods)),
    reference: optionalText(80),
    reason: text(500),
  });

/** Pays back what is left of a payment. */
export function AskForRefund({
  payment,
  onClose,
  onDone,
}: {
  payment: Payment;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const accounts = useMoneyAccounts(payment.book_id);
  if (!accounts.data) return null;
  const { currency } = payment;
  return (
    <FormDialog
      title={`Pay back from payment ${payment.number}`}
      schema={refundForm(currency)}
      defaults={{
        amount_minor: typedMoney(payment.left_minor, currency),
        money_account_id: "",
        method: payment.method,
        reference: "",
        reason: "",
      }}
      save="Ask for approval"
      onClose={onClose}
      onSave={async (values, key) => {
        await send(payment.book_id, { ...values, kind: "refund", subject_id: payment.id }, key);
        await onDone(asked);
      }}
    >
      {(form) => (
        <>
          <p>
            {formatMoney(payment.left_minor, currency)} of this payment settled no bill yet. Send
            the money only after someone else has approved it.
          </p>
          <div className="grid gap-4 sm:grid-cols-2">
            <Input
              form={form}
              name="amount_minor"
              inputMode="decimal"
              label={`Amount in ${currency}`}
            />
            <Select form={form} name="method" label="How" options={choices(methods)} />
            <Select
              form={form}
              name="money_account_id"
              label="Paid from"
              empty="Choose one"
              options={accounts.data
                .filter((account) => account.status === "active")
                .map((account) => [account.id, account.name])}
            />
            <Input form={form} name="reference" label="Reference (optional)" />
          </div>
          <TextArea form={form} name="reason" label="Reason" rows={3} />
        </>
      )}
    </FormDialog>
  );
}
