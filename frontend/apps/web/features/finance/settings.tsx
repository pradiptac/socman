"use client";

import { Plus } from "lucide-react";
import Link from "next/link";
import { z } from "zod";

import {
  ActionDialog,
  Done,
  FormDialog,
  Input,
  ReasonDialog,
  Select,
  TextArea,
} from "@/components/forms";
import { Badge, Button, Facts, Loaded, PageHeader, Panel, Prose, Section } from "@/components/ui";
import { choices, codesOf } from "@/features/property/words";
import { api, call, type Book, type BookAccount, type BookMonth } from "@/lib/api/client";
import { day, optionalMoney, optionalText, share, text, wholeNumber } from "@/lib/forms";
import { formatDate, formatMoney, formatMonth, formatShare, today, typedMoney } from "@/lib/format";
import { say, t } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";
import { accountName } from "@/lib/standard-names";

import { BillSettingsSection } from "./bill-settings";
import { useAccounts, useBooks } from "./data";
import { AccountsTabs } from "./frame";
import { StoreValueSection } from "./store-value";
import { accountTypes, lateFees, usualSide } from "./words";

type Finish = (message: string) => Promise<unknown>;

/** The books themselves: whose they are, their rules, their months and their accounts. */
export function BookSettings() {
  const { may, societyId, book: query, club, place } = useBooks();
  const { open, done, show, close, finish } = useDialogs<
    | { name: "open" | "rules" | "year" }
    | { name: "close" | "reopen"; month: BookMonth }
    | { name: "account"; account?: BookAccount }
  >();
  const manages = may("finance.book.manage");
  return (
    <>
      <AccountsTabs />
      <Loaded query={query}>
        {(book) =>
          book ? (
            <>
              <PageHeader
                title={t("Settings of the accounts")}
                action={
                  manages && (
                    <Button onClick={() => show({ name: "rules" })}>{t("Change the rules")}</Button>
                  )
                }
              />
              <Done message={done} />
              <div className="space-y-12">
                <Rules book={book} ofClub={!!club} />
                {manages && !club && <BillSettingsSection book={book} onDone={finish} />}
                {may("finance.journal.view") && <StoreValueSection book={book} onDone={finish} />}
                <Months
                  book={book}
                  onYear={manages ? () => show({ name: "year" }) : undefined}
                  onChange={manages ? (name, month) => show({ name, month }) : undefined}
                />
                <Chart
                  book={book}
                  onEdit={
                    may("finance.account.manage")
                      ? (account) => show({ name: "account", account })
                      : undefined
                  }
                />
              </div>
              {open?.name === "rules" && (
                <RulesForm book={book} ofClub={!!club} onClose={close} onDone={finish} />
              )}
              {open?.name === "account" && (
                <AccountForm book={book} account={open.account} onClose={close} onDone={finish} />
              )}
              {open?.name === "year" && (
                <ActionDialog
                  title={t("Add the next financial year?")}
                  confirm={t("Add the year")}
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(
                      api.POST("/books/{bookId}/years", { params: { path: { bookId: book.id } } }),
                    );
                    await finish(t("The next financial year was added."));
                  }}
                >
                  <p>{t("It follows the last one and has twelve open months.")}</p>
                </ActionDialog>
              )}
              {open?.name === "close" && (
                <ActionDialog
                  title={t("Close {starts_on}?", { starts_on: formatMonth(open.month.starts_on) })}
                  confirm={t("Close the month")}
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(
                      api.POST("/periods/{periodId}/close", {
                        params: { path: { periodId: open.month.id } },
                      }),
                    );
                    await finish(
                      t("{starts_on} is closed.", { starts_on: formatMonth(open.month.starts_on) }),
                    );
                  }}
                >
                  <p>
                    {t(
                      "Nothing can be posted for this month any more. Close it once the bank agrees and all expenses are recorded.",
                    )}
                  </p>
                </ActionDialog>
              )}
              {open?.name === "reopen" && (
                <ReasonDialog
                  title={t("Open {starts_on} again?", {
                    starts_on: formatMonth(open.month.starts_on),
                  })}
                  confirm={t("Open the month")}
                  onClose={close}
                  onSave={async (reason) => {
                    await call(
                      api.POST("/periods/{periodId}/reopen", {
                        params: { path: { periodId: open.month.id } },
                        body: { reason },
                      }),
                    );
                    await finish(
                      t("{starts_on} is open again.", {
                        starts_on: formatMonth(open.month.starts_on),
                      }),
                    );
                  }}
                >
                  <p>
                    {t(
                      "Reports of this month can change after this. The reason stays in the audit trail.",
                    )}
                  </p>
                </ReasonDialog>
              )}
            </>
          ) : (
            <>
              <PageHeader
                title={t("Open the books")}
                intro={
                  !manages
                    ? t("The books of this {place} are not open yet. The {value} can open them.", {
                        place,
                        value: club ? t("accountant of the club") : t("treasurer"),
                      })
                    : club
                      ? t(
                          "The club can take money once its books are open. They stay apart from those of the society.",
                        )
                      : t(
                          "Bills, payments and reports begin here. You need the registered name of the association and the first day of its financial year.",
                        )
                }
              />
              {manages && (
                <Button variant="primary" onClick={() => show({ name: "open" })}>
                  {t("Open the books")}
                </Button>
              )}
              {open?.name === "open" &&
                (club ? (
                  <OpenClubBooks club={club} onClose={close} onDone={finish} />
                ) : (
                  <OpenBooks societyId={societyId} onClose={close} onDone={finish} />
                ))}
            </>
          )
        }
      </Loaded>
    </>
  );
}

/** The first of April before today. */
const usualStart = () =>
  `${Number(today().slice(0, 4)) - (today().slice(5, 7) < "04" ? 1 : 0)}-04-01`;

const entity = {
  name: text(200),
  registration_number: optionalText(60),
  tax_number: optionalText(30),
};

function OpenBooks({
  societyId,
  onClose,
  onDone,
}: {
  societyId: string;
  onClose: () => void;
  onDone: Finish;
}) {
  return (
    <FormDialog
      title={t("Open the books")}
      schema={openForm}
      defaults={{
        name: "",
        registration_number: "",
        tax_number: "",
        year_starts_on: usualStart(),
      }}
      save={t("Open the books")}
      onClose={onClose}
      onSave={async ({ year_starts_on, ...legal_entity }) => {
        await call(
          api.POST("/societies/{societyId}/books", {
            params: { path: { societyId } },
            body: { legal_entity, year_starts_on },
          }),
        );
        await onDone(
          t(
            "The books are open. Add the bank account under “Bank and cash”, then the opening balances under “Entries”.",
          ),
        );
      }}
    >
      {(form) => (
        <>
          <Input
            form={form}
            name="name"
            label={t("Registered name")}
            hint={t("As on the registration of the association. It stands on every bill.")}
          />
          <Input
            form={form}
            name="registration_number"
            label={t("Registration number (optional)")}
          />
          <Input
            form={form}
            name="tax_number"
            label={t("Tax number (optional)")}
            hint={t("Such as the GSTIN, if the society has one. It stands on every bill.")}
          />
          <Input
            form={form}
            name="year_starts_on"
            type="date"
            label={t("First day of the financial year")}
            hint={t("The books begin on this day. It cannot be changed later.")}
          />
        </>
      )}
    </FormDialog>
  );
}
const openForm = z.object({ ...entity, year_starts_on: day });

const clubEntities = {
  get society() {
    return t("It belongs to the society");
  },
  get own() {
    return t("It is registered on its own");
  },
} as const;

function OpenClubBooks({
  club,
  onClose,
  onDone,
}: {
  club: { id: string; name: string };
  onClose: () => void;
  onDone: Finish;
}) {
  return (
    <FormDialog
      title={t("Open the books of {name}", { name: club.name })}
      schema={openClubForm}
      defaults={{
        entity: "society",
        name: "",
        registration_number: "",
        tax_number: "",
        year_starts_on: usualStart(),
      }}
      save={t("Open the books")}
      onClose={onClose}
      onSave={async ({ year_starts_on, entity: kind, ...legal_entity }) => {
        await call(
          api.POST("/clubs/{clubId}/books", {
            params: { path: { clubId: club.id } },
            body: { legal_entity: kind === "own" ? legal_entity : null, year_starts_on },
          }),
        );
        await onDone(
          t(
            "The books are open, with a cash box. Add the bank account of the club under “Bank and cash”.",
          ),
        );
      }}
    >
      {(form) => (
        <>
          <Select
            form={form}
            name="entity"
            label={t("The club in law")}
            hint={t("Ask your accountant if you are not sure. It cannot be changed later.")}
            options={choices(clubEntities)}
          />
          {form.watch("entity") === "own" && (
            <>
              <Input form={form} name="name" label={t("Registered name")} />
              <Input
                form={form}
                name="registration_number"
                label={t("Registration number (optional)")}
              />
              <Input form={form} name="tax_number" label={t("Tax number (optional)")} />
            </>
          )}
          <Input
            form={form}
            name="year_starts_on"
            type="date"
            label={t("First day of the financial year")}
            hint={t("The books begin on this day. It cannot be changed later.")}
          />
        </>
      )}
    </FormDialog>
  );
}
const openClubForm = z
  .object({
    ...entity,
    name: z.string().trim().max(200, say("This is too long.")),
    entity: z.enum(codesOf(clubEntities)),
    year_starts_on: day,
  })
  .refine((values) => values.entity === "society" || values.name, {
    path: ["name"],
    error: () => t("This is required."),
  });

function Rules({ book, ofClub }: { book: Book; ofClub: boolean }) {
  const { legal_entity: legal } = book;
  const fee = {
    none: t("None"),
    fixed: formatMoney(book.late_fee_value, book.currency),
    percent: formatShare(book.late_fee_value),
  }[book.late_fee_kind];
  return (
    <Panel className="space-y-5 p-6">
      <Facts
        items={[
          [t("Registered name"), legal.name],
          [t("Registration number"), legal.registration_number ?? t("Not entered")],
          [t("Tax number"), legal.tax_number ?? t("Not entered")],
          [t("One person is enough up to"), formatMoney(book.own_entry_limit_minor, book.currency)],
          // The club decides in its own settings when its bills are due. It has no late fees.
          ...(ofClub
            ? []
            : ([
                [t("Bills are due after"), t("{due_days} days", { due_days: book.due_days })],
                [
                  t("Late fee"),
                  book.late_fee_kind === "none"
                    ? fee
                    : t("{fee} each month, {late_fee_grace_days} days after the due date", {
                        fee,
                        late_fee_grace_days: book.late_fee_grace_days,
                      }),
                ],
              ] as [string, string][])),
        ]}
      />
      {book.late_fee_basis && (
        <p className="text-sm text-muted-foreground">
          {t("Late fee confirmed by: {late_fee_basis}", { late_fee_basis: book.late_fee_basis })}
        </p>
      )}
      <div>
        <h2 className="text-lg">{t("How to pay, on every bill")}</h2>
        {book.payment_details ? (
          <Prose>{book.payment_details}</Prose>
        ) : (
          <p>{t("Nothing is entered yet, so bills do not say how to pay them.")}</p>
        )}
      </div>
    </Panel>
  );
}

const rulesForm = (currency: string) =>
  z
    .object({
      ...entity,
      payment_details: optionalText(1000),
      due_days: wholeNumber(90),
      own_entry_limit_minor: optionalMoney(currency).transform((minor) => minor ?? 0),
      late_fee_kind: z.enum(codesOf(lateFees)),
      fixed: optionalMoney(currency),
      percent: share,
      late_fee_grace_days: wholeNumber(365),
      late_fee_basis: optionalText(300),
    })
    .superRefine((values, ctx) => {
      if (values.late_fee_kind === "none") return;
      if (!values[values.late_fee_kind]) {
        ctx.addIssue({
          code: "custom",
          path: [values.late_fee_kind],
          message: t("Enter more than zero."),
        });
      }
      if (!values.late_fee_basis) {
        ctx.addIssue({
          code: "custom",
          path: ["late_fee_basis"],
          message: t("Say who confirmed that the society may charge this."),
        });
      }
    });

function RulesForm({
  book,
  ofClub,
  onClose,
  onDone,
}: {
  book: Book;
  ofClub: boolean;
  onClose: () => void;
  onDone: Finish;
}) {
  const { currency, legal_entity: legal } = book;
  return (
    <FormDialog
      title={t("Change the rules")}
      schema={rulesForm(currency)}
      defaults={{
        name: legal.name,
        registration_number: legal.registration_number ?? "",
        tax_number: legal.tax_number ?? "",
        payment_details: book.payment_details ?? "",
        due_days: String(book.due_days),
        own_entry_limit_minor: typedMoney(book.own_entry_limit_minor, currency),
        late_fee_kind: book.late_fee_kind,
        fixed: book.late_fee_kind === "fixed" ? typedMoney(book.late_fee_value, currency) : "",
        percent: book.late_fee_kind === "percent" ? String(book.late_fee_value / 100) : "",
        late_fee_grace_days: String(book.late_fee_grace_days),
        late_fee_basis: book.late_fee_basis ?? "",
      }}
      save={t("Save changes")}
      onClose={onClose}
      onSave={async (values) => {
        const { name, registration_number, tax_number, fixed, percent, ...rules } = values;
        const fee = { none: 0, fixed, percent }[rules.late_fee_kind];
        await call(
          api.PATCH("/books/{bookId}", {
            params: { path: { bookId: book.id } },
            body: {
              ...rules,
              late_fee_value: fee ?? 0,
              legal_entity: { name, registration_number, tax_number },
              version: book.version,
            },
          }),
        );
        await onDone(t("The rules were changed. Bills that were sent stay as they are."));
      }}
    >
      {(form) => {
        const kind = form.watch("late_fee_kind");
        return (
          <>
            {book.of_society ? (
              <p>
                {t(
                  "The club belongs to {name}, which changes its registered details in its own books.",
                  { name: legal.name },
                )}
              </p>
            ) : (
              <>
                <Input form={form} name="name" label={t("Registered name")} />
                <div className="grid gap-4 sm:grid-cols-2">
                  <Input
                    form={form}
                    name="registration_number"
                    label={t("Registration number (optional)")}
                  />
                  <Input form={form} name="tax_number" label={t("Tax number (optional)")} />
                </div>
              </>
            )}
            <TextArea
              form={form}
              name="payment_details"
              label={t("How to pay (optional)")}
              hint={t(
                "It stands on every bill, such as the bank account and what to write in the reference. The UPI address has its own place under “Bills”.",
              )}
              rows={3}
            />
            {!ofClub && (
              <Input
                form={form}
                name="due_days"
                inputMode="numeric"
                label={t("Days until a bill is due")}
              />
            )}
            <Input
              form={form}
              name="own_entry_limit_minor"
              inputMode="decimal"
              label={t("One person is enough up to, in {currency}", { currency })}
              hint={t(
                "Above this, someone else has to approve what a person enters: an entry, an expense, or what is taken off a bill.",
              )}
            />
            {!ofClub && (
              <Select
                form={form}
                name="late_fee_kind"
                label={t("Late fee")}
                options={choices(lateFees)}
              />
            )}
            {kind !== "none" && (
              <>
                {kind === "fixed" ? (
                  <Input
                    form={form}
                    name="fixed"
                    inputMode="decimal"
                    label={t("Late fee in {currency}", { currency })}
                  />
                ) : (
                  <Input
                    form={form}
                    name="percent"
                    inputMode="decimal"
                    label={t("Late fee in percent a month")}
                  />
                )}
                <Input
                  form={form}
                  name="late_fee_grace_days"
                  inputMode="numeric"
                  label={t("Days after the due date before it counts")}
                />
                <TextArea
                  form={form}
                  name="late_fee_basis"
                  label={t("Who confirmed it")}
                  hint={t(
                    "Laws and bylaws limit late fees. Such as: Bylaw 71, checked by our accountant.",
                  )}
                  rows={2}
                />
              </>
            )}
          </>
        );
      }}
    </FormDialog>
  );
}

function Months({
  book,
  onYear,
  onChange,
}: {
  book: Book;
  onYear?: () => void;
  onChange?: (name: "close" | "reopen", month: BookMonth) => void;
}) {
  const months = book.years.flatMap((year) => year.months);
  const now = today();
  // Months close in order and open again in the opposite order, so one of each can change.
  const next = months.find((month) => month.status === "open");
  const last = months.filter((month) => month.status === "closed").at(-1);
  return (
    <Section
      title={t("Months")}
      action={
        onYear && (
          <Button onClick={onYear}>
            <Plus aria-hidden />
            {t("Add the next year")}
          </Button>
        )
      }
    >
      <div className="space-y-6">
        {book.years.toReversed().map((year) => (
          <Panel key={year.id}>
            <h3 className="px-4 pt-4 font-semibold">
              {t("Financial year {name}", { name: year.name })}
            </h3>
            <ul className="grid gap-x-8 px-4 pb-3 sm:grid-cols-2">
              {year.months.map((month) => {
                const closed = month.status === "closed";
                return (
                  <li
                    key={month.id}
                    className="flex min-h-12 flex-wrap items-center justify-between gap-x-4"
                  >
                    <span>
                      <span className="font-medium">{formatMonth(month.starts_on)}</span>{" "}
                      <span className="text-sm text-muted-foreground">
                        {closed
                          ? t("Closed by {closed_by} on {closed_at}", {
                              closed_by: month.closed_by,
                              closed_at: formatDate(month.closed_at!),
                            })
                          : month.starts_on > now
                            ? ""
                            : t("Open")}
                      </span>
                    </span>
                    {onChange && month === next && month.ends_on < now && (
                      <Button variant="quiet" onClick={() => onChange("close", month)}>
                        {t("Close")}
                        <span className="sr-only"> {formatMonth(month.starts_on)}</span>
                      </Button>
                    )}
                    {onChange && month === last && (
                      <Button variant="quiet" onClick={() => onChange("reopen", month)}>
                        {t("Open again")}
                        <span className="sr-only">, {formatMonth(month.starts_on)}</span>
                      </Button>
                    )}
                  </li>
                );
              })}
            </ul>
          </Panel>
        ))}
      </div>
    </Section>
  );
}

function Chart({ book, onEdit }: { book: Book; onEdit?: (account?: BookAccount) => void }) {
  const accounts = useAccounts(book.id);
  return (
    <Section
      title={t("Accounts")}
      action={
        onEdit && (
          <Button onClick={() => onEdit()}>
            <Plus aria-hidden />
            {t("Add an account")}
          </Button>
        )
      }
    >
      <Loaded query={accounts}>
        {(rows) => (
          <Panel>
            <table className="table">
              <thead>
                <tr>
                  <th scope="col">{t("Account")}</th>
                  <th scope="col">{t("Kind")}</th>
                  <th scope="col" className="amount">
                    {t("Balance")}
                  </th>
                  {onEdit && (
                    <th scope="col">
                      <span className="sr-only">{t("Edit")}</span>
                    </th>
                  )}
                </tr>
              </thead>
              <tbody>
                {rows.map((account) => (
                  <tr key={account.id}>
                    <td>
                      <Link href={`/statements/${account.id}`} className="link">
                        {account.code} {accountName(account.name)}
                      </Link>{" "}
                      {account.status === "closed" && <Badge>{t("Closed")}</Badge>}
                    </td>
                    <td data-label={t("Kind")}>{accountTypes[account.type]}</td>
                    <td data-label={t("Balance")} className="amount">
                      {formatMoney(usualSide(account.type, account.balance_minor), book.currency)}
                    </td>
                    {onEdit && (
                      <td className="sm:text-right">
                        {account.purpose === "money" ? (
                          <Link href="/bank" className="link">
                            {t("Bank and cash")}
                          </Link>
                        ) : (
                          <Button variant="quiet" onClick={() => onEdit(account)}>
                            {t("Edit")}
                            <span className="sr-only"> {accountName(account.name)}</span>
                          </Button>
                        )}
                      </td>
                    )}
                  </tr>
                ))}
              </tbody>
            </table>
          </Panel>
        )}
      </Loaded>
    </Section>
  );
}

const accountForm = z.object({
  code: z.string().trim(),
  name: text(80),
  type: z.enum(codesOf(accountTypes)),
  status: z.enum(["active", "closed"]),
});

function AccountForm({
  book,
  account,
  onClose,
  onDone,
}: {
  book: Book;
  account?: BookAccount;
  onClose: () => void;
  onDone: Finish;
}) {
  return (
    <FormDialog
      title={account ? t("Edit {name}", { name: accountName(account.name) }) : t("Add an account")}
      schema={accountForm}
      defaults={{
        code: account?.code ?? "",
        name: account?.name ?? "",
        type: account?.type ?? "expense",
        status: account?.status ?? "active",
      }}
      save={account ? t("Save changes") : t("Add account")}
      onClose={onClose}
      onSave={async ({ code, name, type, status }) => {
        if (account) {
          await call(
            api.PATCH("/accounts/{accountId}", {
              params: { path: { accountId: account.id } },
              body: { name, status, version: account.version },
            }),
          );
          return onDone(t("The changes were saved."));
        }
        await call(
          api.POST("/books/{bookId}/accounts", {
            params: { path: { bookId: book.id } },
            body: { code, name, type },
          }),
        );
        return onDone(t("{name} was added.", { name }));
      }}
    >
      {(form) => (
        <>
          {!account && (
            <>
              <Select form={form} name="type" label={t("Kind")} options={choices(accountTypes)} />
              <Input
                form={form}
                name="code"
                inputMode="numeric"
                label={t("Number")}
                hint={t(
                  t(
                    "3 to 8 digits. Lists follow this order. Expenses usually begin with 5, income with 4.",
                  ),
                )}
              />
            </>
          )}
          <Input form={form} name="name" label={t("Name")} />
          {account && (
            <Select
              form={form}
              name="status"
              label={t("Status")}
              hint={t("An account without a balance can be closed.")}
              options={[
                ["active", t("In use")],
                ["closed", t("Closed")],
              ]}
            />
          )}
        </>
      )}
    </FormDialog>
  );
}
