"use client";

import { Plus } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import Link from "next/link";
import type { ReactNode } from "react";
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
} from "@/components/forms";
import { OpenFile } from "@/components/open-file";
import {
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
import {
  api,
  call,
  type PurchasingPlace,
  type VendorContract,
  type VendorContractListItem,
} from "@/lib/api/client";
import { chosen, day, minorUnits, money, optionalText, text, wholeNumber } from "@/lib/forms";
import { formatDay, formatMoney, today, typedMoney } from "@/lib/format";
import { t, tx } from "@/lib/language";
import { useDialogs } from "@/lib/use-dialogs";
import { useOpenNew } from "@/lib/use-open-new";
import { accountName } from "@/lib/standard-names";

import { BillTable, NewBill } from "./bills";
import { useOptions, usePlaces, useVendorBills } from "./data";
import {
  ApprovalSteps,
  Back,
  BudgetNote,
  Headline,
  InPlace,
  PurchasingTabs,
  StateBadge,
} from "./frame";
import { approvalsFor, contractState } from "./words";

export function VendorContracts() {
  const { may } = usePlaces();
  const openNew = useOpenNew();
  const { open, show, close } = useDialogs<{ name: "add" }>();
  return (
    <InPlace title={t("Contracts")}>
      {(place) => (
        <>
          <PageHeader
            title={t("Contracts")}
            intro={t("Agreements that run for a time, such as cleaning or pest control.")}
            action={
              may("contract.manage") && (
                <Button variant="primary" onClick={() => show({ name: "add" })}>
                  <Plus aria-hidden />
                  {t("Add a contract")}
                </Button>
              )
            }
          />
          <ContractList place={place} />
          {open && (
            <ContractForm
              bookId={place.book_id}
              onClose={close}
              onDone={(id) => openNew(`/purchasing/contracts/${id}`)}
            />
          )}
        </>
      )}
    </InPlace>
  );
}

function ContractList({ place }: { place: PurchasingPlace }) {
  const contracts = useQuery({
    queryKey: ["vendor-contracts", place.book_id],
    queryFn: async () =>
      (
        await call(
          api.GET("/books/{bookId}/vendor-contracts", {
            params: { path: { bookId: place.book_id } },
          }),
        )
      ).data,
  });
  return (
    <Loaded query={contracts}>
      {(rows) => (
        <ContractTable
          rows={rows}
          currency={place.currency}
          name={(contract) => (
            <Link href={`/purchasing/contracts/${contract.id}`} className="link">
              {contract.title}
            </Link>
          )}
          showVendor
        />
      )}
    </Loaded>
  );
}

export function ContractTable({
  rows,
  currency,
  name,
  showVendor = false,
}: {
  rows: VendorContractListItem[];
  currency: string;
  name: (contract: VendorContractListItem) => ReactNode;
  showVendor?: boolean;
}) {
  return (
    <Panel>
      {rows.length === 0 ? (
        <Empty>{t("There is no contract yet.")}</Empty>
      ) : (
        <table className="table">
          <thead>
            <tr>
              <th scope="col">{t("Contract")}</th>
              {showVendor && <th scope="col">{t("Vendor")}</th>}
              <th scope="col">{t("From and to")}</th>
              <th scope="col" className="amount">
                {t("Worth")}
              </th>
              <th scope="col" className="amount">
                {t("Billed")}
              </th>
            </tr>
          </thead>
          <tbody>
            {rows.map((contract) => (
              <tr key={contract.id}>
                <td>
                  {name(contract)} <StateBadge state={contractState(contract, today())} />
                </td>
                {showVendor && <td data-label={t("Vendor")}>{contract.vendor_name}</td>}
                <td data-label={t("From and to")}>
                  {t("{starts_on} to {ended_on}", {
                    starts_on: formatDay(contract.starts_on),
                    ended_on: formatDay(contract.ended_on ?? contract.ends_on),
                  })}
                </td>
                <td data-label={t("Worth")} className="amount">
                  {formatMoney(contract.value_minor, currency)}
                </td>
                <td data-label={t("Billed")} className="amount">
                  {formatMoney(contract.billed_minor, currency)}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Panel>
  );
}

/** The time right after a contract, just as long. A year stays a year, apart from leap days. */
function afterwards(from: string, to: string): [string, string] {
  const start = new Date(to);
  start.setUTCDate(start.getUTCDate() + 1);
  const length = Date.parse(to) - Date.parse(from);
  return [start, new Date(start.getTime() + length)].map((d) => d.toISOString().slice(0, 10)) as [
    string,
    string,
  ];
}

function ContractForm({
  bookId,
  renews,
  onClose,
  onDone,
}: {
  bookId: string;
  renews?: VendorContract;
  onClose: () => void;
  onDone: (id: string) => unknown;
}) {
  const options = useOptions(bookId);
  const { place } = usePlaces(bookId);
  if (!options.data || !place) return null;
  const { vendors, accounts, resolutions } = options.data;
  const { currency, rules } = place;
  const [starts, ends] = renews ? afterwards(renews.starts_on, renews.ends_on) : ["", ""];
  return (
    <FormDialog
      title={renews ? t("Renew this contract") : t("Add a contract")}
      schema={z
        .object({
          vendor_id: chosen(t("Choose a vendor.")),
          title: text(160),
          terms: optionalText(5000),
          starts_on: day,
          ends_on: day,
          value_minor: money(currency),
          account_id: chosen(t("Choose an account.")),
          reminder_days: wholeNumber(365),
          resolution_id: z.string().transform((value) => value || null),
        })
        .refine((v) => v.ends_on >= v.starts_on, {
          path: ["ends_on"],
          message: t("Choose a day that is not before the first one."),
        })}
      defaults={{
        vendor_id: renews?.vendor_id ?? "",
        title: renews?.title ?? "",
        terms: renews?.terms ?? "",
        starts_on: starts,
        ends_on: ends,
        value_minor: renews ? typedMoney(renews.value_minor, currency) : "",
        account_id: renews?.account_id ?? "",
        reminder_days: String(renews?.reminder_days ?? 60),
        resolution_id: "",
      }}
      save={t("Send for approval")}
      onClose={onClose}
      onSave={async (body, key) => {
        const { data } = await call(
          api.POST("/books/{bookId}/vendor-contracts", {
            params: { path: { bookId }, header: { "Idempotency-Key": key } },
            body: { ...body, renews_id: renews?.id ?? null },
          }),
        );
        onDone(data.id);
      }}
    >
      {(form) => {
        const worth = minorUnits(form.watch("value_minor"), currency) ?? 0;
        return (
          <>
            <Select
              form={form}
              name="vendor_id"
              label={t("Vendor")}
              empty={t("Choose one")}
              options={vendors.map((vendor) => [vendor.id, vendor.name])}
            />
            <Input form={form} name="title" label={t("What it is for")} />
            <div className="grid items-end gap-4 sm:grid-cols-2">
              <Input form={form} name="starts_on" type="date" label={t("From")} />
              <Input form={form} name="ends_on" type="date" label={t("To")} />
              <Input
                form={form}
                name="value_minor"
                inputMode="decimal"
                label={t("Worth in {currency}", { currency })}
              />
              <Input
                form={form}
                name="reminder_days"
                inputMode="numeric"
                label={t("Days before the end to remind")}
              />
            </div>
            <p className="text-sm text-muted-foreground">
              {t("Enter what the whole contract costs. Its bills can never come to more.")}
            </p>
            <Select
              form={form}
              name="account_id"
              label={t("Paid from the budget for")}
              empty={t("Choose one")}
              options={accounts.map((account) => [account.id, accountName(account.name)])}
            />
            {approvalsFor(worth, rules) === "resolution" && (
              <Select
                form={form}
                name="resolution_id"
                label={t("Resolution that allows this")}
                empty={t("Choose one")}
                options={resolutions.map((resolution) => [resolution.id, resolution.name])}
              />
            )}
            <TextArea form={form} name="terms" label={t("What was agreed (optional)")} rows={4} />
          </>
        );
      }}
    </FormDialog>
  );
}

type Open = {
  name: "approve" | "decline" | "withdraw" | "end" | "renew" | "file" | "bill";
};

export function VendorContractDetails({ id }: { id: string }) {
  const { open, done, show, close, finish } = useDialogs<Open>();
  const openNew = useOpenNew();
  const params = { path: { contractId: id } };
  const query = useQuery({
    queryKey: ["vendor-contract", id],
    queryFn: async () => (await call(api.GET("/vendor-contracts/{contractId}", { params }))).data,
  });
  const { may } = usePlaces(query.data?.book_id);
  const manages = may("contract.manage");
  return (
    <>
      <PurchasingTabs bookId={query.data?.book_id} />
      <Loaded query={query}>
        {(contract) => {
          const waiting = contract.status === "waiting";
          const signed = contract.status === "approved";
          const billable =
            (signed || contract.status === "ended") &&
            contract.billed_minor < contract.value_minor &&
            may("bill.record");
          return (
            <>
              <Back href="/purchasing/contracts">{t("All contracts")}</Back>
              <PageHeader
                title={contract.title}
                intro={t("Contract {number}, entered by {created_by}.", {
                  number: contract.number,
                  created_by: contract.created_by ?? t("someone"),
                })}
                action={
                  <div className="flex flex-wrap gap-3">
                    {waiting && manages && (
                      <Button onClick={() => show({ name: "withdraw" })}>{t("Take back")}</Button>
                    )}
                    {contract.approval.can_decide && (
                      <>
                        <Button onClick={() => show({ name: "decline" })}>
                          {t("Do not approve")}
                        </Button>
                        <Button variant="primary" onClick={() => show({ name: "approve" })}>
                          {t("Approve")}
                        </Button>
                      </>
                    )}
                    {signed && manages && contract.ends_on >= today() && (
                      <Button onClick={() => show({ name: "end" })}>{t("End early")}</Button>
                    )}
                    {billable && (
                      <Button onClick={() => show({ name: "bill" })}>{t("Enter a bill")}</Button>
                    )}
                    {signed && manages && !contract.renewed_by_id && (
                      <Button onClick={() => show({ name: "renew" })}>{t("Renew")}</Button>
                    )}
                  </div>
                }
              />
              <Done message={done} />
              <div className="space-y-8">
                {contract.renewed_by_id && (
                  <Notice>
                    {tx(
                      "This contract was renewed. <1>Open the new one</1>",
                      {},
                      {
                        1: (inner) => (
                          <Link
                            href={`/purchasing/contracts/${contract.renewed_by_id}`}
                            className="link"
                          >
                            {inner}
                          </Link>
                        ),
                      },
                    )}
                  </Notice>
                )}
                <Panel className="space-y-5 p-6">
                  <Headline
                    minor={contract.value_minor}
                    currency={contract.currency}
                    state={contractState(contract, today())}
                  >
                    {contract.file_name ? (
                      <OpenFile
                        words={t("Open the contract")}
                        read={() =>
                          call(api.GET("/vendor-contracts/{contractId}/file", { params }))
                        }
                      />
                    ) : (
                      manages && (
                        <Button variant="quiet" onClick={() => show({ name: "file" })}>
                          {t("Add the signed contract")}
                        </Button>
                      )
                    )}
                  </Headline>
                  {contract.reason && <Prose>{contract.reason}</Prose>}
                  <Facts items={factsOf(contract)} />
                  {contract.terms && <Prose>{contract.terms}</Prose>}
                  {waiting && (
                    <BudgetNote
                      budget={contract.budget}
                      account={accountName(contract.account_name)}
                      currency={contract.currency}
                    />
                  )}
                </Panel>
                {!waiting && may("vendor.view") && <ContractBills contract={contract} />}
                <ApprovalSteps
                  approval={contract.approval}
                  bookId={contract.book_id}
                  waiting={waiting}
                />
              </div>
              {open?.name === "approve" && (
                <ActionDialog
                  title={t("Approve this contract?")}
                  confirm={t("Approve")}
                  tone="primary"
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/vendor-contracts/{contractId}/approve", { params }));
                    await finish(t("You approved the contract."));
                  }}
                >
                  <p>
                    {t("{value_minor} to {vendor_name}, until {ends_on}.", {
                      value_minor: formatMoney(contract.value_minor, contract.currency),
                      vendor_name: contract.vendor_name,
                      ends_on: formatDay(contract.ends_on),
                    })}
                  </p>
                </ActionDialog>
              )}
              {open?.name === "decline" && (
                <ReasonDialog
                  title={t("Do not approve this contract?")}
                  confirm={t("Do not approve")}
                  onClose={close}
                  onSave={async (reason) => {
                    await call(
                      api.POST("/vendor-contracts/{contractId}/decline", {
                        params,
                        body: { reason },
                      }),
                    );
                    await finish(t("The contract was not approved."));
                  }}
                />
              )}
              {open?.name === "withdraw" && (
                <ActionDialog
                  title={t("Take back this contract?")}
                  confirm={t("Take back")}
                  onClose={close}
                  onSave={async () => {
                    await call(api.POST("/vendor-contracts/{contractId}/withdraw", { params }));
                    await finish(t("The contract was taken back."));
                  }}
                >
                  <p>{t("Use this when something was entered wrongly. Then enter it again.")}</p>
                </ActionDialog>
              )}
              {open?.name === "end" && <End contract={contract} onClose={close} onDone={finish} />}
              {open?.name === "renew" && (
                <ContractForm
                  bookId={contract.book_id}
                  renews={contract}
                  onClose={close}
                  onDone={(next) => {
                    close();
                    openNew(`/purchasing/contracts/${next}`);
                  }}
                />
              )}
              {open?.name === "file" && (
                <FileDialog
                  title={t("Add the signed contract")}
                  save={t("Add file")}
                  onClose={close}
                  onSend={async (form) => {
                    await call(
                      api.POST("/vendor-contracts/{contractId}/file", {
                        params,
                        body: { file: "" }, // The form is what is sent.
                        bodySerializer: () => form,
                      }),
                    );
                    await finish(t("The contract was added. The vendor can open it as well."));
                  }}
                />
              )}
              {open?.name === "bill" && (
                <NewBill
                  bookId={contract.book_id}
                  currency={contract.currency}
                  source={{ kind: "contract", record: contract }}
                  onClose={close}
                  onDone={(bill) => openNew(`/purchasing/bills/${bill}`)}
                />
              )}
            </>
          );
        }}
      </Loaded>
    </>
  );
}

function factsOf(contract: VendorContract): [string, ReactNode][] {
  const facts: [string, ReactNode][] = [
    [
      t("Vendor"),
      <Link key="vendor" href={`/purchasing/vendors/${contract.vendor_id}`} className="link">
        {contract.vendor_name}
      </Link>,
    ],
    [t("From"), formatDay(contract.starts_on)],
    [t("To"), formatDay(contract.ended_on ?? contract.ends_on)],
    [t("Budget"), accountName(contract.account_name)],
    [t("Billed so far"), formatMoney(contract.billed_minor, contract.currency)],
    [
      t("Reminder"),
      t("{reminder_days} days before the end", { reminder_days: contract.reminder_days }),
    ],
  ];
  if (contract.resolution) facts.push([t("Resolution"), contract.resolution]);
  if (contract.renews_id) {
    facts.push([
      t("Renews"),
      <Link key="renews" href={`/purchasing/contracts/${contract.renews_id}`} className="link">
        {t("Contract {renews_number}", { renews_number: contract.renews_number })}
      </Link>,
    ]);
  }
  return facts;
}

function ContractBills({ contract }: { contract: VendorContract }) {
  const bills = useVendorBills(contract.book_id, { contract_id: contract.id });
  return (
    <Section title={t("Bills")}>
      <Loaded query={bills}>
        {(rows) => (
          <BillTable
            rows={rows}
            currency={contract.currency}
            empty={t("No bill for this contract yet.")}
          />
        )}
      </Loaded>
    </Section>
  );
}

function End({
  contract,
  onClose,
  onDone,
}: {
  contract: VendorContract;
  onClose: () => void;
  onDone: (message: string) => unknown;
}) {
  return (
    <FormDialog
      title={t("End this contract early?")}
      schema={z.object({ ended_on: day, reason: text(500) })}
      defaults={{
        ended_on: contract.starts_on > today() ? contract.starts_on : today(),
        reason: "",
      }}
      save={t("End the contract")}
      tone="danger"
      onClose={onClose}
      onSave={async (body) => {
        await call(
          api.POST("/vendor-contracts/{contractId}/end", {
            params: { path: { contractId: contract.id } },
            body,
          }),
        );
        await onDone(t("The contract was ended."));
      }}
    >
      {(form) => (
        <>
          <p>{t("Work that was done until then can still be billed.")}</p>
          <Input
            form={form}
            name="ended_on"
            type="date"
            label={t("Last day")}
            min={contract.starts_on}
            max={contract.ends_on}
          />
          <TextArea form={form} name="reason" label={t("Reason")} rows={3} />
        </>
      )}
    </FormDialog>
  );
}
