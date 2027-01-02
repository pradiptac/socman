"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import { useState, type ReactNode } from "react";
import { z } from "zod";

import { FileDialog } from "@/components/file-dialog";
import {
  ActionDialog,
  Done,
  FormDialog,
  Input,
  ReasonDialog,
  Select,
  TextArea,
  type Form,
} from "@/components/forms";
import { OpenFile } from "@/components/open-file";
import {
  Badge,
  Button,
  Empty,
  Facts,
  Loaded,
  Notice,
  PageHeader,
  Panel,
  Prose,
  Section,
} from "@/components/ui";
import { useMoneyAccounts } from "@/features/finance/data";
import { useTaxes } from "@/features/finance/taxes";
import { methods } from "@/features/finance/words";
import {
  api,
  call,
  type PurchaseOrder,
  type PurchasingPlace,
  type VendorBill,
  type VendorBillListItem,
  type VendorContract,
} from "@/lib/api/client";
import { chosen, day, minorUnits, money, optionalMoney, optionalText, text } from "@/lib/forms";
import { formatDay, formatMoney, formatShare, today, typedMoney } from "@/lib/format";
import { t, tx } from "@/lib/language";
import { useCurrent } from "@/lib/session";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";
import { accountName } from "@/lib/standard-names";

import { useOptions, usePlaces, useVendorBills } from "./data";
import {
  ApprovalSteps,
  Back,
  BudgetNote,
  Explained,
  Headline,
  InPlace,
  OpenOnly,
  PurchasingTabs,
  StateBadge,
} from "./frame";
import { approvalsFor, billState } from "./words";

export function Bills() {
  const { may } = usePlaces();
  const openNew = useOpenNew();
  const { open, show, close } = useDialogs<{ name: "add" }>();
  return (
    <InPlace title={t("Bills of vendors")}>
      {(place) => (
        <>
          <PageHeader
            title={t("Bills of vendors")}
            intro={t(
              "Someone approves each bill before it is paid. Then it counts in the accounts.",
            )}
            action={
              may("bill.record") && (
                <Button variant="primary" onClick={() => show({ name: "add" })}>
                  {t("Enter a bill")}
                </Button>
              )
            }
          />
          <BillList place={place} />
          {open && (
            <NewBill
              bookId={place.book_id}
              currency={place.currency}
              onClose={close}
              onDone={(id) => openNew(`/purchasing/bills/${id}`)}
            />
          )}
        </>
      )}
    </InPlace>
  );
}

function BillList({ place }: { place: PurchasingPlace }) {
  const [all, setAll] = useState(false);
  const bills = useVendorBills(place.book_id, { open: !all || undefined });
  return (
    <>
      <OpenOnly all={all} onChange={setAll} words={t("Show finished bills as well")} />
      <Loaded query={bills}>
        {(rows) => (
          <BillTable
            rows={rows}
            currency={place.currency}
            showVendor
            empty={all ? t("There is no bill yet.") : t("No bill is waiting or unpaid.")}
          />
        )}
      </Loaded>
    </>
  );
}

export function BillTable({
  rows,
  currency,
  showVendor = false,
  empty,
  action,
}: {
  rows: VendorBillListItem[];
  currency: string;
  showVendor?: boolean;
  empty: string;
  /** What vendors do with their own bills. They have no page for each. */
  action?: (bill: VendorBillListItem) => ReactNode;
}) {
  return (
    <Panel>
      {rows.length === 0 ? (
        <Empty>{empty}</Empty>
      ) : (
        <table className="table">
          <thead>
            <tr>
              <th scope="col">{t("Bill")}</th>
              {showVendor && <th scope="col">{t("Vendor")}</th>}
              <th scope="col">{t("Pay by")}</th>
              <th scope="col" className="amount">
                {t("Amount")}
              </th>
              <th scope="col" className="amount">
                {t("Paid")}
              </th>
              {action && (
                <th scope="col">
                  <span className="sr-only">{t("Actions")}</span>
                </th>
              )}
            </tr>
          </thead>
          <tbody>
            {rows.map((bill) => (
              <tr key={bill.id}>
                <td>
                  {action ? (
                    <span className="font-medium">{bill.vendor_number}</span>
                  ) : (
                    <Link href={`/purchasing/bills/${bill.id}`} className="link">
                      {bill.vendor_number}
                    </Link>
                  )}{" "}
                  <StateBadge state={billState(bill, today())} />
                  <p className="text-sm text-muted-foreground">{bill.description}</p>
                </td>
                {showVendor && <td data-label={t("Vendor")}>{bill.vendor_name}</td>}
                <td data-label={t("Pay by")}>{formatDay(bill.due_on)}</td>
                <td data-label={t("Amount")} className="amount">
                  {formatMoney(bill.total_minor, currency)}
                </td>
                <td data-label={t("Paid")} className="amount">
                  {formatMoney(bill.paid_minor, currency)}
                </td>
                {action && <td>{action(bill)}</td>}
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Panel>
  );
}

/** The fields that both sides fill in. */
export const billForm = (currency: string) => ({
  vendor_number: text(40),
  description: text(200),
  billed_on: day,
  due_on: day,
  total_minor: money(currency),
});

type BillSource =
  { kind: "order"; record: PurchaseOrder } | { kind: "contract"; record: VendorContract };

export function NewBill({
  bookId,
  currency,
  source,
  onClose,
  onDone,
}: {
  bookId: string;
  currency: string;
  /** What the bill is for. Without it somebody chooses the vendor and the budget. */
  source?: BillSource;
  onClose: () => void;
  onDone: (id: string) => unknown;
}) {
  const options = useOptions(bookId);
  const { place } = usePlaces(bookId);
  if (!options.data || !place) return null;
  const { vendors, accounts, resolutions } = options.data;
  const { rules } = place;
  const agreed =
    source?.kind === "order" ? source.record.total_minor : (source?.record.value_minor ?? 0);
  const left = Math.max(0, agreed - (source?.record.billed_minor ?? 0));
  return (
    <FormDialog
      title={t("Enter a bill")}
      schema={z.object({
        ...billForm(currency),
        vendor_id: chosen(t("Choose a vendor.")),
        account_id: source ? z.string() : chosen(t("Choose an account.")),
        resolution_id: z.string().transform((value) => value || null),
      })}
      defaults={{
        vendor_id: source?.record.vendor_id ?? "",
        vendor_number: "",
        description: source?.record.title ?? "",
        billed_on: today(),
        due_on: "",
        total_minor: source?.kind === "order" && left > 0 ? typedMoney(left, currency) : "",
        account_id: "",
        resolution_id: "",
      }}
      save={t("Save bill")}
      onClose={onClose}
      onSave={async (body, key) => {
        const { data } = await call(
          api.POST("/books/{bookId}/vendor-bills", {
            params: { path: { bookId }, header: { "Idempotency-Key": key } },
            body: {
              ...body,
              account_id: source ? null : body.account_id,
              order_id: source?.kind === "order" ? source.record.id : null,
              contract_id: source?.kind === "contract" ? source.record.id : null,
            },
          }),
        );
        onDone(data.id);
      }}
    >
      {(form) => {
        const total = minorUnits(form.watch("total_minor"), currency) ?? 0;
        return (
          <>
            {source ? (
              <p>
                {tx(
                  "From <1>{vendor_name}</1> for {value} {number}. Up to {left} can still be billed.",
                  {
                    vendor_name: source.record.vendor_name,
                    value: source.kind === "order" ? t("order") : t("contract"),
                    number: source.record.number,
                    left: formatMoney(left, currency),
                  },
                  { 1: (inner) => <strong>{inner}</strong> },
                )}
              </p>
            ) : (
              <>
                <p>{t("For something without an order or contract, such as electricity.")}</p>
                <Select
                  form={form}
                  name="vendor_id"
                  label={t("Vendor")}
                  empty={t("Choose one")}
                  options={vendors.map((vendor) => [vendor.id, vendor.name])}
                />
              </>
            )}
            <BillFields form={form} currency={currency} />
            {!source && (
              <Select
                form={form}
                name="account_id"
                label={t("Paid from the budget for")}
                empty={t("Choose one")}
                options={accounts.map((account) => [account.id, accountName(account.name)])}
              />
            )}
            {!source && approvalsFor(total, rules) === "resolution" && (
              <Select
                form={form}
                name="resolution_id"
                label={t("Resolution that allows this")}
                empty={t("Choose one")}
                options={resolutions.map((resolution) => [resolution.id, resolution.name])}
              />
            )}
          </>
        );
      }}
    </FormDialog>
  );
}

type BillFieldValues = {
  vendor_number: string;
  description: string;
  billed_on: string;
  due_on: string;
  total_minor: string;
};

export function BillFields<T extends BillFieldValues>({
  form: typedForm,
  currency,
}: {
  form: Form<T>;
  currency: string;
}) {
  const form = typedForm as unknown as Form<BillFieldValues>;
  return (
    <>
      <div className="grid items-end gap-4 sm:grid-cols-2">
        <Input form={form} name="vendor_number" label={t("Number on the bill")} />
        <Input
          form={form}
          name="total_minor"
          inputMode="decimal"
          label={t("Amount in {currency}, with taxes", { currency })}
        />
        <Input
          form={form}
          name="billed_on"
          type="date"
          max={today()}
          label={t("Date of the bill")}
        />
        <Input form={form} name="due_on" type="date" label={t("Pay by")} />
      </div>
      <Input form={form} name="description" label={t("What it is for")} />
    </>
  );
}

type Open =
  | { name: "file" | "approve" | "decline" | "withdraw" | "cancel" | "pay" }
  | { name: "undo"; payment: VendorBill["payments"][number] };

export function BillDetails({ id }: { id: string }) {
  const { can } = useCurrent();
  const { open, done, show, close, finish } = useDialogs<Open>();
  const params = { path: { billId: id } };
  const query = useQuery({
    queryKey: ["vendor-bill", id],
    queryFn: async () => (await call(api.GET("/vendor-bills/{billId}", { params }))).data,
  });
  const { may } = usePlaces(query.data?.book_id);
  return (
    <>
      <PurchasingTabs bookId={query.data?.book_id} />
      <Loaded query={query}>
        {(bill) => {
          const waiting = bill.status === "waiting";
          const left = bill.total_minor - bill.paid_minor;
          const payable = bill.status === "approved" && left > 0;
          const amount = (minor: number) => formatMoney(minor, bill.currency);
          return (
            <>
              <Back href="/purchasing/bills">{t("All bills of vendors")}</Back>
              <PageHeader
                title={t("Bill {vendor_number}", { vendor_number: bill.vendor_number })}
                intro={`${bill.description}. ${bill.by_vendor ? t("Sent by the vendor.") : t("Entered by {created_by}.", { created_by: bill.created_by ?? t("someone") })}`}
                action={
                  <div className="flex flex-wrap gap-3">
                    {waiting && may("bill.record") && !bill.by_vendor && (
                      <Button onClick={() => show({ name: "withdraw" })}>{t("Take back")}</Button>
                    )}
                    {bill.approval.can_decide && (
                      <>
                        <Button onClick={() => show({ name: "decline" })}>
                          {t("Do not approve")}
                        </Button>
                        {bill.file_name && (
                          <Button variant="primary" onClick={() => show({ name: "approve" })}>
                            {t("Approve")}
                          </Button>
                        )}
                      </>
                    )}
                    {bill.status === "approved" &&
                      bill.paid_minor === 0 &&
                      !bill.created_by_you &&
                      may("bill.approve") && (
                        <Button onClick={() => show({ name: "cancel" })}>
                          {t("Cancel the bill")}
                        </Button>
                      )}
                    {payable && may("bill.pay") && !bill.bank_waiting && (
                      <Button variant="primary" onClick={() => show({ name: "pay" })}>
                        <Plus aria-hidden />
                        {t("Record a payment")}
                      </Button>
                    )}
                  </div>
                }
              />
              <Done message={done} />
              <div className="space-y-8">
                {waiting && !bill.file_name && (
                  <Notice tone="warning">
                    <p>{t("The bill itself is missing. Nobody can approve it without.")}</p>
                    {may("bill.record") && (
                      <Button variant="quiet" onClick={() => show({ name: "file" })}>
                        {t("Add a photo or PDF")}
                      </Button>
                    )}
                  </Notice>
                )}
                {bill.mismatch_minor > 0 && waiting && (
                  <Notice tone="warning">
                    {t(
                      "This is {value} more than what has arrived so far. Who approves it writes down why.",
                      { value: amount(bill.mismatch_minor) },
                    )}
                  </Notice>
                )}
                {payable && bill.bank_waiting && (
                  <Notice tone="warning">
                    {tx(
                      "New bank details of this vendor wait for approval. Nothing is paid until someone has checked them. <1>See the vendor</1>",
                      {},
                      {
                        1: (inner) => (
                          <Link href={`/purchasing/vendors/${bill.vendor_id}`} className="link">
                            {inner}
                          </Link>
                        ),
                      },
                    )}
                  </Notice>
                )}
                <Panel className="space-y-5 p-6">
                  <Headline
                    minor={bill.total_minor}
                    currency={bill.currency}
                    state={billState(bill, today())}
                  >
                    {bill.file_name && (
                      <OpenFile
                        words={t("Open the bill")}
                        read={() => call(api.GET("/vendor-bills/{billId}/file", { params }))}
                      />
                    )}
                  </Headline>
                  {bill.reason && <Prose>{bill.reason}</Prose>}
                  <Facts items={factsOf(bill, can("finance.journal.view"))} />
                  {bill.mismatch_reason && (
                    <Explained title={t("Why more than has arrived")}>
                      {bill.mismatch_reason}
                    </Explained>
                  )}
                  {waiting && (
                    <BudgetNote
                      budget={bill.budget}
                      account={accountName(bill.account_name)}
                      currency={bill.currency}
                    />
                  )}
                </Panel>
                {(bill.payments.length > 0 || bill.status === "approved") && (
                  <Section title={t("Payments")}>
                    <Payments
                      bill={bill}
                      undo={
                        may("bill.pay") ? (payment) => show({ name: "undo", payment }) : undefined
                      }
                    />
                  </Section>
                )}
                <ApprovalSteps approval={bill.approval} bookId={bill.book_id} waiting={waiting} />
              </div>
              {open?.name === "file" && (
                <FileDialog
                  title={t("Add the bill")}
                  save={t("Add file")}
                  onClose={close}
                  onSend={async (form) => {
                    await call(
                      api.POST("/vendor-bills/{billId}/file", {
                        params,
                        body: { file: "" }, // The form is what is sent.
                        bodySerializer: () => form,
                      }),
                    );
                    await finish(t("The bill was added. Now someone can approve it."));
                  }}
                />
              )}
              {open?.name === "approve" && <Approve bill={bill} onClose={close} onDone={finish} />}
              {open?.name === "decline" && (
                <ReasonDialog
                  title={t("Do not approve this bill?")}
                  confirm={t("Do not approve")}
                  onClose={close}
                  onSave={async (reason) => {
                    await call(
                      api.POST("/vendor-bills/{billId}/decline", { params, body: { reason } }),
                    );
                    await finish(t("The bill was not approved."));
                  }}
                />
              )}
              {open?.name === "withdraw" && (
                <ActionDialog
                  title={t("Take back this bill?")}
                  confirm={t("Take back")}
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/vendor-bills/{billId}/withdraw", { params }));
                    await finish(t("The bill was taken back."));
                  }}
                >
                  <p>{t("Use this when something was entered wrongly. Then enter it again.")}</p>
                </ActionDialog>
              )}
              {open?.name === "cancel" && (
                <ReasonDialog
                  title={t("Cancel this bill?")}
                  confirm={t("Cancel the bill")}
                  onClose={close}
                  onSave={async (reason) => {
                    await call(
                      api.POST("/vendor-bills/{billId}/cancel", { params, body: { reason } }),
                    );
                    await finish(t("The bill was cancelled."));
                  }}
                >
                  <p>{t("A second entry in the accounts takes back the first one.")}</p>
                </ReasonDialog>
              )}
              {open?.name === "pay" && <Pay bill={bill} onClose={close} onDone={finish} />}
              {open?.name === "undo" && (
                <ReasonDialog
                  title={t("Undo the payment of {value}?", {
                    value: amount(open.payment.amount_minor),
                  })}
                  confirm={t("Undo the payment")}
                  onClose={close}
                  onSave={async (reason) => {
                    await call(
                      api.POST("/vendor-payments/{paymentId}/undo", {
                        params: { path: { paymentId: open.payment.id } },
                        body: { reason },
                      }),
                    );
                    await finish(t("The payment was undone."));
                  }}
                >
                  <p>{t("For a payment that was entered by mistake or that came back.")}</p>
                </ReasonDialog>
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}

function factsOf(bill: VendorBill, seesEntries: boolean): [string, ReactNode][] {
  const facts: [string, ReactNode][] = [
    [
      t("Vendor"),
      <Link key="vendor" href={`/purchasing/vendors/${bill.vendor_id}`} className="link">
        {bill.vendor_name}
      </Link>,
    ],
    [t("Date of the bill"), formatDay(bill.billed_on)],
    [t("Pay by"), formatDay(bill.due_on)],
    [t("Budget"), accountName(bill.account_name)],
  ];
  if (bill.order_id) {
    facts.push([
      t("For"),
      <Link key="order" href={`/purchasing/orders/${bill.order_id}`} className="link">
        {t("Order {order_number}", { order_number: bill.order_number })}
      </Link>,
    ]);
  }
  if (bill.contract_id) {
    facts.push([
      t("For"),
      <Link key="contract" href={`/purchasing/contracts/${bill.contract_id}`} className="link">
        {t("Contract {contract_number}", { contract_number: bill.contract_number })}
      </Link>,
    ]);
  }
  if (bill.resolution) facts.push([t("Resolution"), bill.resolution]);
  if (bill.entry_id && seesEntries) {
    facts.push([
      t("Accounts"),
      <Link key="entry" href={`/entries/${bill.entry_id}`} className="link">
        {t("Open the entry")}
      </Link>,
    ]);
  }
  return facts;
}

function Payments({
  bill,
  undo,
}: {
  bill: VendorBill;
  undo?: (payment: VendorBill["payments"][number]) => void;
}) {
  if (bill.payments.length === 0) {
    return (
      <Panel>
        <Empty>{t("Nothing was paid yet.")}</Empty>
      </Panel>
    );
  }
  return (
    <Panel>
      <table className="table">
        <thead>
          <tr>
            <th scope="col">{t("Day")}</th>
            <th scope="col">{t("How")}</th>
            <th scope="col">{t("Recorded by")}</th>
            <th scope="col" className="amount">
              {t("Amount")}
            </th>
            {undo && (
              <th scope="col">
                <span className="sr-only">{t("Actions")}</span>
              </th>
            )}
          </tr>
        </thead>
        <tbody>
          {bill.payments.map((payment) => (
            <tr key={payment.id}>
              <td>
                {formatDay(payment.paid_on)}{" "}
                {payment.kind === "undo" && <Badge>{t("Undoes a payment")}</Badge>}
                {payment.undone && <Badge>{t("Undone")}</Badge>}
              </td>
              <td data-label={t("How")}>
                {t("{method} from {money_account}{bank_ending}", {
                  method: methods[payment.method],
                  money_account: payment.money_account,
                  bank_ending:
                    payment.bank_ending &&
                    t(" to the account ending in {bank_ending}", {
                      bank_ending: payment.bank_ending,
                    }),
                })}
                {payment.reference && (
                  <span className="block text-sm text-muted-foreground">
                    {t("Reference {reference}", { reference: payment.reference })}
                  </span>
                )}
                {payment.reason && <span className="block text-sm">{payment.reason}</span>}
              </td>
              <td data-label={t("Recorded by")}>{payment.recorded_by ?? t("Someone")}</td>
              <td data-label={t("Amount")} className="amount">
                {payment.kind === "undo" && "−"}
                {formatMoney(payment.amount_minor, bill.currency)}
                {payment.withheld_minor > 0 && (
                  <span className="text-sm text-muted-foreground sm:block">
                    {" "}
                    {t("of which {withheld_minor} tax kept back", {
                      withheld_minor: formatMoney(payment.withheld_minor, bill.currency),
                    })}
                  </span>
                )}
              </td>
              {undo && (
                <td>
                  {payment.kind === "payment" && !payment.undone && !payment.by_you && (
                    <Button variant="quiet" onClick={() => undo(payment)}>
                      {t("Undo")}
                      <span className="sr-only"> {t("the payment")}</span>
                    </Button>
                  )}
                </td>
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </Panel>
  );
}

type Finish = (message: string) => unknown;

function Approve({
  bill,
  onClose,
  onDone,
}: {
  bill: VendorBill;
  onClose: () => void;
  onDone: Finish;
}) {
  const more = bill.mismatch_minor > 0;
  return (
    <FormDialog
      title={t("Approve this bill?")}
      schema={z.object({ mismatch_reason: more ? text(500) : optionalText(500) })}
      defaults={{ mismatch_reason: "" }}
      save={t("Approve")}
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/vendor-bills/{billId}/approve", {
            params: { path: { billId: bill.id } },
            body,
          }),
        );
        await onDone(t("You approved the bill."));
      }}
    >
      {(form) => (
        <>
          <p>
            {t(
              "{total_minor} to {vendor_name}. Compare it with the bill in the file. After the last approval, it can be paid.",
              {
                total_minor: formatMoney(bill.total_minor, bill.currency),
                vendor_name: bill.vendor_name,
              },
            )}
          </p>
          {more && (
            <TextArea
              form={form}
              name="mismatch_reason"
              label={t("Why more than has arrived?")}
              hint={t("It is {mismatch_minor} more.", {
                mismatch_minor: formatMoney(bill.mismatch_minor, bill.currency),
              })}
              rows={2}
            />
          )}
        </>
      )}
    </FormDialog>
  );
}

function Pay({ bill, onClose, onDone }: { bill: VendorBill; onClose: () => void; onDone: Finish }) {
  const accounts = useMoneyAccounts(bill.book_id);
  const usable = (accounts.data ?? []).filter((account) => account.status === "active");
  const left = bill.total_minor - bill.paid_minor;
  const to = bill.bank_details;
  // Only the society keeps taxes in its books, and only for those who read them.
  const { can } = useCurrent();
  const { place } = usePlaces(bill.book_id);
  const taxes = useTaxes(bill.book_id, place?.club_id === null && can("finance.report.view"));
  if (!accounts.data || taxes.isLoading) return null;
  const withheld = (taxes.data ?? []).filter(
    (tax) => tax.kind === "withheld" && tax.status === "active",
  );
  return (
    <FormDialog
      // An account that was approved a moment ago changes how one pays, so the form starts again.
      key={to ? to.ending : "none"}
      title={t("Record a payment")}
      schema={z
        .object({
          amount_minor: money(bill.currency).refine(
            (amount) => amount <= left,
            t("This is more than what is left to pay."),
          ),
          paid_on: day,
          method: z.enum(["transfer", "upi", "cheque", "cash", "other"]),
          money_account_id: chosen(t("Choose where the money came from.")),
          reference: optionalText(80),
          withheld_tax_id: z.string(),
          withheld_minor: optionalMoney(bill.currency),
        })
        .refine((values) => !values.withheld_tax_id || values.withheld_minor, {
          path: ["withheld_minor"],
          message: t("Enter how much was kept back."),
        })
        .refine(
          (values) =>
            !values.withheld_tax_id ||
            !values.withheld_minor ||
            values.withheld_minor < values.amount_minor,
          { path: ["withheld_minor"], message: t("This is as much as the whole payment.") },
        )}
      defaults={{
        withheld_tax_id: "",
        withheld_minor: "",
        amount_minor: typedMoney(left, bill.currency),
        paid_on: today(),
        method: to ? "transfer" : "cheque",
        money_account_id: usable.length === 1 ? usable[0]!.id : "",
        reference: "",
      }}
      save={t("Save payment")}
      onClose={onClose}
      onSave={async ({ withheld_tax_id, withheld_minor, ...payment }, key) => {
        const body = withheld_tax_id
          ? { ...payment, withheld_tax_id, withheld_minor: withheld_minor ?? 0 }
          : payment;
        await call(
          api.POST("/vendor-bills/{billId}/payments", {
            params: { path: { billId: bill.id }, header: { "Idempotency-Key": key } },
            body,
          }),
        );
        await onDone(t("The payment was saved. The vendor was told."));
      }}
    >
      {(form) => (
        <>
          <p>{t("This records money that you have already paid. It does not move any.")}</p>
          {to ? (
            <Notice>
              {tx(
                "Approved account: {holder}, {bank_name}, {bank_code}, ending in <1>{ending}</1>. Do not pay to another one.",
                {
                  holder: to.holder,
                  bank_name: to.bank_name,
                  bank_code: to.bank_code,
                  ending: to.ending,
                },
                { 1: (inner) => <strong>{inner}</strong> },
              )}
            </Notice>
          ) : (
            <Notice tone="warning">
              {t("This vendor has no approved bank details, so a bank transfer is not possible.")}
            </Notice>
          )}
          <div className="grid items-end gap-4 sm:grid-cols-2">
            <Input
              form={form}
              name="amount_minor"
              inputMode="decimal"
              label={t("Amount in {currency}", { currency: bill.currency })}
            />
            <Input form={form} name="paid_on" type="date" max={today()} label={t("Paid on")} />
            <Select
              form={form}
              name="method"
              label={t("How")}
              options={Object.entries(methods).filter(([kind]) => to || kind !== "transfer")}
            />
            <Select
              form={form}
              name="money_account_id"
              label={t("From")}
              empty={t("Choose one")}
              options={usable.map((account) => [account.id, accountName(account.name)])}
            />
          </div>
          <Input form={form} name="reference" label={t("Reference (optional)")} />
          {withheld.length > 0 && (
            <div className="grid items-end gap-4 sm:grid-cols-2">
              <Select
                form={form}
                name="withheld_tax_id"
                label={t("Tax kept back")}
                empty={t("None")}
                options={withheld.map((tax) => [
                  tax.id,
                  `${tax.name}, ${formatShare(tax.rate_basis_points)}`,
                ])}
              />
              {form.watch("withheld_tax_id") && (
                <Input
                  form={form}
                  name="withheld_minor"
                  inputMode="decimal"
                  label={t("Kept back in {currency}", { currency: bill.currency })}
                />
              )}
            </div>
          )}
          {form.watch("withheld_tax_id") && (
            <p className="text-sm text-muted-foreground">
              {t(
                "The amount above settles the bill. The vendor gets it without the part kept back, which the society owes to the tax office. Your tax adviser says on which amount it is worked out.",
              )}
            </p>
          )}
        </>
      )}
    </FormDialog>
  );
}
