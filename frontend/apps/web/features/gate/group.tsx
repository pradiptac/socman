"use client";

import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { z } from "zod";

import { FormDialog, Input, type Form } from "@/components/forms";
import { Badge, Button, Empty, Loaded, Notice, Panel, Section } from "@/components/ui";
import { toTime } from "@/features/visitors/schedule";
import { api, call, type CheckedCode, type DeskVisit, type WorkAtGate } from "@/lib/api/client";
import { optionalText } from "@/lib/forms";
import { formatDay } from "@/lib/format";
import { say, t } from "@/lib/language";

import { Who } from "./board";

export const ticked = z.array(z.string()).min(1, say("Tick at least one name."));
const coming = z.object({ people: ticked, registration: optionalText(20) });
const leaving = z.object({ people: ticked });

/** The names of a group, large enough for a thumb. */
export function Names<T extends { people: string[] }>({
  form,
  label,
  names,
}: {
  form: Form<T>;
  label: string;
  names: { id: string; name: string }[];
}) {
  // The names and the field are the same in every form that uses this.
  const { register, setValue, formState } = form as unknown as Form<{ people: string[] }>;
  const error = formState.errors.people?.message;
  return (
    <fieldset className="space-y-2">
      <legend className="text-lg font-medium">{label}</legend>
      <ul className="divide-y divide-border rounded-lg border border-border">
        {names.map((one) => (
          <li key={one.id}>
            <label className="flex min-h-12 items-center gap-3 px-3 text-lg">
              <input
                type="checkbox"
                value={one.id}
                className="size-6 shrink-0 accent-primary"
                {...register("people")}
              />
              <span className="break-words">{one.name}</span>
            </label>
          </li>
        ))}
      </ul>
      {names.length > 1 && (
        <Button
          onClick={() =>
            setValue(
              "people",
              names.map((one) => one.id),
              { shouldValidate: formState.isSubmitted },
            )
          }
        >
          {t("Tick all")}
        </Button>
      )}
      {error && (
        <p role="alert" className="text-sm font-medium text-destructive">
          {error}
        </p>
      )}
    </fieldset>
  );
}

/** Who showed something that opens the gate for a group: a code, or the work that the guard picked from the list. */
type Shown = { token: string } | { code: string } | { pass_id: string };

/** Some of a group come in or leave, and the guard ticks who. */
export function GroupDialog({
  gateId,
  shown,
  found,
  onClose,
  onDone,
}: {
  gateId: string;
  shown: Shown;
  found: CheckedCode;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const path = { gateId };
  const all = found.people ?? [];
  const expected = all.filter((one) => one.state === "expected");
  const inside = all.filter((one) => one.state === "inside");
  const mayEnter = !found.refused && expected.length > 0;
  const [leave, setLeave] = useState(!mayEnter);
  const out = leave && inside.length > 0;
  const about = (
    <>
      <p className="text-xl">
        <span className="font-semibold">{found.units}</span>
        {found.host_names && `, ${found.host_names}`}
      </p>
      {found.refused && <Notice tone="warning">{found.refused}</Notice>}
      {mayEnter && inside.length > 0 && (
        <div className="flex flex-wrap gap-3">
          <Button aria-pressed={!out} className={choice} onClick={() => setLeave(false)}>
            {t("They come in")}
          </Button>
          <Button aria-pressed={out} className={choice} onClick={() => setLeave(true)}>
            {t("They leave")}
          </Button>
        </div>
      )}
    </>
  );
  if (out) {
    return (
      <FormDialog
        key="out"
        title={found.name}
        schema={leaving}
        defaults={{ people: [] }}
        save={t("Record exit")}
        onClose={onClose}
        onSave={async ({ people }) => {
          await call(
            api.POST("/gates/{gateId}/exits", { params: { path }, body: { ...shown, people } }),
          );
          await onDone(left(people.length, found.name));
        }}
      >
        {(form) => (
          <>
            {about}
            <Names form={form} label={t("Who leaves?")} names={inside} />
          </>
        )}
      </FormDialog>
    );
  }
  return (
    <FormDialog
      key="in"
      title={found.name}
      schema={coming}
      defaults={{ people: [], registration: found.registration ?? "" }}
      save={t("Let in")}
      onClose={onClose}
      onSave={async ({ people, registration }, key) => {
        await call(
          api.POST("/gates/{gateId}/entries", {
            params: { path, header: { "Idempotency-Key": key } },
            body: { ...shown, people, registration },
          }),
        );
        await onDone(
          people.length === 1
            ? t("One person of “{name}” came in.", { name: found.name })
            : t("{count} people of “{name}” came in.", { count: people.length, name: found.name }),
        );
      }}
    >
      {(form) => (
        <>
          {about}
          {expected.length === 0 ? (
            <Notice>{t("There is no name on the list, so nobody can come in.")}</Notice>
          ) : (
            <>
              <Names form={form} label={t("Who has come?")} names={expected} />
              <Input
                form={form}
                name="registration"
                autoCapitalize="characters"
                label={t("Vehicle (optional)")}
              />
            </>
          )}
        </>
      )}
    </FormDialog>
  );
}

const choice = "aria-pressed:border-primary aria-pressed:bg-primary aria-pressed:text-white";

const left = (count: number, name: string) =>
  count === 1
    ? t("One person of “{name}” left.", { name })
    : t("{count} people of “{name}” left.", { count, name });

/** The exit of a visit that has names. */
export function GroupExit({
  gateId,
  visit,
  onClose,
  onDone,
}: {
  gateId: string;
  visit: DeskVisit;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  return (
    <FormDialog
      title={t("{visitor_name} leaves?", { visitor_name: visit.visitor_name })}
      schema={leaving}
      defaults={{ people: [] }}
      save={t("Record exit")}
      onClose={onClose}
      onSave={async ({ people }) => {
        await call(
          api.POST("/gates/{gateId}/exits", {
            params: { path: { gateId } },
            body: { visit_id: visit.id, people },
          }),
        );
        await onDone(left(people.length, visit.visitor_name));
      }}
    >
      {(form) => (
        <>
          <Who visit={visit} />
          <Names
            form={form}
            label={t("Who leaves?")}
            names={(visit.people ?? []).filter((one) => !one.left_at)}
          />
        </>
      )}
    </FormDialog>
  );
}

/** Renovation work that the office allowed for today, with the names of those who may come in. */
export function WorksHere({
  gateId,
  busy,
  onPick,
}: {
  gateId: string;
  busy: boolean;
  onPick: (work: WorkAtGate) => void;
}) {
  const works = useQuery({
    queryKey: ["gate-works", gateId],
    queryFn: async () =>
      (await call(api.GET("/gates/{gateId}/works", { params: { path: { gateId } } }))).data,
    staleTime: 0,
    refetchInterval: 60_000,
  });
  return (
    <Section title={t("Renovation work today")}>
      <Loaded query={works}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("The office has allowed no work for today.")}</Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((work) => (
                  <li
                    key={work.id}
                    className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3"
                  >
                    <div className="min-w-0">
                      <p className="text-lg font-semibold break-words">
                        {work.unit_code}, {work.title}
                      </p>
                      <p>
                        {[
                          work.company,
                          t("{from} to {until}", {
                            from: toTime(work.from_minute),
                            until: toTime(work.until_minute),
                          }),
                          t("until {day}", { day: formatDay(work.last_day) }),
                        ]
                          .filter(Boolean)
                          .join(", ")}
                      </p>
                      <p className="break-words">
                        {work.people.map((one) => one.name).join(", ") ||
                          t("No worker is named yet.")}
                      </p>
                      {!work.open_now && <Badge attention>{t("Not at this time")}</Badge>}
                    </div>
                    <Button busy={busy} onClick={() => onPick(work)}>
                      {t("In or out")}
                      <span className="sr-only">
                        : {work.unit_code}, {work.title}
                      </span>
                    </Button>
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
