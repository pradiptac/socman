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
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";
import { usePages } from "@/lib/use-pages";

import { AskToUndo } from "./ask-correction";
import { useAccounts, useBooks } from "./data";
import { InBook } from "./frame";
import { sources } from "./words";

const views = {
  posted: ["In the books", { status: "posted" }],
  draft: ["Not posted yet", { status: "draft" }],
  manual: ["Written by hand", { status: "posted", manual: true }],
} as const;
type View = keyof typeof views;

export function Entries() {
  const { may } = useBooks();
  const openNew = useOpenNew();
  const { open, show, close } = useDialogs<{ name: "add" }>();
  const [view, setView] = useState<View>("posted");
  return (
    <InBook title="Entries">
      {(book) => (
        <>
          <PageHeader
            title="Entries"
            intro="Every movement in the books. Bills, payments and expenses write theirs by themselves."
            action={
              may("finance.journal.create") && (
                <Button variant="primary" onClick={() => show({ name: "add" })}>
                  Write an entry
                </Button>
              )
            }
          />
          <select
            aria-label="Which entries"
            className="control mb-4 max-w-56"
            value={view}
            onChange={(event) => setView(event.target.value as View)}
          >
            {Object.entries(views).map(([value, [words]]) => (
              <option key={value} value={value}>
                {words}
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
              {view === "draft" ? "Every entry is posted." : "There are no entries yet."}
            </Empty>
          ) : (
            <table className="table">
              <thead>
                <tr>
                  <th scope="col">Entry</th>
                  <th scope="col">Date</th>
                  <th scope="col">Comes from</th>
                  <th scope="col" className="amount">
                    Amount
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
                    <td data-label="Date" className="whitespace-nowrap">
                      {formatDay(entry.posted_on)}
                    </td>
                    <td data-label="Comes from">{sources[entry.source]}</td>
                    <td data-label="Amount" className="amount">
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
            account_id: chosen("Choose an account."),
            debit: optionalMoney(currency),
            credit: optionalMoney(currency),
            note: optionalText(200),
          })
          .refine((line) => !!line.debit !== !!line.credit, {
            path: ["debit"],
            message: "Enter either a debit or a credit.",
          }),
      )
      .min(2, "An entry needs at least two lines.")
      .refine(
        (lines) =>
          lines.reduce((sum, line) => sum + (line.debit ?? 0) - (line.credit ?? 0), 0) === 0,
        "The debits and credits have to be equal.",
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
      title={entry ? "Edit this entry" : "Write an entry"}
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
      save={entry ? "Save changes" : "Save as draft"}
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
          <Input form={form} name="posted_on" type="date" label="Date" />
          <Input
            form={form}
            name="narration"
            label="What happened"
            hint="Such as: Interest that the bank paid."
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
              .map((account) => [account.id, `${account.code} ${account.name}`])}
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
      <legend className="font-medium">Lines</legend>
      {fields.map((field, i) => (
        <div
          key={field.id}
          role="group"
          aria-label={`Line ${i + 1}`}
          className="space-y-2 rounded-md bg-muted p-3"
        >
          <Select
            form={form}
            name={`lines.${i}.account_id`}
            label="Account"
            empty="Choose one"
            options={accounts}
          />
          <div className="grid grid-cols-2 items-start gap-3">
            <Input form={form} name={`lines.${i}.debit`} inputMode="decimal" label="Debit" />
            <Input form={form} name={`lines.${i}.credit`} inputMode="decimal" label="Credit" />
          </div>
          <Input form={form} name={`lines.${i}.note`} label="Note (optional)" />
          {fields.length > 2 && (
            <Button variant="quiet" onClick={() => remove(i)}>
              Remove this line<span className="sr-only">, line {i + 1}</span>
            </Button>
          )}
        </div>
      ))}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <Button onClick={() => append(emptyLine)}>
          <Plus aria-hidden />
          Add a line
        </Button>
        <p role="status" className="tabular-nums">
          Debits {formatMoney(debits, currency)}, credits {formatMoney(credits, currency)}
        </p>
      </div>
      {problem && <p className="text-sm font-medium text-destructive">{problem}</p>}
    </fieldset>
  );
}

const places: Partial<Record<Entry["source"], [path: string, words: string]>> = {
  invoice: ["/bills", "Open the bill"],
  payment: ["/payments", "Open the payment"],
  settlement: ["/payments", "Open the payment"],
  expense: ["/expenses", "Open the expense"],
  correction: ["/corrections", "Open the correction"],
  payer_bill: ["/payer-bills", "Open the bill"],
  fixed_deposit: ["/fixed-deposits", "Open the fixed deposit"],
};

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
    <InBook title="Entry">
      {(book) => (
        <Loaded query={query}>
          {(entry) => {
            const draft = entry.status === "draft";
            const writes = draft && may("finance.journal.create");
            const posts = draft && may("finance.journal.post");
            const undoes =
              entry.status === "posted" &&
              (entry.source === "manual" || entry.source === "fixed_deposit") &&
              !entry.reversed_by &&
              !entry.correction_id &&
              may("finance.correction.request");
            const amount = (minor: number) => formatMoney(minor, book.currency, false);
            const place = places[entry.source];
            return (
              <>
                <p className="mb-4">
                  <Link href="/entries" className="link">
                    All entries
                  </Link>
                </p>
                <PageHeader
                  title={entry.number === null ? "Entry, not posted yet" : `Entry ${entry.number}`}
                  intro={entry.narration}
                  action={
                    <div className="flex flex-wrap gap-3">
                      {writes && (
                        <Button onClick={() => show({ name: "discard", entry })}>Discard</Button>
                      )}
                      {writes && entry.created_by_you && entry.source === "manual" && (
                        <Button onClick={() => show({ name: "edit", entry })}>Edit</Button>
                      )}
                      {posts && entry.can_post && (
                        <Button variant="primary" onClick={() => show({ name: "post", entry })}>
                          Post
                        </Button>
                      )}
                      {undoes && (
                        <Button onClick={() => show({ name: "undo", entry })}>
                          Undo this entry
                        </Button>
                      )}
                    </div>
                  }
                />
                <Done message={done} />
                <div className="space-y-6">
                  {entry.status === "discarded" && (
                    <Notice>This entry was discarded. It never counted.</Notice>
                  )}
                  {posts && !entry.can_post && (
                    <Notice tone="warning">
                      You wrote this entry, and it is above{" "}
                      {formatMoney(book.own_entry_limit_minor, book.currency)}, so someone else has
                      to post it.
                    </Notice>
                  )}
                  {entry.reversed_by && (
                    <Notice tone="warning">
                      This entry was undone by{" "}
                      <Link href={`/entries/${entry.reversed_by.id}`} className="link">
                        entry {entry.reversed_by.number}
                      </Link>
                      .
                    </Notice>
                  )}
                  {entry.correction_id && (
                    <Notice tone="warning">
                      Someone asked to undo this entry.{" "}
                      <Link href={`/corrections/${entry.correction_id}`} className="link">
                        See the request
                      </Link>
                    </Notice>
                  )}
                  <Panel>
                    <table className="table">
                      <thead>
                        <tr>
                          <th scope="col">Account</th>
                          <th scope="col">Note</th>
                          <th scope="col" className="amount">
                            Debit
                          </th>
                          <th scope="col" className="amount">
                            Credit
                          </th>
                        </tr>
                      </thead>
                      <tbody>
                        {entry.lines.map((line, i) => (
                          <tr key={i}>
                            <td>
                              <Link href={`/statements/${line.account_id}`} className="link">
                                {line.account_code} {line.account_name}
                              </Link>
                            </td>
                            <td data-label={line.unit_code || line.note ? "Note" : undefined}>
                              {[line.unit_code, line.note].filter(Boolean).join(", ")}
                            </td>
                            <td
                              data-label={line.debit_minor ? "Debit" : undefined}
                              className="amount"
                            >
                              {line.debit_minor ? amount(line.debit_minor) : ""}
                            </td>
                            <td
                              data-label={line.credit_minor ? "Credit" : undefined}
                              className="amount"
                            >
                              {line.credit_minor ? amount(line.credit_minor) : ""}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                      <tfoot>
                        <tr>
                          <td colSpan={2}>Total</td>
                          <td data-label="Debit" className="amount">
                            {amount(entry.total_minor)}
                          </td>
                          <td data-label="Credit" className="amount">
                            {amount(entry.total_minor)}
                          </td>
                        </tr>
                      </tfoot>
                    </table>
                  </Panel>
                  <div className="space-y-1">
                    <p>
                      For {formatDay(entry.posted_on)}. {entry.created_by} wrote it
                      {entry.posted_at &&
                        `, and ${entry.posted_by ?? "CommunityOS"} posted it on ${formatDateTime(entry.posted_at)}`}
                      .
                    </p>
                    {entry.reverses && (
                      <p>
                        It undoes{" "}
                        <Link href={`/entries/${entry.reverses.id}`} className="link">
                          entry {entry.reverses.number}
                        </Link>
                        .
                      </p>
                    )}
                    {place && entry.source_id && (
                      <p>
                        <Link href={`${place[0]}/${entry.source_id}`} className="link">
                          {place[1]}
                        </Link>
                      </p>
                    )}
                    {draft && <Badge attention>It does not count until it is posted</Badge>}
                  </div>
                </div>
                {open?.name === "edit" && (
                  <EntryForm
                    book={book}
                    entry={open.entry}
                    onClose={close}
                    onDone={() => finish("Changes saved.")}
                  />
                )}
                {open?.name === "post" && (
                  <ActionDialog
                    title="Post this entry?"
                    confirm="Post"
                    tone="primary"
                    onClose={close}
                    onSave={async () => {
                      await call(
                        api.POST("/journals/{journalId}/post", {
                          params,
                          body: { version: open.entry.version },
                        }),
                      );
                      await finish("The entry was posted.");
                    }}
                  >
                    <p>
                      It gets a number and counts from now on. After this it can only be undone.
                    </p>
                  </ActionDialog>
                )}
                {open?.name === "discard" && (
                  <ActionDialog
                    title="Discard this entry?"
                    confirm="Discard"
                    onClose={close}
                    onSave={async () => {
                      await call(api.POST("/journals/{journalId}/discard", { params }));
                      await finish("The entry was discarded.");
                    }}
                  >
                    <p>It never counts in the books.</p>
                  </ActionDialog>
                )}
                {open?.name === "undo" && (
                  <AskToUndo
                    bookId={book.id}
                    kind="journal"
                    subjectId={entry.id}
                    title={`Undo entry ${entry.number}?`}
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
