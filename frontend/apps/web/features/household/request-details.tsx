"use client";

import { useMutation, useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";

import { ActionDialog, Done, ReasonDialog } from "@/components/forms";
import {
  Button,
  Dialog,
  DialogActions,
  Facts,
  FormError,
  Loaded,
  Notice,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import { useDues } from "@/features/finance/data";
import { relationships, uses } from "@/features/property/words";
import { PersonField, type Person } from "@/features/residents/person-search";
import { api, call, errorMessage, type ApiError, type MoveRequest } from "@/lib/api/client";
import { formatDateTime, formatDay, formatMoney } from "@/lib/format";
import { t, tx } from "@/lib/language";
import { seesDues } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { RequestStatus } from "./requests";
import { dayLabels, requestKinds } from "./words";

export function RequestDetails({ id }: { id: string }) {
  const { me, can } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{
    name: "approve" | "reject" | "withdraw";
    request: MoveRequest;
  }>();
  const params = { path: { moveRequestId: id } };
  const query = useQuery({
    queryKey: ["request", id],
    queryFn: async () => (await call(api.GET("/move-requests/{moveRequestId}", { params }))).data,
  });
  const active = !me.context.read_only;
  return (
    <>
      <p className="mb-4">
        <Link href="/requests" className="link">
          {t("All requests")}
        </Link>
      </p>
      <Loaded query={query}>
        {(request) => (
          <>
            <PageHeader
              title={`${requestKinds[request.kind]}: ${request.unit_code}`}
              intro={t("{requested_by} asked on {requested_at}.", {
                requested_by: request.requested_by,
                requested_at: formatDateTime(request.requested_at),
              })}
              action={
                active && (
                  <div className="flex flex-wrap gap-3">
                    {request.can_withdraw && (
                      <Button onClick={() => show({ name: "withdraw", request })}>
                        {t("Take back")}
                      </Button>
                    )}
                    {request.can_decide && (
                      <>
                        <Button onClick={() => show({ name: "reject", request })}>
                          {t("Turn down")}
                        </Button>
                        <Button
                          variant="primary"
                          onClick={() => show({ name: "approve", request })}
                        >
                          {t("Approve")}
                        </Button>
                      </>
                    )}
                  </div>
                )
              }
            />
            <Done message={done} />
            <div className="space-y-10">
              <Panel className="space-y-4 p-6">
                <Facts
                  items={[
                    [t("Status"), <RequestStatus key="status" status={request.status} />],
                    [dayLabels[request.kind], formatDay(request.planned_on)],
                    ...(request.occupancy_type
                      ? ([[t("Use"), uses[request.occupancy_type]]] as [string, string][])
                      : []),
                    [
                      t("Unit"),
                      <Link key="unit" href={`/units/${request.unit_id}`} className="link">
                        {request.unit_code}
                      </Link>,
                    ],
                  ]}
                />
                {request.note && <Prose>{request.note}</Prose>}
                {request.status === "pending" &&
                  (request.kind === "move_in" || request.kind === "move_out") &&
                  seesDues(can) && <StillToPay unitId={request.unit_id} />}
              </Panel>
              {request.people.length > 0 && (
                <Section title={t("People")}>
                  <Panel>
                    <table className="table">
                      <thead>
                        <tr>
                          <th scope="col">{t("Name")}</th>
                          <th scope="col">{t("Relationship")}</th>
                          <th scope="col">{t("Contact")}</th>
                        </tr>
                      </thead>
                      <tbody>
                        {request.people.map((person) => (
                          <tr key={person.id}>
                            <td>
                              {person.resident_id && can("resident.profile.view") ? (
                                <Link href={`/residents/${person.resident_id}`} className="link">
                                  {person.display_name}
                                </Link>
                              ) : (
                                <span className="font-semibold">{person.display_name}</span>
                              )}
                            </td>
                            <td>{relationships[person.relationship]}</td>
                            <td data-label={t("Contact")} className="break-all">
                              {person.resident_id
                                ? t("On the register")
                                : [person.email, person.phone].filter(Boolean).join(", ") ||
                                  (request.status === "pending"
                                    ? t("Not given")
                                    : t("Not kept with the request"))}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </Panel>
                </Section>
              )}
              {request.decisions
                .filter((decision) => decision.decided_at)
                .map((decision) => (
                  <Section key={decision.requested_at} title={t("Decision")}>
                    <p>
                      {decision.status === "approved" &&
                        t("{decided_by} approved it on {decided_at}.", {
                          decided_by: decision.decided_by,
                          decided_at: formatDateTime(decision.decided_at!),
                        })}
                      {decision.status === "rejected" &&
                        t("{decided_by} turned it down on {decided_at}: {reason}", {
                          decided_by: decision.decided_by,
                          decided_at: formatDateTime(decision.decided_at!),
                          reason: decision.reason,
                        })}
                      {decision.status === "withdrawn" &&
                        t("{decided_by} took it back on {decided_at}.", {
                          decided_by: decision.decided_by,
                          decided_at: formatDateTime(decision.decided_at!),
                        })}
                    </p>
                  </Section>
                ))}
            </div>
          </>
        )}
      </Loaded>
      {open?.name === "approve" && (
        <Approve
          request={open.request}
          onClose={close}
          onDone={() => finish(t("Approved. The household is up to date."))}
        />
      )}
      {open?.name === "reject" && (
        <ReasonDialog
          title={t("Turn this request down?")}
          confirm={t("Turn down")}
          onClose={close}
          onSave={async (reason) => {
            await call(
              api.POST("/move-requests/{moveRequestId}/reject", { params, body: { reason } }),
            );
            await finish(t("The request was turned down."));
          }}
        >
          <p>
            {t("{requested_by} can read your reason. Nothing changes in the unit.", {
              requested_by: open.request.requested_by,
            })}
          </p>
        </ReasonDialog>
      )}
      {open?.name === "withdraw" && (
        <ActionDialog
          title={t("Take this request back?")}
          confirm={t("Take back")}
          onClose={close}
          onSave={async () => {
            await call(api.POST("/move-requests/{moveRequestId}/withdraw", { params }));
            await finish(t("The request was taken back."));
          }}
        >
          <p>{t("The office no longer sees it as waiting. You can ask again later.")}</p>
        </ActionDialog>
      )}
    </>
  );
}

/** What the unit owes, for whoever decides. It never blocks the move. */
function StillToPay({ unitId }: { unitId: string }) {
  const dues = useDues({ unit_id: unitId });
  if (!dues.data?.due_minor) return null;
  const { due_minor, overdue_minor, currency } = dues.data;
  return (
    <Notice tone="warning">
      {formatMoney(due_minor, currency)} is still to pay for this unit
      {overdue_minor > 0 && `, of which ${formatMoney(overdue_minor, currency)} is late`}. You can
      approve the request all the same.{" "}
      <Link href={`/dues/${unitId}`} className="link">
        See the bills
      </Link>
    </Notice>
  );
}

const consequences: Record<MoveRequest["kind"], string> = {
  get join() {
    return t("They become part of the household on the planned day.");
  },
  get leave() {
    return t("They leave the household on the planned day and lose access to it.");
  },
  get move_in() {
    return t("The move-in is recorded for the planned day.");
  },
  get move_out() {
    return t(
      "The whole household moves out on the planned day and loses access. It cannot be postponed later.",
    );
  },
};

/** Makes the change. People who are on the register already are matched, so that nobody is on it twice. */
function Approve({
  request,
  onClose,
  onDone,
}: {
  request: MoveRequest;
  onClose: () => void;
  onDone: () => Promise<unknown>;
}) {
  // Undefined: someone new. Null: on the register, but not found yet.
  const [matches, setMatches] = useState<Record<string, Person | null | undefined>>({});
  const unknown = request.people.filter((person) => !person.resident_id);
  const undecided = unknown.some((person) => matches[person.id] === null);
  const approve = useMutation<unknown, ApiError>({
    mutationFn: () =>
      call(
        api.POST("/move-requests/{moveRequestId}/approve", {
          params: { path: { moveRequestId: request.id } },
          body: {
            matches: unknown.flatMap((person) => {
              const match = matches[person.id];
              return match ? [{ person_id: person.id, resident_id: match.id }] : [];
            }),
          },
        }),
      ),
    onSuccess: onDone,
  });
  const problem = approve.error
    ? [...approve.error.details.map((detail) => detail.message)].join(" ") ||
      errorMessage(approve.error)
    : undefined;
  return (
    <Dialog title={t("Approve this request?")} onClose={onClose}>
      <div className="space-y-4">
        <p>{consequences[request.kind]}</p>
        {unknown.length > 0 && (
          <ul className="space-y-3">
            {unknown.map((person) => {
              const match = matches[person.id];
              const set = (next: Person | null | undefined) =>
                setMatches({ ...matches, [person.id]: next });
              return (
                <li key={person.id} className="rounded-md border border-border px-3 py-2">
                  {match === undefined ? (
                    <>
                      <p>
                        {tx(
                          "<1>{display_name}</1> is added to the register.",
                          { display_name: person.display_name },
                          { 1: (inner) => <span className="font-semibold">{inner}</span> },
                        )}
                      </p>
                      <Button variant="quiet" onClick={() => set(null)}>
                        {t("Already on the register")}
                        <span className="sr-only">: {person.display_name}</span>
                      </Button>
                    </>
                  ) : (
                    <>
                      <PersonField
                        label={t("Entry of {display_name}", { display_name: person.display_name })}
                        hint={t("They are not added a second time.")}
                        value={match}
                        onChange={set}
                      />
                      <Button variant="quiet" onClick={() => set(undefined)}>
                        {t("Add as someone new instead")}
                      </Button>
                    </>
                  )}
                </li>
              );
            })}
          </ul>
        )}
        <FormError message={problem} />
      </div>
      <DialogActions onCancel={onClose}>
        <Button
          variant="primary"
          disabled={undecided}
          busy={approve.isPending}
          onClick={() => approve.mutate()}
        >
          {t("Approve")}
        </Button>
      </DialogActions>
    </Dialog>
  );
}
