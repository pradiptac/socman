/** The parts in which rights are listed, in the order shown. */
export const areas = [
  ["society", "Society"],
  ["documents", "Documents"],
  ["communications", "Messages"],
  ["property", "Units"],
  ["resident", "Residents"],
  ["visitor", "Visitors"],
  ["security", "Gates and safety"],
  ["integrations", "Devices"],
  ["maintenance", "Maintenance"],
  ["finance", "Accounts"],
  ["procurement", "Purchasing"],
  ["hr", "Staff"],
  ["club", "Clubs"],
  ["other", "Other"],
] as const;

export type Area = (typeof areas)[number][0];

export function areaOf(permission: string): Area {
  const start = permission.split(".")[0];
  return areas.find(([area]) => area === start)?.[0] ?? "other";
}
