"use client";

import { Plus } from "lucide-react";
import Link from "next/link";
import { useDeferredValue, useState } from "react";
import { z } from "zod";

import { FormDialog, Input, Select } from "@/components/forms";
import { Badge, Button, Empty, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { api, call } from "@/lib/api/client";
import { optionalEmail, optionalText, text } from "@/lib/forms";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { usePages } from "@/lib/use-pages";
import { useOpenNew } from "@/lib/use-open-new";

export function Residents() {
  const { me, may, societyId } = useCurrent();
  const openNew = useOpenNew();
  const [adding, setAdding] = useState(false);
  const [typed, setTyped] = useState("");
  const search = useDeferredValue(typed.trim());
  const residents = usePages(["residents", societyId, "list", search], (cursor) =>
    call(
      api.GET("/societies/{societyId}/residents", {
        params: { path: { societyId }, query: { search, cursor } },
      }),
    ),
  );
  const mayAdd = may("resident.profile.manage");
  return (
    <>
      <PageHeader
        title={t("Residents")}
        intro={t("Everyone who owns or lives in a unit of {society_name}, now or earlier.", {
          society_name: me.context.society_name,
        })}
        action={
          mayAdd && (
            <Button variant="primary" onClick={() => setAdding(true)}>
              <Plus aria-hidden />
              {t("Add resident")}
            </Button>
          )
        }
      />
      <input
        type="search"
        aria-label={t("Search residents by name or email")}
        placeholder={t("Search by name or email")}
        className="control mb-4 max-w-sm"
        value={typed}
        onChange={(event) => setTyped(event.target.value)}
      />
      <Loaded query={residents}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                {search
                  ? t("Nobody matches this search.")
                  : t(
                      "The register is empty. Add owners and occupants here, then link them to their units.",
                    )}
              </Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Name")}</th>
                    <th scope="col">{t("Units today")}</th>
                    <th scope="col">{t("Contact")}</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((resident) => (
                    <tr key={resident.id}>
                      <td>
                        <Link href={`/residents/${resident.id}`} className="link">
                          {resident.display_name}
                        </Link>
                        {resident.kind === "organisation" && (
                          <p className="mt-1">
                            <Badge>{t("Organisation")}</Badge>
                          </p>
                        )}
                      </td>
                      <td data-label={t("Units today")}>{resident.current_units || t("None")}</td>
                      <td data-label={t("Contact")} className="break-all">
                        {[resident.email, resident.phone].filter(Boolean).map((line) => (
                          <span key={line} className="sm:block">
                            {line}{" "}
                          </span>
                        ))}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={residents} words={t("Show more residents")} />
          </Panel>
        )}
      </Loaded>
      {adding && (
        <FormDialog
          title={t("Add resident")}
          schema={newResident}
          defaults={{ kind: "person", display_name: "", email: "", phone: "" }}
          save={t("Add resident")}
          onClose={() => setAdding(false)}
          onSave={async (body, key) => {
            const { data } = await call(
              api.POST("/societies/{societyId}/residents", {
                params: { path: { societyId }, header: { "Idempotency-Key": key } },
                body,
              }),
            );
            openNew(`/residents/${data.id}`);
          }}
        >
          {(form) => (
            <>
              <Select
                form={form}
                name="kind"
                label={t("Kind")}
                options={[
                  ["person", t("Person")],
                  ["organisation", t("Company or other organisation")],
                ]}
              />
              <Input form={form} name="display_name" label={t("Name")} />
              <Input
                form={form}
                name="email"
                type="email"
                label={t("Email (optional)")}
                hint={t("Needed only if this person will sign in.")}
              />
              <Input form={form} name="phone" type="tel" label={t("Phone (optional)")} />
            </>
          )}
        </FormDialog>
      )}
    </>
  );
}

const contact = {
  display_name: text(120),
  email: optionalEmail,
  phone: optionalText(30),
};
export const residentChange = z.object(contact);
const newResident = z.object({ kind: z.enum(["person", "organisation"]), ...contact });
