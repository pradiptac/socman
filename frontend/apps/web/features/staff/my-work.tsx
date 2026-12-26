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
        title="My work"
        intro={`Hello, ${me.user.display_name}.`}
        action={
          leads && (
            <Link href="/staff/attendance" className="link">
              Your people
            </Link>
          )
        }
      />
      <Loaded query={work}>
        {(jobs) =>
          jobs.length === 0 ? (
            <p>You are not recorded as working here. Ask the office if that is wrong.</p>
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
          {(several || job.club_name) && ` at ${job.club_name ?? "the society"}`}
        </p>
        <p className="text-muted-foreground">
          Since {formatDay(job.joined_on)}. Free every week: {daysOff(job.days_off)}.
          {job.supervisor_name && ` Your supervisor is ${job.supervisor_name}.`}
        </p>
        {job.left_on && <p>Your last day is {formatDay(job.left_on)}.</p>}
      </div>
      <Done message={done} />
      <CheckIn job={job} uses={uses} onDone={finish} onOut={() => show({ name: "out" })} />
      <Shifts job={job} />
      <Section
        title="Leave"
        action={
          uses &&
          job.leave.balances.length > 0 && (
            <Button onClick={() => show({ name: "leave" })}>Ask for leave</Button>
          )
        }
      >
        <Panel>
          <Balances leave={job.leave} />
          <LeaveTable
            rows={job.leave.requests}
            empty="You have not asked for leave this year."
            action={
              uses
                ? (request) =>
                    request.status === "waiting" && (
                      <Button
                        variant="quiet"
                        onClick={() => show({ name: "withdraw", id: request.id })}
                      >
                        Take back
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
          title="Ask for leave"
          save="Ask"
          balances={job.leave.balances}
          onClose={close}
          onSave={async (body, key) => {
            await call(
              api.POST("/my-work/{employeeId}/leave-requests", {
                params: { ...params, header: { "Idempotency-Key": key } },
                body,
              }),
            );
            await finish("Your request was sent. You get a message with the answer.");
          }}
        />
      )}
      {open?.name === "withdraw" && (
        <ActionDialog
          title="Take back this request?"
          confirm="Take back"
          onClose={close}
          onSave={async () => {
            await call(
              api.POST("/leave-requests/{leaveRequestId}/withdraw", {
                params: { path: { leaveRequestId: open.id } },
              }),
            );
            await finish("You took the request back.");
          }}
        >
          <p>You can ask again at any time.</p>
        </ActionDialog>
      )}
      {open?.name === "out" && (
        <ActionDialog
          title="Check out?"
          confirm="Check out"
          tone="primary"
          onClose={close}
          onSave={async () => {
            await call(
              api.POST("/my-work/{employeeId}/attendance-events", {
                params,
                body: { kind: "out" },
              }),
            );
            await finish("You checked out. Have a good day.");
          }}
        >
          <p>
            {job.here_since && `You came at ${atClock(job.here_since)}. `}
            Your time ends now.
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
    onSuccess: () => onDone(`You are checked in since ${atClock(new Date().toISOString())}.`),
    // Someone else may have entered the time meanwhile.
    onError: () => client.invalidateQueries({ queryKey: ["my-work"] }),
  });
  const since = job.here_since;
  return (
    <Panel className={`p-6 ${since ? "border-l-8 border-l-primary" : ""}`}>
      <p className="text-2xl font-semibold">
        {since ? `You are here since ${atClock(since)}` : "You are not checked in"}
      </p>
      {since && Date.parse(since) < now - 16 * 3_600_000 && (
        <p className="mt-1">
          That was on {formatWeekday(localDateTime(since).slice(0, 10))}. If you forgot to check
          out, tell your supervisor.
        </p>
      )}
      {uses && (
        <div className="mt-4 space-y-3">
          <FormError message={enter.error ? errorMessage(enter.error) : undefined} />
          {since ? (
            <Button className="min-h-14 w-full text-xl sm:w-72" onClick={onOut}>
              Check out
            </Button>
          ) : (
            <Button
              variant="primary"
              className="min-h-14 w-full text-xl sm:w-72"
              busy={enter.isPending}
              onClick={() => enter.mutate()}
            >
              Check in
            </Button>
          )}
        </div>
      )}
    </Panel>
  );
}

function Shifts({ job }: { job: Employment }) {
  return (
    <Section title="Your next shifts">
      <Panel>
        {job.shifts.length === 0 ? (
          <Empty>No shift is planned for you.</Empty>
        ) : (
          <ul className="divide-y divide-border">
            {job.shifts.map((shift) => {
              const day = localDateTime(shift.starts_at).slice(0, 10);
              return (
                <li key={shift.id} className="flex flex-wrap justify-between gap-x-6 px-4 py-3">
                  <span className="font-medium">
                    {day === today() ? "Today" : formatWeekday(day)}
                  </span>
                  <span className="tabular-nums">
                    {atClock(shift.starts_at)} to {atClock(shift.ends_at)}
                    {shift.place && `, ${shift.place}`}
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
    <Section title="Your times">
      <Panel>
        {job.days.length === 0 ? (
          <Empty>No times yet.</Empty>
        ) : (
          <ul className="divide-y divide-border">
            {job.days.map((day) => (
              <li key={day.day} className="flex flex-wrap justify-between gap-x-6 px-4 py-2">
                <span className="font-medium">{formatWeekday(day.day)}</span>
                <span className="tabular-nums">
                  {hoursOf(day)}, {duration(day.minutes)}{" "}
                  {day.unfinished && day.day < today() && (
                    <Badge attention>Never checked out</Badge>
                  )}
                </span>
              </li>
            ))}
          </ul>
        )}
      </Panel>
      <p className="mt-2 text-sm text-muted-foreground">
        Is a time wrong or missing? Your supervisor can correct it.
      </p>
    </Section>
  );
}

function Payslips({ job }: { job: Employment }) {
  if (job.payslips.length === 0) return null;
  const money = (minor: number) => formatMoney(minor, job.currency);
  return (
    <Section title="Your pay">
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
                    <dt>Monthly pay</dt>
                    <dd className="tabular-nums">{money(slip.monthly_minor)}</dd>
                  </div>
                  {slip.added_minor > 0 && (
                    <div>
                      <dt>Added: {slip.added_note}</dt>
                      <dd className="tabular-nums">{money(slip.added_minor)}</dd>
                    </div>
                  )}
                  {slip.deducted_minor > 0 && (
                    <div>
                      <dt>Taken off: {slip.deducted_note}</dt>
                      <dd className="tabular-nums">−{money(slip.deducted_minor)}</dd>
                    </div>
                  )}
                  <div>
                    <dt>Days here</dt>
                    <dd>
                      {slip.days_present} of {slip.days_expected}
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
