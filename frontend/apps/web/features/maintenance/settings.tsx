"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { ActionDialog, Checks, Done, FormDialog, Input, Select } from "@/components/forms";
import { Badge, Button, Empty, Loaded, PageHeader, Panel, Section } from "@/components/ui";
import { toMinutes, toTime, weekdays } from "@/features/visitors/schedule";
import {
  api,
  call,
  type Deadlines,
  type MaintenanceSettings,
  type TicketCategory,
  type WorkerSkills,
} from "@/lib/api/client";
import { day, text } from "@/lib/forms";
import { formatDay } from "@/lib/format";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { categoryChoices, useCategories } from "./settings-data";
import { MaintenanceTabs } from "./tabs";
import { useTeams } from "./teams";
import { howBad, priorities, targetWords } from "./words";

type Open =
  | { name: "kind"; category?: TicketCategory }
  | { name: "detail"; category: TicketCategory; detail?: TicketCategory["subcategories"][0] }
  | { name: "hours" | "holiday" | "assign"; settings: MaintenanceSettings }
  | {
      name: "unholiday";
      settings: MaintenanceSettings;
      holiday: MaintenanceSettings["holidays"][0];
    }
  | { name: "skills"; worker: WorkerSkills }
  | { name: "deadlines"; settings: MaintenanceSettings; policy: Deadlines };

/** Emergencies come first here, as the most important promise. */
const order: Deadlines["priority"][] = ["emergency", "urgent", "normal"];

export function Settings() {
  const { may, societyId } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<Open>();
  const categories = useCategories();
  const settings = useQuery({
    queryKey: ["maintenance-settings", societyId],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/maintenance-settings", {
            params: { path: { societyId } },
          }),
        )
      ).data,
  });
  const manages = may("maintenance.settings.manage");
  const save = (next: MaintenanceSettings) =>
    call(
      api.PUT("/societies/{societyId}/maintenance-settings", {
        params: { path: { societyId } },
        body: next,
      }),
    );
  return (
    <>
      <MaintenanceTabs />
      <PageHeader
        title={t("Maintenance settings")}
        intro={t(
          "What residents can ask for, which team gets it, and how soon it has to be answered and solved.",
        )}
      />
      <Done message={done} />
      <div className="space-y-10">
        <Section
          title={t("Kinds of requests")}
          action={
            manages && (
              <Button onClick={() => show({ name: "kind" })}>
                <Plus aria-hidden />
                {t("Add a kind")}
              </Button>
            )
          }
        >
          <Loaded query={categories}>
            {(rows) => (
              <Panel>
                {rows.length === 0 ? (
                  <Empty>
                    {t("There is no kind yet. Residents cannot send a request until there is one.")}
                  </Empty>
                ) : (
                  <table className="table">
                    <thead>
                      <tr>
                        <th scope="col">{t("Kind")}</th>
                        <th scope="col">{t("Team")}</th>
                        <th scope="col">
                          <span className="sr-only">{t("Actions")}</span>
                        </th>
                      </tr>
                    </thead>
                    <tbody>
                      {rows.map((category) => (
                        <tr key={category.id}>
                          <td className="font-semibold">
                            {category.name}{" "}
                            {category.status === "closed" && (
                              <Badge>{t("No longer offered")}</Badge>
                            )}
                            {category.subcategories.length > 0 && (
                              <ul className="mt-1 flex flex-wrap gap-x-4 font-normal">
                                {category.subcategories.map((detail) => (
                                  <li key={detail.id} className="flex items-center gap-2">
                                    {manages ? (
                                      <Button
                                        variant="quiet"
                                        onClick={() => show({ name: "detail", category, detail })}
                                      >
                                        {detail.name}
                                        <span className="sr-only">
                                          {" "}
                                          {t("of {name}, edit", { name: category.name })}
                                        </span>
                                      </Button>
                                    ) : (
                                      detail.name
                                    )}
                                    {detail.status === "closed" && (
                                      <Badge>{t("Not offered")}</Badge>
                                    )}
                                  </li>
                                ))}
                              </ul>
                            )}
                          </td>
                          <td data-label={t("Team")}>
                            {category.department_name ?? t("The maintenance manager")}
                          </td>
                          <td className="sm:text-right">
                            {manages && (
                              <div className="flex flex-wrap gap-x-4 sm:justify-end">
                                {category.status === "active" && (
                                  <Button
                                    variant="quiet"
                                    onClick={() => show({ name: "detail", category })}
                                  >
                                    {t("Add a detail")}
                                    <span className="sr-only">
                                      {" "}
                                      {t("to {name}", { name: category.name })}
                                    </span>
                                  </Button>
                                )}
                                <Button
                                  variant="quiet"
                                  onClick={() => show({ name: "kind", category })}
                                >
                                  {t("Edit")}
                                  <span className="sr-only"> {category.name}</span>
                                </Button>
                              </div>
                            )}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </Panel>
            )}
          </Loaded>
        </Section>
        <Loaded query={settings}>
          {(current) => (
            <>
              <Section title={t("Deadlines")}>
                <Panel>
                  <table className="table">
                    <thead>
                      <tr>
                        <th scope="col">{t("Priority")}</th>
                        <th scope="col">{t("First reply within")}</th>
                        <th scope="col">{t("Solved within")}</th>
                        <th scope="col">{t("The manager hears of it")}</th>
                        <th scope="col">{t("The committee hears of it")}</th>
                        <th scope="col">{t("What counts")}</th>
                        <th scope="col">
                          <span className="sr-only">{t("Actions")}</span>
                        </th>
                      </tr>
                    </thead>
                    <tbody>
                      {order.map((priority) => {
                        const policy = current.policies.find((row) => row.priority === priority)!;
                        return (
                          <tr key={priority}>
                            <td className="font-semibold">{priorities[priority]}</td>
                            <td data-label={t("First reply within")}>
                              {targetWords(policy.reply)}
                            </td>
                            <td data-label={t("Solved within")}>{targetWords(policy.resolve)}</td>
                            <td data-label={t("The manager hears of it")}>
                              {t("{value} late", { value: targetWords(policy.manager) })}
                            </td>
                            <td data-label={t("The committee hears of it")}>
                              {t("{value} late", { value: targetWords(policy.committee) })}
                            </td>
                            <td data-label={t("Counts")}>
                              {policy.around_the_clock ? t("Day and night") : t("Working time")}
                            </td>
                            <td className="sm:text-right">
                              {manages && (
                                <Button
                                  variant="quiet"
                                  onClick={() =>
                                    show({ name: "deadlines", settings: current, policy })
                                  }
                                >
                                  {t("Change")}
                                  <span className="sr-only">
                                    {" "}
                                    {t("deadlines for {value} requests", {
                                      value: priorities[priority].toLowerCase(),
                                    })}
                                  </span>
                                </Button>
                              )}
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </Panel>
                <p className="mt-2 text-sm text-muted-foreground">
                  {t(
                    "The team hears at once when a deadline passes. The committee hears only of requests that are not solved. Changes count for new requests. Those that are open keep their deadlines.",
                  )}
                </p>
              </Section>
              <Section
                title={t("Who gets a new request")}
                action={
                  manages && (
                    <Button onClick={() => show({ name: "assign", settings: current })}>
                      {current.auto_assign ? t("Give out by hand") : t("Give out automatically")}
                    </Button>
                  )
                }
              >
                <Panel className="px-4 py-3">
                  <p>
                    {current.auto_assign
                      ? t(
                          "The person of the team with the least open work gets it by itself. Whoever is on leave gets nothing.",
                        )
                      : t("It waits until someone of the team gives it out.")}
                  </p>
                </Panel>
              </Section>
              <Section
                title={t("Working time")}
                action={
                  manages && (
                    <Button onClick={() => show({ name: "hours", settings: current })}>
                      {t("Change working time")}
                    </Button>
                  )
                }
              >
                <Panel className="px-4 py-3">
                  <p className="font-medium">
                    {current.weekdays.map((number) => weekdays[number - 1]!.name).join(", ")}
                  </p>
                  <p>
                    {t("{value} to {value2}", {
                      value: toTime(current.from_minute),
                      value2: toTime(current.until_minute),
                    })}
                  </p>
                </Panel>
              </Section>
              {manages && <Skills onChange={(worker) => show({ name: "skills", worker })} />}
              <Section
                title={t("Holidays")}
                action={
                  manages && (
                    <Button onClick={() => show({ name: "holiday", settings: current })}>
                      <Plus aria-hidden />
                      {t("Add a holiday")}
                    </Button>
                  )
                }
              >
                <Panel>
                  {current.holidays.length === 0 ? (
                    <Empty>
                      {t(
                        "No holidays are entered. Without them, those days count as working time.",
                      )}
                    </Empty>
                  ) : (
                    <ul className="divide-y divide-border">
                      {current.holidays.map((holiday) => (
                        <li
                          key={holiday.day}
                          className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-1"
                        >
                          <span>
                            <span className="font-medium">{holiday.name}</span>,{" "}
                            {formatDay(holiday.day)}
                          </span>
                          {manages && (
                            <Button
                              variant="quiet"
                              onClick={() =>
                                show({ name: "unholiday", settings: current, holiday })
                              }
                            >
                              {t("Remove")}
                              <span className="sr-only"> {holiday.name}</span>
                            </Button>
                          )}
                        </li>
                      ))}
                    </ul>
                  )}
                </Panel>
              </Section>
            </>
          )}
        </Loaded>
      </div>

      {open?.name === "kind" && <Kind category={open.category} onClose={close} onDone={finish} />}
      {open?.name === "detail" && <Detail {...open} onClose={close} onDone={finish} />}
      {open?.name === "hours" && (
        <FormDialog
          title={t("Change working time")}
          schema={hoursForm}
          defaults={{
            weekdays: open.settings.weekdays.map(String),
            from: toTime(open.settings.from_minute),
            until: toTime(open.settings.until_minute),
          }}
          save={t("Save changes")}
          onClose={close}
          onSave={async (values) => {
            await save({
              ...open.settings,
              weekdays: values.weekdays.map(Number),
              from_minute: toMinutes(values.from),
              // Midnight at the end of the day.
              until_minute: toMinutes(values.until) || 1440,
            });
            await finish(t("The working time was changed. It counts for new requests."));
          }}
        >
          {(form) => (
            <>
              <fieldset>
                <legend className="font-medium">{t("Days on which someone works")}</legend>
                <div className="mt-1 flex flex-wrap gap-x-5 gap-y-1">
                  {weekdays.map(({ number, name }) => (
                    <label key={number} className="flex min-h-8 items-center gap-2">
                      <input
                        type="checkbox"
                        value={String(number)}
                        className="size-5 accent-primary"
                        {...form.register("weekdays")}
                      />
                      {name}
                    </label>
                  ))}
                </div>
                {form.getFieldState("weekdays", form.formState).error && (
                  <p role="alert" className="text-sm font-medium text-destructive">
                    {t("Choose at least one day.")}
                  </p>
                )}
              </fieldset>
              <div className="grid gap-4 sm:grid-cols-2">
                <Input form={form} name="from" type="time" label={t("From")} />
                <Input form={form} name="until" type="time" label={t("Until")} />
              </div>
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "holiday" && (
        <FormDialog
          title={t("Add a holiday")}
          schema={holidayForm}
          defaults={{ day: "", name: "" }}
          save={t("Add holiday")}
          onClose={close}
          onSave={async (holiday) => {
            await save({ ...open.settings, holidays: [...open.settings.holidays, holiday] });
            await finish(t("{name} was added.", { name: holiday.name }));
          }}
        >
          {(form) => (
            <>
              <Input form={form} name="day" type="date" label={t("Day")} />
              <Input form={form} name="name" label={t("Name")} hint={t("Such as Republic Day.")} />
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "unholiday" && (
        <ActionDialog
          title={t("Remove {name}?", { name: open.holiday.name })}
          confirm={t("Remove holiday")}
          onClose={close}
          onSave={async () => {
            await save({
              ...open.settings,
              holidays: open.settings.holidays.filter((row) => row.day !== open.holiday.day),
            });
            await finish(t("{name} was removed.", { name: open.holiday.name }));
          }}
        >
          <p>
            {t("{day} then counts as a working day for new requests.", {
              day: formatDay(open.holiday.day),
            })}
          </p>
        </ActionDialog>
      )}
      {open?.name === "assign" && (
        <ActionDialog
          title={
            open.settings.auto_assign
              ? t("Give out requests by hand?")
              : t("Give out requests automatically?")
          }
          confirm={open.settings.auto_assign ? t("Give out by hand") : t("Give out automatically")}
          tone="primary"
          onClose={close}
          onSave={async () => {
            await save({ ...open.settings, auto_assign: !open.settings.auto_assign });
            await finish(t("The change counts for new requests."));
          }}
        >
          <p>
            {open.settings.auto_assign
              ? t("New requests then wait until a supervisor chooses who does them.")
              : t(
                  "New requests then go to somebody of the team who knows the work and is on duty, or else to whoever has the least open work. A supervisor can still give them to someone else.",
                )}
          </p>
        </ActionDialog>
      )}
      {open?.name === "skills" && categories.data && (
        <FormDialog
          title={t("What {name} knows", { name: open.worker.name })}
          schema={z.object({ category_ids: z.array(z.string()) })}
          defaults={{ category_ids: open.worker.category_ids }}
          save={t("Save changes")}
          onClose={close}
          onSave={async (body) => {
            await call(
              api.PUT("/societies/{societyId}/maintenance-skills", {
                params: { path: { societyId } },
                body: { user_id: open.worker.user_id, ...body },
              }),
            );
            await finish(t("The change counts for new requests."));
          }}
        >
          {(form) => (
            <Checks
              form={form}
              name="category_ids"
              label={t("Kinds of work")}
              options={categoryChoices(categories.data)}
            />
          )}
        </FormDialog>
      )}
      {open?.name === "deadlines" && (
        <FormDialog
          title={t("Deadlines: {value}", { value: priorities[open.policy.priority].toLowerCase() })}
          schema={deadlineForm}
          defaults={{
            reply: String(open.policy.reply.amount),
            reply_unit: open.policy.reply.unit,
            resolve: String(open.policy.resolve.amount),
            resolve_unit: open.policy.resolve.unit,
            manager: String(open.policy.manager.amount),
            manager_unit: open.policy.manager.unit,
            committee: String(open.policy.committee.amount),
            committee_unit: open.policy.committee.unit,
            counts: open.policy.around_the_clock ? "always" : "working",
          }}
          save={t("Save changes")}
          onClose={close}
          onSave={async (values) => {
            const policy: Deadlines = {
              priority: open.policy.priority,
              around_the_clock: values.counts === "always",
              reply: { amount: values.reply, unit: values.reply_unit },
              resolve: { amount: values.resolve, unit: values.resolve_unit },
              manager: { amount: values.manager, unit: values.manager_unit },
              committee: { amount: values.committee, unit: values.committee_unit },
            };
            await save({
              ...open.settings,
              policies: open.settings.policies.map((row) =>
                row.priority === policy.priority ? policy : row,
              ),
            });
            await finish(t("The deadlines were changed. They count for new requests."));
          }}
        >
          {(form) => (
            <>
              <p className="text-muted-foreground">
                {t("Residents choose it with the words “{priority}”.", {
                  priority: howBad[open.policy.priority],
                })}
              </p>
              <div className="grid grid-cols-2 items-end gap-4">
                <Input
                  form={form}
                  name="reply"
                  inputMode="numeric"
                  label={t("First reply within")}
                />
                <Select
                  form={form}
                  name="reply_unit"
                  label={t("Hours or days")}
                  options={timeUnits}
                />
                <Input form={form} name="resolve" inputMode="numeric" label={t("Solved within")} />
                <Select
                  form={form}
                  name="resolve_unit"
                  label={t("Hours or days to solve it")}
                  options={timeUnits}
                />
                <Input
                  form={form}
                  name="manager"
                  inputMode="numeric"
                  label={t("The manager hears of it when late by")}
                />
                <Select
                  form={form}
                  name="manager_unit"
                  label={t("Hours or days until the manager hears")}
                  options={timeUnits}
                />
                <Input
                  form={form}
                  name="committee"
                  inputMode="numeric"
                  label={t("The committee hears of it when late by")}
                />
                <Select
                  form={form}
                  name="committee_unit"
                  label={t("Hours or days until the committee hears")}
                  options={timeUnits}
                />
              </div>
              <Select
                form={form}
                name="counts"
                label={t("What counts")}
                options={[
                  ["working", t("Only working time")],
                  ["always", t("Nights, free days and holidays too")],
                ]}
              />
            </>
          )}
        </FormDialog>
      )}
    </>
  );
}

/** Who knows which kinds of work. New requests go to them first. */
function Skills({ onChange }: { onChange: (worker: WorkerSkills) => void }) {
  const { societyId } = useCurrent();
  const categories = useCategories();
  const skills = useQuery({
    queryKey: ["maintenance-skills", societyId],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/maintenance-skills", { params: { path: { societyId } } }),
        )
      ).data,
  });
  const nameOf = (id: string) => categories.data?.find((category) => category.id === id)?.name;
  return (
    <Section title={t("Who knows what")}>
      <p className="mb-4 text-muted-foreground">
        {t(
          "A new request goes first to somebody who knows the work and is on duty now. If nobody fits, it goes to whoever has the least open work. Who is on duty comes from the shifts under “Staff”.",
        )}
      </p>
      <Loaded query={skills}>
        {(workers) => (
          <Panel>
            {workers.length === 0 && (
              <Empty>{t("Nobody is in a team yet. Add people under “Teams” first.")}</Empty>
            )}
            <ul className="divide-y divide-border">
              {workers.map((worker) => (
                <li
                  key={worker.user_id}
                  className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-2"
                >
                  <p>
                    <span className="font-medium">{worker.name}</span>
                    <span className="block text-sm text-muted-foreground">
                      {worker.category_ids.map(nameOf).filter(Boolean).join(", ") ||
                        t("Nothing is entered")}
                    </span>
                  </p>
                  <Button variant="quiet" onClick={() => onChange(worker)}>
                    {t("Change")}
                    <span className="sr-only">
                      {" "}
                      {t("what {name} knows", { name: worker.name })}
                    </span>
                  </Button>
                </li>
              ))}
            </ul>
          </Panel>
        )}
      </Loaded>
    </Section>
  );
}

const timeUnits: ["hours" | "days", string][] = [
  ["hours", "hours"],
  ["days", "days"],
];
const amount = z
  .string()
  .trim()
  .regex(/^\d+$/, say("Enter a number from 1 to 365."))
  .transform(Number)
  .refine((value) => value >= 1 && value <= 365, say("Enter a number from 1 to 365."));
const deadlineForm = z.object({
  reply: amount,
  reply_unit: z.enum(["hours", "days"]),
  resolve: amount,
  resolve_unit: z.enum(["hours", "days"]),
  manager: amount,
  manager_unit: z.enum(["hours", "days"]),
  committee: amount,
  committee_unit: z.enum(["hours", "days"]),
  counts: z.enum(["working", "always"]),
});

const time = z.string().min(1, say("Enter a time."));
const hoursForm = z
  .object({ weekdays: z.array(z.string()).min(1), from: time, until: time })
  .refine((values) => (toMinutes(values.until) || 1440) > toMinutes(values.from), {
    path: ["until"],
    error: () => t("Choose an end after the start."),
  });

const holidayForm = z.object({ day, name: text(80) });

const kindForm = z.object({
  name: text(60),
  department_id: z.string().transform((value) => value || null),
  status: z.enum(["active", "closed"]),
});

function Kind({
  category,
  onClose,
  onDone,
}: {
  category?: TicketCategory;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const { societyId } = useCurrent();
  const teams = useTeams();
  if (!teams.data) return null;
  return (
    <FormDialog
      title={category ? t("Edit {name}", { name: category.name }) : t("Add a kind of request")}
      schema={kindForm}
      defaults={{
        name: category?.name ?? "",
        department_id: category?.department_id ?? "",
        status: category?.status ?? "active",
      }}
      save={category ? t("Save changes") : t("Add kind")}
      onClose={onClose}
      onSave={async ({ status, ...body }) => {
        if (category) {
          await call(
            api.PATCH("/ticket-categories/{categoryId}", {
              params: { path: { categoryId: category.id } },
              body: { ...body, status, version: category.version },
            }),
          );
          return onDone(t("The changes were saved."));
        }
        await call(
          api.POST("/societies/{societyId}/ticket-categories", {
            params: { path: { societyId } },
            body,
          }),
        );
        return onDone(t("Residents can now ask for “{name}”.", { name: body.name }));
      }}
    >
      {(form) => (
        <>
          <Input
            form={form}
            name="name"
            label={t("Name")}
            hint={t("In words that residents use, such as Water and drains.")}
          />
          <Select
            form={form}
            name="department_id"
            label={t("Team")}
            empty={t("No team: the maintenance manager gets it")}
            options={teams.data
              .filter((team) => team.status === "active" || team.id === category?.department_id)
              .map((team) => [team.id, team.name])}
          />
          {category && (
            <Select
              form={form}
              name="status"
              label={t("Use")}
              options={[
                ["active", t("Residents can choose it")],
                ["closed", t("No longer offered")],
              ]}
            />
          )}
        </>
      )}
    </FormDialog>
  );
}

const detailForm = z.object({ name: text(60), status: z.enum(["active", "closed"]) });

/** A kind of request in more detail, such as a blocked drain. */
function Detail({
  category,
  detail,
  onClose,
  onDone,
}: {
  category: TicketCategory;
  detail?: TicketCategory["subcategories"][0];
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  return (
    <FormDialog
      title={
        detail
          ? t("Edit {name}", { name: detail.name })
          : t("Add a detail to {name}", { name: category.name })
      }
      schema={detailForm}
      defaults={{ name: detail?.name ?? "", status: detail?.status ?? "active" }}
      save={detail ? t("Save changes") : t("Add detail")}
      onClose={onClose}
      onSave={async ({ name, status }) => {
        if (detail) {
          await call(
            api.PATCH("/ticket-subcategories/{subcategoryId}", {
              params: { path: { subcategoryId: detail.id } },
              body: { name, status, version: detail.version },
            }),
          );
          return onDone(t("The changes were saved."));
        }
        await call(
          api.POST("/ticket-categories/{categoryId}/subcategories", {
            params: { path: { categoryId: category.id } },
            body: { name },
          }),
        );
        return onDone(t("“{name}” can now be chosen for {name2}.", { name, name2: category.name }));
      }}
    >
      {(form) => (
        <>
          <Input
            form={form}
            name="name"
            label={t("Name")}
            hint={t("Such as Blocked drain. Whoever asks can choose it, but does not have to.")}
          />
          {detail && (
            <Select
              form={form}
              name="status"
              label={t("Use")}
              options={[
                ["active", t("Can be chosen")],
                ["closed", t("No longer offered")],
              ]}
            />
          )}
        </>
      )}
    </FormDialog>
  );
}
