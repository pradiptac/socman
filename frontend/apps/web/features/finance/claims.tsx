"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { z } from "zod";

import { Big } from "@/components/figures";
import { FileDialog } from "@/components/file-dialog";
import { ActionDialog, Done, FormDialog, Input, ReasonDialog, Select } from "@/components/forms";
import { OpenFile } from "@/components/open-file";
import {
  Badge,
  Button,
  Empty,
  Facts,
  Loaded,
  LoadMore,
  Notice,
  PageHeader,
  Panel,
  Prose,
} from "@/components/ui";
import { choices, codesOf } from "@/features/property/words";
import { api, call, type PaymentClaim, type PaymentClaimListItem } from "@/lib/api/client";
import { chosen, day, money, optionalText, text } from "@/lib/forms";
import { formatDateTime, formatDay, formatMoney, today, typedMoney } from "@/lib/format";
import { say, t, tx } from "@/lib/language";
import { seesDues } from "@/lib/navigation";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { usePages } from "@/lib/use-pages";
import { accountName } from "@/lib/standard-names";

import { useMoneyAccounts } from "./data";
import { AccountsTabs, InBook } from "./frame";
import { useBills } from "./lists";
import { billName, claimStatus, methods } from "./words";

/** What an owner can report. The office sees cash itself. */
const ways = {
  get upi() {
    return methods.upi;
  },
  get transfer() {
    return methods.transfer;
  },
  get cheque() {
    return methods.cheque;
  },
};

export function useClaims(
  bookId: string | null,
  filter: { waiting?: true; mine?: true },
  enabled = true,
) {
  return usePages(
    ["payment-claims", bookId, filter],
    (cursor) =>
      call(
        api.GET("/books/{bookId}/payment-claims", {
          params: { path: { bookId: bookId! }, query: { ...filter, cursor } },
        }),
      ),
    enabled && !!bookId,
  );
}

type Unit = { id: string; code: string };

const claimForm = (currency: string) =>
  z.object({
    unit_id: chosen(say("Choose a unit.")),
    invoice_id: z.string().transform((value) => value || null),
    method: z.enum(codesOf(ways)),
    reference: text(80),
    paid_on: day,
    amount_minor: money(currency),
    note: optionalText(500),
  });

/** For an owner who has paid. It counts once the office has found the money. */
export function ReportPayment({
  bookId,
  currency,
  units,
  bill,
  onClose,
  onDone,
}: {
  bookId: string;
  currency: string;
  /** Those that the person owns. */
  units: Unit[];
  /** The bill that was paid, if they came from one. */
  bill?: { id: string; unit_id: string; open_minor: number };
  onClose: () => void;
  onDone: (id: string) => unknown;
}) {
  const [unit, setUnit] = useState(bill?.unit_id ?? (units.length === 1 ? units[0]!.id : ""));
  const bills = useBills(unit ? bookId : null, { unit_id: unit, state: "open", mine: true });
  // The choices have to be there before the form names one of them.
  if (unit && bill && !bills.data) return null;
  return (
    <FormDialog
      title={t("Report a payment")}
      schema={claimForm(currency)}
      defaults={{
        unit_id: unit,
        invoice_id: bill?.id ?? "",
        method: "upi",
        reference: "",
        paid_on: today(),
        amount_minor: bill ? typedMoney(bill.open_minor, currency) : "",
        note: "",
      }}
      save={t("Send to the office")}
      onClose={onClose}
      onSave={async (body, key) => {
        const { data } = await call(
          api.POST("/books/{bookId}/payment-claims", {
            params: { path: { bookId }, header: { "Idempotency-Key": key } },
            body,
          }),
        );
        onDone(data.id);
      }}
    >
      {(form) => (
        <>
          <p>
            {t(
              "Pay first, then tell the office here. It counts once the office has found the money in the bank.",
            )}
          </p>
          {units.length > 1 && (
            <Select
              form={form}
              name="unit_id"
              label={t("Unit")}
              empty={t("Choose one")}
              options={units.map((each) => [each.id, each.code])}
              onPick={(picked) => {
                setUnit(picked);
                form.setValue("invoice_id", "");
              }}
            />
          )}
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Select form={form} name="method" label={t("How")} options={choices(ways)} />
            <Input form={form} name="paid_on" type="date" max={today()} label={t("Paid on")} />
          </div>
          <Input
            form={form}
            name="reference"
            label={
              form.watch("method") === "cheque" ? t("Cheque number") : t("Number of the transfer")
            }
            hint={
              form.watch("method") === "cheque"
                ? undefined
                : t("Your app or bank shows it, as UTR or reference number.")
            }
          />
          <Input
            form={form}
            name="amount_minor"
            inputMode="decimal"
            label={t("Amount in {currency}", { currency })}
          />
          {!!bills.data?.length && (
            <Select
              form={form}
              name="invoice_id"
              label={t("For")}
              empty={t("The oldest bill first")}
              options={bills.data.map((each) => [
                each.id,
                t("{value}, {left} left", {
                  value: billName(each),
                  left: formatMoney(each.open_minor, currency),
                }),
              ])}
            />
          )}
          <Input form={form} name="note" label={t("Note for the office (optional)")} />
          <p className="text-sm text-muted-foreground">
            {t("You can add a photo on the next screen.")}
          </p>
        </>
      )}
    </FormDialog>
  );
}

export function ClaimTable({
  rows,
  currency,
  office = false,
  empty,
}: {
  rows: PaymentClaimListItem[];
  currency: string;
  office?: boolean;
  empty: string;
}) {
  if (rows.length === 0) return <Empty>{empty}</Empty>;
  return (
    <table className="table">
      <thead>
        <tr>
          <th scope="col">{t("Number of the transfer")}</th>
          <th scope="col">{t("Unit")}</th>
          {office && <th scope="col">{t("Reported by")}</th>}
          <th scope="col">{t("Paid on")}</th>
          <th scope="col">{t("Status")}</th>
          <th scope="col" className="amount">
            {t("Amount")}
          </th>
        </tr>
      </thead>
      <tbody>
        {rows.map((claim) => (
          <tr key={claim.id}>
            <td>
              <Link href={`/payment-reports/${claim.id}`} className="link break-all">
                {claim.reference}
              </Link>
              <span className="text-sm text-muted-foreground"> {methods[claim.method]}</span>
            </td>
            <td data-label={t("Unit")}>{claim.unit_code}</td>
            {office && <td data-label={t("Reported by")}>{claim.reported_by}</td>}
            <td data-label={t("Paid on")}>{formatDay(claim.paid_on)}</td>
            <td data-label={t("Status")}>
              <Badge attention={claim.status === (office ? "reported" : "declined")}>
                {claimStatus[claim.status]}
              </Badge>
            </td>
            <td data-label={t("Amount")} className="amount">
              {formatMoney(claim.amount_minor, currency)}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

/** What owners say they have paid, for the office. */
export function PaymentReports() {
  const [all, setAll] = useState(false);
  return (
    <InBook title={t("Reported payments")}>
      {(book) => (
        <>
          <PageHeader
            title={t("Reported payments")}
            intro={t(
              "What owners say they have paid. Compare each with the bank, then confirm it. Only then does it count.",
            )}
            action={
              <Link href="/payments" className="link">
                {t("All payments")}
              </Link>
            }
          />
          <label className="mb-4 flex min-h-11 items-center gap-2">
            <input
              type="checkbox"
              className="size-5"
              checked={all}
              onChange={(event) => setAll(event.target.checked)}
            />
            {t("Show those that were dealt with as well")}
          </label>
          <Reported bookId={book.id} currency={book.currency} all={all} />
        </>
      )}
    </InBook>
  );
}

function Reported({ bookId, currency, all }: { bookId: string; currency: string; all: boolean }) {
  const claims = useClaims(bookId, all ? {} : { waiting: true });
  return (
    <Loaded query={claims}>
      {(rows) => (
        <Panel>
          <ClaimTable
            rows={rows}
            currency={currency}
            office
            empty={all ? t("Nobody has reported a payment yet.") : t("No reported payment waits.")}
          />
          <LoadMore query={claims} words={t("Show earlier ones")} />
        </Panel>
      )}
    </Loaded>
  );
}

/** Tells the office that something waits, on the screens where they look for money. */
export function ReportsWaiting({ bookId }: { bookId: string }) {
  const { may } = useCurrent();
  const claims = useClaims(bookId, { waiting: true }, may("finance.payment.record"));
  if (!claims.data?.length) return null;
  return (
    <div className="mb-6">
      <Notice tone="warning">
        {tx(
          "Owners reported payments that nobody has compared with the bank yet. <1>Look at them</1>",
          {},
          {
            1: (inner) => (
              <Link href="/payment-reports" className="link">
                {inner}
              </Link>
            ),
          },
        )}
      </Notice>
    </div>
  );
}

const outcomes = (claim: PaymentClaim) => {
  const values = {
    name: claim.decided_by ?? t("The office"),
    day: claim.decided_at ? formatDateTime(claim.decided_at) : "",
    reason: claim.reason ?? "",
  };
  switch (claim.status) {
    case "reported":
      return t("It counts once the office has found the money in the bank.");
    case "confirmed":
      return t("{name} found the money and recorded it on {day}.", values);
    case "declined":
      return t("{name} did not find the money, {day}: {reason}", values);
    case "withdrawn":
      return t("{name} took it back on {day}.", values);
  }
};

export function ClaimDetails({ id }: { id: string }) {
  const { can, may } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<{
    name: "confirm" | "decline" | "withdraw" | "photo";
  }>();
  const office = seesDues(can);
  const params = { path: { paymentClaimId: id } };
  const query = useQuery({
    queryKey: ["payment-claim", id],
    queryFn: async () => (await call(api.GET("/payment-claims/{paymentClaimId}", { params }))).data,
  });
  return (
    <>
      {office && <AccountsTabs />}
      <Loaded query={query}>
        {(claim) => {
          const waits = claim.status === "reported";
          const reports = waits && claim.mine && may("finance.payment.report");
          const decides = waits && may("finance.payment.record");
          const amount = formatMoney(claim.amount_minor, claim.currency);
          return (
            <>
              <p className="mb-4">
                <Link href={office ? "/payment-reports" : "/my-bills"} className="link">
                  {office ? t("Reported payments") : t("Your bills")}
                </Link>
              </p>
              <PageHeader
                title={t("Payment for {unit_code}", { unit_code: claim.unit_code })}
                intro={t("{name} reported it on {day}.", {
                  name: claim.reported_by,
                  day: formatDateTime(claim.reported_at),
                })}
                action={
                  <div className="flex flex-wrap gap-3">
                    {reports && (
                      <Button onClick={() => show({ name: "withdraw" })}>{t("Take back")}</Button>
                    )}
                    {reports && !claim.has_photo && (
                      <Button variant="primary" onClick={() => show({ name: "photo" })}>
                        <Plus aria-hidden />
                        {t("Add a photo")}
                      </Button>
                    )}
                    {decides && (
                      <>
                        <Button onClick={() => show({ name: "decline" })}>
                          {t("It did not arrive")}
                        </Button>
                        <Button variant="primary" onClick={() => show({ name: "confirm" })}>
                          {t("It arrived")}
                        </Button>
                      </>
                    )}
                  </div>
                }
              />
              <Done message={done} />
              <Panel className="space-y-5 p-6">
                <p className="flex flex-wrap items-center gap-x-4 gap-y-2">
                  <Big className="text-4xl">{amount}</Big>
                  <Badge attention={waits || claim.status === "declined"}>
                    {claimStatus[claim.status]}
                  </Badge>
                </p>
                <p>{outcomes(claim)}</p>
                <Facts
                  items={[
                    [t("Paid on"), formatDay(claim.paid_on)],
                    [t("How"), methods[claim.method]],
                    [
                      claim.method === "cheque" ? t("Cheque number") : t("Number of the transfer"),
                      <span key="number" className="break-all">
                        {claim.reference}
                      </span>,
                    ],
                    [
                      t("For"),
                      claim.invoice_id ? (
                        <Link key="bill" href={`/bills/${claim.invoice_id}`} className="link">
                          {t("Bill {number}", { number: claim.invoice_label })}
                        </Link>
                      ) : (
                        t("The oldest bill first")
                      ),
                    ],
                  ]}
                />
                {claim.note && <Prose>{claim.note}</Prose>}
                <p className="flex flex-wrap items-center gap-x-6 gap-y-2">
                  {claim.has_photo && (
                    <OpenFile
                      words={t("Open the photo")}
                      read={() =>
                        call(api.GET("/payment-claims/{paymentClaimId}/photo", { params }))
                      }
                    />
                  )}
                  {claim.payment_id && (
                    <Link href={`/payments/${claim.payment_id}`} className="link">
                      {t("Open the receipt")}
                    </Link>
                  )}
                </p>
              </Panel>
              {open?.name === "confirm" && (
                <Confirm claim={claim} onClose={close} onDone={finish} />
              )}
              {open?.name === "decline" && (
                <ReasonDialog
                  title={t("The money did not arrive?")}
                  confirm={t("It did not arrive")}
                  onClose={close}
                  onSave={async (reason) => {
                    await call(
                      api.POST("/payment-claims/{paymentClaimId}/decline", {
                        params,
                        body: { reason },
                      }),
                    );
                    await finish(t("The owner gets a message with your reason."));
                  }}
                >
                  <p>{t("The bill stays open. The owner can read your reason.")}</p>
                </ReasonDialog>
              )}
              {open?.name === "withdraw" && (
                <ActionDialog
                  title={t("Take this report back?")}
                  confirm={t("Take back")}
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/payment-claims/{paymentClaimId}/withdraw", { params }));
                    await finish(t("The report was taken back."));
                  }}
                >
                  <p>{t("The office no longer looks for this money. You can report it again.")}</p>
                </ActionDialog>
              )}
              {open?.name === "photo" && (
                <FileDialog
                  title={t("Add a photo")}
                  save={t("Add photo")}
                  kind="photo"
                  onClose={close}
                  onSend={async (form) => {
                    await call(
                      api.PUT("/payment-claims/{paymentClaimId}/photo", {
                        params,
                        body: { file: "" }, // The type describes a file as text. The form is what is sent.
                        bodySerializer: () => form,
                      }),
                    );
                    await finish(t("The photo was added."));
                  }}
                >
                  <p>
                    {t(
                      "Such as a picture of the screen of your app, with the number of the transfer.",
                    )}
                  </p>
                </FileDialog>
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}

const arrivedForm = (currency: string) =>
  z.object({
    money_account_id: chosen(t("Choose where the money arrived.")),
    received_on: day,
    amount_minor: money(currency),
  });

function Confirm({
  claim,
  onClose,
  onDone,
}: {
  claim: PaymentClaim;
  onClose: () => void;
  onDone: (message: string) => Promise<unknown>;
}) {
  const accounts = useMoneyAccounts(claim.book_id);
  if (!accounts.data) return null;
  const usable = accounts.data.filter((account) => account.status === "active");
  const banks = usable.filter((account) => account.kind === "bank");
  return (
    <FormDialog
      title={t("The money arrived?")}
      schema={arrivedForm(claim.currency)}
      defaults={{
        money_account_id: banks.length === 1 ? banks[0]!.id : "",
        received_on: claim.paid_on,
        amount_minor: typedMoney(claim.amount_minor, claim.currency),
      }}
      save={t("Record payment")}
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/payment-claims/{paymentClaimId}/confirm", {
            params: { path: { paymentClaimId: claim.id } },
            body,
          }),
        );
        await onDone(t("The payment was recorded. The owner gets the receipt."));
      }}
    >
      {(form) => (
        <>
          <p>
            {tx(
              "Look for <1>{reference}</1> on the statement of the bank. A photo alone proves nothing.",
              { reference: claim.reference },
              { 1: (inner) => <span className="font-semibold break-all">{inner}</span> },
            )}
          </p>
          <Select
            form={form}
            name="money_account_id"
            label={t("Arrived in")}
            empty={t("Choose one")}
            options={usable.map((account) => [account.id, accountName(account.name)])}
          />
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Input
              form={form}
              name="amount_minor"
              inputMode="decimal"
              label={t("Amount in {currency}", { currency: claim.currency })}
            />
            <Input form={form} name="received_on" type="date" label={t("Received on")} />
          </div>
        </>
      )}
    </FormDialog>
  );
}
