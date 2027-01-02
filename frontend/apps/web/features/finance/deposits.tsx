"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useDeferredValue, useState } from "react";
import { z } from "zod";

import { Done, FormDialog, Input, Select } from "@/components/forms";
import {
  Badge,
  Button,
  Empty,
  Loaded,
  LoadMore,
  Notice,
  PageHeader,
  Panel,
  Section,
} from "@/components/ui";
import { choices, codesOf } from "@/features/property/words";
import { ApiError, api, call, type Book, type DepositListItem } from "@/lib/api/client";
import { chosen, day, money, optionalText, text } from "@/lib/forms";
import { formatDate, formatDay, formatMoney, today, typedMoney } from "@/lib/format";
import { t, tx } from "@/lib/language";
import { seesDues } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";
import { usePages } from "@/lib/use-pages";
import { accountName } from "@/lib/standard-names";

import { AskToUndo, KeepDeposit, PayBack } from "./ask-correction";
import { useMoneyAccounts } from "./data";
import { AccountsTabs, InBook } from "./frame";
import { Amounts, PrintButton, Sheet } from "./sheet";
import { UnitPicker, type PickedUnit } from "./unit-picker";
import { depositStatus, methods } from "./words";

export function useDeposits(
  bookId: string,
  filter: { held?: true; mine?: true; search?: string } = {},
) {
  return usePages(["deposits", bookId, filter], (cursor) =>
    call(
      api.GET("/books/{bookId}/deposits", {
        params: { path: { bookId }, query: { ...filter, cursor } },
      }),
    ),
  );
}

export function DepositTable({
  rows,
  currency,
  empty,
}: {
  rows: DepositListItem[];
  currency: string;
  empty: string;
}) {
  if (rows.length === 0) return <Empty>{empty}</Empty>;
  return (
    <table className="table">
      <thead>
        <tr>
          <th scope="col">{t("Deposit")}</th>
          <th scope="col">{t("Unit")}</th>
          <th scope="col">{t("Paid by")}</th>
          <th scope="col">{t("Received")}</th>
          <th scope="col">{t("Status")}</th>
          <th scope="col" className="amount">
            {t("Still held")}
          </th>
        </tr>
      </thead>
      <tbody>
        {rows.map((deposit) => (
          <tr key={deposit.id}>
            <td>
              <Link href={`/deposits/${deposit.id}`} className="link">
                {t("Deposit {number}", { number: deposit.number })}
              </Link>
              <p className="text-sm text-muted-foreground">{deposit.purpose}</p>
            </td>
            <td data-label={t("Unit")}>{deposit.unit_code}</td>
            <td data-label={t("Paid by")}>{deposit.payer}</td>
            <td data-label={t("Received")}>{formatDay(deposit.received_on)}</td>
            <td data-label={t("Status")}>
              <Badge>{depositStatus(deposit)}</Badge>
            </td>
            <td data-label={t("Still held")} className="amount">
              {formatMoney(deposit.held_minor, currency)}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

/** Money that the society holds and owes back, for the office. */
export function Deposits() {
  const { may } = useCurrent();
  const openNew = useOpenNew();
  const { open, show, close } = useDialogs<{ name: "take" }>();
  const [typed, setTyped] = useState("");
  const [held, setHeld] = useState(true);
  const search = useDeferredValue(typed.trim());
  return (
    <InBook title={t("Deposits")}>
      {(book) => (
        <>
          <PageHeader
            title={t("Deposits")}
            intro={t(
              "Money that the society holds and owes back, such as for interior work. It is never income unless the society keeps a part.",
            )}
            action={
              <div className="flex flex-wrap items-center gap-x-5 gap-y-3">
                <Link href="/payments" className="link">
                  {t("All payments")}
                </Link>
                {may("finance.payment.record") && (
                  <Button variant="primary" onClick={() => show({ name: "take" })}>
                    <Plus aria-hidden />
                    {t("Record a deposit")}
                  </Button>
                )}
              </div>
            }
          />
          <div className="mb-4 flex flex-wrap items-center gap-x-6 gap-y-3">
            <input
              type="search"
              aria-label={t("Search deposits")}
              placeholder={t("Unit, name, purpose or number")}
              className="control max-w-sm"
              value={typed}
              onChange={(event) => setTyped(event.target.value)}
            />
            <label className="flex min-h-11 items-center gap-2">
              <input
                type="checkbox"
                className="size-5"
                checked={held}
                onChange={(event) => setHeld(event.target.checked)}
              />
              {t("Only those that are still held")}
            </label>
          </div>
          <Found book={book} filter={{ search: search || undefined, held: held || undefined }} />
          {open && (
            <TakeDeposit book={book} onClose={close} onDone={(id) => openNew(`/deposits/${id}`)} />
          )}
        </>
      )}
    </InBook>
  );
}

function Found({ book, filter }: { book: Book; filter: { search?: string; held?: true } }) {
  const deposits = useDeposits(book.id, filter);
  return (
    <Loaded query={deposits}>
      {(rows) => (
        <Panel>
          <DepositTable rows={rows} currency={book.currency} empty={t("No deposit matches.")} />
          <LoadMore query={deposits} words={t("Show earlier deposits")} />
        </Panel>
      )}
    </Loaded>
  );
}

const depositForm = (currency: string) =>
  z.object({
    unit_id: z.string(),
    purpose: text(200),
    payer: text(120),
    amount_minor: money(currency),
    received_on: day,
    money_account_id: chosen(t("Choose where the money arrived.")),
    method: z.enum(codesOf(methods)),
    reference: optionalText(80),
  });

/** `booking` fills in what a booked place asks for. */
export function TakeDeposit({
  book,
  booking,
  onClose,
  onDone,
}: {
  book: Book;
  booking?: { id: string; unit: PickedUnit; purpose: string; amount_minor: number };
  onClose: () => void;
  onDone: (id: string) => unknown;
}) {
  const accounts = useMoneyAccounts(book.id);
  const [unit, setUnit] = useState<PickedUnit | null>(booking?.unit ?? null);
  if (!accounts.data) return null;
  const usable = accounts.data.filter((account) => account.status === "active");
  return (
    <FormDialog
      title={t("Record a deposit")}
      schema={depositForm(book.currency)}
      defaults={{
        unit_id: "",
        purpose: booking?.purpose ?? "",
        payer: "",
        amount_minor: booking ? typedMoney(booking.amount_minor, book.currency) : "",
        received_on: today(),
        money_account_id: usable.length === 1 ? usable[0]!.id : "",
        method: "transfer",
        reference: "",
      }}
      save={t("Record deposit")}
      onClose={onClose}
      onSave={async (values, key) => {
        if (!unit) {
          throw new ApiError(422, "VALIDATION", "", [
            { field: "unit_id", message: t("Choose a unit.") },
          ]);
        }
        const { data } = await call(
          api.POST("/books/{bookId}/deposits", {
            params: { path: { bookId: book.id }, header: { "Idempotency-Key": key } },
            body: { ...values, unit_id: unit.id, booking_id: booking?.id ?? null },
          }),
        );
        onDone(data.id);
      }}
    >
      {(form) => (
        <>
          {booking ? (
            <p>
              {tx(
                "Unit <1>{code}</1>",
                { code: booking.unit.code },
                { 1: (inner) => <strong className="font-semibold">{inner}</strong> },
              )}
            </p>
          ) : (
            <UnitPicker
              value={unit}
              error={form.formState.errors.unit_id?.message}
              onChange={(picked) => {
                setUnit(picked);
                if (picked?.owner_names) form.setValue("payer", picked.owner_names);
              }}
            />
          )}
          <Input
            form={form}
            name="purpose"
            label={t("What for")}
            hint={t("Such as: Interior work in the kitchen.")}
          />
          <Input form={form} name="payer" label={t("Paid by")} />
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Input
              form={form}
              name="amount_minor"
              inputMode="decimal"
              label={t("Amount in {currency}", { currency: book.currency })}
            />
            <Input
              form={form}
              name="received_on"
              type="date"
              max={today()}
              label={t("Received on")}
            />
            <Select form={form} name="method" label={t("How")} options={choices(methods)} />
            <Select
              form={form}
              name="money_account_id"
              label={t("Arrived in")}
              empty={t("Choose one")}
              options={usable.map((account) => [account.id, accountName(account.name)])}
            />
          </div>
          <Input
            form={form}
            name="reference"
            label={
              form.watch("method") === "cheque" ? t("Cheque number") : t("Reference (optional)")
            }
          />
        </>
      )}
    </FormDialog>
  );
}

/** One deposit, laid out as its receipt. */
export function DepositDetails({ id }: { id: string }) {
  const { can, may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{ name: "return" | "keep" | "undo" }>();
  const office = seesDues(can);
  const query = useQuery({
    queryKey: ["deposit", id],
    queryFn: async () =>
      (await call(api.GET("/deposits/{depositId}", { params: { path: { depositId: id } } }))).data,
  });
  return (
    <>
      {office && <AccountsTabs />}
      <Loaded query={query}>
        {(deposit) => {
          const amount = (minor: number) => formatMoney(minor, deposit.currency);
          const waits = deposit.correction_id;
          const asks = may("finance.correction.request") && deposit.status === "received" && !waits;
          const untouched = deposit.held_minor === deposit.amount_minor;
          return (
            <>
              <div className="mb-6 flex flex-wrap items-center justify-between gap-x-6 gap-y-3 print:hidden">
                <Link href={office ? "/deposits" : "/my-bills"} className="link">
                  {office ? t("All deposits") : t("Your bills")}
                </Link>
                <div className="flex flex-wrap gap-3">
                  {asks && untouched && (
                    <Button onClick={() => show({ name: "undo" })}>{t("Undo this deposit")}</Button>
                  )}
                  {asks && deposit.held_minor > 0 && (
                    <>
                      <Button onClick={() => show({ name: "keep" })}>{t("Keep a part")}</Button>
                      <Button onClick={() => show({ name: "return" })}>{t("Pay back")}</Button>
                    </>
                  )}
                  <PrintButton />
                </div>
              </div>
              <div className="print:hidden">
                <Done message={done} />
                {office && waits && (
                  <div className="mb-6">
                    <Notice tone="warning">
                      {tx(
                        "A request about this deposit waits for a decision. <1>See the request</1>",
                        {},
                        {
                          1: (inner) => (
                            <Link href={`/corrections/${waits}`} className="link">
                              {inner}
                            </Link>
                          ),
                        },
                      )}
                    </Notice>
                  </div>
                )}
              </div>
              <Sheet
                issuer={deposit.issuer}
                logo={{ bookId: deposit.book_id, of: deposit.logo }}
                name={t("Deposit {number}", { number: deposit.number })}
                badge={[depositStatus(deposit), deposit.status === "reversed"]}
                facts={[
                  [t("Received from"), deposit.payer],
                  [t("For unit"), deposit.unit_code],
                  [t("What for"), deposit.purpose],
                  [t("Date"), formatDay(deposit.received_on)],
                  [
                    t("Paid by"),
                    [methods[deposit.method], deposit.reference].filter(Boolean).join(", "),
                  ],
                ]}
              >
                <Amounts
                  rows={[
                    { label: t("Amount received"), amount: amount(deposit.amount_minor) },
                    ...deposit.uses.map((use) => ({
                      label: (
                        <>
                          {use.kind === "deposit_return"
                            ? t("Paid back on {day}", { day: formatDate(use.at) })
                            : t("Kept by the society on {day}", { day: formatDate(use.at) })}
                          <span className="block text-sm text-muted-foreground">
                            {[use.method && methods[use.method], use.reference, use.reason]
                              .filter(Boolean)
                              .join(", ")}
                          </span>
                        </>
                      ),
                      amount: amount(-use.amount_minor),
                    })),
                    {
                      label: t("Still held"),
                      amount: amount(deposit.held_minor),
                      strong: true,
                    },
                  ]}
                />
                <p className="mt-6">
                  {deposit.status === "reversed"
                    ? t("This deposit was undone and no longer counts.")
                    : t("The society holds this money for you. It is no payment for a bill.")}
                </p>
              </Sheet>
              {office && deposit.recorded_by && (
                <div className="mt-8 print:hidden">
                  <Section title={t("In the books")}>
                    <ul className="space-y-2">
                      <li>
                        {t("{recorded_by} recorded it in “{money_account}”.", {
                          recorded_by: deposit.recorded_by,
                          money_account: deposit.money_account,
                        })}
                      </li>
                      {deposit.entry_id && can("finance.journal.view") && (
                        <li>
                          <Link href={`/entries/${deposit.entry_id}`} className="link">
                            {t("Its entry")}
                          </Link>
                        </li>
                      )}
                    </ul>
                  </Section>
                </div>
              )}
              {open?.name === "return" && (
                <PayBack
                  kind="deposit_return"
                  of={{ ...deposit, left_minor: deposit.held_minor }}
                  name={`deposit ${deposit.number}`}
                  onClose={close}
                  onDone={finish}
                >
                  <p>
                    {t(
                      "{value} is still held. Send the money only after someone else has approved it.",
                      { value: amount(deposit.held_minor) },
                    )}
                  </p>
                </PayBack>
              )}
              {open?.name === "keep" && (
                <KeepDeposit deposit={deposit} onClose={close} onDone={finish} />
              )}
              {open?.name === "undo" && (
                <AskToUndo
                  bookId={deposit.book_id}
                  kind="deposit"
                  subjectId={deposit.id}
                  title={t("Undo deposit {number}?", { number: deposit.number })}
                  onClose={close}
                  onDone={finish}
                >
                  <p>
                    {t("Such as for a cheque that was returned, or a deposit of another unit.")}
                  </p>
                </AskToUndo>
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}
