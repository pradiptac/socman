import type { ReactNode } from "react";

import { Badge, Button, Panel } from "@/components/ui";
import { t } from "@/lib/language";

/** A bill or receipt, laid out so that it can be printed as it is. */
export function Sheet({
  issuer,
  name,
  badge,
  facts,
  children,
}: {
  issuer: {
    name: string;
    address?: string;
    registration_number?: string | null;
    tax_number?: string | null;
  };
  name: string;
  badge?: [words: string, attention: boolean];
  facts: [string, ReactNode][];
  children: ReactNode;
}) {
  return (
    <Panel className="max-w-3xl p-6 sm:p-10 print:max-w-none print:border-0 print:p-0">
      <div className="mb-8 border-b-3 border-primary pb-5">
        <p className="text-xl font-semibold">{issuer.name}</p>
        {issuer.address && (
          <p className="text-sm whitespace-pre-line text-muted-foreground">{issuer.address}</p>
        )}
        <p className="text-sm text-muted-foreground">
          {[
            issuer.registration_number &&
              t("Registration number {registration_number}", {
                registration_number: issuer.registration_number,
              }),
            issuer.tax_number && t("Tax number {tax_number}", { tax_number: issuer.tax_number }),
          ]
            .filter(Boolean)
            .join(", ")}
        </p>
      </div>
      <div className="mb-6 flex flex-wrap items-center gap-x-4 gap-y-1">
        <h1>{name}</h1>
        {badge && <Badge attention={badge[1]}>{badge[0]}</Badge>}
      </div>
      <dl className="mb-8 grid grid-cols-[auto_1fr] gap-x-8 gap-y-1.5 [&_dt]:text-muted-foreground">
        {facts.map(([label, value]) => (
          <div key={label} className="contents">
            <dt>{label}</dt>
            <dd className="font-medium break-words">{value}</dd>
          </div>
        ))}
      </dl>
      {children}
    </Panel>
  );
}

/** What amounts come to, one below the other, with the sum that counts at the end. */
export function Amounts({ rows }: { rows: { label: ReactNode; amount: string; strong?: true }[] }) {
  return (
    <table className="w-full text-left">
      <thead className="sr-only">
        <tr>
          <th scope="col">{t("What for")}</th>
          <th scope="col">{t("Amount")}</th>
        </tr>
      </thead>
      <tbody>
        {rows.map((row, i) => (
          <tr
            key={i}
            className={
              row.strong ? "border-t-2 border-foreground font-semibold" : "border-t border-border"
            }
          >
            <td className="py-2.5 pr-4 align-top">{row.label}</td>
            <td className="amount py-2.5 align-top">{row.amount}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

export function PrintButton() {
  return <Button onClick={() => window.print()}>{t("Print or save as PDF")}</Button>;
}
