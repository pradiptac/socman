"use client";

import { useQuery } from "@tanstack/react-query";

import { Done } from "@/components/forms";
import { Button, Empty, Loaded, Panel, Section } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { TaskRows } from "./list";
import { AddTask } from "./tasks";

/** What follows from a meeting or a resolution, for those who see tasks. */
export function DecidedTasks({ kind, id }: { kind: "meeting" | "resolution"; id: string }) {
  const { can, may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{ name: "add" }>();
  const sees = can("society.task.view");
  const tasks = useQuery({
    queryKey: ["tasks-from", kind, id],
    queryFn: async () =>
      (
        await (kind === "meeting"
          ? call(api.GET("/meetings/{meetingId}/tasks", { params: { path: { meetingId: id } } }))
          : call(
              api.GET("/resolutions/{resolutionId}/tasks", {
                params: { path: { resolutionId: id } },
              }),
            ))
      ).data,
    enabled: sees,
  });
  if (!sees) return null;
  return (
    <Section
      title={t("Tasks from this")}
      action={
        may("society.task.manage") && (
          <Button onClick={() => show({ name: "add" })}>{t("Add a task")}</Button>
        )
      }
    >
      <Done message={done} />
      <Loaded query={tasks}>
        {(list) => (
          <Panel>
            {list.tasks.length === 0 ? (
              <Empty>{t("No task came out of this yet.")}</Empty>
            ) : (
              <TaskRows tasks={list.tasks} today={list.today} />
            )}
          </Panel>
        )}
      </Loaded>
      {open && (
        <AddTask
          from={kind === "meeting" ? { meeting_id: id } : { resolution_id: id }}
          onClose={close}
          onDone={() => finish(t("The task was added. They were told."))}
        />
      )}
    </Section>
  );
}
