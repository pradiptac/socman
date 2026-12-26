"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, Select } from "@/components/forms";
import { Badge, Button, Empty, Facts, Loaded, PageHeader, Panel, Section } from "@/components/ui";
import { choices, codesOf, relationships } from "@/features/property/words";
import { api, call, type Resident } from "@/lib/api/client";
import { formatDate, formatPeriod } from "@/lib/format";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { EmergencyContacts } from "./emergency-contacts";
import { residentChange } from "./residents";
import { documents } from "./words";

const identityForm = z.object({ document_type: z.enum(codesOf(documents)) });

const logins: Record<Resident["login"], string> = {
  none: "No login",
  invited: "Invited, no password yet",
  active: "Can sign in",
};

export function ResidentDetails({ id }: { id: string }) {
  const { may, can } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{
    name: "edit" | "invite" | "detach" | "identity";
    resident: Resident;
  }>();
  const query = useQuery({
    queryKey: ["resident", id],
    queryFn: async () =>
      (await call(api.GET("/residents/{residentId}", { params: { path: { residentId: id } } })))
        .data,
  });
  const mayManage = may("resident.profile.manage");
  const [showsContacts, setShowsContacts] = useState(false);
  const path = { residentId: id };
  return (
    <Loaded query={query}>
      {(resident) => (
        <>
          <PageHeader
            title={resident.display_name}
            action={
              mayManage && (
                <div className="flex flex-wrap gap-3">
                  <Button onClick={() => show({ name: "edit", resident })}>Edit</Button>
                  {resident.kind === "person" && resident.login === "none" && (
                    <Button variant="primary" onClick={() => show({ name: "invite", resident })}>
                      Invite to sign in
                    </Button>
                  )}
                </div>
              )
            }
          />
          <Done message={done} />
          <div className="space-y-10">
            <Panel className="flex flex-wrap items-center justify-between gap-4 p-6">
              <Facts
                items={[
                  ["Email", resident.email ?? "Not recorded"],
                  ["Phone", resident.phone ?? "Not recorded"],
                  [
                    "Login",
                    resident.kind === "organisation"
                      ? "Organisations do not sign in"
                      : logins[resident.login],
                  ],
                  ...(resident.kind === "person"
                    ? ([
                        [
                          "Identity",
                          resident.identity_check
                            ? `${resident.identity_check.checked_by} saw a ${documents[resident.identity_check.document_type].toLowerCase()} on ${formatDate(resident.identity_check.checked_at)}`
                            : "Not checked",
                        ],
                      ] as [string, string][])
                    : []),
                ]}
              />
              <div className="flex flex-wrap gap-x-6">
                {may("resident.identity.verify") && resident.kind === "person" && (
                  <Button variant="quiet" onClick={() => show({ name: "identity", resident })}>
                    Record an identity check
                  </Button>
                )}
                {mayManage && resident.login !== "none" && (
                  <Button variant="quiet" onClick={() => show({ name: "detach", resident })}>
                    Remove login
                  </Button>
                )}
              </div>
            </Panel>
            <Section title="Units">
              <Panel>
                {resident.units.length === 0 ? (
                  <Empty>
                    No unit is linked to {resident.display_name} yet. Open a unit to add them as an
                    owner or occupant.
                  </Empty>
                ) : (
                  <table className="table">
                    <thead>
                      <tr>
                        <th scope="col">Unit</th>
                        <th scope="col">As</th>
                        <th scope="col">Period</th>
                      </tr>
                    </thead>
                    <tbody>
                      {resident.units.map((unit) => (
                        <tr key={`${unit.unit_id} ${unit.relation} ${unit.valid_from}`}>
                          <td>
                            {can("property.unit.view") ? (
                              <Link href={`/units/${unit.unit_id}`} className="link">
                                {unit.unit_code}
                              </Link>
                            ) : (
                              unit.unit_code
                            )}{" "}
                            <span className="text-sm text-muted-foreground">
                              {unit.building_name}
                            </span>
                          </td>
                          <td data-label="As">
                            {unit.relation === "owner"
                              ? "Owner"
                              : `Occupant: ${relationships[unit.relation].toLowerCase()}`}{" "}
                            {unit.verification_status === "pending" && (
                              <Badge attention>Waiting for verification</Badge>
                            )}
                            {unit.verification_status === "rejected" && <Badge>Rejected</Badge>}
                          </td>
                          <td data-label="Period">{formatPeriod(unit)}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </Panel>
            </Section>
            {resident.kind === "person" && can("resident.emergency_contact.view") && (
              <Section title="In an emergency">
                {showsContacts ? (
                  <EmergencyContacts residentId={id} />
                ) : (
                  <div className="space-y-3">
                    <p className="max-w-prose text-muted-foreground">
                      Whom to call if something happens to {resident.display_name}. The audit trail
                      records that you looked.
                    </p>
                    <Button onClick={() => setShowsContacts(true)}>Show emergency contacts</Button>
                  </div>
                )}
              </Section>
            )}
          </div>
          {open?.name === "edit" && (
            <FormDialog
              title={`Edit ${open.resident.display_name}`}
              schema={residentChange}
              defaults={{
                display_name: open.resident.display_name,
                email: open.resident.email ?? "",
                phone: open.resident.phone ?? "",
              }}
              save="Save changes"
              onClose={close}
              onSave={async (values) => {
                await call(
                  api.PATCH("/residents/{residentId}", {
                    params: { path },
                    body: { ...values, version: open.resident.version },
                  }),
                );
                await finish("Changes saved.");
              }}
            >
              {(form) => (
                <>
                  <Input form={form} name="display_name" label="Name" />
                  <Input
                    form={form}
                    name="email"
                    type="email"
                    label="Email (optional)"
                    hint={
                      open.resident.login === "none"
                        ? undefined
                        : "This is the contact address. The address they sign in with stays the same."
                    }
                  />
                  <Input form={form} name="phone" type="tel" label="Phone (optional)" />
                </>
              )}
            </FormDialog>
          )}
          {open?.name === "invite" && (
            <ActionDialog
              title={`Invite ${resident.display_name} to sign in?`}
              confirm="Send invitation"
              tone="primary"
              onClose={close}
              onSave={async () => {
                await call(api.POST("/residents/{residentId}/invitation", { params: { path } }));
                await finish(`${resident.display_name} can now sign in with ${resident.email}.`);
              }}
            >
              {resident.email ? (
                <p>
                  Someone new to CommunityOS gets an email at{" "}
                  <strong className="font-semibold break-all">{resident.email}</strong> to set a
                  password. They see the society only while they own or live in a unit.
                </p>
              ) : (
                <p>Add an email address first. The invitation goes there.</p>
              )}
            </ActionDialog>
          )}
          {open?.name === "identity" && (
            <FormDialog
              title={`Record an identity check of ${resident.display_name}`}
              schema={identityForm}
              defaults={{ document_type: "passport" }}
              save="Record check"
              onClose={close}
              onSave={async (body) => {
                await call(
                  api.POST("/residents/{residentId}/identity-checks", { params: { path }, body }),
                );
                await finish("The identity check was recorded.");
              }}
            >
              {(form) => (
                <>
                  <p>
                    Do this after you have seen the original document. Neither its number nor a copy
                    is kept.
                  </p>
                  <Select
                    form={form}
                    name="document_type"
                    label="Document you saw"
                    options={choices(documents)}
                  />
                </>
              )}
            </FormDialog>
          )}
          {open?.name === "detach" && (
            <ActionDialog
              title={`Remove the login of ${resident.display_name}?`}
              confirm="Remove login"
              onClose={close}
              onSave={async () => {
                await call(api.DELETE("/residents/{residentId}/login", { params: { path } }));
                await finish(`${resident.display_name} no longer sees this society.`);
              }}
            >
              <p>
                They lose sight of this society at once. Their record and units stay as they are,
                and you can invite them again.
              </p>
            </ActionDialog>
          )}
        </>
      )}
    </Loaded>
  );
}
