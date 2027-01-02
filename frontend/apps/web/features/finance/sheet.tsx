import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";

import { SocietyLogo } from "@/components/society-logo";
import { Badge, Button, Panel } from "@/components/ui";
import { api, call, type BillLook } from "@/lib/api/client";
import { canPrint, print } from "@/lib/app";
import { t } from "@/lib/language";
import { useCurrent } from "@/lib/session";

/** The logo that a society puts on its bills. The bill is right without it, so a failure stays silent. */
export function Logo({ bookId }: { bookId: string }) {
  const logo = useQuery({
    queryKey: ["bill-logo", bookId],
    queryFn: async () =>
      (await call(api.GET("/books/{bookId}/logo", { params: { path: { bookId } } }))).data,
    // A link works for a minute, and is used at once.
    staleTime: Infinity,
    gcTime: 0,
    retry: 3,
    retryDelay: 1500, // A new file is checked for viruses first.
  });
  if (!logo.data) return null;
  // The address is private and works for a minute, so no server resizes it on the way.
  // eslint-disable-next-line @next/next/no-img-element
  return <img src={logo.data.url} alt="" className="max-h-20 max-w-48 object-contain" />;
}

/** Bills and receipts without a logo of their own have that of the society. */
function OfSociety() {
  const { society_id, logo_id } = useCurrent().me.context;
  return (
    <SocietyLogo
      society={{ id: society_id, logo_id }}
      className="max-h-20 max-w-48 object-contain"
    />
  );
}

/** A bill or receipt, laid out so that it can be printed as it is. */
export function Sheet({
  issuer,
  name,
  badge,
  facts,
  logo,
  look,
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
  /** Whose logo stands on it. A page without signing in shows none. */
  logo?: { bookId: string; of: "book" | "society" | "none" };
  look?: BillLook;
  children: ReactNode;
}) {
  return (
    <Panel className="max-w-3xl p-6 sm:p-10 print:max-w-none print:border-0 print:p-0">
      <div className="mb-5 flex flex-wrap items-start justify-between gap-x-8 gap-y-4">
        <div>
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
        {logo?.of === "book" && <Logo bookId={logo.bookId} />}
        {logo?.of === "society" && <OfSociety />}
      </div>
      {/* A drawing, because the security policy refuses a style that names a colour. */}
      <svg aria-hidden className="mb-8 h-[3px] w-full text-primary">
        <rect width="100%" height="100%" fill={look?.colour ?? "currentColor"} />
      </svg>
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
      {look?.footer && (
        <p className="mt-10 border-t border-border pt-4 text-sm break-words whitespace-pre-line text-muted-foreground">
          {look.footer}
        </p>
      )}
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
  return canPrint() && <Button onClick={print}>{t("Print or save as PDF")}</Button>;
}
