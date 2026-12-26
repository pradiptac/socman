"use client";

import { z } from "zod";

import { FormDialog, Input, Select, TextArea } from "@/components/forms";
import { choices, codesOf } from "@/features/property/words";
import { api, call } from "@/lib/api/client";
import { text } from "@/lib/forms";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

import { incidentKinds } from "./words";

const newIncident = z.object({
  category: z.enum(codesOf(incidentKinds)),
  title: text(120),
  description: text(4000),
  urgent: z.enum(["no", "yes"]).transform((answer) => answer === "yes"),
});

export function ReportIncident({
  gateId = null,
  onClose,
  onDone,
}: {
  /** Where it happened, for a guard. */
  gateId?: string | null;
  onClose: () => void;
  onDone: (id: string) => unknown;
}) {
  const { societyId } = useCurrent();
  return (
    <FormDialog
      title={t("Report an incident")}
      schema={newIncident}
      defaults={{ category: "damage", title: "", description: "", urgent: "no" }}
      save={t("Report")}
      onClose={onClose}
      onSave={async (values, key) => {
        const { data } = await call(
          api.POST("/societies/{societyId}/incidents", {
            params: { path: { societyId }, header: { "Idempotency-Key": key } },
            body: { ...values, gate_id: gateId },
          }),
        );
        await onDone(data.id);
      }}
    >
      {(form) => (
        <>
          <Select form={form} name="category" label={t("Kind")} options={choices(incidentKinds)} />
          <Input form={form} name="title" label={t("In a few words")} />
          <TextArea form={form} name="description" label={t("What happened")} rows={4} />
          <Select
            form={form}
            name="urgent"
            label={t("Does someone have to act now?")}
            hint={t(
              "Then the supervisors also get an email at once. If anyone is in danger, call the emergency services first.",
            )}
            options={[
              ["no", t("No")],
              ["yes", t("Yes, it is urgent")],
            ]}
          />
        </>
      )}
    </FormDialog>
  );
}
