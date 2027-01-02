import type { Report } from "@/lib/api/client";
import { formatDay, formatMoney, formatMonth } from "@/lib/format";
import { t } from "@/lib/language";

type Cell = Report["rows"][number][number];
type Column = Report["columns"][number];

/** A cell the way a reader expects it. Nothing stays nothing. */
export function shown(cell: Cell | undefined, kind: Column["kind"], currency: string): string {
  if (cell === null || cell === undefined) return "";
  if (typeof cell === "string") {
    if (kind === "date") return /^\d/.test(cell) ? formatDay(cell) : cell;
    if (kind === "month") return /^\d/.test(cell) ? formatMonth(cell) : cell;
    return cell;
  }
  switch (kind) {
    case "money":
      return formatMoney(cell, currency, false);
    case "minutes":
      return `${Math.floor(cell / 60)}:${String(cell % 60).padStart(2, "0")}`;
    case "tenths":
      return (cell / 10).toFixed(1);
    default:
      return String(cell);
  }
}

export const isNumber = (kind: Column["kind"]) => !["text", "date", "month"].includes(kind);

export const fileStates = {
  get waiting() {
    return t("Being written");
  },
  get ready() {
    return t("Ready");
  },
  get failed() {
    return t("Could not be written. Ask for it again.");
  },
  get refused() {
    return t("You may no longer have this report.");
  },
};
