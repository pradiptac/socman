import type { ChannelProgress, FailedDelivery, MessageTemplate } from "@/lib/api/client";
import { t } from "@/lib/language";

export const channels: Record<ChannelProgress["channel"], string> = {
  get email() {
    return t("Email");
  },
  get push() {
    return t("Devices");
  },
  sms: "SMS",
  get whatsapp() {
    return t("WhatsApp");
  },
};

export const reasons: Record<FailedDelivery["reason"], string> = {
  get refused() {
    return t("The address or number does not exist, or refuses messages");
  },
  get not_connected() {
    return t("Nobody sends these messages for us at the moment");
  },
  get unavailable() {
    return t("The service that delivers them did not answer");
  },
};

export const topics: Record<FailedDelivery["topic"], string> = {
  get notices() {
    return t("Notices");
  },
  get meetings() {
    return t("Meetings");
  },
  get approvals() {
    return t("Decisions");
  },
  get requests() {
    return t("Requests");
  },
  get gate() {
    return t("The gate");
  },
  get maintenance() {
    return t("Maintenance");
  },
  get bills() {
    return t("Bills");
  },
  get clubs() {
    return t("Clubs");
  },
  get purchasing() {
    return t("Purchasing");
  },
  get staff() {
    return t("Staff");
  },
  get reports() {
    return t("Reports");
  },
  get neighbours() {
    return t("Neighbours");
  },
};

/** When a message is sent, in the words of those who change its wording. */
export const occasions: Record<MessageTemplate["kind"], string> = {
  get bill_new() {
    return t("A new bill");
  },
  get bill_due_soon() {
    return t("A bill that is due soon");
  },
  get bill_overdue() {
    return t("A bill that is late");
  },
  get bill_long_overdue() {
    return t("A bill that is 30 days late");
  },
  get notice() {
    return t("A new notice");
  },
  get urgent_notice() {
    return t("An emergency");
  },
};

/** What stands in for the places, to show how a message will read. */
const examples: Record<string, string> = {
  unit: "A-101",
  get title() {
    return t("Maintenance for May");
  },
  due_date: "10 May 2026",
};
const noticeTitle = () => t("Water off on Tuesday");

export const places: Record<string, string> = {
  get unit() {
    return t("the unit");
  },
  get title() {
    return t("the title of the bill or notice");
  },
  get due_date() {
    return t("the day it is due");
  },
};

export function example(text: string, kind: MessageTemplate["kind"]): string {
  return text.replace(/\{(\w+)\}/g, (whole, place: string) =>
    place === "title" && kind.endsWith("notice") ? noticeTitle() : (examples[place] ?? whole),
  );
}
