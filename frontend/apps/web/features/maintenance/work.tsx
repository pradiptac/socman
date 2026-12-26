"use client";

import { useQuery } from "@tanstack/react-query";

import { Button, Empty, Loaded, PageHeader, Panel, Section } from "@/components/ui";
import { api, call, type TicketListItem } from "@/lib/api/client";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { NewTicket } from "./new-ticket";
import { MaintenanceTabs } from "./tabs";
import { TicketList } from "./tickets";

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

const parts: { title: string; holds: (ticket: TicketListItem) => boolean }[] = [
  { title: "Nobody has it yet", holds: (ticket) => ticket.status === "open" },
  { title: "To start", holds: (ticket) => ticket.status === "assigned" },
  { title: "In progress", holds: (ticket) => ticket.status === "started" },
  { title: "Waiting to be confirmed", holds: (ticket) => ticket.status === "done" },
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
        title="Work"
        intro={
          can("maintenance.ticket.assign")
            ? "What is not finished, the most pressing first."
            : "What you were given and is not finished, the most pressing first."
        }
        action={
          may("maintenance.ticket.create") && (
            <Button variant="primary" onClick={() => show({ name: "new" })}>
              Ask for a repair
            </Button>
          )
        }
      />
      <Loaded query={work}>
        {(rows) =>
          rows.length === 0 ? (
            <Panel>
              <Empty>There is nothing to do at the moment.</Empty>
            </Panel>
          ) : (
            <div className="space-y-10">
              {parts.map(({ title, holds }) => {
                const some = rows.filter(holds);
                if (some.length === 0) return null;
                return (
                  <Section key={title} title={`${title} (${some.length})`}>
                    <Panel>
                      <TicketList rows={some} />
                    </Panel>
                  </Section>
                );
              })}
              {rows.length === shownAtMost && (
                <p className="text-muted-foreground">
                  These are the {shownAtMost} most pressing. All of them are under “Requests”.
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
