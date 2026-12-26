"use client";

import { useQuery } from "@tanstack/react-query";

import { ActionDialog, Done } from "@/components/forms";
import { Badge, Button, Facts, Loaded, PageHeader, Panel } from "@/components/ui";
import { passStatus, people, purposes } from "@/features/gate/words";
import { api, call, type GateCode } from "@/lib/api/client";
import { formatDateTime } from "@/lib/format";
import { gateGoesOn, useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { CodeDialog } from "./code";
import { whenOf } from "./schedule";

export function PassDetails({ id }: { id: string }) {
  const { me } = useCurrent();
  const path = { params: { path: { passId: id } } };
  const query = useQuery({
    queryKey: ["pass", id],
    queryFn: async () => (await call(api.GET("/visitor-passes/{passId}", path))).data,
  });
  const { open, done, show, close, finish } = useDialogs<
    { name: "renew" | "cancel" } | { name: "code"; code: GateCode }
  >();
  return (
    <Loaded query={query}>
      {(pass) => (
        <>
          <PageHeader title={pass.visitor_name} intro={<Badge>{passStatus[pass.status]}</Badge>} />
          <Done message={done} />
          <Panel className="space-y-6 p-6">
            <Facts
              items={[
                ["Visits", pass.unit_code],
                ["When", whenOf(pass)],
                ["How often", pass.single_use ? "One visit" : "Several visits"],
                ["Comes for", purposes[pass.purpose]],
                ["How many", people(pass.party_size)],
                ...(pass.registration
                  ? ([["Vehicle", pass.registration]] satisfies [string, string][])
                  : []),
                ...(pass.phone ? ([["Phone", pass.phone]] satisfies [string, string][]) : []),
                ["Invited by", `${pass.created_by_name}, ${formatDateTime(pass.created_at)}`],
              ]}
            />
            {pass.can_change && pass.status === "active" && gateGoesOn(me) && (
              <div className="flex flex-wrap gap-3">
                <Button onClick={() => show({ name: "renew" })}>Make a new code</Button>
                <Button variant="danger" onClick={() => show({ name: "cancel" })}>
                  Cancel invitation
                </Button>
              </div>
            )}
          </Panel>
          {open?.name === "renew" && (
            <ActionDialog
              title="Make a new code?"
              confirm="Make a new code"
              tone="primary"
              onClose={close}
              onSave={async () => {
                const { data } = await call(api.POST("/visitor-passes/{passId}/code", path));
                await finish("There is a new code. The old one no longer works.", {
                  name: "code",
                  code: data,
                });
              }}
            >
              <p>The code that {pass.visitor_name} has now stops working.</p>
            </ActionDialog>
          )}
          {open?.name === "code" && (
            <CodeDialog
              code={open.code}
              name={pass.visitor_name}
              about={`You are invited to ${me.context.society_name}: ${whenOf(pass)}.`}
              onClose={close}
            />
          )}
          {open?.name === "cancel" && (
            <ActionDialog
              title={`Cancel the invitation of ${pass.visitor_name}?`}
              confirm="Cancel invitation"
              onClose={close}
              onSave={async () => {
                await call(api.POST("/visitor-passes/{passId}/revoke", path));
                await finish("The invitation was cancelled. The code no longer works.");
              }}
            >
              <p>The gate will no longer let anyone in with this code.</p>
            </ActionDialog>
          )}
        </>
      )}
    </Loaded>
  );
}
