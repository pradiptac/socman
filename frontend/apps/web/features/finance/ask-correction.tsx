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
import { t } from "@/lib/language";
import { accountName } from "@/lib/standard-names";

import { useAccounts, useBook, useMoneyAccounts } from "./data";
import { methods } from "./words";

const send = (bookId: string, body: NewCorrection, key: string) =>
  call(
    api.POST("/books/{bookId}/corrections", {
      params: { path: { bookId }, header: { "Idempotency-Key": key } },
      body,
    }),
  );
const asked = () => t("You asked for it. It happens once someone else approves.");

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
      confirm={t("Ask for approval")}
      onClose={onClose}
      onSave={async (reason) => {
        const body = { kind, subject_id: subjectId, reason };
        await send(bookId, body, key(body));
        await onDone(asked());
      }}
    >
      {children}
      <p>
        {t(
          "The original stays in the books, and an entry that cancels it is added next to it. Someone else has to approve that.",
        )}
      </p>
    </ReasonDialog>
  );
}

const refundForm = (currency: string) =>
  z.object({
    amount_minor: money(currency),
    money_account_id: chosen(t("Choose where the money comes from.")),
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
      title={t("Pay back from {name}", { name })}
      schema={refundForm(currency)}
      defaults={{
        amount_minor: typedMoney(of.left_minor, currency),
        money_account_id: "",
        method: of.method,
        reference: "",
        reason: "",
      }}
      save={t("Ask for approval")}
      onClose={onClose}
      onSave={async (values, key) => {
        await send(of.book_id, { ...values, kind, subject_id: of.id }, key);
        await onDone(asked());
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
              label={t("Amount in {currency}", { currency })}
            />
            <Select form={form} name="method" label={t("How")} options={choices(methods)} />
            <Select
              form={form}
              name="money_account_id"
              label={t("Paid from")}
              empty={t("Choose one")}
              options={accounts.data
                .filter((account) => account.status === "active")
                .map((account) => [account.id, accountName(account.name)])}
            />
            <Input form={form} name="reference" label={t("Reference (optional)")} />
          </div>
          <TextArea form={form} name="reason" label={t("Reason")} rows={3} />
        </>
      )}
    </FormDialog>
  );
}

const keepForm = (currency: string) =>
  z.object({
    amount_minor: money(currency),
    account_id: chosen(t("Choose which income this becomes.")),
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
      title={t("Keep from deposit {number}", { number: deposit.number })}
      schema={keepForm(currency)}
      defaults={{ amount_minor: "", account_id: "", reason: "" }}
      save={t("Ask for approval")}
      onClose={onClose}
      onSave={async (values, key) => {
        await send(
          deposit.book_id,
          { ...values, kind: "deposit_keep", subject_id: deposit.id },
          key,
        );
        await onDone(asked());
      }}
    >
      {(form) => (
        <>
          <p>
            {t(
              "Such as for damage that the society has repaired. {held_minor} is left. The owner reads your reason once someone else has approved it.",
              { held_minor: formatMoney(deposit.held_minor, currency) },
            )}
          </p>
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Input
              form={form}
              name="amount_minor"
              inputMode="decimal"
              label={t("Amount in {currency}", { currency })}
            />
            <Select
              form={form}
              name="account_id"
              label={t("Becomes this income")}
              empty={t("Choose one")}
              options={accounts.data
                .filter((account) => account.status === "active" && account.type === "income")
                .map((account) => [account.id, accountName(account.name)])}
            />
          </div>
          <TextArea form={form} name="reason" label={t("Reason")} rows={3} />
        </>
      )}
    </FormDialog>
  );
}

const reductions = {
  get credit_note() {
    return t("Something on it is wrong");
  },
  get discount() {
    return t("It is right, but we charge less");
  },
};

type Lines = Pick<
  Bill["lines"][number],
  "id" | "description" | "amount_minor" | "credited_minor"
>[];

const reduceForm = (currency: string, lines: Lines, open?: number) =>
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
            message: t("This is more than what is left of it."),
          });
        }
      });
      const sum = amounts.reduce<number>((all, minor) => all + (minor ?? 0), 0);
      if (open !== undefined && sum > open) {
        ctx.addIssue({
          code: "custom",
          path: ["amounts", 0],
          message: t("Together this is more than what is not paid yet, {open}.", {
            open: formatMoney(open, currency),
          }),
        });
      }
      if (!amounts.some(Boolean)) {
        ctx.addIssue({
          code: "custom",
          path: ["amounts", 0],
          message: t("Enter at least one amount."),
        });
      }
    });

/**
 * Takes something off a bill that was sent, line by line. The bill itself stays as it is. A bill of somebody who owns no
 * home goes down by what is still open at most, and someone else always decides.
 */
export function ReduceBill({
  bill,
  ofPayer = false,
  onClose,
  onDone,
}: {
  bill: Pick<Bill, "id" | "book_id" | "currency" | "label" | "open_minor"> & { lines: Lines };
  ofPayer?: boolean;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const book = useBook();
  if (!book.data) return null;
  const limit = ofPayer ? 0 : book.data.own_entry_limit_minor;
  const { currency } = bill;
  const lines = bill.lines.filter((line) => line.amount_minor > line.credited_minor);
  return (
    <FormDialog
      title={t("Take something off bill {label}", { label: bill.label })}
      schema={reduceForm(currency, lines, ofPayer ? bill.open_minor : undefined)}
      defaults={{ kind: "credit_note", amounts: lines.map(() => ""), reason: "" }}
      save={ofPayer ? t("Ask for approval") : t("Take it off")}
      onClose={onClose}
      onSave={async ({ kind, amounts, reason }, key) => {
        const { data } = await send(
          bill.book_id,
          {
            kind: ofPayer ? "payer_credit" : kind,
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
            ? t("The bill is lower now, and the owner gets a message.")
            : asked(),
        );
      }}
    >
      {(form) => (
        <>
          {!ofPayer && (
            <Select form={form} name="kind" label={t("Why")} options={choices(reductions)} />
          )}
          <fieldset className="space-y-3">
            <legend className="font-medium">{t("Take off, in {currency}", { currency })}</legend>
            {lines.map((line, i) => (
              <Input
                key={line.id}
                form={form}
                name={`amounts.${i}`}
                inputMode="decimal"
                label={line.description}
                hint={t("{amount_minor} at most", {
                  amount_minor: formatMoney(line.amount_minor - line.credited_minor, currency),
                })}
              />
            ))}
          </fieldset>
          <TextArea
            form={form}
            name="reason"
            label={t("Reason")}
            hint={
              ofPayer
                ? t("It stands on the bill, so whoever pays it reads it.")
                : t("It stands on the bill, so the owner reads it.")
            }
            rows={3}
          />
          <p className="text-sm text-muted-foreground">
            {t(
              "{value} If there is a tax on the bill, ask your accountant whether it goes down as well.",
              {
                value:
                  limit > 0
                    ? t(
                        "Up to {limit} for one bill it counts at once. Above that, someone else has to approve it.",
                        { limit: formatMoney(limit, currency) },
                      )
                    : t("Someone else has to approve it."),
              },
            )}
          </p>
        </>
      )}
    </FormDialog>
  );
}
