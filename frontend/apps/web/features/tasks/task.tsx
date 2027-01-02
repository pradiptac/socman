"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { z } from "zod";

import { Done, FormDialog, TextArea } from "@/components/forms";
import { Moment, Timeline } from "@/components/timeline";
import { Badge, Button, Facts, Loaded, PageHeader, Panel, Prose, Section } from "@/components/ui";
import { api, call, type Task } from "@/lib/api/client";
import { optionalText, text } from "@/lib/forms";
import { formatDateTime, formatDay } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { dueWords } from "./list";
import { TaskFields, taskForm } from "./task-form";

type Open = { name: "edit"; task: Task } | { name: "note" | "done" | "drop" | "reopen" };

export function TaskDetails({ id }: { id: string }) {
  const { me } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<Open>();
  const params = { path: { officeTaskId: id } };
  const query = useQuery({
    queryKey: ["task", id],
    queryFn: async () => (await call(api.GET("/tasks/{officeTaskId}", { params }))).data,
  });
  const acts = !me.context.read_only;
  return (
    <Loaded query={query}>
      {(task) => {
        const [due, late] = dueWords(task.due_on, task.today);
        const isOpen = task.status === "open";
        const state = {
          open: due,
          done: t("Done"),
          dropped: t("No longer needed"),
        }[task.status];
        return (
          <>
            <PageHeader
              title={task.title}
              intro={task.assignee_name}
              action={
                acts && (
                  <div className="flex flex-wrap gap-3">
                    {task.can_manage && isOpen && (
                      <>
                        <Button onClick={() => show({ name: "drop" })}>{t("Not needed")}</Button>
                        <Button onClick={() => show({ name: "edit", task })}>{t("Edit")}</Button>
                      </>
                    )}
                    {task.can_manage && !isOpen && (
                      <Button onClick={() => show({ name: "reopen" })}>{t("Open it again")}</Button>
                    )}
                    {task.can_finish && (
                      <Button variant="primary" onClick={() => show({ name: "done" })}>
                        {t("It is done")}
                      </Button>
                    )}
                  </div>
                )
              }
            />
            <Done message={done} />
            <div className="space-y-10">
              <div className="space-y-4">
                <Badge attention={isOpen && late}>{state}</Badge>
                <Facts
                  items={[
                    [t("By when"), formatDay(task.due_on)],
                    [t("Who does it"), task.assignee_name],
                    [t("Given by"), by(task.created_by, task.created_at)],
                    ...(task.closed_at
                      ? [[t("Closed"), by(task.closed_by, task.closed_at)] as [string, string]]
                      : []),
                    ...(task.source
                      ? [
                          [t("Decided in"), <Source key="from" task={task} />] as [
                            string,
                            React.ReactNode,
                          ],
                        ]
                      : []),
                  ]}
                />
                {task.details && <Prose>{task.details}</Prose>}
              </div>
              <Section
                title={t("What happened")}
                action={
                  acts &&
                  (task.can_manage || task.assignee_id === me.user.id) && (
                    <Button onClick={() => show({ name: "note" })}>{t("Write something")}</Button>
                  )
                }
              >
                <Panel>
                  <Timeline>
                    {[...task.history].reverse().map((event) => (
                      <Moment key={event.id} attention={event.kind === "reopened"}>
                        <p className="font-medium">{happened(event)}</p>
                        <p className="text-sm text-muted-foreground">
                          {by(event.created_by, event.created_at)}
                        </p>
                        {event.words && event.kind !== "moved" && <Prose>{event.words}</Prose>}
                      </Moment>
                    ))}
                    <Moment>
                      <p className="font-medium">{t("Task given")}</p>
                      <p className="text-sm text-muted-foreground">
                        {by(task.created_by, task.created_at)}
                      </p>
                    </Moment>
                  </Timeline>
                </Panel>
              </Section>
            </div>
            {open?.name === "edit" && (
              <FormDialog
                title={t("Edit task")}
                schema={taskForm}
                defaults={{
                  title: open.task.title,
                  details: open.task.details ?? "",
                  assignee_id: open.task.assignee_id,
                  due_on: open.task.due_on,
                }}
                save={t("Save changes")}
                onClose={close}
                onSave={async (body) => {
                  await call(
                    api.PATCH("/tasks/{officeTaskId}", {
                      params,
                      body: { ...body, version: open.task.version },
                    }),
                  );
                  await finish(t("Changes saved."));
                }}
              >
                {(form) => (
                  <TaskFields
                    form={form}
                    keeps={{ id: open.task.assignee_id, name: open.task.assignee_name }}
                  />
                )}
              </FormDialog>
            )}
            {open?.name === "note" && (
              <FormDialog
                title={t("Write something")}
                schema={z.object({ words: text(2000) })}
                defaults={{ words: "" }}
                save={t("Save")}
                onClose={close}
                onSave={async (body) => {
                  await call(api.POST("/tasks/{officeTaskId}/notes", { params, body }));
                  await finish(t("It was saved."));
                }}
              >
                {(form) => (
                  <TextArea
                    form={form}
                    name="words"
                    label={t("How far it is, or what is missing")}
                    rows={4}
                  />
                )}
              </FormDialog>
            )}
            {open?.name === "done" && (
              <WordsDialog
                title={t("Is this task done?")}
                label={t("What came of it (optional)")}
                save={t("It is done")}
                onClose={close}
                onSave={async (body) => {
                  await call(api.POST("/tasks/{officeTaskId}/done", { params, body }));
                  await finish(t("The task is done."));
                }}
              />
            )}
            {open?.name === "drop" && (
              <WordsDialog
                title={t("Is this task not needed any more?")}
                label={t("Why (optional)")}
                save={t("Not needed")}
                onClose={close}
                onSave={async (body) => {
                  await call(api.POST("/tasks/{officeTaskId}/drop", { params, body }));
                  await finish(t("The task was closed as no longer needed."));
                }}
              />
            )}
            {open?.name === "reopen" && (
              <WordsDialog
                title={t("Open this task again?")}
                label={t("Why (optional)")}
                save={t("Open it again")}
                onClose={close}
                onSave={async (body) => {
                  await call(api.POST("/tasks/{officeTaskId}/reopen", { params, body }));
                  await finish(t("The task is open again."));
                }}
              />
            )}
          </>
        );
      }}
    </Loaded>
  );
}

function Source({ task: { source } }: { task: Task }) {
  const name = source!.title ?? (source!.kind === "meeting" ? t("A meeting") : t("A resolution"));
  return source!.id ? (
    <Link href={`/${source!.kind}s/${source!.id}`} className="link">
      {name}
    </Link>
  ) : (
    name
  );
}

function happened({ kind, words }: Task["history"][number]): string {
  switch (kind) {
    case "note":
      return t("Somebody wrote");
    case "done":
      return t("Done");
    case "dropped":
      return t("No longer needed");
    case "reopened":
      return t("Opened again");
    case "moved": {
      const [from = "", to = ""] = (words ?? "").split(" ");
      return t("Moved from {from} to {to}", { from: formatDay(from), to: formatDay(to) });
    }
  }
}

const by = (name: string | null, when: string) =>
  t("{name}, {when}", { name, when: formatDateTime(when) });

function WordsDialog({
  title,
  label,
  save,
  onClose,
  onSave,
}: {
  title: string;
  label: string;
  save: string;
  onClose: () => void;
  onSave: (body: { words: string | null }) => Promise<unknown>;
}) {
  return (
    <FormDialog
      title={title}
      schema={z.object({ words: optionalText(2000) })}
      defaults={{ words: "" }}
      save={save}
      onClose={onClose}
      onSave={onSave}
    >
      {(form) => <TextArea form={form} name="words" label={label} rows={3} />}
    </FormDialog>
  );
}
