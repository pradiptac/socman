"use client";

import Link from "next/link";
import { useState } from "react";

import { Badge, Button, Empty, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { api, call, type TicketListItem } from "@/lib/api/client";
import { formatDateTime } from "@/lib/format";
import { onlyResident } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";
import { useAsked, useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { NewTicket } from "./new-ticket";
import { MaintenanceTabs } from "./tabs";
import { numbered, priorities, ticketStatus, timing, whereOf } from "./words";

export function useTickets(state: "open" | "ended", enabled = true) {
  const { societyId } = useCurrent();
  return usePages(
    ["tickets", societyId, state],
    (cursor) =>
      call(
        api.GET("/societies/{societyId}/tickets", {
          params: { path: { societyId }, query: { state, cursor } },
        }),
      ),
    enabled,
  );
}

/** The state of a request, and why it needs someone soon. */
export function TicketState({ ticket }: { ticket: TicketListItem }) {
  const { me } = useCurrent();
  const ended = ticket.ended_at !== null;
  const asks = ticket.status === "done" && onlyResident(me);
  return (
    <span className="inline-flex flex-wrap gap-2">
      <Badge attention={asks}>{asks ? "Is it solved?" : ticketStatus[ticket.status]}</Badge>
      {!ended && ticket.priority !== "normal" && (
        <Badge attention>{priorities[ticket.priority]}</Badge>
      )}
      {!ended && ticket.late && <Badge attention>Late</Badge>}
    </span>
  );
}

export function TicketList({
  rows,
  what = "place",
}: {
  rows: TicketListItem[];
  /** What tells the entries apart: where they are, or on the page of one place, who works on them. */
  what?: "place" | "person";
}) {
  return (
    <ul className="divide-y divide-border">
      {rows.map((ticket) => (
        <li
          key={ticket.id}
          className={`px-4 py-3 ${ticket.late && !ticket.ended_at ? "border-l-4 border-warning" : ""}`}
        >
          <p className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <Link href={`/maintenance/${ticket.id}`} className="link">
              {ticket.title}
            </Link>
            <TicketState ticket={ticket} />
          </p>
          <p className="text-sm text-muted-foreground">
            {[
              numbered(ticket),
              what === "place" && whereOf(ticket),
              ticket.assignee_name && `with ${ticket.assignee_name}`,
              formatDateTime(ticket.created_at),
            ]
              .filter(Boolean)
              .join(", ")}
          </p>
          <p className="text-sm">{timing(ticket)}</p>
        </li>
      ))}
    </ul>
  );
}

export function Tickets() {
  const { me, may, can } = useCurrent();
  const [state, setState] = useState<"open" | "ended">("open");
  const { open, show, close } = useDialogs<{ name: "new" }>(
    useAsked("new") && may("maintenance.ticket.create") ? { name: "new" } : undefined,
  );
  const tickets = useTickets(state);
  const own = onlyResident(me);
  const team = can("maintenance.ticket.assign");
  return (
    <>
      <MaintenanceTabs />
      <PageHeader
        title={own ? "Maintenance" : "Requests"}
        intro={
          own
            ? "Ask for a repair in your home or a shared place, and see how far it is."
            : team
              ? "Everything that residents and staff asked for, the newest first."
              : "The requests that you may see, the newest first."
        }
        action={
          may("maintenance.ticket.create") && (
            <Button variant="primary" onClick={() => show({ name: "new" })}>
              Ask for a repair
            </Button>
          )
        }
      />
      <select
        aria-label="Which requests"
        className="control mb-4 max-w-xs"
        value={state}
        onChange={(event) => setState(event.target.value as typeof state)}
      >
        <option value="open">Not closed yet</option>
        <option value="ended">Closed and cancelled</option>
      </select>
      <Loaded query={tickets}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                {state === "ended"
                  ? "Nothing has been closed yet."
                  : own
                    ? "You have no open request. When something is broken, ask for a repair."
                    : "There is no open request."}
              </Empty>
            ) : (
              <TicketList rows={rows} />
            )}
            <LoadMore query={tickets} />
          </Panel>
        )}
      </Loaded>
      {open && <NewTicket onClose={close} />}
    </>
  );
}
