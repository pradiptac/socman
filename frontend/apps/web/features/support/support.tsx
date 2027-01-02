"use client";

import { useQuery } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import type { ReactNode } from "react";
import { z } from "zod";

import { ActionDialog, Done, FormDialog, Input, Select, TextArea } from "@/components/forms";
import {
  Badge,
  Button,
  Dialog,
  Empty,
  Facts,
  Loaded,
  LoadMore,
  PageHeader,
  Panel,
  Prose,
} from "@/components/ui";
import { api, call, type SupportAccess, type Tenant } from "@/lib/api/client";
import { useSwitchContext } from "@/lib/contexts";
import { chosen, text, wholeNumber } from "@/lib/forms";
import { formatDateTime } from "@/lib/format";
import { say, t } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

const states: Record<SupportAccess["status"], string> = {
  get requested() {
    return t("Waits for an answer");
  },
  get approved() {
    return t("Open now");
  },
  get declined() {
    return t("Turned down");
  },
  get withdrawn() {
    return t("Taken back");
  },
  get ended() {
    return t("Ended");
  },
  get over() {
    return t("Over");
  },
};

const hours = (n: number) => (n === 1 ? t("1 hour") : t("{n} hours", { n }));

type Open = { name: "approve" | "decline" | "end" | "looks"; of: SupportAccess };

/** For our own staff: where they asked to look, and what came of it. */
export function SupportRequests() {
  const { can } = useCurrent();
  const requests = usePages(["support-requests"], (cursor) =>
    call(api.GET("/platform/support-access", { params: { query: { cursor } } })),
  );
  const { open, done, show, close, finish } = useDialogs<Open>();
  const router = useRouter();
  const change = useSwitchContext(() => router.push("/"));
  return (
    <>
      <PageHeader
        title={t("Support access")}
        intro={t(
          "You can look into a society only after its administrator has agreed, for a day at most. Nothing can be changed, and everything you open is recorded. To ask, open the customer account.",
        )}
      />
      <Done message={done} />
      <Loaded query={requests}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("Nobody has asked to look into a society yet.")}</Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((a) => (
                  <Entry key={a.id} of={a} who={`${a.society_name}, ${a.tenant_name}`}>
                    {a.mine && a.status === "approved" && (
                      <Button
                        variant="primary"
                        busy={change.isPending}
                        onClick={() =>
                          change.mutate({
                            kind: "society",
                            tenant_id: a.tenant_id,
                            tenant_name: a.tenant_name,
                            society_id: a.society_id,
                            society_name: a.society_name,
                          })
                        }
                      >
                        {t("Look inside")}
                        <span className="sr-only"> {a.society_name}</span>
                      </Button>
                    )}
                    {can("platform.support.request") &&
                      a.mine &&
                      (a.status === "requested" || a.status === "approved") && (
                        <Button onClick={() => show({ name: "end", of: a })}>
                          {a.status === "approved" ? t("End it") : t("Take back")}
                          <span className="sr-only">
                            {" "}
                            {t("for {society_name}", { society_name: a.society_name })}
                          </span>
                        </Button>
                      )}
                    <Looks of={a} onOpen={() => show({ name: "looks", of: a })} />
                  </Entry>
                ))}
              </ul>
            )}
            <LoadMore query={requests} />
          </Panel>
        )}
      </Loaded>
      {open?.name === "looks" && <LookList of={open.of} staff onClose={close} />}
      {open?.name === "end" && (
        <ActionDialog
          title={
            open.of.status === "approved"
              ? t("Stop looking into {society_name}?", { society_name: open.of.society_name })
              : t("Take back the request?")
          }
          confirm={open.of.status === "approved" ? t("End it") : t("Take back")}
          onClose={close}
          onSave={async () => {
            await call(
              api.POST("/platform/support-access/{accessId}/end", {
                params: { path: { accessId: open.of.id } },
              }),
            );
            await finish(
              open.of.status === "approved" ? t("It has ended.") : t("It was taken back."),
            );
          }}
        >
          <p>{t("To look again you have to ask again.")}</p>
        </ActionDialog>
      )}
    </>
  );
}

/** For the administrator of an account: who asks to look, who looks now, and what they opened. */
export function SupportDecisions() {
  const { me, can } = useCurrent();
  const tenantId = me.context.tenant_id!;
  const requests = usePages(["support-decisions", tenantId], (cursor) =>
    call(
      api.GET("/tenants/{tenantId}/support-access", {
        params: { path: { tenantId }, query: { cursor } },
      }),
    ),
  );
  const { open, done, show, close, finish } = useDialogs<Open>();
  const decides = can("tenant.support.decide");
  const decision = (of: SupportAccess) => ({ params: { path: { accessId: of.id } } });
  return (
    <>
      <PageHeader
        title={t("Support access")}
        intro={t(
          "The support staff of CommunityOS see nothing of your societies unless you agree here. They can never change anything, and you see what they opened.",
        )}
      />
      <Done message={done} />
      <Loaded query={requests}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{t("Support has never asked to look into one of your societies.")}</Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((a) => (
                  <Entry
                    key={a.id}
                    of={a}
                    who={t("{requested_by_name} for {society_name}", {
                      requested_by_name: a.requested_by_name,
                      society_name: a.society_name,
                    })}
                  >
                    {decides && a.status === "requested" && (
                      <>
                        <Button variant="primary" onClick={() => show({ name: "approve", of: a })}>
                          {t("Agree")}
                          <span className="sr-only">
                            {" "}
                            {t("to {requested_by_name}", {
                              requested_by_name: a.requested_by_name,
                            })}
                          </span>
                        </Button>
                        <Button onClick={() => show({ name: "decline", of: a })}>
                          {t("Turn down")}
                          <span className="sr-only"> {a.requested_by_name}</span>
                        </Button>
                      </>
                    )}
                    {decides && a.status === "approved" && (
                      <Button variant="danger" onClick={() => show({ name: "end", of: a })}>
                        {t("End it now")}
                        <span className="sr-only">
                          {" "}
                          {t("for {requested_by_name}", { requested_by_name: a.requested_by_name })}
                        </span>
                      </Button>
                    )}
                    <Looks of={a} onOpen={() => show({ name: "looks", of: a })} />
                  </Entry>
                ))}
              </ul>
            )}
            <LoadMore query={requests} />
          </Panel>
        )}
      </Loaded>
      {open?.name === "looks" && <LookList of={open.of} onClose={close} />}
      {open?.name === "approve" && (
        <ActionDialog
          title={t("Let {requested_by_name} look into {society_name}?", {
            requested_by_name: open.of.requested_by_name,
            society_name: open.of.society_name,
          })}
          confirm={t("Agree")}
          tone="primary"
          onClose={close}
          onSave={async () => {
            await call(api.POST("/support-access/{accessId}/approve", decision(open.of)));
            await finish(
              t("{requested_by_name} can look into {society_name} for {value}.", {
                requested_by_name: open.of.requested_by_name,
                society_name: open.of.society_name,
                value: hours(open.of.hours),
              }),
            );
          }}
        >
          <p>
            {t(
              "For {value} from now they can read the records of this society, also names, phone numbers and accounts. They cannot change anything. You can end it at any time.",
              { value: hours(open.of.hours) },
            )}
          </p>
        </ActionDialog>
      )}
      {open?.name === "decline" && (
        <ActionDialog
          title={t("Turn down {requested_by_name}?", {
            requested_by_name: open.of.requested_by_name,
          })}
          confirm={t("Turn down")}
          onClose={close}
          onSave={async () => {
            await call(api.POST("/support-access/{accessId}/decline", decision(open.of)));
            await finish(t("The request was turned down."));
          }}
        >
          <p>{t("They see nothing, and are told that you turned it down.")}</p>
        </ActionDialog>
      )}
      {open?.name === "end" && (
        <ActionDialog
          title={t("End the access of {requested_by_name}?", {
            requested_by_name: open.of.requested_by_name,
          })}
          confirm={t("End it now")}
          onClose={close}
          onSave={async () => {
            await call(api.POST("/support-access/{accessId}/end", decision(open.of)));
            await finish(t("The access has ended."));
          }}
        >
          <p>
            {t("From now on they see nothing of {society_name}.", {
              society_name: open.of.society_name,
            })}
          </p>
        </ActionDialog>
      )}
    </>
  );
}

function Entry({ of: a, who, children }: { of: SupportAccess; who: string; children: ReactNode }) {
  const until = a.status === "approved" && a.expires_at;
  return (
    <li className="space-y-3 p-4">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
        <h2 className="text-lg">{who}</h2>
        <Badge attention={a.status === "requested" || a.status === "approved"}>
          {states[a.status]}
        </Badge>
      </div>
      <Prose>{a.reason}</Prose>
      <Facts
        items={[
          [
            t("Asked"),
            t("{requested_at} by {requested_by_name}", {
              requested_at: formatDateTime(a.requested_at),
              requested_by_name: a.requested_by_name,
            }),
          ],
          [t("For"), hours(a.hours)],
          ...(a.decided_at
            ? ([
                [
                  t("Answered"),
                  t("{decided_at} by {decided_by_name}", {
                    decided_at: formatDateTime(a.decided_at),
                    decided_by_name: a.decided_by_name,
                  }),
                ],
              ] as [string, string][])
            : []),
          ...(until ? ([[t("Ends"), formatDateTime(until)]] as [string, string][]) : []),
          ...(a.ended_at ? ([[t("Ended"), formatDateTime(a.ended_at)]] as [string, string][]) : []),
        ]}
      />
      <div className="flex flex-wrap gap-3">{children}</div>
    </li>
  );
}

function Looks({ of: a, onOpen }: { of: SupportAccess; onOpen: () => void }) {
  if (!a.decided_at || a.status === "declined") return null;
  if (a.looks === 0)
    return <p className="py-2 text-muted-foreground">{t("Nothing was opened.")}</p>;
  return (
    <Button variant="quiet" onClick={onOpen}>
      {t("See what was opened")}
      <span className="sr-only"> {t("in {society_name}", { society_name: a.society_name })}</span>
    </Button>
  );
}

function LookList({
  of: a,
  staff = false,
  onClose,
}: {
  of: SupportAccess;
  staff?: boolean;
  onClose: () => void;
}) {
  const path = { params: { path: { accessId: a.id } } };
  const looks = useQuery({
    queryKey: ["looks", a.id],
    queryFn: async () =>
      (
        await call(
          staff
            ? api.GET("/platform/support-access/{accessId}/looks", path)
            : api.GET("/support-access/{accessId}/looks", path),
        )
      ).data,
  });
  return (
    <Dialog
      title={t("What {requested_by_name} opened", { requested_by_name: a.requested_by_name })}
      onClose={onClose}
    >
      <Loaded query={looks}>
        {(rows) => (
          <ol
            aria-label={t("Opened, newest first")}
            tabIndex={0}
            className="max-h-96 divide-y divide-border overflow-y-auto border-y border-border"
          >
            {rows.map((look, i) => (
              <li key={i} className="py-2">
                <p>{look.what || t("A list of the society")}</p>
                <p className="text-sm text-muted-foreground">{formatDateTime(look.at)}</p>
              </li>
            ))}
          </ol>
        )}
      </Loaded>
      <div className="mt-6 flex justify-end">
        <Button onClick={onClose}>{t("Close")}</Button>
      </div>
    </Dialog>
  );
}

const askForm = z.object({
  society_id: chosen(say("Choose a society.")),
  reason: text(500),
  hours: wholeNumber(24).refine((n) => n >= 1, say("Enter 1 to 24 hours.")),
});

export function AskSupport({
  tenant,
  onClose,
  onDone,
}: {
  tenant: Tenant;
  onClose: () => void;
  onDone: () => Promise<unknown>;
}) {
  const path = { params: { path: { tenantId: tenant.id } } };
  const societies = useQuery({
    queryKey: ["society-names", tenant.id],
    queryFn: async () => (await call(api.GET("/platform/tenants/{tenantId}/societies", path))).data,
  });
  if (!societies.data) return null;
  if (societies.data.length === 0) {
    return (
      <Dialog title={t("Ask to look inside")} onClose={onClose}>
        <p>{t("This account has no societies yet.")}</p>
        <div className="mt-6 flex justify-end">
          <Button onClick={onClose}>{t("Close")}</Button>
        </div>
      </Dialog>
    );
  }
  return (
    <FormDialog
      title={t("Ask to look inside")}
      schema={askForm}
      defaults={{ society_id: "", reason: "", hours: "2" }}
      save={t("Ask")}
      onClose={onClose}
      onSave={async (body) => {
        await call(api.POST("/platform/tenants/{tenantId}/support-access", { ...path, body }));
        await onDone();
      }}
    >
      {(form) => (
        <>
          <p>
            {t("The administrators of {name} get your request and decide.", { name: tenant.name })}
          </p>
          <Select
            form={form}
            name="society_id"
            label={t("Society")}
            empty={t("Choose a society")}
            options={societies.data.map((s) => [s.id, s.name])}
          />
          <TextArea
            form={form}
            name="reason"
            label={t("Why you have to look")}
            hint={t("The customer reads this.")}
            rows={3}
          />
          <Input
            form={form}
            name="hours"
            label={t("For how many hours")}
            hint={t("From the moment they agree. At most 24.")}
            inputMode="numeric"
          />
        </>
      )}
    </FormDialog>
  );
}
