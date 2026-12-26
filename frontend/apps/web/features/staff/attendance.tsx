"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { Done, FormDialog, Input, Select } from "@/components/forms";
import { Badge, Button, Empty, Field, Loaded, PageHeader, Panel } from "@/components/ui";
import { api, call, type StaffDay, type Workplace } from "@/lib/api/client";
import { text } from "@/lib/forms";
import { formatDay, localDateTime, today } from "@/lib/format";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { useWorkplaces } from "./data";
import { InWorkplace } from "./frame";
import { atClock, duration } from "./words";

export function StaffAttendance() {
  return (
    <InWorkplace title="Attendance">
      {(place) => (
        <>
          <PageHeader
            title="Attendance"
            intro="Who is here. People check in on their phone, or their supervisor enters the time."
          />
          <OneDay place={place} />
        </>
      )}
    </InWorkplace>
  );
}

/** What was planned for a day, or why nobody has to be there. */
function planned(person: StaffDay): string {
  if (person.on_leave) return "On leave";
  if (person.shifts.length > 0) {
    return person.shifts
      .map(
        (shift) =>
          `${atClock(shift.starts_at)} to ${atClock(shift.ends_at)}${shift.place ? `, ${shift.place}` : ""}`,
      )
      .join("; ");
  }
  return person.day_off ? "Free" : "No shift planned";
}

/** Someone with a shift that has begun, who is not here. */
const isMissing = (person: StaffDay, now: string) =>
  !person.first_in && !person.on_leave && person.shifts.some((shift) => shift.starts_at < now);

function OneDay({ place }: { place: Workplace }) {
  const { societyId } = useCurrent();
  const { mayForTeam } = useWorkplaces();
  const [day, setDay] = useState(today);
  const [now] = useState(() => new Date().toISOString());
  const { open, done, show, close, finish } = useDialogs<{ name: "time"; person: StaffDay }>();
  const query = useQuery({
    queryKey: ["staff-day", societyId, place.club_id, day],
    placeholderData: (previous) => previous,
    refetchInterval: 60_000,
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/staff-attendance", {
            params: { path: { societyId }, query: { club_id: place.club_id ?? undefined, day } },
          }),
        )
      ).data,
  });
  const enters = mayForTeam("attendance.record");
  return (
    <>
      <div className="mb-4 w-48">
        <Field label="Day">
          {(props) => (
            <input
              type="date"
              max={today()}
              value={day}
              onChange={(event) => event.target.value && setDay(event.target.value)}
              {...props}
            />
          )}
        </Field>
      </div>
      <Done message={done} />
      <Loaded query={query}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>Nobody worked here on {formatDay(day)}.</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">Name</th>
                    <th scope="col">Planned</th>
                    <th scope="col">Here</th>
                    <th scope="col">Hours</th>
                    {enters && (
                      <th scope="col">
                        <span className="sr-only">Actions</span>
                      </th>
                    )}
                  </tr>
                </thead>
                <tbody>
                  {rows.map((person) => (
                    <tr key={person.employee_id}>
                      <td>
                        <Link href={`/staff/people/${person.employee_id}`} className="link">
                          {person.name}
                        </Link>
                        <p className="text-sm text-muted-foreground">{person.job_title}</p>
                      </td>
                      <td data-label="Planned">{planned(person)}</td>
                      <td data-label="Here">
                        {person.first_in ? (
                          <>
                            {atClock(person.first_in)} to{" "}
                            {person.last_out ? atClock(person.last_out) : "now"}
                          </>
                        ) : (
                          <Badge attention={isMissing(person, now)}>
                            {isMissing(person, now) ? "Missing" : "Not here"}
                          </Badge>
                        )}{" "}
                        {person.unfinished && day < today() && (
                          <Badge attention>Never checked out</Badge>
                        )}
                      </td>
                      <td data-label="Hours" className="tabular-nums">
                        {person.first_in ? duration(person.minutes) : "None"}
                      </td>
                      {enters && (
                        <td>
                          <Button variant="quiet" onClick={() => show({ name: "time", person })}>
                            Enter a time<span className="sr-only"> for {person.name}</span>
                          </Button>
                        </td>
                      )}
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </Panel>
        )}
      </Loaded>
      {open && (
        <EnterTime
          person={{ id: open.person.employee_id, name: open.person.name }}
          day={day}
          out={!!open.person.first_in && !open.person.last_out}
          onClose={close}
          onDone={finish}
        />
      )}
    </>
  );
}

export function EnterTime({
  person,
  day = today(),
  out = false,
  onClose,
  onDone,
}: {
  person: { id: string; name: string };
  day?: string;
  /** Whether they are here, so that leaving comes next. */
  out?: boolean;
  onClose: () => void;
  onDone: (message: string) => unknown;
}) {
  const now = localDateTime(new Date().toISOString());
  return (
    <FormDialog
      title={`Enter a time for ${person.name}`}
      schema={z.object({
        kind: z.enum(["in", "out"]),
        happened_at: z.string().min(1, "Choose a day and time."),
        note: text(300),
      })}
      defaults={{
        kind: out ? "out" : "in",
        happened_at: day === today() ? now : `${day}T09:00`,
        note: "",
      }}
      save="Save time"
      onClose={onClose}
      onSave={async ({ happened_at, ...body }) => {
        await call(
          api.POST("/employees/{employeeId}/attendance-events", {
            params: { path: { employeeId: person.id } },
            body: { ...body, happened_at: new Date(happened_at).toISOString() },
          }),
        );
        await onDone(`The time for ${person.name} was saved, with your name.`);
      }}
    >
      {(form) => (
        <>
          <Select
            form={form}
            name="kind"
            label="What"
            options={[
              ["in", "They came"],
              ["out", "They left"],
            ]}
          />
          <Input form={form} name="happened_at" type="datetime-local" max={now} label="When" />
          <Input
            form={form}
            name="note"
            label="Why you enter it"
            hint="Such as: Phone was at home. They can read this."
          />
        </>
      )}
    </FormDialog>
  );
}
