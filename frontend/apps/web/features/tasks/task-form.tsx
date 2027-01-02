"use client";

import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { Input, Select, TextArea, type Form } from "@/components/forms";
import { Loaded } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { chosen, day, optionalText, text } from "@/lib/forms";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

export const taskForm = z.object({
  title: text(200),
  details: optionalText(4000),
  assignee_id: chosen(say("Choose who does it.")),
  due_on: day,
});

/** `keeps` has the task now. They stay in the list even if they could not get a new one. */
export function TaskFields({
  form,
  keeps,
}: {
  form: Form<z.input<typeof taskForm>>;
  keeps?: { id: string; name: string };
}) {
  const { societyId } = useCurrent();
  const people = useQuery({
    queryKey: ["task-people", societyId],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/task-people", { params: { path: { societyId } } }),
        )
      ).data,
  });
  return (
    <>
      <Input form={form} name="title" label={t("What has to be done")} />
      <Loaded query={people}>
        {(rows) => (
          <Select
            form={form}
            name="assignee_id"
            label={t("Who does it")}
            hint={t("People of the office and the committee.")}
            empty={t("Choose a person")}
            options={[
              ...(keeps && !rows.some((one) => one.id === keeps.id) ? [keeps] : []),
              ...rows,
            ].map((one) => [one.id, one.name])}
          />
        )}
      </Loaded>
      <Input form={form} name="due_on" type="date" label={t("By when")} />
      <TextArea form={form} name="details" label={t("More about it (optional)")} rows={4} />
    </>
  );
}
