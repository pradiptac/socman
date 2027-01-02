import type { PayerBillItem } from "@/lib/api/client";
import { today } from "@/lib/format";
import { t } from "@/lib/language";

/** One word for a bill of somebody who owns no home, and whether someone should look at it. */
export const payerBillStatus = (
  bill: Pick<PayerBillItem, "status" | "open_minor" | "paid_minor" | "due_on">,
): [words: string, attention: boolean] => {
  if (bill.status === "draft") return [t("Waiting for approval"), true];
  if (bill.status === "cancelled") return [t("Cancelled"), false];
  if (bill.status === "discarded") return [t("Discarded"), false];
  // Everything was taken off, and nobody paid.
  if (bill.open_minor <= 0) return [bill.paid_minor > 0 ? t("Paid") : t("Nothing to pay"), false];
  if (bill.due_on < today()) return [t("Late"), true];
  return [bill.paid_minor > 0 ? t("Partly paid") : t("Not paid yet"), false];
};
