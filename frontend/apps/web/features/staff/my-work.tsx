"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";

import { ActionDialog, Done } from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  FormError,
  Loaded,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { api, call, errorMessage, type Employment } from "@/lib/api/client";
import { formatDay, formatMoney, formatMonth, localDateTime, today } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { useWorkplaces } from "./data";
import { AskForLeave, Balances, LeaveTable } from "./leave";
import { LeaveTaken } from "./payroll";
import { atClock, daysOff, duration, formatWeekday, hoursOf } from "./words";

/** For whoever works here: their own times, shifts, leave and pay, and nobody else's. */
export function MyWork() {
  const { me } = useCurrent();
  const work = useQuery({
    queryKey: ["my-work"],
    queryFn: async () => (await call(api.GET("/my-work"))).data,
  });
  const { places } = useWorkplaces();
  const leads = places.some((place) => place.leads);
  return (
    <>
      <PageHeader
        title={t("My work")}
        intro={t("Hello, {display_name}.", { display_name: me.user.display_name })}
        action={
          leads && (
            <Link href="/staff/attendance" className="link">
              {t("Your people")}
            </Link>
          )
        }
      />
      <Loaded query={work}>
        {(jobs) =>
          jobs.length === 0 ? (
            <p>{t("You are not recorded as working here. Ask the office if that is wrong.")}</p>
          ) : (
            <div className="space-y-14">
              {jobs.map((job) => (
                <Job key={job.employee_id} job={job} several={jobs.length > 1} />
              ))}
            </div>
          )
        }
      </Loaded>
    </>
  );
}

type Open = { name: "out" | "leave" } | { name: "withdraw"; id: string };

function Job({ job, several }: { job: Employment; several: boolean }) {
  const { may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<Open>();
  const params = { path: { employeeId: job.employee_id } };
  const uses = may("hr.self.use");
  return (
    <div className="space-y-8">
      <div>
        <p className="text-lg">
          <strong>{job.job_title}</strong>
          {(several || job.club_name) &&
            " " + t("at {club_name}", { club_name: job.club_name ?? t("the society") })}
        </p>
        <p className="text-muted-foreground">
          {t("Since {joined_on}. Free every week: {value}.{supervisor_name}", {
            joined_on: formatDay(job.joined_on),
            value: daysOff(job.days_off),
            supervisor_name:
              job.supervisor_name &&
              " " +
                t("Your supervisor is {supervisor_name}.", {
                  supervisor_name: job.supervisor_name,
                }),
          })}
        </p>
        {job.left_on && (
          <p>{t("Your last day is {left_on}.", { left_on: formatDay(job.left_on) })}</p>
        )}
      </div>
      <Done message={done} />
      <CheckIn job={job} uses={uses} onDone={finish} onOut={() => show({ name: "out" })} />
      <Shifts job={job} />
      <Section
        title={t("Leave")}
        action={
          uses &&
          job.leave.balances.length > 0 && (
            <Button onClick={() => show({ name: "leave" })}>{t("Ask for leave")}</Button>
          )
        }
      >
        <Panel>
          <Balances leave={job.leave} />
          <LeaveTable
            rows={job.leave.requests}
            empty={t("You have not asked for leave this year.")}
            action={
              uses
                ? (request) =>
                    request.status === "waiting" && (
                      <Button
                        variant="quiet"
                        onClick={() => show({ name: "withdraw", id: request.id })}
                      >
                        {t("Take back")}
                      </Button>
                    )
                : undefined
            }
          />
        </Panel>
      </Section>
      <Days job={job} />
      <Payslips job={job} />
      {open?.name === "leave" && (
        <AskForLeave
          title={t("Ask for leave")}
          save={t("Ask")}
          balances={job.leave.balances}
          onClose={close}
          onSave={async (body, key) => {
            await call(
              api.POST("/my-work/{employeeId}/leave-requests", {
                params: { ...params, header: { "Idempotency-Key": key } },
                body,
              }),
            );
            await finish(t("Your request was sent. You get a message with the answer."));
          }}
        />
      )}
      {open?.name === "withdraw" && (
        <ActionDialog
          title={t("Take back this request?")}
          confirm={t("Take back")}
          onClose={close}
          onSave={async () => {
            await call(
              api.POST("/leave-requests/{leaveRequestId}/withdraw", {
                params: { path: { leaveRequestId: open.id } },
              }),
            );
            await finish(t("You took the request back."));
          }}
        >
          <p>{t("You can ask again at any time.")}</p>
        </ActionDialog>
      )}
      {open?.name === "out" && (
        <ActionDialog
          title={t("Check out?")}
          confirm={t("Check out")}
          tone="primary"
          onClose={close}
          onSave={async () => {
            await call(
              api.POST("/my-work/{employeeId}/attendance-events", {
                params,
                body: { kind: "out" },
              }),
            );
            await finish(t("You checked out. Have a good day."));
          }}
        >
          <p>
            {t("{here_since}Your time ends now.", {
              here_since:
                job.here_since &&
                t("You came at {value}.", { value: atClock(job.here_since) }) + " ",
            })}
          </p>
        </ActionDialog>
      )}
    </div>
  );
}

/** The one thing that everybody does here twice a day, so it is large. */
function CheckIn({
  job,
  uses,
  onDone,
  onOut,
}: {
  job: Employment;
  uses: boolean;
  onDone: (message: string) => Promise<unknown>;
  onOut: () => void;
}) {
  const client = useQueryClient();
  const [now] = useState(() => Date.now());
  const enter = useMutation({
    mutationFn: () =>
      call(
        api.POST("/my-work/{employeeId}/attendance-events", {
          params: { path: { employeeId: job.employee_id } },
          body: { kind: "in" },
        }),
      ),
    onSuccess: () =>
      onDone(t("You are checked in since {value}.", { value: atClock(new Date().toISOString()) })),
    // Someone else may have entered the time meanwhile.
    onError: () => client.invalidateQueries({ queryKey: ["my-work"] }),
  });
  const since = job.here_since;
  return (
    <Panel className={`p-6 ${since ? "border-l-8 border-l-primary" : ""}`}>
      <p className="text-2xl font-semibold">
        {since
          ? t("You are here since {value}", { value: atClock(since) })
          : t("You are not checked in")}
      </p>
      {since && Date.parse(since) < now - 16 * 3_600_000 && (
        <p className="mt-1">
          {t("That was on {value}. If you forgot to check out, tell your supervisor.", {
            value: formatWeekday(localDateTime(since).slice(0, 10)),
          })}
        </p>
      )}
      {uses && (
        <div className="mt-4 space-y-3">
          <FormError message={enter.error ? errorMessage(enter.error) : undefined} />
          {since ? (
            <Button className="min-h-14 w-full text-xl sm:w-72" onClick={onOut}>
              {t("Check out")}
            </Button>
          ) : (
            <Button
              variant="primary"
              className="min-h-14 w-full text-xl sm:w-72"
              busy={enter.isPending}
              onClick={() => enter.mutate()}
            >
              {t("Check in")}
            </Button>
          )}
        </div>
      )}
    </Panel>
  );
}

function Shifts({ job }: { job: Employment }) {
  return (
    <Section title={t("Your next shifts")}>
      <Panel>
        {job.shifts.length === 0 ? (
          <Empty>{t("No shift is planned for you.")}</Empty>
        ) : (
          <ul className="divide-y divide-border">
            {job.shifts.map((shift) => {
              const day = localDateTime(shift.starts_at).slice(0, 10);
              return (
                <li key={shift.id} className="flex flex-wrap justify-between gap-x-6 px-4 py-3">
                  <span className="font-medium">
                    {day === today() ? t("Today") : formatWeekday(day)}
                  </span>
                  <span className="tabular-nums">
                    {t("{value} to {value2}{place}", {
                      value: atClock(shift.starts_at),
                      value2: atClock(shift.ends_at),
                      place: shift.place && `, ${shift.place}`,
                    })}
                  </span>
                </li>
              );
            })}
          </ul>
        )}
      </Panel>
    </Section>
  );
}

function Days({ job }: { job: Employment }) {
  return (
    <Section title={t("Your times")}>
      <Panel>
        {job.days.length === 0 ? (
          <Empty>{t("No times yet.")}</Empty>
        ) : (
          <ul className="divide-y divide-border">
            {job.days.map((day) => (
              <li key={day.day} className="flex flex-wrap justify-between gap-x-6 px-4 py-2">
                <span className="font-medium">{formatWeekday(day.day)}</span>
                <span className="tabular-nums">
                  {hoursOf(day)}, {duration(day.minutes)}{" "}
                  {day.unfinished && day.day < today() && (
                    <Badge attention>{t("Never checked out")}</Badge>
                  )}
                </span>
              </li>
            ))}
          </ul>
        )}
      </Panel>
      <p className="mt-2 text-sm text-muted-foreground">
        {t("Is a time wrong or missing? Your supervisor can correct it.")}
      </p>
    </Section>
  );
}

function Payslips({ job }: { job: Employment }) {
  if (job.payslips.length === 0) return null;
  const money = (minor: number) => formatMoney(minor, job.currency);
  return (
    <Section title={t("Your pay")}>
      <Panel>
        <ul className="divide-y divide-border">
          {job.payslips.map((slip) => (
            <li key={slip.month}>
              <details className="px-4 py-3">
                <summary className="flex cursor-pointer flex-wrap justify-between gap-x-6 font-medium">
                  <span>{formatMonth(slip.month)}</span>
                  <span className="tabular-nums">{money(slip.pay_minor)}</span>
                </summary>
                <dl className="mt-2 space-y-1 [&>div]:flex [&>div]:justify-between [&>div]:gap-6">
                  <div>
                    <dt>{t("Monthly pay")}</dt>
                    <dd className="tabular-nums">{money(slip.monthly_minor)}</dd>
                  </div>
                  {slip.added_minor > 0 && (
                    <div>
                      <dt>{t("Added: {added_note}", { added_note: slip.added_note })}</dt>
                      <dd className="tabular-nums">{money(slip.added_minor)}</dd>
                    </div>
                  )}
                  {slip.deducted_minor > 0 && (
                    <div>
                      <dt>
                        {t("Taken off: {deducted_note}", { deducted_note: slip.deducted_note })}
                      </dt>
                      <dd className="tabular-nums">−{money(slip.deducted_minor)}</dd>
                    </div>
                  )}
                  <div>
                    <dt>{t("Days here")}</dt>
                    <dd>
                      {t("{days_present} of {days_expected}", {
                        days_present: slip.days_present,
                        days_expected: slip.days_expected,
                      })}
                      <LeaveTaken slip={slip} />
                    </dd>
                  </div>
                </dl>
              </details>
            </li>
          ))}
        </ul>
      </Panel>
    </Section>
  );
}
