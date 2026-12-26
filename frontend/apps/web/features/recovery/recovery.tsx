"use client";

import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, TextArea, type Form } from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  Facts,
  Loaded,
  LoadMore,
  Notice,
  PageHeader,
  Panel,
} from "@/components/ui";
import { api, call, type Recovery, type Tenant } from "@/lib/api/client";
import { email, text } from "@/lib/forms";
import { formatDateTime } from "@/lib/format";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

const states: Record<Recovery["status"], string> = {
  requested: "Waits for a colleague",
  not_needed: "They signed in themselves",
  over: "Nobody answered in time",
  approved: "Let in",
  declined: "Turned down",
  withdrawn: "Taken back",
};

type Open = { name: "ask" } | { name: "approve" | "decline" | "withdraw"; of: Recovery };

const about = (r: Recovery) =>
  r.kind === "two_step"
    ? `${r.person_name} lost their second step`
    : `${r.person_name} as administrator of ${r.tenant_name}`;

/** For our own staff: people who cannot help themselves. One checks who it is, another decides. */
export function Recoveries() {
  const { can } = useCurrent();
  const requests = usePages(["recoveries"], (cursor) =>
    call(api.GET("/platform/recoveries", { params: { query: { cursor } } })),
  );
  const { open, done, show, close, finish } = useDialogs<Open>();
  const path = (r: Recovery) => ({ params: { path: { recoveryId: r.id } } });
  return (
    <>
      <PageHeader
        title="Account recovery"
        intro="For people who lost their phone and their recovery codes, and for accounts that nobody can open any more. One of us checks who it is, and another decides. To name a new administrator, open the customer account."
        action={
          can("platform.recovery.request") && (
            <Button variant="primary" onClick={() => show({ name: "ask" })}>
              Let somebody back in
            </Button>
          )
        }
      />
      <Done message={done} />
      <Loaded query={requests}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>Nobody had to be let back in yet.</Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((r) => (
                  <li key={r.id} className="space-y-3 p-4">
                    <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
                      <h2 className="text-lg">{about(r)}</h2>
                      <Badge attention={r.status === "requested" || r.status === "not_needed"}>
                        {states[r.status]}
                      </Badge>
                    </div>
                    {r.status === "not_needed" && (
                      <Notice tone="warning">
                        {r.kind === "two_step" ? r.person_name : "An administrator of the account"}{" "}
                        signed in with two-step verification after this was asked. Nothing is lost,
                        and somebody may have pretended to be them. Turn it down.
                      </Notice>
                    )}
                    <Facts
                      items={[
                        ["Email", r.person_email],
                        ["What happened", r.reason],
                        ["How it was checked", r.identity_check],
                        ["Asked", `${formatDateTime(r.requested_at)} by ${r.requested_by_name}`],
                        ...(r.status === "requested" && r.waits_until
                          ? ([
                              [
                                "The administrators can answer until",
                                formatDateTime(r.waits_until),
                              ],
                            ] as [string, string][])
                          : []),
                        ...(r.decided_at
                          ? ([
                              [
                                "Decided",
                                `${formatDateTime(r.decided_at)} by ${r.decided_by_name}`,
                              ],
                            ] as [string, string][])
                          : []),
                      ]}
                    />
                    <div className="flex flex-wrap gap-3">
                      {can("platform.recovery.approve") &&
                        !r.mine &&
                        (r.status === "requested" || r.status === "not_needed") && (
                          <>
                            {r.status === "requested" && !r.waits_until && (
                              <Button
                                variant="primary"
                                onClick={() => show({ name: "approve", of: r })}
                              >
                                Let in<span className="sr-only"> {r.person_name}</span>
                              </Button>
                            )}
                            <Button onClick={() => show({ name: "decline", of: r })}>
                              Turn down<span className="sr-only"> {r.person_name}</span>
                            </Button>
                          </>
                        )}
                      {r.mine && (r.status === "requested" || r.status === "not_needed") && (
                        <Button onClick={() => show({ name: "withdraw", of: r })}>
                          Take back<span className="sr-only"> for {r.person_name}</span>
                        </Button>
                      )}
                    </div>
                  </li>
                ))}
              </ul>
            )}
            <LoadMore query={requests} />
          </Panel>
        )}
      </Loaded>
      {open?.name === "ask" && (
        <AskTwoStep
          onClose={close}
          onDone={() => finish("The person was told, and a colleague has to decide.")}
        />
      )}
      {open?.name === "approve" && (
        <ActionDialog
          title={
            open.of.kind === "two_step"
              ? `Let ${open.of.person_name} back in?`
              : `Make ${open.of.person_name} administrator of ${open.of.tenant_name}?`
          }
          confirm="Let in"
          tone="primary"
          onClose={close}
          onSave={async () => {
            await call(api.POST("/platform/recoveries/{recoveryId}/approve", path(open.of)));
            await finish(
              open.of.kind === "two_step"
                ? `${open.of.person_name} got an email with a link to choose a new password.`
                : `${open.of.person_name} is an administrator of ${open.of.tenant_name} and was told by email.`,
            );
          }}
        >
          <div className="space-y-3">
            <p>
              {open.of.requested_by_name} checked it like this: {open.of.identity_check}
            </p>
            <p>
              {open.of.kind === "two_step"
                ? "Their second step, their password and every sign-in end now. They choose a new password through their mailbox."
                : "They can then see everything of this account and give roles to others."}{" "}
              Agree only if you would have trusted this check yourself.
            </p>
          </div>
        </ActionDialog>
      )}
      {open?.name === "decline" && (
        <ActionDialog
          title={`Turn down the request for ${open.of.person_name}?`}
          confirm="Turn down"
          onClose={close}
          onSave={async () => {
            await call(api.POST("/platform/recoveries/{recoveryId}/decline", path(open.of)));
            await finish("The request was turned down.");
          }}
        >
          <p>Nothing changes. Tell {open.of.requested_by_name} why.</p>
        </ActionDialog>
      )}
      {open?.name === "withdraw" && (
        <ActionDialog
          title="Take back the request?"
          confirm="Take back"
          onClose={close}
          onSave={async () => {
            await call(api.POST("/platform/recoveries/{recoveryId}/withdraw", path(open.of)));
            await finish("It was taken back.");
          }}
        >
          <p>Nothing changes for {open.of.person_name}.</p>
        </ActionDialog>
      )}
    </>
  );
}

const checked = { reason: text(500), identity_check: text(500) };

function Check({ form }: { form: Form<{ reason: string; identity_check: string }> }) {
  return (
    <>
      <TextArea form={form} name="reason" label="What happened" rows={2} />
      <TextArea
        form={form}
        name="identity_check"
        label="How you checked who it is"
        hint="For example: called back on the number in the contract. Never write down the number of a document."
        rows={3}
      />
    </>
  );
}

const personForm = z.object({ email, ...checked });

function AskTwoStep({ onClose, onDone }: { onClose: () => void; onDone: () => Promise<unknown> }) {
  return (
    <FormDialog
      title="Let somebody back in"
      schema={personForm}
      defaults={{ email: "", reason: "", identity_check: "" }}
      save="Ask a colleague"
      onClose={onClose}
      onSave={async (body) => {
        await call(api.POST("/platform/recoveries", { body: { kind: "two_step", ...body } }));
        await onDone();
      }}
    >
      {(form) => (
        <>
          <p>
            They get an email now. If they sign in as usual afterwards, the request stops by itself.
          </p>
          <Input form={form} name="email" label="Email they sign in with" type="email" />
          <Check form={form as unknown as Form<{ reason: string; identity_check: string }>} />
        </>
      )}
    </FormDialog>
  );
}

const administratorForm = z.object({ name: text(120), email, ...checked });

export function NameAdministrator({
  tenant,
  onClose,
  onDone,
}: {
  tenant: Tenant;
  onClose: () => void;
  onDone: () => Promise<unknown>;
}) {
  return (
    <FormDialog
      title={`A new administrator for ${tenant.name}`}
      schema={administratorForm}
      defaults={{ name: "", email: "", reason: "", identity_check: "" }}
      save="Ask a colleague"
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/platform/recoveries", {
            body: { kind: "administrator", tenant_id: tenant.id, ...body },
          }),
        );
        await onDone();
      }}
    >
      {(form) => (
        <>
          <p>
            Only if nobody who is an administrator now can be reached. They get an email and have
            three days to answer.
          </p>
          <Input form={form} name="name" label="Name" />
          <Input form={form} name="email" label="Email" type="email" />
          <Check form={form as unknown as Form<{ reason: string; identity_check: string }>} />
        </>
      )}
    </FormDialog>
  );
}
