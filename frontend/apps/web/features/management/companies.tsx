"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { Done, FormDialog, Input, Select } from "@/components/forms";
import { Badge, Button, Empty, Loaded, PageHeader, Panel } from "@/components/ui";
import { api, call, type Organization } from "@/lib/api/client";
import { text } from "@/lib/forms";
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
        title="Companies"
        intro={`Companies of ${me.context.tenant_name}, for those that look after societies under more than one name.`}
        action={
          mayManage && (
            <Button variant="primary" onClick={() => show({ name: "create" })}>
              <Plus aria-hidden />
              Add company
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
                There are no companies. You only need them when societies belong to different ones.
              </Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">Company</th>
                    <th scope="col">Societies</th>
                    <th scope="col">
                      <span className="sr-only">Actions</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((company) => (
                    <tr key={company.id}>
                      <td>
                        <span className="font-semibold">{company.name}</span>{" "}
                        {company.status === "archived" && <Badge>Archived</Badge>}
                      </td>
                      <td data-label="Societies">{company.society_count}</td>
                      <td className="sm:text-right">
                        {mayManage && (
                          <Button variant="quiet" onClick={() => show({ name: "edit", company })}>
                            Edit<span className="sr-only"> {company.name}</span>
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
          title="Add company"
          schema={z.object({ name: text(200) })}
          defaults={{ name: "" }}
          save="Add company"
          onClose={close}
          onSave={async (body) => {
            const tenantId = me.context.tenant_id!;
            await call(
              api.POST("/tenants/{tenantId}/organizations", {
                params: { path: { tenantId } },
                body,
              }),
            );
            await finish(`${body.name} was added. Choose its societies on their own pages.`);
          }}
        >
          {(form) => <Input form={form} name="name" label="Company name" />}
        </FormDialog>
      )}
      {open?.name === "edit" && (
        <FormDialog
          title={`Edit ${open.company.name}`}
          schema={z.object({ name: text(200), status: z.enum(["active", "archived"]) })}
          defaults={{ name: open.company.name, status: open.company.status }}
          save="Save changes"
          onClose={close}
          onSave={async (values) => {
            await call(
              api.PATCH("/organizations/{organizationId}", {
                params: { path: { organizationId: open.company.id } },
                body: { ...values, version: open.company.version },
              }),
            );
            await finish("Changes saved.");
          }}
        >
          {(form) => (
            <>
              <Input form={form} name="name" label="Company name" />
              <Select
                form={form}
                name="status"
                label="Status"
                hint="No more societies can be given to an archived company."
                options={[
                  ["active", "Active"],
                  ["archived", "Archived"],
                ]}
              />
            </>
          )}
        </FormDialog>
      )}
    </>
  );
}
