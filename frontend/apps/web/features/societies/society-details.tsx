"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";

import { TimezoneOptions } from "@/components/timezone-options";
import { Button, Field, FormError, Loaded, Notice, PageHeader, Panel } from "@/components/ui";
import { SocietyManagement } from "@/features/management/society-management";
import { api, ApiError, call, type Society } from "@/lib/api/client";
import { showErrors, text } from "@/lib/forms";
import { formatDate } from "@/lib/format";
import { languages, say, t, type Language } from "@/lib/language";
import { meKey, useCurrent } from "@/lib/session";

import { LogoOfSociety } from "./logo";
import { statusNames } from "./status";

export function SocietyDetails({ id }: { id: string }) {
  const { me, can } = useCurrent();
  const society = useQuery({
    queryKey: ["society", id],
    queryFn: async () =>
      (await call(api.GET("/societies/{societyId}", { params: { path: { societyId: id } } }))).data,
  });
  return (
    <Loaded query={society}>
      {(s) => (
        <>
          <PageHeader title={s.name} />
          <div className="grid items-start gap-6 lg:grid-cols-[1fr_16rem]">
            <Panel className="p-6">
              <DetailsForm
                society={s}
                editable={can("society.settings.manage") && !me.context.read_only}
              />
            </Panel>
            <dl className="space-y-3 [&_dd]:font-medium [&_dt]:text-sm [&_dt]:text-muted-foreground">
              {[
                [t("Status"), statusNames[s.status]],
                [t("Code"), s.code],
                [t("Region"), s.jurisdiction_code],
                [t("Currency"), s.currency],
                [t("Added"), formatDate(s.created_at)],
              ].map(([term, value]) => (
                <div key={term}>
                  <dt>{term}</dt>
                  <dd>{value}</dd>
                </div>
              ))}
            </dl>
          </div>
          <div className="mt-10 space-y-10">
            {me.context.society_id === s.id && <LogoOfSociety />}
            <SocietyManagement society={s} />
          </div>
        </>
      )}
    </Loaded>
  );
}

const details = z.object({
  name: text(200),
  registered_name: z.string().trim().max(300, say("This is too long.")),
  registration_number: z.string().trim().max(100, say("This is too long.")),
  timezone: text(100),
  language: z.enum(Object.keys(languages) as [Language, ...Language[]]),
});

function DetailsForm({ society, editable }: { society: Society; editable: boolean }) {
  const client = useQueryClient();
  const [saved, setSaved] = useState(false);
  const { register, handleSubmit, setError, formState } = useForm({
    resolver: zodResolver(details),
    disabled: !editable,
    // `values`, not `defaultValues`: a newer copy from the server replaces what is shown.
    values: {
      name: society.name,
      registered_name: society.registered_name ?? "",
      registration_number: society.registration_number ?? "",
      timezone: society.timezone,
      language: society.language,
    },
    resetOptions: { keepDirtyValues: true, keepErrors: true },
  });
  const { errors, isSubmitting, isDirty } = formState;

  const submit = handleSubmit(async (values) => {
    setSaved(false);
    try {
      const { data } = await call(
        api.PATCH("/societies/{societyId}", {
          params: { path: { societyId: society.id } },
          body: {
            ...values,
            registered_name: values.registered_name || null,
            registration_number: values.registration_number || null,
            version: society.version,
          },
        }),
      );
      client.setQueryData(["society", society.id], data);
      void client.invalidateQueries({ queryKey: ["societies"] });
      void client.invalidateQueries({ queryKey: ["contexts"] });
      void client.invalidateQueries({ queryKey: meKey }); // The plate shows the name.
      setSaved(true);
    } catch (error) {
      if (error instanceof ApiError && error.code === "STALE_VERSION") {
        await client.invalidateQueries({ queryKey: ["society", society.id] });
        setError("root", {
          message: t(
            "Someone else changed these details while you were editing. Their changes are now shown where you had not typed. Check them, then save again.",
          ),
        });
      } else {
        showErrors(error, setError, details.keyof().options);
      }
    }
  });

  return (
    <form onSubmit={submit} noValidate className="space-y-5">
      <FormError message={errors.root?.message} />
      {saved && !isDirty && <Notice>{t("Changes saved.")}</Notice>}
      <Field label={t("Name")} error={errors.name?.message}>
        {(props) => <input {...props} {...register("name")} />}
      </Field>
      <Field
        label={t("Registered name")}
        hint={t("As written on the registration certificate.")}
        error={errors.registered_name?.message}
      >
        {(props) => <input {...props} {...register("registered_name")} />}
      </Field>
      <Field label={t("Registration number")} error={errors.registration_number?.message}>
        {(props) => <input {...props} {...register("registration_number")} />}
      </Field>
      <Field label={t("Timezone")} error={errors.timezone?.message}>
        {(props) => (
          <select {...props} {...register("timezone")}>
            <TimezoneOptions current={society.timezone} />
          </select>
        )}
      </Field>
      <Field
        label={t("Language")}
        hint={t("For everyone who has not chosen their own. It counts for screens and messages.")}
        error={errors.language?.message}
      >
        {(props) => (
          <select {...props} {...register("language")}>
            {Object.entries(languages).map(([code, name]) => (
              <option key={code} value={code}>
                {name}
              </option>
            ))}
          </select>
        )}
      </Field>
      {editable && (
        <Button type="submit" variant="primary" busy={isSubmitting} disabled={!isDirty}>
          {t("Save changes")}
        </Button>
      )}
    </form>
  );
}
