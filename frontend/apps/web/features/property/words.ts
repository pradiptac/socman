import type { HouseholdMember, Ownership, Unit, UnitListItem } from "@/lib/api/client";
import { t } from "@/lib/language";

export const unitTypes: Record<Unit["unit_type"], string> = {
  get apartment() {
    return t("Apartment");
  },
  get house() {
    return t("House");
  },
  get shop() {
    return t("Shop");
  },
  get office() {
    return t("Office");
  },
  get other() {
    return t("Other");
  },
};

export const uses: Record<UnitListItem["occupancy"], string> = {
  get vacant() {
    return t("Vacant");
  },
  get owner_occupied() {
    return t("Owner lives here");
  },
  get rented() {
    return t("Rented");
  },
  get commercial() {
    return t("Business");
  },
};

export const relationships: Record<HouseholdMember["relationship"], string> = {
  get primary() {
    return t("Main contact");
  },
  get spouse() {
    return t("Spouse");
  },
  get child() {
    return t("Child");
  },
  get parent() {
    return t("Parent");
  },
  get relative() {
    return t("Relative");
  },
  get flatmate() {
    return t("Flatmate");
  },
  get employee() {
    return t("Employee");
  },
  get other() {
    return t("Other");
  },
};

export const verifications: Record<Ownership["verification_status"], string> = {
  get pending() {
    return t("Waiting for verification");
  },
  get verified() {
    return t("Verified");
  },
  get rejected() {
    return t("Rejected");
  },
};

export const choices = <T extends string>(words: Record<T, string>, without?: T) =>
  (Object.entries(words) as [T, string][]).filter(([value]) => value !== without);

export const codesOf = <T extends string>(words: Record<T, string>) =>
  Object.keys(words) as [T, ...T[]];

export function floorName(unit: { floor_number: number | null; floor_name?: string | null }) {
  if (unit.floor_name) return unit.floor_name;
  if (unit.floor_number === null) return "";
  return unit.floor_number === 0
    ? t("Ground floor")
    : t("Floor {floor_number}", { floor_number: unit.floor_number });
}
