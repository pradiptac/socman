"use client";

import { Plus } from "lucide-react";
import { useMutation, useQueryClient } from "@tanstack/react-query";

import { Badge, Button, Empty, FormError, Panel, Section } from "@/components/ui";
import { api, call, errorMessage, type Ticket, type TicketTask } from "@/lib/api/client";
import { t } from "@/lib/language";

import type { Step } from "./ticket-steps";
import { count, duration, results } from "./words";

/** The checklist, the time and the parts. Only those who work on it see them. */
export function WorkDone({
  ticket,
  work,
  may,
  onShow,
}: {
  ticket: Ticket;
  work: NonNullable<Ticket["work"]>;
  may: (action: Ticket["actions"][number]) => boolean;
  onShow: (step: Step) => void;
}) {
  const nothingYet = ticket.status === "open" || ticket.status === "assigned";
  const total = work.logs.reduce((sum, log) => sum + log.minutes, 0);
  return (
    <>
      {(work.tasks.length > 0 || may("add_task")) && (
        <Section
          title={t("Checklist")}
          action={
            may("add_task") && (
              <Button onClick={() => onShow({ name: "add_task" })}>
                <Plus aria-hidden />
                {t("Add a step")}
              </Button>
            )
          }
        >
          <Panel>
            {work.tasks.length === 0 ? (
              <Empty>{t("There is no checklist. Add steps if something has to be checked.")}</Empty>
            ) : (
              <>
                <ol className="divide-y divide-border">
                  {work.tasks.map((task) => (
                    <Task key={task.id} task={task} mayCheck={may("check")} onShow={onShow} />
                  ))}
                </ol>
                {nothingYet && may("start") && (
                  <p className="border-t border-border px-4 py-3 text-muted-foreground">
                    {t("Start the work to go through the steps.")}
                  </p>
                )}
              </>
            )}
          </Panel>
        </Section>
      )}
      {(work.logs.length > 0 || work.parts.length > 0 || may("log")) && (
        <Section
          title={t("Time and parts")}
          action={
            may("log") && (
              <>
                <Button onClick={() => onShow({ name: "log" })}>{t("Record time")}</Button>
                <Button onClick={() => onShow({ name: "part" })}>{t("Record parts")}</Button>
              </>
            )
          }
        >
          <Panel>
            {work.logs.length + work.parts.length === 0 ? (
              <Empty>{t("Nothing has been recorded yet.")}</Empty>
            ) : (
              <ul className="divide-y divide-border">
                {work.logs.map((log) => (
                  <li key={log.id} className="flex flex-wrap justify-between gap-x-6 px-4 py-3">
                    <span>
                      {log.name ?? t("Someone who left")}
                      {log.note && <span className="text-muted-foreground">, {log.note}</span>}
                    </span>
                    <span className="font-medium">{duration(log.minutes)}</span>
                  </li>
                ))}
                {work.logs.length > 1 && (
                  <li className="flex justify-between gap-6 px-4 py-3 font-medium">
                    <span>{t("All together")}</span>
                    <span>{duration(total)}</span>
                  </li>
                )}
                {work.parts.map((part) => (
                  <li key={part.id} className="flex flex-wrap justify-between gap-x-6 px-4 py-3">
                    <span>{part.name}</span>
                    <span className="font-medium">{count(part.quantity, part.unit)}</span>
                  </li>
                ))}
              </ul>
            )}
          </Panel>
        </Section>
      )}
    </>
  );
}

function Task({
  task,
  mayCheck,
  onShow,
}: {
  task: TicketTask;
  mayCheck: boolean;
  onShow: (step: Step) => void;
}) {
  const client = useQueryClient();
  const check = useMutation({
    mutationFn: (result: "ok" | "not_applicable") =>
      call(
        api.PATCH("/ticket-tasks/{taskId}", {
          params: { path: { taskId: task.id } },
          body: { result },
        }),
      ),
    onSuccess: () => client.invalidateQueries({ queryKey: ["ticket"] }),
  });
  const about = <span className="sr-only"> {t("for “{title}”", { title: task.title })}</span>;
  return (
    <li className="space-y-2 px-4 py-3">
      <p className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <span className="font-medium">{task.title}</span>
        {task.result && <Badge attention={task.result === "problem"}>{results[task.result]}</Badge>}
      </p>
      {task.note && <p>{task.note}</p>}
      {task.checked_by_name && (
        <p className="text-sm text-muted-foreground">
          {t("Checked by {checked_by_name}", { checked_by_name: task.checked_by_name })}
        </p>
      )}
      <FormError message={check.error ? errorMessage(check.error) : undefined} />
      {mayCheck && (
        <div className="flex flex-wrap gap-2">
          <Button
            busy={check.isPending && check.variables === "ok"}
            onClick={() => check.mutate("ok")}
          >
            {t("In order")}
            {about}
          </Button>
          <Button onClick={() => onShow({ name: "problem", task })}>
            {t("Something is wrong")}
            {about}
          </Button>
          <Button
            busy={check.isPending && check.variables === "not_applicable"}
            onClick={() => check.mutate("not_applicable")}
          >
            {t("Does not apply")}
            {about}
          </Button>
        </div>
      )}
    </li>
  );
}
