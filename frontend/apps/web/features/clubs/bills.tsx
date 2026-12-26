"use client";

import Link from "next/link";
import { useDeferredValue, useState } from "react";

import { Badge, Empty, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { api, call, type Club, type ClubBillListItem } from "@/lib/api/client";
import { formatDay, formatMoney, today } from "@/lib/format";
import { t } from "@/lib/language";
import { usePages } from "@/lib/use-pages";

import { InClub } from "./frame";
import { billState } from "./words";

const filters = () =>
  [
    ["", t("All bills")],
    ["open", t("Not fully paid")],
    ["late", t("Late")],
    ["owed_back", t("To pay back")],
  ] as const;

export function ClubBills({ id }: { id: string }) {
  return <InClub id={id}>{(club) => <BillList club={club} />}</InClub>;
}

function BillList({ club }: { club: Club }) {
  const [typed, setTyped] = useState("");
  const [state, setState] = useState<ReturnType<typeof filters>[number][0]>("");
  const search = useDeferredValue(typed.trim());
  const bills = usePages(["club-bills", club.id, state, search], (cursor) =>
    call(
      api.GET("/clubs/{clubId}/bills", {
        params: {
          path: { clubId: club.id },
          query: { cursor, state: state || undefined, search: search || undefined },
        },
      }),
    ),
  );
  return (
    <>
      <PageHeader
        title={t("Bills")}
        intro={t("For memberships, bookings, events and the restaurant.")}
      />
      <div className="mb-4 flex flex-wrap gap-3">
        <input
          type="search"
          aria-label={t("Search bills")}
          placeholder={t("Name, or number of the bill")}
          className="control max-w-sm"
          value={typed}
          onChange={(event) => setTyped(event.target.value)}
        />
        <select
          aria-label={t("Which bills")}
          className="control max-w-48"
          value={state}
          onChange={(event) => setState(event.target.value as typeof state)}
        >
          {filters().map(([value, words]) => (
            <option key={value} value={value}>
              {words}
            </option>
          ))}
        </select>
      </div>
      <Loaded query={bills}>
        {(rows) => (
          <>
            <BillTable
              rows={rows}
              currency={club.currency}
              names
              empty={state || search ? t("No bill matches.") : t("There is no bill yet.")}
            />
            <LoadMore query={bills} words={t("Show earlier bills")} />
          </>
        )}
      </Loaded>
    </>
  );
}

/** `names` adds who pays, for a list that is about more than one member. */
export function BillTable({
  rows,
  currency,
  names = false,
  empty,
}: {
  rows: ClubBillListItem[];
  currency: string;
  names?: boolean;
  empty: string;
}) {
  if (rows.length === 0) {
    return (
      <Panel>
        <Empty>{empty}</Empty>
      </Panel>
    );
  }
  return (
    <Panel>
      <table className="table">
        <thead>
          <tr>
            <th scope="col">{t("Bill")}</th>
            {names && <th scope="col">{t("To")}</th>}
            <th scope="col">{t("Pay by")}</th>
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
            const [words, attention] = billState(bill, today());
            return (
              <tr key={bill.id}>
                <td>
                  <Link href={`/club-bills/${bill.id}`} className="link">
                    {t("Bill {number}", { number: bill.number })}
                  </Link>
                  <span className="block text-sm text-muted-foreground">{bill.title}</span>
                </td>
                {names && (
                  <td data-label={t("To")}>
                    {bill.bill_to}
                    {bill.member_number && (
                      <span className="text-sm text-muted-foreground sm:block">
                        {" "}
                        {t("Member {member_number}", { member_number: bill.member_number })}
                      </span>
                    )}
                  </td>
                )}
                <td data-label={t("Pay by")}>{formatDay(bill.due_on)}</td>
                <td data-label={t("Status")}>
                  <Badge attention={attention}>{words}</Badge>
                </td>
                <td data-label={t("Total")} className="amount">
                  {formatMoney(bill.total_minor, currency)}
                </td>
                <td data-label={t("Left to pay")} className="amount">
                  {formatMoney(bill.open_minor, currency)}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </Panel>
  );
}
