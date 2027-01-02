"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { useFieldArray } from "react-hook-form";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, Select, type Form } from "@/components/forms";
import { Badge, Button, Empty, Loaded, LoadMore, Notice, PageHeader, Panel } from "@/components/ui";
import { api, call, type Book, type Entry } from "@/lib/api/client";
import { chosen, day, minorUnits, optionalMoney, optionalText, text } from "@/lib/forms";
import { formatDateTime, formatDay, formatMoney, today, typedMoney } from "@/lib/format";
import { t, tx } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";
import { usePages } from "@/lib/use-pages";
import { accountName } from "@/lib/standard-names";

import { AskToUndo } from "./ask-correction";
import { useAccounts, useBooks } from "./data";
import { InBook } from "./frame";
import { sources } from "./words";

const views = {
  posted: [() => t("In the books"), { status: "posted" }],
  draft: [() => t("Not posted yet"), { status: "draft" }],
  manual: [() => t("Written by hand"), { status: "posted", manual: true }],
} as const;
type View = keyof typeof views;

export function Entries() {
  const { may } = useBooks();
  const openNew = useOpenNew();
  const { open, show, close } = useDialogs<{ name: "add" }>();
  const [view, setView] = useState<View>("posted");
  return (
    <InBook title={t("Entries")}>
      {(book) => (
        <>
          <PageHeader
            title={t("Entries")}
            intro={t(
              "Every movement in the books. Bills, payments and expenses write theirs by themselves.",
            )}
            action={
              may("finance.journal.create") && (
                <Button variant="primary" onClick={() => show({ name: "add" })}>
                  {t("Write an entry")}
                </Button>
              )
            }
          />
          <select
            aria-label={t("Which entries")}
            className="control mb-4 max-w-56"
            value={view}
            onChange={(event) => setView(event.target.value as View)}
          >
            {Object.entries(views).map(([value, [words]]) => (
              <option key={value} value={value}>
                {words()}
              </option>
            ))}
          </select>
          <EntryList book={book} view={view} />
          {open && (
            <EntryForm book={book} onClose={close} onDone={(id) => openNew(`/entries/${id}`)} />
          )}
        </>
      )}
    </InBook>
  );
}

function EntryList({ book, view }: { book: Book; view: View }) {
  const entries = usePages(["entries", book.id, view], (cursor) =>
    call(
      api.GET("/books/{bookId}/journals", {
        params: { path: { bookId: book.id }, query: { ...views[view][1], cursor } },
      }),
    ),
  );
  return (
    <Loaded query={entries}>
      {(rows) => (
        <Panel>
          {rows.length === 0 ? (
            <Empty>
              {view === "draft" ? t("Every entry is posted.") : t("There are no entries yet.")}
            </Empty>
          ) : (
            <table className="table">
              <thead>
                <tr>
                  <th scope="col">{t("Entry")}</th>
                  <th scope="col">{t("Date")}</th>
                  <th scope="col">{t("Comes from")}</th>
                  <th scope="col" className="amount">
                    {t("Amount")}
                  </th>
                </tr>
              </thead>
              <tbody>
                {rows.map((entry) => (
                  <tr key={entry.id}>
                    <td>
                      <Link href={`/entries/${entry.id}`} className="link">
                        {entry.number !== null && `${entry.number}. `}
                        {entry.narration}
                      </Link>
                    </td>
                    <td data-label={t("Date")} className="whitespace-nowrap">
                      {formatDay(entry.posted_on)}
                    </td>
                    <td data-label={t("Comes from")}>{sources[entry.source]}</td>
                    <td data-label={t("Amount")} className="amount">
                      {formatMoney(entry.total_minor, book.currency)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
          <LoadMore query={entries} />
        </Panel>
      )}
    </Loaded>
  );
}

const entryForm = (currency: string) =>
  z.object({
    posted_on: day,
    narration: text(300),
    lines: z
      .array(
        z
          .object({
            account_id: chosen(t("Choose an account.")),
            debit: optionalMoney(currency),
            credit: optionalMoney(currency),
            note: optionalText(200),
          })
          .refine((line) => !!line.debit !== !!line.credit, {
            path: ["debit"],
            message: t("Enter either a debit or a credit."),
          }),
      )
      .min(2, t("An entry needs at least two lines."))
      .refine(
        (lines) =>
          lines.reduce((sum, line) => sum + (line.debit ?? 0) - (line.credit ?? 0), 0) === 0,
        t("The debits and credits have to be equal."),
      ),
  });
type EntryFields = z.input<ReturnType<typeof entryForm>>;

const emptyLine = { account_id: "", debit: "", credit: "", note: "" };

function EntryForm({
  book,
  entry,
  onClose,
  onDone,
}: {
  book: Book;
  entry?: Entry;
  onClose: () => void;
  onDone: (id: string) => unknown;
}) {
  const accounts = useAccounts(book.id);
  if (!accounts.data) return null;
  const { currency } = book;
  const typed = (minor: number) => (minor ? typedMoney(minor, currency) : "");
  return (
    <FormDialog
      title={entry ? t("Edit this entry") : t("Write an entry")}
      schema={entryForm(currency)}
      defaults={{
        posted_on: entry?.posted_on ?? today(),
        narration: entry?.narration ?? "",
        lines: entry?.lines.map((line) => ({
          account_id: line.account_id,
          debit: typed(line.debit_minor),
          credit: typed(line.credit_minor),
          note: line.note ?? "",
        })) ?? [emptyLine, emptyLine],
      }}
      save={entry ? t("Save changes") : t("Save as draft")}
      onClose={onClose}
      onSave={async ({ lines, ...values }, key) => {
        const body = {
          ...values,
          lines: lines.map(({ debit, credit, ...line }) => ({
            ...line,
            debit_minor: debit ?? 0,
            credit_minor: credit ?? 0,
          })),
        };
        if (entry) {
          await call(
            api.PUT("/journals/{journalId}", {
              params: { path: { journalId: entry.id } },
              body: { ...body, version: entry.version },
            }),
          );
          return onDone(entry.id);
        }
        const { data } = await call(
          api.POST("/books/{bookId}/journals", {
            params: { path: { bookId: book.id }, header: { "Idempotency-Key": key } },
            body,
          }),
        );
        return onDone(data.id);
      }}
    >
      {(form) => (
        <>
          <Input form={form} name="posted_on" type="date" label={t("Date")} />
          <Input
            form={form}
            name="narration"
            label={t("What happened")}
            hint={t("Such as: Interest that the bank paid.")}
          />
          <Lines
            form={form}
            currency={currency}
            accounts={accounts.data
              // Only bills and payments change what others owe or have paid ahead.
              .filter(
                (account) =>
                  account.status === "active" &&
                  account.purpose !== "dues" &&
                  account.purpose !== "credit" &&
                  account.purpose !== "payers",
              )
              .map((account) => [account.id, `${account.code} ${accountName(account.name)}`])}
          />
        </>
      )}
    </FormDialog>
  );
}

function Lines({
  form,
  currency,
  accounts,
}: {
  form: Form<EntryFields>;
  currency: string;
  accounts: [string, string][];
}) {
  const { fields, append, remove } = useFieldArray({ control: form.control, name: "lines" });
  const lines = form.watch("lines");
  const sum = (side: "debit" | "credit") =>
    lines.reduce((total, line) => total + (minorUnits(line[side], currency) ?? 0), 0);
  const [debits, credits] = [sum("debit"), sum("credit")];
  const wrong = form.formState.errors.lines;
  // What was wrong with the sums at the last attempt may be right by now.
  const problem = debits === credits ? undefined : (wrong?.root?.message ?? wrong?.message);
  return (
    <fieldset className="space-y-3">
      <legend className="font-medium">{t("Lines")}</legend>
      {fields.map((field, i) => (
        <div
          key={field.id}
          role="group"
          aria-label={t("Line {i}", { i: i + 1 })}
          className="space-y-2 rounded-md bg-muted p-3"
        >
          <Select
            form={form}
            name={`lines.${i}.account_id`}
            label={t("Account")}
            empty={t("Choose one")}
            options={accounts}
          />
          <div className="grid grid-cols-2 items-start gap-3">
            <Input form={form} name={`lines.${i}.debit`} inputMode="decimal" label={t("Debit")} />
            <Input form={form} name={`lines.${i}.credit`} inputMode="decimal" label={t("Credit")} />
          </div>
          <Input form={form} name={`lines.${i}.note`} label={t("Note (optional)")} />
          {fields.length > 2 && (
            <Button variant="quiet" onClick={() => remove(i)}>
              {t("Remove this line")}
              <span className="sr-only">{t(", line {i}", { i: i + 1 })}</span>
            </Button>
          )}
        </div>
      ))}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <Button onClick={() => append(emptyLine)}>
          <Plus aria-hidden />
          {t("Add a line")}
        </Button>
        <p role="status" className="tabular-nums">
          {t("Debits {debits}, credits {credits}", {
            debits: formatMoney(debits, currency),
            credits: formatMoney(credits, currency),
          })}
        </p>
      </div>
      {problem && <p className="text-sm font-medium text-destructive">{problem}</p>}
    </fieldset>
  );
}

const places: Partial<Record<Entry["source"], [path: string, words: () => string]>> = {
  invoice: ["/bills", () => t("Open the bill")],
  payment: ["/payments", () => t("Open the payment")],
  settlement: ["/payments", () => t("Open the payment")],
  expense: ["/expenses", () => t("Open the expense")],
  correction: ["/corrections", () => t("Open the correction")],
  payer_bill: ["/payer-bills", () => t("Open the bill")],
  fixed_deposit: ["/fixed-deposits", () => t("Open the fixed deposit")],
  payroll: ["/staff/payroll", () => t("Open the pay of this month")],
  payroll_payment: ["/staff/payroll", () => t("Open the pay of this month")],
};

/** These are corrected by themselves. Others follow from a bill or a payment, which is corrected instead. */
const undoable: Entry["source"][] = ["manual", "fixed_deposit", "payroll", "payroll_payment"];

export function EntryDetails({ id }: { id: string }) {
  const { may } = useBooks();
  const { open, done, show, close, finish } = useDialogs<{
    name: "edit" | "post" | "discard" | "undo";
    entry: Entry;
  }>();
  const params = { path: { journalId: id } };
  const query = useQuery({
    queryKey: ["entry", id],
    queryFn: async () => (await call(api.GET("/journals/{journalId}", { params }))).data,
  });
  return (
    <InBook title={t("Entry")}>
      {(book) => (
        <Loaded query={query}>
          {(entry) => {
            const draft = entry.status === "draft";
            const writes = draft && may("finance.journal.create");
            const posts = draft && may("finance.journal.post");
            const undoes =
              entry.status === "posted" &&
              undoable.includes(entry.source) &&
              !entry.reversed_by &&
              !entry.correction_id &&
              may("finance.correction.request");
            const amount = (minor: number) => formatMoney(minor, book.currency, false);
            const place = places[entry.source];
            return (
              <>
                <p className="mb-4">
                  <Link href="/entries" className="link">
                    {t("All entries")}
                  </Link>
                </p>
                <PageHeader
                  title={
                    entry.number === null
                      ? t("Entry, not posted yet")
                      : t("Entry {number}", { number: entry.number })
                  }
                  intro={entry.narration}
                  action={
                    <div className="flex flex-wrap gap-3">
                      {writes && (
                        <Button onClick={() => show({ name: "discard", entry })}>
                          {t("Discard")}
                        </Button>
                      )}
                      {writes && entry.created_by_you && entry.source === "manual" && (
                        <Button onClick={() => show({ name: "edit", entry })}>{t("Edit")}</Button>
                      )}
                      {posts && entry.can_post && (
                        <Button variant="primary" onClick={() => show({ name: "post", entry })}>
                          {t("Post")}
                        </Button>
                      )}
                      {undoes && (
                        <Button onClick={() => show({ name: "undo", entry })}>
                          {t("Undo this entry")}
                        </Button>
                      )}
                    </div>
                  }
                />
                <Done message={done} />
                <div className="space-y-6">
                  {entry.status === "discarded" && (
                    <Notice>{t("This entry was discarded. It never counted.")}</Notice>
                  )}
                  {posts && !entry.can_post && (
                    <Notice tone="warning">
                      {t(
                        "You wrote this entry, and it is above {own_entry_limit_minor}, so someone else has to post it.",
                        {
                          own_entry_limit_minor: formatMoney(
                            book.own_entry_limit_minor,
                            book.currency,
                          ),
                        },
                      )}
                    </Notice>
                  )}
                  {entry.reversed_by && (
                    <Notice tone="warning">
                      {tx(
                        "This entry was undone by <1>entry {number}</1>.",
                        { number: entry.reversed_by.number },
                        {
                          1: (inner) => (
                            <Link href={`/entries/${entry.reversed_by?.id}`} className="link">
                              {inner}
                            </Link>
                          ),
                        },
                      )}
                    </Notice>
                  )}
                  {entry.correction_id && (
                    <Notice tone="warning">
                      {tx(
                        "Someone asked to undo this entry. <1>See the request</1>",
                        {},
                        {
                          1: (inner) => (
                            <Link href={`/corrections/${entry.correction_id}`} className="link">
                              {inner}
                            </Link>
                          ),
                        },
                      )}
                    </Notice>
                  )}
                  <Panel>
                    <table className="table">
                      <thead>
                        <tr>
                          <th scope="col">{t("Account")}</th>
                          <th scope="col">{t("Note")}</th>
                          <th scope="col" className="amount">
                            {t("Debit")}
                          </th>
                          <th scope="col" className="amount">
                            {t("Credit")}
                          </th>
                        </tr>
                      </thead>
                      <tbody>
                        {entry.lines.map((line, i) => (
                          <tr key={i}>
                            <td>
                              <Link href={`/statements/${line.account_id}`} className="link">
                                {line.account_code} {accountName(line.account_name)}
                              </Link>
                            </td>
                            <td data-label={line.unit_code || line.note ? t("Note") : undefined}>
                              {[line.unit_code, line.note].filter(Boolean).join(", ")}
                            </td>
                            <td
                              data-label={line.debit_minor ? t("Debit") : undefined}
                              className="amount"
                            >
                              {line.debit_minor ? amount(line.debit_minor) : ""}
                            </td>
                            <td
                              data-label={line.credit_minor ? t("Credit") : undefined}
                              className="amount"
                            >
                              {line.credit_minor ? amount(line.credit_minor) : ""}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                      <tfoot>
                        <tr>
                          <td colSpan={2}>{t("Total")}</td>
                          <td data-label={t("Debit")} className="amount">
                            {amount(entry.total_minor)}
                          </td>
                          <td data-label={t("Credit")} className="amount">
                            {amount(entry.total_minor)}
                          </td>
                        </tr>
                      </tfoot>
                    </table>
                  </Panel>
                  <div className="space-y-1">
                    <p>
                      {t("For {posted_on}. {created_by} wrote it{posted_at}.", {
                        posted_on: formatDay(entry.posted_on),
                        created_by: entry.created_by,
                        posted_at:
                          entry.posted_at &&
                          t(", and {posted_by} posted it on {posted_at}", {
                            posted_by: entry.posted_by ?? t("CommunityOS"),
                            posted_at: formatDateTime(entry.posted_at),
                          }),
                      })}
                    </p>
                    {entry.reverses && (
                      <p>
                        {tx(
                          "It undoes <1>entry {number}</1>.",
                          { number: entry.reverses.number },
                          {
                            1: (inner) => (
                              <Link href={`/entries/${entry.reverses?.id}`} className="link">
                                {inner}
                              </Link>
                            ),
                          },
                        )}
                      </p>
                    )}
                    {place && entry.source_id && (
                      <p>
                        <Link href={`${place[0]}/${entry.source_id}`} className="link">
                          {place[1]()}
                        </Link>
                      </p>
                    )}
                    {draft && <Badge attention>{t("It does not count until it is posted")}</Badge>}
                  </div>
                </div>
                {open?.name === "edit" && (
                  <EntryForm
                    book={book}
                    entry={open.entry}
                    onClose={close}
                    onDone={() => finish(t("Changes saved."))}
                  />
                )}
                {open?.name === "post" && (
                  <ActionDialog
                    title={t("Post this entry?")}
                    confirm={t("Post")}
                    tone="primary"
                    onClose={close}
                    onSave={async () => {
                      await call(
                        api.POST("/journals/{journalId}/post", {
                          params,
                          body: { version: open.entry.version },
                        }),
                      );
                      await finish(t("The entry was posted."));
                    }}
                  >
                    <p>
                      {t(
                        "It gets a number and counts from now on. After this it can only be undone.",
                      )}
                    </p>
                  </ActionDialog>
                )}
                {open?.name === "discard" && (
                  <ActionDialog
                    title={t("Discard this entry?")}
                    confirm={t("Discard")}
                    onClose={close}
                    onSave={async () => {
                      await call(api.POST("/journals/{journalId}/discard", { params }));
                      await finish(t("The entry was discarded."));
                    }}
                  >
                    <p>{t("It never counts in the books.")}</p>
                  </ActionDialog>
                )}
                {open?.name === "undo" && (
                  <AskToUndo
                    bookId={book.id}
                    kind="journal"
                    subjectId={entry.id}
                    title={t("Undo entry {number}?", { number: entry.number })}
                    onClose={close}
                    onDone={finish}
                  />
                )}
              </>
            );
          }}
        </Loaded>
      )}
    </InBook>
  );
}
