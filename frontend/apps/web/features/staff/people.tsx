"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useDeferredValue, useState } from "react";
import { z } from "zod";

import { Checks, FormDialog, Input, Select } from "@/components/forms";
import { Badge, Button, Empty, Field, Loaded, PageHeader, Panel } from "@/components/ui";
import { api, call, type Employee, type Workplace } from "@/lib/api/client";
import { day, optionalEmail, optionalMoney, optionalText, text } from "@/lib/forms";
import { formatDay, today } from "@/lib/format";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";

import { usePeople, useWorkplaces } from "./data";
import { InWorkplace } from "./frame";
import { employmentKinds, weekdays } from "./words";

export function People() {
  const { may, can } = useWorkplaces();
  const openNew = useOpenNew();
  const { open, show, close } = useDialogs<{ name: "add" }>();
  return (
    <InWorkplace title="Staff">
      {(place) => (
        <>
          <PageHeader
            title="Staff"
            intro={
              can("employee.view") || !place.leads
                ? `People who work for ${place.name}.`
                : "People whose supervisor you are."
            }
            action={
              may("employee.manage") && (
                <Button variant="primary" onClick={() => show({ name: "add" })}>
                  Add someone
                </Button>
              )
            }
          />
          {can("summary.view") && <Summary place={place} />}
          {(can("employee.view") || place.leads) && <PeopleList place={place} />}
          {open && (
            <EmployeeForm
              place={place}
              onClose={close}
              onDone={(id) => openNew(`/staff/people/${id}`)}
            />
          )}
        </>
      )}
    </InWorkplace>
  );
}

/** Numbers without names, for those who only need to know whether enough people are here. */
function Summary({ place }: { place: Workplace }) {
  const { societyId } = useCurrent();
  const summary = useQuery({
    queryKey: ["staff-summary", societyId, place.club_id],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/staff-summary", {
            params: { path: { societyId }, query: { club_id: place.club_id ?? undefined } },
          }),
        )
      ).data,
  });
  return (
    <Loaded query={summary}>
      {({ people, present, on_leave, leave_waiting }) => (
        <dl className="mb-6 flex flex-wrap items-end gap-x-12 gap-y-4">
          {[
            ["Here today", `${present} of ${people}`],
            ["On leave today", on_leave],
            ["Requests for leave waiting", leave_waiting],
          ].map(([label, value], i) => (
            <div key={label}>
              <dt className="text-muted">{label}</dt>
              <dd
                className={`font-semibold tabular-nums [font-stretch:82%] ${i === 0 ? "text-4xl" : "text-2xl"}`}
              >
                {value}
              </dd>
            </div>
          ))}
        </dl>
      )}
    </Loaded>
  );
}

function PeopleList({ place }: { place: Workplace }) {
  const [typed, setTyped] = useState("");
  const [former, setFormer] = useState(false);
  const search = useDeferredValue(typed.trim());
  const people = usePeople(place.club_id, {
    former: former || undefined,
    search: search || undefined,
  });
  return (
    <>
      <div className="mb-4 flex flex-wrap items-end gap-x-6 gap-y-2">
        <div className="w-full max-w-sm">
          <Field label="Find someone">
            {(props) => (
              <input
                type="search"
                placeholder="Name or work"
                value={typed}
                onChange={(event) => setTyped(event.target.value)}
                {...props}
              />
            )}
          </Field>
        </div>
        <label className="flex min-h-11 items-center gap-2">
          <input
            type="checkbox"
            className="size-5 accent-accent"
            checked={former}
            onChange={(event) => setFormer(event.target.checked)}
          />
          Only people who have left
        </label>
      </div>
      <Loaded query={people}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                {search ? "Nobody matches." : former ? "Nobody has left yet." : "Nobody yet."}
              </Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">Name</th>
                    <th scope="col">Work</th>
                    <th scope="col">Supervisor</th>
                    <th scope="col">Phone</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((person) => (
                    <tr key={person.id}>
                      <td>
                        <Link href={`/staff/people/${person.id}`} className="link">
                          {person.name}
                        </Link>{" "}
                        {person.left_on && (
                          <Badge attention={person.left_on >= today()}>
                            {person.left_on < today() ? "Left on" : "Leaves on"}{" "}
                            {formatDay(person.left_on)}
                          </Badge>
                        )}
                        <p className="text-sm text-muted">Number {person.number}</p>
                      </td>
                      <td data-label="Work">
                        {person.job_title}
                        {person.department_name && (
                          <span className="block text-sm text-muted">{person.department_name}</span>
                        )}
                      </td>
                      <td data-label="Supervisor">{person.supervisor_name ?? "Nobody"}</td>
                      <td data-label="Phone">{person.phone ?? "Not recorded"}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </Panel>
        )}
      </Loaded>
    </>
  );
}

export function EmployeeForm({
  place,
  employee,
  onClose,
  onDone,
}: {
  place: Workplace;
  employee?: Employee;
  onClose: () => void;
  onDone: (id: string) => unknown;
}) {
  const { can, societyId } = useCurrent();
  const { may } = useWorkplaces(place.club_id);
  const people = usePeople(place.club_id);
  const asksTeam = can("society.department.view");
  const teams = useQuery({
    queryKey: ["departments", societyId],
    enabled: asksTeam,
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/departments", { params: { path: { societyId } } }),
        )
      ).data,
  });
  if (!people.data || (asksTeam && !teams.data)) return null;
  const setsPay = !employee && may("payroll.manage");
  const departments = (teams.data ?? []).filter((team) => team.club_id === place.club_id);
  return (
    <FormDialog
      title={employee ? "Edit details" : "Add someone"}
      schema={z.object({
        name: text(120),
        job_title: text(80),
        kind: z.enum(["full_time", "part_time", "contract"]),
        joined_on: day,
        email: optionalEmail,
        phone: optionalText(40),
        department_id: z.string().transform((value) => value || null),
        supervisor_id: z.string().transform((value) => value || null),
        days_off: z.array(z.string()).transform((days) => days.map(Number)),
        monthly_minor: optionalMoney(place.currency),
      })}
      defaults={{
        name: employee?.name ?? "",
        job_title: employee?.job_title ?? "",
        kind: employee?.kind ?? "full_time",
        joined_on: employee?.joined_on ?? today(),
        email: employee?.email ?? "",
        phone: employee?.phone ?? "",
        department_id: employee?.department_id ?? "",
        supervisor_id: employee?.supervisor_id ?? "",
        days_off: (employee?.days_off ?? [0]).map(String),
        monthly_minor: "",
      }}
      save={employee ? "Save details" : "Add"}
      onClose={onClose}
      onSave={async ({ monthly_minor, ...body }, key) => {
        if (employee) {
          await call(
            api.PATCH("/employees/{employeeId}", {
              params: { path: { employeeId: employee.id } },
              body: { ...body, version: employee.version },
            }),
          );
          return onDone(employee.id);
        }
        const { data } = await call(
          api.POST("/societies/{societyId}/employees", {
            params: { path: { societyId }, header: { "Idempotency-Key": key } },
            body: { ...body, monthly_minor, club_id: place.club_id },
          }),
        );
        return onDone(data.id);
      }}
    >
      {(form) => (
        <>
          <Input form={form} name="name" label="Name" />
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Input form={form} name="job_title" label="Work" hint="Such as: Gardener." />
            <Select
              form={form}
              name="kind"
              label="Kind"
              options={Object.entries(employmentKinds)}
            />
            <Input form={form} name="joined_on" type="date" label="First day" />
            <Input form={form} name="phone" type="tel" label="Phone (optional)" />
          </div>
          <Input
            form={form}
            name="email"
            type="email"
            label="Email (optional)"
            hint="Needed for a login, with which they check in and ask for leave."
          />
          <div className="grid items-end gap-4 sm:grid-cols-2">
            {departments.length > 0 && (
              <Select
                form={form}
                name="department_id"
                label="Team"
                empty="None"
                options={departments.map((team) => [team.id, team.name])}
              />
            )}
            <Select
              form={form}
              name="supervisor_id"
              label="Supervisor"
              empty="Nobody"
              options={people.data
                .filter((person) => person.id !== employee?.id)
                .map((person) => [person.id, `${person.name}, ${person.job_title}`])}
            />
          </div>
          <Checks form={form} name="days_off" label="Free every week" options={weekdays} />
          {setsPay && (
            <Input
              form={form}
              name="monthly_minor"
              inputMode="decimal"
              label={`Pay for a month in ${place.currency} (optional)`}
            />
          )}
        </>
      )}
    </FormDialog>
  );
}
