"use client";

import { daysOf } from "@/features/visitors/schedule";
import { useQuery } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { Checks, Done, FormDialog, Input, Select, TextArea } from "@/components/forms";
import { Badge, Button, Empty, Loaded, LoadMore, Notice, PageHeader, Panel } from "@/components/ui";
import { UnitPicker, type PickedUnit } from "@/features/finance/unit-picker";
import { unitChoices, useMyRecord } from "@/features/residents/use-my-record";
import { toMinutes, toTime, weekdays } from "@/features/visitors/schedule";
import { api, call, type Work } from "@/lib/api/client";
import { chosen, day, optionalText, text } from "@/lib/forms";
import { today } from "@/lib/format";
import { say, t } from "@/lib/language";
import { onlyResident } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";
import { usePages } from "@/lib/use-pages";

import { nameList } from "./names";
import { hoursWords, workStatus } from "./words";

export function useWorkHours() {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["work-hours", societyId],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/work-hours", { params: { path: { societyId } } }),
        )
      ).data.hours,
  });
}

/** A resident sees the work of their own home, and the office that of all. */
export function Works() {
  const { societyId, me, may } = useCurrent();
  const office = may("security.work.manage");
  const all = !onlyResident(me);
  const [open, setOpen] = useState(false);
  const { open: dialog, done, show, close, finish } = useDialogs<{ name: "ask" | "hours" }>();
  const hours = useWorkHours();
  const works = usePages(["works", societyId, open], (cursor) =>
    call(
      api.GET("/societies/{societyId}/works", {
        params: { path: { societyId }, query: { cursor, open } },
      }),
    ),
  );
  return (
    <>
      <PageHeader
        title={t("Renovation work")}
        intro={
          all
            ? t(
                "What homes want to have done, when, and who comes for it. The guard lets in only those whom the office allowed.",
              )
            : t(
                "Tell the office what you want to have done in your home. Once it is allowed, the guard lets your workers in.",
              )
        }
        action={
          <div className="flex flex-wrap gap-3">
            {office && hours.data !== undefined && (
              <Button onClick={() => show({ name: "hours" })}>{t("Hours for work")}</Button>
            )}
            {may("security.work.request") && (
              <Button variant="primary" onClick={() => show({ name: "ask" })}>
                <Plus aria-hidden />
                {t("Enter work")}
              </Button>
            )}
          </div>
        }
      />
      <Done message={done} />
      {hours.data !== undefined && (
        <div className="mb-6">
          <Notice tone={hours.data || !office ? "info" : "warning"}>
            {hours.data
              ? t("Work is allowed at these times: {hours}.", { hours: hoursWords(hours.data) })
              : office
                ? t(
                    "Set the hours for work first. Until then no work can be allowed. Your rules and the law of your state say which hours are right.",
                  )
                : t("The office has not set the hours for work yet.")}
          </Notice>
        </div>
      )}
      {all && (
        <label className="mb-4 flex min-h-11 w-fit items-center gap-3">
          <input
            type="checkbox"
            className="size-5 accent-primary"
            checked={open}
            onChange={(event) => setOpen(event.target.checked)}
          />
          {t("Only what waits or is going on")}
        </label>
      )}
      <Loaded query={works}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{open ? t("Nothing waits or is going on.") : t("No work is entered.")}</Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((row) => {
                  const [words, waits] = workStatus[row.status];
                  return (
                    <li key={row.id} className="px-4 py-3">
                      <p className="flex flex-wrap items-center gap-x-3 gap-y-1">
                        <Link href={`/works/${row.id}`} className="link font-semibold">
                          {row.title}
                          <span className="sr-only">, {row.unit_code}</span>
                        </Link>
                        <Badge attention={waits}>{words}</Badge>
                      </p>
                      <p className="text-sm text-muted-foreground">
                        {[
                          row.unit_code,
                          row.company,
                          daysOf(row),
                          row.worker_count === 1
                            ? t("1 worker")
                            : t("{count} workers", { count: row.worker_count }),
                        ]
                          .filter(Boolean)
                          .join(", ")}
                      </p>
                    </li>
                  );
                })}
              </ul>
            )}
            <LoadMore query={works} />
          </Panel>
        )}
      </Loaded>
      {dialog?.name === "ask" && <Enter office={office} onClose={close} />}
      {dialog?.name === "hours" && (
        <SetHours
          hours={hours.data ?? null}
          onClose={close}
          onDone={() =>
            finish(t("The hours were saved. They also count for work that is going on."))
          }
        />
      )}
    </>
  );
}

const workForm = z
  .object({
    unit_id: chosen(say("Choose a unit.")),
    title: text(120),
    details: optionalText(2000),
    company: optionalText(120),
    first_day: day,
    last_day: day,
    workers: nameList(30),
  })
  .refine((v) => !v.first_day || !v.last_day || v.last_day >= v.first_day, {
    path: ["last_day"],
    error: () => t("Choose a day that is not before the first."),
  });

function Enter({ office, onClose }: { office: boolean; onClose: () => void }) {
  const openNew = useOpenNew();
  const mine = useMyRecord();
  const [unit, setUnit] = useState<PickedUnit | null>(null);
  const homes = unitChoices(mine.data?.units ?? []);
  if (!office && mine.isPending) return null;
  return (
    <FormDialog
      title={t("Enter work")}
      schema={workForm}
      defaults={{
        unit_id: !office && homes.length === 1 ? homes[0]![0] : "",
        title: "",
        details: "",
        company: "",
        first_day: "",
        last_day: "",
        workers: "",
      }}
      save={t("Ask the office")}
      onClose={onClose}
      onSave={async ({ unit_id, ...body }, key) => {
        const { data } = await call(
          api.POST("/units/{unitId}/works", {
            params: { path: { unitId: unit_id }, header: { "Idempotency-Key": key } },
            body,
          }),
        );
        openNew(`/works/${data.id}`);
      }}
    >
      {(form) => (
        <>
          {office ? (
            <UnitPicker
              error={form.formState.errors.unit_id?.message}
              value={unit}
              onChange={(next) => {
                setUnit(next);
                form.setValue("unit_id", next?.id ?? "", { shouldValidate: !!next });
              }}
            />
          ) : (
            homes.length !== 1 && (
              <Select
                form={form}
                name="unit_id"
                label={t("Unit")}
                empty={t("Choose a unit")}
                options={homes}
              />
            )
          )}
          <Input
            form={form}
            name="title"
            label={t("What is done")}
            hint={t("Such as new tiles in the bathroom.")}
          />
          <TextArea
            form={form}
            name="details"
            label={t("What the office should know (optional)")}
            hint={t("For example walls or pipes that change, noise, and where rubble goes.")}
            rows={3}
          />
          <Input form={form} name="company" label={t("Company (optional)")} />
          <div className="grid gap-4 sm:grid-cols-2">
            <Input form={form} name="first_day" type="date" min={today()} label={t("First day")} />
            <Input
              form={form}
              name="last_day"
              type="date"
              min={form.watch("first_day") || today()}
              label={t("Last day")}
            />
          </div>
          <WorkersField form={form} />
        </>
      )}
    </FormDialog>
  );
}

export function WorkersField<T extends { workers: string }>({
  form,
}: {
  form: Parameters<typeof TextArea<T>>[0]["form"];
}) {
  return (
    <TextArea
      form={form}
      name={"workers" as Parameters<typeof TextArea<T>>[0]["name"]}
      label={t("Names of the workers")}
      hint={t(
        "One name on each line. You can add and change them later. Only the names, no numbers of identity cards.",
      )}
      rows={4}
    />
  );
}

const hoursForm = z
  .object({
    from: z.string().min(1, say("Choose a time.")),
    until: z.string().min(1, say("Choose a time.")),
    weekdays: z.array(z.string()).min(1, say("Choose at least one day.")),
  })
  .refine((v) => !v.from || !v.until || v.until > v.from, {
    path: ["until"],
    error: () => t("Choose a time after the start."),
  });

function SetHours({
  hours,
  onClose,
  onDone,
}: {
  hours: Work["hours"];
  onClose: () => void;
  onDone: () => Promise<unknown>;
}) {
  const { societyId } = useCurrent();
  return (
    <FormDialog
      title={t("Hours for work")}
      schema={hoursForm}
      defaults={{
        from: hours ? toTime(hours.from_minute) : "",
        until: hours ? toTime(hours.until_minute).replace("24:00", "23:59") : "",
        weekdays: hours?.weekdays.map(String) ?? [],
      }}
      save={t("Save")}
      onClose={onClose}
      onSave={async ({ from, until, weekdays }) => {
        await call(
          api.PUT("/societies/{societyId}/work-hours", {
            params: { path: { societyId } },
            body: {
              from_minute: toMinutes(from),
              until_minute: until === "23:59" ? 1440 : toMinutes(until),
              weekdays: weekdays.map(Number),
            },
          }),
        );
        await onDone();
      }}
    >
      {(form) => (
        <>
          <p>
            {t(
              "Workers come in only at these times. They go for every home, also for work that is allowed already. Whoever is inside can always leave.",
            )}
          </p>
          <div className="grid gap-4 sm:grid-cols-2">
            <Input form={form} name="from" type="time" label={t("From this time")} />
            <Input form={form} name="until" type="time" label={t("Until this time")} />
          </div>
          <Checks
            form={form}
            name="weekdays"
            label={t("On these days")}
            options={weekdays.map(({ number, name }) => [String(number), name])}
          />
        </>
      )}
    </FormDialog>
  );
}
