"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { Toggle } from "@/components/toggle";
import { FormError, Loaded, Notice, PageHeader, Panel, Section } from "@/components/ui";
import { api, call, errorMessage, type NotificationPreferences } from "@/lib/api/client";
import { t, tx } from "@/lib/language";
import { decides, maintains } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";

import { DeviceMessages } from "./device";
import { PhoneMessages } from "./phone";

/** How messages reach a person outside of the app. */
export function MessageChoices() {
  const { me, can, societyId } = useCurrent();
  const client = useQueryClient();
  const key = ["email-choices", societyId];
  const inSociety = me.context.kind === "society";
  const query = useQuery({
    queryKey: key,
    queryFn: async () => (await call(api.GET("/notification-preferences"))).data,
    enabled: inSociety,
  });
  const save = useMutation({
    scope: { id: "email-choices" }, // Quick changes are sent one after the other, in order.
    mutationFn: (body: Partial<NotificationPreferences>) =>
      call(api.PATCH("/notification-preferences", { body })),
    onSuccess: () => client.invalidateQueries({ queryKey: key }),
  });
  if (!inSociety)
    return <Notice>{t("Change to a society to choose how its messages reach you.")}</Notice>;

  const choices: [keyof NotificationPreferences, string, string, boolean][] = [
    [
      "notice_emails",
      t("New notices"),
      t("Notices that ask you to confirm that you have read them are always sent."),
      can("society.notice.view"),
    ],
    [
      "meeting_emails",
      t("Meetings"),
      t("When one is planned, moved or cancelled."),
      can("society.committee.view"),
    ],
    ["approval_emails", t("Decisions"), t("When something waits for your decision."), decides(can)],
    [
      "gate_emails",
      t("The gate"),
      can("visitor.pass.create")
        ? t("When a visitor waits for your answer, comes in, or a parcel arrives.")
        : t("When a guard makes an exception or reports an incident."),
      can("visitor.pass.create") || can("security.override.review"),
    ],
    [
      "maintenance_emails",
      t("Maintenance"),
      maintains(can)
        ? t("When a request comes in, is given to you, or runs late.")
        : t("When someone answers your request or finishes the work."),
      can("maintenance.ticket.view") && (can("maintenance.ticket.create") || maintains(can)),
    ],
    [
      "bill_emails",
      t("Bills"),
      t("When a new bill is there, before it is due, and when it is late."),
      me.roles.includes("resident") && can("finance.invoice.view"),
    ],
    [
      "club_emails",
      t("Clubs"),
      can("club.membership.view")
        ? t("When someone wants to join, and about your own bookings and bills.")
        : t("About your membership, bookings, places from a waiting list, and bills."),
      can("club.club.view"),
    ],
    [
      "purchasing_emails",
      t("Purchasing"),
      can("procurement.portal.view")
        ? t("When they ask you for a price, order something or pay a bill.")
        : t("When a request, an order or a contract needs something from you."),
      can("procurement.portal.view") || can("procurement.requisition.view"),
    ],
    [
      "staff_emails",
      t("Staff"),
      t("About shifts, leave and pay."),
      can("hr.self.view") || can("hr.roster.manage"),
    ],
  ];
  return (
    <>
      <PageHeader
        title={t("How messages reach you")}
        intro={t("Everything is under “Messages” in the app. Here you choose what else you get.")}
      />
      <Loaded query={query}>
        {(chosen) => (
          <div className="space-y-8">
            <FormError message={save.error ? errorMessage(save.error) : undefined} />
            <Section title={t("On this device")}>
              <DeviceMessages
                urgentOnly={
                  (save.isPending ? save.variables.push_urgent_only : undefined) ??
                  chosen.push_urgent_only
                }
                onUrgentOnly={(next) => save.mutate({ push_urgent_only: next })}
              />
            </Section>
            <PhoneMessages />
            <Section title={t("By email")}>
              <p className="mb-3 text-muted-foreground">
                {tx(
                  "What {society_name} sends to <1>{email}</1>. Answers to your own requests and emergencies are always sent.",
                  { society_name: me.context.society_name, email: me.user.email },
                  { 1: (inner) => <span className="break-all">{inner}</span> },
                )}
              </p>
              <Panel className="divide-y divide-border">
                {choices
                  .filter(([, , , shown]) => shown)
                  .map(([name, label, hint]) => (
                    <Toggle
                      key={name}
                      label={label}
                      hint={hint}
                      // What was pressed shows at once, and goes back if it could not be saved.
                      checked={(save.isPending ? save.variables[name] : undefined) ?? chosen[name]}
                      disabled={me.context.read_only}
                      onChange={(next) => save.mutate({ [name]: next })}
                    />
                  ))}
              </Panel>
              <p role="status" className="mt-2 text-muted-foreground">
                {save.isSuccess && t("Saved.")}
              </p>
            </Section>
          </div>
        )}
      </Loaded>
    </>
  );
}
