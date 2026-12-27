"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { z } from "zod";

import { Big } from "@/components/figures";
import { ActionDialog, Done, FormDialog, Input, ReasonDialog } from "@/components/forms";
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
import { Back, StateBadge } from "@/features/purchasing/frame";
import {
  api,
  call,
  type PayrollRecord,
  type PayrollRun,
  type Payslip,
  type Workplace,
} from "@/lib/api/client";
import { month, optionalMoney, optionalText } from "@/lib/forms";
import { t } from "@/lib/language";
import { formatDateTime, formatMoney, formatMonth, today, typedMoney } from "@/lib/format";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";

import { useWorkplaces } from "./data";
import { InWorkplace, StaffTabs } from "./frame";
import { payrollStates } from "./words";

const noRules =
  "Provident fund, insurance and income tax are not worked out here. Give the file to your accountant, and enter what they tell you to add or take off.";

export function Payroll() {
  const { may } = useWorkplaces();
  const openNew = useOpenNew();
  const { open, show, close } = useDialogs<{ name: "add" }>();
  return (
    <InWorkplace title="Pay">
      {(place) => (
        <>
          <PageHeader
            title="Pay"
            intro="What everyone gets for each month. Someone else approves it before it is paid."
            action={
              may("payroll.manage") && (
                <Button variant="primary" onClick={() => show({ name: "add" })}>
                  Prepare a month
                </Button>
              )
            }
          />
          <Runs place={place} />
          <p className="mt-3 max-w-prose text-sm text-muted-foreground">{noRules}</p>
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
            <Empty>No month was prepared yet.</Empty>
          ) : (
            <table className="table">
              <thead>
                <tr>
                  <th scope="col">Month</th>
                  <th scope="col">People</th>
                  <th scope="col" className="amount">
                    In all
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
                    <td data-label="People">{run.people}</td>
                    <td data-label="In all" className="amount">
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
      title="Prepare a month"
      schema={z.object({ month })}
      defaults={{ month: today().slice(0, 7) }}
      save="Prepare"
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
          <Input form={form} name="month" type="month" max={today().slice(0, 7)} label="Month" />
          <p>
            Everyone who worked here in that month gets a line with their monthly pay, their days
            and their leave. Nothing is taken off by itself.
          </p>
        </>
      )}
    </FormDialog>
  );
}

type Open =
  | { name: "submit" | "withdraw" | "discard" | "approve" | "decline" }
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
                <Back href="/staff/payroll">All months</Back>
              )}
              <PageHeader
                title={`Pay for ${formatMonth(run.month)}`}
                intro={`${run.club_name ? `${run.club_name}. ` : ""}Prepared by ${run.created_by ?? "someone"}.`}
                action={
                  <div className="flex flex-wrap gap-3">
                    {manages && run.status === "draft" && (
                      <>
                        <Button onClick={() => show({ name: "discard" })}>Discard</Button>
                        <Button variant="primary" onClick={() => show({ name: "submit" })}>
                          Send for approval
                        </Button>
                      </>
                    )}
                    {manages && run.status === "waiting" && (
                      <Button onClick={() => show({ name: "withdraw" })}>Take back</Button>
                    )}
                    {run.can_decide && (
                      <>
                        <Button onClick={() => show({ name: "decline" })}>Send back</Button>
                        <Button variant="primary" onClick={() => show({ name: "approve" })}>
                          Approve
                        </Button>
                      </>
                    )}
                    {can("payroll.view") && run.status === "approved" && (
                      <FileLink
                        href={`/api/v1/payroll-runs/${run.id}/export`}
                        className={buttonLook("secondary")}
                      >
                        File for the accountant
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
                    For {run.people === 1 ? "1 person" : `${run.people} people`}:{" "}
                    {money(run.monthly_minor)} monthly pay, {money(run.added_minor)} added,{" "}
                    {money(run.deducted_minor)} taken off.
                  </p>
                </Panel>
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
                    You see only the sums. What each person gets is known to the office for staff.
                  </Notice>
                )}
                <p className="max-w-prose text-sm text-muted-foreground">{noRules}</p>
              </div>
              {open?.name === "edit" && (
                <EditPay run={run} record={open.record} onClose={close} onDone={finish} />
              )}
              {open?.name === "submit" && (
                <ActionDialog
                  title="Send this month for approval?"
                  confirm="Send"
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/payroll-runs/{payrollRunId}/submit", { params }));
                    await finish("The month waits for approval.");
                  }}
                >
                  <p>
                    {money(run.pay_minor)} for{" "}
                    {run.people === 1 ? "1 person" : `${run.people} people`}. Until it is approved
                    or sent back, nobody can change it.
                  </p>
                </ActionDialog>
              )}
              {open?.name === "withdraw" && (
                <ActionDialog
                  title="Take back this month?"
                  confirm="Take back"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/payroll-runs/{payrollRunId}/withdraw", { params }));
                    await finish("You can change the month again.");
                  }}
                >
                  <p>Then you can change it and send it again.</p>
                </ActionDialog>
              )}
              {open?.name === "discard" && (
                <ActionDialog
                  title="Discard this month?"
                  confirm="Discard"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/payroll-runs/{payrollRunId}/discard", { params }));
                    openNew("/staff/payroll");
                  }}
                >
                  <p>
                    What was added or taken off is lost. Prepare the month again after a change of
                    leave, attendance or pay.
                  </p>
                </ActionDialog>
              )}
              {open?.name === "approve" && (
                <ActionDialog
                  title="Approve the pay for this month?"
                  confirm="Approve"
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/payroll-runs/{payrollRunId}/approve", { params }));
                    await finish("The month is approved. Everyone with a login sees their pay.");
                  }}
                >
                  <p>
                    {money(run.pay_minor)} in all. After this, nobody can change it. It pays nobody:
                    do that at your bank, and enter it in the accounts.
                  </p>
                </ActionDialog>
              )}
              {open?.name === "decline" && (
                <ReasonDialog
                  title="Send this month back?"
                  confirm="Send back"
                  onClose={close}
                  onSave={async (reason) => {
                    await call(
                      api.POST("/payroll-runs/{payrollRunId}/decline", {
                        params,
                        body: { reason },
                      }),
                    );
                    await finish("The office can now change it and send it again.");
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

function Decided({ run }: { run: PayrollRun }) {
  if (run.status === "approved") {
    return (
      <p>
        Approved by {run.approved_by ?? "someone"}
        {run.approved_at && ` on ${formatDateTime(run.approved_at)}`}.
      </p>
    );
  }
  const last = run.decisions[0];
  if (run.status !== "draft" || last?.status !== "rejected") return null;
  return (
    <Notice tone="warning">
      <p>Sent back by {last.decided_by}:</p>
      {last.reason && <Prose>{last.reason}</Prose>}
    </Notice>
  );
}

function Records({ run, onEdit }: { run: PayrollRun; onEdit?: (record: PayrollRecord) => void }) {
  const money = (minor: number) => formatMoney(minor, run.currency);
  return (
    <Section title="People">
      <Panel>
        <table className="table">
          <thead>
            <tr>
              <th scope="col">Name</th>
              <th scope="col">Days</th>
              <th scope="col" className="amount">
                Monthly pay
              </th>
              <th scope="col" className="amount">
                Added
              </th>
              <th scope="col" className="amount">
                Taken off
              </th>
              <th scope="col" className="amount">
                Gets
              </th>
              {onEdit && (
                <th scope="col">
                  <span className="sr-only">Actions</span>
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
                <td data-label="Days">
                  Here {record.days_present} of {record.days_expected}
                  <LeaveTaken slip={record} />
                </td>
                <td data-label="Monthly pay" className="amount">
                  {record.monthly_minor === 0 ? "Not entered" : money(record.monthly_minor)}
                </td>
                <td data-label="Added" className="amount">
                  <WithNote minor={money(record.added_minor)} note={record.added_note} />
                </td>
                <td data-label="Taken off" className="amount">
                  <WithNote minor={money(record.deducted_minor)} note={record.deducted_note} />
                </td>
                <td data-label="Gets" className="amount font-semibold">
                  {money(record.pay_minor)}
                </td>
                {onEdit && (
                  <td>
                    <Button variant="quiet" onClick={() => onEdit(record)}>
                      Change<span className="sr-only"> the pay of {record.name}</span>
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
      title={`Pay of ${record.name}`}
      schema={z
        .object({
          added_minor: amount,
          added_note: optionalText(300),
          deducted_minor: amount,
          deducted_note: optionalText(300),
        })
        .refine((v) => v.added_minor === 0 || v.added_note, {
          path: ["added_note"],
          message: "Write down what this is for.",
        })
        .refine((v) => v.deducted_minor === 0 || v.deducted_note, {
          path: ["deducted_note"],
          message: "Write down what this is for.",
        })}
      defaults={{
        added_minor: typed(record.added_minor),
        added_note: record.added_note ?? "",
        deducted_minor: typed(record.deducted_minor),
        deducted_note: record.deducted_note ?? "",
      }}
      save="Save"
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.PUT("/payroll-records/{payrollRecordId}", {
            params: { path: { payrollRecordId: record.id } },
            body,
          }),
        );
        await onDone(`The pay of ${record.name} was saved.`);
      }}
    >
      {(form) => (
        <>
          <p>
            Monthly pay {formatMoney(record.monthly_minor, run.currency)}. Here{" "}
            {record.days_present} of {record.days_expected} days
            {record.unpaid_leave > 0 && `, ${record.unpaid_leave} on unpaid leave`}. {record.name}{" "}
            can read both explanations.
          </p>
          <div className="grid items-start gap-4 sm:grid-cols-[10rem_1fr]">
            <Input form={form} name="added_minor" inputMode="decimal" label="Add" />
            <Input form={form} name="added_note" label="What for" />
            <Input form={form} name="deducted_minor" inputMode="decimal" label="Take off" />
            <Input form={form} name="deducted_note" label="What for" />
          </div>
        </>
      )}
    </FormDialog>
  );
}
