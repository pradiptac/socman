import type { Emergency, EmergencyListItem, MaterialPass } from "@/lib/api/client";

export const alarmKinds: Record<EmergencyListItem["kind"], string> = {
  medical: "Somebody is ill or hurt",
  fire: "Fire or smoke",
  lift: "Stuck in a lift",
  threat: "Somebody is threatened",
  other: "Something else",
};

export const placeOf = (alarm: Pick<EmergencyListItem, "unit_code" | "building_name" | "place">) =>
  [alarm.unit_code, alarm.building_name, alarm.place].filter(Boolean).join(", ");

export const updateKinds: Record<Emergency["updates"][number]["kind"], string> = {
  raised: "raised the alarm",
  coming: "is on the way",
  note: "wrote",
  mistake: "said that it was a mistake",
  closed: "ended the alarm",
};

export const messageStatus: Record<Emergency["messages"][number]["status"], string> = {
  waiting: "The SMS is on its way",
  sent: "The SMS was sent",
  failed: "The SMS could not be sent",
};

export const materialStatus: Record<MaterialPass["status"], string> = {
  waiting: "Waits for an answer",
  approved: "May leave",
  denied: "Stays here",
  cancelled: "Cancelled",
  left: "Has left",
  back: "Is back",
  over: "Over",
};

export const dial = (phone: string) => `tel:${phone.replace(/[^\d+]/g, "")}`;
