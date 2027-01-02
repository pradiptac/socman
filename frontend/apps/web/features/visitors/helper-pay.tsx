"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, Select } from "@/components/forms";
import { Figures } from "@/components/figures";
import { Button, Empty, FormError, Loaded, PageHeader, Panel, Section } from "@/components/ui";
import { api, call, errorMessage, type HelperPay as Pay } from "@/lib/api/client";
import { cn } from "@/lib/cn";
import { day, money, month, optionalText } from "@/lib/forms";
import { formatDay, formatMoney, formatMonth, today, typedMoney } from "@/lib/format";
import { count, dates, t } from "@/lib/language";
import { gateGoesOn, useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

const monthAfter = (first: string, n: number) => {
  const date = new Date(`${first}T00:00:00Z`);
  date.setUTCMonth(date.getUTCMonth() + n);
  return date.toISOString().slice(0, 10);
};

type Open =
  | { name: "wage" | "no wage" | "change" | "paid" }
  | { name: "remove"; payment: Pay["payments"][number] };

/** What a home notes about the pay of somebody who works there. Only that home sees it. */
export function HelperPay({ id }: { id: string }) {
  const { me } = useCurrent();
  const [shown, setShown] = useState<string>();
  const { open, done, show, close, finish } = useDialogs<Open>();
  const query = useQuery({
    queryKey: ["helper-pay", id, shown],
    placeholderData: (before) => before,
    queryFn: async () =>
      (
        await call(
          api.GET("/helper-engagements/{engagementId}/pay", {
            params: { path: { engagementId: id }, query: { month: shown?.slice(0, 7) } },
          }),
        )
      ).data,
  });
  const writes = gateGoesOn(me);
  return (
    <Loaded query={query}>
      {(pay) => {
        const amount = (minor: number) => formatMoney(minor, pay.currency);
        return (
          <>
            <p className="mb-4">
              <Link href={pay.ended ? "/helpers" : `/helpers/${pay.helper_id}`} className="link">
                {pay.ended ? t("Household help") : pay.helper_name}
              </Link>
            </p>
            <PageHeader
              title={t("Pay of {name}", { name: pay.helper_name })}
              intro={t(
                "Only the people of {unit} see this. It is a note for you: no money moves here.",
                { unit: pay.unit_code },
              )}
            />
            <Done message={done} />
            <div className="mb-6 flex flex-wrap items-center gap-x-4 gap-y-2">
              <Button
                disabled={pay.month <= pay.first_month}
                onClick={() => setShown(monthAfter(pay.month, -1))}
              >
                {t("Month before")}
              </Button>
              <h2 aria-live="polite">{formatMonth(pay.month)}</h2>
              <Button
                disabled={pay.month >= pay.last_month}
                onClick={() => setShown(monthAfter(pay.month, 1))}
              >
                {t("Next month")}
              </Button>
            </div>
            <Figures
              items={[
                {
                  label: pay.due_minor < 0 ? t("Paid too much so far") : t("Still to pay"),
                  value: amount(Math.abs(pay.due_minor)),
                },
                { label: t("Earned this month"), value: amount(pay.earned_minor) },
                {
                  label: pay.before_minor < 0 ? t("Paid ahead before") : t("Open from before"),
                  value: amount(Math.abs(pay.before_minor)),
                },
                { label: t("Days worked"), value: pay.days_worked },
              ]}
            />
            <div className="space-y-10">
              <Section
                title={t("Wage")}
                action={
                  writes && (
                    <div className="flex flex-wrap gap-3">
                      <Button onClick={() => show({ name: "change" })}>
                        {t("Add or take off something")}
                      </Button>
                      {pay.wage && (
                        <Button onClick={() => show({ name: "no wage" })}>
                          {t("Remove the wage")}
                        </Button>
                      )}
                      <Button
                        variant={pay.wage ? "secondary" : "primary"}
                        onClick={() => show({ name: "wage" })}
                      >
                        {pay.wage ? t("Change the wage") : t("Enter the wage")}
                      </Button>
                    </div>
                  )
                }
              >
                <Panel className="space-y-1 p-4 sm:p-6">
                  {pay.wage ? (
                    <p>
                      {pay.wage.per === "month"
                        ? t("{amount} for each month", { amount: amount(pay.wage.amount_minor) })
                        : t("{amount} for each day of work", {
                            amount: amount(pay.wage.amount_minor),
                          })}
                      {", "}
                      {t("since {since}", { since: formatMonth(pay.wage.first_month) })}
                    </p>
                  ) : (
                    <p>{t("You have not entered a wage for this month yet.")}</p>
                  )}
                  {pay.wage?.per === "month" && (
                    <p className="text-sm text-muted-foreground">
                      {t(
                        "A wage for the month counts in full. Take something off yourself if that is what you agreed for days off.",
                      )}
                    </p>
                  )}
                  {pay.change.amount_minor !== 0 && (
                    <p>
                      {pay.change.amount_minor > 0
                        ? t("{amount} more this month", {
                            amount: amount(pay.change.amount_minor),
                          })
                        : t("{amount} less this month", {
                            amount: amount(-pay.change.amount_minor),
                          })}
                      {pay.change.note && `: ${pay.change.note}`}
                    </p>
                  )}
                </Panel>
              </Section>
              <Days id={id} pay={pay} writes={writes} />
              <Section
                title={t("What you paid for this month")}
                action={
                  writes && (
                    <Button variant="primary" onClick={() => show({ name: "paid" })}>
                      {t("Note a payment")}
                    </Button>
                  )
                }
              >
                <Panel>
                  {pay.payments.length === 0 && <Empty>{t("Nothing is noted yet.")}</Empty>}
                  <ul className="divide-y divide-border">
                    {pay.payments.map((payment) => (
                      <li
                        key={payment.id}
                        className="flex flex-wrap items-center justify-between gap-x-6 gap-y-1 px-4 py-3 sm:px-6"
                      >
                        <span>
                          <span className="font-semibold">{amount(payment.amount_minor)}</span>{" "}
                          {t("on {day}", { day: formatDay(payment.paid_on) })}
                          <span className="block text-sm break-words text-muted-foreground">
                            {[payment.note, payment.entered_by].filter(Boolean).join(", ")}
                          </span>
                        </span>
                        {writes && (
                          <Button variant="quiet" onClick={() => show({ name: "remove", payment })}>
                            {t("Remove")}
                            <span className="sr-only"> {amount(payment.amount_minor)}</span>
                          </Button>
                        )}
                      </li>
                    ))}
                  </ul>
                </Panel>
              </Section>
            </div>
            {open?.name === "wage" && (
              <Wage
                id={id}
                pay={pay}
                onClose={close}
                onDone={() => finish(t("The wage was saved."))}
              />
            )}
            {open?.name === "no wage" && pay.wage && (
              <ActionDialog
                title={t("Remove this wage?")}
                confirm={t("Remove")}
                onClose={close}
                onSave={async () => {
                  await call(
                    api.PUT("/helper-engagements/{engagementId}/wage", {
                      params: { path: { engagementId: id } },
                      body: { ...pay.wage!, amount_minor: 0 },
                    }),
                  );
                  setShown(undefined);
                  await finish(t("The wage was removed."));
                }}
              >
                <p>
                  {t(
                    "{amount} since {since}. Do this if you entered it by mistake. What counted before then goes on.",
                    {
                      amount: amount(pay.wage.amount_minor),
                      since: formatMonth(pay.wage.first_month),
                    },
                  )}
                </p>
              </ActionDialog>
            )}
            {open?.name === "change" && (
              <Change
                id={id}
                pay={pay}
                onClose={close}
                onDone={() => finish(t("Changes saved."))}
              />
            )}
            {open?.name === "paid" && (
              <Paid
                id={id}
                pay={pay}
                onClose={close}
                onDone={() => finish(t("The payment was noted."))}
              />
            )}
            {open?.name === "remove" && (
              <ActionDialog
                title={t("Remove this payment?")}
                confirm={t("Remove")}
                onClose={close}
                onSave={async () => {
                  await call(
                    api.DELETE("/helper-payments/{helperPaymentId}", {
                      params: { path: { helperPaymentId: open.payment.id } },
                    }),
                  );
                  await finish(t("The payment was removed."));
                }}
              >
                <p>
                  {amount(open.payment.amount_minor)}, {formatDay(open.payment.paid_on)}
                </p>
              </ActionDialog>
            )}
          </>
        );
      }}
    </Loaded>
  );
}

const shortDay = dates({ weekday: "short", timeZone: "UTC" });

/** What the gate saw counts, until the home says otherwise. */
function Days({ id, pay, writes }: { id: string; pay: Pay; writes: boolean }) {
  const client = useQueryClient();
  const mark = useMutation({
    mutationFn: (body: { day: string; worked: boolean | null }) =>
      call(
        api.PUT("/helper-engagements/{engagementId}/pay-day", {
          params: { path: { engagementId: id } },
          body,
        }),
      ),
    onSettled: () => client.invalidateQueries({ queryKey: ["helper-pay", id] }),
  });
  const known = new Map(pay.days.map((one) => [one.day, one]));
  const last = Number(
    new Date(Date.parse(monthAfter(pay.month, 1)) - 86_400_000).toISOString().slice(8, 10),
  );
  return (
    <Section title={t("Days of work")}>
      <Panel className="space-y-4 p-4 sm:p-6">
        <p className="text-sm text-muted-foreground">
          {t(
            "A day counts when the gate let them in. Press a day to correct it, such as for a day at another home or a day that the gate missed.",
          )}
        </p>
        <FormError message={mark.error ? errorMessage(mark.error) : undefined} />
        <ul className="grid grid-cols-[repeat(auto-fill,minmax(3.5rem,1fr))] gap-2">
          {Array.from({ length: last }, (_, i) => {
            const date = `${pay.month.slice(0, 8)}${String(i + 1).padStart(2, "0")}`;
            const { came = false, worked = false } = known.get(date) ?? {};
            return (
              <li key={date}>
                <button
                  type="button"
                  aria-pressed={worked}
                  disabled={!writes || mark.isPending || date > today()}
                  onClick={() =>
                    mark.mutate({ day: date, worked: !worked === came ? null : !worked })
                  }
                  className={cn(
                    "flex min-h-14 w-full flex-col items-center justify-center rounded-md border border-border text-sm enabled:hover:border-foreground disabled:cursor-default",
                    worked && "border-primary bg-primary font-semibold text-white",
                    date > today() && "text-muted-foreground",
                  )}
                >
                  <span>{shortDay.format(new Date(date))}</span>
                  <span className="text-base tabular-nums">{i + 1}</span>
                  {came && <span className="sr-only">, {t("came through the gate")}</span>}
                </button>
              </li>
            );
          })}
        </ul>
        <p>{count(pay.days_worked, t("day of work"), t("days of work"))}</p>
      </Panel>
    </Section>
  );
}

type Dialog = { id: string; pay: Pay; onClose: () => void; onDone: () => Promise<unknown> };

function Wage({ id, pay, onClose, onDone }: Dialog) {
  const form = z.object({
    per: z.enum(["month", "day"]),
    amount_minor: money(pay.currency),
    first_month: month,
  });
  return (
    <FormDialog
      title={pay.wage ? t("Change the wage") : t("Enter the wage")}
      schema={form}
      defaults={{
        per: pay.wage?.per ?? "month",
        amount_minor: pay.wage ? typedMoney(pay.wage.amount_minor, pay.currency) : "",
        first_month: pay.month.slice(0, 7),
      }}
      save={t("Save")}
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.PUT("/helper-engagements/{engagementId}/wage", {
            params: { path: { engagementId: id } },
            body,
          }),
        );
        await onDone();
      }}
    >
      {(fields) => (
        <>
          <Select
            form={fields}
            name="per"
            label={t("You pay")}
            options={[
              ["month", t("for each month")],
              ["day", t("for each day of work")],
            ]}
          />
          <Input
            form={fields}
            name="amount_minor"
            inputMode="decimal"
            label={t("Amount in {currency}", { currency: pay.currency })}
          />
          <Input
            form={fields}
            name="first_month"
            type="month"
            label={t("From this month on")}
            hint={t("Earlier months keep the wage they had. Such as 2026-04.")}
          />
        </>
      )}
    </FormDialog>
  );
}

function Change({ id, pay, onClose, onDone }: Dialog) {
  const was = pay.change;
  const form = z.object({
    what: z.enum(["more", "less", "none"]),
    amount: z.string(),
    note: optionalText(300),
  });
  return (
    <FormDialog
      title={t("Add or take off something in {month}", { month: formatMonth(pay.month) })}
      schema={form.transform((value, ctx) => {
        if (value.what === "none") return { amount_minor: 0, note: null };
        const amount = money(pay.currency).safeParse(value.amount);
        if (!amount.success) {
          ctx.addIssue({
            code: "custom",
            path: ["amount"],
            message: amount.error.issues[0]!.message,
          });
          return z.NEVER;
        }
        return {
          amount_minor: value.what === "more" ? amount.data : -amount.data,
          note: value.note,
        };
      })}
      defaults={{
        what: was.amount_minor > 0 ? "more" : "less",
        amount: was.amount_minor ? typedMoney(Math.abs(was.amount_minor), pay.currency) : "",
        note: was.note ?? "",
      }}
      save={t("Save")}
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.PUT("/helper-engagements/{engagementId}/pay-change", {
            params: { path: { engagementId: id } },
            body: { ...body, month: pay.month },
          }),
        );
        await onDone();
      }}
    >
      {(fields) => (
        <>
          <Select
            form={fields}
            name="what"
            label={t("This month they get")}
            options={[
              ["less", t("less, such as for days off")],
              ["more", t("more, such as a gift or extra work")],
              ["none", t("what the wage comes to")],
            ]}
          />
          {fields.watch("what") !== "none" && (
            <>
              <Input
                form={fields}
                name="amount"
                inputMode="decimal"
                label={t("Amount in {currency}", { currency: pay.currency })}
              />
              <Input form={fields} name="note" label={t("What for (optional)")} />
            </>
          )}
        </>
      )}
    </FormDialog>
  );
}

function Paid({ id, pay, onClose, onDone }: Dialog) {
  const form = z.object({
    amount_minor: money(pay.currency),
    paid_on: day,
    note: optionalText(300),
  });
  return (
    <FormDialog
      title={t("Note a payment for {month}", { month: formatMonth(pay.month) })}
      schema={form}
      defaults={{
        amount_minor: pay.due_minor > 0 ? typedMoney(pay.due_minor, pay.currency) : "",
        paid_on: today(),
        note: "",
      }}
      save={t("Save")}
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/helper-engagements/{engagementId}/payments", {
            params: { path: { engagementId: id } },
            body: { ...body, month: pay.month },
          }),
        );
        await onDone();
      }}
    >
      {(fields) => (
        <>
          <Input
            form={fields}
            name="amount_minor"
            inputMode="decimal"
            label={t("Amount in {currency}", { currency: pay.currency })}
          />
          <Input form={fields} name="paid_on" type="date" max={today()} label={t("Paid on")} />
          <Input
            form={fields}
            name="note"
            label={t("Note (optional)")}
            hint={t("Such as: cash, or an advance.")}
          />
        </>
      )}
    </FormDialog>
  );
}
