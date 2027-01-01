"use client";

import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import type { FieldValues, Path } from "react-hook-form";
import { z } from "zod";

import {
  ActionDialog,
  FormDialog,
  Input,
  ReasonDialog,
  Select,
  TextArea,
  type Form,
} from "@/components/forms";
import { Notice } from "@/components/ui";
import { choices, codesOf } from "@/features/property/words";
import { api, call, type Ticket, type TicketTask } from "@/lib/api/client";
import { chosen, optionalText, text } from "@/lib/forms";
import { say, t, type Rule } from "@/lib/language";
import { useCurrent } from "@/lib/session";

import { AssetField, type ChosenAsset } from "./asset-field";
import { useParts } from "./parts-data";
import { categoryChoices, detailChoices, useCategories } from "./settings-data";
import { draftKey, readDraft, saveDraft, useDraft } from "./use-draft";
import { count, priorities } from "./words";

export type Step =
  | {
      name:
        | "assign"
        | "start"
        | "complete"
        | "close"
        | "reopen"
        | "cancel"
        | "change"
        | "add_task"
        | "log"
        | "part";
    }
  | { name: "problem"; task: TicketTask };

type Props = {
  ticket: Ticket;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
};

export function TicketDialog({ step, ...props }: Props & { step: Step }) {
  switch (step.name) {
    case "assign":
      return <Assign {...props} />;
    case "start":
      return <Start {...props} />;
    case "complete":
      return <Complete {...props} />;
    case "close":
      return <Confirm {...props} />;
    case "reopen":
      return <Reopen {...props} />;
    case "cancel":
      return <Cancel {...props} />;
    case "change":
      return <Change {...props} />;
    case "add_task":
      return <AddTask {...props} />;
    case "log":
      return <LogTime {...props} />;
    case "part":
      return <UsePart {...props} />;
    case "problem":
      return <Problem {...props} task={step.task} />;
  }
}

const at = (ticket: Ticket) => ({ params: { path: { ticketId: ticket.id } } });

const assignForm = z.object({ user_id: chosen(say("Choose a person.")) });

function Assign({ ticket, onClose, onDone }: Props) {
  const workers = useQuery({
    queryKey: ["ticket-workers", ticket.id],
    queryFn: async () => (await call(api.GET("/tickets/{ticketId}/workers", at(ticket)))).data,
  });
  const others = (workers.data ?? []).filter((worker) => worker.id !== ticket.assignee_id);
  return (
    <FormDialog
      title={t("Who does it?")}
      schema={assignForm}
      defaults={{ user_id: "" }}
      save={t("Give it to them")}
      onClose={onClose}
      onSave={async (body) => {
        await call(api.POST("/tickets/{ticketId}/assign", { ...at(ticket), body }));
        const name = others.find((worker) => worker.id === body.user_id)?.display_name;
        await onDone(t("{name} got a message about it.", { name: name ?? t("They") }));
      }}
    >
      {(form) => (
        <>
          {workers.data && others.length === 0 && (
            <Notice tone="warning">
              {t(
                "Nobody else works in this team. Give someone a role in it, or move the request to another kind.",
              )}
            </Notice>
          )}
          {ticket.status === "started" && (
            <p>
              {t("{assignee_name} has started already. The new person starts again.", {
                assignee_name: ticket.assignee_name,
              })}
            </p>
          )}
          <Select
            form={form}
            name="user_id"
            label={t("Person")}
            empty={t("Choose a person")}
            options={others.map((worker) => [worker.id, worker.display_name])}
          />
        </>
      )}
    </FormDialog>
  );
}

function Start({ ticket, onClose, onDone }: Props) {
  const { me } = useCurrent();
  return (
    <ActionDialog
      title={t("Start this work?")}
      confirm={t("Start work")}
      tone="primary"
      onClose={onClose}
      onSave={async () => {
        await call(api.POST("/tickets/{ticketId}/start", at(ticket)));
        await onDone(t("The work has started."));
      }}
    >
      <p>
        {ticket.for_resident
          ? t("The resident sees that someone is on it.")
          : t("The team sees it.")}
        {ticket.assignee_id !== me.user.id &&
          " " +
            t("It was given to {assignee_name}, who stays responsible for it.", {
              assignee_name: ticket.assignee_name,
            })}
      </p>
    </ActionDialog>
  );
}

const report = z.object({ text: text(5000) });

/** Writes a field of a form to the device while someone types. */
function KeepDraft<T extends FieldValues>({
  form,
  name,
  storageKey,
}: {
  form: Form<T>;
  name: Path<T>;
  storageKey: string;
}) {
  useDraft(storageKey, form.watch(name));
  return null;
}

function Complete({ ticket, onClose, onDone }: Props) {
  const { me } = useCurrent();
  const key = draftKey(me.user.id, ticket.id, "report");
  const unchecked = ticket.work?.tasks.filter((task) => !task.result).length ?? 0;
  return (
    <FormDialog
      title={t("Finish this work")}
      schema={report}
      defaults={{ text: readDraft(key) }}
      save={t("Finish work")}
      onClose={onClose}
      onSave={async (body) => {
        await call(api.POST("/tickets/{ticketId}/complete", { ...at(ticket), body }));
        saveDraft(key, "");
        await onDone(
          ticket.for_resident
            ? t("The work is finished. The resident is asked whether it is solved.")
            : t("The work is finished. Someone else confirms it."),
        );
      }}
    >
      {(form) => (
        <>
          <KeepDraft form={form} name="text" storageKey={key} />
          {unchecked > 0 && (
            <Notice tone="warning">
              {t("{value} of the checklist still {value2} to be checked.", {
                value: unchecked === 1 ? t("1 step") : t("{unchecked} steps", { unchecked }),
                value2: unchecked === 1 ? t("has") : t("have"),
              })}
            </Notice>
          )}
          <TextArea
            form={form}
            name="text"
            label={t("What you did")}
            hint={ticket.for_resident ? t("The resident reads it.") : undefined}
            rows={4}
          />
        </>
      )}
    </FormDialog>
  );
}

const confirmation = z.object({
  rating: z.string().transform((value) => (value ? Number(value) : null)),
  text: optionalText(5000),
});

function Confirm({ ticket, onClose, onDone }: Props) {
  return (
    <FormDialog
      title={t("It is solved")}
      schema={confirmation}
      defaults={{ rating: "", text: "" }}
      save={t("Close request")}
      onClose={onClose}
      onSave={async (body) => {
        await call(api.POST("/tickets/{ticketId}/close", { ...at(ticket), body }));
        await onDone(t("The request is closed. You can open it again within 7 days."));
      }}
    >
      {(form) => (
        <>
          <Select
            form={form}
            name="rating"
            label={t("How well was it done? (optional)")}
            empty={t("No answer")}
            options={[
              ["5", t("5, very well")],
              ["4", t("4, well")],
              ["3", t("3, all right")],
              ["2", t("2, not well")],
              ["1", t("1, badly")],
            ]}
          />
          <TextArea form={form} name="text" label={t("Anything to add (optional)")} rows={3} />
        </>
      )}
    </FormDialog>
  );
}

function Reopen({ ticket, onClose, onDone }: Props) {
  return (
    <FormDialog
      title={t("It is not solved")}
      schema={report}
      defaults={{ text: "" }}
      save={t("Open again")}
      onClose={onClose}
      onSave={async (body) => {
        await call(api.POST("/tickets/{ticketId}/reopen", { ...at(ticket), body }));
        await onDone(t("The request is open again, and the team was told."));
      }}
    >
      {(form) => <TextArea form={form} name="text" label={t("What is still wrong")} rows={4} />}
    </FormDialog>
  );
}

function Cancel({ ticket, onClose, onDone }: Props) {
  return (
    <ReasonDialog
      title={t("Cancel this request?")}
      confirm={t("Cancel request")}
      onClose={onClose}
      onSave={async (reason) => {
        await call(
          api.POST("/tickets/{ticketId}/cancel", { ...at(ticket), body: { text: reason } }),
        );
        await onDone(t("The request is cancelled."));
      }}
    >
      <p>
        {t("It cannot be opened again. {value}", {
          value: ticket.yours
            ? t("The team reads the reason.")
            : t("Whoever asked reads the reason."),
        })}
      </p>
    </ReasonDialog>
  );
}

const changeForm = z.object({
  category_id: chosen(say("Choose what it is about.")),
  subcategory_id: z.string(),
  priority: z.enum(codesOf(priorities)),
});

function Change({ ticket, onClose, onDone }: Props) {
  const { can } = useCurrent();
  const categories = useCategories();
  const [asset, setAsset] = useState<ChosenAsset | null>(
    ticket.asset_id ? { id: ticket.asset_id, name: ticket.asset_name ?? "" } : null,
  );
  if (!categories.data) return null;
  const details = (kind: string) => detailChoices(categories.data, kind, ticket.subcategory_id);
  return (
    <FormDialog
      title={t("Change this request")}
      schema={changeForm}
      defaults={{
        category_id: ticket.category_id,
        subcategory_id: ticket.subcategory_id ?? "",
        priority: ticket.priority,
      }}
      save={t("Save changes")}
      onClose={onClose}
      onSave={async (values) => {
        const team = (id: string) => categories.data.find((c) => c.id === id)?.department_id;
        await call(
          api.PATCH("/tickets/{ticketId}", {
            ...at(ticket),
            body: {
              category_id: values.category_id === ticket.category_id ? null : values.category_id,
              subcategory_id:
                values.subcategory_id === (ticket.subcategory_id ?? "") &&
                values.category_id === ticket.category_id
                  ? null
                  : values.subcategory_id || null,
              priority: values.priority === ticket.priority ? null : values.priority,
              asset_id: asset && asset.id !== ticket.asset_id ? asset.id : null,
            },
          }),
        );
        await onDone(
          team(values.category_id) === team(ticket.category_id)
            ? t("The changes were saved.")
            : t("The request went to another team, which was told."),
        );
      }}
    >
      {(form) => (
        <>
          <Select
            form={form}
            name="category_id"
            label={t("What it is about")}
            hint={t(
              "Another kind of request can belong to another team, which then decides who does it.",
            )}
            options={categoryChoices(categories.data, ticket.category_id)}
            onPick={() => form.setValue("subcategory_id", "")}
          />
          {details(form.watch("category_id")).length > 0 && (
            <Select
              form={form}
              name="subcategory_id"
              label={t("What exactly (optional)")}
              empty={
                ticket.subcategory_id && form.watch("category_id") === ticket.category_id
                  ? undefined // A detail can be corrected, not taken away.
                  : t("Something else")
              }
              options={details(form.watch("category_id"))}
            />
          )}
          {ticket.kind === "request" && (
            <Select
              form={form}
              name="priority"
              label={t("Priority")}
              hint={t("The deadlines are worked out again from when it was sent.")}
              options={choices(priorities)}
            />
          )}
          {can("maintenance.asset.view") && <AssetField value={asset} onChange={setAsset} />}
        </>
      )}
    </FormDialog>
  );
}

const taskForm = z.object({ title: text(200) });

function AddTask({ ticket, onClose, onDone }: Props) {
  return (
    <FormDialog
      title={t("Add a step")}
      schema={taskForm}
      defaults={{ title: "" }}
      save={t("Add step")}
      onClose={onClose}
      onSave={async (body) => {
        await call(api.POST("/tickets/{ticketId}/tasks", { ...at(ticket), body }));
        await onDone(t("The step was added to the checklist."));
      }}
    >
      {(form) => <Input form={form} name="title" label={t("What has to be checked or done")} />}
    </FormDialog>
  );
}

const problemForm = z.object({ note: text(1000) });

function Problem({ task, onClose, onDone }: Props & { task: TicketTask }) {
  return (
    <FormDialog
      title={task.title}
      schema={problemForm}
      defaults={{ note: task.note ?? "" }}
      save={t("Record the problem")}
      onClose={onClose}
      onSave={async ({ note }) => {
        await call(
          api.PATCH("/ticket-tasks/{taskId}", {
            params: { path: { taskId: task.id } },
            body: { result: "problem", note },
          }),
        );
        await onDone(t("The problem was recorded. The team is told when the work is finished."));
      }}
    >
      {(form) => <TextArea form={form} name="note" label={t("What is wrong")} rows={3} />}
    </FormDialog>
  );
}

const wholeNumber = (label: Rule, max: number) =>
  z
    .string()
    .trim()
    .regex(/^\d*$/, label)
    .transform((value) => Number(value || 0))
    .refine((value) => value <= max, label);
const timeForm = z
  .object({
    hours: wholeNumber(say("Enter full hours, at most 24."), 24),
    minutes: wholeNumber(say("Enter minutes from 0 to 59."), 59),
    note: optionalText(1000),
  })
  .refine((time) => time.hours * 60 + time.minutes > 0, {
    path: ["minutes"],
    error: () => t("Enter how long it took."),
  });

function LogTime({ ticket, onClose, onDone }: Props) {
  return (
    <FormDialog
      title={t("Record time")}
      schema={timeForm}
      defaults={{ hours: "", minutes: "", note: "" }}
      save={t("Record time")}
      onClose={onClose}
      onSave={async ({ hours, minutes, note }, key) => {
        await call(
          api.POST("/tickets/{ticketId}/work-logs", {
            params: { path: { ticketId: ticket.id }, header: { "Idempotency-Key": key } },
            body: { minutes: hours * 60 + minutes, note },
          }),
        );
        await onDone(t("The time was recorded."));
      }}
    >
      {(form) => (
        <>
          <div className="grid grid-cols-2 gap-4">
            <Input form={form} name="hours" inputMode="numeric" label={t("Hours")} />
            <Input form={form} name="minutes" inputMode="numeric" label={t("Minutes")} />
          </div>
          <Input form={form} name="note" label={t("For what (optional)")} />
        </>
      )}
    </FormDialog>
  );
}

const partForm = z.object({
  part_id: chosen(say("Choose a part.")),
  quantity: z
    .string()
    .trim()
    .regex(/^\d{1,7}(\.\d{1,3})?$/, say("Enter a number, such as 2 or 1.5."))
    .transform(Number)
    .refine((value) => value > 0, say("Enter a number above 0.")),
  what: z.enum(["used", "returned"]),
});

function UsePart({ ticket, onClose, onDone }: Props) {
  const parts = useParts();
  const stocked = (parts.data ?? []).filter((part) => part.status === "active");
  return (
    <FormDialog
      title={t("Record parts")}
      schema={partForm}
      defaults={{ part_id: "", quantity: "", what: "used" }}
      save={t("Record parts")}
      onClose={onClose}
      onSave={async ({ part_id, quantity, what }, key) => {
        await call(
          api.POST("/tickets/{ticketId}/parts", {
            params: { path: { ticketId: ticket.id }, header: { "Idempotency-Key": key } },
            body: { part_id, quantity, returned: what === "returned" },
          }),
        );
        await onDone(t("The parts were recorded, and the store was updated."));
      }}
    >
      {(form) => {
        const part = stocked.find((row) => row.id === form.watch("part_id"));
        return (
          <>
            <Select
              form={form}
              name="part_id"
              label={t("Part")}
              empty={t("Choose a part")}
              options={stocked.map((row) => [
                row.id,
                t("{name}, {value} in the store", {
                  name: row.name,
                  value: count(row.on_hand, row.unit),
                }),
              ])}
            />
            <Input
              form={form}
              name="quantity"
              inputMode="decimal"
              label={part ? t("How many {unit}", { unit: part.unit }) : t("How many")}
            />
            <Select
              form={form}
              name="what"
              label={t("What happened to them")}
              options={[
                ["used", t("Taken for this work")],
                ["returned", t("Not needed, back in the store")],
              ]}
            />
          </>
        );
      }}
    </FormDialog>
  );
}
