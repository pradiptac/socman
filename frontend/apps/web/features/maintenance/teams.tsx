"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, Select } from "@/components/forms";
import { Badge, Button, Empty, Loaded, PageHeader, Panel } from "@/components/ui";
import { useClubs } from "@/features/clubs/data";
import { api, call, type Department } from "@/lib/api/client";
import { text } from "@/lib/forms";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { roleName } from "@/lib/standard-names";

import { MaintenanceTabs } from "./tabs";

const named = z.object({ name: text(60) });
const newTeam = named.extend({ club_id: z.string().transform((value) => value || null) });

export function useTeams(enabled = true) {
  const { societyId } = useCurrent();
  return useQuery({
    queryKey: ["teams", societyId],
    queryFn: async () =>
      (
        await call(
          api.GET("/societies/{societyId}/departments", { params: { path: { societyId } } }),
        )
      ).data,
    enabled,
  });
}

export function Teams() {
  const { can, may, societyId } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<
    { name: "add" } | { name: "rename" | "close" | "open"; team: Department }
  >();
  const teams = useTeams();
  const manages = may("society.department.manage");
  const clubs = useClubs(can("club.club.view"));
  const clubName = (id: string | null) => clubs.data?.find((club) => club.id === id)?.name;
  const change = (team: Department, next: Partial<Department>) =>
    call(
      api.PATCH("/departments/{departmentId}", {
        params: { path: { departmentId: team.id } },
        body: { name: team.name, status: team.status, version: team.version, ...next },
      }),
    );
  return (
    <>
      <MaintenanceTabs />
      <PageHeader
        title={t("Teams")}
        intro={t(
          "A request goes to the team for its kind. The supervisor of the team decides who does it.",
        )}
        action={
          manages && (
            <Button variant="primary" onClick={() => show({ name: "add" })}>
              <Plus aria-hidden />
              {t("Add a team")}
            </Button>
          )
        }
      />
      <Done message={done} />
      <Loaded query={teams}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                {t(
                  "There is no team yet. Until there is one, requests go to the maintenance manager.",
                )}
              </Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((team) => (
                  <li key={team.id} className="space-y-2 px-4 py-4">
                    <div className="flex flex-wrap items-center justify-between gap-x-6">
                      <h2>
                        {team.name} {team.status === "closed" && <Badge>{t("Closed")}</Badge>}{" "}
                        {clubName(team.club_id) && <Badge>{clubName(team.club_id)}</Badge>}
                      </h2>
                      {manages && (
                        <div className="flex flex-wrap gap-x-4">
                          <Button variant="quiet" onClick={() => show({ name: "rename", team })}>
                            {t("Rename")}
                            <span className="sr-only"> {team.name}</span>
                          </Button>
                          <Button
                            variant="quiet"
                            onClick={() =>
                              show({ name: team.status === "active" ? "close" : "open", team })
                            }
                          >
                            {team.status === "active" ? t("Close") : t("Open again")}
                            <span className="sr-only"> {team.name}</span>
                          </Button>
                        </div>
                      )}
                    </div>
                    {team.members.length === 0 ? (
                      <p className="text-muted-foreground">
                        {t("Nobody works in this team yet.")}{" "}
                        {can("iam.role.assign") && (
                          <Link href="/people" className="link">
                            {t("Give someone a role in it")}
                          </Link>
                        )}
                      </p>
                    ) : (
                      <ul className="flex flex-wrap gap-x-10 gap-y-1">
                        {team.members.map((member) => (
                          <li key={member.user_id + member.role_name}>
                            <span className="font-medium">{member.display_name}</span>
                            <span className="block text-sm text-muted-foreground">
                              {roleName(member.role_name)}
                            </span>
                          </li>
                        ))}
                      </ul>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </Panel>
        )}
      </Loaded>

      {open?.name === "add" && (
        <FormDialog
          title={t("Add a team")}
          schema={newTeam}
          defaults={{ name: "", club_id: "" }}
          save={t("Add team")}
          onClose={close}
          onSave={async (body) => {
            await call(
              api.POST("/societies/{societyId}/departments", {
                params: { path: { societyId } },
                body,
              }),
            );
            await finish(
              t(
                "{name} was added. Give people a role in it under “People”, and choose its kinds of requests under “Settings”.",
                { name: body.name },
              ),
            );
          }}
        >
          {(form) => (
            <>
              <Input form={form} name="name" label={t("Name")} hint={t("Such as Plumbing.")} />
              {!!clubs.data?.length && (
                <Select
                  form={form}
                  name="club_id"
                  label={t("Works for")}
                  empty={t("The whole society")}
                  options={clubs.data.map((club) => [club.id, club.name])}
                />
              )}
            </>
          )}
        </FormDialog>
      )}
      {open?.name === "rename" && (
        <FormDialog
          title={t("Rename {name}", { name: open.team.name })}
          schema={named}
          defaults={{ name: open.team.name }}
          save={t("Rename")}
          onClose={close}
          onSave={async (body) => {
            await change(open.team, body);
            await finish(t("The team is now called {name}.", { name: body.name }));
          }}
        >
          {(form) => <Input form={form} name="name" label={t("Name")} />}
        </FormDialog>
      )}
      {open?.name === "close" && (
        <ActionDialog
          title={t("Close {name}?", { name: open.team.name })}
          confirm={t("Close team")}
          onClose={close}
          onSave={async () => {
            await change(open.team, { status: "closed" });
            await finish(t("{name} is closed.", { name: open.team.name }));
          }}
        >
          <p>{t("Nobody can be added to it, and no kind of request can go to it.")}</p>
        </ActionDialog>
      )}
      {open?.name === "open" && (
        <ActionDialog
          title={t("Open {name} again?", { name: open.team.name })}
          confirm={t("Open team")}
          tone="primary"
          onClose={close}
          onSave={async () => {
            await change(open.team, { status: "active" });
            await finish(t("{name} is open again.", { name: open.team.name }));
          }}
        >
          <p>{t("It can take requests again.")}</p>
        </ActionDialog>
      )}
    </>
  );
}
