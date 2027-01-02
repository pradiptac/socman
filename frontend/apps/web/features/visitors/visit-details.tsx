"use client";

import { useQuery } from "@tanstack/react-query";

import { ActionDialog, Done, ReasonDialog } from "@/components/forms";
import { Moment, Timeline } from "@/components/timeline";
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
import { t } from "@/lib/language";
import { gateGoesOn, useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { Answer } from "./answer";
import { NamesOfGroup } from "./names-of-group";

export function VisitDetails({ id }: { id: string }) {
  const { me } = useCurrent();
  const path = { params: { path: { visitId: id } } };
  const query = useQuery({
    queryKey: ["visit", id],
    queryFn: async () => (await call(api.GET("/visits/{visitId}", path))).data,
    staleTime: 0,
    refetchInterval: (now) => (now.state.data?.status === "waiting" ? 5_000 : false),
  });
  const { open, done, show, close, finish } = useDialogs<{
    name: "approve" | "deny" | "stay";
  }>();
  return (
    <Loaded query={query}>
      {(visit) => {
        const answers = visit.can_answer && gateGoesOn(me);
        return (
          <>
            <PageHeader
              title={visit.visitor_name}
              intro={
                <Badge attention={visit.status === "waiting" || visit.too_long}>
                  {visit.too_long ? t("Inside for a long time") : visitStatus[visit.status]}
                </Badge>
              }
            />
            <Done message={done} />
            <div className="space-y-10">
              <Panel className="space-y-6 p-6">
                <Facts items={factsOf(visit)} />
                {visit.people && (
                  <NamesOfGroup
                    rows={visit.people.map((one) => [
                      one.name,
                      one.left_at ? t("left {when}", { when: atTime(one.left_at) }) : "",
                    ])}
                  />
                )}
                {visit.can_stay && gateGoesOn(me) && (
                  <div className="space-y-3 border-t border-border pt-6">
                    <p>
                      {visit.too_long
                        ? t(
                            "The gate still counts this visitor as inside. If they have left, tell the guard.",
                          )
                        : t(
                            "Does this visitor stay the night? Then nobody asks later why they are still inside.",
                          )}
                    </p>
                    <Button onClick={() => show({ name: "stay" })}>{t("Stays the night")}</Button>
                  </div>
                )}
                {answers && !visit.answer_needs_reason && (
                  <div className="space-y-3 border-t border-border pt-6">
                    <p className="text-lg font-medium">
                      {t(
                        "Shall the gate let {visitor_name} in? If nobody answers until {value}, the guard decides.",
                        { visitor_name: visit.visitor_name, value: atTime(visit.answer_by!) },
                      )}
                    </p>
                    <Answer visitId={id} name={visit.visitor_name} />
                  </div>
                )}
                {answers && visit.answer_needs_reason && (
                  <div className="space-y-3 border-t border-border pt-6">
                    <p>
                      {t(
                        "The household has been asked. You can answer for them if you know what they want.",
                      )}
                    </p>
                    <div className="flex flex-wrap gap-3">
                      <Button onClick={() => show({ name: "approve" })}>{t("Let in")}</Button>
                      <Button onClick={() => show({ name: "deny" })}>{t("Do not let in")}</Button>
                    </div>
                  </div>
                )}
              </Panel>
              <Section title={t("What happened")}>
                <Panel>
                  <Timeline>
                    {visit.events.map((event) => (
                      <Moment key={event.id} attention={!!event.flag}>
                        <p>
                          <span className="font-semibold">{eventKinds[event.kind]}</span>
                          <span className="text-muted-foreground">
                            {" "}
                            {[
                              atTime(event.occurred_at),
                              event.gate_name,
                              event.kind === "asked" && visit.kind === "scan"
                                ? t("by the visitor, with the code at the gate")
                                : event.actor_name,
                            ]
                              .filter(Boolean)
                              .join(", ")}
                          </span>
                        </p>
                        {event.reason && <p>“{reasonOf(event)}”</p>}
                        {event.offline && (
                          <p className="text-sm text-muted-foreground">
                            {t(
                              "Recorded without a connection, so nothing could be confirmed at that moment.",
                            )}
                          </p>
                        )}
                        {event.flag && (
                          <p className="mt-1">
                            <Badge attention>{flags[event.flag]}</Badge>
                          </p>
                        )}
                      </Moment>
                    ))}
                  </Timeline>
                </Panel>
              </Section>
            </div>
            {open?.name === "stay" && (
              <ActionDialog
                title={t("Does {visitor_name} stay the night?", {
                  visitor_name: visit.visitor_name,
                })}
                confirm={t("Stays the night")}
                tone="primary"
                onClose={close}
                onSave={async () => {
                  await call(api.POST("/visits/{visitId}/overnight", path));
                  await finish(
                    t("{visitor_name} stays the night.", { visitor_name: visit.visitor_name }),
                  );
                }}
              >
                <p>{t("Nobody is told any more that they are inside for a long time.")}</p>
              </ActionDialog>
            )}
            {(open?.name === "approve" || open?.name === "deny") && (
              <ReasonDialog
                title={
                  open.name === "approve"
                    ? t("Let in {visitor_name}?", { visitor_name: visit.visitor_name })
                    : t("Do not let in {visitor_name}?", { visitor_name: visit.visitor_name })
                }
                confirm={open.name === "approve" ? t("Let in") : t("Do not let in")}
                onClose={close}
                onSave={async (reason) => {
                  const request = { ...path, body: { reason } };
                  await call(
                    open.name === "approve"
                      ? api.POST("/visits/{visitId}/approve", request)
                      : api.POST("/visits/{visitId}/deny", request),
                  );
                  await finish(t("The gate has your answer."));
                }}
              >
                <p>{t("You answer in place of the household, so say why. They can read it.")}</p>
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
      [t("Visits"), visit.unit_code ?? (visit.kind === "society" ? t("The society") : null)],
      [t("Comes for"), visitPurposes[visit.purpose]],
      [t("How many"), people(visit.party_size)],
      [t("Vehicle"), visit.registration],
      [t("Parks at"), visit.parking],
      [t("Phone"), visit.phone],
      [t("Stays"), visit.overnight ? t("Overnight") : null],
      [t("Came in"), visit.entered_at && atTime(visit.entered_at)],
      [t("Left"), visit.left_at && atTime(visit.left_at)],
    ] as [string, string | null][]
  ).filter((fact): fact is [string, string] => !!fact[1]);
