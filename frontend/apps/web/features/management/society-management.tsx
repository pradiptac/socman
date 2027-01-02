"use client";

import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { Done, FormDialog, Input, ReasonDialog, Select } from "@/components/forms";
import { Badge, Button, Loaded, Panel, Section } from "@/components/ui";
import { api, call, type ManagementLink, type Society } from "@/lib/api/client";
import { text } from "@/lib/forms";
import { formatDate } from "@/lib/format";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { roleName } from "@/lib/standard-names";

import { useCompanies } from "./companies";

/** Who looks after a society: a company of the same account, or another one that was let in. */
export function SocietyManagement({ society }: { society: Society }) {
  const { me, may, can } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<
    { name: "offer" } | { name: "place"; society: Society } | { name: "end"; link: ManagementLink }
  >();
  const path = { societyId: society.id };
  const links = useQuery({
    queryKey: ["management-links", society.id],
    queryFn: async () =>
      (await call(api.GET("/societies/{societyId}/management-links", { params: { path } }))).data,
  });
  const inAccount = me.context.kind === "tenant" && can("tenant.society.view");
  const companies = useCompanies(inAccount);
  const company = companies.data?.find((c) => c.id === society.organization_id);
  const mayManage = may("society.management.manage");

  return (
    <>
      <Done message={done} />
      {inAccount && (companies.data?.length ?? 0) > 0 && (
        <Section
          title={t("Company")}
          action={
            may("tenant.organization.manage") && (
              <Button onClick={() => show({ name: "place", society })}>
                {t("Change company")}
              </Button>
            )
          }
        >
          <p>
            {company
              ? t("{name} looks after this society.", { name: company.name })
              : t("No company is chosen for this society.")}
          </p>
        </Section>
      )}
      <Section
        title={t("Outside management company")}
        action={
          mayManage &&
          links.data?.every((link) => link.status === "ended") && (
            <Button onClick={() => show({ name: "offer" })}>{t("Give a company access")}</Button>
          )
        }
      >
        <Loaded query={links}>
          {(rows) => {
            const live = rows.find((link) => link.status !== "ended");
            const ended = rows.filter((link) => link.status === "ended");
            return (
              <div className="space-y-4">
                {!live && (
                  <p>
                    {t(
                      "No outside company has access. If the society hires one, its staff can work here while all data stays with the society.",
                    )}
                  </p>
                )}
                {live && (
                  <Panel className="space-y-3 p-6">
                    <p className="flex flex-wrap items-center gap-3">
                      <strong className="font-semibold">{live.company_name}</strong>
                      {live.status === "offered" ? (
                        <Badge attention>{t("Has not accepted yet")}</Badge>
                      ) : (
                        <Badge>
                          {t("Has access since {accepted_at}", {
                            accepted_at: formatDate(live.accepted_at!),
                          })}
                        </Badge>
                      )}
                    </p>
                    <Staff link={live} />
                    {mayManage && (
                      <Button onClick={() => show({ name: "end", link: live })}>
                        {live.status === "offered" ? t("Take back the offer") : t("End access")}
                      </Button>
                    )}
                  </Panel>
                )}
                {ended.length > 0 && (
                  <ul className="text-sm text-muted-foreground">
                    {ended.map((link) => (
                      <li key={link.id}>
                        {t("{company_name}, until {ended_at}: {end_reason}", {
                          company_name: link.company_name,
                          ended_at: formatDate(link.ended_at!),
                          end_reason: link.end_reason,
                        })}
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            );
          }}
        </Loaded>
      </Section>

      {open?.name === "place" && (
        <FormDialog
          title={t("Which company looks after {name}?", { name: open.society.name })}
          schema={z.object({ organization_id: z.string().transform((id) => id || null) })}
          defaults={{ organization_id: open.society.organization_id ?? "" }}
          save={t("Save")}
          onClose={close}
          onSave={async (body) => {
            await call(
              api.PUT("/societies/{societyId}/organization", {
                params: { path },
                body: { ...body, version: open.society.version },
              }),
            );
            await finish(t("The company was changed."));
          }}
        >
          {(form) => (
            <Select
              form={form}
              name="organization_id"
              label={t("Company")}
              empty={t("None")}
              options={(companies.data ?? [])
                .filter((c) => c.status === "active" || c.id === open.society.organization_id)
                .map((c) => [c.id, c.name])}
            />
          )}
        </FormDialog>
      )}
      {open?.name === "offer" && (
        <FormDialog
          title={t("Give a management company access")}
          schema={z.object({ company_code: text(50) })}
          defaults={{ company_code: "" }}
          save={t("Offer access")}
          onClose={close}
          onSave={async (body) => {
            await call(
              api.POST("/societies/{societyId}/management-links", { params: { path }, body }),
            );
            await finish(t("The offer was made. The company gets access when it accepts."));
          }}
        >
          {(form) => (
            <>
              <p>
                {t(
                  "The company chooses which of its people work for {name} and in which role. You see them here, and you can end the access at any time.",
                  { name: society.name },
                )}
              </p>
              <Input
                form={form}
                name="company_code"
                autoCapitalize="none"
                label={t("Company code")}
                hint={t("Ask the company for the code of its CommunityOS account.")}
              />
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "end" && (
        <ReasonDialog
          title={
            open.link.status === "offered"
              ? t("Take back the offer to {company_name}?", {
                  company_name: open.link.company_name,
                })
              : t("End the access of {company_name}?", { company_name: open.link.company_name })
          }
          confirm={open.link.status === "offered" ? t("Take back") : t("End access")}
          onClose={close}
          onSave={async (reason) => {
            await call(
              api.POST("/management-links/{managementLinkId}/end", {
                params: { path: { managementLinkId: open.link.id } },
                body: { reason },
              }),
            );
            await finish(
              t("{company_name} no longer has access.", { company_name: open.link.company_name }),
            );
          }}
        >
          <p>
            {t(
              "Its people lose access to this society at once. What they recorded stays. The company can read your reason.",
            )}
          </p>
        </ReasonDialog>
      )}
    </>
  );
}

function Staff({ link }: { link: ManagementLink }) {
  if (link.status !== "active") return null;
  if (link.staff.length === 0) return <p>{t("Nobody from the company works here yet.")}</p>;
  return (
    <ul>
      {link.staff.map((person) => (
        <li key={person.user_id}>
          {person.display_name}: {roleName(person.role_names) || t("no role")}
        </li>
      ))}
    </ul>
  );
}
