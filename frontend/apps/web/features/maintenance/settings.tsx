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
        title="Maintenance settings"
        intro="What residents can ask for, which team gets it, and how soon it has to be answered and solved."
      />
      <Done message={done} />
      <div className="space-y-10">
        <Section
          title="Kinds of requests"
          action={
            manages && (
              <Button onClick={() => show({ name: "kind" })}>
                <Plus aria-hidden />
                Add a kind
              </Button>
            )
          }
        >
          <Loaded query={categories}>
            {(rows) => (
              <Panel>
                {rows.length === 0 ? (
                  <Empty>
                    There is no kind yet. Residents cannot send a request until there is one.
                  </Empty>
                ) : (
                  <table className="table">
                    <thead>
                      <tr>
                        <th scope="col">Kind</th>
                        <th scope="col">Team</th>
                        <th scope="col">
                          <span className="sr-only">Actions</span>
                        </th>
                      </tr>
                    </thead>
                    <tbody>
                      {rows.map((category) => (
                        <tr key={category.id}>
                          <td className="font-semibold">
                            {category.name}{" "}
                            {category.status === "closed" && <Badge>No longer offered</Badge>}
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
                                        <span className="sr-only"> of {category.name}, edit</span>
                                      </Button>
                                    ) : (
                                      detail.name
                                    )}
                                    {detail.status === "closed" && <Badge>Not offered</Badge>}
                                  </li>
                                ))}
                              </ul>
                            )}
                          </td>
                          <td data-label="Team">
                            {category.department_name ?? "The maintenance manager"}
                          </td>
                          <td className="sm:text-right">
                            {manages && (
                              <div className="flex flex-wrap gap-x-4 sm:justify-end">
                                {category.status === "active" && (
                                  <Button
                                    variant="quiet"
                                    onClick={() => show({ name: "detail", category })}
                                  >
                                    Add a detail<span className="sr-only"> to {category.name}</span>
                                  </Button>
                                )}
                                <Button
                                  variant="quiet"
                                  onClick={() => show({ name: "kind", category })}
                                >
                                  Edit<span className="sr-only"> {category.name}</span>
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
              <Section title="Deadlines">
                <Panel>
                  <table className="table">
                    <thead>
                      <tr>
                        <th scope="col">Priority</th>
                        <th scope="col">First reply within</th>
                        <th scope="col">Solved within</th>
                        <th scope="col">The manager hears of it</th>
                        <th scope="col">The committee hears of it</th>
                        <th scope="col">What counts</th>
                        <th scope="col">
                          <span className="sr-only">Actions</span>
                        </th>
                      </tr>
                    </thead>
                    <tbody>
                      {order.map((priority) => {
                        const policy = current.policies.find((row) => row.priority === priority)!;
                        return (
                          <tr key={priority}>
                            <td className="font-semibold">{priorities[priority]}</td>
                            <td data-label="First reply within">{targetWords(policy.reply)}</td>
                            <td data-label="Solved within">{targetWords(policy.resolve)}</td>
                            <td data-label="The manager hears of it">
                              {targetWords(policy.manager)} late
                            </td>
                            <td data-label="The committee hears of it">
                              {targetWords(policy.committee)} late
                            </td>
                            <td data-label="Counts">
                              {policy.around_the_clock ? "Day and night" : "Working time"}
                            </td>
                            <td className="sm:text-right">
                              {manages && (
                                <Button
                                  variant="quiet"
                                  onClick={() =>
                                    show({ name: "deadlines", settings: current, policy })
                                  }
                                >
                                  Change
                                  <span className="sr-only">
                                    {" "}
                                    deadlines for {priorities[priority].toLowerCase()} requests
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
                  The team hears at once when a deadline passes. The committee hears only of
                  requests that are not solved. Changes count for new requests. Those that are open
                  keep their deadlines.
                </p>
              </Section>
              <Section
                title="Who gets a new request"
                action={
                  manages && (
                    <Button onClick={() => show({ name: "assign", settings: current })}>
                      {current.auto_assign ? "Give out by hand" : "Give out automatically"}
                    </Button>
                  )
                }
              >
                <Panel className="px-4 py-3">
                  <p>
                    {current.auto_assign
                      ? "The person of the team with the least open work gets it by itself. Whoever is on leave gets nothing."
                      : "It waits until someone of the team gives it out."}
                  </p>
                </Panel>
              </Section>
              <Section
                title="Working time"
                action={
                  manages && (
                    <Button onClick={() => show({ name: "hours", settings: current })}>
                      Change working time
                    </Button>
                  )
                }
              >
                <Panel className="px-4 py-3">
                  <p className="font-medium">
                    {current.weekdays.map((number) => weekdays[number - 1]!.name).join(", ")}
                  </p>
                  <p>
                    {toTime(current.from_minute)} to {toTime(current.until_minute)}
                  </p>
                </Panel>
              </Section>
              {manages && <Skills onChange={(worker) => show({ name: "skills", worker })} />}
              <Section
                title="Holidays"
                action={
                  manages && (
                    <Button onClick={() => show({ name: "holiday", settings: current })}>
                      <Plus aria-hidden />
                      Add a holiday
                    </Button>
                  )
                }
              >
                <Panel>
                  {current.holidays.length === 0 ? (
                    <Empty>
                      No holidays are entered. Without them, those days count as working time.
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
                              Remove<span className="sr-only"> {holiday.name}</span>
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
          title="Change working time"
          schema={hoursForm}
          defaults={{
            weekdays: open.settings.weekdays.map(String),
            from: toTime(open.settings.from_minute),
            until: toTime(open.settings.until_minute),
          }}
          save="Save changes"
          onClose={close}
          onSave={async (values) => {
            await save({
              ...open.settings,
              weekdays: values.weekdays.map(Number),
              from_minute: toMinutes(values.from),
              // Midnight at the end of the day.
              until_minute: toMinutes(values.until) || 1440,
            });
            await finish("The working time was changed. It counts for new requests.");
          }}
        >
          {(form) => (
            <>
              <fieldset>
                <legend className="font-medium">Days on which someone works</legend>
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
                    Choose at least one day.
                  </p>
                )}
              </fieldset>
              <div className="grid gap-4 sm:grid-cols-2">
                <Input form={form} name="from" type="time" label="From" />
                <Input form={form} name="until" type="time" label="Until" />
              </div>
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "holiday" && (
        <FormDialog
          title="Add a holiday"
          schema={holidayForm}
          defaults={{ day: "", name: "" }}
          save="Add holiday"
          onClose={close}
          onSave={async (holiday) => {
            await save({ ...open.settings, holidays: [...open.settings.holidays, holiday] });
            await finish(`${holiday.name} was added.`);
          }}
        >
          {(form) => (
            <>
              <Input form={form} name="day" type="date" label="Day" />
              <Input form={form} name="name" label="Name" hint="Such as Republic Day." />
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "unholiday" && (
        <ActionDialog
          title={`Remove ${open.holiday.name}?`}
          confirm="Remove holiday"
          onClose={close}
          onSave={async () => {
            await save({
              ...open.settings,
              holidays: open.settings.holidays.filter((row) => row.day !== open.holiday.day),
            });
            await finish(`${open.holiday.name} was removed.`);
          }}
        >
          <p>{formatDay(open.holiday.day)} then counts as a working day for new requests.</p>
        </ActionDialog>
      )}
      {open?.name === "assign" && (
        <ActionDialog
          title={
            open.settings.auto_assign
              ? "Give out requests by hand?"
              : "Give out requests automatically?"
          }
          confirm={open.settings.auto_assign ? "Give out by hand" : "Give out automatically"}
          tone="primary"
          onClose={close}
          onSave={async () => {
            await save({ ...open.settings, auto_assign: !open.settings.auto_assign });
            await finish("The change counts for new requests.");
          }}
        >
          <p>
            {open.settings.auto_assign
              ? "New requests then wait until a supervisor chooses who does them."
              : "New requests then go to somebody of the team who knows the work and is on duty, or else to whoever has the least open work. A supervisor can still give them to someone else."}
          </p>
        </ActionDialog>
      )}
      {open?.name === "skills" && categories.data && (
        <FormDialog
          title={`What ${open.worker.name} knows`}
          schema={z.object({ category_ids: z.array(z.string()) })}
          defaults={{ category_ids: open.worker.category_ids }}
          save="Save changes"
          onClose={close}
          onSave={async (body) => {
            await call(
              api.PUT("/societies/{societyId}/maintenance-skills", {
                params: { path: { societyId } },
                body: { user_id: open.worker.user_id, ...body },
              }),
            );
            await finish("The change counts for new requests.");
          }}
        >
          {(form) => (
            <Checks
              form={form}
              name="category_ids"
              label="Kinds of work"
              options={categoryChoices(categories.data)}
            />
          )}
        </FormDialog>
      )}
      {open?.name === "deadlines" && (
        <FormDialog
          title={`Deadlines: ${priorities[open.policy.priority].toLowerCase()}`}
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
          save="Save changes"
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
            await finish("The deadlines were changed. They count for new requests.");
          }}
        >
          {(form) => (
            <>
              <p className="text-muted-foreground">
                Residents choose it with the words “{howBad[open.policy.priority]}”.
              </p>
              <div className="grid grid-cols-2 items-end gap-4">
                <Input form={form} name="reply" inputMode="numeric" label="First reply within" />
                <Select form={form} name="reply_unit" label="Hours or days" options={timeUnits} />
                <Input form={form} name="resolve" inputMode="numeric" label="Solved within" />
                <Select
                  form={form}
                  name="resolve_unit"
                  label="Hours or days to solve it"
                  options={timeUnits}
                />
                <Input
                  form={form}
                  name="manager"
                  inputMode="numeric"
                  label="The manager hears of it when late by"
                />
                <Select
                  form={form}
                  name="manager_unit"
                  label="Hours or days until the manager hears"
                  options={timeUnits}
                />
                <Input
                  form={form}
                  name="committee"
                  inputMode="numeric"
                  label="The committee hears of it when late by"
                />
                <Select
                  form={form}
                  name="committee_unit"
                  label="Hours or days until the committee hears"
                  options={timeUnits}
                />
              </div>
              <Select
                form={form}
                name="counts"
                label="What counts"
                options={[
                  ["working", "Only working time"],
                  ["always", "Nights, free days and holidays too"],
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
    <Section title="Who knows what">
      <p className="mb-4 text-muted-foreground">
        A new request goes first to somebody who knows the work and is on duty now. If nobody fits,
        it goes to whoever has the least open work. Who is on duty comes from the shifts under
        “Staff”.
      </p>
      <Loaded query={skills}>
        {(workers) => (
          <Panel>
            {workers.length === 0 && (
              <Empty>Nobody is in a team yet. Add people under “Teams” first.</Empty>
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
                        "Nothing is entered"}
                    </span>
                  </p>
                  <Button variant="quiet" onClick={() => onChange(worker)}>
                    Change<span className="sr-only"> what {worker.name} knows</span>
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
  .regex(/^\d+$/, "Enter a number from 1 to 365.")
  .transform(Number)
  .refine((value) => value >= 1 && value <= 365, "Enter a number from 1 to 365.");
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

const time = z.string().min(1, "Enter a time.");
const hoursForm = z
  .object({ weekdays: z.array(z.string()).min(1), from: time, until: time })
  .refine((values) => (toMinutes(values.until) || 1440) > toMinutes(values.from), {
    path: ["until"],
    message: "Choose an end after the start.",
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
      title={category ? `Edit ${category.name}` : "Add a kind of request"}
      schema={kindForm}
      defaults={{
        name: category?.name ?? "",
        department_id: category?.department_id ?? "",
        status: category?.status ?? "active",
      }}
      save={category ? "Save changes" : "Add kind"}
      onClose={onClose}
      onSave={async ({ status, ...body }) => {
        if (category) {
          await call(
            api.PATCH("/ticket-categories/{categoryId}", {
              params: { path: { categoryId: category.id } },
              body: { ...body, status, version: category.version },
            }),
          );
          return onDone("The changes were saved.");
        }
        await call(
          api.POST("/societies/{societyId}/ticket-categories", {
            params: { path: { societyId } },
            body,
          }),
        );
        return onDone(`Residents can now ask for “${body.name}”.`);
      }}
    >
      {(form) => (
        <>
          <Input
            form={form}
            name="name"
            label="Name"
            hint="In words that residents use, such as Water and drains."
          />
          <Select
            form={form}
            name="department_id"
            label="Team"
            empty="No team: the maintenance manager gets it"
            options={teams.data
              .filter((team) => team.status === "active" || team.id === category?.department_id)
              .map((team) => [team.id, team.name])}
          />
          {category && (
            <Select
              form={form}
              name="status"
              label="Use"
              options={[
                ["active", "Residents can choose it"],
                ["closed", "No longer offered"],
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
      title={detail ? `Edit ${detail.name}` : `Add a detail to ${category.name}`}
      schema={detailForm}
      defaults={{ name: detail?.name ?? "", status: detail?.status ?? "active" }}
      save={detail ? "Save changes" : "Add detail"}
      onClose={onClose}
      onSave={async ({ name, status }) => {
        if (detail) {
          await call(
            api.PATCH("/ticket-subcategories/{subcategoryId}", {
              params: { path: { subcategoryId: detail.id } },
              body: { name, status, version: detail.version },
            }),
          );
          return onDone("The changes were saved.");
        }
        await call(
          api.POST("/ticket-categories/{categoryId}/subcategories", {
            params: { path: { categoryId: category.id } },
            body: { name },
          }),
        );
        return onDone(`“${name}” can now be chosen for ${category.name}.`);
      }}
    >
      {(form) => (
        <>
          <Input
            form={form}
            name="name"
            label="Name"
            hint="Such as Blocked drain. Whoever asks can choose it, but does not have to."
          />
          {detail && (
            <Select
              form={form}
              name="status"
              label="Use"
              options={[
                ["active", "Can be chosen"],
                ["closed", "No longer offered"],
              ]}
            />
          )}
        </>
      )}
    </FormDialog>
  );
}
