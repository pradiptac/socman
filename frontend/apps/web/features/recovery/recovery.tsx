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
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

const states: Record<Recovery["status"], string> = {
  get requested() {
    return t("Waits for a colleague");
  },
  get not_needed() {
    return t("They signed in themselves");
  },
  get over() {
    return t("Nobody answered in time");
  },
  get approved() {
    return t("Let in");
  },
  get declined() {
    return t("Turned down");
  },
  get withdrawn() {
    return t("Taken back");
  },
};

type Open = { name: "ask" } | { name: "approve" | "decline" | "withdraw"; of: Recovery };

const about = (r: Recovery) =>
  r.kind === "two_step"
    ? t("{person_name} lost their second step", { person_name: r.person_name })
    : t("{person_name} as administrator of {tenant_name}", {
        person_name: r.person_name,
        tenant_name: r.tenant_name,
      });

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
        title={t("Account recovery")}
        intro={t(
          "For people who lost their phone and their recovery codes, and for accounts that nobody can open any more. One of us checks who it is, and another decides. To name a new administrator, open the customer account.",
        )}
        action={
          can("platform.recovery.request") && (
            <Button variant="primary" onClick={() => show({ name: "ask" })}>
              {t("Let somebody back in")}
            </Button>
          )
        }
      />
      <Done message={done} />
      <Loaded query={requests}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("Nobody had to be let back in yet.")}</Empty>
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
                        {t(
                          "{value} signed in with two-step verification after this was asked. Nothing is lost, and somebody may have pretended to be them. Turn it down.",
                          {
                            value:
                              r.kind === "two_step"
                                ? r.person_name
                                : t("An administrator of the account"),
                          },
                        )}
                      </Notice>
                    )}
                    <Facts
                      items={[
                        [t("Email"), r.person_email],
                        [t("What happened"), r.reason],
                        [t("How it was checked"), r.identity_check],
                        [
                          t("Asked"),
                          t("{requested_at} by {requested_by_name}", {
                            requested_at: formatDateTime(r.requested_at),
                            requested_by_name: r.requested_by_name,
                          }),
                        ],
                        ...(r.status === "requested" && r.waits_until
                          ? ([
                              [
                                t("The administrators can answer until"),
                                formatDateTime(r.waits_until),
                              ],
                            ] as [string, string][])
                          : []),
                        ...(r.decided_at
                          ? ([
                              [
                                t("Decided"),
                                t("{decided_at} by {decided_by_name}", {
                                  decided_at: formatDateTime(r.decided_at),
                                  decided_by_name: r.decided_by_name,
                                }),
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
                                {t("Let in")}
                                <span className="sr-only"> {r.person_name}</span>
                              </Button>
                            )}
                            <Button onClick={() => show({ name: "decline", of: r })}>
                              {t("Turn down")}
                              <span className="sr-only"> {r.person_name}</span>
                            </Button>
                          </>
                        )}
                      {r.mine && (r.status === "requested" || r.status === "not_needed") && (
                        <Button onClick={() => show({ name: "withdraw", of: r })}>
                          {t("Take back")}
                          <span className="sr-only">
                            {" "}
                            {t("for {person_name}", { person_name: r.person_name })}
                          </span>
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
          onDone={() => finish(t("The person was told, and a colleague has to decide."))}
        />
      )}
      {open?.name === "approve" && (
        <ActionDialog
          title={
            open.of.kind === "two_step"
              ? t("Let {person_name} back in?", { person_name: open.of.person_name })
              : t("Make {person_name} administrator of {tenant_name}?", {
                  person_name: open.of.person_name,
                  tenant_name: open.of.tenant_name,
                })
          }
          confirm={t("Let in")}
          tone="primary"
          onClose={close}
          onSave={async () => {
            await call(api.POST("/platform/recoveries/{recoveryId}/approve", path(open.of)));
            await finish(
              open.of.kind === "two_step"
                ? t("{person_name} got an email with a link to choose a new password.", {
                    person_name: open.of.person_name,
                  })
                : t("{person_name} is an administrator of {tenant_name} and was told by email.", {
                    person_name: open.of.person_name,
                    tenant_name: open.of.tenant_name,
                  }),
            );
          }}
        >
          <div className="space-y-3">
            <p>
              {t("{requested_by_name} checked it like this: {identity_check}", {
                requested_by_name: open.of.requested_by_name,
                identity_check: open.of.identity_check,
              })}
            </p>
            <p>
              {t("{value} Agree only if you would have trusted this check yourself.", {
                value:
                  open.of.kind === "two_step"
                    ? t(
                        "Their second step, their password and every sign-in end now. They choose a new password through their mailbox.",
                      )
                    : t("They can then see everything of this account and give roles to others."),
              })}
            </p>
          </div>
        </ActionDialog>
      )}
      {open?.name === "decline" && (
        <ActionDialog
          title={t("Turn down the request for {person_name}?", {
            person_name: open.of.person_name,
          })}
          confirm={t("Turn down")}
          onClose={close}
          onSave={async () => {
            await call(api.POST("/platform/recoveries/{recoveryId}/decline", path(open.of)));
            await finish(t("The request was turned down."));
          }}
        >
          <p>
            {t("Nothing changes. Tell {requested_by_name} why.", {
              requested_by_name: open.of.requested_by_name,
            })}
          </p>
        </ActionDialog>
      )}
      {open?.name === "withdraw" && (
        <ActionDialog
          title={t("Take back the request?")}
          confirm={t("Take back")}
          onClose={close}
          onSave={async () => {
            await call(api.POST("/platform/recoveries/{recoveryId}/withdraw", path(open.of)));
            await finish(t("It was taken back."));
          }}
        >
          <p>{t("Nothing changes for {person_name}.", { person_name: open.of.person_name })}</p>
        </ActionDialog>
      )}
    </>
  );
}

const checked = { reason: text(500), identity_check: text(500) };

function Check({ form }: { form: Form<{ reason: string; identity_check: string }> }) {
  return (
    <>
      <TextArea form={form} name="reason" label={t("What happened")} rows={2} />
      <TextArea
        form={form}
        name="identity_check"
        label={t("How you checked who it is")}
        hint={t(
          "For example: called back on the number in the contract. Never write down the number of a document.",
        )}
        rows={3}
      />
    </>
  );
}

const personForm = z.object({ email, ...checked });

function AskTwoStep({ onClose, onDone }: { onClose: () => void; onDone: () => Promise<unknown> }) {
  return (
    <FormDialog
      title={t("Let somebody back in")}
      schema={personForm}
      defaults={{ email: "", reason: "", identity_check: "" }}
      save={t("Ask a colleague")}
      onClose={onClose}
      onSave={async (body) => {
        await call(api.POST("/platform/recoveries", { body: { kind: "two_step", ...body } }));
        await onDone();
      }}
    >
      {(form) => (
        <>
          <p>
            {t(
              "They get an email now. If they sign in as usual afterwards, the request stops by itself.",
            )}
          </p>
          <Input form={form} name="email" label={t("Email they sign in with")} type="email" />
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
      title={t("A new administrator for {name}", { name: tenant.name })}
      schema={administratorForm}
      defaults={{ name: "", email: "", reason: "", identity_check: "" }}
      save={t("Ask a colleague")}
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
            {t(
              "Only if nobody who is an administrator now can be reached. They get an email and have three days to answer.",
            )}
          </p>
          <Input form={form} name="name" label={t("Name")} />
          <Input form={form} name="email" label={t("Email")} type="email" />
          <Check form={form as unknown as Form<{ reason: string; identity_check: string }>} />
        </>
      )}
    </FormDialog>
  );
}
