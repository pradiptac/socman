"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";

import { ActionDialog, Done, ReasonDialog } from "@/components/forms";
import { Button, Empty, Facts, Loaded, Notice, PageHeader, Panel, Section } from "@/components/ui";
import { atTime, helperKinds } from "@/features/gate/words";
import { relationTo, useMyRecord } from "@/features/residents/use-my-record";
import { api, call, type GateCode, type Helper } from "@/lib/api/client";
import { formatDate } from "@/lib/format";
import { t } from "@/lib/language";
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
  const mine = useMyRecord();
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
                <p className="font-semibold">
                  {t("The gate does not let {name} in.", { name: helper.name })}
                </p>
                {helper.blocked_reason && <p>{helper.blocked_reason}</p>}
              </Notice>
            )}
            <Panel className="space-y-6 p-6">
              <Facts
                items={[
                  [
                    t("Now"),
                    helper.inside_since
                      ? t("Inside since {value}", { value: atTime(helper.inside_since) })
                      : t("Not here"),
                  ],
                  [t("Registered"), formatDate(helper.created_at)],
                  ...(helper.phone
                    ? ([[t("Phone"), helper.phone]] satisfies [string, string][])
                    : []),
                ]}
              />
              {writes && (helper.can_renew || helper.can_block) && (
                <div className="flex flex-wrap gap-3">
                  {helper.can_renew && (
                    <Button onClick={() => show({ name: "renew" })}>{t("Make a new code")}</Button>
                  )}
                  {helper.can_block && !helper.blocked && (
                    <Button variant="danger" onClick={() => show({ name: "block" })}>
                      {t("Stop letting in")}
                    </Button>
                  )}
                  {helper.can_block && helper.blocked && (
                    <Button onClick={() => show({ name: "unblock" })}>{t("Let in again")}</Button>
                  )}
                </div>
              )}
            </Panel>
            <Section title={t("Works for")}>
              <Panel>
                {helper.engagements.length === 0 ? (
                  <Empty>{t("Nobody at the moment.")}</Empty>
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
                            {t("since {since}", { since: formatDate(work.since) })}
                          </span>
                        </span>
                        <span className="flex flex-wrap items-center gap-x-4">
                          {helper.can_change && relationTo(mine.data, work.unit_id).livesHere && (
                            <Link href={`/helper-pay/${work.id}`} className="link">
                              {t("Days and pay")}
                              <span className="sr-only">
                                {" "}
                                {t("in {unit_code}", { unit_code: work.unit_code })}
                              </span>
                            </Link>
                          )}
                          {writes && helper.can_change && (
                            <Button variant="quiet" onClick={() => show({ name: "end", work })}>
                              {t("No longer works here")}
                              <span className="sr-only">
                                {" "}
                                {t("in {unit_code}", { unit_code: work.unit_code })}
                              </span>
                            </Button>
                          )}
                        </span>
                      </li>
                    ))}
                  </ul>
                )}
              </Panel>
            </Section>
            <Section title={t("The last 31 days")}>
              <Panel>
                {helper.days.length === 0 ? (
                  <Empty>{t("Has not come in this time.")}</Empty>
                ) : (
                  <table className="table">
                    <thead>
                      <tr>
                        <th scope="col">{t("Came")}</th>
                        <th scope="col">{t("Left")}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {helper.days.map((visit) => (
                        <tr key={visit.visit_id}>
                          <td data-label={t("Came")}>{atTime(visit.entered_at)}</td>
                          <td data-label={t("Left")}>
                            {visit.left_at ? atTime(visit.left_at) : t("Still inside")}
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
              title={t("Make a new code?")}
              confirm={t("Make a new code")}
              tone="primary"
              onClose={close}
              onSave={async () => {
                const { data } = await call(api.POST("/helpers/{helperId}/code", path));
                await finish(t("There is a new code. The old one no longer works."), {
                  name: "code",
                  code: data,
                });
              }}
            >
              <p>
                {t("The code that {name} has now stops working, for every household.", {
                  name: helper.name,
                })}
              </p>
            </ActionDialog>
          )}
          {open?.name === "code" && (
            <CodeDialog
              code={open.code}
              name={helper.name}
              about={t("This is your code for {society_name}. Keep it for every working day.", {
                society_name: me.context.society_name,
              })}
              onClose={close}
            />
          )}
          {open?.name === "end" && (
            <ActionDialog
              title={t("{name} no longer works in {unit_code}?", {
                name: helper.name,
                unit_code: open.work.unit_code,
              })}
              confirm={t("End")}
              onClose={close}
              onSave={async () => {
                await call(
                  api.POST("/helper-engagements/{engagementId}/end", {
                    params: { path: { engagementId: open.work.id } },
                  }),
                );
                await finish(
                  t("{name} no longer works in {unit_code}.", {
                    name: helper.name,
                    unit_code: open.work.unit_code,
                  }),
                );
              }}
            >
              <p>{t("If nobody else here employs them, the gate no longer lets them in.")}</p>
            </ActionDialog>
          )}
          {open?.name === "block" && (
            <ReasonDialog
              title={t("Stop letting in {name}?", { name: helper.name })}
              confirm={t("Stop letting in")}
              onClose={close}
              onSave={async (reason) => {
                await call(api.POST("/helpers/{helperId}/block", { ...path, body: { reason } }));
                await finish(t("The gate no longer lets {name} in.", { name: helper.name }));
              }}
            >
              <p>
                {t(
                  "This counts for every household. They see that {name} is not let in, but not your reason.",
                  { name: helper.name },
                )}
              </p>
            </ReasonDialog>
          )}
          {open?.name === "unblock" && (
            <ActionDialog
              title={t("Let {name} in again?", { name: helper.name })}
              confirm={t("Let in again")}
              tone="primary"
              onClose={close}
              onSave={async () => {
                await call(api.POST("/helpers/{helperId}/unblock", path));
                await finish(t("The gate lets {name} in again.", { name: helper.name }));
              }}
            >
              <p>{t("Their code works again.")}</p>
            </ActionDialog>
          )}
        </>
      )}
    </Loaded>
  );
}
