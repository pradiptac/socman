import type { DocumentListItem } from "@/lib/api/client";
import { count, t } from "@/lib/language";

export const categories: Record<DocumentListItem["category"], string> = {
  get rules() {
    return t("Rules");
  },
  get minutes() {
    return t("Meeting minutes");
  },
  get accounts() {
    return t("Accounts");
  },
  get contracts() {
    return t("Contracts");
  },
  get plans() {
    return t("Plans");
  },
  get forms() {
    return t("Forms");
  },
  get other() {
    return t("Other");
  },
};

/** From many to few. */
export const audiences: Record<DocumentListItem["audience"], string> = {
  get everyone() {
    return t("Everyone here");
  },
  get owners() {
    return t("Owners and the committee");
  },
  get committee() {
    return t("The committee");
  },
  get office() {
    return t("The office only");
  },
  get unit() {
    return t("The people of one unit");
  },
};

/** The people of one unit are named by it. */
export const readersOf = (document: Pick<DocumentListItem, "audience" | "unit_code">) =>
  document.unit_code
    ? t("The people of {unit_code}", { unit_code: document.unit_code })
    : audiences[document.audience];

/** 18 becomes "1 year and 6 months". */
export function inYears(months: number): string {
  const years = Math.floor(months / 12);
  return [
    years && count(years, "year", "years"),
    months % 12 && count(months % 12, "month", "months"),
  ]
    .filter(Boolean)
    .join(` ${t("and")} `);
}
