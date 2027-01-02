"use client";

import { useQuery } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import { useState } from "react";

import { Done, FormDialog } from "@/components/forms";
import { Button, Empty, Loaded, LoadMore, PageHeader, Panel, Section } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { TaskRows } from "./list";
import { TaskFields, taskForm } from "./task-form";

/** Who does what by when. Only the office and the committee see it. */
export function Tasks() {
  const { me, societyId, may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{ name: "add" }>();
  const [mine, setMine] = useState(false);
  const [old, setOld] = useState(false);
  const params = { path: { societyId } };
  const tasks = useQuery({
    queryKey: ["tasks", societyId],
    queryFn: async () => (await call(api.GET("/societies/{societyId}/tasks", { params }))).data,
  });
  const closed = usePages(
    ["closed-tasks", societyId],
    (cursor) =>
      call(
        api.GET("/societies/{societyId}/closed-tasks", {
          params: { ...params, query: { cursor } },
        }),
      ),
    old,
  );
  return (
    <>
      <PageHeader
        title={t("Tasks")}
        intro={t(
          "Who does what, and by when. Only the office and the committee see this, residents do not.",
        )}
        action={
          may("society.task.manage") && (
            <Button variant="primary" onClick={() => show({ name: "add" })}>
              <Plus aria-hidden />
              {t("Add a task")}
            </Button>
          )
        }
      />
      <Done message={done} />
      <label className="mb-4 flex min-h-11 w-fit items-center gap-3">
        <input
          type="checkbox"
          className="size-5 accent-primary"
          checked={mine}
          onChange={(event) => setMine(event.target.checked)}
        />
        {t("Only mine")}
      </label>
      <Loaded query={tasks}>
        {({ today, tasks: all }) => {
          const rows = all.filter((task) => !mine || task.assignee_id === me.user.id);
          const late = rows.filter((task) => task.due_on < today);
          const next = rows.filter((task) => task.due_on >= today);
          return (
            <div className="space-y-10">
              {late.length > 0 && (
                <Section title={t("Late ({count})", { count: late.length })}>
                  <Panel>
                    <TaskRows tasks={late} today={today} />
                  </Panel>
                </Section>
              )}
              <Section title={t("Open")}>
                <Panel>
                  {next.length === 0 ? (
                    <Empty>
                      {late.length > 0 ? t("Nothing else is open.") : t("Nothing is open.")}
                    </Empty>
                  ) : (
                    <TaskRows tasks={next} today={today} />
                  )}
                </Panel>
              </Section>
              {old ? (
                <Section title={t("Closed")}>
                  <Loaded query={closed}>
                    {(finished) => (
                      <Panel>
                        {finished.length === 0 ? (
                          <Empty>{t("No task was closed yet.")}</Empty>
                        ) : (
                          <TaskRows tasks={finished} today={today} />
                        )}
                        <LoadMore query={closed} />
                      </Panel>
                    )}
                  </Loaded>
                </Section>
              ) : (
                <Button onClick={() => setOld(true)}>{t("Show closed tasks of everybody")}</Button>
              )}
            </div>
          );
        }}
      </Loaded>
      {open && (
        <AddTask onClose={close} onDone={() => finish(t("The task was added. They were told."))} />
      )}
    </>
  );
}

export function AddTask({
  from = {},
  onClose,
  onDone,
}: {
  /** Where it was decided. */
  from?: { meeting_id?: string; resolution_id?: string };
  onClose: () => void;
  onDone: () => Promise<unknown>;
}) {
  const { societyId } = useCurrent();
  return (
    <FormDialog
      title={t("Add a task")}
      schema={taskForm}
      defaults={{ title: "", details: "", assignee_id: "", due_on: "" }}
      save={t("Add task")}
      onClose={onClose}
      onSave={async (body, key) => {
        await call(
          api.POST("/societies/{societyId}/tasks", {
            params: { path: { societyId }, header: { "Idempotency-Key": key } },
            body: { ...body, ...from },
          }),
        );
        await onDone();
      }}
    >
      {(form) => <TaskFields form={form} />}
    </FormDialog>
  );
}
