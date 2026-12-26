import type { Emergency, EmergencyListItem, MaterialPass } from "@/lib/api/client";
import { t } from "@/lib/language";

export const alarmKinds: Record<EmergencyListItem["kind"], string> = {
  get medical() {
    return t("Somebody is ill or hurt");
  },
  get fire() {
    return t("Fire or smoke");
  },
  get lift() {
    return t("Stuck in a lift");
  },
  get threat() {
    return t("Somebody is threatened");
  },
  get other() {
    return t("Something else");
  },
};

export const placeOf = (alarm: Pick<EmergencyListItem, "unit_code" | "building_name" | "place">) =>
  [alarm.unit_code, alarm.building_name, alarm.place].filter(Boolean).join(", ");

export const updateKinds: Record<Emergency["updates"][number]["kind"], string> = {
  get raised() {
    return t("raised the alarm");
  },
  get coming() {
    return t("is on the way");
  },
  get note() {
    return t("wrote");
  },
  get mistake() {
    return t("said that it was a mistake");
  },
  get closed() {
    return t("ended the alarm");
  },
};

export const messageStatus: Record<Emergency["messages"][number]["status"], string> = {
  get waiting() {
    return t("The SMS is on its way");
  },
  get sent() {
    return t("The SMS was sent");
  },
  get failed() {
    return t("The SMS could not be sent");
  },
};

export const materialStatus: Record<MaterialPass["status"], string> = {
  get waiting() {
    return t("Waits for an answer");
  },
  get approved() {
    return t("May leave");
  },
  get denied() {
    return t("Stays here");
  },
  get cancelled() {
    return t("Cancelled");
  },
  get left() {
    return t("Has left");
  },
  get back() {
    return t("Is back");
  },
  get over() {
    return t("Over");
  },
};

export const dial = (phone: string) => `tel:${phone.replace(/[^\d+]/g, "")}`;
