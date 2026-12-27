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
                  {route.status === "closed" && <Badge>No longer walked</Badge>}{" "}
                  {route.due_minutes.length > 0
                    ? `Due every day at ${route.due_minutes.map(toTime).join(", ")}.`
                    : "It has no fixed time."}
                </>
              }
              action={
                manages && (
                  <div className="flex flex-wrap gap-3">
                    <Button onClick={() => show({ name: "change", route })}>Change</Button>
                    <Button variant="primary" onClick={() => show({ name: "point" })}>
                      <Plus aria-hidden />
                      Add a point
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
                title="Codes to print"
                action={
                  canPrint() && (
                    <Button variant="primary" className="print:hidden" onClick={print}>
                      Print the codes
                    </Button>
                  )
                }
              >
                <div className="space-y-4">
                  <div className="print:hidden">
                    <Notice tone="warning">
                      These codes are shown only until you leave this page. Put each one up where
                      guards can reach it and others hardly see it.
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
                          title={`QR code for ${code.name}`}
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
              <Section title="Points">
                <Panel>
                  {route.points.length === 0 ? (
                    <Empty>Add the places that a guard has to pass, such as the pump room.</Empty>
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
                                Make a new code<span className="sr-only"> for {point.name}</span>
                              </Button>
                              <Button
                                variant="quiet"
                                onClick={() => show({ name: "remove", point })}
                              >
                                Remove<span className="sr-only"> {point.name}</span>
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
                A scan shows that somebody had the code in front of the camera at that time. A
                photograph of the code would do as well, so look at a point yourself now and then.
              </p>
            </div>
          </div>

          {open?.name === "point" && (
            <FormDialog
              title="Add a point"
              schema={pointForm}
              defaults={{ name: "" }}
              save="Add point"
              onClose={close}
              onSave={async (body) => {
                const { data } = await call(
                  api.POST("/patrol-routes/{patrolRouteId}/points", { ...path, body }),
                );
                keep({ ...data, name: body.name });
                await finish(`${body.name} was added. Print its code before you leave this page.`);
              }}
            >
              {(form) => <Input form={form} name="name" label="Place" hint="Such as Pump room." />}
            </FormDialog>
          )}
          {open?.name === "change" && (
            <FormDialog
              title={`Change ${open.route.name}`}
              schema={changeForm}
              defaults={{
                name: open.route.name,
                due_minutes: open.route.due_minutes.map(toTime).join(", "),
                status: open.route.status,
              }}
              save="Save changes"
              onClose={close}
              onSave={async (body) => {
                await call(
                  api.PATCH("/patrol-routes/{patrolRouteId}", {
                    ...path,
                    body: { ...body, version: open.route.version },
                  }),
                );
                await finish("Changes saved.");
              }}
            >
              {(form) => (
                <>
                  <Input form={form} name="name" label="Name" />
                  <Input
                    form={form}
                    name="due_minutes"
                    label="When it is due each day (optional)"
                    hint="Such as 22:00, 01:00, 04:00. You are told if nobody starts within half an hour."
                  />
                  <Select
                    form={form}
                    name="status"
                    label="Is it walked?"
                    options={[
                      ["active", "Yes"],
                      ["closed", "No longer"],
                    ]}
                  />
                </>
              )}
            </FormDialog>
          )}
          {open?.name === "renew" && (
            <ActionDialog
              title={`Make a new code for ${open.point.name}?`}
              confirm="Make a new code"
              onClose={close}
              onSave={async () => {
                const { data } = await call(
                  api.POST("/patrol-points/{patrolPointId}/code", {
                    params: { path: { patrolPointId: open.point.id } },
                  }),
                );
                keep({ ...data, name: open.point.name });
                await finish(
                  `Print the new code for ${open.point.name} before you leave this page.`,
                );
              }}
            >
              <p>The printed one stops working at once.</p>
            </ActionDialog>
          )}
          {open?.name === "remove" && (
            <ActionDialog
              title={`Remove ${open.point.name}?`}
              confirm="Remove point"
              onClose={close}
              onSave={async () => {
                await call(
                  api.DELETE("/patrol-points/{patrolPointId}", {
                    params: { path: { patrolPointId: open.point.id } },
                  }),
                );
                setCodes((before) => before.filter((code) => code.id !== open.point.id));
                await finish(`${open.point.name} was removed.`);
              }}
            >
              <p>Guards no longer have to pass it. Earlier rounds stay as they are.</p>
            </ActionDialog>
          )}
        </>
      )}
    </Loaded>
  );
}
