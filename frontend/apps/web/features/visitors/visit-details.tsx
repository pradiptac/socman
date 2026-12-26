"use client";

import { useQuery } from "@tanstack/react-query";

import { Done, ReasonDialog } from "@/components/forms";
import { Badge, Button, Facts, Loaded, PageHeader, Panel, Section } from "@/components/ui";
import {
  atTime,
  eventKinds,
  flags,
  people,
  reasonOf,
  visitPurposes,
  visitStatus,
} from "@/features/gate/words";
import { api, call, type Visit } from "@/lib/api/client";
import { gateGoesOn, useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { Answer } from "./answer";

export function VisitDetails({ id }: { id: string }) {
  const { me } = useCurrent();
  const path = { params: { path: { visitId: id } } };
  const query = useQuery({
    queryKey: ["visit", id],
    queryFn: async () => (await call(api.GET("/visits/{visitId}", path))).data,
    staleTime: 0,
    refetchInterval: (now) => (now.state.data?.status === "waiting" ? 5_000 : false),
  });
  const { open, done, show, close, finish } = useDialogs<{ name: "approve" | "deny" }>();
  return (
    <Loaded query={query}>
      {(visit) => {
        const answers = visit.can_answer && gateGoesOn(me);
        return (
          <>
            <PageHeader
              title={visit.visitor_name}
              intro={
                <Badge attention={visit.status === "waiting"}>{visitStatus[visit.status]}</Badge>
              }
            />
            <Done message={done} />
            <div className="space-y-10">
              <Panel className="space-y-6 p-6">
                <Facts items={factsOf(visit)} />
                {answers && !visit.answer_needs_reason && (
                  <div className="space-y-3 border-t border-line pt-6">
                    <p className="text-lg font-medium">
                      Shall the gate let {visit.visitor_name} in? If nobody answers until{" "}
                      {atTime(visit.answer_by!)}, the guard decides.
                    </p>
                    <Answer visitId={id} name={visit.visitor_name} />
                  </div>
                )}
                {answers && visit.answer_needs_reason && (
                  <div className="space-y-3 border-t border-line pt-6">
                    <p>
                      The household has been asked. You can answer for them if you know what they
                      want.
                    </p>
                    <div className="flex flex-wrap gap-3">
                      <Button onClick={() => show({ name: "approve" })}>Let in</Button>
                      <Button onClick={() => show({ name: "deny" })}>Do not let in</Button>
                    </div>
                  </div>
                )}
              </Panel>
              <Section title="What happened">
                <Panel>
                  <ol className="divide-y divide-line">
                    {visit.events.map((event) => (
                      <li key={event.id} className="px-4 py-3">
                        <p>
                          <span className="font-semibold">{eventKinds[event.kind]}</span>
                          <span className="text-muted">
                            {" "}
                            {[atTime(event.occurred_at), event.gate_name, event.actor_name]
                              .filter(Boolean)
                              .join(", ")}
                          </span>
                        </p>
                        {event.reason && <p>“{reasonOf(event)}”</p>}
                        {event.offline && (
                          <p className="text-sm text-muted">
                            Recorded without a connection, so nothing could be confirmed at that
                            moment.
                          </p>
                        )}
                        {event.flag && (
                          <p className="mt-1">
                            <Badge attention>{flags[event.flag]}</Badge>
                          </p>
                        )}
                      </li>
                    ))}
                  </ol>
                </Panel>
              </Section>
            </div>
            {open && (
              <ReasonDialog
                title={
                  open.name === "approve"
                    ? `Let in ${visit.visitor_name}?`
                    : `Do not let in ${visit.visitor_name}?`
                }
                confirm={open.name === "approve" ? "Let in" : "Do not let in"}
                onClose={close}
                onSave={async (reason) => {
                  const request = { ...path, body: { reason } };
                  await call(
                    open.name === "approve"
                      ? api.POST("/visits/{visitId}/approve", request)
                      : api.POST("/visits/{visitId}/deny", request),
                  );
                  await finish("The gate has your answer.");
                }}
              >
                <p>You answer in place of the household, so say why. They can read it.</p>
              </ReasonDialog>
            )}
          </>
        );
      }}
    </Loaded>
  );
}

const factsOf = (visit: Visit): [string, string][] =>
  (
    [
      ["Visits", visit.unit_code],
      ["Comes for", visitPurposes[visit.purpose]],
      ["How many", people(visit.party_size)],
      ["Vehicle", visit.registration],
      ["Phone", visit.phone],
      ["Came in", visit.entered_at && atTime(visit.entered_at)],
      ["Left", visit.left_at && atTime(visit.left_at)],
    ] as [string, string | null][]
  ).filter((fact): fact is [string, string] => !!fact[1]);
