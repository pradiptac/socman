"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { z } from "zod";

import { FileDialog } from "@/components/file-dialog";
import {
  ActionDialog,
  Done,
  FormDialog,
  Input,
  ReasonDialog,
  Select,
  TextArea,
} from "@/components/forms";
import { OpenFile } from "@/components/open-file";
import {
  Badge,
  Button,
  Empty,
  Facts,
  Loaded,
  Notice,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { Back } from "@/features/purchasing/frame";
import { api, call, type Employee, type Workplace } from "@/lib/api/client";
import { day, money, optionalDay, text } from "@/lib/forms";
import { formatDate, formatDateTime, formatDay, formatMoney, today } from "@/lib/format";
import { t, tx } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";

import { EnterTime } from "./attendance";
import { useWorkplaces } from "./data";
import { StaffTabs } from "./frame";
import { AskForLeave, Balances, CancelLeave, LeaveTable } from "./leave";
import { EmployeeForm } from "./people";
import {
  atClock,
  daysOff,
  duration,
  employmentKinds,
  enteredBy,
  formatWeekday,
  hoursOf,
  paperKinds,
} from "./words";

type Open = {
  name: "edit" | "invite" | "end" | "stay" | "time" | "leave" | "pay" | "document";
};

export function EmployeeDetails({ id }: { id: string }) {
  const { open, done, show, close, finish } = useDialogs<Open>();
  const params = { path: { employeeId: id } };
  const query = useQuery({
    queryKey: ["employee", id],
    queryFn: async () => (await call(api.GET("/employees/{employeeId}", { params }))).data,
  });
  const { place, may, can, mayForTeam } = useWorkplaces(
    query.data ? query.data.club_id : undefined,
  );
  return (
    <>
      <StaffTabs clubId={query.data ? query.data.club_id : undefined} />
      <Loaded query={query}>
        {(employee) => {
          const manages = may("employee.manage");
          const others = !employee.is_you;
          const works = !employee.left_on || employee.left_on >= today();
          return (
            <>
              <Back href="/staff/people">{t("All staff")}</Back>
              <PageHeader
                title={employee.name}
                intro={t("{job_title}, number {number}", {
                  job_title: employee.job_title,
                  number: employee.number,
                })}
                action={
                  manages && (
                    <div className="flex flex-wrap gap-3">
                      {others && works && (
                        <Button onClick={() => show({ name: "end" })}>
                          {employee.left_on
                            ? t("Change the last day")
                            : t("Record that they leave")}
                        </Button>
                      )}
                      {works && employee.login !== "active" && employee.email && (
                        <Button onClick={() => show({ name: "invite" })}>
                          {employee.login === "none" ? t("Give them a login") : t("Invite again")}
                        </Button>
                      )}
                      <Button onClick={() => show({ name: "edit" })}>{t("Edit")}</Button>
                    </div>
                  )
                }
              />
              <Done message={done} />
              <div className="space-y-8">
                {employee.left_on && (
                  <Notice tone="warning">
                    <p>
                      {works ? t("Last day") : t("Left on")} {formatDay(employee.left_on)}
                      {employee.left_reason && `: ${employee.left_reason}`}.{" "}
                      {works
                        ? t("The day after, their login stops working here.")
                        : t("Their login no longer works here.")}
                    </p>
                    {manages && others && works && (
                      <Button variant="quiet" onClick={() => show({ name: "stay" })}>
                        {t("They stay after all")}
                      </Button>
                    )}
                  </Notice>
                )}
                <About employee={employee} />
                {can("payroll.view") && (
                  <Pay
                    employee={employee}
                    onAdd={
                      may("payroll.manage") && others && works
                        ? () => show({ name: "pay" })
                        : undefined
                    }
                  />
                )}
                <Attendance
                  id={id}
                  cancels={mayForTeam("attendance.record") && others}
                  onAdd={
                    mayForTeam("attendance.record") && others
                      ? () => show({ name: "time" })
                      : undefined
                  }
                  onDone={finish}
                />
                <LeaveOf
                  id={id}
                  onDone={finish}
                  onAdd={
                    mayForTeam("leave.approve") && others && works
                      ? () => show({ name: "leave" })
                      : undefined
                  }
                  cancels={mayForTeam("leave.approve") && others}
                />
                {employee.documents && (
                  <Papers
                    documents={employee.documents}
                    onAdd={manages ? () => show({ name: "document" }) : undefined}
                    onDone={finish}
                  />
                )}
              </div>
              {open && place && (
                <Dialogs
                  employee={employee}
                  place={place}
                  open={open.name}
                  close={close}
                  finish={finish}
                />
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}

const logins: Record<Employee["login"], string> = {
  get none() {
    return t("None");
  },
  get invited() {
    return t("Invited, not used yet");
  },
  get active() {
    return t("Yes");
  },
};

function About({ employee }: { employee: Employee }) {
  return (
    <Panel className="p-6">
      <Facts
        items={[
          [t("Works"), employmentKinds[employee.kind]],
          [t("Since"), formatDay(employee.joined_on)],
          [t("For"), employee.club_name ?? t("The society")],
          [t("Team"), employee.department_name ?? t("None")],
          [t("Supervisor"), employee.supervisor_name ?? t("Nobody")],
          [t("Free every week"), daysOff(employee.days_off)],
          [t("Phone"), employee.phone ?? t("Not recorded")],
          [t("Email"), employee.email ?? t("Not recorded")],
          [t("Login"), logins[employee.login]],
        ]}
      />
    </Panel>
  );
}

function Pay({ employee, onAdd }: { employee: Employee; onAdd?: () => void }) {
  const rates = useQuery({
    queryKey: ["pay-rates", employee.id],
    queryFn: async () =>
      (
        await call(
          api.GET("/employees/{employeeId}/pay-rates", {
            params: { path: { employeeId: employee.id } },
          }),
        )
      ).data,
  });
  return (
    <Section
      title={t("Pay")}
      action={onAdd && <Button onClick={onAdd}>{t("Change the pay")}</Button>}
    >
      <Loaded query={rates}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("No pay is recorded yet.")}</Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((rate) => (
                  <li key={rate.id} className="px-4 py-3">
                    {tx(
                      "<1>{monthly_minor}</1> a month from {from_on}<2>Entered by {created_by} on {created_at}</2>",
                      {
                        monthly_minor: formatMoney(rate.monthly_minor, employee.currency),
                        from_on: formatDay(rate.from_on),
                        created_by: rate.created_by ?? t("someone"),
                        created_at: formatDate(rate.created_at),
                      },
                      {
                        1: (inner) => <strong className="tabular-nums">{inner}</strong>,
                        2: (inner) => (
                          <span className="block text-sm text-muted-foreground">{inner}</span>
                        ),
                      },
                    )}
                  </li>
                ))}
              </ul>
            )}
          </Panel>
        )}
      </Loaded>
    </Section>
  );
}

function Attendance({
  id,
  cancels,
  onAdd,
  onDone,
}: {
  id: string;
  cancels: boolean;
  onAdd?: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const [wrong, setWrong] = useState<string>();
  const query = useQuery({
    queryKey: ["attendance-of", id],
    queryFn: async () =>
      (
        await call(
          api.GET("/employees/{employeeId}/attendance-events", {
            params: { path: { employeeId: id } },
          }),
        )
      ).data,
  });
  return (
    <Section
      title={t("Attendance in the last 31 days")}
      action={onAdd && <Button onClick={onAdd}>{t("Enter a time")}</Button>}
    >
      <Loaded query={query}>
        {({ days, events }) => (
          <Panel>
            {days.length === 0 && events.length === 0 ? (
              <Empty>{t("No times were recorded.")}</Empty>
            ) : (
              <>
                <ul className="divide-y divide-border">
                  {days.map((day) => (
                    <li key={day.day} className="flex flex-wrap justify-between gap-x-6 px-4 py-2">
                      <span className="font-medium">{formatWeekday(day.day)}</span>
                      <span className="tabular-nums">
                        {hoursOf(day)}, {duration(day.minutes)}{" "}
                        {day.unfinished && <Badge attention>{t("Never checked out")}</Badge>}
                      </span>
                    </li>
                  ))}
                </ul>
                <details className="border-t border-border px-4 py-3">
                  <summary className="cursor-pointer font-medium text-primary">
                    {t("Every time with who entered it")}
                  </summary>
                  <ul className="mt-2 divide-y divide-border">
                    {events.map((event) => (
                      <li
                        key={event.id}
                        className="flex flex-wrap items-center justify-between gap-x-6 py-2"
                      >
                        <span className={event.cancelled_reason ? "text-muted-foreground" : ""}>
                          {event.kind === "in" ? t("Came") : t("Left")}{" "}
                          {formatDateTime(event.happened_at)}
                          <span className="block text-sm text-muted-foreground">
                            {enteredBy(event)}
                            {event.note && `: ${event.note}`}
                          </span>
                          {event.cancelled_reason && (
                            <span className="block text-sm">
                              {t("Taken out by {cancelled_by}: {cancelled_reason}", {
                                cancelled_by: event.cancelled_by ?? t("someone"),
                                cancelled_reason: event.cancelled_reason,
                              })}
                            </span>
                          )}
                        </span>
                        {cancels && !event.cancelled_reason && (
                          <Button variant="quiet" onClick={() => setWrong(event.id)}>
                            {t("Take out")}
                            <span className="sr-only"> {atClock(event.happened_at)}</span>
                          </Button>
                        )}
                      </li>
                    ))}
                  </ul>
                </details>
              </>
            )}
          </Panel>
        )}
      </Loaded>
      {wrong && (
        <ReasonDialog
          title={t("Take out this time?")}
          confirm={t("Take out")}
          onClose={() => setWrong(undefined)}
          onSave={async (reason) => {
            await call(
              api.POST("/attendance-events/{eventId}/cancel", {
                params: { path: { eventId: wrong } },
                body: { reason },
              }),
            );
            setWrong(undefined);
            await onDone(t("The time no longer counts. It stays in the list with your reason."));
          }}
        />
      )}
    </Section>
  );
}

function LeaveOf({
  id,
  cancels,
  onAdd,
  onDone,
}: {
  id: string;
  cancels: boolean;
  onAdd?: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const [open, setOpen] = useState<string>();
  const query = useQuery({
    queryKey: ["leave-of", id],
    queryFn: async () =>
      (
        await call(
          api.GET("/employees/{employeeId}/leave", { params: { path: { employeeId: id } } }),
        )
      ).data,
  });
  return (
    <Section
      title={t("Leave")}
      action={onAdd && <Button onClick={onAdd}>{t("Enter leave")}</Button>}
    >
      <Loaded query={query}>
        {(leave) => (
          <Panel>
            <Balances leave={leave} />
            <LeaveTable
              rows={leave.requests}
              action={
                cancels
                  ? (request) =>
                      request.status === "approved" && (
                        <Button variant="quiet" onClick={() => setOpen(request.id)}>
                          {t("Cancel this leave")}
                        </Button>
                      )
                  : undefined
              }
            />
          </Panel>
        )}
      </Loaded>
      {open && (
        <CancelLeave
          id={open}
          onClose={() => setOpen(undefined)}
          onDone={(message) => {
            setOpen(undefined);
            return onDone(message);
          }}
        />
      )}
    </Section>
  );
}

type Paper = NonNullable<Employee["documents"]>[number];

function Papers({
  documents,
  onAdd,
  onDone,
}: {
  documents: Paper[];
  onAdd?: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const [open, setOpen] = useState<{ name: "file" | "remove"; document: Paper }>();
  const close = () => setOpen(undefined);
  const finish = (message: string) => {
    close();
    return onDone(message);
  };
  return (
    <Section
      title={t("Documents")}
      action={
        onAdd && (
          <Button onClick={onAdd}>
            <Plus aria-hidden />
            {t("Add a document")}
          </Button>
        )
      }
    >
      <Panel>
        {documents.length === 0 ? (
          <Empty>{t("No documents yet.")}</Empty>
        ) : (
          <ul className="divide-y divide-border">
            {documents.map((document) => (
              <li
                key={document.id}
                className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-3"
              >
                <div>
                  <p className="font-medium">
                    {document.title}{" "}
                    {document.expires_on && document.expires_on < today() && (
                      <Badge attention>{t("No longer valid")}</Badge>
                    )}
                  </p>
                  <p className="text-sm text-muted-foreground">
                    {paperKinds[document.kind]}
                    {document.expires_on &&
                      t(", valid until {expires_on}", {
                        expires_on: formatDay(document.expires_on),
                      })}
                  </p>
                </div>
                <div className="flex flex-wrap gap-x-4">
                  {document.file_name ? (
                    <OpenFile
                      words={t("Download")}
                      about={document.title}
                      read={() =>
                        call(
                          api.GET("/employee-documents/{documentId}/file", {
                            params: { path: { documentId: document.id } },
                          }),
                        )
                      }
                    />
                  ) : (
                    onAdd && (
                      <Button variant="quiet" onClick={() => setOpen({ name: "file", document })}>
                        {t("Add the file")}
                        <span className="sr-only">: {document.title}</span>
                      </Button>
                    )
                  )}
                  {onAdd && (
                    <Button variant="quiet" onClick={() => setOpen({ name: "remove", document })}>
                      {t("Remove")}
                      <span className="sr-only">: {document.title}</span>
                    </Button>
                  )}
                </div>
              </li>
            ))}
          </ul>
        )}
      </Panel>
      {open?.name === "file" && (
        <FileDialog
          title={open.document.title}
          save={t("Add file")}
          onClose={close}
          onSend={async (form) => {
            await call(
              api.POST("/employee-documents/{documentId}/file", {
                params: { path: { documentId: open.document.id } },
                body: { file: "" }, // The form is what is sent.
                bodySerializer: () => form,
              }),
            );
            await finish(t("The file was added."));
          }}
        />
      )}
      {open?.name === "remove" && (
        <ActionDialog
          title={t("Remove “{title}”?", { title: open.document.title })}
          confirm={t("Remove")}
          onClose={close}
          onSave={async () => {
            await call(
              api.DELETE("/employee-documents/{documentId}", {
                params: { path: { documentId: open.document.id } },
              }),
            );
            await finish(t("The document was removed."));
          }}
        >
          <p>{t("Its file goes as well.")}</p>
        </ActionDialog>
      )}
    </Section>
  );
}

function Dialogs({
  employee,
  place,
  open,
  close,
  finish,
}: {
  employee: Employee;
  place: Workplace;
  open: Open["name"];
  close: () => void;
  finish: (message: string) => Promise<unknown>;
}) {
  const params = { path: { employeeId: employee.id } };
  switch (open) {
    case "edit":
      return (
        <EmployeeForm
          place={place}
          employee={employee}
          onClose={close}
          onDone={() => finish(t("The details were saved."))}
        />
      );
    case "invite":
      return (
        <ActionDialog
          title={t("Send {name} an invitation?", { name: employee.name })}
          confirm={t("Send invitation")}
          tone="primary"
          onClose={close}
          onSave={async () => {
            await call(api.POST("/employees/{employeeId}/invite", { params }));
            await finish(t("{name} gets an email.", { name: employee.name }));
          }}
        >
          <p>
            {t(
              "With their login they check in and out, see their shifts and pay, and ask for leave. They see nothing about others.",
            )}
          </p>
        </ActionDialog>
      );
    case "end":
      return (
        <FormDialog
          title={t("{name} leaves", { name: employee.name })}
          schema={z.object({ left_on: day, reason: text(500) })}
          defaults={{ left_on: employee.left_on ?? today(), reason: employee.left_reason ?? "" }}
          save={t("Save last day")}
          tone="danger"
          onClose={close}
          onSave={async (body) => {
            await call(api.POST("/employees/{employeeId}/end", { params, body }));
            await finish(t("The last day was saved."));
          }}
        >
          {(form) => (
            <>
              <p>
                {t(
                  "The day after, they are signed out everywhere, and their roles, shifts and leave here end. Their records stay.",
                )}
              </p>
              <Input form={form} name="left_on" type="date" label={t("Last day")} />
              <TextArea
                form={form}
                name="reason"
                label={t("Reason")}
                hint={t("Only the office sees it.")}
                rows={2}
              />
            </>
          )}
        </FormDialog>
      );
    case "stay":
      return (
        <ActionDialog
          title={t("{name} stays?", { name: employee.name })}
          confirm={t("They stay")}
          tone="primary"
          onClose={close}
          onSave={async () => {
            await call(
              api.POST("/employees/{employeeId}/end", {
                params,
                body: { left_on: null, reason: null },
              }),
            );
            await finish(t("The last day was taken back."));
          }}
        >
          <p>{t("Shifts and leave after the last day have to be planned again.")}</p>
        </ActionDialog>
      );
    case "time":
      return <EnterTime person={employee} onClose={close} onDone={finish} />;
    case "leave":
      return (
        <EnterLeave
          id={employee.id}
          onClose={close}
          onDone={() => finish(t("The leave was entered and is approved."))}
        />
      );
    case "pay":
      return (
        <FormDialog
          title={t("Change the pay")}
          schema={z.object({ from_on: day, monthly_minor: money(employee.currency) })}
          defaults={{ from_on: `${today().slice(0, 7)}-01`, monthly_minor: "" }}
          save={t("Save pay")}
          onClose={close}
          onSave={async (body) => {
            await call(api.POST("/employees/{employeeId}/pay-rates", { params, body }));
            await finish(t("The pay was saved."));
          }}
        >
          {(form) => (
            <>
              <Input
                form={form}
                name="monthly_minor"
                inputMode="decimal"
                label={t("Pay for a month in {currency}", { currency: employee.currency })}
              />
              <Input form={form} name="from_on" type="date" label={t("From")} />
            </>
          )}
        </FormDialog>
      );
    case "document":
      return (
        <FormDialog
          title={t("Add a document")}
          schema={z.object({
            kind: z.enum([
              "contract",
              "identity",
              "police_check",
              "licence",
              "certificate",
              "other",
            ]),
            title: text(120),
            expires_on: optionalDay,
          })}
          defaults={{ kind: "contract", title: "", expires_on: "" }}
          save={t("Add document")}
          onClose={close}
          onSave={async (body) => {
            await call(api.POST("/employees/{employeeId}/documents", { params, body }));
            await finish(t("The document was added. Now add its file."));
          }}
        >
          {(form) => (
            <>
              <Select
                form={form}
                name="kind"
                label={t("Kind")}
                options={Object.entries(paperKinds)}
              />
              <Input
                form={form}
                name="title"
                label={t("Name")}
                hint={t("Do not write the number of an identity document here.")}
              />
              <Input
                form={form}
                name="expires_on"
                type="date"
                label={t("Valid until (optional)")}
                hint={t("The office is reminded before that day.")}
              />
            </>
          )}
        </FormDialog>
      );
  }
}

/** Leave that a supervisor writes down for somebody, such as after a call in the morning. */
function EnterLeave({
  id,
  onClose,
  onDone,
}: {
  id: string;
  onClose: () => void;
  onDone: () => unknown;
}) {
  const leave = useQuery({
    queryKey: ["leave-of", id],
    queryFn: async () =>
      (
        await call(
          api.GET("/employees/{employeeId}/leave", { params: { path: { employeeId: id } } }),
        )
      ).data,
  });
  if (!leave.data) return null;
  return (
    <AskForLeave
      title={t("Enter leave")}
      save={t("Save leave")}
      balances={leave.data.balances}
      onClose={onClose}
      onSave={async (body, key) => {
        await call(
          api.POST("/employees/{employeeId}/leave-requests", {
            params: { path: { employeeId: id }, header: { "Idempotency-Key": key } },
            body,
          }),
        );
        await onDone();
      }}
    />
  );
}
