"use client";

import { Plus } from "lucide-react";
import Link from "next/link";
import { z } from "zod";

import { Done, FormDialog, Input, Select } from "@/components/forms";
import { Badge, Button, Empty, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { atTime, helperKinds } from "@/features/gate/words";
import { choices, codesOf } from "@/features/property/words";
import { unitChoices, useMyRecord } from "@/features/residents/use-my-record";
import { api, call, type GateCode } from "@/lib/api/client";
import { chosen, optionalText, text } from "@/lib/forms";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { CodeDialog } from "./code";
import { HelpTabs } from "./find-help";

const newHelper = z.object({
  unit_id: chosen(say("Choose a unit.")),
  name: text(120),
  kind: z.enum(codesOf(helperKinds)),
  phone: optionalText(30),
});

type Added = { name: string; code: GateCode };

export function Helpers() {
  const { me, can, may, societyId } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<
    { name: "add" } | { name: "code"; added: Added }
  >();
  const helpers = usePages(["helpers", societyId], (cursor) =>
    call(
      api.GET("/societies/{societyId}/helpers", {
        params: { path: { societyId }, query: { cursor } },
      }),
    ),
  );
  const lives = can("resident.self.view");
  return (
    <>
      <HelpTabs />
      <PageHeader
        title={t("Household help")}
        intro={
          can("security.blocklist.manage")
            ? t("People who regularly work for households here.")
            : t(
                "People who regularly work for you. With their code they come in on any day, and you see when they came.",
              )
        }
        action={
          lives &&
          may("resident.helper.manage") && (
            <Button variant="primary" onClick={() => show({ name: "add" })}>
              <Plus aria-hidden />
              {t("Add someone")}
            </Button>
          )
        }
      />
      <Done message={done} />
      <Loaded query={helpers}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("Nobody is registered yet.")}</Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Name")}</th>
                    <th scope="col">{t("Works for")}</th>
                    <th scope="col">{t("Now")}</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((helper) => (
                    <tr key={helper.id}>
                      <td>
                        <Link href={`/helpers/${helper.id}`} className="link">
                          {helper.name}
                        </Link>
                        <p className="text-sm text-muted-foreground">{helperKinds[helper.kind]}</p>
                      </td>
                      <td data-label={t("Works for")}>
                        {helper.engagements.map((e) => e.unit_code).join(", ") || t("Nobody now")}
                      </td>
                      <td data-label={t("Now")}>
                        {helper.blocked ? (
                          <Badge attention>{t("Is not let in")}</Badge>
                        ) : helper.inside_since ? (
                          t("Inside since {value}", { value: atTime(helper.inside_since) })
                        ) : (
                          t("Not here")
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={helpers} />
          </Panel>
        )}
      </Loaded>
      {open?.name === "add" && (
        <AddHelper
          onClose={close}
          onDone={(name, code) =>
            code
              ? finish(t("{name} is registered.", { name }), {
                  name: "code",
                  added: { name, code },
                })
              : finish(
                  t("{name} already works here for others. The code they have works for you too.", {
                    name,
                  }),
                )
          }
        />
      )}
      {open?.name === "code" && (
        <CodeDialog
          code={open.added.code}
          name={open.added.name}
          about={t("This is your code for {society_name}. Keep it for every working day.", {
            society_name: me.context.society_name,
          })}
          onClose={close}
        />
      )}
    </>
  );
}

function AddHelper({
  onClose,
  onDone,
}: {
  onClose: () => void;
  onDone: (name: string, code: GateCode | null) => Promise<unknown>;
}) {
  const mine = useMyRecord();
  const units = unitChoices(mine.data?.units ?? []);
  if (!mine.data) return null;
  return (
    <FormDialog
      title={t("Add someone who works for you")}
      schema={newHelper}
      defaults={{
        unit_id: units.length === 1 ? units[0]![0] : "",
        name: "",
        kind: "cleaner",
        phone: "",
      }}
      save={t("Make a code")}
      onClose={onClose}
      onSave={async ({ unit_id, ...body }) => {
        const { data } = await call(
          api.POST("/units/{unitId}/helpers", { params: { path: { unitId: unit_id } }, body }),
        );
        await onDone(body.name, data.code);
      }}
    >
      {(form) => (
        <>
          {units.length !== 1 && (
            <Select
              form={form}
              name="unit_id"
              label={t("In which unit")}
              empty={t("Choose a unit")}
              options={units}
            />
          )}
          <Input form={form} name="name" label={t("Name")} />
          <Select form={form} name="kind" label={t("Work")} options={choices(helperKinds)} />
          <Input
            form={form}
            name="phone"
            type="tel"
            label={t("Phone (optional)")}
            hint={t(
              "If they already work here for a neighbour, the number tells us it is the same person.",
            )}
          />
        </>
      )}
    </FormDialog>
  );
}
