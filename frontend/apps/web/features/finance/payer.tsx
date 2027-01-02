"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useFieldArray } from "react-hook-form";
import { z } from "zod";

import {
  ActionDialog,
  Checks,
  Done,
  FormDialog,
  Input,
  Select,
  type Form,
} from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  Facts,
  Loaded,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import {
  api,
  call,
  type BookAccount,
  type Payer,
  type PayerBillItem,
  type Tax,
} from "@/lib/api/client";
import { chosen, day, money, month, optionalMonth, text } from "@/lib/forms";
import { formatDay, formatMoney, formatMonth, today } from "@/lib/format";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";

import { useAccounts, useBooks } from "./data";
import { AccountsTabs } from "./frame";
import { PayerForm } from "./payers";
import { useTaxes } from "./taxes";
import { billable, payerKinds, typedMonth } from "./words";

type Due = Payer["dues"][number];
type Finish = (message: string) => Promise<unknown>;

/** One word for a bill of somebody who owns no home, and whether someone should look at it. */
export const payerBillStatus = (
  bill: Pick<PayerBillItem, "status" | "open_minor" | "paid_minor" | "due_on">,
): [words: string, attention: boolean] => {
  if (bill.status === "draft") return ["Waiting for approval", true];
  if (bill.status === "cancelled") return ["Cancelled", false];
  if (bill.status === "discarded") return ["Discarded", false];
  if (bill.open_minor <= 0) return ["Paid", false];
  if (bill.due_on < today()) return ["Late", true];
  return [bill.paid_minor > 0 ? "Partly paid" : "Not paid yet", false];
};

export function PayerBills({
  rows,
  currency,
  names = false,
}: {
  rows: PayerBillItem[];
  currency: string;
  /** Whether the bills are for different people. */
  names?: boolean;
}) {
  return (
    <table className="table">
      <thead>
        <tr>
          <th scope="col">Bill</th>
          {names && <th scope="col">To</th>}
          <th scope="col">Date</th>
          <th scope="col">Pay by</th>
          <th scope="col">Status</th>
          <th scope="col" className="amount">
            Total
          </th>
          <th scope="col" className="amount">
            Not paid yet
          </th>
        </tr>
      </thead>
      <tbody>
        {rows.map((bill) => {
          const [words, attention] = payerBillStatus(bill);
          return (
            <tr key={bill.id}>
              <td>
                <Link href={`/payer-bills/${bill.id}`} className="link">
                  {bill.label ?? "No number yet"}
                  {names ? <span className="sr-only"> for {bill.bill_to}</span> : `, ${bill.title}`}
                </Link>
              </td>
              {names && <td data-label="To">{bill.bill_to}</td>}
              <td data-label="Date">{formatDay(bill.issue_on)}</td>
              <td data-label="Pay by">{formatDay(bill.due_on)}</td>
              <td data-label="Status">
                <Badge attention={attention}>{words}</Badge>
              </td>
              <td data-label="Total" className="amount">
                {formatMoney(bill.total_minor, currency)}
              </td>
              <td data-label="Not paid yet" className="amount">
                {bill.status === "published" ? formatMoney(bill.open_minor, currency) : ""}
              </td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}

export function PayerDetails({ id }: { id: string }) {
  const openNew = useOpenNew();
  const { open, done, show, close, finish } = useDialogs<{
    name: "change" | "close" | "due" | "end" | "remove" | "bill";
    payer: Payer;
    due?: Due;
  }>();
  const query = useQuery({
    queryKey: ["payer", id],
    queryFn: async () =>
      (await call(api.GET("/payers/{payerId}", { params: { path: { payerId: id } } }))).data,
  });
  const { may } = useBooks();
  const creates = may("finance.invoice.create");
  const accounts = useAccounts(query.data?.book_id ?? "", creates && !!query.data);
  const taxes = useTaxes(query.data?.book_id ?? "", creates && !!query.data);
  const save = (payer: Payer, more: object) => {
    const { name, kind, contact, phone, email, address, tax_number, note, status, version } = payer;
    return call(
      api.PATCH("/payers/{payerId}", {
        params: { path: { payerId: id } },
        body: {
          ...{ name, kind, contact, phone, email, address, tax_number, note, status, version },
          ...more,
        },
      }),
    );
  };
  return (
    <>
      <AccountsTabs />
      <Loaded query={query}>
        {(payer) => {
          const active = payer.status === "active";
          const thisMonth = `${typedMonth(today())}-01`;
          return (
            <>
              <p className="mb-4">
                <Link href="/payers" className="link">
                  All shops and others
                </Link>
              </p>
              <PageHeader
                title={payer.name}
                intro={payerKinds[payer.kind]}
                action={
                  creates && (
                    <div className="flex flex-wrap gap-3">
                      <Button onClick={() => show({ name: "close", payer })}>
                        {active ? "Close" : "Open again"}
                      </Button>
                      <Button onClick={() => show({ name: "change", payer })}>Change</Button>
                      {active && (
                        <Button variant="primary" onClick={() => show({ name: "bill", payer })}>
                          Write a bill
                        </Button>
                      )}
                    </div>
                  )
                }
              />
              <Done message={done} />
              {!active && (
                <p className="mb-5">
                  <Badge>Closed, so there are no new bills</Badge>
                </p>
              )}
              <div className="space-y-10">
                <Panel className="space-y-4 p-6">
                  <Facts
                    items={[
                      ["Address", payer.address ?? "Not entered"],
                      ["Tax number", payer.tax_number ?? "Not entered"],
                      [
                        "Talk to",
                        [payer.contact, payer.phone, payer.email].filter(Boolean).join(", ") ||
                          "Not entered",
                      ],
                    ]}
                  />
                  {payer.note && <Prose>{payer.note}</Prose>}
                </Panel>
                <Section
                  title="Due each month"
                  action={
                    creates &&
                    active && (
                      <Button onClick={() => show({ name: "due", payer })}>
                        <Plus aria-hidden />
                        Add an amount
                      </Button>
                    )
                  }
                >
                  <Panel>
                    {payer.dues.length === 0 ? (
                      <Empty>Nothing is due each month. You can still write single bills.</Empty>
                    ) : (
                      <ul className="divide-y divide-border">
                        {payer.dues.map((due) => {
                          const over = !!due.last_month && due.last_month < thisMonth;
                          const taxed = (due.tax_ids ?? [])
                            .map((tax) => taxes.data?.find((t) => t.id === tax)?.name)
                            .filter(Boolean);
                          return (
                            <li
                              key={due.id}
                              className="flex flex-wrap items-start justify-between gap-x-6 gap-y-1 px-4 py-3"
                            >
                              <div>
                                <p className="flex flex-wrap items-center gap-x-3">
                                  <span className="font-semibold">{due.name}</span>
                                  {over && <Badge>Ended</Badge>}
                                  {due.first_month > thisMonth && <Badge>Not started</Badge>}
                                </p>
                                <p>
                                  {formatMoney(due.amount_minor, payer.currency)}
                                  {taxed.length > 0 && `, plus ${taxed.join(" and ")}`}
                                </p>
                                <p className="text-sm text-muted-foreground">
                                  {due.last_month
                                    ? `${formatMonth(due.first_month)} to ${formatMonth(due.last_month)}`
                                    : `Since ${formatMonth(due.first_month)}`}
                                  , goes to {due.account_name}
                                  {due.billed_until &&
                                    `, billed until ${formatMonth(due.billed_until)}`}
                                </p>
                              </div>
                              {creates && !over && (
                                <div className="flex gap-4">
                                  {!due.billed_until && (
                                    <Button
                                      variant="quiet"
                                      onClick={() => show({ name: "remove", payer, due })}
                                    >
                                      Remove<span className="sr-only"> {due.name}</span>
                                    </Button>
                                  )}
                                  <Button
                                    variant="quiet"
                                    onClick={() => show({ name: "end", payer, due })}
                                  >
                                    End<span className="sr-only"> {due.name}</span>
                                  </Button>
                                </div>
                              )}
                            </li>
                          );
                        })}
                      </ul>
                    )}
                  </Panel>
                </Section>
                <Section title="Bills">
                  <Panel>
                    {payer.bills.length === 0 ? (
                      <Empty>There is no bill yet.</Empty>
                    ) : (
                      <PayerBills rows={payer.bills} currency={payer.currency} />
                    )}
                  </Panel>
                </Section>
              </div>
              {open?.name === "change" && (
                <PayerForm
                  title={`Change ${open.payer.name}`}
                  save="Save changes"
                  payer={open.payer}
                  onClose={close}
                  onSave={async (values) => {
                    await save(open.payer, values);
                    await finish("The details were saved. Bills that were sent stay as they are.");
                  }}
                />
              )}
              {open?.name === "close" && (
                <ActionDialog
                  title={active ? `Close ${payer.name}?` : `Open ${payer.name} again?`}
                  confirm={active ? "Close" : "Open again"}
                  tone={active ? "danger" : "primary"}
                  onClose={close}
                  onSave={async () => {
                    await save(open.payer, { status: active ? "closed" : "active" });
                    await finish(
                      active
                        ? "It was closed. What is not paid yet stays open."
                        : "It is open again.",
                    );
                  }}
                >
                  <p>
                    {active
                      ? "There are no new bills after that. Bills that were sent can still be paid."
                      : "It gets bills again for what is due each month."}
                  </p>
                </ActionDialog>
              )}
              {open?.name === "due" && accounts.data && taxes.data && (
                <AddDue
                  payer={payer}
                  accounts={accounts.data}
                  taxes={taxes.data}
                  onClose={close}
                  onDone={finish}
                />
              )}
              {open?.name === "bill" && accounts.data && taxes.data && (
                <WriteBill
                  payer={payer}
                  accounts={accounts.data}
                  taxes={taxes.data}
                  onClose={close}
                  onDone={(run) => openNew(`/payers/bills/${run}`)}
                />
              )}
              {open?.name === "end" && open.due && (
                <EndDue due={open.due} onClose={close} onDone={finish} />
              )}
              {open?.name === "remove" && open.due && (
                <ActionDialog
                  title={`Remove ${open.due.name}?`}
                  confirm="Remove"
                  onClose={close}
                  onSave={async () => {
                    await call(
                      api.DELETE("/payer-dues/{payerDueId}", {
                        params: { path: { payerDueId: open.due!.id } },
                      }),
                    );
                    await finish(`${open.due!.name} was removed.`);
                  }}
                >
                  <p>No bill used it yet, so nothing else changes.</p>
                </ActionDialog>
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}

const added = (taxes: Tax[]) =>
  taxes
    .filter((tax) => tax.kind === "added" && tax.status === "active")
    .map((tax): [string, string] => [tax.id, tax.name]);

function AddDue({
  payer,
  accounts,
  taxes,
  onClose,
  onDone,
}: {
  payer: Payer;
  accounts: BookAccount[];
  taxes: Tax[];
  onClose: () => void;
  onDone: Finish;
}) {
  const offered = added(taxes);
  return (
    <FormDialog
      title="Add an amount that is due each month"
      schema={z.object({
        name: text(80),
        amount_minor: money(payer.currency),
        account_id: chosen("Choose an account."),
        tax_ids: z.array(z.string()),
        first_month: month,
        last_month: optionalMonth,
      })}
      defaults={{
        name: "",
        amount_minor: "",
        account_id: "",
        tax_ids: [],
        first_month: typedMonth(today()),
        last_month: "",
      }}
      save="Add amount"
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/payers/{payerId}/dues", { params: { path: { payerId: payer.id } }, body }),
        );
        await onDone(`${body.name} is on the bills from ${formatMonth(body.first_month)} on.`);
      }}
    >
      {(form) => (
        <>
          <Input
            form={form}
            name="name"
            label="What for"
            hint="It stands on the bill, such as Rent of the shop."
          />
          <Input
            form={form}
            name="amount_minor"
            inputMode="decimal"
            label={`Amount in ${payer.currency} each month`}
            hint="Before tax."
          />
          <Select
            form={form}
            name="account_id"
            label="Goes to"
            empty="Choose an account"
            options={billable(accounts)}
          />
          {offered.length > 0 && (
            <Checks form={form} name="tax_ids" label="Taxes on it" options={offered} />
          )}
          <div className="grid gap-4 sm:grid-cols-2">
            <Input form={form} name="first_month" type="month" label="First month" />
            <Input form={form} name="last_month" type="month" label="Last month (optional)" />
          </div>
        </>
      )}
    </FormDialog>
  );
}

function EndDue({ due, onClose, onDone }: { due: Due; onClose: () => void; onDone: Finish }) {
  return (
    <FormDialog
      title={`End ${due.name}`}
      schema={z.object({ last_month: month })}
      defaults={{ last_month: typedMonth(due.last_month ?? today()) }}
      save="End it"
      tone="danger"
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/payer-dues/{payerDueId}/end", {
            params: { path: { payerDueId: due.id } },
            body,
          }),
        );
        await onDone(`${due.name} is on no bill after ${formatMonth(body.last_month)}.`);
      }}
    >
      {(form) => (
        <Input
          form={form}
          name="last_month"
          type="month"
          label="Last month"
          hint="It is still on the bill of this month. For a new price, end it and add the new amount."
        />
      )}
    </FormDialog>
  );
}

const billForm = (currency: string) =>
  z.object({
    title: text(80),
    issue_on: day,
    due_on: z.string().transform((value) => value || null),
    lines: z.array(
      z.object({
        description: text(200),
        account_id: chosen("Choose an account."),
        amount_minor: money(currency),
        tax_ids: z.array(z.string()),
      }),
    ),
  });
type BillFields = z.input<ReturnType<typeof billForm>>;
const emptyLine = { description: "", account_id: "", amount_minor: "", tax_ids: [] };

/** A bill for something that is not due every month. */
function WriteBill({
  payer,
  accounts,
  taxes,
  onClose,
  onDone,
}: {
  payer: Payer;
  accounts: BookAccount[];
  taxes: Tax[];
  onClose: () => void;
  onDone: (run: string) => void;
}) {
  return (
    <FormDialog
      title={`Write a bill for ${payer.name}`}
      schema={billForm(payer.currency)}
      defaults={{ title: "", issue_on: today(), due_on: "", lines: [emptyLine] }}
      save="Ask for approval"
      onClose={onClose}
      onSave={async (values, key) => {
        const { data } = await call(
          api.POST("/books/{bookId}/payer-runs", {
            params: { path: { bookId: payer.book_id }, header: { "Idempotency-Key": key } },
            body: { ...values, payer_id: payer.id },
          }),
        );
        onDone(data.id);
      }}
    >
      {(form) => (
        <>
          <p>Someone else has to approve it before it counts.</p>
          <Input form={form} name="title" label="Title" hint="Such as Repair of the shop door." />
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Input form={form} name="issue_on" type="date" label="Date of the bill" />
            <Input form={form} name="due_on" type="date" label="Pay by (optional)" />
          </div>
          <BillLines
            form={form}
            currency={payer.currency}
            accounts={billable(accounts)}
            taxes={added(taxes)}
          />
        </>
      )}
    </FormDialog>
  );
}

function BillLines({
  form,
  currency,
  accounts,
  taxes,
}: {
  form: Form<BillFields>;
  currency: string;
  accounts: [string, string][];
  taxes: [string, string][];
}) {
  const { fields, append, remove } = useFieldArray({ control: form.control, name: "lines" });
  return (
    <fieldset className="space-y-3">
      <legend className="font-medium">What the bill is for</legend>
      {fields.map((field, i) => (
        <div
          key={field.id}
          role="group"
          aria-label={`Line ${i + 1}`}
          className="space-y-2 rounded-md bg-muted p-3"
        >
          <Input form={form} name={`lines.${i}.description`} label="What for" />
          <div className="grid items-start gap-3 sm:grid-cols-2">
            <Input
              form={form}
              name={`lines.${i}.amount_minor`}
              inputMode="decimal"
              label={`Amount in ${currency}`}
            />
            <Select
              form={form}
              name={`lines.${i}.account_id`}
              label="Goes to"
              empty="Choose an account"
              options={accounts}
            />
          </div>
          {taxes.length > 0 && (
            <Checks form={form} name={`lines.${i}.tax_ids`} label="Taxes on it" options={taxes} />
          )}
          {fields.length > 1 && (
            <Button variant="quiet" onClick={() => remove(i)}>
              Remove this line<span className="sr-only">, line {i + 1}</span>
            </Button>
          )}
        </div>
      ))}
      {fields.length < 20 && (
        <Button onClick={() => append(emptyLine)}>
          <Plus aria-hidden />
          Add a line
        </Button>
      )}
    </fieldset>
  );
}
