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
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

const states: Record<SupportAccess["status"], string> = {
  requested: "Waits for an answer",
  approved: "Open now",
  declined: "Turned down",
  withdrawn: "Taken back",
  ended: "Ended",
  over: "Over",
};

const hours = (n: number) => (n === 1 ? "1 hour" : `${n} hours`);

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
        title="Support access"
        intro="You can look into a society only after its administrator has agreed, for a day at most. Nothing can be changed, and everything you open is recorded. To ask, open the customer account."
      />
      <Done message={done} />
      <Loaded query={requests}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>Nobody has asked to look into a society yet.</Empty>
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
                        Look inside<span className="sr-only"> {a.society_name}</span>
                      </Button>
                    )}
                    {can("platform.support.request") &&
                      a.mine &&
                      (a.status === "requested" || a.status === "approved") && (
                        <Button onClick={() => show({ name: "end", of: a })}>
                          {a.status === "approved" ? "End it" : "Take back"}
                          <span className="sr-only"> for {a.society_name}</span>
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
              ? `Stop looking into ${open.of.society_name}?`
              : "Take back the request?"
          }
          confirm={open.of.status === "approved" ? "End it" : "Take back"}
          onClose={close}
          onSave={async () => {
            await call(
              api.POST("/platform/support-access/{accessId}/end", {
                params: { path: { accessId: open.of.id } },
              }),
            );
            await finish(open.of.status === "approved" ? "It has ended." : "It was taken back.");
          }}
        >
          <p>To look again you have to ask again.</p>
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
        title="Support access"
        intro="The support staff of CommunityOS see nothing of your societies unless you agree here. They can never change anything, and you see what they opened."
      />
      <Done message={done} />
      <Loaded query={requests}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>Support has never asked to look into one of your societies.</Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((a) => (
                  <Entry key={a.id} of={a} who={`${a.requested_by_name} for ${a.society_name}`}>
                    {decides && a.status === "requested" && (
                      <>
                        <Button variant="primary" onClick={() => show({ name: "approve", of: a })}>
                          Agree<span className="sr-only"> to {a.requested_by_name}</span>
                        </Button>
                        <Button onClick={() => show({ name: "decline", of: a })}>
                          Turn down<span className="sr-only"> {a.requested_by_name}</span>
                        </Button>
                      </>
                    )}
                    {decides && a.status === "approved" && (
                      <Button variant="danger" onClick={() => show({ name: "end", of: a })}>
                        End it now<span className="sr-only"> for {a.requested_by_name}</span>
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
          title={`Let ${open.of.requested_by_name} look into ${open.of.society_name}?`}
          confirm="Agree"
          tone="primary"
          onClose={close}
          onSave={async () => {
            await call(api.POST("/support-access/{accessId}/approve", decision(open.of)));
            await finish(
              `${open.of.requested_by_name} can look into ${open.of.society_name} for ${hours(open.of.hours)}.`,
            );
          }}
        >
          <p>
            For {hours(open.of.hours)} from now they can read the records of this society, also
            names, phone numbers and accounts. They cannot change anything. You can end it at any
            time.
          </p>
        </ActionDialog>
      )}
      {open?.name === "decline" && (
        <ActionDialog
          title={`Turn down ${open.of.requested_by_name}?`}
          confirm="Turn down"
          onClose={close}
          onSave={async () => {
            await call(api.POST("/support-access/{accessId}/decline", decision(open.of)));
            await finish("The request was turned down.");
          }}
        >
          <p>They see nothing, and are told that you turned it down.</p>
        </ActionDialog>
      )}
      {open?.name === "end" && (
        <ActionDialog
          title={`End the access of ${open.of.requested_by_name}?`}
          confirm="End it now"
          onClose={close}
          onSave={async () => {
            await call(api.POST("/support-access/{accessId}/end", decision(open.of)));
            await finish("The access has ended.");
          }}
        >
          <p>From now on they see nothing of {open.of.society_name}.</p>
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
          ["Asked", `${formatDateTime(a.requested_at)} by ${a.requested_by_name}`],
          ["For", hours(a.hours)],
          ...(a.decided_at
            ? ([["Answered", `${formatDateTime(a.decided_at)} by ${a.decided_by_name}`]] as [
                string,
                string,
              ][])
            : []),
          ...(until ? ([["Ends", formatDateTime(until)]] as [string, string][]) : []),
          ...(a.ended_at ? ([["Ended", formatDateTime(a.ended_at)]] as [string, string][]) : []),
        ]}
      />
      <div className="flex flex-wrap gap-3">{children}</div>
    </li>
  );
}

function Looks({ of: a, onOpen }: { of: SupportAccess; onOpen: () => void }) {
  if (!a.decided_at || a.status === "declined") return null;
  if (a.looks === 0) return <p className="py-2 text-muted-foreground">Nothing was opened.</p>;
  return (
    <Button variant="quiet" onClick={onOpen}>
      See what was opened<span className="sr-only"> in {a.society_name}</span>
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
    <Dialog title={`What ${a.requested_by_name} opened`} onClose={onClose}>
      <Loaded query={looks}>
        {(rows) => (
          <ol
            aria-label="Opened, newest first"
            tabIndex={0}
            className="max-h-96 divide-y divide-border overflow-y-auto border-y border-border"
          >
            {rows.map((look, i) => (
              <li key={i} className="py-2">
                <p>{look.what || "A list of the society"}</p>
                <p className="text-sm text-muted-foreground">{formatDateTime(look.at)}</p>
              </li>
            ))}
          </ol>
        )}
      </Loaded>
      <div className="mt-6 flex justify-end">
        <Button onClick={onClose}>Close</Button>
      </div>
    </Dialog>
  );
}

const askForm = z.object({
  society_id: chosen("Choose a society."),
  reason: text(500),
  hours: wholeNumber(24).refine((n) => n >= 1, "Enter 1 to 24 hours."),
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
      <Dialog title="Ask to look inside" onClose={onClose}>
        <p>This account has no societies yet.</p>
        <div className="mt-6 flex justify-end">
          <Button onClick={onClose}>Close</Button>
        </div>
      </Dialog>
    );
  }
  return (
    <FormDialog
      title="Ask to look inside"
      schema={askForm}
      defaults={{ society_id: "", reason: "", hours: "2" }}
      save="Ask"
      onClose={onClose}
      onSave={async (body) => {
        await call(api.POST("/platform/tenants/{tenantId}/support-access", { ...path, body }));
        await onDone();
      }}
    >
      {(form) => (
        <>
          <p>The administrators of {tenant.name} get your request and decide.</p>
          <Select
            form={form}
            name="society_id"
            label="Society"
            empty="Choose a society"
            options={societies.data.map((s) => [s.id, s.name])}
          />
          <TextArea
            form={form}
            name="reason"
            label="Why you have to look"
            hint="The customer reads this."
            rows={3}
          />
          <Input
            form={form}
            name="hours"
            label="For how many hours"
            hint="From the moment they agree. At most 24."
            inputMode="numeric"
          />
        </>
      )}
    </FormDialog>
  );
}
