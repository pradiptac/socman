"use client";

import { useQuery } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import Link from "next/link";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, Select, TextArea } from "@/components/forms";
import { Badge, Button, Empty, Loaded, Notice, PageHeader, Panel, Section } from "@/components/ui";
import { api, call, type Book, type BookAccount, type FixedDeposit } from "@/lib/api/client";
import { chosen, day, money, optionalMoney, optionalText, text } from "@/lib/forms";
import { formatDay, formatMoney, today, typedMoney } from "@/lib/format";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";

import { useAccounts, useBooks, useMoneyAccounts } from "./data";
import { AccountsTabs, InBook, Sums } from "./frame";

const statusWords: Record<FixedDeposit["status"], string> = {
  waiting: "Waits to be posted",
  running: "Running",
  ending: "Its end waits to be posted",
  ended: "Paid back",
  removed: "Undone",
};
const words = (deposit: Pick<FixedDeposit, "status" | "past_end">) =>
  deposit.past_end ? "Should be paid back by now" : statusWords[deposit.status];
const waits = (deposit: Pick<FixedDeposit, "status" | "past_end">) =>
  deposit.past_end || deposit.status === "waiting" || deposit.status === "ending";

/** Money that lies at a bank until a day. */
export function FixedDeposits() {
  const { may, place } = useBooks();
  const openNew = useOpenNew();
  const { open, show, close } = useDialogs<{ name: "add" }>();
  return (
    <InBook title="Fixed deposits">
      {(book) => (
        <>
          <PageHeader
            title="Fixed deposits"
            intro={`Money of the ${place} that lies at a bank until a day. We remind you 30 and 7 days before it ends.`}
            action={
              <div className="flex flex-wrap items-center gap-x-5 gap-y-3">
                <Link href="/bank" className="link">
                  Bank and cash
                </Link>
                {may("finance.journal.create") && (
                  <Button variant="primary" onClick={() => show({ name: "add" })}>
                    <Plus aria-hidden />
                    Add a fixed deposit
                  </Button>
                )}
              </div>
            }
          />
          <List book={book} />
          {open && (
            <AddFixedDeposit
              book={book}
              onClose={close}
              onDone={(id) => openNew(`/fixed-deposits/${id}`)}
            />
          )}
        </>
      )}
    </InBook>
  );
}

function List({ book }: { book: Book }) {
  const query = useQuery({
    queryKey: ["fixed-deposits", book.id],
    queryFn: async () =>
      (
        await call(
          api.GET("/books/{bookId}/fixed-deposits", { params: { path: { bookId: book.id } } }),
        )
      ).data,
  });
  const amount = (minor: number) => formatMoney(minor, book.currency);
  return (
    <Loaded query={query}>
      {(rows) => {
        const at = rows.filter((row) => row.status === "running" || row.status === "ending");
        const sum = (of: (row: (typeof rows)[number]) => number) =>
          at.reduce((all, row) => all + of(row), 0);
        return (
          <div className="space-y-6">
            {at.length > 0 && (
              <Sums
                currency={book.currency}
                items={[
                  ["At banks now", sum((row) => row.amount_minor)],
                  ["Interest expected", sum((row) => row.expected_interest_minor)],
                  ["Of this, paid already", sum((row) => row.interest_minor)],
                ]}
              />
            )}
            <Panel>
              {rows.length === 0 ? (
                <Empty>There is no fixed deposit yet.</Empty>
              ) : (
                <table className="table">
                  <thead>
                    <tr>
                      <th scope="col">Bank</th>
                      <th scope="col">Ends on</th>
                      <th scope="col">Status</th>
                      <th scope="col" className="amount">
                        Amount
                      </th>
                      <th scope="col" className="amount">
                        Interest paid
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {rows.map((row) => (
                      <tr key={row.id}>
                        <td>
                          <Link href={`/fixed-deposits/${row.id}`} className="link">
                            {row.bank}
                          </Link>
                          {row.reference && (
                            <p className="text-sm text-muted-foreground">{row.reference}</p>
                          )}
                        </td>
                        <td data-label="Ends on">{formatDay(row.ends_on)}</td>
                        <td data-label="Status">
                          <Badge attention={waits(row)}>{words(row)}</Badge>
                        </td>
                        <td data-label="Amount" className="amount">
                          {amount(row.amount_minor)}
                        </td>
                        <td data-label="Interest paid" className="amount">
                          {amount(row.interest_minor)}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </Panel>
          </div>
        );
      }}
    </Loaded>
  );
}

const before = "before";
const newForm = (currency: string) =>
  z
    .object({
      bank: text(120),
      reference: optionalText(80),
      amount_minor: money(currency),
      expected: optionalMoney(currency),
      starts_on: day,
      ends_on: day,
      from: chosen("Choose where the money came from."),
      account_id: z.string().transform((value) => value || null),
      note: optionalText(500),
    })
    .refine((values) => values.ends_on > values.starts_on, {
      path: ["ends_on"],
      message: "Choose a day after the first one.",
    });

/** Accounts that can hold a deposit which is in the books already. */
const holds = (accounts: BookAccount[]): [string, string][] =>
  accounts
    .filter(
      (account) =>
        account.status === "active" &&
        account.type === "asset" &&
        (!account.purpose || account.purpose === "fixed_deposits"),
    )
    .map((account) => [account.id, account.name]);

function AddFixedDeposit({
  book,
  onClose,
  onDone,
}: {
  book: Book;
  onClose: () => void;
  onDone: (id: string) => void;
}) {
  const banks = useMoneyAccounts(book.id);
  const accounts = useAccounts(book.id);
  if (!banks.data || !accounts.data) return null;
  return (
    <FormDialog
      title="Add a fixed deposit"
      schema={newForm(book.currency)}
      defaults={{
        bank: "",
        reference: "",
        amount_minor: "",
        expected: "",
        starts_on: today(),
        ends_on: "",
        from: "",
        account_id: accounts.data.find((account) => account.purpose === "fixed_deposits")?.id ?? "",
        note: "",
      }}
      save="Add fixed deposit"
      onClose={onClose}
      onSave={async ({ from, account_id, expected, ...values }, key) => {
        const { data } = await call(
          api.POST("/books/{bookId}/fixed-deposits", {
            params: { path: { bookId: book.id }, header: { "Idempotency-Key": key } },
            body: {
              ...values,
              expected_interest_minor: expected ?? 0,
              money_account_id: from === before ? null : from,
              account_id: from === before ? account_id : null,
            },
          }),
        );
        onDone(data.id);
      }}
    >
      {(form) => (
        <>
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Input form={form} name="bank" label="Bank" />
            <Input form={form} name="reference" label="Number of the deposit (optional)" />
            <Input
              form={form}
              name="amount_minor"
              inputMode="decimal"
              label={`Amount in ${book.currency}`}
            />
            <Input
              form={form}
              name="expected"
              inputMode="decimal"
              label={`Interest expected in ${book.currency}`}
            />
            <Input form={form} name="starts_on" type="date" max={today()} label="Placed on" />
            <Input form={form} name="ends_on" type="date" label="Ends on" />
          </div>
          <p className="text-sm text-muted-foreground">
            The expected interest is only for your overview. It counts as income once the bank has
            paid it.
          </p>
          <Select
            form={form}
            name="from"
            label="Where the money came from"
            empty="Choose one"
            options={[
              ...banks.data
                .filter((account) => account.status === "active")
                .map((account): [string, string] => [account.id, account.name]),
              [before, "It is in the books already"],
            ]}
          />
          {form.watch("from") === before && (
            <Select
              form={form}
              name="account_id"
              label="Account where it is"
              hint="No entry is made. When the bank pays it back, the money leaves this account."
              options={holds(accounts.data)}
            />
          )}
          <TextArea form={form} name="note" label="Note (optional)" />
        </>
      )}
    </FormDialog>
  );
}

const kinds: Record<FixedDeposit["steps"][number]["kind"], string> = {
  placed: "Placed at the bank",
  interest: "Interest paid",
  ended: "Paid back",
  removed: "Taken off the list",
};

export function FixedDepositDetails({ id }: { id: string }) {
  const { open, done, show, close, finish } = useDialogs<{
    name: "interest" | "end" | "remove";
  }>();
  const params = { path: { fixedDepositId: id } };
  const query = useQuery({
    queryKey: ["fixed-deposit", id],
    queryFn: async () => (await call(api.GET("/fixed-deposits/{fixedDepositId}", { params }))).data,
  });
  const { may } = useBooks(query.data?.book_id);
  return (
    <>
      <AccountsTabs bookId={query.data?.book_id} />
      <Loaded query={query}>
        {(deposit) => {
          const amount = (minor: number) => formatMoney(minor, deposit.currency);
          const acts = may("finance.journal.create") && deposit.status === "running";
          const entered = deposit.steps.some((step) => step.entry_id);
          return (
            <>
              <p className="mb-4">
                <Link href="/fixed-deposits" className="link">
                  All fixed deposits
                </Link>
              </p>
              <PageHeader
                title={`Fixed deposit at ${deposit.bank}`}
                intro={deposit.reference ?? undefined}
                action={
                  acts && (
                    <div className="flex flex-wrap gap-3">
                      {!entered && (
                        <Button onClick={() => show({ name: "remove" })}>Take off the list</Button>
                      )}
                      <Button onClick={() => show({ name: "interest" })}>Interest was paid</Button>
                      <Button variant="primary" onClick={() => show({ name: "end" })}>
                        It was paid back
                      </Button>
                    </div>
                  )
                }
              />
              <Done message={done} />
              <div className="space-y-8">
                {deposit.past_end && (
                  <Notice tone="warning">
                    It ended on {formatDay(deposit.ends_on)}. Enter what the bank paid. If the
                    deposit goes on, enter its end and then add the new one.
                  </Notice>
                )}
                {deposit.steps.some((step) => step.waiting) && (
                  <Notice tone="warning">
                    An entry of this deposit is above what one person may post alone, so someone
                    else has to post it. Until then it does not count.
                  </Notice>
                )}
                {deposit.status === "removed" && (
                  <Notice>This deposit was undone, so it is on no list any more.</Notice>
                )}
                <Panel className="p-6">
                  <dl className="grid gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">
                    {(
                      [
                        ["Status", words(deposit)],
                        ["Amount", amount(deposit.amount_minor)],
                        ["Account in the books", deposit.account],
                        ["Placed on", formatDay(deposit.starts_on)],
                        ["Ends on", formatDay(deposit.ends_on)],
                        [
                          "Interest",
                          `${amount(deposit.interest_minor)} paid of ${amount(deposit.expected_interest_minor)} expected`,
                        ],
                      ] as const
                    ).map(([name, value]) => (
                      <div key={name}>
                        <dt className="text-sm text-muted-foreground">{name}</dt>
                        <dd className="font-medium">{value}</dd>
                      </div>
                    ))}
                  </dl>
                  {deposit.note && <p className="mt-4 whitespace-pre-line">{deposit.note}</p>}
                  <p className="mt-4 text-sm text-muted-foreground">
                    {deposit.created_by} entered it.
                  </p>
                </Panel>
                <Section title="What happened">
                  <Panel>
                    <table className="table">
                      <thead>
                        <tr>
                          <th scope="col">What</th>
                          <th scope="col">Date</th>
                          <th scope="col">Entry</th>
                          <th scope="col" className="amount">
                            Interest
                          </th>
                        </tr>
                      </thead>
                      <tbody>
                        {deposit.steps.map((step, i) => (
                          <tr key={i}>
                            <td>
                              {kinds[step.kind]}{" "}
                              {step.waiting && <Badge attention>Waits to be posted</Badge>}
                              {step.correction_id && (
                                <p className="text-sm">
                                  <Link
                                    href={`/corrections/${step.correction_id}`}
                                    className="link"
                                  >
                                    Someone asked to undo it
                                  </Link>
                                </p>
                              )}
                            </td>
                            <td data-label="Date">{formatDay(step.happened_on)}</td>
                            <td data-label="Entry">
                              {step.entry_id ? (
                                <Link href={`/entries/${step.entry_id}`} className="link">
                                  Open the entry
                                </Link>
                              ) : (
                                "None"
                              )}
                            </td>
                            <td data-label="Interest" className="amount">
                              {step.interest_minor ? amount(step.interest_minor) : ""}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </Panel>
                  {entered && (
                    <p className="mt-3 text-sm text-muted-foreground">
                      Was something entered wrongly? Open its entry and undo it there.
                    </p>
                  )}
                </Section>
              </div>
              {(open?.name === "interest" || open?.name === "end") && (
                <BankPaid
                  deposit={deposit}
                  ends={open.name === "end"}
                  onClose={close}
                  onDone={finish}
                />
              )}
              {open?.name === "remove" && (
                <ActionDialog
                  title="Take this deposit off the list?"
                  confirm="Take off the list"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/fixed-deposits/{fixedDepositId}/remove", { params }));
                    await finish("It is off the list.");
                  }}
                >
                  <p>For one that was entered by mistake. The books stay as they are.</p>
                </ActionDialog>
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}

const paidForm = (currency: string) =>
  z.object({
    amount_minor: money(currency),
    happened_on: day,
    money_account_id: chosen("Choose where the money arrived."),
    account_id: z.string().transform((value) => value || null),
  });

function BankPaid({
  deposit,
  ends,
  onClose,
  onDone,
}: {
  deposit: FixedDeposit;
  ends: boolean;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const banks = useMoneyAccounts(deposit.book_id);
  const accounts = useAccounts(deposit.book_id);
  if (!banks.data || !accounts.data) return null;
  const usable = banks.data.filter((account) => account.status === "active");
  const income = accounts.data.filter(
    (account) => account.status === "active" && account.type === "income",
  );
  const { currency } = deposit;
  // Interest that waits to be posted was paid too.
  const waiting = deposit.steps.reduce(
    (sum, step) => sum + (step.kind === "interest" && step.waiting ? step.interest_minor : 0),
    0,
  );
  const left = Math.max(0, deposit.expected_interest_minor - deposit.interest_minor - waiting);
  return (
    <FormDialog
      title={ends ? "The bank paid it back" : "The bank paid interest"}
      schema={paidForm(currency)}
      defaults={{
        amount_minor: ends ? typedMoney(deposit.amount_minor + left, currency) : "",
        happened_on: today(),
        money_account_id: usable.length === 1 ? usable[0]!.id : "",
        account_id: income.find((account) => /interest/i.test(account.name))?.id ?? "",
      }}
      save="Save"
      onClose={onClose}
      onSave={async (body, key) => {
        const params = {
          path: { fixedDepositId: deposit.id },
          header: { "Idempotency-Key": key },
        };
        await call(
          ends
            ? api.POST("/fixed-deposits/{fixedDepositId}/end", { params, body })
            : api.POST("/fixed-deposits/{fixedDepositId}/interest", { params, body }),
        );
        await onDone(
          `${formatMoney(body.amount_minor, currency)} from ${deposit.bank} was entered.`,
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
              label={ends ? `All that came in, in ${currency}` : `Interest in ${currency}`}
            />
            <Input form={form} name="happened_on" type="date" max={today()} label="Arrived on" />
          </div>
          {ends && (
            <p className="text-sm text-muted-foreground">
              What is above {formatMoney(deposit.amount_minor, currency)} counts as interest. If the
              bank kept tax, enter what arrived, and write the tax as an entry of its own.
            </p>
          )}
          <Select
            form={form}
            name="money_account_id"
            label="Arrived in"
            empty="Choose one"
            options={usable.map((account) => [account.id, account.name])}
          />
          <Select
            form={form}
            name="account_id"
            label="Account for the interest"
            empty="Choose one"
            options={income.map((account) => [account.id, account.name])}
          />
        </>
      )}
    </FormDialog>
  );
}
