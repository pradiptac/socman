import type { DocumentListItem } from "@/lib/api/client";

export const categories: Record<DocumentListItem["category"], string> = {
  rules: "Rules",
  minutes: "Minutes",
  accounts: "Accounts",
  contracts: "Contracts",
  plans: "Plans",
  forms: "Forms",
  other: "Other",
};

/** From many to few. */
export const audiences: Record<DocumentListItem["audience"], string> = {
  everyone: "Everyone here",
  owners: "Owners and the committee",
  committee: "The committee",
  office: "The office only",
  unit: "The people of one unit",
};

/** The people of one unit are named by it. */
export const readersOf = (document: Pick<DocumentListItem, "audience" | "unit_code">) =>
  document.unit_code ? `The people of ${document.unit_code}` : audiences[document.audience];

/** 18 becomes "1 year and 6 months". */
export function inYears(months: number): string {
  const count = (n: number, word: string) => `${n} ${word}${n === 1 ? "" : "s"}`;
  const years = Math.floor(months / 12);
  return [years && count(years, "year"), months % 12 && count(months % 12, "month")]
    .filter(Boolean)
    .join(" and ");
}
