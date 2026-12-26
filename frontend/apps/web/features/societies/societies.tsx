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
        title="Societies"
        intro={`The societies that ${me.context.tenant_name} looks after.`}
        action={
          mayAdd && (
            <Button variant="primary" onClick={() => setAdding(true)}>
              <Plus aria-hidden />
              Add society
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
                  ? "There are no societies yet. Add the first one to start setting it up."
                  : "There are no societies yet."}
              </Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">Society</th>
                    <th scope="col">Region</th>
                    <th scope="col">Currency</th>
                    <th scope="col">Status</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((society) => (
                    <tr key={society.id}>
                      <td>
                        <Link href={`/societies/${society.id}`} className="link">
                          {society.name}
                        </Link>
                        <p className="text-sm text-muted-foreground">Code {society.code}</p>
                      </td>
                      <td data-label="Region">{society.jurisdiction_code}</td>
                      <td data-label="Currency">{society.currency}</td>
                      <td data-label="Status">{statusNames[society.status]}</td>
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
    <Dialog title="Add society" onClose={onClose}>
      <form onSubmit={submit} noValidate className="space-y-4">
        <FormError message={errors.root?.message} />
        <Field label="Society name" error={errors.name?.message}>
          {(props) => <input {...props} {...register("name")} />}
        </Field>
        <Field
          label="Code"
          hint="A short name for reports, such as lakeview. It cannot be changed later."
          error={errors.code?.message}
        >
          {(props) => <input autoCapitalize="none" {...props} {...register("code")} />}
        </Field>
        <Field
          label="Region code"
          hint="Country and state where it is registered: IN-KA is Karnataka, IN-MH is Maharashtra."
          error={errors.jurisdiction_code?.message}
        >
          {(props) => <input {...props} {...register("jurisdiction_code")} />}
        </Field>
        <div className="grid gap-4 sm:grid-cols-[1fr_8rem]">
          <Field label="Timezone" error={errors.timezone?.message}>
            {(props) => (
              <select {...props} {...register("timezone")}>
                <TimezoneOptions current="Asia/Kolkata" />
              </select>
            )}
          </Field>
          <Field label="Currency" error={errors.currency?.message}>
            {(props) => <input maxLength={3} {...props} {...register("currency")} />}
          </Field>
        </div>
        <DialogActions onCancel={onClose}>
          <Button type="submit" variant="primary" busy={isSubmitting}>
            Add society
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
}
