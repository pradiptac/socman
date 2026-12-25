import type { AuditEvent } from "@/lib/api/client";

const actions: Record<string, string> = {
  "platform.tenant.create": "Created a customer account",
  "platform.tenant.update": "Edited a customer account",
  "platform.tenant.status": "Changed the status of a customer account",
  "tenant.society.create": "Added a society",
  "society.settings.update": "Changed society details",
  "tenant.society.place": "Changed the company of a society",
  "tenant.organization.create": "Added a company",
  "tenant.organization.update": "Edited a company",
  "society.management.offer": "Offered a management company access",
  "society.management.accept": "Accepted the management of a society",
  "society.management.end": "Ended the access of a management company",
  "society.management.send_staff": "Sent someone to a managed society",
  "society.management.recall_staff": "Called someone back from a managed society",
  "property.building.create": "Added a building",
  "property.building.update": "Edited a building",
  "property.floor.update": "Named a floor",
  "property.unit.create": "Added units",
  "property.unit.update": "Edited a unit",
  "property.unit.transfer": "Transferred a unit to new owners",
  "property.ownership.create": "Added an owner",
  "property.ownership.end": "Ended an ownership",
  "property.ownership.verify": "Verified an owner",
  "property.ownership.reject": "Rejected an ownership entry",
  "property.ownership.attach_proof": "Attached a proof of ownership",
  "property.ownership.open_proof": "Opened a proof of ownership",
  "property.occupancy.create": "Recorded a move-in",
  "property.occupancy.end": "Recorded a move-out",
  "property.household.join": "Added someone to a household",
  "property.household.leave": "Recorded a departure from a household",
  "property.move_request.create": "Asked for a change of a household",
  "property.move_request.approve": "Approved a change of a household",
  "property.move_request.reject": "Turned down a change of a household",
  "property.move_request.withdraw": "Took back a request about a household",
  "resident.create": "Added a resident",
  "resident.update": "Edited a resident",
  "resident.invite": "Invited a resident to sign in",
  "resident.detach_login": "Removed the login of a resident",
  "resident.identity.verify": "Checked an identity document",
  "resident.self.update": "Changed their own details",
  "resident.self.share": "Chose what neighbours see of them",
  "resident.emergency_contact.view": "Looked at the emergency contacts of a resident",
  "resident.emergency_contact.create": "Added an emergency contact",
  "resident.emergency_contact.update": "Edited an emergency contact",
  "resident.emergency_contact.delete": "Removed an emergency contact",
  "resident.vehicle.create": "Registered a vehicle",
  "resident.vehicle.remove": "Removed a vehicle",
  "notification.preferences.update": "Chose which emails to get",
  "society.committee.create": "Added a committee",
  "society.committee.update": "Edited a committee",
  "society.committee.start_term": "Added a committee member",
  "society.committee.end_term": "Ended the term of a committee member",
  "society.meeting.create": "Planned a meeting",
  "society.meeting.update": "Edited a meeting",
  "society.meeting.cancel": "Cancelled a meeting",
  "society.meeting.record_minutes": "Recorded minutes",
  "society.resolution.create": "Drafted a resolution",
  "society.resolution.update": "Edited a resolution",
  "society.resolution.submit": "Asked for approval of a resolution",
  "society.resolution.approve": "Approved a resolution",
  "society.resolution.reject": "Sent a resolution back",
  "society.resolution.publish": "Published a resolution",
  "society.resolution.withdraw": "Withdrew a resolution",
  "society.notice.create": "Drafted a notice",
  "society.notice.update": "Edited a notice",
  "society.notice.publish": "Published a notice",
  "society.notice.withdraw": "Withdrew a notice",
  "society.notice.retry_emails": "Sent failed emails about a notice again",
  "iam.membership.create": "Added a person",
  "iam.membership.end": "Removed a person",
  "iam.role.assign": "Gave a role",
  "iam.role.revoke": "Took a role away",
};

/** An action in words. A new kind of event shows its code until it gets a sentence here. */
export function describe(event: Pick<AuditEvent, "action" | "outcome">): string {
  if (event.outcome === "denied") return `Was refused: ${event.action}`;
  const words = actions[event.action] ?? event.action;
  return event.outcome === "failure" ? `${words} (failed)` : words;
}

const capital = (words: string) =>
  (words.charAt(0).toUpperCase() + words.slice(1)).replaceAll("_", " ");

function inWords(value: unknown): string {
  if (typeof value !== "object" || value === null) return String(value);
  if ("from" in value && "to" in value) {
    return `${value.from || "empty"} became ${value.to || "empty"}`;
  }
  return JSON.stringify(value);
}

/** Details as label and value. IDs are left out: they are in the API for whoever has to trace them. */
export function facts(metadata: AuditEvent["metadata"]): [string, string][] {
  return Object.entries(metadata)
    .filter(([key, value]) => value !== null && value !== "" && !/(^|_)id$/.test(key))
    .map(([key, value]) => [
      capital(key),
      key === "role" ? capital(String(value)) : inWords(value),
    ]);
}

export function actor(event: Pick<AuditEvent, "actor_id" | "actor_name">): string {
  return event.actor_name ?? (event.actor_id ? "CommunityOS staff" : "System");
}
