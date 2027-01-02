"use client";

import Link from "next/link";
import { z } from "zod";

import { Done, FormDialog, Input, Select, TextArea } from "@/components/forms";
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
import { api, call, type Book } from "@/lib/api/client";
import { chosen, day, month, text } from "@/lib/forms";
import { formatDay, formatMoney, today } from "@/lib/format";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";
import { usePages } from "@/lib/use-pages";

import { Charges } from "./charges";
import { useAccounts } from "./data";
import { InBook } from "./frame";
import { unitAmounts, unitAmountsHint } from "./unit-amounts-field";
import { billable, runStatus, typedMonth } from "./words";

export function Billing() {
  const { may } = useCurrent();
  const openNew = useOpenNew();
  const { open, done, show, close, finish } = useDialogs<{ name: "month" | "extra" }>();
  const creates = may("finance.invoice.create");
  return (
    <InBook title={t("Monthly bills")}>
      {(book) => (
        <>
          <PageHeader
            title={t("Monthly bills")}
            intro={t(
              "Prepare the bills of a month from the charges below, look through them, and ask someone else to approve them. Only then do owners get them.",
            )}
            action={
              <div className="flex flex-wrap items-center gap-x-5 gap-y-3">
                {may("finance.meter.record") && (
                  <Link href="/meters" className="link">
                    {t("Meters")}
                  </Link>
                )}
                {creates && (
                  <div className="flex flex-wrap items-center gap-3">
                    <Link href="/bring-in?list=bills" className="link">
                      {t("From Excel")}
                    </Link>
                    <Button onClick={() => show({ name: "extra" })}>
                      {t("Prepare extra bills")}
                    </Button>
                    <Button variant="primary" onClick={() => show({ name: "month" })}>
                      {t("Prepare a month")}
                    </Button>
                  </div>
                )}
              </div>
            }
          />
          <Done message={done} />
          <div className="space-y-12">
            <Runs book={book} />
            <Charges book={book} onDone={finish} />
          </div>
          {open?.name === "month" && (
            <PrepareMonth book={book} onClose={close} onDone={(id) => openNew(`/billing/${id}`)} />
          )}
          {open?.name === "extra" && (
            <PrepareExtra book={book} onClose={close} onDone={(id) => openNew(`/billing/${id}`)} />
          )}
        </>
      )}
    </InBook>
  );
}

function Runs({ book }: { book: Book }) {
  const runs = usePages(["billing-runs", book.id], (cursor) =>
    call(
      api.GET("/books/{bookId}/billing-runs", {
        params: { path: { bookId: book.id }, query: { cursor } },
      }),
    ),
  );
  const money = (minor: number) => formatMoney(minor, book.currency);
  return (
    <Section title={t("Bills by month")}>
      <Loaded query={runs}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("No bills were prepared yet. Add the charges first.")}</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("For")}</th>
                    <th scope="col">{t("Date")}</th>
                    <th scope="col">{t("Status")}</th>
                    <th scope="col">{t("Bills")}</th>
                    <th scope="col" className="amount">
                      {t("Total")}
                    </th>
                    <th scope="col" className="amount">
                      {t("Paid")}
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((run) => (
                    <tr key={run.id}>
                      <td>
                        <Link href={`/billing/${run.id}`} className="link">
                          {run.title}
                        </Link>
                      </td>
                      <td data-label={t("Date")}>{formatDay(run.issue_on)}</td>
                      <td data-label={t("Status")}>
                        <Badge attention={run.status === "draft" || run.status === "in_review"}>
                          {runStatus[run.status]}
                        </Badge>
                      </td>
                      <td data-label={t("Bills")}>{run.bills}</td>
                      <td data-label={t("Total")} className="amount">
                        {money(run.total_minor)}
                      </td>
                      <td data-label={t("Paid")} className="amount">
                        {run.status === "published" ? money(run.paid_minor) : ""}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={runs} words={t("Show earlier months")} />
          </Panel>
        )}
      </Loaded>
    </Section>
  );
}

type Prepare = { book: Book; onClose: () => void; onDone: (id: string) => unknown };
const optionalDue = z.string().transform((value) => value || null);

function PrepareMonth({ book, onClose, onDone }: Prepare) {
  return (
    <FormDialog
      title={t("Prepare the bills of a month")}
      schema={monthForm}
      defaults={{ month: typedMonth(today()), issue_on: today(), due_on: "" }}
      save={t("Prepare bills")}
      onClose={onClose}
      onSave={async (body, key) => {
        const { data } = await call(
          api.POST("/books/{bookId}/billing-runs", {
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
            name="month"
            type="month"
            label={t("Month")}
            hint={t("Every charge of this month goes on the bills. Such as 2026-04.")}
          />
          <div className="grid gap-4 sm:grid-cols-2">
            <Input form={form} name="issue_on" type="date" label={t("Date of the bills")} />
            <Input form={form} name="due_on" type="date" label={t("Pay by (optional)")} />
          </div>
          <p className="text-sm text-muted-foreground">
            {t("Without a day to pay by, they are due {due_days} days after their date.", {
              due_days: book.due_days,
            })}
          </p>
        </>
      )}
    </FormDialog>
  );
}
const monthForm = z.object({ month, issue_on: day, due_on: optionalDue });

const extraForm = z.object({
  title: text(80),
  description: text(200),
  account_id: chosen(say("Choose an account.")),
  units: text(200_000),
  issue_on: day,
  due_on: optionalDue,
});

function PrepareExtra({ book, onClose, onDone }: Prepare) {
  const { societyId } = useCurrent();
  const accounts = useAccounts(book.id);
  if (!accounts.data) return null;
  return (
    <FormDialog
      title={t("Prepare extra bills")}
      schema={extraForm}
      defaults={{
        title: "",
        description: "",
        account_id: "",
        units: "",
        issue_on: today(),
        due_on: "",
      }}
      save={t("Prepare bills")}
      onClose={onClose}
      onSave={async ({ title, description, account_id, units, ...dates }, key) => {
        const extra = [
          { description, account_id, units: await unitAmounts(societyId, units, book.currency) },
        ];
        const { data } = await call(
          api.POST("/books/{bookId}/billing-runs", {
            params: { path: { bookId: book.id }, header: { "Idempotency-Key": key } },
            body: { title, ...dates, extra },
          }),
        );
        onDone(data.id);
      }}
    >
      {(form) => (
        <>
          <p>
            {t("For what does not come every month, or what was unpaid before you began here.")}
          </p>
          <Input
            form={form}
            name="title"
            label={t("Name of the bills")}
            hint={t("Such as: Painting of 2026.")}
          />
          <Input
            form={form}
            name="description"
            label={t("Line on the bill")}
            hint={t("Such as: Your share of painting the stairs.")}
          />
          <Select
            form={form}
            name="account_id"
            label={t("Account")}
            hint={t("Use “Opening balances” for what was unpaid before the books began.")}
            empty={t("Choose one")}
            options={billable(accounts.data)}
          />
          <TextArea
            form={form}
            name="units"
            label={t("Units and amounts in {currency}", { currency: book.currency })}
            hint={unitAmountsHint()}
          />
          <div className="grid gap-4 sm:grid-cols-2">
            <Input form={form} name="issue_on" type="date" label={t("Date of the bills")} />
            <Input form={form} name="due_on" type="date" label={t("Pay by (optional)")} />
          </div>
        </>
      )}
    </FormDialog>
  );
}
