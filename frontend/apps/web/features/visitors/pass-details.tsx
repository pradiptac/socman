"use client";

import { useQuery } from "@tanstack/react-query";

import Link from "next/link";

import { ActionDialog, Done } from "@/components/forms";
import { Badge, Button, Facts, Loaded, PageHeader, Panel } from "@/components/ui";
import { passStatus, people, purposes } from "@/features/gate/words";
import { api, call, type GateCode } from "@/lib/api/client";
import { formatDateTime } from "@/lib/format";
import { t } from "@/lib/language";
import { gateGoesOn, useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { CodeDialog } from "./code";
import { NamesOfGroup } from "./names-of-group";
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
                [t("Visits"), pass.unit_code],
                [t("When"), whenOf(pass)],
                [t("How often"), pass.single_use ? t("One visit") : t("Several visits")],
                ...(pass.daily_code
                  ? ([[t("Code"), t("New code each day")]] satisfies [string, string][])
                  : []),
                [t("Comes for"), purposes[pass.purpose]],
                [t("How many"), people(pass.party_size)],
                ...(pass.registration
                  ? ([[t("Vehicle"), pass.registration]] satisfies [string, string][])
                  : []),
                ...(pass.phone ? ([[t("Phone"), pass.phone]] satisfies [string, string][]) : []),
                [t("Invited by"), `${pass.created_by_name}, ${formatDateTime(pass.created_at)}`],
              ]}
            />
            {pass.people && (
              <NamesOfGroup
                rows={pass.people.map((one) => [
                  one.name,
                  one.state === "inside"
                    ? t("inside")
                    : one.state === "gone"
                      ? t("came and left")
                      : "",
                ])}
              />
            )}
            {pass.work_id && (
              <p>
                <Link href={`/works/${pass.work_id}`} className="link">
                  {t("This pass belongs to renovation work")}
                </Link>
              </p>
            )}
            {pass.can_change && !pass.work_id && pass.status === "active" && gateGoesOn(me) && (
              <div className="flex flex-wrap gap-3">
                <Button onClick={() => show({ name: "renew" })}>
                  {pass.daily_code ? t("Make a new link") : t("Make a new code")}
                </Button>
                <Button variant="danger" onClick={() => show({ name: "cancel" })}>
                  {t("Cancel invitation")}
                </Button>
              </div>
            )}
          </Panel>
          {open?.name === "renew" && (
            <ActionDialog
              title={pass.daily_code ? t("Make a new link?") : t("Make a new code?")}
              confirm={pass.daily_code ? t("Make a new link") : t("Make a new code")}
              tone="primary"
              onClose={close}
              onSave={async () => {
                const { data } = await call(api.POST("/visitor-passes/{passId}/code", path));
                await finish(
                  pass.daily_code
                    ? t("There is a new link. The old one no longer works.")
                    : t("There is a new code. The old one no longer works."),
                  { name: "code", code: data },
                );
              }}
            >
              <p>
                {pass.daily_code
                  ? t("The link that {visitor_name} has now stops working.", {
                      visitor_name: pass.visitor_name,
                    })
                  : t("The code that {visitor_name} has now stops working.", {
                      visitor_name: pass.visitor_name,
                    })}
              </p>
            </ActionDialog>
          )}
          {open?.name === "code" && (
            <CodeDialog
              code={open.code}
              name={pass.visitor_name}
              about={t("You are invited to {society_name}: {value}.", {
                society_name: me.context.society_name,
                value: whenOf(pass),
              })}
              onClose={close}
            />
          )}
          {open?.name === "cancel" && (
            <ActionDialog
              title={t("Cancel the invitation of {visitor_name}?", {
                visitor_name: pass.visitor_name,
              })}
              confirm={t("Cancel invitation")}
              onClose={close}
              onSave={async () => {
                await call(api.POST("/visitor-passes/{passId}/revoke", path));
                await finish(t("The invitation was cancelled. The code no longer works."));
              }}
            >
              <p>{t("The gate will no longer let anyone in with this code.")}</p>
            </ActionDialog>
          )}
        </>
      )}
    </Loaded>
  );
}
