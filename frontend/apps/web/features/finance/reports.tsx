"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useId } from "react";

import { Badge, Empty, Loaded, Notice, PageHeader, Panel } from "@/components/ui";
import { api, call, type AccountGroup, type Book } from "@/lib/api/client";
import { formatDay, formatMoney, today } from "@/lib/format";

import { useBooks, yearOf } from "./data";
import { InBook } from "./frame";
import { PrintButton } from "./sheet";
import { usualSide } from "./words";

const kinds = {
  result: "Income and expenses",
  position: "What it owns and owes",
  balances: "Balances of all accounts",
} as const;
type Kind = keyof typeof kinds;

/** The days of a report stay in the address, so that a link shows the same and going back keeps them. */
function useDays(book: Book) {
  const router = useRouter();
  const path = usePathname();
  const query = useSearchParams();
  const year = yearOf(book)!;
  const now = today();
  const days = {
    from: query.get("from") || year.starts_on,
    until: query.get("until") || (now < year.ends_on ? now : year.ends_on),
  };
  const set = (change: Record<string, string>) => {
    const next = new URLSearchParams(query);
    for (const [name, value] of Object.entries(change)) next.set(name, value);
    router.replace(`${path}?${next}`, { scroll: false });
  };
  return { ...days, kind: (query.get("report") ?? "result") as Kind, set };
}

function Days({
  from,
  until,
  set,
  single = false,
}: ReturnType<typeof useDays> & { single?: boolean }) {
  const id = useId();
  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
      {!single && (
        <span className="flex items-center gap-2">
          <label htmlFor={`${id}-from`}>From</label>
          <input
            id={`${id}-from`}
            type="date"
            className="control w-auto"
            value={from}
            onChange={(event) => event.target.value && set({ from: event.target.value })}
          />
        </span>
      )}
      <span className="flex items-center gap-2">
        <label htmlFor={`${id}-until`}>{single ? "On" : "until"}</label>
        <input
          id={`${id}-until`}
          type="date"
          className="control w-auto"
          value={until}
          onChange={(event) => event.target.value && set({ until: event.target.value })}
        />
      </span>
    </div>
  );
}

export function Reports() {
  return <InBook title="Reports">{(book) => <ReportScreen book={book} />}</InBook>;
}

function ReportScreen({ book }: { book: Book }) {
  const { can } = useBooks();
  const days = useDays(book);
  const { from, until, set } = days;
  const kind = days.kind in kinds ? days.kind : "result";
  const span =
    kind === "position" ? `On ${formatDay(until)}` : `${formatDay(from)} to ${formatDay(until)}`;
  return (
    <>
      <div className="print:hidden">
        <PageHeader
          title="Reports"
          intro="Worked out from the posted entries each time you look."
          action={
            <div className="flex flex-wrap items-center gap-x-5 gap-y-3">
              {can("finance.report.export") && (
                <a
                  href={`/api/v1/books/${book.id}/export?from=${from}&until=${until}`}
                  download
                  className="link"
                >
                  Download all entries for a spreadsheet
                </a>
              )}
              <PrintButton />
            </div>
          }
        />
        <div className="mb-6 flex flex-wrap items-center gap-x-6 gap-y-3">
          <select
            aria-label="Report"
            className="control w-auto"
            value={kind}
            onChange={(event) => set({ report: event.target.value })}
          >
            {Object.entries(kinds).map(([value, words]) => (
              <option key={value} value={value}>
                {words}
              </option>
            ))}
          </select>
          <Days {...days} single={kind === "position"} />
        </div>
      </div>
      <h2 className="mb-1 text-2xl">{kinds[kind]}</h2>
      <p className="mb-4 text-muted">
        {book.of_society
          ? `${book.name}, part of ${book.legal_entity.name}`
          : book.legal_entity.name}
        . {span}, amounts in {book.currency}.
      </p>
      {kind === "result" && <Result book={book} from={from} until={until} />}
      {kind === "position" && <Position book={book} until={until} />}
      {kind === "balances" && <Balances book={book} from={from} until={until} />}
    </>
  );
}

const plain = (book: Book) => (minor: number) => formatMoney(minor, book.currency, false);

/** A link to what is behind an amount, for the same days. */
const behind = (accountId: string, from: string, until: string) =>
  `/reports/${accountId}?from=${from}&until=${until}`;

function Group({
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
  link: (accountId: string) => string;
}) {
  return (
    <>
      <tbody>
        <tr>
          <th scope="colgroup" colSpan={2} className="pt-6 text-base! text-ink!">
            {title}
          </th>
        </tr>
        {group.accounts.map((account) => (
          <tr key={account.id}>
            <td>
              <Link href={link(account.id)} className="link">
                {account.name}
              </Link>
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
    </>
  );
}

function Result({ book, from, until }: { book: Book; from: string; until: string }) {
  const query = useQuery({
    queryKey: ["result", book.id, from, until],
    placeholderData: (previous) => previous,
    queryFn: async () =>
      (
        await call(
          api.GET("/books/{bookId}/profit-and-loss", {
            params: { path: { bookId: book.id }, query: { from, until } },
          }),
        )
      ).data,
  });
  const amount = plain(book);
  const link = (id: string) => behind(id, from, until);
  return (
    <Loaded query={query}>
      {(report) => (
        <Panel className="max-w-3xl">
          <table className="table statement">
            <Group
              title="Income"
              total="Total income"
              group={report.income}
              amount={amount}
              link={link}
            />
            <Group
              title="Expenses"
              total="Total expenses"
              group={report.expenses}
              amount={amount}
              link={link}
            />
            <tfoot>
              <tr>
                <td>{report.surplus_minor < 0 ? "Shortfall" : "Surplus"}</td>
                <td className="amount">{amount(report.surplus_minor)}</td>
              </tr>
            </tfoot>
          </table>
        </Panel>
      )}
    </Loaded>
  );
}

function Position({ book, until }: { book: Book; until: string }) {
  const query = useQuery({
    queryKey: ["position", book.id, until],
    placeholderData: (previous) => previous,
    queryFn: async () =>
      (
        await call(
          api.GET("/books/{bookId}/balance-sheet", {
            params: { path: { bookId: book.id }, query: { until } },
          }),
        )
      ).data,
  });
  const amount = plain(book);
  const from = yearOf(book, until)!.starts_on;
  const link = (id: string) => behind(id, from, until);
  return (
    <Loaded query={query}>
      {(report) => (
        <Panel className="max-w-3xl">
          <table className="table statement">
            <Group
              title="What it owns and is owed"
              total="Total"
              group={report.assets}
              amount={amount}
              link={link}
            />
            <Group
              title="What it owes"
              total="Total owed"
              group={report.liabilities}
              amount={amount}
              link={link}
            />
            <Group
              title="Funds"
              total="Total funds"
              group={report.equity}
              extra={[
                ["Surplus of earlier years", report.earlier_surplus_minor],
                ["Surplus of this year so far", report.surplus_of_year_minor],
              ]}
              sum={report.owed_and_equity_minor - report.liabilities.total_minor}
              amount={amount}
              link={link}
            />
            <tfoot>
              <tr>
                <td>Owed and funds together</td>
                <td className="amount">{amount(report.owed_and_equity_minor)}</td>
              </tr>
            </tfoot>
          </table>
          {report.assets_minor !== report.owed_and_equity_minor && (
            <Notice tone="error">The two sides differ. Report this to CommunityOS.</Notice>
          )}
        </Panel>
      )}
    </Loaded>
  );
}

function Balances({ book, from, until }: { book: Book; from: string; until: string }) {
  const query = useQuery({
    queryKey: ["balances", book.id, from, until],
    placeholderData: (previous) => previous,
    queryFn: async () =>
      (
        await call(
          api.GET("/books/{bookId}/trial-balance", {
            params: { path: { bookId: book.id }, query: { from, until } },
          }),
        )
      ).data,
  });
  const amount = plain(book);
  /** Balances stand on the side on which they are. */
  const side = (minor: number) =>
    minor === 0 ? amount(0) : `${amount(Math.abs(minor))} ${minor > 0 ? "Dr" : "Cr"}`;
  return (
    <Loaded query={query}>
      {(report) => (
        <Panel>
          <table className="table">
            <thead>
              <tr>
                <th scope="col">Account</th>
                <th scope="col" className="amount">
                  Before
                </th>
                <th scope="col" className="amount">
                  Debits
                </th>
                <th scope="col" className="amount">
                  Credits
                </th>
                <th scope="col" className="amount">
                  At the end
                </th>
              </tr>
            </thead>
            <tbody>
              {report.accounts.map((account) => (
                <tr key={account.id}>
                  <td>
                    <Link href={behind(account.id, from, until)} className="link">
                      {account.code} {account.name}
                    </Link>
                  </td>
                  <td data-label="Before" className="amount">
                    {side(account.before_minor)}
                  </td>
                  <td data-label="Debits" className="amount">
                    {amount(account.debit_minor)}
                  </td>
                  <td data-label="Credits" className="amount">
                    {amount(account.credit_minor)}
                  </td>
                  <td data-label="At the end" className="amount">
                    {side(account.after_minor)}
                  </td>
                </tr>
              ))}
            </tbody>
            <tfoot>
              <tr>
                <td colSpan={2}>Total</td>
                <td data-label="Debits" className="amount">
                  {amount(report.debit_minor)}
                </td>
                <td data-label="Credits" className="amount">
                  {amount(report.credit_minor)}
                </td>
                <td />
              </tr>
            </tfoot>
          </table>
          <p className="border-t border-line px-4 py-3 text-sm text-muted">
            Dr stands for more debits than credits, Cr for the opposite.
          </p>
        </Panel>
      )}
    </Loaded>
  );
}

/** Everything that was posted to one account. */
export function AccountLedger({ id }: { id: string }) {
  return <InBook title="Account">{(book) => <LedgerScreen book={book} id={id} />}</InBook>;
}

function LedgerScreen({ book, id }: { book: Book; id: string }) {
  const { can } = useBooks();
  const days = useDays(book);
  const { from, until } = days;
  const query = useQuery({
    queryKey: ["ledger", id, from, until],
    placeholderData: (previous) => previous,
    queryFn: async () =>
      (
        await call(
          api.GET("/accounts/{accountId}/ledger", {
            params: { path: { accountId: id }, query: { from, until } },
          }),
        )
      ).data,
  });
  const amount = plain(book);
  const opens = can("finance.journal.view");
  return (
    <Loaded query={query}>
      {({ account, before_minor, after_minor, lines }) => {
        const balance = (minor: number) => amount(usualSide(account.type, minor));
        return (
          <>
            <PageHeader
              title={account.name}
              intro={`Account ${account.code}, amounts in ${book.currency}.`}
              action={
                <span className="print:hidden">
                  <PrintButton />
                </span>
              }
            />
            <div className="mb-4">
              <Days {...days} />
            </div>
            {account.status === "closed" && <Badge>Closed</Badge>}
            <Panel>
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">Date</th>
                    <th scope="col">Entry</th>
                    <th scope="col" className="amount">
                      Debit
                    </th>
                    <th scope="col" className="amount">
                      Credit
                    </th>
                    <th scope="col" className="amount">
                      Balance
                    </th>
                  </tr>
                </thead>
                <tbody>
                  <tr>
                    <td>{formatDay(from)}</td>
                    <td colSpan={3}>Balance before</td>
                    <td data-label="Balance" className="amount">
                      {balance(before_minor)}
                    </td>
                  </tr>
                  {lines.map((line, i) => (
                    <tr key={i}>
                      <td className="whitespace-nowrap">{formatDay(line.posted_on)}</td>
                      <td>
                        {opens ? (
                          <Link href={`/entries/${line.journal_id}`} className="link">
                            {line.number}. {line.narration}
                          </Link>
                        ) : (
                          `${line.number}. ${line.narration}`
                        )}
                        {(line.unit_code || line.note) && (
                          <p className="text-sm text-muted">
                            {[line.unit_code, line.note].filter(Boolean).join(", ")}
                          </p>
                        )}
                      </td>
                      <td data-label={line.debit_minor ? "Debit" : undefined} className="amount">
                        {line.debit_minor ? amount(line.debit_minor) : ""}
                      </td>
                      <td data-label={line.credit_minor ? "Credit" : undefined} className="amount">
                        {line.credit_minor ? amount(line.credit_minor) : ""}
                      </td>
                      <td data-label="Balance" className="amount">
                        {balance(line.balance_minor)}
                      </td>
                    </tr>
                  ))}
                </tbody>
                <tfoot>
                  <tr>
                    <td>{formatDay(until)}</td>
                    <td colSpan={3}>Balance at the end</td>
                    <td data-label="Balance" className="amount">
                      {balance(after_minor)}
                    </td>
                  </tr>
                </tfoot>
              </table>
              {lines.length === 0 && <Empty>Nothing was posted in this time.</Empty>}
            </Panel>
          </>
        );
      }}
    </Loaded>
  );
}
