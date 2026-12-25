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
import { useCurrent } from "@/lib/session";

import { AssetField, type ChosenAsset } from "./asset-field";
import { useParts } from "./parts-data";
import { categoryChoices, useCategories } from "./settings-data";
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

const assignForm = z.object({ user_id: chosen("Choose a person.") });

function Assign({ ticket, onClose, onDone }: Props) {
  const workers = useQuery({
    queryKey: ["ticket-workers", ticket.id],
    queryFn: async () => (await call(api.GET("/tickets/{ticketId}/workers", at(ticket)))).data,
  });
  const others = (workers.data ?? []).filter((worker) => worker.id !== ticket.assignee_id);
  return (
    <FormDialog
      title="Who does it?"
      schema={assignForm}
      defaults={{ user_id: "" }}
      save="Give it to them"
      onClose={onClose}
      onSave={async (body) => {
        await call(api.POST("/tickets/{ticketId}/assign", { ...at(ticket), body }));
        const name = others.find((worker) => worker.id === body.user_id)?.display_name;
        await onDone(`${name ?? "They"} got a message about it.`);
      }}
    >
      {(form) => (
        <>
          {workers.data && others.length === 0 && (
            <Notice tone="warning">
              Nobody else works in this team. Give someone a role in it, or move the request to
              another kind.
            </Notice>
          )}
          {ticket.status === "started" && (
            <p>{ticket.assignee_name} has started already. The new person starts again.</p>
          )}
          <Select
            form={form}
            name="user_id"
            label="Person"
            empty="Choose a person"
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
      title="Start this work?"
      confirm="Start work"
      tone="primary"
      onClose={onClose}
      onSave={async () => {
        await call(api.POST("/tickets/{ticketId}/start", at(ticket)));
        await onDone("The work has started.");
      }}
    >
      <p>
        {ticket.for_resident ? "The resident sees that someone is on it." : "The team sees it."}
        {ticket.assignee_id !== me.user.id &&
          ` It was given to ${ticket.assignee_name}, who stays responsible for it.`}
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
      title="Finish this work"
      schema={report}
      defaults={{ text: readDraft(key) }}
      save="Finish work"
      onClose={onClose}
      onSave={async (body) => {
        await call(api.POST("/tickets/{ticketId}/complete", { ...at(ticket), body }));
        saveDraft(key, "");
        await onDone(
          ticket.for_resident
            ? "The work is finished. The resident is asked whether it is solved."
            : "The work is finished. Someone else confirms it.",
        );
      }}
    >
      {(form) => (
        <>
          <KeepDraft form={form} name="text" storageKey={key} />
          {unchecked > 0 && (
            <Notice tone="warning">
              {unchecked === 1 ? "1 step" : `${unchecked} steps`} of the checklist still{" "}
              {unchecked === 1 ? "has" : "have"} to be checked.
            </Notice>
          )}
          <TextArea
            form={form}
            name="text"
            label="What you did"
            hint={ticket.for_resident ? "The resident reads it." : undefined}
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
      title="It is solved"
      schema={confirmation}
      defaults={{ rating: "", text: "" }}
      save="Close request"
      onClose={onClose}
      onSave={async (body) => {
        await call(api.POST("/tickets/{ticketId}/close", { ...at(ticket), body }));
        await onDone("The request is closed. You can open it again within 7 days.");
      }}
    >
      {(form) => (
        <>
          <Select
            form={form}
            name="rating"
            label="How well was it done? (optional)"
            empty="No answer"
            options={[
              ["5", "5, very well"],
              ["4", "4, well"],
              ["3", "3, all right"],
              ["2", "2, not well"],
              ["1", "1, badly"],
            ]}
          />
          <TextArea form={form} name="text" label="Anything to add (optional)" rows={3} />
        </>
      )}
    </FormDialog>
  );
}

function Reopen({ ticket, onClose, onDone }: Props) {
  return (
    <FormDialog
      title="It is not solved"
      schema={report}
      defaults={{ text: "" }}
      save="Open again"
      onClose={onClose}
      onSave={async (body) => {
        await call(api.POST("/tickets/{ticketId}/reopen", { ...at(ticket), body }));
        await onDone("The request is open again, and the team was told.");
      }}
    >
      {(form) => <TextArea form={form} name="text" label="What is still wrong" rows={4} />}
    </FormDialog>
  );
}

function Cancel({ ticket, onClose, onDone }: Props) {
  return (
    <ReasonDialog
      title="Cancel this request?"
      confirm="Cancel request"
      onClose={onClose}
      onSave={async (reason) => {
        await call(
          api.POST("/tickets/{ticketId}/cancel", { ...at(ticket), body: { text: reason } }),
        );
        await onDone("The request is cancelled.");
      }}
    >
      <p>
        It cannot be opened again.{" "}
        {ticket.yours ? "The team reads the reason." : "Whoever asked reads the reason."}
      </p>
    </ReasonDialog>
  );
}

const changeForm = z.object({
  category_id: chosen("Choose what it is about."),
  priority: z.enum(codesOf(priorities)),
});

function Change({ ticket, onClose, onDone }: Props) {
  const { can } = useCurrent();
  const categories = useCategories();
  const [asset, setAsset] = useState<ChosenAsset | null>(
    ticket.asset_id ? { id: ticket.asset_id, name: ticket.asset_name ?? "" } : null,
  );
  if (!categories.data) return null;
  return (
    <FormDialog
      title="Change this request"
      schema={changeForm}
      defaults={{ category_id: ticket.category_id, priority: ticket.priority }}
      save="Save changes"
      onClose={onClose}
      onSave={async (values) => {
        const team = (id: string) => categories.data.find((c) => c.id === id)?.department_id;
        await call(
          api.PATCH("/tickets/{ticketId}", {
            ...at(ticket),
            body: {
              category_id: values.category_id === ticket.category_id ? null : values.category_id,
              priority: values.priority === ticket.priority ? null : values.priority,
              asset_id: asset && asset.id !== ticket.asset_id ? asset.id : null,
            },
          }),
        );
        await onDone(
          team(values.category_id) === team(ticket.category_id)
            ? "The changes were saved."
            : "The request went to another team, which was told.",
        );
      }}
    >
      {(form) => (
        <>
          <Select
            form={form}
            name="category_id"
            label="What it is about"
            hint="Another kind of request can belong to another team, which then decides who does it."
            options={categoryChoices(categories.data, ticket.category_id)}
          />
          {ticket.kind === "request" && (
            <Select
              form={form}
              name="priority"
              label="Priority"
              hint="The deadlines are worked out again from when it was sent."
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
      title="Add a step"
      schema={taskForm}
      defaults={{ title: "" }}
      save="Add step"
      onClose={onClose}
      onSave={async (body) => {
        await call(api.POST("/tickets/{ticketId}/tasks", { ...at(ticket), body }));
        await onDone("The step was added to the checklist.");
      }}
    >
      {(form) => <Input form={form} name="title" label="What has to be checked or done" />}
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
      save="Record the problem"
      onClose={onClose}
      onSave={async ({ note }) => {
        await call(
          api.PATCH("/ticket-tasks/{taskId}", {
            params: { path: { taskId: task.id } },
            body: { result: "problem", note },
          }),
        );
        await onDone("The problem was recorded. The team is told when the work is finished.");
      }}
    >
      {(form) => <TextArea form={form} name="note" label="What is wrong" rows={3} />}
    </FormDialog>
  );
}

const wholeNumber = (label: string, max: number) =>
  z
    .string()
    .trim()
    .regex(/^\d*$/, label)
    .transform((value) => Number(value || 0))
    .refine((value) => value <= max, label);
const timeForm = z
  .object({
    hours: wholeNumber("Enter full hours, at most 24.", 24),
    minutes: wholeNumber("Enter minutes from 0 to 59.", 59),
    note: optionalText(1000),
  })
  .refine((time) => time.hours * 60 + time.minutes > 0, {
    path: ["minutes"],
    message: "Enter how long it took.",
  });

function LogTime({ ticket, onClose, onDone }: Props) {
  return (
    <FormDialog
      title="Record time"
      schema={timeForm}
      defaults={{ hours: "", minutes: "", note: "" }}
      save="Record time"
      onClose={onClose}
      onSave={async ({ hours, minutes, note }, key) => {
        await call(
          api.POST("/tickets/{ticketId}/work-logs", {
            params: { path: { ticketId: ticket.id }, header: { "Idempotency-Key": key } },
            body: { minutes: hours * 60 + minutes, note },
          }),
        );
        await onDone("The time was recorded.");
      }}
    >
      {(form) => (
        <>
          <div className="grid grid-cols-2 gap-4">
            <Input form={form} name="hours" inputMode="numeric" label="Hours" />
            <Input form={form} name="minutes" inputMode="numeric" label="Minutes" />
          </div>
          <Input form={form} name="note" label="For what (optional)" />
        </>
      )}
    </FormDialog>
  );
}

const partForm = z.object({
  part_id: chosen("Choose a part."),
  quantity: z
    .string()
    .trim()
    .regex(/^\d{1,7}(\.\d{1,3})?$/, "Enter a number, such as 2 or 1.5.")
    .transform(Number)
    .refine((value) => value > 0, "Enter a number above 0."),
  what: z.enum(["used", "returned"]),
});

function UsePart({ ticket, onClose, onDone }: Props) {
  const parts = useParts();
  const stocked = (parts.data ?? []).filter((part) => part.status === "active");
  return (
    <FormDialog
      title="Record parts"
      schema={partForm}
      defaults={{ part_id: "", quantity: "", what: "used" }}
      save="Record parts"
      onClose={onClose}
      onSave={async ({ part_id, quantity, what }, key) => {
        await call(
          api.POST("/tickets/{ticketId}/parts", {
            params: { path: { ticketId: ticket.id }, header: { "Idempotency-Key": key } },
            body: { part_id, quantity, returned: what === "returned" },
          }),
        );
        await onDone("The parts were recorded, and the store was updated.");
      }}
    >
      {(form) => {
        const part = stocked.find((row) => row.id === form.watch("part_id"));
        return (
          <>
            <Select
              form={form}
              name="part_id"
              label="Part"
              empty="Choose a part"
              options={stocked.map((row) => [
                row.id,
                `${row.name}, ${count(row.on_hand, row.unit)} in the store`,
              ])}
            />
            <Input
              form={form}
              name="quantity"
              inputMode="decimal"
              label={part ? `How many ${part.unit}` : "How many"}
            />
            <Select
              form={form}
              name="what"
              label="What happened to them"
              options={[
                ["used", "Taken for this work"],
                ["returned", "Not needed, back in the store"],
              ]}
            />
          </>
        );
      }}
    </FormDialog>
  );
}
