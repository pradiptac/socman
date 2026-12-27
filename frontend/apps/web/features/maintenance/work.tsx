"use client";

import { useQuery } from "@tanstack/react-query";

import { Button, Empty, Loaded, PageHeader, Panel } from "@/components/ui";
import { api, call, type TicketListItem } from "@/lib/api/client";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { NewTicket } from "./new-ticket";
import { MaintenanceTabs } from "./tabs";
import { TicketCards } from "./tickets";

export function useWork(enabled = true) {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["work", societyId],
    queryFn: async () =>
      (await call(api.GET("/societies/{societyId}/work", { params: { path: { societyId } } })))
        .data,
    refetchInterval: 60_000,
    enabled,
  });
}

/** The API sends no more. */
const shownAtMost = 200;

const parts: { title: string; look: string; holds: (ticket: TicketListItem) => boolean }[] = [
  {
    get title() {
      return t("Nobody has it yet");
    },
    look: "bg-sun-soft/50 [--dot:var(--color-chart-3)]",
    holds: (ticket) => ticket.status === "open",
  },
  {
    get title() {
      return t("To start");
    },
    look: "bg-iris-soft/50 [--dot:var(--color-chart-4)]",
    holds: (ticket) => ticket.status === "assigned",
  },
  {
    get title() {
      return t("In progress");
    },
    look: "bg-sky-soft/50 [--dot:var(--color-chart-2)]",
    holds: (ticket) => ticket.status === "started",
  },
  {
    get title() {
      return t("Waiting to be confirmed");
    },
    look: "bg-mint-soft/50 [--dot:var(--color-chart-1)]",
    holds: (ticket) => ticket.status === "done",
  },
];

/** What is not finished, by what it waits for. Within each part the most pressing comes first. */
export function Work() {
  const { may, can } = useCurrent();
  const { open, show, close } = useDialogs<{ name: "new" }>();
  const work = useWork();
  return (
    <>
      <MaintenanceTabs />
      <PageHeader
        title={t("Work")}
        intro={
          can("maintenance.ticket.assign")
            ? t("What is not finished, the most pressing first.")
            : t("What you were given and is not finished, the most pressing first.")
        }
        action={
          may("maintenance.ticket.create") && (
            <Button variant="primary" onClick={() => show({ name: "new" })}>
              {t("Ask for a repair")}
            </Button>
          )
        }
      />
      <Loaded query={work}>
        {(rows) =>
          rows.length === 0 ? (
            <Panel>
              <Empty>{t("There is nothing to do at the moment.")}</Empty>
            </Panel>
          ) : (
            <div className="space-y-6">
              <div className="grid items-start gap-4 lg:auto-cols-fr lg:grid-flow-col">
                {parts.map(({ title, look, holds }) => {
                  const some = rows.filter(holds);
                  if (some.length === 0) return null;
                  return (
                    <section key={title} className={`min-w-0 rounded-xl p-3 ${look}`}>
                      <h2 className="mb-3 flex items-center gap-2 px-1 text-base sm:text-base">
                        <span aria-hidden className="size-2.5 rounded-full bg-(--dot)" />
                        {title}
                        <span className="ml-auto rounded-full bg-card px-2 text-sm leading-6 font-medium">
                          {some.length}
                        </span>
                      </h2>
                      <TicketCards rows={some} />
                    </section>
                  );
                })}
              </div>
              {rows.length === shownAtMost && (
                <p className="text-muted-foreground">
                  {t(
                    "These are the {shownAtMost} most pressing. All of them are under “Requests”.",
                    { shownAtMost },
                  )}
                </p>
              )}
            </div>
          )
        }
      </Loaded>
      {open && <NewTicket onClose={close} />}
    </>
  );
}
