"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { z } from "zod";

import { ActionDialog, Checks, Done, FormDialog, Input } from "@/components/forms";
import { Button, Empty, Loaded, PageHeader, Panel } from "@/components/ui";
import {
  api,
  call,
  type EmployeeListItem,
  type StaffShift,
  type Workplace,
} from "@/lib/api/client";
import { optionalText } from "@/lib/forms";
import { formatDay, localDateTime, today } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { usePeople, useWorkplaces } from "./data";
import { InWorkplace } from "./frame";
import { atClock, formatWeekday, mondayOf, plusDays } from "./words";

type Open = { name: "plan" } | { name: "cancel"; shift: StaffShift };

export function Roster() {
  const { may } = useWorkplaces();
  const [monday, setMonday] = useState(() => mondayOf(today()));
  const { open, done, show, close, finish } = useDialogs<Open>();
  const plans = may("roster.manage");
  const week = Array.from({ length: 7 }, (_, i) => plusDays(monday, i));
  return (
    <InWorkplace title={t("Roster")}>
      {(place) => (
        <>
          <PageHeader
            title={t("Roster")}
            intro={t("{monday} to {value}", {
              monday: formatDay(monday),
              value: formatDay(week[6]!),
            })}
            action={
              <div className="flex flex-wrap gap-3">
                <Button onClick={() => setMonday(plusDays(monday, -7))}>{t("Week before")}</Button>
                {monday !== mondayOf(today()) && (
                  <Button onClick={() => setMonday(mondayOf(today()))}>{t("This week")}</Button>
                )}
                <Button onClick={() => setMonday(plusDays(monday, 7))}>{t("Week after")}</Button>
                {plans && (
                  <Button variant="primary" onClick={() => show({ name: "plan" })}>
                    <Plus aria-hidden />
                    {t("Plan shifts")}
                  </Button>
                )}
              </div>
            }
          />
          <Done message={done} />
          <Week
            place={place}
            week={week}
            onPick={plans ? (shift) => show({ name: "cancel", shift }) : undefined}
          />
          {open?.name === "plan" && (
            <Plan place={place} week={week} onClose={close} onDone={finish} />
          )}
          {open?.name === "cancel" && (
            <ActionDialog
              title={t("Take out this shift?")}
              confirm={t("Take out")}
              onClose={close}
              onSave={async () => {
                await call(
                  api.POST("/staff-shifts/{shiftId}/cancel", {
                    params: { path: { shiftId: open.shift.id } },
                  }),
                );
                await finish(
                  t("The shift was taken out. {employee_name} was told.", {
                    employee_name: open.shift.employee_name,
                  }),
                );
              }}
            >
              <p>
                {open.shift.employee_name}, {formatWeekday(dayOf(open.shift))}, {hours(open.shift)}.
              </p>
            </ActionDialog>
          )}
        </>
      )}
    </InWorkplace>
  );
}

const dayOf = (shift: StaffShift) => localDateTime(shift.starts_at).slice(0, 10);
const hours = (shift: StaffShift) =>
  t("{value} to {value2}", { value: atClock(shift.starts_at), value2: atClock(shift.ends_at) });

/** A row for each person and a column for each day. On a phone the days stand below each name. */
function Week({
  place,
  week,
  onPick,
}: {
  place: Workplace;
  week: string[];
  onPick?: (shift: StaffShift) => void;
}) {
  const { societyId } = useCurrent();
  const [from, until] = [week[0]!, week[6]!];
  const people = usePeople(place.club_id);
  const shifts = useQuery({
    queryKey: ["staff-shifts", societyId, place.club_id, from],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/staff-shifts", {
            params: {
              path: { societyId },
              query: { club_id: place.club_id ?? undefined, from, until },
            },
          }),
        )
      ).data,
  });
  return (
    <Loaded query={people}>
      {(everyone) => (
        <Loaded query={shifts}>
          {(rows) => {
            // Someone who has left meanwhile can still have worked in an earlier week.
            const others = rows
              .filter((shift) => !everyone.some((person) => person.id === shift.employee_id))
              .map((shift) => ({
                id: shift.employee_id,
                name: shift.employee_name,
                job_title: shift.job_title,
              }));
            const names = [
              ...everyone,
              ...new Map(others.map((person) => [person.id, person])).values(),
            ];
            if (names.length === 0) {
              return (
                <Panel>
                  <Empty>{t("Nobody works here yet.")}</Empty>
                </Panel>
              );
            }
            return (
              <Panel>
                <table className="table sm:table-fixed [&_td]:sm:px-2 [&_th]:sm:px-2">
                  <thead>
                    <tr>
                      <th scope="col" className="sm:w-[19%]">
                        {t("Name")}
                      </th>
                      {week.map((day) => (
                        <th
                          key={day}
                          scope="col"
                          className={day === today() ? "font-semibold text-foreground!" : ""}
                        >
                          {formatWeekday(day)}
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {names.map((person) => (
                      <Person
                        key={person.id}
                        person={person}
                        week={week}
                        shifts={rows.filter((shift) => shift.employee_id === person.id)}
                        onPick={onPick}
                      />
                    ))}
                  </tbody>
                </table>
              </Panel>
            );
          }}
        </Loaded>
      )}
    </Loaded>
  );
}

function Person({
  person,
  week,
  shifts,
  onPick,
}: {
  person: Pick<EmployeeListItem, "id" | "name" | "job_title">;
  week: string[];
  shifts: StaffShift[];
  onPick?: (shift: StaffShift) => void;
}) {
  return (
    <tr>
      <td>
        <span className="font-medium">{person.name}</span>
        <span className="block text-sm text-muted-foreground">{person.job_title}</span>
        {shifts.length === 0 && (
          <span className="block text-sm sm:hidden">{t("No shift this week")}</span>
        )}
      </td>
      {week.map((day) => {
        const here = shifts.filter((shift) => dayOf(shift) === day);
        return (
          <td
            key={day}
            data-label={formatWeekday(day)}
            className={here.length === 0 ? "max-sm:hidden" : ""}
          >
            {here.length === 0 && <span className="sr-only">{t("No shift")}</span>}
            {here.map((shift) => (
              <div key={shift.id} className="mb-1 rounded bg-muted px-2 py-1 text-sm">
                <span className="tabular-nums">{hours(shift)}</span>
                {shift.place && <span className="block">{shift.place}</span>}
                {onPick && shift.starts_at > new Date().toISOString() && (
                  <Button
                    variant="quiet"
                    className="min-h-6! text-sm"
                    onClick={() => onPick(shift)}
                  >
                    {t("Take out")}
                    <span className="sr-only">
                      {" "}
                      {person.name}, {formatWeekday(day)}
                    </span>
                  </Button>
                )}
              </div>
            ))}
          </td>
        );
      })}
    </tr>
  );
}

function Plan({
  place,
  week,
  onClose,
  onDone,
}: {
  place: Workplace;
  week: string[];
  onClose: () => void;
  onDone: (message: string) => unknown;
}) {
  const { societyId } = useCurrent();
  const people = usePeople(place.club_id);
  if (!people.data) return null;
  const days = week.filter((day) => day >= today());
  const time = z.string().regex(/^\d{2}:\d{2}$/, t("Choose a time."));
  return (
    <FormDialog
      title={t("Plan shifts")}
      schema={z.object({
        employee_ids: z.array(z.string()).min(1, t("Choose who works.")),
        days: z.array(z.string()).min(1, t("Choose at least one day.")),
        starts: time,
        ends: time,
        place: optionalText(80),
      })}
      defaults={{ employee_ids: [], days: [], starts: "09:00", ends: "17:00", place: "" }}
      save={t("Plan shifts")}
      onClose={onClose}
      onSave={async (body) => {
        const { data } = await call(
          api.POST("/societies/{societyId}/staff-shifts", {
            params: { path: { societyId } },
            body: { ...body, club_id: place.club_id },
          }),
        );
        await onDone(
          data.shifts === 1
            ? t("1 shift was planned.")
            : t("{shifts} shifts were planned.", { shifts: data.shifts }),
        );
      }}
    >
      {(form) => (
        <>
          <Checks
            form={form}
            name="employee_ids"
            label={t("Who")}
            options={people.data.map((person) => [person.id, person.name])}
          />
          <Checks
            form={form}
            name="days"
            label={t("Days")}
            hint={days.length === 0 ? t("This week is over. Go to a later one first.") : undefined}
            options={days.map((day) => [day, formatWeekday(day)])}
          />
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Input form={form} name="starts" type="time" label={t("From")} />
            <Input
              form={form}
              name="ends"
              type="time"
              label={t("To")}
              hint={t("An earlier time means the next morning.")}
            />
          </div>
          <Input form={form} name="place" label={t("Where (optional)")} />
        </>
      )}
    </FormDialog>
  );
}
