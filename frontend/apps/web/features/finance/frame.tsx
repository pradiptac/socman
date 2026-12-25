"use client";

import Link from "next/link";
import type { ReactNode } from "react";

import { Tabs } from "@/components/tabs";
import { Loaded, PageHeader } from "@/components/ui";
import { type Book } from "@/lib/api/client";
import { formatMoney } from "@/lib/format";
import { financeScreens } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";

import { useBook } from "./data";

export function AccountsTabs() {
  const { me } = useCurrent();
  return <Tabs label="Accounts" screens={financeScreens(me)} />;
}

/** A screen of the accounts. Without books there is nothing on any of them yet. */
export function InBook({
  title,
  children,
}: {
  title: string;
  children: (book: Book) => ReactNode;
}) {
  const { may } = useCurrent();
  const book = useBook();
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
                intro="The books of this society are not open yet, so there is nothing here."
              />
              <Link href="/book-settings" className="link">
                {may("finance.book.manage") ? "Open the books" : "See what is missing"}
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
    <dl className="mb-6 flex flex-wrap items-end gap-x-12 gap-y-4">
      {items.map(([label, minor, attention], i) => (
        <div key={label}>
          <dt className="text-muted">{label}</dt>
          <dd
            className={`font-semibold tabular-nums [font-stretch:82%] ${i === 0 ? "text-4xl" : "text-2xl"} ${attention && minor > 0 ? "text-danger" : ""}`}
          >
            {formatMoney(minor, currency)}
          </dd>
        </div>
      ))}
    </dl>
  );
}
