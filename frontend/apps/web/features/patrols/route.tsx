"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { QRCodeSVG } from "qrcode.react";
import { useState } from "react";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, Select } from "@/components/forms";
import { Badge, Button, Empty, Loaded, Notice, PageHeader, Panel, Section } from "@/components/ui";
import { toTime } from "@/features/visitors/schedule";
import { api, call, type PatrolPoint, type PatrolRouteItem } from "@/lib/api/client";
import { canPrint, print } from "@/lib/app";
import { text } from "@/lib/forms";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { routeForm } from "./patrols";
import { pointCode } from "./words";

const pointForm = z.object({ name: text(60) });
const changeForm = routeForm.extend({ status: z.enum(["active", "closed"]) });

type Open =
  | { name: "point" }
  | { name: "change"; route: PatrolRouteItem }
  | { name: "renew" | "remove"; point: PatrolPoint };

export function PatrolRouteDetails({ id }: { id: string }) {
  const { may, me } = useCurrent();
  const manages = may("security.patrol.manage");
  const { open, done, show, close, finish } = useDialogs<Open>();
  // Codes are told once, so they wait here until somebody has printed them.
  const [codes, setCodes] = useState<{ id: string; name: string; token: string }[]>([]);
  const path = { params: { path: { patrolRouteId: id } } };
  const query = useQuery({
    queryKey: ["patrol-route", id],
    queryFn: async () => (await call(api.GET("/patrol-routes/{patrolRouteId}", path))).data,
  });
  const keep = (code: (typeof codes)[number]) =>
    setCodes((before) => [...before.filter((other) => other.id !== code.id), code]);
  return (
    <Loaded query={query}>
      {(route) => (
        <>
          <div className="print:hidden">
            <PageHeader
              title={route.name}
              intro={
                <>
                  {route.status === "closed" && <Badge>{t("No longer walked")}</Badge>}{" "}
                  {route.due_minutes.length > 0
                    ? t("Due every day at {value}.", {
                        value: route.due_minutes.map(toTime).join(", "),
                      })
                    : t("It has no fixed time.")}
                </>
              }
              action={
                manages && (
                  <div className="flex flex-wrap gap-3">
                    <Button onClick={() => show({ name: "change", route })}>{t("Change")}</Button>
                    <Button variant="primary" onClick={() => show({ name: "point" })}>
                      <Plus aria-hidden />
                      {t("Add a point")}
                    </Button>
                  </div>
                )
              }
            />
            <Done message={done} />
          </div>
          <div className="space-y-10">
            {codes.length > 0 && (
              <Section
                title={t("Codes to print")}
                action={
                  canPrint() && (
                    <Button variant="primary" className="print:hidden" onClick={print}>
                      {t("Print the codes")}
                    </Button>
                  )
                }
              >
                <div className="space-y-4">
                  <div className="print:hidden">
                    <Notice tone="warning">
                      {t(
                        "These codes are shown only until you leave this page. Put each one up where guards can reach it and others hardly see it.",
                      )}
                    </Notice>
                  </div>
                  <ul className="grid gap-6 sm:grid-cols-2">
                    {codes.map((code) => (
                      <li
                        key={code.id}
                        className="break-inside-avoid rounded-lg border border-border bg-card p-6 text-center"
                      >
                        <QRCodeSVG
                          value={pointCode(code.token)}
                          size={208}
                          marginSize={2}
                          title={t("QR code for {name}", { name: code.name })}
                          className="mx-auto"
                        />
                        <p className="mt-3 text-xl font-semibold">{code.name}</p>
                        <p className="text-sm text-muted-foreground">
                          {route.name}, {me.context.society_name}
                        </p>
                      </li>
                    ))}
                  </ul>
                </div>
              </Section>
            )}
            <div className="print:hidden">
              <Section title={t("Points")}>
                <Panel>
                  {route.points.length === 0 ? (
                    <Empty>
                      {t("Add the places that a guard has to pass, such as the pump room.")}
                    </Empty>
                  ) : (
                    <ol className="divide-y divide-border">
                      {route.points.map((point) => (
                        <li
                          key={point.id}
                          className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-2"
                        >
                          <span className="text-lg font-medium">{point.name}</span>
                          {manages && (
                            <span className="flex flex-wrap gap-x-4">
                              <Button
                                variant="quiet"
                                onClick={() => show({ name: "renew", point })}
                              >
                                {t("Make a new code")}
                                <span className="sr-only">
                                  {" "}
                                  {t("for {name}", { name: point.name })}
                                </span>
                              </Button>
                              <Button
                                variant="quiet"
                                onClick={() => show({ name: "remove", point })}
                              >
                                {t("Remove")}
                                <span className="sr-only"> {point.name}</span>
                              </Button>
                            </span>
                          )}
                        </li>
                      ))}
                    </ol>
                  )}
                </Panel>
              </Section>
              <p className="mt-4 max-w-prose text-sm text-muted-foreground">
                {t(
                  "A scan shows that somebody had the code in front of the camera at that time. A photograph of the code would do as well, so look at a point yourself now and then.",
                )}
              </p>
            </div>
          </div>

          {open?.name === "point" && (
            <FormDialog
              title={t("Add a point")}
              schema={pointForm}
              defaults={{ name: "" }}
              save={t("Add point")}
              onClose={close}
              onSave={async (body) => {
                const { data } = await call(
                  api.POST("/patrol-routes/{patrolRouteId}/points", { ...path, body }),
                );
                keep({ ...data, name: body.name });
                await finish(
                  t("{name} was added. Print its code before you leave this page.", {
                    name: body.name,
                  }),
                );
              }}
            >
              {(form) => (
                <Input form={form} name="name" label={t("Place")} hint={t("Such as Pump room.")} />
              )}
            </FormDialog>
          )}
          {open?.name === "change" && (
            <FormDialog
              title={t("Change {name}", { name: open.route.name })}
              schema={changeForm}
              defaults={{
                name: open.route.name,
                due_minutes: open.route.due_minutes.map(toTime).join(", "),
                status: open.route.status,
              }}
              save={t("Save changes")}
              onClose={close}
              onSave={async (body) => {
                await call(
                  api.PATCH("/patrol-routes/{patrolRouteId}", {
                    ...path,
                    body: { ...body, version: open.route.version },
                  }),
                );
                await finish(t("Changes saved."));
              }}
            >
              {(form) => (
                <>
                  <Input form={form} name="name" label={t("Name")} />
                  <Input
                    form={form}
                    name="due_minutes"
                    label={t("When it is due each day (optional)")}
                    hint={t(
                      "Such as 22:00, 01:00, 04:00. You are told if nobody starts within half an hour.",
                    )}
                  />
                  <Select
                    form={form}
                    name="status"
                    label={t("Is it walked?")}
                    options={[
                      ["active", t("Yes")],
                      ["closed", t("No longer")],
                    ]}
                  />
                </>
              )}
            </FormDialog>
          )}
          {open?.name === "renew" && (
            <ActionDialog
              title={t("Make a new code for {name}?", { name: open.point.name })}
              confirm={t("Make a new code")}
              onClose={close}
              onSave={async () => {
                const { data } = await call(
                  api.POST("/patrol-points/{patrolPointId}/code", {
                    params: { path: { patrolPointId: open.point.id } },
                  }),
                );
                keep({ ...data, name: open.point.name });
                await finish(
                  t("Print the new code for {name} before you leave this page.", {
                    name: open.point.name,
                  }),
                );
              }}
            >
              <p>{t("The printed one stops working at once.")}</p>
            </ActionDialog>
          )}
          {open?.name === "remove" && (
            <ActionDialog
              title={t("Remove {name}?", { name: open.point.name })}
              confirm={t("Remove point")}
              onClose={close}
              onSave={async () => {
                await call(
                  api.DELETE("/patrol-points/{patrolPointId}", {
                    params: { path: { patrolPointId: open.point.id } },
                  }),
                );
                setCodes((before) => before.filter((code) => code.id !== open.point.id));
                await finish(t("{name} was removed.", { name: open.point.name }));
              }}
            >
              <p>{t("Guards no longer have to pass it. Earlier rounds stay as they are.")}</p>
            </ActionDialog>
          )}
        </>
      )}
    </Loaded>
  );
}
