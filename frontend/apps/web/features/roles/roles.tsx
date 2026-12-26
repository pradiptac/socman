"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";

import { Button, ConfirmDialog, Empty, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { api, call, type RoleAssignment } from "@/lib/api/client";
import { formatDate } from "@/lib/format";
import { isRoleOf, useRoles } from "@/lib/roles";
import { useCurrent } from "@/lib/session";
import { usePages } from "@/lib/use-pages";

export function Roles() {
  return (
    <>
      <PageHeader
        title="Roles"
        intro="A role decides what a person can see and do in this workspace."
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
        Who has which role
      </h2>
      <Loaded query={assignments}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>
                Nobody has a role here.{" "}
                {mayAssign && (
                  <Link href="/people" className="link">
                    Give someone a role
                  </Link>
                )}
              </Empty>
            ) : (
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">Name</th>
                    <th scope="col">Role</th>
                    <th scope="col">From</th>
                    <th scope="col">Until</th>
                    <th scope="col">
                      <span className="sr-only">Actions</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((a) => (
                    <tr key={a.id}>
                      <td className="font-semibold">{a.display_name}</td>
                      <td data-label="Role">
                        {a.role_name}
                        {(a.gate_name ?? a.department_name ?? a.club_name) && (
                          <span className="text-muted-foreground">
                            , {a.gate_name ?? a.department_name ?? a.club_name}
                          </span>
                        )}
                      </td>
                      <td data-label="From">{formatDate(a.valid_from)}</td>
                      <td data-label="Until">
                        {a.valid_until ? formatDate(a.valid_until) : "No end date"}
                      </td>
                      <td className="sm:text-right">
                        {mayAssign && a.user_id !== me.user.id && (
                          <Button variant="quiet" onClick={() => setRemoving(a)}>
                            Take away
                            <span className="sr-only">
                              {" "}
                              {a.role_name} from {a.display_name}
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
      title={`Take away ${assignment.role_name}?`}
      confirm="Take role away"
      mutation={revoke}
      onClose={onClose}
    >
      <p>
        {assignment.display_name} stops being able to do what this role allows, starting with their
        next click. They stay in the list of people.
      </p>
    </ConfirmDialog>
  );
}

const accessNotes = { any: "", own: " (their own only)", assigned: " (assigned to them only)" };

function RoleGuide() {
  const { me } = useCurrent();
  const roles = useRoles();
  const permissions = useQuery({
    queryKey: ["permissions"],
    queryFn: async () => (await call(api.GET("/iam/permissions"))).data,
    staleTime: Infinity,
  });
  const names = new Map(permissions.data?.map((p) => [p.code, p.description]));
  return (
    <section aria-labelledby="guide">
      <h2 id="guide" className="mb-3">
        What each role allows
      </h2>
      <Loaded query={roles}>
        {(list) => (
          <Panel className="divide-y divide-border">
            {list
              .filter((role) => isRoleOf(role, me.context.kind))
              .map((role) => (
                <details key={role.code} className="group px-4 py-3">
                  <summary className="cursor-pointer">
                    <span className="font-semibold">{role.name}</span>
                    <span className="block text-muted-foreground sm:ml-3 sm:inline">
                      {role.description}
                    </span>
                  </summary>
                  {role.requires_mfa && (
                    <p className="mt-3">Works only for people who use two-step verification.</p>
                  )}
                  <ul className="mt-3 list-disc pl-5 sm:columns-2">
                    {role.permissions.map((p) => (
                      <li key={p.permission} className="break-inside-avoid py-0.5">
                        {names.get(p.permission) ?? p.permission}
                        {accessNotes[p.access]}
                      </li>
                    ))}
                  </ul>
                </details>
              ))}
          </Panel>
        )}
      </Loaded>
    </section>
  );
}
