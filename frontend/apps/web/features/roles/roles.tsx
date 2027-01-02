"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";

import { ActionDialog, Done } from "@/components/forms";
import {
  Badge,
  Button,
  ConfirmDialog,
  Empty,
  Loaded,
  LoadMore,
  PageHeader,
  Panel,
} from "@/components/ui";
import { api, call, type Role, type RoleAssignment } from "@/lib/api/client";
import { formatDate } from "@/lib/format";
import { t } from "@/lib/language";
import { isRoleOf, useRoles } from "@/lib/roles";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";
import { roleDuties, roleName } from "@/lib/standard-names";

import { OwnRole } from "./own-role";
import { rights } from "./rights";

export function Roles() {
  return (
    <>
      <PageHeader
        title={t("Roles")}
        intro={t("A role decides what a person can see and do in this workspace.")}
      />
      <div className="space-y-10">
        <Assignments />
        <RoleGuide />
      </div>
    </>
  );
}

function Assignments() {
  const { me, can } = useCurrent();
  const client = useQueryClient();
  const [removing, setRemoving] = useState<RoleAssignment>();
  const assignments = usePages(["assignments"], (cursor) =>
    call(api.GET("/iam/role-assignments", { params: { query: { cursor } } })),
  );
  const mayAssign = can("iam.role.assign") && !me.context.read_only;
  return (
    <section aria-labelledby="holders">
      <h2 id="holders" className="mb-3">
        {t("Who has which role")}
      </h2>
      <Loaded query={assignments}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                {t("Nobody has a role here.")}{" "}
                {mayAssign && (
                  <Link href="/people" className="link">
                    {t("Give someone a role")}
                  </Link>
                )}
              </Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Name")}</th>
                    <th scope="col">{t("Role")}</th>
                    <th scope="col">{t("From")}</th>
                    <th scope="col">{t("Until")}</th>
                    <th scope="col">
                      <span className="sr-only">{t("Actions")}</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((a) => (
                    <tr key={a.id}>
                      <td className="font-semibold">{a.display_name}</td>
                      <td data-label={t("Role")}>
                        {roleName(a.role_name)}
                        {(a.gate_name ?? a.department_name ?? a.club_name) && (
                          <span className="text-muted-foreground">
                            , {a.gate_name ?? a.department_name ?? a.club_name}
                          </span>
                        )}
                      </td>
                      <td data-label={t("From")}>{formatDate(a.valid_from)}</td>
                      <td data-label={t("Until")}>
                        {a.valid_until ? formatDate(a.valid_until) : t("No end date")}
                      </td>
                      <td className="sm:text-right">
                        {mayAssign && a.user_id !== me.user.id && (
                          <Button variant="quiet" onClick={() => setRemoving(a)}>
                            {t("Take away")}
                            <span className="sr-only">
                              {" "}
                              {t("{role_name} from {display_name}", {
                                role_name: roleName(a.role_name),
                                display_name: a.display_name,
                              })}
                            </span>
                          </Button>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
            <LoadMore query={assignments} />
          </Panel>
        )}
      </Loaded>
      {removing && (
        <TakeAway
          assignment={removing}
          onClose={() => setRemoving(undefined)}
          onDone={() => {
            setRemoving(undefined);
            return client.invalidateQueries({ queryKey: ["assignments"] });
          }}
        />
      )}
    </section>
  );
}

function TakeAway({
  assignment,
  onClose,
  onDone,
}: {
  assignment: RoleAssignment;
  onClose: () => void;
  onDone: () => void;
}) {
  const revoke = useMutation({
    mutationFn: () =>
      call(
        api.DELETE("/iam/role-assignments/{assignmentId}", {
          params: { path: { assignmentId: assignment.id } },
        }),
      ),
    onSuccess: onDone,
  });
  return (
    <ConfirmDialog
      title={t("Take away {role_name}?", { role_name: roleName(assignment.role_name) })}
      confirm={t("Take role away")}
      mutation={revoke}
      onClose={onClose}
    >
      <p>
        {t(
          "{display_name} stops being able to do what this role allows, starting with their next click. They stay in the list of people.",
          { display_name: assignment.display_name },
        )}
      </p>
    </ConfirmDialog>
  );
}

const accessNotes = {
  any: "",
  get own() {
    return t(" (their own only)");
  },
  get assigned() {
    return t(" (assigned to them only)");
  },
};

type RoleDialog = { name: "new" } | { name: "edit" | "retire"; role: Role };

function RoleGuide() {
  const { me, may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<RoleDialog>();
  const mayMake = may("iam.role.manage") && me.context.kind === "society";
  const roles = useRoles();
  const permissions = useQuery({
    queryKey: ["permissions"],
    queryFn: async () => (await call(api.GET("/iam/permissions"))).data,
    staleTime: Infinity,
  });
  const names = new Map(permissions.data?.map((p) => [p.code, p.description]));
  return (
    <section aria-labelledby="guide">
      <div className="mb-3 flex flex-wrap items-center justify-between gap-x-6 gap-y-2">
        <h2 id="guide">{t("What each role allows")}</h2>
        {mayMake && (
          <Button onClick={() => show({ name: "new" })}>{t("Make your own role")}</Button>
        )}
      </div>
      <Done message={done} />
      <Loaded query={roles}>
        {(list) => (
          <Panel className="divide-y divide-border">
            {list
              .filter((role) => isRoleOf(role, me.context.kind))
              .map((role) => (
                <details key={role.code} className="group px-4 py-3">
                  <summary className="cursor-pointer">
                    <span className="font-semibold">{roleName(role.name)}</span>
                    {role.own && (
                      <span className="ml-3">
                        <Badge>{t("Made here")}</Badge>
                      </span>
                    )}
                    <span className="block text-muted-foreground sm:ml-3 sm:inline">
                      {roleDuties(role.description)}
                    </span>
                  </summary>
                  {role.own && (
                    <p className="mt-3">
                      {role.holders === 0
                        ? t("Nobody has it now.")
                        : role.holders === 1
                          ? t("1 person has it.")
                          : t("{holders} people have it.", { holders: role.holders })}
                    </p>
                  )}
                  {role.requires_mfa && (
                    <p className="mt-3">
                      {t("Works only for people who use two-step verification.")}
                    </p>
                  )}
                  <ul className="mt-3 list-disc pl-5 sm:columns-2">
                    {role.permissions.map((p) => (
                      <li key={p.permission} className="break-inside-avoid py-0.5">
                        {rights[p.permission]?.() ?? names.get(p.permission) ?? p.permission}
                        {accessNotes[p.access]}
                      </li>
                    ))}
                  </ul>
                  {role.own && mayMake && (
                    <div className="mt-3 flex flex-wrap gap-3">
                      <Button onClick={() => show({ name: "edit", role })}>
                        {t("Change this role")}
                      </Button>
                      <Button onClick={() => show({ name: "retire", role })}>
                        {t("End this role")}
                      </Button>
                    </div>
                  )}
                </details>
              ))}
          </Panel>
        )}
      </Loaded>
      {(open?.name === "new" || open?.name === "edit") && (
        <OwnRole
          role={open.name === "edit" ? open.role : undefined}
          rights={permissions.data ?? []}
          onClose={close}
          onDone={finish}
        />
      )}
      {open?.name === "retire" && (
        <ActionDialog
          title={t("End the role {name}?", { name: roleName(open.role.name) })}
          confirm={t("End role")}
          onClose={close}
          onSave={async () => {
            await call(
              api.POST("/iam/roles/{roleId}/retire", {
                params: { path: { roleId: open.role.id } },
              }),
            );
            await finish(t("The role {name} has ended.", { name: roleName(open.role.name) }));
          }}
        >
          <p>
            {t("{value} It cannot be brought back.", {
              value:
                open.role.holders === 0
                  ? t("Nobody has it now.")
                  : t("{value} what this role allows, starting with their next click.", {
                      value:
                        open.role.holders === 1
                          ? t("1 person loses")
                          : t("{holders} people lose", { holders: open.role.holders }),
                    }),
            })}
          </p>
        </ActionDialog>
      )}
    </section>
  );
}
