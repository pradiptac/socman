"use client";

import { Plus } from "lucide-react";
import Link from "next/link";
import { useDeferredValue, useState } from "react";

import { Done } from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  Loaded,
  LoadMore,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import type { Dues as DuesSummary, UnitBalance } from "@/lib/api/client";
import { formatDay, formatMoney } from "@/lib/format";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";

import { BillTable, PaymentTable } from "./bill-table";
import { useDues } from "./data";
import { InBook, Sums } from "./frame";
import { useBills, usePayments } from "./lists";
import { RecordPayment } from "./record-payment";

type Paying = { name: "pay"; unit?: { id: string; code: string } };

/** What all units owe, for the office. */
export function Dues() {
  const { may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<Paying>();
  const dues = useDues();
  const records = may("finance.payment.record");
  return (
    <InBook title="Dues">
      {(book) => (
        <>
          <PageHeader
            title="Dues"
            intro="What units still have to pay, and what they have paid ahead."
            action={
              <div className="flex flex-wrap items-center gap-x-5 gap-y-3">
                <Link href="/bills" className="link">
                  Find a bill
                </Link>
                {records && (
                  <Button variant="primary" onClick={() => show({ name: "pay" })}>
                    <Plus aria-hidden />
                    Record a payment
                  </Button>
                )}
              </div>
            }
          />
          <Done message={done} />
          <Loaded query={dues}>
            {(all) => (
              <>
                <DueSums dues={all} />
                <UnitsThatOwe
                  dues={all}
                  onPay={
                    records
                      ? (unit) =>
                          show({ name: "pay", unit: { id: unit.unit_id, code: unit.unit_code } })
                      : undefined
                  }
                />
              </>
            )}
          </Loaded>
          {open && <RecordPayment book={book} unit={open.unit} onClose={close} onDone={finish} />}
        </>
      )}
    </InBook>
  );
}

const DueSums = ({ dues }: { dues: DuesSummary }) => (
  <Sums
    currency={dues.currency}
    items={[
      ["To pay", dues.due_minor],
      ["Of this, late", dues.overdue_minor, true],
      ...(dues.credit_minor > 0 ? [["Paid ahead", dues.credit_minor] as [string, number]] : []),
    ]}
  />
);

function UnitsThatOwe({ dues, onPay }: { dues: DuesSummary; onPay?: (unit: UnitBalance) => void }) {
  const [typed, setTyped] = useState("");
  const [late, setLate] = useState(false);
  const wanted = useDeferredValue(typed.trim().toLowerCase());
  const rows = dues.units.filter(
    (unit) => unit.unit_code.toLowerCase().includes(wanted) && (!late || unit.overdue_minor > 0),
  );
  if (dues.units.length === 0) {
    return (
      <Panel>
        <Empty>No unit owes anything, and nobody has paid ahead.</Empty>
      </Panel>
    );
  }
  return (
    <>
      <div className="mb-4 flex flex-wrap items-center gap-x-6 gap-y-3">
        <input
          type="search"
          aria-label="Search units"
          placeholder="Unit number"
          className="control max-w-56"
          value={typed}
          onChange={(event) => setTyped(event.target.value)}
        />
        <label className="flex min-h-11 items-center gap-2">
          <input
            type="checkbox"
            className="size-5"
            checked={late}
            onChange={(event) => setLate(event.target.checked)}
          />
          Only those that are late
        </label>
      </div>
      <Panel>
        {rows.length === 0 ? (
          <Empty>No unit matches.</Empty>
        ) : (
          <table className="table">
            <thead>
              <tr>
                <th scope="col">Unit</th>
                <th scope="col">Oldest bill due</th>
                <th scope="col" className="amount">
                  To pay
                </th>
                <th scope="col" className="amount">
                  Of this, late
                </th>
                <th scope="col" className="amount">
                  Paid ahead
                </th>
                {onPay && (
                  <th scope="col">
                    <span className="sr-only">Record a payment</span>
                  </th>
                )}
              </tr>
            </thead>
            <tbody>
              {rows.map((unit) => (
                <tr key={unit.unit_id}>
                  <td>
                    <Link href={`/dues/${unit.unit_id}`} className="link">
                      {unit.unit_code}
                    </Link>
                  </td>
                  <td data-label="Oldest bill due">
                    {unit.oldest_due_on ? formatDay(unit.oldest_due_on) : "None"}
                  </td>
                  <td data-label="To pay" className="amount">
                    {formatMoney(unit.due_minor, dues.currency)}
                  </td>
                  <td data-label="Of this, late" className="amount">
                    {unit.overdue_minor > 0 ? (
                      <Badge attention>{formatMoney(unit.overdue_minor, dues.currency)}</Badge>
                    ) : (
                      formatMoney(0, dues.currency)
                    )}
                  </td>
                  <td data-label="Paid ahead" className="amount">
                    {formatMoney(unit.credit_minor, dues.currency)}
                  </td>
                  {onPay && (
                    <td className="sm:text-right">
                      <Button variant="quiet" onClick={() => onPay(unit)}>
                        Record a payment<span className="sr-only"> for {unit.unit_code}</span>
                      </Button>
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Panel>
    </>
  );
}

/** One unit, for the office. */
export function UnitAccount({ id }: { id: string }) {
  const { may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<Paying>();
  const dues = useDues({ unit_id: id });
  return (
    <InBook title="Dues of a unit">
      {(book) => (
        <>
          <Loaded query={dues}>
            {(all) => {
              const unit = all.units[0];
              if (!unit) {
                return (
                  <PageHeader
                    title="Dues of a unit"
                    intro="This unit does not exist or you cannot see it."
                  />
                );
              }
              return (
                <>
                  <PageHeader
                    title={`Dues of ${unit.unit_code}`}
                    action={
                      may("finance.payment.record") && (
                        <Button
                          variant="primary"
                          onClick={() => show({ name: "pay", unit: { id, code: unit.unit_code } })}
                        >
                          Record a payment
                        </Button>
                      )
                    }
                  />
                  <Done message={done} />
                  <DueSums dues={all} />
                </>
              );
            }}
          </Loaded>
          <History bookId={book.id} currency={book.currency} filter={{ unit_id: id }} />
          {open && <RecordPayment book={book} unit={open.unit} onClose={close} onDone={finish} />}
        </>
      )}
    </InBook>
  );
}

function History({
  bookId,
  currency,
  units = false,
  filter,
}: {
  bookId: string;
  currency: string;
  units?: boolean;
  filter: { unit_id?: string; mine?: true };
}) {
  const bills = useBills(bookId, filter);
  const payments = usePayments(bookId, filter);
  return (
    <div className="space-y-10">
      <Section title="Bills">
        <Loaded query={bills}>
          {(rows) => (
            <Panel>
              <BillTable
                rows={rows}
                currency={currency}
                units={units}
                empty="There are no bills yet."
              />
              <LoadMore query={bills} words="Show earlier bills" />
            </Panel>
          )}
        </Loaded>
      </Section>
      <Section title="Payments">
        <Loaded query={payments}>
          {(rows) => (
            <Panel>
              <PaymentTable
                rows={rows}
                currency={currency}
                units={units}
                empty="No payment is recorded yet."
              />
              <LoadMore query={payments} words="Show earlier payments" />
            </Panel>
          )}
        </Loaded>
      </Section>
    </div>
  );
}

/** For an owner: only their own units, also when they work in the office. */
export function MyBills() {
  const dues = useDues({ mine: true });
  return (
    <Loaded query={dues}>
      {(mine) => {
        if (mine.units.length === 0 || !mine.book_id) {
          return (
            <PageHeader
              title="Your bills"
              intro={
                mine.book_id
                  ? "Bills go to the owners of a unit. You are not recorded as an owner here, so there are none for you."
                  : "This society does not send its bills through CommunityOS yet."
              }
            />
          );
        }
        const units = mine.units.map((unit) => unit.unit_code).join(", ");
        return (
          <>
            <PageHeader title="Your bills" intro={`For ${units}.`} />
            <DueSums dues={mine} />
            {mine.due_minor > 0 && mine.payment_details && (
              <Panel className="mb-10 px-5 py-4">
                <h2 className="mb-1 text-lg">How to pay</h2>
                <Prose>{mine.payment_details}</Prose>
                <p className="mt-2 text-sm text-muted-foreground">
                  The office records your payment when it arrives. It settles the oldest bill first,
                  unless you name another.
                </p>
              </Panel>
            )}
            <History
              bookId={mine.book_id}
              currency={mine.currency}
              units={mine.units.length > 1}
              filter={{ mine: true }}
            />
          </>
        );
      }}
    </Loaded>
  );
}
