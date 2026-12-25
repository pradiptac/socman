import type { HouseholdMember, Ownership, Unit, UnitListItem } from "@/lib/api/client";

export const unitTypes: Record<Unit["unit_type"], string> = {
  apartment: "Apartment",
  house: "House",
  shop: "Shop",
  office: "Office",
  other: "Other",
};

export const uses: Record<UnitListItem["occupancy"], string> = {
  vacant: "Vacant",
  owner_occupied: "Owner lives here",
  rented: "Rented",
  commercial: "Business",
};

export const relationships: Record<HouseholdMember["relationship"], string> = {
  primary: "Main contact",
  spouse: "Spouse",
  child: "Child",
  parent: "Parent",
  relative: "Relative",
  flatmate: "Flatmate",
  employee: "Employee",
  other: "Other",
};

export const verifications: Record<Ownership["verification_status"], string> = {
  pending: "Waiting for verification",
  verified: "Verified",
  rejected: "Rejected",
};

export const choices = <T extends string>(words: Record<T, string>, without?: T) =>
  (Object.entries(words) as [T, string][]).filter(([value]) => value !== without);

export const codesOf = <T extends string>(words: Record<T, string>) =>
  Object.keys(words) as [T, ...T[]];

export function floorName(unit: { floor_number: number | null; floor_name?: string | null }) {
  if (unit.floor_name) return unit.floor_name;
  if (unit.floor_number === null) return "";
  return unit.floor_number === 0 ? "Ground floor" : `Floor ${unit.floor_number}`;
}
