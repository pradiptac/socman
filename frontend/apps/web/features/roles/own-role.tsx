"use client";

import { z } from "zod";

import { FormDialog, Input, TextArea } from "@/components/forms";
import { api, call, type Permission, type Role } from "@/lib/api/client";
import { text } from "@/lib/forms";
import { say, t } from "@/lib/language";
import { roleName } from "@/lib/standard-names";

import { areaOf, areas } from "./words";

const roleForm = z.object({
  name: text(60),
  description: z.string().trim().max(500, say("This is too long.")),
  permissions: z.array(z.string()).min(1, say("Choose what this role may do.")),
});

/** Puts a role together from what the person may do themselves. The API checks this again. */
import { rights as names } from "./rights";

export function OwnRole({
  role,
  rights,
  onClose,
  onDone,
}: {
  role?: Role;
  rights: Permission[];
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const has = role?.permissions.map((p) => p.permission) ?? [];
  // What the role has already can stay, even if the person could not add it.
  const offered = rights.filter((right) => right.may_give || has.includes(right.code));
  return (
    <FormDialog
      title={role ? t("Change {name}", { name: roleName(role.name) }) : t("Make your own role")}
      schema={roleForm}
      defaults={{ name: role?.name ?? "", description: role?.description ?? "", permissions: has }}
      save={role ? t("Save changes") : t("Make role")}
      onClose={onClose}
      onSave={async (values, key) => {
        if (role) {
          await call(
            api.PATCH("/iam/roles/{roleId}", {
              params: { path: { roleId: role.id } },
              body: { ...values, version: role.version },
            }),
          );
          await onDone(t("{name} was changed for everyone who has it.", { name: values.name }));
        } else {
          await call(
            api.POST("/iam/roles", {
              params: { header: { "Idempotency-Key": key } },
              body: values,
            }),
          );
          await onDone(
            t("{name} was made. You can give it to someone under People.", { name: values.name }),
          );
        }
      }}
    >
      {(form) => {
        const problem = form.formState.errors.permissions?.message;
        return (
          <>
            <p className="text-muted-foreground">
              {t(
                "You can give only what you may do yourself for the whole society. Who gets access stays with the fixed roles.",
              )}
            </p>
            <Input
              form={form}
              name="name"
              label={t("Name")}
              hint={t("Such as Festival committee.")}
            />
            <TextArea
              form={form}
              name="description"
              label={t("What it is for (optional)")}
              rows={2}
            />
            {problem && <p className="font-medium text-destructive">{problem}</p>}
            {areas().map(([area, title]) => {
              const here = offered.filter((right) => areaOf(right.code) === area);
              return (
                here.length > 0 && (
                  <fieldset key={area}>
                    <legend className="font-medium">{title}</legend>
                    {here.map((right) => (
                      <label key={right.code} className="flex items-start gap-3 py-2">
                        <input
                          type="checkbox"
                          value={right.code}
                          className="mt-0.5 size-5 shrink-0 accent-primary"
                          {...form.register("permissions")}
                        />
                        <span>{names[right.code]?.() ?? right.description}</span>
                      </label>
                    ))}
                  </fieldset>
                )
              );
            })}
          </>
        );
      }}
    </FormDialog>
  );
}
