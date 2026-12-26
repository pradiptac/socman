"use client";

import Link from "next/link";
import { useDeferredValue, useState } from "react";

import { Badge, Empty, Loaded, LoadMore, PageHeader, Panel } from "@/components/ui";
import { api, call, type Club, type ClubBillListItem } from "@/lib/api/client";
import { formatDay, formatMoney, today } from "@/lib/format";
import { usePages } from "@/lib/use-pages";

import { InClub } from "./frame";
import { billState } from "./words";

const filters = [
  ["", "All bills"],
  ["open", "Not fully paid"],
  ["late", "Late"],
  ["owed_back", "To pay back"],
] as const;

export function ClubBills({ id }: { id: string }) {
  return <InClub id={id}>{(club) => <BillList club={club} />}</InClub>;
}

function BillList({ club }: { club: Club }) {
  const [typed, setTyped] = useState("");
  const [state, setState] = useState<(typeof filters)[number][0]>("");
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
      <PageHeader title="Bills" intro="For memberships, bookings, events and the restaurant." />
      <div className="mb-4 flex flex-wrap gap-3">
        <input
          type="search"
          aria-label="Search bills"
          placeholder="Name, or number of the bill"
          className="control max-w-sm"
          value={typed}
          onChange={(event) => setTyped(event.target.value)}
        />
        <select
          aria-label="Which bills"
          className="control max-w-48"
          value={state}
          onChange={(event) => setState(event.target.value as typeof state)}
        >
          {filters.map(([value, words]) => (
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
              empty={state || search ? "No bill matches." : "There is no bill yet."}
            />
            <LoadMore query={bills} words="Show earlier bills" />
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
            <th scope="col">Bill</th>
            {names && <th scope="col">To</th>}
            <th scope="col">Pay by</th>
            <th scope="col">Status</th>
            <th scope="col" className="amount">
              Total
            </th>
            <th scope="col" className="amount">
              Left to pay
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
                    Bill {bill.number}
                  </Link>
                  <span className="block text-sm text-muted-foreground">{bill.title}</span>
                </td>
                {names && (
                  <td data-label="To">
                    {bill.bill_to}
                    {bill.member_number && (
                      <span className="text-sm text-muted-foreground sm:block">
                        {" "}
                        Member {bill.member_number}
                      </span>
                    )}
                  </td>
                )}
                <td data-label="Pay by">{formatDay(bill.due_on)}</td>
                <td data-label="Status">
                  <Badge attention={attention}>{words}</Badge>
                </td>
                <td data-label="Total" className="amount">
                  {formatMoney(bill.total_minor, currency)}
                </td>
                <td data-label="Left to pay" className="amount">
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
