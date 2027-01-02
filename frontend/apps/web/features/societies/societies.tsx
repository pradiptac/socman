"use client";

import { Plus } from "lucide-react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";

import { TimezoneOptions } from "@/components/timezone-options";
import {
  Button,
  Dialog,
  DialogActions,
  Empty,
  Field,
  FormError,
  Loaded,
  LoadMore,
  PageHeader,
  Panel,
} from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { code, currency, jurisdiction, showErrors, text, useIdempotencyKey } from "@/lib/forms";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { usePages } from "@/lib/use-pages";

import { statusNames } from "./status";

export function Societies() {
  const { me, can } = useCurrent();
  const client = useQueryClient();
  const [adding, setAdding] = useState(false);
  const tenantId = me.context.tenant_id!;
  const societies = usePages(["societies"], (cursor) =>
    call(
      api.GET("/tenants/{tenantId}/societies", {
        params: { path: { tenantId }, query: { cursor } },
      }),
    ),
  );
  const mayAdd = can("tenant.society.create");

  return (
    <>
      <PageHeader
        title={t("Societies")}
        intro={t("The societies that {tenant_name} looks after.", {
          tenant_name: me.context.tenant_name,
        })}
        action={
          mayAdd && (
            <Button variant="primary" onClick={() => setAdding(true)}>
              <Plus aria-hidden />
              {t("Add society")}
            </Button>
          )
        }
      />
      <Loaded query={societies}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                {mayAdd
                  ? t("There are no societies yet. Add the first one to start setting it up.")
                  : t("There are no societies yet.")}
              </Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Society")}</th>
                    <th scope="col">{t("Region")}</th>
                    <th scope="col">{t("Currency")}</th>
                    <th scope="col">{t("Status")}</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((society) => (
                    <tr key={society.id}>
                      <td>
                        <Link href={`/societies/${society.id}`} className="link">
                          {society.name}
                        </Link>
                        <p className="text-sm text-muted-foreground">
                          {t("Code {code}", { code: society.code })}
                        </p>
                      </td>
                      <td data-label={t("Region")}>{society.jurisdiction_code}</td>
                      <td data-label={t("Currency")}>{society.currency}</td>
                      <td data-label={t("Status")}>{statusNames[society.status]}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={societies} />
          </Panel>
        )}
      </Loaded>
      {adding && (
        <AddSociety
          tenantId={tenantId}
          onClose={() => setAdding(false)}
          onDone={() => {
            setAdding(false);
            void client.invalidateQueries({ queryKey: ["contexts"] });
            return client.invalidateQueries({ queryKey: ["societies"] });
          }}
        />
      )}
    </>
  );
}

const newSociety = z.object({
  name: text(200),
  code,
  jurisdiction_code: jurisdiction,
  timezone: text(100),
  currency,
});

function AddSociety({
  tenantId,
  onClose,
  onDone,
}: {
  tenantId: string;
  onClose: () => void;
  onDone: () => void;
}) {
  const key = useIdempotencyKey();
  const { register, handleSubmit, setError, formState } = useForm({
    resolver: zodResolver(newSociety),
    defaultValues: {
      name: "",
      code: "",
      jurisdiction_code: "",
      timezone: "Asia/Kolkata",
      currency: "INR",
    },
  });
  const { errors, isSubmitting } = formState;
  const submit = handleSubmit(async (body) => {
    try {
      await call(
        api.POST("/tenants/{tenantId}/societies", {
          params: { path: { tenantId }, header: { "Idempotency-Key": key(body) } },
          body,
        }),
      );
      onDone();
    } catch (error) {
      showErrors(error, setError, newSociety.keyof().options);
    }
  });
  return (
    <Dialog title={t("Add society")} onClose={onClose}>
      <form onSubmit={submit} noValidate className="space-y-4">
        <FormError message={errors.root?.message} />
        <Field label={t("Society name")} error={errors.name?.message}>
          {(props) => <input {...props} {...register("name")} />}
        </Field>
        <Field
          label={t("Code")}
          hint={t("A short name for reports, such as lakeview. It cannot be changed later.")}
          error={errors.code?.message}
        >
          {(props) => <input autoCapitalize="none" {...props} {...register("code")} />}
        </Field>
        <Field
          label={t("Region code")}
          hint={t(
            "Country and state where it is registered: IN-KA is Karnataka, IN-MH is Maharashtra.",
          )}
          error={errors.jurisdiction_code?.message}
        >
          {(props) => <input {...props} {...register("jurisdiction_code")} />}
        </Field>
        <div className="grid gap-4 sm:grid-cols-[1fr_8rem]">
          <Field label={t("Timezone")} error={errors.timezone?.message}>
            {(props) => (
              <select {...props} {...register("timezone")}>
                <TimezoneOptions current={"Asia/Kolkata"} />
              </select>
            )}
          </Field>
          <Field label={t("Currency")} error={errors.currency?.message}>
            {(props) => <input maxLength={3} {...props} {...register("currency")} />}
          </Field>
        </div>
        <DialogActions onCancel={onClose}>
          <Button type="submit" variant="primary" busy={isSubmitting}>
            {t("Add society")}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
}
