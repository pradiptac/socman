"use client";

import { useQuery } from "@tanstack/react-query";

import { ActionDialog, Done, ReasonDialog } from "@/components/forms";
import { Button, Empty, Facts, Loaded, Notice, PageHeader, Panel, Section } from "@/components/ui";
import { atTime, helperKinds } from "@/features/gate/words";
import { api, call, type GateCode, type Helper } from "@/lib/api/client";
import { formatDate } from "@/lib/format";
import { gateGoesOn, useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { CodeDialog } from "./code";

type Open =
  | { name: "renew" | "block" | "unblock" }
  | { name: "end"; work: Helper["engagements"][number] }
  | { name: "code"; code: GateCode };

export function HelperDetails({ id }: { id: string }) {
  const { me } = useCurrent();
  const path = { params: { path: { helperId: id } } };
  const query = useQuery({
    queryKey: ["helper", id],
    queryFn: async () => (await call(api.GET("/helpers/{helperId}", path))).data,
  });
  const { open, done, show, close, finish } = useDialogs<Open>();
  const writes = gateGoesOn(me);
  return (
    <Loaded query={query}>
      {(helper) => (
        <>
          <PageHeader title={helper.name} intro={helperKinds[helper.kind]} />
          <Done message={done} />
          <div className="space-y-10">
            {helper.blocked && (
              <Notice tone="error">
                <p className="font-semibold">The gate does not let {helper.name} in.</p>
                {helper.blocked_reason && <p>{helper.blocked_reason}</p>}
              </Notice>
            )}
            <Panel className="space-y-6 p-6">
              <Facts
                items={[
                  [
                    "Now",
                    helper.inside_since
                      ? `Inside since ${atTime(helper.inside_since)}`
                      : "Not here",
                  ],
                  ["Registered", formatDate(helper.created_at)],
                  ...(helper.phone ? ([["Phone", helper.phone]] satisfies [string, string][]) : []),
                ]}
              />
              {writes && (helper.can_renew || helper.can_block) && (
                <div className="flex flex-wrap gap-3">
                  {helper.can_renew && (
                    <Button onClick={() => show({ name: "renew" })}>Make a new code</Button>
                  )}
                  {helper.can_block && !helper.blocked && (
                    <Button variant="danger" onClick={() => show({ name: "block" })}>
                      Stop letting in
                    </Button>
                  )}
                  {helper.can_block && helper.blocked && (
                    <Button onClick={() => show({ name: "unblock" })}>Let in again</Button>
                  )}
                </div>
              )}
            </Panel>
            <Section title="Works for">
              <Panel>
                {helper.engagements.length === 0 ? (
                  <Empty>Nobody at the moment.</Empty>
                ) : (
                  <ul className="divide-y divide-border">
                    {helper.engagements.map((work) => (
                      <li
                        key={work.id}
                        className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-3"
                      >
                        <span>
                          <span className="font-semibold">{work.unit_code}</span>{" "}
                          <span className="text-muted-foreground">
                            since {formatDate(work.since)}
                          </span>
                        </span>
                        {writes && helper.can_change && (
                          <Button variant="quiet" onClick={() => show({ name: "end", work })}>
                            No longer works here
                            <span className="sr-only"> in {work.unit_code}</span>
                          </Button>
                        )}
                      </li>
                    ))}
                  </ul>
                )}
              </Panel>
            </Section>
            <Section title="The last 31 days">
              <Panel>
                {helper.days.length === 0 ? (
                  <Empty>Has not come in this time.</Empty>
                ) : (
                  <table className="table">
                    <thead>
                      <tr>
                        <th scope="col">Came</th>
                        <th scope="col">Left</th>
                      </tr>
                    </thead>
                    <tbody>
                      {helper.days.map((visit) => (
                        <tr key={visit.visit_id}>
                          <td data-label="Came">{atTime(visit.entered_at)}</td>
                          <td data-label="Left">
                            {visit.left_at ? atTime(visit.left_at) : "Still inside"}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </Panel>
            </Section>
          </div>
          {open?.name === "renew" && (
            <ActionDialog
              title="Make a new code?"
              confirm="Make a new code"
              tone="primary"
              onClose={close}
              onSave={async () => {
                const { data } = await call(api.POST("/helpers/{helperId}/code", path));
                await finish("There is a new code. The old one no longer works.", {
                  name: "code",
                  code: data,
                });
              }}
            >
              <p>The code that {helper.name} has now stops working, for every household.</p>
            </ActionDialog>
          )}
          {open?.name === "code" && (
            <CodeDialog
              code={open.code}
              name={helper.name}
              about={`This is your code for ${me.context.society_name}. Keep it for every working day.`}
              onClose={close}
            />
          )}
          {open?.name === "end" && (
            <ActionDialog
              title={`${helper.name} no longer works in ${open.work.unit_code}?`}
              confirm="End"
              onClose={close}
              onSave={async () => {
                await call(
                  api.POST("/helper-engagements/{engagementId}/end", {
                    params: { path: { engagementId: open.work.id } },
                  }),
                );
                await finish(`${helper.name} no longer works in ${open.work.unit_code}.`);
              }}
            >
              <p>If nobody else here employs them, the gate no longer lets them in.</p>
            </ActionDialog>
          )}
          {open?.name === "block" && (
            <ReasonDialog
              title={`Stop letting in ${helper.name}?`}
              confirm="Stop letting in"
              onClose={close}
              onSave={async (reason) => {
                await call(api.POST("/helpers/{helperId}/block", { ...path, body: { reason } }));
                await finish(`The gate no longer lets ${helper.name} in.`);
              }}
            >
              <p>
                This counts for every household. They see that {helper.name} is not let in, but not
                your reason.
              </p>
            </ReasonDialog>
          )}
          {open?.name === "unblock" && (
            <ActionDialog
              title={`Let ${helper.name} in again?`}
              confirm="Let in again"
              tone="primary"
              onClose={close}
              onSave={async () => {
                await call(api.POST("/helpers/{helperId}/unblock", path));
                await finish(`The gate lets ${helper.name} in again.`);
              }}
            >
              <p>Their code works again.</p>
            </ActionDialog>
          )}
        </>
      )}
    </Loaded>
  );
}
