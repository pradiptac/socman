"use client";

import Link from "next/link";
import { useState, type ReactNode } from "react";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, ReasonDialog, Select } from "@/components/forms";
import { Button, Empty, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { OpenOnly, StateBadge } from "@/features/purchasing/frame";
import { api, call, type Leave, type LeaveRequest, type Workplace } from "@/lib/api/client";
import { chosen, day, optionalText } from "@/lib/forms";
import { formatDate } from "@/lib/format";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { useWorkplaces } from "./data";
import { InWorkplace } from "./frame";
import { dayCount, leavePeriod, leaveStates } from "./words";

export function StaffLeave() {
  return (
    <InWorkplace title={t("Leave")}>
      {(place) => (
        <>
          <PageHeader
            title={t("Leave")}
            intro={t(
              "Who asks for free days. The supervisor answers, or the office when there is none.",
            )}
          />
          <Requests place={place} />
        </>
      )}
    </InWorkplace>
  );
}

function Requests({ place }: { place: Workplace }) {
  const { societyId } = useCurrent();
  const { mayForTeam } = useWorkplaces();
  const [all, setAll] = useState(false);
  const { open, done, show, close, finish } = useDialogs<{
    name: "approve" | "decline" | "cancel";
    request: LeaveRequest;
  }>();
  const requests = usePages(["leave-requests", societyId, place.club_id, all], (cursor) =>
    call(
      api.GET("/societies/{societyId}/leave-requests", {
        params: {
          path: { societyId },
          query: { club_id: place.club_id ?? undefined, waiting: !all || undefined, cursor },
        },
      }),
    ),
  );
  const decides = mayForTeam("leave.approve");
  return (
    <>
      <Done message={done} />
      <OpenOnly all={all} onChange={setAll} words={t("Show answered requests as well")} />
      <Loaded query={requests}>
        {(rows) => (
          <Panel>
            <LeaveTable
              rows={rows}
              showPerson
              empty={
                all ? t("Nobody has asked for leave yet.") : t("No request waits for an answer.")
              }
              action={
                decides
                  ? (request) =>
                      !request.is_you && (
                        <div className="flex flex-wrap gap-x-4">
                          {request.status === "waiting" && (
                            <>
                              <Button
                                variant="quiet"
                                onClick={() => show({ name: "approve", request })}
                              >
                                {t("Approve")}
                                <span className="sr-only">
                                  {" "}
                                  {t("for {employee_name}", {
                                    employee_name: request.employee_name,
                                  })}
                                </span>
                              </Button>
                              <Button
                                variant="quiet"
                                onClick={() => show({ name: "decline", request })}
                              >
                                {t("Turn down")}
                                <span className="sr-only">
                                  {" "}
                                  {t("for {employee_name}", {
                                    employee_name: request.employee_name,
                                  })}
                                </span>
                              </Button>
                            </>
                          )}
                          {request.status === "approved" && (
                            <Button
                              variant="quiet"
                              onClick={() => show({ name: "cancel", request })}
                            >
                              {t("Cancel this leave")}
                              <span className="sr-only">
                                {" "}
                                {t("of {employee_name}", { employee_name: request.employee_name })}
                              </span>
                            </Button>
                          )}
                        </div>
                      )
                  : undefined
              }
            />
            <LoadMore query={requests} words={t("Show earlier requests")} />
          </Panel>
        )}
      </Loaded>
      {open?.name === "approve" && (
        <ActionDialog
          title={t("Approve leave for {employee_name}?", {
            employee_name: open.request.employee_name,
          })}
          confirm={t("Approve")}
          tone="primary"
          onClose={close}
          onSave={async () => {
            await call(
              api.POST("/leave-requests/{leaveRequestId}/approve", {
                params: { path: { leaveRequestId: open.request.id } },
              }),
            );
            await finish(
              t("{employee_name} was told that it is approved.", {
                employee_name: open.request.employee_name,
              }),
            );
          }}
        >
          <p>
            {t(
              "{type_name}, {value}, {value2}. Their shifts on these days are taken out of the roster.",
              {
                type_name: open.request.type_name,
                value: leavePeriod(open.request),
                value2: dayCount(open.request.days),
              },
            )}
          </p>
        </ActionDialog>
      )}
      {open?.name === "decline" && (
        <ReasonDialog
          title={t("Turn down leave for {employee_name}?", {
            employee_name: open.request.employee_name,
          })}
          confirm={t("Turn down")}
          onClose={close}
          onSave={async (reason) => {
            await call(
              api.POST("/leave-requests/{leaveRequestId}/decline", {
                params: { path: { leaveRequestId: open.request.id } },
                body: { reason },
              }),
            );
            await finish(
              t("{employee_name} was told why.", { employee_name: open.request.employee_name }),
            );
          }}
        />
      )}
      {open?.name === "cancel" && (
        <CancelLeave id={open.request.id} onClose={close} onDone={finish} />
      )}
    </>
  );
}

export function CancelLeave({
  id,
  onClose,
  onDone,
}: {
  id: string;
  onClose: () => void;
  onDone: (message: string) => unknown;
}) {
  return (
    <ReasonDialog
      title={t("Cancel this leave?")}
      confirm={t("Cancel the leave")}
      onClose={onClose}
      onSave={async (reason) => {
        await call(
          api.POST("/leave-requests/{leaveRequestId}/cancel", {
            params: { path: { leaveRequestId: id } },
            body: { reason },
          }),
        );
        await onDone(t("The leave was cancelled. The days count as working days again."));
      }}
    >
      <p>{t("The person gets a message with your reason.")}</p>
    </ReasonDialog>
  );
}

export function LeaveTable({
  rows,
  showPerson = false,
  empty = t("No leave yet."),
  action,
}: {
  rows: LeaveRequest[];
  showPerson?: boolean;
  empty?: string;
  action?: (request: LeaveRequest) => ReactNode;
}) {
  if (rows.length === 0) return <Empty>{empty}</Empty>;
  return (
    <table className="table">
      <thead>
        <tr>
          <th scope="col">{showPerson ? t("Who") : t("When")}</th>
          {showPerson && <th scope="col">{t("When")}</th>}
          <th scope="col">{t("Kind")}</th>
          <th scope="col">{t("Days")}</th>
          {action && (
            <th scope="col">
              <span className="sr-only">{t("Actions")}</span>
            </th>
          )}
        </tr>
      </thead>
      <tbody>
        {rows.map((request) => (
          <tr key={request.id}>
            {showPerson && (
              <td>
                <Link href={`/staff/people/${request.employee_id}`} className="link">
                  {request.employee_name}
                </Link>{" "}
                <StateBadge state={leaveStates[request.status]} />
                <p className="text-sm text-muted-foreground">
                  {t("Asked on {created_at}", { created_at: formatDate(request.created_at) })}
                </p>
              </td>
            )}
            <td data-label={showPerson ? t("When") : undefined}>
              {leavePeriod(request)}{" "}
              {!showPerson && <StateBadge state={leaveStates[request.status]} />}
              {request.note && <p className="text-sm">{request.note}</p>}
              {request.decision_note && (
                <p className="text-sm text-muted-foreground">
                  {request.decided_by ?? t("Someone")}: {request.decision_note}
                </p>
              )}
            </td>
            <td data-label={t("Kind")}>
              {request.type_name}
              {!request.paid && " (not paid)"}
            </td>
            <td data-label={t("Days")}>{dayCount(request.days)}</td>
            {action && <td>{action(request)}</td>}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

/** What is left of each kind this year. */
export function Balances({ leave }: { leave: Leave }) {
  if (leave.balances.length === 0) return null;
  return (
    <dl className="flex flex-wrap gap-x-10 gap-y-3 border-b border-border px-4 py-4">
      {leave.balances.map((balance) => (
        <div key={balance.id}>
          <dt className="text-sm text-muted-foreground">
            {t("{name} in {year}", { name: balance.name, year: leave.year })}
          </dt>
          <dd>
            <strong className="text-lg">
              {balance.days_per_year === null
                ? t("{value} taken", { value: dayCount(balance.taken) })
                : t("{days_per_year} of {value} left", {
                    days_per_year: balance.days_per_year - balance.taken,
                    value: dayCount(balance.days_per_year),
                  })}
            </strong>
            {balance.waiting > 0 && (
              <span className="block text-sm text-muted-foreground">
                {t("{value} waiting for an answer", { value: dayCount(balance.waiting) })}
              </span>
            )}
          </dd>
        </div>
      ))}
    </dl>
  );
}

const leaveForm = z
  .object({
    leave_type_id: chosen(say("Choose a kind.")),
    first_day: day,
    last_day: day,
    half_day: z.boolean(),
    note: optionalText(500),
  })
  .refine((v) => v.last_day >= v.first_day, {
    path: ["last_day"],
    error: () => t("Choose a day that is not before the first one."),
  });

export function AskForLeave({
  title,
  save,
  balances,
  onSave,
  onClose,
}: {
  title: string;
  save: string;
  balances: Leave["balances"];
  onSave: (body: z.output<typeof leaveForm>, key: string) => Promise<unknown>;
  onClose: () => void;
}) {
  return (
    <FormDialog
      title={title}
      schema={leaveForm}
      defaults={{
        leave_type_id: balances.length === 1 ? balances[0]!.id : "",
        first_day: "",
        last_day: "",
        half_day: false,
        note: "",
      }}
      save={save}
      onClose={onClose}
      onSave={(values, key) =>
        onSave(
          { ...values, half_day: values.half_day && values.first_day === values.last_day },
          key,
        )
      }
    >
      {(form) => {
        const [first, last] = form.watch(["first_day", "last_day"]);
        return (
          <>
            <Select
              form={form}
              name="leave_type_id"
              label={t("Kind")}
              empty={t("Choose one")}
              options={balances.map((balance) => [
                balance.id,
                balance.days_per_year === null
                  ? balance.name
                  : t("{name}, {value} left", {
                      name: balance.name,
                      value: dayCount(balance.days_per_year - balance.taken - balance.waiting),
                    }),
              ])}
            />
            <div className="grid items-end gap-4 sm:grid-cols-2">
              <Input form={form} name="first_day" type="date" label={t("First day")} />
              <Input form={form} name="last_day" type="date" label={t("Last day")} min={first} />
            </div>
            {!!first && first === last && (
              <label className="flex min-h-11 items-center gap-2">
                <input
                  type="checkbox"
                  className="size-5 accent-primary"
                  {...form.register("half_day")}
                />
                {t("Only half of the day")}
              </label>
            )}
            <Input form={form} name="note" label={t("Note (optional)")} />
          </>
        );
      }}
    </FormDialog>
  );
}
