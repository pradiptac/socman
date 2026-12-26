"use client";

import Link from "next/link";
import { useState } from "react";

import { Done, FormDialog, TextArea } from "@/components/forms";
import { Badge, Button, Empty, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { api, call, type GateEvent } from "@/lib/api/client";
import { text } from "@/lib/forms";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";
import { z } from "zod";

import { atTime, eventKinds, flags, reasonOf } from "./words";

const review = z.object({ note: text(1000) });

export function useGateEvents(toReview: boolean, enabled = true) {
  const { societyId } = useCurrent();
  return usePages(
    ["gate-events", societyId, toReview],
    (cursor) =>
      call(
        api.GET("/societies/{societyId}/gate-events", {
          params: { path: { societyId }, query: { to_review: toReview || undefined, cursor } },
        }),
      ),
    enabled,
  );
}

export function GateLog() {
  const { me, may } = useCurrent();
  const [toReview, setToReview] = useState(true);
  const events = useGateEvents(toReview);
  const { open, done, show, close, finish } = useDialogs<{ name: "review"; event: GateEvent }>();
  const tab = (value: boolean, label: string) => (
    <Button
      aria-pressed={toReview === value}
      className="aria-pressed:border-primary aria-pressed:bg-primary aria-pressed:text-white"
      onClick={() => setToReview(value)}
    >
      {label}
    </Button>
  );
  return (
    <>
      <PageHeader
        title="Gate log"
        intro="Everything that happened at the gates. Nobody can change or remove an entry."
      />
      <Done message={done} />
      <div className="mb-4 flex flex-wrap gap-3">
        {tab(true, "To review")}
        {tab(false, "Everything")}
      </div>
      <Loaded query={events}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                {toReview
                  ? "Nothing waits for a review. Exceptions that guards make appear here."
                  : "Nothing has happened at the gates yet."}
              </Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((event) => (
                  <li key={event.id} className="space-y-1 px-4 py-3">
                    <div className="flex flex-wrap items-start justify-between gap-x-6 gap-y-2">
                      <div className="min-w-0 space-y-1">
                        <p>
                          <span className="font-semibold">{eventKinds[event.kind]}</span>
                          {event.visitor_name && (
                            <>
                              {": "}
                              <Link href={`/visits/${event.visit_id}`} className="link">
                                {event.visitor_name}
                              </Link>
                            </>
                          )}
                          {event.unit_code && ` (${event.unit_code})`}
                        </p>
                        <p className="text-sm text-muted-foreground">
                          {[atTime(event.occurred_at), event.gate_name, event.actor_name]
                            .filter(Boolean)
                            .join(", ")}
                        </p>
                        {event.reason && <p>“{reasonOf(event)}”</p>}
                        {event.device_name && (
                          <p className="text-sm text-muted-foreground">
                            Recorded on {event.device_name} without a connection and sent{" "}
                            {atTime(event.received_at)}.
                          </p>
                        )}
                        {event.flag && (
                          <p>
                            <Badge attention={!event.review}>{flags[event.flag]}</Badge>
                          </p>
                        )}
                      </div>
                      {event.flag &&
                        !event.review &&
                        may("security.override.review") &&
                        event.actor_name !== me.user.display_name && (
                          <Button onClick={() => show({ name: "review", event })}>
                            Review
                            <span className="sr-only"> {event.visitor_name ?? "this entry"}</span>
                          </Button>
                        )}
                    </div>
                    {event.review && (
                      <p className="rounded-md bg-muted px-3 py-2">
                        {event.review.note}
                        <span className="block text-sm text-muted-foreground">
                          Reviewed by {event.review.by}, {atTime(event.review.at)}
                        </span>
                      </p>
                    )}
                  </li>
                ))}
              </ul>
            )}
            <LoadMore query={events} />
          </Panel>
        )}
      </Loaded>
      {open && (
        <FormDialog
          title="Review this exception"
          schema={review}
          defaults={{ note: "" }}
          save="Record review"
          onClose={close}
          onSave={async (body) => {
            await call(
              api.POST("/gate-events/{eventId}/review", {
                params: { path: { eventId: open.event.id } },
                body,
              }),
            );
            await finish("The review was recorded.");
          }}
        >
          {(form) => (
            <>
              <p>
                {flags[open.event.flag!]}
                {open.event.reason && `: “${open.event.reason}”`}
              </p>
              <TextArea form={form} name="note" label="What you found" rows={3} />
            </>
          )}
        </FormDialog>
      )}
    </>
  );
}
