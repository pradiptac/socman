import { labels, values } from "./labels";
import type { AuditEvent } from "@/lib/api/client";
import { formatMoney } from "@/lib/format";
import { t } from "@/lib/language";

const actions: Record<string, string> = {
  get "finance.meter.create"() {
    return t("Added a meter");
  },
  get "finance.meter.read"() {
    return t("Entered readings of a meter");
  },
  get "finance.meter.remove_reading"() {
    return t("Removed a reading of a meter");
  },
  get "finance.payer.create"() {
    return t("Added a shop or another payer");
  },
  get "finance.payer.update"() {
    return t("Edited a shop or another payer");
  },
  get "finance.payer_due.create"() {
    return t("Added an amount that a shop or another payer owes each month");
  },
  get "finance.payer_due.delete"() {
    return t("Removed a monthly amount of a shop or another payer");
  },
  get "finance.payer_due.end"() {
    return t("Ended a monthly amount of a shop or another payer");
  },
  get "finance.payer_link.create"() {
    return t("Made a link to the bills of a shop or another payer");
  },
  get "finance.payer_link.stop"() {
    return t("Stopped the link to the bills of a shop or another payer");
  },
  get "finance.payer_payment.record"() {
    return t("Recorded a payment of a shop or another payer");
  },
  get "finance.payer_run.prepare"() {
    return t("Prepared bills for shops and others");
  },
  get "problem.report"() {
    return t("Reported a problem with the application");
  },
  get "problem.add_picture"() {
    return t("Added a picture to a reported problem");
  },
  get "problem.view_picture"() {
    return t("Opened the picture of a reported problem");
  },
  get "problem.pass_on"() {
    return t("Passed on a reported problem");
  },
  get "problem.answer"() {
    return t("Answered a problem that an office passed on");
  },
  get "problem.close"() {
    return t("Answered a reported problem");
  },
  get "society.setup.skip"() {
    return t("Skipped one of the first steps");
  },
  get "society.setup.take_up"() {
    return t("Took up one of the first steps again");
  },
  get "platform.tenant.create"() {
    return t("Created a customer account");
  },
  get "platform.tenant.update"() {
    return t("Edited a customer account");
  },
  get "platform.tenant.status"() {
    return t("Changed the status of a customer account");
  },
  get "platform.tenant.reseller"() {
    return t("Changed who gets the invoices of a customer");
  },
  get "platform.subscription.choose"() {
    return t("Chose a plan for a customer");
  },
  get "platform.subscription.trial"() {
    return t("Changed the end of a trial");
  },
  get "platform.invoice.cancel"() {
    return t("Cancelled an invoice of a customer");
  },
  get "platform.payment.record"() {
    return t("Entered a transfer of a customer");
  },
  get "platform.payment.cancel"() {
    return t("Took back a transfer of a customer");
  },
  get "platform.plan.update"() {
    return t("Changed a plan");
  },
  get "platform.plan.price"() {
    return t("Entered the price of a plan");
  },
  get "platform.billing_settings.update"() {
    return t("Changed the settings for invoices");
  },
  get "platform.installation.create"() {
    return t("Added an installation of a customer");
  },
  get "platform.installation.update"() {
    return t("Changed an installation of a customer");
  },
  get "platform.installation.release"() {
    return t("Entered the release of an installation");
  },
  get "platform.installation.dedicate"() {
    return t("Set up this installation for one customer");
  },
  get "subscription.choose"() {
    return t("Chose a plan");
  },
  get "subscription.period"() {
    return t("Began a new period of a plan");
  },
  get "subscription.invoice"() {
    return t("Sent an invoice for a plan");
  },
  get "subscription.status"() {
    return t("Changed how a plan stands");
  },
  get "recovery.ask"() {
    return t("Asked to let somebody back in");
  },
  get "recovery.approve"() {
    return t("Let somebody back in, as the second person");
  },
  get "recovery.decline"() {
    return t("Turned down a request to let somebody back in");
  },
  get "recovery.withdraw"() {
    return t("Took back a request to let somebody back in");
  },
  get "recovery.two_step"() {
    return t("Removed the two-step verification of a member who lost it");
  },
  get "support.ask"() {
    return t("Asked to look into a society as support");
  },
  get "support.withdraw"() {
    return t("Took back a request for support access");
  },
  get "support.approve"() {
    return t("Agreed that support looks into a society");
  },
  get "support.decline"() {
    return t("Turned down a request of support");
  },
  get "support.end"() {
    return t("Ended the access of support");
  },
  get "support.look"() {
    return t("Looked at something as support");
  },
  get "tenant.society.create"() {
    return t("Added a society");
  },
  get "society.settings.update"() {
    return t("Changed society details");
  },
  get "tenant.society.place"() {
    return t("Changed the company of a society");
  },
  get "tenant.organization.create"() {
    return t("Added a company");
  },
  get "tenant.organization.update"() {
    return t("Edited a company");
  },
  get "society.management.offer"() {
    return t("Offered a management company access");
  },
  get "society.management.accept"() {
    return t("Accepted the management of a society");
  },
  get "society.management.end"() {
    return t("Ended the access of a management company");
  },
  get "society.management.send_staff"() {
    return t("Sent someone to a managed society");
  },
  get "society.management.recall_staff"() {
    return t("Called someone back from a managed society");
  },
  get "property.building.create"() {
    return t("Added a building");
  },
  get "property.building.update"() {
    return t("Edited a building");
  },
  get "property.floor.update"() {
    return t("Named a floor");
  },
  get "property.unit.create"() {
    return t("Added units");
  },
  get "property.unit.update"() {
    return t("Edited a unit");
  },
  get "property.unit.transfer"() {
    return t("Transferred a unit to new owners");
  },
  get "property.ownership.create"() {
    return t("Added an owner");
  },
  get "property.ownership.end"() {
    return t("Ended an ownership");
  },
  get "property.ownership.verify"() {
    return t("Verified an owner");
  },
  get "property.ownership.reject"() {
    return t("Rejected an ownership entry");
  },
  get "property.ownership.attach_proof"() {
    return t("Attached a proof of ownership");
  },
  get "property.ownership.open_proof"() {
    return t("Opened a proof of ownership");
  },
  get "property.occupancy.create"() {
    return t("Recorded a move-in");
  },
  get "property.occupancy.end"() {
    return t("Recorded a move-out");
  },
  get "property.household.join"() {
    return t("Added someone to a household");
  },
  get "property.household.leave"() {
    return t("Recorded a departure from a household");
  },
  get "property.agreement.create"() {
    return t("Entered a rental agreement");
  },
  get "property.agreement.add_file"() {
    return t("Attached a rental agreement");
  },
  get "property.agreement.read"() {
    return t("Opened a rental agreement");
  },
  get "property.agreement.remove"() {
    return t("Removed a rental agreement");
  },
  get "property.move_request.create"() {
    return t("Asked for a change of a household");
  },
  get "property.move_request.approve"() {
    return t("Approved a change of a household");
  },
  get "property.move_request.reject"() {
    return t("Turned down a change of a household");
  },
  get "property.move_request.withdraw"() {
    return t("Took back a request about a household");
  },
  get "resident.create"() {
    return t("Added a resident");
  },
  get "resident.update"() {
    return t("Edited a resident");
  },
  get "resident.invite"() {
    return t("Invited a resident to sign in");
  },
  get "resident.detach_login"() {
    return t("Removed the login of a resident");
  },
  get "resident.identity.verify"() {
    return t("Checked an identity document");
  },
  get "resident.self.update"() {
    return t("Changed their own details");
  },
  get "resident.self.share"() {
    return t("Chose what neighbours see of them");
  },
  get "resident.emergency_contact.view"() {
    return t("Looked at the emergency contacts of a resident");
  },
  get "resident.emergency_contact.create"() {
    return t("Added an emergency contact");
  },
  get "resident.emergency_contact.update"() {
    return t("Edited an emergency contact");
  },
  get "resident.emergency_contact.delete"() {
    return t("Removed an emergency contact");
  },
  get "resident.vehicle.create"() {
    return t("Registered a vehicle");
  },
  get "resident.vehicle.remove"() {
    return t("Removed a vehicle");
  },
  get "resident.helper.add"() {
    return t("Registered household help");
  },
  get "resident.helper.renew_code"() {
    return t("Replaced the gate code of household help");
  },
  get "resident.helper.end"() {
    return t("Recorded that household help stopped");
  },
  get "resident.helper.block"() {
    return t("Stopped letting in household help");
  },
  get "resident.helper.unblock"() {
    return t("Let household help in again");
  },
  get "visitor.pass.create"() {
    return t("Invited a visitor");
  },
  get "visitor.pass.renew_code"() {
    return t("Replaced the code of a visitor pass");
  },
  get "visitor.pass.revoke"() {
    return t("Cancelled a visitor pass");
  },
  get "visitor.visit.asked"() {
    return t("Asked a household about a visitor");
  },
  get "visitor.visit.approved"() {
    return t("Said yes to a visitor");
  },
  get "visitor.visit.denied"() {
    return t("Said no to a visitor");
  },
  get "visitor.visit.call"() {
    return t("Phoned a household from the gate");
  },
  get "visitor.visit.entered"() {
    return t("Let in a visitor");
  },
  get "visitor.visit.left"() {
    return t("Recorded the exit of a visitor");
  },
  get "visitor.visit.turned_away"() {
    return t("Recorded that a visitor did not come in");
  },
  get "visitor.entry.refuse"() {
    return t("Refused a code at a gate");
  },
  get "security.gate.create"() {
    return t("Added a gate");
  },
  get "security.gate.update"() {
    return t("Edited a gate");
  },
  get "security.shift.start"() {
    return t("Started a shift at a gate");
  },
  get "security.shift.end"() {
    return t("Ended a shift at a gate");
  },
  get "security.device.register"() {
    return t("Registered a gate device");
  },
  get "security.device.revoke"() {
    return t("Withdrew a gate device");
  },
  get "security.device.bundle"() {
    return t("Prepared a gate device to work without a connection");
  },
  get "security.device.sync"() {
    return t("Sent what a gate device recorded without a connection");
  },
  get "security.override.review"() {
    return t("Reviewed an exception at a gate");
  },
  get "security.blocklist.add"() {
    return t("Added someone who is not let in");
  },
  get "security.blocklist.remove"() {
    return t("Let someone in again");
  },
  get "security.parcel.receive"() {
    return t("Took in a parcel");
  },
  get "security.parcel.handed_over"() {
    return t("Handed over a parcel");
  },
  get "security.parcel.returned"() {
    return t("Gave back a parcel");
  },
  get "security.barrier.open"() {
    return t("Opened a barrier");
  },
  get "security.card.issue"() {
    return t("Gave out a gate card");
  },
  get "security.card.block"() {
    return t("Blocked a gate card");
  },
  get "integrations.device.add"() {
    return t("Added a device");
  },
  get "integrations.device.update"() {
    return t("Changed a device");
  },
  get "integrations.device.remove"() {
    return t("Removed a device");
  },
  get "integrations.device.new_code"() {
    return t("Made a new code for a device");
  },
  get "integrations.device.connect"() {
    return t("Connected a device with its code");
  },
  get "security.incident.note_camera"() {
    return t("Noted which camera saw an incident");
  },
  get "security.incident.create"() {
    return t("Reported an incident");
  },
  get "security.incident.update"() {
    return t("Added to an incident");
  },
  get "notification.preferences.update"() {
    return t("Chose which messages to get, and how");
  },
  get "notification.device.add"() {
    return t("Turned on messages on a device");
  },
  get "notification.device.remove"() {
    return t("Turned off messages on a device");
  },
  get "notification.phone.add"() {
    return t("Gave a phone number for urgent messages");
  },
  get "notification.phone.agree"() {
    return t("Agreed to urgent messages by phone");
  },
  get "notification.phone.remove"() {
    return t("Stopped urgent messages by phone");
  },
  get "communications.template.update"() {
    return t("Changed the wording of a message");
  },
  get "communications.template.clear"() {
    return t("Went back to the usual wording of a message");
  },
  get "communications.channels.update"() {
    return t("Turned SMS or WhatsApp on or off");
  },
  get "communications.delivery.retry"() {
    return t("Sent failed messages again");
  },
  get "documents.document.create"() {
    return t("Added a document");
  },
  get "documents.document.update"() {
    return t("Changed the details of a document");
  },
  get "documents.document.add_version"() {
    return t("Added a version of a document");
  },
  get "documents.document.open"() {
    return t("Opened a sensitive document");
  },
  get "documents.document.withdraw"() {
    return t("Withdrew a document");
  },
  get "documents.document.restore"() {
    return t("Brought back a withdrawn document");
  },
  get "documents.file.infected"() {
    return t("Found a virus in a file");
  },
  get "documents.retention.update"() {
    return t("Changed how long records are kept");
  },
  get "reporting.export.request"() {
    return t("Asked for a file of a report");
  },
  get "reporting.export.download"() {
    return t("Downloaded a file of a report");
  },
  get "reporting.subscription.start"() {
    return t("Asked for a monthly report");
  },
  get "reporting.subscription.stop"() {
    return t("Stopped a monthly report");
  },
  get "society.committee.create"() {
    return t("Added a committee");
  },
  get "society.committee.update"() {
    return t("Edited a committee");
  },
  get "society.committee.start_term"() {
    return t("Added a committee member");
  },
  get "society.committee.end_term"() {
    return t("Ended the term of a committee member");
  },
  get "society.meeting.create"() {
    return t("Planned a meeting");
  },
  get "society.meeting.update"() {
    return t("Edited a meeting");
  },
  get "society.meeting.cancel"() {
    return t("Cancelled a meeting");
  },
  get "society.meeting.record_minutes"() {
    return t("Recorded minutes");
  },
  get "society.resolution.create"() {
    return t("Drafted a resolution");
  },
  get "society.resolution.update"() {
    return t("Edited a resolution");
  },
  get "society.resolution.submit"() {
    return t("Asked for approval of a resolution");
  },
  get "society.resolution.approve"() {
    return t("Approved a resolution");
  },
  get "society.resolution.reject"() {
    return t("Sent a resolution back");
  },
  get "society.resolution.publish"() {
    return t("Published a resolution");
  },
  get "society.resolution.withdraw"() {
    return t("Withdrew a resolution");
  },
  get "society.poll.create"() {
    return t("Wrote a poll");
  },
  get "society.poll.update"() {
    return t("Edited a poll");
  },
  get "society.poll.open"() {
    return t("Opened a poll");
  },
  get "society.poll.extend"() {
    return t("Gave more time for a poll");
  },
  get "society.poll.withdraw"() {
    return t("Stopped a poll");
  },
  get "society.poll.answer"() {
    return t("Answered a poll");
  },
  get "society.poll.close"() {
    return t("A poll ended");
  },
  get "community.advert.add"() {
    return t("Wrote an advert");
  },
  get "community.advert.update"() {
    return t("Edited an advert");
  },
  get "community.advert.end"() {
    return t("Ended an advert");
  },
  get "community.advert.renew"() {
    return t("Renewed an advert");
  },
  get "community.advert.add_photo"() {
    return t("Added a photo to an advert");
  },
  get "community.advert.drop_photo"() {
    return t("Removed a photo from an advert");
  },
  get "community.advert.report"() {
    return t("Reported an advert");
  },
  get "community.advert.remove"() {
    return t("Removed an advert");
  },
  get "community.advert.keep"() {
    return t("Decided that nothing is wrong with an advert");
  },
  get "community.advert.write"() {
    return t("Wrote to a neighbour about an advert");
  },
  get "community.advert.stop_talk"() {
    return t("Stopped a conversation about an advert");
  },
  get "community.pet.add"() {
    return t("Added a pet");
  },
  get "community.pet.update"() {
    return t("Changed a pet");
  },
  get "community.pet.remove"() {
    return t("Removed a pet");
  },
  get "community.pet.photo"() {
    return t("Added a photo of a pet");
  },
  get "community.settings.update"() {
    return t("Changed the rules for adverts");
  },
  get "security.helper.rate"() {
    return t("Rated a helper");
  },
  get "security.helper.list"() {
    return t("Recorded that a helper agrees to be found");
  },
  get "security.helper.unlist"() {
    return t("A helper is no longer shown to other homes");
  },
  get "society.group.create"() {
    return t("Made a group");
  },
  get "society.group.update"() {
    return t("Changed a group");
  },
  get "society.group.join"() {
    return t("Joined a group or asked to");
  },
  get "society.group.leave"() {
    return t("Left a group");
  },
  get "society.group.accept"() {
    return t("Let someone join a group");
  },
  get "society.group.decline"() {
    return t("Did not let someone join a group");
  },
  get "society.group.remove"() {
    return t("Took someone out of a group");
  },
  get "society.group.lead"() {
    return t("Chose who looks after a group");
  },
  get "society.group.unlead"() {
    return t("Someone no longer looks after a group");
  },
  get "society.notice.create"() {
    return t("Drafted a notice");
  },
  get "society.notice.update"() {
    return t("Edited a notice");
  },
  get "society.notice.publish"() {
    return t("Published a notice");
  },
  get "society.notice.withdraw"() {
    return t("Withdrew a notice");
  },
  get "society.notice.retry"() {
    return t("Sent failed messages about a notice again");
  },
  // Until version 0.8 there were only emails.
  get "society.notice.retry_emails"() {
    return t("Sent failed emails about a notice again");
  },
  get "society.department.create"() {
    return t("Added a team");
  },
  get "society.department.update"() {
    return t("Edited a team");
  },
  get "maintenance.settings.update"() {
    return t("Changed working time, holidays or deadlines");
  },
  get "maintenance.category.create"() {
    return t("Added a kind of maintenance request");
  },
  get "maintenance.category.update"() {
    return t("Edited a kind of maintenance request");
  },
  get "maintenance.subcategory.create"() {
    return t("Added a detail to a kind of maintenance request");
  },
  get "maintenance.subcategory.update"() {
    return t("Edited a detail of a kind of maintenance request");
  },
  get "maintenance.ticket.create"() {
    return t("Sent a maintenance request");
  },
  get "maintenance.ticket.change"() {
    return t("Changed a maintenance request");
  },
  get "maintenance.ticket.assign"() {
    return t("Gave maintenance work to someone");
  },
  get "maintenance.ticket.start"() {
    return t("Started maintenance work");
  },
  get "maintenance.ticket.complete"() {
    return t("Finished maintenance work");
  },
  get "maintenance.ticket.close"() {
    return t("Closed a maintenance request");
  },
  get "maintenance.ticket.reopen"() {
    return t("Opened a maintenance request again");
  },
  get "maintenance.ticket.cancel"() {
    return t("Cancelled a maintenance request");
  },
  get "maintenance.ticket.comment"() {
    return t("Wrote about a maintenance request");
  },
  get "maintenance.ticket.add_photo"() {
    return t("Added a photo to a maintenance request");
  },
  get "maintenance.ticket.add_task"() {
    return t("Added a step to a checklist");
  },
  get "maintenance.ticket.check_task"() {
    return t("Checked a step of a checklist");
  },
  get "maintenance.ticket.log_work"() {
    return t("Recorded time for maintenance work");
  },
  get "maintenance.ticket.use_part"() {
    return t("Recorded parts for maintenance work");
  },
  get "maintenance.asset.create"() {
    return t("Added equipment");
  },
  get "maintenance.asset.update"() {
    return t("Edited equipment");
  },
  get "maintenance.asset.retire"() {
    return t("Took equipment out of use");
  },
  get "maintenance.asset.read"() {
    return t("Added a reading of equipment");
  },
  get "maintenance.asset.add_document"() {
    return t("Added a document about equipment");
  },
  get "maintenance.plan.create"() {
    return t("Planned regular work");
  },
  get "maintenance.plan.update"() {
    return t("Edited regular work");
  },
  get "maintenance.contract.create"() {
    return t("Added a contract");
  },
  get "maintenance.contract.update"() {
    return t("Edited a contract");
  },
  get "maintenance.part.create"() {
    return t("Added a spare part");
  },
  get "maintenance.part.update"() {
    return t("Edited a spare part");
  },
  get "maintenance.part.move"() {
    return t("Changed the stock of a spare part");
  },
  get "finance.book.open"() {
    return t("Opened the books");
  },
  get "finance.book.update"() {
    return t("Changed the rules of the books");
  },
  get "finance.book.add_year"() {
    return t("Added a financial year");
  },
  get "finance.period.close"() {
    return t("Closed a month of the books");
  },
  get "finance.period.reopen"() {
    return t("Opened a month of the books again");
  },
  get "finance.account.create"() {
    return t("Added an account to the books");
  },
  get "finance.account.update"() {
    return t("Edited an account of the books");
  },
  get "finance.money_account.create"() {
    return t("Added a bank account or cash box");
  },
  get "finance.money_account.update"() {
    return t("Edited a bank account or cash box");
  },
  get "finance.tax.create"() {
    return t("Added a tax");
  },
  get "finance.tax.update"() {
    return t("Edited a tax");
  },
  get "finance.charge.create"() {
    return t("Added a charge");
  },
  get "finance.charge.change"() {
    return t("Changed a charge");
  },
  get "finance.charge.end"() {
    return t("Ended a charge");
  },
  get "finance.billing.prepare"() {
    return t("Prepared bills");
  },
  get "finance.billing.submit"() {
    return t("Asked for approval of bills");
  },
  get "finance.billing.publish"() {
    return t("Approved and sent bills");
  },
  get "finance.billing.reject"() {
    return t("Sent bills back to the office");
  },
  get "finance.billing.discard"() {
    return t("Discarded bills");
  },
  get "finance.payment.record"() {
    return t("Recorded a payment");
  },
  get "finance.payment.upload"() {
    return t("Brought in payments from a file");
  },
  get "finance.expense.record"() {
    return t("Recorded an expense");
  },
  get "finance.expense.add_receipt"() {
    return t("Added the receipt of an expense");
  },
  get "finance.journal.create"() {
    return t("Wrote an entry in the books");
  },
  get "finance.journal.update"() {
    return t("Edited an entry before it was posted");
  },
  get "finance.journal.post"() {
    return t("Posted an entry in the books");
  },
  get "finance.journal.discard"() {
    return t("Discarded an entry of the books");
  },
  get "finance.correction.request"() {
    return t("Asked for a correction or refund");
  },
  get "finance.correction.approve"() {
    return t("Approved a correction or refund");
  },
  get "finance.correction.reject"() {
    return t("Turned down a correction or refund");
  },
  get "finance.correction.withdraw"() {
    return t("Took back a request for a correction or refund");
  },
  get "finance.reconciliation.start"() {
    return t("Began to compare the books with the bank");
  },
  get "finance.reconciliation.finish"() {
    return t("Finished comparing the books with the bank");
  },
  get "finance.reconciliation.discard"() {
    return t("Stopped comparing the books with the bank");
  },
  get "finance.report.export"() {
    return t("Downloaded the entries of the books");
  },
  get "club.club.create"() {
    return t("Added a club");
  },
  get "club.club.update"() {
    return t("Changed the details or rules of a club");
  },
  get "club.plan.create"() {
    return t("Added a plan of a club");
  },
  get "club.plan.update"() {
    return t("Edited a plan of a club");
  },
  get "club.membership.apply"() {
    return t("Asked to join a club");
  },
  get "club.membership.approve"() {
    return t("Accepted a member of a club");
  },
  get "club.membership.decline"() {
    return t("Turned down someone who asked to join a club");
  },
  get "club.membership.withdraw"() {
    return t("Took back a request to join a club");
  },
  get "club.membership.renew"() {
    return t("Renewed a club membership");
  },
  get "club.membership.people"() {
    return t("Changed who shares a club membership");
  },
  get "club.membership.suspend"() {
    return t("Suspended a club membership");
  },
  get "club.membership.resume"() {
    return t("Made a club membership active again");
  },
  get "club.membership.end"() {
    return t("Ended a club membership");
  },
  get "club.membership.lenient"() {
    return t("Let a member book although a bill is late");
  },
  get "club.card.replace"() {
    return t("Replaced the card of a club member");
  },
  get "amenity.settings.update"() {
    return t("Changed whether homes with late bills can book shared places");
  },
  get "amenity.place.create"() {
    return t("Added a shared place");
  },
  get "amenity.place.update"() {
    return t("Edited a shared place");
  },
  get "amenity.place.close"() {
    return t("Closed a shared place for some time");
  },
  get "amenity.place.reopen"() {
    return t("Opened a shared place again");
  },
  get "amenity.booking.create"() {
    return t("Booked a shared place");
  },
  get "amenity.booking.approve"() {
    return t("Confirmed the booking of a shared place");
  },
  get "amenity.booking.decline"() {
    return t("Turned down the booking of a shared place");
  },
  get "amenity.booking.lower"() {
    return t("Lowered what a home pays for a cancelled booking");
  },
  get "amenity.booking.cancel"() {
    return t("Cancelled the booking of a shared place");
  },
  get "club.facility.create"() {
    return t("Added a facility of a club");
  },
  get "club.facility.update"() {
    return t("Edited a facility of a club");
  },
  get "club.facility.close"() {
    return t("Closed a facility of a club for some time");
  },
  get "club.facility.reopen"() {
    return t("Opened a facility of a club again");
  },
  get "club.event.create"() {
    return t("Planned an event or class of a club");
  },
  get "club.event.update"() {
    return t("Edited an event or class of a club");
  },
  get "club.event.add_dates"() {
    return t("Added dates to an event or class of a club");
  },
  get "club.event.cancel_date"() {
    return t("Cancelled one date of an event or class of a club");
  },
  get "club.event.cancel"() {
    return t("Cancelled an event or class of a club");
  },
  get "club.booking.create"() {
    return t("Booked something in a club");
  },
  get "club.booking.cancel"() {
    return t("Cancelled a booking in a club");
  },
  get "club.booking.check_in"() {
    return t("Checked in members of a club");
  },
  get "club.menu.add"() {
    return t("Added a dish to the menu of a club");
  },
  get "club.menu.update"() {
    return t("Changed the menu of a club");
  },
  get "club.order.create"() {
    return t("Took an order in a club");
  },
  get "club.order.update"() {
    return t("Changed an order in a club");
  },
  get "club.order.bill"() {
    return t("Made the bill of an order in a club");
  },
  get "club.order.cancel"() {
    return t("Cancelled an order in a club");
  },
  get "club.payment.record"() {
    return t("Recorded a payment to a club");
  },
  get "club.refund.record"() {
    return t("Recorded money that a club paid back");
  },
  get "club.credit.record"() {
    return t("Took something off a bill of a club");
  },
  get "club.payment.undo"() {
    return t("Undid a payment to a club");
  },
  get "finance.budget.update"() {
    return t("Changed the budget");
  },
  get "procurement.settings.update"() {
    return t("Changed the limits for purchases");
  },
  get "procurement.vendor.create"() {
    return t("Added a vendor");
  },
  get "procurement.vendor.update"() {
    return t("Edited a vendor");
  },
  get "procurement.vendor.approve"() {
    return t("Approved a vendor");
  },
  get "procurement.vendor.decline"() {
    return t("Did not approve a vendor");
  },
  get "procurement.vendor.block"() {
    return t("Blocked a vendor");
  },
  get "procurement.vendor.unblock"() {
    return t("Allowed a vendor again");
  },
  get "procurement.vendor.add_contact"() {
    return t("Added a person of a vendor");
  },
  get "procurement.vendor.remove_contact"() {
    return t("Removed a person of a vendor");
  },
  get "procurement.vendor.invite"() {
    return t("Invited a person of a vendor to sign in");
  },
  get "procurement.vendor.add_document"() {
    return t("Added a document of a vendor");
  },
  get "procurement.vendor.add_file"() {
    return t("Added the file of a document of a vendor");
  },
  get "procurement.vendor.remove_document"() {
    return t("Removed a document of a vendor");
  },
  get "procurement.vendor.add_bank_details"() {
    return t("Entered bank details of a vendor");
  },
  get "procurement.vendor.add_bank_proof"() {
    return t("Added the proof of bank details of a vendor");
  },
  get "procurement.vendor.view_bank_proof"() {
    return t("Opened the proof of bank details of a vendor");
  },
  get "procurement.vendor.approve_bank_details"() {
    return t("Approved bank details of a vendor");
  },
  get "procurement.vendor.decline_bank_details"() {
    return t("Did not approve bank details of a vendor");
  },
  get "procurement.vendor.withdraw_bank_details"() {
    return t("Took back bank details of a vendor");
  },
  get "procurement.requisition.create"() {
    return t("Asked for a purchase");
  },
  get "procurement.requisition.approve"() {
    return t("Accepted a request for a purchase");
  },
  get "procurement.requisition.decline"() {
    return t("Turned down a request for a purchase");
  },
  get "procurement.requisition.withdraw"() {
    return t("Took back a request for a purchase");
  },
  get "procurement.quotations.ask"() {
    return t("Asked vendors for prices");
  },
  get "procurement.quotations.invite"() {
    return t("Asked more vendors for prices");
  },
  get "procurement.quotations.quote"() {
    return t("Sent a price as a vendor");
  },
  get "procurement.quotations.no_quote"() {
    return t("Said as a vendor that no price will come");
  },
  get "procurement.quotations.enter"() {
    return t("Entered the price of a vendor");
  },
  get "procurement.quotations.add_file"() {
    return t("Added the file of a quotation");
  },
  get "procurement.quotations.close"() {
    return t("Closed the time for prices");
  },
  get "procurement.quotations.cancel"() {
    return t("Stopped asking for prices");
  },
  get "procurement.order.create"() {
    return t("Made an order");
  },
  get "procurement.order.first_approval"() {
    return t("Gave an order its first approval");
  },
  get "procurement.order.approve"() {
    return t("Approved an order");
  },
  get "procurement.order.decline"() {
    return t("Did not approve an order");
  },
  get "procurement.order.withdraw"() {
    return t("Took back an order");
  },
  get "procurement.order.cancel"() {
    return t("Cancelled an order");
  },
  get "procurement.order.confirm"() {
    return t("Agreed to an order as a vendor");
  },
  get "procurement.order.receive"() {
    return t("Recorded a delivery");
  },
  get "procurement.order.rate"() {
    return t("Rated a delivered order");
  },
  get "procurement.contract.create"() {
    return t("Entered a contract");
  },
  get "procurement.contract.add_file"() {
    return t("Added a signed contract");
  },
  get "procurement.contract.first_approval"() {
    return t("Gave a contract its first approval");
  },
  get "procurement.contract.approve"() {
    return t("Approved a contract");
  },
  get "procurement.contract.decline"() {
    return t("Did not approve a contract");
  },
  get "procurement.contract.withdraw"() {
    return t("Took back a contract");
  },
  get "procurement.contract.end"() {
    return t("Ended a contract early");
  },
  get "procurement.bill.create"() {
    return t("Entered a bill of a vendor");
  },
  get "procurement.bill.add_file"() {
    return t("Added the file of a bill of a vendor");
  },
  get "procurement.bill.first_approval"() {
    return t("Gave a bill of a vendor its first approval");
  },
  get "procurement.bill.approve"() {
    return t("Approved a bill of a vendor");
  },
  get "procurement.bill.decline"() {
    return t("Did not approve a bill of a vendor");
  },
  get "procurement.bill.withdraw"() {
    return t("Took back a bill of a vendor");
  },
  get "procurement.bill.cancel"() {
    return t("Cancelled a bill of a vendor");
  },
  get "procurement.bill.pay"() {
    return t("Recorded a payment to a vendor");
  },
  get "procurement.bill.undo_payment"() {
    return t("Undid a payment to a vendor");
  },
  get "hr.employee.create"() {
    return t("Added someone to the staff");
  },
  get "hr.employee.update"() {
    return t("Edited someone on the staff");
  },
  get "hr.employee.invite"() {
    return t("Invited someone on the staff to sign in");
  },
  get "hr.employee.end"() {
    return t("Recorded that someone leaves the staff");
  },
  get "hr.employee.stay"() {
    return t("Recorded that someone stays after all");
  },
  get "hr.employee.access_ended"() {
    return t("Ended the access of someone who has left");
  },
  get "hr.employee.set_pay"() {
    return t("Changed the pay of someone on the staff");
  },
  get "hr.employee.add_document"() {
    return t("Added a document of someone on the staff");
  },
  get "hr.employee.add_file"() {
    return t("Added the file of a document of someone on the staff");
  },
  get "hr.employee.open_document"() {
    return t("Opened a document of someone on the staff");
  },
  get "hr.employee.remove_document"() {
    return t("Removed a document of someone on the staff");
  },
  get "hr.shift.create"() {
    return t("Planned shifts of the staff");
  },
  get "hr.shift.cancel"() {
    return t("Took out a shift of the staff");
  },
  get "hr.attendance.record"() {
    return t("Entered a time for someone on the staff");
  },
  get "hr.attendance.cancel"() {
    return t("Took out a time of someone on the staff");
  },
  get "hr.leave_type.create"() {
    return t("Added a kind of leave");
  },
  get "hr.leave_type.update"() {
    return t("Changed a kind of leave");
  },
  get "hr.leave.request"() {
    return t("Asked for leave");
  },
  get "hr.leave.enter"() {
    return t("Entered leave for someone");
  },
  get "hr.leave.approve"() {
    return t("Approved leave");
  },
  get "hr.leave.decline"() {
    return t("Turned down leave");
  },
  get "hr.leave.cancel"() {
    return t("Cancelled leave");
  },
  get "hr.leave.withdraw"() {
    return t("Took back a request for leave");
  },
  get "hr.payroll.create"() {
    return t("Prepared the pay for a month");
  },
  get "hr.payroll.change"() {
    return t("Changed the pay for a month");
  },
  get "hr.payroll.submit"() {
    return t("Sent the pay for a month for approval");
  },
  get "hr.payroll.withdraw"() {
    return t("Took back the pay for a month");
  },
  get "hr.payroll.discard"() {
    return t("Discarded the pay for a month");
  },
  get "hr.payroll.approve"() {
    return t("Approved the pay for a month");
  },
  get "hr.payroll.decline"() {
    return t("Sent back the pay for a month");
  },
  get "hr.payroll.export"() {
    return t("Downloaded the pay for a month");
  },
  get "iam.membership.create"() {
    return t("Added a person");
  },
  get "iam.membership.end"() {
    return t("Removed a person");
  },
  get "iam.role.create"() {
    return t("Made a role");
  },
  get "iam.role.update"() {
    return t("Changed a role");
  },
  get "iam.role.retire"() {
    return t("Ended a role");
  },
  get "intake.units.save"() {
    return t("Brought in units from a table");
  },
  get "intake.people.save"() {
    return t("Brought in owners and residents from a table");
  },
  get "intake.vehicles.save"() {
    return t("Brought in vehicles from a table");
  },
  get "iam.role.assign"() {
    return t("Gave a role");
  },
  get "iam.role.revoke"() {
    return t("Took a role away");
  },
};

/** An action in words. A new kind of event shows its code until it gets a sentence here. */
export function describe(event: Pick<AuditEvent, "action" | "outcome">): string {
  if (event.outcome === "denied") return t("Was refused: {action}", { action: event.action });
  const words = actions[event.action] ?? event.action;
  return event.outcome === "failure" ? t("{words} (failed)", { words }) : words;
}

const capital = (words: string) =>
  (words.charAt(0).toUpperCase() + words.slice(1)).replaceAll("_", " ");

const label = (key: string) => labels[key]?.() ?? capital(key);

function inWords(value: unknown): string {
  if (value === true) return t("Yes");
  if (value === false) return t("No");
  if (typeof value === "string") return values[value]?.() ?? value;
  // A list names fields, such as what was changed, or holds values.
  if (Array.isArray(value)) {
    return value
      .map((one) => (typeof one === "string" && labels[one] ? labels[one]() : inWords(one)))
      .join(", ");
  }
  if (typeof value !== "object" || value === null) return String(value);
  if ("from" in value && "to" in value) {
    return t("{from} became {to}", {
      from: inWords(value.from || t("empty")),
      to: inWords(value.to || t("empty")),
    });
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
        return [labels[key]?.() ?? label(key.slice(0, -"_minor".length)), amount];
      }
      return [label(key), key === "role" ? capital(String(value)) : inWords(value)];
    });
}

export function actor(event: Pick<AuditEvent, "actor_id" | "actor_name">): string {
  return event.actor_name ?? (event.actor_id ? t("CommunityOS staff") : t("System"));
}
