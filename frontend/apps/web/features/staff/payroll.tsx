"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { z } from "zod";

import { Big } from "@/components/figures";
import { ActionDialog, Done, FormDialog, Input, ReasonDialog, Select } from "@/components/forms";
import {
  buttonLook,
  Button,
  Empty,
  Loaded,
  Notice,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import { FileLink } from "@/components/file-link";
import { useMoneyAccounts } from "@/features/finance/data";
import { Back, StateBadge } from "@/features/purchasing/frame";
import {
  api,
  call,
  type PayrollRecord,
  type PayrollRun,
  type Payslip,
  type Workplace,
} from "@/lib/api/client";
import { chosen, day, month, optionalMoney, optionalText } from "@/lib/forms";
import { t } from "@/lib/language";
import {
  formatDate,
  formatDateTime,
  formatMoney,
  formatMonth,
  today,
  typedMoney,
} from "@/lib/format";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";

import { useWorkplaces } from "./data";
import { InWorkplace, StaffTabs } from "./frame";
import { payrollStates } from "./words";

const noRules = () =>
  t(
    "Provident fund, insurance and income tax are not worked out here. Give the file to your accountant, and enter what they tell you to add or take off.",
  );

export function Payroll() {
  const { may } = useWorkplaces();
  const openNew = useOpenNew();
  const { open, show, close } = useDialogs<{ name: "add" }>();
  return (
    <InWorkplace title={t("Pay")}>
      {(place) => (
        <>
          <PageHeader
            title={t("Pay")}
            intro={t(
              "What everyone gets for each month. Someone else approves it before it is paid.",
            )}
            action={
              may("payroll.manage") && (
                <Button variant="primary" onClick={() => show({ name: "add" })}>
                  {t("Prepare a month")}
                </Button>
              )
            }
          />
          <Runs place={place} />
          <p className="mt-3 max-w-prose text-sm text-muted-foreground">{noRules()}</p>
          {open && (
            <Prepare
              place={place}
              onClose={close}
              onDone={(id) => openNew(`/staff/payroll/${id}`)}
            />
          )}
        </>
      )}
    </InWorkplace>
  );
}

function Runs({ place }: { place: Workplace }) {
  const { societyId } = useCurrent();
  const runs = useQuery({
    queryKey: ["payroll-runs", societyId, place.club_id],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/payroll-runs", {
            params: { path: { societyId }, query: { club_id: place.club_id ?? undefined } },
          }),
        )
      ).data,
  });
  return (
    <Loaded query={runs}>
      {(rows) => (
        <Panel>
          {rows.length === 0 ? (
            <Empty>{t("No month was prepared yet.")}</Empty>
          ) : (
            <table className="table">
              <thead>
                <tr>
                  <th scope="col">{t("Month")}</th>
                  <th scope="col">{t("People")}</th>
                  <th scope="col" className="amount">
                    {t("In all")}
                  </th>
                </tr>
              </thead>
              <tbody>
                {rows.map((run) => (
                  <tr key={run.id}>
                    <td>
                      <Link href={`/staff/payroll/${run.id}`} className="link">
                        {formatMonth(run.month)}
                      </Link>{" "}
                      <StateBadge state={payrollStates[run.status]} />
                    </td>
                    <td data-label={t("People")}>{run.people}</td>
                    <td data-label={t("In all")} className="amount">
                      {formatMoney(run.total_minor, place.currency)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </Panel>
      )}
    </Loaded>
  );
}

function Prepare({
  place,
  onClose,
  onDone,
}: {
  place: Workplace;
  onClose: () => void;
  onDone: (id: string) => unknown;
}) {
  const { societyId } = useCurrent();
  return (
    <FormDialog
      title={t("Prepare a month")}
      schema={z.object({ month })}
      defaults={{ month: today().slice(0, 7) }}
      save={t("Prepare")}
      onClose={onClose}
      onSave={async (body, key) => {
        const { data } = await call(
          api.POST("/societies/{societyId}/payroll-runs", {
            params: { path: { societyId }, header: { "Idempotency-Key": key } },
            body: { ...body, club_id: place.club_id },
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
            max={today().slice(0, 7)}
            label={t("Month")}
          />
          <p>
            {t(
              "Everyone who worked here in that month gets a line with their monthly pay, their days and their leave. Nothing is taken off by itself.",
            )}
          </p>
        </>
      )}
    </FormDialog>
  );
}

type Open =
  | { name: "submit" | "withdraw" | "discard" | "approve" | "decline" | "enter" }
  | { name: "pay-out"; bookId: string }
  | { name: "edit"; record: PayrollRecord };

export function PayrollDetails({ id }: { id: string }) {
  const { open, done, show, close, finish } = useDialogs<Open>();
  const openNew = useOpenNew();
  const params = { path: { payrollRunId: id } };
  const query = useQuery({
    queryKey: ["payroll-run", id],
    queryFn: async () => (await call(api.GET("/payroll-runs/{payrollRunId}", { params }))).data,
  });
  const { may, can } = useWorkplaces(query.data ? query.data.club_id : undefined);
  const manages = may("payroll.manage");
  return (
    <>
      <StaffTabs clubId={query.data ? query.data.club_id : undefined} />
      <Loaded query={query}>
        {(run) => {
          const money = (minor: number) => formatMoney(minor, run.currency);
          return (
            <>
              {(can("payroll.view") || can("payroll.approve")) && (
                <Back href="/staff/payroll">{t("All months")}</Back>
              )}
              <PageHeader
                title={t("Pay for {month}", { month: formatMonth(run.month) })}
                intro={t("{value}Prepared by {created_by}.", {
                  value: run.club_name ? `${run.club_name}. ` : "",
                  created_by: run.created_by ?? t("someone"),
                })}
                action={
                  <div className="flex flex-wrap gap-3">
                    {manages && run.status === "draft" && (
                      <>
                        <Button onClick={() => show({ name: "discard" })}>{t("Discard")}</Button>
                        <Button variant="primary" onClick={() => show({ name: "submit" })}>
                          {t("Send for approval")}
                        </Button>
                      </>
                    )}
                    {manages && run.status === "waiting" && (
                      <Button onClick={() => show({ name: "withdraw" })}>{t("Take back")}</Button>
                    )}
                    {run.can_decide && (
                      <>
                        <Button onClick={() => show({ name: "decline" })}>{t("Send back")}</Button>
                        <Button variant="primary" onClick={() => show({ name: "approve" })}>
                          {t("Approve")}
                        </Button>
                      </>
                    )}
                    {can("payroll.view") && run.status === "approved" && (
                      <FileLink
                        href={`/api/v1/payroll-runs/${run.id}/export`}
                        className={buttonLook("secondary")}
                      >
                        {t("File for the accountant")}
                      </FileLink>
                    )}
                  </div>
                }
              />
              <Done message={done} />
              <div className="space-y-8">
                <Decided run={run} />
                <Panel className="p-6">
                  <p className="flex flex-wrap items-center gap-x-4">
                    <Big className="text-4xl">{money(run.pay_minor)}</Big>
                    <StateBadge state={payrollStates[run.status]} />
                  </p>
                  <p className="mt-2 text-muted-foreground">
                    {t(
                      "For {value}: {monthly_minor} monthly pay, {added_minor} added, {deducted_minor} taken off.",
                      {
                        value:
                          run.people === 1
                            ? t("1 person")
                            : t("{people} people", { people: run.people }),
                        monthly_minor: money(run.monthly_minor),
                        added_minor: money(run.added_minor),
                        deducted_minor: money(run.deducted_minor),
                      },
                    )}
                  </p>
                </Panel>
                {run.status === "approved" && (
                  <InBooks
                    run={run}
                    onEnter={() => show({ name: "enter" })}
                    onPayOut={(bookId) => show({ name: "pay-out", bookId })}
                  />
                )}
                {run.records ? (
                  <Records
                    run={run}
                    onEdit={
                      manages && run.status === "draft"
                        ? (record) => show({ name: "edit", record })
                        : undefined
                    }
                  />
                ) : (
                  <Notice>
                    {t(
                      "You see only the sums. What each person gets is known to the office for staff.",
                    )}
                  </Notice>
                )}
                <p className="max-w-prose text-sm text-muted-foreground">{noRules()}</p>
              </div>
              {open?.name === "edit" && (
                <EditPay run={run} record={open.record} onClose={close} onDone={finish} />
              )}
              {open?.name === "submit" && (
                <ActionDialog
                  title={t("Send this month for approval?")}
                  confirm={t("Send")}
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/payroll-runs/{payrollRunId}/submit", { params }));
                    await finish(t("The month waits for approval."));
                  }}
                >
                  <p>
                    {t(
                      "{pay_minor} for {value}. Until it is approved or sent back, nobody can change it.",
                      {
                        pay_minor: money(run.pay_minor),
                        value:
                          run.people === 1
                            ? t("1 person")
                            : t("{people} people", { people: run.people }),
                      },
                    )}
                  </p>
                </ActionDialog>
              )}
              {open?.name === "withdraw" && (
                <ActionDialog
                  title={t("Take back this month?")}
                  confirm={t("Take back")}
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/payroll-runs/{payrollRunId}/withdraw", { params }));
                    await finish(t("You can change the month again."));
                  }}
                >
                  <p>{t("Then you can change it and send it again.")}</p>
                </ActionDialog>
              )}
              {open?.name === "discard" && (
                <ActionDialog
                  title={t("Discard this month?")}
                  confirm={t("Discard")}
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/payroll-runs/{payrollRunId}/discard", { params }));
                    openNew("/staff/payroll");
                  }}
                >
                  <p>
                    {t(
                      "What was added or taken off is lost. Prepare the month again after a change of leave, attendance or pay.",
                    )}
                  </p>
                </ActionDialog>
              )}
              {open?.name === "approve" && (
                <ActionDialog
                  title={t("Approve the pay for this month?")}
                  confirm={t("Approve")}
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/payroll-runs/{payrollRunId}/approve", { params }));
                    await finish(t("The month is approved. Everyone with a login sees their pay."));
                  }}
                >
                  <p>
                    {t(
                      "{pay_minor} in all. After this, nobody can change it. It pays nobody: do that at your bank. Where books are kept, an entry for the total then waits there until somebody else posts it.",
                      { pay_minor: money(run.pay_minor) },
                    )}
                  </p>
                </ActionDialog>
              )}
              {open?.name === "enter" && (
                <ActionDialog
                  title={t("Put this pay into the books?")}
                  confirm={t("Make the entry")}
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/payroll-runs/{payrollRunId}/entry", { params }));
                    await finish(t("The entry waits until somebody else posts it."));
                  }}
                >
                  <p>
                    {t(
                      "{pay_minor} as pay of staff that is owed. It counts once somebody else has posted it. Do not do this if somebody entered this pay by hand already: it would count twice.",
                      { pay_minor: money(run.pay_minor) },
                    )}
                  </p>
                </ActionDialog>
              )}
              {open?.name === "pay-out" && (
                <PaidOut run={run} bookId={open.bookId} onClose={close} onDone={finish} />
              )}
              {open?.name === "decline" && (
                <ReasonDialog
                  title={t("Send this month back?")}
                  confirm={t("Send back")}
                  onClose={close}
                  onSave={async (reason) => {
                    await call(
                      api.POST("/payroll-runs/{payrollRunId}/decline", {
                        params,
                        body: { reason },
                      }),
                    );
                    await finish(t("The office can now change it and send it again."));
                  }}
                />
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}

/** What the accounts know about it: first it is owed, then it was paid out. */
function InBooks({
  run,
  onEnter,
  onPayOut,
}: {
  run: PayrollRun;
  onEnter: () => void;
  onPayOut: (bookId: string) => void;
}) {
  const { book_id, owed, paid, can_enter, can_pay_out, can_view } = run.in_books;
  const state = (entry: typeof owed, waits: string, done: (day: string) => string) => {
    if (!entry) return null;
    const words = entry.status === "draft" ? waits : done(formatDate(entry.posted_on));
    return (
      <li>
        {words}{" "}
        {can_view && (
          <Link href={`/entries/${entry.id}`} className="link">
            {entry.number === null
              ? t("Open the waiting entry")
              : t("Open entry {number}", { number: entry.number })}
          </Link>
        )}
      </li>
    );
  };
  return (
    <Section title={t("In the accounts")}>
      {!book_id ? (
        <p>{t("No books are kept here yet, so this pay is in no accounts.")}</p>
      ) : (
        <>
          <ul className="list-disc space-y-1 pl-5">
            {owed
              ? state(
                  owed,
                  t("An entry for the total waits until somebody else posts it."),
                  (day) => t("Counted as owed to the staff on {day}.", { day }),
                )
              : run.pay_minor > 0 && <li>{t("No entry was made from here.")}</li>}
            {state(
              paid,
              t("The entry that it was paid out waits until somebody else posts it."),
              (day) => t("Paid out on {day}.", { day }),
            )}
          </ul>
          {(can_enter || can_pay_out) && (
            <p className="mt-4">
              {can_enter ? (
                <Button onClick={onEnter}>{t("Put it into the books")}</Button>
              ) : (
                <Button onClick={() => onPayOut(book_id)}>{t("Enter that it was paid out")}</Button>
              )}
            </p>
          )}
        </>
      )}
    </Section>
  );
}

function PaidOut({
  run,
  bookId,
  onClose,
  onDone,
}: {
  run: PayrollRun;
  bookId: string;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const accounts = useMoneyAccounts(bookId);
  if (!accounts.data) return null;
  return (
    <FormDialog
      title={t("Enter that it was paid out")}
      schema={z.object({
        paid_on: day,
        money_account_id: chosen(t("Choose where it was paid from.")),
      })}
      defaults={{ paid_on: today(), money_account_id: "" }}
      save={t("Make the entry")}
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/payroll-runs/{payrollRunId}/pay-out", {
            params: { path: { payrollRunId: run.id } },
            body,
          }),
        );
        await onDone(t("The entry waits until somebody else posts it."));
      }}
    >
      {(form) => (
        <>
          <p>
            {t(
              "{pay_minor}, the whole pay of the month. This moves no money: pay at your bank first.",
              { pay_minor: formatMoney(run.pay_minor, run.currency) },
            )}
          </p>
          <Input form={form} name="paid_on" type="date" max={today()} label={t("Paid on")} />
          <Select
            form={form}
            name="money_account_id"
            label={t("Paid from")}
            empty={t("Choose one")}
            options={accounts.data
              .filter((account) => account.status === "active")
              .map((account): [string, string] => [account.id, account.name])}
          />
        </>
      )}
    </FormDialog>
  );
}

function Decided({ run }: { run: PayrollRun }) {
  if (run.status === "approved") {
    return (
      <p>
        {t("Approved by {approved_by}{approved_at}.", {
          approved_by: run.approved_by ?? t("someone"),
          approved_at:
            run.approved_at &&
            t(" on {approved_at}", { approved_at: formatDateTime(run.approved_at) }),
        })}
      </p>
    );
  }
  const last = run.decisions[0];
  if (run.status !== "draft" || last?.status !== "rejected") return null;
  return (
    <Notice tone="warning">
      <p>{t("Sent back by {decided_by}:", { decided_by: last.decided_by })}</p>
      {last.reason && <Prose>{last.reason}</Prose>}
    </Notice>
  );
}

function Records({ run, onEdit }: { run: PayrollRun; onEdit?: (record: PayrollRecord) => void }) {
  const money = (minor: number) => formatMoney(minor, run.currency);
  return (
    <Section title={t("People")}>
      <Panel>
        <table className="table">
          <thead>
            <tr>
              <th scope="col">{t("Name")}</th>
              <th scope="col">{t("Days")}</th>
              <th scope="col" className="amount">
                {t("Monthly pay")}
              </th>
              <th scope="col" className="amount">
                {t("Added")}
              </th>
              <th scope="col" className="amount">
                {t("Taken off")}
              </th>
              <th scope="col" className="amount">
                {t("Gets")}
              </th>
              {onEdit && (
                <th scope="col">
                  <span className="sr-only">{t("Actions")}</span>
                </th>
              )}
            </tr>
          </thead>
          <tbody>
            {run.records!.map((record) => (
              <tr key={record.id}>
                <td>
                  <Link href={`/staff/people/${record.employee_id}`} className="link">
                    {record.name}
                  </Link>
                  <p className="text-sm text-muted-foreground">{record.job_title}</p>
                </td>
                <td data-label={t("Days")}>
                  {t("Here {days_present} of {days_expected}", {
                    days_present: record.days_present,
                    days_expected: record.days_expected,
                  })}
                  <LeaveTaken slip={record} />
                </td>
                <td data-label={t("Monthly pay")} className="amount">
                  {record.monthly_minor === 0 ? t("Not entered") : money(record.monthly_minor)}
                </td>
                <td data-label={t("Added")} className="amount">
                  <WithNote minor={money(record.added_minor)} note={record.added_note} />
                </td>
                <td data-label={t("Taken off")} className="amount">
                  <WithNote minor={money(record.deducted_minor)} note={record.deducted_note} />
                </td>
                <td data-label={t("Gets")} className="amount font-semibold">
                  {money(record.pay_minor)}
                </td>
                {onEdit && (
                  <td>
                    <Button variant="quiet" onClick={() => onEdit(record)}>
                      {t("Change")}
                      <span className="sr-only">
                        {" "}
                        {t("the pay of {name}", { name: record.name })}
                      </span>
                    </Button>
                  </td>
                )}
              </tr>
            ))}
          </tbody>
        </table>
      </Panel>
    </Section>
  );
}

function WithNote({ minor, note }: { minor: string; note: string | null }) {
  return (
    <>
      {minor}
      {note && (
        <span className="block text-sm whitespace-normal text-muted-foreground sm:ml-auto sm:max-w-40">
          {note}
        </span>
      )}
    </>
  );
}

export function LeaveTaken({ slip }: { slip: Pick<Payslip, "paid_leave" | "unpaid_leave"> }) {
  const words = [
    slip.paid_leave > 0 && t("{days} on paid leave", { days: slip.paid_leave }),
    slip.unpaid_leave > 0 && t("{days} on unpaid leave", { days: slip.unpaid_leave }),
  ].filter(Boolean);
  return words.length > 0 ? (
    <span className="block text-sm text-muted-foreground">{words.join(", ")}</span>
  ) : null;
}

function EditPay({
  run,
  record,
  onClose,
  onDone,
}: {
  run: PayrollRun;
  record: PayrollRecord;
  onClose: () => void;
  onDone: (message: string) => unknown;
}) {
  const amount = optionalMoney(run.currency).transform((minor) => minor ?? 0);
  const typed = (minor: number) => (minor === 0 ? "" : typedMoney(minor, run.currency));
  return (
    <FormDialog
      title={t("Pay of {name}", { name: record.name })}
      schema={z
        .object({
          added_minor: amount,
          added_note: optionalText(300),
          deducted_minor: amount,
          deducted_note: optionalText(300),
        })
        .refine((v) => v.added_minor === 0 || v.added_note, {
          path: ["added_note"],
          message: t("Write down what this is for."),
        })
        .refine((v) => v.deducted_minor === 0 || v.deducted_note, {
          path: ["deducted_note"],
          message: t("Write down what this is for."),
        })}
      defaults={{
        added_minor: typed(record.added_minor),
        added_note: record.added_note ?? "",
        deducted_minor: typed(record.deducted_minor),
        deducted_note: record.deducted_note ?? "",
      }}
      save={t("Save")}
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.PUT("/payroll-records/{payrollRecordId}", {
            params: { path: { payrollRecordId: record.id } },
            body,
          }),
        );
        await onDone(t("The pay of {name} was saved.", { name: record.name }));
      }}
    >
      {(form) => (
        <>
          <p>
            {t(
              "Monthly pay {monthly_minor}. Here {days_present} of {days_expected} days{unpaid_leave}. {name} can read both explanations.",
              {
                monthly_minor: formatMoney(record.monthly_minor, run.currency),
                days_present: record.days_present,
                days_expected: record.days_expected,
                unpaid_leave:
                  record.unpaid_leave > 0 &&
                  t(", {unpaid_leave} on unpaid leave", { unpaid_leave: record.unpaid_leave }),
                name: record.name,
              },
            )}
          </p>
          <div className="grid items-start gap-4 sm:grid-cols-[10rem_1fr]">
            <Input form={form} name="added_minor" inputMode="decimal" label={t("Add")} />
            <Input form={form} name="added_note" label={t("What for")} />
            <Input form={form} name="deducted_minor" inputMode="decimal" label={t("Take off")} />
            <Input form={form} name="deducted_note" label={t("What for")} />
          </div>
        </>
      )}
    </FormDialog>
  );
}
