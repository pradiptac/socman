"use client";

import { useMutation, useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useDeferredValue, useState } from "react";
import { z } from "zod";

import { FileDialog } from "@/components/file-dialog";
import { Done, FormDialog, Input, Select } from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  Facts,
  FormError,
  Loaded,
  LoadMore,
  Notice,
  PageHeader,
  Panel,
} from "@/components/ui";
import { choices, codesOf } from "@/features/property/words";
import { api, call, errorMessage, type Book, type Expense } from "@/lib/api/client";
import { chosen, day, money, optionalText, text } from "@/lib/forms";
import { formatDay, formatMoney, today } from "@/lib/format";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";
import { usePages } from "@/lib/use-pages";

import { AskToUndo } from "./ask-correction";
import { useAccounts, useBooks, useMoneyAccounts } from "./data";
import { AccountsTabs, InBook } from "./frame";
import { methods } from "./words";

export function Expenses() {
  const { may, place } = useBooks();
  const openNew = useOpenNew();
  const { open, show, close } = useDialogs<{ name: "add" }>();
  const [typed, setTyped] = useState("");
  const search = useDeferredValue(typed.trim());
  return (
    <InBook title="Expenses">
      {(book) => (
        <>
          <PageHeader
            title="Expenses"
            intro={`What the ${place} has paid. The last one recorded comes first.`}
            action={
              may("finance.expense.record") && (
                <Button variant="primary" onClick={() => show({ name: "add" })}>
                  Record an expense
                </Button>
              )
            }
          />
          <input
            type="search"
            aria-label="Search expenses"
            placeholder="Payee, purpose or number"
            className="control mb-4 max-w-sm"
            value={typed}
            onChange={(event) => setTyped(event.target.value)}
          />
          <Found book={book} search={search} />
          {open && (
            <RecordExpense
              book={book}
              onClose={close}
              onDone={(id) => openNew(`/expenses/${id}`)}
            />
          )}
        </>
      )}
    </InBook>
  );
}

function Found({ book, search }: { book: Book; search: string }) {
  const expenses = usePages(["expenses", book.id, search], (cursor) =>
    call(
      api.GET("/books/{bookId}/expenses", {
        params: { path: { bookId: book.id }, query: { cursor, search: search || undefined } },
      }),
    ),
  );
  return (
    <Loaded query={expenses}>
      {(rows) => (
        <Panel>
          {rows.length === 0 ? (
            <Empty>{search ? "No expense matches." : "No expense is recorded yet."}</Empty>
          ) : (
            <table className="table">
              <thead>
                <tr>
                  <th scope="col">What for</th>
                  <th scope="col">Paid to</th>
                  <th scope="col">Paid on</th>
                  <th scope="col">Account</th>
                  <th scope="col" className="amount">
                    Amount
                  </th>
                </tr>
              </thead>
              <tbody>
                {rows.map((expense) => (
                  <tr key={expense.id}>
                    <td>
                      <Link href={`/expenses/${expense.id}`} className="link">
                        {expense.description}
                      </Link>{" "}
                      {expense.status === "reversed" && <Badge>Undone</Badge>}
                      {!expense.has_receipt && expense.status === "paid" && (
                        <p className="text-sm text-muted">No receipt yet</p>
                      )}
                    </td>
                    <td data-label="Paid to">{expense.payee}</td>
                    <td data-label="Paid on">{formatDay(expense.paid_on)}</td>
                    <td data-label="Account">{expense.account_name}</td>
                    <td data-label="Amount" className="amount">
                      {formatMoney(expense.amount_minor, book.currency)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
          <LoadMore query={expenses} words="Show earlier expenses" />
        </Panel>
      )}
    </Loaded>
  );
}

const expenseForm = (currency: string) =>
  z.object({
    description: text(200),
    payee: text(120),
    account_id: chosen("Choose what the money was spent on."),
    amount_minor: money(currency),
    paid_on: day,
    money_account_id: chosen("Choose where the money came from."),
    method: z.enum(codesOf(methods)),
    reference: optionalText(80),
  });

function RecordExpense({
  book,
  onClose,
  onDone,
}: {
  book: Book;
  onClose: () => void;
  onDone: (id: string) => unknown;
}) {
  const accounts = useAccounts(book.id);
  const money = useMoneyAccounts(book.id);
  if (!accounts.data || !money.data) return null;
  const usable = money.data.filter((account) => account.status === "active");
  return (
    <FormDialog
      title="Record an expense"
      schema={expenseForm(book.currency)}
      defaults={{
        description: "",
        payee: "",
        account_id: "",
        amount_minor: "",
        paid_on: today(),
        money_account_id: usable.length === 1 ? usable[0]!.id : "",
        method: "transfer",
        reference: "",
      }}
      save="Record expense"
      onClose={onClose}
      onSave={async (body, key) => {
        const { data } = await call(
          api.POST("/books/{bookId}/expenses", {
            params: { path: { bookId: book.id }, header: { "Idempotency-Key": key } },
            body,
          }),
        );
        onDone(data.id);
      }}
    >
      {(form) => (
        <>
          <Input
            form={form}
            name="description"
            label="What for"
            hint="Such as: Guards in October."
          />
          <Input form={form} name="payee" label="Paid to" />
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Input
              form={form}
              name="amount_minor"
              inputMode="decimal"
              label={`Amount in ${book.currency}`}
            />
            <Input form={form} name="paid_on" type="date" label="Paid on" />
            <Select
              form={form}
              name="account_id"
              label="Account"
              empty="Choose one"
              options={accounts.data
                .filter(
                  (account) =>
                    account.status === "active" &&
                    !account.purpose &&
                    ["expense", "asset", "liability"].includes(account.type),
                )
                .sort((a, b) => Number(b.type === "expense") - Number(a.type === "expense"))
                .map((account) => [account.id, account.name])}
            />
            <Select
              form={form}
              name="money_account_id"
              label="Paid from"
              empty="Choose one"
              options={usable.map((account) => [account.id, account.name])}
            />
            <Select form={form} name="method" label="How" options={choices(methods)} />
            <Input form={form} name="reference" label="Reference (optional)" />
          </div>
          <p className="text-sm text-muted">You can add the receipt on the next screen.</p>
        </>
      )}
    </FormDialog>
  );
}

export function ExpenseDetails({ id }: { id: string }) {
  const { open, done, show, close, finish } = useDialogs<{ name: "undo" | "receipt" }>();
  const query = useQuery({
    queryKey: ["expense", id],
    queryFn: async () =>
      (await call(api.GET("/expenses/{expenseId}", { params: { path: { expenseId: id } } }))).data,
  });
  const { can, may } = useBooks(query.data?.book_id);
  return (
    <>
      <AccountsTabs bookId={query.data?.book_id} />
      <Loaded query={query}>
        {(expense) => (
          <>
            <p className="mb-4">
              <Link href="/expenses" className="link">
                All expenses
              </Link>
            </p>
            <PageHeader
              title={expense.description}
              intro={`Expense ${expense.number}, paid to ${expense.payee}.`}
              action={
                expense.status === "paid" && (
                  <div className="flex flex-wrap gap-3">
                    {may("finance.correction.request") && !expense.correction_id && (
                      <Button onClick={() => show({ name: "undo" })}>Undo this expense</Button>
                    )}
                    {may("finance.expense.record") && !expense.has_receipt && (
                      <Button variant="primary" onClick={() => show({ name: "receipt" })}>
                        Add the receipt
                      </Button>
                    )}
                  </div>
                )
              }
            />
            <Done message={done} />
            {expense.correction_id && can("finance.correction.view") && (
              <div className="mb-6">
                <Notice tone="warning">
                  Someone asked to undo this expense.{" "}
                  <Link href={`/corrections/${expense.correction_id}`} className="link">
                    See the request
                  </Link>
                </Notice>
              </div>
            )}
            <Panel className="space-y-5 p-6">
              <p className="flex flex-wrap items-center gap-x-4">
                <span className="text-4xl font-semibold tabular-nums [font-stretch:82%]">
                  {formatMoney(expense.amount_minor, expense.currency)}
                </span>
                {expense.status === "reversed" && <Badge attention>Undone</Badge>}
              </p>
              <Facts
                items={[
                  ["Paid on", formatDay(expense.paid_on)],
                  ["Account", expense.account_name],
                  ["Paid from", expense.money_account],
                  ["How", [methods[expense.method], expense.reference].filter(Boolean).join(", ")],
                  ["Recorded by", expense.recorded_by],
                ]}
              />
              <p className="flex flex-wrap items-center gap-x-6 gap-y-2">
                {expense.has_receipt ? <OpenReceipt expense={expense} /> : "No receipt yet."}
                {expense.entry_id && can("finance.journal.view") && (
                  <Link href={`/entries/${expense.entry_id}`} className="link">
                    Its entry in the books
                  </Link>
                )}
              </p>
            </Panel>
            {open?.name === "undo" && (
              <AskToUndo
                bookId={expense.book_id}
                kind="expense"
                subjectId={expense.id}
                title={`Undo expense ${expense.number}?`}
                onClose={close}
                onDone={finish}
              />
            )}
            {open?.name === "receipt" && (
              <AddReceipt expense={expense} onClose={close} onDone={finish} />
            )}
          </>
        )}
      </Loaded>
    </>
  );
}

function OpenReceipt({ expense }: { expense: Expense }) {
  const open = useMutation({
    mutationFn: async () =>
      (
        await call(
          api.GET("/expenses/{expenseId}/receipt", { params: { path: { expenseId: expense.id } } }),
        )
      ).data,
    onSuccess: ({ url }) => window.location.assign(url),
  });
  return (
    <>
      <Button variant="quiet" busy={open.isPending} onClick={() => open.mutate()}>
        Download the receipt
      </Button>
      {open.error && <FormError message={errorMessage(open.error)} />}
    </>
  );
}

function AddReceipt({
  expense,
  onClose,
  onDone,
}: {
  expense: Expense;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  return (
    <FileDialog
      title="Add the receipt"
      save="Add receipt"
      onClose={onClose}
      onSend={async (form) => {
        await call(
          api.PUT("/expenses/{expenseId}/receipt", {
            params: { path: { expenseId: expense.id } },
            body: { file: "" }, // The type describes a file as text. The form is what is sent.
            bodySerializer: () => form,
          }),
        );
        await onDone("The receipt was added. It cannot be replaced.");
      }}
    />
  );
}
