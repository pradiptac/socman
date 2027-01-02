"use client";

import type { ReactNode } from "react";
import { z } from "zod";

import { FormDialog, Input, ReasonDialog, Select, TextArea } from "@/components/forms";
import { choices, codesOf } from "@/features/property/words";
import {
  api,
  call,
  type Bill,
  type Deposit,
  type NewCorrection,
  type Payment,
} from "@/lib/api/client";
import { chosen, money, optionalMoney, optionalText, text, useIdempotencyKey } from "@/lib/forms";
import { formatMoney, typedMoney } from "@/lib/format";

import { useAccounts, useBook, useMoneyAccounts } from "./data";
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
  kind: "invoice" | "payment" | "expense" | "journal" | "deposit" | "payer_bill" | "payer_payment";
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

/** Pays back what is left of a payment, or a deposit. */
export function PayBack({
  kind,
  of,
  name,
  children,
  onClose,
  onDone,
}: {
  kind: "refund" | "deposit_return";
  of: Pick<Payment, "id" | "book_id" | "currency" | "method"> & { left_minor: number };
  /** Such as "payment 12". */
  name: string;
  children: ReactNode;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const accounts = useMoneyAccounts(of.book_id);
  if (!accounts.data) return null;
  const { currency } = of;
  return (
    <FormDialog
      title={`Pay back from ${name}`}
      schema={refundForm(currency)}
      defaults={{
        amount_minor: typedMoney(of.left_minor, currency),
        money_account_id: "",
        method: of.method,
        reference: "",
        reason: "",
      }}
      save="Ask for approval"
      onClose={onClose}
      onSave={async (values, key) => {
        await send(of.book_id, { ...values, kind, subject_id: of.id }, key);
        await onDone(asked);
      }}
    >
      {(form) => (
        <>
          {children}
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

const keepForm = (currency: string) =>
  z.object({
    amount_minor: money(currency),
    account_id: chosen("Choose which income this becomes."),
    reason: text(500),
  });

/** What the society keeps of a deposit, such as for damage, becomes its income. */
export function KeepDeposit({
  deposit,
  onClose,
  onDone,
}: {
  deposit: Deposit;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const accounts = useAccounts(deposit.book_id);
  if (!accounts.data) return null;
  const { currency } = deposit;
  return (
    <FormDialog
      title={`Keep from deposit ${deposit.number}`}
      schema={keepForm(currency)}
      defaults={{ amount_minor: "", account_id: "", reason: "" }}
      save="Ask for approval"
      onClose={onClose}
      onSave={async (values, key) => {
        await send(
          deposit.book_id,
          { ...values, kind: "deposit_keep", subject_id: deposit.id },
          key,
        );
        await onDone(asked);
      }}
    >
      {(form) => (
        <>
          <p>
            Such as for damage that the society has repaired.{" "}
            {formatMoney(deposit.held_minor, currency)} is left. The owner reads your reason once
            someone else has approved it.
          </p>
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Input
              form={form}
              name="amount_minor"
              inputMode="decimal"
              label={`Amount in ${currency}`}
            />
            <Select
              form={form}
              name="account_id"
              label="Becomes this income"
              empty="Choose one"
              options={accounts.data
                .filter((account) => account.status === "active" && account.type === "income")
                .map((account) => [account.id, account.name])}
            />
          </div>
          <TextArea form={form} name="reason" label="Reason" rows={3} />
        </>
      )}
    </FormDialog>
  );
}

const reductions = {
  credit_note: "Something on it is wrong",
  discount: "It is right, but we charge less",
};

const reduceForm = (currency: string, lines: Bill["lines"]) =>
  z
    .object({
      kind: z.enum(codesOf(reductions)),
      amounts: z.array(optionalMoney(currency)),
      reason: text(500),
    })
    .superRefine(({ amounts }, ctx) => {
      amounts.forEach((minor, i) => {
        if (minor && minor > lines[i]!.amount_minor - lines[i]!.credited_minor) {
          ctx.addIssue({
            code: "custom",
            path: ["amounts", i],
            message: "This is more than what is left of it.",
          });
        }
      });
      if (!amounts.some(Boolean)) {
        ctx.addIssue({
          code: "custom",
          path: ["amounts", 0],
          message: "Enter at least one amount.",
        });
      }
    });

/** Takes something off a bill that was sent, line by line. The bill itself stays as it is. */
export function ReduceBill({
  bill,
  onClose,
  onDone,
}: {
  bill: Bill;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const book = useBook();
  if (!book.data) return null;
  const limit = book.data.own_entry_limit_minor;
  const { currency } = bill;
  const lines = bill.lines.filter((line) => line.amount_minor > line.credited_minor);
  return (
    <FormDialog
      title={`Take something off bill ${bill.label}`}
      schema={reduceForm(currency, lines)}
      defaults={{ kind: "credit_note", amounts: lines.map(() => ""), reason: "" }}
      save="Take it off"
      onClose={onClose}
      onSave={async ({ kind, amounts, reason }, key) => {
        const { data } = await send(
          bill.book_id,
          {
            kind,
            subject_id: bill.id,
            reason,
            lines: lines.flatMap((line, i) =>
              amounts[i] ? [{ line_id: line.id, amount_minor: amounts[i] }] : [],
            ),
          },
          key,
        );
        const made = await call(
          api.GET("/corrections/{correctionId}", { params: { path: { correctionId: data.id } } }),
        );
        await onDone(
          made.data.status === "approved"
            ? "The bill is lower now, and the owner gets a message."
            : asked,
        );
      }}
    >
      {(form) => (
        <>
          <Select form={form} name="kind" label="Why" options={choices(reductions)} />
          <fieldset className="space-y-3">
            <legend className="font-medium">Take off, in {currency}</legend>
            {lines.map((line, i) => (
              <Input
                key={line.id}
                form={form}
                name={`amounts.${i}`}
                inputMode="decimal"
                label={line.description}
                hint={`${formatMoney(line.amount_minor - line.credited_minor, currency)} at most`}
              />
            ))}
          </fieldset>
          <TextArea
            form={form}
            name="reason"
            label="Reason"
            hint="It stands on the bill, so the owner reads it."
            rows={3}
          />
          <p className="text-sm text-muted-foreground">
            {limit > 0
              ? `Up to ${formatMoney(limit, currency)} for one bill it counts at once. Above that, someone else has to approve it.`
              : "Someone else has to approve it."}{" "}
            If there is a tax on the bill, ask your accountant whether it goes down as well.
          </p>
        </>
      )}
    </FormDialog>
  );
}
