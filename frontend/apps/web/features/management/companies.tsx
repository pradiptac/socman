"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { Done, FormDialog, Input, Select } from "@/components/forms";
import { Badge, Button, Empty, Loaded, PageHeader, Panel } from "@/components/ui";
import { api, call, type Organization } from "@/lib/api/client";
import { text } from "@/lib/forms";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

export function useCompanies(enabled = true) {
  const { me } = useCurrent();
  const tenantId = me.context.tenant_id ?? "";
  return useQuery({
    queryKey: ["companies", tenantId],
    queryFn: async () =>
      (await call(api.GET("/tenants/{tenantId}/organizations", { params: { path: { tenantId } } })))
        .data,
    enabled,
  });
}

/** The companies inside one account, for a group that looks after societies under several names. */
export function Companies() {
  const { me, may } = useCurrent();
  const companies = useCompanies();
  const { open, done, show, close, finish } = useDialogs<
    { name: "create" } | { name: "edit"; company: Organization }
  >();
  const mayManage = may("tenant.organization.manage");
  return (
    <>
      <PageHeader
        title={t("Companies")}
        intro={t(
          "Companies of {tenant_name}, for those that look after societies under more than one name.",
          { tenant_name: me.context.tenant_name },
        )}
        action={
          mayManage && (
            <Button variant="primary" onClick={() => show({ name: "create" })}>
              <Plus aria-hidden />
              {t("Add company")}
            </Button>
          )
        }
      />
      <Done message={done} />
      <Loaded query={companies}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                {t(
                  "There are no companies. You only need them when societies belong to different ones.",
                )}
              </Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Company")}</th>
                    <th scope="col">{t("Societies")}</th>
                    <th scope="col">
                      <span className="sr-only">{t("Actions")}</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((company) => (
                    <tr key={company.id}>
                      <td>
                        <span className="font-semibold">{company.name}</span>{" "}
                        {company.status === "archived" && <Badge>{t("Archived")}</Badge>}
                      </td>
                      <td data-label={t("Societies")}>{company.society_count}</td>
                      <td className="sm:text-right">
                        {mayManage && (
                          <Button variant="quiet" onClick={() => show({ name: "edit", company })}>
                            {t("Edit")}
                            <span className="sr-only"> {company.name}</span>
                          </Button>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </Panel>
        )}
      </Loaded>
      {open?.name === "create" && (
        <FormDialog
          title={t("Add company")}
          schema={z.object({ name: text(200) })}
          defaults={{ name: "" }}
          save={t("Add company")}
          onClose={close}
          onSave={async (body) => {
            const tenantId = me.context.tenant_id!;
            await call(
              api.POST("/tenants/{tenantId}/organizations", {
                params: { path: { tenantId } },
                body,
              }),
            );
            await finish(
              t("{name} was added. Choose its societies on their own pages.", { name: body.name }),
            );
          }}
        >
          {(form) => <Input form={form} name="name" label={t("Company name")} />}
        </FormDialog>
      )}
      {open?.name === "edit" && (
        <FormDialog
          title={t("Edit {name}", { name: open.company.name })}
          schema={z.object({ name: text(200), status: z.enum(["active", "archived"]) })}
          defaults={{ name: open.company.name, status: open.company.status }}
          save={t("Save changes")}
          onClose={close}
          onSave={async (values) => {
            await call(
              api.PATCH("/organizations/{organizationId}", {
                params: { path: { organizationId: open.company.id } },
                body: { ...values, version: open.company.version },
              }),
            );
            await finish(t("Changes saved."));
          }}
        >
          {(form) => (
            <>
              <Input form={form} name="name" label={t("Company name")} />
              <Select
                form={form}
                name="status"
                label={t("Status")}
                hint={t("No more societies can be given to an archived company.")}
                options={[
                  ["active", t("Active")],
                  ["archived", t("Archived")],
                ]}
              />
            </>
          )}
        </FormDialog>
      )}
    </>
  );
}
