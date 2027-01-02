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
import { t, tx } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { EmergencyContacts } from "./emergency-contacts";
import { residentChange } from "./residents";
import { documents } from "./words";

const identityForm = z.object({ document_type: z.enum(codesOf(documents)) });

const logins: Record<Resident["login"], string> = {
  get none() {
    return t("No login");
  },
  get invited() {
    return t("Invited, no password yet");
  },
  get active() {
    return t("Can sign in");
  },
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
                  <Button onClick={() => show({ name: "edit", resident })}>{t("Edit")}</Button>
                  {resident.kind === "person" && resident.login === "none" && (
                    <Button variant="primary" onClick={() => show({ name: "invite", resident })}>
                      {t("Invite to sign in")}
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
                  [t("Email"), resident.email ?? t("Not recorded")],
                  [t("Phone"), resident.phone ?? t("Not recorded")],
                  [
                    t("Login"),
                    resident.kind === "organisation"
                      ? t("Organisations do not sign in")
                      : logins[resident.login],
                  ],
                  ...(resident.kind === "person"
                    ? ([
                        [
                          t("Identity"),
                          resident.identity_check
                            ? t("{checked_by} saw a {value} on {checked_at}", {
                                checked_by: resident.identity_check.checked_by,
                                value:
                                  documents[resident.identity_check.document_type].toLowerCase(),
                                checked_at: formatDate(resident.identity_check.checked_at),
                              })
                            : t("Not checked"),
                        ],
                      ] as [string, string][])
                    : []),
                ]}
              />
              <div className="flex flex-wrap gap-x-6">
                {may("resident.identity.verify") && resident.kind === "person" && (
                  <Button variant="quiet" onClick={() => show({ name: "identity", resident })}>
                    {t("Record an identity check")}
                  </Button>
                )}
                {mayManage && resident.login !== "none" && (
                  <Button variant="quiet" onClick={() => show({ name: "detach", resident })}>
                    {t("Remove login")}
                  </Button>
                )}
              </div>
            </Panel>
            <Section title={t("Units")}>
              <Panel>
                {resident.units.length === 0 ? (
                  <Empty>
                    {t(
                      "No unit is linked to {display_name} yet. Open a unit to add them as an owner or occupant.",
                      { display_name: resident.display_name },
                    )}
                  </Empty>
                ) : (
                  <table className="table">
                    <thead>
                      <tr>
                        <th scope="col">{t("Unit")}</th>
                        <th scope="col">{t("As")}</th>
                        <th scope="col">{t("Period")}</th>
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
                          <td data-label={t("As")}>
                            {unit.relation === "owner"
                              ? t("Owner")
                              : t("Occupant: {value}", {
                                  value: relationships[unit.relation].toLowerCase(),
                                })}{" "}
                            {unit.verification_status === "pending" && (
                              <Badge attention>{t("Waiting for verification")}</Badge>
                            )}
                            {unit.verification_status === "rejected" && (
                              <Badge>{t("Rejected")}</Badge>
                            )}
                          </td>
                          <td data-label={t("Period")}>{formatPeriod(unit)}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </Panel>
            </Section>
            {resident.kind === "person" && can("resident.emergency_contact.view") && (
              <Section title={t("In an emergency")}>
                {showsContacts ? (
                  <EmergencyContacts residentId={id} />
                ) : (
                  <div className="space-y-3">
                    <p className="max-w-prose text-muted-foreground">
                      {t(
                        "Whom to call if something happens to {display_name}. The audit trail records that you looked.",
                        { display_name: resident.display_name },
                      )}
                    </p>
                    <Button onClick={() => setShowsContacts(true)}>
                      {t("Show emergency contacts")}
                    </Button>
                  </div>
                )}
              </Section>
            )}
          </div>
          {open?.name === "edit" && (
            <FormDialog
              title={t("Edit {display_name}", { display_name: open.resident.display_name })}
              schema={residentChange}
              defaults={{
                display_name: open.resident.display_name,
                email: open.resident.email ?? "",
                phone: open.resident.phone ?? "",
              }}
              save={t("Save changes")}
              onClose={close}
              onSave={async (values) => {
                await call(
                  api.PATCH("/residents/{residentId}", {
                    params: { path },
                    body: { ...values, version: open.resident.version },
                  }),
                );
                await finish(t("Changes saved."));
              }}
            >
              {(form) => (
                <>
                  <Input form={form} name="display_name" label={t("Name")} />
                  <Input
                    form={form}
                    name="email"
                    type="email"
                    label={t("Email (optional)")}
                    hint={
                      open.resident.login === "none"
                        ? undefined
                        : t(
                            "This is the contact address. The address they sign in with stays the same.",
                          )
                    }
                  />
                  <Input form={form} name="phone" type="tel" label={t("Phone (optional)")} />
                </>
              )}
            </FormDialog>
          )}
          {open?.name === "invite" && (
            <ActionDialog
              title={t("Invite {display_name} to sign in?", {
                display_name: resident.display_name,
              })}
              confirm={t("Send invitation")}
              tone="primary"
              onClose={close}
              onSave={async () => {
                await call(api.POST("/residents/{residentId}/invitation", { params: { path } }));
                await finish(
                  t("{display_name} can now sign in with {email}.", {
                    display_name: resident.display_name,
                    email: resident.email,
                  }),
                );
              }}
            >
              {resident.email ? (
                <p>
                  {tx(
                    "Someone new to CommunityOS gets an email at <1>{email}</1> to set a password. They see the society only while they own or live in a unit.",
                    { email: resident.email },
                    { 1: (inner) => <strong className="font-semibold break-all">{inner}</strong> },
                  )}
                </p>
              ) : (
                <p>{t("Add an email address first. The invitation goes there.")}</p>
              )}
            </ActionDialog>
          )}
          {open?.name === "identity" && (
            <FormDialog
              title={t("Record an identity check of {display_name}", {
                display_name: resident.display_name,
              })}
              schema={identityForm}
              defaults={{ document_type: "passport" }}
              save={t("Record check")}
              onClose={close}
              onSave={async (body) => {
                await call(
                  api.POST("/residents/{residentId}/identity-checks", { params: { path }, body }),
                );
                await finish(t("The identity check was recorded."));
              }}
            >
              {(form) => (
                <>
                  <p>
                    {t(
                      "Do this after you have seen the original document. Neither its number nor a copy is kept.",
                    )}
                  </p>
                  <Select
                    form={form}
                    name="document_type"
                    label={t("Document you saw")}
                    options={choices(documents)}
                  />
                </>
              )}
            </FormDialog>
          )}
          {open?.name === "detach" && (
            <ActionDialog
              title={t("Remove the login of {display_name}?", {
                display_name: resident.display_name,
              })}
              confirm={t("Remove login")}
              onClose={close}
              onSave={async () => {
                await call(api.DELETE("/residents/{residentId}/login", { params: { path } }));
                await finish(
                  t("{display_name} no longer sees this society.", {
                    display_name: resident.display_name,
                  }),
                );
              }}
            >
              <p>
                {t(
                  "They lose sight of this society at once. Their record and units stay as they are, and you can invite them again.",
                )}
              </p>
            </ActionDialog>
          )}
        </>
      )}
    </Loaded>
  );
}
