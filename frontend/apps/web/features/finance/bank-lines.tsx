"use client";

import { Plus } from "lucide-react";
import { useMutation, useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";

import { FileDialog } from "@/components/file-dialog";
import { ActionDialog, Done, ReasonDialog } from "@/components/forms";
import {
  Badge,
  Button,
  Dialog,
  DialogActions,
  Empty,
  Field,
  FormError,
  Loaded,
  LoadMore,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import {
  api,
  call,
  errorMessage,
  type ApiError,
  type BankLineSuggestion,
  type Book,
  type StatementLine,
} from "@/lib/api/client";
import { minorUnits } from "@/lib/forms";
import { formatDate, formatDay, formatMoney, typedMoney } from "@/lib/format";
import { t, tx } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";
import { accountName } from "@/lib/standard-names";

import { useBooks, useMoneyAccounts } from "./data";
import { InBook } from "./frame";
import { UnitPicker, type PickedUnit } from "./unit-picker";
import { methods } from "./words";

const states = {
  get new() {
    return t("Still to match");
  },
  get matched() {
    return t("Matched");
  },
  get set_aside() {
    return t("Set aside");
  },
} as const;
type State = keyof typeof states;

/** What the bank says, line by line, beside what the books say. */
export function BankStatementLines({ id }: { id: string }) {
  const { may } = useBooks();
  const { open, done, show, close, finish } = useDialogs<
    | { name: "add" }
    | { name: "remove"; file: { id: string; file_name: string } }
    | { name: "record"; line: StatementLine; from?: BankLineSuggestion }
    | { name: "aside"; line: StatementLine }
  >();
  const [state, setState] = useState<State>("new");
  const works = may("finance.bank.reconcile");
  return (
    <InBook title={t("Bank and cash")}>
      {(book) => (
        <>
          <Account bookId={book.id} id={id}>
            {(name) => (
              <PageHeader
                title={t("Statement of {name}", { name })}
                intro={t(
                  "Bring in the file of your bank. For each line, the app suggests what it could be, and you confirm it. Nothing counts without you.",
                )}
                action={
                  works && (
                    <Button variant="primary" onClick={() => show({ name: "add" })}>
                      <Plus aria-hidden />
                      {t("Bring in a statement")}
                    </Button>
                  )
                }
              />
            )}
          </Account>
          <Done message={done} />
          <div className="space-y-10">
            <Section
              title={t("Lines of the bank")}
              action={
                <select
                  aria-label={t("Which lines")}
                  className="control w-auto"
                  value={state}
                  onChange={(event) => setState(event.target.value as State)}
                >
                  {Object.entries(states).map(([value, words]) => (
                    <option key={value} value={value}>
                      {words}
                    </option>
                  ))}
                </select>
              }
            >
              <Lines
                id={id}
                state={state}
                currency={book.currency}
                works={works}
                records={may("finance.payment.record")}
                onRecord={(line, from) => show({ name: "record", line, from })}
                onAside={(line) => show({ name: "aside", line })}
                onDone={finish}
              />
            </Section>
            <Files
              id={id}
              onRemove={works ? (file) => show({ name: "remove", file }) : undefined}
            />
          </div>
          {open?.name === "add" && (
            <FileDialog
              title={t("Bring in a statement")}
              save={t("Read the file")}
              kind="table"
              onClose={close}
              onSend={async (form) => {
                const { data } = await call(
                  api.POST("/money-accounts/{moneyAccountId}/bank-statements", {
                    params: { path: { moneyAccountId: id } },
                    body: { file: "" }, // The type describes a file as text. The form is what is sent.
                    bodySerializer: () => form,
                  }),
                );
                setState("new");
                await finish(
                  t("{value} new.{value2}", {
                    value:
                      data.lines === 1
                        ? t("1 line is")
                        : t("{lines} lines are", { lines: data.lines }),
                    value2:
                      data.known > 0
                        ? t(" {known} were here already and are left out.", { known: data.known })
                        : "",
                  }),
                );
              }}
            >
              <p>
                {t(
                  "Download it from your bank as Excel or CSV. It needs a line with headings such as Date, Description, Withdrawal and Deposit. Days are read with the day before the month.",
                )}
              </p>
            </FileDialog>
          )}
          {open?.name === "remove" && (
            <ActionDialog
              title={t("Remove {file_name}?", { file_name: open.file.file_name })}
              confirm={t("Remove")}
              onClose={close}
              onSave={async () => {
                await call(
                  api.DELETE("/bank-statements/{bankStatementId}", {
                    params: { path: { bankStatementId: open.file.id } },
                  }),
                );
                await finish(t("The statement and its lines were removed."));
              }}
            >
              <p>{t("Its lines disappear. The books stay as they are.")}</p>
            </ActionDialog>
          )}
          {open?.name === "aside" && (
            <ReasonDialog
              title={t("Set this line aside?")}
              confirm={t("Set aside")}
              onClose={close}
              onSave={async (reason) => {
                await call(
                  api.POST("/bank-lines/{bankLineId}/set-aside", {
                    params: { path: { bankLineId: open.line.id } },
                    body: { reason },
                  }),
                );
                await finish(t("The line was set aside."));
              }}
            >
              <p>{t("For a line that needs nothing in the books. You can open it again.")}</p>
            </ReasonDialog>
          )}
          {open?.name === "record" && (
            <RecordLine
              book={book}
              line={open.line}
              from={open.from}
              onClose={close}
              onDone={finish}
            />
          )}
        </>
      )}
    </InBook>
  );
}

function Account({
  bookId,
  id,
  children,
}: {
  bookId: string;
  id: string;
  children: (name: string) => React.ReactNode;
}) {
  const accounts = useMoneyAccounts(bookId);
  return (
    <Loaded query={accounts}>
      {(rows) => {
        const account = rows.find((row) => row.id === id);
        if (!account) {
          return (
            <PageHeader
              title={t("Bank and cash")}
              intro={t("This account does not exist or you cannot see it.")}
            />
          );
        }
        return (
          <>
            <p className="mb-4">
              <Link href={`/bank/${id}`} className="link">
                {accountName(account.name)}
              </Link>
            </p>
            {children(account.name)}
          </>
        );
      }}
    </Loaded>
  );
}

const nothing: Record<State, string> = {
  get new() {
    return t("Every line is dealt with. Bring in the next statement.");
  },
  get matched() {
    return t("No line is matched yet.");
  },
  get set_aside() {
    return t("No line is set aside.");
  },
};

function Lines({
  id,
  state,
  currency,
  works,
  records,
  onRecord,
  onAside,
  onDone,
}: {
  id: string;
  state: State;
  currency: string;
  works: boolean;
  records: boolean;
  onRecord: (line: StatementLine, from?: BankLineSuggestion) => void;
  onAside: (line: StatementLine) => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const lines = usePages(["bank-lines", id, state], (cursor) =>
    call(
      api.GET("/money-accounts/{moneyAccountId}/bank-lines", {
        params: { path: { moneyAccountId: id }, query: { status: state, cursor } },
      }),
    ),
  );
  const change = useMutation<void, ApiError, { line: StatementLine; entry?: string }>({
    mutationFn: async ({ line, entry }) => {
      const params = { path: { bankLineId: line.id } };
      await (entry
        ? call(
            api.POST("/bank-lines/{bankLineId}/match", {
              params,
              body: { journal_line_ids: [entry] },
            }),
          )
        : call(api.POST("/bank-lines/{bankLineId}/reopen", { params })));
    },
    onSuccess: (_, { entry }) =>
      onDone(entry ? t("The line and the entry belong together.") : t("The line is open again.")),
  });
  return (
    <>
      {change.error && (
        <div className="mb-4">
          <FormError message={errorMessage(change.error)} />
        </div>
      )}
      <Loaded query={lines}>
        {(rows) => (
          <Panel>
            {rows.length === 0 ? (
              <Empty>{nothing[state]}</Empty>
            ) : (
              <ul className="divide-y divide-border">
                {rows.map((line) => (
                  <li key={line.id} className="space-y-3 px-4 py-4">
                    <div className="flex flex-wrap items-start justify-between gap-x-6 gap-y-1">
                      <div className="min-w-0 flex-1 basis-64">
                        <p className="font-medium break-words">{line.description}</p>
                        <p className="text-sm break-words text-muted-foreground">
                          {[formatDay(line.happened_on), line.reference].filter(Boolean).join(", ")}
                        </p>
                      </div>
                      <p className="amount font-semibold">
                        <span className="sr-only">
                          {line.amount_minor > 0 ? t("Came in") : t("Went out")}:{" "}
                        </span>
                        {formatMoney(line.amount_minor, currency)}
                      </p>
                    </div>
                    {line.status === "new" ? (
                      <NewLine
                        line={line}
                        currency={currency}
                        works={works}
                        records={records}
                        busy={change.isPending && change.variables.line.id === line.id}
                        onMatch={(entry) => change.mutate({ line, entry })}
                        onRecord={(from) => onRecord(line, from)}
                        onAside={() => onAside(line)}
                      />
                    ) : (
                      <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2">
                        <p className="text-sm">
                          {line.status === "matched"
                            ? line.entries.map((entry, i) => (
                                <span key={entry.journal_id}>
                                  {i > 0 && ", "}
                                  <Link href={`/entries/${entry.journal_id}`} className="link">
                                    {t("Entry {number}: {narration}", {
                                      number: entry.number,
                                      narration: entry.narration,
                                    })}
                                  </Link>
                                </span>
                              ))
                            : line.reason}
                          {line.handled_by && line.handled_at && (
                            <span className="block text-muted-foreground">
                              {line.handled_by}, {formatDate(line.handled_at)}
                            </span>
                          )}
                        </p>
                        {works && (
                          <Button
                            variant="quiet"
                            busy={change.isPending && change.variables.line.id === line.id}
                            onClick={() => change.mutate({ line })}
                          >
                            {t("Open it again")}
                            <span className="sr-only">: {line.description}</span>
                          </Button>
                        )}
                      </div>
                    )}
                  </li>
                ))}
              </ul>
            )}
            <LoadMore query={lines} words={t("Show earlier lines")} />
          </Panel>
        )}
      </Loaded>
    </>
  );
}

const reasons: Record<BankLineSuggestion["because"][number], string> = {
  get reference() {
    return t("same number");
  },
  get amount() {
    return t("same amount");
  },
  get unit() {
    return t("names the unit");
  },
  get day() {
    return t("same days");
  },
};

const suggested: Record<
  BankLineSuggestion["kind"],
  (from: BankLineSuggestion, money: string) => string
> = {
  entry: (from) =>
    t("Entry {number} in the books: {text}", { number: from.number, text: from.text }),
  claim: (from, money) =>
    t("{payer} reported {money} for {unit_code}, {text}", {
      payer: from.payer,
      money,
      unit_code: from.unit_code,
      text: from.text,
    }),
  bill: (from, money) =>
    t("{text} of {unit_code}, {money} open", { text: from.text, unit_code: from.unit_code, money }),
};

function NewLine({
  line,
  currency,
  works,
  records,
  busy,
  onMatch,
  onRecord,
  onAside,
}: {
  line: StatementLine;
  currency: string;
  works: boolean;
  records: boolean;
  busy: boolean;
  onMatch: (entry: string) => void;
  onRecord: (from?: BankLineSuggestion) => void;
  onAside: () => void;
}) {
  const incoming = line.amount_minor > 0;
  // A report or a bill becomes a payment, which not everyone may record.
  const shown = line.suggestions.filter((from) => from.kind === "entry" || records);
  return (
    <>
      {shown.length > 0 && (
        <ul className="space-y-2">
          {shown.map((from) => {
            const words = suggested[from.kind](from, formatMoney(from.amount_minor, currency));
            return (
              <li
                key={from.id}
                className="flex flex-wrap items-center justify-between gap-x-6 gap-y-1 rounded-lg bg-muted px-3 py-2"
              >
                <p className="min-w-0 flex-1 basis-60 break-words">
                  {words}
                  <span className="mt-1 flex flex-wrap gap-2">
                    {from.because.map((reason) => (
                      <Badge key={reason}>{reasons[reason]}</Badge>
                    ))}
                  </span>
                </p>
                {works && (
                  <Button
                    busy={busy && from.kind === "entry"}
                    onClick={() => (from.kind === "entry" ? onMatch(from.id) : onRecord(from))}
                  >
                    {t("That is it")}
                    <span className="sr-only">: {words}</span>
                  </Button>
                )}
              </li>
            );
          })}
        </ul>
      )}
      {works && (
        <div className="flex flex-wrap items-center gap-x-6 gap-y-1">
          {incoming && records && (
            <Button variant="quiet" onClick={() => onRecord()}>
              {t("Record it as a payment")}
              <span className="sr-only">: {line.description}</span>
            </Button>
          )}
          {!incoming && (
            <Link href="/expenses" className="link">
              {t("Record an expense")}
              <span className="sr-only">
                {" "}
                {t("for {description}", { description: line.description })}
              </span>
            </Link>
          )}
          <Button variant="quiet" onClick={onAside}>
            {t("Set aside")}
            <span className="sr-only">: {line.description}</span>
          </Button>
        </div>
      )}
    </>
  );
}

function Files({
  id,
  onRemove,
}: {
  id: string;
  onRemove?: (file: { id: string; file_name: string }) => void;
}) {
  const files = useQuery({
    queryKey: ["bank-statements", id],
    queryFn: async () =>
      (
        await call(
          api.GET("/money-accounts/{moneyAccountId}/bank-statements", {
            params: { path: { moneyAccountId: id } },
          }),
        )
      ).data,
  });
  if (!files.data?.length) return null;
  return (
    <Section title={t("Statements that were brought in")}>
      <Panel>
        <table className="table">
          <thead>
            <tr>
              <th scope="col">{t("File")}</th>
              <th scope="col">{t("Days")}</th>
              <th scope="col">{t("Lines")}</th>
              <th scope="col">{t("Brought in by")}</th>
              {onRemove && (
                <th scope="col">
                  <span className="sr-only">{t("Actions")}</span>
                </th>
              )}
            </tr>
          </thead>
          <tbody>
            {files.data.map((file) => (
              <tr key={file.id}>
                <td className="break-all">{file.file_name}</td>
                <td data-label={t("Days")}>
                  {t("{first_day} to {last_day}", {
                    first_day: formatDay(file.first_day),
                    last_day: formatDay(file.last_day),
                  })}
                </td>
                <td data-label={t("Lines")}>
                  {file.lines}
                  {file.new_lines > 0 &&
                    t(", {new_lines} still to match", { new_lines: file.new_lines })}
                </td>
                <td data-label={t("Brought in by")}>
                  {file.created_by}, {formatDate(file.created_at)}
                </td>
                {onRemove && (
                  <td className="sm:text-right">
                    {file.new_lines === file.lines && (
                      <Button variant="quiet" onClick={() => onRemove(file)}>
                        {t("Remove")}
                        <span className="sr-only"> {file.file_name}</span>
                      </Button>
                    )}
                  </td>
                )}
              </tr>
            ))}
          </tbody>
        </table>
      </Panel>
    </Section>
  );
}

type Part = {
  key: number;
  unit: PickedUnit | null;
  payer: string;
  amount: string;
  invoice_id: string | null;
  /** The report that this money confirms, with its number. */
  claim?: { id: string; reference: string };
};

/** Money that came in becomes the payment of a unit, or of several if one transfer paid for them. */
function RecordLine({
  book,
  line,
  from,
  onClose,
  onDone,
}: {
  book: Book;
  line: StatementLine;
  from?: BankLineSuggestion;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const { currency } = book;
  const [method, setMethod] = useState<keyof typeof methods>("transfer");
  const [next, setNext] = useState(1);
  const [parts, setParts] = useState<Part[]>([
    {
      key: 0,
      unit: from?.unit_id ? { id: from.unit_id, code: from.unit_code ?? "" } : null,
      payer: from?.payer ?? "",
      amount: typedMoney(line.amount_minor, currency),
      invoice_id: from?.kind === "bill" ? from.id : null,
      claim: from?.kind === "claim" ? { id: from.id, reference: from.text } : undefined,
    },
  ]);
  const [tried, setTried] = useState(false);
  const minors = parts.map((part) => minorUnits(part.amount, currency));
  const left = line.amount_minor - minors.reduce<number>((sum, minor) => sum + (minor ?? 0), 0);
  const right = parts.every((part, i) => part.unit && part.payer.trim() && minors[i]) && left === 0;
  const save = useMutation<unknown, ApiError>({
    mutationFn: () =>
      call(
        api.POST("/bank-lines/{bankLineId}/record", {
          params: { path: { bankLineId: line.id } },
          body: {
            method,
            payments: parts.map((part, i) => ({
              unit_id: part.unit!.id,
              payer: part.payer.trim(),
              amount_minor: minors[i]!,
              invoice_id: part.invoice_id,
              payment_claim_id: part.claim?.id ?? null,
            })),
          },
        }),
      ),
    onSuccess: () =>
      onDone(
        parts.length === 1
          ? t("The payment was recorded, and the line is matched.")
          : t("{count} payments were recorded, and the line is matched.", { count: parts.length }),
      ),
  });
  const change = (key: number, more: Partial<Part>) =>
    setParts(parts.map((part) => (part.key === key ? { ...part, ...more } : part)));
  const problem = save.error
    ? save.error.details.map((detail) => detail.message).join(" ") || errorMessage(save.error)
    : undefined;
  return (
    <Dialog title={t("Record this payment")} onClose={onClose}>
      <form
        noValidate
        className="space-y-5"
        onSubmit={(event) => {
          event.preventDefault();
          setTried(true);
          if (right) save.mutate();
        }}
      >
        <p>
          {tx(
            "{amount_minor} came in on {happened_on}: <1>{description}</1>",
            {
              amount_minor: formatMoney(line.amount_minor, currency),
              happened_on: formatDay(line.happened_on),
              description: line.description,
            },
            { 1: (inner) => <span className="break-words">{inner}</span> },
          )}
        </p>
        <FormError message={problem} />
        {parts.map((part, i) => (
          <fieldset key={part.key} className="space-y-4">
            {parts.length > 1 && (
              <legend className="flex w-full items-center justify-between font-semibold">
                {t("Payment {i}", { i: i + 1 })}
                {i > 0 && (
                  <Button
                    variant="quiet"
                    onClick={() => setParts(parts.filter((other) => other.key !== part.key))}
                  >
                    {t("Remove")}
                    <span className="sr-only"> {t("payment {i}", { i: i + 1 })}</span>
                  </Button>
                )}
              </legend>
            )}
            {part.claim ? (
              <p>
                {tx(
                  "For {code}. It confirms the report with the number <1>{reference}</1>.",
                  { code: part.unit?.code, reference: part.claim.reference },
                  { 1: (inner) => <span className="font-semibold break-all">{inner}</span> },
                )}
              </p>
            ) : (
              <UnitPicker
                value={part.unit}
                error={tried && !part.unit ? t("Choose a unit.") : undefined}
                onChange={(unit) =>
                  change(part.key, {
                    unit,
                    invoice_id: null,
                    ...(unit?.owner_names ? { payer: unit.owner_names } : {}),
                  })
                }
              />
            )}
            <div className="grid items-end gap-4 sm:grid-cols-2">
              <Field
                label={t("Paid by")}
                error={tried && !part.payer.trim() ? t("This is required.") : undefined}
              >
                {(props) => (
                  <input
                    autoComplete="off"
                    maxLength={120}
                    {...props}
                    value={part.payer}
                    onChange={(event) => change(part.key, { payer: event.target.value })}
                  />
                )}
              </Field>
              <Field
                label={t("Amount in {currency}", { currency })}
                error={tried && !minors[i] ? t("Enter more than zero.") : undefined}
              >
                {(props) => (
                  <input
                    inputMode="decimal"
                    autoComplete="off"
                    {...props}
                    value={part.amount}
                    onChange={(event) => change(part.key, { amount: event.target.value })}
                  />
                )}
              </Field>
            </div>
          </fieldset>
        ))}
        {!parts.some((part) => part.claim) && (
          <Button
            variant="quiet"
            onClick={() => {
              setParts([
                ...parts,
                {
                  key: next,
                  unit: null,
                  payer: parts[0]!.payer,
                  amount: left > 0 ? typedMoney(left, currency) : "",
                  invoice_id: null,
                },
              ]);
              setNext(next + 1);
            }}
          >
            <Plus aria-hidden />
            {t("It paid for another unit as well")}
          </Button>
        )}
        <Field label={t("How")}>
          {(props) => (
            <select
              {...props}
              value={method}
              onChange={(event) => setMethod(event.target.value as typeof method)}
            >
              {Object.entries(methods).map(([value, words]) => (
                <option key={value} value={value}>
                  {words}
                </option>
              ))}
            </select>
          )}
        </Field>
        <p role="status" className={left === 0 ? "text-sm text-muted-foreground" : "font-medium"}>
          {left === 0
            ? t("Together this is what the bank says.")
            : left > 0
              ? t("{left} is not given to a unit yet.", { left: formatMoney(left, currency) })
              : t("This is {value} more than the bank says.", {
                  value: formatMoney(-left, currency),
                })}
        </p>
        <DialogActions onCancel={onClose}>
          <Button type="submit" variant="primary" busy={save.isPending}>
            {t("Record payment")}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
}
