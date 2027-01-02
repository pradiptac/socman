import Link from "next/link";

import type { AccountGroup } from "@/lib/api/client";
import { accountName } from "@/lib/standard-names";

/** Accounts of one kind with their sum, as a part of a table with two columns. */
export function AccountGroupRows({
  title,
  total,
  group,
  extra = [],
  sum,
  amount,
  link,
}: {
  title: string;
  total: string;
  group: AccountGroup;
  extra?: [string, number][];
  /** When something else than accounts counts as well. */
  sum?: number;
  amount: (minor: number) => string;
  /** Where the entries behind an amount are, for those who can open them. */
  link?: (accountId: string) => string;
}) {
  return (
    <tbody>
      <tr>
        <th scope="colgroup" colSpan={2} className="pt-6 text-base! text-foreground!">
          {title}
        </th>
      </tr>
      {group.accounts.map((account) => (
        <tr key={account.id}>
          <td>
            {link ? (
              <Link href={link(account.id)} className="link">
                {accountName(account.name)}
              </Link>
            ) : (
              accountName(account.name)
            )}
          </td>
          <td className="amount">{amount(account.amount_minor)}</td>
        </tr>
      ))}
      {extra.map(([label, minor]) => (
        <tr key={label}>
          <td>{label}</td>
          <td className="amount">{amount(minor)}</td>
        </tr>
      ))}
      <tr className="font-semibold">
        <td>{total}</td>
        <td className="amount">{amount(sum ?? group.total_minor)}</td>
      </tr>
    </tbody>
  );
}
