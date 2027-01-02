"use client";

import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";

import { Days } from "@/components/days";
import { Badge, Empty, Loaded, Notice, PageHeader, Panel } from "@/components/ui";
import { FileLink } from "@/components/file-link";
import { api, call, type AccountGroup, type Book } from "@/lib/api/client";
import { formatDay, formatMoney, today } from "@/lib/format";
import { t } from "@/lib/language";

import { useBooks, yearOf } from "./data";
import { InBook } from "./frame";
import { PrintButton } from "./sheet";
import { usualSide } from "./words";

const kinds = {
  get result() {
    return t("Income and expenses");
  },
  get position() {
    return t("What it owns and owes");
  },
  get balances() {
    return t("Balances of all accounts");
  },
} as const;
type Kind = keyof typeof kinds;

/** The days of a statement stay in the address, so that a link shows the same and going back keeps them. */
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
  const set = (change: { from?: string; until?: string; report?: string }) => {
    const next = new URLSearchParams(query);
    for (const [name, value] of Object.entries(change)) next.set(name, value);
    router.replace(`${path}?${next}`, { scroll: false });
  };
  return { ...days, kind: (query.get("report") ?? "result") as Kind, set };
}

export function Statements() {
  return <InBook title={t("Statements")}>{(book) => <StatementScreen book={book} />}</InBook>;
}

function StatementScreen({ book }: { book: Book }) {
  const { can } = useBooks();
  const days = useDays(book);
  const { from, until, set } = days;
  const kind = days.kind in kinds ? days.kind : "result";
  const span =
    kind === "position"
      ? t("On {until}", { until: formatDay(until) })
      : t("{from} to {until}", { from: formatDay(from), until: formatDay(until) });
  return (
    <>
      <div className="print:hidden">
        <PageHeader
          title={t("Statements")}
          intro={t("Worked out from the posted entries each time you look.")}
          action={
            <div className="flex flex-wrap items-center gap-x-5 gap-y-3">
              {can("finance.report.export") && (
                <FileLink href={`/api/v1/books/${book.id}/export?from=${from}&until=${until}`}>
                  {t("Download all entries for a spreadsheet")}
                </FileLink>
              )}
              {can("finance.report.export") && (
                <FileLink href={`/api/v1/books/${book.id}/tally?from=${from}&until=${until}`}>
                  {t("Download them for Tally")}
                </FileLink>
              )}
              <PrintButton />
            </div>
          }
        />
        <div className="mb-6 flex flex-wrap items-center gap-x-6 gap-y-3">
          <select
            aria-label={t("Statement")}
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
      <p className="mb-4 text-muted-foreground">
        {t("{value}. {span}, amounts in {currency}.", {
          value: book.of_society
            ? t("{name}, part of {name2}", { name: book.name, name2: book.legal_entity.name })
            : book.legal_entity.name,
          span,
          currency: book.currency,
        })}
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
  `/statements/${accountId}?from=${from}&until=${until}`;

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
          <th scope="colgroup" colSpan={2} className="pt-6 text-base! text-foreground!">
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
              title={t("Income")}
              total={t("Total income")}
              group={report.income}
              amount={amount}
              link={link}
            />
            <Group
              title={t("Expenses")}
              total={t("Total expenses")}
              group={report.expenses}
              amount={amount}
              link={link}
            />
            <tfoot>
              <tr>
                <td>{report.surplus_minor < 0 ? t("Shortfall") : t("Surplus")}</td>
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
              title={t("What it owns and is owed")}
              total={t("Total")}
              group={report.assets}
              amount={amount}
              link={link}
            />
            <Group
              title={t("What it owes")}
              total={t("Total owed")}
              group={report.liabilities}
              amount={amount}
              link={link}
            />
            <Group
              title={t("Funds")}
              total={t("Total funds")}
              group={report.equity}
              extra={[
                [t("Surplus of earlier years"), report.earlier_surplus_minor],
                [t("Surplus of this year so far"), report.surplus_of_year_minor],
              ]}
              sum={report.owed_and_equity_minor - report.liabilities.total_minor}
              amount={amount}
              link={link}
            />
            <tfoot>
              <tr>
                <td>{t("Owed and funds together")}</td>
                <td className="amount">{amount(report.owed_and_equity_minor)}</td>
              </tr>
            </tfoot>
          </table>
          {report.assets_minor !== report.owed_and_equity_minor && (
            <Notice tone="error">{t("The two sides differ. Report this to CommunityOS.")}</Notice>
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
    minor === 0 ? amount(0) : `${amount(Math.abs(minor))} ${minor > 0 ? t("Dr") : t("Cr")}`;
  return (
    <Loaded query={query}>
      {(report) => (
        <Panel>
          <table className="table">
            <thead>
              <tr>
                <th scope="col">{t("Account")}</th>
                <th scope="col" className="amount">
                  {t("Before")}
                </th>
                <th scope="col" className="amount">
                  {t("Debits")}
                </th>
                <th scope="col" className="amount">
                  {t("Credits")}
                </th>
                <th scope="col" className="amount">
                  {t("At the end")}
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
                  <td data-label={t("Before")} className="amount">
                    {side(account.before_minor)}
                  </td>
                  <td data-label={t("Debits")} className="amount">
                    {amount(account.debit_minor)}
                  </td>
                  <td data-label={t("Credits")} className="amount">
                    {amount(account.credit_minor)}
                  </td>
                  <td data-label={t("At the end")} className="amount">
                    {side(account.after_minor)}
                  </td>
                </tr>
              ))}
            </tbody>
            <tfoot>
              <tr>
                <td colSpan={2}>{t("Total")}</td>
                <td data-label={t("Debits")} className="amount">
                  {amount(report.debit_minor)}
                </td>
                <td data-label={t("Credits")} className="amount">
                  {amount(report.credit_minor)}
                </td>
                <td />
              </tr>
            </tfoot>
          </table>
          <p className="border-t border-border px-4 py-3 text-sm text-muted-foreground">
            {t("Dr stands for more debits than credits, Cr for the opposite.")}
          </p>
        </Panel>
      )}
    </Loaded>
  );
}

/** Everything that was posted to one account. */
export function AccountLedger({ id }: { id: string }) {
  return <InBook title={t("Account")}>{(book) => <LedgerScreen book={book} id={id} />}</InBook>;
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
              intro={t("Account {code}, amounts in {currency}.", {
                code: account.code,
                currency: book.currency,
              })}
              action={
                <span className="print:hidden">
                  <PrintButton />
                </span>
              }
            />
            <div className="mb-4">
              <Days {...days} />
            </div>
            {account.status === "closed" && <Badge>{t("Closed")}</Badge>}
            <Panel>
              <table className="table">
                <thead>
                  <tr>
                    <th scope="col">{t("Date")}</th>
                    <th scope="col">{t("Entry")}</th>
                    <th scope="col" className="amount">
                      {t("Debit")}
                    </th>
                    <th scope="col" className="amount">
                      {t("Credit")}
                    </th>
                    <th scope="col" className="amount">
                      {t("Balance")}
                    </th>
                  </tr>
                </thead>
                <tbody>
                  <tr>
                    <td>{formatDay(from)}</td>
                    <td colSpan={3}>{t("Balance before")}</td>
                    <td data-label={t("Balance")} className="amount">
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
                          <p className="text-sm text-muted-foreground">
                            {[line.unit_code, line.note].filter(Boolean).join(", ")}
                          </p>
                        )}
                      </td>
                      <td data-label={line.debit_minor ? t("Debit") : undefined} className="amount">
                        {line.debit_minor ? amount(line.debit_minor) : ""}
                      </td>
                      <td
                        data-label={line.credit_minor ? t("Credit") : undefined}
                        className="amount"
                      >
                        {line.credit_minor ? amount(line.credit_minor) : ""}
                      </td>
                      <td data-label={t("Balance")} className="amount">
                        {balance(line.balance_minor)}
                      </td>
                    </tr>
                  ))}
                </tbody>
                <tfoot>
                  <tr>
                    <td>{formatDay(until)}</td>
                    <td colSpan={3}>{t("Balance at the end")}</td>
                    <td data-label={t("Balance")} className="amount">
                      {balance(after_minor)}
                    </td>
                  </tr>
                </tfoot>
              </table>
              {lines.length === 0 && <Empty>{t("Nothing was posted in this time.")}</Empty>}
            </Panel>
          </>
        );
      }}
    </Loaded>
  );
}
