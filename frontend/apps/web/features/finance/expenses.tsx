"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useDeferredValue, useState } from "react";
import { z } from "zod";

import { Big } from "@/components/figures";
import { FileDialog } from "@/components/file-dialog";
import { ActionDialog, Done, FormDialog, Input, ReasonDialog, Select } from "@/components/forms";
import { OpenFile } from "@/components/open-file";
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
} from "@/components/ui";
import { choices, codesOf } from "@/features/property/words";
import { api, call, type Book, type Expense } from "@/lib/api/client";
import { chosen, day, money, optionalText, text } from "@/lib/forms";
import { formatDay, formatMoney, today } from "@/lib/format";
import { t, tx } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";
import { usePages } from "@/lib/use-pages";
import { accountName } from "@/lib/standard-names";

import { AskToUndo } from "./ask-correction";
import { useAccounts, useBooks, useMoneyAccounts } from "./data";
import { Decisions } from "./corrections";
import { AccountsTabs, InBook } from "./frame";
import { methods } from "./words";

export function Expenses() {
  const { may, place } = useBooks();
  const openNew = useOpenNew();
  const { open, show, close } = useDialogs<{ name: "add" }>();
  const [typed, setTyped] = useState("");
  const search = useDeferredValue(typed.trim());
  return (
    <InBook title={t("Expenses")}>
      {(book) => (
        <>
          <PageHeader
            title={t("Expenses")}
            intro={t("What the {place} has paid. The last one recorded comes first.", { place })}
            action={
              may("finance.expense.record") && (
                <Button variant="primary" onClick={() => show({ name: "add" })}>
                  <Plus aria-hidden />
                  {t("Record an expense")}
                </Button>
              )
            }
          />
          <input
            type="search"
            aria-label={t("Search expenses")}
            placeholder={t("Payee, purpose or number")}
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
            <Empty>{search ? t("No expense matches.") : t("No expense is recorded yet.")}</Empty>
          ) : (
            <table className="table">
              <thead>
                <tr>
                  <th scope="col">{t("What for")}</th>
                  <th scope="col">{t("Paid to")}</th>
                  <th scope="col">{t("Paid on")}</th>
                  <th scope="col">{t("Account")}</th>
                  <th scope="col" className="amount">
                    {t("Amount")}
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
                      {statusWords[expense.status] && (
                        <Badge attention={expense.status === "waiting"}>
                          {statusWords[expense.status]}
                        </Badge>
                      )}
                      {!expense.has_receipt && ["paid", "waiting"].includes(expense.status) && (
                        <p className="text-sm text-muted-foreground">{t("No receipt yet")}</p>
                      )}
                    </td>
                    <td data-label={t("Paid to")}>{expense.payee}</td>
                    <td data-label={t("Paid on")}>{formatDay(expense.paid_on)}</td>
                    <td data-label={t("Account")}>{accountName(expense.account_name)}</td>
                    <td data-label={t("Amount")} className="amount">
                      {formatMoney(expense.amount_minor, book.currency)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
          <LoadMore query={expenses} words={t("Show earlier expenses")} />
        </Panel>
      )}
    </Loaded>
  );
}

/** An expense that simply counts needs no word. */
const statusWords: Record<Expense["status"], string | null> = {
  get waiting() {
    return t("Waiting for approval");
  },
  paid: null,
  get reversed() {
    return t("Undone");
  },
  get rejected() {
    return t("Turned down");
  },
  get withdrawn() {
    return t("Taken back");
  },
};

const expenseForm = (currency: string) =>
  z.object({
    description: text(200),
    payee: text(120),
    account_id: chosen(t("Choose what the money was spent on.")),
    amount_minor: money(currency),
    paid_on: day,
    money_account_id: chosen(t("Choose where the money came from.")),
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
      title={t("Record an expense")}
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
      save={t("Record expense")}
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
            label={t("What for")}
            hint={t("Such as: Guards in October.")}
          />
          <Input form={form} name="payee" label={t("Paid to")} />
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Input
              form={form}
              name="amount_minor"
              inputMode="decimal"
              label={t("Amount in {currency}", { currency: book.currency })}
            />
            <Input form={form} name="paid_on" type="date" label={t("Paid on")} />
            <Select
              form={form}
              name="account_id"
              label={t("Account")}
              empty={t("Choose one")}
              options={accounts.data
                .filter(
                  (account) =>
                    account.status === "active" &&
                    !account.purpose &&
                    ["expense", "asset", "liability"].includes(account.type),
                )
                .sort((a, b) => Number(b.type === "expense") - Number(a.type === "expense"))
                .map((account) => [account.id, accountName(account.name)])}
            />
            <Select
              form={form}
              name="money_account_id"
              label={t("Paid from")}
              empty={t("Choose one")}
              options={usable.map((account) => [account.id, accountName(account.name)])}
            />
            <Select form={form} name="method" label={t("How")} options={choices(methods)} />
            <Input form={form} name="reference" label={t("Reference (optional)")} />
          </div>
          <p className="text-sm text-muted-foreground">
            {t(
              "You can add the receipt on the next screen. Above {own_entry_limit_minor}, the expense counts once someone else has approved it.",
              { own_entry_limit_minor: formatMoney(book.own_entry_limit_minor, book.currency) },
            )}
          </p>
        </>
      )}
    </FormDialog>
  );
}

export function ExpenseDetails({ id }: { id: string }) {
  const { open, done, show, close, finish } = useDialogs<{
    name: "undo" | "receipt" | "approve" | "reject" | "withdraw";
  }>();
  const query = useQuery({
    queryKey: ["expense", id],
    queryFn: async () =>
      (await call(api.GET("/expenses/{expenseId}", { params: { path: { expenseId: id } } }))).data,
  });
  const { can, may, place } = useBooks(query.data?.book_id);
  return (
    <>
      <AccountsTabs bookId={query.data?.book_id} />
      <Loaded query={query}>
        {(expense) => {
          const waiting = expense.status === "waiting";
          const own = !!expense.decisions.find((decision) => decision.requested_by_you);
          const decides = waiting && may("finance.correction.approve");
          const params = { path: { expenseId: expense.id } };
          return (
            <>
              <p className="mb-4">
                <Link href="/expenses" className="link">
                  {t("All expenses")}
                </Link>
              </p>
              <PageHeader
                title={expense.description}
                intro={t("Expense {number}, paid to {payee}.", {
                  number: expense.number,
                  payee: expense.payee,
                })}
                action={
                  (waiting || expense.status === "paid") && (
                    <div className="flex flex-wrap gap-3">
                      {waiting && own && may("finance.expense.record") && (
                        <Button onClick={() => show({ name: "withdraw" })}>{t("Take back")}</Button>
                      )}
                      {!waiting && may("finance.correction.request") && !expense.correction_id && (
                        <Button onClick={() => show({ name: "undo" })}>
                          {t("Undo this expense")}
                        </Button>
                      )}
                      {may("finance.expense.record") && !expense.has_receipt && (
                        <Button
                          variant={decides && !own ? "secondary" : "primary"}
                          onClick={() => show({ name: "receipt" })}
                        >
                          <Plus aria-hidden />
                          {t("Add the receipt")}
                        </Button>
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
                  )
                }
              />
              <Done message={done} />
              {decides && own && (
                <div className="mb-6">
                  <Notice tone="warning">
                    {t("You recorded this, so someone else has to approve it.")}
                  </Notice>
                </div>
              )}
              {expense.correction_id && can("finance.correction.view") && (
                <div className="mb-6">
                  <Notice tone="warning">
                    {tx(
                      "Someone asked to undo this expense. <1>See the request</1>",
                      {},
                      {
                        1: (inner) => (
                          <Link href={`/corrections/${expense.correction_id}`} className="link">
                            {inner}
                          </Link>
                        ),
                      },
                    )}
                  </Notice>
                </div>
              )}
              <Panel className="space-y-5 p-6">
                <p className="flex flex-wrap items-center gap-x-4">
                  <Big className="text-4xl">
                    {formatMoney(expense.amount_minor, expense.currency)}
                  </Big>
                  {statusWords[expense.status] && (
                    <Badge attention>{statusWords[expense.status]}</Badge>
                  )}
                </p>
                {waiting && (
                  <p>
                    {t(
                      "It is above the limit of the {place}, so it counts in the books once someone else has approved it.",
                      { place },
                    )}
                  </p>
                )}
                <Facts
                  items={[
                    [t("Paid on"), formatDay(expense.paid_on)],
                    [t("Account"), accountName(expense.account_name)],
                    [t("Paid from"), expense.money_account],
                    [
                      t("How"),
                      [methods[expense.method], expense.reference].filter(Boolean).join(", "),
                    ],
                    [t("Recorded by"), expense.recorded_by],
                  ]}
                />
                <p className="flex flex-wrap items-center gap-x-6 gap-y-2">
                  {expense.has_receipt ? <OpenReceipt expense={expense} /> : t("No receipt yet.")}
                  {expense.entry_id && can("finance.journal.view") && (
                    <Link href={`/entries/${expense.entry_id}`} className="link">
                      {t("Its entry in the books")}
                    </Link>
                  )}
                </p>
              </Panel>
              <div className="mt-10">
                <Decisions decisions={expense.decisions} turnedDown={t("turned it down")} />
              </div>
              {open?.name === "approve" && (
                <ActionDialog
                  title={t("Approve this expense?")}
                  confirm={t("Approve")}
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/expenses/{expenseId}/approve", { params }));
                    await finish(t("It was approved and is in the books."));
                  }}
                >
                  <p>
                    {t("{amount_minor} to {payee} counts in the books from then on.{value}", {
                      amount_minor: formatMoney(expense.amount_minor, expense.currency),
                      payee: expense.payee,
                      value: !expense.has_receipt && t(" There is no receipt yet."),
                    })}
                  </p>
                </ActionDialog>
              )}
              {open?.name === "reject" && (
                <ReasonDialog
                  title={t("Turn this expense down?")}
                  confirm={t("Turn down")}
                  onClose={close}
                  onSave={async (reason) => {
                    await call(
                      api.POST("/expenses/{expenseId}/reject", { params, body: { reason } }),
                    );
                    await finish(t("It was turned down and does not count in the books."));
                  }}
                />
              )}
              {open?.name === "withdraw" && (
                <ActionDialog
                  title={t("Take this expense back?")}
                  confirm={t("Take back")}
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/expenses/{expenseId}/withdraw", { params }));
                    await finish(t("The expense was taken back."));
                  }}
                >
                  <p>{t("It never counted in the books. It stays on the list as taken back.")}</p>
                </ActionDialog>
              )}
              {open?.name === "undo" && (
                <AskToUndo
                  bookId={expense.book_id}
                  kind="expense"
                  subjectId={expense.id}
                  title={t("Undo expense {number}?", { number: expense.number })}
                  onClose={close}
                  onDone={finish}
                />
              )}
              {open?.name === "receipt" && (
                <AddReceipt expense={expense} onClose={close} onDone={finish} />
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}

function OpenReceipt({ expense }: { expense: Expense }) {
  const params = { path: { expenseId: expense.id } };
  return (
    <OpenFile
      words={t("Download the receipt")}
      read={() => call(api.GET("/expenses/{expenseId}/receipt", { params }))}
    />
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
      title={t("Add the receipt")}
      save={t("Add receipt")}
      onClose={onClose}
      onSend={async (form) => {
        await call(
          api.PUT("/expenses/{expenseId}/receipt", {
            params: { path: { expenseId: expense.id } },
            body: { file: "" }, // The type describes a file as text. The form is what is sent.
            bodySerializer: () => form,
          }),
        );
        await onDone(t("The receipt was added. It cannot be replaced."));
      }}
    />
  );
}
