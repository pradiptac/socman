import Link from "next/link";
import type { ReactNode } from "react";

import { Badge } from "@/components/ui";
import type { TaskListItem } from "@/lib/api/client";
import { formatDate, formatDay } from "@/lib/format";
import { t } from "@/lib/language";

/** How far off the day is, in words. Both are days of the society. */
export function dueWords(dueOn: string, today: string): [words: string, late: boolean] {
  const days = Math.round((Date.parse(dueOn) - Date.parse(today)) / 86_400_000);
  if (days < -1) return [t("{days} days late", { days: -days }), true];
  if (days === -1) return [t("1 day late"), true];
  if (days === 0) return [t("Due today"), true];
  return [t("until {day}", { day: formatDay(dueOn) }), false];
}

export function TaskRows({ tasks, today }: { tasks: TaskListItem[]; today: string }) {
  return (
    <ul className="divide-y divide-border">
      {tasks.map((task) => {
        const [words, late] = dueWords(task.due_on, today);
        let state: ReactNode = late ? <Badge attention>{words}</Badge> : words;
        if (task.status === "done") {
          state = t("Done on {day}", { day: formatDate(task.closed_at!) });
        } else if (task.status === "dropped") {
          state = t("No longer needed since {day}", { day: formatDate(task.closed_at!) });
        }
        return (
          <li key={task.id} className="px-4 py-3">
            <Link href={`/tasks/${task.id}`} className="link font-semibold break-words">
              {task.title}
            </Link>
            <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted-foreground">
              <span>{task.assignee_name}</span>
              <span>{state}</span>
            </p>
          </li>
        );
      })}
    </ul>
  );
}
