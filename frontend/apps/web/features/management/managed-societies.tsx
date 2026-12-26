"use client";

import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, ReasonDialog, Select } from "@/components/forms";
import { Badge, Button, Empty, Loaded, PageHeader, Panel } from "@/components/ui";
import { api, call, type ManagementLink } from "@/lib/api/client";
import { chosen } from "@/lib/forms";
import { formatDate } from "@/lib/format";
import { useRoles } from "@/lib/roles";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

type Open =
  | { name: "accept" | "leave" | "send"; link: ManagementLink }
  | { name: "recall"; link: ManagementLink; person: ManagementLink["staff"][number] };

/** Societies of other accounts that let this company in. */
export function ManagedSocieties() {
  const { me, may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<Open>();
  const tenantId = me.context.tenant_id!;
  const links = useQuery({
    queryKey: ["management-links", "company", tenantId],
    queryFn: async () =>
      (
        await call(
          api.GET("/tenants/{tenantId}/management-links", { params: { path: { tenantId } } }),
        )
      ).data,
  });
  const account = useQuery({
    queryKey: ["account", tenantId],
    queryFn: async () =>
      (await call(api.GET("/tenants/{tenantId}", { params: { path: { tenantId } } }))).data,
  });
  const mayManage = may("tenant.management.manage");
  return (
    <>
      <PageHeader
        title="Societies of other accounts"
        intro={`Societies that keep their own account and let ${me.context.tenant_name} work in it.`}
      />
      <Done message={done} />
      {account.data?.may_manage_others && (
        <p className="mb-6">
          To let you in, a society enters your account code{" "}
          <strong className="font-semibold">{account.data.code}</strong> under its details.
        </p>
      )}
      <Loaded query={links}>
        {(rows) =>
          rows.length === 0 ? (
            <Panel>
              <Empty>
                {account.data?.may_manage_others === false
                  ? "Your account looks after its own societies only."
                  : "No society has offered you access."}
              </Empty>
            </Panel>
          ) : (
            <ul className="space-y-4">
              {rows.map((link) => (
                <li key={link.id}>
                  <Panel className="space-y-4 p-6">
                    <div className="flex flex-wrap items-center justify-between gap-3">
                      <h2>{link.society_name}</h2>
                      {link.status === "offered" && <Badge attention>Offers you access</Badge>}
                      {link.status === "active" && (
                        <Badge>Since {formatDate(link.accepted_at!)}</Badge>
                      )}
                      {link.status === "ended" && <Badge>Ended {formatDate(link.ended_at!)}</Badge>}
                    </div>
                    {link.status === "ended" && <p>Reason: {link.end_reason}</p>}
                    {link.status === "active" && (
                      <ul aria-label={`Your people in ${link.society_name}`}>
                        {link.staff.length === 0 && (
                          <li>None of your people work there yet, so nobody has access.</li>
                        )}
                        {link.staff.map((person) => (
                          <li
                            key={person.user_id}
                            className="flex flex-wrap items-center gap-x-4 border-t border-border first:border-t-0"
                          >
                            <span>
                              <span className="font-semibold">{person.display_name}</span>:{" "}
                              {person.role_names || "no role"}
                            </span>
                            {mayManage && (
                              <Button
                                variant="quiet"
                                onClick={() => show({ name: "recall", link, person })}
                              >
                                Call back
                                <span className="sr-only"> {person.display_name}</span>
                              </Button>
                            )}
                          </li>
                        ))}
                      </ul>
                    )}
                    {mayManage && link.status !== "ended" && (
                      <div className="flex flex-wrap gap-3">
                        {link.status === "offered" ? (
                          <Button variant="primary" onClick={() => show({ name: "accept", link })}>
                            Accept
                          </Button>
                        ) : (
                          <Button variant="primary" onClick={() => show({ name: "send", link })}>
                            Send someone
                          </Button>
                        )}
                        <Button onClick={() => show({ name: "leave", link })}>
                          {link.status === "offered" ? "Decline" : "Give the society back"}
                        </Button>
                      </div>
                    )}
                  </Panel>
                </li>
              ))}
            </ul>
          )
        }
      </Loaded>
      {open?.name === "accept" && (
        <ActionDialog
          title={`Look after ${open.link.society_name}?`}
          confirm="Accept"
          tone="primary"
          onClose={close}
          onSave={async () => {
            await call(
              api.POST("/management-links/{managementLinkId}/accept", {
                params: { path: { managementLinkId: open.link.id } },
              }),
            );
            await finish(`You now look after ${open.link.society_name}. Next, send someone.`);
          }}
        >
          <p>
            You can then send your people there, each with a role. The data stays with the society.
          </p>
        </ActionDialog>
      )}
      {open?.name === "leave" && (
        <ReasonDialog
          title={
            open.link.status === "offered"
              ? `Decline ${open.link.society_name}?`
              : `Give ${open.link.society_name} back?`
          }
          confirm={open.link.status === "offered" ? "Decline" : "Give back"}
          onClose={close}
          onSave={async (reason) => {
            await call(
              api.POST("/management-links/{managementLinkId}/decline", {
                params: { path: { managementLinkId: open.link.id } },
                body: { reason },
              }),
            );
            await finish(`You no longer look after ${open.link.society_name}.`);
          }}
        >
          <p>Your people lose access to it at once. The society can read your reason.</p>
        </ReasonDialog>
      )}
      {open?.name === "send" && <Send link={open.link} onClose={close} onDone={finish} />}
      {open?.name === "recall" && (
        <ActionDialog
          title={`Call ${open.person.display_name} back?`}
          confirm="Call back"
          onClose={close}
          onSave={async () => {
            await call(
              api.DELETE("/management-links/{managementLinkId}/staff/{userId}", {
                params: { path: { managementLinkId: open.link.id, userId: open.person.user_id } },
              }),
            );
            await finish(
              `${open.person.display_name} no longer has access to ${open.link.society_name}.`,
            );
          }}
        >
          <p>They lose access to {open.link.society_name} and every role they have there.</p>
        </ActionDialog>
      )}
    </>
  );
}

const sending = z.object({
  user_id: chosen("Choose a person."),
  role: chosen("Choose a role."),
});

function Send({
  link,
  onClose,
  onDone,
}: {
  link: ManagementLink;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const people = usePages(["members"], (cursor) =>
    call(api.GET("/iam/memberships", { params: { query: { cursor } } })),
  );
  const roles = useRoles();
  const there = link.staff.map((person) => person.user_id);
  const { hasNextPage, isFetchingNextPage, fetchNextPage } = people;
  return (
    <FormDialog
      title={`Send someone to ${link.society_name}`}
      schema={sending}
      defaults={{ user_id: "", role: "" }}
      save="Send"
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/management-links/{managementLinkId}/staff", {
            params: { path: { managementLinkId: link.id } },
            body,
          }),
        );
        const name = people.data?.find((person) => person.user_id === body.user_id)?.display_name;
        await onDone(`${name} finds ${link.society_name} in their workspaces.`);
      }}
    >
      {(form) => (
        <>
          <Select
            form={form}
            name="user_id"
            label="Person"
            hint="Someone from your own list of people."
            empty="Choose a person"
            options={(people.data ?? [])
              .filter((person) => !there.includes(person.user_id))
              .map((person) => [person.user_id, person.display_name])}
          />
          {hasNextPage && (
            <Button variant="quiet" busy={isFetchingNextPage} onClick={() => fetchNextPage()}>
              Show more people
            </Button>
          )}
          <Select
            form={form}
            name="role"
            label={`Role in ${link.society_name}`}
            empty="Choose a role"
            options={(roles.data ?? [])
              .filter((role) => role.assignable_scopes.includes("society"))
              .map((role) => [role.code, role.name])}
          />
        </>
      )}
    </FormDialog>
  );
}
