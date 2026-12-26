"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { Notice, FormError, Loaded, PageHeader, Panel } from "@/components/ui";
import { api, call, errorMessage, type NotificationPreferences } from "@/lib/api/client";
import { decides, maintains } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";

import { Toggle } from "@/components/toggle";

/** Which messages of the active society also come by email. */
export function Emails() {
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
  if (!inSociety) return <Notice>Change to a society to choose which emails it sends you.</Notice>;

  const choices: [keyof NotificationPreferences, string, string, boolean][] = [
    [
      "notice_emails",
      "New notices",
      "Notices that ask you to confirm that you have read them are always sent.",
      can("society.notice.view"),
    ],
    [
      "meeting_emails",
      "Meetings",
      "When one is planned, moved or cancelled.",
      can("society.committee.view"),
    ],
    ["approval_emails", "Decisions", "When something waits for your decision.", decides(can)],
    [
      "gate_emails",
      "The gate",
      can("visitor.pass.create")
        ? "When a visitor waits for your answer, comes in, or a parcel arrives."
        : "When a guard makes an exception or reports an incident.",
      can("visitor.pass.create") || can("security.override.review"),
    ],
    [
      "maintenance_emails",
      "Maintenance",
      maintains(can)
        ? "When a request comes in, is given to you, or runs late."
        : "When someone answers your request or finishes the work.",
      can("maintenance.ticket.view") && (can("maintenance.ticket.create") || maintains(can)),
    ],
    [
      "bill_emails",
      "Bills",
      "When a new bill is there, before it is due, and when it is late.",
      me.roles.includes("resident") && can("finance.invoice.view"),
    ],
    [
      "club_emails",
      "Clubs",
      can("club.membership.view")
        ? "When someone wants to join, and about your own bookings and bills."
        : "About your membership, bookings, places from a waiting list, and bills.",
      can("club.club.view"),
    ],
    [
      "purchasing_emails",
      "Purchasing",
      can("procurement.portal.view")
        ? "When they ask you for a price, order something or pay a bill."
        : "When a request, an order or a contract needs something from you.",
      can("procurement.portal.view") || can("procurement.requisition.view"),
    ],
    [
      "staff_emails",
      "Staff",
      "About shifts, leave and pay.",
      can("hr.self.view") || can("hr.roster.manage"),
    ],
  ];
  return (
    <>
      <PageHeader
        title="Your emails"
        intro={`What ${me.context.society_name} sends to ${me.user.email}. Everything is under “Messages” as well, and answers to your own requests are always sent.`}
      />
      <Loaded query={query}>
        {(chosen) => (
          <div className="space-y-4">
            <FormError message={save.error ? errorMessage(save.error) : undefined} />
            <Panel className="divide-y divide-line">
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
            <p role="status" className="text-muted">
              {save.isSuccess && "Saved."}
            </p>
          </div>
        )}
      </Loaded>
    </>
  );
}
