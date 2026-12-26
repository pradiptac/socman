"use client";

import { z } from "zod";

import { FormDialog, Input, TextArea } from "@/components/forms";
import { api, call, type SafetySettings } from "@/lib/api/client";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

/** Reads one number from each line, such as "Ambulance: 108". */
export function readNumbers(typed: string): SafetySettings["numbers"] | undefined {
  const lines = typed
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean);
  const numbers = lines.map((line) => {
    const at = line.lastIndexOf(":");
    return { name: line.slice(0, at).trim(), phone: line.slice(at + 1).trim(), found: at > 0 };
  });
  if (numbers.some((n) => !n.found || !n.name || !/^\+?[\d\s-]{3,30}$/.test(n.phone))) return;
  return numbers.map(({ name, phone }) => ({ name, phone }));
}

const settingsForm = z.object({
  long_stay_hours: z
    .string()
    .trim()
    .regex(/^\d*$/, say("Enter from 1 to 72 hours."))
    .transform((typed) => (typed ? Number(typed) : null))
    .refine(
      (hours) => hours === null || (hours >= 1 && hours <= 72),
      say("Enter from 1 to 72 hours."),
    ),
  numbers: z.string().transform((typed, ctx) => {
    const numbers = readNumbers(typed);
    if (numbers && numbers.length <= 10) return numbers;
    ctx.addIssue({
      code: "custom",
      message: numbers
        ? t("Ten numbers are enough.")
        : t("Write a name, a colon and the number on each line, such as Ambulance: 108."),
    });
    return z.NEVER;
  }),
});

export function SettingsDialog({
  now,
  onClose,
  onDone,
}: {
  now: SafetySettings;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const { societyId } = useCurrent();
  return (
    <FormDialog
      title={t("Numbers and rules")}
      schema={settingsForm}
      defaults={{
        long_stay_hours: now.long_stay_hours ? String(now.long_stay_hours) : "",
        numbers: now.numbers.map((n) => `${n.name}: ${n.phone}`).join("\n"),
      }}
      save={t("Save")}
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.PUT("/societies/{societyId}/safety-settings", {
            params: { path: { societyId } },
            body,
          }),
        );
        await onDone(t("The numbers and rules were saved."));
      }}
    >
      {(form) => (
        <>
          <TextArea
            form={form}
            name="numbers"
            rows={5}
            label={t("Numbers to call in an emergency")}
            hint={t(
              "One on each line, the most important first, such as Ambulance: 108. Call each of them once to be sure.",
            )}
          />
          <Input
            form={form}
            name="long_stay_hours"
            inputMode="numeric"
            label={t("After how many hours a visitor stays too long")}
            hint={t("The household is then asked once. Leave it empty if nobody shall be asked.")}
          />
        </>
      )}
    </FormDialog>
  );
}
