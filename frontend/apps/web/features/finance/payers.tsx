"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { z } from "zod";

import { FormDialog, Input, Select, TextArea } from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  Loaded,
  LoadMore,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { choices, codesOf } from "@/features/property/words";
import { api, call, type Book, type Payer } from "@/lib/api/client";
import { day, month, optionalEmail, optionalText, text } from "@/lib/forms";
import { formatMoney, today } from "@/lib/format";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";
import { usePages } from "@/lib/use-pages";

import { useBooks } from "./data";
import { InBook, Sums } from "./frame";
import { payerKinds, runStatus, typedMonth } from "./words";

/** Those who pay the society without owning a home, and the bills for them. */
export function Payers() {
  const { may } = useBooks();
  const openNew = useOpenNew();
  const { open, show, close } = useDialogs<{ name: "add" | "month" }>();
  const creates = may("finance.invoice.create");
  return (
    <InBook title="Shops and others">
      {(book) => (
        <>
          <PageHeader
            title="Shops and others"
            intro="Who pays the society without owning a home, such as a shop or a mobile tower. What they owe is kept apart from the dues of homes."
            action={
              creates && (
                <div className="flex flex-wrap gap-3">
                  <Button onClick={() => show({ name: "add" })}>
                    <Plus aria-hidden />
                    Add somebody
                  </Button>
                  <Button variant="primary" onClick={() => show({ name: "month" })}>
                    Prepare the bills of a month
                  </Button>
                </div>
              )
            }
          />
          <div className="space-y-10">
            <Everybody book={book} />
            <Runs book={book} />
          </div>
          {open?.name === "add" && (
            <PayerForm
              title="Add somebody who pays"
              save="Add"
              onClose={close}
              onSave={async (body, key) => {
                const { data } = await call(
                  api.POST("/books/{bookId}/payers", {
                    params: { path: { bookId: book.id }, header: { "Idempotency-Key": key } },
                    body,
                  }),
                );
                openNew(`/payers/${data.id}`);
              }}
            />
          )}
          {open?.name === "month" && (
            <PrepareMonth
              book={book}
              onClose={close}
              onDone={(id) => openNew(`/payers/bills/${id}`)}
            />
          )}
        </>
      )}
    </InBook>
  );
}

function Everybody({ book }: { book: Book }) {
  const payers = useQuery({
    queryKey: ["payers", book.id],
    queryFn: async () =>
      (await call(api.GET("/books/{bookId}/payers", { params: { path: { bookId: book.id } } })))
        .data,
  });
  const money = (minor: number) => formatMoney(minor, book.currency);
  return (
    <Loaded query={payers}>
      {(rows) => (
        <>
          {rows.length > 0 && (
            <Sums
              currency={book.currency}
              items={[
                ["Not paid yet", rows.reduce((sum, row) => sum + row.open_minor, 0)],
                ["Of which late", rows.reduce((sum, row) => sum + row.overdue_minor, 0), true],
                ["Each month", rows.reduce((sum, row) => sum + row.monthly_minor, 0)],
              ]}
            />
          )}
          <Panel>
            {rows.length === 0 ? (
              <Empty>Nobody is on the list yet.</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">Name</th>
                    <th scope="col">Kind</th>
                    <th scope="col" className="amount">
                      Each month
                    </th>
                    <th scope="col" className="amount">
                      Not paid yet
                    </th>
                    <th scope="col" className="amount">
                      Late
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((row) => (
                    <tr key={row.id}>
                      <td>
                        <Link href={`/payers/${row.id}`} className="link">
                          {row.name}
                        </Link>{" "}
                        {row.status === "closed" && <Badge>Closed</Badge>}
                      </td>
                      <td data-label="Kind">{payerKinds[row.kind]}</td>
                      <td data-label="Each month" className="amount">
                        {money(row.monthly_minor)}
                      </td>
                      <td data-label="Not paid yet" className="amount">
                        {money(row.open_minor)}
                      </td>
                      <td data-label="Late" className="amount">
                        {money(row.overdue_minor)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </Panel>
        </>
      )}
    </Loaded>
  );
}

function Runs({ book }: { book: Book }) {
  const runs = usePages(["payer-runs", book.id], (cursor) =>
    call(
      api.GET("/books/{bookId}/payer-runs", {
        params: { path: { bookId: book.id }, query: { cursor } },
      }),
    ),
  );
  return (
    <Section title="Bills that were prepared">
      <Loaded query={runs}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>No bill was prepared yet.</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">What for</th>
                    <th scope="col">Status</th>
                    <th scope="col" className="amount">
                      Bills
                    </th>
                    <th scope="col" className="amount">
                      Total
                    </th>
                    <th scope="col" className="amount">
                      Not paid yet
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((run) => (
                    <tr key={run.id}>
                      <td>
                        <Link href={`/payers/bills/${run.id}`} className="link">
                          {run.title}
                        </Link>
                      </td>
                      <td data-label="Status">
                        <Badge attention={run.status === "in_review"}>
                          {runStatus[run.status]}
                        </Badge>
                      </td>
                      <td data-label="Bills" className="amount">
                        {run.bills}
                      </td>
                      <td data-label="Total" className="amount">
                        {formatMoney(run.total_minor, book.currency)}
                      </td>
                      <td data-label="Not paid yet" className="amount">
                        {formatMoney(run.open_minor, book.currency)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={runs} words="Show earlier bills" />
          </Panel>
        )}
      </Loaded>
    </Section>
  );
}

const payerForm = z.object({
  name: text(120),
  kind: z.enum(codesOf(payerKinds)),
  contact: optionalText(120),
  phone: optionalText(30),
  email: optionalEmail,
  address: optionalText(300),
  tax_number: optionalText(40),
  note: optionalText(500),
});

export function PayerForm({
  title,
  save,
  payer,
  onSave,
  onClose,
}: {
  title: string;
  save: string;
  payer?: Payer;
  onSave: (values: z.output<typeof payerForm>, key: string) => Promise<unknown>;
  onClose: () => void;
}) {
  return (
    <FormDialog
      title={title}
      schema={payerForm}
      defaults={{
        name: payer?.name ?? "",
        kind: payer?.kind ?? "shop",
        contact: payer?.contact ?? "",
        phone: payer?.phone ?? "",
        email: payer?.email ?? "",
        address: payer?.address ?? "",
        tax_number: payer?.tax_number ?? "",
        note: payer?.note ?? "",
      }}
      save={save}
      onClose={onClose}
      onSave={onSave}
    >
      {(form) => (
        <>
          <Input
            form={form}
            name="name"
            label="Name"
            hint="As it stands on the bills, such as Lake Stores."
          />
          <Select form={form} name="kind" label="Kind" options={choices(payerKinds)} />
          <TextArea form={form} name="address" label="Address on the bills (optional)" rows={3} />
          <Input form={form} name="tax_number" label="Tax number on the bills (optional)" />
          <div className="grid gap-4 sm:grid-cols-2">
            <Input form={form} name="contact" label="Who to talk to (optional)" />
            <Input form={form} name="phone" type="tel" label="Phone (optional)" />
          </div>
          <Input form={form} name="email" type="email" label="Email (optional)" />
          <TextArea form={form} name="note" label="Note for the office (optional)" rows={2} />
        </>
      )}
    </FormDialog>
  );
}

function PrepareMonth({
  book,
  onClose,
  onDone,
}: {
  book: Book;
  onClose: () => void;
  onDone: (id: string) => void;
}) {
  return (
    <FormDialog
      title="Prepare the bills of a month"
      schema={z.object({ month, issue_on: day, due_on: z.string().transform((v) => v || null) })}
      defaults={{ month: typedMonth(today()), issue_on: today(), due_on: "" }}
      save="Prepare bills"
      onClose={onClose}
      onSave={async (body, key) => {
        const { data } = await call(
          api.POST("/books/{bookId}/payer-runs", {
            params: { path: { bookId: book.id }, header: { "Idempotency-Key": key } },
            body,
          }),
        );
        onDone(data.id);
      }}
    >
      {(form) => (
        <>
          <p>
            Everybody gets one bill with the amounts that are due each month. Someone else has to
            approve the bills before they count.
          </p>
          <Input form={form} name="month" type="month" label="Month" />
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Input form={form} name="issue_on" type="date" label="Date of the bills" />
            <Input
              form={form}
              name="due_on"
              type="date"
              label="Pay by (optional)"
              hint={`Without one, ${book.due_days} days after the date.`}
            />
          </div>
        </>
      )}
    </FormDialog>
  );
}
