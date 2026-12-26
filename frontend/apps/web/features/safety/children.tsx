"use client";

import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, Select, Tick } from "@/components/forms";
import { Button, Empty, Loaded, Panel, Section } from "@/components/ui";
import { atTime } from "@/features/gate/words";
import { unitChoices, useMyRecord } from "@/features/residents/use-my-record";
import { api, ApiError, call, type ChildAlert } from "@/lib/api/client";
import { chosen, text } from "@/lib/forms";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

const childForm = z.object({
  unit_id: chosen(say("Choose a unit.")),
  child_name: text(60),
  is_parent: z.boolean().refine((is) => is, say("Only a parent or guardian can turn this on.")),
});

/** Children whose parents want to hear when they leave without an adult. Nothing is on by itself. */
export function Children() {
  const { may, societyId } = useCurrent();
  const mine = useMyRecord();
  const units = unitChoices(mine.data?.units ?? []);
  const { open, done, show, close, finish } = useDialogs<
    { name: "add"; units: [string, string][] } | { name: "stop"; child: ChildAlert }
  >();
  const homes = useQuery({
    queryKey: ["child-alerts", societyId, units.map(([id]) => id)],
    queryFn: async () => {
      const found = await Promise.all(
        units.map(async ([unitId, code]) => {
          try {
            const path = { params: { path: { unitId } } };
            const { data } = await call(api.GET("/units/{unitId}/child-alerts", path));
            return { unitId, code, children: data };
          } catch (error) {
            // An owner of a rented flat does not live there.
            if (error instanceof ApiError && [403, 404].includes(error.status)) return null;
            throw error;
          }
        }),
      );
      return found.filter((home) => home !== null);
    },
    enabled: mine.data !== undefined,
  });
  if (!mine.data || homes.data?.length === 0) return null;
  const changes = may("security.child_alert.manage");
  return (
    <Section
      title={t("When a child leaves alone")}
      action={
        changes &&
        homes.data && (
          <Button
            onClick={() =>
              show({
                name: "add",
                units: homes.data.map(({ unitId, code }): [string, string] => [unitId, code]),
              })
            }
          >
            {t("Add a child")}
          </Button>
        )
      }
    >
      <div className="space-y-4">
        <p className="max-w-prose">
          {t(
            "The guard asks a child who leaves without an adult for the name and the flat, and records it. Everybody who lives with the child is then told. The guard does not hold the child back, and may miss one when many people pass.",
          )}
        </p>
        <Done message={done} />
        <Loaded query={homes}>
          {(rows) => {
            const children = rows.flatMap((home) => home.children);
            return (
              <Panel>
                {children.length === 0 ? (
                  <Empty>{t("This is not turned on for any child.")}</Empty>
                ) : (
                  <ul className="divide-y divide-border">
                    {children.map((child) => (
                      <li
                        key={child.id}
                        className="flex flex-wrap items-center justify-between gap-x-6 px-4 py-3"
                      >
                        <div>
                          <p className="text-lg font-semibold">{child.child_name}</p>
                          <p className="text-sm text-muted-foreground">
                            {child.exits.length === 0
                              ? t("Has not left alone in the last seven days.")
                              : t("Left alone: {value}", {
                                  value: child.exits
                                    .map((exit) => `${atTime(exit.left_at)}, ${exit.gate_name}`)
                                    .join("; "),
                                })}
                          </p>
                        </div>
                        {changes && (
                          <Button variant="quiet" onClick={() => show({ name: "stop", child })}>
                            {t("Turn off")}
                            <span className="sr-only">
                              {" "}
                              {t("for {child_name}", { child_name: child.child_name })}
                            </span>
                          </Button>
                        )}
                      </li>
                    ))}
                  </ul>
                )}
              </Panel>
            );
          }}
        </Loaded>
      </div>
      {open?.name === "add" && (
        <FormDialog
          title={t("Be told when a child leaves alone")}
          schema={childForm}
          defaults={{
            unit_id: open.units.length === 1 ? open.units[0]![0] : "",
            child_name: "",
            is_parent: false,
          }}
          save={t("Turn on")}
          onClose={close}
          onSave={async ({ unit_id, ...body }) => {
            await call(
              api.POST("/units/{unitId}/child-alerts", {
                params: { path: { unitId: unit_id } },
                body,
              }),
            );
            await finish(
              t("You are told when {child_name} leaves alone.", { child_name: body.child_name }),
            );
          }}
        >
          {(form) => (
            <>
              {open.units.length > 1 && (
                <Select
                  form={form}
                  name="unit_id"
                  label={t("In which unit")}
                  empty={t("Choose a unit")}
                  options={open.units}
                />
              )}
              <Input
                form={form}
                name="child_name"
                label={t("What the child is called")}
                hint={t("Guards see this name when they choose your unit. A first name is enough.")}
              />
              <Tick
                form={form}
                name="is_parent"
                label={t("I am a parent or guardian of this child.")}
              />
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "stop" && (
        <ActionDialog
          title={t("Turn this off for {child_name}?", { child_name: open.child.child_name })}
          confirm={t("Turn off")}
          tone="primary"
          onClose={close}
          onSave={async () => {
            await call(
              api.DELETE("/child-alerts/{childAlertId}", {
                params: { path: { childAlertId: open.child.id } },
              }),
            );
            await finish(
              t("Nobody is told any more when {child_name} leaves.", {
                child_name: open.child.child_name,
              }),
            );
          }}
        >
          <p>{t("Guards no longer see the name. You can turn it on again at any time.")}</p>
        </ActionDialog>
      )}
    </Section>
  );
}
