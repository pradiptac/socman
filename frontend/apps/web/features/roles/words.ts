import { t } from "@/lib/language";

/** The parts in which rights are listed, in the order shown. */
export const areas = () =>
  [
    ["society", t("Society")],
    ["documents", t("Documents")],
    ["communications", t("Messages")],
    ["property", t("Units")],
    ["resident", t("Residents")],
    ["visitor", t("Visitors")],
    ["security", t("Gates and safety")],
    ["integrations", t("Devices")],
    ["maintenance", t("Maintenance")],
    ["finance", t("Accounts")],
    ["procurement", t("Purchasing")],
    ["hr", t("Staff")],
    ["club", t("Clubs")],
    ["other", t("Other")],
  ] as const;

export type Area = ReturnType<typeof areas>[number][0];

export function areaOf(permission: string): Area {
  const start = permission.split(".")[0];
  return areas().find(([area]) => area === start)?.[0] ?? "other";
}
