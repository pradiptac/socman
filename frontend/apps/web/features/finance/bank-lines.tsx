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
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";

import { useBooks, useMoneyAccounts } from "./data";
import { InBook } from "./frame";
import { UnitPicker, type PickedUnit } from "./unit-picker";
import { methods } from "./words";

const states = {
  new: "Still to match",
  matched: "Matched",
  set_aside: "Set aside",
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
    <InBook title="Bank and cash">
      {(book) => (
        <>
          <Account bookId={book.id} id={id}>
            {(name) => (
              <PageHeader
                title={`Statement of ${name}`}
                intro="Bring in the file of your bank. For each line, the app suggests what it could be, and you confirm it. Nothing counts without you."
                action={
                  works && (
                    <Button variant="primary" onClick={() => show({ name: "add" })}>
                      <Plus aria-hidden />
                      Bring in a statement
                    </Button>
                  )
                }
              />
            )}
          </Account>
          <Done message={done} />
          <div className="space-y-10">
            <Section
              title="Lines of the bank"
              action={
                <select
                  aria-label="Which lines"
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
              title="Bring in a statement"
              save="Read the file"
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
                  `${data.lines === 1 ? "1 line is" : `${data.lines} lines are`} new.${data.known > 0 ? ` ${data.known} were here already and are left out.` : ""}`,
                );
              }}
            >
              <p>
                Download it from your bank as Excel or CSV. It needs a line with headings such as
                Date, Description, Withdrawal and Deposit. Days are read with the day before the
                month.
              </p>
            </FileDialog>
          )}
          {open?.name === "remove" && (
            <ActionDialog
              title={`Remove ${open.file.file_name}?`}
              confirm="Remove"
              onClose={close}
              onSave={async () => {
                await call(
                  api.DELETE("/bank-statements/{bankStatementId}", {
                    params: { path: { bankStatementId: open.file.id } },
                  }),
                );
                await finish("The statement and its lines were removed.");
              }}
            >
              <p>Its lines disappear. The books stay as they are.</p>
            </ActionDialog>
          )}
          {open?.name === "aside" && (
            <ReasonDialog
              title="Set this line aside?"
              confirm="Set aside"
              onClose={close}
              onSave={async (reason) => {
                await call(
                  api.POST("/bank-lines/{bankLineId}/set-aside", {
                    params: { path: { bankLineId: open.line.id } },
                    body: { reason },
                  }),
                );
                await finish("The line was set aside.");
              }}
            >
              <p>For a line that needs nothing in the books. You can open it again.</p>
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
              title="Bank and cash"
              intro="This account does not exist or you cannot see it."
            />
          );
        }
        return (
          <>
            <p className="mb-4">
              <Link href={`/bank/${id}`} className="link">
                {account.name}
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
  new: "Every line is dealt with. Bring in the next statement.",
  matched: "No line is matched yet.",
  set_aside: "No line is set aside.",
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
      onDone(entry ? "The line and the entry belong together." : "The line is open again."),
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
                          {line.amount_minor > 0 ? "Came in" : "Went out"}:{" "}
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
                                    Entry {entry.number}: {entry.narration}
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
                            Open it again<span className="sr-only">: {line.description}</span>
                          </Button>
                        )}
                      </div>
                    )}
                  </li>
                ))}
              </ul>
            )}
            <LoadMore query={lines} words="Show earlier lines" />
          </Panel>
        )}
      </Loaded>
    </>
  );
}

const reasons: Record<BankLineSuggestion["because"][number], string> = {
  reference: "same number",
  amount: "same amount",
  unit: "names the unit",
  day: "same days",
};

const suggested: Record<
  BankLineSuggestion["kind"],
  (from: BankLineSuggestion, money: string) => string
> = {
  entry: (from) => `Entry ${from.number} in the books: ${from.text}`,
  claim: (from, money) => `${from.payer} reported ${money} for ${from.unit_code}, ${from.text}`,
  bill: (from, money) => `${from.text} of ${from.unit_code}, ${money} open`,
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
                    That is it<span className="sr-only">: {words}</span>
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
              Record it as a payment<span className="sr-only">: {line.description}</span>
            </Button>
          )}
          {!incoming && (
            <Link href="/expenses" className="link">
              Record an expense<span className="sr-only"> for {line.description}</span>
            </Link>
          )}
          <Button variant="quiet" onClick={onAside}>
            Set aside<span className="sr-only">: {line.description}</span>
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
    <Section title="Statements that were brought in">
      <Panel>
        <table className="table">
          <thead>
            <tr>
              <th scope="col">File</th>
              <th scope="col">Days</th>
              <th scope="col">Lines</th>
              <th scope="col">Brought in by</th>
              {onRemove && (
                <th scope="col">
                  <span className="sr-only">Actions</span>
                </th>
              )}
            </tr>
          </thead>
          <tbody>
            {files.data.map((file) => (
              <tr key={file.id}>
                <td className="break-all">{file.file_name}</td>
                <td data-label="Days">
                  {formatDay(file.first_day)} to {formatDay(file.last_day)}
                </td>
                <td data-label="Lines">
                  {file.lines}
                  {file.new_lines > 0 && `, ${file.new_lines} still to match`}
                </td>
                <td data-label="Brought in by">
                  {file.created_by}, {formatDate(file.created_at)}
                </td>
                {onRemove && (
                  <td className="sm:text-right">
                    {file.new_lines === file.lines && (
                      <Button variant="quiet" onClick={() => onRemove(file)}>
                        Remove<span className="sr-only"> {file.file_name}</span>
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
          ? "The payment was recorded, and the line is matched."
          : `${parts.length} payments were recorded, and the line is matched.`,
      ),
  });
  const change = (key: number, more: Partial<Part>) =>
    setParts(parts.map((part) => (part.key === key ? { ...part, ...more } : part)));
  const problem = save.error
    ? save.error.details.map((detail) => detail.message).join(" ") || errorMessage(save.error)
    : undefined;
  return (
    <Dialog title="Record this payment" onClose={onClose}>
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
          {formatMoney(line.amount_minor, currency)} came in on {formatDay(line.happened_on)}:{" "}
          <span className="break-words">{line.description}</span>
        </p>
        <FormError message={problem} />
        {parts.map((part, i) => (
          <fieldset key={part.key} className="space-y-4">
            {parts.length > 1 && (
              <legend className="flex w-full items-center justify-between font-semibold">
                Payment {i + 1}
                {i > 0 && (
                  <Button
                    variant="quiet"
                    onClick={() => setParts(parts.filter((other) => other.key !== part.key))}
                  >
                    Remove<span className="sr-only"> payment {i + 1}</span>
                  </Button>
                )}
              </legend>
            )}
            {part.claim ? (
              <p>
                For {part.unit?.code}. It confirms the report with the number{" "}
                <span className="font-semibold break-all">{part.claim.reference}</span>.
              </p>
            ) : (
              <UnitPicker
                value={part.unit}
                error={tried && !part.unit ? "Choose a unit." : undefined}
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
                label="Paid by"
                error={tried && !part.payer.trim() ? "This is required." : undefined}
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
                label={`Amount in ${currency}`}
                error={tried && !minors[i] ? "Enter more than zero." : undefined}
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
            It paid for another unit as well
          </Button>
        )}
        <Field label="How">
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
            ? "Together this is what the bank says."
            : left > 0
              ? `${formatMoney(left, currency)} is not given to a unit yet.`
              : `This is ${formatMoney(-left, currency)} more than the bank says.`}
        </p>
        <DialogActions onCancel={onClose}>
          <Button type="submit" variant="primary" busy={save.isPending}>
            Record payment
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
}
