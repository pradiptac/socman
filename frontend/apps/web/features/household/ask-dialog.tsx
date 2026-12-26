"use client";

import { Plus } from "lucide-react";
import { z } from "zod";

import { FormDialog, Input, Select, TextArea, type Form } from "@/components/forms";
import { Button } from "@/components/ui";
import { choices, codesOf, relationships, uses } from "@/features/property/words";
import { api, call, type NewMoveRequest, type Unit } from "@/lib/api/client";
import { day, optionalText } from "@/lib/forms";
import { say, t } from "@/lib/language";
import { useOpenNew } from "@/lib/use-open-new";

import { dayLabels, requestKinds } from "./words";

const purposes = {
  rented: uses.rented,
  owner_occupied: uses.owner_occupied,
  commercial: uses.commercial,
};
type Kind = NewMoveRequest["kind"];

const person = z.object({
  self: z.boolean(),
  display_name: z.string().trim().max(120, say("This is too long.")),
  email: optionalText(254),
  phone: optionalText(30),
  relationship: z.enum(codesOf(relationships)),
});
const askForm = z
  .object({
    kind: z.enum(codesOf(requestKinds)),
    planned_on: day,
    occupancy_type: z.enum(codesOf(purposes)),
    people: z.array(person),
    household_member_id: z.string(),
    note: optionalText(1000),
  })
  .superRefine((values, context) => {
    const wrong = (path: (string | number)[], message: string) =>
      context.addIssue({ code: "custom", path, message });
    if (values.kind === "leave" && !values.household_member_id) {
      wrong(["household_member_id"], t("Choose who leaves."));
    }
    if (!namesPeople(values.kind)) return;
    values.people.forEach((entry, index) => {
      if (!entry.self && !entry.display_name) {
        wrong(["people", index, "display_name"], t("This is required."));
      }
      if (entry.email && !z.email().safeParse(entry.email).success) {
        wrong(["people", index, "email"], t("Enter a valid email address."));
      }
    });
    if (
      values.kind === "move_in" &&
      values.people.filter((entry) => entry.relationship === "primary").length !== 1
    ) {
      wrong(["people"], t("Make exactly one person the main contact."));
    }
  });
type Fields = z.input<typeof askForm>;

const namesPeople = (kind: Kind) => kind === "move_in" || kind === "join";
const nobody = (relationship: Fields["people"][number]["relationship"]) => ({
  self: false,
  display_name: "",
  email: "",
  phone: "",
  relationship,
});

/** Asks the office to change who lives in a unit. */
export function AskDialog({
  unit,
  owns,
  livesHere,
  onClose,
}: {
  unit: Unit;
  owns: boolean;
  livesHere: boolean;
  onClose: () => void;
}) {
  const openNew = useOpenNew();
  const possible: Record<Kind, boolean> = {
    join: livesHere,
    leave: livesHere,
    move_in: owns,
    move_out: unit.occupancy !== null,
  };
  const kinds = choices(requestKinds).filter(([kind]) => possible[kind]);
  const first = kinds[0]![0];
  return (
    <FormDialog
      title={t("Tell the office about {code}", { code: unit.code })}
      schema={askForm}
      defaults={{
        kind: first,
        planned_on: "",
        occupancy_type: "rented",
        people: [nobody(first === "move_in" ? "primary" : "relative")],
        household_member_id: "",
        note: "",
      }}
      save={t("Send to the office")}
      onClose={onClose}
      onSave={async ({ kind, planned_on, note, ...values }, key) => {
        const { data } = await call(
          api.POST("/units/{unitId}/move-requests", {
            params: { path: { unitId: unit.id }, header: { "Idempotency-Key": key } },
            body: {
              kind,
              planned_on,
              note,
              occupancy_type: kind === "move_in" ? values.occupancy_type : null,
              people: namesPeople(kind) ? values.people : [],
              household_member_id: kind === "leave" ? values.household_member_id : null,
            },
          }),
        );
        openNew(`/requests/${data.id}`);
      }}
    >
      {(form) => {
        const kind = form.watch("kind");
        return (
          <>
            <Select
              form={form}
              name="kind"
              label={t("What changes")}
              options={kinds}
              // One person joins; a whole household moves in, and starts with its main contact.
              onPick={(next) =>
                form.setValue("people", [nobody(next === "move_in" ? "primary" : "relative")])
              }
            />
            {kind === "leave" && (
              <Select
                form={form}
                name="household_member_id"
                label={t("Who leaves")}
                empty={t("Choose a person")}
                options={(unit.occupancy?.members ?? []).map((m) => [m.id, m.display_name])}
              />
            )}
            <Input form={form} name="planned_on" type="date" label={dayLabels[kind]} />
            {kind === "move_in" && (
              <Select
                form={form}
                name="occupancy_type"
                label={t("Use")}
                options={choices(purposes)}
              />
            )}
            {namesPeople(kind) && <People form={form} several={kind === "move_in"} />}
            <TextArea form={form} name="note" label={t("Anything else (optional)")} rows={3} />
          </>
        );
      }}
    </FormDialog>
  );
}

function People({ form, several }: { form: Form<Fields>; several: boolean }) {
  const people = form.watch("people");
  const { errors } = form.formState;
  const set = (next: typeof people) => form.setValue("people", next);
  const problem = errors.people?.message ?? errors.people?.root?.message;
  return (
    <div className="space-y-3">
      {people.map((entry, index) => {
        const number = several ? " " + t("of person {index}", { index: index + 1 }) : "";
        return (
          <fieldset key={index} className="space-y-3 rounded-md bg-muted px-3 py-3">
            <legend className="sr-only">
              {several ? t("Person {index}", { index: index + 1 }) : t("Who joins")}
            </legend>
            {entry.self ? (
              <p className="font-semibold">{t("You")}</p>
            ) : (
              <>
                <Input
                  form={form}
                  name={`people.${index}.display_name`}
                  label={t("Name{number}", { number })}
                />
                <div className="grid gap-3 sm:grid-cols-2">
                  <Input
                    form={form}
                    name={`people.${index}.email`}
                    type="email"
                    label={t("Email{number} (optional)", { number })}
                  />
                  <Input
                    form={form}
                    name={`people.${index}.phone`}
                    type="tel"
                    label={t("Phone{number} (optional)", { number })}
                  />
                </div>
              </>
            )}
            <Select
              form={form}
              name={`people.${index}.relationship`}
              label={
                several ? t("Role{number}", { number }) : t("Relationship to the main contact")
              }
              options={choices(relationships, several ? undefined : "primary")}
            />
            {several && people.length > 1 && (
              <Button variant="quiet" onClick={() => set(people.filter((_, i) => i !== index))}>
                {t("Remove")}
                <span className="sr-only"> {t("person {index}", { index: index + 1 })}</span>
              </Button>
            )}
          </fieldset>
        );
      })}
      {problem && <p className="text-sm font-medium text-destructive">{problem}</p>}
      {several && (
        <div className="flex flex-wrap gap-3">
          <Button onClick={() => set([...people, nobody("relative")])}>
            <Plus aria-hidden />
            {t("Add another person")}
          </Button>
          {!people.some((entry) => entry.self) && (
            <Button onClick={() => set([...people, { ...nobody("relative"), self: true }])}>
              <Plus aria-hidden />
              {t("Add yourself")}
            </Button>
          )}
        </div>
      )}
    </div>
  );
}
