import Link from "next/link";

import { Badge, Empty } from "@/components/ui";
import type { BillListItem, PaymentListItem } from "@/lib/api/client";
import { formatDay, formatMoney } from "@/lib/format";
import { t } from "@/lib/language";

import { billName, billStatus, methods } from "./words";

/** `units` adds the unit, for a list that is about more than one. */
export function BillTable({
  rows,
  currency,
  units,
  empty,
}: {
  rows: BillListItem[];
  currency: string;
  units: boolean;
  empty: string;
}) {
  if (rows.length === 0) return <Empty>{empty}</Empty>;
  return (
    <table className="table">
      <thead>
        <tr>
          <th scope="col">{t("Bill")}</th>
          {units && <th scope="col">{t("Unit")}</th>}
          <th scope="col">{t("Due")}</th>
          <th scope="col">{t("Status")}</th>
          <th scope="col" className="amount">
            {t("Total")}
          </th>
          <th scope="col" className="amount">
            {t("Left to pay")}
          </th>
        </tr>
      </thead>
      <tbody>
        {rows.map((bill) => {
          const [words, attention] = billStatus(bill);
          const left = bill.status === "cancelled" ? 0 : bill.total_minor - bill.paid_minor;
          return (
            <tr key={bill.id}>
              <td>
                <Link href={`/bills/${bill.id}`} className="link">
                  {billName(bill)}
                </Link>
              </td>
              {units && <td data-label={t("Unit")}>{bill.unit_code}</td>}
              <td data-label={t("Due")}>{formatDay(bill.due_on)}</td>
              <td data-label={t("Status")}>
                <Badge attention={attention}>{words}</Badge>
              </td>
              <td data-label={t("Total")} className="amount">
                {formatMoney(bill.total_minor, currency)}
              </td>
              <td data-label={t("Left to pay")} className="amount">
                {formatMoney(left, currency)}
              </td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}

export function PaymentTable({
  rows,
  currency,
  units,
  empty,
}: {
  rows: PaymentListItem[];
  currency: string;
  units: boolean;
  empty: string;
}) {
  if (rows.length === 0) return <Empty>{empty}</Empty>;
  return (
    <table className="table">
      <thead>
        <tr>
          <th scope="col">{t("Receipt")}</th>
          {units && <th scope="col">{t("Unit")}</th>}
          <th scope="col">{t("Paid by")}</th>
          <th scope="col">{t("Received")}</th>
          <th scope="col">{t("How")}</th>
          <th scope="col" className="amount">
            {t("Amount")}
          </th>
        </tr>
      </thead>
      <tbody>
        {rows.map((payment) => (
          <tr key={payment.id}>
            <td>
              <Link href={`/payments/${payment.id}`} className="link">
                {t("Receipt {number}", { number: payment.number })}
              </Link>{" "}
              {payment.status === "reversed" && <Badge>{t("Undone")}</Badge>}
            </td>
            {units && <td data-label={t("Unit")}>{payment.unit_code}</td>}
            <td data-label={t("Paid by")}>{payment.payer}</td>
            <td data-label={t("Received")}>{formatDay(payment.received_on)}</td>
            <td data-label={t("How")}>
              {methods[payment.method]}
              {payment.reference && (
                <span className="text-sm text-muted-foreground sm:block"> {payment.reference}</span>
              )}
            </td>
            <td data-label={t("Amount")} className="amount">
              {formatMoney(payment.amount_minor, currency)}
              {payment.left_minor > 0 && (
                <span className="text-sm text-muted-foreground sm:block">
                  {" "}
                  {t("{left_minor} paid ahead", {
                    left_minor: formatMoney(payment.left_minor, currency),
                  })}
                </span>
              )}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
