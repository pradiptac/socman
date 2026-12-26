"use client";

import Link from "next/link";
import { z } from "zod";

import { Done, FormDialog, Input, Select, TextArea } from "@/components/forms";
import { Badge, Button, Empty, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { unitChoices, useMyRecord } from "@/features/residents/use-my-record";
import { api, call } from "@/lib/api/client";
import { day, optionalDay, optionalText, text } from "@/lib/forms";
import { formatDay, today } from "@/lib/format";
import { say, t } from "@/lib/language";
import { onlyResident } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { materialStatus } from "./words";

export function useMaterial(enabled = true) {
  const { societyId } = useCurrent();
  return usePages(
    ["material", societyId],
    (cursor) =>
      call(
        api.GET("/societies/{societyId}/material-passes", {
          params: { path: { societyId }, query: { cursor } },
        }),
      ),
    enabled,
  );
}

const ofSociety = "society";

export function Material() {
  const { me, may } = useCurrent();
  const passes = useMaterial();
  const { open, done, show, close, finish } = useDialogs<{ name: "add" }>();
  return (
    <>
      <PageHeader
        title={t("Things that leave")}
        intro={t("Guards let furniture, machines and other large things out only with a pass.")}
        action={
          may("security.material.approve") && (
            <Button variant="primary" onClick={() => show({ name: "add" })}>
              {t("Make a pass")}
            </Button>
          )
        }
      />
      <Done message={done} />
      <Loaded query={passes}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("There are no passes yet.")}</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Things")}</th>
                    <th scope="col">{t("Of")}</th>
                    <th scope="col">{t("Day")}</th>
                    <th scope="col">{t("Now")}</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((pass) => (
                    <tr key={pass.id}>
                      <td>
                        <Link href={`/material/${pass.id}`} className="link break-words">
                          {pass.items}
                        </Link>
                        <p className="text-sm text-muted-foreground">
                          {t("Taken by {carrier_name}", { carrier_name: pass.carrier_name })}
                        </p>
                      </td>
                      <td data-label={t("Of")}>{pass.unit_code ?? t("The society")}</td>
                      <td data-label={t("Day")}>{formatDay(pass.leaves_on)}</td>
                      <td data-label={t("Now")}>
                        <Badge attention={pass.status === "waiting" || pass.late}>
                          {pass.late ? t("Not back yet") : materialStatus[pass.status]}
                        </Badge>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={passes} />
          </Panel>
        )}
      </Loaded>
      {open && <NewPass office={!onlyResident(me)} onClose={close} onDone={finish} />}
    </>
  );
}

const passForm = z
  .object({
    whose: z.string().min(1, say("Choose whose things they are.")),
    items: text(1000),
    carrier_name: text(120),
    registration: optionalText(20),
    leaves_on: day,
    back_by: optionalDay,
  })
  .refine((v) => !v.back_by || v.back_by >= v.leaves_on, {
    path: ["back_by"],
    error: () => t("Choose a day that is not before they leave."),
  });

function NewPass({
  office,
  onClose,
  onDone,
}: {
  office: boolean;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const { can, societyId } = useCurrent();
  const mine = useMyRecord();
  if (can("resident.self.view") && !mine.data) return null;
  const whose = unitChoices(mine.data?.units ?? []);
  if (office) whose.push([ofSociety, t("The society")]);
  return (
    <FormDialog
      title={t("Make a pass for things")}
      schema={passForm}
      defaults={{
        whose: whose.length === 1 ? whose[0]![0] : "",
        items: "",
        carrier_name: "",
        registration: "",
        leaves_on: today(),
        back_by: "",
      }}
      save={t("Make the pass")}
      onClose={onClose}
      onSave={async ({ whose, ...body }, key) => {
        await call(
          api.POST("/societies/{societyId}/material-passes", {
            params: { path: { societyId }, header: { "Idempotency-Key": key } },
            body: { ...body, unit_id: whose === ofSociety ? null : whose },
          }),
        );
        await onDone(t("The guards can see the pass. Nobody has to carry a paper."));
      }}
    >
      {(form) => (
        <>
          {whose.length !== 1 && (
            <Select
              form={form}
              name="whose"
              label={t("Whose things")}
              empty={t("Choose")}
              options={whose}
            />
          )}
          <TextArea
            form={form}
            name="items"
            label={t("What leaves")}
            hint={t("Such as “1 cupboard, 2 chairs”. The guard compares it.")}
            rows={3}
          />
          <Input form={form} name="carrier_name" label={t("Who takes them")} />
          <Input
            form={form}
            name="registration"
            autoCapitalize="characters"
            label={t("Vehicle (optional)")}
          />
          <div className="grid gap-4 sm:grid-cols-2">
            <Input
              form={form}
              name="leaves_on"
              type="date"
              min={today()}
              label={t("They leave on")}
            />
            <Input
              form={form}
              name="back_by"
              type="date"
              min={form.watch("leaves_on")}
              label={t("Back by (optional)")}
            />
          </div>
        </>
      )}
    </FormDialog>
  );
}
