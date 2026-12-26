import type { ChannelProgress, FailedDelivery, MessageTemplate } from "@/lib/api/client";

export const channels: Record<ChannelProgress["channel"], string> = {
  email: "Email",
  push: "Devices",
  sms: "SMS",
  whatsapp: "WhatsApp",
};

export const reasons: Record<FailedDelivery["reason"], string> = {
  refused: "The address or number does not exist, or refuses messages",
  not_connected: "Nobody sends these messages for us at the moment",
  unavailable: "The service that delivers them did not answer",
};

export const topics: Record<FailedDelivery["topic"], string> = {
  notices: "Notices",
  meetings: "Meetings",
  approvals: "Decisions",
  requests: "Requests",
  gate: "The gate",
  maintenance: "Maintenance",
  bills: "Bills",
  clubs: "Clubs",
  purchasing: "Purchasing",
  staff: "Staff",
  reports: "Reports",
};

/** When a message is sent, in the words of those who change its wording. */
export const occasions: Record<MessageTemplate["kind"], string> = {
  bill_new: "A new bill",
  bill_due_soon: "A bill that is due soon",
  bill_overdue: "A bill that is late",
  bill_long_overdue: "A bill that is 30 days late",
  notice: "A new notice",
  urgent_notice: "An emergency",
};

/** What stands in for the places, to show how a message will read. */
const examples: Record<string, string> = {
  unit: "A-101",
  title: "Maintenance for May",
  due_date: "10 May 2026",
};
const noticeTitle = "Water off on Tuesday";

export const places: Record<string, string> = {
  unit: "the unit",
  title: "the title of the bill or notice",
  due_date: "the day it is due",
};

export function example(text: string, kind: MessageTemplate["kind"]): string {
  return text.replace(/\{(\w+)\}/g, (whole, place: string) =>
    place === "title" && kind.endsWith("notice") ? noticeTitle : (examples[place] ?? whole),
  );
}
