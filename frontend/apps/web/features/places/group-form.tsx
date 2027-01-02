"use client";

import { z } from "zod";

import { FormDialog, Input } from "@/components/forms";
import { api, call, type PlaceGroup } from "@/lib/api/client";
import { text, wholeNumber } from "@/lib/forms";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

const groupForm = z.object({
  name: text(80),
  max_per_month: wholeNumber(100).refine((n) => n > 0, say("Enter a number from 1 to 100.")),
});

/** One limit for places that are alike. */
export function GroupForm({
  group,
  onClose,
  onDone,
}: {
  group?: PlaceGroup;
  onClose: () => void;
  onDone: () => Promise<unknown>;
}) {
  const { societyId } = useCurrent();
  return (
    <FormDialog
      title={group ? t("Edit {name}", { name: group.name }) : t("Add a limit for similar places")}
      schema={groupForm}
      defaults={{ name: group?.name ?? "", max_per_month: String(group?.max_per_month ?? 4) }}
      save={group ? t("Save changes") : t("Add limit")}
      onClose={onClose}
      onSave={async (body) => {
        await call(
          group
            ? api.PATCH("/place-groups/{placeGroupId}", {
                params: { path: { placeGroupId: group.id } },
                body: { ...body, version: group.version },
              })
            : api.POST("/societies/{societyId}/place-groups", {
                params: { path: { societyId } },
                body,
              }),
        );
        await onDone();
      }}
    >
      {(form) => (
        <>
          <Input form={form} name="name" label={t("Name")} hint={t("Such as Tennis courts.")} />
          <Input
            form={form}
            name="max_per_month"
            inputMode="numeric"
            label={t("Bookings of one home in a month")}
            hint={t("All these places counted together. A limit of a single place counts as well.")}
          />
        </>
      )}
    </FormDialog>
  );
}
