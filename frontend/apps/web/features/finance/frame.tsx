"use client";

import Link from "next/link";
import type { ReactNode } from "react";

import { CountUp } from "@/components/count-up";
import { Figures } from "@/components/figures";
import { Tabs } from "@/components/tabs";
import { Loaded, PageHeader } from "@/components/ui";
import type { Book } from "@/lib/api/client";
import { formatMoney } from "@/lib/format";
import { t, tx } from "@/lib/language";
import { financeScreens } from "@/lib/navigation";

import { chooseBooks, useBooks } from "./data";

/** The screens of the accounts, and whose they are for those who work with the books of a club. */
export function AccountsTabs({ bookId }: { bookId?: string }) {
  const { can, club, owners, me, societyId } = useBooks(bookId);
  return (
    <>
      {owners.length > 1 && !bookId ? (
        <label className="mb-3 flex flex-wrap items-center gap-x-3 print:hidden">
          {t("Accounts of")}
          <select
            className="control w-auto max-w-full font-semibold"
            value={club?.id ?? "society"}
            onChange={(event) => chooseBooks(societyId, event.target.value)}
          >
            {owners.map((owner) => (
              <option key={owner?.id ?? "society"} value={owner?.id ?? "society"}>
                {owner?.name ?? me.context.society_name}
              </option>
            ))}
          </select>
        </label>
      ) : (
        club && (
          <p className="mb-3 print:hidden">
            {tx(
              "Accounts of <1>{name}</1>",
              { name: club.name },
              {
                1: (inner) => (
                  <Link href={`/clubs/${club.id}`} className="link">
                    {inner}
                  </Link>
                ),
              },
            )}
          </p>
        )
      )}
      <Tabs label={t("Accounts")} screens={financeScreens(can, !!club)} />
    </>
  );
}

/** A screen of the accounts. Without books there is nothing on any of them yet. */
export function InBook({
  title,
  children,
}: {
  title: string;
  children: (book: Book) => ReactNode;
}) {
  const { may, book, place } = useBooks();
  return (
    <>
      <AccountsTabs />
      <Loaded query={book}>
        {(found) =>
          found ? (
            children(found)
          ) : (
            <>
              <PageHeader
                title={title}
                intro={t("The books of this {place} are not open yet, so there is nothing here.", {
                  place,
                })}
              />
              <Link href="/book-settings" className="link">
                {may("finance.book.manage") ? t("Open the books") : t("See what is missing")}
              </Link>
            </>
          )
        }
      </Loaded>
    </>
  );
}

/** One amount that a screen is about, with its smaller companions beside it. */
export function Sums({
  currency,
  items,
}: {
  currency: string;
  items: [label: string, minor: number, attention?: boolean][];
}) {
  return (
    <Figures
      items={items.map(([label, minor, attention]) => ({
        label,
        value: <CountUp value={minor} format={(shown) => formatMoney(shown, currency)} />,
        attention: attention && minor > 0,
      }))}
    />
  );
}
