import type { AuditEvent } from "@/lib/api/client";
import { formatMoney } from "@/lib/format";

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
  "resident.helper.add": "Registered household help",
  "resident.helper.renew_code": "Replaced the gate code of household help",
  "resident.helper.end": "Recorded that household help stopped",
  "resident.helper.block": "Stopped letting in household help",
  "resident.helper.unblock": "Let household help in again",
  "visitor.pass.create": "Invited a visitor",
  "visitor.pass.renew_code": "Replaced the code of a visitor pass",
  "visitor.pass.revoke": "Cancelled a visitor pass",
  "visitor.visit.asked": "Asked a household about a visitor",
  "visitor.visit.approved": "Said yes to a visitor",
  "visitor.visit.denied": "Said no to a visitor",
  "visitor.visit.call": "Phoned a household from the gate",
  "visitor.visit.entered": "Let in a visitor",
  "visitor.visit.left": "Recorded the exit of a visitor",
  "visitor.visit.turned_away": "Recorded that a visitor did not come in",
  "visitor.entry.refuse": "Refused a code at a gate",
  "security.gate.create": "Added a gate",
  "security.gate.update": "Edited a gate",
  "security.shift.start": "Started a shift at a gate",
  "security.shift.end": "Ended a shift at a gate",
  "security.device.register": "Registered a gate device",
  "security.device.revoke": "Withdrew a gate device",
  "security.device.bundle": "Prepared a gate device to work without a connection",
  "security.device.sync": "Sent what a gate device recorded without a connection",
  "security.override.review": "Reviewed an exception at a gate",
  "security.blocklist.add": "Added someone who is not let in",
  "security.blocklist.remove": "Let someone in again",
  "security.parcel.receive": "Took in a parcel",
  "security.parcel.handed_over": "Handed over a parcel",
  "security.parcel.returned": "Gave back a parcel",
  "security.incident.create": "Reported an incident",
  "security.incident.update": "Added to an incident",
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
  "society.department.create": "Added a team",
  "society.department.update": "Edited a team",
  "maintenance.settings.update": "Changed working time, holidays or deadlines",
  "maintenance.category.create": "Added a kind of maintenance request",
  "maintenance.category.update": "Edited a kind of maintenance request",
  "maintenance.ticket.create": "Sent a maintenance request",
  "maintenance.ticket.change": "Changed a maintenance request",
  "maintenance.ticket.assign": "Gave maintenance work to someone",
  "maintenance.ticket.start": "Started maintenance work",
  "maintenance.ticket.complete": "Finished maintenance work",
  "maintenance.ticket.close": "Closed a maintenance request",
  "maintenance.ticket.reopen": "Opened a maintenance request again",
  "maintenance.ticket.cancel": "Cancelled a maintenance request",
  "maintenance.ticket.comment": "Wrote about a maintenance request",
  "maintenance.ticket.add_photo": "Added a photo to a maintenance request",
  "maintenance.ticket.add_task": "Added a step to a checklist",
  "maintenance.ticket.check_task": "Checked a step of a checklist",
  "maintenance.ticket.log_work": "Recorded time for maintenance work",
  "maintenance.ticket.use_part": "Recorded parts for maintenance work",
  "maintenance.asset.create": "Added equipment",
  "maintenance.asset.update": "Edited equipment",
  "maintenance.asset.retire": "Took equipment out of use",
  "maintenance.asset.read": "Added a reading of equipment",
  "maintenance.asset.add_document": "Added a document about equipment",
  "maintenance.plan.create": "Planned regular work",
  "maintenance.plan.update": "Edited regular work",
  "maintenance.contract.create": "Added a contract",
  "maintenance.contract.update": "Edited a contract",
  "maintenance.part.create": "Added a spare part",
  "maintenance.part.update": "Edited a spare part",
  "maintenance.part.move": "Changed the stock of a spare part",
  "finance.book.open": "Opened the books",
  "finance.book.update": "Changed the rules of the books",
  "finance.book.add_year": "Added a financial year",
  "finance.period.close": "Closed a month of the books",
  "finance.period.reopen": "Opened a month of the books again",
  "finance.account.create": "Added an account to the books",
  "finance.account.update": "Edited an account of the books",
  "finance.money_account.create": "Added a bank account or cash box",
  "finance.money_account.update": "Edited a bank account or cash box",
  "finance.tax.create": "Added a tax",
  "finance.tax.update": "Edited a tax",
  "finance.charge.create": "Added a charge",
  "finance.charge.change": "Changed a charge",
  "finance.charge.end": "Ended a charge",
  "finance.billing.prepare": "Prepared bills",
  "finance.billing.submit": "Asked for approval of bills",
  "finance.billing.publish": "Approved and sent bills",
  "finance.billing.reject": "Sent bills back to the office",
  "finance.billing.discard": "Discarded bills",
  "finance.payment.record": "Recorded a payment",
  "finance.expense.record": "Recorded an expense",
  "finance.expense.add_receipt": "Added the receipt of an expense",
  "finance.journal.create": "Wrote an entry in the books",
  "finance.journal.update": "Edited an entry before it was posted",
  "finance.journal.post": "Posted an entry in the books",
  "finance.journal.discard": "Discarded an entry of the books",
  "finance.correction.request": "Asked for a correction or refund",
  "finance.correction.approve": "Approved a correction or refund",
  "finance.correction.reject": "Turned down a correction or refund",
  "finance.correction.withdraw": "Took back a request for a correction or refund",
  "finance.reconciliation.start": "Began to compare the books with the bank",
  "finance.reconciliation.finish": "Finished comparing the books with the bank",
  "finance.reconciliation.discard": "Stopped comparing the books with the bank",
  "finance.report.export": "Downloaded the entries of the books",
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
    .filter(
      ([key, value]) =>
        value !== null && value !== "" && !/(^|_)id$/.test(key) && key !== "currency",
    )
    .map(([key, value]) => {
      if (key.endsWith("_minor") && typeof value === "number") {
        const amount = formatMoney(value, String(metadata.currency ?? "INR"));
        return [capital(key.slice(0, -"_minor".length)), amount];
      }
      return [capital(key), key === "role" ? capital(String(value)) : inWords(value)];
    });
}

export function actor(event: Pick<AuditEvent, "actor_id" | "actor_name">): string {
  return event.actor_name ?? (event.actor_id ? "CommunityOS staff" : "System");
}
