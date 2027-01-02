"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";

import { TimezoneOptions } from "@/components/timezone-options";
import {
  Button,
  ConfirmDialog,
  Dialog,
  DialogActions,
  Empty,
  Field,
  FormError,
  Loaded,
  LoadMore,
  Notice,
  PageHeader,
  Panel,
} from "@/components/ui";
import { StatusBadge } from "@/features/subscription/view";
import { api, call, type Tenant, type TenantListItem } from "@/lib/api/client";
import { code, currency, email, showErrors, text, useIdempotencyKey } from "@/lib/forms";
import { formatDate } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { usePages } from "@/lib/use-pages";

export const typeNames: Record<Tenant["tenant_type"], string> = {
  get direct_customer() {
    return t("Single society");
  },
  get management_company() {
    return t("Management company");
  },
  get reseller() {
    return t("Reseller");
  },
};
const statusNames: Record<Tenant["status"], string> = {
  get provisioning() {
    return t("Not active yet");
  },
  get active() {
    return t("Active");
  },
  get suspended() {
    return t("Suspended");
  },
  get closed() {
    return t("Closed");
  },
};

type Open = { name: "create" } | { name: "suspend" | "activate"; tenant: Tenant };

export function Accounts() {
  const { can } = useCurrent();
  const client = useQueryClient();
  const [open, setOpen] = useState<Open>();
  const [done, setDone] = useState<string>();
  const tenants = usePages(["tenants"], (cursor) =>
    call(api.GET("/platform/tenants", { params: { query: { cursor } } })),
  );

  const finish = (message: string) => {
    setOpen(undefined);
    setDone(message);
    return client.invalidateQueries({ queryKey: ["tenants"] });
  };

  return (
    <>
      <PageHeader
        title={t("Customer accounts")}
        intro={t(
          "Each account is a management company, or a society that runs itself. Its records are visible only to its own people.",
        )}
        action={
          can("platform.tenant.manage") && (
            <Button variant="primary" onClick={() => setOpen({ name: "create" })}>
              {t("Create account")}
            </Button>
          )
        }
      />
      {done && (
        <div className="mb-4">
          <Notice>{done}</Notice>
        </div>
      )}
      <Loaded query={tenants}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                {t("There are no accounts yet. Create the first one to invite its administrator.")}
              </Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Account")}</th>
                    <th scope="col">{t("Societies")}</th>
                    <th scope="col">{t("Since")}</th>
                    <th scope="col">{t("Plan")}</th>
                    <th scope="col">{t("Status")}</th>
                    <th scope="col">
                      <span className="sr-only">{t("Actions")}</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((tenant) => (
                    <tr key={tenant.id}>
                      <td>
                        <Link href={`/accounts/${tenant.id}`} className="link">
                          {tenant.name}
                        </Link>
                        <p className="text-sm text-muted-foreground">
                          {t("{tenant_type}, code {code}", {
                            tenant_type: typeNames[tenant.tenant_type],
                            code: tenant.code,
                          })}
                        </p>
                      </td>
                      <td data-label={t("Societies")}>{tenant.society_count}</td>
                      <td data-label={t("Since")}>{formatDate(tenant.created_at)}</td>
                      <td data-label={t("Plan")}>
                        <PlanOf tenant={tenant} />
                      </td>
                      <td data-label={t("Status")}>
                        <Status tenant={tenant} />
                      </td>
                      <td className="sm:text-right">
                        {can("platform.tenant.suspend") && tenant.status === "active" && (
                          <Button
                            variant="quiet"
                            onClick={() => setOpen({ name: "suspend", tenant })}
                          >
                            {t("Suspend")}
                            <span className="sr-only"> {tenant.name}</span>
                          </Button>
                        )}
                        {can("platform.tenant.suspend") &&
                          (tenant.status === "suspended" || tenant.status === "provisioning") && (
                            <Button
                              variant="quiet"
                              onClick={() => setOpen({ name: "activate", tenant })}
                            >
                              {t("Activate")}
                              <span className="sr-only"> {tenant.name}</span>
                            </Button>
                          )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={tenants} />
          </Panel>
        )}
      </Loaded>
      {open?.name === "create" && (
        <CreateAccount
          onClose={() => setOpen(undefined)}
          onDone={(account, adminEmail) =>
            finish(
              t(
                "{name} was created. {adminEmail} can sign in as its administrator; someone new to CommunityOS gets an email to set a password.",
                { name: account.name, adminEmail },
              ),
            )
          }
        />
      )}
      {open?.name === "suspend" && (
        <SuspendAccount
          tenant={open.tenant}
          onClose={() => setOpen(undefined)}
          onDone={() => finish(t("{name} is suspended.", { name: open.tenant.name }))}
        />
      )}
      {open?.name === "activate" && (
        <ActivateAccount
          tenant={open.tenant}
          onClose={() => setOpen(undefined)}
          onDone={() => finish(t("{name} is active.", { name: open.tenant.name }))}
        />
      )}
    </>
  );
}

function PlanOf({ tenant }: { tenant: TenantListItem }) {
  // A reseller has customers, and no plan of its own.
  if (tenant.tenant_type === "reseller") return t("None needed");
  return (
    <>
      {tenant.plan_name && <p>{tenant.plan_name}</p>}
      <StatusBadge status={tenant.subscription_status} />
    </>
  );
}

function Status({ tenant }: { tenant: Tenant }) {
  const attention = tenant.status !== "active";
  return (
    <>
      <span className={attention ? "rounded bg-warning-soft px-2 py-0.5 font-medium" : ""}>
        {statusNames[tenant.status]}
      </span>
      {tenant.status_reason && (
        <p className="mt-1 max-w-xs text-sm text-muted-foreground">{tenant.status_reason}</p>
      )}
    </>
  );
}

const newAccount = z.object({
  name: text(200),
  code,
  tenant_type: z.enum(["management_company", "direct_customer", "reseller"]),
  timezone: text(100),
  default_currency: currency,
  admin_name: text(120),
  admin_email: email,
});

function CreateAccount({
  onClose,
  onDone,
}: {
  onClose: () => void;
  onDone: (tenant: Tenant, adminEmail: string) => void;
}) {
  const key = useIdempotencyKey();
  const { register, handleSubmit, setError, formState } = useForm({
    resolver: zodResolver(newAccount),
    defaultValues: {
      name: "",
      code: "",
      tenant_type: "management_company" as const,
      timezone: "Asia/Kolkata",
      default_currency: "INR",
      admin_name: "",
      admin_email: "",
    },
  });
  const { errors, isSubmitting } = formState;
  const submit = handleSubmit(async (body) => {
    try {
      const { data } = await call(
        api.POST("/platform/tenants", {
          params: { header: { "Idempotency-Key": key(body) } },
          body,
        }),
      );
      onDone(data, body.admin_email);
    } catch (error) {
      showErrors(error, setError, newAccount.keyof().options);
    }
  });
  return (
    <Dialog title={t("Create account")} onClose={onClose}>
      <form onSubmit={submit} noValidate className="space-y-4">
        <FormError message={errors.root?.message} />
        <Field label={t("Account name")} error={errors.name?.message}>
          {(props) => <input {...props} {...register("name")} />}
        </Field>
        <Field
          label={t("Code")}
          hint={t(
            "A short name for reports and support, such as greenfield. It cannot be changed later.",
          )}
          error={errors.code?.message}
        >
          {(props) => <input autoCapitalize="none" {...props} {...register("code")} />}
        </Field>
        <Field label={t("Type")} error={errors.tenant_type?.message}>
          {(props) => (
            <select {...props} {...register("tenant_type")}>
              {newAccount.shape.tenant_type.options.map((type) => (
                <option key={type} value={type}>
                  {typeNames[type]}
                </option>
              ))}
            </select>
          )}
        </Field>
        <div className="grid gap-4 sm:grid-cols-[1fr_8rem]">
          <Field label={t("Timezone")} error={errors.timezone?.message}>
            {(props) => (
              <select {...props} {...register("timezone")}>
                <TimezoneOptions current={"Asia/Kolkata"} />
              </select>
            )}
          </Field>
          <Field label={t("Currency")} error={errors.default_currency?.message}>
            {(props) => <input maxLength={3} {...props} {...register("default_currency")} />}
          </Field>
        </div>
        <fieldset className="space-y-4 border-t border-border pt-4">
          <legend className="float-left mb-4 w-full font-semibold">
            {t("First administrator")}
          </legend>
          <Field label={t("Name")} error={errors.admin_name?.message}>
            {(props) => <input autoComplete="off" {...props} {...register("admin_name")} />}
          </Field>
          <Field label={t("Email")} error={errors.admin_email?.message}>
            {(props) => (
              <input type="email" autoComplete="off" {...props} {...register("admin_email")} />
            )}
          </Field>
        </fieldset>
        <DialogActions onCancel={onClose}>
          <Button type="submit" variant="primary" busy={isSubmitting}>
            {t("Create account")}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
}

const reasonForm = z.object({ reason: text(500) });

function SuspendAccount({
  tenant,
  onClose,
  onDone,
}: {
  tenant: Tenant;
  onClose: () => void;
  onDone: () => void;
}) {
  const { register, handleSubmit, setError, formState } = useForm({
    resolver: zodResolver(reasonForm),
    defaultValues: { reason: "" },
  });
  const { errors, isSubmitting } = formState;
  const submit = handleSubmit(async (body) => {
    try {
      await call(
        api.POST("/platform/tenants/{tenantId}/suspend", {
          params: { path: { tenantId: tenant.id } },
          body,
        }),
      );
      onDone();
    } catch (error) {
      showErrors(error, setError, ["reason"]);
    }
  });
  return (
    <Dialog title={t("Suspend {name}?", { name: tenant.name })} onClose={onClose}>
      <form onSubmit={submit} noValidate className="space-y-4">
        <p>
          {t(
            "Its people can still sign in and read their records, but nobody can change anything until you activate the account again. Their gates keep working.",
          )}
        </p>
        <FormError message={errors.root?.message} />
        <Field
          label={t("Reason")}
          hint={t("Kept in the audit trail and shown to platform staff.")}
          error={errors.reason?.message}
        >
          {(props) => <textarea rows={3} {...props} {...register("reason")} />}
        </Field>
        <DialogActions onCancel={onClose}>
          <Button type="submit" variant="danger" busy={isSubmitting}>
            {t("Suspend account")}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
}

function ActivateAccount({
  tenant,
  onClose,
  onDone,
}: {
  tenant: Tenant;
  onClose: () => void;
  onDone: () => void;
}) {
  const activate = useMutation({
    mutationFn: () =>
      call(
        api.POST("/platform/tenants/{tenantId}/activate", {
          params: { path: { tenantId: tenant.id } },
        }),
      ),
    onSuccess: onDone,
  });
  return (
    <ConfirmDialog
      title={t("Activate {name}?", { name: tenant.name })}
      confirm={t("Activate account")}
      tone="primary"
      mutation={activate}
      onClose={onClose}
    >
      <p>{t("Its people will be able to change their records again.")}</p>
    </ConfirmDialog>
  );
}
