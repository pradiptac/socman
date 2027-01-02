"use client";

import { Plus } from "lucide-react";
import { useMutation, useQuery } from "@tanstack/react-query";
import Link from "next/link";
import type { ReactNode } from "react";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, Select } from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  FormError,
  Loaded,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { choices, codesOf } from "@/features/property/words";
import { api, call, errorMessage, type Book, type MoneyAccount } from "@/lib/api/client";
import { day, minorUnits, optionalText, text } from "@/lib/forms";
import { formatDate, formatDay, formatMoney } from "@/lib/format";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";

import { useBooks, useMoneyAccounts } from "./data";
import { InBook, Sums } from "./frame";
import { moneyKinds } from "./words";

export function Bank() {
  const { can, may, place } = useBooks();
  const { open, done, show, close, finish } = useDialogs<{ name: "add" }>();
  return (
    <InBook title="Bank and cash">
      {(book) => (
        <>
          <PageHeader
            title="Bank and cash"
            intro={`Where the money of the ${place} is, according to the books.`}
            action={
              <div className="flex flex-wrap items-center gap-x-5 gap-y-3">
                {can("finance.journal.view") && (
                  <Link href="/fixed-deposits" className="link">
                    Fixed deposits
                  </Link>
                )}
                {may("finance.account.manage") && (
                  <Button onClick={() => show({ name: "add" })}>
                    <Plus aria-hidden />
                    Add an account
                  </Button>
                )}
              </div>
            }
          />
          <Done message={done} />
          <AccountList book={book} />
          {open && <AccountForm book={book} onClose={close} onDone={finish} />}
        </>
      )}
    </InBook>
  );
}

const aboutAccount = (account: MoneyAccount) =>
  [account.bank_name ?? moneyKinds[account.kind], account.ending && `ending in ${account.ending}`]
    .filter(Boolean)
    .join(", ");

function AccountList({ book }: { book: Book }) {
  const accounts = useMoneyAccounts(book.id);
  return (
    <Loaded query={accounts}>
      {(rows) => (
        <Panel>
          <table className="table">
            <thead>
              <tr>
                <th scope="col">Account</th>
                <th scope="col">Compared with the bank</th>
                <th scope="col" className="amount">
                  In the books
                </th>
              </tr>
            </thead>
            <tbody>
              {rows.map((account) => (
                <tr key={account.id}>
                  <td>
                    <Link href={`/bank/${account.id}`} className="link">
                      {account.name}
                    </Link>{" "}
                    {account.status === "closed" && <Badge>Closed</Badge>}
                    <p className="text-sm text-muted-foreground">{aboutAccount(account)}</p>
                  </td>
                  <td data-label="Compared with the bank">
                    {account.open_reconciliation_id ? (
                      <Link
                        href={`/comparisons/${account.open_reconciliation_id}`}
                        className="link"
                      >
                        Go on comparing
                      </Link>
                    ) : account.compared_until ? (
                      `Up to ${formatDay(account.compared_until)}`
                    ) : (
                      "Not yet"
                    )}
                  </td>
                  <td data-label="In the books" className="amount">
                    {formatMoney(account.balance_minor, book.currency)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </Panel>
      )}
    </Loaded>
  );
}

const accountForm = z.object({
  name: text(80),
  kind: z.enum(codesOf(moneyKinds)),
  bank_name: optionalText(120),
  ending: z
    .string()
    .trim()
    .regex(/^(\d{2,4})?$/, "Enter only the last 2 to 4 digits.")
    .transform((value) => value || null),
  status: z.enum(["active", "closed"]),
});

function AccountForm({
  book,
  account,
  onClose,
  onDone,
}: {
  book: Book;
  account?: MoneyAccount;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  return (
    <FormDialog
      title={account ? `Edit ${account.name}` : "Add a bank account or cash box"}
      schema={accountForm}
      defaults={{
        name: account?.name ?? "",
        kind: account?.kind ?? "bank",
        bank_name: account?.bank_name ?? "",
        ending: account?.ending ?? "",
        status: account?.status ?? "active",
      }}
      save={account ? "Save changes" : "Add account"}
      onClose={onClose}
      onSave={async ({ kind, status, ...values }) => {
        if (account) {
          await call(
            api.PATCH("/money-accounts/{moneyAccountId}", {
              params: { path: { moneyAccountId: account.id } },
              body: { ...values, status, version: account.version },
            }),
          );
          return onDone("The changes were saved.");
        }
        await call(
          api.POST("/books/{bookId}/money-accounts", {
            params: { path: { bookId: book.id } },
            body: { ...values, kind },
          }),
        );
        return onDone(`${values.name} was added.`);
      }}
    >
      {(form) => (
        <>
          {!account && (
            <Select form={form} name="kind" label="Kind" options={choices(moneyKinds)} />
          )}
          <Input form={form} name="name" label="Name" hint="Such as: City Bank, current account." />
          {form.watch("kind") !== "cash" && (
            <>
              <Input form={form} name="bank_name" label="Bank and branch (optional)" />
              <Input
                form={form}
                name="ending"
                inputMode="numeric"
                label="Last digits of the account number (optional)"
                hint="Never the whole number."
              />
            </>
          )}
          {account && (
            <Select
              form={form}
              name="status"
              label="Status"
              options={[
                ["active", "In use"],
                ["closed", "Closed"],
              ]}
            />
          )}
        </>
      )}
    </FormDialog>
  );
}

/** One bank account or cash box, and how often it was compared with the statement. */
export function MoneyAccountDetails({ id }: { id: string }) {
  const { may } = useBooks();
  const openNew = useOpenNew();
  const { open, done, show, close, finish } = useDialogs<{ name: "edit" | "compare" }>();
  return (
    <InBook title="Bank and cash">
      {(book) => (
        <OneAccount
          book={book}
          id={id}
          done={done}
          actions={(account) => (
            <div className="flex flex-wrap gap-3">
              {may("finance.account.manage") && (
                <Button onClick={() => show({ name: "edit" })}>Edit</Button>
              )}
              {may("finance.bank.reconcile") &&
                !account.open_reconciliation_id &&
                account.status === "active" && (
                  <Button variant="primary" onClick={() => show({ name: "compare" })}>
                    Compare with the statement
                  </Button>
                )}
            </div>
          )}
        >
          {(account) => (
            <>
              {open?.name === "edit" && (
                <AccountForm book={book} account={account} onClose={close} onDone={finish} />
              )}
              {open?.name === "compare" && (
                <StartComparing
                  book={book}
                  account={account}
                  onClose={close}
                  onDone={(comparison) => openNew(`/comparisons/${comparison}`)}
                />
              )}
            </>
          )}
        </OneAccount>
      )}
    </InBook>
  );
}

function OneAccount({
  book,
  id,
  done,
  actions,
  children,
}: {
  book: Book;
  id: string;
  done?: string;
  actions: (account: MoneyAccount) => ReactNode;
  children: (account: MoneyAccount) => ReactNode;
}) {
  const accounts = useMoneyAccounts(book.id);
  return (
    <Loaded query={accounts}>
      {(rows) => {
        const account = rows.find((row) => row.id === id);
        if (!account) {
          return (
            <PageHeader
              title="Bank and cash"
              intro="This account does not exist or you cannot see it."
            />
          );
        }
        return (
          <>
            <PageHeader
              title={account.name}
              intro={aboutAccount(account)}
              action={actions(account)}
            />
            <Done message={done} />
            <Sums currency={book.currency} items={[["In the books", account.balance_minor]]} />
            <p className="mb-10 flex flex-wrap gap-x-6 gap-y-2">
              <Link href={`/statements/${account.account_id}`} className="link">
                Everything that went in and out
              </Link>
              {account.kind !== "cash" && (
                <Link href={`/bank/${account.id}/statement`} className="link">
                  Bring in a statement and match it
                </Link>
              )}
              {account.open_reconciliation_id && (
                <Link href={`/comparisons/${account.open_reconciliation_id}`} className="link">
                  Go on comparing with the statement
                </Link>
              )}
            </p>
            <Comparisons account={account} currency={book.currency} />
            {children(account)}
          </>
        );
      }}
    </Loaded>
  );
}

function Comparisons({ account, currency }: { account: MoneyAccount; currency: string }) {
  const comparisons = useQuery({
    queryKey: ["comparisons", account.id],
    queryFn: async () =>
      (
        await call(
          api.GET("/money-accounts/{moneyAccountId}/reconciliations", {
            params: { path: { moneyAccountId: account.id } },
          }),
        )
      ).data,
  });
  return (
    <Section title={account.kind === "cash" ? "Counted cash" : "Compared statements"}>
      <Loaded query={comparisons}>
        {(all) => {
          const rows = all.filter((row) => row.status !== "discarded");
          return (
            <Panel>
              {rows.length === 0 ? (
                <Empty>
                  Compare the books with the statement every month. That is how a missing payment or
                  a wrong amount is found.
                </Empty>
              ) : (
                <table className="table">
                  <thead>
                    <tr>
                      <th scope="col">Up to</th>
                      <th scope="col">Result</th>
                      <th scope="col" className="amount">
                        On the statement
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {rows.map((row) => (
                      <tr key={row.id}>
                        <td>
                          <Link href={`/comparisons/${row.id}`} className="link">
                            {formatDay(row.ends_on)}
                          </Link>
                        </td>
                        <td data-label="Result">
                          {row.status === "open" ? (
                            <Badge attention>Not finished</Badge>
                          ) : (
                            `Agreed, found by ${row.finished_by} on ${formatDate(row.finished_at!)}`
                          )}
                        </td>
                        <td data-label="On the statement" className="amount">
                          {formatMoney(row.closing_minor, currency)}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </Panel>
          );
        }}
      </Loaded>
    </Section>
  );
}

/** A balance can be zero or, for an overdraft, below zero. */
const balance = (currency: string) =>
  z.string().transform((typed, ctx) => {
    const below = /^\s*[-−]/.test(typed);
    const amount = minorUnits(typed.replace(/[-−]/, ""), currency);
    if (typeof amount === "number") return below ? -amount : amount;
    ctx.addIssue({ code: "custom", message: "Enter the balance, such as 1250.50." });
    return z.NEVER;
  });

function StartComparing({
  book,
  account,
  onClose,
  onDone,
}: {
  book: Book;
  account: MoneyAccount;
  onClose: () => void;
  onDone: (id: string) => unknown;
}) {
  return (
    <FormDialog
      title={`Compare ${account.name}`}
      schema={z.object({ ends_on: day, closing_minor: balance(book.currency) })}
      defaults={{ ends_on: "", closing_minor: "" }}
      save="Start"
      onClose={onClose}
      onSave={async (body) => {
        const { data } = await call(
          api.POST("/money-accounts/{moneyAccountId}/reconciliations", {
            params: { path: { moneyAccountId: account.id } },
            body,
          }),
        );
        onDone(data.id);
      }}
    >
      {(form) => (
        <>
          <p>
            {account.kind === "cash"
              ? "Count the cash first."
              : "Take the statement of the bank to hand."}
          </p>
          <Input
            form={form}
            name="ends_on"
            type="date"
            label={account.kind === "cash" ? "Counted at the end of" : "Last day of the statement"}
          />
          <Input
            form={form}
            name="closing_minor"
            inputMode="decimal"
            label={`Balance on that day in ${book.currency}`}
          />
        </>
      )}
    </FormDialog>
  );
}

/** Ticking off, entry by entry, what is on the statement. */
export function Comparison({ id }: { id: string }) {
  const { may, can } = useBooks();
  const { open, done, show, close, finish } = useDialogs<{ name: "finish" | "discard" }>();
  const query = useQuery({
    queryKey: ["comparison", id],
    queryFn: async () =>
      (
        await call(
          api.GET("/reconciliations/{reconciliationId}", {
            params: { path: { reconciliationId: id } },
          }),
        )
      ).data,
  });
  const params = { path: { reconciliationId: id } };
  const mark = useMutation({
    scope: { id: `comparison-${id}` }, // Quick ticks are sent one after the other, in order.
    mutationFn: (body: { line_ids: string[]; found: boolean }) =>
      call(api.POST("/reconciliations/{reconciliationId}/lines", { params, body })),
    onSettled: () => query.refetch(),
  });
  return (
    <InBook title="Compare with the statement">
      {({ currency }) => (
        <Loaded query={query}>
          {(comparison) => {
            const works = comparison.status === "open" && may("finance.bank.reconcile");
            const missing = comparison.lines.filter((line) => !line.found);
            const pending = mark.isPending ? mark.variables : undefined;
            const found = (line: (typeof comparison.lines)[number]) =>
              pending?.line_ids.includes(line.id) ? pending.found : line.found;
            return (
              <>
                <p className="mb-4">
                  <Link href={`/bank/${comparison.money_account_id}`} className="link">
                    {comparison.name}
                  </Link>
                </p>
                <PageHeader
                  title={`${comparison.name} up to ${formatDay(comparison.ends_on)}`}
                  intro={
                    comparison.status === "open"
                      ? "Tick every entry that is on the statement. Once the difference is zero, you can finish."
                      : comparison.status === "finished"
                        ? `The books and the statement agreed. ${comparison.finished_by} finished this on ${formatDate(comparison.finished_at!)}.`
                        : "This comparison was discarded."
                  }
                  action={
                    works && (
                      <div className="flex flex-wrap gap-3">
                        <Button onClick={() => show({ name: "discard" })}>Discard</Button>
                        <Button
                          variant="primary"
                          disabled={comparison.difference_minor !== 0 || mark.isPending}
                          onClick={() => show({ name: "finish" })}
                        >
                          Finish
                        </Button>
                      </div>
                    )
                  }
                />
                <Done message={done} />
                <div aria-live="polite">
                  <Sums
                    currency={currency}
                    items={[
                      ["Difference", comparison.difference_minor],
                      ["On the statement", comparison.closing_minor],
                      ["Last statement", comparison.opening_minor],
                      ["Ticked", comparison.found_minor],
                    ]}
                  />
                </div>
                <FormError message={mark.error ? errorMessage(mark.error) : undefined} />
                <Section
                  title="Entries"
                  action={
                    works &&
                    missing.length > 1 && (
                      <Button
                        variant="quiet"
                        busy={mark.isPending}
                        onClick={() =>
                          mark.mutate({ line_ids: missing.map((line) => line.id), found: true })
                        }
                      >
                        Tick all {missing.length} that are left
                      </Button>
                    )
                  }
                >
                  <Panel>
                    {comparison.lines.length === 0 ? (
                      <Empty>The books have no entry for this time.</Empty>
                    ) : (
                      <ul className="divide-y divide-border">
                        {comparison.lines.map((line) => (
                          <li key={line.id}>
                            <label className="flex items-start gap-3 px-4 py-3 hover:bg-muted">
                              <input
                                type="checkbox"
                                className="mt-1 size-5 shrink-0 accent-primary"
                                checked={found(line)}
                                disabled={!works}
                                onChange={(event) =>
                                  mark.mutate({ line_ids: [line.id], found: event.target.checked })
                                }
                              />
                              <span className="min-w-0 flex-1">
                                <span className="block font-medium break-words">
                                  {line.narration}
                                </span>
                                <span className="block text-sm text-muted-foreground">
                                  {formatDay(line.posted_on)}, entry {line.number}
                                </span>
                              </span>
                              <span className="amount font-medium">
                                {formatMoney(line.amount_minor, currency)}
                              </span>
                            </label>
                          </li>
                        ))}
                      </ul>
                    )}
                  </Panel>
                </Section>
                {works && (
                  <p className="mt-6 max-w-prose text-muted-foreground">
                    Is something on the statement that is not here, such as interest or a fee?
                    Record it as an expense{can("finance.journal.create") && " or as an entry"}, and
                    it appears in this list.
                  </p>
                )}
                {open?.name === "finish" && (
                  <ActionDialog
                    title="Finish this comparison?"
                    confirm="Finish"
                    tone="primary"
                    onClose={close}
                    onSave={async () => {
                      await call(
                        api.POST("/reconciliations/{reconciliationId}/finish", { params }),
                      );
                      await finish("The books agree with the statement.");
                    }}
                  >
                    <p>
                      The ticks stay as they are from now on. The next comparison begins with the
                      entries that are left.
                    </p>
                  </ActionDialog>
                )}
                {open?.name === "discard" && (
                  <ActionDialog
                    title="Discard this comparison?"
                    confirm="Discard"
                    onClose={close}
                    onSave={async () => {
                      await call(
                        api.POST("/reconciliations/{reconciliationId}/discard", { params }),
                      );
                      await finish("The comparison was discarded.");
                    }}
                  >
                    <p>The ticks are lost. The entries stay as they are.</p>
                  </ActionDialog>
                )}
              </>
            );
          }}
        </Loaded>
      )}
    </InBook>
  );
}
